package supervisor

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	"manax/agent-stack/internal/audit"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/shell"
)

// Supervisor timing constants for readiness and shutdown control.
const (
	// webUIHealthTimeout is the maximum time allowed for Hermes WebUI to expose /health after process start.
	webUIHealthTimeout = 120 * time.Second
	// webUIHealthInterval is the polling interval used while waiting for Hermes WebUI to become ready.
	webUIHealthInterval = 1 * time.Second
	// childShutdownGracePeriod is the interval between SIGTERM and SIGKILL during controlled shutdown.
	childShutdownGracePeriod = 5 * time.Second
)

// Supervisor starts long-running child services and keeps the Go process alive for PM2 or systemd.
type Supervisor struct {
	// cfg contains runtime paths, bind settings, and child process commands.
	cfg config.StackConfig
	// runner is retained for future probes and consistent construction with the installer.
	runner shell.Runner
	// auditLogger records supervisor and HTTP proxy events when audit logging is enabled.
	auditLogger *audit.Logger
}

// childProcess describes one managed foreground process.
type childProcess struct {
	// name is a stable log label for diagnostics.
	name string
	// cwd is the working directory used to launch the child.
	cwd string
	// command is the executable name.
	command string
	// args are the process arguments passed without shell expansion.
	args []string
	// env contains explicit environment overrides.
	env map[string]string
	// optional allows the stack to continue when a non-critical integration is absent.
	optional bool
}

// NewSupervisor creates a foreground supervisor for Hermes WebUI and optional GBrain HTTP MCP.
func NewSupervisor(cfg config.StackConfig, runner shell.Runner) Supervisor {
	return Supervisor{cfg: cfg, runner: runner}
}

// Serve launches configured foreground services and returns when the context is cancelled or a required child exits.
func (s Supervisor) Serve(ctx context.Context) error {
	password, err := s.requiredWebUIPassword()
	if err != nil {
		return err
	}
	if err := s.ensureAuditLogger(); err != nil {
		return err
	}
	s.emitAudit("supervisor_start", "starting configured MANAX child services", nil)
	if err := os.MkdirAll(s.cfg.Runtime.LogDir, 0o755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}
	if err := s.ensureRuntimeFilesPresent(); err != nil {
		return err
	}
	if err := s.ensurePortsAvailable(); err != nil {
		return err
	}

	providerEnv, err := s.modelProviderEnv()
	if err != nil {
		return err
	}
	children := s.children(password, providerEnv)
	if len(children) == 0 {
		return fmt.Errorf("no child services configured")
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var wg sync.WaitGroup
	errs := make(chan error, len(children)+1)
	if s.cfg.Audit.Enabled {
		if err := s.startAuditProxy(ctx, errs, &wg); err != nil {
			return err
		}
	}
	webUIStarted := false

	for _, child := range children {
		started, err := s.startChild(ctx, child, errs, &wg)
		if err != nil {
			if child.optional {
				fmt.Fprintf(os.Stderr, "WARN: optional child %s was not started: %v\n", child.name, err)
				continue
			}
			return err
		}
		if started {
			fmt.Printf("Started %s\n", child.name)
			s.emitAudit("child_started", child.name, nil)
			if child.name == "hermes-webui" {
				webUIStarted = true
			}
		}
	}

	if webUIStarted {
		if err := s.waitForWebUIHealth(ctx, errs); err != nil {
			cancel()
			wg.Wait()
			return err
		}
	}

	select {
	case <-ctx.Done():
		cancel()
		wg.Wait()
		return nil
	case err := <-errs:
		cancel()
		wg.Wait()
		return err
	}
}

// requiredWebUIPassword reads and validates the configured WebUI password from env or an env-named file.
func (s Supervisor) requiredWebUIPassword() (string, error) {
	return config.ReadRequiredSecret(s.cfg.WebUI.PasswordEnv)
}

// ensureRuntimeFilesPresent detects missing install artifacts before starting long-running child processes.
func (s Supervisor) ensureRuntimeFilesPresent() error {
	required := map[string]string{
		"Hermes WebUI virtualenv Python": filepath.Join(s.cfg.HermesWebUIDir(), ".venv", "bin", "python"),
		"Hermes WebUI server.py":         filepath.Join(s.cfg.HermesWebUIDir(), "server.py"),
		"Hermes Agent checkout":          s.cfg.HermesAgentDir(),
		"Hermes home":                    s.cfg.Runtime.HermesHome,
		"Workspace":                      s.cfg.Runtime.WorkspaceDir,
	}
	for name, path := range required {
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("required runtime artifact is missing: %s at %s: %w", name, path, err)
		}
	}
	return nil
}

