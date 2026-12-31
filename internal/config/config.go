// Package config loads and validates config.yaml.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

const (
	DefaultMaxTokens = 4096

	// MaxInstructionsRunes caps "instructions": they are sent with every
	// request, so a paste mistake must not burn tokens.
	MaxInstructionsRunes = 8000

	OutputPlain    = "plain"
	OutputMarkdown = "markdown"

	TypeAnthropic = "anthropic" // the Anthropic Messages API
	TypeOpenAI    = "openai"    // the OpenAI Responses API
)

// ProviderTypes are the valid values of "type" of a provider.
var ProviderTypes = []string{TypeAnthropic, TypeOpenAI}

// Efforts are the valid values of "effort". Empty means the model's default.
var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// Price is the price of a model in USD per million tokens. A zero cache price
// means that kind of token is not priced (Spellcast does not use prompt caching).
type Price struct {
	Input      float64 `yaml:"input"`
	Output     float64 `yaml:"output"`
	CacheRead  float64 `yaml:"cache_read"`
	CacheWrite float64 `yaml:"cache_write"`
}

// DefaultPrices are the prices of the Claude models by model ID as of 2026-10-06 (Haiku
// 5.5: for prompts up to 100K tokens). Prices change: check the Claude
// Console and override them in "prices".
var DefaultPrices = map[string]Price{
	"claude-haiku-5-5":  {Input: 0.10, Output: 0.50},
	"claude-sonnet-5-5": {Input: 2, Output: 10, CacheRead: 0.20},
	"claude-opus-5-5":   {Input: 4, Output: 20, CacheRead: 0.20},
}

// Config is the content of config.yaml after defaults are applied.
type Config struct {
	// Providers by name. The name is the part of "model" before the first slash.
	Providers map[string]Provider `yaml:"providers"`
	// Instructions are general rules added to the system prompt of every
	// action that does not opt out with use_instructions: false.
	Instructions string `yaml:"instructions"`
	// Prices by "<provider>/<model ID>" for the cost estimate (USD per million
	// tokens). Use Price, which also knows the built-in prices.
	Prices  map[string]Price  `yaml:"prices"`
	Actions map[string]Action `yaml:"actions"`
	Replace Replace           `yaml:"replace"`
}

// Provider is one entry under "providers".
type Provider struct {
	Type string `yaml:"type"` // one of ProviderTypes
	// BaseURL is the address of the API. Empty (only for TypeAnthropic) means
	// the official one.
	BaseURL string `yaml:"base_url"`
	// APIKeyEnv names the environment variable with the key that is used when
	// no key is stored. Empty for none.
	APIKeyEnv string `yaml:"api_key_env"`
}

// NeedsKey reports whether requests need an API key. A server on this computer
// works without one.
func (p Provider) NeedsKey() bool {
	u, err := url.Parse(p.BaseURL)
	return err != nil || !isLoopback(u.Hostname())
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()
}

// Action is one entry under "actions". The map key ("1".."9") is the digit
// that triggers it. MaxTokens and Output are always set after Parse.
type Action struct {
	Name      string `yaml:"name"`
	Prompt    string `yaml:"prompt"`
	ModelRef  string `yaml:"model"` // "<provider>/<model ID>"
	MaxTokens int    `yaml:"max_tokens"`
	Effort    string `yaml:"effort"`
	Output    string `yaml:"output"`
	// UseInstructions opts out of the general instructions when false
	// (default true).
	UseInstructions *bool `yaml:"use_instructions"`
	// Notes switches on two-part answers: the usable text, a line with only
	// "---", then notes for the reader. Off by default.
	Notes bool `yaml:"notes"`

	// Provider and Model are the two parts of ModelRef. Set by Parse.
	Provider string `yaml:"-"`
	Model    string `yaml:"-"`

	// Instructions is the general text that applies to this action: the
	// trimmed top-level "instructions", or empty if the action opted out.
	// Set by Parse; not read from the file.
	Instructions string `yaml:"-"`
}

// Replace holds the per-OS deny lists for the Replace feature.
type Replace struct {
	Deny Deny `yaml:"deny"`
}

// Deny lists apps where Replace is disabled. Windows: exe names; macOS: bundle IDs.
type Deny struct {
	Windows []string `yaml:"windows"`
	Darwin  []string `yaml:"darwin"`
}

