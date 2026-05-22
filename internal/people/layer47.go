package people

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// EntityReadinessActionMessageSend identifies the preflight gate for sending an email or messenger message on the user's behalf.
	EntityReadinessActionMessageSend = "message_send"
	// EntityReadinessActionBirthdayReminder identifies the preflight gate for creating birthday reminder events.
	EntityReadinessActionBirthdayReminder = "birthday_reminder"
	// EntityReadinessActionCalendarSync identifies the preflight gate for exporting or syncing verified calendar-relevant entity facts.
	EntityReadinessActionCalendarSync = "calendar_sync"
	// EntityReadinessActionGraphProjection identifies whether the entity is safe to project into the local private knowledge graph.
	EntityReadinessActionGraphProjection = "graph_projection"
	// EntityReadinessActionReviewerQueue identifies whether the entity should remain in the manual review queue.
	EntityReadinessActionReviewerQueue = "reviewer_queue"
)

var (
	// preferredChannelOntologyPattern captures explicitly labeled contact-channel preferences without inferring consent to send messages.
	preferredChannelOntologyPattern = regexp.MustCompile(`(?i)(?:preferred[_ -]?channel|contact[_ -]?preference|канал связи|предпочитаемый канал)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,120})`)
	// birthdayOntologyPattern captures explicitly labeled ISO birthday facts for a named person.
	birthdayOntologyPattern = regexp.MustCompile(`(?i)(?:birthday|birthdate|date[_ -]?of[_ -]?birth|др|день рождения|дата рождения)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*(\d{4}-\d{2}-\d{2})`)
	// socialProfileOntologyPattern captures explicitly labeled public-profile or social-account values.
	socialProfileOntologyPattern = regexp.MustCompile(`(?i)(linkedin|github|x|twitter|facebook|instagram|vk|website|site|сайт)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*(https?://[^\s]+|@[A-Za-z0-9_.\-]{2,80}|[A-Za-z0-9_.\-]{2,80})`)
	// jurisdictionEntityOntologyPattern captures entity-specific jurisdiction labels.
	jurisdictionEntityOntologyPattern = regexp.MustCompile(`(?i)(?:jurisdiction|tax[_ -]?residence|registered[_ -]?in|юрисдикция|зарегистрирован[ао]? в)\s*(?:of|у|для)?\s*([\p{L}\p{N}][\p{L}\p{M}\p{N}''\- &.,]{1,120})?\s*[:=]\s*([^\n\r]{2,120})`)
	// marketEntityOntologyPattern captures entity-specific market, industry, or customer-segment labels.
	marketEntityOntologyPattern = regexp.MustCompile(`(?i)(?:market|industry|segment|рынок|отрасль|сегмент)\s*(?:of|у|для)?\s*([\p{L}\p{N}][\p{L}\p{M}\p{N}''\- &.,]{1,120})?\s*[:=]\s*([^\n\r]{2,160})`)
	// entityTypeOntologyPattern captures explicit legal or social entity-type labels.
	entityTypeOntologyPattern = regexp.MustCompile(`(?i)(?:entity[_ -]?type|legal[_ -]?type|org[_ -]?type|тип юрлица|тип организации)\s*(?:of|у|для)?\s*([\p{L}\p{N}][\p{L}\p{M}\p{N}''\- &.,]{1,120})?\s*[:=]\s*([^\n\r]{2,100})`)
	// activityOntologyPattern captures an explicitly labeled organization activity summary.
	activityOntologyPattern = regexp.MustCompile(`(?i)(?:activity|does|business|mission|деятельность|чем занимается|миссия)\s*(?:of|у|для)?\s*([\p{L}\p{N}][\p{L}\p{M}\p{N}''\- &.,]{1,120})?\s*[:=]\s*([^\n\r]{2,240})`)
)

// EntityActionReadiness describes whether one high-risk automation action may use one entity record.
type EntityActionReadiness struct {
	// Action is a stable action token such as message_send, birthday_reminder, calendar_sync, graph_projection, or reviewer_queue.
	Action string `json:"action"`
	// Ready reports whether all local preconditions are satisfied before the user still confirms the final action.
	Ready bool `json:"ready"`
	// Score is a bounded readiness score used for sorting and UI triage, not a permission by itself.
	Score float64 `json:"score"`
	// BlockingReasons lists missing or unsafe preconditions that must be fixed before the action is available.
	BlockingReasons []string `json:"blocking_reasons,omitempty"`
	// Warnings lists non-blocking issues that should still be shown to the operator.
	Warnings []string `json:"warnings,omitempty"`
	// RecommendedNextSteps lists compact UI actions that would improve readiness.
	RecommendedNextSteps []string `json:"recommended_next_steps,omitempty"`
}

