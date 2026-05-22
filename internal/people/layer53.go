package people

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

const (
	// ClaimValidationSeverityInfo identifies non-blocking explanatory validation rows.
	ClaimValidationSeverityInfo = "info"
	// ClaimValidationSeverityWarning identifies non-blocking rows that require operator attention before trust promotion.
	ClaimValidationSeverityWarning = "warning"
	// ClaimValidationSeverityError identifies blocking validation rows that prevent applying an unsafe claim edit.
	ClaimValidationSeverityError = "error"
)

// OntologyClaimValidationFinding describes one field-level validation result for a claim adjudication request.
type OntologyClaimValidationFinding struct {
	// Field is the normalized claim or decision field that produced the finding.
	Field string `json:"field"`
	// Code is a stable machine-readable validation code for tests, UI filters, and audit logs.
	Code string `json:"code"`
	// Severity is info, warning, or error.
	Severity string `json:"severity"`
	// Message is a bounded operator-readable explanation of the validation result.
	Message string `json:"message"`
}

// OntologyClaimValidationReport contains side-by-side claim validation before an adjudication request is applied.
type OntologyClaimValidationReport struct {
	// GeneratedAt is the UTC time when the validation report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Valid reports whether the adjudication request has no error-level validation findings.
	Valid bool `json:"valid"`
	// Blocking reports whether applying the request should be rejected by the store.
	Blocking bool `json:"blocking"`
	// RecordID identifies the entity whose claim was validated.
	RecordID string `json:"record_id,omitempty"`
	// ClaimKey is the stable ontology-claim key supplied by the UI or resolved from ClaimIndex.
	ClaimKey string `json:"claim_key,omitempty"`
	// ClaimIndex is the resolved normalized claim index when available.
	ClaimIndex int `json:"claim_index,omitempty"`
	// Action is approve, reject, or edit after normalization.
	Action string `json:"action"`
	// Before stores the normalized claim before the requested adjudication.
	Before OntologyClaim `json:"before,omitempty"`
	// After stores the normalized claim that would exist after the requested adjudication.
	After OntologyClaim `json:"after,omitempty"`
	// Diff contains field-level before/after changes for side-by-side UI rendering.
	Diff []OntologyClaimFieldDiff `json:"diff,omitempty"`
	// Findings contains deterministic validation rows ordered by detection sequence.
	Findings []OntologyClaimValidationFinding `json:"findings,omitempty"`
	// Recommendations contains compact operator guidance derived from validation findings.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the local validation boundary to avoid treating heuristic checks as external fact verification.
	Explanation string `json:"explanation"`
}

// BuildOntologyClaimValidationReport validates a claim review decision without mutating the people workspace.
func BuildOntologyClaimValidationReport(workspace Workspace, decision OntologyClaimReviewDecision) OntologyClaimValidationReport {
	workspace.ensure()
	decision = normalizeClaimReviewDecision(decision)
	report := OntologyClaimValidationReport{GeneratedAt: time.Now().UTC(), Valid: true, RecordID: decision.RecordID, ClaimKey: strings.TrimSpace(decision.ClaimKey), ClaimIndex: decision.ClaimIndex, Action: decision.Action, Explanation: "Claim validation checks local schema shape, safe value formats, and automation-sensitive edits. It does not verify that a claim is true in the external world."}
	if decision.RecordID == "" {
		appendClaimValidationFinding(&report, "record_id", "record_id_required", ClaimValidationSeverityError, "record_id is required to validate a claim review decision.")
		finalizeClaimValidationReport(&report)
		return report
	}
	recordIndex := findRecordIndexByID(workspace.Records, decision.RecordID)
	if recordIndex < 0 {
		appendClaimValidationFinding(&report, "record_id", "record_not_found", ClaimValidationSeverityError, "The selected people record does not exist in the current workspace.")
		finalizeClaimValidationReport(&report)
		return report
	}
	record := NormalizeRecord(workspace.Records[recordIndex])
	claimIndex := findClaimIndex(record.OntologyClaims, decision.ClaimKey, decision.ClaimIndex)
	report.ClaimIndex = claimIndex
	if claimIndex < 0 {
		appendClaimValidationFinding(&report, "claim_key", "claim_not_found", ClaimValidationSeverityError, "The selected ontology claim does not exist in the current normalized record.")
		finalizeClaimValidationReport(&report)
		return report
	}
	before := record.OntologyClaims[claimIndex]
	after, ok := buildValidatedAfterClaim(before, decision, &report)
	report.Before = before
	report.After = after
	report.ClaimKey = nonEmptyString(report.ClaimKey, OntologyClaimKey(before))
	if ok {
		report.Diff = BuildOntologyClaimDiff(before, after)
		validateNormalizedClaimShape(&report, after, decision)
		validateClaimValueSemantics(&report, after)
		validateClaimAutomationSensitivity(&report, after, decision)
	}
	finalizeClaimValidationReport(&report)
	return report
}

