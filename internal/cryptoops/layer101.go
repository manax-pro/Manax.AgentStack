package cryptoops

import (
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"
)

const (
	// PortfolioFlowDeposit records a deposit that increases the asset balance under local reconciliation.
	PortfolioFlowDeposit = "deposit"
	// PortfolioFlowWithdrawal records a withdrawal that decreases the asset balance under local reconciliation.
	PortfolioFlowWithdrawal = "withdrawal"
	// PortfolioFlowTransferIn records an inbound transfer between wallets, exchanges, or payment providers.
	PortfolioFlowTransferIn = "transfer_in"
	// PortfolioFlowTransferOut records an outbound transfer between wallets, exchanges, or payment providers.
	PortfolioFlowTransferOut = "transfer_out"
	// PortfolioFlowStakingReward records a staking reward or delegation reward as an external balance increment.
	PortfolioFlowStakingReward = "staking_reward"
	// PortfolioFlowAirdrop records a token airdrop as an external balance increment.
	PortfolioFlowAirdrop = "airdrop"
	// PortfolioFlowRebate records an exchange, staking, cashback, or provider rebate as an external balance increment.
	PortfolioFlowRebate = "rebate"
	// PortfolioFlowFeeAdjustment records a fee or correction that decreases the asset balance unless supplied with a negative amount.
	PortfolioFlowFeeAdjustment = "fee_adjustment"
	// PortfolioCashFlowStatusImported marks a persisted non-secret portfolio cash-flow row.
	PortfolioCashFlowStatusImported = "imported"
	// PortfolioCashFlowStatusPreview marks a non-persisted cash-flow preview row.
	PortfolioCashFlowStatusPreview = "preview"
	// PortfolioCashFlowStatusRejected marks a cash-flow request that failed local policy validation.
	PortfolioCashFlowStatusRejected = "rejected"
)

