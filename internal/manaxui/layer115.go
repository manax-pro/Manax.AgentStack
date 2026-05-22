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

// serveOperatorReliabilityPage renders the layer115 operator reliability cockpit.
func (h Handler) serveOperatorReliabilityPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorReliabilityTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorReliabilityAPI returns the machine-readable layer115 reliability report.
func (h Handler) serveOperatorReliabilityAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorReliabilityReport()
	h.emit(request, "operator_reliability", http.StatusOK, "schema_rows="+itoa(len(report.VersionedProviderSchemas.Rows))+" replay_rows="+itoa(len(report.MockReplayTranscripts.Rows)))
	writeJSON(writer, http.StatusOK, map[string]any{"operator_reliability": report})
}

// serveOperatorReliabilityMarkdownAPI exports the layer115 reliability report as a Markdown runbook.
func (h Handler) serveOperatorReliabilityMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorReliabilityReport()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer115-operator-reliability.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorReliabilityMarkdown(report)))
}

// serveEvidencePackImportGateAPI evaluates whether an evidence pack can be reviewed or promoted.
func (h Handler) serveEvidencePackImportGateAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body cryptoops.EvidencePackImportGateRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_evidence_pack_import_gate_json"})
		return
	}
	workspace := cryptoops.Workspace{}
	if h.cryptoStore != nil {
		if snapshot, err := h.cryptoStore.Snapshot(); err == nil {
			workspace = snapshot
		}
	}
	now := time.Now().UTC()
	pack := cryptoops.BuildEvidencePackReport(workspace, now, "", "")
	result := cryptoops.BuildEvidencePackImportGateResult(pack, body, now)
	status := http.StatusOK
	if !result.PromoteAllowed && result.Request.Mode == cryptoops.EvidencePackImportModePromote {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "evidence_pack_import_gate", status, "status="+result.Status)
	writeJSON(writer, status, map[string]any{"evidence_pack_import_gate": result})
}

// buildOperatorReliabilityReport snapshots all no-secret workspaces needed by the layer115 report.
func (h Handler) buildOperatorReliabilityReport() deployment.OperatorReliabilityReport {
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
	return deployment.BuildOperatorReliabilityReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const operatorReliabilityTemplate = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} - Operator reliability</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/deployment/reliability">Reliability</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer115 operator reliability</h1><p class="muted">Versioned provider schema registry, deterministic mock replay transcript diffs, signed evidence-pack import gate, communication-archive privacy E2E checks, and deployment-owned provider terms/region pack coverage. This page is no-secret and does not submit payments, trades, withdrawals, staking, smart-contract broadcasts, or raw communication bodies.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Versioned provider schemas</h2><div class="toolbar"><select id="schema-status"><option value="">all statuses</option><option value="pass">pass</option><option value="warn">warn</option><option value="block">block</option></select><input id="schema-query" placeholder="filter provider, API family, operation, finding"><a class="button" href="/manax/api/deployment/operator-reliability.md">Download reliability runbook</a></div><div id="schemas" class="grid"></div></section><section class="card wide"><h2>Mock replay transcripts</h2><div id="replay" class="grid"></div></section><section class="card wide"><h2>Signed evidence-pack import gate</h2><form id="import-form" class="toolbar"><select id="imp-mode"><option value="review_only">review_only</option><option value="promote">promote</option></select><input id="imp-content" placeholder="content_digest_sha256"><input id="imp-signature" placeholder="signature_digest_sha256"><input id="imp-signer" value="external:ci-signer"><select id="imp-status"><option value="verified">verified</option><option value="needs_review">needs_review</option></select><button type="submit">Evaluate import</button></form><div id="import-spec" class="grid"></div><pre id="import-out">Idle.</pre></section><section class="card wide"><h2>Provider terms/region packs</h2><div id="terms" class="grid"></div></section><section class="card wide"><h2>Playwright privacy E2E</h2><div id="privacy-e2e" class="grid"></div></section><section class="card wide"><h2>UI actions and remaining improvements</h2><div id="actions" class="grid"></div></section><section class="card wide"><h2>Prohibited shortcuts</h2><ul id="shortcuts"></ul></section><details><summary>Raw reliability report</summary><pre id="raw">Loading.</pre></details></main><script>
