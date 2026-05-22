package cryptoops

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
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
	// WebhookVerifierModeStripe verifies Stripe webhook signatures with the endpoint secret from deployment environment.
	WebhookVerifierModeStripe = "stripe_hmac_sha256"
	// WebhookVerifierModeSharedHMAC verifies provider callbacks that expose an HMAC-SHA256 signature over the raw payload.
	WebhookVerifierModeSharedHMAC = "shared_hmac_sha256"
	// WebhookVerifierModeBridge delegates provider-specific webhook verification to a deployment-owned sidecar.
	WebhookVerifierModeBridge = "verification_bridge"
	// WalletBridgeExecutionGateEnv enables real calls to the deployment-owned wallet bridge.
	WalletBridgeExecutionGateEnv = "MANAX_WALLET_BRIDGE_EXECUTION"
	// WalletBridgeExecutionGateValue is the exact value required before wallet bridge network calls are attempted.
	WalletBridgeExecutionGateValue = "enabled"
)

// ProviderWebhookVerificationRequest carries one provider webhook payload and non-secret verification metadata.
type ProviderWebhookVerificationRequest struct {
	// Provider identifies the payment processor, exchange, remittance provider, or wallet bridge that sent the webhook.
	Provider string `json:"provider"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// EventType stores the provider-native event type after redaction and normalization.
	EventType string `json:"event_type,omitempty"`
	// EventKind is webhook, settlement, refund, dispute, or reconciliation.
	EventKind string `json:"event_kind,omitempty"`
	// Headers contains redacted HTTP headers needed for verification; secret-bearing header values are not persisted.
	Headers map[string]string `json:"headers,omitempty"`
	// RawPayload stores the webhook body used only for digesting and signature verification.
	RawPayload string `json:"raw_payload"`
	// PayloadPreview optionally stores a bounded redacted payload excerpt for operator review.
	PayloadPreview string `json:"payload_preview,omitempty"`
	// SecretEnv names the environment variable containing the webhook secret for local HMAC verification.
	SecretEnv string `json:"secret_env,omitempty"`
	// BridgeURL is an optional deployment-owned verifier endpoint used for providers that require API or certificate validation.
	BridgeURL string `json:"bridge_url,omitempty"`
	// Persist controls whether accepted verification evidence and lifecycle event rows are written to the workspace.
	Persist bool `json:"persist"`
	// RelatedFinancialOperationID links the webhook to a local finance ledger row when known.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedDirectDispatchID links the webhook to a direct live dispatch record when known.
	RelatedDirectDispatchID string `json:"related_direct_dispatch_id,omitempty"`
	// ExternalReference stores the provider event id, order id, payout id, dispute id, or transaction id.
	ExternalReference string `json:"external_reference,omitempty"`
}

// ProviderWebhookVerificationRecord stores no-secret evidence for one webhook verification attempt.
type ProviderWebhookVerificationRecord struct {
	// ID is the stable local verification identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the verification was evaluated.
	CreatedAt time.Time `json:"created_at"`
	// Provider identifies the provider whose webhook was checked.
	Provider string `json:"provider"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// Mode is stripe_hmac_sha256, shared_hmac_sha256, or verification_bridge.
	Mode string `json:"mode"`
	// EventType stores the provider-native event type when supplied.
	EventType string `json:"event_type,omitempty"`
	// Verified reports whether the local or bridge verifier accepted the webhook.
	Verified bool `json:"verified"`
	// PayloadDigestSHA256 fingerprints the raw payload without persisting it.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// HeaderDigestSHA256 fingerprints the normalized redacted header map.
	HeaderDigestSHA256 string `json:"header_digest_sha256,omitempty"`
	// BridgeStatusCode stores the verifier sidecar HTTP status when bridge verification was used.
	BridgeStatusCode int `json:"bridge_status_code,omitempty"`
	// PayloadPreview stores a bounded redacted payload excerpt.
	PayloadPreview string `json:"payload_preview,omitempty"`
	// Findings lists verification blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderWebhookVerificationResult returns verification, persistence, and generated lifecycle event evidence.
type ProviderWebhookVerificationResult struct {
	// GeneratedAt is the UTC time when verification completed.
	GeneratedAt time.Time `json:"generated_at"`
	// Verified reports whether the webhook signature or bridge verification passed.
	Verified bool `json:"verified"`
	// Persisted reports whether the verification row and accepted lifecycle event were saved.
	Persisted bool `json:"persisted"`
	// Record stores no-secret verification evidence.
	Record ProviderWebhookVerificationRecord `json:"record"`
	// LifecycleEvent stores the generated webhook lifecycle event when verification passed.
	LifecycleEvent *ProviderLifecycleEventRecord `json:"lifecycle_event,omitempty"`
	// Findings lists verification blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// ProviderFixtureGapReport summarizes missing live or sandbox fixture coverage by provider and operation.
type ProviderFixtureGapReport struct {
	// GeneratedAt is the UTC time when fixture coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists one provider-operation coverage row per direct manifest operation.
	Rows []ProviderFixtureGapRow `json:"rows"`
	// Findings lists missing-coverage warnings for provider operations without active fixtures.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderFixtureGapRow describes fixture coverage for one direct provider operation.
type ProviderFixtureGapRow struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationKind is the live operation family implemented by the provider.
	OperationKind string `json:"operation_kind"`
	// ActiveFixtureSets counts active fixture sets already present in the workspace.
	ActiveFixtureSets int `json:"active_fixture_sets"`
	// HasSandboxOrTestnet reports whether the provider manifest exposes sandbox/testnet endpoint controls.
	HasSandboxOrTestnet bool `json:"has_sandbox_or_testnet"`
	// Ready reports whether at least one active fixture set covers this operation.
	Ready bool `json:"ready"`
}

// WalletBridgeDispatchRequest asks the deployment-owned wallet bridge to simulate, sign, or broadcast a transaction without exposing private keys.
type WalletBridgeDispatchRequest struct {
	// PolicyID selects a chain-specific wallet broadcast policy.
	PolicyID string `json:"policy_id"`
	// OperationKind is withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// Chain identifies the blockchain network.
	Chain string `json:"chain"`
	// WalletID links to a local no-secret wallet metadata row.
	WalletID string `json:"wallet_id,omitempty"`
	// ExternalSignerID identifies the bridge-side signer policy.
	ExternalSignerID string `json:"external_signer_id,omitempty"`
	// RecipientAddress is the public recipient address for transfers or withdrawals.
	RecipientAddress string `json:"recipient_address,omitempty"`
	// ContractAddress is the public contract address for smart-contract or staking calls.
	ContractAddress string `json:"contract_address,omitempty"`
	// Method stores the contract method, staking method, or withdrawal method.
	Method string `json:"method,omitempty"`
	// Amount is the positive human-readable amount.
	Amount string `json:"amount,omitempty"`
	// Asset is the native asset or token symbol.
	Asset string `json:"asset,omitempty"`
	// CalldataPreview stores bounded no-secret calldata or bridge payload preview.
	CalldataPreview string `json:"calldata_preview,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the instruction that caused the bridge call.
	UserCommand string `json:"user_command,omitempty"`
	// GrantedScopes lists explicit scopes accepted by the operator.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records acceptance of custody, fee, gas, nonce, and signer responsibilities.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run bridge submission.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun builds a policy and request preview without bridge submission.
	DryRun bool `json:"dry_run"`
	// SubmitNetwork requests the bridge call when all gates and environment switches pass.
	SubmitNetwork bool `json:"submit_network"`
}

// WalletBridgeDispatchRecord stores no-secret evidence for one wallet bridge operation.
type WalletBridgeDispatchRecord struct {
	// ID is the stable local wallet bridge dispatch identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this dispatch was evaluated.
	CreatedAt time.Time `json:"created_at"`
	// PolicyID is the wallet broadcast policy used for evaluation.
	PolicyID string `json:"policy_id"`
	// OperationKind is withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// Chain identifies the blockchain network.
	Chain string `json:"chain"`
	// DryRun reports whether no bridge call was attempted.
	DryRun bool `json:"dry_run"`
	// Submitted reports whether the external bridge call was attempted.
	Submitted bool `json:"submitted"`
	// RequestDigestSHA256 fingerprints the redacted bridge request preview.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// ResponseDigestSHA256 fingerprints the redacted bridge response body when available.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// HTTPStatusCode stores the bridge HTTP status code when submitted.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// UserCommandDigestSHA256 fingerprints the redacted user command.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// Findings lists policy, submission, and bridge observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// WalletBridgeDispatchResult describes the wallet bridge policy decision and optional response evidence.
type WalletBridgeDispatchResult struct {
	// GeneratedAt is the UTC time when the request was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy permitted the bridge operation.
	Allowed bool `json:"allowed"`
	// Submitted reports whether an external bridge call was attempted.
	Submitted bool `json:"submitted"`
	// RequestPreview stores the redacted bridge request body.
	RequestPreview string `json:"request_preview"`
	// ResponsePreview stores a bounded redacted bridge response when submitted.
	ResponsePreview string `json:"response_preview,omitempty"`
	// Record stores durable no-secret dispatch evidence.
	Record WalletBridgeDispatchRecord `json:"record"`
	// Findings lists policy, submission, and bridge observations.
	Findings []PolicyFinding `json:"findings"`
}

// TaxExportProfile describes a jurisdiction-oriented export profile without claiming legal sufficiency.
type TaxExportProfile struct {
	// Jurisdiction is the normalized tax profile key.
	Jurisdiction string `json:"jurisdiction"`
	// DisplayName is a human-readable jurisdiction label.
	DisplayName string `json:"display_name"`
	// Columns lists deterministic export columns for the profile.
	Columns []string `json:"columns"`
	// AccountingMethods lists cost-basis methods that can be selected for this profile.
	AccountingMethods []string `json:"accounting_methods"`
	// Warnings lists profile limitations that must be reviewed by a qualified preparer.
	Warnings []string `json:"warnings,omitempty"`
}

// VerifyProviderWebhook verifies a provider callback with local HMAC logic or a deployment-owned verifier bridge.
func (s *Store) VerifyProviderWebhook(ctx context.Context, request ProviderWebhookVerificationRequest, client *http.Client) (ProviderWebhookVerificationResult, error) {
	if s == nil {
		return ProviderWebhookVerificationResult{}, errors.New("crypto workspace store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	normalized, mode, findings := normalizeWebhookVerificationRequest(request)
	verified := false
	bridgeStatus := 0
	if !hasBlocker(findings) {
		switch mode {
		case WebhookVerifierModeStripe:
			verified = verifyStripeWebhook(normalized.Headers, normalized.RawPayload, os.Getenv(normalized.SecretEnv))
			if !verified {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "stripe_webhook_signature_invalid", Message: "Stripe webhook signature did not match the configured endpoint secret."})
			}
		case WebhookVerifierModeSharedHMAC:
			verified = verifySharedHMACWebhook(normalized.Headers, normalized.RawPayload, os.Getenv(normalized.SecretEnv))
			if !verified {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "shared_hmac_webhook_signature_invalid", Message: "Webhook HMAC signature did not match the configured secret."})
			}
		case WebhookVerifierModeBridge:
			var err error
			verified, bridgeStatus, err = verifyWebhookWithBridge(ctx, client, normalized)
			if err != nil {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verification_bridge_failed", Message: bounded(err.Error(), 240)})
			}
			if !verified {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verification_bridge_rejected", Message: "Deployment-owned webhook verifier did not return a successful verification result."})
			}
		}
	}
	record := ProviderWebhookVerificationRecord{ID: stableID("webhook_verify", normalized.Provider, normalized.EventType, normalized.RawPayload), CreatedAt: now, Provider: normalized.Provider, Environment: bounded(strings.ToLower(strings.TrimSpace(normalized.Environment)), 40), Mode: mode, EventType: bounded(strings.ToLower(strings.TrimSpace(normalized.EventType)), 160), Verified: verified, PayloadDigestSHA256: digestStrings(normalized.RawPayload), HeaderDigestSHA256: jsonCompactDigest(normalized.Headers), BridgeStatusCode: bridgeStatus, PayloadPreview: bounded(redactSensitiveText(firstNonEmpty(normalized.PayloadPreview, normalized.RawPayload), 5000), 5000), Findings: findings}
	var event *ProviderLifecycleEventRecord
	persisted := false
	if verified && normalized.Persist {
		lifecycle, lifecycleFindings := buildProviderLifecycleEvent(ProviderLifecycleEventRequest{Provider: normalized.Provider, EventKind: firstNonEmpty(normalized.EventKind, ProviderLifecycleEventWebhook), EventType: normalized.EventType, Environment: normalized.Environment, ExternalReference: normalized.ExternalReference, RelatedFinancialOperationID: normalized.RelatedFinancialOperationID, RelatedDirectDispatchID: normalized.RelatedDirectDispatchID, Status: "accepted", SignatureVerified: true, PayloadPreview: record.PayloadPreview, EventTime: now, Persist: true}, now)
		findings = append(findings, lifecycleFindings...)
		record.Findings = findings
		if !hasBlocker(lifecycleFindings) {
			s.mu.Lock()
			workspace, err := s.loadLocked()
			if err != nil {
				s.mu.Unlock()
				return ProviderWebhookVerificationResult{}, err
			}
			workspace.ensure()
			workspace.ProviderWebhookVerifications = append([]ProviderWebhookVerificationRecord{record}, workspace.ProviderWebhookVerifications...)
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
				return ProviderWebhookVerificationResult{}, err
			}
			event = &lifecycle
			persisted = true
		}
	}
	return ProviderWebhookVerificationResult{GeneratedAt: now, Verified: verified, Persisted: persisted, Record: record, LifecycleEvent: event, Findings: findings}, nil
}

// BuildProviderFixtureGapReport reports live direct provider operations that still lack active redacted fixtures.
func BuildProviderFixtureGapReport(workspace Workspace, now time.Time) ProviderFixtureGapReport {
	workspace.ensure()
	fixtures := workspace.ProviderRecordedFixtures
	rows := make([]ProviderFixtureGapRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		sandbox := manifestHasSandbox(manifest)
		for _, operation := range manifest.OperationKinds {
			count := fixtureCount(fixtures, manifest.Provider, operation)
			row := ProviderFixtureGapRow{Provider: manifest.Provider, OperationKind: operation, ActiveFixtureSets: count, HasSandboxOrTestnet: sandbox, Ready: count > 0}
			if !row.Ready {
				findings = append(findings, PolicyFinding{Severity: "warning", Code: "fixture_gap_" + manifest.Provider + "_" + operation, Message: "No active redacted fixture set covers provider " + manifest.Provider + " operation " + operation + "."})
			}
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i int, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].OperationKind < rows[j].OperationKind
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderFixtureGapReport{GeneratedAt: now, Rows: rows, Findings: findings}
}

// BuildProviderFixtureGapReport reports fixture coverage from the current workspace snapshot.
func (s *Store) BuildProviderFixtureGapReport() (ProviderFixtureGapReport, error) {
	if s == nil {
		return ProviderFixtureGapReport{}, errors.New("crypto workspace store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return ProviderFixtureGapReport{}, err
	}
	return BuildProviderFixtureGapReport(workspace, time.Now().UTC()), nil
}

// DispatchWalletBridge validates policy gates and optionally calls the deployment-owned wallet bridge.
func (s *Store) DispatchWalletBridge(ctx context.Context, request WalletBridgeDispatchRequest, client *http.Client) (WalletBridgeDispatchResult, error) {
	if s == nil {
		return WalletBridgeDispatchResult{}, errors.New("crypto workspace store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	normalized := normalizeWalletBridgeDispatchRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return WalletBridgeDispatchResult{}, err
	}
	policy, found := findWalletBridgePolicy(workspace.WalletBroadcastPolicies, normalized.PolicyID, normalized.Chain)
	findings := validateWalletBridgeDispatch(normalized, policy, found)
	preview := buildWalletBridgeRequestPreview(normalized, policy)
	allowed := !hasBlocker(findings)
	submitted := false
	status := 0
	responsePreview := ""
	if allowed && normalized.SubmitNetwork && !normalized.DryRun {
		if os.Getenv(WalletBridgeExecutionGateEnv) != WalletBridgeExecutionGateValue {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_execution_gate_disabled", Message: "Set MANAX_WALLET_BRIDGE_EXECUTION=enabled before wallet bridge network submission."})
			allowed = false
		} else {
			if client == nil {
				client = &http.Client{Timeout: 30 * time.Second}
			}
			response, err := submitWalletBridge(ctx, client, preview)
			if err != nil {
				findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_submit_failed", Message: bounded(err.Error(), 240)})
				allowed = false
			} else {
				submitted = true
				status = response.StatusCode
				responsePreview = response.BodyPreview
				if response.StatusCode < 200 || response.StatusCode > 299 {
					findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_rejected", Message: "Wallet bridge returned non-success status " + strconv.Itoa(response.StatusCode) + "."})
					allowed = false
				}
			}
		}
	}
	record := WalletBridgeDispatchRecord{ID: stableID("wallet_bridge", normalized.PolicyID, normalized.OperationKind, normalized.Chain, normalized.UserCommand), CreatedAt: now, PolicyID: normalized.PolicyID, OperationKind: normalized.OperationKind, Chain: normalized.Chain, DryRun: normalized.DryRun, Submitted: submitted, RequestDigestSHA256: digestStrings(preview.BodyPreview), ResponseDigestSHA256: digestStrings(responsePreview), HTTPStatusCode: status, UserCommandDigestSHA256: digestStrings(normalized.UserCommand), Findings: findings}
	s.mu.Lock()
	workspace, err = s.loadLocked()
	if err != nil {
		s.mu.Unlock()
		return WalletBridgeDispatchResult{}, err
	}
	workspace.ensure()
	workspace.WalletBridgeDispatches = append([]WalletBridgeDispatchRecord{record}, workspace.WalletBridgeDispatches...)
	if len(workspace.WalletBridgeDispatches) > s.maxActions {
		workspace.WalletBridgeDispatches = workspace.WalletBridgeDispatches[:s.maxActions]
	}
	workspace.UpdatedAt = now
	err = s.saveLocked(workspace)
	s.mu.Unlock()
	if err != nil {
		return WalletBridgeDispatchResult{}, err
	}
	return WalletBridgeDispatchResult{GeneratedAt: now, Allowed: allowed, Submitted: submitted, RequestPreview: preview.BodyPreview, ResponsePreview: responsePreview, Record: record, Findings: findings}, nil
}

// TaxExportProfiles returns deterministic export-profile metadata for common accounting jurisdictions.
func TaxExportProfiles() []TaxExportProfile {
	profiles := []TaxExportProfile{
		{Jurisdiction: "generic", DisplayName: "Generic audit export", Columns: []string{"timestamp", "provider", "account_id", "asset", "quantity", "cost_basis", "proceeds", "realized_pnl", "source"}, AccountingMethods: []string{"fifo", "lifo", "average_cost"}, Warnings: []string{"This profile is evidence-oriented and is not a jurisdiction-specific filing form."}},
		{Jurisdiction: "us", DisplayName: "United States evidence profile", Columns: []string{"timestamp", "provider", "account_id", "asset", "quantity", "cost_basis_usd", "proceeds_usd", "realized_gain_loss_usd", "holding_period_hint", "source"}, AccountingMethods: []string{"fifo", "specific_id", "average_cost_review"}, Warnings: []string{"Specific identification requires exchange-side lot evidence and professional review."}},
		{Jurisdiction: "uk", DisplayName: "United Kingdom evidence profile", Columns: []string{"timestamp", "provider", "account_id", "asset", "quantity", "pooled_cost_hint", "proceeds_gbp", "gain_loss_gbp", "same_day_or_bed_breakfast_hint", "source"}, AccountingMethods: []string{"pooling_review", "same_day_review", "thirty_day_review"}, Warnings: []string{"Pooling and thirty-day matching are marked as review hints, not final tax computation."}},
		{Jurisdiction: "eu", DisplayName: "European Union evidence profile", Columns: []string{"timestamp", "member_state", "provider", "account_id", "asset", "quantity", "cost_basis", "proceeds", "realized_pnl", "source"}, AccountingMethods: []string{"fifo", "average_cost_review", "member_state_specific"}, Warnings: []string{"Member-state rules differ; this profile preserves normalized evidence for downstream country-specific processors."}},
	}
	return profiles
}

// ExportTaxLotProfileCSV exports a profile-aware CSV using the existing normalized tax lot evidence report.
func ExportTaxLotProfileCSV(report TaxLotExportReport, profile TaxExportProfile) (string, error) {
	builder := &strings.Builder{}
	writer := csv.NewWriter(builder)
	if err := writer.Write(profile.Columns); err != nil {
		return "", err
	}
	for _, row := range report.OpeningBalances {
		if err := writer.Write(taxProfileOpeningBalanceValues(row, profile)); err != nil {
			return "", err
		}
	}
	for _, row := range report.CostBasisRows {
		if err := writer.Write(taxProfilePnLValues(row, profile)); err != nil {
			return "", err
		}
	}
	for _, row := range report.CashFlows {
		if err := writer.Write(taxProfileCashFlowValues(row, profile)); err != nil {
			return "", err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return "", err
	}
	return builder.String(), nil
}

func normalizeWebhookVerificationRequest(request ProviderWebhookVerificationRequest) (ProviderWebhookVerificationRequest, string, []PolicyFinding) {
	request.Provider = normalizeProvider(request.Provider)
	request.Environment = bounded(strings.ToLower(strings.TrimSpace(request.Environment)), 40)
	request.EventType = bounded(strings.ToLower(strings.TrimSpace(request.EventType)), 160)
	request.EventKind = normalizeProviderLifecycleEventKind(firstNonEmpty(request.EventKind, ProviderLifecycleEventWebhook))
	request.PayloadPreview = bounded(redactSensitiveText(request.PayloadPreview, 5000), 5000)
	request.RawPayload = redactSensitiveText(request.RawPayload, 1<<20)
	request.SecretEnv = strings.TrimSpace(request.SecretEnv)
	request.BridgeURL = strings.TrimSpace(request.BridgeURL)
	request.ExternalReference = bounded(request.ExternalReference, 240)
	request.RelatedFinancialOperationID = bounded(request.RelatedFinancialOperationID, 160)
	request.RelatedDirectDispatchID = bounded(request.RelatedDirectDispatchID, 160)
	headers := make(map[string]string, len(request.Headers))
	for key, value := range request.Headers {
		headers[strings.ToLower(strings.TrimSpace(key))] = bounded(redactSensitiveText(value, 1000), 1000)
	}
	request.Headers = headers
	findings := make([]PolicyFinding, 0, 8)
	if request.Provider == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_provider_required", Message: "Provider is required."})
	}
	if request.RawPayload == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_payload_required", Message: "Raw webhook payload is required for digesting and signature verification."})
	}
	if request.EventKind == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_event_kind_invalid", Message: "Event kind must be webhook, settlement, refund, dispute, or reconciliation."})
	}
	mode := WebhookVerifierModeBridge
	if request.Provider == "stripe" {
		mode = WebhookVerifierModeStripe
		if request.SecretEnv == "" {
			request.SecretEnv = "MANAX_STRIPE_WEBHOOK_SECRET"
		}
		if request.Headers["stripe-signature"] == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "stripe_signature_header_required", Message: "Stripe-Signature header is required for Stripe webhook verification."})
		}
	} else if request.SecretEnv != "" {
		mode = WebhookVerifierModeSharedHMAC
	} else if request.BridgeURL == "" {
		request.BridgeURL = os.Getenv("MANAX_WEBHOOK_VERIFIER_BRIDGE_URL")
		if request.BridgeURL == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verifier_bridge_required", Message: "Provider requires a deployment-owned verifier bridge or explicit HMAC secret env reference."})
		}
	}
	if request.SecretEnv != "" && !envNamePattern(request.SecretEnv) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_secret_env_invalid", Message: "Webhook secret env name must be an environment variable handle, not a secret value."})
	}
	if containsRawSecret(request.PayloadPreview) || containsRawSecret(request.RawPayload) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_payload_raw_secret_rejected", Message: "Webhook payloads must not include private keys, seed phrases, API secrets, or raw bearer tokens."})
	}
	return request, mode, findings
}

func verifyStripeWebhook(headers map[string]string, payload string, secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false
	}
	timestamp, signatures := parseStripeSignature(headers["stripe-signature"])
	if timestamp == "" || len(signatures) == 0 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "." + payload))
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(expected), []byte(strings.ToLower(signature))) {
			return true
		}
	}
	return false
}

func parseStripeSignature(header string) (string, []string) {
	parts := strings.Split(header, ",")
	signatures := make([]string, 0, 2)
	timestamp := ""
	for _, part := range parts {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "t":
			timestamp = strings.TrimSpace(value)
		case "v1":
			signatures = append(signatures, strings.TrimSpace(value))
		}
	}
	return timestamp, signatures
}

func verifySharedHMACWebhook(headers map[string]string, payload string, secret string) bool {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return false
	}
	signature := firstNonEmpty(headers["x-manax-signature"], headers["x-signature"], headers["x-webhook-signature"], headers["x-hub-signature-256"])
	signature = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(signature)), "sha256=")
	if signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(payload))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}

func verifyWebhookWithBridge(ctx context.Context, client *http.Client, request ProviderWebhookVerificationRequest) (bool, int, error) {
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	payload, _ := json.Marshal(map[string]any{"provider": request.Provider, "environment": request.Environment, "event_type": request.EventType, "headers": request.Headers, "payload_digest_sha256": digestStrings(request.RawPayload), "payload_preview": bounded(redactSensitiveText(request.RawPayload, 5000), 5000)})
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, request.BridgeURL, strings.NewReader(string(payload)))
	if err != nil {
		return false, 0, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("MANAX_WEBHOOK_VERIFIER_BRIDGE_TOKEN"); token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return false, 0, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	var decoded struct {
		Verified bool `json:"verified"`
	}
	_ = json.Unmarshal(body, &decoded)
	return response.StatusCode >= 200 && response.StatusCode < 300 && decoded.Verified, response.StatusCode, nil
}

func manifestHasSandbox(manifest LiveDirectProviderManifest) bool {
	for _, env := range manifest.OptionalEnv {
		name := strings.ToLower(env.Name)
		if strings.Contains(name, "sandbox") || strings.Contains(name, "testnet") || strings.Contains(name, "base_url") {
			return true
		}
	}
	for _, note := range manifest.SafetyNotes {
		text := strings.ToLower(note)
		if strings.Contains(text, "sandbox") || strings.Contains(text, "testnet") {
			return true
		}
	}
	return false
}

func fixtureCount(fixtures []ProviderRecordedFixtureRecord, provider string, operation string) int {
	sets := map[string]struct{}{}
	for _, fixture := range fixtures {
		if fixture.Provider == provider && fixture.OperationKind == operation && fixture.Status == "active" {
			sets[fixture.FixtureSetID] = struct{}{}
		}
	}
	return len(sets)
}

func normalizeWalletBridgeDispatchRequest(request WalletBridgeDispatchRequest) WalletBridgeDispatchRequest {
	request.PolicyID = bounded(request.PolicyID, 160)
	request.OperationKind = normalizeLiveOperationKind(request.OperationKind)
	request.Chain = strings.ToLower(strings.TrimSpace(request.Chain))
	request.WalletID = bounded(request.WalletID, 160)
	request.ExternalSignerID = bounded(request.ExternalSignerID, 160)
	request.RecipientAddress = bounded(request.RecipientAddress, 240)
	request.ContractAddress = bounded(request.ContractAddress, 240)
	request.Method = bounded(strings.ToLower(strings.TrimSpace(request.Method)), 120)
	request.Amount = bounded(request.Amount, 80)
	request.Asset = normalizeAsset(request.Asset)
	request.CalldataPreview = bounded(redactSensitiveText(request.CalldataPreview, 4000), 4000)
	request.UserCommand = bounded(redactSensitiveText(request.UserCommand, 500), 500)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	return request
}

func findWalletBridgePolicy(policies []WalletBroadcastPolicyRecord, id string, chain string) (WalletBroadcastPolicyRecord, bool) {
	for _, policy := range policies {
		if policy.Status != "active" {
			continue
		}
		if id != "" && policy.ID == id {
			return policy, true
		}
		if chain != "" && policy.Chain == chain {
			return policy, true
		}
	}
	return WalletBroadcastPolicyRecord{}, false
}

func validateWalletBridgeDispatch(request WalletBridgeDispatchRequest, policy WalletBroadcastPolicyRecord, policyFound bool) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 10)
	if request.OperationKind != LiveOperationWithdrawal && request.OperationKind != LiveOperationStakingTransaction && request.OperationKind != LiveOperationSmartContractCall {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_operation_invalid", Message: "Wallet bridge operation must be withdrawal, staking_transaction, or smart_contract_call."})
	}
	if request.Chain == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_chain_required", Message: "Chain is required."})
	}
	if !policyFound {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_policy_missing", Message: "An active wallet broadcast policy is required for this chain or policy id."})
	} else {
		if policy.SimulationMode != WalletSimulationRequired {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_simulation_not_required", Message: "Wallet bridge policy must require external transaction simulation."})
		}
		if policy.BroadcastMode != WalletBroadcastExternalBridge {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_broadcast_not_external", Message: "Wallet bridge policy must use external_bridge broadcast mode for live handoff."})
		}
		if !contains(policy.AllowedOperations, request.OperationKind) {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_operation_not_allowed", Message: "Selected wallet policy does not allow this operation kind."})
		}
		if request.OperationKind == LiveOperationSmartContractCall && !policy.AllowContractCalls {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_contract_calls_disabled", Message: "Selected wallet policy does not allow smart-contract calls."})
		}
	}
	requiredScope := "wallet." + request.OperationKind
	if !contains(request.GrantedScopes, requiredScope) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_scope_missing", Message: "Granted scopes must include " + requiredScope + "."})
	}
	if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_confirmation_required", Message: "Wallet bridge dispatch requires terms, confirmation, and APPLY phrase."})
	}
	if containsRawSecret(request.CalldataPreview) || containsRawSecret(request.UserCommand) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_bridge_raw_secret_rejected", Message: "Wallet bridge requests must not contain seed phrases, private keys, or provider secrets."})
	}
	return findings
}

func buildWalletBridgeRequestPreview(request WalletBridgeDispatchRequest, policy WalletBroadcastPolicyRecord) LiveDirectHTTPRequest {
	body := map[string]any{"policy_id": request.PolicyID, "operation_kind": request.OperationKind, "chain": request.Chain, "wallet_id": request.WalletID, "external_signer_id": firstNonEmpty(request.ExternalSignerID, policy.ExternalSignerID), "recipient_address": request.RecipientAddress, "contract_address": request.ContractAddress, "method": request.Method, "amount": request.Amount, "asset": request.Asset, "calldata_preview": request.CalldataPreview, "simulation_mode": policy.SimulationMode, "gas_policy_id": policy.GasPolicyID, "nonce_policy_id": policy.NoncePolicyID}
	data, _ := json.Marshal(body)
	return LiveDirectHTTPRequest{Method: http.MethodPost, URL: bounded(os.Getenv("MANAX_WALLETCONNECT_BRIDGE_URL"), 300), Headers: map[string]string{"Authorization": "Bearer ***", "Content-Type": "application/json"}, BodyPreview: string(data), BodyDigestSHA256: digestStrings(string(data))}
}

func submitWalletBridge(ctx context.Context, client *http.Client, preview LiveDirectHTTPRequest) (LiveDirectHTTPResponse, error) {
	if preview.URL == "" {
		return LiveDirectHTTPResponse{}, errors.New("MANAX_WALLETCONNECT_BRIDGE_URL is required")
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, preview.URL, strings.NewReader(preview.BodyPreview))
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("MANAX_WALLETCONNECT_BRIDGE_TOKEN"); token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return LiveDirectHTTPResponse{}, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return LiveDirectHTTPResponse{StatusCode: response.StatusCode, HeaderPreview: redactHeaders(response.Header), BodyPreview: bounded(redactSensitiveText(string(body), 4000), 4000), BodyDigestSHA256: digestStrings(string(body))}, nil
}

func taxProfileOpeningBalanceValues(row OpeningBalanceRecord, profile TaxExportProfile) []string {
	values := make([]string, 0, len(profile.Columns))
	for _, column := range profile.Columns {
		switch column {
		case "timestamp":
			values = append(values, row.AsOf.Format(time.RFC3339))
		case "provider":
			values = append(values, row.Provider)
		case "account_id":
			values = append(values, row.AccountID)
		case "asset":
			values = append(values, row.Asset)
		case "quantity":
			values = append(values, row.Quantity)
		case "cost_basis", "cost_basis_usd":
			values = append(values, row.CostBasis)
		case "proceeds", "proceeds_usd", "proceeds_gbp", "realized_pnl", "realized_gain_loss_usd", "gain_loss_gbp":
			values = append(values, "")
		case "source":
			values = append(values, "opening_balance")
		case "holding_period_hint", "same_day_or_bed_breakfast_hint", "pooled_cost_hint":
			values = append(values, "review_required")
		case "member_state":
			values = append(values, profile.Jurisdiction)
		default:
			values = append(values, "")
		}
	}
	return values
}

func taxProfilePnLValues(row ProviderPnLAttributionRecord, profile TaxExportProfile) []string {
	values := make([]string, 0, len(profile.Columns))
	for _, column := range profile.Columns {
		switch column {
		case "timestamp":
			values = append(values, row.TradeTime.Format(time.RFC3339))
		case "provider":
			values = append(values, row.Provider)
		case "account_id":
			values = append(values, row.ExchangeAccountID)
		case "asset":
			values = append(values, row.BaseAsset)
		case "quantity":
			values = append(values, row.FilledAmount)
		case "cost_basis", "cost_basis_usd":
			values = append(values, row.Notional)
		case "proceeds", "proceeds_usd", "proceeds_gbp":
			values = append(values, row.QuoteCashDelta)
		case "realized_pnl", "realized_gain_loss_usd", "gain_loss_gbp":
			values = append(values, row.QuoteCashDelta)
		case "source":
			values = append(values, "provider_pnl_attribution")
		case "holding_period_hint", "same_day_or_bed_breakfast_hint", "pooled_cost_hint":
			values = append(values, "review_required")
		case "member_state":
			values = append(values, profile.Jurisdiction)
		default:
			values = append(values, "")
		}
	}
	return values
}

func taxProfileCashFlowValues(row PortfolioCashFlowRecord, profile TaxExportProfile) []string {
	values := make([]string, 0, len(profile.Columns))
	for _, column := range profile.Columns {
		switch column {
		case "timestamp":
			values = append(values, row.FlowTime.Format(time.RFC3339))
		case "provider":
			values = append(values, row.Provider)
		case "account_id":
			values = append(values, row.ExchangeAccountID)
		case "asset":
			values = append(values, row.Asset)
		case "quantity", "proceeds", "proceeds_usd", "proceeds_gbp":
			values = append(values, row.Amount)
		case "cost_basis", "cost_basis_usd", "realized_pnl", "realized_gain_loss_usd", "gain_loss_gbp":
			values = append(values, "")
		case "source":
			values = append(values, row.FlowType)
		case "holding_period_hint", "same_day_or_bed_breakfast_hint", "pooled_cost_hint":
			values = append(values, "review_required")
		case "member_state":
			values = append(values, profile.Jurisdiction)
		default:
			values = append(values, "")
		}
	}
	return values
}

func envNamePattern(value string) bool {
	if value == "" {
		return false
	}
	for index, r := range value {
		if index == 0 && !((r >= 'A' && r <= 'Z') || r == '_') {
			return false
		}
		if !((r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}
