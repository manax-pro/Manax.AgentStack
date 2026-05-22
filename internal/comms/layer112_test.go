package comms

import (
	"testing"
	"time"
)

// TestLayer112CommunicationArchiveDrilldownGroupsMessages verifies conversation grouping and command provenance counters.
func TestLayer112CommunicationArchiveDrilldownGroupsMessages(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	workspace := Workspace{Messages: []MessageRecord{{ID: "m1", CreatedAt: now, Channel: ChannelEmail, Direction: "outbound", Operation: OperationEmailSend, ConversationID: "thread-1", Counterparty: "user@example.test", SubjectPreview: "hello", UserCommandDigestSHA256: "cmd1"}, {ID: "m2", CreatedAt: now.Add(time.Second), Channel: ChannelEmail, Direction: "inbound", Operation: OperationEmailReceive, ConversationID: "thread-1", Counterparty: "user@example.test", BodyPreview: "reply"}}, Dispatches: []DispatchRecord{{ID: "d1", Channel: ChannelEmail, Operation: OperationEmailSend, Submitted: true}}}
	report := BuildCommunicationArchiveDrilldown(workspace, now)
	if len(report.Conversations) != 1 {
		t.Fatalf("expected one conversation, got %d", len(report.Conversations))
	}
	if report.Conversations[0].AgentAuthoredMessages != 1 {
		t.Fatalf("expected one agent-authored outbound row: %#v", report.Conversations[0])
	}
	if len(report.Conversations[0].UserCommandDigests) != 1 || report.Conversations[0].UserCommandDigests[0] != "cmd1" {
		t.Fatalf("expected command digest drill-down: %#v", report.Conversations[0])
	}
	if report.Summary["submitted_dispatches"] != 1 {
		t.Fatalf("expected submitted dispatch counter: %#v", report.Summary)
	}
}
