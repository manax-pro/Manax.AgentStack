package comms

import (
	"strings"
	"testing"
	"time"
)

// TestCommunicationPrivacyPreviewRedactsCounterparty verifies that collapsed previews hide direct mailbox usernames.
func TestCommunicationPrivacyPreviewRedactsCounterparty(t *testing.T) {
	workspace := Workspace{Messages: []MessageRecord{{ID: "m1", CreatedAt: time.Unix(123, 0).UTC(), Channel: ChannelEmail, Direction: "outbound", Operation: OperationEmailSend, ConversationID: "c1", Counterparty: "person@example.com", SubjectPreview: "password: should be hidden", UserCommandDigestSHA256: "cmd1"}}}
	report := BuildCommunicationPrivacyPreview(workspace, time.Unix(124, 0).UTC())
	if len(report.Rows) != 1 {
		t.Fatalf("expected one preview row, got %d", len(report.Rows))
	}
	row := report.Rows[0]
	if strings.Contains(row.CounterpartyPreview, "person@") {
		t.Fatalf("counterparty username was not redacted: %+v", row)
	}
	if !row.RequiresClickThrough || row.AgentAuthoredMessages != 1 {
		t.Fatalf("expected click-through preview for agent-authored command-linked message: %+v", row)
	}
}
