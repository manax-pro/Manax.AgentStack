package knowledgegraph

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLayer76GitHubActionsWorkflowUploadsSARIFAndAnnotations(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	workflow := readLayer76RepositoryFile(t, root, ".github", "workflows", "kg-protected-baseline-gate.yml")
	for _, want := range []string{
		"security-events: write",
		"github/codeql-action/upload-sarif@v4",
		"sarif_file: artifacts/kg-baseline-gate/kg-baseline-gate.sarif",
		"category: manax-kg-protected-baseline-gate",
		"MANAX_KG_BASELINE_SARIF_UPLOAD_ENABLED",
		"kg-baseline-gate.sarif",
		"kg-baseline-gate.github-annotations.txt",
		"continue-on-error: true",
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("workflow is missing marker %q", want)
		}
	}

	script := readLayer76RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.sh")
	for _, want := range []string{"--format sarif", "--format github-annotations", "cat \"${ANNOTATIONS_REPORT}\"", "kg-baseline-gate.sarif", "kg-baseline-gate.github-annotations.txt"} {
		if !strings.Contains(script, want) {
			t.Fatalf("Bash CI script is missing marker %q", want)
		}
	}

	powerShell := readLayer76RepositoryFile(t, root, "Scripts", "kg_baseline_gate_ci.ps1")
	for _, want := range []string{"Invoke-GateFormat \"sarif\"", "Invoke-GateFormat \"github-annotations\"", "kg-baseline-gate.sarif", "kg-baseline-gate.github-annotations.txt"} {
		if !strings.Contains(powerShell, want) {
			t.Fatalf("PowerShell CI script is missing marker %q", want)
		}
	}
}

func readLayer76RepositoryFile(t *testing.T, root string, parts ...string) string {
	t.Helper()
	path := filepath.Join(append([]string{root}, parts...)...)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read %s: %v", path, err)
	}
	return string(data)
}
