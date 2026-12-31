package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"spellcast/internal/config"
	"spellcast/internal/platform"
)

var windowsLabels = platform.LabelsFor("windows")

func labels(items []menuItem) []string {
	var out []string
	for _, it := range items {
		if !it.Separator {
			out = append(out, it.Label)
		}
	}
	return out
}

func find(items []menuItem, label string) (menuItem, bool) {
	for _, it := range items {
		if it.Label == label {
			return it, true
		}
	}
	return menuItem{}, false
}

func findID(items []menuItem, id string) bool {
	for _, it := range items {
		if it.ID == id || findID(it.Sub, id) {
			return true
		}
	}
	return false
}

func TestMenuWithoutKey(t *testing.T) {
	m := buildMenu(windowsLabels, menuState{})
	if m[0].ID != "set-key-top" || m[0].Label != "Set API key…" || !m[0].Bold {
		t.Fatalf("first item = %+v, want the bold top Set API key entry", m[0])
	}
	if !m[1].Separator {
		t.Errorf("second item = %+v, want a separator", m[1])
	}
}

func TestMenuWithKey(t *testing.T) {
	m := buildMenu(windowsLabels, menuState{HasKey: true})
	for _, it := range m {
		if it.ID == "set-key-top" {
			t.Fatal("top Set API key entry shown although a key is set")
		}
	}
	settings, _ := find(m, "Settings")
	if !findID(settings.Sub, "set-key") {
		t.Error("Settings has no Set API key entry")
	}
}

func TestMenuKeyFromEnvironmentHasNoTopEntry(t *testing.T) {
	// main sets HasKey for a key from the environment too (the client works).
	if m := buildMenu(windowsLabels, menuState{HasKey: true}); m[0].ID == "set-key-top" {
		t.Fatal("top Set API key entry shown for a working key")
	}
}

func TestMenuActionLines(t *testing.T) {
	m := buildMenu(windowsLabels, menuState{HasKey: true, Actions: []actionLine{{Key: "1", Name: "Proofread"}}})
	if m[0].Label != "CapsLock+1   Proofread" || !m[0].Disabled {
		t.Errorf("action line = %+v", m[0])
	}
	m = buildMenu(windowsLabels, menuState{HasKey: true})
	if m[0].Label != "No actions configured" || !m[0].Disabled {
		t.Errorf("empty action list = %+v", m[0])
	}
}

func TestMenuUsageOnlyWithUsage(t *testing.T) {
	if _, ok := find(buildMenu(windowsLabels, menuState{HasKey: true}), "Usage"); ok {
		t.Error("Usage shown without usage")
	}
	u, ok := find(buildMenu(windowsLabels, menuState{HasKey: true, UsageToday: "Today: 1", UsageMonth: "Month: 2"}), "Usage")
	if !ok {
		t.Fatal("no Usage submenu")
	}
	if got := labels(u.Sub); !reflect.DeepEqual(got, []string{"Today: 1", "Month: 2"}) {
		t.Errorf("Usage sub = %v", got)
	}
	for _, it := range u.Sub {
		if !it.Disabled {
			t.Errorf("usage line %q is clickable", it.Label)
		}
	}
}

func TestMenuOrder(t *testing.T) {
	on := true
	m := buildMenu(windowsLabels, menuState{
		HasKey:     true,
		Actions:    []actionLine{{Key: "1", Name: "Translate"}, {Key: "2", Name: "Rewrite"}},
		UsageToday: "Today", UsageMonth: "Month",
		Autostart: &on,
	})
	want := []string{"CapsLock+1   Translate", "CapsLock+2   Rewrite", "Show last answer", "Usage", "Settings", "Help", "Quit"}
	if got := labels(m); !reflect.DeepEqual(got, want) {
		t.Errorf("top level = %v, want %v", got, want)
	}
	settings, _ := find(m, "Settings")
	if got := labels(settings.Sub); !reflect.DeepEqual(got, []string{"Set API key…", "Open config", "Reload config", "Start with Windows"}) {
		t.Errorf("Settings = %v", got)
	}
	if it, _ := find(settings.Sub, "Start with Windows"); !it.Checkbox || !it.Checked {
		t.Errorf("Start with Windows = %+v, want a checked checkbox", it)
	}
	help, _ := find(m, "Help")
	if got := labels(help.Sub); !reflect.DeepEqual(got, []string{"Open log", "About Spellcast", "Remove from Windows…"}) {
		t.Errorf("Help = %v", got)
	}
}

