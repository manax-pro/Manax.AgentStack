package media

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// RAGEmbeddingCommandEnv stores a deployment-owned command that emits dense embedding vectors for RAG chunks.
	RAGEmbeddingCommandEnv = "MANAX_RAG_EMBEDDING_COMMAND"
	// RAGEmbeddingWorkerEnableEnv gates command-backed embedding generation for local RAG chunks.
	RAGEmbeddingWorkerEnableEnv = "MANAX_ENABLE_RAG_EMBEDDING_WORKER"
	// RAGEmbeddingWorkerAcceptance is the exact opt-in value required before command-backed embeddings run.
	RAGEmbeddingWorkerAcceptance = "I_ACCEPT_RAG_EMBEDDING_WORKER_RISK"
	// RAGVectorKindExternalDenseV1 identifies dense vectors produced by a deployment-owned embedding worker.
	RAGVectorKindExternalDenseV1 = "external_dense_embedding_v1"
	// DefaultRAGEmbeddingTimeoutSeconds bounds one command-backed embedding process when the request omits a timeout.
	DefaultRAGEmbeddingTimeoutSeconds = 30
	// DefaultRAGEmbeddingStdoutBytes caps one embedding worker stdout JSON payload.
	DefaultRAGEmbeddingStdoutBytes = 512 * 1024
)

// AudioGoldenStem stores one expected speech stem used by loudest-speaker fixture tests.
type AudioGoldenStem struct {
	// SpeakerLabel is the diarization-local speaker or stem label expected in SourceSpans.
	SpeakerLabel string `json:"speaker_label"`
	// MeanLoudnessDBFS stores the expected mean loudness in dBFS for this stem.
	MeanLoudnessDBFS string `json:"mean_loudness_dbfs"`
	// MustBeTarget marks the stem that should win the loudest_average_speech_stem policy.
	MustBeTarget bool `json:"must_be_target,omitempty"`
}

// AudioGoldenSegment stores one expected diarization or ASR segment in a golden audio fixture.
type AudioGoldenSegment struct {
	// SpeakerLabel is the expected speaker label for the segment when diarization is available.
	SpeakerLabel string `json:"speaker_label,omitempty"`
	// StartMs is the expected segment start time in milliseconds.
	StartMs int64 `json:"start_ms,omitempty"`
	// EndMs is the expected segment end time in milliseconds.
	EndMs int64 `json:"end_ms,omitempty"`
	// TextContains is a case-insensitive substring expected in the transcript for this segment or whole output.
	TextContains string `json:"text_contains,omitempty"`
}

// AudioGoldenFixture describes one ASR/VAD/diarization regression fixture with transcript and loudness evidence.
type AudioGoldenFixture struct {
	// Name is a human-readable fixture identifier used in reports.
	Name string `json:"name"`
	// Output is the structured extractor output produced by the audio pipeline.
	Output ExtractionJobOutput `json:"output"`
	// ExpectedTranscriptContains lists substrings that must appear in Output.Text.
	ExpectedTranscriptContains []string `json:"expected_transcript_contains,omitempty"`
	// ExpectedLanguage optionally requires Output.Language to match a BCP-47 or model-specific language tag.
	ExpectedLanguage string `json:"expected_language,omitempty"`
	// Stems contains per-speaker loudness evidence used by the target-speaker policy.
	Stems []AudioGoldenStem `json:"stems,omitempty"`
	// Segments contains expected audio-source spans or text snippets.
	Segments []AudioGoldenSegment `json:"segments,omitempty"`
	// MinTargetLoudnessGapDB requires the target stem to be louder than every non-target stem by this margin.
	MinTargetLoudnessGapDB float64 `json:"min_target_loudness_gap_db,omitempty"`
}

