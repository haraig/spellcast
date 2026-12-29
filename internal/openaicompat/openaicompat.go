// Package openaicompat streams answers from an endpoint that speaks the
// OpenAI Responses API.
package openaicompat

import (
	"context"
	"errors"
	"time"

	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/packages/param"
	"github.com/openai/openai-go/v4/responses"
	"github.com/openai/openai-go/v4/shared"

	"spellcast/internal/llm"
)

// The key check sends this text and asks for this many tokens at most (16 is
// the smallest limit the Responses API accepts).
const (
	checkText      = "Say OK."
	checkMaxTokens = 16
	checkTimeout   = 15 * time.Second
)

// Client talks to one endpoint.
type Client struct {
	provider  string // its name in the config, for messages
	responses responses.ResponseService
}

var _ llm.Client = (*Client)(nil)

// New creates a client for the provider with this name at baseURL. An empty apiKey sends no
// key: local servers need none. Extra options are for tests.
//
// It does not use the SDK's NewClient, which reads the base URL, the key, the
// organization and extra headers from the environment. Only Spellcast's config
// and key store decide what is sent. Leaving out the SDK's root package, which
// contains every OpenAI service, also keeps the exe about 9 MB smaller.
func New(provider, baseURL, apiKey string, opts ...option.RequestOption) *Client {
	base := []option.RequestOption{
		option.WithBaseURL(baseURL),
		option.WithHTTPClient(llm.HTTPClient),
		// Allows plain HTTP to this computer (a local server). The SDK still
		// refuses to send a key over plain HTTP to any other host.
		option.WithUnsafeAllowHTTP(),
	}
	if apiKey != "" {
		base = append(base, option.WithAPIKey(apiKey))
	}
	return &Client{provider: provider, responses: responses.NewResponseService(append(base, opts...)...)}
}

// Stream sends the request and streams the answer. There are no sampling
// parameters, and the provider is asked not to store the text.
func (c *Client) Stream(ctx context.Context, req llm.Request) <-chan llm.Event {
	params := responses.ResponseNewParams{
		Model:           req.Model,
		Instructions:    param.NewOpt(llm.SystemPrompt(req.Instructions, req.Prompt, req.Output, req.Notes)),
		Input:           responses.ResponseNewParamsInputUnion{OfString: param.NewOpt(llm.UserMessage(req.Text))},
		MaxOutputTokens: param.NewOpt(int64(req.MaxTokens)),
		Store:           param.NewOpt(false),
	}
	if req.Effort != "" { // models without reasoning reject the field
		params.Reasoning = shared.ReasoningParam{Effort: shared.ReasoningEffort(req.Effort)}
	}

	out := make(chan llm.Event, 16)
	go func() {
		defer close(out)
		send := func(e llm.Event) bool {
			select {
			case out <- e:
				return true
			case <-ctx.Done():
				return false
			}
		}
		err := c.run(ctx, params, send)
		if err != nil && ctx.Err() == nil {
			send(llm.Event{Kind: llm.KindError, Message: c.describe(err, req.Model, req.Effort), Err: loggable(err)})
		}
	}()
	return out
}

// CheckKey implements llm.Client with one tiny request to the model. There is
// no free way: an endpoint may list its models without a key. Any answer counts
// as success.
func (c *Client) CheckKey(ctx context.Context, model string) error {
	if model == "" {
		return llm.ErrNotChecked
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	done := false
	err := c.run(ctx, responses.ResponseNewParams{
		Model:           model,
		Input:           responses.ResponseNewParamsInputUnion{OfString: param.NewOpt(checkText)},
		MaxOutputTokens: param.NewOpt[int64](checkMaxTokens),
		Store:           param.NewOpt(false),
	}, func(e llm.Event) bool {
		done = done || e.Kind == llm.KindDone
		return true
	}, option.WithMaxRetries(0))
	switch {
	case isStatus(err, 401):
		return llm.ErrInvalidKey
	case err != nil:
		return err
	case ctx.Err() != nil:
		return ctx.Err()
	case !done:
		return errors.New("the answer ended unexpectedly")
	}
	return nil
}

// run sends one request and passes the deltas and the end of the answer to
// send, until send returns false. An error is returned, not sent. If the stream
// ends without a final event, there is no KindDone and no error.
func (c *Client) run(ctx context.Context, params responses.ResponseNewParams, send func(llm.Event) bool, opts ...option.RequestOption) error {
	stream := c.responses.NewStreaming(ctx, params, opts...)
	defer func() { _ = stream.Close() }()

	refused := false
	for stream.Next() {
		// The decoder reads the type from the JSON. Some endpoints send every
		// event under the same SSE event name.
		switch ev := stream.Current().AsAny().(type) {
		case responses.ResponseTextDeltaEvent:
			if ev.Delta != "" && !send(llm.Event{Kind: llm.KindDelta, Text: ev.Delta}) {
				return nil
			}
		case responses.ResponseRefusalDeltaEvent, responses.ResponseRefusalDoneEvent:
			refused = true
		case responses.ResponseCompletedEvent:
			reason := "end_turn"
			if refused {
				reason = "refusal"
			}
			send(llm.Event{Kind: llm.KindDone, StopReason: reason, Usage: usage(ev.Response.Usage)})
			return nil
		case responses.ResponseIncompleteEvent:
			send(llm.Event{
				Kind:       llm.KindDone,
				StopReason: stopReason(string(ev.Response.IncompleteDetails.Reason)),
				Usage:      usage(ev.Response.Usage),
			})
			return nil
		case responses.ResponseFailedEvent:
			return &answerError{code: string(ev.Response.Error.Code), detail: ev.Response.Error.Message}
		case responses.ResponseErrorEvent:
			return &answerError{code: ev.Code, detail: ev.Message}
		}
	}
	return stream.Err()
}

// stopReason maps the reason of an incomplete answer to the stop reasons the
// result window knows. Some endpoints say "max_tokens" instead of the
// documented "max_output_tokens".
func stopReason(reason string) string {
	switch reason {
	case "max_output_tokens", "max_tokens":
		return "max_tokens"
	case "content_filter":
		return "refusal"
	}
	return reason
}

// usage converts the token counts. The API's input tokens include the cached
// ones, llm.Usage counts them apart. Output tokens include reasoning tokens.
func usage(u responses.ResponseUsage) llm.Usage {
	read, write := u.InputTokensDetails.CachedTokens, u.InputTokensDetails.CacheWriteTokens
	return llm.Usage{
		InputTokens:      max(0, u.InputTokens-read-write),
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  read,
		CacheWriteTokens: write,
	}
}
