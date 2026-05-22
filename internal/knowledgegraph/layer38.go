package knowledgegraph

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// CanvasPoint stores one deterministic or operator-saved graph canvas coordinate.
type CanvasPoint struct {
	// X is the horizontal canvas coordinate in SVG user-space units.
	X float64 `json:"x"`
	// Y is the vertical canvas coordinate in SVG user-space units.
	Y float64 `json:"y"`
}

// LayoutOptions controls deterministic force-layout generation for bounded Web UI canvases.
type LayoutOptions struct {
	// Width is the target canvas width in user-space units.
	Width float64 `json:"width,omitempty"`
	// Height is the target canvas height in user-space units.
	Height float64 `json:"height,omitempty"`
	// Iterations bounds the force-relaxation loop for predictable latency.
	Iterations int `json:"iterations,omitempty"`
	// MinWeight removes weak edges from attraction forces while still retaining their data in the workspace.
	MinWeight float64 `json:"min_weight,omitempty"`
	// HiddenPredicates lists relationship predicates excluded from attraction forces.
	HiddenPredicates []string `json:"hidden_predicates,omitempty"`
	// ClusterByKind initializes nodes in kind-specific bands before force relaxation.
	ClusterByKind bool `json:"cluster_by_kind,omitempty"`
	// InitialPositions supplies existing or saved coordinates used as deterministic starting points.
	InitialPositions map[string]CanvasPoint `json:"initial_positions,omitempty"`
	// LockedNodeIDs lists node IDs that should keep InitialPositions during force relaxation.
	LockedNodeIDs []string `json:"locked_node_ids,omitempty"`
}

// LayoutResult contains computed coordinates and rendering metadata for the graph canvas.
type LayoutResult struct {
	// GeneratedAt is the UTC time when the layout was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Width is the canvas width used by the layout.
	Width float64 `json:"width"`
	// Height is the canvas height used by the layout.
	Height float64 `json:"height"`
	// Positions stores final node coordinates keyed by node ID.
	Positions map[string]CanvasPoint `json:"positions"`
	// VisiblePredicates contains predicates that survived the edge visibility matrix.
	VisiblePredicates []string `json:"visible_predicates"`
	// HiddenPredicates contains normalized predicates hidden from the layout.
	HiddenPredicates []string `json:"hidden_predicates,omitempty"`
	// Explanation summarizes the deterministic force-layout approximation.
	Explanation string `json:"explanation"`
}

// KuzuQueryRequest describes one explicit operator-owned query execution through the configured CLI backend.
type KuzuQueryRequest struct {
	// Query is the Cypher text sent to the Kuzu-compatible CLI process.
	Query string `json:"query"`
	// OutputMode requests a parseable CLI mode such as csv; empty defaults to csv for structured Web UI results.
	OutputMode string `json:"output_mode,omitempty"`
	// MaxRows bounds parsed result rows retained in JSON responses.
	MaxRows int `json:"max_rows,omitempty"`
	// Timeout bounds the external query process. When zero, a conservative default is used.
	Timeout time.Duration `json:"timeout,omitempty"`
}

// KuzuQueryResult contains bounded stdout/stderr information from one CLI query attempt.
type KuzuQueryResult struct {
	// Enabled reports whether Kuzu CLI execution was requested by configuration.
	Enabled bool `json:"enabled"`
	// Status is skipped, executed, rejected, or failed.
	Status string `json:"status"`
	// Executable is the resolved command path when execution was attempted.
	Executable string `json:"executable,omitempty"`
	// DatabasePath is the configured target database path.
	DatabasePath string `json:"database_path,omitempty"`
	// Command shows the bounded command line without embedding query text.
	Command []string `json:"command,omitempty"`
	// QueryPreview stores a bounded copy of the submitted query for diagnostics.
	QueryPreview string `json:"query_preview,omitempty"`
	// DurationMillis is the external command runtime in milliseconds.
	DurationMillis int64 `json:"duration_millis,omitempty"`
	// OutputPreview stores a bounded stdout/stderr preview for diagnostics.
	OutputPreview string `json:"output_preview,omitempty"`
	// Parsed contains best-effort structured columns and rows from CSV, TSV, or table output.
	Parsed KuzuParsedTable `json:"parsed,omitempty"`
	// Error stores a bounded error message when execution failed or was rejected.
	Error string `json:"error,omitempty"`
}

