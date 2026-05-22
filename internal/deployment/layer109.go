package deployment

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

const (
	// CapabilityClassLiveOperation marks high-impact payment, remittance, exchange, withdrawal, staking, and contract-call operation classes.
	CapabilityClassLiveOperation = "live_operation"
	// CapabilityClassCommunication marks e-mail and Telegram automation capability assertions.
	CapabilityClassCommunication = "communication"
	// CapabilityClassMedia marks uploaded-file, voice, ASR, VAD, diarization, and RAG capability assertions.
	CapabilityClassMedia = "media"
	// CapabilityClassGovernance marks control-plane, evidence, fixture, webhook, wallet, and tax governance assertions.
	CapabilityClassGovernance = "governance"
)

// CapabilityAssertion states whether a required Manax capability has code coverage, deployment readiness, and durable evidence.
type CapabilityAssertion struct {
	// Capability is the stable machine-readable assertion key.
	Capability string `json:"capability"`
	// Class groups assertions into live_operation, communication, media, or governance.
	Class string `json:"class"`
	// Required reports whether this assertion covers a feature explicitly required by the operator specification.
	Required bool `json:"required"`
	// CodeSurfacePresent reports whether the project exposes a route, provider manifest, bridge, or store model for the capability.
	CodeSurfacePresent bool `json:"code_surface_present"`
	// DeploymentReady reports whether the current environment and workspace evidence are sufficient for live use.
	DeploymentReady bool `json:"deployment_ready"`
	// EvidenceCount counts persisted no-secret rows relevant to this capability.
	EvidenceCount int `json:"evidence_count"`
	// Providers lists direct providers or bridge providers that implement the capability.
	Providers []string `json:"providers,omitempty"`
	// Routes lists WebUI or API surfaces that expose the capability.
	Routes []string `json:"routes,omitempty"`
	// Findings lists concrete missing pieces or operator warnings.
	Findings []string `json:"findings,omitempty"`
}

// DeploymentTask is one ordered operator task derived from the readiness report and workspace evidence.
type DeploymentTask struct {
	// ID is the stable task identifier used by UI filters and CSV exports.
	ID string `json:"id"`
	// Area groups the task into live, comms, media, wallet, webhook, accounting, or documentation.
	Area string `json:"area"`
	// Title is the concise operator-facing task label.
	Title string `json:"title"`
	// Utility is very_high, high, medium, or low and mirrors the user's prioritization model.
	Utility string `json:"utility"`
	// Risk is high, medium, or low and describes operational or regression risk.
	Risk string `json:"risk"`
	// Status is ready, partial, missing, or blocked.
	Status string `json:"status"`
	// Blocking reports whether dependent live features must not be enabled until this task is complete.
	Blocking bool `json:"blocking"`
	// DependsOn lists prerequisite task IDs when the order matters.
	DependsOn []string `json:"depends_on,omitempty"`
	// Actions lists precise implementation or deployment actions.
	Actions []string `json:"actions"`
	// AcceptanceCriteria lists conditions that should be true before the task is considered complete.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// EvidenceRoutes lists relevant API or UI routes for verification.
	EvidenceRoutes []string `json:"evidence_routes,omitempty"`
	// Environment contains no-secret env/vault handles that must be reviewed for this task.
	Environment []EnvRequirement `json:"environment,omitempty"`
}

// DeploymentExecutionPlan is a deterministic, no-secret plan for closing readiness gaps without inventing unavailable credentials.
type DeploymentExecutionPlan struct {
	// GeneratedAt is the UTC time when the plan was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Summary stores task and assertion counts.
	Summary map[string]int `json:"summary"`
	// Assertions confirms whether the required high-impact features are represented and deployment-ready.
	Assertions []CapabilityAssertion `json:"assertions"`
	// Tasks lists ordered deployment and implementation tasks.
	Tasks []DeploymentTask `json:"tasks"`
	// ContractTemplates lists no-secret deployment contract templates that operators can copy, fill, review, and submit.
	ContractTemplates []cryptoops.DeploymentAdapterContractRequest `json:"contract_templates"`
	// OperatorWarnings lists hard boundaries that should remain visible before enabling live execution.
	OperatorWarnings []string `json:"operator_warnings"`
}

