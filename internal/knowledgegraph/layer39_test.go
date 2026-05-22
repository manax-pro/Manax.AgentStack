package knowledgegraph

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseKuzuCSVOutput(t *testing.T) {
	parsed := ParseKuzuOutput("name,kind\nAlice,person\nAcme,company\n", 10)
	if parsed.Format != "csv" || len(parsed.Rows) != 2 || parsed.Rows[0]["name"] != "Alice" {
		t.Fatalf("unexpected parsed output: %#v", parsed)
	}
}

func TestEnsureKuzuCLIFindsManagedExecutable(t *testing.T) {
	dir := t.TempDir()
	name := "kuzu"
	if runtime.GOOS == "windows" {
		name = "kuzu.exe"
	}
	exe := filepath.Join(dir, name)
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatalf("write executable failed: %v", err)
	}
	result, err := EnsureKuzuCLI(context.Background(), KuzuInstallConfig{Enabled: true, AutoInstall: false, Executable: "definitely-not-kuzu", InstallDir: dir})
	if err != nil {
		t.Fatalf("EnsureKuzuCLI failed: %v", err)
	}
	if result.Status != "managed_present" || result.Executable != exe {
		t.Fatalf("unexpected result: %#v", result)
	}
}

func TestEnsureKuzuCLIDownloadsManagedTarball(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tarball fixture uses POSIX shell")
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !strings.Contains(request.URL.Path, "/vtest/kuzu_cli-") {
			t.Fatalf("unexpected download path: %s", request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/gzip")
		gz := gzip.NewWriter(writer)
		tw := tar.NewWriter(gz)
		payload := []byte("#!/bin/sh\necho kuzu-test\n")
		if err := tw.WriteHeader(&tar.Header{Name: "kuzu", Mode: 0o700, Size: int64(len(payload))}); err != nil {
			t.Fatalf("tar header failed: %v", err)
		}
		if _, err := tw.Write(payload); err != nil {
			t.Fatalf("tar write failed: %v", err)
		}
		_ = tw.Close()
		_ = gz.Close()
	}))
	defer server.Close()
	result, err := EnsureKuzuCLI(context.Background(), KuzuInstallConfig{Enabled: true, AutoInstall: true, Executable: "definitely-not-kuzu", InstallDir: t.TempDir(), Version: "vtest", DownloadBaseURL: server.URL})
	if err != nil {
		t.Fatalf("EnsureKuzuCLI download failed: %v", err)
	}
	if result.Status != "installed" {
		t.Fatalf("unexpected result: %#v", result)
	}
}
