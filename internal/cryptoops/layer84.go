package cryptoops

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

const (
	// AutoTradingModePaper records scheduler decisions without creating provider-facing order intents.
	AutoTradingModePaper = "paper"
	// AutoTradingModeManual prepares exchange order intents that still require explicit live execution.
	AutoTradingModeManual = "manual"
	// AutoTradingModeLive may call the direct-live execution path after all safety gates pass.
	AutoTradingModeLive = "live"
)

const (
	// AutoTradingRunStatusPlanned means the run produced only local decisions and did not contact a provider.
	AutoTradingRunStatusPlanned = "planned"
	// AutoTradingRunStatusRunning means the run was accepted and provider-facing work may have been attempted.
	AutoTradingRunStatusRunning = "running"
	// AutoTradingRunStatusBlocked means local safety policy blocked the run before scheduling orders.
	AutoTradingRunStatusBlocked = "blocked"
	// AutoTradingRunStatusHalted means a kill switch stopped the run because local state was unsafe.
	AutoTradingRunStatusHalted = "halted"
	// AutoTradingRunStatusCompleted means all eligible decisions reached their requested local/live boundary.
	AutoTradingRunStatusCompleted = "completed"
)

const (
	// AutoTradingDecisionStatusPaper records a simulated paper decision.
	AutoTradingDecisionStatusPaper = "paper_recorded"
	// AutoTradingDecisionStatusIntentPrepared records a manually reviewable exchange order intent.
	AutoTradingDecisionStatusIntentPrepared = "intent_prepared"
	// AutoTradingDecisionStatusLiveSubmitted records a direct-live provider submission accepted by the provider envelope.
	AutoTradingDecisionStatusLiveSubmitted = "live_submitted"
	// AutoTradingDecisionStatusBlocked records a rule-level safety block.
	AutoTradingDecisionStatusBlocked = "blocked"
	// AutoTradingDecisionStatusSkipped records a non-exchange rule that the auto-trading kernel intentionally skipped.
	AutoTradingDecisionStatusSkipped = "skipped"
)

const (
	// AutoTradingLiveEnv enables the autonomous live-trading scheduler in addition to the direct-live order kill switches.
	AutoTradingLiveEnv = "MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE"
	// AutoTradingLiveAcceptance is the exact value required before the auto-trading scheduler can submit live orders.
	AutoTradingLiveAcceptance = "I_ACCEPT_AUTOTRADING_LOOP_RISK"
)

