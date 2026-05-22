package manaxui

import (
	"encoding/json"
	"net/http"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
)

// serveSidecarEvidencePage renders the layer106 sidecar, webhook-verification, fixture-gap, wallet-bridge, and tax-profile console.
func (h Handler) serveSidecarEvidencePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, sidecarEvidenceTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveProviderFixtureGapAPI returns missing recorded-fixture coverage for live direct providers and operations.
func (h Handler) serveProviderFixtureGapAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildProviderFixtureGapReport()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, report)
}

// serveProviderWebhookVerificationAPI verifies provider callbacks using local HMAC rules or a deployment-owned verifier bridge.
func (h Handler) serveProviderWebhookVerificationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.ProviderWebhookVerificationRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_webhook_verification_json"})
		return
	}
	result, err := h.cryptoStore.VerifyProviderWebhook(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "provider_webhook_verification", status, "provider="+result.Record.Provider+" verified="+boolText(result.Verified))
	writeJSON(writer, status, map[string]any{"provider_webhook_verification": result})
}

// serveWalletBridgeDispatchAPI validates and optionally calls a deployment-owned WalletConnect or hardware-wallet sidecar.
func (h Handler) serveWalletBridgeDispatchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.WalletBridgeDispatchRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_wallet_bridge_dispatch_json"})
		return
	}
	result, err := h.cryptoStore.DispatchWalletBridge(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "wallet_bridge_dispatch", status, "chain="+result.Record.Chain+" operation="+result.Record.OperationKind)
	writeJSON(writer, status, map[string]any{"wallet_bridge_dispatch": result})
}

// serveTaxExportProfilesAPI returns jurisdiction-oriented tax export profile metadata or a profile-aware CSV export.
func (h Handler) serveTaxExportProfilesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	profiles := cryptoops.TaxExportProfiles()
	profileKey := request.URL.Query().Get("jurisdiction")
	if profileKey == "" || request.URL.Query().Get("export") == "" {
		writeJSON(writer, http.StatusOK, map[string]any{"profiles": profiles})
		return
	}
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	profile := profiles[0]
	for _, candidate := range profiles {
		if candidate.Jurisdiction == profileKey {
			profile = candidate
			break
		}
	}
	report, err := h.cryptoStore.BuildTaxLotExportReport(cryptoops.TaxLotExportRequest{Provider: request.URL.Query().Get("provider"), AccountID: request.URL.Query().Get("account_id"), Asset: request.URL.Query().Get("asset"), QuoteAsset: request.URL.Query().Get("quote_asset"), Jurisdiction: profile.Jurisdiction})
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	csvText, err := cryptoops.ExportTaxLotProfileCSV(report, profile)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-tax-profile-"+profile.Jurisdiction+".csv")
	_, _ = writer.Write([]byte(csvText))
}

// serveTelegramSidecarAPI returns Telegram sidecar readiness on GET and executes sidecar operations on POST.
func (h Handler) serveTelegramSidecarAPI(writer http.ResponseWriter, request *http.Request) {
	if h.commsStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "comms_store_disabled", "init_error": h.commsStoreError})
		return
	}
	if request.Method == http.MethodGet {
		report, err := h.commsStore.BuildTelegramSidecarReadiness()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, report)
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body comms.TelegramSidecarExecutionRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_telegram_sidecar_execution_json"})
		return
	}
	result, err := h.commsStore.ExecuteTelegramSidecar(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if commsResultFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "telegram_sidecar_execution", status, "operation="+result.Record.Operation+" target="+result.Record.TargetHandle)
	writeJSON(writer, status, map[string]any{"telegram_sidecar_execution": result})
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

const sidecarEvidenceTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} sidecars</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/comms">Communications</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer106 sidecars, webhooks, fixture gaps, wallet bridge, and tax profiles</h1><p class="muted">This surface adds actual verification and sidecar protocol boundaries: Stripe/shared-HMAC webhook checks, bridge verifier fallback, wallet bridge simulation/sign/broadcast handoff, Telegram flood-wait-aware sidecar execution, fixture gap reporting, and jurisdiction-oriented tax profile exports.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Recorded fixture gap report</h2><button id="fixture-gap" type="button">Load gaps</button><pre id="fixture-gap-out">Idle.</pre></section><section class="card wide"><h2>Provider webhook verification</h2><form id="webhook-form" class="toolbar"><input id="wh-provider" value="stripe"><input id="wh-env" value="sandbox"><input id="wh-type" placeholder="event type"><input id="wh-secret" value="MANAX_STRIPE_WEBHOOK_SECRET"><input id="wh-sig" placeholder="Stripe-Signature or x-signature"><input id="wh-ref" placeholder="external reference"><label><input id="wh-persist" type="checkbox"> persist</label><textarea id="wh-payload" placeholder="raw webhook payload"></textarea><textarea id="wh-preview" placeholder="payload preview"></textarea><button type="submit">Verify webhook</button></form><pre id="webhook-out">Idle.</pre></section><section class="card wide"><h2>WalletConnect / hardware-wallet bridge dispatch</h2><form id="wallet-bridge-form" class="toolbar"><input id="wb-policy" placeholder="policy id"><input id="wb-op" value="smart_contract_call"><input id="wb-chain" value="ethereum"><input id="wb-wallet" placeholder="wallet id"><input id="wb-signer" placeholder="external signer"><input id="wb-recipient" placeholder="recipient"><input id="wb-contract" placeholder="contract"><input id="wb-method" placeholder="method"><input id="wb-amount" placeholder="amount"><input id="wb-asset" placeholder="asset"><input id="wb-scopes" value="wallet.smart_contract_call"><label><input id="wb-terms" type="checkbox"> terms</label><label><input id="wb-confirmed" type="checkbox"> confirmed</label><input id="wb-phrase" placeholder="APPLY"><label><input id="wb-dry" type="checkbox" checked> dry-run</label><label><input id="wb-submit" type="checkbox"> submit bridge</label><textarea id="wb-calldata" placeholder="calldata preview"></textarea><textarea id="wb-command" placeholder="user command"></textarea><button type="submit">Build wallet bridge dispatch</button></form><pre id="wallet-bridge-out">Idle.</pre></section><section class="card wide"><h2>Telegram MTProto sidecar</h2><button id="tg-ready" type="button">Load readiness</button><form id="tg-sidecar-form" class="toolbar"><input id="tg-policy" placeholder="policy id"><select id="tg-op"><option value="telegram_search_public">telegram_search_public</option><option value="telegram_join_public">telegram_join_public</option><option value="telegram_read_public">telegram_read_public</option><option value="telegram_send">telegram_send</option></select><input id="tg-target" placeholder="target handle"><input id="tg-query" placeholder="query"><input id="tg-max" type="number" value="25"><input id="tg-scopes" value="comms.telegram_search_public"><label><input id="tg-terms" type="checkbox"> terms</label><label><input id="tg-confirmed" type="checkbox"> confirmed</label><input id="tg-phrase" placeholder="SEND"><label><input id="tg-dry" type="checkbox" checked> dry-run</label><label><input id="tg-submit" type="checkbox"> submit sidecar</label><textarea id="tg-body" placeholder="message body"></textarea><textarea id="tg-command" placeholder="user command"></textarea><button type="submit">Execute sidecar operation</button></form><pre id="tg-sidecar-out">Idle.</pre></section><section class="card wide"><h2>Tax export profiles</h2><button id="tax-profiles" type="button">Load profiles</button><form id="tax-export-form" class="toolbar"><select id="tax-jur"><option value="generic">generic</option><option value="us">us</option><option value="uk">uk</option><option value="eu">eu</option></select><input id="tax-provider" placeholder="provider"><input id="tax-account" placeholder="account id"><input id="tax-asset" placeholder="asset"><input id="tax-quote" placeholder="quote asset"><button type="submit">Download profile CSV</button></form><pre id="tax-profiles-out">Idle.</pre></section></main><script>
function v(id){return document.getElementById(id).value.trim()}function b(id){return document.getElementById(id).checked}function csv(id){return v(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jf(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('summary').innerHTML='<article class="tile"><strong>Webhook</strong><span>Stripe/shared-HMAC/bridge verification</span></article><article class="tile"><strong>Wallet</strong><span>simulation/gas/nonce/broadcast bridge</span></article><article class="tile"><strong>Telegram</strong><span>flood-wait-aware sidecar</span></article><article class="tile"><strong>Tax</strong><span>jurisdiction-oriented profile CSV</span></article>';document.getElementById('fixture-gap').onclick=async()=>{try{show('fixture-gap-out',await jf('/manax/api/live/fixture-gaps'))}catch(e){show('fixture-gap-out',String(e))}};document.getElementById('webhook-form').onsubmit=async e=>{e.preventDefault();try{const headers={};if(v('wh-sig')){headers[v('wh-provider')==='stripe'?'Stripe-Signature':'x-signature']=v('wh-sig')}const body={provider:v('wh-provider'),environment:v('wh-env'),event_type:v('wh-type'),event_kind:'webhook',headers:headers,raw_payload:v('wh-payload'),payload_preview:v('wh-preview'),secret_env:v('wh-secret'),external_reference:v('wh-ref'),persist:b('wh-persist')};show('webhook-out',await jf('/manax/api/live/webhook-verify',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(e){show('webhook-out',String(e))}};document.getElementById('wallet-bridge-form').onsubmit=async e=>{e.preventDefault();try{const body={policy_id:v('wb-policy'),operation_kind:v('wb-op'),chain:v('wb-chain'),wallet_id:v('wb-wallet'),external_signer_id:v('wb-signer'),recipient_address:v('wb-recipient'),contract_address:v('wb-contract'),method:v('wb-method'),amount:v('wb-amount'),asset:v('wb-asset'),calldata_preview:v('wb-calldata'),user_command:v('wb-command'),granted_scopes:csv('wb-scopes'),terms_accepted:b('wb-terms'),confirmed:b('wb-confirmed'),confirmation_phrase:v('wb-phrase'),dry_run:b('wb-dry'),submit_network:b('wb-submit')};show('wallet-bridge-out',await jf('/manax/api/live/wallet-bridge',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(e){show('wallet-bridge-out',String(e))}};document.getElementById('tg-ready').onclick=async()=>{try{show('tg-sidecar-out',await jf('/manax/api/comms/telegram-sidecar'))}catch(e){show('tg-sidecar-out',String(e))}};document.getElementById('tg-sidecar-form').onsubmit=async e=>{e.preventDefault();try{const body={policy_id:v('tg-policy'),operation:v('tg-op'),target_handle:v('tg-target'),query:v('tg-query'),body:v('tg-body'),max_items:Number(v('tg-max')||25),user_command:v('tg-command'),granted_scopes:csv('tg-scopes'),terms_accepted:b('tg-terms'),confirmed:b('tg-confirmed'),confirmation_phrase:v('tg-phrase'),dry_run:b('tg-dry'),submit_network:b('tg-submit')};show('tg-sidecar-out',await jf('/manax/api/comms/telegram-sidecar',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(e){show('tg-sidecar-out',String(e))}};document.getElementById('tax-profiles').onclick=async()=>{try{show('tax-profiles-out',await jf('/manax/api/crypto/tax-profiles'))}catch(e){show('tax-profiles-out',String(e))}};document.getElementById('tax-export-form').onsubmit=e=>{e.preventDefault();const u='/manax/api/crypto/tax-profiles?export=csv&jurisdiction='+encodeURIComponent(v('tax-jur'))+'&provider='+encodeURIComponent(v('tax-provider'))+'&account_id='+encodeURIComponent(v('tax-account'))+'&asset='+encodeURIComponent(v('tax-asset'))+'&quote_asset='+encodeURIComponent(v('tax-quote'));location.href=u};
</script></body></html>`
