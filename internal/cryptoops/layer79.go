package cryptoops

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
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
	// DirectLiveProductionEnv names the second process-level kill switch required for production exchange order submission.
	DirectLiveProductionEnv = "MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE"
	// DirectLiveProductionAcceptance is the exact value required before production live submission is permitted.
	DirectLiveProductionAcceptance = "I_ACCEPT_PRODUCTION_CRYPTO_ORDER_RISK"
	// LiveExchangeEndpointProduction selects the provider production API endpoint family.
	LiveExchangeEndpointProduction = "production"
	// LiveExchangeEndpointSandbox selects the provider sandbox or testnet API endpoint family when available.
	LiveExchangeEndpointSandbox = "sandbox"
	// LiveExchangeExecutionStatusPreview records a validated request that was not signed or submitted.
	LiveExchangeExecutionStatusPreview = "preview"
	// LiveExchangeExecutionStatusSubmitting records a provider-bound request reserved locally before the HTTP call is attempted.
	LiveExchangeExecutionStatusSubmitting = "submitting"
	// LiveExchangeExecutionStatusSubmitted records a request that received a provider-accepted success response.
	LiveExchangeExecutionStatusSubmitted = "submitted"
	// LiveExchangeExecutionStatusFailed records a request that was sent but failed at transport or provider level.
	LiveExchangeExecutionStatusFailed = "failed"
	// LiveExchangeExecutionStatusRejected records a request blocked by local policy before provider submission.
	LiveExchangeExecutionStatusRejected = "rejected"
)

// LiveExchangeOrderExecutionRequest describes a direct exchange order execution request that may be derived from a prepared order intent.
type LiveExchangeOrderExecutionRequest struct {
	// ExchangeOrderIntentID references a locally prepared no-secret order intent whose normalized fields should be executed.
	ExchangeOrderIntentID string `json:"exchange_order_intent_id,omitempty"`
	// ExchangeAccountID identifies the local exchange connector containing env: or vault: credential references.
	ExchangeAccountID string `json:"exchange_account_id"`
	// Provider is the normalized exchange provider key when no account ID or intent is used.
	Provider string `json:"provider,omitempty"`
	// EndpointMode is production or sandbox. Production requires the extra production kill switch.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// ActionKind is buy or sell for spot order execution.
	ActionKind string `json:"action_kind"`
	// Side is buy or sell after final normalization.
	Side string `json:"side,omitempty"`
	// Symbol is the provider-visible spot market symbol.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset used for risk-limit matching.
	BaseAsset string `json:"base_asset"`
	// QuoteAsset is the normalized quote asset used for risk-limit matching.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Amount is the decimal base-asset quantity used as provider order size.
	Amount string `json:"amount"`
	// OrderType is market or limit. Other order types remain adapter-only.
	OrderType string `json:"order_type"`
	// LimitPrice is required for limit orders.
	LimitPrice string `json:"limit_price,omitempty"`
	// TimeInForce is an optional provider-neutral time-in-force hint.
	TimeInForce string `json:"time_in_force,omitempty"`
	// ClientOrderID is an optional idempotency key sent to providers that support client order IDs.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// ProviderAccountID carries provider-specific account routing data, such as an HTX spot account ID.
	ProviderAccountID string `json:"provider_account_id,omitempty"`
	// SlippageBps is retained for local preflight and audit; spot REST providers do not enforce it directly.
	SlippageBps int `json:"slippage_bps,omitempty"`
	// GrantedScopes lists explicit local scopes granted to this live submission.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit provider, deployment, and strategy terms acceptance.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records explicit final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY before a live submission is permitted.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// Submit controls whether the signed request is actually sent to the provider.
	Submit bool `json:"submit"`
	// DryRun validates local policy and request construction without resolving secrets or sending a provider request.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, or automation surface that requested execution.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
}

// LiveExchangeSignedRequestPreview describes the provider request without exposing headers, signatures, or secrets.
type LiveExchangeSignedRequestPreview struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// Method is the HTTP method that will be used.
	Method string `json:"method"`
	// EndpointMode is production or sandbox.
	EndpointMode string `json:"endpoint_mode"`
	// URLHost is the provider host that will receive the request.
	URLHost string `json:"url_host"`
	// URLPath is the provider endpoint path that will receive the request.
	URLPath string `json:"url_path"`
	// HeaderNames lists signed request header names without exposing values.
	HeaderNames []string `json:"header_names"`
	// BodyDigestSHA256 identifies the exact provider body without exposing signatures.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
	// QueryDigestSHA256 identifies the exact provider query without exposing signatures.
	QueryDigestSHA256 string `json:"query_digest_sha256,omitempty"`
	// ExternalClientOrderID is the client order ID that will be visible at the exchange when supplied.
	ExternalClientOrderID string `json:"external_client_order_id,omitempty"`
}

// LiveExchangeOrderExecutionRecord stores a no-secret execution ledger entry for a live or previewed exchange order.
type LiveExchangeOrderExecutionRecord struct {
	// ID is the stable local execution identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the execution record was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the execution record was last updated.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is preview, submitting, submitted, failed, or rejected.
	Status string `json:"status"`
	// ExchangeOrderIntentID links the execution back to a prepared order intent when available.
	ExchangeOrderIntentID string `json:"exchange_order_intent_id,omitempty"`
	// ExchangeAccountID identifies the local exchange account used for execution.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider"`
	// EndpointMode records production or sandbox endpoint selection.
	EndpointMode string `json:"endpoint_mode"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol"`
	// Side is buy or sell.
	Side string `json:"side"`
	// OrderType is market or limit.
	OrderType string `json:"order_type"`
	// Amount is the base quantity submitted or previewed.
	Amount string `json:"amount"`
	// LimitPrice is the submitted limit price when present.
	LimitPrice string `json:"limit_price,omitempty"`
	// PayloadDigestSHA256 identifies the normalized live execution request.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// SignedRequestPreview contains no-secret provider request metadata.
	SignedRequestPreview LiveExchangeSignedRequestPreview `json:"signed_request_preview"`
	// HTTPStatusCode stores the provider HTTP status code when a request was sent.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// ExternalReference stores the provider order id or client id extracted from the response when available.
	ExternalReference string `json:"external_reference,omitempty"`
	// ResponseDigestSHA256 identifies the provider response body without storing full sensitive payloads.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// ResponseExcerpt stores a bounded provider response excerpt for operator reconciliation.
	ResponseExcerpt string `json:"response_excerpt,omitempty"`
	// Findings lists policy, submission, and reconciliation observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Actor identifies the UI, CLI, or automation surface that requested execution.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator rationale without credential material.
	Note string `json:"note,omitempty"`
}

