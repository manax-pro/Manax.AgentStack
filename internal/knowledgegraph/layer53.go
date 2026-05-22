package knowledgegraph

import (
	"context"
	"os"
	"path/filepath"
	"time"
)

const (
	// KuzuBenchmarkStatusSkipped reports that no executable was configured or discovered for the disposable benchmark.
	KuzuBenchmarkStatusSkipped = "skipped"
	// KuzuBenchmarkStatusMeasured reports that sync and smoke-query measurements completed successfully.
	KuzuBenchmarkStatusMeasured = "measured"
	// KuzuBenchmarkStatusFailed reports that sync or query execution failed without mutating the embedded JSON authority snapshot.
	KuzuBenchmarkStatusFailed = "failed"
)

// KuzuDisposableBenchmarkRequest controls an optional empirical benchmark against a disposable Kuzu snapshot.
type KuzuDisposableBenchmarkRequest struct {
	// Executable is the Kuzu-compatible CLI executable. Empty means the benchmark is skipped instead of auto-downloading anything.
	Executable string `json:"executable,omitempty"`
	// Arguments are optional CLI arguments; {database} and {snapshot} placeholders are expanded before execution.
	Arguments []string `json:"arguments,omitempty"`
	// BootstrapMode selects inline, csv, or auto Kuzu import script generation.
	BootstrapMode string `json:"bootstrap_mode,omitempty"`
	// CSVThreshold is the node+edge count at which auto mode switches to CSV COPY.
	CSVThreshold int `json:"csv_threshold,omitempty"`
	// TimeoutMillis bounds each external CLI phase.
	TimeoutMillis int `json:"timeout_millis,omitempty"`
	// SkipQuery skips the post-import smoke query and reports only import timing.
	SkipQuery bool `json:"skip_query,omitempty"`
	// SyntheticCopies duplicates the current snapshot with deterministic suffixes for bounded large-snapshot benchmarking.
	SyntheticCopies int `json:"synthetic_copies,omitempty"`
}

// KuzuDisposableBenchmarkReport records bounded empirical evidence from an optional disposable Kuzu run.
type KuzuDisposableBenchmarkReport struct {
	// GeneratedAt is the UTC time when the benchmark report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Status is skipped, measured, or failed.
	Status string `json:"status"`
	// NodeCount is the number of nodes exported from the embedded authority snapshot.
	NodeCount int `json:"node_count"`
	// EdgeCount is the number of edges exported from the embedded authority snapshot.
	EdgeCount int `json:"edge_count"`
	// DatabasePath is the disposable local Kuzu database path used for the run.
	DatabasePath string `json:"database_path,omitempty"`
	// SnapshotFile is the generated disposable Cypher script path used for the run.
	SnapshotFile string `json:"snapshot_file,omitempty"`
	// Sync stores the external import/sync result when it was attempted.
	Sync KuzuSyncResult `json:"sync,omitempty"`
	// Query stores the optional post-import smoke-query result.
	Query KuzuQueryResult `json:"query,omitempty"`
	// TotalDurationMillis is the wall-clock runtime for the disposable benchmark.
	TotalDurationMillis int64 `json:"total_duration_millis,omitempty"`
	// Recommendations contains conservative next steps derived from the run status.
	Recommendations []string `json:"recommendations,omitempty"`
	// Error stores a bounded error message when the benchmark failed.
	Error string `json:"error,omitempty"`
	// Explanation states the safety boundary for the disposable benchmark.
	Explanation string `json:"explanation"`
}

