package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/wellness"
)

// serveCryptoSecretHygieneAPI returns a no-secrets custody hygiene report for wallets, exchanges, env references, and vault records.
func (h Handler) serveCryptoSecretHygieneAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.cryptoStore.BuildSecretHygieneReport()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"secret_hygiene_report": report})
}

// serveCryptoLivePreflightAPI validates a direct live exchange order intent without submitting it to an exchange.
func (h Handler) serveCryptoLivePreflightAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var preflight cryptoops.LiveExchangePreflightRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&preflight); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_crypto_live_preflight_json"})
		return
	}
	report, err := h.cryptoStore.BuildLiveExchangePreflight(preflight)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if !report.Allowed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "crypto_live_preflight", status, "provider="+report.Provider+" symbol="+report.Symbol+" allowed="+strconv.FormatBool(report.Allowed))
	writeJSON(writer, status, map[string]any{"live_preflight_report": report})
}

// serveCryptoStrategyGovernanceAPI summarizes strategy application modes, ledger failures, and local policy warnings.
func (h Handler) serveCryptoStrategyGovernanceAPI(writer http.ResponseWriter, request *http.Request) {
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "init_error": h.cryptoStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.cryptoStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"strategy_governance_report": cryptoops.BuildStrategyGovernanceReport(workspace, time.Now().UTC())})
}

// serveWellnessPage renders the non-diagnostic wellness and activity-rhythm dashboard.
func (h Handler) serveWellnessPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, wellnessTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveWellnessInsightsAPI returns heuristic wellbeing observations derived from local audit records.
func (h Handler) serveWellnessInsightsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	limit := 500
	if raw := strings.TrimSpace(request.URL.Query().Get("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= h.cfg.Auth.MaxLogEvents {
			limit = parsed
		}
	}
	timezone := strings.TrimSpace(request.URL.Query().Get("timezone"))
	events, err := TailJSONLines(h.cfg.Audit.LogFile, limit)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := wellness.BuildInsightReport(events, time.Now().UTC(), timezone)
	writeJSON(writer, http.StatusOK, map[string]any{"wellness_insights": report, "source": h.cfg.Audit.LogFile, "available": len(events)})
}

const wellnessTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Wellness Insights</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><a href="/manax/sign-out">Sign out</a></nav>
<main><h1>Non-diagnostic wellness and activity rhythm</h1><p class="muted">This dashboard uses local audit metadata and text-analysis labels to show workload, late-night activity, and stress-language signals. It does not diagnose diseases, mental conditions, substance use, or sleep disorders.</p><section class="card wide"><h2>Insight controls</h2><div class="toolbar"><input id="wellness-timezone" placeholder="IANA timezone, e.g. Europe/Chisinau"><input id="wellness-limit" placeholder="events limit" value="500"><button id="wellness-refresh" type="button">Refresh insights</button></div><section id="wellness-summary" class="summary">Loading...</section><div id="wellness-findings" class="grid"></div><details><summary>Raw non-diagnostic report</summary><pre id="wellness-raw">Loading...</pre></details></section></main><script>
function esc(v){return String(v==null?'':v).replace(/[&<>]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;'}[c]))}
function card(t,b){return '<article class="card"><h3>'+esc(t)+'</h3><p>'+b+'</p></article>'}
async function loadWellness(){const tz=document.getElementById('wellness-timezone').value;const limit=document.getElementById('wellness-limit').value||500;const r=await fetch('/manax/api/wellness/insights?limit='+encodeURIComponent(limit)+'&timezone='+encodeURIComponent(tz));const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const report=j.wellness_insights||{};document.getElementById('wellness-raw').textContent=JSON.stringify(report,null,2);document.getElementById('wellness-summary').innerHTML=card('Events',esc(report.event_count||0))+card('Timezone',esc(report.timezone||'UTC'))+card('Late night events',esc(report.late_night_events||0))+card('Longest quiet gap hours',esc(report.longest_quiet_gap_hours==null?'-':Number(report.longest_quiet_gap_hours).toFixed(1)))+'<p class="muted">'+esc(report.caveat||'')+'</p>';document.getElementById('wellness-findings').innerHTML=(report.findings||[]).map(f=>card((f.severity||'info')+' / '+(f.code||'finding'),esc(f.message||'')+'<br><span class="muted">'+esc((f.evidence||[]).join(', '))+'</span><br>'+esc(f.recommendation||''))).join('')||card('No findings','No findings were returned.')}
document.addEventListener('DOMContentLoaded',()=>{document.getElementById('wellness-refresh').onclick=()=>loadWellness().catch(e=>{document.getElementById('wellness-summary').textContent=String(e)});loadWellness().catch(e=>{document.getElementById('wellness-summary').textContent=String(e)})});
</script></body></html>`
