package manaxui

import (
	"strings"
	"testing"
)

func TestLayer82CryptoUIAdvertisesDuplicateSubmissionReservation(t *testing.T) {
	if !strings.Contains(cryptoPageJS, "duplicate-submission reservation") && !strings.Contains(cryptoTemplate, "duplicate-submission reservation") {
		t.Fatalf("crypto UI should mention the live execution reservation boundary")
	}
}

func TestLayer82ServiceWorkerCacheMarker(t *testing.T) {
	if !strings.Contains(serviceWorkerJS, "manax-shell-v82") {
		t.Fatalf("service worker cache marker was not bumped to v82")
	}
}