// normalizeClaimReviewDecision trims and supplies safe defaults without changing the requested replacement payload.
func normalizeClaimReviewDecision(decision OntologyClaimReviewDecision) OntologyClaimReviewDecision {
	decision.RecordID = sanitizeID(decision.RecordID)
	decision.ClaimKey = strings.TrimSpace(decision.ClaimKey)
	decision.Action = normalizeLooseToken(decision.Action, 32)
	if decision.Action == "" {
		decision.Action = OntologyClaimReviewActionApprove
	}
	decision.Status = normalizeVerificationStatus(decision.Status)
	decision.Actor = boundedHumanText(decision.Actor, 80)
	decision.Note = boundedHumanText(decision.Note, 240)
	return decision
}

// buildValidatedAfterClaim computes the after-claim for validation without mutating a record.
func buildValidatedAfterClaim(before OntologyClaim, decision OntologyClaimReviewDecision, report *OntologyClaimValidationReport) (OntologyClaim, bool) {
	now := time.Now().UTC()
	switch decision.Action {
	case OntologyClaimReviewActionApprove:
		after := before
		after.VerificationStatus = VerifiedStatus
		after.LastSeenAt = now
		return normalizeSingleOntologyClaim(after), true
	case OntologyClaimReviewActionReject:
		after := before
		after.VerificationStatus = RejectedStatus
		after.LastSeenAt = now
		return normalizeSingleOntologyClaim(after), true
	case OntologyClaimReviewActionEdit:
		if decision.Replacement == nil {
			appendClaimValidationFinding(report, "replacement", "replacement_required", ClaimValidationSeverityError, "replacement is required for edit actions.")
			return before, false
		}
		after := *decision.Replacement
		after.Source = OntologyClaimSourceManual
		if decision.Status != "" {
			after.VerificationStatus = decision.Status
		}
		if after.Confidence == 0 {
			after.Confidence = maxFloat(before.Confidence, 0.75)
		}
		if after.Weight == 0 {
			after.Weight = maxFloat(before.Weight, after.Confidence)
		}
		if after.FirstSeenAt.IsZero() {
			after.FirstSeenAt = before.FirstSeenAt
		}
		if after.FirstSeenAt.IsZero() {
			after.FirstSeenAt = now
		}
		after.LastSeenAt = now
		if after.EvidenceCount == 0 {
			after.EvidenceCount = maxInt(before.EvidenceCount, 1)
		}
		return normalizeSingleOntologyClaim(after), true
	default:
		appendClaimValidationFinding(report, "action", "unsupported_action", ClaimValidationSeverityError, fmt.Sprintf("unsupported ontology claim review action: %s", decision.Action))
		return before, false
	}
}

// validateNormalizedClaimShape checks required schema fields after standard claim normalization.
func validateNormalizedClaimShape(report *OntologyClaimValidationReport, claim OntologyClaim, decision OntologyClaimReviewDecision) {
	if claim.Domain == "" {
		appendClaimValidationFinding(report, "domain", "domain_required", ClaimValidationSeverityError, "domain is required after claim normalization.")
	}
	if claim.Field == "" {
		appendClaimValidationFinding(report, "field", "field_required", ClaimValidationSeverityError, "field is required after claim normalization.")
	}
	if claim.Value == "" {
		appendClaimValidationFinding(report, "value", "value_required", ClaimValidationSeverityError, "value is required after claim normalization.")
	}
	if claim.Sensitivity != "normal" && claim.Sensitivity != "personal" && claim.Sensitivity != "contact" && claim.Sensitivity != "confidential" && claim.Sensitivity != "restricted" && claim.Sensitivity != "governance" {
		appendClaimValidationFinding(report, "sensitivity", "unknown_sensitivity", ClaimValidationSeverityWarning, "sensitivity is not one of the standard UI policy labels.")
	}
	if decision.Action == OntologyClaimReviewActionEdit && len(report.Diff) == 0 {
		appendClaimValidationFinding(report, "replacement", "no_effect_edit", ClaimValidationSeverityWarning, "the edit produces no field-level change after normalization.")
	}
}

