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

// OperatorEvidenceMaturityReport is the layer113 operator view that closes fixture-upload, mock-server, evidence-pack, privacy, registry, and report-diff gaps.
type OperatorEvidenceMaturityReport struct {
	// GeneratedAt is the UTC time when the maturity report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that introduced this report.
	Layer string `json:"layer"`
	// Summary stores compact counters across all layer113 sections.
	Summary map[string]int `json:"summary"`
	// FixtureUploadWizard describes the redacted fixture upload workflow and its acceptance criteria.
	FixtureUploadWizard FixtureUploadWizardSpec `json:"fixture_upload_wizard"`
	// ProviderMockServers lists deterministic local provider mock route profiles.
	ProviderMockServers cryptoops.ProviderMockServerReport `json:"provider_mock_servers"`
	// EvidencePack describes hash-chained no-secret evidence export state.
	EvidencePack cryptoops.EvidencePackReport `json:"evidence_pack"`
	// CommunicationPrivacyPreview lists collapsed redacted e-mail and Telegram archive cards.
	CommunicationPrivacyPreview comms.CommunicationPrivacyPreviewReport `json:"communication_privacy_preview"`
	// ExchangeExecutionRegistry lists fixture-backed symbol, precision, fee, min-notional, and latency metadata.
	ExchangeExecutionRegistry cryptoops.ExchangeExecutionRegistryReport `json:"exchange_execution_registry"`
	// ReportDiff compares readiness, dossier, activation, and evidence-cockpit reports.
	ReportDiff []OperatorReportDiffRow `json:"report_diff"`
	// SidecarIntegrationTests lists external sidecar test contracts that should be run in deployment CI.
	SidecarIntegrationTests []SidecarIntegrationTestSpec `json:"sidecar_integration_tests"`
	// UIActions lists concrete browser-shell additions closed by or still recommended after this layer.
	UIActions []OperatorMaturityUIAction `json:"ui_actions"`
	// FurtherImprovements lists only remaining improvements that are materially useful after layer113.
	FurtherImprovements []OperatorMaturityImprovement `json:"further_improvements"`
	// ProhibitedShortcuts lists implementation shortcuts that remain rejected.
	ProhibitedShortcuts []string `json:"prohibited_shortcuts"`
	// Explanation states the no-secret and no-unbounded-live-execution boundary.
	Explanation string `json:"explanation"`
}

// FixtureUploadWizardSpec documents the redacted fixture upload contract exposed by the WebUI/PWA.
type FixtureUploadWizardSpec struct {
	// Route is the authenticated API route used by the wizard.
	Route string `json:"route"`
	// Method is the HTTP method used by the wizard.
	Method string `json:"method"`
	// MaxPreviewBytes is the retained preview limit for request and response payloads.
	MaxPreviewBytes int `json:"max_preview_bytes"`
	// AcceptedFields lists non-secret fields accepted by the wizard.
	AcceptedFields []string `json:"accepted_fields"`
	// RedactedFields lists field families that are always removed or represented only by digests.
	RedactedFields []string `json:"redacted_fields"`
	// PersistenceTarget is the workspace section written after successful review.
	PersistenceTarget string `json:"persistence_target"`
	// AcceptanceCriteria lists observable wizard completion checks.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
}

// OperatorReportDiffRow compares one metric across readiness, dossier, activation, and evidence reports.
type OperatorReportDiffRow struct {
	// Metric is the stable metric name.
	Metric string `json:"metric"`
	// ReadinessValue stores the comparable readiness report value.
	ReadinessValue int `json:"readiness_value"`
	// DossierValue stores the comparable dossier report value.
	DossierValue int `json:"dossier_value"`
	// ActivationValue stores the comparable activation report value.
	ActivationValue int `json:"activation_value"`
	// EvidenceValue stores the comparable evidence-cockpit report value.
	EvidenceValue int `json:"evidence_value"`
	// Status is aligned, warning, or gap.
	Status string `json:"status"`
	// Explanation describes the mismatch or alignment.
	Explanation string `json:"explanation"`
}

