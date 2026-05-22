package comms

import (
	"testing"
	"time"
)

func TestLayer107TelegramSidecarDriverManifest(t *testing.T) {
	manifest := TelegramSidecarDriverManifestSpec()
	if manifest.Binary == "" || len(manifest.Operations) != 4 || len(manifest.RequiredEnv) == 0 {
		t.Fatalf("unexpected sidecar manifest: %+v", manifest)
	}
	readiness := TelegramSidecarDriverReadiness()
	if _, ok := readiness["ready"].(bool); !ok {
		t.Fatalf("readiness missing ready flag: %+v", readiness)
	}
}

func TestLayer107CommunicationCapabilityAuditCounts(t *testing.T) {
	workspace := Workspace{Messages: []MessageRecord{{ID: "m1"}}, Dispatches: []DispatchRecord{{ID: "d1"}}, TelegramSubscriptions: []TelegramSubscriptionRecord{{ID: "s1"}}, TelegramSidecarExecutions: []TelegramSidecarExecutionRecord{{ID: "e1"}}}
	report := BuildCommunicationCapabilityAudit(workspace, time.Now().UTC())
	if report.ArchivedMessages != 1 || report.ArchivedDispatches != 1 || report.TelegramSubscriptions != 1 || report.TelegramSidecarExecutions != 1 {
		t.Fatalf("unexpected audit counters: %+v", report)
	}
}
