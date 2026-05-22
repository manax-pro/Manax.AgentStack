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

func TestLayer57CryptoAllowlistRiskLimitAndConnectorRoutes(t *testing.T) {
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

	connectorReq := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/connectors", nil)
	connectorReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	connectorResp := httptest.NewRecorder()
	if !handler.ServeHTTP(connectorResp, connectorReq) || connectorResp.Code != http.StatusOK || !strings.Contains(connectorResp.Body.String(), "implementation_specs") {
		t.Fatalf("unexpected connector response %d: %s", connectorResp.Code, connectorResp.Body.String())
	}

	allowBody := `{"kind":"provider","provider":"binance","status":"active","operation_kinds":["buy"]}`
	allowReq := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/allowlists", bytes.NewBufferString(allowBody))
	allowReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	allowReq.Header.Set("Content-Type", "application/json")
	allowResp := httptest.NewRecorder()
	if !handler.ServeHTTP(allowResp, allowReq) || allowResp.Code != http.StatusOK || !strings.Contains(allowResp.Body.String(), "allowlist") {
		t.Fatalf("unexpected allowlist response %d: %s", allowResp.Code, allowResp.Body.String())
	}

	riskBody := `{"action_kind":"buy","provider":"binance","asset":"BTC","max_amount":"1","status":"active"}`
	riskReq := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/risk-limits", bytes.NewBufferString(riskBody))
	riskReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	riskReq.Header.Set("Content-Type", "application/json")
	riskResp := httptest.NewRecorder()
	if !handler.ServeHTTP(riskResp, riskReq) || riskResp.Code != http.StatusOK || !strings.Contains(riskResp.Body.String(), "risk_limit") {
		t.Fatalf("unexpected risk-limit response %d: %s", riskResp.Code, riskResp.Body.String())
	}
}

func TestLayer57TemplatesExposeAdvancedCryptoControls(t *testing.T) {
	for _, want := range []string{"Connector implementation matrix", "Crypto allowlists and risk limits", "/manax/api/crypto/connectors", "/manax/api/crypto/allowlists", "/manax/api/crypto/risk-limits", "manax-shell-v77"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS, want) {
			t.Fatalf("expected crypto template or JS to contain %q", want)
		}
	}
}
