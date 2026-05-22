package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDefaultConfigValid verifies that the compiled production defaults remain internally consistent.
func TestDefaultConfigValid(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config is invalid: %v", err)
	}
}

// TestSaveAndLoadRoundTrip verifies that JSON serialization preserves a deployable configuration.
func TestSaveAndLoadRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.json")
	cfg := Default()
	cfg.Security.Domain = "agent.example.com"
	cfg.Runtime.SiteRoot = "/home/manax_agent/htdocs/agent.example.com"
	cfg.Runtime.RuntimeRoot = "/home/manax_agent/htdocs/agent.example.com/runtime"
	cfg.Runtime.LogDir = "/home/manax_agent/htdocs/agent.example.com/runtime/logs"
	if err := Save(path, cfg); err != nil {
		t.Fatalf("save failed: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat failed: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("expected 0600 config permissions, got %o", mode)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.Security.Domain != cfg.Security.Domain {
		t.Fatalf("domain mismatch: %q", loaded.Security.Domain)
	}
}

// TestValidateRejectsPortCollision verifies that optional GBrain HTTP serving cannot shadow WebUI.
func TestValidateRejectsPortCollision(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.GBrain.Host = cfg.WebUI.Host
	cfg.GBrain.Port = cfg.WebUI.Port
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation to reject a GBrain/WebUI port collision")
	}
}

// TestValidateRequiredSecretRejectsPlaceholders verifies that public WebUI startup cannot proceed with known placeholder passwords.
func TestValidateRequiredSecretRejectsPlaceholders(t *testing.T) {
	t.Parallel()

	if err := ValidateRequiredSecret("MANAX_WEBUI_PASSWORD", "<set-strong-webui-password>"); err == nil {
		t.Fatal("expected placeholder password to be rejected")
	}
	if err := ValidateRequiredSecret("MANAX_WEBUI_PASSWORD", "short"); err == nil {
		t.Fatal("expected short password to be rejected")
	}
	if err := ValidateRequiredSecret("MANAX_WEBUI_PASSWORD", "correct horse battery staple"); err != nil {
		t.Fatalf("expected non-placeholder password to pass: %v", err)
	}
}

// TestReadRequiredSecretSupportsFileFallback verifies PM2 can persist a file path instead of the raw WebUI password.

// TestValidateRequiredSecretRejectsMultilineValues verifies direct environment secrets cannot span multiple records.
func TestValidateRequiredSecretRejectsMultilineValues(t *testing.T) {
	t.Parallel()

	if err := ValidateRequiredSecret("MANAX_WEBUI_PASSWORD", "correct horse battery\nstaple"); err == nil {
		t.Fatal("expected multiline password to be rejected")
	}
}

// TestReadRequiredSecretRejectsNonRegularFile verifies file-backed secrets do not accept device, directory, or other non-regular paths.
func TestReadRequiredSecretRejectsNonRegularFile(t *testing.T) {
	t.Setenv("MANAX_TEST_SECRET", "")
	t.Setenv("MANAX_TEST_SECRET_FILE", t.TempDir())

	if _, err := ReadRequiredSecret("MANAX_TEST_SECRET"); err == nil {
		t.Fatal("expected directory-backed password to be rejected")
	}
}

// TestReadRequiredSecretSupportsFileFallback verifies PM2 can persist a file path instead of the raw WebUI password.
func TestReadRequiredSecretSupportsFileFallback(t *testing.T) {
	t.Setenv("MANAX_WEBUI_PASSWORD", "")
	path := filepath.Join(t.TempDir(), "webui-password")
	if err := os.WriteFile(path, []byte("correct horse battery staple\n"), 0o600); err != nil {
		t.Fatalf("write password file failed: %v", err)
	}
	t.Setenv("MANAX_WEBUI_PASSWORD_FILE", path)

	secret, err := ReadRequiredSecret("MANAX_WEBUI_PASSWORD")
	if err != nil {
		t.Fatalf("ReadRequiredSecret failed: %v", err)
	}
	if secret != "correct horse battery staple" {
		t.Fatalf("unexpected secret value: %q", secret)
	}
}

// TestDefaultAptPackagesIncludeSudo verifies that root-level install can switch to the service account on minimal servers.
func TestDefaultAptPackagesIncludeSudo(t *testing.T) {
	t.Parallel()

	cfg := Default()
	for _, pkg := range cfg.AptPackages {
		if pkg == "sudo" {
			return
		}
	}
	t.Fatal("default apt package set must include sudo")
}

