package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer56RejectsRawWalletSecrets(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, err = store.UpsertWallet(WalletConnection{Label: "bad", Kind: WalletKindSecretReference, Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", SecretReference: "seed phrase one two three four five six seven eight nine ten eleven"})
	if err == nil {
		t.Fatalf("expected raw seed phrase rejection")
	}
}

func TestLayer56PlansTradeBehindScopesTermsAndApply(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "binance", Label: "spot", APIKeyReference: "env:BINANCE_KEY", SecretReference: "env:BINANCE_SECRET", Permissions: []string{"market.read", "exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertExchangeAccount: %v", err)
	}
	if _, err := store.UpsertAllowlistEntry(AllowlistEntry{Kind: AllowlistKindProvider, Provider: "binance", Status: "active", OperationKinds: []string{ActionBuy}, Notes: "test provider allowlist"}); err != nil {
		t.Fatalf("UpsertAllowlistEntry: %v", err)
	}
	if _, err := store.UpsertRiskLimit(RiskLimit{ActionKind: ActionBuy, Provider: "binance", Asset: "BTC", MaxAmount: "1", Status: "active", Notes: "test buy cap"}); err != nil {
		t.Fatalf("UpsertRiskLimit: %v", err)
	}
	preview, err := store.PlanAction(ActionRequest{Kind: ActionBuy, Executor: ExecutorLocalOutbox, ExchangeAccountID: account.ID, Asset: "btc", QuoteAsset: "usdt", Amount: "0.01", GrantedScopes: []string{"exchange.trade"}, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run PlanAction: %v", err)
	}
	if !preview.Allowed || !preview.DryRun || preview.Record != nil {
		t.Fatalf("unexpected dry-run result: %+v", preview)
	}
	applied, err := store.PlanAction(ActionRequest{Kind: ActionBuy, Executor: ExecutorLocalOutbox, ExchangeAccountID: account.ID, Asset: "btc", QuoteAsset: "usdt", Amount: "0.01", GrantedScopes: []string{"exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: false})
	if err != nil {
		t.Fatalf("apply PlanAction: %v", err)
	}
	if applied.Record == nil || applied.Record.Payload.PayloadDigestSHA256 == "" {
		t.Fatalf("expected persisted action with digest: %+v", applied)
	}
}

func TestLayer56BlocksUnconfirmedTransfer(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	wallet, err := store.UpsertWallet(WalletConnection{Label: "eth", Kind: WalletKindHardware, Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", SessionReference: "ledger://main", Status: "active"})
	if err != nil {
		t.Fatalf("UpsertWallet: %v", err)
	}
	result, err := store.PlanAction(ActionRequest{Kind: ActionTransfer, Executor: ExecutorLocalOutbox, WalletID: wallet.ID, Asset: "ETH", Amount: "0.01", RecipientAddress: "0x2222222222222222222222222222222222222222", GrantedScopes: []string{"wallet.sign_transaction", "wallet.transfer"}, DryRun: false})
	if err == nil {
		t.Fatalf("expected unconfirmed transfer to fail")
	}
	if result.Allowed {
		t.Fatalf("expected blocked transfer result")
	}
}
