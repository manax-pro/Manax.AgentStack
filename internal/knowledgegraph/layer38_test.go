package knowledgegraph

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"manax/agent-stack/internal/people"
)

func TestForceLayoutWorkspaceReturnsBoundedCoordinates(t *testing.T) {
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual", Profession: "engineer", Preferences: []people.Preference{{Topic: "travel", Value: "rail", Confidence: 1, Source: "manual"}}}}}, 100, 100)
	layout := ForceLayoutWorkspace(workspace, LayoutOptions{Width: 320, Height: 240, Iterations: 12, MinWeight: 0.1, ClusterByKind: true})
	if len(layout.Positions) != len(workspace.Nodes) {
		t.Fatalf("expected positions for every node, got %d of %d", len(layout.Positions), len(workspace.Nodes))
	}
	for id, point := range layout.Positions {
		if point.X < 0 || point.X > 320 || point.Y < 0 || point.Y > 240 {
			t.Fatalf("node %s outside canvas: %#v", id, point)
		}
	}
}

func TestSavedViewPersistsNodePositionsAndEdgeVisibility(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	view, err := store.SaveView(SavedView{Name: "positioned", Query: SearchQuery{Text: "Alice"}, NodePositions: map[string]CanvasPoint{"node-1": {X: 10, Y: 20}}, EdgeVisibility: map[string]bool{"has_preference": false}})
	if err != nil {
		t.Fatalf("SaveView failed: %v", err)
	}
	views, err := store.SavedViews()
	if err != nil {
		t.Fatalf("SavedViews failed: %v", err)
	}
	if len(views) != 1 || views[0].ID != view.ID || views[0].NodePositions["node-1"].X != 10 || views[0].EdgeVisibility["has_preference"] {
		t.Fatalf("saved view did not retain layout metadata: %#v", views)
	}
}

func TestRunKuzuQueryStreamsQueryToCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture uses POSIX sh")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake-kuzu")
	out := filepath.Join(dir, "query.txt")
	script := "#!/bin/sh\ncat > \"" + out + "\"\necho ok\n"
	if err := os.WriteFile(exe, []byte(script), 0o700); err != nil {
		t.Fatalf("write fake kuzu failed: %v", err)
	}
	result, err := RunKuzuQuery(context.Background(), KuzuSyncConfig{Enabled: true, Executable: exe, DatabasePath: filepath.Join(dir, "graph.kuzu")}, KuzuQueryRequest{Query: "MATCH (n) RETURN n LIMIT 1;"})
	if err != nil {
		t.Fatalf("RunKuzuQuery failed: %v result=%#v", err, result)
	}
	if result.Status != "executed" || !strings.Contains(result.OutputPreview, "ok") {
		t.Fatalf("unexpected query result: %#v", result)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read query capture failed: %v", err)
	}
	if !strings.Contains(string(data), "MATCH (n)") {
		t.Fatalf("query was not streamed to CLI: %q", string(data))
	}
}
