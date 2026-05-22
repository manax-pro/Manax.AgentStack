package people

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer51ClaimDiffExplainsEditedValueBeforeApply(t *testing.T) {
	now := time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	before := OntologyClaim{Domain: OntologyClaimDomainCommunication, Field: "preferred_channel", Value: "telegram", Confidence: 0.62, Weight: 0.62, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "personal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	after := before
	after.Value = "email"
	after.VerificationStatus = VerifiedStatus
	diff := BuildOntologyClaimDiff(before, after)
	if len(diff) < 2 {
		t.Fatalf("expected value and verification-status diffs, got %#v", diff)
	}
	foundValue := false
	foundStatus := false
	for _, item := range diff {
		if item.Field == "value" && item.Before == "telegram" && item.After == "email" && item.Severity == "review" {
			foundValue = true
		}
		if item.Field == "verification_status" && item.After == VerifiedStatus {
			foundStatus = true
		}
	}
	if !foundValue || !foundStatus {
		t.Fatalf("missing expected diff fields: %#v", diff)
	}
	if len(SummarizeOntologyClaimDiff(diff)) != len(diff) {
		t.Fatalf("summary length mismatch for diff: %#v", diff)
	}
}

func TestLayer51BulkPreviewCarriesFieldLevelDiff(t *testing.T) {
	now := time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	claim := OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.8, Weight: 0.8, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus, OntologyClaims: []OntologyClaim{claim}, Confidence: 0.8}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	key := OntologyClaimKey(claim)
	report, err := store.BulkReviewOntologyClaims(OntologyClaimBulkReviewRequest{SelectionMode: OntologyClaimBulkSelectionExplicit, DryRun: true, MaxItems: 5, Decisions: []OntologyClaimReviewDecision{{RecordID: "alice", ClaimKey: key, Action: OntologyClaimReviewActionEdit, Replacement: &OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Rust", Confidence: 0.9, Weight: 0.9, Source: OntologyClaimSourceManual, VerificationStatus: VerifiedStatus, Sensitivity: "normal"}}}})
	if err != nil {
		t.Fatalf("BulkReviewOntologyClaims failed: %v", err)
	}
	if report.PlannedActions != 1 || len(report.Items) != 1 || len(report.Items[0].Diff) == 0 {
		t.Fatalf("expected one preview row with diff, got %#v", report)
	}
	if report.Items[0].After.Value != "Rust" {
		t.Fatalf("expected replacement value in preview: %#v", report.Items[0])
	}
}