// TestLoadRepairsDefaultDerivedPathsAfterDomainOverride verifies that partial JSON configs do not retain stale agent.manax.pro runtime paths.
func TestLoadRepairsDefaultDerivedPathsAfterDomainOverride(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"security":{"domain":"agent.example.org","serviceUser":"manaxsvc"}}`), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if cfg.Runtime.SiteRoot != "/home/manaxsvc/htdocs/agent.example.org" {
		t.Fatalf("site root was not recomputed: %q", cfg.Runtime.SiteRoot)
	}
	if cfg.Runtime.HermesHome != "/home/manaxsvc/.hermes" {
		t.Fatalf("hermes home was not recomputed: %q", cfg.Runtime.HermesHome)
	}
}

// TestValidateRejectsURLLikeDomain verifies that the public hostname cannot accidentally contain a scheme or path.
func TestValidateRejectsURLLikeDomain(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.Security.Domain = "https://agent.example.org/path"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected URL-like domain to be rejected")
	}
}

// TestReadRequiredSecretRejectsLooseFilePermissions verifies that file-backed public secrets are not accepted from group-readable files.
func TestReadRequiredSecretRejectsLooseFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "webui-password")
	if err := os.WriteFile(path, []byte("correct horse battery staple"), 0o644); err != nil {
		t.Fatalf("write password file failed: %v", err)
	}
	t.Setenv("MANAX_TEST_SECRET", "")
	t.Setenv("MANAX_TEST_SECRET_FILE", path)

	if _, err := ReadRequiredSecret("MANAX_TEST_SECRET"); err == nil {
		t.Fatal("expected group/other-readable password file to be rejected")
	}
}

// TestReadRequiredSecretAcceptsPrivateFile verifies the intended PM2 secret-file path remains valid.
func TestReadRequiredSecretAcceptsPrivateFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "webui-password")
	if err := os.WriteFile(path, []byte("correct horse battery staple\n"), 0o600); err != nil {
		t.Fatalf("write password file failed: %v", err)
	}
	t.Setenv("MANAX_TEST_SECRET", "")
	t.Setenv("MANAX_TEST_SECRET_FILE", path)

	secret, err := ReadRequiredSecret("MANAX_TEST_SECRET")
	if err != nil {
		t.Fatalf("ReadRequiredSecret failed: %v", err)
	}
	if secret != "correct horse battery staple" {
		t.Fatalf("unexpected secret: %q", secret)
	}
}

// TestDefaultAuditConfigValid verifies that the audited WebUI transport has a non-colliding upstream endpoint.
func TestDefaultAuditConfigValid(t *testing.T) {
	t.Parallel()

	cfg := Default()
	if !cfg.Audit.Enabled {
		t.Fatal("audit proxy should be enabled by default for production observability")
	}
	if cfg.WebUIRuntimePort() == cfg.WebUI.Port {
		t.Fatalf("WebUI runtime port must differ from audited public port: %d", cfg.WebUI.Port)
	}
	if cfg.Audit.LogFile == "" {
		t.Fatal("audit log file should be derived by default")
	}
}

// TestValidateRejectsAuditGBrainPortCollision verifies the audited WebUI upstream cannot shadow GBrain HTTP MCP.
func TestValidateRejectsAuditGBrainPortCollision(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.GBrain.Host = cfg.Audit.UpstreamHost
	cfg.GBrain.Port = cfg.Audit.UpstreamPort
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation to reject a GBrain/audit-upstream port collision")
	}
}

// TestLoadRepairsInteractionProfilePathAfterDomainOverride verifies partial configs do not retain stale default profile paths.
func TestLoadRepairsInteractionProfilePathAfterDomainOverride(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"security":{"domain":"agent.example.net","serviceUser":"manaxsvc"}}`), 0o600); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	expected := "/home/manaxsvc/htdocs/agent.example.net/runtime/logs/interaction-profile.json"
	if cfg.InteractionMemory.ProfileFile != expected {
		t.Fatalf("profile path was not recomputed: %q", cfg.InteractionMemory.ProfileFile)
	}
}

// TestValidateRejectsInvalidInteractionMemoryConfig verifies profile retention and confidence settings remain bounded.
func TestValidateRejectsInvalidInteractionMemoryConfig(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.InteractionMemory.MaxObservations = 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected too-small max observations to be rejected")
	}
	cfg = Default()
	cfg.InteractionMemory.MinConfidence = 1.1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid confidence threshold to be rejected")
	}
}

