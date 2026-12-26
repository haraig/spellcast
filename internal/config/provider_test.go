package config

import (
	"reflect"
	"strings"
	"testing"
)

const several = `
providers:
  anthropic: {type: anthropic, api_key_env: ANTHROPIC_API_KEY}
  work: {type: openai, base_url: https://example.com/v1}
  local: {type: openai, base_url: http://localhost:11434/v1}
`

func mustParse(t *testing.T, yaml string) *Config {
	t.Helper()
	c, err := Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestModelNamesTheProvider(t *testing.T) {
	c := mustParse(t, several+`
actions:
  "1": {name: A, prompt: p, model: anthropic/claude-haiku-5-5}
  "2": {name: B, prompt: p, model: local/example-model:v1}
  "3": {name: C, prompt: p, model: local/vendor/example-model:v1}
`)
	want := map[string][2]string{
		"1": {"anthropic", "claude-haiku-5-5"},
		"2": {"local", "example-model:v1"},
		"3": {"local", "vendor/example-model:v1"}, // only the first slash separates
	}
	for k, w := range want {
		if a, _ := c.Action(k); a.Provider != w[0] || a.Model != w[1] {
			t.Errorf("action %s = %q, %q, want %v", k, a.Provider, a.Model, w)
		}
	}
	if got := c.UsedProviders(); !reflect.DeepEqual(got, []string{"anthropic", "local"}) {
		t.Errorf("used providers = %v", got)
	}
}

func TestUsedProvidersWithoutActions(t *testing.T) {
	if got := mustParse(t, several).UsedProviders(); !reflect.DeepEqual(got, []string{"anthropic", "local", "work"}) {
		t.Errorf("used providers = %v", got)
	}
}

func TestModelInvalid(t *testing.T) {
	for model, want := range map[string]string{
		"claude-haiku-5-5": "must have the form <provider>/<model ID>",
		"local/":           "must have the form <provider>/<model ID>",
		"/m":               "must have the form <provider>/<model ID>",
		"wrok/m":           `unknown provider "wrok", defined are: anthropic, local, work`,
	} {
		_, err := Parse([]byte(several + `actions: {"1": {name: A, prompt: p, model: "` + model + `"}}`))
		if err == nil || !strings.Contains(err.Error(), "actions.1: model") || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want containing %q", model, err, want)
		}
	}
}

func TestProviderInvalid(t *testing.T) {
	tests := []struct{ name, yaml, want string }{
		{"no type", "a: {}", "providers.a: type must be one of anthropic, openai"},
		{"unknown type", "a: {type: other}", "providers.a: type must be one of"},
		{"openai without address", "a: {type: openai}", "providers.a: base_url is required"},
		{"slash in the name", "a/b: {type: anthropic}", `the name "a/b"`},
		{"upper case", "Work: {type: anthropic}", `the name "Work"`},
		{"long name", strings.Repeat("a", 33) + ": {type: anthropic}", "1 to 32"},
		{"unknown key", "a: {type: anthropic, url: x}", "url"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte("providers:\n  " + tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err = %v, want containing %q", err, tt.want)
			}
		})
	}
}

// A key pasted into the config by mistake must not reach the log.
func TestAPIKeyEnvDoesNotQuoteAKey(t *testing.T) {
	_, err := Parse([]byte("providers: {a: {type: anthropic, api_key_env: sk-ant-secret}}"))
	if err == nil || !strings.Contains(err.Error(), "not the key") || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v", err)
	}
}

func TestBaseURL(t *testing.T) {
	tests := []struct {
		url          string
		ok, needsKey bool
	}{
		{"https://example.com/v1", true, true},
		{"https://example.com:8443/v1/", true, true},
		{"https://localhost:8443/v1", true, false},
		{"http://localhost:11434/v1", true, false},
		{"http://127.0.0.1:11434/v1", true, false},
		{"http://[::1]:11434/v1", true, false},
		{"http://example.com/v1", false, true},
		{"http://localhost.example.com/v1", false, true},
		{"example.com/v1", false, true},
		{"ftp://example.com", false, true},
		{"https:///v1", false, true},
		{"https://user:hunter2@example.com/v1", false, true},
		{"https://example.com/v1?key=hunter2", false, true},
		{"https://example.com/v1#hunter2", false, true},
	}
	for _, typ := range ProviderTypes {
		for _, tt := range tests {
			_, err := Parse([]byte("providers: {a: {type: " + typ + ", base_url: \"" + tt.url + "\"}}"))
			if (err == nil) != tt.ok {
				t.Errorf("%s %s: err = %v, want ok = %v", typ, tt.url, err, tt.ok)
			}
			if err != nil && strings.Contains(err.Error(), "hunter2") {
				t.Errorf("%s: the error quotes the secret: %v", tt.url, err)
			}
			if tt.ok && (Provider{BaseURL: tt.url}).NeedsKey() != tt.needsKey {
				t.Errorf("%s: NeedsKey = %v", tt.url, !tt.needsKey)
			}
		}
	}
	if !(Provider{Type: TypeAnthropic}).NeedsKey() {
		t.Error("the official API needs a key")
	}
}
