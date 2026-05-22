package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactReviewProtectedBaselineOverrideReviewAPIRequest carries one accepted-drift override validation request.
type SourceFactReviewProtectedBaselineOverrideReviewAPIRequest struct {
	// BaselineID optionally selects the protected baseline used as the override authority.
	BaselineID string `json:"baseline_id,omitempty"`
	// Status optionally restricts replayed tasks while discovering current blockers.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts replayed tasks while discovering current blockers.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts replay to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts replay to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts replay to explicit impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds replay rows and override-review diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the WebUI, CI job, CLI, or deployment surface running the review.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for this override review.
	Note string `json:"note,omitempty"`
	// FailOnChangedEvidence upgrades changed_evidence outcomes to blocking rows during blocker discovery.
	FailOnChangedEvidence bool `json:"fail_on_changed_evidence,omitempty"`
	// Override carries parsed accepted-drift exceptions.
	Override knowledgegraph.SourceFactReviewProtectedBaselineCIGateOverride `json:"override,omitempty"`
	// EncodedOverride carries a JSON override document pasted from the UI.
	EncodedOverride string `json:"encoded_override,omitempty"`
	// Format selects json, jsonl, csv, or reviewed-override for downloads.
	Format string `json:"format,omitempty"`
	// WebUIBaseURL optionally prefixes Knowledge Graph drilldown links in Markdown-derived review context.
	WebUIBaseURL string `json:"webui_base_url,omitempty"`
}

// serveKnowledgeSourceEditReviewOverrideReviewAPI exposes accepted-drift override review and artifact downloads.
func (h Handler) serveKnowledgeSourceEditReviewOverrideReviewAPI(writer http.ResponseWriter, request *http.Request) {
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
		h.serveKnowledgeSourceEditReviewOverrideReviewGet(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewOverrideReviewPost(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewOverrideReviewGet validates override JSON supplied through query parameters.
func (h Handler) serveKnowledgeSourceEditReviewOverrideReviewGet(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	report, err := h.runKnowledgeSourceEditReviewOverrideReview(knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewRequest{BaselineID: query.Get("baseline_id"), Status: query.Get("status"), Severity: query.Get("severity"), RecordID: query.Get("record_id"), FactPath: query.Get("fact_path"), TaskIDs: csvQuery(query.Get("task_ids")), Limit: limit, Actor: "manax_webui_kg_override_review_get", Note: query.Get("note"), FailOnChangedEvidence: query.Get("fail_changed_evidence") == "1" || strings.EqualFold(query.Get("fail_changed_evidence"), "true"), EncodedOverride: query.Get("override"), WebUIBaseURL: query.Get("webui_base_url")})
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	if query.Get("download") == "1" || strings.EqualFold(query.Get("download"), "true") {
		h.writeSourceFactReviewProtectedBaselineOverrideReviewDownload(writer, report, query.Get("format"))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_protected_baseline_override_review": report})
}

// serveKnowledgeSourceEditReviewOverrideReviewPost validates override JSON supplied in a bounded request body.
func (h Handler) serveKnowledgeSourceEditReviewOverrideReviewPost(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewProtectedBaselineOverrideReviewAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_override_review_json"})
		return
	}
	report, err := h.runKnowledgeSourceEditReviewOverrideReview(knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewRequest{BaselineID: body.BaselineID, Status: body.Status, Severity: body.Severity, RecordID: body.RecordID, FactPath: body.FactPath, TaskIDs: body.TaskIDs, Limit: body.Limit, Actor: body.Actor, Note: body.Note, FailOnChangedEvidence: body.FailOnChangedEvidence, Override: body.Override, EncodedOverride: body.EncodedOverride, WebUIBaseURL: body.WebUIBaseURL})
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_source_fact_review_protected_baseline_override_review", http.StatusOK, "valid="+strconv.FormatBool(report.Valid)+" outcome="+report.Outcome)
	if request.URL.Query().Get("download") == "1" || strings.EqualFold(request.URL.Query().Get("download"), "true") {
		h.writeSourceFactReviewProtectedBaselineOverrideReviewDownload(writer, report, body.Format)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_protected_baseline_override_review": report})
}

// runKnowledgeSourceEditReviewOverrideReview loads current people memory and validates the candidate override against current blockers.
func (h Handler) runKnowledgeSourceEditReviewOverrideReview(reviewRequest knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewRequest) (knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewReport, error) {
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		return knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewReport{}, err
	}
	return h.graphStore.SourceFactReviewProtectedBaselineOverrideReview(peopleWorkspace, reviewRequest)
}

// writeSourceFactReviewProtectedBaselineOverrideReviewDownload writes one override-review artifact to the response.
func (h Handler) writeSourceFactReviewProtectedBaselineOverrideReviewDownload(writer http.ResponseWriter, report knowledgegraph.SourceFactReviewProtectedBaselineOverrideReviewReport, format string) {
	encoded, err := knowledgegraph.EncodeSourceFactReviewProtectedBaselineOverrideReviewReport(report, format)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	filename := "kg-protected-baseline-override-review-" + time.Now().UTC().Format("20060102T150405Z") + "." + encoded.FileExtension
	writer.Header().Set("Content-Type", encoded.MIMEType)
	writer.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(encoded.Data)
}
