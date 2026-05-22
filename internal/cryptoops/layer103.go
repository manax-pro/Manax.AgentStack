package cryptoops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// LiveDirectProviderStripe identifies the first-party Stripe HTTPS adapter.
	LiveDirectProviderStripe = "stripe"
	// LiveDirectProviderPayPal identifies the first-party PayPal Orders v2 HTTPS adapter.
	LiveDirectProviderPayPal = "paypal"
	// LiveDirectProviderBinance identifies the first-party Binance Spot REST order adapter.
	LiveDirectProviderBinance = "binance"
	// LiveDirectProviderKraken identifies the first-party Kraken Spot REST order adapter.
	LiveDirectProviderKraken = "kraken"
	// LiveDirectProviderKuCoin identifies the first-party KuCoin Spot REST order adapter.
	LiveDirectProviderKuCoin = "kucoin"
	// LiveDirectProviderBybit identifies the first-party Bybit V5 Spot REST order adapter.
	LiveDirectProviderBybit = "bybit"
	// LiveDirectProviderBitget identifies the first-party Bitget V2 Spot REST order adapter.
	LiveDirectProviderBitget = "bitget"
	// LiveDirectProviderCryptoCom identifies the first-party Crypto.com Exchange order adapter.
	LiveDirectProviderCryptoCom = "crypto_com"
	// LiveDirectProviderBitfinex identifies the first-party Bitfinex REST v2 order adapter.
	LiveDirectProviderBitfinex = "bitfinex"
	// LiveDirectProviderHTX identifies the first-party HTX/Huobi Spot REST order adapter.
	LiveDirectProviderHTX = "htx"
	// LiveDirectProviderUpbit identifies the first-party Upbit order adapter.
	LiveDirectProviderUpbit = "upbit"
	// LiveDirectProviderWalletConnectBridge identifies a deployment-owned WalletConnect or hardware-signer bridge endpoint.
	LiveDirectProviderWalletConnectBridge = "walletconnect_bridge"
	// LiveDirectProviderWiseBridge identifies a deployment-owned Wise-compatible remittance bridge endpoint.
	LiveDirectProviderWiseBridge = "wise_bridge"
	// LiveDirectProviderGenericBridge identifies a deployment-owned generic live adapter endpoint for providers without a stable built-in client.
	LiveDirectProviderGenericBridge = "generic_bridge"
	// LiveDirectExecutionEnabled is the exact environment value that permits non-dry-run network submission.
	LiveDirectExecutionEnabled = "enabled"
)

// LiveDirectProviderManifest describes one built-in direct adapter and the environment variables it needs.
type LiveDirectProviderManifest struct {
	// Provider is the normalized provider key accepted by the direct-dispatch API.
	Provider string `json:"provider"`
	// AdapterKind is payment_provider, exchange, wallet_signer, or smart_contract.
	AdapterKind string `json:"adapter_kind"`
	// OperationKinds lists live operation kinds implemented by this adapter.
	OperationKinds []string `json:"operation_kinds"`
	// RequiredEnv lists required environment variables for network submission.
	RequiredEnv []LiveDirectEnvVariable `json:"required_env"`
	// OptionalEnv lists optional environment variables that override endpoints or defaults.
	OptionalEnv []LiveDirectEnvVariable `json:"optional_env,omitempty"`
	// SafetyNotes summarizes the local dispatch boundary.
	SafetyNotes []string `json:"safety_notes"`
}

// LiveDirectEnvVariable documents one environment variable used by a direct adapter.
type LiveDirectEnvVariable struct {
	// Name is the exact environment variable name.
	Name string `json:"name"`
	// Secret reports whether the value must be treated as sensitive material.
	Secret bool `json:"secret"`
	// Purpose explains how the adapter uses the variable.
	Purpose string `json:"purpose"`
	// ExampleReference is the no-secret reference form used in deployment adapter contracts.
	ExampleReference string `json:"example_reference"`
}

// LiveDirectDispatchRequest asks Manax to build, and optionally submit, a governed direct provider call.
type LiveDirectDispatchRequest struct {
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// ContractID selects the active deployment adapter contract that authorizes this dispatch.
	ContractID string `json:"contract_id"`
	// Provider identifies stripe, paypal, binance, kraken, kucoin, bybit, bitget, crypto_com, bitfinex, htx, upbit, walletconnect_bridge, wise_bridge, or generic_bridge.
	Provider string `json:"provider"`
	// EndpointMode selects production or sandbox/testnet for exchange clients where the provider exposes a supported sandbox.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// Country is the deployment-reviewed region relevant to policy gates.
	Country string `json:"country,omitempty"`
	// MerchantCategory classifies the merchant or counterparty, including adult, casino, gambling, tickets, ecommerce, and SaaS.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// ExchangeAccountID links exchange dispatch to a non-secret exchange account row.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// WalletID links signer, staking, withdrawal, or contract dispatch to a wallet row.
	WalletID string `json:"wallet_id,omitempty"`
	// Chain identifies the blockchain network for signer, staking, withdrawal, or contract dispatch.
	Chain string `json:"chain,omitempty"`
	// Asset is the base asset, currency, or token symbol.
	Asset string `json:"asset"`
	// QuoteAsset identifies the quote or settlement asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the positive human-readable amount.
	Amount string `json:"amount"`
	// AmountMinor optionally supplies the fiat minor-unit amount used by checkout providers.
	AmountMinor string `json:"amount_minor,omitempty"`
	// Side is buy, sell, transfer, stake, unstake, approve, swap, or another bounded operation verb.
	Side string `json:"side,omitempty"`
	// Symbol is the exchange symbol or chain instrument name.
	Symbol string `json:"symbol,omitempty"`
	// OrderType is market, limit, or the provider-native order type.
	OrderType string `json:"order_type,omitempty"`
	// TimeInForce is an optional provider-neutral time-in-force hint for limit orders.
	TimeInForce string `json:"time_in_force,omitempty"`
	// ClientOrderID is an optional provider-visible idempotency or client order identifier.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// ProviderAccountID carries provider-specific account routing data, such as an HTX spot account id.
	ProviderAccountID string `json:"provider_account_id,omitempty"`
	// Price is the optional limit price.
	Price string `json:"price,omitempty"`
	// RecipientAddress is the public recipient address or beneficiary id for withdrawals and remittances.
	RecipientAddress string `json:"recipient_address,omitempty"`
	// ContractAddress is the public on-chain contract address.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method stores the contract method, staking method, payment provider method, or order method.
	Method string `json:"method,omitempty"`
	// Description stores a bounded product, order, remittance, staking, or contract-call description.
	Description string `json:"description,omitempty"`
	// SuccessURL is the browser return URL for checkout providers.
	SuccessURL string `json:"success_url,omitempty"`
	// CancelURL is the browser cancellation URL for checkout providers.
	CancelURL string `json:"cancel_url,omitempty"`
	// ReturnURL is the post-action callback URL for providers that do not use success/cancel split.
	ReturnURL string `json:"return_url,omitempty"`
	// IdempotencyKey is an operator-supplied retry key for payment providers.
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the instruction that caused the dispatch.
	UserCommand string `json:"user_command,omitempty"`
	// RelatedFinancialOperationID links the dispatch to a financial ledger row.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedActionID links the dispatch to a crypto action row.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// GrantedScopes lists explicit local scopes accepted by the operator.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit acceptance of provider, regional, restricted-use, custody, fee, withdrawal, and responsibility controls.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run submission.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns policy, request preview, and checklist data without network submission.
	DryRun bool `json:"dry_run"`
	// SubmitNetwork requests actual HTTP submission when DryRun is false and the global environment gate is enabled.
	SubmitNetwork bool `json:"submit_network"`
	// Actor identifies the UI, CLI, importer, or agent subsystem that created the request.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator rationale.
	Note string `json:"note,omitempty"`
}

