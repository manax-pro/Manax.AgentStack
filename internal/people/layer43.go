package people

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// EntityLinkAnnotationNeedsReview marks a pair label that still requires an operator decision.
	EntityLinkAnnotationNeedsReview = "needs_review"
	// EntityLinkAnnotationApproved marks a pair label accepted as a valid fixture row.
	EntityLinkAnnotationApproved = "approved"
	// EntityLinkAnnotationRejected marks a pair label that should not participate in regression fixtures.
	EntityLinkAnnotationRejected = "rejected"
)

// EntityLinkRecordPreview stores a bounded copy of one entity record side shown in the annotation UI.
type EntityLinkRecordPreview struct {
	// ID is the normalized local entity identifier used by the pairwise duplicate evaluator.
	ID string `json:"id,omitempty"`
	// DisplayName is the bounded human-readable entity name used by the annotation table.
	DisplayName string `json:"display_name,omitempty"`
	// EntityKind is the normalized ontology kind of this side of the pair.
	EntityKind string `json:"entity_kind,omitempty"`
	// Organization is copied from the source record when it helps explain a duplicate decision.
	Organization string `json:"organization,omitempty"`
	// RelationshipToUser is copied from the source record when it helps annotate social-graph duplicates.
	RelationshipToUser string `json:"relationship_to_user,omitempty"`
	// Contacts contains bounded contact values that contributed to the duplicate score.
	Contacts []ContactPoint `json:"contacts,omitempty"`
	// SocialAccounts contains bounded social account handles that contributed to the duplicate score.
	SocialAccounts []SocialAccount `json:"social_accounts,omitempty"`
}

// EntityLinkAnnotation stores one operator-reviewed pair label for duplicate-linking regression fixtures.
type EntityLinkAnnotation struct {
	// ID is a stable annotation identifier derived from the pair IDs when absent.
	ID string `json:"id"`
	// CaseID is the stable fixture row identifier generated from the pair unless explicitly supplied.
	CaseID string `json:"case_id"`
	// CreatedAt is the UTC time when the annotation was first stored.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the annotation was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// LeftID is the normalized identifier of the first entity record.
	LeftID string `json:"left_id"`
	// RightID is the normalized identifier of the second entity record.
	RightID string `json:"right_id"`
	// SameEntity is the gold label selected by the operator for evaluator fixtures.
	SameEntity bool `json:"same_entity"`
	// Status is needs_review, approved, or rejected.
	Status string `json:"status"`
	// Score is the deterministic duplicate score observed when the annotation was proposed or saved.
	Score float64 `json:"score"`
	// Reasons contains bounded score explanations used by reviewers.
	Reasons []string `json:"reasons,omitempty"`
	// Left stores a bounded preview of the left record for UI display and fixture export.
	Left EntityLinkRecordPreview `json:"left"`
	// Right stores a bounded preview of the right record for UI display and fixture export.
	Right EntityLinkRecordPreview `json:"right"`
	// Annotator identifies the local UI, importer, or review tool that wrote the label.
	Annotator string `json:"annotator,omitempty"`
	// Note stores a bounded reviewer note explaining the decision.
	Note string `json:"note,omitempty"`
}

// EntityLinkAnnotationRequest describes one annotation save operation accepted by the Web UI.
type EntityLinkAnnotationRequest struct {
	// ID optionally identifies an existing annotation to update.
	ID string `json:"id,omitempty"`
	// CaseID optionally supplies a human-readable fixture row ID.
	CaseID string `json:"case_id,omitempty"`
	// LeftID identifies the first people-memory record in the pair.
	LeftID string `json:"left_id"`
	// RightID identifies the second people-memory record in the pair.
	RightID string `json:"right_id"`
	// SameEntity is the reviewed gold label for the pair.
	SameEntity bool `json:"same_entity"`
	// Status is needs_review, approved, or rejected; empty defaults to approved.
	Status string `json:"status,omitempty"`
	// Annotator identifies the UI or importer that made the decision.
	Annotator string `json:"annotator,omitempty"`
	// Note stores a bounded explanation for the decision.
	Note string `json:"note,omitempty"`
}

