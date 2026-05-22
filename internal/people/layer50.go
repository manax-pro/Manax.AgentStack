package people

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// OntologyClaimBulkSelectionQueue selects claims from BuildClaimReviewQueue using the supplied queue filters.
	OntologyClaimBulkSelectionQueue = "queue"
	// OntologyClaimBulkSelectionExplicit selects only the explicitly supplied decisions.
	OntologyClaimBulkSelectionExplicit = "explicit"
)

// OntologyClaimBulkReviewRequest describes a dry-run or apply operation over several ontology claims.
type OntologyClaimBulkReviewRequest struct {
	// SelectionMode is queue or explicit. Queue mode expands the supplied query; explicit mode uses Decisions only.
	SelectionMode string `json:"selection_mode,omitempty"`
	// Query selects queue rows when SelectionMode is queue or when Decisions is empty.
	Query ClaimReviewQueueQuery `json:"query,omitempty"`
	// Decisions contains exact claim-level decisions supplied by the UI or an operator script.
	Decisions []OntologyClaimReviewDecision `json:"decisions,omitempty"`
	// DefaultAction is approve or reject for queue-expanded rows that do not have an explicit decision.
	DefaultAction string `json:"default_action,omitempty"`
	// PromoteToStructuredFields copies approved deterministic claims into first-class fields when safe.
	PromoteToStructuredFields bool `json:"promote_to_structured_fields,omitempty"`
	// DryRun prevents persistence and returns only the preview plan.
	DryRun bool `json:"dry_run"`
	// MaxItems bounds queue expansion and accidental mass adjudication.
	MaxItems int `json:"max_items,omitempty"`
	// Actor identifies the UI, script, or local operator issuing the bulk decision.
	Actor string `json:"actor,omitempty"`
	// Note is appended to each generated verification-history note after length bounding.
	Note string `json:"note,omitempty"`
}

// OntologyClaimBulkReviewItem previews or records one bulk claim adjudication row.
type OntologyClaimBulkReviewItem struct {
	// RecordID identifies the entity that owns the claim.
	RecordID string `json:"record_id"`
	// DisplayName is copied from the entity for operator-readable bulk previews.
	DisplayName string `json:"display_name"`
	// ClaimKey is the stable key used for the claim decision.
	ClaimKey string `json:"claim_key"`
	// ClaimIndex is the normalized claim index before applying the operation.
	ClaimIndex int `json:"claim_index"`
	// Action is approve, reject, or edit.
	Action string `json:"action"`
	// Before stores the normalized claim before applying the bulk operation.
	Before OntologyClaim `json:"before"`
	// After stores the normalized claim after a successful preview or apply operation.
	After OntologyClaim `json:"after"`
	// Diff contains field-level changes between Before and After for visual audit previews.
	Diff []OntologyClaimFieldDiff `json:"diff,omitempty"`
	// Validation contains pre-apply schema and automation-safety checks for this bulk row.
	Validation OntologyClaimValidationReport `json:"validation,omitempty"`
	// PromotedFields lists first-class record fields populated from an approved claim.
	PromotedFields []string `json:"promoted_fields,omitempty"`
	// Status is planned, applied, skipped, or failed.
	Status string `json:"status"`
	// Error stores a bounded row-level error without aborting the whole preview.
	Error string `json:"error,omitempty"`
}

// OntologyClaimBulkReviewReport summarizes one dry-run or persisted bulk claim adjudication operation.
type OntologyClaimBulkReviewReport struct {
	// GeneratedAt is the UTC time when the bulk report was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// DryRun reports whether the workspace was left unchanged.
	DryRun bool `json:"dry_run"`
	// SelectionMode is queue or explicit after normalization.
	SelectionMode string `json:"selection_mode"`
	// RequestedActions counts accepted actions before row-level validation.
	RequestedActions int `json:"requested_actions"`
	// PlannedActions counts rows that could be previewed or applied.
	PlannedActions int `json:"planned_actions"`
	// AppliedActions counts rows successfully persisted.
	AppliedActions int `json:"applied_actions"`
	// FailedActions counts row-level validation or persistence failures.
	FailedActions int `json:"failed_actions"`
	// ConflictSensitiveActions counts rows whose original queue item was conflict or automation sensitive.
	ConflictSensitiveActions int `json:"conflict_sensitive_actions"`
	// Items contains bounded row-level results in deterministic order.
	Items []OntologyClaimBulkReviewItem `json:"items,omitempty"`
	// Recommendations contains compact operator guidance for the bulk operation.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the safety boundary for bulk adjudication.
	Explanation string `json:"explanation"`
}

