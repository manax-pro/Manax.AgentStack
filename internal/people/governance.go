package people

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// RetentionActionKeep identifies a retention policy that does not require an automatic governance action.
	RetentionActionKeep = "keep"
	// RetentionActionReview identifies a retention policy whose field or record should be re-reviewed by the operator.
	RetentionActionReview = "review"
	// RetentionActionErase identifies a retention policy whose field group may be erased by the retention sweeper.
	RetentionActionErase = "erase"
	// RetentionActionRequestOnly identifies a retention policy that is only applied after an explicit user request.
	RetentionActionRequestOnly = "request_only"
)

// MergeFieldConflict describes one scalar or collection field whose values differ during a duplicate merge review.
type MergeFieldConflict struct {
	// Field is the stable JSON-oriented field name shown in the Web UI.
	Field string `json:"field"`
	// PrimaryValue is the current value on the selected primary record.
	PrimaryValue string `json:"primary_value,omitempty"`
	// DuplicateValues contains distinct candidate values found on duplicate records.
	DuplicateValues []string `json:"duplicate_values,omitempty"`
	// RecommendedValue is the value that the current merge implementation would keep without manual override.
	RecommendedValue string `json:"recommended_value,omitempty"`
	// Severity is informational, review, or high depending on whether the conflict could alter user-visible identity data.
	Severity string `json:"severity"`
	// Resolution explains the deterministic merge rule that would be applied.
	Resolution string `json:"resolution"`
}

// MergeFieldAddition describes non-conflicting data that would be appended during a merge.
type MergeFieldAddition struct {
	// Field is the stable JSON-oriented field name receiving new structured values.
	Field string `json:"field"`
	// Count is the number of normalized values added from duplicate records.
	Count int `json:"count"`
	// Preview contains a compact human-readable sample of the added values.
	Preview []string `json:"preview,omitempty"`
}

// MergePlan summarizes the exact impact of merging selected duplicate entity records.
type MergePlan struct {
	// PrimaryID is the selected record that would survive the merge.
	PrimaryID string `json:"primary_id"`
	// DuplicateIDs contains the selected records that would be removed after their data is copied into PrimaryID.
	DuplicateIDs []string `json:"duplicate_ids"`
	// Primary contains the normalized primary record at plan generation time.
	Primary PersonRecord `json:"primary"`
	// Duplicates contains normalized duplicate records at plan generation time.
	Duplicates []PersonRecord `json:"duplicates"`
	// Conflicts lists scalar values that require operator review before blindly accepting the merge result.
	Conflicts []MergeFieldConflict `json:"conflicts"`
	// Additions lists non-conflicting structured values that would be appended.
	Additions []MergeFieldAddition `json:"additions"`
	// SafeToMerge is true when no high-severity conflict was detected.
	SafeToMerge bool `json:"safe_to_merge"`
	// Explanation explains the deterministic merge policy in operator-facing terms.
	Explanation string `json:"explanation"`
}

// RetentionReviewItem describes one due or upcoming retention-governance action.
type RetentionReviewItem struct {
	// RecordID identifies the affected entity record.
	RecordID string `json:"record_id"`
	// DisplayName is the operator-facing entity label.
	DisplayName string `json:"display_name"`
	// Field is empty for whole-record policies and otherwise names a field group such as contacts or preferences.
	Field string `json:"field,omitempty"`
	// Retention is the normalized retention label that produced this item.
	Retention string `json:"retention"`
	// Action is keep, review, erase, or request_only.
	Action string `json:"action"`
	// DueAt is the computed review or erase deadline when the label has a time window.
	DueAt time.Time `json:"due_at,omitempty"`
	// Due is true when the action should be shown in the immediate review queue.
	Due bool `json:"due"`
	// AgeDays is the approximate record age in days used for explainable retention deadlines.
	AgeDays int `json:"age_days"`
	// Reason explains the retention decision without exposing raw private field values.
	Reason string `json:"reason"`
}

// RetentionSweepReport summarizes dry-run or applied retention governance over the people workspace.
type RetentionSweepReport struct {
	// GeneratedAt is the UTC time used for all deadline calculations in this report.
	GeneratedAt time.Time `json:"generated_at"`
	// DryRun is true when no workspace mutation was made.
	DryRun bool `json:"dry_run"`
	// Items contains due and upcoming retention actions.
	Items []RetentionReviewItem `json:"items"`
	// ChangedRecords counts records whose field groups were erased by an applied sweep.
	ChangedRecords int `json:"changed_records"`
	// ErasedFields counts field groups erased by an applied sweep.
	ErasedFields int `json:"erased_fields"`
	// Explanation states the local safety boundary of the sweeper.
	Explanation string `json:"explanation"`
}

