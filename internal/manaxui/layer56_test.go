package manaxui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

func TestLayer56CryptoRoutesExposePolicyAndRejectRawSecrets(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Runtime.LogDir = dir
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-api-key-123456")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	h := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", nil, "")

	policyReq := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/policy", nil)
	policyReq.Header.Set(cfg.Auth.HeaderName, "test-api-key-123456")
	policyResp := httptest.NewRecorder()
	if !h.ServeHTTP(policyResp, policyReq) {
		t.Fatalf("policy route was not handled")
	}
	if policyResp.Code != http.StatusOK || !strings.Contains(policyResp.Body.String(), "wallet.sign_transaction") || !strings.Contains(policyResp.Body.String(), "binance") {
		t.Fatalf("unexpected policy response: %d %s", policyResp.Code, policyResp.Body.String())
	}

	body := strings.NewReader(`{"kind":"secret_reference","chain":"ethereum","address":"0x1111111111111111111111111111111111111111","secret_reference":"seed phrase one two three four five six seven eight nine ten eleven"}`)
	walletReq := httptest.NewRequest(http.MethodPost, "/manax/api/crypto/wallets", body)
	walletReq.Header.Set(cfg.Auth.HeaderName, "test-api-key-123456")
	walletReq.Header.Set("Content-Type", "application/json")
	walletResp := httptest.NewRecorder()
	if !h.ServeHTTP(walletResp, walletReq) {
		t.Fatalf("wallet route was not handled")
	}
	if walletResp.Code != http.StatusUnprocessableEntity || !strings.Contains(walletResp.Body.String(), "raw seed phrases") {
		t.Fatalf("expected raw secret rejection, got %d %s", walletResp.Code, walletResp.Body.String())
	}
}

func TestLayer56TemplatesExposeCryptoOperationsAndCache(t *testing.T) {
	for _, want := range []string{"Wallet registry", "Exchange connector registry", "Crypto action planner", "/manax/api/crypto/wallets", "/manax/api/crypto/actions", "manax-shell-v77"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS, want) {
			t.Fatalf("expected crypto UI to contain %q", want)
		}
	}
}

func TestLayer56TailJSONLinesDoesNotDuplicateSingleChunk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	content := `{"type":"a"}` + "\n" + `{"type":"b"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}
	events, err := TailJSONLines(path, 2)
	if err != nil {
		t.Fatalf("TailJSONLines: %v", err)
	}
	if len(events) != 2 || stringField(events[0], "type") != "a" || stringField(events[1], "type") != "b" {
		t.Fatalf("unexpected tail events: %#v", events)
	}
}
