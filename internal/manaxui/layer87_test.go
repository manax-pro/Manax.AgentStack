package manaxui

import (
	"strings"
	"testing"
)

// TestLayer87AutoTradingUIExposesFreshPortfolioTimestampControls verifies the PWA shell reflects stricter portfolio freshness semantics.
func TestLayer87AutoTradingUIExposesFreshPortfolioTimestampControls(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"auto-stamp-portfolio", "stampPortfolioTimestamps", "Manual/live runs require explicit balance or position timestamps", "updated_at", "manax-shell-v87", "manax-shell-v86"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected Crypto UI to contain %q", want)
		}
	}
}
