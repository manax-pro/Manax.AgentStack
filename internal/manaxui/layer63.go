package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
)

// serveKnowledgeCorrectionsAPI exposes rebuild-safe node and edge correction overlay CRUD operations.
func (h Handler) serveKnowledgeCorrectionsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"corrections": workspace.Corrections, "graph_correction_report": knowledgegraph.BuildGraphCorrectionReport(workspace), "summary": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var correction knowledgegraph.GraphCorrection
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&correction); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_correction_json"})
			return
		}
		workspace, stored, err := h.graphStore.ApplyCorrection(correction)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "knowledge_graph_correction_upsert", http.StatusOK, "correction_id="+stored.ID+" target="+stored.Target+" operation="+stored.Operation)
		writeJSON(writer, http.StatusOK, map[string]any{"correction": stored, "graph": workspace, "summary": workspace.Summary(), "graph_correction_report": knowledgegraph.BuildGraphCorrectionReport(workspace)})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		workspace, deleted, err := h.graphStore.DeleteCorrection(id)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "knowledge_graph_correction_delete", http.StatusOK, "correction_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted, "graph": workspace, "summary": workspace.Summary(), "graph_correction_report": knowledgegraph.BuildGraphCorrectionReport(workspace)})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