// children builds the concrete process list for the current configuration.
func (s Supervisor) children(password string, providerEnv map[string]string) []childProcess {
	env := s.baseEnv(password, providerEnv)
	webUI := childProcess{
		name:    "hermes-webui",
		cwd:     s.cfg.HermesWebUIDir(),
		command: filepath.Join(s.cfg.HermesWebUIDir(), ".venv", "bin", "python"),
		args:    []string{filepath.Join(s.cfg.HermesWebUIDir(), "server.py")},
		env:     env,
	}

	children := []childProcess{webUI}
	if s.cfg.GBrain.Enabled && s.cfg.GBrain.HTTPEnabled && s.cfg.GBrain.ServeCommand != "" {
		if !s.gbrainHTTPCommandAvailable(env) {
			message := "gbrain-http-mcp skipped because gbrain is not available in $HOME/.bun/bin or PATH; rerun install after installing unzip/Bun, or set gbrain.httpEnabled=false"
			fmt.Fprintln(os.Stderr, "WARN:", message)
			s.emitAudit("optional_child_skipped", message, nil)
			return children
		}
		children = append(children, childProcess{
			name:     "gbrain-http-mcp",
			cwd:      s.cfg.Runtime.WorkspaceDir,
			command:  "bash",
			args:     []string{"-lc", s.cfg.GBrain.ServeCommand},
			env:      env,
			optional: true,
		})
	}
	return children
}

// gbrainHTTPCommandAvailable verifies that the optional GBrain HTTP child can resolve its CLI before the supervisor starts it.
func (s Supervisor) gbrainHTTPCommandAvailable(env map[string]string) bool {
	probeEnv := map[string]string{}
	for key, value := range env {
		probeEnv[key] = value
	}
	probeEnv["PATH"] = os.Getenv("HOME") + "/.bun/bin:" + os.Getenv("PATH")
	_, err := s.runner.Capture(context.Background(), s.cfg.Runtime.WorkspaceDir, probeEnv, "bash", "-lc", "export PATH=\"$HOME/.bun/bin:$PATH\"; command -v gbrain")
	return err == nil
}

// baseEnv returns shared environment variables needed by Hermes Agent, WebUI, and GBrain.
func (s Supervisor) baseEnv(password string, providerEnv map[string]string) map[string]string {
	env := map[string]string{
		"HERMES_HOME":                    s.cfg.Runtime.HermesHome,
		"HERMES_CONFIG_PATH":             filepath.Join(s.cfg.Runtime.HermesHome, "config.yaml"),
		"HERMES_WEBUI_AGENT_DIR":         s.cfg.HermesAgentDir(),
		"HERMES_WEBUI_HOST":              s.cfg.WebUIRuntimeHost(),
		"HERMES_WEBUI_PORT":              fmt.Sprintf("%d", s.cfg.WebUIRuntimePort()),
		"HERMES_WEBUI_STATE_DIR":         filepath.Join(s.cfg.Runtime.HermesHome, "webui"),
		"HERMES_WEBUI_DEFAULT_WORKSPACE": s.cfg.Runtime.WorkspaceDir,
		"HERMES_WEBUI_PASSWORD":          password,
		"HERMES_WEBUI_AUTO_INSTALL":      "1",
		"HERMES_SKIP_CHMOD":              "1",
		"MANAX_DOMAIN":                   s.cfg.Security.Domain,
	}
	for key, value := range providerEnv {
		env[key] = value
	}
	return env
}

