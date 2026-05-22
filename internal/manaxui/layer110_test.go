package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestLayer110OperatorDossierRoutesAndAPI verifies that the operator dossier page and API are wired into the PWA shell.
func TestLayer110OperatorDossierRoutesAndAPI(t *testing.T) {
	haystack := serviceWorkerJS + operatorDossierTemplate
	for _, want := range []string{"/manax/deployment/dossier", "/manax/api/deployment/operator-dossier", "/manax/api/deployment/operator-dossier.md", "manax-shell-v110", "Operator dossier"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing operator dossier marker %q", want)
		}
	}
}

// TestLayer110OperatorDossierAPIShape verifies that the dossier API returns capability reviews, UI findings, and the technical plan.
func TestLayer110OperatorDossierAPIShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/operator-dossier", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorDossierAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"operator_dossier", "capability_reviews", "finance-payments-remittance-high-risk-checkout", "auto-trading-loop-strategy-governance", "non_negotiable_boundaries"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing operator dossier API marker %q in %s", want, body)
		}
	}
}

// TestLayer110OperatorDossierMarkdownShape verifies the Markdown export is available and contains the technical plan.
func TestLayer110OperatorDossierMarkdownShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/operator-dossier.md", nil)
	response := httptest.NewRecorder()
	handler.serveOperatorDossierMarkdownAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"# Manax operator implementation dossier", "Technical plan", "phase-05-auto-trading-production-loop", "Non-negotiable boundaries"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing operator dossier Markdown marker %q in %s", want, body)
		}
	}
}