// PortfolioCashFlowRequest describes one non-secret deposit, withdrawal, transfer, reward, airdrop, rebate, or fee correction.
type PortfolioCashFlowRequest struct {
	// FlowType is deposit, withdrawal, transfer_in, transfer_out, staking_reward, airdrop, rebate, or fee_adjustment.
	FlowType string `json:"flow_type"`
	// Provider optionally identifies the exchange, wallet adapter, payment provider, or staking provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the local exchange account represented by this flow.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID identifies the local wallet represented by this flow.
	WalletID string `json:"wallet_id,omitempty"`
	// Chain identifies the blockchain network when the flow is wallet-backed.
	Chain string `json:"chain,omitempty"`
	// Asset is the asset or token whose balance changed.
	Asset string `json:"asset"`
	// Amount is the positive human-readable amount before local sign normalization.
	Amount string `json:"amount"`
	// QuoteAsset optionally identifies the quote or reporting currency used for valuation.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// QuoteAmount optionally stores the positive quote-value amount before local sign normalization.
	QuoteAmount string `json:"quote_amount,omitempty"`
	// FlowTime is the provider, chain, or operator timestamp for the balance movement.
	FlowTime time.Time `json:"flow_time,omitempty"`
	// Counterparty stores a bounded no-secret source or destination label.
	Counterparty string `json:"counterparty,omitempty"`
	// ExternalReference stores a provider-visible transaction reference that will be digested before persistence.
	ExternalReference string `json:"external_reference,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the user instruction behind this flow.
	UserCommand string `json:"user_command,omitempty"`
	// RelatedFinancialOperationID links this flow to a financial ledger row when applicable.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedActionID links this flow to a crypto action record when applicable.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// GrantedScopes lists local scopes such as portfolio.cashflow.record granted for persistence.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit acceptance of provider, tax, accounting, and reconciliation terms.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation for non-dry-run persistence.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run persistence.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns validation and preview output without persisting a row.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or worker that created this request.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator rationale.
	Note string `json:"note,omitempty"`
}

// PortfolioCashFlowRecord stores one normalized non-secret portfolio balance movement.
type PortfolioCashFlowRecord struct {
	// ID is the stable local cash-flow identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this row was created locally.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when this row was last normalized.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is preview, imported, or rejected.
	Status string `json:"status"`
	// FlowType is the normalized flow family.
	FlowType string `json:"flow_type"`
	// Provider optionally identifies the provider associated with this flow.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the local exchange account associated with this flow.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID identifies the local wallet associated with this flow.
	WalletID string `json:"wallet_id,omitempty"`
	// Chain identifies the blockchain network when the flow is wallet-backed.
	Chain string `json:"chain,omitempty"`
	// Asset is the asset or token whose balance changed.
	Asset string `json:"asset"`
	// Amount is the positive operator-supplied amount.
	Amount string `json:"amount"`
	// SignedAmount is the balance delta after applying flow-type direction.
	SignedAmount string `json:"signed_amount"`
	// QuoteAsset identifies the quote or reporting currency used for valuation.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// QuoteAmount stores the positive operator-supplied quote value when available.
	QuoteAmount string `json:"quote_amount,omitempty"`
	// SignedQuoteAmount stores the quote-value delta after applying flow-type direction.
	SignedQuoteAmount string `json:"signed_quote_amount,omitempty"`
	// FlowTime is the provider, chain, or operator timestamp for the balance movement.
	FlowTime time.Time `json:"flow_time,omitempty"`
	// Counterparty stores a bounded no-secret source or destination label.
	Counterparty string `json:"counterparty,omitempty"`
	// ExternalReferenceDigestSHA256 fingerprints an external transaction reference without exposing the full value.
	ExternalReferenceDigestSHA256 string `json:"external_reference_digest_sha256,omitempty"`
	// UserCommandDigestSHA256 fingerprints the user instruction that caused this flow.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// UserCommandPreview stores a bounded redacted excerpt of the user instruction.
	UserCommandPreview string `json:"user_command_preview,omitempty"`
	// RelatedFinancialOperationID links this flow to a financial ledger row when applicable.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedActionID links this flow to a crypto action record when applicable.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// Actor identifies the UI, CLI, importer, or worker that created this row.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator rationale.
	Note string `json:"note,omitempty"`
	// Findings lists blockers, warnings, and informational notes produced by local policy checks.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// PortfolioCashFlowResult returns validation findings and the normalized cash-flow row.
type PortfolioCashFlowResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy accepted the cash-flow request.
	Allowed bool `json:"allowed"`
	// DryRun reports whether the row was previewed without persistence.
	DryRun bool `json:"dry_run"`
	// Persisted reports whether the row was written to the workspace.
	Persisted bool `json:"persisted"`
	// RequiredScopes lists scopes required for non-dry-run persistence.
	RequiredScopes []string `json:"required_scopes"`
	// Record stores the normalized row, including rejected preview rows.
	Record PortfolioCashFlowRecord `json:"record"`
	// Findings lists request-level policy findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the no-secret reconciliation boundary.
	Explanation string `json:"explanation"`
}

// PortfolioLedgerReconciliationRequest filters the portfolio reconciliation report.
type PortfolioLedgerReconciliationRequest struct {
	// Provider optionally limits provider snapshots, PnL rows, portfolio states, and cash flows to one provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID optionally limits exchange-backed rows to one local account.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID optionally limits wallet-backed cash-flow rows to one local wallet.
	WalletID string `json:"wallet_id,omitempty"`
	// Asset optionally limits the report to one asset.
	Asset string `json:"asset,omitempty"`
	// QuoteAsset optionally limits quote-asset valuation rows.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// DriftTolerance stores an exact decimal tolerance for suppressing tiny drift warnings.
	DriftTolerance string `json:"drift_tolerance,omitempty"`
	// IncludeRows controls whether source cash-flow and PnL rows are returned for drill-down.
	IncludeRows bool `json:"include_rows"`
}

// PortfolioLedgerReconciliationRow compares provider snapshots, portfolio state, fills, and external balance flows for one asset.
type PortfolioLedgerReconciliationRow struct {
	// Asset is the asset or token summarized by this row.
	Asset string `json:"asset"`
	// ProviderSnapshotBalance is the latest read-only provider snapshot total for this asset.
	ProviderSnapshotBalance string `json:"provider_snapshot_balance,omitempty"`
	// PortfolioStateBalance is the latest local portfolio-state total for this asset.
	PortfolioStateBalance string `json:"portfolio_state_balance,omitempty"`
	// ProviderPnLDelta is the signed local fill-derived balance delta for this asset.
	ProviderPnLDelta string `json:"provider_pnl_delta,omitempty"`
	// ExternalCashFlowDelta is the signed deposit, withdrawal, reward, airdrop, rebate, and fee-adjustment delta.
	ExternalCashFlowDelta string `json:"external_cash_flow_delta,omitempty"`
	// LedgerDelta is ProviderPnLDelta plus ExternalCashFlowDelta.
	LedgerDelta string `json:"ledger_delta,omitempty"`
	// SnapshotVsPortfolioDrift is provider snapshot balance minus portfolio-state balance.
	SnapshotVsPortfolioDrift string `json:"snapshot_vs_portfolio_drift,omitempty"`
	// SnapshotVsLedgerDrift is provider snapshot balance minus ledger delta when no opening baseline is supplied.
	SnapshotVsLedgerDrift string `json:"snapshot_vs_ledger_drift,omitempty"`
	// Findings lists row-local reconciliation caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// PortfolioLedgerReconciliationReport summarizes deterministic no-secret portfolio reconciliation evidence.
type PortfolioLedgerReconciliationReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized provider filter.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID is the local account filter.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID is the local wallet filter.
	WalletID string `json:"wallet_id,omitempty"`
	// Rows contains per-asset reconciliation summaries.
	Rows []PortfolioLedgerReconciliationRow `json:"rows"`
	// CashFlows contains matching cash-flow rows when IncludeRows is true.
	CashFlows []PortfolioCashFlowRecord `json:"cash_flows,omitempty"`
	// PnLRows contains matching provider PnL rows when IncludeRows is true.
	PnLRows []ProviderPnLAttributionRecord `json:"pnl_rows,omitempty"`
	// Summary stores compact counters for UI cards.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the accounting boundary and why this report is not tax advice.
	Explanation string `json:"explanation"`
}

// WalletTransactionSimulationRequest describes a no-secret transaction simulation or signer handoff preview.
type WalletTransactionSimulationRequest struct {
	// WalletID optionally selects a locally registered wallet.
	WalletID string `json:"wallet_id,omitempty"`
	// Chain identifies the blockchain network for the call.
	Chain string `json:"chain"`
	// FromAddress is the public sender address when WalletID is not supplied.
	FromAddress string `json:"from_address,omitempty"`
	// ToAddress is the recipient or contract address.
	ToAddress string `json:"to_address,omitempty"`
	// ContractAddress is the smart-contract address for contract calls, approvals, staking, or swaps.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method is transfer, approve, setApprovalForAll, swap, stake, unstake, delegate, or another bounded method label.
	Method string `json:"method"`
	// Asset is the native asset or token symbol involved in the call.
	Asset string `json:"asset,omitempty"`
	// Amount is the human-readable asset amount involved in the call.
	Amount string `json:"amount,omitempty"`
	// NativeValue is the human-readable native-chain value attached to the call.
	NativeValue string `json:"native_value,omitempty"`
	// SpenderAddress is the spender address for approval-like methods.
	SpenderAddress string `json:"spender_address,omitempty"`
	// DataDigestSHA256 fingerprints calldata generated outside this process.
	DataDigestSHA256 string `json:"data_digest_sha256,omitempty"`
	// MaxFee is the maximum network fee accepted by the operator.
	MaxFee string `json:"max_fee,omitempty"`
	// SlippageBps is the maximum slippage accepted for swap-like calls.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// GrantedScopes lists local scopes granted for simulation or external signer handoff.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit chain, contract, and wallet-session terms acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation for signer handoff.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for signer handoff readiness.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns a pure simulation report and never declares signer handoff readiness.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or worker that created this request.
	Actor string `json:"actor,omitempty"`
}

// WalletTransactionSimulationResult reports local transaction-risk findings without signing or broadcasting anything.
type WalletTransactionSimulationResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// SimulationID is a stable local identifier for this normalized simulation input.
	SimulationID string `json:"simulation_id"`
	// Allowed reports whether local gates permit external signer handoff readiness.
	Allowed bool `json:"allowed"`
	// DryRun reports whether this was a simulation-only request.
	DryRun bool `json:"dry_run"`
	// RiskScore is a deterministic local score from 0 to 100; higher means more review pressure.
	RiskScore int `json:"risk_score"`
	// RequiredScopes lists scopes needed for signer handoff readiness.
	RequiredScopes []string `json:"required_scopes"`
	// Checklist lists operator controls that must be satisfied outside this generic archive.
	Checklist []string `json:"checklist"`
	// NormalizedCall stores a no-secret normalized call preview.
	NormalizedCall map[string]string `json:"normalized_call"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the custody boundary.
	Explanation string `json:"explanation"`
}

// PaymentProviderExecutionPlanRequest describes a no-secret payment-provider adapter readiness check.
type PaymentProviderExecutionPlanRequest struct {
	// Provider identifies the payment provider registry key.
	Provider string `json:"provider"`
	// OperationType is purchase, remittance, or recurring_payment for payment-provider plans.
	OperationType string `json:"operation_type"`
	// MerchantCategory classifies the merchant domain, for example tickets, ecommerce, adult, gambling, casino, gaming, or SaaS.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// Country is the account, merchant, or beneficiary country being evaluated.
	Country string `json:"country,omitempty"`
	// Amount is the human-readable requested amount.
	Amount string `json:"amount,omitempty"`
	// Currency is the fiat or wallet currency for the requested operation.
	Currency string `json:"currency,omitempty"`
	// Recurrence is once, daily, weekly, monthly, yearly, or provider_managed.
	Recurrence string `json:"recurrence,omitempty"`
	// Counterparty stores a bounded no-secret merchant or recipient label.
	Counterparty string `json:"counterparty,omitempty"`
}

