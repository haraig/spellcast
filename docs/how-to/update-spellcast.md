# How to update Spellcast

Updating means replacing `spellcast.exe` with the new one. Your config, your API keys and the usage totals are stored outside the exe, so they stay.

To see which version you have, open **Help** > **About Spellcast** in the tray menu. What changed in each version is in the [release notes](https://github.com/haraig/spellcast/releases) and in [CHANGELOG.md](../../CHANGELOG.md).

## Installed with WinGet

1. Quit Spellcast: tray menu, **Quit**. Windows cannot replace the exe while it runs.
2. Run in a terminal:

   ```powershell
   winget upgrade --id HarAig.Spellcast -e
   ```

3. Start it again: run `spellcast`.

If WinGet finds no update, the new version may still be in review there.

## Downloaded by hand

1. Download the new `spellcast.exe` from the [latest release](https://github.com/haraig/spellcast/releases/latest). To check it, see [Install Spellcast](install-spellcast.md#check-the-download-optional).
2. Quit Spellcast: tray menu, **Quit**.
3. Replace the old `spellcast.exe` with the new one, in the same folder and with the same name. Then **Start with Windows** keeps working.
4. Start `spellcast.exe`. SmartScreen may warn again, because it is a new file: choose **More info** > **Run anyway**.
