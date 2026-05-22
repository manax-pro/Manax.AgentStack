package cryptoops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// CurrentWorkspaceVersion is the on-disk schema version for crypto operations state.
	CurrentWorkspaceVersion = 14
	// WalletKindWatchOnly tracks a public address without signing authority.
	WalletKindWatchOnly = "watch_only"
	// WalletKindWalletConnect tracks a browser-mediated WalletConnect style session.
	WalletKindWalletConnect = "walletconnect"
	// WalletKindHardware tracks a hardware-wallet or external signer connection.
	WalletKindHardware = "hardware"
	// WalletKindSecretReference tracks a deployment-owned secret reference without storing raw private material.
	WalletKindSecretReference = "secret_reference"
	// ExecutorLocalOutbox records an approved action locally without external dispatch.
	ExecutorLocalOutbox = "local_outbox"
	// ExecutorWebhook sends an approved provider-neutral action to a deployment-owned trading or wallet adapter.
	ExecutorWebhook = "webhook"
	// ConfirmationPhrase is the final explicit operator confirmation for non-dry-run crypto operations.
	ConfirmationPhrase = "APPLY"
)

const (
	// ActionBuy represents an exchange-backed purchase plan.
	ActionBuy = "buy"
	// ActionSell represents an exchange-backed sale plan.
	ActionSell = "sell"
	// ActionSwap represents an exchange or on-chain swap plan.
	ActionSwap = "swap"
	// ActionTransfer represents an on-chain transfer or payment plan.
	ActionTransfer = "transfer"
	// ActionStake represents a staking or delegation plan.
	ActionStake = "stake"
	// ActionUnstake represents an unstaking or undelegation plan.
	ActionUnstake = "unstake"
	// ActionContractCall represents a smart-contract call plan.
	ActionContractCall = "contract_call"
)

