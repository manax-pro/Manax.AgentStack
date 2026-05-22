package assistant

import (
	"sort"
	"strings"
	"time"
)

const (
	// dueSoonWindow is the horizon used to classify plan deadlines that require near-term attention.
	dueSoonWindow = 48 * time.Hour
	// staleActivePlanWindow is the inactivity interval after which an unfinished plan should be reviewed.
	staleActivePlanWindow = 14 * 24 * time.Hour
	// staleForecastWindow is the inactivity interval after which an unresolved forecast should be reviewed even without next_review_at.
	staleForecastWindow = 7 * 24 * time.Hour
)

// PlanInsight describes derived state for one plan without mutating the persisted workspace document.
type PlanInsight struct {
	// ID is the plan identifier that this derived record describes.
	ID string `json:"id"`
	// Overdue is true when due_at is in the past and the plan is not done.
	Overdue bool `json:"overdue"`
	// DueSoon is true when due_at falls inside the near-term review window and the plan is not done.
	DueSoon bool `json:"due_soon"`
	// Stale is true when an unfinished plan has not been updated within the configured stale-active window.
	Stale bool `json:"stale"`
	// AgeHours is the approximate age of the plan since creation.
	AgeHours int `json:"age_hours"`
	// HoursSinceUpdate is the approximate age of the most recent update.
	HoursSinceUpdate int `json:"hours_since_update"`
	// DueInHours is the signed number of hours until due_at; negative values mean overdue.
	DueInHours *int `json:"due_in_hours,omitempty"`
	// ReviewLabel is a compact UI label that explains the most important derived condition.
	ReviewLabel string `json:"review_label"`
}

// ForecastInsight describes derived explainability, review, and grounding state for one forecast.
type ForecastInsight struct {
	// ID is the forecast identifier that this derived record describes.
	ID string `json:"id"`
	// SourceCount is the number of non-empty sources attached to the forecast.
	SourceCount int `json:"source_count"`
	// SignalCount is the number of compact signal labels attached to the forecast.
	SignalCount int `json:"signal_count"`
	// HasRationale indicates whether the forecast has a non-empty rationale field.
	HasRationale bool `json:"has_rationale"`
	// HasProbability indicates whether a numeric event probability is present.
	HasProbability bool `json:"has_probability"`
	// EvidenceGrade summarizes grounding quality from sources, rationale, signals, and probability.
	EvidenceGrade string `json:"evidence_grade"`
	// ConfidenceBand maps confidence into low, medium, high, or very_high UI buckets.
	ConfidenceBand string `json:"confidence_band"`
	// ReviewDue is true when the forecast should be reviewed now.
	ReviewDue bool `json:"review_due"`
	// ReviewOverdue is true when next_review_at is explicitly in the past.
	ReviewOverdue bool `json:"review_overdue"`
	// ReviewInHours is the signed number of hours until next_review_at; negative values mean overdue.
	ReviewInHours *int `json:"review_in_hours,omitempty"`
	// ReviewLabel is a compact UI label that explains the forecast's review condition.
	ReviewLabel string `json:"review_label"`
}

// PlanSummary contains aggregate board counters and review totals for plan items.
type PlanSummary struct {
	// Total is the number of plan items in the workspace.
	Total int `json:"total"`
	// ByState counts plan items by backlog, staged, in_progress, and done.
	ByState map[string]int `json:"by_state"`
	// ByPriority counts non-empty priority labels.
	ByPriority map[string]int `json:"by_priority"`
	// Overdue counts unfinished items with a past due_at value.
	Overdue int `json:"overdue"`
	// DueSoon counts unfinished items due inside the near-term window.
	DueSoon int `json:"due_soon"`
	// Stale counts unfinished items that have not been updated recently.
	Stale int `json:"stale"`
}

// ForecastSummary contains aggregate registry counters for explicit forecast records.
type ForecastSummary struct {
	// Total is the number of forecast items in the workspace.
	Total int `json:"total"`
	// ByState counts forecasts by watching, active, resolved, and archived.
	ByState map[string]int `json:"by_state"`
	// ByEvidenceGrade counts forecasts by ungrounded, weak, moderate, and strong evidence buckets.
	ByEvidenceGrade map[string]int `json:"by_evidence_grade"`
	// ReviewDue counts forecasts that should be reviewed now.
	ReviewDue int `json:"review_due"`
	// ReviewOverdue counts forecasts whose explicit review timestamp is in the past.
	ReviewOverdue int `json:"review_overdue"`
	// WithoutSources counts forecasts that have no source records.
	WithoutSources int `json:"without_sources"`
	// WithoutRationale counts forecasts that have no rationale text.
	WithoutRationale int `json:"without_rationale"`
}

