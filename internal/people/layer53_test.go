package people

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer53ClaimValidationBlocksInvalidBirthdayEdit(t *testing.T) {
	now := time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	claim := OntologyClaim{Domain: OntologyClaimDomainIdentity, Field: "birthday", Value: "1990-01-02", Confidence: 0.8, Weight: 0.8, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "personal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, OntologyClaims: []OntologyClaim{claim}}}}
	replacement := claim
	replacement.Value = "02/01/1990"
	report := BuildOntologyClaimValidationReport(workspace, OntologyClaimReviewDecision{RecordID: "alice", ClaimKey: OntologyClaimKey(claim), Action: OntologyClaimReviewActionEdit, Replacement: &replacement})
	if report.Valid || !report.Blocking {
		t.Fatalf("expected invalid birthday edit to be blocking: %#v", report)
	}
	found := false
	for _, finding := range report.Findings {
		if finding.Code == "invalid_birthday" && finding.Severity == ClaimValidationSeverityError {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected invalid_birthday finding: %#v", report.Findings)
	}
}

func TestLayer53StoreRejectsBlockingClaimValidation(t *testing.T) {
	now := time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	claim := OntologyClaim{Domain: OntologyClaimDomainIdentity, Field: "age", Value: "40", Confidence: 0.8, Weight: 0.8, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "personal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, OntologyClaims: []OntologyClaim{claim}}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	replacement := claim
	replacement.Value = "200"
	_, err = store.ReviewOntologyClaim(OntologyClaimReviewDecision{RecordID: "alice", ClaimKey: OntologyClaimKey(claim), Action: OntologyClaimReviewActionEdit, Replacement: &replacement})
	if err == nil || !strings.Contains(err.Error(), "claim validation failed") {
		t.Fatalf("expected validation failure, got %v", err)
	}
}
