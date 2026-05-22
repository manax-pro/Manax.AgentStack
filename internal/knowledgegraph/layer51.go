package knowledgegraph

import (
	"sort"
	"time"
)

// MigrationMatrixInput describes the current graph size and optional operator target for backend migration evaluation.
type MigrationMatrixInput struct {
	// CurrentBackend is the backend currently configured for the local graph projection.
	CurrentBackend string `json:"current_backend,omitempty"`
	// TargetBackend is an optional backend that the operator is considering for migration.
	TargetBackend string `json:"target_backend,omitempty"`
	// NodeCount is the current number of graph nodes in the authoritative snapshot.
	NodeCount int `json:"node_count"`
	// EdgeCount is the current number of graph edges in the authoritative snapshot.
	EdgeCount int `json:"edge_count"`
}

// MigrationMatrixRow stores one backend migration evaluation row with explicit acceptance and rollback gates.
type MigrationMatrixRow struct {
	// Backend is the candidate graph backend identifier.
	Backend string `json:"backend"`
	// Scenario is the workload scenario represented by this row.
	Scenario string `json:"scenario"`
	// EstimatedFit is a deterministic qualitative fit label, not a benchmark result.
	EstimatedFit string `json:"estimated_fit"`
	// AcceptanceGates are checks that must pass before the backend can serve user-facing graph queries.
	AcceptanceGates []string `json:"acceptance_gates"`
	// RollbackTriggers are conditions that should return the system to the embedded JSON authority snapshot.
	RollbackTriggers []string `json:"rollback_triggers"`
	// RequiredEvidence lists measurements or artifacts that must be collected before claiming production readiness.
	RequiredEvidence []string `json:"required_evidence"`
	// Risk is low, medium, or high for this candidate under the represented scenario.
	Risk string `json:"risk"`
	// Score is a deterministic local planning score used to sort rows.
	Score float64 `json:"score"`
}

// MigrationMatrixReport summarizes graph backend migration candidates without fabricating benchmark data.
type MigrationMatrixReport struct {
	// GeneratedAt is the UTC time when the matrix was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Input is the normalized graph size and operator target used for the matrix.
	Input MigrationMatrixInput `json:"input"`
	// Rows contains candidate/scenario rows sorted by score and risk.
	Rows []MigrationMatrixRow `json:"rows"`
	// Recommendations lists conservative next steps for migration evaluation.
	Recommendations []string `json:"recommendations"`
	// Explanation states that this is a pre-benchmark planning matrix, not an empirical performance report.
	Explanation string `json:"explanation"`
}

// BuildBackendMigrationMatrix returns a local, non-empirical graph-backend migration evaluation matrix.
func BuildBackendMigrationMatrix(input MigrationMatrixInput) MigrationMatrixReport {
	input.CurrentBackend = normalizeToken(input.CurrentBackend)
	input.TargetBackend = normalizeToken(input.TargetBackend)
	if input.CurrentBackend == "" {
		input.CurrentBackend = "embedded_json"
	}
	if input.NodeCount < 0 {
		input.NodeCount = 0
	}
	if input.EdgeCount < 0 {
		input.EdgeCount = 0
	}
	pressure := workloadPressure(input.NodeCount, input.EdgeCount)
	rows := []MigrationMatrixRow{
		migrationMatrixRow("embedded_json", "authority_snapshot", pressure, input.TargetBackend),
		migrationMatrixRow("kuzu_cli", "analytical_snapshot", pressure, input.TargetBackend),
		migrationMatrixRow("gbrain_pglite", "retrieval_companion", pressure, input.TargetBackend),
		migrationMatrixRow("external", "managed_graph_service", pressure, input.TargetBackend),
	}
	sort.SliceStable(rows, func(left int, right int) bool {
		if rows[left].Score == rows[right].Score {
			return rows[left].Backend < rows[right].Backend
		}
		return rows[left].Score > rows[right].Score
	})
	return MigrationMatrixReport{GeneratedAt: time.Now().UTC(), Input: input, Rows: rows, Recommendations: migrationMatrixRecommendations(input, rows), Explanation: "This matrix is a conservative planning artifact. It intentionally reports required evidence and rollback gates instead of pretending that unmeasured backends have known production latency or reliability."}
}

