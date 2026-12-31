package platform

import (
	"os"
	"path/filepath"
	"runtime"
)

// LocalDataDir returns the folder for what the machine can recreate, such as
// the log. The settings are in config.Dir.
func LocalDataDir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	home := ""
	if runtime.GOOS == "darwin" {
		if home, err = os.UserHomeDir(); err != nil {
			return "", err
		}
	}
	return localDataDirFor(runtime.GOOS, home, cache), nil
}

// localDataDirFor avoids ~/Library/Caches on macOS: the system may empty it.
func localDataDirFor(goos, home, cache string) string {
	if goos == "darwin" {
		return filepath.Join(home, "Library", "Logs", "spellcast")
	}
	return filepath.Join(cache, "spellcast")
}