// WorkspaceInsights is a derived, non-persisted analysis document returned by assistant APIs.
type WorkspaceInsights struct {
	// GeneratedAt is the UTC time when the derived analysis was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Plans summarizes plan board health.
	Plans PlanSummary `json:"plans"`
	// Forecasts summarizes forecast registry health and grounding.
	Forecasts ForecastSummary `json:"forecasts"`
	// PlanInsights maps plan ID to derived plan state.
	PlanInsights map[string]PlanInsight `json:"plan_insights"`
	// ForecastInsights maps forecast ID to derived forecast state.
	ForecastInsights map[string]ForecastInsight `json:"forecast_insights"`
}

// BuildInsights computes non-persisted plan and forecast diagnostics for API and Web UI display.
func BuildInsights(workspace Workspace, now time.Time) WorkspaceInsights {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	workspace.ensure()
	insights := WorkspaceInsights{
		GeneratedAt:      now,
		Plans:            PlanSummary{ByState: make(map[string]int), ByPriority: make(map[string]int)},
		Forecasts:        ForecastSummary{ByState: make(map[string]int), ByEvidenceGrade: make(map[string]int)},
		PlanInsights:     make(map[string]PlanInsight, len(workspace.Plans)),
		ForecastInsights: make(map[string]ForecastInsight, len(workspace.Forecasts)),
	}

	for _, plan := range workspace.Plans {
		state := string(plan.State)
		if state == "" {
			state = string(PlanBacklog)
		}
		insights.Plans.Total++
		insights.Plans.ByState[state]++
		if priority := strings.TrimSpace(strings.ToLower(plan.Priority)); priority != "" {
			insights.Plans.ByPriority[priority]++
		}
		planInsight := buildPlanInsight(plan, now)
		insights.PlanInsights[plan.ID] = planInsight
		if planInsight.Overdue {
			insights.Plans.Overdue++
		}
		if planInsight.DueSoon {
			insights.Plans.DueSoon++
		}
		if planInsight.Stale {
			insights.Plans.Stale++
		}
	}

	for _, forecast := range workspace.Forecasts {
		state := string(forecast.State)
		if state == "" {
			state = string(ForecastWatching)
		}
		insights.Forecasts.Total++
		insights.Forecasts.ByState[state]++
		forecastInsight := buildForecastInsight(forecast, now)
		insights.ForecastInsights[forecast.ID] = forecastInsight
		insights.Forecasts.ByEvidenceGrade[forecastInsight.EvidenceGrade]++
		if forecastInsight.ReviewDue {
			insights.Forecasts.ReviewDue++
		}
		if forecastInsight.ReviewOverdue {
			insights.Forecasts.ReviewOverdue++
		}
		if forecastInsight.SourceCount == 0 {
			insights.Forecasts.WithoutSources++
		}
		if !forecastInsight.HasRationale {
			insights.Forecasts.WithoutRationale++
		}
	}

	ensureKnownBuckets(insights.Plans.ByState, []string{string(PlanBacklog), string(PlanStaged), string(PlanInProgress), string(PlanDone)})
	ensureKnownBuckets(insights.Forecasts.ByState, []string{string(ForecastWatching), string(ForecastActive), string(ForecastResolved), string(ForecastArchived)})
	ensureKnownBuckets(insights.Forecasts.ByEvidenceGrade, []string{"ungrounded", "weak", "moderate", "strong"})
	return insights
}

