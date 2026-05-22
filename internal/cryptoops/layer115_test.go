package cryptoops

import (
	"fmt"
	"testing"
	"time"
)

func TestLayer115SchemaRegistryAndTermsPacksPassWithReviewedEvidence(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	rule := providerFixtureSchemaRule(LiveDirectProviderBinance, LiveOperationExchangeOrder)
	canonicalDigest := digestStrings(LiveDirectProviderBinance, LiveOperationExchangeOrder, "spot_rest", "v3", joinStringsForTest(rule.RequiredRequestFields), formatAnyForTest(rule.RequiredRequestAnyOf), formatAnyForTest(rule.RequiredResponseAnyOf))
	workspace := Workspace{
		Version:                  CurrentWorkspaceVersion,
		ProviderRecordedFixtures: []ProviderRecordedFixtureRecord{{ID: "fx_1", Provider: LiveDirectProviderBinance, OperationKind: LiveOperationExchangeOrder, FixtureSetID: "binance_spot_v3", Status: "active", RequestPreview: `{"symbol":"BTCUSDT","side":"BUY","type":"LIMIT","quantity":"0.01","price":"1"}`, ResponsePreview: `{"orderId":123,"status":"NEW"}`}},
		ProviderSchemaPacks:      []ProviderSchemaPackRecord{{ID: "schema_1", Provider: LiveDirectProviderBinance, OperationKind: LiveOperationExchangeOrder, APIFamily: "spot_rest", APIVersion: "v3", FixtureSetID: "binance_spot_v3", CanonicalRuleDigestSHA256: canonicalDigest, Status: "active", ReviewedByReference: "ticket:SCHEMA-1", ReviewSignatureDigestSHA256: digestString("schema-signature"), EffectiveFrom: now.Add(-time.Hour), ExpiresAt: now.Add(90 * 24 * time.Hour)}},
		ProviderTermsRegionPacks: []ProviderTermsRegionPackRecord{{ID: "terms_1", Provider: LiveDirectProviderBinance, OperationKinds: []string{LiveOperationExchangeOrder}, Regions: []string{"EU"}, TermsReference: "terms:binance-eu", RegionPolicyReference: "region:eu", KYCPolicyReference: "kyc:tier1", SanctionsPolicyReference: "sanctions:provider", Status: "active", ReviewedByReference: "ticket:TERMS-1", ReviewSignatureDigestSHA256: digestString("terms-signature"), EffectiveFrom: now.Add(-time.Hour), ExpiresAt: now.Add(90 * 24 * time.Hour)}},
	}

	registry := BuildVersionedProviderSchemaRegistryReport(workspace, now)
	assertFoundStatus(t, registry.Rows, LiveDirectProviderBinance, LiveOperationExchangeOrder, EvidenceStatusPass)
	terms := BuildProviderTermsRegionPackReport(workspace, now)
	assertFoundTermsStatus(t, terms.Rows, LiveDirectProviderBinance, LiveOperationExchangeOrder, EvidenceStatusPass)
}

func TestLayer115ImportGateRequiresSignatureForPromotion(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	pack := BuildEvidencePackReport(Workspace{Version: CurrentWorkspaceVersion}, now, "", "")
	unsigned := BuildEvidencePackImportGateResult(pack, EvidencePackImportGateRequest{Mode: EvidencePackImportModePromote, ContentDigestSHA256: pack.Envelope.ContentDigestSHA256, EvidencePackGeneratedAt: now, SignatureVerification: EvidenceSignatureVerificationRequest{Algorithm: "external-ed25519-detached", ContentDigestSHA256: pack.Envelope.ContentDigestSHA256, SignerReference: "external:ci", ExternalVerificationStatus: EvidenceSignatureVerificationStatusVerified}}, now)
	if unsigned.PromoteAllowed {
		t.Fatalf("unsigned evidence pack should not be promotable")
	}
	review := BuildEvidencePackImportGateResult(pack, EvidencePackImportGateRequest{Mode: EvidencePackImportModeReviewOnly, ContentDigestSHA256: "wrong"}, now)
	if !review.ReviewAllowed || review.PromoteAllowed || review.Status != EvidencePackImportModeReviewOnly {
		t.Fatalf("review-only mode should allow manual review without promotion: %+v", review)
	}
}

func TestLayer115MockReplayTranscriptWarnsOnMissingTransitions(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	workspace := Workspace{Version: CurrentWorkspaceVersion, ProviderRecordedFixtures: []ProviderRecordedFixtureRecord{{ID: "fx_1", Provider: LiveDirectProviderBinance, OperationKind: LiveOperationExchangeOrder, FixtureSetID: "binance_spot_v3", Status: "active"}}}
	report := BuildMockReplayTranscriptReport(workspace, now)
	for _, row := range report.Rows {
		if row.Provider == LiveDirectProviderBinance && row.ScenarioID == "partial_fill" {
			if row.Status != EvidenceStatusWarn || len(row.MissingTransitions) == 0 {
				t.Fatalf("expected partial-fill transcript warning with missing transitions, got %+v", row)
			}
			return
		}
	}
	t.Fatalf("binance partial-fill replay row not found")
}

func assertFoundStatus(t *testing.T, rows []ProviderSchemaRegistryRow, provider string, operation string, status string) {
	t.Helper()
	for _, row := range rows {
		if row.Provider == provider && row.OperationKind == operation {
			if row.Status != status {
				t.Fatalf("unexpected schema registry status for %s/%s: %s findings=%+v", provider, operation, row.Status, row.Findings)
			}
			return
		}
	}
	t.Fatalf("schema registry row not found for %s/%s", provider, operation)
}

func assertFoundTermsStatus(t *testing.T, rows []ProviderTermsRegionPackRow, provider string, operation string, status string) {
	t.Helper()
	for _, row := range rows {
		if row.Provider == provider && row.OperationKind == operation {
			if row.Status != status {
				t.Fatalf("unexpected terms-region status for %s/%s: %s findings=%+v", provider, operation, row.Status, row.Findings)
			}
			return
		}
	}
	t.Fatalf("terms-region row not found for %s/%s", provider, operation)
}

func joinStringsForTest(values []string) string {
	out := ""
	for i, value := range values {
		if i > 0 {
			out += ","
		}
		out += value
	}
	return out
}

func formatAnyForTest(value any) string {
	return "" + fmtSprintForTest(value)
}

func fmtSprintForTest(value any) string {
	return fmt.Sprintf("%v", value)
}
