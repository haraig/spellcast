package main

import "strings"

// Set at build time with -ldflags "-X main.version=… -X main.commit=… -X main.commitDate=…"
// (see build/windows/Taskfile.yml). Empty in a plain go build.
var (
	version    string // git describe: a tag, or the short SHA if there is no tag
	commit     string // short SHA
	commitDate string // date of the commit, YYYY-MM-DD
)

// versionText is the version line shown to the user, for example
// "Version v0.1.0 (abc1234)". A version that already contains the commit is shown
// alone. Without build information it is "Version dev".
func versionText(version, commit string) string {
	if version == "" {
		return "Version dev"
	}
	if commit == "" || strings.Contains(version, commit) {
		return "Version " + version
	}
	return "Version " + version + " (" + commit + ")"
}

// commitDateText is the line with the commit date in the About window. It is
// empty without build information.
func commitDateText(date string) string {
	if date == "" {
		return ""
	}
	return "Last change: " + date
}
