package cryptoops

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer103LiveDirectProviderManifests(t *testing.T) {
	manifests := LiveDirectProviderManifests()
	serialized := ""
	for _, manifest := range manifests {
		serialized += manifest.Provider + " "
	}
	for _, want := range []string{LiveDirectProviderStripe, LiveDirectProviderPayPal, LiveDirectProviderBinance, LiveDirectProviderKraken, LiveDirectProviderKuCoin, LiveDirectProviderBybit, LiveDirectProviderBitget, LiveDirectProviderCryptoCom, LiveDirectProviderBitfinex, LiveDirectProviderHTX, LiveDirectProviderUpbit, LiveDirectProviderWalletConnectBridge, LiveDirectProviderWiseBridge, LiveDirectProviderGenericBridge} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("missing direct provider manifest %q in %q", want, serialized)
		}
	}
}

func TestLayer103BuildsStripeDirectDispatchPreview(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	contract := layer103ContractRequest("stripe", AdapterKindPaymentProvider, []string{LiveOperationPaymentCheckout})
	registered, err := store.UpsertDeploymentAdapterContract(contract)
	if err != nil || !registered.Allowed {
		t.Fatalf("contract registration failed: %+v %v", registered, err)
	}
	result, err := store.BuildLiveDirectDispatch(context.Background(), LiveDirectDispatchRequest{OperationKind: LiveOperationPaymentCheckout, ContractID: registered.Contract.ID, Provider: "stripe", Country: "US", MerchantCategory: "tickets", Asset: "USD", Amount: "12.34", Description: "ticket", SuccessURL: "https://example.test/success", CancelURL: "https://example.test/cancel", GrantedScopes: []string{"live.payment.checkout"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: false, SubmitNetwork: false, Actor: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || result.Submitted {
		t.Fatalf("expected allowed preview without submission: %+v", result)
	}
	if result.PreparedRequest == nil || !strings.Contains(result.PreparedRequest.URL, "/v1/checkout/sessions") || strings.Contains(result.PreparedRequest.BodyPreview, "sk_") {
		t.Fatalf("unexpected prepared request: %+v", result.PreparedRequest)
	}
}

func TestLayer103NetworkSubmitRequiresGlobalGate(t *testing.T) {
	t.Setenv("MANAX_LIVE_DIRECT_EXECUTION", "")
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	contract := layer103ContractRequest("binance", AdapterKindExchange, []string{LiveOperationExchangeOrder})
	contract.AssetAllowlist = []string{"BTC"}
	registered, err := store.UpsertDeploymentAdapterContract(contract)
	if err != nil || !registered.Allowed {
		t.Fatalf("contract registration failed: %+v %v", registered, err)
	}
	result, err := store.BuildLiveDirectDispatch(context.Background(), LiveDirectDispatchRequest{OperationKind: LiveOperationExchangeOrder, ContractID: registered.Contract.ID, Provider: "binance", Country: "US", Asset: "BTC", QuoteAsset: "USDT", Amount: "0.01", Side: "buy", Symbol: "BTCUSDT", OrderType: "market", ExchangeAccountID: "ex1", GrantedScopes: []string{"live.exchange.order"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: false, SubmitNetwork: true, Actor: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed || result.Submitted {
		t.Fatalf("expected blocked network dispatch: %+v", result)
	}
	if !findingCodesContain(result.Findings, "global_direct_execution_disabled") {
		t.Fatalf("missing global gate finding: %+v", result.Findings)
	}
}

func layer103ContractRequest(provider string, kind string, operations []string) DeploymentAdapterContractRequest {
	return DeploymentAdapterContractRequest{Status: "active", AdapterKind: kind, Provider: provider, Environment: "sandbox", OperationKinds: operations, Countries: []string{"US"}, MerchantCategories: []string{"tickets"}, AssetAllowlist: []string{"USD", "BTC", "USDT"}, EndpointReference: "env:ENDPOINT", CredentialReference: "env:CREDENTIAL", WebhookSecretReference: "env:WEBHOOK", KYCPolicyID: "kyc", RegionPolicyID: "region", SanctionsPolicyID: "sanctions", MerchantCategoryPolicyID: "merchant", CustodyBoundaryID: "custody", FeeModelID: "fee", WithdrawalPolicyID: "withdrawal", ExternalSignerID: "signer", LiabilityModelID: "liability", RecordedFixtureSetID: "fixtures", LiveSandboxProbeID: "sandbox"}
}

func findingCodesContain(findings []PolicyFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
