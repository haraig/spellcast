package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go/option"

	"spellcast/internal/llm"
)

// sse builds a streamed answer with the given text pieces and stop reason.
func sse(stopReason string, pieces ...string) string {
	var b strings.Builder
	ev := func(name, data string) { fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", name, data) }
	ev("message_start", `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}}`)
	ev("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)
	for _, p := range pieces {
		d, _ := json.Marshal(p)
		ev("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":`+string(d)+`}}`)
	}
	ev("content_block_stop", `{"type":"content_block_stop","index":0}`)
	ev("message_delta", `{"type":"message_delta","delta":{"stop_reason":"`+stopReason+`","stop_sequence":null},"usage":{"output_tokens":2}}`)
	ev("message_stop", `{"type":"message_stop"}`)
	return b.String()
}

func newClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New("anthropic", srv.URL, "test-key", option.WithMaxRetries(0))
}

func collect(t *testing.T, ch <-chan llm.Event) []llm.Event {
	t.Helper()
	var evs []llm.Event
	timeout := time.After(5 * time.Second)
	for {
		select {
		case e, ok := <-ch:
			if !ok {
				return evs
			}
			evs = append(evs, e)
		case <-timeout:
			t.Fatal("stream did not finish")
		}
	}
}

func TestStreamRequestAndEvents(t *testing.T) {
	var gotKey string
	var body map[string]any
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse("end_turn", "Hal", "lo ", "Grüße 👋"))
	})

	evs := collect(t, c.Stream(context.Background(), llm.Request{
		Model: "claude-haiku-5-5", MaxTokens: 123, Prompt: "Translate.", Output: llm.OutputPlain, Text: "Hallo",
	}))

	var text string
	for _, e := range evs[:len(evs)-1] {
		if e.Kind != llm.KindDelta {
			t.Fatalf("unexpected event %+v", e)
		}
		text += e.Text
	}
	if text != "Hallo Grüße 👋" {
		t.Errorf("text = %q", text)
	}
	if last := evs[len(evs)-1]; last.Kind != llm.KindDone || last.StopReason != "end_turn" {
		t.Errorf("last event = %+v", last)
	} else if want := (llm.Usage{InputTokens: 1, OutputTokens: 2}); last.Usage != want {
		// input from message_start, final output count from message_delta
		t.Errorf("usage = %+v, want %+v", last.Usage, want)
	}

	if gotKey != "test-key" {
		t.Errorf("x-api-key = %q", gotKey)
	}
	if body["model"] != "claude-haiku-5-5" || body["max_tokens"] != float64(123) || body["stream"] != true {
		t.Errorf("request body = %v", body)
	}
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking", "output_config"} {
		if _, ok := body[k]; ok {
			t.Errorf("request must not set %q", k)
		}
	}
	sys := body["system"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.HasPrefix(sys, "Translate.") || !strings.Contains(sys, "Answer in plain text") {
		t.Errorf("system = %q", sys)
	}
	user := body["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"].(string)
	if user != "<text>\nHallo\n</text>" {
		t.Errorf("user message = %q", user)
	}
}

func TestStreamEffort(t *testing.T) {
	var body map[string]any
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse("end_turn", "ok"))
	})
	collect(t, c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1, Effort: "low", Text: "x"}))
	oc, _ := body["output_config"].(map[string]any)
	if oc["effort"] != "low" || len(oc) != 1 {
		t.Errorf("output_config = %v", body["output_config"])
	}
}

func TestStreamMaxTokens(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse("max_tokens", "cut"))
	})
	evs := collect(t, c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1, Text: "x"}))
	if last := evs[len(evs)-1]; last.Kind != llm.KindDone || last.StopReason != "max_tokens" {
		t.Errorf("last event = %+v", last)
	}
}

func TestStreamAPIError(t *testing.T) {
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`)
	})
	evs := collect(t, c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1, Text: "x"}))
	if len(evs) != 1 || evs[0].Kind != llm.KindError {
		t.Fatalf("events = %+v", evs)
	}
	if msg := evs[0].Message; !strings.Contains(msg, "Set API key") {
		t.Errorf("message = %q", msg)
	}
}

