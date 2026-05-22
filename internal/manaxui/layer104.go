package manaxui

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/config"
)

// newCommsStore creates the no-secret communication archive below the configured log directory.
func newCommsStore(cfg config.StackConfig) (*comms.Store, string) {
	base := strings.TrimSpace(cfg.Runtime.LogDir)
	if base == "" {
		base = filepath.Dir(cfg.Audit.LogFile)
	}
	if base == "" || base == "." {
		base = filepath.Join(".", ".manax")
	}
	store, err := comms.NewStore(filepath.Join(base, "communication-archive.json"), 5000)
	if err != nil {
		return nil, err.Error()
	}
	return store, ""
}

// serveCommunicationsPage renders the e-mail and Telegram gateway governance workspace.
func (h Handler) serveCommunicationsPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, communicationsTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveCommunicationGatewaysAPI returns communication gateway manifests and their required environment variables.
func (h Handler) serveCommunicationGatewaysAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"gateways": comms.GatewayManifests(), "global_gate": map[string]string{comms.LiveExecutionGateEnv: comms.LiveExecutionGateValue}})
}

// serveCommunicationArchiveAPI returns the no-secret e-mail and Telegram archive workspace.
func (h Handler) serveCommunicationArchiveAPI(writer http.ResponseWriter, request *http.Request) {
	if h.commsStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "comms_store_disabled", "init_error": h.commsStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.commsStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"workspace": workspace.Summary(), "messages": workspace.Messages, "telegram_subscriptions": workspace.TelegramSubscriptions, "dispatches": workspace.Dispatches, "file": h.commsStore.Path()})
}

// serveCommunicationDispatchAPI builds, optionally submits, and archives an e-mail or Telegram gateway operation.
func (h Handler) serveCommunicationDispatchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.commsStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "comms_store_disabled", "init_error": h.commsStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body comms.DispatchRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_communication_dispatch_json"})
		return
	}
	result, err := h.commsStore.Dispatch(request.Context(), body, nil)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if commsResultHasBlocker(result) {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "communication_dispatch", status, "channel="+result.Channel+" operation="+result.Operation)
	writeJSON(writer, status, map[string]any{"communication_dispatch": result})
}

