package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoAutoTradingKernelAPI exposes the paper/manual/live auto-trading safety kernel.
func (h Handler) serveCryptoAutoTradingKernelAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"auto_trading_runs": workspace.AutoTradingRuns, "portfolio_states": workspace.PortfolioStates, "workspace": workspace.Summary(), "auto_trading_policy": map[string]any{"modes": []string{cryptoops.AutoTradingModePaper, cryptoops.AutoTradingModeManual, cryptoops.AutoTradingModeLive}, "live_env": cryptoops.AutoTradingLiveEnv, "live_env_value": cryptoops.AutoTradingLiveAcceptance, "states": []string{cryptoops.AutoTradingRunStatusPlanned, cryptoops.AutoTradingRunStatusRunning, cryptoops.AutoTradingRunStatusBlocked, cryptoops.AutoTradingRunStatusHalted, cryptoops.AutoTradingRunStatusCompleted}, "decision_statuses": []string{cryptoops.AutoTradingDecisionStatusPaper, cryptoops.AutoTradingDecisionStatusIntentPrepared, cryptoops.AutoTradingDecisionStatusLiveSubmitted, cryptoops.AutoTradingDecisionStatusBlocked, cryptoops.AutoTradingDecisionStatusSkipped}}})
	case http.MethodPost:
		var kernelRequest cryptoops.AutoTradingKernelRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&kernelRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_auto_trading_kernel_json"})
			return
		}
		result, err := h.cryptoStore.RunAutoTradingKernel(request.Context(), kernelRequest, nil)
		status := http.StatusOK
		if err != nil || !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		detail := "mode=" + result.Mode + " status=" + result.Status + " allowed=" + strconv.FormatBool(result.Allowed)
		if result.Run != nil {
			detail += " run_id=" + result.Run.ID
		}
		h.emit(request, "crypto_auto_trading_kernel", status, detail)
		response := map[string]any{"auto_trading_kernel": result}
		if err != nil {
			response["error"] = err.Error()
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
