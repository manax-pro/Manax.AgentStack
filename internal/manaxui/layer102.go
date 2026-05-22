package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/cryptoops"
)

// serveLiveGovernancePage renders live-adapter contract, external handoff, opening-balance, and tax-lot controls.
func (h Handler) serveLiveGovernancePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, liveGovernanceTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveLiveAdapterContractsAPI records or lists no-secret deployment adapter contracts for live-capable handoffs.
func (h Handler) serveLiveAdapterContractsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"deployment_adapter_contracts": workspace.DeploymentAdapterContracts})
	case http.MethodPost:
		var body cryptoops.DeploymentAdapterContractRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_deployment_adapter_contract_json"})
			return
		}
		result, err := h.cryptoStore.UpsertDeploymentAdapterContract(body)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusOK
		if !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "live_adapter_contract", status, "contract="+result.Contract.ID+" provider="+result.Contract.Provider+" allowed="+strconv.FormatBool(result.Allowed))
		writeJSON(writer, status, map[string]any{"deployment_adapter_contract": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveLiveExternalHandoffAPI validates a live-capable no-secret handoff envelope for an external adapter.
func (h Handler) serveLiveExternalHandoffAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.LiveExternalExecutionRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_live_external_handoff_json"})
		return
	}
	result, err := h.cryptoStore.BuildLiveExternalExecutionHandoff(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "live_external_handoff", status, "operation="+result.Envelope.OperationKind+" ready="+strconv.FormatBool(result.ReadyForExternalDispatch))
	writeJSON(writer, status, map[string]any{"live_external_handoff": result})
}

// serveCryptoOpeningBalancesAPI records or lists accounting opening balances used by reconciliation and tax-lot exports.
func (h Handler) serveCryptoOpeningBalancesAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"opening_balances": workspace.OpeningBalances})
	case http.MethodPost:
		var body cryptoops.OpeningBalanceRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_opening_balance_json"})
			return
		}
		result, err := h.cryptoStore.RecordOpeningBalance(body)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusOK
		if !result.Allowed {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "crypto_opening_balance", status, "asset="+result.Record.Asset+" persisted="+strconv.FormatBool(result.Persisted))
		writeJSON(writer, status, map[string]any{"opening_balance": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoTaxLotExportAPI returns a no-secret tax-lot evidence export view.
func (h Handler) serveCryptoTaxLotExportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildTaxLotExportReport(taxLotExportRequestFromQuery(request))
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"tax_lot_export": report})
}

func taxLotExportRequestFromQuery(request *http.Request) cryptoops.TaxLotExportRequest {
	query := request.URL.Query()
	return cryptoops.TaxLotExportRequest{Provider: query.Get("provider"), AccountID: query.Get("account_id"), Asset: query.Get("asset"), QuoteAsset: query.Get("quote_asset"), Jurisdiction: query.Get("jurisdiction")}
}

