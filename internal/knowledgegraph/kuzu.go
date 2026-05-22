package knowledgegraph

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"manax/agent-stack/internal/fileops"
)

// KuzuSyncConfig describes an optional operator-owned Kuzu CLI synchronization target.
type KuzuSyncConfig struct {
	// Enabled allows the synchronization attempt. Disabled configs only return a skipped status.
	Enabled bool `json:"enabled"`
	// Executable is the kuzu-compatible command to run. Empty defaults to kuzu discovered on PATH.
	Executable string `json:"executable,omitempty"`
	// DatabasePath is the local Kuzu database directory or file passed to command argument placeholders.
	DatabasePath string `json:"database_path,omitempty"`
	// Arguments are command arguments. {database} and {snapshot} placeholders are expanded before execution.
	Arguments []string `json:"arguments,omitempty"`
	// SnapshotFile is an optional local file that receives the generated Cypher before command execution.
	SnapshotFile string `json:"snapshot_file,omitempty"`
	// Timeout bounds command execution so a broken external backend cannot hang Web UI requests indefinitely.
	Timeout time.Duration `json:"timeout,omitempty"`
	// BootstrapMode selects inline, csv, or auto Kuzu import script generation.
	BootstrapMode string `json:"bootstrap_mode,omitempty"`
	// CSVDirectory receives temporary or persistent CSV files when BootstrapMode resolves to csv.
	CSVDirectory string `json:"csv_directory,omitempty"`
	// CSVThreshold is the node+edge count at which auto mode switches to CSV COPY.
	CSVThreshold int `json:"csv_threshold,omitempty"`
}

// KuzuSyncResult records the outcome of one optional Kuzu synchronization attempt.
type KuzuSyncResult struct {
	// Enabled reports whether the config requested synchronization.
	Enabled bool `json:"enabled"`
	// Status is skipped, snapshot_written, synced, or failed.
	Status string `json:"status"`
	// Executable is the resolved command path when command execution was attempted.
	Executable string `json:"executable,omitempty"`
	// DatabasePath is the configured target database path.
	DatabasePath string `json:"database_path,omitempty"`
	// SnapshotFile is the Cypher snapshot path written before execution, when configured.
	SnapshotFile string `json:"snapshot_file,omitempty"`
	// Command shows the bounded command line without embedding graph payload text.
	Command []string `json:"command,omitempty"`
	// DurationMillis is the external command runtime in milliseconds.
	DurationMillis int64 `json:"duration_millis,omitempty"`
	// OutputPreview stores a bounded stdout/stderr preview for diagnostics.
	OutputPreview string `json:"output_preview,omitempty"`
	// BootstrapMode is inline or csv after automatic mode resolution.
	BootstrapMode string `json:"bootstrap_mode,omitempty"`
	// BootstrapFiles lists sidecar CSV files used by COPY-based imports.
	BootstrapFiles []string `json:"bootstrap_files,omitempty"`
	// Error stores a bounded error message when synchronization failed.
	Error string `json:"error,omitempty"`
}

