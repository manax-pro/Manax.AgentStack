package manaxui

import (
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

// LogForensicsIssue summarizes one actionable pattern found in a filtered audit-log slice.
type LogForensicsIssue struct {
	// Severity is info, warn, or error for the detected pattern.
	Severity string `json:"severity"`
	// Code is the stable issue identifier used by tests and UI filters.
	Code string `json:"code"`
	// Count is the number of events contributing to the issue.
	Count int `json:"count"`
	// Explanation describes why the pattern matters operationally.
	Explanation string `json:"explanation"`
	// SuggestedFilter is a ready-to-use log filter query fragment for the Web UI.
	SuggestedFilter string `json:"suggested_filter,omitempty"`
}

// LogForensicsReport contains higher-level diagnostics over already filtered local JSONL audit events.
type LogForensicsReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// EventCount is the number of input events considered.
	EventCount int `json:"event_count"`
	// Issues contains actionable observations ordered by severity and frequency.
	Issues []LogForensicsIssue `json:"issues,omitempty"`
	// Explanation states the interpretation boundary for this local log analysis.
	Explanation string `json:"explanation"`
}

// SummarizeLogForensics derives actionable anomalies from the same filtered event set shown in the Logs UI.
func SummarizeLogForensics(events []map[string]any) LogForensicsReport {
	report := LogForensicsReport{GeneratedAt: time.Now().UTC(), EventCount: len(events), Explanation: "Forensics are deterministic counts over the currently loaded local audit events; absence of an issue is not proof that no failure occurred outside the retained log window."}
	if len(events) == 0 {
		return report
	}
	bySeverity := map[string]int{}
	byRoute := map[string]int{}
	byType := map[string]int{}
	for _, event := range events {
		severity := normalizedLogField(event, "severity", "info")
		bySeverity[severity]++
		byRoute[normalizedLogField(event, "route_group", routeGroupFromEvent(event))]++
		byType[normalizedLogField(event, "event_type", normalizedLogField(event, "type", "unknown"))]++
	}
	if bySeverity["error"] > 0 {
		report.Issues = append(report.Issues, LogForensicsIssue{Severity: "error", Code: "errors_present", Count: bySeverity["error"], Explanation: "At least one retained event is marked as an error and should be inspected before treating the system as healthy.", SuggestedFilter: "severity=error"})
	}
	if bySeverity["warn"]+bySeverity["warning"] > bySeverity["info"] && len(events) >= 5 {
		report.Issues = append(report.Issues, LogForensicsIssue{Severity: "warn", Code: "warning_dominant_window", Count: bySeverity["warn"] + bySeverity["warning"], Explanation: "Warnings dominate the loaded window; this often means the UI is repeatedly hitting a degraded path.", SuggestedFilter: "severity=warn"})
	}
	for route, count := range byRoute {
		if route != "unknown" && count >= 10 && count*2 >= len(events) {
			report.Issues = append(report.Issues, LogForensicsIssue{Severity: "info", Code: "route_hotspot", Count: count, Explanation: "Most retained events belong to one route group: " + route + ". Filter by that group before inspecting individual failures.", SuggestedFilter: "route_group=" + route})
		}
	}
	for eventType, count := range byType {
		if eventType != "unknown" && count >= 10 && count*3 >= len(events)*2 {
			report.Issues = append(report.Issues, LogForensicsIssue{Severity: "info", Code: "event_type_hotspot", Count: count, Explanation: "One event type dominates the retained window: " + eventType + ". This may be expected polling or an accidental retry loop.", SuggestedFilter: "type=" + eventType})
		}
	}
	sort.SliceStable(report.Issues, func(left int, right int) bool {
		if severityRank(report.Issues[left].Severity) != severityRank(report.Issues[right].Severity) {
			return severityRank(report.Issues[left].Severity) > severityRank(report.Issues[right].Severity)
		}
		if report.Issues[left].Count != report.Issues[right].Count {
			return report.Issues[left].Count > report.Issues[right].Count
		}
		return report.Issues[left].Code < report.Issues[right].Code
	})
	return report
}

// servePeopleDossierReadinessAPI returns action-level safety gates for records in the ontology dossier.
func (h Handler) servePeopleDossierReadinessAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	query := people.EntityDossierQuery{Kind: strings.TrimSpace(request.URL.Query().Get("kind")), Status: strings.TrimSpace(request.URL.Query().Get("status")), Search: strings.TrimSpace(request.URL.Query().Get("q")), IncludeSensitive: parseBoolQuery(request.URL.Query().Get("include_sensitive"))}
	if rawLimit := strings.TrimSpace(request.URL.Query().Get("limit")); rawLimit != "" {
		limit, err := strconv.Atoi(rawLimit)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_limit"})
			return
		}
		query.Limit = limit
	}
	switch request.Method {
	case http.MethodGet:
	case http.MethodPost:
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&query); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_dossier_readiness_query_json"})
			return
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := people.BuildEntityReadinessReport(workspace, query)
	h.emit(request, "people_entity_readiness", http.StatusOK, "records="+strconv.Itoa(report.ReturnedRecords)+" ready_actions="+strconv.Itoa(report.ReadyActions))
	writeJSON(writer, http.StatusOK, map[string]any{"readiness": report})
}

