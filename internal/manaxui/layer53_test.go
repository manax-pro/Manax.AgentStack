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

func TestLayer53ClaimValidationAndKuzuBenchmarkRoutes(t *testing.T) {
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
	now := time.Now().UTC()
	claim := people.OntologyClaim{Domain: people.OntologyClaimDomainIdentity, Field: "birthday", Value: "1990-01-02", Confidence: 0.8, Weight: 0.8, Source: people.OntologyClaimSourceConversationHeuristic, VerificationStatus: people.DefaultVerificationStatus, Sensitivity: "personal", FirstSeenAt: now, LastSeenAt: now, EvidenceCount: 1}
	if _, err := peopleStore.Upsert(people.PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, OntologyClaims: []people.OntologyClaim{claim}}); err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	graphStore, err := knowledgegraph.NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("knowledgegraph.NewStore failed: %v", err)
	}
	handler := NewHandlerWithStores(cfg, manager, nil, "", nil, nil, "", peopleStore, "", graphStore, "")
	body := `{"record_id":"alice","claim_key":"` + people.OntologyClaimKey(claim) + `","action":"edit","replacement":{"domain":"identity","field":"birthday","value":"bad-date","sensitivity":"personal"}}`
	request := httptest.NewRequest(http.MethodPost, "/manax/api/people/dossier/claim-review/validate", bytes.NewBufferString(body))
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	recorder := httptest.NewRecorder()
	if !handler.ServeHTTP(recorder, request) || recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "invalid_birthday") {
		t.Fatalf("expected claim validation blocker, got %d: %s", recorder.Code, recorder.Body.String())
	}
	benchmarkRequest := httptest.NewRequest(http.MethodGet, "/manax/api/knowledge/kuzu/benchmark", nil)
	benchmarkRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	benchmarkRecorder := httptest.NewRecorder()
	if !handler.ServeHTTP(benchmarkRecorder, benchmarkRequest) || benchmarkRecorder.Code != http.StatusOK || !strings.Contains(benchmarkRecorder.Body.String(), "kuzu_benchmark") {
		t.Fatalf("expected kuzu benchmark route success, got %d: %s", benchmarkRecorder.Code, benchmarkRecorder.Body.String())
	}
	for _, want := range []string{"claim-validate", "/manax/api/people/dossier/claim-review/validate", "Disposable Kuzu benchmark", "graph-kuzu-benchmark", "/manax/api/knowledge/kuzu/benchmark"} {
		if !strings.Contains(peopleTemplate+knowledgeTemplate, want) {
			t.Fatalf("template missing %q", want)
		}
	}
}
