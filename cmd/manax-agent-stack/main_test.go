package main

import (
	"os"
	"path/filepath"
	"testing"

	"manax/agent-stack/internal/config"
)

// TestRunInitConfigCreatesFile verifies that init-config does not try to load the file before creating it.
func TestRunInitConfigCreatesFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "nested", "manax-agent-stack-private.json")
	if code := run([]string{"init-config", "--config", path}); code != 0 {
		t.Fatalf("init-config returned exit code %d", code)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected config to be created: %v", err)
	}
}

// TestRunInitConfigAppliesDeploymentOverrides verifies JSON config generation without shell-authored JSON templates.
func TestRunInitConfigAppliesDeploymentOverrides(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "manax-agent-stack-private.json")
	code := run([]string{
		"init-config",
		"--config", path,
		"--domain", "agent.example.com",
		"--service-user", "manax_agent",
		"--site-root", "/home/manax_agent/htdocs/agent.example.com",
		"--hermes-home", "/srv/manax/hermes",
		"--workspace-dir", "/srv/manax/workspace",
		"--webui-port", "18887",
		"--gbrain-port", "18888",
	})
	if code != 0 {
		t.Fatalf("init-config returned exit code %d", code)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("failed to load generated config: %v", err)
	}
	if cfg.Security.Domain != "agent.example.com" {
		t.Fatalf("domain override was not applied: %q", cfg.Security.Domain)
	}
	if cfg.Runtime.HermesHome != "/srv/manax/hermes" {
		t.Fatalf("hermes home override was not applied: %q", cfg.Runtime.HermesHome)
	}
	if cfg.WebUI.Port != 18887 || cfg.GBrain.Port != 18888 {
		t.Fatalf("port overrides were not applied: webui=%d gbrain=%d", cfg.WebUI.Port, cfg.GBrain.Port)
	}
}

// TestConfigFromCommandLineRecomputesDerivedPaths verifies that domain/user overrides do not keep stale default paths.
func TestConfigFromCommandLineRecomputesDerivedPaths(t *testing.T) {
	t.Parallel()

	cfg := configFromCommandLine(commandLine{domain: "agent.example.net", serviceUser: "manaxsvc"})
	expectedSiteRoot := "/home/manaxsvc/htdocs/agent.example.net"
	if cfg.Runtime.SiteRoot != expectedSiteRoot {
		t.Fatalf("site root mismatch: got %q want %q", cfg.Runtime.SiteRoot, expectedSiteRoot)
	}
	if cfg.Runtime.HermesHome != "/home/manaxsvc/.hermes" {
		t.Fatalf("hermes home mismatch: %q", cfg.Runtime.HermesHome)
	}
}

// TestParseCommandLineRejectsUnknownCommand verifies that unsupported subcommands fail before any host mutation.
func TestParseCommandLineRejectsUnknownCommand(t *testing.T) {
	t.Parallel()

	if _, err := parseCommandLine([]string{"unknown"}); err == nil {
		t.Fatal("expected an error for an unsupported command")
	}
}

// TestParseCommandLineAcceptsDoctorJSON verifies automation can request machine-readable doctor output.
func TestParseCommandLineAcceptsDoctorJSON(t *testing.T) {
	t.Parallel()

	cli, err := parseCommandLine([]string{"doctor", "--json"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if !cli.jsonOutput {
		t.Fatal("expected --json to set jsonOutput")
	}
}

// TestConfigFromCommandLineAppliesGatewayRetryOverrides verifies init-config can tune Google AI Studio failover behavior without hand-editing JSON.
func TestConfigFromCommandLineAppliesGatewayRetryOverrides(t *testing.T) {
	t.Parallel()

	cfg := configFromCommandLine(commandLine{
		modelProvider:              "google_ai_studio",
		gatewayMaxRequestBytes:     2 * 1024 * 1024,
		gatewayMaxAttempts:         5,
		gatewayRetryBackoffMillis:  50,
		gatewayMaxRetryAfterMillis: 75,
	})
	if cfg.ModelProvider.Provider != "google_ai_studio" {
		t.Fatalf("provider override was not applied: %q", cfg.ModelProvider.Provider)
	}
	if cfg.ModelProvider.GatewayMaxRequestBytes != 2*1024*1024 {
		t.Fatalf("gatewayMaxRequestBytes mismatch: %d", cfg.ModelProvider.GatewayMaxRequestBytes)
	}
	if cfg.ModelProvider.GatewayMaxAttempts != 5 || cfg.ModelProvider.GatewayRetryBackoffMillis != 50 || cfg.ModelProvider.GatewayMaxRetryAfterMillis != 75 {
		t.Fatalf("gateway retry overrides were not applied: %+v", cfg.ModelProvider)
	}
}

// TestParseCommandLineAcceptsKGBaselineGate verifies CI scripts can run the protected KG replay baseline gate.
func TestParseCommandLineAcceptsKGBaselineGate(t *testing.T) {
	t.Parallel()

	cli, err := parseCommandLine([]string{"kg-baseline-gate", "--baseline-id", "protected-1", "--override-file", "accepted-drift.json", "--format", "csv", "--out", "gate.csv", "--fail-changed-evidence", "--limit", "25"})
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}
	if cli.action != "kg-baseline-gate" || cli.kgBaselineID != "protected-1" || cli.kgGateOverridePath != "accepted-drift.json" || cli.qualityFormat != "csv" || cli.qualityOutputPath != "gate.csv" || !cli.kgGateFailChangedEvidence || cli.kgGateLimit != 25 {
		t.Fatalf("unexpected kg-baseline-gate CLI parse: %+v", cli)
	}
}
