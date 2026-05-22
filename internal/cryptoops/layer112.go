package cryptoops

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// EvidenceStatusPass means the current workspace contains enough no-secret evidence for this diagnostic row.
	EvidenceStatusPass = "pass"
	// EvidenceStatusWarn means the diagnostic row is usable but still has non-blocking evidence gaps.
	EvidenceStatusWarn = "warn"
	// EvidenceStatusBlock means the diagnostic row must block live activation or UI enablement.
	EvidenceStatusBlock = "block"
)

// ProviderFixturePackReport describes provider-specific schema fixtures required before live exchange or payment dispatch.
type ProviderFixturePackReport struct {
	// GeneratedAt is the UTC time when fixture pack coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists deterministic provider-operation fixture requirements and current workspace evidence.
	Rows []ProviderFixturePackRow `json:"rows"`
	// Summary stores compact counters for WebUI cards and activation gates.
	Summary map[string]int `json:"summary"`
	// Findings lists cross-provider blocker, warning, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states the evidence boundary so operators do not treat static fixtures as live-provider approval.
	Explanation string `json:"explanation"`
}

// ProviderFixturePackRow describes one provider-specific fixture pack requirement.
type ProviderFixturePackRow struct {
	// Provider is the normalized payment, exchange, wallet, or bridge provider key.
	Provider string `json:"provider"`
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// AdapterKind is payment_provider, exchange, wallet_signer, smart_contract, or bridge.
	AdapterKind string `json:"adapter_kind"`
	// RequiredFixtures lists provider-specific fixture families required before dispatch can be treated as stable.
	RequiredFixtures []string `json:"required_fixtures"`
	// ExistingFixtureSetIDs lists active or accepted fixture set identifiers already found in the workspace.
	ExistingFixtureSetIDs []string `json:"existing_fixture_set_ids,omitempty"`
	// WebhookVerificationIDs lists verified webhook evidence rows associated with this provider.
	WebhookVerificationIDs []string `json:"webhook_verification_ids,omitempty"`
	// ContractIDs lists active deployment adapter contracts covering this provider operation.
	ContractIDs []string `json:"contract_ids,omitempty"`
	// Status is pass, warn, or block for this fixture pack.
	Status string `json:"status"`
	// DisabledReason is the exact UI reason that should be shown when an action button is unavailable.
	DisabledReason string `json:"disabled_reason,omitempty"`
	// Findings lists provider-operation evidence gaps.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ForensicAutoTradingLedgerReport links strategy, evidence, portfolio, orders, fills, fees, PnL, and kill-switch evidence.
type ForensicAutoTradingLedgerReport struct {
	// GeneratedAt is the UTC time when the forensic ledger was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Entries lists one traceable ledger row per strategy application or orphan trading run.
	Entries []ForensicAutoTradingLedgerEntry `json:"entries"`
	// Summary stores compact counters for WebUI cards and regression tests.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level inconsistencies, orphan rows, and missing reconciliation evidence.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that this report reconciles local evidence and does not compute tax advice or profitability guarantees.
	Explanation string `json:"explanation"`
}

// ForensicAutoTradingLedgerEntry is a strategy-to-PnL trace for one application or run.
type ForensicAutoTradingLedgerEntry struct {
	// ApplicationID is the strategy application row being traced.
	ApplicationID string `json:"application_id,omitempty"`
	// StrategyID is the strategy template or user-authored strategy identifier.
	StrategyID string `json:"strategy_id,omitempty"`
	// StrategyName is the operator-visible strategy name.
	StrategyName string `json:"strategy_name,omitempty"`
	// StrategyKind is dca_hodl, staking_yield, pump_risk_watch, rebalance, or a user-defined kind.
	StrategyKind string `json:"strategy_kind,omitempty"`
	// Status is pass, warn, or block for this forensic chain.
	Status string `json:"status"`
	// EvidenceCount counts strategy evidence rows available for drill-down.
	EvidenceCount int `json:"evidence_count"`
	// RuleCount counts strategy rules available for drill-down.
	RuleCount int `json:"rule_count"`
	// RunIDs lists auto-trading run identifiers linked to this application.
	RunIDs []string `json:"run_ids,omitempty"`
	// ExecutionIDs lists live exchange execution identifiers linked to this application through runs, decisions, or PnL rows.
	ExecutionIDs []string `json:"execution_ids,omitempty"`
	// FillIDs lists provider fill identifiers from PnL attribution rows.
	FillIDs []string `json:"fill_ids,omitempty"`
	// PnLRowIDs lists provider PnL attribution row identifiers.
	PnLRowIDs []string `json:"pnl_row_ids,omitempty"`
	// ReconciliationIDs lists live order reconciliation rows matching linked executions.
	ReconciliationIDs []string `json:"reconciliation_ids,omitempty"`
	// PortfolioSnapshotCount counts portfolio snapshots linked through auto-trading runs.
	PortfolioSnapshotCount int `json:"portfolio_snapshot_count"`
	// DecisionCount counts generated scheduler decisions.
	DecisionCount int `json:"decision_count"`
	// KillSwitchEvents counts run or decision findings that indicate halted, drawdown, stale portfolio, or blocked risk state.
	KillSwitchEvents int `json:"kill_switch_events"`
	// ApproximatePNLDelta sums parseable strategy execution event deltas where present.
	ApproximatePNLDelta string `json:"approximate_pnl_delta,omitempty"`
	// Findings lists missing joins, stale evidence, and local risk observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// DisabledStateReasonReport enumerates why sensitive WebUI controls must be disabled or guarded.
type DisabledStateReasonReport struct {
	// GeneratedAt is the UTC time when disabled states were evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists one control-state row per sensitive action button or workflow.
	Rows []DisabledStateReasonRow `json:"rows"`
	// Summary stores pass/warn/block counters.
	Summary map[string]int `json:"summary"`
	// Explanation describes why disabled-state reasons are part of the safety model rather than decorative UI text.
	Explanation string `json:"explanation"`
}

// DisabledStateReasonRow describes the enabled or disabled state for one high-impact UI action.
type DisabledStateReasonRow struct {
	// ControlID is a stable DOM/API identifier such as apply_strategy or place_order.
	ControlID string `json:"control_id"`
	// Label is the operator-visible control name.
	Label string `json:"label"`
	// Area is crypto, finance, wallet, comms, media, deployment, or strategy.
	Area string `json:"area"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Enabled reports whether the UI may present the action as enabled.
	Enabled bool `json:"enabled"`
	// Reason is the concise disabled or guarded-state explanation.
	Reason string `json:"reason"`
	// EvidenceIDs lists no-secret row IDs that explain the current state.
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
	// RequiredEvidence lists missing evidence families required to enable the control.
	RequiredEvidence []string `json:"required_evidence,omitempty"`
}

// StrategyEvidenceDrilldownReport exposes strategy confidence, evidence, and apply-readiness without implying prediction guarantees.
type StrategyEvidenceDrilldownReport struct {
	// GeneratedAt is the UTC time when strategy evidence was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists built-in and saved strategies with evidence coverage and apply-state reason.
	Rows []StrategyEvidenceDrilldownRow `json:"rows"`
	// Summary stores compact strategy counters.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level warnings about confidence semantics and missing evidence.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that confidence is a local evidence score, not a promise of profit or a pump prediction guarantee.
	Explanation string `json:"explanation"`
}

// StrategyEvidenceDrilldownRow describes one strategy row for the WebUI strategy drill-down.
type StrategyEvidenceDrilldownRow struct {
	// StrategyID is the unique strategy identifier.
	StrategyID string `json:"strategy_id"`
	// Name is the operator-visible strategy name.
	Name string `json:"name"`
	// Kind is dca_hodl, staking_yield, pump_risk_watch, rebalance, or a user-defined kind.
	Kind string `json:"kind"`
	// Status is ready, in_progress, disabled, or another local strategy status.
	Status string `json:"status"`
	// ProgressPercent is the local readiness percentage shown by the strategy lab.
	ProgressPercent int `json:"progress_percent"`
	// Confidence is the bounded local evidence confidence score.
	Confidence float64 `json:"confidence"`
	// Assets lists assets covered by the strategy.
	Assets []string `json:"assets,omitempty"`
	// Providers lists providers covered by the strategy.
	Providers []string `json:"providers,omitempty"`
	// Evidence lists source, claim, and confidence rows used by the strategy.
	Evidence []StrategyEvidence `json:"evidence,omitempty"`
	// Rules lists the human-reviewable operational rules.
	Rules []StrategyRule `json:"rules,omitempty"`
	// ApplicationIDs lists saved application rows for this strategy.
	ApplicationIDs []string `json:"application_ids,omitempty"`
	// ApplyStatus is pass, warn, or block.
	ApplyStatus string `json:"apply_status"`
	// ApplyDisabledReason explains why the Apply button is disabled or guarded.
	ApplyDisabledReason string `json:"apply_disabled_reason,omitempty"`
	// Findings lists row-level warnings and blockers.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderWebhookFixtureReport lists provider-specific webhook verifier profiles and current evidence coverage.
type ProviderWebhookFixtureReport struct {
	// GeneratedAt is the UTC time when webhook fixture coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists provider verifier fixture rows.
	Rows []ProviderWebhookFixtureRow `json:"rows"`
	// Summary stores compact counters for WebUI cards.
	Summary map[string]int `json:"summary"`
	// Findings lists providers lacking verified webhook evidence.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the bridge boundary for provider-specific webhook verification.
	Explanation string `json:"explanation"`
}

// ProviderWebhookFixtureRow describes webhook verifier coverage for one provider.
type ProviderWebhookFixtureRow struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// EventFamilies lists expected callback families for this provider.
	EventFamilies []string `json:"event_families"`
	// RequiredHeaderNames lists provider callback headers that should be captured by fixtures.
	RequiredHeaderNames []string `json:"required_header_names"`
	// VerifiedWebhookIDs lists verified webhook evidence rows for this provider.
	VerifiedWebhookIDs []string `json:"verified_webhook_ids,omitempty"`
	// BridgeDispatchIDs lists webhook verifier bridge dispatch rows for this provider.
	BridgeDispatchIDs []string `json:"bridge_dispatch_ids,omitempty"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Findings lists missing webhook fixture observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// BuildProviderFixturePackReport evaluates provider-specific fixture coverage without touching provider networks.
func BuildProviderFixturePackReport(workspace Workspace, now time.Time) ProviderFixturePackReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ProviderFixturePackRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		for _, operation := range manifest.OperationKinds {
			row := buildProviderFixturePackRow(workspace, manifest, operation)
			rows = append(rows, row)
			findings = append(findings, row.Findings...)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].OperationKind < rows[j].OperationKind
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderFixturePackReport{GeneratedAt: now, Rows: rows, Summary: summarizeFixturePackRows(rows), Findings: findings, Explanation: "Fixture packs are no-secret schema, request, response, fill, fee, webhook, and reconciliation evidence. They do not prove account KYC, regional eligibility, or provider-term permission for live dispatch."}
}

// BuildForensicAutoTradingLedgerReport assembles a local strategy-to-PnL evidence chain for UI drill-down.
func BuildForensicAutoTradingLedgerReport(workspace Workspace, now time.Time) ForensicAutoTradingLedgerReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	strategies := BuildStrategyCatalog(workspace, now)
	strategyByID := make(map[string]TradingStrategy, len(strategies))
	for _, strategy := range strategies {
		strategyByID[strategy.ID] = strategy
	}
	entries := make([]ForensicAutoTradingLedgerEntry, 0, len(workspace.StrategyApplications)+len(workspace.AutoTradingRuns))
	seenApplications := make(map[string]struct{})
	for _, application := range workspace.StrategyApplications {
		entries = append(entries, buildForensicEntry(workspace, strategyByID, application.ID, application.Preview.StrategyID))
		seenApplications[application.ID] = struct{}{}
	}
	for _, run := range workspace.AutoTradingRuns {
		if _, seen := seenApplications[run.StrategyApplicationID]; seen || run.StrategyApplicationID == "" {
			continue
		}
		entries = append(entries, buildForensicEntry(workspace, strategyByID, run.StrategyApplicationID, ""))
		seenApplications[run.StrategyApplicationID] = struct{}{}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ApplicationID < entries[j].ApplicationID })
	findings := forensicReportFindings(workspace, entries)
	return ForensicAutoTradingLedgerReport{GeneratedAt: now, Entries: entries, Summary: summarizeForensicEntries(entries), Findings: findings, Explanation: "The forensic ledger links local no-secret evidence. It is a safety and reconciliation view, not tax advice, profit assurance, or permission to run live strategies."}
}

