package cryptoops

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

const (
	// SymbolMetadataDefaultTTLSeconds is the default time-to-live for manually supplied exchange metadata.
	SymbolMetadataDefaultTTLSeconds = 86400
	// DryRunSimulatorDefaultSlippageBps is the conservative default synthetic slippage used by paper simulations.
	DryRunSimulatorDefaultSlippageBps = 25
)

// SymbolMetadataRecord stores non-secret exchange metadata that can be reviewed, expired, and reused by the scheduler.
type SymbolMetadataRecord struct {
	// ID is the stable local metadata identifier.
	ID string `json:"id"`
	// CreatedAt records when this metadata row was first stored.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt records when this metadata row was last normalized.
	UpdatedAt time.Time `json:"updated_at"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset for the symbol.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the normalized quote asset for the symbol.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// PriceDecimals is the maximum number of decimal places accepted for limit prices.
	PriceDecimals int `json:"price_decimals,omitempty"`
	// QuantityDecimals is the maximum number of decimal places accepted for base quantities.
	QuantityDecimals int `json:"quantity_decimals,omitempty"`
	// MinQuantity is the minimum provider-accepted base quantity.
	MinQuantity string `json:"min_quantity,omitempty"`
	// MinNotional is the minimum provider-accepted quote notional.
	MinNotional string `json:"min_notional,omitempty"`
	// MakerFeeBps is the maker fee estimate in basis points.
	MakerFeeBps int `json:"maker_fee_bps,omitempty"`
	// TakerFeeBps is the taker fee estimate in basis points.
	TakerFeeBps int `json:"taker_fee_bps,omitempty"`
	// FeeAsset is the fee asset used by the local attribution model when known.
	FeeAsset string `json:"fee_asset,omitempty"`
	// EndpointMode is sandbox, production, or empty when the row applies to both endpoint families.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// MaxRequestsPerMinute is the scheduler budget for this provider and endpoint mode.
	MaxRequestsPerMinute int `json:"max_requests_per_minute,omitempty"`
	// P95LatencyMs is the measured or operator-supplied p95 latency assumption.
	P95LatencyMs int `json:"p95_latency_ms,omitempty"`
	// MarkPrice is an operator-supplied quote-price used only for local notional simulation and safety checks.
	MarkPrice string `json:"mark_price,omitempty"`
	// Source identifies manual entry, fixture import, sandbox probe, or another non-secret metadata source.
	Source string `json:"source,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// ExpiresAt records when this row should stop enriching auto-trading requests.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// Notes stores bounded non-secret operator context.
	Notes string `json:"notes,omitempty"`
}

// ProviderLedgerReconciliationRequest filters a local reconciliation report built from stored provider lifecycle events.
type ProviderLedgerReconciliationRequest struct {
	// ExchangeAccountID restricts the report to one local exchange account when supplied.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider restricts the report to one normalized exchange provider when supplied.
	Provider string `json:"provider,omitempty"`
	// QuoteAsset is the quote asset used for cash-delta attribution when symbol metadata does not provide one.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Actor identifies the UI, CLI, or test harness requesting the report.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded non-secret reconciliation rationale.
	Note string `json:"note,omitempty"`
}

