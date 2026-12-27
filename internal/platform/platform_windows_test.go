//go:build windows

package platform

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestKeyInputSize(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("INPUT is 40 bytes on 64-bit Windows only")
	}
	if got := unsafe.Sizeof(keyInput{}); got != 40 {
		t.Fatalf("sizeof(keyInput) = %d, SendInput needs 40", got)
	}
}

func TestCanReplace(t *testing.T) {
	deny := []string{"WindowsTerminal.exe", "mintty.exe"}
	p := windowsPlatform{denyList: func() []string { return deny }}

	// A real window that exists: the desktop.
	desktop, _, _ := user32.NewProc("GetDesktopWindow").Call()

	tests := []struct {
		name   string
		target Target
		want   bool
		reason string
	}{
		{"ok", Target{App: "NOTEPAD.EXE", Handle: desktop}, true, ""},
		{"no source app known", Target{Handle: desktop}, true, ""},
		{"denied, same case", Target{App: "WindowsTerminal.exe", Handle: desktop}, false, "Replace is disabled in WindowsTerminal.exe."},
		{"denied, other case", Target{App: "MINTTY.EXE", Handle: desktop}, false, "Replace is disabled in MINTTY.EXE."},
		{"no handle", Target{App: "NOTEPAD.EXE"}, false, "The source window is unknown."},
		{"closed window", Target{App: "NOTEPAD.EXE", Handle: 0x7FFFFFF0}, false, "The source window was closed."},
	}
	for _, tt := range tests {
		ok, reason := p.CanReplace(tt.target)
		if ok != tt.want || reason != tt.reason {
			t.Errorf("%s: got (%v, %q), want (%v, %q)", tt.name, ok, reason, tt.want, tt.reason)
		}
	}

	deny = nil // the list is read on every call: a config reload applies at once
	if ok, _ := p.CanReplace(Target{App: "WindowsTerminal.exe", Handle: desktop}); !ok {
		t.Error("an empty deny list must allow everything")
	}
}

func TestReplaceTargetGone(t *testing.T) {
	p := windowsPlatform{}
	if err := p.Replace(t.Context(), Target{Handle: 0x7FFFFFF0}, "x", ""); err != ErrTargetGone {
		t.Errorf("err = %v, want ErrTargetGone", err)
	}
}

// formatsOnClipboard lists the formats on the clipboard.
func formatsOnClipboard(t *testing.T) map[uint32]bool {
	t.Helper()
	if err := openClipboard(); err != nil {
		t.Fatal(err)
	}
	defer closeClipboard()
	got := map[uint32]bool{}
	var f uint32
	for {
		n, _, _ := procEnumClipboardFormats.Call(uintptr(f))
		f = uint32(n)
		if f == 0 {
			return got
		}
		got[f] = true
	}
}

// This test uses the real clipboard: it saves the current content and puts it back.
func TestClipboardRoundTrip(t *testing.T) {
	orig, err := readSnapshot()
	if err != nil {
		t.Skipf("clipboard not available: %v", err)
	}
	t.Cleanup(func() { _ = restoreSnapshot(orig) })

	// The user's content: text plus a private format.
	p, _ := windows.UTF16PtrFromString("SpellcastTestFormat")
	custom, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(p)))
	customData := []byte{1, 2, 3, 4, 5, 0, 255}
	text, _ := utf16Bytes("Grüße 👋")
	if err := openClipboard(); err != nil {
		t.Fatal(err)
	}
	procEmptyClipboard.Call()
	if err := setData(cfUnicodeText, text); err != nil {
		t.Fatal(err)
	}
	if err := setData(uint32(custom), customData); err != nil {
		t.Fatal(err)
	}
	closeClipboard()

	snap, err := readSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Incomplete {
		t.Error("snapshot incomplete")
	}
	var gotCustom []byte
	for _, it := range snap.Items {
		if it.Format == uint32(custom) {
			gotCustom = it.Data
		}
		if skipFormat(it.Format) {
			t.Errorf("format %d should not be saved", it.Format)
		}
	}
	if !bytes.Equal(gotCustom, customData) {
		t.Fatalf("custom format in snapshot = %v, want %v", gotCustom, customData)
	}

	// Our result replaces everything and is marked for "no history, no cloud".
	seq, err := writeText("RESULT\r\nline two")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := clipboardText(); !ok || got != "RESULT\r\nline two" {
		t.Errorf("clipboard text = %q, %v", got, ok)
	}
	if seq == 0 || clipboardSequence() != seq {
		t.Errorf("sequence number: stored %d, now %d", seq, clipboardSequence())
	}
	formats := formatsOnClipboard(t)
	if formats[uint32(custom)] {
		t.Error("old private format must be gone after writeText")
	}
	if !formats[fmtCanHistory] || !formats[fmtExcludeMonitor] || !formats[fmtCanCloud] {
		t.Errorf("history/cloud exclusion formats missing: %v", formats)
	}

	// Restore brings the user's content back.
	if err := restoreSnapshot(snap); err != nil {
		t.Fatal(err)
	}
	if got, ok := clipboardText(); !ok || got != "Grüße 👋" {
		t.Errorf("restored text = %q, %v", got, ok)
	}
	back, err := readSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var backCustom []byte
	for _, it := range back.Items {
		if it.Format == uint32(custom) {
			backCustom = it.Data
		}
	}
	if !bytes.Equal(backCustom, customData) {
		t.Errorf("restored custom format = %v, want %v", backCustom, customData)
	}
}

