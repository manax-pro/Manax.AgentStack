package people

import (
	"net/mail"
	"sort"
	"strings"
	"time"
)

const (
	// EntityQualitySeverityError identifies a dossier issue that can cause unsafe automation or invalid persisted data.
	EntityQualitySeverityError = "error"
	// EntityQualitySeverityWarning identifies a dossier issue that should be reviewed before relying on the entity.
	EntityQualitySeverityWarning = "warning"
	// EntityQualitySeverityInfo identifies a lower-priority quality observation that improves dossier completeness.
	EntityQualitySeverityInfo = "info"
)

// EntityQualityIssue describes one reviewable data-quality problem in the entity ontology workspace.
type EntityQualityIssue struct {
	// Severity is error, warning, or info according to automation risk.
	Severity string `json:"severity"`
	// Code is a stable machine-readable issue identifier used by tests, filters, and UI chips.
	Code string `json:"code"`
	// RecordID is the local entity identifier that owns the issue.
	RecordID string `json:"record_id"`
	// DisplayName is the human-facing entity label shown in the quality queue.
	DisplayName string `json:"display_name"`
	// EntityKind is the coarse ontology kind of the affected record.
	EntityKind string `json:"entity_kind"`
	// Field is the structured field, claim field, or policy area that should be reviewed.
	Field string `json:"field,omitempty"`
	// Explanation explains the deterministic rule that produced the issue without exposing raw secrets.
	Explanation string `json:"explanation"`
	// RecommendedAction is a short operator-facing remediation step.
	RecommendedAction string `json:"recommended_action,omitempty"`
}

// EntityQualityReport summarizes deterministic ontology quality checks over the local people workspace.
type EntityQualityReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized dossier filter used to select records.
	Query EntityDossierQuery `json:"query"`
	// TotalRecords is the number of records in the source workspace before filtering.
	TotalRecords int `json:"total_records"`
	// ReturnedRecords is the number of records included after dossier filtering.
	ReturnedRecords int `json:"returned_records"`
	// IssueCount is the total number of emitted quality issues.
	IssueCount int `json:"issue_count"`
	// ErrorCount is the number of issues that block safe automation.
	ErrorCount int `json:"error_count"`
	// WarningCount is the number of issues that should be reviewed before downstream use.
	WarningCount int `json:"warning_count"`
	// InfoCount is the number of lower-priority completeness observations.
	InfoCount int `json:"info_count"`
	// AutomationBlockers is the number of error-level issues plus known high-risk warning patterns.
	AutomationBlockers int `json:"automation_blockers"`
	// ByCode counts issues by stable code for compact Web UI summaries.
	ByCode map[string]int `json:"by_code"`
	// Issues contains bounded, sorted quality issues.
	Issues []EntityQualityIssue `json:"issues,omitempty"`
	// Recommendations contains aggregate remediation guidance derived from the current issue mix.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the interpretation boundary for this deterministic local analysis.
	Explanation string `json:"explanation"`
}

// BuildEntityQualityReport performs deterministic data-quality checks for the entity ontology dossier.
func BuildEntityQualityReport(workspace Workspace, query EntityDossierQuery) EntityQualityReport {
	rawRecords := append([]PersonRecord(nil), workspace.Records...)
	workspace.ensure()
	query = normalizeDossierQuery(query)
	report := EntityQualityReport{
		GeneratedAt:  time.Now().UTC(),
		Query:        query,
		TotalRecords: len(workspace.Records),
		ByCode:       map[string]int{},
		Explanation:  "Entity quality checks are deterministic local consistency checks over retained structured fields. They do not verify external facts and they do not authorize automation by themselves.",
	}
	for index, record := range workspace.Records {
		rawRecord := record
		if index < len(rawRecords) {
			rawRecord = rawRecords[index]
		}
		record = NormalizeRecord(record)
		if !matchesDossierQuery(record, query) {
			continue
		}
		report.ReturnedRecords++
		for _, issue := range rawEntityQualityIssues(rawRecord, record) {
			appendEntityQualityIssue(&report, issue)
		}
		for _, issue := range entityQualityIssues(record) {
			appendEntityQualityIssue(&report, issue)
		}
	}
	sort.SliceStable(report.Issues, func(left int, right int) bool {
		if entityQualitySeverityRank(report.Issues[left].Severity) != entityQualitySeverityRank(report.Issues[right].Severity) {
			return entityQualitySeverityRank(report.Issues[left].Severity) > entityQualitySeverityRank(report.Issues[right].Severity)
		}
		if report.Issues[left].Code != report.Issues[right].Code {
			return report.Issues[left].Code < report.Issues[right].Code
		}
		return report.Issues[left].DisplayName < report.Issues[right].DisplayName
	})
	report.Recommendations = entityQualityRecommendations(report)
	return report
}

