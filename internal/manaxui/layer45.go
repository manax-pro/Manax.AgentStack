package manaxui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

// LogTimelineSegment is one compact time bucket in the audit-log explainability timeline.
type LogTimelineSegment struct {
	// Bucket is the UTC minute or hour bucket that contains the grouped events.
	Bucket string `json:"bucket"`
	// Count is the number of events in the bucket.
	Count int `json:"count"`
	// ByCategory counts events by derived audit category.
	ByCategory map[string]int `json:"by_category"`
	// BySeverity counts events by derived severity.
	BySeverity map[string]int `json:"by_severity"`
}

// LogExplainabilitySummary summarizes recent audit events for operator-facing diagnostics.
type LogExplainabilitySummary struct {
	// GeneratedAt is the UTC time when the summary was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// EventCount is the number of filtered events considered.
	EventCount int `json:"event_count"`
	// ErrorCount is the number of events marked as error severity.
	ErrorCount int `json:"error_count"`
	// WarningCount is the number of events marked as warning severity.
	WarningCount int `json:"warning_count"`
	// Segments contains chronological buckets for trend inspection.
	Segments []LogTimelineSegment `json:"segments"`
	// TopEventTypes contains the most common event_type values.
	TopEventTypes map[string]int `json:"top_event_types"`
	// RouteGroups contains counts by derived Web UI route group.
	RouteGroups map[string]int `json:"route_groups"`
	// Explanation states what this local log summary can and cannot prove.
	Explanation string `json:"explanation"`
}

// SummarizeLogTimeline builds an explainable trend summary from already-filtered JSONL audit events.
func SummarizeLogTimeline(events []map[string]any) LogExplainabilitySummary {
	summary := LogExplainabilitySummary{GeneratedAt: time.Now().UTC(), EventCount: len(events), TopEventTypes: map[string]int{}, RouteGroups: map[string]int{}, Explanation: "Timeline buckets are computed from local JSONL events after UI filters are applied. Missing timestamps or non-standard event fields are grouped under unknown labels."}
	if len(events) == 0 {
		return summary
	}
	bucketWidth := time.Minute
	if len(events) > 300 {
		bucketWidth = time.Hour
	}
	segments := map[string]*LogTimelineSegment{}
	for _, event := range events {
		severity := normalizedLogField(event, "severity", "info")
		category := normalizedLogField(event, "category", "general")
		eventType := normalizedLogField(event, "event_type", normalizedLogField(event, "type", "unknown"))
		routeGroup := normalizedLogField(event, "route_group", routeGroupFromEvent(event))
		if severity == "error" {
			summary.ErrorCount++
		} else if severity == "warn" || severity == "warning" {
			summary.WarningCount++
		}
		summary.TopEventTypes[eventType]++
		summary.RouteGroups[routeGroup]++
		bucket := logEventTime(event).Truncate(bucketWidth).UTC().Format(time.RFC3339)
		segment := segments[bucket]
		if segment == nil {
			segment = &LogTimelineSegment{Bucket: bucket, ByCategory: map[string]int{}, BySeverity: map[string]int{}}
			segments[bucket] = segment
		}
		segment.Count++
		segment.ByCategory[category]++
		segment.BySeverity[severity]++
	}
	summary.Segments = make([]LogTimelineSegment, 0, len(segments))
	for _, segment := range segments {
		summary.Segments = append(summary.Segments, *segment)
	}
	sort.SliceStable(summary.Segments, func(i int, j int) bool { return summary.Segments[i].Bucket < summary.Segments[j].Bucket })
	trimCountMap(summary.TopEventTypes, 12)
	trimCountMap(summary.RouteGroups, 12)
	return summary
}

// servePeopleAnnotationQueueAPI returns reviewer-assignment and adjudication queues for annotation governance.
func (h Handler) servePeopleAnnotationQueueAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	var policy people.AnnotationReviewerAssignmentPolicy
	switch request.Method {
	case http.MethodGet:
		policy = people.AnnotationReviewerAssignmentPolicy{IncludeCandidates: true, IncludeHardNegatives: true}
	case http.MethodPost:
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&policy); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_annotation_queue_json"})
			return
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.peopleStore.AnnotationReviewQueue(policy)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "people_annotation_queue", http.StatusOK, "assignments="+strconv.Itoa(len(report.Assignments))+" adjudication="+strconv.Itoa(len(report.AdjudicationQueue)))
	writeJSON(writer, http.StatusOK, map[string]any{"annotation_queue": report})
}

