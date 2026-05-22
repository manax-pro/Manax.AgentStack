package deployment

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
)

// OperatorEvidenceCockpitReport is the layer112 consolidated UI and evidence report for high-impact operations.
type OperatorEvidenceCockpitReport struct {
	// GeneratedAt is the UTC time when the cockpit report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Layer records the implementation layer that added this report.
	Layer string `json:"layer"`
	// Summary stores compact counters from all layer112 evidence reports.
	Summary map[string]int `json:"summary"`
	// ProviderFixturePacks lists provider-specific request, response, fill, fee, and reconciliation fixture requirements.
	ProviderFixturePacks cryptoops.ProviderFixturePackReport `json:"provider_fixture_packs"`
	// ForensicAutoTradingLedger links strategy evidence, portfolio state, orders, fills, fees, PnL, and kill-switch events.
	ForensicAutoTradingLedger cryptoops.ForensicAutoTradingLedgerReport `json:"forensic_auto_trading_ledger"`
	// DisabledStateReasons lists deterministic disabled or guarded reasons for sensitive UI controls.
	DisabledStateReasons cryptoops.DisabledStateReasonReport `json:"disabled_state_reasons"`
	// StrategyEvidenceDrilldown exposes strategy confidence, rules, evidence, and Apply-readiness reasoning.
	StrategyEvidenceDrilldown cryptoops.StrategyEvidenceDrilldownReport `json:"strategy_evidence_drilldown"`
	// WebhookVerifierFixtures lists provider-specific webhook verifier bridge profiles and evidence.
	WebhookVerifierFixtures cryptoops.ProviderWebhookFixtureReport `json:"webhook_verifier_fixtures"`
	// CommunicationArchiveDrilldown lists e-mail and Telegram conversations, subscriptions, dispatches, and command traces.
	CommunicationArchiveDrilldown comms.CommunicationArchiveDrilldownReport `json:"communication_archive_drilldown"`
	// UIRepresentationGaps lists UI areas that should still receive more concrete user controls or drill-downs.
	UIRepresentationGaps []OperatorUIRepresentationGap `json:"ui_representation_gaps"`
	// ImplementationPlan lists safe implementation batches after layer112.
	ImplementationPlan []OperatorEvidenceImplementationStep `json:"implementation_plan"`
	// ProhibitedShortcuts lists shortcuts that remain rejected even when all local evidence reports pass.
	ProhibitedShortcuts []string `json:"prohibited_shortcuts"`
	// Explanation describes why this report is evidence-focused rather than a secret or direct-provider execution layer.
	Explanation string `json:"explanation"`
}

// OperatorUIRepresentationGap describes one visible WebUI/PWA gap and the expected remediation.
type OperatorUIRepresentationGap struct {
	// ID is the stable machine-readable gap identifier.
	ID string `json:"id"`
	// Area is crypto, finance, comms, media, deployment, strategy, wallet, or audit.
	Area string `json:"area"`
	// Severity is blocker, warning, or info.
	Severity string `json:"severity"`
	// Utility ranks the value of closing the UI gap.
	Utility string `json:"utility"`
	// Risk ranks regression, privacy, compliance, or operational risk.
	Risk string `json:"risk"`
	// CurrentCoverage describes what the current code already exposes.
	CurrentCoverage string `json:"current_coverage"`
	// MissingRepresentation describes what is not yet represented or is too coarse in the UI.
	MissingRepresentation string `json:"missing_representation"`
	// RecommendedControl describes the UI control, page, table, filter, or export that should be added.
	RecommendedControl string `json:"recommended_control"`
}

// OperatorEvidenceImplementationStep describes a safe next engineering batch with utility and regression risk.
type OperatorEvidenceImplementationStep struct {
	// ID is the stable implementation step identifier.
	ID string `json:"id"`
	// Area is the subsystem that owns the step.
	Area string `json:"area"`
	// Utility ranks expected engineering value.
	Utility string `json:"utility"`
	// Risk ranks likely regression or operational risk.
	Risk string `json:"risk"`
	// Objective describes the engineering result.
	Objective string `json:"objective"`
	// Files lists representative packages or files touched by the step.
	Files []string `json:"files"`
	// AcceptanceCriteria lists observable checks for completion.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// RegressionRisks lists concrete failure modes that must be tested.
	RegressionRisks []string `json:"regression_risks"`
}

