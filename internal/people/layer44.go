package people

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

// AnnotationProtocolPolicy defines reviewer-agreement, adjudication, and hard-negative sampling controls for corpus curation.
type AnnotationProtocolPolicy struct {
	// MinReviewers is the minimum number of independent reviewers expected before a pair is considered protocol-complete.
	MinReviewers int `json:"min_reviewers"`
	// AgreementThreshold is the minimum majority ratio required before a pair can avoid adjudication.
	AgreementThreshold float64 `json:"agreement_threshold"`
	// HardNegativeLimit bounds how many reviewable negative candidates are returned for annotation expansion.
	HardNegativeLimit int `json:"hard_negative_limit"`
	// HardNegativeMinScore keeps only candidate pairs that are similar enough to be useful as hard negatives.
	HardNegativeMinScore float64 `json:"hard_negative_min_score"`
	// HardNegativeMaxScore rejects pairs that are too likely to be duplicates and should be handled by normal duplicate review first.
	HardNegativeMaxScore float64 `json:"hard_negative_max_score"`
}

// AnnotationReviewerVote is one normalized reviewer decision for a pair of entity records.
type AnnotationReviewerVote struct {
	// AnnotationID identifies the stored annotation row that supplied this decision.
	AnnotationID string `json:"annotation_id"`
	// Annotator identifies the UI, reviewer, importer, or adjudicator that supplied the label.
	Annotator string `json:"annotator,omitempty"`
	// SameEntity is the reviewed label: true means both records refer to the same real-world entity.
	SameEntity bool `json:"same_entity"`
	// Status is needs_review, approved, or rejected.
	Status string `json:"status"`
	// UpdatedAt is the UTC time when the reviewed decision last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Note stores a bounded reviewer explanation.
	Note string `json:"note,omitempty"`
}

// AnnotationPairAgreement summarizes reviewer consensus for one entity-linking pair.
type AnnotationPairAgreement struct {
	// PairKey is the stable unordered key for the two entity IDs.
	PairKey string `json:"pair_key"`
	// LeftID identifies the first entity record in the pair.
	LeftID string `json:"left_id"`
	// RightID identifies the second entity record in the pair.
	RightID string `json:"right_id"`
	// Left stores a bounded preview of the first entity for reviewer context.
	Left EntityLinkRecordPreview `json:"left"`
	// Right stores a bounded preview of the second entity for reviewer context.
	Right EntityLinkRecordPreview `json:"right"`
	// Votes contains approved and rejected reviewer decisions for this pair.
	Votes []AnnotationReviewerVote `json:"votes"`
	// ReviewerCount is the number of distinct non-empty annotator identities represented in Votes.
	ReviewerCount int `json:"reviewer_count"`
	// SameVotes is the number of votes marking the pair as same-entity.
	SameVotes int `json:"same_votes"`
	// DifferentVotes is the number of votes marking the pair as different entities.
	DifferentVotes int `json:"different_votes"`
	// AgreementRatio is the majority share across same/different votes.
	AgreementRatio float64 `json:"agreement_ratio"`
	// ConsensusLabel is same_entity, different_entity, or unresolved.
	ConsensusLabel string `json:"consensus_label"`
	// NeedsAdjudication is true when reviewer count or agreement does not satisfy the active protocol policy.
	NeedsAdjudication bool `json:"needs_adjudication"`
	// Adjudicated is true when an adjudicator vote already exists for this pair.
	Adjudicated bool `json:"adjudicated"`
}

// HardNegativeSample is a candidate pair that looks similar enough to be useful but is not currently above the duplicate threshold.
type HardNegativeSample struct {
	// CaseID is the stable suggested fixture case ID.
	CaseID string `json:"case_id"`
	// Left stores a bounded preview of the first entity.
	Left EntityLinkRecordPreview `json:"left"`
	// Right stores a bounded preview of the second entity.
	Right EntityLinkRecordPreview `json:"right"`
	// Score is the deterministic duplicate score that made the pair a useful hard negative.
	Score float64 `json:"score"`
	// Reasons contains bounded similarity features useful to reviewers.
	Reasons []string `json:"reasons,omitempty"`
}

