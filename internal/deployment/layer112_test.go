package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
)

// TestLayer112OperatorEvidenceCockpitIncludesCoreReports verifies that the consolidated report exposes all layer112 evidence sections.
func TestLayer112OperatorEvidenceCockpitIncludesCoreReports(t *testing.T) {
	report := BuildOperatorEvidenceCockpitReport(cryptoops.Workspace{}, comms.Workspace{}, time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer112_operator_evidence_cockpit" {
		t.Fatalf("unexpected layer: %s", report.Layer)
	}
	if len(report.ProviderFixturePacks.Rows) == 0 || len(report.DisabledStateReasons.Rows) == 0 || len(report.StrategyEvidenceDrilldown.Rows) == 0 {
		t.Fatalf("expected fixture, disabled-state, and strategy sections: %#v", report.Summary)
	}
	markdown := ExportOperatorEvidenceCockpitMarkdown(report)
	for _, want := range []string{"Provider fixture packs", "Forensic auto-trading ledger", "Disabled-state reasons", "Strategy evidence drill-down", "Prohibited shortcuts"} {
		if !strings.Contains(markdown, want) {
			t.Fatalf("markdown missing %q", want)
		}
	}
}
