package manaxui

import (
	"strings"
	"testing"
)

// TestLayer85CryptoUIAdvertisesAutoTradingIdempotencyControls verifies that duplicate-suppression controls are exposed in the Crypto PWA.
func TestLayer85CryptoUIAdvertisesAutoTradingIdempotencyControls(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"auto-idempotency", "auto-cooldown", "auto-reservation-timeout", "auto-allow-concurrent", "idempotency_key", "run_cooldown_seconds", "reservation_timeout_seconds"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer85 UI marker %q", want)
		}
	}
}

// TestLayer86CryptoUIAdvertisesPortfolioExposureControls verifies that cross-decision risk controls are exposed in the Crypto PWA.
func TestLayer86CryptoUIAdvertisesPortfolioExposureControls(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"auto-max-run-notional", "auto-max-portfolio-age", "auto-require-live-models", "max_run_notional", "max_portfolio_age_seconds", "require_live_readiness_models", "manax-shell-v86"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer86 UI marker %q", want)
		}
	}
}
