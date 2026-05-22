package cryptoops

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// ExchangeOrderIntentStatusPrepared marks a locally persisted intent that is ready for deployment-owned adapter review.
	ExchangeOrderIntentStatusPrepared = "prepared"
	// ExchangeOrderIntentStatusPreview marks a non-persisted order-intent preview.
	ExchangeOrderIntentStatusPreview = "preview"
)

// ProviderExecutionProfile describes the non-secret execution contract a deployment-owned exchange adapter must implement.
type ProviderExecutionProfile struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// DisplayName is the operator-facing provider name.
	DisplayName string `json:"display_name"`
	// SigningScheme summarizes the provider-specific signing family without exposing credential material.
	SigningScheme string `json:"signing_scheme"`
	// NoncePolicy describes timestamp, nonce, or receive-window requirements that a live adapter must satisfy.
	NoncePolicy string `json:"nonce_policy"`
	// SymbolPolicy describes how market symbols must be normalized before live submission.
	SymbolPolicy string `json:"symbol_policy"`
	// RequiredCredentialRefs lists non-secret references that must be present on the exchange account.
	RequiredCredentialRefs []string `json:"required_credential_refs"`
	// RequiredScopes lists local scopes required before the order intent can be persisted.
	RequiredScopes []string `json:"required_scopes"`
	// SupportsSandbox reports whether the provider commonly exposes a test order or sandbox path that should be used before live trading.
	SupportsSandbox bool `json:"supports_sandbox"`
	// AdapterBoundary states why this profile is not itself a live client.
	AdapterBoundary string `json:"adapter_boundary"`
	// OperationalChecks lists provider-specific checks that remain outside this generic local archive.
	OperationalChecks []string `json:"operational_checks"`
}

// ExchangeOrderIntentRequest is a normalized, provider-neutral exchange order plan request.
type ExchangeOrderIntentRequest struct {
	// ExchangeAccountID identifies the local exchange account whose non-secret credential references should be used.
	ExchangeAccountID string `json:"exchange_account_id"`
	// Provider is the exchange provider key when no account ID is available during preview.
	Provider string `json:"provider,omitempty"`
	// ActionKind is buy, sell, or swap.
	ActionKind string `json:"action_kind"`
	// Symbol is the provider-visible market symbol, for example BTCUSDT or XBT/USD.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset such as BTC.
	BaseAsset string `json:"base_asset"`
	// QuoteAsset is the normalized quote asset such as USDT.
	QuoteAsset string `json:"quote_asset"`
	// Amount is the positive decimal base or quote amount supplied by the operator.
	Amount string `json:"amount"`
	// OrderType is market, limit, post_only, or stop_limit.
	OrderType string `json:"order_type"`
	// Side is buy or sell after action normalization.
	Side string `json:"side,omitempty"`
	// LimitPrice is required for limit-like order types.
	LimitPrice string `json:"limit_price,omitempty"`
	// TimeInForce is an optional provider-neutral TIF hint such as GTC, IOC, or FOK.
	TimeInForce string `json:"time_in_force,omitempty"`
	// ClientOrderID is an optional idempotency key generated outside the exchange.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// MaxSlippageBps caps tolerated slippage for market-like adapter implementations.
	MaxSlippageBps int `json:"max_slippage_bps,omitempty"`
	// GrantedScopes lists explicit local scopes granted to this intent.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit provider, deployment, and strategy terms acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records explicit final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY before a non-dry-run intent can be persisted.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns a preview without persisting an order-intent record.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, or importer that prepared the intent.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
}

