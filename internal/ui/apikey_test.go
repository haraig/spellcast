package ui

import "testing"

func TestKeyFromEvent(t *testing.T) {
	tests := []struct {
		name          string
		data          any
		provider, key string
	}{
		{"map", map[string]any{"provider": "anthropic", "key": "sk-1"}, "anthropic", "sk-1"},
		{"wrapped in a list", []any{map[string]any{"provider": "work", "key": "sk-2"}}, "work", "sk-2"},
		{"no provider", map[string]any{"key": "sk-3"}, "", "sk-3"},
		{"no key", map[string]any{"provider": "anthropic"}, "anthropic", ""},
		{"wrong type", map[string]any{"provider": 1, "key": 5}, "", ""},
		{"nil", nil, "", ""},
		{"string", "sk-3", "", ""},
		{"empty list", []any{}, "", ""},
	}
	for _, tt := range tests {
		if p, k := keyFromEvent(tt.data); p != tt.provider || k != tt.key {
			t.Errorf("%s: got (%q, %q), want (%q, %q)", tt.name, p, k, tt.provider, tt.key)
		}
	}
}

func TestIDFromEvent(t *testing.T) {
	tests := []struct {
		name string
		data any
		want uint64
		ok   bool
	}{
		{"map", map[string]any{"id": float64(7)}, 7, true},
		{"wrapped in a list", []any{map[string]any{"id": float64(12)}}, 12, true},
		{"missing", map[string]any{}, 0, false},
		{"negative", map[string]any{"id": float64(-1)}, 0, false},
		{"wrong type", map[string]any{"id": "7"}, 0, false},
		{"nil", nil, 0, false},
	}
	for _, tt := range tests {
		got, ok := idFromEvent(tt.data)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%s: got (%d, %v), want (%d, %v)", tt.name, got, ok, tt.want, tt.ok)
		}
	}
}

func TestKeyWindowHeight(t *testing.T) {
	for n, want := range map[int]int{0: 400, 1: 400, 2: 424, 5: 496, 9: 496} {
		if got := keyWindowHeightFor(KeyStatePayload{Providers: make([]KeyProvider, n)}); got != want {
			t.Errorf("%d providers: height = %d, want %d", n, got, want)
		}
	}
}