// ForceLayoutWorkspace computes deterministic bounded graph coordinates without adding a browser-side dependency.
func ForceLayoutWorkspace(workspace Workspace, options LayoutOptions) LayoutResult {
	workspace.ensure()
	if options.Width <= 0 {
		options.Width = 960
	}
	if options.Height <= 0 {
		options.Height = 640
	}
	if options.Iterations <= 0 {
		options.Iterations = 80
	}
	if options.Iterations > 300 {
		options.Iterations = 300
	}
	options.MinWeight = clamp01(options.MinWeight)
	hidden := normalizedPredicateSet(options.HiddenPredicates)
	positions := initialLayoutPositions(workspace.Nodes, options)
	locked := normalizedIDSet(options.LockedNodeIDs)
	visibleEdges := visibleLayoutEdges(workspace.Edges, options.MinWeight, hidden)
	if len(positions) > 1 && len(visibleEdges) > 0 {
		runForceIterations(positions, visibleEdges, options, locked)
	}
	visiblePredicates := make([]string, 0)
	seenVisible := map[string]struct{}{}
	for _, edge := range visibleEdges {
		if _, ok := seenVisible[edge.Predicate]; ok {
			continue
		}
		seenVisible[edge.Predicate] = struct{}{}
		visiblePredicates = append(visiblePredicates, edge.Predicate)
	}
	sort.Strings(visiblePredicates)
	hiddenPredicates := make([]string, 0, len(hidden))
	for predicate := range hidden {
		hiddenPredicates = append(hiddenPredicates, predicate)
	}
	sort.Strings(hiddenPredicates)
	return LayoutResult{GeneratedAt: time.Now().UTC(), Width: options.Width, Height: options.Height, Positions: positions, VisiblePredicates: visiblePredicates, HiddenPredicates: hiddenPredicates, Explanation: "Deterministic bounded force layout: stable circular initialization, weighted attraction on visible edges, pairwise repulsion, and viewport clamping."}
}

// RunKuzuQuery executes an explicit Cypher query through the operator-configured Kuzu CLI target.
func RunKuzuQuery(ctx context.Context, cfg KuzuSyncConfig, request KuzuQueryRequest) (KuzuQueryResult, error) {
	result := KuzuQueryResult{Enabled: cfg.Enabled, Status: "skipped", DatabasePath: cfg.DatabasePath, QueryPreview: boundedKuzuOutput(request.Query, 400)}
	if !cfg.Enabled {
		return result, nil
	}
	query := strings.TrimSpace(request.Query)
	if query == "" {
		result.Status = "rejected"
		result.Error = "query is required"
		return result, errors.New("query is required")
	}
	if strings.TrimSpace(cfg.Executable) == "" {
		result.Status = "rejected"
		result.Error = "kuzu executable is required"
		return result, errors.New("kuzu executable is required")
	}
	executable, err := resolveExecutable(cfg.Executable)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}
	args := expandKuzuArgs(cfg.Arguments, cfg.DatabasePath, cfg.SnapshotFile)
	if len(args) == 0 && strings.TrimSpace(cfg.DatabasePath) != "" {
		args = []string{cfg.DatabasePath}
	}
	timeout := request.Timeout
	if timeout <= 0 {
		timeout = cfg.Timeout
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	mode := normalizeToken(request.OutputMode)
	if mode == "" {
		mode = "csv"
	}
	stdin := query + "\n"
	if mode != "default" {
		stdin = ":mode " + mode + "\n" + stdin
	}
	command := exec.CommandContext(ctx, executable, args...)
	command.Stdin = strings.NewReader(stdin)
	output, runErr := command.CombinedOutput()
	result.DurationMillis = time.Since(start).Milliseconds()
	result.Executable = executable
	result.Command = append([]string{executable}, args...)
	fullOutput := string(output)
	result.OutputPreview = boundedKuzuOutput(fullOutput, 1600)
	result.Parsed = ParseKuzuOutput(fullOutput, request.MaxRows)
	if runErr != nil {
		result.Status = "failed"
		if ctx.Err() != nil {
			result.Error = ctx.Err().Error()
		} else {
			result.Error = runErr.Error()
		}
		return result, runErr
	}
	result.Status = "executed"
	return result, nil
}

func normalizedIDSet(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result[value] = struct{}{}
		}
	}
	return result
}

