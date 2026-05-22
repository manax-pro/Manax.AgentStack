package manaxui

import (
	"strings"
	"testing"
)

// TestLayer91CryptoUIExposesStructuredMetadataConformanceCorrelationAndSimulation verifies the new backend surfaces are represented in PWA markup.
func TestLayer91CryptoUIExposesStructuredMetadataConformanceCorrelationAndSimulation(t *testing.T) {
	haystack := cryptoTemplate + cryptoPageJS + serviceWorkerJS
	for _, want := range []string{"Structured exchange metadata", "/manax/api/crypto/symbol-metadata", "/manax/api/crypto/conformance", "/manax/api/crypto/audit-correlations", "/manax/api/crypto/auto-trading-simulation", "/manax/api/crypto/portfolio-reconciliation", "manax-shell-v91"} {
		if !strings.Contains(haystack, want) {
			t.Fatalf("expected UI marker %q", want)
		}
	}
}
