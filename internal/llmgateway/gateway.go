package llmgateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"manax/agent-stack/internal/config"
)

// EventSink receives structured gateway events without coupling this package to the audit logger implementation.
type EventSink interface {
	// EmitLLMEvent records a gateway event and should not expose provider API keys or request bodies.
	EmitLLMEvent(event Event)
}

// Event describes a provider-gateway request, response, or rejection.
type Event struct {
	// Type is a stable event label such as llm_gateway_request or llm_gateway_response.
	Type string
	// RequestID correlates gateway events with reverse-proxy audit events when available.
	RequestID string
	// Method is the incoming HTTP method.
	Method string
	// Path is the incoming local gateway path.
	Path string
	// Upstream is the redacted upstream provider URL.
	Upstream string
	// Model is the default configured model for this provider gateway.
	Model string
	// Provider is the configured provider name, for example google_ai_studio.
	Provider string
	// KeyIndex is the selected zero-based key-pool index and never contains the key value.
	KeyIndex int
	// Status is the HTTP response code when known.
	Status int
	// DurationMillis is the completed upstream round-trip duration in milliseconds.
	DurationMillis int64
	// BytesOut is the number of bytes copied from the upstream provider response when known.
	BytesOut int64
	// Attempt is the one-based provider-key attempt number for this request.
	Attempt int
	// MaxAttempts is the maximum number of attempts that may be made for this request.
	MaxAttempts int
	// Retryable reports whether the failure or status is eligible for another provider-key attempt.
	Retryable bool
	// RetryAfterMillis is the actual delay selected before the next provider-key attempt.
	RetryAfterMillis int64
	// Error contains a sanitized operational error.
	Error string
}

// Gateway proxies OpenAI-compatible local requests to Google AI Studio while rotating server-side API keys.
type Gateway struct {
	// cfg contains the provider, base URL, local path prefix, and secret locations.
	cfg config.ModelProviderConfig
	// baseURL is the parsed upstream OpenAI-compatible provider base URL.
	baseURL *url.URL
	// keys contains private provider API keys loaded from environment or a secret file.
	keys []string
	// client performs outbound provider calls with conservative timeouts.
	client *http.Client
	// counter is incremented for each request to distribute calls across the key pool.
	counter atomic.Uint64
	// sink receives non-secret audit events for logs and diagnostics.
	sink EventSink
}

// New creates a gateway when the configured provider requires local key-pool routing.
func New(cfg config.StackConfig, sink EventSink) (*Gateway, error) {
	provider := cfg.ModelProvider
	if provider.Provider != "google_ai_studio" || !provider.LocalGatewayEnabled {
		return nil, nil
	}
	keys, err := config.ReadSecretList(provider.APIKeyEnv, provider.APIKeysFileEnv)
	if err != nil {
		return nil, fmt.Errorf("failed to load %s provider keys: %w", provider.Provider, err)
	}
	parsed, err := url.Parse(provider.BaseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("invalid modelProvider.baseUrl %q", provider.BaseURL)
	}
	if !strings.HasSuffix(parsed.Path, "/") {
		parsed.Path += "/"
	}
	return &Gateway{
		cfg:     provider,
		baseURL: parsed,
		keys:    keys,
		client:  &http.Client{Timeout: 10 * time.Minute},
		sink:    sink,
	}, nil
}

// Enabled reports whether this gateway should handle local LLM route prefixes.
func (g *Gateway) Enabled() bool {
	return g != nil && len(g.keys) > 0
}

// Status returns a non-secret diagnostic summary for the authenticated control-plane status API.
func (g *Gateway) Status() map[string]any {
	if !g.Enabled() {
		return map[string]any{"enabled": false}
	}
	return map[string]any{
		"enabled":                        true,
		"provider":                       g.cfg.Provider,
		"model":                          g.cfg.DefaultModel,
		"base_url":                       g.baseURL.String(),
		"key_count":                      len(g.keys),
		"path_prefix":                    g.cfg.LocalGatewayPathPrefix,
		"gateway_max_request_bytes":      g.cfg.GatewayMaxRequestBytes,
		"gateway_max_attempts":           g.maxAttempts(),
		"gateway_retry_backoff_millis":   g.cfg.GatewayRetryBackoffMillis,
		"gateway_max_retry_after_millis": g.cfg.GatewayMaxRetryAfterMillis,
	}
}

