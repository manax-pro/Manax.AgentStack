package deployment

import (
	"encoding/csv"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

const (
	// StatusReady means the code surface, required environment handles, and durable evidence are present.
	StatusReady = "ready"
	// StatusPartial means the code surface exists, but deployment data, fixtures, or external sidecars are incomplete.
	StatusPartial = "partial"
	// StatusMissing means the capability cannot run live because required deployment configuration is absent.
	StatusMissing = "missing"
	// StatusBlocked means local policy gates intentionally prevent execution.
	StatusBlocked = "blocked"
)

// EnvRequirement describes one environment or vault-backed setting without exposing its value.
type EnvRequirement struct {
	// Name is the exact environment variable or deployment configuration key.
	Name string `json:"name"`
	// Secret reports whether the configured value must be treated as credential material.
	Secret bool `json:"secret"`
	// Required reports whether a live deployment must provide the variable for this capability.
	Required bool `json:"required"`
	// Configured reports whether the current process environment contains a non-empty value.
	Configured bool `json:"configured"`
	// Purpose explains why the variable exists.
	Purpose string `json:"purpose"`
}

// ReadinessItem describes one operator-facing deployment capability and its current evidence state.
type ReadinessItem struct {
	// Area groups the capability into finance, crypto, comms, media, wallet, webhook, accounting, or governance.
	Area string `json:"area"`
	// Capability is the short stable capability key.
	Capability string `json:"capability"`
	// Label is the human-readable capability name shown in the WebUI.
	Label string `json:"label"`
	// Status is ready, partial, missing, or blocked.
	Status string `json:"status"`
	// Utility ranks practical value for prioritization.
	Utility string `json:"utility"`
	// Risk ranks the regression or operational risk of enabling the capability.
	Risk string `json:"risk"`
	// EvidenceCount counts durable no-secret evidence rows or relevant workspace records.
	EvidenceCount int `json:"evidence_count"`
	// RequiredEnv lists deployment-side values needed by the capability.
	RequiredEnv []EnvRequirement `json:"required_env,omitempty"`
	// Findings lists concrete missing pieces or blocking policy facts.
	Findings []string `json:"findings,omitempty"`
	// NextAction gives the next precise deployment or implementation step.
	NextAction string `json:"next_action,omitempty"`
}

// LiveOperationCoverage reports whether every requested live operation class has a code path and deployment gate.
type LiveOperationCoverage struct {
	// Operation is the normalized operation family.
	Operation string `json:"operation"`
	// Providers lists direct providers or bridges that can handle the operation family.
	Providers []string `json:"providers"`
	// ContractCount counts active deployment adapter contracts that include the operation family.
	ContractCount int `json:"contract_count"`
	// FixtureCount counts recorded fixtures whose operation kind matches the operation family.
	FixtureCount int `json:"fixture_count"`
	// Ready reports whether both at least one provider path and at least one active contract exist.
	Ready bool `json:"ready"`
}

// ReadinessReport summarizes deployment readiness across live finance, crypto, communication, media, and accounting surfaces.
type ReadinessReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Summary stores count-by-status totals.
	Summary map[string]int `json:"summary"`
	// Items stores detailed readiness rows.
	Items []ReadinessItem `json:"items"`
	// LiveOperationCoverage stores coverage for the user's required high-impact live operation classes.
	LiveOperationCoverage []LiveOperationCoverage `json:"live_operation_coverage"`
	// OperatorNextActions stores deduplicated high-priority actions sorted by risk and utility.
	OperatorNextActions []string `json:"operator_next_actions"`
	// SafetyBoundary documents the non-secret boundary enforced by this project.
	SafetyBoundary []string `json:"safety_boundary"`
}