// buildPlanInsight computes one non-persisted plan diagnostic record.
func buildPlanInsight(plan PlanItem, now time.Time) PlanInsight {
	insight := PlanInsight{ID: plan.ID, ReviewLabel: "ok"}
	if !plan.CreatedAt.IsZero() {
		insight.AgeHours = int(now.Sub(plan.CreatedAt.UTC()).Hours())
	}
	if !plan.UpdatedAt.IsZero() {
		insight.HoursSinceUpdate = int(now.Sub(plan.UpdatedAt.UTC()).Hours())
	}
	unfinished := plan.State != PlanDone
	if plan.DueAt != nil && unfinished {
		dueIn := int(plan.DueAt.UTC().Sub(now).Hours())
		insight.DueInHours = &dueIn
		insight.Overdue = plan.DueAt.UTC().Before(now)
		insight.DueSoon = !insight.Overdue && plan.DueAt.UTC().Sub(now) <= dueSoonWindow
	}
	if unfinished && !plan.UpdatedAt.IsZero() && now.Sub(plan.UpdatedAt.UTC()) >= staleActivePlanWindow {
		insight.Stale = true
	}
	switch {
	case insight.Overdue:
		insight.ReviewLabel = "overdue"
	case insight.DueSoon:
		insight.ReviewLabel = "due_soon"
	case insight.Stale:
		insight.ReviewLabel = "stale"
	case plan.State == PlanDone:
		insight.ReviewLabel = "done"
	}
	return insight
}

// buildForecastInsight computes one non-persisted forecast diagnostic record.
func buildForecastInsight(forecast ForecastItem, now time.Time) ForecastInsight {
	insight := ForecastInsight{
		ID:             forecast.ID,
		SourceCount:    len(nonEmptySources(forecast.Sources)),
		SignalCount:    len(forecast.Signals),
		HasRationale:   strings.TrimSpace(forecast.Rationale) != "",
		HasProbability: forecast.Probability != nil,
		ConfidenceBand: confidenceBand(forecast.Confidence),
		ReviewLabel:    "ok",
	}
	insight.EvidenceGrade = evidenceGrade(insight.SourceCount, insight.SignalCount, insight.HasRationale, insight.HasProbability)
	unresolved := forecast.State != ForecastResolved && forecast.State != ForecastArchived
	if forecast.NextReviewAt != nil && unresolved {
		reviewIn := int(forecast.NextReviewAt.UTC().Sub(now).Hours())
		insight.ReviewInHours = &reviewIn
		insight.ReviewOverdue = forecast.NextReviewAt.UTC().Before(now)
		insight.ReviewDue = insight.ReviewOverdue
	} else if unresolved && !forecast.UpdatedAt.IsZero() && now.Sub(forecast.UpdatedAt.UTC()) >= staleForecastWindow {
		insight.ReviewDue = true
	}
	switch {
	case insight.ReviewOverdue:
		insight.ReviewLabel = "review_overdue"
	case insight.ReviewDue:
		insight.ReviewLabel = "review_due"
	case insight.EvidenceGrade == "ungrounded":
		insight.ReviewLabel = "needs_sources"
	case !insight.HasRationale:
		insight.ReviewLabel = "needs_rationale"
	case forecast.State == ForecastResolved:
		insight.ReviewLabel = "resolved"
	case forecast.State == ForecastArchived:
		insight.ReviewLabel = "archived"
	}
	return insight
}

// evidenceGrade maps forecast fields into a deliberately simple grounding grade for UI triage.
func evidenceGrade(sourceCount int, signalCount int, hasRationale bool, hasProbability bool) string {
	score := 0
	if sourceCount > 0 {
		score++
	}
	if sourceCount >= 2 {
		score++
	}
	if signalCount > 0 {
		score++
	}
	if hasRationale {
		score++
	}
	if hasProbability {
		score++
	}
	switch {
	case score >= 5:
		return "strong"
	case score >= 3:
		return "moderate"
	case score >= 1:
		return "weak"
	default:
		return "ungrounded"
	}
}

// confidenceBand converts a numeric confidence value into a stable UI bucket.
func confidenceBand(value float64) string {
	switch {
	case value >= 0.85:
		return "very_high"
	case value >= 0.65:
		return "high"
	case value >= 0.35:
		return "medium"
	default:
		return "low"
	}
}

// nonEmptySources returns normalized source records that contain at least one meaningful field.
func nonEmptySources(sources []Source) []Source {
	result := make([]Source, 0, len(sources))
	for _, source := range sources {
		if strings.TrimSpace(source.Label) != "" || strings.TrimSpace(source.URL) != "" || strings.TrimSpace(source.Note) != "" {
			result = append(result, source)
		}
	}
	return result
}

// ensureKnownBuckets inserts zero-valued buckets so UI code can render stable cards without defensive branching.
func ensureKnownBuckets(counts map[string]int, buckets []string) {
	sort.Strings(buckets)
	for _, bucket := range buckets {
		if _, ok := counts[bucket]; !ok {
			counts[bucket] = 0
		}
	}
}
