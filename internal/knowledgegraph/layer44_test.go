package knowledgegraph

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLayer44NestedOverlayExpandsClusterAndLaysOutSubgraph(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{Version: 1, CreatedAt: now, UpdatedAt: now, Nodes: []Node{
		{ID: "person:alice", Kind: NodePerson, Label: "Alice", CreatedAt: now, UpdatedAt: now},
		{ID: "preference:tea", Kind: NodePreference, Label: "Tea", CreatedAt: now, UpdatedAt: now},
		{ID: "company:acme", Kind: NodeCompany, Label: "Acme", CreatedAt: now, UpdatedAt: now},
	}, Edges: []Edge{
		{ID: "e1", From: "person:alice", To: "preference:tea", Predicate: EdgeHasPreference, Weight: 0.8, Confidence: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "e2", From: "person:alice", To: "company:acme", Predicate: EdgeAffiliatedWith, Weight: 0.9, Confidence: 1, CreatedAt: now, UpdatedAt: now},
	}}
	overlay := BuildNestedOverlay(workspace, NestedOverlayRequest{DrillDown: ProjectionDrillDownRequest{NodeID: "cluster:preference", Limit: 50}, Layout: LayoutOptions{Width: 500, Height: 300, Iterations: 10}})
	if len(overlay.DrillDown.Nodes) == 0 || len(overlay.Layout.Positions) == 0 {
		t.Fatalf("expected nested overlay nodes and layout: %#v", overlay)
	}
	if overlay.NodeKinds[NodePreference] == 0 {
		t.Fatalf("expected preference node kind count")
	}
}

func TestLayer44ManagedKuzuSmokeRunnerUsesFakeCLI(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-kuzu")
	if runtime.GOOS == "windows" {
		exe += ".bat"
		if err := os.WriteFile(exe, []byte("@echo off\r\necho name,count\r\necho nodes,2\r\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := os.WriteFile(exe, []byte("#!/bin/sh\ncat >/dev/null\necho 'name,count'\necho 'nodes,2'\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	result, err := RunManagedKuzuSmokeTest(context.Background(), KuzuManagedSmokeRequest{Install: KuzuInstallConfig{Enabled: true, Executable: exe}, Sync: KuzuSyncConfig{DatabasePath: filepath.Join(dir, "db"), SnapshotFile: filepath.Join(dir, "snapshot.cypher"), BootstrapMode: KuzuBootstrapModeCSV, CSVDirectory: filepath.Join(dir, "csv"), Timeout: time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != "passed" {
		t.Fatalf("expected passed smoke result, got %#v", result)
	}
	if !strings.Contains(result.Sync.OutputPreview, "nodes") {
		t.Fatalf("expected fake CLI output in sync preview")
	}
}

func TestLayer44ManagedKuzuSmokeWithRealDownloadWhenEnabled(t *testing.T) {
	if os.Getenv("MANAX_KUZU_MANAGED_SMOKE") != "1" {
		t.Skip("set MANAX_KUZU_MANAGED_SMOKE=1 to run managed Kuzu download smoke test")
	}
	dir := t.TempDir()
	result, err := RunManagedKuzuSmokeTest(context.Background(), KuzuManagedSmokeRequest{Install: KuzuInstallConfig{Enabled: true, AutoInstall: true, InstallDir: filepath.Join(dir, "kuzu"), Version: DefaultKuzuManagedVersion, Timeout: 120 * time.Second}, Sync: KuzuSyncConfig{DatabasePath: filepath.Join(dir, "db"), SnapshotFile: filepath.Join(dir, "snapshot.cypher"), BootstrapMode: KuzuBootstrapModeCSV, CSVDirectory: filepath.Join(dir, "csv"), Timeout: 60 * time.Second}})
	if err != nil {
		t.Fatalf("managed smoke failed: result=%#v err=%v", result, err)
	}
	if result.Status != "passed" {
		t.Fatalf("expected managed smoke to pass, got %#v", result)
	}
}