func TestMenuWithoutAutostartSupport(t *testing.T) {
	settings, _ := find(buildMenu(windowsLabels, menuState{HasKey: true}), "Settings")
	if _, ok := find(settings.Sub, "Start with Windows"); ok {
		t.Error("Start with Windows shown although the platform cannot do it")
	}
}

// The click handlers run on the UI thread. A rebuild on another goroutine holds
// the lock and waits for that thread, so the handlers must not wait for the lock.
func TestRefreshBeforeOpenDoesNotWait(t *testing.T) {
	cfg, err := config.Parse([]byte(config.DefaultYAML))
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	tr := &tray{
		app:       &application.App{},
		icon:      &application.SystemTray{},
		cfg:       cfg,
		autostart: func() bool { reads++; return true },
	}

	tr.refreshBeforeOpen()
	if reads != 1 {
		t.Errorf("autostart state read %d times, want 1", reads)
	}

	tr.mu.Lock()
	defer tr.mu.Unlock()
	done := make(chan struct{})
	go func() {
		defer close(done)
		tr.refreshBeforeOpen()
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("refreshBeforeOpen waits for a running rebuild")
	}
	if reads != 1 {
		t.Errorf("menu rebuilt without the lock")
	}
}

func TestMenuUsesTheLabelsOfTheSystem(t *testing.T) {
	on := true
	m := buildMenu(platform.LabelsFor("darwin"), menuState{HasKey: true, Actions: []actionLine{{Key: "1", Name: "Translate"}}, Autostart: &on})
	if m[0].Label != "Control+Option+1   Translate" {
		t.Errorf("action line = %q", m[0].Label)
	}
	settings, _ := find(m, "Settings")
	if _, ok := find(settings.Sub, "Start at login"); !ok {
		t.Errorf("Settings = %v", labels(settings.Sub))
	}
	help, _ := find(m, "Help")
	if _, ok := find(help.Sub, "Remove Spellcast…"); !ok {
		t.Errorf("Help = %v", labels(help.Sub))
	}
}

func TestMenuAccessEntry(t *testing.T) {
	if findID(buildMenu(windowsLabels, menuState{}), "access") {
		t.Error("access entry shown although nothing is missing")
	}
	m := buildMenu(windowsLabels, menuState{AccessMissing: true})
	if m[0].ID != "access" || m[0].Label != "Allow Accessibility…" || m[1].ID != "set-key-top" || !m[2].Separator {
		t.Errorf("menu starts with %+v, want access, set key, separator", m[:3])
	}
	m = buildMenu(windowsLabels, menuState{AccessMissing: true, HasKey: true})
	if m[0].ID != "access" || !m[1].Separator {
		t.Errorf("menu starts with %+v, want access, separator", m[:2])
	}
}

func TestNotificationTexts(t *testing.T) {
	mac := platform.LabelsFor("darwin")
	for _, tt := range []struct{ got, want string }{
		{noAnswerText(windowsLabels), "There is no answer yet. Select text and press CapsLock + a digit."},
		{firstStartText(windowsLabels), "Spellcast is running in the tray. Select text and press CapsLock+1."},
		{noAnswerText(mac), "There is no answer yet. Select text and press Control+Option + a digit."},
		{firstStartText(mac), "Spellcast is running in the menu bar. Select text and press Control+Option+1."},
	} {
		if tt.got != tt.want {
			t.Errorf("got %q, want %q", tt.got, tt.want)
		}
	}
}
