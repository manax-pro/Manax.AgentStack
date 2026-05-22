package knowledgegraph

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

const (
	// SourceFactImpactStatusPendingReview marks a persisted source-fact edit whose graph impact still needs operator review.
	SourceFactImpactStatusPendingReview = "pending_review"
	// SourceFactImpactStatusAccepted marks a reviewed source-fact edit whose graph impact was accepted.
	SourceFactImpactStatusAccepted = "accepted"
	// SourceFactImpactStatusReverted marks a source-fact edit that was rolled back by a reverse handoff edit.
	SourceFactImpactStatusReverted = "reverted"
	// SourceFactImpactStatusNeedsFollowup marks a source-fact edit whose impact requires more manual work before acceptance.
	SourceFactImpactStatusNeedsFollowup = "needs_followup"

	// SourceFactImpactReviewConfirmationPhrase is the explicit operator phrase required for queue status changes.
	SourceFactImpactReviewConfirmationPhrase = "APPLY"
)

// SourceFactEditImpactTask stores one reviewable source-fact edit together with its graph impact.
type SourceFactEditImpactTask struct {
	// ID is a stable local queue identifier derived from edit provenance and the persisted timestamp.
	ID string `json:"id"`
	// Status is pending_review, accepted, reverted, or needs_followup.
	Status string `json:"status"`
	// CreatedAt is the UTC time when the task was first queued.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the task or its review status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// RecordID identifies the people-memory record changed by the source-fact handoff.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact edited people-memory fact path.
	FactPath string `json:"fact_path"`
	// ObjectID identifies the graph object that initiated the edit, when known.
	ObjectID string `json:"object_id,omitempty"`
	// Action is the source-fact handoff action that created the task.
	Action string `json:"action"`
	// Actor identifies the UI, CLI, importer, or operator context that applied the edit.
	Actor string `json:"actor,omitempty"`
	// Note stores the bounded human explanation supplied during the source-fact edit.
	Note string `json:"note,omitempty"`
	// BeforeFact stores the source-fact value before the edit.
	BeforeFact people.SourceFactValue `json:"before_fact"`
	// AfterFact stores the source-fact value after the edit.
	AfterFact people.SourceFactValue `json:"after_fact"`
	// EditFindings stores deterministic validation and persistence findings from the original handoff.
	EditFindings []people.SourceFactEditFinding `json:"edit_findings,omitempty"`
	// GraphImpact stores the bounded before/after graph diff generated immediately after rebuild.
	GraphImpact GraphImpactReport `json:"graph_impact"`
	// Rollback stores the reverse source-fact edit that can restore the previous scalar value when safe.
	Rollback SourceFactEditRollbackPlan `json:"rollback"`
	// ReviewActor identifies the operator or subsystem that last changed the queue status.
	ReviewActor string `json:"review_actor,omitempty"`
	// ReviewNote stores a bounded explanation for the latest queue status transition.
	ReviewNote string `json:"review_note,omitempty"`
	// ReviewHistory stores chronological status transitions for queue audit.
	ReviewHistory []SourceFactEditImpactReviewEvent `json:"review_history,omitempty"`
}

// SourceFactEditRollbackPlan describes whether the task can be reverted by a reverse source-fact handoff edit.
type SourceFactEditRollbackPlan struct {
	// Available reports whether a reverse edit can be attempted without reconstructing a full people record.
	Available bool `json:"available"`
	// Reason explains why rollback is unavailable or how the reverse edit should be interpreted.
	Reason string `json:"reason,omitempty"`
	// Edit contains the reverse source-fact edit template. The caller must still set confirmation fields before applying.
	Edit people.SourceFactEditRequest `json:"edit,omitempty"`
}

// SourceFactEditImpactReviewEvent records one status change for an impact-queue task.
type SourceFactEditImpactReviewEvent struct {
	// Timestamp is the UTC time when the status change was recorded.
	Timestamp time.Time `json:"timestamp"`
	// Status is the task status after the change.
	Status string `json:"status"`
	// Actor identifies the UI, CLI, importer, or operator context that changed the status.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the status change.
	Note string `json:"note,omitempty"`
}

