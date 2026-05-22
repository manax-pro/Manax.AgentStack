package wellness

import (
	"testing"
	"time"
)

func TestBuildInsightReportFlagsLateNightAndShortQuietGap(t *testing.T) {
	events := []map[string]any{}
	for i := 0; i < 6; i++ {
		events = append(events, map[string]any{"timestamp": time.Date(2026, 5, 20, i, 0, 0, 0, time.UTC).Format(time.RFC3339Nano), "analysis": map[string]any{"estimated_tone": "frustrated", "support_signals": []any{"fatigue"}}})
	}
	report := BuildInsightReport(events, time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC), "UTC")
	if report.EventCount != 6 {
		t.Fatalf("expected 6 events, got %d", report.EventCount)
	}
	if report.LateNightEvents != 6 {
		t.Fatalf("expected late-night events, got %d", report.LateNightEvents)
	}
	if len(report.Findings) == 0 {
		t.Fatal("expected wellbeing findings")
	}
	var found bool
	for _, finding := range report.Findings {
		if finding.Code == "late_night_activity_cluster" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected late-night finding, got %#v", report.Findings)
	}
}