// DocumentGoldenFixture describes one OCR/PDF/Office parser fixture with page, slide, sheet, or cell provenance.
type DocumentGoldenFixture struct {
	// Name is a human-readable fixture identifier used in reports.
	Name string `json:"name"`
	// Output is the structured parser output to validate.
	Output ExtractionJobOutput `json:"output"`
	// ExpectedContains lists case-insensitive substrings that must appear in Output.Text.
	ExpectedContains []string `json:"expected_contains,omitempty"`
	// ExpectedPages requires each one-based page number to appear in SourceSpans.
	ExpectedPages []int `json:"expected_pages,omitempty"`
	// ExpectedSlides requires each one-based slide number to appear in SourceSpans.
	ExpectedSlides []int `json:"expected_slides,omitempty"`
	// ExpectedCellRanges requires each A1-style cell range to appear in SourceSpans.
	ExpectedCellRanges []string `json:"expected_cell_ranges,omitempty"`
	// RequireAnySourceSpan blocks fixtures that omit page/slide/sheet/audio provenance entirely.
	RequireAnySourceSpan bool `json:"require_any_source_span,omitempty"`
}

// SpecializedFixtureResult stores one advanced fixture validation result.
type SpecializedFixtureResult struct {
	// Name is the fixture identifier.
	Name string `json:"name"`
	// Passed reports whether all checks passed.
	Passed bool `json:"passed"`
	// Findings lists failed checks and bounded diagnostic notes.
	Findings []string `json:"findings,omitempty"`
}

// SpecializedFixtureReport summarizes advanced ASR/VAD/diarization or document-parser fixture validation.
type SpecializedFixtureReport struct {
	// GeneratedAt is the UTC time when the report was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Passed counts fixtures without failed checks.
	Passed int `json:"passed"`
	// Failed counts fixtures with at least one failed check.
	Failed int `json:"failed"`
	// Results contains one result per submitted fixture.
	Results []SpecializedFixtureResult `json:"results"`
}

// RAGEmbeddingIndexRequest configures command-backed dense embedding generation for approved chunks.
type RAGEmbeddingIndexRequest struct {
	// AssetID limits embedding generation to chunks from one asset when set.
	AssetID string `json:"asset_id,omitempty"`
	// RebuildAll removes previous dense embedding records before generating new ones.
	RebuildAll bool `json:"rebuild_all,omitempty"`
	// IncludeRejected allows rejected chunks to be embedded for audit-only experiments.
	IncludeRejected bool `json:"include_rejected,omitempty"`
	// TimeoutSeconds overrides the per-chunk embedding command timeout.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// MaxOutputBytes caps one embedding command stdout JSON payload.
	MaxOutputBytes int `json:"max_output_bytes,omitempty"`
	// DryRun reports selected chunks and command readiness without starting an embedding process.
	DryRun bool `json:"dry_run,omitempty"`
	// Actor identifies the operator or worker that requested embedding generation.
	Actor string `json:"actor,omitempty"`
}

// RAGEmbeddingCommandInput is written to a temporary JSON payload file for embedding workers.
type RAGEmbeddingCommandInput struct {
	// ChunkID identifies the RAG chunk to embed.
	ChunkID string `json:"chunk_id"`
	// AssetID identifies the source uploaded asset.
	AssetID string `json:"asset_id"`
	// SourceJobID identifies the extractor job that produced the chunk when available.
	SourceJobID string `json:"source_job_id,omitempty"`
	// Text is the bounded chunk text that the embedding worker should encode.
	Text string `json:"text"`
	// TextSHA256 is the digest the worker can echo for stale-output checks.
	TextSHA256 string `json:"text_sha256"`
	// SourceLocator is the coarse page/slide/cell/audio locator for worker diagnostics.
	SourceLocator string `json:"source_locator,omitempty"`
}

// RAGEmbeddingCommandOutput is the strict JSON shape expected from a dense embedding worker.
type RAGEmbeddingCommandOutput struct {
	// ChunkID identifies the RAG chunk embedded by the worker.
	ChunkID string `json:"chunk_id"`
	// TextSHA256 repeats the source chunk digest to prevent stale vector ingestion.
	TextSHA256 string `json:"text_sha256,omitempty"`
	// Weights stores a dense finite embedding vector.
	Weights []float64 `json:"weights"`
	// ModelReference identifies the embedding model or adapter version without secrets.
	ModelReference string `json:"model_reference,omitempty"`
	// ExternalReference stores a no-secret worker run id or fixture id.
	ExternalReference string `json:"external_reference,omitempty"`
	// Findings stores bounded worker warnings for operator review.
	Findings []string `json:"findings,omitempty"`
}

