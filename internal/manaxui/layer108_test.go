package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer108DeploymentPreflightRoutesAndShell verifies the new deployment preflight UI and API routes are exposed by the PWA shell.
func TestLayer108DeploymentPreflightRoutesAndShell(t *testing.T) {
	report := buildUICoverageReport(time.Unix(123, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/deployment", "/manax/api/deployment/readiness", "/manax/api/deployment/env-checklist", "manax-shell-v109"} {
		if !strings.Contains(serviceWorkerJS+deploymentPreflightTemplate, want) && !coverageContains(report, want) {
			t.Fatalf("missing layer108 UI marker %q", want)
		}
	}
}
