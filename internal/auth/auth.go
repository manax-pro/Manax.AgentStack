package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"manax/agent-stack/internal/config"
)

// ErrNoKeys indicates that authentication is enabled but no accepted key material was supplied.
var ErrNoKeys = errors.New("authentication is enabled but no API keys or key hashes are configured")

// Result describes how a request was authenticated.
type Result struct {
	// Authenticated is true when a valid session cookie or API key was accepted.
	Authenticated bool
	// Principal is the authenticated username associated with the accepted credential.
	Principal string
	// Method identifies the accepted mechanism, such as cookie or api_key.
	Method string
}

// RateLimitDecision describes whether a credential attempt should be delayed before verification.
type RateLimitDecision struct {
	// Limited is true when the caller exceeded the configured failure allowance.
	Limited bool
	// RetryAfter is the remaining duration until the caller can try again.
	RetryAfter time.Duration
}

// failureBucket stores failed authentication attempts for one client-derived key.
type failureBucket struct {
	// windowStart is the beginning of the fixed rolling failure window.
	windowStart time.Time
	// failures counts rejected attempts in the active window.
	failures int
}

// Manager verifies API keys, issues signed browser sessions, and validates session cookies.
type Manager struct {
	// cfg contains route, username, header, and session lifetime settings.
	cfg config.AuthConfig
	// digests stores lowercase SHA-256 hex digests of all accepted API keys.
	digests []string
	// signingKey is derived from accepted key material and signs session cookies without persisting a second secret.
	signingKey []byte
	// failuresMu serializes in-memory rate-limit state for failed browser and API authentication attempts.
	failuresMu sync.Mutex
	// failures stores one fixed-window failure counter per client-derived rate-limit key.
	failures map[string]failureBucket
}

// NewManager creates an authentication manager from config, environment, and optional private key files.
func NewManager(cfg config.AuthConfig) (*Manager, error) {
	if !cfg.Enabled {
		return &Manager{cfg: cfg, failures: make(map[string]failureBucket)}, nil
	}
	digests, err := loadDigests(cfg)
	if err != nil {
		return nil, err
	}
	if len(digests) == 0 {
		return nil, ErrNoKeys
	}
	seed := strings.Join(digests, "\n") + "\n" + cfg.Username + "\n" + cfg.CookieName
	sum := sha256.Sum256([]byte(seed))
	return &Manager{cfg: cfg, digests: digests, signingKey: sum[:], failures: make(map[string]failureBucket)}, nil
}

// Config returns the normalized authentication configuration used by this manager.
func (m *Manager) Config() config.AuthConfig {
	return m.cfg
}

// AuthenticateRequest validates either a browser session cookie or the configured API-key header.
func (m *Manager) AuthenticateRequest(request *http.Request) Result {
	if m == nil || !m.cfg.Enabled {
		return Result{Authenticated: true, Principal: "anonymous", Method: "disabled"}
	}
	if m.ValidSession(request) {
		return Result{Authenticated: true, Principal: m.cfg.Username, Method: "cookie"}
	}
	if m.ValidAPIKey(request.Header.Get(m.cfg.HeaderName)) {
		return Result{Authenticated: true, Principal: m.cfg.Username, Method: "api_key"}
	}
	return Result{}
}

// ValidAPIKey reports whether rawKey matches one of the configured SHA-256 digests.
func (m *Manager) ValidAPIKey(rawKey string) bool {
	if m == nil || !m.cfg.Enabled {
		return true
	}
	rawKey = strings.TrimSpace(rawKey)
	if rawKey == "" || strings.ContainsAny(rawKey, "\r\n") {
		return false
	}
	for _, digest := range m.digests {
		if config.EqualSecretDigest(rawKey, digest) {
			return true
		}
	}
	return false
}