// modelProviderEnv validates model-provider secrets and returns child-process environment variables.
func (s Supervisor) modelProviderEnv() (map[string]string, error) {
	provider := s.cfg.ModelProvider
	switch provider.Provider {
	case "google_ai_studio":
		if provider.LocalGatewayEnabled {
			if _, err := config.ReadSecretList(provider.APIKeyEnv, provider.APIKeysFileEnv); err != nil {
				return nil, fmt.Errorf("Google AI Studio provider is enabled but no key pool is available: %w", err)
			}
			return map[string]string{
				"HERMES_INFERENCE_PROVIDER": "custom",
				"OPENAI_BASE_URL":           s.cfg.LocalLLMGatewayBaseURL(),
				"OPENAI_MODEL":              provider.DefaultModel,
				"OPENAI_API_KEY":            localGatewayAPIKey(s.cfg),
			}, nil
		}
		keys, err := config.ReadSecretList(provider.APIKeyEnv, provider.APIKeysFileEnv)
		if err != nil {
			return nil, fmt.Errorf("Google AI Studio provider is enabled but no API key is available: %w", err)
		}
		return map[string]string{
			"HERMES_INFERENCE_PROVIDER": "custom",
			"OPENAI_BASE_URL":           provider.BaseURL,
			"OPENAI_MODEL":              provider.DefaultModel,
			"OPENAI_API_KEY":            keys[0],
		}, nil
	case "openrouter":
		keys, err := config.ReadSecretList(provider.APIKeyEnv, provider.APIKeysFileEnv)
		if err != nil {
			return nil, fmt.Errorf("OpenRouter provider is enabled but no API key is available: %w", err)
		}
		return map[string]string{
			"HERMES_INFERENCE_PROVIDER": "openrouter",
			"OPENROUTER_API_KEY":        keys[0],
		}, nil
	default:
		return nil, fmt.Errorf("unsupported model provider: %s", provider.Provider)
	}
}

// localGatewayAPIKey returns a sentinel API key accepted only by the local in-process LLM gateway.
func localGatewayAPIKey(cfg config.StackConfig) string {
	if cfg.ModelProvider.Provider == "google_ai_studio" && cfg.ModelProvider.LocalGatewayEnabled {
		return "manax-local-llm-gateway"
	}
	return ""
}

// ensurePortsAvailable detects obvious bind conflicts before starting child services.
func (s Supervisor) ensurePortsAvailable() error {
	if err := probeListen(s.cfg.WebUI.Host, s.cfg.WebUI.Port); err != nil {
		return fmt.Errorf("WebUI public bind address is unavailable: %w", err)
	}
	if s.cfg.Audit.Enabled {
		if err := probeListen(s.cfg.Audit.UpstreamHost, s.cfg.Audit.UpstreamPort); err != nil {
			return fmt.Errorf("Hermes WebUI upstream bind address is unavailable: %w", err)
		}
	}
	if s.cfg.GBrain.Enabled && s.cfg.GBrain.HTTPEnabled {
		if err := probeListen(s.cfg.GBrain.Host, s.cfg.GBrain.Port); err != nil {
			return fmt.Errorf("GBrain bind address is unavailable: %w", err)
		}
	}
	return nil
}

// startChild launches a child process, connects it to a per-service log file, and observes exit status asynchronously.
func (s Supervisor) startChild(ctx context.Context, child childProcess, errs chan<- error, wg *sync.WaitGroup) (bool, error) {
	logPath := filepath.Join(s.cfg.Runtime.LogDir, child.name+".log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return false, err
	}

	cmd := exec.CommandContext(ctx, child.command, child.args...)
	cmd.Dir = child.cwd
	cmd.Env = shell.MergeEnv(child.env)
	cmd.Stdout = io.MultiWriter(os.Stdout, logFile)
	cmd.Stderr = io.MultiWriter(os.Stderr, logFile)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return false, err
	}

	done := make(chan struct{})
	wg.Add(1)
	go func() {
		defer close(done)
		defer wg.Done()
		defer logFile.Close()

		err := cmd.Wait()
		if ctx.Err() != nil {
			return
		}
		if child.optional {
			fmt.Fprintf(os.Stderr, "WARN: optional child %s exited: %v\n", child.name, err)
			s.emitAudit("optional_child_exited", child.name, err)
			return
		}
		if err != nil {
			s.emitAudit("child_exit_error", child.name, err)
			errs <- fmt.Errorf("child %s exited with error: %w", child.name, err)
			return
		}
		s.emitAudit("child_exit_unexpected", child.name, nil)
		errs <- fmt.Errorf("child %s exited unexpectedly without an error", child.name)
	}()

	go s.terminateGroupOnContext(ctx, cmd, done)
	time.Sleep(300 * time.Millisecond)
	return true, nil
}

