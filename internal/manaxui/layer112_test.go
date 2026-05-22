package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestLayer112EvidenceCockpitRoutes verifies the PWA route, APIs, service-worker cache marker, and coverage row.
func TestLayer112EvidenceCockpitRoutes(t *testing.T) {
	for _, want := range []string{"/manax/deployment/evidence", "/manax/api/deployment/evidence-cockpit", "/manax/api/deployment/evidence-cockpit.md", "manax-shell-v112", "Evidence cockpit"} {
		if !strings.Contains(serviceWorkerJS+operatorEvidenceCockpitTemplate, want) {
			t.Fatalf("layer112 UI artifacts missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Date(2026, 5, 22, 14, 0, 0, 0, time.UTC))
	if !coverageContains(report, "/manax/api/deployment/evidence-cockpit") || !coverageContains(report, "/manax/deployment/evidence") {
		t.Fatalf("UI coverage does not list evidence cockpit routes")
	}
}

// TestLayer112EvidenceCockpitAPI verifies that the authenticated API returns the consolidated report payload.
func TestLayer112EvidenceCockpitAPI(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/evidence-cockpit", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorEvidenceCockpitAPI(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	body := response.Body.String()
	for _, want := range []string{"evidence_cockpit", "provider_fixture_packs", "disabled_state_reasons", "strategy_evidence_drilldown"} {
		if !strings.Contains(body, want) {
			t.Fatalf("evidence API body missing %q: %s", want, body)
		}
	}
}

// TestLayer112EvidenceCockpitMarkdown verifies Markdown export route registration.
func TestLayer112EvidenceCockpitMarkdown(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/evidence-cockpit.md", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorEvidenceCockpitMarkdownAPI(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), "Manax operator evidence cockpit") {
		t.Fatalf("unexpected markdown body: %s", response.Body.String())
	}
}
