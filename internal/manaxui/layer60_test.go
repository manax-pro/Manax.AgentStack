package manaxui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

func TestLayer60RoutesExposeWellnessAndCryptoGovernance(t *testing.T) {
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

	for _, path := range []string{"/manax/api/crypto/secret-hygiene", "/manax/api/crypto/strategy-governance", "/manax/api/wellness/insights"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(cfg.Auth.HeaderName, "test-key")
		resp := httptest.NewRecorder()
		if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusOK {
			t.Fatalf("unexpected response for %s: handled=%v code=%d body=%s", path, true, resp.Code, resp.Body.String())
		}
	}

	body := `{"exchange_account_id":"missing","action_kind":"buy","symbol":"BTCUSDT","asset":"BTC","amount":"0.01","terms_accepted":true,"confirmed":true,"confirmation_phrase":"APPLY"}`
	req := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/live-preflight", bytes.NewBufferString(body))
	req.Header.Set(cfg.Auth.HeaderName, "test-key")
	req.Header.Set("Content-Type", "application/json")
	resp := httptest.NewRecorder()
	if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusUnprocessableEntity || !strings.Contains(resp.Body.String(), "live_preflight_report") {
		t.Fatalf("unexpected live preflight response %d: %s", resp.Code, resp.Body.String())
	}
}

func TestLayer60TemplatesExposeCryptoAndWellnessControls(t *testing.T) {
	for _, want := range []string{"Layer 60 custody hygiene", "/manax/api/crypto/live-preflight", "/manax/api/crypto/secret-hygiene", "Strategy governance", "manax-shell-v77", "/manax/wellness", "/manax/api/wellness/insights", "Non-diagnostic wellness"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS+wellnessTemplate, want) {
			t.Fatalf("expected Layer 60 UI assets to contain %q", want)
		}
	}
}
