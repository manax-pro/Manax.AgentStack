package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
)

// serveDeploymentReadinessPage renders the layer107 fixture-capture, verifier-bridge, sidecar-driver, wallet-chain, and tax-adapter console.
func (h Handler) serveDeploymentReadinessPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, deploymentReadinessTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveProviderFixtureCaptureRunAPI runs or lists governed provider fixture capture passes.
func (h Handler) serveProviderFixtureCaptureRunAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_operations_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "provider_fixture_capture_runs", http.StatusOK, "runs=list")
		writeJSON(writer, http.StatusOK, map[string]any{"fixture_capture_runs": workspace.ProviderFixtureCaptureRuns})
	case http.MethodPost:
		var body cryptoops.ProviderFixtureCaptureRunRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_fixture_capture_run_json"})
			return
		}
		result, err := h.cryptoStore.RunProviderFixtureCapture(request.Context(), body, nil)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		status := http.StatusOK
		if cryptoFindingHasBlocker(result.Findings) {
			status = http.StatusUnprocessableEntity
		}
		h.emit(request, "provider_fixture_capture_run", status, "cases="+itoa(result.Record.Cases)+" submitted="+itoa(result.Record.SubmittedCases))
		writeJSON(writer, status, map[string]any{"fixture_capture_run": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveWebhookVerifierBridgeProfilesAPI returns provider-specific webhook bridge profiles.
func (h Handler) serveWebhookVerifierBridgeProfilesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	profiles := cryptoops.ProviderWebhookVerifierBridgeProfiles()
	h.emit(request, "webhook_verifier_bridge_profiles", http.StatusOK, "profiles="+itoa(len(profiles)))
	writeJSON(writer, http.StatusOK, map[string]any{"profiles": profiles})
}

// serveWebhookVerifierBridgeAPI calls a provider-specific webhook verifier bridge through the crypto store.
func (h Handler) serveWebhookVerifierBridgeAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_operations_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.ProviderWebhookVerifierBridgeRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_webhook_verifier_bridge_json"})
		return
	}
	result, err := h.cryptoStore.VerifyProviderWebhookWithProfileBridge(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "webhook_verifier_bridge", status, "provider="+result.Record.Provider+" verified="+boolText(result.Verified))
	writeJSON(writer, status, map[string]any{"webhook_verifier_bridge": result})
}

// serveWalletConnectChainPoliciesAPI returns chain-specific external signer policy templates.
func (h Handler) serveWalletConnectChainPoliciesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	profiles := cryptoops.WalletConnectChainPolicyProfiles()
	h.emit(request, "walletconnect_chain_policies", http.StatusOK, "profiles="+itoa(len(profiles)))
	writeJSON(writer, http.StatusOK, map[string]any{"profiles": profiles})
}

// serveTaxAdapterProfilesAPI returns country-specific downstream tax adapter profiles or exports them as CSV.
func (h Handler) serveTaxAdapterProfilesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	profiles := cryptoops.JurisdictionSpecificTaxAdapterProfiles()
	if strings.EqualFold(request.URL.Query().Get("format"), "csv") {
		csvText, err := cryptoops.ExportJurisdictionTaxAdapterProfilesCSV(profiles)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
		writer.Header().Set("Content-Disposition", "attachment; filename=manax-tax-adapter-profiles.csv")
		_, _ = writer.Write([]byte(csvText))
		return
	}
	h.emit(request, "tax_adapter_profiles", http.StatusOK, "profiles="+itoa(len(profiles)))
	writeJSON(writer, http.StatusOK, map[string]any{"profiles": profiles})
}

// serveCommunicationSidecarDriverAPI returns readiness for the standalone Telegram sidecar wrapper.
func (h Handler) serveCommunicationSidecarDriverAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	readiness := comms.TelegramSidecarDriverReadiness()
	h.emit(request, "telegram_sidecar_driver", http.StatusOK, "ready="+boolText(readiness["ready"] == true))
	writeJSON(writer, http.StatusOK, map[string]any{"telegram_sidecar_driver": readiness})
}

// serveCommunicationCapabilityAuditAPI returns e-mail and Telegram readiness plus archive coverage.
func (h Handler) serveCommunicationCapabilityAuditAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.commsStore == nil {
		report := comms.BuildCommunicationCapabilityAudit(comms.Workspace{}, time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"communication_capability_audit": report, "init_error": h.commsStoreError})
		return
	}
	report, err := h.commsStore.BuildCommunicationCapabilityAudit()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "communication_capability_audit", http.StatusOK, "messages="+itoa(report.ArchivedMessages))
	writeJSON(writer, http.StatusOK, map[string]any{"communication_capability_audit": report})
}

func itoa(value int) string {
	return strconv.Itoa(value)
}

const deploymentReadinessTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} deployment readiness</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer107 deployment readiness</h1><p class="muted">This surface closes the remaining deployment integration gap: fixture capture runs, provider-specific webhook verifier profiles, WalletConnect chain policies, Telegram sidecar-driver readiness, communication capability audit, and country-specific tax adapter boundaries.</p><section class="grid"><article class="tile"><strong>Fixture capture</strong><span>Runs governed live/sandbox dispatches and persists redacted recorded fixtures.</span></article><article class="tile"><strong>Verifier bridge</strong><span>Profiles PayPal, Wise, Stripe, and exchange callback verification sidecars.</span></article><article class="tile"><strong>Telegram sidecar</strong><span>Ships a deployable sidecar wrapper with per-user session path isolation.</span></article><article class="tile"><strong>Tax adapters</strong><span>Separates evidence profiles from country-specific downstream adapters.</span></article></section><section class="card wide"><h2>Readiness reports</h2><div class="toolbar"><button id="load-comms" type="button">Communication audit</button><button id="load-sidecar" type="button">Telegram sidecar driver</button><button id="load-wallet" type="button">WalletConnect chain policies</button><button id="load-tax" type="button">Tax adapter profiles</button><button id="load-webhook" type="button">Webhook verifier profiles</button></div><pre id="readiness-out">Idle.</pre></section><section class="card wide"><h2>Provider fixture capture run</h2><p class="muted">Use dry-run first. Network capture requires MANAX_FIXTURE_CAPTURE_EXECUTION=enabled plus the normal direct-live provider gates.</p><form id="fixture-run" class="toolbar"><input id="fc-provider" value="binance"><input id="fc-op" value="exchange_order"><input id="fc-contract" placeholder="contract id"><input id="fc-symbol" placeholder="BTCUSDT"><input id="fc-side" value="buy"><input id="fc-order-type" value="market"><input id="fc-amount" placeholder="0.001"><input id="fc-env" value="sandbox"><input id="fc-fixture" placeholder="fixture set"><input id="fc-scopes" value="exchange.trade"><label><input id="fc-terms" type="checkbox"> terms</label><label><input id="fc-confirmed" type="checkbox"> confirmed</label><input id="fc-phrase" placeholder="APPLY"><label><input id="fc-dry" type="checkbox" checked> dry-run</label><label><input id="fc-submit" type="checkbox"> submit network</label><label><input id="fc-persist" type="checkbox"> persist</label><button type="submit">Run capture</button></form><pre id="fixture-out">Idle.</pre></section><section class="card wide"><h2>Webhook verifier bridge</h2><form id="webhook-bridge" class="toolbar"><input id="wb-provider" value="paypal"><input id="wb-env" value="sandbox"><input id="wb-event" placeholder="event type"><input id="wb-header" placeholder="header:value"><label><input id="wb-persist" type="checkbox"> persist</label><textarea id="wb-payload" placeholder="raw webhook payload"></textarea><textarea id="wb-preview" placeholder="payload preview"></textarea><button type="submit">Verify via bridge</button></form><pre id="webhook-bridge-out">Idle.</pre></section></main><script>
function v(id){return document.getElementById(id).value.trim()}function b(id){return document.getElementById(id).checked}function csv(id){return v(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jf(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('load-comms').onclick=async()=>{try{show('readiness-out',await jf('/manax/api/comms/capability-audit'))}catch(e){show('readiness-out',String(e))}};document.getElementById('load-sidecar').onclick=async()=>{try{show('readiness-out',await jf('/manax/api/comms/sidecar-driver'))}catch(e){show('readiness-out',String(e))}};document.getElementById('load-wallet').onclick=async()=>{try{show('readiness-out',await jf('/manax/api/live/walletconnect-chain-policies'))}catch(e){show('readiness-out',String(e))}};document.getElementById('load-tax').onclick=async()=>{try{show('readiness-out',await jf('/manax/api/crypto/tax-adapter-profiles'))}catch(e){show('readiness-out',String(e))}};document.getElementById('load-webhook').onclick=async()=>{try{show('readiness-out',await jf('/manax/api/live/webhook-verifier-profiles'))}catch(e){show('readiness-out',String(e))}};document.getElementById('fixture-run').onsubmit=async e=>{e.preventDefault();try{const dispatch={operation_kind:v('fc-op'),contract_id:v('fc-contract'),provider:v('fc-provider'),endpoint_mode:v('fc-env'),asset:'BTC',quote_asset:'USDT',symbol:v('fc-symbol'),side:v('fc-side'),order_type:v('fc-order-type'),amount:v('fc-amount'),granted_scopes:csv('fc-scopes'),terms_accepted:b('fc-terms'),confirmed:b('fc-confirmed'),confirmation_phrase:v('fc-phrase'),dry_run:b('fc-dry'),submit_network:b('fc-submit')};const body={default_environment:v('fc-env'),default_fixture_set_id:v('fc-fixture'),persist:b('fc-persist'),submit_network:b('fc-submit'),dry_run:b('fc-dry'),cases:[{provider:v('fc-provider'),operation_kind:v('fc-op'),environment:v('fc-env'),fixture_set_id:v('fc-fixture'),persist:b('fc-persist'),dispatch_request:dispatch}]};show('fixture-out',await jf('/manax/api/live/fixture-capture-runs',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(e){show('fixture-out',String(e))}};document.getElementById('webhook-bridge').onsubmit=async e=>{e.preventDefault();try{const headers={};const raw=v('wb-header');if(raw.includes(':')){const i=raw.indexOf(':');headers[raw.slice(0,i).trim()]=raw.slice(i+1).trim()}const body={provider:v('wb-provider'),environment:v('wb-env'),event_type:v('wb-event'),headers:headers,raw_payload:v('wb-payload'),payload_preview:v('wb-preview'),persist:b('wb-persist')};show('webhook-bridge-out',await jf('/manax/api/live/webhook-verifier-bridge',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}))}catch(e){show('webhook-bridge-out',String(e))}};
</script></body></html>`
