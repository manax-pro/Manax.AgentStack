package forecasting

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"manax/agent-stack/internal/config"
)

// CredentialUsageEntry stores local quota accounting for one provider credential without persisting the credential itself.
type CredentialUsageEntry struct {
	// Source is the normalized adapter name that used the credential.
	Source string `json:"source"`
	// CredentialID is a stable non-secret hash prefix of the credential value.
	CredentialID string `json:"credential_id"`
	// Label identifies where the credential came from, such as an environment variable or a token-file line.
	Label string `json:"label"`
	// MinuteWindowStartedAt is the UTC start of the current locally enforced minute window.
	MinuteWindowStartedAt time.Time `json:"minute_window_started_at,omitempty"`
	// MinuteUsed is the number of requests counted in the current minute window.
	MinuteUsed int `json:"minute_used,omitempty"`
	// HourWindowStartedAt is the UTC start of the current locally enforced hour window.
	HourWindowStartedAt time.Time `json:"hour_window_started_at,omitempty"`
	// HourUsed is the number of requests counted in the current hour window.
	HourUsed int `json:"hour_used,omitempty"`
	// DayWindowStartedAt is the UTC start of the current locally enforced day window.
	DayWindowStartedAt time.Time `json:"day_window_started_at,omitempty"`
	// DayUsed is the number of requests counted in the current day window.
	DayUsed int `json:"day_used,omitempty"`
	// MonthWindowStartedAt is the UTC start of the current locally enforced month window.
	MonthWindowStartedAt time.Time `json:"month_window_started_at,omitempty"`
	// MonthUsed is the number of requests counted in the current month window.
	MonthUsed int `json:"month_used,omitempty"`
	// LastUsedAt is the UTC time when this credential was most recently selected for an outbound request.
	LastUsedAt time.Time `json:"last_used_at,omitempty"`
	// LastHTTPStatus is the most recent HTTP status seen for a request using this credential.
	LastHTTPStatus int `json:"last_http_status,omitempty"`
	// ExhaustedUntil is the earliest UTC time when at least one locally enforced quota window will reopen.
	ExhaustedUntil time.Time `json:"exhausted_until,omitempty"`
}

// CredentialStatus summarizes one credential for WebUI diagnostics without exposing the secret value.
type CredentialStatus struct {
	// Source is the normalized adapter name that can use this credential.
	Source string `json:"source"`
	// CredentialID is a stable non-secret hash prefix of the credential value.
	CredentialID string `json:"credential_id"`
	// Label identifies the environment variable or token-file origin of the credential.
	Label string `json:"label"`
	// Available reports whether all locally enforced quota windows still have capacity.
	Available bool `json:"available"`
	// ExhaustedUntil is non-zero when local quota accounting has suppressed this credential.
	ExhaustedUntil time.Time `json:"exhausted_until,omitempty"`
	// MinuteUsed is the current minute-window usage counter.
	MinuteUsed int `json:"minute_used,omitempty"`
	// MinuteQuota is the configured minute quota for this credential pool.
	MinuteQuota int `json:"minute_quota,omitempty"`
	// HourUsed is the current hour-window usage counter.
	HourUsed int `json:"hour_used,omitempty"`
	// HourQuota is the configured hour quota for this credential pool.
	HourQuota int `json:"hour_quota,omitempty"`
	// DayUsed is the current day-window usage counter.
	DayUsed int `json:"day_used,omitempty"`
	// DayQuota is the configured day quota for this credential pool.
	DayQuota int `json:"day_quota,omitempty"`
	// MonthUsed is the current month-window usage counter.
	MonthUsed int `json:"month_used,omitempty"`
	// MonthQuota is the configured month quota for this credential pool.
	MonthQuota int `json:"month_quota,omitempty"`
	// LastHTTPStatus is the most recent HTTP status seen for this credential.
	LastHTTPStatus int `json:"last_http_status,omitempty"`
}

// credentialSelection represents one selected provider credential and the quota policy that governs it.
type credentialSelection struct {
	// Source is the normalized adapter name that will use the credential.
	Source string
	// CredentialID is a stable non-secret hash prefix of the credential value.
	CredentialID string
	// Label identifies the environment variable or token-file origin of the credential.
	Label string
	// Value is the secret token value and must never be persisted or logged.
	Value string
	// Pool contains locally enforced quota limits for the selected credential.
	Pool config.ForecastingCredentialPool
}

