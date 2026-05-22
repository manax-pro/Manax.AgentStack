package knowledgegraph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer78OverrideReviewWorkflowArtifactsArePresent(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	workflow := readLayer78RepositoryFile(t, root, ".github", "workflows", "kg-protected-baseline-gate.yml")
	for _, want := range []string{"kg-baseline-gate.override-review.json", "kg-baseline-gate.reviewed-override.json", "kg-baseline-gate.override-template.json"} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("workflow is missing marker %q", want)
		}
	}

	bashScript := readLayer78RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.sh")
	for _, want := range []string{"kg-baseline-override-review", "--format reviewed-override", "kg-baseline-gate.override-review.json", "kg-baseline-gate.reviewed-override.json"} {
		if !strings.Contains(bashScript, want) {
			t.Fatalf("Bash CI script is missing marker %q", want)
		}
	}

	powerShellScript := readLayer78RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.ps1")
	for _, want := range []string{"kg-baseline-override-review", "reviewed-override", "kg-baseline-gate.override-review.json", "kg-baseline-gate.reviewed-override.json"} {
		if !strings.Contains(powerShellScript, want) {
			t.Fatalf("PowerShell CI script is missing marker %q", want)
		}
	}
}

func readLayer78RepositoryFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}
