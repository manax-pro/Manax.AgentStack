package knowledgegraph

import "testing"

func TestLayer66GraphImpactReportDetectsAddedAndRemovedObjects(t *testing.T) {
	before := Workspace{Nodes: []Node{{ID: "node:old", Kind: NodeProfession, Label: "old"}}, Edges: []Edge{{ID: "edge:old", From: "a", To: "node:old", Predicate: EdgeHasProfession}}}
	after := Workspace{Nodes: []Node{{ID: "node:new", Kind: NodeProfession, Label: "new"}}, Edges: []Edge{{ID: "edge:new", From: "a", To: "node:new", Predicate: EdgeHasProfession}}}
	report := BuildGraphImpactReport(before, after, "", 20)
	if len(report.AddedNodes) != 1 || len(report.RemovedNodes) != 1 || len(report.AddedEdges) != 1 || len(report.RemovedEdges) != 1 || len(report.Findings) == 0 {
		t.Fatalf("unexpected graph impact report: %#v", report)
	}
}

func TestLayer66GraphImpactReportFiltersBySelectedObject(t *testing.T) {
	before := Workspace{Nodes: []Node{{ID: "node:old", Kind: NodeProfession, Label: "old"}, {ID: "node:other", Kind: NodeProfession, Label: "other"}}}
	after := Workspace{Nodes: []Node{{ID: "node:new", Kind: NodeProfession, Label: "new"}, {ID: "node:other2", Kind: NodeProfession, Label: "other2"}}}
	report := BuildGraphImpactReport(before, after, "node:old", 20)
	if len(report.RemovedNodes) != 1 || report.RemovedNodes[0].ID != "node:old" || len(report.AddedNodes) != 0 {
		t.Fatalf("expected selected-object filtered impact, got %#v", report)
	}
}