// RAGEmbeddingIndexResult summarizes command-backed dense embedding generation.
type RAGEmbeddingIndexResult struct {
	// GeneratedAt is the UTC time when the embedding run finished.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether opt-in and command configuration permitted execution.
	Allowed bool `json:"allowed"`
	// Submitted reports whether at least one embedding command was started.
	Submitted bool `json:"submitted"`
	// ChunksSelected counts chunks selected before dry-run or execution filtering.
	ChunksSelected int `json:"chunks_selected"`
	// VectorsIndexed counts dense vector records persisted by this run.
	VectorsIndexed int `json:"vectors_indexed"`
	// TotalVectors is the retained vector count after the run.
	TotalVectors int `json:"total_vectors"`
	// CommandDigestSHA256 fingerprints the deployment-owned command argv without logging full arguments.
	CommandDigestSHA256 string `json:"command_digest_sha256,omitempty"`
	// Findings lists skipped chunks, command failures, or validation failures.
	Findings []string `json:"findings,omitempty"`
}

// ValidateAudioGoldenFixtures validates real ASR/VAD/diarization fixtures against transcript, segment, and loudness-policy expectations.
func ValidateAudioGoldenFixtures(fixtures []AudioGoldenFixture) SpecializedFixtureReport {
	report := SpecializedFixtureReport{GeneratedAt: time.Now().UTC(), Results: make([]SpecializedFixtureResult, 0, len(fixtures))}
	for _, fixture := range fixtures {
		result := validateAudioGoldenFixture(fixture)
		if result.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		report.Results = append(report.Results, result)
	}
	return report
}

// ValidateDocumentGoldenFixtures validates OCR/PDF/Office parser fixtures with page, slide, sheet, and cell provenance checks.
func ValidateDocumentGoldenFixtures(fixtures []DocumentGoldenFixture) SpecializedFixtureReport {
	report := SpecializedFixtureReport{GeneratedAt: time.Now().UTC(), Results: make([]SpecializedFixtureResult, 0, len(fixtures))}
	for _, fixture := range fixtures {
		result := validateDocumentGoldenFixture(fixture)
		if result.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		report.Results = append(report.Results, result)
	}
	return report
}

// BuildExternalRAGEmbeddingIndex builds dense vectors from approved RAG chunks using a deployment-owned embedding command.
func (s *Store) BuildExternalRAGEmbeddingIndex(ctx context.Context, request RAGEmbeddingIndexRequest) (RAGEmbeddingIndexResult, error) {
	if s == nil {
		return RAGEmbeddingIndexResult{}, errors.New("media store is disabled")
	}
	result := RAGEmbeddingIndexResult{GeneratedAt: time.Now().UTC()}
	if os.Getenv(RAGEmbeddingWorkerEnableEnv) != RAGEmbeddingWorkerAcceptance {
		result.Findings = append(result.Findings, "embedding worker is not enabled")
		return result, nil
	}
	command := strings.TrimSpace(os.Getenv(RAGEmbeddingCommandEnv))
	if command == "" {
		result.Findings = append(result.Findings, "embedding command is not configured")
		return result, nil
	}
	argv, _, err := parseExtractorCommand(command)
	if err != nil {
		return result, err
	}
	if len(argv) == 0 {
		return result, errors.New("embedding command argv is empty")
	}
	result.Allowed = true
	result.CommandDigestSHA256 = digestArgv(argv)
	chunks, err := s.embeddingCandidateChunks(request)
	if err != nil {
		return result, err
	}
	result.ChunksSelected = len(chunks)
	if request.DryRun || len(chunks) == 0 {
		return result, nil
	}
	vectors := make([]RAGVectorRecord, 0, len(chunks))
	for _, chunk := range chunks {
		vector, findings, runErr := s.runEmbeddingForChunk(ctx, argv, chunk, request)
		result.Findings = append(result.Findings, findings...)
		if runErr != nil {
			result.Findings = append(result.Findings, "chunk "+chunk.ID+": "+bounded(runErr.Error(), 240))
			continue
		}
		result.Submitted = true
		vectors = append(vectors, vector)
		result.VectorsIndexed++
	}
	if len(vectors) == 0 {
		return result, nil
	}
	total, err := s.persistExternalEmbeddingVectors(request, vectors)
	if err != nil {
		return result, err
	}
	result.TotalVectors = total
	return result, nil
}

