package knowledgegraph

import "testing"

func TestLayer50BackendContingencyReportKeepsEmbeddedJSONFallback(t *testing.T) {
	report := BuildBackendContingencyReport(BackendContingencyInput{ConfiguredEngine: "kuzu_cli", KuzuExecutable: "definitely-not-installed-kuzu-unit-test", NodeCount: 100, EdgeCount: 500})
	if report.RecommendedEngine == "" || len(report.Candidates) < 3 || len(report.MigrationPlan) == 0 {
		t.Fatalf("unexpected backend report: %#v", report)
	}
	foundEmbedded := false
	foundKuzu := false
	for _, candidate := range report.Candidates {
		if candidate.Engine == "embedded_json" {
			foundEmbedded = true
		}
		if candidate.Engine == "kuzu_cli" {
			foundKuzu = true
			if candidate.Status != GraphBackendStatusNeedsSetup && candidate.Status != GraphBackendStatusRecommended {
				t.Fatalf("expected kuzu setup status, got %#v", candidate)
			}
		}
	}
	if !foundEmbedded || !foundKuzu {
		t.Fatalf("expected embedded and kuzu candidates: %#v", report.Candidates)
	}
}
