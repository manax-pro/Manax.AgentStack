package media

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// ExtractorKindLocalText extracts bounded UTF-8 text from text-like uploads without invoking external tools.
	ExtractorKindLocalText = "local_text"
	// ExtractorKindASR describes a speech-to-text extraction job for audio-like uploads.
	ExtractorKindASR = "asr"
	// ExtractorKindVAD describes a voice-activity detection job used before ASR or diarization.
	ExtractorKindVAD = "vad"
	// ExtractorKindDiarization describes a speaker-separation job whose target stem follows SpeakerPolicy.
	ExtractorKindDiarization = "diarization"
	// ExtractorKindOCR describes an image text-recognition job.
	ExtractorKindOCR = "ocr"
	// ExtractorKindDocumentParse describes a structured document parser job for PDF and office formats.
	ExtractorKindDocumentParse = "document_parse"
)

const (
	// ExtractionJobStatusQueued records a durable job that has not yet been processed by the local queue.
	ExtractionJobStatusQueued = "queued"
	// ExtractionJobStatusWaitingExternal records a job that requires a deployment-owned extractor command or worker.
	ExtractionJobStatusWaitingExternal = "waiting_external"
	// ExtractionJobStatusCompleted records a job with validated structured text output.
	ExtractionJobStatusCompleted = "completed"
	// ExtractionJobStatusFailed records a job that could not produce accepted structured output.
	ExtractionJobStatusFailed = "failed"
	// ExtractionJobStatusRejected records a job request rejected by policy before processing.
	ExtractionJobStatusRejected = "rejected"
)

const (
	// RAGChunkApprovalApproved allows a chunk to participate in agent retrieval and lexical search.
	RAGChunkApprovalApproved = "approved"
	// RAGChunkApprovalRejected excludes a chunk from retrieval without deleting its provenance.
	RAGChunkApprovalRejected = "rejected"
)

const (
	// DefaultExtractionTimeoutSeconds bounds external extractor execution once a deployment worker is added.
	DefaultExtractionTimeoutSeconds = 120
	// DefaultExtractionMaxOutputBytes bounds accepted structured extraction text to avoid unbounded JSON workspaces.
	DefaultExtractionMaxOutputBytes = 1 * 1024 * 1024
	// DefaultExtractionMaxCPUSeconds records a conservative per-job CPU budget for future worker isolation.
	DefaultExtractionMaxCPUSeconds = 120
	// DefaultExtractionMaxMemoryMB records a conservative memory budget for future worker isolation.
	DefaultExtractionMaxMemoryMB = 1024
	// DefaultRAGChunkChars is the default maximum character count stored in one lexical RAG chunk.
	DefaultRAGChunkChars = 1200
	// DefaultRAGChunkOverlapChars is the default overlap used to preserve context across adjacent chunks.
	DefaultRAGChunkOverlapChars = 160
)

// ExtractionJobRequest describes one explicit extractor-queue request for a stored media asset.
type ExtractionJobRequest struct {
	// AssetID identifies the uploaded asset to extract.
	AssetID string `json:"asset_id"`
	// ExtractorKind is local_text, asr, vad, diarization, ocr, or document_parse.
	ExtractorKind string `json:"extractor_kind,omitempty"`
	// TimeoutSeconds is the requested wall-clock limit for a future external extractor worker.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// MaxCPUSeconds is the requested CPU budget for a future isolated extractor worker.
	MaxCPUSeconds int `json:"max_cpu_seconds,omitempty"`
	// MaxMemoryMB is the requested memory budget for a future isolated extractor worker.
	MaxMemoryMB int `json:"max_memory_mb,omitempty"`
	// MaxOutputBytes caps structured output accepted into the JSON ledger.
	MaxOutputBytes int64 `json:"max_output_bytes,omitempty"`
	// Actor identifies the UI, API client, or automation that queued the job.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale for the extraction request.
	Note string `json:"note,omitempty"`
}

