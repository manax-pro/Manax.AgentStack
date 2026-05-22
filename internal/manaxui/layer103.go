package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"manax/agent-stack/internal/cryptoops"
)

// serveLiveDirectPage renders environment-gated direct provider dispatch controls.
func (h Handler) serveLiveDirectPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, liveDirectTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveLiveDirectProvidersAPI returns built-in direct provider manifests and their no-secret environment contract.
func (h Handler) serveLiveDirectProvidersAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"direct_providers": cryptoops.LiveDirectProviderManifests(), "global_gates": map[string]string{"MANAX_LIVE_DIRECT_EXECUTION": cryptoops.LiveDirectExecutionEnabled, "MANAX_LIVE_HIGH_RISK_MERCHANTS": cryptoops.LiveDirectExecutionEnabled}})
}

// serveLiveDirectDispatchAPI builds, and optionally submits, a governed direct provider request.
func (h Handler) serveLiveDirectDispatchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.LiveDirectDispatchRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_live_direct_dispatch_json"})
		return
	}
	result, err := h.cryptoStore.BuildLiveDirectDispatch(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "live_direct_dispatch", status, "provider="+result.Provider+" operation="+result.OperationKind+" submitted="+strconv.FormatBool(result.Submitted))
	writeJSON(writer, status, map[string]any{"live_direct_dispatch": result})
}

