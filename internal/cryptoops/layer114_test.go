package cryptoops

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestProviderFixtureSchemaLintPassesBinanceFixture verifies provider-specific request and response fields are accepted when fixture evidence is complete.
func TestProviderFixtureSchemaLintPassesBinanceFixture(t *testing.T) {
	workspace := Workspace{ProviderRecordedFixtures: []ProviderRecordedFixtureRecord{{ID: "fx1", Provider: "binance", OperationKind: LiveOperationExchangeOrder, FixtureSetID: "set1", Status: "active", RequestPreview: `{"symbol":"BTCUSDT","side":"BUY","type":"MARKET","quantity":"0.01"}`, ResponsePreview: `{"orderId":123,"status":"FILLED"}`}}}
	report := BuildProviderFixtureSchemaLintReport(workspace, time.Unix(123, 0).UTC())
	found := false
	for _, row := range report.Rows {
		if row.Provider == "binance" && row.FixtureID == "fx1" {
			found = true
			if row.Status != EvidenceStatusPass {
				t.Fatalf("expected pass, got %+v", row)
			}
		}
	}
	if !found {
		t.Fatalf("expected binance fixture row in report: %+v", report.Summary)
	}
}

// TestProviderFixtureSchemaLintBlocksMissingFixture verifies exchange providers without recorded fixtures remain blocked by the linter.
func TestProviderFixtureSchemaLintBlocksMissingFixture(t *testing.T) {
	report := BuildProviderFixtureSchemaLintReport(Workspace{}, time.Unix(123, 0).UTC())
	if report.Summary[EvidenceStatusBlock] == 0 {
		t.Fatalf("expected missing exchange fixtures to produce blockers: %+v", report.Summary)
	}
}

// TestEvidenceSignatureVerificationResultAcceptsExternalVerdict verifies no-secret signature metadata can pass after a matching external verifier verdict.
func TestEvidenceSignatureVerificationResultAcceptsExternalVerdict(t *testing.T) {
	pack := BuildEvidencePackReport(Workspace{DeploymentAdapterContracts: []DeploymentAdapterContract{{ID: "contract1", Provider: "binance", OperationKinds: []string{LiveOperationExchangeOrder}, Status: "active"}}}, time.Unix(123, 0).UTC(), "", "")
	result := BuildEvidenceSignatureVerificationResult(pack, EvidenceSignatureVerificationRequest{Algorithm: "external-ed25519-detached", ContentDigestSHA256: pack.Envelope.ContentDigestSHA256, SignatureDigestSHA256: strings.Repeat("a", 64), SignerReference: "external:ci-signer", ExternalVerificationStatus: EvidenceSignatureVerificationStatusVerified}, time.Unix(123, 0).UTC())
	if !result.Allowed || result.Status != EvidenceSignatureVerificationStatusVerified {
		t.Fatalf("expected verified signature result, got %+v", result)
	}
}

// TestProviderScenarioMockHandlerReturnsAcceptedScenario verifies provider mock scenarios are deterministic and no-live.
func TestProviderScenarioMockHandlerReturnsAcceptedScenario(t *testing.T) {
	server := httptest.NewServer(NewProviderScenarioMockHandler("binance"))
	defer server.Close()
	response, err := http.Post(server.URL+"/mock/binance/exchange_order/scenarios/partial_fill", "application/json", strings.NewReader(`{"symbol":"BTCUSDT"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("expected accepted mock scenario status, got %d", response.StatusCode)
	}
}
