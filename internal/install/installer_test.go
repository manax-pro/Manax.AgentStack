package install

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/shell"
)

// TestRunAsServiceUserPreservesHermesEnvironment verifies sudo-wrapped install commands receive Hermes variables.
func TestRunAsServiceUserPreservesHermesEnvironment(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("sudo wrapping is only used by this test when the test process runs as root")
	}

	var out bytes.Buffer
	cfg := config.Default()
	cfg.Runtime.HermesHome = "/tmp/hermes home"
	installer := NewInstaller(cfg, shell.NewRunner(&out, &out, true), true)

	if err := installer.runAsServiceUser(context.Background(), "/tmp", "echo ok"); err != nil {
		t.Fatalf("runAsServiceUser dry run failed: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "sudo") {
		t.Fatalf("expected sudo wrapper in dry-run output: %s", text)
	}
	if !strings.Contains(text, "export HERMES_CONFIG_PATH=") || !strings.Contains(text, "HERMES_HOME=") {
		t.Fatalf("Hermes environment was not embedded inside the service-user shell: %s", text)
	}
}

// TestDoctorReportIsMachineReadable verifies doctor checks can be consumed by deployment automation without parsing text.
func TestDoctorReportIsMachineReadable(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.RuntimeRoot = t.TempDir()
	cfg.Runtime.SiteRoot = filepath.Join(cfg.Runtime.RuntimeRoot, "site")
	cfg.Runtime.HermesHome = filepath.Join(cfg.Runtime.RuntimeRoot, "hermes")
	cfg.Runtime.WorkspaceDir = filepath.Join(cfg.Runtime.RuntimeRoot, "workspace")
	cfg.Runtime.LogDir = filepath.Join(cfg.Runtime.RuntimeRoot, "logs")
	t.Setenv(cfg.WebUI.PasswordEnv, "correct horse battery staple")
	t.Setenv(cfg.Auth.APIKeysEnv, "unit-test-api-key-material-abcdef")
	installer := NewInstaller(cfg, shell.NewRunner(nil, nil, true), false)

	report := installer.DoctorReport(context.Background())
	if report.OK {
		t.Fatal("expected missing runtime paths to make doctor report fail")
	}
	if len(report.Checks) == 0 {
		t.Fatal("expected doctor checks to be populated")
	}
	if len(report.Failures()) == 0 {
		t.Fatal("expected at least one human-readable failure")
	}
}

// TestChownRuntimeAvoidsRecursiveOwnershipSweep verifies install does not recursively chown large workspaces by default.
func TestChownRuntimeAvoidsRecursiveOwnershipSweep(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("chown dry-run output is only generated when the test process runs as root")
	}

	var out bytes.Buffer
	cfg := config.Default()
	installer := NewInstaller(cfg, shell.NewRunner(&out, &out, true), true)
	if err := installer.chownRuntime(context.Background()); err != nil {
		t.Fatalf("chownRuntime dry run failed: %v", err)
	}
	if strings.Contains(out.String(), "chown -R") {
		t.Fatalf("recursive ownership sweep should not be used for runtime directories: %s", out.String())
	}
}
