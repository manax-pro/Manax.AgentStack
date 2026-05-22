package knowledgegraph

import (
	"strings"
	"testing"
	"time"
)

func TestLayer74ProtectedBaselineCIGatePassesAndFails(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("baseline replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-1", Name: "Protected KG", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}

	stable := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if !stable.Passed || stable.Outcome != SourceFactProtectedBaselineCIGateOutcomePassed || stable.ReportHash == "" {
		t.Fatalf("expected passing CI gate: %#v", stable)
	}

	driftedReplay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: baseline.Fixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	failed := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, driftedReplay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if failed.Passed || failed.Outcome != SourceFactProtectedBaselineCIGateOutcomeFailed || len(failed.Blockers) != 1 || failed.Blockers[0].Outcome != SourceFactAuditReplayOutcomeMissingTask {
		t.Fatalf("expected missing-task blocker: %#v", failed)
	}
	encoded, err := EncodeSourceFactReviewProtectedBaselineCIGateReport(failed, SourceFactProtectedBaselineCIGateExportFormatCSV)
	if err != nil || !strings.Contains(string(encoded.Data), "replay_outcome") {
		t.Fatalf("expected CSV CI gate export: err=%v body=%s", err, string(encoded.Data))
	}
}

func TestLayer74ProtectedBaselineCIGateHonorsOverridesAndRequiresProtected(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("baseline replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "protected-1", Name: "Protected KG", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	driftedReplay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: baseline.Fixtures, Limit: 20})
	if err != nil {
		t.Fatalf("drifted replay failed: %v", err)
	}
	override := SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: baseline.ID, AcceptedDrifts: []SourceFactReviewProtectedBaselineCIGateOverrideEntry{{TaskID: baseline.Fixtures[0].TaskID, Outcome: SourceFactAuditReplayOutcomeMissingTask, Reason: "accepted fixture removal in migration"}}}
	passed := BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, BuildSourceFactReviewReplayBaselineComparison(baseline, driftedReplay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20, Override: override})
	if !passed.Passed || len(passed.AllowedOverrides) != 1 || len(passed.Blockers) != 0 {
		t.Fatalf("expected override-accepted CI gate: %#v", passed)
	}

	candidate := baseline
	candidate.Status = SourceFactReviewReplayBaselineStatusCandidate
	blocked := BuildSourceFactReviewProtectedBaselineCIGateReport(candidate, BuildSourceFactReviewReplayBaselineComparison(candidate, replay), SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if blocked.Passed || len(blocked.Blockers) == 0 || blocked.Blockers[0].Outcome != "baseline_not_protected" {
		t.Fatalf("expected non-protected baseline to block CI: %#v", blocked)
	}
}

func TestLayer74StoreSelectsNewestProtectedBaseline(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("baseline replay failed: %v", err)
	}
	older := SourceFactReviewReplayBaseline{ID: "older", Name: "Older", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour), Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}
	newer := older
	newer.ID = "newer"
	newer.Name = "Newer"
	newer.UpdatedAt = now
	graph.SourceFactReviewReplayBaselines = []SourceFactReviewReplayBaseline{older, newer}
	store, err := NewStore(t.TempDir()+"/graph.json", 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.ImportSnapshot(mustMarshalWorkspace(t, graph), SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	report, err := store.SourceFactReviewProtectedBaselineCIGate(source, SourceFactReviewProtectedBaselineCIGateRequest{Limit: 20})
	if err != nil || !report.Passed || report.Baseline.ID != "newer" {
		t.Fatalf("expected newest protected baseline selected, report=%#v err=%v", report, err)
	}
}
