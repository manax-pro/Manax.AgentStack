package people

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer54ManualFactAddEditDelete(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, RelationshipToUser: "colleague", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"}); err != nil {
		t.Fatalf("failed to seed record: %v", err)
	}
	added, err := store.ApplyManualOntologyFact(ManualOntologyFactRequest{RecordID: "alice", Action: ManualFactActionAdd, Claim: OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", Sensitivity: "normal"}, Actor: "unit"})
	if err != nil {
		t.Fatalf("manual fact add failed: %v", err)
	}
	if added.ClaimKey == "" || added.After == nil || added.After.VerificationStatus != VerifiedStatus {
		t.Fatalf("manual fact add did not normalize verified claim: %+v", added)
	}
	edited, err := store.ApplyManualOntologyFact(ManualOntologyFactRequest{RecordID: "alice", ClaimKey: added.ClaimKey, Action: ManualFactActionEdit, Claim: OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go and graph systems", Sensitivity: "normal"}, Actor: "unit"})
	if err != nil {
		t.Fatalf("manual fact edit failed: %v", err)
	}
	if edited.Before == nil || edited.After == nil || !strings.Contains(edited.After.Value, "graph") {
		t.Fatalf("manual fact edit did not return before/after claims: %+v", edited)
	}
	deleted, err := store.ApplyManualOntologyFact(ManualOntologyFactRequest{RecordID: "alice", ClaimKey: edited.ClaimKey, Action: ManualFactActionDelete, Actor: "unit"})
	if err != nil {
		t.Fatalf("manual fact delete failed: %v", err)
	}
	if deleted.Before == nil || deleted.After != nil {
		t.Fatalf("manual fact delete returned unexpected before/after: %+v", deleted)
	}
}

func TestLayer54ProviderActionRequiresPolicyGates(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, RelationshipToUser: "colleague", VerificationStatus: VerifiedStatus, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}}}}
	blocked := BuildProviderActionResult(workspace, ProviderActionRequest{RecordID: "alice", Action: ProviderActionSendEmail, Provider: ProviderAdapterLocalOutbox, DryRun: false, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: "APPLY"})
	if blocked.Allowed || !strings.Contains(providerFindingCodes(blocked.Findings), "missing_scopes") {
		t.Fatalf("expected missing scope blocker, got %+v", blocked)
	}
	allowed := BuildProviderActionResult(workspace, ProviderActionRequest{RecordID: "alice", Action: ProviderActionSendEmail, Provider: ProviderAdapterLocalOutbox, DryRun: false, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: "APPLY", GrantedScopes: []string{"message.send"}, Subject: "Hi", Body: "Hello"})
	if !allowed.Allowed || allowed.Payload.Recipient != "alice@example.test" {
		t.Fatalf("expected allowed provider action, got %+v", allowed)
	}
}

func TestLayer54ProviderActionPersistsHistory(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	record := PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, RelationshipToUser: "colleague", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}}
	record.CreatedAt = time.Now().UTC()
	record.UpdatedAt = record.CreatedAt
	if _, err := store.Upsert(record); err != nil {
		t.Fatalf("failed to seed record: %v", err)
	}
	result, err := store.ProviderAction(ProviderActionRequest{RecordID: "alice", Action: ProviderActionSendEmail, Provider: ProviderAdapterLocalOutbox, GrantedScopes: []string{"message.send"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: "APPLY", Subject: "Hi", Body: "Hello"})
	if err != nil {
		t.Fatalf("provider action failed: %v", err)
	}
	if result.Record == nil || result.Record.Status != "prepared" {
		t.Fatalf("expected persisted provider action record, got %+v", result)
	}
	history, err := store.ProviderActionHistory(10)
	if err != nil || len(history) != 1 {
		t.Fatalf("expected one provider action history row, len=%d err=%v", len(history), err)
	}
}

func providerFindingCodes(findings []ProviderActionFinding) string {
	codes := make([]string, 0, len(findings))
	for _, finding := range findings {
		codes = append(codes, finding.Code)
	}
	return strings.Join(codes, ",")
}