// SourceFactEditImpactQueueReport summarizes the review queue for the Knowledge Graph UI.
type SourceFactEditImpactQueueReport struct {
	// GeneratedAt is the UTC time when the queue report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalTasks is the total number of source-fact edit impact tasks in the workspace.
	TotalTasks int `json:"total_tasks"`
	// ReturnedTasks is the number of tasks included in the bounded response.
	ReturnedTasks int `json:"returned_tasks"`
	// PendingReview counts tasks waiting for explicit operator review.
	PendingReview int `json:"pending_review"`
	// ByStatus counts queue tasks by normalized status.
	ByStatus map[string]int `json:"by_status"`
	// ByFactPath counts queue tasks by edited source-fact path.
	ByFactPath map[string]int `json:"by_fact_path"`
	// RollbackAvailable counts tasks with a reverse source-fact edit template.
	RollbackAvailable int `json:"rollback_available"`
	// Findings contains deterministic queue-level review warnings and hints.
	Findings []string `json:"findings,omitempty"`
	// Tasks contains bounded queue tasks ordered by review priority and recency.
	Tasks []SourceFactEditImpactTask `json:"tasks"`
}

// SourceFactEditImpactStatusUpdate describes a confirmed queue-review status transition.
type SourceFactEditImpactStatusUpdate struct {
	// TaskID identifies the queued source-fact edit impact task.
	TaskID string `json:"task_id"`
	// Status is accepted, reverted, or needs_followup.
	Status string `json:"status"`
	// Actor identifies the UI, CLI, importer, or operator context changing the status.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the status transition.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for queue state changes.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for queue state changes.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// RecordSourceFactEditImpactTask appends one pending review task for a persisted source-fact edit.
func (s *Store) RecordSourceFactEditImpactTask(edit people.SourceFactEditResult, impact GraphImpactReport, objectID string, actor string, note string) (SourceFactEditImpactTask, error) {
	if s == nil {
		return SourceFactEditImpactTask{}, errors.New("knowledge graph store is disabled")
	}
	if !edit.Changed {
		return SourceFactEditImpactTask{}, errors.New("source-fact edit did not change the workspace")
	}
	now := time.Now().UTC()
	task := NewSourceFactEditImpactTask(edit, impact, objectID, actor, note, now)
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditImpactTask{}, err
	}
	workspace.SourceFactEditImpactTasks = append(workspace.SourceFactEditImpactTasks, task)
	workspace.SourceFactEditImpactTasks = normalizeSourceFactEditImpactTasks(workspace.SourceFactEditImpactTasks)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return SourceFactEditImpactTask{}, err
	}
	return task, nil
}

// NewSourceFactEditImpactTask builds a normalized pending review task without mutating a Store.
func NewSourceFactEditImpactTask(edit people.SourceFactEditResult, impact GraphImpactReport, objectID string, actor string, note string, now time.Time) SourceFactEditImpactTask {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	task := SourceFactEditImpactTask{
		Status:       SourceFactImpactStatusPendingReview,
		CreatedAt:    now,
		UpdatedAt:    now,
		RecordID:     strings.TrimSpace(edit.RecordID),
		FactPath:     strings.TrimSpace(edit.FactPath),
		ObjectID:     boundedImpactText(objectID, 160),
		Action:       strings.TrimSpace(edit.Action),
		Actor:        boundedImpactText(actor, 80),
		Note:         boundedImpactText(note, 240),
		BeforeFact:   edit.BeforeFact,
		AfterFact:    edit.AfterFact,
		EditFindings: append([]people.SourceFactEditFinding(nil), edit.Findings...),
		GraphImpact:  impact,
		ReviewHistory: []SourceFactEditImpactReviewEvent{{
			Timestamp: now,
			Status:    SourceFactImpactStatusPendingReview,
			Actor:     boundedImpactText(actor, 80),
			Note:      boundedImpactText(nonEmptyImpactText(note, "source-fact edit queued for graph-impact review"), 240),
		}},
	}
	if edit.BeforeFact.FactPath != "" {
		task.FactPath = edit.BeforeFact.FactPath
	}
	if edit.AfterFact.FactPath != "" {
		task.FactPath = edit.AfterFact.FactPath
	}
	if edit.BeforeRecord.ID != "" {
		task.RecordID = edit.BeforeRecord.ID
	}
	if edit.AfterRecord.ID != "" {
		task.RecordID = edit.AfterRecord.ID
	}
	if edit.Action != "" {
		task.Action = edit.Action
	}
	if task.ObjectID == "" {
		task.ObjectID = boundedImpactText(edit.BeforeFact.FactPath, 160)
	}
	task.Rollback = buildSourceFactRollbackPlan(edit)
	task.ID = sourceFactImpactTaskID(task)
	return normalizeSourceFactEditImpactTask(task)
}

