package manaxui

import (
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
	"manax/agent-stack/internal/media"
)

// serveDeploymentExecutionPlanPage renders the layer109 deployment action plan and capability assertion console.
func (h Handler) serveDeploymentExecutionPlanPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, deploymentExecutionPlanTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveDeploymentExecutionPlanAPI returns the deterministic no-secret deployment execution plan.
func (h Handler) serveDeploymentExecutionPlanAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	plan := h.buildDeploymentExecutionPlan()
	h.emit(request, "deployment_execution_plan", http.StatusOK, "tasks="+itoa(len(plan.Tasks))+" assertions="+itoa(len(plan.Assertions)))
	writeJSON(writer, http.StatusOK, map[string]any{"deployment_execution_plan": plan})
}

// serveDeploymentContractTemplatesAPI returns no-secret deployment adapter contract templates for operator review.
func (h Handler) serveDeploymentContractTemplatesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	templates := deployment.BuildDeploymentAdapterContractTemplates(time.Now().UTC())
	h.emit(request, "deployment_contract_templates", http.StatusOK, "templates="+itoa(len(templates)))
	writeJSON(writer, http.StatusOK, map[string]any{"contract_templates": templates})
}

// serveDeploymentExecutionPlanMarkdownAPI exports the current deployment plan as a Markdown runbook.
func (h Handler) serveDeploymentExecutionPlanMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	plan := h.buildDeploymentExecutionPlan()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer109-deployment-execution-plan.md")
	_, _ = writer.Write([]byte(deployment.ExportDeploymentPlanMarkdown(plan)))
}

// serveDeploymentExecutionPlanTasksCSVAPI exports the current ordered deployment task list as CSV.
func (h Handler) serveDeploymentExecutionPlanTasksCSVAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	plan := h.buildDeploymentExecutionPlan()
	csvText, err := deployment.ExportDeploymentTasksCSV(plan)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer109-deployment-tasks.csv")
	_, _ = writer.Write([]byte(csvText))
}

// buildDeploymentExecutionPlan collects no-secret workspace snapshots and combines them with the readiness report.
func (h Handler) buildDeploymentExecutionPlan() deployment.DeploymentExecutionPlan {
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
	return deployment.BuildDeploymentExecutionPlan(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const deploymentExecutionPlanTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} deployment plan</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer109 deployment execution plan</h1><p class="muted">Deterministic no-secret plan derived from the cross-domain readiness report. It verifies the presence of live payments, high-risk checkout gates, remittance, exchange orders, withdrawals, staking, smart-contract signing handoff, e-mail, Telegram, voice, uploads, RAG, webhooks, wallet bridge, and tax export surfaces.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Capability assertions</h2><div class="toolbar"><select id="assertion-filter"><option value="">all</option><option value="missing_code">missing code</option><option value="not_ready">not deployment-ready</option><option value="ready">deployment-ready</option></select><input id="assertion-query" placeholder="filter capability, class, route"><button id="refresh" type="button">Refresh</button><a class="button" href="/manax/api/deployment/execution-plan.md">Download runbook</a><a class="button" href="/manax/api/deployment/execution-plan/tasks.csv">Download tasks CSV</a></div><div id="assertions" class="grid"></div></section><section class="card wide"><h2>Ordered deployment tasks</h2><div id="tasks" class="grid"></div></section><section class="card wide"><h2>Deployment contract templates</h2><p class="muted">Templates are needs_review scaffolds. They intentionally contain only env/vault references and placeholder policy IDs; do not mark them active until provider terms, region/KYC/sanctions/merchant/custody/fee/withdrawal/signer/liability policies and fixtures are reviewed.</p><div id="templates" class="grid"></div></section><section class="card wide"><h2>Operator warnings</h2><ul id="warnings"></ul></section><details><summary>Raw execution plan</summary><pre id="raw">Loading.</pre></details></main><script>
let plan=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function render(){const q=document.getElementById('assertion-query').value.toLowerCase();const f=document.getElementById('assertion-filter').value;const assertions=(plan.assertions||[]).filter(x=>(!q||JSON.stringify(x).toLowerCase().includes(q))&&(!f||(f==='missing_code'&&!x.code_surface_present)||(f==='not_ready'&&!x.deployment_ready)||(f==='ready'&&x.deployment_ready)));document.getElementById('summary').innerHTML=Object.entries(plan.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('generated',esc(plan.generated_at));document.getElementById('assertions').innerHTML=assertions.map(x=>card(x.class+' / '+(x.deployment_ready?'ready':'not ready'),'<b>'+esc(x.capability)+'</b><br>code: '+esc(x.code_surface_present)+'<br>evidence: '+esc(x.evidence_count||0)+'<br><code>'+esc((x.routes||[]).join(' '))+'</code><br>'+((x.findings||[]).map(y=>'<span class="warn">'+esc(y)+'</span>').join('<br>')))).join('')||card('No assertions','Adjust filters.');document.getElementById('tasks').innerHTML=(plan.tasks||[]).map(x=>card((x.blocking?'BLOCKING ':'')+x.area+' / '+x.status,'<b>'+esc(x.title)+'</b><br>utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br><ol>'+((x.actions||[]).map(a=>'<li>'+esc(a)+'</li>').join(''))+'</ol><details><summary>acceptance</summary><ul>'+((x.acceptance_criteria||[]).map(a=>'<li>'+esc(a)+'</li>').join(''))+'</ul></details>')).join('');document.getElementById('templates').innerHTML=(plan.contract_templates||[]).slice(0,30).map(x=>card(x.provider+' / '+x.adapter_kind,'<b>'+esc(x.id)+'</b><br>status: '+esc(x.status)+'<br>ops: '+esc((x.operation_kinds||[]).join(', '))+'<br>endpoint: <code>'+esc(x.endpoint_reference)+'</code><br>credential: <code>'+esc(x.credential_reference)+'</code><details><summary>raw</summary><pre>'+esc(JSON.stringify(x,null,2))+'</pre></details>')).join('');document.getElementById('warnings').innerHTML=(plan.operator_warnings||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(plan,null,2)}async function load(){const r=await fetch('/manax/api/deployment/execution-plan');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));plan=j.deployment_execution_plan||j;render()}document.getElementById('refresh').onclick=()=>load().catch(e=>{document.getElementById('raw').textContent=String(e)});document.getElementById('assertion-query').oninput=render;document.getElementById('assertion-filter').onchange=render;load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
