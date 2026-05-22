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

func TestLayer68SourceFactReviewDashboardAPIBatchAcceptsOnlyLowRisk(t *testing.T) {
	cfg := config.Default()
	dir := t.TempDir()
	cfg.Runtime.LogDir = dir
	cfg.Audit.LogFile = filepath.Join(dir, "audit.jsonl")
	cfg.KnowledgeGraph.GraphFile = filepath.Join(dir, "graph.json")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(cfg.KnowledgeGraph.GraphFile, cfg.KnowledgeGraph.MaxNodes, cfg.KnowledgeGraph.MaxEdges)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	low, err := graphStore.RecordSourceFactEditImpactTask(layer68EditResult("alice", "profession", "developer", "engineer"), knowledgegraph.GraphImpactReport{AddedNodes: []knowledgegraph.Node{{ID: "profession:engineer", Kind: knowledgegraph.NodeProfession, Label: "engineer"}}}, "person:alice", "test", "low")
	if err != nil {
		t.Fatalf("RecordSourceFactEditImpactTask low failed: %v", err)
	}
	_, err = graphStore.RecordSourceFactEditImpactTask(layer68EditResult("bob", "preferences[0]", "old", "new"), knowledgegraph.GraphImpactReport{AddedNodes: []knowledgegraph.Node{{ID: "n1"}, {ID: "n2"}, {ID: "n3"}, {ID: "n4"}, {ID: "n5"}, {ID: "n6"}}}, "person:bob", "test", "high")
	if err != nil {
		t.Fatalf("RecordSourceFactEditImpactTask high failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", graphStore, "")
	get := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-dashboard", nil)
	getRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(get, getRequest) || get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "batch_accept_eligible") {
		t.Fatalf("unexpected dashboard response %d: %s", get.Code, get.Body.String())
	}
	body, err := json.Marshal(SourceFactEditReviewDashboardAPIRequest{Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactReviewDashboardConfirmationPhrase, Note: "accept low risk"})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	post := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-dashboard", bytes.NewReader(body))
	postRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(post, postRequest) || post.Code != http.StatusOK || !strings.Contains(post.Body.String(), low.ID) {
		t.Fatalf("unexpected batch accept response %d: %s", post.Code, post.Body.String())
	}
	accepted, err := graphStore.FindSourceFactEditImpactTask(low.ID)
	if err != nil {
		t.Fatalf("FindSourceFactEditImpactTask failed: %v", err)
	}
	if accepted.Status != knowledgegraph.SourceFactImpactStatusAccepted {
		t.Fatalf("expected low-risk task accepted, got %#v", accepted)
	}
}

func TestLayer68SourceFactReviewDashboardSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Source-fact edit review dashboard", "/manax/api/knowledge/source-edit-review-dashboard", "graph-review-refresh", "graph-review-batch-accept", "source_fact_edit_review_dashboard", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer68 UI marker %q", want)
		}
	}
}

func layer68EditResult(recordID string, factPath string, before string, after string) people.SourceFactEditResult {
	return people.SourceFactEditResult{
		Changed:  true,
		RecordID: recordID,
		FactPath: factPath,
		Action:   people.SourceFactEditActionEdit,
		BeforeFact: people.SourceFactValue{
			FactPath:    factPath,
			FactKind:    "record_field",
			Value:       before,
			DisplayText: factPath + ": " + before,
			Present:     true,
		},
		AfterFact: people.SourceFactValue{
			FactPath:    factPath,
			FactKind:    "record_field",
			Value:       after,
			DisplayText: factPath + ": " + after,
			Present:     true,
		},
		BeforeRecord: people.PersonRecord{ID: recordID},
		AfterRecord:  people.PersonRecord{ID: recordID},
	}
}
