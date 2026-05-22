package manaxui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestLayer78AcceptedDriftOverrideReviewAPI(t *testing.T) {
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
	now := time.Now().UTC()
	source := layer74PeopleWorkspace(now)
	if _, err := peopleStore.Upsert(source.Records[0]); err != nil {
		t.Fatalf("people Upsert failed: %v", err)
	}
	graph := layer74GraphWithProtectedBaseline(t, source, now)
	graph.SourceFactEditImpactTasks = nil
	if _, err := graphStore.ImportSnapshot(mustMarshalGraphWorkspaceForLayer74(t, graph), knowledgegraph.SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	reason := "Manual review confirmed the missing task drift is expected for this protected baseline migration."
	override := knowledgegraph.SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: "protected-1", Reason: reason, AcceptedDrifts: []knowledgegraph.SourceFactReviewProtectedBaselineCIGateOverrideEntry{{TaskID: graph.SourceFactReviewReplayBaselines[0].Fixtures[0].TaskID, Outcome: knowledgegraph.SourceFactAuditReplayOutcomeMissingTask, RowHash: graph.SourceFactReviewReplayBaselines[0].Fixtures[0].RowHash, Reason: reason}}}
	encodedOverride, err := json.Marshal(override)
	if err != nil {
		t.Fatalf("Marshal override failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")
	body, err := json.Marshal(SourceFactReviewProtectedBaselineOverrideReviewAPIRequest{BaselineID: "protected-1", Limit: 20, EncodedOverride: string(encodedOverride)})
	if err != nil {
		t.Fatalf("Marshal request failed: %v", err)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-override-review", bytes.NewReader(body))
	request.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "\"valid\":true") {
		t.Fatalf("unexpected override review response %d: %s", recorder.Code, recorder.Body.String())
	}
	download := httptest.NewRecorder()
	downloadRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-override-review?baseline_id=protected-1&download=1&format=reviewed-override&limit=20&override="+url.QueryEscape(string(encodedOverride)), nil)
	downloadRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(download, downloadRequest) || download.Code != http.StatusOK || !strings.Contains(download.Body.String(), "review_report_hash") {
		t.Fatalf("unexpected override review download response %d: %s", download.Code, download.Body.String())
	}
}

func TestLayer78AcceptedDriftOverrideReviewSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"KG accepted-drift override review workflow", "/manax/api/knowledge/source-edit-review-override-review", "graph-override-review", "graph-override-download", "source_fact_review_protected_baseline_override_review", "manax-shell-v78", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer78 UI marker %q", want)
		}
	}
}