// EntityReadinessSummary stores automation-readiness diagnostics for one entity dossier row.
type EntityReadinessSummary struct {
	// ID is the stable local entity identifier.
	ID string `json:"id"`
	// DisplayName is the entity label shown in the People UI.
	DisplayName string `json:"display_name"`
	// EntityKind is the normalized ontology kind of the entity.
	EntityKind string `json:"entity_kind"`
	// VerificationStatus is the record-level review state.
	VerificationStatus string `json:"verification_status"`
	// OverallReadiness is the maximum score across action-level readiness gates.
	OverallReadiness float64 `json:"overall_readiness"`
	// ReviewDebt counts missing recommended fields and review-pending claims.
	ReviewDebt int `json:"review_debt"`
	// Actions contains per-action readiness diagnostics.
	Actions []EntityActionReadiness `json:"actions"`
}

// EntityReadinessReport summarizes which entity records are safe enough for local graph, reminder, calendar, and messaging workflows.
type EntityReadinessReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized dossier query used before readiness scoring.
	Query EntityDossierQuery `json:"query"`
	// TotalRecords is the number of records considered before query filtering.
	TotalRecords int `json:"total_records"`
	// ReturnedRecords is the number of readiness rows returned after filtering and limiting.
	ReturnedRecords int `json:"returned_records"`
	// ReadyActions counts ready action gates across all returned rows.
	ReadyActions int `json:"ready_actions"`
	// BlockedActions counts blocked action gates across all returned rows.
	BlockedActions int `json:"blocked_actions"`
	// Records contains per-entity readiness rows ordered by review debt and readiness.
	Records []EntityReadinessSummary `json:"records"`
	// Recommendations contains practical governance and data-quality recommendations.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the safety boundary of this readiness report.
	Explanation string `json:"explanation"`
}

// ExtractAdvancedOntologyCandidates builds additional review-pending records from explicit ontology labels not covered by older extractors.
func ExtractAdvancedOntologyCandidates(text string, now time.Time, evidence EvidenceItem) []PersonRecord {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	byKey := map[string]PersonRecord{}
	for _, match := range preferredChannelOntologyPattern.FindAllStringSubmatch(text, 12) {
		name := normalizedCandidateName(match, 1, "Unknown person")
		value := boundedHumanText(match[2], 120)
		if value == "" {
			continue
		}
		record := baseCandidate(name, now, evidence)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCommunication, "preferred_channel", value, "", "needs_confirmation", 0.61, "personal", now))
		record.Confidence = 0.61
		mergeCandidate(byKey, record)
	}
	for _, match := range birthdayOntologyPattern.FindAllStringSubmatch(text, 12) {
		if !validISODate(match[2]) {
			continue
		}
		name := normalizedCandidateName(match, 1, "Unknown person")
		record := baseCandidate(name, now, evidence)
		record.ImportantDates = []ImportantDate{{Kind: "birthday", Date: match[2], Label: "Birthday extracted from explicit ontology label", ReminderEnabled: false}}
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainIdentity, "birthday", match[2], "date", "needs_reminder_confirmation", 0.69, "personal", now))
		record.Confidence = 0.69
		mergeCandidate(byKey, record)
	}
	for _, match := range socialProfileOntologyPattern.FindAllStringSubmatch(text, 12) {
		provider := normalizeLooseToken(match[1], 40)
		name := normalizedCandidateName(match, 2, "Unknown person")
		value := boundedHumanText(strings.TrimRight(match[3], ".,;"), 180)
		if value == "" {
			continue
		}
		record := baseCandidate(name, now, evidence)
		record.SocialAccounts = []SocialAccount{{Provider: provider, Handle: value, URL: socialURLIfPresent(value)}}
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCommunication, "social_account", provider+":"+value, "", "profile_candidate", 0.59, "contact", now))
		record.Confidence = 0.59
		mergeCandidate(byKey, record)
	}
	mergeOrganizationLabelClaims(byKey, text, now, evidence, jurisdictionEntityOntologyPattern, OntologyClaimDomainOrganization, "jurisdiction", "jurisdiction", 0.63)
	mergeOrganizationLabelClaims(byKey, text, now, evidence, marketEntityOntologyPattern, OntologyClaimDomainOrganization, "market", "market", 0.61)
	mergeOrganizationLabelClaims(byKey, text, now, evidence, entityTypeOntologyPattern, OntologyClaimDomainOrganization, "entity_type", "entity_type", 0.62)
	mergeOrganizationLabelClaims(byKey, text, now, evidence, activityOntologyPattern, OntologyClaimDomainOrganization, "activity_summary", "activity", 0.58)
	records := make([]PersonRecord, 0, len(byKey))
	for _, record := range byKey {
		records = append(records, NormalizeRecord(record))
	}
	sort.SliceStable(records, func(left int, right int) bool { return records[left].DisplayName < records[right].DisplayName })
	return records
}