// SourceFactEditImpactQueue returns a bounded, review-prioritized task report.
func (s *Store) SourceFactEditImpactQueue(limit int) (SourceFactEditImpactQueueReport, error) {
	if s == nil {
		return SourceFactEditImpactQueueReport{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditImpactQueueReport{}, err
	}
	return BuildSourceFactEditImpactQueueReport(workspace, limit), nil
}

// BuildSourceFactEditImpactQueueReport summarizes queued source-fact edit impacts.
func BuildSourceFactEditImpactQueueReport(workspace Workspace, limit int) SourceFactEditImpactQueueReport {
	workspace.ensure()
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	tasks := normalizeSourceFactEditImpactTasks(workspace.SourceFactEditImpactTasks)
	report := SourceFactEditImpactQueueReport{GeneratedAt: time.Now().UTC(), TotalTasks: len(tasks), ByStatus: map[string]int{}, ByFactPath: map[string]int{}, Tasks: []SourceFactEditImpactTask{}}
	for _, task := range tasks {
		report.ByStatus[task.Status]++
		report.ByFactPath[task.FactPath]++
		if task.Status == SourceFactImpactStatusPendingReview {
			report.PendingReview++
		}
		if task.Rollback.Available {
			report.RollbackAvailable++
		}
	}
	sort.SliceStable(tasks, func(left int, right int) bool {
		leftPending := tasks[left].Status == SourceFactImpactStatusPendingReview
		rightPending := tasks[right].Status == SourceFactImpactStatusPendingReview
		if leftPending != rightPending {
			return leftPending
		}
		if !tasks[left].UpdatedAt.Equal(tasks[right].UpdatedAt) {
			return tasks[left].UpdatedAt.After(tasks[right].UpdatedAt)
		}
		return tasks[left].ID < tasks[right].ID
	})
	if len(tasks) > limit {
		tasks = tasks[:limit]
	}
	report.ReturnedTasks = len(tasks)
	report.Tasks = tasks
	appendSourceFactImpactQueueFindings(&report)
	return report
}

// UpdateSourceFactEditImpactTaskStatus applies a confirmed review status to one queue task.
func (s *Store) UpdateSourceFactEditImpactTaskStatus(update SourceFactEditImpactStatusUpdate) (SourceFactEditImpactTask, error) {
	if s == nil {
		return SourceFactEditImpactTask{}, errors.New("knowledge graph store is disabled")
	}
	update = normalizeSourceFactEditImpactStatusUpdate(update)
	if update.TaskID == "" {
		return SourceFactEditImpactTask{}, errors.New("task_id is required")
	}
	if !validSourceFactImpactStatus(update.Status) || update.Status == SourceFactImpactStatusPendingReview {
		return SourceFactEditImpactTask{}, errors.New("unsupported source-fact impact task status")
	}
	if !update.Confirmed || update.ConfirmationPhrase != SourceFactImpactReviewConfirmationPhrase {
		return SourceFactEditImpactTask{}, errors.New("source-fact impact status changes require confirmed=true and confirmation_phrase=APPLY")
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditImpactTask{}, err
	}
	for index := range workspace.SourceFactEditImpactTasks {
		if workspace.SourceFactEditImpactTasks[index].ID != update.TaskID {
			continue
		}
		workspace.SourceFactEditImpactTasks[index].Status = update.Status
		workspace.SourceFactEditImpactTasks[index].UpdatedAt = now
		workspace.SourceFactEditImpactTasks[index].ReviewActor = update.Actor
		workspace.SourceFactEditImpactTasks[index].ReviewNote = update.Note
		workspace.SourceFactEditImpactTasks[index].ReviewHistory = append(workspace.SourceFactEditImpactTasks[index].ReviewHistory, SourceFactEditImpactReviewEvent{Timestamp: now, Status: update.Status, Actor: update.Actor, Note: update.Note})
		workspace.SourceFactEditImpactTasks = normalizeSourceFactEditImpactTasks(workspace.SourceFactEditImpactTasks)
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return SourceFactEditImpactTask{}, err
		}
		for _, task := range workspace.SourceFactEditImpactTasks {
			if task.ID == update.TaskID {
				return task, nil
			}
		}
	}
	return SourceFactEditImpactTask{}, fmt.Errorf("source-fact impact task %q not found", update.TaskID)
}

