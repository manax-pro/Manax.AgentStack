package qualitygate

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// TrustRootRegistryVersion is the current on-disk schema for the local public-key trust-root registry.
	TrustRootRegistryVersion = 1
)

// TrustRootRegistryDocument is the persistent local registry used by CI provenance verification and WebUI review.
type TrustRootRegistryDocument struct {
	// Version identifies the registry schema version.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the registry file was first written.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the registry file was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// RotationDays is the expected maximum signing-key review interval.
	RotationDays int `json:"rotation_days"`
	// CurrentKeyID identifies the signing key currently expected in CI.
	CurrentKeyID string `json:"current_key_id,omitempty"`
	// Roots contains non-secret Ed25519 public trust roots.
	Roots []TrustRoot `json:"roots"`
}

// TrustRootRegistryStoreResult returns the saved registry and its derived quality report.
type TrustRootRegistryStoreResult struct {
	// Path is the local registry path used by the API or CLI caller.
	Path string `json:"path"`
	// Registry contains the normalized persisted registry.
	Registry TrustRootRegistryDocument `json:"registry"`
	// Report contains the same hygiene report used by verification gates.
	Report TrustRootRegistryReport `json:"report"`
}

// LoadTrustRootRegistry loads a non-secret trust-root registry from disk, returning an empty document when absent.
func LoadTrustRootRegistry(path string) (TrustRootRegistryDocument, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return TrustRootRegistryDocument{}, errors.New("trust-root registry path is empty")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now().UTC()
		return TrustRootRegistryDocument{Version: TrustRootRegistryVersion, CreatedAt: now, UpdatedAt: now, RotationDays: 180, Roots: []TrustRoot{}}, nil
	}
	if err != nil {
		return TrustRootRegistryDocument{}, err
	}
	var document TrustRootRegistryDocument
	if err := json.Unmarshal(data, &document); err != nil {
		return TrustRootRegistryDocument{}, err
	}
	return NormalizeTrustRootRegistryDocument(document), nil
}

// SaveTrustRootRegistry normalizes and atomically writes a trust-root registry with private file permissions.
func SaveTrustRootRegistry(path string, input TrustRootRegistryInput) (TrustRootRegistryStoreResult, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return TrustRootRegistryStoreResult{}, errors.New("trust-root registry path is empty")
	}
	existing, _ := LoadTrustRootRegistry(path)
	now := time.Now().UTC()
	createdAt := existing.CreatedAt
	if createdAt.IsZero() {
		createdAt = now
	}
	document := NormalizeTrustRootRegistryDocument(TrustRootRegistryDocument{Version: TrustRootRegistryVersion, CreatedAt: createdAt, UpdatedAt: now, RotationDays: input.RotationDays, CurrentKeyID: input.CurrentKeyID, Roots: input.Roots})
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return TrustRootRegistryStoreResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return TrustRootRegistryStoreResult{}, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return TrustRootRegistryStoreResult{}, err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return TrustRootRegistryStoreResult{}, err
	}
	_ = os.Chmod(path, 0o600)
	return TrustRootRegistryStoreResult{Path: path, Registry: document, Report: BuildTrustRootRegistryReport(document.AsInput())}, nil
}

// DeleteTrustRootRegistry removes the local registry file when an operator intentionally resets trust-root state.
func DeleteTrustRootRegistry(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return errors.New("trust-root registry path is empty")
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to delete trust-root registry: %w", err)
	}
	return nil
}

// NormalizeTrustRootRegistryDocument fills defaults and deduplicates roots in a persistent registry document.
func NormalizeTrustRootRegistryDocument(document TrustRootRegistryDocument) TrustRootRegistryDocument {
	if document.Version <= 0 {
		document.Version = TrustRootRegistryVersion
	}
	if document.CreatedAt.IsZero() {
		document.CreatedAt = time.Now().UTC()
	}
	if document.UpdatedAt.IsZero() {
		document.UpdatedAt = document.CreatedAt
	}
	if document.RotationDays <= 0 {
		document.RotationDays = 180
	}
	if document.RotationDays > 1095 {
		document.RotationDays = 1095
	}
	document.CurrentKeyID = strings.TrimSpace(document.CurrentKeyID)
	document.Roots = normalizeTrustRootRegistry(document.Roots)
	return document
}

// AsInput converts a persistent registry document into the existing stateless registry-report input.
func (d TrustRootRegistryDocument) AsInput() TrustRootRegistryInput {
	d = NormalizeTrustRootRegistryDocument(d)
	return TrustRootRegistryInput{Roots: d.Roots, RotationDays: d.RotationDays, CurrentKeyID: d.CurrentKeyID, Now: time.Now().UTC()}
}