// BuildDisabledStateReasonReport derives UI disabled-state reasons for high-impact actions.
func BuildDisabledStateReasonReport(workspace Workspace, now time.Time) DisabledStateReasonReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := []DisabledStateReasonRow{
		buildControlState("apply_strategy", "Apply strategy", "strategy", len(workspace.StrategyApplications) > 0, idsFromStrategyApplications(workspace.StrategyApplications), []string{"strategy_application", "risk_limit", "provider_allowlist"}),
		buildControlState("place_order", "Place exchange order", "crypto", hasActiveContractForOperation(workspace, LiveOperationExchangeOrder) && hasActiveFixtureForOperation(workspace, LiveOperationExchangeOrder), idsForOperationContracts(workspace, LiveOperationExchangeOrder), []string{"active exchange adapter contract", "accepted exchange_order fixture", "symbol metadata", "risk limit"}),
		buildControlState("withdraw", "Withdraw funds", "wallet", hasActiveContractForOperation(workspace, LiveOperationWithdrawal) && hasActiveWalletPolicyForOperation(workspace, LiveOperationWithdrawal), idsForOperationContracts(workspace, LiveOperationWithdrawal), []string{"active withdrawal contract", "wallet broadcast policy", "external signer", "allowlisted recipient"}),
		buildControlState("stake", "Stake asset", "wallet", hasActiveContractForOperation(workspace, LiveOperationStakingTransaction) && hasActiveWalletPolicyForOperation(workspace, LiveOperationStakingTransaction), idsForOperationContracts(workspace, LiveOperationStakingTransaction), []string{"active staking contract", "wallet broadcast policy", "validator or contract allowlist", "simulation evidence"}),
		buildControlState("sign_contract", "Sign smart-contract call", "wallet", hasActiveContractForOperation(workspace, LiveOperationSmartContractCall) && hasActiveWalletPolicyForOperation(workspace, LiveOperationSmartContractCall), idsForOperationContracts(workspace, LiveOperationSmartContractCall), []string{"active smart-contract contract", "wallet broadcast policy", "simulation evidence", "method allowlist"}),
		buildControlState("payment_checkout", "Create payment checkout", "finance", hasActiveContractForOperation(workspace, LiveOperationPaymentCheckout) && hasActiveFixtureForOperation(workspace, LiveOperationPaymentCheckout), idsForOperationContracts(workspace, LiveOperationPaymentCheckout), []string{"active payment contract", "KYC/region/sanctions policy", "merchant-category policy", "accepted checkout fixture"}),
		buildControlState("remittance", "Send remittance", "finance", hasActiveContractForOperation(workspace, LiveOperationRemittance) && hasActiveFixtureForOperation(workspace, LiveOperationRemittance), idsForOperationContracts(workspace, LiveOperationRemittance), []string{"active remittance contract", "beneficiary policy", "sanctions policy", "accepted remittance fixture"}),
		buildControlState("webhook_accept", "Accept provider webhook", "deployment", hasVerifiedWebhookEvidence(workspace), idsFromWebhookVerifications(workspace.ProviderWebhookVerifications), []string{"provider-specific verifier profile", "verified webhook fixture", "lifecycle-event mapping"}),
	}
	return DisabledStateReasonReport{GeneratedAt: now, Rows: rows, Summary: summarizeDisabledRows(rows), Explanation: "Every sensitive WebUI button should show a deterministic reason when disabled so operators cannot confuse code-surface coverage with deployable live execution."}
}

