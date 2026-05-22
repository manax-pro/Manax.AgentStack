package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestLayer111ActivationGateRoutesAndShell verifies that the activation-gate page and APIs are wired into the browser shell.
func TestLayer111ActivationGateRoutesAndShell(t *testing.T) {
	haystack := serviceWorkerJS + operatorActivationTemplate
	for _, want := range []string{"/manax/deployment/activation", "/manax/api/deployment/activation-gates", "/manax/api/deployment/activation-gates.md", "manax-shell-v111", "Activation gates"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing activation gate marker %q", want)
		}
	}
	report := buildUICoverageReport(time.Date(2026, 5, 22, 13, 30, 0, 0, time.UTC))
	if !coverageContains(report, "/manax/api/deployment/activation-gates") || !coverageContains(report, "/manax/deployment/activation") {
		t.Fatalf("activation gates are missing from UI coverage: %#v", report)
	}
}

// TestLayer111ActivationGateAPIShape verifies that the JSON endpoint returns live operation and cross-cutting control decisions.
func TestLayer111ActivationGateAPIShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/activation-gates", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorActivationAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"activation_gates", "live_operations", "payment_checkout", "smart_contract_call", "prohibited_shortcuts", "implementation_slices"} {
		if !strings.Contains(body, want) {
			t.Fatalf("activation gate API is missing %q in %s", want, body)
		}
	}
}

// TestLayer111ActivationGateMarkdownShape verifies that the Markdown export is available for deployment runbooks.
func TestLayer111ActivationGateMarkdownShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/activation-gates.md", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorActivationMarkdownAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"# Manax operator activation gates", "Live operation gates", "Cross-cutting controls", "Prohibited shortcuts"} {
		if !strings.Contains(body, want) {
			t.Fatalf("activation gate Markdown is missing %q in %s", want, body)
		}
	}
}
