package people

import (
	"fmt"
	"strconv"
	"strings"
)

// OntologyClaimFieldDiff describes one field-level claim mutation for visual review and audit previews.
type OntologyClaimFieldDiff struct {
	// Field is the normalized claim field name that changed, for example value, confidence, or verification_status.
	Field string `json:"field"`
	// Before stores the pre-review value rendered as compact text for table and JSONL diagnostics.
	Before string `json:"before,omitempty"`
	// After stores the post-review value rendered as compact text for table and JSONL diagnostics.
	After string `json:"after,omitempty"`
	// Severity is informational, review, or sensitive depending on the automation impact of the field.
	Severity string `json:"severity"`
	// Explanation describes why the change matters to an operator before applying the edit.
	Explanation string `json:"explanation"`
}

// BuildOntologyClaimDiff returns a stable, bounded field-by-field diff between two normalized ontology claims.
func BuildOntologyClaimDiff(before OntologyClaim, after OntologyClaim) []OntologyClaimFieldDiff {
	before = normalizeSingleOntologyClaim(before)
	after = normalizeSingleOntologyClaim(after)
	diff := make([]OntologyClaimFieldDiff, 0, 12)
	appendStringDiff := func(field string, oldValue string, newValue string) {
		oldValue = boundedHumanText(oldValue, 500)
		newValue = boundedHumanText(newValue, 500)
		if oldValue == newValue {
			return
		}
		diff = append(diff, OntologyClaimFieldDiff{Field: field, Before: oldValue, After: newValue, Severity: claimDiffSeverity(field, newValue), Explanation: claimDiffExplanation(field)})
	}
	appendFloatDiff := func(field string, oldValue float64, newValue float64) {
		if fmt.Sprintf("%.4f", oldValue) == fmt.Sprintf("%.4f", newValue) {
			return
		}
		diff = append(diff, OntologyClaimFieldDiff{Field: field, Before: strconv.FormatFloat(oldValue, 'f', 4, 64), After: strconv.FormatFloat(newValue, 'f', 4, 64), Severity: claimDiffSeverity(field, ""), Explanation: claimDiffExplanation(field)})
	}
	appendIntDiff := func(field string, oldValue int, newValue int) {
		if oldValue == newValue {
			return
		}
		diff = append(diff, OntologyClaimFieldDiff{Field: field, Before: strconv.Itoa(oldValue), After: strconv.Itoa(newValue), Severity: claimDiffSeverity(field, ""), Explanation: claimDiffExplanation(field)})
	}
	appendStringDiff("domain", before.Domain, after.Domain)
	appendStringDiff("field", before.Field, after.Field)
	appendStringDiff("value", before.Value, after.Value)
	appendStringDiff("unit", before.Unit, after.Unit)
	appendStringDiff("qualifier", before.Qualifier, after.Qualifier)
	appendFloatDiff("confidence", before.Confidence, after.Confidence)
	appendFloatDiff("weight", before.Weight, after.Weight)
	appendStringDiff("source", before.Source, after.Source)
	appendStringDiff("verification_status", before.VerificationStatus, after.VerificationStatus)
	appendStringDiff("sensitivity", before.Sensitivity, after.Sensitivity)
	appendIntDiff("evidence_count", before.EvidenceCount, after.EvidenceCount)
	return diff
}

// SummarizeOntologyClaimDiff returns a compact operator-readable description of a claim diff.
func SummarizeOntologyClaimDiff(diff []OntologyClaimFieldDiff) []string {
	summary := make([]string, 0, len(diff))
	for _, item := range diff {
		field := normalizeLooseToken(item.Field, 80)
		if field == "" {
			continue
		}
		before := strings.TrimSpace(item.Before)
		after := strings.TrimSpace(item.After)
		if before == "" {
			before = "<empty>"
		}
		if after == "" {
			after = "<empty>"
		}
		summary = append(summary, field+": "+before+" -> "+after)
	}
	return summary
}

// claimDiffSeverity assigns operator-facing severity to an ontology claim field mutation.
func claimDiffSeverity(field string, newValue string) string {
	field = normalizeLooseToken(field, 80)
	switch field {
	case "value", "domain", "field", "sensitivity":
		if normalizeLooseToken(newValue, 80) == "restricted" || normalizeLooseToken(newValue, 80) == "confidential" {
			return "sensitive"
		}
		return "review"
	case "verification_status":
		return "review"
	default:
		return "informational"
	}
}

// claimDiffExplanation explains why a claim-field mutation matters before apply.
func claimDiffExplanation(field string) string {
	switch normalizeLooseToken(field, 80) {
	case "domain", "field":
		return "Changing the claim address changes how the ontology, quality gates, and graph projection classify the fact."
	case "value":
		return "Changing the value changes the actual fact candidate shown to the user and used by local readiness gates."
	case "verification_status":
		return "Changing review status controls whether local automation can treat the claim as trusted."
	case "sensitivity":
		return "Changing sensitivity affects export, UI preview, and automation-safety policy."
	case "confidence", "weight":
		return "Changing scoring influences ranking and graph edge strength but does not verify the external fact."
	case "source":
		return "Changing source affects provenance and audit interpretation."
	case "evidence_count":
		return "Changing evidence count affects quality heuristics for repeated observations."
	default:
		return "This field changed during claim adjudication and should be visible before the operation is applied."
	}
}
