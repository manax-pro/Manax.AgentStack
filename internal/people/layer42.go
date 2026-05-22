package people

import (
	"sort"
	"strings"
	"time"
)

// EntityLinkCorpusQualityReport describes corpus balance, coverage, and regression-gate outcome.
type EntityLinkCorpusQualityReport struct {
	// GeneratedAt is the UTC time used for this report.
	GeneratedAt time.Time `json:"generated_at"`
	// Total is the number of labeled pair cases in the corpus.
	Total int `json:"total"`
	// PositivePairs counts cases labeled as the same entity.
	PositivePairs int `json:"positive_pairs"`
	// NegativePairs counts cases labeled as different entities.
	NegativePairs int `json:"negative_pairs"`
	// HardNegativePairs counts negative cases that still share at least one duplicate-like signal.
	HardNegativePairs int `json:"hard_negative_pairs"`
	// ByLanguage counts cases by explicit language tag or script fallback.
	ByLanguage map[string]int `json:"by_language,omitempty"`
	// ByEntityKind counts left/right entity kinds seen in the corpus.
	ByEntityKind map[string]int `json:"by_entity_kind,omitempty"`
	// DuplicateCaseIDs lists duplicate fixture IDs that should be fixed by corpus maintainers.
	DuplicateCaseIDs []string `json:"duplicate_case_ids,omitempty"`
	// MissingCaseIDs counts pair rows that lacked explicit IDs before normalization.
	MissingCaseIDs int `json:"missing_case_ids"`
	// Warnings contains bounded actionable corpus-quality findings.
	Warnings []string `json:"warnings,omitempty"`
	// Evaluation contains the duplicate-linking regression-gate result for this corpus.
	Evaluation EntityLinkGateResult `json:"evaluation"`
	// Explanation describes the report boundary.
	Explanation string `json:"explanation"`
}

// OntologyCoverageReport summarizes how complete the entity ontology fields are in a people workspace.
type OntologyCoverageReport struct {
	// GeneratedAt is the UTC time used for this report.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalRecords is the number of normalized entity records considered.
	TotalRecords int `json:"total_records"`
	// ByKind counts records by normalized entity kind.
	ByKind map[string]int `json:"by_kind"`
	// ByVerificationStatus counts records by needs_review, verified, or rejected status.
	ByVerificationStatus map[string]int `json:"by_verification_status"`
	// MissingFields counts important ontology fields that are absent on otherwise eligible records.
	MissingFields map[string]int `json:"missing_fields"`
	// CoverageRatio stores field coverage in the [0,1] range for UI ranking.
	CoverageRatio map[string]float64 `json:"coverage_ratio"`
	// ReviewRecommendations contains concise maintenance suggestions.
	ReviewRecommendations []string `json:"review_recommendations,omitempty"`
}

// AnalyzeEntityLinkFixture builds a corpus-quality report and runs the configured entity-linking gate.
func AnalyzeEntityLinkFixture(fixture EntityLinkFixtureFile) EntityLinkCorpusQualityReport {
	fixture.Cases = normalizeEntityLinkCases(fixture.Cases)
	threshold := fixture.Threshold
	if threshold <= 0 {
		threshold = 0.7
	}
	budget := fixture.FalseMergeBudget
	if budget <= 0 {
		budget = 0.02
	}
	gate := fixture.Gate
	if gate.MinTotal == 0 && gate.MinPrecision == 0 && gate.MinRecall == 0 && gate.MinF1 == 0 && gate.MaxFalseMergeRate == 0 && gate.MaxFalsePositives == 0 {
		gate = EntityLinkGateThresholds{MinPrecision: 0.95, MinRecall: 0.8, MinF1: 0.85, MaxFalseMergeRate: budget, MinTotal: len(fixture.Cases)}
	}
	report := EntityLinkCorpusQualityReport{GeneratedAt: time.Now().UTC(), ByLanguage: map[string]int{}, ByEntityKind: map[string]int{}, Explanation: "Corpus quality is measured structurally and by the deterministic duplicate-linking gate. This is not a substitute for human annotation policy or inter-annotator agreement."}
	seenIDs := map[string]struct{}{}
	duplicateIDs := map[string]struct{}{}
	for _, item := range fixture.Cases {
		report.Total++
		if item.SameEntity {
			report.PositivePairs++
		} else {
			report.NegativePairs++
			if isHardNegativePair(item.Left, item.Right) {
				report.HardNegativePairs++
			}
		}
		id := strings.TrimSpace(item.ID)
		if id == "" {
			report.MissingCaseIDs++
		} else if _, ok := seenIDs[id]; ok {
			duplicateIDs[id] = struct{}{}
		} else {
			seenIDs[id] = struct{}{}
		}
		increment(report.ByEntityKind, nonEmptyString(item.Left.EntityKind, EntityKindUnknown))
		increment(report.ByEntityKind, nonEmptyString(item.Right.EntityKind, EntityKindUnknown))
		increment(report.ByLanguage, inferredCaseLanguage(item))
	}
	for id := range duplicateIDs {
		report.DuplicateCaseIDs = append(report.DuplicateCaseIDs, id)
	}
	sort.Strings(report.DuplicateCaseIDs)
	report.Warnings = corpusWarnings(report)
	report.Evaluation = EvaluateEntityLinkingGate(fixture.Cases, threshold, budget, gate)
	return report
}

