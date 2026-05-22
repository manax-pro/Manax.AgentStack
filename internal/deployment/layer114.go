package deployment

import (
	"fmt"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// OperatorConformanceReport is the layer114 view that turns evidence maturity into provider-schema lint, mock-scenario, signature-verifier, and activation-link decisions.
type OperatorConformanceReport struct {
	// GeneratedAt is the UTC time when the conformance report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that added this report.
	Layer string `json:"layer"`
	// Summary stores compact counters across fixture lint, mock scenarios, signature bridge, and activation links.
	Summary map[string]int `json:"summary"`
	// FixtureSchemaLint stores provider-specific fixture schema validation rows.
	FixtureSchemaLint cryptoops.ProviderFixtureSchemaLintReport `json:"fixture_schema_lint"`
	// ProviderMockScenarios stores deterministic mock lifecycle scenario coverage.
	ProviderMockScenarios cryptoops.ProviderMockScenarioReport `json:"provider_mock_scenarios"`
	// SignatureVerifierBridge describes the no-secret API contract for external evidence-pack signature verification.
	SignatureVerifierBridge SignatureVerifierBridgeSpec `json:"signature_verifier_bridge"`
	// ExchangeActivationDrilldown links exchange registry rows to the blocking activation gate.
	ExchangeActivationDrilldown []ExchangeActivationDrilldownRow `json:"exchange_activation_drilldown"`
	// PlaywrightE2E describes browser-level smoke tests added for the maturity and conformance surfaces.
	PlaywrightE2E PlaywrightE2ESpec `json:"playwright_e2e"`
	// UIActions lists concrete WebUI/PWA actions closed by this layer.
	UIActions []OperatorConformanceUIAction `json:"ui_actions"`
	// FurtherImprovements lists only improvements that remain materially useful after layer114.
	FurtherImprovements []OperatorConformanceImprovement `json:"further_improvements"`
	// ProhibitedShortcuts lists implementation shortcuts that remain rejected.
	ProhibitedShortcuts []string `json:"prohibited_shortcuts"`
	// Explanation states the no-secret and no-unrestricted-live-execution boundary.
	Explanation string `json:"explanation"`
}

// SignatureVerifierBridgeSpec documents the no-secret evidence-signature verification bridge contract.
type SignatureVerifierBridgeSpec struct {
	// Route is the authenticated API route that evaluates external verification metadata.
	Route string `json:"route"`
	// Method is the HTTP method used by the route.
	Method string `json:"method"`
	// RequiredFields lists request fields needed for a verified result.
	RequiredFields []string `json:"required_fields"`
	// AcceptedSignerReferences lists non-secret signer-reference prefixes allowed by the local gate.
	AcceptedSignerReferences []string `json:"accepted_signer_references"`
	// AcceptedExternalStatuses lists deployment verifier statuses that can pass the local gate.
	AcceptedExternalStatuses []string `json:"accepted_external_statuses"`
	// AcceptanceCriteria lists objective pass/fail criteria for CI and operator review.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// Boundary explains why the bridge stores digests and external verdicts rather than raw signatures or keys.
	Boundary string `json:"boundary"`
}

// ExchangeActivationDrilldownRow links one exchange registry row to activation-gate evidence.
type ExchangeActivationDrilldownRow struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol"`
	// RegistryStatus is the pass, warn, or block status from the exchange execution registry.
	RegistryStatus string `json:"registry_status"`
	// ActivationStatus is the operation-level activation status for exchange_order.
	ActivationStatus string `json:"activation_status"`
	// ExternalDispatchAllowed reports whether the activation gate currently permits exchange dispatch.
	ExternalDispatchAllowed bool `json:"external_dispatch_allowed"`
	// ActivationGateRoute is the WebUI route where the blocking gate can be inspected.
	ActivationGateRoute string `json:"activation_gate_route"`
	// BlockingControls lists activation blockers inherited from the exchange_order operation gate.
	BlockingControls []string `json:"blocking_controls,omitempty"`
	// Warnings lists operation-level activation warnings.
	Warnings []string `json:"warnings,omitempty"`
	// RegistryFindings lists registry findings for this provider/symbol row.
	RegistryFindings []cryptoops.PolicyFinding `json:"registry_findings,omitempty"`
	// DisabledReason is the exact UI reason to display next to order controls.
	DisabledReason string `json:"disabled_reason,omitempty"`
	// Status is pass, warn, or block for the combined row.
	Status string `json:"status"`
}

