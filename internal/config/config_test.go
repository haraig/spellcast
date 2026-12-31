package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// one defines a provider "a", so that a test only needs what it is about.
const one = "providers: {a: {type: anthropic}}\n"

func TestParseDefaultYAML(t *testing.T) {
	c, err := Parse([]byte(DefaultYAML))
	if err != nil {
		t.Fatal(err)
	}
	if got := c.ActionKeys(); strings.Join(got, "") != "1234" {
		t.Fatalf("action keys = %v", got)
	}
	a, _ := c.Action("1")
	if a.Provider != "anthropic" || a.Model != "claude-sonnet-5-5" || a.Effort != "low" || a.MaxTokens != DefaultMaxTokens || a.Output != OutputPlain || !a.Notes {
		t.Errorf("action 1 not resolved: %+v", a)
	}
	if a, _ := c.Action("2"); a.Model != "claude-sonnet-5-5" || a.Effort != "medium" || !a.Notes {
		t.Errorf("action 2 = %+v", a)
	}
	if a, _ := c.Action("3"); a.Model != "claude-haiku-5-5" || a.Effort != "low" || a.Output != OutputMarkdown {
		t.Errorf("action 3 = %+v", a)
	}
	if len(c.Replace.Deny.Windows) != 4 {
		t.Errorf("deny.windows = %v", c.Replace.Deny.Windows)
	}
}

func TestDefaults(t *testing.T) {
	c, err := Parse([]byte(one + `actions: {"1": {name: A, prompt: p, model: a/m}}`))
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := c.Action("1"); a.MaxTokens != DefaultMaxTokens || a.Effort != "" || a.Output != OutputPlain {
		t.Errorf("action = %+v", a)
	}
	if len(c.Replace.Deny.Windows) == 0 {
		t.Error("no default deny list")
	}
}

