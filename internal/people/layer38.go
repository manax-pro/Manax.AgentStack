package people

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// RetentionPolicyPreset describes one safe, reusable retention-policy bundle for the Web UI.
type RetentionPolicyPreset struct {
	// ID is the stable machine name accepted by bulk retention APIs.
	ID string `json:"id"`
	// Label is the operator-visible short name rendered in the retention policy editor.
	Label string `json:"label"`
	// Retention is the record-level retention label applied when the preset is selected.
	Retention string `json:"retention,omitempty"`
	// FieldRetention contains field-level retention labels applied by the preset.
	FieldRetention map[string]string `json:"field_retention,omitempty"`
	// Sensitivity is the optional handling label applied by the preset.
	Sensitivity string `json:"sensitivity,omitempty"`
	// ExportAllowed is copied to matching records when non-nil.
	ExportAllowed *bool `json:"export_allowed,omitempty"`
	// ReminderAllowed is copied to matching records when non-nil.
	ReminderAllowed *bool `json:"reminder_allowed,omitempty"`
	// Explanation explains the governance intent without exposing private values.
	Explanation string `json:"explanation"`
}

// RetentionBulkDecision describes one bounded bulk retention edit submitted by the Web UI.
type RetentionBulkDecision struct {
	// RecordIDs optionally restricts the bulk edit to selected records.
	RecordIDs []string `json:"record_ids,omitempty"`
	// Fields restricts field-level updates to named field groups such as contacts, evidence, notes, or preferences.
	Fields []string `json:"fields,omitempty"`
	// PresetID applies one default preset before explicit Retention or FieldRetention overrides.
	PresetID string `json:"preset_id,omitempty"`
	// Retention optionally replaces the record-level retention label.
	Retention string `json:"retention,omitempty"`
	// FieldRetention optionally replaces field-level retention labels for Fields or explicit map keys.
	FieldRetention map[string]string `json:"field_retention,omitempty"`
	// ApplyToDueOnly limits changes to records currently present in the due retention queue.
	ApplyToDueOnly bool `json:"apply_to_due_only,omitempty"`
	// IncludeReviewItems includes due review_* items when ApplyToDueOnly is true.
	IncludeReviewItems bool `json:"include_review_items,omitempty"`
}

// RetentionBulkResult summarizes a non-destructive bulk retention metadata edit.
type RetentionBulkResult struct {
	// UpdatedRecords counts records whose policy metadata changed.
	UpdatedRecords int `json:"updated_records"`
	// UpdatedFields counts field-retention entries changed by the operation.
	UpdatedFields int `json:"updated_fields"`
	// Preset contains the applied preset when the request referenced one.
	Preset *RetentionPolicyPreset `json:"preset,omitempty"`
	// Workspace contains the updated normalized workspace.
	Workspace Workspace `json:"workspace"`
}

// EntityLinkGateThresholds stores CI-style pass/fail requirements for entity-linking regression runs.
type EntityLinkGateThresholds struct {
	// MinPrecision is the minimum accepted pairwise precision.
	MinPrecision float64 `json:"min_precision,omitempty"`
	// MinRecall is the minimum accepted pairwise recall.
	MinRecall float64 `json:"min_recall,omitempty"`
	// MinF1 is the minimum accepted harmonic mean of precision and recall.
	MinF1 float64 `json:"min_f1,omitempty"`
	// MaxFalseMergeRate is the maximum accepted rate of linking records that are not the same entity.
	MaxFalseMergeRate float64 `json:"max_false_merge_rate,omitempty"`
	// MaxFalsePositives optionally caps the absolute number of unsafe false merges.
	MaxFalsePositives int `json:"max_false_positives,omitempty"`
	// MinTotal optionally requires a minimum labeled-case count before a gate may pass.
	MinTotal int `json:"min_total,omitempty"`
}

// EntityLinkGateResult combines evaluator metrics with explicit regression-gate decisions.
type EntityLinkGateResult struct {
	// Evaluation is the underlying precision, recall, F1, and false-merge measurement.
	Evaluation EntityLinkEvaluationResult `json:"evaluation"`
	// Thresholds contains the normalized CI thresholds used for the decision.
	Thresholds EntityLinkGateThresholds `json:"thresholds"`
	// Passed is true only when all enabled thresholds are satisfied.
	Passed bool `json:"passed"`
	// Violations lists human-readable failed threshold checks.
	Violations []string `json:"violations,omitempty"`
	// Explanation describes the gate semantics for CI logs and Web UI users.
	Explanation string `json:"explanation"`
}

