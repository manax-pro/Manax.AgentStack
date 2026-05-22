package knowledgegraph

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultKuzuManagedVersion is the pinned release used by the managed local CLI installer.
	DefaultKuzuManagedVersion = "v0.11.3"
	// DefaultKuzuReleaseBaseURL is the official GitHub release base used when no mirror is configured.
	DefaultKuzuReleaseBaseURL = "https://github.com/kuzudb/kuzu/releases/download"
)

// KuzuInstallConfig describes the bounded managed-local installation policy for the Kuzu CLI.
type KuzuInstallConfig struct {
	// Enabled reports whether a Kuzu-backed graph engine is selected.
	Enabled bool `json:"enabled"`
	// AutoInstall allows the installer to download and extract a private Kuzu CLI copy when no executable is found.
	AutoInstall bool `json:"auto_install"`
	// Executable is the configured executable name or path used before attempting managed installation.
	Executable string `json:"executable,omitempty"`
	// InstallDir is the private directory that receives the managed Kuzu CLI executable.
	InstallDir string `json:"install_dir,omitempty"`
	// Version is the pinned Kuzu release tag, for example v0.11.3.
	Version string `json:"version,omitempty"`
	// DownloadBaseURL is the release base URL; empty uses DefaultKuzuReleaseBaseURL.
	DownloadBaseURL string `json:"download_base_url,omitempty"`
	// ExpectedSHA256 optionally pins the exact SHA-256 digest of the archive selected for this host.
	ExpectedSHA256 string `json:"expected_sha256,omitempty"`
	// ChecksumManifestURL optionally points to a checksum manifest with SHA-256 and archive names.
	ChecksumManifestURL string `json:"checksum_manifest_url,omitempty"`
	// RequireChecksum rejects managed downloads when neither ExpectedSHA256 nor a manifest digest can be resolved.
	RequireChecksum bool `json:"require_checksum,omitempty"`
	// SignatureURL optionally points to a detached signature for the selected release archive.
	SignatureURL string `json:"signature_url,omitempty"`
	// SignatureVerifier is an operator-owned command template used to verify detached signatures.
	SignatureVerifier []string `json:"signature_verifier,omitempty"`
	// RequireSignature rejects managed downloads when no detached signature can be verified.
	RequireSignature bool `json:"require_signature,omitempty"`
	// Timeout bounds the download and extraction operation.
	Timeout time.Duration `json:"timeout,omitempty"`
}

// KuzuInstallResult records the outcome of a startup or explicit managed Kuzu CLI check.
type KuzuInstallResult struct {
	// Enabled mirrors the graph-engine state supplied by configuration.
	Enabled bool `json:"enabled"`
	// AutoInstall reports whether managed installation was allowed.
	AutoInstall bool `json:"auto_install"`
	// Status is skipped, already_present, managed_present, installed, missing, unsupported, checksum_required, checksum_mismatch, or failed.
	Status string `json:"status"`
	// Executable is the executable path that should be used after the check.
	Executable string `json:"executable,omitempty"`
	// InstallDir is the managed installation directory inspected or written by the installer.
	InstallDir string `json:"install_dir,omitempty"`
	// Version is the pinned release tag used for managed downloads.
	Version string `json:"version,omitempty"`
	// Platform is the normalized Kuzu archive platform selected for the host.
	Platform string `json:"platform,omitempty"`
	// DownloadURL is the exact archive URL used when a download was attempted.
	DownloadURL string `json:"download_url,omitempty"`
	// ChecksumManifestURL is the manifest URL used to resolve ExpectedSHA256 when configured.
	ChecksumManifestURL string `json:"checksum_manifest_url,omitempty"`
	// ExpectedSHA256 is the normalized expected archive digest used by verification.
	ExpectedSHA256 string `json:"expected_sha256,omitempty"`
	// ActualSHA256 is the archive digest computed after download.
	ActualSHA256 string `json:"actual_sha256,omitempty"`
	// ChecksumVerified is true only when a downloaded archive matched ExpectedSHA256.
	ChecksumVerified bool `json:"checksum_verified,omitempty"`
	// SignatureURL is the detached signature URL used for optional release verification.
	SignatureURL string `json:"signature_url,omitempty"`
	// SignatureVerified is true only when the configured verifier accepted the detached signature.
	SignatureVerified bool `json:"signature_verified,omitempty"`
	// DurationMillis is the wall-clock duration of the check.
	DurationMillis int64 `json:"duration_millis,omitempty"`
	// Error stores a bounded error message when installation failed.
	Error string `json:"error,omitempty"`
}