// For returns the deny list of the system with this GOOS value.
func (d Deny) For(goos string) []string {
	if goos == "darwin" {
		return d.Darwin
	}
	return d.Windows
}

// Dir returns the spellcast config directory (os.UserConfigDir()/spellcast).
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "spellcast"), nil
}

// DefaultPath returns the path of config.yaml.
func DefaultPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.yaml"), nil
}

// Load reads the config at path. If the file does not exist, it is created
// from DefaultYAML first.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(DefaultYAML), 0o644); err != nil {
			return nil, err
		}
		data = []byte(DefaultYAML)
	} else if err != nil {
		return nil, err
	}
	return Parse(data)
}

// Parse decodes and validates YAML. Unknown keys are an error, so typos are caught.
func Parse(data []byte) (*Config, error) {
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return nil, decodeError(err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

func (c *Config) applyDefaults() {
	for name, p := range c.Providers {
		p.BaseURL = strings.TrimSpace(p.BaseURL)
		c.Providers[name] = p
	}
	c.Instructions = strings.TrimSpace(c.Instructions)
	if c.Replace.Deny.Windows == nil {
		c.Replace.Deny.Windows = []string{"WindowsTerminal.exe", "conhost.exe", "wezterm-gui.exe", "mintty.exe"}
	}
	if c.Replace.Deny.Darwin == nil {
		c.Replace.Deny.Darwin = []string{"com.apple.Terminal", "com.googlecode.iterm2"}
	}
	for k, a := range c.Actions {
		a.Provider, a.Model = splitModel(a.ModelRef)
		if a.MaxTokens == 0 {
			a.MaxTokens = DefaultMaxTokens
		}
		if a.Output == "" {
			a.Output = OutputPlain
		}
		if a.UseInstructions == nil || *a.UseInstructions {
			a.Instructions = c.Instructions
		}
		c.Actions[k] = a
	}
}

func (c *Config) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if len(c.Providers) == 0 {
		add("providers: at least one provider is required")
	}
	for _, name := range c.ProviderNames() {
		c.validateProvider(name, add)
	}
	if n := utf8.RuneCountInString(c.Instructions); n > MaxInstructionsRunes {
		add("instructions: %d characters, the limit is %d", n, MaxInstructionsRunes)
	}
	for _, m := range slices.Sorted(maps.Keys(c.Prices)) {
		p := c.Prices[m]
		if err := c.checkModel(m); err != nil {
			add("prices.%s: %w", m, err)
		}
		if p.Input < 0 || p.Output < 0 || p.CacheRead < 0 || p.CacheWrite < 0 {
			add("prices.%s: prices must not be negative", m)
		}
	}
	for _, k := range c.ActionKeys() {
		a := c.Actions[k]
		if len(k) != 1 || k[0] < '1' || k[0] > '9' {
			add("actions: key %q must be a digit from 1 to 9", k)
			continue
		}
		if strings.TrimSpace(a.Name) == "" {
			add("actions.%s: name is required", k)
		}
		if strings.TrimSpace(a.Prompt) == "" {
			add("actions.%s: prompt is required", k)
		}
		if a.ModelRef == "" {
			add("actions.%s: model is required", k)
		} else if err := c.checkModel(a.ModelRef); err != nil {
			add("actions.%s: model %q: %w", k, a.ModelRef, err)
		}
		if a.MaxTokens < 0 {
			add("actions.%s: max_tokens must be positive, got %d", k, a.MaxTokens)
		}
		if a.Effort != "" && !slices.Contains(Efforts, a.Effort) {
			add("actions.%s: effort must be one of %s, got %q", k, strings.Join(Efforts, ", "), a.Effort)
		}
		if a.Output != OutputPlain && a.Output != OutputMarkdown {
			add("actions.%s: output must be %q or %q, got %q", k, OutputPlain, OutputMarkdown, a.Output)
		}
	}
	return errors.Join(errs...)
}

var (
	providerName = regexp.MustCompile(`^[a-z0-9_-]{1,32}$`)
	envName      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func (c *Config) validateProvider(name string, add func(format string, args ...any)) {
	p := c.Providers[name]
	if !providerName.MatchString(name) {
		add("providers: the name %q must have 1 to 32 lowercase letters, digits, \"-\" or \"_\"", name)
	}
	if !slices.Contains(ProviderTypes, p.Type) {
		add("providers.%s: type must be one of %s, got %q", name, strings.Join(ProviderTypes, ", "), p.Type)
	}
	if p.BaseURL != "" {
		if err := validateBaseURL(p.BaseURL); err != nil {
			add("providers.%s: base_url %w", name, err)
		}
	} else if p.Type == TypeOpenAI {
		add("providers.%s: base_url is required for type %q", name, p.Type)
	}
	if p.APIKeyEnv != "" && !envName.MatchString(p.APIKeyEnv) {
		// The value is not quoted: it could be a key, pasted by mistake.
		add("providers.%s: api_key_env must be the name of an environment variable, not the key", name)
	}
}

// splitModel splits "<provider>/<model ID>" at the first slash. Model IDs can
// contain more slashes.
func splitModel(ref string) (provider, model string) {
	provider, model, _ = strings.Cut(ref, "/")
	return provider, model
}

// checkModel reports what is wrong with a "<provider>/<model ID>".
func (c *Config) checkModel(ref string) error {
	provider, model := splitModel(ref)
	if provider == "" || strings.TrimSpace(model) == "" {
		return errors.New("must have the form <provider>/<model ID>")
	}
	if _, ok := c.Providers[provider]; !ok {
		return fmt.Errorf("unknown provider %q, defined are: %s", provider, strings.Join(c.ProviderNames(), ", "))
	}
	return nil
}

// validateBaseURL checks the address of the endpoint. Errors never quote it,
// because it could contain a password.
func validateBaseURL(s string) error {
	u, err := url.Parse(s)
	switch {
	case err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http"):
		return errors.New("must be a URL like https://example.com/v1")
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "":
		return errors.New("must not contain a user, a password, a query or a fragment")
	case u.Scheme == "http" && !isLoopback(u.Hostname()):
		return errors.New("must start with https:// (http:// is only for a server on this computer)")
	}
	return nil
}

// ProviderNames returns the names of all providers in ascending order.
func (c *Config) ProviderNames() []string {
	return slices.Sorted(maps.Keys(c.Providers))
}

// UsedProviders returns the names of the providers that the actions use, in
// ascending order. Without actions it returns all.
func (c *Config) UsedProviders() []string {
	if len(c.Actions) == 0 {
		return c.ProviderNames()
	}
	used := map[string]bool{}
	for _, a := range c.Actions {
		used[a.Provider] = true
	}
	return slices.Sorted(maps.Keys(used))
}

// ActionKeys returns the configured action keys in ascending order.
func (c *Config) ActionKeys() []string {
	keys := make([]string, 0, len(c.Actions))
	for k := range c.Actions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Price returns the price of a model, if there is one. The built-in prices
// apply only to the official Anthropic API.
func (c *Config) Price(provider, model string) (Price, bool) {
	if p, ok := c.Prices[provider+"/"+model]; ok {
		return p, true
	}
	if p := c.Providers[provider]; p.Type != TypeAnthropic || p.BaseURL != "" {
		return Price{}, false
	}
	p, ok := DefaultPrices[model]
	return p, ok
}

// Action returns the action for a digit.
func (c *Config) Action(key string) (Action, bool) {
	a, ok := c.Actions[key]
	return a, ok
}

// ReferenceURL is the page that lists every config key.
const ReferenceURL = "https://github.com/haraig/spellcast/blob/main/docs/reference/configuration.md"

// unknownField matches yaml.v3's message for a key that the Config type does not have.
var unknownField = regexp.MustCompile(`^line (\d+): field (\S+) not found in type `)

// decodeError turns yaml.v3's decode errors into messages for users: an
// unknown key is named with its line, followed by a link to the reference.
func decodeError(err error) error {
	var te *yaml.TypeError
	if !errors.As(err, &te) {
		return fmt.Errorf("config: %w", err)
	}
	lines := make([]string, 0, len(te.Errors)+1)
	unknown := false
	for _, e := range te.Errors {
		if m := unknownField.FindStringSubmatch(e); m != nil {
			lines = append(lines, fmt.Sprintf("unknown key %q (line %s)", m[2], m[1]))
			unknown = true
			continue
		}
		lines = append(lines, e)
	}
	if unknown {
		lines = append(lines, "All keys: "+ReferenceURL)
	}
	return fmt.Errorf("config: %s", strings.Join(lines, "\n"))
}
