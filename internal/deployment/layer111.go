package deployment

import (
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
	// ActivationGateStatusPass means a control has enough local no-secret evidence to allow the next stage.
	ActivationGateStatusPass = "pass"
	// ActivationGateStatusWarn means a control has a usable code surface but is missing non-blocking evidence.
	ActivationGateStatusWarn = "warn"
	// ActivationGateStatusBlock means a control must stop live activation until the listed blockers are resolved.
	ActivationGateStatusBlock = "block"
)

// LiveOperationActivationReview is the pre-execution decision for one high-impact live operation family.
type LiveOperationActivationReview struct {
	// Operation is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	Operation string `json:"operation"`
	// Status is pass, warn, or block for this operation family.
	Status string `json:"status"`
	// CodeSurfacePresent reports whether at least one provider manifest advertises the operation.
	CodeSurfacePresent bool `json:"code_surface_present"`
	// DeploymentReadyFromReport preserves the prior readiness report judgement for cross-checking.
	DeploymentReadyFromReport bool `json:"deployment_ready_from_report"`
	// ExternalDispatchAllowed reports whether Manax should allow a live adapter handoff for this operation now.
	ExternalDispatchAllowed bool `json:"external_dispatch_allowed"`
	// Providers lists provider manifests that advertise this operation.
	Providers []string `json:"providers,omitempty"`
	// ActiveContractIDs lists active deployment adapter contracts covering this operation.
	ActiveContractIDs []string `json:"active_contract_ids,omitempty"`
	// FixtureIDs lists active or accepted recorded fixture identifiers covering this operation.
	FixtureIDs []string `json:"fixture_ids,omitempty"`
	// WalletPolicyIDs lists active wallet broadcast policies relevant to withdrawal, staking, or smart-contract handoff.
	WalletPolicyIDs []string `json:"wallet_policy_ids,omitempty"`
	// BlockingControls lists exact blockers that prevent external dispatch.
	BlockingControls []string `json:"blocking_controls,omitempty"`
	// Warnings lists non-blocking deployment or UX warnings.
	Warnings []string `json:"warnings,omitempty"`
	// AcceptanceCriteria lists the observable requirements for moving this operation to pass.
	AcceptanceCriteria []string `json:"acceptance_criteria,omitempty"`
}