func TestWriteContentWithHTML(t *testing.T) {
	old, err := readSnapshot()
	if err != nil {
		t.Skip("clipboard not available:", err)
	}
	t.Cleanup(func() { _ = restoreSnapshot(old) })

	if _, err := writeContent("**fett**", "<p><strong>fett</strong></p>"); err != nil {
		t.Fatal(err)
	}
	if got, ok := clipboardText(); !ok || got != "**fett**" {
		t.Errorf("plain text = %q, %v", got, ok)
	}
	snap, err := readSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var html []byte
	for _, it := range snap.Items {
		if it.Format == fmtHTML {
			html = it.Data
		}
	}
	if !bytes.Contains(html, []byte("<!--StartFragment--><p><strong>fett</strong></p><!--EndFragment-->")) {
		t.Errorf("HTML Format = %q", html)
	}
	if !formatsOnClipboard(t)[fmtCanHistory] {
		t.Error("history exclusion missing")
	}
}

func TestWriteTextRejectsNUL(t *testing.T) {
	if _, err := writeText("a\x00b"); err == nil {
		t.Error("text with a NUL cannot be put on the clipboard as is")
	}
}

// useTestAutostart switches to another value name: the real "Spellcast" entry
// is never touched.
func useTestAutostart(t *testing.T) {
	t.Helper()
	old := autostartKey
	autostartKey = "SpellcastTestAutostart"
	t.Cleanup(func() {
		_ = windowsPlatform{}.SetAutostart(false)
		autostartKey = old
	})
}

// setStartupApproved writes what Windows records for the entry.
func setStartupApproved(t *testing.T, data []byte) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, startupApprovedKeyPath, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = k.Close() }()
	if err := k.SetBinaryValue(autostartKey, data); err != nil {
		t.Fatal(err)
	}
}

func setRunValue(t *testing.T, value string) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = k.Close() }()
	if err := k.SetStringValue(autostartKey, value); err != nil {
		t.Fatal(err)
	}
}

func autostartValueExists(t *testing.T, keyPath string) bool {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = k.Close() }()
	_, _, err = k.GetValue(autostartKey, nil)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

func TestAutostart(t *testing.T) {
	useTestAutostart(t)

	p := windowsPlatform{}
	if err := p.SetAutostart(false); err != nil { // removing a missing value is fine
		t.Fatalf("disable when absent: %v", err)
	}
	if p.AutostartEnabled() {
		t.Fatal("enabled before it was set")
	}
	if err := p.SetAutostart(true); err != nil {
		t.Fatal(err)
	}
	if !p.AutostartEnabled() {
		t.Error("not enabled after SetAutostart(true)")
	}
	if err := p.SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	if p.AutostartEnabled() {
		t.Error("still enabled after SetAutostart(false)")
	}
}

func TestAutostartTurnedOffInWindows(t *testing.T) {
	useTestAutostart(t)
	p := windowsPlatform{}
	if err := p.SetAutostart(true); err != nil {
		t.Fatal(err)
	}

	setStartupApproved(t, []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if !p.AutostartEnabled() {
		t.Error("not enabled although Windows records it as enabled")
	}
	setStartupApproved(t, []byte{3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8})
	if p.AutostartEnabled() {
		t.Error("enabled although it is turned off in Windows")
	}

	if err := p.SetAutostart(true); err != nil {
		t.Fatal(err)
	}
	if !p.AutostartEnabled() {
		t.Error("SetAutostart(true) does not turn it on again")
	}
	if autostartValueExists(t, startupApprovedKeyPath) {
		t.Error("SetAutostart(true) leaves the StartupApproved value")
	}

	setStartupApproved(t, []byte{3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	if err := p.SetAutostart(false); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{runKeyPath, startupApprovedKeyPath} {
		if autostartValueExists(t, path) {
			t.Errorf("SetAutostart(false) leaves the value under %s", path)
		}
	}
}

func TestAutostartPath(t *testing.T) {
	useTestAutostart(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "spellcast.exe")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, value string
		want        bool
	}{
		{"this exe", `"` + exe + `"`, true},
		{"other case", `"` + strings.ToUpper(exe) + `"`, true},
		{"without quotes", exe, true},
		{"another copy", `"` + other + `"`, false},
		{"missing file", `"` + other + `.gone"`, false},
		{"empty", "", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := os.Stat(strings.ToUpper(exe)); tt.name == "other case" && err != nil {
				t.Skip("the test program is on a case-sensitive file system (WSL)")
			}
			setRunValue(t, tt.value)
			if got := (windowsPlatform{}).AutostartEnabled(); got != tt.want {
				t.Errorf("AutostartEnabled() = %v for %s, want %v", got, tt.value, tt.want)
			}
		})
	}
}

func TestStartupDisabled(t *testing.T) {
	for _, tt := range []struct {
		data []byte
		want bool
	}{
		{nil, false},
		{[]byte{}, false},
		{[]byte{1}, true},
		{[]byte{2, 0, 0, 0}, false},
		{[]byte{3, 0, 0, 0}, true},
	} {
		if got := startupDisabled(tt.data); got != tt.want {
			t.Errorf("startupDisabled(%v) = %v, want %v", tt.data, got, tt.want)
		}
	}
}
