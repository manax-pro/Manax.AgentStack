package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"manax/agent-stack/internal/fileops"
)

// Event is one append-only JSONL audit record produced by the supervisor, proxy, or runtime checks.
type Event struct {
	// Timestamp is the UTC wall-clock time when the event was emitted.
	Timestamp time.Time `json:"timestamp"`
	// Type is a stable event category such as supervisor_start, http_request, or proxy_error.
	Type string `json:"type"`
	// Severity classifies operational importance for log filtering and alert triage.
	Severity string `json:"severity,omitempty"`
	// Actor identifies the subsystem or caller class most responsible for the event.
	Actor string `json:"actor,omitempty"`
	// Category groups events into UI-friendly buckets such as auth, http, profile, or supervisor.
	Category string `json:"category,omitempty"`
	// Summary contains a concise redacted explanation suitable for the log viewer table.
	Summary string `json:"summary,omitempty"`
	// Tags contains stable filter tokens derived from type, status, route, and analysis fields.
	Tags []string `json:"tags,omitempty"`
	// RequestID correlates HTTP request start, completion, and error events.
	RequestID string `json:"request_id,omitempty"`
	// Method is the HTTP method when the event describes proxied WebUI traffic.
	Method string `json:"method,omitempty"`
	// Path is the HTTP path without query parameters when the event describes proxied WebUI traffic.
	Path string `json:"path,omitempty"`
	// Query is the raw query string after redaction.
	Query string `json:"query,omitempty"`
	// RemoteAddr is the raw reverse-proxy-observed TCP peer address.
	RemoteAddr string `json:"remote_addr,omitempty"`
	// ClientIP is the best-effort client IP after trusted reverse-proxy headers are considered.
	ClientIP string `json:"client_ip,omitempty"`
	// Principal is the authenticated Manax username when known.
	Principal string `json:"principal,omitempty"`
	// AuthMethod is the accepted authentication mechanism, such as cookie or api_key.
	AuthMethod string `json:"auth_method,omitempty"`
	// RouteGroup classifies the route as manax_control, hermes_api, hermes_ui, or public_asset.
	RouteGroup string `json:"route_group,omitempty"`
	// Status is the HTTP response status code when known.
	Status int `json:"status,omitempty"`
	// DurationMillis is the completed request duration in milliseconds.
	DurationMillis int64 `json:"duration_ms,omitempty"`
	// BytesIn is the number of captured request bytes before truncation.
	BytesIn int `json:"bytes_in,omitempty"`
	// BytesOut is the number of response bytes written through the proxy when known.
	BytesOut int64 `json:"bytes_out,omitempty"`
	// Truncated is true when a request or response body exceeded the configured audit capture limit.
	Truncated bool `json:"truncated,omitempty"`
	// Body contains the redacted request or response snippet when body capture is enabled.
	Body string `json:"body,omitempty"`
	// Analysis contains non-diagnostic support signals derived from user-authored text.
	Analysis *TextAnalysis `json:"analysis,omitempty"`
	// ProfileUpdate summarizes changes written to the local interaction profile.
	ProfileUpdate *ProfileUpdate `json:"profile_update,omitempty"`
	// Error contains a sanitized error string for failed operations.
	Error string `json:"error,omitempty"`
	// Detail contains a compact human-readable detail string for non-HTTP operational events.
	Detail string `json:"detail,omitempty"`
}

// RotationConfig describes the on-disk retention policy for one append-only audit JSONL stream.
type RotationConfig struct {
	// MaxBytes rotates the active file before an append would grow it beyond this size. Zero disables rotation.
	MaxBytes int64
	// MaxBackups retains at most this many rotated siblings named <path>.1, <path>.2, and so on.
	MaxBackups int
}

// Logger appends audit events to a private JSONL file and optionally mirrors them to console output.
type Logger struct {
	// path is the JSONL destination file path.
	path string
	// console controls whether events are mirrored to stdout for PM2 logs.
	console bool
	// redactor removes common secrets before events are persisted.
	redactor Redactor
	// rotation bounds local audit-log disk usage without changing the active JSONL format.
	rotation RotationConfig
	// mu serializes file appends and rotations so concurrent HTTP requests cannot interleave records or rename files concurrently.
	mu sync.Mutex
}