// EnsureKuzuCLI verifies an existing Kuzu CLI or installs a managed local copy when permitted.
func EnsureKuzuCLI(ctx context.Context, cfg KuzuInstallConfig) (KuzuInstallResult, error) {
	start := time.Now()
	cfg = normalizeKuzuInstallConfig(cfg)
	result := KuzuInstallResult{Enabled: cfg.Enabled, AutoInstall: cfg.AutoInstall, Status: "skipped", Executable: cfg.Executable, InstallDir: cfg.InstallDir, Version: cfg.Version, ChecksumManifestURL: cfg.ChecksumManifestURL, ExpectedSHA256: cfg.ExpectedSHA256, SignatureURL: cfg.SignatureURL}
	finish := func(err error) (KuzuInstallResult, error) {
		result.DurationMillis = time.Since(start).Milliseconds()
		return result, err
	}
	if !cfg.Enabled {
		return finish(nil)
	}
	if found, ok := existingKuzuExecutable(cfg.Executable); ok {
		result.Status = "already_present"
		result.Executable = found
		return finish(nil)
	}
	managed := managedKuzuExecutablePath(cfg.InstallDir)
	if found, ok := existingKuzuExecutable(managed); ok {
		result.Status = "managed_present"
		result.Executable = found
		return finish(nil)
	}
	if !cfg.AutoInstall {
		result.Status = "missing"
		result.Error = "kuzu executable was not found and auto_install is false"
		return finish(nil)
	}
	platform, archiveName, err := kuzuArchiveForHost(runtime.GOOS, runtime.GOARCH)
	if err != nil {
		result.Status = "unsupported"
		result.Error = err.Error()
		return finish(err)
	}
	result.Platform = platform
	result.DownloadURL = strings.TrimRight(cfg.DownloadBaseURL, "/") + "/" + cfg.Version + "/" + archiveName
	if cfg.Timeout <= 0 {
		cfg.Timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	expected := normalizeSHA256(cfg.ExpectedSHA256)
	if expected == "" && cfg.ChecksumManifestURL != "" {
		expected, err = resolveKuzuChecksumFromManifest(ctx, cfg.ChecksumManifestURL, archiveName)
		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			return finish(err)
		}
	}
	result.ExpectedSHA256 = expected
	if expected == "" && cfg.RequireChecksum {
		err := errors.New("managed Kuzu download requires a SHA-256 checksum but no expected digest was configured or found")
		result.Status = "checksum_required"
		result.Error = err.Error()
		return finish(err)
	}
	exe, actual, checksumVerified, signatureVerified, err := downloadAndInstallKuzu(ctx, result.DownloadURL, cfg.InstallDir, expected, cfg.SignatureURL, cfg.SignatureVerifier, cfg.RequireSignature)
	result.ActualSHA256 = actual
	result.ChecksumVerified = checksumVerified
	result.SignatureVerified = signatureVerified
	if err != nil {
		if strings.Contains(err.Error(), "checksum mismatch") {
			result.Status = "checksum_mismatch"
		} else if strings.Contains(err.Error(), "signature is required") {
			result.Status = "signature_required"
		} else if strings.Contains(err.Error(), "signature verification") {
			result.Status = "signature_failed"
		} else {
			result.Status = "failed"
		}
		result.Error = err.Error()
		return finish(err)
	}
	result.Status = "installed"
	result.Executable = exe
	return finish(nil)
}

func normalizeKuzuInstallConfig(cfg KuzuInstallConfig) KuzuInstallConfig {
	cfg.Executable = strings.TrimSpace(cfg.Executable)
	if cfg.Executable == "" {
		cfg.Executable = "kuzu"
	}
	cfg.InstallDir = strings.TrimSpace(cfg.InstallDir)
	cfg.Version = strings.TrimSpace(cfg.Version)
	if cfg.Version == "" {
		cfg.Version = DefaultKuzuManagedVersion
	}
	cfg.DownloadBaseURL = strings.TrimSpace(cfg.DownloadBaseURL)
	if cfg.DownloadBaseURL == "" {
		cfg.DownloadBaseURL = DefaultKuzuReleaseBaseURL
	}
	cfg.ExpectedSHA256 = normalizeSHA256(cfg.ExpectedSHA256)
	cfg.ChecksumManifestURL = strings.TrimSpace(cfg.ChecksumManifestURL)
	cfg.SignatureURL = strings.TrimSpace(cfg.SignatureURL)
	cfg.SignatureVerifier = normalizeSignatureVerifier(cfg.SignatureVerifier)
	return cfg
}

