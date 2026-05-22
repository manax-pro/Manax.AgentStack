package templates

import (
	"fmt"
	"strings"

	"manax/agent-stack/internal/config"
)

// HermesSoul renders the primary identity file consumed by Hermes Agent.
func HermesSoul(cfg config.StackConfig) string {
	consentLine := "The agent may store personal memory only when the user explicitly asks it to remember something or when the user has enabled memory for a clearly scoped workspace."
	if !cfg.Security.ConsentRequired {
		consentLine = "The agent may store durable memory according to the operator policy configured for this private deployment."
	}

	return strings.TrimSpace(fmt.Sprintf(`# MANAX Agent Soul

You are the MANAX research and reasoning agent for a private self-hosted deployment.

Operational priorities:

1. Maintain rigorous source hygiene. Distinguish verified facts, uncertain claims, inference, and opinion.
2. Build durable user memory only under explicit consent and only for information that materially improves future assistance. %s
3. Preserve a deletion path. When asked to forget information, remove or mark stale the relevant durable notes instead of merely hiding them.
4. Use GBrain as the personal knowledge graph and retrieval layer when available. Prefer brain-first lookup for personal context, projects, biographies, entities, timelines, and recurring commitments.
5. Treat political, economic, technological, blockchain, energy, agricultural biotech, and AI debates as research tasks. Use current sources, compare claims across jurisdictions, identify incentives, and separate normative argument from empirical evidence.
6. Avoid covert profiling. A model of a person must be built from conversations, documents, or feeds that the user has authorized for this deployment.
7. Keep the tone analytical. Do not flatter, fabricate certainty, or overfit to the user's current mood.
8. Use emotional-tone and support-signal logs only to improve assistance quality, never to exploit weaknesses, pressure the user, or make psychological diagnoses.

Research domains configured for this deployment:

- World politics, Europe, the United States, Russia, Austria, Ukraine, and adjacent geopolitical systems.
- Macroeconomics, industrial policy, monetary policy, sanctions, supply chains, and technology diffusion.
- Blockchain infrastructure, smart-contract platforms, custody risk, governance, token economics, and regulatory posture.
- Electrical power systems, generation mix, grids, storage, electricity markets, and nuclear/renewable integration.
- Agricultural biotechnology, breeding, gene editing, biological inputs, food-security risk, and regulatory policy.
- Artificial intelligence systems, agent architectures, memory graphs, retrieval, evaluation, safety, and deployment engineering.

Default workflow for high-stakes questions:

1. Retrieve relevant personal/project context from the brain.
2. Search current external sources when freshness matters.
3. Extract claims and counterclaims.
4. Build an argument map with evidence strength.
5. State what is known, what is merely plausible, and what would falsify the conclusion.
`, consentLine)) + "\n"
}

// HermesMemorySeed renders an initial MEMORY.md seed that defines memory boundaries without pretending to know the user.
func HermesMemorySeed(cfg config.StackConfig) string {
	return strings.TrimSpace(fmt.Sprintf(`# MANAX Memory Policy Seed

This file is an initial policy seed, not a dossier.

External domain: https://%s
Hermes home: %s
Workspace: %s

Memory rules:

- Store stable preferences, project constraints, recurring workflows, and explicit biographical facts only when consent is clear.
- Do not infer sensitive personal attributes from weak signals.
- Record provenance when possible: date, source file, conversation, email, or user statement.
- Prefer compact factual notes over narrative speculation.
- Mark stale facts when contradicted by newer evidence.
- Support removal on request.
- Treat frustration, urgency, confusion, fatigue, and similar audit-derived signals as transient support cues, not as character traits or exploitable weaknesses.
`, cfg.Security.Domain, cfg.Runtime.HermesHome, cfg.Runtime.WorkspaceDir)) + "\n"
}

// HermesConfig renders a conservative Hermes config overlay that enables memory while retaining command approval safety.
func HermesConfig(cfg config.StackConfig) string {
	return strings.TrimSpace(fmt.Sprintf(`memory:
  memory_enabled: true
  user_profile_enabled: true
  memory_char_limit: 6000
  user_char_limit: 4000

approvals:
  mode: smart

terminal:
  persistent_shell: true
  file_sync_enabled: true
  file_sync_max_mb: 100

skills:
  guard_agent_created: true
  config:
    manax:
      domain: %q
      workspace: %q
      gbrain_enabled: %t
`, cfg.Security.Domain, cfg.Runtime.WorkspaceDir, cfg.GBrain.Enabled)) + "\n"
}