var (
	// rawSecretPattern detects secret-bearing request keys that must never be accepted by the local API.
	rawSecretPattern = regexp.MustCompile(`(?i)(seed|mnemonic|private[_ -]?key|secret[_ -]?phrase)`)
	// evmAddressPattern validates common EVM-style hex addresses.
	evmAddressPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{40}$`)
	// btcLikeAddressPattern accepts conservative BTC/LTC-style base58/bech32 addresses for preview gating.
	btcLikeAddressPattern = regexp.MustCompile(`(?i)^(bc1|ltc1|[13LM])[a-z0-9]{20,90}$`)
	// envReferencePattern restricts environment secret references to variable handles rather than secret values.
	envReferencePattern = regexp.MustCompile(`^env:[A-Za-z_][A-Za-z0-9_]*$`)
	// vaultReferencePattern accepts local encrypted-vault references without exposing plaintext values.
	vaultReferencePattern = regexp.MustCompile(`^vault:[A-Za-z0-9_][A-Za-z0-9_.-]{2,96}$`)
)

// Store persists wallet metadata, exchange connector metadata, and locally approved crypto operation plans.
type Store struct {
	// path is the private JSON workspace file used by the Manax crypto operations control plane.
	path string
	// maxWallets caps stored wallet records to prevent unbounded local state growth.
	maxWallets int
	// maxActions caps stored operation records to prevent accidental automation loops.
	maxActions int
	// mu serializes load-modify-save sequences on the JSON workspace file.
	mu sync.Mutex
}

// NewStore creates a crypto operations store backed by a private JSON workspace file.
func NewStore(path string, maxWallets int, maxActions int) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("crypto workspace path is required")
	}
	if maxWallets <= 0 {
		maxWallets = 200
	}
	if maxActions <= 0 {
		maxActions = 2000
	}
	return &Store{path: path, maxWallets: maxWallets, maxActions: maxActions}, nil
}

// Path returns the private workspace path used by this store.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Workspace contains non-secret crypto wallet, connector, and operation metadata.
type Workspace struct {
	// Version is the on-disk schema version.
	Version int `json:"version"`
	// CreatedAt is the first time the workspace was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the last time the workspace was modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Wallets lists connected or registered wallets without raw private keys or seed phrases.
	Wallets []WalletConnection `json:"wallets"`
	// ExchangeAccounts lists exchange connector registrations using non-secret credential references only.
	ExchangeAccounts []ExchangeAccount `json:"exchange_accounts"`
	// Actions lists previewed, queued, prepared, or dispatched crypto operation records.
	Actions []ActionRecord `json:"actions"`
	// Allowlists contains explicit recipients, contracts, chains, and providers approved for non-dry-run operations.
	Allowlists []AllowlistEntry `json:"allowlists"`
	// RiskLimits contains per-provider, per-chain, per-asset, and per-operation safety caps.
	RiskLimits []RiskLimit `json:"risk_limits"`
	// Strategies contains user-authored non-secret trading, staking, and allocation strategy proposals.
	Strategies []TradingStrategy `json:"strategies"`
	// StrategyApplications stores paper, manual-review, or adapter-handoff strategy application records.
	StrategyApplications []StrategyApplicationRecord `json:"strategy_applications"`
	// StrategyEvents stores non-secret execution events and adapter-reported PnL for strategy applications.
	StrategyEvents []StrategyExecutionEvent `json:"strategy_events"`
	// ExchangeOrderIntents stores no-secret exchange order intents that passed local review without external dispatch.
	ExchangeOrderIntents []ExchangeOrderIntentRecord `json:"exchange_order_intents,omitempty"`
	// LiveExchangeOrderExecutions stores no-secret live exchange execution previews, submissions, and provider response digests.
	LiveExchangeOrderExecutions []LiveExchangeOrderExecutionRecord `json:"live_exchange_order_executions,omitempty"`
	// LiveExchangeOrderReconciliations stores no-secret status, cancel, and replace reconciliation events for submitted live orders.
	LiveExchangeOrderReconciliations []LiveExchangeOrderReconciliationRecord `json:"live_exchange_order_reconciliations,omitempty"`
	// PortfolioStates stores no-secret portfolio snapshots used by the auto-trading safety kernel.
	PortfolioStates []PortfolioState `json:"portfolio_states,omitempty"`
	// AutoTradingRuns stores no-secret state-machine reports for paper, manual, and live strategy scheduling passes.
	AutoTradingRuns []AutoTradingRunRecord `json:"auto_trading_runs,omitempty"`
	// SymbolMetadata stores operator-supplied exchange metadata used to enrich auto-trading precision, fee, rate-limit, and mark-price models.
	SymbolMetadata []SymbolMetadataRecord `json:"symbol_metadata,omitempty"`
	// ProviderAccountSnapshots stores no-secret read-only provider balance and fill snapshots for portfolio reconciliation.
	ProviderAccountSnapshots []ProviderAccountSnapshot `json:"provider_account_snapshots,omitempty"`
	// ProviderPnLAttributions stores deduplicated realized cash-flow rows derived from provider fills.
	ProviderPnLAttributions []ProviderPnLAttributionRecord `json:"provider_pnl_attributions,omitempty"`
	// FinancialOperations stores no-secret payment, remittance, subscription, crypto-trade, staking, and exchange ledger rows.
	FinancialOperations []FinancialOperationRecord `json:"financial_operations,omitempty"`
	// PortfolioCashFlows stores no-secret deposits, withdrawals, transfers, staking rewards, airdrops, rebates, and fee adjustments.
	PortfolioCashFlows []PortfolioCashFlowRecord `json:"portfolio_cash_flows,omitempty"`
	// DeploymentAdapterContracts stores no-secret deployment-owned contracts for live payment, exchange, withdrawal, staking, and signer handoff adapters.
	DeploymentAdapterContracts []DeploymentAdapterContract `json:"deployment_adapter_contracts,omitempty"`
	// OpeningBalances stores operator-imported accounting baselines used by reconciliation and tax-lot export reports.
	OpeningBalances []OpeningBalanceRecord `json:"opening_balances,omitempty"`
	// LiveDirectDispatches stores no-secret evidence for direct provider request previews and optional HTTP submissions.
	LiveDirectDispatches []LiveDirectDispatchRecord `json:"live_direct_dispatches,omitempty"`
	// ProviderRecordedFixtures stores redacted provider request/response fixtures used to verify schema drift before live execution.
	ProviderRecordedFixtures []ProviderRecordedFixtureRecord `json:"provider_recorded_fixtures,omitempty"`
	// ProviderLifecycleEvents stores webhook, settlement, refund, dispute, chargeback, payout, and reconciliation events.
	ProviderLifecycleEvents []ProviderLifecycleEventRecord `json:"provider_lifecycle_events,omitempty"`
	// WalletBroadcastPolicies stores chain-specific signer, gas, nonce, simulation, and broadcast controls for external wallet bridges.
	WalletBroadcastPolicies []WalletBroadcastPolicyRecord `json:"wallet_broadcast_policies,omitempty"`
	// ProviderWebhookVerifications stores no-secret signature or sidecar verification evidence for provider callbacks.
	ProviderWebhookVerifications []ProviderWebhookVerificationRecord `json:"provider_webhook_verifications,omitempty"`
	// WalletBridgeDispatches stores no-secret simulation, signing, and broadcast handoff evidence for wallet bridges.
	WalletBridgeDispatches []WalletBridgeDispatchRecord `json:"wallet_bridge_dispatches,omitempty"`
	// ProviderFixtureCaptureRuns stores no-secret results from governed live or sandbox fixture capture passes.
	ProviderFixtureCaptureRuns []ProviderFixtureCaptureRunRecord `json:"provider_fixture_capture_runs,omitempty"`
	// ProviderWebhookVerifierBridgeDispatches stores no-secret evidence for provider-specific webhook verifier bridge calls.
	ProviderWebhookVerifierBridgeDispatches []ProviderWebhookVerifierBridgeDispatchRecord `json:"provider_webhook_verifier_bridge_dispatches,omitempty"`
	// ProviderSchemaPacks stores deployment-reviewed provider API family/version schema evidence without provider credentials.
	ProviderSchemaPacks []ProviderSchemaPackRecord `json:"provider_schema_packs,omitempty"`
	// ProviderTermsRegionPacks stores deployment-owned terms, region, KYC, sanctions, merchant-category, and custody review evidence.
	ProviderTermsRegionPacks []ProviderTermsRegionPackRecord `json:"provider_terms_region_packs,omitempty"`
}

// Summary returns compact counters for WebUI status panels.
func (w Workspace) Summary() map[string]any {
	connectors := make(map[string]int)
	walletKinds := make(map[string]int)
	for _, account := range w.ExchangeAccounts {
		connectors[account.Provider]++
	}
	for _, wallet := range w.Wallets {
		walletKinds[wallet.Kind]++
	}
	return map[string]any{"version": w.Version, "wallets": len(w.Wallets), "exchange_accounts": len(w.ExchangeAccounts), "actions": len(w.Actions), "allowlists": len(w.Allowlists), "risk_limits": len(w.RiskLimits), "strategies": len(w.Strategies), "strategy_applications": len(w.StrategyApplications), "strategy_events": len(w.StrategyEvents), "exchange_order_intents": len(w.ExchangeOrderIntents), "live_exchange_order_executions": len(w.LiveExchangeOrderExecutions), "live_exchange_order_reconciliations": len(w.LiveExchangeOrderReconciliations), "portfolio_states": len(w.PortfolioStates), "auto_trading_runs": len(w.AutoTradingRuns), "symbol_metadata": len(w.SymbolMetadata), "provider_account_snapshots": len(w.ProviderAccountSnapshots), "provider_pnl_attributions": len(w.ProviderPnLAttributions), "financial_operations": len(w.FinancialOperations), "portfolio_cash_flows": len(w.PortfolioCashFlows), "deployment_adapter_contracts": len(w.DeploymentAdapterContracts), "opening_balances": len(w.OpeningBalances), "live_direct_dispatches": len(w.LiveDirectDispatches), "provider_recorded_fixtures": len(w.ProviderRecordedFixtures), "provider_lifecycle_events": len(w.ProviderLifecycleEvents), "wallet_broadcast_policies": len(w.WalletBroadcastPolicies), "provider_webhook_verifications": len(w.ProviderWebhookVerifications), "wallet_bridge_dispatches": len(w.WalletBridgeDispatches), "provider_webhook_verifier_bridge_dispatches": len(w.ProviderWebhookVerifierBridgeDispatches), "provider_schema_packs": len(w.ProviderSchemaPacks), "provider_terms_region_packs": len(w.ProviderTermsRegionPacks), "wallet_kinds": walletKinds, "connectors": connectors, "updated_at": w.UpdatedAt}
}

// WalletConnection stores non-secret wallet metadata and the approved signing boundary.
type WalletConnection struct {
	// ID is a stable local wallet identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the wallet record was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the wallet record was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Label is the operator-visible wallet name.
	Label string `json:"label"`
	// Kind is watch_only, walletconnect, hardware, or secret_reference.
	Kind string `json:"kind"`
	// Chain identifies the blockchain network, for example ethereum, bitcoin, litecoin, solana, or ton.
	Chain string `json:"chain"`
	// Address is the public wallet address or account identifier.
	Address string `json:"address"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// AgentControl states whether Manax can only observe, request external signatures, or call a deployment-owned adapter.
	AgentControl string `json:"agent_control"`
	// Capabilities lists wallet capabilities such as sign_transaction, transfer, stake, or contract_call.
	Capabilities []string `json:"capabilities,omitempty"`
	// SecretReference is a non-secret reference such as env:MANAX_WALLET_KEY; raw private material is rejected.
	SecretReference string `json:"secret_reference,omitempty"`
	// SessionReference stores a non-secret WalletConnect or hardware-wallet session handle.
	SessionReference string `json:"session_reference,omitempty"`
	// FingerprintSHA256 is a deterministic fingerprint of chain, address, kind, and references for duplicate review.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
	// Notes stores bounded operator context about custody and operational constraints.
	Notes string `json:"notes,omitempty"`
}

