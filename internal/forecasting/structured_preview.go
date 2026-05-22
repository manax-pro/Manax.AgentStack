package forecasting

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// StructuredFeedPathCheck reports whether one configured extraction path matched the live sample payload.
type StructuredFeedPathCheck struct {
	// Field is the structured-feed configuration field being validated.
	Field string `json:"field"`
	// Path is the dot path configured for the field.
	Path string `json:"path"`
	// Found is true when the path resolved to a non-nil value inside the sampled JSON item.
	Found bool `json:"found"`
	// ValueKind describes the resolved JSON value category when the path was found.
	ValueKind string `json:"value_kind,omitempty"`
	// Sample is a bounded textual preview of the resolved value.
	Sample string `json:"sample,omitempty"`
}

// StructuredFeedPreview contains both static security validation and one bounded live extraction sample.
type StructuredFeedPreview struct {
	// Validation contains URL, allowlist, DNS, and private-address diagnostics for the feed endpoint.
	Validation StructuredFeedValidation `json:"validation"`
	// Endpoint is the sanitized endpoint requested during the live preview.
	Endpoint string `json:"endpoint,omitempty"`
	// HTTPStatus is the upstream HTTP status observed during the live preview request.
	HTTPStatus int `json:"http_status,omitempty"`
	// ItemCount is the number of raw items selected by itemsPath before maxItems truncation.
	ItemCount int `json:"item_count"`
	// NormalizedCount is the number of forecast records that the current mapping would emit.
	NormalizedCount int `json:"normalized_count"`
	// SamplePayload contains a bounded and redacted preview of the first extracted item.
	SamplePayload any `json:"sample_payload,omitempty"`
	// SampleFingerprint is a short hash of the redacted sample payload used to notice payload-shape drift.
	SampleFingerprint string `json:"sample_fingerprint,omitempty"`
	// SchemaPaths lists bounded dot-path candidates found in the first sampled item.
	SchemaPaths []string `json:"schema_paths,omitempty"`
	// SuggestedPaths maps forecast fields to likely dot-path candidates inferred from the sampled item.
	SuggestedPaths map[string][]string `json:"suggested_paths,omitempty"`
	// SampleObservation contains the first normalized observation, including sanitized provenance.
	SampleObservation *SourceObservation `json:"sample_observation,omitempty"`
	// SampleForecast contains the first forecast that would be written by a normal ingestion run.
	SampleForecast *assistant.ForecastItem `json:"sample_forecast,omitempty"`
	// PathChecks reports per-field extraction diagnostics for the first sampled item.
	PathChecks []StructuredFeedPathCheck `json:"path_checks,omitempty"`
	// SchemaDiff compares this preview with the latest persisted preview for the same structured feed.
	SchemaDiff *StructuredFeedSchemaDiff `json:"schema_diff,omitempty"`
	// HistoryEntryID is the persisted preview-history entry ID when history storage is enabled and writable.
	HistoryEntryID string `json:"history_entry_id,omitempty"`
	// HistoryError stores a bounded local persistence error when preview history could not be written.
	HistoryError string `json:"history_error,omitempty"`
	// LiveError stores a bounded upstream or decoding error without failing static validation output.
	LiveError string `json:"live_error,omitempty"`
}

// PreviewStructuredFeed validates a structured-feed preset and fetches one bounded live payload sample.
func (i *Ingestor) PreviewStructuredFeed(ctx context.Context, feed config.ForecastingStructuredFeed) (StructuredFeedPreview, error) {
	preview := StructuredFeedPreview{Validation: ValidateStructuredFeed(feed, i.activeConfig()), Endpoint: sanitizeEndpoint(feed.URL)}
	if !preview.Validation.OK {
		i.persistStructuredFeedPreview(feed, &preview)
		return preview, nil
	}
	feed.Name = strings.TrimSpace(feed.Name)
	feed.Kind = normalizeToken(nonEmpty(feed.Kind, "structured_feed"), 64)
	if feed.Kind == "" {
		feed.Kind = "structured_feed"
	}
	var payload any
	status, err := i.getJSONWithRequest(ctx, sourcePolicyName(feed.Kind), feed.URL, &payload, structuredFeedAuth(feed))
	preview.HTTPStatus = status
	if err != nil {
		preview.LiveError = boundedString(err.Error(), 512)
		i.persistStructuredFeedPreview(feed, &preview)
		return preview, err
	}
	items := extractItems(payload, feed.ItemsPath)
	preview.ItemCount = len(items)
	if len(items) == 0 {
		preview.PathChecks = structuredFeedPathChecks(feed, nil)
		i.persistStructuredFeedPreview(feed, &preview)
		return preview, nil
	}
	sample := items[0]
	preview.SamplePayload = redactSamplePayload(sample, 0)
	preview.SampleFingerprint = shortHash(fmt.Sprint(preview.SamplePayload), 24)
	preview.SchemaPaths = enumerateJSONPaths(sample, 4, 128)
	preview.SuggestedPaths = suggestStructuredFeedPaths(preview.SchemaPaths)
	preview.PathChecks = structuredFeedPathChecks(feed, sample)
	observations, forecasts := structuredForecastsFromPayload(feed, payload, status, time.Now().UTC())
	preview.NormalizedCount = len(forecasts)
	if len(observations) > 0 {
		observation := observations[0]
		preview.SampleObservation = &observation
	}
	if len(forecasts) > 0 {
		forecast := forecasts[0]
		preview.SampleForecast = &forecast
	}
	i.persistStructuredFeedPreview(feed, &preview)
	return preview, nil
}