// BuildOntologyCoverageReport summarizes how much of the entity ontology is populated and reviewed.
func BuildOntologyCoverageReport(workspace Workspace) OntologyCoverageReport {
	workspace.ensure()
	report := OntologyCoverageReport{GeneratedAt: time.Now().UTC(), ByKind: map[string]int{}, ByVerificationStatus: map[string]int{}, MissingFields: map[string]int{}, CoverageRatio: map[string]float64{}}
	for _, raw := range workspace.Records {
		record := NormalizeRecord(raw)
		report.TotalRecords++
		increment(report.ByKind, record.EntityKind)
		increment(report.ByVerificationStatus, record.VerificationStatus)
		trackOntologyField(report.MissingFields, "display_name", record.DisplayName != "")
		trackOntologyField(report.MissingFields, "importance_to_user", record.ImportanceToUser != "")
		trackOntologyField(report.MissingFields, "current_state", record.CurrentState != "")
		trackOntologyField(report.MissingFields, "privacy_retention", record.PrivacyPolicy.Retention != "")
		if record.EntityKind == EntityKindPerson {
			trackOntologyField(report.MissingFields, "person_relationship", record.RelationshipToUser != "")
			trackOntologyField(report.MissingFields, "person_contact_or_social", len(record.Contacts)+len(record.SocialAccounts) > 0)
			trackOntologyField(report.MissingFields, "person_preference_or_date", len(record.Preferences)+len(record.ImportantDates) > 0)
		} else if record.EntityKind != EntityKindUnknown {
			trackOntologyField(report.MissingFields, "organization_activity", record.LegalProfile.ActivitySummary != "")
			trackOntologyField(report.MissingFields, "organization_jurisdiction", record.LegalProfile.Jurisdiction != "")
			trackOntologyField(report.MissingFields, "organization_market", len(record.LegalProfile.MarketOrientation) > 0)
		}
	}
	for field, missing := range report.MissingFields {
		if report.TotalRecords == 0 {
			report.CoverageRatio[field] = 0
		} else {
			report.CoverageRatio[field] = 1 - float64(missing)/float64(report.TotalRecords)
		}
	}
	report.ReviewRecommendations = ontologyRecommendations(report)
	return report
}

// LoadAndAnalyzeEntityLinkFixtureFile reads a fixture file and returns a structural quality report plus gate output.
func LoadAndAnalyzeEntityLinkFixtureFile(path string) (EntityLinkCorpusQualityReport, error) {
	fixture, err := LoadEntityLinkFixtureFile(path)
	if err != nil {
		return EntityLinkCorpusQualityReport{}, err
	}
	return AnalyzeEntityLinkFixture(fixture), nil
}

func isHardNegativePair(left PersonRecord, right PersonRecord) bool {
	left = normalizedEvaluationRecord(left, "left")
	right = normalizedEvaluationRecord(right, "right")
	score, reasons := duplicateScore(left, right)
	return score >= 0.35 || len(reasons) > 0
}

func inferredCaseLanguage(item EntityLinkEvaluationCase) string {
	text := strings.ToLower(item.ID + " " + item.Left.DisplayName + " " + item.Right.DisplayName + " " + item.Left.Notes + " " + item.Right.Notes)
	switch {
	case containsRuneRange(text, '\u0400', '\u04ff'):
		return "cyrillic"
	case containsRuneRange(text, '\u0600', '\u06ff'):
		return "arabic"
	case containsRuneRange(text, '\u4e00', '\u9fff'):
		return "cjk"
	case containsRuneRange(text, '\u0590', '\u05ff'):
		return "hebrew"
	default:
		return "latin_or_unspecified"
	}
}

func containsRuneRange(value string, low rune, high rune) bool {
	for _, r := range value {
		if r >= low && r <= high {
			return true
		}
	}
	return false
}

func corpusWarnings(report EntityLinkCorpusQualityReport) []string {
	warnings := make([]string, 0)
	if report.Total < 50 {
		warnings = append(warnings, "fixture is too small for production-quality multilingual entity-linking claims")
	}
	if report.NegativePairs == 0 || report.PositivePairs == 0 {
		warnings = append(warnings, "fixture must contain both duplicate and non-duplicate pairs")
	}
	if report.NegativePairs > 0 && report.HardNegativePairs*4 < report.NegativePairs {
		warnings = append(warnings, "hard negatives are underrepresented; false-merge risk will be underestimated")
	}
	if len(report.ByLanguage) < 3 {
		warnings = append(warnings, "language/script coverage is narrow for a multilingual corpus")
	}
	if len(report.DuplicateCaseIDs) > 0 {
		warnings = append(warnings, "duplicate case IDs found: "+strings.Join(report.DuplicateCaseIDs, ", "))
	}
	if report.MissingCaseIDs > 0 {
		warnings = append(warnings, "some cases lack explicit stable IDs")
	}
	return warnings
}

func ontologyRecommendations(report OntologyCoverageReport) []string {
	recs := make([]string, 0)
	if report.TotalRecords == 0 {
		return []string{"entity registry is empty"}
	}
	if report.ByVerificationStatus[DefaultVerificationStatus] > report.ByVerificationStatus[VerifiedStatus] {
		recs = append(recs, "review queue is larger than verified memory; prioritize verification before automation")
	}
	for field, ratio := range report.CoverageRatio {
		if ratio < 0.5 {
			recs = append(recs, "low ontology coverage for "+field)
		}
	}
	sort.Strings(recs)
	return recs
}

func increment(counts map[string]int, key string) {
	key = strings.TrimSpace(key)
	if key == "" {
		key = "unspecified"
	}
	counts[key]++
}

func trackOntologyField(missing map[string]int, field string, present bool) {
	if !present {
		missing[field]++
	}
}
