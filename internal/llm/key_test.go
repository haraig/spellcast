package llm

import (
	"errors"
	"testing"

	"github.com/zalando/go-keyring"
)

var testKey = KeyStore{Provider: "test", Env: "SPELLCAST_TEST_API_KEY"}

func TestLoadKey(t *testing.T) {
	keyring.MockInit()
	t.Setenv(testKey.Env, "")
	if _, _, err := testKey.Load(); !errors.Is(err, ErrNoAPIKey) {
		t.Fatalf("err = %v, want ErrNoAPIKey", err)
	}

	t.Setenv(testKey.Env, "env-key")
	if k, src, err := testKey.Load(); err != nil || k != "env-key" || src != testKey.Env {
		t.Errorf("env: %q %q %v", k, src, err)
	}

	if err := testKey.Save("  stored-key \n"); err != nil {
		t.Fatal(err)
	}
	// The credential store wins over the environment variable.
	if k, src, err := testKey.Load(); err != nil || k != "stored-key" || src != SourceCredentialStore {
		t.Errorf("store: %q %q %v", k, src, err)
	}

	if err := testKey.Save("  "); err == nil {
		t.Error("an empty key must not be saved")
	}
}

func TestLoadKeyStoreFailure(t *testing.T) {
	keyring.MockInitWithError(errors.New("store unavailable"))
	t.Cleanup(keyring.MockInit)

	t.Setenv(testKey.Env, "env-key")
	if k, _, err := testKey.Load(); err != nil || k != "env-key" {
		t.Errorf("env fallback when the store fails: %q %v", k, err)
	}
	t.Setenv(testKey.Env, "")
	if _, _, err := testKey.Load(); err == nil || errors.Is(err, ErrNoAPIKey) {
		t.Errorf("err = %v, want the store error", err)
	}
}

func TestDeleteAllKeys(t *testing.T) {
	keyring.MockInit()
	t.Setenv(testKey.Env, "")
	if err := DeleteAllKeys(); err != nil {
		t.Errorf("no keys: %v", err)
	}
	other := KeyStore{Provider: "other"}
	for _, s := range []KeyStore{testKey, other} {
		if err := s.Save("stored-key"); err != nil {
			t.Fatal(err)
		}
	}
	if err := DeleteAllKeys(); err != nil {
		t.Fatal(err)
	}
	for _, s := range []KeyStore{testKey, other} {
		if _, _, err := s.Load(); !errors.Is(err, ErrNoAPIKey) {
			t.Errorf("%s: err = %v, want ErrNoAPIKey", s.Provider, err)
		}
	}
}

// Keys that version 0.1.0 stored are found under this name.
func TestKeyNameInTheStore(t *testing.T) {
	keyring.MockInit()
	if err := keyring.Set("spellcast", "anthropic-api-key", "old"); err != nil {
		t.Fatal(err)
	}
	if k, _, err := (KeyStore{Provider: "anthropic"}).Load(); err != nil || k != "old" {
		t.Errorf("key = %q, %v", k, err)
	}
}

func TestKeyStoresAreSeparate(t *testing.T) {
	keyring.MockInit()
	other := KeyStore{Provider: "other", Env: "SPELLCAST_TEST_OTHER_KEY"}
	if err := testKey.Save("one"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.Load(); !errors.Is(err, ErrNoAPIKey) {
		t.Errorf("err = %v, want ErrNoAPIKey", err)
	}
}
