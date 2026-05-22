package manaxui

import (
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
	"manax/agent-stack/internal/media"
)

// serveOperatorActivationPage renders the layer111 activation gate report for live operations and sidecar workflows.
func (h Handler) serveOperatorActivationPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorActivationTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorActivationAPI returns machine-readable pass, warning, and blocker decisions for live activation.
func (h Handler) serveOperatorActivationAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorActivationReport()
	h.emit(request, "operator_activation_gates", http.StatusOK, "operations="+itoa(len(report.LiveOperations))+" controls="+itoa(len(report.Controls)))
	writeJSON(writer, http.StatusOK, map[string]any{"activation_gates": report})
}

// serveOperatorActivationMarkdownAPI exports the current activation gate report as a Markdown runbook.
func (h Handler) serveOperatorActivationMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorActivationReport()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer111-activation-gates.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorActivationReportMarkdown(report)))
}

// buildOperatorActivationReport snapshots no-secret workspaces and evaluates layer111 activation gates.
func (h Handler) buildOperatorActivationReport() deployment.OperatorActivationReport {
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
	now := time.Now().UTC()
	readiness := deployment.BuildReadinessReport(cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
	return deployment.BuildOperatorActivationReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const operatorActivationTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} activation gates</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer111 operator activation gates</h1><p class="muted">Machine-readable pass, warn, and block decisions for live payments, restricted checkout, remittance, exchange orders, withdrawals, staking, smart-contract handoff, e-mail, Telegram, media/RAG, webhooks, wallet bridges, auto-trading, and UI hardening. This page is an activation gate, not a provider credential store.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Live operation gates</h2><div class="toolbar"><select id="operation-status"><option value="">all statuses</option><option value="pass">pass</option><option value="warn">warn</option><option value="block">block</option></select><input id="operation-query" placeholder="filter operation, provider, contract, blocker"><button id="refresh" type="button">Refresh</button><a class="button" href="/manax/api/deployment/activation-gates.md">Download activation runbook</a></div><div id="operations" class="grid"></div></section><section class="card wide"><h2>Cross-cutting controls</h2><div id="controls" class="grid"></div></section><section class="card wide"><h2>Implementation slices</h2><div id="slices" class="grid"></div></section><section class="card wide"><h2>UI hardening actions</h2><ul id="ui-actions"></ul></section><section class="card wide"><h2>Prohibited shortcuts</h2><ul id="prohibited"></ul></section><details><summary>Raw activation report</summary><pre id="raw">Loading.</pre></details></main><script>
let activation=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(x)+'</li>').join(''))+'</ul>'}function details(title,xs){return (xs&&xs.length)?'<details><summary>'+esc(title)+'</summary>'+list(xs)+'</details>':''}function render(){const q=document.getElementById('operation-query').value.toLowerCase();const status=document.getElementById('operation-status').value;const operations=(activation.live_operations||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('summary').innerHTML=Object.entries(activation.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(activation.layer))+card('generated',esc(activation.generated_at));document.getElementById('operations').innerHTML=operations.map(x=>card(x.operation+' / '+x.status,'external dispatch: <b>'+esc(x.external_dispatch_allowed)+'</b><br>code surface: '+esc(x.code_surface_present)+' / report ready: '+esc(x.deployment_ready_from_report)+'<br><code>'+esc((x.providers||[]).join(', '))+'</code>'+details('contracts',x.active_contract_ids)+details('fixtures',x.fixture_ids)+details('wallet policies',x.wallet_policy_ids)+details('blockers',x.blocking_controls)+details('warnings',x.warnings)+details('acceptance',x.acceptance_criteria))).join('')||card('No operations','Adjust filters.');document.getElementById('controls').innerHTML=(activation.controls||[]).map(x=>card(x.area+' / '+x.status,'<b>'+esc(x.label)+'</b><br>utility '+esc(x.utility)+' / risk '+esc(x.risk)+' / evidence '+esc(x.evidence_count||0)+details('findings',x.findings)+details('acceptance',x.acceptance_criteria))).join('');document.getElementById('slices').innerHTML=(activation.implementation_slices||[]).map(x=>card(x.area+' / '+x.utility+' / '+x.risk,'<b>'+esc(x.objective)+'</b>'+details('files',x.candidate_files)+details('acceptance',x.acceptance_criteria)+details('regression risks',x.regression_risks))).join('');document.getElementById('ui-actions').innerHTML=(activation.ui_hardening_actions||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('prohibited').innerHTML=(activation.prohibited_shortcuts||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(activation,null,2)}async function load(){const r=await fetch('/manax/api/deployment/activation-gates');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));activation=j.activation_gates||j;render()}document.getElementById('refresh').onclick=()=>load().catch(e=>{document.getElementById('raw').textContent=String(e)});document.getElementById('operation-query').oninput=render;document.getElementById('operation-status').onchange=render;load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
