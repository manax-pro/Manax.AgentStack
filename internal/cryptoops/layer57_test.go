package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer57RequiresRecipientAllowlistAndRiskLimitForTransfer(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	wallet, err := store.UpsertWallet(WalletConnection{Label: "ledger", Kind: WalletKindHardware, Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", SessionReference: "ledger://main", Status: "active"})
	if err != nil {
		t.Fatalf("UpsertWallet: %v", err)
	}
	result, err := store.PlanAction(ActionRequest{Kind: ActionTransfer, Executor: ExecutorLocalOutbox, WalletID: wallet.ID, Asset: "ETH", Amount: "0.25", RecipientAddress: "0x2222222222222222222222222222222222222222", GrantedScopes: []string{"wallet.sign_transaction", "wallet.transfer"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err == nil || result.Allowed {
		t.Fatalf("expected transfer to be blocked before allowlist and risk limit, result=%+v err=%v", result, err)
	}
	if _, err := store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindRecipient, Chain: "ethereum", Address: "0x2222222222222222222222222222222222222222", OperationKinds: []string{ActionTransfer}, Status: "active"}); err != nil {
		t.Fatalf("UpsertAllowlistEntry: %v", err)
	}
	if _, err := store.UpsertRiskLimit(RiskLimit{ActionKind: ActionTransfer, Chain: "ethereum", Asset: "ETH", MaxAmount: "1", Status: "active"}); err != nil {
		t.Fatalf("UpsertRiskLimit: %v", err)
	}
	result, err = store.PlanAction(ActionRequest{Kind: ActionTransfer, Executor: ExecutorLocalOutbox, WalletID: wallet.ID, Asset: "ETH", Amount: "0.25", RecipientAddress: "0x2222222222222222222222222222222222222222", GrantedScopes: []string{"wallet.sign_transaction", "wallet.transfer"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil || !result.Allowed || result.Record == nil {
		t.Fatalf("expected allowlisted transfer to be queued, result=%+v err=%v", result, err)
	}
}

func TestLayer57BlocksTradeAboveRiskLimit(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "kraken", Label: "spot", APIKeyReference: "env:KRAKEN_KEY", SecretReference: "env:KRAKEN_SECRET", Permissions: []string{"market.read", "exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertExchangeAccount: %v", err)
	}
	if _, err := store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "kraken", Status: "active", OperationKinds: []string{ActionBuy}}); err != nil {
		t.Fatalf("UpsertAllowlistEntry: %v", err)
	}
	if _, err := store.UpsertRiskLimit(RiskLimit{ActionKind: ActionBuy, Provider: "kraken", Asset: "BTC", MaxAmount: "0.05", Status: "active"}); err != nil {
		t.Fatalf("UpsertRiskLimit: %v", err)
	}
	result, err := store.PlanAction(ActionRequest{Kind: ActionBuy, Executor: ExecutorLocalOutbox, ExchangeAccountID: account.ID, Asset: "BTC", QuoteAsset: "USDT", Amount: "0.25", GrantedScopes: []string{"exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err == nil || result.Allowed {
		t.Fatalf("expected risk-limit blocker, result=%+v err=%v", result, err)
	}
}

func TestLayer57ConnectorSpecsAndReadiness(t *testing.T) {
	specs := BuildConnectorImplementationSpecs()
	if len(specs) < 10 {
		t.Fatalf("expected connector specs, got %d", len(specs))
	}
	var sawBinance bool
	for _, spec := range specs {
		if spec.Provider == "binance" && len(spec.Endpoints) > 0 && spec.LiveAdapterStatus == "external_adapter_required" {
			sawBinance = true
		}
	}
	if !sawBinance {
		t.Fatalf("expected Binance connector implementation spec")
	}
	workspace := Workspace{ExchangeAccounts: []ExchangeAccount{{ID: "x", Provider: "binance", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", TermsAccepted: true, Status: "active", Permissions: []string{"exchange.trade"}}}, Allowlists: []AllowlistEntry{{Kind: AllowlistKindProvider, Provider: "binance", Status: "active"}}, RiskLimits: []RiskLimit{{Provider: "binance", Status: "active", MaxAmount: "1"}}}
	readiness := BuildConnectorReadiness(workspace)
	if len(readiness) != 1 || !readiness[0].Ready {
		t.Fatalf("unexpected readiness: %+v", readiness)
	}
}