// BuildOntologyClaimBulkReviewPreview returns a deterministic dry-run preview without mutating the workspace.
func BuildOntologyClaimBulkReviewPreview(workspace Workspace, request OntologyClaimBulkReviewRequest) OntologyClaimBulkReviewReport {
	workspace.ensure()
	request = normalizeBulkReviewRequest(request)
	report := newBulkReviewReport(request, true)
	decisions, queueByKey := expandBulkReviewDecisions(workspace, request)
	report.RequestedActions = len(decisions)
	for _, decision := range decisions {
		item := previewBulkReviewDecision(workspace, decision, queueByKey)
		appendBulkReviewItem(&report, item)
	}
	finalizeBulkReviewReport(&report)
	return report
}

// BulkReviewOntologyClaims applies or previews a bounded set of ontology claim review decisions in one store transaction.
func (s *Store) BulkReviewOntologyClaims(request OntologyClaimBulkReviewRequest) (OntologyClaimBulkReviewReport, error) {
	if s == nil {
		return OntologyClaimBulkReviewReport{}, errors.New("people store is disabled")
	}
	request = normalizeBulkReviewRequest(request)
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return OntologyClaimBulkReviewReport{}, err
	}
	if request.DryRun {
		return BuildOntologyClaimBulkReviewPreview(workspace, request), nil
	}
	report := newBulkReviewReport(request, false)
	decisions, queueByKey := expandBulkReviewDecisions(workspace, request)
	report.RequestedActions = len(decisions)
	changed := false
	for _, decision := range decisions {
		item, didChange := applyBulkReviewDecision(&workspace, decision, queueByKey)
		if didChange {
			changed = true
		}
		appendBulkReviewItem(&report, item)
	}
	if changed {
		workspace.UpdatedAt = time.Now().UTC()
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return OntologyClaimBulkReviewReport{}, err
		}
	}
	finalizeBulkReviewReport(&report)
	return report, nil
}

// normalizeBulkReviewRequest bounds bulk review requests and supplies safe defaults.
func normalizeBulkReviewRequest(request OntologyClaimBulkReviewRequest) OntologyClaimBulkReviewRequest {
	request.SelectionMode = normalizeLooseToken(request.SelectionMode, 32)
	if request.SelectionMode == "" {
		if len(request.Decisions) > 0 {
			request.SelectionMode = OntologyClaimBulkSelectionExplicit
		} else {
			request.SelectionMode = OntologyClaimBulkSelectionQueue
		}
	}
	if request.SelectionMode != OntologyClaimBulkSelectionExplicit {
		request.SelectionMode = OntologyClaimBulkSelectionQueue
	}
	request.DefaultAction = normalizeLooseToken(request.DefaultAction, 32)
	if request.DefaultAction == "" {
		request.DefaultAction = OntologyClaimReviewActionApprove
	}
	if request.DefaultAction != OntologyClaimReviewActionApprove && request.DefaultAction != OntologyClaimReviewActionReject {
		request.DefaultAction = OntologyClaimReviewActionApprove
	}
	if request.MaxItems <= 0 || request.MaxItems > 250 {
		request.MaxItems = 100
	}
	request.Actor = boundedHumanText(request.Actor, 80)
	if request.Actor == "" {
		request.Actor = "bulk_review"
	}
	request.Note = boundedHumanText(request.Note, 240)
	request.Query = normalizeClaimReviewQueueQuery(request.Query)
	request.Query.Dossier.Limit = request.MaxItems
	if len(request.Decisions) > request.MaxItems {
		request.Decisions = append([]OntologyClaimReviewDecision(nil), request.Decisions[:request.MaxItems]...)
	}
	return request
}

// newBulkReviewReport initializes shared report metadata for dry-run and apply paths.
func newBulkReviewReport(request OntologyClaimBulkReviewRequest, dryRun bool) OntologyClaimBulkReviewReport {
	return OntologyClaimBulkReviewReport{GeneratedAt: time.Now().UTC(), DryRun: dryRun, SelectionMode: request.SelectionMode, Explanation: "Bulk claim adjudication is local and auditable. It can approve, reject, or edit claims, but external provider writes and messages remain blocked by separate readiness gates."}
}

