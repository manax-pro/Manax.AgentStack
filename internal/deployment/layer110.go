package deployment

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

const (
	// OperatorDossierStatusReady means the feature has code coverage, UI coverage, deployment evidence, and required gates.
	OperatorDossierStatusReady = "ready"
	// OperatorDossierStatusCoveredNotLiveReady means the feature is implemented locally but is missing deployment credentials, contracts, fixtures, or sidecar evidence.
	OperatorDossierStatusCoveredNotLiveReady = "covered_not_live_ready"
	// OperatorDossierStatusPartial means the feature has only partial UI, policy, evidence, or bridge representation.
	OperatorDossierStatusPartial = "partial"
	// OperatorDossierStatusMissingCode means the requested feature is not represented by a route, provider manifest, sidecar, or store model.
	OperatorDossierStatusMissingCode = "missing_code"
	// OperatorDossierStatusIntentionallyBlocked means the generic archive must not directly perform the requested action without a deployment-owned bridge.
	OperatorDossierStatusIntentionallyBlocked = "intentionally_blocked"
)

// OperatorCapabilityReview is one operator-facing judgement about a requested feature family.
type OperatorCapabilityReview struct {
	// ID is a stable row identifier used by the WebUI and Markdown export.
	ID string `json:"id"`
	// Area groups the feature into finance, crypto, comms, media, automation, UI, or governance.
	Area string `json:"area"`
	// RequestedFeature summarizes the operator-requested capability being reviewed.
	RequestedFeature string `json:"requested_feature"`
	// Status is ready, covered_not_live_ready, partial, missing_code, or intentionally_blocked.
	Status string `json:"status"`
	// Utility ranks practical value for prioritizing implementation or deployment work.
	Utility string `json:"utility"`
	// Risk ranks operational, legal, financial, privacy, or regression risk.
	Risk string `json:"risk"`
	// EvidenceCount counts no-secret evidence rows relevant to the feature.
	EvidenceCount int `json:"evidence_count"`
	// CodeSurfaces lists implementation surfaces that currently represent the feature.
	CodeSurfaces []string `json:"code_surfaces,omitempty"`
	// UIRoutes lists browser pages where an operator can inspect or control the feature.
	UIRoutes []string `json:"ui_routes,omitempty"`
	// APIRoutes lists authenticated API routes that expose the feature or its readiness evidence.
	APIRoutes []string `json:"api_routes,omitempty"`
	// BlockingControls lists controls that must remain enforced before non-dry-run execution.
	BlockingControls []string `json:"blocking_controls,omitempty"`
	// RequiredExternalContracts lists deployment-owned contracts, sidecars, fixtures, or policies that must exist outside the generic code archive.
	RequiredExternalContracts []string `json:"required_external_contracts,omitempty"`
	// MissingDeploymentEvidence lists concrete evidence gaps that prevent a ready judgement.
	MissingDeploymentEvidence []string `json:"missing_deployment_evidence,omitempty"`
	// RecommendedNextActions lists precise engineering or deployment actions.
	RecommendedNextActions []string `json:"recommended_next_actions,omitempty"`
	// AcceptanceCriteria lists objective conditions for marking the row complete.
	AcceptanceCriteria []string `json:"acceptance_criteria,omitempty"`
	// UnsafeShortcutWarnings lists shortcuts that would create unsafe or false readiness claims.
	UnsafeShortcutWarnings []string `json:"unsafe_shortcut_warnings,omitempty"`
}

// UIRepresentationFinding describes whether a feature family is sufficiently represented in the WebUI/PWA.
type UIRepresentationFinding struct {
	// Page is the browser route or route family that should expose the controls.
	Page string `json:"page"`
	// Status is covered, partial, missing, or intentionally_hidden.
	Status string `json:"status"`
	// Capability names the operator-visible control surface being assessed.
	Capability string `json:"capability"`
	// Risk describes the practical risk of UI ambiguity or absence.
	Risk string `json:"risk"`
	// NextControl describes the next UI control that would materially improve operability.
	NextControl string `json:"next_control,omitempty"`
}

// TechnicalPlanPhase is one ordered implementation phase with explicit acceptance and regression criteria.
type TechnicalPlanPhase struct {
	// ID is the stable phase identifier.
	ID string `json:"id"`
	// Objective states the engineering outcome for this phase.
	Objective string `json:"objective"`
	// Actions lists concrete implementation or deployment actions.
	Actions []string `json:"actions"`
	// AcceptanceCriteria lists measurable completion gates.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// RegressionRisk describes what can break if the phase is implemented incorrectly.
	RegressionRisk string `json:"regression_risk"`
}

// OperatorImplementationDossier is a consolidated no-secret review of requested features, UI coverage, and deployment blockers.
type OperatorImplementationDossier struct {
	// GeneratedAt is the UTC time when the dossier was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that introduced this dossier.
	Layer string `json:"layer"`
	// Summary stores count-by-status totals across capability and UI findings.
	Summary map[string]int `json:"summary"`
	// CapabilityReviews stores one row per requested feature family.
	CapabilityReviews []OperatorCapabilityReview `json:"capability_reviews"`
	// UIRepresentationFindings stores UI/PWA parity findings for recent feature families.
	UIRepresentationFindings []UIRepresentationFinding `json:"ui_representation_findings"`
	// TechnicalPlan stores the ordered plan for moving from code coverage to production-grade deployment readiness.
	TechnicalPlan []TechnicalPlanPhase `json:"technical_plan"`
	// NonNegotiableBoundaries lists hard safety, custody, privacy, and evidence boundaries that the implementation must preserve.
	NonNegotiableBoundaries []string `json:"non_negotiable_boundaries"`
}

