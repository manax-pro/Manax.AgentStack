package cryptoops

// isAutoTradingExchangeAction reports whether an action can become an exchange order in the auto-trading kernel.
func isAutoTradingExchangeAction(kind string) bool {
	return kind == ActionBuy || kind == ActionSell || kind == ActionSwap
}

// autoTradingRequiresNotionalEstimate reports whether a decision must have a local quote-notional estimate before it is scheduled.
func autoTradingRequiresNotionalEstimate(decision AutoTradingDecision, request AutoTradingKernelRequest, filter ExchangePrecisionFilter, hasFilter bool) bool {
	if !isAutoTradingExchangeAction(decision.ActionKind) || decision.Amount == "" {
		return false
	}
	if request.Mode == AutoTradingModeLive && request.ExecuteLive {
		return true
	}
	if request.Mode != AutoTradingModePaper && (decision.ActionKind == ActionBuy || decision.ActionKind == ActionSwap) {
		return true
	}
	if request.MaxOrderNotional != "" || request.MaxRunNotional != "" {
		return true
	}
	return hasFilter && filter.MinNotional != ""
}
