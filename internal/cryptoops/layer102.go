package cryptoops

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// AdapterKindPaymentProvider identifies deployment-owned payment, checkout, refund, dispute, and remittance adapters.
	AdapterKindPaymentProvider = "payment_provider"
	// AdapterKindExchange identifies deployment-owned exchange order, balance, fill, withdrawal, and staking adapters.
	AdapterKindExchange = "exchange"
	// AdapterKindWalletSigner identifies deployment-owned hardware-wallet, WalletConnect, or external signer bridges.
	AdapterKindWalletSigner = "wallet_signer"
	// AdapterKindSmartContract identifies deployment-owned on-chain simulation, signing, and contract-call bridges.
	AdapterKindSmartContract = "smart_contract"
	// LiveOperationPaymentCheckout requests external checkout, subscription, casino, adult, gambling, or merchant payment handoff.
	LiveOperationPaymentCheckout = "payment_checkout"
	// LiveOperationRemittance requests external remittance or person-to-person transfer handoff.
	LiveOperationRemittance = "remittance"
	// LiveOperationExchangeOrder requests external live exchange order handoff.
	LiveOperationExchangeOrder = "exchange_order"
	// LiveOperationWithdrawal requests external exchange, wallet, or payment-provider withdrawal handoff.
	LiveOperationWithdrawal = "withdrawal"
	// LiveOperationStakingTransaction requests external staking, unstaking, delegation, or reward-claim handoff.
	LiveOperationStakingTransaction = "staking_transaction"
	// LiveOperationSmartContractCall requests external smart-contract simulation, signing, and broadcast handoff.
	LiveOperationSmartContractCall = "smart_contract_call"
)

