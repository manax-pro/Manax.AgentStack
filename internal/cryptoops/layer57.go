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
	// AllowlistKindRecipient approves a public recipient address for transfer or payment operations.
	AllowlistKindRecipient = "recipient"
	// AllowlistKindContract approves a smart-contract address for contract calls, staking, or unstaking.
	AllowlistKindContract = "contract"
	// AllowlistKindChain approves an entire chain for low-risk local preview operations.
	AllowlistKindChain = "chain"
	// AllowlistKindProvider approves an exchange or deployment adapter provider for guarded operations.
	AllowlistKindProvider = "provider"
)

// AllowlistEntry records an explicit non-secret approval boundary for high-risk crypto operations.
type AllowlistEntry struct {
	// ID is the stable local allowlist identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the entry was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the entry was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Kind is recipient, contract, chain, or provider.
	Kind string `json:"kind"`
	// Label is the operator-visible name used in WebUI lists.
	Label string `json:"label"`
	// Provider narrows the entry to one exchange or deployment-owned adapter when present.
	Provider string `json:"provider,omitempty"`
	// Chain narrows the entry to one blockchain network when present.
	Chain string `json:"chain,omitempty"`
	// Address is the public recipient or contract address for address-scoped entries.
	Address string `json:"address,omitempty"`
	// Asset narrows the entry to a token or asset symbol when present.
	Asset string `json:"asset,omitempty"`
	// OperationKinds narrows the entry to specific action kinds when non-empty.
	OperationKinds []string `json:"operation_kinds,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// Notes stores bounded non-secret operator context for reviewers.
	Notes string `json:"notes,omitempty"`
	// FingerprintSHA256 is a deterministic duplicate-detection fingerprint.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
}

// RiskLimit stores a deterministic upper bound for a class of crypto operations.
type RiskLimit struct {
	// ID is the stable local risk-limit identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the risk limit was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the risk limit was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Label is the operator-visible risk-limit name.
	Label string `json:"label"`
	// ActionKind narrows the limit to buy, sell, swap, transfer, stake, unstake, or contract_call.
	ActionKind string `json:"action_kind,omitempty"`
	// Provider narrows the limit to one exchange or adapter provider.
	Provider string `json:"provider,omitempty"`
	// Chain narrows the limit to one blockchain network.
	Chain string `json:"chain,omitempty"`
	// Asset narrows the limit to one base asset or token symbol.
	Asset string `json:"asset,omitempty"`
	// MaxAmount is a decimal string upper bound evaluated without floating-point arithmetic.
	MaxAmount string `json:"max_amount,omitempty"`
	// MaxSlippageBps caps slippage in basis points for swap-like operations.
	MaxSlippageBps int `json:"max_slippage_bps,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// Notes stores bounded non-secret rationale or approval context.
	Notes string `json:"notes,omitempty"`
	// FingerprintSHA256 is a deterministic duplicate-detection fingerprint.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
}

// ConnectorEndpointSpec describes one normalized connector capability expected from a deployment-owned adapter.
type ConnectorEndpointSpec struct {
	// Capability is the stable normalized capability key.
	Capability string `json:"capability"`
	// Method is the HTTP method expected at the deployment-owned adapter boundary.
	Method string `json:"method"`
	// PathTemplate is the normalized adapter path template, not a provider-specific public API URL.
	PathTemplate string `json:"path_template"`
	// RequiredScopes lists Manax scopes required before this capability can be called.
	RequiredScopes []string `json:"required_scopes"`
	// Notes explains provider-specific checks that remain the responsibility of the adapter.
	Notes []string `json:"notes,omitempty"`
}

// ConnectorImplementationSpec describes the exchange connector contract Manax expects without storing raw credentials.
type ConnectorImplementationSpec struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// DisplayName is the human-readable exchange name.
	DisplayName string `json:"display_name"`
	// CredentialReferences lists non-secret env: reference names required by the adapter.
	CredentialReferences []string `json:"credential_references"`
	// AuthModel summarizes the signing model the deployment-owned adapter must implement.
	AuthModel string `json:"auth_model"`
	// SupportedAssets lists operator-facing assets that Manax exposes by default for the provider.
	SupportedAssets []string `json:"supported_assets"`
	// SupportedActions lists operation families exposed by the connector.
	SupportedActions []string `json:"supported_actions"`
	// Endpoints lists normalized adapter capabilities.
	Endpoints []ConnectorEndpointSpec `json:"endpoints"`
	// LiveAdapterStatus states why this package does or does not submit directly to provider APIs.
	LiveAdapterStatus string `json:"live_adapter_status"`
	// SafetyNotes lists invariant controls that apply before live execution.
	SafetyNotes []string `json:"safety_notes"`
}

