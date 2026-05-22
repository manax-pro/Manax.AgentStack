package manaxui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestLayer67SourceFactImpactQueueAPIRecordsAndRollsBack(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Runtime.LogDir = dir
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.PersonalMemory.WorkspaceFile = filepath.Join(dir, "people.json")
	cfg.KnowledgeGraph.GraphFile = filepath.Join(dir, "graph.json")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	peopleStore, err := people.NewStore(cfg.PersonalMemory.WorkspaceFile, 100)
	if err != nil {
		t.Fatalf("people.NewStore failed: %v", err)
	}
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, Profession: "developer", VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual"}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(cfg.KnowledgeGraph.GraphFile, cfg.KnowledgeGraph.MaxNodes, cfg.KnowledgeGraph.MaxEdges)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	peopleSnapshot, err := peopleStore.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if _, err := graphStore.RebuildFromPeople(peopleSnapshot); err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")
	payload := SourceFactEditHandoffRequest{Edit: people.SourceFactEditRequest{RecordID: "alice", FactPath: "profession", Action: people.SourceFactEditActionEdit, NewValue: "knowledge graph engineer", ExpectedPreviousValue: "developer", Confirmed: true, ConfirmationPhrase: people.SourceFactEditConfirmationPhrase, ObjectID: "person:alice"}, Limit: 50}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	apply := httptest.NewRecorder()
	applyRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-handoff", bytes.NewReader(body))
	applyRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(apply, applyRequest) || apply.Code != http.StatusOK {
		t.Fatalf("unexpected apply response %d: %s", apply.Code, apply.Body.String())
	}
	queue := httptest.NewRecorder()
	queueRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-impact-queue", nil)
	queueRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(queue, queueRequest) || queue.Code != http.StatusOK || !strings.Contains(queue.Body.String(), "pending_review") {
		t.Fatalf("unexpected queue response %d: %s", queue.Code, queue.Body.String())
	}
	var decoded map[string]SourceFactEditImpactQueueAPIReport
	if err := json.Unmarshal(queue.Body.Bytes(), &decoded); err != nil {
		t.Fatalf("Unmarshal queue failed: %v", err)
	}
	tasks := decoded["source_fact_edit_impact_queue"].Queue.Tasks
	if len(tasks) != 1 {
		t.Fatalf("expected one impact task, got %#v", decoded)
	}
	rollbackBody, err := json.Marshal(SourceFactEditImpactQueueRequest{Action: "rollback", TaskID: tasks[0].ID, Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactImpactReviewConfirmationPhrase, Note: "test rollback", Limit: 50})
	if err != nil {
		t.Fatalf("Marshal rollback failed: %v", err)
	}
	rollback := httptest.NewRecorder()
	rollbackRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-impact-queue", bytes.NewReader(rollbackBody))
	rollbackRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(rollback, rollbackRequest) || rollback.Code != http.StatusOK || !strings.Contains(rollback.Body.String(), "reverted") {
		t.Fatalf("unexpected rollback response %d: %s", rollback.Code, rollback.Body.String())
	}
	snapshot, err := peopleStore.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot after rollback failed: %v", err)
	}
	if got := snapshot.Records[0].Profession; got != "developer" {
		t.Fatalf("expected rollback to restore profession, got %q", got)
	}
}

func TestLayer67SourceFactImpactQueueSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Source-fact edit impact queue", "/manax/api/knowledge/source-edit-impact-queue", "graph-impact-refresh", "graph-impact-rollback", "source_fact_edit_impact_queue", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer67 UI marker %q", want)
		}
	}
}
