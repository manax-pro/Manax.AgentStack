package people

import (
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// RetentionReviewDecisionMarkReviewed resets the review horizon for selected records or fields.
	RetentionReviewDecisionMarkReviewed = "mark_reviewed"
	// RetentionReviewDecisionEraseDue erases selected due erase_* field groups without applying unrelated items.
	RetentionReviewDecisionEraseDue = "erase_due"
	// RetentionReviewDecisionExtend30D rewrites selected policies to review_30d.
	RetentionReviewDecisionExtend30D = "extend_30d"
	// RetentionReviewDecisionExtend90D rewrites selected policies to review_90d.
	RetentionReviewDecisionExtend90D = "extend_90d"
	// RetentionReviewDecisionExtend1Y rewrites selected policies to review_1y.
	RetentionReviewDecisionExtend1Y = "extend_1y"
)

// RetentionBulkReviewDecision describes one no-JSON retention calendar action submitted by the Web UI.
type RetentionBulkReviewDecision struct {
	// RecordIDs limits the operation to selected records. Empty applies to due items only when DueOnly is true.
	RecordIDs []string `json:"record_ids,omitempty"`
	// Fields limits the operation to selected field groups. Empty targets record-level policies.
	Fields []string `json:"fields,omitempty"`
	// Action is mark_reviewed, erase_due, extend_30d, extend_90d, or extend_1y.
	Action string `json:"action"`
	// DueOnly restricts the operation to currently due retention items.
	DueOnly bool `json:"due_only,omitempty"`
}

// RetentionBulkReviewResult summarizes one destructive or non-destructive retention calendar decision.
type RetentionBulkReviewResult struct {
	// Action is the normalized action applied by the store.
	Action string `json:"action"`
	// ChangedRecords counts records whose metadata or field values changed.
	ChangedRecords int `json:"changed_records"`
	// ErasedFields counts field groups erased by an erase_due decision.
	ErasedFields int `json:"erased_fields"`
	// ReviewedItems counts due review items acknowledged by the operator.
	ReviewedItems int `json:"reviewed_items"`
	// Workspace contains the updated normalized workspace.
	Workspace Workspace `json:"workspace"`
}

// ApplyRetentionBulkReviewDecision applies a calendar-oriented retention decision without requiring raw JSON editing in the browser.
func (s *Store) ApplyRetentionBulkReviewDecision(decision RetentionBulkReviewDecision, actor string, note string) (RetentionBulkReviewResult, error) {
	if s == nil {
		return RetentionBulkReviewResult{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RetentionBulkReviewResult{}, err
	}
	workspace.ensure()
	decision = normalizeRetentionBulkReviewDecision(decision)
	if decision.Action == "" {
		return RetentionBulkReviewResult{}, errors.New("retention review action is required")
	}
	now := time.Now().UTC()
	due := BuildRetentionReport(workspace, now, true)
	selectedItems := selectedRetentionItems(due.Items, decision)
	if decision.DueOnly && len(selectedItems) == 0 {
		return RetentionBulkReviewResult{Action: decision.Action, Workspace: workspace}, nil
	}
	itemSet := retentionItemSet(selectedItems)
	changedRecords := 0
	erasedFields := 0
	reviewedItems := 0
	for index := range workspace.Records {
		record := NormalizeRecord(workspace.Records[index])
		if !retentionDecisionTargetsRecord(record.ID, decision, itemSet) {
			continue
		}
		changed := false
		policy := record.PrivacyPolicy
		switch decision.Action {
		case RetentionReviewDecisionEraseDue:
			for _, item := range selectedItems {
				if item.RecordID != record.ID || item.Action != RetentionActionErase || !item.Due || item.Field == "" {
					continue
				}
				if eraseRecordField(&record, item.Field) {
					changed = true
					erasedFields++
				}
			}
		case RetentionReviewDecisionMarkReviewed:
			reviewedItems += countReviewItemsForRecord(selectedItems, record.ID)
			if policy.FieldRetention == nil {
				policy.FieldRetention = map[string]string{}
			}
			for _, item := range selectedItems {
				if item.RecordID != record.ID || item.Action != RetentionActionReview {
					continue
				}
				if _, days := parseRetentionLabel(item.Retention); days == 0 {
					if item.Field == "" {
						policy.Retention = "review_90d"
					} else {
						policy.FieldRetention[normalizeLooseToken(item.Field, 80)] = "review_90d"
					}
				}
			}
			record.UpdatedAt = now
			changed = true
		case RetentionReviewDecisionExtend30D, RetentionReviewDecisionExtend90D, RetentionReviewDecisionExtend1Y:
			label := retentionLabelForReviewExtension(decision.Action)
			fields := normalizedRetentionFields(decision.Fields)
			if len(fields) == 0 {
				if policy.Retention != label {
					policy.Retention = label
					changed = true
				}
			} else {
				if policy.FieldRetention == nil {
					policy.FieldRetention = map[string]string{}
				}
				for _, field := range fields {
					if policy.FieldRetention[field] != label {
						policy.FieldRetention[field] = label
						changed = true
					}
				}
			}
		default:
			return RetentionBulkReviewResult{}, errors.New("unsupported retention review action: " + decision.Action)
		}
		if changed {
			record.PrivacyPolicy = normalizePrivacyPolicy(policy)
			if record.UpdatedAt.IsZero() || record.UpdatedAt.Before(now) {
				record.UpdatedAt = now
			}
			record.VerificationHistory = normalizeVerificationHistory(append(record.VerificationHistory, VerificationEvent{Timestamp: now, Status: record.VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(nonEmptyString(note, "retention calendar bulk review"), 500)}))
			workspace.Records[index] = NormalizeRecord(record)
			changedRecords++
		}
	}
	if changedRecords > 0 {
		workspace.UpdatedAt = now
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return RetentionBulkReviewResult{}, err
		}
	}
	return RetentionBulkReviewResult{Action: decision.Action, ChangedRecords: changedRecords, ErasedFields: erasedFields, ReviewedItems: reviewedItems, Workspace: workspace}, nil
}