// DeploymentAdapterContract stores the deployment-specific controls required before any live-capable adapter is used.
type DeploymentAdapterContract struct {
	// ID is the stable local contract identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the contract metadata was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the contract metadata was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status"`
	// AdapterKind is payment_provider, exchange, wallet_signer, or smart_contract.
	AdapterKind string `json:"adapter_kind"`
	// Provider identifies the payment processor, exchange, wallet bridge, or chain adapter provider.
	Provider string `json:"provider"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment"`
	// OperationKinds lists live operation kinds this contract is allowed to receive.
	OperationKinds []string `json:"operation_kinds"`
	// Countries lists ISO-like operator-reviewed countries or regions supported by this adapter contract.
	Countries []string `json:"countries,omitempty"`
	// MerchantCategories lists normal merchant categories allowed by the deployment policy.
	MerchantCategories []string `json:"merchant_categories,omitempty"`
	// HighRiskMerchantCategories lists adult, casino, gambling, betting, or similar categories explicitly allowed by deployment review.
	HighRiskMerchantCategories []string `json:"high_risk_merchant_categories,omitempty"`
	// AssetAllowlist lists assets, fiat currencies, or token symbols that may be sent to the external adapter.
	AssetAllowlist []string `json:"asset_allowlist,omitempty"`
	// EndpointReference stores a non-secret endpoint reference such as env:MANAX_PAYMENT_ADAPTER_URL or vault:adapter_url.
	EndpointReference string `json:"endpoint_reference"`
	// CredentialReference stores a non-secret credential reference such as env:STRIPE_KEY or vault:provider_token.
	CredentialReference string `json:"credential_reference"`
	// WebhookSecretReference stores a non-secret webhook verification reference such as env:PROVIDER_WEBHOOK_SECRET.
	WebhookSecretReference string `json:"webhook_secret_reference,omitempty"`
	// KYCPolicyID identifies the reviewed KYC, KYB, or account-eligibility policy used by the deployment.
	KYCPolicyID string `json:"kyc_policy_id"`
	// RegionPolicyID identifies the reviewed country, residency, geofencing, and provider-availability policy.
	RegionPolicyID string `json:"region_policy_id"`
	// SanctionsPolicyID identifies the sanctions, denied-party, wallet-risk, and beneficiary-screening policy.
	SanctionsPolicyID string `json:"sanctions_policy_id"`
	// MerchantCategoryPolicyID identifies the restricted-use, adult, casino, gambling, chargeback, and age-gating policy.
	MerchantCategoryPolicyID string `json:"merchant_category_policy_id"`
	// CustodyBoundaryID identifies whether the adapter is non-custodial, externally signed, exchange-custodied, or provider-custodied.
	CustodyBoundaryID string `json:"custody_boundary_id"`
	// FeeModelID identifies the reviewed fee, spread, gas, withdrawal, chargeback, and settlement-cost model.
	FeeModelID string `json:"fee_model_id"`
	// WithdrawalPolicyID identifies the reviewed withdrawal, payout, remittance, beneficiary, and transfer-limit policy.
	WithdrawalPolicyID string `json:"withdrawal_policy_id,omitempty"`
	// ExternalSignerID identifies the hardware-wallet, WalletConnect, HSM, MPC, or provider signer boundary.
	ExternalSignerID string `json:"external_signer_id,omitempty"`
	// LiabilityModelID identifies the local responsibility model accepted for live-capable handoff.
	LiabilityModelID string `json:"liability_model_id"`
	// RecordedFixtureSetID identifies the recorded provider fixture set that validates request and response schemas.
	RecordedFixtureSetID string `json:"recorded_fixture_set_id,omitempty"`
	// LiveSandboxProbeID identifies the latest redacted sandbox probe accepted by the deployment.
	LiveSandboxProbeID string `json:"live_sandbox_probe_id,omitempty"`
	// Notes stores bounded no-secret operator rationale.
	Notes string `json:"notes,omitempty"`
	// Findings stores validation warnings and blockers observed when the contract was registered.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// DeploymentAdapterContractRequest carries no-secret adapter contract metadata from the UI or CLI.
type DeploymentAdapterContractRequest struct {
	// ID optionally updates an existing contract; empty values create a stable ID from provider, kind, and endpoint reference.
	ID string `json:"id,omitempty"`
	// Status is active, disabled, needs_review, or rejected.
	Status string `json:"status,omitempty"`
	// AdapterKind is payment_provider, exchange, wallet_signer, or smart_contract.
	AdapterKind string `json:"adapter_kind"`
	// Provider identifies the deployment adapter provider.
	Provider string `json:"provider"`
	// Environment identifies sandbox, production, testnet, or another deployment-owned environment.
	Environment string `json:"environment"`
	// OperationKinds lists the live operation kinds this adapter contract may receive.
	OperationKinds []string `json:"operation_kinds"`
	// Countries lists allowed countries or regions.
	Countries []string `json:"countries,omitempty"`
	// MerchantCategories lists allowed normal merchant categories.
	MerchantCategories []string `json:"merchant_categories,omitempty"`
	// HighRiskMerchantCategories lists adult, casino, gambling, betting, or similar categories explicitly allowed by deployment review.
	HighRiskMerchantCategories []string `json:"high_risk_merchant_categories,omitempty"`
	// AssetAllowlist lists supported fiat currencies, crypto assets, or token symbols.
	AssetAllowlist []string `json:"asset_allowlist,omitempty"`
	// EndpointReference is a non-secret endpoint reference.
	EndpointReference string `json:"endpoint_reference"`
	// CredentialReference is a non-secret provider credential reference.
	CredentialReference string `json:"credential_reference"`
	// WebhookSecretReference is a non-secret webhook verification reference.
	WebhookSecretReference string `json:"webhook_secret_reference,omitempty"`
	// KYCPolicyID identifies the deployment-owned KYC/KYB policy.
	KYCPolicyID string `json:"kyc_policy_id"`
	// RegionPolicyID identifies the deployment-owned region policy.
	RegionPolicyID string `json:"region_policy_id"`
	// SanctionsPolicyID identifies the deployment-owned sanctions policy.
	SanctionsPolicyID string `json:"sanctions_policy_id"`
	// MerchantCategoryPolicyID identifies the deployment-owned restricted-use policy.
	MerchantCategoryPolicyID string `json:"merchant_category_policy_id"`
	// CustodyBoundaryID identifies the deployment-owned custody model.
	CustodyBoundaryID string `json:"custody_boundary_id"`
	// FeeModelID identifies the deployment-owned fee model.
	FeeModelID string `json:"fee_model_id"`
	// WithdrawalPolicyID identifies the deployment-owned withdrawal or payout policy.
	WithdrawalPolicyID string `json:"withdrawal_policy_id,omitempty"`
	// ExternalSignerID identifies the deployment-owned external signer boundary.
	ExternalSignerID string `json:"external_signer_id,omitempty"`
	// LiabilityModelID identifies the accepted responsibility model.
	LiabilityModelID string `json:"liability_model_id"`
	// RecordedFixtureSetID identifies the recorded provider fixture set used for schema verification.
	RecordedFixtureSetID string `json:"recorded_fixture_set_id,omitempty"`
	// LiveSandboxProbeID identifies the latest redacted sandbox probe.
	LiveSandboxProbeID string `json:"live_sandbox_probe_id,omitempty"`
	// Notes stores bounded no-secret operator rationale.
	Notes string `json:"notes,omitempty"`
}

// DeploymentAdapterContractResult returns the registered contract and local validation findings.
type DeploymentAdapterContractResult struct {
	// GeneratedAt is the UTC time when the result was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether the contract passed local registration checks.
	Allowed bool `json:"allowed"`
	// Contract is the normalized contract record.
	Contract DeploymentAdapterContract `json:"contract"`
	// Findings lists registration blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// LiveExternalExecutionRequest describes a live-capable handoff to a deployment-owned adapter without raw secrets.
type LiveExternalExecutionRequest struct {
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// ContractID selects the deployment adapter contract that must authorize the handoff.
	ContractID string `json:"contract_id"`
	// Provider identifies the payment processor, exchange, wallet bridge, or smart-contract adapter.
	Provider string `json:"provider,omitempty"`
	// Country is the operator-reviewed country or region relevant to KYC, payout, remittance, or merchant-category policy.
	Country string `json:"country,omitempty"`
	// MerchantCategory classifies checkout or counterparty domain, including adult, casino, gambling, tickets, ecommerce, SaaS, and gaming.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// ExchangeAccountID identifies the exchange account used for live exchange and withdrawal handoff.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID identifies the wallet used for signer, staking, withdrawal, or smart-contract handoff.
	WalletID string `json:"wallet_id,omitempty"`
	// Chain identifies the blockchain network when a wallet or smart contract is involved.
	Chain string `json:"chain,omitempty"`
	// Asset is the base asset, fiat currency, token, or instrument.
	Asset string `json:"asset"`
	// QuoteAsset identifies the quote asset or settlement currency.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the human-readable positive amount sent to the external adapter.
	Amount string `json:"amount"`
	// Side is buy, sell, transfer, stake, unstake, approve, swap, or another bounded operation verb.
	Side string `json:"side,omitempty"`
	// Symbol is the exchange symbol or chain instrument name when available.
	Symbol string `json:"symbol,omitempty"`
	// RecipientAddress stores a bounded public recipient address for withdrawals or transfers.
	RecipientAddress string `json:"recipient_address,omitempty"`
	// ContractAddress stores a bounded public contract address for on-chain handoff.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method stores the contract, staking, exchange, or provider operation method.
	Method string `json:"method,omitempty"`
	// Recurrence stores once, monthly, yearly, or provider_managed for recurring payment handoff.
	Recurrence string `json:"recurrence,omitempty"`
	// SlippageBps stores maximum slippage for swaps or exchange orders.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// MaxFee stores the bounded human-readable maximum network, withdrawal, or provider fee.
	MaxFee string `json:"max_fee,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the instruction that caused the handoff.
	UserCommand string `json:"user_command,omitempty"`
	// RelatedFinancialOperationID links the handoff to the financial ledger row that explains the command.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedActionID links the handoff to a crypto action row.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// GrantedScopes lists explicit local scopes accepted by the operator for this handoff.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit provider, regional, restricted-use, custody, fee, withdrawal, and responsibility acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for live-capable handoff readiness.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns policy, envelope, and checklist data without declaring readiness.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or agent subsystem that created the request.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator rationale.
	Note string `json:"note,omitempty"`
}

// LiveExternalExecutionEnvelope is the no-secret payload that may be passed to a deployment-owned adapter.
type LiveExternalExecutionEnvelope struct {
	// EnvelopeID is the deterministic local handoff identifier.
	EnvelopeID string `json:"envelope_id"`
	// CreatedAt is the UTC time when the envelope was created.
	CreatedAt time.Time `json:"created_at"`
	// OperationKind is the normalized live operation kind.
	OperationKind string `json:"operation_kind"`
	// ContractID is the deployment adapter contract used for policy evaluation.
	ContractID string `json:"contract_id"`
	// Provider is the normalized provider key.
	Provider string `json:"provider,omitempty"`
	// Environment is copied from the deployment adapter contract.
	Environment string `json:"environment,omitempty"`
	// EndpointReference is a non-secret pointer to the deployment-owned adapter endpoint.
	EndpointReference string `json:"endpoint_reference,omitempty"`
	// CredentialReference is a non-secret pointer to deployment-owned provider credentials.
	CredentialReference string `json:"credential_reference,omitempty"`
	// WebhookSecretReference is a non-secret pointer to webhook verification material.
	WebhookSecretReference string `json:"webhook_secret_reference,omitempty"`
	// Payload contains bounded no-secret operation fields.
	Payload map[string]string `json:"payload"`
	// UserCommandDigestSHA256 fingerprints the user instruction that caused the handoff.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// UserCommandPreview stores a bounded redacted instruction excerpt.
	UserCommandPreview string `json:"user_command_preview,omitempty"`
	// PayloadDigestSHA256 fingerprints the no-secret payload fields.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
}

// LiveExternalExecutionResult describes whether a handoff is ready for a deployment-owned live adapter.
type LiveExternalExecutionResult struct {
	// GeneratedAt is the UTC time when the result was created.
	GeneratedAt time.Time `json:"generated_at"`
	// ReadyForExternalDispatch reports whether all local gates have passed and the operator chose a non-dry-run handoff.
	ReadyForExternalDispatch bool `json:"ready_for_external_dispatch"`
	// DryRun reports whether this is a preview only.
	DryRun bool `json:"dry_run"`
	// RequiredScopes lists scopes required for this operation kind.
	RequiredScopes []string `json:"required_scopes"`
	// Envelope is the no-secret external adapter payload.
	Envelope LiveExternalExecutionEnvelope `json:"envelope"`
	// Contract stores the matched deployment adapter contract when found.
	Contract *DeploymentAdapterContract `json:"contract,omitempty"`
	// Gates lists the local deployment and policy gates used for readiness.
	Gates []PaymentProviderExecutionGate `json:"gates"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the execution boundary.
	Explanation string `json:"explanation"`
}

// OpeningBalanceRecord stores an operator-reviewed accounting baseline for one asset.
type OpeningBalanceRecord struct {
	// ID is the stable local opening balance identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the row was recorded.
	CreatedAt time.Time `json:"created_at"`
	// AsOf is the accounting timestamp represented by this balance.
	AsOf time.Time `json:"as_of"`
	// Provider identifies the exchange, wallet provider, or local custody surface.
	Provider string `json:"provider,omitempty"`
	// AccountID identifies the exchange account or wallet id associated with this baseline.
	AccountID string `json:"account_id,omitempty"`
	// Asset is the asset or currency symbol.
	Asset string `json:"asset"`
	// Quantity is the human-readable positive balance quantity.
	Quantity string `json:"quantity"`
	// CostBasis is the optional total local cost basis for this balance.
	CostBasis string `json:"cost_basis,omitempty"`
	// QuoteAsset is the reporting currency used by CostBasis.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Jurisdiction is the operator-selected accounting or tax jurisdiction label.
	Jurisdiction string `json:"jurisdiction,omitempty"`
	// SourceDigestSHA256 fingerprints an external source statement without exposing the original reference.
	SourceDigestSHA256 string `json:"source_digest_sha256,omitempty"`
	// Actor identifies the UI, CLI, importer, or worker that recorded the baseline.
	Actor string `json:"actor,omitempty"`
	// Findings stores baseline validation warnings and blockers.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// OpeningBalanceRequest carries no-secret opening-balance import data.
type OpeningBalanceRequest struct {
	// Provider identifies the provider or custody surface.
	Provider string `json:"provider,omitempty"`
	// AccountID identifies the local exchange account or wallet id.
	AccountID string `json:"account_id,omitempty"`
	// Asset is the asset or currency symbol.
	Asset string `json:"asset"`
	// Quantity is a positive decimal balance quantity.
	Quantity string `json:"quantity"`
	// CostBasis is an optional positive decimal total cost basis.
	CostBasis string `json:"cost_basis,omitempty"`
	// QuoteAsset is the reporting currency used by CostBasis.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Jurisdiction is an operator-reviewed accounting or tax jurisdiction label.
	Jurisdiction string `json:"jurisdiction,omitempty"`
	// SourceReference stores an external statement, import, or source reference that will be hashed and discarded.
	SourceReference string `json:"source_reference,omitempty"`
	// AsOf is the accounting timestamp represented by this balance.
	AsOf time.Time `json:"as_of,omitempty"`
	// GrantedScopes lists explicit scopes accepted by the operator.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit accounting-baseline responsibility acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for persistence.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun previews validation without persistence.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or worker.
	Actor string `json:"actor,omitempty"`
}

// OpeningBalanceResult returns a normalized opening-balance record and validation findings.
type OpeningBalanceResult struct {
	// GeneratedAt is the UTC time when the result was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether the request passed local policy.
	Allowed bool `json:"allowed"`
	// DryRun reports whether the row was previewed without persistence.
	DryRun bool `json:"dry_run"`
	// Persisted reports whether the row was written to the workspace.
	Persisted bool `json:"persisted"`
	// RequiredScopes lists scopes required for persistence.
	RequiredScopes []string `json:"required_scopes"`
	// Record is the normalized opening-balance row.
	Record OpeningBalanceRecord `json:"record"`
	// Findings lists validation blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// TaxLotExportRequest filters a jurisdiction-specific tax-lot export report.
type TaxLotExportRequest struct {
	// Provider optionally limits rows to one provider.
	Provider string `json:"provider,omitempty"`
	// AccountID optionally limits rows to one exchange account or wallet id.
	AccountID string `json:"account_id,omitempty"`
	// Asset optionally limits rows to one base asset.
	Asset string `json:"asset,omitempty"`
	// QuoteAsset optionally limits rows to one quote/reporting currency.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Jurisdiction optionally annotates the report with an operator-selected jurisdiction label.
	Jurisdiction string `json:"jurisdiction,omitempty"`
}

// TaxLotExportReport returns accounting rows suitable for downstream CSV, spreadsheet, or tax-tool adapters.
type TaxLotExportReport struct {
	// GeneratedAt is the UTC time when the report was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Jurisdiction is the operator-selected jurisdiction label.
	Jurisdiction string `json:"jurisdiction,omitempty"`
	// OpeningBalances contains matching accounting baselines.
	OpeningBalances []OpeningBalanceRecord `json:"opening_balances"`
	// CostBasisRows contains matching provider cost-basis rows.
	CostBasisRows []ProviderPnLAttributionRecord `json:"cost_basis_rows"`
	// CashFlows contains matching deposits, withdrawals, rewards, rebates, and fee adjustments.
	CashFlows []PortfolioCashFlowRecord `json:"cash_flows"`
	// Summary stores compact report counters.
	Summary map[string]int `json:"summary"`
	// Findings lists caveats and missing-source warnings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the non-advisory export boundary.
	Explanation string `json:"explanation"`
}

// UpsertDeploymentAdapterContract validates and stores a no-secret deployment adapter contract.
func (s *Store) UpsertDeploymentAdapterContract(request DeploymentAdapterContractRequest) (DeploymentAdapterContractResult, error) {
	if s == nil {
		return DeploymentAdapterContractResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	contract := normalizeDeploymentAdapterContractRequest(request, now)
	findings := evaluateDeploymentAdapterContract(contract)
	contract.Findings = findings
	allowed := !hasBlocker(findings)
	result := DeploymentAdapterContractResult{GeneratedAt: now, Allowed: allowed, Contract: contract, Findings: findings}
	if !allowed {
		return result, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return DeploymentAdapterContractResult{}, err
	}
	workspace.ensure()
	replaced := false
	for i := range workspace.DeploymentAdapterContracts {
		if workspace.DeploymentAdapterContracts[i].ID == contract.ID {
			contract.CreatedAt = workspace.DeploymentAdapterContracts[i].CreatedAt
			workspace.DeploymentAdapterContracts[i] = contract
			replaced = true
			break
		}
	}
	if !replaced {
		workspace.DeploymentAdapterContracts = append([]DeploymentAdapterContract{contract}, workspace.DeploymentAdapterContracts...)
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return DeploymentAdapterContractResult{}, err
	}
	return result, nil
}

// BuildLiveExternalExecutionHandoff validates a live-capable no-secret handoff to a deployment-owned adapter.
func (s *Store) BuildLiveExternalExecutionHandoff(request LiveExternalExecutionRequest) (LiveExternalExecutionResult, error) {
	if s == nil {
		return LiveExternalExecutionResult{}, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return LiveExternalExecutionResult{}, err
	}
	return BuildLiveExternalExecutionHandoff(workspace, request, time.Now().UTC()), nil
}

// BuildLiveExternalExecutionHandoff validates a live-capable no-secret handoff from an explicit workspace snapshot.
func BuildLiveExternalExecutionHandoff(workspace Workspace, request LiveExternalExecutionRequest, now time.Time) LiveExternalExecutionResult {
	workspace.ensure()
	request = normalizeLiveExternalExecutionRequest(request)
	contract, found := findDeploymentAdapterContract(workspace.DeploymentAdapterContracts, request.ContractID)
	findings := make([]PolicyFinding, 0, 12)
	gates := make([]PaymentProviderExecutionGate, 0, 12)
	if !liveOperationSupported(request.OperationKind) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "live_operation_invalid", Message: "Unsupported live operation kind."})
	}
	if !found {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "adapter_contract_missing", Message: "No active deployment adapter contract matched the request."})
		gates = append(gates, paymentGate("adapter_contract", "Deployment adapter contract", "blocked", "missing"))
	} else {
		gates = append(gates, paymentGate("adapter_contract", "Deployment adapter contract", "ready", contract.ID))
		findings = append(findings, evaluateContractAgainstLiveRequest(contract, request)...)
		gates = append(gates, liveContractGates(contract, request)...)
	}
	if request.Amount == "" || !positiveDecimal(request.Amount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "amount_invalid", Message: "A positive amount is required for live-capable handoff."})
	}
	if request.Asset == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "asset_required", Message: "Asset, currency, or token symbol is required."})
	}
	if request.OperationKind == LiveOperationExchangeOrder && request.ExchangeAccountID == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_account_required", Message: "Exchange order handoff requires an exchange account id."})
	}
	if (request.OperationKind == LiveOperationStakingTransaction || request.OperationKind == LiveOperationSmartContractCall) && request.WalletID == "" && request.RecipientAddress == "" && request.ContractAddress == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_or_contract_required", Message: "Signer, staking, and contract handoff requires wallet, recipient, or contract evidence."})
	}
	requiredScopes := liveExternalExecutionRequiredScopes(request.OperationKind)
	if !request.DryRun {
		if !request.TermsAccepted {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "terms_not_accepted", Message: "Live-capable handoff requires explicit provider, KYC, region, sanctions, merchant-category, custody, fee, withdrawal, and responsibility acceptance."})
		}
		if !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "confirmation_required", Message: "Live-capable handoff requires confirmation and APPLY."})
		}
		for _, scope := range requiredScopes {
			if !contains(request.GrantedScopes, scope) {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "scope_missing", Message: "Missing required scope: " + scope})
			}
		}
	}
	envelope := buildLiveExternalExecutionEnvelope(contract, request, now)
	ready := !request.DryRun && !hasBlocker(findings)
	explanation := "This layer does not store raw keys or provider secrets and does not embed generic provider-specific live clients. It produces a no-secret, policy-gated envelope that a deployment-owned adapter can execute after it implements current provider terms, KYC/region policy, sanctions screening, webhook verification, custody boundaries, fee and withdrawal policy, and signer controls."
	return LiveExternalExecutionResult{GeneratedAt: now, ReadyForExternalDispatch: ready, DryRun: request.DryRun, RequiredScopes: requiredScopes, Envelope: envelope, Contract: contractPointer(contract, found), Gates: gates, Findings: findings, Explanation: explanation}
}