// ProviderLedgerReconciliationLine stores one local fill delta derived from a latest provider lifecycle snapshot.
type ProviderLedgerReconciliationLine struct {
	// ExecutionID identifies the live execution whose latest lifecycle snapshot was used.
	ExecutionID string `json:"execution_id"`
	// ReconciliationID identifies the latest reconciliation event for the execution.
	ReconciliationID string `json:"reconciliation_id"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider"`
	// ExchangeAccountID identifies the local exchange account used for the live execution.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol,omitempty"`
	// Side is buy or sell.
	Side string `json:"side,omitempty"`
	// State is the normalized provider lifecycle state used for the line.
	State string `json:"state,omitempty"`
	// BaseAsset is the inferred or metadata-supplied base asset.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the inferred or metadata-supplied quote asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// FilledAmount is the provider-reported filled base quantity.
	FilledAmount string `json:"filled_amount,omitempty"`
	// AveragePrice is the provider-reported average execution price.
	AveragePrice string `json:"average_price,omitempty"`
	// FeeAmount is the provider-reported aggregate fee amount when available.
	FeeAmount string `json:"fee_amount,omitempty"`
	// PositionDelta is the signed base-asset position delta.
	PositionDelta string `json:"position_delta,omitempty"`
	// QuoteCashDelta is the signed quote-asset cash delta after the available fee amount.
	QuoteCashDelta string `json:"quote_cash_delta,omitempty"`
	// Findings lists line-level parsing or attribution findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderLedgerReconciliationReport summarizes local provider lifecycle fills without calling exchange APIs.
type ProviderLedgerReconciliationReport struct {
	// GeneratedAt records when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized provider filter when one was supplied.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID is the exchange-account filter when one was supplied.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// QuoteAsset is the fallback quote asset used for attribution.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// FilledExecutions counts lifecycle rows that produced parseable filled or partially filled deltas.
	FilledExecutions int `json:"filled_executions"`
	// TotalQuoteCashDelta sums parseable quote-asset cash deltas across report lines.
	TotalQuoteCashDelta string `json:"total_quote_cash_delta"`
	// Lines lists local fill deltas derived from latest reconciliation snapshots.
	Lines []ProviderLedgerReconciliationLine `json:"lines"`
	// Findings lists report-level reconciliation findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation documents that this report uses stored lifecycle snapshots rather than live provider balance pulls.
	Explanation string `json:"explanation"`
}

// AutoTradingDryRunSimulationRequest configures a deterministic simulation over a stored auto-trading run.
type AutoTradingDryRunSimulationRequest struct {
	// RunID identifies the stored auto-trading run to simulate. Empty selects the newest stored run.
	RunID string `json:"run_id,omitempty"`
	// SlippageBps applies synthetic adverse slippage to every decision with a known notional.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// LatencyMs records the synthetic latency assumption surfaced in the report.
	LatencyMs int `json:"latency_ms,omitempty"`
	// Actor identifies the UI, CLI, or test harness requesting the simulation.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded non-secret simulation rationale.
	Note string `json:"note,omitempty"`
}

// AutoTradingDryRunDecisionResult stores one synthetic fill line derived from an auto-trading decision.
type AutoTradingDryRunDecisionResult struct {
	// DecisionID links the simulation row to the scheduler decision.
	DecisionID string `json:"decision_id"`
	// ActionKind is buy, sell, swap, cancel, status, or another scheduler action family.
	ActionKind string `json:"action_kind"`
	// Symbol is the provider-visible symbol from the decision.
	Symbol string `json:"symbol,omitempty"`
	// QuoteAsset is the quote asset used for notional, fee, and slippage attribution.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the base quantity from the decision.
	Amount string `json:"amount,omitempty"`
	// NotionalEstimate is the quote-notional estimate from the decision.
	NotionalEstimate string `json:"notional_estimate,omitempty"`
	// FeeEstimate is the fee estimate from the decision.
	FeeEstimate string `json:"fee_estimate,omitempty"`
	// SyntheticSlippage is the adverse quote slippage estimated for this simulated fill.
	SyntheticSlippage string `json:"synthetic_slippage,omitempty"`
	// SimulatedCashDelta is the quote-asset cash delta after notional, fee, and slippage.
	SimulatedCashDelta string `json:"simulated_cash_delta,omitempty"`
	// Status is simulated, skipped, or unsupported.
	Status string `json:"status"`
	// Findings lists row-level simulation findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// AutoTradingDryRunSimulationReport summarizes a deterministic dry-run simulation for a stored scheduler run.
type AutoTradingDryRunSimulationReport struct {
	// GeneratedAt records when the report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// RunID identifies the auto-trading run being simulated.
	RunID string `json:"run_id,omitempty"`
	// StrategyApplicationID identifies the strategy application used by the run.
	StrategyApplicationID string `json:"strategy_application_id,omitempty"`
	// Mode is the original run mode.
	Mode string `json:"mode,omitempty"`
	// SlippageBps is the synthetic adverse slippage assumption.
	SlippageBps int `json:"slippage_bps"`
	// LatencyMs is the synthetic latency assumption.
	LatencyMs int `json:"latency_ms,omitempty"`
	// TotalNotional sums all parseable decision notional estimates.
	TotalNotional string `json:"total_notional"`
	// TotalFees sums all parseable decision fee estimates.
	TotalFees string `json:"total_fees"`
	// TotalSyntheticSlippage sums all synthetic adverse slippage values.
	TotalSyntheticSlippage string `json:"total_synthetic_slippage"`
	// Decisions contains one simulated row per scheduler decision.
	Decisions []AutoTradingDryRunDecisionResult `json:"decisions"`
	// Findings lists run-level simulation findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the non-execution boundary of the report.
	Explanation string `json:"explanation"`
}

// ExchangeConformanceReport summarizes offline provider readiness without sending exchange traffic.
type ExchangeConformanceReport struct {
	// GeneratedAt records when the report was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Providers lists per-provider offline conformance rows.
	Providers []ExchangeConformanceProviderReport `json:"providers"`
	// Summary contains aggregate conformance counters.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level conformance findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ExchangeConformanceProviderReport stores one provider's offline direct-client and metadata readiness status.
type ExchangeConformanceProviderReport struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// DirectLiveClient reports whether an in-process request builder exists for order submission.
	DirectLiveClient bool `json:"direct_live_client"`
	// LifecycleClient reports whether status/cancel lifecycle requests are implemented.
	LifecycleClient bool `json:"lifecycle_client"`
	// SandboxSupported reports whether this build has a supported sandbox endpoint for the provider.
	SandboxSupported bool `json:"sandbox_supported"`
	// MetadataRows counts active non-expired symbol metadata rows for this provider.
	MetadataRows int `json:"metadata_rows"`
	// Accounts counts locally registered exchange accounts for this provider.
	Accounts int `json:"accounts"`
	// Findings lists provider-specific missing controls.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// AuditCorrelationReport exposes no-secret joins between strategy runs, order intents, live executions, and reconciliations.
type AuditCorrelationReport struct {
	// GeneratedAt records when the correlation report was produced.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists correlation chains discovered in the current workspace.
	Rows []AuditCorrelationRow `json:"rows"`
	// Summary contains compact counts used by the WebUI.
	Summary map[string]int `json:"summary"`
}

// AuditCorrelationRow stores one no-secret audit chain from strategy application through lifecycle reconciliation.
type AuditCorrelationRow struct {
	// StrategyApplicationID identifies the strategy application, when known.
	StrategyApplicationID string `json:"strategy_application_id,omitempty"`
	// AutoTradingRunID identifies the scheduler run that produced the decision, when known.
	AutoTradingRunID string `json:"auto_trading_run_id,omitempty"`
	// DecisionID identifies the scheduler decision, when known.
	DecisionID string `json:"decision_id,omitempty"`
	// ExchangeOrderIntentID identifies the prepared manual intent, when known.
	ExchangeOrderIntentID string `json:"exchange_order_intent_id,omitempty"`
	// LiveExecutionID identifies the direct-live execution, when known.
	LiveExecutionID string `json:"live_execution_id,omitempty"`
	// ReconciliationID identifies the latest lifecycle reconciliation event, when known.
	ReconciliationID string `json:"reconciliation_id,omitempty"`
	// Provider is the normalized provider for this chain.
	Provider string `json:"provider,omitempty"`
	// Symbol is the provider-visible market symbol for this chain.
	Symbol string `json:"symbol,omitempty"`
	// Status stores the most relevant terminal or current status.
	Status string `json:"status,omitempty"`
}

// UpsertSymbolMetadata creates or updates one operator-supplied exchange metadata row.
func (s *Store) UpsertSymbolMetadata(record SymbolMetadataRecord) (SymbolMetadataRecord, error) {
	if s == nil {
		return SymbolMetadataRecord{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	record = normalizeSymbolMetadata(record, now)
	if err := validateSymbolMetadata(record); err != nil {
		return SymbolMetadataRecord{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SymbolMetadataRecord{}, err
	}
	workspace.ensure()
	for index := range workspace.SymbolMetadata {
		if workspace.SymbolMetadata[index].ID != record.ID {
			continue
		}
		record.CreatedAt = workspace.SymbolMetadata[index].CreatedAt
		workspace.SymbolMetadata[index] = record
		workspace.UpdatedAt = now
		return record, s.saveLocked(workspace)
	}
	workspace.SymbolMetadata = append([]SymbolMetadataRecord{record}, workspace.SymbolMetadata...)
	if len(workspace.SymbolMetadata) > s.maxActions {
		workspace.SymbolMetadata = workspace.SymbolMetadata[:s.maxActions]
	}
	workspace.UpdatedAt = now
	return record, s.saveLocked(workspace)
}

// DeleteSymbolMetadata removes one exchange metadata row by local identifier.
func (s *Store) DeleteSymbolMetadata(id string) (bool, error) {
	if s == nil {
		return false, errors.New("crypto store is disabled")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("symbol metadata id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	filtered := workspace.SymbolMetadata[:0]
	deleted := false
	for _, record := range workspace.SymbolMetadata {
		if record.ID == id {
			deleted = true
			continue
		}
		filtered = append(filtered, record)
	}
	workspace.SymbolMetadata = filtered
	workspace.UpdatedAt = time.Now().UTC()
	return deleted, s.saveLocked(workspace)
}

// ActiveSymbolMetadata returns active, non-expired metadata rows in deterministic provider/symbol order.
func ActiveSymbolMetadata(rows []SymbolMetadataRecord, now time.Time) []SymbolMetadataRecord {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	active := make([]SymbolMetadataRecord, 0, len(rows))
	for _, row := range rows {
		row = normalizeSymbolMetadata(row, row.UpdatedAt)
		if row.Status != "active" {
			continue
		}
		if !row.ExpiresAt.IsZero() && !row.ExpiresAt.After(now) {
			continue
		}
		active = append(active, row)
	}
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].Provider != active[j].Provider {
			return active[i].Provider < active[j].Provider
		}
		return active[i].Symbol < active[j].Symbol
	})
	return active
}

// BuildExchangeConformanceReport builds an offline direct-client and metadata coverage report.
func BuildExchangeConformanceReport(workspace Workspace, now time.Time) ExchangeConformanceReport {
	workspace.ensure()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	metadataByProvider := map[string]int{}
	for _, row := range ActiveSymbolMetadata(workspace.SymbolMetadata, now) {
		metadataByProvider[row.Provider]++
	}
	accountsByProvider := map[string]int{}
	for _, account := range workspace.ExchangeAccounts {
		accountsByProvider[account.Provider]++
	}
	providers := make([]ExchangeConformanceProviderReport, 0, len(ConnectorsManifest()))
	summary := map[string]int{"providers": 0, "direct_live": 0, "lifecycle": 0, "sandbox": 0, "metadata": 0}
	for _, connector := range ConnectorsManifest() {
		provider := normalizeProvider(connector.Provider)
		row := ExchangeConformanceProviderReport{Provider: provider, DirectLiveClient: liveProviderImplemented(provider), LifecycleClient: liveProviderReconciliationImplemented(provider, LiveExchangeReconciliationActionStatus), SandboxSupported: liveProviderSandboxSupported(provider), MetadataRows: metadataByProvider[provider], Accounts: accountsByProvider[provider]}
		if !row.DirectLiveClient {
			row.Findings = append(row.Findings, PolicyFinding{Severity: "warning", Code: "direct_live_client_missing", Message: "No in-process direct order request builder is registered for this provider."})
		}
		if row.MetadataRows == 0 {
			row.Findings = append(row.Findings, PolicyFinding{Severity: "info", Code: "symbol_metadata_missing", Message: "No active symbol metadata rows are available for precision, fee, rate-limit, or mark-price enrichment."})
		}
		providers = append(providers, row)
		summary["providers"]++
		if row.DirectLiveClient {
			summary["direct_live"]++
		}
		if row.LifecycleClient {
			summary["lifecycle"]++
		}
		if row.SandboxSupported {
			summary["sandbox"]++
		}
		if row.MetadataRows > 0 {
			summary["metadata"]++
		}
	}
	return ExchangeConformanceReport{GeneratedAt: now, Providers: providers, Summary: summary, Findings: []PolicyFinding{{Severity: "info", Code: "offline_conformance_only", Message: "This report uses registered request builders and local metadata only; it does not send sandbox or production exchange traffic."}}}
}

// BuildAuditCorrelationReport reconstructs no-secret execution chains from ledgers already present in the workspace.
func BuildAuditCorrelationReport(workspace Workspace, now time.Time) AuditCorrelationReport {
	workspace.ensure()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	latestReconByExecution := map[string]LiveExchangeOrderReconciliationRecord{}
	for _, record := range workspace.LiveExchangeOrderReconciliations {
		if record.ExecutionID == "" {
			continue
		}
		if _, exists := latestReconByExecution[record.ExecutionID]; !exists {
			latestReconByExecution[record.ExecutionID] = record
		}
	}
	rows := make([]AuditCorrelationRow, 0)
	for _, run := range workspace.AutoTradingRuns {
		for _, decision := range run.Decisions {
			row := AuditCorrelationRow{StrategyApplicationID: run.StrategyApplicationID, AutoTradingRunID: run.ID, DecisionID: decision.ID, ExchangeOrderIntentID: decision.ExchangeOrderIntentID, LiveExecutionID: decision.LiveExecutionID, Provider: decision.Provider, Symbol: decision.Symbol, Status: decision.Status}
			if recon, ok := latestReconByExecution[decision.LiveExecutionID]; ok {
				row.ReconciliationID = recon.ID
				if recon.StatusSnapshot.State != "" {
					row.Status = recon.StatusSnapshot.State
				}
			}
			rows = append(rows, row)
		}
	}
	for _, execution := range workspace.LiveExchangeOrderExecutions {
		if executionAlreadyCorrelated(rows, execution.ID) {
			continue
		}
		row := AuditCorrelationRow{ExchangeOrderIntentID: execution.ExchangeOrderIntentID, LiveExecutionID: execution.ID, Provider: execution.Provider, Symbol: execution.Symbol, Status: execution.Status}
		if recon, ok := latestReconByExecution[execution.ID]; ok {
			row.ReconciliationID = recon.ID
			if recon.StatusSnapshot.State != "" {
				row.Status = recon.StatusSnapshot.State
			}
		}
		rows = append(rows, row)
	}
	return AuditCorrelationReport{GeneratedAt: now, Rows: rows, Summary: map[string]int{"rows": len(rows), "auto_trading_runs": len(workspace.AutoTradingRuns), "live_executions": len(workspace.LiveExchangeOrderExecutions), "reconciliations": len(workspace.LiveExchangeOrderReconciliations)}}
}

// SimulateAutoTradingRun builds a deterministic non-executing paper simulation for one stored auto-trading run.
func (s *Store) SimulateAutoTradingRun(request AutoTradingDryRunSimulationRequest) (AutoTradingDryRunSimulationReport, error) {
	if s == nil {
		return AutoTradingDryRunSimulationReport{}, errors.New("crypto store is disabled")
	}
	request.RunID = strings.TrimSpace(request.RunID)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	if request.SlippageBps <= 0 {
		request.SlippageBps = DryRunSimulatorDefaultSlippageBps
	}
	if request.SlippageBps > 10000 {
		request.SlippageBps = 10000
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return AutoTradingDryRunSimulationReport{}, err
	}
	run, ok := selectAutoTradingRunForSimulation(workspace.AutoTradingRuns, request.RunID)
	if !ok {
		return AutoTradingDryRunSimulationReport{}, errors.New("auto-trading run not found")
	}
	return buildAutoTradingDryRunSimulation(run, request, time.Now().UTC()), nil
}

func normalizeSymbolMetadata(record SymbolMetadataRecord, now time.Time) SymbolMetadataRecord {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	record.Provider = normalizeProvider(record.Provider)
	record.Symbol = strings.ToUpper(bounded(strings.TrimSpace(record.Symbol), 60))
	record.BaseAsset = normalizeAsset(record.BaseAsset)
	record.QuoteAsset = normalizeAsset(record.QuoteAsset)
	record.MinQuantity = bounded(strings.TrimSpace(record.MinQuantity), 80)
	record.MinNotional = bounded(strings.TrimSpace(record.MinNotional), 80)
	record.FeeAsset = normalizeAsset(record.FeeAsset)
	record.EndpointMode = strings.ToLower(bounded(strings.TrimSpace(record.EndpointMode), 20))
	if record.EndpointMode == "test" || record.EndpointMode == "testnet" {
		record.EndpointMode = LiveExchangeEndpointSandbox
	}
	if record.EndpointMode != "" && record.EndpointMode != LiveExchangeEndpointSandbox && record.EndpointMode != LiveExchangeEndpointProduction {
		record.EndpointMode = ""
	}
	record.MarkPrice = bounded(strings.TrimSpace(record.MarkPrice), 80)
	record.Source = bounded(strings.TrimSpace(record.Source), 120)
	record.Status = normalizeStatus(record.Status)
	record.Notes = bounded(strings.TrimSpace(record.Notes), 500)
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}
	record.UpdatedAt = now
	if record.ExpiresAt.IsZero() {
		record.ExpiresAt = now.Add(time.Duration(SymbolMetadataDefaultTTLSeconds) * time.Second)
	}
	if record.ID == "" {
		record.ID = stableID("symbol_metadata", record.Provider, record.Symbol, record.EndpointMode, record.Source)
	}
	return record
}

func validateSymbolMetadata(record SymbolMetadataRecord) error {
	if record.Provider == "" || !providerSupported(record.Provider) {
		return errors.New("supported provider is required for symbol metadata")
	}
	if record.Symbol == "" {
		return errors.New("symbol is required for symbol metadata")
	}
	for _, decimal := range []string{record.MinQuantity, record.MinNotional, record.MarkPrice} {
		if decimal != "" {
			if _, ok := parseDecimalAmount(decimal); !ok {
				return fmt.Errorf("symbol metadata decimal value %q is invalid", decimal)
			}
		}
	}
	return nil
}

func enrichAutoTradingRequestFromSymbolMetadata(request AutoTradingKernelRequest, rows []SymbolMetadataRecord, provider string, now time.Time) AutoTradingKernelRequest {
	provider = normalizeProvider(provider)
	if request.MarkPrices == nil {
		request.MarkPrices = map[string]string{}
	}
	for _, row := range ActiveSymbolMetadata(rows, now) {
		if provider != "" && row.Provider != provider {
			continue
		}
		if _, ok := matchingPrecisionFilter(request.PrecisionFilters, row.Provider, row.Symbol); !ok {
			request.PrecisionFilters = append(request.PrecisionFilters, ExchangePrecisionFilter{Provider: row.Provider, Symbol: row.Symbol, BaseAsset: row.BaseAsset, QuoteAsset: row.QuoteAsset, PriceDecimals: row.PriceDecimals, QuantityDecimals: row.QuantityDecimals, MinQuantity: row.MinQuantity, MinNotional: row.MinNotional, Status: row.Status})
		}
		feeModel := matchingFeeModel(request.FeeModels, row.Provider, row.Symbol)
		if feeModel.Status != "active" && (row.MakerFeeBps > 0 || row.TakerFeeBps > 0) {
			request.FeeModels = append(request.FeeModels, ExchangeFeeModel{Provider: row.Provider, Symbol: row.Symbol, MakerFeeBps: row.MakerFeeBps, TakerFeeBps: row.TakerFeeBps, FeeAsset: row.FeeAsset, Status: row.Status})
		}
		if _, ok := matchingRateLimitModel(request.LatencyRateLimits, row.Provider, firstNonEmpty(row.EndpointMode, request.EndpointMode)); !ok && row.MaxRequestsPerMinute > 0 {
			request.LatencyRateLimits = append(request.LatencyRateLimits, LatencyRateLimitModel{Provider: row.Provider, EndpointMode: row.EndpointMode, MaxRequestsPerMinute: row.MaxRequestsPerMinute, P95LatencyMs: row.P95LatencyMs, Status: row.Status})
		}
		if row.MarkPrice != "" {
			if _, exists := request.MarkPrices[row.Symbol]; !exists {
				request.MarkPrices[row.Symbol] = row.MarkPrice
			}
			if row.BaseAsset != "" {
				if _, exists := request.MarkPrices[row.BaseAsset]; !exists {
					request.MarkPrices[row.BaseAsset] = row.MarkPrice
				}
			}
		}
	}
	return request
}

func selectAutoTradingRunForSimulation(runs []AutoTradingRunRecord, runID string) (AutoTradingRunRecord, bool) {
	if len(runs) == 0 {
		return AutoTradingRunRecord{}, false
	}
	if runID == "" {
		return runs[0], true
	}
	for _, run := range runs {
		if run.ID == runID {
			return run, true
		}
	}
	return AutoTradingRunRecord{}, false
}

func buildAutoTradingDryRunSimulation(run AutoTradingRunRecord, request AutoTradingDryRunSimulationRequest, now time.Time) AutoTradingDryRunSimulationReport {
	totalNotional := big.NewRat(0, 1)
	totalFees := big.NewRat(0, 1)
	totalSlippage := big.NewRat(0, 1)
	rows := make([]AutoTradingDryRunDecisionResult, 0, len(run.Decisions))
	for _, decision := range run.Decisions {
		row := AutoTradingDryRunDecisionResult{DecisionID: decision.ID, ActionKind: decision.ActionKind, Symbol: decision.Symbol, QuoteAsset: decision.QuoteAsset, Amount: decision.Amount, NotionalEstimate: decision.NotionalEstimate, FeeEstimate: decision.FeeEstimate, Status: "simulated"}
		notional, ok := parseDecimalAmount(decision.NotionalEstimate)
		if !ok {
			row.Status = "skipped"
			row.Findings = append(row.Findings, PolicyFinding{Severity: "warning", Code: "notional_missing", Message: "Decision lacks a parseable notional estimate and was excluded from numeric simulation."})
			rows = append(rows, row)
			continue
		}
		fee := big.NewRat(0, 1)
		if parsedFee, ok := parseDecimalAmount(decision.FeeEstimate); ok {
			fee = parsedFee
		}
		slippage := new(big.Rat).Quo(new(big.Rat).Mul(notional, big.NewRat(int64(request.SlippageBps), 1)), big.NewRat(10000, 1))
		cashDelta := new(big.Rat).Add(notional, fee)
		cashDelta.Add(cashDelta, slippage)
		if decision.ActionKind == ActionSell {
			cashDelta.Neg(cashDelta)
		}
		row.SyntheticSlippage = slippage.FloatString(10)
		row.SimulatedCashDelta = cashDelta.FloatString(10)
		totalNotional.Add(totalNotional, notional)
		totalFees.Add(totalFees, fee)
		totalSlippage.Add(totalSlippage, slippage)
		rows = append(rows, row)
	}
	return AutoTradingDryRunSimulationReport{GeneratedAt: now, RunID: run.ID, StrategyApplicationID: run.StrategyApplicationID, Mode: run.Mode, SlippageBps: request.SlippageBps, LatencyMs: request.LatencyMs, TotalNotional: totalNotional.FloatString(10), TotalFees: totalFees.FloatString(10), TotalSyntheticSlippage: totalSlippage.FloatString(10), Decisions: rows, Explanation: "This deterministic simulation uses stored scheduler decisions and synthetic fills only. It never signs, submits, cancels, replaces, or broadcasts orders."}
}

func executionAlreadyCorrelated(rows []AuditCorrelationRow, executionID string) bool {
	if executionID == "" {
		return false
	}
	for _, row := range rows {
		if row.LiveExecutionID == executionID {
			return true
		}
	}
	return false
}

// BuildProviderLedgerReconciliationReport derives fill deltas from stored lifecycle snapshots without sending provider traffic.
func BuildProviderLedgerReconciliationReport(workspace Workspace, request ProviderLedgerReconciliationRequest, now time.Time) ProviderLedgerReconciliationReport {
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Provider = normalizeProvider(request.Provider)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	if request.QuoteAsset == "" {
		request.QuoteAsset = "USDT"
	}
	latest := latestReconciliationByExecution(workspace.LiveExchangeOrderReconciliations)
	executions := append([]LiveExchangeOrderExecutionRecord{}, workspace.LiveExchangeOrderExecutions...)
	sort.SliceStable(executions, func(i int, j int) bool { return executions[i].CreatedAt.Before(executions[j].CreatedAt) })
	lines := make([]ProviderLedgerReconciliationLine, 0, len(executions))
	findings := make([]PolicyFinding, 0, 4)
	totalQuoteDelta := big.NewRat(0, 1)
	filled := 0
	for _, execution := range executions {
		if request.ExchangeAccountID != "" && execution.ExchangeAccountID != request.ExchangeAccountID {
			continue
		}
		provider := normalizeProvider(execution.Provider)
		if request.Provider != "" && provider != request.Provider {
			continue
		}
		reconciliation, ok := latest[execution.ID]
		if !ok {
			continue
		}
		state := strings.ToLower(strings.TrimSpace(reconciliation.StatusSnapshot.State))
		if state != "filled" && state != "partially_filled" {
			continue
		}
		line := providerLedgerLineFromExecution(execution, reconciliation, workspace.SymbolMetadata, request.QuoteAsset, now)
		if len(line.Findings) == 0 {
			filled++
			if delta, ok := parseSignedDecimal(line.QuoteCashDelta); ok {
				totalQuoteDelta.Add(totalQuoteDelta, delta)
			}
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		findings = append(findings, PolicyFinding{Severity: "info", Code: "no_filled_provider_lifecycle_rows", Message: "No stored filled or partially filled provider lifecycle snapshots matched the selected filters."})
	}
	return ProviderLedgerReconciliationReport{GeneratedAt: now, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, QuoteAsset: request.QuoteAsset, FilledExecutions: filled, TotalQuoteCashDelta: totalQuoteDelta.FloatString(10), Lines: lines, Findings: findings, Explanation: "This report reconciles local fill deltas from stored provider lifecycle snapshots. It does not pull fresh balances or fills from exchanges and must not be treated as a complete exchange account balance snapshot."}
}

// latestReconciliationByExecution returns the newest stored reconciliation row for every execution id.
func latestReconciliationByExecution(records []LiveExchangeOrderReconciliationRecord) map[string]LiveExchangeOrderReconciliationRecord {
	latest := make(map[string]LiveExchangeOrderReconciliationRecord, len(records))
	for _, record := range records {
		if record.ExecutionID == "" {
			continue
		}
		current, ok := latest[record.ExecutionID]
		if !ok || record.CreatedAt.After(current.CreatedAt) || record.UpdatedAt.After(current.UpdatedAt) {
			latest[record.ExecutionID] = record
		}
	}
	return latest
}

func providerLedgerLineFromExecution(execution LiveExchangeOrderExecutionRecord, reconciliation LiveExchangeOrderReconciliationRecord, metadata []SymbolMetadataRecord, fallbackQuote string, now time.Time) ProviderLedgerReconciliationLine {
	base, quote := baseQuoteForProviderSymbol(metadata, execution.Provider, execution.Symbol, fallbackQuote, now)
	filled, okFilled := parseDecimalAmount(reconciliation.StatusSnapshot.FilledAmount)
	price, okPrice := parseDecimalAmount(reconciliation.StatusSnapshot.AveragePrice)
	fee, okFee := parseSignedDecimal(reconciliation.StatusSnapshot.FeeAmount)
	if !okFee {
		fee = big.NewRat(0, 1)
	}
	line := ProviderLedgerReconciliationLine{ExecutionID: execution.ID, ReconciliationID: reconciliation.ID, Provider: normalizeProvider(execution.Provider), ExchangeAccountID: execution.ExchangeAccountID, Symbol: execution.Symbol, Side: strings.ToLower(strings.TrimSpace(execution.Side)), State: strings.ToLower(strings.TrimSpace(reconciliation.StatusSnapshot.State)), BaseAsset: base, QuoteAsset: quote, FilledAmount: reconciliation.StatusSnapshot.FilledAmount, AveragePrice: reconciliation.StatusSnapshot.AveragePrice, FeeAmount: reconciliation.StatusSnapshot.FeeAmount}
	if !okFilled || !okPrice {
		line.Findings = append(line.Findings, PolicyFinding{Severity: "warning", Code: "fill_amount_or_price_unparseable", Message: "The lifecycle snapshot does not contain parseable filled_amount and average_price values."})
		return line
	}
	notional := new(big.Rat).Mul(filled, price)
	positionDelta := new(big.Rat).Set(filled)
	quoteDelta := new(big.Rat).Neg(new(big.Rat).Add(notional, fee))
	if line.Side == "sell" {
		positionDelta.Neg(positionDelta)
		quoteDelta = new(big.Rat).Sub(notional, fee)
	}
	line.PositionDelta = positionDelta.FloatString(10)
	line.QuoteCashDelta = quoteDelta.FloatString(10)
	if quote == "" {
		line.Findings = append(line.Findings, PolicyFinding{Severity: "warning", Code: "quote_asset_inferred_from_fallback", Message: "The quote asset was not present in metadata and the report used the fallback quote asset."})
	}
	return line
}

func baseQuoteForProviderSymbol(metadata []SymbolMetadataRecord, provider string, symbol string, fallbackQuote string, now time.Time) (string, string) {
	provider = normalizeProvider(provider)
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	for _, record := range ActiveSymbolMetadata(metadata, now) {
		if record.Provider == provider && record.Symbol == symbol && record.BaseAsset != "" && record.QuoteAsset != "" {
			return record.BaseAsset, record.QuoteAsset
		}
	}
	quote := normalizeAsset(fallbackQuote)
	base := normalizeAsset(strings.TrimSuffix(strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(symbol, "/", ""), "_", ""), "-", ""), quote))
	if base == symbol {
		base = ""
	}
	return base, quote
}

func parseSignedDecimal(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, ",_") {
		return nil, false
	}
	rat, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, false
	}
	return rat, true
}
