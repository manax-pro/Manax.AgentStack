package fileops

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
)

// tempCounter differentiates temporary filenames created by multiple atomic writes in one process.
var tempCounter uint64

// WriteFileAtomic writes data to a temporary file in the target directory and then renames it into place.
//
// The temporary file is fsynced before rename so a completed call is resilient to normal process crashes.
// On Unix-like systems the final rename replaces the destination atomically. On Windows, Go cannot always
// replace an existing destination with os.Rename, so the function falls back to removing the destination
// before renaming; the fallback is kept only for local developer usability because the production target is Linux.
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("atomic write path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create parent directory for %s: %w", path, err)
	}

	tmp := filepath.Join(filepath.Dir(path), fmt.Sprintf(".%s.tmp.%d.%d", filepath.Base(path), os.Getpid(), atomic.AddUint64(&tempCounter, 1)))
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return fmt.Errorf("failed to create temporary file for %s: %w", path, err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()

	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to write temporary file for %s: %w", path, err)
	}
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to chmod temporary file for %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to sync temporary file for %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close temporary file for %s: %w", path, err)
	}

	if err := os.Rename(tmp, path); err != nil {
		if runtime.GOOS == "windows" {
			_ = os.Remove(path)
			if retryErr := os.Rename(tmp, path); retryErr == nil {
				cleanup = false
				return nil
			}
		}
		return fmt.Errorf("failed to replace %s atomically: %w", path, err)
	}
	cleanup = false
	return nil
}

// WriteFileIfMissing creates path with data only when the file does not already exist.
//
// The function uses O_EXCL so a concurrently created operator-edited file is not overwritten. This is used
// for seed files such as SOUL.md and MEMORY.md where first-install defaults are useful but later human edits
// must remain authoritative.
func WriteFileIfMissing(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("create-if-missing path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create parent directory for %s: %w", path, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", path, err)
	}
	success := false
	defer func() {
		if !success {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to chmod %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to sync %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close %s: %w", path, err)
	}
	success = true
	return nil
}

// EnsurePrivateFile creates path if missing and ensures that its mode is private enough for audit or secret data.
//
// Existing files are not truncated. The function is intentionally small and Linux-friendly: it creates the parent
// directory, opens the file in append mode to avoid destroying existing JSONL logs, and applies the requested mode.
func EnsurePrivateFile(path string, perm os.FileMode) error {
	if path == "" {
		return errors.New("private file path is empty")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create parent directory for %s: %w", path, err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, perm)
	if err != nil {
		return fmt.Errorf("failed to create private file %s: %w", path, err)
	}
	if err := file.Chmod(perm); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to chmod private file %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close private file %s: %w", path, err)
	}
	return nil
}
