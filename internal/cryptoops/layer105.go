package cryptoops

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// ProviderLifecycleEventWebhook records a provider callback after local verification and redaction.
	ProviderLifecycleEventWebhook = "webhook"
	// ProviderLifecycleEventSettlement records payout, remittance, card, exchange, or crypto settlement evidence.
	ProviderLifecycleEventSettlement = "settlement"
	// ProviderLifecycleEventRefund records a user-initiated or provider-initiated refund event.
	ProviderLifecycleEventRefund = "refund"
	// ProviderLifecycleEventDispute records chargeback, dispute, claim, or provider case evidence.
	ProviderLifecycleEventDispute = "dispute"
	// ProviderLifecycleEventReconciliation records an internal reconciliation observation that links provider state back to a local operation.
	ProviderLifecycleEventReconciliation = "reconciliation"
)

const (
	// WalletSimulationRequired requires a successful external transaction simulation before signing or broadcast.
	WalletSimulationRequired = "required"
	// WalletBroadcastDisabled blocks direct broadcast while still allowing simulation and signature request previews.
	WalletBroadcastDisabled = "disabled"
	// WalletBroadcastExternalBridge allows broadcast only through a deployment-owned bridge after simulation and policy gates pass.
	WalletBroadcastExternalBridge = "external_bridge"
)

// ProviderRecordedFixtureRecord stores one redacted provider request/response sample used to detect schema drift before live execution.
type ProviderRecordedFixtureRecord struct {
	// ID is the stable local fixture identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this fixture was recorded.
	CreatedAt time.Time `json:"created_at"`
	// Provider identifies the payment processor, exchange, wallet bridge, or Telegram/e-mail gateway provider.
	Provider string `json:"provider"`
	// OperationKind identifies the operation family represented by this fixture.
	OperationKind string `json:"operation_kind"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// FixtureSetID groups compatible request and response examples into one provider contract set.
	FixtureSetID string `json:"fixture_set_id"`
	// RequestSchemaDigestSHA256 fingerprints the redacted request schema or sample body.
	RequestSchemaDigestSHA256 string `json:"request_schema_digest_sha256,omitempty"`
	// ResponseSchemaDigestSHA256 fingerprints the redacted response schema or sample body.
	ResponseSchemaDigestSHA256 string `json:"response_schema_digest_sha256,omitempty"`
	// RequestPreview stores a bounded redacted request sample for operator review.
	RequestPreview string `json:"request_preview,omitempty"`
	// ResponsePreview stores a bounded redacted response sample for operator review.
	ResponsePreview string `json:"response_preview,omitempty"`
	// Status is active, needs_review, rejected, or archived.
	Status string `json:"status"`
	// Findings lists local fixture completeness and safety observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderRecordedFixtureRequest imports one redacted provider request/response sample.
type ProviderRecordedFixtureRequest struct {
	// Provider identifies the payment processor, exchange, wallet bridge, or Telegram/e-mail gateway provider.
	Provider string `json:"provider"`
	// OperationKind identifies the operation family represented by this fixture.
	OperationKind string `json:"operation_kind"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// FixtureSetID groups compatible request and response examples into one provider contract set.
	FixtureSetID string `json:"fixture_set_id,omitempty"`
	// RequestPreview stores a bounded redacted request sample for operator review.
	RequestPreview string `json:"request_preview,omitempty"`
	// ResponsePreview stores a bounded redacted response sample for operator review.
	ResponsePreview string `json:"response_preview,omitempty"`
	// Status is active, needs_review, rejected, or archived.
	Status string `json:"status,omitempty"`
	// Persist controls whether the accepted fixture is written to the workspace.
	Persist bool `json:"persist"`
}

