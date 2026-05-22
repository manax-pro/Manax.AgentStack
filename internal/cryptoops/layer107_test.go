package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer107FixtureCaptureDryRunPersistsRun(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	contract := layer103ContractRequest(LiveDirectProviderBinance, AdapterKindExchange, []string{LiveOperationExchangeOrder})
	registered, err := store.UpsertDeploymentAdapterContract(contract)
	if err != nil || !registered.Allowed {
		t.Fatalf("contract setup failed: allowed=%v err=%v findings=%v", registered.Allowed, err, registered.Findings)
	}
	result, err := store.RunProviderFixtureCapture(nil, ProviderFixtureCaptureRunRequest{DefaultEnvironment: "sandbox", Persist: true, DryRun: true, Cases: []ProviderFixtureCaptureCase{{Provider: LiveDirectProviderBinance, OperationKind: LiveOperationExchangeOrder, Persist: true, DispatchRequest: LiveDirectDispatchRequest{Provider: LiveDirectProviderBinance, OperationKind: LiveOperationExchangeOrder, ContractID: registered.Contract.ID, Asset: "BTC", QuoteAsset: "USDT", Symbol: "BTCUSDT", Side: "buy", OrderType: "market", Amount: "0.001", GrantedScopes: []string{"exchange.trade"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: true}}}}, nil)
	if err != nil {
		t.Fatalf("capture run failed: %v", err)
	}
	if !result.Allowed || !result.Persisted || result.Record.FixtureCases != 1 || result.Record.PersistedFixtures != 1 {
		t.Fatalf("unexpected capture result: %+v", result)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.ProviderFixtureCaptureRuns) != 1 || len(workspace.ProviderRecordedFixtures) != 1 {
		t.Fatalf("capture rows were not persisted: runs=%d fixtures=%d", len(workspace.ProviderFixtureCaptureRuns), len(workspace.ProviderRecordedFixtures))
	}
}

func TestLayer107ProfilesAreExposed(t *testing.T) {
	if len(ProviderWebhookVerifierBridgeProfiles()) < 4 {
		t.Fatal("expected provider webhook verifier bridge profiles")
	}
	if len(WalletConnectChainPolicyProfiles()) < 3 {
		t.Fatal("expected WalletConnect chain policy profiles")
	}
	if len(JurisdictionSpecificTaxAdapterProfiles()) < 4 {
		t.Fatal("expected jurisdiction-specific tax adapter profiles")
	}
}
