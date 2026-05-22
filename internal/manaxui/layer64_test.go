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
)

func TestLayer64KnowledgeEffectiveViewAPI(t *testing.T) {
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
		t.Fatalf("NewStore failed: %v", err)
	}
	body, _ := json.Marshal(knowledgegraph.GraphCorrection{Operation: knowledgegraph.GraphCorrectionOperationUpsert, Target: knowledgegraph.GraphCorrectionTargetNode, Node: &knowledgegraph.Node{Kind: knowledgegraph.NodeOntologyFacet, Label: "Manual review node"}, Reason: "review", Confirmed: true, ConfirmationPhrase: knowledgegraph.GraphCorrectionConfirmationPhrase})
	if _, _, err := graphStore.ApplyCorrection(mustDecodeCorrection(t, body)); err != nil {
		t.Fatalf("ApplyCorrection failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", graphStore, "")
	req := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/effective-view?limit=10", nil)
	req.Header.Set(cfg.Auth.HeaderName, "test-key")
	resp := httptest.NewRecorder()
	if !handler.ServeHTTP(resp, req) || resp.Code != http.StatusOK || !strings.Contains(resp.Body.String(), "effective_view_review") || !strings.Contains(resp.Body.String(), "node_added") {
		t.Fatalf("unexpected effective-view response %d: %s", resp.Code, resp.Body.String())
	}
}

func TestLayer64KnowledgeEffectiveViewSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Effective-view diff review", "/manax/api/knowledge/effective-view", "graph-effective-refresh", "effective_view_review", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer64 UI marker %q", want)
		}
	}
}

func mustDecodeCorrection(t *testing.T, data []byte) knowledgegraph.GraphCorrection {
	t.Helper()
	var correction knowledgegraph.GraphCorrection
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&correction); err != nil {
		t.Fatalf("Decode correction failed: %v", err)
	}
	return correction
}
