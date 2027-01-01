# Plan: Spellcast for macOS

> **Start from release 0.2.0 (2027-01-01) or later.** The shared groundwork and the build of the app bundle are part of it. In your clone, `git describe --tags` must show `v0.2.0` or a later version. A fork may lack the tags: run `git fetch --tags https://github.com/haraig/spellcast.git` first.

A plan for a developer with a Mac who implements and verifies the macOS version of Spellcast with Claude. It describes the code of release 0.2.0 (Wails 3.2.0, Go 1.27). You need no other document than this one and the files in this repo.

**Goal:** the same features on macOS, from the same repo, with the same config format. **The Windows version keeps its behavior.**

**Not part of this plan:** Linux, the App Store, an Apple Developer ID (see [Later](#11-later)), new features.

Contents: [1 How to work](#1-how-to-work-with-this-plan) | [2 Result](#2-what-the-result-looks-like) | [3 Windows](#3-windows-must-not-change) | [4 Decisions](#4-decisions) | [5 Mac setup](#5-set-up-the-mac) | [6 First start and spikes](#6-first-start-and-spikes) | [7 Steps](#7-the-steps) | [8 Platform reference](#8-reference-the-platform-methods-on-macos) | [9 Checklists](#9-manual-checklists) | [10 Maintainer](#10-tasks-of-the-maintainer) | [11 Later](#11-later) | [12 Sources](#12-sources)

## 1. How to work with this plan

Two people: the **implementer** (you, with a Mac) and the **maintainer** (owns the repo, has Windows, no Mac).

1. Read [AGENTS.md](../AGENTS.md), [CONTRIBUTING.md](../CONTRIBUTING.md) and the [architecture overview](../docs/explanation/architecture.md). Claude Code loads `AGENTS.md` by itself.
2. Fork the repo and clone the fork. [Set up the Mac](#5-set-up-the-mac).
3. Do the [first start](#first-start-of-the-app): nobody has started the app on a Mac yet.
4. Do the [spikes](#spikes). They decide between the main way and the fallbacks. Post the results in the tracking issue.
5. Read [what is already there](#what-is-already-there), then implement the [steps](#7-the-steps) in order. One branch and one pull request each. Every pull request leaves `main` working on Windows.
6. Before each pull request: `task check` and the matching part of the [Mac checklist](#mac-checklist).
7. Each pull request names its sub-issue (`Closes #<number>`) and corrects this plan where it turned out to be wrong.

A prompt to start each session with:

```text
Read AGENTS.md and plans/macos.md. We work on step <n> of the plan. Look at the current code
first: the plan may be older than the code. Work test-first. Do not change Windows behavior:
section 3 has the rules. You may commit on the branch of this step, but do not push.
Things marked "verify" are not proven: test them on this Mac and tell me the result.
Stop and ask me for every manual check in the running app.
```

How sure is a statement? Facts about this repo and about Wails were checked in the source code. **Everything about the behavior of macOS itself was not tested**, because this plan was written without a Mac. The important ones are marked **verify**.

### Progress

The tracking issue has one sub-issue per step: [issues with the label `macos`](https://github.com/haraig/spellcast/issues?q=label%3Amacos).

## 2. What the result looks like

| Topic | Windows | macOS |
|---|---|---|
| Home of the app | Tray icon | Menu bar icon (one color), no Dock icon |
| Hotkey | CapsLock + 1-9 | Control+Option + 1-9; CapsLock + 1-9 with an optional Karabiner-Elements rule |
| Permission | None | **Accessibility**, allowed once by the user |
| Result window | At the text cursor or the mouse, on top of the source window | The same, as a floating panel. The source app stays active |
| Copy | Ctrl+Insert, then Ctrl+C | Accessibility API, then Cmd+C |
| Paste | Ctrl+V | Cmd+V |
| Keys in the window | Ctrl+Enter, Ctrl+C, Ctrl+D, Esc | Cmd+Enter, Cmd+C, Cmd+D, Esc |
| API keys | Credential Manager | Keychain |
| Autostart | "Start with Windows" | "Start at login" |
| Settings | `%AppData%\spellcast` | `~/Library/Application Support/spellcast` |
| Log | `%LocalAppData%\spellcast` | `~/Library/Logs/spellcast` |
| Download | exe, zip | zip with `Spellcast.app`, universal, macOS 13 or later |

First start for a user:

1. Unpack the zip, move `Spellcast.app` to Applications, open it. macOS blocks it, because it is not notarized. The user allows it in **System Settings > Privacy & Security > Open Anyway**.
2. The wand appears in the menu bar. macOS asks whether Spellcast may send notifications.
3. The first menu entry is **Allow Accessibility...**. It opens the system prompt. After the user allows it, the entry disappears.
4. **Set API key...**, as on Windows.
5. Select text, press Control+Option+1.

Known differences, accepted:

- The window follows the source **app**. Switching between two windows of the same app does not move the result window behind.
- Error messages from `internal/core` and `internal/llm` say "tray menu" on both systems.

## 3. Windows must not change

- **No functional change in `*_windows.go` and `build/windows/`.** Only new methods that an interface needs, and those do nothing.
- The Windows texts stay **word for word**. `internal/platform/labels_test.go` has the exact texts and runs on every OS.
- The single-instance ID `com.spellcast.app` in `cmd/spellcast/main.go` stays. It has nothing to do with the bundle ID of the Mac app.
- `application.WindowsOptions` stays as it is. The `Mac` options of a Wails window are ignored on Windows.
- `build/windows/icon.ico` stays byte-identical. CI fails if the Windows build changes it: a changed file breaks the version of a release.
- Existing `config.yaml` files keep loading: no renamed or removed key.
- The Windows release job and its three assets stay as they are.
- **Keep changes to shared code small**, and name them in the pull request. Shared is everything except `*_darwin.*` files and `build/darwin`. The maintainer runs the [Windows checklist](#windows-checklist) before merging such a pull request.

The only change that Windows users will see: newly created config files have a longer `darwin` deny list ([step 3](#step-3-refactor-add-replace-on-macos)).

## 4. Decisions

| # | Decision | Why |
|---|---|---|
| 1 | Hotkey Control+Option + digit | CapsLock is a toggle on a Mac: an app gets no reliable key-up, so it cannot be a held modifier. Control+Option+digit needs no permission and no extra tool. Since macOS 15, shortcuts with only Option or Option+Shift are refused; Control makes it valid |
| 2 | Optional [Karabiner-Elements](https://karabiner-elements.pqrs.org/) rule: CapsLock + digit sends Control+Option + digit | The same feel as on Windows, without code in Spellcast |
| 3 | Hotkeys and login item through Wails (`GlobalShortcut`, `Autostart`), called with `application.Get()` in the darwin files | Both exist in Wails 3.2.0. Shortcuts use Carbon `RegisterEventHotKey`, the login item uses `SMAppService` |
| 4 | Everything else in Objective-C through cgo, build tag `darwin && cgo` | cgo is the default backend of Wails on macOS. Without cgo the stub is used, so the maintainer can check the shared code from Linux with `CGO_ENABLED=0 -tags purego` |
| 5 | The result window is a **non-activating panel** | The source app stays active and keeps its selection. Replace then does not have to bring it back, which macOS 14 and later makes hard |
| 6 | Remember the source **window**, not only the process | `Target.Handle` is the PID. Without the window, Replace could paste into another window of the same app |
| 7 | Bundle ID `com.haraig.spellcast` | Permissions, login item and keychain prompts depend on it, so it must be right from the first release and never change after it. The maintainer owns `haraig.com`. `com.spellcast.app` in the template is a domain the project does not own |
| 8 | One self-signed certificate for all releases | macOS ties the Accessibility permission to the signature. An ad-hoc signature changes with every build, and users would have to allow it again after each update |
| 9 | macOS 13 or later, universal binary | Go 1.27 needs macOS 13. One download for Apple Silicon and Intel |

## 5. Set up the Mac

Follow [Set up the development environment](../docs/how-to/set-up-dev-environment.md), with these differences:

```bash
xcode-select --install                 # clang and the macOS SDK, for cgo
brew install go bash                   # bash 5: scripts/gen-notices.sh uses mapfile, macOS has bash 3.2
go install github.com/go-task/task/v3/cmd/task@v3.54.0
# in the repo:
go install "github.com/wailsapp/wails/v3/cmd/wails3@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)"
```

Install Node.js 24, golangci-lint, govulncheck and lefthook as described there. Make sure Homebrew's `bash` comes before `/bin/bash` on the PATH.

Check the starting point. Everything here must pass before you change anything:

```bash
GOOS=windows task build                # bin/spellcast.exe
task check
CGO_ENABLED=0 go vet -tags purego ./...
task package                           # bin/Spellcast.app
```

On a Mac, `task test` (part of `task check`) runs all Go tests for macOS and only vets the Windows build. CI runs the Windows tests.

### A signing certificate for development

Without it you must allow Accessibility again after every build.

1. Keychain Access > Certificate Assistant > Create a Certificate. Name `Spellcast Dev`, type **Self-Signed Root**, certificate type **Code Signing**.
2. `export SPELLCAST_SIGN_IDENTITY="Spellcast Dev"` before `task package` or `task run`.
3. Check: `codesign -d -r- bin/Spellcast.app` shows `certificate leaf` or `certificate root`, not `cdhash`.

`task package` builds `bin/Spellcast.app` with the bundle ID `com.haraig.spellcast`. `task run` starts `bin/Spellcast.dev.app` with `com.haraig.spellcast.dev`. macOS treats them as two apps: each needs its own permission.

If the permission looks active in System Settings but the app does not have it, reset it and allow it again:

```bash
tccutil reset Accessibility com.haraig.spellcast       # or com.haraig.spellcast.dev
```

## 6. First start and spikes

### First start of the app

CI builds, signs and tests the bundle on a Mac runner, but nobody has seen the app run. Check this first, and fix what does not work in a small pull request of its own:

- [ ] `task package`, then `open bin/Spellcast.app`: the wand is in the menu bar, there is no Dock icon
- [ ] The wand is easy to see in a light and in a dark menu bar
- [ ] The menu opens with a left and a right click, and shows `Control+Option+1`
- [ ] **Help** > **About Spellcast** shows the version and, below it, the date of the commit (**Last change**)
- [ ] **Set API key...** names the macOS Keychain, accepts Cmd+V and stores the key. Cmd+V needs the default application menu of Wails: **verify**
- [ ] The config is in `~/Library/Application Support/spellcast`, the log in `~/Library/Logs/spellcast`
- [ ] A notification says that the hotkeys are not available. That is expected until step 2. If no notification appears, look for "hotkeys not available" in the log: asking for the notification permission is part of step 4

### Spikes

Small throwaway programs, on a branch that is never merged. Half a page of results in the tracking issue is enough: macOS version, what worked, which way we take. Use the newest macOS you have, and macOS 13 or 14 if you can.

| # | Question | Passed when | If not |
|---|---|---|---|
| S1 | Does a Wails window as a non-activating panel take keys while the source app stays active? | Notes has a selection. The panel opens and gets Esc, Cmd+C and Cmd+Enter. Notes keeps its selection, and `NSWorkspace.frontmostApplication` is still Notes | Normal window. Replace must then activate the source app, see [Replace](#replace) |
| S2 | Do hotkey and copy work together? | `GlobalShortcut.Register("Ctrl+Option+1", ...)` fires in Safari, Terminal and a full-screen app. After the keys are released, a posted Cmd+C copies | Another combination that contains Control or Command; ask the maintainer |
| S3 | Which apps report the selected text and its position by Accessibility? | A table for Notes, Mail, Safari, Chrome, VS Code, Word or Outlook, Terminal: `kAXSelectedText`, `kAXBoundsForRange` | No problem: Cmd+C and the mouse pointer are the fallbacks |
| S4 | Does macOS ask when Spellcast reads the pasteboard? | `NSPasteboard.accessBehavior` and a real test, with and without `defaults write <bundle id> EnablePasteboardPrivacyDeveloperPreview -bool yes` | Read the pasteboard only when Accessibility gave no text, and document the prompt |
| S5 | Does a self-signed certificate work on a GitHub runner, and does the permission survive an update? | Two different builds, signed with the same certificate in CI: the second one still has the permission | Look at the designated requirement (`codesign -d -r-`), set it explicitly with `codesign -r` |
| S6 | Can the panel go directly behind the window of another app? | With level normal, `orderWindow:NSWindowBelow relativeTo:<window number>` puts it behind the front window | `orderBack:` for the panel |

S1 options, to be used in `internal/ui/window.go` later (they compile with Wails 3.2.0):

```go
Mac: application.MacWindow{
	WindowClass: application.MacWindowClassPanel,
	PanelPreferences: application.MacPanelPreferences{
		FloatingPanel: true,
		NonActivating: true,
	},
	CollectionBehavior: application.MacWindowCollectionBehaviorMoveToActiveSpace |
		application.MacWindowCollectionBehaviorFullScreenAuxiliary,
},
```

## 7. The steps

One pull request per step. Titles follow Conventional Commits. `refactor`, `build` and `ci` start no release. Only step 5 is a `feat`, so macOS appears in the changelog once, when it works.

Every step: test first, `task check` green, docs updated where they describe the changed thing.

### What is already there

Use these parts, do not build them again:

| Part | Where | What it does |
|---|---|---|
| Texts of both systems | `internal/platform/labels.go` | `LabelsFor(goos)`: hotkey names, menu entries, dialogs, credential store. The macOS texts are complete |
| Folder for the log | `internal/platform/dirs.go` | `LocalDataDir()` |
| Deny list per system | `internal/config/config.go` | `Deny.For(goos)`. `main.go` passes the right list to `platform.New` |
| Name of the source app | `platform.Target.Name` | Shown in the window header if it is set. On macOS `App` is the bundle ID, so set `Name` to the localized name |
| Missing permission | `AccessMissing`, `RequestAccess`, `ErrNoAccess` in `internal/platform/platform.go` | If `CaptureSelection` returns `ErrNoAccess`, the core calls `RequestAccess` and shows a tip. While `AccessMissing` is true, the menu starts with **Allow Accessibility...** |
| Shortcut names in the window | `frontend/src/os.ts` | `Cmd` or `Ctrl` in the tooltips. The keys themselves already work with Cmd |
| macOS platform | `internal/platform/platform_darwin.go` | `darwinPlatform` embeds `stub` from `stub.go`. Each step replaces some of the stub methods |
| Platform without cgo | `internal/platform/platform_other.go` | Only the stub, for checks from other systems |
| App bundle | `build/darwin/` | `task package`, `task darwin:package:universal`, `Info.plist`, signing with `SPELLCAST_SIGN_IDENTITY`. The version is the number of the last tag |
| Menu bar icon | `build/trayicon-mac.svg`, `assets_darwin.go` | A template image, see [Regenerate the app icon](../docs/how-to/regenerate-app-icon.md) |
| Tests of the bundle | `macos_bundle_test.go` | Bundle ID, minimum macOS version, icon format |
| CI | job `test-macos` in `.github/workflows/ci.yml` | Bundle, lint, `go vet`, all Go tests. The artifact `spellcast-macos` has the app |
| License list | `scripts/gen-notices.sh` | Covers the Windows and the macOS build |

### Step 1: `refactor: add the macOS window handling`

Files: `darwin_bridge.h`, `darwin_bridge.m`, `window_darwin.go`, `ax_darwin.go`, `tip_darwin.go` in `internal/platform`; `internal/ui/window.go` for the panel options from [S1](#spikes).

Methods: `Anchor`, `PlaceWindow`, `SetAlwaysOnTop`, `WatchForeground`, `ShowTip`, `AccessMissing`, `RequestAccess`. Details: [section 8](#8-reference-the-platform-methods-on-macos).

- `Place` in `placement.go` is reused unchanged. It only needs one coordinate system with the origin at the top left. Adapt its comment: the unit is physical pixels on Windows and points on macOS.
- Pure functions with tests: the flip between AppKit and top-left coordinates, and the choice of the display for an anchor (primary display, a display to the left with negative x, a display above).

**Done when:** a temporary menu entry or test program shows the window at the caret in Notes and at the mouse in an app without caret support, on both displays, and the tip appears without taking the focus.

### Step 2: `refactor: add the macOS hotkeys and capture`

Files: `hotkey_darwin.go`, `capture_darwin.go`, `pasteboard_darwin.go`.

Methods: `WatchHotkeys`, `CaptureSelection`.

- The API key and About windows are normal windows. Only the result window is a panel.
- In `cmd/spellcast` (shared code): after the user allowed Accessibility, the menu entry must go away. Check `AccessMissing` every two seconds while it is true, then rebuild the menu and stop.
- On the first start without the permission, call `RequestAccess()` once.

**Tests:** pasteboard backup and restore with a **private** pasteboard (`pasteboardWithUniqueName`), never the user's: several items, several types, empty, too big. The changed-count logic with a fake. Tests that need Accessibility call `t.Skip` when `AccessMissing()` is true, because CI runners do not have it.

**Done when:** the capture part of the [Mac checklist](#mac-checklist) passes: text goes in, the answer streams into the window.

### Step 3: `refactor: add Replace on macOS`

Files: `replace_darwin.go`, `activate_darwin.go`.

Methods: `Replace`, `CanReplace`, `TargetAlive`.

**Deny list** (shared code): extend the `darwin` default with more terminals: Ghostty, WezTerm, kitty, Alacritty, Warp. **Verify** each ID with `mdls -name kMDItemCFBundleIdentifier /Applications/<App>.app`. Three places must agree: `internal/config/default.go`, `applyDefaults` in `internal/config/config.go`, and [the reference](../docs/reference/configuration.md#default-config).

**Tests:** the deny list ignores upper and lower case, an unknown target gives a reason, `CanReplace` reasons match the wording on Windows where the situation is the same.

**Done when:** the Replace part of the Mac checklist passes.

### Step 4: `refactor: add the login item and cleanup on macOS`

- **Login item:** `AutostartEnabled` and `SetAutostart` call `application.Get().Autostart` (`IsEnabled`, `Enable`, `Disable`). It works only from the bundle. If the user turned the item off in System Settings, Wails reports "not enabled". Do not use this Wails API on Windows: it would write a second registry value.
- **Notifications:** macOS shows them only after the user agreed. Call `RequestNotificationAuthorization()` of the Wails service in a goroutine after the app has started, before the first `Notify`. If the user declines, `Notify` only logs, as today. The service refuses to start without a bundle ID, so a bare binary cannot run: always start the bundle.
- **Second start:** opening a running app again does not start a second process on macOS. Handle `events.Mac.ApplicationShouldHandleReopen` and show "Spellcast is already running".
- **Cleanup:** `--uninstall [--purge]` and **Remove Spellcast...** use `cleanup()` unchanged. Add `ExtraDirs []string` to `cleanupDeps` for the WebKit data: `~/Library/WebKit/<bundle id>`, `~/Library/Caches/<bundle id>`, and `~/Library/Preferences/<bundle id>.plist`. **Verify** the real paths. It is empty on Windows; the existing tests must pass unchanged. The Accessibility entry stays; tell the user in the how-to.
- **Open config:** `open` fails for `.yaml` if no app is registered for it (**verify**). Then fall back to `open -t`, inside `internal/platform`.
- Remove `stub` from `darwinPlatform`. The compiler then proves that every method exists.

**Done when:** the whole Mac checklist passes.

### Step 5: `feat: support macOS`

**Release job.** New job `build-macos` in `.github/workflows/release.yml`, next to `build`:

- `needs: release-please`, the same `if`, the same `permissions`, `runs-on: macos-latest`. Neither job needs the other, so a failed Mac build never blocks the exe.
- Import the certificate into a temporary keychain from `MACOS_CERT_P12` (base64) and `MACOS_CERT_PASSWORD`. Use `security import ... -T /usr/bin/codesign` and `security set-key-partition-list`. A self-signed identity is hidden by `security find-identity -v`: leave out `-v` and pass the hash to `codesign`.
- **Fail if the secret is missing.** An ad-hoc signed release would cost all users their permission.
- `task darwin:package:universal`, check the tag as in the Windows job, `codesign --verify --deep --strict`, and `lipo -archs` shows both architectures.
- Assets: `spellcast-<version>-macos-universal.zip` (packed with `ditto`) and `SHA256SUMS-macos.txt`. A separate checksum file, because the Windows job writes `SHA256SUMS.txt`. Attestation as in the Windows job.

**Karabiner rule.** New file `scripts/macos/karabiner-spellcast.json`. CapsLock held + digit sends Control+Option + digit. Shift+CapsLock still toggles caps lock, as on Windows. One entry per digit from 1 to 9, here only for 1:

```json
{
  "title": "Spellcast",
  "rules": [
    {
      "description": "CapsLock + 1-9 runs a Spellcast action (sends Control+Option+digit)",
      "manipulators": [
        {
          "type": "basic",
          "from": { "key_code": "caps_lock" },
          "to": [{ "set_variable": { "name": "spellcast", "value": 1 } }],
          "to_after_key_up": [{ "set_variable": { "name": "spellcast", "value": 0 } }]
        },
        {
          "type": "basic",
          "conditions": [{ "type": "variable_if", "name": "spellcast", "value": 1 }],
          "from": { "key_code": "1", "modifiers": { "optional": ["any"] } },
          "to": [{ "key_code": "1", "modifiers": ["left_control", "left_option"] }]
        }
      ]
    }
  ]
}
```

**Docs.** Current state only, and the Diataxis types stay separate (see [AGENTS.md](../AGENTS.md)):

| Page | Change |
|---|---|
| `README.md` | See the list below the table |
| `docs/how-to/install-spellcast.md`, `update-spellcast.md`, `uninstall-spellcast.md` | macOS sections: "Open Anyway", checksum, permission |
| New `docs/how-to/use-capslock-on-macos.md` | Import the Karabiner rule |
| `docs/how-to/start-spellcast-with-windows.md` | Keep the file name (links), add "Start at login" |
| `docs/how-to/troubleshoot.md`, `set-the-api-key.md`, `use-the-built-in-hotkeys.md`, `replace-the-selected-text.md` | macOS rows and names |
| `docs/reference/keyboard-shortcuts.md`, `files-and-locations.md`, `releases.md`, `dev-tools.md` | macOS columns, new job, assets, secrets |
| `docs/explanation/architecture.md`, `keyboard-hook-and-security.md`, `how-replace-works.md`, `result-window-placement.md` | The Mac implementation (`architecture.md` calls it unfinished). There is no keyboard hook on macOS: only the nine shortcuts reach Spellcast |
| `docs/how-to/set-up-dev-environment.md`, `build-and-run.md` | [Section 5](#5-set-up-the-mac). `build-and-run.md` already describes `task package`: remove the sentence that the macOS version is unfinished |
| `AGENTS.md`, `CONTRIBUTING.md`, bug report template | "Windows-only so far" is no longer true |
| `docs/README.md` | Register the new page |

The README describes only Windows today. Go through all of it:

- **Intro and features:** the hotkey of both systems (CapsLock + 1 on Windows, Control+Option + 1 on macOS). The demo GIF shows Windows; say so in a caption, or add one from the Mac.
- **Install:** one part per system. The macOS part has the download, "Open Anyway" and the Accessibility permission. Remove "**macOS:** planned (Homebrew)".
- **Requirements:** macOS 13 or later next to Windows 10 and 11. WebView2 is only for Windows.
- **Quick start:** menu bar next to tray, the permission step, "Start at login" next to "Start with Windows".
- **Privacy and security:** the Accessibility permission, the Keychain, and no keyboard hook on macOS. **Keep the heading:** the WinGet manifest links to it.
- **For developers:** WKWebView next to WebView2, building on a Mac.

**Done when:** `task check` and `actionlint` pass, a trial run of the job in a fork with a test certificate gives a working zip, and the maintainer's [tasks](#10-tasks-of-the-maintainer) are done.

## 8. Reference: the `Platform` methods on macOS

Read the Windows file next to each method first: timing, order of the steps and error handling there are the result of real use.

General rules for the bridge:

- **Main thread.** AppKit windows, screens and the pasteboard belong there. Write one helper: run the block directly if `[NSThread isMainThread]`, else `dispatch_sync` to the main queue. Without the check, a call from a menu handler deadlocks.
- Never hold a Go mutex while you wait for the main thread.
- **Accessibility calls** go to another process and can hang. Run them off the main thread and set `AXUIElementSetMessagingTimeout` to about 0.25 s.
- `CFRelease` everything from `Copy` and `Create` functions. Use `@autoreleasepool` in code that runs on Go threads.
- Never log text, clipboard content or keys.

| Method | Windows | macOS |
|---|---|---|
| `Anchor` | Caret of the GUI thread, else the mouse | Focused element (`kAXFocusedUIElement`), `kAXSelectedTextRange`, then `kAXBoundsForRange` for the last character of the selection. Reject empty rectangles and those outside all displays. Else the mouse, as a 1x1 rectangle |
| `PlaceWindow` | `Place` + `SetWindowPos`, physical pixels | `Place` + `setFrameOrigin:`, points. Work area: `visibleFrame` of the display with the anchor |
| `SetAlwaysOnTop` | `HWND_TOPMOST` or behind a window | Level floating, or level normal plus order below the front window of `behind` (see S6). Never activate |
| `WatchForeground` | WinEvent hook | `NSWorkspaceDidActivateApplicationNotification`; report the PID. Queue the events in a channel and call `fn` from one goroutine, in order |
| `CaptureSelection` | Copy keys, clipboard restored | [Below](#capture) |
| `Replace` | Clipboard, activate, Ctrl+V, restore | [Below](#replace) |
| `CanReplace` | Window exists, not on the deny list | The same, with bundle IDs, plus: false while `AccessMissing()` |
| `TargetAlive` | `IsWindow` | The process runs and the remembered window element still answers |
| `WatchHotkeys` | Keyboard hook | `application.Get().GlobalShortcut.Register("Ctrl+Option+" + digit, ...)` for 1 to 9 |
| `ShowTip` | Own small window | Borderless non-activating `NSPanel`, ignores the mouse, 1.5 s, next to the pointer |
| `AutostartEnabled`, `SetAutostart` | Run key | `application.Get().Autostart` |
| `AccessMissing`, `RequestAccess` | false, nothing | `AXIsProcessTrusted`, `AXIsProcessTrustedWithOptions` with the prompt |

**Coordinates.** Three systems meet here. Accessibility and `CGEvent` use points with the origin at the top left of the primary display. AppKit uses points with the origin at the **bottom** left of the primary display. Convert once, at the border: `y = primaryHeight - appKitY - height`, where primary is `[NSScreen screens][0]`, not `mainScreen`. Points already include Retina scaling: do not multiply.

**Hotkeys.** Wails calls each callback on its own goroutine: put the digit into a channel (size 8, drop when full, as on Windows) and call `fn` from one goroutine. Register all nine digits, also those without an action, so the tip "No action configured" works as on Windows. If single digits fail, log them. Return an error only if all fail. Unregister when `ctx` ends. `WatchHotkeys` must not run on the main thread.

### Capture

1. Return `ErrNoAccess` if `AccessMissing()`.
2. Wait until Control, Option, Shift and Command are up, at most 1 s (`CGEventSourceFlagsState`). The user still holds the hotkey, and Cmd+C would become another shortcut.
3. Front app: `NSWorkspace.frontmostApplication` gives PID, bundle ID (`App`) and localized name (`Name`). Focused window: `kAXFocusedWindow` of the app element.
4. Read `kAXSelectedText` of the focused element. If it is not empty, that is the result: the pasteboard is not touched.
5. Else use the pasteboard: back it up, remember `changeCount`, post Cmd+C, wait up to 500 ms for a change, then until it has been stable for 30 ms, read the string, restore the backup if the count changed. These are the times from `capture_windows.go`.
6. Remember PID and window element for `Replace`, `TargetAlive` and `CanReplace`, **only if the capture worked**. A failed capture must not change the target of the open result window.

Terminals need no special case: Cmd+C never stops a program.

**Post keys** with a source of its own (`kCGEventSourceStatePrivate`) and set the flags to exactly Command, so keys that the user holds do not mix in. The key codes of C and V depend on the layout. Look them up for the current layout, for example Dvorak; use 8 and 9 as the fallback.

**Backup:** all items with all types as data, with the size limits of `clipboard_windows.go` (64 MB per type, 128 MB in total). Promised files cannot be saved; log that, as Windows does for incomplete backups.

### Replace

1. Check the target: `ErrTargetGone` if process or window is gone.
2. Back up the pasteboard and write the text as `public.utf8-plain-text`, plus `public.html` if `html` is not empty. `CFHTML` is Windows-only: write the plain fragment, with a UTF-8 `meta` tag (**verify** umlauts in Mail and Word).
3. Add the types `org.nspasteboard.TransientType` and `org.nspasteboard.ConcealedType`, so clipboard managers skip it, and keep it on this Mac with `prepareForNewContentsWithOptions:NSPasteboardContentsCurrentHostOnly`.
4. `core` has already hidden the panel. Wait until the modifiers are up: the user still holds Cmd+Enter.
5. If the source app is not in front, or another window of it has the focus: `kAXRaiseAction` on the remembered window, `kAXFrontmost` on the app element, then `activateWithOptions:`. Since macOS 14 an app cannot simply take the focus for another one, so check the result. If the right window is not focused after 500 ms, restore the pasteboard and return `ErrActivateFailed`. **Never paste into a window you did not check.**
6. Post Cmd+V.
7. Restore the backup after 500 ms, if `changeCount` is still ours.

## 9. Manual checklists

### Windows checklist

For the maintainer, about 10 minutes. Take `spellcast.exe` from the artifact `spellcast-windows` of the PR's CI run. Quit the installed Spellcast first.

- [ ] The tray icon looks as before. The menu shows `CapsLock+1`, "Start with Windows" and "Remove from Windows..."
- [ ] The existing config loads without a notification
- [ ] CapsLock+1 in Notepad: the window opens at the text cursor, the answer streams
- [ ] Ctrl+Enter replaces the text, Ctrl+D shows the changes, Esc closes the window
- [ ] The clipboard has its old content afterwards
- [ ] CapsLock+1 in Chrome; in Windows Terminal, Replace is disabled
- [ ] Another app in front: the window goes behind it and comes back with the source window
- [ ] CapsLock+9 without an action shows the tip; so does CapsLock+1 without a selection
- [ ] "Start with Windows" off and on again
- [ ] **Set API key...** names the Windows Credential Manager; the About window opens
- [ ] **Remove from Windows...** shows the known text; choose Cancel

### Mac checklist

Note the macOS version and the chip. Test once with a German keyboard layout.

**Per app**

| App | Capture | Window at the caret | Replace |
|---|---|---|---|
| Notes, TextEdit | yes | yes | yes |
| Mail (new message) | yes | yes | yes |
| Safari, Chrome (text field) | yes | or at the mouse | yes |
| Safari, Chrome (page text) | yes | or at the mouse | nothing happens |
| VS Code | yes | or at the mouse | yes |
| Word or Outlook | yes | or at the mouse | yes, with formatting for Markdown actions |
| Slack or Teams | yes | or at the mouse | yes |
| Terminal, iTerm2 | yes | or at the mouse | disabled, with a reason |

**Text and clipboard**

- [ ] Umlauts, emoji and line breaks survive capture and Replace
- [ ] The clipboard is the same afterwards: text, an image, files copied in Finder
- [ ] Something copied right after Replace is not overwritten
- [ ] No selection: tip "No text selected", no request
- [ ] A clipboard manager, if you use one, does not record the answer

**Window**

- [ ] The source app keeps its selection while the window is open
- [ ] On top of the source app, behind any other app, back with the source app
- [ ] Two displays, one of them left of or above the main display; Retina and normal
- [ ] Another Space, and a full-screen app
- [ ] Two windows of one app: Replace goes to the right one, also if you clicked the other
- [ ] Source window closed, or the app quit: Replace is disabled or reports an error, nothing is pasted elsewhere
- [ ] Cmd+C, Cmd+D, Cmd+Enter, Esc; the size is remembered

**System**

- [ ] First start without the permission: menu entry and prompt; the hotkey works after allowing it. Note whether a restart is needed
- [ ] Permission taken away while the app runs: a tip, no crash
- [ ] An update with the same certificate keeps the permission
- [ ] "Start at login" on, log out and in; off again
- [ ] Opening the app again shows "already running"
- [ ] Sleep and wake, then the hotkey
- [ ] A local server as provider (`http://localhost:...`) works
- [ ] **Remove Spellcast...** with deleting the settings: no files and keychain entries left
- [ ] The log contains no selected text and no key
- [ ] The Karabiner rule: CapsLock+1 works, Shift+CapsLock toggles caps lock
- [ ] The release zip from the browser on a Mac that never had Spellcast; Intel too, if you have one

## 10. Tasks of the maintainer

| When | What |
|---|---|
| Each pull request that changes shared code | [Windows checklist](#windows-checklist) |
| Each pull request | `test-macos` must be green. It is not a required check: GitHub cancels Mac jobs when no runner is free. Restart them with `gh run rerun <id> --failed` |
| Before step 5 is merged | Create the certificate, set the two secrets, **store a backup of the certificate and its password in a safe place**. A new certificate costs all users their permission |
| After step 5 is merged | Merge the release PR on the same day: the README then already describes the Mac download |
| First Mac release | Ask the implementer to test the downloaded zip. Then update the [GitHub page](#the-github-page) |
| Afterwards | Every change to the `Platform` interface needs a Mac version. Agree who tests it |
| After the first Mac release and the change of the GitHub page | Delete this file |

### Issue labels

The labels `windows` and `macos` show which issues the maintainer can test and which need a Mac. An issue that concerns both systems gets both labels.

### The GitHub page

These settings are not in the repo, so no pull request changes them. They name only Windows. Change them when the Mac download exists, not earlier.

**Description and topics:**

```bash
gh repo edit haraig/spellcast --add-topic macos --add-topic menu-bar-app \
  --description "Claude, right where you are typing: select text in any app on Windows or macOS, press a hotkey, get a translation, rewrite or explanation."
```

**Social preview image** (1280x640). It says "Select text in any Windows app, press CapsLock + 1, get the answer." New text, which fits both systems:

```text
Select text in any app on Windows or macOS,
press a hotkey, get the answer.
```

Upload it in the repository settings, **General** > **Social preview**. There is no command for it. Check the first line: it is longer than the current one and must fit next to the wand.

### The signing certificate

Create it (10 years, code signing):

```bash
openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=Spellcast" \
  -addext "keyUsage=critical,digitalSignature" -addext "extendedKeyUsage=critical,codeSigning" \
  -keyout spellcast.key -out spellcast.crt
openssl pkcs12 -export -legacy -inkey spellcast.key -in spellcast.crt -out spellcast.p12
base64 < spellcast.p12 | tr -d '\n' | gh secret set MACOS_CERT_P12 -R haraig/spellcast
gh secret set MACOS_CERT_PASSWORD -R haraig/spellcast
```

`-legacy` is for OpenSSL 3: macOS cannot read its new default format. Leave it out if your OpenSSL does not know it. Do this in a folder outside the repo. Pull requests from forks never see these secrets.

The shared code can be checked for macOS on Linux or WSL, without a Mac:

```bash
GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go vet -tags purego ./...
```

It does not cover the files with the tag `darwin && cgo`; the CI job `test-macos` does.

## 11. Later

- **Apple Developer ID and notarization** (99 USD per year): no "Open Anyway". Same job, other certificate, plus `notarytool` and `stapler`. Users allow Accessibility once more after the change.
- **Homebrew.** The official cask repository has refused apps that fail Gatekeeper since September 2026, so it needs the Developer ID. An own tap works without it.
- **CapsLock without Karabiner:** map CapsLock to F18 with `hidutil` while Spellcast runs, and watch F18 with an event tap. It changes the keyboard of the whole system, needs a cleanup after a crash, and sees all keys.

## 12. Sources

Read on 2026-12-26. Most are reports of other developers, not Apple documentation.

- [Go 1.27 release notes](https://go.dev/doc/go1.27): macOS 13
- [Apple Developer Forums: hotkeys since macOS 15](https://developer.apple.com/forums/thread/763878?answerId=804374022)
- [Accessibility permission and code signatures](https://nick-liu.com/posts/tcc-cdhash-trap/)
- [Self-signed certificates in CI](https://github.com/schotman-development/fonoteca-client/issues/90)
- [Pasteboard privacy since macOS 15.4](https://mjtsai.com/blog/2025/05/12/pasteboard-privacy-preview-in-macos-15-4/)
- [Homebrew on unsigned casks](https://github.com/orgs/Homebrew/discussions/6482)
- [Remapping keys with hidutil](https://gist.github.com/paultheman/808be117d447c490a29d6405975d41bd)
- Wails 3.2.0: `pkg/application` in the module cache, files `*_darwin.go` and `webview_window_options.go`
