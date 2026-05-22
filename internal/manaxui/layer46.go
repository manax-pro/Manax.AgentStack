package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/people"
)

// servePeopleDossierAPI returns a high-density structured entity dossier for the People Web UI.
func (h Handler) servePeopleDossierAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled"})
		return
	}
	query := people.EntityDossierQuery{
		Kind:             strings.TrimSpace(request.URL.Query().Get("kind")),
		Status:           strings.TrimSpace(request.URL.Query().Get("status")),
		Search:           strings.TrimSpace(request.URL.Query().Get("q")),
		IncludeSensitive: parseBoolQuery(request.URL.Query().Get("include_sensitive")),
	}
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
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_dossier_query_json"})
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
	report := people.BuildEntityDossierReport(workspace, query)
	h.emit(request, "people_entity_dossier", http.StatusOK, "records="+strconv.Itoa(report.ReturnedRecords)+" total="+strconv.Itoa(report.TotalRecords))
	writeJSON(writer, http.StatusOK, map[string]any{"dossier": report})
}

// parseBoolQuery accepts common browser-query boolean representations.
func parseBoolQuery(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		return false
	}
}