// PortfolioBalance stores a no-secret local balance snapshot used by the auto-trading safety kernel.
type PortfolioBalance struct {
	// Asset is the normalized asset symbol.
	Asset string `json:"asset"`
	// Free is the available balance decimal string.
	Free string `json:"free"`
	// Locked is the locked or pending balance decimal string.
	Locked string `json:"locked,omitempty"`
	// Total is the total balance decimal string when available.
	Total string `json:"total,omitempty"`
	// Source identifies the importer, provider reconciliation pass, or manual snapshot source.
	Source string `json:"source,omitempty"`
	// UpdatedAt is the UTC time when this balance was measured or imported.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// PortfolioPosition stores a no-secret position snapshot and PnL attribution basis for one asset.
type PortfolioPosition struct {
	// Asset is the normalized base asset.
	Asset string `json:"asset"`
	// QuoteAsset is the normalized quote or reporting asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Quantity is the current local position quantity.
	Quantity string `json:"quantity"`
	// AverageCost is the local cost basis per unit when available.
	AverageCost string `json:"average_cost,omitempty"`
	// MarkPrice is the mark price used for unrealized PnL.
	MarkPrice string `json:"mark_price,omitempty"`
	// RealizedPNL is the locally attributed realized PnL.
	RealizedPNL string `json:"realized_pnl,omitempty"`
	// UnrealizedPNL is the locally attributed unrealized PnL.
	UnrealizedPNL string `json:"unrealized_pnl,omitempty"`
	// FeePaid is the locally attributed fee total for this asset.
	FeePaid string `json:"fee_paid,omitempty"`
	// UpdatedAt is the UTC time when the position was last recalculated.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// PortfolioState stores local account-level portfolio state used by the auto-trading state machine.
type PortfolioState struct {
	// ID is the stable local portfolio snapshot identifier.
	ID string `json:"id"`
	// CreatedAt records when this snapshot was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt records when this snapshot was last normalized.
	UpdatedAt time.Time `json:"updated_at"`
	// ExchangeAccountID identifies the local exchange account represented by this state.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// QuoteAsset is the reporting quote asset used by equity and PnL fields.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// EquityBaseline is the local equity baseline used for drawdown checks.
	EquityBaseline string `json:"equity_baseline,omitempty"`
	// EquityMark is the latest local marked equity value.
	EquityMark string `json:"equity_mark,omitempty"`
	// DrawdownBps is the computed drawdown from baseline to mark in basis points.
	DrawdownBps int `json:"drawdown_bps,omitempty"`
	// Balances lists no-secret local balances.
	Balances []PortfolioBalance `json:"balances,omitempty"`
	// Positions lists no-secret local positions and PnL attribution fields.
	Positions []PortfolioPosition `json:"positions,omitempty"`
	// Findings lists reconciliation and state-quality findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ExchangePrecisionFilter stores provider-local precision and minimum order constraints.
type ExchangePrecisionFilter struct {
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the normalized quote asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// PriceDecimals is the maximum number of decimal places permitted for a limit price.
	PriceDecimals int `json:"price_decimals,omitempty"`
	// QuantityDecimals is the maximum number of decimal places permitted for base quantity.
	QuantityDecimals int `json:"quantity_decimals,omitempty"`
	// MinQuantity is the minimum accepted base quantity.
	MinQuantity string `json:"min_quantity,omitempty"`
	// MinNotional is the minimum accepted quote notional.
	MinNotional string `json:"min_notional,omitempty"`
	// Status is active, disabled, or needs_review.
	Status string `json:"status,omitempty"`
}

// ExchangeFeeModel stores a no-secret fee model for PnL attribution and pre-trade risk checks.
type ExchangeFeeModel struct {
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol,omitempty"`
	// MakerFeeBps is the maker fee estimate in basis points.
	MakerFeeBps int `json:"maker_fee_bps,omitempty"`
	// TakerFeeBps is the taker fee estimate in basis points.
	TakerFeeBps int `json:"taker_fee_bps,omitempty"`
	// FeeAsset is the asset used for fee attribution when known.
	FeeAsset string `json:"fee_asset,omitempty"`
	// Status is active, disabled, or needs_review.
	Status string `json:"status,omitempty"`
}

// LatencyRateLimitModel stores local latency and request-budget assumptions for one provider/mode.
type LatencyRateLimitModel struct {
	// Provider is the normalized exchange provider.
	Provider string `json:"provider"`
	// EndpointMode is sandbox or production.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// MaxRequestsPerMinute is the local scheduler cap before provider submission is blocked.
	MaxRequestsPerMinute int `json:"max_requests_per_minute,omitempty"`
	// P95LatencyMs is the operator-supplied or measured p95 latency budget.
	P95LatencyMs int `json:"p95_latency_ms,omitempty"`
	// Status is active, disabled, or needs_review.
	Status string `json:"status,omitempty"`
}

// AutoTradingKernelRequest describes one bounded state-machine pass for a strategy application.
type AutoTradingKernelRequest struct {
	// StrategyApplicationID identifies the applied strategy to schedule.
	StrategyApplicationID string `json:"strategy_application_id"`
	// ExchangeAccountID identifies the exchange account to use for exchange-backed rules.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Mode is paper, manual, or live.
	Mode string `json:"mode"`
	// EndpointMode selects sandbox or production for live submissions.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// IdempotencyKey identifies one scheduler pass window and prevents duplicate manual or live child orders.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// RunCooldownSeconds blocks repeated runs with the same idempotency key after a completed reservation.
	RunCooldownSeconds int `json:"run_cooldown_seconds,omitempty"`
	// ReservationTimeoutSeconds releases stale running reservations that were left by a crashed scheduler pass.
	ReservationTimeoutSeconds int `json:"reservation_timeout_seconds,omitempty"`
	// AllowConcurrent bypasses run-level reservation for deliberately parallel experiments.
	AllowConcurrent bool `json:"allow_concurrent,omitempty"`
	// QuoteAsset is the reporting quote asset for portfolio state and generated order symbols.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// OrderType is market or limit for generated exchange order intents.
	OrderType string `json:"order_type,omitempty"`
	// TimeInForce is an optional provider-neutral TIF hint.
	TimeInForce string `json:"time_in_force,omitempty"`
	// MaxDrawdownBps is the hard drawdown stop threshold in basis points.
	MaxDrawdownBps int `json:"max_drawdown_bps,omitempty"`
	// MaxOrderNotional caps each generated order notional in quote units.
	MaxOrderNotional string `json:"max_order_notional,omitempty"`
	// MaxRunNotional caps the sum of generated order notionals in quote units for one scheduler pass.
	MaxRunNotional string `json:"max_run_notional,omitempty"`
	// MaxPortfolioAgeSeconds blocks non-paper runs when balance or position snapshots are stale.
	MaxPortfolioAgeSeconds int `json:"max_portfolio_age_seconds,omitempty"`
	// RequireLiveReadinessModels converts missing live precision, fee, and rate-limit models into blockers.
	RequireLiveReadinessModels bool `json:"require_live_readiness_models,omitempty"`
	// MaxOpenOrders caps locally open submitted orders before scheduling is blocked.
	MaxOpenOrders int `json:"max_open_orders,omitempty"`
	// StaleOrderMaxAgeSeconds caps submitted open-order age before the stale-order policy blocks new scheduling.
	StaleOrderMaxAgeSeconds int `json:"stale_order_max_age_seconds,omitempty"`
	// HardStopOnReconciliationMismatch blocks scheduling when submitted orders lack reconciliation evidence.
	HardStopOnReconciliationMismatch bool `json:"hard_stop_on_reconciliation_mismatch"`
	// CancelStaleOrders requests stale-order cancellation decisions instead of only reporting warnings.
	CancelStaleOrders bool `json:"cancel_stale_orders"`
	// ExecuteLive permits the scheduler to call the direct-live execution path in live mode.
	ExecuteLive bool `json:"execute_live"`
	// SubmitLive controls whether live-mode direct-live requests should submit or only preview.
	SubmitLive bool `json:"submit_live"`
	// DryRun returns a report without persisting a run or child decisions.
	DryRun bool `json:"dry_run"`
	// PortfolioState provides the latest local balance, equity, and position snapshot.
	PortfolioState PortfolioState `json:"portfolio_state,omitempty"`
	// PrecisionFilters contains symbol-level precision and min-notional constraints.
	PrecisionFilters []ExchangePrecisionFilter `json:"precision_filters,omitempty"`
	// FeeModels contains no-secret fee assumptions for PnL attribution.
	FeeModels []ExchangeFeeModel `json:"fee_models,omitempty"`
	// LatencyRateLimits contains provider request-budget assumptions.
	LatencyRateLimits []LatencyRateLimitModel `json:"latency_rate_limits,omitempty"`
	// MarkPrices maps asset or symbol identifiers to quote-price strings.
	MarkPrices map[string]string `json:"mark_prices,omitempty"`
	// GrantedScopes lists local scopes granted to this scheduler pass.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records acceptance of strategy, exchange, and automation-loop terms.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-paper or live work.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Actor identifies the UI, CLI, or automation surface that requested the run.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
}

// AutoTradingDecision records one state-machine decision derived from an applied strategy rule.
type AutoTradingDecision struct {
	// ID is the stable local decision identifier.
	ID string `json:"id"`
	// RuleID identifies the strategy rule or generated control rule.
	RuleID string `json:"rule_id,omitempty"`
	// ActionKind is buy, sell, swap, cancel, or status.
	ActionKind string `json:"action_kind"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the selected exchange account.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Symbol is the provider-visible symbol.
	Symbol string `json:"symbol,omitempty"`
	// QuoteAsset is the normalized quote asset used for notional, fee, and balance reservation checks.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Side is buy or sell for order decisions.
	Side string `json:"side,omitempty"`
	// OrderType is market or limit for order decisions.
	OrderType string `json:"order_type,omitempty"`
	// Amount is the generated base quantity.
	Amount string `json:"amount,omitempty"`
	// LimitPrice is the generated limit price when present.
	LimitPrice string `json:"limit_price,omitempty"`
	// NotionalEstimate is the local quote-notional estimate used by risk checks.
	NotionalEstimate string `json:"notional_estimate,omitempty"`
	// FeeEstimate is the local fee estimate used by PnL attribution.
	FeeEstimate string `json:"fee_estimate,omitempty"`
	// Status is paper_recorded, intent_prepared, live_submitted, blocked, or skipped.
	Status string `json:"status"`
	// ExchangeOrderIntentID links a manually reviewable intent when one was created.
	ExchangeOrderIntentID string `json:"exchange_order_intent_id,omitempty"`
	// LiveExecutionID links a direct-live execution record when one was submitted.
	LiveExecutionID string `json:"live_execution_id,omitempty"`
	// Findings lists decision-level blockers, warnings, and information items.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// AutoTradingRunRecord stores the no-secret result of one auto-trading scheduler pass.
type AutoTradingRunRecord struct {
	// ID is the stable local run identifier.
	ID string `json:"id"`
	// CreatedAt records when this run was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt records when this run was last updated.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is planned, running, blocked, halted, or completed.
	Status string `json:"status"`
	// Mode is paper, manual, or live.
	Mode string `json:"mode"`
	// StrategyApplicationID identifies the applied strategy used by the run.
	StrategyApplicationID string `json:"strategy_application_id"`
	// ExchangeAccountID identifies the selected exchange account.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider is the normalized provider selected for exchange-backed rules.
	Provider string `json:"provider,omitempty"`
	// IdempotencyKey records the user-supplied or derived scheduler idempotency key.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// ReservationKey records the deterministic run-level reservation key used for duplicate suppression.
	ReservationKey string `json:"reservation_key,omitempty"`
	// PortfolioState stores the normalized portfolio state used by this run.
	PortfolioState PortfolioState `json:"portfolio_state"`
	// Decisions lists generated decisions and their local/live outcomes.
	Decisions []AutoTradingDecision `json:"decisions"`
	// Findings lists run-level blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Actor identifies the UI, CLI, or automation surface that requested the run.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
	// PayloadDigestSHA256 identifies the normalized no-secret run payload.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
}

// AutoTradingKernelResult returns the state-machine report for one auto-trading scheduler pass.
type AutoTradingKernelResult struct {
	// GeneratedAt records when the result was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether run-level safety gates passed.
	Allowed bool `json:"allowed"`
	// Status is planned, running, blocked, halted, or completed.
	Status string `json:"status"`
	// Mode is paper, manual, or live.
	Mode string `json:"mode"`
	// IdempotencyKey records the normalized scheduler idempotency key used by this result.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// ReservationKey records the deterministic reservation key when reservation governance was active.
	ReservationKey string `json:"reservation_key,omitempty"`
	// Run stores the persisted run when available.
	Run *AutoTradingRunRecord `json:"run,omitempty"`
	// PortfolioState stores the normalized portfolio snapshot used by the run.
	PortfolioState PortfolioState `json:"portfolio_state"`
	// Decisions lists generated scheduler decisions.
	Decisions []AutoTradingDecision `json:"decisions"`
	// Findings lists run-level blockers, warnings, and information items.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists mandatory controls for the auto-trading loop.
	Checklist []string `json:"checklist"`
}

// AutoTradingRuns returns the current no-secret auto-trading run ledger.
func (s *Store) AutoTradingRuns() ([]AutoTradingRunRecord, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	return append([]AutoTradingRunRecord{}, workspace.AutoTradingRuns...), nil
}

// RunAutoTradingKernel performs one bounded auto-trading state-machine pass for an applied strategy.
func (s *Store) RunAutoTradingKernel(ctx context.Context, request AutoTradingKernelRequest, client *http.Client) (AutoTradingKernelResult, error) {
	if s == nil {
		return AutoTradingKernelResult{}, errors.New("crypto store is disabled")
	}
	request = normalizeAutoTradingKernelRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return AutoTradingKernelResult{}, err
	}
	application, ok := findStrategyApplication(workspace.StrategyApplications, request.StrategyApplicationID)
	if !ok {
		return AutoTradingKernelResult{}, fmt.Errorf("strategy application %q not found", request.StrategyApplicationID)
	}
	account, accountOK := chooseAutoTradingExchangeAccount(workspace, request.ExchangeAccountID, application)
	provider := ""
	if accountOK {
		provider = account.Provider
		if request.ExchangeAccountID == "" {
			request.ExchangeAccountID = account.ID
		}
	}
	now := time.Now().UTC()
	request = applyAutoTradingIdempotencyDefaults(request, now)
	request = enrichAutoTradingRequestFromSymbolMetadata(request, workspace.SymbolMetadata, provider, now)
	portfolio := normalizePortfolioState(request.PortfolioState, request.ExchangeAccountID, provider, request.QuoteAsset, now)
	portfolio = enrichPortfolioFromLocalLedgers(portfolio, workspace, request, now)
	reservation, reservationFindings, reserved, err := s.reserveAutoTradingRun(request, portfolio, now)
	if err != nil {
		return AutoTradingKernelResult{}, err
	}
	if !reserved {
		return autoTradingBlockedByReservationResult(request, portfolio, reservation, reservationFindings), nil
	}
	findings := append([]PolicyFinding{}, reservationFindings...)
	findings = append(findings, evaluateAutoTradingRunGates(workspace, application, accountOK, request, portfolio, now)...)
	decisions := buildAutoTradingDecisions(workspace, application, account, accountOK, request, portfolio, now)
	findings = append(findings, evaluateAutoTradingDecisionSetGates(workspace, decisions, request, portfolio, now)...)
	findings = dedupePolicyFindings(findings)
	if hasBlocker(findings) {
		for index := range decisions {
			if decisions[index].Status == "" {
				decisions[index].Status = AutoTradingDecisionStatusBlocked
			}
		}
		return s.finishAutoTradingRun(request, portfolio, decisions, findings, AutoTradingRunStatusBlocked, false, reservation)
	}
	if portfolioHasHardStop(portfolio) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "portfolio_hard_stop", Message: "Portfolio reconciliation or drawdown state requires a hard stop before scheduling new orders."})
		return s.finishAutoTradingRun(request, portfolio, markDecisionsBlocked(decisions, "portfolio_hard_stop"), findings, AutoTradingRunStatusHalted, false, reservation)
	}
	for index := range decisions {
		decision := &decisions[index]
		if hasBlocker(decision.Findings) || decision.Status == AutoTradingDecisionStatusSkipped {
			if hasBlocker(decision.Findings) {
				decision.Status = AutoTradingDecisionStatusBlocked
			}
			continue
		}
		switch request.Mode {
		case AutoTradingModePaper:
			decision.Status = AutoTradingDecisionStatusPaper
		case AutoTradingModeManual:
			intentID, intentErr := s.prepareAutoTradingOrderIntent(*decision, request)
			if intentErr != nil {
				decision.Status = AutoTradingDecisionStatusBlocked
				decision.Findings = append(decision.Findings, PolicyFinding{Severity: "blocker", Code: "order_intent_prepare_failed", Message: intentErr.Error()})
				continue
			}
			decision.Status = AutoTradingDecisionStatusIntentPrepared
			decision.ExchangeOrderIntentID = intentID
		case AutoTradingModeLive:
			if !request.ExecuteLive {
				decision.Status = AutoTradingDecisionStatusIntentPrepared
				decision.Findings = append(decision.Findings, PolicyFinding{Severity: "info", Code: "live_execution_preview_only", Message: "Live mode did not execute because execute_live=false; use this as a dry scheduler preview."})
				continue
			}
			execID, execErr := s.submitAutoTradingLiveDecision(ctx, *decision, request, client)
			if execErr != nil {
				decision.Status = AutoTradingDecisionStatusBlocked
				decision.Findings = append(decision.Findings, PolicyFinding{Severity: "blocker", Code: "live_execution_failed", Message: execErr.Error()})
				continue
			}
			decision.Status = AutoTradingDecisionStatusLiveSubmitted
			decision.LiveExecutionID = execID
		}
	}
	status := AutoTradingRunStatusCompleted
	if request.Mode == AutoTradingModePaper || request.DryRun {
		status = AutoTradingRunStatusPlanned
	}
	allowed := !autoTradingDecisionsHaveBlockers(decisions)
	if !allowed {
		status = AutoTradingRunStatusBlocked
	}
	return s.finishAutoTradingRun(request, portfolio, decisions, findings, status, allowed, reservation)
}

func (s *Store) finishAutoTradingRun(request AutoTradingKernelRequest, portfolio PortfolioState, decisions []AutoTradingDecision, findings []PolicyFinding, status string, allowed bool, reservation *AutoTradingRunRecord) (AutoTradingKernelResult, error) {
	reservationKey := autoTradingReservationKey(request)
	result := AutoTradingKernelResult{GeneratedAt: time.Now().UTC(), Allowed: allowed, Status: status, Mode: request.Mode, IdempotencyKey: request.IdempotencyKey, ReservationKey: reservationKey, PortfolioState: portfolio, Decisions: decisions, Findings: findings, Checklist: autoTradingChecklist()}
	runID := stableID("auto_trading_run", request.StrategyApplicationID, request.ExchangeAccountID, request.Mode, request.IdempotencyKey, autoTradingDecisionDigest(decisions))
	createdAt := result.GeneratedAt
	if reservation != nil {
		runID = reservation.ID
		createdAt = reservation.CreatedAt
	}
	run := AutoTradingRunRecord{ID: runID, CreatedAt: createdAt, UpdatedAt: result.GeneratedAt, Status: status, Mode: request.Mode, StrategyApplicationID: request.StrategyApplicationID, ExchangeAccountID: request.ExchangeAccountID, Provider: portfolio.Provider, IdempotencyKey: request.IdempotencyKey, ReservationKey: reservationKey, PortfolioState: portfolio, Decisions: decisions, Findings: findings, Actor: request.Actor, Note: request.Note}
	run.PayloadDigestSHA256 = digestStrings("auto_trading_run", request.StrategyApplicationID, request.ExchangeAccountID, request.Mode, request.IdempotencyKey, autoTradingDecisionDigest(decisions), autoTradingFindingsDigest(findings))
	if request.DryRun {
		result.Run = &run
		return result, nil
	}
	if err := s.persistAutoTradingRun(run); err != nil {
		return result, err
	}
	result.Run = &run
	return result, nil
}

func (s *Store) persistAutoTradingRun(run AutoTradingRunRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.AutoTradingRuns = appendOrReplaceAutoTradingRun(workspace.AutoTradingRuns, run, s.maxActions)
	if run.PortfolioState.ID != "" {
		workspace.PortfolioStates = appendOrReplacePortfolioState(workspace.PortfolioStates, run.PortfolioState, s.maxActions)
	}
	workspace.UpdatedAt = time.Now().UTC()
	return s.saveLocked(workspace)
}

func (s *Store) prepareAutoTradingOrderIntent(decision AutoTradingDecision, request AutoTradingKernelRequest) (string, error) {
	intent := ExchangeOrderIntentRequest{ExchangeAccountID: decision.ExchangeAccountID, Provider: decision.Provider, ActionKind: decision.ActionKind, Symbol: decision.Symbol, BaseAsset: baseAssetFromSymbol(decision.Symbol, decision, request), QuoteAsset: quoteAssetFromDecision(decision, request), Amount: decision.Amount, OrderType: decision.OrderType, Side: decision.Side, LimitPrice: decision.LimitPrice, TimeInForce: request.TimeInForce, ClientOrderID: stableID("autotrade_client", request.StrategyApplicationID, decision.ID), MaxSlippageBps: 50, GrantedScopes: []string{"exchange.trade", "risk.manage"}, TermsAccepted: true, Confirmed: true, ConfirmationPhrase: ConfirmationPhrase, Actor: request.Actor, Note: "Autotrade manual intent."}
	_, record, err := s.PlanExchangeOrderIntent(intent)
	if err != nil {
		return "", err
	}
	if record == nil {
		return "", errors.New("order intent preview did not persist a record")
	}
	return record.ID, nil
}

func (s *Store) submitAutoTradingLiveDecision(ctx context.Context, decision AutoTradingDecision, request AutoTradingKernelRequest, client *http.Client) (string, error) {
	if os.Getenv(AutoTradingLiveEnv) != AutoTradingLiveAcceptance {
		return "", fmt.Errorf("live auto-trading requires %s=%s", AutoTradingLiveEnv, AutoTradingLiveAcceptance)
	}
	liveRequest := LiveExchangeOrderExecutionRequest{ExchangeAccountID: decision.ExchangeAccountID, Provider: decision.Provider, EndpointMode: request.EndpointMode, ActionKind: decision.ActionKind, Symbol: decision.Symbol, BaseAsset: baseAssetFromSymbol(decision.Symbol, decision, request), QuoteAsset: quoteAssetFromDecision(decision, request), Amount: decision.Amount, OrderType: decision.OrderType, Side: decision.Side, LimitPrice: decision.LimitPrice, ClientOrderID: stableID("autotrade_live", request.StrategyApplicationID, decision.ID), GrantedScopes: []string{"exchange.trade", "risk.manage", "strategy.autotrade"}, TermsAccepted: request.TermsAccepted, Confirmed: request.Confirmed, ConfirmationPhrase: request.ConfirmationPhrase, DryRun: !request.SubmitLive, Submit: request.SubmitLive, Actor: request.Actor, Note: "Autotrade live decision."}
	result, err := s.ExecuteLiveExchangeOrder(ctx, liveRequest, client)
	if err != nil {
		return "", err
	}
	if result.Record == nil {
		return "", errors.New("live execution did not produce a record")
	}
	return result.Record.ID, nil
}

func normalizeAutoTradingKernelRequest(request AutoTradingKernelRequest) AutoTradingKernelRequest {
	request.StrategyApplicationID = strings.TrimSpace(request.StrategyApplicationID)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Mode = strings.ToLower(strings.TrimSpace(request.Mode))
	if request.Mode == "" {
		request.Mode = AutoTradingModePaper
	}
	if request.Mode == "manual_approval" {
		request.Mode = AutoTradingModeManual
	}
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" {
		request.EndpointMode = LiveExchangeEndpointSandbox
	}
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	if request.QuoteAsset == "" {
		request.QuoteAsset = "USDT"
	}
	request.OrderType = strings.ToLower(strings.TrimSpace(request.OrderType))
	if request.OrderType == "" {
		request.OrderType = "market"
	}
	request.TimeInForce = strings.ToLower(bounded(strings.TrimSpace(request.TimeInForce), 24))
	if request.MaxDrawdownBps <= 0 {
		request.MaxDrawdownBps = 500
	}
	if request.MaxDrawdownBps > 10000 {
		request.MaxDrawdownBps = 10000
	}
	if request.MaxOpenOrders <= 0 {
		request.MaxOpenOrders = 5
	}
	if request.StaleOrderMaxAgeSeconds <= 0 {
		request.StaleOrderMaxAgeSeconds = 3600
	}
	request.MaxOrderNotional = bounded(strings.TrimSpace(request.MaxOrderNotional), 80)
	request.MaxRunNotional = bounded(strings.TrimSpace(request.MaxRunNotional), 80)
	if request.MaxPortfolioAgeSeconds <= 0 {
		request.MaxPortfolioAgeSeconds = AutoTradingDefaultMaxPortfolioAgeSeconds
	}
	if request.MaxPortfolioAgeSeconds > 86400 {
		request.MaxPortfolioAgeSeconds = 86400
	}
	request.IdempotencyKey = normalizeAutoTradingIdempotencyKey(request.IdempotencyKey)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	for index := range request.PrecisionFilters {
		request.PrecisionFilters[index] = normalizeExchangePrecisionFilter(request.PrecisionFilters[index])
	}
	for index := range request.FeeModels {
		request.FeeModels[index] = normalizeExchangeFeeModel(request.FeeModels[index])
	}
	for index := range request.LatencyRateLimits {
		request.LatencyRateLimits[index] = normalizeLatencyRateLimitModel(request.LatencyRateLimits[index])
	}
	return request
}

// normalizePortfolioState trims portfolio fields without manufacturing balance or position freshness evidence.
func normalizePortfolioState(state PortfolioState, exchangeAccountID string, provider string, quoteAsset string, now time.Time) PortfolioState {
	state.ExchangeAccountID = strings.TrimSpace(firstNonEmpty(state.ExchangeAccountID, exchangeAccountID))
	state.Provider = normalizeProvider(firstNonEmpty(state.Provider, provider))
	state.QuoteAsset = normalizeAsset(firstNonEmpty(state.QuoteAsset, quoteAsset))
	state.EquityBaseline = bounded(strings.TrimSpace(state.EquityBaseline), 80)
	state.EquityMark = bounded(strings.TrimSpace(state.EquityMark), 80)
	for index := range state.Balances {
		state.Balances[index].Asset = normalizeAsset(state.Balances[index].Asset)
		state.Balances[index].Free = bounded(strings.TrimSpace(state.Balances[index].Free), 80)
		state.Balances[index].Locked = bounded(strings.TrimSpace(state.Balances[index].Locked), 80)
		state.Balances[index].Total = bounded(strings.TrimSpace(state.Balances[index].Total), 80)
		state.Balances[index].Source = bounded(strings.TrimSpace(state.Balances[index].Source), 120)
	}
	for index := range state.Positions {
		state.Positions[index].Asset = normalizeAsset(state.Positions[index].Asset)
		state.Positions[index].QuoteAsset = normalizeAsset(state.Positions[index].QuoteAsset)
		state.Positions[index].Quantity = bounded(strings.TrimSpace(state.Positions[index].Quantity), 80)
		state.Positions[index].AverageCost = bounded(strings.TrimSpace(state.Positions[index].AverageCost), 80)
		state.Positions[index].MarkPrice = bounded(strings.TrimSpace(state.Positions[index].MarkPrice), 80)
		state.Positions[index].RealizedPNL = bounded(strings.TrimSpace(state.Positions[index].RealizedPNL), 80)
		state.Positions[index].UnrealizedPNL = bounded(strings.TrimSpace(state.Positions[index].UnrealizedPNL), 80)
		state.Positions[index].FeePaid = bounded(strings.TrimSpace(state.Positions[index].FeePaid), 80)
	}
	state.DrawdownBps = computeDrawdownBps(state.EquityBaseline, state.EquityMark)
	if state.ID == "" {
		state.ID = stableID("portfolio_state", state.ExchangeAccountID, state.Provider, state.QuoteAsset, state.EquityBaseline, state.EquityMark)
	}
	if state.CreatedAt.IsZero() {
		state.CreatedAt = now
	}
	state.UpdatedAt = now
	return state
}

func normalizeExchangePrecisionFilter(filter ExchangePrecisionFilter) ExchangePrecisionFilter {
	filter.Provider = normalizeProvider(filter.Provider)
	filter.Symbol = strings.ToUpper(bounded(strings.TrimSpace(filter.Symbol), 40))
	filter.BaseAsset = normalizeAsset(filter.BaseAsset)
	filter.QuoteAsset = normalizeAsset(filter.QuoteAsset)
	filter.MinQuantity = bounded(strings.TrimSpace(filter.MinQuantity), 80)
	filter.MinNotional = bounded(strings.TrimSpace(filter.MinNotional), 80)
	filter.Status = normalizeStatus(filter.Status)
	return filter
}

func normalizeExchangeFeeModel(model ExchangeFeeModel) ExchangeFeeModel {
	model.Provider = normalizeProvider(model.Provider)
	model.Symbol = strings.ToUpper(bounded(strings.TrimSpace(model.Symbol), 40))
	model.FeeAsset = normalizeAsset(model.FeeAsset)
	model.Status = normalizeStatus(model.Status)
	return model
}

func normalizeLatencyRateLimitModel(model LatencyRateLimitModel) LatencyRateLimitModel {
	model.Provider = normalizeProvider(model.Provider)
	model.EndpointMode = strings.ToLower(strings.TrimSpace(model.EndpointMode))
	model.Status = normalizeStatus(model.Status)
	return model
}

func evaluateAutoTradingRunGates(workspace Workspace, application StrategyApplicationRecord, accountOK bool, request AutoTradingKernelRequest, portfolio PortfolioState, now time.Time) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 12)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.StrategyApplicationID == "" {
		add("blocker", "strategy_application_required", "A strategy_application_id is required before the auto-trading kernel can run.")
	}
	if !contains([]string{AutoTradingModePaper, AutoTradingModeManual, AutoTradingModeLive}, request.Mode) {
		add("blocker", "auto_trading_mode_invalid", "Auto-trading mode must be paper, manual, or live.")
	}
	if !accountOK && strategyPreviewNeedsExchange(application.Preview) {
		add("blocker", "exchange_account_required", "Exchange-backed auto-trading rules require an active exchange account with accepted terms.")
	}
	if application.Status == "disabled" || application.Status == "rejected" {
		add("blocker", "strategy_application_not_active", "Disabled or rejected strategy applications cannot be scheduled.")
	}
	if request.Mode != AutoTradingModePaper || request.ExecuteLive {
		for _, scope := range []string{"strategy.autotrade", "risk.manage"} {
			if !contains(request.GrantedScopes, scope) {
				add("blocker", "scope_missing", "Missing required auto-trading scope: "+scope)
			}
		}
		if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
			add("blocker", "confirmation_required", "Non-paper or live auto-trading requires terms_accepted=true, confirmed=true, and confirmation_phrase=APPLY.")
		}
	}
	if request.Mode == AutoTradingModeLive && request.ExecuteLive && os.Getenv(AutoTradingLiveEnv) != AutoTradingLiveAcceptance {
		add("blocker", "auto_trading_live_kill_switch_disabled", "Live auto-trading requires "+AutoTradingLiveEnv+"="+AutoTradingLiveAcceptance+" in addition to the direct-live kill switches.")
	}
	if request.MaxOrderNotional != "" {
		if _, ok := parseDecimalAmount(request.MaxOrderNotional); !ok {
			add("blocker", "max_order_notional_invalid", "max_order_notional must be a positive decimal string.")
		}
	}
	if request.MaxRunNotional != "" {
		if _, ok := parseDecimalAmount(request.MaxRunNotional); !ok {
			add("blocker", "max_run_notional_invalid", "max_run_notional must be a positive decimal string.")
		}
	}
	if portfolio.DrawdownBps > request.MaxDrawdownBps {
		add("blocker", "max_drawdown_exceeded", fmt.Sprintf("Portfolio drawdown %d bps exceeds configured limit %d bps.", portfolio.DrawdownBps, request.MaxDrawdownBps))
	}
	openOrders := countOpenSubmittedOrders(workspace, request.ExchangeAccountID, now, request.StaleOrderMaxAgeSeconds)
	if strategyPreviewNeedsExchange(application.Preview) && openOrders.open >= request.MaxOpenOrders {
		add("blocker", "max_open_orders_exceeded", fmt.Sprintf("Open submitted orders %d reached configured cap %d before this scheduler pass could add more orders.", openOrders.open, request.MaxOpenOrders))
	}
	if request.HardStopOnReconciliationMismatch && openOrders.unreconciled > 0 {
		add("blocker", "reconciliation_mismatch", fmt.Sprintf("%d submitted live orders lack status/fill reconciliation evidence.", openOrders.unreconciled))
	}
	if openOrders.stale > 0 {
		severity := "warning"
		if request.CancelStaleOrders {
			severity = "blocker"
		}
		add(severity, "stale_open_orders", fmt.Sprintf("%d submitted orders are older than the stale-order threshold.", openOrders.stale))
	}
	if request.Mode == AutoTradingModeLive && request.ExecuteLive && len(request.LatencyRateLimits) > 0 && rateLimitExceeded(workspace, request, portfolio.Provider) {
		add("blocker", "rate_limit_budget_exhausted", "Local live-execution ledger indicates the configured per-minute request budget is exhausted for the selected provider and endpoint mode.")
	}
	return dedupePolicyFindings(findings)
}

func buildAutoTradingDecisions(workspace Workspace, application StrategyApplicationRecord, account ExchangeAccount, accountOK bool, request AutoTradingKernelRequest, portfolio PortfolioState, now time.Time) []AutoTradingDecision {
	planned := application.Preview.PlannedActions
	decisions := make([]AutoTradingDecision, 0, len(planned)+2)
	for index, action := range planned {
		decision := autoTradingDecisionFromAction(action, index, account, accountOK, request, now)
		decision.Findings = append(decision.Findings, evaluateAutoTradingDecision(workspace, decision, request, portfolio)...)
		if decision.ActionKind != ActionBuy && decision.ActionKind != ActionSell && decision.ActionKind != ActionSwap {
			decision.Status = AutoTradingDecisionStatusSkipped
			decision.Findings = append(decision.Findings, PolicyFinding{Severity: "info", Code: "non_exchange_rule_skipped", Message: "The auto-trading kernel schedules only exchange buy/sell/swap rules; wallet, staking, and contract rules remain manual."})
		}
		decisions = append(decisions, decision)
	}
	if len(decisions) == 0 {
		decisions = append(decisions, AutoTradingDecision{ID: stableID("auto_decision", application.ID, "empty"), Status: AutoTradingDecisionStatusSkipped, Findings: []PolicyFinding{{Severity: "warning", Code: "no_planned_actions", Message: "The selected strategy application contains no planned exchange actions."}}})
	}
	return decisions
}

func autoTradingDecisionFromAction(action ActionRequest, index int, account ExchangeAccount, accountOK bool, request AutoTradingKernelRequest, now time.Time) AutoTradingDecision {
	provider := request.PortfolioState.Provider
	exchangeID := request.ExchangeAccountID
	if accountOK {
		provider = account.Provider
		exchangeID = account.ID
	}
	asset := normalizeAsset(action.Asset)
	quote := normalizeAsset(firstNonEmpty(action.QuoteAsset, request.QuoteAsset))
	symbol := strings.ToUpper(asset + quote)
	if value := strings.TrimSpace(action.Params["symbol"]); value != "" {
		symbol = strings.ToUpper(bounded(value, 40))
	}
	amount := firstNonEmpty(action.Amount, action.Params["amount"], action.Params["quantity"], action.Params["base_amount"])
	limitPrice := firstNonEmpty(action.Params["limit_price"], request.MarkPrices[symbol], request.MarkPrices[asset])
	orderType := request.OrderType
	if orderType == "limit" && limitPrice == "" {
		orderType = "market"
	}
	side := "buy"
	if action.Kind == ActionSell {
		side = "sell"
	}
	decision := AutoTradingDecision{ID: stableID("auto_decision", request.StrategyApplicationID, request.ExchangeAccountID, request.IdempotencyKey, fmt.Sprintf("%d", index), action.Kind, symbol, quote, amount, limitPrice), RuleID: firstNonEmpty(action.Params["rule_id"], fmt.Sprintf("planned_action_%d", index+1)), ActionKind: action.Kind, Provider: provider, ExchangeAccountID: exchangeID, Symbol: symbol, QuoteAsset: quote, Side: side, OrderType: orderType, Amount: bounded(amount, 80), LimitPrice: bounded(limitPrice, 80)}
	decision.NotionalEstimate = estimateNotional(decision.Amount, firstNonEmpty(limitPrice, request.MarkPrices[symbol], request.MarkPrices[asset]))
	decision.FeeEstimate = estimateFee(decision.NotionalEstimate, matchingFeeModel(request.FeeModels, provider, symbol))
	return decision
}

// evaluateAutoTradingDecision validates one exchange-facing scheduler decision before any manual intent or live submission is created.
func evaluateAutoTradingDecision(workspace Workspace, decision AutoTradingDecision, request AutoTradingKernelRequest, portfolio PortfolioState) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 10)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if decision.ExchangeAccountID == "" {
		add("blocker", "exchange_account_missing", "Decision cannot be scheduled without an exchange account.")
	}
	exchangeAction := isAutoTradingExchangeAction(decision.ActionKind)
	if decision.Amount == "" && exchangeAction {
		add("blocker", "amount_required", "Exchange decisions require an explicit base-asset amount; max_order_notional is a cap, not an order quantity.")
	}
	amountValid := true
	if _, ok := parseDecimalAmount(decision.Amount); !ok && exchangeAction {
		amountValid = false
		add("blocker", "amount_invalid", "Decision amount must be a positive decimal string.")
	}
	filter, hasFilter := matchingPrecisionFilter(request.PrecisionFilters, decision.Provider, decision.Symbol)
	if amountValid && decision.NotionalEstimate == "" && autoTradingRequiresNotionalEstimate(decision, request, filter, hasFilter) {
		add("blocker", "notional_estimate_required", "Manual/live exchange decisions require a mark price or limit price so notional, min-notional, quote-balance, fee, and run-cap checks cannot be bypassed.")
	}
	if request.MaxOrderNotional != "" && decision.NotionalEstimate != "" {
		if ratGreater(decision.NotionalEstimate, request.MaxOrderNotional) {
			add("blocker", "max_order_notional_exceeded", "Decision notional exceeds max_order_notional.")
		}
	}
	if hasFilter {
		findings = append(findings, evaluatePrecisionFilter(decision, filter)...)
	} else {
		add("warning", "precision_filter_missing", "No exchange precision/min-notional filter was supplied for this symbol; keep decision in paper/manual mode until configured.")
	}
	if decision.ActionKind == ActionSell && !portfolioHasAsset(portfolio, baseAssetFromSymbol(decision.Symbol, decision, request), decision.Amount) {
		add("blocker", "insufficient_local_position", "Local portfolio state does not show enough free asset quantity for this sell decision.")
	}
	_ = workspace
	return dedupePolicyFindings(findings)
}

func evaluatePrecisionFilter(decision AutoTradingDecision, filter ExchangePrecisionFilter) []PolicyFinding {
	findings := []PolicyFinding{}
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if filter.Status != "active" {
		add("warning", "precision_filter_not_active", "The supplied precision filter is not active.")
	}
	if filter.QuantityDecimals > 0 && decimalPlaces(decision.Amount) > filter.QuantityDecimals {
		add("blocker", "quantity_precision_exceeded", "Decision amount has more decimal places than the configured quantity precision.")
	}
	if decision.LimitPrice != "" && filter.PriceDecimals > 0 && decimalPlaces(decision.LimitPrice) > filter.PriceDecimals {
		add("blocker", "price_precision_exceeded", "Decision limit price has more decimal places than the configured price precision.")
	}
	if filter.MinQuantity != "" && ratLess(decision.Amount, filter.MinQuantity) {
		add("blocker", "min_quantity_not_met", "Decision amount is below the configured min_quantity.")
	}
	if filter.MinNotional != "" && decision.NotionalEstimate != "" && ratLess(decision.NotionalEstimate, filter.MinNotional) {
		add("blocker", "min_notional_not_met", "Decision notional is below the configured min_notional.")
	}
	return findings
}

func enrichPortfolioFromLocalLedgers(portfolio PortfolioState, workspace Workspace, request AutoTradingKernelRequest, now time.Time) PortfolioState {
	if request.HardStopOnReconciliationMismatch {
		open := countOpenSubmittedOrders(workspace, request.ExchangeAccountID, now, request.StaleOrderMaxAgeSeconds)
		if open.unreconciled > 0 {
			portfolio.Findings = append(portfolio.Findings, PolicyFinding{Severity: "blocker", Code: "reconciliation_mismatch", Message: "Submitted live orders lack matching reconciliation records; portfolio state is unsafe for automation."})
		}
	}
	for _, record := range workspace.LiveExchangeOrderReconciliations {
		if record.ExecutionID == "" || record.StatusSnapshot.State == "" {
			continue
		}
		if record.StatusSnapshot.State == LiveExchangeOrderStateFilled || record.StatusSnapshot.State == LiveExchangeOrderStatePartiallyFilled {
			portfolio.Findings = append(portfolio.Findings, PolicyFinding{Severity: "info", Code: "fill_reconciliation_seen", Message: "Local reconciliation ledger contains filled or partially-filled order evidence for portfolio attribution."})
			break
		}
	}
	return portfolio
}

func findStrategyApplication(applications []StrategyApplicationRecord, id string) (StrategyApplicationRecord, bool) {
	id = strings.TrimSpace(id)
	for _, application := range applications {
		if application.ID == id {
			return application, true
		}
	}
	return StrategyApplicationRecord{}, false
}

func chooseAutoTradingExchangeAccount(workspace Workspace, requested string, application StrategyApplicationRecord) (ExchangeAccount, bool) {
	if requested != "" {
		return findExchange(workspace.ExchangeAccounts, requested)
	}
	for _, planned := range application.Preview.PlannedActions {
		if planned.ExchangeAccountID != "" {
			if account, ok := findExchange(workspace.ExchangeAccounts, planned.ExchangeAccountID); ok {
				return account, true
			}
		}
	}
	for _, account := range workspace.ExchangeAccounts {
		if account.Status == "active" && account.TermsAccepted {
			return account, true
		}
	}
	return ExchangeAccount{}, false
}

func strategyPreviewNeedsExchange(preview StrategyApplicationPreview) bool {
	for _, action := range preview.PlannedActions {
		if action.Kind == ActionBuy || action.Kind == ActionSell || action.Kind == ActionSwap {
			return true
		}
	}
	return false
}

type autoTradingOpenOrderCounts struct {
	open         int
	stale        int
	unreconciled int
}

func countOpenSubmittedOrders(workspace Workspace, exchangeAccountID string, now time.Time, staleSeconds int) autoTradingOpenOrderCounts {
	states := latestLiveOrderStates(workspace.LiveExchangeOrderReconciliations)
	counts := autoTradingOpenOrderCounts{}
	for _, execution := range workspace.LiveExchangeOrderExecutions {
		if exchangeAccountID != "" && execution.ExchangeAccountID != exchangeAccountID {
			continue
		}
		if execution.Status != LiveExchangeExecutionStatusSubmitted && execution.Status != LiveExchangeExecutionStatusSubmitting {
			continue
		}
		state := states[execution.ID]
		if state == LiveExchangeOrderStateFilled || state == LiveExchangeOrderStateCanceled || state == LiveExchangeOrderStateRejected {
			continue
		}
		counts.open++
		if state == "" {
			counts.unreconciled++
		}
		if staleSeconds > 0 && now.Sub(execution.CreatedAt) > time.Duration(staleSeconds)*time.Second {
			counts.stale++
		}
	}
	return counts
}

// rateLimitExceeded checks the local live-order ledger against the selected provider request-budget model.
func rateLimitExceeded(workspace Workspace, request AutoTradingKernelRequest, provider string) bool {
	provider = normalizeProvider(firstNonEmpty(provider, request.PortfolioState.Provider))
	model, ok := matchingRateLimitModel(request.LatencyRateLimits, provider, request.EndpointMode)
	if !ok || model.MaxRequestsPerMinute <= 0 {
		return false
	}
	cutoff := time.Now().UTC().Add(-time.Minute)
	count := 0
	for _, record := range workspace.LiveExchangeOrderExecutions {
		if record.Provider != provider || record.EndpointMode != request.EndpointMode {
			continue
		}
		if request.ExchangeAccountID != "" && record.ExchangeAccountID != request.ExchangeAccountID {
			continue
		}
		if !record.CreatedAt.After(cutoff) {
			continue
		}
		if record.Status == LiveExchangeExecutionStatusSubmitting || record.Status == LiveExchangeExecutionStatusSubmitted {
			count++
		}
	}
	return count >= model.MaxRequestsPerMinute
}

func appendOrReplacePortfolioState(states []PortfolioState, state PortfolioState, maxRecords int) []PortfolioState {
	for index := range states {
		if states[index].ID == state.ID {
			state.CreatedAt = states[index].CreatedAt
			state.UpdatedAt = time.Now().UTC()
			states[index] = state
			return states
		}
	}
	states = append([]PortfolioState{state}, states...)
	if maxRecords > 0 && len(states) > maxRecords {
		states = states[:maxRecords]
	}
	return states
}

func autoTradingChecklist() []string {
	return []string{"Run-level idempotency reservation is acquired before any order intent or live order is created.", "Portfolio state is reconciled before scheduling.", "Submitted live orders have status/fill reconciliation or the run hard-stops.", "Precision, min-quantity, min-notional, fee, and request-budget models are supplied before live mode.", "Drawdown kill-switch is checked before each run.", "Live mode requires MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE and the direct-live order kill switches.", "Every live order still flows through allowlist, risk-limit, duplicate-reservation, APPLY, and provider-envelope validation."}
}

func markDecisionsBlocked(decisions []AutoTradingDecision, code string) []AutoTradingDecision {
	for index := range decisions {
		decisions[index].Status = AutoTradingDecisionStatusBlocked
		decisions[index].Findings = append(decisions[index].Findings, PolicyFinding{Severity: "blocker", Code: code, Message: "Run-level hard stop blocked this decision."})
	}
	return decisions
}

func autoTradingDecisionsHaveBlockers(decisions []AutoTradingDecision) bool {
	for _, decision := range decisions {
		if hasBlocker(decision.Findings) {
			return true
		}
	}
	return false
}

func portfolioHasHardStop(portfolio PortfolioState) bool { return hasBlocker(portfolio.Findings) }

func portfolioHasAsset(portfolio PortfolioState, asset string, amount string) bool {
	asset = normalizeAsset(asset)
	needed, ok := parseDecimalAmount(amount)
	if !ok {
		return false
	}
	for _, balance := range portfolio.Balances {
		if balance.Asset != asset {
			continue
		}
		free, ok := parseDecimalAmount(balance.Free)
		return ok && free.Cmp(needed) >= 0
	}
	for _, position := range portfolio.Positions {
		if position.Asset != asset {
			continue
		}
		quantity, ok := parseDecimalAmount(position.Quantity)
		return ok && quantity.Cmp(needed) >= 0
	}
	return false
}

func computeDrawdownBps(baseline string, mark string) int {
	base, okBase := parseDecimalAmount(baseline)
	current, okCurrent := parseDecimalAmount(mark)
	if !okBase || !okCurrent || current.Cmp(base) >= 0 {
		return 0
	}
	diff := new(big.Rat).Sub(base, current)
	diff.Mul(diff, big.NewRat(10000, 1))
	diff.Quo(diff, base)
	value, _ := diff.Float64()
	return int(value + 0.5)
}

func estimateNotional(amount string, price string) string {
	quantity, okQuantity := parseDecimalAmount(amount)
	priceRat, okPrice := parseDecimalAmount(price)
	if !okQuantity || !okPrice {
		return ""
	}
	return new(big.Rat).Mul(quantity, priceRat).FloatString(10)
}

func estimateFee(notional string, model ExchangeFeeModel) string {
	if notional == "" {
		return ""
	}
	n, ok := parseDecimalAmount(notional)
	if !ok {
		return ""
	}
	bps := model.TakerFeeBps
	if bps <= 0 {
		bps = model.MakerFeeBps
	}
	if bps <= 0 {
		return ""
	}
	return new(big.Rat).Quo(new(big.Rat).Mul(n, big.NewRat(int64(bps), 1)), big.NewRat(10000, 1)).FloatString(10)
}

// matchingPrecisionFilter selects the most specific active precision model for a provider and symbol.
func matchingPrecisionFilter(filters []ExchangePrecisionFilter, provider string, symbol string) (ExchangePrecisionFilter, bool) {
	provider = normalizeProvider(provider)
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	best := ExchangePrecisionFilter{}
	bestScore := -1
	for _, filter := range filters {
		if filter.Symbol != symbol || (filter.Provider != "" && filter.Provider != provider) {
			continue
		}
		score := 0
		if filter.Provider == provider {
			score += 2
		}
		if filter.Status == "active" {
			score += 4
		}
		if score > bestScore {
			best = filter
			bestScore = score
		}
	}
	return best, bestScore >= 0
}

// matchingFeeModel selects the most specific active fee model for a provider and symbol.
func matchingFeeModel(models []ExchangeFeeModel, provider string, symbol string) ExchangeFeeModel {
	provider = normalizeProvider(provider)
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	best := ExchangeFeeModel{}
	bestScore := -1
	for _, model := range models {
		modelProvider := normalizeProvider(model.Provider)
		modelSymbol := strings.ToUpper(strings.TrimSpace(model.Symbol))
		modelStatus := normalizeStatus(model.Status)
		if modelStatus != "active" || (modelProvider != "" && modelProvider != provider) || (modelSymbol != "" && modelSymbol != symbol) {
			continue
		}
		score := 0
		if modelProvider == provider {
			score += 4
		}
		if modelSymbol == symbol {
			score += 2
		}
		if model.TakerFeeBps > 0 || model.MakerFeeBps > 0 {
			score++
		}
		if score > bestScore {
			best = model
			best.Provider = modelProvider
			best.Symbol = modelSymbol
			best.Status = modelStatus
			bestScore = score
		}
	}
	return best
}

// matchingRateLimitModel selects the most specific active request-budget model for a provider and endpoint mode.
func matchingRateLimitModel(models []LatencyRateLimitModel, provider string, endpointMode string) (LatencyRateLimitModel, bool) {
	provider = normalizeProvider(provider)
	endpointMode = strings.ToLower(strings.TrimSpace(endpointMode))
	best := LatencyRateLimitModel{}
	bestScore := -1
	for _, model := range models {
		modelProvider := normalizeProvider(model.Provider)
		modelEndpoint := strings.ToLower(strings.TrimSpace(model.EndpointMode))
		modelStatus := normalizeStatus(model.Status)
		if modelStatus != "active" || modelProvider != provider || (modelEndpoint != "" && modelEndpoint != endpointMode) {
			continue
		}
		score := 0
		if modelEndpoint == endpointMode {
			score += 2
		}
		if model.MaxRequestsPerMinute > 0 {
			score++
		}
		if score > bestScore {
			best = model
			best.Provider = modelProvider
			best.EndpointMode = modelEndpoint
			best.Status = modelStatus
			bestScore = score
		}
	}
	return best, bestScore >= 0
}

func decimalPlaces(value string) int {
	value = strings.TrimSpace(value)
	if dot := strings.IndexByte(value, '.'); dot >= 0 {
		return len(strings.TrimRight(value[dot+1:], "0"))
	}
	return 0
}

func ratLess(left string, right string) bool {
	l, okL := parseDecimalAmount(left)
	r, okR := parseDecimalAmount(right)
	return okL && okR && l.Cmp(r) < 0
}

func ratGreater(left string, right string) bool {
	l, okL := parseDecimalAmount(left)
	r, okR := parseDecimalAmount(right)
	return okL && okR && l.Cmp(r) > 0
}

func baseAssetFromSymbol(symbol string, decision AutoTradingDecision, request AutoTradingKernelRequest) string {
	symbol = strings.ToUpper(strings.TrimSpace(firstNonEmpty(symbol, decision.Symbol)))
	quote := quoteAssetFromDecision(decision, request)
	if symbol != "" && quote != "" && strings.HasSuffix(symbol, quote) {
		base := strings.TrimSuffix(symbol, quote)
		base = strings.TrimRight(base, "_-/")
		return normalizeAsset(base)
	}
	return normalizeAsset(strings.Trim(symbol, "_-/"))
}

func autoTradingDecisionDigest(decisions []AutoTradingDecision) string {
	parts := make([]string, 0, len(decisions))
	for _, decision := range decisions {
		parts = append(parts, decision.ID+":"+decision.Status+":"+decision.ExchangeOrderIntentID+":"+decision.LiveExecutionID)
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func autoTradingFindingsDigest(findings []PolicyFinding) string {
	parts := make([]string, 0, len(findings))
	for _, finding := range findings {
		parts = append(parts, finding.Severity+":"+finding.Code+":"+finding.Message)
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}