// RunDisposableKuzuBenchmark executes an optional Kuzu import and smoke query against a temporary snapshot.
func RunDisposableKuzuBenchmark(ctx context.Context, workspace Workspace, request KuzuDisposableBenchmarkRequest) KuzuDisposableBenchmarkReport {
	workspace.ensure()
	workspace = expandWorkspaceForDisposableBenchmark(workspace, request.SyntheticCopies)
	started := time.Now()
	report := KuzuDisposableBenchmarkReport{GeneratedAt: started.UTC(), Status: KuzuBenchmarkStatusSkipped, NodeCount: len(workspace.Nodes), EdgeCount: len(workspace.Edges), Explanation: "This benchmark uses a disposable Kuzu snapshot and never replaces the embedded JSON authority graph. Skipped or failed rows must not be interpreted as backend performance evidence."}
	if request.Executable == "" {
		report.Recommendations = []string{"Configure a pinned Kuzu CLI executable before collecting empirical Kuzu backend measurements.", "Keep embedded JSON as the rollback authority until disposable import and smoke-query parity are recorded."}
		return report
	}
	timeout := time.Duration(request.TimeoutMillis) * time.Millisecond
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if timeout > 120*time.Second {
		timeout = 120 * time.Second
	}
	dir, err := os.MkdirTemp("", "manax-kuzu-benchmark-*")
	if err != nil {
		report.Status = KuzuBenchmarkStatusFailed
		report.Error = boundedKuzuOutput(err.Error(), 600)
		report.Recommendations = []string{"Fix local temporary-directory permissions before running disposable Kuzu benchmarks."}
		return report
	}
	defer os.RemoveAll(dir)
	report.DatabasePath = filepath.Join(dir, "graph.kuzu")
	report.SnapshotFile = filepath.Join(dir, "bootstrap.cypher")
	syncCfg := KuzuSyncConfig{Enabled: true, Executable: request.Executable, DatabasePath: report.DatabasePath, Arguments: request.Arguments, SnapshotFile: report.SnapshotFile, Timeout: timeout, BootstrapMode: request.BootstrapMode, CSVDirectory: filepath.Join(dir, "csv"), CSVThreshold: request.CSVThreshold}
	syncResult, syncErr := SyncWorkspaceToKuzu(ctx, workspace, syncCfg)
	report.Sync = syncResult
	if syncErr != nil || syncResult.Status == "failed" {
		report.Status = KuzuBenchmarkStatusFailed
		report.Error = boundedKuzuOutput(firstNonEmpty(syncResult.Error, syncErrString(syncErr)), 600)
		report.TotalDurationMillis = time.Since(started).Milliseconds()
		report.Recommendations = []string{"Do not migrate graph reads to Kuzu until disposable import succeeds.", "Inspect sync.output_preview and pin a CLI version/checksum before repeating the benchmark."}
		return report
	}
	if !request.SkipQuery {
		queryResult, queryErr := RunKuzuQuery(ctx, KuzuSyncConfig{Enabled: true, Executable: request.Executable, DatabasePath: report.DatabasePath, Arguments: request.Arguments, Timeout: timeout}, KuzuQueryRequest{Query: "MATCH (n:ManaxNode) RETURN count(n) AS node_count;", OutputMode: "csv", MaxRows: 5, Timeout: timeout})
		report.Query = queryResult
		if queryErr != nil || queryResult.Status == "failed" || queryResult.Status == "rejected" {
			report.Status = KuzuBenchmarkStatusFailed
			report.Error = boundedKuzuOutput(firstNonEmpty(queryResult.Error, syncErrString(queryErr)), 600)
			report.TotalDurationMillis = time.Since(started).Milliseconds()
			report.Recommendations = []string{"Kuzu import completed but smoke query failed; keep Kuzu disabled for user-facing graph search.", "Compare CLI query syntax and database argument handling against the pinned Kuzu version."}
			return report
		}
	}
	report.Status = KuzuBenchmarkStatusMeasured
	report.TotalDurationMillis = time.Since(started).Milliseconds()
	report.Recommendations = []string{"Record this disposable benchmark alongside embedded JSON benchmark results before changing read routing.", "Require graph quality lint and signed quality artifacts before promoting any Kuzu-backed query path."}
	return report
}

// syncErrString converts an optional error into a bounded string without hiding nil errors behind '<nil>'.
func syncErrString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// firstNonEmpty returns the first non-empty diagnostic string.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// expandWorkspaceForDisposableBenchmark creates a bounded synthetic large snapshot for local backend stress tests.
func expandWorkspaceForDisposableBenchmark(workspace Workspace, syntheticCopies int) Workspace {
	if syntheticCopies <= 1 || len(workspace.Nodes) == 0 {
		return workspace
	}
	if syntheticCopies > 16 {
		syntheticCopies = 16
	}
	originalNodes := append([]Node(nil), workspace.Nodes...)
	originalEdges := append([]Edge(nil), workspace.Edges...)
	for copyIndex := 1; copyIndex < syntheticCopies; copyIndex++ {
		suffix := "__bench_" + time.Unix(int64(copyIndex), 0).UTC().Format("150405")
		for _, node := range originalNodes {
			node.ID += suffix
			node.Label += " " + suffix
			workspace.Nodes = append(workspace.Nodes, node)
		}
		for _, edge := range originalEdges {
			edge.ID += suffix
			edge.From += suffix
			edge.To += suffix
			workspace.Edges = append(workspace.Edges, edge)
		}
	}
	return workspace
}
