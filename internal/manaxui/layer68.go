package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactEditReviewDashboardAPIRequest describes dashboard filters and batch review operations from the Knowledge Graph UI.
type SourceFactEditReviewDashboardAPIRequest struct {
	// Action is batch_accept_low_risk for POST. Empty action is treated as batch_accept_low_risk.
	Action string `json:"action,omitempty"`
	// Dashboard contains the typed dashboard filter and confirmation payload.
	Dashboard knowledgegraph.SourceFactEditReviewDashboardRequest `json:"dashboard,omitempty"`
	// Status optionally restricts dashboard rows to one queue status.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts dashboard rows to one review severity.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts dashboard rows to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts dashboard rows to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// Limit bounds returned dashboard rows and groups.
	Limit int `json:"limit,omitempty"`
	// TaskIDs optionally restricts batch acceptance to explicit low-risk task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator context running the batch action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for review history.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for batch status transitions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for dashboard batch status transitions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactEditReviewDashboardAPIReport combines the dashboard with an optional batch-accept result.
type SourceFactEditReviewDashboardAPIReport struct {
	// Dashboard contains the current grouped and severity-classified review dashboard.
	Dashboard knowledgegraph.SourceFactEditReviewDashboardReport `json:"dashboard"`
	// BatchAccept contains the batch-accept result when a POST action was requested.
	BatchAccept *knowledgegraph.SourceFactEditReviewBatchAcceptResult `json:"batch_accept,omitempty"`
}

// serveKnowledgeSourceEditReviewDashboardAPI exposes grouped KG source-fact edit review dashboard operations.
func (h Handler) serveKnowledgeSourceEditReviewDashboardAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		h.serveKnowledgeSourceEditReviewDashboardList(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewDashboardAction(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewDashboardList returns the filtered source-fact edit review dashboard for the Knowledge Graph UI.
func (h Handler) serveKnowledgeSourceEditReviewDashboardList(writer http.ResponseWriter, request *http.Request) {
	dashboardRequest := sourceFactEditReviewDashboardRequestFromQuery(request)
	report, err := h.graphStore.SourceFactEditReviewDashboard(dashboardRequest)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_source_fact_edit_review_dashboard", http.StatusOK, "tasks="+strconv.Itoa(report.TotalTasks)+" pending="+strconv.Itoa(report.PendingReview)+" batch="+strconv.Itoa(report.BatchAcceptEligible))
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_edit_review_dashboard": SourceFactEditReviewDashboardAPIReport{Dashboard: report}})
}

// serveKnowledgeSourceEditReviewDashboardAction dispatches confirmed dashboard write actions such as low-risk batch acceptance.
func (h Handler) serveKnowledgeSourceEditReviewDashboardAction(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactEditReviewDashboardAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_edit_review_dashboard_json"})
		return
	}
	action := strings.ToLower(strings.TrimSpace(body.Action))
	if action == "" {
		action = "batch_accept_low_risk"
	}
	switch action {
	case "batch_accept_low_risk":
		h.serveKnowledgeSourceEditReviewDashboardBatchAccept(writer, request, body)
	default:
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_source_fact_edit_review_dashboard_action"})
	}
}

// serveKnowledgeSourceEditReviewDashboardBatchAccept accepts only pending low-risk reversible tasks that pass the dashboard safety classifier.
func (h Handler) serveKnowledgeSourceEditReviewDashboardBatchAccept(writer http.ResponseWriter, request *http.Request, body SourceFactEditReviewDashboardAPIRequest) {
	dashboardRequest := sourceFactEditReviewDashboardRequestFromBody(body)
	result, err := h.graphStore.BatchAcceptLowRiskSourceFactEditReviewTasks(dashboardRequest)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_source_fact_edit_review_dashboard_batch_accept", http.StatusOK, "accepted="+strconv.Itoa(len(result.AcceptedTaskIDs))+" skipped="+strconv.Itoa(len(result.SkippedTaskIDs)))
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_edit_review_dashboard": SourceFactEditReviewDashboardAPIReport{Dashboard: result.Dashboard, BatchAccept: &result}})
}

// sourceFactEditReviewDashboardRequestFromQuery converts no-code dashboard URL filters into a typed knowledgegraph request.
func sourceFactEditReviewDashboardRequestFromQuery(request *http.Request) knowledgegraph.SourceFactEditReviewDashboardRequest {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	return knowledgegraph.SourceFactEditReviewDashboardRequest{
		Status:   request.URL.Query().Get("status"),
		Severity: request.URL.Query().Get("severity"),
		RecordID: request.URL.Query().Get("record_id"),
		FactPath: request.URL.Query().Get("fact_path"),
		Limit:    limit,
	}
}

// sourceFactEditReviewDashboardRequestFromBody merges legacy top-level fields and nested dashboard fields into one batch-operation request.
func sourceFactEditReviewDashboardRequestFromBody(body SourceFactEditReviewDashboardAPIRequest) knowledgegraph.SourceFactEditReviewDashboardRequest {
	dashboardRequest := body.Dashboard
	if dashboardRequest.Status == "" {
		dashboardRequest.Status = body.Status
	}
	if dashboardRequest.Severity == "" {
		dashboardRequest.Severity = body.Severity
	}
	if dashboardRequest.RecordID == "" {
		dashboardRequest.RecordID = body.RecordID
	}
	if dashboardRequest.FactPath == "" {
		dashboardRequest.FactPath = body.FactPath
	}
	if dashboardRequest.Limit == 0 {
		dashboardRequest.Limit = body.Limit
	}
	if len(dashboardRequest.TaskIDs) == 0 {
		dashboardRequest.TaskIDs = body.TaskIDs
	}
	if dashboardRequest.Actor == "" {
		dashboardRequest.Actor = nonEmptyQueueString(body.Actor, "manax_webui_kg_source_fact_review_dashboard")
	}
	if dashboardRequest.Note == "" {
		dashboardRequest.Note = body.Note
	}
	if !dashboardRequest.Confirmed {
		dashboardRequest.Confirmed = body.Confirmed
	}
	if dashboardRequest.ConfirmationPhrase == "" {
		dashboardRequest.ConfirmationPhrase = body.ConfirmationPhrase
	}
	return dashboardRequest
}
