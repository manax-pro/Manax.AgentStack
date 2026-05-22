package cryptoops

import (
	"strings"
	"testing"
	"time"
)

// TestLayer100FinancialOperationRejectsUnscopedPersistence verifies that payment ledger writes keep explicit scope and confirmation gates.
func TestLayer100FinancialOperationRejectsUnscopedPersistence(t *testing.T) {
	store, err := NewStore(t.TempDir()+"/crypto.json", 10, 20)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	result, err := store.RecordFinancialOperation(FinancialOperationRequest{OperationType: FinancialOperationPurchase, Provider: "stripe", MerchantCategory: "tickets", Amount: "25", Currency: "EUR", DryRun: false})
	if err != nil {
		t.Fatalf("RecordFinancialOperation returned unexpected error: %v", err)
	}
	if result.Allowed || !hasBlocker(result.Findings) || result.Record.Status != FinancialOperationStatusRejected {
		t.Fatalf("expected blocked rejected operation: %#v", result)
	}
}

// TestLayer100FinancialLedgerPersistsAndExports verifies pagination and spreadsheet exports for no-secret financial rows.
func TestLayer100FinancialLedgerPersistsAndExports(t *testing.T) {
	store, err := NewStore(t.TempDir()+"/crypto.json", 10, 20)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	result, err := store.RecordFinancialOperation(FinancialOperationRequest{OperationType: FinancialOperationRecurring, Provider: "paypal", MerchantCategory: "subscription", Counterparty: "example SaaS", Amount: "12.50", Currency: "USD", Recurrence: "monthly", UserCommand: "pay this monthly invoice", GrantedScopes: []string{"payment.record", "payment.recurring"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase})
	if err != nil {
		t.Fatalf("RecordFinancialOperation failed: %v", err)
	}
	if !result.Allowed || result.Record.ID == "" {
		t.Fatalf("expected persisted financial row: %#v", result)
	}
	report, err := store.BuildFinancialLedgerReport(FinancialLedgerRequest{Provider: "paypal", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatalf("BuildFinancialLedgerReport failed: %v", err)
	}
	if report.TotalRows != 1 || report.Rows[0].UserCommandDigestSHA256 == "" {
		t.Fatalf("unexpected ledger report: %#v", report)
	}
	csvData, err := ExportFinancialLedgerCSV(report)
	if err != nil {
		t.Fatalf("ExportFinancialLedgerCSV failed: %v", err)
	}
	if !strings.Contains(string(csvData), "paypal") || !strings.Contains(string(ExportFinancialLedgerExcelXML(report)), "FinancialLedger") {
		t.Fatalf("exports did not include expected content")
	}
}

// TestLayer100ProviderFixtureContracts verifies exchange-specific fill-normalization fixture gates.
func TestLayer100ProviderFixtureContracts(t *testing.T) {
	report := ValidateProviderFillNormalizationFixtures([]ProviderFillNormalizationFixture{{Name: "binance-partial-fee", Provider: "binance", RequirePartialFill: true, RequireFeeInQuote: true, RequireMakerTaker: true, Snapshot: ProviderAccountSnapshot{Provider: "binance", Fills: []ProviderAccountFill{{ExternalReference: "partial-maker", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", FeeAsset: "USDT", FeeAmount: "0.10"}}}}}, time.Unix(1700000000, 0).UTC())
	if !report.Passed || report.Summary["passed"] != 1 {
		t.Fatalf("expected fixture to pass: %#v", report)
	}
}

// TestLayer100SandboxProbeDryRunRequiresOptIn verifies sandbox probes do not run without explicit deployment setup.
func TestLayer100SandboxProbeDryRunRequiresOptIn(t *testing.T) {
	t.Setenv(ProviderSandboxProbeEnableEnv, "")
	t.Setenv(ProviderSandboxProbeCommandEnv, "")
	result := RunProviderSandboxProbe(nil, ProviderSandboxProbeRequest{Provider: "kraken", EndpointMode: "sandbox", DryRun: true}, time.Unix(1700000000, 0).UTC())
	if result.Enabled || result.CommandConfigured || !hasBlocker(result.Findings) {
		t.Fatalf("expected blocked dry-run readiness result: %#v", result)
	}
}
