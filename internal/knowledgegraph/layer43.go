package knowledgegraph

import (
	"errors"
	"sort"
	"strings"
	"time"
)

// ProjectionDrillDownRequest identifies a cluster meta-node, projected bundle, or explicit source IDs to expand.
type ProjectionDrillDownRequest struct {
	// NodeID identifies a projected cluster node such as cluster:preference or a normal graph node.
	NodeID string `json:"node_id,omitempty"`
	// EdgeID identifies a projected bundle edge whose source edge IDs should be expanded.
	EdgeID string `json:"edge_id,omitempty"`
	// SourceNodeIDs explicitly lists source node IDs to include in the drill-down result.
	SourceNodeIDs []string `json:"source_node_ids,omitempty"`
	// SourceEdgeIDs explicitly lists source edge IDs to include in the drill-down result.
	SourceEdgeIDs []string `json:"source_edge_ids,omitempty"`
	// Limit bounds returned nodes and edges for interactive UI latency.
	Limit int `json:"limit,omitempty"`
}

// ProjectionDrillDownResult contains the original subgraph behind one collapsed meta-node or edge bundle.
type ProjectionDrillDownResult struct {
	// GeneratedAt is the UTC time when the drill-down was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Nodes contains source graph nodes relevant to the selected projection item.
	Nodes []Node `json:"nodes"`
	// Edges contains source graph edges relevant to the selected projection item.
	Edges []Edge `json:"edges"`
	// Query records the normalized drill-down request.
	Query ProjectionDrillDownRequest `json:"query"`
	// Explanation describes how source nodes and edges were selected.
	Explanation string `json:"explanation"`
}

// BuildProjectionDrillDown expands a projected cluster node or edge bundle into original graph nodes and edges.
func BuildProjectionDrillDown(workspace Workspace, request ProjectionDrillDownRequest) ProjectionDrillDownResult {
	workspace.ensure()
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 200
	}
	nodeIDs := normalizedIDMap(request.SourceNodeIDs)
	edgeIDs := normalizedIDMap(request.SourceEdgeIDs)
	expandIncident := false
	if kind, ok := clusterKindFromNodeID(request.NodeID); ok {
		expandIncident = true
		for _, node := range workspace.Nodes {
			if node.Kind == kind {
				nodeIDs[node.ID] = struct{}{}
			}
		}
	}
	if strings.TrimSpace(request.NodeID) != "" {
		nodeID := strings.TrimSpace(request.NodeID)
		for _, node := range workspace.Nodes {
			if node.ID == nodeID {
				nodeIDs[node.ID] = struct{}{}
			}
		}
	}
	if strings.TrimSpace(request.EdgeID) != "" {
		edgeID := strings.TrimSpace(request.EdgeID)
		for _, edge := range workspace.Edges {
			if edge.ID == edgeID || containsString(edge.SourceIDs, edgeID) {
				edgeIDs[edge.ID] = struct{}{}
				nodeIDs[edge.From] = struct{}{}
				nodeIDs[edge.To] = struct{}{}
			}
		}
	}
	for _, edge := range workspace.Edges {
		if expandIncident {
			if _, ok := nodeIDs[edge.From]; ok {
				edgeIDs[edge.ID] = struct{}{}
				nodeIDs[edge.To] = struct{}{}
			}
			if _, ok := nodeIDs[edge.To]; ok {
				edgeIDs[edge.ID] = struct{}{}
				nodeIDs[edge.From] = struct{}{}
			}
		}
		_, fromSelected := nodeIDs[edge.From]
		_, toSelected := nodeIDs[edge.To]
		_, edgeSelected := edgeIDs[edge.ID]
		if edgeSelected || (fromSelected && toSelected) {
			edgeIDs[edge.ID] = struct{}{}
			nodeIDs[edge.From] = struct{}{}
			nodeIDs[edge.To] = struct{}{}
		}
	}
	nodes := make([]Node, 0, len(nodeIDs))
	for _, node := range workspace.Nodes {
		if _, ok := nodeIDs[node.ID]; ok {
			nodes = append(nodes, node)
			if len(nodes) >= request.Limit {
				break
			}
		}
	}
	edges := make([]Edge, 0, len(edgeIDs))
	for _, edge := range workspace.Edges {
		if _, ok := edgeIDs[edge.ID]; ok {
			edges = append(edges, edge)
			if len(edges) >= request.Limit {
				break
			}
		}
	}
	sort.SliceStable(nodes, func(left int, right int) bool {
		if nodes[left].Kind == nodes[right].Kind {
			return nodes[left].Label < nodes[right].Label
		}
		return nodes[left].Kind < nodes[right].Kind
	})
	sort.SliceStable(edges, func(left int, right int) bool {
		if edges[left].Weight == edges[right].Weight {
			return edges[left].ID < edges[right].ID
		}
		return edges[left].Weight > edges[right].Weight
	})
	request.SourceNodeIDs = sortedMapKeys(nodeIDs, request.Limit)
	request.SourceEdgeIDs = sortedMapKeys(edgeIDs, request.Limit)
	return ProjectionDrillDownResult{GeneratedAt: time.Now().UTC(), Nodes: nodes, Edges: edges, Query: request, Explanation: "Drill-down expands collapsed cluster nodes and bundled projected edges back to bounded source graph nodes and source graph edges."}
}

// ProjectionDrillDown returns original graph nodes and edges behind a projected cluster or bundle from the store.
func (s *Store) ProjectionDrillDown(request ProjectionDrillDownRequest) (ProjectionDrillDownResult, error) {
	if s == nil {
		return ProjectionDrillDownResult{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ProjectionDrillDownResult{}, err
	}
	return BuildProjectionDrillDown(workspace, request), nil
}

func clusterKindFromNodeID(nodeID string) (string, bool) {
	nodeID = strings.TrimSpace(nodeID)
	if !strings.HasPrefix(nodeID, "cluster:") {
		return "", false
	}
	kind := normalizeToken(strings.TrimPrefix(nodeID, "cluster:"))
	return kind, kind != ""
}

func normalizedIDMap(values []string) map[string]struct{} {
	result := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result[value] = struct{}{}
		}
	}
	return result
}

func sortedMapKeys(values map[string]struct{}, limit int) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if limit > 0 && len(keys) > limit {
		keys = keys[:limit]
	}
	return keys
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
