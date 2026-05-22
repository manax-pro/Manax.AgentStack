package knowledgegraph

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer40KuzuInstallerVerifiesSHA256(t *testing.T) {
	archive := fakeKuzuTarGz(t)
	digest := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	installDir := filepath.Join(t.TempDir(), "kuzu")
	result, err := EnsureKuzuCLI(context.Background(), KuzuInstallConfig{Enabled: true, AutoInstall: true, Executable: filepath.Join(t.TempDir(), "missing-kuzu"), InstallDir: installDir, Version: "v0.11.3", DownloadBaseURL: server.URL, ExpectedSHA256: hex.EncodeToString(digest[:]), RequireChecksum: true, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("EnsureKuzuCLI failed: %v", err)
	}
	if result.Status != "installed" || !result.ChecksumVerified || result.ActualSHA256 == "" {
		t.Fatalf("expected verified installation, got %#v", result)
	}
}

func TestLayer40KuzuInstallerRejectsChecksumMismatch(t *testing.T) {
	archive := fakeKuzuTarGz(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	result, err := EnsureKuzuCLI(context.Background(), KuzuInstallConfig{Enabled: true, AutoInstall: true, Executable: filepath.Join(t.TempDir(), "missing-kuzu"), InstallDir: filepath.Join(t.TempDir(), "kuzu"), Version: "v0.11.3", DownloadBaseURL: server.URL, ExpectedSHA256: strings.Repeat("0", 64), RequireChecksum: true, Timeout: 5 * time.Second})
	if err == nil {
		t.Fatal("expected checksum mismatch error")
	}
	if result.Status != "checksum_mismatch" {
		t.Fatalf("expected checksum_mismatch status, got %#v", result)
	}
}

func TestLayer40KuzuBootstrapContainsSchemaAndData(t *testing.T) {
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Profession: "engineer"}}}, 100, 100)
	script := EncodeWorkspaceKuzuBootstrap(workspace)
	for _, expected := range []string{"CREATE NODE TABLE ManaxNode", "CREATE REL TABLE ManaxRel", "CREATE (:ManaxNode", "Alice Smith"} {
		if !strings.Contains(script, expected) {
			t.Fatalf("expected %q in bootstrap script: %s", expected, script)
		}
	}
}

func TestLayer40KuzuParserCapturesMarkdownAndErrors(t *testing.T) {
	parsed := ParseKuzuOutput("| name | kind |\n| --- | --- |\n| Alice | person |\nRuntime exception: sample failure\n", 10)
	if parsed.Format != "markdown" || len(parsed.Rows) != 1 || parsed.Rows[0]["name"] != "Alice" {
		t.Fatalf("unexpected parsed markdown: %#v", parsed)
	}
	if len(parsed.ErrorLines) != 1 {
		t.Fatalf("expected parser to keep error diagnostics: %#v", parsed)
	}
}

func fakeKuzuTarGz(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tw := tar.NewWriter(gz)
	payload := []byte("#!/usr/bin/env sh\necho kuzu\n")
	if err := tw.WriteHeader(&tar.Header{Name: "kuzu", Mode: 0o700, Size: int64(len(payload))}); err != nil {
		t.Fatalf("WriteHeader failed: %v", err)
	}
	if _, err := tw.Write(payload); err != nil {
		t.Fatalf("Write failed: %v", err)
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close failed: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip close failed: %v", err)
	}
	return buffer.Bytes()
}