// SidecarIntegrationTestSpec describes a deployment CI test contract for an external sidecar or worker.
type SidecarIntegrationTestSpec struct {
	// ID is the stable test identifier.
	ID string `json:"id"`
	// Sidecar identifies smtp, telegram_mtproto, walletconnect, webhook_verifier, media_extractor, or rag_embedding.
	Sidecar string `json:"sidecar"`
	// Utility ranks the practical value of the test.
	Utility string `json:"utility"`
	// Risk ranks regression or operational risk.
	Risk string `json:"risk"`
	// RequiredConfig lists no-secret env/config handles required to run the test.
	RequiredConfig []string `json:"required_config"`
	// FixtureInputs lists redacted fixture or mock inputs consumed by the test.
	FixtureInputs []string `json:"fixture_inputs"`
	// AcceptanceCriteria lists pass/fail criteria for deployment CI.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
}

// OperatorMaturityUIAction describes a concrete WebUI/PWA hardening action.
type OperatorMaturityUIAction struct {
	// ID is the stable action identifier.
	ID string `json:"id"`
	// Area is deployment, crypto, comms, finance, wallet, strategy, or media.
	Area string `json:"area"`
	// Status is implemented, partial, or recommended.
	Status string `json:"status"`
	// Utility ranks expected operator value.
	Utility string `json:"utility"`
	// Risk ranks implementation or privacy risk.
	Risk string `json:"risk"`
	// Route is the WebUI or API route associated with the action.
	Route string `json:"route"`
	// Description explains the action in operator-facing terms.
	Description string `json:"description"`
}

// OperatorMaturityImprovement describes a remaining improvement that is still materially useful after layer113.
type OperatorMaturityImprovement struct {
	// ID is the stable improvement identifier.
	ID string `json:"id"`
	// Utility ranks the value of implementing the improvement.
	Utility string `json:"utility"`
	// Risk ranks regression, provider, privacy, or compliance risk.
	Risk string `json:"risk"`
	// Rationale explains why this item remains useful and non-duplicative.
	Rationale string `json:"rationale"`
	// NextStep describes the precise next engineering action.
	NextStep string `json:"next_step"`
}

