package manaxui

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoPnLPage renders the provider-snapshot based PnL attribution and fixture-validation workspace.
func (h Handler) serveCryptoPnLPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, cryptoPnLTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveCryptoProviderPnLAttributionAPI previews or persists deduplicated PnL attribution rows from provider fills.
func (h Handler) serveCryptoProviderPnLAttributionAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		rows, err := h.cryptoStore.ProviderPnLAttributions()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"provider_pnl_attributions": rows})
	case http.MethodPost:
		var body cryptoops.ProviderPnLAttributionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_pnl_request_json"})
			return
		}
		if strings.TrimSpace(body.Actor) == "" {
			body.Actor = "crypto_pwa"
		}
		result, err := h.cryptoStore.BuildProviderPnLAttributionLedger(body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_provider_pnl_attribution", http.StatusOK, "allowed="+boolString(result.Allowed)+" persisted="+boolString(result.Persisted))
		writeJSON(writer, http.StatusOK, map[string]any{"result": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoProviderFixturesAPI validates recorded provider balance/fill fixtures before adapter changes are trusted.
func (h Handler) serveCryptoProviderFixturesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var fixtures []cryptoops.ProviderSnapshotFixture
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4<<20)).Decode(&fixtures); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_provider_fixture_json"})
		return
	}
	report := cryptoops.ValidateProviderSnapshotFixtures(fixtures, time.Now().UTC())
	h.emit(request, "crypto_provider_fixture_validation", http.StatusOK, "passed="+boolString(report.Passed))
	writeJSON(writer, http.StatusOK, map[string]any{"report": report})
}

// cryptoPnLTemplate exposes PnL attribution, recorded provider fixture validation, and reconciliation readiness in the PWA shell.
const cryptoPnLTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} Provider PnL</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/crypto/reconciliation">Provider snapshots</a><a href="/manax/crypto/pnl">Provider PnL</a><a href="/manax/media/rag">Media RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Provider PnL attribution and fixture gates</h1><p class="muted">This page builds a no-secret realized cash-flow ledger from deduplicated provider fills. It does not fetch exchange data directly; use the provider snapshot worker or recorded fixtures first.</p><section class="grid" id="pnl-summary"></section><section class="card wide"><h2>Build attribution ledger</h2><p class="muted">Preview first. Persist only after the provider snapshot fixture checks pass and duplicate-fill warnings are understood.</p><div class="toolbar"><input id="pnl-provider" placeholder="provider optional"><input id="pnl-account" placeholder="exchange_account_id optional"><label><input id="pnl-persist" type="checkbox"> persist new rows</label><label><input id="pnl-rebuild" type="checkbox"> rebuild selected scope</label><button id="pnl-build" type="button">Build provider PnL attribution</button><button id="pnl-refresh" type="button">Refresh persisted rows</button></div><pre id="pnl-result">Idle.</pre></section><section class="card wide"><h2>Recorded provider fixture validation</h2><p class="muted">Use this gate for Binance/Kraken/KuCoin/Bybit/etc. JSON fixtures before trusting a provider-specific read-only adapter. Fixtures should include balances, fills, fees, timestamps, and duplicate-key expectations.</p><textarea id="provider-fixture-json" rows="14">[{"name":"kraken-btc-fill","expected_provider":"kraken","expected_balance_assets":["USDT","BTC"],"expected_fill_count":1,"require_fees":true,"require_timestamps":true,"snapshot":{"provider":"kraken","source":"recorded_fixture","observed_at":"2026-05-22T00:00:00Z","balances":[{"asset":"USDT","free":"400","total":"400"},{"asset":"BTC","free":"0.01","total":"0.01"}],"fills":[{"trade_time":"2026-05-22T00:00:01Z","symbol":"BTCUSDT","side":"buy","base_asset":"BTC","quote_asset":"USDT","filled_amount":"0.01","average_price":"60000","fee_amount":"0.6","fee_asset":"USDT","fill_id":"fixture-fill-1"}]}}]</textarea><button id="provider-fixture-run" type="button">Validate provider fixtures</button><pre id="provider-fixture-result">Idle.</pre></section><section class="card wide"><h2>Persisted attribution rows</h2><div id="pnl-list" class="grid"></div><details><summary>Raw PnL attribution ledger</summary><pre id="pnl-raw">Loading...</pre></details></section></main><script>
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function renderRows(j){const rows=j.provider_pnl_attributions||[];document.getElementById('pnl-summary').innerHTML=card('Persisted rows',esc(rows.length))+card('Unique fill keys',esc(new Set(rows.map(x=>x.fill_key_sha256).filter(Boolean)).size))+card('Providers',esc([...new Set(rows.map(x=>x.provider).filter(Boolean))].join(', ')||'none'));document.getElementById('pnl-list').innerHTML=rows.slice(0,100).map(x=>card((x.provider||'provider')+' '+(x.symbol||''),'<code>'+esc(x.id||'')+'</code><br>'+esc(x.side||'')+' base_delta='+esc(x.base_delta||'')+' quote_delta='+esc(x.quote_cash_delta||'')+' fee='+esc(x.fee_amount||'')+' '+esc(x.fee_asset||'')+'<br>fill_key=<code>'+esc((x.fill_key_sha256||'').slice(0,18))+'</code>')).join('')||card('No attribution rows','Build and persist attribution after provider snapshots are available.');document.getElementById('pnl-raw').textContent=JSON.stringify(j,null,2)}async function loadRows(){renderRows(await jsonFetch('/manax/api/crypto/provider-pnl-attribution'))}document.getElementById('pnl-refresh').onclick=()=>loadRows().catch(e=>{document.getElementById('pnl-raw').textContent=String(e)});document.getElementById('pnl-build').onclick=async()=>{try{const body={provider:document.getElementById('pnl-provider').value,exchange_account_id:document.getElementById('pnl-account').value,persist:document.getElementById('pnl-persist').checked,rebuild:document.getElementById('pnl-rebuild').checked,actor:'crypto_pwa'};const j=await jsonFetch('/manax/api/crypto/provider-pnl-attribution',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('pnl-result').textContent=JSON.stringify(j,null,2);await loadRows()}catch(e){document.getElementById('pnl-result').textContent=String(e)}};document.getElementById('provider-fixture-run').onclick=async()=>{try{const fixtures=JSON.parse(document.getElementById('provider-fixture-json').value);const j=await jsonFetch('/manax/api/crypto/provider-fixtures',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(fixtures)});document.getElementById('provider-fixture-result').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('provider-fixture-result').textContent=String(e)}};loadRows().catch(e=>{document.getElementById('pnl-raw').textContent=String(e)});
</script></body></html>`
