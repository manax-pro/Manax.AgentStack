package knowledgegraph

import (
	"testing"
	"time"
)

func TestLayer52EmpiricalBenchmarkReportMeasuresEmbeddedSearch(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{Version: 2, CreatedAt: now, UpdatedAt: now, Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice", CreatedAt: now, UpdatedAt: now}, {ID: "profession:engineer", Kind: NodeProfession, Label: "Engineer", CreatedAt: now, UpdatedAt: now}}, Edges: []Edge{{ID: "edge:1", From: "person:alice", To: "profession:engineer", Predicate: EdgeHasProfession, Confidence: 0.9, Weight: 0.9, CreatedAt: now, UpdatedAt: now}}}
	report := BuildEmpiricalBenchmarkReport(workspace, BenchmarkRequest{Queries: []SearchQuery{{Text: "Alice", Limit: 10}}, Iterations: 3, IncludePlanningRows: true})
	if report.Summary.MeasuredRows != 1 || report.Summary.PlanningRows != 1 {
		t.Fatalf("unexpected benchmark summary: %#v", report.Summary)
	}
	if len(report.Rows) != 2 || report.Rows[0].Backend != BenchmarkBackendEmbeddedJSON || report.Rows[0].Iterations != 3 {
		t.Fatalf("unexpected benchmark rows: %#v", report.Rows)
	}
	if report.Rows[0].P95Millis < 0 || report.Rows[0].ResultNodes == 0 {
		t.Fatalf("expected non-negative latency and at least one result: %#v", report.Rows[0])
	}
	if report.Rows[1].Backend != BenchmarkBackendKuzuPlanned || report.Rows[1].Iterations != 0 {
		t.Fatalf("expected planning-only Kuzu row: %#v", report.Rows[1])
	}
}

func TestLayer52BenchmarkIterationsAreBounded(t *testing.T) {
	if got := boundedBenchmarkIterations(1000); got != 64 {
		t.Fatalf("expected max bounded iterations, got %d", got)
	}
	if got := boundedBenchmarkIterations(0); got != 8 {
		t.Fatalf("expected default bounded iterations, got %d", got)
	}
}
