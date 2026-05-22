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

func TestLayer72SourceFactReviewReplayBaselinesAPI(t *testing.T) {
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

	body, err := json.Marshal(SourceFactReviewReplayBaselineAPIRequest{Action: "save_baseline", Name: "Layer 72 baseline", Limit: 20, Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactReviewBaselineConfirmationPhrase})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	post := httptest.NewRecorder()
	postRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-baselines", bytes.NewReader(body))
	postRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(post, postRequest) || post.Code != http.StatusOK || !strings.Contains(post.Body.String(), "Layer 72 baseline") {
		t.Fatalf("unexpected save response %d: %s", post.Code, post.Body.String())
	}
	var envelope map[string]SourceFactReviewReplayBaselineAPIReport
	if err := json.Unmarshal(post.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("Unmarshal save response failed: %v", err)
	}
	baselineID := envelope["source_fact_review_replay_baselines"].Baseline.ID
	if baselineID == "" {
		t.Fatalf("expected baseline id in response: %s", post.Body.String())
	}

	compareBody, err := json.Marshal(SourceFactReviewReplayBaselineAPIRequest{Action: "compare_baseline", BaselineID: baselineID, Limit: 20, SaveTimeline: true, Confirmed: true, ConfirmationPhrase: knowledgegraph.SourceFactReviewBaselineConfirmationPhrase})
	if err != nil {
		t.Fatalf("Marshal compare failed: %v", err)
	}
	compare := httptest.NewRecorder()
	compareRequest := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-baselines", bytes.NewReader(compareBody))
	compareRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(compare, compareRequest) || compare.Code != http.StatusOK || !strings.Contains(compare.Body.String(), "comparison") || !strings.Contains(compare.Body.String(), "stable") {
		t.Fatalf("unexpected compare response %d: %s", compare.Code, compare.Body.String())
	}

	download := httptest.NewRecorder()
	downloadRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-baselines?baseline_id="+baselineID+"&compare=1&download=1&format=csv&limit=20", nil)
	downloadRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(download, downloadRequest) || download.Code != http.StatusOK || !strings.Contains(download.Body.String(), "comparison_outcome") {
		t.Fatalf("unexpected download response %d: %s", download.Code, download.Body.String())
	}
}

func TestLayer72SourceFactReviewReplayBaselineSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"KG replay baseline registry", "/manax/api/knowledge/source-edit-review-baselines", "graph-baseline-save", "graph-baseline-compare", "graph-baseline-download", "source_fact_review_replay_baselines", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer72 UI marker %q", want)
		}
	}
}