// BuildEntityReadinessReport computes review-first automation gates for records returned by the dossier query.
func BuildEntityReadinessReport(workspace Workspace, query EntityDossierQuery) EntityReadinessReport {
	workspace.ensure()
	query = normalizeDossierQuery(query)
	report := EntityReadinessReport{GeneratedAt: time.Now().UTC(), Query: query, TotalRecords: len(workspace.Records), Explanation: "Readiness means local data preconditions are satisfied. It does not authorize sending messages, writing calendars, or exporting data without an explicit final operator action."}
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		if !matchesDossierQuery(record, query) {
			continue
		}
		summary := buildEntityReadinessSummary(record)
		for _, action := range summary.Actions {
			if action.Ready {
				report.ReadyActions++
			} else {
				report.BlockedActions++
			}
		}
		report.Records = append(report.Records, summary)
	}
	sort.SliceStable(report.Records, func(left int, right int) bool {
		if report.Records[left].ReviewDebt != report.Records[right].ReviewDebt {
			return report.Records[left].ReviewDebt > report.Records[right].ReviewDebt
		}
		if report.Records[left].OverallReadiness != report.Records[right].OverallReadiness {
			return report.Records[left].OverallReadiness > report.Records[right].OverallReadiness
		}
		return report.Records[left].DisplayName < report.Records[right].DisplayName
	})
	if len(report.Records) > query.Limit {
		report.Records = report.Records[:query.Limit]
	}
	report.ReturnedRecords = len(report.Records)
	report.Recommendations = entityReadinessRecommendations(report)
	return report
}

// buildEntityReadinessSummary evaluates the fixed action gates for one normalized entity record.
func buildEntityReadinessSummary(record PersonRecord) EntityReadinessSummary {
	missing := recordMissingOntologyFields(record)
	reviewPendingClaims := countReviewPendingClaims(record)
	summary := EntityReadinessSummary{ID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, VerificationStatus: record.VerificationStatus, ReviewDebt: len(missing) + reviewPendingClaims}
	summary.Actions = []EntityActionReadiness{
		messageSendReadiness(record),
		birthdayReminderReadiness(record),
		calendarSyncReadiness(record),
		graphProjectionReadiness(record),
		reviewerQueueReadiness(record, missing, reviewPendingClaims),
	}
	for _, action := range summary.Actions {
		if action.Score > summary.OverallReadiness {
			summary.OverallReadiness = action.Score
		}
	}
	return summary
}

// messageSendReadiness checks identity, contact, sensitivity, and review preconditions before outbound communication is enabled.
func messageSendReadiness(record PersonRecord) EntityActionReadiness {
	action := EntityActionReadiness{Action: EntityReadinessActionMessageSend, Score: 0.15}
	if record.VerificationStatus != VerifiedStatus {
		action.BlockingReasons = append(action.BlockingReasons, "record_not_verified")
	}
	if record.PrivacyPolicy.Sensitivity == "restricted" || record.PrivacyPolicy.Sensitivity == "confidential" {
		action.BlockingReasons = append(action.BlockingReasons, "sensitivity_requires_manual_override")
	}
	verifiedContacts, candidateContacts := contactReadinessCounts(record)
	if verifiedContacts == 0 {
		action.BlockingReasons = append(action.BlockingReasons, "no_verified_contact_point")
	}
	if candidateContacts > verifiedContacts {
		action.Warnings = append(action.Warnings, "unverified_contact_candidates_present")
	}
	if entityHasClaim(record, OntologyClaimDomainCommunication, "preferred_channel") {
		action.Score += 0.15
	} else {
		action.Warnings = append(action.Warnings, "preferred_channel_missing")
	}
	if len(action.BlockingReasons) == 0 {
		action.Ready = true
		action.Score = 0.88
	} else {
		action.Score += float64(verifiedContacts) * 0.12
		action.RecommendedNextSteps = append(action.RecommendedNextSteps, "verify_identity_and_contact_before_enabling_send")
	}
	return action
}

