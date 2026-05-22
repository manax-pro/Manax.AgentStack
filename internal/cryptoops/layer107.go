package cryptoops

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// FixtureCaptureExecutionGateEnv is the deployment-level switch for network fixture capture.
	FixtureCaptureExecutionGateEnv = "MANAX_FIXTURE_CAPTURE_EXECUTION"
	// FixtureCaptureExecutionGateValue is the exact value that permits live or sandbox provider calls during fixture capture.
	FixtureCaptureExecutionGateValue = "enabled"
	// WebhookVerifierBridgeExecutionGateEnv is the deployment-level switch for provider-specific verifier bridge calls.
	WebhookVerifierBridgeExecutionGateEnv = "MANAX_WEBHOOK_VERIFIER_BRIDGE_EXECUTION"
	// WebhookVerifierBridgeExecutionGateValue is the exact value that permits verifier bridge HTTP calls.
	WebhookVerifierBridgeExecutionGateValue = "enabled"
)

// ProviderFixtureCaptureCase defines one governed provider request that should become a recorded fixture.
type ProviderFixtureCaptureCase struct {
	// ID is an optional operator-supplied stable case identifier.
	ID string `json:"id,omitempty"`
	// Provider selects the direct provider or deployment bridge that will be exercised.
	Provider string `json:"provider"`
	// OperationKind selects payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// Environment labels the fixture as sandbox, testnet, production, or another deployment-reviewed environment.
	Environment string `json:"environment,omitempty"`
	// FixtureSetID groups compatible cases for one provider schema contract.
	FixtureSetID string `json:"fixture_set_id,omitempty"`
	// DispatchRequest contains the direct-dispatch request used to build and optionally submit the provider call.
	DispatchRequest LiveDirectDispatchRequest `json:"dispatch_request"`
	// Persist controls whether the generated fixture is saved when local validation accepts it.
	Persist bool `json:"persist"`
}

// ProviderFixtureCaptureRunRequest asks Manax to execute a bounded set of direct-dispatch cases and record redacted fixtures.
type ProviderFixtureCaptureRunRequest struct {
	// Cases lists provider-operation requests to exercise.
	Cases []ProviderFixtureCaptureCase `json:"cases"`
	// DefaultEnvironment is applied when a case does not provide its own environment label.
	DefaultEnvironment string `json:"default_environment,omitempty"`
	// DefaultFixtureSetID is applied when a case does not provide its own fixture set id.
	DefaultFixtureSetID string `json:"default_fixture_set_id,omitempty"`
	// Persist controls whether run evidence and generated fixture records are saved.
	Persist bool `json:"persist"`
	// SubmitNetwork requests real provider calls when each case is not dry-run and all gates pass.
	SubmitNetwork bool `json:"submit_network"`
	// DryRun forces all cases to preview-only mode regardless of their embedded request.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, test harness, or deployment job that created the capture run.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator context about the fixture capture purpose.
	Note string `json:"note,omitempty"`
}

