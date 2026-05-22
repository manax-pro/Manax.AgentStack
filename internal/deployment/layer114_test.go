package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// TestBuildOperatorConformanceReportCoversLayer114Surfaces verifies that layer114 exposes fixture lint, mock scenarios, signature bridge, and activation links.
func TestBuildOperatorConformanceReportCoversLayer114Surfaces(t *testing.T) {
	now := time.Unix(123, 0).UTC()
	cryptoWorkspace := cryptoops.Workspace{SymbolMetadata: []cryptoops.SymbolMetadataRecord{{Provider: "binance", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", PriceDecimals: 2, QuantityDecimals: 6, MinNotional: "10", MakerFeeBps: 10, TakerFeeBps: 10, Status: "active"}}, ProviderRecordedFixtures: []cryptoops.ProviderRecordedFixtureRecord{{ID: "fx1", Provider: "binance", OperationKind: cryptoops.LiveOperationExchangeOrder, FixtureSetID: "set1", Status: "active", RequestPreview: `{"symbol":"BTCUSDT","side":"BUY","type":"MARKET","quantity":"0.01"}`, ResponsePreview: `{"orderId":123,"status":"FILLED"}`}}}
	readiness := BuildReadinessReport(cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	report := BuildOperatorConformanceReport(readiness, cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	if report.Layer != "layer114_operator_conformance" {
		t.Fatalf("unexpected layer: %s", report.Layer)
	}
	if len(report.FixtureSchemaLint.Rows) == 0 || len(report.ProviderMockScenarios.Rows) == 0 || report.SignatureVerifierBridge.Route == "" || len(report.ExchangeActivationDrilldown) == 0 {
		t.Fatalf("conformance report is missing major sections: %+v", report.Summary)
	}
	markdown := ExportOperatorConformanceMarkdown(report)
	for _, want := range []string{"Provider fixture schema lint", "Provider mock scenarios", "Signature verifier bridge", "Exchange activation drill-down"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}
}
