package knowledgegraph

import (
	"os/exec"
	"sort"
	"strings"
	"time"
)

const (
	// GraphBackendStatusRecommended marks the most appropriate backend for the current local workload and configuration.
	GraphBackendStatusRecommended = "recommended"
	// GraphBackendStatusAvailable marks a backend that can be used but is not the safest default for the current context.
	GraphBackendStatusAvailable = "available"
	// GraphBackendStatusNeedsSetup marks a backend that requires operator configuration before use.
	GraphBackendStatusNeedsSetup = "needs_setup"
	// GraphBackendStatusContingency marks a backend retained as a migration or fallback option.
	GraphBackendStatusContingency = "contingency"
)

// BackendContingencyInput provides the local configuration and workload size used for backend planning.
type BackendContingencyInput struct {
	// ConfiguredEngine is the current graph engine from configuration.
	ConfiguredEngine string `json:"configured_engine"`
	// KuzuExecutable is the configured or default Kuzu-compatible CLI command.
	KuzuExecutable string `json:"kuzu_executable,omitempty"`
	// KuzuAutoInstall reports whether the application may install a managed Kuzu CLI.
	KuzuAutoInstall bool `json:"kuzu_auto_install"`
	// KuzuSyncOnRebuild reports whether graph rebuilds try to synchronize a Kuzu snapshot.
	KuzuSyncOnRebuild bool `json:"kuzu_sync_on_rebuild"`
	// KuzuManagedVersion is the pinned managed Kuzu version.
	KuzuManagedVersion string `json:"kuzu_managed_version,omitempty"`
	// NodeCount is the current graph node count.
	NodeCount int `json:"node_count"`
	// EdgeCount is the current graph edge count.
	EdgeCount int `json:"edge_count"`
}

// BackendCandidate describes one graph storage/query backend option for operator review.
type BackendCandidate struct {
	// Engine is the backend identifier accepted by configuration when applicable.
	Engine string `json:"engine"`
	// Status is recommended, available, needs_setup, or contingency.
	Status string `json:"status"`
	// ReadModel explains how graph reads are served.
	ReadModel string `json:"read_model"`
	// WriteModel explains how graph writes or projections are persisted.
	WriteModel string `json:"write_model"`
	// QuerySupport summarizes full-text, no-code graph, and Cypher-like capabilities.
	QuerySupport string `json:"query_support"`
	// Strengths lists concrete reasons the backend is useful for this project.
	Strengths []string `json:"strengths,omitempty"`
	// Risks lists operational or migration risks.
	Risks []string `json:"risks,omitempty"`
	// RequiredActions lists setup work needed before selecting this backend.
	RequiredActions []string `json:"required_actions,omitempty"`
	// Score is a deterministic local suitability score used only for sorting the report.
	Score float64 `json:"score"`
}

// BackendContingencyReport summarizes the current graph backend decision and fallback path.
type BackendContingencyReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Input is the normalized local configuration and workload size.
	Input BackendContingencyInput `json:"input"`
	// RecommendedEngine is the safest local engine according to this deterministic report.
	RecommendedEngine string `json:"recommended_engine"`
	// Candidates lists backend options sorted by suitability.
	Candidates []BackendCandidate `json:"candidates"`
	// MigrationPlan contains ordered low-risk steps for changing graph storage without losing the JSON authority snapshot.
	MigrationPlan []string `json:"migration_plan"`
	// Explanation states the boundary of this local planning report.
	Explanation string `json:"explanation"`
}

// BuildBackendContingencyReport returns a deterministic backend strategy without touching external services.
func BuildBackendContingencyReport(input BackendContingencyInput) BackendContingencyReport {
	input.ConfiguredEngine = normalizeToken(input.ConfiguredEngine)
	if input.ConfiguredEngine == "" {
		input.ConfiguredEngine = "embedded_json"
	}
	if strings.TrimSpace(input.KuzuExecutable) == "" {
		input.KuzuExecutable = "kuzu"
	}
	sizeScore := workloadPressure(input.NodeCount, input.EdgeCount)
	kuzuAvailable := executableAvailable(input.KuzuExecutable) || input.KuzuAutoInstall
	candidates := []BackendCandidate{
		embeddedJSONCandidate(input, sizeScore),
		kuzuCLICandidate(input, kuzuAvailable, sizeScore),
		gbrainPGLiteCandidate(input, sizeScore),
		externalCandidate(input, sizeScore),
	}
	sort.SliceStable(candidates, func(left int, right int) bool {
		if candidates[left].Score == candidates[right].Score {
			return candidates[left].Engine < candidates[right].Engine
		}
		return candidates[left].Score > candidates[right].Score
	})
	recommended := "embedded_json"
	if len(candidates) > 0 {
		recommended = candidates[0].Engine
		candidates[0].Status = GraphBackendStatusRecommended
	}
	return BackendContingencyReport{GeneratedAt: time.Now().UTC(), Input: input, RecommendedEngine: recommended, Candidates: candidates, MigrationPlan: backendMigrationPlan(recommended), Explanation: "This report is a local backend-readiness plan. It does not execute downloads, does not query remote service terms, and keeps embedded JSON as the safe authority snapshot unless the operator explicitly migrates."}
}

