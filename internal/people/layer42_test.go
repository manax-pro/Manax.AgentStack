package people

import "testing"

// TestLayer42AnalyzeEntityLinkFixtureReportsHardNegatives verifies corpus diagnostics beyond raw precision and recall.
func TestLayer42AnalyzeEntityLinkFixtureReportsHardNegatives(t *testing.T) {
	fixture := EntityLinkFixtureFile{Cases: []EntityLinkEvaluationCase{
		{ID: "en-positive", Left: PersonRecord{DisplayName: "Alice Smith", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}, Right: PersonRecord{DisplayName: "A. Smith", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}, SameEntity: true},
		{ID: "ru-hard-negative", Left: PersonRecord{DisplayName: "Иван Петров", EntityKind: EntityKindPerson, Organization: "Acme"}, Right: PersonRecord{DisplayName: "Иван Петров", EntityKind: EntityKindPerson, Organization: "Other"}, SameEntity: false},
	}, Threshold: 0.7, FalseMergeBudget: 0.1, Gate: EntityLinkGateThresholds{MinTotal: 2, MaxFalseMergeRate: 1}}
	report := AnalyzeEntityLinkFixture(fixture)
	if report.Total != 2 || report.PositivePairs != 1 || report.NegativePairs != 1 {
		t.Fatalf("unexpected corpus counts: %#v", report)
	}
	if report.HardNegativePairs == 0 {
		t.Fatalf("expected hard-negative diagnostics: %#v", report)
	}
	if report.ByLanguage["cyrillic"] == 0 {
		t.Fatalf("expected Cyrillic coverage signal: %#v", report.ByLanguage)
	}
}

// TestLayer42OntologyCoverageReportFindsMissingFields verifies coverage accounting for person and organization ontology fields.
func TestLayer42OntologyCoverageReportFindsMissingFields(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus}, {DisplayName: "Example Corp", EntityKind: EntityKindCompany, VerificationStatus: VerifiedStatus, LegalProfile: OrganizationProfile{Jurisdiction: "DE"}}}}
	report := BuildOntologyCoverageReport(workspace)
	if report.TotalRecords != 2 || report.ByKind[EntityKindPerson] != 1 || report.ByKind[EntityKindCompany] != 1 {
		t.Fatalf("unexpected coverage summary: %#v", report)
	}
	if report.MissingFields["importance_to_user"] == 0 || report.MissingFields["organization_market"] == 0 {
		t.Fatalf("expected missing ontology fields, got %#v", report.MissingFields)
	}
	if len(report.ReviewRecommendations) == 0 {
		t.Fatalf("expected review recommendations for sparse ontology coverage")
	}
}
