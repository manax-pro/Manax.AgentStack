package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestLayer113EvidenceMaturityRoutes verifies that the maturity cockpit, APIs, upload route, and service-worker cache marker are wired.
func TestLayer113EvidenceMaturityRoutes(t *testing.T) {
	haystack := serviceWorkerJS + operatorEvidenceMaturityTemplate
	for _, want := range []string{"/manax/deployment/maturity", "/manax/api/deployment/evidence-maturity", "/manax/api/deployment/evidence-maturity.md", "/manax/api/live/redacted-fixture-upload", "manax-shell-v113", "Evidence maturity"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("layer113 UI artifacts missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Date(2026, 5, 22, 16, 0, 0, 0, time.UTC))
	if !coverageContains(report, "/manax/api/deployment/evidence-maturity") || !coverageContains(report, "/manax/deployment/maturity") || !coverageContains(report, "/manax/api/live/redacted-fixture-upload") {
		t.Fatalf("UI coverage does not list layer113 maturity routes")
	}
}

// TestLayer113EvidenceMaturityAPI verifies that the authenticated API returns all major maturity sections.
func TestLayer113EvidenceMaturityAPI(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/evidence-maturity", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorEvidenceMaturityAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"evidence_maturity", "fixture_upload_wizard", "provider_mock_servers", "evidence_pack", "communication_privacy_preview", "exchange_execution_registry", "report_diff"} {
		if !strings.Contains(body, want) {
			t.Fatalf("evidence maturity API body missing %q: %s", want, body)
		}
	}
}

// TestLayer113EvidenceMaturityMarkdown verifies the Markdown export route for the maturity cockpit.
func TestLayer113EvidenceMaturityMarkdown(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/evidence-maturity.md", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorEvidenceMaturityMarkdownAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	if !strings.Contains(body, "Manax operator evidence maturity") || !strings.Contains(body, "Provider mock servers") {
		t.Fatalf("unexpected markdown body: %s", body)
	}
}
