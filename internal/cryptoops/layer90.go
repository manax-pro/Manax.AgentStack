package cryptoops

import (
	"fmt"
	"sort"
	"time"
)

// quoteAssetFromDecision returns the decision-local quote asset used by balance, notional, and provider request builders.
//
// Strategy applications can contain actions quoted in assets that differ from the request-level reporting quote. Using
// only the request quote would under-reserve or mis-route orders such as ETHBTC inside a USDT-reported portfolio run.
func quoteAssetFromDecision(decision AutoTradingDecision, request AutoTradingKernelRequest) string {
	quote := normalizeAsset(decision.QuoteAsset)
	if quote == "" {
		quote = normalizeAsset(request.QuoteAsset)
	}
	return quote
}

// evaluatePortfolioFreshnessForDecisions checks freshness only for assets that a non-paper scheduler pass will consume.
//
// Earlier freshness logic used the oldest timestamp across the whole portfolio snapshot. That was conservative but
// fragile: a stale unrelated asset could block a BTC/USDT buy even when the USDT balance used for reservation was fresh.
func evaluatePortfolioFreshnessForDecisions(portfolio PortfolioState, request AutoTradingKernelRequest, decisions []AutoTradingDecision, now time.Time) []PolicyFinding {
	if request.Mode == AutoTradingModePaper {
		return nil
	}
	requiredAssets := autoTradingRequiredFreshAssets(decisions, request)
	if len(requiredAssets) == 0 {
		return evaluatePortfolioFreshness(portfolio, request, now)
	}
	findings := make([]PolicyFinding, 0, len(requiredAssets))
	assets := make([]string, 0, len(requiredAssets))
	for asset := range requiredAssets {
		assets = append(assets, asset)
	}
	sort.Strings(assets)
	for _, asset := range assets {
		freshAt, ok := newestPortfolioAssetTimestamp(portfolio, asset)
		if !ok {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "portfolio_snapshot_required", Message: fmt.Sprintf("Non-paper auto-trading requires a timestamped portfolio snapshot for %s because this run consumes that asset.", asset)})
			continue
		}
		age := now.Sub(freshAt)
		if age > time.Duration(request.MaxPortfolioAgeSeconds)*time.Second {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "portfolio_snapshot_stale", Message: fmt.Sprintf("Portfolio snapshot for %s is %s old and exceeds max_portfolio_age_seconds=%d.", asset, age.Truncate(time.Second), request.MaxPortfolioAgeSeconds)})
		}
	}
	return dedupePolicyFindings(findings)
}

// autoTradingRequiredFreshAssets returns the balance or position assets whose freshness is relevant to generated orders.
func autoTradingRequiredFreshAssets(decisions []AutoTradingDecision, request AutoTradingKernelRequest) map[string]struct{} {
	assets := make(map[string]struct{})
	for _, decision := range decisions {
		if decision.Status == AutoTradingDecisionStatusSkipped || !isAutoTradingExchangeAction(decision.ActionKind) {
			continue
		}
		switch decision.ActionKind {
		case ActionBuy, ActionSwap:
			if quote := quoteAssetFromDecision(decision, request); quote != "" {
				assets[quote] = struct{}{}
			}
		case ActionSell:
			if base := baseAssetFromSymbol(decision.Symbol, decision, request); base != "" {
				assets[base] = struct{}{}
			}
		}
	}
	return assets
}

// newestPortfolioAssetTimestamp returns the newest explicit balance or position timestamp for one normalized asset.
func newestPortfolioAssetTimestamp(portfolio PortfolioState, asset string) (time.Time, bool) {
	asset = normalizeAsset(asset)
	newest := time.Time{}
	seen := false
	for _, balance := range portfolio.Balances {
		if balance.Asset != asset || balance.UpdatedAt.IsZero() {
			continue
		}
		if !seen || balance.UpdatedAt.After(newest) {
			newest = balance.UpdatedAt
			seen = true
		}
	}
	for _, position := range portfolio.Positions {
		if position.Asset != asset || position.UpdatedAt.IsZero() {
			continue
		}
		if !seen || position.UpdatedAt.After(newest) {
			newest = position.UpdatedAt
			seen = true
		}
	}
	return newest, seen
}