// BuildOperatorEvidenceCockpitReport assembles layer112 evidence reports from no-secret workspaces.
func BuildOperatorEvidenceCockpitReport(cryptoWorkspace cryptoops.Workspace, commsWorkspace comms.Workspace, now time.Time) OperatorEvidenceCockpitReport {
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	fixturePacks := cryptoops.BuildProviderFixturePackReport(cryptoWorkspace, now)
	forensicLedger := cryptoops.BuildForensicAutoTradingLedgerReport(cryptoWorkspace, now)
	disabledReasons := cryptoops.BuildDisabledStateReasonReport(cryptoWorkspace, now)
	strategyDrilldown := cryptoops.BuildStrategyEvidenceDrilldownReport(cryptoWorkspace, now)
	webhookFixtures := cryptoops.BuildProviderWebhookFixtureReport(cryptoWorkspace, now)
	communicationDrilldown := comms.BuildCommunicationArchiveDrilldown(commsWorkspace, now)
	return OperatorEvidenceCockpitReport{GeneratedAt: now, Layer: "layer112_operator_evidence_cockpit", Summary: summarizeEvidenceCockpit(fixturePacks, forensicLedger, disabledReasons, strategyDrilldown, webhookFixtures, communicationDrilldown), ProviderFixturePacks: fixturePacks, ForensicAutoTradingLedger: forensicLedger, DisabledStateReasons: disabledReasons, StrategyEvidenceDrilldown: strategyDrilldown, WebhookVerifierFixtures: webhookFixtures, CommunicationArchiveDrilldown: communicationDrilldown, UIRepresentationGaps: operatorUIRepresentationGaps(), ImplementationPlan: operatorEvidenceImplementationPlan(), ProhibitedShortcuts: operatorEvidenceProhibitedShortcuts(), Explanation: "Layer112 turns the layer111 activation gates into operator-facing drill-down evidence: provider fixture packs, forensic trading ledger, disabled-state reasons, webhook verifier evidence, communication archive drill-down, and strategy evidence drill-down. It does not store raw secrets and does not assert provider API currentness."}
}