// EntityLinkAnnotationWorkspace describes stored labels and fresh candidate pairs for the annotation UI.
type EntityLinkAnnotationWorkspace struct {
	// GeneratedAt is the UTC time when the annotation workspace payload was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Candidates contains fresh duplicate candidates that do not yet have stored annotations.
	Candidates []EntityLinkAnnotation `json:"candidates"`
	// Annotations contains stored operator labels sorted by update time and score.
	Annotations []EntityLinkAnnotation `json:"annotations"`
	// Fixture contains approved annotations converted into evaluator cases.
	Fixture EntityLinkFixtureFile `json:"fixture"`
	// Explanation states the quality boundary of the annotation UI.
	Explanation string `json:"explanation"`
}

// PrivacyAuditIssue describes one actionable privacy-governance weakness in entity memory.
type PrivacyAuditIssue struct {
	// RecordID identifies the entity record that should be reviewed.
	RecordID string `json:"record_id"`
	// DisplayName stores a bounded label for the affected record.
	DisplayName string `json:"display_name"`
	// Field identifies the structured field group that caused the issue.
	Field string `json:"field"`
	// Severity is info, warn, or high.
	Severity string `json:"severity"`
	// Message explains the issue without exposing full private values.
	Message string `json:"message"`
	// Recommendation gives a concrete review or retention action.
	Recommendation string `json:"recommendation"`
}

// PrivacyAuditReport summarizes field-level privacy and retention enforcement readiness.
type PrivacyAuditReport struct {
	// GeneratedAt is the UTC time used to create the report.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalRecords is the number of normalized records considered.
	TotalRecords int `json:"total_records"`
	// Issues contains bounded actionable findings sorted by severity and record name.
	Issues []PrivacyAuditIssue `json:"issues"`
	// BySeverity counts findings by severity.
	BySeverity map[string]int `json:"by_severity"`
	// Explanation describes the audit boundary.
	Explanation string `json:"explanation"`
}

// EntityLinkAnnotationWorkspace returns stored annotations and fresh duplicate candidates without mutating the workspace.
func (s *Store) EntityLinkAnnotationWorkspace(limit int) (EntityLinkAnnotationWorkspace, error) {
	if s == nil {
		return EntityLinkAnnotationWorkspace{}, errors.New("people store is disabled")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return EntityLinkAnnotationWorkspace{}, err
	}
	return BuildEntityLinkAnnotationWorkspace(workspace, limit), nil
}

