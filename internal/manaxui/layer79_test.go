package manaxui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

// TestLayer79CryptoLiveOrdersAPIIsMounted verifies that the direct live order ledger and execution endpoint is routed.
func TestLayer79CryptoLiveOrdersAPIIsMounted(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Runtime.LogDir = dir
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", nil, "")
	req := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/live-orders", nil)
	req.Header.Set(cfg.Auth.HeaderName, "test-key")
	resp := httptest.NewRecorder()
	if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "live_exchange_order_executions") {
		t.Fatalf("unexpected live orders response code=%d body=%s", resp.Code, resp.Body.String())
	}
}

// TestLayer79CryptoLiveOrderSurfaceIsMounted verifies that the PWA exposes guarded direct live order controls.
func TestLayer79CryptoLiveOrderSurfaceIsMounted(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Direct live exchange order execution", "/manax/api/crypto/live-orders", "live-order-execute", "MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE", "manax-shell-v79"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer79 UI marker %q", want)
		}
	}
}
