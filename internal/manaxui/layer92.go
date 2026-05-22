package manaxui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/media"
)

// newMediaStore creates the private upload/RAG staging store below the configured runtime root.
func newMediaStore(cfg config.StackConfig) (*media.Store, string) {
	root := filepath.Join(cfg.Runtime.RuntimeRoot, "uploads", "manax-media")
	store, err := media.NewStore(root, media.DefaultMaxUploadBytes, 1000)
	if err != nil {
		return nil, err.Error()
	}
	return store, ""
}

// mediaStoreRoot returns the private media upload root for status pages.
func mediaStoreRoot(store *media.Store) string {
	if store == nil {
		return ""
	}
	return store.Root()
}

// mediaStoreMaxUploadBytes returns the active upload cap for status pages and browser hints.
func mediaStoreMaxUploadBytes(store *media.Store) int64 {
	if store == nil {
		return media.DefaultMaxUploadBytes
	}
	return store.MaxUploadBytes()
}

// serveMediaPage renders the file upload, RAG staging, and browser voice-control workspace.
func (h Handler) serveMediaPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, mediaTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveMediaAssetsAPI lists, uploads, or deletes files in the private media/RAG staging store.
func (h Handler) serveMediaAssetsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.mediaStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"assets": workspace.Assets, "settings": workspace.Settings, "workspace": mediaWorkspaceSummary(workspace), "readiness": h.mediaStore.Readiness()})
	case http.MethodPost:
		request.Body = http.MaxBytesReader(writer, request.Body, h.mediaStore.MaxUploadBytes()+(1<<20))
		if err := request.ParseMultipartForm(h.mediaStore.MaxUploadBytes() + 1<<20); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_multipart_upload", "detail": err.Error()})
			return
		}
		file, header, err := request.FormFile("file")
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "file_required"})
			return
		}
		defer file.Close()
		asset, err := h.mediaStore.StoreUpload(file, header.Filename, header.Header.Get("Content-Type"), splitCSV(request.FormValue("tags")), request.FormValue("note"))
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, http.ErrBodyReadAfterClose) {
				status = http.StatusInternalServerError
			}
			writeJSON(writer, status, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "media_asset_upload", http.StatusOK, "asset_id="+asset.ID+" kind="+asset.Kind+" bytes="+formatInt64(asset.SizeBytes))
		writeJSON(writer, http.StatusOK, map[string]any{"asset": asset})
	case http.MethodDelete:
		deleted, err := h.mediaStore.Delete(request.URL.Query().Get("id"))
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "media_asset_delete", http.StatusOK, "deleted="+boolString(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveMediaSettingsAPI reads or updates voice-mode preferences used by the WebUI shell.
func (h Handler) serveMediaSettingsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.mediaStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"settings": workspace.Settings})
	case http.MethodPost, http.MethodPut:
		var settings media.VoiceSettings
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&settings); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_voice_settings_json"})
			return
		}
		stored, err := h.mediaStore.UpsertSettings(settings)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "media_voice_settings", http.StatusOK, "reply_mode="+stored.ReplyMode+" browser_tts="+boolString(stored.BrowserTTS))
		writeJSON(writer, http.StatusOK, map[string]any{"settings": stored})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveMediaVoiceReadinessAPI reports ASR, VAD, diarization, and browser-TTS readiness without running external tools.
func (h Handler) serveMediaVoiceReadinessAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"readiness": h.mediaStore.Readiness()})
}

