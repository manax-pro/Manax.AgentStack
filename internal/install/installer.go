package install

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
	"manax/agent-stack/internal/shell"
	"manax/agent-stack/internal/templates"
)

// Installer prepares the host for running Hermes Agent, Hermes WebUI, and GBrain under one service account.
type Installer struct {
	// cfg contains filesystem, repository, security, and bind settings for this deployment.
	cfg config.StackConfig
	// runner executes shell commands and supports dry-run diagnostics.
	runner shell.Runner
	// systemInstall allows apt and user-creation actions that require elevated privileges.
	systemInstall bool
}

// managedRepository describes one upstream Git checkout controlled by the installer.
type managedRepository struct {
	// url is the remote Git repository URL configured for the checkout.
	url string
	// dir is the absolute target directory where the repository should exist.
	dir string
	// name is a human-readable label used in error messages.
	name string
}

// NewInstaller creates an installer for the supplied stack configuration.
func NewInstaller(cfg config.StackConfig, runner shell.Runner, systemInstall bool) Installer {
	return Installer{cfg: cfg, runner: runner, systemInstall: systemInstall}
}

// Install executes the complete dependency, checkout, identity, and integration setup.
func (i Installer) Install(ctx context.Context) error {
	if runtime.GOOS != "linux" {
		return fmt.Errorf("production install is supported on Linux only; current OS is %s", runtime.GOOS)
	}

	if err := i.ensureSystemDependencies(ctx); err != nil {
		return err
	}
	if err := i.ensureServiceLayout(ctx); err != nil {
		return err
	}
	if err := i.ensureRepositories(ctx); err != nil {
		return err
	}
	if err := i.ensureHermesAgent(ctx); err != nil {
		return err
	}
	if err := i.ensureHermesIdentity(ctx); err != nil {
		return err
	}
	if err := i.ensureHermesProviderEnv(ctx); err != nil {
		return err
	}
	if err := i.ensureHermesWebUI(ctx); err != nil {
		return err
	}
	if i.cfg.GBrain.Enabled {
		if err := i.ensureBun(ctx); err != nil {
			return err
		}
		if err := i.ensureGBrain(ctx); err != nil {
			return err
		}
	}
	if err := i.writeRuntimeFiles(ctx); err != nil {
		return err
	}

	return nil
}

// CheckStatus describes the outcome of one doctor diagnostic check.
type CheckStatus string

// Diagnostic status values used by doctor output.
const (
	// CheckStatusPass means the diagnostic check succeeded.
	CheckStatusPass CheckStatus = "pass"
	// CheckStatusFail means the diagnostic check found a missing or unsafe prerequisite.
	CheckStatusFail CheckStatus = "fail"
)

// DoctorCheck is one machine-readable diagnostic emitted by DoctorReport.
type DoctorCheck struct {
	// Name is the stable diagnostic label shown to operators and JSON consumers.
	Name string `json:"name"`
	// Status is pass when the prerequisite is present and fail when it must be fixed before production use.
	Status CheckStatus `json:"status"`
	// Detail contains the checked path, command, or sanitized failure message.
	Detail string `json:"detail,omitempty"`
}

// DoctorReport is the complete machine-readable health summary produced by the installer.
type DoctorReport struct {
	// OK is true only when every diagnostic check passed.
	OK bool `json:"ok"`
	// Checks contains deterministic prerequisite checks for files, directories, commands, and secret configuration.
	Checks []DoctorCheck `json:"checks"`
}

// Failures returns the failed checks as human-readable strings for CLI output.
func (r DoctorReport) Failures() []string {
	failures := make([]string, 0)
	for _, check := range r.Checks {
		if check.Status == CheckStatusFail {
			if check.Detail == "" {
				failures = append(failures, check.Name)
			} else {
				failures = append(failures, check.Name+": "+check.Detail)
			}
		}
	}
	return failures
}

