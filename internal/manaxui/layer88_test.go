package manaxui

import (
	"strings"
	"testing"
)

// TestLayer88AutoTradingUIShowsNotionalGuard verifies that the PWA exposes the new notional-completeness guard to operators.
func TestLayer88AutoTradingUIShowsNotionalGuard(t *testing.T) {
	for _, want := range []string{"auto-notional-guard", "mark_prices or limit prices", "notional checks", "manax-shell-v88", "manax-shell-v87"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS, want) && !strings.Contains(serviceWorkerJS, want) {
			t.Fatalf("expected crypto UI or service worker to contain %q", want)
		}
	}
}