// migrationMatrixRow builds one deterministic backend/scenario planning row.
func migrationMatrixRow(backend string, scenario string, pressure float64, target string) MigrationMatrixRow {
	base := MigrationMatrixRow{Backend: backend, Scenario: scenario, AcceptanceGates: []string{"export signed People and Graph quality artifacts", "rebuild graph from normalized People workspace", "run graph quality lint with zero error-level findings", "compare node and edge counts with the embedded authority snapshot"}, RollbackTriggers: []string{"node or edge count drift without an explained migration mapping", "graph quality errors after import", "query results diverge from embedded JSON for smoke-test fixtures"}, RequiredEvidence: []string{"cold-start import duration", "p50 and p95 no-code search latency", "memory footprint during projection", "operator rollback drill result"}}
	switch backend {
	case "embedded_json":
		base.EstimatedFit = "best_safe_default"
		base.Risk = "low"
		base.Score = 0.90 - pressure*0.22
		base.RequiredEvidence = append(base.RequiredEvidence, "maximum safe canvas projection size")
	case "kuzu_cli":
		base.EstimatedFit = "best_local_analytical_candidate"
		base.Risk = "medium"
		base.Score = 0.62 + pressure*0.28
		base.AcceptanceGates = append(base.AcceptanceGates, "pin Kuzu binary version and checksum", "run CLI smoke query on disposable copy")
		base.RollbackTriggers = append(base.RollbackTriggers, "managed CLI install or snapshot sync failure")
	case "gbrain_pglite":
		base.EstimatedFit = "retrieval_companion_not_authority"
		base.Risk = "medium"
		base.Score = 0.48 + pressure*0.08
		base.AcceptanceGates = append(base.AcceptanceGates, "document one-way schema mapping", "prove imported claims can be traced back to source record IDs")
		base.RollbackTriggers = append(base.RollbackTriggers, "loss of claim provenance or review status during bridge import")
	case "external":
		base.EstimatedFit = "scales_only_after_operator_owned_provider_choice"
		base.Risk = "high"
		base.Score = 0.36 + pressure*0.25
		base.AcceptanceGates = append(base.AcceptanceGates, "complete auth, backup, data residency, and retention design", "run provider-specific integration tests against disposable tenant")
		base.RollbackTriggers = append(base.RollbackTriggers, "secret-management or provider-terms blocker", "network dependency prevents local-first operation")
	}
	if target != "" && backend == target {
		base.Score = clamp01(base.Score + 0.08)
		base.RequiredEvidence = append(base.RequiredEvidence, "target-backend operator approval record")
	}
	base.Score = clamp01(base.Score)
	return base
}

// migrationMatrixRecommendations derives cautious migration guidance from matrix input and ranked rows.
func migrationMatrixRecommendations(input MigrationMatrixInput, rows []MigrationMatrixRow) []string {
	recommendations := []string{"Keep embedded JSON as the rollback authority until measured import, search, and lint gates pass."}
	if input.NodeCount > 50000 || input.EdgeCount > 250000 {
		recommendations = append(recommendations, "Current graph size justifies testing Kuzu CLI analytical snapshots before adding any external service dependency.")
	} else {
		recommendations = append(recommendations, "Current graph size does not force a backend migration; prioritize UI, lint, and signed artifact reliability first.")
	}
	if input.TargetBackend != "" && input.TargetBackend != "embedded_json" {
		recommendations = append(recommendations, "Treat the selected target backend as experimental until disposable-import, search-parity, and rollback drills are recorded.")
	}
	if len(rows) > 0 {
		recommendations = append(recommendations, "Highest-ranked row: "+rows[0].Backend+" / "+rows[0].Scenario+".")
	}
	return recommendations
}
