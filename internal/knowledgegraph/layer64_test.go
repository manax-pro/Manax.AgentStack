package knowledgegraph

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer64EffectiveViewReviewShowsCorrectionChain(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	base := Node{ID: "node-alice", Kind: NodePerson, Label: "Alice", SourceIDs: []string{"record-alice"}, CreatedAt: now, UpdatedAt: now}
	workspace, err := store.ImportSnapshot(mustGraphJSON(t, Workspace{Version: 3, CreatedAt: now, UpdatedAt: now, Nodes: []Node{base}}), SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	if len(workspace.Nodes) != 1 {
		t.Fatalf("expected imported base node: %+v", workspace)
	}
	_, correction, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationUpsert, Target: GraphCorrectionTargetNode, TargetID: base.ID, Node: &Node{ID: base.ID, Kind: NodePerson, Label: "Alice Cooper"}, Reason: "display disambiguation", Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase})
	if err != nil {
		t.Fatalf("ApplyCorrection failed: %v", err)
	}
	if correction.PreviousNode == nil || correction.PreviousNode.Label != "Alice" {
		t.Fatalf("previous projection node was not preserved: %+v", correction)
	}
	review, err := store.EffectiveViewReview(20)
	if err != nil {
		t.Fatalf("EffectiveViewReview failed: %v", err)
	}
	if review.CorrectionCount != 1 || review.ByChange[EffectiveChangeNodeReplaced] != 1 || len(review.Steps) != 1 {
		t.Fatalf("unexpected review summary: %+v", review)
	}
	step := review.Steps[0]
	if step.PreviousNode == nil || step.PreviousNode.Label != "Alice" || step.EffectiveNode == nil || step.EffectiveNode.Label != "Alice Cooper" {
		t.Fatalf("unexpected review step: %+v", step)
	}
}

func TestLayer64EffectiveViewReviewShowsTombstone(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	base := Node{ID: "node-temporary", Kind: NodeOntologyFacet, Label: "Temporary", CreatedAt: now, UpdatedAt: now}
	if _, err := store.ImportSnapshot(mustGraphJSON(t, Workspace{Version: 3, CreatedAt: now, UpdatedAt: now, Nodes: []Node{base}}), SnapshotFormatJSON); err != nil {
		t.Fatalf("ImportSnapshot failed: %v", err)
	}
	if _, _, err := store.ApplyCorrection(GraphCorrection{Operation: GraphCorrectionOperationDelete, Target: GraphCorrectionTargetNode, TargetID: base.ID, Reason: "remove noisy projection", Confirmed: true, ConfirmationPhrase: GraphCorrectionConfirmationPhrase}); err != nil {
		t.Fatalf("ApplyCorrection failed: %v", err)
	}
	review, err := store.EffectiveViewReview(20)
	if err != nil {
		t.Fatalf("EffectiveViewReview failed: %v", err)
	}
	if review.ByChange[EffectiveChangeNodeDeleted] != 1 || review.AutoProjectionNodes != 1 || review.EffectiveNodes != 0 {
		t.Fatalf("unexpected tombstone review: %+v", review)
	}
}

func mustGraphJSON(t *testing.T, workspace Workspace) []byte {
	t.Helper()
	result, err := ExportWorkspace(workspace, SnapshotFormatJSON)
	if err != nil {
		t.Fatalf("ExportWorkspace failed: %v", err)
	}
	return result.Data
}
