package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoSymbolMetadataAPI exposes CRUD operations for non-secret exchange symbol metadata used by auto-trading models.
func (h Handler) serveCryptoSymbolMetadataAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"symbol_metadata": workspace.SymbolMetadata, "active_symbol_metadata": cryptoops.ActiveSymbolMetadata(workspace.SymbolMetadata, time.Now().UTC()), "workspace": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var record cryptoops.SymbolMetadataRecord
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&record); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_symbol_metadata_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertSymbolMetadata(record)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_symbol_metadata_upsert", http.StatusOK, "symbol_metadata_id="+stored.ID+" provider="+stored.Provider+" symbol="+stored.Symbol)
		writeJSON(writer, http.StatusOK, map[string]any{"symbol_metadata": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteSymbolMetadata(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_symbol_metadata_delete", http.StatusOK, "symbol_metadata_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoConformanceAPI returns the offline exchange conformance matrix without sending provider traffic.
func (h Handler) serveCryptoConformanceAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	workspace, err := h.cryptoStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"conformance": cryptoops.BuildExchangeConformanceReport(workspace, time.Now().UTC())})
}

// serveCryptoAuditCorrelationsAPI returns no-secret joins across strategy, auto-trading, live execution, and reconciliation ledgers.
func (h Handler) serveCryptoAuditCorrelationsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	workspace, err := h.cryptoStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"audit_correlations": cryptoops.BuildAuditCorrelationReport(workspace, time.Now().UTC())})
}

// serveCryptoAutoTradingSimulationAPI runs a deterministic synthetic-fill simulation for a stored auto-trading run.
func (h Handler) serveCryptoAutoTradingSimulationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		report, err := h.cryptoStore.SimulateAutoTradingRun(cryptoops.AutoTradingDryRunSimulationRequest{RunID: request.URL.Query().Get("run_id"), Actor: "crypto_pwa"})
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"simulation": report})
	case http.MethodPost:
		var body cryptoops.AutoTradingDryRunSimulationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_auto_trading_simulation_json"})
			return
		}
		if body.Actor == "" {
			body.Actor = "crypto_pwa"
		}
		report, err := h.cryptoStore.SimulateAutoTradingRun(body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_auto_trading_simulation", http.StatusOK, "run_id="+report.RunID+" slippage_bps="+strconv.Itoa(report.SlippageBps))
		writeJSON(writer, http.StatusOK, map[string]any{"simulation": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoPortfolioReconciliationAPI returns local fill deltas derived from stored provider lifecycle snapshots.
func (h Handler) serveCryptoPortfolioReconciliationAPI(writer http.ResponseWriter, request *http.Request) {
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
		query := request.URL.Query()
		report := cryptoops.BuildProviderLedgerReconciliationReport(workspace, cryptoops.ProviderLedgerReconciliationRequest{ExchangeAccountID: query.Get("exchange_account_id"), Provider: query.Get("provider"), QuoteAsset: query.Get("quote_asset"), Actor: "crypto_pwa"}, time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"portfolio_reconciliation": report})
	case http.MethodPost:
		var body cryptoops.ProviderLedgerReconciliationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_portfolio_reconciliation_json"})
			return
		}
		if body.Actor == "" {
			body.Actor = "crypto_pwa"
		}
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		report := cryptoops.BuildProviderLedgerReconciliationReport(workspace, body, time.Now().UTC())
		h.emit(request, "crypto_portfolio_reconciliation_preview", http.StatusOK, "provider="+report.Provider+" filled_executions="+strconv.Itoa(report.FilledExecutions))
		writeJSON(writer, http.StatusOK, map[string]any{"portfolio_reconciliation": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}
