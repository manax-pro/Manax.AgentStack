package cryptoops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// LiveExchangeReconciliationActionStatus queries the provider for the current lifecycle state of a submitted order.
	LiveExchangeReconciliationActionStatus = "status"
	// LiveExchangeReconciliationActionCancel submits a provider-specific cancel request for an existing live order.
	LiveExchangeReconciliationActionCancel = "cancel"
	// LiveExchangeReconciliationActionReplace cancels an existing live order and then submits a separately reviewed replacement order.
	LiveExchangeReconciliationActionReplace = "replace"
	// LiveExchangeOrderStateOpen records a provider state that is still eligible for fills or cancellation.
	LiveExchangeOrderStateOpen = "open"
	// LiveExchangeOrderStatePartiallyFilled records a provider state with some executed quantity and remaining exposure.
	LiveExchangeOrderStatePartiallyFilled = "partially_filled"
	// LiveExchangeOrderStateFilled records a provider state with no remaining order exposure.
	LiveExchangeOrderStateFilled = "filled"
	// LiveExchangeOrderStateCanceled records a provider state that was canceled before full execution.
	LiveExchangeOrderStateCanceled = "canceled"
	// LiveExchangeOrderStateRejected records a provider state that was rejected, expired, or otherwise terminal without a fill.
	LiveExchangeOrderStateRejected = "rejected"
	// LiveExchangeOrderStateUnknown records a provider response whose order state could not be normalized safely.
	LiveExchangeOrderStateUnknown = "unknown"
)

// LiveExchangeOrderReconciliationRequest describes a status, cancel, or replace control operation for an already submitted live order.
type LiveExchangeOrderReconciliationRequest struct {
	// ExecutionID identifies the local no-secret live execution ledger record to reconcile.
	ExecutionID string `json:"execution_id,omitempty"`
	// ExchangeAccountID identifies the local exchange connector when ExecutionID is not sufficient.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider is the normalized exchange provider key when the execution record is not supplied.
	Provider string `json:"provider,omitempty"`
	// EndpointMode is production or sandbox and defaults from the execution record when present.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// Symbol is the provider-visible spot market symbol.
	Symbol string `json:"symbol,omitempty"`
	// ExternalReference is the provider order id or transaction id.
	ExternalReference string `json:"external_reference,omitempty"`
	// ClientOrderID is the client idempotency key originally sent to the provider.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// ProviderAccountID carries provider-specific routing data, such as an HTX spot account id.
	ProviderAccountID string `json:"provider_account_id,omitempty"`
	// Action is status, cancel, or replace.
	Action string `json:"action"`
	// ReplacementOrder contains the replacement live order when Action is replace.
	ReplacementOrder *LiveExchangeOrderExecutionRequest `json:"replacement_order,omitempty"`
	// GrantedScopes lists explicit local scopes granted to this reconciliation operation.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit provider, deployment, and strategy terms acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records explicit final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY before a cancel or replace request is submitted.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Submit controls whether the signed reconciliation request is actually sent to the provider.
	Submit bool `json:"submit"`
	// Actor identifies the UI, CLI, or automation surface that requested reconciliation.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
}

// LiveExchangeOrderStatusSnapshot stores a normalized provider order-state view without raw provider credentials.
type LiveExchangeOrderStatusSnapshot struct {
	// State is open, partially_filled, filled, canceled, rejected, or unknown.
	State string `json:"state"`
	// ProviderStatus is the raw provider status label when available.
	ProviderStatus string `json:"provider_status,omitempty"`
	// FilledAmount is the filled base quantity when available.
	FilledAmount string `json:"filled_amount,omitempty"`
	// RemainingAmount is the remaining base quantity when available.
	RemainingAmount string `json:"remaining_amount,omitempty"`
	// AveragePrice is the execution average price when available.
	AveragePrice string `json:"average_price,omitempty"`
	// FeeAmount is the fee amount when the provider exposes a compact aggregate value.
	FeeAmount string `json:"fee_amount,omitempty"`
	// ExternalReference is the provider order id or transaction id used for reconciliation.
	ExternalReference string `json:"external_reference,omitempty"`
	// ClientOrderID is the provider-visible client idempotency key used for reconciliation.
	ClientOrderID string `json:"client_order_id,omitempty"`
}

// LiveExchangeOrderReconciliationRecord stores a no-secret provider lifecycle reconciliation event.
type LiveExchangeOrderReconciliationRecord struct {
	// ID is the stable local reconciliation identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the reconciliation record was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the reconciliation record was last updated.
	UpdatedAt time.Time `json:"updated_at"`
	// Action is status, cancel, or replace.
	Action string `json:"action"`
	// Status is preview, submitted, failed, or rejected for the reconciliation request itself.
	Status string `json:"status"`
	// ExecutionID links this reconciliation event to the original live execution record.
	ExecutionID string `json:"execution_id,omitempty"`
	// ReplacementExecutionID links a successful replace workflow to the new replacement execution record.
	ReplacementExecutionID string `json:"replacement_execution_id,omitempty"`
	// ExchangeAccountID identifies the local exchange account used for provider signing.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// EndpointMode is production or sandbox.
	EndpointMode string `json:"endpoint_mode"`
	// Symbol is the provider-visible spot market symbol.
	Symbol string `json:"symbol,omitempty"`
	// ExternalReference is the provider order id or transaction id used for reconciliation.
	ExternalReference string `json:"external_reference,omitempty"`
	// ClientOrderID is the client idempotency key used for reconciliation.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// SignedRequestPreview contains no-secret provider request metadata.
	SignedRequestPreview LiveExchangeSignedRequestPreview `json:"signed_request_preview"`
	// HTTPStatusCode stores the provider HTTP status code when a request was sent.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// ResponseDigestSHA256 identifies the provider response body without storing full sensitive payloads.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// ResponseExcerpt stores a bounded provider response excerpt for operator reconciliation.
	ResponseExcerpt string `json:"response_excerpt,omitempty"`
	// StatusSnapshot stores the normalized provider order state derived from the response.
	StatusSnapshot LiveExchangeOrderStatusSnapshot `json:"status_snapshot"`
	// Findings lists local policy and provider reconciliation observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Actor identifies the UI, CLI, or automation surface that requested reconciliation.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
}