// BuildStrategyEvidenceDrilldownReport builds strategy evidence rows for confidence and Apply drill-down UI.
func BuildStrategyEvidenceDrilldownReport(workspace Workspace, now time.Time) StrategyEvidenceDrilldownReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	strategies := BuildStrategyCatalog(workspace, now)
	rows := make([]StrategyEvidenceDrilldownRow, 0, len(strategies))
	findings := make([]PolicyFinding, 0)
	for _, strategy := range strategies {
		row := buildStrategyEvidenceDrilldownRow(workspace, strategy)
		rows = append(rows, row)
		findings = append(findings, row.Findings...)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].StrategyID < rows[j].StrategyID })
	findings = append(findings, PolicyFinding{Severity: "info", Code: "strategy_confidence_not_guarantee", Message: "Strategy confidence is a local evidence score and must not be displayed as a guaranteed prediction, pump signal, or profit claim."})
	return StrategyEvidenceDrilldownReport{GeneratedAt: now, Rows: rows, Summary: summarizeStrategyDrilldownRows(rows), Findings: findings, Explanation: "Evidence drill-down exposes why a strategy exists and why Apply is enabled or blocked. It does not authorize live trading without activation gates."}
}

// BuildProviderWebhookFixtureReport evaluates provider-specific webhook verification fixture coverage.
func BuildProviderWebhookFixtureReport(workspace Workspace, now time.Time) ProviderWebhookFixtureReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	profiles := ProviderWebhookVerifierBridgeProfiles()
	rows := make([]ProviderWebhookFixtureRow, 0, len(profiles))
	findings := make([]PolicyFinding, 0)
	for _, profile := range profiles {
		row := buildProviderWebhookFixtureRow(workspace, profile)
		rows = append(rows, row)
		findings = append(findings, row.Findings...)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Provider < rows[j].Provider })
	return ProviderWebhookFixtureReport{GeneratedAt: now, Rows: rows, Summary: summarizeWebhookFixtureRows(rows), Findings: findings, Explanation: "Webhook fixture rows verify callback evidence and bridge wiring only. Provider settlement, chargeback liability, and regional merchant approval remain deployment-owned controls."}
}

