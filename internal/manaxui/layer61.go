package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoOrderIntentsAPI exposes no-secret exchange order intent previews and persisted prepared intents.
func (h Handler) serveCryptoOrderIntentsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		governance := cryptoops.BuildExchangeOrderIntentGovernanceReport(workspace, time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"exchange_order_intents": workspace.ExchangeOrderIntents, "provider_execution_profiles": cryptoops.BuildProviderExecutionProfiles(), "exchange_order_intent_governance": governance, "workspace": workspace.Summary()})
	case http.MethodPost:
		var intent cryptoops.ExchangeOrderIntentRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&intent); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_order_intent_json"})
			return
		}
		report, record, err := h.cryptoStore.PlanExchangeOrderIntent(intent)
		status := http.StatusOK
		if err != nil || !report.Allowed {
			status = http.StatusUnprocessableEntity
		}
		detail := "provider=" + report.Provider + " symbol=" + report.Symbol + " allowed=" + strconv.FormatBool(report.Allowed) + " dry_run=" + strconv.FormatBool(report.DryRun)
		if record != nil {
			detail += " intent_id=" + record.ID
		}
		h.emit(request, "crypto_order_intent", status, detail)
		response := map[string]any{"exchange_order_intent_report": report, "exchange_order_intent": record}
		if err != nil {
			response["error"] = err.Error()
		}
		writeJSON(writer, status, response)
	case http.MethodPatch:
		var update cryptoops.ExchangeOrderIntentStatusUpdate
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&update); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_order_intent_status_json"})
			return
		}
		record, err := h.cryptoStore.UpdateExchangeOrderIntentStatus(update)
		if err != nil {
			h.emit(request, "crypto_order_intent_status", http.StatusUnprocessableEntity, err.Error())
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_order_intent_status", http.StatusOK, "intent_id="+record.ID+" status="+record.Status)
		writeJSON(writer, http.StatusOK, map[string]any{"exchange_order_intent": record})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		deleted, err := h.cryptoStore.DeleteExchangeOrderIntent(id)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_order_intent_delete", http.StatusOK, "intent_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
