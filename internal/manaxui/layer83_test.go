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

// TestLayer83CryptoLiveOrderReconciliationAPIIsMounted verifies that order lifecycle reconciliation has a routed API surface.
func TestLayer83CryptoLiveOrderReconciliationAPIIsMounted(t *testing.T) {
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
	req := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/live-order-reconciliation", nil)
	req.Header.Set(cfg.Auth.HeaderName, "test-key")
	resp := httptest.NewRecorder()
	if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "live_exchange_order_reconciliations") {
		t.Fatalf("unexpected reconciliation response code=%d body=%s", resp.Code, resp.Body.String())
	}
}

// TestLayer83CryptoUIAdvertisesCancelReplaceControls verifies that the Crypto PWA exposes lifecycle controls for submitted orders.
func TestLayer83CryptoUIAdvertisesCancelReplaceControls(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Live order reconciliation, cancel, and replace", "/manax/api/crypto/live-order-reconciliation", "live-reconcile-run", "manax-shell-v83"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer83 UI marker %q", want)
		}
	}
}
