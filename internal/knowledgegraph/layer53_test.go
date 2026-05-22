package knowledgegraph

import (
	"context"
	"testing"
	"time"
)

func TestLayer53DisposableKuzuBenchmarkSkipsWithoutExecutable(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{Version: 2, CreatedAt: now, UpdatedAt: now, Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice", CreatedAt: now, UpdatedAt: now}}}
	report := RunDisposableKuzuBenchmark(context.Background(), workspace, KuzuDisposableBenchmarkRequest{})
	if report.Status != KuzuBenchmarkStatusSkipped || report.NodeCount != 1 || len(report.Recommendations) == 0 {
		t.Fatalf("unexpected skipped benchmark report: %#v", report)
	}
}

func TestLayer54DisposableKuzuBenchmarkSupportsSyntheticCopies(t *testing.T) {
	workspace := Workspace{Nodes: []Node{{ID: "n1", Kind: NodePerson, Label: "Alice"}}, Edges: []Edge{{ID: "e1", From: "n1", To: "n1", Predicate: EdgeRelatedAs}}}
	report := RunDisposableKuzuBenchmark(context.Background(), workspace, KuzuDisposableBenchmarkRequest{SyntheticCopies: 4})
	if report.Status != KuzuBenchmarkStatusSkipped {
		t.Fatalf("expected skipped benchmark without executable, got %+v", report)
	}
	if report.NodeCount != 4 || report.EdgeCount != 4 {
		t.Fatalf("expected synthetic snapshot counts, got nodes=%d edges=%d", report.NodeCount, report.EdgeCount)
	}
}
