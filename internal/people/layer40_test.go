package people

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer40RetentionBulkReviewMarkReviewedResetsDueQueue(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	old := time.Now().UTC().Add(-120 * 24 * time.Hour)
	record := PersonRecord{DisplayName: "Alice Smith", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, CreatedAt: old, UpdatedAt: old, PrivacyPolicy: PrivacyPolicy{FieldRetention: map[string]string{"preferences": "review_now"}}, Preferences: []Preference{{Topic: "music", Value: "jazz"}}}
	if _, err := store.Upsert(record); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	before, err := store.RetentionCalendar(time.Now().UTC())
	if err != nil {
		t.Fatalf("RetentionCalendar failed: %v", err)
	}
	if before.DueNow == 0 {
		t.Fatalf("expected due retention item before review: %#v", before)
	}
	result, err := store.ApplyRetentionBulkReviewDecision(RetentionBulkReviewDecision{Action: RetentionReviewDecisionMarkReviewed, Fields: []string{"preferences"}, DueOnly: true}, "test", "reviewed")
	if err != nil {
		t.Fatalf("ApplyRetentionBulkReviewDecision failed: %v", err)
	}
	if result.ChangedRecords != 1 || result.ReviewedItems == 0 || len(result.Workspace.Records[0].Preferences) != 1 {
		t.Fatalf("unexpected review result: %#v", result)
	}
	after, err := store.RetentionCalendar(time.Now().UTC())
	if err != nil {
		t.Fatalf("RetentionCalendar failed: %v", err)
	}
	if after.DueNow != 0 {
		t.Fatalf("expected due queue to be reset after review: %#v", after)
	}
}

func TestLayer40RetentionBulkReviewEraseDueField(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	old := time.Now().UTC().Add(-120 * 24 * time.Hour)
	record := PersonRecord{DisplayName: "Bob Smith", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, CreatedAt: old, UpdatedAt: old, PrivacyPolicy: PrivacyPolicy{FieldRetention: map[string]string{"contacts": "erase_now"}}, Contacts: []ContactPoint{{Kind: "email", Value: "bob@example.invalid"}}}
	if _, err := store.Upsert(record); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	result, err := store.ApplyRetentionBulkReviewDecision(RetentionBulkReviewDecision{Action: RetentionReviewDecisionEraseDue, Fields: []string{"contacts"}, DueOnly: true}, "test", "erase due contact")
	if err != nil {
		t.Fatalf("ApplyRetentionBulkReviewDecision failed: %v", err)
	}
	if result.ErasedFields != 1 || len(result.Workspace.Records[0].Contacts) != 0 {
		t.Fatalf("expected contact field erasure, got %#v", result)
	}
}
