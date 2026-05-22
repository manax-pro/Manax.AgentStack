package forecasting

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// EntityAliasDocument stores operator-editable alias groups for cross-source entity resolution.
type EntityAliasDocument struct {
	// Version identifies the alias-file schema for future migrations.
	Version int `json:"version"`
	// UpdatedAt is the UTC time when the alias file was most recently written.
	UpdatedAt time.Time `json:"updated_at"`
	// Aliases contains canonical entity groups.
	Aliases []config.ForecastingEntityAlias `json:"aliases"`
}

// EntityResolution contains the canonical subject and tags for one alias match.
type EntityResolution struct {
	// Canonical is the canonical display subject selected for the matched alias.
	Canonical string
	// Tags contains optional normalized signals attached to matching observations.
	Tags []string
}

// EntityResolver canonicalizes provider-specific entity names before clustering and deduplication.
type EntityResolver struct {
	// lookup maps normalized aliases and canonical names to canonical resolution records.
	lookup map[string]EntityResolution
}

// LoadEntityAliasDocument reads a JSON alias document or returns an empty initialized document.
func LoadEntityAliasDocument(path string) (EntityAliasDocument, error) {
	doc := newEntityAliasDocument()
	if strings.TrimSpace(path) == "" {
		return doc, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return doc, nil
	}
	if err != nil {
		return EntityAliasDocument{}, err
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return EntityAliasDocument{}, err
	}
	doc.ensure()
	return doc, nil
}

// SaveEntityAliasDocument writes a JSON alias document with private permissions.
func SaveEntityAliasDocument(path string, doc EntityAliasDocument) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("forecasting entity alias file path is empty")
	}
	doc.ensure()
	doc.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// GetEntityAliases returns the runtime entity-alias document visible to this ingestor.
func (i *Ingestor) GetEntityAliases() (EntityAliasDocument, error) {
	if i == nil {
		return newEntityAliasDocument(), nil
	}
	return LoadEntityAliasDocument(i.cfg.EntityAliasesFile)
}

// SaveEntityAliases replaces the runtime entity-alias document used by future ingestion runs.
func (i *Ingestor) SaveEntityAliases(doc EntityAliasDocument) (EntityAliasDocument, error) {
	if i == nil {
		return EntityAliasDocument{}, errors.New("forecasting ingestor is disabled")
	}
	if err := SaveEntityAliasDocument(i.cfg.EntityAliasesFile, doc); err != nil {
		return EntityAliasDocument{}, err
	}
	return LoadEntityAliasDocument(i.cfg.EntityAliasesFile)
}

// NewEntityResolver builds a canonicalization map from static config and runtime alias files.
func NewEntityResolver(cfg config.ForecastingConfig) EntityResolver {
	groups := append([]config.ForecastingEntityAlias{}, cfg.EntityAliases...)
	if cfg.EntityLinking.Enabled {
		groups = append(groups, builtinMultilingualAliases()...)
	}
	if doc, err := LoadEntityAliasDocument(cfg.EntityAliasesFile); err == nil {
		groups = append(groups, doc.Aliases...)
	}
	lookup := make(map[string]EntityResolution, len(groups)*3)
	for _, group := range groups {
		canonical := strings.TrimSpace(group.Canonical)
		if canonical == "" {
			continue
		}
		resolution := EntityResolution{Canonical: canonical, Tags: normalizeSignals(group.Tags)}
		keys := append([]string{canonical}, group.Aliases...)
		for _, key := range keys {
			key = entityKey(key)
			if key == "" {
				continue
			}
			lookup[key] = resolution
		}
	}
	return EntityResolver{lookup: lookup}
}

