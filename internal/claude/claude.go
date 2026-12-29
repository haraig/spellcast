// Package claude wraps the Anthropic Go SDK: it streams one answer per request.
package claude

import (
	"context"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"spellcast/internal/llm"
)

// defaultBaseURL is the official API.
const defaultBaseURL = "https://api.anthropic.com"

// Client talks to the Claude API, or to a server with the same API.
type Client struct {
	provider string // its name in the config, for messages
	messages anthropic.MessageService
	models   anthropic.ModelService
}

var _ llm.Client = (*Client)(nil)

// New creates a client for the provider with this name. An empty baseURL means
// the official API. An empty apiKey sends no key: local servers need none.
// Extra options are for tests.
//
// It does not use anthropic.NewClient, which reads the address, credentials, a
// profile and extra headers from the environment. Only Spellcast's config and
// key store decide what is sent.
func New(provider, baseURL, apiKey string, opts ...option.RequestOption) *Client {
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	base := []option.RequestOption{option.WithBaseURL(baseURL), option.WithHTTPClient(llm.HTTPClient)}
	if apiKey != "" {
		base = append(base, option.WithAPIKey(apiKey))
	}
	opts = append(base, opts...)
	return &Client{
		provider: provider,
		messages: anthropic.NewMessageService(opts...),
		models:   anthropic.NewModelService(opts...),
	}
}

// Stream sends the request and streams the answer. Thinking is left at the
// model's default, steered only by the effort level; there are no sampling
// parameters.
func (c *Client) Stream(ctx context.Context, req llm.Request) <-chan llm.Event {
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

		stream := c.messages.NewStreaming(ctx, anthropic.MessageNewParams{
			Model:     anthropic.Model(req.Model),
			MaxTokens: int64(req.MaxTokens),
			// An empty effort leaves output_config out of the request.
			OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(req.Effort)},
			System:       []anthropic.TextBlockParam{{Text: llm.SystemPrompt(req.Instructions, req.Prompt, req.Output, req.Notes)}},
			Messages: []anthropic.MessageParam{
				anthropic.NewUserMessage(anthropic.NewTextBlock(llm.UserMessage(req.Text))),
			},
		})
		defer func() { _ = stream.Close() }()

		var msg anthropic.Message
		for stream.Next() {
			ev := stream.Current()
			if err := msg.Accumulate(ev); err != nil {
				send(llm.Event{
					Kind:    llm.KindError,
					Message: c.describe(fmt.Errorf("reading the answer: %w", err), req.Model, req.Effort),
					Err:     fmt.Errorf("reading the answer: %w", loggable(err)),
				})
				return
			}
			if d, ok := ev.AsAny().(anthropic.ContentBlockDeltaEvent); ok {
				if t, ok := d.Delta.AsAny().(anthropic.TextDelta); ok && t.Text != "" {
					if !send(llm.Event{Kind: llm.KindDelta, Text: t.Text}) {
						return
					}
				}
			}
		}
		if ctx.Err() != nil {
			return // cancelled: the caller is no longer interested
		}
		if err := stream.Err(); err != nil {
			send(llm.Event{Kind: llm.KindError, Message: c.describe(err, req.Model, req.Effort), Err: loggable(err)})
			return
		}
		send(llm.Event{Kind: llm.KindDone, StopReason: string(msg.StopReason), Usage: llm.Usage{
			InputTokens:      msg.Usage.InputTokens,
			OutputTokens:     msg.Usage.OutputTokens,
			CacheReadTokens:  msg.Usage.CacheReadInputTokens,
			CacheWriteTokens: msg.Usage.CacheCreationInputTokens,
		}})
	}()
	return out
}