// DoctorReport validates key binaries, checkouts, generated files, and required secrets without mutating the host.
func (i Installer) DoctorReport(ctx context.Context) DoctorReport {
	report := DoctorReport{OK: true}
	add := func(name string, status CheckStatus, detail string) {
		if status == CheckStatusFail {
			report.OK = false
		}
		report.Checks = append(report.Checks, DoctorCheck{Name: name, Status: status, Detail: detail})
	}

	if _, err := config.ReadRequiredSecret(i.cfg.WebUI.PasswordEnv); err != nil {
		add("WebUI secret", CheckStatusFail, err.Error())
	} else {
		add("WebUI secret", CheckStatusPass, i.cfg.WebUI.PasswordEnv)
	}
	if i.cfg.Auth.Enabled {
		if _, err := auth.NewManager(i.cfg.Auth); err != nil {
			add("Manax API keys", CheckStatusFail, err.Error())
		} else {
			add("Manax API keys", CheckStatusPass, i.cfg.Auth.HeaderName)
		}
	}
	if i.cfg.ModelProvider.Provider == "google_ai_studio" {
		if keys, err := config.ReadSecretList(i.cfg.ModelProvider.APIKeyEnv, i.cfg.ModelProvider.APIKeysFileEnv); err != nil {
			add("Google AI Studio key pool", CheckStatusFail, err.Error())
		} else {
			add("Google AI Studio key pool", CheckStatusPass, fmt.Sprintf("%d keys via %s/%s", len(keys), i.cfg.ModelProvider.APIKeyEnv, i.cfg.ModelProvider.APIKeysFileEnv))
		}
	} else if i.cfg.ModelProvider.Provider == "openrouter" {
		if keys, err := config.ReadSecretList(i.cfg.ModelProvider.APIKeyEnv, i.cfg.ModelProvider.APIKeysFileEnv); err != nil {
			add("OpenRouter API key", CheckStatusFail, err.Error())
		} else {
			add("OpenRouter API key", CheckStatusPass, fmt.Sprintf("%d keys via %s/%s", len(keys), i.cfg.ModelProvider.APIKeyEnv, i.cfg.ModelProvider.APIKeysFileEnv))
		}
	}

	checks := []struct {
		// name is the diagnostic label shown when the path is missing.
		name string
		// path is the file or directory that should exist after installation.
		path string
	}{
		{"Hermes Agent checkout", i.cfg.HermesAgentDir()},
		{"Hermes WebUI checkout", i.cfg.HermesWebUIDir()},
		{"Hermes WebUI server.py", filepath.Join(i.cfg.HermesWebUIDir(), "server.py")},
		{"Hermes home", i.cfg.Runtime.HermesHome},
		{"Workspace", i.cfg.Runtime.WorkspaceDir},
		{"WebUI private environment", filepath.Join(i.cfg.HermesWebUIDir(), ".env")},
	}
	if i.cfg.GBrain.Enabled {
		checks = append(checks, struct {
			name string
			path string
		}{"GBrain checkout", i.cfg.GBrainDir()})
	}

	for _, check := range checks {
		if _, err := os.Stat(check.path); err != nil {
			add(check.name, CheckStatusFail, check.path)
		} else {
			add(check.name, CheckStatusPass, check.path)
		}
	}

	commandChecks := []string{"git", "python3", "bash"}
	if os.Geteuid() == 0 && i.cfg.Security.ServiceUser != "root" {
		commandChecks = append(commandChecks, "sudo")
	}
	for _, command := range commandChecks {
		if i.runner.CommandExists(ctx, command) {
			add(command+" command", CheckStatusPass, command)
		} else {
			add(command+" command", CheckStatusFail, command+" missing")
		}
	}

	if i.cfg.GBrain.Enabled {
		if i.commandExistsForServiceUser(ctx, "unzip") {
			add("unzip command", CheckStatusPass, "unzip")
		} else {
			add("unzip command", CheckStatusFail, "unzip is required by Bun when gbrain.enabled=true")
		}
		if i.commandExistsInBunPath(ctx, "bun") {
			add("Bun command", CheckStatusPass, "$HOME/.bun/bin/bun")
		} else {
			add("Bun command", CheckStatusFail, "Bun is required when gbrain.enabled=true; install unzip and rerun install, or set gbrain.enabled=false")
		}
		if i.commandExistsInBunPath(ctx, "gbrain") {
			add("GBrain command", CheckStatusPass, "$HOME/.bun/bin/gbrain")
		} else {
			add("GBrain command", CheckStatusFail, "gbrain is required when gbrain.enabled=true; rerun install after Bun is available, or set gbrain.enabled=false")
		}
	}

	return report
}