// AnnotationProtocolReport combines reviewer agreement diagnostics, adjudication needs, and hard-negative proposals.
type AnnotationProtocolReport struct {
	// GeneratedAt is the UTC time used to build the report.
	GeneratedAt time.Time `json:"generated_at"`
	// Policy is the normalized protocol policy applied to this report.
	Policy AnnotationProtocolPolicy `json:"policy"`
	// PairAgreements contains one consensus row per annotated pair.
	PairAgreements []AnnotationPairAgreement `json:"pair_agreements"`
	// NeedsAdjudication contains pairs that require reviewer or adjudicator action.
	NeedsAdjudication []AnnotationPairAgreement `json:"needs_adjudication"`
	// HardNegatives contains sampled difficult negative candidates that can be routed into annotation.
	HardNegatives []HardNegativeSample `json:"hard_negatives"`
	// HardNegativeStrata groups sampled candidates by inferred language/script and entity-kind pair.
	HardNegativeStrata []HardNegativeStratum `json:"hard_negative_strata,omitempty"`
	// Summary stores compact counts for UI dashboards and CI checks.
	Summary map[string]int `json:"summary"`
	// Explanation describes what the report can and cannot prove.
	Explanation string `json:"explanation"`
}

// EntityLinkAdjudicationRequest records an explicit final decision for a disputed or under-reviewed pair.
type EntityLinkAdjudicationRequest struct {
	// LeftID identifies the first entity record.
	LeftID string `json:"left_id"`
	// RightID identifies the second entity record.
	RightID string `json:"right_id"`
	// SameEntity is the final adjudicated label.
	SameEntity bool `json:"same_entity"`
	// Adjudicator identifies the reviewer or tool making the final decision.
	Adjudicator string `json:"adjudicator,omitempty"`
	// Note stores a bounded explanation for the adjudication decision.
	Note string `json:"note,omitempty"`
}

// PrivacyGovernanceExportRequest defines output controls for a signed privacy-audit governance report.
type PrivacyGovernanceExportRequest struct {
	// SignerID identifies the local operator, policy engine, or environment that generated the report.
	SignerID string `json:"signer_id,omitempty"`
	// HMACKey is an optional secret used to produce an HMAC-SHA256 report signature.
	HMACKey string `json:"hmac_key,omitempty"`
	// Format selects json, jsonl, or pdf when a downloadable governance artifact is requested.
	Format string `json:"format,omitempty"`
	// DetachedSignature requests verifier-facing signature material outside the downloadable payload.
	DetachedSignature bool `json:"detached_signature,omitempty"`
	// IncludeRecords permits including a bounded non-secret entity summary in the report.
	IncludeRecords bool `json:"include_records,omitempty"`
}

// PrivacyGovernanceExport is a canonical JSON governance report with digest and optional HMAC signature.
type PrivacyGovernanceExport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// SignerID identifies the local operator or environment that generated the export.
	SignerID string `json:"signer_id,omitempty"`
	// PrivacyAudit contains field-level privacy and retention metadata findings.
	PrivacyAudit PrivacyAuditReport `json:"privacy_audit"`
	// OntologyCoverage contains structured entity-memory coverage diagnostics.
	OntologyCoverage OntologyCoverageReport `json:"ontology_coverage"`
	// CorpusQuality contains entity-linking fixture quality diagnostics for approved annotations.
	CorpusQuality EntityLinkCorpusQualityReport `json:"corpus_quality"`
	// Records contains optional bounded entity summaries when explicitly requested.
	Records []EntityLinkRecordPreview `json:"records,omitempty"`
	// DigestSHA256 is the SHA-256 digest of the canonical report payload before the digest/signature fields were attached.
	DigestSHA256 string `json:"digest_sha256"`
	// SignatureAlgorithm identifies the signature algorithm, currently empty or hmac-sha256.
	SignatureAlgorithm string `json:"signature_algorithm,omitempty"`
	// Signature is the optional HMAC-SHA256 over DigestSHA256.
	Signature string `json:"signature,omitempty"`
	// Explanation describes the report boundary.
	Explanation string `json:"explanation"`
}

// AnnotationProtocolReport builds agreement and hard-negative diagnostics for the current annotation workspace.
func (s *Store) AnnotationProtocolReport(policy AnnotationProtocolPolicy) (AnnotationProtocolReport, error) {
	if s == nil {
		return AnnotationProtocolReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return AnnotationProtocolReport{}, err
	}
	return BuildAnnotationProtocolReport(workspace, policy), nil
}