// BuildOperatorEvidenceMaturityReport assembles the layer113 maturity report from existing no-secret workspaces and reports.
func BuildOperatorEvidenceMaturityReport(readiness ReadinessReport, cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, mediaWorkspace media.Workspace, voice media.VoiceReadiness, now time.Time) OperatorEvidenceMaturityReport {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	dossier := BuildOperatorImplementationDossier(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	activation := BuildOperatorActivationReport(readiness, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	evidence := BuildOperatorEvidenceCockpitReport(cryptoWorkspace, commsWorkspace, now)
	mockServers := cryptoops.BuildProviderMockServerReport(cryptoWorkspace, now)
	evidencePack := cryptoops.BuildEvidencePackReport(cryptoWorkspace, now, "", "")
	privacy := comms.BuildCommunicationPrivacyPreview(commsWorkspace, now)
	exchangeRegistry := cryptoops.BuildExchangeExecutionRegistryReport(cryptoWorkspace, now)
	reportDiff := buildOperatorReportDiff(readiness, dossier, activation, evidence)
	return OperatorEvidenceMaturityReport{GeneratedAt: now, Layer: "layer113_operator_evidence_maturity", Summary: summarizeOperatorEvidenceMaturity(mockServers, evidencePack, privacy, exchangeRegistry, reportDiff), FixtureUploadWizard: buildFixtureUploadWizardSpec(), ProviderMockServers: mockServers, EvidencePack: evidencePack, CommunicationPrivacyPreview: privacy, ExchangeExecutionRegistry: exchangeRegistry, ReportDiff: reportDiff, SidecarIntegrationTests: buildSidecarIntegrationTestSpecs(), UIActions: buildOperatorMaturityUIActions(), FurtherImprovements: buildOperatorMaturityFurtherImprovements(), ProhibitedShortcuts: buildOperatorMaturityProhibitedShortcuts(), Explanation: "Layer113 adds the missing operator maturity surfaces: redacted fixture upload, provider mock-server contracts, hash-chained evidence packs, communication privacy previews, exchange execution registry, sidecar integration-test contracts, and report-diff alignment. It remains no-secret and does not implement unrestricted live payment, exchange, withdrawal, staking, or smart-contract execution."}
}

// ExportOperatorEvidenceMaturityMarkdown converts the layer113 report into a compact runbook.
func ExportOperatorEvidenceMaturityMarkdown(report OperatorEvidenceMaturityReport) string {
	var b strings.Builder
	b.WriteString("# Manax operator evidence maturity\n\n")
	b.WriteString("Generated: ")
	b.WriteString(report.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(report.Layer)
	b.WriteString("\n\n")
	b.WriteString(report.Explanation)
	b.WriteString("\n\n## Summary\n\n")
	writeIntMap(&b, report.Summary)
	b.WriteString("\n## Fixture upload wizard\n\n")
	b.WriteString("- route: ")
	b.WriteString(report.FixtureUploadWizard.Route)
	b.WriteString("\n- persistence target: ")
	b.WriteString(report.FixtureUploadWizard.PersistenceTarget)
	b.WriteString("\n")
	writeMarkdownList(&b, "Acceptance criteria", report.FixtureUploadWizard.AcceptanceCriteria)
	b.WriteString("\n## Provider mock servers\n\n")
	for _, profile := range report.ProviderMockServers.Profiles {
		b.WriteString("- ")
		b.WriteString(profile.Provider)
		b.WriteString(": ")
		b.WriteString(profile.Status)
		b.WriteString(fmt.Sprintf("; routes=%d; fixtures=%d\n", len(profile.Routes), len(profile.FixtureSetIDs)))
	}
	b.WriteString("\n## Evidence pack\n\n")
	b.WriteString("- content digest: ")
	b.WriteString(report.EvidencePack.Envelope.ContentDigestSHA256)
	b.WriteString("\n- signed: ")
	b.WriteString(fmt.Sprint(report.EvidencePack.Envelope.Signed))
	b.WriteString("\n- valid hash chain: ")
	b.WriteString(fmt.Sprint(report.EvidencePack.Verification.ValidHashChain))
	b.WriteString("\n")
	b.WriteString("\n## Communication privacy preview\n\n")
	for _, row := range report.CommunicationPrivacyPreview.Rows {
		b.WriteString("- ")
		b.WriteString(row.Channel)
		b.WriteString(" / ")
		b.WriteString(firstNonEmptyDeployment(row.CounterpartyPreview, row.ConversationID, "conversation"))
		b.WriteString(fmt.Sprintf(": messages=%d; click_through=%v\n", len(row.MessageIDs), row.RequiresClickThrough))
	}
	b.WriteString("\n## Exchange execution registry\n\n")
	for _, row := range report.ExchangeExecutionRegistry.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.Symbol)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; ")
		b.WriteString(row.PrecisionFilter)
		b.WriteString("; ")
		b.WriteString(row.FeeModel)
		b.WriteString("\n")
	}
	b.WriteString("\n## Report diff\n\n")
	for _, row := range report.ReportDiff {
		b.WriteString("- ")
		b.WriteString(row.Metric)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; ")
		b.WriteString(row.Explanation)
		b.WriteString("\n")
	}
	b.WriteString("\n## Sidecar integration tests\n\n")
	for _, spec := range report.SidecarIntegrationTests {
		b.WriteString("- ")
		b.WriteString(spec.ID)
		b.WriteString(" / ")
		b.WriteString(spec.Sidecar)
		b.WriteString(": ")
		b.WriteString(strings.Join(spec.AcceptanceCriteria, "; "))
		b.WriteString("\n")
	}
	b.WriteString("\n## Further improvements\n\n")
	for _, improvement := range report.FurtherImprovements {
		b.WriteString("- ")
		b.WriteString(improvement.ID)
		b.WriteString(" / ")
		b.WriteString(improvement.Utility)
		b.WriteString(" / ")
		b.WriteString(improvement.Risk)
		b.WriteString(": ")
		b.WriteString(improvement.NextStep)
		b.WriteString("\n")
	}
	return b.String()
}

// buildFixtureUploadWizardSpec describes the WebUI contract added by layer113.
func buildFixtureUploadWizardSpec() FixtureUploadWizardSpec {
	return FixtureUploadWizardSpec{Route: "/manax/api/live/redacted-fixture-upload", Method: "POST", MaxPreviewBytes: 4096, AcceptedFields: []string{"provider", "operation_kind", "environment", "fixture_set_id", "request_payload", "response_payload", "headers", "persist", "actor", "note"}, RedactedFields: []string{"authorization", "api keys", "api secrets", "bearer tokens", "passwords", "private keys", "seed phrases", "mnemonics", "session files", "webhook secrets"}, PersistenceTarget: "cryptoops.Workspace.ProviderRecordedFixtures", AcceptanceCriteria: []string{"raw credential markers are redacted before preview persistence", "request and response previews are bounded", "request, response, and header digests are returned", "accepted persist=true uploads append a needs_review ProviderRecordedFixtureRecord", "upload result includes deterministic blockers and warnings"}}
}

// buildOperatorReportDiff compares the four deployment-facing reports for UI alignment gaps.
func buildOperatorReportDiff(readiness ReadinessReport, dossier OperatorImplementationDossier, activation OperatorActivationReport, evidence OperatorEvidenceCockpitReport) []OperatorReportDiffRow {
	rows := []OperatorReportDiffRow{
		{Metric: "live_operation_rows", ReadinessValue: len(readiness.LiveOperationCoverage), DossierValue: dossier.Summary["capability_reviews"], ActivationValue: len(activation.LiveOperations), EvidenceValue: len(evidence.ProviderFixturePacks.Rows), Explanation: "Live operation families should appear in readiness, dossier, activation, and evidence views."},
		{Metric: "blocking_or_missing_items", ReadinessValue: readiness.Summary[StatusMissing] + readiness.Summary[StatusBlocked], DossierValue: dossier.Summary["capability_missing_code"] + dossier.Summary["capability_covered_not_live_ready"], ActivationValue: activation.Summary["operation_block"] + activation.Summary["control_block"], EvidenceValue: evidence.Summary["fixture_pack_block"] + evidence.Summary["disabled_state_block"], Explanation: "Blocker counts should be visible in each operator report even when the exact row model differs."},
		{Metric: "ui_gap_items", ReadinessValue: 0, DossierValue: dossier.Summary["ui_partial"] + dossier.Summary["ui_backend_only"], ActivationValue: len(activation.UIHardeningActions), EvidenceValue: len(evidence.UIRepresentationGaps), Explanation: "UI gaps should not be hidden inside backend-only readiness reports."},
		{Metric: "evidence_sections", ReadinessValue: len(readiness.Items), DossierValue: len(dossier.CapabilityReviews), ActivationValue: len(activation.Controls), EvidenceValue: len(evidence.ImplementationPlan), Explanation: "Each report should expose a non-empty section list for operator drill-down."},
	}
	for index := range rows {
		rows[index].Status = classifyReportDiff(rows[index])
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Metric < rows[j].Metric })
	return rows
}