// buildProviderFixturePackRow evaluates fixture coverage for one provider operation.
func buildProviderFixturePackRow(workspace Workspace, manifest LiveDirectProviderManifest, operation string) ProviderFixturePackRow {
	provider := normalizeProvider(manifest.Provider)
	fixtures := fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, operation)
	webhooks := verifiedWebhookIDsForProvider(workspace.ProviderWebhookVerifications, provider)
	contracts := activeContractIDsForProviderOperation(workspace.DeploymentAdapterContracts, provider, operation)
	required := requiredFixtureFamilies(manifest.AdapterKind, operation, provider)
	findings := make([]PolicyFinding, 0, len(required))
	status := EvidenceStatusPass
	if len(contracts) == 0 {
		status = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "deployment_contract_missing", Message: fmt.Sprintf("Provider %s operation %s needs an active deployment adapter contract.", provider, operation)})
	}
	if len(fixtures) == 0 {
		status = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "recorded_fixture_missing", Message: fmt.Sprintf("Provider %s operation %s needs at least one active or accepted recorded fixture set.", provider, operation)})
	}
	if requiresWebhookFixture(operation) && len(webhooks) == 0 {
		if status != EvidenceStatusBlock {
			status = EvidenceStatusWarn
		}
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "webhook_fixture_missing", Message: fmt.Sprintf("Provider %s should have verified webhook evidence for reconciliation and dispute handling.", provider)})
	}
	return ProviderFixturePackRow{Provider: provider, OperationKind: operation, AdapterKind: manifest.AdapterKind, RequiredFixtures: required, ExistingFixtureSetIDs: fixtures, WebhookVerificationIDs: webhooks, ContractIDs: contracts, Status: status, DisabledReason: disabledReasonFromFindings(findings), Findings: findings}
}

