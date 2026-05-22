package manaxui

import (
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
)

// serveKnowledgeSourceBacklinksAPI exposes effective graph object -> source people-memory fact provenance.
func (h Handler) serveKnowledgeSourceBacklinksAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	query := knowledgegraph.SourceFactBacklinkQuery{ObjectID: strings.TrimSpace(request.URL.Query().Get("object_id")), Limit: limit}
	report, err := h.graphStore.SourceFactBacklinkReview(peopleWorkspace, query)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_source_backlinks", http.StatusOK, "objects="+strconv.Itoa(report.ReturnedGraphObjects)+" backlinks="+strconv.Itoa(report.TotalBacklinks))
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_backlinks": report})
}