// Resolve returns the canonical entity for value when an exact or contained alias match exists.
func (r EntityResolver) Resolve(value string) (EntityResolution, bool) {
	if len(r.lookup) == 0 {
		return EntityResolution{}, false
	}
	key := entityKey(value)
	if key == "" {
		return EntityResolution{}, false
	}
	if resolution, ok := r.lookup[key]; ok {
		return resolution, true
	}
	keys := make([]string, 0, len(r.lookup))
	for alias := range r.lookup {
		keys = append(keys, alias)
	}
	sort.SliceStable(keys, func(left int, right int) bool { return len(keys[left]) > len(keys[right]) })
	bestAlias := ""
	bestScore := 0.0
	for _, alias := range keys {
		if len(alias) < 4 {
			continue
		}
		if strings.Contains(key, alias) || strings.Contains(alias, key) {
			return r.lookup[alias], true
		}
		if score := entityTokenOverlapScore(key, alias); score > bestScore {
			bestScore = score
			bestAlias = alias
		}
	}
	if bestScore >= 0.72 && bestAlias != "" {
		return r.lookup[bestAlias], true
	}
	return EntityResolution{}, false
}

// applyEntityResolution canonicalizes observation subjects before calibration, clustering, and persistence.
func (i *Ingestor) applyEntityResolution(observations []SourceObservation) []SourceObservation {
	if len(observations) == 0 {
		return observations
	}
	resolver := NewEntityResolver(i.activeConfig())
	if len(resolver.lookup) == 0 {
		return observations
	}
	for index, observation := range observations {
		resolution, ok := resolver.Resolve(observation.Subject)
		if !ok {
			resolution, ok = resolver.Resolve(observation.Title)
		}
		if !ok || strings.TrimSpace(resolution.Canonical) == "" || resolution.Canonical == observation.Subject {
			continue
		}
		prefix := normalizeToken(observation.Kind, 64)
		observation.Subject = resolution.Canonical
		if prefix != "" {
			observation.DedupKey = prefix + ":" + normalizeDedupeKey(resolution.Canonical)
		}
		observation.Signals = append(observation.Signals, "entity_resolved")
		observation.Signals = append(observation.Signals, resolution.Tags...)
		observation.Signals = normalizeSignals(observation.Signals)
		observation.Fingerprint = shortHash(observation.Fingerprint+"|entity:"+resolution.Canonical, 24)
		observations[index] = observation
	}
	return observations
}

// entityTokenOverlapScore computes a conservative token-overlap score for alias matching across minor wording differences.
func entityTokenOverlapScore(left string, right string) float64 {
	leftTokens := entityTokens(left)
	rightTokens := entityTokens(right)
	if len(leftTokens) == 0 || len(rightTokens) == 0 {
		return 0
	}
	leftSet := make(map[string]struct{}, len(leftTokens))
	for _, token := range leftTokens {
		leftSet[token] = struct{}{}
	}
	matches := 0
	for _, token := range rightTokens {
		if _, ok := leftSet[token]; ok {
			matches++
		}
	}
	return float64(matches*2) / float64(len(leftTokens)+len(rightTokens))
}

// entityTokens splits a normalized entity key into meaningful tokens for fuzzy canonicalization.
func entityTokens(value string) []string {
	parts := strings.Split(entityKey(value), "-")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if len(part) < 3 || entityStopword(part) {
			continue
		}
		result = append(result, part)
	}
	return result
}

// entityStopword reports whether token is too generic to support entity matching.
func entityStopword(token string) bool {
	switch token {
	case "the", "and", "for", "with", "from", "news", "risk", "watch", "event", "events", "latest", "current":
		return true
	default:
		return false
	}
}

// newEntityAliasDocument returns an initialized empty alias document.
func newEntityAliasDocument() EntityAliasDocument {
	return EntityAliasDocument{Version: 1, UpdatedAt: time.Now().UTC(), Aliases: []config.ForecastingEntityAlias{}}
}

// ensure repairs missing fields after JSON loading or client submission.
func (d *EntityAliasDocument) ensure() {
	if d.Version == 0 {
		d.Version = 1
	}
	if d.UpdatedAt.IsZero() {
		d.UpdatedAt = time.Now().UTC()
	}
	if d.Aliases == nil {
		d.Aliases = []config.ForecastingEntityAlias{}
	}
}

// entityKey normalizes an entity label for alias lookup while preserving word boundaries.
func entityKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	previousDash := false
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
			previousDash = false
			continue
		}
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == ',' || r == '.' || r == ':' || r == '|' {
			if !previousDash && builder.Len() > 0 {
				builder.WriteByte('-')
			}
			previousDash = true
		}
	}
	return strings.Trim(builder.String(), "-")
}