// LiveExchangeOrderExecutionResult returns local preflight, provider request metadata, and optional persisted execution record.
type LiveExchangeOrderExecutionResult struct {
	// GeneratedAt is the UTC time when the execution result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy allowed signing or submission.
	Allowed bool `json:"allowed"`
	// Submitted reports whether a provider HTTP request was sent.
	Submitted bool `json:"submitted"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider"`
	// EndpointMode records production or sandbox endpoint selection.
	EndpointMode string `json:"endpoint_mode"`
	// Preflight contains the no-secret local direct-live policy report.
	Preflight LiveExchangePreflightReport `json:"preflight"`
	// SignedRequestPreview contains no-secret provider request metadata.
	SignedRequestPreview LiveExchangeSignedRequestPreview `json:"signed_request_preview"`
	// Record stores the persisted execution record when available.
	Record *LiveExchangeOrderExecutionRecord `json:"record,omitempty"`
	// Findings lists local and provider execution findings.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists controls that remain mandatory even for supported direct clients.
	Checklist []string `json:"checklist"`
}

type liveExchangeCredentialSet struct {
	apiKey     string
	secret     string
	passphrase string
}

type liveExchangeProviderRequest struct {
	method         string
	url            string
	headers        map[string]string
	body           []byte
	preview        LiveExchangeSignedRequestPreview
	externalClient string
}

// ExecuteLiveExchangeOrder validates, signs, optionally submits, and audits a direct spot order for providers with implemented live clients.
func (s *Store) ExecuteLiveExchangeOrder(ctx context.Context, request LiveExchangeOrderExecutionRequest, client *http.Client) (LiveExchangeOrderExecutionResult, error) {
	if s == nil {
		return LiveExchangeOrderExecutionResult{}, errors.New("crypto store is disabled")
	}
	if liveExecutionRequestContainsRawSecret(request) {
		return LiveExchangeOrderExecutionResult{}, errors.New("live exchange order request contains raw secret material")
	}
	request = normalizeLiveExchangeOrderExecutionRequest(request)
	workspace, account, intent, err := s.liveExecutionContext(request)
	if err != nil {
		return LiveExchangeOrderExecutionResult{}, err
	}
	request = fillLiveExecutionRequestFromIntent(request, intent)
	provider := normalizeProvider(request.Provider)
	if provider == "" {
		provider = account.Provider
	}
	preflight, err := s.BuildLiveExchangePreflight(LiveExchangePreflightRequest{ExchangeAccountID: request.ExchangeAccountID, Provider: provider, ActionKind: request.ActionKind, Symbol: request.Symbol, Asset: request.BaseAsset, QuoteAsset: request.QuoteAsset, Amount: request.Amount, OrderType: request.OrderType, LimitPrice: request.LimitPrice, SlippageBps: request.SlippageBps, ClientOrderID: request.ClientOrderID, GrantedScopes: request.GrantedScopes, TermsAccepted: request.TermsAccepted, Confirmed: request.Confirmed, ConfirmationPhrase: request.ConfirmationPhrase})
	if err != nil {
		return LiveExchangeOrderExecutionResult{}, err
	}
	findings := append([]PolicyFinding{}, preflight.Findings...)
	add := func(severity string, code string, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.EndpointMode == LiveExchangeEndpointProduction && os.Getenv(DirectLiveProductionEnv) != DirectLiveProductionAcceptance {
		add("blocker", "production_live_kill_switch_disabled", "Production direct live submission requires MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE=I_ACCEPT_PRODUCTION_CRYPTO_ORDER_RISK.")
	}
	if providerPolicyRestricted(provider) {
		policyFinding := providerPolicyFinding(provider)
		add(policyFinding.Severity, policyFinding.Code, policyFinding.Message)
	}
	if !liveProviderImplemented(provider) {
		add("blocker", "direct_live_provider_not_implemented", "This provider is registered for intent governance but does not have an in-process direct live client; use a deployment-owned adapter.")
	}
	if !contains([]string{"market", "limit"}, request.OrderType) {
		add("blocker", "order_type_not_supported_by_direct_client", "The in-process direct client supports only market and limit spot orders.")
	}
	if request.Submit && request.DryRun {
		add("blocker", "submit_conflicts_with_dry_run", "submit=true cannot be combined with dry_run=true.")
	}
	if request.Submit && request.EndpointMode == LiveExchangeEndpointSandbox && !liveProviderSandboxSupported(provider) {
		add("blocker", "sandbox_not_available", "The selected provider does not expose a supported sandbox endpoint in this direct client.")
	}
	if intent != nil && normalizeExchangeOrderIntentStatus(intent.Status) != ExchangeOrderIntentStatusPrepared {
		add("blocker", "intent_not_prepared", "Only prepared order intents can be submitted by the direct live client.")
	}
	if request.Submit {
		if duplicateFinding, duplicate := liveDuplicateSubmissionFinding(workspace, request, provider); duplicate {
			findings = append(findings, duplicateFinding)
		}
	}
	if hasBlockingFinding(findings) {
		result := LiveExchangeOrderExecutionResult{GeneratedAt: time.Now().UTC(), Allowed: false, Provider: provider, EndpointMode: request.EndpointMode, Preflight: preflight, Findings: findings, Checklist: liveExecutionChecklist()}
		record := buildLiveExecutionRecord(request, provider, LiveExchangeExecutionStatusRejected, "", LiveExchangeSignedRequestPreview{}, 0, "", "", findings)
		_ = s.persistLiveExecutionRecord(record, "")
		result.Record = &record
		return result, errors.New("live exchange order failed policy gates")
	}
	result := LiveExchangeOrderExecutionResult{GeneratedAt: time.Now().UTC(), Allowed: true, Provider: provider, EndpointMode: request.EndpointMode, Preflight: preflight, Findings: findings, Checklist: liveExecutionChecklist()}
	if request.DryRun || !request.Submit {
		preview := dryLiveExecutionPreview(provider, request)
		result.SignedRequestPreview = preview
		record := buildLiveExecutionRecord(request, provider, LiveExchangeExecutionStatusPreview, digestLiveExecutionRequest(request, provider), preview, 0, "", "", findings)
		if !request.DryRun {
			if err := s.persistLiveExecutionRecord(record, ""); err != nil {
				return result, err
			}
			result.Record = &record
		}
		return result, nil
	}
	credentials, err := s.resolveLiveExecutionCredentials(account)
	if err != nil {
		add("blocker", "credential_resolution_failed", "A required API credential reference could not be resolved from env: or vault: storage.")
		result.Findings = findings
		return result, err
	}
	providerRequest, err := buildLiveProviderRequest(provider, request, credentials, time.Now().UTC())
	if err != nil {
		add("blocker", "provider_request_build_failed", err.Error())
		result.Findings = findings
		return result, err
	}
	result.SignedRequestPreview = providerRequest.preview
	payloadDigest := digestLiveExecutionRequest(request, provider)
	reservation := buildLiveExecutionRecord(request, provider, LiveExchangeExecutionStatusSubmitting, payloadDigest, providerRequest.preview, 0, "", "", findings)
	if err := s.persistLiveExecutionReservation(reservation); err != nil {
		add("blocker", "live_submission_reservation_failed", err.Error())
		result.Findings = findings
		return result, err
	}
	result.Record = &reservation
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	httpStatus, responseBody, submitErr := submitLiveProviderRequest(ctx, client, providerRequest)
	responseDigest := ""
	responseExcerpt := ""
	if len(responseBody) > 0 {
		responseDigest = digestStrings("live_exchange_response", string(responseBody))
		responseExcerpt = bounded(redactProviderResponseExcerpt(string(responseBody)), 2000)
	}
	accepted, providerRejectionReason := liveProviderResponseAccepted(provider, httpStatus, responseBody)
	status := LiveExchangeExecutionStatusSubmitted
	if submitErr != nil || !accepted {
		status = LiveExchangeExecutionStatusFailed
		if submitErr != nil {
			add("blocker", "provider_submission_failed", submitErr.Error())
		} else {
			add("blocker", "provider_submission_rejected", providerRejectionReason)
		}
	}
	externalReference := extractLiveExternalReference(provider, responseBody, providerRequest.externalClient)
	finalRecord := reservation
	finalRecord.UpdatedAt = time.Now().UTC()
	finalRecord.Status = status
	finalRecord.HTTPStatusCode = httpStatus
	finalRecord.ExternalReference = bounded(externalReference, 180)
	finalRecord.ResponseDigestSHA256 = responseDigest
	finalRecord.ResponseExcerpt = responseExcerpt
	finalRecord.Findings = append([]PolicyFinding{}, findings...)
	if err := s.finalizeLiveExecutionRecord(finalRecord, externalReference); err != nil {
		return result, err
	}
	result.Submitted = status == LiveExchangeExecutionStatusSubmitted
	result.Record = &finalRecord
	result.Findings = findings
	_ = workspace
	if status != LiveExchangeExecutionStatusSubmitted {
		return result, errors.New("live exchange order was not accepted by provider")
	}
	return result, nil
}

// LiveExchangeOrderExecutions returns the current no-secret live execution ledger.
func (s *Store) LiveExchangeOrderExecutions() ([]LiveExchangeOrderExecutionRecord, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	return append([]LiveExchangeOrderExecutionRecord{}, workspace.LiveExchangeOrderExecutions...), nil
}

func (s *Store) liveExecutionContext(request LiveExchangeOrderExecutionRequest) (Workspace, ExchangeAccount, *ExchangeOrderIntentRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Workspace{}, ExchangeAccount{}, nil, err
	}
	workspace.ensure()
	var intent *ExchangeOrderIntentRecord
	if request.ExchangeOrderIntentID != "" {
		for index := range workspace.ExchangeOrderIntents {
			if workspace.ExchangeOrderIntents[index].ID == request.ExchangeOrderIntentID {
				copy := workspace.ExchangeOrderIntents[index]
				intent = &copy
				break
			}
		}
		if intent == nil {
			return Workspace{}, ExchangeAccount{}, nil, errors.New("exchange order intent not found")
		}
	}
	if request.ExchangeAccountID == "" && intent != nil {
		request.ExchangeAccountID = intent.Report.ExchangeAccountID
	}
	account, ok := findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID)
	if !ok {
		return Workspace{}, ExchangeAccount{}, nil, errors.New("exchange account not found")
	}
	return workspace, account, intent, nil
}

