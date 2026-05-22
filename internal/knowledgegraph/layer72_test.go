package knowledgegraph

import (
	"strings"
	"testing"
	"time"
)

func TestLayer72ReplayBaselineRegistrySavesComparesAndExports(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	baseline := SourceFactReviewReplayBaseline{Name: "accepted-review-baseline", CreatedAt: now, UpdatedAt: now, Actor: "test", Note: "baseline", Filters: SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20}).Manifest}
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	baseline.ID = "baseline-1"
	baseline.Fixtures = bundle.RegressionFixtures
	replay, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("BuildSourceFactReviewAuditReplayReport failed: %v", err)
	}
	baseline.InitialReplay = replay

	comparison := BuildSourceFactReviewReplayBaselineComparison(baseline, replay)
	if comparison.Outcome != "stable" || comparison.Delta.StableDelta != 0 || len(comparison.Items) != 1 {
		t.Fatalf("expected stable comparison: %#v", comparison)
	}
	jsonExport, err := EncodeSourceFactReviewReplayBaselineComparisonExport(comparison, SourceFactReviewBaselineExportFormatJSON)
	if err != nil || !strings.Contains(string(jsonExport.Data), "accepted-review-baseline") {
		t.Fatalf("expected JSON baseline export: err=%v body=%s", err, string(jsonExport.Data))
	}
	csvExport, err := EncodeSourceFactReviewReplayBaselineComparisonExport(comparison, SourceFactReviewBaselineExportFormatCSV)
	if err != nil || !strings.Contains(string(csvExport.Data), "comparison_outcome") {
		t.Fatalf("expected CSV baseline export: err=%v body=%s", err, string(csvExport.Data))
	}
}

func TestLayer72ReplayBaselineComparisonDetectsRegression(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	baselineReplay, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("baseline replay failed: %v", err)
	}
	baseline := SourceFactReviewReplayBaseline{ID: "baseline-1", Name: "stable baseline", CreatedAt: now, UpdatedAt: now, Fixtures: bundle.RegressionFixtures, BundleManifest: bundle.Manifest, InitialReplay: baselineReplay}

	currentReplay, err := BuildSourceFactReviewAuditReplayReport(BuildFromPeople(source, 100, 100), source, SourceFactReviewAuditReplayRequest{RegressionFixtures: baseline.Fixtures, Limit: 20})
	if err != nil {
		t.Fatalf("current replay failed: %v", err)
	}
	comparison := BuildSourceFactReviewReplayBaselineComparison(baseline, currentReplay)
	if comparison.Outcome != "regressed" || comparison.Delta.MissingTaskDelta <= 0 {
		t.Fatalf("expected baseline regression from missing task: %#v", comparison)
	}
}

func TestLayer72StoreBaselineLifecycleRequiresConfirmation(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	store, err := NewStore(t.TempDir()+"/graph.json", 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.ImportSnapshot(mustMarshalWorkspace(t, layer71GraphWithTask(source, now)), SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	_, err = store.SaveSourceFactReviewReplayBaseline(source, SourceFactReviewReplayBaselineSaveRequest{Name: "baseline", Limit: 20})
	if err == nil || !strings.Contains(err.Error(), "APPLY") {
		t.Fatalf("expected confirmation error, got %v", err)
	}
	baseline, err := store.SaveSourceFactReviewReplayBaseline(source, SourceFactReviewReplayBaselineSaveRequest{Name: "baseline", Limit: 20, Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err != nil || baseline.ID == "" || len(baseline.Fixtures) != 1 {
		t.Fatalf("SaveSourceFactReviewReplayBaseline failed baseline=%#v err=%v", baseline, err)
	}
	comparison, err := store.CompareSourceFactReviewReplayBaseline(source, SourceFactReviewReplayBaselineCompareRequest{BaselineID: baseline.ID, SaveTimeline: true, Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err != nil || comparison.Outcome != "stable" || len(comparison.Timeline) != 1 {
		t.Fatalf("CompareSourceFactReviewReplayBaseline failed comparison=%#v err=%v", comparison, err)
	}
	deleted, err := store.DeleteSourceFactReviewReplayBaseline(SourceFactReviewReplayBaselineDeleteRequest{BaselineID: baseline.ID, Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err != nil || !deleted {
		t.Fatalf("DeleteSourceFactReviewReplayBaseline failed deleted=%v err=%v", deleted, err)
	}
}

func mustMarshalWorkspace(t *testing.T, workspace Workspace) []byte {
	t.Helper()
	export, err := ExportWorkspace(workspace, SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ExportWorkspace failed: %v", err)
	}
	return export.Data
}