// ProviderRecordedFixtureResult returns fixture validation and persistence state.
type ProviderRecordedFixtureResult struct {
	// GeneratedAt is the UTC time when the import was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local validation accepted the fixture.
	Allowed bool `json:"allowed"`
	// Persisted reports whether the fixture was appended to the workspace.
	Persisted bool `json:"persisted"`
	// Fixture stores the normalized redacted fixture record.
	Fixture ProviderRecordedFixtureRecord `json:"fixture"`
	// Findings lists validation blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// ProviderLifecycleEventRecord stores one no-secret webhook, settlement, refund, dispute, or reconciliation event.
type ProviderLifecycleEventRecord struct {
	// ID is the stable local lifecycle event identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this event was accepted locally.
	CreatedAt time.Time `json:"created_at"`
	// EventTime is the provider-reported event timestamp when available.
	EventTime time.Time `json:"event_time,omitempty"`
	// Provider identifies the payment processor, exchange, remittance provider, or wallet bridge.
	Provider string `json:"provider"`
	// EventKind is webhook, settlement, refund, dispute, or reconciliation.
	EventKind string `json:"event_kind"`
	// EventType stores the provider-native event type after redaction and normalization.
	EventType string `json:"event_type,omitempty"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// ExternalReference stores the provider event id, order id, payout id, dispute id, or transaction id.
	ExternalReference string `json:"external_reference,omitempty"`
	// RelatedFinancialOperationID links this event to the local finance ledger when known.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedDirectDispatchID links this event to a direct live dispatch record when known.
	RelatedDirectDispatchID string `json:"related_direct_dispatch_id,omitempty"`
	// RelatedActionID links this event to a crypto action record when known.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// Amount is the provider-reported amount when the event carries money movement.
	Amount string `json:"amount,omitempty"`
	// Currency is the fiat or crypto asset associated with Amount.
	Currency string `json:"currency,omitempty"`
	// Status is accepted, needs_review, reconciled, rejected, or failed.
	Status string `json:"status"`
	// SignatureVerified records whether a deployment-owned verifier or local signature check accepted the callback.
	SignatureVerified bool `json:"signature_verified"`
	// PayloadDigestSHA256 fingerprints the redacted payload preview.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
	// PayloadPreview stores a bounded redacted event payload excerpt for audit drill-down.
	PayloadPreview string `json:"payload_preview,omitempty"`
	// Findings lists policy, verification, and reconciliation observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderLifecycleEventRequest imports one provider lifecycle event after local or bridge verification.
type ProviderLifecycleEventRequest struct {
	// Provider identifies the payment processor, exchange, remittance provider, or wallet bridge.
	Provider string `json:"provider"`
	// EventKind is webhook, settlement, refund, dispute, or reconciliation.
	EventKind string `json:"event_kind"`
	// EventType stores the provider-native event type.
	EventType string `json:"event_type,omitempty"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// ExternalReference stores the provider event id, order id, payout id, dispute id, or transaction id.
	ExternalReference string `json:"external_reference,omitempty"`
	// RelatedFinancialOperationID links this event to the local finance ledger when known.
	RelatedFinancialOperationID string `json:"related_financial_operation_id,omitempty"`
	// RelatedDirectDispatchID links this event to a direct live dispatch record when known.
	RelatedDirectDispatchID string `json:"related_direct_dispatch_id,omitempty"`
	// RelatedActionID links this event to a crypto action record when known.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// Amount is the provider-reported amount when the event carries money movement.
	Amount string `json:"amount,omitempty"`
	// Currency is the fiat or crypto asset associated with Amount.
	Currency string `json:"currency,omitempty"`
	// Status is accepted, needs_review, reconciled, rejected, or failed.
	Status string `json:"status,omitempty"`
	// SignatureVerified records whether a deployment-owned verifier or local signature check accepted the callback.
	SignatureVerified bool `json:"signature_verified"`
	// PayloadPreview stores a bounded redacted event payload excerpt for audit drill-down.
	PayloadPreview string `json:"payload_preview,omitempty"`
	// EventTime is the provider-reported event timestamp when available.
	EventTime time.Time `json:"event_time,omitempty"`
	// Persist controls whether the event is written to the workspace.
	Persist bool `json:"persist"`
}

// ProviderLifecycleEventResult returns lifecycle-event validation and persistence state.
type ProviderLifecycleEventResult struct {
	// GeneratedAt is the UTC time when the event was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local validation accepted the event.
	Allowed bool `json:"allowed"`
	// Persisted reports whether the event was written to the workspace.
	Persisted bool `json:"persisted"`
	// Event stores the normalized lifecycle event record.
	Event ProviderLifecycleEventRecord `json:"event"`
	// Findings lists validation blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// WalletBroadcastPolicyRecord stores chain-specific simulation, gas, nonce, signing, and broadcast controls.
type WalletBroadcastPolicyRecord struct {
	// ID is the stable local policy identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this policy was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when this policy was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// Chain identifies the blockchain network.
	Chain string `json:"chain"`
	// WalletKind is walletconnect, hardware, hsm, mpc, or external_bridge.
	WalletKind string `json:"wallet_kind"`
	// ExternalSignerID identifies the signer boundary reviewed for this policy.
	ExternalSignerID string `json:"external_signer_id"`
	// SimulationMode is required, optional, or disabled.
	SimulationMode string `json:"simulation_mode"`
	// BroadcastMode is disabled or external_bridge.
	BroadcastMode string `json:"broadcast_mode"`
	// GasPolicyID identifies the reviewed gas estimation and fee cap policy.
	GasPolicyID string `json:"gas_policy_id"`
	// NoncePolicyID identifies the reviewed nonce source and replay-prevention policy.
	NoncePolicyID string `json:"nonce_policy_id"`
	// AllowContractCalls reports whether contract-call signing can pass this policy.
	AllowContractCalls bool `json:"allow_contract_calls"`
	// AllowTokenApprovals reports whether token approvals can pass this policy after spender checks.
	AllowTokenApprovals bool `json:"allow_token_approvals"`
	// AllowedOperations lists transfer, withdrawal, staking_transaction, or smart_contract_call.
	AllowedOperations []string `json:"allowed_operations,omitempty"`
	// Status is active, needs_review, disabled, or rejected.
	Status string `json:"status"`
	// Findings lists local policy observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// WalletBroadcastPolicyRequest carries a chain-specific external signer policy from UI or CLI.
type WalletBroadcastPolicyRequest struct {
	// ID optionally updates an existing policy.
	ID string `json:"id,omitempty"`
	// Chain identifies the blockchain network.
	Chain string `json:"chain"`
	// WalletKind is walletconnect, hardware, hsm, mpc, or external_bridge.
	WalletKind string `json:"wallet_kind"`
	// ExternalSignerID identifies the signer boundary reviewed for this policy.
	ExternalSignerID string `json:"external_signer_id"`
	// SimulationMode is required, optional, or disabled.
	SimulationMode string `json:"simulation_mode,omitempty"`
	// BroadcastMode is disabled or external_bridge.
	BroadcastMode string `json:"broadcast_mode,omitempty"`
	// GasPolicyID identifies the reviewed gas estimation and fee cap policy.
	GasPolicyID string `json:"gas_policy_id"`
	// NoncePolicyID identifies the reviewed nonce source and replay-prevention policy.
	NoncePolicyID string `json:"nonce_policy_id"`
	// AllowContractCalls reports whether contract-call signing can pass this policy.
	AllowContractCalls bool `json:"allow_contract_calls"`
	// AllowTokenApprovals reports whether token approvals can pass this policy after spender checks.
	AllowTokenApprovals bool `json:"allow_token_approvals"`
	// AllowedOperations lists transfer, withdrawal, staking_transaction, or smart_contract_call.
	AllowedOperations []string `json:"allowed_operations,omitempty"`
	// Status is active, needs_review, disabled, or rejected.
	Status string `json:"status,omitempty"`
}

// WalletBroadcastPolicyResult returns policy validation and persistence state.
type WalletBroadcastPolicyResult struct {
	// GeneratedAt is the UTC time when the policy was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local validation accepted the policy.
	Allowed bool `json:"allowed"`
	// Policy stores the normalized wallet broadcast policy.
	Policy WalletBroadcastPolicyRecord `json:"policy"`
	// Findings lists validation blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// LiveCapabilityMatrixReport summarizes which high-risk live operation families are represented by contracts, provider manifests, and UI routes.
type LiveCapabilityMatrixReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists operation-by-operation readiness observations.
	Rows []LiveCapabilityMatrixRow `json:"rows"`
	// Summary stores compact counters for dashboard cards.
	Summary map[string]int `json:"summary"`
	// Findings lists readiness blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
}

// LiveCapabilityMatrixRow describes readiness coverage for one live operation family.
type LiveCapabilityMatrixRow struct {
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// DirectProviders lists direct or bridge providers advertising this operation.
	DirectProviders []string `json:"direct_providers"`
	// ActiveContracts counts active deployment adapter contracts that allow the operation.
	ActiveContracts int `json:"active_contracts"`
	// FixtureSets counts recorded fixtures for this operation.
	FixtureSets int `json:"fixture_sets"`
	// LifecycleEvents counts webhook, settlement, refund, dispute, or reconciliation events related to this operation.
	LifecycleEvents int `json:"lifecycle_events"`
	// UIRoutes lists WebUI routes that expose the operation to an authenticated operator.
	UIRoutes []string `json:"ui_routes"`
	// Ready reports whether the operation has a provider manifest and at least one active deployment contract.
	Ready bool `json:"ready"`
	// Notes stores concise readiness detail.
	Notes []string `json:"notes"`
}

// RecordProviderFixture validates and optionally persists a redacted provider fixture.
func (s *Store) RecordProviderFixture(request ProviderRecordedFixtureRequest) (ProviderRecordedFixtureResult, error) {
	if s == nil {
		return ProviderRecordedFixtureResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	fixture, findings := buildProviderRecordedFixture(request, now)
	allowed := !hasBlocker(findings)
	persisted := false
	if allowed && request.Persist {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return ProviderRecordedFixtureResult{}, err
		}
		workspace.ensure()
		workspace.ProviderRecordedFixtures = append([]ProviderRecordedFixtureRecord{fixture}, workspace.ProviderRecordedFixtures...)
		if len(workspace.ProviderRecordedFixtures) > s.maxActions {
			workspace.ProviderRecordedFixtures = workspace.ProviderRecordedFixtures[:s.maxActions]
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ProviderRecordedFixtureResult{}, err
		}
		persisted = true
	}
	return ProviderRecordedFixtureResult{GeneratedAt: now, Allowed: allowed, Persisted: persisted, Fixture: fixture, Findings: findings}, nil
}

// RecordProviderLifecycleEvent validates and optionally persists one provider lifecycle event.
func (s *Store) RecordProviderLifecycleEvent(request ProviderLifecycleEventRequest) (ProviderLifecycleEventResult, error) {
	if s == nil {
		return ProviderLifecycleEventResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	event, findings := buildProviderLifecycleEvent(request, now)
	allowed := !hasBlocker(findings)
	persisted := false
	if allowed && request.Persist {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return ProviderLifecycleEventResult{}, err
		}
		workspace.ensure()
		workspace.ProviderLifecycleEvents = append([]ProviderLifecycleEventRecord{event}, workspace.ProviderLifecycleEvents...)
		if len(workspace.ProviderLifecycleEvents) > s.maxActions {
			workspace.ProviderLifecycleEvents = workspace.ProviderLifecycleEvents[:s.maxActions]
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ProviderLifecycleEventResult{}, err
		}
		persisted = true
	}
	return ProviderLifecycleEventResult{GeneratedAt: now, Allowed: allowed, Persisted: persisted, Event: event, Findings: findings}, nil
}

// UpsertWalletBroadcastPolicy validates and stores one chain-specific external signer policy.
func (s *Store) UpsertWalletBroadcastPolicy(request WalletBroadcastPolicyRequest) (WalletBroadcastPolicyResult, error) {
	if s == nil {
		return WalletBroadcastPolicyResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	policy, findings := buildWalletBroadcastPolicy(request, now)
	allowed := !hasBlocker(findings)
	if allowed {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return WalletBroadcastPolicyResult{}, err
		}
		workspace.ensure()
		workspace.WalletBroadcastPolicies = upsertWalletBroadcastPolicy(workspace.WalletBroadcastPolicies, policy)
		if len(workspace.WalletBroadcastPolicies) > s.maxActions {
			workspace.WalletBroadcastPolicies = workspace.WalletBroadcastPolicies[:s.maxActions]
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return WalletBroadcastPolicyResult{}, err
		}
	}
	return WalletBroadcastPolicyResult{GeneratedAt: now, Allowed: allowed, Policy: policy, Findings: findings}, nil
}

// BuildLiveCapabilityMatrix creates an operation coverage report for live payments, remittance, exchange orders, withdrawals, staking, and smart-contract calls.
func BuildLiveCapabilityMatrix(workspace Workspace, now time.Time) LiveCapabilityMatrixReport {
	workspace.ensure()
	operations := []string{LiveOperationPaymentCheckout, LiveOperationRemittance, LiveOperationExchangeOrder, LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall}
	manifests := LiveDirectProviderManifests()
	rows := make([]LiveCapabilityMatrixRow, 0, len(operations))
	findings := make([]PolicyFinding, 0, len(operations))
	for _, operation := range operations {
		directProviders := directProvidersForOperation(manifests, operation)
		activeContracts := activeContractsForOperation(workspace.DeploymentAdapterContracts, operation)
		fixtures := fixtureSetsForOperation(workspace.ProviderRecordedFixtures, operation)
		lifecycleEvents := lifecycleEventsForOperation(workspace.ProviderLifecycleEvents, operation)
		uiRoutes := uiRoutesForOperation(operation)
		ready := len(directProviders) > 0 && activeContracts > 0
		notes := []string{"direct provider or bridge manifest available", "deployment contract required before live execution"}
		if fixtures == 0 {
			notes = append(notes, "no recorded fixture set imported yet")
		}
		if operation == LiveOperationPaymentCheckout {
			notes = append(notes, "high-risk adult/casino/gambling categories require explicit contract allowlist and MANAX_LIVE_HIGH_RISK_MERCHANTS=enabled")
		}
		if !ready {
			findings = append(findings, PolicyFinding{Severity: "warning", Code: "live_operation_not_ready_" + operation, Message: "Operation " + operation + " has no active deployment adapter contract or direct provider manifest coverage."})
		}
		rows = append(rows, LiveCapabilityMatrixRow{OperationKind: operation, DirectProviders: directProviders, ActiveContracts: activeContracts, FixtureSets: fixtures, LifecycleEvents: lifecycleEvents, UIRoutes: uiRoutes, Ready: ready, Notes: notes})
	}
	summary := map[string]int{"operations": len(rows), "ready": 0, "with_fixtures": 0, "with_lifecycle_events": 0}
	for _, row := range rows {
		if row.Ready {
			summary["ready"]++
		}
		if row.FixtureSets > 0 {
			summary["with_fixtures"]++
		}
		if row.LifecycleEvents > 0 {
			summary["with_lifecycle_events"]++
		}
	}
	return LiveCapabilityMatrixReport{GeneratedAt: now, Rows: rows, Summary: summary, Findings: findings}
}

// BuildLiveCapabilityMatrix creates an operation coverage report from the current store snapshot.
func (s *Store) BuildLiveCapabilityMatrix() (LiveCapabilityMatrixReport, error) {
	if s == nil {
		return LiveCapabilityMatrixReport{}, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return LiveCapabilityMatrixReport{}, err
	}
	return BuildLiveCapabilityMatrix(workspace, time.Now().UTC()), nil
}

// ExportTaxLotCSV renders the existing tax-lot report into a deterministic CSV profile for accounting tools.
func ExportTaxLotCSV(report TaxLotExportReport) (string, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"section", "time", "provider", "account", "asset", "quote_asset", "quantity", "amount", "currency", "external_reference", "jurisdiction"}); err != nil {
		return "", err
	}
	for _, row := range report.OpeningBalances {
		if err := writer.Write([]string{"opening_balance", row.AsOf.Format(time.RFC3339), row.Provider, row.AccountID, row.Asset, row.QuoteAsset, row.Quantity, row.CostBasis, row.QuoteAsset, row.SourceDigestSHA256, report.Jurisdiction}); err != nil {
			return "", err
		}
	}
	for _, row := range report.CostBasisRows {
		if err := writer.Write([]string{"cost_basis", row.TradeTime.Format(time.RFC3339), row.Provider, row.ExchangeAccountID, row.BaseAsset, row.QuoteAsset, row.FilledAmount, row.QuoteCashDelta, row.QuoteAsset, row.ExternalReference, report.Jurisdiction}); err != nil {
			return "", err
		}
	}
	for _, row := range report.CashFlows {
		if err := writer.Write([]string{"cash_flow", row.FlowTime.Format(time.RFC3339), row.Provider, row.ExchangeAccountID, row.Asset, row.QuoteAsset, row.Amount, row.Amount, row.Asset, row.ExternalReferenceDigestSHA256, report.Jurisdiction}); err != nil {
			return "", err
		}
	}
	writer.Flush()
	return builder.String(), writer.Error()
}

// ExportTaxLotSpreadsheetML renders the existing tax-lot report as Excel-compatible SpreadsheetML without third-party dependencies.
func ExportTaxLotSpreadsheetML(report TaxLotExportReport) string {
	csvText, _ := ExportTaxLotCSV(report)
	lines := strings.Split(strings.TrimSpace(csvText), "\n")
	var builder strings.Builder
	builder.WriteString(`<?xml version="1.0"?><Workbook xmlns="urn:schemas-microsoft-com:office:spreadsheet" xmlns:ss="urn:schemas-microsoft-com:office:spreadsheet"><Worksheet ss:Name="tax_lots"><Table>`)
	for _, line := range lines {
		builder.WriteString("<Row>")
		reader := csv.NewReader(strings.NewReader(line))
		fields, err := reader.Read()
		if err != nil {
			continue
		}
		for _, field := range fields {
			builder.WriteString("<Cell><Data ss:Type=\"String\">")
			builder.WriteString(xmlEscape(field))
			builder.WriteString("</Data></Cell>")
		}
		builder.WriteString("</Row>")
	}
	builder.WriteString(`</Table></Worksheet></Workbook>`)
	return builder.String()
}

func buildProviderRecordedFixture(request ProviderRecordedFixtureRequest, now time.Time) (ProviderRecordedFixtureRecord, []PolicyFinding) {
	provider := normalizeProvider(request.Provider)
	operation := normalizeLiveOperationKind(request.OperationKind)
	status := normalizeStatus(request.Status)
	if status == "" {
		status = "active"
	}
	fixtureSetID := bounded(request.FixtureSetID, 120)
	if fixtureSetID == "" {
		fixtureSetID = stableID("fixture_set", provider, operation, request.Environment)
	}
	requestPreview := bounded(redactSensitiveText(request.RequestPreview, 4000), 4000)
	responsePreview := bounded(redactSensitiveText(request.ResponsePreview, 4000), 4000)
	findings := make([]PolicyFinding, 0, 6)
	if provider == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_provider_required", Message: "Provider is required for recorded fixtures."})
	}
	if operation == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_operation_required", Message: "Operation kind is required for recorded fixtures."})
	}
	if requestPreview == "" && responsePreview == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_preview_required", Message: "A redacted request or response preview is required."})
	}
	if strings.Contains(strings.ToLower(request.RequestPreview+request.ResponsePreview), "private_key") || strings.Contains(strings.ToLower(request.RequestPreview+request.ResponsePreview), "seed phrase") {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "fixture_raw_secret_rejected", Message: "Recorded fixtures must not contain private keys, seed phrases, provider secrets, or bearer tokens."})
	}
	return ProviderRecordedFixtureRecord{ID: stableID("fixture", provider, operation, fixtureSetID, requestPreview, responsePreview), CreatedAt: now, Provider: provider, OperationKind: operation, Environment: bounded(strings.ToLower(strings.TrimSpace(request.Environment)), 40), FixtureSetID: fixtureSetID, RequestSchemaDigestSHA256: digestStrings(requestPreview), ResponseSchemaDigestSHA256: digestStrings(responsePreview), RequestPreview: requestPreview, ResponsePreview: responsePreview, Status: status, Findings: findings}, findings
}