// RecordOpeningBalance validates and optionally persists one accounting opening balance.
func (s *Store) RecordOpeningBalance(request OpeningBalanceRequest) (OpeningBalanceResult, error) {
	if s == nil {
		return OpeningBalanceResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	record, findings := buildOpeningBalanceRecord(request, now)
	allowed := !hasBlocker(findings)
	persisted := false
	if allowed && !request.DryRun {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return OpeningBalanceResult{}, err
		}
		workspace.ensure()
		workspace.OpeningBalances = append([]OpeningBalanceRecord{record}, workspace.OpeningBalances...)
		if len(workspace.OpeningBalances) > s.maxActions {
			workspace.OpeningBalances = workspace.OpeningBalances[:s.maxActions]
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return OpeningBalanceResult{}, err
		}
		persisted = true
	}
	return OpeningBalanceResult{GeneratedAt: now, Allowed: allowed, DryRun: request.DryRun, Persisted: persisted, RequiredScopes: []string{"accounting.opening_balance.import"}, Record: record, Findings: findings}, nil
}

// BuildTaxLotExportReport creates a no-secret export view for downstream tax or accounting tooling.
func BuildTaxLotExportReport(workspace Workspace, request TaxLotExportRequest, now time.Time) TaxLotExportReport {
	workspace.ensure()
	request.Provider = normalizeProvider(request.Provider)
	request.AccountID = strings.TrimSpace(request.AccountID)
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Jurisdiction = bounded(strings.ToUpper(strings.TrimSpace(request.Jurisdiction)), 32)
	opening := make([]OpeningBalanceRecord, 0)
	pnl := make([]ProviderPnLAttributionRecord, 0)
	flows := make([]PortfolioCashFlowRecord, 0)
	for _, row := range workspace.OpeningBalances {
		if openingBalanceMatches(row, request) {
			opening = append(opening, row)
		}
	}
	for _, row := range workspace.ProviderPnLAttributions {
		if pnlTaxRowMatches(row, request) {
			pnl = append(pnl, row)
		}
	}
	for _, row := range workspace.PortfolioCashFlows {
		if cashFlowTaxRowMatches(row, request) {
			flows = append(flows, row)
		}
	}
	findings := []PolicyFinding{{Severity: "warning", Code: "tax_export_not_advice", Message: "This export is evidence aggregation only and does not encode jurisdiction-specific tax advice."}}
	if len(opening) == 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "opening_balance_missing", Message: "No opening balance matched the filter; realized tax-lot calculations may be incomplete."})
	}
	sort.SliceStable(opening, func(i, j int) bool { return opening[i].AsOf.Before(opening[j].AsOf) })
	sort.SliceStable(pnl, func(i, j int) bool { return pnl[i].TradeTime.Before(pnl[j].TradeTime) })
	sort.SliceStable(flows, func(i, j int) bool { return flows[i].FlowTime.Before(flows[j].FlowTime) })
	return TaxLotExportReport{GeneratedAt: now, Jurisdiction: request.Jurisdiction, OpeningBalances: opening, CostBasisRows: pnl, CashFlows: flows, Summary: map[string]int{"opening_balances": len(opening), "cost_basis_rows": len(pnl), "cash_flows": len(flows)}, Findings: findings, Explanation: "Use this report as normalized evidence for a deployment-specific accounting adapter. It aggregates opening balances, provider PnL rows, and external cash flows but does not determine tax treatment."}
}

