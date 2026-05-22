package manaxui

import (
	"strings"
	"testing"
)

// TestLayer89AutoTradingUIShowsOpenOrderCapGuard verifies that the PWA explains the stricter open-order cap semantics.
func TestLayer89AutoTradingUIShowsOpenOrderCapGuard(t *testing.T) {
	for _, want := range []string{"max_open_orders blocks when the cap is already full", "auto-max-open", "manax-shell-v89", "manax-shell-v88"} {
		if !strings.Contains(cryptoTemplate+cryptoPageJS+serviceWorkerJS, want) {
			t.Fatalf("crypto UI or service worker is missing %q", want)
		}
	}
}
