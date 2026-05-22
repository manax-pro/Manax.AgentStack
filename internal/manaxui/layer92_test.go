package manaxui

import (
	"strings"
	"testing"
	"time"
)

func TestLayer92MediaRoutesAreRepresentedInPWAShell(t *testing.T) {
	haystack := dashboardTemplate + mediaTemplate + uiCoverageTemplate + serviceWorkerJS + appJS
	for _, want := range []string{"/manax/media", "/manax/api/media/assets", "/manax/api/media/settings", "/manax/api/media/voice-readiness", "manax-shell-v95", "speechSynthesis", "loudest_average_speech_stem"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected Layer 92 WebUI shell to contain %q", want)
		}
	}
}

func TestLayer92CoverageReportsMediaVoiceLayer(t *testing.T) {
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	foundUpload := false
	foundVoice := false
	for _, item := range report.Items {
		if item.APIRoute == "/manax/api/media/assets" && item.Status == "covered" {
			foundUpload = true
		}
		if strings.Contains(item.APIRoute, "/manax/api/media/voice-readiness") && item.Status == "covered" {
			foundVoice = true
		}
	}
	if !foundUpload || !foundVoice {
		t.Fatalf("media coverage rows missing: upload=%v voice=%v", foundUpload, foundVoice)
	}
}
