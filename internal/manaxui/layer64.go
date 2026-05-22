package manaxui

import (
	"net/http"
	"strconv"
)

// serveKnowledgeEffectiveViewAPI exposes the projection -> correction -> effective-result review for graph operators.
func (h Handler) serveKnowledgeEffectiveViewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	review, err := h.graphStore.EffectiveViewReview(limit)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	correctionReport, _ := h.graphStore.CorrectionReport()
	writeJSON(writer, http.StatusOK, map[string]any{"effective_view_review": review, "graph_correction_report": correctionReport})
}
