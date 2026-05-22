package manaxui

import (
	"strings"
	"testing"
)

// TestLayer61CryptoOrderIntentSurfaceIsMounted verifies that the Crypto PWA exposes the guarded order-intent workflow.
func TestLayer61CryptoOrderIntentSurfaceIsMounted(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Exchange order intent staging", "/manax/api/crypto/order-intents", "provider_execution_profiles", "order-intent-preview", "order-intent-record", "manax-shell-v77"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer61 UI marker %q", want)
		}
	}
}