// validateAudioGoldenFixture checks one audio fixture for transcript, segment, and loudest-stem correctness.
func validateAudioGoldenFixture(fixture AudioGoldenFixture) SpecializedFixtureResult {
	result := SpecializedFixtureResult{Name: bounded(firstNonEmpty(fixture.Name, fixture.Output.ExternalReference, "unnamed_audio_fixture"), 120), Passed: true}
	text := strings.ToLower(strings.TrimSpace(fixture.Output.Text))
	if text == "" {
		result.Findings = append(result.Findings, "audio fixture output text is empty")
	}
	for _, expected := range fixture.ExpectedTranscriptContains {
		expected = strings.ToLower(strings.TrimSpace(expected))
		if expected != "" && !strings.Contains(text, expected) {
			result.Findings = append(result.Findings, "missing transcript text: "+bounded(expected, 120))
		}
	}
	if expectedLanguage := strings.TrimSpace(fixture.ExpectedLanguage); expectedLanguage != "" && !strings.EqualFold(strings.TrimSpace(fixture.Output.Language), expectedLanguage) {
		result.Findings = append(result.Findings, "language mismatch: expected "+expectedLanguage+", got "+fixture.Output.Language)
	}
	if strings.TrimSpace(fixture.Output.SpeakerPolicy) != "" && strings.TrimSpace(fixture.Output.SpeakerPolicy) != "loudest_average_speech_stem" {
		result.Findings = append(result.Findings, "speaker_policy must be loudest_average_speech_stem")
	}
	checkAudioSegments(fixture, &result)
	checkAudioStemLoudness(fixture, &result)
	result.Passed = len(result.Findings) == 0
	return result
}

// validateDocumentGoldenFixture checks one document fixture for text and source-provenance coverage.
func validateDocumentGoldenFixture(fixture DocumentGoldenFixture) SpecializedFixtureResult {
	result := SpecializedFixtureResult{Name: bounded(firstNonEmpty(fixture.Name, fixture.Output.ExternalReference, "unnamed_document_fixture"), 120), Passed: true}
	text := strings.ToLower(strings.TrimSpace(fixture.Output.Text))
	if text == "" {
		result.Findings = append(result.Findings, "document fixture output text is empty")
	}
	for _, expected := range fixture.ExpectedContains {
		expected = strings.ToLower(strings.TrimSpace(expected))
		if expected != "" && !strings.Contains(text, expected) {
			result.Findings = append(result.Findings, "missing document text: "+bounded(expected, 120))
		}
	}
	spans := normalizeExtractionSourceSpans(fixture.Output.SourceSpans, 128)
	if fixture.RequireAnySourceSpan && len(spans) == 0 {
		result.Findings = append(result.Findings, "source_spans are required")
	}
	spanPages := map[int]struct{}{}
	spanSlides := map[int]struct{}{}
	spanCells := map[string]struct{}{}
	for _, span := range spans {
		if span.PageNumber > 0 {
			spanPages[span.PageNumber] = struct{}{}
		}
		if span.SlideNumber > 0 {
			spanSlides[span.SlideNumber] = struct{}{}
		}
		if span.CellRange != "" {
			spanCells[strings.ToLower(span.CellRange)] = struct{}{}
		}
	}
	for _, page := range fixture.ExpectedPages {
		if page > 0 {
			if _, ok := spanPages[page]; !ok {
				result.Findings = append(result.Findings, "missing page provenance: "+strconv.Itoa(page))
			}
		}
	}
	for _, slide := range fixture.ExpectedSlides {
		if slide > 0 {
			if _, ok := spanSlides[slide]; !ok {
				result.Findings = append(result.Findings, "missing slide provenance: "+strconv.Itoa(slide))
			}
		}
	}
	for _, cellRange := range fixture.ExpectedCellRanges {
		key := strings.ToLower(strings.TrimSpace(cellRange))
		if key != "" {
			if _, ok := spanCells[key]; !ok {
				result.Findings = append(result.Findings, "missing cell provenance: "+bounded(cellRange, 80))
			}
		}
	}
	result.Passed = len(result.Findings) == 0
	return result
}