// SyncWorkspaceToKuzu exports a workspace to Cypher and optionally streams it into an operator-supplied Kuzu CLI command.
func SyncWorkspaceToKuzu(ctx context.Context, workspace Workspace, cfg KuzuSyncConfig) (KuzuSyncResult, error) {
	result := KuzuSyncResult{Enabled: cfg.Enabled, Status: "skipped", DatabasePath: cfg.DatabasePath, SnapshotFile: cfg.SnapshotFile}
	if !cfg.Enabled {
		return result, nil
	}
	artifact, cleanup, err := buildKuzuSyncArtifact(workspace, cfg)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}
	defer cleanup()
	result.BootstrapMode = artifact.Mode
	result.BootstrapFiles = append([]string(nil), artifact.Files...)
	script := artifact.Script
	if strings.TrimSpace(cfg.SnapshotFile) != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.SnapshotFile), 0o700); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			return result, err
		}
		if err := fileops.WriteFileAtomic(cfg.SnapshotFile, []byte(script), 0o600); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			return result, err
		}
		result.Status = "snapshot_written"
	}
	if strings.TrimSpace(cfg.Executable) == "" {
		if result.Status == "snapshot_written" {
			return result, nil
		}
		err := errors.New("kuzu executable is required when no snapshot_file-only sync is configured")
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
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
	if cfg.Timeout <= 0 {
		cfg.Timeout = 15 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	start := time.Now()
	command := exec.CommandContext(ctx, executable, args...)
	command.Stdin = strings.NewReader(script)
	output, runErr := command.CombinedOutput()
	result.DurationMillis = time.Since(start).Milliseconds()
	result.Executable = executable
	result.Command = append([]string{executable}, args...)
	result.OutputPreview = boundedKuzuOutput(string(output), 1200)
	if runErr != nil {
		result.Status = "failed"
		if ctx.Err() != nil {
			result.Error = ctx.Err().Error()
		} else {
			result.Error = runErr.Error()
		}
		return result, fmt.Errorf("kuzu sync failed: %w", runErr)
	}
	result.Status = "synced"
	return result, nil
}

func buildKuzuSyncArtifact(workspace Workspace, cfg KuzuSyncConfig) (KuzuBootstrapArtifact, func(), error) {
	mode := normalizeKuzuBootstrapMode(cfg.BootstrapMode)
	threshold := cfg.CSVThreshold
	if threshold <= 0 {
		threshold = 1000
	}
	csvDir := strings.TrimSpace(cfg.CSVDirectory)
	cleanup := func() {}
	if mode == KuzuBootstrapModeCSV || mode == KuzuBootstrapModeAuto && len(workspace.Nodes)+len(workspace.Edges) >= threshold {
		if csvDir == "" {
			if strings.TrimSpace(cfg.SnapshotFile) != "" {
				csvDir = cfg.SnapshotFile + ".assets"
			} else {
				tmp, err := os.MkdirTemp("", "manax-kuzu-bootstrap-*")
				if err != nil {
					return KuzuBootstrapArtifact{}, cleanup, err
				}
				csvDir = tmp
				cleanup = func() { _ = os.RemoveAll(tmp) }
			}
		}
	}
	artifact, err := EncodeWorkspaceKuzuBootstrapWithOptions(workspace, KuzuBootstrapOptions{Mode: cfg.BootstrapMode, CSVDirectory: csvDir, CSVThreshold: threshold})
	if err != nil {
		cleanup()
		return KuzuBootstrapArtifact{}, func() {}, err
	}
	return artifact, cleanup, nil
}

func resolveExecutable(executable string) (string, error) {
	executable = strings.TrimSpace(executable)
	if executable == "" {
		executable = "kuzu"
	}
	if strings.ContainsRune(executable, os.PathSeparator) || filepath.IsAbs(executable) {
		info, err := os.Stat(executable)
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return "", fmt.Errorf("kuzu executable points to a directory: %s", executable)
		}
		return executable, nil
	}
	resolved, err := exec.LookPath(executable)
	if err != nil {
		return "", err
	}
	return resolved, nil
}

func expandKuzuArgs(args []string, databasePath string, snapshotFile string) []string {
	if len(args) == 0 {
		return nil
	}
	result := make([]string, 0, len(args))
	for _, arg := range args {
		arg = strings.ReplaceAll(arg, "{database}", databasePath)
		arg = strings.ReplaceAll(arg, "{snapshot}", snapshotFile)
		if strings.TrimSpace(arg) != "" {
			result = append(result, arg)
		}
	}
	return result
}

func boundedKuzuOutput(value string, max int) string {
	value = strings.TrimSpace(value)
	if max <= 0 || len(value) <= max {
		return value
	}
	return value[:max] + "..."
}
