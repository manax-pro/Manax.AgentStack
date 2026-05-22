package manaxui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayer102LiveGovernanceRoutesAndCoverage(t *testing.T) {
	handler := newLayer101TestHandler(t)
	page := httptest.NewRecorder()
	if !handler.ServeHTTP(page, httptest.NewRequest(http.MethodGet, "/manax/live", nil)) {
		t.Fatal("expected live governance page route to be handled")
	}
	for _, want := range []string{"Live adapter, signer, and accounting governance", "/manax/api/live/adapter-contracts", "/manax/api/live/external-handoff", "/manax/api/crypto/opening-balances", "/manax/api/crypto/tax-lot-export"} {
		if !strings.Contains(page.Body.String(), want) {
			t.Fatalf("live governance page missing %q", want)
		}
	}
	report := buildUICoverageReport(time.Unix(1700000000, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/api/live/adapter-contracts", "/manax/api/live/external-handoff", "/manax/api/crypto/opening-balances", "manax-shell-v103", "/manax/live"} {
		if !strings.Contains(serviceWorkerJS, want) && !coverageContains(report, want) {
			t.Fatalf("missing layer102 coverage or shell marker %q", want)
		}
	}
}

func TestLayer102LiveAdapterContractAPI(t *testing.T) {
	handler := newLayer101TestHandler(t)
	payload := map[string]any{"status": "active", "adapter_kind": "payment_provider", "provider": "stripe", "environment": "sandbox", "operation_kinds": []string{"payment_checkout"}, "countries": []string{"US"}, "merchant_categories": []string{"tickets"}, "asset_allowlist": []string{"USD"}, "endpoint_reference": "env:URL", "credential_reference": "vault:token", "webhook_secret_reference": "env:WEBHOOK", "kyc_policy_id": "kyc", "region_policy_id": "region", "sanctions_policy_id": "sanctions", "merchant_category_policy_id": "merchant", "custody_boundary_id": "custody", "fee_model_id": "fee", "liability_model_id": "liability"}
	data, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/manax/api/live/adapter-contracts", bytes.NewReader(data))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler.serveLiveAdapterContractsAPI(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "deployment_adapter_contract") {
		t.Fatalf("missing contract payload: %s", rec.Body.String())
	}
}

func coverageContains(report UICoverageReport, want string) bool {
	for _, item := range report.Items {
		if strings.Contains(item.APIRoute, want) || strings.Contains(item.UISurface, want) || strings.Contains(item.Capability, want) {
			return true
		}
	}
	return false
}
