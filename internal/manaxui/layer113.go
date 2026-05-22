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

// serveOperatorEvidenceMaturityPage renders the layer113 operator maturity cockpit.
func (h Handler) serveOperatorEvidenceMaturityPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, operatorEvidenceMaturityTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveOperatorEvidenceMaturityAPI returns the machine-readable layer113 maturity report.
func (h Handler) serveOperatorEvidenceMaturityAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorEvidenceMaturityReport()
	h.emit(request, "operator_evidence_maturity", http.StatusOK, "mock_profiles="+itoa(len(report.ProviderMockServers.Profiles))+" exchange_registry="+itoa(len(report.ExchangeExecutionRegistry.Rows)))
	writeJSON(writer, http.StatusOK, map[string]any{"evidence_maturity": report})
}

// serveOperatorEvidenceMaturityMarkdownAPI exports the layer113 maturity report as a Markdown runbook.
func (h Handler) serveOperatorEvidenceMaturityMarkdownAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report := h.buildOperatorEvidenceMaturityReport()
	writer.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-layer113-evidence-maturity.md")
	_, _ = writer.Write([]byte(deployment.ExportOperatorEvidenceMaturityMarkdown(report)))
}

// serveRedactedFixtureUploadAPI accepts a bounded no-secret provider fixture upload and optionally persists it as needs_review evidence.
func (h Handler) serveRedactedFixtureUploadAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.cryptoStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "crypto_store_disabled", "detail": h.cryptoStoreError})
		return
	}
	var body cryptoops.RedactedFixtureUploadRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_redacted_fixture_upload_json"})
		return
	}
	result, err := h.cryptoStore.ImportRedactedFixtureUpload(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if !result.Allowed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "redacted_fixture_upload", status, "provider="+result.Fixture.Provider+" operation="+result.Fixture.OperationKind+" persisted="+boolText(result.Persisted))
	writeJSON(writer, status, map[string]any{"redacted_fixture_upload": result})
}

// buildOperatorEvidenceMaturityReport snapshots all no-secret workspaces needed by the layer113 report.
func (h Handler) buildOperatorEvidenceMaturityReport() deployment.OperatorEvidenceMaturityReport {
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
	return deployment.BuildOperatorEvidenceMaturityReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voiceReadiness, now)
}

const operatorEvidenceMaturityTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} evidence maturity</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/live/operations">Live evidence</a><a href="/manax/live/sidecars">Sidecars</a><a href="/manax/live/deployment">Deployment</a><a href="/manax/deployment">Preflight</a><a href="/manax/deployment/plan">Execution plan</a><a href="/manax/deployment/dossier">Operator dossier</a><a href="/manax/deployment/activation">Activation gates</a><a href="/manax/deployment/evidence">Evidence cockpit</a><a href="/manax/deployment/maturity">Evidence maturity</a><a href="/manax/deployment/conformance">Conformance</a><a href="/manax/comms">Communications</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a></nav><main><h1>Layer113 operator evidence maturity</h1><p class="muted">Redacted fixture upload, provider mock-server contracts, hash-chained evidence packs, privacy previews, exchange execution registry, sidecar integration-test contracts, and report diff. The page remains no-secret and does not perform live payments, trades, withdrawals, staking, or signing.</p><section class="grid" id="summary"></section><section class="card wide"><h2>Redacted fixture upload wizard</h2><form id="fixture-form" class="toolbar"><input id="fx-provider" value="binance"><select id="fx-operation"><option value="exchange_order">exchange_order</option><option value="payment_checkout">payment_checkout</option><option value="remittance">remittance</option><option value="withdrawal">withdrawal</option><option value="staking_transaction">staking_transaction</option><option value="smart_contract_call">smart_contract_call</option></select><input id="fx-env" value="sandbox"><input id="fx-set" placeholder="fixture set id"><label><input id="fx-persist" type="checkbox"> persist as needs_review</label><textarea id="fx-req" placeholder="request JSON or redacted request sample"></textarea><textarea id="fx-res" placeholder="response JSON or redacted response sample"></textarea><button type="submit">Validate fixture</button><a class="button" href="/manax/api/deployment/evidence-maturity.md">Download maturity runbook</a></form><pre id="fixture-out">Idle.</pre></section><section class="card wide"><h2>Provider mock servers</h2><div id="mocks" class="grid"></div></section><section class="card wide"><h2>Evidence pack</h2><div id="pack" class="grid"></div></section><section class="card wide"><h2>Communication privacy preview</h2><div id="privacy" class="grid"></div></section><section class="card wide"><h2>Exchange execution registry</h2><div class="toolbar"><select id="registry-status"><option value="">all statuses</option><option value="pass">pass</option><option value="warn">warn</option><option value="block">block</option></select><input id="registry-query" placeholder="filter provider, symbol, asset, finding"></div><div id="registry" class="grid"></div></section><section class="card wide"><h2>Readiness/dossier/activation/evidence diff</h2><div id="diff" class="grid"></div></section><section class="card wide"><h2>Sidecar integration tests</h2><div id="sidecars" class="grid"></div></section><section class="card wide"><h2>UI actions and remaining improvements</h2><div id="actions" class="grid"></div></section><section class="card wide"><h2>Prohibited shortcuts</h2><ul id="shortcuts"></ul></section><details><summary>Raw maturity report</summary><pre id="raw">Loading.</pre></details></main><script>
let report=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function v(id){return document.getElementById(id).value.trim()}function b(id){return document.getElementById(id).checked}function card(t,body){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+body+'</span></article>'}function list(xs){return '<ul>'+((xs||[]).map(x=>'<li>'+esc(typeof x==='string'?x:JSON.stringify(x))+'</li>').join(''))+'</ul>'}function details(t,xs){return xs&&xs.length?'<details><summary>'+esc(t)+'</summary>'+list(xs)+'</details>':''}function findings(xs){return xs&&xs.length?'<details><summary>findings</summary>'+list(xs.map(x=>(x.severity||'')+' '+(x.code||'')+': '+(x.message||'')))+'</details>':''}function render(){document.getElementById('summary').innerHTML=Object.entries(report.summary||{}).sort().map(([k,v])=>card(k,esc(v))).join('')+card('layer',esc(report.layer))+card('generated',esc(report.generated_at));document.getElementById('mocks').innerHTML=(report.provider_mock_servers.profiles||[]).map(x=>card(x.provider+' / '+x.status,'adapter '+esc(x.adapter_kind)+'<br>routes '+esc((x.routes||[]).length)+' / fixtures '+esc((x.fixture_set_ids||[]).length)+details('operations',x.operation_kinds)+details('routes',(x.routes||[]).map(r=>r.method+' '+r.path))+findings(x.findings))).join('');const p=report.evidence_pack||{};document.getElementById('pack').innerHTML=card('content digest',esc((p.envelope||{}).content_digest_sha256))+card('hash chain','valid '+esc((p.verification||{}).valid_hash_chain)+' / entries '+esc((p.entries||[]).length))+card('signature','signed '+esc((p.envelope||{}).signed)+' / required '+esc((p.envelope||{}).required_for_import));const pr=report.communication_privacy_preview||{};document.getElementById('privacy').innerHTML=(pr.rows||[]).slice(0,24).map(x=>card(x.channel+' / '+(x.counterparty_preview||x.conversation_id||'conversation'),'messages '+esc((x.message_ids||[]).length)+' / agent '+esc(x.agent_authored_messages)+' / click '+esc(x.requires_click_through)+'<br>'+esc(x.redacted_preview||'')+details('risk labels',x.risk_labels)+details('commands',x.user_command_digests)+findings(x.findings))).join('')||card('No preview rows','No communication archive rows are present.');renderRegistry();document.getElementById('diff').innerHTML=(report.report_diff||[]).map(x=>card(x.metric+' / '+x.status,'readiness '+esc(x.readiness_value)+' / dossier '+esc(x.dossier_value)+' / activation '+esc(x.activation_value)+' / evidence '+esc(x.evidence_value)+'<br>'+esc(x.explanation))).join('');document.getElementById('sidecars').innerHTML=(report.sidecar_integration_tests||[]).map(x=>card(x.id+' / '+x.sidecar,'utility '+esc(x.utility)+' / risk '+esc(x.risk)+details('required config',x.required_config)+details('fixtures',x.fixture_inputs)+details('acceptance',x.acceptance_criteria))).join('');document.getElementById('actions').innerHTML=(report.ui_actions||[]).map(x=>card(x.id+' / '+x.status,'<code>'+esc(x.route)+'</code><br>utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br>'+esc(x.description))).join('')+(report.further_improvements||[]).map(x=>card(x.id+' / remaining','utility '+esc(x.utility)+' / risk '+esc(x.risk)+'<br>'+esc(x.rationale)+'<br><b>next:</b> '+esc(x.next_step))).join('');document.getElementById('shortcuts').innerHTML=(report.prohibited_shortcuts||[]).map(x=>'<li>'+esc(x)+'</li>').join('');document.getElementById('raw').textContent=JSON.stringify(report,null,2)}function renderRegistry(){if(!report)return;const status=document.getElementById('registry-status').value;const q=document.getElementById('registry-query').value.toLowerCase();const rows=((report.exchange_execution_registry||{}).rows||[]).filter(x=>(!status||x.status===status)&&(!q||JSON.stringify(x).toLowerCase().includes(q)));document.getElementById('registry').innerHTML=rows.map(x=>card(x.provider+' / '+x.symbol+' / '+x.status,esc(x.base_asset)+'/'+esc(x.quote_asset)+'<br>'+esc(x.precision_filter)+'<br>'+esc(x.fee_model)+'<br>'+esc(x.rate_limit_model)+details('fixtures',x.fixture_set_ids)+findings(x.findings))).join('')||card('No registry rows','Add SymbolMetadata and exchange_order fixtures.')}async function load(){const r=await fetch('/manax/api/deployment/evidence-maturity');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));report=j.evidence_maturity||j;render()}document.getElementById('registry-status').onchange=renderRegistry;document.getElementById('registry-query').oninput=renderRegistry;document.getElementById('fixture-form').onsubmit=async e=>{e.preventDefault();try{const body={provider:v('fx-provider'),operation_kind:v('fx-operation'),environment:v('fx-env'),fixture_set_id:v('fx-set'),request_payload:v('fx-req'),response_payload:v('fx-res'),persist:b('fx-persist'),actor:'webui.layer113'};const r=await fetch('/manax/api/live/redacted-fixture-upload',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('fixture-out').textContent=JSON.stringify(j,null,2);await load()}catch(err){document.getElementById('fixture-out').textContent=String(err)}};load().catch(e=>{document.getElementById('raw').textContent=String(e)});
</script></body></html>`
