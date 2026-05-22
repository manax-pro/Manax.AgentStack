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

func TestLayer59SecretVaultAndStrategyEventRoutes(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Runtime.LogDir = dir
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	t.Setenv("MANAX_CRYPTO_VAULT_MASTER_KEY", strings.Repeat("s", 40))
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", nil, "")

	secretBody := `{"kind":"exchange_api_secret","provider":"binance","label":"Binance secret","secret_value":"secret-material-123456789","allow_secret_import":true,"confirmed":true,"confirmation_phrase":"STORE","status":"active"}`
	secretReq := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/secrets", bytes.NewBufferString(secretBody))
	secretReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	secretReq.Header.Set("Content-Type", "application/json")
	secretResp := httptest.NewRecorder()
	if !handler.ServeHTTP(secretResp, secretReq) || secretResp.Code != http.StatusOK || !strings.Contains(secretResp.Body.String(), "vault:secret_") || strings.Contains(secretResp.Body.String(), "secret-material") {
		t.Fatalf("unexpected secret response %d: %s", secretResp.Code, secretResp.Body.String())
	}

	getReq := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/secrets", nil)
	getReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	getResp := httptest.NewRecorder()
	if !handler.ServeHTTP(getResp, getReq) || getResp.Code != http.StatusOK || !strings.Contains(getResp.Body.String(), "secret_inventory") {
		t.Fatalf("unexpected inventory response %d: %s", getResp.Code, getResp.Body.String())
	}
}

func TestLayer59TemplatesExposeVaultAndExecutionLedger(t *testing.T) {
	for _, want := range []string{"Encrypted secret vault", "/manax/api/crypto/secrets", "Strategy execution journal", "/manax/api/crypto/strategy-events", "manax-shell-v77"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS, want) {
			t.Fatalf("expected crypto UI to contain %q", want)
		}
	}
}
