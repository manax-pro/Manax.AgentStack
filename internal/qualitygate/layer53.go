package qualitygate

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

const (
	// ProvenanceFindingInfo identifies explanatory provenance-policy findings.
	ProvenanceFindingInfo = "info"
	// ProvenanceFindingWarning identifies non-blocking provenance-policy findings.
	ProvenanceFindingWarning = "warning"
	// ProvenanceFindingError identifies blocking provenance-policy findings.
	ProvenanceFindingError = "error"
)

// TrustRoot stores one public verification key accepted by a local CI provenance policy.
type TrustRoot struct {
	// KeyID is the non-secret public-key identifier expected in detached signature metadata.
	KeyID string `json:"key_id"`
	// Algorithm is the signature algorithm accepted for this trust root; currently Ed25519 is the public-key option.
	Algorithm string `json:"algorithm"`
	// PublicKeyBase64 is the base64-encoded Ed25519 public key used for verification.
	PublicKeyBase64 string `json:"public_key_base64"`
	// NotBefore is an optional UTC activation time for key-rotation policies.
	NotBefore time.Time `json:"not_before,omitempty"`
	// NotAfter is an optional UTC retirement time for key-rotation policies.
	NotAfter time.Time `json:"not_after,omitempty"`
	// Owner is an optional local label for the operator, workflow, or environment that owns the key.
	Owner string `json:"owner,omitempty"`
	// Purpose is an optional local label such as ci-quality-artifacts or release-provenance.
	Purpose string `json:"purpose,omitempty"`
}

// ProvenancePolicy describes local detached-signature requirements for quality artifacts.
type ProvenancePolicy struct {
	// RequireSignature blocks unsigned quality artifacts when true.
	RequireSignature bool `json:"require_signature"`
	// RequireTrustedRoot blocks signatures whose public key is not listed in TrustRoots.
	RequireTrustedRoot bool `json:"require_trusted_root"`
	// AllowedAlgorithms lists accepted signature algorithms. Empty defaults to Ed25519 only for public-key provenance.
	AllowedAlgorithms []string `json:"allowed_algorithms,omitempty"`
	// TrustRoots contains public keys accepted by the local verifier.
	TrustRoots []TrustRoot `json:"trust_roots,omitempty"`
	// MaxSignatureAgeHours is an optional freshness bound based on the signature timestamp.
	MaxSignatureAgeHours int `json:"max_signature_age_hours,omitempty"`
}

// ProvenanceFinding is one policy or cryptographic verification finding.
type ProvenanceFinding struct {
	// Code is a stable machine-readable finding identifier.
	Code string `json:"code"`
	// Severity is info, warning, or error.
	Severity string `json:"severity"`
	// Message explains the verification or policy result for operators.
	Message string `json:"message"`
}

// SignatureVerificationRequest contains artifact bytes, detached signature metadata, and optional policy inputs.
type SignatureVerificationRequest struct {
	// Content contains the exact quality artifact bytes that were signed.
	Content []byte `json:"-"`
	// Signature is the detached signature metadata loaded from the .sig.json file or API envelope.
	Signature DetachedSignature `json:"signature"`
	// PublicKeyBase64 optionally overrides the public key embedded in Signature for Ed25519 verification.
	PublicKeyBase64 string `json:"public_key_base64,omitempty"`
	// HMACSigningKey optionally supplies legacy shared-secret material for HMAC-SHA256 verification.
	HMACSigningKey string `json:"-"`
	// Policy contains local trust-root, freshness, and algorithm restrictions.
	Policy ProvenancePolicy `json:"policy,omitempty"`
}