// buildForensicEntry links one strategy application to runs, executions, fills, and PnL rows.
func buildForensicEntry(workspace Workspace, strategyByID map[string]TradingStrategy, applicationID string, strategyID string) ForensicAutoTradingLedgerEntry {
	strategy := strategyByID[strategyID]
	entry := ForensicAutoTradingLedgerEntry{ApplicationID: applicationID, StrategyID: strategy.ID, StrategyName: strategy.Name, StrategyKind: strategy.Kind, EvidenceCount: len(strategy.Evidence), RuleCount: len(strategy.Rules), Status: EvidenceStatusPass, Findings: []PolicyFinding{}}
	executions := make(map[string]struct{})
	for _, run := range workspace.AutoTradingRuns {
		if run.StrategyApplicationID != applicationID {
			continue
		}
		entry.RunIDs = append(entry.RunIDs, run.ID)
		entry.PortfolioSnapshotCount++
		entry.DecisionCount += len(run.Decisions)
		entry.KillSwitchEvents += countKillSwitchFindings(run.Findings)
		if run.Status == "blocked" || run.Status == "halted" {
			entry.KillSwitchEvents++
		}
		for _, decision := range run.Decisions {
			entry.KillSwitchEvents += countKillSwitchFindings(decision.Findings)
			if decision.LiveExecutionID != "" {
				executions[decision.LiveExecutionID] = struct{}{}
			}
		}
	}
	for _, pnl := range workspace.ProviderPnLAttributions {
		if pnl.StrategyApplicationID == applicationID || inStringSet(executions, pnl.ExecutionID) {
			entry.PnLRowIDs = append(entry.PnLRowIDs, pnl.ID)
			if pnl.FillID != "" {
				entry.FillIDs = append(entry.FillIDs, pnl.FillID)
			}
			if pnl.ExecutionID != "" {
				executions[pnl.ExecutionID] = struct{}{}
			}
		}
	}
	for executionID := range executions {
		entry.ExecutionIDs = append(entry.ExecutionIDs, executionID)
	}
	for _, reconciliation := range workspace.LiveExchangeOrderReconciliations {
		if inStringSet(executions, reconciliation.ExecutionID) {
			entry.ReconciliationIDs = append(entry.ReconciliationIDs, reconciliation.ID)
		}
	}
	entry.ApproximatePNLDelta = summarizeStrategyExecutionPNL(workspace.StrategyEvents, applicationID)
	entry.Findings = append(entry.Findings, forensicEntryFindings(entry)...)
	if hasBlocker(entry.Findings) {
		entry.Status = EvidenceStatusBlock
	} else if len(entry.Findings) > 0 {
		entry.Status = EvidenceStatusWarn
	}
	sort.Strings(entry.RunIDs)
	sort.Strings(entry.ExecutionIDs)
	sort.Strings(entry.FillIDs)
	sort.Strings(entry.PnLRowIDs)
	sort.Strings(entry.ReconciliationIDs)
	return entry
}

// buildControlState creates a stable disabled-state row for one UI control.
func buildControlState(controlID string, label string, area string, enabled bool, evidenceIDs []string, required []string) DisabledStateReasonRow {
	status := EvidenceStatusPass
	reason := "Required evidence is present. Keep final confirmation and global kill-switch controls in place."
	if !enabled {
		status = EvidenceStatusBlock
		reason = "Disabled until required evidence exists: " + strings.Join(required, ", ") + "."
	}
	return DisabledStateReasonRow{ControlID: controlID, Label: label, Area: area, Status: status, Enabled: enabled, Reason: reason, EvidenceIDs: uniqueSortedStrings(evidenceIDs), RequiredEvidence: required}
}