// ActivationControlReview is a cross-cutting activation gate shared by live operations or sidecar workflows.
type ActivationControlReview struct {
	// ID is a stable machine-readable gate identifier used by the UI and Markdown export.
	ID string `json:"id"`
	// Area groups the gate into finance, crypto, comms, media, webhook, custody, audit, or UI.
	Area string `json:"area"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Utility ranks the practical value of resolving this gate.
	Utility string `json:"utility"`
	// Risk ranks operational, legal, financial, privacy, or regression exposure.
	Risk string `json:"risk"`
	// Label is the operator-facing gate name.
	Label string `json:"label"`
	// EvidenceCount counts relevant durable no-secret rows or environment handles.
	EvidenceCount int `json:"evidence_count"`
	// RequiredEnv lists no-secret environment handles needed by this gate.
	RequiredEnv []EnvRequirement `json:"required_env,omitempty"`
	// Findings lists blockers, warnings, and local observations.
	Findings []string `json:"findings,omitempty"`
	// AcceptanceCriteria lists objective pass conditions for this gate.
	AcceptanceCriteria []string `json:"acceptance_criteria,omitempty"`
}

// OperatorImplementationSlice describes one safe implementation batch that remains useful without pretending live provider access exists.
type OperatorImplementationSlice struct {
	// ID is the stable batch identifier.
	ID string `json:"id"`
	// Area is the subsystem that owns the batch.
	Area string `json:"area"`
	// Utility ranks expected benefit.
	Utility string `json:"utility"`
	// Risk ranks regression and operational risk.
	Risk string `json:"risk"`
	// Objective describes the engineering outcome.
	Objective string `json:"objective"`
	// CandidateFiles lists representative files or packages affected by the batch.
	CandidateFiles []string `json:"candidate_files"`
	// AcceptanceCriteria lists the tests or observable gates that define completion.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// RegressionRisks lists concrete failure modes to test before release.
	RegressionRisks []string `json:"regression_risks"`
}

// OperatorActivationReport is the final no-secret activation view that can be checked before enabling live providers.
type OperatorActivationReport struct {
	// GeneratedAt is the UTC time when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that added the report.
	Layer string `json:"layer"`
	// Summary stores count-by-status totals and high-level evidence counters.
	Summary map[string]int `json:"summary"`
	// LiveOperations stores one activation decision per high-impact live operation family.
	LiveOperations []LiveOperationActivationReview `json:"live_operations"`
	// Controls stores cross-cutting activation gates for sidecars, media, custody, webhooks, audit, and UI.
	Controls []ActivationControlReview `json:"controls"`
	// ImplementationSlices lists safe next implementation batches with utility and regression risk.
	ImplementationSlices []OperatorImplementationSlice `json:"implementation_slices"`
	// ProhibitedShortcuts lists implementation approaches that must remain rejected in this generic repository.
	ProhibitedShortcuts []string `json:"prohibited_shortcuts"`
	// UIHardeningActions lists concrete UI improvements that are still useful after the dossier layer.
	UIHardeningActions []string `json:"ui_hardening_actions"`
}

// BuildOperatorActivationReport builds a deterministic activation-gate report from readiness, workspaces, and current environment state.
func BuildOperatorActivationReport(report ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) OperatorActivationReport {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	operations := buildLiveOperationActivationReviews(report, cryptoWorkspace)
	controls := buildActivationControlReviews(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice)
	summary := map[string]int{"live_operations": len(operations), "controls": len(controls), "implementation_slices": len(operatorImplementationSlices())}
	for _, operation := range operations {
		summary["operation_"+operation.Status]++
		if operation.ExternalDispatchAllowed {
			summary["operation_external_dispatch_allowed"]++
		}
	}
	for _, control := range controls {
		summary["control_"+control.Status]++
	}
	return OperatorActivationReport{
		GeneratedAt:          now,
		Layer:                "layer111_operator_activation_gates",
		Summary:              summary,
		LiveOperations:       operations,
		Controls:             controls,
		ImplementationSlices: operatorImplementationSlices(),
		ProhibitedShortcuts: []string{
			"Do not store raw private keys, seed phrases, Telegram session files, SMTP passwords, card data, provider API secrets, OAuth tokens, or webhook secrets in JSON workspaces, browser storage, logs, fixtures, or exported reports.",
			"Do not mark generic live payments, high-risk checkout, remittance, withdrawals, staking, exchange order placement, or smart-contract signing as production-ready without active deployment contracts, recorded fixtures, reviewed policy IDs, and enabled execution gates.",
			"Do not implement exchange-specific signing directly in the generic archive when provider terms, regional availability, KYC status, nonce semantics, precision filters, and liability boundaries are deployment-owned.",
			"Do not let the agent infer hidden emotional state, professional capacity, social ties, or intentions as immutable truth; all such records must remain provenance-labeled, reviewable, and deletable.",
		},
		UIHardeningActions: []string{
			"Add a single activation-gates page beside the existing execution plan and dossier so operators do not infer live readiness from code-surface coverage.",
			"Expose a disabled-state reason beside every Apply, Join, Send, Withdraw, Stake, Place order, and Sign control.",
			"Add evidence drill-down links from strategy rows to portfolio snapshots, fills, fee rows, rate-limit assumptions, and drawdown kill-switch events.",
			"Keep communication archives collapsed by default, with explicit filters for e-mail, Telegram peer, channel, group, command trigger, and agent-authored messages.",
			"Keep media/RAG asset deletion and re-indexing in the same page that shows extraction jobs, transcripts, OCR/document-parser readiness, and approved chunks.",
		},
	}
}

// ExportOperatorActivationReportMarkdown converts the activation report into a compact runbook for deployment review.
func ExportOperatorActivationReportMarkdown(report OperatorActivationReport) string {
	var b strings.Builder
	b.WriteString("# Manax operator activation gates\n\n")
	b.WriteString("Generated: ")
	b.WriteString(report.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(report.Layer)
	b.WriteString("\n\n## Summary\n\n")
	writeIntMap(&b, report.Summary)
	b.WriteString("\n## Live operation gates\n\n")
	for _, operation := range report.LiveOperations {
		b.WriteString("### ")
		b.WriteString(operation.Operation)
		b.WriteString("\n\n")
		b.WriteString("Status: ")
		b.WriteString(operation.Status)
		b.WriteString("; external dispatch allowed: ")
		b.WriteString(fmt.Sprint(operation.ExternalDispatchAllowed))
		b.WriteString("; report-ready: ")
		b.WriteString(fmt.Sprint(operation.DeploymentReadyFromReport))
		b.WriteString("\n\n")
		writeMarkdownList(&b, "Providers", operation.Providers)
		writeMarkdownList(&b, "Active contracts", operation.ActiveContractIDs)
		writeMarkdownList(&b, "Fixtures", operation.FixtureIDs)
		writeMarkdownList(&b, "Wallet policies", operation.WalletPolicyIDs)
		writeMarkdownList(&b, "Blocking controls", operation.BlockingControls)
		writeMarkdownList(&b, "Warnings", operation.Warnings)
		writeMarkdownList(&b, "Acceptance criteria", operation.AcceptanceCriteria)
	}
	b.WriteString("\n## Cross-cutting controls\n\n")
	for _, control := range report.Controls {
		b.WriteString("### ")
		b.WriteString(control.ID)
		b.WriteString("\n\n")
		b.WriteString("Status: ")
		b.WriteString(control.Status)
		b.WriteString("; utility: ")
		b.WriteString(control.Utility)
		b.WriteString("; risk: ")
		b.WriteString(control.Risk)
		b.WriteString("; evidence: ")
		b.WriteString(fmt.Sprint(control.EvidenceCount))
		b.WriteString("\n\n")
		b.WriteString(control.Label)
		b.WriteString("\n\n")
		writeMarkdownList(&b, "Findings", control.Findings)
		writeMarkdownList(&b, "Acceptance criteria", control.AcceptanceCriteria)
	}
	b.WriteString("\n## Implementation slices\n\n")
	for _, item := range report.ImplementationSlices {
		b.WriteString("### ")
		b.WriteString(item.ID)
		b.WriteString("\n\n")
		b.WriteString(item.Objective)
		b.WriteString("\n\n")
		writeMarkdownList(&b, "Candidate files", item.CandidateFiles)
		writeMarkdownList(&b, "Acceptance criteria", item.AcceptanceCriteria)
		writeMarkdownList(&b, "Regression risks", item.RegressionRisks)
	}
	b.WriteString("\n## Prohibited shortcuts\n\n")
	writeMarkdownList(&b, "Prohibited shortcuts", report.ProhibitedShortcuts)
	b.WriteString("\n## UI hardening actions\n\n")
	writeMarkdownList(&b, "UI hardening actions", report.UIHardeningActions)
	return b.String()
}

func buildLiveOperationActivationReviews(report ReadinessReport, workspace cryptoops.Workspace) []LiveOperationActivationReview {
	coverageByOperation := map[string]LiveOperationCoverage{}
	for _, coverage := range report.LiveOperationCoverage {
		coverageByOperation[coverage.Operation] = coverage
	}
	operations := []string{cryptoops.LiveOperationPaymentCheckout, cryptoops.LiveOperationRemittance, cryptoops.LiveOperationExchangeOrder, cryptoops.LiveOperationWithdrawal, cryptoops.LiveOperationStakingTransaction, cryptoops.LiveOperationSmartContractCall}
	reviews := make([]LiveOperationActivationReview, 0, len(operations))
	for _, operation := range operations {
		coverage := coverageByOperation[operation]
		activeContracts := activeContractsForOperation(workspace.DeploymentAdapterContracts, operation)
		fixtures := activeFixturesForOperation(workspace.ProviderRecordedFixtures, operation)
		walletPolicies := activeWalletPoliciesForOperation(workspace.WalletBroadcastPolicies, operation)
		blockers := make([]string, 0, 8)
		warnings := make([]string, 0, 6)
		if len(coverage.Providers) == 0 {
			blockers = append(blockers, "no provider manifest advertises "+operation)
		}
		if len(activeContracts) == 0 {
			blockers = append(blockers, "no active deployment adapter contract covers "+operation)
		}
		if len(nonPlaceholderContractsForOperation(activeContracts, operation)) == 0 {
			blockers = append(blockers, "no active contract has operation-appropriate deployment-owned policy IDs and non-placeholder references")
		}
		if len(fixtures) == 0 {
			blockers = append(blockers, "no active or accepted recorded fixture covers "+operation)
		}
		if os.Getenv("MANAX_LIVE_DIRECT_EXECUTION") != "enabled" {
			blockers = append(blockers, "MANAX_LIVE_DIRECT_EXECUTION must equal enabled")
		}
		if operation == cryptoops.LiveOperationPaymentCheckout && hasHighRiskContract(activeContracts) && os.Getenv("MANAX_LIVE_HIGH_RISK_MERCHANTS") != "enabled" {
			blockers = append(blockers, "MANAX_LIVE_HIGH_RISK_MERCHANTS must equal enabled for adult, casino, gambling, betting, or comparable restricted checkout categories")
		}
		if requiresWalletPolicy(operation) && len(walletPolicies) == 0 {
			blockers = append(blockers, "no active external-signer wallet broadcast policy covers "+operation)
		}
		if operation == cryptoops.LiveOperationExchangeOrder && len(workspace.SymbolMetadata) == 0 {
			warnings = append(warnings, "no exchange precision, fee, rate-limit, and min-notional metadata rows are stored")
		}
		if operation == cryptoops.LiveOperationExchangeOrder && len(workspace.ProviderAccountSnapshots) == 0 {
			warnings = append(warnings, "no provider balance/fill snapshot evidence exists for reconciliation before auto-trading")
		}
		status := ActivationGateStatusPass
		if len(blockers) > 0 {
			status = ActivationGateStatusBlock
		} else if len(warnings) > 0 {
			status = ActivationGateStatusWarn
		}
		reviews = append(reviews, LiveOperationActivationReview{
			Operation:                 operation,
			Status:                    status,
			CodeSurfacePresent:        len(coverage.Providers) > 0,
			DeploymentReadyFromReport: coverage.Ready && coverage.FixtureCount > 0,
			ExternalDispatchAllowed:   len(blockers) == 0,
			Providers:                 cloneStrings(coverage.Providers),
			ActiveContractIDs:         contractIDs(activeContracts),
			FixtureIDs:                fixtureIDs(fixtures),
			WalletPolicyIDs:           walletPolicyIDs(walletPolicies),
			BlockingControls:          dedupeStrings(blockers),
			Warnings:                  dedupeStrings(warnings),
			AcceptanceCriteria:        operationAcceptanceCriteria(operation),
		})
	}
	return reviews
}

func buildActivationControlReviews(report ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness) []ActivationControlReview {
	controls := []ActivationControlReview{
		envControl("global-live-direct-kill-switch", "finance", "Global direct-live execution gate", "very_high", "high", "MANAX_LIVE_DIRECT_EXECUTION", "enabled", "Blocks all direct live payment, exchange, withdrawal, staking, remittance, and smart-contract handoff until explicitly enabled."),
		envControl("restricted-merchant-category-gate", "finance", "Adult/casino/gambling merchant-category execution gate", "high", "high", "MANAX_LIVE_HIGH_RISK_MERCHANTS", "enabled", "Blocks restricted checkout categories unless deployment policy, provider terms, and operator controls explicitly allow them."),
		envControl("wallet-bridge-execution-gate", "custody", "WalletConnect or hardware-wallet bridge execution gate", "very_high", "high", "MANAX_WALLET_BRIDGE_EXECUTION", "enabled", "Blocks withdrawal, staking, and smart-contract broadcast handoff until an external signer boundary is active."),
		envControl("communication-live-execution-gate", "comms", "SMTP, inbound e-mail, and Telegram sidecar execution gate", "very_high", "medium", "MANAX_COMMS_LIVE_EXECUTION", "enabled", "Blocks outbound and inbound communication automation until the deployment operator enables it."),
		envControl("telegram-sidecar-execution-gate", "comms", "Telegram MTProto sidecar execution gate", "high", "medium", "MANAX_TELEGRAM_SIDECAR_EXECUTION", "enabled", "Blocks Telegram send, search, join, and read operations until the sidecar command and session root are configured."),
		envControl("media-extractor-worker-gate", "media", "ASR/VAD/diarization/OCR/document extraction worker gate", "high", "medium", "MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER", "enabled", "Blocks local extractor execution while still allowing no-secret asset metadata staging."),
		envControl("fixture-capture-execution-gate", "webhook", "Provider fixture capture execution gate", "high", "medium", cryptoops.FixtureCaptureExecutionGateEnv, cryptoops.FixtureCaptureExecutionGateValue, "Blocks sandbox or live provider calls during fixture capture until explicitly enabled."),
		envControl("webhook-verifier-bridge-execution-gate", "webhook", "Provider webhook verifier bridge execution gate", "high", "medium", cryptoops.WebhookVerifierBridgeExecutionGateEnv, cryptoops.WebhookVerifierBridgeExecutionGateValue, "Blocks verifier bridge HTTP calls until explicitly enabled."),
	}
	controls = append(controls,
		evidenceControl("deployment-contract-evidence", "finance", "Active deployment adapter contracts", "very_high", "high", len(cryptoWorkspace.DeploymentAdapterContracts), countNonPlaceholderContracts(cryptoWorkspace.DeploymentAdapterContracts), "At least one active non-placeholder contract must exist for every live operation that will be enabled."),
		evidenceControl("recorded-fixture-evidence", "finance", "Recorded provider fixture evidence", "very_high", "high", len(cryptoWorkspace.ProviderRecordedFixtures), countActiveFixtures(cryptoWorkspace.ProviderRecordedFixtures), "At least one active or accepted recorded fixture must exist for every live operation that will be enabled."),
		evidenceControl("wallet-broadcast-policy-evidence", "custody", "External signer broadcast policies", "very_high", "high", len(cryptoWorkspace.WalletBroadcastPolicies), countActiveWalletPolicies(cryptoWorkspace.WalletBroadcastPolicies), "Withdrawal, staking, and smart-contract operations require active external-signer policies."),
		evidenceControl("communication-archive-evidence", "comms", "E-mail and Telegram archive evidence", "high", "medium", len(commsWorkspace.Messages)+len(commsWorkspace.Dispatches)+len(commsWorkspace.TelegramSidecarExecutions)+len(commsWorkspace.TelegramSubscriptions), len(commsWorkspace.Messages)+len(commsWorkspace.Dispatches)+len(commsWorkspace.TelegramSidecarExecutions)+len(commsWorkspace.TelegramSubscriptions), "All agent-authored and agent-received communication must be archive-visible before unattended automation."),
		evidenceControl("media-rag-evidence", "media", "Uploaded files, extraction jobs, and RAG chunks", "high", "medium", len(mediaWorkspace.Assets)+len(mediaWorkspace.ExtractionJobs)+len(mediaWorkspace.RAGChunks), len(mediaWorkspace.RAGChunks), "Uploaded-file RAG is operational only after extraction and approved chunks exist."),
		evidenceControl("provider-reconciliation-evidence", "crypto", "Provider snapshots, PnL attribution, and cash-flow reconciliation", "very_high", "high", len(cryptoWorkspace.ProviderAccountSnapshots)+len(cryptoWorkspace.ProviderPnLAttributions)+len(cryptoWorkspace.PortfolioCashFlows), len(cryptoWorkspace.ProviderAccountSnapshots)+len(cryptoWorkspace.ProviderPnLAttributions), "Auto-trading requires provider balances, fills, fee attribution, and cash-flow evidence before non-paper scheduling."),
	)
	for index := range controls {
		controls[index].Findings = append(controls[index].Findings, matchingReadinessFindings(report, controls[index].Area)...)
		controls[index].Findings = dedupeStrings(controls[index].Findings)
	}
	if voice.UploadRoot == "" {
		controls = append(controls, ActivationControlReview{ID: "media-upload-root", Area: "media", Status: ActivationGateStatusBlock, Utility: "very_high", Risk: "medium", Label: "Private server-side media upload root", Findings: []string{"media upload root is not configured"}, AcceptanceCriteria: []string{"Configure a private upload root outside the public web directory.", "Keep raw uploaded bytes out of service-worker caches and exported reports."}})
	}
	return controls
}

func envControl(id string, area string, label string, utility string, risk string, envName string, expected string, purpose string) ActivationControlReview {
	status := ActivationGateStatusPass
	findings := []string{}
	if os.Getenv(envName) != expected {
		status = ActivationGateStatusBlock
		findings = append(findings, envName+" must equal "+expected)
	}
	return ActivationControlReview{ID: id, Area: area, Status: status, Utility: utility, Risk: risk, Label: label, RequiredEnv: []EnvRequirement{envReq(envName, false, true, purpose)}, Findings: findings, AcceptanceCriteria: []string{envName + " equals " + expected, "The corresponding provider contracts and fixtures are active and non-placeholder."}}
}

func evidenceControl(id string, area string, label string, utility string, risk string, evidenceCount int, passCount int, acceptance string) ActivationControlReview {
	status := ActivationGateStatusPass
	findings := []string{}
	if passCount == 0 {
		status = ActivationGateStatusBlock
		findings = append(findings, "no accepted evidence rows are present")
	} else if passCount < evidenceCount {
		status = ActivationGateStatusWarn
		findings = append(findings, "some evidence rows are present but not all rows are active or accepted")
	}
	return ActivationControlReview{ID: id, Area: area, Status: status, Utility: utility, Risk: risk, Label: label, EvidenceCount: evidenceCount, Findings: findings, AcceptanceCriteria: []string{acceptance}}
}

func operatorImplementationSlices() []OperatorImplementationSlice {
	return []OperatorImplementationSlice{
		{ID: "slice-01-activation-gates-ui", Area: "deployment", Utility: "very_high", Risk: "low", Objective: "Expose a single operator page that translates readiness reports, contracts, fixtures, and env gates into explicit pass/warn/block activation decisions.", CandidateFiles: []string{"internal/deployment/layer111.go", "internal/manaxui/layer111.go", "internal/manaxui/ui.go"}, AcceptanceCriteria: []string{"/manax/deployment/activation renders live-operation pass/warn/block rows.", "/manax/api/deployment/activation-gates returns machine-readable blockers.", "Markdown export contains live operations, controls, implementation slices, and prohibited shortcuts."}, RegressionRisks: []string{"Operators might mistake warnings for authorization if status labels are softened.", "Service-worker cache must not cache authenticated API payloads."}},
		{ID: "slice-02-provider-specific-adapter-fixtures", Area: "finance_crypto", Utility: "very_high", Risk: "high", Objective: "Add deployment-owned provider fixture packs for selected exchanges and payment providers without committing credentials or signing logic.", CandidateFiles: []string{"Scripts/exchange", "internal/cryptoops/layer107.go", "docs"}, AcceptanceCriteria: []string{"Each provider fixture has request/response schema digests and redacted previews.", "Every fixture is linked to an active contract and environment label.", "Replay tests run without network access."}, RegressionRisks: []string{"Provider schema drift can invalidate mappings.", "Fixture previews must remain redacted."}},
		{ID: "slice-03-comms-archive-drilldown", Area: "comms", Utility: "high", Risk: "medium", Objective: "Improve e-mail and Telegram archive drill-down with peer/channel filters, agent-authored flags, and command-causality links.", CandidateFiles: []string{"internal/comms", "internal/manaxui/layer104.go", "internal/manaxui/layer106.go"}, AcceptanceCriteria: []string{"Archive can filter by protocol, peer, channel/group, direction, and agent-authored state.", "Every dispatch links to the originating user command digest when available."}, RegressionRisks: []string{"Archive pages can expose too much sensitive content by default if collapsed/filtered views are removed."}},
		{ID: "slice-04-auto-trading-forensic-ledger", Area: "crypto", Utility: "very_high", Risk: "high", Objective: "Add a forensic auto-trading ledger that joins strategy hypothesis, evidence facts, portfolio state, orders, fills, fees, PnL, and kill-switch events.", CandidateFiles: []string{"internal/cryptoops/layer90.go", "internal/cryptoops/layer99.go", "internal/manaxui/layer99.go"}, AcceptanceCriteria: []string{"Every non-paper auto-trading run has balance/fill reconciliation evidence.", "Drawdown kill-switch events are visible and immutable.", "Apply controls remain disabled until activation gates pass."}, RegressionRisks: []string{"Incorrect joins can double-count PnL or hide drawdown.", "Non-paper paths must remain gated by explicit operator confirmation."}},
	}
}

func activeContractsForOperation(contracts []cryptoops.DeploymentAdapterContract, operation string) []cryptoops.DeploymentAdapterContract {
	out := []cryptoops.DeploymentAdapterContract{}
	for _, contract := range contracts {
		if !strings.EqualFold(contract.Status, "active") || !stringSliceContains(contract.OperationKinds, operation) {
			continue
		}
		out = append(out, contract)
	}
	sort.SliceStable(out, func(left int, right int) bool { return out[left].ID < out[right].ID })
	return out
}

func activeFixturesForOperation(fixtures []cryptoops.ProviderRecordedFixtureRecord, operation string) []cryptoops.ProviderRecordedFixtureRecord {
	out := []cryptoops.ProviderRecordedFixtureRecord{}
	for _, fixture := range fixtures {
		status := strings.ToLower(strings.TrimSpace(fixture.Status))
		if status == "" {
			status = "active"
		}
		if !strings.EqualFold(fixture.OperationKind, operation) || (status != "active" && status != "accepted") {
			continue
		}
		out = append(out, fixture)
	}
	sort.SliceStable(out, func(left int, right int) bool { return out[left].ID < out[right].ID })
	return out
}

func activeWalletPoliciesForOperation(policies []cryptoops.WalletBroadcastPolicyRecord, operation string) []cryptoops.WalletBroadcastPolicyRecord {
	if !requiresWalletPolicy(operation) {
		return nil
	}
	out := []cryptoops.WalletBroadcastPolicyRecord{}
	for _, policy := range policies {
		if !strings.EqualFold(policy.Status, "active") || !stringSliceContains(policy.AllowedOperations, operation) {
			continue
		}
		if policy.ExternalSignerID == "" || policy.SimulationMode != cryptoops.WalletSimulationRequired || policy.BroadcastMode != cryptoops.WalletBroadcastExternalBridge {
			continue
		}
		if operation == cryptoops.LiveOperationSmartContractCall && !policy.AllowContractCalls {
			continue
		}
		out = append(out, policy)
	}
	sort.SliceStable(out, func(left int, right int) bool { return out[left].ID < out[right].ID })
	return out
}

func nonPlaceholderContractsForOperation(contracts []cryptoops.DeploymentAdapterContract, operation string) []cryptoops.DeploymentAdapterContract {
	out := []cryptoops.DeploymentAdapterContract{}
	for _, contract := range contracts {
		if contractHasUnresolvedPlaceholderForOperation(contract, operation) {
			continue
		}
		out = append(out, contract)
	}
	return out
}

func countNonPlaceholderContracts(contracts []cryptoops.DeploymentAdapterContract) int {
	count := 0
	for _, contract := range activeContractsOnly(contracts) {
		if !contractHasUnresolvedCommonPlaceholder(contract) {
			count++
		}
	}
	return count
}

func activeContractsOnly(contracts []cryptoops.DeploymentAdapterContract) []cryptoops.DeploymentAdapterContract {
	out := []cryptoops.DeploymentAdapterContract{}
	for _, contract := range contracts {
		if strings.EqualFold(contract.Status, "active") {
			out = append(out, contract)
		}
	}
	return out
}

func countActiveFixtures(fixtures []cryptoops.ProviderRecordedFixtureRecord) int {
	count := 0
	for _, fixture := range fixtures {
		status := strings.ToLower(strings.TrimSpace(fixture.Status))
		if status == "" || status == "active" || status == "accepted" {
			count++
		}
	}
	return count
}

func countActiveWalletPolicies(policies []cryptoops.WalletBroadcastPolicyRecord) int {
	count := 0
	for _, policy := range policies {
		if strings.EqualFold(policy.Status, "active") && policy.ExternalSignerID != "" {
			count++
		}
	}
	return count
}

func contractHasUnresolvedPlaceholderForOperation(contract cryptoops.DeploymentAdapterContract, operation string) bool {
	if contractHasUnresolvedCommonPlaceholder(contract) {
		return true
	}
	if (operation == cryptoops.LiveOperationWithdrawal || operation == cryptoops.LiveOperationRemittance) && unresolvedDeploymentValue(contract.WithdrawalPolicyID) {
		return true
	}
	if (operation == cryptoops.LiveOperationStakingTransaction || operation == cryptoops.LiveOperationSmartContractCall) && unresolvedDeploymentValue(contract.ExternalSignerID) {
		return true
	}
	return false
}

func contractHasUnresolvedCommonPlaceholder(contract cryptoops.DeploymentAdapterContract) bool {
	values := []string{contract.EndpointReference, contract.CredentialReference, contract.KYCPolicyID, contract.RegionPolicyID, contract.SanctionsPolicyID, contract.MerchantCategoryPolicyID, contract.CustodyBoundaryID, contract.FeeModelID, contract.LiabilityModelID, contract.RecordedFixtureSetID}
	for _, value := range values {
		if unresolvedDeploymentValue(value) {
			return true
		}
	}
	return false
}

func unresolvedDeploymentValue(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return lower == "" || strings.Contains(lower, "deployment-review-required") || strings.Contains(lower, "review-required") || strings.Contains(lower, "required-before-active") || strings.Contains(lower, "template") || strings.Contains(lower, "todo") || strings.Contains(lower, "placeholder")
}

func hasHighRiskContract(contracts []cryptoops.DeploymentAdapterContract) bool {
	for _, contract := range contracts {
		if len(contract.HighRiskMerchantCategories) > 0 {
			return true
		}
	}
	return false
}

func requiresWalletPolicy(operation string) bool {
	return operation == cryptoops.LiveOperationWithdrawal || operation == cryptoops.LiveOperationStakingTransaction || operation == cryptoops.LiveOperationSmartContractCall
}

func operationAcceptanceCriteria(operation string) []string {
	criteria := []string{"At least one provider manifest advertises the operation.", "At least one active non-placeholder deployment adapter contract covers the operation.", "At least one active or accepted recorded fixture covers the operation.", "MANAX_LIVE_DIRECT_EXECUTION equals enabled."}
	if operation == cryptoops.LiveOperationPaymentCheckout {
		criteria = append(criteria, "Restricted merchant categories require an explicit high-risk contract and MANAX_LIVE_HIGH_RISK_MERCHANTS=enabled.")
	}
	if requiresWalletPolicy(operation) {
		criteria = append(criteria, "At least one active wallet broadcast policy enforces external signer, required simulation, nonce policy, gas policy, and external-bridge broadcast.")
	}
	if operation == cryptoops.LiveOperationExchangeOrder {
		criteria = append(criteria, "Exchange symbol metadata, min-notional checks, fee model, rate-limit model, provider snapshots, and reconciliation evidence exist before non-paper automation.")
	}
	return criteria
}

func contractIDs(contracts []cryptoops.DeploymentAdapterContract) []string {
	ids := make([]string, 0, len(contracts))
	for _, contract := range contracts {
		ids = append(ids, contract.ID)
	}
	sort.Strings(ids)
	return ids
}

func fixtureIDs(fixtures []cryptoops.ProviderRecordedFixtureRecord) []string {
	ids := make([]string, 0, len(fixtures))
	for _, fixture := range fixtures {
		if strings.TrimSpace(fixture.ID) != "" {
			ids = append(ids, fixture.ID)
		} else {
			ids = append(ids, fixture.Provider+":"+fixture.OperationKind+":"+fixture.FixtureSetID)
		}
	}
	sort.Strings(ids)
	return ids
}

func walletPolicyIDs(policies []cryptoops.WalletBroadcastPolicyRecord) []string {
	ids := make([]string, 0, len(policies))
	for _, policy := range policies {
		ids = append(ids, policy.ID)
	}
	sort.Strings(ids)
	return ids
}

func matchingReadinessFindings(report ReadinessReport, area string) []string {
	findings := []string{}
	for _, item := range report.Items {
		if item.Area != area || item.Status == StatusReady {
			continue
		}
		findings = append(findings, item.Findings...)
	}
	return findings
}

func stringSliceContains(values []string, needle string) bool {
	for _, value := range values {
		if strings.EqualFold(value, needle) {
			return true
		}
	}
	return false
}

func cloneStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func dedupeStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func writeIntMap(builder *strings.Builder, values map[string]int) {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		builder.WriteString("- ")
		builder.WriteString(key)
		builder.WriteString(": ")
		builder.WriteString(fmt.Sprint(values[key]))
		builder.WriteByte('\n')
	}
}
