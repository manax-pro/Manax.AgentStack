package people

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMergePlanReportsFieldConflictsAndAdditions(t *testing.T) {
	primary := NormalizeRecord(PersonRecord{ID: "primary", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Profession: "engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com", Verified: true}}})
	duplicate := NormalizeRecord(PersonRecord{ID: "duplicate", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Profession: "designer", VerificationStatus: DefaultVerificationStatus, Confidence: 0.7, Source: "conversation_heuristic", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, SocialAccounts: []SocialAccount{{Provider: "github", Handle: "alice"}}})
	plan, err := BuildMergePlan(Workspace{Records: []PersonRecord{primary, duplicate}}, primary.ID, []string{duplicate.ID})
	if err != nil {
		t.Fatalf("BuildMergePlan failed: %v", err)
	}
	if len(plan.Conflicts) == 0 {
		t.Fatalf("expected profession conflict in merge plan: %#v", plan)
	}
	foundProfession := false
	for _, conflict := range plan.Conflicts {
		if conflict.Field == "profession" && strings.Contains(strings.Join(conflict.DuplicateValues, ","), "designer") {
			foundProfession = true
		}
	}
	if !foundProfession {
		t.Fatalf("expected profession conflict with duplicate value: %#v", plan.Conflicts)
	}
	foundSocialAddition := false
	for _, addition := range plan.Additions {
		if addition.Field == "social_accounts" && addition.Count == 1 {
			foundSocialAddition = true
		}
	}
	if !foundSocialAddition {
		t.Fatalf("expected social account addition: %#v", plan.Additions)
	}
}

func TestRetentionSweepErasesDueFieldGroupsAndKeepsErasedMarkerQuiet(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -45)
	path := filepath.Join(t.TempDir(), "people.json")
	workspace := newWorkspace()
	workspace.Records = []PersonRecord{NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, CreatedAt: old, UpdatedAt: old, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, Preferences: []Preference{{Topic: "gifts", Value: "books", Confidence: 1, Source: "manual"}}, PrivacyPolicy: PrivacyPolicy{Retention: "keep", FieldRetention: map[string]string{"contacts": "erase_30d", "preferences": "review_30d"}}})}
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		t.Fatalf("Marshal workspace failed: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("Write workspace failed: %v", err)
	}
	store, err := NewStore(path, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	report, err := store.ApplyRetentionSweep(now, "test", "sweep")
	if err != nil {
		t.Fatalf("ApplyRetentionSweep failed: %v", err)
	}
	if report.ChangedRecords != 1 || report.ErasedFields != 1 {
		t.Fatalf("expected one erased field group, got %#v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Records) != 1 || len(snapshot.Records[0].Contacts) != 0 {
		t.Fatalf("expected contacts to be erased: %#v", snapshot.Records)
	}
	if snapshot.Records[0].PrivacyPolicy.FieldRetention["contacts"] != "erased" {
		t.Fatalf("expected erased retention marker, got %#v", snapshot.Records[0].PrivacyPolicy.FieldRetention)
	}
	after := BuildRetentionReport(snapshot, now.Add(24*time.Hour), true)
	for _, item := range after.Items {
		if item.Field == "contacts" {
			t.Fatalf("erased marker must not create a new retention task: %#v", after.Items)
		}
	}
}

func TestProvenanceDiffShowsEvidenceConflicts(t *testing.T) {
	record := NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, Profession: "engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Evidence: []EvidenceItem{{Source: "conversation_heuristic", RequestID: "req-1", Path: "/chat", TextPreview: "name: Alice\nprofession: doctor"}}})
	diff := BuildProvenanceDiff(record)
	if diff.EvidenceCount != 1 || len(diff.ExtractedCandidates) == 0 {
		t.Fatalf("expected evidence candidate in provenance diff: %#v", diff)
	}
	foundConflict := false
	for _, field := range diff.FieldDiffs {
		if field.Field == "profession" && field.Status == "conflict" && strings.Contains(strings.Join(field.EvidenceValues, ","), "doctor") {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatalf("expected profession conflict in provenance diff: %#v", diff.FieldDiffs)
	}
}