let report=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function v(id){return document.getElementById(id).value.trim()}function card(t,body){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+body+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(typeof x==='string'?x:JSON.stringify(x))+'</li>').join(''))+'</ul>'}function details(t,xs){return xs&&xs.length?'<details><summary>'+esc(t)+'</summary>'+list(xs)+'</details>':''}function findings(xs){return xs&&xs.length?'<details><summary>findings</summary>'+list(xs.map(x=>(x.severity||'')+' '+(x.code||'')+': '+(x.message||'')))+'</details>':''}function render(){document.getElementById('summary').innerHTML=Object.entries(report.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(report.layer))+card('generated',esc(report.generated_at));renderSchemas();document.getElementById('replay').innerHTML=((report.mock_replay_transcripts||{}).rows||[]).map(x=>card(x.provider+' / '+x.scenario_id+' / '+x.status,'transcript '+esc(x.transcript_id)+'<br>'+esc(x.deterministic_diff)+details('expected',x.expected_transitions)+details('observed',x.observed_transitions)+details('missing',x.missing_transitions)+details('fixtures',x.fixture_set_ids)+details('events',x.lifecycle_event_ids)+findings(x.findings))).join('');const g=report.signed_evidence_pack_import_gate||{};document.getElementById('import-spec').innerHTML=card(g.method+' '+g.route,'max age '+esc(g.max_promote_age)+'<br>'+esc(g.boundary)+details('modes',g.supported_modes)+details('required fields',g.required_fields)+details('acceptance',g.acceptance_criteria));document.getElementById('terms').innerHTML=((report.provider_terms_region_packs||{}).rows||[]).map(x=>card(x.provider+' / '+x.operation_kind+' / '+x.status,'<code>'+esc(x.activation_gate_route)+'</code>'+details('packs',x.pack_ids)+details('regions',x.regions)+details('restricted categories',x.restricted_merchant_categories)+details('terms',x.terms_references)+details('policies',x.policy_references)+findings(x.findings))).join('');const p=report.playwright_privacy_e2e||{};document.getElementById('privacy-e2e').innerHTML=card(p.script||'Playwright','routes '+esc((p.covered_routes||[]).length)+details('covered routes',p.covered_routes)+details('protected selectors',p.protected_selectors)+details('required environment',p.required_environment)+details('acceptance',p.acceptance_criteria));document.getElementById('actions').innerHTML=(report.ui_actions||[]).map(x=>card(x.id+' / '+x.status,'utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br><code>'+esc(x.route)+'</code><br>'+esc(x.description))).join('')+(report.further_improvements||[]).map(x=>card(x.id+' / remaining','utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br>'+esc(x.rationale)+'<br><b>next:</b> '+esc(x.next_step))).join('');document.getElementById('shortcuts').innerHTML=(report.prohibited_shortcuts||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(report,null,2)}function renderSchemas(){if(!report)return;const status=document.getElementById('schema-status').value;const q=document.getElementById('schema-query').value.toLowerCase();const rows=((report.versioned_provider_schemas||{}).rows||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('schemas').innerHTML=rows.map(x=>card(x.provider+' / '+x.operation_kind+' / '+x.status,'api '+esc(x.api_family)+'/'+esc(x.api_version)+'<br>rule '+esc(x.canonical_rule_digest_sha256)+'<br><code>'+esc(x.activation_gate_route)+'</code>'+details('schema packs',x.schema_pack_ids)+details('fixture sets',x.fixture_set_ids)+details('required fields',x.required_request_fields)+findings(x.findings))).join('')||card('No schema rows','No rows matched the filter.')}async function load(){const r=await fetch('/manax/api/deployment/operator-reliability');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));report=j.operator_reliability||j;render()}document.getElementById('schema-status').onchange=renderSchemas;document.getElementById('schema-query').oninput=renderSchemas;document.getElementById('import-form').onsubmit=async e=>{e.preventDefault();try{const body={mode:v('imp-mode'),content_digest_sha256:v('imp-content'),evidence_pack_generated_at:new Date().toISOString(),source_reference:'webui.layer115',signature_verification:{algorithm:'external-ed25519-detached',content_digest_sha256:v('imp-content'),signature_digest_sha256:v('imp-signature'),signer_reference:v('imp-signer'),external_verification_status:v('imp-status'),bridge_reference:'webui.layer115'},actor:'webui.layer115'};const r=await fetch('/manax/api/deployment/evidence-pack-import-gate',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('import-out').textContent=JSON.stringify(j,null,2)}catch(err){document.getElementById('import-out').textContent=String(err)}};load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
