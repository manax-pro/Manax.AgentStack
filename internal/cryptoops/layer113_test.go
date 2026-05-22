package cryptoops

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestRedactedFixtureUploadRejectsSecretPreviews verifies that the upload wizard redacts obvious credentials before returning a fixture preview.
func TestRedactedFixtureUploadRejectsSecretPreviews(t *testing.T) {
	result := BuildRedactedFixtureUploadResult(RedactedFixtureUploadRequest{Provider: "binance", OperationKind: LiveOperationExchangeOrder, RequestPayload: `{"api_key":"abc","authorization":"Bearer tokenvalue","symbol":"BTCUSDT"}`, ResponsePayload: `{"order_id":"123"}`, Headers: map[string]string{"Authorization": "Bearer secret"}}, time.Unix(123, 0).UTC())
	if !result.Allowed {
		t.Fatalf("expected upload preview to be allowed, findings=%v", result.Findings)
	}
	joined := result.Fixture.RequestPreview + result.Fixture.ResponsePreview
	if strings.Contains(joined, "tokenvalue") || strings.Contains(joined, "Bearer secret") {
		t.Fatalf("secret-bearing fixture preview was not redacted: %s", joined)
	}
	if result.Redaction.RequestDigestSHA256 == "" || result.Redaction.HeaderDigestSHA256 == "" {
		t.Fatalf("expected request and header digests: %+v", result.Redaction)
	}
}

// TestProviderMockServerHandlerReturnsAcceptedMock verifies that local mock routes never perform live provider dispatch.
func TestProviderMockServerHandlerReturnsAcceptedMock(t *testing.T) {
	profile := ProviderMockServerProfile{Provider: "binance", OperationKinds: []string{LiveOperationExchangeOrder}, FixtureSetIDs: []string{"fx1"}}
	server := httptest.NewServer(NewProviderMockServerHandler(profile))
	defer server.Close()
	response, err := http.Post(server.URL+"/mock/binance/exchange_order", "application/json", strings.NewReader(`{"symbol":"BTCUSDT"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("expected accepted mock status, got %d", response.StatusCode)
	}
}

// TestEvidencePackHashChainVerifies verifies that layer113 evidence packs are locally hash-chain verifiable.
func TestEvidencePackHashChainVerifies(t *testing.T) {
	workspace := Workspace{DeploymentAdapterContracts: []DeploymentAdapterContract{{ID: "contract1", Provider: "binance", OperationKinds: []string{LiveOperationExchangeOrder}, Status: "active"}}}
	report := BuildEvidencePackReport(workspace, time.Unix(123, 0).UTC(), "", "")
	if !report.Verification.ValidHashChain {
		t.Fatalf("expected valid hash chain: %+v", report.Verification)
	}
	if report.Envelope.ContentDigestSHA256 == "" || !report.Envelope.RequiredForImport {
		t.Fatalf("expected content digest and required signature envelope: %+v", report.Envelope)
	}
}

// TestExchangeExecutionRegistryFindsMissingFixture verifies that metadata without fixture support remains guarded.
func TestExchangeExecutionRegistryFindsMissingFixture(t *testing.T) {
	workspace := Workspace{SymbolMetadata: []SymbolMetadataRecord{{Provider: "binance", Symbol: "BTCUSDT", BaseAsset: "BTC", QuoteAsset: "USDT", PriceDecimals: 2, QuantityDecimals: 6, MinNotional: "10", MakerFeeBps: 10, TakerFeeBps: 10, Status: "active"}}}
	report := BuildExchangeExecutionRegistryReport(workspace, time.Unix(123, 0).UTC())
	if len(report.Rows) != 1 {
		t.Fatalf("expected one registry row, got %d", len(report.Rows))
	}
	if report.Rows[0].Status != EvidenceStatusWarn {
		t.Fatalf("expected missing fixture warning, got %+v", report.Rows[0])
	}
}