// embeddedJSONCandidate describes the existing authoritative embedded JSON backend.
func embeddedJSONCandidate(input BackendContingencyInput, pressure float64) BackendCandidate {
	score := 0.82 - pressure*0.25
	if input.ConfiguredEngine == "embedded_json" {
		score += 0.08
	}
	candidate := BackendCandidate{Engine: "embedded_json", Status: GraphBackendStatusAvailable, ReadModel: "in-process JSON snapshot loaded by the Go store", WriteModel: "atomic private JSON file replacement", QuerySupport: "full-text over labels/attributes plus no-code graph search in Web UI", Score: clamp01(score), Strengths: []string{"simple deployment", "portable CI artifacts", "safe authoritative fallback", "no external daemon"}, Risks: []string{"large graphs require bounded UI projection", "not a Cypher execution engine"}}
	if pressure > 0.65 {
		candidate.RequiredActions = append(candidate.RequiredActions, "keep max nodes/edges bounded and prefer exported snapshots for heavy offline analysis")
	}
	return candidate
}

// kuzuCLICandidate describes the optional Kuzu CLI synchronization path.
func kuzuCLICandidate(input BackendContingencyInput, available bool, pressure float64) BackendCandidate {
	score := 0.55 + pressure*0.30
	status := GraphBackendStatusNeedsSetup
	if available {
		status = GraphBackendStatusAvailable
		score += 0.10
	}
	if input.ConfiguredEngine == "kuzu_cli" {
		score += 0.08
	}
	candidate := BackendCandidate{Engine: "kuzu_cli", Status: status, ReadModel: "embedded JSON remains authoritative; Kuzu receives synchronized analytical snapshots", WriteModel: "Cypher or CSV bootstrap generated by the Go store", QuerySupport: "Kuzu/Cypher-style analytical queries through configured CLI workflows", Score: clamp01(score), Strengths: []string{"fast analytical graph scans", "property graph model", "works without a long-running graph server"}, Risks: []string{"requires pinned local binary management", "CLI sync failures must not corrupt the authority JSON snapshot"}}
	if !available {
		candidate.RequiredActions = append(candidate.RequiredActions, "enable managed install or configure a kuzu-compatible executable")
	}
	if !input.KuzuSyncOnRebuild {
		candidate.RequiredActions = append(candidate.RequiredActions, "enable kuzuSyncOnRebuild only after smoke tests pass")
	}
	return candidate
}

// gbrainPGLiteCandidate describes the existing optional GBrain/PGLite ecosystem as a retrieval-side companion.
func gbrainPGLiteCandidate(input BackendContingencyInput, pressure float64) BackendCandidate {
	score := 0.45 + pressure*0.10
	if input.ConfiguredEngine == "gbrain_pglite" {
		score += 0.12
	}
	return BackendCandidate{Engine: "gbrain_pglite", Status: GraphBackendStatusContingency, ReadModel: "external GBrain-owned store and HTTP/MCP layer", WriteModel: "operator-owned import or bridge workflow", QuerySupport: "retrieval-oriented brain pages and MCP/HTTP workflows", Score: clamp01(score), Strengths: []string{"useful adjacent retrieval layer", "already part of the optional stack topology"}, Risks: []string{"not the same schema as the People ontology graph", "requires explicit bridge and reconciliation code"}, RequiredActions: []string{"define a one-way export/import contract before using it as a graph authority"}}
}

// externalCandidate describes an operator-managed graph backend such as Neo4j, Memgraph, or a hosted service.
func externalCandidate(input BackendContingencyInput, pressure float64) BackendCandidate {
	score := 0.35 + pressure*0.22
	if input.ConfiguredEngine == "external" {
		score += 0.10
	}
	return BackendCandidate{Engine: "external", Status: GraphBackendStatusNeedsSetup, ReadModel: "operator-managed service-specific API", WriteModel: "export/import or provider-specific adapter", QuerySupport: "depends on selected backend", Score: clamp01(score), Strengths: []string{"can scale beyond local UI needs", "can support mature graph query consoles"}, Risks: []string{"adds secret management and service operations", "provider terms and data-residency policies must be reviewed"}, RequiredActions: []string{"choose a concrete backend", "define auth, backup, retention, and export policies", "add provider-specific integration tests"}}
}

// backendMigrationPlan returns a low-risk migration sequence for the recommended backend.
func backendMigrationPlan(recommended string) []string {
	base := []string{"keep embedded JSON as the signed authority snapshot", "export People and Graph quality JSONL before migration", "rebuild graph from normalized People workspace", "run graph quality lint and compare node/edge counts", "switch reads only after rollback export is verified"}
	if recommended == "kuzu_cli" {
		return append([]string{"pin Kuzu version and checksum", "run managed install or executable smoke test", "write Cypher/CSV snapshot without mutating JSON"}, base...)
	}
	if recommended == "external" || recommended == "gbrain_pglite" {
		return append([]string{"write a schema mapping document", "run one-way import into a disposable target", "compare search results against embedded JSON"}, base...)
	}
	return base
}

// workloadPressure approximates when local graph size starts favoring analytical backends.
func workloadPressure(nodes int, edges int) float64 {
	if nodes < 0 {
		nodes = 0
	}
	if edges < 0 {
		edges = 0
	}
	return clamp01(float64(nodes)/50000.0 + float64(edges)/250000.0)
}

// executableAvailable checks PATH for a command without running it.
func executableAvailable(executable string) bool {
	executable = strings.TrimSpace(executable)
	if executable == "" {
		return false
	}
	_, err := exec.LookPath(executable)
	return err == nil
}
