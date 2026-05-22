package knowledgegraph

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"
)

// NestedOverlayRequest identifies a projected graph item and requests an inspectable nested source subgraph overlay.
type NestedOverlayRequest struct {
	// DrillDown is the low-level source selector used to expand cluster nodes or bundled projected edges.
	DrillDown ProjectionDrillDownRequest `json:"drilldown"`
	// Layout asks the overlay builder to include deterministic local coordinates for the returned source subgraph.
	Layout LayoutOptions `json:"layout"`
	// IncludeBoundaryEdges includes edges between selected source nodes and one-hop outside neighbors when true.
	IncludeBoundaryEdges bool `json:"include_boundary_edges,omitempty"`
}

// NestedOverlayResult is a self-contained drill-down overlay payload for graph-canvas nested subgraph display.
type NestedOverlayResult struct {
	// GeneratedAt is the UTC time when the overlay was built.
	GeneratedAt time.Time `json:"generated_at"`
	// DrillDown contains the bounded source nodes and edges behind the projected item.
	DrillDown ProjectionDrillDownResult `json:"drilldown"`
	// Layout contains deterministic canvas coordinates for the nested subgraph.
	Layout LayoutResult `json:"layout"`
	// NodeKinds counts source nodes by kind so the UI can summarize dense overlays.
	NodeKinds map[string]int `json:"node_kinds"`
	// EdgePredicates counts source edges by predicate for legend and filtering controls.
	EdgePredicates map[string]int `json:"edge_predicates"`
	// Explanation describes the overlay boundary for non-expert users.
	Explanation string `json:"explanation"`
}

// KuzuManagedSmokeRequest controls a managed Kuzu CLI install and COPY bootstrap smoke run.
type KuzuManagedSmokeRequest struct {
	// Install controls managed-local CLI discovery or download.
	Install KuzuInstallConfig `json:"install"`
	// Sync controls the Kuzu database path, arguments, and bootstrap mode used by the smoke run.
	Sync KuzuSyncConfig `json:"sync"`
	// SkipQuery skips a post-bootstrap smoke query when true.
	SkipQuery bool `json:"skip_query,omitempty"`
}

// KuzuManagedSmokeResult records the installation, bootstrap, and optional query phases of a Kuzu smoke run.
type KuzuManagedSmokeResult struct {
	// GeneratedAt is the UTC time when the smoke result was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Install contains the managed CLI discovery or installation result.
	Install KuzuInstallResult `json:"install"`
	// Sync contains the COPY or inline bootstrap result.
	Sync KuzuSyncResult `json:"sync"`
	// Query contains the optional post-bootstrap query result.
	Query KuzuQueryResult `json:"query,omitempty"`
	// Status is skipped, passed, or failed.
	Status string `json:"status"`
	// Error stores a bounded failure message when a phase failed.
	Error string `json:"error,omitempty"`
}

// BuildNestedOverlay expands a projected item and assigns local overlay coordinates for source graph inspection.
func BuildNestedOverlay(workspace Workspace, request NestedOverlayRequest) NestedOverlayResult {
	workspace.ensure()
	if request.DrillDown.Limit <= 0 {
		request.DrillDown.Limit = 160
	}
	drilldown := BuildProjectionDrillDown(workspace, request.DrillDown)
	overlayWorkspace := Workspace{Version: workspace.Version, CreatedAt: workspace.CreatedAt, UpdatedAt: workspace.UpdatedAt, Nodes: drilldown.Nodes, Edges: drilldown.Edges, BuildInfo: BuildInfo{BuiltAt: time.Now().UTC(), Source: "projection_overlay", NodeCount: len(drilldown.Nodes), EdgeCount: len(drilldown.Edges), Caveat: "Nested overlays are bounded source-subgraphs for inspection, not a separate authoritative graph."}}
	if request.IncludeBoundaryEdges {
		overlayWorkspace = addOverlayBoundaryEdges(workspace, overlayWorkspace, request.DrillDown.Limit)
	}
	layoutOptions := request.Layout
	if layoutOptions.Width <= 0 {
		layoutOptions.Width = 760
	}
	if layoutOptions.Height <= 0 {
		layoutOptions.Height = 420
	}
	if layoutOptions.Iterations <= 0 {
		layoutOptions.Iterations = 60
	}
	layout := ForceLayoutWorkspace(overlayWorkspace, layoutOptions)
	result := NestedOverlayResult{GeneratedAt: time.Now().UTC(), DrillDown: drilldown, Layout: layout, NodeKinds: map[string]int{}, EdgePredicates: map[string]int{}, Explanation: "This overlay expands the selected projected cluster or bundle into the original bounded source subgraph. Use the source IDs to trace every visible overlay item back to the authoritative graph."}
	for _, node := range overlayWorkspace.Nodes {
		result.NodeKinds[node.Kind]++
	}
	for _, edge := range overlayWorkspace.Edges {
		result.EdgePredicates[edge.Predicate]++
	}
	return result
}