// BuildOperatorImplementationDossier builds a deterministic, no-secret dossier over live operations, communications, media/RAG, auto-trading, and UI coverage.
func BuildOperatorImplementationDossier(report ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) OperatorImplementationDossier {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	plan := BuildDeploymentExecutionPlan(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	reviews := buildOperatorCapabilityReviews(plan, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice)
	uiFindings := buildUIRepresentationFindings()
	summary := map[string]int{"capability_reviews": len(reviews), "ui_findings": len(uiFindings), "technical_plan_phases": len(buildTechnicalPlanPhases())}
	for _, review := range reviews {
		summary["capability_"+review.Status]++
	}
	for _, finding := range uiFindings {
		summary["ui_"+finding.Status]++
	}
	return OperatorImplementationDossier{
		GeneratedAt:              now,
		Layer:                    "layer110_operator_dossier",
		Summary:                  summary,
		CapabilityReviews:        reviews,
		UIRepresentationFindings: uiFindings,
		TechnicalPlan:            buildTechnicalPlanPhases(),
		NonNegotiableBoundaries: []string{
			"Raw private keys, seed phrases, Telegram session files, SMTP passwords, provider API secrets, OAuth tokens, card data, and webhook secrets must not be stored in Manax workspaces, browser storage, fixtures, exported reports, or logs.",
			"Live payments, high-risk checkout, remittance, withdrawals, staking, smart-contract calls, and exchange orders require deployment-owned contracts, reviewed provider terms, KYC/region/sanctions controls, redacted fixtures, and explicit kill switches.",
			"Wallet and smart-contract execution must pass through an external signer boundary such as WalletConnect, hardware-wallet bridge, HSM/MPC signer, or deployment-owned signing sidecar; the generic code archive must not become a hot-wallet custody system.",
			"Telegram and e-mail automation must preserve archive visibility, per-user session isolation, flood-wait handling, dispatch evidence, opt-in execution gates, and redaction.",
			"Personal-memory, emotion, intention, and social-graph inferences must remain provenance-labeled reviewable observations, not hidden immutable claims.",
		},
	}
}

// ExportOperatorImplementationDossierMarkdown converts the dossier into a compact review report suitable for deployment planning.
func ExportOperatorImplementationDossierMarkdown(dossier OperatorImplementationDossier) string {
	var b strings.Builder
	b.WriteString("# Manax operator implementation dossier\n\n")
	b.WriteString("Generated: ")
	b.WriteString(dossier.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(dossier.Layer)
	b.WriteString("\n\n## Summary\n\n")
	keys := make([]string, 0, len(dossier.Summary))
	for key := range dossier.Summary {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		b.WriteString("- ")
		b.WriteString(key)
		b.WriteString(": ")
		b.WriteString(fmt.Sprint(dossier.Summary[key]))
		b.WriteByte('\n')
	}
	b.WriteString("\n## Capability reviews\n\n")
	for _, review := range dossier.CapabilityReviews {
		b.WriteString("### ")
		b.WriteString(review.ID)
		b.WriteString("\n\n")
		b.WriteString("Status: ")
		b.WriteString(review.Status)
		b.WriteString("; utility: ")
		b.WriteString(review.Utility)
		b.WriteString("; risk: ")
		b.WriteString(review.Risk)
		b.WriteString("; evidence: ")
		b.WriteString(fmt.Sprint(review.EvidenceCount))
		b.WriteString("\n\n")
		b.WriteString(review.RequestedFeature)
		b.WriteString("\n\n")
		writeMarkdownList(&b, "Code surfaces", review.CodeSurfaces)
		writeMarkdownList(&b, "UI routes", review.UIRoutes)
		writeMarkdownList(&b, "API routes", review.APIRoutes)
		writeMarkdownList(&b, "Blocking controls", review.BlockingControls)
		writeMarkdownList(&b, "Required external contracts", review.RequiredExternalContracts)
		writeMarkdownList(&b, "Missing deployment evidence", review.MissingDeploymentEvidence)
		writeMarkdownList(&b, "Recommended next actions", review.RecommendedNextActions)
		writeMarkdownList(&b, "Acceptance criteria", review.AcceptanceCriteria)
		writeMarkdownList(&b, "Unsafe shortcut warnings", review.UnsafeShortcutWarnings)
	}
	b.WriteString("## UI representation findings\n\n")
	for _, finding := range dossier.UIRepresentationFindings {
		b.WriteString("- ")
		b.WriteString(finding.Page)
		b.WriteString(" - ")
		b.WriteString(finding.Status)
		b.WriteString(": ")
		b.WriteString(finding.Capability)
		if finding.NextControl != "" {
			b.WriteString("; next: ")
			b.WriteString(finding.NextControl)
		}
		b.WriteByte('\n')
	}
	b.WriteString("\n## Technical plan\n\n")
	for _, phase := range dossier.TechnicalPlan {
		b.WriteString("### ")
		b.WriteString(phase.ID)
		b.WriteString("\n\n")
		b.WriteString(phase.Objective)
		b.WriteString("\n\n")
		writeMarkdownList(&b, "Actions", phase.Actions)
		writeMarkdownList(&b, "Acceptance criteria", phase.AcceptanceCriteria)
		b.WriteString("Regression risk: ")
		b.WriteString(phase.RegressionRisk)
		b.WriteString("\n\n")
	}
	b.WriteString("## Non-negotiable boundaries\n\n")
	writeMarkdownList(&b, "Boundaries", dossier.NonNegotiableBoundaries)
	return b.String()
}

func buildOperatorCapabilityReviews(plan DeploymentExecutionPlan, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness) []OperatorCapabilityReview {
	payment := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationPaymentCheckout)
	remittance := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationRemittance)
	exchange := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationExchangeOrder)
	withdrawal := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationWithdrawal)
	staking := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationStakingTransaction)
	contract := findCapabilityAssertion(plan.Assertions, cryptoops.LiveOperationSmartContractCall)
	emailSend := findCapabilityAssertion(plan.Assertions, "email_send")
	emailReceive := findCapabilityAssertion(plan.Assertions, "email_receive")
	telegram := findCapabilityAssertion(plan.Assertions, "telegram_send_search_join_read")
	voiceAssertion := findCapabilityAssertion(plan.Assertions, "voice_asr_vad_diarization")
	rag := findCapabilityAssertion(plan.Assertions, "uploaded_file_rag")
	wallet := findCapabilityAssertion(plan.Assertions, "walletconnect_hardware_signer_bridge")
	webhook := findCapabilityAssertion(plan.Assertions, "provider_webhook_verification")
	tax := findCapabilityAssertion(plan.Assertions, "tax_accounting_exports")

	reviews := []OperatorCapabilityReview{
		{
			ID:                        "finance-payments-remittance-high-risk-checkout",
			Area:                      "finance",
			RequestedFeature:          "Generic live payments, adult/casino/gambling checkout gates, remittance execution, subscriptions, payout evidence, and user-visible financial ledgers.",
			Status:                    combinedAssertionStatus(payment, remittance),
			Utility:                   "very_high",
			Risk:                      "high",
			EvidenceCount:             payment.EvidenceCount + remittance.EvidenceCount + len(cryptoWorkspace.FinancialOperations),
			CodeSurfaces:              []string{"cryptoops.PaymentServiceRegistry", "cryptoops.BuildPaymentProviderExecutionPlan", "cryptoops.RecordFinancialOperation", "cryptoops.LiveExternalExecutionHandoff", "deployment contract templates"},
			UIRoutes:                  []string{"/manax/finance", "/manax/finance/governance", "/manax/live", "/manax/live/direct", "/manax/live/operations", "/manax/deployment/plan"},
			APIRoutes:                 []string{"/manax/api/finance/payment-services", "/manax/api/finance/operations", "/manax/api/finance/provider-execution-plan", "/manax/api/live/external-handoff", "/manax/api/live/direct-dispatch", "/manax/api/deployment/contract-templates"},
			BlockingControls:          []string{"MANAX_LIVE_DIRECT_EXECUTION", "MANAX_LIVE_HIGH_RISK_MERCHANTS", "deployment adapter status=active", "explicit category allowlist", "terms accepted", "confirmation phrase APPLY/SEND as applicable"},
			RequiredExternalContracts: []string{"provider terms and merchant-category contract", "KYC policy", "region policy", "sanctions screening policy", "chargeback/refund/dispute workflow", "redacted sandbox/live fixtures", "webhook verification profile"},
			MissingDeploymentEvidence: mergeAssertionFindings(payment, remittance),
			RecommendedNextActions:    []string{"Keep high-risk checkout disabled until provider-specific adult/casino/gambling terms and jurisdiction controls are filled.", "Capture one redacted sandbox fixture per operation before any production gate is enabled.", "Use provider-specific bridges for payout/remittance execution instead of treating every payment provider as a generic HTTP target."},
			AcceptanceCriteria:        []string{"Payment and remittance assertions report deployment_ready=true.", "Every active contract references reviewed KYC, region, sanctions, merchant-category, fee, withdrawal, liability, webhook, and fixture policies.", "Financial ledger export contains executed operation, resulting asset/currency, amount, command correlation, and timestamp without secrets."},
			UnsafeShortcutWarnings:    []string{"Do not mark high-risk checkout active merely because a generic bridge URL exists.", "Do not store card data, payout credentials, provider API secrets, or webhook secrets in workspace JSON."},
		},
		{
			ID:                        "crypto-exchange-withdrawal-staking-smart-contracts",
			Area:                      "crypto",
			RequestedFeature:          "Exchange order placement, live withdrawals, staking transactions, token transfers, smart-contract signing handoff, and WalletConnect/hardware-wallet execution boundary.",
			Status:                    combinedAssertionStatus(exchange, withdrawal, staking, contract, wallet),
			Utility:                   "very_high",
			Risk:                      "high",
			EvidenceCount:             exchange.EvidenceCount + withdrawal.EvidenceCount + staking.EvidenceCount + contract.EvidenceCount + len(cryptoWorkspace.WalletBridgeDispatches),
			CodeSurfaces:              []string{"cryptoops.LiveDirectProviderManifests", "cryptoops.PlanExchangeOrderIntent", "cryptoops.RunAutoTradingKernel", "cryptoops.BuildWalletTransactionSimulation", "cryptoops.WalletBridgeDispatch", "cryptoops.WalletConnectChainPolicyProfiles"},
			UIRoutes:                  []string{"/manax/crypto", "/manax/crypto/readiness", "/manax/crypto/reconciliation", "/manax/crypto/pnl", "/manax/live/direct", "/manax/live/sidecars", "/manax/live/deployment"},
			APIRoutes:                 []string{"/manax/api/crypto/live-orders", "/manax/api/crypto/order-intents", "/manax/api/crypto/auto-trading-kernel", "/manax/api/crypto/wallet-simulation", "/manax/api/live/wallet-bridge", "/manax/api/live/walletconnect-chain-policies"},
			BlockingControls:          []string{"MANAX_LIVE_DIRECT_EXECUTION", "MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE", "MANAX_WALLET_BRIDGE_EXECUTION", "active allowlist", "active risk limits", "portfolio reconciliation hard stop", "external signer simulation and confirmation"},
			RequiredExternalContracts: []string{"exchange-specific signing sidecar or direct-live provider contract", "nonce/rate-limit policy", "symbol precision and min-notional fixtures", "withdrawal policy", "WalletConnect or hardware-wallet bridge", "chain simulation/gas/nonce/broadcast policy"},
			MissingDeploymentEvidence: mergeAssertionFindings(exchange, withdrawal, staking, contract, wallet),
			RecommendedNextActions:    []string{"For every exchange, import symbol metadata and recorded fixtures before enabling live order submission.", "Keep withdrawal and smart-contract broadcast behind external signer bridges, not local seed storage.", "Reconcile balances/fills after provider submissions before the next auto-trading run."},
			AcceptanceCriteria:        []string{"Exchange, withdrawal, staking, smart-contract, and wallet-bridge assertions are deployment-ready.", "Recorded fixtures cover order placement, status, cancel/replace, fee attribution, and balance/fill reconciliation.", "Raw private keys and seed phrases are absent from workspaces, logs, fixtures, and exported reports."},
			UnsafeShortcutWarnings:    []string{"Do not implement raw seed phrase storage to satisfy wallet connectivity.", "Do not treat Binance/KuCoin/Bybit/Kraken style signing as interchangeable; provider-specific nonce, timestamp, symbol, precision, and fee rules must be fixture-tested."},
		},
		{
			ID:                        "communications-email-telegram-archive",
			Area:                      "comms",
			RequestedFeature:          "Hermes agent e-mail send/receive, Telegram send/search/join/read, and user-visible full archive of agent messages and replies.",
			Status:                    combinedAssertionStatus(emailSend, emailReceive, telegram),
			Utility:                   "high",
			Risk:                      "medium",
			EvidenceCount:             emailSend.EvidenceCount + emailReceive.EvidenceCount + telegram.EvidenceCount + len(commsWorkspace.Messages) + len(commsWorkspace.Dispatches),
			CodeSurfaces:              []string{"comms.GatewayManifests", "comms.Dispatch", "comms.ExecuteTelegramSidecar", "comms.BuildCommunicationCapabilityAudit", "cmd/manax-telegram-sidecar"},
			UIRoutes:                  []string{"/manax/comms", "/manax/live/sidecars", "/manax/live/deployment"},
			APIRoutes:                 []string{"/manax/api/comms/gateways", "/manax/api/comms/dispatch", "/manax/api/comms/archive", "/manax/api/comms/telegram-sidecar", "/manax/api/comms/capability-audit"},
			BlockingControls:          []string{"MANAX_COMMS_LIVE_EXECUTION", "MANAX_TELEGRAM_SIDECAR_EXECUTION", "per-user Telegram session root", "flood-wait policy", "recipient/peer allowlists", "SEND confirmation phrase"},
			RequiredExternalContracts: []string{"SMTP or e-mail bridge credentials in env/vault", "Telegram MTProto driver command", "Telegram session root outside workspace JSON", "per-user sidecar policy", "retention/deletion policy for archives"},
			MissingDeploymentEvidence: mergeAssertionFindings(emailSend, emailReceive, telegram),
			RecommendedNextActions:    []string{"Populate SMTP/e-mail bridge and Telegram sidecar env handles during deployment, not in repository files.", "Use /manax/comms archive and /manax/live/deployment capability audit to verify every operation before agent use.", "Add explicit deletion/export workflow for long-lived communication archives if retention requirements change."},
			AcceptanceCriteria:        []string{"E-mail send, e-mail receive, and Telegram assertion rows are deployment-ready.", "Archive UI shows message direction, provider message id, dispatch id, channel, operation, target preview, response preview, and findings.", "Telegram sidecar reports flood-wait and never hides session-file ownership."},
			UnsafeShortcutWarnings:    []string{"Do not place Telegram API hash, phone codes, Telegram session files, SMTP passwords, or OAuth tokens in local workspaces.", "Do not silently join groups or send messages without archive evidence and execution gates."},
		},
		{
			ID:                        "voice-files-rag-media",
			Area:                      "media",
			RequestedFeature:          "Voice chat, browser TTS, 100 MiB file uploads, ASR/VAD/diarization, document/image extraction, and uploaded-file RAG management.",
			Status:                    combinedAssertionStatus(voiceAssertion, rag),
			Utility:                   "high",
			Risk:                      "medium",
			EvidenceCount:             voiceAssertion.EvidenceCount + rag.EvidenceCount + len(mediaWorkspace.Assets),
			CodeSurfaces:              []string{"media.Store", "media.VoiceReadiness", "media.ExtractionJobs", "media.RAGIndex", "Scripts/media/extract_document_text.py", "Scripts/media/rag_embedding_worker.py"},
			UIRoutes:                  []string{"/manax/media", "/manax/media/rag", "/manax/deployment"},
			APIRoutes:                 []string{"/manax/api/media/assets", "/manax/api/media/voice-readiness", "/manax/api/media/extraction-jobs", "/manax/api/media/rag-index", "/manax/api/media/rag-search", "/manax/api/media/rag-embeddings"},
			BlockingControls:          []string{"100 MiB upload cap", "MANAX_ENABLE_MEDIA_WORKER risk phrase", "server-side extractor command allowlist", "loudest-average-speech speaker policy", "RAG approval gates"},
			RequiredExternalContracts: []string{"ASR command", "VAD command", "diarization command", "OCR/document parser command", "optional embedding worker command", "sandboxing profile for extractors"},
			MissingDeploymentEvidence: append(mergeAssertionFindings(voiceAssertion, rag), voiceConfigFindings(voice)...),
			RecommendedNextActions:    []string{"Configure ASR/VAD/diarization/OCR/parser commands through env handles only after installing the voice stack.", "Validate audio and document fixture reports before allowing extracted text into RAG.", "Keep browser TTS as the default lightweight speech output path unless a deployment-owned TTS bridge is added."},
			AcceptanceCriteria:        []string{"Voice and RAG assertions are deployment-ready.", "Uploaded audio assets have transcript, diarization provenance, selected speaker policy evidence, and searchable RAG chunks when approved.", "Extractor commands cannot be supplied by browser requests."},
			UnsafeShortcutWarnings:    []string{"Do not execute browser-supplied extractor commands.", "Do not treat unproven OCR/ASR text as high-confidence RAG evidence without provenance and fixture checks."},
		},
		{
			ID:                        "auto-trading-loop-strategy-governance",
			Area:                      "automation",
			RequestedFeature:          "Advanced strategy development, pump-premise research, PAMM/LAMM coefficient selection, auto-trading loop, PnL/drawdown reporting, and source-backed strategy evidence.",
			Status:                    autoTradingStatus(cryptoWorkspace),
			Utility:                   "very_high",
			Risk:                      "high",
			EvidenceCount:             len(cryptoWorkspace.Strategies) + len(cryptoWorkspace.StrategyApplications) + len(cryptoWorkspace.AutoTradingRuns) + len(cryptoWorkspace.ProviderPnLAttributions),
			CodeSurfaces:              []string{"cryptoops.TradingStrategy", "cryptoops.PlanStrategyApplication", "cryptoops.RunAutoTradingKernel", "cryptoops.BuildStrategyGovernanceReport", "cryptoops.SimulateAutoTradingRun", "forecasting crypto source registry"},
			UIRoutes:                  []string{"/manax/crypto", "/manax/crypto/readiness", "/manax/crypto/reconciliation", "/manax/crypto/pnl", "/manax/forecasts"},
			APIRoutes:                 []string{"/manax/api/crypto/strategies", "/manax/api/crypto/strategy-applications", "/manax/api/crypto/auto-trading-kernel", "/manax/api/crypto/auto-trading-simulation", "/manax/api/crypto/strategy-governance", "/manax/api/crypto/provider-pnl-attribution"},
			BlockingControls:          []string{"paper/manual-first mode", "idempotency reservation", "portfolio freshness", "drawdown kill-switch", "precision/min-notional filters", "fee model", "latency/rate-limit model", "reconciliation hard stop"},
			RequiredExternalContracts: []string{"exchange account with withdrawal-disabled trading scope for trading", "provider fixtures", "portfolio state source", "market data source provenance", "strategy evidence provenance", "operator liability and automation terms"},
			MissingDeploymentEvidence: autoTradingMissingEvidence(cryptoWorkspace),
			RecommendedNextActions:    []string{"Treat pump-premise strategies as high-risk hypotheses and require source-backed evidence plus paper simulation before application.", "Require strategy application confidence, supported assets, and source facts in the strategy catalog before enabling Apply.", "Keep live scheduler disabled until provider reconciliation, precision filters, fees, balances, rate limits, and drawdown kill switches have fixture-backed evidence."},
			AcceptanceCriteria:        []string{"At least one strategy has evidence rows, supported assets/providers, explicit status, and confidence.", "At least one paper or manual auto-trading run exists before live mode.", "Live mode reports zero blocker findings with fresh portfolio, precision filters, fee/rate-limit models, provider fixtures, and reconciliation evidence."},
			UnsafeShortcutWarnings:    []string{"Do not present pump prediction as guaranteed return or financial advice.", "Do not allow live strategy execution only because a strategy exists; readiness must depend on evidence and controls."},
		},
		{
			ID:                        "governance-webhook-tax-ui-coverage",
			Area:                      "governance",
			RequestedFeature:          "Webhook verification, tax/accounting export, deployment readiness, full UI/PWA parity report, and downloadable runbooks/CSV evidence.",
			Status:                    combinedAssertionStatus(webhook, tax),
			Utility:                   "high",
			Risk:                      "medium",
			EvidenceCount:             webhook.EvidenceCount + tax.EvidenceCount,
			CodeSurfaces:              []string{"deployment.BuildReadinessReport", "deployment.BuildDeploymentExecutionPlan", "deployment.BuildOperatorImplementationDossier", "manaxui buildUICoverageReport", "cryptoops tax profiles"},
			UIRoutes:                  []string{"/manax/coverage", "/manax/deployment", "/manax/deployment/plan", "/manax/deployment/dossier", "/manax/live/deployment"},
			APIRoutes:                 []string{"/manax/api/ui/coverage", "/manax/api/deployment/readiness", "/manax/api/deployment/execution-plan", "/manax/api/deployment/operator-dossier", "/manax/api/crypto/tax-profiles"},
			BlockingControls:          []string{"no-secret exports", "redacted fixtures", "webhook signature/verifier profiles", "jurisdiction-specific adapter boundary"},
			RequiredExternalContracts: []string{"provider webhook verifier profile", "redacted webhook fixtures", "tax/accounting adapter profile", "operator review of exported fields"},
			MissingDeploymentEvidence: mergeAssertionFindings(webhook, tax),
			RecommendedNextActions:    []string{"Use the operator dossier as the first page for cross-feature readiness triage.", "Keep UI coverage findings updated as new backend features are added.", "Run Markdown/CSV exports through secret scanning before sharing externally."},
			AcceptanceCriteria:        []string{"Operator dossier, deployment plan, readiness matrix, and UI coverage matrix are all visible in the PWA shell.", "Webhook verification and tax/accounting assertions are deployment-ready.", "Exports contain no secret values."},
			UnsafeShortcutWarnings:    []string{"Do not infer webhook correctness from a single generic HMAC path when the provider requires account-side verification.", "Do not label generic tax CSV as jurisdiction-specific tax advice."},
		},
	}
	sort.SliceStable(reviews, func(left int, right int) bool {
		if reviews[left].Risk != reviews[right].Risk {
			return riskRank(reviews[left].Risk) > riskRank(reviews[right].Risk)
		}
		if reviews[left].Utility != reviews[right].Utility {
			return utilityRank(reviews[left].Utility) > utilityRank(reviews[right].Utility)
		}
		return reviews[left].ID < reviews[right].ID
	})
	return reviews
}

