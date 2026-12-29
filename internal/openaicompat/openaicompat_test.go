package openaicompat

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

	"github.com/openai/openai-go/v4/option"

	"spellcast/internal/llm"
)

const usageJSON = `"usage":{"input_tokens":100,"input_tokens_details":{"cached_tokens":60,"cache_write_tokens":10},"output_tokens":7,"output_tokens_details":{"reasoning_tokens":3},"total_tokens":107}`

// sse builds a stream of events. With sameName every event has the SSE name
// "event", as some endpoints send it; the type is then only in the JSON.
func sse(sameName bool, events ...string) string {
	var b strings.Builder
	for _, data := range events {
		var e struct{ Type string }
		_ = json.Unmarshal([]byte(data), &e)
		if sameName {
			e.Type = "event"
		}
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", e.Type, data)
	}
	return b.String()
}

func delta(text string) string {
	d, _ := json.Marshal(text)
	return `{"type":"response.output_text.delta","item_id":"i","output_index":0,"content_index":0,"delta":` + string(d) + `}`
}

func completed() string {
	return `{"type":"response.completed","response":{"id":"r","status":"completed",` + usageJSON + `}}`
}

func incomplete(reason string) string {
	return `{"type":"response.incomplete","response":{"id":"r","status":"incomplete","incomplete_details":{"reason":"` + reason + `"},` + usageJSON + `}}`
}

func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, body)
	}
}

func status(code int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(body, "{") {
			w.Header().Set("Content-Type", "application/json")
		}
		w.WriteHeader(code)
		_, _ = io.WriteString(w, body)
	}
}

func newClient(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return New("work", srv.URL+"/v1", "test-key", option.WithMaxRetries(0))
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

func ask(t *testing.T, h http.HandlerFunc, req llm.Request) []llm.Event {
	t.Helper()
	return collect(t, newClient(t, h).Stream(context.Background(), req))
}

func TestRequest(t *testing.T) {
	for _, slash := range []string{"", "/"} {
		var path, auth string
		var body map[string]any
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path, auth = r.URL.Path, r.Header.Get("Authorization")
			body = nil
			_ = json.NewDecoder(r.Body).Decode(&body)
			answer(sse(false, completed()))(w, r)
		}))
		defer srv.Close()
		c := New("work", srv.URL+"/v1"+slash, "test-key", option.WithMaxRetries(0))

		req := llm.Request{Model: "example-model:v1", MaxTokens: 123, Prompt: "Translate.", Output: llm.OutputPlain, Text: "Hallo"}
		collect(t, c.Stream(context.Background(), req))
		if path != "/v1/responses" || auth != "Bearer test-key" {
			t.Errorf("path = %q, Authorization = %q", path, auth)
		}
		want := map[string]any{
			"model":             "example-model:v1",
			"instructions":      llm.SystemPrompt("", "Translate.", llm.OutputPlain, false),
			"input":             "<text>\nHallo\n</text>",
			"max_output_tokens": float64(123),
			"store":             false,
			"stream":            true,
		}
		for k, v := range want {
			if body[k] != v {
				t.Errorf("%s = %v, want %v", k, body[k], v)
			}
		}
		if len(body) != len(want) {
			t.Errorf("unexpected fields in the request: %v", body)
		}

		req.Effort = "low"
		collect(t, c.Stream(context.Background(), req))
		if r, _ := body["reasoning"].(map[string]any); len(r) != 1 || r["effort"] != "low" {
			t.Errorf("reasoning = %v", body["reasoning"])
		}
	}
}

func TestNoKeySendsNoAuthorization(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "env-key")
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if v, ok := r.Header["Authorization"]; ok {
			t.Errorf("Authorization = %q", v)
		}
		answer(sse(false, delta("ok"), completed()))(w, r)
	}))
	defer srv.Close()
	evs := collect(t, New("work", srv.URL+"/v1", "", option.WithMaxRetries(0)).Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}))
	if !called || len(evs) != 2 {
		t.Errorf("called = %v, events = %+v", called, evs)
	}
}

// Only the config and the key store decide what is sent, not the environment.
func TestEnvironmentIsIgnored(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "http://127.0.0.1:1/v1")
	t.Setenv("OPENAI_API_KEY", "env-key")
	t.Setenv("OPENAI_ORG_ID", "env-org")
	t.Setenv("OPENAI_PROJECT_ID", "env-project")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "X-Env: env-header")
	var header http.Header
	evs := ask(t, func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		answer(sse(false, completed()))(w, r)
	}, llm.Request{Model: "m", MaxTokens: 1})
	if len(evs) != 1 || header.Get("Authorization") != "Bearer test-key" {
		t.Fatalf("events = %+v, header = %v", evs, header)
	}
	for k, v := range header {
		if strings.Contains(strings.Join(v, " "), "env-") {
			t.Errorf("header %s = %v comes from the environment", k, v)
		}
	}
}