// classifyReportDiff derives a conservative alignment status for a report-diff row.
func classifyReportDiff(row OperatorReportDiffRow) string {
	values := []int{row.ReadinessValue, row.DossierValue, row.ActivationValue, row.EvidenceValue}
	zeros := 0
	for _, value := range values {
		if value == 0 {
			zeros++
		}
	}
	if zeros >= 3 {
		return "gap"
	}
	if zeros > 0 {
		return "warning"
	}
	return "aligned"
}

// buildSidecarIntegrationTestSpecs lists deployment CI tests for external sidecars and workers.
func buildSidecarIntegrationTestSpecs() []SidecarIntegrationTestSpec {
	return []SidecarIntegrationTestSpec{
		{ID: "smtp_gateway_roundtrip", Sidecar: "smtp", Utility: "very_high", Risk: "medium", RequiredConfig: []string{"MANAX_SMTP_HOST", "MANAX_SMTP_PORT", "MANAX_SMTP_USERNAME", "MANAX_SMTP_PASSWORD", "MANAX_COMMS_LIVE_EXECUTION=enabled"}, FixtureInputs: []string{"redacted outbound message", "inbound gateway poll fixture"}, AcceptanceCriteria: []string{"dry-run preview is archived", "submitted dispatch records HTTP/SMTP result", "message archive links user command digest"}},
		{ID: "telegram_mtproto_search_join_read", Sidecar: "telegram_mtproto", Utility: "very_high", Risk: "medium", RequiredConfig: []string{"MANAX_TELEGRAM_SIDECAR_URL", "MANAX_TELEGRAM_SESSION_ROOT", "MANAX_TELEGRAM_API_ID", "MANAX_TELEGRAM_API_HASH", "MANAX_COMMS_LIVE_EXECUTION=enabled"}, FixtureInputs: []string{"public channel search fixture", "join request fixture", "read messages fixture"}, AcceptanceCriteria: []string{"sidecar session material stays outside workspace", "flood-wait response is captured", "subscription archive row links joined_by_dispatch_id"}},
		{ID: "walletconnect_external_signer", Sidecar: "walletconnect", Utility: "very_high", Risk: "medium", RequiredConfig: []string{"MANAX_WALLETCONNECT_BRIDGE_URL", "MANAX_WALLET_BRIDGE_AUTH"}, FixtureInputs: []string{"simulation result", "sign request preview", "broadcast disabled fixture"}, AcceptanceCriteria: []string{"simulation result precedes signing", "wallet policy permits operation", "workspace stores only non-secret session reference and receipt digest"}},
		{ID: "provider_webhook_verifier", Sidecar: "webhook_verifier", Utility: "very_high", Risk: "medium", RequiredConfig: []string{"MANAX_WEBHOOK_VERIFIER_URL", "provider webhook secret in deployment vault"}, FixtureInputs: []string{"provider callback fixture", "signature header fixture"}, AcceptanceCriteria: []string{"verification result is persisted", "payload preview is redacted", "lifecycle event links dispatch or financial operation"}},
		{ID: "media_extractor_and_rag_worker", Sidecar: "media_extractor", Utility: "high", Risk: "medium", RequiredConfig: []string{"MANAX_MEDIA_ROOT", "MANAX_MEDIA_EXTRACTOR_CMD", "MANAX_RAG_EMBEDDING_WORKER_CMD"}, FixtureInputs: []string{"audio fixture", "document fixture", "image OCR fixture"}, AcceptanceCriteria: []string{"uploaded asset remains under media root", "transcript or extracted text is archived", "approved chunks can be searched by RAG"}},
	}
}

