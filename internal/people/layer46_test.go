package people

import (
	"strings"
	"testing"
	"time"
)

func TestLayer46OntologyExtractionBuildsReviewableClaims(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	text := strings.Join([]string{
		"name: Alice Petrov",
		"age Alice Petrov: 34",
		"skill Alice Petrov: Go, product architecture",
		"telegram Alice Petrov: @alice_pm",
		"plan for Alice Petrov: congratulate on birthday after verification",
	}, "\n")
	records := ExtractOntologyCandidates(text, now, EvidenceItem{Source: "unit", TextPreview: text, Timestamp: now})
	if len(records) != 1 {
		t.Fatalf("expected one merged candidate, got %#v", records)
	}
	record := records[0]
	if record.DisplayName != "Alice Petrov" {
		t.Fatalf("unexpected display name: %q", record.DisplayName)
	}
	if record.Age != 34 || len(record.Contacts) != 1 || len(record.OntologyClaims) < 4 {
		t.Fatalf("expected age, contact, and ontology claims, got %#v", record)
	}
	if !hasClaim(record, OntologyClaimDomainCapability, "skill", "Go") {
		t.Fatalf("expected Go skill claim, got %#v", record.OntologyClaims)
	}
	if !hasClaim(record, OntologyClaimDomainPlan, "follow_up", "congratulate on birthday after verification") {
		t.Fatalf("expected follow-up claim, got %#v", record.OntologyClaims)
	}
}

func TestLayer46EntityDossierSummarizesCoverageAndReviewRisk(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{Version: 1, Records: []PersonRecord{{
		ID:                 "company-1",
		DisplayName:        "Acme Systems LLC",
		EntityKind:         EntityKindCompany,
		VerificationStatus: DefaultVerificationStatus,
		ImportanceToUser:   "high",
		CurrentState:       "watch",
		LegalProfile:       OrganizationProfile{Jurisdiction: "EU", MarketOrientation: []string{"travel"}, RevenueModel: "subscription"},
		OntologyClaims: []OntologyClaim{
			newOntologyClaim(OntologyClaimDomainRisk, "risk_signal", "funding uncertainty", "", "explicit", 0.7, "normal", now),
			newOntologyClaim(OntologyClaimDomainOrganization, "revenue_model", "subscription", "", "explicit", 0.7, "normal", now),
		},
	}}}
	report := BuildEntityDossierReport(workspace, EntityDossierQuery{Kind: EntityKindCompany, Search: "funding", Limit: 10})
	if report.TotalRecords != 1 || report.ReturnedRecords != 1 {
		t.Fatalf("unexpected dossier counters: %#v", report)
	}
	if report.ByClaimDomain[OntologyClaimDomainRisk] != 1 {
		t.Fatalf("expected risk claim domain counter, got %#v", report.ByClaimDomain)
	}
	if len(report.Records[0].ReviewWarnings) == 0 {
		t.Fatalf("expected review warning for unverified claim/record")
	}
	if report.Records[0].CompletenessRatio <= 0 {
		t.Fatalf("expected positive completeness ratio, got %#v", report.Records[0])
	}
}

func TestLayer46ExpandedOntologySchemaIncludesMultigraphClaims(t *testing.T) {
	schema := BuildExpandedOntologySchema()
	if schema.Version < 2 {
		t.Fatalf("expected versioned expanded schema, got %#v", schema.Version)
	}
	if len(schema.Fields) < 10 || len(schema.Relations) < 3 {
		t.Fatalf("schema is unexpectedly sparse: fields=%d relations=%d", len(schema.Fields), len(schema.Relations))
	}
	if !schemaHasRelation(schema, "has_claim") {
		t.Fatalf("expected has_claim relation in schema: %#v", schema.Relations)
	}
}

func hasClaim(record PersonRecord, domain string, field string, value string) bool {
	for _, claim := range record.OntologyClaims {
		if claim.Domain == domain && claim.Field == field && claim.Value == value {
			return true
		}
	}
	return false
}

func schemaHasRelation(schema OntologySchema, predicate string) bool {
	for _, relation := range schema.Relations {
		if relation.Predicate == predicate {
			return true
		}
	}
	return false
}