// ExchangeOrderIntentReport is the final non-secret review envelope for an exchange order intent.
type ExchangeOrderIntentReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether all local gates passed.
	Allowed bool `json:"allowed"`
	// DryRun reports whether the request was preview-only.
	DryRun bool `json:"dry_run"`
	// WillPersist reports whether the intent can be saved into the local audit ledger.
	WillPersist bool `json:"will_persist"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider"`
	// ExchangeAccountID is the local account ID used by the intent.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// ActionKind is buy, sell, or swap.
	ActionKind string `json:"action_kind"`
	// Side is the provider-neutral order side after normalization.
	Side string `json:"side"`
	// Symbol is the normalized provider-visible market symbol.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset.
	BaseAsset string `json:"base_asset"`
	// QuoteAsset is the normalized quote asset.
	QuoteAsset string `json:"quote_asset"`
	// Amount is the normalized decimal amount string.
	Amount string `json:"amount"`
	// OrderType is the normalized provider-neutral order type.
	OrderType string `json:"order_type"`
	// LimitPrice is the normalized decimal limit price for limit-like orders.
	LimitPrice string `json:"limit_price,omitempty"`
	// TimeInForce is the normalized time-in-force hint.
	TimeInForce string `json:"time_in_force,omitempty"`
	// ClientOrderID is the bounded idempotency key supplied by the operator.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// MaxSlippageBps is the bounded slippage cap supplied by the operator.
	MaxSlippageBps int `json:"max_slippage_bps,omitempty"`
	// PayloadDigestSHA256 identifies the exact no-secret order intent.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// ProviderProfile describes provider-specific adapter duties.
	ProviderProfile ProviderExecutionProfile `json:"provider_profile"`
	// Preflight contains the existing direct-live local preflight envelope.
	Preflight LiveExchangePreflightReport `json:"preflight"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists mandatory checks before a deployment-owned adapter may submit anything externally.
	Checklist []string `json:"checklist"`
	// Explanation describes what was created and what was not executed.
	Explanation string `json:"explanation"`
}

// ExchangeOrderIntentRecord persists one accepted exchange order intent without dispatching it to an exchange.
type ExchangeOrderIntentRecord struct {
	// ID is the stable local record identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the intent was persisted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the intent status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is prepared, rejected, disabled, expired, or externally_executed.
	Status string `json:"status"`
	// Report contains the final no-secret order-intent review envelope.
	Report ExchangeOrderIntentReport `json:"report"`
	// Actor identifies the UI, CLI, or importer that created the intent.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
	// ExternalReference stores a non-secret adapter, exchange, or reconciliation reference after external execution.
	ExternalReference string `json:"external_reference,omitempty"`
	// StatusReason stores bounded operator rationale for the last lifecycle update.
	StatusReason string `json:"status_reason,omitempty"`
	// StatusActor identifies the UI, CLI, or importer that last changed Status.
	StatusActor string `json:"status_actor,omitempty"`
	// StatusChangedAt is the UTC time when Status was last explicitly changed.
	StatusChangedAt time.Time `json:"status_changed_at,omitempty"`
}

// BuildProviderExecutionProfiles returns deterministic provider-specific live-adapter profiles for the supported exchange registry.
func BuildProviderExecutionProfiles() []ProviderExecutionProfile {
	profiles := []ProviderExecutionProfile{
		profile("binance", "Binance", "HMAC-SHA256 over canonical query/body with timestamp/recvWindow", "server timestamp; recvWindow capped by adapter; monotonic client order id recommended", "spot symbols are typically concatenated base+quote, for example BTCUSDT", true, []string{"api_key", "api_secret"}),
		profile("kucoin", "KuCoin", "HMAC-SHA256 request prehash with key, secret, and passphrase", "millisecond timestamp header; adapter must isolate passphrase handling", "spot symbols are commonly base-quote, for example BTC-USDT", true, []string{"api_key", "api_secret", "api_passphrase"}),
		profile("upbit", "Upbit", "JWT/HMAC style private request authentication", "nonce embedded by adapter; region and market rules must be checked before submission", "markets are commonly quote-base, for example KRW-BTC or USDT-BTC", false, []string{"api_key", "api_secret"}),
		profile("bybit", "Bybit", "HMAC-SHA256 request signing with timestamp and recv-window headers", "server timestamp; recv-window and category must be selected by adapter", "symbols are commonly concatenated base+quote with product category", true, []string{"api_key", "api_secret"}),
		profile("garantex", "Garantex", "provider-specific private REST signing configured in adapter", "adapter must verify account jurisdiction, KYC, and withdrawal policy before enabling trade scope", "provider-specific pair naming must be mapped explicitly", false, []string{"api_key", "api_secret"}),
		profile("bitget", "Bitget", "HMAC-SHA256 request signing with key, secret, and passphrase", "timestamp header; product type and margin mode must be selected by adapter", "symbols and productType must be mapped explicitly", true, []string{"api_key", "api_secret", "api_passphrase"}),
		profile("crypto_com", "Crypto.com", "HMAC-SHA256 private request signature over canonical params", "nonce or request id must be unique per adapter process", "instrument names are provider-specific and must be mapped explicitly", true, []string{"api_key", "api_secret"}),
		profile("bitfinex", "Bitfinex", "HMAC-SHA384/HMAC provider-specific private REST signing", "nonce must be monotonic for the key; adapter must serialize per key", "symbols often use tBASEQUOTE notation and must be mapped explicitly", false, []string{"api_key", "api_secret"}),
		profile("kraken", "Kraken", "API-Key plus API-Sign using SHA256/HMAC-SHA512 family", "nonce must be monotonic per API key; adapter must serialize signing per key", "pairs use Kraken asset aliases and require explicit mapping, for example XBT/USD", true, []string{"api_key", "api_secret"}),
		profile("htx", "HTX", "HMAC private REST signing with timestamp and canonical request", "timestamp skew and account type must be verified by adapter", "symbols are commonly lowercase basequote and must be mapped explicitly", true, []string{"api_key", "api_secret"}),
		profile("btc_trade_ua", "BTC Trade UA", "provider-specific private REST signing configured in adapter", "regional availability and fiat rails must be reviewed before trade scope", "market names must be mapped explicitly", false, []string{"api_key", "api_secret"}),
		profile("qutrade", "Qutrade", "provider-specific private REST signing configured in adapter", "adapter must pin API contract and terms before enabling live operations", "market names must be mapped explicitly", false, []string{"api_key", "api_secret"}),
		profile("crexsoft", "Crexsoft", "provider-specific private REST signing configured in adapter", "adapter must pin API contract and terms before enabling live operations", "market names must be mapped explicitly", false, []string{"api_key", "api_secret"}),
	}
	sort.SliceStable(profiles, func(left int, right int) bool { return profiles[left].Provider < profiles[right].Provider })
	return profiles
}

// PlanExchangeOrderIntent validates and optionally persists a no-secret exchange order intent without external dispatch.
func (s *Store) PlanExchangeOrderIntent(request ExchangeOrderIntentRequest) (ExchangeOrderIntentReport, *ExchangeOrderIntentRecord, error) {
	if s == nil {
		return ExchangeOrderIntentReport{}, nil, errors.New("crypto store is disabled")
	}
	request = normalizeExchangeOrderIntentRequest(request)
	if containsRawSecretInOrderIntent(request) {
		report := blockedExchangeOrderIntentReport(request, "raw_secret_rejected", "Order intents must not contain seed phrases, private keys, API secrets, passphrases, or bearer tokens.")
		return report, nil, errors.New("order intent contains raw secret material")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return ExchangeOrderIntentReport{}, nil, err
	}
	report := BuildExchangeOrderIntentReport(workspace, request, time.Now().UTC())
	if !report.Allowed {
		return report, nil, errors.New("exchange order intent blocked by local policy")
	}
	if request.DryRun {
		return report, nil, nil
	}
	now := time.Now().UTC()
	record := ExchangeOrderIntentRecord{ID: stableID("order_intent", report.PayloadDigestSHA256), CreatedAt: now, UpdatedAt: now, Status: ExchangeOrderIntentStatusPrepared, Report: report, Actor: request.Actor, Note: request.Note}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err = s.loadLocked()
	if err != nil {
		return ExchangeOrderIntentReport{}, nil, err
	}
	if workspace.ExchangeOrderIntents == nil {
		workspace.ExchangeOrderIntents = []ExchangeOrderIntentRecord{}
	}
	workspace.ExchangeOrderIntents = appendOrReplaceOrderIntent(workspace.ExchangeOrderIntents, record, s.maxActions)
	if err := s.saveLocked(workspace); err != nil {
		return ExchangeOrderIntentReport{}, nil, err
	}
	return report, &record, nil
}

// BuildExchangeOrderIntentReport builds the deterministic local review envelope for a provider-neutral order intent.
func BuildExchangeOrderIntentReport(workspace Workspace, request ExchangeOrderIntentRequest, now time.Time) ExchangeOrderIntentReport {
	workspace.ensure()
	request = normalizeExchangeOrderIntentRequest(request)
	if now.IsZero() {
		now = time.Now().UTC()
	}
	account, accountOK := findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID)
	provider := request.Provider
	if provider == "" && accountOK {
		provider = account.Provider
	}
	profile, profileOK := providerExecutionProfile(provider)
	preflight := LiveExchangePreflightReport{GeneratedAt: now, Provider: provider, Symbol: request.Symbol, Findings: []PolicyFinding{{Severity: "blocker", Code: "preflight_not_run", Message: "Live preflight was not run because provider resolution failed."}}}
	if provider != "" && accountOK {
		preflight, _ = (&Store{}).buildLiveExchangePreflightFromWorkspace(workspace, LiveExchangePreflightRequest{ExchangeAccountID: request.ExchangeAccountID, Provider: provider, ActionKind: request.ActionKind, Symbol: request.Symbol, Asset: request.BaseAsset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, OrderType: request.OrderType, LimitPrice: request.LimitPrice, ClientOrderID: request.ClientOrderID, SlippageBps: request.MaxSlippageBps, GrantedScopes: request.GrantedScopes, TermsAccepted: request.TermsAccepted, Confirmed: request.Confirmed, ConfirmationPhrase: request.ConfirmationPhrase})
	}
	findings := append([]PolicyFinding{}, preflight.Findings...)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if !profileOK {
		add("blocker", "provider_profile_missing", "No provider execution profile exists for the normalized provider.")
	}
	if !accountOK {
		add("blocker", "exchange_account_required", "An order intent must reference a registered exchange account.")
	}
	if request.Side != "buy" && request.Side != "sell" {
		add("blocker", "side_invalid", "Order side must normalize to buy or sell.")
	}
	if request.BaseAsset == "" || request.QuoteAsset == "" {
		add("blocker", "assets_required", "Base and quote assets are required for symbol mapping review.")
	}
	if request.OrderType == "market" && request.MaxSlippageBps <= 0 {
		add("warning", "market_slippage_missing", "Market intents should include a positive max_slippage_bps cap for adapter-side checks.")
	}
	if request.TimeInForce != "" && !contains([]string{"gtc", "ioc", "fok", "post_only"}, strings.ToLower(request.TimeInForce)) {
		add("warning", "time_in_force_unusual", "The time-in-force hint is not one of GTC, IOC, FOK, or post_only.")
	}
	if profileOK {
		for _, credential := range profile.RequiredCredentialRefs {
			if !exchangeAccountHasCredential(account, credential) {
				add("blocker", "credential_reference_missing", "Exchange account is missing required non-secret credential reference: "+credential)
			}
		}
	}
	digest := digestJSON(map[string]any{"provider": provider, "exchange_account_id": request.ExchangeAccountID, "action_kind": request.ActionKind, "side": request.Side, "symbol": request.Symbol, "base_asset": request.BaseAsset, "quote_asset": request.QuoteAsset, "amount": request.Amount, "order_type": request.OrderType, "limit_price": request.LimitPrice, "time_in_force": request.TimeInForce, "client_order_id": request.ClientOrderID, "max_slippage_bps": request.MaxSlippageBps})
	report := ExchangeOrderIntentReport{GeneratedAt: now.UTC(), DryRun: request.DryRun, Provider: provider, ExchangeAccountID: request.ExchangeAccountID, ActionKind: request.ActionKind, Side: request.Side, Symbol: request.Symbol, BaseAsset: request.BaseAsset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, OrderType: request.OrderType, LimitPrice: request.LimitPrice, TimeInForce: strings.ToUpper(request.TimeInForce), ClientOrderID: request.ClientOrderID, MaxSlippageBps: request.MaxSlippageBps, PayloadDigestSHA256: digest, ProviderProfile: profile, Preflight: preflight, Findings: dedupePolicyFindings(findings), Checklist: exchangeOrderIntentChecklist(profile), Explanation: "This report prepares a no-secret exchange order intent for human review or deployment-owned adapter handoff. It does not sign, submit, cancel, amend, or broadcast any exchange order."}
	report.Allowed = !hasBlockingFinding(report.Findings)
	report.WillPersist = report.Allowed && !request.DryRun
	return report
}

// buildLiveExchangePreflightFromWorkspace mirrors BuildLiveExchangePreflight when a caller already has a workspace snapshot.
func (s *Store) buildLiveExchangePreflightFromWorkspace(workspace Workspace, request LiveExchangePreflightRequest) (LiveExchangePreflightReport, error) {
	now := time.Now().UTC()
	request = normalizeLiveExchangePreflightRequest(request)
	account, accountOK := findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID)
	provider := normalizeProvider(request.Provider)
	if provider == "" && accountOK {
		provider = account.Provider
	}
	findings := make([]PolicyFinding, 0, 10)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if !accountOK {
		add("blocker", "exchange_account_required", "A live preflight requires an active exchange account with accepted terms.")
	}
	if provider == "" || !providerSupported(provider) {
		add("blocker", "provider_unsupported", "The exchange provider is not supported by the local connector registry.")
	}
	if !contains([]string{ActionBuy, ActionSell, ActionSwap}, request.ActionKind) {
		add("blocker", "action_not_live_trade", "Direct live exchange preflight is limited to buy, sell, and swap/order intents.")
	}
	if strings.TrimSpace(request.Symbol) == "" {
		add("blocker", "symbol_required", "A provider-visible market symbol is required.")
	}
	if _, ok := parseDecimalAmount(request.Amount); !ok {
		add("blocker", "amount_invalid", "A positive decimal amount is required.")
	}
	if request.OrderType == "limit" || request.OrderType == "post_only" || request.OrderType == "stop_limit" {
		if _, ok := parseDecimalAmount(request.LimitPrice); !ok {
			add("blocker", "limit_price_invalid", "A positive decimal limit price is required for limit-like order types.")
		}
	}
	if !request.TermsAccepted {
		add("blocker", "terms_required", "Live preflight requires accepted exchange, deployment, and strategy terms.")
	}
	if !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
		add("blocker", "confirmation_required", "Live preflight requires confirmed=true and confirmation_phrase=APPLY.")
	}
	for _, scope := range []string{"exchange.trade", "risk.manage"} {
		if !contains(request.GrantedScopes, scope) {
			add("blocker", "scope_missing", "Missing required scope: "+scope)
		}
	}
	payload := ActionPayload{Kind: request.ActionKind, Executor: ExecutorWebhook, Provider: provider, Asset: normalizeAsset(request.Asset), QuoteAsset: normalizeAsset(request.QuoteAsset), Amount: request.Amount, SlippageBps: request.SlippageBps}
	if accountOK {
		payload.ExchangeAccount = &ExchangeReference{ID: account.ID, Provider: account.Provider, Label: account.Label, Permissions: account.Permissions}
	}
	if !hasActiveProviderAllowlist(workspace, provider) {
		add("blocker", "provider_allowlist_required", "Live exchange preflight requires an active provider allowlist entry.")
	}
	if !liveRiskLimitAllows(workspace, request.ActionKind, provider, payload.Asset, payload.Amount, request.SlippageBps) {
		add("blocker", "risk_limit_required", "Live exchange preflight requires a matching active risk limit covering amount and slippage.")
	}
	if accountOK && (!validReference(account.APIKeyReference) || !validReference(account.SecretReference)) {
		add("blocker", "exchange_secret_refs_invalid", "The exchange account must reference API key and API secret handles in env: or vault: form.")
	}
	normalized := map[string]any{"provider": provider, "exchange_account_id": request.ExchangeAccountID, "action_kind": request.ActionKind, "symbol": strings.ToUpper(request.Symbol), "asset": payload.Asset, "quote_asset": payload.QuoteAsset, "amount": request.Amount, "order_type": request.OrderType, "limit_price": request.LimitPrice, "slippage_bps": request.SlippageBps, "client_order_id": request.ClientOrderID}
	report := LiveExchangePreflightReport{GeneratedAt: now, DirectLiveEnabled: false, Provider: provider, Symbol: strings.ToUpper(request.Symbol), PayloadDigestSHA256: digestJSON(normalized), Findings: findings, Checklist: []string{"Verify provider symbol mapping and minimum order size.", "Verify live balances, fees, nonce/rate-limit state, and order-book liquidity in the deployment adapter.", "Verify that withdrawal permissions are disabled unless explicitly needed.", "Keep hardware/external signer flows outside the WebUI process."}}
	report.Allowed = !hasBlockingFinding(findings)
	return report, nil
}

// profile creates a ProviderExecutionProfile with shared operational constraints.
func profile(provider string, displayName string, signing string, nonce string, symbol string, sandbox bool, refs []string) ProviderExecutionProfile {
	return ProviderExecutionProfile{Provider: provider, DisplayName: displayName, SigningScheme: signing, NoncePolicy: nonce, SymbolPolicy: symbol, RequiredCredentialRefs: append([]string(nil), refs...), RequiredScopes: []string{"exchange.trade", "risk.manage"}, SupportsSandbox: sandbox, AdapterBoundary: "This generic Manax archive only validates and records no-secret order intents; provider-specific signing and submission must stay in a deployment-owned server-side adapter.", OperationalChecks: []string{"Fetch exchange metadata and verify symbol, precision, minimum notional, and order type.", "Fetch account balances and open orders immediately before submission.", "Serialize nonce/timestamp state per API key and enforce provider rate limits.", "Use provider test-order or sandbox path before enabling live order placement.", "Disable withdrawals by default and separate trading keys from custody keys."}}
}

// providerExecutionProfile returns the profile for one normalized provider.
func providerExecutionProfile(provider string) (ProviderExecutionProfile, bool) {
	provider = normalizeProvider(provider)
	for _, item := range BuildProviderExecutionProfiles() {
		if item.Provider == provider {
			return item, true
		}
	}
	return ProviderExecutionProfile{}, false
}

// normalizeExchangeOrderIntentRequest canonicalizes order intent fields before validation and digesting.
func normalizeExchangeOrderIntentRequest(request ExchangeOrderIntentRequest) ExchangeOrderIntentRequest {
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Provider = normalizeProvider(request.Provider)
	request.ActionKind = strings.ToLower(strings.TrimSpace(request.ActionKind))
	request.Symbol = strings.ToUpper(bounded(strings.TrimSpace(request.Symbol), 40))
	request.BaseAsset = normalizeAsset(request.BaseAsset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Amount = bounded(strings.TrimSpace(request.Amount), 80)
	request.OrderType = strings.ToLower(strings.TrimSpace(request.OrderType))
	if request.OrderType == "" {
		request.OrderType = "market"
	}
	request.Side = strings.ToLower(strings.TrimSpace(request.Side))
	if request.Side == "" {
		switch request.ActionKind {
		case ActionBuy:
			request.Side = "buy"
		case ActionSell:
			request.Side = "sell"
		}
	}
	request.LimitPrice = bounded(strings.TrimSpace(request.LimitPrice), 80)
	request.TimeInForce = strings.ToLower(bounded(strings.TrimSpace(request.TimeInForce), 24))
	request.ClientOrderID = bounded(strings.TrimSpace(request.ClientOrderID), 120)
	if request.MaxSlippageBps < 0 {
		request.MaxSlippageBps = 0
	}
	if request.MaxSlippageBps > 10000 {
		request.MaxSlippageBps = 10000
	}
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

// blockedExchangeOrderIntentReport creates a deterministic rejection report for malformed or unsafe requests.
func blockedExchangeOrderIntentReport(request ExchangeOrderIntentRequest, code string, message string) ExchangeOrderIntentReport {
	request = normalizeExchangeOrderIntentRequest(request)
	finding := PolicyFinding{Severity: "blocker", Code: code, Message: message}
	return ExchangeOrderIntentReport{GeneratedAt: time.Now().UTC(), DryRun: request.DryRun, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, ActionKind: request.ActionKind, Side: request.Side, Symbol: request.Symbol, BaseAsset: request.BaseAsset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, OrderType: request.OrderType, Findings: []PolicyFinding{finding}, Checklist: exchangeOrderIntentChecklist(ProviderExecutionProfile{}), Explanation: "The order intent was rejected before persistence and no external provider was contacted."}
}

// containsRawSecretInOrderIntent checks all free-text fields that could accidentally carry credential material.
func containsRawSecretInOrderIntent(request ExchangeOrderIntentRequest) bool {
	values := []string{request.ExchangeAccountID, request.Provider, request.Symbol, request.BaseAsset, request.QuoteAsset, request.Amount, request.LimitPrice, request.TimeInForce, request.ClientOrderID, request.Actor, request.Note}
	for _, value := range values {
		if containsRawSecret(value) {
			return true
		}
	}
	return false
}

// exchangeAccountHasCredential reports whether an exchange account has the non-secret reference required by a provider profile.
func exchangeAccountHasCredential(account ExchangeAccount, credential string) bool {
	switch credential {
	case "api_key":
		return validReference(account.APIKeyReference)
	case "api_secret":
		return validReference(account.SecretReference)
	case "api_passphrase":
		return validReference(account.PassphraseReference)
	default:
		return false
	}
}

// exchangeOrderIntentChecklist returns the mandatory review steps shown before any adapter handoff.
func exchangeOrderIntentChecklist(profile ProviderExecutionProfile) []string {
	items := []string{"No raw API key, API secret, passphrase, seed phrase, or private key appears in the request.", "Exchange account credential fields are env: or vault: references only.", "Provider allowlist and matching risk limit exist for this asset, amount, and slippage.", "Operator accepted deployment/provider terms and typed APPLY for non-dry-run persistence.", "A server-side adapter, not browser JavaScript, owns signing, nonce, rate-limit, balance, and fee checks."}
	items = append(items, profile.OperationalChecks...)
	return dedupeStrings(items)
}

// appendOrReplaceOrderIntent adds or replaces one intent while bounding ledger growth.
func appendOrReplaceOrderIntent(records []ExchangeOrderIntentRecord, record ExchangeOrderIntentRecord, maxRecords int) []ExchangeOrderIntentRecord {
	for index := range records {
		if records[index].ID == record.ID {
			record.CreatedAt = records[index].CreatedAt
			record.UpdatedAt = time.Now().UTC()
			records[index] = record
			return records
		}
	}
	records = append(records, record)
	if maxRecords > 0 && len(records) > maxRecords {
		records = records[len(records)-maxRecords:]
	}
	return records
}

// dedupePolicyFindings removes duplicate finding rows while preserving first-seen order.
func dedupePolicyFindings(findings []PolicyFinding) []PolicyFinding {
	seen := map[string]struct{}{}
	out := make([]PolicyFinding, 0, len(findings))
	for _, finding := range findings {
		key := finding.Severity + "\x00" + finding.Code + "\x00" + finding.Message
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, finding)
	}
	return out
}

// dedupeStrings removes duplicate non-empty strings while preserving first-seen order.
func dedupeStrings(values []string) []string {
	seen := map[string]struct{}{}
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
	return out
}

// formatOrderIntentError returns a stable message for tests and UI code that do not need typed errors.
func formatOrderIntentError(report ExchangeOrderIntentReport) string {
	if report.Allowed {
		return ""
	}
	for _, finding := range report.Findings {
		if finding.Severity == "blocker" {
			return fmt.Sprintf("%s: %s", finding.Code, finding.Message)
		}
	}
	return "exchange order intent blocked"
}