// birthdayReminderReadiness checks whether birthday reminder export can use this entity without guessing dates or consent.
func birthdayReminderReadiness(record PersonRecord) EntityActionReadiness {
	action := EntityActionReadiness{Action: EntityReadinessActionBirthdayReminder, Score: 0.1}
	if record.EntityKind != EntityKindPerson {
		action.BlockingReasons = append(action.BlockingReasons, "not_a_person")
	}
	if record.VerificationStatus != VerifiedStatus {
		action.BlockingReasons = append(action.BlockingReasons, "record_not_verified")
	}
	if !record.PrivacyPolicy.ReminderAllowed {
		action.BlockingReasons = append(action.BlockingReasons, "reminders_not_allowed")
	}
	if !hasReminderEnabledBirthday(record) {
		action.BlockingReasons = append(action.BlockingReasons, "no_verified_reminder_enabled_birthday")
	}
	if len(action.BlockingReasons) == 0 {
		action.Ready = true
		action.Score = 0.92
	} else if hasBirthdayCandidate(record) {
		action.Score = 0.45
		action.RecommendedNextSteps = append(action.RecommendedNextSteps, "verify_birthday_and_enable_reminder")
	}
	return action
}

// calendarSyncReadiness checks whether provider-neutral calendar export has enough verified data to prepare a dry-run plan.
func calendarSyncReadiness(record PersonRecord) EntityActionReadiness {
	action := EntityActionReadiness{Action: EntityReadinessActionCalendarSync, Score: 0.1}
	if record.VerificationStatus != VerifiedStatus {
		action.BlockingReasons = append(action.BlockingReasons, "record_not_verified")
	}
	if !record.PrivacyPolicy.ExportAllowed {
		action.BlockingReasons = append(action.BlockingReasons, "export_not_allowed")
	}
	if !hasCalendarRelevantData(record) {
		action.BlockingReasons = append(action.BlockingReasons, "no_calendar_relevant_verified_data")
	}
	if len(action.BlockingReasons) == 0 {
		action.Ready = true
		action.Score = 0.82
	} else {
		action.RecommendedNextSteps = append(action.RecommendedNextSteps, "set_export_policy_and_verify_calendar_fields")
	}
	return action
}

// graphProjectionReadiness checks whether a record can be included in the private weighted graph projection.
func graphProjectionReadiness(record PersonRecord) EntityActionReadiness {
	action := EntityActionReadiness{Action: EntityReadinessActionGraphProjection, Score: 0.25}
	if record.VerificationStatus == RejectedStatus {
		action.BlockingReasons = append(action.BlockingReasons, "record_rejected")
	}
	if record.Confidence < 0.40 && record.VerificationStatus != VerifiedStatus {
		action.BlockingReasons = append(action.BlockingReasons, "low_confidence_review_pending_record")
	}
	if record.PrivacyPolicy.Sensitivity == "restricted" {
		action.Warnings = append(action.Warnings, "restricted_record_projects_only_non_secret_graph_labels")
	}
	if len(action.BlockingReasons) == 0 {
		action.Ready = true
		action.Score = 0.55 + clamp01(record.Confidence)*0.35
	}
	return action
}

// reviewerQueueReadiness reports whether the entity should be sent to the adjudication or manual review queue.
func reviewerQueueReadiness(record PersonRecord, missing []string, reviewPendingClaims int) EntityActionReadiness {
	action := EntityActionReadiness{Action: EntityReadinessActionReviewerQueue, Ready: true, Score: 0.2}
	if record.VerificationStatus == VerifiedStatus && len(missing) == 0 && reviewPendingClaims == 0 {
		action.Ready = false
		action.Score = 0.05
		action.BlockingReasons = append(action.BlockingReasons, "no_review_debt_detected")
		return action
	}
	if record.VerificationStatus == RejectedStatus {
		action.Score = 0.35
		action.Warnings = append(action.Warnings, "record_rejected_keep_out_of_automation")
		return action
	}
	action.Score = clamp01(0.45 + float64(len(missing))*0.04 + float64(reviewPendingClaims)*0.05)
	if len(missing) > 0 {
		action.RecommendedNextSteps = append(action.RecommendedNextSteps, "complete_missing_fields:"+strings.Join(missing, ","))
	}
	if reviewPendingClaims > 0 {
		action.RecommendedNextSteps = append(action.RecommendedNextSteps, "adjudicate_review_pending_claims:"+strconv.Itoa(reviewPendingClaims))
	}
	return action
}

