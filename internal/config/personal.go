package config

// PersonalMemoryConfig controls structured contact, relationship, and preference memory extracted from conversations and edited in the Web UI.
type PersonalMemoryConfig struct {
	// Enabled serves the People section and allows review-pending extraction from redacted user-authored conversations.
	Enabled bool `json:"enabled"`
	// WorkspaceFile is the private JSON file that stores structured person, contact, birthday, relationship, and preference records.
	WorkspaceFile string `json:"workspaceFile"`
	// MaxRecords limits stored person records so accidental automation loops cannot grow the file without bound.
	MaxRecords int `json:"maxRecords"`
	// AutoExtractFromConversations allows conservative review-pending extraction from audited conversation bodies.
	AutoExtractFromConversations bool `json:"autoExtractFromConversations"`
	// MinExtractionConfidence prevents very weak heuristic person candidates from being persisted.
	MinExtractionConfidence float64 `json:"minExtractionConfidence"`
}

// KnowledgeGraphConfig controls the local personal and social knowledge graph projection shown in the Web UI.
type KnowledgeGraphConfig struct {
	// Enabled serves the Knowledge Graph section and stores a local graph projection from explicit personal-memory records.
	Enabled bool `json:"enabled"`
	// GraphFile is the private JSON graph file used by the embedded graph store.
	GraphFile string `json:"graphFile"`
	// MaxNodes limits graph vertices generated from local memory workspaces.
	MaxNodes int `json:"maxNodes"`
	// MaxEdges limits graph edges generated from local memory workspaces.
	MaxEdges int `json:"maxEdges"`
	// AutoBuildFromPeople rebuilds the graph after accepted People workspace changes.
	AutoBuildFromPeople bool `json:"autoBuildFromPeople"`
	// Engine identifies the graph backend. Supported values are embedded_json, kuzu_cli, gbrain_pglite, and external.
	Engine string `json:"engine"`
	// KuzuDatabasePath is the operator-owned Kuzu database directory used when Engine is kuzu_cli.
	KuzuDatabasePath string `json:"kuzuDatabasePath,omitempty"`
	// KuzuExecutable is the kuzu-compatible executable used when Engine is kuzu_cli.
	KuzuExecutable string `json:"kuzuExecutable,omitempty"`
	// KuzuArguments are optional CLI arguments; {database} and {snapshot} placeholders are expanded at runtime.
	KuzuArguments []string `json:"kuzuArguments,omitempty"`
	// KuzuCypherSnapshotFile receives the generated Cypher snapshot before an optional CLI synchronization attempt.
	KuzuCypherSnapshotFile string `json:"kuzuCypherSnapshotFile,omitempty"`
	// KuzuSyncOnRebuild enables best-effort Cypher synchronization after graph rebuild/import operations.
	KuzuSyncOnRebuild bool `json:"kuzuSyncOnRebuild,omitempty"`
	// KuzuAutoInstall permits Manax to install a managed, local Kuzu CLI copy when Engine is kuzu_cli and no executable is found.
	KuzuAutoInstall bool `json:"kuzuAutoInstall,omitempty"`
	// KuzuInstallDir is the private directory used for the managed Kuzu CLI installation when KuzuAutoInstall is enabled.
	KuzuInstallDir string `json:"kuzuInstallDir,omitempty"`
	// KuzuManagedVersion is the pinned Kuzu release tag used by the managed installer, for example v0.11.3.
	KuzuManagedVersion string `json:"kuzuManagedVersion,omitempty"`
	// KuzuDownloadBaseURL is the release base URL used by the managed installer; empty uses the official GitHub release base.
	KuzuDownloadBaseURL string `json:"kuzuDownloadBaseUrl,omitempty"`
	// KuzuExpectedSHA256 optionally pins the expected SHA-256 digest of the downloaded CLI archive.
	KuzuExpectedSHA256 string `json:"kuzuExpectedSha256,omitempty"`
	// KuzuChecksumManifestURL optionally points to a checksum manifest whose lines contain SHA-256 digests and archive names.
	KuzuChecksumManifestURL string `json:"kuzuChecksumManifestUrl,omitempty"`
	// KuzuRequireChecksum rejects managed downloads when no expected checksum can be resolved.
	KuzuRequireChecksum bool `json:"kuzuRequireChecksum,omitempty"`
	// KuzuSignatureURL optionally points to a detached signature file for the managed Kuzu archive.
	KuzuSignatureURL string `json:"kuzuSignatureUrl,omitempty"`
	// KuzuSignatureVerifier is an operator-owned verifier command, for example ["gpg", "--verify", "{signature}", "{archive}"].
	KuzuSignatureVerifier []string `json:"kuzuSignatureVerifier,omitempty"`
	// KuzuRequireSignature rejects managed downloads unless the detached signature verifies successfully.
	KuzuRequireSignature bool `json:"kuzuRequireSignature,omitempty"`
	// KuzuBootstrapMode selects inline, csv, or auto data loading for CLI synchronization.
	KuzuBootstrapMode string `json:"kuzuBootstrapMode,omitempty"`
	// KuzuCSVSnapshotDir receives sidecar CSV files when COPY-based Kuzu bootstrap is used.
	KuzuCSVSnapshotDir string `json:"kuzuCsvSnapshotDir,omitempty"`
	// KuzuCSVThreshold is the node+edge count at which auto bootstrap switches to CSV COPY.
	KuzuCSVThreshold int `json:"kuzuCsvThreshold,omitempty"`
	// InstallCommand is retained for operator-owned external graph engines; it is not executed automatically by the Web UI.
	InstallCommand string `json:"installCommand,omitempty"`
}
