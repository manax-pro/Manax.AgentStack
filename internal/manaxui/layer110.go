package manaxui

import (
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
	"manax/agent-stack/internal/media"
)

// serveOperatorDossierPage renders the layer110 operator dossier for feature parity, UI coverage, and deployment blockers.
func (h Handler) serveOperatorDossierPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorDossierTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorDossierAPI returns a no-secret cross-domain implementation dossier for authenticated operators.
func (h Handler) serveOperatorDossierAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dossier := h.buildOperatorImplementationDossier()
	h.emit(request, "operator_implementation_dossier", http.StatusOK, "reviews="+itoa(len(dossier.CapabilityReviews))+" ui="+itoa(len(dossier.UIRepresentationFindings)))
	writeJSON(writer, http.StatusOK, map[string]any{"operator_dossier": dossier})
}

// serveOperatorDossierMarkdownAPI exports the current operator dossier as a Markdown implementation report.
func (h Handler) serveOperatorDossierMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	dossier := h.buildOperatorImplementationDossier()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer110-operator-dossier.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorImplementationDossierMarkdown(dossier)))
}

// buildOperatorImplementationDossier collects no-secret workspace snapshots and converts them into the layer110 implementation dossier.
func (h Handler) buildOperatorImplementationDossier() deployment.OperatorImplementationDossier {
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
	report := deployment.BuildReadinessReport(cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
	return deployment.BuildOperatorImplementationDossier(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const operatorDossierTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} operator dossier</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer110 operator implementation dossier</h1><p class="muted">Consolidated no-secret review of requested live finance, exchange, staking, smart-contract, communications, media/RAG, auto-trading, WebUI, custody, and deployment-readiness surfaces. This page separates code coverage from deployment readiness.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Capability reviews</h2><div class="toolbar"><select id="status"><option value="">all statuses</option><option value="ready">ready</option><option value="covered_not_live_ready">covered_not_live_ready</option><option value="partial">partial</option><option value="missing_code">missing_code</option><option value="intentionally_blocked">intentionally_blocked</option></select><input id="query" placeholder="filter feature, route, evidence, warning"><button id="refresh" type="button">Refresh</button><a class="button" href="/manax/api/deployment/operator-dossier.md">Download dossier</a></div><div id="reviews" class="grid"></div></section><section class="card wide"><h2>UI representation findings</h2><div id="ui-findings" class="grid"></div></section><section class="card wide"><h2>Technical plan</h2><div id="plan" class="grid"></div></section><section class="card wide"><h2>Non-negotiable boundaries</h2><ul id="boundaries"></ul></section><details><summary>Raw dossier</summary><pre id="raw">Loading.</pre></details></main><script>
let dossier=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(x)+'</li>').join(''))+'</ul>'}function details(title,xs){return (xs&&xs.length)?'<details><summary>'+esc(title)+'</summary>'+list(xs)+'</details>':''}function render(){const q=document.getElementById('query').value.toLowerCase();const status=document.getElementById('status').value;const reviews=(dossier.capability_reviews||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('summary').innerHTML=Object.entries(dossier.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(dossier.layer))+card('generated',esc(dossier.generated_at));document.getElementById('reviews').innerHTML=reviews.map(x=>card(x.area+' / '+x.status,'<b>'+esc(x.requested_feature)+'</b><br>utility '+esc(x.utility)+' / risk '+esc(x.risk)+' / evidence '+esc(x.evidence_count||0)+'<br><code>'+esc((x.ui_routes||[]).join(' '))+'</code>'+details('API routes',x.api_routes)+details('blocking controls',x.blocking_controls)+details('required external contracts',x.required_external_contracts)+details('missing evidence',x.missing_deployment_evidence)+details('next actions',x.recommended_next_actions)+details('unsafe shortcuts',x.unsafe_shortcut_warnings))).join('')||card('No reviews','Adjust filters.');document.getElementById('ui-findings').innerHTML=(dossier.ui_representation_findings||[]).map(x=>card(x.page+' / '+x.status,'<b>'+esc(x.capability)+'</b><br><span class="muted">Risk: '+esc(x.risk)+'</span>'+(x.next_control?'<br><span class="muted">Next: '+esc(x.next_control)+'</span>':''))).join('');document.getElementById('plan').innerHTML=(dossier.technical_plan||[]).map(x=>card(x.id,'<b>'+esc(x.objective)+'</b>'+details('actions',x.actions)+details('acceptance',x.acceptance_criteria)+'<span class="muted">Regression risk: '+esc(x.regression_risk)+'</span>')).join('');document.getElementById('boundaries').innerHTML=(dossier.non_negotiable_boundaries||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(dossier,null,2)}async function load(){const r=await fetch('/manax/api/deployment/operator-dossier');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));dossier=j.operator_dossier||j;render()}document.getElementById('refresh').onclick=()=>load().catch(e=>{document.getElementById('raw').textContent=String(e)});document.getElementById('query').oninput=render;document.getElementById('status').onchange=render;load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
