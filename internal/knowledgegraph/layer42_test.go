package knowledgegraph

import (
	"testing"
	"time"
)

// TestLayer42ClusterProjectionBuildsMetaNodesAndBundles verifies that collapsed node kinds produce drill-down meta-nodes and aggregated edge bundles.
func TestLayer42ClusterProjectionBuildsMetaNodesAndBundles(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{Nodes: []Node{
		{ID: "person:alice", Kind: NodePerson, Label: "Alice", SourceIDs: []string{"p1"}, CreatedAt: now, UpdatedAt: now},
		{ID: "preference:rail", Kind: NodePreference, Label: "rail", SourceIDs: []string{"p1"}, CreatedAt: now, UpdatedAt: now},
		{ID: "preference:quiet", Kind: NodePreference, Label: "quiet", SourceIDs: []string{"p1"}, CreatedAt: now, UpdatedAt: now},
	}, Edges: []Edge{
		{ID: "e1", From: "person:alice", To: "preference:rail", Predicate: EdgeHasPreference, Weight: 0.7, Confidence: 0.8, CreatedAt: now, UpdatedAt: now},
		{ID: "e2", From: "person:alice", To: "preference:quiet", Predicate: EdgeHasPreference, Weight: 0.9, Confidence: 0.9, CreatedAt: now, UpdatedAt: now},
	}}
	projection := BuildClusterProjection(workspace, ClusterProjectionOptions{CollapseKinds: []string{NodePreference}})
	if len(projection.Clusters) != 1 || projection.Clusters[0].Count != 2 {
		t.Fatalf("expected one preference cluster with two source nodes, got %#v", projection.Clusters)
	}
	if len(projection.Bundles) != 1 || projection.Bundles[0].Count != 2 || projection.Bundles[0].Weight != 0.9 {
		t.Fatalf("expected one bundled preference edge, got %#v", projection.Bundles)
	}
	if len(projection.Edges) != 1 || projection.Edges[0].EvidenceCount != 2 {
		t.Fatalf("projected edge did not retain bundle count: %#v", projection.Edges)
	}
}

// TestLayer42ClusterProjectionHonorsHiddenPredicates verifies that hidden predicates are omitted before bundling.
func TestLayer42ClusterProjectionHonorsHiddenPredicates(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{Nodes: []Node{{ID: "a", Kind: NodePerson, Label: "A", CreatedAt: now, UpdatedAt: now}, {ID: "b", Kind: NodePreference, Label: "B", CreatedAt: now, UpdatedAt: now}}, Edges: []Edge{{ID: "e", From: "a", To: "b", Predicate: EdgeHasPreference, Weight: 1, Confidence: 1, CreatedAt: now, UpdatedAt: now}}}
	projection := BuildClusterProjection(workspace, ClusterProjectionOptions{HiddenPredicates: []string{EdgeHasPreference}})
	if len(projection.Edges) != 0 || len(projection.Bundles) != 0 {
		t.Fatalf("expected hidden predicate to remove edges, got edges=%#v bundles=%#v", projection.Edges, projection.Bundles)
	}
}
