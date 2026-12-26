package llm

import (
	"errors"
	"os"
	"strings"

	"github.com/zalando/go-keyring"
)

// keyringService is the name of all Spellcast entries in the OS credential
// store (Windows Credential Manager).
const keyringService = "spellcast"

// SourceCredentialStore says that a key came from the OS credential store. The
// other possible source is the name of the environment variable.
const SourceCredentialStore = "credential store"

// ErrNoAPIKey means neither the credential store nor the environment has a key.
var ErrNoAPIKey = errors.New("no API key")

// ErrInvalidKey means the provider rejected the key.
var ErrInvalidKey = errors.New("the provider rejected the key")

// ErrNotChecked means there was no way to check a key.
var ErrNotChecked = errors.New("the key was not checked")

// KeyStore is where the API key of one provider lives.
type KeyStore struct {
	Provider string // the name of the provider in the config
	Env      string // the environment variable that is used without a stored key; "" for none
}

// user is the user name of the entry in the credential store.
func (s KeyStore) user() string { return s.Provider + "-api-key" }

// Load returns the API key and where it came from. The credential store wins
// over the environment variable. The key is never logged.
func (s KeyStore) Load() (key, source string, err error) {
	k, kerr := keyring.Get(keyringService, s.user())
	if kerr == nil && strings.TrimSpace(k) != "" {
		return strings.TrimSpace(k), SourceCredentialStore, nil
	}
	if s.Env != "" {
		if k := strings.TrimSpace(os.Getenv(s.Env)); k != "" {
			return k, s.Env, nil
		}
	}
	if kerr != nil && !errors.Is(kerr, keyring.ErrNotFound) {
		return "", "", kerr // the store itself failed: tell the caller
	}
	return "", "", ErrNoAPIKey
}

// Save stores the key in the credential store.
func (s KeyStore) Save(key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("the key is empty")
	}
	return keyring.Set(keyringService, s.user(), key)
}

// DeleteAllKeys removes the keys of all providers from the credential store,
// also of those that are no longer in the config. No keys are not an error.
func DeleteAllKeys() error {
	if err := keyring.DeleteAll(keyringService); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return err
	}
	return nil
}
