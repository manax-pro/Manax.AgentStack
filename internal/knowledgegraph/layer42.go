package knowledgegraph

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// ClusterProjectionOptions controls server-side node aggregation for dense graph canvases.
type ClusterProjectionOptions struct {
	// CollapseKinds lists node kinds that should be replaced by one meta-node per kind.
	CollapseKinds []string `json:"collapse_kinds,omitempty"`
	// HiddenPredicates lists edge predicates omitted from the projected graph.
	HiddenPredicates []string `json:"hidden_predicates,omitempty"`
	// MinWeight removes edges below the given weight before edge bundling.
	MinWeight float64 `json:"min_weight,omitempty"`
	// Limit bounds the number of source nodes considered before projection. A zero value uses a conservative default.
	Limit int `json:"limit,omitempty"`
}

// ClusterMetaNode describes one collapsed group of source nodes shown as a single canvas node.
type ClusterMetaNode struct {
	// ID is the synthetic node ID used by projected edges.
	ID string `json:"id"`
	// Kind is the source node kind represented by this cluster.
	Kind string `json:"kind"`
	// Label is the compact UI label for this meta-node.
	Label string `json:"label"`
	// Count is the number of source nodes folded into this cluster.
	Count int `json:"count"`
	// SourceNodeIDs contains bounded source node IDs for drill-down and debugging.
	SourceNodeIDs []string `json:"source_node_ids,omitempty"`
}

// EdgeBundle summarizes parallel or cluster-rerouted edges that share endpoints and predicate.
type EdgeBundle struct {
	// ID is the synthetic stable identifier for the aggregated edge bundle.
	ID string `json:"id"`
	// From is the projected source node ID.
	From string `json:"from"`
	// To is the projected target node ID.
	To string `json:"to"`
	// Predicate is the relationship type shared by all bundled edges.
	Predicate string `json:"predicate"`
	// Count is the number of source graph edges represented by this bundle.
	Count int `json:"count"`
	// Weight is the maximum source edge weight in the bundle, useful for visual ranking.
	Weight float64 `json:"weight"`
	// AverageWeight is the mean source edge weight in the bundle.
	AverageWeight float64 `json:"average_weight"`
	// Confidence is the maximum source confidence in the bundle.
	Confidence float64 `json:"confidence"`
	// SourceEdgeIDs contains bounded source edge IDs that contributed to this bundle.
	SourceEdgeIDs []string `json:"source_edge_ids,omitempty"`
}

// ClusterProjectionResult contains a collapsed graph, bundled edges, and explanatory metadata for the Web UI.
type ClusterProjectionResult struct {
	// GeneratedAt is the UTC time when the projection was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Nodes contains visible original nodes plus synthetic cluster meta-nodes.
	Nodes []Node `json:"nodes"`
	// Edges contains representative projected edges derived from Bundles.
	Edges []Edge `json:"edges"`
	// Clusters describes synthetic meta-nodes in the projection.
	Clusters []ClusterMetaNode `json:"clusters,omitempty"`
	// Bundles contains aggregate edge metadata for labels and tooltips.
	Bundles []EdgeBundle `json:"bundles,omitempty"`
	// Explanation describes how the graph was projected.
	Explanation string `json:"explanation"`
}

