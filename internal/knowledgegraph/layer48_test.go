package knowledgegraph

import "testing"

func TestLayer48GraphQualityFlagsLeaksAndDanglingEdges(t *testing.T) {
	workspace := Workspace{
		Nodes: []Node{{ID: "contact:alice", Kind: NodeContactChannel, Label: "alice@example.test"}, {ID: "claim:bad", Kind: NodeOntologyClaim, Label: "claim"}},
		Edges: []Edge{{ID: "e1", From: "missing", To: "contact:alice", Predicate: EdgeHasContact, Weight: 0.9, Confidence: 0.9}},
	}
	report := BuildGraphQualityReport(workspace)
	if report.ErrorCount < 2 {
		t.Fatalf("expected graph errors, got %#v", report)
	}
	for _, code := range []string{"raw_contact_label_leak", "dangling_edge_endpoint", "incomplete_claim_node"} {
		if report.ByCode[code] == 0 {
			t.Fatalf("expected code %s in %#v", code, report.ByCode)
		}
	}
}

func TestLayer48GraphQualityDetectsParallelEdgesWithoutContext(t *testing.T) {
	workspace := Workspace{
		Nodes: []Node{{ID: "a", Kind: NodePerson, Label: "A"}, {ID: "b", Kind: NodeCompany, Label: "B"}},
		Edges: []Edge{
			{ID: "e1", From: "a", To: "b", Predicate: EdgeAffiliatedWith, Weight: 0.5, Confidence: 0.6},
			{ID: "e2", From: "a", To: "b", Predicate: EdgeAffiliatedWith, Weight: 0.6, Confidence: 0.7},
		},
	}
	report := BuildGraphQualityReport(workspace)
	if report.ByCode["parallel_edges_without_context"] == 0 {
		t.Fatalf("expected parallel edge issue, got %#v", report)
	}
}
