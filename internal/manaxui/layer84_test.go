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

// TestLayer84CryptoAutoTradingKernelAPIIsMounted verifies that the auto-trading state-machine endpoint is routed.
func TestLayer84CryptoAutoTradingKernelAPIIsMounted(t *testing.T) {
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
	req := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/auto-trading-kernel", nil)
	req.Header.Set(cfg.Auth.HeaderName, "test-key")
	resp := httptest.NewRecorder()
	if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "auto_trading_runs") {
		t.Fatalf("unexpected auto-trading response code=%d body=%s", resp.Code, resp.Body.String())
	}
}

// TestLayer84CryptoUIAdvertisesAutoTradingSafetyKernel verifies that the Crypto PWA exposes the state-machine controls.
func TestLayer84CryptoUIAdvertisesAutoTradingSafetyKernel(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Auto-trading safety kernel", "/manax/api/crypto/auto-trading-kernel", "auto-run", "MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE", "manax-shell-v86"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer84 UI marker %q", want)
		}
	}
}
