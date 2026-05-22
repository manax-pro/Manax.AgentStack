package qualitygate

import (
	"testing"

	"manax/agent-stack/internal/people"
)

func TestLayer51SignedQualityArtifactVerifiesWithConfiguredKey(t *testing.T) {
	workspace := people.Workspace{Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 0.9}}}
	artifact, err := BuildArtifact(ExportRequest{Format: ExportFormatJSON, IncludePeople: true, SigningKey: "unit-test-secret"}, &workspace, nil)
	if err != nil {
		t.Fatalf("BuildArtifact failed: %v", err)
	}
	if artifact.DetachedSignature == nil || artifact.DetachedSignature.SignatureHex == "" || artifact.DetachedSignature.KeyHint == "" {
		t.Fatalf("expected detached signature: %#v", artifact.DetachedSignature)
	}
	if !VerifyDetachedSignature([]byte(artifact.Content), "unit-test-secret", *artifact.DetachedSignature) {
		t.Fatalf("expected detached signature verification to succeed")
	}
	if VerifyDetachedSignature([]byte(artifact.Content), "wrong-secret", *artifact.DetachedSignature) {
		t.Fatalf("expected detached signature verification to fail with wrong key")
	}
}