// DefaultRetentionPolicyPresets returns deterministic presets that cover common privacy-governance workflows.
func DefaultRetentionPolicyPresets() []RetentionPolicyPreset {
	noExport := false
	allowExport := true
	allowReminder := true
	return []RetentionPolicyPreset{
		{ID: "minimal_contacts", Label: "Minimal contact retention", Retention: "review_1y", Sensitivity: "contact", FieldRetention: map[string]string{"contacts": "review_1y", "social_accounts": "review_1y", "evidence": "erase_90d"}, ExportAllowed: &noExport, Explanation: "Keeps contact channels reviewable while aggressively limiting evidence previews."},
		{ID: "birthday_reminders", Label: "Verified birthday reminders", Retention: "review_1y", Sensitivity: "personal", FieldRetention: map[string]string{"important_dates": "review_1y", "contacts": "review_1y", "evidence": "erase_180d"}, ReminderAllowed: &allowReminder, ExportAllowed: &allowExport, Explanation: "Permits confirmed birthday reminder export while keeping review deadlines on dates and contacts."},
		{ID: "strict_private", Label: "Strict private profile", Retention: "review_30d", Sensitivity: "restricted", FieldRetention: map[string]string{"contacts": "erase_90d", "social_accounts": "erase_90d", "preferences": "review_90d", "evidence": "erase_30d", "notes": "review_30d"}, ExportAllowed: &noExport, Explanation: "Short retention window for sensitive people or organization records."},
		{ID: "organization_watch", Label: "Organization watch", Retention: "review_1y", Sensitivity: "normal", FieldRetention: map[string]string{"legal_profile": "review_1y", "ontology_facets": "review_1y", "affiliations": "review_1y", "evidence": "erase_180d"}, ExportAllowed: &allowExport, Explanation: "Keeps business and institutional metadata reviewable without retaining evidence indefinitely."},
	}
}

// RetentionPresetByID finds a default retention preset by stable identifier.
func RetentionPresetByID(id string) (RetentionPolicyPreset, bool) {
	id = normalizeLooseToken(id, 80)
	for _, preset := range DefaultRetentionPolicyPresets() {
		if preset.ID == id {
			return cloneRetentionPolicyPreset(preset), true
		}
	}
	return RetentionPolicyPreset{}, false
}

// ApplyRetentionBulkDecision applies non-destructive retention-policy metadata changes to selected records.
func (s *Store) ApplyRetentionBulkDecision(decision RetentionBulkDecision, actor string, note string) (RetentionBulkResult, error) {
	if s == nil {
		return RetentionBulkResult{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RetentionBulkResult{}, err
	}
	workspace.ensure()
	selected := retentionRecordSelection(decision.RecordIDs)
	dueRecords, dueFields := retentionDueSelection(workspace, decision.ApplyToDueOnly, decision.IncludeReviewItems)
	var preset *RetentionPolicyPreset
	if strings.TrimSpace(decision.PresetID) != "" {
		stored, ok := RetentionPresetByID(decision.PresetID)
		if !ok {
			return RetentionBulkResult{}, errors.New("unknown retention preset: " + decision.PresetID)
		}
		preset = &stored
	}
	fields := normalizedRetentionFields(decision.Fields)
	fieldRetention := map[string]string{}
	if preset != nil {
		for field, retention := range preset.FieldRetention {
			fieldRetention[normalizeLooseToken(field, 80)] = normalizeLooseToken(retention, 80)
		}
	}
	for field, retention := range decision.FieldRetention {
		field = normalizeLooseToken(field, 80)
		retention = normalizeLooseToken(retention, 80)
		if field != "" && retention != "" {
			fieldRetention[field] = retention
		}
	}
	if len(fields) > 0 && len(fieldRetention) == 0 && strings.TrimSpace(decision.Retention) != "" {
		for _, field := range fields {
			fieldRetention[field] = normalizeLooseToken(decision.Retention, 80)
		}
	}
	now := time.Now().UTC()
	updatedRecords := 0
	updatedFields := 0
	for index := range workspace.Records {
		record := NormalizeRecord(workspace.Records[index])
		if len(selected) > 0 {
			if _, ok := selected[record.ID]; !ok {
				continue
			}
		}
		if decision.ApplyToDueOnly {
			if _, ok := dueRecords[record.ID]; !ok {
				continue
			}
		}
		changed := false
		policy := record.PrivacyPolicy
		if preset != nil {
			if preset.Sensitivity != "" && policy.Sensitivity != preset.Sensitivity {
				policy.Sensitivity = preset.Sensitivity
				changed = true
			}
			if preset.Retention != "" && policy.Retention != preset.Retention {
				policy.Retention = preset.Retention
				changed = true
			}
			if preset.ExportAllowed != nil && policy.ExportAllowed != *preset.ExportAllowed {
				policy.ExportAllowed = *preset.ExportAllowed
				changed = true
			}
			if preset.ReminderAllowed != nil && policy.ReminderAllowed != *preset.ReminderAllowed {
				policy.ReminderAllowed = *preset.ReminderAllowed
				changed = true
			}
		}
		if retention := normalizeLooseToken(decision.Retention, 80); retention != "" && len(fields) == 0 {
			if policy.Retention != retention {
				policy.Retention = retention
				changed = true
			}
		}
		if policy.FieldRetention == nil {
			policy.FieldRetention = map[string]string{}
		}
		for field, retention := range fieldRetention {
			if decision.ApplyToDueOnly {
				if _, ok := dueFields[record.ID+"|"+field]; !ok && len(fields) > 0 {
					continue
				}
			}
			if policy.FieldRetention[field] != retention {
				policy.FieldRetention[field] = retention
				updatedFields++
				changed = true
			}
		}
		if changed {
			record.PrivacyPolicy = normalizePrivacyPolicy(policy)
			record.UpdatedAt = now
			record.VerificationHistory = normalizeVerificationHistory(append(record.VerificationHistory, VerificationEvent{Timestamp: now, Status: record.VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(nonEmptyString(note, "bulk retention policy update"), 500)}))
			workspace.Records[index] = NormalizeRecord(record)
			updatedRecords++
		}
	}
	if updatedRecords > 0 {
		workspace.UpdatedAt = now
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return RetentionBulkResult{}, err
		}
	}
	return RetentionBulkResult{UpdatedRecords: updatedRecords, UpdatedFields: updatedFields, Preset: preset, Workspace: workspace}, nil
}

