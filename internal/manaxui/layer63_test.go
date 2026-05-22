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

func TestLayer63KnowledgeCorrectionsAPI(t *testing.T) {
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
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", graphStore, "")
	body, _ := json.Marshal(knowledgegraph.GraphCorrection{Operation: knowledgegraph.GraphCorrectionOperationUpsert, Target: knowledgegraph.GraphCorrectionTargetNode, Node: &knowledgegraph.Node{Kind: knowledgegraph.NodeOntologyFacet, Label: "Mineral water rest"}, Reason: "operator category", Confirmed: true, ConfirmationPhrase: knowledgegraph.GraphCorrectionConfirmationPhrase})
	postReq := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/corrections", bytes.NewReader(body))
	postReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	postReq.Header.Set("Content-Type", "application/json")
	postResp := httptest.NewRecorder()
	if !handler.ServeHTTP(postResp, postReq) || postResp.Code != http.StatusOK || !strings.Contains(postResp.Body.String(), "graph_correction_report") {
		t.Fatalf("unexpected correction POST response %d: %s", postResp.Code, postResp.Body.String())
	}
	getReq := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/corrections", nil)
	getReq.Header.Set(cfg.Auth.HeaderName, "test-key")
	getResp := httptest.NewRecorder()
	if !handler.ServeHTTP(getResp, getReq) || getResp.Code != http.StatusOK || !strings.Contains(getResp.Body.String(), "Mineral water rest") {
		t.Fatalf("unexpected correction GET response %d: %s", getResp.Code, getResp.Body.String())
	}
}

func TestLayer63KnowledgeCorrectionSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"Graph correction overlay", "/manax/api/knowledge/corrections", "graph-correction-apply", "graph-correction-delete", "graph_correction_report", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer63 UI marker %q", want)
		}
	}
}