// PaymentProviderExecutionGate describes one readiness gate for a payment-provider adapter.
type PaymentProviderExecutionGate struct {
	// Key is the stable gate identifier.
	Key string `json:"key"`
	// Label is the operator-visible gate label.
	Label string `json:"label"`
	// Status is ready, review, or blocked.
	Status string `json:"status"`
	// Evidence stores bounded evidence or missing-control text.
	Evidence string `json:"evidence,omitempty"`
}

// PaymentProviderExecutionPlan reports whether a payment-provider operation is ready for a deployment-owned adapter.
type PaymentProviderExecutionPlan struct {
	// GeneratedAt is the UTC time when the plan was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationType is the normalized operation type.
	OperationType string `json:"operation_type"`
	// PolicyStatus is the local registry status for the provider.
	PolicyStatus string `json:"policy_status"`
	// ReadyForAdapterHandoff reports whether all strict gates are ready.
	ReadyForAdapterHandoff bool `json:"ready_for_adapter_handoff"`
	// Gates lists strict policy, KYC, merchant-category, amount, currency, recurrence, and adapter-boundary gates.
	Gates []PaymentProviderExecutionGate `json:"gates"`
	// RequiredScopes lists local scopes needed before recording or handing off this operation.
	RequiredScopes []string `json:"required_scopes"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// ExecutionBoundary describes what this generic project does not execute.
	ExecutionBoundary string `json:"execution_boundary"`
}

// FinancialOperationDrilldownReport correlates one financial ledger row with local actions, strategy events, and reconciliation evidence.
type FinancialOperationDrilldownReport struct {
	// GeneratedAt is the UTC time when the drill-down was built.
	GeneratedAt time.Time `json:"generated_at"`
	// OperationID is the financial operation identifier requested by the UI.
	OperationID string `json:"operation_id"`
	// Operation stores the matching financial ledger row when found.
	Operation *FinancialOperationRecord `json:"operation,omitempty"`
	// RelatedAction stores the linked crypto action when RelatedActionID is present and found.
	RelatedAction *ActionRecord `json:"related_action,omitempty"`
	// RelatedStrategyApplication stores the linked strategy application when StrategyApplicationID is present and found.
	RelatedStrategyApplication *StrategyApplicationRecord `json:"related_strategy_application,omitempty"`
	// StrategyEvents stores strategy execution events linked to the operation strategy application.
	StrategyEvents []StrategyExecutionEvent `json:"strategy_events,omitempty"`
	// PnLRows stores provider PnL rows linked by action, execution, strategy application, provider, or asset.
	PnLRows []ProviderPnLAttributionRecord `json:"pnl_rows,omitempty"`
	// CashFlows stores portfolio cash-flow rows linked by action, financial operation, provider, or asset.
	CashFlows []PortfolioCashFlowRecord `json:"cash_flows,omitempty"`
	// ProviderPlan stores a strict payment-provider readiness plan for the operation provider and category.
	ProviderPlan PaymentProviderExecutionPlan `json:"provider_plan"`
	// Findings lists missing links and reconciliation caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the command -> operation -> provider result -> reconciliation boundary.
	Explanation string `json:"explanation"`
}

// RecordPortfolioCashFlow validates and optionally persists one no-secret portfolio cash-flow row.
func (s *Store) RecordPortfolioCashFlow(request PortfolioCashFlowRequest) (PortfolioCashFlowResult, error) {
	if s == nil {
		return PortfolioCashFlowResult{}, errors.New("crypto store is disabled")
	}
	if portfolioCashFlowRequestContainsRawSecret(request) {
		return PortfolioCashFlowResult{}, errors.New("portfolio cash-flow requests must not contain raw secrets")
	}
	now := time.Now().UTC()
	request = normalizePortfolioCashFlowRequest(request)
	findings := evaluatePortfolioCashFlowPolicy(request)
	record := buildPortfolioCashFlowRecord(request, now, findings)
	allowed := !hasBlocker(findings)
	persisted := false
	if !request.DryRun && allowed {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return PortfolioCashFlowResult{}, err
		}
		workspace.ensure()
		if len(workspace.PortfolioCashFlows) >= s.maxActions {
			workspace.PortfolioCashFlows = append([]PortfolioCashFlowRecord{}, workspace.PortfolioCashFlows[len(workspace.PortfolioCashFlows)-s.maxActions+1:]...)
		}
		workspace.PortfolioCashFlows = append(workspace.PortfolioCashFlows, record)
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return PortfolioCashFlowResult{}, err
		}
		persisted = true
	}
	return PortfolioCashFlowResult{GeneratedAt: now, Allowed: allowed, DryRun: request.DryRun, Persisted: persisted, RequiredScopes: []string{"portfolio.cashflow.record"}, Record: record, Findings: findings, Explanation: "Portfolio cash-flow rows record deposits, withdrawals, transfers, rewards, airdrops, rebates, and fee adjustments as no-secret reconciliation evidence. They do not move funds, sign transactions, or replace tax/accounting review."}, nil
}

// BuildPortfolioLedgerReconciliationReport builds an asset-level reconciliation report from local no-secret evidence.
func (s *Store) BuildPortfolioLedgerReconciliationReport(request PortfolioLedgerReconciliationRequest) (PortfolioLedgerReconciliationReport, error) {
	if s == nil {
		return PortfolioLedgerReconciliationReport{}, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PortfolioLedgerReconciliationReport{}, err
	}
	return BuildPortfolioLedgerReconciliationReport(workspace, request, time.Now().UTC()), nil
}

// BuildPortfolioLedgerReconciliationReport builds an asset-level reconciliation report from a supplied workspace snapshot.
func BuildPortfolioLedgerReconciliationReport(workspace Workspace, request PortfolioLedgerReconciliationRequest, now time.Time) PortfolioLedgerReconciliationReport {
	workspace.ensure()
	request = normalizePortfolioLedgerReconciliationRequest(request)
	finder := reconciliationAccumulator{rows: map[string]*PortfolioLedgerReconciliationRow{}, tolerance: ratOrZero(request.DriftTolerance)}
	matchedFlows := make([]PortfolioCashFlowRecord, 0)
	matchedPnL := make([]ProviderPnLAttributionRecord, 0)
	for _, snapshot := range latestProviderSnapshotsByAccount(workspace.ProviderAccountSnapshots, request) {
		for _, balance := range snapshot.Balances {
			asset := normalizeAsset(balance.Asset)
			if !assetMatches(asset, request.Asset) {
				continue
			}
			row := finder.row(asset)
			finder.add(&row.ProviderSnapshotBalance, firstNonEmptyString(balance.Total, balance.Free))
		}
	}
	for _, state := range latestPortfolioStatesByAccount(workspace.PortfolioStates, request) {
		for _, balance := range state.Balances {
			asset := normalizeAsset(balance.Asset)
			if !assetMatches(asset, request.Asset) {
				continue
			}
			row := finder.row(asset)
			finder.add(&row.PortfolioStateBalance, firstNonEmptyString(balance.Total, balance.Free))
		}
	}
	for _, pnl := range workspace.ProviderPnLAttributions {
		if !pnlMatches(pnl, request) || pnl.Status != ProviderPnLAttributionStatusImported {
			continue
		}
		if request.IncludeRows {
			matchedPnL = append(matchedPnL, pnl)
		}
		if asset := normalizeAsset(pnl.BaseAsset); assetMatches(asset, request.Asset) {
			row := finder.row(asset)
			finder.add(&row.ProviderPnLDelta, pnl.BaseDelta)
		}
		if asset := normalizeAsset(pnl.QuoteAsset); assetMatches(asset, request.Asset) {
			row := finder.row(asset)
			finder.add(&row.ProviderPnLDelta, pnl.QuoteCashDelta)
		}
		if asset := normalizeAsset(pnl.FeeAsset); assetMatches(asset, request.Asset) {
			row := finder.row(asset)
			finder.sub(&row.ProviderPnLDelta, pnl.FeeAmount)
		}
	}
	for _, flow := range workspace.PortfolioCashFlows {
		if !cashFlowMatches(flow, request) || flow.Status != PortfolioCashFlowStatusImported {
			continue
		}
		if request.IncludeRows {
			matchedFlows = append(matchedFlows, flow)
		}
		if asset := normalizeAsset(flow.Asset); assetMatches(asset, request.Asset) {
			row := finder.row(asset)
			finder.add(&row.ExternalCashFlowDelta, flow.SignedAmount)
		}
		if asset := normalizeAsset(flow.QuoteAsset); assetMatches(asset, request.Asset) {
			row := finder.row(asset)
			finder.add(&row.ExternalCashFlowDelta, flow.SignedQuoteAmount)
		}
	}
	rows := make([]PortfolioLedgerReconciliationRow, 0, len(finder.rows))
	for _, row := range finder.rows {
		finder.compute(row)
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(i int, j int) bool { return rows[i].Asset < rows[j].Asset })
	findings := make([]PolicyFinding, 0, 4)
	if len(rows) == 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "reconciliation_evidence_missing", Message: "No matching provider snapshot, portfolio state, PnL, or external cash-flow rows were found."})
	}
	summary := map[string]int{"assets": len(rows), "cash_flows": len(matchedFlows), "pnl_rows": len(matchedPnL)}
	for _, row := range rows {
		if hasBlocker(row.Findings) {
			summary["blocked_assets"]++
		}
		if len(row.Findings) > 0 {
			summary["flagged_assets"]++
		}
	}
	return PortfolioLedgerReconciliationReport{GeneratedAt: now, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, WalletID: request.WalletID, Rows: rows, CashFlows: matchedFlows, PnLRows: matchedPnL, Summary: summary, Findings: findings, Explanation: "This report compares latest provider snapshots, latest local portfolio state, fill-derived deltas, and external cash-flow rows. A non-zero drift is a reconciliation signal, not proof of provider error or tax treatment."}
}

// BuildWalletTransactionSimulation produces a deterministic no-secret transaction risk preview.
func BuildWalletTransactionSimulation(workspace Workspace, request WalletTransactionSimulationRequest, now time.Time) WalletTransactionSimulationResult {
	workspace.ensure()
	request = normalizeWalletTransactionSimulationRequest(request)
	findings := evaluateWalletTransactionSimulationPolicy(workspace, request)
	risk := walletSimulationRiskScore(request, findings)
	call := map[string]string{"wallet_id": request.WalletID, "chain": request.Chain, "from_address": bounded(request.FromAddress, 120), "to_address": bounded(request.ToAddress, 120), "contract_address": bounded(request.ContractAddress, 120), "method": request.Method, "asset": request.Asset, "amount": bounded(request.Amount, 80), "native_value": bounded(request.NativeValue, 80), "spender_address": bounded(request.SpenderAddress, 120), "data_digest_sha256": bounded(request.DataDigestSHA256, 96), "max_fee": bounded(request.MaxFee, 80)}
	required := walletSimulationRequiredScopes(request)
	allowed := !hasBlocker(findings) && !request.DryRun
	if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase || !containsAll(request.GrantedScopes, required) {
		allowed = false
	}
	return WalletTransactionSimulationResult{GeneratedAt: now, SimulationID: stableID("wallet_sim", request.WalletID, request.Chain, request.FromAddress, request.ToAddress, request.ContractAddress, request.Method, request.Asset, request.Amount, request.NativeValue, request.DataDigestSHA256), Allowed: allowed, DryRun: request.DryRun, RiskScore: risk, RequiredScopes: required, Checklist: []string{"Verify recipient or contract allowlist.", "Verify external simulation output from the wallet or chain-specific simulator.", "Verify fee, slippage, token approvals, and spender address.", "Confirm in a hardware wallet or WalletConnect session; never paste raw seed phrases into Manax."}, NormalizedCall: call, Findings: findings, Explanation: "The simulation layer performs local policy and shape checks only. It does not sign, broadcast, store raw keys, estimate chain state, or guarantee smart-contract behavior."}
}

// BuildPaymentProviderExecutionPlan builds a strict payment-provider adapter-readiness plan.
func BuildPaymentProviderExecutionPlan(request PaymentProviderExecutionPlanRequest, now time.Time) PaymentProviderExecutionPlan {
	request = normalizePaymentProviderExecutionPlanRequest(request)
	provider, found := findPaymentServiceDescriptor(request.Provider)
	findings := make([]PolicyFinding, 0, 8)
	gates := make([]PaymentProviderExecutionGate, 0, 8)
	if !found {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "payment_provider_unknown", Message: "Provider is not present in the local payment-service registry."})
		gates = append(gates, paymentGate("provider_registry", "Provider registry entry", "blocked", "provider is unknown"))
	} else {
		gates = append(gates, paymentGate("provider_registry", "Provider registry entry", "ready", provider.DisplayName))
	}
	policyStatus := "unknown"
	if found {
		policyStatus = provider.PolicyStatus
		status := "ready"
		if policyStatus == "manual_review" {
			status = "review"
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_manual_review_required", Message: "Provider remains manual_review until current deployment terms, KYC, country, payout, chargeback, and restricted-use policies are checked."})
		}
		if policyStatus == "restricted" {
			status = "blocked"
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_restricted", Message: "Provider is restricted by local policy."})
		}
		gates = append(gates, paymentGate("provider_policy", "Provider policy status", status, policyStatus))
	}
	operationReady := request.OperationType == FinancialOperationPurchase || request.OperationType == FinancialOperationRemittance || request.OperationType == FinancialOperationRecurring
	if !operationReady {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "operation_not_payment_provider_supported", Message: "Payment-provider adapters only cover purchase, remittance, and recurring_payment operations."})
	}
	gates = append(gates, paymentGate("operation_type", "Operation type", readyOrBlocked(operationReady), request.OperationType))
	amountReady := request.Amount == "" || positiveDecimal(request.Amount)
	if !amountReady {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "amount_invalid", Message: "Amount must be a positive decimal when supplied."})
	}
	gates = append(gates, paymentGate("amount_currency", "Amount and currency", readyOrBlocked(amountReady && request.Currency != ""), request.Amount+" "+request.Currency))
	merchantStatus := "ready"
	if isHighRiskMerchantCategory(request.MerchantCategory) {
		merchantStatus = "blocked"
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "restricted_merchant_category", Message: "Adult, casino, gambling, betting, and lottery categories require provider-specific legal review and are blocked in the generic adapter plan."})
	}
	gates = append(gates, paymentGate("merchant_category", "Merchant-category policy", merchantStatus, request.MerchantCategory))
	recurrenceReady := request.OperationType != FinancialOperationRecurring || request.Recurrence != ""
	gates = append(gates, paymentGate("recurrence", "Recurring billing model", readyOrBlocked(recurrenceReady), request.Recurrence))
	gates = append(gates, paymentGate("adapter_boundary", "Deployment-owned adapter boundary", "review", "requires provider credentials, webhook verification, idempotency, dispute handling, sanctions screening, and ledger reconciliation outside the generic archive"))
	findings = append(findings, PolicyFinding{Severity: "warning", Code: "adapter_not_embedded", Message: "This generic archive produces a strict plan and ledger evidence; it does not submit live payment, remittance, adult, casino, gambling, or subscription provider calls."})
	return PaymentProviderExecutionPlan{GeneratedAt: now, Provider: request.Provider, OperationType: request.OperationType, PolicyStatus: policyStatus, ReadyForAdapterHandoff: !hasBlocker(findings), Gates: gates, RequiredScopes: requiredFinancialScopes(FinancialOperationRequest{OperationType: request.OperationType}), Findings: findings, ExecutionBoundary: "No live payment-provider execution is embedded. A deployment-owned adapter must implement current provider terms, KYC, country eligibility, restricted merchant categories, refunds, disputes, payouts, idempotency, and reconciliation."}
}

// BuildFinancialOperationDrilldown correlates one financial operation with local no-secret execution evidence.
func BuildFinancialOperationDrilldown(workspace Workspace, operationID string, now time.Time) FinancialOperationDrilldownReport {
	workspace.ensure()
	operationID = strings.TrimSpace(operationID)
	findings := make([]PolicyFinding, 0, 8)
	var operation *FinancialOperationRecord
	for i := range workspace.FinancialOperations {
		if workspace.FinancialOperations[i].ID == operationID {
			operation = &workspace.FinancialOperations[i]
			break
		}
	}
	if operation == nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "financial_operation_not_found", Message: "No financial ledger row matched the requested operation id."})
		return FinancialOperationDrilldownReport{GeneratedAt: now, OperationID: operationID, ProviderPlan: BuildPaymentProviderExecutionPlan(PaymentProviderExecutionPlanRequest{}, now), Findings: findings, Explanation: "The drill-down needs a valid financial operation id."}
	}
	var action *ActionRecord
	for i := range workspace.Actions {
		if workspace.Actions[i].ID == operation.RelatedActionID {
			action = &workspace.Actions[i]
			break
		}
	}
	if operation.RelatedActionID != "" && action == nil {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "related_action_missing", Message: "The ledger row references a crypto action that is not present in the workspace."})
	}
	var application *StrategyApplicationRecord
	for i := range workspace.StrategyApplications {
		if workspace.StrategyApplications[i].ID == operation.StrategyApplicationID {
			application = &workspace.StrategyApplications[i]
			break
		}
	}
	if operation.StrategyApplicationID != "" && application == nil {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "strategy_application_missing", Message: "The ledger row references a strategy application that is not present in the workspace."})
	}
	events := make([]StrategyExecutionEvent, 0)
	for _, event := range workspace.StrategyEvents {
		if operation.StrategyApplicationID != "" && event.ApplicationID == operation.StrategyApplicationID {
			events = append(events, event)
		}
	}
	pnlRows := make([]ProviderPnLAttributionRecord, 0)
	for _, row := range workspace.ProviderPnLAttributions {
		if financialOperationMatchesPnL(*operation, row) {
			pnlRows = append(pnlRows, row)
		}
	}
	cashFlows := make([]PortfolioCashFlowRecord, 0)
	for _, row := range workspace.PortfolioCashFlows {
		if row.RelatedFinancialOperationID == operation.ID || row.RelatedActionID == operation.RelatedActionID || (operation.Provider != "" && row.Provider == operation.Provider && (operation.Asset == "" || row.Asset == operation.Asset)) {
			cashFlows = append(cashFlows, row)
		}
	}
	if len(pnlRows) == 0 && len(cashFlows) == 0 && operation.Status == FinancialOperationStatusRecorded {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "reconciliation_rows_missing", Message: "Recorded operation has no linked PnL or portfolio cash-flow rows yet."})
	}
	plan := BuildPaymentProviderExecutionPlan(PaymentProviderExecutionPlanRequest{Provider: operation.Provider, OperationType: operation.OperationType, MerchantCategory: operation.MerchantCategory, Amount: operation.Amount, Currency: operation.Currency, Recurrence: operation.Recurrence, Counterparty: operation.Counterparty}, now)
	return FinancialOperationDrilldownReport{GeneratedAt: now, OperationID: operationID, Operation: operation, RelatedAction: action, RelatedStrategyApplication: application, StrategyEvents: events, PnLRows: pnlRows, CashFlows: cashFlows, ProviderPlan: plan, Findings: findings, Explanation: "This drill-down links the user-command digest and financial ledger row to local action, strategy, provider-result, PnL, and portfolio-reconciliation evidence. Missing rows indicate evidence still needs import or provider adapter reconciliation."}
}

func normalizePortfolioCashFlowRequest(request PortfolioCashFlowRequest) PortfolioCashFlowRequest {
	request.FlowType = normalizePortfolioFlowType(request.FlowType)
	request.Provider = normalizeProvider(request.Provider)
	request.ExchangeAccountID = bounded(request.ExchangeAccountID, 120)
	request.WalletID = bounded(request.WalletID, 120)
	request.Chain = normalizeToken(request.Chain)
	request.Asset = normalizeAsset(request.Asset)
	request.Amount = strings.TrimSpace(request.Amount)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.QuoteAmount = strings.TrimSpace(request.QuoteAmount)
	request.Counterparty = bounded(request.Counterparty, 160)
	request.ExternalReference = bounded(request.ExternalReference, 240)
	request.UserCommand = redactSensitiveText(request.UserCommand, 500)
	request.RelatedFinancialOperationID = bounded(request.RelatedFinancialOperationID, 120)
	request.RelatedActionID = bounded(request.RelatedActionID, 120)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	if request.FlowTime.IsZero() {
		request.FlowTime = time.Now().UTC()
	}
	return request
}

func normalizePortfolioFlowType(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case PortfolioFlowDeposit, PortfolioFlowWithdrawal, PortfolioFlowTransferIn, PortfolioFlowTransferOut, PortfolioFlowStakingReward, PortfolioFlowAirdrop, PortfolioFlowRebate, PortfolioFlowFeeAdjustment:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func evaluatePortfolioCashFlowPolicy(request PortfolioCashFlowRequest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	if request.FlowType == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "flow_type_invalid", Message: "A supported portfolio cash-flow type is required."})
	}
	if request.Asset == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "asset_required", Message: "Asset is required."})
	}
	if !positiveDecimal(request.Amount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "amount_invalid", Message: "Amount must be a positive decimal."})
	}
	if request.QuoteAmount != "" && !positiveDecimal(request.QuoteAmount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "quote_amount_invalid", Message: "Quote amount must be a positive decimal when supplied."})
	}
	if request.Provider != "" && !paymentOrCryptoProviderSupported(request.Provider) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_unsupported", Message: "Provider is not present in the exchange or payment-service registry."})
	}
	if (request.FlowType == PortfolioFlowWithdrawal || request.FlowType == PortfolioFlowTransferOut) && request.Counterparty == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "counterparty_missing", Message: "Outbound flows should include a no-secret counterparty label for audit review."})
	}
	if !request.DryRun {
		if !contains(request.GrantedScopes, "portfolio.cashflow.record") {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "scope_missing", Message: "Non-dry-run cash-flow persistence requires portfolio.cashflow.record scope."})
		}
		if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "confirmation_missing", Message: "Non-dry-run cash-flow persistence requires terms acceptance, confirmation, and APPLY."})
		}
	}
	return findings
}

func buildPortfolioCashFlowRecord(request PortfolioCashFlowRequest, now time.Time, findings []PolicyFinding) PortfolioCashFlowRecord {
	signed := signedByFlowType(request.FlowType, request.Amount)
	signedQuote := ""
	if request.QuoteAmount != "" {
		signedQuote = signedByFlowType(request.FlowType, request.QuoteAmount)
	}
	status := PortfolioCashFlowStatusPreview
	if !request.DryRun && !hasBlocker(findings) {
		status = PortfolioCashFlowStatusImported
	} else if hasBlocker(findings) {
		status = PortfolioCashFlowStatusRejected
	}
	return PortfolioCashFlowRecord{ID: stableID("pcf", request.FlowType, request.Provider, request.ExchangeAccountID, request.WalletID, request.Chain, request.Asset, request.Amount, request.FlowTime.Format(time.RFC3339Nano), request.ExternalReference), CreatedAt: now, UpdatedAt: now, Status: status, FlowType: request.FlowType, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, WalletID: request.WalletID, Chain: request.Chain, Asset: request.Asset, Amount: request.Amount, SignedAmount: signed, QuoteAsset: request.QuoteAsset, QuoteAmount: request.QuoteAmount, SignedQuoteAmount: signedQuote, FlowTime: request.FlowTime, Counterparty: request.Counterparty, ExternalReferenceDigestSHA256: optionalDigest(request.ExternalReference), UserCommandDigestSHA256: optionalDigest(request.UserCommand), UserCommandPreview: bounded(request.UserCommand, 240), RelatedFinancialOperationID: request.RelatedFinancialOperationID, RelatedActionID: request.RelatedActionID, Actor: request.Actor, Note: request.Note, Findings: findings}
}

func signedByFlowType(flowType string, amount string) string {
	parsed, ok := new(big.Rat).SetString(strings.TrimSpace(amount))
	if !ok {
		return ""
	}
	switch flowType {
	case PortfolioFlowWithdrawal, PortfolioFlowTransferOut, PortfolioFlowFeeAdjustment:
		parsed.Neg(parsed)
	}
	return parsed.FloatString(8)
}

func optionalDigest(value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return digestStrings(value)
}

func portfolioCashFlowRequestContainsRawSecret(request PortfolioCashFlowRequest) bool {
	joined := strings.Join([]string{request.Provider, request.ExchangeAccountID, request.WalletID, request.Chain, request.Asset, request.Counterparty, request.ExternalReference, request.UserCommand, request.Actor, request.Note}, " ")
	return containsRawSecret(joined)
}

func normalizePortfolioLedgerReconciliationRequest(request PortfolioLedgerReconciliationRequest) PortfolioLedgerReconciliationRequest {
	request.Provider = normalizeProvider(request.Provider)
	request.ExchangeAccountID = bounded(request.ExchangeAccountID, 120)
	request.WalletID = bounded(request.WalletID, 120)
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.DriftTolerance = strings.TrimSpace(request.DriftTolerance)
	return request
}

type reconciliationAccumulator struct {
	rows      map[string]*PortfolioLedgerReconciliationRow
	tolerance *big.Rat
}

func (a reconciliationAccumulator) row(asset string) *PortfolioLedgerReconciliationRow {
	if a.rows[asset] == nil {
		a.rows[asset] = &PortfolioLedgerReconciliationRow{Asset: asset}
	}
	return a.rows[asset]
}

func (a reconciliationAccumulator) add(target *string, value string) {
	left := ratOrZero(*target)
	right, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return
	}
	left.Add(left, right)
	*target = left.FloatString(8)
}

func (a reconciliationAccumulator) sub(target *string, value string) {
	parsed, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return
	}
	parsed.Neg(parsed)
	a.add(target, parsed.FloatString(18))
}

func (a reconciliationAccumulator) compute(row *PortfolioLedgerReconciliationRow) {
	ledger := addRatStrings(row.ProviderPnLDelta, row.ExternalCashFlowDelta)
	row.LedgerDelta = ledger
	if row.ProviderSnapshotBalance != "" && row.PortfolioStateBalance != "" {
		row.SnapshotVsPortfolioDrift = subRatStrings(row.ProviderSnapshotBalance, row.PortfolioStateBalance)
		if !withinTolerance(row.SnapshotVsPortfolioDrift, a.tolerance) {
			row.Findings = append(row.Findings, PolicyFinding{Severity: "warning", Code: "snapshot_portfolio_drift", Message: "Provider snapshot and local portfolio-state balance differ for this asset."})
		}
	}
	if row.ProviderSnapshotBalance != "" && ledger != "" {
		row.SnapshotVsLedgerDrift = subRatStrings(row.ProviderSnapshotBalance, ledger)
		if !withinTolerance(row.SnapshotVsLedgerDrift, a.tolerance) {
			row.Findings = append(row.Findings, PolicyFinding{Severity: "warning", Code: "snapshot_ledger_drift", Message: "Provider snapshot and local ledger delta differ; verify opening balance, transfers, rewards, rebates, and duplicate fills."})
		}
	}
	if row.ProviderSnapshotBalance == "" {
		row.Findings = append(row.Findings, PolicyFinding{Severity: "warning", Code: "provider_snapshot_missing", Message: "No latest provider snapshot balance is available for this asset."})
	}
}

func latestProviderSnapshotsByAccount(snapshots []ProviderAccountSnapshot, request PortfolioLedgerReconciliationRequest) []ProviderAccountSnapshot {
	latest := map[string]ProviderAccountSnapshot{}
	for _, snapshot := range snapshots {
		if snapshot.Status != ProviderSnapshotStatusImported || !providerAccountMatches(snapshot.Provider, snapshot.ExchangeAccountID, request.Provider, request.ExchangeAccountID) {
			continue
		}
		key := snapshot.Provider + "\x00" + snapshot.ExchangeAccountID
		previous, ok := latest[key]
		if !ok || newestTime(snapshot.ObservedAt, snapshot.UpdatedAt).After(newestTime(previous.ObservedAt, previous.UpdatedAt)) {
			latest[key] = snapshot
		}
	}
	out := make([]ProviderAccountSnapshot, 0, len(latest))
	for _, snapshot := range latest {
		out = append(out, snapshot)
	}
	return out
}

func latestPortfolioStatesByAccount(states []PortfolioState, request PortfolioLedgerReconciliationRequest) []PortfolioState {
	latest := map[string]PortfolioState{}
	for _, state := range states {
		if !providerAccountMatches(state.Provider, state.ExchangeAccountID, request.Provider, request.ExchangeAccountID) {
			continue
		}
		key := state.Provider + "\x00" + state.ExchangeAccountID
		previous, ok := latest[key]
		if !ok || state.UpdatedAt.After(previous.UpdatedAt) {
			latest[key] = state
		}
	}
	out := make([]PortfolioState, 0, len(latest))
	for _, state := range latest {
		out = append(out, state)
	}
	return out
}

func newestTime(values ...time.Time) time.Time {
	var latest time.Time
	for _, value := range values {
		if value.After(latest) {
			latest = value
		}
	}
	return latest
}

func providerAccountMatches(provider string, account string, expectedProvider string, expectedAccount string) bool {
	provider = normalizeProvider(provider)
	if expectedProvider != "" && provider != expectedProvider {
		return false
	}
	if expectedAccount != "" && strings.TrimSpace(account) != expectedAccount {
		return false
	}
	return true
}

func pnlMatches(row ProviderPnLAttributionRecord, request PortfolioLedgerReconciliationRequest) bool {
	if !providerAccountMatches(row.Provider, row.ExchangeAccountID, request.Provider, request.ExchangeAccountID) {
		return false
	}
	if request.QuoteAsset != "" && normalizeAsset(row.QuoteAsset) != request.QuoteAsset && normalizeAsset(row.FeeAsset) != request.QuoteAsset {
		return false
	}
	return request.Asset == "" || normalizeAsset(row.BaseAsset) == request.Asset || normalizeAsset(row.QuoteAsset) == request.Asset || normalizeAsset(row.FeeAsset) == request.Asset
}

func cashFlowMatches(row PortfolioCashFlowRecord, request PortfolioLedgerReconciliationRequest) bool {
	if !providerAccountMatches(row.Provider, row.ExchangeAccountID, request.Provider, request.ExchangeAccountID) {
		return false
	}
	if request.WalletID != "" && row.WalletID != request.WalletID {
		return false
	}
	if request.QuoteAsset != "" && normalizeAsset(row.QuoteAsset) != request.QuoteAsset {
		return false
	}
	return request.Asset == "" || normalizeAsset(row.Asset) == request.Asset || normalizeAsset(row.QuoteAsset) == request.Asset
}

func assetMatches(asset string, expected string) bool {
	return asset != "" && (expected == "" || asset == expected)
}

func addRatStrings(values ...string) string {
	result := new(big.Rat)
	seen := false
	for _, value := range values {
		parsed, ok := new(big.Rat).SetString(strings.TrimSpace(value))
		if ok {
			result.Add(result, parsed)
			seen = true
		}
	}
	if !seen {
		return ""
	}
	return result.FloatString(8)
}

func subRatStrings(left string, right string) string {
	l := ratOrZero(left)
	r, ok := new(big.Rat).SetString(strings.TrimSpace(right))
	if ok {
		l.Sub(l, r)
	}
	return l.FloatString(8)
}

func ratOrZero(value string) *big.Rat {
	parsed, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return new(big.Rat)
	}
	return parsed
}

func withinTolerance(value string, tolerance *big.Rat) bool {
	parsed, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	if !ok {
		return true
	}
	if parsed.Sign() < 0 {
		parsed.Neg(parsed)
	}
	return parsed.Cmp(tolerance) <= 0
}

func normalizeWalletTransactionSimulationRequest(request WalletTransactionSimulationRequest) WalletTransactionSimulationRequest {
	request.WalletID = bounded(request.WalletID, 120)
	request.Chain = normalizeToken(request.Chain)
	request.FromAddress = bounded(strings.TrimSpace(request.FromAddress), 120)
	request.ToAddress = bounded(strings.TrimSpace(request.ToAddress), 120)
	request.ContractAddress = bounded(strings.TrimSpace(request.ContractAddress), 120)
	request.Method = bounded(strings.ToLower(strings.TrimSpace(request.Method)), 80)
	request.Asset = normalizeAsset(request.Asset)
	request.Amount = strings.TrimSpace(request.Amount)
	request.NativeValue = strings.TrimSpace(request.NativeValue)
	request.SpenderAddress = bounded(strings.TrimSpace(request.SpenderAddress), 120)
	request.DataDigestSHA256 = bounded(strings.TrimSpace(request.DataDigestSHA256), 96)
	request.MaxFee = strings.TrimSpace(request.MaxFee)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.Actor = bounded(request.Actor, 80)
	return request
}

func evaluateWalletTransactionSimulationPolicy(workspace Workspace, request WalletTransactionSimulationRequest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 12)
	if request.Chain == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "chain_required", Message: "Chain is required for wallet transaction simulation."})
	}
	if request.WalletID != "" {
		wallet, ok := findWallet(workspace.Wallets, request.WalletID)
		if !ok {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_not_active", Message: "Wallet id is missing or not active."})
		} else {
			if request.Chain != "" && wallet.Chain != "" && wallet.Chain != request.Chain {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_chain_mismatch", Message: "Wallet chain does not match the requested simulation chain."})
			}
			if request.FromAddress == "" {
				request.FromAddress = wallet.Address
			}
		}
	}
	if request.FromAddress == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "from_address_missing", Message: "Supplying a public sender address improves allowlist and chain checks."})
	}
	if request.ToAddress == "" && request.ContractAddress == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "destination_missing", Message: "A recipient or contract address is required."})
	}
	if request.Method == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "method_required", Message: "Method is required."})
	}
	if request.Amount != "" && !positiveDecimal(request.Amount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "amount_invalid", Message: "Amount must be a positive decimal when supplied."})
	}
	if request.NativeValue != "" && !positiveDecimal(request.NativeValue) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "native_value_invalid", Message: "Native value must be a positive decimal when supplied."})
	}
	if request.MaxFee != "" && !positiveDecimal(request.MaxFee) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "max_fee_invalid", Message: "Max fee must be a positive decimal when supplied."})
	}
	if isApprovalLikeMethod(request.Method) && request.SpenderAddress == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "spender_missing", Message: "Approval-like methods require an explicit spender address."})
	}
	if isApprovalLikeMethod(request.Method) {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "approval_like_method", Message: "Approval-like methods can grant token spending power; verify spender, amount, and revocation path."})
	}
	if request.SlippageBps > 300 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "slippage_high", Message: "Slippage above 300 bps requires additional review."})
	}
	if request.Chain != "" && !hasWalletSimulationAllowlist(workspace, AllowlistKindChain, request.Chain, "", request.Method) {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "chain_allowlist_missing", Message: "No active chain allowlist entry matched this simulation."})
	}
	address := firstNonEmptyString(request.ContractAddress, request.ToAddress)
	kind := AllowlistKindRecipient
	if request.ContractAddress != "" {
		kind = AllowlistKindContract
	}
	if address != "" && !hasWalletSimulationAllowlist(workspace, kind, request.Chain, address, request.Method) {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "address_allowlist_missing", Message: "No active recipient or contract allowlist entry matched this simulation."})
	}
	if !request.DryRun {
		required := walletSimulationRequiredScopes(request)
		if !containsAll(request.GrantedScopes, required) {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "scope_missing", Message: "Signer handoff readiness requires all wallet simulation scopes."})
		}
		if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "confirmation_missing", Message: "Signer handoff readiness requires terms acceptance, confirmation, and APPLY."})
		}
	}
	return findings
}

func walletSimulationRequiredScopes(request WalletTransactionSimulationRequest) []string {
	scopes := []string{"wallet.simulate"}
	if request.Method == "transfer" || request.ToAddress != "" {
		scopes = append(scopes, "wallet.transfer")
	}
	if request.ContractAddress != "" || request.Method != "transfer" {
		scopes = append(scopes, "contract.call")
	}
	if !request.DryRun {
		scopes = append(scopes, "wallet.sign_transaction")
	}
	return normalizeList(scopes)
}

func walletSimulationRiskScore(request WalletTransactionSimulationRequest, findings []PolicyFinding) int {
	score := 0
	for _, finding := range findings {
		switch finding.Severity {
		case "blocker":
			score += 25
		case "warning":
			score += 10
		}
	}
	if isApprovalLikeMethod(request.Method) {
		score += 20
	}
	if request.ContractAddress != "" {
		score += 10
	}
	if request.SlippageBps > 300 {
		score += 10
	}
	if score > 100 {
		return 100
	}
	return score
}

func isApprovalLikeMethod(method string) bool {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "approve", "setapprovalforall", "increaseallowance", "permit", "permit2":
		return true
	default:
		return false
	}
}

func hasWalletSimulationAllowlist(workspace Workspace, kind string, chain string, address string, operation string) bool {
	chain = normalizeToken(chain)
	address = strings.ToLower(strings.TrimSpace(address))
	operation = strings.ToLower(strings.TrimSpace(operation))
	for _, entry := range workspace.Allowlists {
		if entry.Status != "active" || entry.Kind != kind {
			continue
		}
		if chain != "" && entry.Chain != "" && entry.Chain != chain {
			continue
		}
		if address != "" && entry.Address != "" && strings.ToLower(strings.TrimSpace(entry.Address)) != address {
			continue
		}
		if len(entry.OperationKinds) > 0 && !contains(entry.OperationKinds, operation) && !contains(entry.OperationKinds, ActionContractCall) && !contains(entry.OperationKinds, ActionTransfer) {
			continue
		}
		return true
	}
	return false
}

func containsAll(values []string, required []string) bool {
	for _, item := range required {
		if !contains(values, item) {
			return false
		}
	}
	return true
}

func normalizePaymentProviderExecutionPlanRequest(request PaymentProviderExecutionPlanRequest) PaymentProviderExecutionPlanRequest {
	request.Provider = normalizeProvider(request.Provider)
	request.OperationType = strings.ToLower(strings.TrimSpace(request.OperationType))
	request.MerchantCategory = strings.ToLower(strings.TrimSpace(request.MerchantCategory))
	request.Country = strings.ToUpper(strings.TrimSpace(request.Country))
	request.Amount = strings.TrimSpace(request.Amount)
	request.Currency = normalizeAsset(request.Currency)
	request.Recurrence = normalizeRecurrence(request.Recurrence)
	request.Counterparty = bounded(request.Counterparty, 160)
	return request
}

func findPaymentServiceDescriptor(provider string) (PaymentServiceDescriptor, bool) {
	provider = normalizeProvider(provider)
	for _, item := range PaymentServiceRegistry() {
		if item.Provider == provider {
			return item, true
		}
	}
	return PaymentServiceDescriptor{}, false
}

func paymentGate(key string, label string, status string, evidence string) PaymentProviderExecutionGate {
	return PaymentProviderExecutionGate{Key: key, Label: label, Status: status, Evidence: bounded(evidence, 300)}
}

func readyOrBlocked(ready bool) string {
	if ready {
		return "ready"
	}
	return "blocked"
}

func financialOperationMatchesPnL(operation FinancialOperationRecord, row ProviderPnLAttributionRecord) bool {
	if operation.Provider != "" && row.Provider == operation.Provider {
		if operation.RelatedActionID != "" && row.ExecutionID == operation.RelatedActionID {
			return true
		}
		if operation.StrategyApplicationID != "" && row.StrategyApplicationID == operation.StrategyApplicationID {
			return true
		}
		if operation.Asset != "" && (row.BaseAsset == operation.Asset || row.QuoteAsset == operation.Asset || row.FeeAsset == operation.Asset) {
			return true
		}
	}
	return false
}
