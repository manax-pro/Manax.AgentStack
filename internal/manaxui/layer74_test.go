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

func TestLayer74ProtectedBaselineCIGateAPI(t *testing.T) {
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
	if _, err := graphStore.ImportSnapshot(mustMarshalGraphWorkspaceForLayer74(t, graph), knowledgegraph.SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")

	body, err := json.Marshal(SourceFactReviewProtectedBaselineCIGateAPIRequest{BaselineID: "protected-1", Limit: 20})
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/manax/api/knowledge/source-edit-review-ci-gate", bytes.NewReader(body))
	request.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "\"passed\":true") {
		t.Fatalf("unexpected CI gate response %d: %s", recorder.Code, recorder.Body.String())
	}

	download := httptest.NewRecorder()
	downloadRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/source-edit-review-ci-gate?baseline_id=protected-1&download=1&format=csv&limit=20", nil)
	downloadRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	if !handler.ServeHTTP(download, downloadRequest) || download.Code != http.StatusOK || !strings.Contains(download.Body.String(), "replay_outcome") {
		t.Fatalf("unexpected CI gate download response %d: %s", download.Code, download.Body.String())
	}
}

func TestLayer74ProtectedBaselineCIGateSurfaceIsMounted(t *testing.T) {
	haystack := knowledgeTemplate + serviceWorkerJS
	for _, want := range []string{"KG protected baseline CI gate", "/manax/api/knowledge/source-edit-review-ci-gate", "graph-ci-run", "graph-ci-download", "source_fact_review_protected_baseline_ci_gate", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer74 UI marker %q", want)
		}
	}
}

func layer74PeopleWorkspace(now time.Time) people.Workspace {
	return people.Workspace{Records: []people.PersonRecord{people.NormalizeRecord(people.PersonRecord{ID: "alice", EntityKind: people.EntityKindPerson, DisplayName: "Alice Example", Profession: "engineer", VerificationStatus: people.DefaultVerificationStatus, Confidence: 1, Source: "manual", Evidence: []people.EvidenceItem{{Timestamp: now, Source: "manual", Path: "/manax/people", TextPreview: "Alice said she is an engineer."}}, VerificationHistory: []people.VerificationEvent{{Timestamp: now, Status: people.DefaultVerificationStatus, Actor: "test", Note: "source reviewed"}}})}}
}

func layer74GraphWithProtectedBaseline(t *testing.T, source people.Workspace, now time.Time) knowledgegraph.Workspace {
	t.Helper()
	graph := knowledgegraph.BuildFromPeople(source, 100, 100)
	task := knowledgegraph.NewSourceFactEditImpactTask(people.SourceFactEditResult{Changed: true, RecordID: "alice", FactPath: "profession", Action: people.SourceFactEditActionEdit, BeforeFact: people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "developer", DisplayText: "profession: developer", Present: true}, AfterFact: people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "engineer", DisplayText: "profession: engineer", Present: true}, BeforeRecord: people.PersonRecord{ID: "alice"}, AfterRecord: source.Records[0]}, knowledgegraph.GraphImpactReport{UpdatedNodes: []knowledgegraph.NodeImpactChange{{Before: knowledgegraph.Node{ID: "profession:developer"}, After: knowledgegraph.Node{ID: "profession:engineer"}}}}, "person:alice", "test", "audit", now)
	graph.SourceFactEditImpactTasks = []knowledgegraph.SourceFactEditImpactTask{task}
	bundle := knowledgegraph.BuildSourceFactReviewDecisionAuditExport(graph, source, knowledgegraph.SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	replay, err := knowledgegraph.BuildSourceFactReviewAuditReplayReport(graph, source, knowledgegraph.SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("baseline replay failed: %v", err)
	}
	graph.SourceFactReviewReplayBaselines = []knowledgegraph.SourceFactReviewReplayBaseline{{ID: "protected-1", Name: "Protected KG", Status: knowledgegraph.SourceFactReviewReplayBaselineStatusProtected, CreatedAt: now, UpdatedAt: now, Filters: knowledgegraph.SourceFactReviewAuditReplayRequest{Limit: 20}, BundleManifest: bundle.Manifest, Fixtures: bundle.RegressionFixtures, InitialReplay: replay}}
	return graph
}

func mustMarshalGraphWorkspaceForLayer74(t *testing.T, workspace knowledgegraph.Workspace) []byte {
	t.Helper()
	export, err := knowledgegraph.ExportWorkspace(workspace, knowledgegraph.SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ExportWorkspace failed: %v", err)
	}
	return export.Data
}