// ProjectionOverlay returns a nested source-subgraph overlay from the current store snapshot.
func (s *Store) ProjectionOverlay(request NestedOverlayRequest) (NestedOverlayResult, error) {
	if s == nil {
		return NestedOverlayResult{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return NestedOverlayResult{}, err
	}
	return BuildNestedOverlay(workspace, request), nil
}

// RunManagedKuzuSmokeTest installs or locates Kuzu, bootstraps a tiny graph, and optionally runs a query.
func RunManagedKuzuSmokeTest(ctx context.Context, request KuzuManagedSmokeRequest) (KuzuManagedSmokeResult, error) {
	result := KuzuManagedSmokeResult{GeneratedAt: time.Now().UTC(), Status: "failed"}
	install, err := EnsureKuzuCLI(ctx, request.Install)
	result.Install = install
	if err != nil {
		result.Error = err.Error()
		return result, err
	}
	if strings.TrimSpace(install.Executable) == "" {
		result.Status = "skipped"
		result.Error = "kuzu executable was not available after managed install check"
		return result, nil
	}
	workspace := smokeWorkspace()
	syncCfg := request.Sync
	syncCfg.Enabled = true
	syncCfg.Executable = install.Executable
	if strings.TrimSpace(syncCfg.BootstrapMode) == "" {
		syncCfg.BootstrapMode = KuzuBootstrapModeCSV
	}
	if syncCfg.CSVThreshold <= 0 {
		syncCfg.CSVThreshold = 1
	}
	if syncCfg.Timeout <= 0 {
		syncCfg.Timeout = 20 * time.Second
	}
	syncResult, syncErr := SyncWorkspaceToKuzu(ctx, workspace, syncCfg)
	result.Sync = syncResult
	if syncErr != nil {
		result.Error = syncErr.Error()
		return result, syncErr
	}
	if !request.SkipQuery {
		query, queryErr := RunKuzuQuery(ctx, syncCfg, KuzuQueryRequest{Query: "MATCH (n:ManaxNode) RETURN count(n) AS node_count;", OutputMode: "csv", MaxRows: 5, Timeout: 10 * time.Second})
		result.Query = query
		if queryErr != nil {
			result.Error = queryErr.Error()
			return result, queryErr
		}
	}
	result.Status = "passed"
	return result, nil
}

func addOverlayBoundaryEdges(source Workspace, overlay Workspace, limit int) Workspace {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	nodeSet := map[string]struct{}{}
	for _, node := range overlay.Nodes {
		nodeSet[node.ID] = struct{}{}
	}
	nodeByID := map[string]Node{}
	for _, node := range source.Nodes {
		nodeByID[node.ID] = node
	}
	edgeSet := map[string]struct{}{}
	for _, edge := range overlay.Edges {
		edgeSet[edge.ID] = struct{}{}
	}
	for _, edge := range source.Edges {
		_, fromSelected := nodeSet[edge.From]
		_, toSelected := nodeSet[edge.To]
		if fromSelected == toSelected {
			continue
		}
		if _, ok := edgeSet[edge.ID]; ok {
			continue
		}
		overlay.Edges = append(overlay.Edges, edge)
		edgeSet[edge.ID] = struct{}{}
		if !fromSelected {
			if node, ok := nodeByID[edge.From]; ok {
				overlay.Nodes = append(overlay.Nodes, node)
				nodeSet[node.ID] = struct{}{}
			}
		}
		if !toSelected {
			if node, ok := nodeByID[edge.To]; ok {
				overlay.Nodes = append(overlay.Nodes, node)
				nodeSet[node.ID] = struct{}{}
			}
		}
		if len(overlay.Nodes)+len(overlay.Edges) >= limit {
			break
		}
	}
	sort.SliceStable(overlay.Nodes, func(left int, right int) bool {
		if overlay.Nodes[left].Kind == overlay.Nodes[right].Kind {
			return overlay.Nodes[left].Label < overlay.Nodes[right].Label
		}
		return overlay.Nodes[left].Kind < overlay.Nodes[right].Kind
	})
	sort.SliceStable(overlay.Edges, func(left int, right int) bool {
		if overlay.Edges[left].Weight == overlay.Edges[right].Weight {
			return overlay.Edges[left].ID < overlay.Edges[right].ID
		}
		return overlay.Edges[left].Weight > overlay.Edges[right].Weight
	})
	return overlay
}

func smokeWorkspace() Workspace {
	now := time.Now().UTC()
	return Workspace{Version: 1, CreatedAt: now, UpdatedAt: now, Nodes: []Node{{ID: "person:smoke", Kind: NodePerson, Label: "Smoke Person", CreatedAt: now, UpdatedAt: now}, {ID: "preference:smoke", Kind: NodePreference, Label: "Smoke Preference", CreatedAt: now, UpdatedAt: now}}, Edges: []Edge{{ID: "edge:smoke", From: "person:smoke", To: "preference:smoke", Predicate: EdgeHasPreference, Weight: 0.9, Confidence: 1, CreatedAt: now, UpdatedAt: now}}, BuildInfo: BuildInfo{BuiltAt: now, Source: "kuzu_smoke", NodeCount: 2, EdgeCount: 1}}
}