// ExtractionSourceSpan records page, slide, cell, audio, or speaker-level provenance returned by an extractor.
type ExtractionSourceSpan struct {
	// SourceType is page, slide, sheet, audio_segment, speaker_stem, or another bounded extractor-specific label.
	SourceType string `json:"source_type,omitempty"`
	// Label is a compact human-readable source locator such as page 2, slide 5, or Sheet1!A1:C9.
	Label string `json:"label,omitempty"`
	// PageNumber stores a one-based page number for PDF/image-derived document output when known.
	PageNumber int `json:"page_number,omitempty"`
	// SlideNumber stores a one-based slide number for presentation parser output when known.
	SlideNumber int `json:"slide_number,omitempty"`
	// SheetName stores the worksheet name for spreadsheet parser output when known.
	SheetName string `json:"sheet_name,omitempty"`
	// CellRange stores an A1-style cell range for spreadsheet parser output when known.
	CellRange string `json:"cell_range,omitempty"`
	// StartMs stores the audio/video segment start offset in milliseconds when known.
	StartMs int64 `json:"start_ms,omitempty"`
	// EndMs stores the audio/video segment end offset in milliseconds when known.
	EndMs int64 `json:"end_ms,omitempty"`
	// SpeakerLabel stores the extractor-local speaker label when diarization output was used.
	SpeakerLabel string `json:"speaker_label,omitempty"`
	// MeanLoudnessDBFS stores the segment or stem mean loudness evidence used by speaker-selection policy.
	MeanLoudnessDBFS string `json:"mean_loudness_dbfs,omitempty"`
}

// ExtractionJobOutput stores validated structured output submitted by a deployment-owned extractor worker.
type ExtractionJobOutput struct {
	// JobID identifies the queued job whose output is being submitted.
	JobID string `json:"job_id"`
	// Text contains accepted ASR, OCR, document parsing, or diarization transcript text.
	Text string `json:"text,omitempty"`
	// Language is an optional BCP-47 language hint inferred by the extractor.
	Language string `json:"language,omitempty"`
	// SpeakerPolicy records the speaker-selection policy used when diarization output is reduced.
	SpeakerPolicy string `json:"speaker_policy,omitempty"`
	// MeanLoudnessDBFS records the target stem's mean loudness when a diarization/audio worker reports it.
	MeanLoudnessDBFS string `json:"mean_loudness_dbfs,omitempty"`
	// ExternalReference stores a no-secret worker run id or fixture id for auditability.
	ExternalReference string `json:"external_reference,omitempty"`
	// Findings stores bounded extractor warnings that should be visible to the operator.
	Findings []string `json:"findings,omitempty"`
	// SourceSpans stores optional bounded provenance spans for OCR, document parsing, ASR, and diarization output.
	SourceSpans []ExtractionSourceSpan `json:"source_spans,omitempty"`
}

// ExtractionJob stores one durable extractor job and its accepted structured output metadata.
type ExtractionJob struct {
	// ID is the stable local job identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the job was queued.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the job status or output last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// AssetID identifies the uploaded asset processed by the job.
	AssetID string `json:"asset_id"`
	// AssetName repeats the asset filename for operator-facing queues.
	AssetName string `json:"asset_name,omitempty"`
	// AssetKind repeats the media kind to keep job listings independent from current asset state.
	AssetKind string `json:"asset_kind,omitempty"`
	// ExtractorKind is local_text, asr, vad, diarization, ocr, or document_parse.
	ExtractorKind string `json:"extractor_kind"`
	// Status is queued, waiting_external, completed, failed, or rejected.
	Status string `json:"status"`
	// TimeoutSeconds records the wall-clock budget expected by an external worker.
	TimeoutSeconds int `json:"timeout_seconds"`
	// MaxCPUSeconds records the CPU budget expected by an isolated external worker.
	MaxCPUSeconds int `json:"max_cpu_seconds"`
	// MaxMemoryMB records the memory budget expected by an isolated external worker.
	MaxMemoryMB int `json:"max_memory_mb"`
	// MaxOutputBytes bounds structured text accepted back into the workspace.
	MaxOutputBytes int64 `json:"max_output_bytes"`
	// CommandEnv is the deployment-owned environment variable expected to point at the worker command.
	CommandEnv string `json:"command_env,omitempty"`
	// StructuredOutputSchema documents the minimal JSON shape that worker output must satisfy.
	StructuredOutputSchema string `json:"structured_output_schema"`
	// TextOutput stores bounded accepted extraction text for RAG indexing.
	TextOutput string `json:"text_output,omitempty"`
	// Language stores an optional language hint returned by an extractor worker.
	Language string `json:"language,omitempty"`
	// SpeakerPolicy records the configured target-speaker reduction policy for audio and diarization jobs.
	SpeakerPolicy string `json:"speaker_policy,omitempty"`
	// MeanLoudnessDBFS stores optional target-stem loudness evidence from audio workers.
	MeanLoudnessDBFS string `json:"mean_loudness_dbfs,omitempty"`
	// ExternalReference stores a no-secret worker run id or fixture id.
	ExternalReference string `json:"external_reference,omitempty"`
	// WorkerStartedAt records when the backend worker started an external process for this job.
	WorkerStartedAt time.Time `json:"worker_started_at,omitempty"`
	// WorkerFinishedAt records when the backend worker finished processing this job.
	WorkerFinishedAt time.Time `json:"worker_finished_at,omitempty"`
	// WorkerRuntimeMs stores wall-clock runtime measured by the backend worker.
	WorkerRuntimeMs int64 `json:"worker_runtime_ms,omitempty"`
	// WorkerExitCode stores the child-process exit code when an external command was started.
	WorkerExitCode int `json:"worker_exit_code,omitempty"`
	// WorkerCommandDigestSHA256 fingerprints the deployment-owned argv vector without logging raw arguments.
	WorkerCommandDigestSHA256 string `json:"worker_command_digest_sha256,omitempty"`
	// WorkerStderrExcerpt stores a bounded stderr prefix for operator diagnostics without retaining full logs.
	WorkerStderrExcerpt string `json:"worker_stderr_excerpt,omitempty"`
	// Actor identifies the UI, API client, or automation that queued or updated the job.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale for the job.
	Note string `json:"note,omitempty"`
	// Findings lists queue, policy, or extractor warnings that should stay visible in the WebUI.
	Findings []string `json:"findings,omitempty"`
	// SourceSpans stores normalized provenance spans accepted from structured extractor output.
	SourceSpans []ExtractionSourceSpan `json:"source_spans,omitempty"`
}

