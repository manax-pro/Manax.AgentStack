package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestReadSSEFlushesFinalEvent verifies that a stream ending without a blank-line terminator still delivers its last event.
func TestReadSSEFlushesFinalEvent(t *testing.T) {
	t.Parallel()

	var events []SSEEvent
	err := readSSE(strings.NewReader("event: token\ndata: {\"text\":\"hello\"}"), func(event SSEEvent) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("readSSE failed: %v", err)
	}
	if len(events) != 1 || events[0].Event != "token" || events[0].Data != `{"text":"hello"}` {
		t.Fatalf("unexpected events: %#v", events)
	}
}

// TestClientDoPreservesQueryString verifies stream endpoints are called with their stream_id query parameter intact.
func TestClientDoPreservesQueryString(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat/stream" {
			http.Error(w, "unexpected path: "+r.URL.Path, http.StatusBadRequest)
			return
		}
		if got := r.URL.Query().Get("stream_id"); got != "stream 1" {
			http.Error(w, "unexpected stream_id: "+got, http.StatusBadRequest)
			return
		}
		if got := r.Header.Get("X-Api-Key"); got != "unit-test-api-key" {
			http.Error(w, "unexpected api key header: "+got, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "event: done\ndata: {}\n\n")
	}))
	defer server.Close()

	client, err := NewClient(server.URL, "unit-test-api-key")
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	var seen bool
	err = client.StreamChat(context.Background(), "stream 1", func(event SSEEvent) error {
		if event.Event == "done" {
			seen = true
		}
		return nil
	})
	if err != nil {
		t.Fatalf("StreamChat failed: %v", err)
	}
	if !seen {
		t.Fatal("expected done event")
	}
}
