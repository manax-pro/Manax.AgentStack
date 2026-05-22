package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer93MediaRAGSurfacesAreExposed verifies the extraction and RAG workflow is represented in the no-build shell.
func TestLayer93MediaRAGSurfacesAreExposed(t *testing.T) {
	haystack := mediaTemplate + mediaRAGTemplate + serviceWorkerJS
	for _, want := range []string{"/manax/media/rag", "/manax/api/media/extraction-jobs", "/manax/api/media/rag-index", "/manax/api/media/rag-search", "MediaRecorder", "manax-shell-v95"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected Layer 93 WebUI shell to contain %q", want)
		}
	}
}

// TestLayer93CoverageReportsExtractionAndRAG verifies the coverage matrix no longer hides the media extraction workflow.
func TestLayer93CoverageReportsExtractionAndRAG(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.Status + "\n"
	}
	for _, want := range []string{"Extractor job queue", "/manax/api/media/extraction-jobs", "Local RAG indexer", "/manax/api/media/rag-search"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