// The SDK is the second guard behind the config validation.
func TestKeyIsNotSentOverPlainHTTPToOtherHosts(t *testing.T) {
	c := New("work", "http://example.invalid/v1", "test-key", option.WithMaxRetries(0))
	evs := collect(t, c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}))
	if len(evs) != 1 || evs[0].Kind != llm.KindError || !strings.Contains(evs[0].Message, "require HTTPS") {
		t.Errorf("events = %+v", evs)
	}
}

func TestAnswer(t *testing.T) {
	for _, sameName := range []bool{false, true} {
		evs := ask(t, answer(sse(sameName,
			`{"type":"response.created","response":{"id":"r","status":"in_progress"}}`,
			delta("Hal"), delta(""), delta("lo "), delta("Grüße 👋"), completed(),
		)), llm.Request{Model: "m", MaxTokens: 1})
		var text string
		for _, e := range evs[:len(evs)-1] {
			if e.Kind != llm.KindDelta || e.Text == "" {
				t.Fatalf("unexpected event %+v", e)
			}
			text += e.Text
		}
		if text != "Hallo Grüße 👋" {
			t.Errorf("text = %q", text)
		}
		want := llm.Event{Kind: llm.KindDone, StopReason: "end_turn", Usage: llm.Usage{
			InputTokens: 30, OutputTokens: 7, CacheReadTokens: 60, CacheWriteTokens: 10,
		}}
		if last := evs[len(evs)-1]; last != want {
			t.Errorf("last event = %+v, want %+v", last, want)
		}
	}
}

func TestUsageWithoutCacheFields(t *testing.T) {
	evs := ask(t, answer(sse(false, `{"type":"response.completed","response":{"id":"r","status":"completed","usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7}}}`)),
		llm.Request{Model: "m", MaxTokens: 1})
	if want := (llm.Usage{InputTokens: 5, OutputTokens: 2}); len(evs) != 1 || evs[0].Usage != want {
		t.Errorf("events = %+v", evs)
	}
}

func TestStopReasons(t *testing.T) {
	refusal := `{"type":"response.refusal.delta","item_id":"i","output_index":0,"content_index":0,"delta":"I cannot"}`
	tests := []struct {
		name, want string
		events     []string
	}{
		{"documented limit", "max_tokens", []string{delta("cut"), incomplete("max_output_tokens")}},
		{"other limit", "max_tokens", []string{delta("cut"), incomplete("max_tokens")}},
		{"filter", "refusal", []string{incomplete("content_filter")}},
		{"unknown reason", "time_limit", []string{incomplete("time_limit")}},
		{"refusal", "refusal", []string{refusal, completed()}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evs := ask(t, answer(sse(false, tt.events...)), llm.Request{Model: "m", MaxTokens: 1})
			last := evs[len(evs)-1]
			if last.Kind != llm.KindDone || last.StopReason != tt.want || last.Usage.OutputTokens != 7 {
				t.Errorf("last event = %+v, want stop reason %q", last, tt.want)
			}
		})
	}
}

func TestEndWithoutFinalEvent(t *testing.T) {
	evs := ask(t, answer(sse(false, delta("half"))), llm.Request{Model: "m", MaxTokens: 1})
	if len(evs) != 1 || evs[0].Kind != llm.KindDelta {
		t.Errorf("events = %+v, want only the delta", evs)
	}
}

func TestHTTPErrors(t *testing.T) {
	jsonBody := `{"error":{"message":"request exceeds the context size","type":"invalid_request_error","param":null,"code":null}}`
	tests := []struct {
		name     string
		code     int
		body     string
		effort   string
		want     string
		unwanted string
	}{
		{"401 plain text", 401, "authentication failed", "", `"work" rejected the API key`, ""},
		{"403", 403, "{}", "", "permission denied", ""},
		{"404 plain text", 404, "route not found", "", `Model "the-model" was not found at "work"`, ""},
		{"400 without effort", 400, jsonBody, "", "exceeds the context size", "effort"},
		{"400 with effort", 400, jsonBody, "low", `If "the-model" does not support effort levels, remove "effort: low" from the action.` + "\nDetails: ", ""},
		{"400 plain text", 400, "bad", "", "HTTP 400", ""},
		{"400 long", 400, `{"error":{"message":"` + strings.Repeat("x", 5000) + `"}}`, "", "xxx...", strings.Repeat("x", 201)},
		{"413", 413, "", "", "too large", ""},
		{"429", 429, "{}", "", "quota", ""},
		{"500", 500, "{}", "", `"work" is having problems (HTTP 500)`, ""},
		{"418", 418, "{}", "", "HTTP 418", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evs := ask(t, status(tt.code, tt.body), llm.Request{Model: "the-model", MaxTokens: 1, Effort: tt.effort})
			if len(evs) != 1 || evs[0].Kind != llm.KindError {
				t.Fatalf("events = %+v", evs)
			}
			msg := evs[0].Message
			if !strings.Contains(msg, tt.want) || (tt.unwanted != "" && strings.Contains(msg, tt.unwanted)) {
				t.Errorf("message = %q, want it to contain %q, not %q", msg, tt.want, tt.unwanted)
			}
		})
	}
}

func TestNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	evs := collect(t, New("work", srv.URL+"/v1", "k", option.WithMaxRetries(0)).Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}))
	if len(evs) != 1 || !strings.Contains(evs[0].Message, `Cannot reach "work"`) {
		t.Errorf("events = %+v", evs)
	}
}

// The endpoint can quote the request in an error. The user may see that, the log not.
func TestErrorsForTheLogHaveNoDetail(t *testing.T) {
	const secret = "my secret text"
	tests := map[string]http.HandlerFunc{
		"HTTP 400":        status(400, `{"error":{"message":"bad: `+secret+`","code":"`+secret+`"}}`),
		"response.failed": answer(sse(false, `{"type":"response.failed","response":{"id":"r","status":"failed","error":{"code":"server_error","message":"bad: `+secret+`"}}}`)),
		"error event":     answer(sse(false, `{"type":"error","code":"`+secret+`","message":"bad: `+secret+`","param":null,"sequence_number":1}`)),
		"error object":    answer(sse(false, `{"type":"error","error":{"message":"bad: `+secret+`"}}`)),
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			evs := ask(t, h, llm.Request{Model: "m", MaxTokens: 1, Text: secret})
			if len(evs) != 1 || evs[0].Kind != llm.KindError {
				t.Fatalf("events = %+v", evs)
			}
			if !strings.Contains(evs[0].Message, "bad: "+secret) {
				t.Errorf("message = %q must tell the user the reason", evs[0].Message)
			}
			if evs[0].Err == nil || strings.Contains(evs[0].Err.Error(), secret) {
				t.Errorf("Err = %v must not quote the endpoint", evs[0].Err)
			}
		})
	}
}

func TestStreamCancel(t *testing.T) {
	started := make(chan struct{})
	c := newClient(t, func(w http.ResponseWriter, r *http.Request) {
		answer(sse(false, delta("first")))(w, r)
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	})
	ctx, cancel := context.WithCancel(context.Background())
	ch := c.Stream(ctx, llm.Request{Model: "m", MaxTokens: 1})
	<-started
	cancel()
	for _, e := range collect(t, ch) {
		if e.Kind != llm.KindDelta {
			t.Errorf("event after cancel: %+v", e)
		}
	}
}

func TestCheckKey(t *testing.T) {
	var body map[string]any
	check := func(h http.HandlerFunc) error {
		return newClient(t, func(w http.ResponseWriter, r *http.Request) {
			body = nil
			_ = json.NewDecoder(r.Body).Decode(&body)
			h(w, r)
		}).CheckKey(context.Background(), "m")
	}
	if err := check(answer(sse(false, delta("OK"), completed()))); err != nil {
		t.Errorf("good key: %v", err)
	}
	if body["model"] != "m" || body["store"] != false || body["max_output_tokens"] != float64(16) || body["reasoning"] != nil {
		t.Errorf("body = %v", body)
	}
	if err := check(answer(sse(false, incomplete("max_output_tokens")))); err != nil {
		t.Errorf("a truncated answer is fine, got %v", err)
	}
	if err := check(status(401, "authentication failed")); !errors.Is(err, llm.ErrInvalidKey) {
		t.Errorf("rejected key: %v", err)
	}
	for name, h := range map[string]http.HandlerFunc{
		"404": status(404, "route not found"),
		"500": status(500, ""),
		"cut": answer(sse(false, delta("O"))),
	} {
		if err := check(h); err == nil || errors.Is(err, llm.ErrInvalidKey) {
			t.Errorf("%s: err = %v, want another error", name, err)
		}
	}
}

func TestCheckKeyNeedsAModel(t *testing.T) {
	c := New("work", "http://127.0.0.1:1/v1", "k")
	if err := c.CheckKey(context.Background(), ""); !errors.Is(err, llm.ErrNotChecked) {
		t.Errorf("err = %v, want ErrNotChecked", err)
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
	c := New("work", "https://"+ln.Addr().String()+"/v1", "k", option.WithMaxRetries(0))
	var evs []llm.Event
	for e := range c.Stream(context.Background(), llm.Request{Model: "m", MaxTokens: 1}) {
		evs = append(evs, e)
	}
	if len(evs) != 1 || !strings.Contains(evs[0].Message, `Cannot reach "work"`) {
		t.Errorf("events = %+v", evs)
	}
	if d := time.Since(start); d > 8*time.Second {
		t.Errorf("failed after %v", d)
	}
}
