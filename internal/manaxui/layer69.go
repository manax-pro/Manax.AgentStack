package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

// SourceFactReviewEvidenceDrilldownAPIRequest describes evidence-drilldown filters and one-screen review actions.
type SourceFactReviewEvidenceDrilldownAPIRequest struct {
	// Action is accept, needs_followup, or rollback for POST requests. Empty POST action is treated as accept.
	Action string `json:"action,omitempty"`
	// Drilldown contains the typed task, graph-object, source-record, and fact-path selector.
	Drilldown knowledgegraph.SourceFactReviewDrilldownRequest `json:"drilldown,omitempty"`
	// TaskID identifies the queued source-fact edit impact task.
	TaskID string `json:"task_id,omitempty"`
	// ObjectID optionally identifies the graph object that initiated the source-fact edit.
	ObjectID string `json:"object_id,omitempty"`
	// RecordID optionally identifies the people-memory source record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally identifies the exact editable source fact.
	FactPath string `json:"fact_path,omitempty"`
	// Limit bounds drilldown sections after the action.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the local UI, CLI, importer, or review surface applying a decision.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the review decision.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for accept, follow-up, and rollback actions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for accept, follow-up, and rollback actions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewEvidenceDrilldownAPIReport combines a one-screen drilldown with optional decision results.
type SourceFactReviewEvidenceDrilldownAPIReport struct {
	// Drilldown contains the current evidence-focused task review view.
	Drilldown knowledgegraph.SourceFactReviewEvidenceDrilldownReport `json:"drilldown"`
	// UpdatedTask contains a status-updated task after accept or needs_followup decisions.
	UpdatedTask *knowledgegraph.SourceFactEditImpactTask `json:"updated_task,omitempty"`
	// RollbackEditResult contains the reverse source-fact edit result when rollback was requested.
	RollbackEditResult *people.SourceFactEditResult `json:"rollback_edit_result,omitempty"`
	// GraphRebuild contains the compact graph rebuild summary after rollback.
	GraphRebuild map[string]any `json:"graph_rebuild,omitempty"`
	// GraphImpact contains the rollback graph impact report when rollback was requested.
	GraphImpact *knowledgegraph.GraphImpactReport `json:"graph_impact,omitempty"`
}

// serveKnowledgeSourceEditReviewDrilldownAPI exposes one-screen evidence drilldown and decisions for KG review-dashboard rows.
func (h Handler) serveKnowledgeSourceEditReviewDrilldownAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		h.serveKnowledgeSourceEditReviewDrilldownList(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewDrilldownAction(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewDrilldownList returns one dashboard row with source fact, evidence, history, and graph impact.
func (h Handler) serveKnowledgeSourceEditReviewDrilldownList(writer http.ResponseWriter, request *http.Request) {
	drilldownRequest := sourceFactReviewDrilldownRequestFromQuery(request)
	report, err := h.buildSourceFactReviewEvidenceDrilldown(drilldownRequest)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if !report.TaskFound {
		status = http.StatusNotFound
	}
	h.emit(request, "knowledge_source_fact_review_drilldown", status, "task_found="+strconv.FormatBool(report.TaskFound)+" task_id="+drilldownRequest.TaskID)
	writeJSON(writer, status, map[string]any{"source_fact_review_drilldown": SourceFactReviewEvidenceDrilldownAPIReport{Drilldown: report}})
}

// serveKnowledgeSourceEditReviewDrilldownAction applies one confirmed evidence-drilldown decision and returns a refreshed drilldown.
func (h Handler) serveKnowledgeSourceEditReviewDrilldownAction(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewEvidenceDrilldownAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_drilldown_json"})
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action == "" {
		action = "accept"
	}
	switch action {
	case "accept":
		h.serveKnowledgeSourceEditReviewDrilldownStatus(writer, request, body, knowledgegraph.SourceFactImpactStatusAccepted)
	case "needs_followup", "follow_up", "followup":
		h.serveKnowledgeSourceEditReviewDrilldownStatus(writer, request, body, knowledgegraph.SourceFactImpactStatusNeedsFollowup)
	case "rollback":
		h.serveKnowledgeSourceEditReviewDrilldownRollback(writer, request, body)
	default:
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_source_fact_review_drilldown_action"})
	}
}

// serveKnowledgeSourceEditReviewDrilldownStatus marks one task accepted or needs_followup after explicit APPLY confirmation.
func (h Handler) serveKnowledgeSourceEditReviewDrilldownStatus(writer http.ResponseWriter, request *http.Request, body SourceFactReviewEvidenceDrilldownAPIRequest, status string) {
	drilldownRequest := sourceFactReviewDrilldownRequestFromBody(body)
	update := knowledgegraph.SourceFactEditImpactStatusUpdate{
		TaskID:             drilldownRequest.TaskID,
		Status:             status,
		Actor:              nonEmptyQueueString(body.Actor, "manax_webui_kg_source_fact_review_drilldown"),
		Note:               body.Note,
		Confirmed:          body.Confirmed,
		ConfirmationPhrase: body.ConfirmationPhrase,
	}
	updated, err := h.graphStore.UpdateSourceFactEditImpactTaskStatus(update)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	drilldownRequest.TaskID = updated.ID
	report, err := h.buildSourceFactReviewEvidenceDrilldown(drilldownRequest)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error(), "updated_task": updated})
		return
	}
	h.emit(request, "knowledge_source_fact_review_drilldown_status", http.StatusOK, "task_id="+updated.ID+" status="+updated.Status)
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_drilldown": SourceFactReviewEvidenceDrilldownAPIReport{Drilldown: report, UpdatedTask: &updated}})
}

