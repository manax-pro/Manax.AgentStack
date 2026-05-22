package knowledgegraph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer75GitHubActionsWorkflowAndArtifactPolicyArePresent(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	workflow := readLayer75RepositoryFile(t, root, ".github", "workflows", "kg-protected-baseline-gate.yml")
	for _, want := range []string{
		"KG protected baseline gate",
		"Scripts/kg_baseline_gate_ci.sh",
		"actions/checkout@v4",
		"actions/setup-go@v5",
		"actions/upload-artifact@v4",
		"retention-days:",
		"kg-baseline-gate-${{ github.run_id }}-${{ github.run_attempt }}",
		"MANAX_KG_BASELINE_GATE_ENABLED",
		"MANAX_KG_BASELINE_OVERRIDE_FILE",
		"MANAX_KG_BASELINE_ARTIFACT_RETENTION_DAYS",
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("workflow is missing marker %q", want)
		}
	}

	script := readLayer75RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.sh")
	for _, want := range []string{"kg-baseline-gate", "--format json", "--format jsonl", "--format csv", "kg-baseline-gate.summary.md", "MANAX_KG_BASELINE_CONFIG", "MANAX_KG_BASELINE_FAIL_CHANGED_EVIDENCE"} {
		if !strings.Contains(script, want) {
			t.Fatalf("CI script is missing marker %q", want)
		}
	}

	overrideExample := readLayer75RepositoryFile(t, root, ".github", "manax", "kg-baseline-gate.override.example.json")
	for _, want := range []string{"\"version\": 1", "\"accepted_drifts\"", "\"task_id\"", "\"reason\""} {
		if !strings.Contains(overrideExample, want) {
			t.Fatalf("override example is missing marker %q", want)
		}
	}
}

func readLayer75RepositoryFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}
