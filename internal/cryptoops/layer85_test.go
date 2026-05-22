package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer85AutoTradingIdempotencyBlocksDuplicateManualIntent verifies that the scheduler reserves a run before creating a child order intent.
func TestLayer85AutoTradingIdempotencyBlocksDuplicateManualIntent(t *testing.T) {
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
	strategy, err := store.UpsertStrategy(TradingStrategy{Name: "Layer85 DCA", Kind: StrategyKindDCA, Status: "ready", ProgressPercent: 100, Confidence: 0.7, RiskProfile: "conservative", Assets: []string{"BTC"}, Providers: []string{"binance"}, Rules: []StrategyRule{{ID: "buy_btc", Condition: "test", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01", MaxSlippageBps: 50}}})
	if err != nil {
		t.Fatal(err)
	}
	_, app, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: strategy.ID, Mode: StrategyModePaper, ExchangeAccountIDs: []string{account.ID}, Assets: []string{"BTC"}, Providers: []string{"binance"}, MaxAllocation: "0.01", DryRun: false})
	if err != nil || app == nil {
		t.Fatalf("PlanStrategyApplication: %v app=%v", err, app)
	}
	now := time.Now().UTC()
	request := AutoTradingKernelRequest{StrategyApplicationID: app.ID, ExchangeAccountID: account.ID, Mode: AutoTradingModeManual, EndpointMode: LiveExchangeEndpointSandbox, IdempotencyKey: "operator:layer85:once", RunCooldownSeconds: 300, QuoteAsset: "USDT", OrderType: "limit", MarkPrices: map[string]string{"BTC": "65000", "BTCUSDT": "65000"}, PortfolioState: PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", UpdatedAt: now}}}, PrecisionFilters: []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}}, FeeModels: []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}}, GrantedScopes: []string{"strategy.autotrade", "risk.manage", "exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Actor: "test"}
	first, err := store.RunAutoTradingKernel(nil, request, nil)
	if err != nil {
		t.Fatalf("first RunAutoTradingKernel: %v result=%+v", err, first)
	}
	if !first.Allowed || first.Run == nil || first.Run.ReservationKey == "" || len(first.Decisions) != 1 || first.Decisions[0].ExchangeOrderIntentID == "" {
		t.Fatalf("first run did not reserve and create exactly one intent: %+v", first)
	}
	second, err := store.RunAutoTradingKernel(nil, request, nil)
	if err != nil {
		t.Fatalf("second RunAutoTradingKernel: %v result=%+v", err, second)
	}
	if second.Allowed || second.Status != AutoTradingRunStatusBlocked || !hasPolicyFinding(second.Findings, "auto_trading_run_cooldown_active") {
		t.Fatalf("second run should be blocked by cooldown: %+v", second)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.ExchangeOrderIntents) != 1 {
		t.Fatalf("duplicate run created extra order intents: %+v", workspace.ExchangeOrderIntents)
	}
}

// TestLayer85WorkspaceVersionIsUpgraded verifies that old non-zero workspaces are advanced to the current schema marker.
func TestLayer85WorkspaceVersionIsUpgraded(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.saveLocked(Workspace{Version: 1}); err != nil {
		t.Fatal(err)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if workspace.Version != CurrentWorkspaceVersion {
		t.Fatalf("workspace version was not upgraded: got %d want %d", workspace.Version, CurrentWorkspaceVersion)
	}
}

func hasPolicyFinding(findings []PolicyFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
