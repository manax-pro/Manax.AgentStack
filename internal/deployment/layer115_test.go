package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

func TestLayer115OperatorReliabilityReportExposesNewGates(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	cryptoWorkspace := cryptoops.Workspace{Version: cryptoops.CurrentWorkspaceVersion}
	mediaWorkspace := media.Workspace{}
	voice := media.VoiceReadiness{}
	readiness := BuildReadinessReport(cryptoWorkspace, comms.Workspace{}, mediaWorkspace, voice, now)
	report := BuildOperatorReliabilityReport(readiness, cryptoWorkspace, comms.Workspace{}, mediaWorkspace, voice, now)
	if report.Layer != "layer115_operator_reliability" {
		t.Fatalf("unexpected layer: %s", report.Layer)
	}
	if len(report.VersionedProviderSchemas.Rows) == 0 || len(report.MockReplayTranscripts.Rows) == 0 || len(report.ProviderTermsRegionPacks.Rows) == 0 {
		t.Fatalf("expected schema, replay, and terms rows: %+v", report.Summary)
	}
	if report.SignedEvidencePackImportGate.Route != "/manax/api/deployment/evidence-pack-import-gate" {
		t.Fatalf("unexpected import gate route: %s", report.SignedEvidencePackImportGate.Route)
	}
	markdown := ExportOperatorReliabilityMarkdown(report)
	for _, want := range []string{"Versioned provider schemas", "Mock replay transcripts", "Signed evidence-pack import gate", "Provider terms/region packs"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}
}