func buildProviderLifecycleEvent(request ProviderLifecycleEventRequest, now time.Time) (ProviderLifecycleEventRecord, []PolicyFinding) {
	provider := normalizeProvider(request.Provider)
	eventKind := normalizeProviderLifecycleEventKind(request.EventKind)
	status := normalizeStatus(request.Status)
	if status == "" {
		status = "accepted"
	}
	payloadPreview := bounded(redactSensitiveText(request.PayloadPreview, 5000), 5000)
	findings := make([]PolicyFinding, 0, 8)
	if provider == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "lifecycle_provider_required", Message: "Provider is required."})
	}
	if eventKind == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "lifecycle_event_kind_invalid", Message: "Event kind must be webhook, settlement, refund, dispute, or reconciliation."})
	}
	if request.ExternalReference == "" && request.RelatedFinancialOperationID == "" && request.RelatedDirectDispatchID == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "lifecycle_linkage_missing", Message: "A provider event should usually link to an external reference, financial operation, or direct dispatch record."})
	}
	if eventKind == ProviderLifecycleEventWebhook && !request.SignatureVerified {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_signature_not_verified", Message: "Webhook events require a verified provider signature or a verified deployment bridge result before persistence."})
	}
	eventTime := request.EventTime
	if eventTime.IsZero() {
		eventTime = now
	}
	return ProviderLifecycleEventRecord{ID: stableID("lifecycle", provider, eventKind, request.ExternalReference, request.RelatedFinancialOperationID, payloadPreview), CreatedAt: now, EventTime: eventTime, Provider: provider, EventKind: eventKind, EventType: bounded(strings.ToLower(strings.TrimSpace(request.EventType)), 160), Environment: bounded(strings.ToLower(strings.TrimSpace(request.Environment)), 40), ExternalReference: bounded(request.ExternalReference, 240), RelatedFinancialOperationID: bounded(request.RelatedFinancialOperationID, 160), RelatedDirectDispatchID: bounded(request.RelatedDirectDispatchID, 160), RelatedActionID: bounded(request.RelatedActionID, 160), Amount: bounded(request.Amount, 80), Currency: normalizeAsset(request.Currency), Status: status, SignatureVerified: request.SignatureVerified, PayloadDigestSHA256: digestStrings(payloadPreview), PayloadPreview: payloadPreview, Findings: findings}, findings
}