// validateClaimValueSemantics checks common ontology fields whose value formats affect downstream automation.
func validateClaimValueSemantics(report *OntologyClaimValidationReport, claim OntologyClaim) {
	fieldKey := claim.Domain + "." + claim.Field
	switch fieldKey {
	case OntologyClaimDomainIdentity + ".age":
		age, err := strconv.Atoi(strings.TrimSpace(claim.Value))
		if err != nil || age <= 0 || age > 130 {
			appendClaimValidationFinding(report, "value", "invalid_age", ClaimValidationSeverityError, "identity.age must be an integer between 1 and 130.")
		} else if claim.VerificationStatus == VerifiedStatus {
			appendClaimValidationFinding(report, "value", "age_can_become_stale", ClaimValidationSeverityWarning, "verified age can become stale; a birthday claim is safer for reminders and long-lived profiles.")
		}
	case OntologyClaimDomainIdentity + ".birthday":
		if !validISODate(claim.Value) {
			appendClaimValidationFinding(report, "value", "invalid_birthday", ClaimValidationSeverityError, "identity.birthday must use YYYY-MM-DD format before reminder readiness gates can trust it.")
		}
	case OntologyClaimDomainCommunication + ".email", OntologyClaimDomainCommunication + ".contact":
		if strings.Contains(claim.Value, "@") {
			if _, err := mail.ParseAddress(claim.Value); err != nil {
				appendClaimValidationFinding(report, "value", "invalid_email", ClaimValidationSeverityError, "email-like communication values must parse as a valid email address.")
			}
		}
	case OntologyClaimDomainCommunication + ".social_account":
		if !strings.Contains(claim.Value, ":") && !strings.Contains(claim.Value, "/") {
			appendClaimValidationFinding(report, "value", "weak_social_profile_reference", ClaimValidationSeverityWarning, "social account claims should include a provider prefix or URL-like reference to avoid ambiguous contact actions.")
		}
	}
}

// validateClaimAutomationSensitivity warns when a claim can affect reminders, provider actions, or exports.
func validateClaimAutomationSensitivity(report *OntologyClaimValidationReport, claim OntologyClaim, decision OntologyClaimReviewDecision) {
	if claim.Domain == OntologyClaimDomainCommunication && claim.Sensitivity == "normal" {
		appendClaimValidationFinding(report, "sensitivity", "communication_claim_not_marked_sensitive", ClaimValidationSeverityWarning, "communication claims should normally use contact or personal sensitivity before exports or provider workflows.")
	}
	if claimAutomationSensitive(claim) && claim.VerificationStatus == VerifiedStatus && strings.TrimSpace(decision.Note) == "" {
		appendClaimValidationFinding(report, "note", "sensitive_verified_without_note", ClaimValidationSeverityWarning, "automation-sensitive verified claims should include an operator note describing the reviewed evidence.")
	}
	if claim.Sensitivity == "restricted" && claim.VerificationStatus == VerifiedStatus {
		appendClaimValidationFinding(report, "verification_status", "restricted_claim_verified", ClaimValidationSeverityWarning, "restricted claims remain blocked from provider automation unless a separate readiness gate explicitly allows the workflow.")
	}
}

// appendClaimValidationFinding appends one bounded validation finding and updates blocking state.
func appendClaimValidationFinding(report *OntologyClaimValidationReport, field string, code string, severity string, message string) {
	if report == nil {
		return
	}
	severity = normalizeLooseToken(severity, 32)
	if severity == "" {
		severity = ClaimValidationSeverityInfo
	}
	finding := OntologyClaimValidationFinding{Field: normalizeLooseToken(field, 80), Code: normalizeLooseToken(code, 120), Severity: severity, Message: boundedHumanText(message, 300)}
	report.Findings = append(report.Findings, finding)
	if severity == ClaimValidationSeverityError {
		report.Blocking = true
		report.Valid = false
	}
}

// finalizeClaimValidationReport derives final validity and operator recommendations from findings.
func finalizeClaimValidationReport(report *OntologyClaimValidationReport) {
	if report == nil {
		return
	}
	report.Valid = !report.Blocking
	warnings := 0
	for _, finding := range report.Findings {
		if finding.Severity == ClaimValidationSeverityWarning {
			warnings++
		}
	}
	if report.Blocking {
		report.Recommendations = append(report.Recommendations, "Fix error-level claim fields before applying this adjudication decision.")
	}
	if warnings > 0 {
		report.Recommendations = append(report.Recommendations, "Review warning-level findings before using this claim for contact actions, reminders, graph ranking, or exports.")
	}
	if !report.Blocking && warnings == 0 {
		report.Recommendations = append(report.Recommendations, "No local schema or automation-safety blockers were detected for this claim decision.")
	}
}

// firstClaimValidationError returns the first error-level validation message for compact API responses.
func firstClaimValidationError(report OntologyClaimValidationReport) string {
	for _, finding := range report.Findings {
		if finding.Severity == ClaimValidationSeverityError && finding.Message != "" {
			return finding.Message
		}
	}
	return "claim validation failed"
}
