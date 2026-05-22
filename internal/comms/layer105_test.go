package comms

import (
	"path/filepath"
	"testing"
)

func TestLayer105TelegramBridgePolicyAndCoverage(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "comms.json"), 1000)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	result, err := store.UpsertTelegramBridgePolicy(TelegramBridgePolicyRequest{BridgeID: "tg-main", FloodWaitMode: TelegramFloodWaitModeBlock, SessionIsolationMode: TelegramSessionIsolationPerUser, PeerAllowlist: []string{"@public"}})
	if err != nil {
		t.Fatalf("UpsertTelegramBridgePolicy: %v", err)
	}
	if !result.Allowed || result.Policy.BridgeID != "tg-main" {
		t.Fatalf("policy not accepted: %+v", result)
	}
	report, err := store.BuildCommunicationCoverage()
	if err != nil {
		t.Fatalf("BuildCommunicationCoverage: %v", err)
	}
	if report.Summary["operations"] == 0 || report.Summary["telegram_bridge_policies"] != 1 {
		t.Fatalf("unexpected coverage summary: %+v", report.Summary)
	}
}