func (s *Store) resolveLiveExecutionCredentials(account ExchangeAccount) (liveExchangeCredentialSet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	apiKey, err := s.resolveSecretReferenceLocked(account.APIKeyReference)
	if err != nil {
		return liveExchangeCredentialSet{}, err
	}
	secret, err := s.resolveSecretReferenceLocked(account.SecretReference)
	if err != nil {
		return liveExchangeCredentialSet{}, err
	}
	passphrase := ""
	if strings.TrimSpace(account.PassphraseReference) != "" {
		passphrase, err = s.resolveSecretReferenceLocked(account.PassphraseReference)
		if err != nil {
			return liveExchangeCredentialSet{}, err
		}
	}
	if apiKey == "" || secret == "" {
		return liveExchangeCredentialSet{}, errors.New("exchange API key and secret references must resolve to non-empty values")
	}
	return liveExchangeCredentialSet{apiKey: apiKey, secret: secret, passphrase: passphrase}, nil
}

func (s *Store) resolveSecretReferenceLocked(reference string) (string, error) {
	reference = strings.TrimSpace(reference)
	if !validReference(reference) {
		return "", fmt.Errorf("invalid secret reference %q", reference)
	}
	if strings.HasPrefix(reference, "env:") {
		name := strings.TrimPrefix(reference, "env:")
		value, ok := os.LookupEnv(name)
		if !ok || value == "" {
			return "", fmt.Errorf("environment secret reference %s is missing", reference)
		}
		return value, nil
	}
	id := strings.TrimPrefix(reference, "vault:")
	document, err := s.loadVaultLocked()
	if err != nil {
		return "", err
	}
	index := findVaultSecretIndex(document.Secrets, id)
	if index < 0 {
		return "", fmt.Errorf("vault secret reference %s is missing", reference)
	}
	envelope := document.Secrets[index]
	key, _, err := deriveVaultKey(DefaultVaultMasterKeyEnv)
	if err != nil {
		return "", err
	}
	nonce, err := base64.StdEncoding.DecodeString(envelope.NonceBase64)
	if err != nil {
		return "", err
	}
	ciphertext, err := base64.StdEncoding.DecodeString(envelope.CiphertextBase64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, vaultAAD(envelope.ID, envelope.Kind))
	if err != nil {
		return "", fmt.Errorf("vault secret %s could not be decrypted", reference)
	}
	return string(plaintext), nil
}

