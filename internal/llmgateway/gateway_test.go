package llmgateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/config"
)

// recordingSink captures gateway telemetry events emitted during unit tests.
type recordingSink struct {
	// events contains the ordered LLM gateway telemetry records observed by the test sink.
	events []Event
}

// EmitLLMEvent appends a gateway telemetry event to the in-memory test sink.
func (s *recordingSink) EmitLLMEvent(event Event) {
	s.events = append(s.events, event)
}

// TestGatewayRotatesKeysAndStripsSensitiveHeaders verifies the local provider gateway keeps
// Google AI Studio keys server-side while still exposing an OpenAI-compatible surface to Hermes.
func TestGatewayRotatesKeysAndStripsSensitiveHeaders(t *testing.T) {
	var seenAuth []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		if got := r.Header.Get("X-Api-Key"); got != "" {
			t.Fatalf("gateway leaked Manax API key header upstream: %q", got)
		}
		if got := r.Header.Get("X-Custom"); got != "preserved" {
			t.Fatalf("gateway did not preserve non-sensitive header, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
	}))
	defer server.Close()

	keysFile := filepath.Join(t.TempDir(), "keys")
	if err := os.WriteFile(keysFile, []byte("google-key-one-0123456789\ngoogle-key-two-0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE", keysFile)

	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.DefaultModel = "gemini-2.5-flash"
	cfg.ModelProvider.BaseURL = server.URL + "/v1beta/openai/"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.LocalGatewayPathPrefix = "/manax/llm/openai/"
	cfg.Normalize()

	sink := &recordingSink{}
	gateway, err := New(cfg, sink)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/manax/llm/openai/chat/completions", strings.NewReader(`{"model":"gemini-2.5-flash"}`))
		req.RemoteAddr = "127.0.0.1:54000"
		req.Header.Set("Authorization", "Bearer client-token-that-must-not-leak")
		req.Header.Set("X-Api-Key", "manax-token-that-must-not-leak")
		req.Header.Set("X-Custom", "preserved")
		res := httptest.NewRecorder()
		gateway.ServeHTTP(res, req, "req-test")
		if res.Code != http.StatusOK {
			t.Fatalf("request %d returned HTTP %d: %s", i, res.Code, res.Body.String())
		}
	}
	if want := []string{"Bearer google-key-one-0123456789", "Bearer google-key-two-0123456789"}; strings.Join(seenAuth, "|") != strings.Join(want, "|") {
		t.Fatalf("unexpected upstream authorization headers: got %v want %v", seenAuth, want)
	}
	var responseEvent *Event
	for i := range sink.events {
		if sink.events[i].Type == "llm_gateway_response" {
			responseEvent = &sink.events[i]
		}
	}
	if responseEvent == nil {
		t.Fatalf("gateway did not emit response event: %#v", sink.events)
	}
	if responseEvent.Error != "" {
		t.Fatalf("successful gateway response should not be logged as an error: %q", responseEvent.Error)
	}
	if responseEvent.BytesOut <= 0 {
		t.Fatalf("successful gateway response should report copied bytes, got %d", responseEvent.BytesOut)
	}
}

