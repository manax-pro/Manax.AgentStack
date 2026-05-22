package cryptoops

import (
	"strings"
	"testing"
	"time"
)

func TestLayer99CostBasisFIFORealizedAndUnrealized(t *testing.T) {
	now := time.Date(2026, 5, 22, 10, 0, 0, 0, time.UTC)
	rows := []ProviderPnLAttributionRecord{
		{ID: "buy-1", Status: ProviderPnLAttributionStatusImported, FillKeySHA256: "fill-buy-1", Provider: "binance", ExchangeAccountID: "acct", TradeTime: now.Add(-3 * time.Hour), Side: ActionBuy, BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "1", AveragePrice: "10000", BaseDelta: "1", QuoteCashDelta: "-10000"},
		{ID: "buy-2", Status: ProviderPnLAttributionStatusImported, FillKeySHA256: "fill-buy-2", Provider: "binance", ExchangeAccountID: "acct", TradeTime: now.Add(-2 * time.Hour), Side: ActionBuy, BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "1", AveragePrice: "12000", BaseDelta: "1", QuoteCashDelta: "-12000"},
		{ID: "sell-1", Status: ProviderPnLAttributionStatusImported, FillKeySHA256: "fill-sell-1", Provider: "binance", ExchangeAccountID: "acct", TradeTime: now.Add(-1 * time.Hour), Side: ActionSell, BaseAsset: "BTC", QuoteAsset: "USDT", FilledAmount: "1.5", AveragePrice: "15000", BaseDelta: "-1.5", QuoteCashDelta: "22500"},
	}
	report := BuildProviderPnLCostBasisReport(rows, ProviderPnLCostBasisRequest{Provider: "binance", ExchangeAccountID: "acct", BaseAsset: "BTC", QuoteAsset: "USDT", Mode: CostBasisModeFIFO, IncludeOpenLots: true, MarkPrices: map[string]string{"BTC": "16000"}}, now)
	if len(report.AssetReports) != 1 {
		t.Fatalf("expected one asset report, got %d", len(report.AssetReports))
	}
	asset := report.AssetReports[0]
	if asset.RealizedPnL != "6500.0000000000" {
		t.Fatalf("unexpected realized PnL: %s", asset.RealizedPnL)
	}
	if asset.RemainingQuantity != "0.5000000000" || asset.CostBasis != "6000.0000000000" {
		t.Fatalf("unexpected remaining lot state: qty=%s cost=%s", asset.RemainingQuantity, asset.CostBasis)
	}
	if asset.UnrealizedPnL != "2000.0000000000" || report.TotalUnrealizedPnL != "2000.0000000000" {
		t.Fatalf("unexpected unrealized PnL: asset=%s total=%s", asset.UnrealizedPnL, report.TotalUnrealizedPnL)
	}
	if len(asset.OpenLots) != 1 || len(asset.Dispositions) != 1 || len(asset.Dispositions[0].Lots) != 2 {
		t.Fatalf("expected one open lot and a two-lot FIFO disposition: %+v", asset)
	}
}

func TestLayer99ProviderOperationalReadinessRestrictsGarantex(t *testing.T) {
	now := time.Date(2026, 5, 22, 10, 0, 0, 0, time.UTC)
	workspace := Workspace{ExchangeAccounts: []ExchangeAccount{{ID: "g1", Provider: "garantex", Status: "active", TermsAccepted: true, APIKeyReference: "env:GARANTEX_KEY", SecretReference: "env:GARANTEX_SECRET", Permissions: []string{"exchange.trade"}}}}
	report := BuildProviderOperationalReadinessReport(workspace, ProviderOperationalReadinessRequest{Provider: "garantex", EndpointMode: LiveExchangeEndpointSandbox}, now)
	if len(report.Rows) != 1 {
		t.Fatalf("expected one readiness row, got %d", len(report.Rows))
	}
	row := report.Rows[0]
	if row.PolicyStatus != ProviderLivePolicyStatusRestricted || row.DirectLiveClient || row.LifecycleClient || row.SandboxSupported {
		t.Fatalf("garantex should be policy-restricted: %+v", row)
	}
	joined := strings.Join(row.MissingControls, ",")
	if !strings.Contains(joined, "provider_policy_clearance") || !strings.Contains(joined, "direct_live_client") {
		t.Fatalf("missing policy controls: %+v", row.MissingControls)
	}
}

func TestLayer99LiveProviderImplementedBlocksRestrictedProvider(t *testing.T) {
	if liveProviderImplemented("garantex") {
		t.Fatalf("garantex direct live client must be disabled by local provider policy")
	}
	if liveProviderSandboxSupported("garantex") {
		t.Fatalf("garantex sandbox must be disabled by local provider policy")
	}
	if liveProviderReconciliationImplemented("garantex", LiveExchangeReconciliationActionCancel) {
		t.Fatalf("garantex lifecycle client must be disabled by local provider policy")
	}
}