func buildUIRepresentationFindings() []UIRepresentationFinding {
	return []UIRepresentationFinding{
		{Page: "/manax/finance", Status: "covered", Capability: "Financial operation ledger, exports, provider catalogue, and operation drill-down.", Risk: "Without this page, payments/remittance evidence would be hidden behind raw JSON."},
		{Page: "/manax/live/direct", Status: "covered", Capability: "Direct-live provider dispatch previews, provider manifests, and execution gates.", Risk: "Live provider submission must not be hidden in background code."},
		{Page: "/manax/live/operations", Status: "covered", Capability: "Recorded fixtures, lifecycle events, WalletConnect policies, and tax export profiles.", Risk: "Operator needs evidence before trusting live finance or crypto actions."},
		{Page: "/manax/live/sidecars", Status: "covered", Capability: "Wallet bridge, webhook verification, Telegram sidecar, and tax profile controls.", Risk: "Deployment-owned sidecars need explicit inspection surfaces."},
		{Page: "/manax/crypto/readiness", Status: "covered", Capability: "Trading readiness wizard, provider metadata, cost basis, and auto-trading safety prerequisites.", Risk: "Auto-trading should not start from a generic strategy page without provider readiness."},
		{Page: "/manax/comms", Status: "covered", Capability: "E-mail/Telegram gateway manifests, dispatch form, archive, and Telegram bridge policy.", Risk: "Agent communication must remain inspectable and deletable by the operator."},
		{Page: "/manax/media + /manax/media/rag", Status: "covered", Capability: "File upload management, voice readiness, extraction jobs, RAG index/search/approval, and embedding gate.", Risk: "RAG provenance and extraction quality need a dedicated management page."},
		{Page: "/manax/deployment/dossier", Status: "covered", Capability: "Consolidated operator dossier for feature parity, deployment blockers, UI coverage, and technical plan.", Risk: "Without a dossier, separate readiness pages can create false confidence."},
		{Page: "/manax/people", Status: "partial", Capability: "Personal-memory, skills, relationships, intentions, and reviewable claims.", Risk: "Inference-heavy records require provenance, review, retention, and deletion controls.", NextControl: "Add a first-class inference confidence and provenance comparison widget for emotional/intent/social claims."},
		{Page: "/manax/crypto", Status: "partial", Capability: "Strategy development catalogue with progress, confidence, source facts, and Apply workflow.", Risk: "The backend has strategies and applications, but a more explicit strategy-lab dashboard would reduce operator ambiguity.", NextControl: "Add a dedicated Strategy Lab page grouping strategy status, progress, confidence, assets, source evidence, apply controls, and PnL drill-down."},
	}
}