// BuildDeploymentExecutionPlan creates an operator plan from the readiness report and the latest no-secret workspaces.
func BuildDeploymentExecutionPlan(report ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) DeploymentExecutionPlan {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	assertions := BuildCapabilityAssertions(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice)
	tasks := buildDeploymentTasks(report, assertions)
	summary := map[string]int{"tasks": len(tasks), "assertions": len(assertions)}
	for _, task := range tasks {
		summary["task_"+task.Status]++
		if task.Blocking {
			summary["blocking_tasks"]++
		}
	}
	for _, assertion := range assertions {
		if assertion.CodeSurfacePresent {
			summary["assertion_code_present"]++
		}
		if assertion.DeploymentReady {
			summary["assertion_deployment_ready"]++
		}
		if assertion.Required && !assertion.CodeSurfacePresent {
			summary["required_code_missing"]++
		}
	}
	return DeploymentExecutionPlan{
		GeneratedAt:       now,
		Summary:           summary,
		Assertions:        assertions,
		Tasks:             tasks,
		ContractTemplates: BuildDeploymentAdapterContractTemplates(now),
		OperatorWarnings: []string{
			"Do not store raw provider secrets, Telegram session files, SMTP passwords, card data, private keys, seed phrases, OAuth tokens, or webhook secrets in Manax workspaces or browser storage.",
			"Treat generated contract templates as needs_review scaffolding until deployment-owned KYC, region, sanctions, merchant-category, custody, fee, withdrawal, signer, and liability policies are filled and approved.",
			"Run recorded fixture capture and provider webhook verification in sandbox before enabling live production execution gates.",
		},
	}
}

// BuildCapabilityAssertions verifies that the operator-required live, communication, media, and governance features are represented.
func BuildCapabilityAssertions(report ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness) []CapabilityAssertion {
	assertions := make([]CapabilityAssertion, 0, 24)
	coverageByOperation := map[string]LiveOperationCoverage{}
	for _, row := range report.LiveOperationCoverage {
		coverageByOperation[row.Operation] = row
	}
	for _, operation := range []string{cryptoops.LiveOperationPaymentCheckout, cryptoops.LiveOperationRemittance, cryptoops.LiveOperationExchangeOrder, cryptoops.LiveOperationWithdrawal, cryptoops.LiveOperationStakingTransaction, cryptoops.LiveOperationSmartContractCall} {
		row := coverageByOperation[operation]
		findings := []string{}
		if len(row.Providers) == 0 {
			findings = append(findings, "no provider manifest or bridge advertises this operation")
		}
		if row.ContractCount == 0 {
			findings = append(findings, "no active deployment adapter contract covers this operation")
		}
		if row.FixtureCount == 0 {
			findings = append(findings, "no recorded fixture exists for this operation")
		}
		assertions = append(assertions, CapabilityAssertion{Capability: operation, Class: CapabilityClassLiveOperation, Required: true, CodeSurfacePresent: len(row.Providers) > 0, DeploymentReady: row.Ready && row.FixtureCount > 0, EvidenceCount: row.FixtureCount, Providers: row.Providers, Routes: []string{"/manax/live/direct", "/manax/live/operations", "/manax/deployment"}, Findings: findings})
	}
	assertions = append(assertions,
		CapabilityAssertion{Capability: "email_send", Class: CapabilityClassCommunication, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "comms", "email.smtp_send"), EvidenceCount: len(commsWorkspace.Dispatches), Routes: []string{"/manax/comms", "/manax/api/comms/dispatch"}, Findings: readinessFindings(report, "comms", "email.smtp_send")},
		CapabilityAssertion{Capability: "email_receive", Class: CapabilityClassCommunication, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "comms", "email.receive_gateway"), EvidenceCount: len(commsWorkspace.Messages), Routes: []string{"/manax/comms", "/manax/api/comms/dispatch"}, Findings: readinessFindings(report, "comms", "email.receive_gateway")},
		CapabilityAssertion{Capability: "telegram_send_search_join_read", Class: CapabilityClassCommunication, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "comms", "telegram.sidecar"), EvidenceCount: len(commsWorkspace.TelegramSidecarExecutions) + len(commsWorkspace.TelegramSubscriptions), Routes: []string{"/manax/comms", "/manax/live/sidecars", "/manax/api/comms/telegram-sidecar"}, Findings: readinessFindings(report, "comms", "telegram.sidecar")},
		CapabilityAssertion{Capability: "uploaded_file_storage", Class: CapabilityClassMedia, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "media", "file_uploads"), EvidenceCount: len(mediaWorkspace.Assets), Routes: []string{"/manax/media", "/manax/api/media/assets"}, Findings: readinessFindings(report, "media", "file_uploads")},
		CapabilityAssertion{Capability: "voice_asr_vad_diarization", Class: CapabilityClassMedia, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "media", "voice.asr_vad_diarization") && voice.ASRConfigured && voice.VADConfigured && voice.DiarizationConfigured, EvidenceCount: len(mediaWorkspace.ExtractionJobs), Routes: []string{"/manax/media", "/manax/api/media/voice-readiness"}, Findings: readinessFindings(report, "media", "voice.asr_vad_diarization")},
		CapabilityAssertion{Capability: "uploaded_file_rag", Class: CapabilityClassMedia, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "media", "rag.index"), EvidenceCount: len(mediaWorkspace.RAGChunks), Routes: []string{"/manax/media/rag", "/manax/api/media/rag-index"}, Findings: readinessFindings(report, "media", "rag.index")},
		CapabilityAssertion{Capability: "provider_webhook_verification", Class: CapabilityClassGovernance, Required: true, CodeSurfacePresent: true, DeploymentReady: len(cryptoWorkspace.ProviderWebhookVerifications)+len(cryptoWorkspace.ProviderWebhookVerifierBridgeDispatches) > 0, EvidenceCount: len(cryptoWorkspace.ProviderWebhookVerifications) + len(cryptoWorkspace.ProviderWebhookVerifierBridgeDispatches), Routes: []string{"/manax/live/sidecars", "/manax/api/live/webhook-verify", "/manax/api/live/webhook-verifier-bridge"}, Findings: emptyEvidenceFinding(len(cryptoWorkspace.ProviderWebhookVerifications)+len(cryptoWorkspace.ProviderWebhookVerifierBridgeDispatches), "no webhook verification evidence has been recorded yet")},
		CapabilityAssertion{Capability: "walletconnect_hardware_signer_bridge", Class: CapabilityClassGovernance, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "wallet", "walletconnect.bridge"), EvidenceCount: len(cryptoWorkspace.WalletBridgeDispatches), Routes: []string{"/manax/live/sidecars", "/manax/api/live/wallet-bridge"}, Findings: readinessFindings(report, "wallet", "walletconnect.bridge")},
		CapabilityAssertion{Capability: "tax_accounting_exports", Class: CapabilityClassGovernance, Required: true, CodeSurfacePresent: true, DeploymentReady: readinessItemReady(report, "accounting", "tax.adapters"), EvidenceCount: len(cryptoWorkspace.OpeningBalances) + len(cryptoWorkspace.ProviderPnLAttributions) + len(cryptoWorkspace.PortfolioCashFlows), Routes: []string{"/manax/live/operations", "/manax/api/crypto/tax-lot-export-profile"}, Findings: readinessFindings(report, "accounting", "tax.adapters")},
	)
	sort.SliceStable(assertions, func(left int, right int) bool {
		if assertions[left].Class != assertions[right].Class {
			return assertions[left].Class < assertions[right].Class
		}
		return assertions[left].Capability < assertions[right].Capability
	})
	return assertions
}