func buildWalletBroadcastPolicy(request WalletBroadcastPolicyRequest, now time.Time) (WalletBroadcastPolicyRecord, []PolicyFinding) {
	chain := strings.ToLower(strings.TrimSpace(request.Chain))
	walletKind := strings.ToLower(strings.TrimSpace(request.WalletKind))
	simulationMode := strings.ToLower(strings.TrimSpace(request.SimulationMode))
	if simulationMode == "" {
		simulationMode = WalletSimulationRequired
	}
	broadcastMode := strings.ToLower(strings.TrimSpace(request.BroadcastMode))
	if broadcastMode == "" {
		broadcastMode = WalletBroadcastDisabled
	}
	status := normalizeStatus(request.Status)
	if status == "" {
		status = "active"
	}
	operations := normalizeLiveOperationKinds(request.AllowedOperations)
	findings := make([]PolicyFinding, 0, 8)
	if chain == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_policy_chain_required", Message: "Chain is required."})
	}
	if walletKind == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_policy_kind_required", Message: "Wallet kind is required."})
	}
	if strings.TrimSpace(request.ExternalSignerID) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_policy_signer_required", Message: "External signer id is required."})
	}
	if simulationMode != WalletSimulationRequired {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "wallet_simulation_not_required", Message: "Production wallet signing should require external transaction simulation before signature requests."})
	}
	if broadcastMode != WalletBroadcastDisabled && broadcastMode != WalletBroadcastExternalBridge {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_broadcast_mode_invalid", Message: "Broadcast mode must be disabled or external_bridge."})
	}
	if strings.TrimSpace(request.GasPolicyID) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_gas_policy_required", Message: "Gas policy id is required."})
	}
	if strings.TrimSpace(request.NoncePolicyID) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "wallet_nonce_policy_required", Message: "Nonce policy id is required."})
	}
	id := strings.TrimSpace(request.ID)
	if id == "" {
		id = stableID("wallet_policy", chain, walletKind, request.ExternalSignerID)
	}
	return WalletBroadcastPolicyRecord{ID: id, CreatedAt: now, UpdatedAt: now, Chain: chain, WalletKind: walletKind, ExternalSignerID: bounded(request.ExternalSignerID, 120), SimulationMode: simulationMode, BroadcastMode: broadcastMode, GasPolicyID: bounded(request.GasPolicyID, 120), NoncePolicyID: bounded(request.NoncePolicyID, 120), AllowContractCalls: request.AllowContractCalls, AllowTokenApprovals: request.AllowTokenApprovals, AllowedOperations: operations, Status: status, Findings: findings}, findings
}