// BuildTaxLotExportReport creates a no-secret export view from the current store snapshot.
func (s *Store) BuildTaxLotExportReport(request TaxLotExportRequest) (TaxLotExportReport, error) {
	if s == nil {
		return TaxLotExportReport{}, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return TaxLotExportReport{}, err
	}
	return BuildTaxLotExportReport(workspace, request, time.Now().UTC()), nil
}

func normalizeDeploymentAdapterContractRequest(request DeploymentAdapterContractRequest, now time.Time) DeploymentAdapterContract {
	contract := DeploymentAdapterContract{ID: strings.TrimSpace(request.ID), CreatedAt: now, UpdatedAt: now, Status: normalizeStatus(request.Status), AdapterKind: normalizeAdapterKind(request.AdapterKind), Provider: normalizeProvider(request.Provider), Environment: strings.ToLower(strings.TrimSpace(request.Environment)), OperationKinds: normalizeLiveOperationKinds(request.OperationKinds), Countries: normalizeListUpper(request.Countries), MerchantCategories: normalizeListLower(request.MerchantCategories), HighRiskMerchantCategories: normalizeListLower(request.HighRiskMerchantCategories), AssetAllowlist: normalizeAssets(request.AssetAllowlist), EndpointReference: normalizeReference(request.EndpointReference), CredentialReference: normalizeReference(request.CredentialReference), WebhookSecretReference: normalizeReference(request.WebhookSecretReference), KYCPolicyID: bounded(request.KYCPolicyID, 120), RegionPolicyID: bounded(request.RegionPolicyID, 120), SanctionsPolicyID: bounded(request.SanctionsPolicyID, 120), MerchantCategoryPolicyID: bounded(request.MerchantCategoryPolicyID, 120), CustodyBoundaryID: bounded(request.CustodyBoundaryID, 120), FeeModelID: bounded(request.FeeModelID, 120), WithdrawalPolicyID: bounded(request.WithdrawalPolicyID, 120), ExternalSignerID: bounded(request.ExternalSignerID, 120), LiabilityModelID: bounded(request.LiabilityModelID, 120), RecordedFixtureSetID: bounded(request.RecordedFixtureSetID, 120), LiveSandboxProbeID: bounded(request.LiveSandboxProbeID, 120), Notes: bounded(request.Notes, 500)}
	if contract.ID == "" {
		contract.ID = stableID("adapter", contract.AdapterKind, contract.Provider, contract.Environment, contract.EndpointReference, strings.Join(contract.OperationKinds, ","))
	}
	return contract
}