// PlaywrightE2ESpec describes browser-level checks for the layer113 and layer114 operator pages.
type PlaywrightE2ESpec struct {
	// Script is the repository script that performs the smoke test.
	Script string `json:"script"`
	// CoveredRoutes lists browser routes covered by the smoke test.
	CoveredRoutes []string `json:"covered_routes"`
	// RequiredEnvironment lists environment variables needed to run the test against a deployed instance.
	RequiredEnvironment []string `json:"required_environment"`
	// AcceptanceCriteria lists expected browser assertions.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
}

// OperatorConformanceUIAction describes a concrete UI action closed by the conformance layer.
type OperatorConformanceUIAction struct {
	// ID is the stable action identifier.
	ID string `json:"id"`
	// Area is deployment, crypto, evidence, UI, or CI.
	Area string `json:"area"`
	// Status is implemented, partial, or recommended.
	Status string `json:"status"`
	// Utility ranks expected operator value.
	Utility string `json:"utility"`
	// Risk ranks implementation, provider, or privacy risk.
	Risk string `json:"risk"`
	// Route is the WebUI or API route associated with the action.
	Route string `json:"route"`
	// Description explains the operator-facing behavior.
	Description string `json:"description"`
}

// OperatorConformanceImprovement describes a remaining useful improvement after layer114.
type OperatorConformanceImprovement struct {
	// ID is the stable improvement identifier.
	ID string `json:"id"`
	// Utility ranks the expected value of the improvement.
	Utility string `json:"utility"`
	// Risk ranks regression, provider, privacy, or compliance risk.
	Risk string `json:"risk"`
	// Rationale explains why the item remains useful and non-duplicative.
	Rationale string `json:"rationale"`
	// NextStep describes the precise next engineering action.
	NextStep string `json:"next_step"`
}

// BuildOperatorConformanceReport assembles the layer114 conformance report from existing no-secret workspaces and reports.
func BuildOperatorConformanceReport(readiness ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) OperatorConformanceReport {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	activation := BuildOperatorActivationReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	maturity := BuildOperatorEvidenceMaturityReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	fixtureLint := cryptoops.BuildProviderFixtureSchemaLintReport(cryptoWorkspace, now)
	mockScenarios := cryptoops.BuildProviderMockScenarioReport(cryptoWorkspace, now)
	links := buildExchangeActivationDrilldown(maturity.ExchangeExecutionRegistry, activation)
	return OperatorConformanceReport{GeneratedAt: now, Layer: "layer114_operator_conformance", Summary: summarizeOperatorConformance(fixtureLint, mockScenarios, links), FixtureSchemaLint: fixtureLint, ProviderMockScenarios: mockScenarios, SignatureVerifierBridge: buildSignatureVerifierBridgeSpec(), ExchangeActivationDrilldown: links, PlaywrightE2E: buildPlaywrightE2ESpec(), UIActions: buildOperatorConformanceUIActions(), FurtherImprovements: buildOperatorConformanceFurtherImprovements(), ProhibitedShortcuts: buildOperatorConformanceProhibitedShortcuts(), Explanation: "Layer114 adds provider-specific fixture schema linting, deterministic provider mock lifecycle scenarios, external evidence signature verifier metadata, Playwright route coverage, and direct UI drill-down from exchange registry rows to blocking activation gates. It remains no-secret and does not implement unrestricted live payments, exchange signing, withdrawals, staking, or smart-contract broadcast."}
}