// ProvenanceFieldDiff compares one reviewed record field with candidate values re-extracted from retained evidence snippets.
type ProvenanceFieldDiff struct {
	// Field is the stable field name being compared.
	Field string `json:"field"`
	// CurrentValue is the value stored in the reviewed record.
	CurrentValue string `json:"current_value,omitempty"`
	// EvidenceValues contains distinct candidate values derived from retained evidence snippets.
	EvidenceValues []string `json:"evidence_values,omitempty"`
	// Status is match, missing_in_record, missing_in_evidence, or conflict.
	Status string `json:"status"`
}

// ProvenanceDiff explains how retained conversation evidence relates to one current entity record.
type ProvenanceDiff struct {
	// RecordID identifies the inspected entity record.
	RecordID string `json:"record_id"`
	// DisplayName is the operator-facing entity label.
	DisplayName string `json:"display_name"`
	// EvidenceCount is the number of retained evidence snippets considered.
	EvidenceCount int `json:"evidence_count"`
	// ExtractedCandidates contains normalized records re-extracted from evidence previews.
	ExtractedCandidates []PersonRecord `json:"extracted_candidates,omitempty"`
	// FieldDiffs lists structured differences between retained evidence and the current record.
	FieldDiffs []ProvenanceFieldDiff `json:"field_diffs,omitempty"`
	// Explanation describes why this diff is advisory rather than a proof of truth.
	Explanation string `json:"explanation"`
}

// MergePlan builds a non-mutating field-level merge plan for selected duplicate records.
func (s *Store) MergePlan(primaryID string, duplicateIDs []string) (MergePlan, error) {
	if s == nil {
		return MergePlan{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return MergePlan{}, err
	}
	return BuildMergePlan(workspace, primaryID, duplicateIDs)
}

// RetentionReport returns due and upcoming retention actions without mutating the workspace.
func (s *Store) RetentionReport(now time.Time) (RetentionSweepReport, error) {
	if s == nil {
		return RetentionSweepReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RetentionSweepReport{}, err
	}
	return BuildRetentionReport(workspace, now, true), nil
}

// ApplyRetentionSweep erases field groups whose explicit retention labels are due for automatic local erasure.
func (s *Store) ApplyRetentionSweep(now time.Time, actor string, note string) (RetentionSweepReport, error) {
	if s == nil {
		return RetentionSweepReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RetentionSweepReport{}, err
	}
	report := BuildRetentionReport(workspace, now, false)
	changedRecords := 0
	erasedFields := 0
	for index := range workspace.Records {
		record := NormalizeRecord(workspace.Records[index])
		changed := false
		for _, item := range report.Items {
			if item.RecordID != record.ID || !item.Due || item.Action != RetentionActionErase || item.Field == "" {
				continue
			}
			if eraseRecordField(&record, item.Field) {
				changed = true
				erasedFields++
			}
		}
		if changed {
			now = normalizedNow(now)
			record.UpdatedAt = now
			record.VerificationHistory = normalizeVerificationHistory(append(record.VerificationHistory, VerificationEvent{Timestamp: now, Status: record.VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(nonEmptyString(note, "retention sweep erased due field groups"), 240)}))
			workspace.Records[index] = NormalizeRecord(record)
			changedRecords++
		}
	}
	report.ChangedRecords = changedRecords
	report.ErasedFields = erasedFields
	if changedRecords > 0 {
		workspace.UpdatedAt = normalizedNow(now)
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return RetentionSweepReport{}, err
		}
	}
	return report, nil
}

// ProvenanceDiff returns an advisory comparison between one record and its retained evidence snippets.
func (s *Store) ProvenanceDiff(id string) (ProvenanceDiff, error) {
	if s == nil {
		return ProvenanceDiff{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ProvenanceDiff{}, err
	}
	id = sanitizeID(id)
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		if record.ID == id {
			return BuildProvenanceDiff(record), nil
		}
	}
	return ProvenanceDiff{}, errors.New("people record not found")
}

