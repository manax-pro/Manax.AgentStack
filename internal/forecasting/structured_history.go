package forecasting

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// StructuredFeedSchemaDiff reports schema-path changes between the current preview and the previous persisted preview for the same feed.
type StructuredFeedSchemaDiff struct {
	// PreviousID is the persisted preview entry used as the comparison baseline.
	PreviousID string `json:"previous_id,omitempty"`
	// PreviousAt is the UTC time when the comparison baseline was recorded.
	PreviousAt time.Time `json:"previous_at,omitempty"`
	// AddedPaths lists schema paths observed now that were absent from the previous sample.
	AddedPaths []string `json:"added_paths,omitempty"`
	// RemovedPaths lists schema paths from the previous sample that are absent now.
	RemovedPaths []string `json:"removed_paths,omitempty"`
	// Changed is true when at least one schema path was added or removed.
	Changed bool `json:"changed"`
}

// StructuredFeedPreviewHistoryEntry stores one bounded structured-feed preview sample and schema fingerprint.
type StructuredFeedPreviewHistoryEntry struct {
	// ID is a stable hash derived from feed identity, sample fingerprint, and capture time.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the preview was captured.
	CreatedAt time.Time `json:"created_at"`
	// FeedName is the operator-facing structured feed name at preview time.
	FeedName string `json:"feed_name,omitempty"`
	// Kind is the normalized structured-feed source kind used for policy and provenance.
	Kind string `json:"kind"`
	// Endpoint is the sanitized preview endpoint without credential query parameters.
	Endpoint string `json:"endpoint,omitempty"`
	// HTTPStatus is the upstream status code observed during preview.
	HTTPStatus int `json:"http_status,omitempty"`
	// ValidationOK records whether static SSRF and allowlist validation accepted the endpoint.
	ValidationOK bool `json:"validation_ok"`
	// ItemCount is the number of decoded items found by the current itemsPath.
	ItemCount int `json:"item_count"`
	// NormalizedCount is the number of forecast records that the mapping would emit.
	NormalizedCount int `json:"normalized_count"`
	// SampleFingerprint is a short hash of the redacted sample payload.
	SampleFingerprint string `json:"sample_fingerprint,omitempty"`
	// SchemaPaths lists bounded schema dot paths observed in the first sampled item.
	SchemaPaths []string `json:"schema_paths,omitempty"`
	// SuggestedPaths stores inferred dot-path candidates by forecast field.
	SuggestedPaths map[string][]string `json:"suggested_paths,omitempty"`
	// PathChecks records whether configured mapping paths resolved in the live sample.
	PathChecks []StructuredFeedPathCheck `json:"path_checks,omitempty"`
	// SchemaDiff stores added and removed paths relative to the previous preview for the same feed.
	SchemaDiff StructuredFeedSchemaDiff `json:"schema_diff"`
	// LiveError stores a bounded upstream or decoding error without retaining full response bodies.
	LiveError string `json:"live_error,omitempty"`
}

// StructuredFeedPreviewHistory is the private bounded JSON document retaining recent preview samples and schema diffs.
type StructuredFeedPreviewHistory struct {
	// Version identifies the on-disk schema for future migrations.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the history file was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when a preview entry was most recently appended.
	UpdatedAt time.Time `json:"updated_at"`
	// Entries contains newest-first preview history records.
	Entries []StructuredFeedPreviewHistoryEntry `json:"entries"`
}

// LoadStructuredFeedPreviewHistory reads a preview-history document or returns an initialized empty document.
func LoadStructuredFeedPreviewHistory(path string) (StructuredFeedPreviewHistory, error) {
	doc := newStructuredFeedPreviewHistory()
	if strings.TrimSpace(path) == "" {
		return doc, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return doc, nil
	}
	if err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	doc.ensure()
	return doc, nil
}

// GetStructuredFeedPreviewHistory returns the persisted structured-feed preview history visible to the ingestor.
func (i *Ingestor) GetStructuredFeedPreviewHistory() (StructuredFeedPreviewHistory, error) {
	if i == nil {
		return newStructuredFeedPreviewHistory(), nil
	}
	return LoadStructuredFeedPreviewHistory(i.cfg.StructuredFeedPreviewHistoryFile)
}