// Doctor validates key binaries, checkouts, generated files, and local health endpoints where possible.
func (i Installer) Doctor(ctx context.Context) error {
	report := i.DoctorReport(ctx)
	if !report.OK {
		return fmt.Errorf("doctor found missing prerequisites:\n- %s", strings.Join(report.Failures(), "\n- "))
	}

	fmt.Println("Doctor completed: required directories, files, and base commands are present.")
	return nil
}

// ensureSystemDependencies installs base OS packages when the operator explicitly allowed system mutation.
func (i Installer) ensureSystemDependencies(ctx context.Context) error {
	if len(i.cfg.AptPackages) == 0 {
		return nil
	}

	if !i.systemInstall {
		return nil
	}

	if os.Geteuid() != 0 {
		return errors.New("--system installation must be run as root; use sudo for the one-line install command")
	}

	if !i.runner.CommandExists(ctx, "apt-get") {
		return errors.New("apt-get is required for --system installation on Ubuntu/Debian hosts")
	}

	if err := i.runner.RunShell(ctx, "", nil, "apt-get update"); err != nil {
		return fmt.Errorf("apt-get update failed: %w", err)
	}

	quoted := make([]string, 0, len(i.cfg.AptPackages))
	for _, pkg := range i.cfg.AptPackages {
		quoted = append(quoted, shell.ShellQuote(pkg))
	}

	if err := i.runner.RunShell(ctx, "", nil, "DEBIAN_FRONTEND=noninteractive apt-get install -y "+strings.Join(quoted, " ")); err != nil {
		return fmt.Errorf("apt package installation failed: %w", err)
	}

	return nil
}

// ensureServiceLayout creates the service account when possible and prepares all durable directories.
func (i Installer) ensureServiceLayout(ctx context.Context) error {
	if i.systemInstall {
		if err := i.ensureServiceUser(ctx); err != nil {
			return err
		}
	}

	dirs := []string{
		i.cfg.Runtime.SiteRoot,
		i.cfg.Runtime.RuntimeRoot,
		filepath.Join(i.cfg.Runtime.RuntimeRoot, "repos"),
		i.cfg.Runtime.LogDir,
		i.cfg.Runtime.HermesHome,
		filepath.Join(i.cfg.Runtime.HermesHome, "skills", "manax"),
		i.cfg.Runtime.WorkspaceDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("failed to create %s: %w", dir, err)
		}
	}

	if i.systemInstall {
		return i.chownRuntime(ctx)
	}
	return nil
}

// ensureServiceUser creates the unprivileged runtime user if it is not already present.
func (i Installer) ensureServiceUser(ctx context.Context) error {
	if i.cfg.Security.ServiceUser == "" {
		return errors.New("service user is empty")
	}

	script := fmt.Sprintf("id -u %s >/dev/null 2>&1 || useradd --create-home --shell /bin/bash %s", shell.ShellQuote(i.cfg.Security.ServiceUser), shell.ShellQuote(i.cfg.Security.ServiceUser))
	if err := i.runner.RunShell(ctx, "", nil, script); err != nil {
		return fmt.Errorf("failed to ensure service user %s: %w", i.cfg.Security.ServiceUser, err)
	}
	return nil
}

// chownRuntime transfers ownership of deployment directories to the service account after root-level creation.
func (i Installer) chownRuntime(ctx context.Context) error {
	return i.chownPaths(ctx, false, i.cfg.Runtime.SiteRoot, i.cfg.Runtime.RuntimeRoot, filepath.Join(i.cfg.Runtime.RuntimeRoot, "repos"), i.cfg.Runtime.LogDir, i.cfg.Runtime.HermesHome, filepath.Join(i.cfg.Runtime.HermesHome, "skills"), filepath.Join(i.cfg.Runtime.HermesHome, "skills", "manax"), i.cfg.Runtime.WorkspaceDir)
}

