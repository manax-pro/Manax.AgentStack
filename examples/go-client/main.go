// Package main demonstrates direct HTTP access to a deployed Manax.AgentStack WebUI endpoint.
//
// The example intentionally stays in package main so it can be copied into an operator's own
// automation repository without depending on this launcher's internal packages. It uses only the
// Go standard library and targets the current Hermes WebUI HTTP contract documented by the upstream
// project. Hermes WebUI is a fast-moving application, so production callers should treat non-/health
// endpoints as WebUI application endpoints rather than as a stable Manax.AgentStack API contract.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"strings"
	"time"
)

// Client wraps an HTTP client, base URL, and Manax authentication material used to call proxied WebUI endpoints.
type Client struct {
	// BaseURL is the HTTPS origin of the deployed WebUI, for example https://agent.manax.pro.
	BaseURL *url.URL
	// APIKey is the Manax gateway token sent through X-Api-Key for programmatic API access.
	APIKey string
	// HTTP is the underlying client. It owns the cookie jar used after /api/auth/login succeeds.
	HTTP *http.Client
}

// ChatStartResponse is the current response shape returned by POST /api/chat/start.
type ChatStartResponse struct {
	// StreamID identifies the server-side SSE stream read through /api/chat/stream?stream_id=...
	StreamID string `json:"stream_id"`
}

// SSEEvent represents one parsed Server-Sent Events record from the Hermes WebUI streaming endpoint.
type SSEEvent struct {
	// Event is the SSE event type such as token, tool, approval, done, error, or an empty default event name.
	Event string
	// Data is the raw JSON or text payload accumulated from one or more SSE data lines.
	Data string
}

// main parses command-line flags, authenticates if needed, checks health, and optionally sends one chat message.
func main() {
	base := flag.String("base", "https://agent.manax.pro", "Hermes WebUI origin")
	apiKey := flag.String("api-key", os.Getenv("MANAX_API_KEY"), "Manax API key sent through X-Api-Key; defaults to MANAX_API_KEY")
	sessionID := flag.String("session", "", "existing session id; when empty, the example creates a session")
	message := flag.String("message", "", "optional message to send through /api/chat/start")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	client, err := NewClient(*base, *apiKey)
	if err != nil {
		fatal(err)
	}
	if err := client.Health(ctx); err != nil {
		fatal(err)
	}
	fmt.Println("health: ok")

	if strings.TrimSpace(*message) == "" {
		return
	}

	sid := strings.TrimSpace(*sessionID)
	if sid == "" {
		created, err := client.NewSession(ctx)
		if err != nil {
			fatal(err)
		}
		sid = created
		fmt.Printf("session: %s\n", sid)
	}

	streamID, err := client.StartChat(ctx, sid, *message)
	if err != nil {
		fatal(err)
	}
	fmt.Printf("stream: %s\n", streamID)

	if err := client.StreamChat(ctx, streamID, func(event SSEEvent) error {
		if event.Event == "token" {
			var payload struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(event.Data), &payload) == nil {
				fmt.Print(payload.Text)
				return nil
			}
		}
		if event.Event == "done" || event.Event == "error" {
			fmt.Printf("\n%s: %s\n", event.Event, event.Data)
		}
		return nil
	}); err != nil {
		fatal(err)
	}
}

// NewClient validates the base URL and constructs a client that sends X-Api-Key when apiKey is non-empty.
func NewClient(rawBaseURL string, apiKey string) (*Client, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawBaseURL))
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("base URL must use http or https, got %q", parsed.Scheme)
	}
	if parsed.Host == "" {
		return nil, errors.New("base URL must include a host")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	return &Client{
		BaseURL: parsed,
		APIKey:  apiKey,
		HTTP: &http.Client{
			Jar:     jar,
			Timeout: 5 * time.Minute,
		},
	}, nil
}

