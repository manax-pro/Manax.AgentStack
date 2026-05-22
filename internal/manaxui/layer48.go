package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/people"
)

// servePeopleDossierQualityAPI returns deterministic ontology-quality checks for the selected entity dossier rows.
func (h Handler) servePeopleDossierQualityAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	query := people.EntityDossierQuery{Kind: strings.TrimSpace(request.URL.Query().Get("kind")), Status: strings.TrimSpace(request.URL.Query().Get("status")), Search: strings.TrimSpace(request.URL.Query().Get("q")), IncludeSensitive: parseBoolQuery(request.URL.Query().Get("include_sensitive"))}
	if rawLimit := strings.TrimSpace(request.URL.Query().Get("limit")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_limit"})
			return
		}
		query.Limit = limit
	}
	switch request.Method {
	case http.MethodGet:
	case http.MethodPost:
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&query); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_dossier_quality_query_json"})
			return
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := people.BuildEntityQualityReport(workspace, query)
	h.emit(request, "people_entity_quality", http.StatusOK, "issues="+strconv.Itoa(report.IssueCount)+" blockers="+strconv.Itoa(report.AutomationBlockers))
	writeJSON(writer, http.StatusOK, map[string]any{"quality": report})
}

// serveKnowledgeQualityAPI returns deterministic structural and privacy-label diagnostics for the graph projection.
func (h Handler) serveKnowledgeQualityAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.graphStore.GraphQuality()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_quality", http.StatusOK, "issues="+strconv.Itoa(report.IssueCount)+" errors="+strconv.Itoa(report.ErrorCount))
	writeJSON(writer, http.StatusOK, map[string]any{"quality": report})
}