func (s *Store) persistLiveExecutionRecord(record LiveExchangeOrderExecutionRecord, externalReference string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.LiveExchangeOrderExecutions = append([]LiveExchangeOrderExecutionRecord{record}, workspace.LiveExchangeOrderExecutions...)
	if len(workspace.LiveExchangeOrderExecutions) > s.maxActions {
		workspace.LiveExchangeOrderExecutions = workspace.LiveExchangeOrderExecutions[:s.maxActions]
	}
	if record.ExchangeOrderIntentID != "" && record.Status == LiveExchangeExecutionStatusSubmitted {
		for index := range workspace.ExchangeOrderIntents {
			if workspace.ExchangeOrderIntents[index].ID != record.ExchangeOrderIntentID {
				continue
			}
			now := time.Now().UTC()
			workspace.ExchangeOrderIntents[index].Status = ExchangeOrderIntentStatusExternallyExecuted
			workspace.ExchangeOrderIntents[index].ExternalReference = externalReference
			workspace.ExchangeOrderIntents[index].StatusReason = "Direct live exchange client submitted the order and recorded a provider response digest."
			workspace.ExchangeOrderIntents[index].StatusActor = record.Actor
			workspace.ExchangeOrderIntents[index].StatusChangedAt = now
			workspace.ExchangeOrderIntents[index].UpdatedAt = now
		}
	}
	workspace.UpdatedAt = time.Now().UTC()
	return s.saveLocked(workspace)
}

// persistLiveExecutionReservation atomically stores a submitting record before provider I/O so concurrent callers cannot submit the same order twice.
func (s *Store) persistLiveExecutionReservation(record LiveExchangeOrderExecutionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	for _, existing := range workspace.LiveExchangeOrderExecutions {
		if !liveDuplicateBlockingStatus(existing.Status) {
			continue
		}
		if existing.Provider != record.Provider || existing.EndpointMode != record.EndpointMode || existing.ExchangeAccountID != record.ExchangeAccountID {
			continue
		}
		if record.SignedRequestPreview.ExternalClientOrderID != "" && existing.SignedRequestPreview.ExternalClientOrderID == record.SignedRequestPreview.ExternalClientOrderID {
			return errors.New("a submitted or in-flight live order already uses this provider client order id; create a new client_order_id before resubmission")
		}
		if record.PayloadDigestSHA256 != "" && existing.PayloadDigestSHA256 == record.PayloadDigestSHA256 {
			return errors.New("an identical submitted or in-flight live order payload already exists in the no-secret execution ledger; change the client_order_id or record an explicit replacement workflow before resubmission")
		}
	}
	workspace.LiveExchangeOrderExecutions = append([]LiveExchangeOrderExecutionRecord{record}, workspace.LiveExchangeOrderExecutions...)
	if len(workspace.LiveExchangeOrderExecutions) > s.maxActions {
		workspace.LiveExchangeOrderExecutions = workspace.LiveExchangeOrderExecutions[:s.maxActions]
	}
	workspace.UpdatedAt = time.Now().UTC()
	return s.saveLocked(workspace)
}

// finalizeLiveExecutionRecord replaces a submitting reservation with the final provider response and reconciles prepared intents.
func (s *Store) finalizeLiveExecutionRecord(record LiveExchangeOrderExecutionRecord, externalReference string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	replaced := false
	for index := range workspace.LiveExchangeOrderExecutions {
		if workspace.LiveExchangeOrderExecutions[index].ID != record.ID {
			continue
		}
		if record.CreatedAt.IsZero() {
			record.CreatedAt = workspace.LiveExchangeOrderExecutions[index].CreatedAt
		}
		workspace.LiveExchangeOrderExecutions[index] = record
		replaced = true
		break
	}
	if !replaced {
		workspace.LiveExchangeOrderExecutions = append([]LiveExchangeOrderExecutionRecord{record}, workspace.LiveExchangeOrderExecutions...)
	}
	if len(workspace.LiveExchangeOrderExecutions) > s.maxActions {
		workspace.LiveExchangeOrderExecutions = workspace.LiveExchangeOrderExecutions[:s.maxActions]
	}
	if record.ExchangeOrderIntentID != "" && record.Status == LiveExchangeExecutionStatusSubmitted {
		for index := range workspace.ExchangeOrderIntents {
			if workspace.ExchangeOrderIntents[index].ID != record.ExchangeOrderIntentID {
				continue
			}
			now := time.Now().UTC()
			workspace.ExchangeOrderIntents[index].Status = ExchangeOrderIntentStatusExternallyExecuted
			workspace.ExchangeOrderIntents[index].ExternalReference = externalReference
			workspace.ExchangeOrderIntents[index].StatusReason = "Direct live exchange client submitted the order and recorded a provider response digest."
			workspace.ExchangeOrderIntents[index].StatusActor = record.Actor
			workspace.ExchangeOrderIntents[index].StatusChangedAt = now
			workspace.ExchangeOrderIntents[index].UpdatedAt = now
		}
	}
	workspace.UpdatedAt = time.Now().UTC()
	return s.saveLocked(workspace)
}

// liveDuplicateSubmissionFinding returns a blocker when the current live submission appears to repeat an already accepted provider order.
func liveDuplicateSubmissionFinding(workspace Workspace, request LiveExchangeOrderExecutionRequest, provider string) (PolicyFinding, bool) {
	payloadDigest := digestLiveExecutionRequest(request, provider)
	for _, record := range workspace.LiveExchangeOrderExecutions {
		if !liveDuplicateBlockingStatus(record.Status) {
			continue
		}
		if record.Provider != provider || record.EndpointMode != request.EndpointMode || record.ExchangeAccountID != request.ExchangeAccountID {
			continue
		}
		if request.ClientOrderID != "" && record.SignedRequestPreview.ExternalClientOrderID == request.ClientOrderID {
			return PolicyFinding{Severity: "blocker", Code: "duplicate_live_client_order_id", Message: "A submitted or in-flight live order already uses this provider client order id; create a new client_order_id before resubmission."}, true
		}
		if record.PayloadDigestSHA256 != "" && record.PayloadDigestSHA256 == payloadDigest {
			return PolicyFinding{Severity: "blocker", Code: "duplicate_live_payload_digest", Message: "An identical submitted or in-flight live order payload already exists in the no-secret execution ledger; change the client_order_id or record an explicit replacement workflow before resubmission."}, true
		}
	}
	return PolicyFinding{}, false
}

// liveDuplicateBlockingStatus reports whether a ledger state should block another identical provider submission.
func liveDuplicateBlockingStatus(status string) bool {
	switch status {
	case LiveExchangeExecutionStatusSubmitting, LiveExchangeExecutionStatusSubmitted:
		return true
	default:
		return false
	}
}

