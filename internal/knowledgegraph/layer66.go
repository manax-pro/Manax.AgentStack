package knowledgegraph

import (
	"reflect"
	"sort"
	"strings"
	"time"
)

// GraphImpactReport compares two effective graph snapshots after a source-fact edit handoff.
type GraphImpactReport struct {
	// GeneratedAt is the UTC time when the impact report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// ObjectID is the optional graph node or edge id that triggered the edit handoff.
	ObjectID string `json:"object_id,omitempty"`
	// BeforeSummary contains compact counters for the graph before the edit.
	BeforeSummary map[string]any `json:"before_summary"`
	// AfterSummary contains compact counters for the graph after the edit.
	AfterSummary map[string]any `json:"after_summary"`
	// AddedNodes lists nodes that appear only after the edit.
	AddedNodes []Node `json:"added_nodes,omitempty"`
	// RemovedNodes lists nodes that existed before the edit and disappeared after rebuild.
	RemovedNodes []Node `json:"removed_nodes,omitempty"`
	// UpdatedNodes lists nodes with the same id but changed label, kind, attributes, sources, or weight-relevant metadata.
	UpdatedNodes []NodeImpactChange `json:"updated_nodes,omitempty"`
	// AddedEdges lists edges that appear only after the edit.
	AddedEdges []Edge `json:"added_edges,omitempty"`
	// RemovedEdges lists edges that existed before the edit and disappeared after rebuild.
	RemovedEdges []Edge `json:"removed_edges,omitempty"`
	// UpdatedEdges lists edges with the same id but changed predicate, context, endpoints, weight, confidence, or source metadata.
	UpdatedEdges []EdgeImpactChange `json:"updated_edges,omitempty"`
	// Findings contains deterministic review notes for the Web UI.
	Findings []string `json:"findings"`
	// Checklist explains how operators should interpret graph impact after editing source facts.
	Checklist []string `json:"checklist"`
}

// NodeImpactChange stores the before and after states for one changed node id.
type NodeImpactChange struct {
	// Before is the node state before source-fact edit and graph rebuild.
	Before Node `json:"before"`
	// After is the node state after source-fact edit and graph rebuild.
	After Node `json:"after"`
}

// EdgeImpactChange stores the before and after states for one changed edge id.
type EdgeImpactChange struct {
	// Before is the edge state before source-fact edit and graph rebuild.
	Before Edge `json:"before"`
	// After is the edge state after source-fact edit and graph rebuild.
	After Edge `json:"after"`
}

