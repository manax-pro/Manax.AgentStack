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
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestLayer50BulkQualityAndBackendRoutes(t *testing.T) {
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
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	claim := people.OntologyClaim{Domain: people.OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.8, Weight: 0.8, Source: people.OntologyClaimSourceConversationHeuristic, VerificationStatus: people.DefaultVerificationStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.DefaultVerificationStatus, OntologyClaims: []people.OntologyClaim{claim}, Confidence: 0.7}); err != nil {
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

	post := httptest.NewRecorder()
	body := `{"selection_mode":"queue","dry_run":true,"default_action":"approve","max_items":10}`
	request := httptest.NewRequest(http.MethodPost, "/manax/api/people/dossier/claim-review/bulk", bytes.NewBufferString(body))
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	request.Header.Set("Content-Type", "application/json")
	if !handler.ServeHTTP(post, request) || post.Code != http.StatusOK || !strings.Contains(post.Body.String(), "claim_bulk_review") {
		t.Fatalf("expected bulk preview route success, got %d: %s", post.Code, post.Body.String())
	}

	for _, path := range []string{"/manax/api/quality/export", "/manax/api/knowledge/backend-plan"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
		if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusOK {
			t.Fatalf("expected %s success, got %d: %s", path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestLayer50TemplatesExposeVisualEditorBulkAndBackendPlan(t *testing.T) {
	for _, want := range []string{"Side-by-side claim editor", "claim-bulk-preview", "claim-bulk-apply", "/manax/api/people/dossier/claim-review/bulk", "CI quality export"} {
		if !strings.Contains(peopleTemplate, want) {
			t.Fatalf("people template missing %q", want)
		}
	}
	for _, want := range []string{"Graph backend contingency", "graph-backend-plan", "/manax/api/knowledge/backend-plan"} {
		if !strings.Contains(knowledgeTemplate, want) {
			t.Fatalf("knowledge template missing %q", want)
		}
	}
	if strings.Contains(peopleTemplate, "prompt('Corrected claim value'") {
		t.Fatalf("claim editor still uses prompt")
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v77") {
		t.Fatalf("expected PWA cache version bump")
	}
}