// ServeHTTP handles one local OpenAI-compatible request and forwards it to the configured upstream provider.
func (g *Gateway) ServeHTTP(writer http.ResponseWriter, request *http.Request, requestID string) {
	if !g.Enabled() {
		http.Error(writer, "LLM gateway is not enabled", http.StatusNotFound)
		return
	}
	if !isPrivateLocalRequest(request) {
		g.emit(Event{Type: "llm_gateway_rejected", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Status: http.StatusForbidden, Error: "external access rejected"})
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusForbidden)
		_, _ = writer.Write([]byte(`{"error":"local_llm_gateway_is_private"}` + "\n"))
		return
	}
	upstream, err := g.upstreamURL(request.URL)
	if err != nil {
		g.emit(Event{Type: "llm_gateway_error", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Status: http.StatusBadGateway, Error: err.Error()})
		http.Error(writer, err.Error(), http.StatusBadGateway)
		return
	}
	body, err := readBoundedRequestBody(request, g.cfg.GatewayMaxRequestBytes)
	if err != nil {
		g.emit(Event{Type: "llm_gateway_error", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Status: http.StatusRequestEntityTooLarge, Error: err.Error()})
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = writer.Write([]byte(`{"error":"llm_request_too_large"}` + "\n"))
		return
	}

	maxAttempts := g.maxAttempts()
	startIndex := g.nextStartIndex()
	start := time.Now()
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		key, index := g.keyAt(startIndex + attempt - 1)
		g.emit(Event{Type: "llm_gateway_request", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Model: g.cfg.DefaultModel, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, Upstream: upstream.String()})

		response, err := g.doProviderRequest(request, upstream, body, key)
		if err != nil {
			lastErr = err
			retryable := attempt < maxAttempts
			g.emit(Event{Type: "llm_gateway_error", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, Status: http.StatusBadGateway, DurationMillis: time.Since(start).Milliseconds(), Retryable: retryable, Error: err.Error()})
			if retryable {
				delay := g.retryBackoff(request.Context(), nil)
				g.emit(Event{Type: "llm_gateway_retry_wait", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, DurationMillis: time.Since(start).Milliseconds(), Retryable: true, RetryAfterMillis: delay.Milliseconds()})
				continue
			}
			http.Error(writer, "provider request failed", http.StatusBadGateway)
			return
		}

		retryable := isRetryableStatus(response.StatusCode) && attempt < maxAttempts
		if retryable {
			_, _ = io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			delay := g.retryBackoff(request.Context(), response)
			g.emit(Event{Type: "llm_gateway_retry", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Model: g.cfg.DefaultModel, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, Status: response.StatusCode, DurationMillis: time.Since(start).Milliseconds(), Upstream: upstream.String(), Retryable: true, RetryAfterMillis: delay.Milliseconds()})
			continue
		}

		defer response.Body.Close()
		copyHeaders(writer.Header(), response.Header)
		writer.Header().Del("Set-Cookie")
		writer.WriteHeader(response.StatusCode)
		written, copyErr := io.Copy(writer, response.Body)
		status := response.StatusCode
		if copyErr != nil && !errors.Is(copyErr, context.Canceled) {
			g.emit(Event{Type: "llm_gateway_error", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, Status: status, DurationMillis: time.Since(start).Milliseconds(), Error: copyErr.Error()})
			return
		}
		g.emit(Event{Type: "llm_gateway_response", RequestID: requestID, Method: request.Method, Path: request.URL.Path, Provider: g.cfg.Provider, Model: g.cfg.DefaultModel, KeyIndex: index, Attempt: attempt, MaxAttempts: maxAttempts, Status: status, DurationMillis: time.Since(start).Milliseconds(), Upstream: upstream.String(), BytesOut: written})
		return
	}
	if lastErr != nil {
		http.Error(writer, "provider request failed", http.StatusBadGateway)
		return
	}
	http.Error(writer, "provider request failed", http.StatusBadGateway)
}

// doProviderRequest creates and sends one upstream request using a selected provider key.
func (g *Gateway) doProviderRequest(original *http.Request, upstream *url.URL, body []byte, key string) (*http.Response, error) {
	proxied, err := http.NewRequestWithContext(original.Context(), original.Method, upstream.String(), bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("failed to create upstream request: %w", err)
	}
	proxied.ContentLength = int64(len(body))
	copyHeaders(proxied.Header, original.Header)
	proxied.Header.Del("Authorization")
	proxied.Header.Del("X-Api-Key")
	proxied.Header.Set("Authorization", "Bearer "+key)
	proxied.Host = g.baseURL.Host
	return g.client.Do(proxied)
}

// maxAttempts clamps configured retry attempts to the available key count.
func (g *Gateway) maxAttempts() int {
	attempts := g.cfg.GatewayMaxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	if attempts > len(g.keys) {
		attempts = len(g.keys)
	}
	if attempts < 1 {
		return 1
	}
	return attempts
}

