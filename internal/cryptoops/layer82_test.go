package cryptoops

import (
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLayer82LiveSubmissionReservationBlocksConcurrentDuplicateBeforeSecondTransport(t *testing.T) {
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
	enteredTransport := make(chan struct{}, 1)
	releaseTransport := make(chan struct{})
	var mu sync.Mutex
	callCount := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		mu.Lock()
		callCount++
		mu.Unlock()
		enteredTransport <- struct{}{}
		<-releaseTransport
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"orderId":12345,"clientOrderId":"concurrent-guard"}`)), Header: make(http.Header)}, nil
	})}
	request := LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "limit", LimitPrice: "65000", TimeInForce: "GTC", ClientOrderID: "concurrent-guard", SlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true, Actor: "test"}
	firstErr := make(chan error, 1)
	go func() {
		_, execErr := store.ExecuteLiveExchangeOrder(nil, request, client)
		firstErr <- execErr
	}()
	select {
	case <-enteredTransport:
	case <-time.After(2 * time.Second):
		t.Fatal("first request did not reach provider transport")
	}
	secondResult, secondErr := store.ExecuteLiveExchangeOrder(nil, request, client)
	if secondErr == nil || secondResult.Allowed {
		t.Fatalf("expected concurrent duplicate reservation blocker, err=%v result=%+v", secondErr, secondResult)
	}
	close(releaseTransport)
	if err := <-firstErr; err != nil {
		t.Fatalf("first request should complete after transport release: %v", err)
	}
	mu.Lock()
	calls := callCount
	mu.Unlock()
	if calls != 1 {
		t.Fatalf("second duplicate request must not reach provider transport; got %d calls", calls)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.LiveExchangeOrderExecutions) != 2 {
		t.Fatalf("expected submitted record plus rejected duplicate record, got %d", len(workspace.LiveExchangeOrderExecutions))
	}
	if workspace.LiveExchangeOrderExecutions[0].Status != LiveExchangeExecutionStatusRejected || workspace.LiveExchangeOrderExecutions[1].Status != LiveExchangeExecutionStatusSubmitted {
		t.Fatalf("unexpected ledger status order: %+v", workspace.LiveExchangeOrderExecutions)
	}
}

func TestLayer82LiveSubmissionReservationFinalizesFailedProviderResponse(t *testing.T) {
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
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader(`{"code":-1013,"msg":"Filter failure: LOT_SIZE"}`)), Header: make(http.Header)}, nil
	})}
	result, err := store.ExecuteLiveExchangeOrder(nil, LiveExchangeOrderExecutionRequest{ExchangeAccountID: account.ID, EndpointMode: LiveExchangeEndpointSandbox, ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.00000001", OrderType: "limit", LimitPrice: "65000", ClientOrderID: "failed-finalize", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Submit: true}, client)
	if err == nil || result.Record == nil || result.Record.Status != LiveExchangeExecutionStatusFailed {
		t.Fatalf("expected failed finalized record, err=%v result=%+v", err, result)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.LiveExchangeOrderExecutions) != 1 || workspace.LiveExchangeOrderExecutions[0].Status != LiveExchangeExecutionStatusFailed {
		t.Fatalf("reservation was not finalized as failed: %+v", workspace.LiveExchangeOrderExecutions)
	}
	for _, record := range workspace.LiveExchangeOrderExecutions {
		if record.Status == LiveExchangeExecutionStatusSubmitting {
			t.Fatalf("submitting reservation leaked after provider failure: %+v", workspace.LiveExchangeOrderExecutions)
		}
	}
}
