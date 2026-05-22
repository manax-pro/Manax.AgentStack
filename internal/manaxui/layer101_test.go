package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

// TestLayer101GovernanceRoutesAndCoverage verifies finance governance surfaces are reachable and represented in the UI matrix.
func TestLayer101GovernanceRoutesAndCoverage(t *testing.T) {
	handler := newLayer101TestHandler(t)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/finance/governance", nil)) {
		t.Fatal("expected finance governance page route to be handled")
	}
	for _, want := range []string{"Finance, wallet, and portfolio governance", "/manax/api/finance/provider-execution-plan", "/manax/api/crypto/wallet-simulation", "/manax/api/crypto/portfolio-ledger-reconciliation"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Fatalf("governance page missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.UISurface + "\n"
	}
	for _, want := range []string{"/manax/api/finance/operation-drilldown", "/manax/api/crypto/portfolio-cashflows", "WalletConnect-style transaction simulation", "manax-shell-v103", "/manax/finance/governance"} {
		if !strings.Contains(serialized+serviceWorkerJS, want) {
			t.Fatalf("coverage or shell missing %q", want)
		}
	}
}

// TestLayer101PaymentPlanAPIRejectsManualReviewAsReady verifies the route returns a strict non-ready plan for default registry providers.
func TestLayer101PaymentPlanAPIRejectsManualReviewAsReady(t *testing.T) {
	handler := newLayer101TestHandler(t)
	api := httptest.NewRecorder()
	if !handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/manax/api/finance/provider-execution-plan?provider=stripe&operation_type=purchase&merchant_category=ecommerce&amount=10&currency=EUR", nil)) {
		t.Fatal("expected payment plan API route to be handled")
	}
	body := api.Body.String()
	if !strings.Contains(body, "provider_manual_review_required") || strings.Contains(body, "\"ready_for_adapter_handoff\":true") {
		t.Fatalf("unexpected payment plan API response: %s", body)
	}
}

// newLayer101TestHandler creates an unauthenticated UI handler with an isolated runtime log directory.
func newLayer101TestHandler(t *testing.T) Handler {
	t.Helper()
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(cfg, manager)
}
