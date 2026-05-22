package cryptoops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer60SecretHygieneDetectsMissingEnvAndManagedRecords(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, err = store.UpsertExchangeAccount(ExchangeAccount{Provider: "kraken", Label: "Kraken", APIKeyReference: "env:MISSING_API_KEY", SecretReference: "env:MISSING_API_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertExchangeAccount: %v", err)
	}
	report, err := store.BuildSecretHygieneReport()
	if err != nil {
		t.Fatalf("BuildSecretHygieneReport: %v", err)
	}
	if report.ManagedExchanges != 1 || report.MissingReferences == 0 {
		t.Fatalf("expected managed exchange with missing env refs: %+v", report)
	}
}

func TestLayer60LiveExchangePreflightRequiresKillSwitchAndRiskControls(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Setenv("LIVE_KEY", "key")
	t.Setenv("LIVE_SECRET", "secret")
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "kraken", Label: "Kraken", APIKeyReference: "env:LIVE_KEY", SecretReference: "env:LIVE_SECRET", Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertExchangeAccount: %v", err)
	}
	_, err = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "kraken", Label: "Kraken allowed", OperationKinds: []string{ActionBuy}, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertAllowlistEntry: %v", err)
	}
	_, err = store.UpsertRiskLimit(RiskLimit{Label: "BTC cap", ActionKind: ActionBuy, Provider: "kraken", Asset: "BTC", MaxAmount: "0.1", MaxSlippageBps: 100, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertRiskLimit: %v", err)
	}
	report, err := store.BuildLiveExchangePreflight(LiveExchangePreflightRequest{ExchangeAccountID: account.ID, ActionKind: ActionBuy, Symbol: "XBT/USDT", Asset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "market", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil {
		t.Fatalf("BuildLiveExchangePreflight: %v", err)
	}
	if report.Allowed || report.DirectLiveEnabled {
		t.Fatalf("expected kill switch to block live preflight: %+v", report)
	}
	if !strings.Contains(strings.ToLower(report.Findings[0].Code), "direct_live") {
		t.Fatalf("expected direct-live finding: %+v", report.Findings)
	}
	t.Setenv(DirectLiveTradingEnv, DirectLiveTradingAcceptance)
	report, err = store.BuildLiveExchangePreflight(LiveExchangePreflightRequest{ExchangeAccountID: account.ID, ActionKind: ActionBuy, Symbol: "XBT/USDT", Asset: "BTC", QuoteAsset: "USDT", Amount: "0.01", OrderType: "market", GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil {
		t.Fatalf("BuildLiveExchangePreflight enabled: %v", err)
	}
	if !report.Allowed || report.PayloadDigestSHA256 == "" {
		t.Fatalf("expected allowed preflight after kill switch: %+v", report)
	}
}

func TestLayer60StrategyGovernanceFlagsNegativeExecution(t *testing.T) {
	workspace := Workspace{StrategyApplications: []StrategyApplicationRecord{{Status: "paper", Preview: StrategyApplicationPreview{Mode: StrategyModePaper, StrategyID: "strategy_builtin_conservative_dca_hodl", StrategyName: "Conservative"}}}, StrategyEvents: []StrategyExecutionEvent{{Status: "failed"}, {Status: "filled", PNLDelta: "-1.25"}}}
	report := BuildStrategyGovernanceReport(workspace, timeNowForTest())
	if report.EventCount != 2 || len(report.Findings) < 2 {
		t.Fatalf("expected execution governance findings: %+v", report)
	}
}

func timeNowForTest() time.Time { return time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC) }
