package spellcast

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// The Go module and the npm package of Wails belong together. Dependabot
// updates only the Go module, see docs/how-to/upgrade-wails.md.
func TestWailsVersionsMatch(t *testing.T) {
	goMod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s*(?:require )?github\.com/wailsapp/wails/v3 v(\S+)`).FindSubmatch(goMod)
	if m == nil {
		t.Fatal("go.mod does not require github.com/wailsapp/wails/v3")
	}
	want := string(m[1])

	const runtime = "@wailsio/runtime"
	var pkg struct{ Dependencies map[string]string }
	readJSON(t, "frontend/package.json", &pkg)
	var lock struct {
		Packages map[string]struct{ Version string }
	}
	readJSON(t, "frontend/package-lock.json", &lock)

	for file, got := range map[string]string{
		"package.json":      pkg.Dependencies[runtime],
		"package-lock.json": lock.Packages["node_modules/"+runtime].Version,
	} {
		if got != want {
			t.Errorf("frontend/%s has %s %q, but go.mod has Wails %q. Run: npm --prefix frontend install --save-exact %s@%s",
				file, runtime, got, want, runtime, want)
		}
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
