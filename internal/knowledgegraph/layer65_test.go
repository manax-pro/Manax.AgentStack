package knowledgegraph

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer65SourceFactBacklinksTraceGraphObjectToEditableFact(t *testing.T) {
	now := time.Date(2026, 5, 21, 10, 0, 0, 0, time.UTC)
	peopleWorkspace := people.Workspace{Version: 2, Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, Profession: "graph engineer", VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual", Evidence: []people.EvidenceItem{{Timestamp: now, Source: "manual", TextPreview: "Profession: graph engineer"}}, VerificationHistory: []people.VerificationEvent{{Timestamp: now, Status: people.VerifiedStatus, Actor: "unit", Note: "verified"}}}}}
	graph := BuildFromPeople(peopleWorkspace, 100, 100)
	var professionNodeID string
	for _, node := range graph.Nodes {
		if node.Kind == NodeProfession && node.Label == "graph engineer" {
			professionNodeID = node.ID
			break
		}
	}
	if professionNodeID == "" {
		t.Fatalf("expected profession node in graph: %#v", graph.Nodes)
	}
	report := BuildSourceFactBacklinkReport(graph, peopleWorkspace, SourceFactBacklinkQuery{ObjectID: professionNodeID, Limit: 10})
	if report.ReturnedGraphObjects != 1 || report.TotalBacklinks != 1 || report.MissingSourceRecords != 0 {
		t.Fatalf("unexpected backlink counters: %#v", report)
	}
	facts := report.Items[0].Records[0].EditableFacts
	if len(facts) == 0 || facts[0].FactPath != "profession" || facts[0].EditEndpoint != "/manax/api/people" {
		t.Fatalf("expected profession editable fact, got %#v", facts)
	}
	if len(report.Items[0].Records[0].Evidence) != 1 || len(report.Items[0].Records[0].ReviewHistory) != 1 {
		t.Fatalf("expected evidence and review history backlink, got %#v", report.Items[0].Records[0])
	}
}

func TestLayer65SourceFactBacklinksTraceOntologyClaimToManualFactsAPI(t *testing.T) {
	claim := people.OntologyClaim{Domain: "capability", Field: "skill", Value: "Go graph systems", Confidence: 1, Weight: 1, Source: "manual", VerificationStatus: people.VerifiedStatus, Sensitivity: "normal", EvidenceCount: 2}
	peopleWorkspace := people.Workspace{Version: 2, Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual", OntologyClaims: []people.OntologyClaim{claim}}}}
	graph := BuildFromPeople(peopleWorkspace, 100, 100)
	var claimNodeID string
	for _, node := range graph.Nodes {
		if node.Kind == NodeOntologyClaim && strings.Contains(node.Label, "Go graph systems") {
			claimNodeID = node.ID
			break
		}
	}
	if claimNodeID == "" {
		t.Fatalf("expected ontology claim node in graph: %#v", graph.Nodes)
	}
	report := BuildSourceFactBacklinkReport(graph, peopleWorkspace, SourceFactBacklinkQuery{ObjectID: claimNodeID, Limit: 10})
	facts := report.Items[0].Records[0].EditableFacts
	if len(facts) != 1 || facts[0].FactKind != "ontology_claim" || facts[0].ClaimKey == "" || facts[0].EditEndpoint != "/manax/api/people/facts" || facts[0].ReviewEndpoint == "" {
		t.Fatalf("expected ontology-claim editable fact, got %#v", facts)
	}
}

func TestLayer65SourceFactBacklinksReportMissingAndManualSources(t *testing.T) {
	now := time.Date(2026, 5, 21, 11, 0, 0, 0, time.UTC)
	graph := Workspace{Version: 3, CreatedAt: now, UpdatedAt: now, Nodes: []Node{{ID: "node:missing", Kind: NodePerson, Label: "Missing", SourceIDs: []string{"missing-record"}, CreatedAt: now, UpdatedAt: now}, {ID: "node:manual", Kind: NodeOntologyFacet, Label: "Manual", SourceIDs: []string{"graph_correction:corr-1"}, CreatedAt: now, UpdatedAt: now}}, Edges: []Edge{}}
	report := BuildSourceFactBacklinkReport(graph, people.Workspace{}, SourceFactBacklinkQuery{Limit: 10})
	if report.MissingSourceRecords != 1 || report.ManualGraphObjects != 1 || len(report.Findings) < 2 {
		t.Fatalf("expected missing and manual findings, got %#v", report)
	}
}