// liveProviderResponseAccepted validates provider-specific success envelopes in addition to HTTP 2xx status codes.
func liveProviderResponseAccepted(provider string, httpStatus int, body []byte) (bool, string) {
	if httpStatus < 200 || httpStatus > 299 {
		return false, fmt.Sprintf("Provider returned HTTP %d.", httpStatus)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return true, "provider returned an empty successful response"
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return true, "provider response was not JSON but HTTP status was successful"
	}
	provider = normalizeProvider(provider)
	switch provider {
	case "kraken":
		if values, ok := payload["error"].([]any); ok && len(values) > 0 {
			return false, "Kraken response contains non-empty error list."
		}
	case "kucoin":
		if code := strings.TrimSpace(fmt.Sprint(payload["code"])); code != "" && code != "200000" {
			return false, "KuCoin response code is not 200000."
		}
	case "bybit":
		if code, ok := numericString(payload["retCode"]); ok && code != "0" {
			return false, "Bybit retCode is not 0."
		}
	case "bitget":
		if code := strings.TrimSpace(fmt.Sprint(payload["code"])); code != "" && code != "00000" && code != "0" {
			return false, "Bitget response code is not 00000."
		}
	case "crypto_com":
		if code, ok := numericString(payload["code"]); ok && code != "0" {
			return false, "Crypto.com response code is not 0."
		}
	case "htx", "huobi":
		if status := strings.ToLower(strings.TrimSpace(fmt.Sprint(payload["status"]))); status != "" && status != "ok" {
			return false, "HTX/Huobi response status is not ok."
		}
	case "btc_trade_ua", "crexsoft":
		if success, ok := truthyProviderSuccess(payload["success"]); ok && !success {
			return false, provider + " response success flag is false."
		}
	case "binance", "upbit", "bitfinex", "qutrade", "garantex":
		if message := strings.TrimSpace(fmt.Sprint(payload["error"])); message != "" && message != "<nil>" {
			return false, provider + " response contains an error field."
		}
	}
	return true, "provider response accepted"
}

// numericString normalizes common JSON number representations used by exchange response codes.
func numericString(value any) (string, bool) {
	switch typed := value.(type) {
	case nil:
		return "", false
	case string:
		return strings.TrimSpace(typed), strings.TrimSpace(typed) != ""
	case float64:
		return strconv.FormatInt(int64(typed), 10), true
	case int:
		return strconv.Itoa(typed), true
	case int64:
		return strconv.FormatInt(typed, 10), true
	default:
		text := strings.TrimSpace(fmt.Sprint(value))
		return text, text != "" && text != "<nil>"
	}
}

// truthyProviderSuccess converts common JSON success flags returned by smaller exchange APIs.
func truthyProviderSuccess(value any) (bool, bool) {
	switch typed := value.(type) {
	case nil:
		return false, false
	case bool:
		return typed, true
	case string:
		text := strings.ToLower(strings.TrimSpace(typed))
		if text == "" {
			return false, false
		}
		return text == "1" || text == "true" || text == "ok" || text == "success", true
	case float64:
		return typed == 1, true
	case int:
		return typed == 1, true
	default:
		text := strings.ToLower(strings.TrimSpace(fmt.Sprint(value)))
		if text == "" || text == "<nil>" {
			return false, false
		}
		return text == "1" || text == "true" || text == "ok" || text == "success", true
	}
}

