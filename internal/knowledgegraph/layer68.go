package knowledgegraph

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// SourceFactReviewSeverityLow identifies a pending task whose graph impact is small, reversible, and safe for batch acceptance.
	SourceFactReviewSeverityLow = "low"
	// SourceFactReviewSeverityModerate identifies a pending task that is not destructive but should be reviewed individually.
	SourceFactReviewSeverityModerate = "moderate"
	// SourceFactReviewSeverityHigh identifies a pending task with a broad graph impact that should not be batch accepted.
	SourceFactReviewSeverityHigh = "high"
	// SourceFactReviewSeverityDestructive identifies a pending task that removed graph objects or deleted a source fact.
	SourceFactReviewSeverityDestructive = "destructive"

	// SourceFactReviewDashboardConfirmationPhrase is the explicit operator phrase required for dashboard batch operations.
	SourceFactReviewDashboardConfirmationPhrase = SourceFactImpactReviewConfirmationPhrase
)

// SourceFactEditReviewDashboardRequest filters the graph source-fact edit review dashboard and batch operations.
type SourceFactEditReviewDashboardRequest struct {
	// Status optionally restricts tasks to pending_review, accepted, reverted, or needs_followup.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts dashboard rows to low, moderate, high, or destructive tasks.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts dashboard rows to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts dashboard rows to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// Limit bounds the number of returned task rows and groups.
	Limit int `json:"limit,omitempty"`
	// TaskIDs optionally restricts batch operations to an explicit set of task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator context running the dashboard action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for dashboard status transitions.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for batch status transitions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for dashboard batch status transitions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactEditReviewDashboardReport summarizes source-fact graph-impact tasks for bulk and manual review.
type SourceFactEditReviewDashboardReport struct {
	// GeneratedAt is the UTC time when the dashboard was built.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalTasks is the total number of queued source-fact edit impact tasks in the workspace.
	TotalTasks int `json:"total_tasks"`
	// ReturnedTasks is the number of task rows included in this bounded dashboard response.
	ReturnedTasks int `json:"returned_tasks"`
	// PendingReview is the number of tasks still waiting for review.
	PendingReview int `json:"pending_review"`
	// LowRiskPending is the number of pending tasks classified as low severity.
	LowRiskPending int `json:"low_risk_pending"`
	// BatchAcceptEligible is the number of pending low-risk tasks that can be accepted as a batch.
	BatchAcceptEligible int `json:"batch_accept_eligible"`
	// ManualReviewRequired is the number of pending tasks that require individual review before acceptance.
	ManualReviewRequired int `json:"manual_review_required"`
	// HighImpactPending is the number of pending tasks classified as high severity.
	HighImpactPending int `json:"high_impact_pending"`
	// DestructivePending is the number of pending tasks classified as destructive.
	DestructivePending int `json:"destructive_pending"`
	// ByStatus counts dashboard rows by queue status.
	ByStatus map[string]int `json:"by_status"`
	// BySeverity counts dashboard rows by review severity.
	BySeverity map[string]int `json:"by_severity"`
	// ByRecord counts dashboard rows by people-memory record id.
	ByRecord map[string]int `json:"by_record"`
	// ByFactPath counts dashboard rows by exact source-fact path.
	ByFactPath map[string]int `json:"by_fact_path"`
	// Groups aggregates pending work by record, source-fact path, severity, and status.
	Groups []SourceFactEditReviewGroup `json:"groups"`
	// Tasks contains bounded review rows ordered by status, severity, and recency.
	Tasks []SourceFactEditReviewTask `json:"tasks"`
	// BatchAcceptEligibleTaskIDs lists low-risk pending tasks that the dashboard can batch accept after APPLY confirmation.
	BatchAcceptEligibleTaskIDs []string `json:"batch_accept_eligible_task_ids"`
	// Findings contains deterministic dashboard-level review warnings and hints.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactEditReviewGroup aggregates tasks that affect the same source record, fact path, severity, and status.
type SourceFactEditReviewGroup struct {
	// Key is a stable dashboard grouping key suitable for UI selection and sorting.
	Key string `json:"key"`
	// RecordID identifies the people-memory record affected by the group.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact source-fact path affected by the group.
	FactPath string `json:"fact_path"`
	// Severity is low, moderate, high, or destructive.
	Severity string `json:"severity"`
	// Status is pending_review, accepted, reverted, or needs_followup.
	Status string `json:"status"`
	// Count is the number of tasks in this group.
	Count int `json:"count"`
	// PendingReview is the number of grouped tasks still waiting for review.
	PendingReview int `json:"pending_review"`
	// BatchAcceptEligible is the number of grouped tasks eligible for batch acceptance.
	BatchAcceptEligible int `json:"batch_accept_eligible"`
	// ManualReviewRequired is the number of grouped tasks that require individual review.
	ManualReviewRequired int `json:"manual_review_required"`
	// ChangeCount is the total number of graph object changes across grouped tasks.
	ChangeCount int `json:"change_count"`
	// TaskIDs lists the grouped task identifiers in deterministic order.
	TaskIDs []string `json:"task_ids"`
}

// SourceFactEditReviewTask is one dashboard row with risk classification and side-by-side impact metadata.
type SourceFactEditReviewTask struct {
	// TaskID identifies the queued source-fact edit impact task.
	TaskID string `json:"task_id"`
	// Status is the current queue status for the task.
	Status string `json:"status"`
	// Severity is low, moderate, high, or destructive.
	Severity string `json:"severity"`
	// RecordID identifies the changed people-memory record.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact edited source-fact path.
	FactPath string `json:"fact_path"`
	// Action records the original source-fact edit action.
	Action string `json:"action"`
	// ObjectID identifies the graph object that initiated the source-fact edit, when known.
	ObjectID string `json:"object_id,omitempty"`
	// CreatedAt is the UTC time when the task was queued.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the task or review status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// ChangeCount is the total number of added, removed, and updated graph objects in the bounded impact report.
	ChangeCount int `json:"change_count"`
	// AddedNodes is the number of graph nodes added by the source-fact edit.
	AddedNodes int `json:"added_nodes"`
	// RemovedNodes is the number of graph nodes removed by the source-fact edit.
	RemovedNodes int `json:"removed_nodes"`
	// UpdatedNodes is the number of graph nodes updated by the source-fact edit.
	UpdatedNodes int `json:"updated_nodes"`
	// AddedEdges is the number of graph edges added by the source-fact edit.
	AddedEdges int `json:"added_edges"`
	// RemovedEdges is the number of graph edges removed by the source-fact edit.
	RemovedEdges int `json:"removed_edges"`
	// UpdatedEdges is the number of graph edges updated by the source-fact edit.
	UpdatedEdges int `json:"updated_edges"`
	// BeforeValue is the source-fact value before the edit.
	BeforeValue string `json:"before_value,omitempty"`
	// AfterValue is the source-fact value after the edit.
	AfterValue string `json:"after_value,omitempty"`
	// RollbackAvailable reports whether the task has a scalar reverse source-fact edit plan.
	RollbackAvailable bool `json:"rollback_available"`
	// BatchAcceptEligible reports whether the dashboard can accept this task in a low-risk batch operation.
	BatchAcceptEligible bool `json:"batch_accept_eligible"`
	// ManualReviewRequired reports whether this row must be reviewed individually.
	ManualReviewRequired bool `json:"manual_review_required"`
	// ReviewReasons explains the deterministic classification in operator-visible language.
	ReviewReasons []string `json:"review_reasons,omitempty"`
	// Impact stores the bounded before/after graph diff for side-by-side UI inspection.
	Impact GraphImpactReport `json:"impact"`
	// Task stores the original queued task for audit and rollback details.
	Task SourceFactEditImpactTask `json:"task"`
}

// SourceFactEditReviewBatchAcceptResult reports which low-risk dashboard tasks were accepted by a batch operation.
type SourceFactEditReviewBatchAcceptResult struct {
	// GeneratedAt is the UTC time when the batch operation completed.
	GeneratedAt time.Time `json:"generated_at"`
	// RequestedTaskIDs lists the explicit task identifiers requested by the caller, if any.
	RequestedTaskIDs []string `json:"requested_task_ids,omitempty"`
	// AcceptedTaskIDs lists the pending low-risk task identifiers that were accepted.
	AcceptedTaskIDs []string `json:"accepted_task_ids"`
	// SkippedTaskIDs lists task identifiers that were not accepted by the safety filter.
	SkippedTaskIDs []string `json:"skipped_task_ids,omitempty"`
	// Dashboard contains the refreshed review dashboard after the batch operation.
	Dashboard SourceFactEditReviewDashboardReport `json:"dashboard"`
	// Findings contains deterministic batch-operation warnings and hints.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactEditReviewDashboard returns a grouped and severity-classified dashboard for impact-queue review.
func (s *Store) SourceFactEditReviewDashboard(request SourceFactEditReviewDashboardRequest) (SourceFactEditReviewDashboardReport, error) {
	if s == nil {
		return SourceFactEditReviewDashboardReport{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditReviewDashboardReport{}, err
	}
	return BuildSourceFactEditReviewDashboard(workspace, request), nil
}

// BuildSourceFactEditReviewDashboard builds the deterministic source-fact review dashboard without mutating a Store.
func BuildSourceFactEditReviewDashboard(workspace Workspace, request SourceFactEditReviewDashboardRequest) SourceFactEditReviewDashboardReport {
	workspace.ensure()
	request = normalizeSourceFactEditReviewDashboardRequest(request)
	tasks := normalizeSourceFactEditImpactTasks(workspace.SourceFactEditImpactTasks)
	report := SourceFactEditReviewDashboardReport{
		GeneratedAt: time.Now().UTC(),
		TotalTasks:  len(tasks),
		ByStatus:    map[string]int{},
		BySeverity:  map[string]int{},
		ByRecord:    map[string]int{},
		ByFactPath:  map[string]int{},
		Groups:      []SourceFactEditReviewGroup{},
		Tasks:       []SourceFactEditReviewTask{},
	}
	groupMap := map[string]*SourceFactEditReviewGroup{}
	for _, task := range tasks {
		row := BuildSourceFactEditReviewTask(task)
		if !sourceFactReviewMatches(row, request) {
			continue
		}
		report.ByStatus[row.Status]++
		report.BySeverity[row.Severity]++
		report.ByRecord[row.RecordID]++
		report.ByFactPath[row.FactPath]++
		if row.Status == SourceFactImpactStatusPendingReview {
			report.PendingReview++
			if row.Severity == SourceFactReviewSeverityLow {
				report.LowRiskPending++
			}
			if row.Severity == SourceFactReviewSeverityHigh {
				report.HighImpactPending++
			}
			if row.Severity == SourceFactReviewSeverityDestructive {
				report.DestructivePending++
			}
			if row.ManualReviewRequired {
				report.ManualReviewRequired++
			}
			if row.BatchAcceptEligible {
				report.BatchAcceptEligible++
				report.BatchAcceptEligibleTaskIDs = append(report.BatchAcceptEligibleTaskIDs, row.TaskID)
			}
		}
		key := strings.Join([]string{row.RecordID, row.FactPath, row.Severity, row.Status}, "|")
		group := groupMap[key]
		if group == nil {
			group = &SourceFactEditReviewGroup{Key: key, RecordID: row.RecordID, FactPath: row.FactPath, Severity: row.Severity, Status: row.Status, TaskIDs: []string{}}
			groupMap[key] = group
		}
		group.Count++
		group.ChangeCount += row.ChangeCount
		group.TaskIDs = append(group.TaskIDs, row.TaskID)
		if row.Status == SourceFactImpactStatusPendingReview {
			group.PendingReview++
		}
		if row.BatchAcceptEligible {
			group.BatchAcceptEligible++
		}
		if row.ManualReviewRequired {
			group.ManualReviewRequired++
		}
		report.Tasks = append(report.Tasks, row)
	}
	for _, group := range groupMap {
		sort.Strings(group.TaskIDs)
		report.Groups = append(report.Groups, *group)
	}
	sortSourceFactReviewRows(report.Tasks)
	sortSourceFactReviewGroups(report.Groups)
	sort.Strings(report.BatchAcceptEligibleTaskIDs)
	if len(report.Tasks) > request.Limit {
		report.Tasks = report.Tasks[:request.Limit]
	}
	if len(report.Groups) > request.Limit {
		report.Groups = report.Groups[:request.Limit]
	}
	report.ReturnedTasks = len(report.Tasks)
	appendSourceFactEditReviewDashboardFindings(&report)
	return report
}

// BuildSourceFactEditReviewTask classifies one source-fact edit impact task for dashboard review.
func BuildSourceFactEditReviewTask(task SourceFactEditImpactTask) SourceFactEditReviewTask {
	task = normalizeSourceFactEditImpactTask(task)
	row := SourceFactEditReviewTask{
		TaskID:            task.ID,
		Status:            task.Status,
		RecordID:          task.RecordID,
		FactPath:          task.FactPath,
		Action:            task.Action,
		ObjectID:          task.ObjectID,
		CreatedAt:         task.CreatedAt,
		UpdatedAt:         task.UpdatedAt,
		BeforeValue:       task.BeforeFact.Value,
		AfterValue:        task.AfterFact.Value,
		RollbackAvailable: task.Rollback.Available,
		Impact:            task.GraphImpact,
		Task:              task,
	}
	row.AddedNodes = len(task.GraphImpact.AddedNodes)
	row.RemovedNodes = len(task.GraphImpact.RemovedNodes)
	row.UpdatedNodes = len(task.GraphImpact.UpdatedNodes)
	row.AddedEdges = len(task.GraphImpact.AddedEdges)
	row.RemovedEdges = len(task.GraphImpact.RemovedEdges)
	row.UpdatedEdges = len(task.GraphImpact.UpdatedEdges)
	row.ChangeCount = row.AddedNodes + row.RemovedNodes + row.UpdatedNodes + row.AddedEdges + row.RemovedEdges + row.UpdatedEdges
	row.Severity, row.ReviewReasons = classifySourceFactEditReviewTask(row)
	row.BatchAcceptEligible = row.Status == SourceFactImpactStatusPendingReview && row.Severity == SourceFactReviewSeverityLow && row.RollbackAvailable && strings.EqualFold(strings.TrimSpace(row.Action), "edit")
	row.ManualReviewRequired = row.Status == SourceFactImpactStatusPendingReview && !row.BatchAcceptEligible
	if row.BatchAcceptEligible {
		row.ReviewReasons = append(row.ReviewReasons, "eligible for batch accept because the task is pending, scalar, reversible, and low-impact")
	}
	return row
}

// BatchAcceptLowRiskSourceFactEditReviewTasks accepts pending low-risk dashboard tasks after explicit APPLY confirmation.
func (s *Store) BatchAcceptLowRiskSourceFactEditReviewTasks(request SourceFactEditReviewDashboardRequest) (SourceFactEditReviewBatchAcceptResult, error) {
	if s == nil {
		return SourceFactEditReviewBatchAcceptResult{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactEditReviewDashboardRequest(request)
	if !request.Confirmed || request.ConfirmationPhrase != SourceFactReviewDashboardConfirmationPhrase {
		return SourceFactEditReviewBatchAcceptResult{}, errors.New("source-fact review dashboard batch accept requires confirmed=true and confirmation_phrase=APPLY")
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditReviewBatchAcceptResult{}, err
	}
	requested := makeStringSet(request.TaskIDs)
	acceptedSet := map[string]struct{}{}
	skippedSet := map[string]struct{}{}
	for index := range workspace.SourceFactEditImpactTasks {
		row := BuildSourceFactEditReviewTask(workspace.SourceFactEditImpactTasks[index])
		if !sourceFactReviewMatches(row, request) {
			continue
		}
		if len(requested) > 0 {
			if _, ok := requested[row.TaskID]; !ok {
				continue
			}
		}
		if !row.BatchAcceptEligible {
			skippedSet[row.TaskID] = struct{}{}
			continue
		}
		workspace.SourceFactEditImpactTasks[index].Status = SourceFactImpactStatusAccepted
		workspace.SourceFactEditImpactTasks[index].UpdatedAt = now
		workspace.SourceFactEditImpactTasks[index].ReviewActor = request.Actor
		workspace.SourceFactEditImpactTasks[index].ReviewNote = nonEmptyImpactText(request.Note, "batch accepted low-risk source-fact graph-impact task")
		workspace.SourceFactEditImpactTasks[index].ReviewHistory = append(workspace.SourceFactEditImpactTasks[index].ReviewHistory, SourceFactEditImpactReviewEvent{Timestamp: now, Status: SourceFactImpactStatusAccepted, Actor: request.Actor, Note: nonEmptyImpactText(request.Note, "batch accepted low-risk source-fact graph-impact task")})
		acceptedSet[row.TaskID] = struct{}{}
	}
	for id := range requested {
		if _, ok := acceptedSet[id]; !ok {
			skippedSet[id] = struct{}{}
		}
	}
	workspace.SourceFactEditImpactTasks = normalizeSourceFactEditImpactTasks(workspace.SourceFactEditImpactTasks)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return SourceFactEditReviewBatchAcceptResult{}, err
	}
	result := SourceFactEditReviewBatchAcceptResult{
		GeneratedAt:      now,
		RequestedTaskIDs: sortedSetKeys(requested),
		AcceptedTaskIDs:  sortedSetKeys(acceptedSet),
		SkippedTaskIDs:   sortedSetKeys(skippedSet),
		Dashboard:        BuildSourceFactEditReviewDashboard(workspace, request),
	}
	if len(result.AcceptedTaskIDs) == 0 {
		result.Findings = append(result.Findings, "No pending low-risk source-fact graph-impact tasks matched the dashboard batch-accept filter.")
	}
	if len(result.SkippedTaskIDs) > 0 {
		result.Findings = append(result.Findings, "Some requested tasks were skipped because they were not pending low-risk reversible edits or did not match the dashboard filter.")
	}
	return result, nil
}

// classifySourceFactEditReviewTask assigns a deterministic dashboard severity from graph diff breadth, destructive effects, and rollback availability.
func classifySourceFactEditReviewTask(row SourceFactEditReviewTask) (string, []string) {
	reasons := []string{}
	if strings.EqualFold(strings.TrimSpace(row.Action), "delete") || row.RemovedNodes > 0 || row.RemovedEdges > 0 {
		reasons = append(reasons, "destructive review required because the edit deleted a source fact or removed graph objects")
		return SourceFactReviewSeverityDestructive, reasons
	}
	if row.ChangeCount >= 8 || row.UpdatedNodes+row.UpdatedEdges >= 5 || row.AddedNodes+row.AddedEdges >= 6 {
		reasons = append(reasons, fmt.Sprintf("high-impact review required because the bounded graph diff contains %d changed objects", row.ChangeCount))
		return SourceFactReviewSeverityHigh, reasons
	}
	if row.ChangeCount <= 2 && row.RollbackAvailable && strings.EqualFold(strings.TrimSpace(row.Action), "edit") {
		reasons = append(reasons, "low-risk review because the graph impact is small and has an automatic scalar rollback plan")
		return SourceFactReviewSeverityLow, reasons
	}
	if !row.RollbackAvailable {
		reasons = append(reasons, "manual review required because automatic rollback is unavailable")
	}
	if row.ChangeCount == 0 {
		reasons = append(reasons, "manual review recommended because the source-fact edit did not change the bounded graph diff")
	} else {
		reasons = append(reasons, "manual review recommended because the graph impact is broader than the low-risk batch threshold")
	}
	return SourceFactReviewSeverityModerate, reasons
}

// normalizeSourceFactEditReviewDashboardRequest trims operator input, bounds result sizes, and normalizes known status and severity values.
func normalizeSourceFactEditReviewDashboardRequest(request SourceFactEditReviewDashboardRequest) SourceFactEditReviewDashboardRequest {
	if strings.TrimSpace(request.Status) != "" {
		request.Status = normalizeSourceFactImpactStatus(request.Status)
	}
	request.Severity = normalizeSourceFactReviewSeverity(request.Severity)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.TaskIDs = normalizeReviewTaskIDs(request.TaskIDs)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	return request
}

// normalizeSourceFactReviewSeverity converts free-form severity input into a known dashboard severity or an empty wildcard.
func normalizeSourceFactReviewSeverity(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case SourceFactReviewSeverityLow:
		return SourceFactReviewSeverityLow
	case SourceFactReviewSeverityModerate:
		return SourceFactReviewSeverityModerate
	case SourceFactReviewSeverityHigh:
		return SourceFactReviewSeverityHigh
	case SourceFactReviewSeverityDestructive:
		return SourceFactReviewSeverityDestructive
	default:
		return ""
	}
}

// normalizeReviewTaskIDs trims, deduplicates, and sorts task identifiers used by batch dashboard operations.
func normalizeReviewTaskIDs(ids []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	sort.Strings(result)
	return result
}

// sourceFactReviewMatches reports whether one dashboard row satisfies the active status, severity, record, and fact-path filters.
func sourceFactReviewMatches(row SourceFactEditReviewTask, request SourceFactEditReviewDashboardRequest) bool {
	if request.Status != "" && row.Status != request.Status {
		return false
	}
	if request.Severity != "" && row.Severity != request.Severity {
		return false
	}
	if request.RecordID != "" && row.RecordID != request.RecordID {
		return false
	}
	if request.FactPath != "" && row.FactPath != request.FactPath {
		return false
	}
	return true
}

// sortSourceFactReviewRows orders dashboard rows so pending destructive and high-impact work appears before low-risk or already-reviewed work.
func sortSourceFactReviewRows(rows []SourceFactEditReviewTask) {
	severityRank := map[string]int{SourceFactReviewSeverityDestructive: 0, SourceFactReviewSeverityHigh: 1, SourceFactReviewSeverityModerate: 2, SourceFactReviewSeverityLow: 3}
	sort.SliceStable(rows, func(left int, right int) bool {
		leftPending := rows[left].Status == SourceFactImpactStatusPendingReview
		rightPending := rows[right].Status == SourceFactImpactStatusPendingReview
		if leftPending != rightPending {
			return leftPending
		}
		if severityRank[rows[left].Severity] != severityRank[rows[right].Severity] {
			return severityRank[rows[left].Severity] < severityRank[rows[right].Severity]
		}
		if !rows[left].UpdatedAt.Equal(rows[right].UpdatedAt) {
			return rows[left].UpdatedAt.After(rows[right].UpdatedAt)
		}
		return rows[left].TaskID < rows[right].TaskID
	})
}

// sortSourceFactReviewGroups orders dashboard groups by pending workload, review severity, and deterministic key.
func sortSourceFactReviewGroups(groups []SourceFactEditReviewGroup) {
	severityRank := map[string]int{SourceFactReviewSeverityDestructive: 0, SourceFactReviewSeverityHigh: 1, SourceFactReviewSeverityModerate: 2, SourceFactReviewSeverityLow: 3}
	sort.SliceStable(groups, func(left int, right int) bool {
		if groups[left].PendingReview != groups[right].PendingReview {
			return groups[left].PendingReview > groups[right].PendingReview
		}
		if severityRank[groups[left].Severity] != severityRank[groups[right].Severity] {
			return severityRank[groups[left].Severity] < severityRank[groups[right].Severity]
		}
		if groups[left].Count != groups[right].Count {
			return groups[left].Count > groups[right].Count
		}
		return groups[left].Key < groups[right].Key
	})
}

// appendSourceFactEditReviewDashboardFindings adds concise operator guidance derived from pending, batchable, and destructive task counters.
func appendSourceFactEditReviewDashboardFindings(report *SourceFactEditReviewDashboardReport) {
	if report == nil {
		return
	}
	if report.PendingReview == 0 {
		report.Findings = append(report.Findings, "No pending source-fact graph-impact tasks are waiting for dashboard review.")
		return
	}
	if report.BatchAcceptEligible > 0 {
		report.Findings = append(report.Findings, "Low-risk pending tasks can be batch accepted only after reviewing the grouped dashboard and typing APPLY.")
	}
	if report.ManualReviewRequired > 0 {
		report.Findings = append(report.Findings, "Destructive, high-impact, rollback-unavailable, and broad-impact tasks require individual review or rollback.")
	}
	if report.DestructivePending > 0 {
		report.Findings = append(report.Findings, "Destructive source-fact edits should be manually checked against source backlinks before export or Kuzu sync.")
	}
}

// makeStringSet converts a string slice into a trimmed membership set for batch task filtering.
func makeStringSet(values []string) map[string]struct{} {
	result := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		result[value] = struct{}{}
	}
	return result
}

// sortedSetKeys returns deterministic keys from a string membership set for API responses and tests.
func sortedSetKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
