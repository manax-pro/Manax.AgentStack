package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoConnectorsAPI exposes normalized exchange connector implementation specs and local readiness.
func (h Handler) serveCryptoConnectorsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	response := map[string]any{"connectors": cryptoops.ConnectorsManifest(), "implementation_specs": cryptoops.BuildConnectorImplementationSpecs()}
	if h.cryptoStore != nil {
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		response["readiness"] = cryptoops.BuildConnectorReadiness(workspace)
		response["workspace"] = workspace.Summary()
	}
	writeJSON(writer, http.StatusOK, response)
}

// serveCryptoAllowlistsAPI exposes CRUD operations for recipient, contract, chain, and provider allowlists.
func (h Handler) serveCryptoAllowlistsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"allowlists": workspace.Allowlists, "workspace": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var entry cryptoops.AllowlistEntry
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&entry); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_allowlist_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertAllowlistEntry(entry)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_allowlist_upsert", http.StatusOK, "allowlist_id="+stored.ID+" kind="+stored.Kind)
		writeJSON(writer, http.StatusOK, map[string]any{"allowlist": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteAllowlistEntry(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_allowlist_delete", http.StatusOK, "allowlist_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoRiskLimitsAPI exposes CRUD operations for operation risk limits.
func (h Handler) serveCryptoRiskLimitsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"risk_limits": workspace.RiskLimits, "workspace": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var limit cryptoops.RiskLimit
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&limit); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_risk_limit_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertRiskLimit(limit)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_risk_limit_upsert", http.StatusOK, "risk_limit_id="+stored.ID+" action="+stored.ActionKind)
		writeJSON(writer, http.StatusOK, map[string]any{"risk_limit": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteRiskLimit(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_risk_limit_delete", http.StatusOK, "risk_limit_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
