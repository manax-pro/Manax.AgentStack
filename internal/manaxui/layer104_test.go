package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayer104CommunicationsRoutesAndCoverage(t *testing.T) {
	report := buildUICoverageReport(time.Now().UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/api/comms/gateways", "/manax/api/comms/dispatch", "/manax/api/comms/archive", "SMTP outbound mail", "Telegram MTProto bridge", "manax-shell-v104", "/manax/comms"} {
		if !strings.Contains(serviceWorkerJS, want) && !coverageContains(report, want) && !strings.Contains(communicationsTemplate, want) {
			t.Fatalf("missing layer104 route or shell marker %q", want)
		}
	}
}

func TestLayer104CommunicationsPageRenders(t *testing.T) {
	h := newLayer101TestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/manax/comms", nil)
	response := httptest.NewRecorder()
	h.serveCommunicationsPage(response, request)
	body := response.Body.String()
	for _, want := range []string{"E-mail and Telegram communication governance", "/manax/api/comms/dispatch", "MANAX_COMMS_LIVE_EXECUTION"} {
		if !strings.Contains(body, want) {
			t.Fatalf("communications page missing %q", want)
		}
	}
}
