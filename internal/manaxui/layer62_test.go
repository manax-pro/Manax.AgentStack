package manaxui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/cryptoops"
)

// TestLayer62CryptoOrderIntentLifecycleAPI verifies governance reporting and status-change routing for prepared intents.
func TestLayer62CryptoOrderIntentLifecycleAPI(t *testing.T) {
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
	if handler.cryptoStore == nil {
		t.Fatalf("crypto store was not initialized: %s", handler.cryptoStoreError)
	}
	account, err := handler.cryptoStore.UpsertExchangeAccount(cryptoops.ExchangeAccount{Provider: "binance", Label: "Primary", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := handler.cryptoStore.UpsertAllowlistEntry(cryptoops.AllowlistEntry{Kind: cryptoops.AllowlistKindProvider, Provider: "binance", OperationKinds: []string{cryptoops.ActionBuy}, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if _, err := handler.cryptoStore.UpsertRiskLimit(cryptoops.RiskLimit{Provider: "binance", ActionKind: cryptoops.ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	report, record, err := handler.cryptoStore.PlanExchangeOrderIntent(cryptoops.ExchangeOrderIntentRequest{ExchangeAccountID: account.ID, ActionKind: cryptoops.ActionBuy, Side: "buy", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.1", OrderType: "market", MaxSlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: cryptoops.ConfirmationPhrase})
	if err != nil || record == nil || !report.Allowed {
		t.Fatalf("failed to seed order intent: err=%v record=%v report=%+v", err, record, report)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/manax/api/crypto/order-intents", nil)
	getReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	getResp := httptest.NewRecorder()
	if !handler.ServeHTTP(getResp, getReq) || getResp.Code != http.StatusOK || !strings.Contains(getResp.Body.String(), "exchange_order_intent_governance") {
		t.Fatalf("unexpected governance GET response %d: %s", getResp.Code, getResp.Body.String())
	}
	body, _ := json.Marshal(cryptoops.ExchangeOrderIntentStatusUpdate{ID: record.ID, Status: cryptoops.ExchangeOrderIntentStatusDisabled, Reason: "operator review", Confirmed: true, ConfirmationPhrase: cryptoops.ConfirmationPhrase})
	patchReq := httptest.NewRequest(http.MethodPatch, "/manax/api/crypto/order-intents", bytes.NewReader(body))
	patchReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp := httptest.NewRecorder()
	if !handler.ServeHTTP(patchResp, patchReq) || patchResp.Code != http.StatusOK || !strings.Contains(patchResp.Body.String(), cryptoops.ExchangeOrderIntentStatusDisabled) {
		t.Fatalf("unexpected lifecycle PATCH response %d: %s", patchResp.Code, patchResp.Body.String())
	}
}

// TestLayer62CryptoOrderIntentLifecycleSurfaceIsMounted verifies that the PWA exposes status update controls.
func TestLayer62CryptoOrderIntentLifecycleSurfaceIsMounted(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"order-intent-governance-panel", "order-intent-status-update", "order-intent-delete", "exchange_order_intent_governance", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer62 UI marker %q", want)
		}
	}
}