// FindSourceFactEditImpactTask returns one queue task by id.
func (s *Store) FindSourceFactEditImpactTask(taskID string) (SourceFactEditImpactTask, error) {
	if s == nil {
		return SourceFactEditImpactTask{}, errors.New("knowledge graph store is disabled")
	}
	taskID = strings.TrimSpace(taskID)
	if taskID == "" {
		return SourceFactEditImpactTask{}, errors.New("task_id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactEditImpactTask{}, err
	}
	for _, task := range workspace.SourceFactEditImpactTasks {
		if task.ID == taskID {
			return task, nil
		}
	}
	return SourceFactEditImpactTask{}, fmt.Errorf("source-fact impact task %q not found", taskID)
}

func buildSourceFactRollbackPlan(edit people.SourceFactEditResult) SourceFactEditRollbackPlan {
	if !edit.BeforeFact.Present {
		return SourceFactEditRollbackPlan{Available: false, Reason: "the original source fact was not present; no scalar reverse edit can restore it safely"}
	}
	if edit.Action == people.SourceFactEditActionDelete && sourceFactPathLooksIndexed(edit.FactPath) {
		return SourceFactEditRollbackPlan{Available: false, Reason: "indexed delete rollback requires full record reconstruction because insertion order may have changed"}
	}
	rollback := people.SourceFactEditRequest{
		RecordID:              edit.RecordID,
		FactPath:              edit.FactPath,
		Action:                people.SourceFactEditActionEdit,
		NewValue:              edit.BeforeFact.Value,
		ObjectID:              edit.BeforeFact.FactPath,
		ExpectedPreviousValue: edit.AfterFact.Value,
		Actor:                 "manax_webui_kg_impact_queue_rollback",
		Note:                  "rollback from KG source-fact edit impact queue",
		DryRun:                false,
	}
	return SourceFactEditRollbackPlan{Available: true, Reason: "rollback will apply a reverse source-fact edit and then rebuild the Knowledge Graph", Edit: rollback}
}

func sourceFactPathLooksIndexed(path string) bool {
	return strings.Contains(path, "[") && strings.HasSuffix(strings.TrimSpace(path), "]")
}

func normalizeSourceFactEditImpactTasks(tasks []SourceFactEditImpactTask) []SourceFactEditImpactTask {
	if tasks == nil {
		return []SourceFactEditImpactTask{}
	}
	result := make([]SourceFactEditImpactTask, 0, len(tasks))
	seen := map[string]struct{}{}
	for _, task := range tasks {
		task = normalizeSourceFactEditImpactTask(task)
		if task.ID == "" {
			continue
		}
		if _, ok := seen[task.ID]; ok {
			continue
		}
		seen[task.ID] = struct{}{}
		result = append(result, task)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if !result[left].CreatedAt.Equal(result[right].CreatedAt) {
			return result[left].CreatedAt.Before(result[right].CreatedAt)
		}
		return result[left].ID < result[right].ID
	})
	return result
}

