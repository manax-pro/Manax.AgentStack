package auth

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestManagerAcceptsPrivateKeyFileAndIssuesSession verifies that the production file-backed API-key path can authenticate both API and browser traffic.
func TestManagerAcceptsPrivateKeyFileAndIssuesSession(t *testing.T) {
	cfg := config.Default().Auth
	keyFile := filepath.Join(t.TempDir(), "api-keys")
	if err := os.WriteFile(keyFile, []byte("unit-test-api-key-material-123456\n"), 0o600); err != nil {
		t.Fatalf("write key file failed: %v", err)
	}
	t.Setenv(cfg.APIKeysEnv, "")
	t.Setenv(cfg.APIKeysFileEnv, keyFile)

	manager, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	if !manager.ValidAPIKey("unit-test-api-key-material-123456") {
		t.Fatal("expected private file API key to be accepted")
	}

	cookie, err := manager.IssueSessionCookie(time.Now())
	if err != nil {
		t.Fatalf("IssueSessionCookie failed: %v", err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	request.AddCookie(cookie)
	if !manager.ValidSession(request) {
		t.Fatal("expected issued session cookie to validate")
	}
}

// TestManagerRejectsMissingKeyMaterial verifies that public deployments cannot accidentally start with authentication enabled and no accepted tokens.
func TestManagerRejectsMissingKeyMaterial(t *testing.T) {
	cfg := config.Default().Auth
	t.Setenv(cfg.APIKeysEnv, "")
	t.Setenv(cfg.APIKeysFileEnv, "")
	if _, err := NewManager(cfg); err == nil {
		t.Fatal("expected missing key material to be rejected")
	}
}

// TestManagerStripsAPIKeyHeader verifies accepted API keys are not forwarded to upstream Hermes WebUI when stripApiKeyHeader is enabled.
func TestManagerStripsAPIKeyHeader(t *testing.T) {
	cfg := config.Default().Auth
	cfg.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	header := make(http.Header)
	header.Set(cfg.HeaderName, "unit-test-api-key-material-abcdef")
	manager.StripSensitiveHeaders(header)
	if got := header.Get(cfg.HeaderName); got != "" {
		t.Fatalf("expected API key header to be stripped, got %q", got)
	}
}

// TestManagerRateLimitsFailedAttempts verifies fixed-window throttling after repeated rejected credentials.
func TestManagerRateLimitsFailedAttempts(t *testing.T) {
	cfg := config.Default().Auth
	cfg.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.LoginRateLimitWindowSeconds = 60
	cfg.LoginRateLimitMaxFailures = 2
	manager, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	now := time.Unix(1000, 0)
	key := "127.0.0.1|manax"
	if decision := manager.RateLimit(key, now); decision.Limited {
		t.Fatal("fresh key should not be limited")
	}
	manager.RecordFailure(key, now)
	manager.RecordFailure(key, now.Add(time.Second))
	if decision := manager.RateLimit(key, now.Add(2*time.Second)); !decision.Limited || decision.RetryAfter <= 0 {
		t.Fatalf("expected key to be limited, got %#v", decision)
	}
	manager.RecordSuccess(key)
	if decision := manager.RateLimit(key, now.Add(3*time.Second)); decision.Limited {
		t.Fatalf("successful authentication should clear limiter, got %#v", decision)
	}
}

// TestUnsafeCookieRequestRequiresSameOrigin verifies cookie sessions cannot drive unsafe cross-site writes through the gateway.
func TestUnsafeCookieRequestRequiresSameOrigin(t *testing.T) {
	cfg := config.Default().Auth
	cfg.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := NewManager(cfg)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	result := Result{Authenticated: true, Principal: "manax", Method: "cookie"}
	bad := httptest.NewRequest(http.MethodPost, "https://agent.manax.pro/api/chat/start", nil)
	bad.Host = "agent.manax.pro"
	bad.Header.Set("Origin", "https://evil.example")
	if manager.UnsafeCookieRequestAllowed(bad, result) {
		t.Fatal("cross-site unsafe cookie request should be blocked")
	}
	good := httptest.NewRequest(http.MethodPost, "https://agent.manax.pro/api/chat/start", nil)
	good.Host = "agent.manax.pro"
	good.Header.Set("Origin", "https://agent.manax.pro")
	if !manager.UnsafeCookieRequestAllowed(good, result) {
		t.Fatal("same-origin unsafe cookie request should be accepted")
	}
}
