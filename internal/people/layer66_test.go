package people

import (
	"path/filepath"
	"testing"
)

func TestLayer66SourceFactEditAppliesAndRequiresConfirmation(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, Profession: "graph engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	if err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	_, err = store.ApplySourceFactEdit(SourceFactEditRequest{RecordID: stored.ID, FactPath: "profession", Action: SourceFactEditActionEdit, NewValue: "knowledge graph engineer"})
	if err == nil {
		t.Fatal("expected confirmation error")
	}
	result, err := store.ApplySourceFactEdit(SourceFactEditRequest{RecordID: stored.ID, FactPath: "profession", Action: SourceFactEditActionEdit, NewValue: "knowledge graph engineer", ExpectedPreviousValue: "graph engineer", Confirmed: true, ConfirmationPhrase: SourceFactEditConfirmationPhrase})
	if err != nil {
		t.Fatalf("ApplySourceFactEdit failed: %v", err)
	}
	if !result.Allowed || !result.Changed || result.AfterRecord.Profession != "knowledge graph engineer" || result.BeforeFact.Value != "graph engineer" {
		t.Fatalf("unexpected edit result: %#v", result)
	}
	if result.AfterRecord.VerificationStatus != DefaultVerificationStatus || len(result.AfterRecord.VerificationHistory) == 0 {
		t.Fatalf("expected review history after handoff edit: %#v", result.AfterRecord)
	}
}

func TestLayer66SourceFactEditRejectsStaleAndSecretValues(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, Profession: "graph engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	if err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	if _, err := store.ApplySourceFactEdit(SourceFactEditRequest{RecordID: stored.ID, FactPath: "profession", Action: SourceFactEditActionEdit, NewValue: "new", ExpectedPreviousValue: "old", Confirmed: true, ConfirmationPhrase: SourceFactEditConfirmationPhrase}); err == nil {
		t.Fatal("expected stale previous value error")
	}
	if _, err := store.ApplySourceFactEdit(SourceFactEditRequest{RecordID: stored.ID, FactPath: "profession", Action: SourceFactEditActionEdit, NewValue: "api_secret abc", Confirmed: true, ConfirmationPhrase: SourceFactEditConfirmationPhrase}); err == nil {
		t.Fatal("expected secret-like payload error")
	}
}
