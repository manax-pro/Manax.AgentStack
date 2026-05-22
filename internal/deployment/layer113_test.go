package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// TestBuildOperatorEvidenceMaturityReportCoversLayer113Surfaces verifies that the report exposes all newly added maturity sections.
func TestBuildOperatorEvidenceMaturityReportCoversLayer113Surfaces(t *testing.T) {
	now := time.Unix(123, 0).UTC()
	cryptoWorkspace := cryptoops.Workspace{SymbolMetadata: []cryptoops.SymbolMetadataRecord{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinNotional: "10", MakerFeeBps: 10, TakerFeeBps: 10, Status: "active"}}}
	commsWorkspace := comms.Workspace{Messages: []comms.MessageRecord{{ID: "m1", CreatedAt: now, Channel: comms.ChannelTelegram, Direction: "inbound", Operation: comms.OperationTelegramReadPublic, ConversationID: "tg1", Counterparty: "@channel", BodyPreview: "public update"}}}
	readiness := BuildReadinessReport(cryptoWorkspace, commsWorkspace, media.Workspace{}, media.VoiceReadiness{}, now)
	report := BuildOperatorEvidenceMaturityReport(readiness, cryptoWorkspace, commsWorkspace, media.Workspace{}, media.VoiceReadiness{}, now)
	if report.Layer != "layer113_operator_evidence_maturity" {
		t.Fatalf("unexpected layer: %s", report.Layer)
	}
	if report.FixtureUploadWizard.Route == "" || len(report.ProviderMockServers.Profiles) == 0 || len(report.EvidencePack.Entries) == 0 || len(report.ReportDiff) == 0 {
		t.Fatalf("maturity report is missing major sections: %+v", report.Summary)
	}
	markdown := ExportOperatorEvidenceMaturityMarkdown(report)
	for _, want := range []string{"Provider mock servers", "Evidence pack", "Communication privacy preview", "Exchange execution registry", "Report diff"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}
}
