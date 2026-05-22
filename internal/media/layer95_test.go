package media

import (
	"os"
	"strings"
	"testing"
)

func TestLayer95RAGVectorIndexAndSearch(t *testing.T) {
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 100)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := store.StoreUpload(strings.NewReader("alpha beta gamma portfolio risk"), "notes.txt", "text/plain", []string{"rag"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, ExtractorKind: ExtractorKindLocalText}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BuildRAGIndex(RAGIndexRequest{RebuildAll: true, ChunkChars: 200}); err != nil {
		t.Fatal(err)
	}
	vectorResult, err := store.BuildRAGVectorIndex(RAGVectorIndexRequest{RebuildAll: true})
	if err != nil {
		t.Fatal(err)
	}
	if vectorResult.VectorsIndexed == 0 {
		t.Fatalf("expected vectors to be indexed: %#v", vectorResult)
	}
	search, err := store.SearchRAGVector(RAGVectorSearchRequest{Query: "portfolio risk", Limit: 5})
	if err != nil {
		t.Fatal(err)
	}
	if len(search.Hits) == 0 || search.FallbackLexical {
		t.Fatalf("expected vector hits without fallback: %#v", search)
	}
}

func TestLayer95ExtractionSourceSpansReachChunks(t *testing.T) {
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 100)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := store.StoreUpload(strings.NewReader("placeholder"), "scan.pdf", "application/pdf", []string{"rag"}, "")
	if err != nil {
		t.Fatal(err)
	}
	job, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, ExtractorKind: ExtractorKindDocumentParse})
	if err != nil {
		t.Fatal(err)
	}
	completed, err := store.SubmitExtractionOutput(ExtractionJobOutput{JobID: job.ID, Text: "invoice total and payment terms", SourceSpans: []ExtractionSourceSpan{{SourceType: "page", PageNumber: 2, Label: "invoice page"}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(completed.SourceSpans) != 1 || completed.SourceSpans[0].PageNumber != 2 {
		t.Fatalf("expected normalized source span: %#v", completed.SourceSpans)
	}
	if _, err := store.BuildRAGIndex(RAGIndexRequest{RebuildAll: true, ChunkChars: 200}); err != nil {
		t.Fatal(err)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.RAGChunks) == 0 || workspace.RAGChunks[0].PageNumber != 2 || workspace.RAGChunks[0].SourceLocator == "" {
		t.Fatalf("expected chunk provenance from source span: %#v", workspace.RAGChunks)
	}
}

func TestLayer95FixtureValidationAndIsolationReadiness(t *testing.T) {
	report := ValidateExtractionFixtures([]ExtractionFixture{{Name: "bad diarization", ExtractorKind: ExtractorKindDiarization, RequireSpeakerPolicy: true, Output: ExtractionJobOutput{Text: "hello"}}, {Name: "good ocr", ExtractorKind: ExtractorKindOCR, RequireSourceSpans: true, ExpectedContains: []string{"receipt"}, Output: ExtractionJobOutput{Text: "receipt total", SourceSpans: []ExtractionSourceSpan{{SourceType: "page", PageNumber: 1}}}}})
	if report.Passed != 1 || report.Failed != 1 {
		t.Fatalf("unexpected fixture report: %#v", report)
	}
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 100)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(MediaExtractorIsolationModeEnv, MediaExtractorIsolationModeNSJail)
	t.Setenv(MediaExtractorWorkerEnableEnv, MediaExtractorWorkerAcceptance)
	readiness := store.IsolationReadiness()
	if !readiness.Hardened || readiness.Mode != MediaExtractorIsolationModeNSJail {
		t.Fatalf("unexpected isolation readiness: %#v", readiness)
	}
	os.Unsetenv(MediaExtractorIsolationModeEnv)
}