// ExportOperatorConformanceMarkdown converts a conformance report into a compact operator runbook.
func ExportOperatorConformanceMarkdown(report OperatorConformanceReport) string {
	var b strings.Builder
	b.WriteString("# Manax operator conformance\n\n")
	b.WriteString("Generated: ")
	b.WriteString(report.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(report.Layer)
	b.WriteString("\n\n")
	b.WriteString(report.Explanation)
	b.WriteString("\n\n## Summary\n\n")
	writeIntMap(&b, report.Summary)
	b.WriteString("\n## Provider fixture schema lint\n\n")
	for _, row := range report.FixtureSchemaLint.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.OperationKind)
		b.WriteString(": ")
		b.WriteString(row.Status)
		if row.FixtureSetID != "" {
			b.WriteString("; fixture_set=")
			b.WriteString(row.FixtureSetID)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Provider mock scenarios\n\n")
	for _, row := range report.ProviderMockScenarios.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.ScenarioID)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; route=")
		b.WriteString(row.Route)
		b.WriteString("\n")
	}
	b.WriteString("\n## Signature verifier bridge\n\n")
	b.WriteString("- route: ")
	b.WriteString(report.SignatureVerifierBridge.Route)
	b.WriteString("\n- boundary: ")
	b.WriteString(report.SignatureVerifierBridge.Boundary)
	b.WriteString("\n")
	writeMarkdownList(&b, "Acceptance criteria", report.SignatureVerifierBridge.AcceptanceCriteria)
	b.WriteString("\n## Exchange activation drill-down\n\n")
	for _, row := range report.ExchangeActivationDrilldown {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.Symbol)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; registry=")
		b.WriteString(row.RegistryStatus)
		b.WriteString("; activation=")
		b.WriteString(row.ActivationStatus)
		if row.DisabledReason != "" {
			b.WriteString("; disabled=")
			b.WriteString(row.DisabledReason)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Playwright E2E\n\n")
	b.WriteString("- script: ")
	b.WriteString(report.PlaywrightE2E.Script)
	b.WriteString("\n")
	writeMarkdownList(&b, "Covered routes", report.PlaywrightE2E.CoveredRoutes)
	b.WriteString("\n## UI actions\n\n")
	for _, action := range report.UIActions {
		b.WriteString("- ")
		b.WriteString(action.ID)
		b.WriteString(": ")
		b.WriteString(action.Status)
		b.WriteString("; ")
		b.WriteString(action.Description)
		b.WriteString("\n")
	}
	b.WriteString("\n## Remaining improvements\n\n")
	for _, improvement := range report.FurtherImprovements {
		b.WriteString("- ")
		b.WriteString(improvement.ID)
		b.WriteString(": utility=")
		b.WriteString(improvement.Utility)
		b.WriteString("; risk=")
		b.WriteString(improvement.Risk)
		b.WriteString("; next=")
		b.WriteString(improvement.NextStep)
		b.WriteString("\n")
	}
	b.WriteString("\n## Prohibited shortcuts\n\n")
	for _, shortcut := range report.ProhibitedShortcuts {
		b.WriteString("- ")
		b.WriteString(shortcut)
		b.WriteString("\n")
	}
	return b.String()
}

// buildSignatureVerifierBridgeSpec returns the API contract for external signature verification metadata.
func buildSignatureVerifierBridgeSpec() SignatureVerifierBridgeSpec {
	return SignatureVerifierBridgeSpec{Route: "/manax/api/deployment/evidence-signature-verification", Method: "POST", RequiredFields: []string{"algorithm", "content_digest_sha256", "signature_digest_sha256", "signer_reference", "external_verification_status"}, AcceptedSignerReferences: []string{"env:", "vault:", "hardware:", "external:"}, AcceptedExternalStatuses: []string{cryptoops.EvidenceSignatureVerificationStatusVerified}, AcceptanceCriteria: []string{"request content_digest_sha256 matches the current evidence pack digest", "signature_digest_sha256 is a digest of the detached signature and not raw signature text", "signer_reference is a non-secret handle", "deployment-owned verifier reports verified", "no private signing key, raw signature, or hardware pairing secret is stored"}, Boundary: "The route accepts no-secret verifier metadata only. Cryptographic verification against real keys must remain in deployment-owned CI, HSM, hardware-wallet, or signer-bridge tooling."}
}

