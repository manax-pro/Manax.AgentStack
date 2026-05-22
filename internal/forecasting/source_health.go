package forecasting

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/config"
)

// policiesBySource converts source policies to a deterministic lookup map keyed by adapter name.
func policiesBySource(policies []config.ForecastingSourcePolicy) map[string]config.ForecastingSourcePolicy {
	result := make(map[string]config.ForecastingSourcePolicy, len(policies))
	for _, policy := range policies {
		key := normalizeToken(policy.Source, 64)
		if key == "" {
			continue
		}
		policy.Source = key
		if policy.MaxAttempts <= 0 {
			policy.MaxAttempts = 1
		}
		if policy.BaseBackoffMillis <= 0 {
			policy.BaseBackoffMillis = 250
		}
		if policy.MaxBackoffSeconds <= 0 {
			policy.MaxBackoffSeconds = 30
		}
		result[key] = policy
	}
	return result
}

// cloneSourceHealth returns a deep-enough copy of source health diagnostics for status and persistence.
func cloneSourceHealth(health map[string]SourceHealthEntry) map[string]SourceHealthEntry {
	if len(health) == 0 {
		return map[string]SourceHealthEntry{}
	}
	result := make(map[string]SourceHealthEntry, len(health))
	for key, value := range health {
		if key == "" {
			key = value.Source
		}
		if key == "" {
			continue
		}
		result[key] = value
	}
	return result
}

// policyForSource returns an adapter-specific retry policy with conservative fallback defaults.
func (i *Ingestor) policyForSource(source string) config.ForecastingSourcePolicy {
	if i == nil {
		return config.ForecastingSourcePolicy{Source: source, MaxAttempts: 1, BaseBackoffMillis: 250, MaxBackoffSeconds: 30}
	}
	if policy, ok := i.policies[source]; ok {
		return policy
	}
	return config.ForecastingSourcePolicy{Source: source, MinIntervalSeconds: 1, MaxAttempts: 2, BaseBackoffMillis: 500, MaxBackoffSeconds: 30}
}

// waitForSourceWindow enforces persisted cooldowns and short per-source minimum intervals.
func (i *Ingestor) waitForSourceWindow(ctx context.Context, source string, policy config.ForecastingSourcePolicy) error {
	if i.sourceHealth == nil {
		i.sourceHealth = map[string]SourceHealthEntry{}
	}
	health := i.sourceHealth[source]
	now := time.Now().UTC()
	if !health.BackoffUntil.IsZero() && health.BackoffUntil.After(now) {
		return &SourceBackoffError{Source: source, Until: health.BackoffUntil}
	}
	if policy.MinIntervalSeconds <= 0 || health.LastRequestAt.IsZero() {
		return nil
	}
	nextAllowed := health.LastRequestAt.Add(time.Duration(policy.MinIntervalSeconds) * time.Second)
	if !nextAllowed.After(now) {
		return nil
	}
	delay := nextAllowed.Sub(now)
	if delay > 2*time.Second {
		return &SourceBackoffError{Source: source, Until: nextAllowed}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
		return nil
	}
}

// SourceBackoffError explains that a source is intentionally suppressed until a cooldown expires.
type SourceBackoffError struct {
	// Source is the adapter name whose cooldown is active.
	Source string
	// Until is the UTC time at which the source can be retried.
	Until time.Time
}

// Error formats a compact cooldown message suitable for audit logs and status output.
func (e *SourceBackoffError) Error() string {
	return "source " + e.Source + " is backed off until " + e.Until.UTC().Format(time.RFC3339)
}

// updateLastRequest stores the last request attempt time for interval enforcement.
func (i *Ingestor) updateLastRequest(source string, now time.Time) {
	if i.sourceHealth == nil {
		i.sourceHealth = map[string]SourceHealthEntry{}
	}
	health := i.sourceHealth[source]
	health.Source = source
	health.LastRequestAt = now.UTC()
	i.sourceHealth[source] = health
}

// recordSourceSuccess clears failure cooldowns after a successful upstream response.
func (i *Ingestor) recordSourceSuccess(source string, status int) {
	if i.sourceHealth == nil {
		i.sourceHealth = map[string]SourceHealthEntry{}
	}
	health := i.sourceHealth[source]
	health.Source = source
	health.LastHTTPStatus = status
	health.LastError = ""
	health.ConsecutiveFailures = 0
	health.BackoffUntil = time.Time{}
	i.sourceHealth[source] = health
}

// recordSourceFailure updates source health and computes a bounded cooldown after transient failures.
func (i *Ingestor) recordSourceFailure(source string, status int, err error, delay time.Duration, policy config.ForecastingSourcePolicy) {
	if i.sourceHealth == nil {
		i.sourceHealth = map[string]SourceHealthEntry{}
	}
	health := i.sourceHealth[source]
	health.Source = source
	health.LastHTTPStatus = status
	if err != nil {
		health.LastError = boundedString(err.Error(), 240)
	}
	health.ConsecutiveFailures++
	if delay <= 0 {
		delay = boundedRetryDelay(0, policy, health.ConsecutiveFailures)
	}
	maxDelay := time.Duration(policy.MaxBackoffSeconds) * time.Second
	if maxDelay > 0 && delay > maxDelay {
		delay = maxDelay
	}
	if delay > 0 && retryableStatus(status) {
		health.BackoffUntil = time.Now().UTC().Add(delay)
	}
	i.sourceHealth[source] = health
}