func evaluateDeploymentAdapterContract(contract DeploymentAdapterContract) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 12)
	if contract.AdapterKind == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "adapter_kind_required", Message: "Adapter kind is required."})
	}
	if contract.Provider == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_required", Message: "Provider is required."})
	}
	if contract.EndpointReference == "" || !validReference(contract.EndpointReference) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "endpoint_reference_invalid", Message: "Endpoint reference must use env:NAME or vault:NAME form."})
	}
	if contract.CredentialReference == "" || !validReference(contract.CredentialReference) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "credential_reference_invalid", Message: "Credential reference must use env:NAME or vault:NAME form."})
	}
	if contract.WebhookSecretReference == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "webhook_secret_reference_missing", Message: "Webhook verification reference is recommended for provider callbacks and settlement reconciliation."})
	} else if !validReference(contract.WebhookSecretReference) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_secret_reference_invalid", Message: "Webhook secret reference must use env:NAME or vault:NAME form."})
	}
	for _, item := range []struct{ id, code, label string }{{contract.KYCPolicyID, "kyc_policy_missing", "KYC policy"}, {contract.RegionPolicyID, "region_policy_missing", "Region policy"}, {contract.SanctionsPolicyID, "sanctions_policy_missing", "Sanctions policy"}, {contract.MerchantCategoryPolicyID, "merchant_category_policy_missing", "Merchant-category policy"}, {contract.CustodyBoundaryID, "custody_boundary_missing", "Custody boundary"}, {contract.FeeModelID, "fee_model_missing", "Fee model"}, {contract.LiabilityModelID, "liability_model_missing", "Liability model"}} {
		if strings.TrimSpace(item.id) == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: item.code, Message: item.label + " identifier is required."})
		}
	}
	if len(contract.OperationKinds) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "operation_kinds_required", Message: "At least one live operation kind is required."})
	}
	if contract.AdapterKind == AdapterKindWalletSigner || contract.AdapterKind == AdapterKindSmartContract || contains(contract.OperationKinds, LiveOperationStakingTransaction) || contains(contract.OperationKinds, LiveOperationSmartContractCall) {
		if contract.ExternalSignerID == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "external_signer_missing", Message: "Wallet, staking, and smart-contract adapters require an external signer boundary."})
		}
	}
	if contains(contract.OperationKinds, LiveOperationWithdrawal) && contract.WithdrawalPolicyID == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "withdrawal_policy_missing", Message: "Withdrawal-capable adapters require a withdrawal policy identifier."})
	}
	if contract.RecordedFixtureSetID == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "recorded_fixture_set_missing", Message: "Recorded fixtures are strongly recommended before production handoff."})
	}
	if contract.LiveSandboxProbeID == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "sandbox_probe_missing", Message: "A redacted sandbox probe should be attached before production handoff."})
	}
	return findings
}