func TestParseInvalid(t *testing.T) {
	action := func(s string) string { return one + `actions: {"1": {name: A, prompt: p, model: a/m, ` + s + `}}` }
	tests := []struct{ name, yaml, want string }{
		{"empty file", "", "at least one provider"},
		{"unknown key", one + "modle: x", "modle"},
		{"no global model", one + "model: a/m", `unknown key "model"`},
		{"bad yaml", "model: [", "config:"},
		{"action key 0", one + `actions: {"0": {name: A, prompt: p, model: a/m}}`, "digit"},
		{"action key 10", one + `actions: {"10": {name: A, prompt: p, model: a/m}}`, "digit"},
		{"action no name", one + `actions: {"1": {prompt: p, model: a/m}}`, "name is required"},
		{"action no prompt", one + `actions: {"1": {name: A, model: a/m}}`, "prompt is required"},
		{"action no model", one + `actions: {"1": {name: A, prompt: p}}`, "actions.1: model is required"},
		{"action bad output", action("output: html"), "output"},
		{"action negative max_tokens", action("max_tokens: -1"), "actions.1: max_tokens"},
		{"action bad effort", action("effort: Low"), "actions.1: effort"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
}

func TestPrices(t *testing.T) {
	c, err := Parse([]byte(`
providers:
  anthropic: {type: anthropic}
  proxy: {type: anthropic, base_url: https://example.com}
  work: {type: openai, base_url: https://example.com/v1}
  local: {type: openai, base_url: http://localhost:1/v1}
prices:
  anthropic/claude-haiku-5-5: {input: 0.2, output: 1}
  work/vendor/my-model:v1: {input: 1.5, output: 7.5}
  local/vendor/my-model:v1: {input: 0, output: 0}
`))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		provider, model string
		ok              bool
		input           float64
	}{
		{"anthropic", "claude-haiku-5-5", true, 0.2}, // the config replaces the built-in price
		{"anthropic", "claude-sonnet-5-5", true, 2},  // the others stay
		{"anthropic", "unknown", false, 0},
		{"work", "vendor/my-model:v1", true, 1.5}, // the same model, two prices
		{"local", "vendor/my-model:v1", true, 0},
		{"proxy", "claude-haiku-5-5", false, 0}, // another server, another bill
		{"work", "claude-haiku-5-5", false, 0},
	}
	for _, tt := range tests {
		if p, ok := c.Price(tt.provider, tt.model); ok != tt.ok || p.Input != tt.input {
			t.Errorf("%s/%s = %+v, %v", tt.provider, tt.model, p, ok)
		}
	}
	for name, in := range map[string]string{
		"negative":         "prices: {a/m: {input: -1, output: 1}}",
		"empty name":       `prices: {"": {input: 1, output: 1}}`,
		"no provider":      "prices: {m: {input: 1, output: 1}}",
		"unknown provider": "prices: {b/m: {input: 1, output: 1}}",
		"typo":             "prices: {a/m: {inptu: 1}}",
		"not a map":        "prices: 5",
	} {
		if _, err := Parse([]byte(one + in)); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestUnknownKeyNamesKeyAndReference(t *testing.T) {
	const ref = "https://github.com/haraig/spellcast/blob/main/docs/reference/configuration.md"
	for in, key := range map[string]string{
		"listen: x\n": `unknown key "listen" (line 1)`,
		"actions:\n  \"1\":\n    name: a\n    prompt: b\n    foo: c\n": `unknown key "foo" (line 5)`,
	} {
		_, err := Parse([]byte(in))
		if err == nil {
			t.Fatalf("%q: no error", in)
		}
		if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), ref) {
			t.Errorf("%q: err = %q, want %q and the reference link", in, err, key)
		}
	}
}

func TestNotesOption(t *testing.T) {
	c, err := Parse([]byte(one + `
actions:
  "1": {name: A, prompt: p, model: a/m, notes: true}
  "2": {name: B, prompt: p, model: a/m}
`))
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := c.Action("1"); !a.Notes {
		t.Error("notes: true not read")
	}
	if a, _ := c.Action("2"); a.Notes {
		t.Error("notes must be off by default")
	}
	d, _ := Parse([]byte(DefaultYAML))
	if a, _ := d.Action("4"); a.Name != "Look up" || a.Output != OutputMarkdown || a.Notes {
		t.Errorf("default action 4 = %+v", a)
	}
}

func TestInstructions(t *testing.T) {
	c, err := Parse([]byte(one + `
instructions: "  Never use em-dashes.\n"
actions:
  "1": {name: A, prompt: p, model: a/m}
  "2": {name: B, prompt: p, model: a/m, use_instructions: false}
  "3": {name: C, prompt: p, model: a/m, use_instructions: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{"1": "Never use em-dashes.", "2": "", "3": "Never use em-dashes."} {
		if a, _ := c.Action(key); a.Instructions != want {
			t.Errorf("action %s instructions = %q, want %q", key, a.Instructions, want)
		}
	}

	// The default file has the example commented out: no instructions.
	d, err := Parse([]byte(DefaultYAML))
	if err != nil {
		t.Fatal(err)
	}
	if a, _ := d.Action("1"); a.Instructions != "" {
		t.Errorf("default config must not set instructions, got %q", a.Instructions)
	}
}

func TestInstructionsLimit(t *testing.T) {
	ok := one + "instructions: " + strings.Repeat("ä", MaxInstructionsRunes) // runes, not bytes
	if _, err := Parse([]byte(ok)); err != nil {
		t.Errorf("exactly at the limit: %v", err)
	}
	_, err := Parse([]byte(ok + "x"))
	if err == nil || !strings.Contains(err.Error(), "instructions") {
		t.Errorf("over the limit: err = %v", err)
	}
}

func TestParseReportsAllErrors(t *testing.T) {
	_, err := Parse([]byte("instructions: " + strings.Repeat("x", MaxInstructionsRunes+1) + "\nactions: {\"0\": {name: A, prompt: p}}"))
	if err == nil || !strings.Contains(err.Error(), "instructions") || !strings.Contains(err.Error(), "digit") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadCreatesDefaultFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.yaml")
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Actions) != 4 {
		t.Errorf("actions = %d", len(c.Actions))
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != DefaultYAML {
		t.Fatalf("default file not written: %v", err)
	}
}

func TestLoadKeepsExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	const content = one + "instructions: Be brief.\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Instructions != "Be brief." {
		t.Errorf("instructions = %q", c.Instructions)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != content {
		t.Errorf("the file was changed: %q, %v", data, err)
	}
}

func TestDenyFor(t *testing.T) {
	d := Deny{Windows: []string{"a.exe"}, Darwin: []string{"com.example.a"}}
	for goos, want := range map[string]string{"windows": "a.exe", "linux": "a.exe", "darwin": "com.example.a"} {
		if got := d.For(goos); len(got) != 1 || got[0] != want {
			t.Errorf("For(%q) = %v, want [%s]", goos, got, want)
		}
	}
}
