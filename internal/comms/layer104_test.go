package comms

import (
	"context"
	"path/filepath"
	"testing"
)

func TestLayer104GatewayManifestCoversEmailAndTelegram(t *testing.T) {
	manifests := GatewayManifests()
	need := map[string]bool{OperationEmailSend: false, OperationEmailReceive: false, OperationTelegramSend: false, OperationTelegramSearchPublic: false, OperationTelegramJoinPublic: false, OperationTelegramReadPublic: false}
	for _, manifest := range manifests {
		for _, operation := range manifest.Operations {
			if _, ok := need[operation]; ok {
				need[operation] = true
			}
		}
	}
	for operation, found := range need {
		if !found {
			t.Fatalf("missing communication operation in manifest: %s", operation)
		}
	}
}

func TestLayer104DryRunEmailDispatchIsArchivedWithoutSecrets(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "comms.json"), 20)
	if err != nil {
		t.Fatal(err)
	}
	result, err := store.Dispatch(context.Background(), DispatchRequest{Channel: ChannelEmail, Operation: OperationEmailSend, To: "operator@example.com", Subject: "Status", Body: "No secrets here.", UserCommand: "send a status update", DryRun: true, Actor: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Allowed || result.Submitted {
		t.Fatalf("unexpected dry-run result: allowed=%v submitted=%v findings=%v", result.Allowed, result.Submitted, result.Findings)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(workspace.Messages) != 1 || len(workspace.Dispatches) != 1 {
		t.Fatalf("expected archived message and dispatch, got messages=%d dispatches=%d", len(workspace.Messages), len(workspace.Dispatches))
	}
	if workspace.Messages[0].BodyDigestSHA256 == "" || workspace.Messages[0].UserCommandDigestSHA256 == "" {
		t.Fatalf("expected message digests to be populated: %+v", workspace.Messages[0])
	}
}

func TestLayer104TelegramJoinRequiresScopeAndRecordsSubscriptionInDryRun(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "comms.json"), 20)
	if err != nil {
		t.Fatal(err)
	}
	blocked, err := store.Dispatch(context.Background(), DispatchRequest{Channel: ChannelTelegram, Operation: OperationTelegramJoinPublic, TargetHandle: "@public_channel", TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, DryRun: false, Actor: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if blocked.Allowed {
		t.Fatalf("expected missing scope to block non-dry-run join")
	}
	allowed, err := store.Dispatch(context.Background(), DispatchRequest{Channel: ChannelTelegram, Operation: OperationTelegramJoinPublic, TargetHandle: "@public_channel", DryRun: true, Actor: "test"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !allowed.Allowed || allowed.Subscription == nil {
		t.Fatalf("expected dry-run join preview with subscription evidence: %+v", allowed)
	}
}
