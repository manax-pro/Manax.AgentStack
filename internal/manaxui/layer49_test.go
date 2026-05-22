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

func TestLayer49ClaimReviewAndMigrationRoutesAreAuthenticated(t *testing.T) {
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
	claim := people.OntologyClaim{Domain: people.OntologyClaimDomainCapability, Field: "skill", Value: "Go", Confidence: 0.8, Weight: 0.8, Source: people.OntologyClaimSourceConversationHeuristic, VerificationStatus: people.DefaultVerificationStatus, Sensitivity: "normal", FirstSeenAt: now, LastSeenAt: now}
	if _, err := store.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.DefaultVerificationStatus, OntologyClaims: []people.OntologyClaim{claim}, Confidence: 0.7}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", store, "", nil, "")
	for _, path := range []string{"/manax/api/people/dossier/claim-review", "/manax/api/people/migration"} {
		unauthorized := httptest.NewRecorder()
		if !handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, path, nil)) || unauthorized.Code != http.StatusUnauthorized {
			t.Fatalf("expected authenticated route ownership for %s, got %d", path, unauthorized.Code)
		}
		authorized := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, path, nil)
		request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
		if !handler.ServeHTTP(authorized, request) || authorized.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d: %s", path, authorized.Code, authorized.Body.String())
		}
	}
	apply := httptest.NewRecorder()
	body := `{"record_id":"alice","claim_key":"` + people.OntologyClaimKey(claim) + `","action":"approve","promote_to_structured_fields":true,"actor":"unit_test"}`
	request := httptest.NewRequest(http.MethodPost, "/manax/api/people/dossier/claim-review", bytes.NewBufferString(body))
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	request.Header.Set("Content-Type", "application/json")
	if !handler.ServeHTTP(apply, request) || apply.Code != http.StatusOK {
		t.Fatalf("expected claim review apply success, got %d: %s", apply.Code, apply.Body.String())
	}
	if !strings.Contains(apply.Body.String(), "claim_review_result") || !strings.Contains(apply.Body.String(), "verified") {
		t.Fatalf("unexpected claim review response: %s", apply.Body.String())
	}
}

func TestLayer49PeopleTemplateExposesClaimReviewControls(t *testing.T) {
	for _, want := range []string{"Claim-level ontology review", "claim-review-run", "migration-run", "/manax/api/people/dossier/claim-review"} {
		if !strings.Contains(peopleTemplate, want) {
			t.Fatalf("people template missing %q", want)
		}
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v77") {
		t.Fatalf("expected PWA cache version bump")
	}
}
