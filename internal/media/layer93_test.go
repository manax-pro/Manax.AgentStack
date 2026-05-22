package media

import (
	"strings"
	"testing"
)

// TestLayer93LocalTextExtractionAndRAGSearch verifies the safe local path from upload to extraction, indexing, and search.
func TestLayer93LocalTextExtractionAndRAGSearch(t *testing.T) {
	store, err := NewStore(t.TempDir(), 1024*1024, 20)
	if err != nil {
		t.Fatalf("store init failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("Hermes remembers KuCoin staking plans and BTC allocation notes."), "notes.txt", "text/plain", []string{"rag", "crypto"}, "test notes")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	job, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, Actor: "test"})
	if err != nil {
		t.Fatalf("queue failed: %v", err)
	}
	if job.Status != ExtractionJobStatusCompleted || job.TextOutput == "" {
		t.Fatalf("expected completed local text job: %+v", job)
	}
	index, err := store.BuildRAGIndex(RAGIndexRequest{AssetID: asset.ID})
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}
	if index.ChunksIndexed == 0 || index.TotalChunks == 0 {
		t.Fatalf("expected indexed chunks: %+v", index)
	}
	search, err := store.SearchRAG(RAGSearchRequest{Query: "KuCoin staking", Limit: 5})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(search.Hits) == 0 || !strings.Contains(search.Hits[0].Snippet, "KuCoin") {
		t.Fatalf("expected KuCoin hit: %+v", search)
	}
}

// TestLayer93ExternalExtractorOutputCanFeedRAG verifies controlled fixture output for audio-like assets.
func TestLayer93ExternalExtractorOutputCanFeedRAG(t *testing.T) {
	store, err := NewStore(t.TempDir(), 1024*1024, 20)
	if err != nil {
		t.Fatalf("store init failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("not a real wav but enough for metadata"), "voice.wav", "audio/wav", []string{"voice"}, "voice fixture")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	job, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, ExtractorKind: ExtractorKindASR, Actor: "test"})
	if err != nil {
		t.Fatalf("queue failed: %v", err)
	}
	if job.Status != ExtractionJobStatusWaitingExternal {
		t.Fatalf("expected waiting external job: %+v", job)
	}
	completed, err := store.SubmitExtractionOutput(ExtractionJobOutput{JobID: job.ID, Text: "The user asks Hermes to summarize a portfolio reconciliation report.", Language: "en-US", ExternalReference: "fixture-1"})
	if err != nil {
		t.Fatalf("submit output failed: %v", err)
	}
	if completed.Status != ExtractionJobStatusCompleted {
		t.Fatalf("expected completed external output: %+v", completed)
	}
	if _, err := store.BuildRAGIndex(RAGIndexRequest{RebuildAll: true}); err != nil {
		t.Fatalf("index failed: %v", err)
	}
	search, err := store.SearchRAG(RAGSearchRequest{Query: "portfolio reconciliation", Limit: 5})
	if err != nil {
		t.Fatalf("search failed: %v", err)
	}
	if len(search.Hits) == 0 || search.Hits[0].Chunk.SourceJobID != job.ID {
		t.Fatalf("expected hit from submitted extractor output: %+v", search)
	}
}

// TestLayer94RAGChunkApprovalExcludesRejectedChunks verifies review decisions affect default retrieval without deleting provenance.
func TestLayer94RAGChunkApprovalExcludesRejectedChunks(t *testing.T) {
	store, err := NewStore(t.TempDir(), 1024*1024, 20)
	if err != nil {
		t.Fatalf("store init failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("sensitive draft should not be retrieved by default"), "draft.txt", "text/plain", []string{"rag"}, "review fixture")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if _, err := store.BuildRAGIndex(RAGIndexRequest{AssetID: asset.ID}); err != nil {
		t.Fatalf("index failed: %v", err)
	}
	before, err := store.SearchRAG(RAGSearchRequest{Query: "sensitive draft", Limit: 5})
	if err != nil || len(before.Hits) == 0 {
		t.Fatalf("expected search hit before rejection: hits=%+v err=%v", before.Hits, err)
	}
	chunkID := before.Hits[0].Chunk.ID
	review, err := store.ReviewRAGChunks(RAGApprovalRequest{ChunkIDs: []string{chunkID}, Status: RAGChunkApprovalRejected, Reviewer: "test", Note: "not for agent retrieval"})
	if err != nil || review.Updated != 1 {
		t.Fatalf("review failed: review=%+v err=%v", review, err)
	}
	after, err := store.SearchRAG(RAGSearchRequest{Query: "sensitive draft", Limit: 5})
	if err != nil {
		t.Fatalf("search after review failed: %v", err)
	}
	if len(after.Hits) != 0 {
		t.Fatalf("rejected chunk should be excluded by default: %+v", after.Hits)
	}
}
