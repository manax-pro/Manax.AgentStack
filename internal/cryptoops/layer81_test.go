package cryptoops

import (
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer81BuildsCrexsoftSignedTradeRequest(t *testing.T) {
	request := layer80BaseRequest("crexsoft")
	request.Symbol = "BTC_RUR"
	providerRequest, err := buildLiveProviderRequest("crexsoft", request, liveExchangeCredentialSet{apiKey: "key", secret: "secret"}, layer80Now())
	if err != nil {
		t.Fatalf("buildLiveProviderRequest: %v", err)
	}
	if providerRequest.preview.URLHost != "crexsoft.com" || providerRequest.preview.URLPath != "/tapi/" {
		t.Fatalf("unexpected Crexsoft endpoint: %+v", providerRequest.preview)
	}
	if providerRequest.headers["Key"] != "key" || providerRequest.headers["Sign"] == "" {
		t.Fatalf("missing Crexsoft auth headers: %+v", providerRequest.headers)
	}
	values, err := url.ParseQuery(string(providerRequest.body))
	if err != nil {
		t.Fatalf("invalid form body: %v", err)
	}
	if values.Get("method") != "Trade" || values.Get("pair") != "btc_rur" || values.Get("type") != "buy" || values.Get("rate") != request.LimitPrice || values.Get("amount") != request.Amount {
		t.Fatalf("unexpected Crexsoft form body: %s", string(providerRequest.body))
	}
}

func TestLayer81ProviderSuccessEnvelopeRejectsLogicalErrors(t *testing.T) {
	cases := []struct {
		provider string
		body     string
	}{
		{provider: "kraken", body: `{"error":["EOrder:Insufficient funds"]}`},
		{provider: "kucoin", body: `{"code":"400100","msg":"bad request"}`},
		{provider: "bybit", body: `{"retCode":10001,"retMsg":"invalid parameter"}`},
		{provider: "bitget", body: `{"code":"40017","msg":"symbol error"}`},
		{provider: "crypto_com", body: `{"code":10001,"message":"bad request"}`},
		{provider: "htx", body: `{"status":"error","err-msg":"bad order"}`},
		{provider: "btc_trade_ua", body: `{"success":0,"error":"bad order"}`},
		{provider: "crexsoft", body: `{"success":0,"error":"bad order"}`},
	}
	for _, tc := range cases {
		accepted, reason := liveProviderResponseAccepted(tc.provider, http.StatusOK, []byte(tc.body))
		if accepted {
			t.Fatalf("%s logical error should be rejected; reason=%s", tc.provider, reason)
		}
	}
}

func TestLayer81DuplicateSubmittedPayloadIsBlockedBeforeTransport(t *testing.T) {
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
	callCount := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		callCount++
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":12345,"clientOrderId":"dupe-test"}`)), Header: make(http.Header)}, nil
	})}
	request := LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", ClientOrderID: "dupe-test", SlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}
	if _, err := store.ExecuteLiveExchangeOrder(nil, request, client); err != nil {
		t.Fatalf("first ExecuteLiveExchangeOrder: %v", err)
	}
	result, err := store.ExecuteLiveExchangeOrder(nil, request, client)
	if err == nil || result.Allowed {
		t.Fatalf("expected duplicate guard, err=%v result=%+v", err, result)
	}
	if callCount != 1 {
		t.Fatalf("duplicate guard should prevent second provider call, got %d calls", callCount)
	}
	found := false
	for _, finding := range result.Findings {
		if finding.Code == "duplicate_live_client_order_id" || finding.Code == "duplicate_live_payload_digest" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing duplicate finding: %+v", result.Findings)
	}
}

func TestLayer81CrexsoftLogicalErrorFailsSubmission(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(DirectLiveTradingEnv, DirectLiveTradingAcceptance)
	t.Setenv(DirectLiveProductionEnv, DirectLiveProductionAcceptance)
	t.Setenv("CREXSOFT_KEY", "api-key")
	t.Setenv("CREXSOFT_SECRET", "api-secret")
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "crexsoft", Label: "Crexsoft", APIKeyReference: "env:CREXSOFT_KEY", SecretReference: "env:CREXSOFT_SECRET", Permissions: []string{"exchange.trade", "market.read"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "crexsoft", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "crexsoft", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	client := &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host != "crexsoft.com" || request.URL.Path != "/tapi/" {
			t.Fatalf("unexpected Crexsoft request URL: %s", request.URL.String())
		}
		if request.Header.Get("Key") != "api-key" || request.Header.Get("Sign") == "" {
			t.Fatalf("missing Crexsoft auth headers")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"success":0,"error":"Minimal order amount"}`)), Header: make(http.Header)}, nil
	})}
	result, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointProduction, ActionKind: ActionBuy, Symbol: "BTC_RUR", BaseAsset: "BTC", QuoteAsset: "RUR", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", ClientOrderID: "crex-test", SlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}, client)
	if err == nil || result.Record == nil || result.Record.Status != LiveExchangeExecutionStatusFailed {
		t.Fatalf("expected provider logical rejection, err=%v result=%+v", err, result)
	}
}
