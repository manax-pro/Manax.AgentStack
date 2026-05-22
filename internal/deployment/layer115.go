package deployment

import (
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// OperatorReliabilityReport is the layer115 view that hardens conformance into versioned schemas, deterministic replay, signed imports, privacy tests, and terms-region packs.
type OperatorReliabilityReport struct {
	// GeneratedAt is the UTC time when the reliability report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that added this report.
	Layer string `json:"layer"`
	// Summary stores compact counters across schema registry, replay transcripts, import gates, privacy tests, and terms-region packs.
	Summary map[string]int `json:"summary"`
	// VersionedProviderSchemas stores provider API family/version schema-pack coverage.
	VersionedProviderSchemas cryptoops.ProviderSchemaRegistryReport `json:"versioned_provider_schemas"`
	// MockReplayTranscripts stores deterministic lifecycle transcript diffs for provider mock scenarios.
	MockReplayTranscripts cryptoops.MockReplayTranscriptReport `json:"mock_replay_transcripts"`
	// SignedEvidencePackImportGate documents the promotion gate for externally signed evidence packs.
	SignedEvidencePackImportGate cryptoops.EvidencePackImportGateSpec `json:"signed_evidence_pack_import_gate"`
	// ProviderTermsRegionPacks stores deployment-owned terms, KYC, region, sanctions, merchant-category, and custody evidence coverage.
	ProviderTermsRegionPacks cryptoops.ProviderTermsRegionPackReport `json:"provider_terms_region_packs"`
	// PlaywrightPrivacyE2E describes browser-level privacy checks for collapsed communication archives.
	PlaywrightPrivacyE2E PlaywrightPrivacyE2ESpec `json:"playwright_privacy_e2e"`
	// UIActions lists concrete WebUI/PWA actions closed by this layer.
	UIActions []OperatorReliabilityUIAction `json:"ui_actions"`
	// FurtherImprovements lists only improvements that remain materially useful after layer115.
	FurtherImprovements []OperatorReliabilityImprovement `json:"further_improvements"`
	// ProhibitedShortcuts lists implementation shortcuts that remain rejected.
	ProhibitedShortcuts []string `json:"prohibited_shortcuts"`
	// Explanation states the no-secret and no-unrestricted-live-execution boundary.
	Explanation string `json:"explanation"`
}

// PlaywrightPrivacyE2ESpec describes browser-level checks that communication archives remain collapsed and redacted by default.
type PlaywrightPrivacyE2ESpec struct {
	// Script is the repository script that performs the browser smoke test.
	Script string `json:"script"`
	// CoveredRoutes lists browser routes covered by the privacy assertions.
	CoveredRoutes []string `json:"covered_routes"`
	// ProtectedSelectors lists selectors or text regions that must not expose raw bodies by default.
	ProtectedSelectors []string `json:"protected_selectors"`
	// RequiredEnvironment lists environment variables needed to run the test against a deployed instance.
	RequiredEnvironment []string `json:"required_environment"`
	// AcceptanceCriteria lists expected browser assertions.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
}

// OperatorReliabilityUIAction describes a concrete UI or API action completed by the reliability layer.
type OperatorReliabilityUIAction struct {
	// ID is the stable action identifier.
	ID string `json:"id"`
	// Area is deployment, crypto, communications, UI, or CI.
	Area string `json:"area"`
	// Status is implemented, partial, or recommended.
	Status string `json:"status"`
	// Utility ranks expected operator value.
	Utility string `json:"utility"`
	// Risk ranks implementation, provider, privacy, or compliance risk.
	Risk string `json:"risk"`
	// Route is the WebUI or API route associated with the action.
	Route string `json:"route"`
	// Description explains the operator-facing behavior.
	Description string `json:"description"`
}

// OperatorReliabilityImprovement describes a remaining useful improvement after layer115.
type OperatorReliabilityImprovement struct {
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

// BuildOperatorReliabilityReport assembles the layer115 reliability report from existing no-secret workspaces and reports.
func BuildOperatorReliabilityReport(readiness ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) OperatorReliabilityReport {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	_ = BuildOperatorConformanceReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	schemaRegistry := cryptoops.BuildVersionedProviderSchemaRegistryReport(cryptoWorkspace, now)
	replay := cryptoops.BuildMockReplayTranscriptReport(cryptoWorkspace, now)
	terms := cryptoops.BuildProviderTermsRegionPackReport(cryptoWorkspace, now)
	return OperatorReliabilityReport{GeneratedAt: now, Layer: "layer115_operator_reliability", Summary: summarizeOperatorReliability(schemaRegistry, replay, terms), VersionedProviderSchemas: schemaRegistry, MockReplayTranscripts: replay, SignedEvidencePackImportGate: cryptoops.BuildEvidencePackImportGateSpec(), ProviderTermsRegionPacks: terms, PlaywrightPrivacyE2E: buildPlaywrightPrivacyE2ESpec(), UIActions: buildOperatorReliabilityUIActions(), FurtherImprovements: buildOperatorReliabilityFurtherImprovements(), ProhibitedShortcuts: buildOperatorReliabilityProhibitedShortcuts(), Explanation: "Layer115 adds versioned provider schema registry evidence, deterministic mock replay transcripts, a signed evidence-pack import gate, browser privacy assertions for collapsed communication archives, and deployment-owned provider terms/region pack coverage. It remains no-secret and does not implement unrestricted live payments, exchange signing, withdrawals, staking, smart-contract broadcast, raw private-key custody, or raw communication body exposure."}
}

// ExportOperatorReliabilityMarkdown converts the reliability report into a compact operator runbook.
func ExportOperatorReliabilityMarkdown(report OperatorReliabilityReport) string {
	var b strings.Builder
	b.WriteString("# Manax operator reliability\n\n")
	b.WriteString("Generated: ")
	b.WriteString(report.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(report.Layer)
	b.WriteString("\n\n")
	b.WriteString(report.Explanation)
	b.WriteString("\n\n## Summary\n\n")
	writeIntMap(&b, report.Summary)
	b.WriteString("\n## Versioned provider schemas\n\n")
	for _, row := range report.VersionedProviderSchemas.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.OperationKind)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; api=")
		b.WriteString(row.APIFamily)
		b.WriteString("/")
		b.WriteString(row.APIVersion)
		if len(row.SchemaPackIDs) > 0 {
			b.WriteString("; packs=")
			b.WriteString(strings.Join(row.SchemaPackIDs, ","))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Mock replay transcripts\n\n")
	for _, row := range report.MockReplayTranscripts.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.ScenarioID)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; diff=")
		b.WriteString(row.DeterministicDiff)
		b.WriteString("\n")
	}
	b.WriteString("\n## Signed evidence-pack import gate\n\n")
	b.WriteString("- route: ")
	b.WriteString(report.SignedEvidencePackImportGate.Route)
	b.WriteString("\n- max_promote_age: ")
	b.WriteString(report.SignedEvidencePackImportGate.MaxPromoteAge)
	b.WriteString("\n- boundary: ")
	b.WriteString(report.SignedEvidencePackImportGate.Boundary)
	b.WriteString("\n")
	writeMarkdownList(&b, "Acceptance criteria", report.SignedEvidencePackImportGate.AcceptanceCriteria)
	b.WriteString("\n## Provider terms/region packs\n\n")
	for _, row := range report.ProviderTermsRegionPacks.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.OperationKind)
		b.WriteString(": ")
		b.WriteString(row.Status)
		if len(row.PackIDs) > 0 {
			b.WriteString("; packs=")
			b.WriteString(strings.Join(row.PackIDs, ","))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Playwright privacy E2E\n\n")
	b.WriteString("- script: ")
	b.WriteString(report.PlaywrightPrivacyE2E.Script)
	b.WriteString("\n")
	writeMarkdownList(&b, "Covered routes", report.PlaywrightPrivacyE2E.CoveredRoutes)
	writeMarkdownList(&b, "Acceptance criteria", report.PlaywrightPrivacyE2E.AcceptanceCriteria)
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

// buildPlaywrightPrivacyE2ESpec describes browser privacy assertions added for sensitive communication archive pages.
func buildPlaywrightPrivacyE2ESpec() PlaywrightPrivacyE2ESpec {
	return PlaywrightPrivacyE2ESpec{Script: "Scripts/pwa_e2e_playwright.mjs", CoveredRoutes: []string{"/manax/comms", "/manax/deployment/evidence", "/manax/deployment/maturity", "/manax/deployment/reliability"}, ProtectedSelectors: []string{"#comms", "#privacy", "[data-privacy-collapsed]"}, RequiredEnvironment: []string{"MANAX_E2E_BASE_URL", "MANAX_E2E_PASSWORD", "MANAX_E2E_USERNAME optional"}, AcceptanceCriteria: []string{"authenticated browser can open communications, evidence, maturity, conformance, and reliability pages", "communication archive previews remain collapsed or redacted by default", "raw message body sentinel text from MANAX_E2E_FORBIDDEN_RAW_BODY is not visible before click-through", "service worker cache marker includes manax-shell-v115"}}
}

// buildOperatorReliabilityUIActions lists UI and API work completed by layer115.
func buildOperatorReliabilityUIActions() []OperatorReliabilityUIAction {
	return []OperatorReliabilityUIAction{
		{ID: "versioned_provider_schema_registry", Area: "crypto", Status: "implemented", Utility: "very_high", Risk: "medium", Route: "/manax/api/deployment/operator-reliability", Description: "Provider schema expectations are now grouped by API family/version and linked to fixture sets, review signatures, and activation gates."},
		{ID: "deterministic_mock_replay_transcripts", Area: "CI", Status: "implemented", Utility: "high", Risk: "medium", Route: "/manax/deployment/reliability", Description: "Provider mock scenarios now expose expected transitions, observed transitions, and deterministic lifecycle diffs."},
		{ID: "signed_evidence_pack_import_gate", Area: "deployment", Status: "implemented", Utility: "high", Risk: "medium", Route: "/manax/api/deployment/evidence-pack-import-gate", Description: "Evidence packs can be opened in review-only mode but require matching digest, freshness, and external signature-verifier acceptance before promotion."},
		{ID: "communication_archive_privacy_e2e", Area: "UI", Status: "implemented", Utility: "high", Risk: "low", Route: "Scripts/pwa_e2e_playwright.mjs", Description: "Browser smoke tests can assert that communication archive previews are collapsed/redacted and do not expose forbidden raw-body sentinel text."},
		{ID: "provider_terms_region_packs", Area: "deployment", Status: "implemented", Utility: "very_high", Risk: "high", Route: "/manax/deployment/reliability", Description: "Provider terms, region, KYC, sanctions, merchant-category, and custody evidence is now represented as explicit deployment-owned packs with expiry and review-signature checks."},
	}
}

// buildOperatorReliabilityFurtherImprovements lists remaining non-duplicative improvements after layer115.
func buildOperatorReliabilityFurtherImprovements() []OperatorReliabilityImprovement {
	return []OperatorReliabilityImprovement{
		{ID: "terms_region_pack_editor", Utility: "very_high", Risk: "medium", Rationale: "Terms/region packs are now represented and validated, but operators still need a redacted wizard rather than manual JSON editing.", NextStep: "Add a no-secret WebUI editor for ProviderTermsRegionPackRecord with expiration, review-signature digest, and policy-reference validation."},
		{ID: "schema_pack_promote_flow", Utility: "high", Risk: "medium", Rationale: "Schema packs can be read and validated, but promotion from redacted fixture upload to reviewed schema pack should be an explicit CI-backed workflow.", NextStep: "Add a fixture-to-schema-pack promotion endpoint that requires lint pass, reviewer reference, signature digest, and expiration."},
		{ID: "deterministic_replay_artifact_export", Utility: "high", Risk: "low", Rationale: "Replay transcript rows are visible in JSON and UI, but CI could consume a compact artifact for lifecycle-diff regression gates.", NextStep: "Add a Markdown/JSON transcript export route filtered by provider and scenario."},
		{ID: "provider_contract_expiry_notifications", Utility: "high", Risk: "low", Rationale: "Schema and terms pack expiration is now detected, but operators still need dashboard-level deadline aggregation.", NextStep: "Add a deadline report grouping expirations by provider, operation, and severity."},
	}
}

// buildOperatorReliabilityProhibitedShortcuts lists shortcuts that remain rejected after the reliability layer.
func buildOperatorReliabilityProhibitedShortcuts() []string {
	return []string{
		"Do not promote evidence packs from review-only mode to activation evidence without matching digest, freshness, and external signature-verifier acceptance.",
		"Do not treat provider schema version coverage as proof of provider terms, KYC, region, sanctions, custody, or restricted-use eligibility.",
		"Do not expose raw Telegram/e-mail bodies in default WebUI archive cards; keep collapsed previews and explicit click-through review.",
		"Do not store raw signatures, signing keys, provider API secrets, SMTP passwords, Telegram sessions, wallet seeds, private keys, or card data in schema packs, terms packs, evidence packs, fixtures, browser storage, or logs.",
		"Do not enable live payment, remittance, exchange signing, withdrawal, staking, or smart-contract broadcast based only on mock replay transcript pass status.",
	}
}

// summarizeOperatorReliability builds compact counters for the layer115 report.
func summarizeOperatorReliability(schema cryptoops.ProviderSchemaRegistryReport, replay cryptoops.MockReplayTranscriptReport, terms cryptoops.ProviderTermsRegionPackReport) map[string]int {
	summary := map[string]int{"schema_rows": len(schema.Rows), "replay_rows": len(replay.Rows), "terms_region_rows": len(terms.Rows)}
	for key, value := range schema.Summary {
		summary["schema_"+key] = value
	}
	for key, value := range replay.Summary {
		summary["replay_"+key] = value
	}
	for key, value := range terms.Summary {
		summary["terms_"+key] = value
	}
	return summary
}
