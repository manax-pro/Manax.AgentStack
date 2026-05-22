package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoReconciliationPage renders the advanced provider balance/fill reconciliation workspace.
func (h Handler) serveCryptoReconciliationPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, cryptoReconciliationTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveCryptoProviderSnapshotsAPI lists and ingests no-secret provider balance/fill snapshots.
func (h Handler) serveCryptoProviderSnapshotsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"provider_snapshots": workspace.ProviderAccountSnapshots, "readiness": cryptoops.BuildProviderSnapshotReadiness(), "workspace": workspace.Summary()})
	case http.MethodPost, http.MethodPut:
		var body cryptoops.ProviderSnapshotIngestionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_snapshot_json"})
			return
		}
		if strings.TrimSpace(body.Actor) == "" {
			body.Actor = "crypto_pwa"
		}
		result, err := h.cryptoStore.IngestProviderAccountSnapshot(body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_provider_snapshot_ingest", http.StatusOK, "allowed="+boolString(result.Allowed)+" persisted="+boolString(result.Persisted)+" duplicates="+strconv.Itoa(result.DuplicateFills))
		writeJSON(writer, http.StatusOK, map[string]any{"result": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoProviderSnapshotPullAPI runs a deployment-owned read-only provider snapshot command when enabled.
func (h Handler) serveCryptoProviderSnapshotPullAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]any{"readiness": cryptoops.BuildProviderSnapshotReadiness()})
	case http.MethodPost:
		var body cryptoops.ProviderSnapshotPullRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_snapshot_pull_json"})
			return
		}
		if strings.TrimSpace(body.Actor) == "" {
			body.Actor = "crypto_pwa"
		}
		result, err := h.cryptoStore.RunProviderSnapshotPull(request.Context(), body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_provider_snapshot_pull", http.StatusOK, "allowed="+boolString(result.Allowed)+" submitted="+boolString(result.Submitted)+" provider="+result.Provider)
		writeJSON(writer, http.StatusOK, map[string]any{"result": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// cryptoReconciliationTemplate renders provider snapshot ingestion, command-backed pull readiness, and portfolio update controls.
const cryptoReconciliationTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} Provider reconciliation</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/crypto/reconciliation">Provider snapshots</a><a href="/manax/media/rag">Media RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Provider balance/fill reconciliation pull</h1><p class="muted">Read-only account snapshots are pulled only by server-side deployment commands. Browser users can review readiness, ingest no-secret fixtures, persist balance/fill snapshots, and optionally apply balances as a portfolio state for the auto-trading kernel.</p><section class="grid" id="snapshot-summary"></section><section class="card wide"><h2>Worker readiness</h2><p class="muted">Use a read-only exchange key. Withdrawal permissions must remain disabled. The command must emit one <code>ProviderAccountSnapshot</code> JSON object.</p><pre id="snapshot-readiness">Loading...</pre></section><section class="card wide"><h2>Run read-only backend pull</h2><div class="toolbar"><input id="pull-provider" placeholder="provider, e.g. kraken"><input id="pull-account" placeholder="exchange_account_id optional"><select id="pull-endpoint"><option value="sandbox">sandbox</option><option value="production">production</option></select><input id="pull-quote" placeholder="quote asset" value="USDT"><label><input id="pull-persist" type="checkbox" checked> persist snapshot</label><label><input id="pull-apply" type="checkbox" checked> apply balances to portfolio</label><label><input id="pull-dry" type="checkbox"> dry-run readiness only</label><button id="pull-run" type="button">Run provider pull</button></div><pre id="pull-result">Idle.</pre></section><section class="card wide"><h2>Manual / fixture snapshot ingestion</h2><p class="muted">Use this for recorded exchange fixtures. The payload is still no-secret: balances, fills, provider ids, timestamps and bounded findings only.</p><textarea id="snapshot-json" rows="12">{"snapshot":{"provider":"kraken","exchange_account_id":"","balances":[{"asset":"USDT","free":"1000","total":"1000"}],"fills":[{"symbol":"BTCUSDT","side":"buy","base_asset":"BTC","quote_asset":"USDT","filled_amount":"0.01","average_price":"60000","fee_amount":"0.6","fill_id":"fixture-fill-1"}]},"persist":false,"apply_portfolio_state":false,"quote_asset":"USDT","actor":"crypto_pwa"}</textarea><button id="snapshot-ingest" type="button">Validate / ingest snapshot</button><pre id="snapshot-ingest-result">Idle.</pre></section><section class="card wide"><h2>Persisted snapshots</h2><button id="snapshot-refresh" type="button">Refresh snapshots</button><div id="snapshot-list" class="grid"></div><details><summary>Raw snapshot ledger</summary><pre id="snapshot-raw">Loading...</pre></details></section></main><script>
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}function card(title,body){return '<article class="tile"><strong>'+esc(title)+'</strong><span>'+body+'</span></article>'}function renderSnapshots(j){const rows=j.provider_snapshots||[];document.getElementById('snapshot-readiness').textContent=JSON.stringify(j.readiness||{},null,2);document.getElementById('snapshot-summary').innerHTML=card('Snapshots',esc(rows.length))+card('Worker enabled',esc((j.readiness||{}).worker_enabled))+card('Command configured',esc((j.readiness||{}).command_configured))+card('Workspace version',esc(((j.workspace||{}).version)||''));document.getElementById('snapshot-list').innerHTML=rows.map(x=>card((x.provider||'provider')+' '+(x.status||''),'<code>'+esc(x.id||'')+'</code><br>balances='+esc((x.balances||[]).length)+' fills='+esc((x.fills||[]).length)+' duplicate-safe digest=<code>'+esc((x.payload_digest_sha256||'').slice(0,16))+'</code><br>'+esc(x.observed_at||x.created_at||''))).join('')||card('No snapshots','Run a backend pull or ingest a fixture.');document.getElementById('snapshot-raw').textContent=JSON.stringify(j,null,2)}async function loadSnapshots(){renderSnapshots(await jsonFetch('/manax/api/crypto/provider-snapshots'))}document.getElementById('snapshot-refresh').onclick=()=>loadSnapshots().catch(e=>{document.getElementById('snapshot-raw').textContent=String(e)});document.getElementById('snapshot-ingest').onclick=async()=>{try{const body=JSON.parse(document.getElementById('snapshot-json').value);const j=await jsonFetch('/manax/api/crypto/provider-snapshots',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('snapshot-ingest-result').textContent=JSON.stringify(j,null,2);await loadSnapshots()}catch(e){document.getElementById('snapshot-ingest-result').textContent=String(e)}};document.getElementById('pull-run').onclick=async()=>{try{const body={provider:document.getElementById('pull-provider').value,exchange_account_id:document.getElementById('pull-account').value,endpoint_mode:document.getElementById('pull-endpoint').value,quote_asset:document.getElementById('pull-quote').value||'USDT',persist:document.getElementById('pull-persist').checked,apply_portfolio_state:document.getElementById('pull-apply').checked,dry_run:document.getElementById('pull-dry').checked,actor:'crypto_pwa'};const j=await jsonFetch('/manax/api/crypto/provider-snapshots/pull',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('pull-result').textContent=JSON.stringify(j,null,2);await loadSnapshots()}catch(e){document.getElementById('pull-result').textContent=String(e)}};loadSnapshots().catch(e=>{document.getElementById('snapshot-raw').textContent=String(e)});
</script></body></html>`

// layer97Now is kept as a package-private seam for tests that need a stable import of this layer file.
func layer97Now() time.Time { return time.Now().UTC() }