// chownPaths transfers ownership of one or more paths to the configured service account when root-level install is active.
func (i Installer) chownPaths(ctx context.Context, recursive bool, paths ...string) error {
	if !i.systemInstall || os.Geteuid() != 0 || len(paths) == 0 {
		return nil
	}

	quoted := make([]string, 0, len(paths))
	for _, path := range paths {
		if strings.TrimSpace(path) != "" {
			quoted = append(quoted, shell.ShellQuote(path))
		}
	}
	if len(quoted) == 0 {
		return nil
	}

	flag := ""
	if recursive {
		flag = "-R "
	}
	script := fmt.Sprintf("chown %s%s:%s %s", flag, shell.ShellQuote(i.cfg.Security.ServiceUser), shell.ShellQuote(i.cfg.Security.ServiceUser), strings.Join(quoted, " "))
	return i.runner.RunShell(ctx, "", nil, script)
}

// ensureRepositories clones or fast-forwards the upstream source repositories used by the stack.
func (i Installer) ensureRepositories(ctx context.Context) error {
	repos := []managedRepository{
		{url: i.cfg.Repositories.HermesAgentURL, dir: i.cfg.HermesAgentDir(), name: "Hermes Agent"},
		{url: i.cfg.Repositories.HermesWebUIURL, dir: i.cfg.HermesWebUIDir(), name: "Hermes WebUI"},
	}
	if i.cfg.GBrain.Enabled {
		repos = append(repos, managedRepository{url: i.cfg.Repositories.GBrainURL, dir: i.cfg.GBrainDir(), name: "GBrain"})
	}

	for _, repo := range repos {
		if err := i.cloneOrPull(ctx, repo); err != nil {
			return err
		}
	}
	return nil
}