// liveDirectTemplate exposes the layer103 direct-dispatch controls without accepting provider secrets in browser JSON.
const liveDirectTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} direct live adapters</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/finance/governance">Finance governance</a><a href="/manax/live">Live adapters</a><a href="/manax/live/direct">Direct live</a><a href="/manax/media">Media</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Environment-gated direct live adapters</h1><p class="muted">Layer104 keeps the Layer103 direct payment and bridge controls and expands direct exchange-order previews to KuCoin, Bybit, Bitget, Crypto.com, Bitfinex, HTX, and Upbit through the same env/vault-only secret boundary. Secrets stay in environment variables or vaults; this page sends only no-secret operation metadata.</p><section class="grid" id="direct-summary"></section><section class="card wide"><h2>Provider environment manifest</h2><button id="providers-load" type="button">Load providers</button><pre id="providers-out">Idle.</pre></section><section class="card wide"><h2>Direct dispatch preview / submission</h2><p class="muted">Non-dry-run submission also requires an active deployment adapter contract, accepted terms, required scopes, confirmation phrase APPLY, <code>MANAX_LIVE_DIRECT_EXECUTION=enabled</code>, and provider-specific environment variables. High-risk merchant categories also require <code>MANAX_LIVE_HIGH_RISK_MERCHANTS=enabled</code> and contract allowlisting.</p><form id="direct-form" class="toolbar"><input id="direct-contract" placeholder="contract id"><select id="direct-provider"><option value="stripe">stripe</option><option value="paypal">paypal</option><option value="binance">binance</option><option value="kraken">kraken</option><option value="kucoin">kucoin</option><option value="bybit">bybit</option><option value="bitget">bitget</option><option value="crypto_com">crypto_com</option><option value="bitfinex">bitfinex</option><option value="htx">htx</option><option value="upbit">upbit</option><option value="walletconnect_bridge">walletconnect_bridge</option><option value="wise_bridge">wise_bridge</option><option value="generic_bridge">generic_bridge</option></select><select id="direct-op"><option value="payment_checkout">payment_checkout</option><option value="remittance">remittance</option><option value="exchange_order">exchange_order</option><option value="withdrawal">withdrawal</option><option value="staking_transaction">staking_transaction</option><option value="smart_contract_call">smart_contract_call</option></select><input id="direct-country" placeholder="country"><input id="direct-category" placeholder="merchant category"><input id="direct-exchange" placeholder="exchange account id"><input id="direct-wallet" placeholder="wallet id"><input id="direct-chain" placeholder="chain"><input id="direct-asset" placeholder="asset/currency"><input id="direct-quote" placeholder="quote"><input id="direct-amount" placeholder="amount"><input id="direct-minor" placeholder="amount minor"><input id="direct-side" placeholder="buy/sell"><input id="direct-symbol" placeholder="symbol/pair"><input id="direct-order-type" placeholder="market/limit"><input id="direct-price" placeholder="price"><input id="direct-endpoint-mode" placeholder="production/sandbox"><input id="direct-tif" placeholder="time in force"><input id="direct-client-order" placeholder="client order id"><input id="direct-provider-account" placeholder="provider account id"><input id="direct-recipient" placeholder="recipient/beneficiary"><input id="direct-contract-address" placeholder="contract address"><input id="direct-method" placeholder="method"><input id="direct-description" placeholder="description"><input id="direct-success" placeholder="success url"><input id="direct-cancel" placeholder="cancel url"><input id="direct-return" placeholder="return url"><input id="direct-idempotency" placeholder="idempotency key"><input id="direct-command" placeholder="user command preview"><input id="direct-finop" placeholder="financial operation id"><input id="direct-action" placeholder="crypto action id"><input id="direct-scopes" value="live.payment.checkout"><label><input id="direct-terms" type="checkbox"> terms</label><label><input id="direct-confirmed" type="checkbox"> confirmed</label><input id="direct-phrase" placeholder="APPLY"><label><input id="direct-dry" type="checkbox" checked> dry-run</label><label><input id="direct-submit" type="checkbox"> submit network</label><button type="submit">Build direct dispatch</button></form><pre id="direct-out">Idle.</pre></section></main><script>
function val(id){return document.getElementById(id).value.trim()}function checked(id){return document.getElementById(id).checked}function csv(id){return val(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('providers-load').onclick=async()=>{try{show('providers-out',await jsonFetch('/manax/api/live/direct-providers'))}catch(err){show('providers-out',String(err))}};document.getElementById('direct-form').onsubmit=async e=>{e.preventDefault();try{const body={contract_id:val('direct-contract'),provider:val('direct-provider'),operation_kind:val('direct-op'),country:val('direct-country'),merchant_category:val('direct-category'),exchange_account_id:val('direct-exchange'),wallet_id:val('direct-wallet'),chain:val('direct-chain'),asset:val('direct-asset'),quote_asset:val('direct-quote'),amount:val('direct-amount'),amount_minor:val('direct-minor'),side:val('direct-side'),symbol:val('direct-symbol'),order_type:val('direct-order-type'),price:val('direct-price'),endpoint_mode:val('direct-endpoint-mode'),time_in_force:val('direct-tif'),client_order_id:val('direct-client-order'),provider_account_id:val('direct-provider-account'),recipient_address:val('direct-recipient'),contract_address:val('direct-contract-address'),method:val('direct-method'),description:val('direct-description'),success_url:val('direct-success'),cancel_url:val('direct-cancel'),return_url:val('direct-return'),idempotency_key:val('direct-idempotency'),user_command:val('direct-command'),related_financial_operation_id:val('direct-finop'),related_action_id:val('direct-action'),granted_scopes:csv('direct-scopes'),terms_accepted:checked('direct-terms'),confirmed:checked('direct-confirmed'),confirmation_phrase:val('direct-phrase'),dry_run:checked('direct-dry'),submit_network:checked('direct-submit'),actor:'live_direct_pwa'};show('direct-out',await jsonFetch('/manax/api/live/direct-dispatch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(err){show('direct-out',String(err))}};document.getElementById('direct-summary').innerHTML='<article class="tile"><strong>Layer</strong><span>layer104 communications and expanded direct-live exchange gates</span></article><article class="tile"><strong>Built-ins</strong><span>Stripe, PayPal, Binance, Kraken, KuCoin, Bybit, Bitget, Crypto.com, Bitfinex, HTX, Upbit, WalletConnect bridge, Wise bridge, generic bridge</span></article><article class="tile"><strong>Secret model</strong><span>env/vault only; no raw secrets accepted from browser JSON</span></article>';
</script></body></html>`
