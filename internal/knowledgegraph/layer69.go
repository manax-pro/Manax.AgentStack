package knowledgegraph

import (
	"errors"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

// SourceFactReviewDrilldownRequest selects one source-fact edit review task for evidence-focused inspection.
type SourceFactReviewDrilldownRequest struct {
	// TaskID identifies a queued source-fact edit impact task. It is the preferred drilldown selector.
	TaskID string `json:"task_id,omitempty"`
	// ObjectID optionally selects the graph node or edge that initiated the source-fact edit.
	ObjectID string `json:"object_id,omitempty"`
	// RecordID optionally restricts fallback lookup to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts fallback lookup to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// Limit bounds evidence, review-history, backlinks, and graph-impact sections for Web UI latency.
	Limit int `json:"limit,omitempty"`
}

// SourceFactReviewEvidenceDrilldownReport combines one review-dashboard row with exact provenance and one-screen decisions.
type SourceFactReviewEvidenceDrilldownReport struct {
	// GeneratedAt is the UTC time when the drilldown report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized selector used to build this drilldown.
	Query SourceFactReviewDrilldownRequest `json:"query"`
	// TaskFound reports whether a matching source-fact edit impact task was resolved.
	TaskFound bool `json:"task_found"`
	// Task contains the persisted queue task when a task was found.
	Task *SourceFactEditImpactTask `json:"task,omitempty"`
	// DashboardRow contains the same severity-classified row shown in the review dashboard.
	DashboardRow *SourceFactEditReviewTask `json:"dashboard_row,omitempty"`
	// SourceRecord contains the current people-memory record and exact source fact behind the task.
	SourceRecord *SourceFactReviewSourceRecord `json:"source_record,omitempty"`
	// SourceBacklinks traces the graph object back to people-memory facts when an object identifier is available.
	SourceBacklinks *SourceFactBacklinkReport `json:"source_backlinks,omitempty"`
	// GraphImpact contains the before/after graph impact captured when the task was queued.
	GraphImpact *GraphImpactReport `json:"graph_impact,omitempty"`
	// DecisionPanel describes allowed one-screen review actions and why they are or are not available.
	DecisionPanel SourceFactReviewDecisionPanel `json:"decision_panel"`
	// Findings contains deterministic warnings and hints for manual review.
	Findings []string `json:"findings,omitempty"`
	// Checklist gives a stable operator workflow for reviewing this task without switching UI sections.
	Checklist []string `json:"checklist"`
}

// SourceFactReviewSourceRecord gives the drilldown page enough people-memory context for an evidence decision.
type SourceFactReviewSourceRecord struct {
	// RecordID identifies the current people-memory record.
	RecordID string `json:"record_id"`
	// DisplayName is the current record label.
	DisplayName string `json:"display_name"`
	// EntityKind is the normalized people-memory entity kind.
	EntityKind string `json:"entity_kind"`
	// VerificationStatus is the current people-memory record review state.
	VerificationStatus string `json:"verification_status"`
	// Source identifies the extractor, importer, or manual workflow that created the record.
	Source string `json:"source,omitempty"`
	// Confidence is the bounded record-level confidence score.
	Confidence float64 `json:"confidence"`
	// CurrentFact is the fact value currently stored at the task fact path.
	CurrentFact people.SourceFactValue `json:"current_fact"`
	// BeforeFact is the fact value before the queued edit.
	BeforeFact people.SourceFactValue `json:"before_fact"`
	// AfterFact is the fact value after the queued edit.
	AfterFact people.SourceFactValue `json:"after_fact"`
	// Evidence contains bounded source snippets retained on the people-memory record.
	Evidence []people.EvidenceItem `json:"evidence,omitempty"`
	// VerificationHistory contains bounded review events retained on the people-memory record.
	VerificationHistory []people.VerificationEvent `json:"verification_history,omitempty"`
	// EditEndpoint is the API endpoint that can modify the source fact through the handoff editor.
	EditEndpoint string `json:"edit_endpoint"`
}

// SourceFactReviewDecisionPanel describes one-screen task decisions for the Web UI.
type SourceFactReviewDecisionPanel struct {
	// CanAccept reports whether the task can be marked accepted from this drilldown.
	CanAccept bool `json:"can_accept"`
	// CanMarkNeedsFollowup reports whether the task can be marked needs_followup from this drilldown.
	CanMarkNeedsFollowup bool `json:"can_mark_needs_followup"`
	// CanRollback reports whether a reverse source-fact edit can be attempted from this drilldown.
	CanRollback bool `json:"can_rollback"`
	// RequiresManualReview reports whether deterministic rules block low-risk batch acceptance.
	RequiresManualReview bool `json:"requires_manual_review"`
	// RecommendedAction is accept, needs_followup, rollback, or inspect_evidence.
	RecommendedAction string `json:"recommended_action"`
	// ConfirmationPhrase is the required explicit phrase for accept, follow-up, and rollback write actions.
	ConfirmationPhrase string `json:"confirmation_phrase"`
	// Reasons explains the availability and recommendation fields in operator-visible terms.
	Reasons []string `json:"reasons,omitempty"`
}

// SourceFactReviewEvidenceDrilldown returns a one-task evidence drilldown over the current graph and people workspaces.
func (s *Store) SourceFactReviewEvidenceDrilldown(source people.Workspace, request SourceFactReviewDrilldownRequest) (SourceFactReviewEvidenceDrilldownReport, error) {
	if s == nil {
		return SourceFactReviewEvidenceDrilldownReport{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactReviewEvidenceDrilldownReport{}, err
	}
	return BuildSourceFactReviewEvidenceDrilldown(workspace, source, request), nil
}

// BuildSourceFactReviewEvidenceDrilldown builds a dashboard-row drilldown without mutating graph or people stores.
func BuildSourceFactReviewEvidenceDrilldown(graph Workspace, source people.Workspace, request SourceFactReviewDrilldownRequest) SourceFactReviewEvidenceDrilldownReport {
	graph.ensure()
	request = normalizeSourceFactReviewDrilldownRequest(request)
	report := SourceFactReviewEvidenceDrilldownReport{
		GeneratedAt: time.Now().UTC(),
		Query:       request,
		Checklist: []string{
			"Compare the exact source fact before and after values before accepting high-impact graph changes.",
			"Inspect evidence snippets and verification history before deleting, rolling back, or marking a task accepted.",
			"Use needs_followup when the source fact appears plausible but the graph impact is broader than expected.",
			"Use rollback only when the current fact still matches the queued after value or the rollback API confirms the reverse edit.",
		},
	}
	task, found := findSourceFactReviewDrilldownTask(graph.SourceFactEditImpactTasks, request)
	if found {
		task = normalizeSourceFactEditImpactTask(task)
		row := BuildSourceFactEditReviewTask(task)
		report.TaskFound = true
		report.Task = &task
		report.DashboardRow = &row
		report.GraphImpact = &task.GraphImpact
		if request.ObjectID == "" {
			request.ObjectID = task.ObjectID
			report.Query.ObjectID = task.ObjectID
		}
		if request.RecordID == "" {
			request.RecordID = task.RecordID
			report.Query.RecordID = task.RecordID
		}
		if request.FactPath == "" {
			request.FactPath = task.FactPath
			report.Query.FactPath = task.FactPath
		}
		report.DecisionPanel = buildSourceFactReviewDecisionPanel(row)
	} else {
		report.DecisionPanel = SourceFactReviewDecisionPanel{ConfirmationPhrase: SourceFactImpactReviewConfirmationPhrase, RecommendedAction: "inspect_evidence", Reasons: []string{"No source-fact edit impact task matched the drilldown selector."}}
		report.Findings = append(report.Findings, "No queued source-fact edit impact task matched the requested task_id, record_id, fact_path, or object_id.")
	}
	if record, ok := peopleRecordsByID(source)[request.RecordID]; ok && request.FactPath != "" {
		report.SourceRecord = buildSourceFactReviewSourceRecord(record, request.FactPath, task, request.Limit)
	} else if request.RecordID != "" {
		report.Findings = append(report.Findings, "The task source record is no longer present in people memory; inspect deleted/imported records before accepting the graph impact.")
	}
	if request.ObjectID != "" {
		backlinks := BuildSourceFactBacklinkReport(graph, source, SourceFactBacklinkQuery{ObjectID: request.ObjectID, Limit: request.Limit})
		report.SourceBacklinks = &backlinks
		if backlinks.ReturnedGraphObjects == 0 {
			report.Findings = append(report.Findings, "The task graph object no longer exists in the current effective graph; this may be expected after rebuild or rollback.")
		}
	}
	appendSourceFactReviewDrilldownFindings(&report)
	return report
}

func normalizeSourceFactReviewDrilldownRequest(request SourceFactReviewDrilldownRequest) SourceFactReviewDrilldownRequest {
	request.TaskID = strings.TrimSpace(request.TaskID)
	request.ObjectID = strings.TrimSpace(request.ObjectID)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	return request
}

func findSourceFactReviewDrilldownTask(tasks []SourceFactEditImpactTask, request SourceFactReviewDrilldownRequest) (SourceFactEditImpactTask, bool) {
	normalized := normalizeSourceFactEditImpactTasks(tasks)
	sortSourceFactImpactTasksForDrilldown(normalized)
	for _, task := range normalized {
		if request.TaskID != "" && task.ID != request.TaskID {
			continue
		}
		if request.RecordID != "" && task.RecordID != request.RecordID {
			continue
		}
		if request.FactPath != "" && task.FactPath != request.FactPath {
			continue
		}
		if request.ObjectID != "" && task.ObjectID != request.ObjectID {
			continue
		}
		return task, true
	}
	return SourceFactEditImpactTask{}, false
}

func sortSourceFactImpactTasksForDrilldown(tasks []SourceFactEditImpactTask) {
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
}

func buildSourceFactReviewSourceRecord(record people.PersonRecord, factPath string, task SourceFactEditImpactTask, limit int) *SourceFactReviewSourceRecord {
	record = people.NormalizeRecord(record)
	current, err := people.ReadSourceFactValue(record, factPath)
	if err != nil {
		current = people.SourceFactValue{FactPath: factPath, FactKind: "unknown", DisplayText: err.Error(), Present: false}
	}
	return &SourceFactReviewSourceRecord{
		RecordID:            record.ID,
		DisplayName:         record.DisplayName,
		EntityKind:          record.EntityKind,
		VerificationStatus:  record.VerificationStatus,
		Source:              record.Source,
		Confidence:          record.Confidence,
		CurrentFact:         current,
		BeforeFact:          task.BeforeFact,
		AfterFact:           task.AfterFact,
		Evidence:            boundedSourceFactEvidence(record.Evidence, limit),
		VerificationHistory: boundedSourceFactVerificationHistory(record.VerificationHistory, limit),
		EditEndpoint:        "/manax/api/knowledge/source-edit-handoff",
	}
}

func boundedSourceFactEvidence(items []people.EvidenceItem, limit int) []people.EvidenceItem {
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	items = append([]people.EvidenceItem(nil), items...)
	sort.SliceStable(items, func(left int, right int) bool {
		if !items[left].Timestamp.Equal(items[right].Timestamp) {
			return items[left].Timestamp.After(items[right].Timestamp)
		}
		if items[left].Source != items[right].Source {
			return items[left].Source < items[right].Source
		}
		return items[left].TextPreview < items[right].TextPreview
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func boundedSourceFactVerificationHistory(items []people.VerificationEvent, limit int) []people.VerificationEvent {
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	items = append([]people.VerificationEvent(nil), items...)
	sort.SliceStable(items, func(left int, right int) bool {
		if !items[left].Timestamp.Equal(items[right].Timestamp) {
			return items[left].Timestamp.After(items[right].Timestamp)
		}
		if items[left].Status != items[right].Status {
			return items[left].Status < items[right].Status
		}
		return items[left].Actor < items[right].Actor
	})
	if len(items) > limit {
		items = items[:limit]
	}
	return items
}

func buildSourceFactReviewDecisionPanel(row SourceFactEditReviewTask) SourceFactReviewDecisionPanel {
	panel := SourceFactReviewDecisionPanel{ConfirmationPhrase: SourceFactImpactReviewConfirmationPhrase, RequiresManualReview: row.ManualReviewRequired, Reasons: append([]string(nil), row.ReviewReasons...)}
	if row.Status != SourceFactImpactStatusPendingReview {
		panel.RecommendedAction = "inspect_evidence"
		panel.Reasons = append(panel.Reasons, "task is already reviewed; only evidence inspection is recommended")
		return panel
	}
	panel.CanAccept = true
	panel.CanMarkNeedsFollowup = true
	panel.CanRollback = row.RollbackAvailable
	switch row.Severity {
	case SourceFactReviewSeverityLow:
		panel.RecommendedAction = "accept"
	case SourceFactReviewSeverityDestructive:
		if row.RollbackAvailable {
			panel.RecommendedAction = "rollback"
		} else {
			panel.RecommendedAction = "needs_followup"
		}
		panel.Reasons = append(panel.Reasons, "destructive impact should not be accepted until evidence and before/after graph changes are checked")
	case SourceFactReviewSeverityHigh:
		panel.RecommendedAction = "needs_followup"
		panel.Reasons = append(panel.Reasons, "high-impact edits should be manually reviewed from the evidence drilldown before acceptance")
	default:
		panel.RecommendedAction = "inspect_evidence"
	}
	if !row.RollbackAvailable {
		panel.Reasons = append(panel.Reasons, "automatic rollback is unavailable; use the People editor if the source record must be reconstructed")
	}
	return panel
}

func appendSourceFactReviewDrilldownFindings(report *SourceFactReviewEvidenceDrilldownReport) {
	if report == nil {
		return
	}
	if report.TaskFound && report.SourceRecord == nil {
		report.Findings = append(report.Findings, "The queued task exists but its source record or fact path cannot be resolved in the current people workspace.")
	}
	if report.DashboardRow != nil && report.DashboardRow.ManualReviewRequired {
		report.Findings = append(report.Findings, "This task requires individual review; use this drilldown to inspect evidence and graph impact before status changes.")
	}
	if report.SourceRecord != nil && len(report.SourceRecord.Evidence) == 0 {
		report.Findings = append(report.Findings, "The source record has no retained evidence snippets; prefer needs_followup over accept for high-impact edits.")
	}
	if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, "The drilldown resolved the review task, exact source fact, evidence section, and graph-impact section.")
	}
}