// serveKnowledgeSourceEditReviewDrilldownRollback rolls back one task through a reverse source-fact edit and returns refreshed evidence.
func (h Handler) serveKnowledgeSourceEditReviewDrilldownRollback(writer http.ResponseWriter, request *http.Request, body SourceFactReviewEvidenceDrilldownAPIRequest) {
	drilldownRequest := sourceFactReviewDrilldownRequestFromBody(body)
	if strings.TrimSpace(drilldownRequest.TaskID) == "" {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "task_id_required"})
		return
	}
	if !body.Confirmed || strings.TrimSpace(body.ConfirmationPhrase) != knowledgegraph.SourceFactImpactReviewConfirmationPhrase {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": "rollback_requires_explicit_apply_confirmation"})
		return
	}
	task, err := h.graphStore.FindSourceFactEditImpactTask(drilldownRequest.TaskID)
	if err != nil {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": err.Error()})
		return
	}
	if !task.Rollback.Available {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": "rollback_unavailable", "reason": task.Rollback.Reason})
		return
	}
	beforeGraph, graphErr := h.graphStore.Snapshot()
	if graphErr != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": graphErr.Error()})
		return
	}
	rollbackEdit := task.Rollback.Edit
	rollbackEdit.ObjectID = task.ObjectID
	rollbackEdit.Actor = nonEmptyQueueString(body.Actor, rollbackEdit.Actor)
	rollbackEdit.Note = nonEmptyQueueString(body.Note, rollbackEdit.Note)
	rollbackEdit.Confirmed = true
	rollbackEdit.ConfirmationPhrase = people.SourceFactEditConfirmationPhrase
	result, editErr := h.peopleStore.ApplySourceFactEdit(rollbackEdit)
	if editErr != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": editErr.Error(), "rollback_edit_result": result})
		return
	}
	rebuild := h.rebuildGraphFromPeople()
	afterGraph, graphErr := h.graphStore.Snapshot()
	if graphErr != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": graphErr.Error(), "rollback_edit_result": result, "graph_rebuild": rebuild})
		return
	}
	impact := knowledgegraph.BuildGraphImpactReport(beforeGraph, afterGraph, task.ObjectID, normalizedImpactQueueLimit(drilldownRequest.Limit))
	updated, statusErr := h.graphStore.UpdateSourceFactEditImpactTaskStatus(knowledgegraph.SourceFactEditImpactStatusUpdate{TaskID: task.ID, Status: knowledgegraph.SourceFactImpactStatusReverted, Actor: nonEmptyQueueString(body.Actor, "manax_webui_kg_source_fact_review_drilldown"), Note: nonEmptyQueueString(body.Note, "rollback applied from evidence drilldown"), Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactImpactReviewConfirmationPhrase})
	if statusErr != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": statusErr.Error(), "rollback_edit_result": result, "graph_rebuild": rebuild, "graph_impact": impact})
		return
	}
	drilldownRequest.TaskID = updated.ID
	report, reportErr := h.buildSourceFactReviewEvidenceDrilldown(drilldownRequest)
	if reportErr != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": reportErr.Error(), "rollback_edit_result": result, "graph_rebuild": rebuild, "graph_impact": impact})
		return
	}
	h.emit(request, "knowledge_source_fact_review_drilldown_rollback", http.StatusOK, "task_id="+task.ID+" changed="+strconv.FormatBool(result.Changed))
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_drilldown": SourceFactReviewEvidenceDrilldownAPIReport{Drilldown: report, UpdatedTask: &updated, RollbackEditResult: &result, GraphRebuild: rebuild, GraphImpact: &impact}})
}

func (h Handler) buildSourceFactReviewEvidenceDrilldown(request knowledgegraph.SourceFactReviewDrilldownRequest) (knowledgegraph.SourceFactReviewEvidenceDrilldownReport, error) {
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		return knowledgegraph.SourceFactReviewEvidenceDrilldownReport{}, err
	}
	return h.graphStore.SourceFactReviewEvidenceDrilldown(peopleWorkspace, request)
}

func sourceFactReviewDrilldownRequestFromQuery(request *http.Request) knowledgegraph.SourceFactReviewDrilldownRequest {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	return knowledgegraph.SourceFactReviewDrilldownRequest{
		TaskID:   request.URL.Query().Get("task_id"),
		ObjectID: request.URL.Query().Get("object_id"),
		RecordID: request.URL.Query().Get("record_id"),
		FactPath: request.URL.Query().Get("fact_path"),
		Limit:    limit,
	}
}

func sourceFactReviewDrilldownRequestFromBody(body SourceFactReviewEvidenceDrilldownAPIRequest) knowledgegraph.SourceFactReviewDrilldownRequest {
	drilldownRequest := body.Drilldown
	if drilldownRequest.TaskID == "" {
		drilldownRequest.TaskID = body.TaskID
	}
	if drilldownRequest.ObjectID == "" {
		drilldownRequest.ObjectID = body.ObjectID
	}
	if drilldownRequest.RecordID == "" {
		drilldownRequest.RecordID = body.RecordID
	}
	if drilldownRequest.FactPath == "" {
		drilldownRequest.FactPath = body.FactPath
	}
	if drilldownRequest.Limit == 0 {
		drilldownRequest.Limit = body.Limit
	}
	return drilldownRequest
}
