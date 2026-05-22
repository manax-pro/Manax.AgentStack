package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/people"
)

// servePeopleClaimReviewAPI returns or applies claim-level ontology adjudication decisions.
func (h Handler) servePeopleClaimReviewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.peopleStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		query := people.ClaimReviewQueueQuery{Dossier: people.EntityDossierQuery{Kind: strings.TrimSpace(request.URL.Query().Get("kind")), Status: strings.TrimSpace(request.URL.Query().Get("status")), Search: strings.TrimSpace(request.URL.Query().Get("q")), IncludeSensitive: parseBoolQuery(request.URL.Query().Get("include_sensitive"))}, Domain: strings.TrimSpace(request.URL.Query().Get("domain")), Field: strings.TrimSpace(request.URL.Query().Get("field")), IncludeVerified: parseBoolQuery(request.URL.Query().Get("include_verified")), IncludeRejected: parseBoolQuery(request.URL.Query().Get("include_rejected")), ConflictOnly: parseBoolQuery(request.URL.Query().Get("conflict_only"))}
		if rawLimit := strings.TrimSpace(request.URL.Query().Get("limit")); rawLimit != "" {
			limit, err := strconv.Atoi(rawLimit)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_limit"})
				return
			}
			query.Dossier.Limit = limit
		}
		report := people.BuildClaimReviewQueue(workspace, query)
		h.emit(request, "people_claim_review_queue", http.StatusOK, "claims="+strconv.Itoa(report.ReturnedClaims)+" conflicts="+strconv.Itoa(report.ConflictClaims))
		writeJSON(writer, http.StatusOK, map[string]any{"claim_review": report})
	case http.MethodPost, http.MethodPatch:
		var decision people.OntologyClaimReviewDecision
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&decision); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_claim_review_json"})
			return
		}
		result, err := h.peopleStore.ReviewOntologyClaim(decision)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "people_claim_review_apply", http.StatusOK, "record_id="+result.Record.ID+" claim="+result.Claim.Domain+"."+result.Claim.Field)
		writeJSON(writer, http.StatusOK, map[string]any{"claim_review_result": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleMigrationAPI returns a dry-run migration report for the current people workspace.
func (h Handler) servePeopleMigrationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.peopleStore.MigrationReport()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "people_workspace_migration_report", http.StatusOK, "version="+strconv.Itoa(report.CurrentVersion)+" target="+strconv.Itoa(report.TargetVersion))
	writeJSON(writer, http.StatusOK, map[string]any{"migration": report})
}
