package qualitygate

import (
	"testing"

	"manax/agent-stack/internal/people"
)

func TestLayer52Ed25519QualityArtifactVerifiesWithPublicKey(t *testing.T) {
	keyPair, err := GenerateEd25519KeyPair()
	if err != nil {
		t.Fatalf("GenerateEd25519KeyPair failed: %v", err)
	}
	workspace := people.Workspace{Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 0.9}}}
	artifact, err := BuildArtifact(ExportRequest{Format: ExportFormatJSON, IncludePeople: true, SigningKey: keyPair.PrivateKeyBase64, SignatureAlgorithm: SignatureAlgorithmEd25519}, &workspace, nil)
	if err != nil {
		t.Fatalf("BuildArtifact failed: %v", err)
	}
	if artifact.DetachedSignature == nil || artifact.DetachedSignature.SignatureBase64 == "" || artifact.DetachedSignature.PublicKeyBase64 == "" || artifact.DetachedSignature.KeyID == "" {
		t.Fatalf("expected Ed25519 detached signature: %#v", artifact.DetachedSignature)
	}
	if !VerifyDetachedSignatureWithPublicKey([]byte(artifact.Content), keyPair.PublicKeyBase64, *artifact.DetachedSignature) {
		t.Fatalf("expected Ed25519 signature verification to succeed")
	}
	if VerifyDetachedSignatureWithPublicKey([]byte(artifact.Content+"tamper"), keyPair.PublicKeyBase64, *artifact.DetachedSignature) {
		t.Fatalf("expected Ed25519 signature verification to fail after content tampering")
	}
}

func TestLayer52UnsupportedQualitySignatureAlgorithmFails(t *testing.T) {
	workspace := people.Workspace{Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson}}}
	_, err := BuildArtifact(ExportRequest{Format: ExportFormatJSON, IncludePeople: true, SigningKey: "secret", SignatureAlgorithm: "not-real"}, &workspace, nil)
	if err == nil {
		t.Fatalf("expected unsupported signature algorithm to fail")
	}
}