// ProviderFixtureCaptureCaseResult stores one case outcome inside a capture run.
type ProviderFixtureCaptureCaseResult struct {
	// CaseID is the normalized case identifier.
	CaseID string `json:"case_id"`
	// Provider is the provider exercised by this case.
	Provider string `json:"provider"`
	// OperationKind is the operation family exercised by this case.
	OperationKind string `json:"operation_kind"`
	// Environment is the fixture environment label.
	Environment string `json:"environment,omitempty"`
	// Allowed reports whether local gates accepted the case.
	Allowed bool `json:"allowed"`
	// Submitted reports whether a real provider or bridge HTTP request was attempted.
	Submitted bool `json:"submitted"`
	// FixtureID stores the generated recorded fixture identifier when one was built.
	FixtureID string `json:"fixture_id,omitempty"`
	// DirectDispatchID stores the local direct-dispatch evidence row when one was produced.
	DirectDispatchID string `json:"direct_dispatch_id,omitempty"`
	// HTTPStatusCode stores the provider or bridge status code when a request was submitted.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// Findings lists local policy, submission, and fixture validation findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderFixtureCaptureRunRecord stores no-secret durable evidence for one fixture capture pass.
type ProviderFixtureCaptureRunRecord struct {
	// ID is the stable local capture-run identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the capture run was evaluated.
	CreatedAt time.Time `json:"created_at"`
	// Cases is the number of requested capture cases.
	Cases int `json:"cases"`
	// AllowedCases counts cases that passed local policy gates.
	AllowedCases int `json:"allowed_cases"`
	// SubmittedCases counts cases that attempted provider or bridge HTTP submission.
	SubmittedCases int `json:"submitted_cases"`
	// FixtureCases counts cases that produced a fixture preview.
	FixtureCases int `json:"fixture_cases"`
	// PersistedFixtures counts generated fixtures saved to the workspace.
	PersistedFixtures int `json:"persisted_fixtures"`
	// RequestDigestSHA256 fingerprints the normalized no-secret run request.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// Actor identifies the subsystem that created the run.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator context.
	Note string `json:"note,omitempty"`
	// Findings lists run-level blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderFixtureCaptureRunResult returns detailed case outcomes plus persisted run evidence.
type ProviderFixtureCaptureRunResult struct {
	// GeneratedAt is the UTC time when fixture capture completed.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether no run-level blocker occurred.
	Allowed bool `json:"allowed"`
	// Persisted reports whether the run record was written to the workspace.
	Persisted bool `json:"persisted"`
	// Record stores the durable no-secret run evidence.
	Record ProviderFixtureCaptureRunRecord `json:"record"`
	// CaseResults stores one result row per requested case.
	CaseResults []ProviderFixtureCaptureCaseResult `json:"case_results"`
	// Findings lists run-level blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// ProviderWebhookVerifierBridgeProfile documents one provider-specific webhook verification bridge profile.
type ProviderWebhookVerifierBridgeProfile struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// EventFamilies lists callback families expected from the provider.
	EventFamilies []string `json:"event_families"`
	// BridgeURLEnv names the non-secret environment variable containing the verifier endpoint.
	BridgeURLEnv string `json:"bridge_url_env"`
	// BridgeTokenEnv names the secret environment variable containing the verifier bearer token.
	BridgeTokenEnv string `json:"bridge_token_env"`
	// RequiredHeaderNames lists provider headers that should be forwarded to the verifier bridge.
	RequiredHeaderNames []string `json:"required_header_names"`
	// Notes summarizes provider-specific verification constraints.
	Notes []string `json:"notes"`
}

// ProviderWebhookVerifierBridgeRequest asks a deployment-owned bridge to verify one provider callback.
type ProviderWebhookVerifierBridgeRequest struct {
	// Provider selects the provider profile used to route verification.
	Provider string `json:"provider"`
	// Environment labels the webhook environment.
	Environment string `json:"environment,omitempty"`
	// EventType stores the provider-native event type when known.
	EventType string `json:"event_type,omitempty"`
	// Headers contains provider callback headers after HTTP canonicalization by the deployment entrypoint.
	Headers map[string]string `json:"headers,omitempty"`
	// RawPayload stores the raw callback body used only for digesting and bridge verification.
	RawPayload string `json:"raw_payload"`
	// PayloadPreview optionally stores a bounded redacted payload excerpt.
	PayloadPreview string `json:"payload_preview,omitempty"`
	// Persist controls whether bridge-dispatch evidence and accepted webhook verification rows are stored.
	Persist bool `json:"persist"`
}

// ProviderWebhookVerifierBridgeDispatchRecord stores no-secret bridge-verifier evidence.
type ProviderWebhookVerifierBridgeDispatchRecord struct {
	// ID is the stable local bridge verification dispatch identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when verification was attempted.
	CreatedAt time.Time `json:"created_at"`
	// Provider identifies the verifier profile.
	Provider string `json:"provider"`
	// Environment is sandbox, production, testnet, or another deployment-reviewed label.
	Environment string `json:"environment,omitempty"`
	// EventType stores the provider-native event type when known.
	EventType string `json:"event_type,omitempty"`
	// Submitted reports whether the external verifier bridge was called.
	Submitted bool `json:"submitted"`
	// Verified reports whether the bridge response accepted the callback.
	Verified bool `json:"verified"`
	// HTTPStatusCode stores the bridge response status code.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// RequestDigestSHA256 fingerprints the redacted verifier request.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// ResponseDigestSHA256 fingerprints the bounded redacted verifier response.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// Findings lists local and bridge verification findings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderWebhookVerifierBridgeResult returns bridge verification outcome and optional persisted evidence.
type ProviderWebhookVerifierBridgeResult struct {
	// GeneratedAt is the UTC time when verification finished.
	GeneratedAt time.Time `json:"generated_at"`
	// Verified reports whether the verifier bridge accepted the callback.
	Verified bool `json:"verified"`
	// Submitted reports whether the bridge HTTP call was attempted.
	Submitted bool `json:"submitted"`
	// Persisted reports whether no-secret evidence was saved.
	Persisted bool `json:"persisted"`
	// RequestPreview stores a bounded redacted verifier request body.
	RequestPreview string `json:"request_preview"`
	// ResponsePreview stores a bounded redacted verifier response body.
	ResponsePreview string `json:"response_preview,omitempty"`
	// Record stores durable no-secret verifier dispatch evidence.
	Record ProviderWebhookVerifierBridgeDispatchRecord `json:"record"`
	// Verification stores the regular webhook verification record when the bridge accepted the callback.
	Verification *ProviderWebhookVerificationRecord `json:"verification,omitempty"`
	// Findings lists local and bridge verification findings.
	Findings []PolicyFinding `json:"findings"`
}

// WalletConnectChainPolicyProfile documents chain-specific signer, gas, nonce, simulation, and broadcast expectations.
type WalletConnectChainPolicyProfile struct {
	// Chain is the chain family or EIP-155 namespace.
	Chain string `json:"chain"`
	// SimulationRequired reports whether simulation must complete before signing.
	SimulationRequired bool `json:"simulation_required"`
	// GasPolicy describes the expected gas-control strategy.
	GasPolicy string `json:"gas_policy"`
	// NoncePolicy describes the expected nonce-control strategy.
	NoncePolicy string `json:"nonce_policy"`
	// BroadcastPolicy describes whether broadcast is disabled or delegated to an external bridge.
	BroadcastPolicy string `json:"broadcast_policy"`
	// SupportedOperations lists operation families allowed on the chain profile.
	SupportedOperations []string `json:"supported_operations"`
	// RequiredScopes lists local scopes required before dispatch.
	RequiredScopes []string `json:"required_scopes"`
	// Notes contains operator-facing constraints.
	Notes []string `json:"notes"`
}

// JurisdictionSpecificTaxAdapterProfile describes a downstream country-specific accounting adapter boundary.
type JurisdictionSpecificTaxAdapterProfile struct {
	// Jurisdiction is the normalized country or region key.
	Jurisdiction string `json:"jurisdiction"`
	// DisplayName is the operator-facing profile label.
	DisplayName string `json:"display_name"`
	// ExportFormats lists supported evidence-export formats.
	ExportFormats []string `json:"export_formats"`
	// RequiredInputs lists data families required before a downstream tax adapter can compute final results.
	RequiredInputs []string `json:"required_inputs"`
	// AccountingNotes summarizes country-specific matching concepts that the adapter must implement.
	AccountingNotes []string `json:"accounting_notes"`
	// RiskNotes lists limitations that require deployment review.
	RiskNotes []string `json:"risk_notes"`
}

// RunProviderFixtureCapture executes governed direct dispatch cases and records redacted request/response fixtures.
func (s *Store) RunProviderFixtureCapture(ctx context.Context, request ProviderFixtureCaptureRunRequest, client *http.Client) (ProviderFixtureCaptureRunResult, error) {
	if s == nil {
		return ProviderFixtureCaptureRunResult{}, errors.New("crypto store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	request = normalizeProviderFixtureCaptureRunRequest(request)
	findings := validateProviderFixtureCaptureRunRequest(request)
	if request.SubmitNetwork && !request.DryRun && os.Getenv(FixtureCaptureExecutionGateEnv) != FixtureCaptureExecutionGateValue {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_execution_gate_disabled", Message: "Set MANAX_FIXTURE_CAPTURE_EXECUTION=enabled before live or sandbox fixture capture can submit provider calls."})
	}
	caseResults := make([]ProviderFixtureCaptureCaseResult, 0, len(request.Cases))
	persistedFixtures := 0
	if !hasBlocker(findings) {
		for _, item := range request.Cases {
			result, persisted := s.runProviderFixtureCaptureCase(ctx, item, request, client)
			if persisted {
				persistedFixtures++
			}
			caseResults = append(caseResults, result)
		}
	}
	record := buildProviderFixtureCaptureRunRecord(request, caseResults, persistedFixtures, findings, now)
	persisted := false
	if request.Persist && !hasBlocker(findings) {
		if err := s.persistProviderFixtureCaptureRun(record, now); err != nil {
			return ProviderFixtureCaptureRunResult{}, err
		}
		persisted = true
	}
	return ProviderFixtureCaptureRunResult{GeneratedAt: now, Allowed: !hasBlocker(findings), Persisted: persisted, Record: record, CaseResults: caseResults, Findings: findings}, nil
}

// ProviderWebhookVerifierBridgeProfiles returns deterministic verifier bridge routing metadata for supported provider families.
func ProviderWebhookVerifierBridgeProfiles() []ProviderWebhookVerifierBridgeProfile {
	profiles := []ProviderWebhookVerifierBridgeProfile{
		{Provider: "paypal", EventFamilies: []string{"checkout", "payment", "dispute", "payout"}, BridgeURLEnv: "MANAX_PAYPAL_WEBHOOK_VERIFIER_BRIDGE_URL", BridgeTokenEnv: "MANAX_PAYPAL_WEBHOOK_VERIFIER_BRIDGE_TOKEN", RequiredHeaderNames: []string{"paypal-auth-algo", "paypal-cert-url", "paypal-transmission-id", "paypal-transmission-sig", "paypal-transmission-time"}, Notes: []string{"PayPal verification normally requires provider certificate and webhook-id handling in a deployment-owned verifier."}},
		{Provider: "wise", EventFamilies: []string{"transfer", "profile", "balance", "quote"}, BridgeURLEnv: "MANAX_WISE_WEBHOOK_VERIFIER_BRIDGE_URL", BridgeTokenEnv: "MANAX_WISE_WEBHOOK_VERIFIER_BRIDGE_TOKEN", RequiredHeaderNames: []string{"x-signature-sha256", "x-delivery-id"}, Notes: []string{"Wise webhook verification depends on the deployment contract and event family; use a bridge with provider-side configuration."}},
		{Provider: "stripe", EventFamilies: []string{"checkout", "payment", "refund", "dispute", "payout"}, BridgeURLEnv: "MANAX_STRIPE_WEBHOOK_VERIFIER_BRIDGE_URL", BridgeTokenEnv: "MANAX_STRIPE_WEBHOOK_VERIFIER_BRIDGE_TOKEN", RequiredHeaderNames: []string{"stripe-signature"}, Notes: []string{"Local Stripe verification is already available; the bridge profile is for centralized multi-endpoint deployments."}},
		{Provider: "exchange_default", EventFamilies: []string{"fill", "balance", "deposit", "withdrawal", "order"}, BridgeURLEnv: "MANAX_EXCHANGE_WEBHOOK_VERIFIER_BRIDGE_URL", BridgeTokenEnv: "MANAX_EXCHANGE_WEBHOOK_VERIFIER_BRIDGE_TOKEN", RequiredHeaderNames: []string{"x-signature", "x-timestamp"}, Notes: []string{"Exchange callback semantics vary heavily; route through a deployment-owned verifier that knows the provider account and callback contract."}},
	}
	sort.SliceStable(profiles, func(i int, j int) bool { return profiles[i].Provider < profiles[j].Provider })
	return profiles
}

// VerifyProviderWebhookWithProfileBridge calls a provider-specific verifier bridge and stores no-secret verification evidence.
func (s *Store) VerifyProviderWebhookWithProfileBridge(ctx context.Context, request ProviderWebhookVerifierBridgeRequest, client *http.Client) (ProviderWebhookVerifierBridgeResult, error) {
	if s == nil {
		return ProviderWebhookVerifierBridgeResult{}, errors.New("crypto store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	normalized, profile, findings := normalizeWebhookVerifierBridgeRequest(request)
	preview := buildWebhookVerifierBridgeRequestPreview(normalized, profile)
	allowed := !hasBlocker(findings)
	submitted := false
	verified := false
	status := 0
	responsePreview := ""
	if allowed {
		if os.Getenv(WebhookVerifierBridgeExecutionGateEnv) != WebhookVerifierBridgeExecutionGateValue {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verifier_bridge_gate_disabled", Message: "Set MANAX_WEBHOOK_VERIFIER_BRIDGE_EXECUTION=enabled before verifier bridge submission."})
			allowed = false
		} else {
			if client == nil {
				client = &http.Client{Timeout: 30 * time.Second}
			}
			response, err := submitWebhookVerifierBridge(ctx, client, preview, profile)
			if err != nil {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verifier_bridge_submit_failed", Message: bounded(err.Error(), 240)})
				allowed = false
			} else {
				submitted = true
				status = response.StatusCode
				responsePreview = response.BodyPreview
				verified = response.StatusCode >= 200 && response.StatusCode <= 299 && bridgeResponseVerified(response.BodyPreview)
				if !verified {
					findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verifier_bridge_rejected", Message: "Verifier bridge did not return a success status with verified=true."})
				}
			}
		}
	}
	record := ProviderWebhookVerifierBridgeDispatchRecord{ID: stableID("webhook_bridge", normalized.Provider, normalized.EventType, normalized.RawPayload, now.Format(time.RFC3339Nano)), CreatedAt: now, Provider: normalized.Provider, Environment: normalized.Environment, EventType: normalized.EventType, Submitted: submitted, Verified: verified, HTTPStatusCode: status, RequestDigestSHA256: digestStrings(preview.BodyPreview), ResponseDigestSHA256: digestStrings(responsePreview), Findings: findings}
	var verification *ProviderWebhookVerificationRecord
	persisted := false
	if normalized.Persist {
		if err := s.persistWebhookVerifierBridgeDispatch(record, now); err != nil {
			return ProviderWebhookVerifierBridgeResult{}, err
		}
		persisted = true
	}
	if verified && normalized.Persist {
		verificationRecord := ProviderWebhookVerificationRecord{ID: stableID("webhook_verify", normalized.Provider, normalized.EventType, normalized.RawPayload), CreatedAt: now, Provider: normalized.Provider, Environment: bounded(strings.ToLower(strings.TrimSpace(normalized.Environment)), 40), Mode: WebhookVerifierModeBridge, EventType: bounded(strings.ToLower(strings.TrimSpace(normalized.EventType)), 160), Verified: true, PayloadDigestSHA256: digestStrings(normalized.RawPayload), HeaderDigestSHA256: jsonCompactDigest(normalized.Headers), BridgeStatusCode: status, PayloadPreview: bounded(redactSensitiveText(firstNonEmpty(normalized.PayloadPreview, normalized.RawPayload), 5000), 5000), Findings: findings}
		lifecycle, lifecycleFindings := buildProviderLifecycleEvent(ProviderLifecycleEventRequest{Provider: normalized.Provider, EventKind: ProviderLifecycleEventWebhook, EventType: normalized.EventType, Environment: normalized.Environment, Status: "accepted", SignatureVerified: true, PayloadPreview: verificationRecord.PayloadPreview, EventTime: now, Persist: true}, now)
		findings = append(findings, lifecycleFindings...)
		verificationRecord.Findings = findings
		if !hasBlocker(lifecycleFindings) {
			s.mu.Lock()
			workspace, err := s.loadLocked()
			if err != nil {
				s.mu.Unlock()
				return ProviderWebhookVerifierBridgeResult{}, err
			}
			workspace.ensure()
			workspace.ProviderWebhookVerifications = append([]ProviderWebhookVerificationRecord{verificationRecord}, workspace.ProviderWebhookVerifications...)
			workspace.ProviderLifecycleEvents = append([]ProviderLifecycleEventRecord{lifecycle}, workspace.ProviderLifecycleEvents...)
			if len(workspace.ProviderWebhookVerifications) > s.maxActions {
				workspace.ProviderWebhookVerifications = workspace.ProviderWebhookVerifications[:s.maxActions]
			}
			if len(workspace.ProviderLifecycleEvents) > s.maxActions {
				workspace.ProviderLifecycleEvents = workspace.ProviderLifecycleEvents[:s.maxActions]
			}
			workspace.UpdatedAt = now
			err = s.saveLocked(workspace)
			s.mu.Unlock()
			if err != nil {
				return ProviderWebhookVerifierBridgeResult{}, err
			}
			verification = &verificationRecord
		}
	}
	return ProviderWebhookVerifierBridgeResult{GeneratedAt: now, Verified: verified, Submitted: submitted, Persisted: persisted, RequestPreview: preview.BodyPreview, ResponsePreview: responsePreview, Record: record, Verification: verification, Findings: findings}, nil
}

// WalletConnectChainPolicyProfiles returns chain-specific signer policy templates for external bridge deployments.
func WalletConnectChainPolicyProfiles() []WalletConnectChainPolicyProfile {
	profiles := []WalletConnectChainPolicyProfile{
		{Chain: "eip155:1", SimulationRequired: true, GasPolicy: "eip1559_max_fee_and_priority_fee_cap", NoncePolicy: "external_bridge_pending_nonce_lock", BroadcastPolicy: WalletBroadcastExternalBridge, SupportedOperations: []string{LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}, RequiredScopes: []string{"wallet.sign_transaction", "wallet.simulate", "wallet.broadcast"}, Notes: []string{"Use chain simulation before signature prompts and record gas/nonce evidence."}},
		{Chain: "eip155:137", SimulationRequired: true, GasPolicy: "polygon_dynamic_fee_cap", NoncePolicy: "external_bridge_pending_nonce_lock", BroadcastPolicy: WalletBroadcastExternalBridge, SupportedOperations: []string{LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}, RequiredScopes: []string{"wallet.sign_transaction", "wallet.simulate", "wallet.broadcast"}, Notes: []string{"Treat approvals and unlimited allowance requests as high-risk smart-contract calls."}},
		{Chain: "ton", SimulationRequired: true, GasPolicy: "ton_fee_estimate_with_balance_floor", NoncePolicy: "ton_seqno_lock", BroadcastPolicy: WalletBroadcastExternalBridge, SupportedOperations: []string{LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}, RequiredScopes: []string{"wallet.sign_transaction", "wallet.simulate", "wallet.broadcast"}, Notes: []string{"Use bridge-side wallet state for seqno and fee validation."}},
		{Chain: "bitcoin", SimulationRequired: true, GasPolicy: "fee_rate_cap_and_change_output_review", NoncePolicy: "utxo_lock", BroadcastPolicy: WalletBroadcastExternalBridge, SupportedOperations: []string{LiveOperationWithdrawal}, RequiredScopes: []string{"wallet.sign_transaction", "wallet.broadcast"}, Notes: []string{"UTXO selection and change-output review must occur inside the external signer bridge."}},
	}
	return profiles
}

// JurisdictionSpecificTaxAdapterProfiles returns downstream accounting adapter profiles beyond generic evidence exports.
func JurisdictionSpecificTaxAdapterProfiles() []JurisdictionSpecificTaxAdapterProfile {
	return []JurisdictionSpecificTaxAdapterProfile{
		{Jurisdiction: "us", DisplayName: "United States adapter boundary", ExportFormats: []string{"csv", "spreadsheetml"}, RequiredInputs: []string{"opening_balances", "fills", "fees", "transfers", "staking_rewards", "airdrops", "lot_identification_evidence"}, AccountingNotes: []string{"FIFO and specific-identification workflows require trade-time lot evidence and transfer provenance."}, RiskNotes: []string{"Not a filing form; feed a reviewed downstream tax tool or professional workflow."}},
		{Jurisdiction: "uk", DisplayName: "United Kingdom adapter boundary", ExportFormats: []string{"csv", "spreadsheetml"}, RequiredInputs: []string{"opening_balances", "fills", "fees", "same_day_matches", "thirty_day_matches", "section_104_pool_evidence"}, AccountingNotes: []string{"Pooling, same-day matching, and thirty-day matching must be implemented by the country-specific downstream adapter."}, RiskNotes: []string{"Evidence export preserves hints; it does not compute final UK tax treatment."}},
		{Jurisdiction: "eu", DisplayName: "European Union member-state adapter boundary", ExportFormats: []string{"csv", "spreadsheetml"}, RequiredInputs: []string{"member_state", "opening_balances", "fills", "fees", "transfers", "staking_rewards", "local_fiat_marks"}, AccountingNotes: []string{"EU member-state rules differ; choose a country adapter before final reporting."}, RiskNotes: []string{"Generic EU evidence is insufficient for final local reporting."}},
		{Jurisdiction: "generic", DisplayName: "Generic reconciliation adapter boundary", ExportFormats: []string{"csv", "spreadsheetml"}, RequiredInputs: []string{"opening_balances", "fills", "fees", "cash_flows", "provider_lifecycle_events"}, AccountingNotes: []string{"Use for audit and reconciliation before jurisdiction-specific tax processing."}, RiskNotes: []string{"Generic reports are not jurisdiction-specific tax advice."}},
	}
}

func (s *Store) runProviderFixtureCaptureCase(ctx context.Context, item ProviderFixtureCaptureCase, run ProviderFixtureCaptureRunRequest, client *http.Client) (ProviderFixtureCaptureCaseResult, bool) {
	caseID := strings.TrimSpace(item.ID)
	if caseID == "" {
		caseID = stableID("fixture_case", item.Provider, item.OperationKind, item.DispatchRequest.Symbol, item.DispatchRequest.Amount)
	}
	dispatch := item.DispatchRequest
	dispatch.Provider = firstNonEmptyString(item.Provider, dispatch.Provider)
	dispatch.OperationKind = firstNonEmptyString(item.OperationKind, dispatch.OperationKind)
	dispatch.EndpointMode = firstNonEmptyString(dispatch.EndpointMode, strings.ToLower(strings.TrimSpace(item.Environment)), strings.ToLower(strings.TrimSpace(run.DefaultEnvironment)))
	dispatch.SubmitNetwork = run.SubmitNetwork && !run.DryRun
	dispatch.DryRun = run.DryRun || dispatch.DryRun || !run.SubmitNetwork
	result, err := s.BuildLiveDirectDispatch(ctx, dispatch, client)
	findings := make([]PolicyFinding, 0, 8)
	if err != nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_dispatch_failed", Message: bounded(err.Error(), 240)})
		return ProviderFixtureCaptureCaseResult{CaseID: caseID, Provider: normalizeLiveDirectProvider(dispatch.Provider), OperationKind: normalizeLiveOperationKind(dispatch.OperationKind), Environment: dispatch.EndpointMode, Allowed: false, Findings: findings}, false
	}
	findings = append(findings, result.Findings...)
	requestData, _ := json.Marshal(result.PreparedRequest)
	responseData := []byte("{}")
	status := 0
	if result.Response != nil {
		responseData, _ = json.Marshal(result.Response)
		status = result.Response.StatusCode
	}
	fixtureStatus := "needs_review"
	if result.Submitted && result.Response != nil && status >= 200 && status <= 299 {
		fixtureStatus = "active"
	}
	fixtureSetID := firstNonEmptyString(item.FixtureSetID, run.DefaultFixtureSetID, stableID("fixture_set", dispatch.Provider, dispatch.OperationKind, dispatch.EndpointMode))
	fixtureResult, err := s.RecordProviderFixture(ProviderRecordedFixtureRequest{Provider: dispatch.Provider, OperationKind: dispatch.OperationKind, Environment: firstNonEmptyString(item.Environment, run.DefaultEnvironment, dispatch.EndpointMode), FixtureSetID: fixtureSetID, RequestPreview: string(requestData), ResponsePreview: string(responseData), Status: fixtureStatus, Persist: run.Persist && item.Persist})
	persisted := false
	fixtureID := ""
	if err != nil {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_record_failed", Message: bounded(err.Error(), 240)})
	} else {
		findings = append(findings, fixtureResult.Findings...)
		fixtureID = fixtureResult.Fixture.ID
		persisted = fixtureResult.Persisted
	}
	return ProviderFixtureCaptureCaseResult{CaseID: caseID, Provider: normalizeLiveDirectProvider(dispatch.Provider), OperationKind: normalizeLiveOperationKind(dispatch.OperationKind), Environment: firstNonEmptyString(item.Environment, run.DefaultEnvironment, dispatch.EndpointMode), Allowed: result.Allowed, Submitted: result.Submitted, FixtureID: fixtureID, DirectDispatchID: result.Record.ID, HTTPStatusCode: status, Findings: findings}, persisted
}

func normalizeProviderFixtureCaptureRunRequest(request ProviderFixtureCaptureRunRequest) ProviderFixtureCaptureRunRequest {
	request.DefaultEnvironment = bounded(strings.ToLower(strings.TrimSpace(request.DefaultEnvironment)), 40)
	request.DefaultFixtureSetID = bounded(strings.TrimSpace(request.DefaultFixtureSetID), 120)
	request.Actor = bounded(strings.TrimSpace(request.Actor), 80)
	request.Note = bounded(redactSensitiveText(request.Note, 500), 500)
	for index := range request.Cases {
		request.Cases[index].ID = bounded(strings.TrimSpace(request.Cases[index].ID), 120)
		request.Cases[index].Provider = normalizeLiveDirectProvider(firstNonEmptyString(request.Cases[index].Provider, request.Cases[index].DispatchRequest.Provider))
		request.Cases[index].OperationKind = normalizeLiveOperationKind(firstNonEmptyString(request.Cases[index].OperationKind, request.Cases[index].DispatchRequest.OperationKind))
		request.Cases[index].Environment = bounded(strings.ToLower(strings.TrimSpace(firstNonEmptyString(request.Cases[index].Environment, request.DefaultEnvironment))), 40)
		request.Cases[index].FixtureSetID = bounded(strings.TrimSpace(firstNonEmptyString(request.Cases[index].FixtureSetID, request.DefaultFixtureSetID)), 120)
	}
	return request
}

func validateProviderFixtureCaptureRunRequest(request ProviderFixtureCaptureRunRequest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	if len(request.Cases) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_cases_required", Message: "At least one fixture capture case is required."})
	}
	if len(request.Cases) > 20 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_too_many_cases", Message: "A single fixture capture run is capped at 20 cases."})
	}
	for _, item := range request.Cases {
		if item.Provider == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_provider_required", Message: "Each fixture capture case requires a provider."})
		}
		if item.OperationKind == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_capture_operation_required", Message: "Each fixture capture case requires an operation kind."})
		}
	}
	return findings
}

func buildProviderFixtureCaptureRunRecord(request ProviderFixtureCaptureRunRequest, caseResults []ProviderFixtureCaptureCaseResult, persistedFixtures int, findings []PolicyFinding, now time.Time) ProviderFixtureCaptureRunRecord {
	data, _ := json.Marshal(request)
	record := ProviderFixtureCaptureRunRecord{ID: stableID("fixture_run", string(data), now.Format(time.RFC3339Nano)), CreatedAt: now, Cases: len(request.Cases), PersistedFixtures: persistedFixtures, RequestDigestSHA256: digestStrings(string(data)), Actor: request.Actor, Note: request.Note, Findings: findings}
	for _, result := range caseResults {
		if result.Allowed {
			record.AllowedCases++
		}
		if result.Submitted {
			record.SubmittedCases++
		}
		if result.FixtureID != "" {
			record.FixtureCases++
		}
	}
	return record
}

func (s *Store) persistProviderFixtureCaptureRun(record ProviderFixtureCaptureRunRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.ProviderFixtureCaptureRuns = append([]ProviderFixtureCaptureRunRecord{record}, workspace.ProviderFixtureCaptureRuns...)
	if len(workspace.ProviderFixtureCaptureRuns) > s.maxActions {
		workspace.ProviderFixtureCaptureRuns = workspace.ProviderFixtureCaptureRuns[:s.maxActions]
	}
	workspace.UpdatedAt = now
	return s.saveLocked(workspace)
}

func normalizeWebhookVerifierBridgeRequest(request ProviderWebhookVerifierBridgeRequest) (ProviderWebhookVerifierBridgeRequest, ProviderWebhookVerifierBridgeProfile, []PolicyFinding) {
	request.Provider = normalizeProvider(request.Provider)
	request.Environment = bounded(strings.ToLower(strings.TrimSpace(request.Environment)), 40)
	request.EventType = bounded(strings.ToLower(strings.TrimSpace(request.EventType)), 160)
	request.PayloadPreview = bounded(redactSensitiveText(request.PayloadPreview, 5000), 5000)
	request.RawPayload = redactSensitiveText(request.RawPayload, 1<<20)
	headers := map[string]string{}
	for key, value := range request.Headers {
		headers[strings.ToLower(strings.TrimSpace(key))] = bounded(redactSensitiveText(value, 1000), 1000)
	}
	request.Headers = headers
	profile, found := webhookVerifierBridgeProfile(request.Provider)
	if !found && isExchangeProvider(request.Provider) {
		profile, _ = webhookVerifierBridgeProfile("exchange_default")
		found = true
	}
	findings := make([]PolicyFinding, 0, 8)
	if request.Provider == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_bridge_provider_required", Message: "Provider is required."})
	}
	if !found {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_bridge_profile_missing", Message: "No provider-specific webhook verifier bridge profile is registered."})
	}
	if request.RawPayload == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_bridge_payload_required", Message: "Raw payload is required for bridge verification."})
	}
	for _, header := range profile.RequiredHeaderNames {
		if request.Headers[strings.ToLower(header)] == "" {
			findings = append(findings, PolicyFinding{Severity: "warning", Code: "webhook_bridge_header_missing", Message: "Expected provider header " + header + " was not present."})
		}
	}
	if os.Getenv(profile.BridgeURLEnv) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_bridge_url_missing", Message: "Set " + profile.BridgeURLEnv + " before provider-specific verification can run."})
	}
	return request, profile, findings
}

