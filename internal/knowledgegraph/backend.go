package knowledgegraph

import (
	"context"
	"errors"
)

// Backend describes the storage and query operations required by the Manax knowledge graph UI.
type Backend interface {
	// Name returns a stable backend label such as embedded_json or kuzu_cli.
	Name() string
	// Snapshot returns the current graph workspace.
	Snapshot(ctx context.Context) (Workspace, error)
	// Replace persists a complete graph workspace.
	Replace(ctx context.Context, workspace Workspace) (Workspace, error)
	// Search evaluates a bounded no-code graph search query.
	Search(ctx context.Context, query SearchQuery) (SearchResult, error)
	// Export encodes the current graph workspace in a migration-friendly format.
	Export(ctx context.Context, format string) (ExportResult, error)
	// Import replaces the current graph workspace from a trusted snapshot payload.
	Import(ctx context.Context, data []byte, format string) (Workspace, error)
}

// EmbeddedJSONBackend adapts Store to the graph backend abstraction without adding external dependencies.
type EmbeddedJSONBackend struct {
	// Store is the durable embedded JSON graph store used by the existing Manax runtime.
	Store *Store
}

// Name returns the stable backend identifier.
func (b EmbeddedJSONBackend) Name() string {
	return "embedded_json"
}

// Snapshot returns the current embedded graph workspace.
func (b EmbeddedJSONBackend) Snapshot(_ context.Context) (Workspace, error) {
	if b.Store == nil {
		return Workspace{}, errors.New("embedded graph store is disabled")
	}
	return b.Store.Snapshot()
}

// Replace persists a complete embedded graph workspace.
func (b EmbeddedJSONBackend) Replace(_ context.Context, workspace Workspace) (Workspace, error) {
	if b.Store == nil {
		return Workspace{}, errors.New("embedded graph store is disabled")
	}
	b.Store.mu.Lock()
	defer b.Store.mu.Unlock()
	workspace.ensure()
	if err := b.Store.saveLocked(workspace); err != nil {
		return Workspace{}, err
	}
	return workspace, nil
}

// Search evaluates a graph query against the embedded workspace.
func (b EmbeddedJSONBackend) Search(_ context.Context, query SearchQuery) (SearchResult, error) {
	if b.Store == nil {
		return SearchResult{}, errors.New("embedded graph store is disabled")
	}
	return b.Store.Search(query)
}

// Export encodes the embedded workspace in the requested snapshot format.
func (b EmbeddedJSONBackend) Export(_ context.Context, format string) (ExportResult, error) {
	if b.Store == nil {
		return ExportResult{}, errors.New("embedded graph store is disabled")
	}
	return b.Store.Export(format)
}

// Import replaces the embedded graph workspace from a trusted snapshot payload.
func (b EmbeddedJSONBackend) Import(_ context.Context, data []byte, format string) (Workspace, error) {
	if b.Store == nil {
		return Workspace{}, errors.New("embedded graph store is disabled")
	}
	return b.Store.ImportSnapshot(data, format)
}

// KuzuCLIBackend keeps embedded JSON as the authoritative local snapshot and synchronizes Cypher to an operator-owned Kuzu CLI target.
type KuzuCLIBackend struct {
	// Store is the authoritative embedded workspace used for safe local reads and exports.
	Store *Store
	// SyncConfig describes the optional Kuzu CLI synchronization target.
	SyncConfig KuzuSyncConfig
}

// Name returns the stable backend identifier.
func (b KuzuCLIBackend) Name() string {
	return "kuzu_cli"
}

// Snapshot returns the authoritative embedded workspace.
func (b KuzuCLIBackend) Snapshot(ctx context.Context) (Workspace, error) {
	return EmbeddedJSONBackend{Store: b.Store}.Snapshot(ctx)
}

// Replace persists the embedded workspace and then attempts an optional Kuzu CLI synchronization.
func (b KuzuCLIBackend) Replace(ctx context.Context, workspace Workspace) (Workspace, error) {
	stored, err := EmbeddedJSONBackend{Store: b.Store}.Replace(ctx, workspace)
	if err != nil {
		return Workspace{}, err
	}
	_, syncErr := SyncWorkspaceToKuzu(ctx, stored, b.SyncConfig)
	if syncErr != nil {
		return stored, syncErr
	}
	return stored, nil
}

// Search evaluates a graph query against the authoritative embedded workspace.
func (b KuzuCLIBackend) Search(ctx context.Context, query SearchQuery) (SearchResult, error) {
	return EmbeddedJSONBackend{Store: b.Store}.Search(ctx, query)
}

// Export encodes the authoritative embedded workspace in the requested snapshot format.
func (b KuzuCLIBackend) Export(ctx context.Context, format string) (ExportResult, error) {
	return EmbeddedJSONBackend{Store: b.Store}.Export(ctx, format)
}

// Import replaces the authoritative embedded workspace and optionally synchronizes Kuzu.
func (b KuzuCLIBackend) Import(ctx context.Context, data []byte, format string) (Workspace, error) {
	workspace, err := DecodeWorkspaceSnapshot(data, format)
	if err != nil {
		return Workspace{}, err
	}
	return b.Replace(ctx, workspace)
}

// NewBackend selects the graph backend implementation behind a normalized engine name.
func NewBackend(engine string, store *Store, kuzu KuzuSyncConfig) Backend {
	switch normalizeToken(engine) {
	case "kuzu_cli":
		return KuzuCLIBackend{Store: store, SyncConfig: kuzu}
	default:
		return EmbeddedJSONBackend{Store: store}
	}
}
