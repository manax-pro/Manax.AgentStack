package manaxui

import (
	"encoding/json"
	"net/http"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/deployment"
	"manax/agent-stack/internal/media"
)

// serveOperatorConformancePage renders the layer114 operator conformance cockpit.
func (h Handler) serveOperatorConformancePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorConformanceTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorConformanceAPI returns the machine-readable layer114 conformance report.
func (h Handler) serveOperatorConformanceAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorConformanceReport()
	h.emit(request, "operator_conformance", http.StatusOK, "fixture_lint="+itoa(len(report.FixtureSchemaLint.Rows))+" mock_scenarios="+itoa(len(report.ProviderMockScenarios.Rows)))
	writeJSON(writer, http.StatusOK, map[string]any{"operator_conformance": report})
}

// serveOperatorConformanceMarkdownAPI exports the layer114 conformance report as a Markdown runbook.
func (h Handler) serveOperatorConformanceMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorConformanceReport()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer114-operator-conformance.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorConformanceMarkdown(report)))
}

// serveEvidenceSignatureVerificationAPI evaluates no-secret external signature verifier metadata for the current evidence pack.
func (h Handler) serveEvidenceSignatureVerificationAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.EvidenceSignatureVerificationRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_signature_verification_json"})
		return
	}
	workspace := cryptoops.Workspace{}
	if h.cryptoStore != nil {
		if snapshot, err := h.cryptoStore.Snapshot(); err == nil {
			workspace = snapshot
		}
	}
	pack := cryptoops.BuildEvidencePackReport(workspace, time.Now().UTC(), "", "")
	result := cryptoops.BuildEvidenceSignatureVerificationResult(pack, body, time.Now().UTC())
	status := http.StatusOK
	if !result.Allowed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "evidence_signature_verification", status, "status="+result.Status)
	writeJSON(writer, status, map[string]any{"evidence_signature_verification": result})
}

// buildOperatorConformanceReport snapshots all no-secret workspaces needed by the layer114 report.
func (h Handler) buildOperatorConformanceReport() deployment.OperatorConformanceReport {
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
	return deployment.BuildOperatorConformanceReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const operatorConformanceTemplate = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} - Operator conformance</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer114 operator conformance</h1><p class="muted">Provider-specific fixture schema linting, mock lifecycle scenarios, external evidence-signature verifier metadata, Playwright route coverage, and drill-down from exchange registry rows to blocking activation gates. This page is no-secret and never performs live payments, exchange signing, withdrawals, staking, or smart-contract broadcast.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Provider fixture schema lint</h2><div class="toolbar"><select id="lint-status"><option value="">all statuses</option><option value="pass">pass</option><option value="warn">warn</option><option value="block">block</option></select><input id="lint-query" placeholder="filter provider, operation, field, finding"><a class="button" href="/manax/api/deployment/operator-conformance.md">Download conformance runbook</a></div><div id="lint" class="grid"></div></section><section class="card wide"><h2>Provider mock scenarios</h2><div id="scenarios" class="grid"></div></section><section class="card wide"><h2>Evidence signature verifier bridge</h2><form id="signature-form" class="toolbar"><input id="sig-alg" value="external-ed25519-detached"><input id="sig-content" placeholder="content_digest_sha256"><input id="sig-digest" placeholder="signature_digest_sha256"><input id="sig-signer" value="external:ci-signer"><select id="sig-status"><option value="verified">verified</option><option value="needs_review">needs_review</option></select><button type="submit">Verify metadata</button></form><div id="signature-spec" class="grid"></div><pre id="signature-out">Idle.</pre></section><section class="card wide"><h2>Exchange registry -> activation gate drill-down</h2><div id="drilldown" class="grid"></div></section><section class="card wide"><h2>Playwright E2E</h2><div id="e2e" class="grid"></div></section><section class="card wide"><h2>UI actions and remaining improvements</h2><div id="actions" class="grid"></div></section><section class="card wide"><h2>Prohibited shortcuts</h2><ul id="shortcuts"></ul></section><details><summary>Raw conformance report</summary><pre id="raw">Loading.</pre></details></main><script>