func webhookVerifierBridgeProfile(provider string) (ProviderWebhookVerifierBridgeProfile, bool) {
	provider = normalizeProvider(provider)
	for _, profile := range ProviderWebhookVerifierBridgeProfiles() {
		if profile.Provider == provider {
			return profile, true
		}
	}
	return ProviderWebhookVerifierBridgeProfile{}, false
}

func isExchangeProvider(provider string) bool {
	switch normalizeLiveDirectProvider(provider) {
	case LiveDirectProviderBinance, LiveDirectProviderKraken, LiveDirectProviderKuCoin, LiveDirectProviderBybit, LiveDirectProviderBitget, LiveDirectProviderCryptoCom, LiveDirectProviderBitfinex, LiveDirectProviderHTX, LiveDirectProviderUpbit:
		return true
	default:
		return false
	}
}

func buildWebhookVerifierBridgeRequestPreview(request ProviderWebhookVerifierBridgeRequest, profile ProviderWebhookVerifierBridgeProfile) PreparedWebhookVerifierBridgeRequest {
	payload := map[string]any{"provider": request.Provider, "environment": request.Environment, "event_type": request.EventType, "headers": request.Headers, "payload_digest_sha256": digestStrings(request.RawPayload), "raw_payload": request.RawPayload, "payload_preview": firstNonEmptyString(request.PayloadPreview, request.RawPayload)}
	data, _ := json.Marshal(payload)
	endpoint := strings.TrimSpace(os.Getenv(profile.BridgeURLEnv))
	if endpoint == "" {
		endpoint = "env:" + profile.BridgeURLEnv
	}
	return PreparedWebhookVerifierBridgeRequest{Method: http.MethodPost, URL: endpoint, Headers: map[string]string{"Authorization": "Bearer env:" + profile.BridgeTokenEnv, "Content-Type": "application/json"}, BodyPreview: redactSensitiveText(string(data), 5000)}
}

