package platform

import "testing"

// The Windows texts are literal copies: Windows users must not see a change.
func TestLabelsForWindows(t *testing.T) {
	want := Labels{
		HotkeyPrefix: "CapsLock+",
		HotkeyHint:   "CapsLock + a digit",
		Autostart:    "Start with Windows",
		Home:         "tray",
		RemoveEntry:  "Remove from Windows…",
		RemoveTitle:  "Remove Spellcast from Windows",
		RemoveMessage: "Remove: Spellcast does not start with Windows anymore. Your settings and API keys stay.\n\n" +
			"Remove and delete my settings: also deletes the config, the usage totals, the log and the stored API keys.\n\n" +
			"Spellcast quits afterwards. The exe file itself stays: delete it yourself, or run winget uninstall.",
		RemovedTitle: "Removing Spellcast from Windows",
		RemovedBody:  "Spellcast quits now. Then delete spellcast.exe, or run winget uninstall.",
		KeyStore:     "Windows Credential Manager",
	}
	if got := LabelsFor("windows"); got != want {
		t.Errorf("LabelsFor(windows) =\n%+v, want\n%+v", got, want)
	}
}

func TestLabelsForDarwin(t *testing.T) {
	want := Labels{
		HotkeyPrefix: "Control+Option+",
		HotkeyHint:   "Control+Option + a digit",
		Autostart:    "Start at login",
		Home:         "menu bar",
		RemoveEntry:  "Remove Spellcast…",
		RemoveTitle:  "Remove Spellcast",
		RemoveMessage: "Remove: Spellcast does not start at login anymore. Your settings and API keys stay.\n\n" +
			"Remove and delete my settings: also deletes the config, the usage totals, the log and the stored API keys.\n\n" +
			"Spellcast quits afterwards. The app itself stays: move Spellcast.app to the Trash yourself.",
		RemovedTitle: "Removing Spellcast",
		RemovedBody:  "Spellcast quits now. Then move Spellcast.app to the Trash.",
		KeyStore:     "macOS Keychain",
	}
	if got := LabelsFor("darwin"); got != want {
		t.Errorf("LabelsFor(darwin) =\n%+v, want\n%+v", got, want)
	}
}
