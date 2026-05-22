package knowledgegraph

import (
	"strings"
	"testing"
	"time"
)

func TestLayer73ProtectedBaselineDeletionAndPromotionGuards(t *testing.T) {
	now := time.Now().UTC()
	workspace := newWorkspace()
	workspace.SourceFactReviewReplayBaselines = []SourceFactReviewReplayBaseline{
		{ID: "protected-1", Name: "Protected", Status: SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour), InitialReplay: SourceFactReviewAuditReplayReport{Stable: 2, CheckedFixtures: 2}},
		{ID: "candidate-1", Name: "Candidate", Status: SourceFactReviewReplayBaselineStatusCandidate, CreatedAt: now, UpdatedAt: now, InitialReplay: SourceFactReviewAuditReplayReport{Stable: 1, Drifted: 1, CheckedFixtures: 2}},
	}
	store, err := NewStore(t.TempDir()+"/graph.json", 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.ImportSnapshot(mustMarshalWorkspace(t, workspace), SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	_, err = store.UpdateSourceFactReviewReplayBaselinePolicy(SourceFactReviewReplayBaselinePolicyUpdateRequest{BaselineID: "candidate-1", Status: SourceFactReviewReplayBaselineStatusProtected, ProtectedBaselineID: "protected-1", Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err == nil || !strings.Contains(err.Error(), "regresses") {
		t.Fatalf("expected protected promotion regression guard, got %v", err)
	}
	_, err = store.DeleteSourceFactReviewReplayBaseline(SourceFactReviewReplayBaselineDeleteRequest{BaselineID: "protected-1", Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err == nil || !strings.Contains(err.Error(), "protected baseline deletion") {
		t.Fatalf("expected protected deletion guard, got %v", err)
	}
	deleted, err := store.DeleteSourceFactReviewReplayBaseline(SourceFactReviewReplayBaselineDeleteRequest{BaselineID: "protected-1", Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase, AllowProtectedDeletion: true})
	if err != nil || !deleted {
		t.Fatalf("expected explicit protected deletion override to work: deleted=%v err=%v", deleted, err)
	}
}

func TestLayer73RetentionPolicyPrunesOnlyNonProtectedBaselines(t *testing.T) {
	now := time.Now().UTC()
	workspace := newWorkspace()
	workspace.SourceFactReviewReplayBaselines = []SourceFactReviewReplayBaseline{
		{ID: "protected-1", Name: "Protected", Status: SourceFactReviewReplayBaselineStatusProtected, Tags: []string{"main"}, CreatedAt: now.Add(-4 * time.Hour), UpdatedAt: now.Add(-4 * time.Hour)},
		{ID: "candidate-new", Name: "Candidate New", Status: SourceFactReviewReplayBaselineStatusCandidate, Tags: []string{"main"}, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
		{ID: "candidate-old", Name: "Candidate Old", Status: SourceFactReviewReplayBaselineStatusCandidate, Tags: []string{"main"}, CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)},
		{ID: "archived-old", Name: "Archived Old", Status: SourceFactReviewReplayBaselineStatusArchived, Tags: []string{"history"}, CreatedAt: now.Add(-3 * time.Hour), UpdatedAt: now.Add(-3 * time.Hour)},
	}
	report, retained := BuildSourceFactReviewReplayBaselineRetentionReport(workspace, SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: 1, MaxArchived: 0, MaxPerTag: 2, DryRun: true})
	if len(report.DeletedBaselineIDs) != 1 || report.DeletedBaselineIDs[0] != "candidate-old" {
		t.Fatalf("expected only old candidate selected for deletion: %#v", report.DeletedBaselineIDs)
	}
	if len(retained) != 3 || report.ByStatus[SourceFactReviewReplayBaselineStatusProtected] != 1 {
		t.Fatalf("expected protected baseline retained: retained=%d report=%#v", len(retained), report)
	}
	csvExport, err := EncodeSourceFactReviewReplayBaselineRetentionReport(report, SourceFactReviewReplayBaselinePolicyExportFormatCSV)
	if err != nil || !strings.Contains(string(csvExport.Data), "candidate-old") || !strings.Contains(string(csvExport.Data), "deleted_by_retention") {
		t.Fatalf("expected CSV retention export: err=%v body=%s", err, string(csvExport.Data))
	}
}

func TestLayer73StoreRetentionRequiresConfirmationForMutation(t *testing.T) {
	now := time.Now().UTC()
	workspace := newWorkspace()
	workspace.SourceFactReviewReplayBaselines = []SourceFactReviewReplayBaseline{
		{ID: "candidate-new", Name: "Candidate New", Status: SourceFactReviewReplayBaselineStatusCandidate, CreatedAt: now, UpdatedAt: now},
		{ID: "candidate-old", Name: "Candidate Old", Status: SourceFactReviewReplayBaselineStatusCandidate, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
	}
	store, err := NewStore(t.TempDir()+"/graph.json", 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.ImportSnapshot(mustMarshalWorkspace(t, workspace), SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	_, err = store.EnforceSourceFactReviewReplayBaselineRetention(SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: 1})
	if err == nil || !strings.Contains(err.Error(), "APPLY") {
		t.Fatalf("expected retention confirmation error, got %v", err)
	}
	report, err := store.EnforceSourceFactReviewReplayBaselineRetention(SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: 1, Confirmed: true, ConfirmationPhrase: SourceFactReviewBaselineConfirmationPhrase})
	if err != nil || len(report.DeletedBaselineIDs) != 1 {
		t.Fatalf("expected retention mutation: report=%#v err=%v", report, err)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.SourceFactReviewReplayBaselines) != 1 || snapshot.SourceFactReviewReplayBaselines[0].ID != "candidate-new" {
		t.Fatalf("expected only newest candidate retained: %#v", snapshot.SourceFactReviewReplayBaselines)
	}
}
