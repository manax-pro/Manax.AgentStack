package manaxui

import (
	"strings"
	"testing"
)

// TestLayer80AdditionalLiveExecutionProvidersAreVisible verifies that the Crypto PWA describes the extended direct-live provider set.
func TestLayer80AdditionalLiveExecutionProvidersAreVisible(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Upbit", "Bitget", "Crypto.com Exchange", "Bitfinex", "HTX/Huobi", "BTC-Trade UA", "Qutrade", "Garantex", "live-provider-account-id", "provider_account_id", "manax-shell-v80", "manax-shell-v79"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer80 UI marker %q", want)
		}
	}
}