func commsResultHasBlocker(result comms.DispatchResult) bool {
	for _, finding := range result.Findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

const communicationsTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><title>{{.Title}} communications</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/live/direct">Direct live</a><a href="/manax/media">Media</a><a href="/manax/comms">Communications</a><a href="/manax/coverage">Coverage</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>E-mail and Telegram communication governance</h1><p class="muted">Layer104 adds an auditable communication gateway for SMTP outbound mail, inbound e-mail gateway polling, and a deployment-owned Telegram MTProto bridge. The WebUI never accepts SMTP passwords, Telegram sessions, API hashes, or bridge tokens; they stay in environment variables or vault-backed deployment state.</p><section class="grid" id="comms-summary"></section><section class="card wide"><h2>Gateway manifest</h2><button id="comms-gateways" type="button">Load gateways</button><pre id="comms-gateways-out">Idle.</pre></section><section class="card wide"><h2>Dispatch e-mail / Telegram operation</h2><p class="muted">Non-dry-run submission requires scopes, accepted terms, confirmation phrase SEND, and <code>MANAX_COMMS_LIVE_EXECUTION=enabled</code>. Telegram search/join/read/send operations are routed to your own MTProto bridge so the user session file never enters this Go workspace.</p><form id="comms-form" class="toolbar"><select id="comms-channel"><option value="email">email</option><option value="telegram">telegram</option></select><select id="comms-operation"><option value="email_send">email_send</option><option value="email_receive">email_receive</option><option value="telegram_send">telegram_send</option><option value="telegram_search_public">telegram_search_public</option><option value="telegram_join_public">telegram_join_public</option><option value="telegram_read_public">telegram_read_public</option></select><input id="comms-to" placeholder="to / peer"><input id="comms-cc" placeholder="cc"><input id="comms-subject" placeholder="subject/topic"><input id="comms-target" placeholder="telegram handle"><input id="comms-query" placeholder="search/query"><input id="comms-conversation" placeholder="conversation id"><input id="comms-max" type="number" value="25"><textarea id="comms-body" placeholder="message body"></textarea><input id="comms-command" placeholder="user command preview"><input id="comms-scopes" value="comms.email.send"><label><input id="comms-terms" type="checkbox"> terms</label><label><input id="comms-confirmed" type="checkbox"> confirmed</label><input id="comms-phrase" placeholder="SEND"><label><input id="comms-dry" type="checkbox" checked> dry-run</label><label><input id="comms-submit" type="checkbox"> submit network</label><button type="submit">Build communication dispatch</button></form><pre id="comms-dispatch-out">Idle.</pre></section><section class="card wide"><h2>Archive and Telegram subscriptions</h2><button id="comms-archive" type="button">Load archive</button><div id="comms-archive-list" class="grid"></div><details open><summary>Raw archive JSON</summary><pre id="comms-archive-out">Idle.</pre></details></section></main><script>
function v(id){return document.getElementById(id).value.trim()}function b(id){return document.getElementById(id).checked}function csv(id){return v(id).split(',').map(x=>x.trim()).filter(Boolean)}async function jf(url,opt){const r=await fetch(url,opt);const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j,null,2));return j}function show(id,x){document.getElementById(id).textContent=typeof x==='string'?x:JSON.stringify(x,null,2)}function esc(x){return String(x??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}document.getElementById('comms-gateways').onclick=async()=>{try{show('comms-gateways-out',await jf('/manax/api/comms/gateways'))}catch(e){show('comms-gateways-out',String(e))}};document.getElementById('comms-form').onsubmit=async e=>{e.preventDefault();try{const body={channel:v('comms-channel'),operation:v('comms-operation'),to:v('comms-to'),cc:v('comms-cc'),subject:v('comms-subject'),body:v('comms-body'),query:v('comms-query'),target_handle:v('comms-target'),conversation_id:v('comms-conversation'),max_items:Number(v('comms-max')||25),user_command:v('comms-command'),granted_scopes:csv('comms-scopes'),terms_accepted:b('comms-terms'),confirmed:b('comms-confirmed'),confirmation_phrase:v('comms-phrase'),dry_run:b('comms-dry'),submit_network:b('comms-submit'),actor:'comms_pwa'};show('comms-dispatch-out',await jf('/manax/api/comms/dispatch',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)}));await loadArchive()}catch(e){show('comms-dispatch-out',String(e))}};async function loadArchive(){const j=await jf('/manax/api/comms/archive');show('comms-archive-out',j);const subs=(j.telegram_subscriptions||[]).slice(0,8).map(x=>'<article class="tile"><strong>'+esc(x.handle)+'</strong><span>'+esc(x.status)+' '+esc(x.kind)+'</span></article>').join('');const msgs=(j.messages||[]).slice(0,8).map(x=>'<article class="tile"><strong>'+esc(x.channel+' '+x.operation)+'</strong><span>'+esc(x.status+' '+(x.counterparty||''))+'</span><small>'+esc(x.body_preview||'')+'</small></article>').join('');document.getElementById('comms-archive-list').innerHTML=subs+msgs}document.getElementById('comms-archive').onclick=()=>loadArchive().catch(e=>show('comms-archive-out',String(e)));document.getElementById('comms-summary').innerHTML='<article class="tile"><strong>Layer</strong><span>layer104 communications and expanded live clients</span></article><article class="tile"><strong>E-mail</strong><span>SMTP send + inbound gateway archive</span></article><article class="tile"><strong>Telegram</strong><span>MTProto bridge search, join, read, send</span></article>';
</script></body></html>`
