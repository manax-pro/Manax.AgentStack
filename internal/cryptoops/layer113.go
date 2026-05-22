package cryptoops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	// EvidencePackVersion is the deterministic export-envelope version used by layer113 evidence packs.
	EvidencePackVersion = 1
	// MockServerStatusReady marks a provider mock profile that has enough fixture evidence to replay provider-like responses.
	MockServerStatusReady = "ready"
	// MockServerStatusNeedsFixtures marks a provider mock profile that can serve deterministic placeholders but lacks recorded fixtures.
	MockServerStatusNeedsFixtures = "needs_fixtures"
)

// RedactedFixtureUploadRequest describes a WebUI/PWA fixture upload or paste operation before it is converted to a recorded fixture.
type RedactedFixtureUploadRequest struct {
	// Provider is the normalized payment, exchange, wallet, or bridge provider key.
	Provider string `json:"provider"`
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// Environment is sandbox, production, testnet, or another deployment-owned environment label.
	Environment string `json:"environment,omitempty"`
	// FixtureSetID groups related request and response samples into one reviewed provider fixture set.
	FixtureSetID string `json:"fixture_set_id,omitempty"`
	// RequestPayload is the raw or already-redacted request body supplied by the operator.
	RequestPayload string `json:"request_payload,omitempty"`
	// ResponsePayload is the raw or already-redacted response body supplied by the operator.
	ResponsePayload string `json:"response_payload,omitempty"`
	// Headers stores no-secret or redaction-reviewed provider headers for schema drift review.
	Headers map[string]string `json:"headers,omitempty"`
	// Persist controls whether an accepted upload is stored as a ProviderRecordedFixtureRecord.
	Persist bool `json:"persist"`
	// Actor identifies the UI, CLI, importer, or test harness that submitted the upload.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator context.
	Note string `json:"note,omitempty"`
}

// RedactionSummary describes what the upload wizard retained after deterministic no-secret redaction.
type RedactionSummary struct {
	// RequestDigestSHA256 fingerprints the redacted request preview.
	RequestDigestSHA256 string `json:"request_digest_sha256,omitempty"`
	// ResponseDigestSHA256 fingerprints the redacted response preview.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// HeaderDigestSHA256 fingerprints the redacted header preview.
	HeaderDigestSHA256 string `json:"header_digest_sha256,omitempty"`
	// BytesBefore counts operator-supplied request, response, and header bytes before redaction.
	BytesBefore int `json:"bytes_before"`
	// BytesAfter counts retained request, response, and header preview bytes after redaction and bounding.
	BytesAfter int `json:"bytes_after"`
	// RedactedFieldNames lists header or JSON-like keys that matched credential or private-material patterns.
	RedactedFieldNames []string `json:"redacted_field_names,omitempty"`
	// PreviewTruncated reports whether the retained preview was shortened to keep WebUI and workspace state bounded.
	PreviewTruncated bool `json:"preview_truncated"`
}

// RedactedFixtureUploadResult returns the import wizard decision and the normalized fixture preview.
type RedactedFixtureUploadResult struct {
	// GeneratedAt is the UTC time when the upload was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local validation accepted the upload for preview or persistence.
	Allowed bool `json:"allowed"`
	// Persisted reports whether the normalized fixture was appended to the crypto workspace.
	Persisted bool `json:"persisted"`
	// Fixture stores the normalized redacted fixture that would be or was persisted.
	Fixture ProviderRecordedFixtureRecord `json:"fixture"`
	// Redaction stores deterministic no-secret redaction counters and digests.
	Redaction RedactionSummary `json:"redaction"`
	// Findings lists blockers, warnings, and informational notes produced by the wizard.
	Findings []PolicyFinding `json:"findings"`
	// Explanation states that the wizard accepts evidence only and never receives provider credentials or raw wallet material.
	Explanation string `json:"explanation"`
}

