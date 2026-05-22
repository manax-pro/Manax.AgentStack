package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer84AutoTradingKernelPaperRunPersistsPortfolioAndRun(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer84 DCA", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "conservative", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01", DryRun: false})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModePaper, QuoteAsset: "USDT", OrderType: "limit", MarkPrices: map[string]string{"BTC": "65000", "BTCUSDT": "65000"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "995", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000"}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, DryRun: false, Actor: "test"}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel: %v result=%+v", err, result)
	}
	if !result.Allowed || result.Run == nil || result.Run.Status != AutoTradingRunStatusPlanned {
		t.Fatalf("unexpected paper run result: %+v", result)
	}
	if len(result.Decisions) == 0 || result.Decisions[0].Status != AutoTradingDecisionStatusPaper || result.Decisions[0].FeeEstimate == "" {
		t.Fatalf("expected paper decision with fee estimate: %+v", result.Decisions)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.AutoTradingRuns) != 1 || len(workspace.PortfolioStates) != 1 {
		t.Fatalf("expected persisted auto-trading run and portfolio state: %+v", workspace.Summary())
	}
}

func TestLayer84AutoTradingKernelBlocksDrawdownAndUnreconciledSubmittedOrder(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer84 blocked", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "conservative", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01"}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01"})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	if err := store.persistLiveExecutionRecord(LiveExchangeOrderExecutionRecord{ID: "exec_unreconciled", CreatedAt: app.CreatedAt.Add(-2_000_000_000), UpdatedAt: app.CreatedAt, Status: LiveExchangeExecutionStatusSubmitted, ExchangeAccountID: account.ID, Provider: "binance", EndpointMode: LiveExchangeEndpointSandbox, Symbol: "BTCUSDT", Side: "buy", OrderType: "limit", Amount: "0.01", PayloadDigestSHA256: "digest"}, "provider-1"); err != nil {
		t.Fatal(err)
	}
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, QuoteAsset: "USDT", MaxDrawdownBps: 100, HardStopOnReconciliationMismatch: true, StaleOrderMaxAgeSeconds: 1, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "900"}, GrantedScopes: []string{"strategy.autotrade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: true}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel should return blocked report without runtime error: %v", err)
	}
	if result.Allowed || result.Status != AutoTradingRunStatusBlocked {
		t.Fatalf("expected blocked result: %+v", result)
	}
	codes := map[string]bool{}
	for _, finding := range result.Findings {
		codes[finding.Code] = true
	}
	if !codes["max_drawdown_exceeded"] || !codes["reconciliation_mismatch"] {
		t.Fatalf("missing hard-stop findings: %+v", result.Findings)
	}
}