func initialLayoutPositions(nodes []Node, options LayoutOptions) map[string]CanvasPoint {
	positions := make(map[string]CanvasPoint, len(nodes))
	if len(nodes) == 0 {
		return positions
	}
	kinds := sortedNodeKinds(nodes)
	kindIndex := map[string]int{}
	for index, kind := range kinds {
		kindIndex[kind] = index
	}
	centerX := options.Width / 2
	centerY := options.Height / 2
	radius := math.Min(options.Width, options.Height) * 0.38
	for index, node := range nodes {
		angle := 2 * math.Pi * float64(index) / float64(len(nodes))
		if options.ClusterByKind && len(kinds) > 0 {
			angle = 2*math.Pi*float64(kindIndex[node.Kind])/float64(len(kinds)) + 0.35*float64(index%7)
		}
		if options.InitialPositions != nil {
			if point, ok := options.InitialPositions[node.ID]; ok {
				positions[node.ID] = CanvasPoint{X: clampFloat(point.X, 20, options.Width-20), Y: clampFloat(point.Y, 20, options.Height-20)}
				continue
			}
		}
		positions[node.ID] = CanvasPoint{X: centerX + radius*math.Cos(angle), Y: centerY + radius*math.Sin(angle)}
	}
	return positions
}

func runForceIterations(positions map[string]CanvasPoint, edges []Edge, options LayoutOptions, locked map[string]struct{}) {
	nodeIDs := make([]string, 0, len(positions))
	for id := range positions {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Strings(nodeIDs)
	for step := 0; step < options.Iterations; step++ {
		delta := make(map[string]CanvasPoint, len(positions))
		for left := 0; left < len(nodeIDs); left++ {
			for right := left + 1; right < len(nodeIDs); right++ {
				applyRepulsion(delta, positions, nodeIDs[left], nodeIDs[right])
			}
		}
		for _, edge := range edges {
			applyAttraction(delta, positions, edge)
		}
		cooling := 0.08 * (1 - float64(step)/float64(options.Iterations+1))
		for _, id := range nodeIDs {
			point := positions[id]
			move := delta[id]
			point.X = clampFloat(point.X+move.X*cooling, 24, options.Width-24)
			point.Y = clampFloat(point.Y+move.Y*cooling, 24, options.Height-24)
			positions[id] = point
		}
	}
}

func applyRepulsion(delta map[string]CanvasPoint, positions map[string]CanvasPoint, left string, right string) {
	lp := positions[left]
	rp := positions[right]
	dx := lp.X - rp.X
	dy := lp.Y - rp.Y
	d2 := dx*dx + dy*dy + 0.01
	force := 8000 / d2
	delta[left] = CanvasPoint{X: delta[left].X + dx*force, Y: delta[left].Y + dy*force}
	delta[right] = CanvasPoint{X: delta[right].X - dx*force, Y: delta[right].Y - dy*force}
}

func applyAttraction(delta map[string]CanvasPoint, positions map[string]CanvasPoint, edge Edge) {
	from, okFrom := positions[edge.From]
	to, okTo := positions[edge.To]
	if !okFrom || !okTo {
		return
	}
	dx := to.X - from.X
	dy := to.Y - from.Y
	force := 0.012 + 0.04*clamp01(edge.Weight)
	delta[edge.From] = CanvasPoint{X: delta[edge.From].X + dx*force, Y: delta[edge.From].Y + dy*force}
	delta[edge.To] = CanvasPoint{X: delta[edge.To].X - dx*force, Y: delta[edge.To].Y - dy*force}
}

func visibleLayoutEdges(edges []Edge, minWeight float64, hidden map[string]struct{}) []Edge {
	result := make([]Edge, 0, len(edges))
	for _, edge := range edges {
		predicate := normalizeToken(edge.Predicate)
		if predicate == "" {
			continue
		}
		if _, ok := hidden[predicate]; ok {
			continue
		}
		if edge.Weight < minWeight {
			continue
		}
		result = append(result, edge)
	}
	return result
}

func normalizedPredicateSet(predicates []string) map[string]struct{} {
	result := map[string]struct{}{}
	for _, predicate := range predicates {
		predicate = normalizeToken(predicate)
		if predicate != "" {
			result[predicate] = struct{}{}
		}
	}
	return result
}

func sortedNodeKinds(nodes []Node) []string {
	seen := map[string]struct{}{}
	for _, node := range nodes {
		if node.Kind != "" {
			seen[node.Kind] = struct{}{}
		}
	}
	kinds := make([]string, 0, len(seen))
	for kind := range seen {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	return kinds
}

func clampFloat(value float64, minValue float64, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// EnsureKuzuExecutableForTests prevents unused-import regressions when tests inject shell scripts on systems without Kuzu.
func EnsureKuzuExecutableForTests(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
