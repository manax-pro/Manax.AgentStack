package cryptoops

import (
	"testing"
	"time"
)

// TestLayer112ProviderFixturePackReportBlocksMissingEvidence verifies that provider fixture packs expose disabled-state reasons before live dispatch.
func TestLayer112ProviderFixturePackReportBlocksMissingEvidence(t *testing.T) {
	report := BuildProviderFixturePackReport(Workspace{}, time.Unix(1700000000, 0).UTC())
	if len(report.Rows) == 0 {
		t.Fatal("expected provider fixture pack rows")
	}
	if report.Summary[EvidenceStatusBlock] == 0 {
		t.Fatalf("expected missing fixtures to block at least one provider row: %#v", report.Summary)
	}
	for _, row := range report.Rows {
		if row.Provider == LiveDirectProviderBinance && row.OperationKind == LiveOperationExchangeOrder {
			if row.Status != EvidenceStatusBlock || row.DisabledReason == "" {
				t.Fatalf("expected Binance exchange fixture row to be blocked with a disabled reason: %#v", row)
			}
			return
		}
	}
	t.Fatal("expected Binance exchange-order fixture row")
}

// TestLayer112StrategyEvidenceDrilldownKeepsPumpRiskObservationOnly verifies that pump-risk strategy rows are never exposed as live-apply-ready.
func TestLayer112StrategyEvidenceDrilldownKeepsPumpRiskObservationOnly(t *testing.T) {
	report := BuildStrategyEvidenceDrilldownReport(Workspace{}, time.Unix(1700000000, 0).UTC())
	if len(report.Rows) == 0 {
		t.Fatal("expected built-in strategy drill-down rows")
	}
	for _, row := range report.Rows {
		if row.Kind == StrategyKindRiskWatch {
			if row.ApplyStatus != EvidenceStatusBlock {
				t.Fatalf("pump-risk row must remain blocked for Apply: %#v", row)
			}
			if row.ApplyDisabledReason == "" {
				t.Fatalf("pump-risk row must explain why Apply is blocked: %#v", row)
			}
			return
		}
	}
	t.Fatal("expected built-in pump-risk strategy row")
}

// TestLayer112DisabledStateReasonsExposeSensitiveControls verifies that all high-impact UI controls receive deterministic state rows.
func TestLayer112DisabledStateReasonsExposeSensitiveControls(t *testing.T) {
	report := BuildDisabledStateReasonReport(Workspace{}, time.Unix(1700000000, 0).UTC())
	want := map[string]bool{"apply_strategy": false, "place_order": false, "withdraw": false, "stake": false, "sign_contract": false, "payment_checkout": false, "remittance": false, "webhook_accept": false}
	for _, row := range report.Rows {
		if _, ok := want[row.ControlID]; ok {
			want[row.ControlID] = true
			if row.Reason == "" {
				t.Fatalf("control %s lacks disabled-state reason", row.ControlID)
			}
		}
	}
	for control, seen := range want {
		if !seen {
			t.Fatalf("missing disabled-state row for %s", control)
		}
	}
}
