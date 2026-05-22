package cryptoops

import (
	"path/filepath"
	"testing"
)

func TestLayer98ProviderPnLAttributionPersistsOnlyUniqueFills(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	snapshot := ProviderAccountSnapshot{Provider: "kraken", ExchangeAccountID: "ex1", ObservedAt: timeNowForTest(), Balances: []PortfolioBalance{{Asset: "USDT", Free: "400", Total: "400"}}, Fills: []ProviderAccountFill{{TradeTime: timeNowForTest(), Symbol: "BTCUSDT", Side: "buy", BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "0.01", AveragePrice: "60000", FeeAmount: "0.6", FeeAsset: "USDT", FillID: "fill-1"}}}
	if _, err := store.IngestProviderAccountSnapshot(ProviderSnapshotIngestionRequest{Snapshot: snapshot, Persist: true, Actor: "test"}); err != nil {
		t.Fatalf("IngestProviderAccountSnapshot failed: %v", err)
	}
	preview, err := store.BuildProviderPnLAttributionLedger(ProviderPnLAttributionRequest{Provider: "kraken"})
	if err != nil {
		t.Fatalf("BuildProviderPnLAttributionLedger preview failed: %v", err)
	}
	if !preview.Allowed || preview.NewRows != 1 || preview.DuplicateRows != 0 || len(preview.AssetSummary) == 0 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	persisted, err := store.BuildProviderPnLAttributionLedger(ProviderPnLAttributionRequest{Provider: "kraken", Persist: true})
	if err != nil {
		t.Fatalf("BuildProviderPnLAttributionLedger persist failed: %v", err)
	}
	if !persisted.Persisted || persisted.NewRows != 1 {
		t.Fatalf("expected one persisted new row: %+v", persisted)
	}
	again, err := store.BuildProviderPnLAttributionLedger(ProviderPnLAttributionRequest{Provider: "kraken", Persist: true})
	if err != nil {
		t.Fatalf("BuildProviderPnLAttributionLedger second pass failed: %v", err)
	}
	if again.NewRows != 0 || again.DuplicateRows != 1 {
		t.Fatalf("expected duplicate-only second pass: %+v", again)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if workspace.Version != CurrentWorkspaceVersion || len(workspace.ProviderPnLAttributions) != 1 {
		t.Fatalf("unexpected workspace state: version=%d rows=%d", workspace.Version, len(workspace.ProviderPnLAttributions))
	}
}

func TestLayer98ProviderSnapshotFixtureValidationRequiresFeesAndTimestamps(t *testing.T) {
	report := ValidateProviderSnapshotFixtures([]ProviderSnapshotFixture{{Name: "bad", ExpectedProvider: "kraken", ExpectedFillCount: 1, RequireFees: true, RequireTimestamps: true, Snapshot: ProviderAccountSnapshot{Provider: "kraken", Fills: []ProviderAccountFill{{Symbol: "BTCUSDT", Side: "buy", BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "0.01", AveragePrice: "60000", FillID: "fill-1"}}}}}, timeNowForTest())
	if report.Passed {
		t.Fatalf("expected fixture report to fail: %+v", report)
	}
	if !hasFindingCode(report.Findings, "fee_missing") || !hasFindingCode(report.Findings, "trade_time_missing") {
		t.Fatalf("expected fee and timestamp blockers: %+v", report.Findings)
	}
}

func hasFindingCode(findings []PolicyFinding, code string) bool {
	for _, finding := range findings {
		if finding.Code == code {
			return true
		}
	}
	return false
}
