package knowledgegraph

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestKuzuSyncWritesSnapshotWithoutExecutable(t *testing.T) {
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Profession: "engineer"}}}, 100, 100)
	snapshot := filepath.Join(t.TempDir(), "graph.cypher")
	result, err := SyncWorkspaceToKuzu(context.Background(), workspace, KuzuSyncConfig{Enabled: true, SnapshotFile: snapshot})
	if err != nil {
		t.Fatalf("SyncWorkspaceToKuzu snapshot-only failed: %v", err)
	}
	if result.Status != "snapshot_written" {
		t.Fatalf("expected snapshot_written status, got %#v", result)
	}
	data, err := os.ReadFile(snapshot)
	if err != nil {
		t.Fatalf("Read snapshot failed: %v", err)
	}
	if !strings.Contains(string(data), "CREATE NODE TABLE ManaxNode") || !strings.Contains(string(data), "Alice Smith") {
		t.Fatalf("unexpected snapshot content: %s", string(data))
	}
}

func TestKuzuSyncStreamsCypherToExecutable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script executable fixture is POSIX-specific")
	}
	temp := t.TempDir()
	captured := filepath.Join(temp, "captured.cypher")
	executable := filepath.Join(temp, "fake-kuzu.sh")
	script := "#!/usr/bin/env sh\ncat > \"" + captured + "\"\necho synced\n"
	if err := os.WriteFile(executable, []byte(script), 0o700); err != nil {
		t.Fatalf("Write executable failed: %v", err)
	}
	workspace := BuildFromPeople(people.Workspace{Records: []people.PersonRecord{{DisplayName: "Alice Smith", EntityKind: people.EntityKindPerson, VerificationStatus: people.VerifiedStatus, Confidence: 1, Profession: "engineer"}}}, 100, 100)
	result, err := SyncWorkspaceToKuzu(context.Background(), workspace, KuzuSyncConfig{Enabled: true, Executable: executable, DatabasePath: filepath.Join(temp, "db"), Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("SyncWorkspaceToKuzu executable failed: %v", err)
	}
	if result.Status != "synced" || !strings.Contains(result.OutputPreview, "synced") {
		t.Fatalf("unexpected sync result: %#v", result)
	}
	data, err := os.ReadFile(captured)
	if err != nil {
		t.Fatalf("Read captured stdin failed: %v", err)
	}
	if !strings.Contains(string(data), "Alice Smith") {
		t.Fatalf("expected Cypher to be streamed to executable: %s", string(data))
	}
}
