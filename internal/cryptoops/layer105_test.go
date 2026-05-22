package cryptoops

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer105RecordedFixtureLifecycleAndCapabilityMatrix(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 200, 2000)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	fixture, err := store.RecordProviderFixture(ProviderRecordedFixtureRequest{Provider: "binance", OperationKind: LiveOperationExchangeOrder, Environment: "sandbox", RequestPreview: `{"symbol":"BTCUSDT"}`, ResponsePreview: `{"orderId":"redacted"}`, Persist: true})
	if err != nil {
		t.Fatalf("RecordProviderFixture: %v", err)
	}
	if !fixture.Allowed || !fixture.Persisted || fixture.Fixture.FixtureSetID == "" {
		t.Fatalf("fixture was not accepted and persisted: %+v", fixture)
	}
	event, err := store.RecordProviderLifecycleEvent(ProviderLifecycleEventRequest{Provider: "stripe", EventKind: ProviderLifecycleEventWebhook, EventType: "checkout.session.completed", ExternalReference: "evt_1", SignatureVerified: true, PayloadPreview: `{"id":"evt_1"}`, Persist: true})
	if err != nil {
		t.Fatalf("RecordProviderLifecycleEvent: %v", err)
	}
	if !event.Allowed || !event.Persisted {
		t.Fatalf("event was not accepted and persisted: %+v", event)
	}
	policy, err := store.UpsertWalletBroadcastPolicy(WalletBroadcastPolicyRequest{Chain: "ethereum", WalletKind: "walletconnect", ExternalSignerID: "wc-main", GasPolicyID: "gas-reviewed", NoncePolicyID: "nonce-reviewed", BroadcastMode: WalletBroadcastExternalBridge, AllowedOperations: []string{LiveOperationSmartContractCall}, AllowContractCalls: true})
	if err != nil {
		t.Fatalf("UpsertWalletBroadcastPolicy: %v", err)
	}
	if !policy.Allowed || policy.Policy.SimulationMode != WalletSimulationRequired {
		t.Fatalf("wallet policy was not accepted: %+v", policy)
	}
	matrix, err := store.BuildLiveCapabilityMatrix()
	if err != nil {
		t.Fatalf("BuildLiveCapabilityMatrix: %v", err)
	}
	if len(matrix.Rows) != 6 || matrix.Summary["operations"] != 6 {
		t.Fatalf("unexpected matrix summary: %+v", matrix.Summary)
	}
}

func TestLayer105TaxLotExportProfiles(t *testing.T) {
	report := TaxLotExportReport{GeneratedAt: time.Unix(1700000000, 0).UTC(), Jurisdiction: "US", OpeningBalances: []OpeningBalanceRecord{{AsOf: time.Unix(1600000000, 0).UTC(), Provider: "kraken", AccountID: "acct", Asset: "BTC", Quantity: "1", CostBasis: "10000", QuoteAsset: "USD", SourceDigestSHA256: "digest"}}}
	csvText, err := ExportTaxLotCSV(report)
	if err != nil {
		t.Fatalf("ExportTaxLotCSV: %v", err)
	}
	if !strings.Contains(csvText, "opening_balance") || !strings.Contains(csvText, "BTC") {
		t.Fatalf("csv export missing expected data: %s", csvText)
	}
	xml := ExportTaxLotSpreadsheetML(report)
	if !strings.Contains(xml, "Workbook") || !strings.Contains(xml, "tax_lots") {
		t.Fatalf("xml export missing workbook markers: %s", xml)
	}
}