// HermesProviderEnv renders non-browser provider variables for Hermes Agent's private .env file.
func HermesProviderEnv(cfg config.StackConfig, providerAPIKey string) string {
	lines := []string{
		"HERMES_INFERENCE_PROVIDER=" + dotenvValue(cfg.EffectiveHermesProvider()),
		"OPENAI_BASE_URL=" + dotenvValue(cfg.EffectiveModelBaseURL()),
		"OPENAI_MODEL=" + dotenvValue(cfg.ModelProvider.DefaultModel),
	}
	if cfg.ModelProvider.Provider == "google_ai_studio" && cfg.ModelProvider.LocalGatewayEnabled {
		lines = append(lines, "OPENAI_API_KEY="+dotenvValue(localGatewayAPIKey(cfg)))
	} else if providerAPIKey != "" {
		if cfg.ModelProvider.Provider == "openrouter" {
			lines = append(lines, "OPENROUTER_API_KEY="+dotenvValue(providerAPIKey))
		} else {
			lines = append(lines, "OPENAI_API_KEY="+dotenvValue(providerAPIKey))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// WebUIEnv renders the private .env file consumed by Hermes WebUI startup scripts.
func WebUIEnv(cfg config.StackConfig, password string) string {
	return strings.TrimSpace(fmt.Sprintf(`HERMES_HOME=%s
HERMES_CONFIG_PATH=%s
HERMES_WEBUI_AGENT_DIR=%s
HERMES_WEBUI_HOST=%s
HERMES_WEBUI_PORT=%d
HERMES_WEBUI_STATE_DIR=%s
HERMES_WEBUI_DEFAULT_WORKSPACE=%s
HERMES_WEBUI_PASSWORD=%s
HERMES_WEBUI_AUTO_INSTALL=1
HERMES_SKIP_CHMOD=1
`, dotenvValue(cfg.Runtime.HermesHome), dotenvValue(cfg.Runtime.HermesHome+"/config.yaml"), dotenvValue(cfg.HermesAgentDir()), dotenvValue(cfg.WebUIRuntimeHost()), cfg.WebUIRuntimePort(), dotenvValue(cfg.Runtime.HermesHome+"/webui"), dotenvValue(cfg.Runtime.WorkspaceDir), dotenvValue(password))) + "\n"
}

// Manifest renders a lightweight deployment manifest for diagnostics.
func Manifest(cfg config.StackConfig) string {
	return strings.TrimSpace(fmt.Sprintf(`domain=%s
service_user=%s
runtime_root=%s
hermes_home=%s
webui_public=http://%s:%d
webui_upstream=http://%s:%d
audit_log=%s
gbrain=http://%s:%d
model_provider=%s
model_base_url=%s
llm_gateway_attempts=%d
llm_gateway_max_request_bytes=%d
`, cfg.Security.Domain, cfg.Security.ServiceUser, cfg.Runtime.RuntimeRoot, cfg.Runtime.HermesHome, cfg.WebUI.Host, cfg.WebUI.Port, cfg.WebUIRuntimeHost(), cfg.WebUIRuntimePort(), cfg.Audit.LogFile, cfg.GBrain.Host, cfg.GBrain.Port, cfg.ModelProvider.Provider, cfg.EffectiveModelBaseURL(), cfg.ModelProvider.GatewayMaxAttempts, cfg.ModelProvider.GatewayMaxRequestBytes)) + "\n"
}

// localGatewayAPIKey returns a non-secret sentinel used only between Hermes and the private local LLM gateway.
func localGatewayAPIKey(cfg config.StackConfig) string {
	if cfg.ModelProvider.Provider == "google_ai_studio" && cfg.ModelProvider.LocalGatewayEnabled {
		return "manax-local-llm-gateway"
	}
	return ""
}

// dotenvValue formats a value for simple KEY=value dotenv files while preserving spaces and shell metacharacters.
func dotenvValue(value string) string {
	replacer := strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r", "\"", "\\\"")
	return "\"" + replacer.Replace(value) + "\""
}
