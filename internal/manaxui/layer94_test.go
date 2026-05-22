package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer94MediaWorkerControlsAreExposed verifies the PWA shell exposes backend extractor worker controls and audit markers.
func TestLayer94MediaWorkerControlsAreExposed(t *testing.T) {
	haystack := mediaRAGTemplate + serviceWorkerJS + uiCoverageTemplate
	for _, want := range []string{"run_worker_once", "Run backend worker once", "MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER", "/manax/api/media/rag-approval", "Apply review", "manax-shell-v95"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected Layer 94 WebUI shell to contain %q", want)
		}
	}
}

// TestLayer94CoverageReportsBackendWorker verifies the coverage matrix tracks server-side extractor execution.
func TestLayer94CoverageReportsBackendWorker(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.Risk + "\n"
	}
	for _, want := range []string{"gated backend worker execution", "deployment-owned backend commands", "validated by JSON schema"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