// AppendStructuredFeedPreviewHistory appends one preview entry and persists the bounded history document.
func AppendStructuredFeedPreviewHistory(path string, maxEntries int, entry StructuredFeedPreviewHistoryEntry) (StructuredFeedPreviewHistory, error) {
	if strings.TrimSpace(path) == "" {
		return StructuredFeedPreviewHistory{}, errors.New("structured-feed preview history path is empty")
	}
	if maxEntries <= 0 {
		maxEntries = 200
	}
	doc, err := LoadStructuredFeedPreviewHistory(path)
	if err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	now := time.Now().UTC()
	entry.CreatedAt = now
	entry.ID = shortHash(entry.Kind+"|"+entry.Endpoint+"|"+entry.SampleFingerprint+"|"+now.Format(time.RFC3339Nano), 24)
	entry.SchemaPaths = normalizeSchemaPaths(entry.SchemaPaths)
	entry.SchemaDiff = schemaDiffForEntry(doc.Entries, entry)
	doc.Entries = append([]StructuredFeedPreviewHistoryEntry{entry}, doc.Entries...)
	if len(doc.Entries) > maxEntries {
		doc.Entries = doc.Entries[:maxEntries]
	}
	doc.UpdatedAt = now
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	if err := fileops.WriteFileAtomic(path, append(data, '\n'), 0o600); err != nil {
		return StructuredFeedPreviewHistory{}, err
	}
	return doc, nil
}

// structuredFeedHistoryEntry builds a persisted history entry from one live preview result.
func structuredFeedHistoryEntry(feed config.ForecastingStructuredFeed, preview StructuredFeedPreview) StructuredFeedPreviewHistoryEntry {
	return StructuredFeedPreviewHistoryEntry{
		FeedName:          strings.TrimSpace(feed.Name),
		Kind:              normalizeToken(nonEmpty(feed.Kind, "structured_feed"), 64),
		Endpoint:          preview.Endpoint,
		HTTPStatus:        preview.HTTPStatus,
		ValidationOK:      preview.Validation.OK,
		ItemCount:         preview.ItemCount,
		NormalizedCount:   preview.NormalizedCount,
		SampleFingerprint: preview.SampleFingerprint,
		SchemaPaths:       preview.SchemaPaths,
		SuggestedPaths:    preview.SuggestedPaths,
		PathChecks:        preview.PathChecks,
		LiveError:         preview.LiveError,
	}
}

// schemaDiffForEntry compares entry schema paths to the newest previous entry for the same feed key.
func schemaDiffForEntry(entries []StructuredFeedPreviewHistoryEntry, entry StructuredFeedPreviewHistoryEntry) StructuredFeedSchemaDiff {
	currentKey := structuredFeedHistoryKey(entry)
	for _, previous := range entries {
		if structuredFeedHistoryKey(previous) != currentKey {
			continue
		}
		added, removed := schemaPathDelta(previous.SchemaPaths, entry.SchemaPaths)
		return StructuredFeedSchemaDiff{PreviousID: previous.ID, PreviousAt: previous.CreatedAt, AddedPaths: added, RemovedPaths: removed, Changed: len(added) > 0 || len(removed) > 0}
	}
	return StructuredFeedSchemaDiff{}
}

// structuredFeedHistoryKey returns the stable comparison key for one preview entry.
func structuredFeedHistoryKey(entry StructuredFeedPreviewHistoryEntry) string {
	key := normalizeToken(entry.Kind+"|"+entry.FeedName+"|"+entry.Endpoint, 160)
	if key == "" {
		key = normalizeToken(entry.Endpoint, 160)
	}
	return key
}

// schemaPathDelta returns added and removed schema paths between two sorted path sets.
func schemaPathDelta(previous []string, current []string) ([]string, []string) {
	prevSet := map[string]struct{}{}
	currSet := map[string]struct{}{}
	for _, path := range normalizeSchemaPaths(previous) {
		prevSet[path] = struct{}{}
	}
	for _, path := range normalizeSchemaPaths(current) {
		currSet[path] = struct{}{}
	}
	added := make([]string, 0)
	removed := make([]string, 0)
	for path := range currSet {
		if _, ok := prevSet[path]; !ok {
			added = append(added, path)
		}
	}
	for path := range prevSet {
		if _, ok := currSet[path]; !ok {
			removed = append(removed, path)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return added, removed
}

// normalizeSchemaPaths trims, deduplicates, sorts, and bounds schema path lists before persistence.
func normalizeSchemaPaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}
		if len(path) > 240 {
			path = path[:240]
		}
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		result = append(result, path)
		if len(result) >= 256 {
			break
		}
	}
	sort.Strings(result)
	return result
}

// newStructuredFeedPreviewHistory returns an initialized empty preview-history document.
func newStructuredFeedPreviewHistory() StructuredFeedPreviewHistory {
	now := time.Now().UTC()
	return StructuredFeedPreviewHistory{Version: 1, CreatedAt: now, UpdatedAt: now, Entries: []StructuredFeedPreviewHistoryEntry{}}
}

// ensure initializes missing fields after JSON loading.
func (d *StructuredFeedPreviewHistory) ensure() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.CreatedAt.IsZero() {
		d.CreatedAt = time.Now().UTC()
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = d.CreatedAt
	}
	if d.Entries == nil {
		d.Entries = []StructuredFeedPreviewHistoryEntry{}
	}
	for index := range d.Entries {
		d.Entries[index].SchemaPaths = normalizeSchemaPaths(d.Entries[index].SchemaPaths)
	}
}
