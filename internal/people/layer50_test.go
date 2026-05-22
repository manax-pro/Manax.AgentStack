package people

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer50BulkReviewPreviewAndApply(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	claim := OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.8, Weight: 0.8, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	workspace := Workspace{Version: CurrentPeopleWorkspaceVersion, Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus, OntologyClaims: []OntologyClaim{claim}, Confidence: 0.7}}}
	preview := BuildOntologyClaimBulkReviewPreview(workspace, OntologyClaimBulkReviewRequest{SelectionMode: OntologyClaimBulkSelectionQueue, DefaultAction: OntologyClaimReviewActionApprove, PromoteToStructuredFields: true, DryRun: true, MaxItems: 10})
	if preview.PlannedActions != 1 || preview.FailedActions != 0 || !preview.DryRun {
		t.Fatalf("unexpected preview: %#v", preview)
	}
	if preview.Items[0].After.VerificationStatus != VerifiedStatus {
		t.Fatalf("expected verified preview claim, got %#v", preview.Items[0].After)
	}

	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(workspace.Records[0]); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	report, err := store.BulkReviewOntologyClaims(OntologyClaimBulkReviewRequest{SelectionMode: OntologyClaimBulkSelectionQueue, DefaultAction: OntologyClaimReviewActionApprove, PromoteToStructuredFields: true, MaxItems: 10, Actor: "unit_test"})
	if err != nil {
		t.Fatalf("BulkReviewOntologyClaims failed: %v", err)
	}
	if report.AppliedActions != 1 || report.FailedActions != 0 || report.DryRun {
		t.Fatalf("unexpected apply report: %#v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if got := snapshot.Records[0].OntologyClaims[0].VerificationStatus; got != VerifiedStatus {
		t.Fatalf("expected persisted verified claim, got %q", got)
	}
	if !hasFacet(snapshot.Records[0], "skill", "Go") {
		t.Fatalf("expected approved skill claim promotion: %#v", snapshot.Records[0].OntologyFacets)
	}
}
