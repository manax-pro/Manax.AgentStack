package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStoreUpsertBuildsSafeProviderLinks verifies ticket requests persist and generate user-confirmed booking handoff URLs.
func TestStoreUpsertBuildsSafeProviderLinks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tickets.json")
	store, err := NewStore(path, 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	stored, err := store.Upsert(SearchRequest{Category: CategoryFlight, Origin: "Chisinau", Destination: "Berlin", StartDate: "2026-06-01", Adults: 2, Currency: "eur"})
	if err != nil {
		t.Fatalf("Upsert failed: %v", err)
	}
	if stored.ID == "" || stored.CreatedAt.IsZero() || stored.UpdatedAt.IsZero() {
		t.Fatalf("stored request was not initialized: %+v", stored)
	}
	if stored.Currency != "EUR" {
		t.Fatalf("currency was not normalized: %+v", stored)
	}
	if len(stored.ProviderLinks) == 0 {
		t.Fatalf("expected provider links: %+v", stored)
	}
	for _, link := range stored.ProviderLinks {
		if !strings.HasPrefix(link.URL, "https://") {
			t.Fatalf("provider link must be HTTPS: %+v", link)
		}
		if !link.RequiresUserConfirmation {
			t.Fatalf("purchase-capable provider link must require user confirmation: %+v", link)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat workspace failed: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("workspace permission = %o, want 0600", info.Mode().Perm())
	}
}

// TestStoreRejectsIncompleteTravelRequest verifies travel categories require enough route information.
func TestStoreRejectsIncompleteTravelRequest(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "tickets.json"), 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(SearchRequest{Category: CategoryTrain, Origin: "Paris"}); err == nil {
		t.Fatal("expected incomplete train route to be rejected")
	}
}

// TestStoreBoundsAndDeletesRequests verifies durable request limits and deletion semantics.
func TestStoreBoundsAndDeletesRequests(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "tickets.json"), 1)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	first, err := store.Upsert(SearchRequest{Category: CategoryCinema, Query: "Dune", Location: "Paris"})
	if err != nil {
		t.Fatalf("first upsert failed: %v", err)
	}
	if _, err := store.Upsert(SearchRequest{Category: CategoryCinema, Query: "Alien", Location: "Berlin"}); err == nil {
		t.Fatal("expected max-item bound to reject second distinct request")
	}
	deleted, err := store.Delete(first.ID)
	if err != nil || !deleted {
		t.Fatalf("delete failed deleted=%v err=%v", deleted, err)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(workspace.Requests) != 0 {
		t.Fatalf("expected empty workspace after delete: %+v", workspace)
	}
}
