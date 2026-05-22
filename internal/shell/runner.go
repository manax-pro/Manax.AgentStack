package shell

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strings"
)

// Runner executes external commands with consistent logging, dry-run handling, and output capture.
type Runner struct {
	// stdout receives informational command output from foreground operations.
	stdout io.Writer
	// stderr receives command diagnostics and child process stderr streams.
	stderr io.Writer
	// dryRun records whether mutating commands should be printed rather than executed.
	dryRun bool
}

// NewRunner constructs a command runner that writes child output to the provided streams.
func NewRunner(stdout io.Writer, stderr io.Writer, dryRun bool) Runner {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	return Runner{stdout: stdout, stderr: stderr, dryRun: dryRun}
}

// Run starts a process, attaches inherited output streams, waits for completion, and returns any process error.
func (r Runner) Run(ctx context.Context, cwd string, env map[string]string, name string, args ...string) error {
	if r.dryRun {
		_, _ = fmt.Fprintf(r.stdout, "DRY-RUN: %s\n", FormatCommand(name, args...))
		return nil
	}

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cwd
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	cmd.Env = MergeEnv(env)
	return cmd.Run()
}

// RunShell executes a shell fragment through bash -lc with fail-fast and pipefail semantics.
func (r Runner) RunShell(ctx context.Context, cwd string, env map[string]string, script string) error {
	return r.Run(ctx, cwd, env, "bash", "-lc", "set -Ee -o pipefail; "+script)
}

// Capture executes a process and returns trimmed stdout for probing commands such as id -u or command -v.
func (r Runner) Capture(ctx context.Context, cwd string, env map[string]string, name string, args ...string) (string, error) {
	if r.dryRun {
		_, _ = fmt.Fprintf(r.stdout, "DRY-RUN: %s\n", FormatCommand(name, args...))
		return "", nil
	}

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = cwd
	cmd.Env = MergeEnv(env)
	var out bytes.Buffer
	var errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if errOut.Len() > 0 {
			_, _ = r.stderr.Write(errOut.Bytes())
		}
		return "", err
	}
	return strings.TrimSpace(out.String()), nil
}

// CommandExists returns true when the requested command is available in PATH for the current process.
func (r Runner) CommandExists(ctx context.Context, name string) bool {
	_, err := r.Capture(ctx, "", nil, "bash", "-lc", "command -v "+ShellQuote(name)+" >/dev/null 2>&1")
	return err == nil
}

// MergeEnv returns nil when no custom values are supplied, otherwise it builds KEY=value entries for exec.Cmd.
func MergeEnv(values map[string]string) []string {
	if len(values) == 0 {
		return nil
	}

	merged := make(map[string]string, len(os.Environ())+len(values))
	for _, entry := range os.Environ() {
		key, value, ok := strings.Cut(entry, "=")
		if ok {
			merged[key] = value
		}
	}
	for key, value := range values {
		merged[key] = value
	}

	keys := make([]string, 0, len(merged))
	for key := range merged {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	env := make([]string, 0, len(keys))
	for _, key := range keys {
		env = append(env, key+"="+merged[key])
	}
	return env
}

// FormatCommand returns a shell-readable representation of a command for logs and dry-run output.
func FormatCommand(name string, args ...string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, ShellQuote(name))
	for _, arg := range args {
		parts = append(parts, ShellQuote(arg))
	}
	return strings.Join(parts, " ")
}

// ExportEnvScript renders deterministic shell assignments that survive sudo -H -u environment resets.
func ExportEnvScript(values map[string]string) string {
	if len(values) == 0 {
		return ""
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+"="+ShellQuote(values[key]))
	}
	return "export " + strings.Join(parts, " ") + ";"
}

// ShellQuote quotes a single shell token using POSIX-compatible single-quote escaping.
func ShellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
