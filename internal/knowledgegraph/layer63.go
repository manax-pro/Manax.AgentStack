package knowledgegraph

import (
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	// GraphCorrectionOperationUpsert inserts or replaces one manual node or edge overlay entry.
	GraphCorrectionOperationUpsert = "upsert"
	// GraphCorrectionOperationDelete removes one node or edge from the effective graph while retaining an auditable tombstone.
	GraphCorrectionOperationDelete = "delete"
	// GraphCorrectionTargetNode identifies a correction that affects a graph node.
	GraphCorrectionTargetNode = "node"
	// GraphCorrectionTargetEdge identifies a correction that affects a graph edge.
	GraphCorrectionTargetEdge = "edge"
	// GraphCorrectionConfirmationPhrase is the explicit operator confirmation required before persisting graph corrections.
	GraphCorrectionConfirmationPhrase = "APPLY"
)

var graphCorrectionSecretPattern = regexp.MustCompile(`(?i)(seed|mnemonic|private[_ -]?key|secret[_ -]?phrase|api[_ -]?secret|api[_ -]?key|passphrase|bearer[_ -]?token|access[_ -]?token)`)

// GraphCorrection records one rebuild-safe operator edit over the generated knowledge graph projection.
type GraphCorrection struct {
	// ID is the stable local identifier for the correction entry.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the correction was first persisted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the correction was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Operation is upsert or delete.
	Operation string `json:"operation"`
	// Target is node or edge.
	Target string `json:"target"`
	// TargetID is the node or edge ID affected by delete corrections and optional for upserts.
	TargetID string `json:"target_id,omitempty"`
	// Node stores the replacement node payload when Target is node and Operation is upsert.
	Node *Node `json:"node,omitempty"`
	// Edge stores the replacement edge payload when Target is edge and Operation is upsert.
	Edge *Edge `json:"edge,omitempty"`
	// PreviousNode stores the graph-projection node observed before this correction was applied.
	PreviousNode *Node `json:"previous_node,omitempty"`
	// PreviousEdge stores the graph-projection edge observed before this correction was applied.
	PreviousEdge *Edge `json:"previous_edge,omitempty"`
	// Reason stores bounded operator rationale for audit review.
	Reason string `json:"reason,omitempty"`
	// Actor identifies the UI, CLI, importer, or review tool that created the correction.
	Actor string `json:"actor,omitempty"`
	// Confirmed records explicit final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY before the correction can be persisted.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// GraphCorrectionReport summarizes rebuild-safe correction overlay coverage and structural warnings.
type GraphCorrectionReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Total is the number of persisted correction entries.
	Total int `json:"total"`
	// ByOperation counts correction entries by operation.
	ByOperation map[string]int `json:"by_operation"`
	// ByTarget counts correction entries by target kind.
	ByTarget map[string]int `json:"by_target"`
	// ManualNodes is the number of upsert node corrections currently in the overlay.
	ManualNodes int `json:"manual_nodes"`
	// ManualEdges is the number of upsert edge corrections currently in the overlay.
	ManualEdges int `json:"manual_edges"`
	// Tombstones is the number of delete corrections retained for rebuild-safe suppression.
	Tombstones int `json:"tombstones"`
	// Findings contains deterministic operator-facing observations about the correction overlay.
	Findings []string `json:"findings"`
	// Checklist lists governance controls for safe graph editing and rebuilds.
	Checklist []string `json:"checklist"`
}

