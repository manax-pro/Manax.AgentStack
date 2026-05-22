package comms

import (
	"context"
	"path/filepath"
	"testing"
)

func TestLayer106TelegramSidecarReadinessAndDispatch(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "comms.json"), 1000)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	policy, err := store.UpsertTelegramBridgePolicy(TelegramBridgePolicyRequest{BridgeID: "tg-main", FloodWaitMode: TelegramFloodWaitModeBlock, SessionIsolationMode: TelegramSessionIsolationPerUser, PeerAllowlist: []string{"@public"}})
	if err != nil {
		t.Fatalf("UpsertTelegramBridgePolicy: %v", err)
	}
	result, err := store.ExecuteTelegramSidecar(context.Background(), TelegramSidecarExecutionRequest{PolicyID: policy.Policy.ID, Operation: OperationTelegramSearchPublic, Query: "crypto market structure", GrantedScopes: []string{"comms.telegram_search_public"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: true}, nil)
	if err != nil {
		t.Fatalf("ExecuteTelegramSidecar: %v", err)
	}
	if !result.Allowed || result.Record.RequestDigestSHA256 == "" {
		t.Fatalf("sidecar dry-run was not allowed: %+v", result)
	}
	report, err := store.BuildTelegramSidecarReadiness()
	if err != nil {
		t.Fatalf("BuildTelegramSidecarReadiness: %v", err)
	}
	if report.ActivePolicies != 1 || report.RecentExecutions != 1 {
		t.Fatalf("unexpected readiness report: %+v", report)
	}
}
