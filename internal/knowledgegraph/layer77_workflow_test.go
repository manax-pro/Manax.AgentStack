package knowledgegraph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer77GitHubWorkflowStepSummaryAndOverrideArtifactsArePresent(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	workflow := readLayer77RepositoryFile(t, root, ".github", "workflows", "kg-protected-baseline-gate.yml")
	for _, want := range []string{"MANAX_KG_BASELINE_WEBUI_URL", "webui_base_url", "kg-baseline-gate.override-template.json", "kg-baseline-gate.summary.md", "security-events: write"} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("workflow is missing marker %q", want)
		}
	}

	bashScript := readLayer77RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.sh")
	for _, want := range []string{"--format github-step-summary", "--format override-template", "GITHUB_STEP_SUMMARY", "MANAX_KG_BASELINE_WEBUI_URL", "kg-baseline-gate.override-template.json"} {
		if !strings.Contains(bashScript, want) {
			t.Fatalf("Bash CI script is missing marker %q", want)
		}
	}

	powerShellScript := readLayer77RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.ps1")
	for _, want := range []string{"github-step-summary", "override-template", "GITHUB_STEP_SUMMARY", "MANAX_KG_BASELINE_WEBUI_URL"} {
		if !strings.Contains(powerShellScript, want) {
			t.Fatalf("PowerShell CI script is missing marker %q", want)
		}
	}
}

func readLayer77RepositoryFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}