func buildTechnicalPlanPhases() []TechnicalPlanPhase {
	return []TechnicalPlanPhase{
		{
			ID:                 "phase-01-governance-contracts-first",
			Objective:          "Make deployment contracts, evidence, and policy gates the prerequisite for every live financial, exchange, wallet, and communication action.",
			Actions:            []string{"Keep all generated contract templates in needs_review until provider terms and jurisdiction rules are filled.", "Require active KYC, region, sanctions, merchant-category, custody, fee, withdrawal, signer, webhook, fixture, sandbox, and liability identifiers before production use.", "Add or update fixture capture for every provider and operation family."},
			AcceptanceCriteria: []string{"No live operation family reports missing active contract or missing recorded fixture.", "Exports and workspaces contain only env:/vault: handles, digests, redacted previews, and policy identifiers.", "go test ./... passes after every contract schema change."},
			RegressionRisk:     "Low code risk, high operational risk if contracts are bypassed or falsely marked active.",
		},
		{
			ID:                 "phase-02-communications-archive-and-sidecars",
			Objective:          "Ensure Hermes e-mail and Telegram activity is explicit, archived, rate-limited, and visible to the operator.",
			Actions:            []string{"Configure SMTP/e-mail bridge and Telegram MTProto sidecar through env/vault handles.", "Keep Telegram sessions in a per-user sidecar session root.", "Archive dispatch, response preview, provider message id, target preview, and findings for every communication action."},
			AcceptanceCriteria: []string{"/manax/comms archive contains e-mail and Telegram evidence rows.", "Communication capability audit reports all requested operations as ready.", "Flood-wait, recipient validation, and SEND confirmation remain enforced."},
			RegressionRisk:     "Medium; hidden sidecar state or missing archive rows would undermine auditability.",
		},
		{
			ID:                 "phase-03-media-voice-rag-provenance",
			Objective:          "Move voice input, uploaded files, extraction, diarization, and RAG indexing from storage-only readiness to fixture-backed trusted retrieval.",
			Actions:            []string{"Install ASR, VAD, diarization, OCR, and document parser commands through deployment scripts or env handles.", "Validate audio and document extraction fixtures before approving chunks for RAG.", "Keep browser TTS as the lightweight default output path and avoid server-side TTS secrets unless a deployment bridge is added."},
			AcceptanceCriteria: []string{"Voice readiness reports ASR/VAD/diarization configured and worker enabled only with the explicit risk phrase.", "Audio fixtures verify transcript snippets, diarization timing, and loudest-average-speech speaker selection.", "RAG chunks carry asset, extraction, digest, approval, and provenance metadata."},
			RegressionRisk:     "Medium; untrusted extractor commands or unproven OCR/ASR text can poison RAG context.",
		},
		{
			ID:                 "phase-04-exchange-and-wallet-provider-hardening",
			Objective:          "Treat each exchange, signer, and smart-contract bridge as provider-specific rather than generic HTTP execution.",
			Actions:            []string{"Create provider-specific fixtures for signing, nonce, timestamp, precision, min-notional, fees, balances, fills, status, cancel, and replace.", "Use withdrawal-disabled read-only/trading keys for exchange fixture capture where possible.", "Route on-chain signing and broadcast through WalletConnect, hardware-wallet, HSM/MPC, or external signer sidecar."},
			AcceptanceCriteria: []string{"Provider conformance and live-readiness reports show no blockers for selected providers.", "Wallet bridge dispatches include simulation/gas/nonce/broadcast policy evidence.", "Raw private keys and seed phrases are rejected by request validators and absent from logs."},
			RegressionRisk:     "High; small signing, precision, or nonce mistakes can create failed or unintended financial operations.",
		},
		{
			ID:                 "phase-05-auto-trading-production-loop",
			Objective:          "Promote strategy development to a controlled auto-trading lifecycle with portfolio state, reconciliation, cancel/replace policy, precision filters, fee models, latency/rate-limit models, and drawdown kill-switches.",
			Actions:            []string{"Require strategy evidence, supported assets/providers, confidence, and paper/manual application before live execution.", "Require fresh portfolio state, provider balance/fill reconciliation, and stale-order policy before each scheduler pass.", "Persist run, decision, intent, live execution, reconciliation, PnL, and audit-correlation evidence for every auto-trading pass."},
			AcceptanceCriteria: []string{"Auto-trading live mode cannot start without zero blocker findings.", "Every live order has a correlation chain from strategy application to reconciliation and PnL attribution.", "Drawdown, max-order-notional, max-run-notional, min-notional, precision, fees, latency, and rate-limit gates are fixture-tested."},
			RegressionRisk:     "High; concurrency, stale balances, unreconciled fills, or missing kill-switches can produce cascading losses.",
		},
		{
			ID:                 "phase-06-ui-ux-operator-parity",
			Objective:          "Keep the PWA aligned with backend capabilities so the operator can inspect, export, and disable every high-impact feature.",
			Actions:            []string{"Maintain /manax/coverage, /manax/deployment, /manax/deployment/plan, and /manax/deployment/dossier as parity dashboards.", "Add a dedicated Strategy Lab page if strategy iteration becomes a primary workflow.", "Add clearer deletion/export controls for communication archives, RAG assets, and inference-heavy people-memory claims."},
			AcceptanceCriteria: []string{"Every new authenticated API route has a corresponding UI coverage row or a documented intentionally_hidden reason.", "PWA service worker caches the new dashboard routes.", "Operator-facing pages show disabled-state reasons rather than silently hiding blocked actions."},
			RegressionRisk:     "Low to medium; UI omissions create operator error even when backend gates are correct.",
		},
	}
}

