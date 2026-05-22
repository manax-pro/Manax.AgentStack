package knowledgegraph

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLayer78OverrideReviewRejectsTODOAndAcceptsReviewedOverride(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: bundle.RegressionFixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-override", Name: "Protected Override", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	gate := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if len(gate.Blockers) != 1 {
		t.Fatalf("expected one blocker: %#v", gate)
	}
	blocker := gate.Blockers[0]
	bad := BuildSourceFactReviewProtectedBaselineOverrideReviewReport(gate, SourceFactReviewProtectedBaselineOverrideReviewRequest{Override: SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: baseline.ID, Reason: "TODO: explain why", AcceptedDrifts: []SourceFactReviewProtectedBaselineCIGateOverrideEntry{{TaskID: blocker.TaskID, Outcome: blocker.Outcome, RowHash: blocker.RowHash, Reason: "TODO: explain the accepted drift"}}}, Limit: 20})
	if bad.Valid || bad.Outcome != SourceFactProtectedBaselineOverrideReviewOutcomeInvalid || !strings.Contains(strings.Join(bad.Findings, " "), "TODO") {
		t.Fatalf("expected TODO override rejected: %#v", bad)
	}
	if _, err := EncodeSourceFactReviewProtectedBaselineOverrideReviewReport(bad, SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride); err == nil {
		t.Fatal("expected reviewed override export to reject invalid review")
	}
	goodReason := "Manual review confirmed this baseline drift is expected after deleting the obsolete task fixture."
	good := BuildSourceFactReviewProtectedBaselineOverrideReviewReport(gate, SourceFactReviewProtectedBaselineOverrideReviewRequest{Override: SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: baseline.ID, Reason: goodReason, AcceptedDrifts: []SourceFactReviewProtectedBaselineCIGateOverrideEntry{{TaskID: blocker.TaskID, Outcome: blocker.Outcome, RowHash: blocker.RowHash, Reason: goodReason}}}, Limit: 20})
	if !good.Valid || len(good.Entries) != 1 || !good.Entries[0].Valid || len(good.ReviewedOverride.AcceptedDrifts) != 1 {
		t.Fatalf("expected reviewed override accepted: %#v", good)
	}
	encoded, err := EncodeSourceFactReviewProtectedBaselineOverrideReviewReport(good, SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride)
	if err != nil || !strings.Contains(string(encoded.Data), "review_report_hash") {
		t.Fatalf("expected reviewed override JSON: err=%v body=%s", err, string(encoded.Data))
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded.Data, &payload); err != nil || payload["baseline_id"] != baseline.ID {
		t.Fatalf("invalid reviewed override payload: %#v err=%v", payload, err)
	}
}

func TestLayer78OverrideReviewRejectsStaleAndOverbroadEntries(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: bundle.RegressionFixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-override", Name: "Protected Override", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	gate := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	reason := "Manual review accepted this exact drift because the obsolete fixture was intentionally removed."
	report := BuildSourceFactReviewProtectedBaselineOverrideReviewReport(gate, SourceFactReviewProtectedBaselineOverrideReviewRequest{Override: SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: baseline.ID, Reason: reason, AcceptedDrifts: []SourceFactReviewProtectedBaselineCIGateOverrideEntry{{TaskID: gate.Blockers[0].TaskID, Outcome: gate.Blockers[0].Outcome, Reason: reason}, {TaskID: "missing-task", Outcome: SourceFactAuditReplayOutcomeMissingTask, RowHash: "missing-row", Reason: reason}}}, Limit: 20})
	if report.Valid || len(report.Entries) != 2 {
		t.Fatalf("expected invalid stale/overbroad override report: %#v", report)
	}
	body, err := EncodeSourceFactReviewProtectedBaselineOverrideReviewReport(report, SourceFactProtectedBaselineOverrideReviewFormatCSV)
	if err != nil || !strings.Contains(string(body.Data), "matched") {
		t.Fatalf("expected CSV review export: err=%v body=%s", err, string(body.Data))
	}
}
