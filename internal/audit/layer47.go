package audit

import (
	"encoding/json"
	"sort"
	"time"
)

// RankedSignal stores one aggregate profile label and its count.
type RankedSignal struct {
	// Signal is the stable analyzer label.
	Signal string `json:"signal"`
	// Count is the number of observations that emitted the label.
	Count int `json:"count"`
}

// ProfileActionRecommendation describes one safe operator-facing adjustment derived from aggregate interaction history.
type ProfileActionRecommendation struct {
	// Area is the UI or assistant behavior area affected by the recommendation.
	Area string `json:"area"`
	// Recommendation is the concrete behavior adjustment to apply.
	Recommendation string `json:"recommendation"`
	// Evidence contains signal labels that justify the recommendation.
	Evidence []RankedSignal `json:"evidence,omitempty"`
}

// ProfileInsightReport summarizes durable interaction-memory signals in a UI-ready form.
type ProfileInsightReport struct {
	// GeneratedAt is the UTC time when the report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalObservations is copied from the profile to show sample size.
	TotalObservations int `json:"total_observations"`
	// CurrentTone is the latest coarse non-diagnostic tone label.
	CurrentTone string `json:"current_tone,omitempty"`
	// TopTopics contains the most frequent broad topic labels.
	TopTopics []RankedSignal `json:"top_topics,omitempty"`
	// TopIntents contains the most frequent task-form labels.
	TopIntents []RankedSignal `json:"top_intents,omitempty"`
	// TopSkills contains the most frequent explicit professional-skill labels.
	TopSkills []RankedSignal `json:"top_skills,omitempty"`
	// TopPlanningSignals contains the most frequent planning and delivery labels.
	TopPlanningSignals []RankedSignal `json:"top_planning_signals,omitempty"`
	// TopSupportSignals contains the most frequent assistance-friction labels.
	TopSupportSignals []RankedSignal `json:"top_support_signals,omitempty"`
	// Recommendations contains conservative UI and assistant-operation recommendations.
	Recommendations []ProfileActionRecommendation `json:"recommendations,omitempty"`
	// Caveat preserves the interpretation boundary from the durable profile.
	Caveat string `json:"caveat"`
}

// DecodeInteractionProfile parses a durable profile JSON document and initializes missing maps for older snapshots.
func DecodeInteractionProfile(data []byte) (InteractionProfile, error) {
	profile := newInteractionProfile()
	if len(data) == 0 {
		return profile, nil
	}
	if err := json.Unmarshal(data, &profile); err != nil {
		return InteractionProfile{}, err
	}
	profile.ensureMaps()
	if profile.Caveat == "" {
		profile.Caveat = profileCaveat
	}
	return profile, nil
}

// BuildProfileInsightReport converts aggregate profile counters into a compact explainable UI report.
func BuildProfileInsightReport(profile InteractionProfile) ProfileInsightReport {
	profile.ensureMaps()
	report := ProfileInsightReport{
		GeneratedAt:        time.Now().UTC(),
		TotalObservations:  profile.TotalObservations,
		CurrentTone:        profile.CurrentState.EstimatedTone,
		TopTopics:          rankSignals(profile.TopicCounts, 8),
		TopIntents:         rankSignals(profile.InteractionIntentCounts, 8),
		TopSkills:          rankSignals(profile.ProfessionalSkillCounts, 8),
		TopPlanningSignals: rankSignals(profile.PlanningSignalCounts, 8),
		TopSupportSignals:  rankSignals(profile.SupportSignalCounts, 8),
		Caveat:             profile.Caveat,
	}
	report.Recommendations = buildProfileRecommendations(report)
	return report
}

// rankSignals returns the most frequent labels with deterministic tie-breaking.
func rankSignals(values map[string]int, limit int) []RankedSignal {
	items := make([]RankedSignal, 0, len(values))
	for signal, count := range values {
		if signal != "" && count > 0 {
			items = append(items, RankedSignal{Signal: signal, Count: count})
		}
	}
	sort.SliceStable(items, func(left int, right int) bool {
		if items[left].Count != items[right].Count {
			return items[left].Count > items[right].Count
		}
		return items[left].Signal < items[right].Signal
	})
	if limit > 0 && len(items) > limit {
		return items[:limit]
	}
	return items
}

// buildProfileRecommendations emits only conservative assistance recommendations from explicit aggregate signals.
func buildProfileRecommendations(report ProfileInsightReport) []ProfileActionRecommendation {
	recommendations := make([]ProfileActionRecommendation, 0, 4)
	if hasRankedSignal(report.TopSupportSignals, "frustration_or_failure_friction") {
		recommendations = append(recommendations, ProfileActionRecommendation{Area: "debugging", Recommendation: "prioritize causal diagnosis, regression isolation, and direct reproduction steps", Evidence: matchingSignals(report.TopSupportSignals, "frustration_or_failure_friction")})
	}
	if hasRankedSignal(report.TopIntents, "artifact_packaging") {
		recommendations = append(recommendations, ProfileActionRecommendation{Area: "delivery", Recommendation: "include downloadable consolidated artifacts and a separate patchset when code changes are produced", Evidence: matchingSignals(report.TopIntents, "artifact_packaging")})
	}
	if hasRankedSignal(report.TopPlanningSignals, "risk_management") {
		recommendations = append(recommendations, ProfileActionRecommendation{Area: "change_control", Recommendation: "present benefit/risk assessment before implementation and keep rollback-friendly diffs", Evidence: matchingSignals(report.TopPlanningSignals, "risk_management")})
	}
	if hasRankedSignal(report.TopSkills, "ui_ux_product_design") {
		recommendations = append(recommendations, ProfileActionRecommendation{Area: "web_ui", Recommendation: "prefer dense dashboards with filters, summaries, and raw JSON drill-down rather than single long lists", Evidence: matchingSignals(report.TopSkills, "ui_ux_product_design")})
	}
	return recommendations
}

// hasRankedSignal reports whether a ranked list contains the requested label.
func hasRankedSignal(items []RankedSignal, signal string) bool {
	for _, item := range items {
		if item.Signal == signal {
			return true
		}
	}
	return false
}

// matchingSignals returns one or more evidence items from a ranked list.
func matchingSignals(items []RankedSignal, signals ...string) []RankedSignal {
	wanted := make(map[string]struct{}, len(signals))
	for _, signal := range signals {
		wanted[signal] = struct{}{}
	}
	result := make([]RankedSignal, 0, len(signals))
	for _, item := range items {
		if _, ok := wanted[item.Signal]; ok {
			result = append(result, item)
		}
	}
	return result
}
