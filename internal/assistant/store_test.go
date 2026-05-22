package assistant

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestStoreUpsertsPlansAndForecasts verifies that assistant workspace writes are private, reloadable, and schema-valid.
func TestStoreUpsertsPlansAndForecasts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assistant-workspace.json")
	store, err := NewStore(path, 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	plan, err := store.UpsertPlan(PlanItem{Title: "Write deployment note", State: PlanStaged, Tags: []string{"Docs", "docs"}})
	if err != nil {
		t.Fatalf("UpsertPlan failed: %v", err)
	}
	if plan.ID == "" || plan.State != PlanStaged || len(plan.Tags) != 1 {
		t.Fatalf("unexpected plan normalization: %+v", plan)
	}
	forecast, err := store.UpsertForecast(ForecastItem{Topic: "Gemini release timing", State: ForecastActive, Confidence: 0.7, Signals: []string{"Release Cycle"}, Sources: []Source{{Label: "vendor notes"}}})
	if err != nil {
		t.Fatalf("UpsertForecast failed: %v", err)
	}
	if forecast.ID == "" || forecast.Confidence != 0.7 {
		t.Fatalf("unexpected forecast normalization: %+v", forecast)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("workspace file must be private, got %04o", info.Mode().Perm())
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Plans) != 1 || len(snapshot.Forecasts) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
}

// TestStoreCreatesPrivateWorkspaceDirectory verifies that the assistant workspace parent directory is not group-readable.
func TestStoreCreatesPrivateWorkspaceDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "assistant-workspace.json")
	if _, err := NewStore(path, 10); err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatalf("stat workspace directory failed: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Fatalf("workspace directory must be private, got %04o", mode)
	}
}

// TestBuildInsightsClassifiesPlansAndForecasts verifies explainable non-persisted assistant diagnostics.
func TestBuildInsightsClassifiesPlansAndForecasts(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	dueAt := now.Add(-time.Hour)
	reviewAt := now.Add(-2 * time.Hour)
	probability := 0.62
	workspace := Workspace{
		Version: 1,
		Plans: []PlanItem{
			{ID: "plan-overdue", Title: "Overdue task", State: PlanInProgress, CreatedAt: now.Add(-72 * time.Hour), UpdatedAt: now.Add(-360 * time.Hour), DueAt: &dueAt, Priority: "High"},
			{ID: "plan-done", Title: "Done task", State: PlanDone, CreatedAt: now.Add(-24 * time.Hour), UpdatedAt: now.Add(-time.Hour)},
		},
		Forecasts: []ForecastItem{
			{ID: "forecast-strong", Topic: "Fuel risk", State: ForecastActive, Confidence: 0.83, Probability: &probability, Rationale: "Two independent signals align.", Signals: []string{"trend"}, Sources: []Source{{Label: "source-a"}, {Label: "source-b"}}, NextReviewAt: &reviewAt},
			{ID: "forecast-weak", Topic: "Technology release", State: ForecastWatching, Confidence: 0.25},
		},
	}
	insights := BuildInsights(workspace, now)
	if insights.Plans.Total != 2 || insights.Plans.Overdue != 1 || insights.Plans.Stale != 1 || insights.Plans.ByState[string(PlanDone)] != 1 {
		t.Fatalf("unexpected plan summary: %#v", insights.Plans)
	}
	if got := insights.PlanInsights["plan-overdue"].ReviewLabel; got != "overdue" {
		t.Fatalf("unexpected overdue plan label: %s", got)
	}
	if insights.Forecasts.Total != 2 || insights.Forecasts.ReviewOverdue != 1 || insights.Forecasts.WithoutSources != 1 || insights.Forecasts.WithoutRationale != 1 {
		t.Fatalf("unexpected forecast summary: %#v", insights.Forecasts)
	}
	if got := insights.ForecastInsights["forecast-strong"].EvidenceGrade; got != "strong" {
		t.Fatalf("unexpected strong forecast evidence grade: %s", got)
	}
	if got := insights.ForecastInsights["forecast-weak"].ReviewLabel; got != "needs_sources" {
		t.Fatalf("unexpected weak forecast review label: %s", got)
	}
}
