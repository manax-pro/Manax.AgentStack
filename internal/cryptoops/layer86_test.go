package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer86AutoTradingBlocksInsufficientQuoteBalance verifies cross-decision quote-balance reservation checks.
func TestLayer86AutoTradingBlocksInsufficientQuoteBalance(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer86 DCA", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "conservative", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01", DryRun: false})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	now := time.Now().UTC()
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer86-insufficient", QuoteAsset: "USDT", OrderType: "limit", MarkPrices: map[string]string{"BTC": "65000", "BTCUSDT": "65000"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "10", UpdatedAt: now}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel: %v result=%+v", err, result)
	}
	if result.Allowed || result.Status != AutoTradingRunStatusBlocked || !hasPolicyFinding(result.Findings, "insufficient_local_quote_balance") {
		t.Fatalf("expected insufficient quote balance blocker: %+v", result)
	}
}