func findCapabilityAssertion(assertions []CapabilityAssertion, capability string) CapabilityAssertion {
	for _, assertion := range assertions {
		if assertion.Capability == capability {
			return assertion
		}
	}
	return CapabilityAssertion{Capability: capability, Required: true, Findings: []string{"capability assertion was not found"}}
}

func combinedAssertionStatus(assertions ...CapabilityAssertion) string {
	missing := false
	notReady := false
	for _, assertion := range assertions {
		if !assertion.CodeSurfacePresent {
			missing = true
		}
		if !assertion.DeploymentReady {
			notReady = true
		}
	}
	if missing {
		return OperatorDossierStatusMissingCode
	}
	if notReady {
		return OperatorDossierStatusCoveredNotLiveReady
	}
	return OperatorDossierStatusReady
}

func mergeAssertionFindings(assertions ...CapabilityAssertion) []string {
	seen := map[string]struct{}{}
	findings := make([]string, 0)
	for _, assertion := range assertions {
		for _, finding := range assertion.Findings {
			finding = strings.TrimSpace(finding)
			if finding == "" {
				continue
			}
			key := assertion.Capability + ": " + finding
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			findings = append(findings, key)
		}
	}
	if len(findings) == 0 {
		return nil
	}
	sort.Strings(findings)
	return findings
}

