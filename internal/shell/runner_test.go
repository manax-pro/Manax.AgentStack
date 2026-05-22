package shell

import (
	"context"
	"os"
	"strings"
	"testing"
)

// TestShellQuoteEscapesSingleQuotes verifies POSIX-safe quoting for user-controlled deployment fragments.
func TestShellQuoteEscapesSingleQuotes(t *testing.T) {
	t.Parallel()

	quoted := ShellQuote("a'b")
	if quoted != "'a'\\''b'" {
		t.Fatalf("unexpected quote result: %s", quoted)
	}
}

// TestMergeEnvOverridesExistingValues verifies that explicit overrides do not produce duplicate environment keys.
func TestMergeEnvOverridesExistingValues(t *testing.T) {
	t.Setenv("MANAX_MERGE_ENV_TEST", "old")

	env := MergeEnv(map[string]string{"MANAX_MERGE_ENV_TEST": "new"})
	count := 0
	for _, entry := range env {
		if strings.HasPrefix(entry, "MANAX_MERGE_ENV_TEST=") {
			count++
			if entry != "MANAX_MERGE_ENV_TEST=new" {
				t.Fatalf("unexpected override entry: %s", entry)
			}
		}
	}
	if count != 1 {
		t.Fatalf("expected one override entry, got %d in %v", count, os.Environ())
	}
}

// TestNewRunnerAcceptsNilWriters verifies that library callers can construct dry-run runners without explicit output sinks.
func TestNewRunnerAcceptsNilWriters(t *testing.T) {
	t.Parallel()

	runner := NewRunner(nil, nil, true)
	if err := runner.RunShell(context.Background(), "", nil, "echo ignored"); err != nil {
		t.Fatalf("dry-run runner with nil writers failed: %v", err)
	}
}

// TestExportEnvScriptQuotesValues verifies that sudo-wrapped service-user commands receive critical environment variables.
func TestExportEnvScriptQuotesValues(t *testing.T) {
	t.Parallel()

	script := ExportEnvScript(map[string]string{"HERMES_HOME": "/tmp/hermes home", "HERMES_CONFIG_PATH": "/tmp/a'b/config.yaml"})
	if !strings.Contains(script, "HERMES_HOME='/tmp/hermes home'") {
		t.Fatalf("HERMES_HOME was not safely exported: %s", script)
	}
	if !strings.Contains(script, "HERMES_CONFIG_PATH='/tmp/a'\\''b/config.yaml'") {
		t.Fatalf("HERMES_CONFIG_PATH was not safely exported: %s", script)
	}
}
