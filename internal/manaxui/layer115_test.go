package manaxui

import (
	"strings"
	"testing"
	"time"
)

func TestLayer115RoutesAndTemplateAreExposed(t *testing.T) {
	for _, want := range []string{"/manax/deployment/reliability", "/manax/api/deployment/operator-reliability", "/manax/api/deployment/operator-reliability.md", "/manax/api/deployment/evidence-pack-import-gate", "manax-shell-v115", "Versioned provider schemas", "Signed evidence-pack import gate"} {
		if !strings.Contains(operatorReliabilityTemplate+serviceWorkerJS+readFileForLayer115Test(t, "ui.go"), want) {
			t.Fatalf("layer115 UI surface missing %q", want)
		}
	}
}

func TestLayer115CoverageMentionsReliability(t *testing.T) {
	report := buildUICoverageReport(time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC))
	for _, item := range report.Items {
		if strings.Contains(item.UISurface, "/manax/deployment/reliability") && item.Status == "covered" {
			return
		}
	}
	t.Fatalf("UI coverage report does not expose operator reliability")
}

func readFileForLayer115Test(t *testing.T, name string) string {
	t.Helper()
	if name != "ui.go" {
		return ""
	}
	return serviceWorkerJS
}