// EvaluateEntityLinkingGate evaluates duplicate-linking cases and applies explicit CI-style thresholds.
func EvaluateEntityLinkingGate(cases []EntityLinkEvaluationCase, threshold float64, falseMergeBudget float64, gate EntityLinkGateThresholds) EntityLinkGateResult {
	evaluation := EvaluateEntityLinking(cases, threshold, falseMergeBudget)
	gate.MinPrecision = clamp01(gate.MinPrecision)
	gate.MinRecall = clamp01(gate.MinRecall)
	gate.MinF1 = clamp01(gate.MinF1)
	gate.MaxFalseMergeRate = clamp01(gate.MaxFalseMergeRate)
	if gate.MaxFalseMergeRate == 0 && falseMergeBudget > 0 {
		gate.MaxFalseMergeRate = clamp01(falseMergeBudget)
	}
	violations := make([]string, 0, 6)
	if gate.MinTotal > 0 && evaluation.Total < gate.MinTotal {
		violations = append(violations, "total cases below minimum")
	}
	if gate.MinPrecision > 0 && evaluation.Precision < gate.MinPrecision {
		violations = append(violations, "precision below minimum")
	}
	if gate.MinRecall > 0 && evaluation.Recall < gate.MinRecall {
		violations = append(violations, "recall below minimum")
	}
	if gate.MinF1 > 0 && evaluation.F1 < gate.MinF1 {
		violations = append(violations, "f1 below minimum")
	}
	if gate.MaxFalseMergeRate > 0 && evaluation.FalseMergeRate > gate.MaxFalseMergeRate {
		violations = append(violations, "false-merge rate above maximum")
	}
	if gate.MaxFalsePositives >= 0 && evaluation.FalsePositive > gate.MaxFalsePositives && gate.MaxFalsePositives != 0 {
		violations = append(violations, "false-positive count above maximum")
	}
	return EntityLinkGateResult{Evaluation: evaluation, Thresholds: gate, Passed: len(violations) == 0, Violations: violations, Explanation: "The gate is deterministic and pairwise. It prevents regressions from passing CI when precision, recall, F1, false-merge rate, or corpus size constraints are violated."}
}

func cloneRetentionPolicyPreset(preset RetentionPolicyPreset) RetentionPolicyPreset {
	preset.FieldRetention = cloneStringMap(preset.FieldRetention)
	return preset
}

func cloneStringMap(values map[string]string) map[string]string {
	if len(values) == 0 {
		return nil
	}
	copy := make(map[string]string, len(values))
	for key, value := range values {
		copy[key] = value
	}
	return copy
}

func retentionRecordSelection(ids []string) map[string]struct{} {
	selected := map[string]struct{}{}
	for _, id := range ids {
		id = sanitizeID(id)
		if id != "" {
			selected[id] = struct{}{}
		}
	}
	return selected
}

func retentionDueSelection(workspace Workspace, dueOnly bool, includeReview bool) (map[string]struct{}, map[string]struct{}) {
	records := map[string]struct{}{}
	fields := map[string]struct{}{}
	if !dueOnly {
		return records, fields
	}
	report := BuildRetentionReport(workspace, time.Now().UTC(), true)
	for _, item := range report.Items {
		if !item.Due {
			continue
		}
		if item.Action != RetentionActionErase && !(includeReview && item.Action == RetentionActionReview) {
			continue
		}
		records[item.RecordID] = struct{}{}
		if item.Field != "" {
			fields[item.RecordID+"|"+normalizeLooseToken(item.Field, 80)] = struct{}{}
		}
	}
	return records, fields
}

func normalizedRetentionFields(fields []string) []string {
	result := make([]string, 0, len(fields))
	seen := map[string]struct{}{}
	for _, field := range fields {
		field = normalizeLooseToken(field, 80)
		if field == "" {
			continue
		}
		if _, ok := seen[field]; ok {
			continue
		}
		seen[field] = struct{}{}
		result = append(result, field)
	}
	sort.Strings(result)
	return result
}
