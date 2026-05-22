package cryptoops

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer83LiveOrderStatusPollingBuildsSignedBinanceRequestAndStoresReconciliation(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(DirectLiveTradingEnv, DirectLiveTradingAcceptance)
	t.Setenv("BINANCE_KEY", "api-key")
	t.Setenv("BINANCE_SECRET", "api-secret")
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance sandbox", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "market.read"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	submitClient := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":12345,"clientOrderId":"status-client"}`)), Header: make(http.Header)}, nil
	})}
	submitted, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", ClientOrderID: "status-client", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true}, submitClient)
	if err != nil || submitted.Record == nil {
		t.Fatalf("ExecuteLiveExchangeOrder: %v result=%+v", err, submitted)
	}
	statusClient := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodGet || request.URL.Path != "/api/v3/order" {
			t.Fatalf("unexpected lifecycle request: %s %s", request.Method, request.URL.String())
		}
		if request.URL.Query().Get("orderId") != "12345" || request.URL.Query().Get("signature") == "" {
			t.Fatalf("missing order id or signature: %s", request.URL.RawQuery)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":12345,"status":"PARTIALLY_FILLED","executedQty":"0.004","origQty":"0.010","avgPrice":"65010"}`)), Header: make(http.Header)}, nil
	})}
	result, err := store.ReconcileLiveExchangeOrder(nil, LiveExchangeOrderReconciliationRequest{ExecutionID: submitted.Record.ID, Action: LiveExchangeReconciliationActionStatus, GrantedScopes: []string{"market.read"}, Submit: true, Actor: "test"}, statusClient)
	if err != nil {
		t.Fatalf("ReconcileLiveExchangeOrder status: %v result=%+v", err, result)
	}
	if result.StatusSnapshot.State != LiveExchangeOrderStatePartiallyFilled || result.StatusSnapshot.FilledAmount != "0.004" {
		t.Fatalf("unexpected status snapshot: %+v", result.StatusSnapshot)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.LiveExchangeOrderReconciliations) != 1 || workspace.LiveExchangeOrderReconciliations[0].Action != LiveExchangeReconciliationActionStatus {
		t.Fatalf("status reconciliation not stored: %+v", workspace.LiveExchangeOrderReconciliations)
	}
}

func TestLayer83CancelRequiresExplicitConfirmationAndStoresCanceledState(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(DirectLiveTradingEnv, DirectLiveTradingAcceptance)
	t.Setenv("BINANCE_KEY", "api-key")
	t.Setenv("BINANCE_SECRET", "api-secret")
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance sandbox", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	submitted, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", ClientOrderID: "cancel-client", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true}, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":54321,"clientOrderId":"cancel-client"}`)), Header: make(http.Header)}, nil
	})})
	if err != nil || submitted.Record == nil {
		t.Fatalf("ExecuteLiveExchangeOrder: %v result=%+v", err, submitted)
	}
	blocked, err := store.ReconcileLiveExchangeOrder(nil, LiveExchangeOrderReconciliationRequest{ExecutionID: submitted.Record.ID, Action: LiveExchangeReconciliationActionCancel, GrantedScopes: []string{"exchange.cancel"}, Submit: true}, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("cancel transport must not be reached without APPLY")
		return nil, nil
	})})
	if err == nil || blocked.Allowed {
		t.Fatalf("cancel without APPLY should be blocked: err=%v result=%+v", err, blocked)
	}
	result, err := store.ReconcileLiveExchangeOrder(nil, LiveExchangeOrderReconciliationRequest{ExecutionID: submitted.Record.ID, Action: LiveExchangeReconciliationActionCancel, GrantedScopes: []string{"exchange.cancel"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}, &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Method != http.MethodDelete || request.URL.Query().Get("orderId") != "54321" {
			t.Fatalf("unexpected cancel request: %s %s", request.Method, request.URL.String())
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":54321,"status":"CANCELED"}`)), Header: make(http.Header)}, nil
	})})
	if err != nil || result.StatusSnapshot.State != LiveExchangeOrderStateCanceled {
		t.Fatalf("expected accepted canceled result: err=%v result=%+v", err, result)
	}
}
