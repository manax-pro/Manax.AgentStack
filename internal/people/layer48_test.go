package people

import (
	"testing"
	"time"
)

func TestLayer48EntityQualityFlagsAutomationBlockers(t *testing.T) {
	old := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{Records: []PersonRecord{{
		ID:                 "alice",
		DisplayName:        "Alice Petrov",
		EntityKind:         EntityKindPerson,
		VerificationStatus: VerifiedStatus,
		Confidence:         0.4,
		Age:                35,
		UpdatedAt:          old,
		PrivacyPolicy:      PrivacyPolicy{Sensitivity: "restricted", ExportAllowed: true, ReminderAllowed: true},
		Contacts:           []ContactPoint{{Kind: "email", Value: "not@@example", Verified: false}},
		OntologyClaims: []OntologyClaim{
			{Domain: OntologyClaimDomainCommunication, Field: "preferred_channel", Value: "email", VerificationStatus: DefaultVerificationStatus, LastSeenAt: old},
			{Domain: OntologyClaimDomainCommunication, Field: "preferred_channel", Value: "telegram", VerificationStatus: DefaultVerificationStatus, LastSeenAt: old},
		},
	}}}
	report := BuildEntityQualityReport(workspace, EntityDossierQuery{Limit: 10})
	if report.ErrorCount < 2 || report.AutomationBlockers < 3 {
		t.Fatalf("expected error-level automation blockers, got %#v", report)
	}
	for _, code := range []string{"sensitive_export_allowed", "invalid_email_contact", "conflicting_claim_values", "stale_age_value"} {
		if report.ByCode[code] == 0 {
			t.Fatalf("expected issue code %s in %#v", code, report.ByCode)
		}
	}
}

func TestLayer48EntityQualityDetectsSparseOrganizations(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "acme", DisplayName: "Acme", EntityKind: EntityKindCompany, VerificationStatus: DefaultVerificationStatus, Confidence: 0.7}}}
	report := BuildEntityQualityReport(workspace, EntityDossierQuery{Kind: EntityKindCompany, Limit: 10})
	if report.ByCode["sparse_organization_profile"] == 0 {
		t.Fatalf("expected sparse organization issue, got %#v", report)
	}
}
