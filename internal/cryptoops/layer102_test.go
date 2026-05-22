package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer102DeploymentContractAndLiveHandoff(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	contractResult, err := store.UpsertDeploymentAdapterContract(DeploymentAdapterContractRequest{
		Status:                     "active",
		AdapterKind:                AdapterKindPaymentProvider,
		Provider:                   "stripe",
		Environment:                "sandbox",
		OperationKinds:             []string{LiveOperationPaymentCheckout, LiveOperationRemittance},
		Countries:                  []string{"US", "MD"},
		MerchantCategories:         []string{"tickets", "ecommerce"},
		HighRiskMerchantCategories: []string{"adult"},
		AssetAllowlist:             []string{"USD", "EUR"},
		EndpointReference:          "env:MANAX_PAYMENT_ADAPTER_URL",
		CredentialReference:        "vault:stripe_token",
		WebhookSecretReference:     "env:STRIPE_WEBHOOK_SECRET",
		KYCPolicyID:                "kyc-v1",
		RegionPolicyID:             "region-v1",
		SanctionsPolicyID:          "sanctions-v1",
		MerchantCategoryPolicyID:   "merchant-v1",
		CustodyBoundaryID:          "provider-custody-v1",
		FeeModelID:                 "fees-v1",
		LiabilityModelID:           "liability-v1",
		RecordedFixtureSetID:       "fixtures-v1",
		LiveSandboxProbeID:         "sandbox-v1",
	})
	if err != nil {
		t.Fatalf("UpsertDeploymentAdapterContract failed: %v", err)
	}
	if !contractResult.Allowed || contractResult.Contract.ID == "" {
		t.Fatalf("contract should be accepted: %+v", contractResult)
	}
	result, err := store.BuildLiveExternalExecutionHandoff(LiveExternalExecutionRequest{
		OperationKind:               LiveOperationPaymentCheckout,
		ContractID:                  contractResult.Contract.ID,
		Provider:                    "stripe",
		Country:                     "US",
		MerchantCategory:            "adult",
		Asset:                       "USD",
		Amount:                      "19.90",
		UserCommand:                 "pay the subscription with the reviewed adapter",
		GrantedScopes:               []string{"live.payment.checkout"},
		TermsAccepted:               true,
		Confirmed:                   true,
		ConfirmationPhrase:          ConfirmationPhrase,
		RelatedFinancialOperationID: "finop_1",
		Actor:                       "test",
	})
	if err != nil {
		t.Fatalf("BuildLiveExternalExecutionHandoff failed: %v", err)
	}
	if !result.ReadyForExternalDispatch {
		t.Fatalf("handoff should be ready for external dispatch: %+v", result)
	}
	if result.Envelope.CredentialReference == "" || result.Envelope.PayloadDigestSHA256 == "" {
		t.Fatalf("handoff envelope is incomplete: %+v", result.Envelope)
	}
}

func TestLayer102LiveHandoffBlocksMissingHighRiskPolicy(t *testing.T) {
	workspace := Workspace{Version: CurrentWorkspaceVersion, DeploymentAdapterContracts: []DeploymentAdapterContract{{ID: "adapter_1", Status: "active", AdapterKind: AdapterKindPaymentProvider, Provider: "stripe", Environment: "sandbox", OperationKinds: []string{LiveOperationPaymentCheckout}, Countries: []string{"US"}, MerchantCategories: []string{"tickets"}, AssetAllowlist: []string{"USD"}, EndpointReference: "env:URL", CredentialReference: "env:TOKEN", KYCPolicyID: "kyc", RegionPolicyID: "region", SanctionsPolicyID: "sanctions", MerchantCategoryPolicyID: "merchant", CustodyBoundaryID: "custody", FeeModelID: "fee", LiabilityModelID: "liability"}}}
	result := BuildLiveExternalExecutionHandoff(workspace, LiveExternalExecutionRequest{OperationKind: LiveOperationPaymentCheckout, ContractID: "adapter_1", Provider: "stripe", Country: "US", MerchantCategory: "gambling", Asset: "USD", Amount: "10", GrantedScopes: []string{"live.payment.checkout"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase}, timeNowForTest())
	if result.ReadyForExternalDispatch {
		t.Fatalf("high-risk category without explicit contract category should be blocked: %+v", result)
	}
	if !hasBlocker(result.Findings) {
		t.Fatalf("expected blocker finding: %+v", result.Findings)
	}
}

func TestLayer102OpeningBalanceAndTaxLotExport(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	opening, err := store.RecordOpeningBalance(OpeningBalanceRequest{Provider: "kraken", AccountID: "acct", Asset: "BTC", Quantity: "0.5", CostBasis: "20000", QuoteAsset: "USD", Jurisdiction: "US", SourceReference: "statement-123", GrantedScopes: []string{"accounting.opening_balance.import"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, AsOf: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatalf("RecordOpeningBalance failed: %v", err)
	}
	if !opening.Allowed || !opening.Persisted {
		t.Fatalf("opening balance should persist: %+v", opening)
	}
	report, err := store.BuildTaxLotExportReport(TaxLotExportRequest{Provider: "kraken", AccountID: "acct", Asset: "BTC", QuoteAsset: "USD", Jurisdiction: "US"})
	if err != nil {
		t.Fatalf("BuildTaxLotExportReport failed: %v", err)
	}
	if report.Summary["opening_balances"] != 1 {
		t.Fatalf("expected one opening balance: %+v", report)
	}
}