// captureRateLimitHeaders stores common X-RateLimit headers without coupling the code to one provider.
func (i *Ingestor) captureRateLimitHeaders(source string, header http.Header, now time.Time) {
	if i.sourceHealth == nil {
		i.sourceHealth = map[string]SourceHealthEntry{}
	}
	health := i.sourceHealth[source]
	health.Source = source
	if value := strings.TrimSpace(header.Get("X-RateLimit-Remaining")); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			health.RateLimitRemaining = parsed
		}
	}
	if value := strings.TrimSpace(header.Get("X-RateLimit-Reset")); value != "" {
		if unixSeconds, err := strconv.ParseInt(value, 10, 64); err == nil && unixSeconds > 0 {
			health.RateLimitResetAt = time.Unix(unixSeconds, 0).UTC()
		}
	}
	if health.RateLimitRemaining == 0 && !health.RateLimitResetAt.IsZero() && health.RateLimitResetAt.After(now) {
		health.BackoffUntil = health.RateLimitResetAt
	}
	i.sourceHealth[source] = health
}

// applySourceAuth attaches optional provider credentials without storing them in provenance or logs.
func (i *Ingestor) applySourceAuth(req *http.Request, source string) {
	cfg := i.activeConfig()
	switch source {
	case "crypto", "coingecko_global", "coingecko_trending", "coingecko_market_chart":
		if selection := i.selectCredential("coingecko_pro", cfg.CoinGeckoProAPIKeyEnv); selection != nil {
			req.Header.Set("x-cg-pro-api-key", selection.Value)
			i.recordCredentialUse(selection, 0)
			return
		}
		if selection := i.selectCredential("coingecko_demo", cfg.CoinGeckoDemoAPIKeyEnv); selection != nil {
			req.Header.Set("x-cg-demo-api-key", selection.Value)
			i.recordCredentialUse(selection, 0)
		}
	case "github_release", "github_activity":
		if selection := i.selectCredential("github_release", cfg.GitHubTokenEnv); selection != nil {
			req.Header.Set("Authorization", "Bearer "+selection.Value)
			i.recordCredentialUse(selection, 0)
		}
	}
}

// sourceSecret reads an optional API credential from an environment variable name.
func sourceSecret(envName string) string {
	envName = strings.TrimSpace(envName)
	if envName == "" {
		return ""
	}
	return strings.TrimSpace(os.Getenv(envName))
}

// parseRetryAfter interprets Retry-After as either seconds or an HTTP-date.
func parseRetryAfter(header http.Header, now time.Time) time.Duration {
	value := strings.TrimSpace(header.Get("Retry-After"))
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if parsed, err := http.ParseTime(value); err == nil && parsed.After(now) {
		return parsed.Sub(now)
	}
	return 0
}

// retryableStatus reports whether an upstream failure should be retried with backoff.
func retryableStatus(status int) bool {
	return status == 0 || status == http.StatusTooManyRequests || status == http.StatusForbidden || status == http.StatusRequestTimeout || status >= 500
}

// boundedRetryDelay computes an exponential retry delay capped by the source policy.
func boundedRetryDelay(retryAfter time.Duration, policy config.ForecastingSourcePolicy, attempt int) time.Duration {
	maxDelay := time.Duration(policy.MaxBackoffSeconds) * time.Second
	if retryAfter > 0 {
		if maxDelay > 0 && retryAfter > maxDelay {
			return maxDelay
		}
		return retryAfter
	}
	base := time.Duration(policy.BaseBackoffMillis) * time.Millisecond
	if base <= 0 {
		base = 250 * time.Millisecond
	}
	if attempt < 1 {
		attempt = 1
	}
	delay := base << (attempt - 1)
	if maxDelay > 0 && delay > maxDelay {
		return maxDelay
	}
	return delay
}

// sanitizeEndpoint removes credential-like query parameters from URLs before provenance or errors are persisted.
func sanitizeEndpoint(endpoint string) string {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return endpoint
	}
	query := parsed.Query()
	sensitive := map[string]struct{}{
		"access_token":    {},
		"apikey":          {},
		"api_key":         {},
		"appid":           {},
		"key":             {},
		"registrationkey": {},
		"token":           {},
	}
	for key := range query {
		if _, ok := sensitive[strings.ToLower(key)]; ok {
			query.Del(key)
		}
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// cloneCredentialUsage returns a copy of redacted credential quota counters for status and persistence.
func cloneCredentialUsage(usage map[string]CredentialUsageEntry) map[string]CredentialUsageEntry {
	if len(usage) == 0 {
		return map[string]CredentialUsageEntry{}
	}
	result := make(map[string]CredentialUsageEntry, len(usage))
	for key, value := range usage {
		if key == "" {
			key = credentialUsageKey(value.Source, value.CredentialID)
		}
		if strings.TrimSpace(key) == ":" || strings.TrimSpace(key) == "" {
			continue
		}
		result[key] = value
	}
	return result
}
