package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer89OpenOrderCountUsesNewestReconciliationState verifies that the auto-trading gate reads the newest lifecycle state per execution.
func TestLayer89OpenOrderCountUsesNewestReconciliationState(t *testing.T) {
	now := time.Now().UTC()
	workspace := Workspace{
		LiveExchangeOrderExecutions: []LiveExchangeOrderExecutionRecord{{
			ID:                "exec_1",
			CreatedAt:         now.Add(-10 * time.Minute),
			Status:            LiveExchangeExecutionStatusSubmitted,
			ExchangeAccountID: accountFixtureID,
			Provider:          "binance",
			EndpointMode:      LiveExchangeEndpointSandbox,
		}},
		LiveExchangeOrderReconciliations: []LiveExchangeOrderReconciliationRecord{{
			ID:                "newest_cancel",
			CreatedAt:         now,
			ExecutionID:       "exec_1",
			ExchangeAccountID: accountFixtureID,
			StatusSnapshot:    LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateCanceled},
		}, {
			ID:                "older_open",
			CreatedAt:         now.Add(-5 * time.Minute),
			ExecutionID:       "exec_1",
			ExchangeAccountID: accountFixtureID,
			StatusSnapshot:    LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateOpen},
		}},
	}
	counts := countOpenSubmittedOrders(workspace, accountFixtureID, now, 60)
	if counts.open != 0 || counts.stale != 0 || counts.unreconciled != 0 {
		t.Fatalf("expected newest canceled reconciliation to close the execution, got %+v", counts)
	}
}

// TestLayer89MaxOpenOrdersBlocksAtConfiguredCap verifies that the scheduler does not accept a new exchange pass when the open-order cap is already full.
func TestLayer89MaxOpenOrdersBlocksAtConfiguredCap(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 10, 20)
	if err != nil {
		t.Fatal(err)
	}
	account, app := seedLayer87StrategyApplication(t, store, "Layer89 open cap")
	now := time.Now().UTC()
	if err := store.persistLiveExecutionRecord(LiveExchangeOrderExecutionRecord{
		ID:                  "exec_open_cap",
		CreatedAt:           now.Add(-10 * time.Second),
		UpdatedAt:           now.Add(-10 * time.Second),
		Status:              LiveExchangeExecutionStatusSubmitted,
		ExchangeAccountID:   account.ID,
		Provider:            "binance",
		EndpointMode:        LiveExchangeEndpointSandbox,
		Symbol:              "BTCUSDT",
		Side:                "buy",
		OrderType:           "limit",
		Amount:              "0.01",
		PayloadDigestSHA256: "digest",
	}, "provider-order-1"); err != nil {
		t.Fatal(err)
	}
	result, err := store.RunAutoTradingKernel(nil, AutoTradingKernelRequest{
		StrategyApplicationID: app.ID,
		ExchangeAccountID:     account.ID,
		Mode:                  AutoTradingModeManual,
		EndpointMode:          LiveExchangeEndpointSandbox,
		IdempotencyKey:        "layer89-open-cap",
		QuoteAsset:            "USDT",
		OrderType:             "limit",
		MaxOpenOrders:         1,
		MarkPrices:            map[string]string{"BTC": "65000", "BTCUSDT": "65000"},
		PortfolioState:        PortfolioState{EquityBaseline: "1000", EquityMark: "1000", Balances: []PortfolioBalance{{Asset: "USDT", Free: "1000", UpdatedAt: now}}},
		PrecisionFilters:      []ExchangePrecisionFilter{{Provider: "binance", Symbol: "BTCUSDT", PriceDecimals: 2, QuantityDecimals: 6, MinQuantity: "0.0001", MinNotional: "5", Status: "active"}},
		FeeModels:             []ExchangeFeeModel{{Provider: "binance", Symbol: "BTCUSDT", TakerFeeBps: 10, Status: "active"}},
		GrantedScopes:         []string{"strategy.autotrade", "risk.manage", "exchange.trade"},
		TermsAccepted:         true,
		Confirmed:             true,
		ConfirmationPhrase:    ConfirmationPhrase,
	}, nil)
	if err != nil {
		t.Fatalf("RunAutoTradingKernel should return a policy report: %v", err)
	}
	if result.Allowed || !hasPolicyFinding(result.Findings, "max_open_orders_exceeded") {
		t.Fatalf("expected max-open-orders blocker at the configured cap: %+v", result)
	}
}

const accountFixtureID = "ex1"