// serveKnowledgeGuidedSearchAPI converts no-code search text into a graph query plan and immediate result.
func (h Handler) serveKnowledgeGuidedSearchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	input := strings.TrimSpace(request.URL.Query().Get("q"))
	limit := 60
	if raw := request.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	if request.Method == http.MethodPost {
		var body struct {
			Text  string `json:"text"`
			Limit int    `json:"limit"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_guided_graph_search_json"})
			return
		}
		input = body.Text
		if body.Limit > 0 {
			limit = body.Limit
		}
	}
	plan, err := h.graphStore.GuidedSearch(input, limit)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_guided_search", http.StatusOK, "nodes="+strconv.Itoa(len(plan.PrimaryResult.Nodes))+" edges="+strconv.Itoa(len(plan.PrimaryResult.Edges)))
	writeJSON(writer, http.StatusOK, map[string]any{"guided_search": plan})
}

// ProfileInsightSignal stores one aggregate interaction-profile label and its observation count.
type ProfileInsightSignal struct {
	// Signal is the stable analyzer label stored in the durable profile file.
	Signal string `json:"signal"`
	// Count is the number of observations that emitted the label.
	Count int `json:"count"`
}

// ProfileInsightRecommendation describes one conservative UI or assistant-operation adjustment.
type ProfileInsightRecommendation struct {
	// Area is the affected product or assistant-operation area.
	Area string `json:"area"`
	// Recommendation is the concrete action that can improve future interaction quality.
	Recommendation string `json:"recommendation"`
	// Evidence contains aggregate profile labels that justify the recommendation.
	Evidence []ProfileInsightSignal `json:"evidence,omitempty"`
}

// ProfileInsightReport summarizes the durable interaction profile without exposing retained message text.
type ProfileInsightReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalObservations is the profile sample size used for the report.
	TotalObservations int `json:"total_observations"`
	// CurrentTone is the latest coarse non-diagnostic tone label.
	CurrentTone string `json:"current_tone,omitempty"`
	// TopTopics contains the highest-count broad topic labels.
	TopTopics []ProfileInsightSignal `json:"top_topics,omitempty"`
	// TopIntents contains the highest-count task-form labels.
	TopIntents []ProfileInsightSignal `json:"top_intents,omitempty"`
	// TopSkills contains the highest-count explicit professional-skill labels.
	TopSkills []ProfileInsightSignal `json:"top_skills,omitempty"`
	// TopPlanningSignals contains the highest-count planning and delivery labels.
	TopPlanningSignals []ProfileInsightSignal `json:"top_planning_signals,omitempty"`
	// TopSupportSignals contains the highest-count assistance-friction labels.
	TopSupportSignals []ProfileInsightSignal `json:"top_support_signals,omitempty"`
	// Recommendations contains conservative changes derived only from aggregate labels.
	Recommendations []ProfileInsightRecommendation `json:"recommendations,omitempty"`
	// Caveat explains the interpretation boundary for this heuristic report.
	Caveat string `json:"caveat"`
}

// serveProfileInsightsAPI returns a compact interaction-profile summary designed for the Web UI.
func (h Handler) serveProfileInsightsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := os.ReadFile(h.cfg.InteractionMemory.ProfileFile)
	if os.IsNotExist(err) {
		writeJSON(writer, http.StatusOK, map[string]any{"profile_insights": nil, "source": h.cfg.InteractionMemory.ProfileFile})
		return
	}
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report, err := buildProfileInsightReport(data)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "profile_insights", http.StatusOK, "observations="+strconv.Itoa(report.TotalObservations))
	writeJSON(writer, http.StatusOK, map[string]any{"profile_insights": report, "source": h.cfg.InteractionMemory.ProfileFile})
}

// buildProfileInsightReport parses the redacted profile JSON into aggregate UI counters without importing the audit package.
func buildProfileInsightReport(data []byte) (ProfileInsightReport, error) {
	var raw map[string]any
	if len(data) > 0 {
		if err := json.Unmarshal(data, &raw); err != nil {
			return ProfileInsightReport{}, err
		}
	}
	report := ProfileInsightReport{
		GeneratedAt:        time.Now().UTC(),
		TotalObservations:  intFromProfile(raw, "total_observations"),
		CurrentTone:        currentToneFromProfile(raw),
		TopTopics:          rankedProfileSignals(mapFromProfile(raw, "topic_counts"), 8),
		TopIntents:         rankedProfileSignals(mapFromProfile(raw, "interaction_intent_counts"), 8),
		TopSkills:          rankedProfileSignals(mapFromProfile(raw, "professional_skill_counts"), 8),
		TopPlanningSignals: rankedProfileSignals(mapFromProfile(raw, "planning_signal_counts"), 8),
		TopSupportSignals:  rankedProfileSignals(mapFromProfile(raw, "support_signal_counts"), 8),
		Caveat:             stringFromProfile(raw, "caveat"),
	}
	if report.Caveat == "" {
		report.Caveat = "Profile insights are deterministic aggregates over retained local interaction labels; they are not psychological or medical conclusions."
	}
	report.Recommendations = profileInsightRecommendations(report)
	return report, nil
}

// mapFromProfile extracts one string-to-count map from an arbitrary decoded JSON profile.
func mapFromProfile(raw map[string]any, key string) map[string]int {
	out := map[string]int{}
	values, _ := raw[key].(map[string]any)
	for k, v := range values {
		if n := profileIntFromAny(v); n > 0 {
			out[k] = n
		}
	}
	return out
}

// intFromProfile extracts one integer field from an arbitrary decoded JSON profile.
func intFromProfile(raw map[string]any, key string) int {
	return profileIntFromAny(raw[key])
}

// profileIntFromAny converts decoded JSON numbers into non-negative integer counters.
func profileIntFromAny(value any) int {
	switch typed := value.(type) {
	case float64:
		if typed > 0 {
			return int(typed)
		}
	case int:
		if typed > 0 {
			return typed
		}
	}
	return 0
}

// stringFromProfile extracts one string field from an arbitrary decoded JSON profile.
func stringFromProfile(raw map[string]any, key string) string {
	value, _ := raw[key].(string)
	return strings.TrimSpace(value)
}

// currentToneFromProfile extracts current_state.estimated_tone from an arbitrary decoded JSON profile.
func currentToneFromProfile(raw map[string]any) string {
	state, _ := raw["current_state"].(map[string]any)
	value, _ := state["estimated_tone"].(string)
	return strings.TrimSpace(value)
}

// rankedProfileSignals returns the strongest profile labels with deterministic tie-breaking.
func rankedProfileSignals(values map[string]int, limit int) []ProfileInsightSignal {
	items := make([]ProfileInsightSignal, 0, len(values))
	for signal, count := range values {
		if signal != "" && count > 0 {
			items = append(items, ProfileInsightSignal{Signal: signal, Count: count})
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

// profileInsightRecommendations emits only conservative operational recommendations from aggregate labels.
func profileInsightRecommendations(report ProfileInsightReport) []ProfileInsightRecommendation {
	recommendations := make([]ProfileInsightRecommendation, 0, 4)
	if profileSignalPresent(report.TopSupportSignals, "frustration_or_failure_friction") {
		recommendations = append(recommendations, ProfileInsightRecommendation{Area: "debugging", Recommendation: "prioritize causal diagnosis, regression isolation, and direct reproduction steps", Evidence: filterProfileSignals(report.TopSupportSignals, "frustration_or_failure_friction")})
	}
	if profileSignalPresent(report.TopIntents, "artifact_packaging") {
		recommendations = append(recommendations, ProfileInsightRecommendation{Area: "delivery", Recommendation: "include downloadable consolidated artifacts and a separate patchset when code changes are produced", Evidence: filterProfileSignals(report.TopIntents, "artifact_packaging")})
	}
	if profileSignalPresent(report.TopPlanningSignals, "risk_management") {
		recommendations = append(recommendations, ProfileInsightRecommendation{Area: "change_control", Recommendation: "present benefit/risk assessment before implementation and keep rollback-friendly diffs", Evidence: filterProfileSignals(report.TopPlanningSignals, "risk_management")})
	}
	if profileSignalPresent(report.TopSkills, "ui_ux_product_design") {
		recommendations = append(recommendations, ProfileInsightRecommendation{Area: "web_ui", Recommendation: "prefer dense dashboards with filters, summaries, and raw JSON drill-down rather than single long lists", Evidence: filterProfileSignals(report.TopSkills, "ui_ux_product_design")})
	}
	return recommendations
}

// profileSignalPresent reports whether a ranked profile signal list contains the requested label.
func profileSignalPresent(items []ProfileInsightSignal, signal string) bool {
	for _, item := range items {
		if item.Signal == signal {
			return true
		}
	}
	return false
}

// filterProfileSignals returns matching evidence labels from a ranked profile signal list.
func filterProfileSignals(items []ProfileInsightSignal, signals ...string) []ProfileInsightSignal {
	wanted := make(map[string]struct{}, len(signals))
	for _, signal := range signals {
		wanted[signal] = struct{}{}
	}
	filtered := make([]ProfileInsightSignal, 0, len(signals))
	for _, item := range items {
		if _, ok := wanted[item.Signal]; ok {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// severityRank orders log-forensics issues by operational priority.
func severityRank(severity string) int {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "error":
		return 3
	case "warn", "warning":
		return 2
	default:
		return 1
	}
}
