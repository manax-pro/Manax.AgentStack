package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"manax/agent-stack/internal/people"
	"manax/agent-stack/internal/provideractions"
	"manax/agent-stack/internal/qualitygate"
)

// servePeopleFactsAPI applies user-authored ontology fact add, edit, and delete operations.
func (h Handler) servePeopleFactsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost && request.Method != http.MethodPatch && request.Method != http.MethodDelete {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var edit people.ManualOntologyFactRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&edit); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_manual_fact_json"})
		return
	}
	if request.Method == http.MethodDelete && edit.Action == "" {
		edit.Action = people.ManualFactActionDelete
	}
	result, err := h.peopleStore.ApplyManualOntologyFact(edit)
	status := http.StatusOK
	if err != nil {
		status = http.StatusUnprocessableEntity
		writeJSON(writer, status, map[string]any{"error": err.Error(), "manual_fact": result})
		h.emit(request, "people_manual_fact", status, "action="+edit.Action+" record_id="+edit.RecordID)
		return
	}
	h.emit(request, "people_manual_fact", status, "action="+result.Action+" record_id="+result.RecordID)
	writeJSON(writer, status, map[string]any{"manual_fact": result})
}

// servePeopleProviderActionsAPI previews and persists provider-backed actions behind local confirmation gates.
func (h Handler) servePeopleProviderActionsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
		actions, err := h.peopleStore.ProviderActionHistory(limit)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"provider_actions": actions, "policy": defaultProviderActionPolicy()})
	case http.MethodPost:
		var action people.ProviderActionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&action); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_action_json"})
			return
		}
		result, err := h.peopleStore.ProviderAction(action)
		status := http.StatusOK
		if err != nil {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "people_provider_action", status, "provider="+action.Provider+" action="+action.Action+" dry_run="+strconv.FormatBool(action.DryRun))
		if err != nil {
			writeJSON(writer, status, map[string]any{"error": err.Error(), "provider_action": result})
			return
		}
		response := map[string]any{"provider_action": result}
		if action.Provider == people.ProviderAdapterWebhook && !action.DryRun && result.Record != nil {
			dispatch := provideractions.DispatchWebhook(request.Context(), action.Endpoint, action.AuthReference, result.Payload)
			response["webhook_dispatch"] = dispatch
			updated, updateErr := h.peopleStore.UpdateProviderActionDispatchStatus(providerDispatchUpdateFromResult(result.Record.ID, dispatch.Status, dispatch.StatusCode, dispatch.EndpointHost, dispatch.Error))
			if updateErr != nil {
				response["webhook_dispatch_update_error"] = updateErr.Error()
			} else {
				response["provider_action_record"] = updated
			}
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveQualityTrustRootsAPI returns a non-secret trust-root registry report for the quality-artifact provenance workflow.
func (h Handler) serveQualityTrustRootsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var input qualitygate.TrustRootRegistryInput
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&input); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_trust_root_registry_json"})
			return
		}
	}
	report := qualitygate.BuildTrustRootRegistryReport(input)
	h.emit(request, "quality_trust_roots", http.StatusOK, "roots="+strconv.Itoa(len(report.Roots))+" warnings="+strconv.Itoa(len(report.Warnings)))
	writeJSON(writer, http.StatusOK, map[string]any{"trust_roots": report})
}

// defaultProviderActionPolicy returns the WebUI-visible confirmation policy without secrets.
func defaultProviderActionPolicy() map[string]any {
	return map[string]any{
		"required_confirmation_phrase": "APPLY",
		"default_provider":             people.ProviderAdapterLocalOutbox,
		"providers":                    []string{people.ProviderAdapterLocalOutbox, people.ProviderAdapterMailto, people.ProviderAdapterICS, people.ProviderAdapterWebhook},
		"actions":                      []string{people.ProviderActionSendEmail, people.ProviderActionSendMessage, people.ProviderActionCreateCalendarReminder},
		"scope_sets": map[string][]string{
			people.ProviderActionSendEmail:              {"message.send"},
			people.ProviderActionSendMessage:            {"message.send"},
			people.ProviderActionCreateCalendarReminder: {"calendar.write"},
		},
		"terms_policy": "Non-dry-run provider actions require deployment-specific terms acceptance, explicit scopes, a non-secret auth reference when external credentials are used, and final APPLY confirmation.",
	}
}