// ConnectorReadiness describes whether one registered exchange account has enough non-secret metadata for adapter handoff.
type ConnectorReadiness struct {
	// AccountID is the local exchange-account identifier.
	AccountID string `json:"account_id"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// Ready reports whether the local metadata passes static readiness checks.
	Ready bool `json:"ready"`
	// Blockers lists missing local prerequisites.
	Blockers []string `json:"blockers,omitempty"`
	// Warnings lists non-blocking constraints that should be reviewed before execution.
	Warnings []string `json:"warnings,omitempty"`
}

// BuildConnectorImplementationSpecs returns provider-neutral connector contracts for all exchange providers.
func BuildConnectorImplementationSpecs() []ConnectorImplementationSpec {
	providers := ConnectorsManifest()
	specs := make([]ConnectorImplementationSpec, 0, len(providers))
	for _, provider := range providers {
		specs = append(specs, ConnectorImplementationSpec{
			Provider:             provider.Provider,
			DisplayName:          provider.DisplayName,
			CredentialReferences: provider.RequiredSecretRefs,
			AuthModel:            "deployment_adapter_signed_request",
			SupportedAssets:      []string{"BTC", "USDT", "LTC", "TLT", "ETH", "SOL", "TON"},
			SupportedActions:     append([]string{}, provider.Capabilities...),
			Endpoints:            normalizedConnectorEndpoints(provider.Capabilities),
			LiveAdapterStatus:    "external_adapter_required",
			SafetyNotes:          []string{"Manax stores only env: references and never raw exchange API secrets.", "The adapter must verify balances, symbol mapping, price bands, fees, nonces, rate limits, regional eligibility, and provider terms before submission.", "Withdrawals, transfers, staking, and contract calls require explicit allowlists and risk limits in Manax before non-dry-run handoff."},
		})
	}
	sort.Slice(specs, func(i int, j int) bool { return specs[i].Provider < specs[j].Provider })
	return specs
}

// BuildConnectorReadiness evaluates registered exchange accounts against connector metadata and local safety gates.
func BuildConnectorReadiness(workspace Workspace) []ConnectorReadiness {
	workspace.ensure()
	readiness := make([]ConnectorReadiness, 0, len(workspace.ExchangeAccounts))
	for _, account := range workspace.ExchangeAccounts {
		item := ConnectorReadiness{AccountID: account.ID, Provider: account.Provider, Ready: true}
		if account.Status != "active" {
			item.Ready = false
			item.Blockers = append(item.Blockers, "connector is not active")
		}
		if !providerSupported(account.Provider) {
			item.Ready = false
			item.Blockers = append(item.Blockers, "provider is not in the connector manifest")
		}
		if !validReference(account.APIKeyReference) || !validReference(account.SecretReference) {
			item.Ready = false
			item.Blockers = append(item.Blockers, "api_key_reference and secret_reference must be env: references")
		}
		if !account.TermsAccepted {
			item.Ready = false
			item.Blockers = append(item.Blockers, "provider terms are not accepted")
		}
		if !contains(account.Permissions, "exchange.trade") {
			item.Warnings = append(item.Warnings, "exchange.trade scope is not granted")
		}
		if !hasActiveProviderAllowlist(workspace, account.Provider) {
			item.Warnings = append(item.Warnings, "provider-level allowlist entry is absent")
		}
		if !hasAnyActiveRiskLimit(workspace, account.Provider) {
			item.Warnings = append(item.Warnings, "provider-level risk limit is absent")
		}
		readiness = append(readiness, item)
	}
	sort.Slice(readiness, func(i int, j int) bool { return readiness[i].Provider < readiness[j].Provider })
	return readiness
}

// UpsertAllowlistEntry creates or updates a crypto allowlist entry.
func (s *Store) UpsertAllowlistEntry(entry AllowlistEntry) (AllowlistEntry, error) {
	if s == nil {
		return AllowlistEntry{}, errors.New("crypto store is disabled")
	}
	if containsRawSecret(entry.Label) || containsRawSecret(entry.Notes) || containsRawSecret(entry.Address) {
		return AllowlistEntry{}, errors.New("raw seed phrases, private keys, and API secrets must not be submitted to Manax")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return AllowlistEntry{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	stored, err := normalizeAllowlistEntry(entry, now)
	if err != nil {
		return AllowlistEntry{}, err
	}
	index := findAllowlistIndex(workspace.Allowlists, stored.ID)
	if index >= 0 {
		stored.CreatedAt = workspace.Allowlists[index].CreatedAt
		workspace.Allowlists[index] = stored
	} else {
		if len(workspace.Allowlists) >= 1000 {
			return AllowlistEntry{}, errors.New("crypto allowlist limit reached")
		}
		workspace.Allowlists = append([]AllowlistEntry{stored}, workspace.Allowlists...)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return AllowlistEntry{}, err
	}
	return stored, nil
}

// DeleteAllowlistEntry removes an allowlist entry by ID.
func (s *Store) DeleteAllowlistEntry(id string) (bool, error) {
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
	index := findAllowlistIndex(workspace.Allowlists, id)
	if index < 0 {
		return false, nil
	}
	workspace.Allowlists = append(workspace.Allowlists[:index], workspace.Allowlists[index+1:]...)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return false, err
	}
	return true, nil
}

// UpsertRiskLimit creates or updates a crypto operation risk limit.
func (s *Store) UpsertRiskLimit(limit RiskLimit) (RiskLimit, error) {
	if s == nil {
		return RiskLimit{}, errors.New("crypto store is disabled")
	}
	if containsRawSecret(limit.Label) || containsRawSecret(limit.Notes) {
		return RiskLimit{}, errors.New("raw seed phrases, private keys, and API secrets must not be submitted to Manax")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return RiskLimit{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	stored, err := normalizeRiskLimit(limit, now)
	if err != nil {
		return RiskLimit{}, err
	}
	index := findRiskLimitIndex(workspace.RiskLimits, stored.ID)
	if index >= 0 {
		stored.CreatedAt = workspace.RiskLimits[index].CreatedAt
		workspace.RiskLimits[index] = stored
	} else {
		if len(workspace.RiskLimits) >= 1000 {
			return RiskLimit{}, errors.New("crypto risk-limit registry limit reached")
		}
		workspace.RiskLimits = append([]RiskLimit{stored}, workspace.RiskLimits...)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return RiskLimit{}, err
	}
	return stored, nil
}

// DeleteRiskLimit removes a risk limit by ID.
func (s *Store) DeleteRiskLimit(id string) (bool, error) {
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
	index := findRiskLimitIndex(workspace.RiskLimits, id)
	if index < 0 {
		return false, nil
	}
	workspace.RiskLimits = append(workspace.RiskLimits[:index], workspace.RiskLimits[index+1:]...)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return false, err
	}
	return true, nil
}

// evaluateLayer57OperationGuards adds allowlist and risk-limit findings to the base crypto policy.
func evaluateLayer57OperationGuards(workspace Workspace, request ActionRequest, payload ActionPayload) []PolicyFinding {
	workspace.ensure()
	findings := make([]PolicyFinding, 0, 8)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if payload.Amount != "" {
		if _, ok := parseDecimalAmount(payload.Amount); !ok {
			add("blocker", "amount_invalid", "Amount must be a plain positive decimal string.")
		}
	}
	if request.DryRun {
		if shouldRequireRecipientAllowlist(request.Kind) && !hasMatchingAllowlist(workspace, AllowlistKindRecipient, request, payload) {
			add("warning", "recipient_allowlist_recommended", "Non-dry-run transfer/payment operations require an active recipient allowlist entry.")
		}
		if shouldRequireContractAllowlist(request.Kind) && payload.ContractAddress != "" && !hasMatchingAllowlist(workspace, AllowlistKindContract, request, payload) {
			add("warning", "contract_allowlist_recommended", "Non-dry-run contract-sensitive operations require an active contract allowlist entry.")
		}
		if shouldRequireRiskLimit(request.Kind) && !hasMatchingRiskLimit(workspace, request, payload) {
			add("warning", "risk_limit_recommended", "Non-dry-run crypto operations require an active matching risk limit.")
		}
		return findings
	}
	if shouldRequireRecipientAllowlist(request.Kind) && !hasMatchingAllowlist(workspace, AllowlistKindRecipient, request, payload) {
		add("blocker", "recipient_not_allowlisted", "Non-dry-run transfer/payment operations require an active allowlist entry for the recipient address.")
	}
	if shouldRequireContractAllowlist(request.Kind) {
		if payload.ContractAddress == "" {
			add("blocker", "contract_address_required_for_allowlist", "Non-dry-run contract-sensitive operations require a contract address for allowlist matching.")
		} else if !hasMatchingAllowlist(workspace, AllowlistKindContract, request, payload) {
			add("blocker", "contract_not_allowlisted", "Non-dry-run contract-sensitive operations require an active allowlist entry for the contract address.")
		}
	}
	if shouldRequireProviderAllowlist(request.Kind) && !hasMatchingAllowlist(workspace, AllowlistKindProvider, request, payload) {
		add("blocker", "provider_not_allowlisted", "Non-dry-run exchange operations require an active provider allowlist entry.")
	}
	if shouldRequireRiskLimit(request.Kind) {
		limit, ok := bestMatchingRiskLimit(workspace, request, payload)
		if !ok {
			add("blocker", "risk_limit_required", "Non-dry-run crypto operations require an active matching risk limit.")
		} else {
			if code, message := evaluateRiskLimit(limit, request, payload); code != "" {
				add("blocker", code, message)
			}
		}
	}
	return findings
}

func normalizeAllowlistEntry(entry AllowlistEntry, now time.Time) (AllowlistEntry, error) {
	entry.ID = strings.TrimSpace(entry.ID)
	entry.Kind = strings.ToLower(strings.TrimSpace(entry.Kind))
	entry.Label = bounded(entry.Label, 120)
	entry.Provider = normalizeProvider(entry.Provider)
	entry.Chain = normalizeToken(entry.Chain)
	entry.Address = bounded(strings.TrimSpace(entry.Address), 180)
	entry.Asset = normalizeAsset(entry.Asset)
	entry.OperationKinds = normalizeActionKinds(entry.OperationKinds)
	entry.Status = normalizeStatus(entry.Status)
	entry.Notes = bounded(entry.Notes, 500)
	if entry.Kind == "" {
		return AllowlistEntry{}, errors.New("allowlist kind is required")
	}
	switch entry.Kind {
	case AllowlistKindRecipient, AllowlistKindContract:
		if entry.Address == "" || !looksLikeAddress(entry.Address) {
			return AllowlistEntry{}, fmt.Errorf("%s allowlist entries require a plausible public address", entry.Kind)
		}
	case AllowlistKindChain:
		if entry.Chain == "" {
			return AllowlistEntry{}, errors.New("chain allowlist entries require a chain")
		}
	case AllowlistKindProvider:
		if entry.Provider == "" || !providerSupported(entry.Provider) {
			return AllowlistEntry{}, errors.New("provider allowlist entries require a supported provider")
		}
	default:
		return AllowlistEntry{}, fmt.Errorf("unsupported allowlist kind %q", entry.Kind)
	}
	if entry.ID == "" {
		entry.ID = stableID("allowlist", entry.Kind, entry.Provider, entry.Chain, strings.ToLower(entry.Address), entry.Asset, strings.Join(entry.OperationKinds, ","))
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	entry.UpdatedAt = now
	entry.FingerprintSHA256 = digestStrings(entry.Kind, entry.Provider, entry.Chain, strings.ToLower(entry.Address), entry.Asset, strings.Join(entry.OperationKinds, ","))
	return entry, nil
}

func normalizeRiskLimit(limit RiskLimit, now time.Time) (RiskLimit, error) {
	limit.ID = strings.TrimSpace(limit.ID)
	limit.Label = bounded(limit.Label, 120)
	limit.ActionKind = strings.ToLower(strings.TrimSpace(limit.ActionKind))
	if limit.ActionKind != "" && !actionSupported(limit.ActionKind) {
		return RiskLimit{}, fmt.Errorf("unsupported action kind %q", limit.ActionKind)
	}
	limit.Provider = normalizeProvider(limit.Provider)
	if limit.Provider != "" && !providerSupported(limit.Provider) {
		return RiskLimit{}, fmt.Errorf("unsupported provider %q", limit.Provider)
	}
	limit.Chain = normalizeToken(limit.Chain)
	limit.Asset = normalizeAsset(limit.Asset)
	limit.MaxAmount = bounded(strings.TrimSpace(limit.MaxAmount), 80)
	if limit.MaxAmount != "" {
		if value, ok := parseDecimalAmount(limit.MaxAmount); !ok || value.Sign() <= 0 {
			return RiskLimit{}, errors.New("max_amount must be a positive decimal string")
		}
	}
	if limit.MaxSlippageBps < 0 {
		limit.MaxSlippageBps = 0
	}
	if limit.MaxSlippageBps > 10000 {
		limit.MaxSlippageBps = 10000
	}
	limit.Status = normalizeStatus(limit.Status)
	limit.Notes = bounded(limit.Notes, 500)
	if limit.ID == "" {
		limit.ID = stableID("risk", limit.ActionKind, limit.Provider, limit.Chain, limit.Asset, limit.MaxAmount, fmt.Sprintf("%d", limit.MaxSlippageBps))
	}
	if limit.CreatedAt.IsZero() {
		limit.CreatedAt = now
	}
	limit.UpdatedAt = now
	limit.FingerprintSHA256 = digestStrings(limit.ActionKind, limit.Provider, limit.Chain, limit.Asset, limit.MaxAmount, fmt.Sprintf("%d", limit.MaxSlippageBps))
	return limit, nil
}

func normalizedConnectorEndpoints(capabilities []string) []ConnectorEndpointSpec {
	base := []ConnectorEndpointSpec{{Capability: "market.candles", Method: "POST", PathTemplate: "/adapter/market/candles", RequiredScopes: []string{"market.read"}, Notes: []string{"Used for charting and pre-trade context; not a trading signal."}}, {Capability: "account.balances", Method: "POST", PathTemplate: "/adapter/account/balances", RequiredScopes: []string{"account.read"}}}
	for _, capability := range capabilities {
		switch capability {
		case ActionBuy, ActionSell, ActionSwap:
			base = append(base, ConnectorEndpointSpec{Capability: "spot.order." + capability, Method: "POST", PathTemplate: "/adapter/exchange/order", RequiredScopes: []string{"exchange.trade"}, Notes: []string{"Adapter must enforce symbol mapping, price protection, idempotency keys, and exchange rate limits."}})
		case ActionTransfer:
			base = append(base, ConnectorEndpointSpec{Capability: "wallet.withdrawal", Method: "POST", PathTemplate: "/adapter/exchange/withdrawal", RequiredScopes: []string{"exchange.withdraw"}, Notes: []string{"Adapter must enforce withdrawal allowlists and provider-specific travel-rule or compliance requirements."}})
		case ActionStake, ActionUnstake:
			base = append(base, ConnectorEndpointSpec{Capability: "staking." + capability, Method: "POST", PathTemplate: "/adapter/staking/action", RequiredScopes: []string{"defi.stake"}, Notes: []string{"Adapter must verify validator, lock period, rewards, slashing risk, and unstaking delay."}})
		}
	}
	return base
}

func evaluateRiskLimit(limit RiskLimit, request ActionRequest, payload ActionPayload) (string, string) {
	if limit.MaxAmount != "" && payload.Amount != "" {
		amount, amountOK := parseDecimalAmount(payload.Amount)
		maximum, maximumOK := parseDecimalAmount(limit.MaxAmount)
		if !amountOK || !maximumOK {
			return "amount_invalid", "Amount and max_amount must be plain positive decimal strings."
		}
		if amount.Cmp(maximum) > 0 {
			return "risk_limit_amount_exceeded", "Requested amount exceeds the active matching risk limit."
		}
	}
	if limit.MaxSlippageBps > 0 && request.SlippageBps > limit.MaxSlippageBps {
		return "risk_limit_slippage_exceeded", "Requested slippage exceeds the active matching risk limit."
	}
	return "", ""
}

func bestMatchingRiskLimit(workspace Workspace, request ActionRequest, payload ActionPayload) (RiskLimit, bool) {
	matches := make([]RiskLimit, 0, len(workspace.RiskLimits))
	for _, limit := range workspace.RiskLimits {
		if riskLimitMatches(limit, request, payload) {
			matches = append(matches, limit)
		}
	}
	if len(matches) == 0 {
		return RiskLimit{}, false
	}
	sort.Slice(matches, func(i int, j int) bool { return riskSpecificity(matches[i]) > riskSpecificity(matches[j]) })
	return matches[0], true
}

func hasMatchingRiskLimit(workspace Workspace, request ActionRequest, payload ActionPayload) bool {
	_, ok := bestMatchingRiskLimit(workspace, request, payload)
	return ok
}

func riskLimitMatches(limit RiskLimit, request ActionRequest, payload ActionPayload) bool {
	if limit.Status != "active" {
		return false
	}
	if limit.ActionKind != "" && limit.ActionKind != request.Kind {
		return false
	}
	if limit.Provider != "" && limit.Provider != payload.Provider {
		return false
	}
	if limit.Chain != "" && limit.Chain != payload.Chain {
		return false
	}
	if limit.Asset != "" && limit.Asset != payload.Asset {
		return false
	}
	return true
}

func riskSpecificity(limit RiskLimit) int {
	score := 0
	if limit.ActionKind != "" {
		score += 8
	}
	if limit.Provider != "" {
		score += 4
	}
	if limit.Chain != "" {
		score += 2
	}
	if limit.Asset != "" {
		score++
	}
	return score
}

func hasMatchingAllowlist(workspace Workspace, kind string, request ActionRequest, payload ActionPayload) bool {
	for _, entry := range workspace.Allowlists {
		if allowlistMatches(entry, kind, request, payload) {
			return true
		}
	}
	return false
}

func allowlistMatches(entry AllowlistEntry, kind string, request ActionRequest, payload ActionPayload) bool {
	if entry.Status != "active" || entry.Kind != kind {
		return false
	}
	if len(entry.OperationKinds) > 0 && !contains(entry.OperationKinds, request.Kind) {
		return false
	}
	if entry.Provider != "" && entry.Provider != payload.Provider {
		return false
	}
	if entry.Chain != "" && entry.Chain != payload.Chain {
		return false
	}
	if entry.Asset != "" && entry.Asset != payload.Asset {
		return false
	}
	switch kind {
	case AllowlistKindRecipient:
		return strings.EqualFold(entry.Address, payload.RecipientAddress)
	case AllowlistKindContract:
		return strings.EqualFold(entry.Address, payload.ContractAddress)
	case AllowlistKindProvider:
		return entry.Provider != "" && entry.Provider == payload.Provider
	case AllowlistKindChain:
		return entry.Chain != "" && entry.Chain == payload.Chain
	default:
		return false
	}
}

func hasActiveProviderAllowlist(workspace Workspace, provider string) bool {
	for _, entry := range workspace.Allowlists {
		if entry.Status == "active" && entry.Kind == AllowlistKindProvider && entry.Provider == provider {
			return true
		}
	}
	return false
}

func hasAnyActiveRiskLimit(workspace Workspace, provider string) bool {
	for _, limit := range workspace.RiskLimits {
		if limit.Status == "active" && (limit.Provider == "" || limit.Provider == provider) {
			return true
		}
	}
	return false
}

func shouldRequireRecipientAllowlist(kind string) bool {
	return kind == ActionTransfer
}

func shouldRequireContractAllowlist(kind string) bool {
	return kind == ActionContractCall || kind == ActionStake || kind == ActionUnstake
}

func shouldRequireProviderAllowlist(kind string) bool {
	return kind == ActionBuy || kind == ActionSell || kind == ActionSwap
}

func shouldRequireRiskLimit(kind string) bool {
	switch kind {
	case ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake, ActionUnstake:
		return true
	default:
		return false
	}
}

func normalizeActionKinds(values []string) []string {
	items := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" || !actionSupported(value) {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		items = append(items, value)
	}
	sort.Strings(items)
	return items
}

func parseDecimalAmount(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "-") || strings.ContainsAny(value, ",_") {
		return nil, false
	}
	rat, ok := new(big.Rat).SetString(value)
	if !ok || rat.Sign() <= 0 {
		return nil, false
	}
	return rat, true
}

func findAllowlistIndex(entries []AllowlistEntry, id string) int {
	for index, entry := range entries {
		if entry.ID == id {
			return index
		}
	}
	return -1
}

func findRiskLimitIndex(entries []RiskLimit, id string) int {
	for index, entry := range entries {
		if entry.ID == id {
			return index
		}
	}
	return -1
}