// SaveEntityLinkAnnotation creates or updates one reviewed duplicate-linking pair label.
func (s *Store) SaveEntityLinkAnnotation(request EntityLinkAnnotationRequest) (EntityLinkAnnotation, error) {
	if s == nil {
		return EntityLinkAnnotation{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return EntityLinkAnnotation{}, err
	}
	annotation, err := buildAnnotationFromRequest(workspace, request)
	if err != nil {
		return EntityLinkAnnotation{}, err
	}
	now := time.Now().UTC()
	matched := -1
	for index := range workspace.CorpusAnnotations {
		if workspace.CorpusAnnotations[index].ID == annotation.ID {
			matched = index
			break
		}
	}
	if matched >= 0 {
		annotation.CreatedAt = workspace.CorpusAnnotations[matched].CreatedAt
		annotation.UpdatedAt = now
		workspace.CorpusAnnotations[matched] = annotation
	} else {
		annotation.CreatedAt = now
		annotation.UpdatedAt = now
		workspace.CorpusAnnotations = append(workspace.CorpusAnnotations, annotation)
	}
	workspace.UpdatedAt = now
	s.sortWorkspace(&workspace)
	workspace.CorpusAnnotations = normalizeEntityLinkAnnotations(workspace.CorpusAnnotations)
	if err := s.saveLocked(workspace); err != nil {
		return EntityLinkAnnotation{}, err
	}
	return annotation, nil
}

// EntityLinkFixtureFromAnnotations returns approved annotations as evaluator cases for CI or manual export.
func EntityLinkFixtureFromAnnotations(annotations []EntityLinkAnnotation) EntityLinkFixtureFile {
	cases := make([]EntityLinkEvaluationCase, 0, len(annotations))
	for _, annotation := range annotations {
		annotation = normalizeEntityLinkAnnotation(annotation)
		if annotation.Status != EntityLinkAnnotationApproved {
			continue
		}
		cases = append(cases, EntityLinkEvaluationCase{ID: annotation.CaseID, Left: previewToRecord(annotation.Left), Right: previewToRecord(annotation.Right), SameEntity: annotation.SameEntity})
	}
	return EntityLinkFixtureFile{Cases: cases, Threshold: 0.7, FalseMergeBudget: 0.02, Gate: EntityLinkGateThresholds{MinPrecision: 0.95, MinRecall: 0.8, MinF1: 0.85, MaxFalseMergeRate: 0.02, MinTotal: len(cases)}}
}

// BuildEntityLinkAnnotationWorkspace combines stored labels with fresh duplicate-candidate proposals.
func BuildEntityLinkAnnotationWorkspace(workspace Workspace, limit int) EntityLinkAnnotationWorkspace {
	workspace.ensure()
	stored := normalizeEntityLinkAnnotations(workspace.CorpusAnnotations)
	seenPairs := map[string]struct{}{}
	for _, annotation := range stored {
		seenPairs[pairKey(annotation.LeftID, annotation.RightID)] = struct{}{}
	}
	candidates := make([]EntityLinkAnnotation, 0)
	for _, candidate := range FindDuplicateCandidates(workspace, limit*2) {
		if len(candidate.Records) < 2 {
			continue
		}
		primary := candidate.Records[0]
		for _, duplicate := range candidate.Records[1:] {
			key := pairKey(primary.ID, duplicate.ID)
			if _, ok := seenPairs[key]; ok {
				continue
			}
			annotation := annotationFromRecords(primary, duplicate, candidate.Score, candidate.Reasons)
			annotation.Status = EntityLinkAnnotationNeedsReview
			candidates = append(candidates, annotation)
			seenPairs[key] = struct{}{}
			if len(candidates) >= limit {
				break
			}
		}
		if len(candidates) >= limit {
			break
		}
	}
	return EntityLinkAnnotationWorkspace{GeneratedAt: time.Now().UTC(), Candidates: candidates, Annotations: stored, Fixture: EntityLinkFixtureFromAnnotations(stored), Explanation: "Corpus annotation labels are operator-reviewed pair labels. They are useful for regression tests, but they are not a replacement for a statistically designed multilingual annotation corpus."}
}

// BuildPrivacyAuditReport inspects records for missing retention labels, unsafe export flags, and reminder governance gaps.
func BuildPrivacyAuditReport(workspace Workspace) PrivacyAuditReport {
	workspace.ensure()
	report := PrivacyAuditReport{GeneratedAt: time.Now().UTC(), TotalRecords: len(workspace.Records), BySeverity: map[string]int{}, Explanation: "This report audits metadata and policy coverage; it does not transmit data or erase fields. Use retention sweeps for destructive enforcement."}
	for _, record := range workspace.Records {
		addPrivacyIssues(&report, record)
	}
	sort.SliceStable(report.Issues, func(left int, right int) bool {
		ls := severityRank(report.Issues[left].Severity)
		rs := severityRank(report.Issues[right].Severity)
		if ls == rs {
			if report.Issues[left].DisplayName == report.Issues[right].DisplayName {
				return report.Issues[left].Field < report.Issues[right].Field
			}
			return report.Issues[left].DisplayName < report.Issues[right].DisplayName
		}
		return ls > rs
	})
	return report
}

// PrivacyAudit returns a field-level privacy enforcement readiness report for the current workspace.
func (s *Store) PrivacyAudit() (PrivacyAuditReport, error) {
	if s == nil {
		return PrivacyAuditReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PrivacyAuditReport{}, err
	}
	return BuildPrivacyAuditReport(workspace), nil
}

func buildAnnotationFromRequest(workspace Workspace, request EntityLinkAnnotationRequest) (EntityLinkAnnotation, error) {
	leftID := sanitizeID(request.LeftID)
	rightID := sanitizeID(request.RightID)
	if leftID == "" || rightID == "" || leftID == rightID {
		return EntityLinkAnnotation{}, errors.New("two distinct record IDs are required")
	}
	left, leftOK := findRecordByID(workspace.Records, leftID)
	right, rightOK := findRecordByID(workspace.Records, rightID)
	if !leftOK || !rightOK {
		return EntityLinkAnnotation{}, errors.New("annotation pair record was not found")
	}
	score, reasons := duplicateScore(left, right)
	annotation := annotationFromRecords(left, right, score, reasons)
	annotation.ID = sanitizeID(request.ID)
	if annotation.ID == "" {
		annotation.ID = stableAnnotationID(left.ID, right.ID)
	}
	annotation.CaseID = boundedHumanText(request.CaseID, 160)
	if annotation.CaseID == "" {
		annotation.CaseID = annotation.ID
	}
	annotation.SameEntity = request.SameEntity
	annotation.Status = normalizeAnnotationStatus(request.Status)
	annotation.Annotator = boundedHumanText(request.Annotator, 80)
	annotation.Note = boundedHumanText(request.Note, 400)
	return normalizeEntityLinkAnnotation(annotation), nil
}

func annotationFromRecords(left PersonRecord, right PersonRecord, score float64, reasons []string) EntityLinkAnnotation {
	left = NormalizeRecord(left)
	right = NormalizeRecord(right)
	id := stableAnnotationID(left.ID, right.ID)
	return EntityLinkAnnotation{ID: id, CaseID: id, LeftID: left.ID, RightID: right.ID, SameEntity: score >= 0.7, Status: EntityLinkAnnotationNeedsReview, Score: clamp01(score), Reasons: normalizeStringList(reasons, 16, 120), Left: previewFromRecord(left), Right: previewFromRecord(right)}
}

func previewFromRecord(record PersonRecord) EntityLinkRecordPreview {
	record = NormalizeRecord(record)
	return EntityLinkRecordPreview{ID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, Organization: record.Organization, RelationshipToUser: record.RelationshipToUser, Contacts: boundedContacts(record.Contacts), SocialAccounts: boundedSocialAccounts(record.SocialAccounts)}
}

func previewToRecord(preview EntityLinkRecordPreview) PersonRecord {
	return NormalizeRecord(PersonRecord{ID: preview.ID, DisplayName: preview.DisplayName, EntityKind: preview.EntityKind, Organization: preview.Organization, RelationshipToUser: preview.RelationshipToUser, Contacts: preview.Contacts, SocialAccounts: preview.SocialAccounts, Source: "annotation_fixture", Confidence: 1})
}

func boundedContacts(values []ContactPoint) []ContactPoint {
	if len(values) > 4 {
		values = values[:4]
	}
	out := make([]ContactPoint, 0, len(values))
	for _, value := range values {
		out = append(out, ContactPoint{Kind: value.Kind, Value: boundedHumanText(value.Value, 160), Verified: value.Verified})
	}
	return out
}

func boundedSocialAccounts(values []SocialAccount) []SocialAccount {
	if len(values) > 4 {
		values = values[:4]
	}
	out := make([]SocialAccount, 0, len(values))
	for _, value := range values {
		out = append(out, SocialAccount{Provider: value.Provider, Handle: boundedHumanText(value.Handle, 120), URL: boundedHumanText(value.URL, 240), Verified: value.Verified})
	}
	return out
}

func normalizeEntityLinkAnnotations(values []EntityLinkAnnotation) []EntityLinkAnnotation {
	result := make([]EntityLinkAnnotation, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = normalizeEntityLinkAnnotation(value)
		if value.ID == "" {
			continue
		}
		if _, ok := seen[value.ID]; ok {
			continue
		}
		seen[value.ID] = struct{}{}
		result = append(result, value)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].Status == result[right].Status {
			if result[left].UpdatedAt.Equal(result[right].UpdatedAt) {
				return result[left].ID < result[right].ID
			}
			return result[left].UpdatedAt.After(result[right].UpdatedAt)
		}
		return result[left].Status == EntityLinkAnnotationNeedsReview
	})
	return result
}