// ExportOperatorEvidenceCockpitMarkdown converts the layer112 report into a compact operator runbook.
func ExportOperatorEvidenceCockpitMarkdown(report OperatorEvidenceCockpitReport) string {
	var b strings.Builder
	b.WriteString("# Manax operator evidence cockpit\n\n")
	b.WriteString("Generated: ")
	b.WriteString(report.GeneratedAt.Format(time.RFC3339))
	b.WriteString("\n\nLayer: ")
	b.WriteString(report.Layer)
	b.WriteString("\n\n")
	b.WriteString(report.Explanation)
	b.WriteString("\n\n## Summary\n\n")
	writeIntMap(&b, report.Summary)
	b.WriteString("\n## Provider fixture packs\n\n")
	for _, row := range report.ProviderFixturePacks.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(" / ")
		b.WriteString(row.OperationKind)
		b.WriteString(": ")
		b.WriteString(row.Status)
		if row.DisabledReason != "" {
			b.WriteString("; reason: ")
			b.WriteString(row.DisabledReason)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n## Forensic auto-trading ledger\n\n")
	for _, entry := range report.ForensicAutoTradingLedger.Entries {
		b.WriteString("- ")
		b.WriteString(firstNonEmptyDeployment(entry.ApplicationID, "unlinked"))
		b.WriteString(" / ")
		b.WriteString(firstNonEmptyDeployment(entry.StrategyName, entry.StrategyID, "unknown_strategy"))
		b.WriteString(": ")
		b.WriteString(entry.Status)
		b.WriteString(fmt.Sprintf("; runs=%d; executions=%d; pnl_rows=%d; kill_switch=%d\n", len(entry.RunIDs), len(entry.ExecutionIDs), len(entry.PnLRowIDs), entry.KillSwitchEvents))
	}
	b.WriteString("\n## Disabled-state reasons\n\n")
	for _, row := range report.DisabledStateReasons.Rows {
		b.WriteString("- ")
		b.WriteString(row.ControlID)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString("; enabled=")
		b.WriteString(fmt.Sprint(row.Enabled))
		b.WriteString("; ")
		b.WriteString(row.Reason)
		b.WriteString("\n")
	}
	b.WriteString("\n## Strategy evidence drill-down\n\n")
	for _, row := range report.StrategyEvidenceDrilldown.Rows {
		b.WriteString("- ")
		b.WriteString(row.StrategyID)
		b.WriteString(" / ")
		b.WriteString(row.Kind)
		b.WriteString(": apply=")
		b.WriteString(row.ApplyStatus)
		b.WriteString(fmt.Sprintf("; progress=%d; confidence=%.2f; evidence=%d\n", row.ProgressPercent, row.Confidence, len(row.Evidence)))
	}
	b.WriteString("\n## Webhook verifier fixtures\n\n")
	for _, row := range report.WebhookVerifierFixtures.Rows {
		b.WriteString("- ")
		b.WriteString(row.Provider)
		b.WriteString(": ")
		b.WriteString(row.Status)
		b.WriteString(fmt.Sprintf("; verified=%d; bridge_dispatches=%d\n", len(row.VerifiedWebhookIDs), len(row.BridgeDispatchIDs)))
	}
	b.WriteString("\n## Communication archive drill-down\n\n")
	b.WriteString(fmt.Sprintf("Conversations: %d; subscriptions: %d; dispatch groups: %d\n", len(report.CommunicationArchiveDrilldown.Conversations), len(report.CommunicationArchiveDrilldown.Subscriptions), len(report.CommunicationArchiveDrilldown.Dispatches)))
	b.WriteString("\n## UI representation gaps\n\n")
	for _, gap := range report.UIRepresentationGaps {
		b.WriteString("- ")
		b.WriteString(gap.ID)
		b.WriteString(" [")
		b.WriteString(gap.Severity)
		b.WriteString("]: ")
		b.WriteString(gap.MissingRepresentation)
		b.WriteString(" -> ")
		b.WriteString(gap.RecommendedControl)
		b.WriteString("\n")
	}
	b.WriteString("\n## Implementation plan\n\n")
	for _, step := range report.ImplementationPlan {
		b.WriteString("- ")
		b.WriteString(step.ID)
		b.WriteString(" / ")
		b.WriteString(step.Utility)
		b.WriteString(" / ")
		b.WriteString(step.Risk)
		b.WriteString(": ")
		b.WriteString(step.Objective)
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

// summarizeEvidenceCockpit builds stable cross-report counters.
func summarizeEvidenceCockpit(fixturePacks cryptoops.ProviderFixturePackReport, forensicLedger cryptoops.ForensicAutoTradingLedgerReport, disabledReasons cryptoops.DisabledStateReasonReport, strategyDrilldown cryptoops.StrategyEvidenceDrilldownReport, webhookFixtures cryptoops.ProviderWebhookFixtureReport, communicationDrilldown comms.CommunicationArchiveDrilldownReport) map[string]int {
	summary := map[string]int{
		"fixture_pack_rows":           len(fixturePacks.Rows),
		"forensic_ledger_entries":     len(forensicLedger.Entries),
		"disabled_state_rows":         len(disabledReasons.Rows),
		"strategy_drilldown_rows":     len(strategyDrilldown.Rows),
		"webhook_fixture_rows":        len(webhookFixtures.Rows),
		"communication_conversations": len(communicationDrilldown.Conversations),
		"communication_subscriptions": len(communicationDrilldown.Subscriptions),
		"communication_dispatches":    len(communicationDrilldown.Dispatches),
	}
	mergePrefixedCounters(summary, "fixture_", fixturePacks.Summary)
	mergePrefixedCounters(summary, "forensic_", forensicLedger.Summary)
	mergePrefixedCounters(summary, "disabled_", disabledReasons.Summary)
	mergePrefixedCounters(summary, "strategy_", strategyDrilldown.Summary)
	mergePrefixedCounters(summary, "webhook_", webhookFixtures.Summary)
	mergePrefixedCounters(summary, "comms_", communicationDrilldown.Summary)
	return summary
}

// mergePrefixedCounters copies counters into the summary map with a stable prefix.
func mergePrefixedCounters(dst map[string]int, prefix string, src map[string]int) {
	keys := make([]string, 0, len(src))
	for key := range src {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		dst[prefix+key] = src[key]
	}
}

// operatorUIRepresentationGaps lists UI gaps that are real after layer111 and addressed by layer112 reports.
func operatorUIRepresentationGaps() []OperatorUIRepresentationGap {
	return []OperatorUIRepresentationGap{
		{ID: "provider_fixture_pack_matrix", Area: "deployment", Severity: "warning", Utility: "very_high", Risk: "medium", CurrentCoverage: "activation gates and recorded fixture APIs exist", MissingRepresentation: "provider-by-provider fixture pack families were not visible as one matrix", RecommendedControl: "Evidence cockpit matrix with operation filter, provider filter, fixture IDs, contract IDs, and disabled reason"},
		{ID: "forensic_trading_ledger", Area: "crypto", Severity: "warning", Utility: "very_high", Risk: "high", CurrentCoverage: "strategy, run, order, fill, PnL, and reconciliation rows exist separately", MissingRepresentation: "strategy-to-PnL chain was not presented as one forensic ledger", RecommendedControl: "ledger table linking strategy evidence -> portfolio snapshot -> decision -> order -> fill -> fee -> PnL -> kill-switch"},
		{ID: "communication_archive_drilldown", Area: "comms", Severity: "warning", Utility: "high", Risk: "medium", CurrentCoverage: "message archive, Telegram subscription, dispatch, sidecar policy APIs exist", MissingRepresentation: "conversation-level peer/channel/group drill-down and command trace were not consolidated", RecommendedControl: "collapsed-by-default archive page with channel, peer, direction, agent-authored, command digest, and subscription filters"},
		{ID: "disabled_state_reasons", Area: "ui", Severity: "blocker", Utility: "very_high", Risk: "low", CurrentCoverage: "activation gates expose blockers", MissingRepresentation: "sensitive buttons could still appear without a direct reason string", RecommendedControl: "inline disabled-state reason for Apply, Send, Join, Withdraw, Stake, Sign, Place order, and Webhook accept"},
		{ID: "webhook_verifier_fixtures", Area: "deployment", Severity: "warning", Utility: "high", Risk: "medium", CurrentCoverage: "webhook verifier bridge profiles and verification rows exist", MissingRepresentation: "provider-specific webhook evidence was not visible as a fixture pack", RecommendedControl: "webhook verifier fixture table with required headers, event families, verified IDs, and bridge dispatch IDs"},
		{ID: "strategy_confidence_evidence", Area: "strategy", Severity: "warning", Utility: "high", Risk: "medium", CurrentCoverage: "strategy catalog contains confidence and evidence rows", MissingRepresentation: "confidence could be read without evidence provenance and without observation-only semantics", RecommendedControl: "strategy drill-down with evidence, rules, application IDs, Apply status, and explicit confidence-not-guarantee wording"},
	}
}

// operatorEvidenceImplementationPlan lists concrete implementation batches that remain useful after this layer.
func operatorEvidenceImplementationPlan() []OperatorEvidenceImplementationStep {
	return []OperatorEvidenceImplementationStep{
		{ID: "layer113_provider_fixture_import_wizard", Area: "deployment", Utility: "very_high", Risk: "medium", Objective: "Add a guided import wizard for provider request/response fixtures and webhook evidence with schema redaction checks.", Files: []string{"internal/cryptoops/layer105.go", "internal/cryptoops/layer107.go", "internal/manaxui"}, AcceptanceCriteria: []string{"fixture import rejects raw secrets", "matrix shows fixture set immediately", "Markdown export includes imported fixture IDs"}, RegressionRisks: []string{"over-redaction can remove fields needed for schema drift checks", "under-redaction can leak provider identifiers"}},
		{ID: "layer114_trading_ledger_export", Area: "crypto", Utility: "high", Risk: "medium", Objective: "Export forensic trading ledger rows to CSV/JSON for offline reconciliation and regression snapshots.", Files: []string{"internal/cryptoops/layer112.go", "internal/manaxui/layer112.go"}, AcceptanceCriteria: []string{"export preserves strategy->order->fill joins", "export contains no secrets", "tests cover orphan execution and missing PnL rows"}, RegressionRisks: []string{"wrong join keys can distort PnL visibility", "large workspaces can make browser tables slow"}},
		{ID: "layer115_comms_archive_filters", Area: "comms", Utility: "high", Risk: "medium", Objective: "Add paginated communication archive filters for channel, peer, subscription, command digest, direction, and agent-authored rows.", Files: []string{"internal/comms/layer112.go", "internal/manaxui/layer112.go"}, AcceptanceCriteria: []string{"filters do not expose raw provider payloads", "collapsed cards remain default", "subscription and conversation drill-down agree with archive counts"}, RegressionRisks: []string{"privacy leak through overly broad previews", "large archives can degrade UI responsiveness"}},
		{ID: "layer116_action_button_state_binding", Area: "ui", Utility: "very_high", Risk: "low", Objective: "Bind sensitive WebUI controls directly to disabled-state reason rows.", Files: []string{"internal/manaxui", "internal/cryptoops/layer112.go"}, AcceptanceCriteria: []string{"each sensitive button has a visible blocker reason", "no live action can be enabled from route presence alone", "unit tests cover empty and evidence-rich workspaces"}, RegressionRisks: []string{"false negatives can leave a safe preview button disabled", "false positives could be dangerous and must remain blocked by activation gates"}},
	}
}

// operatorEvidenceProhibitedShortcuts lists implementation shortcuts rejected by the evidence cockpit.
func operatorEvidenceProhibitedShortcuts() []string {
	return []string{
		"Do not treat provider fixture packs as proof that the provider currently allows the deployment, account, region, merchant category, or asset.",
		"Do not display pump-risk strategy confidence as a prediction guarantee or profit promise.",
		"Do not enable Apply, Place order, Withdraw, Stake, Sign, Send, Join, or Webhook accept controls without a deterministic disabled-state evaluation.",
		"Do not expose full communication bodies by default; drill-down must remain deliberate, filtered, and redacted.",
		"Do not store raw private keys, seed phrases, provider API secrets, Telegram session files, SMTP passwords, card data, OAuth tokens, or webhook secrets in the generic workspace or UI exports.",
	}
}

// firstNonEmptyDeployment returns the first non-empty value for Markdown formatting.
func firstNonEmptyDeployment(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}