// NewLogger creates a JSONL logger and initializes the destination file with private permissions.
func NewLogger(path string, console bool, redactor Redactor) (*Logger, error) {
	return NewLoggerWithRotation(path, console, redactor, RotationConfig{})
}

// NewLoggerWithRotation creates a JSONL logger with an optional private-file rotation policy.
func NewLoggerWithRotation(path string, console bool, redactor Redactor, rotation RotationConfig) (*Logger, error) {
	if rotation.MaxBytes < 0 {
		return nil, fmt.Errorf("audit log rotation max bytes cannot be negative: %d", rotation.MaxBytes)
	}
	if rotation.MaxBackups < 0 {
		return nil, fmt.Errorf("audit log rotation backups cannot be negative: %d", rotation.MaxBackups)
	}
	if path == "" {
		return &Logger{console: console, redactor: redactor, rotation: rotation}, nil
	}
	if err := fileops.EnsurePrivateFile(path, 0o600); err != nil {
		return nil, err
	}
	return &Logger{path: path, console: console, redactor: redactor, rotation: rotation}, nil
}

// Emit writes event as one JSONL record. Failures are returned so callers can surface them in diagnostics.
func (l *Logger) Emit(event Event) error {
	if l == nil {
		return nil
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	enrichEvent(&event)
	if event.Body != "" {
		event.Body = l.redactor.Redact(event.Body)
	}
	if event.Query != "" {
		event.Query = l.redactor.Redact(event.Query)
	}
	if event.Error != "" {
		event.Error = l.redactor.Redact(event.Error)
	}
	if event.Summary != "" {
		event.Summary = l.redactor.Redact(event.Summary)
	}
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if l.console {
		fmt.Print("AUDIT " + string(data))
	}
	if l.path == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.rotateIfNeeded(int64(len(data))); err != nil {
		return err
	}
	file, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Chmod(0o600)
}

// rotateIfNeeded renames the active audit file when the next append would exceed the configured retention threshold.
func (l *Logger) rotateIfNeeded(pendingBytes int64) error {
	if l.rotation.MaxBytes <= 0 || l.path == "" {
		return nil
	}
	info, err := os.Stat(l.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Size()+pendingBytes <= l.rotation.MaxBytes {
		return nil
	}
	if l.rotation.MaxBackups == 0 {
		return os.Remove(l.path)
	}
	oldest := fmt.Sprintf("%s.%d", l.path, l.rotation.MaxBackups)
	if err := os.Remove(oldest); err != nil && !os.IsNotExist(err) {
		return err
	}
	for i := l.rotation.MaxBackups - 1; i >= 1; i-- {
		from := fmt.Sprintf("%s.%d", l.path, i)
		to := fmt.Sprintf("%s.%d", l.path, i+1)
		if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(l.path, l.path+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// enrichEvent fills derived fields that make JSONL audit records easier to filter and explain in the UI.
func enrichEvent(event *Event) {
	if event == nil {
		return
	}
	if event.Category == "" {
		event.Category = eventCategory(event.Type)
	}
	if event.Actor == "" {
		event.Actor = eventActor(event.Type, event.Path)
	}
	if event.Severity == "" {
		event.Severity = eventSeverity(*event)
	}
	if event.Summary == "" {
		event.Summary = eventSummary(*event)
	}
	event.Tags = appendUniqueTags(event.Tags, event.Category, event.Actor, event.Severity, event.Type, event.RouteGroup, event.AuthMethod)
	if event.Status >= 400 {
		event.Tags = appendUniqueTags(event.Tags, "http_error")
	}
	if event.Analysis != nil {
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.EstimatedTone)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.SupportSignals...)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.TopicSignals...)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.InteractionIntents...)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.ProfessionalSkillSignals...)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.SocialContextSignals...)
		event.Tags = appendUniqueTags(event.Tags, event.Analysis.PlanningSignals...)
	}
}

