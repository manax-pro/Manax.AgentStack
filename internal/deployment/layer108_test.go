package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// TestBuildReadinessReportCoversRequiredLiveOperationClasses verifies that the deployment audit explicitly reports every high-impact live operation family.
func TestBuildReadinessReportCoversRequiredLiveOperationClasses(t *testing.T) {
	workspace := cryptoops.Workspace{DeploymentAdapterContracts: []cryptoops.DeploymentAdapterContract{{ID: "contract_exchange", Provider: "binance", Status: "active", OperationKinds: []string{cryptoops.LiveOperationExchangeOrder}}}, ProviderRecordedFixtures: []cryptoops.ProviderRecordedFixtureRecord{{Provider: "binance", OperationKind: cryptoops.LiveOperationExchangeOrder}}}
	report := BuildReadinessReport(workspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{UploadRoot: t.TempDir()}, time.Unix(123, 0).UTC())
	seen := map[string]bool{}
	for _, row := range report.LiveOperationCoverage {
		seen[row.Operation] = true
	}
	for _, want := range []string{cryptoops.LiveOperationPaymentCheckout, cryptoops.LiveOperationRemittance, cryptoops.LiveOperationExchangeOrder, cryptoops.LiveOperationWithdrawal, cryptoops.LiveOperationStakingTransaction, cryptoops.LiveOperationSmartContractCall} {
		if !seen[want] {
			t.Fatalf("missing live operation coverage for %s", want)
		}
	}
	if report.Summary[StatusReady]+report.Summary[StatusPartial]+report.Summary[StatusMissing]+report.Summary[StatusBlocked] != len(report.Items) {
		t.Fatalf("summary does not match item count: %+v items=%d", report.Summary, len(report.Items))
	}
}

// TestExportEnvChecklistCSVRedactsValues verifies that the environment export lists names and configured flags without leaking values.
func TestExportEnvChecklistCSVRedactsValues(t *testing.T) {
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_should_not_appear")
	report := BuildReadinessReport(cryptoops.Workspace{}, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{UploadRoot: t.TempDir()}, time.Unix(123, 0).UTC())
	csvText, err := ExportEnvChecklistCSV(report)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(csvText, "STRIPE_SECRET_KEY") {
		t.Fatalf("expected env name in checklist: %s", csvText)
	}
	if strings.Contains(csvText, "sk_test_should_not_appear") {
		t.Fatalf("secret value leaked into checklist: %s", csvText)
	}
}
