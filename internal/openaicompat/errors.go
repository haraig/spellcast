package openaicompat

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/openai/openai-go/v4/packages/ssestream"
	"github.com/openai/openai-go/v4/responses"

	"spellcast/internal/llm"
)

// answerError is an error that the endpoint reports inside the stream. detail
// is for the user only: it can quote the request.
type answerError struct{ code, detail string }

func (e *answerError) Error() string {
	if codePattern.MatchString(e.code) {
		return "the endpoint reported an error (" + e.code + ")"
	}
	return "the endpoint reported an error"
}

// codePattern matches real error codes, so that no free text gets into the log.
var codePattern = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// Describe implements llm.Client.
func (c *Client) Describe(err error, model string) string {
	return c.describe(err, model, "")
}

// describe turns an error into a message for the user. effort is the one of
// the request.
func (c *Client) describe(err error, model, effort string) string {
	var apiErr *responses.Error
	if errors.As(err, &apiErr) {
		return llm.DescribeHTTP(llm.HTTPError{
			Provider: c.provider, Status: apiErr.StatusCode, Model: model, Effort: effort, Detail: apiErr.Message,
		})
	}
	if detail, ok := streamDetail(err); ok {
		return llm.DescribeStreamError(c.provider, detail)
	}
	return llm.DescribeOther(c.provider, err)
}

// streamDetail returns the endpoint's text of an error inside the stream.
func streamDetail(err error) (string, bool) {
	var ae *answerError
	if errors.As(err, &ae) {
		return ae.detail, true
	}
	var se *ssestream.StreamError
	if errors.As(err, &se) {
		var body struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(se.Event.Data, &body) // no message on failure
		return body.Error.Message, true
	}
	return "", false
}

// loggable returns what the log may show of err.
func loggable(err error) error {
	var apiErr *responses.Error
	if errors.As(err, &apiErr) {
		return fmt.Errorf("HTTP %d", apiErr.StatusCode)
	}
	var ae *answerError
	if errors.As(err, &ae) {
		return ae // its text has only the code
	}
	return llm.LoggableError(err)
}

func isStatus(err error, code int) bool {
	var apiErr *responses.Error
	return errors.As(err, &apiErr) && apiErr.StatusCode == code
}