// credentialCandidate is one non-empty secret discovered from a configured provider pool.
type credentialCandidate struct {
	// Label identifies the operator-visible source of the credential.
	Label string
	// Value is the secret value loaded from environment or private token file.
	Value string
}

// credentialStatuses returns redacted credential-pool diagnostics for the status API.
func (i *Ingestor) credentialStatuses(now time.Time) []CredentialStatus {
	if i == nil {
		return nil
	}
	cfg := i.effectiveConfig()
	var statuses []CredentialStatus
	for _, pool := range cfg.CredentialPools {
		for _, candidate := range credentialCandidates(pool) {
			selection := credentialSelectionFromCandidate(pool, candidate)
			entry := i.credentialUsage[credentialUsageKey(selection.Source, selection.CredentialID)]
			entry = resetQuotaWindows(entry, now)
			exhaustedUntil := credentialExhaustedUntil(entry, selection.Pool, now)
			statuses = append(statuses, CredentialStatus{Source: selection.Source, CredentialID: selection.CredentialID, Label: selection.Label, Available: exhaustedUntil.IsZero(), ExhaustedUntil: exhaustedUntil, MinuteUsed: entry.MinuteUsed, MinuteQuota: pool.MinuteQuota, HourUsed: entry.HourUsed, HourQuota: pool.HourQuota, DayUsed: entry.DayUsed, DayQuota: pool.DayQuota, MonthUsed: entry.MonthUsed, MonthQuota: pool.MonthQuota, LastHTTPStatus: entry.LastHTTPStatus})
		}
	}
	return statuses
}

// selectCredential returns the first non-exhausted credential for source and falls back to an explicit legacy environment variable when configured.
func (i *Ingestor) selectCredential(source string, fallbackEnv string) *credentialSelection {
	if i == nil {
		return nil
	}
	source = normalizeToken(source, 64)
	now := time.Now().UTC()
	for _, pool := range i.activeConfig().CredentialPools {
		if normalizeToken(pool.Source, 64) != source {
			continue
		}
		for _, candidate := range credentialCandidates(pool) {
			selection := credentialSelectionFromCandidate(pool, candidate)
			entry := i.credentialUsage[credentialUsageKey(selection.Source, selection.CredentialID)]
			entry = resetQuotaWindows(entry, now)
			if credentialExhaustedUntil(entry, selection.Pool, now).IsZero() {
				return &selection
			}
		}
	}
	if value := sourceSecret(fallbackEnv); value != "" {
		pool := config.ForecastingCredentialPool{Source: source, EnvNames: []string{fallbackEnv}}
		selection := credentialSelectionFromCandidate(pool, credentialCandidate{Label: fallbackEnv, Value: value})
		entry := i.credentialUsage[credentialUsageKey(selection.Source, selection.CredentialID)]
		entry = resetQuotaWindows(entry, now)
		if credentialExhaustedUntil(entry, selection.Pool, now).IsZero() {
			return &selection
		}
	}
	return nil
}

// recordCredentialUse increments local quota windows for one credential immediately before or after an upstream request.
func (i *Ingestor) recordCredentialUse(selection *credentialSelection, status int) {
	if i == nil || selection == nil || selection.CredentialID == "" {
		return
	}
	if i.credentialUsage == nil {
		i.credentialUsage = map[string]CredentialUsageEntry{}
	}
	now := time.Now().UTC()
	key := credentialUsageKey(selection.Source, selection.CredentialID)
	entry := i.credentialUsage[key]
	entry.Source = selection.Source
	entry.CredentialID = selection.CredentialID
	entry.Label = selection.Label
	entry = resetQuotaWindows(entry, now)
	entry.MinuteUsed++
	entry.HourUsed++
	entry.DayUsed++
	entry.MonthUsed++
	entry.LastUsedAt = now
	entry.LastHTTPStatus = status
	entry.ExhaustedUntil = credentialExhaustedUntil(entry, selection.Pool, now)
	i.credentialUsage[key] = entry
}

