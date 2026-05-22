package manaxui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactReviewAuditExportAPIRequest describes filters and encoding options for KG review-decision audit exports.
type SourceFactReviewAuditExportAPIRequest struct {
	// Status optionally restricts exported rows to pending_review, accepted, reverted, or needs_followup.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts exported rows to low, moderate, high, or destructive tasks.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts exported rows to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts exported rows to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts the export to explicit task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Format is json, jsonl, or csv.
	Format string `json:"format,omitempty"`
	// Limit bounds the number of exported rows and retained evidence records.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the local UI, CLI, importer, or review surface creating the export.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for why the audit export was created.
	Note string `json:"note,omitempty"`
	// Download asks the handler to return the encoded export body instead of a JSON wrapper.
	Download bool `json:"download,omitempty"`
}

// SourceFactReviewAuditExportAPIReport returns a typed audit bundle plus optional encoded text for UI preview.
type SourceFactReviewAuditExportAPIReport struct {
	// Bundle is the hash-sealed audit export over selected review-decision rows.
	Bundle knowledgegraph.SourceFactReviewDecisionAuditBundle `json:"bundle"`
	// EncodedPreview contains the encoded JSONL or CSV export when the caller requested an inline preview.
	EncodedPreview string `json:"encoded_preview,omitempty"`
	// EncodedFormat is the format used for EncodedPreview.
	EncodedFormat string `json:"encoded_format,omitempty"`
}

// serveKnowledgeSourceEditReviewAuditExportAPI exposes JSON, JSONL, and CSV source-fact review-decision audit exports.
func (h Handler) serveKnowledgeSourceEditReviewAuditExportAPI(writer http.ResponseWriter, request *http.Request) {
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
		h.serveKnowledgeSourceEditReviewAuditExportGet(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewAuditExportPost(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewAuditExportGet builds an audit export from query-string filters.
func (h Handler) serveKnowledgeSourceEditReviewAuditExportGet(writer http.ResponseWriter, request *http.Request) {
	exportRequest := sourceFactReviewAuditExportRequestFromQuery(request)
	download := truthyQuery(request.URL.Query().Get("download"))
	h.writeSourceFactReviewAuditExport(writer, request, exportRequest, download)
}

// serveKnowledgeSourceEditReviewAuditExportPost builds an audit export from a JSON body.
func (h Handler) serveKnowledgeSourceEditReviewAuditExportPost(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewAuditExportAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_audit_export_json"})
		return
	}
	exportRequest := knowledgegraph.SourceFactReviewDecisionAuditExportRequest{Status: body.Status, Severity: body.Severity, RecordID: body.RecordID, FactPath: body.FactPath, TaskIDs: body.TaskIDs, Format: body.Format, Limit: body.Limit, Actor: body.Actor, Note: body.Note}
	h.writeSourceFactReviewAuditExport(writer, request, exportRequest, body.Download)
}

func (h Handler) writeSourceFactReviewAuditExport(writer http.ResponseWriter, request *http.Request, exportRequest knowledgegraph.SourceFactReviewDecisionAuditExportRequest, download bool) {
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	bundle, err := h.graphStore.SourceFactReviewDecisionAuditExport(peopleWorkspace, exportRequest)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	encoded, err := knowledgegraph.EncodeSourceFactReviewDecisionAuditExport(bundle, exportRequest.Format)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error(), "audit_export": bundle})
		return
	}
	if download {
		filename := fmt.Sprintf("manax_kg_review_audit_%s.%s", time.Now().UTC().Format("20060102_150405"), encoded.FileExtension)
		writer.Header().Set("Content-Type", encoded.MIMEType)
		writer.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
		writer.WriteHeader(http.StatusOK)
		_, _ = writer.Write(encoded.Data)
		h.emit(request, "knowledge_source_fact_review_audit_export_download", http.StatusOK, "rows="+strconv.Itoa(bundle.Manifest.ExportedRows)+" format="+encoded.Format)
		return
	}
	response := SourceFactReviewAuditExportAPIReport{Bundle: bundle, EncodedFormat: encoded.Format}
	if encoded.Format != knowledgegraph.SourceFactReviewAuditFormatJSON {
		response.EncodedPreview = string(encoded.Data)
	}
	h.emit(request, "knowledge_source_fact_review_audit_export", http.StatusOK, "rows="+strconv.Itoa(bundle.Manifest.ExportedRows)+" format="+encoded.Format)
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_audit_export": response})
}

func sourceFactReviewAuditExportRequestFromQuery(request *http.Request) knowledgegraph.SourceFactReviewDecisionAuditExportRequest {
	query := request.URL.Query()
	limit, _ := strconv.Atoi(query.Get("limit"))
	return knowledgegraph.SourceFactReviewDecisionAuditExportRequest{Status: query.Get("status"), Severity: query.Get("severity"), RecordID: query.Get("record_id"), FactPath: query.Get("fact_path"), TaskIDs: splitAuditCSV(query.Get("task_ids")), Format: query.Get("format"), Limit: limit, Actor: query.Get("actor"), Note: query.Get("note")}
}

func truthyQuery(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "download":
		return true
	default:
		return false
	}
}

func splitAuditCSV(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			result = append(result, part)
		}
	}
	return result
}
