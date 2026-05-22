package wellness

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Finding describes one non-diagnostic wellbeing, workload, or sleep-hygiene signal derived from audit metadata.
type Finding struct {
	// Severity is info, warning, or blocker. Wellness reports never use blocker for medical diagnosis.
	Severity string `json:"severity"`
	// Code is a stable machine-readable identifier for UI filtering and regression tests.
	Code string `json:"code"`
	// Message is a concise operator-facing explanation of the observed pattern.
	Message string `json:"message"`
	// Evidence lists bounded, non-sensitive support facts such as hour buckets or counts.
	Evidence []string `json:"evidence,omitempty"`
	// Recommendation gives a conservative action suggestion without diagnosing disease or prescribing treatment.
	Recommendation string `json:"recommendation,omitempty"`
}

// ActivityBucket summarizes audit activity for one local clock hour.
type ActivityBucket struct {
	// Hour is the local 0..23 clock-hour bucket.
	Hour int `json:"hour"`
	// Count is the number of audit records observed in this bucket.
	Count int `json:"count"`
}

// InsightReport contains a deterministic, non-medical view of activity rhythm and language-stress signals.
type InsightReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Timezone is the IANA timezone used for local-hour calculations.
	Timezone string `json:"timezone"`
	// EventCount is the number of events considered.
	EventCount int `json:"event_count"`
	// FirstEventAt is the earliest event timestamp in the considered window.
	FirstEventAt time.Time `json:"first_event_at,omitempty"`
	// LastEventAt is the latest event timestamp in the considered window.
	LastEventAt time.Time `json:"last_event_at,omitempty"`
	// ActiveHours counts local-hour event buckets.
	ActiveHours []ActivityBucket `json:"active_hours"`
	// LateNightEvents counts events observed from 00:00 to 05:59 local time.
	LateNightEvents int `json:"late_night_events"`
	// LongestQuietGapHours is the largest gap between observed events in hours.
	LongestQuietGapHours float64 `json:"longest_quiet_gap_hours"`
	// ToneCounts aggregates text-analysis tone labels emitted by the audit subsystem.
	ToneCounts map[string]int `json:"tone_counts"`
	// SupportSignalCounts aggregates support-signal labels emitted by the audit subsystem.
	SupportSignalCounts map[string]int `json:"support_signal_counts"`
	// Findings lists conservative wellbeing observations and recommendations.
	Findings []Finding `json:"findings"`
	// Caveat states the safety boundary for all wellness observations.
	Caveat string `json:"caveat"`
}

// BuildInsightReport creates a non-diagnostic wellness report from JSON-like audit events.
func BuildInsightReport(events []map[string]any, now time.Time, timezone string) InsightReport {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	loc, tzName := loadTimezone(timezone)
	hours := make(map[int]int, 24)
	toneCounts := make(map[string]int)
	signalCounts := make(map[string]int)
	var timestamps []time.Time
	lateNight := 0
	for _, event := range events {
		timestamp, ok := eventTimestamp(event)
		if !ok {
			continue
		}
		local := timestamp.In(loc)
		hour := local.Hour()
		hours[hour]++
		if hour < 6 {
			lateNight++
		}
		timestamps = append(timestamps, timestamp.UTC())
		analysis, _ := event["analysis"].(map[string]any)
		if tone, _ := analysis["estimated_tone"].(string); strings.TrimSpace(tone) != "" {
			toneCounts[tone]++
		}
		for _, signal := range stringSlice(analysis["support_signals"]) {
			signalCounts[signal]++
		}
	}
	sort.Slice(timestamps, func(i int, j int) bool { return timestamps[i].Before(timestamps[j]) })
	buckets := make([]ActivityBucket, 0, len(hours))
	for hour, count := range hours {
		buckets = append(buckets, ActivityBucket{Hour: hour, Count: count})
	}
	sort.Slice(buckets, func(i int, j int) bool { return buckets[i].Hour < buckets[j].Hour })
	report := InsightReport{GeneratedAt: now.UTC(), Timezone: tzName, EventCount: len(timestamps), ActiveHours: buckets, LateNightEvents: lateNight, ToneCounts: toneCounts, SupportSignalCounts: signalCounts, Caveat: "Heuristic wellbeing and activity-rhythm observations only. This report is not a diagnosis, does not infer medical conditions, and is not a substitute for a clinician."}
	if len(timestamps) > 0 {
		report.FirstEventAt = timestamps[0]
		report.LastEventAt = timestamps[len(timestamps)-1]
		report.LongestQuietGapHours = longestGapHours(timestamps)
	}
	report.Findings = buildFindings(report)
	return report
}

