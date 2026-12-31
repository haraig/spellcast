//go:build darwin && cgo

package platform

// New returns the macOS implementation.
// denyList returns the bundle IDs of the apps where Replace is disabled.
func New(denyList func() []string) Platform { return darwinPlatform{denyList: denyList} }

// darwinPlatform gets what it does not implement from stub.
type darwinPlatform struct {
	stub
	denyList func() []string
}

// RemoveNotificationRegistration has nothing to remove on this system.
func RemoveNotificationRegistration(string) error { return nil }
