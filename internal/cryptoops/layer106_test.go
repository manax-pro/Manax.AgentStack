package cryptoops

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer106StripeWebhookVerificationAndFixtureGap(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 100, 1000)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	payload := `{"id":"evt_test","type":"checkout.session.completed"}`
	secret := "whsec_test"
	t.Setenv("MANAX_STRIPE_WEBHOOK_SECRET", secret)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("1700000000." + payload))
	signature := hex.EncodeToString(mac.Sum(nil))
	result, err := store.VerifyProviderWebhook(context.Background(), ProviderWebhookVerificationRequest{Provider: "stripe", EventKind: ProviderLifecycleEventWebhook, EventType: "checkout.session.completed", Headers: map[string]string{"Stripe-Signature": "t=1700000000,v1=" + signature}, RawPayload: payload, Persist: true}, nil)
	if err != nil {
		t.Fatalf("VerifyProviderWebhook: %v", err)
	}
	if !result.Verified || !result.Persisted || result.LifecycleEvent == nil {
		t.Fatalf("webhook was not verified and persisted: %+v", result)
	}
	gap, err := store.BuildProviderFixtureGapReport()
	if err != nil {
		t.Fatalf("BuildProviderFixtureGapReport: %v", err)
	}
	if len(gap.Rows) == 0 || len(gap.Findings) == 0 {
		t.Fatalf("expected fixture rows and missing-fixture warnings: %+v", gap)
	}
}

func TestLayer106WalletBridgeAndTaxProfileExport(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 100, 1000)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	policy, err := store.UpsertWalletBroadcastPolicy(WalletBroadcastPolicyRequest{Chain: "ethereum", WalletKind: WalletKindWalletConnect, ExternalSignerID: "wc-main", SimulationMode: WalletSimulationRequired, BroadcastMode: WalletBroadcastExternalBridge, GasPolicyID: "gas-reviewed", NoncePolicyID: "nonce-reviewed", AllowedOperations: []string{LiveOperationSmartContractCall}, AllowContractCalls: true, Status: "active"})
	if err != nil {
		t.Fatalf("UpsertWalletBroadcastPolicy: %v", err)
	}
	result, err := store.DispatchWalletBridge(context.Background(), WalletBridgeDispatchRequest{PolicyID: policy.Policy.ID, OperationKind: LiveOperationSmartContractCall, Chain: "ethereum", ContractAddress: "0x0000000000000000000000000000000000000001", Method: "transfer", Asset: "ETH", GrantedScopes: []string{"wallet.smart_contract_call"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: true}, nil)
	if err != nil {
		t.Fatalf("DispatchWalletBridge: %v", err)
	}
	if !result.Allowed || result.Record.RequestDigestSHA256 == "" {
		t.Fatalf("wallet bridge dry-run was not allowed: %+v", result)
	}
	profiles := TaxExportProfiles()
	csvText, err := ExportTaxLotProfileCSV(TaxLotExportReport{OpeningBalances: []OpeningBalanceRecord{{Provider: "kraken", AccountID: "acct", Asset: "BTC", Quantity: "1", CostBasis: "10000", QuoteAsset: "USD"}}}, profiles[1])
	if err != nil {
		t.Fatalf("ExportTaxLotProfileCSV: %v", err)
	}
	if !strings.Contains(csvText, "cost_basis_usd") || !strings.Contains(csvText, "BTC") {
		t.Fatalf("profile csv missing expected content: %s", csvText)
	}
}