// cloneOrPull creates a checkout when absent and otherwise performs a non-destructive fast-forward update.
func (i Installer) cloneOrPull(ctx context.Context, repo managedRepository) error {
	gitDir := filepath.Join(repo.dir, ".git")
	if _, err := os.Stat(gitDir); err == nil {
		script := fmt.Sprintf("git -C %s remote set-url origin %s && git -C %s pull --ff-only", shell.ShellQuote(repo.dir), shell.ShellQuote(repo.url), shell.ShellQuote(repo.dir))
		if err := i.runAsServiceUser(ctx, filepath.Dir(repo.dir), script); err != nil {
			return fmt.Errorf("failed to update %s checkout at %s: %w", repo.name, repo.dir, err)
		}
		return nil
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to inspect %s checkout at %s: %w", repo.name, repo.dir, err)
	}

	if info, err := os.Stat(repo.dir); err == nil && info.IsDir() {
		empty, emptyErr := isDirEmpty(repo.dir)
		if emptyErr != nil {
			return fmt.Errorf("failed to inspect incomplete %s checkout at %s: %w", repo.name, repo.dir, emptyErr)
		}
		if !empty {
			return fmt.Errorf("refusing to clone %s into non-empty non-git directory: %s", repo.name, repo.dir)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to inspect %s target directory %s: %w", repo.name, repo.dir, err)
	}

	if err := os.MkdirAll(filepath.Dir(repo.dir), 0o755); err != nil {
		return err
	}
	if err := i.chownPaths(ctx, false, filepath.Dir(repo.dir)); err != nil {
		return err
	}

	script := fmt.Sprintf("git clone --depth 1 %s %s", shell.ShellQuote(repo.url), shell.ShellQuote(repo.dir))
	if err := i.runAsServiceUser(ctx, filepath.Dir(repo.dir), script); err != nil {
		return fmt.Errorf("failed to clone %s from %s into %s: %w", repo.name, repo.url, repo.dir, err)
	}
	return nil
}

// ensureHermesAgent installs Hermes Agent through its official installer when the hermes command is absent.
func (i Installer) ensureHermesAgent(ctx context.Context) error {
	script := `export PATH="$HOME/.local/bin:$HOME/.bun/bin:$PATH"; command -v hermes >/dev/null 2>&1 || curl -fsSL https://raw.githubusercontent.com/NousResearch/hermes-agent/main/scripts/install.sh | bash`
	if err := i.runAsServiceUser(ctx, i.cfg.Runtime.SiteRoot, script); err != nil {
		return fmt.Errorf("Hermes Agent installer failed: %w", err)
	}
	return nil
}

// ensureHermesIdentity writes SOUL, memory seed, config, and MANAX skill notes without destroying operator edits.
func (i Installer) ensureHermesIdentity(ctx context.Context) error {
	files := map[string]string{
		filepath.Join(i.cfg.Runtime.HermesHome, "SOUL.md"):                        templates.HermesSoul(i.cfg),
		filepath.Join(i.cfg.Runtime.HermesHome, "MEMORY.md"):                      templates.HermesMemorySeed(i.cfg),
		filepath.Join(i.cfg.Runtime.HermesHome, "config.yaml"):                    templates.HermesConfig(i.cfg),
		filepath.Join(i.cfg.Runtime.HermesHome, "skills", "manax", "RESEARCH.md"): manaxResearchSkill(),
	}

	paths := make([]string, 0, len(files))
	for path, content := range files {
		if err := writeIfMissing(path, content, 0o600); err != nil {
			return err
		}
		paths = append(paths, path)
	}
	if err := i.chownRuntime(ctx); err != nil {
		return err
	}
	return i.chownPaths(ctx, false, paths...)
}

// ensureHermesProviderEnv writes provider routing variables into Hermes home without exposing Google key pools to Hermes.
func (i Installer) ensureHermesProviderEnv(ctx context.Context) error {
	providerKey := ""
	keys, err := config.ReadSecretList(i.cfg.ModelProvider.APIKeyEnv, i.cfg.ModelProvider.APIKeysFileEnv)
	if err != nil {
		return fmt.Errorf("model provider key material is required for %s: %w", i.cfg.ModelProvider.Provider, err)
	}
	if i.cfg.ModelProvider.Provider != "google_ai_studio" || !i.cfg.ModelProvider.LocalGatewayEnabled {
		providerKey = keys[0]
	}
	path := filepath.Join(i.cfg.Runtime.HermesHome, ".env")
	if err := fileops.WriteFileAtomic(path, []byte(templates.HermesProviderEnv(i.cfg, providerKey)), 0o600); err != nil {
		return fmt.Errorf("failed to write Hermes provider .env: %w", err)
	}
	return i.chownPaths(ctx, false, path)
}

// ensureHermesWebUI prepares the WebUI repository and installs Python dependencies without starting the server.
func (i Installer) ensureHermesWebUI(ctx context.Context) error {
	envPath := filepath.Join(i.cfg.HermesWebUIDir(), ".env")
	password, err := config.ReadRequiredSecret(i.cfg.WebUI.PasswordEnv)
	if err != nil {
		return err
	}
	if err := fileops.WriteFileAtomic(envPath, []byte(templates.WebUIEnv(i.cfg, password)), 0o600); err != nil {
		return fmt.Errorf("failed to write WebUI .env: %w", err)
	}
	if err := i.chownPaths(ctx, false, envPath); err != nil {
		return err
	}

	script := "python3 -m venv .venv && . .venv/bin/activate && python -m pip install --upgrade pip wheel setuptools && if [ -f requirements.txt ]; then python -m pip install -r requirements.txt; fi"
	if err := i.runAsServiceUser(ctx, i.cfg.HermesWebUIDir(), script); err != nil {
		return fmt.Errorf("Hermes WebUI dependency installation failed: %w", err)
	}
	return nil
}

// ensureBun installs Bun under the service account because GBrain is distributed as a Bun/TypeScript CLI.
func (i Installer) ensureBun(ctx context.Context) error {
	if !i.commandExistsForServiceUser(ctx, "unzip") {
		return errors.New("Bun installation requires unzip; install it with `sudo apt install -y unzip` or rerun `install --system`")
	}

	script := "export PATH=\"$HOME/.bun/bin:$PATH\"; command -v bun >/dev/null 2>&1 || curl --fail --show-error --silent --location https://bun.sh/install | bash; command -v bun >/dev/null 2>&1"
	if err := i.runAsServiceUser(ctx, i.cfg.Runtime.SiteRoot, script); err != nil {
		return fmt.Errorf("Bun installation failed: %w", err)
	}
	return nil
}

// ensureGBrain installs the GBrain CLI and initializes its PGLite-backed personal brain and skillpack.
func (i Installer) ensureGBrain(ctx context.Context) error {
	commands := []string{i.cfg.GBrain.InstallCommand, i.cfg.GBrain.InitCommand, i.cfg.GBrain.SkillpackCommand}
	for _, command := range commands {
		if strings.TrimSpace(command) == "" {
			continue
		}
		if err := i.runAsServiceUser(ctx, i.cfg.Runtime.WorkspaceDir, command); err != nil {
			return fmt.Errorf("GBrain command failed: %w", err)
		}
	}
	return nil
}

// writeRuntimeFiles records deployment metadata used by operators and support scripts.
func (i Installer) writeRuntimeFiles(ctx context.Context) error {
	manifestPath := filepath.Join(i.cfg.Runtime.RuntimeRoot, "manax-agent-stack.manifest")
	if err := fileops.WriteFileAtomic(manifestPath, []byte(templates.Manifest(i.cfg)), 0o644); err != nil {
		return err
	}
	return i.chownPaths(ctx, false, manifestPath)
}

// commandExistsForServiceUser reports whether a command is available to the account that will run managed tools.
func (i Installer) commandExistsForServiceUser(ctx context.Context, command string) bool {
	script := "command -v " + shell.ShellQuote(command) + " >/dev/null 2>&1"
	return i.runAsServiceUser(ctx, i.cfg.Runtime.SiteRoot, script) == nil
}

// commandExistsInBunPath reports whether a command is available after Bun's user-local bin directory is prepended to PATH.
func (i Installer) commandExistsInBunPath(ctx context.Context, command string) bool {
	script := "export PATH=\"$HOME/.bun/bin:$PATH\"; command -v " + shell.ShellQuote(command) + " >/dev/null 2>&1"
	return i.runAsServiceUser(ctx, i.cfg.Runtime.SiteRoot, script) == nil
}

// runAsServiceUser runs a shell fragment as the configured service user when the process is root, otherwise as the current user.
func (i Installer) runAsServiceUser(ctx context.Context, cwd string, script string) error {
	env := map[string]string{
		"HERMES_HOME":        i.cfg.Runtime.HermesHome,
		"HERMES_CONFIG_PATH": filepath.Join(i.cfg.Runtime.HermesHome, "config.yaml"),
	}

	if os.Geteuid() == 0 && i.cfg.Security.ServiceUser != "root" {
		innerScript := strings.TrimSpace("set -Ee -o pipefail; " + shell.ExportEnvScript(env) + " " + script)
		wrapped := fmt.Sprintf("sudo -H -u %s bash -lc %s", shell.ShellQuote(i.cfg.Security.ServiceUser), shell.ShellQuote(innerScript))
		return i.runner.RunShell(ctx, cwd, nil, wrapped)
	}

	return i.runner.RunShell(ctx, cwd, env, script)
}

// isDirEmpty returns true when a directory contains no entries.
func isDirEmpty(path string) (bool, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return false, err
	}
	return len(entries) == 0, nil
}

// writeIfMissing creates a file only when it does not exist, preserving later human edits.
func writeIfMissing(path string, content string, perm os.FileMode) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return fileops.WriteFileIfMissing(path, []byte(content), perm)
}

// manaxResearchSkill returns an operator-authored skill note that guides domain research and debate workflows.
func manaxResearchSkill() string {
	return strings.TrimSpace(`# MANAX Research Skill

Use this skill when the user asks for political, economic, technological, blockchain, energy, agricultural biotech, or AI analysis.

Procedure:

1. Determine whether the question depends on current facts.
2. Search current sources when facts may have changed.
3. Split the answer into claims, evidence, counter-evidence, and uncertainty.
4. For debates, construct the strongest opposing argument before concluding.
5. For personal predictions, use only authorized memory and mark predictions as probabilistic.
6. For news monitoring, maintain source diversity and avoid single-outlet narratives.
`) + "\n"
}