// BuildGraphImpactReport returns a bounded before/after graph diff for source-fact edit handoff review.
func BuildGraphImpactReport(before Workspace, after Workspace, objectID string, limit int) GraphImpactReport {
	before.ensure()
	after.ensure()
	objectID = strings.TrimSpace(objectID)
	if limit <= 0 || limit > 250 {
		limit = 80
	}
	report := GraphImpactReport{
		GeneratedAt:   time.Now().UTC(),
		ObjectID:      objectID,
		BeforeSummary: before.Summary(),
		AfterSummary:  after.Summary(),
		Checklist: []string{
			"Confirm that the changed graph nodes and edges correspond to the edited source fact.",
			"If the graph impact is larger than expected, review other facts on the same people-memory record before export or Kuzu sync.",
			"If the old graph object still exists after the edit, check correction overlay tombstones and manual graph corrections.",
			"Use source-fact backlinks again after apply to verify the new effective graph provenance path.",
		},
	}
	beforeNodes := nodesByID(before.Nodes)
	afterNodes := nodesByID(after.Nodes)
	beforeEdges := edgesByID(before.Edges)
	afterEdges := edgesByID(after.Edges)
	for _, id := range sortedNodeIDs(afterNodes) {
		if len(report.AddedNodes) >= limit {
			break
		}
		if _, ok := beforeNodes[id]; !ok && matchesGraphImpactObjectID(id, objectID) {
			report.AddedNodes = append(report.AddedNodes, afterNodes[id])
		}
	}
	for _, id := range sortedNodeIDs(beforeNodes) {
		if len(report.RemovedNodes) >= limit {
			break
		}
		if _, ok := afterNodes[id]; !ok && matchesGraphImpactObjectID(id, objectID) {
			report.RemovedNodes = append(report.RemovedNodes, beforeNodes[id])
		}
	}
	for _, id := range sortedNodeIDs(beforeNodes) {
		if len(report.UpdatedNodes) >= limit {
			break
		}
		afterNode, ok := afterNodes[id]
		if !ok || !matchesGraphImpactObjectID(id, objectID) {
			continue
		}
		if !reflect.DeepEqual(normalizeGraphImpactNode(beforeNodes[id]), normalizeGraphImpactNode(afterNode)) {
			report.UpdatedNodes = append(report.UpdatedNodes, NodeImpactChange{Before: beforeNodes[id], After: afterNode})
		}
	}
	for _, id := range sortedEdgeIDs(afterEdges) {
		if len(report.AddedEdges) >= limit {
			break
		}
		if _, ok := beforeEdges[id]; !ok && matchesGraphImpactEdge(afterEdges[id], objectID) {
			report.AddedEdges = append(report.AddedEdges, afterEdges[id])
		}
	}
	for _, id := range sortedEdgeIDs(beforeEdges) {
		if len(report.RemovedEdges) >= limit {
			break
		}
		if _, ok := afterEdges[id]; !ok && matchesGraphImpactEdge(beforeEdges[id], objectID) {
			report.RemovedEdges = append(report.RemovedEdges, beforeEdges[id])
		}
	}
	for _, id := range sortedEdgeIDs(beforeEdges) {
		if len(report.UpdatedEdges) >= limit {
			break
		}
		afterEdge, ok := afterEdges[id]
		if !ok || !matchesGraphImpactEdge(beforeEdges[id], objectID) {
			continue
		}
		if !reflect.DeepEqual(normalizeGraphImpactEdge(beforeEdges[id]), normalizeGraphImpactEdge(afterEdge)) {
			report.UpdatedEdges = append(report.UpdatedEdges, EdgeImpactChange{Before: beforeEdges[id], After: afterEdge})
		}
	}
	appendGraphImpactFindings(&report)
	return report
}

func matchesGraphImpactObjectID(id string, objectID string) bool {
	return objectID == "" || id == objectID
}

func matchesGraphImpactEdge(edge Edge, objectID string) bool {
	return objectID == "" || edge.ID == objectID || edge.From == objectID || edge.To == objectID
}

func normalizeGraphImpactNode(node Node) Node {
	node.CreatedAt = time.Time{}
	node.UpdatedAt = time.Time{}
	return node
}

func normalizeGraphImpactEdge(edge Edge) Edge {
	edge.CreatedAt = time.Time{}
	edge.UpdatedAt = time.Time{}
	return edge
}

func sortedNodeIDs(nodes map[string]Node) []string {
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func sortedEdgeIDs(edges map[string]Edge) []string {
	ids := make([]string, 0, len(edges))
	for id := range edges {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func appendGraphImpactFindings(report *GraphImpactReport) {
	if report == nil {
		return
	}
	changes := len(report.AddedNodes) + len(report.RemovedNodes) + len(report.UpdatedNodes) + len(report.AddedEdges) + len(report.RemovedEdges) + len(report.UpdatedEdges)
	if changes == 0 {
		report.Findings = append(report.Findings, "The source-fact edit did not change the bounded graph diff for the selected object; verify whether correction overlay or unchanged normalized values explain this result.")
		return
	}
	report.Findings = append(report.Findings, "The source-fact edit changed the effective graph projection; inspect added, removed, and updated graph objects before exporting or syncing to Kuzu.")
}
