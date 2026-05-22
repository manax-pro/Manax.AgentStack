package knowledgegraph

import (
	"strings"
	"testing"

	"manax/agent-stack/internal/people"
)

func TestGraphSnapshotExportImportFormats(t *testing.T) {
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Profession: "engineer", PrivacyPolicy: people.PrivacyPolicy{ReminderAllowed: true}}}}, 100, 100)
	jsonl, err := ExportWorkspace(workspace, SnapshotFormatJSONL)
	if err != nil {
		t.Fatalf("Export JSONL failed: %v", err)
	}
	if !strings.Contains(string(jsonl.Data), `"type":"node"`) || jsonl.FileExtension != "jsonl" {
		t.Fatalf("unexpected JSONL export: %#v %s", jsonl, string(jsonl.Data))
	}
	imported, err := DecodeWorkspaceSnapshot(jsonl.Data, SnapshotFormatJSONL)
	if err != nil {
		t.Fatalf("Decode JSONL failed: %v", err)
	}
	if len(imported.Nodes) != len(workspace.Nodes) || len(imported.Edges) != len(workspace.Edges) {
		t.Fatalf("imported graph shape mismatch: nodes %d/%d edges %d/%d", len(imported.Nodes), len(workspace.Nodes), len(imported.Edges), len(workspace.Edges))
	}
	graphml, err := ExportWorkspace(workspace, SnapshotFormatGraphML)
	if err != nil {
		t.Fatalf("Export GraphML failed: %v", err)
	}
	if !strings.Contains(string(graphml.Data), "<graphml") || !strings.Contains(string(graphml.Data), "Alice Smith") {
		t.Fatalf("unexpected GraphML export: %s", string(graphml.Data))
	}
	cypher, err := ExportWorkspace(workspace, SnapshotFormatCypher)
	if err != nil {
		t.Fatalf("Export Cypher failed: %v", err)
	}
	if !strings.Contains(string(cypher.Data), "MERGE (n:ManaxNode") || !strings.Contains(string(cypher.Data), "MANAX_REL") {
		t.Fatalf("unexpected Cypher export: %s", string(cypher.Data))
	}
}

func TestNeighborTextQueryResolvesLabel(t *testing.T) {
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Profession: "engineer"}}}, 100, 100)
	result := SearchWorkspace(workspace, SearchQuery{Text: "neighbors of Alice", Limit: 20})
	if len(result.Edges) == 0 {
		t.Fatalf("expected neighbor query to return incident edges: %#v", result)
	}
	if !strings.Contains(result.Explanation, "neighborhood=") {
		t.Fatalf("expected explanation to include resolved neighborhood: %s", result.Explanation)
	}
}
