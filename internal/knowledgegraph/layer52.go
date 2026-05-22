package knowledgegraph

import (
	"sort"
	"time"
)

const (
	// BenchmarkBackendEmbeddedJSON identifies the in-process authoritative graph search path.
	BenchmarkBackendEmbeddedJSON = "embedded_json"
	// BenchmarkBackendKuzuPlanned identifies the optional Kuzu analytical path when only readiness evidence is available.
	BenchmarkBackendKuzuPlanned = "kuzu_cli_planned"
)

// BenchmarkRequest controls the bounded local graph benchmark used by the Web UI and CI diagnostics.
type BenchmarkRequest struct {
	// Queries contains explicit graph-search requests to benchmark. Default queries are synthesized when empty.
	Queries []SearchQuery `json:"queries,omitempty"`
	// Iterations is the number of repeated measurements for each query. It is bounded to protect the UI thread.
	Iterations int `json:"iterations,omitempty"`
	// IncludePlanningRows adds non-empirical rows for optional backends that still require an external smoke path.
	IncludePlanningRows bool `json:"include_planning_rows,omitempty"`
}

// BenchmarkRow stores one measured or planning-only graph-backend benchmark row.
type BenchmarkRow struct {
	// Backend identifies the measured or planned backend.
	Backend string `json:"backend"`
	// Scenario identifies the search scenario represented by the row.
	Scenario string `json:"scenario"`
	// Query stores the normalized query used for the measurement.
	Query SearchQuery `json:"query"`
	// Iterations is the number of timed runs included in the latency statistics.
	Iterations int `json:"iterations"`
	// P50Millis is the median measured latency in milliseconds.
	P50Millis float64 `json:"p50_millis,omitempty"`
	// P95Millis is the 95th percentile measured latency in milliseconds.
	P95Millis float64 `json:"p95_millis,omitempty"`
	// MaxMillis is the maximum measured latency in milliseconds.
	MaxMillis float64 `json:"max_millis,omitempty"`
	// ResultNodes is the number of nodes returned by the last measured search.
	ResultNodes int `json:"result_nodes,omitempty"`
	// ResultEdges is the number of edges returned by the last measured search.
	ResultEdges int `json:"result_edges,omitempty"`
	// Evidence contains required evidence for planning-only rows or measurement interpretation.
	Evidence []string `json:"evidence,omitempty"`
	// Risk is low, medium, or high for treating this row as a production migration signal.
	Risk string `json:"risk"`
	// Explanation describes whether the row is empirical or a migration-planning placeholder.
	Explanation string `json:"explanation"`
}

// BenchmarkSummary stores compact benchmark aggregates for dashboards and CI gates.
type BenchmarkSummary struct {
	// MeasuredRows is the number of rows containing local timing measurements.
	MeasuredRows int `json:"measured_rows"`
	// PlanningRows is the number of rows that describe unmeasured backend evidence requirements.
	PlanningRows int `json:"planning_rows"`
	// WorstP95Millis is the largest p95 value observed across measured rows.
	WorstP95Millis float64 `json:"worst_p95_millis"`
	// MaxResultNodes is the largest result node count observed across measured rows.
	MaxResultNodes int `json:"max_result_nodes"`
	// MaxResultEdges is the largest result edge count observed across measured rows.
	MaxResultEdges int `json:"max_result_edges"`
}

// BenchmarkReport stores empirical local search measurements and explicit non-empirical backend caveats.
type BenchmarkReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// NodeCount is the number of nodes in the benchmarked workspace.
	NodeCount int `json:"node_count"`
	// EdgeCount is the number of edges in the benchmarked workspace.
	EdgeCount int `json:"edge_count"`
	// Iterations is the bounded iteration count used for measured rows.
	Iterations int `json:"iterations"`
	// Rows contains measured embedded-json rows and optional planning-only backend rows.
	Rows []BenchmarkRow `json:"rows"`
	// Summary contains dashboard-friendly aggregate benchmark counters.
	Summary BenchmarkSummary `json:"summary"`
	// Recommendations lists conservative follow-up actions derived from local measurements.
	Recommendations []string `json:"recommendations"`
	// Explanation states the benchmark boundary to prevent fabricated external-backend claims.
	Explanation string `json:"explanation"`
}

// BuildEmpiricalBenchmarkReport measures bounded embedded graph searches and records evidence gaps for optional backends.
func BuildEmpiricalBenchmarkReport(workspace Workspace, request BenchmarkRequest) BenchmarkReport {
	workspace.ensure()
	iterations := boundedBenchmarkIterations(request.Iterations)
	queries := normalizeBenchmarkQueries(workspace, request.Queries)
	rows := make([]BenchmarkRow, 0, len(queries)+1)
	for _, query := range queries {
		rows = append(rows, runEmbeddedSearchBenchmark(workspace, query, iterations))
	}
	if request.IncludePlanningRows {
		rows = append(rows, BenchmarkRow{Backend: BenchmarkBackendKuzuPlanned, Scenario: "analytical_snapshot", Iterations: 0, Evidence: []string{"run Kuzu CLI smoke query against a disposable exported snapshot", "record import duration and memory footprint", "compare query results against embedded_json benchmark fixtures", "prove rollback to signed embedded JSON artifact"}, Risk: "medium", Explanation: "This row is intentionally not empirical because the benchmark did not execute Kuzu or any external graph backend."})
	}
	summary := summarizeBenchmarkRows(rows)
	return BenchmarkReport{GeneratedAt: time.Now().UTC(), NodeCount: len(workspace.Nodes), EdgeCount: len(workspace.Edges), Iterations: iterations, Rows: rows, Summary: summary, Recommendations: benchmarkRecommendations(workspace, summary), Explanation: "This report measures only the local embedded JSON search path. Planning-only rows are marked explicitly and must not be interpreted as measured external-backend performance."}
}

