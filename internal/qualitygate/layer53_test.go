package qualitygate

import (
	"testing"
	"time"
)

func TestLayer53Ed25519VerificationRequiresTrustedRootWhenConfigured(t *testing.T) {
	keyPair, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateEd25519KeyPair failed: %v", err)
	}
	content := []byte("quality-artifact\n")
	signature, err := SignContentWithAlgorithm(content, keyPair.PrivateKeyBase64, "", SignatureAlgorithmEd25519)
	if err != nil {
		t.Fatalf("SignContentWithAlgorithm failed: %v", err)
	}
	root := BuildTrustRoot(keyPair.PublicKeyBase64, "ci", "quality", 30)
	root.NotBefore = signature.SignedAt.Add(-time.Second)
	report := VerifyArtifactSignature(SignatureVerificationRequest{Content: content, Signature: signature, Policy: ProvenancePolicy{RequireTrustedRoot: true, TrustRoots: []TrustRoot{root}}})
	if !report.Verified || !report.PolicyAccepted || !report.TrustRootMatched {
		t.Fatalf("expected trusted signature verification success: %#v", report)
	}
	otherKey, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateEd25519KeyPair failed: %v", err)
	}
	untrusted := VerifyArtifactSignature(SignatureVerificationRequest{Content: content, Signature: signature, Policy: ProvenancePolicy{RequireTrustedRoot: true, TrustRoots: []TrustRoot{BuildTrustRoot(otherKey.PublicKeyBase64, "other", "quality", 30)}}})
	if untrusted.PolicyAccepted || !untrusted.Blocking {
		t.Fatalf("expected trust-root mismatch to block: %#v", untrusted)
	}
}

func TestLayer53VerificationDetectsDigestMismatch(t *testing.T) {
	keyPair, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateEd25519KeyPair failed: %v", err)
	}
	content := []byte("quality-artifact\n")
	signature, err := SignContentWithAlgorithm(content, keyPair.PrivateKeyBase64, "wrong", SignatureAlgorithmEd25519)
	if err != nil {
		t.Fatalf("SignContentWithAlgorithm failed: %v", err)
	}
	report := VerifyArtifactSignature(SignatureVerificationRequest{Content: content, Signature: signature, PublicKeyBase64: keyPair.PublicKeyBase64, Policy: ProvenancePolicy{AllowedAlgorithms: []string{SignatureAlgorithmEd25519}}})
	if report.PolicyAccepted || !report.Blocking {
		t.Fatalf("expected digest mismatch to block: %#v", report)
	}
}
