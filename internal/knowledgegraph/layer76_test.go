package knowledgegraph

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLayer76ProtectedBaselineCIGateSARIFAndAnnotations(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: bundle.RegressionFixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-sarif", Name: "Protected SARIF", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	report := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if report.Passed || len(report.Blockers) == 0 {
		t.Fatalf("expected a blocking report for SARIF test: %#v", report)
	}

	sarif, err := EncodeSourceFactReviewProtectedBaselineCIGateReport(report, SourceFactProtectedBaselineCIGateExportFormatSARIF)
	if err != nil {
		t.Fatalf("SARIF encode failed: %v", err)
	}
	if sarif.Format != SourceFactProtectedBaselineCIGateExportFormatSARIF || sarif.FileExtension != "sarif" || !strings.Contains(sarif.MIMEType, "sarif") {
		t.Fatalf("unexpected SARIF metadata: %#v", sarif)
	}
	var document map[string]any
	if err := json.Unmarshal(sarif.Data, &document); err != nil {
		t.Fatalf("SARIF is not JSON: %v\n%s", err, string(sarif.Data))
	}
	if document["version"] != "2.1.0" || !strings.Contains(string(sarif.Data), "manax.kg.baseline.missing-task") || !strings.Contains(string(sarif.Data), "docs/kg-protected-baseline-gate.md") {
		t.Fatalf("SARIF is missing expected markers: %s", string(sarif.Data))
	}

	annotations, err := EncodeSourceFactReviewProtectedBaselineCIGateReport(report, SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations)
	if err != nil {
		t.Fatalf("annotation encode failed: %v", err)
	}
	body := string(annotations.Data)
	if !strings.Contains(body, "::error file=docs/kg-protected-baseline-gate.md") || !strings.Contains(body, "KG baseline drift") || strings.Contains(body, "\n::error file=docs/kg-protected-baseline-gate.md,line=1,title=KG baseline drift: ") {
		t.Fatalf("unexpected annotation body: %s", body)
	}
}

func TestLayer76ProtectedBaselineCIGateAnnotationEscaping(t *testing.T) {
	text := string(encodeSourceFactReviewProtectedBaselineCIGateGitHubAnnotations(SourceFactReviewProtectedBaselineCIGateReport{Outcome: SourceFactProtectedBaselineCIGateOutcomeFailed, Baseline: SourceFactReviewReplayBaselineSummary{ID: "base"}, ReportHash: "hash", Blockers: []SourceFactReviewProtectedBaselineCIGateBlocker{{TaskID: "task-1", RecordID: "record-1", FactPath: "notes", Outcome: SourceFactAuditReplayOutcomeDrifted, Severity: "high", Message: "line one\nline two: 100%"}}}))
	if strings.Contains(text, "line one\nline two") || !strings.Contains(text, "%0A") || !strings.Contains(text, "%25") || !strings.Contains(text, "%3A") {
		t.Fatalf("annotation escaping is unsafe: %q", text)
	}
}