func normalizeEntityLinkAnnotation(value EntityLinkAnnotation) EntityLinkAnnotation {
	value.ID = sanitizeID(value.ID)
	value.LeftID = sanitizeID(value.LeftID)
	value.RightID = sanitizeID(value.RightID)
	if value.ID == "" {
		value.ID = stableAnnotationID(value.LeftID, value.RightID)
	}
	value.CaseID = boundedHumanText(value.CaseID, 160)
	if value.CaseID == "" {
		value.CaseID = value.ID
	}
	value.Status = normalizeAnnotationStatus(value.Status)
	value.Score = clamp01(value.Score)
	value.Reasons = normalizeStringList(value.Reasons, 16, 120)
	value.Left.DisplayName = boundedHumanText(value.Left.DisplayName, 120)
	value.Left.EntityKind = normalizeEntityKind(value.Left.EntityKind)
	value.Left.Organization = boundedHumanText(value.Left.Organization, 160)
	value.Left.RelationshipToUser = normalizeLooseToken(value.Left.RelationshipToUser, 80)
	value.Left.Contacts = boundedContacts(value.Left.Contacts)
	value.Left.SocialAccounts = boundedSocialAccounts(value.Left.SocialAccounts)
	value.Right.DisplayName = boundedHumanText(value.Right.DisplayName, 120)
	value.Right.EntityKind = normalizeEntityKind(value.Right.EntityKind)
	value.Right.Organization = boundedHumanText(value.Right.Organization, 160)
	value.Right.RelationshipToUser = normalizeLooseToken(value.Right.RelationshipToUser, 80)
	value.Right.Contacts = boundedContacts(value.Right.Contacts)
	value.Right.SocialAccounts = boundedSocialAccounts(value.Right.SocialAccounts)
	value.Annotator = boundedHumanText(value.Annotator, 80)
	value.Note = boundedHumanText(value.Note, 400)
	return value
}