// ProviderMockServerReport lists deterministic mock-server profiles for provider-specific integration tests.
type ProviderMockServerReport struct {
	// GeneratedAt is the UTC time when mock profiles were evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Profiles lists one mock profile per provider manifest.
	Profiles []ProviderMockServerProfile `json:"profiles"`
	// Summary stores provider, route, fixture, and status counters.
	Summary map[string]int `json:"summary"`
	// Findings lists mock-server limitations and fixture gaps.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes why these mocks are conformance scaffolds and not provider simulators of legal eligibility.
	Explanation string `json:"explanation"`
}

// ProviderMockServerProfile describes a provider-specific local mock route set.
type ProviderMockServerProfile struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// AdapterKind is exchange, payment_provider, wallet_signer, smart_contract, or bridge.
	AdapterKind string `json:"adapter_kind"`
	// OperationKinds lists provider operations that the mock handler can route deterministically.
	OperationKinds []string `json:"operation_kinds"`
	// Routes lists HTTP routes that a local test harness can mount for this provider.
	Routes []MockServerRoute `json:"routes"`
	// FixtureSetIDs lists recorded fixture sets available for replay-like tests.
	FixtureSetIDs []string `json:"fixture_set_ids,omitempty"`
	// Status is ready or needs_fixtures.
	Status string `json:"status"`
	// Findings lists missing fixture observations for this provider.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// MockServerRoute describes one deterministic local provider-mock route.
type MockServerRoute struct {
	// Method is the HTTP method expected by the route.
	Method string `json:"method"`
	// Path is the path suffix served by the local mock handler.
	Path string `json:"path"`
	// OperationKind is the operation family represented by this route.
	OperationKind string `json:"operation_kind,omitempty"`
	// FixtureRequired reports whether recorded provider fixtures are required for production-grade conformance testing.
	FixtureRequired bool `json:"fixture_required"`
}

// EvidencePackReport describes a deterministic hash-chained evidence export without copying secrets.
type EvidencePackReport struct {
	// GeneratedAt is the UTC time when the pack was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Version is the evidence pack schema version.
	Version int `json:"version"`
	// Entries lists canonical section hashes chained in a deterministic order.
	Entries []EvidencePackEntry `json:"entries"`
	// Envelope stores the export digest and external-signature boundary.
	Envelope EvidencePackSignatureEnvelope `json:"envelope"`
	// Verification stores local hash-chain verification status.
	Verification EvidencePackVerification `json:"verification"`
	// Summary stores compact counters for WebUI cards.
	Summary map[string]int `json:"summary"`
	// Explanation states the evidence export boundary.
	Explanation string `json:"explanation"`
}

// EvidencePackEntry stores one hash-chain section in an exportable evidence pack.
type EvidencePackEntry struct {
	// Index is the zero-based deterministic section index.
	Index int `json:"index"`
	// Section is the stable evidence section name.
	Section string `json:"section"`
	// RecordCount counts rows included in the section digest.
	RecordCount int `json:"record_count"`
	// PayloadDigestSHA256 fingerprints the canonical JSON payload for this section.
	PayloadDigestSHA256 string `json:"payload_digest_sha256"`
	// PreviousChainSHA256 stores the previous chain hash or an empty value for the first section.
	PreviousChainSHA256 string `json:"previous_chain_sha256,omitempty"`
	// ChainSHA256 stores sha256(previous_chain || section || payload_digest).
	ChainSHA256 string `json:"chain_sha256"`
}

// EvidencePackSignatureEnvelope stores export-signing metadata without embedding private signing material.
type EvidencePackSignatureEnvelope struct {
	// Algorithm is the envelope algorithm or external signer expectation.
	Algorithm string `json:"algorithm"`
	// ContentDigestSHA256 fingerprints the final hash-chain value.
	ContentDigestSHA256 string `json:"content_digest_sha256"`
	// SignerReference is a non-secret env:, vault:, hardware:, or external signer reference.
	SignerReference string `json:"signer_reference,omitempty"`
	// SignatureDigestSHA256 fingerprints an externally generated signature when supplied by deployment tooling.
	SignatureDigestSHA256 string `json:"signature_digest_sha256,omitempty"`
	// Signed reports whether an external signature digest is present.
	Signed bool `json:"signed"`
	// RequiredForImport reports whether production import should require an external signature.
	RequiredForImport bool `json:"required_for_import"`
}

