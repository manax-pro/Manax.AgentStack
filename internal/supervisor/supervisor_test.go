package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/shell"
)

// TestSupervisorRejectsMissingPassword verifies that serve mode cannot expose WebUI with an implicit public password.
func TestSupervisorRejectsMissingPassword(t *testing.T) {
	t.Setenv("MANAX_WEBUI_PASSWORD", "")

	s := NewSupervisor(config.Default(), shell.NewRunner(nil, nil, false))
	if _, err := s.requiredWebUIPassword(); err == nil {
		t.Fatal("expected missing WebUI password to be rejected")
	}
}

// TestSupervisorReadsPasswordFile verifies PM2 can supply a file path instead of persisting the raw password.
func TestSupervisorReadsPasswordFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "webui-password")
	if err := os.WriteFile(path, []byte("correct horse battery staple\n"), 0o600); err != nil {
		t.Fatalf("write password file failed: %v", err)
	}
	t.Setenv("MANAX_WEBUI_PASSWORD", "")
	t.Setenv("MANAX_WEBUI_PASSWORD_FILE", path)

	s := NewSupervisor(config.Default(), shell.NewRunner(nil, nil, false))
	password, err := s.requiredWebUIPassword()
	if err != nil {
		t.Fatalf("requiredWebUIPassword failed: %v", err)
	}
	if password != "correct horse battery staple" {
		t.Fatalf("unexpected password: %q", password)
	}
}

// TestSupervisorStartsWebUIFromWebUIDirectory verifies that relative WebUI assets resolve from the WebUI checkout.
func TestSupervisorStartsWebUIFromWebUIDirectory(t *testing.T) {
	s := NewSupervisor(config.Default(), shell.NewRunner(nil, nil, false))
	children := s.children("strong-password", map[string]string{})
	if len(children) == 0 {
		t.Fatal("expected at least the WebUI child")
	}
	if children[0].cwd != config.Default().HermesWebUIDir() {
		t.Fatalf("WebUI cwd mismatch: %s", children[0].cwd)
	}
}

// TestStartChildCreatesPrivateLogFile verifies that service logs are not world-readable by default.
func TestStartChildCreatesPrivateLogFile(t *testing.T) {
	t.Parallel()

	tmp := t.TempDir()
	cfg := config.Default()
	cfg.Runtime.LogDir = tmp
	s := NewSupervisor(cfg, shell.NewRunner(nil, nil, false))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	errs := make(chan error, 1)
	var wg sync.WaitGroup
	started, err := s.startChild(ctx, childProcess{name: "quick", cwd: tmp, command: "bash", args: []string{"-lc", "echo ok"}}, errs, &wg)
	if err != nil {
		t.Fatalf("startChild failed: %v", err)
	}
	if !started {
		t.Fatal("expected child to start")
	}

	select {
	case <-errs:
	case <-time.After(5 * time.Second):
		t.Fatal("child did not exit within timeout")
	}
	cancel()
	wg.Wait()

	info, err := os.Stat(filepath.Join(tmp, "quick.log"))
	if err != nil {
		t.Fatalf("stat log failed: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected private log mode 0600, got %o", mode)
	}
}