// checkAudioSegments validates expected segment text and temporal boundaries against extractor source spans.
func checkAudioSegments(fixture AudioGoldenFixture, result *SpecializedFixtureResult) {
	spans := normalizeExtractionSourceSpans(fixture.Output.SourceSpans, 128)
	for _, expected := range fixture.Segments {
		matched := false
		for _, span := range spans {
			if expected.SpeakerLabel != "" && !strings.EqualFold(expected.SpeakerLabel, span.SpeakerLabel) {
				continue
			}
			if expected.StartMs > 0 && absInt64(span.StartMs-expected.StartMs) > 250 {
				continue
			}
			if expected.EndMs > 0 && absInt64(span.EndMs-expected.EndMs) > 250 {
				continue
			}
			matched = true
			break
		}
		if !matched && (expected.SpeakerLabel != "" || expected.StartMs > 0 || expected.EndMs > 0) {
			result.Findings = append(result.Findings, "missing audio segment provenance for speaker "+bounded(expected.SpeakerLabel, 80))
		}
		if expected.TextContains != "" && !strings.Contains(strings.ToLower(fixture.Output.Text), strings.ToLower(strings.TrimSpace(expected.TextContains))) {
			result.Findings = append(result.Findings, "missing segment text: "+bounded(expected.TextContains, 120))
		}
	}
}

// checkAudioStemLoudness validates that the declared target stem is the loudest stem by the requested margin.
func checkAudioStemLoudness(fixture AudioGoldenFixture, result *SpecializedFixtureResult) {
	if len(fixture.Stems) == 0 {
		return
	}
	var target AudioGoldenStem
	foundTarget := false
	for _, stem := range fixture.Stems {
		if stem.MustBeTarget {
			target = stem
			foundTarget = true
			break
		}
	}
	if !foundTarget {
		result.Findings = append(result.Findings, "one stem must be marked as target")
		return
	}
	targetDBFS, ok := parseDBFS(target.MeanLoudnessDBFS)
	if !ok {
		result.Findings = append(result.Findings, "target stem loudness is invalid")
		return
	}
	margin := fixture.MinTargetLoudnessGapDB
	for _, stem := range fixture.Stems {
		if stem.MustBeTarget {
			continue
		}
		otherDBFS, ok := parseDBFS(stem.MeanLoudnessDBFS)
		if !ok {
			result.Findings = append(result.Findings, "non-target stem loudness is invalid for "+bounded(stem.SpeakerLabel, 80))
			continue
		}
		if targetDBFS-otherDBFS < margin {
			result.Findings = append(result.Findings, fmt.Sprintf("target stem loudness gap %.2f dB is below required %.2f dB", targetDBFS-otherDBFS, margin))
		}
	}
}

// embeddingCandidateChunks returns chunks selected for command-backed embedding generation.
func (s *Store) embeddingCandidateChunks(request RAGEmbeddingIndexRequest) ([]RAGChunk, error) {
	workspace, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	assetID := sanitizeID(request.AssetID)
	chunks := make([]RAGChunk, 0, len(workspace.RAGChunks))
	for _, chunk := range workspace.RAGChunks {
		if assetID != "" && chunk.AssetID != assetID {
			continue
		}
		if !request.IncludeRejected && chunk.ApprovalStatus == RAGChunkApprovalRejected {
			continue
		}
		if strings.TrimSpace(chunk.Text) == "" {
			continue
		}
		chunks = append(chunks, chunk)
	}
	return chunks, nil
}

