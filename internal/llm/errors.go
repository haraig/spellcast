package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

// LoggableError returns what the log may show of an error that is not an API
// error. Network errors stay as they are. Of anything else only the type is
// kept, because its text can contain a piece of the API's answer.
func LoggableError(err error) error {
	var netErr net.Error
	switch {
	case errors.As(err, &netErr),
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, context.Canceled),
		errors.Is(err, io.EOF),
		errors.Is(err, io.ErrUnexpectedEOF):
		return err
	}
	return fmt.Errorf("unexpected error (%T)", err)
}

// maxDetailRunes caps the part of the provider's own error text in a message.
const maxDetailRunes = 200

// HTTPError is what DescribeHTTP needs to know about a failed request.
type HTTPError struct {
	Provider string // its name in the config
	Status   int
	Model    string
	Effort   string // the one that was sent, empty for none
	Detail   string // the provider's own error text, if any
}

// DescribeHTTP turns a failed request into a short message for the user. The
// message can contain the provider's own text, so do not log it.
func DescribeHTTP(e HTTPError) string {
	switch {
	case e.Status == http.StatusUnauthorized:
		return fmt.Sprintf("%q rejected the API key. It may be wrong or expired. Use the tray menu: Set API key…", e.Provider)
	case e.Status == http.StatusPaymentRequired:
		return fmt.Sprintf("The account at %q has a billing problem.", e.Provider)
	case e.Status == http.StatusForbidden:
		return fmt.Sprintf("The API key for %q is not allowed to do this (permission denied).", e.Provider)
	case e.Status == http.StatusNotFound:
		return fmt.Sprintf("Model %q was not found at %q. Check \"model\" and \"base_url\" in the config.", e.Model, e.Provider)
	case e.Status == http.StatusRequestEntityTooLarge:
		return fmt.Sprintf("The selected text is too large for %q.", e.Provider)
	case e.Status == http.StatusTooManyRequests:
		return fmt.Sprintf("Rate limit or quota of %q reached. Try again later.", e.Provider)
	case e.Status == http.StatusBadRequest:
		detail := shorten(e.Detail)
		if e.Effort != "" {
			// The likely cause first: the detail is often hard to understand.
			msg := fmt.Sprintf("%q rejected the request. If %q does not support effort levels, remove \"effort: %s\" from the action.",
				e.Provider, e.Model, e.Effort)
			if detail != "" {
				msg += "\nDetails: " + detail
			}
			return msg
		}
		if detail == "" {
			return fmt.Sprintf("%q rejected the request (HTTP 400).", e.Provider)
		}
		return fmt.Sprintf("%q rejected the request: %s", e.Provider, detail)
	case e.Status >= 500:
		return fmt.Sprintf("%q is having problems (HTTP %d). Try again later.", e.Provider, e.Status)
	}
	return fmt.Sprintf("%q returned an error (HTTP %d).", e.Provider, e.Status)
}

// DescribeStreamError is the message for an error inside a started answer.
func DescribeStreamError(provider, detail string) string {
	if detail = shorten(detail); detail != "" {
		return fmt.Sprintf("%q reported an error: %s", provider, detail)
	}
	return fmt.Sprintf("%q reported an error.", provider)
}

// DescribeOther is the message for an error without an answer of the provider.
func DescribeOther(provider string, err error) string {
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("Cannot reach %q. Check the network connection and \"base_url\" in the config.", provider)
	}
	return "Request failed: " + shorten(err.Error())
}

func shorten(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > maxDetailRunes {
		return string(r[:maxDetailRunes]) + "..."
	}
	return string(r)
}