// BuildMergePlan creates a deterministic merge-impact report from a workspace snapshot.
func BuildMergePlan(workspace Workspace, primaryID string, duplicateIDs []string) (MergePlan, error) {
	workspace.ensure()
	primaryID = sanitizeID(primaryID)
	if primaryID == "" {
		return MergePlan{}, errors.New("primary_id is required")
	}
	duplicateSet := map[string]struct{}{}
	cleanDuplicates := make([]string, 0, len(duplicateIDs))
	for _, id := range duplicateIDs {
		id = sanitizeID(id)
		if id != "" && id != primaryID {
			if _, ok := duplicateSet[id]; !ok {
				duplicateSet[id] = struct{}{}
				cleanDuplicates = append(cleanDuplicates, id)
			}
		}
	}
	if len(cleanDuplicates) == 0 {
		return MergePlan{}, errors.New("duplicate_ids are required")
	}
	var primary PersonRecord
	duplicates := make([]PersonRecord, 0, len(cleanDuplicates))
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		if record.ID == primaryID {
			primary = record
			continue
		}
		if _, ok := duplicateSet[record.ID]; ok {
			duplicates = append(duplicates, record)
		}
	}
	if primary.ID == "" {
		return MergePlan{}, errors.New("primary people record not found")
	}
	if len(duplicates) == 0 {
		return MergePlan{}, errors.New("no duplicate records were found")
	}
	conflicts := mergeScalarConflicts(primary, duplicates)
	additions := mergeAdditions(primary, duplicates)
	safe := true
	for _, conflict := range conflicts {
		if conflict.Severity == "high" {
			safe = false
			break
		}
	}
	return MergePlan{PrimaryID: primary.ID, DuplicateIDs: cleanDuplicates, Primary: primary, Duplicates: duplicates, Conflicts: conflicts, Additions: additions, SafeToMerge: safe, Explanation: "The merge keeps existing primary scalar values, fills missing scalar values from duplicates, appends non-duplicate collections, and records a verification-history merge event."}, nil
}

