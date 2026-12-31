package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/zalando/go-keyring"

	"spellcast/internal/config"
	"spellcast/internal/llm"
	"spellcast/internal/platform"
	"spellcast/internal/ui"
)

const mixed = `
providers:
  anthropic: {type: anthropic, api_key_env: SPELLCAST_TEST_KEY}
  work: {type: openai, base_url: https://example.com/v1}
  local: {type: openai, base_url: http://localhost:11434/v1}
  unused: {type: openai, base_url: https://example.com/v1}
actions:
  "1": {name: A, prompt: p, model: anthropic/m}
  "2": {name: B, prompt: p, model: work/m}
  "3": {name: C, prompt: p, model: local/m}
`

// holder returns a clientHolder for a config, with an empty credential store
// and no keys in the environment.
func holder(t *testing.T, yaml string) *clientHolder {
	t.Helper()
	keyring.MockInit()
	t.Setenv("ANTHROPIC_API_KEY", "")
	t.Setenv("SPELLCAST_TEST_KEY", "")
	cfg, err := config.Parse([]byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	h := newClientHolder(func() *config.Config { return cfg })
	h.Reload()
	return h
}

func saveKeys(t *testing.T, keys map[string]string) {
	t.Helper()
	for name, key := range keys {
		if err := (llm.KeyStore{Provider: name}).Save(key); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMissingKeys(t *testing.T) {
	h := holder(t, mixed)
	missing := h.Missing()
	// "local" needs no key, "unused" is not used.
	if len(missing) != 2 || !errors.Is(missing["anthropic"], llm.ErrNoAPIKey) || !errors.Is(missing["work"], llm.ErrNoAPIKey) {
		t.Errorf("missing = %v", missing)
	}
	saveKeys(t, map[string]string{"work": "w"})
	t.Setenv("SPELLCAST_TEST_KEY", "env")
	h.Reload()
	if missing := h.Missing(); len(missing) != 0 {
		t.Errorf("missing = %v", missing)
	}
	if _, err := h.Client("other"); err == nil {
		t.Error("an unknown provider must be an error")
	}
}

// "--uninstall" creates the holder without a config.
func TestReloadWithoutConfig(t *testing.T) {
	keyring.MockInit()
	h := newClientHolder(func() *config.Config { return nil })
	h.Reload()
	if len(h.Missing()) != 0 {
		t.Errorf("missing = %v", h.Missing())
	}
}

func TestKeyState(t *testing.T) {
	h := holder(t, mixed)
	saveKeys(t, map[string]string{"anthropic": "a"})
	h.Reload()
	want := ui.KeyStatePayload{
		Providers: []ui.KeyProvider{
			{Name: "anthropic", Type: "anthropic", Source: llm.SourceCredentialStore, KeyRequired: true},
			{Name: "local", Type: "openai", BaseURL: "http://localhost:11434/v1"},
			{Name: "work", Type: "openai", BaseURL: "https://example.com/v1", KeyRequired: true},
		},
		Selected: "work", // the first one that lacks a key
	}
	want.Store = platform.LabelsFor(runtime.GOOS).KeyStore
	if got := h.KeyState(); !reflect.DeepEqual(got, want) {
		t.Errorf("state = %+v, want %+v", got, want)
	}
	if got := holder(t, config.DefaultYAML).KeyState(); len(got.Providers) != 1 || got.Selected != "anthropic" {
		t.Errorf("default config: %+v", got)
	}
}

// fakeAPI answers both kinds of API and remembers the last request.
type fakeAPI struct {
	*httptest.Server
	status    int
	key, body string
}

func newFakeAPI(t *testing.T) *fakeAPI {
	f := &fakeAPI{status: http.StatusOK}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		f.key, f.body = r.Header.Get("Authorization")+r.Header.Get("X-Api-Key"), string(raw)
		if r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(f.status)
			_, _ = io.WriteString(w, `{"data":[],"has_more":false}`)
			return
		}
		if f.status == http.StatusOK {
			w.Header().Set("Content-Type", "text/event-stream")
		}
		w.WriteHeader(f.status)
		if f.status == http.StatusOK {
			_, _ = io.WriteString(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\"}}\n\n")
		}
	}))
	t.Cleanup(f.Close)
	return f
}