// IssueSessionCookie creates a signed HTTP-only session cookie for a successfully authenticated browser user.
func (m *Manager) IssueSessionCookie(now time.Time) (*http.Cookie, error) {
	if m == nil || !m.cfg.Enabled {
		return nil, errors.New("cannot issue a session cookie when authentication is disabled")
	}
	expires := now.UTC().Add(time.Duration(m.cfg.SessionTTLHours) * time.Hour)
	payload := fmt.Sprintf("%s|%d", m.cfg.Username, expires.Unix())
	signature := m.sign(payload)
	value := base64.RawURLEncoding.EncodeToString([]byte(payload + "|" + signature))
	return &http.Cookie{
		Name:     m.cfg.CookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(expires.Sub(now.UTC()).Seconds()),
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}, nil
}

// ClearSessionCookie creates an expired cookie that removes the browser session.
func (m *Manager) ClearSessionCookie() *http.Cookie {
	name := "manax_session"
	if m != nil && m.cfg.CookieName != "" {
		name = m.cfg.CookieName
	}
	return &http.Cookie{Name: name, Value: "", Path: "/", Expires: time.Unix(0, 0), MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
}

// ValidSession reports whether request carries a correctly signed, unexpired browser session cookie.
func (m *Manager) ValidSession(request *http.Request) bool {
	if m == nil || !m.cfg.Enabled {
		return true
	}
	cookie, err := request.Cookie(m.cfg.CookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil {
		return false
	}
	parts := strings.Split(string(decoded), "|")
	if len(parts) != 3 || parts[0] != m.cfg.Username {
		return false
	}
	expiresUnix, err := parseUnix(parts[1])
	if err != nil || time.Now().UTC().After(time.Unix(expiresUnix, 0)) {
		return false
	}
	payload := parts[0] + "|" + parts[1]
	expected := m.sign(payload)
	return hmac.Equal([]byte(expected), []byte(parts[2]))
}

// RateLimit checks whether a client-derived key has exceeded the configured failed-attempt window.
func (m *Manager) RateLimit(key string, now time.Time) RateLimitDecision {
	if m == nil || !m.cfg.Enabled || m.cfg.LoginRateLimitMaxFailures <= 0 || m.cfg.LoginRateLimitWindowSeconds <= 0 {
		return RateLimitDecision{}
	}
	key = strings.TrimSpace(key)
	if key == "" {
		key = "unknown"
	}
	window := time.Duration(m.cfg.LoginRateLimitWindowSeconds) * time.Second
	m.failuresMu.Lock()
	defer m.failuresMu.Unlock()
	bucket := m.failures[key]
	if bucket.windowStart.IsZero() || now.Sub(bucket.windowStart) >= window {
		return RateLimitDecision{}
	}
	if bucket.failures < m.cfg.LoginRateLimitMaxFailures {
		return RateLimitDecision{}
	}
	return RateLimitDecision{Limited: true, RetryAfter: window - now.Sub(bucket.windowStart)}
}

// RecordFailure increments the fixed-window failure counter for a client-derived authentication key.
func (m *Manager) RecordFailure(key string, now time.Time) {
	if m == nil || !m.cfg.Enabled || m.cfg.LoginRateLimitMaxFailures <= 0 || m.cfg.LoginRateLimitWindowSeconds <= 0 {
		return
	}
	key = strings.TrimSpace(key)
	if key == "" {
		key = "unknown"
	}
	window := time.Duration(m.cfg.LoginRateLimitWindowSeconds) * time.Second
	m.failuresMu.Lock()
	defer m.failuresMu.Unlock()
	bucket := m.failures[key]
	if bucket.windowStart.IsZero() || now.Sub(bucket.windowStart) >= window {
		bucket = failureBucket{windowStart: now}
	}
	bucket.failures++
	m.failures[key] = bucket
}

// RecordSuccess clears accumulated authentication failures for a client-derived key after a valid login or API-key use.
func (m *Manager) RecordSuccess(key string) {
	if m == nil || !m.cfg.Enabled {
		return
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	m.failuresMu.Lock()
	delete(m.failures, key)
	m.failuresMu.Unlock()
}

// UnsafeCookieRequestAllowed reports whether a cookie-authenticated unsafe method has same-origin evidence.
func (m *Manager) UnsafeCookieRequestAllowed(request *http.Request, result Result) bool {
	if m == nil || !m.cfg.Enabled || !m.cfg.RequireSameOriginUnsafeMethods || result.Method != "cookie" || isSafeMethod(request.Method) {
		return true
	}
	return sameOrigin(request)
}

// StripSensitiveHeaders removes the configured API-key header before forwarding accepted traffic upstream.
func (m *Manager) StripSensitiveHeaders(header http.Header) {
	if m == nil || !m.cfg.Enabled || !m.cfg.StripAPIKeyHeader {
		return
	}
	header.Del(m.cfg.HeaderName)
}

// sign returns a lowercase HMAC-SHA256 signature for payload.
func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.signingKey)
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// parseUnix parses a signed session Unix timestamp without accepting partial values.
func parseUnix(value string) (int64, error) {
	var parsed int64
	if _, err := fmt.Sscanf(value, "%d", &parsed); err != nil {
		return 0, err
	}
	if fmt.Sprintf("%d", parsed) != value {
		return 0, errors.New("invalid timestamp encoding")
	}
	return parsed, nil
}

// isSafeMethod reports whether an HTTP method is considered safe by RFC 9110 semantics.
func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}

// sameOrigin accepts unsafe cookie-authenticated requests only when browser origin evidence matches the request host.
func sameOrigin(request *http.Request) bool {
	if request == nil {
		return false
	}
	host := canonicalHost(request.Host)
	if host == "" {
		return false
	}
	if origin := strings.TrimSpace(request.Header.Get("Origin")); origin != "" {
		parsed, err := url.Parse(origin)
		return err == nil && canonicalHost(parsed.Host) == host
	}
	if referer := strings.TrimSpace(request.Header.Get("Referer")); referer != "" {
		parsed, err := url.Parse(referer)
		return err == nil && canonicalHost(parsed.Host) == host
	}
	fetchSite := strings.ToLower(strings.TrimSpace(request.Header.Get("Sec-Fetch-Site")))
	return fetchSite == "same-origin" || fetchSite == "none"
}

// canonicalHost normalizes host values used in Origin, Referer, and Host comparison.
func canonicalHost(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return ""
	}
	if strings.HasSuffix(value, ".") {
		value = strings.TrimSuffix(value, ".")
	}
	return value
}