let report=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function v(id){return document.getElementById(id).value.trim()}function card(t,body){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+body+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(typeof x==='string'?x:JSON.stringify(x))+'</li>').join(''))+'</ul>'}function details(t,xs){return xs&&xs.length?'<details><summary>'+esc(t)+'</summary>'+list(xs)+'</details>':''}function findings(xs){return xs&&xs.length?'<details><summary>findings</summary>'+list(xs.map(x=>(x.severity||'')+' '+(x.code||'')+': '+(x.message||'')))+'</details>':''}function render(){document.getElementById('summary').innerHTML=Object.entries(report.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(report.layer))+card('generated',esc(report.generated_at));renderLint();document.getElementById('scenarios').innerHTML=((report.provider_mock_scenarios||{}).rows||[]).map(x=>card(x.provider+' / '+x.scenario_id+' / '+x.status,'<code>'+esc(x.route)+'</code>'+details('fixtures',x.fixture_set_ids)+details('lifecycle events',x.lifecycle_event_ids)+details('webhook verifications',x.webhook_verification_ids)+details('acceptance',x.acceptance_criteria)+findings(x.findings))).join('');const s=report.signature_verifier_bridge||{};document.getElementById('signature-spec').innerHTML=card(s.method+' '+s.route,esc(s.boundary)+details('required fields',s.required_fields)+details('accepted signer references',s.accepted_signer_references)+details('acceptance',s.acceptance_criteria));document.getElementById('drilldown').innerHTML=(report.exchange_activation_drilldown||[]).map(x=>card(x.provider+' / '+(x.symbol||'symbol')+' / '+x.status,'registry '+esc(x.registry_status)+' / activation '+esc(x.activation_status)+' / external dispatch '+esc(x.external_dispatch_allowed)+'<br><code>'+esc(x.activation_gate_route)+'</code><br>'+esc(x.disabled_reason||'')+findings(x.registry_findings)+details('blocking controls',x.blocking_controls)+details('warnings',x.warnings))).join('')||card('No exchange registry rows','Add SymbolMetadata rows before activation drill-down can link symbols to gates.');const e=report.playwright_e2e||{};document.getElementById('e2e').innerHTML=card(e.script||'Playwright','routes '+esc((e.covered_routes||[]).length)+details('covered routes',e.covered_routes)+details('required environment',e.required_environment)+details('acceptance',e.acceptance_criteria));document.getElementById('actions').innerHTML=(report.ui_actions||[]).map(x=>card(x.id+' / '+x.status,'utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br><code>'+esc(x.route)+'</code><br>'+esc(x.description))).join('')+(report.further_improvements||[]).map(x=>card(x.id+' / remaining','utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br>'+esc(x.rationale)+'<br><b>next:</b> '+esc(x.next_step))).join('');document.getElementById('shortcuts').innerHTML=(report.prohibited_shortcuts||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(report,null,2)}function renderLint(){if(!report)return;const status=document.getElementById('lint-status').value;const q=document.getElementById('lint-query').value.toLowerCase();const rows=((report.fixture_schema_lint||{}).rows||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('lint').innerHTML=rows.map(x=>card(x.provider+' / '+x.operation_kind+' / '+x.status,'fixture '+esc(x.fixture_set_id||x.fixture_id||'missing')+'<br><code>'+esc(x.activation_gate_route||'')+'</code>'+details('required request fields',x.required_request_fields)+details('request any-of',x.required_request_any_of)+details('missing required',x.missing_request_fields)+details('missing alternatives',x.missing_request_any_of)+details('provider rules',x.provider_rules)+findings(x.findings))).join('')||card('No lint rows','No provider fixture lint rows matched the filter.')}async function load(){const r=await fetch('/manax/api/deployment/operator-conformance');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));report=j.operator_conformance||j;render()}document.getElementById('lint-status').onchange=renderLint;document.getElementById('lint-query').oninput=renderLint;document.getElementById('signature-form').onsubmit=async e=>{e.preventDefault();try{const body={algorithm:v('sig-alg'),content_digest_sha256:v('sig-content'),signature_digest_sha256:v('sig-digest'),signer_reference:v('sig-signer'),external_verification_status:v('sig-status'),bridge_reference:'webui.layer114'};const r=await fetch('/manax/api/deployment/evidence-signature-verification',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('signature-out').textContent=JSON.stringify(j,null,2)}catch(err){document.getElementById('signature-out').textContent=String(err)}};load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