// ApplyCorrection persists one confirmed graph correction and reapplies the complete overlay.
func (s *Store) ApplyCorrection(correction GraphCorrection) (Workspace, GraphCorrection, error) {
	if s == nil {
		return Workspace{}, GraphCorrection{}, errors.New("knowledge graph store is disabled")
	}
	now := time.Now().UTC()
	correction = normalizeGraphCorrection(correction, now)
	if err := validateGraphCorrection(correction); err != nil {
		return Workspace{}, GraphCorrection{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Workspace{}, GraphCorrection{}, err
	}
	matched := false
	for index := range workspace.Corrections {
		if workspace.Corrections[index].ID != correction.ID {
			continue
		}
		existing := workspace.Corrections[index]
		removeGraphCorrectionArtifacts(&workspace, correction.ID)
		captureGraphCorrectionPrevious(&correction, workspace, &existing)
		correction.CreatedAt = existing.CreatedAt
		correction.UpdatedAt = now
		workspace.Corrections[index] = correction
		matched = true
		break
	}
	if !matched {
		captureGraphCorrectionPrevious(&correction, workspace, nil)
	}
	if !matched {
		workspace.Corrections = append(workspace.Corrections, correction)
	}
	workspace.Corrections = normalizeGraphCorrections(workspace.Corrections)
	applyGraphCorrections(&workspace)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return Workspace{}, GraphCorrection{}, err
	}
	return workspace, correction, nil
}

// DeleteCorrection removes one stored graph correction and reapplies the remaining overlay.
func (s *Store) DeleteCorrection(id string) (Workspace, bool, error) {
	if s == nil {
		return Workspace{}, false, errors.New("knowledge graph store is disabled")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return Workspace{}, false, errors.New("correction id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Workspace{}, false, err
	}
	kept := workspace.Corrections[:0]
	deleted := false
	for _, item := range workspace.Corrections {
		if item.ID == id {
			deleted = true
			continue
		}
		kept = append(kept, item)
	}
	if !deleted {
		return workspace, false, nil
	}
	removeGraphCorrectionArtifacts(&workspace, id)
	workspace.Corrections = kept
	applyGraphCorrections(&workspace)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return Workspace{}, false, err
	}
	return workspace, true, nil
}

// CorrectionReport returns deterministic overlay governance diagnostics for the current graph workspace.
func (s *Store) CorrectionReport() (GraphCorrectionReport, error) {
	if s == nil {
		return GraphCorrectionReport{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return GraphCorrectionReport{}, err
	}
	return BuildGraphCorrectionReport(workspace), nil
}

// BuildGraphCorrectionReport summarizes correction overlay state for API and Web UI callers.
func BuildGraphCorrectionReport(workspace Workspace) GraphCorrectionReport {
	workspace.ensure()
	report := GraphCorrectionReport{GeneratedAt: time.Now().UTC(), ByOperation: map[string]int{}, ByTarget: map[string]int{}, Checklist: []string{"Use corrections for operator-owned graph presentation fixes, not as a replacement for source people-memory review.", "Keep delete corrections as tombstones when automatic rebuilds would otherwise recreate an incorrect node or edge.", "Do not place private keys, seed phrases, API secrets, or raw contact values into correction labels, reasons, or attributes.", "Prefer editing the underlying people-memory record when the fact itself is wrong and should affect future graph projections."}}
	for _, correction := range workspace.Corrections {
		operation := normalizeGraphCorrectionOperation(correction.Operation)
		target := normalizeGraphCorrectionTarget(correction.Target)
		report.Total++
		report.ByOperation[operation]++
		report.ByTarget[target]++
		if operation == GraphCorrectionOperationDelete {
			report.Tombstones++
			continue
		}
		if target == GraphCorrectionTargetNode {
			report.ManualNodes++
		} else if target == GraphCorrectionTargetEdge {
			report.ManualEdges++
		}
	}
	if report.Total == 0 {
		report.Findings = append(report.Findings, "No graph correction overlay entries exist; the graph is currently a direct projection plus saved views.")
		return report
	}
	if report.Tombstones > 0 {
		report.Findings = append(report.Findings, "Delete corrections are retained as rebuild-safe tombstones and should be reviewed when source people-memory facts are corrected.")
	}
	if report.ManualEdges > 0 {
		report.Findings = append(report.Findings, "Manual edge corrections can create relationships that are not present in the source people-memory workspace; keep reasons explicit.")
	}
	if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, "Graph correction overlay is present and has no deterministic structural warnings.")
	}
	return report
}

