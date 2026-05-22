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

func TestLayer55TrustRootRegistryRoutePersistsRegistry(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.LogDir = t.TempDir()
	cfg.PersonalMemory.Enabled = false
	cfg.KnowledgeGraph.Enabled = false
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("test-key")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", nil, "", nil, "")
	body := `{"current_key_id":"ci","rotation_days":90,"roots":[{"key_id":"ci","algorithm":"Ed25519","public_key_base64":"abc"}]}`
	request := httptest.NewRequest(http.MethodPut, "/manax/api/quality/trust-roots/registry", bytes.NewBufferString(body))
	request.Header.Set(cfg.Auth.HeaderName, "test-key")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	if !handler.ServeHTTP(response, request) || response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "current_root_trusted") {
		t.Fatalf("unexpected trust-root registry response %d: %s", response.Code, response.Body.String())
	}
}

func TestLayer55ProviderWebhookDispatchUpdatesHistory(t *testing.T) {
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
		t.Fatalf("seed failed: %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) { writer.WriteHeader(http.StatusAccepted) }))
	defer server.Close()
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", store, "", nil, "")
	body := `{"record_id":"alice","action":"send_email","provider":"webhook","endpoint":"` + server.URL + `","auth_reference":"env:MANAX_TEST_TOKEN","granted_scopes":["message.send"],"terms_accepted":true,"confirmed":true,"confirmation_phrase":"APPLY","subject":"Hi","body":"Hello"}`
	request := httptest.NewRequest(http.MethodPost, "/manax/api/people/provider-actions", bytes.NewBufferString(body))
	request.Header.Set(cfg.Auth.HeaderName, "test-key")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	if !handler.ServeHTTP(response, request) || response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "provider_action_record") {
		t.Fatalf("unexpected provider webhook response %d: %s", response.Code, response.Body.String())
	}
	history, err := store.ProviderActionHistory(10)
	if err != nil || len(history) != 1 || history[0].DispatchStatus != "sent" || history[0].Status != "sent" {
		t.Fatalf("expected dispatched history row, got history=%+v err=%v", history, err)
	}
}

func TestLayer55TemplatesExposeProviderAuditAndPersistentTrustRoots(t *testing.T) {
	for _, want := range []string{"provider-audit-preview", "trust-roots-save", "/manax/api/quality/trust-roots/registry", "manax-shell-v77"} {
		if !strings.Contains(peopleTemplate+serviceWorkerJS, want) {
			t.Fatalf("expected template or service worker to contain %q", want)
		}
	}
}
