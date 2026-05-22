package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestLayer114OperatorConformanceRoutes verifies that the conformance page, APIs, signature bridge, and cache marker are wired.
func TestLayer114OperatorConformanceRoutes(t *testing.T) {
	haystack := serviceWorkerJS + operatorConformanceTemplate
	for _, want := range []string{"/manax/deployment/conformance", "/manax/api/deployment/operator-conformance", "/manax/api/deployment/operator-conformance.md", "/manax/api/deployment/evidence-signature-verification", "manax-shell-v114", "Provider fixture schema lint"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("layer114 UI artifacts missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Date(2026, 5, 22, 17, 0, 0, 0, time.UTC))
	if !coverageContains(report, "/manax/api/deployment/operator-conformance") || !coverageContains(report, "/manax/deployment/conformance") || !coverageContains(report, "/manax/api/deployment/evidence-signature-verification") {
		t.Fatalf("UI coverage does not list layer114 conformance routes")
	}
}

// TestLayer114OperatorConformanceAPI verifies that the authenticated API returns all major conformance sections.
func TestLayer114OperatorConformanceAPI(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/operator-conformance", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorConformanceAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"operator_conformance", "fixture_schema_lint", "provider_mock_scenarios", "signature_verifier_bridge", "exchange_activation_drilldown"} {
		if !strings.Contains(body, want) {
			t.Fatalf("conformance API body missing %q: %s", want, body)
		}
	}
}

// TestLayer114OperatorConformanceMarkdown verifies the Markdown export route for the conformance cockpit.
func TestLayer114OperatorConformanceMarkdown(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/operator-conformance.md", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorConformanceMarkdownAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	if !strings.Contains(body, "Manax operator conformance") || !strings.Contains(body, "Provider fixture schema lint") {
		t.Fatalf("unexpected markdown body: %s", body)
	}
}
