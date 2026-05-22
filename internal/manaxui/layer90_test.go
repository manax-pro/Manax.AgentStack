package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer90UICoverageReportIncludesRecentTradingAndCoverageSurfaces verifies the coverage matrix lists recent backend capabilities.
func TestLayer90UICoverageReportIncludesRecentTradingAndCoverageSurfaces(t *testing.T) {
	report := buildUICoverageReport(time.Date(2026, 5, 22, 0, 0, 0, 0, time.UTC))
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %+v", report)
	}
	if report.Summary["covered"] == 0 || report.Summary["partial"] == 0 {
		t.Fatalf("expected covered and partial statuses: %+v", report.Summary)
	}
	haystack := uiCoverageTemplate + serviceWorkerJS
	for _, want := range []string{"/manax/api/ui/coverage", "UI coverage matrix", "manax-shell-v95", "/manax/coverage"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing UI coverage marker %q", want)
		}
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.UISurface + " " + item.Status + "\n"
	}
	for _, want := range []string{"Decision-local quote-asset reservation", "auto-trading", "Provider metadata", "/manax/api/crypto/conformance"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