// servePeopleCalendarAdapterAPI returns a provider-neutral calendar adapter plan for birthday reminders.
func (h Handler) servePeopleCalendarAdapterAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	config := people.CalendarAdapterConfig{Provider: people.CalendarAdapterProviderICS, DryRun: true}
	switch request.Method {
	case http.MethodGet:
		if provider := strings.TrimSpace(request.URL.Query().Get("provider")); provider != "" {
			config.Provider = provider
		}
		config.AuthReference = strings.TrimSpace(request.URL.Query().Get("auth_reference"))
		config.Endpoint = strings.TrimSpace(request.URL.Query().Get("endpoint"))
		config.CalendarID = strings.TrimSpace(request.URL.Query().Get("calendar_id"))
	case http.MethodPost:
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&config); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_calendar_adapter_json"})
			return
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	plan, err := h.peopleStore.CalendarAdapterPlan(config)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "people_calendar_adapter_plan", http.StatusOK, "provider="+plan.Provider+" operations="+strconv.Itoa(len(plan.Operations))+" ready="+strconv.FormatBool(plan.Ready))
	writeJSON(writer, http.StatusOK, map[string]any{"calendar_adapter_plan": plan})
}

// servePeopleOntologySchemaAPI returns the expanded entity ontology schema used by the People UI.
func (h Handler) servePeopleOntologySchemaAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	schema := people.BuildExpandedOntologySchema()
	h.emit(request, "people_ontology_schema", http.StatusOK, "fields="+strconv.Itoa(len(schema.Fields))+" relations="+strconv.Itoa(len(schema.Relations)))
	writeJSON(writer, http.StatusOK, map[string]any{"ontology_schema": schema})
}

// normalizedLogField reads a log field as a lowercase token and falls back to a stable default.
func normalizedLogField(event map[string]any, key string, fallback string) string {
	if value, ok := event[key]; ok {
		text := strings.ToLower(strings.TrimSpace(asLogString(value)))
		if text != "" {
			return text
		}
	}
	return fallback
}

// asLogString converts JSON-decoded audit values into compact strings for filtering and bucketing.
func asLogString(value any) string {
	switch typed := value.(type) {
	case string:
		return typed
	case fmt.Stringer:
		return typed.String()
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	default:
		data, _ := json.Marshal(typed)
		return string(data)
	}
}

// logEventTime extracts a UTC timestamp from common audit-event fields.
func logEventTime(event map[string]any) time.Time {
	for _, key := range []string{"timestamp", "time", "created_at", "ts"} {
		if raw, ok := event[key]; ok {
			if parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(asLogString(raw))); err == nil {
				return parsed.UTC()
			}
		}
	}
	return time.Now().UTC()
}

// routeGroupFromEvent maps request paths to coarse UI domains used by the log viewer.
func routeGroupFromEvent(event map[string]any) string {
	for _, key := range []string{"path", "route", "url"} {
		raw := strings.TrimSpace(asLogString(event[key]))
		if raw == "" {
			continue
		}
		if strings.HasPrefix(raw, "/manax/api/people") {
			return "people"
		}
		if strings.HasPrefix(raw, "/manax/api/knowledge") {
			return "knowledge"
		}
		if strings.HasPrefix(raw, "/manax/api/tickets") {
			return "tickets"
		}
		if strings.HasPrefix(raw, "/manax/api/forecast") || strings.HasPrefix(raw, "/manax/api/crypto") {
			return "forecasting"
		}
		if strings.HasPrefix(raw, "/manax/api") {
			return "api"
		}
		if strings.HasPrefix(raw, "/manax") {
			return "ui"
		}
	}
	return "unknown"
}

// trimCountMap keeps only the most frequent labels in a diagnostic count map.
func trimCountMap(values map[string]int, limit int) {
	if len(values) <= limit {
		return
	}
	type pair struct {
		key string
		val int
	}
	pairs := make([]pair, 0, len(values))
	for key, val := range values {
		pairs = append(pairs, pair{key: key, val: val})
	}
	sort.SliceStable(pairs, func(i int, j int) bool {
		if pairs[i].val != pairs[j].val {
			return pairs[i].val > pairs[j].val
		}
		return pairs[i].key < pairs[j].key
	})
	for _, item := range pairs[limit:] {
		delete(values, item.key)
	}
}