// Health verifies that the WebUI server is reachable and returning a successful /health response.
func (c *Client) Health(ctx context.Context) error {
	resp, err := c.do(ctx, http.MethodGet, "/health", nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("health returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// NewSession creates an empty WebUI session and returns its current session_id field.
func (c *Client) NewSession(ctx context.Context) (string, error) {
	payload, err := c.doJSON(ctx, http.MethodPost, "/api/session/new", map[string]any{})
	if err != nil {
		return "", err
	}
	var response struct {
		Session struct {
			SessionID string `json:"session_id"`
		} `json:"session"`
	}
	if err := json.Unmarshal(payload, &response); err != nil {
		return "", err
	}
	if response.Session.SessionID == "" {
		return "", fmt.Errorf("/api/session/new response did not contain session.session_id: %s", string(payload))
	}
	return response.Session.SessionID, nil
}

// StartChat sends a message to the WebUI streaming chat endpoint and returns the server-side stream id.
func (c *Client) StartChat(ctx context.Context, sessionID string, message string) (string, error) {
	request := map[string]any{
		"session_id": sessionID,
		"message":    message,
	}
	payload, err := c.doJSON(ctx, http.MethodPost, "/api/chat/start", request)
	if err != nil {
		return "", err
	}
	var response ChatStartResponse
	if err := json.Unmarshal(payload, &response); err != nil {
		return "", err
	}
	if response.StreamID == "" {
		return "", fmt.Errorf("/api/chat/start response did not contain stream_id: %s", string(payload))
	}
	return response.StreamID, nil
}

// StreamChat reads Server-Sent Events from /api/chat/stream until the server closes the stream or the context is cancelled.
func (c *Client) StreamChat(ctx context.Context, streamID string, handle func(SSEEvent) error) error {
	path := "/api/chat/stream?stream_id=" + url.QueryEscape(streamID)
	resp, err := c.do(ctx, http.MethodGet, path, nil, "text/event-stream")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("stream returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return readSSE(resp.Body, handle)
}

// doJSON sends a JSON request and returns a successful JSON response body.
func (c *Client) doJSON(ctx context.Context, method string, path string, body any) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(encoded)
	}
	resp, err := c.do(ctx, method, path, reader, "application/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s %s returned HTTP %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(payload)))
	}
	return payload, nil
}

// do constructs and sends one HTTP request relative to the configured base URL.
func (c *Client) do(ctx context.Context, method string, path string, body io.Reader, contentType string) (*http.Response, error) {
	endpoint := c.BaseURL.ResolveReference(&url.URL{Path: path})
	if strings.Contains(path, "?") {
		parts := strings.SplitN(path, "?", 2)
		endpoint = c.BaseURL.ResolveReference(&url.URL{Path: parts[0], RawQuery: parts[1]})
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint.String(), body)
	if err != nil {
		return nil, err
	}
	if contentType != "" && body != nil {
		req.Header.Set("Content-Type", contentType)
	}
	if strings.TrimSpace(c.APIKey) != "" {
		req.Header.Set("X-Api-Key", c.APIKey)
	}
	if contentType == "text/event-stream" {
		req.Header.Set("Accept", "text/event-stream")
	}
	return c.HTTP.Do(req)
}

// readSSE parses a minimal Server-Sent Events stream and invokes handle for each completed event record.
func readSSE(reader io.Reader, handle func(SSEEvent) error) error {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var event SSEEvent
	var data []string
	flush := func() error {
		if event.Event == "" && len(data) == 0 {
			return nil
		}
		event.Data = strings.Join(data, "\n")
		if err := handle(event); err != nil {
			return err
		}
		event = SSEEvent{}
		data = data[:0]
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			event.Event = value
		case "data":
			data = append(data, value)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return flush()
}

// fatal prints a compact error and exits with a non-zero status.
func fatal(err error) {
	fmt.Fprintln(os.Stderr, "ERROR:", err)
	os.Exit(1)
}
