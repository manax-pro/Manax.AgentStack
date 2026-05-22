package provideractions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDispatchWebhookAcceptsLoopbackEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			t.Fatalf("unexpected method %s", request.Method)
		}
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	result := DispatchWebhook(context.Background(), server.URL, "", map[string]string{"ok": "true"})
	if result.Status != "sent" || !result.Attempted {
		t.Fatalf("expected sent dispatch, got %+v", result)
	}
}

func TestDispatchWebhookRejectsPlainExternalHTTP(t *testing.T) {
	result := DispatchWebhook(context.Background(), "http://example.com/provider", "", map[string]string{"ok": "true"})
	if result.Status != "rejected" || result.Attempted {
		t.Fatalf("expected rejected dispatch, got %+v", result)
	}
}