// rawEntityQualityIssues detects invalid values that NormalizeRecord would otherwise discard during import cleanup.
func rawEntityQualityIssues(raw PersonRecord, normalized PersonRecord) []EntityQualityIssue {
	issues := make([]EntityQualityIssue, 0, 4)
	add := func(severity string, code string, field string, explanation string, action string) {
		issues = append(issues, EntityQualityIssue{Severity: severity, Code: code, RecordID: normalized.ID, DisplayName: normalized.DisplayName, EntityKind: normalized.EntityKind, Field: field, Explanation: explanation, RecommendedAction: action})
	}
	for _, contact := range raw.Contacts {
		if strings.EqualFold(strings.TrimSpace(contact.Kind), "email") && strings.TrimSpace(contact.Value) != "" && !validQualityEmail(contact.Value) {
			add(EntityQualitySeverityError, "invalid_email_contact", "contacts.email", "An imported or manually supplied email contact is syntactically invalid and was not retained by normalization.", "Correct the source value and re-import or remove the invalid contact.")
		}
	}
	for _, date := range raw.ImportantDates {
		if strings.TrimSpace(date.Date) != "" && !validISODate(date.Date) {
			field := "important_dates"
			if date.Kind != "" {
				field += "." + normalizeLooseToken(date.Kind, 40)
			}
			add(EntityQualitySeverityError, "invalid_important_date", field, "An imported or manually supplied important date is not a valid ISO date and was not retained by normalization.", "Normalize the date to YYYY-MM-DD and re-import it.")
		}
	}
	return issues
}

// entityQualityIssues returns all deterministic quality findings for a normalized record.
func entityQualityIssues(record PersonRecord) []EntityQualityIssue {
	issues := make([]EntityQualityIssue, 0, 12)
	add := func(severity string, code string, field string, explanation string, action string) {
		issues = append(issues, EntityQualityIssue{Severity: severity, Code: code, RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, Field: field, Explanation: explanation, RecommendedAction: action})
	}
	missing := recordMissingOntologyFields(record)
	if len(missing) > 0 {
		add(EntityQualitySeverityInfo, "missing_high_value_fields", "ontology_coverage", "The record is usable for review, but important ontology fields are missing: "+strings.Join(missing, ", ")+".", "Fill or explicitly mark non-applicable fields before high-trust automation.")
	}
	if record.VerificationStatus == VerifiedStatus && record.Confidence < 0.5 {
		add(EntityQualitySeverityWarning, "verified_low_confidence_record", "confidence", "The record is marked verified while retaining a low confidence score.", "Raise confidence during review or revert the record to needs_review.")
	}
	if record.VerificationStatus == RejectedStatus && hasAutomationPermission(record) {
		add(EntityQualitySeverityError, "rejected_record_has_permissions", "privacy_policy", "A rejected record still allows export or reminders.", "Disable export and reminder permissions for rejected records.")
	}
	if record.PrivacyPolicy.ExportAllowed && isHighSensitivity(record.PrivacyPolicy.Sensitivity) {
		add(EntityQualitySeverityError, "sensitive_export_allowed", "privacy_policy.export_allowed", "Export is enabled on a confidential or restricted record.", "Disable export or lower sensitivity only after explicit review.")
	}
	for index, contact := range record.Contacts {
		field := "contacts"
		if contact.Kind != "" {
			field = "contacts." + contact.Kind
		}
		if contact.Kind == "email" && !validQualityEmail(contact.Value) {
			add(EntityQualitySeverityError, "invalid_email_contact", field, "An email contact does not parse as a valid mailbox address.", "Correct or remove the email contact before message automation.")
		}
		if strings.TrimSpace(contact.Value) != "" && !contact.Verified {
			add(EntityQualitySeverityWarning, "unverified_contact_point", field, "A contact point exists but has not been explicitly verified.", "Verify the contact value before enabling outbound messages.")
		}
		if index >= 20 {
			add(EntityQualitySeverityInfo, "large_contact_surface", "contacts", "The record has many contact points, which increases review effort and accidental-send risk.", "Keep only durable channels or label them with clear roles.")
			break
		}
	}
	for _, social := range record.SocialAccounts {
		if strings.TrimSpace(social.Handle) != "" && !social.Verified {
			add(EntityQualitySeverityInfo, "unverified_social_profile", "social_accounts", "A social or messenger profile is still review-pending.", "Verify the profile before using it for identification or contact decisions.")
		}
	}
	for _, date := range record.ImportantDates {
		if strings.TrimSpace(date.Date) != "" && !validISODate(date.Date) {
			add(EntityQualitySeverityError, "invalid_important_date", "important_dates."+date.Kind, "An important date is not a valid ISO date.", "Normalize the date to YYYY-MM-DD or remove it.")
		}
		if date.Kind == "birthday" && validISODate(date.Date) && !date.ReminderEnabled {
			add(EntityQualitySeverityWarning, "birthday_not_reminder_ready", "important_dates.birthday", "A birthday candidate exists but reminder creation is not enabled for that date.", "Confirm the birthday and enable the reminder flag if reminders are desired.")
		}
	}
	if record.Age > 0 && staleAgeEvidence(record) {
		add(EntityQualitySeverityWarning, "stale_age_value", "age", "Age is a time-varying personal datum and the supporting evidence is older than the freshness window.", "Prefer storing a verified birthday or re-confirm the age.")
	}
	for _, issue := range claimQualityIssues(record) {
		add(issue.Severity, issue.Code, issue.Field, issue.Explanation, issue.RecommendedAction)
	}
	if record.EntityKind != EntityKindPerson && record.EntityKind != EntityKindUnknown && record.LegalProfile.IsZero() {
		add(EntityQualitySeverityWarning, "sparse_organization_profile", "legal_profile", "A non-person entity lacks activity, jurisdiction, market, legal-name, and entity-type details.", "Add activity summary plus jurisdiction or market orientation before graph ranking.")
	}
	return issues
}

