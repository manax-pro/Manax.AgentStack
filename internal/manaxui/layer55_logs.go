package manaxui

import (
	"sort"
	"strconv"
	"time"
)

// LogTriageRoute stores one route-level issue for the log triage panel.
type LogTriageRoute struct {
	// Path is the HTTP path or route group used for grouping.
	Path string `json:"path"`
	// Count is the number of matching events in the filtered window.
	Count int `json:"count"`
	// WorstStatus is the highest HTTP status observed for this route.
	WorstStatus int `json:"worst_status,omitempty"`
	// MaxDurationMillis is the slowest request duration observed for this route.
	MaxDurationMillis int64 `json:"max_duration_ms,omitempty"`
}

// LogTriageReport summarizes operational health from the same filtered log window shown in the browser.
type LogTriageReport struct {
	// GeneratedAt is the UTC time when the triage report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// EventCount is the number of retained events considered.
	EventCount int `json:"event_count"`
	// ErrorCount counts events with error severity or HTTP 5xx status.
	ErrorCount int `json:"error_count"`
	// AuthFailureCount counts HTTP 401 and 403 events.
	AuthFailureCount int `json:"auth_failure_count"`
	// SlowRequestCount counts events whose duration is at least SlowThresholdMillis.
	SlowRequestCount int `json:"slow_request_count"`
	// SlowThresholdMillis is the deterministic threshold used for the slow-request count.
	SlowThresholdMillis int64 `json:"slow_threshold_ms"`
	// FailingRoutes lists routes with HTTP failures, ordered by count and worst status.
	FailingRoutes []LogTriageRoute `json:"failing_routes,omitempty"`
	// SlowRoutes lists slow routes, ordered by count and max duration.
	SlowRoutes []LogTriageRoute `json:"slow_routes,omitempty"`
	// Recommendations contains direct operator actions for the currently loaded log window.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the evidence boundary of this local log analysis.
	Explanation string `json:"explanation"`
}

// SummarizeLogTriage builds a deterministic health triage report over filtered audit events.
func SummarizeLogTriage(events []map[string]any) LogTriageReport {
	const slowThresholdMillis int64 = 1000
	report := LogTriageReport{GeneratedAt: time.Now().UTC(), EventCount: len(events), SlowThresholdMillis: slowThresholdMillis, Explanation: "Triage is computed only from the loaded local JSONL window after UI filters. It is a routing and operations aid, not a complete incident report."}
	failures := map[string]LogTriageRoute{}
	slow := map[string]LogTriageRoute{}
	for _, event := range events {
		status := logInt(event, "status")
		severity := normalizedLogField(event, "severity", "info")
		duration := logInt64(event, "duration_ms")
		route := normalizedLogField(event, "path", normalizedLogField(event, "route_group", "unknown"))
		if severity == "error" || status >= 500 {
			report.ErrorCount++
		}
		if status == 401 || status == 403 {
			report.AuthFailureCount++
		}
		if status >= 400 {
			item := failures[route]
			item.Path = route
			item.Count++
			if status > item.WorstStatus {
				item.WorstStatus = status
			}
			if duration > item.MaxDurationMillis {
				item.MaxDurationMillis = duration
			}
			failures[route] = item
		}
		if duration >= slowThresholdMillis {
			report.SlowRequestCount++
			item := slow[route]
			item.Path = route
			item.Count++
			if status > item.WorstStatus {
				item.WorstStatus = status
			}
			if duration > item.MaxDurationMillis {
				item.MaxDurationMillis = duration
			}
			slow[route] = item
		}
	}
	report.FailingRoutes = rankedLogRoutes(failures, true)
	report.SlowRoutes = rankedLogRoutes(slow, false)
	report.Recommendations = logTriageRecommendations(report)
	return report
}

// rankedLogRoutes converts a route aggregate map into a deterministic bounded list.
func rankedLogRoutes(items map[string]LogTriageRoute, preferStatus bool) []LogTriageRoute {
	out := make([]LogTriageRoute, 0, len(items))
	for _, item := range items {
		out = append(out, item)
	}
	sort.SliceStable(out, func(left int, right int) bool {
		if out[left].Count != out[right].Count {
			return out[left].Count > out[right].Count
		}
		if preferStatus && out[left].WorstStatus != out[right].WorstStatus {
			return out[left].WorstStatus > out[right].WorstStatus
		}
		if !preferStatus && out[left].MaxDurationMillis != out[right].MaxDurationMillis {
			return out[left].MaxDurationMillis > out[right].MaxDurationMillis
		}
		return out[left].Path < out[right].Path
	})
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// logTriageRecommendations converts triage counters into specific operator next steps.
func logTriageRecommendations(report LogTriageReport) []string {
	recommendations := []string{}
	if report.ErrorCount > 0 {
		recommendations = append(recommendations, "Filter severity=error and inspect the top failing route before trusting this deployment window.")
	}
	if report.AuthFailureCount > 0 {
		recommendations = append(recommendations, "Review 401/403 events for stale sessions, missing API keys, or same-origin unsafe-method rejections.")
	}
	if report.SlowRequestCount > 0 {
		recommendations = append(recommendations, "Inspect slow_routes and compare duration_ms with upstream WebUI and provider-adapter calls.")
	}
	if len(recommendations) == 0 {
		recommendations = append(recommendations, "No immediate failures were detected in the loaded window; widen the limit or filters before concluding the system is healthy.")
	}
	return recommendations
}

// logInt reads an integer-like JSON field from an audit event.
func logInt(event map[string]any, key string) int {
	value := event[key]
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case jsonNumber:
		parsed, _ := strconv.Atoi(string(typed))
		return parsed
	case string:
		parsed, _ := strconv.Atoi(typed)
		return parsed
	default:
		return 0
	}
}

// logInt64 reads an int64-like JSON field from an audit event.
func logInt64(event map[string]any, key string) int64 {
	value := event[key]
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	case jsonNumber:
		parsed, _ := strconv.ParseInt(string(typed), 10, 64)
		return parsed
	case string:
		parsed, _ := strconv.ParseInt(typed, 10, 64)
		return parsed
	default:
		return 0
	}
}

// jsonNumber is a local alias used to avoid importing encoding/json only for numeric type checks.
type jsonNumber string