func normalizeLiveExchangeOrderExecutionRequest(request LiveExchangeOrderExecutionRequest) LiveExchangeOrderExecutionRequest {
	request.ExchangeOrderIntentID = strings.TrimSpace(request.ExchangeOrderIntentID)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Provider = normalizeProvider(request.Provider)
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" || request.EndpointMode == "testnet" || request.EndpointMode == "test" {
		request.EndpointMode = LiveExchangeEndpointSandbox
	}
	request.ActionKind = strings.ToLower(strings.TrimSpace(request.ActionKind))
	request.Side = strings.ToLower(strings.TrimSpace(request.Side))
	if request.Side == "" {
		request.Side = request.ActionKind
	}
	request.Symbol = strings.ToUpper(bounded(strings.TrimSpace(request.Symbol), 60))
	request.BaseAsset = normalizeAsset(request.BaseAsset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Amount = bounded(strings.TrimSpace(request.Amount), 80)
	request.OrderType = strings.ToLower(strings.TrimSpace(request.OrderType))
	if request.OrderType == "" {
		request.OrderType = "market"
	}
	request.LimitPrice = bounded(strings.TrimSpace(request.LimitPrice), 80)
	request.TimeInForce = strings.ToUpper(bounded(strings.TrimSpace(request.TimeInForce), 12))
	request.ClientOrderID = bounded(strings.TrimSpace(request.ClientOrderID), 120)
	request.ProviderAccountID = bounded(strings.TrimSpace(request.ProviderAccountID), 120)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

func fillLiveExecutionRequestFromIntent(request LiveExchangeOrderExecutionRequest, intent *ExchangeOrderIntentRecord) LiveExchangeOrderExecutionRequest {
	if intent == nil {
		return request
	}
	report := intent.Report
	if request.ExchangeAccountID == "" {
		request.ExchangeAccountID = report.ExchangeAccountID
	}
	if request.Provider == "" {
		request.Provider = report.Provider
	}
	if request.ActionKind == "" {
		request.ActionKind = report.ActionKind
	}
	if request.Side == "" {
		request.Side = report.Side
	}
	if request.Symbol == "" {
		request.Symbol = report.Symbol
	}
	if request.BaseAsset == "" {
		request.BaseAsset = report.BaseAsset
	}
	if request.QuoteAsset == "" {
		request.QuoteAsset = report.QuoteAsset
	}
	if request.Amount == "" {
		request.Amount = report.Amount
	}
	if request.OrderType == "" {
		request.OrderType = report.OrderType
	}
	if request.LimitPrice == "" {
		request.LimitPrice = report.LimitPrice
	}
	if request.TimeInForce == "" {
		request.TimeInForce = report.TimeInForce
	}
	if request.ClientOrderID == "" {
		request.ClientOrderID = report.ClientOrderID
	}
	if request.SlippageBps == 0 {
		request.SlippageBps = report.MaxSlippageBps
	}
	return normalizeLiveExchangeOrderExecutionRequest(request)
}

func liveProviderImplemented(provider string) bool {
	provider = normalizeProvider(provider)
	if providerPolicyRestricted(provider) {
		return false
	}
	switch provider {
	case "binance", "kraken", "kucoin", "bybit", "upbit", "bitget", "crypto_com", "bitfinex", "htx", "huobi", "btc_trade_ua", "qutrade", "crexsoft":
		return true
	default:
		return false
	}
}

func liveProviderSandboxSupported(provider string) bool {
	provider = normalizeProvider(provider)
	if providerPolicyRestricted(provider) {
		return false
	}
	switch provider {
	case "binance", "kucoin", "bybit":
		return true
	default:
		return false
	}
}

func liveExecutionChecklist() []string {
	return []string{"Use IP-restricted API keys with withdrawal permissions disabled.", "Prefer sandbox endpoint mode until a provider-specific test order has succeeded.", "Keep provider account balances, fees, precision filters, and minimum notional checks under operator review before production submission.", "Record provider order ids and reconcile fills through read-only account endpoints outside the WebUI process.", "Use accepted-drift style reviews for any policy bypass or manual override."}
}

func dryLiveExecutionPreview(provider string, request LiveExchangeOrderExecutionRequest) LiveExchangeSignedRequestPreview {
	host, path := liveEndpointHostPath(provider, request.EndpointMode)
	return LiveExchangeSignedRequestPreview{Provider: provider, Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: path, HeaderNames: liveProviderHeaderNames(provider), BodyDigestSHA256: digestLiveExecutionRequest(request, provider), ExternalClientOrderID: request.ClientOrderID}
}

func buildLiveProviderRequest(provider string, request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	switch normalizeProvider(provider) {
	case "binance":
		return buildBinanceLiveOrderRequest(request, credentials, now)
	case "kraken":
		return buildKrakenLiveOrderRequest(request, credentials, now)
	case "kucoin":
		return buildKuCoinLiveOrderRequest(request, credentials, now)
	case "bybit":
		return buildBybitLiveOrderRequest(request, credentials, now)
	case "upbit":
		return buildUpbitLiveOrderRequest(request, credentials, now)
	case "bitget":
		return buildBitgetLiveOrderRequest(request, credentials, now)
	case "crypto_com":
		return buildCryptoComLiveOrderRequest(request, credentials, now)
	case "bitfinex":
		return buildBitfinexLiveOrderRequest(request, credentials, now)
	case "htx", "huobi":
		return buildHTXLiveOrderRequest(request, credentials, now)
	case "btc_trade_ua":
		return buildBTCTradeUALiveOrderRequest(request, credentials, now)
	case "qutrade":
		return buildQutradeLiveOrderRequest(request, credentials, now)
	case "garantex":
		return buildGarantexLiveOrderRequest(request, credentials, now)
	case "crexsoft":
		return buildCrexsoftLiveOrderRequest(request, credentials, now)
	default:
		return liveExchangeProviderRequest{}, fmt.Errorf("direct live provider %q is not implemented", provider)
	}
}

func buildBinanceLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "api.binance.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "testnet.binance.vision"
	}
	endpointPath := "/api/v3/order"
	values := url.Values{}
	values.Set("symbol", request.Symbol)
	values.Set("side", strings.ToUpper(request.Side))
	values.Set("type", strings.ToUpper(request.OrderType))
	values.Set("quantity", request.Amount)
	if request.OrderType == "limit" {
		values.Set("price", request.LimitPrice)
		values.Set("timeInForce", defaultTimeInForce(request.TimeInForce))
	}
	if request.ClientOrderID != "" {
		values.Set("newClientOrderId", request.ClientOrderID)
	}
	values.Set("recvWindow", "5000")
	values.Set("timestamp", strconv.FormatInt(now.UnixMilli(), 10))
	query := values.Encode()
	signature := hmacHexSHA256(credentials.secret, query)
	query += "&signature=" + url.QueryEscape(signature)
	fullURL := "https://" + host + endpointPath + "?" + query
	preview := LiveExchangeSignedRequestPreview{Provider: "binance", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"X-MBX-APIKEY"}, QueryDigestSHA256: digestStrings("binance_query", query), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: fullURL, headers: map[string]string{"X-MBX-APIKEY": credentials.apiKey}, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildKrakenLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		return liveExchangeProviderRequest{}, errors.New("kraken spot REST sandbox is not configured in this direct client")
	}
	host := "api.kraken.com"
	endpointPath := "/0/private/AddOrder"
	values := url.Values{}
	values.Set("nonce", strconv.FormatInt(now.UnixNano(), 10))
	values.Set("pair", request.Symbol)
	values.Set("type", strings.ToLower(request.Side))
	values.Set("ordertype", strings.ToLower(request.OrderType))
	values.Set("volume", request.Amount)
	if request.OrderType == "limit" {
		values.Set("price", request.LimitPrice)
	}
	body := []byte(values.Encode())
	signature, err := krakenAPISign(credentials.secret, endpointPath, body, values.Get("nonce"))
	if err != nil {
		return liveExchangeProviderRequest{}, err
	}
	preview := LiveExchangeSignedRequestPreview{Provider: "kraken", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"API-Key", "API-Sign", "Content-Type"}, BodyDigestSHA256: digestStrings("kraken_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"API-Key": credentials.apiKey, "API-Sign": signature, "Content-Type": "application/x-www-form-urlencoded"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func buildKuCoinLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	if credentials.passphrase == "" {
		return liveExchangeProviderRequest{}, errors.New("kucoin direct live client requires an API passphrase reference")
	}
	host := "api.kucoin.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "openapi-sandbox.kucoin.com"
	}
	endpointPath := "/api/v1/orders"
	bodyMap := map[string]string{"clientOid": clientOrderIDOrGenerated(request.ClientOrderID, now), "side": strings.ToLower(request.Side), "symbol": request.Symbol, "type": strings.ToLower(request.OrderType), "size": request.Amount}
	if request.OrderType == "limit" {
		bodyMap["price"] = request.LimitPrice
	}
	body, _ := json.Marshal(bodyMap)
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	prehash := timestamp + http.MethodPost + endpointPath + string(body)
	signature := hmacBase64SHA256(credentials.secret, prehash)
	passphrase := hmacBase64SHA256(credentials.secret, credentials.passphrase)
	preview := LiveExchangeSignedRequestPreview{Provider: "kucoin", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"KC-API-KEY", "KC-API-SIGN", "KC-API-TIMESTAMP", "KC-API-PASSPHRASE", "KC-API-VERSION", "Content-Type"}, BodyDigestSHA256: digestStrings("kucoin_body", string(body)), ExternalClientOrderID: bodyMap["clientOid"]}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"KC-API-KEY": credentials.apiKey, "KC-API-SIGN": signature, "KC-API-TIMESTAMP": timestamp, "KC-API-PASSPHRASE": passphrase, "KC-API-VERSION": "2", "Content-Type": "application/json"}, body: body, preview: preview, externalClient: bodyMap["clientOid"]}, nil
}

