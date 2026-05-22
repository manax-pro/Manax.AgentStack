package manaxui

import (
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
	"manax/agent-stack/internal/media"
)

// serveDeploymentPreflightPage renders the layer108 cross-domain deployment-readiness console.
func (h Handler) serveDeploymentPreflightPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, deploymentPreflightTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveDeploymentReadinessAPI returns a cross-domain readiness matrix for live finance, crypto, comms, wallet, media, and accounting deployment.
func (h Handler) serveDeploymentReadinessAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildDeploymentReadinessReport()
	h.emit(request, "deployment_readiness", http.StatusOK, "items="+itoa(len(report.Items))+" ready="+itoa(report.Summary[deployment.StatusReady]))
	writeJSON(writer, http.StatusOK, map[string]any{"deployment_readiness": report})
}

// serveDeploymentEnvChecklistAPI exports the deployment-readiness environment checklist as CSV.
func (h Handler) serveDeploymentEnvChecklistAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildDeploymentReadinessReport()
	csvText, err := deployment.ExportEnvChecklistCSV(report)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer108-deployment-env-checklist.csv")
	_, _ = writer.Write([]byte(csvText))
}

// buildDeploymentReadinessReport collects no-secret snapshots from all enabled Manax stores before building the deployment report.
func (h Handler) buildDeploymentReadinessReport() deployment.ReadinessReport {
	cryptoWorkspace := cryptoops.Workspace{}
	if h.cryptoStore != nil {
		if snapshot, err := h.cryptoStore.Snapshot(); err == nil {
			cryptoWorkspace = snapshot
		}
	}
	commsWorkspace := comms.Workspace{}
	if h.commsStore != nil {
		if snapshot, err := h.commsStore.Snapshot(); err == nil {
			commsWorkspace = snapshot
		}
	}
	mediaWorkspace := media.Workspace{}
	voiceReadiness := media.VoiceReadiness{}
	if h.mediaStore != nil {
		voiceReadiness = h.mediaStore.Readiness()
		if snapshot, err := h.mediaStore.Snapshot(); err == nil {
			mediaWorkspace = snapshot
		}
	}
	return deployment.BuildReadinessReport(cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, time.Now().UTC())
}

const deploymentPreflightTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} deployment preflight</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer108 deployment preflight</h1><p class="muted">Cross-domain readiness for live payments, high-risk checkout gates, remittance, exchange orders, withdrawals, staking, smart-contract signing handoff, e-mail, Telegram, media uploads, ASR/VAD/diarization, RAG, webhooks, WalletConnect, and accounting export. Values are checked as present/absent only; secrets are never rendered.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Readiness matrix</h2><div class="toolbar"><select id="status"><option value="">all statuses</option><option value="ready">ready</option><option value="partial">partial</option><option value="missing">missing</option><option value="blocked">blocked</option></select><input id="query" placeholder="filter area, capability, env"><button id="refresh" type="button">Refresh</button><a class="button" href="/manax/api/deployment/env-checklist">Download env checklist CSV</a></div><div id="items" class="grid"></div></section><section class="card wide"><h2>Live operation coverage</h2><div id="ops" class="grid"></div></section><section class="card wide"><h2>Operator next actions</h2><ol id="actions"></ol></section><section class="card wide"><h2>Safety boundary</h2><ul id="boundary"></ul></section><details><summary>Raw report</summary><pre id="raw">Loading.</pre></details></main><script>
let report=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function render(){const q=document.getElementById('query').value.toLowerCase();const st=document.getElementById('status').value;const items=(report.items||[]).filter(x=>(!st||x.status===st)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('summary').innerHTML=Object.entries(report.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('generated',esc(report.generated_at));document.getElementById('items').innerHTML=items.map(x=>card(x.area+' / '+x.status,'<b>'+esc(x.label||x.capability)+'</b><br><code>'+esc(x.capability)+'</code><br>evidence: '+esc(x.evidence_count||0)+'<br><span class="muted">utility '+esc(x.utility)+' / risk '+esc(x.risk)+'</span><br>'+((x.findings||[]).map(f=>'<span class="warn">'+esc(f)+'</span>').join('<br>'))+'<details><summary>env</summary><pre>'+esc(JSON.stringify(x.required_env||[],null,2))+'</pre></details>')).join('')||card('No items','Adjust filters.');document.getElementById('ops').innerHTML=(report.live_operation_coverage||[]).map(x=>card(x.operation+(x.ready?' / ready':' / not ready'),'providers: '+esc((x.providers||[]).join(', '))+'<br>contracts: '+esc(x.contract_count)+'<br>fixtures: '+esc(x.fixture_count))).join('');document.getElementById('actions').innerHTML=(report.operator_next_actions||[]).map(x=>'<li>'+esc(x)+'</li>').join('')||'<li>No pending actions reported.</li>';document.getElementById('boundary').innerHTML=(report.safety_boundary||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(report,null,2)}async function load(){const r=await fetch('/manax/api/deployment/readiness');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));report=j.deployment_readiness||j;render()}document.getElementById('refresh').onclick=()=>load().catch(e=>{document.getElementById('raw').textContent=String(e)});document.getElementById('query').oninput=render;document.getElementById('status').onchange=render;load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
