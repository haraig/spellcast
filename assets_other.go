//go:build !darwin

package spellcast

import _ "embed"

// TrayIcon is the icon in the notification area.
//
//go:embed build/appicon.png
var TrayIcon []byte

// TrayIconIsTemplate tells whether the system colors the icon itself.
const TrayIconIsTemplate = false
