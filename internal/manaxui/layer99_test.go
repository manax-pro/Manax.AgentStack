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

func TestLayer99ReadinessRoutesAndShellMarkers(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.Enabled = false
	cfg.Runtime.LogDir = t.TempDir()
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(cfg, manager)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/crypto/readiness", nil)) {
		t.Fatal("expected trading readiness page route to be handled")
	}
	body := page.Body.String()
	for _, want := range []string{"Trading readiness wizard", "/manax/api/crypto/live-readiness", "/manax/api/crypto/pnl-cost-basis", "average-cost", "manax-shell-v99"} {
		if !strings.Contains(body+serviceWorkerJS, want) {
			t.Fatalf("readiness UI missing %q", want)
		}
	}
	api := httptest.NewRecorder()
	if !handler.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/manax/api/crypto/live-readiness?provider=garantex", nil)) {
		t.Fatal("expected live readiness API route to be handled")
	}
	if api.Code != http.StatusOK || !strings.Contains(api.Body.String(), "live_readiness") || !strings.Contains(api.Body.String(), "provider_policy_clearance") {
		t.Fatalf("unexpected live readiness API response: code=%d body=%s", api.Code, api.Body.String())
	}
}

func TestLayer99CoverageReportsReadinessAndCostBasis(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.UISurface + "\n"
	}
	for _, want := range []string{"Provider live-readiness wizard", "/manax/api/crypto/live-readiness", "FIFO/LIFO/average-cost", "/manax/api/crypto/pnl-cost-basis"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
