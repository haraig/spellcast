package spellcast

import _ "embed"

// TrayIcon is the icon in the menu bar: a template image, black on transparent.
//
//go:embed build/trayicon-mac.png
var TrayIcon []byte

// TrayIconIsTemplate tells whether the system colors the icon itself.
const TrayIconIsTemplate = true