func normalizeAnnotationStatus(value string) string {
	switch normalizeLooseToken(value, 40) {
	case EntityLinkAnnotationNeedsReview:
		return EntityLinkAnnotationNeedsReview
	case EntityLinkAnnotationRejected:
		return EntityLinkAnnotationRejected
	default:
		return EntityLinkAnnotationApproved
	}
}

func findRecordByID(records []PersonRecord, id string) (PersonRecord, bool) {
	for _, record := range records {
		record = NormalizeRecord(record)
		if record.ID == id {
			return record, true
		}
	}
	return PersonRecord{}, false
}

func pairKey(leftID string, rightID string) string {
	leftID = sanitizeID(leftID)
	rightID = sanitizeID(rightID)
	if leftID > rightID {
		leftID, rightID = rightID, leftID
	}
	return leftID + "|" + rightID
}

func stableAnnotationID(leftID string, rightID string) string {
	hash := sha256.Sum256([]byte(pairKey(leftID, rightID)))
	return "pair_" + hex.EncodeToString(hash[:])[:20]
}

func addPrivacyIssues(report *PrivacyAuditReport, record PersonRecord) {
	record = NormalizeRecord(record)
	fieldRetention := record.PrivacyPolicy.FieldRetention
	if len(record.Contacts) > 0 && strings.TrimSpace(fieldRetention["contacts"]) == "" {
		appendPrivacyIssue(report, record, "contacts", "high", "Contact channels exist without a field-level retention policy.", "Set contacts to erase_1y, review_1y, keep, or another explicit policy.")
	}
	if len(record.SocialAccounts) > 0 && strings.TrimSpace(fieldRetention["social_accounts"]) == "" {
		appendPrivacyIssue(report, record, "social_accounts", "warn", "Social accounts exist without a field-level retention policy.", "Assign a retention policy to social_accounts.")
	}
	if len(record.ImportantDates) > 0 && strings.TrimSpace(fieldRetention["important_dates"]) == "" {
		appendPrivacyIssue(report, record, "important_dates", "warn", "Important dates exist without explicit retention metadata.", "Assign a retention policy to important_dates.")
	}
	if record.PrivacyPolicy.ExportAllowed && record.VerificationStatus != VerifiedStatus {
		appendPrivacyIssue(report, record, "export_allowed", "high", "Record is exportable before it is verified.", "Verify the record first or disable export_allowed.")
	}
	if record.PrivacyPolicy.ReminderAllowed && record.VerificationStatus != VerifiedStatus {
		appendPrivacyIssue(report, record, "reminder_allowed", "high", "Reminder handoff is allowed for an unverified record.", "Verify the record first or disable reminder_allowed.")
	}
	if len(record.Evidence) > 0 && strings.TrimSpace(fieldRetention["evidence"]) == "" {
		appendPrivacyIssue(report, record, "evidence", "warn", "Evidence previews exist without a retention policy.", "Assign evidence retention, for example review_90d or erase_1y.")
	}
	if record.VerificationStatus == RejectedStatus && strings.TrimSpace(record.PrivacyPolicy.Retention) == "" {
		appendPrivacyIssue(report, record, "retention", "info", "Rejected extraction candidate has no record-level retention label.", "Consider erase_30d or delete_on_request for rejected candidates.")
	}
}

func appendPrivacyIssue(report *PrivacyAuditReport, record PersonRecord, field string, severity string, message string, recommendation string) {
	issue := PrivacyAuditIssue{RecordID: record.ID, DisplayName: record.DisplayName, Field: normalizeLooseToken(field, 80), Severity: severity, Message: message, Recommendation: recommendation}
	report.Issues = append(report.Issues, issue)
	report.BySeverity[severity]++
}

func severityRank(value string) int {
	switch value {
	case "high":
		return 3
	case "warn":
		return 2
	default:
		return 1
	}
}