// EvidencePackVerification describes local hash-chain verification results.
type EvidencePackVerification struct {
	// ValidHashChain reports whether every entry's chain hash matches its payload digest and predecessor.
	ValidHashChain bool `json:"valid_hash_chain"`
	// VerifiedEntries counts entries that passed local hash checks.
	VerifiedEntries int `json:"verified_entries"`
	// Findings lists malformed chain observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ExchangeExecutionRegistryReport lists precision, notional, fee, symbol, and fixture evidence for exchange execution.
type ExchangeExecutionRegistryReport struct {
	// GeneratedAt is the UTC time when exchange execution metadata was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists one provider-symbol registry row.
	Rows []ExchangeExecutionRegistryRow `json:"rows"`
	// Summary stores status and row counters.
	Summary map[string]int `json:"summary"`
	// Findings lists registry-wide gaps.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states the fixture-backed metadata boundary.
	Explanation string `json:"explanation"`
}

// ExchangeExecutionRegistryRow describes one provider-symbol execution metadata row.
type ExchangeExecutionRegistryRow struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol"`
	// BaseAsset is the normalized base asset.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the normalized quote asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// PrecisionFilter describes provider quantity and price precision constraints.
	PrecisionFilter string `json:"precision_filter"`
	// MinNotional stores the provider minimum quote notional when available.
	MinNotional string `json:"min_notional,omitempty"`
	// MinQuantity stores the provider minimum base quantity when available.
	MinQuantity string `json:"min_quantity,omitempty"`
	// FeeModel stores the maker/taker and fee-asset model used by local simulation.
	FeeModel string `json:"fee_model"`
	// RateLimitModel stores local request-budget and p95 latency assumptions.
	RateLimitModel string `json:"rate_limit_model"`
	// FixtureSetIDs lists exchange_order fixtures supporting this provider.
	FixtureSetIDs []string `json:"fixture_set_ids,omitempty"`
	// MetadataSource identifies manual, fixture import, sandbox probe, or another no-secret source.
	MetadataSource string `json:"metadata_source,omitempty"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Findings lists missing precision, fee, notional, symbol, and fixture evidence.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// BuildRedactedFixtureUploadResult redacts and validates a provider fixture upload without persisting it.
func BuildRedactedFixtureUploadResult(request RedactedFixtureUploadRequest, now time.Time) RedactedFixtureUploadResult {
	now = normalizeReportTime(now)
	provider := normalizeProvider(request.Provider)
	operation := strings.TrimSpace(request.OperationKind)
	requestPreview, requestRedacted, requestTruncated := redactFixturePayload(request.RequestPayload, 4096)
	responsePreview, responseRedacted, responseTruncated := redactFixturePayload(request.ResponsePayload, 4096)
	headerPreview := redactFixtureHeaders(request.Headers)
	fixtureRequest := ProviderRecordedFixtureRequest{Provider: provider, OperationKind: operation, Environment: bounded(request.Environment, 64), FixtureSetID: bounded(request.FixtureSetID, 96), RequestPreview: requestPreview, ResponsePreview: responsePreview, Status: "needs_review", Persist: false}
	fixture, findings := buildProviderRecordedFixture(fixtureRequest, now)
	redactedFields := append(requestRedacted, responseRedacted...)
	redactedFields = append(redactedFields, headerRedactedFieldNames(request.Headers)...)
	redaction := RedactionSummary{RequestDigestSHA256: digestString(requestPreview), ResponseDigestSHA256: digestString(responsePreview), HeaderDigestSHA256: digestString(headerPreview), BytesBefore: len(request.RequestPayload) + len(request.ResponsePayload) + len(headerPreview), BytesAfter: len(requestPreview) + len(responsePreview) + len(headerPreview), RedactedFieldNames: uniqueSortedStrings(redactedFields), PreviewTruncated: requestTruncated || responseTruncated}
	if len(request.Headers) > 0 {
		fixture.Findings = append(fixture.Findings, PolicyFinding{Severity: "info", Code: "headers_digest_only", Message: "Uploaded headers were represented by a redacted header digest rather than copied into the fixture preview."})
	}
	allowed := !hasBlocker(findings)
	return RedactedFixtureUploadResult{GeneratedAt: now, Allowed: allowed, Persisted: false, Fixture: fixture, Redaction: redaction, Findings: findings, Explanation: "The fixture upload wizard redacts previews, stores digests, and rejects obvious raw credentials. It imports provider evidence only; it does not authorize live dispatch."}
}

// ImportRedactedFixtureUpload redacts, validates, and optionally persists a provider fixture upload.
func (s *Store) ImportRedactedFixtureUpload(request RedactedFixtureUploadRequest) (RedactedFixtureUploadResult, error) {
	if s == nil {
		return RedactedFixtureUploadResult{}, errors.New("crypto store is disabled")
	}
	result := BuildRedactedFixtureUploadResult(request, time.Now().UTC())
	if !result.Allowed || !request.Persist {
		return result, nil
	}
	stored, err := s.RecordProviderFixture(ProviderRecordedFixtureRequest{Provider: result.Fixture.Provider, OperationKind: result.Fixture.OperationKind, Environment: result.Fixture.Environment, FixtureSetID: result.Fixture.FixtureSetID, RequestPreview: result.Fixture.RequestPreview, ResponsePreview: result.Fixture.ResponsePreview, Status: "needs_review", Persist: true})
	if err != nil {
		return RedactedFixtureUploadResult{}, err
	}
	result.Persisted = stored.Persisted
	result.Fixture = stored.Fixture
	result.Findings = append(result.Findings, stored.Findings...)
	result.Allowed = stored.Allowed
	return result, nil
}

// BuildProviderMockServerReport builds deterministic provider mock profiles from manifests and recorded fixtures.
func BuildProviderMockServerReport(workspace Workspace, now time.Time) ProviderMockServerReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	profiles := make([]ProviderMockServerProfile, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		provider := normalizeProvider(manifest.Provider)
		fixtureIDs := fixtureSetIDsForProvider(workspace.ProviderRecordedFixtures, provider)
		status := MockServerStatusReady
		profileFindings := []PolicyFinding{}
		if len(fixtureIDs) == 0 {
			status = MockServerStatusNeedsFixtures
			profileFindings = append(profileFindings, PolicyFinding{Severity: "warning", Code: "mock_fixture_replay_unavailable", Message: fmt.Sprintf("Provider %s has a mock route profile but no recorded fixture set for replay-like tests.", provider)})
		}
		routes := []MockServerRoute{{Method: http.MethodGet, Path: "/mock/" + provider + "/healthz", FixtureRequired: false}, {Method: http.MethodGet, Path: "/mock/" + provider + "/fixtures", FixtureRequired: false}}
		for _, operation := range manifest.OperationKinds {
			routes = append(routes, MockServerRoute{Method: http.MethodPost, Path: "/mock/" + provider + "/" + operation, OperationKind: operation, FixtureRequired: true})
		}
		profiles = append(profiles, ProviderMockServerProfile{Provider: provider, AdapterKind: manifest.AdapterKind, OperationKinds: uniqueSortedStrings(manifest.OperationKinds), Routes: routes, FixtureSetIDs: fixtureIDs, Status: status, Findings: profileFindings})
		findings = append(findings, profileFindings...)
	}
	sort.Slice(profiles, func(i, j int) bool { return profiles[i].Provider < profiles[j].Provider })
	return ProviderMockServerReport{GeneratedAt: now, Profiles: profiles, Summary: summarizeMockProfiles(profiles), Findings: findings, Explanation: "Provider mock servers are deterministic local conformance surfaces for request-shape, idempotency, fixture, and UI integration tests. They do not emulate provider KYC, account permissions, liquidity, sanctions, settlement, or production latency."}
}

// NewProviderMockServerHandler returns a no-secret HTTP handler for deterministic provider mock-server tests.
func NewProviderMockServerHandler(profile ProviderMockServerProfile) http.Handler {
	provider := normalizeProvider(profile.Provider)
	operations := make(map[string]struct{})
	for _, operation := range profile.OperationKinds {
		operations[strings.TrimSpace(operation)] = struct{}{}
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		path := strings.Trim(request.URL.Path, "/")
		segments := strings.Split(path, "/")
		if len(segments) < 3 || segments[0] != "mock" || normalizeProvider(segments[1]) != provider {
			http.Error(writer, `{"error":"unknown mock provider route"}`, http.StatusNotFound)
			return
		}
		operation := segments[2]
		if operation == "healthz" && request.Method == http.MethodGet {
			_, _ = writer.Write([]byte(`{"status":"ok","no_live_execution":true}`))
			return
		}
		if operation == "fixtures" && request.Method == http.MethodGet {
			payload, _ := json.Marshal(map[string]any{"provider": provider, "fixture_set_ids": profile.FixtureSetIDs, "no_live_execution": true})
			_, _ = writer.Write(payload)
			return
		}
		if _, ok := operations[operation]; !ok || request.Method != http.MethodPost {
			http.Error(writer, `{"error":"unknown mock operation"}`, http.StatusNotFound)
			return
		}
		payload, _ := json.Marshal(map[string]any{"provider": provider, "operation_kind": operation, "status": "accepted_mock", "fixture_set_ids": profile.FixtureSetIDs, "client_order_id_required": true, "no_live_execution": true})
		writer.WriteHeader(http.StatusAccepted)
		_, _ = writer.Write(payload)
	})
}

// BuildEvidencePackReport creates a hash-chained no-secret evidence export for the current crypto workspace.
func BuildEvidencePackReport(workspace Workspace, now time.Time, signerReference string, externalSignature string) EvidencePackReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	sections := []struct {
		name string
		rows any
		cnt  int
	}{
		{name: "deployment_adapter_contracts", rows: workspace.DeploymentAdapterContracts, cnt: len(workspace.DeploymentAdapterContracts)},
		{name: "provider_recorded_fixtures", rows: workspace.ProviderRecordedFixtures, cnt: len(workspace.ProviderRecordedFixtures)},
		{name: "provider_lifecycle_events", rows: workspace.ProviderLifecycleEvents, cnt: len(workspace.ProviderLifecycleEvents)},
		{name: "provider_webhook_verifications", rows: workspace.ProviderWebhookVerifications, cnt: len(workspace.ProviderWebhookVerifications)},
		{name: "wallet_broadcast_policies", rows: workspace.WalletBroadcastPolicies, cnt: len(workspace.WalletBroadcastPolicies)},
		{name: "symbol_metadata", rows: workspace.SymbolMetadata, cnt: len(workspace.SymbolMetadata)},
		{name: "strategy_applications", rows: workspace.StrategyApplications, cnt: len(workspace.StrategyApplications)},
		{name: "auto_trading_runs", rows: workspace.AutoTradingRuns, cnt: len(workspace.AutoTradingRuns)},
		{name: "live_exchange_order_executions", rows: workspace.LiveExchangeOrderExecutions, cnt: len(workspace.LiveExchangeOrderExecutions)},
		{name: "live_exchange_order_reconciliations", rows: workspace.LiveExchangeOrderReconciliations, cnt: len(workspace.LiveExchangeOrderReconciliations)},
		{name: "provider_pnl_attributions", rows: workspace.ProviderPnLAttributions, cnt: len(workspace.ProviderPnLAttributions)},
		{name: "provider_schema_packs", rows: workspace.ProviderSchemaPacks, cnt: len(workspace.ProviderSchemaPacks)},
		{name: "provider_terms_region_packs", rows: workspace.ProviderTermsRegionPacks, cnt: len(workspace.ProviderTermsRegionPacks)},
	}
	entries := make([]EvidencePackEntry, 0, len(sections))
	previous := ""
	for index, section := range sections {
		payloadDigest := digestCanonicalJSON(section.rows)
		chainDigest := digestString(previous + "|" + section.name + "|" + payloadDigest)
		entries = append(entries, EvidencePackEntry{Index: index, Section: section.name, RecordCount: section.cnt, PayloadDigestSHA256: payloadDigest, PreviousChainSHA256: previous, ChainSHA256: chainDigest})
		previous = chainDigest
	}
	envelope := EvidencePackSignatureEnvelope{Algorithm: "sha256-hash-chain+external-signature", ContentDigestSHA256: previous, SignerReference: normalizeReference(signerReference), SignatureDigestSHA256: digestOptionalExternalSignature(externalSignature), Signed: strings.TrimSpace(externalSignature) != "", RequiredForImport: true}
	verification := VerifyEvidencePackEntries(entries)
	return EvidencePackReport{GeneratedAt: now, Version: EvidencePackVersion, Entries: entries, Envelope: envelope, Verification: verification, Summary: summarizeEvidencePack(entries, envelope), Explanation: "Evidence packs export deterministic no-secret section hashes. Production import should require an external signature over content_digest_sha256; Manax does not generate or store private signing keys."}
}

// VerifyEvidencePackEntries verifies the deterministic hash chain inside an evidence pack.
func VerifyEvidencePackEntries(entries []EvidencePackEntry) EvidencePackVerification {
	findings := make([]PolicyFinding, 0)
	previous := ""
	verified := 0
	for index, entry := range entries {
		expected := digestString(previous + "|" + entry.Section + "|" + entry.PayloadDigestSHA256)
		if entry.Index != index || entry.PreviousChainSHA256 != previous || entry.ChainSHA256 != expected {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "evidence_hash_chain_mismatch", Message: fmt.Sprintf("Evidence pack entry %d failed hash-chain verification.", index)})
		} else {
			verified++
		}
		previous = entry.ChainSHA256
	}
	return EvidencePackVerification{ValidHashChain: len(findings) == 0, VerifiedEntries: verified, Findings: findings}
}

// BuildExchangeExecutionRegistryReport derives symbol precision, fee, notional, and fixture coverage from no-secret evidence.
func BuildExchangeExecutionRegistryReport(workspace Workspace, now time.Time) ExchangeExecutionRegistryReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ExchangeExecutionRegistryRow, 0, len(workspace.SymbolMetadata))
	findings := make([]PolicyFinding, 0)
	for _, metadata := range workspace.SymbolMetadata {
		row := buildExchangeExecutionRegistryRow(workspace, metadata, now)
		rows = append(rows, row)
		findings = append(findings, row.Findings...)
	}
	if len(rows) == 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "exchange_execution_registry_empty", Message: "No symbol metadata rows are available; exchange orders should remain disabled except for explicit manual review fixtures."})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].Symbol < rows[j].Symbol
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ExchangeExecutionRegistryReport{GeneratedAt: now, Rows: rows, Summary: summarizeExchangeRegistry(rows), Findings: dedupePolicyFindings(findings), Explanation: "Exchange execution registry rows are derived from SymbolMetadata and recorded exchange_order fixtures. They enrich precision/min-notional/fee/rate-limit checks but do not replace provider-specific signing, nonce, KYC, or legal review."}
}

// buildExchangeExecutionRegistryRow builds one provider-symbol registry row.
func buildExchangeExecutionRegistryRow(workspace Workspace, metadata SymbolMetadataRecord, now time.Time) ExchangeExecutionRegistryRow {
	provider := normalizeProvider(metadata.Provider)
	findings := make([]PolicyFinding, 0)
	fixtureIDs := fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, LiveOperationExchangeOrder)
	status := EvidenceStatusPass
	if strings.TrimSpace(metadata.Symbol) == "" || metadata.PriceDecimals < 0 || metadata.QuantityDecimals < 0 {
		status = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "symbol_or_precision_invalid", Message: "Symbol metadata lacks a valid symbol or precision fields."})
	}
	if metadata.MinNotional == "" && metadata.MinQuantity == "" {
		if status != EvidenceStatusBlock {
			status = EvidenceStatusWarn
		}
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "min_notional_or_quantity_missing", Message: "Symbol metadata lacks both min_notional and min_quantity."})
	}
	if metadata.MakerFeeBps == 0 && metadata.TakerFeeBps == 0 && metadata.FeeAsset == "" {
		if status != EvidenceStatusBlock {
			status = EvidenceStatusWarn
		}
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "fee_model_missing", Message: "Symbol metadata lacks maker/taker fee assumptions and fee asset."})
	}
	if len(fixtureIDs) == 0 {
		if status != EvidenceStatusBlock {
			status = EvidenceStatusWarn
		}
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "exchange_order_fixture_missing", Message: "Provider lacks an exchange_order fixture set supporting this registry row."})
	}
	if !metadata.ExpiresAt.IsZero() && now.After(metadata.ExpiresAt) {
		status = EvidenceStatusBlock
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "symbol_metadata_expired", Message: "Symbol metadata is expired and should not be used for live order checks."})
	}
	precision := fmt.Sprintf("price_decimals=%d quantity_decimals=%d", metadata.PriceDecimals, metadata.QuantityDecimals)
	fee := fmt.Sprintf("maker_bps=%d taker_bps=%d fee_asset=%s", metadata.MakerFeeBps, metadata.TakerFeeBps, firstNonEmptyString(metadata.FeeAsset, "unknown"))
	rate := fmt.Sprintf("max_rpm=%d p95_latency_ms=%d", metadata.MaxRequestsPerMinute, metadata.P95LatencyMs)
	return ExchangeExecutionRegistryRow{Provider: provider, Symbol: strings.TrimSpace(metadata.Symbol), BaseAsset: metadata.BaseAsset, QuoteAsset: metadata.QuoteAsset, PrecisionFilter: precision, MinNotional: metadata.MinNotional, MinQuantity: metadata.MinQuantity, FeeModel: fee, RateLimitModel: rate, FixtureSetIDs: fixtureIDs, MetadataSource: metadata.Source, Status: status, Findings: findings}
}

// redactFixturePayload removes obvious secrets and bounds a fixture body for no-secret storage.
func redactFixturePayload(value string, limit int) (string, []string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil, false
	}
	redactedFields := make([]string, 0)
	redacted := rawSecretPattern.ReplaceAllStringFunc(trimmed, func(match string) string {
		redactedFields = append(redactedFields, strings.ToLower(strings.TrimSpace(match)))
		return "redacted_secret_key"
	})
	redacted = redactJSONLikeSecretValues(redacted, &redactedFields)
	truncated := len(redacted) > limit
	return bounded(redacted, limit), uniqueSortedStrings(redactedFields), truncated
}

// redactJSONLikeSecretValues masks common quoted and assignment-style credential values in uploaded fixtures.
func redactJSONLikeSecretValues(value string, redactedFields *[]string) string {
	markers := []string{"authorization", "api_key", "apiSecret", "secret", "token", "password", "private_key", "mnemonic", "seed"}
	out := value
	lower := strings.ToLower(out)
	for _, marker := range markers {
		needle := strings.ToLower(marker)
		if strings.Contains(lower, needle) {
			*redactedFields = append(*redactedFields, marker)
		}
	}
	if strings.Contains(strings.ToLower(out), "bearer ") {
		*redactedFields = append(*redactedFields, "authorization")
		parts := strings.Split(out, " ")
		for i, part := range parts {
			if strings.EqualFold(part, "bearer") && i+1 < len(parts) {
				parts[i+1] = "redacted_bearer_token"
			}
		}
		out = strings.Join(parts, " ")
	}
	return out
}

// redactFixtureHeaders converts uploaded headers into a sorted redacted preview used only for digests.
func redactFixtureHeaders(headers map[string]string) string {
	if len(headers) == 0 {
		return ""
	}
	keys := make([]string, 0, len(headers))
	for key := range headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		name := bounded(strings.TrimSpace(key), 80)
		value := bounded(strings.TrimSpace(headers[key]), 160)
		if rawSecretPattern.MatchString(name) || rawSecretPattern.MatchString(value) || strings.Contains(strings.ToLower(name), "authorization") || strings.Contains(strings.ToLower(name), "token") || strings.Contains(strings.ToLower(name), "secret") || strings.Contains(strings.ToLower(name), "key") {
			value = "REDACTED"
		}
		parts = append(parts, name+":"+value)
	}
	return strings.Join(parts, "\n")
}

// headerRedactedFieldNames returns header names whose values were redacted by the upload wizard.
func headerRedactedFieldNames(headers map[string]string) []string {
	fields := make([]string, 0)
	for key, value := range headers {
		lowerKey := strings.ToLower(strings.TrimSpace(key))
		if rawSecretPattern.MatchString(key) || rawSecretPattern.MatchString(value) || strings.Contains(lowerKey, "authorization") || strings.Contains(lowerKey, "token") || strings.Contains(lowerKey, "secret") || strings.Contains(lowerKey, "key") {
			fields = append(fields, lowerKey)
		}
	}
	return uniqueSortedStrings(fields)
}

// fixtureSetIDsForProvider returns recorded fixture set identifiers for one provider.
func fixtureSetIDsForProvider(fixtures []ProviderRecordedFixtureRecord, provider string) []string {
	ids := make([]string, 0)
	for _, fixture := range fixtures {
		if normalizeProvider(fixture.Provider) != provider {
			continue
		}
		if fixture.Status == "active" || fixture.Status == "accepted" || fixture.Status == "passed" || fixture.Status == "needs_review" {
			ids = append(ids, firstNonEmptyString(fixture.FixtureSetID, fixture.ID))
		}
	}
	return uniqueSortedStrings(ids)
}

// digestString returns a lowercase SHA-256 hex digest for a string.
func digestString(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// digestCanonicalJSON returns a SHA-256 hex digest of a JSON-marshaled value.
func digestCanonicalJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return digestString(fmt.Sprintf("marshal_error:%T", value))
	}
	return digestString(string(data))
}

// digestOptionalExternalSignature fingerprints a deployment-produced signature without storing the raw signature text.
func digestOptionalExternalSignature(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	return digestString(value)
}

// summarizeMockProfiles builds compact counters for the provider mock-server report.
func summarizeMockProfiles(profiles []ProviderMockServerProfile) map[string]int {
	summary := map[string]int{"providers": len(profiles)}
	for _, profile := range profiles {
		summary[profile.Status]++
		summary["routes"] += len(profile.Routes)
		summary["fixture_sets"] += len(profile.FixtureSetIDs)
	}
	return summary
}

// summarizeEvidencePack builds compact counters for an evidence export report.
func summarizeEvidencePack(entries []EvidencePackEntry, envelope EvidencePackSignatureEnvelope) map[string]int {
	summary := map[string]int{"entries": len(entries), "record_count": 0}
	for _, entry := range entries {
		summary["record_count"] += entry.RecordCount
	}
	if envelope.Signed {
		summary["signed"] = 1
	}
	if envelope.RequiredForImport {
		summary["signature_required_for_import"] = 1
	}
	return summary
}

// summarizeExchangeRegistry builds compact counters for exchange execution registry rows.
func summarizeExchangeRegistry(rows []ExchangeExecutionRegistryRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	for _, row := range rows {
		summary[row.Status]++
		if len(row.FixtureSetIDs) > 0 {
			summary["with_fixture"]++
		}
	}
	return summary
}
