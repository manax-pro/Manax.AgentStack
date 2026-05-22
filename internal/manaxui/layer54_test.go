package manaxui

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/people"
)

func TestLayer54PeopleFactsAndProviderActionRoutes(t *testing.T) {
	cfg := config.Default()
	cfg.PersonalMemory.Enabled = true
	cfg.PersonalMemory.WorkspaceFile = filepath.Join(t.TempDir(), "people.json")
	cfg.KnowledgeGraph.Enabled = false
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	store, err := people.NewStore(cfg.PersonalMemory.WorkspaceFile, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, RelationshipToUser: "colleague", VerificationStatus: people.VerifiedStatus, Contacts: []people.ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}, Confidence: 1, Source: "manual"}); err != nil {
		t.Fatalf("failed to seed people store: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", store, "", nil, "")
	factBody := `{"record_id":"alice","action":"add","claim":{"domain":"capability","field":"skill","value":"Go","sensitivity":"normal"}}`
	factRequest := httptest.NewRequest(http.MethodPost, "/manax/api/people/facts", bytes.NewBufferString(factBody))
	factRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	factRequest.Header.Set("Content-Type", "application/json")
	factResponse := httptest.NewRecorder()
	if !handler.ServeHTTP(factResponse, factRequest) || factResponse.Code != http.StatusOK || !strings.Contains(factResponse.Body.String(), "manual_fact") {
		t.Fatalf("unexpected fact route response %d: %s", factResponse.Code, factResponse.Body.String())
	}
	actionBody := `{"record_id":"alice","action":"send_email","provider":"local_outbox","granted_scopes":["message.send"],"terms_accepted":true,"confirmed":true,"confirmation_phrase":"APPLY","subject":"Hi","body":"Hello"}`
	actionRequest := httptest.NewRequest(http.MethodPost, "/manax/api/people/provider-actions", bytes.NewBufferString(actionBody))
	actionRequest.Header.Set(cfg.Auth.HeaderName, "test-key")
	actionRequest.Header.Set("Content-Type", "application/json")
	actionResponse := httptest.NewRecorder()
	if !handler.ServeHTTP(actionResponse, actionRequest) || actionResponse.Code != http.StatusOK || !strings.Contains(actionResponse.Body.String(), "provider_action") {
		t.Fatalf("unexpected provider action response %d: %s", actionResponse.Code, actionResponse.Body.String())
	}
}

func TestLayer54TemplatesExposeManualFactsProviderActionsAndTrustRoots(t *testing.T) {
	for _, want := range []string{"Manual fact editor", "Provider-backed actions", "Trust-root registry", "manual-fact-submit-add", "provider-action-apply", "/manax/api/people/facts", "/manax/api/people/provider-actions", "/manax/api/quality/trust-roots", "manax-shell-v77"} {
		if !strings.Contains(peopleTemplate+serviceWorkerJS, want) {
			t.Fatalf("expected template or service worker to contain %q", want)
		}
	}
}