// retryBackoff waits before retrying on another key unless the request has already been cancelled.
func (g *Gateway) retryBackoff(ctx context.Context, response *http.Response) time.Duration {
	delay := g.retryDelay(response)
	if delay <= 0 {
		return 0
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	return delay
}

// retryDelay chooses the provider-request retry delay from Retry-After when present, otherwise from the configured fallback.
func (g *Gateway) retryDelay(response *http.Response) time.Duration {
	if response != nil {
		if parsed, ok := parseRetryAfter(response.Header.Get("Retry-After"), time.Now()); ok {
			maxDelay := time.Duration(g.cfg.GatewayMaxRetryAfterMillis) * time.Millisecond
			if maxDelay > 0 && parsed > maxDelay {
				return maxDelay
			}
			return parsed
		}
	}
	if g.cfg.GatewayRetryBackoffMillis <= 0 {
		return 0
	}
	return time.Duration(g.cfg.GatewayRetryBackoffMillis) * time.Millisecond
}

// parseRetryAfter parses either delta-seconds or HTTP-date Retry-After values.
func parseRetryAfter(value string, now time.Time) (time.Duration, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0, true
		}
		return time.Duration(seconds) * time.Second, true
	}
	parsed, err := http.ParseTime(value)
	if err != nil {
		return 0, false
	}
	delay := parsed.Sub(now)
	if delay < 0 {
		return 0, true
	}
	return delay, true
}

// readBoundedRequestBody buffers one LLM request body so retry attempts can safely replay the same JSON payload.
func readBoundedRequestBody(request *http.Request, maxBytes int64) ([]byte, error) {
	if request.Body == nil || request.Body == http.NoBody {
		return nil, nil
	}
	if maxBytes <= 0 {
		maxBytes = 4 * 1024 * 1024
	}
	reader := http.MaxBytesReader(nil, request.Body, maxBytes+1)
	data, err := io.ReadAll(reader)
	if err != nil {
		_ = request.Body.Close()
		return nil, fmt.Errorf("failed to read request body: %w", err)
	}
	_ = request.Body.Close()
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("request body exceeds configured gateway limit of %d bytes", maxBytes)
	}
	request.Body = io.NopCloser(bytes.NewReader(data))
	request.ContentLength = int64(len(data))
	return data, nil
}

// isRetryableStatus identifies provider responses that may succeed with another key or after a short delay.
func isRetryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}

// emit records a gateway event when an audit sink is attached.
func (g *Gateway) emit(event Event) {
	if g != nil && g.sink != nil {
		g.sink.EmitLLMEvent(event)
	}
}

// upstreamURL rewrites the local gateway prefix to the upstream OpenAI-compatible provider base URL.
func (g *Gateway) upstreamURL(incoming *url.URL) (*url.URL, error) {
	if incoming == nil {
		return nil, errors.New("missing request URL")
	}
	prefix := g.cfg.LocalGatewayPathPrefix
	if prefix == "" {
		prefix = "/manax/llm/openai/"
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if !strings.HasPrefix(incoming.Path, prefix) {
		return nil, fmt.Errorf("path %s does not start with gateway prefix %s", incoming.Path, prefix)
	}
	relative := strings.TrimPrefix(incoming.Path, prefix)
	if strings.HasPrefix(relative, "/") || strings.Contains(relative, "..") {
		return nil, fmt.Errorf("unsafe upstream path %q", relative)
	}
	out := *g.baseURL
	out.Path = strings.TrimRight(g.baseURL.Path, "/") + "/" + relative
	out.RawQuery = incoming.RawQuery
	return &out, nil
}

// nextStartIndex selects the first key index for one request-level attempt sequence.
func (g *Gateway) nextStartIndex() int {
	return int(g.counter.Add(1)-1) % len(g.keys)
}

// keyAt returns the provider key at a logical sequence index without exposing the key value to callers or logs.
func (g *Gateway) keyAt(sequenceIndex int) (string, int) {
	index := sequenceIndex % len(g.keys)
	if index < 0 {
		index += len(g.keys)
	}
	return g.keys[index], index
}

// isPrivateLocalRequest rejects nginx-forwarded and remote traffic so provider credentials stay server-side only.
func isPrivateLocalRequest(request *http.Request) bool {
	if request == nil {
		return false
	}
	if request.Header.Get("X-Forwarded-For") != "" || request.Header.Get("X-Real-IP") != "" || request.Header.Get("Forwarded") != "" {
		return false
	}
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		host = request.RemoteAddr
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}

// copyHeaders appends all headers from source to destination except hop-by-hop headers.
func copyHeaders(destination http.Header, source http.Header) {
	for key, values := range source {
		if isHopByHopHeader(key) {
			continue
		}
		for _, value := range values {
			destination.Add(key, value)
		}
	}
}

// isHopByHopHeader reports whether a header must not be forwarded by an HTTP proxy.
func isHopByHopHeader(name string) bool {
	switch strings.ToLower(name) {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "te", "trailer", "transfer-encoding", "upgrade":
		return true
	default:
		return false
	}
}
