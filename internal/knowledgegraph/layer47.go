package knowledgegraph

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// GuidedSearchFacet summarizes one graph facet available for no-code search controls.
type GuidedSearchFacet struct {
	// Kind is facet namespace such as node_kind, predicate, claim_domain, or claim_field.
	Kind string `json:"kind"`
	// Value is the concrete facet value.
	Value string `json:"value"`
	// Count is the number of graph items carrying the facet.
	Count int `json:"count"`
	// ExampleQuery is a beginner-friendly query that targets this facet.
	ExampleQuery string `json:"example_query,omitempty"`
}

// GuidedSearchStep describes one UI action that can be executed without knowing graph terminology.
type GuidedSearchStep struct {
	// Label is the short button or menu label for the guided graph UI.
	Label string `json:"label"`
	// Description explains what the step will reveal.
	Description string `json:"description"`
	// Query is the exact graph search payload to execute for this step.
	Query SearchQuery `json:"query"`
}

// GuidedSearchPlan converts free-form user wording into a bounded, explainable graph-search plan.
type GuidedSearchPlan struct {
	// GeneratedAt is the UTC time when the plan was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Input is the original user-facing phrase after trimming.
	Input string `json:"input"`
	// PrimaryQuery is the normalized graph query that should be executed first.
	PrimaryQuery SearchQuery `json:"primary_query"`
	// PrimaryResult is the bounded result for PrimaryQuery so the UI can render immediately.
	PrimaryResult SearchResult `json:"primary_result"`
	// Facets contains compact graph inventory facets for menus and chips.
	Facets []GuidedSearchFacet `json:"facets,omitempty"`
	// NextSteps contains beginner-friendly follow-up actions.
	NextSteps []GuidedSearchStep `json:"next_steps,omitempty"`
	// Explanation states how the natural phrase was interpreted.
	Explanation string `json:"explanation"`
}