// BuildRetentionReport computes per-record and per-field retention actions for a workspace snapshot.
func BuildRetentionReport(workspace Workspace, now time.Time, dryRun bool) RetentionSweepReport {
	workspace.ensure()
	now = normalizedNow(now)
	items := make([]RetentionReviewItem, 0)
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		base := retentionBaseTime(record)
		if record.PrivacyPolicy.Retention != "" {
			items = append(items, retentionItem(record, "", record.PrivacyPolicy.Retention, base, now))
		}
		fields := make([]string, 0, len(record.PrivacyPolicy.FieldRetention))
		for field := range record.PrivacyPolicy.FieldRetention {
			fields = append(fields, field)
		}
		sort.Strings(fields)
		for _, field := range fields {
			items = append(items, retentionItem(record, field, record.PrivacyPolicy.FieldRetention[field], base, now))
		}
	}
	filtered := items[:0]
	for _, item := range items {
		if item.Action == RetentionActionKeep {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.SliceStable(filtered, func(i int, j int) bool {
		if filtered[i].Due != filtered[j].Due {
			return filtered[i].Due
		}
		if !filtered[i].DueAt.Equal(filtered[j].DueAt) {
			return filtered[i].DueAt.Before(filtered[j].DueAt)
		}
		if filtered[i].DisplayName != filtered[j].DisplayName {
			return filtered[i].DisplayName < filtered[j].DisplayName
		}
		return filtered[i].Field < filtered[j].Field
	})
	return RetentionSweepReport{GeneratedAt: now, DryRun: dryRun, Items: filtered, Explanation: "Retention labels are local governance metadata. The sweeper only erases due field groups labeled with erase_* policies; review labels create operator-visible review queue items."}
}

// BuildProvenanceDiff re-extracts bounded evidence previews and compares them with the current normalized record.
func BuildProvenanceDiff(record PersonRecord) ProvenanceDiff {
	record = NormalizeRecord(record)
	candidates := make([]PersonRecord, 0)
	for _, evidence := range record.Evidence {
		if strings.TrimSpace(evidence.TextPreview) == "" {
			continue
		}
		for _, candidate := range ExtractCandidates(evidence.TextPreview, evidence.RequestID, evidence.Path) {
			candidate = NormalizeRecord(candidate)
			if candidateMatchesRecord(candidate, record) {
				candidates = append(candidates, candidate)
			}
		}
	}
	candidates = dedupeRecords(candidates)
	return ProvenanceDiff{RecordID: record.ID, DisplayName: record.DisplayName, EvidenceCount: len(record.Evidence), ExtractedCandidates: candidates, FieldDiffs: provenanceFieldDiffs(record, candidates), Explanation: "This diff is advisory because retained evidence snippets are bounded previews, not complete transcripts or independent factual verification."}
}

func mergeScalarConflicts(primary PersonRecord, duplicates []PersonRecord) []MergeFieldConflict {
	checks := []struct {
		field    string
		primary  string
		severity string
		values   func(PersonRecord) string
	}{
		{field: "display_name", primary: primary.DisplayName, severity: "high", values: func(r PersonRecord) string { return r.DisplayName }},
		{field: "entity_kind", primary: primary.EntityKind, severity: "high", values: func(r PersonRecord) string { return r.EntityKind }},
		{field: "given_name", primary: primary.GivenName, severity: "review", values: func(r PersonRecord) string { return r.GivenName }},
		{field: "family_name", primary: primary.FamilyName, severity: "review", values: func(r PersonRecord) string { return r.FamilyName }},
		{field: "profession", primary: primary.Profession, severity: "review", values: func(r PersonRecord) string { return r.Profession }},
		{field: "organization", primary: primary.Organization, severity: "review", values: func(r PersonRecord) string { return r.Organization }},
		{field: "position", primary: primary.Position, severity: "review", values: func(r PersonRecord) string { return r.Position }},
		{field: "relationship_to_user", primary: primary.RelationshipToUser, severity: "review", values: func(r PersonRecord) string { return r.RelationshipToUser }},
		{field: "importance_to_user", primary: primary.ImportanceToUser, severity: "informational", values: func(r PersonRecord) string { return r.ImportanceToUser }},
		{field: "current_state", primary: primary.CurrentState, severity: "informational", values: func(r PersonRecord) string { return r.CurrentState }},
		{field: "jurisdiction", primary: primary.LegalProfile.Jurisdiction, severity: "review", values: func(r PersonRecord) string { return r.LegalProfile.Jurisdiction }},
	}
	conflicts := make([]MergeFieldConflict, 0)
	for _, check := range checks {
		values := make([]string, 0, len(duplicates))
		for _, duplicate := range duplicates {
			value := strings.TrimSpace(check.values(duplicate))
			if value == "" || value == check.primary || containsString(values, value) {
				continue
			}
			values = append(values, value)
		}
		if len(values) == 0 {
			continue
		}
		recommended := check.primary
		resolution := "primary value is retained"
		if recommended == "" {
			recommended = values[0]
			resolution = "primary is empty; first duplicate value would be copied"
		}
		conflicts = append(conflicts, MergeFieldConflict{Field: check.field, PrimaryValue: check.primary, DuplicateValues: values, RecommendedValue: recommended, Severity: check.severity, Resolution: resolution})
	}
	return conflicts
}

func mergeAdditions(primary PersonRecord, duplicates []PersonRecord) []MergeFieldAddition {
	primaryContacts := contactKeys(primary.Contacts)
	primarySocial := socialKeys(primary.SocialAccounts)
	primaryDates := dateKeys(primary.ImportantDates)
	primaryPreferences := preferenceKeys(primary.Preferences)
	primaryFacets := facetKeys(primary.OntologyFacets)
	primaryAffiliations := affiliationKeys(primary.Affiliations)
	collect := map[string][]string{}
	for _, duplicate := range duplicates {
		for _, item := range duplicate.Contacts {
			key := strings.ToLower(item.Kind + "|" + item.Value)
			if _, ok := primaryContacts[key]; !ok {
				collect["contacts"] = appendUniqueString(collect["contacts"], item.Kind+":"+item.Value)
			}
		}
		for _, item := range duplicate.SocialAccounts {
			key := strings.ToLower(item.Provider + "|" + item.Handle + "|" + item.URL)
			if _, ok := primarySocial[key]; !ok {
				collect["social_accounts"] = appendUniqueString(collect["social_accounts"], item.Provider+":"+item.Handle)
			}
		}
		for _, item := range duplicate.ImportantDates {
			key := item.Kind + "|" + item.Date
			if _, ok := primaryDates[key]; !ok {
				collect["important_dates"] = appendUniqueString(collect["important_dates"], item.Kind+":"+item.Date)
			}
		}
		for _, item := range duplicate.Preferences {
			key := item.Topic + "|" + strings.ToLower(item.Value)
			if _, ok := primaryPreferences[key]; !ok {
				collect["preferences"] = appendUniqueString(collect["preferences"], item.Topic+":"+item.Value)
			}
		}
		for _, item := range duplicate.OntologyFacets {
			key := strings.ToLower(item.Kind + "|" + item.Value)
			if _, ok := primaryFacets[key]; !ok {
				collect["ontology_facets"] = appendUniqueString(collect["ontology_facets"], item.Kind+":"+item.Value)
			}
		}
		for _, item := range duplicate.Affiliations {
			key := strings.ToLower(item.EntityKind + "|" + item.EntityName + "|" + item.Relation + "|" + item.Role)
			if _, ok := primaryAffiliations[key]; !ok {
				collect["affiliations"] = appendUniqueString(collect["affiliations"], item.Relation+":"+item.EntityName)
			}
		}
	}
	fields := make([]string, 0, len(collect))
	for field := range collect {
		fields = append(fields, field)
	}
	sort.Strings(fields)
	result := make([]MergeFieldAddition, 0, len(fields))
	for _, field := range fields {
		preview := collect[field]
		if len(preview) > 5 {
			preview = preview[:5]
		}
		result = append(result, MergeFieldAddition{Field: field, Count: len(collect[field]), Preview: preview})
	}
	return result
}

func retentionItem(record PersonRecord, field string, label string, base time.Time, now time.Time) RetentionReviewItem {
	label = normalizeLooseToken(label, 40)
	action, days := parseRetentionLabel(label)
	dueAt := time.Time{}
	if days > 0 {
		dueAt = base.Add(time.Duration(days) * 24 * time.Hour)
	}
	due := action == RetentionActionErase && days == 0 || action == RetentionActionReview && days == 0
	if days > 0 {
		due = !now.Before(dueAt)
	}
	ageDays := int(now.Sub(base).Hours() / 24)
	if ageDays < 0 {
		ageDays = 0
	}
	reason := label
	if field != "" {
		reason = field + " uses " + label
	}
	return RetentionReviewItem{RecordID: record.ID, DisplayName: record.DisplayName, Field: field, Retention: label, Action: action, DueAt: dueAt, Due: due, AgeDays: ageDays, Reason: reason}
}

func parseRetentionLabel(label string) (string, int) {
	switch label {
	case "", "keep", "retain", "permanent", "erased":
		return RetentionActionKeep, 0
	case "erase_on_request", "delete_on_request":
		return RetentionActionRequestOnly, 0
	case "erase_now", "delete_now":
		return RetentionActionErase, 0
	}
	if strings.HasPrefix(label, "review_") {
		return RetentionActionReview, retentionDays(strings.TrimPrefix(label, "review_"))
	}
	if strings.HasPrefix(label, "erase_") || strings.HasPrefix(label, "delete_") {
		label = strings.TrimPrefix(strings.TrimPrefix(label, "erase_"), "delete_")
		return RetentionActionErase, retentionDays(label)
	}
	return RetentionActionReview, 0
}

func retentionDays(token string) int {
	switch token {
	case "7d", "week":
		return 7
	case "30d", "month":
		return 30
	case "90d", "quarter":
		return 90
	case "180d", "half_year":
		return 180
	case "1y", "year", "365d":
		return 365
	default:
		return 0
	}
}

func retentionBaseTime(record PersonRecord) time.Time {
	base := record.UpdatedAt
	if base.IsZero() {
		base = record.CreatedAt
	}
	if base.IsZero() {
		base = time.Now().UTC()
	}
	return base.UTC()
}

func eraseRecordField(record *PersonRecord, field string) bool {
	field = normalizeLooseToken(field, 64)
	changed := false
	switch field {
	case "contacts", "contact", "emails", "messengers":
		changed = len(record.Contacts) > 0
		record.Contacts = nil
	case "social_accounts", "social", "profiles":
		changed = len(record.SocialAccounts) > 0
		record.SocialAccounts = nil
	case "important_dates", "dates", "birthdays":
		changed = len(record.ImportantDates) > 0
		record.ImportantDates = nil
	case "preferences":
		changed = len(record.Preferences) > 0
		record.Preferences = nil
	case "evidence", "provenance":
		changed = len(record.Evidence) > 0
		record.Evidence = nil
	case "notes":
		changed = record.Notes != ""
		record.Notes = ""
	case "affiliations":
		changed = len(record.Affiliations) > 0
		record.Affiliations = nil
	case "ontology_facets", "facets":
		changed = len(record.OntologyFacets) > 0
		record.OntologyFacets = nil
	case "legal_profile", "organization_profile":
		changed = !record.LegalProfile.IsZero()
		record.LegalProfile = OrganizationProfile{}
	case "tags":
		changed = len(record.Tags) > 0
		record.Tags = nil
	}
	if changed {
		if record.PrivacyPolicy.FieldRetention == nil {
			record.PrivacyPolicy.FieldRetention = map[string]string{}
		}
		record.PrivacyPolicy.FieldRetention[field] = "erased"
	}
	return changed
}

func provenanceFieldDiffs(record PersonRecord, candidates []PersonRecord) []ProvenanceFieldDiff {
	checks := []struct {
		field string
		value func(PersonRecord) string
	}{
		{field: "display_name", value: func(r PersonRecord) string { return r.DisplayName }},
		{field: "profession", value: func(r PersonRecord) string { return r.Profession }},
		{field: "organization", value: func(r PersonRecord) string { return r.Organization }},
		{field: "relationship_to_user", value: func(r PersonRecord) string { return r.RelationshipToUser }},
		{field: "jurisdiction", value: func(r PersonRecord) string { return r.LegalProfile.Jurisdiction }},
	}
	result := make([]ProvenanceFieldDiff, 0, len(checks)+4)
	for _, check := range checks {
		values := make([]string, 0)
		for _, candidate := range candidates {
			value := strings.TrimSpace(check.value(candidate))
			if value != "" && !containsString(values, value) {
				values = append(values, value)
			}
		}
		current := strings.TrimSpace(check.value(record))
		status := compareEvidenceValues(current, values)
		if status != "match" || len(values) > 0 {
			result = append(result, ProvenanceFieldDiff{Field: check.field, CurrentValue: current, EvidenceValues: values, Status: status})
		}
	}
	collectionChecks := []struct {
		field    string
		current  int
		evidence int
	}{
		{field: "contacts", current: len(record.Contacts), evidence: totalContacts(candidates)},
		{field: "social_accounts", current: len(record.SocialAccounts), evidence: totalSocialAccounts(candidates)},
		{field: "important_dates", current: len(record.ImportantDates), evidence: totalImportantDates(candidates)},
		{field: "preferences", current: len(record.Preferences), evidence: totalPreferences(candidates)},
	}
	for _, check := range collectionChecks {
		status := "match"
		if check.current == 0 && check.evidence > 0 {
			status = "missing_in_record"
		} else if check.current > 0 && check.evidence == 0 {
			status = "missing_in_evidence"
		} else if check.current != check.evidence {
			status = "count_diff"
		}
		if status != "match" {
			result = append(result, ProvenanceFieldDiff{Field: check.field, CurrentValue: fmt.Sprintf("%d stored", check.current), EvidenceValues: []string{fmt.Sprintf("%d extracted", check.evidence)}, Status: status})
		}
	}
	return result
}

func compareEvidenceValues(current string, evidence []string) string {
	if current == "" && len(evidence) == 0 {
		return "match"
	}
	if current == "" && len(evidence) > 0 {
		return "missing_in_record"
	}
	if current != "" && len(evidence) == 0 {
		return "missing_in_evidence"
	}
	for _, value := range evidence {
		if strings.EqualFold(current, value) {
			return "match"
		}
	}
	return "conflict"
}

func candidateMatchesRecord(candidate PersonRecord, record PersonRecord) bool {
	if candidate.ID == record.ID {
		return true
	}
	if normalizeNameKey(candidate.DisplayName) != "" && normalizeNameKey(candidate.DisplayName) == normalizeNameKey(record.DisplayName) {
		return true
	}
	return sharedEmail(candidate, record) || sharedSocialAccount(candidate, record)
}

func dedupeRecords(records []PersonRecord) []PersonRecord {
	result := make([]PersonRecord, 0, len(records))
	seen := map[string]struct{}{}
	for _, record := range records {
		record = NormalizeRecord(record)
		key := record.ID
		if key == "" {
			key = deterministicRecordID(record)
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, record)
	}
	return result
}

func contactKeys(items []ContactPoint) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[strings.ToLower(item.Kind+"|"+item.Value)] = struct{}{}
	}
	return keys
}

