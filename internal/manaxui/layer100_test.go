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

// TestLayer100FinanceRoutesAndShellMarkers verifies the finance ledger page and APIs are reachable from the control plane.
func TestLayer100FinanceRoutesAndShellMarkers(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(cfg, manager)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/finance", nil)) {
		t.Fatal("expected finance page route to be handled")
	}
	body := page.Body.String()
	for _, want := range []string{"Financial operations ledger", "/manax/api/finance/payment-services", "/manax/api/finance/export", "payment.record"} {
		if !strings.Contains(body, want) {
			t.Fatalf("finance UI missing %q", want)
		}
	}
	api := httptest.NewRecorder()
	if !handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/manax/api/finance/payment-services", nil)) {
		t.Fatal("expected payment services API route to be handled")
	}
	if api.Code != http.StatusOK || !strings.Contains(api.Body.String(), "stripe") || !strings.Contains(api.Body.String(), "manual_review") {
		t.Fatalf("unexpected payment services response: code=%d body=%s", api.Code, api.Body.String())
	}
}

// TestLayer100CoverageReportsFinanceAndProbeSurfaces verifies UI coverage includes the new finance and probe surfaces.
func TestLayer100CoverageReportsFinanceAndProbeSurfaces(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Area + " " + item.Capability + " " + item.APIRoute + " " + item.UISurface + "\n"
	}
	for _, want := range []string{"/manax/api/finance/operations", "/manax/api/finance/export", "/manax/api/crypto/sandbox-probe", "/manax/api/crypto/readiness-wizard", "Provider-specific fill normalization"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v100") || !strings.Contains(serviceWorkerJS, "/manax/finance") {
		t.Fatalf("service worker missing layer100 finance shell markers")
	}
}
