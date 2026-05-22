package knowledgegraph

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLayer77ProtectedBaselineCIGateStepSummaryAndOverrideTemplate(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: bundle.RegressionFixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-summary", Name: "Protected Summary", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	report := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20, WebUIBaseURL: "https://agent.example"})
	if report.Passed || len(report.Blockers) == 0 {
		t.Fatalf("expected a blocking report for summary test: %#v", report)
	}

	summary, err := EncodeSourceFactReviewProtectedBaselineCIGateReport(report, SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary)
	if err != nil {
		t.Fatalf("summary encode failed: %v", err)
	}
	body := string(summary.Data)
	for _, want := range []string{"# KG protected baseline gate", "## Blocker groups", "WebUI drilldown", "https://agent.example/manax/knowledge?", "kg_drill_task=", "Copy-paste accepted-drift override file", "accepted_drifts"} {
		if !strings.Contains(body, want) {
			t.Fatalf("summary is missing %q:\n%s", want, body)
		}
	}

	template, err := EncodeSourceFactReviewProtectedBaselineCIGateReport(report, SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate)
	if err != nil {
		t.Fatalf("override template encode failed: %v", err)
	}
	var override SourceFactReviewProtectedBaselineCIGateOverride
	if err := json.Unmarshal(template.Data, &override); err != nil {
		t.Fatalf("override template is not JSON: %v\n%s", err, string(template.Data))
	}
	if override.BaselineID != report.Baseline.ID || len(override.AcceptedDrifts) != len(report.Blockers) || override.AcceptedDrifts[0].Reason == "" {
		t.Fatalf("unexpected override template: %#v", override)
	}
}

func TestLayer77ProtectedBaselineCIGateDeepLinkNormalization(t *testing.T) {
	blocker := SourceFactReviewProtectedBaselineCIGateBlocker{TaskID: "task 1", RecordID: "record/1", FactPath: "ontology_claims[0]"}
	link := sourceFactReviewProtectedBaselineCIGateDeepLink("agent.example/", blocker)
	if !strings.HasPrefix(link, "https://agent.example/manax/knowledge?") || !strings.Contains(link, "kg_panel=source-fact-review-drilldown") || !strings.Contains(link, "kg_drill_task=task+1") {
		t.Fatalf("unexpected deep link: %s", link)
	}
	if got := normalizeSourceFactReviewProtectedBaselineCIGateExportFormat("markdown"); got != SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary {
		t.Fatalf("markdown alias normalized to %q", got)
	}
	if got := normalizeSourceFactReviewProtectedBaselineCIGateExportFormat("override"); got != SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate {
		t.Fatalf("override alias normalized to %q", got)
	}
}
