package manaxui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/people"
)

// TestLayer45PeopleGovernanceRoutes verifies the new ontology, calendar, and governance artifact endpoints are authenticated and usable.
func TestLayer45PeopleGovernanceRoutes(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	store, err := people.NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, PrivacyPolicy: people.PrivacyPolicy{ReminderAllowed: true, Retention: "review_30d"}, ImportantDates: []people.ImportantDate{{Kind: "birthday", Date: "1990-01-02", ReminderEnabled: true}}}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", store, "", nil, "")

	cases := []struct {
		method string
		path   string
		body   string
		want   string
	}{
		{method: http.MethodGet, path: "/manax/api/people/ontology-schema", want: "ontology_schema"},
		{method: http.MethodPost, path: "/manax/api/people/calendar-adapter", body: `{"provider":"ics","dry_run":true}`, want: "calendar_adapter_plan"},
		{method: http.MethodPost, path: "/manax/api/people/privacy-audit/export", body: `{"format":"jsonl","include_records":true}`, want: "governance_artifact"},
	}
	for _, item := range cases {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(item.method, item.path, bytes.NewBufferString(item.body))
		request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
		request.Header.Set("Content-Type", "application/json")
		if !handler.ServeHTTP(recorder, request) {
			t.Fatalf("expected route %s to be handled", item.path)
		}
		if recorder.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200 for %s, got %d: %s", item.path, recorder.Code, recorder.Body.String())
		}
		if !strings.Contains(recorder.Body.String(), item.want) {
			t.Fatalf("response for %s missed %q: %s", item.path, item.want, recorder.Body.String())
		}
	}
}

// TestLayer45LogTimelineSummaryPreservesDiagnosticBuckets verifies trend summaries expose errors, warnings, and route groups.
func TestLayer45LogTimelineSummaryPreservesDiagnosticBuckets(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	summary := SummarizeLogTimeline([]map[string]any{
		{"timestamp": now.Format(time.RFC3339), "event_type": "people_update", "severity": "info", "category": "people", "path": "/manax/api/people"},
		{"timestamp": now.Add(time.Minute).Format(time.RFC3339), "event_type": "graph_error", "severity": "error", "category": "knowledge", "path": "/manax/api/knowledge/search"},
	})
	if summary.EventCount != 2 || summary.ErrorCount != 1 {
		t.Fatalf("unexpected summary counters: %#v", summary)
	}
	if summary.RouteGroups["people"] != 1 || summary.RouteGroups["knowledge"] != 1 {
		t.Fatalf("unexpected route groups: %#v", summary.RouteGroups)
	}
	if len(summary.Segments) != 2 {
		t.Fatalf("expected two minute buckets, got %#v", summary.Segments)
	}
}