// SignatureVerificationReport stores the complete local result of detached signature verification.
type SignatureVerificationReport struct {
	// Verified reports whether cryptographic signature verification succeeded.
	Verified bool `json:"verified"`
	// PolicyAccepted reports whether the verified signature also satisfies local provenance policy.
	PolicyAccepted bool `json:"policy_accepted"`
	// Blocking reports whether the artifact should fail the local CI gate.
	Blocking bool `json:"blocking"`
	// Algorithm is the normalized signature algorithm that was evaluated.
	Algorithm string `json:"algorithm"`
	// KeyID is the non-secret signing key identifier from the detached signature.
	KeyID string `json:"key_id,omitempty"`
	// DigestSHA256 is the digest calculated from the supplied artifact bytes.
	DigestSHA256 string `json:"digest_sha256"`
	// SignatureDigestSHA256 is the digest recorded in the detached signature metadata.
	SignatureDigestSHA256 string `json:"signature_digest_sha256,omitempty"`
	// TrustRootMatched reports whether a configured trust root matched the detached signature key.
	TrustRootMatched bool `json:"trust_root_matched"`
	// Findings contains cryptographic and policy diagnostics.
	Findings []ProvenanceFinding `json:"findings,omitempty"`
	// Explanation states the verification boundary for supply-chain provenance.
	Explanation string `json:"explanation"`
}

// VerifyArtifactSignature verifies artifact bytes against detached signature metadata and optional trust-root policy.
func VerifyArtifactSignature(request SignatureVerificationRequest) SignatureVerificationReport {
	policy := normalizeProvenancePolicy(request.Policy)
	algorithm := NormalizeSignatureAlgorithm(request.Signature.Algorithm)
	digest := sha256.Sum256(request.Content)
	digestHex := hex.EncodeToString(digest[:])
	report := SignatureVerificationReport{Algorithm: algorithm, KeyID: request.Signature.KeyID, DigestSHA256: digestHex, SignatureDigestSHA256: strings.TrimSpace(request.Signature.DigestSHA256), Explanation: "Signature verification proves artifact-byte integrity and local signing-key continuity. It does not verify external facts contained in the artifact and does not authorize provider actions."}
	if len(request.Content) == 0 {
		appendProvenanceFinding(&report, "empty_artifact", ProvenanceFindingError, "artifact content is empty")
	}
	if algorithm == "" || strings.TrimSpace(request.Signature.Algorithm) == "" {
		appendProvenanceFinding(&report, "signature_required", ProvenanceFindingError, "detached signature metadata is required")
		finalizeVerificationReport(&report)
		return report
	}
	if !algorithmAllowed(algorithm, policy.AllowedAlgorithms) {
		appendProvenanceFinding(&report, "algorithm_not_allowed", ProvenanceFindingError, "signature algorithm is not allowed by the local provenance policy")
	}
	if request.Signature.DigestSHA256 != "" && !strings.EqualFold(request.Signature.DigestSHA256, digestHex) {
		appendProvenanceFinding(&report, "digest_mismatch", ProvenanceFindingError, "detached signature digest does not match the supplied artifact bytes")
	}
	switch algorithm {
	case SignatureAlgorithmEd25519:
		verifyEd25519ArtifactSignature(request, policy, &report)
	case SignatureAlgorithmHMACSHA256:
		verifyHMACArtifactSignature(request, policy, &report)
	default:
		appendProvenanceFinding(&report, "unsupported_algorithm", ProvenanceFindingError, "signature algorithm is unsupported")
	}
	validateSignatureFreshness(request.Signature, policy, &report)
	finalizeVerificationReport(&report)
	return report
}

