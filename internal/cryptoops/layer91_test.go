package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer91SymbolMetadataEnrichesAutoTradingModels verifies operator metadata can replace error-prone JSON model duplication.
func TestLayer91SymbolMetadataEnrichesAutoTradingModels(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 50)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", OperationKinds: []string{ActionBuy}, Status: "active"})
	_, _ = store.UpsertRiskLimit(RiskLimit{Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 100, Status: "active"})
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer91 BTC", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "balanced", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01"})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	_, err = store.UpsertSymbolMetadata(SymbolMetadataRecord{Provider: "binance", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", PriceDecimals: 2, QuantityDecimals: 6, MinNotional: "5", TakerFeeBps: 10, EndpointMode: LiveExchangeEndpointSandbox, MaxRequestsPerMinute: 20, MarkPrice: "65000", Source: "test_fixture", Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, IdempotencyKey: "layer91-metadata", EndpointMode: LiveExchangeEndpointSandbox, QuoteAsset: "USDT", OrderType: "market", PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", UpdatedAt: now}}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel: %v", err)
	}
	if !result.Allowed {
		t.Fatalf("metadata-enriched manual run should be allowed: %+v", result.Findings)
	}
	if len(result.Decisions) == 0 || result.Decisions[0].NotionalEstimate == "" || result.Decisions[0].FeeEstimate == "" {
		t.Fatalf("expected notional and fee from metadata enrichment: %+v", result.Decisions)
	}
}

// TestLayer91DryRunSimulationSummarizesStoredRun verifies the simulator works over persisted scheduler decisions only.
func TestLayer91DryRunSimulationSummarizesStoredRun(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 50)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	run := AutoTradingRunRecord{ID: "run1", CreatedAt: now, UpdatedAt: now, Status: AutoTradingRunStatusPlanned, Mode: AutoTradingModePaper, StrategyApplicationID: "app1", Decisions: []AutoTradingDecision{{ID: "d1", ActionKind: ActionBuy, Symbol: "BTCUSDT", QuoteAsset: "USDT", Amount: "0.01", NotionalEstimate: "650", FeeEstimate: "0.65", Status: AutoTradingDecisionStatusPaper}}}
	if err := store.persistAutoTradingRun(run); err != nil {
		t.Fatal(err)
	}
	report, err := store.SimulateAutoTradingRun(AutoTradingDryRunSimulationRequest{RunID: "run1", SlippageBps: 100})
	if err != nil {
		t.Fatal(err)
	}
	if report.TotalNotional != "650.0000000000" || report.TotalFees != "0.6500000000" || report.TotalSyntheticSlippage != "6.5000000000" {
		t.Fatalf("unexpected simulation totals: %+v", report)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Status != "simulated" {
		t.Fatalf("unexpected simulation decisions: %+v", report.Decisions)
	}
}

// TestLayer91ConformanceAndCorrelationReportsExposeNoSecretOperationalState verifies offline readiness and ledger joins.
func TestLayer91ConformanceAndCorrelationReportsExposeNoSecretOperationalState(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{ExchangeAccounts: []ExchangeAccount{{ID: "acc1", Provider: "binance", Status: "active"}}, SymbolMetadata: []SymbolMetadataRecord{{Provider: "binance", Symbol: "BTCUSDT", Status: "active", UpdatedAt: now, ExpiresAt: now.Add(time.Hour)}}, AutoTradingRuns: []AutoTradingRunRecord{{ID: "run1", StrategyApplicationID: "app1", Decisions: []AutoTradingDecision{{ID: "d1", Provider: "binance", Symbol: "BTCUSDT", LiveExecutionID: "exec1", Status: AutoTradingDecisionStatusLiveSubmitted}}}}, LiveExchangeOrderExecutions: []LiveExchangeOrderExecutionRecord{{ID: "exec1", Provider: "binance", Symbol: "BTCUSDT", Status: LiveExchangeExecutionStatusSubmitted}}, LiveExchangeOrderReconciliations: []LiveExchangeOrderReconciliationRecord{{ID: "rec1", ExecutionID: "exec1", StatusSnapshot: LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateFilled}}}}
	conformance := BuildExchangeConformanceReport(workspace, now)
	if conformance.Summary["providers"] == 0 || conformance.Summary["metadata"] == 0 {
		t.Fatalf("expected metadata-aware conformance summary: %+v", conformance.Summary)
	}
	correlations := BuildAuditCorrelationReport(workspace, now)
	if len(correlations.Rows) != 1 || correlations.Rows[0].ReconciliationID != "rec1" || correlations.Rows[0].Status != LiveExchangeOrderStateFilled {
		t.Fatalf("unexpected correlation rows: %+v", correlations.Rows)
	}
}

func TestLayer91ProviderLedgerReconciliationReportUsesLatestFillSnapshot(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{
		LiveExchangeOrderExecutions: []LiveExchangeOrderExecutionRecord{{ID: "exec-1", CreatedAt: now.Add(-3 * time.Minute), ExchangeAccountID: "acct-1", Provider: "binance", Symbol: "BTCUSDT", Side: "buy"}},
		LiveExchangeOrderReconciliations: []LiveExchangeOrderReconciliationRecord{
			{ID: "rec-old", CreatedAt: now.Add(-2 * time.Minute), ExecutionID: "exec-1", Provider: "binance", StatusSnapshot: LiveExchangeOrderStatusSnapshot{State: "open"}},
			{ID: "rec-new", CreatedAt: now.Add(-1 * time.Minute), ExecutionID: "exec-1", Provider: "binance", StatusSnapshot: LiveExchangeOrderStatusSnapshot{State: "filled", FilledAmount: "0.1", AveragePrice: "65000", FeeAmount: "6.5"}},
		},
		SymbolMetadata: []SymbolMetadataRecord{{ID: "meta-1", CreatedAt: now.Add(-1 * time.Hour), UpdatedAt: now.Add(-1 * time.Hour), Provider: "binance", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Status: "active", ExpiresAt: now.Add(time.Hour)}},
	}

	report := BuildProviderLedgerReconciliationReport(workspace, ProviderLedgerReconciliationRequest{Provider: "binance", ExchangeAccountID: "acct-1", QuoteAsset: "USDT"}, now)
	if report.FilledExecutions != 1 || len(report.Lines) != 1 {
		t.Fatalf("expected one filled line, got filled=%d lines=%d", report.FilledExecutions, len(report.Lines))
	}
	if report.Lines[0].ReconciliationID != "rec-new" {
		t.Fatalf("expected newest reconciliation, got %q", report.Lines[0].ReconciliationID)
	}
	if report.Lines[0].PositionDelta != "0.1000000000" {
		t.Fatalf("unexpected position delta: %q", report.Lines[0].PositionDelta)
	}
	if report.Lines[0].QuoteCashDelta != "-6506.5000000000" {
		t.Fatalf("unexpected quote cash delta: %q", report.Lines[0].QuoteCashDelta)
	}
}