// applyGraphCorrections overlays stored operator edits onto the effective graph workspace.
func applyGraphCorrections(workspace *Workspace) {
	if workspace == nil || len(workspace.Corrections) == 0 {
		return
	}
	nodes := make(map[string]Node, len(workspace.Nodes)+len(workspace.Corrections))
	for _, node := range workspace.Nodes {
		nodes[node.ID] = node
	}
	edges := make(map[string]Edge, len(workspace.Edges)+len(workspace.Corrections))
	for _, edge := range workspace.Edges {
		edges[edge.ID] = edge
	}
	for _, correction := range normalizeGraphCorrections(workspace.Corrections) {
		switch correction.Operation {
		case GraphCorrectionOperationDelete:
			if correction.Target == GraphCorrectionTargetNode {
				delete(nodes, correction.TargetID)
				for id, edge := range edges {
					if edge.From == correction.TargetID || edge.To == correction.TargetID {
						delete(edges, id)
					}
				}
			} else if correction.Target == GraphCorrectionTargetEdge {
				delete(edges, correction.TargetID)
			}
		case GraphCorrectionOperationUpsert:
			if correction.Target == GraphCorrectionTargetNode && correction.Node != nil {
				nodes[correction.Node.ID] = *correction.Node
			} else if correction.Target == GraphCorrectionTargetEdge && correction.Edge != nil {
				edges[correction.Edge.ID] = *correction.Edge
			}
		}
	}
	workspace.Nodes = make([]Node, 0, len(nodes))
	for _, node := range nodes {
		workspace.Nodes = append(workspace.Nodes, node)
	}
	workspace.Edges = make([]Edge, 0, len(edges))
	for _, edge := range edges {
		workspace.Edges = append(workspace.Edges, edge)
	}
	sortNodes(workspace.Nodes)
	sortEdges(workspace.Edges)
}

// removeGraphCorrectionArtifacts removes nodes and edges created by one manual upsert correction.
func removeGraphCorrectionArtifacts(workspace *Workspace, correctionID string) {
	if workspace == nil || correctionID == "" {
		return
	}
	marker := "graph_correction:" + correctionID
	removedNodes := map[string]struct{}{}
	keptNodes := workspace.Nodes[:0]
	for _, node := range workspace.Nodes {
		if containsSourceID(node.SourceIDs, marker) {
			removedNodes[node.ID] = struct{}{}
			continue
		}
		keptNodes = append(keptNodes, node)
	}
	workspace.Nodes = keptNodes
	keptEdges := workspace.Edges[:0]
	for _, edge := range workspace.Edges {
		if containsSourceID(edge.SourceIDs, marker) {
			continue
		}
		if _, ok := removedNodes[edge.From]; ok {
			continue
		}
		if _, ok := removedNodes[edge.To]; ok {
			continue
		}
		keptEdges = append(keptEdges, edge)
	}
	workspace.Edges = keptEdges
}

// containsSourceID reports whether a graph node or edge carries one provenance marker.
func containsSourceID(values []string, marker string) bool {
	for _, value := range values {
		if value == marker {
			return true
		}
	}
	return false
}

// normalizeGraphCorrections canonicalizes and deduplicates correction entries for durable storage.
func normalizeGraphCorrections(corrections []GraphCorrection) []GraphCorrection {
	result := make([]GraphCorrection, 0, len(corrections))
	seen := map[string]struct{}{}
	for _, correction := range corrections {
		correction = normalizeGraphCorrection(correction, correction.UpdatedAt)
		if correction.ID == "" || correction.Operation == "" || correction.Target == "" {
			continue
		}
		if _, ok := seen[correction.ID]; ok {
			continue
		}
		seen[correction.ID] = struct{}{}
		result = append(result, correction)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].Target != result[right].Target {
			return result[left].Target < result[right].Target
		}
		if result[left].Operation != result[right].Operation {
			return result[left].Operation < result[right].Operation
		}
		return result[left].ID < result[right].ID
	})
	return result
}

