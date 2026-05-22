package qualitygate

import (
	"strings"
	"testing"
	"time"
)

func TestLayer54TrustRootRegistryDetectsRotationAndCurrentRoot(t *testing.T) {
	now := time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC)
	report := BuildTrustRootRegistryReport(TrustRootRegistryInput{CurrentKeyID: "ci", RotationDays: 30, Now: now, Roots: []TrustRoot{{KeyID: "ci", Algorithm: SignatureAlgorithmEd25519, PublicKeyBase64: "abc", NotBefore: now.Add(-24 * time.Hour), NotAfter: now.Add(10 * 24 * time.Hour)}}})
	if !report.CurrentRootTrusted || len(report.Blockers) != 0 {
		t.Fatalf("expected trusted current root without blockers: %+v", report)
	}
	if !strings.Contains(strings.Join(report.Warnings, ","), "trust_root_rotation_due") {
		t.Fatalf("expected rotation warning: %+v", report)
	}
}

func TestLayer54TrustRootRegistryBlocksMissingRoots(t *testing.T) {
	report := BuildTrustRootRegistryReport(TrustRootRegistryInput{CurrentKeyID: "missing", Now: time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC)})
	if len(report.Blockers) == 0 || !strings.Contains(strings.Join(report.Blockers, ","), "no_trust_roots_configured") {
		t.Fatalf("expected no-root blocker: %+v", report)
	}
}