// expandBulkReviewDecisions expands queue selections into exact claim decisions and preserves explicit overrides.
func expandBulkReviewDecisions(workspace Workspace, request OntologyClaimBulkReviewRequest) ([]OntologyClaimReviewDecision, map[string]ClaimReviewQueueItem) {
	queueByKey := map[string]ClaimReviewQueueItem{}
	decisions := make([]OntologyClaimReviewDecision, 0, request.MaxItems)
	seen := map[string]struct{}{}
	appendDecision := func(decision OntologyClaimReviewDecision) {
		decision.RecordID = sanitizeID(decision.RecordID)
		decision.ClaimKey = strings.TrimSpace(decision.ClaimKey)
		decision.Action = normalizeLooseToken(decision.Action, 32)
		if decision.Action == "" {
			decision.Action = request.DefaultAction
		}
		if decision.Actor == "" {
			decision.Actor = request.Actor
		}
		if decision.Note == "" {
			decision.Note = request.Note
		}
		decision.PromoteToStructuredFields = decision.PromoteToStructuredFields || request.PromoteToStructuredFields
		key := decision.RecordID + "\x00" + decision.ClaimKey + "\x00" + strconv.Itoa(decision.ClaimIndex) + "\x00" + decision.Action
		if decision.RecordID == "" || key == "" {
			return
		}
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		decisions = append(decisions, decision)
	}
	if request.SelectionMode == OntologyClaimBulkSelectionQueue {
		queue := BuildClaimReviewQueue(workspace, request.Query)
		for _, item := range queue.Items {
			if len(decisions) >= request.MaxItems {
				break
			}
			queueByKey[item.RecordID+"\x00"+item.ClaimKey] = item
			appendDecision(OntologyClaimReviewDecision{RecordID: item.RecordID, ClaimKey: item.ClaimKey, ClaimIndex: item.ClaimIndex, Action: request.DefaultAction, Actor: request.Actor, Note: request.Note, PromoteToStructuredFields: request.PromoteToStructuredFields})
		}
	}
	for _, decision := range request.Decisions {
		if len(decisions) >= request.MaxItems {
			break
		}
		appendDecision(decision)
	}
	return decisions, queueByKey
}

// previewBulkReviewDecision applies one decision to a temporary record copy and returns the row-level result.
func previewBulkReviewDecision(workspace Workspace, decision OntologyClaimReviewDecision, queueByKey map[string]ClaimReviewQueueItem) OntologyClaimBulkReviewItem {
	recordIndex := findRecordIndexByID(workspace.Records, sanitizeID(decision.RecordID))
	if recordIndex < 0 {
		return OntologyClaimBulkReviewItem{RecordID: sanitizeID(decision.RecordID), ClaimKey: strings.TrimSpace(decision.ClaimKey), Action: decision.Action, Status: "failed", Error: "people record not found"}
	}
	record := NormalizeRecord(workspace.Records[recordIndex])
	claimIndex := findClaimIndex(record.OntologyClaims, decision.ClaimKey, decision.ClaimIndex)
	item := baseBulkReviewItem(record, decision, claimIndex, queueByKey)
	if claimIndex < 0 {
		item.Status = "failed"
		item.Error = "ontology claim not found"
		return item
	}
	validation := BuildOntologyClaimValidationReport(workspace, decision)
	item.Validation = validation
	if validation.Blocking {
		item.Status = "failed"
		item.Error = firstClaimValidationError(validation)
		return item
	}
	copyRecord := record
	result, err := applyOntologyClaimDecision(&copyRecord, decision)
	if err != nil {
		item.Status = "failed"
		item.Error = boundedHumanText(err.Error(), 240)
		return item
	}
	item.After = result.Claim
	item.Diff = result.Diff
	item.PromotedFields = result.PromotedFields
	item.Status = "planned"
	return item
}