func buildBybitLiveOrderRequest(request LiveExchangeOrderExecutionRequest, credentials liveExchangeCredentialSet, now time.Time) (liveExchangeProviderRequest, error) {
	host := "api.bybit.com"
	if request.EndpointMode == LiveExchangeEndpointSandbox {
		host = "api-testnet.bybit.com"
	}
	endpointPath := "/v5/order/create"
	bodyMap := map[string]string{"category": "spot", "symbol": request.Symbol, "side": titleSide(request.Side), "orderType": titleOrderType(request.OrderType), "qty": request.Amount}
	if request.OrderType == "limit" {
		bodyMap["price"] = request.LimitPrice
		bodyMap["timeInForce"] = defaultTimeInForce(request.TimeInForce)
	}
	if request.ClientOrderID != "" {
		bodyMap["orderLinkId"] = request.ClientOrderID
	}
	body, _ := json.Marshal(bodyMap)
	timestamp := strconv.FormatInt(now.UnixMilli(), 10)
	recvWindow := "5000"
	signaturePayload := timestamp + credentials.apiKey + recvWindow + string(body)
	signature := hmacHexSHA256(credentials.secret, signaturePayload)
	preview := LiveExchangeSignedRequestPreview{Provider: "bybit", Method: http.MethodPost, EndpointMode: request.EndpointMode, URLHost: host, URLPath: endpointPath, HeaderNames: []string{"X-BAPI-API-KEY", "X-BAPI-SIGN", "X-BAPI-SIGN-TYPE", "X-BAPI-TIMESTAMP", "X-BAPI-RECV-WINDOW", "Content-Type"}, BodyDigestSHA256: digestStrings("bybit_body", string(body)), ExternalClientOrderID: request.ClientOrderID}
	return liveExchangeProviderRequest{method: http.MethodPost, url: "https://" + host + endpointPath, headers: map[string]string{"X-BAPI-API-KEY": credentials.apiKey, "X-BAPI-SIGN": signature, "X-BAPI-SIGN-TYPE": "2", "X-BAPI-TIMESTAMP": timestamp, "X-BAPI-RECV-WINDOW": recvWindow, "Content-Type": "application/json"}, body: body, preview: preview, externalClient: request.ClientOrderID}, nil
}

func submitLiveProviderRequest(ctx context.Context, client *http.Client, providerRequest liveExchangeProviderRequest) (int, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	request, err := http.NewRequestWithContext(ctx, providerRequest.method, providerRequest.url, bytes.NewReader(providerRequest.body))
	if err != nil {
		return 0, nil, err
	}
	for key, value := range providerRequest.headers {
		request.Header.Set(key, value)
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, nil, err
	}
	defer response.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if readErr != nil {
		return response.StatusCode, body, readErr
	}
	return response.StatusCode, body, nil
}

func buildLiveExecutionRecord(request LiveExchangeOrderExecutionRequest, provider string, status string, payloadDigest string, preview LiveExchangeSignedRequestPreview, httpStatus int, externalReference string, responseDigest string, findings []PolicyFinding) LiveExchangeOrderExecutionRecord {
	now := time.Now().UTC()
	if payloadDigest == "" {
		payloadDigest = digestLiveExecutionRequest(request, provider)
	}
	return LiveExchangeOrderExecutionRecord{ID: stableID("live_exchange_order", provider, request.Symbol, request.Side, request.OrderType, request.Amount, payloadDigest, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, Status: status, ExchangeOrderIntentID: request.ExchangeOrderIntentID, ExchangeAccountID: request.ExchangeAccountID, Provider: provider, EndpointMode: request.EndpointMode, Symbol: request.Symbol, Side: request.Side, OrderType: request.OrderType, Amount: request.Amount, LimitPrice: request.LimitPrice, PayloadDigestSHA256: payloadDigest, SignedRequestPreview: preview, HTTPStatusCode: httpStatus, ExternalReference: bounded(externalReference, 180), ResponseDigestSHA256: responseDigest, Findings: append([]PolicyFinding{}, findings...), Actor: request.Actor, Note: request.Note}
}

func digestLiveExecutionRequest(request LiveExchangeOrderExecutionRequest, provider string) string {
	return digestJSON(map[string]any{"intent_id": request.ExchangeOrderIntentID, "exchange_account_id": request.ExchangeAccountID, "provider": provider, "endpoint_mode": request.EndpointMode, "action_kind": request.ActionKind, "side": request.Side, "symbol": request.Symbol, "base_asset": request.BaseAsset, "quote_asset": request.QuoteAsset, "amount": request.Amount, "order_type": request.OrderType, "limit_price": request.LimitPrice, "time_in_force": request.TimeInForce, "client_order_id": request.ClientOrderID, "provider_account_id": request.ProviderAccountID, "slippage_bps": request.SlippageBps})
}

func liveEndpointHostPath(provider string, endpointMode string) (string, string) {
	switch normalizeProvider(provider) {
	case "binance":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "testnet.binance.vision", "/api/v3/order"
		}
		return "api.binance.com", "/api/v3/order"
	case "kraken":
		return "api.kraken.com", "/0/private/AddOrder"
	case "kucoin":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "openapi-sandbox.kucoin.com", "/api/v1/orders"
		}
		return "api.kucoin.com", "/api/v1/orders"
	case "bybit":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "api-testnet.bybit.com", "/v5/order/create"
		}
		return "api.bybit.com", "/v5/order/create"
	case "upbit":
		return "sg-api.upbit.com", "/v1/orders"
	case "bitget":
		return "api.bitget.com", "/api/v2/spot/trade/place-order"
	case "crypto_com":
		return "api.crypto.com", "/exchange/v1/private/create-order"
	case "bitfinex":
		return "api.bitfinex.com", "/v2/auth/w/order/submit"
	case "htx", "huobi":
		return "api.huobi.pro", "/v1/order/orders/place"
	case "btc_trade_ua":
		return "btc-trade.com.ua", "/api/{buy|sell}/{market}"
	case "qutrade":
		return "qutrade.io", "/api/v1/new_order/"
	case "garantex":
		if endpointMode == LiveExchangeEndpointSandbox {
			return "stage.garantex.biz", "/api/v2/orders"
		}
		return "garantex.org", "/api/v2/orders"
	case "crexsoft":
		return "crexsoft.com", "/tapi/"
	default:
		return "deployment-adapter-required", "/"
	}
}