// claimQualityIssues detects duplicate, conflicting, or review-heavy ontology claims on one record.
func claimQualityIssues(record PersonRecord) []EntityQualityIssue {
	issues := make([]EntityQualityIssue, 0, 8)
	valuesByField := map[string]map[string]struct{}{}
	duplicateByValue := map[string]int{}
	reviewPending := 0
	for _, claim := range record.OntologyClaims {
		if claim.VerificationStatus == RejectedStatus {
			continue
		}
		key := claim.Domain + "." + claim.Field
		value := strings.ToLower(strings.TrimSpace(claim.Value))
		if value == "" {
			continue
		}
		if valuesByField[key] == nil {
			valuesByField[key] = map[string]struct{}{}
		}
		valuesByField[key][value] = struct{}{}
		duplicateByValue[key+"="+value]++
		if claim.VerificationStatus == "" || claim.VerificationStatus == DefaultVerificationStatus {
			reviewPending++
		}
	}
	for key, values := range valuesByField {
		if len(values) > 1 {
			severity := EntityQualitySeverityWarning
			if conflictBlocksAutomation(key) {
				severity = EntityQualitySeverityError
			}
			issues = append(issues, EntityQualityIssue{Severity: severity, Code: "conflicting_claim_values", RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, Field: key, Explanation: "Multiple non-rejected values are present for the same ontology claim field.", RecommendedAction: "Adjudicate the field and reject obsolete claim values."})
		}
	}
	for key, count := range duplicateByValue {
		if count > 1 {
			issues = append(issues, EntityQualityIssue{Severity: EntityQualitySeverityInfo, Code: "duplicate_claim_value", RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, Field: strings.SplitN(key, "=", 2)[0], Explanation: "The same ontology claim value appears multiple times on the record.", RecommendedAction: "Deduplicate repeated claim evidence if it is not intentionally preserving provenance."})
		}
	}
	if reviewPending > 5 {
		issues = append(issues, EntityQualityIssue{Severity: EntityQualitySeverityWarning, Code: "large_claim_review_queue", RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, Field: "ontology_claims", Explanation: "The record has many review-pending ontology claims, which makes automation readiness hard to interpret.", RecommendedAction: "Prioritize this record in the reviewer queue and adjudicate claims by domain."})
	}
	return issues
}

