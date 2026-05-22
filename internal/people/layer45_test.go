package people

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLayer45StratifiedHardNegativesBalanceScriptsAndKinds(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{
		{ID: "lat-a", DisplayName: "Alice Morgan", EntityKind: EntityKindPerson, Organization: "Acme", RelationshipToUser: "colleague", VerificationStatus: DefaultVerificationStatus},
		{ID: "lat-b", DisplayName: "Alicia Morgan", EntityKind: EntityKindPerson, Organization: "Acme", RelationshipToUser: "colleague", VerificationStatus: DefaultVerificationStatus},
		{ID: "cyr-a", DisplayName: "Алексей Иванов", EntityKind: EntityKindPerson, Organization: "Ромашка", RelationshipToUser: "client", VerificationStatus: DefaultVerificationStatus},
		{ID: "cyr-b", DisplayName: "Александр Иванов", EntityKind: EntityKindPerson, Organization: "Ромашка", RelationshipToUser: "client", VerificationStatus: DefaultVerificationStatus},
	}}
	strata := BuildStratifiedHardNegativeSamples(workspace, AnnotationProtocolPolicy{HardNegativeMinScore: 0.1, HardNegativeMaxScore: 0.69, HardNegativeLimit: 10}, 2)
	if len(strata) < 2 {
		t.Fatalf("expected at least two hard-negative strata, got %#v", strata)
	}
	seen := map[string]bool{}
	for _, stratum := range strata {
		seen[stratum.LanguageScript] = true
		if stratum.CandidatesSeen == 0 || len(stratum.Samples) == 0 {
			t.Fatalf("expected populated stratum, got %#v", stratum)
		}
	}
	if !seen["latin_or_unspecified"] || !seen["cyrillic"] {
		t.Fatalf("expected latin and cyrillic strata, got %#v", seen)
	}
	if flat := FlattenHardNegativeStrata(strata, 2); len(flat) != 2 {
		t.Fatalf("expected balanced flatten limit to return 2 samples, got %d", len(flat))
	}
}

func TestLayer45AnnotationReviewQueueAssignsReviewersAndAdjudication(t *testing.T) {
	left := PersonRecord{ID: "left", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus}
	right := PersonRecord{ID: "right", DisplayName: "Alicia", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus}
	workspace := Workspace{Records: []PersonRecord{left, right}, CorpusAnnotations: []EntityLinkAnnotation{
		{ID: "vote-1", LeftID: left.ID, RightID: right.ID, SameEntity: true, Status: EntityLinkAnnotationApproved, Annotator: "reviewer-a", Left: previewFromRecord(left), Right: previewFromRecord(right)},
		{ID: "vote-2", LeftID: left.ID, RightID: right.ID, SameEntity: false, Status: EntityLinkAnnotationApproved, Annotator: "reviewer-b", Left: previewFromRecord(left), Right: previewFromRecord(right)},
	}}
	report := BuildAnnotationReviewQueue(workspace, AnnotationReviewerAssignmentPolicy{Reviewers: []string{"reviewer-a", "reviewer-b"}, IncludeCandidates: false, IncludeHardNegatives: false, ProtocolPolicy: AnnotationProtocolPolicy{MinReviewers: 2, AgreementThreshold: 0.75}})
	if len(report.AdjudicationQueue) != 1 {
		t.Fatalf("expected one adjudication assignment, got %#v", report)
	}
	if report.ReviewerLoad["reviewer-a"]+report.ReviewerLoad["reviewer-b"] != 1 {
		t.Fatalf("expected deterministic reviewer load, got %#v", report.ReviewerLoad)
	}
}

func TestLayer45GovernanceArtifactsJSONLPDFAndSignature(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus, PrivacyPolicy: PrivacyPolicy{Retention: "review_30d"}}}}
	jsonl := BuildPrivacyGovernanceArtifact(workspace, PrivacyGovernanceExportRequest{Format: PrivacyGovernanceFormatJSONL, HMACKey: "secret", IncludeRecords: true})
	if jsonl.Format != PrivacyGovernanceFormatJSONL || jsonl.Content == "" || jsonl.DetachedSignature == "" {
		t.Fatalf("expected signed JSONL artifact, got %#v", jsonl)
	}
	if !strings.Contains(jsonl.Content, "privacy_audit") || !strings.Contains(jsonl.Content, "record_preview") {
		t.Fatalf("expected JSONL governance rows, got %s", jsonl.Content)
	}
	pdf := BuildPrivacyGovernanceArtifact(workspace, PrivacyGovernanceExportRequest{Format: PrivacyGovernanceFormatPDF})
	decoded, err := base64.StdEncoding.DecodeString(pdf.ContentBase64)
	if err != nil {
		t.Fatalf("failed to decode PDF content: %v", err)
	}
	if !strings.HasPrefix(string(decoded), "%PDF-1.4") {
		t.Fatalf("expected PDF header, got %q", string(decoded[:8]))
	}
}

func TestLayer45CalendarAdapterPlanChecksProviderReadiness(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, PrivacyPolicy: PrivacyPolicy{ReminderAllowed: true}, ImportantDates: []ImportantDate{{Kind: "birthday", Date: "1990-01-02", ReminderEnabled: true}}}}}
	ics := BuildCalendarAdapterPlan(workspace, CalendarAdapterConfig{Provider: CalendarAdapterProviderICS, DryRun: true})
	if !ics.Ready || !strings.Contains(ics.ICSPreview, "BEGIN:VCALENDAR") || len(ics.Operations) == 0 {
		t.Fatalf("expected ready ICS plan, got %#v", ics)
	}
	google := BuildCalendarAdapterPlan(workspace, CalendarAdapterConfig{Provider: CalendarAdapterProviderGoogle, DryRun: true})
	if google.Ready || len(google.Warnings) == 0 {
		t.Fatalf("expected Google plan to require auth reference, got %#v", google)
	}
}

func TestLayer45DefaultOntologySchemaCoversGovernedEntityKinds(t *testing.T) {
	schema := DefaultEntityOntologySchema()
	if schema.Version < 45 || len(schema.Sections) < 5 {
		t.Fatalf("expected expanded ontology schema, got %#v", schema)
	}
	if len(schema.RequiredByKind[EntityKindPerson]) == 0 || len(schema.RequiredByKind[EntityKindCompany]) == 0 {
		t.Fatalf("expected person and company requirements, got %#v", schema.RequiredByKind)
	}
	foundGovernance := false
	for _, section := range schema.Sections {
		if section.ID == "governance" {
			foundGovernance = true
		}
	}
	if !foundGovernance {
		t.Fatalf("expected governance schema section, got %#v", schema.Sections)
	}
}
