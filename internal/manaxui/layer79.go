package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoLiveOrdersAPI exposes the direct live exchange order execution boundary for supported server-side providers.
func (h Handler) serveCryptoLiveOrdersAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"live_exchange_order_executions": workspace.LiveExchangeOrderExecutions, "workspace": workspace.Summary(), "direct_live_policy": map[string]any{"implemented_providers": []string{"binance", "kraken", "kucoin", "bybit", "upbit", "bitget", "crypto_com", "bitfinex", "htx", "btc_trade_ua", "qutrade", "garantex"}, "endpoint_modes": []string{cryptoops.LiveExchangeEndpointSandbox, cryptoops.LiveExchangeEndpointProduction}, "direct_live_env": cryptoops.DirectLiveTradingEnv, "production_live_env": cryptoops.DirectLiveProductionEnv, "production_extra_confirmation": true}})
	case http.MethodPost:
		var execution cryptoops.LiveExchangeOrderExecutionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&execution); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_live_order_json"})
			return
		}
		result, err := h.cryptoStore.ExecuteLiveExchangeOrder(request.Context(), execution, nil)
		status := http.StatusOK
		if err != nil || !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		detail := "provider=" + result.Provider + " endpoint_mode=" + result.EndpointMode + " allowed=" + strconv.FormatBool(result.Allowed) + " submitted=" + strconv.FormatBool(result.Submitted)
		if result.Record != nil {
			detail += " live_execution_id=" + result.Record.ID
		}
		h.emit(request, "crypto_live_order_execution", status, detail)
		response := map[string]any{"live_exchange_order_execution": result}
		if err != nil {
			response["error"] = err.Error()
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// selectedLiveOrderExecutionID returns a bounded identifier from request parameters for tests and future UI handoffs.
func selectedLiveOrderExecutionID(request *http.Request) string {
	if request == nil {
		return ""
	}
	return strings.TrimSpace(request.URL.Query().Get("id"))
}
