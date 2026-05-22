package cryptoops

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func TestLayer79LiveExchangeOrderSubmitsBinanceSandboxThroughSignedServerClient(t *testing.T) {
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
	if _, err = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", Label: "Binance", OperationKinds: []string{ActionBuy}, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.UpsertRiskLimit(RiskLimit{Label: "BTC cap", Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "0.5", MaxSlippageBps: 100, Status: "active"}); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "testnet.binance.vision" {
			t.Fatalf("unexpected host: %s", request.URL.Host)
		}
		if request.Header.Get("X-MBX-APIKEY") != "api-key" {
			t.Fatalf("missing API key header")
		}
		if request.URL.Query().Get("signature") == "" {
			t.Fatalf("missing signed query: %s", request.URL.RawQuery)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":12345,"clientOrderId":"manax-test"}`)), Header: make(http.Header)}, nil
	})}
	result, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", TimeInForce: "GTC", ClientOrderID: "manax-test", SlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}, client)
	if err != nil {
		t.Fatalf("ExecuteLiveExchangeOrder: %v; result=%+v", err, result)
	}
	if !result.Submitted || result.Record == nil || result.Record.Status != LiveExchangeExecutionStatusSubmitted {
		t.Fatalf("expected submitted record: %+v", result)
	}
	if result.Record.ExternalReference != "12345" || result.Record.ResponseDigestSHA256 == "" {
		t.Fatalf("expected provider reference and digest: %+v", result.Record)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.LiveExchangeOrderExecutions) != 1 {
		t.Fatalf("expected one live execution record, got %d", len(workspace.LiveExchangeOrderExecutions))
	}
}

func TestLayer79ProductionLiveRequiresSecondKillSwitch(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(DirectLiveTradingEnv, DirectLiveTradingAcceptance)
	t.Setenv("BINANCE_KEY", "api-key")
	t.Setenv("BINANCE_SECRET", "api-secret")
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance prod", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	result, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointProduction, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "market", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true}, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("transport must not be reached when production kill switch is disabled")
		return nil, nil
	})})
	if err == nil || result.Allowed {
		t.Fatalf("expected production kill switch blocker, err=%v result=%+v", err, result)
	}
	found := false
	for _, finding := range result.Findings {
		if finding.Code == "production_live_kill_switch_disabled" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing production kill-switch finding: %+v", result.Findings)
	}
}

func TestLayer79OrderIntentStatusIsReconciledAfterSuccessfulSubmission(t *testing.T) {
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
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionSell}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionSell, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	_, record, err := store.PlanExchangeOrderIntent(ExchangeOrderIntentRequest{ExchangeAccountID: account.ID, ActionKind: ActionSell, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.02", OrderType: "market", MaxSlippageBps: 20, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil || record == nil {
		t.Fatalf("PlanExchangeOrderIntent: %v record=%v", err, record)
	}
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":987}`)), Header: make(http.Header)}, nil
	})}
	_, err = store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeOrderIntentID: record.ID, EndpointMode: LiveExchangeEndpointSandbox, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}, client)
	if err != nil {
		t.Fatalf("ExecuteLiveExchangeOrder from intent: %v", err)
	}
	workspace, _ := store.Snapshot()
	if workspace.ExchangeOrderIntents[0].Status != ExchangeOrderIntentStatusExternallyExecuted || workspace.ExchangeOrderIntents[0].ExternalReference != "987" {
		t.Fatalf("intent was not reconciled: %+v", workspace.ExchangeOrderIntents[0])
	}
}
