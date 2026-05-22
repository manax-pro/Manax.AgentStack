package media

import (
	"errors"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// MediaExtractorIsolationModeEnv selects the deployment wrapper used around extractor commands.
	MediaExtractorIsolationModeEnv = "MANAX_EXTRACTOR_ISOLATION_MODE"
	// MediaExtractorIsolationModeNone records that extractor commands run without an OS-level sandbox wrapper.
	MediaExtractorIsolationModeNone = "none"
	// MediaExtractorIsolationModeSystemdRun records that extractor commands should be wrapped by systemd-run on Linux.
	MediaExtractorIsolationModeSystemdRun = "systemd-run"
	// MediaExtractorIsolationModeFirejail records that extractor commands should be wrapped by Firejail on Linux.
	MediaExtractorIsolationModeFirejail = "firejail"
	// MediaExtractorIsolationModeNSJail records that extractor commands should be wrapped by nsjail on Linux.
	MediaExtractorIsolationModeNSJail = "nsjail"
	// DefaultRAGVectorDimensions bounds local sparse lexical vectors used for deterministic embedding fallback search.
	DefaultRAGVectorDimensions = 256
)

// RAGVectorIndexRequest describes a local sparse-vector rebuild over approved RAG chunks.
type RAGVectorIndexRequest struct {
	// AssetID limits the vector rebuild to one asset when set.
	AssetID string `json:"asset_id,omitempty"`
	// RebuildAll clears all retained vectors before indexing when true.
	RebuildAll bool `json:"rebuild_all,omitempty"`
	// IncludeRejected allows rejected chunks into the vector index for audit-only searches.
	IncludeRejected bool `json:"include_rejected,omitempty"`
	// Dimensions overrides the default hashed vector width within safe deterministic bounds.
	Dimensions int `json:"dimensions,omitempty"`
}

// RAGVectorRecord stores one deterministic sparse embedding record for a RAG chunk.
type RAGVectorRecord struct {
	// ID is the stable local vector identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the vector record was produced.
	CreatedAt time.Time `json:"created_at"`
	// ChunkID links this vector to a retained RAG chunk.
	ChunkID string `json:"chunk_id"`
	// AssetID repeats the source asset id for filtered searches and rebuilds.
	AssetID string `json:"asset_id"`
	// SourceJobID repeats the extractor job id when the chunk came from a worker output.
	SourceJobID string `json:"source_job_id,omitempty"`
	// VectorKind documents the algorithm used to compute Weights.
	VectorKind string `json:"vector_kind"`
	// Dimensions records the hashed vector width.
	Dimensions int `json:"dimensions"`
	// Weights stores non-zero L2-normalized sparse weights keyed by hashed dimension number.
	Weights map[string]float64 `json:"weights,omitempty"`
	// TextSHA256 repeats the source chunk digest so stale vectors are detectable.
	TextSHA256 string `json:"text_sha256"`
	// ModelReference identifies the embedding model or local adapter that produced this vector.
	ModelReference string `json:"model_reference,omitempty"`
	// ExternalReference stores a no-secret worker run id or fixture id for command-backed embeddings.
	ExternalReference string `json:"external_reference,omitempty"`
	// EmbeddingDigestSHA256 fingerprints dense worker output without retaining raw model metadata.
	EmbeddingDigestSHA256 string `json:"embedding_digest_sha256,omitempty"`
}

// RAGVectorIndexResult summarizes a local vector-index rebuild without returning all records twice.
type RAGVectorIndexResult struct {
	// GeneratedAt is the UTC time when the vector rebuild finished.
	GeneratedAt time.Time `json:"generated_at"`
	// VectorsIndexed counts vector records written by this rebuild.
	VectorsIndexed int `json:"vectors_indexed"`
	// TotalVectors is the retained vector count after the rebuild.
	TotalVectors int `json:"total_vectors"`
	// Dimensions records the hashed vector width used by this rebuild.
	Dimensions int `json:"dimensions"`
	// Findings lists chunks skipped during vectorization and why.
	Findings []string `json:"findings,omitempty"`
}

