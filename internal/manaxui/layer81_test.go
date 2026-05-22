package manaxui

import (
	"strings"
	"testing"
)

// TestLayer81CrexsoftIsVisibleInDirectLiveUI verifies that the Crypto PWA no longer omits Crexsoft from the direct-live provider description.
func TestLayer81CrexsoftIsVisibleInDirectLiveUI(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Crexsoft", "manax-shell-v81", "manax-shell-v80"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("missing layer81 UI marker %q", want)
		}
	}
}