// ExchangeAccount stores non-secret exchange connector registration metadata.
type ExchangeAccount struct {
	// ID is a stable local exchange account identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the connector was registered.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the connector was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// Label is the operator-visible connector name.
	Label string `json:"label"`
	// APIKeyReference is a non-secret reference to the deployment-owned API key, normally env:NAME.
	APIKeyReference string `json:"api_key_reference,omitempty"`
	// SecretReference is a non-secret reference to the deployment-owned API secret, normally env:NAME.
	SecretReference string `json:"secret_reference,omitempty"`
	// PassphraseReference is a non-secret reference for exchanges requiring an additional passphrase.
	PassphraseReference string `json:"passphrase_reference,omitempty"`
	// Permissions lists locally granted connector scopes such as exchange.trade, exchange.withdraw, or market.read.
	Permissions []string `json:"permissions,omitempty"`
	// TermsAccepted records whether the operator accepted the deployment-specific provider terms.
	TermsAccepted bool `json:"terms_accepted"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// Notes stores bounded operational constraints such as sub-account, region, or withdrawal policy.
	Notes string `json:"notes,omitempty"`
	// FingerprintSHA256 is a deterministic non-secret fingerprint used for duplicate review.
	FingerprintSHA256 string `json:"fingerprint_sha256"`
}

// ExchangeConnector describes one supported exchange connector boundary.
type ExchangeConnector struct {
	// Provider is the stable provider key used in API requests.
	Provider string `json:"provider"`
	// DisplayName is the human-readable exchange name.
	DisplayName string `json:"display_name"`
	// Capabilities lists supported operation families in the Manax policy layer.
	Capabilities []string `json:"capabilities"`
	// RequiredSecretRefs lists the non-secret credential references normally needed by a deployment adapter.
	RequiredSecretRefs []string `json:"required_secret_refs"`
	// RiskNotes lists operational risks that must be reviewed before enabling live adapters.
	RiskNotes []string `json:"risk_notes"`
	// LiveAdapter states whether this archive contains a direct live API adapter for the provider.
	LiveAdapter bool `json:"live_adapter"`
}

// ActionRequest describes a buy, sell, swap, transfer, staking, or smart-contract operation request.
type ActionRequest struct {
	// Kind is buy, sell, swap, transfer, stake, unstake, or contract_call.
	Kind string `json:"kind"`
	// Executor is local_outbox or webhook. Direct exchange submission is intentionally outside this generic package.
	Executor string `json:"executor"`
	// Provider is the exchange, wallet, or deployment-owned adapter provider key.
	Provider string `json:"provider,omitempty"`
	// WalletID identifies the local wallet record used for on-chain operations.
	WalletID string `json:"wallet_id,omitempty"`
	// ExchangeAccountID identifies the local exchange connector used for exchange operations.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Chain identifies the blockchain network for wallet operations.
	Chain string `json:"chain,omitempty"`
	// Asset is the base asset, token symbol, or contract asset being operated on.
	Asset string `json:"asset"`
	// QuoteAsset is the quote asset for buy, sell, or swap operations.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the human-entered decimal amount string; no floating-point money conversion is performed here.
	Amount string `json:"amount"`
	// RecipientAddress is the public recipient address for transfer and payment operations.
	RecipientAddress string `json:"recipient_address,omitempty"`
	// ContractAddress identifies the smart contract for contract_call, stake, unstake, or token operations.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method is the smart-contract method or staking operation label.
	Method string `json:"method,omitempty"`
	// Params contains bounded JSON-like arguments for smart-contract or adapter-specific calls.
	Params map[string]string `json:"params,omitempty"`
	// SlippageBps is the maximum slippage in basis points accepted for swap-like operations.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// MaxFee is a human-readable maximum network or exchange fee string for operator review.
	MaxFee string `json:"max_fee,omitempty"`
	// GrantedScopes lists locally granted policy scopes such as exchange.trade or wallet.sign_transaction.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit acceptance of provider, chain, and deployment terms.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records the final operator confirmation required for non-dry-run actions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run actions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Endpoint is the deployment-owned HTTPS or loopback adapter endpoint when Executor is webhook.
	Endpoint string `json:"endpoint,omitempty"`
	// AuthReference is a non-secret auth reference such as env:MANAX_CRYPTO_ADAPTER_TOKEN.
	AuthReference string `json:"auth_reference,omitempty"`
	// DryRun returns a preview without persisting an executable action record.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, or importer that created the request.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
}

// PolicyFinding describes one blocker, warning, or informational note for a crypto operation.
type PolicyFinding struct {
	// Severity is blocker, warning, or info.
	Severity string `json:"severity"`
	// Code is a stable machine-readable finding identifier.
	Code string `json:"code"`
	// Message is the operator-facing explanation.
	Message string `json:"message"`
}

// ActionPayload is the provider-neutral payload that can be audited or handed to a deployment adapter.
type ActionPayload struct {
	// Kind is the normalized action kind.
	Kind string `json:"kind"`
	// Executor is local_outbox or webhook.
	Executor string `json:"executor"`
	// Provider is the exchange, chain, wallet, or external adapter provider.
	Provider string `json:"provider,omitempty"`
	// Wallet contains non-secret wallet metadata for wallet actions.
	Wallet *WalletReference `json:"wallet,omitempty"`
	// ExchangeAccount contains non-secret exchange metadata for exchange actions.
	ExchangeAccount *ExchangeReference `json:"exchange_account,omitempty"`
	// Chain identifies the blockchain network.
	Chain string `json:"chain,omitempty"`
	// Asset is the normalized base asset.
	Asset string `json:"asset"`
	// QuoteAsset is the normalized quote asset for trading operations.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the bounded human-entered amount string.
	Amount string `json:"amount"`
	// RecipientAddress is the public recipient address for payments or transfers.
	RecipientAddress string `json:"recipient_address,omitempty"`
	// ContractAddress is the public contract address.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method is the contract or staking method.
	Method string `json:"method,omitempty"`
	// Params contains bounded adapter parameters.
	Params map[string]string `json:"params,omitempty"`
	// SlippageBps stores maximum slippage in basis points.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// MaxFee stores the bounded human-readable maximum fee.
	MaxFee string `json:"max_fee,omitempty"`
	// PayloadDigestSHA256 is a digest over all fields except this digest field.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
}

// WalletReference exposes only non-secret wallet metadata inside an operation payload.
type WalletReference struct {
	// ID is the local wallet ID.
	ID string `json:"id"`
	// Kind is the wallet connection kind.
	Kind string `json:"kind"`
	// Chain is the wallet chain.
	Chain string `json:"chain"`
	// Address is the public wallet address.
	Address string `json:"address"`
	// AgentControl states the signing boundary.
	AgentControl string `json:"agent_control"`
}

// ExchangeReference exposes only non-secret exchange connector metadata inside an operation payload.
type ExchangeReference struct {
	// ID is the local connector ID.
	ID string `json:"id"`
	// Provider is the normalized exchange key.
	Provider string `json:"provider"`
	// Label is the operator-visible account label.
	Label string `json:"label"`
	// Permissions lists locally granted connector scopes.
	Permissions []string `json:"permissions,omitempty"`
}

// FieldDiff compares a raw request field with a normalized payload field for final operator review.
type FieldDiff struct {
	// Field is the request or payload field name.
	Field string `json:"field"`
	// Requested is the bounded raw request value.
	Requested string `json:"requested,omitempty"`
	// Normalized is the bounded normalized payload value.
	Normalized string `json:"normalized,omitempty"`
	// Changed reports whether normalization changed the visible value.
	Changed bool `json:"changed"`
	// Redacted reports whether the field was intentionally redacted.
	Redacted bool `json:"redacted,omitempty"`
}

// ActionPreview is the non-secret visual audit envelope for crypto operations.
type ActionPreview struct {
	// GeneratedAt is the UTC time when the preview was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether all blocking policy gates passed.
	Allowed bool `json:"allowed"`
	// DryRun reports whether the request is preview-only.
	DryRun bool `json:"dry_run"`
	// WillPersist reports whether the operation will be stored in the local audit trail.
	WillPersist bool `json:"will_persist"`
	// WillExternalDispatch reports whether the operation is eligible for webhook handoff.
	WillExternalDispatch bool `json:"will_external_dispatch"`
	// RequiredScopes lists scopes required by the normalized action.
	RequiredScopes []string `json:"required_scopes"`
	// FieldDiffs lists visible request-to-payload transformations for review.
	FieldDiffs []FieldDiff `json:"field_diffs"`
	// Findings lists blockers, warnings, and info notes.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists mandatory pre-execution controls.
	Checklist []string `json:"checklist"`
	// PayloadDigestSHA256 identifies the exact normalized payload.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// Explanation describes the custody and execution boundary.
	Explanation string `json:"explanation"`
}

// ActionRecord stores one persisted crypto operation plan or adapter handoff.
type ActionRecord struct {
	// ID is the stable local action identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the action was accepted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the action status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is preview, queued, prepared, sent, failed, or rejected.
	Status string `json:"status"`
	// Payload contains the provider-neutral operation payload.
	Payload ActionPayload `json:"payload"`
	// Preview contains the final non-secret audit preview reviewed before apply.
	Preview ActionPreview `json:"preview"`
	// Actor identifies the UI, CLI, or importer.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale.
	Note string `json:"note,omitempty"`
	// AuthReference stores a non-secret reference to adapter auth material.
	AuthReference string `json:"auth_reference,omitempty"`
	// DispatchStatus records the deployment adapter handoff state.
	DispatchStatus string `json:"dispatch_status,omitempty"`
	// DispatchStatusCode records the HTTP status from a webhook adapter when available.
	DispatchStatusCode int `json:"dispatch_status_code,omitempty"`
	// DispatchEndpointHost stores the non-secret endpoint host.
	DispatchEndpointHost string `json:"dispatch_endpoint_host,omitempty"`
	// DispatchError stores a bounded non-secret failure detail.
	DispatchError string `json:"dispatch_error,omitempty"`
	// DispatchedAt is the UTC time when an external handoff completed.
	DispatchedAt time.Time `json:"dispatched_at,omitempty"`
}

// ActionResult returns policy findings, payload preview, and optional persisted action metadata.
type ActionResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether policy gates permit the action.
	Allowed bool `json:"allowed"`
	// DryRun reports whether the operation was preview-only.
	DryRun bool `json:"dry_run"`
	// RequiredScopes lists scopes required by the action kind.
	RequiredScopes []string `json:"required_scopes"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
	// Payload contains the normalized non-secret operation payload.
	Payload ActionPayload `json:"payload"`
	// Preview contains the visual audit envelope.
	Preview ActionPreview `json:"preview"`
	// Record stores the persisted action when a non-dry-run request is accepted.
	Record *ActionRecord `json:"record,omitempty"`
	// Explanation describes what Manax did and did not execute.
	Explanation string `json:"explanation"`
}

