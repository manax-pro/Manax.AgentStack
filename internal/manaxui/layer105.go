package manaxui

import (
	"encoding/json"
	"net/http"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
)

// serveLiveOperationsPage renders the layer105 live-operation evidence and communication sidecar governance console.
func (h Handler) serveLiveOperationsPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, liveOperationsTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveLiveCapabilityMatrixAPI returns a compact readiness matrix for all live-capable operation families.
func (h Handler) serveLiveCapabilityMatrixAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildLiveCapabilityMatrix()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, report)
}

// serveProviderRecordedFixturesAPI imports redacted provider request/response fixtures for live-adapter schema gates.
func (h Handler) serveProviderRecordedFixturesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method == http.MethodGet {
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"provider_recorded_fixtures": workspace.ProviderRecordedFixtures})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.ProviderRecordedFixtureRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_recorded_fixture_json"})
		return
	}
	result, err := h.cryptoStore.RecordProviderFixture(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "provider_recorded_fixture", status, "provider="+result.Fixture.Provider+" operation="+result.Fixture.OperationKind)
	writeJSON(writer, status, map[string]any{"provider_recorded_fixture": result})
}

// serveProviderLifecycleEventsAPI imports webhook, settlement, refund, dispute, and reconciliation events.
func (h Handler) serveProviderLifecycleEventsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method == http.MethodGet {
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"provider_lifecycle_events": workspace.ProviderLifecycleEvents})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.ProviderLifecycleEventRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_lifecycle_event_json"})
		return
	}
	result, err := h.cryptoStore.RecordProviderLifecycleEvent(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "provider_lifecycle_event", status, "provider="+result.Event.Provider+" event="+result.Event.EventKind)
	writeJSON(writer, status, map[string]any{"provider_lifecycle_event": result})
}

// serveWalletBroadcastPoliciesAPI stores chain-specific simulation, gas, nonce, and broadcast controls for external signers.
func (h Handler) serveWalletBroadcastPoliciesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method == http.MethodGet {
		workspace, err := h.cryptoStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"wallet_broadcast_policies": workspace.WalletBroadcastPolicies})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.WalletBroadcastPolicyRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_wallet_broadcast_policy_json"})
		return
	}
	result, err := h.cryptoStore.UpsertWalletBroadcastPolicy(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if cryptoFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "wallet_broadcast_policy", status, "chain="+result.Policy.Chain+" signer="+result.Policy.ExternalSignerID)
	writeJSON(writer, status, map[string]any{"wallet_broadcast_policy": result})
}

// serveTaxLotProfileExportAPI renders the existing tax-lot report in CSV or Excel-compatible SpreadsheetML form.
func (h Handler) serveTaxLotProfileExportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildTaxLotExportReport(cryptoops.TaxLotExportRequest{Provider: request.URL.Query().Get("provider"), AccountID: request.URL.Query().Get("account_id"), Asset: request.URL.Query().Get("asset"), QuoteAsset: request.URL.Query().Get("quote_asset"), Jurisdiction: request.URL.Query().Get("jurisdiction")})
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	format := request.URL.Query().Get("format")
	if format == "excel" || format == "xml" || format == "xlsx" {
		writer.Header().Set("Content-Type", "application/vnd.ms-excel; charset=utf-8")
		writer.Header().Set("Content-Disposition", "attachment; filename=manax-tax-lots.xml")
		_, _ = writer.Write([]byte(cryptoops.ExportTaxLotSpreadsheetML(report)))
		return
	}
	csvText, err := cryptoops.ExportTaxLotCSV(report)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-tax-lots.csv")
	_, _ = writer.Write([]byte(csvText))
}

// serveCommunicationBridgePolicyAPI stores Telegram MTProto sidecar rate-limit and session isolation controls.
func (h Handler) serveCommunicationBridgePolicyAPI(writer http.ResponseWriter, request *http.Request) {
	if h.commsStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "comms_store_disabled", "init_error": h.commsStoreError})
		return
	}
	if request.Method == http.MethodGet {
		workspace, err := h.commsStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"telegram_bridge_policies": workspace.TelegramBridgePolicies})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body comms.TelegramBridgePolicyRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_telegram_bridge_policy_json"})
		return
	}
	result, err := h.commsStore.UpsertTelegramBridgePolicy(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if commsResultFindingHasBlocker(result.Findings) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "telegram_bridge_policy", status, "bridge="+result.Policy.BridgeID)
	writeJSON(writer, status, map[string]any{"telegram_bridge_policy": result})
}