// normalizeGraphCorrection bounds fields and fills stable node, edge, and correction identifiers.
func normalizeGraphCorrection(correction GraphCorrection, now time.Time) GraphCorrection {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	correction.ID = strings.TrimSpace(correction.ID)
	correction.Operation = normalizeGraphCorrectionOperation(correction.Operation)
	correction.Target = normalizeGraphCorrectionTarget(correction.Target)
	correction.TargetID = strings.TrimSpace(correction.TargetID)
	correction.Reason = boundedLabel(correction.Reason)
	correction.Actor = boundedLabel(correction.Actor)
	correction.ConfirmationPhrase = strings.TrimSpace(correction.ConfirmationPhrase)
	if correction.CreatedAt.IsZero() {
		correction.CreatedAt = now
	}
	if correction.UpdatedAt.IsZero() {
		correction.UpdatedAt = now
	}
	if correction.Node != nil {
		node := normalizeCorrectionNode(*correction.Node, now, correction.ID)
		correction.Node = &node
		if correction.TargetID == "" {
			correction.TargetID = node.ID
		}
	}
	if correction.Edge != nil {
		edge := normalizeCorrectionEdge(*correction.Edge, now, correction.ID)
		correction.Edge = &edge
		if correction.TargetID == "" {
			correction.TargetID = edge.ID
		}
	}
	if correction.ID == "" {
		correction.ID = stableID("correction", correction.Operation, correction.Target, correction.TargetID, correction.Reason, correction.CreatedAt.Format(time.RFC3339Nano))
	}
	if correction.Node != nil {
		node := normalizeCorrectionNode(*correction.Node, now, correction.ID)
		correction.Node = &node
	}
	if correction.Edge != nil {
		edge := normalizeCorrectionEdge(*correction.Edge, now, correction.ID)
		correction.Edge = &edge
	}
	if correction.PreviousNode != nil {
		node := normalizeGraphSnapshotNode(*correction.PreviousNode)
		correction.PreviousNode = &node
	}
	if correction.PreviousEdge != nil {
		edge := normalizeGraphSnapshotEdge(*correction.PreviousEdge)
		correction.PreviousEdge = &edge
	}
	return correction
}

// normalizeCorrectionNode bounds one manually corrected node payload.
func normalizeCorrectionNode(node Node, now time.Time, correctionID string) Node {
	node.Kind = nonEmptyToken(node.Kind, NodeOntologyFacet)
	node.Label = boundedLabel(node.Label)
	if node.Label == "" {
		node.Label = node.Kind
	}
	if strings.TrimSpace(node.ID) == "" {
		node.ID = stableID("node", node.Kind, node.Label)
	} else {
		node.ID = strings.TrimSpace(node.ID)
	}
	if node.CreatedAt.IsZero() {
		node.CreatedAt = now
	}
	node.UpdatedAt = now
	node.SourceIDs = appendUnique(node.SourceIDs, "graph_correction:"+correctionID)
	if len(node.Attributes) > 0 {
		attrs := map[string]string{}
		for key, value := range node.Attributes {
			key = normalizeToken(key)
			value = boundedLabel(value)
			if key != "" && value != "" {
				attrs[key] = value
			}
		}
		node.Attributes = attrs
	}
	return node
}

// normalizeCorrectionEdge bounds one manually corrected edge payload.
func normalizeCorrectionEdge(edge Edge, now time.Time, correctionID string) Edge {
	edge.From = strings.TrimSpace(edge.From)
	edge.To = strings.TrimSpace(edge.To)
	edge.Predicate = nonEmptyToken(edge.Predicate, EdgeHasFacet)
	edge.Context = boundedLabel(edge.Context)
	if strings.TrimSpace(edge.ID) == "" {
		edge.ID = stableID("edge", edge.From, edge.Predicate, edge.To, edge.Context)
	} else {
		edge.ID = strings.TrimSpace(edge.ID)
	}
	if edge.CreatedAt.IsZero() {
		edge.CreatedAt = now
	}
	edge.UpdatedAt = now
	edge.Confidence = clamp01(edge.Confidence)
	edge.Weight = clamp01(edge.Weight)
	if edge.Weight == 0 && edge.Confidence > 0 {
		edge.Weight = edge.Confidence
	}
	if edge.WeightComponents == nil && edge.Weight > 0 {
		edge.WeightComponents = map[string]float64{"operator_overlay": edge.Weight}
	}
	edge.SourceIDs = appendUnique(edge.SourceIDs, "graph_correction:"+correctionID)
	return edge
}