func TestEachProviderGetsOnlyItsKey(t *testing.T) {
	one, two := newFakeAPI(t), newFakeAPI(t)
	h := holder(t, `
providers:
  one: {type: openai, base_url: "`+one.URL+`/v1"}
  two: {type: openai, base_url: "`+two.URL+`/v1"}
actions:
  "1": {name: A, prompt: p, model: one/m}
  "2": {name: B, prompt: p, model: two/m}
`)
	saveKeys(t, map[string]string{"one": "key-one", "two": "key-two"})
	h.Reload()
	for _, name := range []string{"one", "two"} {
		s, err := h.Client(name)
		if err != nil {
			t.Fatal(err)
		}
		for range s.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}) { // drain
		}
	}
	if one.key != "Bearer key-one" || two.key != "Bearer key-two" {
		t.Errorf("keys = %q, %q", one.key, two.key)
	}
}

func TestSaveKey(t *testing.T) {
	api := newFakeAPI(t)
	base := `
providers:
  claude: {type: anthropic, base_url: "` + api.URL + `"}
  work: {type: openai, base_url: "` + api.URL + `/v1"}
`
	actions := `
actions:
  "1": {name: A, prompt: p, model: claude/c}
  "2": {name: B, prompt: p, model: work/first}
  "3": {name: C, prompt: p, model: work/second}
`
	tests := []struct {
		name, yaml, provider string
		status               int
		saved, verified      bool
		want                 string
	}{
		{"openai works", base + actions, "work", 200, true, true, "Saved. The key works."},
		{"openai rejected", base + actions, "work", 401, false, false, `"work" rejected this key. Nothing was saved.`},
		{"openai wrong model", base + actions, "work", 404, true, false, `Saved, but the test failed: Model "first" was not found at "work"`},
		{"openai without action", base, "work", 200, true, false, "Not tested"},
		{"anthropic works", base + actions, "claude", 200, true, true, "Saved. The key works."},
		{"anthropic rejected", base + actions, "claude", 401, false, false, `"claude" rejected this key. Nothing was saved.`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := holder(t, tt.yaml)
			api.status, api.key, api.body = tt.status, "", ""
			res := h.SaveKey(tt.provider, " new-key ")
			if res.Provider != tt.provider || res.Saved != tt.saved || res.Verified != tt.verified || !strings.Contains(res.Message, tt.want) {
				t.Errorf("result = %+v", res)
			}
			if strings.Contains(res.Message, "new-key") {
				t.Error("the message contains the key")
			}
			for _, p := range []string{"claude", "work"} {
				key, _, _ := (llm.KeyStore{Provider: p}).Load()
				if stored := key == "new-key"; stored != (tt.saved && p == tt.provider) {
					t.Errorf("stored key of %s = %q", p, key)
				}
			}
			if strings.HasPrefix(tt.want, "Saved. The key works") && !strings.HasSuffix(api.key, "new-key") {
				t.Errorf("the check used the key %q", api.key)
			}
			if tt.name == "openai works" && !strings.Contains(api.body, `"first"`) {
				t.Errorf("the check used another model: %s", api.body)
			}
		})
	}
}

func TestRejectedKeyKeepsTheOldOne(t *testing.T) {
	api := newFakeAPI(t)
	api.status = http.StatusUnauthorized
	h := holder(t, `providers: {a: {type: anthropic, base_url: "`+api.URL+`"}}`)
	saveKeys(t, map[string]string{"a": "good"})
	h.SaveKey("a", "bad")
	if k, _, _ := (llm.KeyStore{Provider: "a"}).Load(); k != "good" {
		t.Errorf("stored key = %q", k)
	}
}

func TestSaveKeyRejectsOtherProviders(t *testing.T) {
	h := holder(t, mixed)
	for _, p := range []string{"unused", "other", ""} {
		if res := h.SaveKey(p, "k"); res.Saved || res.Message == "" {
			t.Errorf("%q: %+v", p, res)
		}
	}
	if res := h.SaveKey("work", "  "); res.Saved {
		t.Errorf("empty key: %+v", res)
	}
}
