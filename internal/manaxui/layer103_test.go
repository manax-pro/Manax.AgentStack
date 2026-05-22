package manaxui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayer103LiveDirectRoutesAndCoverage(t *testing.T) {
	handler := newLayer101TestHandler(t)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/live/direct", nil)) {
		t.Fatal("expected direct live page route to be handled")
	}
	for _, want := range []string{"Environment-gated direct live adapters", "/manax/api/live/direct-providers", "/manax/api/live/direct-dispatch", "Stripe", "Kraken", "KuCoin", "Bitget"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Fatalf("direct live page missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/api/live/direct-providers", "/manax/api/live/direct-dispatch", "manax-shell-v104", "/manax/live/direct"} {
		if !strings.Contains(serviceWorkerJS, want) && !coverageContains(report, want) {
			t.Fatalf("missing layer103 coverage or shell marker %q", want)
		}
	}
}

func TestLayer103LiveDirectProvidersAPI(t *testing.T) {
	handler := newLayer101TestHandler(t)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/manax/api/live/direct-providers", nil)
	handler.serveLiveDirectProvidersAPI(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "binance") || !strings.Contains(rec.Body.String(), "kucoin") || !strings.Contains(rec.Body.String(), "STRIPE_SECRET_KEY") {
		t.Fatalf("unexpected direct providers response: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestLayer103LiveDirectDispatchAPIBlocksUnconfiguredNetwork(t *testing.T) {
	handler := newLayer101TestHandler(t)
	contract := map[string]any{"status": "active", "adapter_kind": "exchange", "provider": "binance", "environment": "sandbox", "operation_kinds": []string{"exchange_order"}, "countries": []string{"US"}, "asset_allowlist": []string{"BTC", "USDT"}, "endpoint_reference": "env:BINANCE_API_BASE", "credential_reference": "env:BINANCE_API_KEY", "webhook_secret_reference": "env:WEBHOOK", "kyc_policy_id": "kyc", "region_policy_id": "region", "sanctions_policy_id": "sanctions", "merchant_category_policy_id": "merchant", "custody_boundary_id": "custody", "fee_model_id": "fee", "withdrawal_policy_id": "withdrawal", "liability_model_id": "liability", "recorded_fixture_set_id": "fixtures", "live_sandbox_probe_id": "sandbox"}
	contractData, _ := json.Marshal(contract)
	contractReq := httptest.NewRequest(http.MethodPost, "/manax/api/live/adapter-contracts", bytes.NewReader(contractData))
	contractRec := httptest.NewRecorder()
	handler.serveLiveAdapterContractsAPI(contractRec, contractReq)
	if contractRec.Code != http.StatusOK {
		t.Fatalf("contract setup failed: %d %s", contractRec.Code, contractRec.Body.String())
	}
	var contractBody map[string]any
	if err := json.Unmarshal(contractRec.Body.Bytes(), &contractBody); err != nil {
		t.Fatal(err)
	}
	registered := contractBody["deployment_adapter_contract"].(map[string]any)["contract"].(map[string]any)["id"].(string)
	payload := map[string]any{"operation_kind": "exchange_order", "contract_id": registered, "provider": "binance", "country": "US", "asset": "BTC", "quote_asset": "USDT", "amount": "0.01", "side": "buy", "symbol": "BTCUSDT", "order_type": "market", "exchange_account_id": "ex1", "granted_scopes": []string{"live.exchange.order"}, "terms_accepted": true, "confirmed": true, "confirmation_phrase": "APPLY", "dry_run": false, "submit_network": true}
	data, _ := json.Marshal(payload)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/manax/api/live/direct-dispatch", bytes.NewReader(data))
	handler.serveLiveDirectDispatchAPI(rec, req)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "global_direct_execution_disabled") {
		t.Fatalf("expected blocked direct dispatch, got code=%d body=%s", rec.Code, rec.Body.String())
	}
}
