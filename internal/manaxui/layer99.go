package manaxui

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
)

// serveCryptoReadinessPage renders the live-readiness wizard for provider snapshots, PnL, portfolio, and auto-trading gates.
func (h Handler) serveCryptoReadinessPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, cryptoReadinessTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveCryptoLiveReadinessAPI returns a no-secret provider readiness matrix for direct-live trading.
func (h Handler) serveCryptoLiveReadinessAPI(writer http.ResponseWriter, request *http.Request) {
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
	query := request.URL.Query()
	report := cryptoops.BuildProviderOperationalReadinessReport(workspace, cryptoops.ProviderOperationalReadinessRequest{Provider: query.Get("provider"), EndpointMode: query.Get("endpoint_mode")}, time.Now().UTC())
	writeJSON(writer, http.StatusOK, map[string]any{"live_readiness": report})
}

// serveCryptoPnLCostBasisAPI builds FIFO, LIFO, or average-cost attribution over persisted or supplied provider PnL rows.
func (h Handler) serveCryptoPnLCostBasisAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		query := request.URL.Query()
		body := cryptoops.ProviderPnLCostBasisRequest{Provider: query.Get("provider"), ExchangeAccountID: query.Get("exchange_account_id"), BaseAsset: query.Get("base_asset"), QuoteAsset: query.Get("quote_asset"), Mode: query.Get("mode"), IncludeOpenLots: query.Get("include_open_lots") == "true", MarkPrices: parseCostBasisMarkPrices(query.Get("mark_prices"))}
		result, err := h.cryptoStore.BuildProviderPnLCostBasisReport(body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"pnl_cost_basis": result})
	case http.MethodPost:
		var body cryptoops.ProviderPnLCostBasisRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_pnl_cost_basis_json"})
			return
		}
		result, err := h.cryptoStore.BuildProviderPnLCostBasisReport(body)
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "crypto_pnl_cost_basis", http.StatusOK, "reports="+boolString(len(result.AssetReports) > 0))
		writeJSON(writer, http.StatusOK, map[string]any{"pnl_cost_basis": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func parseCostBasisMarkPrices(value string) map[string]string {
	out := map[string]string{}
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.ToUpper(strings.TrimSpace(parts[0]))
		price := strings.TrimSpace(parts[1])
		if key != "" && price != "" {
			out[key] = price
		}
	}
	return out
}

// cryptoReadinessTemplate exposes the metadata-to-auto-trading readiness workflow in the no-build PWA shell.
const cryptoReadinessTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} crypto readiness</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/crypto/reconciliation">Provider snapshots</a><a href="/manax/crypto/pnl">Provider PnL</a><a href="/manax/crypto/readiness">Trading readiness wizard</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Trading readiness wizard</h1><p class="muted">Wizard sequence: metadata -> provider snapshot -> fixture gate -> PnL attribution -> cost basis -> portfolio state -> auto-trading readiness. The page is intentionally no-secret and only renders local readiness, persisted attribution, and missing controls.</p><section class="grid" id="readiness-summary"></section><section class="card wide"><h2>Provider readiness</h2><p class="muted">Use this matrix before enabling direct-live or auto-trading. Restricted providers are blocked even when archived signing code exists for old fixture replay.</p><div class="toolbar"><input id="readiness-provider" placeholder="provider optional"><select id="readiness-endpoint"><option value="sandbox">sandbox</option><option value="production">production</option></select><button id="readiness-refresh" type="button">Refresh readiness</button></div><div id="readiness-list" class="grid"></div><details><summary>Raw readiness JSON</summary><pre id="readiness-raw">Loading...</pre></details></section><section class="card wide"><h2>Cost-basis attribution</h2><p class="muted">Builds FIFO, LIFO, or average-cost realized/unrealized PnL from persisted provider attribution rows. Mark prices are operator-supplied and never fetched inside this page.</p><div class="toolbar"><input id="basis-provider" placeholder="provider optional"><input id="basis-account" placeholder="exchange_account_id optional"><input id="basis-base" placeholder="base asset optional"><input id="basis-quote" placeholder="quote asset optional"><select id="basis-mode"><option value="fifo">FIFO</option><option value="lifo">LIFO</option><option value="average_cost">Average cost</option></select><input id="basis-marks" placeholder="mark prices: BTC=65000,ETHUSDT=3200"><label><input id="basis-lots" type="checkbox"> include open lots</label><button id="basis-build" type="button">Build cost-basis report</button></div><div id="basis-list" class="grid"></div><details open><summary>Raw cost-basis JSON</summary><pre id="basis-raw">Idle.</pre></details></section><section class="card wide"><h2>Operator checklist</h2><ol><li>Register exchange metadata and direct-live capability boundaries.</li><li>Pull or import a read-only provider snapshot.</li><li>Run recorded provider fixture gates for fills, fees, timestamps, and duplicate keys.</li><li>Build provider PnL attribution, then run FIFO/LIFO/average-cost attribution.</li><li>Confirm portfolio state, rate-limit assumptions, precision filters, min-notional checks, fee model, and drawdown kill-switches.</li><li>Only then run paper or manual-review auto-trading. Production live submission still requires explicit server-side kill-switch acceptance.</li></ol><code>manax-shell-v99</code></section></main><script>
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function renderReadiness(j){const r=j.live_readiness||{};const rows=r.rows||[];const summary=r.summary||{};document.getElementById('readiness-summary').innerHTML=card('Providers',esc(summary.total||0))+card('Ready',esc(summary.ready||0))+card('Restricted',esc(summary.restricted||0))+card('Manual review',esc(summary.manual_review||0));document.getElementById('readiness-list').innerHTML=rows.map(x=>card((x.display_name||x.provider)+' / '+x.policy_status,'direct_live='+esc(x.direct_live_client)+' lifecycle='+esc(x.lifecycle_client)+' sandbox='+esc(x.sandbox_supported)+'<br>accounts='+esc(x.active_accounts||0)+'/'+esc(x.accounts||0)+' metadata='+esc(x.metadata_rows||0)+'<br><b>Missing:</b> '+esc((x.missing_controls||[]).join(', ')||'none'))).join('')||card('No providers','No manifest rows matched the filter.');document.getElementById('readiness-raw').textContent=JSON.stringify(j,null,2)}async function loadReadiness(){const p=new URLSearchParams();p.set('provider',document.getElementById('readiness-provider').value);p.set('endpoint_mode',document.getElementById('readiness-endpoint').value);renderReadiness(await jsonFetch('/manax/api/crypto/live-readiness?'+p.toString()))}function renderBasis(j){const r=j.pnl_cost_basis||{};const rows=r.asset_reports||[];document.getElementById('basis-list').innerHTML=rows.map(x=>card(x.asset+'/'+x.quote_asset,'mode='+esc(x.mode)+'<br>realized='+esc(x.realized_pnl)+' unrealized='+esc(x.unrealized_pnl||'n/a')+'<br>remaining='+esc(x.remaining_quantity)+' cost='+esc(x.cost_basis)+'<br>findings='+(x.findings||[]).map(f=>esc(f.code)).join(', '))).join('')||card('No cost-basis rows','Persist provider PnL attribution first or POST rows directly to the API.');document.getElementById('basis-raw').textContent=JSON.stringify(j,null,2)}async function buildBasis(){const p=new URLSearchParams();p.set('provider',document.getElementById('basis-provider').value);p.set('exchange_account_id',document.getElementById('basis-account').value);p.set('base_asset',document.getElementById('basis-base').value);p.set('quote_asset',document.getElementById('basis-quote').value);p.set('mode',document.getElementById('basis-mode').value);p.set('mark_prices',document.getElementById('basis-marks').value);p.set('include_open_lots',document.getElementById('basis-lots').checked?'true':'false');renderBasis(await jsonFetch('/manax/api/crypto/pnl-cost-basis?'+p.toString()))}document.getElementById('readiness-refresh').onclick=()=>loadReadiness().catch(e=>{document.getElementById('readiness-raw').textContent=String(e)});document.getElementById('basis-build').onclick=()=>buildBasis().catch(e=>{document.getElementById('basis-raw').textContent=String(e)});loadReadiness().catch(e=>{document.getElementById('readiness-raw').textContent=String(e)});
</script></body></html>`
