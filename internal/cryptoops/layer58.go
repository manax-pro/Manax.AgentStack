package cryptoops

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// StrategyModePaper records a strategy application as a non-executing paper-trading run.
	StrategyModePaper = "paper"
	// StrategyModeManualApproval records a strategy application that still requires per-action manual approval.
	StrategyModeManualApproval = "manual_approval"
	// StrategyModeAdapterHandoff records a strategy application prepared for a deployment-owned adapter.
	StrategyModeAdapterHandoff = "adapter_handoff"
)

const (
	// StrategyKindDCA describes periodic accumulation or reduction rules with bounded allocation.
	StrategyKindDCA = "dca_hodl"
	// StrategyKindStaking describes conservative staking and unstaking rules with validator and lockup review.
	StrategyKindStaking = "staking_yield"
	// StrategyKindRiskWatch describes pump-risk observation strategies that must not auto-execute live orders.
	StrategyKindRiskWatch = "pump_risk_watch"
	// StrategyKindRebalance describes allocation-band rebalancing rules.
	StrategyKindRebalance = "rebalance"
)

// StrategyEvidence records one non-secret input used to justify or reject a crypto strategy candidate.
type StrategyEvidence struct {
	// Source identifies the data family, provider, forecast source, or human note behind the evidence.
	Source string `json:"source"`
	// Kind classifies the evidence as forecast, on_chain, derivatives, social, developer_activity, manual, or risk_control.
	Kind string `json:"kind"`
	// Claim summarizes the evidence in operator-readable form.
	Claim string `json:"claim"`
	// Weight is a bounded relative importance score used only for ordering and explainability.
	Weight float64 `json:"weight"`
	// Confidence is the normalized confidence assigned to this evidence item.
	Confidence float64 `json:"confidence"`
	// ObservedAt is the UTC time when the evidence was recorded or synthesized.
	ObservedAt time.Time `json:"observed_at"`
	// Reference is a bounded non-secret source handle, URL, forecast ID, or workspace pointer.
	Reference string `json:"reference,omitempty"`
}

// StrategyRule describes one human-reviewable operation rule inside a strategy.
type StrategyRule struct {
	// ID is a stable local rule identifier.
	ID string `json:"id"`
	// Condition describes when the rule should be considered.
	Condition string `json:"condition"`
	// ActionKind is the crypto operation kind proposed by this rule.
	ActionKind string `json:"action_kind"`
	// Asset is the base asset or token symbol used by the rule.
	Asset string `json:"asset"`
	// QuoteAsset is the optional quote asset used by buy, sell, or swap operations.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// TargetWeightBps is the portfolio target weight in basis points when the rule is allocation based.
	TargetWeightBps int `json:"target_weight_bps,omitempty"`
	// MaxAllocation is a decimal string cap for one application of this rule.
	MaxAllocation string `json:"max_allocation,omitempty"`
	// MaxSlippageBps is the maximum slippage this rule permits before adapter-level rejection.
	MaxSlippageBps int `json:"max_slippage_bps,omitempty"`
	// Cadence describes review frequency for non-event-driven rules.
	Cadence string `json:"cadence,omitempty"`
	// Cooldown describes the minimum interval between applications of this rule.
	Cooldown string `json:"cooldown,omitempty"`
}

// TradingStrategy stores a non-secret strategy proposal, rationale, progress, and risk envelope.
type TradingStrategy struct {
	// ID is a stable local strategy identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the strategy was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the strategy was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Name is the operator-visible strategy name.
	Name string `json:"name"`
	// Kind identifies the strategy family, such as dca_hodl, staking_yield, pump_risk_watch, or rebalance.
	Kind string `json:"kind"`
	// Status is draft, in_progress, ready, disabled, or rejected.
	Status string `json:"status"`
	// ProgressPercent estimates how complete the strategy specification is.
	ProgressPercent int `json:"progress_percent"`
	// Confidence is the bounded confidence in the strategy design, not a profit guarantee.
	Confidence float64 `json:"confidence"`
	// RiskProfile is conservative, balanced, aggressive, or research_only.
	RiskProfile string `json:"risk_profile"`
	// Horizon describes the intended holding or evaluation period.
	Horizon string `json:"horizon"`
	// Assets lists assets the strategy may consider.
	Assets []string `json:"assets"`
	// Providers lists exchange providers the strategy is compatible with.
	Providers []string `json:"providers,omitempty"`
	// Chains lists chains the strategy is compatible with.
	Chains []string `json:"chains,omitempty"`
	// Description explains the intent and practical limitations of the strategy.
	Description string `json:"description"`
	// PumpPremiseSignals lists indirect pump-risk indicators used for observation or avoidance, not manipulation.
	PumpPremiseSignals []string `json:"pump_premise_signals,omitempty"`
	// Rules lists human-reviewable operation templates.
	Rules []StrategyRule `json:"rules"`
	// Evidence lists facts and sources used to build or qualify the strategy.
	Evidence []StrategyEvidence `json:"evidence"`
	// ReadinessFindings lists blockers, warnings, and information items for applying the strategy.
	ReadinessFindings []PolicyFinding `json:"readiness_findings,omitempty"`
	// Notes stores bounded operator context.
	Notes string `json:"notes,omitempty"`
	// FingerprintSHA256 is a deterministic duplicate-detection fingerprint.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
}

