package people

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newLayer37Store(t *testing.T, workspace Workspace) *Store {
	t.Helper()
	workspace.ensure()
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		t.Fatalf("Marshal workspace failed: %v", err)
	}
	path := filepath.Join(t.TempDir(), "people.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("Write workspace failed: %v", err)
	}
	store, err := NewStore(path, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	return store
}

func TestMergeWithExplicitFieldDecisionsKeepsOperatorChoice(t *testing.T) {
	primary := NormalizeRecord(PersonRecord{ID: "p", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Profession: "engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	duplicate := NormalizeRecord(PersonRecord{ID: "d", DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Profession: "designer", Organization: "Example Co", VerificationStatus: DefaultVerificationStatus, Confidence: 0.8, Source: "conversation_heuristic"})
	store := newLayer37Store(t, Workspace{Records: []PersonRecord{primary, duplicate}})
	merged, plan, err := store.MergeWithDecisions("p", []string{"d"}, MergeDecisionSet{FieldValues: map[string]string{"profession": "principal engineer"}}, "test", "choose reviewed title")
	if err != nil {
		t.Fatalf("MergeWithDecisions failed: %v", err)
	}
	if len(plan.Conflicts) == 0 {
		t.Fatalf("expected conflict plan, got %#v", plan)
	}
	if merged.Profession != "principal engineer" || merged.Organization != "Example Co" {
		t.Fatalf("explicit decision or collection merge was not applied: %#v", merged)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Records) != 1 {
		t.Fatalf("expected duplicate to be removed, got %#v", snapshot.Records)
	}
}

func TestUpdateRetentionPoliciesChangesLabelsWithoutErasingData(t *testing.T) {
	record := NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, PrivacyPolicy: PrivacyPolicy{Retention: "keep", FieldRetention: map[string]string{"contacts": "keep"}}})
	store := newLayer37Store(t, Workspace{Records: []PersonRecord{record}})
	allow := true
	workspace, err := store.UpdateRetentionPolicies([]RetentionPolicyUpdate{{RecordID: "alice", Sensitivity: "contact", FieldRetention: map[string]string{"contacts": "erase_1y"}, ExportAllowed: &allow}}, "test", "policy edit")
	if err != nil {
		t.Fatalf("UpdateRetentionPolicies failed: %v", err)
	}
	if len(workspace.Records[0].Contacts) != 1 {
		t.Fatalf("retention policy edit must not erase data: %#v", workspace.Records[0])
	}
	if workspace.Records[0].PrivacyPolicy.FieldRetention["contacts"] != "erase_1y" || !workspace.Records[0].PrivacyPolicy.ExportAllowed {
		t.Fatalf("retention policy was not updated: %#v", workspace.Records[0].PrivacyPolicy)
	}
}

func TestCalendarConfirmationAndReversalControlConfirmedICS(t *testing.T) {
	record := NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", ImportantDates: []ImportantDate{{Kind: "birthday", Date: "1990-03-04", ReminderEnabled: true}}, PrivacyPolicy: PrivacyPolicy{ReminderAllowed: true}})
	store := newLayer37Store(t, Workspace{Records: []PersonRecord{record}})
	action, err := store.ConfirmBirthdayReminder("alice", "1990-03-04", "test", "confirm")
	if err != nil {
		t.Fatalf("ConfirmBirthdayReminder failed: %v", err)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if !strings.Contains(ExportConfirmedBirthdayRemindersICS(snapshot, "-//test//EN"), "Birthday: Alice") {
		t.Fatalf("confirmed ICS did not include reminder: %#v", snapshot.CalendarActions)
	}
	if _, err := store.RevokeCalendarAction(action.ID, "test", "undo"); err != nil {
		t.Fatalf("RevokeCalendarAction failed: %v", err)
	}
	snapshot, err = store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot after revoke failed: %v", err)
	}
	if strings.Contains(ExportConfirmedBirthdayRemindersICS(snapshot, "-//test//EN"), "Birthday: Alice") {
		t.Fatalf("revoked action must not remain in confirmed ICS: %#v", snapshot.CalendarActions)
	}
}

func TestEvaluateEntityLinkingReportsFalseMergeBudget(t *testing.T) {
	cases := []EntityLinkEvaluationCase{
		{ID: "same", SameEntity: true, Left: PersonRecord{DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}, Right: PersonRecord{DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}},
		{ID: "false-merge", SameEntity: false, Left: PersonRecord{DisplayName: "Bob", EntityKind: EntityKindPerson, Organization: "Example"}, Right: PersonRecord{DisplayName: "Bob", EntityKind: EntityKindPerson, Organization: "Example"}},
	}
	result := EvaluateEntityLinking(cases, 0.5, 0.01)
	if result.Total != 2 || result.FalsePositive != 1 || !result.BudgetExceeded {
		t.Fatalf("expected one false merge over budget, got %#v", result)
	}
	if result.Cases[0].Score < result.Cases[1].Score && !result.Cases[0].SameEntity {
		t.Fatalf("cases should be sorted by descending score: %#v", result.Cases)
	}
}

func TestRetentionReportAcceptsUpdatedPolicyDeadline(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	record := NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, CreatedAt: now.AddDate(-2, 0, 0), UpdatedAt: now.AddDate(-2, 0, 0), VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, PrivacyPolicy: PrivacyPolicy{Retention: "keep", FieldRetention: map[string]string{"contacts": "erase_1y"}}})
	report := BuildRetentionReport(Workspace{Records: []PersonRecord{record}}, now, true)
	if len(report.Items) != 1 || report.Items[0].Field != "contacts" || report.Items[0].Action != RetentionActionErase {
		t.Fatalf("expected due contacts erase task, got %#v", report.Items)
	}
}
