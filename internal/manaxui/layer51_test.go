package manaxui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/knowledgegraph"
)

func TestLayer51MigrationMatrixRouteAndTemplates(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", graphStore, "")
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/migration-matrix?target=kuzu_cli", nil)
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "migration_matrix") {
		t.Fatalf("expected migration matrix route success, got %d: %s", recorder.Code, recorder.Body.String())
	}
	for _, want := range []string{"Graph migration matrix", "graph-migration-matrix", "/manax/api/knowledge/migration-matrix", "Visual edited-claim diff", "Side-by-side claim editor", "graph-benchmark"} {
		if !strings.Contains(knowledgeTemplate+peopleTemplate, want) {
			t.Fatalf("template missing %q", want)
		}
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v77") {
		t.Fatalf("expected v60 cache")
	}
}