// buildStrategyEvidenceDrilldownRow evaluates one strategy row for evidence and apply readiness.
func buildStrategyEvidenceDrilldownRow(workspace Workspace, strategy TradingStrategy) StrategyEvidenceDrilldownRow {
	applicationIDs := applicationIDsForStrategy(workspace.StrategyApplications, strategy.ID)
	findings := make([]PolicyFinding, 0)
	applyStatus := EvidenceStatusPass
	if strategy.Status == "disabled" || strategy.Status == "rejected" {
		applyStatus = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "strategy_disabled", Message: "Strategy is disabled or rejected."})
	}
	if len(strategy.Evidence) == 0 {
		applyStatus = EvidenceStatusWarn
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "strategy_evidence_missing", Message: "Strategy has no evidence rows for operator drill-down."})
	}
	if strategy.Kind == StrategyKindRiskWatch {
		applyStatus = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "pump_risk_watch_observation_only", Message: "Pump-risk strategies remain observation-only and must not auto-execute live profit-seeking orders."})
	}
	if len(strategy.Rules) == 0 {
		if applyStatus != EvidenceStatusBlock {
			applyStatus = EvidenceStatusWarn
		}
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "strategy_rules_missing", Message: "Strategy has no human-reviewable operational rules."})
	}
	return StrategyEvidenceDrilldownRow{StrategyID: strategy.ID, Name: strategy.Name, Kind: strategy.Kind, Status: strategy.Status, ProgressPercent: strategy.ProgressPercent, Confidence: strategy.Confidence, Assets: strategy.Assets, Providers: strategy.Providers, Evidence: strategy.Evidence, Rules: strategy.Rules, ApplicationIDs: applicationIDs, ApplyStatus: applyStatus, ApplyDisabledReason: disabledReasonFromFindings(findings), Findings: findings}
}

// buildProviderWebhookFixtureRow evaluates webhook verifier evidence for one provider profile.
func buildProviderWebhookFixtureRow(workspace Workspace, profile ProviderWebhookVerifierBridgeProfile) ProviderWebhookFixtureRow {
	provider := normalizeProvider(profile.Provider)
	verified := verifiedWebhookIDsForProvider(workspace.ProviderWebhookVerifications, provider)
	bridge := verifierBridgeDispatchIDsForProvider(workspace.ProviderWebhookVerifierBridgeDispatches, provider)
	status := EvidenceStatusPass
	findings := make([]PolicyFinding, 0)
	if len(bridge) == 0 {
		status = EvidenceStatusWarn
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "webhook_bridge_fixture_missing", Message: fmt.Sprintf("Provider %s lacks webhook verifier bridge dispatch evidence.", provider)})
	}
	if len(verified) == 0 {
		status = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "verified_webhook_missing", Message: fmt.Sprintf("Provider %s lacks verified webhook fixture evidence.", provider)})
	}
	return ProviderWebhookFixtureRow{Provider: provider, EventFamilies: profile.EventFamilies, RequiredHeaderNames: profile.RequiredHeaderNames, VerifiedWebhookIDs: verified, BridgeDispatchIDs: bridge, Status: status, Findings: findings}
}

// normalizeReportTime returns a UTC report time and replaces zero values with the current time.
func normalizeReportTime(now time.Time) time.Time {
	if now.IsZero() {
		return time.Now().UTC()
	}
	return now.UTC()
}

// requiredFixtureFamilies returns the fixture families expected for one adapter operation.
func requiredFixtureFamilies(adapterKind string, operation string, provider string) []string {
	items := []string{"request_schema", "response_schema", "redaction_digest", "idempotency_or_client_order_id"}
	switch operation {
	case LiveOperationExchangeOrder:
		items = append(items, "symbol_mapping", "precision_filter", "min_notional", "partial_fill", "fee_asset", "maker_taker", "cancel_replace", "rate_limit_or_nonce")
	case LiveOperationPaymentCheckout:
		items = append(items, "merchant_category", "checkout_session", "refund_or_lifecycle_event", "webhook_signature")
	case LiveOperationRemittance:
		items = append(items, "beneficiary_profile", "quote", "funding_source", "settlement_status", "sanctions_policy_reference")
	case LiveOperationWithdrawal:
		items = append(items, "recipient_allowlist", "network_fee", "withdrawal_policy", "broadcast_or_provider_status")
	case LiveOperationStakingTransaction:
		items = append(items, "validator_or_contract_allowlist", "lockup_terms", "reward_event", "unstake_event", "slashing_risk_note")
	case LiveOperationSmartContractCall:
		items = append(items, "method_allowlist", "simulation_result", "gas_policy", "nonce_policy", "external_signer_receipt")
	}
	if adapterKind == AdapterKindExchange || provider == LiveDirectProviderBinance || provider == LiveDirectProviderKraken {
		items = append(items, "provider_signature_shape")
	}
	return uniqueSortedStrings(items)
}

// requiresWebhookFixture reports whether provider lifecycle callbacks materially affect reconciliation for an operation.
func requiresWebhookFixture(operation string) bool {
	switch operation {
	case LiveOperationPaymentCheckout, LiveOperationRemittance, LiveOperationExchangeOrder, LiveOperationWithdrawal:
		return true
	default:
		return false
	}
}

