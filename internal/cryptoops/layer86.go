package cryptoops

import (
	"fmt"
	"math/big"
	"time"
)

const (
	// AutoTradingDefaultMaxPortfolioAgeSeconds is the default freshness limit for non-paper scheduler inputs.
	AutoTradingDefaultMaxPortfolioAgeSeconds = 900
)

// evaluateAutoTradingDecisionSetGates applies cross-decision portfolio, readiness, and exposure checks.
func evaluateAutoTradingDecisionSetGates(workspace Workspace, decisions []AutoTradingDecision, request AutoTradingKernelRequest, portfolio PortfolioState, now time.Time) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.MaxPortfolioAgeSeconds > 0 {
		findings = append(findings, evaluatePortfolioFreshnessForDecisions(portfolio, request, decisions, now)...)
	}
	totalNotional := big.NewRat(0, 1)
	quoteNeededByAsset := make(map[string]*big.Rat)
	unknownNotional := 0
	for _, decision := range decisions {
		if decision.Status == AutoTradingDecisionStatusSkipped || decision.ActionKind == "" {
			continue
		}
		if decision.NotionalEstimate == "" {
			unknownNotional++
		} else if value, ok := parseDecimalAmount(decision.NotionalEstimate); ok {
			totalNotional.Add(totalNotional, value)
			if decision.ActionKind == ActionBuy || decision.ActionKind == ActionSwap {
				quoteAsset := quoteAssetFromDecision(decision, request)
				quoteNeeded := quoteNeededByAsset[quoteAsset]
				if quoteNeeded == nil {
					quoteNeeded = big.NewRat(0, 1)
					quoteNeededByAsset[quoteAsset] = quoteNeeded
				}
				quoteNeeded.Add(quoteNeeded, value)
				if fee, ok := parseDecimalAmount(decision.FeeEstimate); ok {
					quoteNeeded.Add(quoteNeeded, fee)
				}
			}
		}
		if shouldRequireAutoTradingLiveModels(request) {
			if filter, ok := matchingPrecisionFilter(request.PrecisionFilters, decision.Provider, decision.Symbol); !ok || filter.Status != "active" {
				add("blocker", "live_precision_filter_required", "Live execution requires an active precision/min-notional filter for every scheduled symbol.")
			}
			feeModel := matchingFeeModel(request.FeeModels, decision.Provider, decision.Symbol)
			if feeModel.Status != "active" || (feeModel.MakerFeeBps <= 0 && feeModel.TakerFeeBps <= 0) {
				add("blocker", "live_fee_model_required", "Live execution requires an active maker or taker fee model for every scheduled symbol.")
			}
		}
	}
	if shouldRequireAutoTradingLiveModels(request) {
		if _, ok := matchingRateLimitModel(request.LatencyRateLimits, portfolio.Provider, request.EndpointMode); !ok {
			add("blocker", "live_rate_limit_model_required", "Live execution requires an active latency/rate-limit model for the selected provider and endpoint mode.")
		}
	}
	if request.MaxRunNotional != "" {
		capValue, ok := parseDecimalAmount(request.MaxRunNotional)
		if !ok {
			add("blocker", "max_run_notional_invalid", "max_run_notional must be a positive decimal string.")
		} else if totalNotional.Cmp(capValue) > 0 {
			add("blocker", "max_run_notional_exceeded", "Total generated order notional exceeds max_run_notional.")
		}
	}
	if unknownNotional > 0 && request.Mode == AutoTradingModeLive && request.ExecuteLive {
		add("blocker", "live_notional_unknown", fmt.Sprintf("%d live decisions lack notional estimates; supply mark_prices before live execution.", unknownNotional))
	}
	for quoteAsset, quoteNeeded := range quoteNeededByAsset {
		if quoteNeeded.Sign() > 0 && !portfolioHasAsset(portfolio, quoteAsset, quoteNeeded.FloatString(10)) {
			add("blocker", "insufficient_local_quote_balance", fmt.Sprintf("Local portfolio state does not show enough %s balance for generated buy/swap decisions plus estimated fees.", quoteAsset))
		}
	}
	_ = workspace
	return dedupePolicyFindings(findings)
}

// evaluatePortfolioFreshness checks whether balances and positions are fresh enough for non-paper automation.
func evaluatePortfolioFreshness(portfolio PortfolioState, request AutoTradingKernelRequest, now time.Time) []PolicyFinding {
	if request.Mode == AutoTradingModePaper {
		return nil
	}
	oldest := time.Time{}
	seen := false
	for _, balance := range portfolio.Balances {
		if balance.UpdatedAt.IsZero() {
			continue
		}
		if !seen || balance.UpdatedAt.Before(oldest) {
			oldest = balance.UpdatedAt
		}
		seen = true
	}
	for _, position := range portfolio.Positions {
		if position.UpdatedAt.IsZero() {
			continue
		}
		if !seen || position.UpdatedAt.Before(oldest) {
			oldest = position.UpdatedAt
		}
		seen = true
	}
	if !seen {
		return []PolicyFinding{{Severity: "blocker", Code: "portfolio_snapshot_required", Message: "Non-paper auto-trading requires a timestamped portfolio balance or position snapshot."}}
	}
	age := now.Sub(oldest)
	if age > time.Duration(request.MaxPortfolioAgeSeconds)*time.Second {
		return []PolicyFinding{{Severity: "blocker", Code: "portfolio_snapshot_stale", Message: fmt.Sprintf("Portfolio snapshot age %s exceeds max_portfolio_age_seconds=%d.", age.Truncate(time.Second), request.MaxPortfolioAgeSeconds)}}
	}
	return nil
}

// shouldRequireAutoTradingLiveModels reports whether missing readiness models must block execution.
func shouldRequireAutoTradingLiveModels(request AutoTradingKernelRequest) bool {
	return request.RequireLiveReadinessModels || (request.Mode == AutoTradingModeLive && request.ExecuteLive)
}