func existingKuzuExecutable(path string) (string, bool) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", false
	}
	if strings.ContainsRune(path, os.PathSeparator) || filepath.IsAbs(path) {
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path, true
		}
		return "", false
	}
	resolved, err := exec.LookPath(path)
	if err != nil {
		return "", false
	}
	return resolved, true
}

func managedKuzuExecutablePath(dir string) string {
	name := "kuzu"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if strings.TrimSpace(dir) == "" {
		return name
	}
	return filepath.Join(dir, name)
}

func kuzuArchiveForHost(goos string, goarch string) (string, string, error) {
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return "linux-x86_64", "kuzu_cli-linux-x86_64.tar.gz", nil
		case "arm64":
			return "linux-aarch64", "kuzu_cli-linux-aarch64.tar.gz", nil
		}
	case "darwin":
		return "osx-universal", "kuzu_cli-osx-universal.tar.gz", nil
	case "windows":
		if goarch == "amd64" {
			return "windows-x86_64", "kuzu_cli-windows-x86_64.zip", nil
		}
	}
	return "", "", fmt.Errorf("unsupported Kuzu CLI platform: %s/%s", goos, goarch)
}

func downloadAndInstallKuzu(ctx context.Context, downloadURL string, installDir string, expectedSHA256 string, signatureURL string, signatureVerifier []string, requireSignature bool) (string, string, bool, bool, error) {
	if strings.TrimSpace(installDir) == "" {
		return "", "", false, false, errors.New("managed Kuzu install directory is required")
	}
	if err := os.MkdirAll(installDir, 0o700); err != nil {
		return "", "", false, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", "", false, false, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", "", false, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", false, false, fmt.Errorf("kuzu download failed: HTTP %d", resp.StatusCode)
	}
	tmp, err := os.MkdirTemp(installDir, ".download-*")
	if err != nil {
		return "", "", false, false, err
	}
	defer os.RemoveAll(tmp)
	archiveName := "kuzu.tar.gz"
	if strings.HasSuffix(strings.ToLower(downloadURL), ".zip") {
		archiveName = "kuzu.zip"
	}
	archive := filepath.Join(tmp, archiveName)
	actual, err := writeArchiveFileWithSHA256(archive, resp.Body)
	if err != nil {
		return "", actual, false, false, err
	}
	verified := false
	if expectedSHA256 != "" {
		if actual != expectedSHA256 {
			return "", actual, false, false, fmt.Errorf("kuzu archive checksum mismatch: expected %s, got %s", expectedSHA256, actual)
		}
		verified = true
	}
	signatureVerified, err := verifyKuzuArchiveSignature(ctx, archive, tmp, signatureURL, signatureVerifier, requireSignature)
	if err != nil {
		return "", actual, verified, false, err
	}
	var extracted string
	if strings.HasSuffix(archiveName, ".zip") {
		extracted, err = extractKuzuZip(archive, tmp)
	} else {
		file, openErr := os.Open(archive)
		if openErr != nil {
			return "", actual, verified, false, openErr
		}
		extracted, err = extractKuzuTarGz(file, tmp)
		_ = file.Close()
	}
	if err != nil {
		return "", actual, verified, false, err
	}
	target := managedKuzuExecutablePath(installDir)
	if err := copyExecutable(extracted, target); err != nil {
		return "", actual, verified, false, err
	}
	return target, actual, verified, signatureVerified, nil
}

