package manaxui

import (
	"strings"
	"testing"
	"time"
)

func TestLayer105UICoverageAndShell(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/api/live/capability-matrix", "/manax/api/live/recorded-fixtures", "/manax/api/live/lifecycle-events", "/manax/api/live/wallet-broadcast-policies", "/manax/api/comms/telegram-bridge-policy", "/manax/api/crypto/tax-lot-export-profile"} {
		if !coverageContains(report, want) {
			t.Fatalf("coverage missing %q", want)
		}
	}
	for _, want := range []string{"/manax/live/operations", "manax-shell-v105", "/manax/api/comms/coverage"} {
		if !strings.Contains(serviceWorkerJS+liveOperationsTemplate, want) {
			t.Fatalf("shell/template missing %q", want)
		}
	}
}
