package cryptoops

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayer97ProviderSnapshotIngestionDeduplicatesFillsAndAppliesPortfolio(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	snapshot := ProviderAccountSnapshot{Provider: "Binance", ExchangeAccountID: "acct-1", ObservedAt: now, Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", Total: "1000"}}, Fills: []ProviderAccountFill{{Symbol: "BTCUSDT", Side: "buy", BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "0.01", AveragePrice: "60000", FeeAmount: "0.6", FillID: "fill-1", TradeTime: now}}}
	first, err := store.IngestProviderAccountSnapshot(ProviderSnapshotIngestionRequest{Snapshot: snapshot, Persist: true, ApplyPortfolioState: true, QuoteAsset: "USDT", Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if !first.Allowed || !first.Persisted || !first.PortfolioApplied || first.NewFills != 1 || first.DuplicateFills != 0 {
		t.Fatalf("unexpected first ingestion: %+v", first)
	}
	second, err := store.IngestProviderAccountSnapshot(ProviderSnapshotIngestionRequest{Snapshot: snapshot, Persist: false, ApplyPortfolioState: false, QuoteAsset: "USDT", Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if second.DuplicateFills != 1 || second.NewFills != 0 {
		t.Fatalf("expected duplicate fill detection, got %+v", second)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.ProviderAccountSnapshots) != 1 || len(workspace.PortfolioStates) != 1 {
		t.Fatalf("snapshot/portfolio persistence mismatch: %+v", workspace.Summary())
	}
}

func TestLayer97ProviderSnapshotPullRequiresOptInAndCommand(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(ProviderSnapshotWorkerEnableEnv, "")
	t.Setenv(ProviderSnapshotCommandEnv, "")
	result, err := store.RunProviderSnapshotPull(context.Background(), ProviderSnapshotPullRequest{Provider: "kraken", DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if result.Allowed || len(result.Findings) == 0 {
		t.Fatalf("expected disabled worker findings, got %+v", result)
	}
}

func TestLayer97ProviderSnapshotPullRunsJSONArgvCommand(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh is not available on this platform")
	}
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(ProviderSnapshotWorkerEnableEnv, ProviderSnapshotWorkerAcceptance)
	t.Setenv(ProviderSnapshotCommandEnv, `["/bin/sh","-c","printf '%s' '{\"provider\":\"kraken\",\"balances\":[{\"asset\":\"USDT\",\"free\":\"10\"}],\"fills\":[{\"symbol\":\"ETHUSDT\",\"side\":\"sell\",\"filled_amount\":\"1\",\"average_price\":\"2000\",\"fill_id\":\"f1\"}]}'"]`)
	result, err := store.RunProviderSnapshotPull(context.Background(), ProviderSnapshotPullRequest{Provider: "kraken", Persist: true, ApplyPortfolioState: true, TimeoutSeconds: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || !result.Submitted || result.Ingestion == nil || !result.Ingestion.Persisted {
		t.Fatalf("unexpected pull result: %+v", result)
	}
	if got := result.Ingestion.Snapshot.Provider; got != "kraken" {
		t.Fatalf("provider was not normalized: %q", got)
	}
	if strings.TrimSpace(result.CommandDigestSHA256) == "" {
		t.Fatalf("expected command digest: %+v", result)
	}
}