// TestLoadEnvFileIfExistsSupportsQuotedPrivateSecrets verifies the server-side .env path can provide Manax secrets without overwriting exported variables.
func TestLoadEnvFileIfExistsSupportsQuotedPrivateSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	content := "# private deployment secrets\nMANAX_ENV_TEST_SECRET='quoted value with spaces'\nexport MANAX_ENV_TEST_EXISTING=from-file\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file failed: %v", err)
	}
	oldSecret, hadSecret := os.LookupEnv("MANAX_ENV_TEST_SECRET")
	os.Unsetenv("MANAX_ENV_TEST_SECRET")
	t.Cleanup(func() {
		if hadSecret {
			os.Setenv("MANAX_ENV_TEST_SECRET", oldSecret)
		} else {
			os.Unsetenv("MANAX_ENV_TEST_SECRET")
		}
	})
	t.Setenv("MANAX_ENV_TEST_EXISTING", "from-env")
	if err := LoadEnvFileIfExists(path); err != nil {
		t.Fatalf("LoadEnvFileIfExists failed: %v", err)
	}
	if got := os.Getenv("MANAX_ENV_TEST_SECRET"); got != "quoted value with spaces" {
		t.Fatalf("unexpected env secret: %q", got)
	}
	if got := os.Getenv("MANAX_ENV_TEST_EXISTING"); got != "from-env" {
		t.Fatalf("expected exported environment to win, got %q", got)
	}
}

// TestRuntimeEnvFileDefaultFollowsDomainOverride verifies the derived .env path moves with a custom domain.
func TestRuntimeEnvFileDefaultFollowsDomainOverride(t *testing.T) {
	cfg := Default()
	cfg.Security.Domain = "custom.manax.pro"
	cfg.Runtime.SiteRoot = ""
	cfg.Runtime.RuntimeRoot = ""
	cfg.Runtime.LogDir = ""
	cfg.Runtime.EnvFile = ""
	cfg.Normalize()
	if !strings.Contains(cfg.Runtime.EnvFile, "custom.manax.pro/.env") {
		t.Fatalf("expected env file to follow custom domain, got %q", cfg.Runtime.EnvFile)
	}
}

// TestGoogleAIStudioProviderNormalization verifies that the deployment shorthand for Gemini/Gemma
// selects the local OpenAI-compatible gateway and the server-side Google AI Studio key-pool variables.
func TestGoogleAIStudioProviderNormalization(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.ModelProvider.Provider = "gemini"
	cfg.ModelProvider.DefaultModel = ""
	cfg.ModelProvider.BaseURL = ""
	cfg.ModelProvider.APIKeyEnv = ""
	cfg.ModelProvider.APIKeysFileEnv = ""
	cfg.ModelProvider.LocalGatewayEnabled = false
	cfg.Normalize()
	if cfg.ModelProvider.Provider != "google_ai_studio" {
		t.Fatalf("unexpected provider normalization: %q", cfg.ModelProvider.Provider)
	}
	if !cfg.ModelProvider.LocalGatewayEnabled {
		t.Fatal("google_ai_studio must enable the local key-pool gateway")
	}
	if cfg.ModelProvider.APIKeysFileEnv != "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE" {
		t.Fatalf("unexpected Google AI Studio key-file env: %q", cfg.ModelProvider.APIKeysFileEnv)
	}
	if cfg.LocalLLMGatewayBaseURL() != "http://127.0.0.1:8787/manax/llm/openai/" {
		t.Fatalf("unexpected local gateway base URL: %q", cfg.LocalLLMGatewayBaseURL())
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("normalized Google AI Studio provider should validate: %v", err)
	}
}

// TestReadSecretListSupportsCommaAndFileInput verifies provider key pools can be supplied either
// directly through an environment variable or indirectly through a private file referenced by *_FILE.
func TestReadSecretListSupportsCommaAndFileInput(t *testing.T) {
	directName := "MANAX_TEST_PROVIDER_KEYS"
	fileName := "MANAX_TEST_PROVIDER_KEYS_FILE"
	t.Setenv(directName, "provider-key-one-0123456789, provider-key-two-0123456789")
	keys, err := ReadSecretList(directName, fileName)
	if err != nil {
		t.Fatalf("ReadSecretList failed for direct env: %v", err)
	}
	if len(keys) != 2 || keys[0] != "provider-key-one-0123456789" || keys[1] != "provider-key-two-0123456789" {
		t.Fatalf("unexpected direct key list: %#v", keys)
	}

	t.Setenv(directName, "")
	path := filepath.Join(t.TempDir(), "provider-keys")
	if err := os.WriteFile(path, []byte("provider-key-three-0123456789\nprovider-key-four-0123456789\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(fileName, path)
	keys, err = ReadSecretList(directName, fileName)
	if err != nil {
		t.Fatalf("ReadSecretList failed for file env: %v", err)
	}
	if len(keys) != 2 || keys[0] != "provider-key-three-0123456789" || keys[1] != "provider-key-four-0123456789" {
		t.Fatalf("unexpected file key list: %#v", keys)
	}
}

// TestModelProviderGatewayRetryValidation verifies that bounded retry configuration is validated before serving.
func TestModelProviderGatewayRetryValidation(t *testing.T) {
	cfg := Default()
	cfg.ModelProvider.GatewayMaxRequestBytes = 0
	cfg.Normalize()
	if cfg.ModelProvider.GatewayMaxRequestBytes == 0 || cfg.ModelProvider.GatewayMaxAttempts == 0 || cfg.ModelProvider.GatewayRetryBackoffMillis == 0 {
		t.Fatalf("expected gateway retry defaults to be populated: %+v", cfg.ModelProvider)
	}

	cfg = Default()
	cfg.ModelProvider.GatewayMaxAttempts = 100
	cfg.Normalize()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected excessive gatewayMaxAttempts to be rejected")
	}

	cfg = Default()
	cfg.ModelProvider.GatewayMaxRequestBytes = 128
	cfg.Normalize()
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected tiny gatewayMaxRequestBytes to be rejected")
	}
}