// applyBulkReviewDecision mutates one workspace record and returns whether persistence is required.
func applyBulkReviewDecision(workspace *Workspace, decision OntologyClaimReviewDecision, queueByKey map[string]ClaimReviewQueueItem) (OntologyClaimBulkReviewItem, bool) {
	recordIndex := findRecordIndexByID(workspace.Records, sanitizeID(decision.RecordID))
	if recordIndex < 0 {
		return OntologyClaimBulkReviewItem{RecordID: sanitizeID(decision.RecordID), ClaimKey: strings.TrimSpace(decision.ClaimKey), Action: decision.Action, Status: "failed", Error: "people record not found"}, false
	}
	record := NormalizeRecord(workspace.Records[recordIndex])
	claimIndex := findClaimIndex(record.OntologyClaims, decision.ClaimKey, decision.ClaimIndex)
	item := baseBulkReviewItem(record, decision, claimIndex, queueByKey)
	if claimIndex < 0 {
		item.Status = "failed"
		item.Error = "ontology claim not found"
		return item, false
	}
	validation := BuildOntologyClaimValidationReport(*workspace, decision)
	item.Validation = validation
	if validation.Blocking {
		item.Status = "failed"
		item.Error = firstClaimValidationError(validation)
		return item, false
	}
	result, err := applyOntologyClaimDecision(&record, decision)
	if err != nil {
		item.Status = "failed"
		item.Error = boundedHumanText(err.Error(), 240)
		return item, false
	}
	now := time.Now().UTC()
	record.UpdatedAt = now
	record.VerificationHistory = normalizeVerificationHistory(append(record.VerificationHistory, VerificationEvent{Timestamp: now, Status: record.VerificationStatus, Actor: boundedHumanText(decision.Actor, 80), Note: boundedHumanText(claimReviewHistoryNote(decision, result), 240)}))
	workspace.Records[recordIndex] = NormalizeRecord(record)
	item.After = result.Claim
	item.Diff = result.Diff
	item.PromotedFields = result.PromotedFields
	item.Status = "applied"
	return item, true
}

// baseBulkReviewItem constructs common preview/apply metadata for one row.
func baseBulkReviewItem(record PersonRecord, decision OntologyClaimReviewDecision, claimIndex int, queueByKey map[string]ClaimReviewQueueItem) OntologyClaimBulkReviewItem {
	item := OntologyClaimBulkReviewItem{RecordID: record.ID, DisplayName: record.DisplayName, ClaimKey: strings.TrimSpace(decision.ClaimKey), ClaimIndex: claimIndex, Action: normalizeLooseToken(decision.Action, 32), Status: "planned"}
	if claimIndex >= 0 && claimIndex < len(record.OntologyClaims) {
		item.Before = record.OntologyClaims[claimIndex]
		if item.ClaimKey == "" {
			item.ClaimKey = OntologyClaimKey(item.Before)
		}
	}
	if queueItem, ok := queueByKey[item.RecordID+"\x00"+item.ClaimKey]; ok && (queueItem.Conflict || queueItem.AutomationSensitive) {
		item.Error = strings.Join(queueItem.Reasons, "; ")
	}
	return item
}

// appendBulkReviewItem updates aggregate counters for one row.
func appendBulkReviewItem(report *OntologyClaimBulkReviewReport, item OntologyClaimBulkReviewItem) {
	if report == nil {
		return
	}
	report.Items = append(report.Items, item)
	switch item.Status {
	case "planned":
		report.PlannedActions++
	case "applied":
		report.PlannedActions++
		report.AppliedActions++
	case "failed":
		report.FailedActions++
	}
	if strings.Contains(item.Error, "conflicting_values_for_same_field") || strings.Contains(item.Error, "automation_sensitive_claim") {
		report.ConflictSensitiveActions++
	}
}

// finalizeBulkReviewReport sorts rows and produces aggregate recommendations.
func finalizeBulkReviewReport(report *OntologyClaimBulkReviewReport) {
	if report == nil {
		return
	}
	sort.SliceStable(report.Items, func(left int, right int) bool {
		if report.Items[left].Status != report.Items[right].Status {
			return report.Items[left].Status < report.Items[right].Status
		}
		if report.Items[left].DisplayName != report.Items[right].DisplayName {
			return report.Items[left].DisplayName < report.Items[right].DisplayName
		}
		return report.Items[left].ClaimKey < report.Items[right].ClaimKey
	})
	if report.FailedActions > 0 {
		report.Recommendations = append(report.Recommendations, fmt.Sprintf("Review %d failed bulk rows before applying another batch.", report.FailedActions))
	}
	if report.ConflictSensitiveActions > 0 {
		report.Recommendations = append(report.Recommendations, "Conflict-sensitive or automation-sensitive claims were included; inspect row reasons before final apply.")
	}
	if report.DryRun && report.PlannedActions > 0 {
		report.Recommendations = append(report.Recommendations, "Use the same request with dry_run=false only after comparing Before and After rows.")
	}
	if len(report.Recommendations) == 0 {
		report.Recommendations = append(report.Recommendations, "No blocking bulk-adjudication issues were detected for this request.")
	}
}

// findRecordIndexByID returns the index of a normalized record ID.
func findRecordIndexByID(records []PersonRecord, id string) int {
	id = sanitizeID(id)
	for index, record := range records {
		if record.ID == id {
			return index
		}
	}
	return -1
}