func normalizeAdapterKind(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case AdapterKindPaymentProvider, "payment", "payments":
		return AdapterKindPaymentProvider
	case AdapterKindExchange, "exchange_provider":
		return AdapterKindExchange
	case AdapterKindWalletSigner, "wallet", "walletconnect", "hardware_wallet", "signer":
		return AdapterKindWalletSigner
	case AdapterKindSmartContract, "contract", "smart_contract_call":
		return AdapterKindSmartContract
	default:
		return ""
	}
}

func normalizeLiveExternalExecutionRequest(request LiveExternalExecutionRequest) LiveExternalExecutionRequest {
	request.OperationKind = normalizeLiveOperationKind(request.OperationKind)
	request.ContractID = strings.TrimSpace(request.ContractID)
	request.Provider = normalizeProvider(request.Provider)
	request.Country = strings.ToUpper(strings.TrimSpace(request.Country))
	request.MerchantCategory = strings.ToLower(strings.TrimSpace(request.MerchantCategory))
	request.ExchangeAccountID = bounded(request.ExchangeAccountID, 120)
	request.WalletID = bounded(request.WalletID, 120)
	request.Chain = normalizeToken(request.Chain)
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Amount = bounded(request.Amount, 80)
	request.Side = strings.ToLower(strings.TrimSpace(request.Side))
	request.Symbol = strings.ToUpper(strings.TrimSpace(request.Symbol))
	request.RecipientAddress = bounded(request.RecipientAddress, 160)
	request.ContractAddress = bounded(request.ContractAddress, 160)
	request.Method = bounded(request.Method, 120)
	request.Recurrence = normalizeRecurrence(request.Recurrence)
	request.MaxFee = bounded(request.MaxFee, 80)
	request.UserCommand = bounded(request.UserCommand, 500)
	request.RelatedFinancialOperationID = bounded(request.RelatedFinancialOperationID, 120)
	request.RelatedActionID = bounded(request.RelatedActionID, 120)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

func normalizeLiveOperationKinds(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		kind := normalizeLiveOperationKind(value)
		if kind == "" || seen[kind] {
			continue
		}
		seen[kind] = true
		out = append(out, kind)
	}
	sort.Strings(out)
	return out
}

