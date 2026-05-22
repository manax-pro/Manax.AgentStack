package people

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDuplicateMergeAndVerifiedBirthdayICS(t *testing.T) {
	path := filepath.Join(t.TempDir(), "people.json")
	store, err := NewStore(path, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	primary := NormalizeRecord(PersonRecord{ID: "primary", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com", Verified: true}}, PrivacyPolicy: PrivacyPolicy{ReminderAllowed: true}, ImportantDates: []ImportantDate{{Kind: "birthday", Date: "1990-05-20", ReminderEnabled: true}}})
	duplicate := NormalizeRecord(PersonRecord{ID: "duplicate", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Confidence: 0.8, Source: "conversation_heuristic", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, Preferences: []Preference{{Topic: "gifts", Value: "books", Confidence: 0.9, Source: "manual"}}})
	workspace := newWorkspace()
	workspace.Records = []PersonRecord{primary, duplicate}
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		t.Fatalf("Marshal workspace failed: %v", err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("Write workspace failed: %v", err)
	}
	candidates, err := store.DuplicateCandidates(10)
	if err != nil {
		t.Fatalf("DuplicateCandidates failed: %v", err)
	}
	if len(candidates) != 1 || candidates[0].Score < 0.9 {
		t.Fatalf("expected one strong duplicate candidate, got %#v", candidates)
	}
	merged, err := store.Merge(primary.ID, []string{duplicate.ID}, "test", "merge duplicate")
	if err != nil {
		t.Fatalf("Merge failed: %v", err)
	}
	if len(merged.Preferences) != 1 || merged.Preferences[0].Topic != "gifts" {
		t.Fatalf("expected preference to survive merge: %#v", merged.Preferences)
	}
	workspace, err = store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(workspace.Records) != 1 {
		t.Fatalf("expected one merged record, got %d", len(workspace.Records))
	}
	ics := ExportBirthdayRemindersICS(workspace, "")
	if !strings.Contains(ics, "BEGIN:VCALENDAR") || !strings.Contains(ics, "SUMMARY:Birthday: Alice Smith") || !strings.Contains(ics, "RRULE:FREQ=YEARLY") {
		t.Fatalf("verified birthday ICS missing expected fields: %s", ics)
	}
}

func TestBirthdayICSExcludesUnverifiedOrDisallowedRecords(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{DisplayName: "Bob", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus, Confidence: 0.8, ImportantDates: []ImportantDate{{Kind: "birthday", Date: "1980-01-02", ReminderEnabled: true}}, PrivacyPolicy: PrivacyPolicy{ReminderAllowed: true}}, {DisplayName: "Carol", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Confidence: 1, ImportantDates: []ImportantDate{{Kind: "birthday", Date: "1981-01-02", ReminderEnabled: true}}, PrivacyPolicy: PrivacyPolicy{ReminderAllowed: false}}}}
	ics := ExportBirthdayRemindersICS(workspace, "")
	if strings.Contains(ics, "Bob") || strings.Contains(ics, "Carol") {
		t.Fatalf("ICS must exclude unverified or reminder-disallowed birthdays: %s", ics)
	}
}
