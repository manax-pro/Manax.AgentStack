package manaxui

import (
	"strings"
	"testing"
	"time"
)

// TestLayer96MediaRAGAdvancedControlsAreExposed verifies the advanced fixture and embedding controls are present in the no-build shell.
func TestLayer96MediaRAGAdvancedControlsAreExposed(t *testing.T) {
	haystack := mediaRAGTemplate + serviceWorkerJS
	for _, want := range []string{"/manax/api/media/audio-fixtures", "/manax/api/media/document-fixtures", "/manax/api/media/rag-embeddings", "Validate audio golden fixtures", "Build dense embeddings", "manax-shell-v96"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("media RAG template missing %q", want)
		}
	}
}

// TestLayer96CoverageReportsAdvancedMediaGates verifies coverage tracks audio, document, and embedding surfaces.
func TestLayer96CoverageReportsAdvancedMediaGates(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	serialized := ""
	for _, item := range report.Items {
		serialized += item.Capability + " " + item.APIRoute + " " + item.UISurface + "\n"
	}
	for _, want := range []string{"/manax/api/media/audio-fixtures", "/manax/api/media/document-fixtures", "/manax/api/media/rag-embeddings", "loudest-stem", "dense embedding"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("coverage report missing %q: %s", want, serialized)
		}
	}
}
