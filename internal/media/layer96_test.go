package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestLayer96AudioGoldenFixtureValidation verifies transcript and loudest-stem regression checks.
func TestLayer96AudioGoldenFixtureValidation(t *testing.T) {
	report := ValidateAudioGoldenFixtures([]AudioGoldenFixture{{
		Name:                       "voice-note-ru",
		Output:                     ExtractionJobOutput{Text: "hello from the target speaker", Language: "en", SpeakerPolicy: "loudest_average_speech_stem", SourceSpans: []ExtractionSourceSpan{{SourceType: "audio_segment", SpeakerLabel: "S0", StartMs: 0, EndMs: 1200}}},
		ExpectedTranscriptContains: []string{"target speaker"},
		ExpectedLanguage:           "en",
		Stems:                      []AudioGoldenStem{{SpeakerLabel: "S0", MeanLoudnessDBFS: "-18.0", MustBeTarget: true}, {SpeakerLabel: "S1", MeanLoudnessDBFS: "-24.5"}},
		Segments:                   []AudioGoldenSegment{{SpeakerLabel: "S0", StartMs: 10, EndMs: 1190, TextContains: "hello"}},
		MinTargetLoudnessGapDB:     3,
	}})
	if report.Passed != 1 || report.Failed != 0 {
		t.Fatalf("expected passing fixture, got %+v", report)
	}
	failed := ValidateAudioGoldenFixtures([]AudioGoldenFixture{{
		Name:                   "bad-loudness",
		Output:                 ExtractionJobOutput{Text: "hello", SpeakerPolicy: "loudest_average_speech_stem"},
		Stems:                  []AudioGoldenStem{{SpeakerLabel: "S0", MeanLoudnessDBFS: "-20", MustBeTarget: true}, {SpeakerLabel: "S1", MeanLoudnessDBFS: "-20.5"}},
		MinTargetLoudnessGapDB: 3,
	}})
	if failed.Failed != 1 || !strings.Contains(strings.Join(failed.Results[0].Findings, " "), "below required") {
		t.Fatalf("expected loudness-gap failure, got %+v", failed)
	}
}

// TestLayer96DocumentGoldenFixtureValidation verifies parser provenance checks for pages, slides, and cells.
func TestLayer96DocumentGoldenFixtureValidation(t *testing.T) {
	report := ValidateDocumentGoldenFixtures([]DocumentGoldenFixture{{
		Name:                 "office-provenance",
		Output:               ExtractionJobOutput{Text: "invoice total", SourceSpans: []ExtractionSourceSpan{{SourceType: "page", PageNumber: 2}, {SourceType: "slide", SlideNumber: 3}, {SourceType: "sheet", SheetName: "Sheet1", CellRange: "A1:B2"}}},
		ExpectedContains:     []string{"invoice"},
		ExpectedPages:        []int{2},
		ExpectedSlides:       []int{3},
		ExpectedCellRanges:   []string{"A1:B2"},
		RequireAnySourceSpan: true,
	}})
	if report.Passed != 1 || report.Failed != 0 {
		t.Fatalf("expected passing document fixture, got %+v", report)
	}
}

// TestLayer96ExternalEmbeddingWorkerBuildsDenseVectors verifies gated command-backed embeddings over RAG chunks.
func TestLayer96ExternalEmbeddingWorkerBuildsDenseVectors(t *testing.T) {
	if os.Getenv("MANAX_LAYER96_EMBEDDING_HELPER") == "1" {
		layer96EmbeddingHelper(t)
		return
	}
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 20)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.StoreUpload(strings.NewReader("alpha beta gamma"), "note.txt", "text/plain", []string{"rag"}, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BuildRAGIndex(RAGIndexRequest{RebuildAll: true, ChunkChars: 200}); err != nil {
		t.Fatal(err)
	}
	t.Setenv(RAGEmbeddingWorkerEnableEnv, RAGEmbeddingWorkerAcceptance)
	command, _ := json.Marshal([]string{os.Args[0], "-test.run=TestLayer96ExternalEmbeddingWorkerBuildsDenseVectors", "--", "{input}"})
	t.Setenv(RAGEmbeddingCommandEnv, string(command))
	t.Setenv("MANAX_LAYER96_EMBEDDING_HELPER", "1")
	result, err := store.BuildExternalRAGEmbeddingIndex(context.Background(), RAGEmbeddingIndexRequest{RebuildAll: true, TimeoutSeconds: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || !result.Submitted || result.VectorsIndexed != 1 {
		t.Fatalf("unexpected embedding result: %+v", result)
	}
	search, err := store.SearchRAGVector(RAGVectorSearchRequest{Query: "alpha", QueryWeights: []float64{1, 0, 0}, VectorKind: RAGVectorKindExternalDenseV1})
	if err != nil {
		t.Fatal(err)
	}
	if len(search.Hits) != 1 || search.Hits[0].Score <= 0.99 {
		t.Fatalf("expected dense vector hit, got %+v", search)
	}
}

// layer96EmbeddingHelper emits a strict embedding-worker JSON response for the command-backed embedding test.
func layer96EmbeddingHelper(t *testing.T) {
	if len(os.Args) == 0 {
		return
	}
	args := os.Args
	payloadPath := args[len(args)-1]
	payloadBytes, err := os.ReadFile(payloadPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	var input RAGEmbeddingCommandInput
	if err := json.Unmarshal(payloadBytes, &input); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	out := RAGEmbeddingCommandOutput{ChunkID: input.ChunkID, TextSHA256: input.TextSHA256, Weights: []float64{1, 0, 0}, ModelReference: "test-embedding", ExternalReference: "layer96-helper"}
	_ = json.NewEncoder(os.Stdout).Encode(out)
	os.Exit(0)
}
