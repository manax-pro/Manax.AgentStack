package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
)

func TestLayer97ProviderSnapshotRoutesAndShellMarkers(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(cfg, manager)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/crypto/reconciliation", nil)) {
		t.Fatal("expected provider reconciliation page route to be handled")
	}
	body := page.Body.String()
	for _, want := range []string{"Provider balance/fill reconciliation pull", "/manax/api/crypto/provider-snapshots", "/manax/api/crypto/provider-snapshots/pull", "ProviderAccountSnapshot", "manax-shell-v97"} {
		if !strings.Contains(body+serviceWorkerJS, want) {
			t.Fatalf("provider reconciliation UI missing %q", want)
		}
	}
	api := httptest.NewRecorder()
	if !handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/manax/api/crypto/provider-snapshots", nil)) {
		t.Fatal("expected provider snapshot API route to be handled")
	}
	if api.Code != http.StatusOK || !strings.Contains(api.Body.String(), "provider_snapshots") || !strings.Contains(api.Body.String(), "worker_enable_env") {
		t.Fatalf("unexpected provider snapshot API response: code=%d body=%s", api.Code, api.Body.String())
	}
}

func TestLayer97CoverageReportsProviderSnapshotUI(t *testing.T) {
	report := buildUICoverageReport(layer97Now())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	found := false
	for _, item := range report.Items {
		if strings.Contains(item.APIRoute, "/manax/api/crypto/provider-snapshots") && item.Status == "covered" {
			found = true
		}
	}
	if !found {
		t.Fatalf("provider snapshot UI coverage missing: %+v", report)
	}
}