// RAGVectorSearchRequest describes a deterministic sparse-vector search over the local RAG vector ledger.
type RAGVectorSearchRequest struct {
	// Query is the operator-entered search text.
	Query string `json:"query"`
	// AssetID optionally limits search to one uploaded asset.
	AssetID string `json:"asset_id,omitempty"`
	// IncludeRejected includes chunks the operator rejected from normal retrieval.
	IncludeRejected bool `json:"include_rejected,omitempty"`
	// Limit caps returned matches.
	Limit int `json:"limit,omitempty"`
	// Dimensions overrides the default vector width when the retained index uses a matching width.
	Dimensions int `json:"dimensions,omitempty"`
	// QueryWeights optionally supplies an already computed dense query embedding for command-backed vector search.
	QueryWeights []float64 `json:"query_weights,omitempty"`
	// VectorKind optionally narrows search to local_sparse_lexical_hash_v1 or external_dense_embedding_v1 records.
	VectorKind string `json:"vector_kind,omitempty"`
}

// RAGVectorSearchHit stores one sparse-vector match and the chunk it references.
type RAGVectorSearchHit struct {
	// Chunk identifies the matched RAG chunk.
	Chunk RAGChunk `json:"chunk"`
	// VectorID identifies the vector record used for scoring.
	VectorID string `json:"vector_id"`
	// Score is the cosine similarity between query and chunk vectors.
	Score float64 `json:"score"`
	// LexicalScore is the legacy lexical score included for fallback diagnostics.
	LexicalScore int `json:"lexical_score"`
	// Snippet is a bounded display excerpt from the matched chunk.
	Snippet string `json:"snippet"`
}

// RAGVectorSearchResult stores vector matches and fallback diagnostics.
type RAGVectorSearchResult struct {
	// GeneratedAt is the UTC time when search was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized query used for scoring.
	Query string `json:"query"`
	// Hits contains highest-scoring chunks first.
	Hits []RAGVectorSearchHit `json:"hits"`
	// TotalVectors is the retained vector count considered before filtering.
	TotalVectors int `json:"total_vectors"`
	// FallbackLexical reports whether no retained vectors were available and callers should use SearchRAG.
	FallbackLexical bool `json:"fallback_lexical"`
}

// ExtractionFixture describes one golden extractor-output fixture used to regression-test ASR/OCR/parser contracts.
type ExtractionFixture struct {
	// Name is a human-readable fixture identifier.
	Name string `json:"name"`
	// ExtractorKind is asr, vad, diarization, ocr, document_parse, or local_text.
	ExtractorKind string `json:"extractor_kind"`
	// AssetKind is the media class the fixture represents.
	AssetKind string `json:"asset_kind,omitempty"`
	// Output is the structured extractor output to validate.
	Output ExtractionJobOutput `json:"output"`
	// ExpectedContains lists case-insensitive substrings that must appear in Output.Text.
	ExpectedContains []string `json:"expected_contains,omitempty"`
	// RequireSpeakerPolicy requires loudest_average_speech_stem evidence for audio/diarization fixtures.
	RequireSpeakerPolicy bool `json:"require_speaker_policy,omitempty"`
	// RequireSourceSpans requires at least one normalized source span for OCR/document parser fixtures.
	RequireSourceSpans bool `json:"require_source_spans,omitempty"`
}

// ExtractionFixtureResult stores the validation result for one golden fixture.
type ExtractionFixtureResult struct {
	// Name is the fixture identifier copied from ExtractionFixture.
	Name string `json:"name"`
	// Passed reports whether all fixture checks passed.
	Passed bool `json:"passed"`
	// Findings lists failed checks or informational warnings.
	Findings []string `json:"findings,omitempty"`
}

// ExtractionFixtureReport summarizes a batch of golden fixture validations.
type ExtractionFixtureReport struct {
	// GeneratedAt is the UTC time when validation completed.
	GeneratedAt time.Time `json:"generated_at"`
	// Passed counts fixtures with no failed checks.
	Passed int `json:"passed"`
	// Failed counts fixtures with one or more failed checks.
	Failed int `json:"failed"`
	// Results contains one result per submitted fixture.
	Results []ExtractionFixtureResult `json:"results"`
}

