package knowledgegraph

import (
	"sort"
	"strings"
	"time"
)

const (
	// GraphQualitySeverityError identifies a graph issue that can corrupt search or leak sensitive labels.
	GraphQualitySeverityError = "error"
	// GraphQualitySeverityWarning identifies a graph issue that should be reviewed before operators rely on ranking.
	GraphQualitySeverityWarning = "warning"
	// GraphQualitySeverityInfo identifies a lower-priority graph hygiene observation.
	GraphQualitySeverityInfo = "info"
)

// GraphQualityIssue describes one deterministic consistency or safety finding in a graph workspace.
type GraphQualityIssue struct {
	// Severity is error, warning, or info according to graph safety impact.
	Severity string `json:"severity"`
	// Code is a stable machine-readable issue identifier.
	Code string `json:"code"`
	// NodeID is the graph node associated with the issue when applicable.
	NodeID string `json:"node_id,omitempty"`
	// EdgeID is the graph edge associated with the issue when applicable.
	EdgeID string `json:"edge_id,omitempty"`
	// Predicate is the relationship predicate involved in the issue when applicable.
	Predicate string `json:"predicate,omitempty"`
	// Explanation explains the local rule that produced this finding.
	Explanation string `json:"explanation"`
	// RecommendedAction is a short operator-facing remediation step.
	RecommendedAction string `json:"recommended_action,omitempty"`
}

// GraphQualityReport summarizes deterministic graph consistency, ranking, and privacy-label checks.
type GraphQualityReport struct {
	// GeneratedAt is the UTC time when this report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// NodeCount is the number of nodes checked.
	NodeCount int `json:"node_count"`
	// EdgeCount is the number of edges checked.
	EdgeCount int `json:"edge_count"`
	// IssueCount is the total number of quality issues.
	IssueCount int `json:"issue_count"`
	// ErrorCount is the number of graph-safety errors.
	ErrorCount int `json:"error_count"`
	// WarningCount is the number of ranking or modeling warnings.
	WarningCount int `json:"warning_count"`
	// InfoCount is the number of lower-priority graph hygiene observations.
	InfoCount int `json:"info_count"`
	// ByCode counts findings by stable issue code.
	ByCode map[string]int `json:"by_code"`
	// Issues contains sorted and bounded graph-quality findings.
	Issues []GraphQualityIssue `json:"issues,omitempty"`
	// Recommendations contains aggregate remediation guidance for the graph UI.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the interpretation boundary of these deterministic checks.
	Explanation string `json:"explanation"`
}

