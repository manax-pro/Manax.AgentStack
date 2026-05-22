package cryptoops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLayer90AutoTradingReservesDecisionLocalQuoteAsset verifies that multi-quote strategies reserve the quote asset declared by each decision.
func TestLayer90AutoTradingReservesDecisionLocalQuoteAsset(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "ETH", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer90 ETH/BTC accumulation", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "balanced", Assets: []string{"ETH"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_eth_btc", Condition: "test", ActionKind: ActionBuy, Asset: "ETH", QuoteAsset: "BTC", MaxAllocation: "0.1", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"ETH"}, Providers: []string{"binance"}, MaxAllocation: "0.1"})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	now := time.Now().UTC()
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer90-ethbtc", QuoteAsset: "USDT", OrderType: "limit", MarkPrices: map[string]string{"ETHBTC": "0.05", "ETH": "0.05"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "BTC", Free: "1", UpdatedAt: now}, {Asset: "USDT", Free: "0", UpdatedAt: now}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "ETHBTC", PriceDecimals: 6, QuantityDecimals: 4, MinQuantity: "0.001", MinNotional: "0.0001", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "ETHBTC", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel: %v result=%+v", err, result)
	}
	if !result.Allowed || result.Status != AutoTradingRunStatusCompleted {
		t.Fatalf("expected BTC quote balance to satisfy manual ETHBTC run: %+v", result)
	}
	if len(result.Decisions) == 0 || result.Decisions[0].QuoteAsset != "BTC" {
		t.Fatalf("expected decision-local quote asset BTC: %+v", result.Decisions)
	}
}

// TestLayer90PortfolioFreshnessIgnoresUnrelatedStaleAssets verifies stale irrelevant balances no longer block a fresh relevant quote snapshot.
func TestLayer90PortfolioFreshnessIgnoresUnrelatedStaleAssets(t *testing.T) {
	now := time.Now().UTC()
	findings := evaluatePortfolioFreshnessForDecisions(PortfolioState{Balances: []PortfolioBalance{{Asset: "USDT", Free: "100", UpdatedAt: now.Add(-time.Minute)}, {Asset: "DOGE", Free: "100", UpdatedAt: now.Add(-48 * time.Hour)}}}, AutoTradingKernelRequest{Mode: AutoTradingModeManual, QuoteAsset: "USDT", MaxPortfolioAgeSeconds: 900}, []AutoTradingDecision{{ActionKind: ActionBuy, Symbol: "BTCUSDT", QuoteAsset: "USDT", Amount: "0.001"}}, now)
	if len(findings) != 0 {
		t.Fatalf("expected unrelated stale balance ignored, got %+v", findings)
	}
}

// TestLayer90BaseAssetFromSeparatedSymbol trims common market separators before sell-position checks.
func TestLayer90BaseAssetFromSeparatedSymbol(t *testing.T) {
	got := baseAssetFromSymbol("ETH/BTC", AutoTradingDecision{Symbol: "ETH/BTC", QuoteAsset: "BTC"}, AutoTradingKernelRequest{QuoteAsset: "USDT"})
	if got != "ETH" {
		t.Fatalf("expected ETH base asset, got %q", got)
	}
	if strings.Contains(got, "/") || strings.Contains(got, "_") || strings.Contains(got, "-") {
		t.Fatalf("base asset still contains a market separator: %q", got)
	}
}