func voiceConfigFindings(voice media.VoiceReadiness) []string {
	findings := make([]string, 0, 5)
	if !voice.ASRConfigured {
		findings = append(findings, voice.ASRCommandEnv+": ASR command is not configured")
	}
	if !voice.VADConfigured {
		findings = append(findings, voice.VADCommandEnv+": VAD command is not configured")
	}
	if !voice.DiarizationConfigured {
		findings = append(findings, voice.DiarizationCommandEnv+": diarization command is not configured")
	}
	if !voice.OCRConfigured {
		findings = append(findings, voice.OCRCommandEnv+": OCR command is not configured")
	}
	if !voice.DocumentParserConfigured {
		findings = append(findings, voice.DocumentParserCommandEnv+": document parser command is not configured")
	}
	return findings
}

func autoTradingStatus(workspace cryptoops.Workspace) string {
	if len(workspace.Strategies) == 0 && len(workspace.StrategyApplications) == 0 && len(workspace.AutoTradingRuns) == 0 {
		return OperatorDossierStatusPartial
	}
	if len(workspace.AutoTradingRuns) == 0 || len(workspace.ProviderPnLAttributions) == 0 || len(workspace.SymbolMetadata) == 0 {
		return OperatorDossierStatusCoveredNotLiveReady
	}
	return OperatorDossierStatusReady
}