func socialKeys(items []SocialAccount) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[strings.ToLower(item.Provider+"|"+item.Handle+"|"+item.URL)] = struct{}{}
	}
	return keys
}

func dateKeys(items []ImportantDate) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[item.Kind+"|"+item.Date] = struct{}{}
	}
	return keys
}

func preferenceKeys(items []Preference) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[item.Topic+"|"+strings.ToLower(item.Value)] = struct{}{}
	}
	return keys
}

func facetKeys(items []OntologyFacet) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[strings.ToLower(item.Kind+"|"+item.Value)] = struct{}{}
	}
	return keys
}

func affiliationKeys(items []Affiliation) map[string]struct{} {
	keys := map[string]struct{}{}
	for _, item := range items {
		keys[strings.ToLower(item.EntityKind+"|"+item.EntityName+"|"+item.Relation+"|"+item.Role)] = struct{}{}
	}
	return keys
}

func totalContacts(records []PersonRecord) int {
	total := 0
	for _, record := range records {
		total += len(record.Contacts)
	}
	return total
}

func totalSocialAccounts(records []PersonRecord) int {
	total := 0
	for _, record := range records {
		total += len(record.SocialAccounts)
	}
	return total
}

func totalImportantDates(records []PersonRecord) int {
	total := 0
	for _, record := range records {
		total += len(record.ImportantDates)
	}
	return total
}