// ConnectorsManifest returns supported exchange connector descriptors without implying direct live trading support.
func ConnectorsManifest() []ExchangeConnector {
	providers := []ExchangeConnector{
		connector("binance", "Binance", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("kucoin", "KuCoin", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret", "api_passphrase"}),
		connector("upbit", "Upbit", []string{ActionBuy, ActionSell, ActionTransfer}, []string{"api_key", "api_secret"}),
		connector("bybit", "Bybit", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("garantex", "Garantex", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer}, []string{"api_key", "api_secret"}),
		connector("bitget", "Bitget", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret", "api_passphrase"}),
		connector("crypto_com", "Crypto.com", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("bitfinex", "Bitfinex", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("kraken", "Kraken", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("htx", "HTX", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake}, []string{"api_key", "api_secret"}),
		connector("btc_trade_ua", "BTC Trade UA", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer}, []string{"api_key", "api_secret"}),
		connector("qutrade", "Qutrade", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer}, []string{"api_key", "api_secret"}),
		connector("crexsoft", "Crexsoft", []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer}, []string{"api_key", "api_secret"}),
	}
	return providers
}

// UpsertWallet creates or updates one wallet metadata record while rejecting raw secret material.
func (s *Store) UpsertWallet(wallet WalletConnection) (WalletConnection, error) {
	if s == nil {
		return WalletConnection{}, errors.New("crypto store is disabled")
	}
	if containsRawSecret(wallet.SecretReference) || containsRawSecret(wallet.SessionReference) || containsRawSecret(wallet.Notes) {
		return WalletConnection{}, errors.New("raw seed phrases and private keys must not be stored; use a non-secret env: reference or external signer")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return WalletConnection{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	wallet = normalizeWallet(wallet, now)
	if err := validateWallet(wallet); err != nil {
		return WalletConnection{}, err
	}
	idx := findWalletIndex(workspace.Wallets, wallet.ID)
	if idx >= 0 {
		wallet.CreatedAt = workspace.Wallets[idx].CreatedAt
		workspace.Wallets[idx] = wallet
	} else {
		if len(workspace.Wallets) >= s.maxWallets {
			return WalletConnection{}, errors.New("crypto wallet limit reached")
		}
		workspace.Wallets = append(workspace.Wallets, wallet)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return WalletConnection{}, err
	}
	return wallet, nil
}

// DeleteWallet removes one wallet metadata record by local identifier.
func (s *Store) DeleteWallet(id string) (bool, error) {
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
	filtered := workspace.Wallets[:0]
	deleted := false
	for _, wallet := range workspace.Wallets {
		if wallet.ID == id {
			deleted = true
			continue
		}
		filtered = append(filtered, wallet)
	}
	workspace.Wallets = filtered
	if deleted {
		workspace.UpdatedAt = time.Now().UTC()
		if err := s.saveLocked(workspace); err != nil {
			return false, err
		}
	}
	return deleted, nil
}

// UpsertExchangeAccount creates or updates one exchange connector registration with non-secret credential references.
func (s *Store) UpsertExchangeAccount(account ExchangeAccount) (ExchangeAccount, error) {
	if s == nil {
		return ExchangeAccount{}, errors.New("crypto store is disabled")
	}
	if containsRawSecret(account.APIKeyReference) || containsRawSecret(account.SecretReference) || containsRawSecret(account.PassphraseReference) || containsRawSecret(account.Notes) {
		return ExchangeAccount{}, errors.New("raw exchange credentials must not be stored; use non-secret env: references")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExchangeAccount{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	account = normalizeExchangeAccount(account, now)
	if err := validateExchangeAccount(account); err != nil {
		return ExchangeAccount{}, err
	}
	idx := findExchangeIndex(workspace.ExchangeAccounts, account.ID)
	if idx >= 0 {
		account.CreatedAt = workspace.ExchangeAccounts[idx].CreatedAt
		workspace.ExchangeAccounts[idx] = account
	} else {
		workspace.ExchangeAccounts = append(workspace.ExchangeAccounts, account)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return ExchangeAccount{}, err
	}
	return account, nil
}

// DeleteExchangeAccount removes one exchange connector registration by local identifier.
func (s *Store) DeleteExchangeAccount(id string) (bool, error) {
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
	filtered := workspace.ExchangeAccounts[:0]
	deleted := false
	for _, account := range workspace.ExchangeAccounts {
		if account.ID == id {
			deleted = true
			continue
		}
		filtered = append(filtered, account)
	}
	workspace.ExchangeAccounts = filtered
	if deleted {
		workspace.UpdatedAt = time.Now().UTC()
		if err := s.saveLocked(workspace); err != nil {
			return false, err
		}
	}
	return deleted, nil
}

// PlanAction validates and optionally persists a crypto operation behind explicit confirmation gates.
func (s *Store) PlanAction(request ActionRequest) (ActionResult, error) {
	if s == nil {
		return ActionResult{}, errors.New("crypto store is disabled")
	}
	if requestContainsRawSecret(request) {
		return ActionResult{}, errors.New("raw seed phrases, private keys, and API secrets must not be submitted to Manax")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ActionResult{}, err
	}
	workspace.ensure()
	now := time.Now().UTC()
	request = normalizeActionRequest(request)
	payload := buildPayload(workspace, request)
	payload.PayloadDigestSHA256 = digestPayload(payload)
	findings := evaluateActionPolicy(workspace, request, payload)
	allowed := !hasBlocker(findings)
	result := ActionResult{GeneratedAt: now, Allowed: allowed, DryRun: request.DryRun, RequiredScopes: requiredScopes(request.Kind), Findings: findings, Payload: payload, Explanation: "Manax creates a provider-neutral crypto operation plan and audit record. It never stores raw seed phrases or private keys and only hands off non-dry-run operations to a deployment-owned adapter after explicit APPLY confirmation."}
	result.Preview = buildActionPreview(request, result)
	if !allowed {
		return result, errors.New("crypto operation failed policy gates")
	}
	if request.DryRun {
		return result, nil
	}
	if len(workspace.Actions) >= s.maxActions {
		return result, errors.New("crypto action limit reached")
	}
	record := ActionRecord{ID: stableID("crypto_action", payload.PayloadDigestSHA256, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, Status: "queued", Payload: payload, Preview: result.Preview, Actor: bounded(request.Actor, 80), Note: bounded(request.Note, 500), AuthReference: normalizeReference(request.AuthReference)}
	workspace.Actions = append([]ActionRecord{record}, workspace.Actions...)
	if len(workspace.Actions) > s.maxActions {
		workspace.Actions = workspace.Actions[:s.maxActions]
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return result, err
	}
	result.Record = &record
	return result, nil
}

// UpdateActionDispatchStatus records an external adapter handoff result for a persisted crypto operation.
func (s *Store) UpdateActionDispatchStatus(actionID string, status string, statusCode int, endpointHost string, errorText string) (ActionRecord, error) {
	if s == nil {
		return ActionRecord{}, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ActionRecord{}, err
	}
	actionID = strings.TrimSpace(actionID)
	for index := range workspace.Actions {
		if workspace.Actions[index].ID != actionID {
			continue
		}
		now := time.Now().UTC()
		workspace.Actions[index].UpdatedAt = now
		workspace.Actions[index].DispatchedAt = now
		workspace.Actions[index].DispatchStatus = normalizeDispatchStatus(status)
		workspace.Actions[index].DispatchStatusCode = statusCode
		workspace.Actions[index].DispatchEndpointHost = bounded(endpointHost, 160)
		workspace.Actions[index].DispatchError = bounded(errorText, 400)
		if workspace.Actions[index].DispatchStatus == "sent" {
			workspace.Actions[index].Status = "sent"
		} else if workspace.Actions[index].DispatchStatus == "failed" || workspace.Actions[index].DispatchStatus == "rejected" {
			workspace.Actions[index].Status = "failed"
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ActionRecord{}, err
		}
		return workspace.Actions[index], nil
	}
	return ActionRecord{}, fmt.Errorf("crypto action %q not found", actionID)
}

// Snapshot returns the current crypto operations workspace.
func (s *Store) Snapshot() (Workspace, error) {
	if s == nil {
		return Workspace{}, errors.New("crypto store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Workspace{}, err
	}
	workspace.ensure()
	return workspace, nil
}

// Policy returns a non-secret summary of crypto operation safety gates and supported providers.
func Policy() map[string]any {
	return map[string]any{
		"required_confirmation_phrase": ConfirmationPhrase,
		"executors":                    []string{ExecutorLocalOutbox, ExecutorWebhook},
		"wallet_kinds":                 []string{WalletKindWatchOnly, WalletKindWalletConnect, WalletKindHardware, WalletKindSecretReference},
		"secret_vault":                 SecretVaultPolicy(),
		"actions":                      []string{ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake, ActionUnstake, ActionContractCall},
		"allowlist_kinds":              []string{AllowlistKindRecipient, AllowlistKindContract, AllowlistKindChain, AllowlistKindProvider},
		"non_dry_run_guards":           []string{"active allowlist for provider/recipient/contract as applicable", "active risk limit for amount-bearing operations", "scopes", "terms", "confirmed", "APPLY"},
		"scope_sets": map[string][]string{
			ActionBuy:          {"exchange.trade"},
			ActionSell:         {"exchange.trade"},
			ActionSwap:         {"exchange.trade", "wallet.sign_transaction"},
			ActionTransfer:     {"wallet.sign_transaction", "wallet.transfer"},
			ActionStake:        {"wallet.sign_transaction", "defi.stake"},
			ActionUnstake:      {"wallet.sign_transaction", "defi.unstake"},
			ActionContractCall: {"wallet.sign_transaction", "contract.call"},
		},
		"custody_policy": "Manax rejects accidental raw seed phrases, mnemonics, private keys, exchange API secrets, and passphrases in normal API bodies and WebUI state. The only plaintext ingress is the explicit encrypted vault import path, which requires STORE confirmation and a deployment-owned master key. Use watch-only addresses, WalletConnect/session references, hardware wallets, env: references, or vault: references. Non-dry-run actions require terms acceptance, scopes, confirmation, and a local or webhook executor.",
	}
}

func (w *Workspace) ensure() {
	now := time.Now().UTC()
	if w.Version < CurrentWorkspaceVersion {
		w.Version = CurrentWorkspaceVersion
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = now
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = w.CreatedAt
	}
	if w.Wallets == nil {
		w.Wallets = []WalletConnection{}
	}
	if w.ExchangeAccounts == nil {
		w.ExchangeAccounts = []ExchangeAccount{}
	}
	if w.Actions == nil {
		w.Actions = []ActionRecord{}
	}
	if w.Allowlists == nil {
		w.Allowlists = []AllowlistEntry{}
	}
	if w.RiskLimits == nil {
		w.RiskLimits = []RiskLimit{}
	}
	if w.Strategies == nil {
		w.Strategies = []TradingStrategy{}
	}
	if w.StrategyApplications == nil {
		w.StrategyApplications = []StrategyApplicationRecord{}
	}
	if w.StrategyEvents == nil {
		w.StrategyEvents = []StrategyExecutionEvent{}
	}
	if w.ExchangeOrderIntents == nil {
		w.ExchangeOrderIntents = []ExchangeOrderIntentRecord{}
	}
	if w.LiveExchangeOrderExecutions == nil {
		w.LiveExchangeOrderExecutions = []LiveExchangeOrderExecutionRecord{}
	}
	if w.LiveExchangeOrderReconciliations == nil {
		w.LiveExchangeOrderReconciliations = []LiveExchangeOrderReconciliationRecord{}
	}
	if w.PortfolioStates == nil {
		w.PortfolioStates = []PortfolioState{}
	}
	if w.AutoTradingRuns == nil {
		w.AutoTradingRuns = []AutoTradingRunRecord{}
	}
	if w.SymbolMetadata == nil {
		w.SymbolMetadata = []SymbolMetadataRecord{}
	}
	if w.ProviderAccountSnapshots == nil {
		w.ProviderAccountSnapshots = []ProviderAccountSnapshot{}
	}
	if w.ProviderPnLAttributions == nil {
		w.ProviderPnLAttributions = []ProviderPnLAttributionRecord{}
	}
	if w.FinancialOperations == nil {
		w.FinancialOperations = []FinancialOperationRecord{}
	}
	if w.PortfolioCashFlows == nil {
		w.PortfolioCashFlows = []PortfolioCashFlowRecord{}
	}
	if w.DeploymentAdapterContracts == nil {
		w.DeploymentAdapterContracts = []DeploymentAdapterContract{}
	}
	if w.OpeningBalances == nil {
		w.OpeningBalances = []OpeningBalanceRecord{}
	}
	if w.LiveDirectDispatches == nil {
		w.LiveDirectDispatches = []LiveDirectDispatchRecord{}
	}
	if w.ProviderRecordedFixtures == nil {
		w.ProviderRecordedFixtures = []ProviderRecordedFixtureRecord{}
	}
	if w.ProviderLifecycleEvents == nil {
		w.ProviderLifecycleEvents = []ProviderLifecycleEventRecord{}
	}
	if w.WalletBroadcastPolicies == nil {
		w.WalletBroadcastPolicies = []WalletBroadcastPolicyRecord{}
	}
	if w.ProviderWebhookVerifications == nil {
		w.ProviderWebhookVerifications = []ProviderWebhookVerificationRecord{}
	}
	if w.WalletBridgeDispatches == nil {
		w.WalletBridgeDispatches = []WalletBridgeDispatchRecord{}
	}
	if w.ProviderFixtureCaptureRuns == nil {
		w.ProviderFixtureCaptureRuns = []ProviderFixtureCaptureRunRecord{}
	}
	if w.ProviderWebhookVerifierBridgeDispatches == nil {
		w.ProviderWebhookVerifierBridgeDispatches = []ProviderWebhookVerifierBridgeDispatchRecord{}
	}
	if w.ProviderSchemaPacks == nil {
		w.ProviderSchemaPacks = []ProviderSchemaPackRecord{}
	}
	if w.ProviderTermsRegionPacks == nil {
		w.ProviderTermsRegionPacks = []ProviderTermsRegionPackRecord{}
	}
}

func (s *Store) loadLocked() (Workspace, error) {
	data, err := os.ReadFile(filepath.Clean(s.path))
	if os.IsNotExist(err) {
		workspace := Workspace{}
		workspace.ensure()
		return workspace, nil
	}
	if err != nil {
		return Workspace{}, err
	}
	var workspace Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return Workspace{}, err
	}
	workspace.ensure()
	return workspace, nil
}

func (s *Store) saveLocked(workspace Workspace) error {
	workspace.ensure()
	workspace.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func connector(provider string, displayName string, capabilities []string, refs []string) ExchangeConnector {
	return ExchangeConnector{Provider: provider, DisplayName: displayName, Capabilities: capabilities, RequiredSecretRefs: refs, LiveAdapter: false, RiskNotes: []string{"Direct live trading is intentionally delegated to deployment-owned adapters.", "Provider-specific terms, regional eligibility, sub-account restrictions, and withdrawal policies must be reviewed outside this generic archive."}}
}

func normalizeWallet(wallet WalletConnection, now time.Time) WalletConnection {
	wallet.ID = strings.TrimSpace(wallet.ID)
	wallet.Label = bounded(wallet.Label, 120)
	wallet.Kind = normalizeWalletKind(wallet.Kind)
	wallet.Chain = normalizeToken(wallet.Chain)
	wallet.Address = bounded(strings.TrimSpace(wallet.Address), 160)
	wallet.Status = normalizeStatus(wallet.Status)
	wallet.AgentControl = normalizeAgentControl(wallet.AgentControl, wallet.Kind)
	wallet.Capabilities = normalizeList(wallet.Capabilities)
	wallet.SecretReference = normalizeReference(wallet.SecretReference)
	wallet.SessionReference = bounded(strings.TrimSpace(wallet.SessionReference), 160)
	wallet.Notes = bounded(wallet.Notes, 500)
	if wallet.ID == "" {
		wallet.ID = stableID("wallet", wallet.Chain, wallet.Address, wallet.Kind)
	}
	if wallet.CreatedAt.IsZero() {
		wallet.CreatedAt = now
	}
	wallet.UpdatedAt = now
	wallet.FingerprintSHA256 = digestStrings(wallet.Chain, wallet.Address, wallet.Kind, wallet.SecretReference, wallet.SessionReference)
	return wallet
}

func validateWallet(wallet WalletConnection) error {
	if wallet.Chain == "" || wallet.Address == "" {
		return errors.New("wallet chain and address are required")
	}
	if wallet.Kind == WalletKindSecretReference && !validReference(wallet.SecretReference) {
		return errors.New("secret_reference wallets require a non-secret env: or vault: reference")
	}
	if wallet.Kind == WalletKindWalletConnect && wallet.SessionReference == "" {
		return errors.New("walletconnect wallets require a non-secret session_reference")
	}
	if !looksLikeAddress(wallet.Address) {
		return errors.New("wallet address does not match supported address preview patterns")
	}
	return nil
}

func normalizeExchangeAccount(account ExchangeAccount, now time.Time) ExchangeAccount {
	account.ID = strings.TrimSpace(account.ID)
	account.Provider = normalizeProvider(account.Provider)
	account.Label = bounded(account.Label, 120)
	account.APIKeyReference = normalizeReference(account.APIKeyReference)
	account.SecretReference = normalizeReference(account.SecretReference)
	account.PassphraseReference = normalizeReference(account.PassphraseReference)
	account.Permissions = normalizeList(account.Permissions)
	account.Status = normalizeStatus(account.Status)
	account.Notes = bounded(account.Notes, 500)
	if account.ID == "" {
		account.ID = stableID("exchange", account.Provider, account.APIKeyReference, account.SecretReference)
	}
	if account.CreatedAt.IsZero() {
		account.CreatedAt = now
	}
	account.UpdatedAt = now
	account.FingerprintSHA256 = digestStrings(account.Provider, account.APIKeyReference, account.SecretReference, account.PassphraseReference)
	return account
}

func validateExchangeAccount(account ExchangeAccount) error {
	if account.Provider == "" {
		return errors.New("exchange provider is required")
	}
	if !providerSupported(account.Provider) {
		return fmt.Errorf("unsupported exchange provider %q", account.Provider)
	}
	if !validReference(account.APIKeyReference) || !validReference(account.SecretReference) {
		return errors.New("exchange connectors require api_key_reference and secret_reference values in env:NAME or vault:SECRET_ID form")
	}
	return nil
}

func buildPayload(workspace Workspace, request ActionRequest) ActionPayload {
	payload := ActionPayload{Kind: request.Kind, Executor: request.Executor, Provider: normalizeProvider(request.Provider), Chain: normalizeToken(request.Chain), Asset: normalizeAsset(request.Asset), QuoteAsset: normalizeAsset(request.QuoteAsset), Amount: bounded(strings.TrimSpace(request.Amount), 80), RecipientAddress: bounded(strings.TrimSpace(request.RecipientAddress), 160), ContractAddress: bounded(strings.TrimSpace(request.ContractAddress), 160), Method: bounded(strings.TrimSpace(request.Method), 120), Params: normalizeParams(request.Params), SlippageBps: request.SlippageBps, MaxFee: bounded(strings.TrimSpace(request.MaxFee), 80)}
	if wallet, ok := findWallet(workspace.Wallets, request.WalletID); ok {
		payload.Wallet = &WalletReference{ID: wallet.ID, Kind: wallet.Kind, Chain: wallet.Chain, Address: wallet.Address, AgentControl: wallet.AgentControl}
		if payload.Chain == "" {
			payload.Chain = wallet.Chain
		}
	}
	if account, ok := findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID); ok {
		payload.ExchangeAccount = &ExchangeReference{ID: account.ID, Provider: account.Provider, Label: account.Label, Permissions: account.Permissions}
		if payload.Provider == "" {
			payload.Provider = account.Provider
		}
	}
	return payload
}

func evaluateActionPolicy(workspace Workspace, request ActionRequest, payload ActionPayload) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.Kind == "" {
		add("blocker", "kind_required", "A crypto operation kind is required.")
	} else if !actionSupported(request.Kind) {
		add("blocker", "unsupported_kind", "The requested operation kind is not supported by the local policy layer.")
	}
	if payload.Amount == "" && request.Kind != ActionContractCall {
		add("blocker", "amount_required", "An amount is required for buy, sell, swap, transfer, stake, and unstake actions.")
	}
	if payload.Asset == "" && request.Kind != ActionContractCall {
		add("blocker", "asset_required", "An asset or token symbol is required.")
	}
	if (request.Kind == ActionBuy || request.Kind == ActionSell) && payload.ExchangeAccount == nil {
		add("blocker", "exchange_account_required", "Buy and sell actions require a registered exchange connector.")
	}
	if (request.Kind == ActionTransfer || request.Kind == ActionStake || request.Kind == ActionUnstake || request.Kind == ActionContractCall) && payload.Wallet == nil {
		add("blocker", "wallet_required", "Wallet, staking, and smart-contract actions require a registered wallet.")
	}
	if request.Kind == ActionTransfer && !looksLikeAddress(request.RecipientAddress) {
		add("blocker", "recipient_address_invalid", "Transfer and payment actions require a plausible public recipient address.")
	}
	if request.Kind == ActionContractCall && !looksLikeAddress(request.ContractAddress) {
		add("blocker", "contract_address_invalid", "Smart-contract actions require a plausible contract address.")
	}
	if request.Executor == ExecutorWebhook {
		if !validEndpoint(request.Endpoint) {
			add("blocker", "webhook_endpoint_invalid", "Webhook execution requires an HTTPS or loopback HTTP endpoint.")
		}
		if !validReference(request.AuthReference) {
			add("blocker", "webhook_auth_reference_required", "Webhook execution requires a non-secret auth_reference in env:NAME form.")
		}
	} else if request.Executor != ExecutorLocalOutbox {
		add("blocker", "executor_invalid", "Executor must be local_outbox or webhook.")
	}
	for _, scope := range requiredScopes(request.Kind) {
		if !contains(request.GrantedScopes, scope) {
			add("blocker", "scope_missing", "Missing required scope: "+scope)
		}
	}
	if !request.TermsAccepted && !request.DryRun {
		add("blocker", "terms_not_accepted", "Non-dry-run crypto operations require explicit provider, chain, and deployment terms acceptance.")
	}
	if !request.Confirmed && !request.DryRun {
		add("blocker", "confirmation_required", "Non-dry-run crypto operations require final confirmation.")
	}
	if !request.DryRun && request.ConfirmationPhrase != ConfirmationPhrase {
		add("blocker", "confirmation_phrase_required", "Type APPLY before a non-dry-run operation can be queued.")
	}
	if request.Kind == ActionTransfer || request.Kind == ActionContractCall || request.Kind == ActionStake {
		add("warning", "irreversible_operation", "On-chain operations are normally irreversible; verify chain, address, fee, and contract calldata outside Manax before dispatch.")
	}
	if request.Kind == ActionBuy || request.Kind == ActionSell || request.Kind == ActionSwap {
		add("warning", "market_risk", "Trading operations can execute at unfavorable prices; set external limits and slippage controls in the deployment adapter.")
	}
	findings = append(findings, evaluateLayer57OperationGuards(workspace, request, payload)...)
	return findings
}

func buildActionPreview(request ActionRequest, result ActionResult) ActionPreview {
	return ActionPreview{GeneratedAt: result.GeneratedAt, Allowed: result.Allowed, DryRun: request.DryRun, WillPersist: result.Allowed && !request.DryRun, WillExternalDispatch: result.Allowed && !request.DryRun && request.Executor == ExecutorWebhook, RequiredScopes: result.RequiredScopes, FieldDiffs: []FieldDiff{fieldDiff("kind", request.Kind, result.Payload.Kind, false), fieldDiff("executor", request.Executor, result.Payload.Executor, false), fieldDiff("provider", request.Provider, result.Payload.Provider, false), fieldDiff("asset", request.Asset, result.Payload.Asset, false), fieldDiff("amount", request.Amount, result.Payload.Amount, true), fieldDiff("recipient_address", request.RecipientAddress, result.Payload.RecipientAddress, true), fieldDiff("contract_address", request.ContractAddress, result.Payload.ContractAddress, true)}, Findings: result.Findings, Checklist: []string{"no raw seed phrase, private key, or exchange secret in request", "wallet or exchange connector is registered and active", "required scopes are present", "terms are accepted for non-dry-run execution", "operator typed APPLY for non-dry-run execution", "deployment-owned adapter independently verifies price, nonce, gas, contract ABI, withdrawal allowlist, and provider terms"}, PayloadDigestSHA256: result.Payload.PayloadDigestSHA256, Explanation: "The preview is the final local audit layer before a crypto action is recorded or handed to a deployment adapter. Manax does not display or persist raw private keys or seed phrases."}
}

func normalizeActionRequest(request ActionRequest) ActionRequest {
	request.Kind = strings.ToLower(strings.TrimSpace(request.Kind))
	request.Executor = strings.ToLower(strings.TrimSpace(request.Executor))
	if request.Executor == "" {
		request.Executor = ExecutorLocalOutbox
	}
	request.Provider = normalizeProvider(request.Provider)
	request.WalletID = strings.TrimSpace(request.WalletID)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Chain = normalizeToken(request.Chain)
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Amount = bounded(request.Amount, 80)
	request.RecipientAddress = bounded(strings.TrimSpace(request.RecipientAddress), 160)
	request.ContractAddress = bounded(strings.TrimSpace(request.ContractAddress), 160)
	request.Method = bounded(request.Method, 120)
	request.Params = normalizeParams(request.Params)
	if request.SlippageBps < 0 {
		request.SlippageBps = 0
	}
	if request.SlippageBps > 10000 {
		request.SlippageBps = 10000
	}
	request.MaxFee = bounded(request.MaxFee, 80)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Endpoint = strings.TrimSpace(request.Endpoint)
	request.AuthReference = normalizeReference(request.AuthReference)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

func fieldDiff(field string, requested string, normalized string, shouldRedact bool) FieldDiff {
	requested = bounded(strings.TrimSpace(requested), 180)
	normalized = bounded(strings.TrimSpace(normalized), 180)
	if shouldRedact {
		requested = redact(requested)
		normalized = redact(normalized)
	}
	return FieldDiff{Field: field, Requested: requested, Normalized: normalized, Changed: requested != normalized, Redacted: shouldRedact}
}

func redact(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= 16 {
		return value
	}
	return value[:8] + "..." + value[len(value)-4:]
}

func requiredScopes(kind string) []string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case ActionBuy, ActionSell:
		return []string{"exchange.trade"}
	case ActionSwap:
		return []string{"exchange.trade", "wallet.sign_transaction"}
	case ActionTransfer:
		return []string{"wallet.sign_transaction", "wallet.transfer"}
	case ActionStake:
		return []string{"wallet.sign_transaction", "defi.stake"}
	case ActionUnstake:
		return []string{"wallet.sign_transaction", "defi.unstake"}
	case ActionContractCall:
		return []string{"wallet.sign_transaction", "contract.call"}
	default:
		return []string{}
	}
}

func actionSupported(kind string) bool {
	switch kind {
	case ActionBuy, ActionSell, ActionSwap, ActionTransfer, ActionStake, ActionUnstake, ActionContractCall:
		return true
	default:
		return false
	}
}

func providerSupported(provider string) bool {
	for _, item := range ConnectorsManifest() {
		if item.Provider == provider {
			return true
		}
	}
	return false
}

func normalizeProvider(provider string) string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	provider = strings.ReplaceAll(provider, ".", "_")
	provider = strings.ReplaceAll(provider, "-", "_")
	provider = strings.ReplaceAll(provider, " ", "_")
	switch provider {
	case "cryptocom", "crypto_com", "crypto.com":
		return "crypto_com"
	case "btc_trade", "btc_trade_ua", "btc_trade_com_ua":
		return "btc_trade_ua"
	default:
		return provider
	}
}

func normalizeWalletKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case WalletKindWalletConnect, "wallet_connect":
		return WalletKindWalletConnect
	case WalletKindHardware, "external_signer":
		return WalletKindHardware
	case WalletKindSecretReference, "managed_reference", "env_reference", "vault_reference":
		return WalletKindSecretReference
	default:
		return WalletKindWatchOnly
	}
}

func normalizeAgentControl(control string, kind string) string {
	control = strings.ToLower(strings.TrimSpace(control))
	if control != "" {
		return bounded(control, 80)
	}
	switch kind {
	case WalletKindSecretReference:
		return "secret_reference"
	case WalletKindWalletConnect:
		return "walletconnect_session"
	case WalletKindHardware:
		return "external_signer"
	default:
		return "observe_only"
	}
}

func normalizeStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "active", "disabled", "rejected":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "needs_review"
	}
}

