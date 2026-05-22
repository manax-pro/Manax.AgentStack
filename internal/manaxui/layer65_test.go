package manaxui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestLayer65KnowledgeSourceBacklinksAPI(t *testing.T) {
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
	now := time.Date(2026, 5, 21, 12, 0, 0, 0, time.UTC)
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, Profession: "graph engineer", VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual", Evidence: []people.EvidenceItem{{Timestamp: now, Source: "manual", TextPreview: "Profession: graph engineer"}}, VerificationHistory: []people.VerificationEvent{{Timestamp: now, Status: people.VerifiedStatus, Actor: "unit"}}}); err != nil {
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
	request := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-backlinks?limit=10", nil)
	request.Header.Set(cfg.Auth.HeaderName, "test-key")
	response := httptest.NewRecorder()
	if !handler.ServeHTTP(response, request) || response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "source_fact_backlinks") || !strings.Contains(response.Body.String(), "profession") {
		t.Fatalf("unexpected source-backlinks response %d: %s", response.Code, response.Body.String())
	}
}

func TestLayer65KnowledgeSourceBacklinkSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Source-fact backlinks", "/manax/api/knowledge/source-backlinks", "graph-backlink-refresh", "source_fact_backlinks", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer65 UI marker %q", want)
		}
	}
}
