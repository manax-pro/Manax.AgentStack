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
	"manax/agent-stack/internal/people"
)

func TestLayer48QualityRoutesAreAuthenticatedAndReturnReports(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	peopleStore, err := people.NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("people.NewStore failed: %v", err)
	}
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Contacts: []people.ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: false}}, PrivacyPolicy: people.PrivacyPolicy{Sensitivity: "restricted", ExportAllowed: true}, Confidence: 0.6}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	if _, err := graphStore.ImportSnapshot([]byte(`{"nodes":[{"id":"contact:bad","kind":"contact_channel","label":"alice@example.test"}],"edges":[]}`), knowledgegraph.SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")
	for _, path := range []string{"/manax/api/people/dossier/quality", "/manax/api/knowledge/quality"} {
		unauthorized := httptest.NewRecorder()
		if !handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, path, nil)) || unauthorized.Code != http.StatusUnauthorized {
			t.Fatalf("expected authenticated ownership for %s, got %d", path, unauthorized.Code)
		}
		authorized := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
		if !handler.ServeHTTP(authorized, request) || authorized.Code != http.StatusOK {
			t.Fatalf("expected quality report for %s, got %d: %s", path, authorized.Code, authorized.Body.String())
		}
		if !strings.Contains(authorized.Body.String(), "quality") || !strings.Contains(authorized.Body.String(), "issue_count") {
			t.Fatalf("unexpected quality response for %s: %s", path, authorized.Body.String())
		}
	}
}

func TestLayer48TemplatesExposeQualityControls(t *testing.T) {
	if !strings.Contains(peopleTemplate, "Ontology data quality") || !strings.Contains(peopleTemplate, "quality-run") {
		t.Fatalf("people template does not expose ontology quality controls")
	}
	if !strings.Contains(knowledgeTemplate, "Graph quality") || !strings.Contains(knowledgeTemplate, "graph-quality") {
		t.Fatalf("knowledge template does not expose graph quality controls")
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v77") {
		t.Fatalf("expected PWA cache version bump")
	}
}
