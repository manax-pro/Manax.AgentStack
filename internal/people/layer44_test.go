package people

import (
	"testing"
	"time"
)

func TestLayer44AnnotationProtocolDetectsDisagreementAndHardNegatives(t *testing.T) {
	now := time.Now().UTC()
	left := NormalizeRecord(PersonRecord{ID: "person-alice", EntityKind: EntityKindPerson, DisplayName: "Alice Smith", Organization: "Acme", RelationshipToUser: "colleague", CreatedAt: now, UpdatedAt: now, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	right := NormalizeRecord(PersonRecord{ID: "person-alice-2", EntityKind: EntityKindPerson, DisplayName: "Alice Smith", Organization: "Acme", RelationshipToUser: "colleague", CreatedAt: now, UpdatedAt: now, VerificationStatus: DefaultVerificationStatus, Confidence: 0.8, Source: "manual"})
	near := NormalizeRecord(PersonRecord{ID: "person-bob", EntityKind: EntityKindPerson, DisplayName: "Bob Jones", Organization: "Acme", RelationshipToUser: "colleague", CreatedAt: now, UpdatedAt: now, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	workspace := newWorkspace()
	workspace.Records = []PersonRecord{left, right, near}
	workspace.CorpusAnnotations = []EntityLinkAnnotation{
		{ID: "vote-a", LeftID: left.ID, RightID: right.ID, SameEntity: true, Status: EntityLinkAnnotationApproved, Annotator: "reviewer-a", UpdatedAt: now, Left: previewFromRecord(left), Right: previewFromRecord(right)},
		{ID: "vote-b", LeftID: left.ID, RightID: right.ID, SameEntity: false, Status: EntityLinkAnnotationApproved, Annotator: "reviewer-b", UpdatedAt: now, Left: previewFromRecord(left), Right: previewFromRecord(right)},
	}
	report := BuildAnnotationProtocolReport(workspace, AnnotationProtocolPolicy{MinReviewers: 2, AgreementThreshold: 0.75, HardNegativeMinScore: 0.1, HardNegativeMaxScore: 0.69, HardNegativeLimit: 10})
	if len(report.NeedsAdjudication) != 1 {
		t.Fatalf("expected one pair needing adjudication, got %d", len(report.NeedsAdjudication))
	}
	if report.NeedsAdjudication[0].ConsensusLabel != "unresolved" {
		t.Fatalf("expected unresolved consensus, got %q", report.NeedsAdjudication[0].ConsensusLabel)
	}
	if len(report.HardNegatives) == 0 {
		t.Fatalf("expected hard-negative sample")
	}
}

func TestLayer44AdjudicationStoresFinalVote(t *testing.T) {
	store, err := NewStore(t.TempDir()+"/people.json", 10)
	if err != nil {
		t.Fatal(err)
	}
	left, err := store.Upsert(PersonRecord{ID: "entity-left", EntityKind: EntityKindPerson, DisplayName: "Alex One", Profession: "Engineer", VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	right, err := store.Upsert(PersonRecord{ID: "entity-right", EntityKind: EntityKindPerson, DisplayName: "Alex Two", Profession: "Engineer", VerificationStatus: DefaultVerificationStatus, Confidence: 0.8, Source: "manual"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveEntityLinkAnnotation(EntityLinkAnnotationRequest{LeftID: left.ID, RightID: right.ID, SameEntity: true, Status: EntityLinkAnnotationApproved, Annotator: "reviewer-a"}); err != nil {
		t.Fatal(err)
	}
	annotation, report, err := store.AdjudicateEntityLinkPair(EntityLinkAdjudicationRequest{LeftID: left.ID, RightID: right.ID, SameEntity: false, Adjudicator: "lead", Note: "not enough evidence"})
	if err != nil {
		t.Fatal(err)
	}
	if annotation.SameEntity {
		t.Fatalf("expected adjudicated different-entity label")
	}
	if len(report.PairAgreements) == 0 || !report.PairAgreements[0].Adjudicated {
		t.Fatalf("expected adjudicated agreement row")
	}
}

func TestLayer44PrivacyGovernanceExportDigestAndSignature(t *testing.T) {
	workspace := newWorkspace()
	workspace.Records = []PersonRecord{NormalizeRecord(PersonRecord{ID: "person-a", EntityKind: EntityKindPerson, DisplayName: "Alice", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.test"}}, VerificationStatus: DefaultVerificationStatus, PrivacyPolicy: PrivacyPolicy{ExportAllowed: true}, Confidence: 1, Source: "manual"})}
	export := BuildPrivacyGovernanceExport(workspace, PrivacyGovernanceExportRequest{SignerID: "tester", HMACKey: "secret", IncludeRecords: true})
	if export.DigestSHA256 == "" || export.Signature == "" {
		t.Fatalf("expected digest and signature: %#v", export)
	}
	if export.SignatureAlgorithm != "hmac-sha256" {
		t.Fatalf("unexpected signature algorithm %q", export.SignatureAlgorithm)
	}
	if len(export.PrivacyAudit.Issues) == 0 {
		t.Fatalf("expected privacy issue for contact without retention")
	}
}