func normalizeSourceFactEditImpactTask(task SourceFactEditImpactTask) SourceFactEditImpactTask {
	now := time.Now().UTC()
	task.Status = normalizeSourceFactImpactStatus(task.Status)
	task.RecordID = strings.TrimSpace(task.RecordID)
	task.FactPath = strings.TrimSpace(task.FactPath)
	task.ObjectID = boundedImpactText(task.ObjectID, 160)
	task.Action = strings.TrimSpace(task.Action)
	task.Actor = boundedImpactText(task.Actor, 80)
	task.Note = boundedImpactText(task.Note, 240)
	task.ReviewActor = boundedImpactText(task.ReviewActor, 80)
	task.ReviewNote = boundedImpactText(task.ReviewNote, 240)
	if task.CreatedAt.IsZero() {
		task.CreatedAt = now
	}
	if task.UpdatedAt.IsZero() {
		task.UpdatedAt = task.CreatedAt
	}
	if task.ID == "" {
		task.ID = sourceFactImpactTaskID(task)
	}
	task.Rollback.Reason = boundedImpactText(task.Rollback.Reason, 240)
	task.Rollback.Edit.RecordID = strings.TrimSpace(task.Rollback.Edit.RecordID)
	task.Rollback.Edit.FactPath = strings.TrimSpace(task.Rollback.Edit.FactPath)
	task.ReviewHistory = normalizeSourceFactImpactReviewHistory(task.ReviewHistory)
	return task
}

func normalizeSourceFactImpactReviewHistory(history []SourceFactEditImpactReviewEvent) []SourceFactEditImpactReviewEvent {
	if history == nil {
		return []SourceFactEditImpactReviewEvent{}
	}
	result := make([]SourceFactEditImpactReviewEvent, 0, len(history))
	for _, event := range history {
		event.Status = normalizeSourceFactImpactStatus(event.Status)
		event.Actor = boundedImpactText(event.Actor, 80)
		event.Note = boundedImpactText(event.Note, 240)
		if event.Timestamp.IsZero() {
			event.Timestamp = time.Now().UTC()
		}
		result = append(result, event)
	}
	return result
}

func normalizeSourceFactImpactStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case SourceFactImpactStatusAccepted:
		return SourceFactImpactStatusAccepted
	case SourceFactImpactStatusReverted:
		return SourceFactImpactStatusReverted
	case SourceFactImpactStatusNeedsFollowup:
		return SourceFactImpactStatusNeedsFollowup
	default:
		return SourceFactImpactStatusPendingReview
	}
}

func validSourceFactImpactStatus(status string) bool {
	switch normalizeSourceFactImpactStatus(status) {
	case SourceFactImpactStatusPendingReview, SourceFactImpactStatusAccepted, SourceFactImpactStatusReverted, SourceFactImpactStatusNeedsFollowup:
		return true
	default:
		return false
	}
}

func normalizeSourceFactEditImpactStatusUpdate(update SourceFactEditImpactStatusUpdate) SourceFactEditImpactStatusUpdate {
	update.TaskID = strings.TrimSpace(update.TaskID)
	update.Status = normalizeSourceFactImpactStatus(update.Status)
	update.Actor = boundedImpactText(update.Actor, 80)
	update.Note = boundedImpactText(update.Note, 240)
	update.ConfirmationPhrase = strings.TrimSpace(update.ConfirmationPhrase)
	return update
}

func sourceFactImpactTaskID(task SourceFactEditImpactTask) string {
	payload := strings.Join([]string{task.RecordID, task.FactPath, task.Action, task.BeforeFact.Value, task.AfterFact.Value, task.CreatedAt.UTC().Format(time.RFC3339Nano)}, "|")
	sum := sha256.Sum256([]byte(payload))
	return "kgsrcq_" + hex.EncodeToString(sum[:])[:24]
}

func appendSourceFactImpactQueueFindings(report *SourceFactEditImpactQueueReport) {
	if report == nil {
		return
	}
	if report.PendingReview > 0 {
		report.Findings = append(report.Findings, "Pending source-fact graph-impact tasks should be accepted, reverted, or marked needs_followup before Kuzu export or downstream automation.")
	}
	if report.TotalTasks > report.ReturnedTasks {
		report.Findings = append(report.Findings, "The response is bounded; increase the limit or filter by status before bulk review.")
	}
	if report.RollbackAvailable == 0 && report.TotalTasks > 0 {
		report.Findings = append(report.Findings, "No queued task has an automatic scalar rollback plan; use the People editor for manual reconstruction if needed.")
	}
}

func boundedImpactText(value string, limit int) string {
	value = strings.TrimSpace(strings.Join(strings.Fields(value), " "))
	if limit <= 0 || len([]rune(value)) <= limit {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:limit]))
}

func nonEmptyImpactText(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}