// runEmbeddedSearchBenchmark measures one normalized in-process graph search query.
func runEmbeddedSearchBenchmark(workspace Workspace, query SearchQuery, iterations int) BenchmarkRow {
	query = normalizeSearchQuery(query)
	latencies := make([]float64, 0, iterations)
	var result SearchResult
	for index := 0; index < iterations; index++ {
		started := time.Now()
		result = SearchWorkspace(workspace, query)
		latencies = append(latencies, float64(time.Since(started).Nanoseconds())/1_000_000.0)
	}
	sort.Float64s(latencies)
	return BenchmarkRow{Backend: BenchmarkBackendEmbeddedJSON, Scenario: benchmarkScenario(query), Query: query, Iterations: iterations, P50Millis: percentile(latencies, 0.50), P95Millis: percentile(latencies, 0.95), MaxMillis: percentile(latencies, 1.0), ResultNodes: len(result.Nodes), ResultEdges: len(result.Edges), Evidence: []string{"measured SearchWorkspace in-process against the current authoritative snapshot", "results include UI ranking, typed fallback, and neighborhood expansion costs"}, Risk: "low", Explanation: "This row is empirical for the embedded JSON backend on the current machine and current workspace only."}
}

// boundedBenchmarkIterations clamps benchmark iterations so accidental UI calls cannot monopolize the process.
func boundedBenchmarkIterations(iterations int) int {
	if iterations <= 0 {
		return 8
	}
	if iterations > 64 {
		return 64
	}
	return iterations
}

// normalizeBenchmarkQueries returns explicit queries or a compact default suite derived from workspace content.
func normalizeBenchmarkQueries(workspace Workspace, queries []SearchQuery) []SearchQuery {
	output := make([]SearchQuery, 0, len(queries)+3)
	for _, query := range queries {
		query = normalizeSearchQuery(query)
		if query.Limit <= 0 {
			query.Limit = 25
		}
		output = append(output, query)
	}
	if len(output) > 0 {
		return output
	}
	output = append(output, SearchQuery{Text: "", Limit: 25}, SearchQuery{Text: "find skills", Limit: 25}, SearchQuery{Text: "find risk signals", Limit: 25})
	if len(workspace.Nodes) > 0 {
		output = append(output, SearchQuery{NodeID: workspace.Nodes[0].ID, Limit: 25})
	}
	return output
}

// benchmarkScenario returns a stable scenario label for the measured query.
func benchmarkScenario(query SearchQuery) string {
	if query.NodeID != "" {
		return "neighborhood"
	}
	if query.Kind != "" || query.Predicate != "" {
		return "typed_filter"
	}
	if query.Text != "" {
		return "full_text"
	}
	return "browse"
}

// percentile returns a bounded percentile from sorted measurement values.
func percentile(sortedValues []float64, p float64) float64 {
	if len(sortedValues) == 0 {
		return 0
	}
	if p <= 0 {
		return sortedValues[0]
	}
	if p >= 1 {
		return sortedValues[len(sortedValues)-1]
	}
	index := int(float64(len(sortedValues)-1) * p)
	if index < 0 {
		index = 0
	}
	if index >= len(sortedValues) {
		index = len(sortedValues) - 1
	}
	return sortedValues[index]
}

// summarizeBenchmarkRows builds dashboard counters from measured and planning-only rows.
func summarizeBenchmarkRows(rows []BenchmarkRow) BenchmarkSummary {
	summary := BenchmarkSummary{}
	for _, row := range rows {
		if row.Iterations > 0 {
			summary.MeasuredRows++
			if row.P95Millis > summary.WorstP95Millis {
				summary.WorstP95Millis = row.P95Millis
			}
			if row.ResultNodes > summary.MaxResultNodes {
				summary.MaxResultNodes = row.ResultNodes
			}
			if row.ResultEdges > summary.MaxResultEdges {
				summary.MaxResultEdges = row.ResultEdges
			}
		} else {
			summary.PlanningRows++
		}
	}
	return summary
}

// benchmarkRecommendations derives cautious backend guidance from measured embedded search behavior.
func benchmarkRecommendations(workspace Workspace, summary BenchmarkSummary) []string {
	recommendations := []string{"Keep embedded JSON as the authority snapshot until external-backend measurements are collected and compared."}
	if len(workspace.Nodes) > 50000 || len(workspace.Edges) > 250000 || summary.WorstP95Millis > 50 {
		recommendations = append(recommendations, "Run a disposable Kuzu snapshot benchmark before increasing graph projection limits.")
	} else {
		recommendations = append(recommendations, "Current local benchmark pressure does not justify adding a mandatory graph daemon.")
	}
	if summary.PlanningRows > 0 {
		recommendations = append(recommendations, "Treat planning-only backend rows as evidence checklists, not performance results.")
	}
	return recommendations
}
