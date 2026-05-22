package manaxui

import (
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
)

// serveOperatorEvidenceCockpitPage renders the layer112 evidence cockpit for fixture, trading, strategy, comms, and UI drill-downs.
func (h Handler) serveOperatorEvidenceCockpitPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorEvidenceCockpitTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorEvidenceCockpitAPI returns the machine-readable layer112 evidence cockpit report.
func (h Handler) serveOperatorEvidenceCockpitAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorEvidenceCockpitReport()
	h.emit(request, "operator_evidence_cockpit", http.StatusOK, "fixture_packs="+itoa(len(report.ProviderFixturePacks.Rows))+" disabled_states="+itoa(len(report.DisabledStateReasons.Rows)))
	writeJSON(writer, http.StatusOK, map[string]any{"evidence_cockpit": report})
}

// serveOperatorEvidenceCockpitMarkdownAPI exports the layer112 evidence cockpit as a Markdown runbook.
func (h Handler) serveOperatorEvidenceCockpitMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorEvidenceCockpitReport()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer112-evidence-cockpit.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorEvidenceCockpitMarkdown(report)))
}

// buildOperatorEvidenceCockpitReport snapshots no-secret crypto and communication workspaces for layer112 reporting.
func (h Handler) buildOperatorEvidenceCockpitReport() deployment.OperatorEvidenceCockpitReport {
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
	return deployment.BuildOperatorEvidenceCockpitReport(cryptoWorkspace, commsWorkspace, time.Now().UTC())
}

const operatorEvidenceCockpitTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} evidence cockpit</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer112 operator evidence cockpit</h1><p class="muted">Consolidated drill-down for provider-specific fixture packs, forensic auto-trading ledger, disabled-state reasons, webhook verifier fixtures, communication archive review, and strategy evidence. This page is no-secret and must not be used as proof of current provider account eligibility.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Provider fixture packs</h2><div class="toolbar"><select id="fixture-status"><option value="">all statuses</option><option value="pass">pass</option><option value="warn">warn</option><option value="block">block</option></select><input id="query" placeholder="filter provider, operation, finding, fixture"><button id="refresh" type="button">Refresh</button><a class="button" href="/manax/api/deployment/evidence-cockpit.md">Download evidence runbook</a></div><div id="fixtures" class="grid"></div></section><section class="card wide"><h2>Disabled-state reasons</h2><div id="disabled" class="grid"></div></section><section class="card wide"><h2>Forensic auto-trading ledger</h2><div id="forensic" class="grid"></div></section><section class="card wide"><h2>Strategy evidence drill-down</h2><div id="strategies" class="grid"></div></section><section class="card wide"><h2>Webhook verifier fixtures</h2><div id="webhooks" class="grid"></div></section><section class="card wide"><h2>Communication archive drill-down</h2><div id="comms" class="grid"></div></section><section class="card wide"><h2>UI representation gaps</h2><div id="gaps" class="grid"></div></section><section class="card wide"><h2>Implementation plan</h2><div id="plan" class="grid"></div></section><section class="card wide"><h2>Prohibited shortcuts</h2><ul id="shortcuts"></ul></section><details><summary>Raw evidence cockpit</summary><pre id="raw">Loading.</pre></details></main><script>
let report=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(typeof x==='string'?x:JSON.stringify(x))+'</li>').join(''))+'</ul>'}function findings(xs){return (xs&&xs.length)?'<details><summary>findings</summary>'+list(xs.map(x=>(x.severity||'')+' '+(x.code||'')+': '+(x.message||'')))+'</details>':''}function details(title,xs){return (xs&&xs.length)?'<details><summary>'+esc(title)+'</summary>'+list(xs)+'</details>':''}function render(){const q=document.getElementById('query').value.toLowerCase();const status=document.getElementById('fixture-status').value;const f=(report.provider_fixture_packs.rows||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('summary').innerHTML=Object.entries(report.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(report.layer))+card('generated',esc(report.generated_at));document.getElementById('fixtures').innerHTML=f.map(x=>card(x.provider+' / '+x.operation_kind+' / '+x.status,'adapter '+esc(x.adapter_kind)+'<br>'+esc(x.disabled_reason||'ready or guarded')+details('required fixtures',x.required_fixtures)+details('fixture sets',x.existing_fixture_set_ids)+details('contracts',x.contract_ids)+details('webhooks',x.webhook_verification_ids)+findings(x.findings))).join('')||card('No fixture rows','Adjust filters.');document.getElementById('disabled').innerHTML=(report.disabled_state_reasons.rows||[]).map(x=>card(x.control_id+' / '+x.status,'enabled: <b>'+esc(x.enabled)+'</b><br>'+esc(x.reason)+details('evidence',x.evidence_ids)+details('required',x.required_evidence))).join('');document.getElementById('forensic').innerHTML=(report.forensic_auto_trading_ledger.entries||[]).map(x=>card((x.application_id||'unlinked')+' / '+x.status,'strategy '+esc(x.strategy_name||x.strategy_id)+'<br>runs '+esc((x.run_ids||[]).length)+' / executions '+esc((x.execution_ids||[]).length)+' / pnl rows '+esc((x.pnl_row_ids||[]).length)+' / kill-switch '+esc(x.kill_switch_events)+details('runs',x.run_ids)+details('executions',x.execution_ids)+details('fills',x.fill_ids)+details('pnl rows',x.pnl_row_ids)+findings(x.findings))).join('')||card('No forensic entries','No strategy applications or trading runs are present.');document.getElementById('strategies').innerHTML=(report.strategy_evidence_drilldown.rows||[]).map(x=>card(x.strategy_id+' / '+x.kind+' / '+x.apply_status,'progress '+esc(x.progress_percent)+' / confidence '+esc(x.confidence)+'<br>'+esc(x.apply_disabled_reason||'guarded apply state')+details('assets',x.assets)+details('providers',x.providers)+details('applications',x.application_ids)+details('rules',(x.rules||[]).map(r=>r.id+': '+r.action_kind+' '+(r.asset||'')+'/'+(r.quote_asset||'')))+details('evidence',(x.evidence||[]).map(e=>e.source+' / '+e.kind+': '+e.claim))+findings(x.findings))).join('');document.getElementById('webhooks').innerHTML=(report.webhook_verifier_fixtures.rows||[]).map(x=>card(x.provider+' / '+x.status,'verified '+esc((x.verified_webhook_ids||[]).length)+' / bridge '+esc((x.bridge_dispatch_ids||[]).length)+details('event families',x.event_families)+details('required headers',x.required_header_names)+details('verified IDs',x.verified_webhook_ids)+details('bridge IDs',x.bridge_dispatch_ids)+findings(x.findings))).join('');const c=report.communication_archive_drilldown||{};document.getElementById('comms').innerHTML=card('conversations',esc((c.conversations||[]).length))+card('subscriptions',esc((c.subscriptions||[]).length))+card('dispatch groups',esc((c.dispatches||[]).length))+(c.conversations||[]).slice(0,12).map(x=>card(x.channel+' / '+(x.counterparty||x.conversation_id||'conversation'),'messages '+esc((x.message_ids||[]).length)+' / agent '+esc(x.agent_authored_messages)+'<br>'+esc(x.preview||'')+details('commands',x.user_command_digests)+findings(x.findings))).join('');document.getElementById('gaps').innerHTML=(report.ui_representation_gaps||[]).map(x=>card(x.id+' / '+x.severity,'utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br><b>missing:</b> '+esc(x.missing_representation)+'<br><b>control:</b> '+esc(x.recommended_control))).join('');document.getElementById('plan').innerHTML=(report.implementation_plan||[]).map(x=>card(x.id+' / '+x.utility+' / '+x.risk,esc(x.objective)+details('files',x.files)+details('acceptance',x.acceptance_criteria)+details('risks',x.regression_risks))).join('');document.getElementById('shortcuts').innerHTML=(report.prohibited_shortcuts||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(report,null,2)}async function load(){const r=await fetch('/manax/api/deployment/evidence-cockpit');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));report=j.evidence_cockpit||j;render()}document.getElementById('refresh').onclick=()=>load().catch(e=>{document.getElementById('raw').textContent=String(e)});document.getElementById('query').oninput=render;document.getElementById('fixture-status').onchange=render;load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