// PreparedWebhookVerifierBridgeRequest stores a no-secret preview for a provider-specific verifier bridge request.
type PreparedWebhookVerifierBridgeRequest struct {
	// Method is the HTTP verb used by the bridge request.
	Method string `json:"method"`
	// URL is the bridge endpoint without any secret query parameters.
	URL string `json:"url"`
	// Headers stores redacted request headers.
	Headers map[string]string `json:"headers,omitempty"`
	// BodyPreview stores a bounded redacted bridge body preview.
	BodyPreview string `json:"body_preview"`
}

func submitWebhookVerifierBridge(ctx context.Context, client *http.Client, preview PreparedWebhookVerifierBridgeRequest, profile ProviderWebhookVerifierBridgeProfile) (LiveDirectHTTPResponse, error) {
	body := []byte(preview.BodyPreview)
	req, err := http.NewRequestWithContext(ctx, preview.Method, os.Getenv(profile.BridgeURLEnv), bytes.NewReader(body))
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token := strings.TrimSpace(os.Getenv(profile.BridgeTokenEnv)); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(req)
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	return LiveDirectHTTPResponse{StatusCode: response.StatusCode, HeaderPreview: redactHeaders(response.Header), BodyPreview: redactSensitiveText(string(data), 1200), BodyDigestSHA256: digestStrings(string(data))}, nil
}