// buildOperatorMaturityUIActions lists browser-shell changes closed or recommended by layer113.
func buildOperatorMaturityUIActions() []OperatorMaturityUIAction {
	return []OperatorMaturityUIAction{
		{ID: "redacted_fixture_upload_wizard", Area: "deployment", Status: "implemented", Utility: "very_high", Risk: "medium", Route: "/manax/api/live/redacted-fixture-upload", Description: "Operators can paste or upload redacted provider request/response fixtures and persist them as needs_review evidence without copying credentials."},
		{ID: "operator_maturity_page", Area: "deployment", Status: "implemented", Utility: "very_high", Risk: "low", Route: "/manax/deployment/maturity", Description: "Readiness, dossier, activation, evidence, fixture upload, mock profiles, privacy preview, and exchange registry are summarized in one page."},
		{ID: "communication_privacy_preview", Area: "comms", Status: "implemented", Utility: "very_high", Risk: "medium", Route: "/manax/api/deployment/evidence-maturity", Description: "Communication archives now have collapsed redacted previews and click-through risk labels."},
		{ID: "exchange_execution_registry", Area: "crypto", Status: "implemented", Utility: "very_high", Risk: "high", Route: "/manax/api/deployment/evidence-maturity", Description: "Exchange metadata, min-notional, fee, latency, and fixture coverage are visible before order controls can be trusted."},
		{ID: "report_diff", Area: "deployment", Status: "implemented", Utility: "high", Risk: "low", Route: "/manax/api/deployment/evidence-maturity", Description: "Readiness, dossier, activation, and evidence report counts can be compared without reading raw JSON."},
	}
}

