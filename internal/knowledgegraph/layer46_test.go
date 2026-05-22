package knowledgegraph

import (
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer46BuildFromPeopleProjectsOntologyClaimsIntoWeightedMultigraph(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	workspace := people.Workspace{Version: 1, Records: []people.PersonRecord{{
		ID:                 "person-claim",
		EntityKind:         people.EntityKindPerson,
		DisplayName:        "Alice Petrov",
		VerificationStatus: people.VerifiedStatus,
		Confidence:         0.9,
		Evidence:           []people.EvidenceItem{{Source: "manual", Timestamp: now}},
		OntologyClaims: []people.OntologyClaim{{
			Domain:             people.OntologyClaimDomainCapability,
			Field:              "skill",
			Value:              "Go",
			Confidence:         0.8,
			Weight:             0.75,
			Source:             people.OntologyClaimSourceManual,
			VerificationStatus: people.VerifiedStatus,
			Sensitivity:        "normal",
			FirstSeenAt:        now,
			LastSeenAt:         now,
			EvidenceCount:      2,
		}},
	}}}
	graph := BuildFromPeople(workspace, 100, 100)
	if !containsNodeKind(graph.Nodes, NodeOntologyClaim) {
		t.Fatalf("expected ontology claim node, got %#v", graph.Nodes)
	}
	if !containsPredicate(graph.Edges, EdgeHasClaim) {
		t.Fatalf("expected has_claim edge, got %#v", graph.Edges)
	}
	result := SearchWorkspace(graph, SearchQuery{Text: "find skills", Limit: 10})
	if len(result.Nodes) == 0 || result.Query.Kind != NodeOntologyClaim || result.Query.Predicate != EdgeHasClaim {
		t.Fatalf("expected beginner skill search hint to target ontology claims, got %#v", result)
	}
}