// LoadTrustRoots decodes a trust-root file containing either a JSON array or an object with a trust_roots field.
func LoadTrustRoots(data []byte) ([]TrustRoot, error) {
	var roots []TrustRoot
	if err := json.Unmarshal(data, &roots); err == nil {
		return normalizeTrustRoots(roots), nil
	}
	var envelope struct {
		TrustRoots []TrustRoot `json:"trust_roots"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return nil, err
	}
	return normalizeTrustRoots(envelope.TrustRoots), nil
}

// BuildTrustRoot creates one trust-root entry from a generated or operator-supplied public key.
func BuildTrustRoot(publicKeyBase64 string, owner string, purpose string, validForDays int) TrustRoot {
	publicKeyBase64 = strings.TrimSpace(publicKeyBase64)
	keyID := ""
	if publicKey, err := parseEd25519PublicKey(publicKeyBase64); err == nil {
		keyID = ed25519KeyID(publicKey)
	}
	root := TrustRoot{KeyID: keyID, Algorithm: SignatureAlgorithmEd25519, PublicKeyBase64: publicKeyBase64, Owner: strings.TrimSpace(owner), Purpose: strings.TrimSpace(purpose), NotBefore: time.Now().UTC()}
	if validForDays > 0 {
		root.NotAfter = root.NotBefore.Add(time.Duration(validForDays) * 24 * time.Hour)
	}
	return root
}

// normalizeProvenancePolicy supplies conservative defaults for signature verification.
func normalizeProvenancePolicy(policy ProvenancePolicy) ProvenancePolicy {
	if len(policy.AllowedAlgorithms) == 0 {
		policy.AllowedAlgorithms = []string{SignatureAlgorithmEd25519}
	}
	for index := range policy.AllowedAlgorithms {
		policy.AllowedAlgorithms[index] = NormalizeSignatureAlgorithm(policy.AllowedAlgorithms[index])
	}
	policy.TrustRoots = normalizeTrustRoots(policy.TrustRoots)
	if len(policy.TrustRoots) > 0 {
		policy.RequireTrustedRoot = true
	}
	return policy
}

// normalizeTrustRoots trims trust-root metadata and computes missing Ed25519 key identifiers.
func normalizeTrustRoots(roots []TrustRoot) []TrustRoot {
	result := make([]TrustRoot, 0, len(roots))
	seen := map[string]struct{}{}
	for _, root := range roots {
		root.Algorithm = NormalizeSignatureAlgorithm(root.Algorithm)
		if root.Algorithm == "" {
			root.Algorithm = SignatureAlgorithmEd25519
		}
		root.PublicKeyBase64 = strings.TrimSpace(root.PublicKeyBase64)
		root.KeyID = strings.TrimSpace(root.KeyID)
		if root.KeyID == "" && root.Algorithm == SignatureAlgorithmEd25519 {
			if publicKey, err := parseEd25519PublicKey(root.PublicKeyBase64); err == nil {
				root.KeyID = ed25519KeyID(publicKey)
			}
		}
		root.Owner = strings.TrimSpace(root.Owner)
		root.Purpose = strings.TrimSpace(root.Purpose)
		key := root.Algorithm + "|" + root.KeyID + "|" + root.PublicKeyBase64
		if root.PublicKeyBase64 == "" || key == "||" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, root)
	}
	return result
}

// verifyEd25519ArtifactSignature verifies Ed25519 bytes and applies trust-root checks.
func verifyEd25519ArtifactSignature(request SignatureVerificationRequest, policy ProvenancePolicy, report *SignatureVerificationReport) {
	publicKey := strings.TrimSpace(request.PublicKeyBase64)
	if publicKey == "" {
		publicKey = strings.TrimSpace(request.Signature.PublicKeyBase64)
	}
	matchedRoot := TrustRoot{}
	if len(policy.TrustRoots) > 0 {
		for _, root := range policy.TrustRoots {
			if root.Algorithm != SignatureAlgorithmEd25519 {
				continue
			}
			if root.KeyID != "" && request.Signature.KeyID != "" && root.KeyID != request.Signature.KeyID {
				continue
			}
			if publicKey != "" && root.PublicKeyBase64 != publicKey {
				continue
			}
			matchedRoot = root
			publicKey = root.PublicKeyBase64
			report.TrustRootMatched = true
			break
		}
		if !report.TrustRootMatched {
			appendProvenanceFinding(report, "trust_root_not_matched", ProvenanceFindingError, "Ed25519 signature key is not listed in the configured trust roots")
		}
	}
	if publicKey == "" {
		appendProvenanceFinding(report, "public_key_required", ProvenanceFindingError, "Ed25519 verification requires a public key from the signature, CLI flag, or trust root")
		return
	}
	if !matchedRoot.NotBefore.IsZero() && request.Signature.SignedAt.Before(matchedRoot.NotBefore) {
		appendProvenanceFinding(report, "signature_before_trust_root", ProvenanceFindingError, "signature timestamp is before the trust root activation time")
	}
	if !matchedRoot.NotAfter.IsZero() && request.Signature.SignedAt.After(matchedRoot.NotAfter) {
		appendProvenanceFinding(report, "signature_after_trust_root", ProvenanceFindingError, "signature timestamp is after the trust root retirement time")
	}
	if VerifyDetachedSignatureWithPublicKey(request.Content, publicKey, request.Signature) {
		report.Verified = true
		appendProvenanceFinding(report, "signature_verified", ProvenanceFindingInfo, "Ed25519 detached signature verified successfully")
	} else {
		appendProvenanceFinding(report, "signature_invalid", ProvenanceFindingError, "Ed25519 detached signature did not verify against the supplied artifact bytes")
	}
}

// verifyHMACArtifactSignature verifies legacy HMAC signatures and prevents them from satisfying public-key trust-root policies.
func verifyHMACArtifactSignature(request SignatureVerificationRequest, policy ProvenancePolicy, report *SignatureVerificationReport) {
	if policy.RequireTrustedRoot {
		appendProvenanceFinding(report, "hmac_not_public_key_provenance", ProvenanceFindingError, "HMAC signatures cannot satisfy a public-key trust-root policy")
	}
	if VerifyDetachedSignature(request.Content, request.HMACSigningKey, request.Signature) {
		report.Verified = true
		appendProvenanceFinding(report, "signature_verified", ProvenanceFindingInfo, "HMAC detached signature verified with the supplied local secret")
	} else {
		appendProvenanceFinding(report, "signature_invalid", ProvenanceFindingError, "HMAC detached signature did not verify with the supplied local secret")
	}
}

// validateSignatureFreshness checks optional maximum signature age after cryptographic verification.
func validateSignatureFreshness(signature DetachedSignature, policy ProvenancePolicy, report *SignatureVerificationReport) {
	if policy.MaxSignatureAgeHours <= 0 || signature.SignedAt.IsZero() {
		return
	}
	if time.Since(signature.SignedAt) > time.Duration(policy.MaxSignatureAgeHours)*time.Hour {
		appendProvenanceFinding(report, "signature_too_old", ProvenanceFindingError, "detached signature is older than the configured maximum age")
	}
}

// algorithmAllowed reports whether a normalized algorithm is accepted by the local policy.
func algorithmAllowed(algorithm string, allowed []string) bool {
	algorithm = NormalizeSignatureAlgorithm(algorithm)
	for _, item := range allowed {
		if NormalizeSignatureAlgorithm(item) == algorithm {
			return true
		}
	}
	return false
}

// appendProvenanceFinding appends one bounded provenance finding and updates blocking state.
func appendProvenanceFinding(report *SignatureVerificationReport, code string, severity string, message string) {
	if report == nil {
		return
	}
	severity = strings.TrimSpace(severity)
	if severity == "" {
		severity = ProvenanceFindingInfo
	}
	report.Findings = append(report.Findings, ProvenanceFinding{Code: strings.TrimSpace(code), Severity: severity, Message: strings.TrimSpace(message)})
	if severity == ProvenanceFindingError {
		report.Blocking = true
	}
}

// finalizeVerificationReport derives policy acceptance after all cryptographic and policy findings have been collected.
func finalizeVerificationReport(report *SignatureVerificationReport) {
	if report == nil {
		return
	}
	report.PolicyAccepted = report.Verified && !report.Blocking
}
