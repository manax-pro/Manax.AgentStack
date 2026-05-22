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

func TestLayer66KnowledgeSourceEditHandoffAPIAppliesAndRebuildsGraph(t *testing.T) {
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
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, Profession: "graph engineer", VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual"}); err != nil {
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
	preview := httptest.NewRecorder()
	previewRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-handoff?object_id=&record_id=alice&fact_path=profession", nil)
	previewRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(preview, previewRequest) || preview.Code != http.StatusOK || !strings.Contains(preview.Body.String(), "source_fact_edit_handoff") {
		t.Fatalf("unexpected preview response %d: %s", preview.Code, preview.Body.String())
	}
	payload := SourceFactEditHandoffRequest{Edit: people.SourceFactEditRequest{RecordID: "alice", FactPath: "profession", Action: people.SourceFactEditActionEdit, NewValue: "knowledge graph engineer", ExpectedPreviousValue: "graph engineer", Confirmed: true, ConfirmationPhrase: people.SourceFactEditConfirmationPhrase, ObjectID: ""}, Limit: 50}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	apply := httptest.NewRecorder()
	applyRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-handoff", bytes.NewReader(body))
	applyRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(apply, applyRequest) || apply.Code != http.StatusOK || !strings.Contains(apply.Body.String(), "graph_impact") || !strings.Contains(apply.Body.String(), "knowledge graph engineer") {
		t.Fatalf("unexpected apply response %d: %s", apply.Code, apply.Body.String())
	}
}

func TestLayer66KnowledgeSourceEditHandoffSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Source-fact edit handoff", "/manax/api/knowledge/source-edit-handoff", "graph-edit-preview", "graph-edit-apply", "source_fact_edit_handoff", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer66 UI marker %q", want)
		}
	}
}