func liveProviderHeaderNames(provider string) []string {
	switch normalizeProvider(provider) {
	case "binance":
		return []string{"X-MBX-APIKEY"}
	case "kraken":
		return []string{"API-Key", "API-Sign", "Content-Type"}
	case "kucoin":
		return []string{"KC-API-KEY", "KC-API-SIGN", "KC-API-TIMESTAMP", "KC-API-PASSPHRASE", "KC-API-VERSION", "Content-Type"}
	case "bybit":
		return []string{"X-BAPI-API-KEY", "X-BAPI-SIGN", "X-BAPI-SIGN-TYPE", "X-BAPI-TIMESTAMP", "X-BAPI-RECV-WINDOW", "Content-Type"}
	case "upbit":
		return []string{"Authorization", "Content-Type"}
	case "bitget":
		return []string{"ACCESS-KEY", "ACCESS-SIGN", "ACCESS-PASSPHRASE", "ACCESS-TIMESTAMP", "locale", "Content-Type"}
	case "crypto_com":
		return []string{"Content-Type"}
	case "bitfinex":
		return []string{"bfx-apikey", "bfx-nonce", "bfx-signature", "Content-Type"}
	case "htx", "huobi":
		return []string{"Content-Type"}
	case "btc_trade_ua":
		return []string{"public_key", "api_sign", "Content-Type"}
	case "qutrade":
		return []string{"API-Key", "API-Sign", "Content-Type"}
	case "garantex":
		return []string{"Authorization", "Content-Type"}
	case "crexsoft":
		return []string{"Key", "Sign", "Content-Type"}
	default:
		return []string{}
	}
}

func defaultTimeInForce(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	switch value {
	case "IOC", "FOK", "GTC":
		return value
	default:
		return "GTC"
	}
}

func titleSide(side string) string {
	if strings.EqualFold(side, "sell") {
		return "Sell"
	}
	return "Buy"
}

func titleOrderType(orderType string) string {
	if strings.EqualFold(orderType, "limit") {
		return "Limit"
	}
	return "Market"
}

func clientOrderIDOrGenerated(clientOrderID string, now time.Time) string {
	clientOrderID = strings.TrimSpace(clientOrderID)
	if clientOrderID != "" {
		return clientOrderID
	}
	return "manax-" + strconv.FormatInt(now.UnixNano(), 36)
}

func hmacHexSHA256(secret string, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func hmacBase64SHA256(secret string, payload string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func krakenAPISign(secret string, path string, body []byte, nonce string) (string, error) {
	decodedSecret, err := base64.StdEncoding.DecodeString(secret)
	if err != nil {
		return "", errors.New("kraken API secret must be base64 encoded")
	}
	sha := sha256.Sum256(append([]byte(nonce), body...))
	mac := hmac.New(sha512.New, decodedSecret)
	_, _ = mac.Write(append([]byte(path), sha[:]...))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil)), nil
}

func extractLiveExternalReference(provider string, body []byte, externalClient string) string {
	if len(body) == 0 {
		return externalClient
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return externalClient
	}
	lookup := func(keys ...string) string {
		for _, key := range keys {
			if value, ok := payload[key]; ok {
				return fmt.Sprint(value)
			}
		}
		return ""
	}
	switch normalizeProvider(provider) {
	case "binance":
		if ref := lookup("orderId", "clientOrderId"); ref != "" {
			return bounded(ref, 180)
		}
	case "kraken":
		if result, ok := payload["result"].(map[string]any); ok {
			if txid, ok := result["txid"].([]any); ok && len(txid) > 0 {
				return bounded(fmt.Sprint(txid[0]), 180)
			}
		}
	case "kucoin":
		if data, ok := payload["data"].(map[string]any); ok {
			if ref := fmt.Sprint(data["orderId"]); ref != "" && ref != "<nil>" {
				return bounded(ref, 180)
			}
		}
	case "bybit":
		if result, ok := payload["result"].(map[string]any); ok {
			for _, key := range []string{"orderId", "orderLinkId"} {
				if ref := fmt.Sprint(result[key]); ref != "" && ref != "<nil>" {
					return bounded(ref, 180)
				}
			}
		}
	case "upbit":
		if ref := lookup("uuid", "identifier"); ref != "" {
			return bounded(ref, 180)
		}
	case "bitget":
		if data, ok := payload["data"].(map[string]any); ok {
			for _, key := range []string{"orderId", "clientOid"} {
				if ref := fmt.Sprint(data[key]); ref != "" && ref != "<nil>" {
					return bounded(ref, 180)
				}
			}
		}
	case "crypto_com":
		if result, ok := payload["result"].(map[string]any); ok {
			for _, key := range []string{"order_id", "client_oid"} {
				if ref := fmt.Sprint(result[key]); ref != "" && ref != "<nil>" {
					return bounded(ref, 180)
				}
			}
		}
	case "bitfinex":
		if items, ok := any(payload).(map[string]any); ok {
			if ref := fmt.Sprint(items["id"]); ref != "" && ref != "<nil>" {
				return bounded(ref, 180)
			}
		}
	case "htx", "huobi", "btc_trade_ua", "qutrade", "garantex", "crexsoft":
		if normalizeProvider(provider) == "crexsoft" {
			if returned, ok := payload["return"].(map[string]any); ok {
				for _, key := range []string{"order_id", "id"} {
					if ref := fmt.Sprint(returned[key]); ref != "" && ref != "<nil>" {
						return bounded(ref, 180)
					}
				}
			}
		}
		for _, key := range []string{"data", "order_id", "id"} {
			if ref := lookup(key); ref != "" {
				return bounded(ref, 180)
			}
		}
	}
	return bounded(externalClient, 180)
}

func redactProviderResponseExcerpt(value string) string {
	value = rawSecretPattern.ReplaceAllString(value, "redacted_secret_key")
	for _, marker := range []string{"apiKey", "signature", "API-Sign", "secret", "passphrase"} {
		value = strings.ReplaceAll(value, marker, "redacted")
	}
	return value
}

func liveExecutionRequestContainsRawSecret(value LiveExchangeOrderExecutionRequest) bool {
	data, _ := json.Marshal(value)
	return containsRawSecret(string(data))
}

func hasBlockingLiveFinding(findings []PolicyFinding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

func sortHeaderNames(headers map[string]string) []string {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
