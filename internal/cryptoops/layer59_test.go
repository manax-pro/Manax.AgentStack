package cryptoops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer59EncryptedVaultImportReturnsOnlyReference(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Setenv(DefaultVaultMasterKeyEnv, strings.Repeat("k", 40))
	result, err := store.ImportVaultSecret(SecretImportRequest{Kind: SecretKindExchangeAPISecret, Label: "Binance secret", Provider: "binance", SecretValue: "super-secret-value-123456789", AllowSecretImport: true, Confirmed: true, ConfirmationPhrase: SecretStorePhrase, Status: "active"})
	if err != nil {
		t.Fatalf("ImportVaultSecret: %v", err)
	}
	if !strings.HasPrefix(result.SecretReference, "vault:secret_") || strings.Contains(result.SecretReference, "super-secret") {
		t.Fatalf("unexpected secret reference: %+v", result)
	}
	inventory, err := store.SecretInventory()
	if err != nil {
		t.Fatalf("SecretInventory: %v", err)
	}
	if len(inventory) != 1 || inventory[0].Source != "vault" || !inventory[0].Present || inventory[0].ValueFingerprintSHA256 == "" {
		t.Fatalf("unexpected inventory: %+v", inventory)
	}
	vaultBytes, err := os.ReadFile(strings.TrimSuffix(store.Path(), ".json") + ".secrets.vault.json")
	if err != nil {
		t.Fatalf("read vault: %v", err)
	}
	if strings.Contains(string(vaultBytes), "super-secret-value") {
		t.Fatalf("vault file leaked plaintext: %s", vaultBytes)
	}
}

func TestLayer59VaultReferencesCanBackExchangeAndWalletRecords(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Setenv(DefaultVaultMasterKeyEnv, strings.Repeat("v", 40))
	apiKey, err := store.ImportVaultSecret(SecretImportRequest{Kind: SecretKindExchangeAPIKey, Label: "key", Provider: "kraken", SecretValue: "api-key-material-123456", AllowSecretImport: true, Confirmed: true, ConfirmationPhrase: SecretStorePhrase, Status: "active"})
	if err != nil {
		t.Fatalf("Import key: %v", err)
	}
	apiSecret, err := store.ImportVaultSecret(SecretImportRequest{Kind: SecretKindExchangeAPISecret, Label: "secret", Provider: "kraken", SecretValue: "api-secret-material-123456", AllowSecretImport: true, Confirmed: true, ConfirmationPhrase: SecretStorePhrase, Status: "active"})
	if err != nil {
		t.Fatalf("Import secret: %v", err)
	}
	account, err := store.UpsertExchangeAccount(ExchangeAccount{Provider: "kraken", Label: "Kraken vault", APIKeyReference: apiKey.SecretReference, SecretReference: apiSecret.SecretReference, Permissions: []string{"exchange.trade"}, TermsAccepted: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertExchangeAccount: %v", err)
	}
	if !strings.HasPrefix(account.APIKeyReference, "vault:") || !strings.HasPrefix(account.SecretReference, "vault:") {
		t.Fatalf("expected vault refs in account: %+v", account)
	}
	walletSecret, err := store.ImportVaultSecret(SecretImportRequest{Kind: SecretKindWalletPrivateKey, Label: "wallet key", Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", SecretValue: "0xabcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789", AllowSecretImport: true, Confirmed: true, ConfirmationPhrase: SecretStorePhrase, Status: "active"})
	if err != nil {
		t.Fatalf("Import wallet: %v", err)
	}
	wallet, err := store.UpsertWallet(WalletConnection{Label: "managed", Kind: WalletKindSecretReference, Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", SecretReference: walletSecret.SecretReference, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertWallet: %v", err)
	}
	if wallet.AgentControl != "secret_reference" {
		t.Fatalf("unexpected wallet control: %+v", wallet)
	}
}

func TestLayer59SecretImportRequiresExplicitStoreGate(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Setenv(DefaultVaultMasterKeyEnv, strings.Repeat("x", 40))
	_, err = store.ImportVaultSecret(SecretImportRequest{Kind: SecretKindWalletSeedPhrase, SecretValue: "alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu"})
	if err == nil || !strings.Contains(err.Error(), "STORE") {
		t.Fatalf("expected STORE gate failure, got %v", err)
	}
}

func TestLayer59StrategyExecutionLedgerSummarizesPNL(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 10)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	_, record, err := store.PlanStrategyApplication(StrategyApplicationRequest{StrategyID: "strategy_builtin_conservative_dca_hodl", Mode: StrategyModePaper, DryRun: false, Assets: []string{"BTC"}, MaxAllocation: "0.01"})
	if err != nil || record == nil {
		t.Fatalf("PlanStrategyApplication: record=%+v err=%v", record, err)
	}
	report, err := store.RecordStrategyExecutionEvent(StrategyExecutionEvent{ApplicationID: record.ID, EventKind: "fill", Status: "filled", Provider: "kraken", Asset: "BTC", ActionKind: ActionBuy, Amount: "0.01", Price: "100", PNLDelta: "1.2500", Source: "test"})
	if err != nil {
		t.Fatalf("RecordStrategyExecutionEvent: %v", err)
	}
	if report.EventCount != 1 || report.ApproximatePNLDelta != "1.2500" || report.ByAction[ActionBuy] != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
}