func autoTradingMissingEvidence(workspace cryptoops.Workspace) []string {
	findings := make([]string, 0, 8)
	if len(workspace.Strategies) == 0 {
		findings = append(findings, "no persisted strategy catalogue entries")
	}
	if len(workspace.StrategyApplications) == 0 {
		findings = append(findings, "no strategy application records")
	}
	if len(workspace.AutoTradingRuns) == 0 {
		findings = append(findings, "no paper/manual/live auto-trading run evidence")
	}
	if len(workspace.SymbolMetadata) == 0 {
		findings = append(findings, "no symbol precision/min-notional/fee/rate-limit metadata")
	}
	if len(workspace.ProviderAccountSnapshots) == 0 {
		findings = append(findings, "no read-only provider balance/fill snapshots")
	}
	if len(workspace.ProviderPnLAttributions) == 0 {
		findings = append(findings, "no provider PnL attribution rows")
	}
	if len(workspace.LiveExchangeOrderReconciliations) == 0 {
		findings = append(findings, "no live order status/cancel/replace reconciliation rows")
	}
	return findings
}

func writeMarkdownList(builder *strings.Builder, title string, values []string) {
	if len(values) == 0 {
		return
	}
	builder.WriteString(title)
	builder.WriteString(":\n")
	for _, value := range values {
		builder.WriteString("- ")
		builder.WriteString(value)
		builder.WriteByte('\n')
	}
	builder.WriteByte('\n')
}
