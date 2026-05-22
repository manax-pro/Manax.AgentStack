package knowledgegraph

import (
	"path/filepath"
	"testing"

	"manax/agent-stack/internal/people"
)

func TestBuildFromPeopleProjectsStructuredRelationships(t *testing.T) {
	workspace := people.Workspace{
		Version: 1,
		Records: []people.PersonRecord{{
			ID:                 "person-1",
			DisplayName:        "Ivan Petrov",
			Profession:         "Software Engineer",
			Organization:       "Example Corp",
			RelationshipToUser: "colleague",
			VerificationStatus: people.VerifiedStatus,
			Contacts:           []people.ContactPoint{{Kind: "email", Value: "ivan@example.com", Verified: true}},
			ImportantDates:     []people.ImportantDate{{Kind: "birthday", Date: "1990-02-03"}},
			Preferences:        []people.Preference{{Topic: "travel", Value: "prefers trains", Confidence: 1, Source: "manual"}},
		}},
	}
	graph := BuildFromPeople(workspace, 100, 100)
	if len(graph.Nodes) == 0 {
		t.Fatalf("expected graph nodes")
	}
	if len(graph.Edges) == 0 {
		t.Fatalf("expected graph edges")
	}
	if !containsNodeKind(graph.Nodes, NodePerson) {
		t.Fatalf("expected person node, got %#v", graph.Nodes)
	}
	if !containsPredicate(graph.Edges, EdgeAffiliatedWith) {
		t.Fatalf("expected affiliation edge, got %#v", graph.Edges)
	}
	if !containsPredicate(graph.Edges, EdgeHasContact) {
		t.Fatalf("expected contact edge, got %#v", graph.Edges)
	}
}

func TestStoreRebuildFromPeoplePersistsGraph(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	workspace := people.Workspace{Version: 1, Records: []people.PersonRecord{{ID: "person-2", DisplayName: "Ana Popescu", RelationshipToUser: "client", VerificationStatus: people.DefaultVerificationStatus}}}
	graph, err := store.RebuildFromPeople(workspace)
	if err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	if len(graph.Nodes) == 0 || len(graph.Edges) == 0 {
		t.Fatalf("expected persisted graph content, got nodes=%d edges=%d", len(graph.Nodes), len(graph.Edges))
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Nodes) != len(graph.Nodes) || len(snapshot.Edges) != len(graph.Edges) {
		t.Fatalf("snapshot mismatch")
	}
}

func containsNodeKind(nodes []Node, kind string) bool {
	for _, node := range nodes {
		if node.Kind == kind {
			return true
		}
	}
	return false
}

func containsPredicate(edges []Edge, predicate string) bool {
	for _, edge := range edges {
		if edge.Predicate == predicate {
			return true
		}
	}
	return false
}

func TestBuildFromPeopleCreatesWeightedOrganizationOntologyGraph(t *testing.T) {
	workspace := people.Workspace{Version: 1, Records: []people.PersonRecord{{
		ID:                 "company-1",
		EntityKind:         people.EntityKindCompany,
		DisplayName:        "Example Robotics LLC",
		ImportanceToUser:   "high",
		Confidence:         0.95,
		VerificationStatus: people.VerifiedStatus,
		Evidence:           []people.EvidenceItem{{Source: "manual"}},
		LegalProfile: people.OrganizationProfile{
			Jurisdiction:      "Delaware",
			MarketOrientation: []string{"EU", "US"},
		},
		OntologyFacets: []people.OntologyFacet{{Kind: "capability", Value: "robotics", Weight: 0.8, Confidence: 0.9, Source: "manual"}},
		Affiliations:   []people.Affiliation{{EntityName: "Example Group", EntityKind: people.EntityKindOrganization, Relation: "member_of", Confidence: 0.8, Source: "manual"}},
	}}}
	graph := BuildFromPeople(workspace, 100, 100)
	if !containsNodeKind(graph.Nodes, NodeCompany) {
		t.Fatalf("expected company node, got %#v", graph.Nodes)
	}
	if !containsNodeKind(graph.Nodes, NodeJurisdiction) {
		t.Fatalf("expected jurisdiction node, got %#v", graph.Nodes)
	}
	if !containsNodeKind(graph.Nodes, NodeMarket) {
		t.Fatalf("expected market nodes, got %#v", graph.Nodes)
	}
	if !containsPredicate(graph.Edges, EdgeHasFacet) {
		t.Fatalf("expected ontology facet edge, got %#v", graph.Edges)
	}
	if !containsPositiveWeight(graph.Edges) {
		t.Fatalf("expected weighted graph edges, got %#v", graph.Edges)
	}
}

func TestSearchWorkspaceFindsTextAndNeighborhood(t *testing.T) {
	workspace := people.Workspace{Version: 1, Records: []people.PersonRecord{{
		ID:                 "person-search",
		EntityKind:         people.EntityKindPerson,
		DisplayName:        "Ana Popescu",
		Profession:         "Product Manager",
		RelationshipToUser: "colleague",
		VerificationStatus: people.VerifiedStatus,
		Confidence:         1,
	}}}
	graph := BuildFromPeople(workspace, 100, 100)
	textResult := SearchWorkspace(graph, SearchQuery{Text: "product manager", Limit: 10})
	if len(textResult.Nodes) == 0 {
		t.Fatalf("expected full-text node results")
	}
	var personID string
	for _, node := range graph.Nodes {
		if node.Kind == NodePerson {
			personID = node.ID
			break
		}
	}
	if personID == "" {
		t.Fatalf("expected person node")
	}
	neighborhood := SearchWorkspace(graph, SearchQuery{NodeID: personID, Limit: 10})
	if len(neighborhood.Edges) == 0 {
		t.Fatalf("expected incident graph edges")
	}
}

func containsPositiveWeight(edges []Edge) bool {
	for _, edge := range edges {
		if edge.Weight > 0 {
			return true
		}
	}
	return false
}