// AdjudicateEntityLinkPair stores a final approved annotation row for a disputed or under-reviewed pair.
func (s *Store) AdjudicateEntityLinkPair(request EntityLinkAdjudicationRequest) (EntityLinkAnnotation, AnnotationProtocolReport, error) {
	if s == nil {
		return EntityLinkAnnotation{}, AnnotationProtocolReport{}, errors.New("people store is disabled")
	}
	annotationRequest := EntityLinkAnnotationRequest{LeftID: request.LeftID, RightID: request.RightID, SameEntity: request.SameEntity, Status: EntityLinkAnnotationApproved, Annotator: "adjudicator:" + boundedHumanText(request.Adjudicator, 80), Note: request.Note}
	annotationRequest.ID = stableAnnotationID("adjudication:"+sanitizeID(request.LeftID), sanitizeID(request.RightID))
	annotation, err := s.SaveEntityLinkAnnotation(annotationRequest)
	if err != nil {
		return EntityLinkAnnotation{}, AnnotationProtocolReport{}, err
	}
	report, err := s.AnnotationProtocolReport(AnnotationProtocolPolicy{})
	return annotation, report, err
}

// PrivacyGovernanceExport returns a canonical, digestable privacy governance report for archival or operator review.
func (s *Store) PrivacyGovernanceExport(request PrivacyGovernanceExportRequest) (PrivacyGovernanceExport, error) {
	if s == nil {
		return PrivacyGovernanceExport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PrivacyGovernanceExport{}, err
	}
	return BuildPrivacyGovernanceExport(workspace, request), nil
}

// BuildAnnotationProtocolReport computes reviewer agreement, adjudication needs, and hard-negative candidates.
func BuildAnnotationProtocolReport(workspace Workspace, policy AnnotationProtocolPolicy) AnnotationProtocolReport {
	workspace.ensure()
	policy = normalizeAnnotationProtocolPolicy(policy)
	pairs := map[string]*AnnotationPairAgreement{}
	for _, annotation := range normalizeEntityLinkAnnotations(workspace.CorpusAnnotations) {
		key := pairKey(annotation.LeftID, annotation.RightID)
		if key == "" {
			continue
		}
		row := pairs[key]
		if row == nil {
			row = &AnnotationPairAgreement{PairKey: key, LeftID: annotation.LeftID, RightID: annotation.RightID, Left: annotation.Left, Right: annotation.Right}
			pairs[key] = row
		}
		vote := AnnotationReviewerVote{AnnotationID: annotation.ID, Annotator: boundedHumanText(annotation.Annotator, 80), SameEntity: annotation.SameEntity, Status: annotation.Status, UpdatedAt: annotation.UpdatedAt, Note: boundedHumanText(annotation.Note, 240)}
		row.Votes = append(row.Votes, vote)
		if strings.Contains(strings.ToLower(annotation.Annotator), "adjudicator") || strings.Contains(strings.ToLower(annotation.ID), "adjudication") {
			row.Adjudicated = true
		}
	}
	agreements := make([]AnnotationPairAgreement, 0, len(pairs))
	needs := make([]AnnotationPairAgreement, 0)
	for _, row := range pairs {
		finalizePairAgreement(row, policy)
		agreements = append(agreements, *row)
		if row.NeedsAdjudication {
			needs = append(needs, *row)
		}
	}
	sortPairAgreements(agreements)
	sortPairAgreements(needs)
	hardNegativeStrata := BuildStratifiedHardNegativeSamples(workspace, policy, 5)
	hardNegatives := FlattenHardNegativeStrata(hardNegativeStrata, policy.HardNegativeLimit)
	summary := map[string]int{"pairs": len(agreements), "needs_adjudication": len(needs), "hard_negatives": len(hardNegatives), "hard_negative_strata": len(hardNegativeStrata)}
	return AnnotationProtocolReport{GeneratedAt: time.Now().UTC(), Policy: policy, PairAgreements: agreements, NeedsAdjudication: needs, HardNegatives: hardNegatives, HardNegativeStrata: hardNegativeStrata, Summary: summary, Explanation: "Annotation protocol diagnostics measure reviewer agreement and propose stratified hard negatives. They do not prove corpus representativeness without an external sampling and adjudication policy."}
}

// BuildHardNegativeSamples returns similar but sub-threshold pairs for explicit negative-label review.
func BuildHardNegativeSamples(workspace Workspace, policy AnnotationProtocolPolicy) []HardNegativeSample {
	policy = normalizeAnnotationProtocolPolicy(policy)
	return FlattenHardNegativeStrata(BuildStratifiedHardNegativeSamples(workspace, policy, 5), policy.HardNegativeLimit)
}