// StrategyApplicationRequest describes a request to apply a strategy in paper, manual, or adapter-handoff mode.
type StrategyApplicationRequest struct {
	// StrategyID is the local or built-in strategy identifier.
	StrategyID string `json:"strategy_id"`
	// Mode is paper, manual_approval, or adapter_handoff.
	Mode string `json:"mode"`
	// ExchangeAccountIDs narrows exchange-backed rules to selected accounts.
	ExchangeAccountIDs []string `json:"exchange_account_ids,omitempty"`
	// WalletIDs narrows wallet-backed rules to selected wallets.
	WalletIDs []string `json:"wallet_ids,omitempty"`
	// Providers narrows application to selected provider keys.
	Providers []string `json:"providers,omitempty"`
	// Assets narrows application to selected assets.
	Assets []string `json:"assets,omitempty"`
	// PAMMCoefficient is a bounded decimal management coefficient for proportional allocation.
	PAMMCoefficient string `json:"pamm_coefficient,omitempty"`
	// LAMMCoefficient is a bounded decimal management coefficient for lot-based allocation.
	LAMMCoefficient string `json:"lamm_coefficient,omitempty"`
	// MaxAllocation caps the total allocation for this strategy application.
	MaxAllocation string `json:"max_allocation,omitempty"`
	// GrantedScopes lists local scopes granted to the application.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit strategy, exchange, chain, and deployment terms acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records explicit final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run applications.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Endpoint is the deployment-owned adapter endpoint for adapter_handoff mode.
	Endpoint string `json:"endpoint,omitempty"`
	// AuthReference is a non-secret env: reference for adapter authentication.
	AuthReference string `json:"auth_reference,omitempty"`
	// DryRun returns a preview without persisting an application record.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, or importer that created the application.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
}