func totalPreferences(records []PersonRecord) int {
	total := 0
	for _, record := range records {
		total += len(record.Preferences)
	}
	return total
}

func appendUniqueString(items []string, value string) []string {
	value = boundedHumanText(value, 240)
	if value == "" || containsString(items, value) {
		return items
	}
	return append(items, value)
}

func containsString(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func normalizedNow(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now().UTC()
	}
	return now.UTC()
}

// MergeDecisionSet stores explicit operator choices for scalar fields during a merge.
type MergeDecisionSet struct {
	// FieldValues maps mergeable scalar field names to the value selected by the operator.
	FieldValues map[string]string `json:"field_values,omitempty"`
}

// RetentionPolicyUpdate describes one explicit field-retention policy edit from the Web UI.
type RetentionPolicyUpdate struct {
	// RecordID identifies the entity whose privacy policy should be updated.
	RecordID string `json:"record_id"`
	// Sensitivity optionally replaces the record-level sensitivity label.
	Sensitivity string `json:"sensitivity,omitempty"`
	// Retention optionally replaces the record-level retention label.
	Retention string `json:"retention,omitempty"`
	// FieldRetention merges per-field retention labels into the existing field-retention map.
	FieldRetention map[string]string `json:"field_retention,omitempty"`
	// ExportAllowed optionally replaces the explicit export permission when non-nil.
	ExportAllowed *bool `json:"export_allowed,omitempty"`
	// ReminderAllowed optionally replaces the explicit reminder permission when non-nil.
	ReminderAllowed *bool `json:"reminder_allowed,omitempty"`
}