// ExtractorIsolationReadiness reports whether backend worker commands are configured to run through a sandbox wrapper.
type ExtractorIsolationReadiness struct {
	// GeneratedAt is the UTC time when readiness was inspected.
	GeneratedAt time.Time `json:"generated_at"`
	// ModeEnv is the environment variable used to select the isolation mode.
	ModeEnv string `json:"mode_env"`
	// Mode is none, systemd-run, firejail, nsjail, or another unrecognized operator value.
	Mode string `json:"mode"`
	// SupportedModes lists modes documented by the packaged wrapper templates.
	SupportedModes []string `json:"supported_modes"`
	// Hardened reports whether Mode selects an OS-level sandbox wrapper rather than direct process execution.
	Hardened bool `json:"hardened"`
	// WrapperScripts lists packaged wrapper templates that can be used in MANAX_*_COMMAND values.
	WrapperScripts []string `json:"wrapper_scripts"`
	// Findings lists missing configuration or portability caveats.
	Findings []string `json:"findings,omitempty"`
}

// BuildRAGVectorIndex rebuilds deterministic sparse vectors from retained approved RAG chunks.
func (s *Store) BuildRAGVectorIndex(request RAGVectorIndexRequest) (RAGVectorIndexResult, error) {
	if s == nil {
		return RAGVectorIndexResult{}, errors.New("media store is disabled")
	}
	dimensions := normalizeVectorDimensions(request.Dimensions)
	assetID := sanitizeID(request.AssetID)
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RAGVectorIndexResult{}, err
	}
	if request.RebuildAll || assetID == "" {
		workspace.RAGVectors = []RAGVectorRecord{}
	} else {
		workspace.RAGVectors = filterVectorsByAsset(workspace.RAGVectors, assetID)
	}
	result := RAGVectorIndexResult{GeneratedAt: now, Dimensions: dimensions}
	for _, chunk := range workspace.RAGChunks {
		if assetID != "" && chunk.AssetID != assetID {
			continue
		}
		if !request.IncludeRejected && chunk.ApprovalStatus == RAGChunkApprovalRejected {
			continue
		}
		weights := sparseEmbeddingVector(chunk.Text, dimensions)
		if len(weights) == 0 {
			result.Findings = append(result.Findings, "chunk "+chunk.ID+" produced an empty vector")
			continue
		}
		workspace.RAGVectors = append(workspace.RAGVectors, RAGVectorRecord{ID: newID("ragvec", now, chunk.ID, chunk.TextSHA256, strconv.Itoa(dimensions)), CreatedAt: now, ChunkID: chunk.ID, AssetID: chunk.AssetID, SourceJobID: chunk.SourceJobID, VectorKind: "local_sparse_lexical_hash_v1", Dimensions: dimensions, Weights: weights, TextSHA256: chunk.TextSHA256})
		result.VectorsIndexed++
	}
	workspace.UpdatedAt = now
	result.TotalVectors = len(workspace.RAGVectors)
	if err := s.saveLocked(workspace); err != nil {
		return RAGVectorIndexResult{}, err
	}
	return result, nil
}

