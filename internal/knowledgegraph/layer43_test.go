package knowledgegraph

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer43ProjectionDrillDownExpandsClusterKind(t *testing.T) {
	workspace := Workspace{Nodes: []Node{{ID: "p1", Kind: NodePerson, Label: "Alice"}, {ID: "pref1", Kind: NodePreference, Label: "Coffee"}, {ID: "pref2", Kind: NodePreference, Label: "Tea"}}, Edges: []Edge{{ID: "e1", From: "p1", To: "pref1", Predicate: EdgeHasPreference, Weight: 0.8}, {ID: "e2", From: "p1", To: "pref2", Predicate: EdgeHasPreference, Weight: 0.7}}}
	result := BuildProjectionDrillDown(workspace, ProjectionDrillDownRequest{NodeID: "cluster:preference"})
	if len(result.Nodes) != 3 || len(result.Edges) != 2 {
		t.Fatalf("expected source preference subgraph, got nodes=%#v edges=%#v", result.Nodes, result.Edges)
	}
}

func TestLayer43ProjectionDrillDownExpandsExplicitEdge(t *testing.T) {
	workspace := Workspace{Nodes: []Node{{ID: "a", Kind: NodePerson, Label: "Alice"}, {ID: "b", Kind: NodeCompany, Label: "Acme"}}, Edges: []Edge{{ID: "edge1", From: "a", To: "b", Predicate: EdgeAffiliatedWith, Weight: 0.9}}}
	result := BuildProjectionDrillDown(workspace, ProjectionDrillDownRequest{EdgeID: "edge1"})
	if len(result.Nodes) != 2 || len(result.Edges) != 1 {
		t.Fatalf("expected edge neighborhood, got nodes=%#v edges=%#v", result.Nodes, result.Edges)
	}
}

func TestLayer43KuzuCLISmokeIfAvailable(t *testing.T) {
	executable := strings.TrimSpace(os.Getenv("KUZU_CLI"))
	if executable == "" {
		t.Skip("set KUZU_CLI to run the real Kuzu CLI smoke test")
	}
	dir := t.TempDir()
	workspace := Workspace{Nodes: []Node{{ID: "n1", Kind: NodePerson, Label: "Alice"}, {ID: "n2", Kind: NodeCompany, Label: "Acme"}}, Edges: []Edge{{ID: "e1", From: "n1", To: "n2", Predicate: EdgeAffiliatedWith, Weight: 0.9}}}
	result, err := SyncWorkspaceToKuzu(context.Background(), workspace, KuzuSyncConfig{Enabled: true, Executable: executable, DatabasePath: filepath.Join(dir, "graph.kuzu"), BootstrapMode: "csv", CSVDirectory: filepath.Join(dir, "csv"), Timeout: 30 * time.Second})
	if err != nil {
		t.Fatalf("real Kuzu CLI COPY smoke test failed: %v; result=%#v", err, result)
	}
	if result.Status != "synced" {
		t.Fatalf("expected synced status, got %#v", result)
	}
}
