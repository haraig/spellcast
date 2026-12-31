package platform

import (
	"path/filepath"
	"testing"
)

func TestLocalDataDirFor(t *testing.T) {
	home, cache := filepath.Join("h", "me"), filepath.Join("h", "cache")
	for goos, want := range map[string]string{
		"windows": filepath.Join(cache, "spellcast"),
		"linux":   filepath.Join(cache, "spellcast"),
		"darwin":  filepath.Join(home, "Library", "Logs", "spellcast"), // the system may empty ~/Library/Caches
	} {
		if got := localDataDirFor(goos, home, cache); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}