func normalizeReference(reference string) string {
	reference = strings.TrimSpace(reference)
	if reference == "" {
		return ""
	}
	if !validReference(reference) {
		return bounded(reference, 120)
	}
	return reference
}

func validReference(reference string) bool {
	reference = strings.TrimSpace(reference)
	return envReferencePattern.MatchString(reference) || vaultReferencePattern.MatchString(reference)
}

func normalizeList(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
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

func normalizeParams(params map[string]string) map[string]string {
	if len(params) == 0 {
		return nil
	}
	out := make(map[string]string, len(params))
	for key, value := range params {
		key = bounded(strings.TrimSpace(key), 80)
		if key == "" || rawSecretPattern.MatchString(key) || containsRawSecret(value) {
			continue
		}
		out[key] = bounded(value, 240)
	}
	return out
}

func normalizeToken(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, " ", "_")
	return bounded(value, 80)
}

func normalizeAsset(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	return bounded(value, 40)
}

func looksLikeAddress(address string) bool {
	address = strings.TrimSpace(address)
	if evmAddressPattern.MatchString(address) || btcLikeAddressPattern.MatchString(address) {
		return true
	}
	return len(address) >= 24 && len(address) <= 120 && !strings.ContainsAny(address, " \t\n\r")
}

func validEndpoint(endpoint string) bool {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Host == "" {
		return false
	}
	if parsed.Scheme == "https" {
		return true
	}
	return parsed.Scheme == "http" && (strings.HasPrefix(parsed.Host, "127.0.0.1") || strings.HasPrefix(parsed.Host, "localhost"))
}

