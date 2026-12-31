//go:build !windows && !(darwin && cgo)

package platform

// New returns a stub: this system is not supported. macOS without cgo gets it
// too, so the shared code can be checked for macOS on every system.
func New(denyList func() []string) Platform { return stub{} }

// RemoveNotificationRegistration has nothing to remove on this system.
func RemoveNotificationRegistration(string) error { return nil }