func normalizeLiveOperationKind(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case LiveOperationPaymentCheckout, "payment", "checkout", "casino_checkout", "adult_checkout", "gambling_checkout":
		return LiveOperationPaymentCheckout
	case LiveOperationRemittance, "p2p", "transfer_money":
		return LiveOperationRemittance
	case LiveOperationExchangeOrder, "order", "trade", "live_order":
		return LiveOperationExchangeOrder
	case LiveOperationWithdrawal, "withdraw", "payout":
		return LiveOperationWithdrawal
	case LiveOperationStakingTransaction, "stake", "unstake", "delegation":
		return LiveOperationStakingTransaction
	case LiveOperationSmartContractCall, "contract_call", "smart_contract":
		return LiveOperationSmartContractCall
	default:
		return ""
	}
}

func liveOperationSupported(kind string) bool {
	switch kind {
	case LiveOperationPaymentCheckout, LiveOperationRemittance, LiveOperationExchangeOrder, LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall:
		return true
	default:
		return false
	}
}

func findDeploymentAdapterContract(contracts []DeploymentAdapterContract, id string) (DeploymentAdapterContract, bool) {
	id = strings.TrimSpace(id)
	for _, contract := range contracts {
		if contract.ID == id && contract.Status == "active" {
			return contract, true
		}
	}
	return DeploymentAdapterContract{}, false
}

func evaluateContractAgainstLiveRequest(contract DeploymentAdapterContract, request LiveExternalExecutionRequest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 10)
	if !contains(contract.OperationKinds, request.OperationKind) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "operation_not_allowed_by_contract", Message: "The selected deployment adapter contract does not allow this operation kind."})
	}
	if request.Provider != "" && contract.Provider != "" && request.Provider != contract.Provider {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_contract_mismatch", Message: "Request provider does not match the deployment adapter contract provider."})
	}
	if request.Country != "" && len(contract.Countries) > 0 && !contains(contract.Countries, request.Country) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "country_not_allowed", Message: "Request country is not allowed by the deployment adapter contract."})
	}
	if request.MerchantCategory != "" {
		if isHighRiskMerchantCategory(request.MerchantCategory) {
			if !contains(contract.HighRiskMerchantCategories, request.MerchantCategory) {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "high_risk_category_not_allowed", Message: "High-risk merchant category is not explicitly allowed by the deployment adapter contract."})
			}
		} else if len(contract.MerchantCategories) > 0 && !contains(contract.MerchantCategories, request.MerchantCategory) {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "merchant_category_not_allowed", Message: "Merchant category is not allowed by the deployment adapter contract."})
		}
	}
	if request.Asset != "" && len(contract.AssetAllowlist) > 0 && !contains(contract.AssetAllowlist, request.Asset) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "asset_not_allowed", Message: "Asset is not allowed by the deployment adapter contract."})
	}
	return findings
}

func liveContractGates(contract DeploymentAdapterContract, request LiveExternalExecutionRequest) []PaymentProviderExecutionGate {
	gates := []PaymentProviderExecutionGate{
		paymentGate("kyc_policy", "KYC/account policy", readyOrBlocked(contract.KYCPolicyID != ""), contract.KYCPolicyID),
		paymentGate("region_policy", "Region policy", readyOrBlocked(contract.RegionPolicyID != ""), contract.RegionPolicyID),
		paymentGate("sanctions_policy", "Sanctions screening", readyOrBlocked(contract.SanctionsPolicyID != ""), contract.SanctionsPolicyID),
		paymentGate("merchant_category_policy", "Merchant-category policy", readyOrBlocked(contract.MerchantCategoryPolicyID != ""), contract.MerchantCategoryPolicyID),
		paymentGate("custody_boundary", "Custody boundary", readyOrBlocked(contract.CustodyBoundaryID != ""), contract.CustodyBoundaryID),
		paymentGate("fee_model", "Fee model", readyOrBlocked(contract.FeeModelID != ""), contract.FeeModelID),
		paymentGate("liability_model", "Responsibility model", readyOrBlocked(contract.LiabilityModelID != ""), contract.LiabilityModelID),
		paymentGate("fixtures", "Recorded fixture set", readyOrReview(contract.RecordedFixtureSetID != ""), contract.RecordedFixtureSetID),
		paymentGate("sandbox_probe", "Live sandbox probe", readyOrReview(contract.LiveSandboxProbeID != ""), contract.LiveSandboxProbeID),
	}
	if request.OperationKind == LiveOperationWithdrawal {
		gates = append(gates, paymentGate("withdrawal_policy", "Withdrawal policy", readyOrBlocked(contract.WithdrawalPolicyID != ""), contract.WithdrawalPolicyID))
	}
	if request.OperationKind == LiveOperationStakingTransaction || request.OperationKind == LiveOperationSmartContractCall {
		gates = append(gates, paymentGate("external_signer", "External signer boundary", readyOrBlocked(contract.ExternalSignerID != ""), contract.ExternalSignerID))
	}
	return gates
}

func readyOrReview(ok bool) string {
	if ok {
		return "ready"
	}
	return "review"
}

func liveExternalExecutionRequiredScopes(kind string) []string {
	switch kind {
	case LiveOperationPaymentCheckout:
		return []string{"live.payment.checkout"}
	case LiveOperationRemittance:
		return []string{"live.payment.remittance"}
	case LiveOperationExchangeOrder:
		return []string{"live.exchange.order"}
	case LiveOperationWithdrawal:
		return []string{"live.withdrawal"}
	case LiveOperationStakingTransaction:
		return []string{"live.wallet.sign", "live.defi.stake"}
	case LiveOperationSmartContractCall:
		return []string{"live.wallet.sign", "live.contract.call"}
	default:
		return []string{"live.operation"}
	}
}

