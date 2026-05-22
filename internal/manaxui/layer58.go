package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoStrategiesAPI exposes strategy templates and user-authored strategy records.
func (h Handler) serveCryptoStrategiesAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"strategies": cryptoops.BuildStrategyCatalog(workspace, time.Now().UTC()), "saved_strategies": workspace.Strategies, "strategy_applications": workspace.StrategyApplications, "workspace": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var strategy cryptoops.TradingStrategy
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&strategy); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_strategy_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertStrategy(strategy)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_strategy_upsert", http.StatusOK, "strategy_id="+stored.ID+" kind="+stored.Kind)
		writeJSON(writer, http.StatusOK, map[string]any{"strategy": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteStrategy(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_strategy_delete", http.StatusOK, "strategy_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoStrategyApplicationsAPI previews and records strategy application plans.
func (h Handler) serveCryptoStrategyApplicationsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"strategy_applications": workspace.StrategyApplications, "workspace": workspace.Summary()})
	case http.MethodPost:
		var application cryptoops.StrategyApplicationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&application); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_strategy_application_json"})
			return
		}
		preview, record, err := h.cryptoStore.PlanStrategyApplication(application)
		status := http.StatusOK
		if err != nil {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "crypto_strategy_apply", status, "strategy_id="+application.StrategyID+" mode="+application.Mode+" dry_run="+strconv.FormatBool(application.DryRun))
		response := map[string]any{"strategy_application_preview": preview}
		if record != nil {
			response["strategy_application"] = record
		}
		if err != nil {
			response["error"] = err.Error()
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