// liveGovernanceTemplate exposes layer102 live-adapter and accounting-readiness controls without embedding raw secrets.
const liveGovernanceTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} live governance</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/finance/governance">Finance governance</a><a href="/manax/live">Live adapters</a><a href="/manax/media">Media</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Live adapter, signer, and accounting governance</h1><p class="muted">Layer102 adds deployment-specific contract records, live-capable external handoff envelopes, opening-balance import, and tax-lot export. Raw private keys, seed phrases, provider API secrets, and direct provider credentials remain outside browser JSON and workspace files. Environment-gated direct dispatch controls are available at /manax/live/direct.</p><section class="grid" id="live-summary"></section><section class="card wide"><h2>Deployment adapter contract</h2><form id="contract-form" class="toolbar"><select id="contract-kind"><option value="payment_provider">payment_provider</option><option value="exchange">exchange</option><option value="wallet_signer">wallet_signer</option><option value="smart_contract">smart_contract</option></select><input id="contract-provider" placeholder="stripe, kraken, walletconnect"><input id="contract-env" value="sandbox"><input id="contract-ops" value="payment_checkout,remittance"><input id="contract-countries" value="US,MD"><input id="contract-cats" value="tickets,ecommerce"><input id="contract-highrisk" placeholder="adult,casino,gambling"><input id="contract-assets" value="USD,EUR,BTC,USDT"><input id="contract-endpoint" value="env:MANAX_LIVE_ADAPTER_URL"><input id="contract-credential" value="vault:provider_token"><input id="contract-webhook" value="env:PROVIDER_WEBHOOK_SECRET"><input id="contract-kyc" value="kyc-v1"><input id="contract-region" value="region-v1"><input id="contract-sanctions" value="sanctions-v1"><input id="contract-merchant" value="merchant-v1"><input id="contract-custody" value="custody-v1"><input id="contract-fee" value="fees-v1"><input id="contract-withdrawal" placeholder="withdrawal-v1"><input id="contract-signer" placeholder="signer-v1"><input id="contract-liability" value="liability-v1"><input id="contract-fixtures" placeholder="fixtures-v1"><input id="contract-sandbox" placeholder="sandbox-probe-v1"><button type="submit">Register contract</button></form><pre id="contract-out">Idle.</pre></section><section class="card wide"><h2>Live-capable external handoff</h2><form id="handoff-form" class="toolbar"><input id="handoff-contract" placeholder="contract id"><select id="handoff-op"><option value="payment_checkout">payment_checkout</option><option value="remittance">remittance</option><option value="exchange_order">exchange_order</option><option value="withdrawal">withdrawal</option><option value="staking_transaction">staking_transaction</option><option value="smart_contract_call">smart_contract_call</option></select><input id="handoff-provider" placeholder="provider"><input id="handoff-country" placeholder="country"><input id="handoff-category" placeholder="adult, casino, tickets"><input id="handoff-account" placeholder="exchange account"><input id="handoff-wallet" placeholder="wallet id"><input id="handoff-chain" placeholder="ethereum"><input id="handoff-asset" placeholder="asset"><input id="handoff-quote" placeholder="quote"><input id="handoff-amount" placeholder="amount"><input id="handoff-side" placeholder="buy/sell/stake"><input id="handoff-symbol" placeholder="BTCUSDT"><input id="handoff-recipient" placeholder="recipient"><input id="handoff-contract-address" placeholder="contract address"><input id="handoff-method" placeholder="method"><input id="handoff-scopes" value="live.payment.checkout"><label><input id="handoff-terms" type="checkbox"> terms</label><label><input id="handoff-confirmed" type="checkbox"> confirmed</label><input id="handoff-phrase" placeholder="APPLY"><label><input id="handoff-dry" type="checkbox" checked> dry-run</label><button type="submit">Build handoff</button></form><pre id="handoff-out">Idle.</pre></section><section class="card wide"><h2>Opening balance import</h2><form id="opening-form" class="toolbar"><input id="opening-provider" placeholder="provider"><input id="opening-account" placeholder="account or wallet"><input id="opening-asset" placeholder="asset"><input id="opening-quantity" placeholder="quantity"><input id="opening-cost" placeholder="cost basis"><input id="opening-quote" placeholder="quote"><input id="opening-jurisdiction" placeholder="jurisdiction"><input id="opening-source" placeholder="source reference"><input id="opening-scopes" value="accounting.opening_balance.import"><label><input id="opening-terms" type="checkbox"> terms</label><label><input id="opening-confirmed" type="checkbox"> confirmed</label><input id="opening-phrase" placeholder="APPLY"><label><input id="opening-dry" type="checkbox" checked> dry-run</label><button type="submit">Preview / import</button></form><pre id="opening-out">Idle.</pre></section><section class="card wide"><h2>Tax-lot export view</h2><div class="toolbar"><input id="tax-provider" placeholder="provider"><input id="tax-account" placeholder="account id"><input id="tax-asset" placeholder="asset"><input id="tax-quote" placeholder="quote"><input id="tax-jurisdiction" placeholder="jurisdiction"><button id="tax-load" type="button">Build export</button></div><pre id="tax-out">Idle.</pre></section></main><script>
function val(id){return document.getElementById(id).value.trim()}function checked(id){return document.getElementById(id).checked}function csv(id){return val(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('contract-form').onsubmit=async e=>{e.preventDefault();try{const body={status:'active',adapter_kind:val('contract-kind'),provider:val('contract-provider'),environment:val('contract-env'),operation_kinds:csv('contract-ops'),countries:csv('contract-countries'),merchant_categories:csv('contract-cats'),high_risk_merchant_categories:csv('contract-highrisk'),asset_allowlist:csv('contract-assets'),endpoint_reference:val('contract-endpoint'),credential_reference:val('contract-credential'),webhook_secret_reference:val('contract-webhook'),kyc_policy_id:val('contract-kyc'),region_policy_id:val('contract-region'),sanctions_policy_id:val('contract-sanctions'),merchant_category_policy_id:val('contract-merchant'),custody_boundary_id:val('contract-custody'),fee_model_id:val('contract-fee'),withdrawal_policy_id:val('contract-withdrawal'),external_signer_id:val('contract-signer'),liability_model_id:val('contract-liability'),recorded_fixture_set_id:val('contract-fixtures'),live_sandbox_probe_id:val('contract-sandbox')};show('contract-out',await jsonFetch('/manax/api/live/adapter-contracts',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('contract-out',String(err))}};document.getElementById('handoff-form').onsubmit=async e=>{e.preventDefault();try{const body={operation_kind:val('handoff-op'),contract_id:val('handoff-contract'),provider:val('handoff-provider'),country:val('handoff-country'),merchant_category:val('handoff-category'),exchange_account_id:val('handoff-account'),wallet_id:val('handoff-wallet'),chain:val('handoff-chain'),asset:val('handoff-asset'),quote_asset:val('handoff-quote'),amount:val('handoff-amount'),side:val('handoff-side'),symbol:val('handoff-symbol'),recipient_address:val('handoff-recipient'),contract_address:val('handoff-contract-address'),method:val('handoff-method'),granted_scopes:csv('handoff-scopes'),terms_accepted:checked('handoff-terms'),confirmed:checked('handoff-confirmed'),confirmation_phrase:val('handoff-phrase'),dry_run:checked('handoff-dry'),actor:'live_governance_pwa'};show('handoff-out',await jsonFetch('/manax/api/live/external-handoff',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('handoff-out',String(err))}};document.getElementById('opening-form').onsubmit=async e=>{e.preventDefault();try{const body={provider:val('opening-provider'),account_id:val('opening-account'),asset:val('opening-asset'),quantity:val('opening-quantity'),cost_basis:val('opening-cost'),quote_asset:val('opening-quote'),jurisdiction:val('opening-jurisdiction'),source_reference:val('opening-source'),granted_scopes:csv('opening-scopes'),terms_accepted:checked('opening-terms'),confirmed:checked('opening-confirmed'),confirmation_phrase:val('opening-phrase'),dry_run:checked('opening-dry'),actor:'live_governance_pwa'};show('opening-out',await jsonFetch('/manax/api/crypto/opening-balances',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('opening-out',String(err))}};document.getElementById('tax-load').onclick=async()=>{try{const p=new URLSearchParams();[['provider','tax-provider'],['account_id','tax-account'],['asset','tax-asset'],['quote_asset','tax-quote'],['jurisdiction','tax-jurisdiction']].forEach(([k,id])=>{if(val(id))p.set(k,val(id))});show('tax-out',await jsonFetch('/manax/api/crypto/tax-lot-export?'+p.toString()))}catch(err){show('tax-out',String(err))}};document.getElementById('live-summary').innerHTML='<article class="tile"><strong>Layer</strong><span>layer102 live adapter and tax-lot governance</span></article><article class="tile"><strong>Execution boundary</strong><span>external handoff plus /manax/live/direct env-gated dispatch; no raw secrets in browser, workspace, fixtures, or logs</span></article>';
</script></body></html>`

func containsRouteSnippet(value string, expected string) bool {
	return strings.Contains(value, expected)
}