// ensureAuditLogger initializes the structured JSONL logger used by supervisor and HTTP proxy events.
func (s *Supervisor) ensureAuditLogger() error {
	if !s.cfg.Audit.Enabled {
		return nil
	}
	logger, err := audit.NewLoggerWithRotation(s.cfg.Audit.LogFile, s.cfg.Audit.LogToConsole, audit.NewRedactor(s.cfg.Audit.RedactSecrets), audit.RotationConfig{MaxBytes: s.cfg.Audit.MaxLogFileBytes, MaxBackups: s.cfg.Audit.MaxLogBackups})
	if err != nil {
		return fmt.Errorf("failed to initialize audit logger: %w", err)
	}
	s.auditLogger = logger
	return nil
}

// startAuditProxy launches the local reverse proxy that observes WebUI HTTP traffic without changing nginx routing.
func (s Supervisor) startAuditProxy(ctx context.Context, errs chan<- error, wg *sync.WaitGroup) error {
	proxy, err := audit.NewProxy(s.cfg, s.auditLogger)
	if err != nil {
		return err
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := proxy.Serve(ctx); err != nil && ctx.Err() == nil {
			errs <- fmt.Errorf("audit proxy exited with error: %w", err)
		}
	}()
	// Give ListenAndServe a short window to fail fast on obvious bind errors after the preflight probe.
	time.Sleep(150 * time.Millisecond)
	return nil
}

// emitAudit writes a structured supervisor event when audit logging is configured.
func (s Supervisor) emitAudit(eventType string, detail string, err error) {
	if s.auditLogger == nil {
		return
	}
	auditEvent := audit.Event{Type: eventType, Detail: detail}
	if err != nil {
		auditEvent.Error = err.Error()
	}
	_ = s.auditLogger.Emit(auditEvent)
}

// waitForWebUIHealth waits until Hermes WebUI returns a successful /health response or a required child exits.
func (s Supervisor) waitForWebUIHealth(ctx context.Context, errs <-chan error) error {
	deadlineCtx, cancel := context.WithTimeout(ctx, webUIHealthTimeout)
	defer cancel()

	url := fmt.Sprintf("http://%s/health", net.JoinHostPort(s.cfg.WebUI.Host, strconv.Itoa(s.cfg.WebUI.Port)))
	client := &http.Client{Timeout: 3 * time.Second}
	ticker := time.NewTicker(webUIHealthInterval)
	defer ticker.Stop()

	for {
		select {
		case <-deadlineCtx.Done():
			return fmt.Errorf("Hermes WebUI did not become healthy at %s within %s", url, webUIHealthTimeout)
		case err := <-errs:
			return err
		case <-ticker.C:
			if healthyHTTP(deadlineCtx, client, url) {
				fmt.Printf("Hermes WebUI health check passed: %s\n", url)
				return nil
			}
		}
	}
}

// terminateGroupOnContext sends SIGTERM to a child process group when the supervisor context is cancelled.
func (s Supervisor) terminateGroupOnContext(ctx context.Context, cmd *exec.Cmd, done <-chan struct{}) {
	select {
	case <-ctx.Done():
	case <-done:
		return
	}
	if cmd.Process == nil {
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
	select {
	case <-time.After(childShutdownGracePeriod):
	case <-done:
		return
	}
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
}

// probeListen verifies that a TCP host/port can be bound by the current process.
func probeListen(host string, port int) error {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("%s: %w", addr, err)
	}
	return listener.Close()
}

// healthyHTTP returns true when the supplied endpoint returns any 2xx HTTP status.
func healthyHTTP(ctx context.Context, client *http.Client, url string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}