// loadTimezone returns a usable timezone location and the canonical name reported to the UI.
func loadTimezone(timezone string) (*time.Location, string) {
	timezone = strings.TrimSpace(timezone)
	if timezone == "" {
		return time.UTC, "UTC"
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return time.UTC, "UTC"
	}
	return loc, timezone
}

// eventTimestamp extracts a timestamp from a decoded audit record.
func eventTimestamp(event map[string]any) (time.Time, bool) {
	raw, _ := event["timestamp"].(string)
	if strings.TrimSpace(raw) == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, false
	}
	return parsed, true
}

// stringSlice converts loosely decoded JSON arrays into a clean string slice.
func stringSlice(value any) []string {
	items, _ := value.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, _ := item.(string); strings.TrimSpace(text) != "" {
			out = append(out, text)
		}
	}
	return out
}

// longestGapHours returns the largest interval between consecutive audit records.
func longestGapHours(timestamps []time.Time) float64 {
	if len(timestamps) < 2 {
		return 0
	}
	longest := time.Duration(0)
	for i := 1; i < len(timestamps); i++ {
		gap := timestamps[i].Sub(timestamps[i-1])
		if gap > longest {
			longest = gap
		}
	}
	return longest.Hours()
}

// buildFindings converts aggregate signals into conservative observations.
func buildFindings(report InsightReport) []Finding {
	findings := make([]Finding, 0, 6)
	if report.EventCount == 0 {
		return []Finding{{Severity: "info", Code: "no_activity_window", Message: "No audit activity was available for the selected window.", Recommendation: "Collect more local activity before drawing rhythm or workload conclusions."}}
	}
	if report.LateNightEvents >= 5 {
		findings = append(findings, Finding{Severity: "warning", Code: "late_night_activity_cluster", Message: "Repeated local late-night activity was observed.", Evidence: []string{fmt.Sprintf("late_night_events=%d", report.LateNightEvents)}, Recommendation: "Review sleep schedule and reduce non-urgent night work if this pattern is not intentional."})
	} else if report.LateNightEvents > 0 {
		findings = append(findings, Finding{Severity: "info", Code: "some_late_night_activity", Message: "Some local late-night activity was observed.", Evidence: []string{fmt.Sprintf("late_night_events=%d", report.LateNightEvents)}})
	}
	if report.LongestQuietGapHours > 0 && report.LongestQuietGapHours < 6 {
		findings = append(findings, Finding{Severity: "warning", Code: "short_quiet_gap", Message: "The longest observed quiet gap is shorter than a normal sleep opportunity.", Evidence: []string{fmt.Sprintf("longest_quiet_gap_hours=%.1f", report.LongestQuietGapHours)}, Recommendation: "Treat this as a prompt to verify rest, not as proof of sleep deficit."})
	}
	if report.ToneCounts["urgent_frustrated"]+report.ToneCounts["frustrated"] >= 3 {
		findings = append(findings, Finding{Severity: "warning", Code: "repeated_frustration_language", Message: "Repeated frustration-like language signals appeared in user-authored text.", Evidence: []string{fmt.Sprintf("frustration_events=%d", report.ToneCounts["urgent_frustrated"]+report.ToneCounts["frustrated"])}, Recommendation: "Consider reducing task concurrency or adding explicit break reminders; seek professional support if distress persists."})
	}
	if report.SupportSignalCounts["fatigue"] > 0 {
		findings = append(findings, Finding{Severity: "info", Code: "fatigue_language_signal", Message: "Fatigue-related language was observed.", Evidence: []string{fmt.Sprintf("fatigue_signals=%d", report.SupportSignalCounts["fatigue"])}, Recommendation: "Ask the user for confirmation before changing schedules or issuing health-related reminders."})
	}
	if len(findings) == 0 {
		findings = append(findings, Finding{Severity: "info", Code: "no_strong_wellness_flags", Message: "No strong wellbeing flags were detected in the selected audit window."})
	}
	return findings
}
