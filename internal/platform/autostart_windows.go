//go:build windows

package platform

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

	// startupApprovedKeyPath is where Windows records that the user turned an
	// entry of the Run key off or on, in Task Manager or in the Windows settings.
	startupApprovedKeyPath = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

// autostartKey is the value name under the Run and StartupApproved keys. A
// variable only so that the test can use another name and never touch the
// user's real setting.
var autostartKey = "Spellcast"

// AutostartEnabled reports whether Windows starts this executable at logon: the
// Run entry exists, points to this executable, and is not turned off in Windows.
func (windowsPlatform) AutostartEnabled() bool {
	run, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = run.Close() }()
	command, _, err := run.GetStringValue(autostartKey)
	if err != nil || !isThisExecutable(strings.Trim(command, `"`)) {
		return false
	}

	approved, err := registry.OpenKey(registry.CURRENT_USER, startupApprovedKeyPath, registry.QUERY_VALUE)
	if err != nil {
		return true // nothing recorded
	}
	defer func() { _ = approved.Close() }()
	data, _, err := approved.GetBinaryValue(autostartKey)
	return err != nil || !startupDisabled(data)
}

// isThisExecutable compares files, not strings: the same file can have other
// upper and lower case, a short name, or a symlink (WinGet).
func isThisExecutable(path string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	own, err := os.Stat(exe)
	if err != nil {
		return false
	}
	entry, err := os.Stat(path)
	return err == nil && os.SameFile(own, entry)
}

// startupDisabled reads a StartupApproved value. Microsoft does not document
// the format: the lowest bit of the first byte is set when the entry is off.
func startupDisabled(data []byte) bool {
	return len(data) > 0 && data[0]&1 != 0
}

// SetAutostart adds or removes the entry in HKCU\...\Run for this executable.
// Both ways it deletes what Windows recorded under StartupApproved: enabling
// also undoes a "disabled" from Task Manager, and disabling leaves nothing
// behind. A new user profile may have no Run key yet: enabling creates it.
func (windowsPlatform) SetAutostart(enabled bool) error {
	if !enabled {
		return errors.Join(deleteAutostartValue(runKeyPath), deleteAutostartValue(startupApprovedKeyPath))
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("cannot open the Run key: %w", err)
	}
	defer func() { _ = k.Close() }()
	if err := k.SetStringValue(autostartKey, `"`+exe+`"`); err != nil {
		return fmt.Errorf("cannot write the Run value: %w", err)
	}
	return deleteAutostartValue(startupApprovedKeyPath)
}

// deleteAutostartValue removes the value from a key. A missing key or value is fine.
func deleteAutostartValue(keyPath string) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot open %s: %w", keyPath, err)
	}
	defer func() { _ = k.Close() }()
	if err := k.DeleteValue(autostartKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("cannot delete the value under %s: %w", keyPath, err)
	}
	return nil
}
