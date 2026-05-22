package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer61BuildsProviderExecutionProfilesForRequestedExchanges(t *testing.T) {
	profiles := BuildProviderExecutionProfiles()
	seen := map[string]ProviderExecutionProfile{}
	for _, profile := range profiles {
		seen[profile.Provider] = profile
		if profile.AdapterBoundary == "" {
			t.Fatalf("profile %s missing adapter boundary", profile.Provider)
		}
		if len(profile.RequiredScopes) == 0 {
			t.Fatalf("profile %s missing required scopes", profile.Provider)
		}
	}
	for _, provider := range []string{"binance", "kucoin", "upbit", "bybit", "garantex", "bitget", "crypto_com", "bitfinex", "kraken", "htx", "btc_trade_ua", "qutrade", "crexsoft"} {
		if _, ok := seen[provider]; !ok {
			t.Fatalf("missing provider execution profile for %s", provider)
		}
	}
	if !seen["kraken"].SupportsSandbox {
		t.Fatalf("kraken profile should mark sandbox/test-order review as supported")
	}
}

func TestLayer61OrderIntentPersistsOnlyAfterRiskAndCredentialGates(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "Primary", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"exchange.trade", "market.read"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", Label: "Binance", OperationKinds: []string{ActionBuy, ActionSell}, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.UpsertRiskLimit(RiskLimit{Label: "BTC cap", Provider: "binance", ActionKind: ActionBuy, Asset: "BTC", MaxAmount: "0.2", MaxSlippageBps: 100, Status: "active"})
	if err != nil {
		t.Fatal(err)
	}
	report, record, err := store.PlanExchangeOrderIntent(ExchangeOrderIntentRequest{ExchangeAccountID: account.ID, ActionKind: ActionBuy, Symbol: "btcusdt", BaseAsset: "btc", QuoteAsset: "usdt", Amount: "0.05", OrderType: "limit", LimitPrice: "65000", MaxSlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Actor: "test"})
	if err != nil {
		t.Fatalf("unexpected order intent error: %v; report=%s", err, formatOrderIntentError(report))
	}
	if !report.Allowed || !report.WillPersist || record == nil {
		t.Fatalf("expected persisted allowed record, got allowed=%v willPersist=%v record=%v", report.Allowed, report.WillPersist, record)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.ExchangeOrderIntents) != 1 {
		t.Fatalf("expected one persisted order intent, got %d", len(workspace.ExchangeOrderIntents))
	}
	if workspace.ExchangeOrderIntents[0].Report.ProviderProfile.Provider != "binance" {
		t.Fatalf("unexpected provider profile: %+v", workspace.ExchangeOrderIntents[0].Report.ProviderProfile)
	}
}

func TestLayer61OrderIntentRejectsRawSecretLikePayload(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatal(err)
	}
	report, record, err := store.PlanExchangeOrderIntent(ExchangeOrderIntentRequest{Provider: "binance", ActionKind: ActionBuy, Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", Amount: "0.01", Note: "private key abc"})
	if err == nil || record != nil || report.Allowed {
		t.Fatalf("expected raw secret rejection, err=%v record=%v report=%+v", err, record, report)
	}
}

func TestLayer61OrderIntentDryRunDoesNotPersist(t *testing.T) {
	workspace := Workspace{Version: CurrentWorkspaceVersion, CreatedAt: timeNowForTest(), UpdatedAt: timeNowForTest(), ExchangeAccounts: []ExchangeAccount{{ID: "ex1", Provider: "kraken", APIKeyReference: "env:KRAKEN_KEY", SecretReference: "env:KRAKEN_SECRET", TermsAccepted: true, Status: "active"}}, Allowlists: []AllowlistEntry{{Kind: AllowlistKindProvider, Provider: "kraken", Status: "active", OperationKinds: []string{ActionSell}}}, RiskLimits: []RiskLimit{{Provider: "kraken", ActionKind: ActionSell, Asset: "BTC", MaxAmount: "1", MaxSlippageBps: 80, Status: "active"}}}
	report := BuildExchangeOrderIntentReport(workspace, ExchangeOrderIntentRequest{ExchangeAccountID: "ex1", ActionKind: ActionSell, Symbol: "XBT/USD", BaseAsset: "BTC", QuoteAsset: "USD", Amount: "0.1", OrderType: "market", MaxSlippageBps: 40, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: true}, time.Date(2026, 5, 21, 10, 0, 0, 0, time.UTC))
	if !report.Allowed || report.WillPersist {
		t.Fatalf("dry-run report should be allowed but non-persistent: %+v", report)
	}
}
