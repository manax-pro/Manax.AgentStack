package media

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
)

// TestLayer94BackendExtractorWorkerRunsConfiguredCommand verifies the server-side worker path with JSON argv, schema validation, and RAG indexing.
func TestLayer94BackendExtractorWorkerRunsConfiguredCommand(t *testing.T) {
	store, err := NewStore(t.TempDir(), 1024*1024, 20)
	if err != nil {
		t.Fatalf("store init failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("fake audio bytes"), "voice.wav", "audio/wav", []string{"voice"}, "worker fixture")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	job, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, ExtractorKind: ExtractorKindASR, Actor: "test"})
	if err != nil {
		t.Fatalf("queue failed: %v", err)
	}
	if job.Status != ExtractionJobStatusWaitingExternal {
		t.Fatalf("expected waiting job: %+v", job)
	}
	command := []string{os.Args[0], "-test.run=TestLayer94WorkerHelperProcess", "--", job.ID}
	encoded, err := json.Marshal(command)
	if err != nil {
		t.Fatalf("command marshal failed: %v", err)
	}
	t.Setenv("GO_WANT_MANAX_LAYER94_WORKER_HELPER", "1")
	t.Setenv(MediaExtractorWorkerEnableEnv, MediaExtractorWorkerAcceptance)
	t.Setenv("MANAX_ASR_COMMAND", string(encoded))
	result, err := store.RunExtractorWorkerOnce(context.Background(), ExtractorWorkerRequest{JobID: job.ID, Actor: "test-worker"})
	if err != nil {
		t.Fatalf("worker failed: %v", err)
	}
	if !result.Allowed || !result.Submitted || result.Job == nil || result.Job.Status != ExtractionJobStatusCompleted {
		t.Fatalf("unexpected worker result: %+v", result)
	}
	if !strings.Contains(result.Job.TextOutput, "layer ninety four transcript") {
		t.Fatalf("worker text was not accepted: %+v", result.Job)
	}
	index, err := store.BuildRAGIndex(RAGIndexRequest{RebuildAll: true})
	if err != nil {
		t.Fatalf("index failed: %v", err)
	}
	if index.ChunksIndexed == 0 {
		t.Fatalf("expected indexed worker output: %+v", index)
	}
}

// TestLayer94BackendExtractorWorkerRequiresExplicitOptIn verifies the worker gate cannot start processes by default.
func TestLayer94BackendExtractorWorkerRequiresExplicitOptIn(t *testing.T) {
	store, err := NewStore(t.TempDir(), 1024*1024, 20)
	if err != nil {
		t.Fatalf("store init failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("fake audio bytes"), "voice.wav", "audio/wav", nil, "")
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	job, err := store.QueueExtractionJob(ExtractionJobRequest{AssetID: asset.ID, ExtractorKind: ExtractorKindASR})
	if err != nil {
		t.Fatalf("queue failed: %v", err)
	}
	t.Setenv("MANAX_ASR_COMMAND", runtime.GOOS)
	result, err := store.RunExtractorWorkerOnce(context.Background(), ExtractorWorkerRequest{JobID: job.ID})
	if err != nil {
		t.Fatalf("worker gate returned hard error: %v", err)
	}
	if result.Allowed || result.Submitted || len(result.Findings) == 0 {
		t.Fatalf("expected explicit opt-in blocker: %+v", result)
	}
}

// TestLayer94WorkerHelperProcess is executed as a child process by TestLayer94BackendExtractorWorkerRunsConfiguredCommand.
func TestLayer94WorkerHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_MANAX_LAYER94_WORKER_HELPER") != "1" {
		return
	}
	jobID := os.Getenv("MANAX_MEDIA_JOB_ID")
	if jobID == "" {
		os.Exit(2)
	}
	_, _ = os.Stdout.WriteString(`{"job_id":"` + jobID + `","text":"layer ninety four transcript from backend ASR worker","language":"en-US","external_reference":"helper-fixture","findings":["fixture output"]}`)
	os.Exit(0)
}
