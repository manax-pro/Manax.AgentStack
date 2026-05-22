package cryptoops

import (
	"path/filepath"
	"testing"
	"time"
)

// TestLayer101PortfolioCashFlowsAndReconciliation verifies that external balance movements become explicit reconciliation evidence.
func TestLayer101PortfolioCashFlowsAndReconciliation(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "crypto.json"), 20, 50)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.RecordPortfolioCashFlow(PortfolioCashFlowRequest{FlowType: PortfolioFlowDeposit, Provider: "binance", ExchangeAccountID: "spot", Asset: "USDT", Amount: "100", GrantedScopes: []string{"portfolio.cashflow.record"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Actor: "test"})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || !result.Persisted || result.Record.SignedAmount != "100.00000000" {
		t.Fatalf("unexpected cash-flow result: %+v", result)
	}
	report, err := store.BuildPortfolioLedgerReconciliationReport(PortfolioLedgerReconciliationRequest{Provider: "binance", ExchangeAccountID: "spot", IncludeRows: true})
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary["cash_flows"] != 1 || len(report.Rows) == 0 || report.Rows[0].ExternalCashFlowDelta != "100.00000000" {
		t.Fatalf("unexpected reconciliation report: %+v", report)
	}
}

// TestLayer101WalletSimulationBlocksUnsafeApproval verifies that approval-like contract calls are never silently accepted.
func TestLayer101WalletSimulationBlocksUnsafeApproval(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	workspace := Workspace{Wallets: []WalletConnection{{ID: "w1", Kind: WalletKindWalletConnect, Chain: "ethereum", Address: "0x1111111111111111111111111111111111111111", Status: "active"}}}
	result := BuildWalletTransactionSimulation(workspace, WalletTransactionSimulationRequest{WalletID: "w1", Chain: "ethereum", ContractAddress: "0x2222222222222222222222222222222222222222", Method: "approve", Asset: "USDT", Amount: "10", DryRun: true}, now)
	if result.Allowed || result.RiskScore == 0 {
		t.Fatalf("approval simulation should remain review-bound: %+v", result)
	}
	if !hasBlocker(result.Findings) {
		t.Fatalf("missing blocker for spender-less approval: %+v", result.Findings)
	}
}

// TestLayer101PaymentProviderPlanBlocksHighRiskMerchant verifies restricted merchant categories cannot become generic live payment calls.
func TestLayer101PaymentProviderPlanBlocksHighRiskMerchant(t *testing.T) {
	plan := BuildPaymentProviderExecutionPlan(PaymentProviderExecutionPlanRequest{Provider: "stripe", OperationType: FinancialOperationPurchase, MerchantCategory: "gambling", Amount: "50", Currency: "EUR"}, time.Unix(1700000000, 0).UTC())
	if plan.ReadyForAdapterHandoff {
		t.Fatalf("high-risk merchant category must not be adapter-ready: %+v", plan)
	}
	if !hasBlocker(plan.Findings) {
		t.Fatalf("expected blocking finding: %+v", plan.Findings)
	}
}

// TestLayer101FinancialOperationDrilldownLinksCashFlows verifies that finance drill-down joins operation rows to portfolio cash-flow evidence.
func TestLayer101FinancialOperationDrilldownLinksCashFlows(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	op := FinancialOperationRecord{ID: "fin1", OperationType: FinancialOperationCryptoStake, Provider: "binance", Asset: "ETH", Amount: "1", Currency: "ETH", Status: FinancialOperationStatusRecorded}
	flow := PortfolioCashFlowRecord{ID: "pcf1", Status: PortfolioCashFlowStatusImported, FlowType: PortfolioFlowStakingReward, Provider: "binance", Asset: "ETH", Amount: "0.1", SignedAmount: "0.10000000", RelatedFinancialOperationID: "fin1"}
	report := BuildFinancialOperationDrilldown(Workspace{FinancialOperations: []FinancialOperationRecord{op}, PortfolioCashFlows: []PortfolioCashFlowRecord{flow}}, "fin1", now)
	if report.Operation == nil || len(report.CashFlows) != 1 {
		t.Fatalf("expected linked cash flow in drilldown: %+v", report)
	}
}