// TestGatewayRejectsForwardedExternalAccess verifies the private LLM gateway cannot be used
// directly by internet clients that arrive through nginx or another forwarding proxy.
func TestGatewayRejectsForwardedExternalAccess(t *testing.T) {
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS", "google-key-one-0123456789")
	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.DefaultModel = "gemini-2.5-flash"
	cfg.ModelProvider.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.LocalGatewayPathPrefix = "/manax/llm/openai/"
	cfg.Normalize()
	gateway, err := New(cfg, &recordingSink{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/manax/llm/openai/chat/completions", strings.NewReader("{}"))
	req.RemoteAddr = "127.0.0.1:54000"
	req.Header.Set("X-Forwarded-For", "203.0.113.10")
	res := httptest.NewRecorder()
	gateway.ServeHTTP(res, req, "req-external")
	if res.Code != http.StatusForbidden {
		t.Fatalf("expected external forwarded access to be rejected, got HTTP %d", res.Code)
	}
}

// TestGatewayRetriesRetryableProviderStatusWithNextKey verifies that transient quota and provider
// failures use the next Google AI Studio key instead of returning the first retryable response.
func TestGatewayRetriesRetryableProviderStatusWithNextKey(t *testing.T) {
	var seenAuth []string
	attempt := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempt++
		seenAuth = append(seenAuth, r.Header.Get("Authorization"))
		if attempt == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"quota"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	keysFile := filepath.Join(t.TempDir(), "keys")
	if err := os.WriteFile(keysFile, []byte("google-key-one-0123456789\ngoogle-key-two-0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE", keysFile)

	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.BaseURL = server.URL + "/v1beta/openai/"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.GatewayMaxAttempts = 2
	cfg.ModelProvider.GatewayRetryBackoffMillis = 0
	cfg.Normalize()

	sink := &recordingSink{}
	gateway, err := New(cfg, sink)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/manax/llm/openai/chat/completions", strings.NewReader(`{"model":"gemini-2.5-flash"}`))
	req.RemoteAddr = "127.0.0.1:54000"
	res := httptest.NewRecorder()
	gateway.ServeHTTP(res, req, "req-retry")
	if res.Code != http.StatusOK {
		t.Fatalf("expected retry to succeed, got HTTP %d: %s", res.Code, res.Body.String())
	}
	if want := []string{"Bearer google-key-one-0123456789", "Bearer google-key-two-0123456789"}; strings.Join(seenAuth, "|") != strings.Join(want, "|") {
		t.Fatalf("unexpected authorization sequence: got %v want %v", seenAuth, want)
	}
	var sawRetry bool
	for _, event := range sink.events {
		if event.Type == "llm_gateway_retry" && event.Status == http.StatusTooManyRequests && event.Attempt == 1 && event.MaxAttempts == 2 {
			sawRetry = true
		}
	}
	if !sawRetry {
		t.Fatalf("expected retry event with attempt metadata, got %#v", sink.events)
	}
}

// TestGatewayRejectsOversizedReplayBody verifies retry buffering has an explicit memory bound.
func TestGatewayRejectsOversizedReplayBody(t *testing.T) {
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS", "google-key-one-0123456789")
	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.GatewayMaxRequestBytes = 16
	cfg.Normalize()
	gateway, err := New(cfg, &recordingSink{})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/manax/llm/openai/chat/completions", strings.NewReader(strings.Repeat("x", 64)))
	req.RemoteAddr = "127.0.0.1:54000"
	res := httptest.NewRecorder()
	gateway.ServeHTTP(res, req, "req-large")
	if res.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected oversized gateway body to be rejected, got HTTP %d", res.Code)
	}
}

// TestGatewayAttemptSequenceDoesNotRepeatKeysWithinOneRequest verifies concurrent global rotation
// cannot cause a retry sequence to reuse the same provider key before all configured keys are tried.
func TestGatewayAttemptSequenceDoesNotRepeatKeysWithinOneRequest(t *testing.T) {
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS", "google-key-one-0123456789,google-key-two-0123456789,google-key-three-0123456789")
	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.GatewayMaxAttempts = 3
	cfg.Normalize()
	gateway, err := New(cfg, &recordingSink{})
	if err != nil {
		t.Fatal(err)
	}
	gateway.counter.Store(1)
	_, first := gateway.keyAt(gateway.nextStartIndex())
	_, second := gateway.keyAt(first + 1)
	_, third := gateway.keyAt(first + 2)
	if first != 1 || second != 2 || third != 0 {
		t.Fatalf("unexpected per-request key sequence: %d, %d, %d", first, second, third)
	}
}

// TestGatewayRetryAfterDelayIsCapped verifies provider Retry-After headers are honored but bounded
// so a single quota response cannot stall the local Hermes request path indefinitely.
func TestGatewayRetryAfterDelayIsCapped(t *testing.T) {
	t.Setenv("MANAX_GOOGLE_AI_STUDIO_API_KEYS", "google-key-one-0123456789")
	cfg := config.Default()
	cfg.ModelProvider.Provider = "google_ai_studio"
	cfg.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
	cfg.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
	cfg.ModelProvider.LocalGatewayEnabled = true
	cfg.ModelProvider.GatewayRetryBackoffMillis = 25
	cfg.ModelProvider.GatewayMaxRetryAfterMillis = 50
	cfg.Normalize()
	gateway, err := New(cfg, &recordingSink{})
	if err != nil {
		t.Fatal(err)
	}
	response := &http.Response{Header: http.Header{"Retry-After": []string{"120"}}}
	if got := gateway.retryDelay(response); got.Milliseconds() != 50 {
		t.Fatalf("expected Retry-After delay to be capped at 50ms, got %s", got)
	}
	if got := gateway.retryDelay(&http.Response{Header: http.Header{}}); got.Milliseconds() != 25 {
		t.Fatalf("expected fallback retry delay of 25ms, got %s", got)
	}
}