func contains(values []string, expected string) bool {
	expected = strings.ToLower(strings.TrimSpace(expected))
	for _, value := range values {
		if strings.ToLower(strings.TrimSpace(value)) == expected {
			return true
		}
	}
	return false
}

func hasBlocker(findings []PolicyFinding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

func findWallet(wallets []WalletConnection, id string) (WalletConnection, bool) {
	id = strings.TrimSpace(id)
	for _, wallet := range wallets {
		if wallet.ID == id && wallet.Status == "active" {
			return wallet, true
		}
	}
	return WalletConnection{}, false
}

func findExchange(accounts []ExchangeAccount, id string) (ExchangeAccount, bool) {
	id = strings.TrimSpace(id)
	for _, account := range accounts {
		if account.ID == id && account.Status == "active" && account.TermsAccepted {
			return account, true
		}
	}
	return ExchangeAccount{}, false
}

func findWalletIndex(wallets []WalletConnection, id string) int {
	for index := range wallets {
		if wallets[index].ID == id {
			return index
		}
	}
	return -1
}

func findExchangeIndex(accounts []ExchangeAccount, id string) int {
	for index := range accounts {
		if accounts[index].ID == id {
			return index
		}
	}
	return -1
}

func containsRawSecret(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	return rawSecretPattern.MatchString(value) || strings.Count(value, " ") >= 11
}

func requestContainsRawSecret(request ActionRequest) bool {
	if containsRawSecret(request.AuthReference) || containsRawSecret(request.Note) {
		return true
	}
	for key, value := range request.Params {
		if rawSecretPattern.MatchString(key) || containsRawSecret(value) {
			return true
		}
	}
	return false
}

func digestPayload(payload ActionPayload) string {
	copyPayload := payload
	copyPayload.PayloadDigestSHA256 = ""
	data, err := json.Marshal(copyPayload)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func digestStrings(values ...string) string {
	h := sha256.New()
	for _, value := range values {
		_, _ = h.Write([]byte(strings.TrimSpace(value)))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func stableID(prefix string, values ...string) string {
	digest := digestStrings(values...)
	if len(digest) > 16 {
		digest = digest[:16]
	}
	return prefix + "_" + digest
}

func bounded(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func normalizeDispatchStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "sent", "skipped", "rejected", "failed":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "failed"
	}
}
