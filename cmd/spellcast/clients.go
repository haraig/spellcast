package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"spellcast/internal/claude"
	"spellcast/internal/config"
	"spellcast/internal/llm"
	"spellcast/internal/openaicompat"
	"spellcast/internal/platform"
	"spellcast/internal/ui"
)

// keyCheckTimeout bounds the check of a new key.
const keyCheckTimeout = 15 * time.Second

// client is what clientHolder knows about one provider.
type client struct {
	streamer llm.Streamer // nil if requests cannot work
	source   string       // where the key came from, "" without a key
	err      error        // why streamer is nil
}

// clientHolder owns one client per provider in the config. The keys are read
// when the clients are created (at start, "Reload config", "Set API key…"),
// not for every request.
type clientHolder struct {
	config func() *config.Config // nil result: no config loaded

	mu      sync.RWMutex
	clients map[string]client
}

func newClientHolder(cfg func() *config.Config) *clientHolder {
	return &clientHolder{config: cfg}
}

// newClient creates the client for one provider. The key can be empty.
func newClient(name string, p config.Provider, key string) llm.Client {
	if p.Type == config.TypeOpenAI {
		return openaicompat.New(name, p.BaseURL, key)
	}
	return claude.New(name, p.BaseURL, key)
}

func keyStore(name string, p config.Provider) llm.KeyStore {
	return llm.KeyStore{Provider: name, Env: p.APIKeyEnv}
}

// Reload reads the keys and creates new clients for the current config.
func (h *clientHolder) Reload() {
	clients := map[string]client{}
	if cfg := h.config(); cfg != nil {
		used := cfg.UsedProviders()
		for name, p := range cfg.Providers {
			clients[name] = load(name, p, slices.Contains(used, name))
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients = clients
}

// load reads the key of one provider and creates its client.
func load(name string, p config.Provider, used bool) client {
	key, source, err := keyStore(name, p).Load()
	switch {
	case err == nil:
		slog.Info("API key loaded", "provider", name, "source", source) // never the key itself
	case !errors.Is(err, llm.ErrNoAPIKey):
		slog.Error("cannot read the API key", "provider", name, "err", err)
		return client{err: err}
	case p.NeedsKey():
		if used {
			slog.Warn("no API key", "provider", name)
		}
		return client{err: err}
	}
	return client{streamer: newClient(name, p, key), source: source}
}

func (h *clientHolder) used() []string {
	if cfg := h.config(); cfg != nil {
		return cfg.UsedProviders()
	}
	return nil
}

// Client implements core.ClientFunc.
func (h *clientHolder) Client(provider string) (llm.Streamer, error) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	c, ok := h.clients[provider]
	if !ok {
		return nil, fmt.Errorf("unknown provider %q", provider)
	}
	return c.streamer, c.err
}

// Missing returns the used providers whose requests cannot work, with the reason.
func (h *clientHolder) Missing() map[string]error {
	missing := map[string]error{}
	for _, p := range h.used() {
		if _, err := h.Client(p); err != nil {
			missing[p] = err
		}
	}
	return missing
}

// KeyState describes the used providers for the key window. The first one that
// lacks a key is selected.
func (h *clientHolder) KeyState() ui.KeyStatePayload {
	state := ui.KeyStatePayload{Store: platform.LabelsFor(runtime.GOOS).KeyStore}
	cfg := h.config()
	missing := h.Missing()
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, name := range cfg.UsedProviders() {
		p := cfg.Providers[name]
		if state.Selected == "" && missing[name] != nil {
			state.Selected = name
		}
		state.Providers = append(state.Providers, ui.KeyProvider{
			Name: name, Type: p.Type, BaseURL: p.BaseURL, Source: h.clients[name].source, KeyRequired: p.NeedsKey(),
		})
	}
	if state.Selected == "" && len(state.Providers) > 0 {
		state.Selected = state.Providers[0].Name
	}
	return state
}

// SaveKey implements ui.SaveKeyFunc: check the key, store it, use it at once.
// A rejected key is not stored. If the check fails for another reason, the key
// is stored anyway and the message says so.
func (h *clientHolder) SaveKey(name, key string) ui.KeyResultPayload {
	res := ui.KeyResultPayload{Provider: name}
	if key = strings.TrimSpace(key); key == "" {
		res.Message = "No key received. Paste the key and try again."
		return res
	}
	if !slices.Contains(h.used(), name) {
		res.Message = "The config does not use this provider. Nothing was saved."
		return res
	}
	cfg := h.config()
	p := cfg.Providers[name]
	model := firstModel(cfg, name)
	c := newClient(name, p, key)

	ctx, cancel := context.WithTimeout(context.Background(), keyCheckTimeout)
	defer cancel()
	cerr := c.CheckKey(ctx, model)
	if errors.Is(cerr, llm.ErrInvalidKey) {
		res.Message = fmt.Sprintf("%q rejected this key. Nothing was saved.", name)
		return res
	}
	if err := keyStore(name, p).Save(key); err != nil {
		res.Message = "Could not store the key: " + err.Error()
		return res
	}
	h.Reload()
	res.Saved = true
	switch {
	case cerr == nil:
		res.Verified = true
		res.Message = "Saved. The key works."
	case errors.Is(cerr, llm.ErrNotChecked):
		res.Message = "Saved. Not tested: no action uses this provider."
	default:
		slog.Warn("API key stored but not verified", "provider", name, "model", model)
		res.Message = "Saved, but the test failed: " + c.Describe(cerr, model)
	}
	return res
}

// firstModel returns the model of the first action that uses the provider.
func firstModel(cfg *config.Config, provider string) string {
	for _, k := range cfg.ActionKeys() {
		if a, _ := cfg.Action(k); a.Provider == provider {
			return a.Model
		}
	}
	return ""
}
