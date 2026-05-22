package people

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

type claimValidationGoldenFile struct {
	Cases []claimValidationGoldenCase `json:"cases"`
}

type claimValidationGoldenCase struct {
	Name           string        `json:"name"`
	RecordID       string        `json:"record_id"`
	Claim          OntologyClaim `json:"claim"`
	ExpectBlocking bool          `json:"expect_blocking"`
	ExpectCode     string        `json:"expect_code,omitempty"`
}

func TestLayer54ClaimValidationGoldenFixtures(t *testing.T) {
	data, err := os.ReadFile("testdata/claim_validation_golden.json")
	if err != nil {
		t.Fatalf("failed to read golden fixtures: %v", err)
	}
	var file claimValidationGoldenFile
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatalf("failed to parse golden fixtures: %v", err)
	}
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, OntologyClaims: []OntologyClaim{{Domain: OntologyClaimDomainIdentity, Field: "birthday", Value: "1990-01-02", Sensitivity: "personal", VerificationStatus: DefaultVerificationStatus, FirstSeenAt: time.Now().UTC(), LastSeenAt: time.Now().UTC(), EvidenceCount: 1}}}}}
	claimKey := OntologyClaimKey(workspace.Records[0].OntologyClaims[0])
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			decision := OntologyClaimReviewDecision{RecordID: tc.RecordID, ClaimKey: claimKey, Action: "edit", Replacement: &tc.Claim, Status: VerifiedStatus}
			report := BuildOntologyClaimValidationReport(workspace, decision)
			if report.Blocking != tc.ExpectBlocking {
				t.Fatalf("blocking mismatch: got %v want %v report=%+v", report.Blocking, tc.ExpectBlocking, report)
			}
			if tc.ExpectCode != "" && !strings.Contains(claimValidationFindingCodes(report.Findings), tc.ExpectCode) {
				t.Fatalf("expected finding code %q in %+v", tc.ExpectCode, report.Findings)
			}
		})
	}
}

func claimValidationFindingCodes(findings []OntologyClaimValidationFinding) string {
	codes := make([]string, 0, len(findings))
	for _, finding := range findings {
		codes = append(codes, finding.Code)
	}
	return strings.Join(codes, ",")
}