func bridgeResponseVerified(body string) bool {
	var parsed struct {
		Verified bool   `json:"verified"`
		Status   string `json:"status"`
	}
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return false
	}
	return parsed.Verified || strings.EqualFold(parsed.Status, "verified") || strings.EqualFold(parsed.Status, "accepted")
}

func (s *Store) persistWebhookVerifierBridgeDispatch(record ProviderWebhookVerifierBridgeDispatchRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.ProviderWebhookVerifierBridgeDispatches = append([]ProviderWebhookVerifierBridgeDispatchRecord{record}, workspace.ProviderWebhookVerifierBridgeDispatches...)
	if len(workspace.ProviderWebhookVerifierBridgeDispatches) > s.maxActions {
		workspace.ProviderWebhookVerifierBridgeDispatches = workspace.ProviderWebhookVerifierBridgeDispatches[:s.maxActions]
	}
	workspace.UpdatedAt = now
	return s.saveLocked(workspace)
}

// ExportJurisdictionTaxAdapterProfilesCSV renders adapter metadata for deployment documentation and review.
func ExportJurisdictionTaxAdapterProfilesCSV(profiles []JurisdictionSpecificTaxAdapterProfile) (string, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"jurisdiction", "display_name", "export_formats", "required_inputs", "accounting_notes", "risk_notes"}); err != nil {
		return "", err
	}
	for _, profile := range profiles {
		if err := writer.Write([]string{profile.Jurisdiction, profile.DisplayName, strings.Join(profile.ExportFormats, ";"), strings.Join(profile.RequiredInputs, ";"), strings.Join(profile.AccountingNotes, ";"), strings.Join(profile.RiskNotes, ";")}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return builder.String(), writer.Error()
}

func boundedInt(value int, fallback int, min int, max int) int {
	if value == 0 {
		value = fallback
	}
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func parsePositiveInt(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