// BuildClusterProjection creates a bounded collapsed graph projection with edge bundles for dense UI views.
func BuildClusterProjection(workspace Workspace, options ClusterProjectionOptions) ClusterProjectionResult {
	workspace.ensure()
	if options.Limit <= 0 {
		options.Limit = 300
	}
	if options.Limit > 1000 {
		options.Limit = 1000
	}
	options.MinWeight = clamp01(options.MinWeight)
	collapsedKinds := normalizedPredicateSet(options.CollapseKinds)
	hiddenPredicates := normalizedPredicateSet(options.HiddenPredicates)
	visibleNodes := selectProjectionNodes(workspace.Nodes, options.Limit)
	visibleNodeSet := map[string]Node{}
	for _, node := range visibleNodes {
		visibleNodeSet[node.ID] = node
	}
	clusters := buildClusterMetaNodes(visibleNodes, collapsedKinds)
	projectedNodes := make([]Node, 0, len(visibleNodes)+len(clusters))
	for _, node := range visibleNodes {
		if _, collapsed := collapsedKinds[node.Kind]; collapsed {
			continue
		}
		projectedNodes = append(projectedNodes, node)
	}
	for _, cluster := range clusters {
		projectedNodes = append(projectedNodes, Node{ID: cluster.ID, Kind: "cluster", Label: cluster.Label, Attributes: map[string]string{"source_kind": cluster.Kind, "count": intString(cluster.Count)}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	}
	bundles := map[string]*EdgeBundle{}
	for _, edge := range workspace.Edges {
		if _, ok := hiddenPredicates[edge.Predicate]; ok {
			continue
		}
		if options.MinWeight > 0 && edge.Weight < options.MinWeight {
			continue
		}
		fromNode, fromOK := visibleNodeSet[edge.From]
		toNode, toOK := visibleNodeSet[edge.To]
		if !fromOK || !toOK {
			continue
		}
		from := projectedNodeID(fromNode, collapsedKinds)
		to := projectedNodeID(toNode, collapsedKinds)
		if from == to {
			continue
		}
		key := from + "|" + edge.Predicate + "|" + to
		bundle := bundles[key]
		if bundle == nil {
			bundle = &EdgeBundle{ID: stableID("bundle", key), From: from, To: to, Predicate: edge.Predicate}
			bundles[key] = bundle
		}
		bundle.Count++
		bundle.AverageWeight += edge.Weight
		if edge.Weight > bundle.Weight {
			bundle.Weight = edge.Weight
		}
		if edge.Confidence > bundle.Confidence {
			bundle.Confidence = edge.Confidence
		}
		if len(bundle.SourceEdgeIDs) < 24 {
			bundle.SourceEdgeIDs = append(bundle.SourceEdgeIDs, edge.ID)
		}
	}
	bundleList := make([]EdgeBundle, 0, len(bundles))
	projectedEdges := make([]Edge, 0, len(bundles))
	for _, bundle := range bundles {
		if bundle.Count > 0 {
			bundle.AverageWeight = bundle.AverageWeight / float64(bundle.Count)
		}
		bundleList = append(bundleList, *bundle)
		projectedEdges = append(projectedEdges, Edge{ID: bundle.ID, From: bundle.From, To: bundle.To, Predicate: bundle.Predicate, Context: intString(bundle.Count) + " bundled edges", Confidence: bundle.Confidence, Weight: bundle.Weight, EvidenceCount: bundle.Count, SourceIDs: append([]string(nil), bundle.SourceEdgeIDs...), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	}
	sort.SliceStable(projectedNodes, func(left int, right int) bool {
		if projectedNodes[left].Kind == projectedNodes[right].Kind {
			return projectedNodes[left].Label < projectedNodes[right].Label
		}
		return projectedNodes[left].Kind < projectedNodes[right].Kind
	})
	sort.SliceStable(bundleList, func(left int, right int) bool {
		if bundleList[left].Weight == bundleList[right].Weight {
			return bundleList[left].ID < bundleList[right].ID
		}
		return bundleList[left].Weight > bundleList[right].Weight
	})
	sort.SliceStable(projectedEdges, func(left int, right int) bool {
		if projectedEdges[left].Weight == projectedEdges[right].Weight {
			return projectedEdges[left].ID < projectedEdges[right].ID
		}
		return projectedEdges[left].Weight > projectedEdges[right].Weight
	})
	return ClusterProjectionResult{GeneratedAt: time.Now().UTC(), Nodes: projectedNodes, Edges: projectedEdges, Clusters: clusters, Bundles: bundleList, Explanation: "Projection collapses selected node kinds into meta-nodes and bundles projected edges by source, predicate, and target to keep dense graphs readable."}
}

func selectProjectionNodes(nodes []Node, limit int) []Node {
	copyNodes := append([]Node(nil), nodes...)
	sort.SliceStable(copyNodes, func(left int, right int) bool {
		if len(copyNodes[left].SourceIDs) == len(copyNodes[right].SourceIDs) {
			if copyNodes[left].Kind == copyNodes[right].Kind {
				return copyNodes[left].Label < copyNodes[right].Label
			}
			return copyNodes[left].Kind < copyNodes[right].Kind
		}
		return len(copyNodes[left].SourceIDs) > len(copyNodes[right].SourceIDs)
	})
	if len(copyNodes) > limit {
		copyNodes = copyNodes[:limit]
	}
	return copyNodes
}

func buildClusterMetaNodes(nodes []Node, collapsedKinds map[string]struct{}) []ClusterMetaNode {
	if len(collapsedKinds) == 0 {
		return nil
	}
	clustersByKind := map[string]*ClusterMetaNode{}
	for _, node := range nodes {
		if _, ok := collapsedKinds[node.Kind]; !ok {
			continue
		}
		cluster := clustersByKind[node.Kind]
		if cluster == nil {
			cluster = &ClusterMetaNode{ID: clusterNodeID(node.Kind), Kind: node.Kind, Label: strings.Title(strings.ReplaceAll(node.Kind, "_", " "))}
			clustersByKind[node.Kind] = cluster
		}
		cluster.Count++
		if len(cluster.SourceNodeIDs) < 50 {
			cluster.SourceNodeIDs = append(cluster.SourceNodeIDs, node.ID)
		}
	}
	clusters := make([]ClusterMetaNode, 0, len(clustersByKind))
	for _, cluster := range clustersByKind {
		cluster.Label = cluster.Label + " (" + intString(cluster.Count) + ")"
		clusters = append(clusters, *cluster)
	}
	sort.SliceStable(clusters, func(left int, right int) bool { return clusters[left].Kind < clusters[right].Kind })
	return clusters
}

func projectedNodeID(node Node, collapsedKinds map[string]struct{}) string {
	if _, ok := collapsedKinds[node.Kind]; ok {
		return clusterNodeID(node.Kind)
	}
	return node.ID
}

func clusterNodeID(kind string) string {
	return "cluster:" + normalizeToken(kind)
}

func intString(value int) string {
	return strconv.Itoa(value)
}