func TestDescribeStatusCodes(t *testing.T) {
	tests := map[int]string{
		http.StatusTooManyRequests:       "Rate limit",
		http.StatusNotFound:              `"the-model"`,
		http.StatusServiceUnavailable:    "having problems",
		http.StatusBadRequest:            `"anthropic" rejected the request: boom`,
		http.StatusRequestEntityTooLarge: "too large",
	}
	for code, want := range tests {
		c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"x","message":"boom"}}`)
		})
		evs := collect(t, c.Stream(context.Background(), llm.Request{Model: "the-model", MaxTokens: 1, Text: "x"}))
		if msg := evs[0].Message; !strings.Contains(msg, want) {
			t.Errorf("HTTP %d: message %q does not contain %q", code, msg, want)
		}
	}
}

func TestStreamCancel(t *testing.T) {
	started := make(chan struct{})
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, sse("end_turn", "first")[:300]) // incomplete: the stream hangs open
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	ch := c.Stream(ctx, llm.Request{Model: "m", MaxTokens: 1, Text: "x"})
	<-started
	cancel()
	select {
	case e, ok := <-ch:
		if ok && e.Kind != llm.KindDelta {
			t.Errorf("event after cancel: %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("channel did not close after cancel")
	}
	for range ch { // drain: must close without Done or Error
	}
}

func TestCheckKey(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if status == http.StatusOK {
			_, _ = io.WriteString(w, `{"data":[],"has_more":false,"first_id":null,"last_id":null}`)
		} else {
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"authentication_error","message":"invalid"}}`)
		}
	}))
	defer srv.Close()
	c := New("anthropic", srv.URL, "k", option.WithMaxRetries(0))

	if err := c.CheckKey(context.Background(), ""); err != nil {
		t.Errorf("valid key: %v", err)
	}
	status = http.StatusUnauthorized
	if err := c.CheckKey(context.Background(), ""); !errors.Is(err, llm.ErrInvalidKey) {
		t.Errorf("rejected key: %v", err)
	}
	status = http.StatusServiceUnavailable
	if err := c.CheckKey(context.Background(), ""); err == nil || errors.Is(err, llm.ErrInvalidKey) {
		t.Errorf("server error must be 'could not check', got %v", err)
	}
}

// The API can quote the request in an error. The user may see that, the log not.
func TestErrorsForTheLogHaveNoBody(t *testing.T) {
	const secret = "my secret text"
	tests := map[string]http.HandlerFunc{
		"HTTP error": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("request-id", "req_1")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"invalid_request_error","message":"bad: `+secret+`"}}`)
		},
		"error event": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "event: error\ndata: "+`{"type":"error","error":{"type":"api_error","message":"bad: `+secret+`"}}`+"\n\n")
		},
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			evs := collect(t, newClient(t, h).Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1, Text: secret}))
			last := evs[len(evs)-1]
			if last.Kind != llm.KindError || !strings.Contains(last.Message, "reported an error: bad") && !strings.Contains(last.Message, "rejected the request: bad") || last.Err == nil {
				t.Fatalf("last event = %+v", last)
			}
			if strings.Contains(last.Err.Error(), secret) {
				t.Errorf("Err = %q must not quote the API", last.Err)
			}
		})
	}
}

// Only the config and the key store decide what is sent, not the environment.
func TestEnvironmentIsIgnored(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "env-key")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "env-token")
	t.Setenv("ANTHROPIC_PROFILE", "env-profile")
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "X-Env: env-header")
	for _, key := range []string{"test-key", ""} {
		var header http.Header
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header = r.Header.Clone()
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, sse("end_turn", "ok"))
		}))
		defer srv.Close()
		evs := collect(t, New("local", srv.URL, key, option.WithMaxRetries(0)).Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}))
		if len(evs) != 2 || header.Get("X-Api-Key") != key || header.Get("Anthropic-Version") == "" {
			t.Fatalf("events = %+v, header = %v", evs, header)
		}
		for k, v := range header {
			if strings.Contains(strings.Join(v, " "), "env-") {
				t.Errorf("header %s = %v comes from the environment", k, v)
			}
		}
	}
}

// The server accepts the connection, but never answers.
func TestUnreachableProviderFailsSoon(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()

	start := time.Now()
	c := New("anthropic", "https://"+ln.Addr().String(), "k", option.WithMaxRetries(0))
	var evs []llm.Event
	for e := range c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}) {
		evs = append(evs, e)
	}
	if len(evs) != 1 || !strings.Contains(evs[0].Message, `Cannot reach "anthropic"`) {
		t.Errorf("events = %+v", evs)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("failed after %v", d)
	}
}