// buildPlaywrightE2ESpec describes the browser smoke coverage added for operator evidence pages.
func buildPlaywrightE2ESpec() PlaywrightE2ESpec {
	return PlaywrightE2ESpec{Script: "Scripts/pwa_e2e_playwright.mjs", CoveredRoutes: []string{"/manax/deployment/maturity", "/manax/deployment/conformance", "/manax/api/deployment/evidence-maturity", "/manax/api/deployment/operator-conformance"}, RequiredEnvironment: []string{"MANAX_E2E_BASE_URL", "MANAX_E2E_PASSWORD", "MANAX_E2E_USERNAME optional"}, AcceptanceCriteria: []string{"authenticated browser can open maturity and conformance pages", "fixture upload controls are visible on the maturity page", "fixture schema lint and mock scenario sections render on the conformance page", "service worker cache marker includes manax-shell-v114"}}
}

// buildExchangeActivationDrilldown creates UI rows linking exchange metadata findings to the exchange_order activation gate.
func buildExchangeActivationDrilldown(registry cryptoops.ExchangeExecutionRegistryReport, activation OperatorActivationReport) []ExchangeActivationDrilldownRow {
	exchangeGate := LiveOperationActivationReview{Operation: cryptoops.LiveOperationExchangeOrder, Status: ActivationGateStatusBlock, BlockingControls: []string{"exchange_order activation gate not found"}}
	for _, gate := range activation.LiveOperations {
		if gate.Operation == cryptoops.LiveOperationExchangeOrder {
			exchangeGate = gate
			break
		}
	}
	rows := make([]ExchangeActivationDrilldownRow, 0, len(registry.Rows))
	for _, registryRow := range registry.Rows {
		status := registryRow.Status
		if exchangeGate.Status == ActivationGateStatusBlock {
			status = cryptoops.EvidenceStatusBlock
		} else if exchangeGate.Status == ActivationGateStatusWarn && status == cryptoops.EvidenceStatusPass {
			status = cryptoops.EvidenceStatusWarn
		}
		disabled := joinDisabledReason(registryRow.Findings, exchangeGate.BlockingControls, exchangeGate.Warnings)
		rows = append(rows, ExchangeActivationDrilldownRow{Provider: registryRow.Provider, Symbol: registryRow.Symbol, RegistryStatus: registryRow.Status, ActivationStatus: exchangeGate.Status, ExternalDispatchAllowed: exchangeGate.ExternalDispatchAllowed, ActivationGateRoute: "/manax/deployment/activation?operation=" + cryptoops.LiveOperationExchangeOrder + "&provider=" + registryRow.Provider + "&symbol=" + registryRow.Symbol, BlockingControls: exchangeGate.BlockingControls, Warnings: exchangeGate.Warnings, RegistryFindings: registryRow.Findings, DisabledReason: disabled, Status: status})
	}
	return rows
}

// buildOperatorConformanceUIActions lists UI and API work completed by layer114.
func buildOperatorConformanceUIActions() []OperatorConformanceUIAction {
	return []OperatorConformanceUIAction{
		{ID: "provider_fixture_schema_lint", Area: "evidence", Status: "implemented", Utility: "very_high", Risk: "medium", Route: "/manax/api/deployment/operator-conformance", Description: "Provider-specific fixture schema linting now highlights missing exchange request and response fields before activation."},
		{ID: "provider_mock_lifecycle_scenarios", Area: "CI", Status: "implemented", Utility: "very_high", Risk: "medium", Route: "/manax/deployment/conformance", Description: "Partial-fill, cancel/replace, fee-rebate, and webhook-lifecycle mock scenarios are visible as deterministic no-live conformance rows."},
		{ID: "external_signature_verifier_metadata", Area: "deployment", Status: "implemented", Utility: "high", Risk: "medium", Route: "/manax/api/deployment/evidence-signature-verification", Description: "Evidence packs can be checked against no-secret external verifier metadata without storing raw signatures or keys."},
		{ID: "exchange_registry_activation_drilldown", Area: "crypto", Status: "implemented", Utility: "high", Risk: "low", Route: "/manax/deployment/conformance", Description: "Exchange registry rows now link directly to the blocking activation gate and expose disabled-state reasons."},
		{ID: "playwright_operator_pages", Area: "UI", Status: "implemented", Utility: "high", Risk: "low", Route: "Scripts/pwa_e2e_playwright.mjs", Description: "Browser smoke coverage includes the maturity and conformance operator pages while remaining optional when Playwright is not installed."},
	}
}