func buildLiveExternalExecutionEnvelope(contract DeploymentAdapterContract, request LiveExternalExecutionRequest, now time.Time) LiveExternalExecutionEnvelope {
	payload := map[string]string{"operation_kind": request.OperationKind, "provider": request.Provider, "country": request.Country, "merchant_category": request.MerchantCategory, "exchange_account_id": request.ExchangeAccountID, "wallet_id": request.WalletID, "chain": request.Chain, "asset": request.Asset, "quote_asset": request.QuoteAsset, "amount": request.Amount, "side": request.Side, "symbol": request.Symbol, "recipient_address": request.RecipientAddress, "contract_address": request.ContractAddress, "method": request.Method, "recurrence": request.Recurrence, "max_fee": request.MaxFee, "related_financial_operation_id": request.RelatedFinancialOperationID, "related_action_id": request.RelatedActionID, "actor": request.Actor, "note": request.Note}
	if request.SlippageBps > 0 {
		payload["slippage_bps"] = strconv.Itoa(request.SlippageBps)
	}
	for key, value := range payload {
		if strings.TrimSpace(value) == "" {
			delete(payload, key)
		}
	}
	commandDigest := ""
	if request.UserCommand != "" {
		commandDigest = digestStrings(request.UserCommand)
	}
	envelope := LiveExternalExecutionEnvelope{EnvelopeID: stableID("live_handoff", request.OperationKind, request.ContractID, request.Provider, request.Asset, request.Amount, request.RelatedFinancialOperationID, now.Format(time.RFC3339Nano)), CreatedAt: now, OperationKind: request.OperationKind, ContractID: request.ContractID, Provider: firstNonEmpty(request.Provider, contract.Provider), Environment: contract.Environment, EndpointReference: contract.EndpointReference, CredentialReference: contract.CredentialReference, WebhookSecretReference: contract.WebhookSecretReference, Payload: payload, UserCommandDigestSHA256: commandDigest, UserCommandPreview: redactSensitiveText(request.UserCommand, 500)}
	envelope.PayloadDigestSHA256 = digestMap(payload)
	return envelope
}

func digestMap(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		parts = append(parts, key, values[key])
	}
	return digestStrings(parts...)
}

func contractPointer(contract DeploymentAdapterContract, ok bool) *DeploymentAdapterContract {
	if !ok {
		return nil
	}
	return &contract
}

func buildOpeningBalanceRecord(request OpeningBalanceRequest, now time.Time) (OpeningBalanceRecord, []PolicyFinding) {
	request.Provider = normalizeProvider(request.Provider)
	request.AccountID = bounded(request.AccountID, 120)
	request.Asset = normalizeAsset(request.Asset)
	request.Quantity = bounded(request.Quantity, 80)
	request.CostBasis = bounded(request.CostBasis, 80)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Jurisdiction = bounded(strings.ToUpper(strings.TrimSpace(request.Jurisdiction)), 32)
	request.Actor = bounded(request.Actor, 80)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	if request.AsOf.IsZero() {
		request.AsOf = now
	}
	findings := make([]PolicyFinding, 0, 8)
	if request.Asset == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "asset_required", Message: "Opening balance asset is required."})
	}
	if request.Quantity == "" || !positiveDecimal(request.Quantity) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "quantity_invalid", Message: "Opening balance quantity must be a positive decimal."})
	}
	if request.CostBasis != "" && !positiveDecimal(request.CostBasis) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "cost_basis_invalid", Message: "Cost basis must be a positive decimal when supplied."})
	}
	if !contains(request.GrantedScopes, "accounting.opening_balance.import") && !request.DryRun {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "scope_missing", Message: "Missing required scope: accounting.opening_balance.import"})
	}
	if !request.DryRun && (!request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "confirmation_required", Message: "Opening-balance import requires terms, confirmation, and APPLY."})
	}
	sourceDigest := ""
	if strings.TrimSpace(request.SourceReference) != "" {
		sourceDigest = digestStrings(request.SourceReference)
	}
	record := OpeningBalanceRecord{ID: stableID("openbal", request.Provider, request.AccountID, request.Asset, request.Quantity, request.CostBasis, request.AsOf.Format(time.RFC3339Nano)), CreatedAt: now, AsOf: request.AsOf, Provider: request.Provider, AccountID: request.AccountID, Asset: request.Asset, Quantity: request.Quantity, CostBasis: request.CostBasis, QuoteAsset: request.QuoteAsset, Jurisdiction: request.Jurisdiction, SourceDigestSHA256: sourceDigest, Actor: request.Actor, Findings: findings}
	return record, findings
}

func openingBalanceMatches(row OpeningBalanceRecord, request TaxLotExportRequest) bool {
	if request.Provider != "" && row.Provider != request.Provider {
		return false
	}
	if request.AccountID != "" && row.AccountID != request.AccountID {
		return false
	}
	if request.Asset != "" && row.Asset != request.Asset {
		return false
	}
	if request.QuoteAsset != "" && row.QuoteAsset != request.QuoteAsset {
		return false
	}
	if request.Jurisdiction != "" && row.Jurisdiction != "" && row.Jurisdiction != request.Jurisdiction {
		return false
	}
	return true
}

func pnlTaxRowMatches(row ProviderPnLAttributionRecord, request TaxLotExportRequest) bool {
	if request.Provider != "" && row.Provider != request.Provider {
		return false
	}
	if request.AccountID != "" && row.ExchangeAccountID != request.AccountID {
		return false
	}
	if request.Asset != "" && row.BaseAsset != request.Asset {
		return false
	}
	if request.QuoteAsset != "" && row.QuoteAsset != request.QuoteAsset {
		return false
	}
	return true
}

func cashFlowTaxRowMatches(row PortfolioCashFlowRecord, request TaxLotExportRequest) bool {
	if request.Provider != "" && row.Provider != request.Provider {
		return false
	}
	if request.AccountID != "" && row.ExchangeAccountID != request.AccountID && row.WalletID != request.AccountID {
		return false
	}
	if request.Asset != "" && row.Asset != request.Asset {
		return false
	}
	if request.QuoteAsset != "" && row.QuoteAsset != request.QuoteAsset {
		return false
	}
	return true
}

func normalizeListUpper(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		item := strings.ToUpper(strings.TrimSpace(value))
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func normalizeListLower(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		item := strings.ToLower(strings.TrimSpace(value))
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}
