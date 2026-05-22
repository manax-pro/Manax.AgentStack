package people

import (
	"path/filepath"
	"testing"
)

func TestObserveTextExtractsReviewPendingPersonData(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.ObserveText("req-1", "/manax/chat", `Name: Ivan Petrov
email: ivan.petrov@example.com
birthday Ivan Petrov: 1990-02-03
profession: software engineer`)
	if err != nil {
		t.Fatalf("ObserveText failed: %v", err)
	}
	if len(stored) == 0 {
		t.Fatalf("expected at least one extracted record")
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Records) != 1 {
		t.Fatalf("expected deduplicated single record, got %d", len(snapshot.Records))
	}
	record := snapshot.Records[0]
	if record.VerificationStatus != DefaultVerificationStatus {
		t.Fatalf("expected review-pending status, got %q", record.VerificationStatus)
	}
	if len(record.Contacts) != 1 || record.Contacts[0].Value != "ivan.petrov@example.com" {
		t.Fatalf("expected normalized email contact, got %#v", record.Contacts)
	}
	if len(record.ImportantDates) != 1 || record.ImportantDates[0].Date != "1990-02-03" {
		t.Fatalf("expected extracted birthday, got %#v", record.ImportantDates)
	}
	if record.Profession == "" {
		t.Fatalf("expected extracted profession")
	}
}

func TestUpsertPreservesVerifiedRecordWhenHeuristicDataArrives(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	manual, err := store.Upsert(PersonRecord{
		DisplayName:        "Maria Ionescu",
		Organization:       "Example Corp",
		VerificationStatus: VerifiedStatus,
		Confidence:         1,
		Source:             "manual",
		Contacts:           []ContactPoint{{Kind: "email", Value: "maria@example.com", Verified: true}},
	})
	if err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	if manual.VerificationStatus != VerifiedStatus {
		t.Fatalf("expected verified manual record, got %q", manual.VerificationStatus)
	}
	_, err = store.ObserveText("req-2", "/manax/chat", `Name: Maria Ionescu
email: maria@example.com
profession: analyst`)
	if err != nil {
		t.Fatalf("ObserveText failed: %v", err)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Records) != 1 {
		t.Fatalf("expected one merged record, got %d", len(snapshot.Records))
	}
	record := snapshot.Records[0]
	if record.VerificationStatus != VerifiedStatus {
		t.Fatalf("expected verified status to be preserved, got %q", record.VerificationStatus)
	}
	if record.Organization != "Example Corp" {
		t.Fatalf("expected manual organization to be preserved, got %q", record.Organization)
	}
	if record.Profession == "" {
		t.Fatalf("expected heuristic profession to be merged")
	}
}

func TestObserveTextFilteredDoesNotPersistBelowThreshold(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.ObserveTextFiltered("req-filter", "/manax/chat", "company: Weak Signal LLC", 0.99)
	if err != nil {
		t.Fatalf("ObserveTextFiltered failed: %v", err)
	}
	if len(stored) != 0 {
		t.Fatalf("expected no stored records below the configured confidence threshold, got %d", len(stored))
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Records) != 0 {
		t.Fatalf("expected empty workspace, got %d records", len(snapshot.Records))
	}
}

func TestOntologyExtractionAndReviewWorkflow(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.ObserveText("req-org", "/manax/chat", `company: Example Robotics LLC
jurisdiction: Delaware
markets: EU, US
preference: Example Robotics: procurement: prefers email summaries
social: Example Robotics: https://example.com/profile`)
	if err != nil {
		t.Fatalf("ObserveText failed: %v", err)
	}
	if len(stored) == 0 {
		t.Fatalf("expected organization-like record")
	}
	record := stored[0]
	if record.EntityKind != EntityKindCompany {
		t.Fatalf("expected company kind, got %q", record.EntityKind)
	}
	if record.LegalProfile.Jurisdiction != "Delaware" {
		t.Fatalf("expected jurisdiction to be extracted, got %#v", record.LegalProfile)
	}
	if len(record.LegalProfile.MarketOrientation) == 0 {
		t.Fatalf("expected market-orientation facets")
	}
	reviewed, err := store.Review(record.ID, VerifiedStatus, "operator", "confirmed from CRM")
	if err != nil {
		t.Fatalf("Review failed: %v", err)
	}
	if reviewed.VerificationStatus != VerifiedStatus {
		t.Fatalf("expected verified review status, got %q", reviewed.VerificationStatus)
	}
	if len(reviewed.VerificationHistory) == 0 {
		t.Fatalf("expected durable review history")
	}
}