// RAGIndexRequest describes a deterministic lexical index rebuild for uploaded and extracted text.
type RAGIndexRequest struct {
	// AssetID limits the index rebuild to one asset when set.
	AssetID string `json:"asset_id,omitempty"`
	// RebuildAll clears and rebuilds all chunks when true.
	RebuildAll bool `json:"rebuild_all,omitempty"`
	// ChunkChars overrides DefaultRAGChunkChars within safe bounds.
	ChunkChars int `json:"chunk_chars,omitempty"`
	// OverlapChars overrides DefaultRAGChunkOverlapChars within safe bounds.
	OverlapChars int `json:"overlap_chars,omitempty"`
}

// RAGChunk stores one text chunk and enough provenance to trace it back to an uploaded asset or extractor job.
type RAGChunk struct {
	// ID is the stable local chunk identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this chunk was produced.
	CreatedAt time.Time `json:"created_at"`
	// AssetID identifies the uploaded asset that produced this chunk.
	AssetID string `json:"asset_id"`
	// AssetName repeats the asset filename to make search results self-contained.
	AssetName string `json:"asset_name,omitempty"`
	// SourceJobID links the chunk to the extractor job output when applicable.
	SourceJobID string `json:"source_job_id,omitempty"`
	// SourceKind is asset_preview or extraction_output.
	SourceKind string `json:"source_kind"`
	// ChunkIndex is the zero-based order within the source text.
	ChunkIndex int `json:"chunk_index"`
	// Text contains bounded indexed text with provenance retained in the workspace.
	Text string `json:"text"`
	// TextSHA256 is the digest of Text for duplicate detection and audit.
	TextSHA256 string `json:"text_sha256"`
	// Tags copies normalized asset tags into the index for filterable RAG search.
	Tags []string `json:"tags,omitempty"`
	// ApprovalStatus is approved or rejected and controls default retrieval eligibility.
	ApprovalStatus string `json:"approval_status,omitempty"`
	// ReviewedAt records when ApprovalStatus was last changed by an operator or automation.
	ReviewedAt time.Time `json:"reviewed_at,omitempty"`
	// ReviewedBy identifies the UI, operator, or automation that last reviewed this chunk.
	ReviewedBy string `json:"reviewed_by,omitempty"`
	// ReviewNote stores bounded rationale for approval or rejection.
	ReviewNote string `json:"review_note,omitempty"`
	// SourceLocator stores the compact page, slide, cell, audio, or speaker locator inherited from extractor provenance.
	SourceLocator string `json:"source_locator,omitempty"`
	// PageNumber stores the one-based page number when this chunk came from paged parser output.
	PageNumber int `json:"page_number,omitempty"`
	// SlideNumber stores the one-based slide number when this chunk came from presentation parser output.
	SlideNumber int `json:"slide_number,omitempty"`
	// StartMs stores the start offset for audio/video-derived chunks when known.
	StartMs int64 `json:"start_ms,omitempty"`
	// EndMs stores the end offset for audio/video-derived chunks when known.
	EndMs int64 `json:"end_ms,omitempty"`
}