func upsertWalletBroadcastPolicy(rows []WalletBroadcastPolicyRecord, row WalletBroadcastPolicyRecord) []WalletBroadcastPolicyRecord {
	for index := range rows {
		if rows[index].ID == row.ID {
			row.CreatedAt = rows[index].CreatedAt
			rows[index] = row
			return rows
		}
	}
	return append([]WalletBroadcastPolicyRecord{row}, rows...)
}

func directProvidersForOperation(manifests []LiveDirectProviderManifest, operation string) []string {
	providers := make([]string, 0, len(manifests))
	for _, manifest := range manifests {
		if contains(manifest.OperationKinds, operation) {
			providers = append(providers, manifest.Provider)
		}
	}
	sort.Strings(providers)
	return providers
}

func activeContractsForOperation(contracts []DeploymentAdapterContract, operation string) int {
	count := 0
	for _, contract := range contracts {
		if strings.EqualFold(contract.Status, "active") && contains(contract.OperationKinds, operation) {
			count++
		}
	}
	return count
}

func fixtureSetsForOperation(fixtures []ProviderRecordedFixtureRecord, operation string) int {
	sets := map[string]struct{}{}
	for _, fixture := range fixtures {
		if fixture.OperationKind == operation && strings.EqualFold(fixture.Status, "active") {
			sets[fixture.FixtureSetID] = struct{}{}
		}
	}
	return len(sets)
}