// runEmbeddingForChunk invokes the embedding worker for one chunk and converts stdout into a vector record.
func (s *Store) runEmbeddingForChunk(parent context.Context, argv []string, chunk RAGChunk, request RAGEmbeddingIndexRequest) (RAGVectorRecord, []string, error) {
	timeout := request.TimeoutSeconds
	if timeout <= 0 || timeout > 600 {
		timeout = DefaultRAGEmbeddingTimeoutSeconds
	}
	stdoutLimit := request.MaxOutputBytes
	if stdoutLimit <= 0 || stdoutLimit > DefaultExtractorWorkerStdoutBytes {
		stdoutLimit = DefaultRAGEmbeddingStdoutBytes
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(timeout)*time.Second)
	defer cancel()
	tmpDir, err := os.MkdirTemp(s.root, "embedding-")
	if err != nil {
		return RAGVectorRecord{}, nil, err
	}
	defer os.RemoveAll(tmpDir)
	payloadPath := filepath.Join(tmpDir, "chunk.json")
	outputPath := filepath.Join(tmpDir, "embedding.json")
	payload := RAGEmbeddingCommandInput{ChunkID: chunk.ID, AssetID: chunk.AssetID, SourceJobID: chunk.SourceJobID, Text: bounded(chunk.Text, 64*1024), TextSHA256: chunk.TextSHA256, SourceLocator: chunk.SourceLocator}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return RAGVectorRecord{}, nil, err
	}
	if err := os.WriteFile(payloadPath, payloadBytes, 0o600); err != nil {
		return RAGVectorRecord{}, nil, err
	}
	expanded := expandEmbeddingCommandPlaceholders(argv, payloadPath, outputPath, chunk)
	stdout, stderr, exitCode, err := runEmbeddingCommand(ctx, expanded, payload, int(stdoutLimit), DefaultExtractorWorkerStderrBytes)
	if err != nil {
		return RAGVectorRecord{}, []string{bounded(stderr, 300), "embedding worker exit code " + strconv.Itoa(exitCode)}, err
	}
	output, err := decodeRAGEmbeddingOutput(stdout, chunk)
	if err != nil {
		return RAGVectorRecord{}, []string{bounded(stderr, 300)}, err
	}
	weights, err := denseWeightsToSparseMap(output.Weights)
	if err != nil {
		return RAGVectorRecord{}, output.Findings, err
	}
	now := time.Now().UTC()
	return RAGVectorRecord{ID: newID("ragvec", now, chunk.ID, chunk.TextSHA256, output.ModelReference, RAGVectorKindExternalDenseV1), CreatedAt: now, ChunkID: chunk.ID, AssetID: chunk.AssetID, SourceJobID: chunk.SourceJobID, VectorKind: RAGVectorKindExternalDenseV1, Dimensions: len(output.Weights), Weights: weights, TextSHA256: chunk.TextSHA256, ModelReference: bounded(output.ModelReference, 160), ExternalReference: bounded(output.ExternalReference, 160), EmbeddingDigestSHA256: digestFloatVector(output.Weights)}, boundedFindings(output.Findings, 8), nil
}

// persistExternalEmbeddingVectors replaces dense vectors in the requested scope and persists new records.
func (s *Store) persistExternalEmbeddingVectors(request RAGEmbeddingIndexRequest, vectors []RAGVectorRecord) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return 0, err
	}
	assetID := sanitizeID(request.AssetID)
	kept := workspace.RAGVectors[:0]
	for _, vector := range workspace.RAGVectors {
		if vector.VectorKind == RAGVectorKindExternalDenseV1 && (request.RebuildAll || assetID == "" || vector.AssetID == assetID) {
			continue
		}
		kept = append(kept, vector)
	}
	workspace.RAGVectors = append(kept, vectors...)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return 0, err
	}
	return len(workspace.RAGVectors), nil
}