// BuildGraphQualityReport performs deterministic consistency and privacy-label checks over a graph workspace.
func BuildGraphQualityReport(workspace Workspace) GraphQualityReport {
	workspace.ensure()
	report := GraphQualityReport{GeneratedAt: time.Now().UTC(), NodeCount: len(workspace.Nodes), EdgeCount: len(workspace.Edges), ByCode: map[string]int{}, Explanation: "Graph quality checks validate local projection consistency and label hygiene. They do not verify external facts or replace ontology adjudication."}
	nodes := make(map[string]Node, len(workspace.Nodes))
	degree := make(map[string]int, len(workspace.Nodes))
	for _, node := range workspace.Nodes {
		if node.ID == "" {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "empty_node_id", Explanation: "A graph node has an empty ID and cannot be addressed reliably.", RecommendedAction: "Rebuild the graph projection from normalized people records."})
			continue
		}
		if _, exists := nodes[node.ID]; exists {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "duplicate_node_id", NodeID: node.ID, Explanation: "Two nodes share the same stable ID.", RecommendedAction: "Rebuild the graph and inspect source canonicalization rules."})
		}
		nodes[node.ID] = node
		if leaksRawContactLabel(node) {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "raw_contact_label_leak", NodeID: node.ID, Explanation: "A contact-channel node label appears to contain a raw address or URL.", RecommendedAction: "Rebuild the graph so contact nodes expose only channel buckets, not contact values."})
		}
		if node.Kind == NodeOntologyClaim && (strings.TrimSpace(node.Attributes["domain"]) == "" || strings.TrimSpace(node.Attributes["field"]) == "") {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityWarning, Code: "incomplete_claim_node", NodeID: node.ID, Explanation: "An ontology claim node lacks domain or field attributes.", RecommendedAction: "Rebuild from normalized ontology claims or repair the imported graph snapshot."})
		}
	}
	edgeIDs := map[string]struct{}{}
	parallel := map[string][]Edge{}
	for _, edge := range workspace.Edges {
		if edge.ID == "" {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "empty_edge_id", Predicate: edge.Predicate, Explanation: "A graph edge has an empty ID and cannot be deduplicated reliably.", RecommendedAction: "Rebuild the graph projection from normalized people records."})
		} else if _, exists := edgeIDs[edge.ID]; exists {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "duplicate_edge_id", EdgeID: edge.ID, Predicate: edge.Predicate, Explanation: "Two edges share the same stable ID.", RecommendedAction: "Rebuild the graph and inspect edge-context generation."})
		}
		edgeIDs[edge.ID] = struct{}{}
		if _, ok := nodes[edge.From]; !ok {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "dangling_edge_endpoint", EdgeID: edge.ID, Predicate: edge.Predicate, Explanation: "An edge points from a missing source node.", RecommendedAction: "Rebuild or import a complete graph snapshot."})
		} else {
			degree[edge.From]++
		}
		if _, ok := nodes[edge.To]; !ok {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityError, Code: "dangling_edge_endpoint", EdgeID: edge.ID, Predicate: edge.Predicate, Explanation: "An edge points to a missing target node.", RecommendedAction: "Rebuild or import a complete graph snapshot."})
		} else {
			degree[edge.To]++
		}
		if edge.Weight < 0 || edge.Weight > 1 || edge.Confidence < 0 || edge.Confidence > 1 {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityWarning, Code: "score_out_of_range", EdgeID: edge.ID, Predicate: edge.Predicate, Explanation: "An edge confidence or weight lies outside the expected [0,1] range.", RecommendedAction: "Normalize imported edges or rebuild projection weights."})
		}
		if weightedPredicateNeedsComponents(edge.Predicate) && len(edge.WeightComponents) == 0 {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityInfo, Code: "missing_weight_components", EdgeID: edge.ID, Predicate: edge.Predicate, Explanation: "A weighted semantic edge lacks explainable weight components.", RecommendedAction: "Rebuild the graph with current weighted projection code."})
		}
		parallel[edge.From+"\x00"+edge.Predicate+"\x00"+edge.To] = append(parallel[edge.From+"\x00"+edge.Predicate+"\x00"+edge.To], edge)
	}
	for _, node := range workspace.Nodes {
		if node.ID != "" && degree[node.ID] == 0 {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityInfo, Code: "orphan_node", NodeID: node.ID, Explanation: "A node has no incident edges in the current projection.", RecommendedAction: "Inspect whether this is an intentional saved/imported node or rebuild from source records."})
		}
	}
	for _, edges := range parallel {
		if len(edges) < 2 {
			continue
		}
		withoutContext := 0
		for _, edge := range edges {
			if strings.TrimSpace(edge.Context) == "" {
				withoutContext++
			}
		}
		if withoutContext > 1 {
			appendGraphQualityIssue(&report, GraphQualityIssue{Severity: GraphQualitySeverityWarning, Code: "parallel_edges_without_context", EdgeID: edges[0].ID, Predicate: edges[0].Predicate, Explanation: "Parallel edges share endpoints and predicate but do not carry distinct context labels.", RecommendedAction: "Rebuild with contextual multigraph edge IDs or merge redundant edges."})
		}
	}
	sort.SliceStable(report.Issues, func(left int, right int) bool {
		if graphQualitySeverityRank(report.Issues[left].Severity) != graphQualitySeverityRank(report.Issues[right].Severity) {
			return graphQualitySeverityRank(report.Issues[left].Severity) > graphQualitySeverityRank(report.Issues[right].Severity)
		}
		if report.Issues[left].Code != report.Issues[right].Code {
			return report.Issues[left].Code < report.Issues[right].Code
		}
		return report.Issues[left].NodeID+report.Issues[left].EdgeID < report.Issues[right].NodeID+report.Issues[right].EdgeID
	})
	report.Recommendations = graphQualityRecommendations(report)
	return report
}