// eventCategory maps stable event types into coarse UI buckets.
func eventCategory(eventType string) string {
	switch {
	case eventType == "auth_rejected" || eventType == "auth_rate_limited" || eventType == "csrf_rejected" || eventType == "auth_success" || eventType == "auth_failed" || eventType == "auth_sign_out":
		return "auth"
	case eventType == "http_request" || eventType == "http_response" || eventType == "proxy_error" || eventType == "manax_ui_response":
		return "http"
	case strings.HasPrefix(eventType, "llm_gateway"):
		return "llm"
	case strings.HasPrefix(eventType, "forecasting_"):
		return "forecasting"
	case strings.HasPrefix(eventType, "ticket_search_"):
		return "ticketing"
	case strings.HasPrefix(eventType, "people_"):
		return "people"
	case strings.HasPrefix(eventType, "knowledge_graph_"):
		return "knowledge_graph"
	case eventType == "assistant_store_error":
		return "assistant"
	case eventType == "profile_update" || eventType == "profile_update_error" || eventType == "profile_store_error":
		return "profile"
	case eventType == "child_started" || eventType == "child_exit_error" || eventType == "child_exit_unexpected" || eventType == "optional_child_exited" || eventType == "supervisor_start" || eventType == "audit_proxy_start":
		return "supervisor"
	default:
		return "system"
	}
}

// eventActor maps event type and route metadata into a best-effort actor label.
func eventActor(eventType string, path string) string {
	if eventType == "auth_rejected" || eventType == "auth_rate_limited" || eventType == "csrf_rejected" || eventType == "auth_success" || eventType == "auth_failed" || eventType == "auth_sign_out" {
		return "auth_gateway"
	}
	if eventType == "profile_update" || eventType == "profile_update_error" || eventType == "profile_store_error" {
		return "interaction_memory"
	}
	if strings.HasPrefix(eventType, "llm_gateway") {
		return "llm_gateway"
	}
	if strings.HasPrefix(eventType, "forecasting_") {
		return "forecasting_ingestor"
	}
	if strings.HasPrefix(eventType, "ticket_search_") {
		return "ticketing_workspace"
	}
	if strings.HasPrefix(eventType, "people_") {
		return "people_memory"
	}
	if strings.HasPrefix(eventType, "knowledge_graph_") {
		return "knowledge_graph"
	}
	if eventType == "assistant_store_error" {
		return "assistant_store"
	}
	if eventType == "http_request" || eventType == "http_response" || eventType == "proxy_error" || eventType == "manax_ui_response" {
		if strings.HasPrefix(path, "/manax/") {
			return "manax_ui"
		}
		return "hermes_webui_proxy"
	}
	if eventCategory(eventType) == "supervisor" {
		return "supervisor"
	}
	return "manax_agent_stack"
}

// eventSeverity assigns a conservative severity that helps operators filter noisy logs.
func eventSeverity(event Event) string {
	if event.Error != "" || event.Status >= 500 || strings.Contains(event.Type, "error") {
		return "error"
	}
	if event.Status >= 400 || event.Type == "auth_rejected" || event.Type == "auth_rate_limited" || event.Type == "csrf_rejected" || event.Type == "auth_failed" || strings.Contains(event.Type, "unexpected") {
		return "warn"
	}
	return "info"
}