// loadDigests reads configured static hashes, environment keys, and private key-file material.
func loadDigests(cfg config.AuthConfig) ([]string, error) {
	seen := make(map[string]struct{})
	digests := make([]string, 0, len(cfg.APIKeyHashes))
	addDigest := func(value string) error {
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		if strings.ContainsAny(value, "\r\n") {
			return errors.New("one API key entry contains a newline inside a single token")
		}
		if strings.HasPrefix(strings.ToLower(value), "sha256:") {
			value = strings.TrimSpace(value[len("sha256:"):])
		} else if !config.IsSHA256HexDigest(value) {
			value = config.HashAPIKey(value)
		}
		if !config.IsSHA256HexDigest(value) {
			return errors.New("invalid API-key SHA-256 digest")
		}
		value = strings.ToLower(value)
		if _, ok := seen[value]; ok {
			return nil
		}
		seen[value] = struct{}{}
		digests = append(digests, value)
		return nil
	}
	for _, digest := range cfg.APIKeyHashes {
		if err := addDigest(digest); err != nil {
			return nil, err
		}
	}
	if env := os.Getenv(cfg.APIKeysEnv); strings.TrimSpace(env) != "" {
		for _, entry := range splitKeyMaterial(env) {
			if err := addDigest(entry); err != nil {
				return nil, err
			}
		}
	}
	if filePath := os.Getenv(cfg.APIKeysFileEnv); strings.TrimSpace(filePath) != "" {
		if err := config.ValidateSecretFile(filePath); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, err
		}
		for _, entry := range splitKeyMaterial(string(data)) {
			if err := addDigest(entry); err != nil {
				return nil, err
			}
		}
	}
	return digests, nil
}

// splitKeyMaterial accepts line-, comma-, and semicolon-separated secret material.
func splitKeyMaterial(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' || r == ',' || r == ';' })
	result := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field != "" {
			result = append(result, field)
		}
	}
	return result
}
