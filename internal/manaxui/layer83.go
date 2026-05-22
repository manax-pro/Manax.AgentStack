package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoLiveOrderReconciliationAPI exposes status, cancel, and replace controls for submitted direct-live exchange orders.
func (h Handler) serveCryptoLiveOrderReconciliationAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"live_exchange_order_reconciliations": workspace.LiveExchangeOrderReconciliations, "workspace": workspace.Summary(), "live_reconciliation_policy": map[string]any{"actions": []string{cryptoops.LiveExchangeReconciliationActionStatus, cryptoops.LiveExchangeReconciliationActionCancel, cryptoops.LiveExchangeReconciliationActionReplace}, "states": []string{cryptoops.LiveExchangeOrderStateOpen, cryptoops.LiveExchangeOrderStatePartiallyFilled, cryptoops.LiveExchangeOrderStateFilled, cryptoops.LiveExchangeOrderStateCanceled, cryptoops.LiveExchangeOrderStateRejected, cryptoops.LiveExchangeOrderStateUnknown}, "confirmation_required_for": []string{cryptoops.LiveExchangeReconciliationActionCancel, cryptoops.LiveExchangeReconciliationActionReplace}}})
	case http.MethodPost:
		var reconciliation cryptoops.LiveExchangeOrderReconciliationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&reconciliation); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_live_order_reconciliation_json"})
			return
		}
		result, err := h.cryptoStore.ReconcileLiveExchangeOrder(request.Context(), reconciliation, nil)
		status := http.StatusOK
		if err != nil || !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		detail := "provider=" + result.Provider + " endpoint_mode=" + result.EndpointMode + " action=" + result.Action + " allowed=" + strconv.FormatBool(result.Allowed) + " submitted=" + strconv.FormatBool(result.Submitted)
		if result.Record != nil {
			detail += " reconciliation_id=" + result.Record.ID
		}
		h.emit(request, "crypto_live_order_reconciliation", status, detail)
		response := map[string]any{"live_exchange_order_reconciliation": result}
		if err != nil {
			response["error"] = err.Error()
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