// eventSummary builds a short stable sentence for human-oriented log views.
func eventSummary(event Event) string {
	switch event.Type {
	case "http_request":
		return fmt.Sprintf("%s %s accepted by Manax proxy", event.Method, nonEmpty(event.Path, "/"))
	case "http_response":
		return fmt.Sprintf("%s %s completed with HTTP %d in %d ms", event.Method, nonEmpty(event.Path, "/"), event.Status, event.DurationMillis)
	case "manax_ui_response":
		return fmt.Sprintf("Manax control-plane route %s completed with HTTP %d", nonEmpty(event.Path, "/"), event.Status)
	case "auth_rejected":
		return fmt.Sprintf("Unauthenticated request rejected for %s", nonEmpty(event.Path, "/"))
	case "auth_rate_limited":
		return fmt.Sprintf("Authentication attempts rate-limited for %s", nonEmpty(event.Path, "/"))
	case "csrf_rejected":
		return fmt.Sprintf("Cookie-authenticated unsafe request lacked same-origin evidence for %s", nonEmpty(event.Path, "/"))
	case "auth_failed":
		return "Browser sign-in rejected by Manax auth gateway"
	case "auth_success":
		return "Browser sign-in accepted by Manax auth gateway"
	case "auth_sign_out":
		return "Browser session cleared by Manax auth gateway"
	case "profile_update":
		if event.ProfileUpdate != nil {
			return fmt.Sprintf("Interaction profile updated; total observations: %d", event.ProfileUpdate.TotalObservations)
		}
		return "Interaction profile updated"
	case "child_started":
		return fmt.Sprintf("Child process started: %s", nonEmpty(event.Detail, "unknown"))
	case "child_exit_error", "child_exit_unexpected", "optional_child_exited":
		return fmt.Sprintf("Child process lifecycle event: %s", nonEmpty(event.Detail, event.Type))
	case "proxy_error":
		return fmt.Sprintf("Reverse proxy error while forwarding %s", nonEmpty(event.Path, "/"))
	case "llm_gateway_request":
		return fmt.Sprintf("Local LLM gateway forwarded %s to provider", nonEmpty(event.Path, "/"))
	case "llm_gateway_response":
		return fmt.Sprintf("Local LLM gateway completed %s with HTTP %d", nonEmpty(event.Path, "/"), event.Status)
	case "llm_gateway_rejected":
		return fmt.Sprintf("Local LLM gateway rejected non-private access to %s", nonEmpty(event.Path, "/"))
	case "llm_gateway_error":
		return fmt.Sprintf("Local LLM gateway failed while forwarding %s", nonEmpty(event.Path, "/"))
	case "forecasting_run":
		return fmt.Sprintf("Live forecasting source ingestion completed: %s", nonEmpty(event.Detail, "no details"))
	case "forecasting_run_error", "forecasting_manual_run_error":
		return fmt.Sprintf("Live forecasting source ingestion failed: %s", nonEmpty(event.Detail, "no details"))
	case "forecasting_manual_run":
		return fmt.Sprintf("Live forecasting source ingestion was triggered from the Web UI: %s", nonEmpty(event.Detail, "no details"))
	case "ticket_search_upsert":
		return fmt.Sprintf("Ticket search workspace item saved: %s", nonEmpty(event.Detail, "no details"))
	case "ticket_search_delete":
		return fmt.Sprintf("Ticket search workspace item deleted: %s", nonEmpty(event.Detail, "no details"))
	case "people_record_upsert":
		return fmt.Sprintf("Entity memory record saved: %s", nonEmpty(event.Detail, "no details"))
	case "people_record_delete":
		return fmt.Sprintf("Entity memory record deleted: %s", nonEmpty(event.Detail, "no details"))
	case "people_record_review":
		return fmt.Sprintf("Entity memory review decision stored: %s", nonEmpty(event.Detail, "no details"))
	case "people_record_merge":
		return fmt.Sprintf("Entity memory duplicate records merged: %s", nonEmpty(event.Detail, "no details"))
	case "people_record_merge_resolved":
		return fmt.Sprintf("Entity memory duplicate records merged with explicit field choices: %s", nonEmpty(event.Detail, "no details"))
	case "people_retention_policy_update":
		return fmt.Sprintf("Entity memory retention policies edited: %s", nonEmpty(event.Detail, "no details"))
	case "people_retention_bulk_update":
		return fmt.Sprintf("Entity memory bulk retention decision applied: %s", nonEmpty(event.Detail, "no details"))
	case "people_retention_bulk_review":
		return fmt.Sprintf("Entity memory retention calendar review decision applied: %s", nonEmpty(event.Detail, "no details"))
	case "people_calendar_confirm":
		return fmt.Sprintf("Entity memory birthday reminder confirmed: %s", nonEmpty(event.Detail, "no details"))
	case "people_calendar_revoke":
		return fmt.Sprintf("Entity memory birthday reminder revoked: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_eval":
		return fmt.Sprintf("Entity-linking evaluator executed: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_gate":
		return fmt.Sprintf("Entity-linking regression gate executed: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_fixture_gate":
		return fmt.Sprintf("Entity-linking fixture file gate executed: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_corpus_report":
		return fmt.Sprintf("Entity-linking corpus quality report generated: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_annotation":
		return fmt.Sprintf("Entity-linking corpus annotation stored: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_protocol":
		return fmt.Sprintf("Entity-linking annotation protocol report generated: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_linking_adjudication":
		return fmt.Sprintf("Entity-linking annotation adjudication stored: %s", nonEmpty(event.Detail, "no details"))
	case "people_privacy_audit":
		return fmt.Sprintf("Entity-memory privacy enforcement audit generated: %s", nonEmpty(event.Detail, "no details"))
	case "people_privacy_governance_export":
		return fmt.Sprintf("Entity-memory privacy governance report exported: %s", nonEmpty(event.Detail, "no details"))
	case "people_ontology_coverage":
		return fmt.Sprintf("Entity ontology coverage report generated: %s", nonEmpty(event.Detail, "no details"))
	case "people_entity_dossier":
		return fmt.Sprintf("Entity ontology dossier report generated: %s", nonEmpty(event.Detail, "no details"))
	case "people_retention_sweep":
		return fmt.Sprintf("Entity memory retention sweep executed: %s", nonEmpty(event.Detail, "no details"))
	case "people_provenance_diff":
		return fmt.Sprintf("Entity memory provenance diff inspected: %s", nonEmpty(event.Detail, "no details"))
	case "people_extraction":
		return fmt.Sprintf("Conversation-derived entity candidates stored for review: %s", nonEmpty(event.Detail, "no details"))
	case "people_extraction_error":
		return fmt.Sprintf("Conversation-derived entity extraction failed: %s", nonEmpty(event.Error, nonEmpty(event.Detail, "no details")))
	case "knowledge_graph_rebuild":
		return fmt.Sprintf("Knowledge graph rebuilt: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_search":
		return fmt.Sprintf("Knowledge graph search executed: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_import":
		return fmt.Sprintf("Knowledge graph snapshot imported: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_kuzu_sync":
		return fmt.Sprintf("Knowledge graph Kuzu synchronization inspected: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_kuzu_install":
		return fmt.Sprintf("Knowledge graph Kuzu installer checked managed CLI state: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_kuzu_query":
		return fmt.Sprintf("Knowledge graph Kuzu query executed: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_layout":
		return fmt.Sprintf("Knowledge graph layout computed: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_projection":
		return fmt.Sprintf("Knowledge graph cluster projection computed: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_projection_drilldown":
		return fmt.Sprintf("Knowledge graph projection drill-down expanded: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_projection_overlay":
		return fmt.Sprintf("Knowledge graph nested projection overlay built: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_kuzu_smoke":
		return fmt.Sprintf("Knowledge graph managed Kuzu smoke test executed: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_view_save":
		return fmt.Sprintf("Knowledge graph saved view stored: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_view_delete":
		return fmt.Sprintf("Knowledge graph saved view deleted: %s", nonEmpty(event.Detail, "no details"))
	case "knowledge_graph_rebuild_error", "knowledge_graph_store_error":
		return fmt.Sprintf("Knowledge graph operation failed: %s", nonEmpty(event.Error, nonEmpty(event.Detail, "no details")))
	case "assistant_store_error":
		return "Assistant workspace store could not be initialized"
	default:
		if event.Detail != "" {
			return event.Detail
		}
		return event.Type
	}
}

// appendUniqueTags appends non-empty tags while preserving first occurrence order.
func appendUniqueTags(tags []string, values ...string) []string {
	seen := make(map[string]struct{}, len(tags)+len(values))
	result := tags[:0]
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	for _, value := range values {
		for _, tag := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
			tag = strings.TrimSpace(tag)
			if tag == "" {
				continue
			}
			if _, ok := seen[tag]; ok {
				continue
			}
			seen[tag] = struct{}{}
			result = append(result, tag)
		}
	}
	return result
}

// nonEmpty returns value when it is not empty and fallback otherwise.
func nonEmpty(value string, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
