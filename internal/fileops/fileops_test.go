package fileops

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWriteFileAtomicReplacesExistingFile verifies generated files are replaced without leaving stale content.
func TestWriteFileAtomicReplacesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatalf("seed write failed: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("new"), 0o600); err != nil {
		t.Fatalf("atomic write failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(data) != "new" {
		t.Fatalf("unexpected file content: %q", string(data))
	}
}

// TestWriteFileIfMissingPreservesExistingFile verifies operator-edited seed files are never overwritten.
func TestWriteFileIfMissingPreservesExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "SOUL.md")
	if err := WriteFileIfMissing(path, []byte("first"), 0o600); err != nil {
		t.Fatalf("initial write failed: %v", err)
	}
	if err := WriteFileIfMissing(path, []byte("second"), 0o600); err != nil {
		t.Fatalf("second write failed: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(data) != "first" {
		t.Fatalf("existing file was overwritten: %q", string(data))
	}
}