// captureGraphCorrectionPrevious preserves the best available pre-overlay graph object for diff and review reports.
func captureGraphCorrectionPrevious(correction *GraphCorrection, workspace Workspace, existing *GraphCorrection) {
	if correction == nil {
		return
	}
	if existing != nil {
		if correction.Target == GraphCorrectionTargetNode && correction.PreviousNode == nil && existing.PreviousNode != nil {
			node := *existing.PreviousNode
			correction.PreviousNode = &node
			return
		}
		if correction.Target == GraphCorrectionTargetEdge && correction.PreviousEdge == nil && existing.PreviousEdge != nil {
			edge := *existing.PreviousEdge
			correction.PreviousEdge = &edge
			return
		}
	}
	if correction.Target == GraphCorrectionTargetNode && correction.PreviousNode == nil {
		targetID := correction.TargetID
		if targetID == "" && correction.Node != nil {
			targetID = correction.Node.ID
		}
		if node, ok := findGraphNode(workspace.Nodes, targetID); ok {
			copy := normalizeGraphSnapshotNode(node)
			correction.PreviousNode = &copy
		}
		return
	}
	if correction.Target == GraphCorrectionTargetEdge && correction.PreviousEdge == nil {
		targetID := correction.TargetID
		if targetID == "" && correction.Edge != nil {
			targetID = correction.Edge.ID
		}
		if edge, ok := findGraphEdge(workspace.Edges, targetID); ok {
			copy := normalizeGraphSnapshotEdge(edge)
			correction.PreviousEdge = &copy
		}
	}
}

// normalizeGraphSnapshotNode bounds a preserved graph node without adding correction provenance markers.
func normalizeGraphSnapshotNode(node Node) Node {
	node.ID = strings.TrimSpace(node.ID)
	node.Kind = nonEmptyToken(node.Kind, NodeOntologyFacet)
	node.Label = boundedLabel(node.Label)
	node.SourceIDs = normalizeStringSet(node.SourceIDs)
	if len(node.Attributes) > 0 {
		attrs := map[string]string{}
		for key, value := range node.Attributes {
			key = normalizeToken(key)
			value = boundedLabel(value)
			if key != "" && value != "" {
				attrs[key] = value
			}
		}
		node.Attributes = attrs
	}
	return node
}

// normalizeGraphSnapshotEdge bounds a preserved graph edge without adding correction provenance markers.
func normalizeGraphSnapshotEdge(edge Edge) Edge {
	edge.ID = strings.TrimSpace(edge.ID)
	edge.From = strings.TrimSpace(edge.From)
	edge.To = strings.TrimSpace(edge.To)
	edge.Predicate = nonEmptyToken(edge.Predicate, EdgeHasFacet)
	edge.Context = boundedLabel(edge.Context)
	edge.Confidence = clamp01(edge.Confidence)
	edge.Weight = clamp01(edge.Weight)
	edge.SourceIDs = normalizeStringSet(edge.SourceIDs)
	if len(edge.WeightComponents) > 0 {
		components := map[string]float64{}
		for key, value := range edge.WeightComponents {
			key = normalizeToken(key)
			if key != "" {
				components[key] = clamp01(value)
			}
		}
		edge.WeightComponents = components
	}
	return edge
}