// StrategyApplicationPreview is the non-secret approval envelope for a strategy application.
type StrategyApplicationPreview struct {
	// GeneratedAt is the UTC time when the preview was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether blocking policy gates passed.
	Allowed bool `json:"allowed"`
	// Mode is paper, manual_approval, or adapter_handoff.
	Mode string `json:"mode"`
	// StrategyID is the strategy identifier being applied.
	StrategyID string `json:"strategy_id"`
	// StrategyName is the operator-visible strategy name.
	StrategyName string `json:"strategy_name"`
	// Assets lists the assets included in the application scope.
	Assets []string `json:"assets"`
	// Providers lists the providers included in the application scope.
	Providers []string `json:"providers,omitempty"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists mandatory checks before any live execution boundary.
	Checklist []string `json:"checklist"`
	// PlannedActions lists provider-neutral action requests that still require normal crypto action gates.
	PlannedActions []ActionRequest `json:"planned_actions"`
	// SimulatedPNL contains placeholder paper-trading ledger fields initialized for UI tracking.
	SimulatedPNL StrategyPNL `json:"simulated_pnl"`
	// PayloadDigestSHA256 identifies the exact application preview.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// Explanation describes what the preview does and does not execute.
	Explanation string `json:"explanation"`
}

// StrategyPNL stores paper or externally reported performance counters for a strategy application.
type StrategyPNL struct {
	// Currency is the display currency or quote asset for the PnL counters.
	Currency string `json:"currency"`
	// Realized is externally reported or paper-trading realized PnL as a decimal string.
	Realized string `json:"realized"`
	// Unrealized is externally reported or paper-trading unrealized PnL as a decimal string.
	Unrealized string `json:"unrealized"`
	// Drawdown is externally reported or paper-trading drawdown as a decimal string.
	Drawdown string `json:"drawdown"`
	// Profit is externally reported or paper-trading gross profit as a decimal string.
	Profit string `json:"profit"`
	// Loss is externally reported or paper-trading gross loss as a decimal string.
	Loss string `json:"loss"`
	// UpdatedAt is the UTC time when the counters were last updated.
	UpdatedAt time.Time `json:"updated_at"`
}

// StrategyApplicationRecord stores one accepted strategy application preview and its local execution boundary.
type StrategyApplicationRecord struct {
	// ID is the stable local application identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the application was accepted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the application was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is paper, queued, prepared, rejected, or disabled.
	Status string `json:"status"`
	// Preview contains the non-secret application preview.
	Preview StrategyApplicationPreview `json:"preview"`
	// Actor identifies the UI, CLI, or importer.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
	// AuthReference stores a non-secret reference to adapter auth material.
	AuthReference string `json:"auth_reference,omitempty"`
}

// BuildBuiltInStrategyTemplates returns deterministic strategy templates for the strategy lab.
func BuildBuiltInStrategyTemplates(now time.Time) []TradingStrategy {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	strategies := []TradingStrategy{
		{
			ID:              "strategy_builtin_conservative_dca_hodl",
			Name:            "Conservative DCA / HODL allocation",
			Kind:            StrategyKindDCA,
			Status:          "ready",
			ProgressPercent: 100,
			Confidence:      0.58,
			RiskProfile:     "conservative",
			Horizon:         "6-36 months",
			Assets:          []string{"BTC", "USDT", "LTC"},
			Providers:       []string{"binance", "kraken", "kucoin", "bybit", "bitget", "crypto_com"},
			Description:     "Periodic bounded accumulation with explicit provider allowlists, risk limits, and per-action approval. The template is designed for paper tracking or manual execution until a deployment-owned adapter supplies balances, fills, and price controls.",
			Rules:           []StrategyRule{{ID: "dca_buy_core", Condition: "scheduled review with active provider allowlist and matching risk limit", ActionKind: ActionBuy, Asset: "BTC", QuoteAsset: "USDT", TargetWeightBps: 4500, MaxAllocation: "0.02", MaxSlippageBps: 50, Cadence: "weekly", Cooldown: "7d"}, {ID: "reserve_stable", Condition: "portfolio quote reserve below target", ActionKind: ActionBuy, Asset: "USDT", QuoteAsset: "USD", TargetWeightBps: 2000, MaxAllocation: "100", Cadence: "monthly", Cooldown: "30d"}},
			Evidence:        []StrategyEvidence{{Source: "built_in_policy", Kind: "risk_control", Claim: "Conservative templates must remain bounded by allowlists, risk limits, and explicit APPLY confirmation.", Weight: 0.9, Confidence: 0.75, ObservedAt: now}},
		},
		{
			ID:              "strategy_builtin_guarded_staking_yield",
			Name:            "Guarded staking yield",
			Kind:            StrategyKindStaking,
			Status:          "in_progress",
			ProgressPercent: 70,
			Confidence:      0.46,
			RiskProfile:     "balanced",
			Horizon:         "1-12 months",
			Assets:          []string{"ETH", "SOL", "TON"},
			Chains:          []string{"ethereum", "solana", "ton"},
			Description:     "Staking candidate that requires contract or validator allowlists, lockup review, slashing-risk review, unstaking-delay review, and external signer confirmation before any live handoff.",
			Rules:           []StrategyRule{{ID: "stake_allowed_validator", Condition: "validator or staking contract is allowlisted and slashing/lockup terms are reviewed", ActionKind: ActionStake, Asset: "ETH", MaxAllocation: "0.5", Cadence: "manual", Cooldown: "14d"}},
			Evidence:        []StrategyEvidence{{Source: "built_in_policy", Kind: "risk_control", Claim: "Staking actions are blocked unless contract allowlists and operation risk limits are present.", Weight: 0.85, Confidence: 0.7, ObservedAt: now}},
		},
		{
			ID:                 "strategy_builtin_pump_risk_watch",
			Name:               "Pump-risk watchlist and avoidance",
			Kind:               StrategyKindRiskWatch,
			Status:             "in_progress",
			ProgressPercent:    45,
			Confidence:         0.24,
			RiskProfile:        "research_only",
			Horizon:            "intraday to 7 days",
			Assets:             []string{"BTC", "USDT", "LTC", "TLT"},
			Description:        "Research-only watch strategy for indirect pump-risk indicators. It is designed for monitoring, paper analysis, and risk avoidance. Live adapter handoff is blocked by policy because pump-driven execution is high-risk and can facilitate abusive market behavior.",
			PumpPremiseSignals: []string{"abrupt social-volume acceleration without matching liquidity", "thin order book plus rising cancellation velocity", "new wallet cluster accumulation before coordinated mentions", "derivatives open-interest expansion with unstable funding", "exchange inflow anomalies before coordinated promotion"},
			Rules:              []StrategyRule{{ID: "flag_pump_risk", Condition: "two or more pump-risk indicators agree and evidence is fresh", ActionKind: ActionSell, Asset: "LTC", QuoteAsset: "USDT", MaxAllocation: "0", Cadence: "continuous_review", Cooldown: "12h"}},
			Evidence:           []StrategyEvidence{{Source: "built_in_policy", Kind: "risk_control", Claim: "Pump-risk strategies are observation-only unless independently approved as a risk-reduction action.", Weight: 1.0, Confidence: 0.55, ObservedAt: now}},
		},
		{
			ID:              "strategy_builtin_band_rebalance",
			Name:            "Risk-band rebalance",
			Kind:            StrategyKindRebalance,
			Status:          "draft",
			ProgressPercent: 60,
			Confidence:      0.41,
			RiskProfile:     "balanced",
			Horizon:         "1-6 months",
			Assets:          []string{"BTC", "ETH", "USDT"},
			Providers:       []string{"kraken", "binance", "bitget", "kucoin"},
			Description:     "Allocation-band strategy that proposes manual rebalance orders when drift exceeds configured thresholds and matching risk limits exist.",
			Rules:           []StrategyRule{{ID: "rebalance_band", Condition: "asset allocation drift exceeds 500 bps and spread/fee checks pass in external adapter", ActionKind: ActionSwap, Asset: "BTC", QuoteAsset: "USDT", TargetWeightBps: 5000, MaxAllocation: "0.05", MaxSlippageBps: 40, Cadence: "weekly", Cooldown: "3d"}},
			Evidence:        []StrategyEvidence{{Source: "built_in_policy", Kind: "risk_control", Claim: "Rebalance rules require external balances, fee estimates, and price-protection checks before execution.", Weight: 0.8, Confidence: 0.65, ObservedAt: now}},
		},
	}
	for index := range strategies {
		strategies[index] = normalizeStrategy(strategies[index], now)
	}
	return strategies
}

// BuildStrategyCatalog merges saved strategies with deterministic built-in templates.
func BuildStrategyCatalog(workspace Workspace, now time.Time) []TradingStrategy {
	workspace.ensure()
	items := append([]TradingStrategy{}, workspace.Strategies...)
	items = append(items, BuildBuiltInStrategyTemplates(now)...)
	for index := range items {
		items[index].ReadinessFindings = append([]PolicyFinding{}, buildStrategyReadiness(workspace, items[index])...)
	}
	sort.SliceStable(items, func(i int, j int) bool {
		if items[i].Status != items[j].Status {
			return strategyStatusRank(items[i].Status) < strategyStatusRank(items[j].Status)
		}
		return items[i].Name < items[j].Name
	})
	return items
}

// UpsertStrategy creates or updates a user-defined non-secret strategy proposal.
func (s *Store) UpsertStrategy(strategy TradingStrategy) (TradingStrategy, error) {
	if s == nil {
		return TradingStrategy{}, errors.New("crypto store is disabled")
	}
	if strategyContainsRawSecret(strategy) {
		return TradingStrategy{}, errors.New("raw private keys, seed phrases, and exchange secrets must not be stored in strategies")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return TradingStrategy{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	stored := normalizeStrategy(strategy, now)
	if stored.Name == "" || stored.Kind == "" {
		return TradingStrategy{}, errors.New("strategy name and kind are required")
	}
	idx := findStrategyIndex(workspace.Strategies, stored.ID)
	if idx >= 0 {
		stored.CreatedAt = workspace.Strategies[idx].CreatedAt
		workspace.Strategies[idx] = stored
	} else {
		if len(workspace.Strategies) >= 200 {
			return TradingStrategy{}, errors.New("strategy limit reached")
		}
		workspace.Strategies = append([]TradingStrategy{stored}, workspace.Strategies...)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return TradingStrategy{}, err
	}
	return stored, nil
}

// DeleteStrategy removes a user-defined strategy; built-in templates are not persisted and cannot be deleted.
func (s *Store) DeleteStrategy(id string) (bool, error) {
	if s == nil {
		return false, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	id = strings.TrimSpace(id)
	idx := findStrategyIndex(workspace.Strategies, id)
	if idx < 0 {
		return false, nil
	}
	workspace.Strategies = append(workspace.Strategies[:idx], workspace.Strategies[idx+1:]...)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return false, err
	}
	return true, nil
}

// PlanStrategyApplication validates and optionally stores a strategy application preview.
func (s *Store) PlanStrategyApplication(request StrategyApplicationRequest) (StrategyApplicationPreview, *StrategyApplicationRecord, error) {
	if s == nil {
		return StrategyApplicationPreview{}, nil, errors.New("crypto store is disabled")
	}
	if strategyApplicationContainsRawSecret(request) {
		return StrategyApplicationPreview{}, nil, errors.New("raw private keys, seed phrases, and exchange secrets must not be submitted to strategy applications")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return StrategyApplicationPreview{}, nil, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	request = normalizeStrategyApplicationRequest(request)
	strategy, ok := findStrategy(BuildStrategyCatalog(workspace, now), request.StrategyID)
	if !ok {
		return StrategyApplicationPreview{}, nil, fmt.Errorf("strategy %q not found", request.StrategyID)
	}
	preview := buildStrategyApplicationPreview(workspace, strategy, request, now)
	preview.Allowed = !hasBlocker(preview.Findings)
	preview.PayloadDigestSHA256 = digestStrategyApplicationPreview(preview)
	if !preview.Allowed {
		return preview, nil, errors.New("strategy application failed policy gates")
	}
	if request.DryRun {
		return preview, nil, nil
	}
	if len(workspace.StrategyApplications) >= 1000 {
		return preview, nil, errors.New("strategy application limit reached")
	}
	status := "prepared"
	if request.Mode == StrategyModePaper {
		status = "paper"
	}
	record := StrategyApplicationRecord{ID: stableID("strategy_app", preview.PayloadDigestSHA256, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, Status: status, Preview: preview, Actor: bounded(request.Actor, 80), Note: bounded(request.Note, 500), AuthReference: normalizeReference(request.AuthReference)}
	workspace.StrategyApplications = append([]StrategyApplicationRecord{record}, workspace.StrategyApplications...)
	if len(workspace.StrategyApplications) > 1000 {
		workspace.StrategyApplications = workspace.StrategyApplications[:1000]
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return preview, nil, err
	}
	return preview, &record, nil
}

func buildStrategyReadiness(workspace Workspace, strategy TradingStrategy) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 6)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if strategy.ProgressPercent < 75 {
		add("warning", "strategy_incomplete", "Strategy is not fully specified; keep it in paper or manual-review mode.")
	}
	if strategy.Kind == StrategyKindRiskWatch {
		add("blocker", "pump_risk_live_blocked", "Pump-risk strategies are research and risk-avoidance tools; live adapter handoff is blocked by local policy.")
	}
	if len(workspace.ExchangeAccounts) == 0 && strategyNeedsExchange(strategy) {
		add("warning", "exchange_connector_absent", "No exchange connector is registered for exchange-backed rules.")
	}
	if len(workspace.Wallets) == 0 && strategyNeedsWallet(strategy) {
		add("warning", "wallet_absent", "No wallet is registered for wallet-backed staking or contract rules.")
	}
	if len(workspace.RiskLimits) == 0 {
		add("warning", "risk_limits_absent", "No active risk limits are configured; non-dry-run application will be blocked.")
	}
	if len(workspace.Allowlists) == 0 {
		add("warning", "allowlists_absent", "No active allowlists are configured; non-dry-run application will be blocked.")
	}
	return findings
}

func buildStrategyApplicationPreview(workspace Workspace, strategy TradingStrategy, request StrategyApplicationRequest, now time.Time) StrategyApplicationPreview {
	findings := make([]PolicyFinding, 0, 12)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.Mode == "" {
		add("blocker", "strategy_mode_required", "Strategy application mode is required.")
	} else if !strategyModeSupported(request.Mode) {
		add("blocker", "strategy_mode_invalid", "Strategy application mode must be paper, manual_approval, or adapter_handoff.")
	}
	if strategy.Kind == StrategyKindRiskWatch && request.Mode == StrategyModeAdapterHandoff {
		add("blocker", "pump_risk_live_blocked", "Pump-risk watch strategies cannot be applied in adapter_handoff mode.")
	}
	if strategy.Status == "disabled" || strategy.Status == "rejected" {
		add("blocker", "strategy_not_active", "Disabled or rejected strategies cannot be applied.")
	}
	if !request.DryRun && request.Mode != StrategyModePaper {
		if !request.TermsAccepted {
			add("blocker", "terms_not_accepted", "Non-dry-run strategy application requires strategy, provider, chain, and deployment terms acceptance.")
		}
		if !request.Confirmed {
			add("blocker", "confirmation_required", "Non-dry-run strategy application requires explicit final confirmation.")
		}
		if request.ConfirmationPhrase != ConfirmationPhrase {
			add("blocker", "confirmation_phrase_required", "Type APPLY before a non-dry-run strategy application can be recorded.")
		}
	}
	if request.Mode == StrategyModeAdapterHandoff {
		if !validEndpoint(request.Endpoint) {
			add("blocker", "adapter_endpoint_invalid", "Adapter handoff requires an HTTPS or loopback HTTP endpoint.")
		}
		if !validReference(request.AuthReference) {
			add("blocker", "adapter_auth_reference_required", "Adapter handoff requires a non-secret auth_reference in env:NAME form.")
		}
	}
	for _, scope := range []string{"strategy.apply", "risk.manage"} {
		if !contains(request.GrantedScopes, scope) && request.Mode != StrategyModePaper {
			add("blocker", "scope_missing", "Missing required scope: "+scope)
		}
	}
	if request.MaxAllocation != "" {
		if value, ok := parseDecimalAmount(request.MaxAllocation); !ok || value.Sign() <= 0 {
			add("blocker", "max_allocation_invalid", "max_allocation must be a positive decimal string.")
		}
	}
	if request.PAMMCoefficient != "" {
		if value, ok := parseDecimalAmount(request.PAMMCoefficient); !ok || value.Sign() < 0 {
			add("blocker", "pamm_coefficient_invalid", "pamm_coefficient must be a non-negative decimal string.")
		}
	}
	if request.LAMMCoefficient != "" {
		if value, ok := parseDecimalAmount(request.LAMMCoefficient); !ok || value.Sign() < 0 {
			add("blocker", "lamm_coefficient_invalid", "lamm_coefficient must be a non-negative decimal string.")
		}
	}
	for _, finding := range buildStrategyReadiness(workspace, strategy) {
		if finding.Severity == "blocker" && request.Mode == StrategyModePaper {
			finding.Severity = "warning"
		}
		findings = append(findings, finding)
	}
	assets := filterAssets(strategy.Assets, request.Assets)
	providers := filterProviders(strategy.Providers, request.Providers)
	planned := buildStrategyPlannedActions(strategy, request, assets, providers)
	if len(planned) == 0 {
		add("warning", "no_planned_actions", "No action templates matched the selected strategy scope.")
	}
	return StrategyApplicationPreview{GeneratedAt: now, Mode: request.Mode, StrategyID: strategy.ID, StrategyName: strategy.Name, Assets: assets, Providers: providers, Findings: findings, Checklist: []string{"strategy stays paper-only unless explicit APPLY and non-paper mode are selected", "every generated order still passes normal crypto action allowlists and risk limits", "adapter must verify balances, prices, fees, nonces, symbol mapping, and regional eligibility", "pump-risk strategies are for observation and risk avoidance, not market manipulation", "Manax stores no raw seed phrase, private key, or exchange secret"}, PlannedActions: planned, SimulatedPNL: StrategyPNL{Currency: "USDT", Realized: "0", Unrealized: "0", Drawdown: "0", Profit: "0", Loss: "0", UpdatedAt: now}, Explanation: "Strategy applications create a policy-gated plan and paper/PnL shell. They do not guarantee returns and do not bypass the normal per-action crypto safety gates."}
}

func buildStrategyPlannedActions(strategy TradingStrategy, request StrategyApplicationRequest, assets []string, providers []string) []ActionRequest {
	planned := make([]ActionRequest, 0, len(strategy.Rules))
	accountID := ""
	if len(request.ExchangeAccountIDs) > 0 {
		accountID = request.ExchangeAccountIDs[0]
	}
	walletID := ""
	if len(request.WalletIDs) > 0 {
		walletID = request.WalletIDs[0]
	}
	provider := ""
	if len(providers) > 0 {
		provider = providers[0]
	}
	for _, rule := range strategy.Rules {
		if !containsAsset(assets, rule.Asset) && rule.Asset != "" {
			continue
		}
		action := ActionRequest{Kind: rule.ActionKind, Executor: ExecutorLocalOutbox, Provider: provider, ExchangeAccountID: accountID, WalletID: walletID, Asset: rule.Asset, QuoteAsset: rule.QuoteAsset, Amount: firstNonEmpty(rule.MaxAllocation, request.MaxAllocation, "0"), SlippageBps: rule.MaxSlippageBps, GrantedScopes: append([]string{}, request.GrantedScopes...), TermsAccepted: false, Confirmed: false, DryRun: true, Actor: bounded(request.Actor, 80), Note: bounded("planned by strategy "+strategy.ID+": "+rule.ID, 500)}
		if strategy.Kind == StrategyKindStaking && len(strategy.Chains) > 0 {
			action.Chain = strategy.Chains[0]
		}
		planned = append(planned, action)
	}
	return planned
}

func normalizeStrategy(strategy TradingStrategy, now time.Time) TradingStrategy {
	strategy.ID = strings.TrimSpace(strategy.ID)
	strategy.Name = bounded(strategy.Name, 160)
	strategy.Kind = normalizeStrategyKind(strategy.Kind)
	strategy.Status = normalizeStrategyStatus(strategy.Status)
	if strategy.ProgressPercent < 0 {
		strategy.ProgressPercent = 0
	}
	if strategy.ProgressPercent > 100 {
		strategy.ProgressPercent = 100
	}
	if strategy.Confidence < 0 {
		strategy.Confidence = 0
	}
	if strategy.Confidence > 1 {
		strategy.Confidence = 1
	}
	strategy.RiskProfile = normalizeToken(firstNonEmpty(strategy.RiskProfile, "balanced"))
	strategy.Horizon = bounded(strategy.Horizon, 120)
	strategy.Assets = normalizeAssets(strategy.Assets)
	strategy.Providers = normalizeProviders(strategy.Providers)
	strategy.Chains = normalizeTokens(strategy.Chains)
	strategy.Description = bounded(strategy.Description, 1000)
	strategy.PumpPremiseSignals = normalizeBoundedList(strategy.PumpPremiseSignals, 12, 200)
	strategy.Rules = normalizeStrategyRules(strategy.Rules)
	strategy.Evidence = normalizeStrategyEvidence(strategy.Evidence, now)
	strategy.Notes = bounded(strategy.Notes, 500)
	if strategy.ID == "" {
		strategy.ID = stableID("strategy", strategy.Name, strategy.Kind, strings.Join(strategy.Assets, ","))
	}
	if strategy.CreatedAt.IsZero() {
		strategy.CreatedAt = now
	}
	strategy.UpdatedAt = now
	strategy.FingerprintSHA256 = digestStrings(strategy.Name, strategy.Kind, strings.Join(strategy.Assets, ","), strategy.Description)
	return strategy
}

func normalizeStrategyRules(rules []StrategyRule) []StrategyRule {
	out := make([]StrategyRule, 0, len(rules))
	for _, rule := range rules {
		rule.ID = strings.TrimSpace(rule.ID)
		rule.Condition = bounded(rule.Condition, 400)
		rule.ActionKind = strings.ToLower(strings.TrimSpace(rule.ActionKind))
		rule.Asset = normalizeAsset(rule.Asset)
		rule.QuoteAsset = normalizeAsset(rule.QuoteAsset)
		if rule.TargetWeightBps < 0 {
			rule.TargetWeightBps = 0
		}
		if rule.TargetWeightBps > 10000 {
			rule.TargetWeightBps = 10000
		}
		rule.MaxAllocation = bounded(rule.MaxAllocation, 80)
		if rule.MaxSlippageBps < 0 {
			rule.MaxSlippageBps = 0
		}
		if rule.MaxSlippageBps > 10000 {
			rule.MaxSlippageBps = 10000
		}
		rule.Cadence = bounded(rule.Cadence, 80)
		rule.Cooldown = bounded(rule.Cooldown, 80)
		if rule.ID == "" {
			rule.ID = stableID("rule", rule.Condition, rule.ActionKind, rule.Asset, rule.QuoteAsset)
		}
		if rule.ActionKind == "" || !actionSupported(rule.ActionKind) {
			continue
		}
		out = append(out, rule)
	}
	return out
}

func normalizeStrategyEvidence(evidence []StrategyEvidence, now time.Time) []StrategyEvidence {
	out := make([]StrategyEvidence, 0, len(evidence))
	for _, item := range evidence {
		item.Source = bounded(item.Source, 160)
		item.Kind = normalizeToken(item.Kind)
		item.Claim = bounded(item.Claim, 600)
		if item.Weight < 0 {
			item.Weight = 0
		}
		if item.Weight > 1 {
			item.Weight = 1
		}
		if item.Confidence < 0 {
			item.Confidence = 0
		}
		if item.Confidence > 1 {
			item.Confidence = 1
		}
		if item.ObservedAt.IsZero() {
			item.ObservedAt = now
		}
		item.Reference = bounded(item.Reference, 240)
		if item.Source == "" && item.Claim == "" {
			continue
		}
		out = append(out, item)
	}
	return out
}

func normalizeStrategyApplicationRequest(request StrategyApplicationRequest) StrategyApplicationRequest {
	request.StrategyID = strings.TrimSpace(request.StrategyID)
	request.Mode = strings.ToLower(strings.TrimSpace(request.Mode))
	if request.Mode == "" {
		request.Mode = StrategyModePaper
	}
	request.ExchangeAccountIDs = normalizeIDs(request.ExchangeAccountIDs)
	request.WalletIDs = normalizeIDs(request.WalletIDs)
	request.Providers = normalizeProviders(request.Providers)
	request.Assets = normalizeAssets(request.Assets)
	request.PAMMCoefficient = bounded(request.PAMMCoefficient, 80)
	request.LAMMCoefficient = bounded(request.LAMMCoefficient, 80)
	request.MaxAllocation = bounded(request.MaxAllocation, 80)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Endpoint = strings.TrimSpace(request.Endpoint)
	request.AuthReference = normalizeReference(request.AuthReference)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

func digestStrategyApplicationPreview(preview StrategyApplicationPreview) string {
	return digestStrings(preview.Mode, preview.StrategyID, strings.Join(preview.Assets, ","), strings.Join(preview.Providers, ","), fmt.Sprintf("%d", len(preview.PlannedActions)), preview.GeneratedAt.Format(time.RFC3339Nano))
}

func findStrategy(strategies []TradingStrategy, id string) (TradingStrategy, bool) {
	id = strings.TrimSpace(id)
	for _, strategy := range strategies {
		if strategy.ID == id {
			return strategy, true
		}
	}
	return TradingStrategy{}, false
}

func findStrategyIndex(strategies []TradingStrategy, id string) int {
	for index := range strategies {
		if strategies[index].ID == id {
			return index
		}
	}
	return -1
}

func strategyContainsRawSecret(strategy TradingStrategy) bool {
	if containsRawSecret(strategy.Name) || containsRawSecret(strategy.Description) || containsRawSecret(strategy.Notes) {
		return true
	}
	for _, evidence := range strategy.Evidence {
		if containsRawSecret(evidence.Claim) || containsRawSecret(evidence.Reference) {
			return true
		}
	}
	return false
}

func strategyApplicationContainsRawSecret(request StrategyApplicationRequest) bool {
	return containsRawSecret(request.AuthReference) || containsRawSecret(request.Note)
}

func normalizeStrategyKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case StrategyKindDCA, StrategyKindStaking, StrategyKindRiskWatch, StrategyKindRebalance:
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return StrategyKindDCA
	}
}

func normalizeStrategyStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "draft", "in_progress", "ready", "disabled", "rejected":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "draft"
	}
}

func strategyStatusRank(status string) int {
	switch status {
	case "ready":
		return 0
	case "in_progress":
		return 1
	case "draft":
		return 2
	default:
		return 3
	}
}

func strategyModeSupported(mode string) bool {
	switch mode {
	case StrategyModePaper, StrategyModeManualApproval, StrategyModeAdapterHandoff:
		return true
	default:
		return false
	}
}

func strategyNeedsExchange(strategy TradingStrategy) bool {
	for _, rule := range strategy.Rules {
		if rule.ActionKind == ActionBuy || rule.ActionKind == ActionSell || rule.ActionKind == ActionSwap {
			return true
		}
	}
	return false
}

func strategyNeedsWallet(strategy TradingStrategy) bool {
	for _, rule := range strategy.Rules {
		if rule.ActionKind == ActionStake || rule.ActionKind == ActionUnstake || rule.ActionKind == ActionContractCall || rule.ActionKind == ActionTransfer {
			return true
		}
	}
	return false
}

func filterAssets(defaults []string, selected []string) []string {
	if len(selected) == 0 {
		return append([]string{}, defaults...)
	}
	allowed := map[string]struct{}{}
	for _, asset := range defaults {
		allowed[normalizeAsset(asset)] = struct{}{}
	}
	out := make([]string, 0, len(selected))
	for _, asset := range normalizeAssets(selected) {
		if _, ok := allowed[asset]; ok || len(allowed) == 0 {
			out = append(out, asset)
		}
	}
	return out
}

func filterProviders(defaults []string, selected []string) []string {
	if len(selected) == 0 {
		return append([]string{}, defaults...)
	}
	allowed := map[string]struct{}{}
	for _, provider := range defaults {
		allowed[normalizeProvider(provider)] = struct{}{}
	}
	out := make([]string, 0, len(selected))
	for _, provider := range normalizeProviders(selected) {
		if _, ok := allowed[provider]; ok || len(allowed) == 0 {
			out = append(out, provider)
		}
	}
	return out
}

func containsAsset(assets []string, expected string) bool {
	expected = normalizeAsset(expected)
	for _, asset := range assets {
		if normalizeAsset(asset) == expected {
			return true
		}
	}
	return false
}

func normalizeAssets(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeAsset(value)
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

func normalizeProviders(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeProvider(value)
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

func normalizeTokens(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeToken(value)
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

func normalizeIDs(values []string) []string {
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
		out = append(out, bounded(value, 120))
	}
	return out
}

func normalizeBoundedList(values []string, maxItems int, maxLength int) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = bounded(value, maxLength)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
		if maxItems > 0 && len(out) >= maxItems {
			break
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
