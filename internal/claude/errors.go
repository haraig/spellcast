package claude

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go"

	"spellcast/internal/llm"
)

// Describe implements llm.Client.
func (c *Client) Describe(err error, model string) string {
	return c.describe(err, model, "")
}

// describe turns an error into a message for the user. effort is the one of
// the request.
func (c *Client) describe(err error, model, effort string) string {
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return llm.DescribeOther(c.provider, err)
	}
	var body struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(apiErr.RawJSON()), &body) // no detail on failure
	if apiErr.StatusCode == 200 {                       // the answer had started
		return llm.DescribeStreamError(c.provider, body.Error.Message)
	}
	return llm.DescribeHTTP(llm.HTTPError{
		Provider: c.provider, Status: apiErr.StatusCode, Model: model, Effort: effort, Detail: body.Error.Message,
	})
}

// loggable returns what the log may show of err. The SDK's API errors contain
// the response body, and an API can quote the user's text in it.
func loggable(err error) error {
	var apiErr *anthropic.Error
	if errors.As(err, &apiErr) {
		return fmt.Errorf("HTTP %d (request ID %q)", apiErr.StatusCode, apiErr.RequestID)
	}
	return llm.LoggableError(err)
}