// credentialCandidates expands one credential pool into non-empty token candidates from env vars, comma-separated env lists, and private token files.
func credentialCandidates(pool config.ForecastingCredentialPool) []credentialCandidate {
	var result []credentialCandidate
	seen := map[string]struct{}{}
	add := func(label string, value string) {
		label = strings.TrimSpace(label)
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		key := credentialID(value)
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		result = append(result, credentialCandidate{Label: label, Value: value})
	}
	for _, envName := range pool.EnvNames {
		if value := sourceSecret(envName); value != "" {
			add(envName, value)
		}
	}
	if list := sourceSecret(pool.ListEnvName); list != "" {
		for index, value := range strings.Split(list, ",") {
			add(pool.ListEnvName+":"+fmt.Sprint(index+1), value)
		}
	}
	if path := sourceSecret(pool.FileEnvName); path != "" {
		if data, err := os.ReadFile(path); err == nil {
			for index, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				label := pool.FileEnvName + ":" + fmt.Sprint(index+1)
				if parts := strings.SplitN(line, "=", 2); len(parts) == 2 {
					label = strings.TrimSpace(parts[0])
					line = strings.TrimSpace(parts[1])
				}
				add(label, line)
			}
		}
	}
	return result
}

// credentialSelectionFromCandidate converts one raw candidate into a redacted selection record.
func credentialSelectionFromCandidate(pool config.ForecastingCredentialPool, candidate credentialCandidate) credentialSelection {
	pool.Source = normalizeToken(pool.Source, 64)
	return credentialSelection{Source: pool.Source, CredentialID: credentialID(candidate.Value), Label: boundedString(candidate.Label, 160), Value: candidate.Value, Pool: pool}
}

// resetQuotaWindows rolls local quota counters when their UTC windows have expired.
func resetQuotaWindows(entry CredentialUsageEntry, now time.Time) CredentialUsageEntry {
	minuteStart := now.Truncate(time.Minute)
	if entry.MinuteWindowStartedAt.IsZero() || !entry.MinuteWindowStartedAt.Equal(minuteStart) {
		entry.MinuteWindowStartedAt = minuteStart
		entry.MinuteUsed = 0
	}
	hourStart := now.Truncate(time.Hour)
	if entry.HourWindowStartedAt.IsZero() || !entry.HourWindowStartedAt.Equal(hourStart) {
		entry.HourWindowStartedAt = hourStart
		entry.HourUsed = 0
	}
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if entry.DayWindowStartedAt.IsZero() || !entry.DayWindowStartedAt.Equal(dayStart) {
		entry.DayWindowStartedAt = dayStart
		entry.DayUsed = 0
	}
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	if entry.MonthWindowStartedAt.IsZero() || !entry.MonthWindowStartedAt.Equal(monthStart) {
		entry.MonthWindowStartedAt = monthStart
		entry.MonthUsed = 0
	}
	entry.ExhaustedUntil = time.Time{}
	return entry
}

// credentialExhaustedUntil reports the earliest future window reset that can make a credential selectable again.
func credentialExhaustedUntil(entry CredentialUsageEntry, pool config.ForecastingCredentialPool, now time.Time) time.Time {
	var until time.Time
	consider := func(limit int, used int, reset time.Time) {
		if limit <= 0 || used < limit || !reset.After(now) {
			return
		}
		if until.IsZero() || reset.Before(until) {
			until = reset
		}
	}
	consider(pool.MinuteQuota, entry.MinuteUsed, entry.MinuteWindowStartedAt.Add(time.Minute))
	consider(pool.HourQuota, entry.HourUsed, entry.HourWindowStartedAt.Add(time.Hour))
	consider(pool.DayQuota, entry.DayUsed, entry.DayWindowStartedAt.Add(24*time.Hour))
	consider(pool.MonthQuota, entry.MonthUsed, entry.MonthWindowStartedAt.AddDate(0, 1, 0))
	return until
}

// credentialUsageKey returns the map key for one credential usage record.
func credentialUsageKey(source string, credentialID string) string {
	return normalizeToken(source, 64) + ":" + credentialID
}

// credentialID returns a non-secret stable identifier for one API key or token.
func credentialID(value string) string {
	sum := sha256.Sum256([]byte(value))
	encoded := hex.EncodeToString(sum[:])
	return encoded[:16]
}
