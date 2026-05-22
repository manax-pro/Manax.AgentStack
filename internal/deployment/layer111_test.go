package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// TestLayer111ActivationReportBlocksEmptyLiveExecution verifies that code-surface coverage is not confused with live authorization.
func TestLayer111ActivationReportBlocksEmptyLiveExecution(t *testing.T) {
	t.Setenv("MANAX_LIVE_DIRECT_EXECUTION", "")
	now := time.Date(2026, 5, 22, 13, 0, 0, 0, time.UTC)
	report := BuildReadinessReport(cryptoops.Workspace{}, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	activation := BuildOperatorActivationReport(report, cryptoops.Workspace{}, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	if activation.Layer != "layer111_operator_activation_gates" {
		t.Fatalf("unexpected activation layer: %s", activation.Layer)
	}
	if activation.Summary["operation_block"] != 6 || activation.Summary["operation_external_dispatch_allowed"] != 0 {
		t.Fatalf("empty deployment should block all live operations: %#v", activation.Summary)
	}
	serialized := ExportOperatorActivationReportMarkdown(activation)
	for _, want := range []string{"Manax operator activation gates", "payment_checkout", "smart_contract_call", "Prohibited shortcuts", "MANAX_LIVE_DIRECT_EXECUTION must equal enabled"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("activation Markdown missing %q:\n%s", want, serialized)
		}
	}
}

// TestLayer111ActivationReportAllowsFullyEvidencedExchangeOperation verifies the positive path for a single exchange order family without enabling unrelated operations.
func TestLayer111ActivationReportAllowsFullyEvidencedExchangeOperation(t *testing.T) {
	t.Setenv("MANAX_LIVE_DIRECT_EXECUTION", "enabled")
	now := time.Date(2026, 5, 22, 13, 15, 0, 0, time.UTC)
	workspace := cryptoops.Workspace{
		DeploymentAdapterContracts: []cryptoops.DeploymentAdapterContract{{
			ID:                       "contract-binance-trade",
			Status:                   "active",
			AdapterKind:              cryptoops.AdapterKindExchange,
			Provider:                 cryptoops.LiveDirectProviderBinance,
			Environment:              "sandbox",
			OperationKinds:           []string{cryptoops.LiveOperationExchangeOrder},
			Countries:                []string{"US"},
			AssetAllowlist:           []string{"BTC", "USDT"},
			EndpointReference:        "env:BINANCE_URL",
			CredentialReference:      "env:BINANCE_TOKEN",
			WebhookSecretReference:   "env:BINANCE_WEBHOOK",
			KYCPolicyID:              "kyc-reviewed",
			RegionPolicyID:           "region-reviewed",
			SanctionsPolicyID:        "sanctions-reviewed",
			MerchantCategoryPolicyID: "merchant-reviewed",
			CustodyBoundaryID:        "exchange-custodied-reviewed",
			FeeModelID:               "fee-reviewed",
			WithdrawalPolicyID:       "withdrawal-reviewed",
			ExternalSignerID:         "provider-managed",
			LiabilityModelID:         "liability-reviewed",
			RecordedFixtureSetID:     "fixture-binance-v1",
			LiveSandboxProbeID:       "sandbox-probe-binance-v1",
		}},
		ProviderRecordedFixtures: []cryptoops.ProviderRecordedFixtureRecord{{ID: "fixture-binance-order", Provider: cryptoops.LiveDirectProviderBinance, OperationKind: cryptoops.LiveOperationExchangeOrder, FixtureSetID: "fixture-binance-v1", Status: "active"}},
		SymbolMetadata:           []cryptoops.SymbolMetadataRecord{{ID: "symbol-btcusdt", Provider: cryptoops.LiveDirectProviderBinance, Symbol: "BTCUSDT", Status: "active"}},
		ProviderAccountSnapshots: []cryptoops.ProviderAccountSnapshot{{ID: "snapshot-binance-1", Provider: cryptoops.LiveDirectProviderBinance, Status: "active"}},
	}
	report := BuildReadinessReport(workspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	activation := BuildOperatorActivationReport(report, workspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	var exchange LiveOperationActivationReview
	for _, operation := range activation.LiveOperations {
		if operation.Operation == cryptoops.LiveOperationExchangeOrder {
			exchange = operation
			break
		}
	}
	if exchange.Operation == "" {
		t.Fatal("exchange order activation row was not generated")
	}
	if !exchange.ExternalDispatchAllowed || exchange.Status != ActivationGateStatusPass {
		t.Fatalf("expected exchange order activation to pass: %#v", exchange)
	}
	if activation.Summary["operation_external_dispatch_allowed"] != 1 {
		t.Fatalf("only the evidenced exchange operation should be allowed: %#v", activation.Summary)
	}
}