// GraphQuality returns the current store snapshot with deterministic graph-quality diagnostics.
func (s *Store) GraphQuality() (GraphQualityReport, error) {
	workspace, err := s.Snapshot()
	if err != nil {
		return GraphQualityReport{}, err
	}
	return BuildGraphQualityReport(workspace), nil
}

// appendGraphQualityIssue updates counters and appends one finding to a graph-quality report.
func appendGraphQualityIssue(report *GraphQualityReport, issue GraphQualityIssue) {
	if report == nil || issue.Code == "" {
		return
	}
	issue.Severity = normalizeGraphQualitySeverity(issue.Severity)
	report.Issues = append(report.Issues, issue)
	report.IssueCount++
	report.ByCode[issue.Code]++
	switch issue.Severity {
	case GraphQualitySeverityError:
		report.ErrorCount++
	case GraphQualitySeverityWarning:
		report.WarningCount++
	default:
		report.InfoCount++
	}
}

// graphQualityRecommendations converts graph issue counters into compact operator guidance.
func graphQualityRecommendations(report GraphQualityReport) []string {
	recommendations := make([]string, 0, 5)
	if report.ByCode["raw_contact_label_leak"] > 0 {
		recommendations = append(recommendations, "Rebuild the graph before sharing screenshots or exports; a contact-channel node appears to expose a raw contact value.")
	}
	if report.ByCode["dangling_edge_endpoint"] > 0 || report.ByCode["duplicate_node_id"] > 0 || report.ByCode["duplicate_edge_id"] > 0 {
		recommendations = append(recommendations, "Regenerate the graph from the people workspace because structural consistency errors were detected.")
	}
	if report.ByCode["parallel_edges_without_context"] > 0 {
		recommendations = append(recommendations, "Keep multigraph edges, but add distinct context labels so operators can understand parallel relationships.")
	}
	if report.ByCode["missing_weight_components"] > 0 {
		recommendations = append(recommendations, "Rebuild with current projection code to preserve explainable weight components for semantic edges.")
	}
	if len(recommendations) == 0 {
		recommendations = append(recommendations, "No blocking graph-quality issues were detected in the current local projection.")
	}
	return recommendations
}

// leaksRawContactLabel flags graph labels that should have remained coarse contact-channel buckets.
func leaksRawContactLabel(node Node) bool {
	if node.Kind != NodeContactChannel {
		return false
	}
	label := strings.ToLower(strings.TrimSpace(node.Label))
	return strings.Contains(label, "@") || strings.Contains(label, "http://") || strings.Contains(label, "https://") || strings.Contains(label, "+")
}

// weightedPredicateNeedsComponents reports whether an edge should carry explainable weight components.
func weightedPredicateNeedsComponents(predicate string) bool {
	switch predicate {
	case EdgeHasClaim, EdgeHasFacet, EdgeAffiliatedWith, EdgeRelatedAs, EdgeHasPreference, EdgeInJurisdiction, EdgeServesMarket:
		return true
	default:
		return false
	}
}

// normalizeGraphQualitySeverity returns the closest supported graph quality severity.
func normalizeGraphQualitySeverity(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case GraphQualitySeverityError:
		return GraphQualitySeverityError
	case GraphQualitySeverityWarning, "warn":
		return GraphQualitySeverityWarning
	default:
		return GraphQualitySeverityInfo
	}
}

// graphQualitySeverityRank maps severities to deterministic sort priority.
func graphQualitySeverityRank(value string) int {
	switch normalizeGraphQualitySeverity(value) {
	case GraphQualitySeverityError:
		return 3
	case GraphQualitySeverityWarning:
		return 2
	default:
		return 1
	}
}
