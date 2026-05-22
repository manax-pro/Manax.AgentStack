package manaxui

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/provideractions"
)

// newCryptoOperationsStore creates the non-secret crypto operations workspace used by the Crypto PWA section.
func newCryptoOperationsStore(cfg config.StackConfig) (*cryptoops.Store, string) {
	base := strings.TrimSpace(cfg.Runtime.LogDir)
	if base == "" {
		base = filepath.Dir(cfg.Audit.LogFile)
	}
	if base == "" || base == "." {
		base = filepath.Join(".", ".manax")
	}
	store, err := cryptoops.NewStore(filepath.Join(base, "crypto-operations.json"), 200, 2000)
	if err != nil {
		return nil, err.Error()
	}
	return store, ""
}

// serveCryptoPolicyAPI returns the custody, confirmation, exchange-connector, and execution policy for crypto actions.
func (h Handler) serveCryptoPolicyAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"policy": cryptoops.Policy(), "connectors": cryptoops.ConnectorsManifest()})
}

// serveCryptoWalletsAPI exposes CRUD operations for non-secret wallet metadata.
func (h Handler) serveCryptoWalletsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"wallets": workspace.Wallets, "workspace": workspace.Summary(), "file": h.cryptoStore.Path(), "policy": cryptoops.Policy()})
	case http.MethodPost, http.MethodPut:
		var wallet cryptoops.WalletConnection
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&wallet); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_wallet_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertWallet(wallet)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_wallet_upsert", http.StatusOK, "wallet_id="+stored.ID+" kind="+stored.Kind+" chain="+stored.Chain)
		writeJSON(writer, http.StatusOK, map[string]any{"wallet": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteWallet(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_wallet_delete", http.StatusOK, "wallet_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoExchangesAPI exposes CRUD operations for exchange connector registrations that only store secret references.
func (h Handler) serveCryptoExchangesAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"exchange_accounts": workspace.ExchangeAccounts, "connectors": cryptoops.ConnectorsManifest(), "workspace": workspace.Summary(), "file": h.cryptoStore.Path()})
	case http.MethodPost, http.MethodPut:
		var account cryptoops.ExchangeAccount
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&account); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_exchange_json"})
			return
		}
		stored, err := h.cryptoStore.UpsertExchangeAccount(account)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_exchange_upsert", http.StatusOK, "exchange_id="+stored.ID+" provider="+stored.Provider)
		writeJSON(writer, http.StatusOK, map[string]any{"exchange_account": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.cryptoStore.DeleteExchangeAccount(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_exchange_delete", http.StatusOK, "exchange_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoActionsAPI previews and persists buy, sell, swap, transfer, staking, and smart-contract action plans.
func (h Handler) serveCryptoActionsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"actions": workspace.Actions, "workspace": workspace.Summary(), "policy": cryptoops.Policy()})
	case http.MethodPost:
		var action cryptoops.ActionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&action); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_action_json"})
			return
		}
		result, err := h.cryptoStore.PlanAction(action)
		status := http.StatusOK
		if err != nil {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "crypto_action_plan", status, "kind="+action.Kind+" executor="+action.Executor+" dry_run="+strconv.FormatBool(action.DryRun))
		response := map[string]any{"crypto_action": result}
		if err != nil {
			response["error"] = err.Error()
			writeJSON(writer, status, response)
			return
		}
		if action.Executor == cryptoops.ExecutorWebhook && !action.DryRun && result.Record != nil {
			dispatch := provideractions.DispatchWebhook(request.Context(), action.Endpoint, action.AuthReference, result.Payload)
			response["webhook_dispatch"] = dispatch
			updated, updateErr := h.cryptoStore.UpdateActionDispatchStatus(result.Record.ID, dispatch.Status, dispatch.StatusCode, dispatch.EndpointHost, dispatch.Error)
			if updateErr != nil {
				response["webhook_dispatch_update_error"] = updateErr.Error()
			} else {
				response["crypto_action_record"] = updated
			}
		}
		writeJSON(writer, status, response)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// cryptoStorePath returns a private workspace path for status payloads without dereferencing a nil store.
func cryptoStorePath(store *cryptoops.Store) string {
	if store == nil {
		return ""
	}
	return store.Path()
}