// BuildReadinessReport evaluates deployment-side readiness from current workspaces and process environment.
func BuildReadinessReport(cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) ReadinessReport {
	items := make([]ReadinessItem, 0, 32)
	items = append(items, buildLiveDirectItems(cryptoWorkspace)...)
	items = append(items, buildWebhookItems(cryptoWorkspace)...)
	items = append(items, buildWalletItems(cryptoWorkspace)...)
	items = append(items, buildCommunicationItems(commsWorkspace)...)
	items = append(items, buildMediaItems(mediaWorkspace, voice)...)
	items = append(items, buildTaxItems(cryptoWorkspace)...)
	coverage := buildLiveOperationCoverage(cryptoWorkspace)
	for _, row := range coverage {
		status := StatusPartial
		findings := []string{}
		if row.Ready {
			status = StatusReady
		} else {
			if len(row.Providers) == 0 {
				status = StatusMissing
				findings = append(findings, "no direct provider or deployment bridge advertises this operation")
			}
			if row.ContractCount == 0 {
				findings = append(findings, "no active deployment adapter contract covers this operation")
			}
			if row.FixtureCount == 0 {
				findings = append(findings, "no recorded provider fixture covers this operation")
			}
		}
		items = append(items, ReadinessItem{Area: "live_ops", Capability: "operation." + row.Operation, Label: "Live operation coverage: " + row.Operation, Status: status, Utility: "very_high", Risk: "high", EvidenceCount: row.FixtureCount, Findings: findings, NextAction: "Create or verify one active deployment adapter contract, then capture at least one redacted live/sandbox fixture for this operation."})
	}
	summary := map[string]int{}
	for _, item := range items {
		summary[item.Status]++
	}
	nextActions := buildOperatorNextActions(items)
	return ReadinessReport{GeneratedAt: now, Summary: summary, Items: items, LiveOperationCoverage: coverage, OperatorNextActions: nextActions, SafetyBoundary: []string{"Raw private keys, seed phrases, card data, SMTP passwords, Telegram API hashes, Telegram session files, provider API secrets, OAuth tokens, and webhook secrets must remain in env, vault, HSM/MPC, hardware-wallet, or deployment-owned sidecar processes.", "Manax workspaces store only redacted previews, digests, policy IDs, command evidence, lifecycle records, and reconciliation/tax evidence.", "High-risk merchant categories remain gated by deployment contracts, explicit category allowlists, terms, confirmation, and live execution switches."}}
}

