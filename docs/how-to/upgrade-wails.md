# Upgrade Wails

Goal: move Spellcast to a new Wails version. Wails has three parts that must have the same version: the Go module, the npm package `@wailsio/runtime` and the `wails3` CLI.

Dependabot opens a pull request for the Go module only. Its CI fails in `TestWailsVersionsMatch` until you update the npm package on the same branch. The pull request can wait, for example until just before a release.

## Update the parts

1. Check out the pull request:

   ```bash
   gh pr checkout <number>
   ```

   Without a pull request, update the Go module yourself: `go get github.com/wailsapp/wails/v3@v<version>` and `go mod tidy`.

2. Update the npm package to the same version:

   ```bash
   npm --prefix frontend install --save-exact @wailsio/runtime@<version>
   ```

   npm refuses versions that are less than 7 days old (`min-release-age` in `frontend/.npmrc`).

3. Install the CLI with the version from `go.mod`:

   ```bash
   CGO_ENABLED=0 go install "github.com/wailsapp/wails/v3/cmd/wails3@$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v3)"
   ```

   CI takes the version from `go.mod` too.

4. Read the [Wails release notes](https://github.com/wailsapp/wails/releases) of all versions in between, above all the Windows entries.
5. Run `task notices`, commit the changes, and run `task check`.

## Test on Windows

The automated tests do not open windows or press hotkeys, so do not merge on green CI alone. Build with `GOOS=windows task build`, start `bin/spellcast.exe` and check:

- **Hotkeys:** CapsLock + a digit opens the result window next to the selection, and the answer streams.
- **Result window:** Copy, Replace and Esc work. After Replace, the source app has the focus.
- **Tray:** a left and a right click open the menu, and the usage entry changes after a request.
- **Other windows:** **Set API key...** and **About Spellcast** open in the center, a second time too.
- **Second start:** starting the exe again shows the notification "Spellcast is already running".
- **Quit:** quit from the tray and start Spellcast again at once.

Then push the branch and merge the pull request.
