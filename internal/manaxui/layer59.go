package manaxui

import (
	"encoding/json"
	"net/http"
	"strings"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoSecretsAPI exposes the encrypted local crypto vault inventory and explicit secret-import workflow.
func (h Handler) serveCryptoSecretsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		inventory, err := h.cryptoStore.SecretInventory()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"secret_inventory": inventory, "policy": cryptoops.SecretVaultPolicy()})
	case http.MethodPost, http.MethodPut:
		var importRequest cryptoops.SecretImportRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&importRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_secret_import_json"})
			return
		}
		result, err := h.cryptoStore.ImportVaultSecret(importRequest)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_secret_import", http.StatusOK, "secret_ref="+result.SecretReference+" kind="+result.Inventory.Kind)
		writeJSON(writer, http.StatusOK, map[string]any{"secret_import": result})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteVaultSecret(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_secret_delete", http.StatusOK, "secret_id="+id)
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoStrategyEventsAPI records and summarizes strategy execution events and adapter-reported PnL.
func (h Handler) serveCryptoStrategyEventsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		reports, err := h.cryptoStore.StrategyExecutionReports(request.URL.Query().Get("application_id"))
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"strategy_execution_reports": reports})
	case http.MethodPost, http.MethodPut:
		var event cryptoops.StrategyExecutionEvent
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&event); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_strategy_event_json"})
			return
		}
		report, err := h.cryptoStore.RecordStrategyExecutionEvent(event)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_strategy_event", http.StatusOK, "application_id="+event.ApplicationID)
		writeJSON(writer, http.StatusOK, map[string]any{"strategy_execution_report": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