// runEmbeddingCommand starts a deployment-owned embedding command with a bounded stdout/stderr contract.
func runEmbeddingCommand(ctx context.Context, argv []string, payload RAGEmbeddingCommandInput, stdoutLimit int, stderrLimit int) ([]byte, string, int, error) {
	if len(argv) == 0 {
		return nil, "", 0, errors.New("embedding command argv is empty")
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = append(os.Environ(),
		"MANAX_RAG_CHUNK_ID="+payload.ChunkID,
		"MANAX_RAG_ASSET_ID="+payload.AssetID,
		"MANAX_RAG_TEXT_SHA256="+payload.TextSHA256,
	)
	stdout := &limitedProcessBuffer{limit: stdoutLimit}
	stderr := &limitedProcessBuffer{limit: stderrLimit}
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	err := cmd.Run()
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	if stdout.overflow {
		return stdout.Bytes(), stderr.String(), exitCode, fmt.Errorf("embedding stdout exceeded %d bytes", stdoutLimit)
	}
	if stderr.overflow && err == nil {
		err = fmt.Errorf("embedding stderr exceeded %d bytes", stderrLimit)
	}
	return stdout.Bytes(), stderr.String(), exitCode, err
}

// decodeRAGEmbeddingOutput validates strict JSON stdout from a command-backed embedding worker.
func decodeRAGEmbeddingOutput(data []byte, chunk RAGChunk) (RAGEmbeddingCommandOutput, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return RAGEmbeddingCommandOutput{}, errors.New("embedding worker produced empty stdout")
	}
	var output RAGEmbeddingCommandOutput
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&output); err != nil {
		return RAGEmbeddingCommandOutput{}, fmt.Errorf("embedding stdout did not match structured output schema: %w", err)
	}
	if sanitizeID(output.ChunkID) != chunk.ID {
		return RAGEmbeddingCommandOutput{}, errors.New("embedding output chunk_id does not match selected chunk")
	}
	if strings.TrimSpace(output.TextSHA256) != "" && output.TextSHA256 != chunk.TextSHA256 {
		return RAGEmbeddingCommandOutput{}, errors.New("embedding output text_sha256 does not match selected chunk")
	}
	if len(output.Weights) < 2 || len(output.Weights) > 4096 {
		return RAGEmbeddingCommandOutput{}, errors.New("embedding output weights length must be between 2 and 4096")
	}
	return output, nil
}

// expandEmbeddingCommandPlaceholders substitutes safe embedding payload paths into a deployment-owned argv vector.
func expandEmbeddingCommandPlaceholders(argv []string, payloadPath string, outputPath string, chunk RAGChunk) []string {
	replacer := strings.NewReplacer("{input}", payloadPath, "{payload}", payloadPath, "{chunk_json}", payloadPath, "{output}", outputPath, "{chunk_id}", chunk.ID, "{asset_id}", chunk.AssetID, "{text_sha256}", chunk.TextSHA256)
	expanded := make([]string, len(argv))
	for index, arg := range argv {
		expanded[index] = replacer.Replace(arg)
	}
	return expanded
}

// denseWeightsToSparseMap validates, normalizes, and stores dense vectors in the existing sparse JSON shape.
func denseWeightsToSparseMap(values []float64) (map[string]float64, error) {
	var norm float64
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return nil, errors.New("embedding weights must be finite")
		}
		norm += value * value
	}
	if norm <= 0 {
		return nil, errors.New("embedding weights norm is zero")
	}
	norm = math.Sqrt(norm)
	weights := make(map[string]float64, len(values))
	for index, value := range values {
		if value == 0 {
			continue
		}
		weights[strconv.Itoa(index)] = value / norm
	}
	return weights, nil
}

// parseDBFS parses a dBFS string used by audio loudness fixtures.
func parseDBFS(value string) (float64, bool) {
	cleaned := strings.TrimSpace(value)
	cleaned = strings.TrimSpace(strings.TrimSuffix(strings.TrimSuffix(cleaned, "dBFS"), "dbfs"))
	parsed, err := strconv.ParseFloat(cleaned, 64)
	return parsed, err == nil && !math.IsNaN(parsed) && !math.IsInf(parsed, 0)
}

// absInt64 returns the absolute value of a signed integer difference without importing extra helpers.
func absInt64(value int64) int64 {
	if value < 0 {
		return -value
	}
	return value
}

// digestFloatVector fingerprints a dense vector for stale-vector diagnostics without storing model internals.
func digestFloatVector(values []float64) string {
	parts := make([]string, len(values))
	for index, value := range values {
		parts[index] = strconv.FormatFloat(value, 'g', 12, 64)
	}
	return digestText(strings.Join(parts, ","))
}

// sortFixtureResults sorts specialized fixture results by name for deterministic external comparisons.
func sortFixtureResults(results []SpecializedFixtureResult) {
	sort.SliceStable(results, func(i int, j int) bool { return results[i].Name < results[j].Name })
}
