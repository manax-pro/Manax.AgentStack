package qualitygate

import (
	"strings"
	"testing"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

func TestBuildArtifactEmitsJSONLQualityRows(t *testing.T) {
	peopleWorkspace := people.Workspace{Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Contacts: []people.ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: false}}, PrivacyPolicy: people.PrivacyPolicy{Sensitivity: "restricted", ExportAllowed: true}, Confidence: 0.6}}}
	graphWorkspace := knowledgegraph.Workspace{Nodes: []knowledgegraph.Node{{ID: "contact:bad", Kind: knowledgegraph.NodeContactChannel, Label: "alice@example.test"}}}
	artifact, err := BuildArtifact(ExportRequest{Format: ExportFormatJSONL, IncludePeople: true, IncludeGraph: true}, &peopleWorkspace, &graphWorkspace)
	if err != nil {
		t.Fatalf("BuildArtifact failed: %v", err)
	}
	if artifact.DigestSHA256 == "" || artifact.SizeBytes == 0 {
		t.Fatalf("missing artifact digest or size: %#v", artifact)
	}
	if !artifact.Summary.Blocking || artifact.Summary.PeopleErrors == 0 || artifact.Summary.GraphErrors == 0 {
		t.Fatalf("expected blocking summary: %#v", artifact.Summary)
	}
	for _, want := range []string{"quality_artifact", "people_quality_issue", "graph_quality_issue"} {
		if !strings.Contains(artifact.Content, want) {
			t.Fatalf("artifact content missing %q: %s", want, artifact.Content)
		}
	}
}
