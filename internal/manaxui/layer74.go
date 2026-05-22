package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactReviewProtectedBaselineCIGateAPIRequest carries one protected-baseline CI gate run request.
type SourceFactReviewProtectedBaselineCIGateAPIRequest struct {
	// BaselineID optionally selects the protected baseline used by the gate; empty selects the newest protected baseline.
	BaselineID string `json:"baseline_id,omitempty"`
	// Status optionally restricts replayed tasks when paired with an override-oriented custom gate run.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts replayed tasks when paired with an override-oriented custom gate run.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts replay to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts replay to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts replay to explicit task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds replay rows and blocker diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the WebUI, CI job, CLI, or deployment surface running the gate.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the gate run.
	Note string `json:"note,omitempty"`
	// FailOnChangedEvidence upgrades changed_evidence outcomes from warnings to CI blockers.
	FailOnChangedEvidence bool `json:"fail_on_changed_evidence,omitempty"`
	// Override carries parsed accepted-drift exceptions.
	Override knowledgegraph.SourceFactReviewProtectedBaselineCIGateOverride `json:"override,omitempty"`
	// EncodedOverride carries a JSON override document pasted from the UI.
	EncodedOverride string `json:"encoded_override,omitempty"`
	// Format selects json, jsonl, csv, sarif, github-annotations, github-step-summary, or override-template for downloads.
	Format string `json:"format,omitempty"`
	// WebUIBaseURL optionally prefixes Knowledge Graph drilldown links in Markdown CI summaries.
	WebUIBaseURL string `json:"webui_base_url,omitempty"`
}

// serveKnowledgeSourceEditReviewCIGateAPI exposes the protected-baseline CI gate and machine-readable report downloads.
func (h Handler) serveKnowledgeSourceEditReviewCIGateAPI(writer http.ResponseWriter, request *http.Request) {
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
		h.serveKnowledgeSourceEditReviewCIGateGet(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewCIGatePost(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewCIGateGet runs the gate from query parameters and optionally downloads the encoded report.
func (h Handler) serveKnowledgeSourceEditReviewCIGateGet(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	report, err := h.runKnowledgeSourceEditReviewCIGate(knowledgegraph.SourceFactReviewProtectedBaselineCIGateRequest{BaselineID: query.Get("baseline_id"), Status: query.Get("status"), Severity: query.Get("severity"), RecordID: query.Get("record_id"), FactPath: query.Get("fact_path"), TaskIDs: csvQuery(query.Get("task_ids")), Limit: limit, Actor: "manax_webui_kg_ci_gate_get", Note: query.Get("note"), FailOnChangedEvidence: query.Get("fail_changed_evidence") == "1" || strings.EqualFold(query.Get("fail_changed_evidence"), "true"), EncodedOverride: query.Get("override"), WebUIBaseURL: query.Get("webui_base_url")})
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	if query.Get("download") == "1" || strings.EqualFold(query.Get("download"), "true") {
		h.writeSourceFactReviewProtectedBaselineCIGateDownload(writer, report, query.Get("format"))
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_protected_baseline_ci_gate": report})
}

// serveKnowledgeSourceEditReviewCIGatePost runs the gate from a JSON request body.
func (h Handler) serveKnowledgeSourceEditReviewCIGatePost(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewProtectedBaselineCIGateAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_ci_gate_json"})
		return
	}
	report, err := h.runKnowledgeSourceEditReviewCIGate(knowledgegraph.SourceFactReviewProtectedBaselineCIGateRequest{BaselineID: body.BaselineID, Status: body.Status, Severity: body.Severity, RecordID: body.RecordID, FactPath: body.FactPath, TaskIDs: body.TaskIDs, Limit: body.Limit, Actor: body.Actor, Note: body.Note, FailOnChangedEvidence: body.FailOnChangedEvidence, Override: body.Override, EncodedOverride: body.EncodedOverride, WebUIBaseURL: body.WebUIBaseURL})
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_source_fact_review_protected_baseline_ci_gate", http.StatusOK, "passed="+strconv.FormatBool(report.Passed)+" outcome="+report.Outcome)
	if request.URL.Query().Get("download") == "1" || strings.EqualFold(request.URL.Query().Get("download"), "true") {
		h.writeSourceFactReviewProtectedBaselineCIGateDownload(writer, report, body.Format)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_protected_baseline_ci_gate": report})
}

// runKnowledgeSourceEditReviewCIGate loads current people memory and runs the graph protected-baseline gate.
func (h Handler) runKnowledgeSourceEditReviewCIGate(gateRequest knowledgegraph.SourceFactReviewProtectedBaselineCIGateRequest) (knowledgegraph.SourceFactReviewProtectedBaselineCIGateReport, error) {
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		return knowledgegraph.SourceFactReviewProtectedBaselineCIGateReport{}, err
	}
	return h.graphStore.SourceFactReviewProtectedBaselineCIGate(peopleWorkspace, gateRequest)
}

// writeSourceFactReviewProtectedBaselineCIGateDownload writes one CI gate report in JSON, JSONL, CSV, SARIF, annotation, summary, or override-template form.
func (h Handler) writeSourceFactReviewProtectedBaselineCIGateDownload(writer http.ResponseWriter, report knowledgegraph.SourceFactReviewProtectedBaselineCIGateReport, format string) {
	encoded, err := knowledgegraph.EncodeSourceFactReviewProtectedBaselineCIGateReport(report, format)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	filename := "kg-protected-baseline-ci-gate-" + time.Now().UTC().Format("20060102T150405Z") + "." + encoded.FileExtension
	writer.Header().Set("Content-Type", encoded.MIMEType)
	writer.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(encoded.Data)
}

func csvQuery(value string) []string {
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		items = append(items, item)
	}
	return items
}
