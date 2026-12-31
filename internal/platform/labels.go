package platform

// Labels are the texts that differ between the systems.
type Labels struct {
	HotkeyPrefix  string // before the digit
	HotkeyHint    string // in a sentence
	Autostart     string
	Home          string // where the icon is
	RemoveEntry   string
	RemoveTitle   string
	RemoveMessage string
	RemovedTitle  string
	RemovedBody   string
	KeyStore      string // full name of the credential store
}

// removePurge is the part of RemoveMessage that is the same everywhere.
const removePurge = "Remove and delete my settings: also deletes the config, the usage totals, the log and the stored API keys.\n\n"

// LabelsFor returns the texts for a GOOS value.
func LabelsFor(goos string) Labels {
	if goos == "darwin" {
		return Labels{
			HotkeyPrefix: "Control+Option+",
			HotkeyHint:   "Control+Option + a digit",
			Autostart:    "Start at login",
			Home:         "menu bar",
			RemoveEntry:  "Remove Spellcast…",
			RemoveTitle:  "Remove Spellcast",
			RemoveMessage: "Remove: Spellcast does not start at login anymore. Your settings and API keys stay.\n\n" + removePurge +
				"Spellcast quits afterwards. The app itself stays: move Spellcast.app to the Trash yourself.",
			RemovedTitle: "Removing Spellcast",
			RemovedBody:  "Spellcast quits now. Then move Spellcast.app to the Trash.",
			KeyStore:     "macOS Keychain",
		}
	}
	return Labels{
		HotkeyPrefix: "CapsLock+",
		HotkeyHint:   "CapsLock + a digit",
		Autostart:    "Start with Windows",
		Home:         "tray",
		RemoveEntry:  "Remove from Windows…",
		RemoveTitle:  "Remove Spellcast from Windows",
		RemoveMessage: "Remove: Spellcast does not start with Windows anymore. Your settings and API keys stay.\n\n" + removePurge +
			"Spellcast quits afterwards. The exe file itself stays: delete it yourself, or run winget uninstall.",
		RemovedTitle: "Removing Spellcast from Windows",
		RemovedBody:  "Spellcast quits now. Then delete spellcast.exe, or run winget uninstall.",
		KeyStore:     "Windows Credential Manager",
	}
}
