package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer87ManualRunsRequireObservedPortfolioTimestamps verifies that normalization does not invent freshness evidence.
func TestLayer87ManualRunsRequireObservedPortfolioTimestamps(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, app := seedLayer87StrategyApplication(t, store, "Layer87 timestamp")
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer87-missing-timestamp", QuoteAsset: "USDT", OrderType: "limit", MarkPrices: map[string]string{"BTC": "65000", "BTCUSDT": "65000"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000"}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel should return a policy report: %v", err)
	}
	if result.Allowed || !hasPolicyFinding(result.Findings, "portfolio_snapshot_required") {
		t.Fatalf("expected missing timestamp blocker: %+v", result)
	}
}

// TestLayer87MaxOrderNotionalIsNeverUsedAsQuantity protects against converting a quote cap into a base-asset order size.
func TestLayer87MaxOrderNotionalIsNeverUsedAsQuantity(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, app := seedLayer87StrategyApplication(t, store, "Layer87 amount")
	app.Preview.PlannedActions[0].Amount = ""
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	for index := range workspace.StrategyApplications {
		if workspace.StrategyApplications[index].ID == app.ID {
			workspace.StrategyApplications[index] = app
		}
	}
	store.mu.Lock()
	if err := store.saveLocked(workspace); err != nil {
		store.mu.Unlock()
		t.Fatal(err)
	}
	store.mu.Unlock()
	now := time.Now().UTC()
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer87-missing-amount", QuoteAsset: "USDT", OrderType: "limit", MaxOrderNotional: "100", MarkPrices: map[string]string{"BTC": "65000", "BTCUSDT": "65000"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", UpdatedAt: now}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel should return a policy report: %v", err)
	}
	if result.Allowed || len(result.Decisions) == 0 || result.Decisions[0].Amount == "100" || !hasPolicyFinding(result.Decisions[0].Findings, "amount_required") {
		t.Fatalf("expected explicit amount blocker without max_order_notional quantity fallback: %+v", result)
	}
}

// TestLayer87RateLimitUsesSelectedProvider verifies provider-scoped budgets when the exchange account is selected outside the raw request portfolio.
func TestLayer87RateLimitUsesSelectedProvider(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{LiveExchangeOrderExecutions: []LiveExchangeOrderExecutionRecord{{ID: "exec_recent", CreatedAt: now, Status: LiveExchangeExecutionStatusSubmitted, ExchangeAccountID: "ex1", Provider: "binance", EndpointMode: LiveExchangeEndpointSandbox}}}
	request := AutoTradingKernelRequest{ExchangeAccountID: "ex1", Mode: AutoTradingModeLive, EndpointMode: LiveExchangeEndpointSandbox, ExecuteLive: true, LatencyRateLimits: []LatencyRateLimitModel{{Provider: "binance", EndpointMode: LiveExchangeEndpointSandbox, MaxRequestsPerMinute: 1, Status: "active"}}}
	findings := evaluateAutoTradingRunGates(workspace, StrategyApplicationRecord{Status: "prepared"}, true, request, PortfolioState{Provider: "binance"}, now)
	if !hasPolicyFinding(findings, "rate_limit_budget_exhausted") {
		t.Fatalf("expected provider-scoped rate-limit blocker: %+v", findings)
	}
}

// TestLayer87PrecisionFilterSelectionPrefersActiveExactProvider verifies deterministic model selection when stale generic filters are present.
func TestLayer87PrecisionFilterSelectionPrefersActiveExactProvider(t *testing.T) {
	filter, ok := matchingPrecisionFilter([]ExchangePrecisionFilter{{Symbol: "BTCUSDT", Status: "disabled", QuantityDecimals: 2}, {Provider: "binance", Symbol: "BTCUSDT", Status: "active", QuantityDecimals: 6}}, "binance", "BTCUSDT")
	if !ok || filter.Status != "active" || filter.QuantityDecimals != 6 {
		t.Fatalf("expected active provider-specific precision filter, got ok=%v filter=%+v", ok, filter)
	}
}

func seedLayer87StrategyApplication(t *testing.T, store *Store, name string) (ExchangeAccount, StrategyApplicationRecord) {
	t.Helper()
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: name, Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "conservative", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01", DryRun: false})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	return account, *app
}