// buildOperatorConformanceFurtherImprovements lists remaining non-duplicative improvements after layer114.
func buildOperatorConformanceFurtherImprovements() []OperatorConformanceImprovement {
	return []OperatorConformanceImprovement{
		{ID: "fixture_schema_version_registry", Utility: "very_high", Risk: "medium", Rationale: "Provider field expectations should be versioned by provider API family so schema drift can be reviewed without code archaeology.", NextStep: "Add a no-secret versioned schema registry with provider API version, fixture-set digest, and reviewed-by metadata."},
		{ID: "mock_scenario_replay_transcripts", Utility: "high", Risk: "medium", Rationale: "Mock scenarios currently describe conformance coverage; replay transcripts would let CI diff expected lifecycle transitions exactly.", NextStep: "Persist deterministic mock transcripts as redacted fixture evidence and compare them in CI."},
		{ID: "signed_evidence_pack_import_gate", Utility: "high", Risk: "medium", Rationale: "Signature metadata is verified, but importing evidence packs should be guarded by the same verifier result.", NextStep: "Add an import endpoint that refuses unsigned or stale evidence packs unless an operator explicitly selects review-only mode."},
		{ID: "ui_privacy_redaction_preview_tests", Utility: "high", Risk: "low", Rationale: "Communication archive privacy previews are sensitive and need browser-level assertions for collapsed defaults and click-through behavior.", NextStep: "Extend Playwright smoke tests to verify that raw communication bodies are not visible before click-through."},
		{ID: "provider_terms_and_region_pack", Utility: "very_high", Risk: "high", Rationale: "Exchange and payment providers change regional availability and restricted-use terms outside the generic codebase.", NextStep: "Add deployment-owned terms/region packs with signed review status and expiration dates."},
	}
}

// buildOperatorConformanceProhibitedShortcuts lists shortcuts that remain rejected after the conformance layer.
func buildOperatorConformanceProhibitedShortcuts() []string {
	return []string{
		"Do not treat fixture schema lint pass as proof that provider KYC, region, restricted-use, withdrawal, staking, or account permissions are valid.",
		"Do not store raw provider secrets, private keys, seed phrases, Telegram session files, SMTP passwords, card data, webhook secrets, or raw detached signatures in workspace JSON, logs, browser storage, or fixtures.",
		"Do not bypass external signer, WalletConnect, HSM, or hardware-wallet boundaries by implementing a generic hot-wallet executor in this repository.",
		"Do not enable automatic trading, remittance, high-risk checkout, withdrawal, staking, or smart-contract broadcast because a mock scenario passes; mocks are conformance scaffolds only.",
	}
}

// summarizeOperatorConformance builds compact counters for the layer114 report.
func summarizeOperatorConformance(fixtureLint cryptoops.ProviderFixtureSchemaLintReport, mockScenarios cryptoops.ProviderMockScenarioReport, links []ExchangeActivationDrilldownRow) map[string]int {
	summary := map[string]int{"fixture_lint_rows": len(fixtureLint.Rows), "mock_scenario_rows": len(mockScenarios.Rows), "exchange_activation_links": len(links)}
	for key, value := range fixtureLint.Summary {
		summary["fixture_"+key] = value
	}
	for key, value := range mockScenarios.Summary {
		summary["mock_"+key] = value
	}
	for _, row := range links {
		summary["exchange_link_"+row.Status]++
	}
	return summary
}

// joinDisabledReason creates a compact UI reason from registry findings and activation blockers.
func joinDisabledReason(findings []cryptoops.PolicyFinding, blockers []string, warnings []string) string {
	parts := make([]string, 0, len(findings)+len(blockers)+len(warnings))
	for _, finding := range findings {
		parts = append(parts, finding.Code+": "+finding.Message)
	}
	for _, blocker := range blockers {
		parts = append(parts, "activation_blocker: "+blocker)
	}
	for _, warning := range warnings {
		parts = append(parts, "activation_warning: "+warning)
	}
	if len(parts) == 0 {
		return ""
	}
	return fmt.Sprintf("%s", strings.Join(parts, " "))
}