func lifecycleEventsForOperation(events []ProviderLifecycleEventRecord, operation string) int {
	count := 0
	for _, event := range events {
		if lifecycleEventMatchesOperation(event, operation) {
			count++
		}
	}
	return count
}

func lifecycleEventMatchesOperation(event ProviderLifecycleEventRecord, operation string) bool {
	kind := strings.ToLower(event.EventKind + " " + event.EventType)
	switch operation {
	case LiveOperationPaymentCheckout:
		return strings.Contains(kind, "payment") || strings.Contains(kind, "checkout") || strings.Contains(kind, "refund") || strings.Contains(kind, "dispute") || strings.Contains(kind, "settlement")
	case LiveOperationRemittance:
		return strings.Contains(kind, "remittance") || strings.Contains(kind, "payout") || strings.Contains(kind, "transfer")
	case LiveOperationExchangeOrder:
		return strings.Contains(kind, "order") || strings.Contains(kind, "trade") || strings.Contains(kind, "fill")
	case LiveOperationWithdrawal:
		return strings.Contains(kind, "withdraw") || strings.Contains(kind, "payout")
	case LiveOperationStakingTransaction:
		return strings.Contains(kind, "staking") || strings.Contains(kind, "reward") || strings.Contains(kind, "delegation")
	case LiveOperationSmartContractCall:
		return strings.Contains(kind, "contract") || strings.Contains(kind, "broadcast") || strings.Contains(kind, "transaction")
	default:
		return false
	}
}

func uiRoutesForOperation(operation string) []string {
	switch operation {
	case LiveOperationPaymentCheckout, LiveOperationRemittance:
		return []string{"/manax/finance", "/manax/finance/governance", "/manax/live", "/manax/live/direct", "/manax/live/operations"}
	case LiveOperationExchangeOrder, LiveOperationWithdrawal, LiveOperationStakingTransaction, LiveOperationSmartContractCall:
		return []string{"/manax/crypto", "/manax/live", "/manax/live/direct", "/manax/live/operations"}
	default:
		return []string{"/manax/live"}
	}
}

func normalizeProviderLifecycleEventKind(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ProviderLifecycleEventWebhook, ProviderLifecycleEventSettlement, ProviderLifecycleEventRefund, ProviderLifecycleEventDispute, ProviderLifecycleEventReconciliation:
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return ""
	}
}

func xmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;", "'", "&apos;")
	return replacer.Replace(value)
}

func jsonCompactDigest(value any) string {
	data, _ := json.Marshal(value)
	return digestStrings(string(data))
}
