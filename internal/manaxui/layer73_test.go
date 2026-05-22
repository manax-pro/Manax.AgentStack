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

func TestLayer73SourceFactReviewReplayBaselinePolicyAPI(t *testing.T) {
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
	workspace := knowledgegraph.Workspace{Version: 6, CreatedAt: now, UpdatedAt: now, SourceFactReviewReplayBaselines: []knowledgegraph.SourceFactReviewReplayBaseline{{ID: "baseline-1", Name: "Candidate", Status: knowledgegraph.SourceFactReviewReplayBaselineStatusCandidate, CreatedAt: now, UpdatedAt: now, InitialReplay: knowledgegraph.SourceFactReviewAuditReplayReport{Stable: 1, CheckedFixtures: 1}}, {ID: "baseline-old", Name: "Old Candidate", Status: knowledgegraph.SourceFactReviewReplayBaselineStatusCandidate, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)}}}
	if _, err := graphStore.ImportSnapshot(mustMarshalGraphWorkspaceForLayer73(t, workspace), knowledgegraph.SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")

	updateBody, err := json.Marshal(SourceFactReviewReplayBaselinePolicyAPIRequest{Action: "update_status", BaselineID: "baseline-1", Status: knowledgegraph.SourceFactReviewReplayBaselineStatusProtected, Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactReviewBaselineConfirmationPhrase})
	if err != nil {
		t.Fatalf("Marshal update failed: %v", err)
	}
	update := httptest.NewRecorder()
	updateRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-baseline-policy", bytes.NewReader(updateBody))
	updateRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(update, updateRequest) || update.Code != http.StatusOK || !strings.Contains(update.Body.String(), "protected") {
		t.Fatalf("unexpected policy update response %d: %s", update.Code, update.Body.String())
	}

	dryRun := httptest.NewRecorder()
	dryRunRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-baseline-policy?max_candidate=1", nil)
	dryRunRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(dryRun, dryRunRequest) || dryRun.Code != http.StatusOK || !strings.Contains(dryRun.Body.String(), "retention") {
		t.Fatalf("unexpected retention dry-run response %d: %s", dryRun.Code, dryRun.Body.String())
	}

	download := httptest.NewRecorder()
	downloadRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-baseline-policy?download=1&format=csv&max_candidate=1", nil)
	downloadRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(download, downloadRequest) || download.Code != http.StatusOK || !strings.Contains(download.Body.String(), "deleted_by_retention") {
		t.Fatalf("unexpected retention download response %d: %s", download.Code, download.Body.String())
	}
}

func TestLayer73SourceFactReviewReplayBaselinePolicySurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"KG replay baseline promotion and retention policy", "/manax/api/knowledge/source-edit-review-baseline-policy", "graph-baseline-policy-update", "graph-baseline-policy-enforce", "source_fact_review_replay_baseline_policy", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer73 UI marker %q", want)
		}
	}
}

func mustMarshalGraphWorkspaceForLayer73(t *testing.T, workspace knowledgegraph.Workspace) []byte {
	t.Helper()
	export, err := knowledgegraph.ExportWorkspace(workspace, knowledgegraph.SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ExportWorkspace failed: %v", err)
	}
	return export.Data
}