// ExportEnvChecklistCSV emits the report's environment checklist as CSV for deployment review.
func ExportEnvChecklistCSV(report ReadinessReport) (string, error) {
	var b strings.Builder
	writer := csv.NewWriter(&b)
	if err := writer.Write([]string{"area", "capability", "env", "secret", "required", "configured", "purpose"}); err != nil {
		return "", err
	}
	for _, item := range report.Items {
		for _, req := range item.RequiredEnv {
			if err := writer.Write([]string{item.Area, item.Capability, req.Name, fmt.Sprint(req.Secret), fmt.Sprint(req.Required), fmt.Sprint(req.Configured), req.Purpose}); err != nil {
				return "", err
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func buildLiveDirectItems(workspace cryptoops.Workspace) []ReadinessItem {
	manifests := cryptoops.LiveDirectProviderManifests()
	items := make([]ReadinessItem, 0, len(manifests)+2)
	for _, manifest := range manifests {
		required := liveEnvRequirements(manifest.RequiredEnv, true)
		optional := liveEnvRequirements(manifest.OptionalEnv, false)
		envRows := append(required, optional...)
		missingRequired := missingEnv(envRows)
		contractCount := countContractsForProvider(workspace, manifest.Provider)
		fixtureCount := countFixturesForProvider(workspace, manifest.Provider)
		status := StatusReady
		findings := []string{}
		if len(missingRequired) > 0 {
			status = StatusMissing
			findings = append(findings, "missing required env: "+strings.Join(missingRequired, ", "))
		}
		if contractCount == 0 {
			if status == StatusReady {
				status = StatusPartial
			}
			findings = append(findings, "no active deployment adapter contract for provider")
		}
		if fixtureCount == 0 {
			if status == StatusReady {
				status = StatusPartial
			}
			findings = append(findings, "no recorded fixture for provider")
		}
		items = append(items, ReadinessItem{Area: "live_direct", Capability: "provider." + manifest.Provider, Label: "Direct provider: " + manifest.Provider, Status: status, Utility: "very_high", Risk: "high", EvidenceCount: fixtureCount, RequiredEnv: envRows, Findings: findings, NextAction: "Fill env/vault references, register an active deployment adapter contract, then run fixture capture for this provider."})
	}
	items = append(items, ReadinessItem{Area: "live_direct", Capability: "global.kill_switch", Label: "Global direct-live execution gate", Status: envStatus("MANAX_LIVE_DIRECT_EXECUTION"), Utility: "very_high", Risk: "high", RequiredEnv: []EnvRequirement{envReq("MANAX_LIVE_DIRECT_EXECUTION", false, true, "Exact value enabled permits direct provider HTTP submission after all local gates pass.")}, Findings: gateFinding("MANAX_LIVE_DIRECT_EXECUTION", "enabled")})
	items = append(items, ReadinessItem{Area: "live_direct", Capability: "high_risk.merchant_gate", Label: "Adult/casino/gambling merchant gate", Status: envStatus("MANAX_LIVE_HIGH_RISK_MERCHANTS"), Utility: "high", Risk: "high", RequiredEnv: []EnvRequirement{envReq("MANAX_LIVE_HIGH_RISK_MERCHANTS", false, true, "Exact value enabled permits high-risk merchant categories only when deployment contracts also allow them.")}, Findings: gateFinding("MANAX_LIVE_HIGH_RISK_MERCHANTS", "enabled")})
	return items
}

func buildWebhookItems(workspace cryptoops.Workspace) []ReadinessItem {
	profiles := cryptoops.ProviderWebhookVerifierBridgeProfiles()
	items := make([]ReadinessItem, 0, len(profiles)+2)
	items = append(items, ReadinessItem{Area: "webhooks", Capability: "stripe.local_verifier", Label: "Stripe local webhook verifier", Status: envStatus("MANAX_STRIPE_WEBHOOK_SECRET"), Utility: "high", Risk: "medium", EvidenceCount: len(workspace.ProviderWebhookVerifications), RequiredEnv: []EnvRequirement{envReq("MANAX_STRIPE_WEBHOOK_SECRET", true, true, "Stripe endpoint secret for raw-payload signature verification.")}, Findings: missingValueFinding("MANAX_STRIPE_WEBHOOK_SECRET")})
	for _, profile := range profiles {
		reqs := []EnvRequirement{envReq(profile.BridgeURLEnv, false, true, "Provider-specific webhook verifier bridge URL."), envReq(profile.BridgeTokenEnv, true, true, "Provider-specific webhook verifier bridge bearer token or equivalent secret reference.")}
		status := StatusReady
		findings := []string{}
		if len(missingEnv(reqs)) > 0 {
			status = StatusMissing
			findings = append(findings, "missing verifier bridge env: "+strings.Join(missingEnv(reqs), ", "))
		}
		items = append(items, ReadinessItem{Area: "webhooks", Capability: "verifier_bridge." + profile.Provider, Label: "Webhook verifier bridge: " + profile.Provider, Status: status, Utility: "high", Risk: "medium", EvidenceCount: len(workspace.ProviderWebhookVerifierBridgeDispatches), RequiredEnv: reqs, Findings: findings, NextAction: "Point the bridge URL/token at a deployment-owned verifier that uses provider production credentials or certificates."})
	}
	return items
}

func buildWalletItems(workspace cryptoops.Workspace) []ReadinessItem {
	items := []ReadinessItem{}
	walletBridgeReqs := []EnvRequirement{envReq("MANAX_WALLETCONNECT_BRIDGE_URL", false, true, "External WalletConnect or hardware-wallet bridge endpoint."), envReq("MANAX_WALLETCONNECT_BRIDGE_TOKEN", true, false, "Optional bridge bearer token."), envReq("MANAX_WALLET_BRIDGE_EXECUTION", false, true, "Exact value enabled permits wallet bridge submission after simulation and signing gates.")}
	status := StatusReady
	findings := []string{}
	if len(missingEnv(walletBridgeReqs[:1])) > 0 || os.Getenv("MANAX_WALLET_BRIDGE_EXECUTION") != "enabled" {
		status = StatusMissing
		findings = append(findings, "wallet bridge URL and MANAX_WALLET_BRIDGE_EXECUTION=enabled are required for live wallet bridge calls")
	}
	if len(workspace.WalletBroadcastPolicies) == 0 {
		if status == StatusReady {
			status = StatusPartial
		}
		findings = append(findings, "no wallet broadcast policy rows are registered")
	}
	items = append(items, ReadinessItem{Area: "wallet", Capability: "walletconnect.bridge", Label: "WalletConnect / hardware-wallet bridge", Status: status, Utility: "very_high", Risk: "medium", EvidenceCount: len(workspace.WalletBridgeDispatches), RequiredEnv: walletBridgeReqs, Findings: findings, NextAction: "Connect a deployment-owned bridge with chain simulation, gas, nonce, signing UX, and broadcast policy."})
	return items
}

func buildCommunicationItems(workspace comms.Workspace) []ReadinessItem {
	items := []ReadinessItem{}
	smtpEnv := []EnvRequirement{envReq("MANAX_SMTP_HOST", false, true, "SMTP host."), envReq("MANAX_SMTP_PORT", false, true, "SMTP port."), envReq("MANAX_SMTP_USERNAME", true, true, "SMTP username."), envReq("MANAX_SMTP_PASSWORD", true, true, "SMTP password or app token."), envReq("MANAX_SMTP_FROM", false, true, "Authorized From mailbox."), envReq("MANAX_COMMS_LIVE_EXECUTION", false, true, "Exact value enabled permits communication gateway live calls.")}
	items = append(items, readinessFromEnv("comms", "email.smtp_send", "SMTP outbound e-mail", "very_high", "medium", len(workspace.Dispatches), smtpEnv, "Configure SMTP and keep message archives enabled for all sent mail."))
	emailGatewayEnv := []EnvRequirement{envReq("MANAX_EMAIL_GATEWAY_URL", false, true, "Deployment-owned inbound e-mail gateway URL."), envReq("MANAX_EMAIL_GATEWAY_TOKEN", true, false, "Optional inbound gateway bearer token."), envReq("MANAX_COMMS_LIVE_EXECUTION", false, true, "Exact value enabled permits e-mail gateway polling.")}
	items = append(items, readinessFromEnv("comms", "email.receive_gateway", "Inbound e-mail gateway", "high", "medium", len(workspace.Messages), emailGatewayEnv, "Connect an inbound gateway that owns IMAP/OAuth/provider polling and returns redacted JSON."))
	telegramEnv := []EnvRequirement{envReq("MANAX_TELEGRAM_DRIVER_COMMAND", false, true, "MTProto driver command executed by cmd/manax-telegram-sidecar."), envReq("MANAX_TELEGRAM_SESSION_ROOT", true, true, "Private per-user Telegram session directory."), envReq("MANAX_TELEGRAM_API_ID", true, false, "Optional Telegram API id forwarded to the driver."), envReq("MANAX_TELEGRAM_API_HASH", true, false, "Optional Telegram API hash forwarded to the driver."), envReq("MANAX_TELEGRAM_SIDECAR_EXECUTION", false, true, "Exact value enabled permits sidecar submission after local gates.")}
	items = append(items, readinessFromEnv("comms", "telegram.sidecar", "Telegram MTProto send/search/join/read sidecar", "very_high", "medium", len(workspace.TelegramSidecarExecutions), telegramEnv, "Attach a real MTProto driver, isolate sessions per user, and keep flood-wait handling enabled."))
	if len(workspace.TelegramBridgePolicies) == 0 {
		items[len(items)-1].Status = StatusPartial
		items[len(items)-1].Findings = append(items[len(items)-1].Findings, "no Telegram bridge policy rows are registered")
	}
	return items
}

func buildMediaItems(workspace media.Workspace, voice media.VoiceReadiness) []ReadinessItem {
	items := []ReadinessItem{}
	uploadStatus := StatusReady
	findings := []string{}
	if strings.TrimSpace(voice.UploadRoot) == "" {
		uploadStatus = StatusMissing
		findings = append(findings, "media upload root is not configured")
	}
	items = append(items, ReadinessItem{Area: "media", Capability: "file_uploads", Label: "100 MiB local file/RAG storage", Status: uploadStatus, Utility: "very_high", Risk: "medium", EvidenceCount: len(workspace.Assets), Findings: findings, NextAction: "Keep uploaded bytes under a private server-side storage root and expose only metadata in the UI."})
	voiceEnv := []EnvRequirement{envReq("MANAX_ASR_COMMAND", false, true, "Deployment-owned ASR command, for example faster-whisper wrapper."), envReq("MANAX_VAD_COMMAND", false, true, "Deployment-owned VAD command."), envReq("MANAX_DIARIZATION_COMMAND", false, true, "Deployment-owned diarization command."), envReq("MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER", false, true, "Explicit worker execution acceptance phrase."), envReq("MANAX_OCR_COMMAND", false, false, "Optional OCR command for images."), envReq("MANAX_DOCUMENT_PARSER_COMMAND", false, false, "Optional PDF/Office parser command.")}
	voiceItem := readinessFromEnv("media", "voice.asr_vad_diarization", "Voice ASR/VAD/diarization pipeline", "very_high", "medium", len(workspace.ExtractionJobs), voiceEnv, "Install the ASR/VAD/diarization stack and keep the loudest-average-speech-stem speaker policy visible.")
	if !voice.WorkerEnabled {
		voiceItem.Status = StatusPartial
		voiceItem.Findings = append(voiceItem.Findings, "media extractor worker is not explicitly enabled")
	}
	items = append(items, voiceItem)
	ragStatus := StatusReady
	ragFindings := []string{}
	if len(workspace.RAGChunks) == 0 {
		ragStatus = StatusPartial
		ragFindings = append(ragFindings, "no RAG chunks have been built from uploaded/extracted assets")
	}
	items = append(items, ReadinessItem{Area: "media", Capability: "rag.index", Label: "Uploaded-file RAG index", Status: ragStatus, Utility: "very_high", Risk: "low", EvidenceCount: len(workspace.RAGChunks), Findings: ragFindings, NextAction: "Upload representative files, run extractors, approve chunks, and build lexical/dense indexes."})
	return items
}

func buildTaxItems(workspace cryptoops.Workspace) []ReadinessItem {
	profiles := cryptoops.JurisdictionSpecificTaxAdapterProfiles()
	status := StatusReady
	findings := []string{}
	if len(workspace.OpeningBalances) == 0 {
		status = StatusPartial
		findings = append(findings, "no opening balances have been imported")
	}
	if len(workspace.ProviderPnLAttributions)+len(workspace.PortfolioCashFlows) == 0 {
		status = StatusPartial
		findings = append(findings, "no PnL or cash-flow evidence rows exist yet")
	}
	return []ReadinessItem{{Area: "accounting", Capability: "tax.adapters", Label: "Jurisdiction-specific tax adapter profiles", Status: status, Utility: "high", Risk: "medium", EvidenceCount: len(profiles), Findings: findings, NextAction: "Choose jurisdiction-specific downstream tax adapters and validate their required columns against opening balances, fills, fees, rewards, and transfers."}}
}

func buildLiveOperationCoverage(workspace cryptoops.Workspace) []LiveOperationCoverage {
	operations := []string{cryptoops.LiveOperationPaymentCheckout, cryptoops.LiveOperationRemittance, cryptoops.LiveOperationExchangeOrder, cryptoops.LiveOperationWithdrawal, cryptoops.LiveOperationStakingTransaction, cryptoops.LiveOperationSmartContractCall}
	providersByOperation := map[string]map[string]struct{}{}
	for _, op := range operations {
		providersByOperation[op] = map[string]struct{}{}
	}
	for _, manifest := range cryptoops.LiveDirectProviderManifests() {
		for _, op := range manifest.OperationKinds {
			if providersByOperation[op] != nil {
				providersByOperation[op][manifest.Provider] = struct{}{}
			}
		}
	}
	coverage := make([]LiveOperationCoverage, 0, len(operations))
	for _, op := range operations {
		providers := keys(providersByOperation[op])
		contractCount := 0
		fixtureCount := 0
		for _, contract := range workspace.DeploymentAdapterContracts {
			if strings.EqualFold(contract.Status, "active") && listContains(contract.OperationKinds, op) {
				contractCount++
			}
		}
		for _, fixture := range workspace.ProviderRecordedFixtures {
			if strings.EqualFold(fixture.OperationKind, op) {
				fixtureCount++
			}
		}
		coverage = append(coverage, LiveOperationCoverage{Operation: op, Providers: providers, ContractCount: contractCount, FixtureCount: fixtureCount, Ready: len(providers) > 0 && contractCount > 0})
	}
	return coverage
}

func readinessFromEnv(area, capability, label, utility, risk string, evidenceCount int, envRows []EnvRequirement, nextAction string) ReadinessItem {
	missing := missingEnv(envRows)
	status := StatusReady
	findings := []string{}
	if len(missing) > 0 {
		status = StatusMissing
		findings = append(findings, "missing required env: "+strings.Join(missing, ", "))
	}
	for _, row := range envRows {
		if strings.HasSuffix(row.Name, "EXECUTION") && row.Required && os.Getenv(row.Name) != "enabled" {
			status = StatusPartial
			findings = append(findings, row.Name+" must equal enabled for live execution")
		}
	}
	return ReadinessItem{Area: area, Capability: capability, Label: label, Status: status, Utility: utility, Risk: risk, EvidenceCount: evidenceCount, RequiredEnv: envRows, Findings: findings, NextAction: nextAction}
}

func liveEnvRequirements(vars []cryptoops.LiveDirectEnvVariable, required bool) []EnvRequirement {
	out := make([]EnvRequirement, 0, len(vars))
	for _, variable := range vars {
		out = append(out, envReq(variable.Name, variable.Secret, required, variable.Purpose))
	}
	return out
}

func envReq(name string, secret bool, required bool, purpose string) EnvRequirement {
	return EnvRequirement{Name: name, Secret: secret, Required: required, Configured: strings.TrimSpace(os.Getenv(name)) != "", Purpose: purpose}
}

func missingEnv(rows []EnvRequirement) []string {
	missing := []string{}
	for _, row := range rows {
		if row.Required && !row.Configured {
			missing = append(missing, row.Name)
		}
	}
	sort.Strings(missing)
	return missing
}

func envStatus(name string) string {
	if strings.TrimSpace(os.Getenv(name)) == "enabled" {
		return StatusReady
	}
	if strings.TrimSpace(os.Getenv(name)) != "" {
		return StatusPartial
	}
	return StatusMissing
}

func gateFinding(name string, expected string) []string {
	if strings.TrimSpace(os.Getenv(name)) == expected {
		return nil
	}
	return []string{name + " must equal " + expected + " before live execution is permitted"}
}

func missingValueFinding(name string) []string {
	if strings.TrimSpace(os.Getenv(name)) == "" {
		return []string{name + " is not configured"}
	}
	return nil
}

func countContractsForProvider(workspace cryptoops.Workspace, provider string) int {
	count := 0
	for _, contract := range workspace.DeploymentAdapterContracts {
		if strings.EqualFold(contract.Provider, provider) && strings.EqualFold(contract.Status, "active") {
			count++
		}
	}
	return count
}

func countFixturesForProvider(workspace cryptoops.Workspace, provider string) int {
	count := 0
	for _, fixture := range workspace.ProviderRecordedFixtures {
		if strings.EqualFold(fixture.Provider, provider) {
			count++
		}
	}
	return count
}

func buildOperatorNextActions(items []ReadinessItem) []string {
	seen := map[string]struct{}{}
	actions := make([]string, 0, 16)
	for _, item := range items {
		if item.Status == StatusReady || strings.TrimSpace(item.NextAction) == "" {
			continue
		}
		key := item.Area + ": " + item.NextAction
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		actions = append(actions, key)
	}
	sort.Strings(actions)
	if len(actions) > 25 {
		return actions[:25]
	}
	return actions
}

func keys(values map[string]struct{}) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func listContains(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}
