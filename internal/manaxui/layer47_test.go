package manaxui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestLayer47LogForensicsDetectsErrorAndHotspot(t *testing.T) {
	events := []map[string]any{}
	for i := 0; i < 11; i++ {
		events = append(events, map[string]any{"severity": "info", "route_group": "manax_control", "type": "poll"})
	}
	events = append(events, map[string]any{"severity": "error", "route_group": "manax_control", "type": "poll"})
	report := SummarizeLogForensics(events)
	if len(report.Issues) == 0 || report.Issues[0].Code != "errors_present" {
		t.Fatalf("expected error issue first, got %#v", report.Issues)
	}
}

func TestLayer47ProfileInsightsBuildRecommendations(t *testing.T) {
	payload := []byte(`{"total_observations":4,"current_state":{"estimated_tone":"technical"},"support_signal_counts":{"frustration_or_failure_friction":2},"interaction_intent_counts":{"artifact_packaging":3},"planning_signal_counts":{"risk_management":2},"professional_skill_counts":{"ui_ux_product_design":1}}`)
	report, err := buildProfileInsightReport(payload)
	if err != nil {
		t.Fatalf("buildProfileInsightReport failed: %v", err)
	}
	if report.TotalObservations != 4 || len(report.Recommendations) < 3 {
		t.Fatalf("expected aggregate recommendations, got %#v", report)
	}
}

func TestLayer47ReadinessAndGuidedSearchRoutesAreAuthenticated(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	peopleStore, err := people.NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("people.NewStore failed: %v", err)
	}
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice Petrov", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Contacts: []people.ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}, PrivacyPolicy: people.PrivacyPolicy{ExportAllowed: true}, Confidence: 1, UpdatedAt: now}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	snapshot, err := peopleStore.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if _, err := graphStore.RebuildFromPeople(snapshot); err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")

	for _, path := range []string{"/manax/api/people/dossier/readiness", "/manax/api/knowledge/search-plan?q=who%20can%20I%20contact"} {
		unauthorized := httptest.NewRecorder()
		if !handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, path, nil)) || unauthorized.Code != http.StatusUnauthorized {
			t.Fatalf("expected authenticated ownership for %s, got %d", path, unauthorized.Code)
		}
		authorized := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
		if !handler.ServeHTTP(authorized, request) || authorized.Code != http.StatusOK {
			t.Fatalf("expected successful authorized route for %s, got %d: %s", path, authorized.Code, authorized.Body.String())
		}
		if !strings.Contains(authorized.Body.String(), "generated_at") {
			t.Fatalf("expected generated report for %s: %s", path, authorized.Body.String())
		}
	}
}

func TestLayer47LogsAPIIncludesForensics(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.LogDir = t.TempDir()
	cfg.Audit.LogFile = filepath.Join(cfg.Runtime.LogDir, "audit.jsonl")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	if err := os.WriteFile(cfg.Audit.LogFile, []byte(`{"severity":"error","route_group":"manax_control","type":"failure"}`+"\n"), 0o600); err != nil {
		t.Fatalf("write log failed: %v", err)
	}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/manax/api/logs", nil)
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusOK {
		t.Fatalf("expected logs response, got %d: %s", recorder.Code, recorder.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid response JSON: %v", err)
	}
	if body["forensics"] == nil {
		t.Fatalf("expected forensics section: %#v", body)
	}
}
