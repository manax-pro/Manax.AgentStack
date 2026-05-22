package people

import (
	"path/filepath"
	"testing"
)

func TestLayer43CorpusAnnotationWorkspaceAndSave(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 20)
	if err != nil {
		t.Fatalf("failed to create people store: %v", err)
	}
	alice1 := NormalizeRecord(PersonRecord{ID: "alice_left", DisplayName: "Alice Ivanova", EntityKind: EntityKindPerson, Organization: "Acme", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, SocialAccounts: []SocialAccount{{Provider: "github", Handle: "alice"}}, Source: "manual", Confidence: 1})
	alice2 := NormalizeRecord(PersonRecord{ID: "alice_right", DisplayName: "Alice I.", EntityKind: EntityKindPerson, Organization: "Acme", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, SocialAccounts: []SocialAccount{{Provider: "github", Handle: "alice"}}, Source: "manual", Confidence: 1})
	store.mu.Lock()
	seedWorkspace := newWorkspace()
	seedWorkspace.Records = []PersonRecord{alice1, alice2}
	if err := store.saveLocked(seedWorkspace); err != nil {
		store.mu.Unlock()
		t.Fatalf("failed to seed workspace: %v", err)
	}
	store.mu.Unlock()
	workspace, err := store.EntityLinkAnnotationWorkspace(10)
	if err != nil {
		t.Fatalf("failed to load annotation workspace: %v", err)
	}
	if len(workspace.Candidates) == 0 {
		t.Fatalf("expected duplicate candidate annotation")
	}
	annotation, err := store.SaveEntityLinkAnnotation(EntityLinkAnnotationRequest{LeftID: alice1.ID, RightID: alice2.ID, SameEntity: true, Status: EntityLinkAnnotationApproved, Annotator: "test"})
	if err != nil {
		t.Fatalf("failed to save annotation: %v", err)
	}
	if annotation.Status != EntityLinkAnnotationApproved || !annotation.SameEntity {
		t.Fatalf("unexpected annotation: %#v", annotation)
	}
	workspace, err = store.EntityLinkAnnotationWorkspace(10)
	if err != nil {
		t.Fatalf("failed to reload annotation workspace: %v", err)
	}
	if len(workspace.Fixture.Cases) != 1 || !workspace.Fixture.Cases[0].SameEntity {
		t.Fatalf("approved annotation was not exported as fixture case: %#v", workspace.Fixture.Cases)
	}
}

func TestLayer43PrivacyAuditFlagsMissingFieldRetention(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "r1", DisplayName: "Bob", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "bob@example.com"}}, PrivacyPolicy: PrivacyPolicy{ExportAllowed: true}, VerificationStatus: DefaultVerificationStatus, Source: "manual", Confidence: 1}}}
	report := BuildPrivacyAuditReport(workspace)
	if report.BySeverity["high"] < 2 {
		t.Fatalf("expected high severity contact/export findings, got %#v", report)
	}
}