// buildOperatorMaturityFurtherImprovements lists remaining non-duplicative useful improvements.
func buildOperatorMaturityFurtherImprovements() []OperatorMaturityImprovement {
	return []OperatorMaturityImprovement{
		{ID: "provider_fixture_schema_linter", Utility: "very_high", Risk: "medium", Rationale: "The upload wizard redacts and persists fixture previews, but it does not yet validate provider-specific JSON schemas beyond generic fixture completeness.", NextStep: "Add per-provider fixture schema contracts and validate uploaded request/response bodies against those contracts in dry-run mode."},
		{ID: "browser_e2e_for_maturity_page", Utility: "high", Risk: "low", Rationale: "Go tests cover API shape; a Playwright test would catch broken DOM filters, wizard POST failures, and report rendering regressions.", NextStep: "Extend Scripts/pwa_e2e_playwright.mjs with /manax/deployment/maturity navigation and fixture-upload dry-run assertions."},
		{ID: "external_signature_verifier_bridge", Utility: "high", Risk: "medium", Rationale: "Evidence packs have deterministic hash chains and signature envelopes, but production signature verification should be delegated to deployment-owned signing infrastructure.", NextStep: "Add a verifier bridge route that accepts content_digest_sha256 and signature_digest_sha256 and records no-secret verification evidence."},
	}
}

// buildOperatorMaturityProhibitedShortcuts lists rejected implementation shortcuts for layer113 and later.
func buildOperatorMaturityProhibitedShortcuts() []string {
	return []string{
		"Do not accept raw provider secrets, Telegram session files, SMTP passwords, wallet private keys, seed phrases, card data, OAuth tokens, or webhook secrets in fixture uploads or evidence packs.",
		"Do not treat provider mock-server success as proof of provider account eligibility, KYC, regional permission, liquidity, or live settlement behavior.",
		"Do not display strategy confidence, pump-risk evidence, or backtest rows as a guarantee of profit or a prediction of future price movement.",
		"Do not enable order, withdrawal, stake, remittance, checkout, or smart-contract buttons solely because a route exists; activation gates, fixtures, policies, and external signer boundaries must pass first.",
	}
}

// summarizeOperatorEvidenceMaturity builds compact counters for the layer113 report.
func summarizeOperatorEvidenceMaturity(mockServers cryptoops.ProviderMockServerReport, evidencePack cryptoops.EvidencePackReport, privacy comms.CommunicationPrivacyPreviewReport, exchangeRegistry cryptoops.ExchangeExecutionRegistryReport, diff []OperatorReportDiffRow) map[string]int {
	summary := map[string]int{"mock_profiles": len(mockServers.Profiles), "evidence_pack_entries": len(evidencePack.Entries), "privacy_preview_rows": len(privacy.Rows), "exchange_registry_rows": len(exchangeRegistry.Rows), "report_diff_rows": len(diff)}
	for key, value := range mockServers.Summary {
		summary["mock_"+key] = value
	}
	for key, value := range evidencePack.Summary {
		summary["evidence_pack_"+key] = value
	}
	for key, value := range privacy.Summary {
		summary["privacy_"+key] = value
	}
	for key, value := range exchangeRegistry.Summary {
		summary["exchange_registry_"+key] = value
	}
	for _, row := range diff {
		summary["diff_"+row.Status]++
	}
	return summary
}
