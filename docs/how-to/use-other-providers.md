# Use other providers

Goal: run actions with models from other places than the Claude API, for example a company endpoint or a model server on your own computer. You can use several providers at the same time.

## Add an OpenAI-compatible endpoint

You need its address (it usually ends in `/v1`), the ID of a model and an API key. The endpoint must offer `POST <address>/responses` (the OpenAI Responses API). One that only has `/chat/completions` does not work.

1. Choose **Settings** > **Open config** in the tray menu. Add the endpoint under `providers` with a name of your choice, and use that name in the `model` of an action:

   ```yaml
   providers:
     anthropic:
       type: anthropic
       api_key_env: ANTHROPIC_API_KEY
     work:
       type: openai
       base_url: https://example.com/v1

   actions:
     "1":
       name: Translate
       model: anthropic/claude-sonnet-5-5
       effort: low
       prompt: >-
         Translate English text into German, and German text into English.
     "2":
       name: Fix
       model: work/example-model:v1
       prompt: >-
         Fix spelling and grammar. Output only the revised text.
   ```

2. Choose **Settings** > **Reload config**.
3. Choose **Set API key…** in the tray menu, select the provider and paste its key. Details: [Set the API keys](set-the-api-key.md).

Many endpoints list their model IDs:

```bash
curl -s https://example.com/v1/models -H "Authorization: Bearer $WORK_API_KEY"
```

## Add a model server on your computer

A server on `localhost` may use `http://` and needs no API key. An example for [Ollama](https://ollama.com/), also when it runs in WSL2:

```yaml
providers:
  local:
    type: openai
    base_url: http://localhost:11434/v1

actions:
  "1":
    name: Fix
    model: local/example-model:v1
    prompt: >-
      Fix spelling and grammar. Output only the revised text.
```

The first request can take long, because the server loads the model.

## Use only your own provider

Remove `anthropic` from `providers`, and change the `model` of every action to your provider. Spellcast then needs no Claude API key. Remove `effort` from the actions if your model has no effort levels.

## Tune it

- **Effort:** set `effort` only for models that support it. Others can reject the request.
- **Token limit:** some models allow fewer output tokens than others. Lower `max_tokens` if the provider rejects the request.
- **Cost:** add the price of the model under [`prices`](../reference/configuration.md#prices). Without it, Spellcast shows only the tokens.
- **Renaming:** the key is stored under the name of the provider. If you rename a provider, set its key again.