// normalizeStringSet returns a sorted unique copy of string identifiers.
func normalizeStringSet(values []string) []string {
	result := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// findGraphNode returns one node by identifier.
func findGraphNode(nodes []Node, id string) (Node, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Node{}, false
	}
	for _, node := range nodes {
		if node.ID == id {
			return node, true
		}
	}
	return Node{}, false
}

// findGraphEdge returns one edge by identifier.
func findGraphEdge(edges []Edge, id string) (Edge, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Edge{}, false
	}
	for _, edge := range edges {
		if edge.ID == id {
			return edge, true
		}
	}
	return Edge{}, false
}

// validateGraphCorrection checks confirmation, target payload, and secret-hygiene constraints.
func validateGraphCorrection(correction GraphCorrection) error {
	if !correction.Confirmed || correction.ConfirmationPhrase != GraphCorrectionConfirmationPhrase {
		return errors.New("graph correction requires confirmed=true and confirmation_phrase=APPLY")
	}
	if correction.Operation != GraphCorrectionOperationUpsert && correction.Operation != GraphCorrectionOperationDelete {
		return errors.New("graph correction operation must be upsert or delete")
	}
	if correction.Target != GraphCorrectionTargetNode && correction.Target != GraphCorrectionTargetEdge {
		return errors.New("graph correction target must be node or edge")
	}
	if graphCorrectionContainsSecret(correction) {
		return errors.New("graph correction contains credential-like text")
	}
	if correction.Operation == GraphCorrectionOperationDelete {
		if correction.TargetID == "" {
			return errors.New("delete graph correction requires target_id")
		}
		return nil
	}
	if correction.Target == GraphCorrectionTargetNode {
		if correction.Node == nil || strings.TrimSpace(correction.Node.ID) == "" || strings.TrimSpace(correction.Node.Label) == "" {
			return errors.New("node upsert graph correction requires a node id and label")
		}
		return nil
	}
	if correction.Edge == nil || strings.TrimSpace(correction.Edge.ID) == "" || strings.TrimSpace(correction.Edge.From) == "" || strings.TrimSpace(correction.Edge.To) == "" || strings.TrimSpace(correction.Edge.Predicate) == "" {
		return errors.New("edge upsert graph correction requires edge id, from, to, and predicate")
	}
	return nil
}

// graphCorrectionContainsSecret rejects credential-like text in correction labels, reasons, and attributes.
func graphCorrectionContainsSecret(correction GraphCorrection) bool {
	values := []string{correction.ID, correction.TargetID, correction.Reason, correction.Actor}
	if correction.Node != nil {
		values = append(values, correction.Node.ID, correction.Node.Kind, correction.Node.Label)
		for key, value := range correction.Node.Attributes {
			values = append(values, key, value)
		}
	}
	if correction.Edge != nil {
		values = append(values, correction.Edge.ID, correction.Edge.From, correction.Edge.To, correction.Edge.Predicate, correction.Edge.Context)
	}
	for _, value := range values {
		if graphCorrectionSecretPattern.MatchString(value) {
			return true
		}
	}
	return false
}

// normalizeGraphCorrectionOperation maps user-facing operation text to canonical overlay operations.
func normalizeGraphCorrectionOperation(operation string) string {
	switch strings.ToLower(strings.TrimSpace(operation)) {
	case "add", "edit", "replace", "update", GraphCorrectionOperationUpsert:
		return GraphCorrectionOperationUpsert
	case "remove", "tombstone", GraphCorrectionOperationDelete:
		return GraphCorrectionOperationDelete
	default:
		return ""
	}
}

// normalizeGraphCorrectionTarget maps user-facing target text to canonical overlay target kinds.
func normalizeGraphCorrectionTarget(target string) string {
	switch strings.ToLower(strings.TrimSpace(target)) {
	case "vertex", "vertices", "nodes", GraphCorrectionTargetNode:
		return GraphCorrectionTargetNode
	case "relationship", "relationships", "link", "links", "edges", GraphCorrectionTargetEdge:
		return GraphCorrectionTargetEdge
	default:
		return ""
	}
}
