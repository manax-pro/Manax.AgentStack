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

func TestLayer46PeopleDossierRouteIsAuthenticatedAndSearchable(t *testing.T) {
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
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	if _, err := store.Upsert(people.PersonRecord{
		ID:                 "alice",
		DisplayName:        "Alice Petrov",
		EntityKind:         people.EntityKindPerson,
		VerificationStatus: people.DefaultVerificationStatus,
		OntologyClaims: []people.OntologyClaim{{
			Domain:             people.OntologyClaimDomainCapability,
			Field:              "skill",
			Value:              "Go",
			Confidence:         0.8,
			Weight:             0.8,
			Source:             people.OntologyClaimSourceManual,
			VerificationStatus: people.DefaultVerificationStatus,
			Sensitivity:        "normal",
			FirstSeenAt:        now,
			LastSeenAt:         now,
		}},
	}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", store, "", nil, "")

	unauthorized := httptest.NewRecorder()
	if !handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/manax/api/people/dossier", nil)) {
		t.Fatal("expected Manax UI handler to own dossier route")
	}
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before auth, got %d", unauthorized.Code)
	}

	authorized := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/manax/api/people/dossier", bytes.NewBufferString(`{"search":"Go","limit":10}`))
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	request.Header.Set("Content-Type", "application/json")
	if !handler.ServeHTTP(authorized, request) {
		t.Fatal("expected Manax UI handler to own dossier route")
	}
	if authorized.Code != http.StatusOK {
		t.Fatalf("expected 200 with API key, got %d: %s", authorized.Code, authorized.Body.String())
	}
	body := authorized.Body.String()
	if !strings.Contains(body, "dossier") || !strings.Contains(body, "Alice Petrov") || !strings.Contains(body, "skill") {
		t.Fatalf("unexpected dossier response: %s", body)
	}
}