// BuildDeploymentAdapterContractTemplates returns no-secret contract scaffolding for supported providers and bridges.
func BuildDeploymentAdapterContractTemplates(now time.Time) []cryptoops.DeploymentAdapterContractRequest {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	manifests := cryptoops.LiveDirectProviderManifests()
	templates := make([]cryptoops.DeploymentAdapterContractRequest, 0, len(manifests)+1)
	for _, manifest := range manifests {
		templates = append(templates, contractTemplateFromManifest(manifest, false))
	}
	templates = append(templates, cryptoops.DeploymentAdapterContractRequest{
		ID:                         "template-high-risk-checkout-generic-bridge",
		Status:                     "needs_review",
		AdapterKind:                cryptoops.AdapterKindPaymentProvider,
		Provider:                   cryptoops.LiveDirectProviderGenericBridge,
		Environment:                "production",
		OperationKinds:             []string{cryptoops.LiveOperationPaymentCheckout},
		Countries:                  []string{"DEPLOYMENT_REVIEW_REQUIRED"},
		MerchantCategories:         []string{"ecommerce", "subscriptions", "tickets", "gaming"},
		HighRiskMerchantCategories: []string{"adult", "casino", "gambling", "betting"},
		AssetAllowlist:             []string{"USD", "EUR", "BTC", "USDT"},
		EndpointReference:          "env:MANAX_GENERIC_LIVE_ADAPTER_URL",
		CredentialReference:        "env:MANAX_GENERIC_LIVE_ADAPTER_TOKEN",
		WebhookSecretReference:     "env:MANAX_GENERIC_WEBHOOK_SECRET",
		KYCPolicyID:                "kyc:deployment-review-required",
		RegionPolicyID:             "region:deployment-review-required",
		SanctionsPolicyID:          "sanctions:deployment-review-required",
		MerchantCategoryPolicyID:   "merchant-category:high-risk-review-required",
		CustodyBoundaryID:          "custody:provider-custodied-or-external",
		FeeModelID:                 "fee:deployment-review-required",
		WithdrawalPolicyID:         "withdrawal:payout-review-required",
		ExternalSignerID:           "signer:external-or-provider-managed",
		LiabilityModelID:           "liability:operator-accepted-required",
		RecordedFixtureSetID:       "fixture-set:required-before-active",
		Notes:                      "Template only. Keep status needs_review until provider terms, merchant-category policy, age/region controls, sanctions screening, and chargeback handling are reviewed.",
	})
	sort.SliceStable(templates, func(left int, right int) bool { return templates[left].ID < templates[right].ID })
	return templates
}

