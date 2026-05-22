package manaxui

import (
	"encoding/json"
	"net/http"

	"manax/agent-stack/internal/media"
)

// serveMediaRAGPage renders the staged extraction and local RAG workflow for uploaded assets.
func (h Handler) serveMediaRAGPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, mediaRAGTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveMediaExtractionJobsAPI queues extractor jobs and accepts structured output from deployment workers.
func (h Handler) serveMediaExtractionJobsAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"jobs": workspace.ExtractionJobs, "assets": workspace.Assets, "readiness": h.mediaStore.Readiness()})
	case http.MethodPost:
		var envelope struct {
			Action string `json:"action"`
			media.ExtractionJobRequest
			Output media.ExtractionJobOutput    `json:"output"`
			Worker media.ExtractorWorkerRequest `json:"worker"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&envelope); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_extraction_job_json"})
			return
		}
		switch envelope.Action {
		case "", "queue":
			job, err := h.mediaStore.QueueExtractionJob(envelope.ExtractionJobRequest)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "media_extraction_job_queue", http.StatusOK, "job_id="+job.ID+" asset_id="+job.AssetID+" kind="+job.ExtractorKind)
			writeJSON(writer, http.StatusOK, map[string]any{"job": job})
		case "submit_output":
			job, err := h.mediaStore.SubmitExtractionOutput(envelope.Output)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "media_extraction_output_submit", http.StatusOK, "job_id="+job.ID+" status="+job.Status)
			writeJSON(writer, http.StatusOK, map[string]any{"job": job})
		case "run_worker_once":
			result, err := h.mediaStore.RunExtractorWorkerOnce(request.Context(), envelope.Worker)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			jobID := ""
			if result.Job != nil {
				jobID = result.Job.ID
			}
			h.emit(request, "media_extractor_worker_run", http.StatusOK, "allowed="+boolString(result.Allowed)+" submitted="+boolString(result.Submitted)+" job_id="+jobID)
			writeJSON(writer, http.StatusOK, map[string]any{"result": result})
		default:
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_extraction_action"})
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveMediaRAGIndexAPI rebuilds or lists the local lexical RAG chunk ledger.
func (h Handler) serveMediaRAGIndexAPI(writer http.ResponseWriter, request *http.Request) {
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
		writeJSON(writer, http.StatusOK, map[string]any{"chunks": workspace.RAGChunks, "chunk_count": len(workspace.RAGChunks)})
	case http.MethodPost:
		var req media.RAGIndexRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_rag_index_json"})
			return
		}
		result, err := h.mediaStore.BuildRAGIndex(req)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "media_rag_index_build", http.StatusOK, "chunks="+formatInt64(int64(result.ChunksIndexed))+" total="+formatInt64(int64(result.TotalChunks)))
		writeJSON(writer, http.StatusOK, map[string]any{"result": result})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveMediaRAGSearchAPI evaluates a local lexical RAG query over approved uploaded-file chunks.
func (h Handler) serveMediaRAGSearchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req media.RAGSearchRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_rag_search_json"})
		return
	}
	result, err := h.mediaStore.SearchRAG(req)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "media_rag_search", http.StatusOK, "query="+req.Query+" hits="+formatInt64(int64(len(result.Hits))))
	writeJSON(writer, http.StatusOK, map[string]any{"result": result})
}

// mediaRAGTemplate renders an operator workflow for upload, extraction, approval, indexing, and search.
const mediaRAGTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} Media RAG</title><style>` + baseCSS + `</style><script defer src="/manax/app.js"></script></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/media">Media</a><a href="/manax/media/rag">RAG workflow</a><a href="/manax/coverage">Coverage</a><a href="/manax/crypto">Crypto</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/logs">Logs</a><a href="/manax/sign-out">Sign out</a></nav><main><h1>Media extraction and RAG workflow</h1><p class="muted">Staged flow: upload -> queue extraction -> run a deployment-owned backend extractor worker or submit controlled fixture output -> build local lexical index -> search with source backlinks. Worker execution requires MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER=I_ACCEPT_MEDIA_EXTRACTOR_RISK and server-side command environment variables; browser requests cannot provide executable commands.</p><section class="grid" id="rag-summary"></section><section class="card wide"><h2>1. Assets and extraction queue</h2><div class="toolbar"><button id="refresh" type="button">Refresh</button><button id="run-worker" type="button">Run backend worker once</button><button id="index-all" type="button">Build RAG index</button></div><p class="muted">The backend worker claims one waiting external job, resolves the deployment-owned command, enforces timeout/output limits, validates JSON stdout, and stores accepted output.</p><div id="asset-list" class="grid"></div></section><section class="card wide"><h2>2. Submit structured extractor output</h2><p class="muted">Use this for controlled ASR/VAD/diarization/OCR/document parser fixtures or deployment-owned worker output. Minimal schema: job_id + text + optional language/findings.</p><label>Job id <input id="job-id" placeholder="extract_..."></label><label>Text output <textarea id="job-text" rows="6" placeholder="transcript or parsed text"></textarea></label><div class="toolbar"><input id="job-lang" placeholder="language, e.g. en-US"><input id="job-ref" placeholder="fixture / worker run id"><button id="submit-output" type="button">Submit output</button></div></section><section class="card wide"><h2>3. Review and search local RAG chunks</h2><div class="toolbar"><input id="rag-query" placeholder="search uploaded and extracted text"><button id="rag-search" type="button">Search</button><button id="rag-vector-build" type="button">Build vector index</button><button id="rag-vector-search" type="button">Vector search</button></div><div class="toolbar"><input id="review-chunk-id" placeholder="chunk id"><select id="review-status"><option value="approved">approve</option><option value="rejected">reject</option></select><input id="review-note" placeholder="review note"><button id="review-apply" type="button">Apply review</button></div><div id="rag-results" class="grid"></div></section><section class="card wide"><h2>4. Worker isolation and golden fixtures</h2><p class="muted">Validate ASR/OCR/document-parser fixtures and inspect whether backend extractor commands are wrapped by systemd-run, Firejail, or nsjail. Fixture JSON never launches external commands.</p><div class="toolbar"><button id="isolation-refresh" type="button">Refresh isolation readiness</button><button id="fixture-validate" type="button">Validate fixture JSON</button><button id="audio-fixture-validate" type="button">Validate audio golden fixtures</button><button id="document-fixture-validate" type="button">Validate document provenance fixtures</button><button id="rag-embedding-build" type="button">Build dense embeddings</button></div><textarea id="fixture-json" rows="6" placeholder='{"fixtures":[{"name":"ocr-page-1","extractor_kind":"ocr","require_source_spans":true,"output":{"text":"hello","source_spans":[{"source_type":"page","page_number":1}]}}]}'></textarea><textarea id="advanced-fixture-json" rows="6" placeholder='{"fixtures":[{"name":"audio-ru","expected_transcript_contains":["hello"],"stems":[{"speaker_label":"S0","mean_loudness_dbfs":"-18.0","must_be_target":true}],"output":{"text":"hello","speaker_policy":"loudest_average_speech_stem","source_spans":[{"source_type":"audio_segment","speaker_label":"S0","start_ms":0,"end_ms":1000}]}}]}'></textarea><pre id="isolation-raw">Not loaded.</pre><pre id="fixture-raw">No fixture validation yet.</pre></section><details open><summary>Extractor jobs</summary><pre id="jobs-raw">Loading...</pre></details><details><summary>RAG chunks</summary><pre id="chunks-raw">Loading...</pre></details></main><script>
let state={jobs:[],assets:[],chunks:[]};function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}async function jf(url,opt){const r=await fetch(url,opt);const j=await r.json();if(!r.ok)throw new Error(j.error||JSON.stringify(j));return j}function render(){document.getElementById('rag-summary').innerHTML=card('Assets',esc(state.assets.length))+card('Jobs',esc(state.jobs.length))+card('Chunks',esc(state.chunks.length))+card('Waiting external',esc(state.jobs.filter(j=>j.status==='waiting_external').length));document.getElementById('asset-list').innerHTML=state.assets.map(a=>card(a.original_name+' / '+a.kind,'<code>'+esc(a.id)+'</code><br>'+esc(a.extraction_status)+'<br><button data-queue="'+esc(a.id)+'">Queue extraction</button> <button data-index="'+esc(a.id)+'">Index asset</button>')).join('')||card('No assets','Upload files on /manax/media first.');document.querySelectorAll('[data-queue]').forEach(b=>b.onclick=async()=>{await jf('/manax/api/media/extraction-jobs',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({asset_id:b.dataset.queue,action:'queue',actor:'media_rag_pwa'})});await load()});document.querySelectorAll('[data-index]').forEach(b=>b.onclick=async()=>{await jf('/manax/api/media/rag-index',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({asset_id:b.dataset.index})});await load()});document.getElementById('jobs-raw').textContent=JSON.stringify(state.jobs,null,2);document.getElementById('chunks-raw').textContent=JSON.stringify(state.chunks,null,2)}async function load(){const j=await jf('/manax/api/media/extraction-jobs');const c=await jf('/manax/api/media/rag-index');state.jobs=j.jobs||[];state.assets=j.assets||[];state.chunks=c.chunks||[];render()}document.getElementById('refresh').onclick=load;document.getElementById('run-worker').onclick=async()=>{await jf('/manax/api/media/extraction-jobs',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'run_worker_once',worker:{actor:'media_rag_pwa'}})});await load()};document.getElementById('index-all').onclick=async()=>{await jf('/manax/api/media/rag-index',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({rebuild_all:true})});await load()};document.getElementById('submit-output').onclick=async()=>{await jf('/manax/api/media/extraction-jobs',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'submit_output',output:{job_id:document.getElementById('job-id').value,text:document.getElementById('job-text').value,language:document.getElementById('job-lang').value,external_reference:document.getElementById('job-ref').value}})});await load()};document.getElementById('review-apply').onclick=async()=>{const id=document.getElementById('review-chunk-id').value;await jf('/manax/api/media/rag-approval',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({chunk_ids:[id],status:document.getElementById('review-status').value,reviewer:'media_rag_pwa',note:document.getElementById('review-note').value})});await load()};document.getElementById('rag-search').onclick=async()=>{const j=await jf('/manax/api/media/rag-search',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({query:document.getElementById('rag-query').value,limit:20})});const hits=(j.result&&j.result.hits)||[];document.getElementById('rag-results').innerHTML=hits.map(h=>card(h.chunk.asset_name+' / score '+h.score,'<code>'+esc(h.chunk.asset_id)+'</code><br>'+esc(h.snippet)+'<br><span class="muted">'+esc(h.chunk.source_locator||'')+'</span>')).join('')||card('No hits','Build the index or change the query.')};document.getElementById('rag-vector-build').onclick=async()=>{const j=await jf('/manax/api/media/rag-vectors',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'build',rebuild_all:true})});document.getElementById('rag-results').innerHTML=card('Vector index built','<pre>'+esc(JSON.stringify(j.result,null,2))+'</pre>');await load()};document.getElementById('rag-vector-search').onclick=async()=>{const j=await jf('/manax/api/media/rag-vectors',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'search',search:{query:document.getElementById('rag-query').value,limit:20}})});const hits=(j.result&&j.result.hits)||[];document.getElementById('rag-results').innerHTML=hits.map(h=>card(h.chunk.asset_name+' / vector '+Number(h.score||0).toFixed(3),'<code>'+esc(h.chunk.id)+'</code><br>'+esc(h.snippet)+'<br><span class="muted">'+esc(h.chunk.source_locator||'')+'</span>')).join('')||card('No vector hits',j.result&&j.result.fallback_lexical?'Build the vector index or use lexical search.':'No matching vectors.')};document.getElementById('isolation-refresh').onclick=async()=>{const j=await jf('/manax/api/media/isolation-readiness');document.getElementById('isolation-raw').textContent=JSON.stringify(j,null,2)};document.getElementById('fixture-validate').onclick=async()=>{const body=JSON.parse(document.getElementById('fixture-json').value||'{"fixtures":[]}');const j=await jf('/manax/api/media/extraction-fixtures',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('fixture-raw').textContent=JSON.stringify(j,null,2)};document.getElementById('audio-fixture-validate').onclick=async()=>{const body=JSON.parse(document.getElementById('advanced-fixture-json').value||'{"fixtures":[]}');const j=await jf('/manax/api/media/audio-fixtures',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('fixture-raw').textContent=JSON.stringify(j,null,2)};document.getElementById('document-fixture-validate').onclick=async()=>{const body=JSON.parse(document.getElementById('advanced-fixture-json').value||'{"fixtures":[]}');const j=await jf('/manax/api/media/document-fixtures',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});document.getElementById('fixture-raw').textContent=JSON.stringify(j,null,2)};document.getElementById('rag-embedding-build').onclick=async()=>{const j=await jf('/manax/api/media/rag-embeddings',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({rebuild_all:true,actor:'media_rag_pwa'})});document.getElementById('rag-results').innerHTML=card('Dense embeddings','<pre>'+esc(JSON.stringify(j.result,null,2))+'</pre>');await load()};load().catch(e=>{document.getElementById('jobs-raw').textContent=String(e)});
</script></body></html>`

// serveMediaRAGApprovalAPI applies operator approval or rejection decisions to retained RAG chunks.
func (h Handler) serveMediaRAGApprovalAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req media.RAGApprovalRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_rag_approval_json"})
		return
	}
	result, err := h.mediaStore.ReviewRAGChunks(req)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "media_rag_chunk_review", http.StatusOK, "status="+result.Status+" updated="+formatInt64(int64(result.Updated)))
	writeJSON(writer, http.StatusOK, map[string]any{"result": result})
}