// SearchRAGVector returns deterministic sparse-vector matches with lexical fallback diagnostics.
func (s *Store) SearchRAGVector(request RAGVectorSearchRequest) (RAGVectorSearchResult, error) {
	if s == nil {
		return RAGVectorSearchResult{}, errors.New("media store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return RAGVectorSearchResult{}, err
	}
	query := strings.TrimSpace(request.Query)
	dimensions := normalizeVectorDimensions(request.Dimensions)
	limit := request.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	vectorKind := strings.TrimSpace(request.VectorKind)
	queryVector := sparseEmbeddingVector(query, dimensions)
	if len(request.QueryWeights) > 0 {
		var err error
		queryVector, err = denseWeightsToSparseMap(request.QueryWeights)
		if err != nil {
			return RAGVectorSearchResult{}, err
		}
		dimensions = len(request.QueryWeights)
		if vectorKind == "" {
			vectorKind = RAGVectorKindExternalDenseV1
		}
	}
	if len(queryVector) == 0 || len(workspace.RAGVectors) == 0 {
		return RAGVectorSearchResult{GeneratedAt: time.Now().UTC(), Query: query, TotalVectors: len(workspace.RAGVectors), FallbackLexical: true}, nil
	}
	chunks := make(map[string]RAGChunk, len(workspace.RAGChunks))
	for _, chunk := range workspace.RAGChunks {
		chunks[chunk.ID] = chunk
	}
	assetID := sanitizeID(request.AssetID)
	terms := tokenize(query)
	hits := make([]RAGVectorSearchHit, 0, minInt(limit, len(workspace.RAGVectors)))
	for _, vector := range workspace.RAGVectors {
		if vector.Dimensions != dimensions {
			continue
		}
		if vectorKind != "" && vector.VectorKind != vectorKind {
			continue
		}
		if assetID != "" && vector.AssetID != assetID {
			continue
		}
		chunk, ok := chunks[vector.ChunkID]
		if !ok || vector.TextSHA256 != chunk.TextSHA256 {
			continue
		}
		if !request.IncludeRejected && chunk.ApprovalStatus == RAGChunkApprovalRejected {
			continue
		}
		score := sparseCosine(queryVector, vector.Weights)
		if score <= 0 {
			continue
		}
		hits = append(hits, RAGVectorSearchHit{Chunk: chunk, VectorID: vector.ID, Score: score, LexicalScore: scoreChunk(chunk, terms), Snippet: bounded(chunk.Text, 320)})
	}
	sort.SliceStable(hits, func(i int, j int) bool {
		if math.Abs(hits[i].Score-hits[j].Score) < 0.0000001 {
			if hits[i].LexicalScore == hits[j].LexicalScore {
				return hits[i].Chunk.CreatedAt.After(hits[j].Chunk.CreatedAt)
			}
			return hits[i].LexicalScore > hits[j].LexicalScore
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return RAGVectorSearchResult{GeneratedAt: time.Now().UTC(), Query: query, Hits: hits, TotalVectors: len(workspace.RAGVectors)}, nil
}

// ValidateExtractionFixtures validates golden extractor outputs without launching external commands.
func ValidateExtractionFixtures(fixtures []ExtractionFixture) ExtractionFixtureReport {
	report := ExtractionFixtureReport{GeneratedAt: time.Now().UTC(), Results: make([]ExtractionFixtureResult, 0, len(fixtures))}
	for _, fixture := range fixtures {
		result := validateExtractionFixture(fixture)
		if result.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		report.Results = append(report.Results, result)
	}
	return report
}

// IsolationReadiness reports the configured backend extractor sandbox mode and packaged wrapper templates.
func (s *Store) IsolationReadiness() ExtractorIsolationReadiness {
	mode := strings.ToLower(strings.TrimSpace(os.Getenv(MediaExtractorIsolationModeEnv)))
	if mode == "" {
		mode = MediaExtractorIsolationModeNone
	}
	supported := []string{MediaExtractorIsolationModeNone, MediaExtractorIsolationModeSystemdRun, MediaExtractorIsolationModeFirejail, MediaExtractorIsolationModeNSJail}
	readiness := ExtractorIsolationReadiness{GeneratedAt: time.Now().UTC(), ModeEnv: MediaExtractorIsolationModeEnv, Mode: mode, SupportedModes: supported, WrapperScripts: []string{"Scripts/media/run_extractor_systemd.sh", "Scripts/media/run_extractor_firejail.sh", "Scripts/media/run_extractor_nsjail.sh"}}
	switch mode {
	case MediaExtractorIsolationModeSystemdRun, MediaExtractorIsolationModeFirejail, MediaExtractorIsolationModeNSJail:
		readiness.Hardened = true
	case MediaExtractorIsolationModeNone:
		readiness.Findings = append(readiness.Findings, "extractor commands are not configured to use an OS-level sandbox wrapper")
	default:
		readiness.Findings = append(readiness.Findings, "unrecognized extractor isolation mode: "+mode)
	}
	if os.Getenv(MediaExtractorWorkerEnableEnv) != MediaExtractorWorkerAcceptance {
		readiness.Findings = append(readiness.Findings, "backend extractor worker is not enabled")
	}
	return readiness
}

// validateExtractionFixture applies deterministic checks to one golden extractor fixture.
func validateExtractionFixture(fixture ExtractionFixture) ExtractionFixtureResult {
	name := bounded(firstNonEmpty(fixture.Name, fixture.Output.ExternalReference, "unnamed_fixture"), 120)
	result := ExtractionFixtureResult{Name: name, Passed: true}
	text := strings.ToLower(strings.TrimSpace(fixture.Output.Text))
	if text == "" {
		result.Findings = append(result.Findings, "output text is empty")
	}
	for _, expected := range fixture.ExpectedContains {
		expected = strings.ToLower(strings.TrimSpace(expected))
		if expected != "" && !strings.Contains(text, expected) {
			result.Findings = append(result.Findings, "missing expected text: "+bounded(expected, 120))
		}
	}
	if fixture.RequireSpeakerPolicy || fixture.ExtractorKind == ExtractorKindDiarization {
		if strings.TrimSpace(fixture.Output.SpeakerPolicy) != "loudest_average_speech_stem" {
			result.Findings = append(result.Findings, "speaker_policy must be loudest_average_speech_stem")
		}
		if strings.TrimSpace(fixture.Output.MeanLoudnessDBFS) == "" && len(fixture.Output.SourceSpans) == 0 {
			result.Findings = append(result.Findings, "loudness evidence is required for speaker policy fixtures")
		}
	}
	if fixture.RequireSourceSpans || fixture.ExtractorKind == ExtractorKindOCR || fixture.ExtractorKind == ExtractorKindDocumentParse {
		if len(normalizeExtractionSourceSpans(fixture.Output.SourceSpans, 32)) == 0 {
			result.Findings = append(result.Findings, "source_spans are required for OCR/document parser fixtures")
		}
	}
	result.Passed = len(result.Findings) == 0
	return result
}

// normalizeVectorDimensions constrains local vector width so JSON ledgers remain bounded.
func normalizeVectorDimensions(value int) int {
	if value <= 0 {
		value = DefaultRAGVectorDimensions
	}
	if value < 64 {
		return 64
	}
	if value > 2048 {
		return 2048
	}
	return value
}

// filterVectorsByAsset removes retained vectors for one asset before a scoped rebuild.
func filterVectorsByAsset(vectors []RAGVectorRecord, assetID string) []RAGVectorRecord {
	kept := vectors[:0]
	for _, vector := range vectors {
		if vector.AssetID == assetID {
			continue
		}
		kept = append(kept, vector)
	}
	return kept
}

// sparseEmbeddingVector builds a deterministic local sparse lexical embedding for fallback vector search.
func sparseEmbeddingVector(text string, dimensions int) map[string]float64 {
	terms := tokenize(text)
	if len(terms) == 0 {
		return nil
	}
	weights := make(map[string]float64, len(terms))
	for _, term := range terms {
		index := int(hashTerm(term) % uint64(dimensions))
		key := strconv.Itoa(index)
		weights[key] += 1
	}
	var norm float64
	for _, value := range weights {
		norm += value * value
	}
	if norm <= 0 {
		return nil
	}
	norm = math.Sqrt(norm)
	for key, value := range weights {
		weights[key] = value / norm
	}
	return weights
}

// sparseCosine returns cosine similarity for two L2-normalized sparse vectors.
func sparseCosine(left map[string]float64, right map[string]float64) float64 {
	if len(left) == 0 || len(right) == 0 {
		return 0
	}
	if len(left) > len(right) {
		left, right = right, left
	}
	var score float64
	for key, leftValue := range left {
		score += leftValue * right[key]
	}
	return score
}

// hashTerm computes a stable non-cryptographic hash for local sparse-vector dimensions.
func hashTerm(term string) uint64 {
	var hash uint64 = 1469598103934665603
	for _, b := range []byte(term) {
		hash ^= uint64(b)
		hash *= 1099511628211
	}
	return hash
}
