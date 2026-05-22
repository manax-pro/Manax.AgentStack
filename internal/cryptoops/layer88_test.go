package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer88ManualBuyRequiresNotionalEstimate verifies that manual buy scheduling cannot bypass quote-balance and notional caps by omitting mark prices.
func TestLayer88ManualBuyRequiresNotionalEstimate(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, app := seedLayer87StrategyApplication(t, store, "Layer88 notional")
	now := time.Now().UTC()
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer88-missing-mark", QuoteAsset: "USDT", OrderType: "market", PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", UpdatedAt: now}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel should return a policy report: %v", err)
	}
	if result.Allowed || len(result.Decisions) == 0 || !hasPolicyFinding(result.Decisions[0].Findings, "notional_estimate_required") {
		t.Fatalf("expected missing notional estimate blocker: %+v", result)
	}
}

// TestLayer88FeeModelSelectionPrefersSpecificProviderAndSymbol protects fee estimates from stale generic active models.
func TestLayer88FeeModelSelectionPrefersSpecificProviderAndSymbol(t *testing.T) {
	model := matchingFeeModel([]ExchangeFeeModel{{Status: "active", TakerFeeBps: 50}, {Provider: "binance", Status: "active", TakerFeeBps: 25}, {Provider: "binance", Symbol: "BTCUSDT", Status: "active", TakerFeeBps: 10}}, "binance", "BTCUSDT")
	if model.Provider != "binance" || model.Symbol != "BTCUSDT" || model.TakerFeeBps != 10 {
		t.Fatalf("expected provider-symbol fee model, got %+v", model)
	}
}

// TestLayer88RateLimitSelectionPrefersEndpointSpecificModel protects live execution from generic budgets masking stricter endpoint limits.
func TestLayer88RateLimitSelectionPrefersEndpointSpecificModel(t *testing.T) {
	model, ok := matchingRateLimitModel([]LatencyRateLimitModel{{Provider: "binance", Status: "active", MaxRequestsPerMinute: 100}, {Provider: "binance", EndpointMode: LiveExchangeEndpointProduction, Status: "active", MaxRequestsPerMinute: 3}}, "binance", LiveExchangeEndpointProduction)
	if !ok || model.EndpointMode != LiveExchangeEndpointProduction || model.MaxRequestsPerMinute != 3 {
		t.Fatalf("expected production-specific rate-limit model, got ok=%v model=%+v", ok, model)
	}
}