// GuidedSearch returns an explainable no-code graph search plan from the current store snapshot.
func (s *Store) GuidedSearch(input string, limit int) (GuidedSearchPlan, error) {
	if s == nil {
		return GuidedSearchPlan{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return GuidedSearchPlan{}, err
	}
	return BuildGuidedSearchPlan(workspace, input, limit), nil
}

// BuildGuidedSearchPlan infers the safest graph query and follow-up steps for non-expert graph users.
func BuildGuidedSearchPlan(workspace Workspace, input string, limit int) GuidedSearchPlan {
	workspace.ensure()
	input = boundedLabel(input)
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	query := SearchQuery{Text: input, Limit: limit}
	if strings.TrimSpace(input) == "" {
		query.Text = "show people"
	}
	applyGuidedSearchIntent(&query)
	result := SearchWorkspace(workspace, query)
	plan := GuidedSearchPlan{
		GeneratedAt:   time.Now().UTC(),
		Input:         input,
		PrimaryQuery:  result.Query,
		PrimaryResult: result,
		Facets:        graphSearchFacets(workspace, 18),
		NextSteps:     guidedNextSteps(workspace, result),
		Explanation:   guidedSearchExplanation(result),
	}
	return plan
}

// applyGuidedSearchIntent maps common non-graph wording to explicit graph search fields before scoring.
func applyGuidedSearchIntent(query *SearchQuery) {
	lower := strings.ToLower(strings.TrimSpace(query.Text))
	switch {
	case strings.Contains(lower, "who can i contact") || strings.Contains(lower, "кого можно контакт") || strings.Contains(lower, "кому написать"):
		query.Kind = NodeContactChannel
		query.Predicate = EdgeHasContact
	case strings.Contains(lower, "who is important") || strings.Contains(lower, "важн") || strings.Contains(lower, "priority"):
		query.Kind = ""
		query.Predicate = ""
	case strings.Contains(lower, "birthday") || strings.Contains(lower, "день рождения") || strings.Contains(lower, "др"):
		query.Kind = NodeImportantDate
		query.Predicate = EdgeHasImportantDate
	case strings.Contains(lower, "risk") || strings.Contains(lower, "риск"):
		query.Kind = NodeOntologyClaim
		query.Predicate = EdgeHasClaim
	case strings.Contains(lower, "skills") || strings.Contains(lower, "skill") || strings.Contains(lower, "навык") || strings.Contains(lower, "професс"):
		query.Kind = NodeOntologyClaim
		query.Predicate = EdgeHasClaim
	case strings.Contains(lower, "relationship") || strings.Contains(lower, "relationships") || strings.Contains(lower, "social") || strings.Contains(lower, "connection") || strings.Contains(lower, "connections") || strings.Contains(lower, "связ") || strings.Contains(lower, "отнош"):
		query.Kind = NodeRelationship
		query.Predicate = EdgeRelatedAs
	case strings.Contains(lower, "category") || strings.Contains(lower, "categories") || strings.Contains(lower, "belongs to") || strings.Contains(lower, "belonging") || strings.Contains(lower, "категор") || strings.Contains(lower, "принадлеж"):
		query.Kind = NodeOntologyFacet
		query.Predicate = EdgeHasFacet
	case strings.Contains(lower, "market") || strings.Contains(lower, "рынок"):
		query.Kind = NodeMarket
		query.Predicate = EdgeServesMarket
	case strings.Contains(lower, "jurisdiction") || strings.Contains(lower, "юрисдик"):
		query.Kind = NodeJurisdiction
		query.Predicate = EdgeInJurisdiction
	}
}

// graphSearchFacets returns bounded inventory chips for graph kinds, predicates, ontology domains, and ontology fields.
func graphSearchFacets(workspace Workspace, limit int) []GuidedSearchFacet {
	counts := map[string]map[string]int{
		"node_kind":    {},
		"predicate":    {},
		"claim_domain": {},
		"claim_field":  {},
	}
	for _, node := range workspace.Nodes {
		counts["node_kind"][node.Kind]++
		if node.Kind == NodeOntologyClaim {
			if domain := strings.TrimSpace(node.Attributes["domain"]); domain != "" {
				counts["claim_domain"][domain]++
			}
			if field := strings.TrimSpace(node.Attributes["field"]); field != "" {
				counts["claim_field"][field]++
			}
		}
	}
	for _, edge := range workspace.Edges {
		counts["predicate"][edge.Predicate]++
	}
	facets := make([]GuidedSearchFacet, 0)
	for kind, values := range counts {
		for value, count := range values {
			facets = append(facets, GuidedSearchFacet{Kind: kind, Value: value, Count: count, ExampleQuery: facetExampleQuery(kind, value)})
		}
	}
	sort.SliceStable(facets, func(left int, right int) bool {
		if facets[left].Count != facets[right].Count {
			return facets[left].Count > facets[right].Count
		}
		if facets[left].Kind != facets[right].Kind {
			return facets[left].Kind < facets[right].Kind
		}
		return facets[left].Value < facets[right].Value
	})
	if limit > 0 && len(facets) > limit {
		return facets[:limit]
	}
	return facets
}

// facetExampleQuery returns a simple search phrase for a graph facet chip.
func facetExampleQuery(kind string, value string) string {
	switch kind {
	case "node_kind":
		return "show " + value
	case "predicate":
		return "relationships " + value
	case "claim_domain":
		return "find " + value + " claims"
	case "claim_field":
		return "find " + value
	default:
		return value
	}
}

// guidedNextSteps generates deterministic follow-up buttons from the current result and graph inventory.
func guidedNextSteps(workspace Workspace, result SearchResult) []GuidedSearchStep {
	steps := make([]GuidedSearchStep, 0, 8)
	if len(result.Nodes) > 0 {
		first := result.Nodes[0]
		steps = append(steps, GuidedSearchStep{Label: "Show neighbours", Description: "Open direct graph connections around the first result.", Query: SearchQuery{Text: "neighbors of " + first.Label, NodeID: first.ID, Limit: 80}})
	}
	if graphHasNodeKind(workspace.Nodes, NodeContactChannel) {
		steps = append(steps, GuidedSearchStep{Label: "Contacts", Description: "Show entities with available contact-channel nodes.", Query: SearchQuery{Text: "find contacts", Kind: NodeContactChannel, Predicate: EdgeHasContact, Limit: 80}})
	}
	if graphHasNodeKind(workspace.Nodes, NodeImportantDate) {
		steps = append(steps, GuidedSearchStep{Label: "Birthdays and dates", Description: "Show reminder-relevant date nodes.", Query: SearchQuery{Text: "find birthdays", Kind: NodeImportantDate, Predicate: EdgeHasImportantDate, Limit: 80}})
	}
	if graphHasNodeKind(workspace.Nodes, NodeOntologyClaim) {
		steps = append(steps, GuidedSearchStep{Label: "Review claims", Description: "Show structured ontology claims that may need verification.", Query: SearchQuery{Text: "find claims", Kind: NodeOntologyClaim, Predicate: EdgeHasClaim, Limit: 80}})
	}
	return steps
}

// graphHasNodeKind reports whether the workspace contains at least one node of the requested kind.
func graphHasNodeKind(nodes []Node, kind string) bool {
	for _, node := range nodes {
		if node.Kind == kind {
			return true
		}
	}
	return false
}

// guidedSearchExplanation describes the interpreted query for display above the graph canvas.
func guidedSearchExplanation(result SearchResult) string {
	parts := []string{"guided graph search selected a deterministic local query"}
	if result.Query.Kind != "" {
		parts = append(parts, "node kind="+result.Query.Kind)
	}
	if result.Query.Predicate != "" {
		parts = append(parts, "predicate="+result.Query.Predicate)
	}
	parts = append(parts, "nodes="+strconvItoa(len(result.Nodes)))
	parts = append(parts, "edges="+strconvItoa(len(result.Edges)))
	return strings.Join(parts, "; ")
}

// strconvItoa keeps layer47 formatting local without changing older helper placement.
func strconvItoa(value int) string {
	if value == 0 {
		return "0"
	}
	negative := value < 0
	if negative {
		value = -value
	}
	var buffer [20]byte
	index := len(buffer)
	for value > 0 {
		index--
		buffer[index] = byte('0' + value%10)
		value /= 10
	}
	if negative {
		index--
		buffer[index] = '-'
	}
	return string(buffer[index:])
}
