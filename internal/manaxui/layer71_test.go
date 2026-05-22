package manaxui

import (
	"bytes"
	"encoding/json"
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

func TestLayer71SourceFactReviewAuditReplayAPI(t *testing.T) {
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
	peopleStore, err := people.NewStore(cfg.PersonalMemory.WorkspaceFile, cfg.PersonalMemory.MaxRecords)
	if err != nil {
		t.Fatalf("people.NewStore failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(cfg.KnowledgeGraph.GraphFile, cfg.KnowledgeGraph.MaxNodes, cfg.KnowledgeGraph.MaxEdges)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	record, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", EntityKind: people.EntityKindPerson, DisplayName: "Alice Example", Profession: "engineer", Evidence: []people.EvidenceItem{{Timestamp: time.Now().UTC(), Source: "manual", Path: "/manax/people", TextPreview: "Alice is an engineer."}}, VerificationHistory: []people.VerificationEvent{{Timestamp: time.Now().UTC(), Status: people.DefaultVerificationStatus, Actor: "test", Note: "review"}}, VerificationStatus: people.DefaultVerificationStatus, Confidence: 1, Source: "manual"})
	if err != nil {
		t.Fatalf("people Upsert failed: %v", err)
	}
	peopleWorkspace, err := peopleStore.Snapshot()
	if err != nil {
		t.Fatalf("people Snapshot failed: %v", err)
	}
	if _, err := graphStore.RebuildFromPeople(peopleWorkspace); err != nil {
		t.Fatalf("graph RebuildFromPeople failed: %v", err)
	}
	if _, err := graphStore.RecordSourceFactEditImpactTask(layer68EditResult(record.ID, "profession", "developer", "engineer"), knowledgegraph.GraphImpactReport{UpdatedNodes: []knowledgegraph.NodeImpactChange{{Before: knowledgegraph.Node{ID: "old"}, After: knowledgegraph.Node{ID: "new"}}}}, "", "test", "queue"); err != nil {
		t.Fatalf("RecordSourceFactEditImpactTask failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")

	get := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-audit-replay?limit=20", nil)
	getRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(get, getRequest) || get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "source_fact_review_audit_replay") || !strings.Contains(get.Body.String(), "stable") {
		t.Fatalf("unexpected replay GET response %d: %s", get.Code, get.Body.String())
	}

	peopleWorkspace, err = peopleStore.Snapshot()
	if err != nil {
		t.Fatalf("people Snapshot failed: %v", err)
	}
	bundle, err := graphStore.SourceFactReviewDecisionAuditExport(peopleWorkspace, knowledgegraph.SourceFactReviewDecisionAuditExportRequest{Limit: 20, Format: knowledgegraph.SourceFactReviewAuditFormatJSONL})
	if err != nil {
		t.Fatalf("SourceFactReviewDecisionAuditExport failed: %v", err)
	}
	encoded, err := knowledgegraph.EncodeSourceFactReviewDecisionAuditExport(bundle, knowledgegraph.SourceFactReviewAuditFormatJSONL)
	if err != nil {
		t.Fatalf("EncodeSourceFactReviewDecisionAuditExport failed: %v", err)
	}
	body, err := json.Marshal(SourceFactReviewAuditReplayAPIRequest{EncodedExport: string(encoded.Data), EncodedFormat: knowledgegraph.SourceFactReviewAuditFormatJSONL, Limit: 20})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	post := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-audit-replay", bytes.NewReader(body))
	postRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(post, postRequest) || post.Code != http.StatusOK || !strings.Contains(post.Body.String(), "bundle_integrity") || !strings.Contains(post.Body.String(), "checked_fixtures") {
		t.Fatalf("unexpected replay POST response %d: %s", post.Code, post.Body.String())
	}
}

func TestLayer71SourceFactReviewAuditReplaySurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Source-fact review audit replay and drift checker", "/manax/api/knowledge/source-edit-review-audit-replay", "graph-replay-current", "graph-replay-pasted", "source_fact_review_audit_replay", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer71 UI marker %q", want)
		}
	}
}
