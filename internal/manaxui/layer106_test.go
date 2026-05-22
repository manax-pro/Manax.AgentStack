package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayer106CoverageShellAndPage(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/api/live/fixture-gaps", "/manax/api/live/webhook-verify", "/manax/api/live/wallet-bridge", "/manax/api/comms/telegram-sidecar", "/manax/api/crypto/tax-profiles"} {
		if !coverageContains(report, want) {
			t.Fatalf("coverage missing %q", want)
		}
	}
	for _, want := range []string{"/manax/live/sidecars", "manax-shell-v106"} {
		if !strings.Contains(serviceWorkerJS+sidecarEvidenceTemplate, want) {
			t.Fatalf("shell/template missing %q", want)
		}
	}
}

func TestLayer106SidecarEvidencePageRenders(t *testing.T) {
	h := newLayer101TestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/manax/live/sidecars", nil)
	response := httptest.NewRecorder()
	h.serveSidecarEvidencePage(response, request)
	body := response.Body.String()
	for _, want := range []string{"Layer106 sidecars", "/manax/api/live/webhook-verify", "/manax/api/comms/telegram-sidecar", "/manax/api/crypto/tax-profiles"} {
		if !strings.Contains(body, want) {
			t.Fatalf("sidecar page missing %q", want)
		}
	}
}