// ExportDeploymentPlanMarkdown converts the execution plan into a compact operator runbook.
func ExportDeploymentPlanMarkdown(plan DeploymentExecutionPlan) string {
	var b strings.Builder
	b.WriteString("# Manax deployment execution plan\n\n")
	b.WriteString("Generated: ")
	b.WriteString(plan.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\n## Summary\n\n")
	keys := make([]string, 0, len(plan.Summary))
	for key := range plan.Summary {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		b.WriteString("- ")
		b.WriteString(key)
		b.WriteString(": ")
		b.WriteString(fmt.Sprint(plan.Summary[key]))
		b.WriteByte('\n')
	}
	b.WriteString("\n## Capability assertions\n\n")
	for _, assertion := range plan.Assertions {
		b.WriteString("- ")
		b.WriteString(assertion.Capability)
		b.WriteString(" - code=")
		b.WriteString(fmt.Sprint(assertion.CodeSurfacePresent))
		b.WriteString(", deployment=")
		b.WriteString(fmt.Sprint(assertion.DeploymentReady))
		if len(assertion.Findings) > 0 {
			b.WriteString(", findings=")
			b.WriteString(strings.Join(assertion.Findings, "; "))
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n## Ordered tasks\n\n")
	for _, task := range plan.Tasks {
		b.WriteString("### ")
		b.WriteString(task.ID)
		b.WriteString(" - ")
		b.WriteString(task.Title)
		b.WriteString("\n\n")
		b.WriteString("Status: ")
		b.WriteString(task.Status)
		b.WriteString("; utility: ")
		b.WriteString(task.Utility)
		b.WriteString("; risk: ")
		b.WriteString(task.Risk)
		b.WriteString("; blocking: ")
		b.WriteString(fmt.Sprint(task.Blocking))
		b.WriteString("\n\nActions:\n")
		for _, action := range task.Actions {
			b.WriteString("- ")
			b.WriteString(action)
			b.WriteByte('\n')
		}
		b.WriteString("\nAcceptance criteria:\n")
		for _, criterion := range task.AcceptanceCriteria {
			b.WriteString("- ")
			b.WriteString(criterion)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	b.WriteString("## Operator warnings\n\n")
	for _, warning := range plan.OperatorWarnings {
		b.WriteString("- ")
		b.WriteString(warning)
		b.WriteByte('\n')
	}
	return b.String()
}

// ExportDeploymentTasksCSV emits the ordered task list in spreadsheet-friendly CSV form.
func ExportDeploymentTasksCSV(plan DeploymentExecutionPlan) (string, error) {
	var b strings.Builder
	writer := csv.NewWriter(&b)
	if err := writer.Write([]string{"id", "area", "title", "status", "utility", "risk", "blocking", "actions", "acceptance_criteria", "routes"}); err != nil {
		return "", err
	}
	for _, task := range plan.Tasks {
		if err := writer.Write([]string{task.ID, task.Area, task.Title, task.Status, task.Utility, task.Risk, fmt.Sprint(task.Blocking), strings.Join(task.Actions, " | "), strings.Join(task.AcceptanceCriteria, " | "), strings.Join(task.EvidenceRoutes, " | ")}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return b.String(), nil
}

func buildDeploymentTasks(report ReadinessReport, assertions []CapabilityAssertion) []DeploymentTask {
	tasks := make([]DeploymentTask, 0, len(report.Items)+8)
	for _, item := range report.Items {
		if item.Status == StatusReady {
			continue
		}
		tasks = append(tasks, taskFromReadinessItem(item))
	}
	for _, assertion := range assertions {
		if assertion.CodeSurfacePresent {
			continue
		}
		tasks = append(tasks, DeploymentTask{ID: "missing-code-" + safeID(assertion.Capability), Area: assertion.Class, Title: "Implement required code surface for " + assertion.Capability, Utility: "very_high", Risk: "high", Status: StatusMissing, Blocking: true, Actions: []string{"Add an explicit provider manifest, API route, WebUI panel, or sidecar protocol for this capability.", "Add tests that verify the route and readiness assertion."}, AcceptanceCriteria: []string{"Capability assertion reports code_surface_present=true.", "go test ./... passes."}, EvidenceRoutes: assertion.Routes})
	}
	tasks = append(tasks, DeploymentTask{ID: "godoc-audit-next-batch", Area: "documentation", Title: "Continue GoDoc batch audit for audit, people, knowledgegraph, and media packages", Utility: "medium", Risk: "low", Status: StatusPartial, Blocking: false, Actions: []string{"Review exported and private types that carry durable domain meaning.", "Replace low-information comments with comments that describe evidence boundaries, invariants, and operational constraints.", "Avoid comments that merely repeat identifiers."}, AcceptanceCriteria: []string{"New or modified exported Go identifiers have package-appropriate comments.", "Private fields added in this layer carry useful comments.", "go test ./... passes."}, EvidenceRoutes: []string{"/manax/coverage"}})
	sort.SliceStable(tasks, func(left int, right int) bool {
		if tasks[left].Blocking != tasks[right].Blocking {
			return tasks[left].Blocking
		}
		if severityRank(tasks[left].Status) != severityRank(tasks[right].Status) {
			return severityRank(tasks[left].Status) > severityRank(tasks[right].Status)
		}
		if utilityRank(tasks[left].Utility) != utilityRank(tasks[right].Utility) {
			return utilityRank(tasks[left].Utility) > utilityRank(tasks[right].Utility)
		}
		if riskRank(tasks[left].Risk) != riskRank(tasks[right].Risk) {
			return riskRank(tasks[left].Risk) > riskRank(tasks[right].Risk)
		}
		return tasks[left].ID < tasks[right].ID
	})
	return tasks
}

func taskFromReadinessItem(item ReadinessItem) DeploymentTask {
	actions := []string{}
	if len(item.RequiredEnv) > 0 {
		actions = append(actions, "Fill the required env/vault handles listed for this capability without copying secret values into Manax workspaces.")
	}
	if strings.TrimSpace(item.NextAction) != "" {
		actions = append(actions, item.NextAction)
	}
	if len(actions) == 0 {
		actions = append(actions, "Resolve the readiness findings for this capability and re-run /manax/deployment.")
	}
	criteria := []string{"Readiness item reports status=ready.", "No blocker finding remains for this capability."}
	if item.EvidenceCount == 0 && (item.Area == "live_direct" || item.Area == "live_ops" || item.Area == "webhooks") {
		criteria = append(criteria, "At least one redacted fixture, dispatch, verification, or lifecycle evidence row exists.")
	}
	return DeploymentTask{ID: safeID(item.Area + "-" + item.Capability), Area: item.Area, Title: item.Label, Utility: item.Utility, Risk: item.Risk, Status: item.Status, Blocking: item.Risk == "high" || item.Area == "live_ops" || item.Area == "live_direct", Actions: actions, AcceptanceCriteria: criteria, EvidenceRoutes: []string{"/manax/deployment", "/manax/coverage"}, Environment: item.RequiredEnv}
}

func contractTemplateFromManifest(manifest cryptoops.LiveDirectProviderManifest, highRisk bool) cryptoops.DeploymentAdapterContractRequest {
	endpoint := firstReference(manifest.OptionalEnv, false)
	if endpoint == "" {
		endpoint = firstReference(manifest.RequiredEnv, false)
	}
	if endpoint == "" {
		endpoint = "env:" + strings.ToUpper(strings.ReplaceAll(manifest.Provider, "-", "_")) + "_ADAPTER_URL"
	}
	credential := firstReference(manifest.RequiredEnv, true)
	if credential == "" {
		credential = firstReference(manifest.OptionalEnv, true)
	}
	if credential == "" {
		credential = "vault:" + manifest.Provider + "_credential"
	}
	merchantCategories := []string{}
	if manifest.AdapterKind == cryptoops.AdapterKindPaymentProvider {
		merchantCategories = []string{"ecommerce", "subscriptions", "tickets", "saas", "gaming"}
	}
	highRiskCategories := []string{}
	if highRisk {
		highRiskCategories = []string{"adult", "casino", "gambling", "betting"}
	}
	return cryptoops.DeploymentAdapterContractRequest{ID: "template-" + manifest.Provider + "-" + manifest.AdapterKind, Status: "needs_review", AdapterKind: manifest.AdapterKind, Provider: manifest.Provider, Environment: "sandbox", OperationKinds: append([]string{}, manifest.OperationKinds...), Countries: []string{"DEPLOYMENT_REVIEW_REQUIRED"}, MerchantCategories: merchantCategories, HighRiskMerchantCategories: highRiskCategories, AssetAllowlist: []string{"USD", "EUR", "BTC", "USDT", "LTC", "TLT"}, EndpointReference: endpoint, CredentialReference: credential, WebhookSecretReference: webhookReferenceForProvider(manifest.Provider), KYCPolicyID: "kyc:deployment-review-required", RegionPolicyID: "region:deployment-review-required", SanctionsPolicyID: "sanctions:deployment-review-required", MerchantCategoryPolicyID: "merchant-category:deployment-review-required", CustodyBoundaryID: custodyBoundaryForAdapter(manifest.AdapterKind), FeeModelID: "fee:deployment-review-required", WithdrawalPolicyID: "withdrawal:deployment-review-required", ExternalSignerID: externalSignerForAdapter(manifest.AdapterKind), LiabilityModelID: "liability:operator-accepted-required", RecordedFixtureSetID: "fixture-set:required-before-active", LiveSandboxProbeID: "sandbox-probe:required-before-production", Notes: "Generated no-secret template. Replace policy IDs and references with reviewed deployment values before setting status active."}
}

func firstReference(vars []cryptoops.LiveDirectEnvVariable, secret bool) string {
	for _, variable := range vars {
		if variable.Secret == secret && strings.TrimSpace(variable.ExampleReference) != "" {
			return variable.ExampleReference
		}
	}
	return ""
}

func webhookReferenceForProvider(provider string) string {
	switch provider {
	case cryptoops.LiveDirectProviderStripe:
		return "env:MANAX_STRIPE_WEBHOOK_SECRET"
	case cryptoops.LiveDirectProviderGenericBridge:
		return "env:MANAX_GENERIC_WEBHOOK_SECRET"
	default:
		return "vault:" + provider + "_webhook_secret"
	}
}

func custodyBoundaryForAdapter(adapterKind string) string {
	switch adapterKind {
	case cryptoops.AdapterKindWalletSigner, cryptoops.AdapterKindSmartContract:
		return "custody:external-signer-noncustodial"
	case cryptoops.AdapterKindExchange:
		return "custody:exchange-custodied-reviewed"
	default:
		return "custody:provider-or-external-reviewed"
	}
}

func externalSignerForAdapter(adapterKind string) string {
	if adapterKind == cryptoops.AdapterKindWalletSigner || adapterKind == cryptoops.AdapterKindSmartContract {
		return "signer:walletconnect-or-hardware-bridge-required"
	}
	return "signer:provider-managed-or-not-applicable"
}

func readinessItemReady(report ReadinessReport, area string, capability string) bool {
	for _, item := range report.Items {
		if item.Area == area && item.Capability == capability {
			return item.Status == StatusReady
		}
	}
	return false
}

func readinessFindings(report ReadinessReport, area string, capability string) []string {
	for _, item := range report.Items {
		if item.Area == area && item.Capability == capability {
			return append([]string{}, item.Findings...)
		}
	}
	return []string{"readiness item was not found in the cross-domain report"}
}

func emptyEvidenceFinding(count int, message string) []string {
	if count > 0 {
		return nil
	}
	return []string{message}
}

func safeID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	lastDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func severityRank(status string) int {
	switch status {
	case StatusBlocked:
		return 4
	case StatusMissing:
		return 3
	case StatusPartial:
		return 2
	case StatusReady:
		return 1
	default:
		return 0
	}
}

func utilityRank(utility string) int {
	switch utility {
	case "very_high":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}

func riskRank(risk string) int {
	switch risk {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}
