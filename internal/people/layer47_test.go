package people

import (
	"strings"
	"testing"
	"time"
)

func TestLayer47AdvancedOntologyExtractionAddsActionableClaims(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	text := strings.Join([]string{
		"name: Alice Petrov",
		"preferred_channel of Alice Petrov: Telegram",
		"birthday of Alice Petrov: 1984-02-03",
		"website of Alice Petrov: https://example.test/alice",
		"registered_in of Example Robotics: Delaware",
		"market of Example Robotics: EU industrial robotics",
	}, "\n")
	records := ExtractAdvancedOntologyCandidates(text, now, EvidenceItem{Source: "unit", Timestamp: now, TextPreview: text})
	if len(records) < 2 {
		t.Fatalf("expected person and organization candidates, got %#v", records)
	}
	var alice PersonRecord
	var company PersonRecord
	for _, record := range records {
		if record.DisplayName == "Alice Petrov" {
			alice = record
		}
		if record.DisplayName == "Example Robotics" {
			company = record
		}
	}
	if alice.DisplayName == "" || !entityHasClaim(alice, OntologyClaimDomainCommunication, "preferred_channel") || !entityHasClaim(alice, OntologyClaimDomainIdentity, "birthday") {
		t.Fatalf("expected Alice communication and birthday claims, got %#v", alice)
	}
	if company.DisplayName == "" || company.LegalProfile.Jurisdiction != "Delaware" || len(company.LegalProfile.MarketOrientation) == 0 {
		t.Fatalf("expected company jurisdiction and market claims, got %#v", company)
	}
}

func TestLayer47EntityReadinessBlocksUnverifiedAutomation(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{Version: 1, Records: []PersonRecord{
		{
			ID:                 "alice",
			DisplayName:        "Alice Petrov",
			EntityKind:         EntityKindPerson,
			VerificationStatus: VerifiedStatus,
			Contacts:           []ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}},
			ImportantDates:     []ImportantDate{{Kind: "birthday", Date: "1984-02-03", ReminderEnabled: true}},
			PrivacyPolicy:      PrivacyPolicy{ExportAllowed: true, ReminderAllowed: true},
			Confidence:         1,
			UpdatedAt:          now,
		},
		{
			ID:                 "bob",
			DisplayName:        "Bob Petrov",
			EntityKind:         EntityKindPerson,
			VerificationStatus: DefaultVerificationStatus,
			Contacts:           []ContactPoint{{Kind: "email", Value: "bob@example.test", Verified: false}},
			PrivacyPolicy:      PrivacyPolicy{ExportAllowed: false, ReminderAllowed: false},
			Confidence:         0.5,
			UpdatedAt:          now,
		},
	}}
	report := BuildEntityReadinessReport(workspace, EntityDossierQuery{Limit: 10})
	if report.ReturnedRecords != 2 || report.ReadyActions == 0 || report.BlockedActions == 0 {
		t.Fatalf("unexpected readiness counters: %#v", report)
	}
	var aliceReady bool
	var bobBlocked bool
	for _, row := range report.Records {
		for _, action := range row.Actions {
			if row.ID == "alice" && action.Action == EntityReadinessActionMessageSend && action.Ready {
				aliceReady = true
			}
			if row.ID == "bob" && action.Action == EntityReadinessActionMessageSend && !action.Ready {
				bobBlocked = true
			}
		}
	}
	if !aliceReady || !bobBlocked {
		t.Fatalf("expected verified record ready and review-pending record blocked: %#v", report.Records)
	}
}