// persistStructuredFeedPreview appends a bounded preview-history entry and attaches schema-diff metadata to the response.
func (i *Ingestor) persistStructuredFeedPreview(feed config.ForecastingStructuredFeed, preview *StructuredFeedPreview) {
	if i == nil || preview == nil {
		return
	}
	cfg := i.activeConfig()
	if strings.TrimSpace(cfg.StructuredFeedPreviewHistoryFile) == "" {
		return
	}
	doc, err := AppendStructuredFeedPreviewHistory(cfg.StructuredFeedPreviewHistoryFile, cfg.MaxStructuredFeedPreviewHistory, structuredFeedHistoryEntry(feed, *preview))
	if err != nil {
		preview.HistoryError = boundedString(err.Error(), 512)
		return
	}
	if len(doc.Entries) > 0 {
		entry := doc.Entries[0]
		preview.HistoryEntryID = entry.ID
		preview.SchemaDiff = &entry.SchemaDiff
	}
}

// structuredFeedPathChecks evaluates configured mapping paths against one extracted JSON item.
func structuredFeedPathChecks(feed config.ForecastingStructuredFeed, item any) []StructuredFeedPathCheck {
	paths := []struct {
		field string
		path  string
	}{
		{field: "titlePath", path: feed.TitlePath},
		{field: "summaryPath", path: feed.SummaryPath},
		{field: "subjectPath", path: feed.SubjectPath},
		{field: "urlPath", path: feed.URLPath},
		{field: "probabilityPath", path: feed.ProbabilityPath},
		{field: "confidencePath", path: feed.ConfidencePath},
		{field: "publishedAtPath", path: feed.PublishedAtPath},
	}
	checks := make([]StructuredFeedPathCheck, 0, len(paths))
	for _, path := range paths {
		path.path = strings.TrimSpace(path.path)
		if path.path == "" {
			continue
		}
		value := valueAtPath(item, path.path)
		check := StructuredFeedPathCheck{Field: path.field, Path: path.path, Found: value != nil}
		if value != nil {
			check.ValueKind = jsonValueKind(value)
			check.Sample = boundedString(fmt.Sprint(value), 240)
		}
		checks = append(checks, check)
	}
	return checks
}

// enumerateJSONPaths returns a bounded list of dot paths available in a decoded JSON value.
func enumerateJSONPaths(value any, maxDepth int, maxPaths int) []string {
	paths := make([]string, 0, minInt(maxPaths, 64))
	var visit func(any, string, int)
	visit = func(current any, prefix string, depth int) {
		if len(paths) >= maxPaths || depth > maxDepth {
			return
		}
		switch typed := current.(type) {
		case map[string]any:
			keys := make([]string, 0, len(typed))
			for key := range typed {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			for _, key := range keys {
				next := key
				if prefix != "" {
					next = prefix + "." + key
				}
				paths = append(paths, next)
				visit(typed[key], next, depth+1)
			}
		case []any:
			if len(typed) > 0 {
				visit(typed[0], prefix, depth+1)
			}
		}
	}
	visit(value, "", 0)
	return paths
}

// suggestStructuredFeedPaths infers likely mapping fields from schema path names without changing saved configuration.
func suggestStructuredFeedPaths(paths []string) map[string][]string {
	suggestions := map[string][]string{"titlePath": {}, "summaryPath": {}, "subjectPath": {}, "urlPath": {}, "probabilityPath": {}, "confidencePath": {}, "publishedAtPath": {}}
	rules := map[string][]string{
		"titlePath":       {"title", "headline", "name", "event"},
		"summaryPath":     {"summary", "description", "body", "text", "note"},
		"subjectPath":     {"subject", "symbol", "asset", "region", "country", "entity"},
		"urlPath":         {"url", "link", "href", "permalink"},
		"probabilityPath": {"probability", "score", "risk", "chance"},
		"confidencePath":  {"confidence", "quality", "reliability"},
		"publishedAtPath": {"published", "published_at", "created_at", "updated_at", "time", "timestamp", "date"},
	}
	for _, path := range paths {
		lower := strings.ToLower(path)
		for field, tokens := range rules {
			for _, token := range tokens {
				if strings.Contains(lower, token) {
					suggestions[field] = append(suggestions[field], path)
					break
				}
			}
		}
	}
	for field, values := range suggestions {
		if len(values) > 5 {
			suggestions[field] = values[:5]
		}
	}
	return suggestions
}

// jsonValueKind returns a compact category label for a decoded JSON value.
func jsonValueKind(value any) string {
	switch value.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case float64, float32, int, int64, int32, uint, uint64, uint32:
		return "number"
	case bool:
		return "boolean"
	case nil:
		return "null"
	default:
		return "value"
	}
}

// redactSamplePayload returns a size-bounded JSON-like sample with credential-shaped fields removed.
func redactSamplePayload(value any, depth int) any {
	if depth >= 4 {
		return "[truncated]"
	}
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, minInt(len(typed), 24))
		count := 0
		for key, child := range typed {
			if count >= 24 {
				out["..."] = "[truncated]"
				break
			}
			if sensitiveJSONKey(key) {
				out[key] = "[redacted]"
			} else {
				out[key] = redactSamplePayload(child, depth+1)
			}
			count++
		}
		return out
	case []any:
		limit := minInt(len(typed), 3)
		out := make([]any, 0, limit+1)
		for index := 0; index < limit; index++ {
			out = append(out, redactSamplePayload(typed[index], depth+1))
		}
		if len(typed) > limit {
			out = append(out, "[truncated]")
		}
		return out
	case string:
		return boundedString(typed, 512)
	default:
		return value
	}
}

// sensitiveJSONKey reports whether a JSON key likely contains credentials rather than forecast evidence.
func sensitiveJSONKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	if key == "" {
		return false
	}
	for _, token := range []string{"authorization", "api_key", "apikey", "access_token", "secret", "password", "passwd", "token"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return key == "key" || key == "appid" || key == "registrationkey"
}
