# Configuration reference

File: `os.UserConfigDir()/spellcast/config.yaml` (Windows: `%AppData%\spellcast\config.yaml`). It is created with defaults on first start. Use the tray entry **Settings** > **Open config** to edit it and **Settings** > **Reload config** to apply changes.

Window size file: `%AppData%\spellcast\window.json`, written by Spellcast (see [placement](../explanation/result-window-placement.md)). Delete it to get the default size.

The API keys are not in the config: see [Set the API keys](../how-to/set-the-api-key.md).

Log file: `%LocalAppData%\spellcast\spellcast.log` (tray: **Help** > **Open log**).

Usage file: `%AppData%\spellcast\usage.json`, written by Spellcast, see [below](#usage-file).

## Keys

| Key | Type | Default | Description |
|---|---|---|---|
| `providers` | map | none, required | Where the models run, by name. See below. |
| `instructions` | text | empty | General rules added to the system prompt of every action (not of actions with `use_instructions: false`). Trimmed; at most 8000 characters. **Reload config** applies it at once. They steer the model but do not guarantee the result. |
| `prices` | map by `<provider>/<model ID>` | see below | Prices for the cost estimate, USD per million tokens. Keys: `input`, `output`, `cache_read`, `cache_write` (the cache prices are optional; Spellcast does not use prompt caching). A model without a price shows tokens only. |
| `actions` | map | none | Actions by digit. See below. |
| `replace.deny.windows` | list of exe names | terminals | Apps where Replace is disabled (case-insensitive). Read on every use, so **Reload config** applies at once. The hotkeys also use it to decide where Ctrl+C is never sent. |
| `replace.deny.darwin` | list of bundle IDs | Terminal, iTerm2 | Same on macOS. |

## Providers

The key is a name of your choice: 1 to 32 lowercase letters, digits, `-` or `_`. Actions use it in `model`, and the API key is stored under it. How-to: [Use other providers](../how-to/use-other-providers.md).

| Key | Required | Default | Description |
|---|---|---|---|
| `type` | yes | | The kind of API: `anthropic` (Messages API) or `openai` (Responses API, also of other vendors). |
| `base_url` | for `openai` | the official API for `anthropic` | Address of the API. Requests go to `<base_url>/responses` for `openai` and to `<base_url>/v1/messages` for `anthropic`. |
| `api_key_env` | no | none | Name of the environment variable with the API key, used when no key is stored. Never write the key itself into the file. |

## Actions

The key is one digit, `"1"` to `"9"` (quote it in YAML).

| Key | Required | Default | Description |
|---|---|---|---|
| `name` | yes | | Shown in the tray menu and the result window. |
| `prompt` | yes | | System prompt for the model. The app adds the format instruction for `output` itself ([details](../explanation/how-a-request-works.md)). |
| `model` | yes | | `<provider>/<model ID>`, for example `anthropic/claude-haiku-5-5`. The first slash separates the two, so a model ID can contain slashes. |
| `max_tokens` | no | `4096` | Limit for the answer. Thinking tokens count toward it. |
| `effort` | no | none | `low`, `medium`, `high`, `xhigh` or `max`: how much the model thinks before it answers. Lower is faster and cheaper. Without it, the model uses its own default (`medium` for Haiku 5.5, `high` for Sonnet 5.5). Not every model supports it. |
| `output` | no | `plain` | `plain` or `markdown`. |
| `notes` | no | `false` | Two-part answers: the text, a line with only `---`, then notes. The window shows the notes below the text; Replace and Copy use only the text. See [Get alternatives and notes](../how-to/get-alternatives-and-notes.md). |
| `use_instructions` | no | `true` | `false` leaves out the top-level `instructions` for this action. |

## Default config

New installations get the file below (the `instructions` example is commented out). Existing config files are never changed by an update. Use `|` for multi-line `instructions` (one rule per line) and `>-` for multi-line prompts (lines are joined into one paragraph).

```yaml
# Spellcast configuration. Use "Reload config" in the tray menu to apply changes.
#
# Multi-line text: use "|" for instructions (every line break is kept, one rule
# per line) and ">-" for prompts (lines are joined into one paragraph).

# Where the models run. Choose any name; actions use it in "model".
#   type: anthropic (Messages API) or openai (any API like OpenAI's Responses API)
#   base_url: the address; required for type openai
#   api_key_env: environment variable with the key, used when no key is stored
# Never write a key into this file: use "Set API key..." in the tray menu.
providers:
  anthropic:
    type: anthropic
    api_key_env: ANTHROPIC_API_KEY
  # local:
  #   type: openai
  #   base_url: http://localhost:11434/v1

# General rules for every action (optional). They steer the model but do not
# guarantee the result. An action can opt out with "use_instructions: false".
# instructions: |
#   Use a friendly, direct voice in your own text; keep the voice of the original when you translate or rewrite.
#   Prefer natural, everyday English over literal or stiff wording.
#   Keep explanations short.
#   Use American English spelling (color, behavior), also when you rewrite British English.
#   Never use em-dashes; use a comma, a colon or " - " instead.
#   Use only straight ASCII quotes and apostrophes (' and "), also in words like don't. No curly quotes, German quotes or guillemets. Keep backticks around code exactly as they are.

# Prices for the cost estimate, USD per million tokens (optional; the defaults
# cover the Claude models used here, as of 2026-10-06). Check the Claude Console.
# prices:
#   anthropic/claude-haiku-5-5: {input: 0.10, output: 0.50}

# The key is the digit pressed after CapsLock (1-9).
# model: <provider>/<model ID>.
# effort: low, medium, high, xhigh or max (optional; else the model's own default).
# max_tokens: limit for the answer (optional; default 4096).
# output: plain (default) or markdown.
# With notes: true the model may add notes after a line with only ---.
# Replace and Copy use only the text before it. See docs/how-to/get-alternatives-and-notes.md.
actions:
  "1":
    name: Translate
    model: anthropic/claude-sonnet-5-5
    effort: low
    notes: true
    prompt: >-
      Translate English text into German, and German text (or any other language) into
      English. The language of the whole text counts: German with some English words
      (Meeting, Deadline, code) is still German. Never answer in the language of the
      text and never return it unchanged. Keep line breaks, formatting, names, numbers,
      URLs and code. For "you" in German, use "du" in casual and "Sie" in formal text.
      Translate questions and instructions; do not answer them. Start directly with the
      translation: no preamble, no reasoning, no explanation outside the notes. Notes
      for a single word or short phrase: up to three English alternatives (for an
      English word: English synonyms), one per line in the form "- word (German
      translation): when to use it", with no heading or lead-in. For a longer text into
      English: at most two notes on idioms with no word-for-word equivalent, usually
      none. For a longer text into German: no notes. Write notes in English.
  "2":
    name: Rewrite
    model: anthropic/claude-sonnet-5-5
    effort: medium
    notes: true
    prompt: >-
      Fix spelling and grammar and improve style and clarity. Keep wording that already
      works. Keep the meaning, language, tone, line breaks, formatting, names, numbers,
      URLs and code; add no information. Output only the revised text. Notes, for
      English text only: up to three real mistakes or unnatural phrasings, most useful
      first, one per line in the form "- original -> better: short reason" (for example
      "- make a photo -> take a photo: take is the usual verb with photo"), with no
      heading or lead-in. Do not list small fixes; often no notes are needed. Write
      notes in English.
  "3":
    name: Explain
    model: anthropic/claude-haiku-5-5
    effort: low
    output: markdown
    prompt: >-
      Explain the meaning of the text concisely; for code, explain what it does. For English
      text, also briefly explain idioms, phrasal verbs and rare words. Answer in the language
      of the text, or in English if that is unclear. Use short paragraphs or bullet points
      where helpful.
  "4":
    name: Look up
    model: anthropic/claude-haiku-5-5
    effort: low
    output: markdown
    prompt: >-
      Write a short dictionary entry for the word or phrase. English: the headword in
      bold, part of speech, American IPA, main meanings, each with its German translation,
      two short examples, common collocations, register where it matters. German: the
      headword in bold, then up to four English equivalents, each with when to use it and
      a short English example; write this entry in English. If the word exists in both
      languages with different meanings, describe the English word and add a line "In
      German:" with its German meaning. If the text is more than a short phrase, say so in
      one sentence and explain it briefly.

# Apps where "Replace" is disabled (windows: exe names, darwin: bundle IDs).
replace:
  deny:
    windows: [WindowsTerminal.exe, conhost.exe, wezterm-gui.exe, mintty.exe]
    darwin: [com.apple.Terminal, com.googlecode.iterm2]
```

Actions: 1 Translate (Sonnet, notes with alternatives for single words), 2 Rewrite (Sonnet, notes on mistakes in English text), 3 Explain (Markdown), 4 Look up (Markdown).

## Prices

Built-in prices for the official Anthropic API (USD per million tokens, as of 2026-10-06): `claude-haiku-5-5` input 0.10, output 0.50 (for prompts up to 100K tokens; more above); `claude-sonnet-5-5` input 2, output 10, cache read 0.20; `claude-opus-5-5` input 4, output 20, cache read 0.20. Prices change, so check the Claude Console, and override them in the config. Models of other providers have no built-in price:

```yaml
prices:
  anthropic/claude-haiku-5-5: {input: 0.10, output: 0.50}
  work/example-model:v1: {input: 1, output: 2}
```

Negative prices and unknown keys are config errors. All costs shown by Spellcast are estimates, see [Check what Spellcast costs](../how-to/check-your-spending.md).

## Usage file

`usage.json` has one entry per local calendar day under `days`, for example:

```json
{ "days": { "2026-10-18": { "requests": 3, "input": 936, "output": 561, "cost": 0.00037 } } }
```

| Key | Meaning |
|---|---|
| `requests` | Finished requests that day. Cancelled and failed requests are not counted. |
| `unpriced` | How many of them used a model without a price (left out of `cost`). |
| `input`, `output` | Tokens. Thinking tokens are in `output`. |
| `cache_read`, `cache_write` | Cache tokens, if any. |
| `cost` | Estimated USD of the priced requests. |

Old days are kept. Delete the file to reset the totals. If it cannot be read, Spellcast renames it to `usage.json.bad` and starts empty.

## Validation

- Unknown keys are an error (catches typos). The notification names the key.
- A `model` or a price that names an unknown provider is an error.
- `base_url` must start with `https://`. `http://` is allowed only for this computer (`localhost`, `127.0.0.1`, `::1`). It must not contain a user, a password, a query or a fragment.
- All problems are reported together.
- At startup, an invalid file makes spellcast use the built-in defaults and show a notification. The file is not changed.
- On "Reload config", an invalid file keeps the previous config and shows a notification.
