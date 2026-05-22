package knowledgegraph

import (
	"context"
	"path/filepath"
	"testing"

	"manax/agent-stack/internal/people"
)

func TestEmbeddedBackendReplaceSearchAndExport(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	backend := NewBackend("embedded_json", store, KuzuSyncConfig{})
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual", Profession: "engineer"}}}, 100, 100)
	if _, err := backend.Replace(context.Background(), workspace); err != nil {
		t.Fatalf("Replace failed: %v", err)
	}
	result, err := backend.Search(context.Background(), SearchQuery{Text: "Alice", Limit: 10})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(result.Nodes) == 0 {
		t.Fatalf("expected Alice search result: %#v", result)
	}
	export, err := backend.Export(context.Background(), SnapshotFormatJSONL)
	if err != nil || len(export.Data) == 0 {
		t.Fatalf("Export failed: %#v err=%v", export, err)
	}
}

func TestSavedViewsSurviveGraphRebuild(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	view, err := store.SaveView(SavedView{Name: "People view", Query: SearchQuery{Text: "people", Limit: 20}, HideWeakEdges: true, ClusterByKind: true, CollapsedKinds: []string{"preference"}, MinWeight: 0.5})
	if err != nil {
		t.Fatalf("SaveView failed: %v", err)
	}
	if _, err := store.RebuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Source: "manual"}}}); err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	views, err := store.SavedViews()
	if err != nil {
		t.Fatalf("SavedViews failed: %v", err)
	}
	if len(views) != 1 || views[0].ID != view.ID || views[0].CollapsedKinds[0] != "preference" {
		t.Fatalf("saved view did not survive rebuild: %#v", views)
	}
	deleted, err := store.DeleteView(view.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteView failed: deleted=%v err=%v", deleted, err)
	}
}