// serveCommunicationCoverageAPI returns e-mail and Telegram operation coverage for UI parity review.
func (h Handler) serveCommunicationCoverageAPI(writer http.ResponseWriter, request *http.Request) {
	if h.commsStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "comms_store_disabled", "init_error": h.commsStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.commsStore.BuildCommunicationCoverage()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, report)
}

func commsResultFindingHasBlocker(findings []comms.Finding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

const liveOperationsTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} live operation evidence</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live">Live adapters</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/comms">Communications</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Layer105 live operations, provider fixtures, webhooks, and sidecar policies</h1><p class="muted">This page closes the UI gap for recorded fixtures, sandbox/response evidence, webhook/settlement/refund/dispute/reconciliation ledgers, chain-specific wallet broadcast policy, Telegram sidecar flood-wait/session isolation, and jurisdiction-labeled CSV/Excel tax exports. Secrets remain in env/vault/sidecar state.</p><section class="grid" id="live105-summary"></section><section class="card wide"><h2>Live capability matrix</h2><button id="cap-load" type="button">Load capability matrix</button><pre id="cap-out">Idle.</pre></section><section class="card wide"><h2>Recorded provider fixture</h2><form id="fixture-form" class="toolbar"><input id="fix-provider" placeholder="provider"><input id="fix-op" placeholder="operation kind"><input id="fix-env" placeholder="environment"><input id="fix-set" placeholder="fixture set id"><input id="fix-status" value="active"><label><input id="fix-persist" type="checkbox" checked> persist</label><textarea id="fix-request" placeholder="redacted request preview"></textarea><textarea id="fix-response" placeholder="redacted response preview"></textarea><button type="submit">Record fixture</button></form><pre id="fixture-out">Idle.</pre></section><section class="card wide"><h2>Provider lifecycle event</h2><form id="event-form" class="toolbar"><input id="event-provider" placeholder="provider"><select id="event-kind"><option value="webhook">webhook</option><option value="settlement">settlement</option><option value="refund">refund</option><option value="dispute">dispute</option><option value="reconciliation">reconciliation</option></select><input id="event-type" placeholder="provider event type"><input id="event-env" placeholder="environment"><input id="event-ref" placeholder="external reference"><input id="event-finop" placeholder="financial operation id"><input id="event-dispatch" placeholder="direct dispatch id"><input id="event-action" placeholder="action id"><input id="event-amount" placeholder="amount"><input id="event-currency" placeholder="currency"><input id="event-status" value="accepted"><label><input id="event-verified" type="checkbox"> signature verified</label><label><input id="event-persist" type="checkbox" checked> persist</label><textarea id="event-payload" placeholder="redacted payload preview"></textarea><button type="submit">Record lifecycle event</button></form><pre id="event-out">Idle.</pre></section><section class="card wide"><h2>WalletConnect / hardware wallet broadcast policy</h2><form id="wallet-policy-form" class="toolbar"><input id="wallet-chain" placeholder="chain"><input id="wallet-kind" value="walletconnect"><input id="wallet-signer" placeholder="external signer id"><input id="wallet-simulation" value="required"><input id="wallet-broadcast" value="external_bridge"><input id="wallet-gas" placeholder="gas policy id"><input id="wallet-nonce" placeholder="nonce policy id"><input id="wallet-ops" value="withdrawal,staking_transaction,smart_contract_call"><label><input id="wallet-contracts" type="checkbox" checked> contract calls</label><label><input id="wallet-approvals" type="checkbox"> token approvals</label><input id="wallet-status" value="active"><button type="submit">Save wallet policy</button></form><pre id="wallet-policy-out">Idle.</pre></section><section class="card wide"><h2>Telegram sidecar policy and coverage</h2><form id="tg-policy-form" class="toolbar"><input id="tg-bridge" placeholder="bridge id"><input id="tg-session" value="per_user"><select id="tg-flood"><option value="block">block</option><option value="queue">queue</option></select><input id="tg-send" type="number" value="3"><input id="tg-reads" type="number" value="20"><input id="tg-joins" type="number" value="10"><input id="tg-peers" placeholder="peer allowlist CSV"><input id="tg-status" value="active"><button type="submit">Save Telegram policy</button></form><button id="comms-coverage" type="button">Load comms coverage</button><pre id="tg-out">Idle.</pre></section><section class="card wide"><h2>Tax-lot export profiles</h2><form id="tax-form" class="toolbar"><input id="tax-provider" placeholder="provider"><input id="tax-account" placeholder="account id"><input id="tax-asset" placeholder="asset"><input id="tax-quote" placeholder="quote asset"><input id="tax-jurisdiction" placeholder="jurisdiction"><select id="tax-format"><option value="csv">csv</option><option value="excel">excel</option></select><button type="submit">Download tax export</button></form><pre id="tax-out">CSV and Excel-compatible XML export uses the same normalized tax-lot evidence report.</pre></section></main><script>
function v(id){return document.getElementById(id).value.trim()}function b(id){return document.getElementById(id).checked}function csv(id){return v(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jf(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}document.getElementById('cap-load').onclick=async()=>{try{show('cap-out',await jf('/manax/api/live/capability-matrix'))}catch(e){show('cap-out',String(e))}};document.getElementById('fixture-form').onsubmit=async e=>{e.preventDefault();try{show('fixture-out',await jf('/manax/api/live/recorded-fixtures',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({provider:v('fix-provider'),operation_kind:v('fix-op'),environment:v('fix-env'),fixture_set_id:v('fix-set'),status:v('fix-status'),request_preview:v('fix-request'),response_preview:v('fix-response'),persist:b('fix-persist')})}))}catch(err){show('fixture-out',String(err))}};document.getElementById('event-form').onsubmit=async e=>{e.preventDefault();try{show('event-out',await jf('/manax/api/live/lifecycle-events',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({provider:v('event-provider'),event_kind:v('event-kind'),event_type:v('event-type'),environment:v('event-env'),external_reference:v('event-ref'),related_financial_operation_id:v('event-finop'),related_direct_dispatch_id:v('event-dispatch'),related_action_id:v('event-action'),amount:v('event-amount'),currency:v('event-currency'),status:v('event-status'),signature_verified:b('event-verified'),payload_preview:v('event-payload'),persist:b('event-persist')})}))}catch(err){show('event-out',String(err))}};document.getElementById('wallet-policy-form').onsubmit=async e=>{e.preventDefault();try{show('wallet-policy-out',await jf('/manax/api/live/wallet-broadcast-policies',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({chain:v('wallet-chain'),wallet_kind:v('wallet-kind'),external_signer_id:v('wallet-signer'),simulation_mode:v('wallet-simulation'),broadcast_mode:v('wallet-broadcast'),gas_policy_id:v('wallet-gas'),nonce_policy_id:v('wallet-nonce'),allowed_operations:csv('wallet-ops'),allow_contract_calls:b('wallet-contracts'),allow_token_approvals:b('wallet-approvals'),status:v('wallet-status')})}))}catch(err){show('wallet-policy-out',String(err))}};document.getElementById('tg-policy-form').onsubmit=async e=>{e.preventDefault();try{show('tg-out',await jf('/manax/api/comms/telegram-bridge-policy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({bridge_id:v('tg-bridge'),session_isolation_mode:v('tg-session'),flood_wait_mode:v('tg-flood'),min_send_interval_seconds:Number(v('tg-send')||3),max_reads_per_minute:Number(v('tg-reads')||20),max_joins_per_day:Number(v('tg-joins')||10),peer_allowlist:csv('tg-peers'),status:v('tg-status')})}))}catch(err){show('tg-out',String(err))}};document.getElementById('comms-coverage').onclick=async()=>{try{show('tg-out',await jf('/manax/api/comms/coverage'))}catch(e){show('tg-out',String(e))}};document.getElementById('tax-form').onsubmit=e=>{e.preventDefault();const q=new URLSearchParams({provider:v('tax-provider'),account_id:v('tax-account'),asset:v('tax-asset'),quote_asset:v('tax-quote'),jurisdiction:v('tax-jurisdiction'),format:v('tax-format')});location.href='/manax/api/crypto/tax-lot-export-profile?'+q.toString()};document.getElementById('live105-summary').innerHTML='<article class="tile"><strong>Layer</strong><span>layer105 provider evidence and sidecar governance</span></article><article class="tile"><strong>Live operations</strong><span>payments, high-risk checkout, remittance, exchange orders, withdrawals, staking, smart contracts</span></article><article class="tile"><strong>Communications</strong><span>SMTP plus Telegram sidecar policy and archive coverage</span></article>';
</script></body></html>`