// RAGIndexResult summarizes one index rebuild without returning every chunk twice.
type RAGIndexResult struct {
	// GeneratedAt is the UTC time when the rebuild finished.
	GeneratedAt time.Time `json:"generated_at"`
	// AssetsIndexed counts assets that contributed at least one chunk.
	AssetsIndexed int `json:"assets_indexed"`
	// ChunksIndexed counts chunks written by this rebuild.
	ChunksIndexed int `json:"chunks_indexed"`
	// TotalChunks is the total retained chunk count after the rebuild.
	TotalChunks int `json:"total_chunks"`
	// Findings lists assets that could not be indexed and why.
	Findings []string `json:"findings,omitempty"`
}

// RAGSearchRequest describes one lexical search over the local uploaded-file RAG chunk ledger.
type RAGSearchRequest struct {
	// Query is the operator-entered search text.
	Query string `json:"query"`
	// AssetID optionally limits search to one uploaded asset.
	AssetID string `json:"asset_id,omitempty"`
	// IncludeRejected includes chunks the operator rejected from normal retrieval.
	IncludeRejected bool `json:"include_rejected,omitempty"`
	// Limit caps returned matches.
	Limit int `json:"limit,omitempty"`
}

// RAGApprovalRequest describes a review decision for one or more retained RAG chunks.
type RAGApprovalRequest struct {
	// ChunkIDs identifies chunks to approve or reject.
	ChunkIDs []string `json:"chunk_ids"`
	// Status is approved or rejected.
	Status string `json:"status"`
	// Reviewer identifies the UI, operator, or automation that made the decision.
	Reviewer string `json:"reviewer,omitempty"`
	// Note stores bounded review rationale for later audit.
	Note string `json:"note,omitempty"`
}

// RAGApprovalResult summarizes a chunk-review operation.
type RAGApprovalResult struct {
	// GeneratedAt is the UTC time when the review was applied.
	GeneratedAt time.Time `json:"generated_at"`
	// Updated counts chunks whose status was changed.
	Updated int `json:"updated"`
	// Status is the normalized status applied to all matched chunks.
	Status string `json:"status"`
	// Findings lists requested chunk IDs that could not be updated.
	Findings []string `json:"findings,omitempty"`
}

// RAGSearchHit stores one scored lexical match with source provenance.
type RAGSearchHit struct {
	// Chunk identifies the matched RAG chunk.
	Chunk RAGChunk `json:"chunk"`
	// Score is a deterministic lexical relevance score.
	Score int `json:"score"`
	// Snippet is a bounded display excerpt from the matched chunk.
	Snippet string `json:"snippet"`
}

// RAGSearchResult stores the matches and basic search diagnostics.
type RAGSearchResult struct {
	// GeneratedAt is the UTC time when search was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized query used for scoring.
	Query string `json:"query"`
	// Hits contains highest-scoring chunks first.
	Hits []RAGSearchHit `json:"hits"`
	// TotalChunks is the total chunk count considered before filtering.
	TotalChunks int `json:"total_chunks"`
}

// QueueExtractionJob records an extraction job and immediately completes only safe local-text jobs.
func (s *Store) QueueExtractionJob(request ExtractionJobRequest) (ExtractionJob, error) {
	if s == nil {
		return ExtractionJob{}, errors.New("media store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExtractionJob{}, err
	}
	asset, ok := findAsset(workspace.Assets, sanitizeID(request.AssetID))
	if !ok {
		return ExtractionJob{}, errors.New("asset not found")
	}
	now := time.Now().UTC()
	job := normalizeExtractionJobRequest(request, asset, now)
	if job.ExtractorKind == ExtractorKindLocalText {
		job = s.completeLocalTextJob(job, asset)
	} else {
		job.Status = ExtractionJobStatusWaitingExternal
		job.Findings = append(job.Findings, "external extractor execution is intentionally staged; submit structured output from a deployment-owned worker")
	}
	workspace.ExtractionJobs = append([]ExtractionJob{job}, workspace.ExtractionJobs...)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return ExtractionJob{}, err
	}
	return job, nil
}

