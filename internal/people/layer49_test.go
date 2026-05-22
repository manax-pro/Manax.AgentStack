package people

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLayer49ClaimReviewQueueFindsConflictsAndAutomationSensitiveClaims(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{Records: []PersonRecord{{
		ID:                 "alice",
		DisplayName:        "Alice Petrov",
		EntityKind:         EntityKindPerson,
		VerificationStatus: DefaultVerificationStatus,
		OntologyClaims: []OntologyClaim{
			{Domain: OntologyClaimDomainCommunication, Field: "preferred_channel", Value: "email", Confidence: 0.7, Weight: 0.7, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "contact", FirstSeenAt: now, LastSeenAt: now},
			{Domain: OntologyClaimDomainCommunication, Field: "preferred_channel", Value: "telegram", Confidence: 0.7, Weight: 0.7, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "contact", FirstSeenAt: now, LastSeenAt: now},
			{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.8, Weight: 0.8, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: VerifiedStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now},
		},
	}}}
	report := BuildClaimReviewQueue(workspace, ClaimReviewQueueQuery{Dossier: EntityDossierQuery{Limit: 10}})
	if report.ReturnedClaims != 2 || report.ConflictClaims != 2 || report.AutomationSensitiveClaims != 2 {
		t.Fatalf("expected only conflicting review-pending contact claims, got %#v", report)
	}
	verified := BuildClaimReviewQueue(workspace, ClaimReviewQueueQuery{Dossier: EntityDossierQuery{Limit: 10}, IncludeVerified: true, Domain: OntologyClaimDomainCapability})
	if verified.VerifiedClaims != 1 || len(verified.Items) != 1 || verified.Items[0].Claim.Value != "Go" {
		t.Fatalf("expected verified skill claim when requested, got %#v", verified)
	}
}

func TestLayer49ReviewOntologyClaimApprovesAndPromotesStructuredField(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	claim := OntologyClaim{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.82, Weight: 0.82, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now}
	stored, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: DefaultVerificationStatus, OntologyClaims: []OntologyClaim{claim}, Confidence: 0.7})
	if err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	result, err := store.ReviewOntologyClaim(OntologyClaimReviewDecision{RecordID: stored.ID, ClaimKey: OntologyClaimKey(claim), Action: OntologyClaimReviewActionApprove, PromoteToStructuredFields: true, Actor: "unit_test"})
	if err != nil {
		t.Fatalf("ReviewOntologyClaim failed: %v", err)
	}
	if result.Claim.VerificationStatus != VerifiedStatus {
		t.Fatalf("expected verified claim, got %#v", result.Claim)
	}
	if len(result.PromotedFields) != 1 || result.PromotedFields[0] != "ontology_facets.skill" {
		t.Fatalf("expected skill promotion, got %#v", result.PromotedFields)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if snapshot.Version != CurrentPeopleWorkspaceVersion {
		t.Fatalf("expected migrated workspace version %d, got %d", CurrentPeopleWorkspaceVersion, snapshot.Version)
	}
	if len(snapshot.Records) != 1 || len(snapshot.Records[0].OntologyFacets) != 1 || snapshot.Records[0].OntologyFacets[0].Value != "Go" {
		t.Fatalf("expected promoted facet in snapshot, got %#v", snapshot.Records)
	}
}

func TestLayer49NormalizeOntologyClaimsKeepsVerifiedDuplicateStatus(t *testing.T) {
	claims := normalizeOntologyClaims([]OntologyClaim{
		{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", VerificationStatus: DefaultVerificationStatus, Confidence: 0.5, Source: OntologyClaimSourceConversationHeuristic},
		{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go", VerificationStatus: VerifiedStatus, Confidence: 0.9, Source: OntologyClaimSourceManual},
	})
	if len(claims) != 1 || claims[0].VerificationStatus != VerifiedStatus || claims[0].Confidence != 0.9 {
		t.Fatalf("expected duplicate claim to retain verified status and higher confidence, got %#v", claims)
	}
}

func TestLayer49WorkspaceMigrationReportPlansV1ToV2(t *testing.T) {
	report := BuildWorkspaceMigrationReport(Workspace{Version: 1})
	if !report.NeedsMigration || report.TargetVersion != CurrentPeopleWorkspaceVersion || len(report.Steps) != 1 {
		t.Fatalf("expected v1 to v2 migration plan, got %#v", report)
	}
}

func TestLayer49StoreMigrationReportReadsRawVersionBeforeSnapshotMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "people.json")
	data, err := json.Marshal(Workspace{Version: 1, Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", OntologyClaims: []OntologyClaim{{Domain: OntologyClaimDomainCapability, Field: "skill", Value: "Go"}}}}})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("osWriteFile failed: %v", err)
	}
	store, err := NewStore(path, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	report, err := store.MigrationReport()
	if err != nil {
		t.Fatalf("MigrationReport failed: %v", err)
	}
	if !report.NeedsMigration || report.CurrentVersion != 1 {
		t.Fatalf("expected raw v1 migration report, got %#v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if snapshot.Version != CurrentPeopleWorkspaceVersion || snapshot.Records[0].OntologyClaims[0].EvidenceCount == 0 {
		t.Fatalf("expected migrated snapshot with claim metadata, got %#v", snapshot)
	}
}