// MergeWithDecisions merges duplicates into the primary record and then applies explicit scalar field choices.
func (s *Store) MergeWithDecisions(primaryID string, duplicateIDs []string, decisions MergeDecisionSet, actor string, note string) (PersonRecord, MergePlan, error) {
	if s == nil {
		return PersonRecord{}, MergePlan{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PersonRecord{}, MergePlan{}, err
	}
	plan, err := BuildMergePlan(workspace, primaryID, duplicateIDs)
	if err != nil {
		return PersonRecord{}, MergePlan{}, err
	}
	merged, err := mergeRecordsInWorkspace(&workspace, primaryID, duplicateIDs, actor, note)
	if err != nil {
		return PersonRecord{}, MergePlan{}, err
	}
	if len(decisions.FieldValues) > 0 {
		for field, value := range decisions.FieldValues {
			applyMergeDecision(&merged, field, value)
		}
		merged = NormalizeRecord(merged)
		for index := range workspace.Records {
			if workspace.Records[index].ID == merged.ID {
				workspace.Records[index] = merged
				break
			}
		}
	}
	if err := s.saveLocked(workspace); err != nil {
		return PersonRecord{}, MergePlan{}, err
	}
	return merged, plan, nil
}

// UpdateRetentionPolicies applies explicit operator-owned retention-policy edits without erasing data.
func (s *Store) UpdateRetentionPolicies(updates []RetentionPolicyUpdate, actor string, note string) (Workspace, error) {
	if s == nil {
		return Workspace{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Workspace{}, err
	}
	if len(updates) == 0 {
		return workspace, nil
	}
	changed := false
	now := time.Now().UTC()
	for _, update := range updates {
		update.RecordID = strings.TrimSpace(update.RecordID)
		if update.RecordID == "" {
			continue
		}
		for index := range workspace.Records {
			if workspace.Records[index].ID != update.RecordID {
				continue
			}
			policy := workspace.Records[index].PrivacyPolicy
			if update.Sensitivity != "" {
				policy.Sensitivity = update.Sensitivity
			}
			if update.Retention != "" {
				policy.Retention = update.Retention
			}
			if policy.FieldRetention == nil {
				policy.FieldRetention = map[string]string{}
			}
			for field, retention := range update.FieldRetention {
				field = normalizeLooseToken(field, 80)
				retention = normalizeLooseToken(retention, 80)
				if field == "" || retention == "" {
					continue
				}
				policy.FieldRetention[field] = retention
			}
			if update.ExportAllowed != nil {
				policy.ExportAllowed = *update.ExportAllowed
			}
			if update.ReminderAllowed != nil {
				policy.ReminderAllowed = *update.ReminderAllowed
			}
			workspace.Records[index].PrivacyPolicy = normalizePrivacyPolicy(policy)
			workspace.Records[index].UpdatedAt = now
			workspace.Records[index].VerificationHistory = append(workspace.Records[index].VerificationHistory, VerificationEvent{Timestamp: now, Status: workspace.Records[index].VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText("retention policy update: "+note, 500)})
			workspace.Records[index] = NormalizeRecord(workspace.Records[index])
			changed = true
			break
		}
	}
	if changed {
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return Workspace{}, err
		}
	}
	return workspace, nil
}

func mergeRecordsInWorkspace(workspace *Workspace, primaryID string, duplicateIDs []string, actor string, note string) (PersonRecord, error) {
	primaryID = strings.TrimSpace(primaryID)
	if primaryID == "" {
		return PersonRecord{}, errors.New("primary_id is required")
	}
	workspace.ensure()
	primaryIndex := -1
	duplicateSet := map[string]struct{}{}
	for _, id := range duplicateIDs {
		id = strings.TrimSpace(id)
		if id != "" && id != primaryID {
			duplicateSet[id] = struct{}{}
		}
	}
	for index := range workspace.Records {
		if workspace.Records[index].ID == primaryID {
			primaryIndex = index
			break
		}
	}
	if primaryIndex < 0 {
		return PersonRecord{}, fmt.Errorf("primary record not found: %s", primaryID)
	}
	merged := workspace.Records[primaryIndex]
	kept := make([]PersonRecord, 0, len(workspace.Records))
	now := time.Now().UTC()
	for _, record := range workspace.Records {
		if record.ID == primaryID {
			continue
		}
		if _, ok := duplicateSet[record.ID]; ok {
			merged = mergeRecords(merged, record)
			merged.VerificationHistory = append(merged.VerificationHistory, VerificationEvent{Timestamp: now, Status: merged.VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText("merged duplicate "+record.ID+": "+note, 500)})
			continue
		}
		kept = append(kept, record)
	}
	merged.ID = primaryID
	merged.UpdatedAt = now
	merged = NormalizeRecord(merged)
	kept = append(kept, merged)
	workspace.Records = kept
	workspace.UpdatedAt = now
	return merged, nil
}

func applyMergeDecision(record *PersonRecord, field string, value string) {
	field = normalizeLooseToken(field, 80)
	value = boundedHumanText(value, 1000)
	switch field {
	case "display_name":
		record.DisplayName = value
	case "entity_kind":
		record.EntityKind = value
	case "given_name":
		record.GivenName = value
	case "family_name":
		record.FamilyName = value
	case "profession":
		record.Profession = value
	case "organization":
		record.Organization = value
	case "position":
		record.Position = value
	case "relationship_to_user":
		record.RelationshipToUser = value
	case "importance_to_user":
		record.ImportanceToUser = value
	case "current_state":
		record.CurrentState = value
	case "status_summary":
		record.StatusSummary = value
	case "notes":
		record.Notes = value
	case "legal_profile.legal_name":
		record.LegalProfile.LegalName = value
	case "legal_profile.entity_type":
		record.LegalProfile.EntityType = value
	case "legal_profile.jurisdiction":
		record.LegalProfile.Jurisdiction = value
	case "legal_profile.activity_summary":
		record.LegalProfile.ActivitySummary = value
	}
}