// mediaWorkspaceSummary returns compact counters for the Media page status tiles.
func mediaWorkspaceSummary(workspace media.Workspace) map[string]any {
	byKind := make(map[string]int)
	byExtraction := make(map[string]int)
	byJobStatus := make(map[string]int)
	var totalBytes int64
	for _, asset := range workspace.Assets {
		byKind[asset.Kind]++
		byExtraction[asset.ExtractionStatus]++
		totalBytes += asset.SizeBytes
	}
	for _, job := range workspace.ExtractionJobs {
		byJobStatus[job.Status]++
	}
	return map[string]any{"version": workspace.Version, "assets": len(workspace.Assets), "extraction_jobs": len(workspace.ExtractionJobs), "rag_chunks": len(workspace.RAGChunks), "rag_vectors": len(workspace.RAGVectors), "total_bytes": totalBytes, "by_kind": byKind, "by_extraction_status": byExtraction, "by_job_status": byJobStatus, "updated_at": workspace.UpdatedAt}
}

func formatInt64(value int64) string { return fmt.Sprintf("%d", value) }

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// mediaTemplate renders a no-build PWA page for uploads, RAG staging, and voice-mode controls.
const mediaTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} Media</title><style>` + baseCSS + `</style><script defer src="/manax/app.js"></script></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/coverage">Coverage</a><a href="/manax/media">Media</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Media, RAG staging, and voice mode</h1><p class="muted">Upload files up to 100 MiB for local RAG staging. Text-like files receive a bounded preview. Audio, image, PDF, and office files remain explicit external-extractor tasks until ASR, VAD, diarization, OCR, or document parsing is configured.</p><section class="grid" id="media-summary"></section><section class="card wide"><h2>Voice response mode</h2><p class="muted">Browser speech uses the Web Speech API and stores no synthesized audio. Default mode is voice; unsupported browsers silently remain text-only.</p><div class="toolbar"><label>Reply mode <select id="voice-reply-mode"><option value="voice">voice</option><option value="text">text</option></select></label><label>Language <input id="voice-language" value="en-US"></label><label><input id="voice-browser-tts" type="checkbox" checked> Browser TTS</label><button id="voice-save" type="button">Save voice settings</button><button id="voice-test" type="button">Test speech</button></div><pre id="voice-settings">Loading...</pre></section><section class="card wide"><h2>Upload file</h2><form id="media-upload"><label>File <input name="file" type="file" required></label><label>Tags <input name="tags" placeholder="rag, audio, contract"></label><label>Note <input name="note" placeholder="why this file is useful"></label><button type="submit">Upload</button></form><p class="muted">Server storage root and extractor readiness are shown below via /manax/api/media/voice-readiness. Raw file bytes are not cached by the service worker. Continue with <a href="/manax/media/rag">the extraction and RAG workflow</a>.</p></section><section class="card wide"><h2>Dictate a voice note</h2><p class="muted">Records browser microphone audio as WebM and uploads it as a normal RAG-staged audio asset. ASR remains a separate queued extraction step.</p><div class="toolbar"><button id="voice-record-start" type="button">Start recording</button><button id="voice-record-stop" type="button" disabled>Stop and upload</button><span id="voice-record-state" class="muted">idle</span></div></section><section class="card wide"><h2>Voice pipeline readiness</h2><p class="muted">Target speaker policy: loudest_average_speech_stem.</p><pre id="voice-readiness">Loading...</pre></section><section class="card wide"><h2>Uploaded assets</h2><div id="media-assets" class="grid"></div></section><details><summary>Raw media workspace</summary><pre id="media-raw">Loading...</pre></details></main><script>
let mediaState=null;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function tile(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}async function jsonFetch(url,opt){const r=await fetch(url,opt);const j=await r.json();if(!r.ok)throw new Error(j.error||JSON.stringify(j));return j}function render(){const ws=mediaState.workspace||{};document.getElementById('media-summary').innerHTML=tile('Assets',ws.assets||0)+tile('Total bytes',ws.total_bytes||0)+tile('Kinds',esc(JSON.stringify(ws.by_kind||{})))+tile('Extraction',esc(JSON.stringify(ws.by_extraction_status||{})));const st=mediaState.settings||{};document.getElementById('voice-reply-mode').value=st.reply_mode||'voice';document.getElementById('voice-language').value=st.language||'en-US';document.getElementById('voice-browser-tts').checked=!!st.browser_tts;document.getElementById('voice-settings').textContent=JSON.stringify(st,null,2);document.getElementById('voice-readiness').textContent=JSON.stringify(mediaState.readiness||{},null,2);document.getElementById('media-assets').innerHTML=(mediaState.assets||[]).map(a=>tile(a.original_name+' / '+a.kind,'<code>'+esc(a.id)+'</code><br>'+esc(a.size_bytes)+' bytes; '+esc(a.extraction_status)+'<br>sha256 '+esc((a.sha256||'').slice(0,16))+'...<br>'+(a.text_preview?'<details><summary>Text preview</summary><pre>'+esc(a.text_preview)+'</pre></details>':'')+'<button data-delete="'+esc(a.id)+'" type="button">Delete</button>')).join('')||tile('No uploads','Use the upload form to stage files for RAG.');document.querySelectorAll('[data-delete]').forEach(b=>{b.onclick=async()=>{await jsonFetch('/manax/api/media/assets?id='+encodeURIComponent(b.getAttribute('data-delete')),{method:'DELETE'});await load()}});document.getElementById('media-raw').textContent=JSON.stringify(mediaState,null,2)}async function load(){mediaState=await jsonFetch('/manax/api/media/assets');render()}document.getElementById('media-upload').onsubmit=async e=>{e.preventDefault();const fd=new FormData(e.target);await fetch('/manax/api/media/assets',{method:'POST',body:fd}).then(async r=>{const j=await r.json();if(!r.ok)throw new Error(j.error||JSON.stringify(j));return j});e.target.reset();await load()};document.getElementById('voice-save').onclick=async()=>{const body={reply_mode:document.getElementById('voice-reply-mode').value,language:document.getElementById('voice-language').value,browser_tts:document.getElementById('voice-browser-tts').checked};await jsonFetch('/manax/api/media/settings',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});await load()};let recorder=null,recorded=[];document.getElementById('voice-record-start').onclick=async()=>{if(!navigator.mediaDevices||!window.MediaRecorder){alert('MediaRecorder is not available in this browser.');return}const stream=await navigator.mediaDevices.getUserMedia({audio:true});recorded=[];recorder=new MediaRecorder(stream);recorder.ondataavailable=e=>{if(e.data&&e.data.size)recorded.push(e.data)};recorder.onstop=async()=>{stream.getTracks().forEach(t=>t.stop());const blob=new Blob(recorded,{type:'audio/webm'});const fd=new FormData();fd.append('file',blob,'voice-note-'+Date.now()+'.webm');fd.append('tags','voice,audio,dictation');fd.append('note','Browser microphone voice note for ASR/RAG staging');document.getElementById('voice-record-state').textContent='uploading';await fetch('/manax/api/media/assets',{method:'POST',body:fd}).then(async r=>{const j=await r.json();if(!r.ok)throw new Error(j.error||JSON.stringify(j));return j});document.getElementById('voice-record-state').textContent='uploaded';await load()};recorder.start();document.getElementById('voice-record-start').disabled=true;document.getElementById('voice-record-stop').disabled=false;document.getElementById('voice-record-state').textContent='recording'};document.getElementById('voice-record-stop').onclick=()=>{if(recorder&&recorder.state!=='inactive')recorder.stop();document.getElementById('voice-record-start').disabled=false;document.getElementById('voice-record-stop').disabled=true};document.getElementById('voice-test').onclick=()=>{const st=mediaState&&mediaState.settings?mediaState.settings:{};if(!('speechSynthesis' in window)){alert('Browser speechSynthesis is not available.');return}const u=new SpeechSynthesisUtterance('MANAX voice mode is active.');u.lang=st.language||'en-US';speechSynthesis.cancel();speechSynthesis.speak(u)};load().catch(e=>{document.getElementById('media-raw').textContent=String(e)});
</script></body></html>`
