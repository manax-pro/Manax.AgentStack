package knowledgegraph

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer63GraphCorrectionOverlaySurvivesPeopleRebuild(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	workspace, correction, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationUpsert, Target: GraphCorrectionTargetNode, Node: &Node{Kind: NodeOntologyFacet, Label: "Sanatorium rest"}, Reason: "operator display category", Actor: "test", Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase})
	if err != nil {
		t.Fatalf("ApplyCorrection failed: %v", err)
	}
	if correction.ID == "" || len(workspace.Corrections) != 1 || len(workspace.Nodes) != 1 {
		t.Fatalf("unexpected correction overlay state: correction=%+v workspace=%+v", correction, workspace)
	}
	rebuilt, err := store.RebuildFromPeople(emptyPeopleWorkspace())
	if err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	if len(rebuilt.Corrections) != 1 || len(rebuilt.Nodes) != 1 || rebuilt.Nodes[0].Label != "Sanatorium rest" {
		t.Fatalf("correction overlay was not preserved after rebuild: %+v", rebuilt)
	}
}

func TestLayer63GraphCorrectionRejectsSecretsAndRequiresApply(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationUpsert, Target: GraphCorrectionTargetNode, Node: &Node{Kind: NodePerson, Label: "Alice"}, Confirmed: true, ConfirmationPhrase: "WRONG"}); err == nil {
		t.Fatalf("expected confirmation error")
	}
	if _, _, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationUpsert, Target: GraphCorrectionTargetNode, Node: &Node{Kind: NodePerson, Label: "private key owner"}, Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase}); err == nil {
		t.Fatalf("expected secret hygiene error")
	}
}

func TestLayer63GraphCorrectionDeleteTombstoneSuppressesNode(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	node := Node{ID: "node-alice", Kind: NodePerson, Label: "Alice", CreatedAt: now, UpdatedAt: now}
	data, err := json.Marshal(Workspace{Version: 3, CreatedAt: now, UpdatedAt: now, Nodes: []Node{node}, Corrections: []GraphCorrection{{Operation: GraphCorrectionOperationDelete, Target: GraphCorrectionTargetNode, TargetID: node.ID, Reason: "incorrect projection", Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase}}})
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := store.ImportSnapshot(data, SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	if len(workspace.Nodes) != 0 || len(workspace.Corrections) != 1 {
		t.Fatalf("delete tombstone did not suppress node: %+v", workspace)
	}
	report := BuildGraphCorrectionReport(workspace)
	if report.Tombstones != 1 || report.Total != 1 {
		t.Fatalf("unexpected correction report: %+v", report)
	}
}

func TestLayer63DeleteCorrectionRemovesManualUpsertArtifacts(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	workspace, correction, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationUpsert, Target: GraphCorrectionTargetNode, Node: &Node{Kind: NodeOntologyFacet, Label: "Temporary category"}, Reason: "temporary", Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase})
	if err != nil {
		t.Fatalf("ApplyCorrection failed: %v", err)
	}
	if len(workspace.Nodes) != 1 {
		t.Fatalf("expected one manual node, got %+v", workspace.Nodes)
	}
	workspace, deleted, err := store.DeleteCorrection(correction.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteCorrection failed: deleted=%v err=%v", deleted, err)
	}
	if len(workspace.Nodes) != 0 || len(workspace.Corrections) != 0 {
		t.Fatalf("manual upsert artifacts were not removed: %+v", workspace)
	}
}

func emptyPeopleWorkspace() people.Workspace {
	now := time.Now().UTC()
	return people.Workspace{Version: 1, CreatedAt: now, UpdatedAt: now, Records: []people.PersonRecord{}}
}