func normalizeRetentionBulkReviewDecision(decision RetentionBulkReviewDecision) RetentionBulkReviewDecision {
	decision.Action = normalizeLooseToken(decision.Action, 64)
	decision.RecordIDs = normalizeReviewRecordIDs(decision.RecordIDs)
	decision.Fields = normalizedRetentionFields(decision.Fields)
	return decision
}

func normalizeReviewRecordIDs(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = sanitizeID(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func selectedRetentionItems(items []RetentionReviewItem, decision RetentionBulkReviewDecision) []RetentionReviewItem {
	records := retentionRecordSelection(decision.RecordIDs)
	fields := map[string]struct{}{}
	for _, field := range decision.Fields {
		fields[field] = struct{}{}
	}
	selected := make([]RetentionReviewItem, 0, len(items))
	for _, item := range items {
		if len(records) > 0 {
			if _, ok := records[item.RecordID]; !ok {
				continue
			}
		}
		if len(fields) > 0 {
			if _, ok := fields[normalizeLooseToken(item.Field, 80)]; !ok {
				continue
			}
		}
		if decision.DueOnly && !item.Due {
			continue
		}
		selected = append(selected, item)
	}
	return selected
}

func retentionItemSet(items []RetentionReviewItem) map[string]struct{} {
	result := map[string]struct{}{}
	for _, item := range items {
		result[item.RecordID+"|"+normalizeLooseToken(item.Field, 80)] = struct{}{}
	}
	return result
}

func retentionDecisionTargetsRecord(recordID string, decision RetentionBulkReviewDecision, itemSet map[string]struct{}) bool {
	if len(decision.RecordIDs) > 0 {
		found := false
		for _, id := range decision.RecordIDs {
			if id == recordID {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if decision.DueOnly {
		if len(decision.Fields) == 0 {
			for key := range itemSet {
				if strings.HasPrefix(key, recordID+"|") {
					return true
				}
			}
			return false
		}
		for _, field := range decision.Fields {
			if _, ok := itemSet[recordID+"|"+field]; ok {
				return true
			}
		}
		return false
	}
	return true
}

func countReviewItemsForRecord(items []RetentionReviewItem, recordID string) int {
	count := 0
	for _, item := range items {
		if item.RecordID == recordID && item.Action == RetentionActionReview {
			count++
		}
	}
	return count
}

func retentionLabelForReviewExtension(action string) string {
	switch action {
	case RetentionReviewDecisionExtend30D:
		return "review_30d"
	case RetentionReviewDecisionExtend90D:
		return "review_90d"
	case RetentionReviewDecisionExtend1Y:
		return "review_1y"
	default:
		return "review_90d"
	}
}
