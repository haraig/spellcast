# Set the API keys

Goal: let Spellcast send requests to Claude and to [other providers](use-other-providers.md).

## Set the Claude API key

1. Create an API key in the [Anthropic Console](https://console.anthropic.com/).
2. Start Spellcast. Click the tray icon and choose **Set API key…**. While no key is set, it is the first entry; later it is under **Settings**.
3. Paste the key and press Enter (or **Save**).
4. Spellcast checks the key with a free request (no tokens are used) and stores it in the Windows Credential Manager under the name `spellcast`. It is used at once, no restart needed.

If the check cannot reach the API (no network), the key is stored anyway and the message says so. A key the API rejects is not stored.

## Set the key of another provider

1. Add the [provider to the config](use-other-providers.md) first. The window shows only the providers that your actions use.
2. Choose **Set API key…** in the tray menu and select the provider.
3. Check the address, paste the key and press Enter (or **Save**).
4. For a provider of type `openai`, Spellcast tests the key with one tiny request to the model of its first action. The provider may bill it.

A key the provider rejects is not stored. If the test fails for another reason, such as a wrong model, the key is stored and the message names the reason.

A server on your own computer needs no key.

## Alternative: environment variables

Without a stored key, Spellcast uses the environment variable that `api_key_env` names in the config. In the default config that is `ANTHROPIC_API_KEY`. Set it for your user and restart Spellcast. If both exist, the stored key wins. **Settings** > **Reload config** in the tray menu re-reads the key.

## Check what is in use

- Open **Settings** > **Set API key…** in the tray menu. It names the source of the current key (credential store or environment).
- To remove the stored key, open the Windows Credential Manager, then Windows Credentials, and delete the generic credential `spellcast:<provider>-api-key`, for example `spellcast:anthropic-api-key`.

## Read the stored key

The Credential Manager window cannot show the key in readable form: Spellcast stores it as UTF-8 text, and the window reads it as UTF-16. Use the script instead:

```bash
powershell.exe -File scripts/windows/show-api-key.ps1          # prints the key
powershell.exe -File scripts/windows/show-api-key.ps1 -Copy    # copies it to the clipboard
powershell.exe -File scripts/windows/show-api-key.ps1 -Provider work   # another provider
```

Run it from the repo root in WSL. In a Windows terminal, use `powershell -File scripts\windows\show-api-key.ps1`.

The script only reads. The key is shown in clear text, so use `-Copy` if others can see your screen or the terminal history is kept. Any program running as your Windows user can read the key the same way. If you have lost the key and it is not stored here, create a new one in the Console: it shows a key only once.

## If something is wrong

| Message in the result window | Meaning |
|---|---|
| No API key for "..." | Neither a stored key nor the environment variable from `api_key_env` exists. |
| "..." rejected the API key | The key is wrong, revoked or expired. Set a new one. |
| Rate limit or quota reached | Too many requests, or no credit left. |
| Model "..." was not found | The `model` or the `base_url` in the [config](../reference/configuration.md) is wrong, or the model is not available to your account. |

The keys are never written to `config.yaml` or the log.