// appendEntityQualityIssue updates aggregate counters and appends one issue to the report.
func appendEntityQualityIssue(report *EntityQualityReport, issue EntityQualityIssue) {
	if report == nil || issue.Code == "" {
		return
	}
	issue.Severity = normalizeQualitySeverity(issue.Severity)
	report.Issues = append(report.Issues, issue)
	report.IssueCount++
	report.ByCode[issue.Code]++
	switch issue.Severity {
	case EntityQualitySeverityError:
		report.ErrorCount++
		report.AutomationBlockers++
	case EntityQualitySeverityWarning:
		report.WarningCount++
		if warningBlocksAutomation(issue.Code) {
			report.AutomationBlockers++
		}
	default:
		report.InfoCount++
	}
}

// entityQualityRecommendations converts issue counters into concise remediation guidance for the Web UI.
func entityQualityRecommendations(report EntityQualityReport) []string {
	recommendations := make([]string, 0, 6)
	if report.ErrorCount > 0 {
		recommendations = append(recommendations, "Resolve error-level privacy, contact, and date issues before enabling any outbound automation.")
	}
	if report.ByCode["conflicting_claim_values"] > 0 {
		recommendations = append(recommendations, "Run adjudication on conflicting ontology claims before graph projection or provider sync.")
	}
	if report.ByCode["unverified_contact_point"] > 0 {
		recommendations = append(recommendations, "Verify contact points and preferred channels before message-send readiness is treated as actionable.")
	}
	if report.ByCode["sparse_organization_profile"] > 0 {
		recommendations = append(recommendations, "Enrich non-person entities with jurisdiction, activity, market, and entity-type fields for better graph search.")
	}
	if len(recommendations) == 0 {
		recommendations = append(recommendations, "No blocking ontology-quality issues were detected in the selected local records.")
	}
	return recommendations
}

// validQualityEmail reports whether a contact value is a parseable email address.
func validQualityEmail(value string) bool {
	_, err := mail.ParseAddress(strings.TrimSpace(value))
	return err == nil
}

// staleAgeEvidence reports whether age is supported only by stale or missing evidence timestamps.
func staleAgeEvidence(record PersonRecord) bool {
	latest := record.UpdatedAt
	for _, claim := range record.OntologyClaims {
		if claim.Domain == OntologyClaimDomainIdentity && claim.Field == "age" && claim.LastSeenAt.After(latest) {
			latest = claim.LastSeenAt
		}
	}
	if latest.IsZero() {
		latest = record.CreatedAt
	}
	if latest.IsZero() {
		return true
	}
	return time.Since(latest) > 370*24*time.Hour
}

// hasAutomationPermission reports whether a record still grants downstream use permissions.
func hasAutomationPermission(record PersonRecord) bool {
	return record.PrivacyPolicy.ExportAllowed || record.PrivacyPolicy.ReminderAllowed
}

// isHighSensitivity reports whether a sensitivity label requires an explicit manual override.
func isHighSensitivity(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "confidential", "restricted":
		return true
	default:
		return false
	}
}

// conflictBlocksAutomation reports whether a claim conflict affects automation-critical fields.
func conflictBlocksAutomation(fieldKey string) bool {
	switch fieldKey {
	case OntologyClaimDomainIdentity + ".birthday", OntologyClaimDomainCommunication + ".contact", OntologyClaimDomainCommunication + ".preferred_channel", OntologyClaimDomainOrganization + ".legal_name":
		return true
	default:
		return false
	}
}

// warningBlocksAutomation reports whether a warning code should still be counted as an automation blocker.
func warningBlocksAutomation(code string) bool {
	switch code {
	case "unverified_contact_point", "stale_age_value", "birthday_not_reminder_ready", "large_claim_review_queue":
		return true
	default:
		return false
	}
}

// normalizeQualitySeverity returns the closest supported quality severity.
func normalizeQualitySeverity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case EntityQualitySeverityError:
		return EntityQualitySeverityError
	case EntityQualitySeverityWarning, "warn":
		return EntityQualitySeverityWarning
	default:
		return EntityQualitySeverityInfo
	}
}

// entityQualitySeverityRank maps severities to deterministic sort priority.
func entityQualitySeverityRank(value string) int {
	switch normalizeQualitySeverity(value) {
	case EntityQualitySeverityError:
		return 3
	case EntityQualitySeverityWarning:
		return 2
	default:
		return 1
	}
}