// TestGatewayRetryAfterValidation verifies the provider Retry-After cap is normalized and validated.
func TestGatewayRetryAfterValidation(t *testing.T) {
	cfg := Default()
	cfg.ModelProvider.GatewayMaxRetryAfterMillis = 0
	cfg.Normalize()
	if cfg.ModelProvider.GatewayMaxRetryAfterMillis == 0 {
		t.Fatal("expected gatewayMaxRetryAfterMillis default to be populated")
	}
	cfg.ModelProvider.GatewayMaxRetryAfterMillis = 200000
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected excessive gatewayMaxRetryAfterMillis to be rejected")
	}
}

// TestAuditLogRotationConfigDefaultsAndValidation verifies that retention defaults are
// normalized and invalid disk-retention values are rejected early.
func TestAuditLogRotationConfigDefaultsAndValidation(t *testing.T) {
	cfg := Default()
	cfg.Audit.MaxLogFileBytes = 0
	cfg.Audit.MaxLogBackups = 0
	cfg.Normalize()
	if cfg.Audit.MaxLogFileBytes != 50*1024*1024 || cfg.Audit.MaxLogBackups != 5 {
		t.Fatalf("unexpected rotation defaults: bytes=%d backups=%d", cfg.Audit.MaxLogFileBytes, cfg.Audit.MaxLogBackups)
	}

	cfg = Default()
	cfg.Audit.MaxLogFileBytes = -1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected negative audit.maxLogFileBytes to be rejected")
	}

	cfg = Default()
	cfg.Audit.MaxLogBackups = -1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected negative audit.maxLogBackups to be rejected")
	}
}

// TestForecastingDefaultsAreDerived verifies live-forecasting state follows the configured deployment identity.
func TestForecastingDefaultsAreDerived(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.Security.Domain = "agent.example.net"
	cfg.Security.ServiceUser = "manaxlive"
	cfg.Runtime.SiteRoot = ""
	cfg.Runtime.RuntimeRoot = ""
	cfg.Runtime.LogDir = ""
	cfg.Forecasting.StateFile = ""
	cfg.Normalize()

	if !strings.Contains(cfg.Forecasting.StateFile, "/home/manaxlive/htdocs/agent.example.net/runtime/logs/") {
		t.Fatalf("forecasting state file was not derived from deployment identity: %q", cfg.Forecasting.StateFile)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("derived forecasting config should validate: %v", err)
	}
}

// TestValidateRejectsForecastingWithoutAssistant verifies source ingestion cannot run without a writable forecast workspace.
func TestValidateRejectsForecastingWithoutAssistant(t *testing.T) {
	t.Parallel()

	cfg := Default()
	cfg.Assistant.Enabled = false
	cfg.Forecasting.Enabled = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected forecasting.enabled without assistant.enabled to be rejected")
	}
}

// TestKnowledgeGraphKuzuCLIRequiresPrivateAbsolutePaths verifies that optional CLI-backed graph sync cannot write through ambiguous relative paths.
func TestKnowledgeGraphKuzuCLIRequiresPrivateAbsolutePaths(t *testing.T) {
	cfg := Default()
	cfg.KnowledgeGraph.Engine = "kuzu_cli"
	cfg.KnowledgeGraph.KuzuDatabasePath = filepath.Join(t.TempDir(), "graph.kuzu")
	cfg.KnowledgeGraph.KuzuCypherSnapshotFile = filepath.Join(t.TempDir(), "graph.cypher")
	cfg.KnowledgeGraph.KuzuExecutable = "kuzu"
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected absolute Kuzu CLI paths to validate: %v", err)
	}

	cfg.KnowledgeGraph.KuzuDatabasePath = "relative.kuzu"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected relative Kuzu database path to be rejected")
	}
}
