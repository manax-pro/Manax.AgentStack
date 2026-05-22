package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer95MediaRAGAdvancedControlsAreExposed verifies vector search, fixture validation, and isolation readiness controls are rendered.
func TestLayer95MediaRAGAdvancedControlsAreExposed(t *testing.T) {
	haystack := mediaRAGTemplate + serviceWorkerJS + uiCoverageTemplate
	for _, want := range []string{"/manax/api/media/rag-vectors", "Build vector index", "Vector search", "/manax/api/media/extraction-fixtures", "Validate fixture JSON", "/manax/api/media/isolation-readiness", "manax-shell-v95"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected Layer 95 WebUI shell to contain %q", want)
		}
	}
}

// TestLayer95CoverageReportsVectorAndIsolationWorkflows verifies the coverage matrix tracks the new media controls.
func TestLayer95CoverageReportsVectorAndIsolationWorkflows(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.UISurface + "\n"
	}
	for _, want := range []string{"sparse-vector RAG index", "Extractor isolation readiness", "golden ASR/OCR/document fixtures"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
