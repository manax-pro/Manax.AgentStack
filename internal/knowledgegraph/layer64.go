package knowledgegraph

import (
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// EffectiveChangeNodeAdded identifies a correction that adds a manual node to the effective graph.
	EffectiveChangeNodeAdded = "node_added"
	// EffectiveChangeNodeReplaced identifies a correction that replaces or relabels an existing node.
	EffectiveChangeNodeReplaced = "node_replaced"
	// EffectiveChangeNodeDeleted identifies a correction that suppresses one node from the effective graph.
	EffectiveChangeNodeDeleted = "node_deleted"
	// EffectiveChangeEdgeAdded identifies a correction that adds a manual edge to the effective graph.
	EffectiveChangeEdgeAdded = "edge_added"
	// EffectiveChangeEdgeReplaced identifies a correction that replaces an existing edge.
	EffectiveChangeEdgeReplaced = "edge_replaced"
	// EffectiveChangeEdgeDeleted identifies a correction that suppresses one edge from the effective graph.
	EffectiveChangeEdgeDeleted = "edge_deleted"
	// EffectiveChangeUnresolved identifies a correction whose target cannot be reconstructed from the stored projection.
	EffectiveChangeUnresolved = "unresolved"
)

// EffectiveGraphReview describes the operator-facing chain from generated projection to correction overlay and final effective graph.
type EffectiveGraphReview struct {
	// GeneratedAt is the UTC time when this review was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Limit is the maximum number of correction steps returned in this response.
	Limit int `json:"limit"`
	// AutoProjectionNodes is the estimated number of graph-projection nodes before correction overlay application.
	AutoProjectionNodes int `json:"auto_projection_nodes"`
	// AutoProjectionEdges is the estimated number of graph-projection edges before correction overlay application.
	AutoProjectionEdges int `json:"auto_projection_edges"`
	// EffectiveNodes is the number of nodes visible after correction overlay application.
	EffectiveNodes int `json:"effective_nodes"`
	// EffectiveEdges is the number of edges visible after correction overlay application.
	EffectiveEdges int `json:"effective_edges"`
	// CorrectionCount is the number of persisted graph correction entries.
	CorrectionCount int `json:"correction_count"`
	// ByChange counts correction review steps by deterministic change kind.
	ByChange map[string]int `json:"by_change"`
	// Steps contains the ordered correction-review rows shown in the Knowledge Graph UI.
	Steps []EffectiveGraphReviewStep `json:"steps"`
	// Findings contains deterministic warnings and status notes for operator review.
	Findings []string `json:"findings"`
	// Checklist lists the interpretation boundaries for the effective-view diff panel.
	Checklist []string `json:"checklist"`
}

// EffectiveGraphReviewStep shows one correction in the auto-projection -> correction -> effective-result chain.
type EffectiveGraphReviewStep struct {
	// CorrectionID is the durable correction identifier.
	CorrectionID string `json:"correction_id"`
	// Operation is the correction operation, typically upsert or delete.
	Operation string `json:"operation"`
	// Target is the corrected graph object type: node or edge.
	Target string `json:"target"`
	// TargetID is the graph object identifier affected by the correction.
	TargetID string `json:"target_id"`
	// ChangeKind classifies the impact for filtering and UI grouping.
	ChangeKind string `json:"change_kind"`
	// Reason is the bounded operator rationale stored with the correction.
	Reason string `json:"reason,omitempty"`
	// Actor identifies the UI, CLI, importer, or review tool that created the correction.
	Actor string `json:"actor,omitempty"`
	// PreviousNode is the generated-projection node before correction when available.
	PreviousNode *Node `json:"previous_node,omitempty"`
	// CorrectionNode is the node payload supplied by the correction when applicable.
	CorrectionNode *Node `json:"correction_node,omitempty"`
	// EffectiveNode is the final visible node after applying all corrections when applicable.
	EffectiveNode *Node `json:"effective_node,omitempty"`
	// PreviousEdge is the generated-projection edge before correction when available.
	PreviousEdge *Edge `json:"previous_edge,omitempty"`
	// CorrectionEdge is the edge payload supplied by the correction when applicable.
	CorrectionEdge *Edge `json:"correction_edge,omitempty"`
	// EffectiveEdge is the final visible edge after applying all corrections when applicable.
	EffectiveEdge *Edge `json:"effective_edge,omitempty"`
	// Provenance summarizes non-secret source identifiers involved in the diff row.
	Provenance []string `json:"provenance,omitempty"`
	// Explanation describes the row in non-graph-expert language.
	Explanation string `json:"explanation"`
}

