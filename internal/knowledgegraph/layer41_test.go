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
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestLayer41KuzuCSVBootstrapWritesCopySidecars verifies that large graph synchronization can use Kuzu COPY sidecars instead of enormous inline CREATE scripts.
func TestLayer41KuzuCSVBootstrapWritesCopySidecars(t *testing.T) {
	dir := t.TempDir()
	workspace := Workspace{Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}, Edges: []Edge{{ID: "edge:1", From: "person:alice", To: "person:alice", Predicate: EdgeRelatedAs, Weight: 0.9, Confidence: 0.8, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}}
	artifact, err := EncodeWorkspaceKuzuBootstrapWithOptions(workspace, KuzuBootstrapOptions{Mode: KuzuBootstrapModeCSV, CSVDirectory: dir})
	if err != nil {
		t.Fatalf("CSV bootstrap failed: %v", err)
	}
	if artifact.Mode != KuzuBootstrapModeCSV || !strings.Contains(artifact.Script, "COPY ManaxNode") || !strings.Contains(artifact.Script, "COPY ManaxRel") {
		t.Fatalf("expected COPY-based Kuzu script, got mode=%s script=%s", artifact.Mode, artifact.Script)
	}
	for _, file := range artifact.Files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("expected sidecar %s to exist: %v", file, err)
		}
		if !bytes.Contains(data, []byte("Alice")) && !bytes.Contains(data, []byte("predicate")) {
			t.Fatalf("unexpected sidecar content in %s: %s", file, string(data))
		}
	}
}

// TestLayer41SyncWorkspaceToKuzuCSVSnapshotOnly verifies that snapshot-only sync keeps persistent CSV sidecars next to the script.
func TestLayer41SyncWorkspaceToKuzuCSVSnapshotOnly(t *testing.T) {
	dir := t.TempDir()
	snapshot := filepath.Join(dir, "graph.cypher")
	workspace := Workspace{Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}}, Edges: nil}
	result, err := SyncWorkspaceToKuzu(context.Background(), workspace, KuzuSyncConfig{Enabled: true, SnapshotFile: snapshot, BootstrapMode: KuzuBootstrapModeCSV})
	if err != nil {
		t.Fatalf("snapshot-only CSV sync failed: %v", err)
	}
	if result.Status != "snapshot_written" || result.BootstrapMode != KuzuBootstrapModeCSV || len(result.BootstrapFiles) != 2 {
		t.Fatalf("unexpected sync result: %#v", result)
	}
	if _, err := os.Stat(snapshot + ".assets"); err != nil {
		t.Fatalf("expected persistent CSV assets directory: %v", err)
	}
}

// TestLayer41ParseKuzuJSONOutput verifies structured parsing for JSON-style CLI or scripted outputs.
func TestLayer41ParseKuzuJSONOutput(t *testing.T) {
	parsed := ParseKuzuOutput(`[{"name":"Alice","kind":"person"},{"name":"Manax","kind":"company"}]`, 10)
	if parsed.Format != "json" || len(parsed.Rows) != 2 || parsed.Rows[0]["name"] != "Alice" {
		t.Fatalf("unexpected parsed JSON table: %#v", parsed)
	}
}

// TestLayer41EnsureKuzuCLIVerifiesDetachedSignature exercises the managed installer signature hook with a fake verifier.
func TestLayer41EnsureKuzuCLIVerifiesDetachedSignature(t *testing.T) {
	archive := buildLayer41KuzuArchive(t)
	digest := sha256.Sum256(archive)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, ".sig"):
			_, _ = w.Write([]byte("fake-signature"))
		default:
			_, _ = w.Write(archive)
		}
	}))
	defer server.Close()
	verifier := writeLayer41Verifier(t)
	result, err := EnsureKuzuCLI(context.Background(), KuzuInstallConfig{Enabled: true, AutoInstall: true, Executable: filepath.Join(t.TempDir(), "missing-kuzu"), InstallDir: filepath.Join(t.TempDir(), "kuzu"), Version: "v0.11.3", DownloadBaseURL: server.URL, ExpectedSHA256: hex.EncodeToString(digest[:]), RequireChecksum: true, SignatureURL: server.URL + "/kuzu.sig", SignatureVerifier: []string{verifier, "{signature}", "{archive}"}, RequireSignature: true, Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("EnsureKuzuCLI signature verification failed: %v result=%#v", err, result)
	}
	if result.Status != "installed" || !result.SignatureVerified || !result.ChecksumVerified {
		t.Fatalf("unexpected installer result: %#v", result)
	}
}

func buildLayer41KuzuArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	name := "kuzu"
	if runtime.GOOS == "windows" {
		name = "kuzu.exe"
	}
	body := []byte("#!/bin/sh\necho kuzu\n")
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o700, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeLayer41Verifier(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "verify.sh")
	body := "#!/bin/sh\ntest -s \"$1\" && test -s \"$2\"\n"
	if runtime.GOOS == "windows" {
		path = filepath.Join(dir, "verify.bat")
		body = "@echo off\nif not exist %1 exit /b 1\nif not exist %2 exit /b 1\nexit /b 0\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}
