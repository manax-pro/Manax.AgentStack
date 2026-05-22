package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer58BuiltInStrategiesBlockPumpRiskLiveHandoff(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	preview, record, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: "strategy_builtin_pump_risk_watch", Mode: StrategyModeAdapterHandoff, GrantedScopes: []string{"strategy.apply", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Endpoint: "https://adapter.example.local/strategy", AuthReference: "env:CRYPTO_ADAPTER_TOKEN"})
	if err == nil || preview.Allowed || record != nil {
		t.Fatalf("expected pump-risk live adapter handoff to be blocked, preview=%+v record=%+v err=%v", preview, record, err)
	}
}

func TestLayer58StrategyPaperApplicationPersistsRecord(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	preview, record, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: "strategy_builtin_conservative_dca_hodl", Mode: StrategyModePaper, DryRun: false, Assets: []string{"BTC"}, MaxAllocation: "0.01"})
	if err != nil || !preview.Allowed || record == nil || record.Status != "paper" {
		t.Fatalf("expected paper application to persist, preview=%+v record=%+v err=%v", preview, record, err)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(workspace.StrategyApplications) != 1 || workspace.Summary()["strategy_applications"] != 1 {
		t.Fatalf("expected one strategy application, workspace=%+v", workspace)
	}
}

func TestLayer58RejectsRawSecretsInStrategyDrafts(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, err = store.UpsertStrategy(TradingStrategy{Name: "bad", Kind: StrategyKindDCA, Assets: []string{"BTC"}, Description: "seed phrase alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"})
	if err == nil {
		t.Fatalf("expected raw secret text to be rejected")
	}
}

func TestLayer58UserStrategyCatalogIncludesReadiness(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	stored, err := store.UpsertStrategy(TradingStrategy{Name: "manual rebalance", Kind: StrategyKindRebalance, Status: "ready", ProgressPercent: 100, Confidence: 0.5, Assets: []string{"BTC", "USDT"}, Rules: []StrategyRule{{Condition: "manual", ActionKind: ActionSwap, Asset: "BTC", QuoteAsset: "USDT", MaxAllocation: "0.01"}}})
	if err != nil {
		t.Fatalf("UpsertStrategy: %v", err)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	catalog := BuildStrategyCatalog(workspace, stored.UpdatedAt)
	if len(catalog) < 5 {
		t.Fatalf("expected saved strategy plus built-ins, got %d", len(catalog))
	}
	var saw bool
	for _, strategy := range catalog {
		if strategy.ID == stored.ID && len(strategy.ReadinessFindings) > 0 {
			saw = true
		}
	}
	if !saw {
		t.Fatalf("expected saved strategy with readiness findings in catalog")
	}
}