// LiveExchangeOrderReconciliationResult returns the provider lifecycle control result and any replacement order result.
type LiveExchangeOrderReconciliationResult struct {
	// GeneratedAt is the UTC time when the reconciliation result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy allowed provider signing or submission.
	Allowed bool `json:"allowed"`
	// Submitted reports whether a provider HTTP request was sent for status or cancel.
	Submitted bool `json:"submitted"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// EndpointMode is production or sandbox.
	EndpointMode string `json:"endpoint_mode"`
	// Action is status, cancel, or replace.
	Action string `json:"action"`
	// SignedRequestPreview contains no-secret provider request metadata.
	SignedRequestPreview LiveExchangeSignedRequestPreview `json:"signed_request_preview"`
	// StatusSnapshot stores the normalized provider order state derived from the response.
	StatusSnapshot LiveExchangeOrderStatusSnapshot `json:"status_snapshot"`
	// Record stores the persisted no-secret reconciliation event when available.
	Record *LiveExchangeOrderReconciliationRecord `json:"record,omitempty"`
	// ReplacementResult stores the replacement order submission result for replace workflows.
	ReplacementResult *LiveExchangeOrderExecutionResult `json:"replacement_result,omitempty"`
	// Findings lists local and provider reconciliation findings.
	Findings []PolicyFinding `json:"findings"`
}

type liveOrderReconciliationContext struct {
	workspace Workspace
	account   ExchangeAccount
	execution *LiveExchangeOrderExecutionRecord
	request   LiveExchangeOrderReconciliationRequest
	provider  string
}

// LiveExchangeOrderReconciliations returns the current no-secret order lifecycle reconciliation ledger.
func (s *Store) LiveExchangeOrderReconciliations() ([]LiveExchangeOrderReconciliationRecord, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	return append([]LiveExchangeOrderReconciliationRecord{}, workspace.LiveExchangeOrderReconciliations...), nil
}

// ReconcileLiveExchangeOrder queries, cancels, or replaces a previously submitted live order through provider-specific signed endpoints.
func (s *Store) ReconcileLiveExchangeOrder(ctx context.Context, request LiveExchangeOrderReconciliationRequest, client *http.Client) (LiveExchangeOrderReconciliationResult, error) {
	if s == nil {
		return LiveExchangeOrderReconciliationResult{}, errors.New("crypto store is disabled")
	}
	request = normalizeLiveExchangeOrderReconciliationRequest(request)
	ctxData, err := s.liveOrderReconciliationContext(request)
	if err != nil {
		return LiveExchangeOrderReconciliationResult{}, err
	}
	request = ctxData.request
	provider := ctxData.provider
	findings := []PolicyFinding{}
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if providerPolicyRestricted(provider) {
		policyFinding := providerPolicyFinding(provider)
		add(policyFinding.Severity, policyFinding.Code, policyFinding.Message)
	}
	if !liveProviderReconciliationImplemented(provider, request.Action) {
		add("blocker", "live_reconciliation_provider_not_implemented", "This provider/action pair does not have a direct lifecycle reconciliation client in this build.")
	}
	if request.Submit && request.EndpointMode == LiveExchangeEndpointSandbox && !liveProviderSandboxSupported(provider) {
		add("blocker", "sandbox_not_available", "The selected provider does not expose a supported sandbox endpoint in this direct client.")
	}
	if request.Action == LiveExchangeReconciliationActionStatus && request.Submit && !hasAnyScope(request.GrantedScopes, "market.read", "exchange.read", "exchange.trade") {
		add("blocker", "missing_status_scope", "A status poll requires market.read, exchange.read, or exchange.trade scope.")
	}
	if (request.Action == LiveExchangeReconciliationActionCancel || request.Action == LiveExchangeReconciliationActionReplace) && !hasAnyScope(request.GrantedScopes, "exchange.cancel", "exchange.trade", "risk.manage") {
		add("blocker", "missing_cancel_scope", "Cancel and replace controls require exchange.cancel, exchange.trade, or risk.manage scope.")
	}
	if request.Action != LiveExchangeReconciliationActionStatus && (!request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase) {
		add("blocker", "cancel_or_replace_not_confirmed", "Cancel and replace controls require terms=true, confirmed=true, and confirmation_phrase=APPLY.")
	}
	if (request.Action == LiveExchangeReconciliationActionCancel || request.Action == LiveExchangeReconciliationActionReplace) && ctxData.execution != nil && terminalLiveOrderState(ctxData.execution.Status) {
		add("blocker", "local_execution_not_cancelable", "The local execution record is not in a submitted or submitting state that can be reconciled for cancellation.")
	}
	if request.Action == LiveExchangeReconciliationActionReplace && request.ReplacementOrder == nil {
		add("blocker", "replacement_order_required", "Replace action requires a replacement_order payload.")
	}
	result := LiveExchangeOrderReconciliationResult{GeneratedAt: time.Now().UTC(), Provider: provider, EndpointMode: request.EndpointMode, Action: request.Action, Findings: findings}
	if hasBlockingFinding(findings) {
		record := buildLiveOrderReconciliationRecord(request, provider, LiveExchangeExecutionStatusRejected, LiveExchangeSignedRequestPreview{}, 0, "", "", LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateUnknown, ExternalReference: request.ExternalReference, ClientOrderID: request.ClientOrderID}, findings)
		_ = s.persistLiveOrderReconciliationRecord(record)
		result.Record = &record
		return result, errors.New("live order reconciliation failed policy gates")
	}
	result.Allowed = true
	if !request.Submit {
		preview := dryLiveReconciliationPreview(provider, request)
		snapshot := LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateUnknown, ExternalReference: request.ExternalReference, ClientOrderID: request.ClientOrderID}
		record := buildLiveOrderReconciliationRecord(request, provider, LiveExchangeExecutionStatusPreview, preview, 0, "", "", snapshot, findings)
		if err := s.persistLiveOrderReconciliationRecord(record); err != nil {
			return result, err
		}
		result.SignedRequestPreview = preview
		result.StatusSnapshot = snapshot
		result.Record = &record
		return result, nil
	}
	credentials, err := s.resolveLiveExecutionCredentials(ctxData.account)
	if err != nil {
		add("blocker", "credential_resolution_failed", "A required API credential reference could not be resolved from env: or vault: storage.")
		result.Findings = findings
		return result, err
	}
	providerRequest, err := buildLiveOrderLifecycleProviderRequest(provider, request, credentials, time.Now().UTC())
	if err != nil {
		add("blocker", "provider_lifecycle_request_build_failed", err.Error())
		result.Findings = findings
		return result, err
	}
	result.SignedRequestPreview = providerRequest.preview
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	httpStatus, responseBody, submitErr := submitLiveProviderRequest(ctx, client, providerRequest)
	responseDigest := ""
	responseExcerpt := ""
	if len(responseBody) > 0 {
		responseDigest = digestStrings("live_order_lifecycle_response", string(responseBody))
		responseExcerpt = bounded(redactProviderResponseExcerpt(string(responseBody)), 2000)
	}
	accepted, providerRejectionReason := liveProviderResponseAccepted(provider, httpStatus, responseBody)
	status := LiveExchangeExecutionStatusSubmitted
	if submitErr != nil || !accepted {
		status = LiveExchangeExecutionStatusFailed
		if submitErr != nil {
			add("blocker", "provider_lifecycle_request_failed", submitErr.Error())
		} else {
			add("blocker", "provider_lifecycle_request_rejected", providerRejectionReason)
		}
	}
	snapshot := parseLiveOrderStatusSnapshot(provider, request, responseBody)
	record := buildLiveOrderReconciliationRecord(request, provider, status, providerRequest.preview, httpStatus, responseDigest, responseExcerpt, snapshot, findings)
	if err := s.persistLiveOrderReconciliationRecord(record); err != nil {
		return result, err
	}
	if status == LiveExchangeExecutionStatusSubmitted && request.Action == LiveExchangeReconciliationActionCancel {
		_ = s.markLiveExecutionReconciled(request.ExecutionID, LiveExchangeOrderStateCanceled, request.Actor, "Provider cancel request was accepted; poll status to verify final provider state.")
	}
	result.Submitted = status == LiveExchangeExecutionStatusSubmitted
	result.Record = &record
	result.StatusSnapshot = snapshot
	result.Findings = findings
	if status != LiveExchangeExecutionStatusSubmitted {
		return result, errors.New("live order lifecycle request was not accepted by provider")
	}
	if request.Action == LiveExchangeReconciliationActionReplace {
		replacement := *request.ReplacementOrder
		if replacement.ExchangeAccountID == "" {
			replacement.ExchangeAccountID = request.ExchangeAccountID
		}
		if replacement.EndpointMode == "" {
			replacement.EndpointMode = request.EndpointMode
		}
		if replacement.GrantedScopes == nil {
			replacement.GrantedScopes = append([]string{}, request.GrantedScopes...)
		}
		replacement.TermsAccepted = request.TermsAccepted
		replacement.Confirmed = request.Confirmed
		replacement.ConfirmationPhrase = request.ConfirmationPhrase
		replacement.Submit = request.Submit
		replacement.Actor = firstNonEmpty(replacement.Actor, request.Actor)
		replacement.Note = bounded(firstNonEmpty(replacement.Note, "Replacement submitted after accepted cancel request "+record.ID), 500)
		replacementResult, replacementErr := s.ExecuteLiveExchangeOrder(ctx, replacement, client)
		result.ReplacementResult = &replacementResult
		if replacementResult.Record != nil {
			record.ReplacementExecutionID = replacementResult.Record.ID
			_ = s.persistLiveOrderReconciliationRecord(record)
		}
		if replacementErr != nil {
			return result, replacementErr
		}
	}
	return result, nil
}

func normalizeLiveExchangeOrderReconciliationRequest(request LiveExchangeOrderReconciliationRequest) LiveExchangeOrderReconciliationRequest {
	request.ExecutionID = strings.TrimSpace(request.ExecutionID)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Provider = normalizeProvider(request.Provider)
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" {
		request.EndpointMode = LiveExchangeEndpointProduction
	}
	request.Symbol = strings.TrimSpace(request.Symbol)
	request.ExternalReference = strings.TrimSpace(request.ExternalReference)
	request.ClientOrderID = strings.TrimSpace(request.ClientOrderID)
	request.ProviderAccountID = strings.TrimSpace(request.ProviderAccountID)
	request.Action = strings.ToLower(strings.TrimSpace(request.Action))
	if request.Action == "" {
		request.Action = LiveExchangeReconciliationActionStatus
	}
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(strings.TrimSpace(request.Actor), 120)
	request.Note = bounded(strings.TrimSpace(request.Note), 500)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	return request
}

func (s *Store) liveOrderReconciliationContext(request LiveExchangeOrderReconciliationRequest) (liveOrderReconciliationContext, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return liveOrderReconciliationContext{}, err
	}
	workspace.ensure()
	var execution *LiveExchangeOrderExecutionRecord
	if request.ExecutionID != "" {
		for index := range workspace.LiveExchangeOrderExecutions {
			if workspace.LiveExchangeOrderExecutions[index].ID == request.ExecutionID {
				copy := workspace.LiveExchangeOrderExecutions[index]
				execution = &copy
				break
			}
		}
		if execution == nil {
			return liveOrderReconciliationContext{}, errors.New("live execution record not found")
		}
		if request.ExchangeAccountID == "" {
			request.ExchangeAccountID = execution.ExchangeAccountID
		}
		if request.Provider == "" {
			request.Provider = execution.Provider
		}
		if request.EndpointMode == "" {
			request.EndpointMode = execution.EndpointMode
		}
		if request.Symbol == "" {
			request.Symbol = execution.Symbol
		}
		if request.ExternalReference == "" {
			request.ExternalReference = execution.ExternalReference
		}
		if request.ClientOrderID == "" {
			request.ClientOrderID = execution.SignedRequestPreview.ExternalClientOrderID
		}
	}
	provider := normalizeProvider(request.Provider)
	account, ok := findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID)
	if !ok {
		return liveOrderReconciliationContext{}, errors.New("exchange account not found")
	}
	if provider == "" {
		provider = account.Provider
	}
	if request.ExchangeAccountID == "" {
		request.ExchangeAccountID = account.ID
	}
	if request.ExternalReference == "" && request.ClientOrderID == "" {
		return liveOrderReconciliationContext{}, errors.New("external_reference or client_order_id is required for order lifecycle reconciliation")
	}
	return liveOrderReconciliationContext{workspace: workspace, account: account, execution: execution, request: request, provider: provider}, nil
}

func terminalLiveOrderState(status string) bool {
	switch status {
	case LiveExchangeExecutionStatusFailed, LiveExchangeExecutionStatusRejected, LiveExchangeExecutionStatusPreview:
		return true
	default:
		return false
	}
}

func hasAnyScope(scopes []string, allowed ...string) bool {
	for _, scope := range scopes {
		for _, item := range allowed {
			if strings.EqualFold(strings.TrimSpace(scope), item) {
				return true
			}
		}
	}
	return false
}

func liveProviderReconciliationImplemented(provider string, action string) bool {
	provider = normalizeProvider(provider)
	if providerPolicyRestricted(provider) {
		return false
	}
	switch action {
	case LiveExchangeReconciliationActionStatus:
		return contains([]string{"binance", "kraken", "kucoin", "bybit", "upbit", "bitget", "crypto_com", "bitfinex", "htx", "huobi", "btc_trade_ua", "qutrade", "crexsoft"}, provider)
	case LiveExchangeReconciliationActionCancel, LiveExchangeReconciliationActionReplace:
		return contains([]string{"binance", "kraken", "kucoin", "bybit", "upbit", "bitget", "crypto_com", "bitfinex", "htx", "huobi", "btc_trade_ua", "qutrade", "crexsoft"}, provider)
	default:
		return false
	}
}

func dryLiveReconciliationPreview(provider string, request LiveExchangeOrderReconciliationRequest) LiveExchangeSignedRequestPreview {
	host, path := liveLifecycleEndpointHostPath(provider, request.EndpointMode, request.Action)
	return LiveExchangeSignedRequestPreview{Provider: normalizeProvider(provider), Method: lifecycleHTTPMethod(provider, request.Action), EndpointMode: request.EndpointMode, URLHost: host, URLPath: path, HeaderNames: liveProviderHeaderNames(provider), ExternalClientOrderID: request.ClientOrderID}
}

func buildLiveOrderReconciliationRecord(request LiveExchangeOrderReconciliationRequest, provider string, status string, preview LiveExchangeSignedRequestPreview, httpStatus int, responseDigest string, responseExcerpt string, snapshot LiveExchangeOrderStatusSnapshot, findings []PolicyFinding) LiveExchangeOrderReconciliationRecord {
	now := time.Now().UTC()
	return LiveExchangeOrderReconciliationRecord{ID: stableID("live_order_reconciliation", provider, request.Action, request.Symbol, request.ExternalReference, request.ClientOrderID, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, Action: request.Action, Status: status, ExecutionID: request.ExecutionID, ExchangeAccountID: request.ExchangeAccountID, Provider: normalizeProvider(provider), EndpointMode: request.EndpointMode, Symbol: request.Symbol, ExternalReference: bounded(request.ExternalReference, 180), ClientOrderID: bounded(request.ClientOrderID, 180), SignedRequestPreview: preview, HTTPStatusCode: httpStatus, ResponseDigestSHA256: responseDigest, ResponseExcerpt: responseExcerpt, StatusSnapshot: snapshot, Findings: append([]PolicyFinding{}, findings...), Actor: request.Actor, Note: request.Note}
}

func (s *Store) persistLiveOrderReconciliationRecord(record LiveExchangeOrderReconciliationRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	replaced := false
	for index := range workspace.LiveExchangeOrderReconciliations {
		if workspace.LiveExchangeOrderReconciliations[index].ID == record.ID {
			workspace.LiveExchangeOrderReconciliations[index] = record
			replaced = true
			break
		}
	}
	if !replaced {
		workspace.LiveExchangeOrderReconciliations = append([]LiveExchangeOrderReconciliationRecord{record}, workspace.LiveExchangeOrderReconciliations...)
	}
	if len(workspace.LiveExchangeOrderReconciliations) > s.maxActions {
		workspace.LiveExchangeOrderReconciliations = workspace.LiveExchangeOrderReconciliations[:s.maxActions]
	}
	workspace.UpdatedAt = time.Now().UTC()
	return s.saveLocked(workspace)
}

func (s *Store) markLiveExecutionReconciled(executionID string, orderState string, actor string, message string) error {
	if executionID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	for index := range workspace.LiveExchangeOrderExecutions {
		if workspace.LiveExchangeOrderExecutions[index].ID != executionID {
			continue
		}
		workspace.LiveExchangeOrderExecutions[index].UpdatedAt = time.Now().UTC()
		workspace.LiveExchangeOrderExecutions[index].Findings = append(workspace.LiveExchangeOrderExecutions[index].Findings, PolicyFinding{Severity: "info", Code: "live_order_reconciled_" + orderState, Message: message})
		workspace.LiveExchangeOrderExecutions[index].Actor = firstNonEmpty(workspace.LiveExchangeOrderExecutions[index].Actor, actor)
		workspace.UpdatedAt = time.Now().UTC()
		return s.saveLocked(workspace)
	}
	return nil
}

func buildLiveOrderLifecycleProviderRequest(provider string, request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	switch normalizeProvider(provider) {
	case "binance":
		return buildBinanceLifecycleRequest(request, credentials, now)
	case "kraken":
		return buildKrakenLifecycleRequest(request, credentials, now)
	case "kucoin":
		return buildKuCoinLifecycleRequest(request, credentials, now)
	case "bybit":
		return buildBybitLifecycleRequest(request, credentials, now)
	case "upbit":
		return buildUpbitLifecycleRequest(request, credentials, now)
	case "bitget":
		return buildBitgetLifecycleRequest(request, credentials, now)
	case "crypto_com":
		return buildCryptoComLifecycleRequest(request, credentials, now)
	case "bitfinex":
		return buildBitfinexLifecycleRequest(request, credentials, now)
	case "htx", "huobi":
		return buildHTXLifecycleRequest(request, credentials, now)
	case "btc_trade_ua":
		return buildBTCTradeUALifecycleRequest(request, credentials, now)
	case "qutrade":
		return buildQutradeLifecycleRequest(request, credentials, now)
	case "garantex":
		return buildGarantexLifecycleRequest(request, credentials, now)
	case "crexsoft":
		return buildCrexsoftLifecycleRequest(request, credentials, now)
	default:
		return liveExchangeProviderRequest{}, fmt.Errorf("live lifecycle provider %q is not implemented", provider)
	}
}

func buildBinanceLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "api.binance.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "testnet.binance.vision"
	}
	endpointPath := "/api/v3/order"
	values := url.Values{}
	values.Set("symbol", request.Symbol)
	if request.ExternalReference != "" {
		values.Set("orderId", request.ExternalReference)
	} else {
		values.Set("origClientOrderId", request.ClientOrderID)
	}
	values.Set("recvWindow", "5000")
	values.Set("timestamp", strconv.FormatInt(now.UnixMilli(), 10))
	query := values.Encode()
	signature := hmacHexSHA256(credentials.secret, query)
	query += "&signature=" + url.QueryEscape(signature)
	method := http.MethodGet
	if request.Action != LiveExchangeReconciliationActionStatus {
		method = http.MethodDelete
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "binance", Method: method, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"X-MBX-APIKEY"}, QueryDigestSHA256: digestStrings("binance_lifecycle_query", query), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: method, url: "https://" + host + endpointPath + "?" + query, headers: map[string]string{"X-MBX-APIKEY": credentials.apiKey}, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildKrakenLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("kraken spot REST sandbox is not configured in this direct client")
	}
	endpointPath := "/0/private/QueryOrders"
	values := url.Values{}
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	if request.Action != LiveExchangeReconciliationActionStatus {
		endpointPath = "/0/private/CancelOrder"
	}
	if request.ExternalReference != "" {
		values.Set("txid", request.ExternalReference)
	} else {
		values.Set("cl_ord_id", request.ClientOrderID)
	}
	body := []byte(values.Encode())
	signature, err := krakenAPISign(credentials.secret, endpointPath, body, values.Get("nonce"))
	if err != nil {
		return liveExchangeProviderRequest{}, err
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "kraken", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: "api.kraken.com", URLPath: endpointPath, HeaderNames: []string{"API-Key", "API-Sign", "Content-Type"}, BodyDigestSHA256: digestStrings("kraken_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://api.kraken.com" + endpointPath, headers: map[string]string{"API-Key": credentials.apiKey, "API-Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildKuCoinLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if credentials.passphrase == "" {
		return liveExchangeProviderRequest{}, errors.New("kucoin lifecycle client requires an API passphrase reference")
	}
	host := "api.kucoin.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "openapi-sandbox.kucoin.com"
	}
	endpointPath := "/api/v1/orders/" + url.PathEscape(request.ExternalReference)
	if request.ExternalReference == "" {
		endpointPath = "/api/v1/order/client-order/" + url.PathEscape(request.ClientOrderID)
	}
	method := http.MethodGet
	if request.Action != LiveExchangeReconciliationActionStatus {
		method = http.MethodDelete
	}
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	signature := hmacBase64SHA256(credentials.secret, timestamp+method+endpointPath)
	passphrase := hmacBase64SHA256(credentials.secret, credentials.passphrase)
	preview := LiveExchangeSignedRequestPreview{Provider: "kucoin", Method: method, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"KC-API-KEY", "KC-API-SIGN", "KC-API-TIMESTAMP", "KC-API-PASSPHRASE", "KC-API-VERSION"}, ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: method, url: "https://" + host + endpointPath, headers: map[string]string{"KC-API-KEY": credentials.apiKey, "KC-API-SIGN": signature, "KC-API-TIMESTAMP": timestamp, "KC-API-PASSPHRASE": passphrase, "KC-API-VERSION": "2"}, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildBybitLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "api.bybit.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "api-testnet.bybit.com"
	}
	if request.Action == LiveExchangeReconciliationActionStatus {
		endpointPath := "/v5/order/realtime"
		values := url.Values{"category": []string{"spot"}, "symbol": []string{request.Symbol}}
		if request.ExternalReference != "" {
			values.Set("orderId", request.ExternalReference)
		} else {
			values.Set("orderLinkId", request.ClientOrderID)
		}
		query := values.Encode()
		timestamp := strconv.FormatInt(now.UnixMilli(), 10)
		recvWindow := "5000"
		signature := hmacHexSHA256(credentials.secret, timestamp+credentials.apiKey+recvWindow+query)
		preview := LiveExchangeSignedRequestPreview{Provider: "bybit", Method: http.MethodGet, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("bybit"), QueryDigestSHA256: digestStrings("bybit_lifecycle_query", query), ExternalClientOrderID: request.ClientOrderID}
		return liveExchangeProviderRequest{method: http.MethodGet, url: "https://" + host + endpointPath + "?" + query, headers: map[string]string{"X-BAPI-API-KEY": credentials.apiKey, "X-BAPI-SIGN": signature, "X-BAPI-SIGN-TYPE": "2", "X-BAPI-TIMESTAMP": timestamp, "X-BAPI-RECV-WINDOW": recvWindow}, preview: preview, externalClient: request.ClientOrderID}, nil
	}
	endpointPath := "/v5/order/cancel"
	bodyMap := map[string]string{"category": "spot", "symbol": request.Symbol}
	if request.ExternalReference != "" {
		bodyMap["orderId"] = request.ExternalReference
	} else {
		bodyMap["orderLinkId"] = request.ClientOrderID
	}
	body, _ := json.Marshal(bodyMap)
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	recvWindow := "5000"
	signature := hmacHexSHA256(credentials.secret, timestamp+credentials.apiKey+recvWindow+string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "bybit", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("bybit"), BodyDigestSHA256: digestStrings("bybit_cancel_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"X-BAPI-API-KEY": credentials.apiKey, "X-BAPI-SIGN": signature, "X-BAPI-SIGN-TYPE": "2", "X-BAPI-TIMESTAMP": timestamp, "X-BAPI-RECV-WINDOW": recvWindow, "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildUpbitLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("upbit lifecycle client does not expose a sandbox endpoint")
	}
	host := "sg-api.upbit.com"
	endpointPath := "/v1/order"
	values := url.Values{}
	if request.ExternalReference != "" {
		values.Set("uuid", request.ExternalReference)
	} else {
		values.Set("identifier", request.ClientOrderID)
	}
	body := []byte(values.Encode())
	jwt, err := upbitJWT(credentials.apiKey, credentials.secret, values.Encode(), now)
	if err != nil {
		return liveExchangeProviderRequest{}, err
	}
	method := http.MethodGet
	if request.Action != LiveExchangeReconciliationActionStatus {
		method = http.MethodDelete
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "upbit", Method: method, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("upbit"), QueryDigestSHA256: digestStrings("upbit_lifecycle_query", values.Encode()), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: method, url: "https://" + host + endpointPath + "?" + values.Encode(), headers: map[string]string{"Authorization": "Bearer " + jwt, "Content-Type": "application/x-www-form-urlencoded"}, body: bodyIfDelete(method, body), preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildBitgetLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if credentials.passphrase == "" {
		return liveExchangeProviderRequest{}, errors.New("bitget lifecycle client requires an API passphrase reference")
	}
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("bitget spot sandbox is not configured in this direct client")
	}
	host := "api.bitget.com"
	if request.Action == LiveExchangeReconciliationActionStatus {
		endpointPath := "/api/v2/spot/trade/orderInfo"
		query := url.Values{"symbol": []string{request.Symbol}}
		if request.ExternalReference != "" {
			query.Set("orderId", request.ExternalReference)
		} else {
			query.Set("clientOid", request.ClientOrderID)
		}
		timestamp := strconv.FormatInt(now.UnixMilli(), 10)
		pathWithQuery := endpointPath + "?" + query.Encode()
		signature := hmacBase64SHA256(credentials.secret, timestamp+http.MethodGet+pathWithQuery)
		preview := LiveExchangeSignedRequestPreview{Provider: "bitget", Method: http.MethodGet, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("bitget"), QueryDigestSHA256: digestStrings("bitget_status_query", query.Encode()), ExternalClientOrderID: request.ClientOrderID}
		return liveExchangeProviderRequest{method: http.MethodGet, url: "https://" + host + pathWithQuery, headers: map[string]string{"ACCESS-KEY": credentials.apiKey, "ACCESS-SIGN": signature, "ACCESS-PASSPHRASE": credentials.passphrase, "ACCESS-TIMESTAMP": timestamp, "locale": "en-US"}, preview: preview, externalClient: request.ClientOrderID}, nil
	}
	endpointPath := "/api/v2/spot/trade/cancel-order"
	bodyMap := map[string]string{"symbol": request.Symbol}
	if request.ExternalReference != "" {
		bodyMap["orderId"] = request.ExternalReference
	} else {
		bodyMap["clientOid"] = request.ClientOrderID
	}
	body, _ := json.Marshal(bodyMap)
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	signature := hmacBase64SHA256(credentials.secret, timestamp+http.MethodPost+endpointPath+string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "bitget", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("bitget"), BodyDigestSHA256: digestStrings("bitget_cancel_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"ACCESS-KEY": credentials.apiKey, "ACCESS-SIGN": signature, "ACCESS-PASSPHRASE": credentials.passphrase, "ACCESS-TIMESTAMP": timestamp, "locale": "en-US", "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildCryptoComLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("crypto.com exchange sandbox is not configured in this direct client")
	}
	host := "api.crypto.com"
	method := "private/get-order-detail"
	if request.Action != LiveExchangeReconciliationActionStatus {
		method = "private/cancel-order"
	}
	endpointPath := "/exchange/v1/" + method
	params := map[string]any{"instrument_name": request.Symbol}
	if request.ExternalReference != "" {
		params["order_id"] = request.ExternalReference
	} else {
		params["client_oid"] = request.ClientOrderID
	}
	id := now.UnixMilli()
	nonce := now.UnixMilli()
	sig := cryptoComSignature(credentials.secret, method, id, credentials.apiKey, params, nonce)
	bodyMap := map[string]any{"id": id, "method": method, "api_key": credentials.apiKey, "params": params, "nonce": nonce, "sig": sig}
	body, _ := json.Marshal(bodyMap)
	preview := LiveExchangeSignedRequestPreview{Provider: "crypto_com", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Content-Type"}, BodyDigestSHA256: digestStrings("crypto_com_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildBitfinexLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("bitfinex sandbox is not configured in this direct client")
	}
	host := "api.bitfinex.com"
	endpointPath := "/v2/auth/r/order/" + request.Symbol + ":" + request.ExternalReference
	bodyMap := map[string]any{}
	if request.Action != LiveExchangeReconciliationActionStatus {
		endpointPath = "/v2/auth/w/order/cancel"
		if request.ExternalReference != "" {
			if id, err := strconv.ParseInt(request.ExternalReference, 10, 64); err == nil {
				bodyMap["id"] = id
			}
		}
		if request.ClientOrderID != "" {
			if cid, err := strconv.ParseInt(request.ClientOrderID, 10, 64); err == nil {
				bodyMap["cid"] = cid
			}
		}
	}
	body, _ := json.Marshal(bodyMap)
	nonce := strconv.FormatInt(now.UnixNano(), 10)
	signature := bitfinexSignature(credentials.secret, endpointPath, nonce, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "bitfinex", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("bitfinex"), BodyDigestSHA256: digestStrings("bitfinex_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"bfx-apikey": credentials.apiKey, "bfx-nonce": nonce, "bfx-signature": signature, "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildHTXLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("htx spot sandbox is not configured in this direct client")
	}
	host := "api.huobi.pro"
	endpointPath := "/v1/order/orders/" + url.PathEscape(request.ExternalReference)
	if request.Action != LiveExchangeReconciliationActionStatus {
		endpointPath += "/submitcancel"
	}
	query := htxSignedQuery(credentials.apiKey, credentials.secret, http.MethodPost, host, endpointPath, now.UTC())
	method := http.MethodPost
	if request.Action == LiveExchangeReconciliationActionStatus {
		method = http.MethodGet
		query = htxSignedQuery(credentials.apiKey, credentials.secret, http.MethodGet, host, endpointPath, now.UTC())
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "htx", Method: method, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"Content-Type"}, QueryDigestSHA256: digestStrings("htx_lifecycle_query", query), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: method, url: "https://" + host + endpointPath + "?" + query, headers: map[string]string{"Content-Type": "application/json"}, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildBTCTradeUALifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("btc-trade.ua sandbox is not configured in this direct client")
	}
	host := "btc-trade.com.ua"
	endpointPath := "/api/"
	methodName := "order/status"
	if request.Action != LiveExchangeReconciliationActionStatus {
		methodName = "order/cancel"
	}
	values := url.Values{}
	values.Set("method", methodName)
	values.Set("order_id", request.ExternalReference)
	values.Set("out_order_id", request.ClientOrderID)
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	body := []byte(values.Encode())
	signature := sha256Hex(string(body) + credentials.secret)
	preview := LiveExchangeSignedRequestPreview{Provider: "btc_trade_ua", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("btc_trade_ua"), BodyDigestSHA256: digestStrings("btc_trade_ua_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"public_key": credentials.apiKey, "api_sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildQutradeLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("qutrade sandbox is not configured in this direct client")
	}
	host := "qutrade.io"
	endpointPath := "/api/v1/order/"
	if request.Action != LiveExchangeReconciliationActionStatus {
		endpointPath = "/api/v1/cancel_order/"
	}
	values := url.Values{}
	values.Set("order_id", request.ExternalReference)
	values.Set("client_id", request.ClientOrderID)
	values.Set("tonce", strconv.FormatInt(now.UnixMilli(), 10))
	body := []byte(values.Encode())
	signature := hmacHexSHA256(credentials.secret, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "qutrade", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("qutrade"), BodyDigestSHA256: digestStrings("qutrade_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"API-Key": credentials.apiKey, "API-Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildGarantexLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "garantex.org"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "stage.garantex.biz"
	}
	endpointPath := "/api/v2/orders/" + url.PathEscape(request.ExternalReference)
	method := http.MethodGet
	if request.Action != LiveExchangeReconciliationActionStatus {
		method = http.MethodDelete
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "garantex", Method: method, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("garantex"), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: method, url: "https://" + host + endpointPath, headers: map[string]string{"Authorization": "Bearer " + credentials.secret}, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildCrexsoftLifecycleRequest(request LiveExchangeOrderReconciliationRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("crexsoft sandbox is not configured in this direct client")
	}
	host := "crexsoft.com"
	endpointPath := "/tapi/"
	values := url.Values{}
	methodName := "OrderInfo"
	if request.Action != LiveExchangeReconciliationActionStatus {
		methodName = "CancelOrder"
	}
	values.Set("method", methodName)
	values.Set("order_id", request.ExternalReference)
	values.Set("client_order_id", request.ClientOrderID)
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	body := []byte(values.Encode())
	signature := hmacHexSHA512(credentials.secret, string(body))
	preview := LiveExchangeSignedRequestPreview{Provider: "crexsoft", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: liveProviderHeaderNames("crexsoft"), BodyDigestSHA256: digestStrings("crexsoft_lifecycle_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"Key": credentials.apiKey, "Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func bodyIfDelete(method string, body []byte) []byte {
	if method == http.MethodDelete {
		return body
	}
	return nil
}

func lifecycleHTTPMethod(provider string, action string) string {
	if action == LiveExchangeReconciliationActionStatus {
		switch normalizeProvider(provider) {
		case "binance", "kucoin", "bybit", "upbit", "bitget", "garantex":
			return http.MethodGet
		default:
			return http.MethodPost
		}
	}
	if normalizeProvider(provider) == "binance" || normalizeProvider(provider) == "kucoin" || normalizeProvider(provider) == "upbit" || normalizeProvider(provider) == "garantex" {
		return http.MethodDelete
	}
	return http.MethodPost
}

func liveLifecycleEndpointHostPath(provider string, endpointMode string, action string) (string, string) {
	provider = normalizeProvider(provider)
	switch provider {
	case "binance":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "testnet.binance.vision", "/api/v3/order"
		}
		return "api.binance.com", "/api/v3/order"
	case "kraken":
		if action == LiveExchangeReconciliationActionStatus {
			return "api.kraken.com", "/0/private/QueryOrders"
		}
		return "api.kraken.com", "/0/private/CancelOrder"
	case "kucoin":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "openapi-sandbox.kucoin.com", "/api/v1/orders/{id}"
		}
		return "api.kucoin.com", "/api/v1/orders/{id}"
	case "bybit":
		if endpointMode == LiveExchangeEndpointSandbox {
			if action == LiveExchangeReconciliationActionStatus {
				return "api-testnet.bybit.com", "/v5/order/realtime"
			}
			return "api-testnet.bybit.com", "/v5/order/cancel"
		}
		if action == LiveExchangeReconciliationActionStatus {
			return "api.bybit.com", "/v5/order/realtime"
		}
		return "api.bybit.com", "/v5/order/cancel"
	case "upbit":
		return "sg-api.upbit.com", "/v1/order"
	case "bitget":
		if action == LiveExchangeReconciliationActionStatus {
			return "api.bitget.com", "/api/v2/spot/trade/orderInfo"
		}
		return "api.bitget.com", "/api/v2/spot/trade/cancel-order"
	case "crypto_com":
		if action == LiveExchangeReconciliationActionStatus {
			return "api.crypto.com", "/exchange/v1/private/get-order-detail"
		}
		return "api.crypto.com", "/exchange/v1/private/cancel-order"
	case "bitfinex":
		if action == LiveExchangeReconciliationActionStatus {
			return "api.bitfinex.com", "/v2/auth/r/order/{symbol}:{id}"
		}
		return "api.bitfinex.com", "/v2/auth/w/order/cancel"
	case "htx", "huobi":
		if action == LiveExchangeReconciliationActionStatus {
			return "api.huobi.pro", "/v1/order/orders/{id}"
		}
		return "api.huobi.pro", "/v1/order/orders/{id}/submitcancel"
	case "btc_trade_ua":
		return "btc-trade.com.ua", "/api/"
	case "qutrade":
		if action == LiveExchangeReconciliationActionStatus {
			return "qutrade.io", "/api/v1/order/"
		}
		return "qutrade.io", "/api/v1/cancel_order/"
	case "garantex":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "stage.garantex.biz", "/api/v2/orders/{id}"
		}
		return "garantex.org", "/api/v2/orders/{id}"
	case "crexsoft":
		return "crexsoft.com", "/tapi/"
	default:
		return "deployment-adapter-required", "/"
	}
}

func parseLiveOrderStatusSnapshot(provider string, request LiveExchangeOrderReconciliationRequest, body []byte) LiveExchangeOrderStatusSnapshot {
	snapshot := LiveExchangeOrderStatusSnapshot{State: LiveExchangeOrderStateUnknown, ExternalReference: request.ExternalReference, ClientOrderID: request.ClientOrderID}
	if request.Action == LiveExchangeReconciliationActionCancel {
		snapshot.State = LiveExchangeOrderStateCanceled
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return snapshot
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return snapshot
	}
	values := flattenJSONValues(payload)
	status := firstNonEmpty(values["status"], values["state"], values["orderStatus"], values["order_status"], values["ordStatus"], values["result.status"], values["data.status"], values["data.state"], values["return.status"])
	snapshot.ProviderStatus = bounded(status, 120)
	snapshot.State = normalizeProviderOrderState(provider, status, request.Action)
	snapshot.FilledAmount = firstNonEmpty(values["executedQty"], values["filled_size"], values["dealSize"], values["cumExecQty"], values["filled"], values["vol_exec"], values["volume_exec"], values["result.cum_exec_qty"], values["data.filled-size"], values["data.dealSize"])
	snapshot.RemainingAmount = firstNonEmpty(values["origQty"], values["remainSize"], values["leavesQty"], values["remaining"], values["vol_remain"], values["data.remainSize"], values["result.leaves_qty"])
	snapshot.AveragePrice = firstNonEmpty(values["avgPrice"], values["avgPx"], values["dealFunds"], values["price_avg"], values["result.avg_price"], values["data.avgPrice"])
	snapshot.FeeAmount = firstNonEmpty(values["fee"], values["feeAmount"], values["cumFeeDetail"], values["result.fee"], values["data.fee"])
	snapshot.ExternalReference = firstNonEmpty(snapshot.ExternalReference, values["orderId"], values["order_id"], values["id"], values["uuid"], values["txid"], values["data.orderId"], values["result.order_id"], values["return.order_id"])
	snapshot.ClientOrderID = firstNonEmpty(snapshot.ClientOrderID, values["clientOrderId"], values["clientOid"], values["client_oid"], values["orderLinkId"], values["identifier"])
	return snapshot
}

func flattenJSONValues(value any) map[string]string {
	out := make(map[string]string)
	var walk func(prefix string, item any)
	walk = func(prefix string, item any) {
		switch typed := item.(type) {
		case map[string]any:
			for key, child := range typed {
				name := key
				if prefix != "" {
					name = prefix + "." + key
				}
				walk(name, child)
			}
		case []any:
			if len(typed) > 0 {
				walk(prefix, typed[0])
			}
		case string:
			if strings.TrimSpace(typed) != "" {
				out[prefix] = strings.TrimSpace(typed)
			}
		case float64, bool:
			out[prefix] = fmt.Sprint(typed)
		}
	}
	walk("", value)
	return out
}

func normalizeProviderOrderState(provider string, status string, action string) string {
	value := strings.ToLower(strings.TrimSpace(status))
	value = strings.ReplaceAll(value, "_", " ")
	value = strings.ReplaceAll(value, "-", " ")
	if action == LiveExchangeReconciliationActionCancel && value == "" {
		return LiveExchangeOrderStateCanceled
	}
	switch value {
	case "new", "open", "active", "submitted", "live", "wait", "pending", "pending new":
		return LiveExchangeOrderStateOpen
	case "partially filled", "partial filled", "part filled", "partial fill", "partiallyfilled":
		return LiveExchangeOrderStatePartiallyFilled
	case "filled", "done", "closed", "executed", "complete", "completed":
		return LiveExchangeOrderStateFilled
	case "canceled", "cancelled", "cancel", "user canceled", "done canceled":
		return LiveExchangeOrderStateCanceled
	case "rejected", "expired", "failed", "error", "done rejected":
		return LiveExchangeOrderStateRejected
	default:
		if strings.Contains(value, "partial") {
			return LiveExchangeOrderStatePartiallyFilled
		}
		if strings.Contains(value, "fill") || strings.Contains(value, "closed") {
			return LiveExchangeOrderStateFilled
		}
		if strings.Contains(value, "cancel") {
			return LiveExchangeOrderStateCanceled
		}
		if strings.Contains(value, "reject") || strings.Contains(value, "expire") || strings.Contains(value, "fail") {
			return LiveExchangeOrderStateRejected
		}
		if strings.Contains(value, "open") || strings.Contains(value, "active") || strings.Contains(value, "pending") {
			return LiveExchangeOrderStateOpen
		}
	}
	return LiveExchangeOrderStateUnknown
}
