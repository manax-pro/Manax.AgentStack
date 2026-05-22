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

func TestLayer58CryptoStrategyRoutes(t *testing.T) {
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

	getReq := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/strategies", nil)
	getReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	getResp := httptest.NewRecorder()
	if !handler.ServeHTTP(getResp, getReq) || getResp.Code != http.StatusOK || !strings.Contains(getResp.Body.String(), "strategy_builtin_conservative_dca_hodl") {
		t.Fatalf("unexpected strategies response %d: %s", getResp.Code, getResp.Body.String())
	}

	body := `{"strategy_id":"strategy_builtin_conservative_dca_hodl","mode":"paper","dry_run":true,"assets":["BTC"],"max_allocation":"0.01"}`
	postReq := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/strategy-applications", bytes.NewBufferString(body))
	postReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	postReq.Header.Set("Content-Type", "application/json")
	postResp := httptest.NewRecorder()
	if !handler.ServeHTTP(postResp, postReq) || postResp.Code != http.StatusOK || !strings.Contains(postResp.Body.String(), "strategy_application_preview") {
		t.Fatalf("unexpected strategy application response %d: %s", postResp.Code, postResp.Body.String())
	}
}

func TestLayer58TemplatesExposeStrategyLabAndCache(t *testing.T) {
	for _, want := range []string{"Strategy lab: HODL", "/manax/api/crypto/strategies", "/manax/api/crypto/strategy-applications", "Pump-risk strategies", "manax-shell-v77"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS, want) {
			t.Fatalf("expected crypto UI to contain %q", want)
		}
	}
}
