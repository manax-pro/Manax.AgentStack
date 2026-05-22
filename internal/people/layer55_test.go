package people

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer55ProviderActionAuditPreviewRedactsAndDigestsPayload(t *testing.T) {
	workspace := Workspace{Records: []PersonRecord{{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}}}}
	result := BuildProviderActionResult(workspace, ProviderActionRequest{RecordID: "alice", Action: ProviderActionSendEmail, Provider: ProviderAdapterLocalOutbox, DryRun: true, Body: "This is a longer private body that should be shortened in the visual audit preview."})
	if !result.Allowed || result.AuditPreview.PayloadDigestSHA256 == "" {
		t.Fatalf("expected allowed dry-run with payload digest: %+v", result)
	}
	if !strings.Contains(result.AuditPreview.DisplayName, "Alice") || len(result.AuditPreview.FieldDiffs) == 0 {
		t.Fatalf("expected audit preview target and field diffs: %+v", result.AuditPreview)
	}
	for _, diff := range result.AuditPreview.FieldDiffs {
		if diff.Field == "recipient" && strings.Contains(diff.Normalized, "alice@example.test") {
			t.Fatalf("recipient should be redacted in audit diff: %+v", diff)
		}
	}
}

func TestLayer55ProviderActionDispatchStatusPersists(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "people.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	if _, err := store.Upsert(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}}, Confidence: 1, Source: "manual"}); err != nil {
		t.Fatalf("seed failed: %v", err)
	}
	result, err := store.ProviderAction(ProviderActionRequest{RecordID: "alice", Action: ProviderActionSendEmail, Provider: ProviderAdapterWebhook, Endpoint: "http://127.0.0.1/hook", AuthReference: "env:MANAX_TEST_TOKEN", GrantedScopes: []string{"message.send"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: "APPLY", Body: "Hello"})
	if err != nil || result.Record == nil {
		t.Fatalf("provider action failed: result=%+v err=%v", result, err)
	}
	updated, err := store.UpdateProviderActionDispatchStatus(ProviderActionDispatchUpdate{ActionID: result.Record.ID, Status: "sent", StatusCode: 204, EndpointHost: "127.0.0.1"})
	if err != nil {
		t.Fatalf("dispatch status update failed: %v", err)
	}
	if updated.Status != "sent" || updated.DispatchStatus != "sent" || updated.DispatchStatusCode != 204 {
		t.Fatalf("unexpected dispatch status: %+v", updated)
	}
}