// LiveDirectHTTPRequest stores a redacted preview of the provider HTTP request.
type LiveDirectHTTPRequest struct {
	// Method is the HTTP method used by the provider call.
	Method string `json:"method"`
	// URL is the provider endpoint without secret query fields.
	URL string `json:"url"`
	// Headers contains redacted request headers.
	Headers map[string]string `json:"headers,omitempty"`
	// BodyPreview contains a bounded body preview with secrets removed.
	BodyPreview string `json:"body_preview,omitempty"`
	// BodyDigestSHA256 fingerprints the exact request body that would be sent.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
}

// LiveDirectHTTPResponse stores a bounded redacted provider response summary.
type LiveDirectHTTPResponse struct {
	// StatusCode is the HTTP status returned by the provider.
	StatusCode int `json:"status_code"`
	// HeaderPreview stores non-secret response headers useful for reconciliation.
	HeaderPreview map[string]string `json:"header_preview,omitempty"`
	// BodyPreview contains a bounded provider response excerpt with obvious secrets removed.
	BodyPreview string `json:"body_preview,omitempty"`
	// BodyDigestSHA256 fingerprints the full provider response body.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
}

// LiveDirectDispatchRecord stores durable no-secret evidence for one direct-dispatch attempt.
type LiveDirectDispatchRecord struct {
	// ID is the stable local direct-dispatch identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the dispatch preview or submission was created.
	CreatedAt time.Time `json:"created_at"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationKind is the normalized live operation kind.
	OperationKind string `json:"operation_kind"`
	// ContractID identifies the deployment adapter contract used for policy evaluation.
	ContractID string `json:"contract_id"`
	// DryRun reports whether no network call was made.
	DryRun bool `json:"dry_run"`
	// Submitted reports whether an actual provider HTTP call was attempted.
	Submitted bool `json:"submitted"`
	// RequestDigestSHA256 fingerprints the redacted provider request preview.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// ResponseDigestSHA256 fingerprints the provider response body when a network call was attempted.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// HTTPStatusCode is the provider response status when a network call was attempted.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// UserCommandDigestSHA256 fingerprints the user instruction that caused the dispatch.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// RelatedFinancialOperationID links the dispatch to a financial ledger row.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedActionID links the dispatch to a crypto action row.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// Findings stores final validation findings without secrets.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// LiveDirectDispatchResult describes the policy outcome, request preview, and optional provider response.
type LiveDirectDispatchResult struct {
	// GeneratedAt is the UTC time when the result was created.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether all local gates passed for the requested direct dispatch.
	Allowed bool `json:"allowed"`
	// Submitted reports whether a provider HTTP request was attempted.
	Submitted bool `json:"submitted"`
	// DryRun reports whether this was a preview only.
	DryRun bool `json:"dry_run"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationKind is the normalized live operation kind.
	OperationKind string `json:"operation_kind"`
	// RequiredEnvironment lists required and optional environment variables for the selected provider.
	RequiredEnvironment LiveDirectProviderManifest `json:"required_environment"`
	// Handoff is the underlying deployment-contract and policy-gate evaluation.
	Handoff LiveExternalExecutionResult `json:"handoff"`
	// PreparedRequest is the redacted provider request preview.
	PreparedRequest *LiveDirectHTTPRequest `json:"prepared_request,omitempty"`
	// Response is the redacted provider response summary when a network call was attempted.
	Response *LiveDirectHTTPResponse `json:"response,omitempty"`
	// Record is the no-secret durable dispatch evidence row.
	Record LiveDirectDispatchRecord `json:"record"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes how direct live calls are gated.
	Explanation string `json:"explanation"`
}

type liveDirectPreparedRequest struct {
	preview LiveDirectHTTPRequest
	request *http.Request
}

// LiveDirectProviderManifests returns built-in provider manifests for environment-driven direct dispatch.
func LiveDirectProviderManifests() []LiveDirectProviderManifest {
	manifests := []LiveDirectProviderManifest{
		{Provider: LiveDirectProviderStripe, AdapterKind: AdapterKindPaymentProvider, OperationKinds: []string{LiveOperationPaymentCheckout}, RequiredEnv: []LiveDirectEnvVariable{{Name: "STRIPE_SECRET_KEY", Secret: true, Purpose: "Bearer secret key used for Stripe Checkout Session creation.", ExampleReference: "env:STRIPE_SECRET_KEY"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "STRIPE_API_BASE", Secret: false, Purpose: "Optional Stripe API base URL; defaults to https://api.stripe.com.", ExampleReference: "env:STRIPE_API_BASE"}}, SafetyNotes: []string{"Uses idempotency key when supplied.", "Does not store card data or provider secrets."}},
		{Provider: LiveDirectProviderPayPal, AdapterKind: AdapterKindPaymentProvider, OperationKinds: []string{LiveOperationPaymentCheckout}, RequiredEnv: []LiveDirectEnvVariable{{Name: "PAYPAL_CLIENT_ID", Secret: true, Purpose: "OAuth client id used to obtain a PayPal access token.", ExampleReference: "env:PAYPAL_CLIENT_ID"}, {Name: "PAYPAL_CLIENT_SECRET", Secret: true, Purpose: "OAuth client secret used to obtain a PayPal access token.", ExampleReference: "env:PAYPAL_CLIENT_SECRET"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "PAYPAL_API_BASE", Secret: false, Purpose: "PayPal API base URL; defaults to sandbox.", ExampleReference: "env:PAYPAL_API_BASE"}}, SafetyNotes: []string{"Creates Orders v2 payment orders.", "Does not persist OAuth tokens."}},
		{Provider: LiveDirectProviderBinance, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: []LiveDirectEnvVariable{{Name: "BINANCE_API_KEY", Secret: true, Purpose: "Binance API key used in X-MBX-APIKEY.", ExampleReference: "env:BINANCE_API_KEY"}, {Name: "BINANCE_API_SECRET", Secret: true, Purpose: "Binance HMAC secret used for signed Spot REST requests.", ExampleReference: "env:BINANCE_API_SECRET"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "BINANCE_API_BASE", Secret: false, Purpose: "Binance Spot REST base URL; defaults to https://api.binance.com.", ExampleReference: "env:BINANCE_API_BASE"}, {Name: "BINANCE_RECV_WINDOW_MS", Secret: false, Purpose: "Optional signed-request receive window.", ExampleReference: "env:BINANCE_RECV_WINDOW_MS"}}, SafetyNotes: []string{"Builds signed Spot REST order requests.", "Non-dry-run requires explicit local scope and global network gate."}},
		{Provider: LiveDirectProviderKraken, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: []LiveDirectEnvVariable{{Name: "KRAKEN_API_KEY", Secret: true, Purpose: "Kraken API-Key header value.", ExampleReference: "env:KRAKEN_API_KEY"}, {Name: "KRAKEN_API_SECRET", Secret: true, Purpose: "Base64 Kraken API secret used for API-Sign.", ExampleReference: "env:KRAKEN_API_SECRET"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "KRAKEN_API_BASE", Secret: false, Purpose: "Kraken Spot REST base URL; defaults to https://api.kraken.com.", ExampleReference: "env:KRAKEN_API_BASE"}}, SafetyNotes: []string{"Builds signed AddOrder requests with nonce.", "Response body is redacted and fingerprinted only."}},
		{Provider: LiveDirectProviderKuCoin, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("KUCOIN", true), SafetyNotes: []string{"Builds signed KuCoin spot order requests through the shared direct-live exchange client.", "Passphrase is required and remains in environment or vault state."}},
		{Provider: LiveDirectProviderBybit, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("BYBIT", false), SafetyNotes: []string{"Builds signed Bybit V5 spot order requests.", "Sandbox mode maps to Bybit testnet when endpoint_mode=sandbox."}},
		{Provider: LiveDirectProviderBitget, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("BITGET", true), SafetyNotes: []string{"Builds signed Bitget V2 spot order requests.", "Passphrase is required and remains outside workspace JSON."}},
		{Provider: LiveDirectProviderCryptoCom, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("CRYPTO_COM", false), SafetyNotes: []string{"Builds signed Crypto.com Exchange order requests.", "Provider signatures and API keys are redacted from previews."}},
		{Provider: LiveDirectProviderBitfinex, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("BITFINEX", false), SafetyNotes: []string{"Builds signed Bitfinex REST v2 order requests.", "Client order id is optional and provider-specific."}},
		{Provider: LiveDirectProviderHTX, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("HTX", false), OptionalEnv: []LiveDirectEnvVariable{{Name: "HTX_PROVIDER_ACCOUNT_ID", Secret: false, Purpose: "Optional HTX spot account id used when request.provider_account_id is empty.", ExampleReference: "env:HTX_PROVIDER_ACCOUNT_ID"}}, SafetyNotes: []string{"Builds signed HTX/Huobi spot order requests.", "HTX requires a provider account id for spot placement."}},
		{Provider: LiveDirectProviderUpbit, AdapterKind: AdapterKindExchange, OperationKinds: []string{LiveOperationExchangeOrder}, RequiredEnv: liveDirectExchangeEnv("UPBIT", false), SafetyNotes: []string{"Builds signed Upbit order requests for base-quantity orders.", "Upbit market buys that require quote-price order semantics remain blocked by the underlying direct client."}},
		{Provider: LiveDirectProviderWalletConnectBridge, AdapterKind: AdapterKindWalletSigner, OperationKinds: []string{LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}, RequiredEnv: []LiveDirectEnvVariable{{Name: "MANAX_WALLETCONNECT_BRIDGE_URL", Secret: false, Purpose: "Deployment-owned signer bridge endpoint.", ExampleReference: "env:MANAX_WALLETCONNECT_BRIDGE_URL"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "MANAX_WALLETCONNECT_BRIDGE_TOKEN", Secret: true, Purpose: "Optional bearer token for the signer bridge.", ExampleReference: "env:MANAX_WALLETCONNECT_BRIDGE_TOKEN"}}, SafetyNotes: []string{"Delegates signing to an external bridge; raw seed phrases are never accepted.", "Use transaction simulation before enabling non-dry-run bridge submission."}},
		{Provider: LiveDirectProviderWiseBridge, AdapterKind: AdapterKindPaymentProvider, OperationKinds: []string{LiveOperationRemittance}, RequiredEnv: []LiveDirectEnvVariable{{Name: "MANAX_WISE_BRIDGE_URL", Secret: false, Purpose: "Deployment-owned Wise-compatible remittance bridge endpoint.", ExampleReference: "env:MANAX_WISE_BRIDGE_URL"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "MANAX_WISE_BRIDGE_TOKEN", Secret: true, Purpose: "Optional bearer token for the remittance bridge.", ExampleReference: "env:MANAX_WISE_BRIDGE_TOKEN"}}, SafetyNotes: []string{"Keeps provider profile, quote, recipient, and funding details in a deployment-owned adapter.", "Manax stores only the redacted request and response evidence."}},
		{Provider: LiveDirectProviderGenericBridge, AdapterKind: AdapterKindPaymentProvider, OperationKinds: []string{LiveOperationPaymentCheckout, LiveOperationRemittance, LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}, RequiredEnv: []LiveDirectEnvVariable{{Name: "MANAX_GENERIC_LIVE_ADAPTER_URL", Secret: false, Purpose: "Deployment-owned generic live adapter endpoint.", ExampleReference: "env:MANAX_GENERIC_LIVE_ADAPTER_URL"}}, OptionalEnv: []LiveDirectEnvVariable{{Name: "MANAX_GENERIC_LIVE_ADAPTER_TOKEN", Secret: true, Purpose: "Optional bearer token for the generic live adapter.", ExampleReference: "env:MANAX_GENERIC_LIVE_ADAPTER_TOKEN"}}, SafetyNotes: []string{"Use for providers whose current commercial terms require a custom deployment adapter.", "Direct browser and workspace state remain no-secret."}},
	}
	sort.SliceStable(manifests, func(i int, j int) bool { return manifests[i].Provider < manifests[j].Provider })
	return manifests
}

// BuildLiveDirectDispatch validates and optionally submits a governed direct provider call.
func (s *Store) BuildLiveDirectDispatch(ctx context.Context, request LiveDirectDispatchRequest, client *http.Client) (LiveDirectDispatchResult, error) {
	if s == nil {
		return LiveDirectDispatchResult{}, errors.New("crypto store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	request = normalizeLiveDirectDispatchRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return LiveDirectDispatchResult{}, err
	}
	handoff := BuildLiveExternalExecutionHandoff(workspace, request.toExternalRequest(), now)
	manifest, manifestFound := findLiveDirectManifest(request.Provider)
	findings := append([]PolicyFinding{}, handoff.Findings...)
	if !manifestFound {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "direct_provider_unsupported", Message: "No built-in direct provider or deployment bridge manifest matched the requested provider."})
	} else if !contains(manifest.OperationKinds, request.OperationKind) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "direct_operation_unsupported", Message: "The selected direct provider manifest does not support this operation kind."})
	}
	if len(findRawSecretText(request.UserCommand)) > 0 || len(findRawSecretText(request.Note)) > 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "raw_secret_text_rejected", Message: "Direct dispatch metadata must not contain seed phrases, private keys, provider secrets, or mnemonic material."})
	}
	findings = append(findings, validateLiveDirectGlobalGates(request, manifest)...)
	prepared, prepareFindings := prepareLiveDirectProviderRequest(ctx, request, manifest)
	findings = append(findings, prepareFindings...)
	allowed := !hasBlocker(findings) && handoff.ReadyForExternalDispatch
	submitted := false
	var response *LiveDirectHTTPResponse
	if allowed && request.SubmitNetwork && !request.DryRun {
		if client == nil {
			client = &http.Client{Timeout: 20 * time.Second}
		}
		if prepared.request == nil {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "http_request_missing", Message: "The selected direct adapter did not produce an HTTP request."})
			allowed = false
		} else {
			res, err := submitLiveDirectHTTPRequest(client, prepared.request)
			if err != nil {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_http_error", Message: bounded(err.Error(), 240)})
				allowed = false
			} else {
				response = &res
				submitted = true
				if res.StatusCode < 200 || res.StatusCode > 299 {
					findings = append(findings, PolicyFinding{Severity: "blocker", Code: "provider_http_status_not_success", Message: "Provider returned non-2xx status " + strconv.Itoa(res.StatusCode) + "."})
					allowed = false
				}
			}
		}
	}
	record := buildLiveDirectDispatchRecord(request, prepared.preview, response, findings, now, submitted)
	if request.SubmitNetwork || submitted {
		if err := s.recordLiveDirectDispatch(record, now); err != nil {
			return LiveDirectDispatchResult{}, err
		}
	}
	explanation := "Direct provider calls are available only behind deployment adapter contracts, environment-variable credentials, operator confirmation, required local scopes, and the MANAX_LIVE_DIRECT_EXECUTION=enabled global network gate. Raw private keys, seed phrases, card data, OAuth tokens, and API secrets are never accepted in WebUI JSON or workspace files."
	return LiveDirectDispatchResult{GeneratedAt: now, Allowed: allowed, Submitted: submitted, DryRun: request.DryRun, Provider: request.Provider, OperationKind: request.OperationKind, RequiredEnvironment: manifest, Handoff: handoff, PreparedRequest: &prepared.preview, Response: response, Record: record, Findings: findings, Explanation: explanation}, nil
}

func (s *Store) recordLiveDirectDispatch(record LiveDirectDispatchRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.LiveDirectDispatches = append([]LiveDirectDispatchRecord{record}, workspace.LiveDirectDispatches...)
	if len(workspace.LiveDirectDispatches) > s.maxActions {
		workspace.LiveDirectDispatches = workspace.LiveDirectDispatches[:s.maxActions]
	}
	workspace.UpdatedAt = now
	return s.saveLocked(workspace)
}

func normalizeLiveDirectDispatchRequest(request LiveDirectDispatchRequest) LiveDirectDispatchRequest {
	request.OperationKind = normalizeLiveOperationKind(request.OperationKind)
	request.ContractID = strings.TrimSpace(request.ContractID)
	request.Provider = normalizeLiveDirectProvider(request.Provider)
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" {
		request.EndpointMode = LiveExchangeEndpointProduction
	}
	request.Country = strings.ToUpper(strings.TrimSpace(request.Country))
	request.MerchantCategory = strings.ToLower(strings.TrimSpace(request.MerchantCategory))
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.WalletID = strings.TrimSpace(request.WalletID)
	request.Chain = strings.ToLower(strings.TrimSpace(request.Chain))
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Amount = bounded(request.Amount, 64)
	request.AmountMinor = bounded(request.AmountMinor, 64)
	request.Side = strings.ToLower(strings.TrimSpace(request.Side))
	request.Symbol = strings.ToUpper(strings.TrimSpace(request.Symbol))
	request.OrderType = strings.ToLower(strings.TrimSpace(request.OrderType))
	request.TimeInForce = strings.ToUpper(strings.TrimSpace(request.TimeInForce))
	request.ClientOrderID = bounded(request.ClientOrderID, 120)
	request.ProviderAccountID = bounded(request.ProviderAccountID, 120)
	request.Price = bounded(request.Price, 64)
	request.RecipientAddress = bounded(request.RecipientAddress, 180)
	request.ContractAddress = bounded(request.ContractAddress, 180)
	request.Method = bounded(strings.ToLower(strings.TrimSpace(request.Method)), 80)
	request.Description = bounded(request.Description, 180)
	request.SuccessURL = bounded(request.SuccessURL, 400)
	request.CancelURL = bounded(request.CancelURL, 400)
	request.ReturnURL = bounded(request.ReturnURL, 400)
	request.IdempotencyKey = bounded(request.IdempotencyKey, 160)
	request.UserCommand = redactSensitiveText(request.UserCommand, 500)
	request.RelatedFinancialOperationID = strings.TrimSpace(request.RelatedFinancialOperationID)
	request.RelatedActionID = strings.TrimSpace(request.RelatedActionID)
	request.GrantedScopes = normalizeListLower(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 120)
	request.Note = redactSensitiveText(request.Note, 500)
	return request
}

func (request LiveDirectDispatchRequest) toExternalRequest() LiveExternalExecutionRequest {
	return LiveExternalExecutionRequest{OperationKind: request.OperationKind, ContractID: request.ContractID, Provider: request.Provider, Country: request.Country, MerchantCategory: request.MerchantCategory, ExchangeAccountID: request.ExchangeAccountID, WalletID: request.WalletID, Chain: request.Chain, Asset: request.Asset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, Side: request.Side, Symbol: request.Symbol, RecipientAddress: request.RecipientAddress, ContractAddress: request.ContractAddress, Method: request.Method, UserCommand: request.UserCommand, RelatedFinancialOperationID: request.RelatedFinancialOperationID, RelatedActionID: request.RelatedActionID, GrantedScopes: request.GrantedScopes, TermsAccepted: request.TermsAccepted, Confirmed: request.Confirmed, ConfirmationPhrase: request.ConfirmationPhrase, DryRun: request.DryRun, Actor: request.Actor, Note: request.Note}
}

func normalizeLiveDirectProvider(provider string) string {
	provider = normalizeProvider(provider)
	switch provider {
	case "crypto.com", "crypto-com", "cryptocom", "crypto_com":
		return LiveDirectProviderCryptoCom
	case "huobi", "htx":
		return LiveDirectProviderHTX
	case "walletconnect", "wallet_connect", "walletconnect_bridge":
		return LiveDirectProviderWalletConnectBridge
	case "wise", "wise_bridge":
		return LiveDirectProviderWiseBridge
	case "generic", "generic_bridge":
		return LiveDirectProviderGenericBridge
	default:
		return provider
	}
}

func findLiveDirectManifest(provider string) (LiveDirectProviderManifest, bool) {
	provider = normalizeLiveDirectProvider(provider)
	for _, manifest := range LiveDirectProviderManifests() {
		if manifest.Provider == provider {
			return manifest, true
		}
	}
	return LiveDirectProviderManifest{}, false
}

func validateLiveDirectGlobalGates(request LiveDirectDispatchRequest, manifest LiveDirectProviderManifest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	if request.SubmitNetwork && !request.DryRun {
		if os.Getenv("MANAX_LIVE_DIRECT_EXECUTION") != LiveDirectExecutionEnabled {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "global_direct_execution_disabled", Message: "Set MANAX_LIVE_DIRECT_EXECUTION=enabled only in the target deployment to permit provider HTTP submission."})
		}
		if isHighRiskMerchantCategory(request.MerchantCategory) && os.Getenv("MANAX_LIVE_HIGH_RISK_MERCHANTS") != LiveDirectExecutionEnabled {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "high_risk_global_gate_disabled", Message: "High-risk merchant categories require MANAX_LIVE_HIGH_RISK_MERCHANTS=enabled in addition to contract-level approval."})
		}
		for _, item := range manifest.RequiredEnv {
			if strings.TrimSpace(os.Getenv(item.Name)) == "" {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "required_env_missing", Message: "Missing required environment variable: " + item.Name})
			}
		}
	}
	return findings
}

func prepareLiveDirectProviderRequest(ctx context.Context, request LiveDirectDispatchRequest, manifest LiveDirectProviderManifest) (liveDirectPreparedRequest, []PolicyFinding) {
	switch request.Provider {
	case LiveDirectProviderStripe:
		return prepareStripeCheckoutRequest(ctx, request)
	case LiveDirectProviderPayPal:
		return preparePayPalOrderRequest(ctx, request, "")
	case LiveDirectProviderBinance:
		return prepareBinanceOrderRequest(ctx, request)
	case LiveDirectProviderKraken:
		return prepareKrakenOrderRequest(ctx, request)
	case LiveDirectProviderKuCoin, LiveDirectProviderBybit, LiveDirectProviderBitget, LiveDirectProviderCryptoCom, LiveDirectProviderBitfinex, LiveDirectProviderHTX, LiveDirectProviderUpbit:
		return prepareExtendedExchangeOrderRequest(ctx, request)
	case LiveDirectProviderWalletConnectBridge:
		return prepareBridgeRequest(ctx, request, "MANAX_WALLETCONNECT_BRIDGE_URL", "MANAX_WALLETCONNECT_BRIDGE_TOKEN")
	case LiveDirectProviderWiseBridge:
		return prepareBridgeRequest(ctx, request, "MANAX_WISE_BRIDGE_URL", "MANAX_WISE_BRIDGE_TOKEN")
	case LiveDirectProviderGenericBridge:
		return prepareBridgeRequest(ctx, request, "MANAX_GENERIC_LIVE_ADAPTER_URL", "MANAX_GENERIC_LIVE_ADAPTER_TOKEN")
	default:
		_ = manifest
		return liveDirectPreparedRequest{}, []PolicyFinding{{Severity: "blocker", Code: "direct_provider_prepare_unsupported", Message: "No request builder exists for the selected direct provider."}}
	}
}

func prepareStripeCheckoutRequest(ctx context.Context, request LiveDirectDispatchRequest) (liveDirectPreparedRequest, []PolicyFinding) {
	findings := make([]PolicyFinding, 0, 6)
	if request.OperationKind != LiveOperationPaymentCheckout {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "stripe_operation_invalid", Message: "Stripe direct adapter supports payment_checkout only."})
	}
	if request.SuccessURL == "" || request.CancelURL == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "stripe_return_urls_required", Message: "Stripe Checkout requires success_url and cancel_url."})
	}
	amountMinor, ok := fiatMinorAmount(request)
	if !ok {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "stripe_amount_minor_invalid", Message: "Stripe Checkout requires a positive minor-unit amount or a decimal amount convertible to minor units."})
	}
	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", request.SuccessURL)
	form.Set("cancel_url", request.CancelURL)
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(request.Asset))
	form.Set("line_items[0][price_data][unit_amount]", amountMinor)
	form.Set("line_items[0][price_data][product_data][name]", firstNonEmptyString(request.Description, "Manax governed checkout"))
	if request.RelatedFinancialOperationID != "" {
		form.Set("metadata[related_financial_operation_id]", request.RelatedFinancialOperationID)
	}
	body := form.Encode()
	base := strings.TrimRight(firstNonEmptyString(os.Getenv("STRIPE_API_BASE"), "https://api.stripe.com"), "/")
	httpRequest, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/checkout/sessions", strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpRequest.Header.Set("Authorization", "Bearer "+os.Getenv("STRIPE_SECRET_KEY"))
	if request.IdempotencyKey != "" {
		httpRequest.Header.Set("Idempotency-Key", request.IdempotencyKey)
	}
	preview := LiveDirectHTTPRequest{Method: httpRequest.Method, URL: httpRequest.URL.String(), Headers: redactHeaders(httpRequest.Header), BodyPreview: redactSensitiveText(body, 900), BodyDigestSHA256: digestStrings(body)}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func preparePayPalOrderRequest(ctx context.Context, request LiveDirectDispatchRequest, bearerToken string) (liveDirectPreparedRequest, []PolicyFinding) {
	findings := make([]PolicyFinding, 0, 5)
	if request.OperationKind != LiveOperationPaymentCheckout {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "paypal_operation_invalid", Message: "PayPal built-in direct adapter supports payment_checkout only."})
	}
	if request.ReturnURL == "" && request.SuccessURL == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "paypal_return_url_required", Message: "PayPal Orders dispatch requires return_url or success_url."})
	}
	amount := request.Amount
	payload := map[string]any{"intent": "CAPTURE", "purchase_units": []map[string]any{{"amount": map[string]string{"currency_code": request.Asset, "value": amount}, "description": firstNonEmptyString(request.Description, "Manax governed PayPal order")}}, "application_context": map[string]string{"return_url": firstNonEmptyString(request.ReturnURL, request.SuccessURL), "cancel_url": request.CancelURL}}
	if request.RelatedFinancialOperationID != "" {
		payload["custom_id"] = request.RelatedFinancialOperationID
	}
	data, _ := json.Marshal(payload)
	base := strings.TrimRight(firstNonEmptyString(os.Getenv("PAYPAL_API_BASE"), "https://api-m.sandbox.paypal.com"), "/")
	httpRequest, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v2/checkout/orders", bytes.NewReader(data))
	httpRequest.Header.Set("Content-Type", "application/json")
	if bearerToken != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+bearerToken)
	} else {
		httpRequest.Header.Set("Authorization", "Bearer env:PAYPAL_OAUTH_TOKEN_AT_RUNTIME")
	}
	if request.IdempotencyKey != "" {
		httpRequest.Header.Set("PayPal-Request-Id", request.IdempotencyKey)
	}
	preview := LiveDirectHTTPRequest{Method: httpRequest.Method, URL: httpRequest.URL.String(), Headers: redactHeaders(httpRequest.Header), BodyPreview: redactSensitiveText(string(data), 900), BodyDigestSHA256: digestStrings(string(data))}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func prepareBinanceOrderRequest(ctx context.Context, request LiveDirectDispatchRequest) (liveDirectPreparedRequest, []PolicyFinding) {
	findings := make([]PolicyFinding, 0, 8)
	if request.OperationKind != LiveOperationExchangeOrder {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "binance_operation_invalid", Message: "Binance direct adapter supports exchange_order only."})
	}
	if request.Symbol == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "binance_symbol_required", Message: "Binance order requires symbol."})
	}
	side := strings.ToUpper(firstNonEmptyString(request.Side, "BUY"))
	if side != "BUY" && side != "SELL" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "binance_side_invalid", Message: "Binance order side must be buy or sell."})
	}
	orderType := strings.ToUpper(firstNonEmptyString(request.OrderType, request.Method, "MARKET"))
	values := url.Values{}
	values.Set("symbol", request.Symbol)
	values.Set("side", side)
	values.Set("type", orderType)
	if orderType == "LIMIT" {
		if request.Price == "" || !positiveDecimal(request.Price) {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "binance_limit_price_invalid", Message: "Binance limit orders require a positive price."})
		}
		values.Set("price", request.Price)
		values.Set("timeInForce", "GTC")
	}
	if request.Amount == "" || !positiveDecimal(request.Amount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "binance_quantity_invalid", Message: "Binance order requires a positive quantity."})
	}
	values.Set("quantity", request.Amount)
	values.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	if recvWindow := strings.TrimSpace(os.Getenv("BINANCE_RECV_WINDOW_MS")); recvWindow != "" {
		values.Set("recvWindow", recvWindow)
	}
	query := values.Encode()
	signature := hmacHexSHA256(os.Getenv("BINANCE_API_SECRET"), query)
	query += "&signature=" + signature
	base := strings.TrimRight(firstNonEmptyString(os.Getenv("BINANCE_API_BASE"), "https://api.binance.com"), "/")
	httpRequest, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/api/v3/order?"+query, nil)
	httpRequest.Header.Set("X-MBX-APIKEY", os.Getenv("BINANCE_API_KEY"))
	previewURL := base + "/api/v3/order?" + values.Encode() + "&signature=REDACTED"
	preview := LiveDirectHTTPRequest{Method: httpRequest.Method, URL: previewURL, Headers: redactHeaders(httpRequest.Header), BodyDigestSHA256: digestStrings(values.Encode())}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func prepareKrakenOrderRequest(ctx context.Context, request LiveDirectDispatchRequest) (liveDirectPreparedRequest, []PolicyFinding) {
	findings := make([]PolicyFinding, 0, 8)
	if request.OperationKind != LiveOperationExchangeOrder {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "kraken_operation_invalid", Message: "Kraken direct adapter supports exchange_order only."})
	}
	if request.Symbol == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "kraken_pair_required", Message: "Kraken AddOrder requires a pair symbol."})
	}
	side := strings.ToLower(firstNonEmptyString(request.Side, "buy"))
	if side != "buy" && side != "sell" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "kraken_side_invalid", Message: "Kraken order type must be buy or sell."})
	}
	orderType := strings.ToLower(firstNonEmptyString(request.OrderType, request.Method, "market"))
	form := url.Values{}
	nonce := strconv.FormatInt(time.Now().UnixNano(), 10)
	form.Set("nonce", nonce)
	form.Set("pair", request.Symbol)
	form.Set("type", side)
	form.Set("ordertype", orderType)
	form.Set("volume", request.Amount)
	if orderType == "limit" {
		if request.Price == "" || !positiveDecimal(request.Price) {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "kraken_limit_price_invalid", Message: "Kraken limit orders require a positive price."})
		}
		form.Set("price", request.Price)
	}
	body := form.Encode()
	path := "/0/private/AddOrder"
	signature, err := krakenAPISign(os.Getenv("KRAKEN_API_SECRET"), path, []byte(body), nonce)
	if err != nil && !request.DryRun {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "kraken_secret_invalid", Message: "Kraken API secret must be base64 encoded."})
	}
	base := strings.TrimRight(firstNonEmptyString(os.Getenv("KRAKEN_API_BASE"), "https://api.kraken.com"), "/")
	httpRequest, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+path, strings.NewReader(body))
	httpRequest.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	httpRequest.Header.Set("API-Key", os.Getenv("KRAKEN_API_KEY"))
	httpRequest.Header.Set("API-Sign", signature)
	previewHeaders := redactHeaders(httpRequest.Header)
	previewHeaders["API-Sign"] = "REDACTED"
	preview := LiveDirectHTTPRequest{Method: httpRequest.Method, URL: httpRequest.URL.String(), Headers: previewHeaders, BodyPreview: redactSensitiveText(body, 900), BodyDigestSHA256: digestStrings(body)}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func prepareBridgeRequest(ctx context.Context, request LiveDirectDispatchRequest, urlEnv string, tokenEnv string) (liveDirectPreparedRequest, []PolicyFinding) {
	endpoint := strings.TrimSpace(os.Getenv(urlEnv))
	if endpoint == "" {
		endpoint = "env:" + urlEnv
	}
	payload := map[string]any{"operation_kind": request.OperationKind, "provider": request.Provider, "contract_id": request.ContractID, "country": request.Country, "merchant_category": request.MerchantCategory, "exchange_account_id": request.ExchangeAccountID, "wallet_id": request.WalletID, "chain": request.Chain, "asset": request.Asset, "quote_asset": request.QuoteAsset, "amount": request.Amount, "side": request.Side, "symbol": request.Symbol, "order_type": request.OrderType, "price": request.Price, "recipient_address": request.RecipientAddress, "contract_address": request.ContractAddress, "method": request.Method, "description": request.Description, "success_url": request.SuccessURL, "cancel_url": request.CancelURL, "return_url": request.ReturnURL, "related_financial_operation_id": request.RelatedFinancialOperationID, "related_action_id": request.RelatedActionID}
	data, _ := json.Marshal(payload)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	findings := make([]PolicyFinding, 0, 3)
	if err != nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "bridge_endpoint_invalid", Message: "Bridge endpoint is not a valid URL or is only an env reference preview."})
		httpRequest, _ = http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1/preview-only", bytes.NewReader(data))
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if token := strings.TrimSpace(os.Getenv(tokenEnv)); token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+token)
	} else {
		httpRequest.Header.Set("Authorization", "Bearer env:"+tokenEnv)
	}
	preview := LiveDirectHTTPRequest{Method: httpRequest.Method, URL: endpoint, Headers: redactHeaders(httpRequest.Header), BodyPreview: redactSensitiveText(string(data), 1000), BodyDigestSHA256: digestStrings(string(data))}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func submitLiveDirectHTTPRequest(client *http.Client, request *http.Request) (LiveDirectHTTPResponse, error) {
	if request.Header.Get("Authorization") == "Bearer env:PAYPAL_OAUTH_TOKEN_AT_RUNTIME" {
		token, err := paypalOAuthToken(request.Context(), client)
		if err != nil {
			return LiveDirectHTTPResponse{}, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(request)
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	return LiveDirectHTTPResponse{StatusCode: response.StatusCode, HeaderPreview: redactHeaders(response.Header), BodyPreview: redactSensitiveText(string(body), 1200), BodyDigestSHA256: digestStrings(string(body))}, nil
}

func paypalOAuthToken(ctx context.Context, client *http.Client) (string, error) {
	base := strings.TrimRight(firstNonEmptyString(os.Getenv("PAYPAL_API_BASE"), "https://api-m.sandbox.paypal.com"), "/")
	form := strings.NewReader("grant_type=client_credentials")
	request, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/oauth2/token", form)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(os.Getenv("PAYPAL_CLIENT_ID"), os.Getenv("PAYPAL_CLIENT_SECRET"))
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return "", fmt.Errorf("paypal OAuth status %d", response.StatusCode)
	}
	var parsed struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", err
	}
	if parsed.AccessToken == "" {
		return "", errors.New("paypal OAuth response did not include access_token")
	}
	return parsed.AccessToken, nil
}

func buildLiveDirectDispatchRecord(request LiveDirectDispatchRequest, preview LiveDirectHTTPRequest, response *LiveDirectHTTPResponse, findings []PolicyFinding, now time.Time, submitted bool) LiveDirectDispatchRecord {
	previewData, _ := json.Marshal(preview)
	responseDigest := ""
	statusCode := 0
	if response != nil {
		responseDigest = response.BodyDigestSHA256
		statusCode = response.StatusCode
	}
	commandDigest := ""
	if request.UserCommand != "" {
		commandDigest = digestStrings(request.UserCommand)
	}
	return LiveDirectDispatchRecord{ID: stableID("direct_live", request.Provider, request.OperationKind, request.ContractID, request.RelatedFinancialOperationID, string(previewData), now.Format(time.RFC3339Nano)), CreatedAt: now, Provider: request.Provider, OperationKind: request.OperationKind, ContractID: request.ContractID, DryRun: request.DryRun, Submitted: submitted, RequestDigestSHA256: digestStrings(string(previewData)), ResponseDigestSHA256: responseDigest, HTTPStatusCode: statusCode, UserCommandDigestSHA256: commandDigest, RelatedFinancialOperationID: request.RelatedFinancialOperationID, RelatedActionID: request.RelatedActionID, Findings: findings}
}

func fiatMinorAmount(request LiveDirectDispatchRequest) (string, bool) {
	if request.AmountMinor != "" {
		if n, err := strconv.ParseInt(request.AmountMinor, 10, 64); err == nil && n > 0 {
			return strconv.FormatInt(n, 10), true
		}
		return "", false
	}
	parts := strings.Split(request.Amount, ".")
	if len(parts) > 2 || parts[0] == "" {
		return "", false
	}
	units, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || units < 0 {
		return "", false
	}
	cents := int64(0)
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) > 2 {
			return "", false
		}
		for len(frac) < 2 {
			frac += "0"
		}
		parsed, err := strconv.ParseInt(frac, 10, 64)
		if err != nil {
			return "", false
		}
		cents = parsed
	}
	total := units*100 + cents
	return strconv.FormatInt(total, 10), total > 0
}

func redactHeaders(headers http.Header) map[string]string {
	result := make(map[string]string, len(headers))
	for key, values := range headers {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "api-key") || strings.Contains(lower, "api-sign") || strings.Contains(lower, "secret") || strings.Contains(lower, "cookie") {
			result[key] = "REDACTED"
			continue
		}
		result[key] = bounded(strings.Join(values, ","), 200)
	}
	return result
}

func findRawSecretText(value string) []string {
	if rawSecretPattern.MatchString(value) {
		return []string{"secret-like token label detected"}
	}
	return nil
}

func liveDirectExchangeEnv(prefix string, passphrase bool) []LiveDirectEnvVariable {
	items := []LiveDirectEnvVariable{
		{Name: prefix + "_API_KEY", Secret: true, Purpose: prefix + " API key used by the direct exchange client.", ExampleReference: "env:" + prefix + "_API_KEY"},
		{Name: prefix + "_API_SECRET", Secret: true, Purpose: prefix + " API secret used for signed direct exchange requests.", ExampleReference: "env:" + prefix + "_API_SECRET"},
	}
	if passphrase {
		items = append(items, LiveDirectEnvVariable{Name: prefix + "_API_PASSPHRASE", Secret: true, Purpose: prefix + " API passphrase required by the provider signing scheme.", ExampleReference: "env:" + prefix + "_API_PASSPHRASE"})
	}
	return items
}

func prepareExtendedExchangeOrderRequest(ctx context.Context, request LiveDirectDispatchRequest) (liveDirectPreparedRequest, []PolicyFinding) {
	findings := make([]PolicyFinding, 0, 8)
	if request.OperationKind != LiveOperationExchangeOrder {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_operation_invalid", Message: "Extended direct exchange adapters support exchange_order only."})
	}
	if request.Symbol == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_symbol_required", Message: "Extended exchange order requires a provider symbol."})
	}
	if request.Amount == "" || !positiveDecimal(request.Amount) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_amount_invalid", Message: "Extended exchange order requires a positive base-asset amount."})
	}
	side := strings.ToLower(firstNonEmptyString(request.Side, "buy"))
	if side != "buy" && side != "sell" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_side_invalid", Message: "Extended exchange order side must be buy or sell."})
	}
	orderType := strings.ToLower(firstNonEmptyString(request.OrderType, "market"))
	if orderType != "market" && orderType != "limit" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_order_type_invalid", Message: "Extended direct exchange adapters support market and limit spot orders only."})
	}
	if orderType == "limit" && (request.Price == "" || !positiveDecimal(request.Price)) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_limit_price_invalid", Message: "Limit orders require a positive limit price."})
	}
	providerAccountID := request.ProviderAccountID
	if providerAccountID == "" && request.Provider == LiveDirectProviderHTX {
		providerAccountID = strings.TrimSpace(os.Getenv("HTX_PROVIDER_ACCOUNT_ID"))
	}
	credentials := liveDirectExchangeCredentials(request.Provider)
	if request.SubmitNetwork && !request.DryRun && (credentials.apiKey == "" || credentials.secret == "") {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_env_credentials_missing", Message: "Extended exchange adapter requires provider API key and secret environment variables for network submission."})
	}
	execution := LiveExchangeOrderExecutionRequest{Provider: request.Provider, EndpointMode: request.EndpointMode, ActionKind: side, Side: side, Symbol: request.Symbol, BaseAsset: request.Asset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, OrderType: orderType, LimitPrice: request.Price, TimeInForce: request.TimeInForce, ClientOrderID: request.ClientOrderID, ProviderAccountID: providerAccountID, GrantedScopes: request.GrantedScopes, TermsAccepted: request.TermsAccepted, Confirmed: request.Confirmed, ConfirmationPhrase: request.ConfirmationPhrase, Submit: request.SubmitNetwork && !request.DryRun, DryRun: request.DryRun, Actor: request.Actor, Note: request.Note}
	providerRequest, err := buildLiveProviderRequest(request.Provider, execution, credentials, time.Now().UTC())
	if err != nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_request_build_failed", Message: bounded(err.Error(), 240)})
		preview := LiveDirectHTTPRequest{Method: http.MethodPost, URL: "provider:" + request.Provider, BodyDigestSHA256: digestStrings(request.Provider, request.Symbol, request.Amount)}
		fallback, _ := http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1/preview-only", nil)
		return liveDirectPreparedRequest{preview: preview, request: fallback}, findings
	}
	httpRequest, err := http.NewRequestWithContext(ctx, providerRequest.method, providerRequest.url, bytes.NewReader(providerRequest.body))
	if err != nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "exchange_http_request_invalid", Message: bounded(err.Error(), 240)})
		httpRequest, _ = http.NewRequestWithContext(ctx, http.MethodPost, "http://127.0.0.1/preview-only", nil)
	}
	for key, value := range providerRequest.headers {
		httpRequest.Header.Set(key, value)
	}
	previewURL := redactSensitiveURL(providerRequest.url)
	preview := LiveDirectHTTPRequest{Method: providerRequest.method, URL: previewURL, Headers: redactStringHeaders(providerRequest.headers), BodyPreview: redactSensitiveText(string(providerRequest.body), 1200), BodyDigestSHA256: digestStrings(string(providerRequest.body))}
	return liveDirectPreparedRequest{preview: preview, request: httpRequest}, findings
}

func liveDirectExchangeCredentials(provider string) liveExchangeCredentialSet {
	prefix := liveDirectExchangeEnvPrefix(provider)
	return liveExchangeCredentialSet{apiKey: strings.TrimSpace(os.Getenv(prefix + "_API_KEY")), secret: os.Getenv(prefix + "_API_SECRET"), passphrase: os.Getenv(prefix + "_API_PASSPHRASE")}
}

func liveDirectExchangeEnvPrefix(provider string) string {
	switch normalizeLiveDirectProvider(provider) {
	case LiveDirectProviderCryptoCom:
		return "CRYPTO_COM"
	default:
		return strings.ToUpper(strings.ReplaceAll(normalizeLiveDirectProvider(provider), "-", "_"))
	}
}

func redactStringHeaders(headers map[string]string) map[string]string {
	result := make(map[string]string, len(headers))
	for key, value := range headers {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "api") || strings.Contains(lower, "key") || strings.Contains(lower, "sign") || strings.Contains(lower, "passphrase") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") {
			result[key] = "REDACTED"
			continue
		}
		result[key] = bounded(value, 200)
	}
	return result
}

func redactSensitiveURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return bounded(rawURL, 600)
	}
	query := parsed.Query()
	for key := range query {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "signature") || strings.Contains(lower, "sign") || strings.Contains(lower, "accesskey") || strings.Contains(lower, "apikey") || strings.Contains(lower, "token") {
			query.Set(key, "REDACTED")
		}
	}
	parsed.RawQuery = query.Encode()
	return bounded(parsed.String(), 900)
}