// BuildPrivacyGovernanceExport creates a digestable privacy report with optional HMAC signing.
func BuildPrivacyGovernanceExport(workspace Workspace, request PrivacyGovernanceExportRequest) PrivacyGovernanceExport {
	workspace.ensure()
	export := PrivacyGovernanceExport{GeneratedAt: time.Now().UTC(), SignerID: boundedHumanText(request.SignerID, 120), PrivacyAudit: BuildPrivacyAuditReport(workspace), OntologyCoverage: BuildOntologyCoverageReport(workspace), CorpusQuality: AnalyzeEntityLinkFixture(EntityLinkFixtureFromAnnotations(workspace.CorpusAnnotations)), Explanation: "This governance export is a local report over retained metadata. HMAC signatures are only meaningful when the verification key is managed outside the exported file."}
	if request.IncludeRecords {
		export.Records = make([]EntityLinkRecordPreview, 0, len(workspace.Records))
		for _, record := range workspace.Records {
			export.Records = append(export.Records, previewFromRecord(record))
		}
	}
	canonical := export
	canonical.DigestSHA256 = ""
	canonical.SignatureAlgorithm = ""
	canonical.Signature = ""
	payload, _ := json.Marshal(canonical)
	digest := sha256.Sum256(payload)
	export.DigestSHA256 = hex.EncodeToString(digest[:])
	if strings.TrimSpace(request.HMACKey) != "" {
		mac := hmac.New(sha256.New, []byte(request.HMACKey))
		_, _ = mac.Write([]byte(export.DigestSHA256))
		export.SignatureAlgorithm = "hmac-sha256"
		export.Signature = hex.EncodeToString(mac.Sum(nil))
	}
	return export
}

func normalizeAnnotationProtocolPolicy(policy AnnotationProtocolPolicy) AnnotationProtocolPolicy {
	if policy.MinReviewers <= 0 {
		policy.MinReviewers = 2
	}
	if policy.AgreementThreshold <= 0 || policy.AgreementThreshold > 1 {
		policy.AgreementThreshold = 0.67
	}
	if policy.HardNegativeLimit <= 0 || policy.HardNegativeLimit > 200 {
		policy.HardNegativeLimit = 50
	}
	policy.HardNegativeMinScore = clamp01(policy.HardNegativeMinScore)
	if policy.HardNegativeMinScore == 0 {
		policy.HardNegativeMinScore = 0.25
	}
	policy.HardNegativeMaxScore = clamp01(policy.HardNegativeMaxScore)
	if policy.HardNegativeMaxScore == 0 || policy.HardNegativeMaxScore <= policy.HardNegativeMinScore {
		policy.HardNegativeMaxScore = 0.69
	}
	return policy
}

func finalizePairAgreement(row *AnnotationPairAgreement, policy AnnotationProtocolPolicy) {
	reviewers := map[string]struct{}{}
	for _, vote := range row.Votes {
		if vote.Status == EntityLinkAnnotationRejected {
			continue
		}
		annotator := strings.TrimSpace(vote.Annotator)
		if annotator == "" {
			annotator = vote.AnnotationID
		}
		reviewers[annotator] = struct{}{}
		if vote.SameEntity {
			row.SameVotes++
		} else {
			row.DifferentVotes++
		}
	}
	row.ReviewerCount = len(reviewers)
	total := row.SameVotes + row.DifferentVotes
	if total == 0 {
		row.ConsensusLabel = "unresolved"
		row.NeedsAdjudication = true
		return
	}
	majority := row.SameVotes
	row.ConsensusLabel = "same_entity"
	if row.DifferentVotes > majority {
		majority = row.DifferentVotes
		row.ConsensusLabel = "different_entity"
	}
	if row.SameVotes == row.DifferentVotes {
		row.ConsensusLabel = "unresolved"
	}
	row.AgreementRatio = float64(majority) / float64(total)
	row.NeedsAdjudication = !row.Adjudicated && (row.ReviewerCount < policy.MinReviewers || row.AgreementRatio < policy.AgreementThreshold || row.ConsensusLabel == "unresolved")
}

func sortPairAgreements(values []AnnotationPairAgreement) {
	sort.SliceStable(values, func(left int, right int) bool {
		if values[left].NeedsAdjudication != values[right].NeedsAdjudication {
			return values[left].NeedsAdjudication
		}
		if values[left].AgreementRatio == values[right].AgreementRatio {
			return values[left].PairKey < values[right].PairKey
		}
		return values[left].AgreementRatio < values[right].AgreementRatio
	})
}

func stablePairSuffix(leftID string, rightID string) string {
	key := pairKey(leftID, rightID)
	digest := sha256.Sum256([]byte(key))
	return hex.EncodeToString(digest[:])[:16]
}
