package qualitygate

import (
	"sort"
	"strings"
	"time"
)

// TrustRootRegistryInput describes operator-supplied trust roots and key-rotation expectations.
type TrustRootRegistryInput struct {
	// Roots contains Ed25519 public-key trust roots used to verify signed quality artifacts.
	Roots []TrustRoot `json:"roots,omitempty"`
	// RotationDays is the expected maximum key age before local rotation review is due.
	RotationDays int `json:"rotation_days,omitempty"`
	// CurrentKeyID is the key currently used by CI signing, when known.
	CurrentKeyID string `json:"current_key_id,omitempty"`
	// Now allows deterministic tests for rotation windows.
	Now time.Time `json:"now,omitempty"`
}

// TrustRootRegistryReport summarizes trust-root coverage, rotation status, and verification-readiness gaps.
type TrustRootRegistryReport struct {
	// GeneratedAt is the UTC time when the registry report was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Roots contains normalized trust roots sorted by key identifier.
	Roots []TrustRoot `json:"roots"`
	// CurrentKeyID is the normalized current signing key identifier when supplied.
	CurrentKeyID string `json:"current_key_id,omitempty"`
	// RotationDays is the bounded rotation-review window in days.
	RotationDays int `json:"rotation_days"`
	// CurrentRootTrusted reports whether CurrentKeyID matches one configured trust root.
	CurrentRootTrusted bool `json:"current_root_trusted"`
	// Warnings contains non-blocking registry hygiene findings.
	Warnings []string `json:"warnings,omitempty"`
	// Blockers contains findings that should fail a provenance CI gate.
	Blockers []string `json:"blockers,omitempty"`
	// Recommendations contains concrete next steps for key-management hardening.
	Recommendations []string `json:"recommendations"`
	// Explanation states the security boundary of the report.
	Explanation string `json:"explanation"`
}

// BuildTrustRootRegistryReport normalizes trust roots and reports rotation/provenance gaps.
func BuildTrustRootRegistryReport(input TrustRootRegistryInput) TrustRootRegistryReport {
	now := input.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	rotationDays := input.RotationDays
	if rotationDays <= 0 {
		rotationDays = 180
	}
	if rotationDays > 1095 {
		rotationDays = 1095
	}
	roots := normalizeTrustRootRegistry(input.Roots)
	currentKeyID := strings.TrimSpace(input.CurrentKeyID)
	report := TrustRootRegistryReport{GeneratedAt: now, Roots: roots, CurrentKeyID: currentKeyID, RotationDays: rotationDays, Explanation: "This registry is a local provenance control for signed Manax quality artifacts. It does not contact an external PKI and does not store private keys."}
	if len(roots) == 0 {
		report.Blockers = append(report.Blockers, "no_trust_roots_configured")
	}
	if currentKeyID != "" {
		for _, root := range roots {
			if root.KeyID == currentKeyID {
				report.CurrentRootTrusted = true
				break
			}
		}
		if !report.CurrentRootTrusted {
			report.Blockers = append(report.Blockers, "current_key_not_in_trust_roots")
		}
	}
	for _, root := range roots {
		if strings.TrimSpace(root.PublicKeyBase64) == "" {
			report.Blockers = append(report.Blockers, "trust_root_missing_public_key:"+root.KeyID)
		}
		if !root.NotAfter.IsZero() && now.After(root.NotAfter) {
			report.Blockers = append(report.Blockers, "trust_root_expired:"+root.KeyID)
		}
		if !root.NotBefore.IsZero() && now.Before(root.NotBefore) {
			report.Warnings = append(report.Warnings, "trust_root_not_yet_active:"+root.KeyID)
		}
		if root.NotAfter.IsZero() {
			report.Warnings = append(report.Warnings, "trust_root_without_not_after:"+root.KeyID)
		} else if now.Add(time.Duration(rotationDays) * 24 * time.Hour).After(root.NotAfter) {
			report.Warnings = append(report.Warnings, "trust_root_rotation_due:"+root.KeyID)
		}
	}
	report.Recommendations = trustRootRecommendations(report)
	return report
}

// normalizeTrustRootRegistry removes empty roots, assigns stable labels, and sorts roots for deterministic UI output.
func normalizeTrustRootRegistry(roots []TrustRoot) []TrustRoot {
	out := make([]TrustRoot, 0, len(roots))
	seen := map[string]struct{}{}
	for _, root := range roots {
		root.KeyID = strings.TrimSpace(root.KeyID)
		root.PublicKeyBase64 = strings.TrimSpace(root.PublicKeyBase64)
		if root.KeyID == "" && root.PublicKeyBase64 == "" {
			continue
		}
		if root.KeyID == "" {
			root.KeyID = "unnamed-" + root.PublicKeyBase64
		}
		if _, ok := seen[root.KeyID]; ok {
			continue
		}
		seen[root.KeyID] = struct{}{}
		out = append(out, root)
	}
	sort.SliceStable(out, func(i int, j int) bool { return out[i].KeyID < out[j].KeyID })
	return out
}

// trustRootRecommendations converts registry findings into concrete operational next steps.
func trustRootRecommendations(report TrustRootRegistryReport) []string {
	recommendations := []string{"Keep private Ed25519 quality-signing keys outside the repository and inject them through deployment secrets only."}
	if len(report.Blockers) > 0 {
		recommendations = append(recommendations, "Fix trust-root blockers before enabling require-trusted-root quality verification in CI.")
	}
	if len(report.Warnings) > 0 {
		recommendations = append(recommendations, "Schedule key-rotation review and add NotBefore/NotAfter windows for all trust roots.")
	}
	if len(report.Roots) > 0 && len(report.Blockers) == 0 {
		recommendations = append(recommendations, "Run quality-verify with --trust-roots and --require-trusted-root on every signed CI artifact.")
	}
	return recommendations
}