func writeArchiveFileWithSHA256(path string, reader io.Reader) (string, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	limited := io.LimitReader(reader, 256<<20)
	if _, err := io.Copy(io.MultiWriter(file, hash), limited); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func writeArchiveFile(path string, reader io.Reader) error {
	_, err := writeArchiveFileWithSHA256(path, reader)
	return err
}

func extractKuzuTarGz(reader io.Reader, dir string) (string, error) {
	gz, err := gzip.NewReader(reader)
	if err != nil {
		return "", err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if header.FileInfo().IsDir() || !isKuzuExecutableName(header.Name) {
			continue
		}
		path := filepath.Join(dir, filepath.Base(header.Name))
		if err := writeArchiveFile(path, tr); err != nil {
			return "", err
		}
		return path, os.Chmod(path, 0o700)
	}
	return "", errors.New("kuzu executable not found in tar.gz archive")
}

func extractKuzuZip(archive string, dir string) (string, error) {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	for _, entry := range zr.File {
		if entry.FileInfo().IsDir() || !isKuzuExecutableName(entry.Name) {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			return "", err
		}
		path := filepath.Join(dir, filepath.Base(entry.Name))
		err = writeArchiveFile(path, reader)
		_ = reader.Close()
		if err != nil {
			return "", err
		}
		return path, os.Chmod(path, 0o700)
	}
	return "", errors.New("kuzu executable not found in zip archive")
}

func verifyKuzuArchiveSignature(ctx context.Context, archive string, dir string, signatureURL string, verifier []string, requireSignature bool) (bool, error) {
	signatureURL = strings.TrimSpace(signatureURL)
	if signatureURL == "" {
		if requireSignature {
			return false, errors.New("managed Kuzu archive signature is required but kuzuSignatureUrl is empty")
		}
		return false, nil
	}
	if len(verifier) == 0 {
		return false, errors.New("kuzu signature verification requires kuzuSignatureVerifier")
	}
	signaturePath := filepath.Join(dir, "kuzu.sig")
	if err := downloadKuzuSignature(ctx, signatureURL, signaturePath); err != nil {
		return false, err
	}
	command, args := expandSignatureVerifier(verifier, archive, signaturePath)
	if command == "" {
		return false, errors.New("kuzu signature verifier command is empty")
	}
	cmd := exec.CommandContext(ctx, command, args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Errorf("kuzu signature verification failed: %w: %s", err, boundedKuzuOutput(string(output), 600))
	}
	return true, nil
}

func downloadKuzuSignature(ctx context.Context, signatureURL string, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, signatureURL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("kuzu signature download failed: HTTP %d", resp.StatusCode)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	_, err = io.Copy(file, io.LimitReader(resp.Body, 8<<20))
	return err
}

func normalizeSignatureVerifier(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func expandSignatureVerifier(template []string, archive string, signature string) (string, []string) {
	if len(template) == 0 {
		return "", nil
	}
	usedPlaceholder := false
	expanded := make([]string, 0, len(template)+2)
	for _, item := range template {
		if strings.Contains(item, "{archive}") || strings.Contains(item, "{signature}") {
			usedPlaceholder = true
		}
		item = strings.ReplaceAll(item, "{archive}", archive)
		item = strings.ReplaceAll(item, "{signature}", signature)
		expanded = append(expanded, item)
	}
	command := expanded[0]
	args := expanded[1:]
	if !usedPlaceholder {
		args = append(args, signature, archive)
	}
	return command, args
}

func resolveKuzuChecksumFromManifest(ctx context.Context, manifestURL string, archiveName string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("kuzu checksum manifest download failed: HTTP %d", resp.StatusCode)
	}
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, 4<<20))
	scanner.Buffer(make([]byte, 4096), 1<<20)
	needle := strings.ToLower(filepath.Base(archiveName))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(strings.ReplaceAll(line, "*", " "))
		if len(fields) < 2 {
			continue
		}
		digest := normalizeSHA256(fields[0])
		name := strings.ToLower(filepath.Base(fields[len(fields)-1]))
		if digest != "" && name == needle {
			return digest, nil
		}
	}
	if err := scanner.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("checksum for %s was not found in manifest", archiveName)
}

func normalizeSHA256(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "sha256:")
	if len(value) != 64 {
		return ""
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'f' || r >= '0' && r <= '9') {
			return ""
		}
	}
	return value
}

func isKuzuExecutableName(name string) bool {
	base := strings.ToLower(filepath.Base(name))
	return base == "kuzu" || base == "kuzu.exe"
}

func copyExecutable(source string, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	tmp := target + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	if err := os.Chmod(tmp, 0o700); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, target)
}