// mergeOrganizationLabelClaims appends organization-property candidates matched by a two-group label pattern.
func mergeOrganizationLabelClaims(byKey map[string]PersonRecord, text string, now time.Time, evidence EvidenceItem, pattern *regexp.Regexp, domain string, field string, facetKind string, confidence float64) {
	for _, match := range pattern.FindAllStringSubmatch(text, 12) {
		if len(match) < 3 {
			continue
		}
		name := boundedHumanText(match[1], 140)
		value := boundedHumanText(match[2], 180)
		if value == "" {
			continue
		}
		if name == "" {
			continue
		}
		record := baseCandidate(name, now, evidence)
		record.EntityKind = EntityKindOrganization
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(domain, field, value, "", "organization_label", confidence, "normal", now))
		if facetKind != "" {
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: facetKind, Value: value, Weight: confidence, Confidence: confidence, Source: OntologyClaimSourceConversationHeuristic})
		}
		switch field {
		case "jurisdiction":
			record.LegalProfile.Jurisdiction = value
		case "market":
			record.LegalProfile.MarketOrientation = []string{value}
		case "entity_type":
			record.LegalProfile.EntityType = value
		case "activity_summary":
			record.LegalProfile.ActivitySummary = value
		}
		record.Confidence = confidence
		mergeCandidate(byKey, record)
	}
}

// normalizedCandidateName returns a cleaned named capture or a safe placeholder when the label omitted an entity name.
func normalizedCandidateName(match []string, index int, fallback string) string {
	if len(match) <= index {
		return fallback
	}
	name := cleanHumanName(match[index])
	if name == "" {
		return fallback
	}
	return name
}

// socialURLIfPresent returns value only when it already is a URL.
func socialURLIfPresent(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return value
	}
	return ""
}

// countReviewPendingClaims counts claim-level review work that blocks high-trust automation.
func countReviewPendingClaims(record PersonRecord) int {
	count := 0
	for _, claim := range record.OntologyClaims {
		if claim.VerificationStatus == "" || claim.VerificationStatus == DefaultVerificationStatus {
			count++
		}
	}
	return count
}

// entityHasClaim reports whether a normalized record contains a claim with the requested domain and field.
func entityHasClaim(record PersonRecord, domain string, field string) bool {
	for _, claim := range record.OntologyClaims {
		if claim.Domain == domain && claim.Field == field {
			return true
		}
	}
	return false
}

// contactReadinessCounts returns verified and candidate contact counts while ignoring rejected empty contact values.
func contactReadinessCounts(record PersonRecord) (int, int) {
	verified := 0
	candidates := 0
	for _, contact := range record.Contacts {
		if strings.TrimSpace(contact.Value) == "" {
			continue
		}
		candidates++
		if contact.Verified {
			verified++
		}
	}
	return verified, candidates
}

// hasBirthdayCandidate reports whether at least one syntactically valid birthday candidate exists.
func hasBirthdayCandidate(record PersonRecord) bool {
	for _, date := range record.ImportantDates {
		if date.Kind == "birthday" && validISODate(date.Date) {
			return true
		}
	}
	return entityHasClaim(record, OntologyClaimDomainIdentity, "birthday")
}

// hasReminderEnabledBirthday reports whether a birthday can be used for reminder export.
func hasReminderEnabledBirthday(record PersonRecord) bool {
	for _, date := range record.ImportantDates {
		if date.Kind == "birthday" && date.ReminderEnabled && validISODate(date.Date) {
			return true
		}
	}
	return false
}

// hasCalendarRelevantData reports whether the record contains verified data that may appear in calendar dry-run plans.
func hasCalendarRelevantData(record PersonRecord) bool {
	return hasReminderEnabledBirthday(record) || entityHasClaim(record, OntologyClaimDomainPlan, "follow_up")
}

// entityReadinessRecommendations derives compact global suggestions from action gate counts.
func entityReadinessRecommendations(report EntityReadinessReport) []string {
	recommendations := make([]string, 0, 4)
	if report.BlockedActions > report.ReadyActions {
		recommendations = append(recommendations, "prioritize identity, contact, birthday, and export-policy review before enabling outbound automation")
	}
	if report.ReadyActions == 0 && report.ReturnedRecords > 0 {
		recommendations = append(recommendations, "no entity is ready for high-risk actions; keep extraction in review-only mode")
	}
	if report.ReturnedRecords == 0 {
		recommendations = append(recommendations, "no records matched the query; broaden filters before drawing quality conclusions")
	}
	return recommendations
}