// SubmitExtractionOutput validates and stores structured output from a deployment-owned extractor worker or fixture.
func (s *Store) SubmitExtractionOutput(output ExtractionJobOutput) (ExtractionJob, error) {
	if s == nil {
		return ExtractionJob{}, errors.New("media store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExtractionJob{}, err
	}
	jobID := sanitizeID(output.JobID)
	if jobID == "" {
		return ExtractionJob{}, errors.New("job id is required")
	}
	for index := range workspace.ExtractionJobs {
		if workspace.ExtractionJobs[index].ID != jobID {
			continue
		}
		job := &workspace.ExtractionJobs[index]
		text := bounded(strings.ReplaceAll(output.Text, "\x00", ""), int(job.MaxOutputBytes))
		if strings.TrimSpace(text) == "" {
			job.Status = ExtractionJobStatusFailed
			job.Findings = append(job.Findings, "structured output did not contain non-empty text")
		} else {
			job.Status = ExtractionJobStatusCompleted
			job.TextOutput = strings.TrimSpace(text)
		}
		job.Language = bounded(output.Language, 32)
		job.SpeakerPolicy = bounded(firstNonEmpty(output.SpeakerPolicy, job.SpeakerPolicy, "loudest_average_speech_stem"), 80)
		job.MeanLoudnessDBFS = bounded(output.MeanLoudnessDBFS, 40)
		job.ExternalReference = bounded(output.ExternalReference, 160)
		job.SourceSpans = normalizeExtractionSourceSpans(output.SourceSpans, 32)
		job.Findings = append(job.Findings, boundedFindings(output.Findings, 8)...)
		job.UpdatedAt = time.Now().UTC()
		workspace.UpdatedAt = job.UpdatedAt
		if err := s.saveLocked(workspace); err != nil {
			return ExtractionJob{}, err
		}
		return *job, nil
	}
	return ExtractionJob{}, errors.New("extraction job not found")
}

// BuildRAGIndex rebuilds lexical chunks from text previews and completed extraction outputs.
func (s *Store) BuildRAGIndex(request RAGIndexRequest) (RAGIndexResult, error) {
	if s == nil {
		return RAGIndexResult{}, errors.New("media store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RAGIndexResult{}, err
	}
	now := time.Now().UTC()
	assetID := sanitizeID(request.AssetID)
	chunkChars, overlapChars := normalizeChunking(request.ChunkChars, request.OverlapChars)
	if request.RebuildAll || assetID == "" {
		workspace.RAGChunks = []RAGChunk{}
	} else {
		workspace.RAGChunks = filterChunksByAsset(workspace.RAGChunks, assetID)
	}
	result := RAGIndexResult{GeneratedAt: now}
	for _, asset := range workspace.Assets {
		if assetID != "" && asset.ID != assetID {
			continue
		}
		texts := assetIndexTexts(asset, workspace.ExtractionJobs)
		if len(texts) == 0 {
			result.Findings = append(result.Findings, "asset "+asset.ID+" has no ready text or completed extraction output")
			continue
		}
		assetContributed := false
		for _, source := range texts {
			chunks := chunkText(source.text, chunkChars, overlapChars)
			for index, text := range chunks {
				chunk := RAGChunk{ID: newID("rag", now, asset.ID, source.jobID, fmt.Sprintf("%d", index), digestText(text)), CreatedAt: now, AssetID: asset.ID, AssetName: asset.OriginalName, SourceJobID: source.jobID, SourceKind: source.kind, ChunkIndex: index, Text: text, TextSHA256: digestText(text), Tags: append([]string{}, asset.Tags...), ApprovalStatus: RAGChunkApprovalApproved, SourceLocator: sourceLocator(source.sourceSpan), PageNumber: source.sourceSpan.PageNumber, SlideNumber: source.sourceSpan.SlideNumber, StartMs: source.sourceSpan.StartMs, EndMs: source.sourceSpan.EndMs}
				workspace.RAGChunks = append(workspace.RAGChunks, chunk)
				result.ChunksIndexed++
				assetContributed = true
			}
		}
		if assetContributed {
			result.AssetsIndexed++
		}
	}
	sort.SliceStable(workspace.RAGChunks, func(i int, j int) bool {
		if workspace.RAGChunks[i].AssetID == workspace.RAGChunks[j].AssetID {
			return workspace.RAGChunks[i].ChunkIndex < workspace.RAGChunks[j].ChunkIndex
		}
		return workspace.RAGChunks[i].CreatedAt.After(workspace.RAGChunks[j].CreatedAt)
	})
	workspace.UpdatedAt = now
	result.TotalChunks = len(workspace.RAGChunks)
	if err := s.saveLocked(workspace); err != nil {
		return RAGIndexResult{}, err
	}
	return result, nil
}

// SearchRAG returns deterministic lexical matches over the local RAG chunk ledger.
func (s *Store) SearchRAG(request RAGSearchRequest) (RAGSearchResult, error) {
	if s == nil {
		return RAGSearchResult{}, errors.New("media store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return RAGSearchResult{}, err
	}
	query := strings.TrimSpace(request.Query)
	terms := tokenize(query)
	if len(terms) == 0 {
		return RAGSearchResult{GeneratedAt: time.Now().UTC(), Query: query, TotalChunks: len(workspace.RAGChunks), Hits: []RAGSearchHit{}}, nil
	}
	assetID := sanitizeID(request.AssetID)
	limit := request.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	hits := make([]RAGSearchHit, 0, minInt(limit, len(workspace.RAGChunks)))
	for _, chunk := range workspace.RAGChunks {
		if assetID != "" && chunk.AssetID != assetID {
			continue
		}
		if !request.IncludeRejected && chunk.ApprovalStatus == RAGChunkApprovalRejected {
			continue
		}
		score := scoreChunk(chunk, terms)
		if score <= 0 {
			continue
		}
		hits = append(hits, RAGSearchHit{Chunk: chunk, Score: score, Snippet: bounded(chunk.Text, 320)})
	}
	sort.SliceStable(hits, func(i int, j int) bool {
		if hits[i].Score == hits[j].Score {
			return hits[i].Chunk.CreatedAt.After(hits[j].Chunk.CreatedAt)
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return RAGSearchResult{GeneratedAt: time.Now().UTC(), Query: query, Hits: hits, TotalChunks: len(workspace.RAGChunks)}, nil
}

// ReviewRAGChunks approves or rejects retained RAG chunks without deleting provenance.
func (s *Store) ReviewRAGChunks(request RAGApprovalRequest) (RAGApprovalResult, error) {
	if s == nil {
		return RAGApprovalResult{}, errors.New("media store is disabled")
	}
	status := strings.ToLower(strings.TrimSpace(request.Status))
	if status != RAGChunkApprovalApproved && status != RAGChunkApprovalRejected {
		return RAGApprovalResult{}, errors.New("rag chunk status must be approved or rejected")
	}
	ids := make(map[string]struct{}, len(request.ChunkIDs))
	for _, id := range request.ChunkIDs {
		id = sanitizeID(id)
		if id != "" {
			ids[id] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return RAGApprovalResult{}, errors.New("at least one chunk id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RAGApprovalResult{}, err
	}
	now := time.Now().UTC()
	result := RAGApprovalResult{GeneratedAt: now, Status: status}
	for index := range workspace.RAGChunks {
		if _, ok := ids[workspace.RAGChunks[index].ID]; !ok {
			continue
		}
		workspace.RAGChunks[index].ApprovalStatus = status
		workspace.RAGChunks[index].ReviewedAt = now
		workspace.RAGChunks[index].ReviewedBy = bounded(request.Reviewer, 80)
		workspace.RAGChunks[index].ReviewNote = bounded(request.Note, 300)
		delete(ids, workspace.RAGChunks[index].ID)
		result.Updated++
	}
	for id := range ids {
		result.Findings = append(result.Findings, "chunk not found: "+id)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return RAGApprovalResult{}, err
	}
	return result, nil
}

func normalizeExtractionJobRequest(request ExtractionJobRequest, asset Asset, now time.Time) ExtractionJob {
	kind := normalizeExtractorKind(request.ExtractorKind, asset.Kind)
	maxOutputBytes := request.MaxOutputBytes
	if maxOutputBytes <= 0 || maxOutputBytes > DefaultExtractionMaxOutputBytes {
		maxOutputBytes = DefaultExtractionMaxOutputBytes
	}
	job := ExtractionJob{ID: newID("extract", now, asset.ID, kind), CreatedAt: now, UpdatedAt: now, AssetID: asset.ID, AssetName: asset.OriginalName, AssetKind: asset.Kind, ExtractorKind: kind, Status: ExtractionJobStatusQueued, TimeoutSeconds: boundedPositive(request.TimeoutSeconds, DefaultExtractionTimeoutSeconds, 5, 900), MaxCPUSeconds: boundedPositive(request.MaxCPUSeconds, DefaultExtractionMaxCPUSeconds, 5, 900), MaxMemoryMB: boundedPositive(request.MaxMemoryMB, DefaultExtractionMaxMemoryMB, 128, 8192), MaxOutputBytes: maxOutputBytes, CommandEnv: commandEnvForExtractor(kind), StructuredOutputSchema: `{"text":"string","language":"optional BCP-47","speaker_policy":"optional string","findings":"optional string[]","source_spans":"optional provenance span[]"}`, SpeakerPolicy: "loudest_average_speech_stem", Actor: bounded(request.Actor, 80), Note: bounded(request.Note, 500)}
	return job
}

func (s *Store) completeLocalTextJob(job ExtractionJob, asset Asset) ExtractionJob {
	path, err := safeAssetPath(s.root, asset.RelativePath)
	if err != nil {
		job.Status = ExtractionJobStatusFailed
		job.Findings = append(job.Findings, err.Error())
		return job
	}
	preview, err := readTextPreview(path, job.MaxOutputBytes)
	if err != nil || strings.TrimSpace(preview) == "" {
		job.Status = ExtractionJobStatusFailed
		if err != nil {
			job.Findings = append(job.Findings, err.Error())
		} else {
			job.Findings = append(job.Findings, "text preview was empty")
		}
		return job
	}
	job.Status = ExtractionJobStatusCompleted
	job.TextOutput = preview
	return job
}

func safeAssetPath(root string, relative string) (string, error) {
	root = filepath.Clean(root)
	candidate := filepath.Clean(filepath.Join(root, filepath.FromSlash(relative)))
	withSeparator := root + string(os.PathSeparator)
	if candidate != root && !strings.HasPrefix(candidate, withSeparator) {
		return "", errors.New("asset path escapes media root")
	}
	return candidate, nil
}

func findAsset(assets []Asset, id string) (Asset, bool) {
	for _, asset := range assets {
		if asset.ID == id {
			return asset, true
		}
	}
	return Asset{}, false
}

func normalizeExtractorKind(kind string, assetKind string) string {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" {
		switch kind {
		case ExtractorKindLocalText, ExtractorKindASR, ExtractorKindVAD, ExtractorKindDiarization, ExtractorKindOCR, ExtractorKindDocumentParse:
			return kind
		}
	}
	switch assetKind {
	case AssetKindText:
		return ExtractorKindLocalText
	case AssetKindAudio:
		return ExtractorKindASR
	case AssetKindImage:
		return ExtractorKindOCR
	case AssetKindDocument:
		return ExtractorKindDocumentParse
	default:
		return ExtractorKindLocalText
	}
}

func commandEnvForExtractor(kind string) string {
	switch kind {
	case ExtractorKindASR:
		return "MANAX_ASR_COMMAND"
	case ExtractorKindVAD:
		return "MANAX_VAD_COMMAND"
	case ExtractorKindDiarization:
		return "MANAX_DIARIZATION_COMMAND"
	case ExtractorKindOCR:
		return "MANAX_OCR_COMMAND"
	case ExtractorKindDocumentParse:
		return "MANAX_DOCUMENT_PARSER_COMMAND"
	default:
		return ""
	}
}

func boundedPositive(value int, fallback int, minimum int, maximum int) int {
	if value <= 0 {
		value = fallback
	}
	if value < minimum {
		return minimum
	}
	if value > maximum {
		return maximum
	}
	return value
}

type indexTextSource struct {
	kind       string
	jobID      string
	text       string
	sourceSpan ExtractionSourceSpan
}

func assetIndexTexts(asset Asset, jobs []ExtractionJob) []indexTextSource {
	texts := []indexTextSource{}
	if asset.ExtractionStatus == ExtractionStatusReady && strings.TrimSpace(asset.TextPreview) != "" {
		texts = append(texts, indexTextSource{kind: "asset_preview", text: asset.TextPreview})
	}
	for _, job := range jobs {
		if job.AssetID != asset.ID || job.Status != ExtractionJobStatusCompleted || strings.TrimSpace(job.TextOutput) == "" {
			continue
		}
		texts = append(texts, indexTextSource{kind: "extraction_output", jobID: job.ID, text: job.TextOutput, sourceSpan: firstExtractionSourceSpan(job.SourceSpans)})
	}
	return texts
}

func filterChunksByAsset(chunks []RAGChunk, assetID string) []RAGChunk {
	kept := chunks[:0]
	for _, chunk := range chunks {
		if chunk.AssetID == assetID {
			continue
		}
		kept = append(kept, chunk)
	}
	return kept
}

func normalizeChunking(chunkChars int, overlapChars int) (int, int) {
	if chunkChars <= 0 {
		chunkChars = DefaultRAGChunkChars
	}
	if chunkChars < 200 {
		chunkChars = 200
	}
	if chunkChars > 4000 {
		chunkChars = 4000
	}
	if overlapChars < 0 {
		overlapChars = 0
	}
	if overlapChars >= chunkChars/2 {
		overlapChars = chunkChars / 5
	}
	return chunkChars, overlapChars
}

func chunkText(text string, chunkChars int, overlapChars int) []string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return nil
	}
	chunks := []string{}
	step := chunkChars - overlapChars
	if step <= 0 {
		step = chunkChars
	}
	for start := 0; start < len(runes); start += step {
		end := start + chunkChars
		if end > len(runes) {
			end = len(runes)
		}
		chunk := strings.TrimSpace(string(runes[start:end]))
		if chunk != "" {
			chunks = append(chunks, chunk)
		}
		if end == len(runes) {
			break
		}
	}
	return chunks
}

func tokenize(value string) []string {
	fields := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r >= 'а' && r <= 'я' || r == 'ё')
	})
	seen := make(map[string]struct{})
	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if len([]rune(field)) < 2 {
			continue
		}
		if _, ok := seen[field]; ok {
			continue
		}
		seen[field] = struct{}{}
		terms = append(terms, field)
	}
	return terms
}

func scoreChunk(chunk RAGChunk, terms []string) int {
	text := strings.ToLower(chunk.Text)
	name := strings.ToLower(chunk.AssetName)
	tagText := strings.ToLower(strings.Join(chunk.Tags, " "))
	score := 0
	for _, term := range terms {
		if strings.Contains(text, term) {
			score += 10
		}
		if strings.Contains(name, term) {
			score += 3
		}
		if strings.Contains(tagText, term) {
			score += 2
		}
	}
	return score
}

func digestText(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

func boundedFindings(values []string, limit int) []string {
	if limit <= 0 || len(values) == 0 {
		return nil
	}
	result := make([]string, 0, minInt(limit, len(values)))
	for _, value := range values {
		value = bounded(value, 300)
		if value == "" {
			continue
		}
		result = append(result, value)
		if len(result) >= limit {
			break
		}
	}
	return result
}

// normalizeExtractionSourceSpans bounds extractor provenance so worker output cannot bloat the workspace.
func normalizeExtractionSourceSpans(spans []ExtractionSourceSpan, limit int) []ExtractionSourceSpan {
	if limit <= 0 || len(spans) == 0 {
		return nil
	}
	result := make([]ExtractionSourceSpan, 0, minInt(limit, len(spans)))
	for _, span := range spans {
		normalized := ExtractionSourceSpan{
			SourceType:       bounded(span.SourceType, 40),
			Label:            bounded(span.Label, 120),
			PageNumber:       positiveInt(span.PageNumber),
			SlideNumber:      positiveInt(span.SlideNumber),
			SheetName:        bounded(span.SheetName, 80),
			CellRange:        bounded(span.CellRange, 80),
			StartMs:          nonNegativeInt64(span.StartMs),
			EndMs:            nonNegativeInt64(span.EndMs),
			SpeakerLabel:     bounded(span.SpeakerLabel, 80),
			MeanLoudnessDBFS: bounded(span.MeanLoudnessDBFS, 40),
		}
		if sourceLocator(normalized) == "" && normalized.SourceType == "" {
			continue
		}
		result = append(result, normalized)
		if len(result) >= limit {
			break
		}
	}
	return result
}

// firstExtractionSourceSpan returns the primary provenance span for coarse chunk-level traceability.
func firstExtractionSourceSpan(spans []ExtractionSourceSpan) ExtractionSourceSpan {
	if len(spans) == 0 {
		return ExtractionSourceSpan{}
	}
	return spans[0]
}

// sourceLocator renders a compact source locator for UI search results and approval review.
func sourceLocator(span ExtractionSourceSpan) string {
	parts := []string{}
	if span.Label != "" {
		parts = append(parts, span.Label)
	}
	if span.PageNumber > 0 {
		parts = append(parts, fmt.Sprintf("page %d", span.PageNumber))
	}
	if span.SlideNumber > 0 {
		parts = append(parts, fmt.Sprintf("slide %d", span.SlideNumber))
	}
	if span.SheetName != "" || span.CellRange != "" {
		parts = append(parts, strings.Trim(strings.TrimSpace(span.SheetName)+" "+strings.TrimSpace(span.CellRange), " "))
	}
	if span.StartMs > 0 || span.EndMs > 0 {
		parts = append(parts, fmt.Sprintf("%d-%d ms", span.StartMs, span.EndMs))
	}
	if span.SpeakerLabel != "" {
		parts = append(parts, "speaker "+span.SpeakerLabel)
	}
	return bounded(strings.Join(parts, "; "), 200)
}

// positiveInt drops negative provenance coordinates from untrusted extractor output.
func positiveInt(value int) int {
	if value < 0 {
		return 0
	}
	return value
}

// nonNegativeInt64 drops negative timing coordinates from untrusted extractor output.
func nonNegativeInt64(value int64) int64 {
	if value < 0 {
		return 0
	}
	return value
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func minInt(a int, b int) int {
	if a < b {
		return a
	}
	return b
}

// CopyAssetToWriter streams an uploaded asset to writer after verifying that the path remains below Root.
func (s *Store) CopyAssetToWriter(assetID string, writer io.Writer) error {
	if s == nil {
		return errors.New("media store is disabled")
	}
	if writer == nil {
		return errors.New("writer is required")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return err
	}
	asset, ok := findAsset(workspace.Assets, sanitizeID(assetID))
	if !ok {
		return errors.New("asset not found")
	}
	path, err := safeAssetPath(s.root, asset.RelativePath)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(writer, file)
	return err
}