// fixtureSetIDsForProviderOperation returns active or accepted fixture set identifiers for one provider operation.
func fixtureSetIDsForProviderOperation(fixtures []ProviderRecordedFixtureRecord, provider string, operation string) []string {
	ids := make([]string, 0)
	for _, fixture := range fixtures {
		if normalizeProvider(fixture.Provider) != provider || fixture.OperationKind != operation {
			continue
		}
		if fixture.Status == "active" || fixture.Status == "accepted" || fixture.Status == "passed" {
			ids = append(ids, firstNonEmptyString(fixture.FixtureSetID, fixture.ID))
		}
	}
	return uniqueSortedStrings(ids)
}

// verifiedWebhookIDsForProvider returns verified webhook record identifiers for one provider.
func verifiedWebhookIDsForProvider(rows []ProviderWebhookVerificationRecord, provider string) []string {
	ids := make([]string, 0)
	for _, row := range rows {
		if normalizeProvider(row.Provider) == provider && row.Verified {
			ids = append(ids, row.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// verifierBridgeDispatchIDsForProvider returns bridge verifier dispatch rows for one provider.
func verifierBridgeDispatchIDsForProvider(rows []ProviderWebhookVerifierBridgeDispatchRecord, provider string) []string {
	ids := make([]string, 0)
	for _, row := range rows {
		if normalizeProvider(row.Provider) == provider {
			ids = append(ids, row.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// activeContractIDsForProviderOperation returns active contract identifiers matching a provider operation.
func activeContractIDsForProviderOperation(contracts []DeploymentAdapterContract, provider string, operation string) []string {
	ids := make([]string, 0)
	for _, contract := range contracts {
		if normalizeProvider(contract.Provider) != provider || contract.Status != "active" {
			continue
		}
		if contains(contract.OperationKinds, operation) {
			ids = append(ids, contract.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// hasActiveContractForOperation reports whether any active deployment contract covers an operation.
func hasActiveContractForOperation(workspace Workspace, operation string) bool {
	for _, contract := range workspace.DeploymentAdapterContracts {
		if contract.Status == "active" && contains(contract.OperationKinds, operation) {
			return true
		}
	}
	return false
}

// hasActiveFixtureForOperation reports whether any active or accepted fixture covers an operation.
func hasActiveFixtureForOperation(workspace Workspace, operation string) bool {
	for _, fixture := range workspace.ProviderRecordedFixtures {
		if fixture.OperationKind == operation && (fixture.Status == "active" || fixture.Status == "accepted" || fixture.Status == "passed") {
			return true
		}
	}
	return false
}

// hasActiveWalletPolicyForOperation reports whether an active wallet broadcast policy covers an operation.
func hasActiveWalletPolicyForOperation(workspace Workspace, operation string) bool {
	for _, policy := range workspace.WalletBroadcastPolicies {
		if policy.Status == "active" && contains(policy.AllowedOperations, operation) {
			return true
		}
	}
	return false
}

// hasVerifiedWebhookEvidence reports whether at least one verified webhook exists.
func hasVerifiedWebhookEvidence(workspace Workspace) bool {
	for _, row := range workspace.ProviderWebhookVerifications {
		if row.Verified {
			return true
		}
	}
	return false
}

// idsForOperationContracts returns active contract identifiers covering an operation.
func idsForOperationContracts(workspace Workspace, operation string) []string {
	ids := make([]string, 0)
	for _, contract := range workspace.DeploymentAdapterContracts {
		if contract.Status == "active" && contains(contract.OperationKinds, operation) {
			ids = append(ids, contract.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// idsFromStrategyApplications returns identifiers for strategy application records.
func idsFromStrategyApplications(rows []StrategyApplicationRecord) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return uniqueSortedStrings(ids)
}

// idsFromWebhookVerifications returns verified webhook identifiers.
func idsFromWebhookVerifications(rows []ProviderWebhookVerificationRecord) []string {
	ids := make([]string, 0)
	for _, row := range rows {
		if row.Verified {
			ids = append(ids, row.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// applicationIDsForStrategy returns application IDs linked to a strategy.
func applicationIDsForStrategy(applications []StrategyApplicationRecord, strategyID string) []string {
	ids := make([]string, 0)
	for _, application := range applications {
		if application.Preview.StrategyID == strategyID {
			ids = append(ids, application.ID)
		}
	}
	return uniqueSortedStrings(ids)
}

// inStringSet reports whether a set contains a non-empty value.
func inStringSet(values map[string]struct{}, value string) bool {
	if value == "" {
		return false
	}
	_, ok := values[value]
	return ok
}

// countKillSwitchFindings counts findings that indicate a stop, halt, drawdown, stale, or blocker condition.
func countKillSwitchFindings(findings []PolicyFinding) int {
	count := 0
	for _, finding := range findings {
		code := strings.ToLower(finding.Code + " " + finding.Message)
		if finding.Severity == "blocker" || strings.Contains(code, "kill") || strings.Contains(code, "halt") || strings.Contains(code, "drawdown") || strings.Contains(code, "stale") {
			count++
		}
	}
	return count
}

// summarizeStrategyExecutionPNL delegates to the existing strategy execution summarizer and returns its PnL field.
func summarizeStrategyExecutionPNL(events []StrategyExecutionEvent, applicationID string) string {
	report := buildStrategyExecutionReport(events, applicationID)
	return report.ApproximatePNLDelta
}

// forensicEntryFindings produces row-level forensic warnings and blockers.
func forensicEntryFindings(entry ForensicAutoTradingLedgerEntry) []PolicyFinding {
	findings := make([]PolicyFinding, 0)
	if entry.ApplicationID == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "application_id_missing", Message: "Forensic ledger entry cannot be traced to a strategy application."})
	}
	if entry.StrategyID == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "strategy_not_found", Message: "Strategy application references a strategy not present in the current catalog."})
	}
	if entry.EvidenceCount == 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "strategy_evidence_missing", Message: "Strategy has no evidence rows for drill-down."})
	}
	if entry.DecisionCount > 0 && len(entry.ReconciliationIDs) == 0 && len(entry.ExecutionIDs) > 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "execution_reconciliation_missing", Message: "Live execution evidence exists without matching reconciliation rows."})
	}
	if entry.KillSwitchEvents > 0 {
		findings = append(findings, PolicyFinding{Severity: "info", Code: "kill_switch_evidence_present", Message: "Kill-switch, halt, blocker, or stale-portfolio evidence is present for this chain."})
	}
	return findings
}

// forensicReportFindings detects orphan run, execution, and PnL rows that need UI attention.
func forensicReportFindings(workspace Workspace, entries []ForensicAutoTradingLedgerEntry) []PolicyFinding {
	findings := make([]PolicyFinding, 0)
	if len(entries) == 0 && (len(workspace.AutoTradingRuns) > 0 || len(workspace.ProviderPnLAttributions) > 0) {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "forensic_entries_missing", Message: "Trading evidence exists but no strategy application entries could be built."})
	}
	knownExecutions := make(map[string]struct{})
	for _, execution := range workspace.LiveExchangeOrderExecutions {
		knownExecutions[execution.ID] = struct{}{}
	}
	for _, pnl := range workspace.ProviderPnLAttributions {
		if pnl.ExecutionID != "" {
			if _, ok := knownExecutions[pnl.ExecutionID]; !ok {
				findings = append(findings, PolicyFinding{Severity: "warning", Code: "pnl_execution_orphan", Message: "A PnL row references a live execution ID not present in the execution ledger."})
				break
			}
		}
	}
	return findings
}

// summarizeFixturePackRows counts fixture pack rows by status.
func summarizeFixturePackRows(rows []ProviderFixturePackRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	for _, row := range rows {
		summary[row.Status]++
	}
	return summary
}

// summarizeForensicEntries counts forensic entries by status and evidence family.
func summarizeForensicEntries(entries []ForensicAutoTradingLedgerEntry) map[string]int {
	summary := map[string]int{"entries": len(entries)}
	for _, entry := range entries {
		summary[entry.Status]++
		summary["runs"] += len(entry.RunIDs)
		summary["executions"] += len(entry.ExecutionIDs)
		summary["pnl_rows"] += len(entry.PnLRowIDs)
		summary["reconciliations"] += len(entry.ReconciliationIDs)
		summary["kill_switch_events"] += entry.KillSwitchEvents
	}
	return summary
}

// summarizeDisabledRows counts enabled and disabled controls.
func summarizeDisabledRows(rows []DisabledStateReasonRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	for _, row := range rows {
		summary[row.Status]++
		if row.Enabled {
			summary["enabled"]++
		} else {
			summary["disabled"]++
		}
	}
	return summary
}

// summarizeStrategyDrilldownRows counts strategy evidence drill-down rows by apply status.
func summarizeStrategyDrilldownRows(rows []StrategyEvidenceDrilldownRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	for _, row := range rows {
		summary[row.ApplyStatus]++
		if row.Kind == StrategyKindRiskWatch {
			summary["observation_only"]++
		}
	}
	return summary
}

// summarizeWebhookFixtureRows counts webhook fixture rows by status.
func summarizeWebhookFixtureRows(rows []ProviderWebhookFixtureRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	for _, row := range rows {
		summary[row.Status]++
	}
	return summary
}

// disabledReasonFromFindings returns a compact operator-facing disabled reason from blockers and warnings.
func disabledReasonFromFindings(findings []PolicyFinding) string {
	if len(findings) == 0 {
		return ""
	}
	parts := make([]string, 0, len(findings))
	for _, finding := range findings {
		parts = append(parts, finding.Code+": "+finding.Message)
	}
	return strings.Join(parts, " ")
}

// uniqueSortedStrings returns stable unique strings after trimming empty values.
func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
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