// EffectiveViewReview returns a deterministic diff from graph projection through correction overlay to effective graph.
func (s *Store) EffectiveViewReview(limit int) (EffectiveGraphReview, error) {
	if s == nil {
		return EffectiveGraphReview{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return EffectiveGraphReview{}, err
	}
	return BuildEffectiveGraphReview(workspace, limit), nil
}

// BuildEffectiveGraphReview builds an operator-facing correction diff without mutating the workspace.
func BuildEffectiveGraphReview(workspace Workspace, limit int) EffectiveGraphReview {
	workspace.ensure()
	if limit <= 0 || limit > 500 {
		limit = 120
	}
	effectiveNodes := nodesByID(workspace.Nodes)
	effectiveEdges := edgesByID(workspace.Edges)
	projectionNodes, projectionEdges := estimateProjectionBeforeCorrections(workspace)
	review := EffectiveGraphReview{
		GeneratedAt:         time.Now().UTC(),
		Limit:               limit,
		AutoProjectionNodes: len(projectionNodes),
		AutoProjectionEdges: len(projectionEdges),
		EffectiveNodes:      len(effectiveNodes),
		EffectiveEdges:      len(effectiveEdges),
		CorrectionCount:     len(workspace.Corrections),
		ByChange:            map[string]int{},
		Checklist:           []string{"Read rows left to right: generated graph projection, user correction, final effective graph result.", "Use this panel to review presentation-level graph edits; edit people-memory facts when the underlying fact is wrong.", "Rows marked unresolved usually came from older corrections that did not preserve a previous projection snapshot.", "Manual nodes and edges preserve correction provenance through graph_correction source markers."},
	}
	corrections := normalizeGraphCorrections(workspace.Corrections)
	for _, correction := range corrections {
		if len(review.Steps) >= limit {
			break
		}
		step := buildEffectiveGraphReviewStep(correction, projectionNodes, projectionEdges, effectiveNodes, effectiveEdges)
		review.ByChange[step.ChangeKind]++
		review.Steps = append(review.Steps, step)
	}
	appendEffectiveGraphFindings(&review, workspace)
	return review
}

// estimateProjectionBeforeCorrections reconstructs the best available pre-overlay view from preserved correction snapshots.
func estimateProjectionBeforeCorrections(workspace Workspace) (map[string]Node, map[string]Edge) {
	nodes := nodesByID(workspace.Nodes)
	edges := edgesByID(workspace.Edges)
	for _, correction := range normalizeGraphCorrections(workspace.Corrections) {
		marker := "graph_correction:" + correction.ID
		for id, node := range nodes {
			if containsSourceID(node.SourceIDs, marker) {
				delete(nodes, id)
			}
		}
		for id, edge := range edges {
			if containsSourceID(edge.SourceIDs, marker) {
				delete(edges, id)
			}
		}
		if correction.PreviousNode != nil {
			nodes[correction.PreviousNode.ID] = normalizeGraphSnapshotNode(*correction.PreviousNode)
		}
		if correction.PreviousEdge != nil {
			edges[correction.PreviousEdge.ID] = normalizeGraphSnapshotEdge(*correction.PreviousEdge)
		}
	}
	return nodes, edges
}

// buildEffectiveGraphReviewStep converts one correction into a UI-ready diff row.
func buildEffectiveGraphReviewStep(correction GraphCorrection, projectionNodes map[string]Node, projectionEdges map[string]Edge, effectiveNodes map[string]Node, effectiveEdges map[string]Edge) EffectiveGraphReviewStep {
	step := EffectiveGraphReviewStep{CorrectionID: correction.ID, Operation: correction.Operation, Target: correction.Target, TargetID: correction.TargetID, Reason: correction.Reason, Actor: correction.Actor}
	if correction.Target == GraphCorrectionTargetNode {
		previous, hasPrevious := projectionNodes[correction.TargetID]
		if !hasPrevious && correction.PreviousNode != nil {
			previous, hasPrevious = *correction.PreviousNode, true
		}
		if hasPrevious {
			copy := normalizeGraphSnapshotNode(previous)
			step.PreviousNode = &copy
		}
		if correction.Node != nil {
			copy := normalizeGraphSnapshotNode(*correction.Node)
			step.CorrectionNode = &copy
		}
		effective, hasEffective := effectiveNodes[correction.TargetID]
		if !hasEffective && correction.Node != nil {
			effective, hasEffective = effectiveNodes[correction.Node.ID]
		}
		if hasEffective {
			copy := normalizeGraphSnapshotNode(effective)
			step.EffectiveNode = &copy
		}
		step.ChangeKind = classifyNodeCorrection(correction, hasPrevious, hasEffective)
		step.Provenance = reviewStepProvenance(step.PreviousNode, step.CorrectionNode, step.EffectiveNode, nil, nil, nil)
		step.Explanation = explainNodeCorrection(step)
		return step
	}
	previous, hasPrevious := projectionEdges[correction.TargetID]
	if !hasPrevious && correction.PreviousEdge != nil {
		previous, hasPrevious = *correction.PreviousEdge, true
	}
	if hasPrevious {
		copy := normalizeGraphSnapshotEdge(previous)
		step.PreviousEdge = &copy
	}
	if correction.Edge != nil {
		copy := normalizeGraphSnapshotEdge(*correction.Edge)
		step.CorrectionEdge = &copy
	}
	effective, hasEffective := effectiveEdges[correction.TargetID]
	if !hasEffective && correction.Edge != nil {
		effective, hasEffective = effectiveEdges[correction.Edge.ID]
	}
	if hasEffective {
		copy := normalizeGraphSnapshotEdge(effective)
		step.EffectiveEdge = &copy
	}
	step.ChangeKind = classifyEdgeCorrection(correction, hasPrevious, hasEffective)
	step.Provenance = reviewStepProvenance(nil, nil, nil, step.PreviousEdge, step.CorrectionEdge, step.EffectiveEdge)
	step.Explanation = explainEdgeCorrection(step)
	return step
}

// classifyNodeCorrection returns a stable change kind for one node correction.
func classifyNodeCorrection(correction GraphCorrection, hasPrevious bool, hasEffective bool) string {
	if correction.Operation == GraphCorrectionOperationDelete {
		if hasPrevious && !hasEffective {
			return EffectiveChangeNodeDeleted
		}
		return EffectiveChangeUnresolved
	}
	if hasPrevious && hasEffective {
		return EffectiveChangeNodeReplaced
	}
	if !hasPrevious && hasEffective {
		return EffectiveChangeNodeAdded
	}
	return EffectiveChangeUnresolved
}

// classifyEdgeCorrection returns a stable change kind for one edge correction.
func classifyEdgeCorrection(correction GraphCorrection, hasPrevious bool, hasEffective bool) string {
	if correction.Operation == GraphCorrectionOperationDelete {
		if hasPrevious && !hasEffective {
			return EffectiveChangeEdgeDeleted
		}
		return EffectiveChangeUnresolved
	}
	if hasPrevious && hasEffective {
		return EffectiveChangeEdgeReplaced
	}
	if !hasPrevious && hasEffective {
		return EffectiveChangeEdgeAdded
	}
	return EffectiveChangeUnresolved
}

// explainNodeCorrection renders a concise non-technical explanation for one node diff row.
func explainNodeCorrection(step EffectiveGraphReviewStep) string {
	switch step.ChangeKind {
	case EffectiveChangeNodeAdded:
		return "A user correction adds this node to the effective graph; it was not present in the generated projection."
	case EffectiveChangeNodeReplaced:
		return "A user correction changes how this generated node appears in the effective graph."
	case EffectiveChangeNodeDeleted:
		return "A user correction suppresses this generated node and its incident edges from the effective graph."
	default:
		return "The correction is stored, but the previous or effective node cannot be fully reconstructed from this snapshot."
	}
}

// explainEdgeCorrection renders a concise non-technical explanation for one edge diff row.
func explainEdgeCorrection(step EffectiveGraphReviewStep) string {
	switch step.ChangeKind {
	case EffectiveChangeEdgeAdded:
		return "A user correction adds this relationship to the effective graph; it was not present in the generated projection."
	case EffectiveChangeEdgeReplaced:
		return "A user correction changes this generated relationship in the effective graph."
	case EffectiveChangeEdgeDeleted:
		return "A user correction suppresses this generated relationship from the effective graph."
	default:
		return "The correction is stored, but the previous or effective relationship cannot be fully reconstructed from this snapshot."
	}
}

// reviewStepProvenance merges non-secret source identifiers from objects shown in one diff row.
func reviewStepProvenance(previousNode *Node, correctionNode *Node, effectiveNode *Node, previousEdge *Edge, correctionEdge *Edge, effectiveEdge *Edge) []string {
	values := []string{}
	for _, node := range []*Node{previousNode, correctionNode, effectiveNode} {
		if node != nil {
			values = append(values, node.SourceIDs...)
		}
	}
	for _, edge := range []*Edge{previousEdge, correctionEdge, effectiveEdge} {
		if edge != nil {
			values = append(values, edge.SourceIDs...)
		}
	}
	return normalizeStringSet(values)
}

// appendEffectiveGraphFindings appends deterministic quality notes to the review report.
func appendEffectiveGraphFindings(review *EffectiveGraphReview, workspace Workspace) {
	if review == nil {
		return
	}
	if review.CorrectionCount == 0 {
		review.Findings = append(review.Findings, "No correction overlay entries exist; the effective graph currently matches the generated projection.")
		return
	}
	if review.ByChange[EffectiveChangeUnresolved] > 0 {
		review.Findings = append(review.Findings, "Some older corrections do not preserve the original projection object; reapplying or rebuilding after source review will improve diff fidelity.")
	}
	if review.AutoProjectionNodes != review.EffectiveNodes || review.AutoProjectionEdges != review.EffectiveEdges {
		review.Findings = append(review.Findings, "The correction overlay changes the visible graph shape; review additions and tombstones before exporting or syncing to Kuzu.")
	}
	if len(workspace.Corrections) > review.Limit {
		review.Findings = append(review.Findings, "The response is limited; increase the limit parameter for a complete correction audit.")
	}
	if len(review.Findings) == 0 {
		review.Findings = append(review.Findings, "Correction overlay entries are reconstructable and have no deterministic effective-view warnings.")
	}
}

// nodesByID returns a copy of nodes keyed by identifier.
func nodesByID(nodes []Node) map[string]Node {
	result := make(map[string]Node, len(nodes))
	for _, node := range nodes {
		if strings.TrimSpace(node.ID) != "" {
			result[node.ID] = normalizeGraphSnapshotNode(node)
		}
	}
	return result
}

// edgesByID returns a copy of edges keyed by identifier.
func edgesByID(edges []Edge) map[string]Edge {
	result := make(map[string]Edge, len(edges))
	for _, edge := range edges {
		if strings.TrimSpace(edge.ID) != "" {
			result[edge.ID] = normalizeGraphSnapshotEdge(edge)
		}
	}
	return result
}

// sortedEffectiveReviewSteps returns a deterministic copy of diff rows for callers that need local ordering.
func sortedEffectiveReviewSteps(steps []EffectiveGraphReviewStep) []EffectiveGraphReviewStep {
	result := append([]EffectiveGraphReviewStep(nil), steps...)
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].ChangeKind != result[right].ChangeKind {
			return result[left].ChangeKind < result[right].ChangeKind
		}
		return result[left].CorrectionID < result[right].CorrectionID
	})
	return result
}
