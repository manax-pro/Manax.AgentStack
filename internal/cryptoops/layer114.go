package cryptoops

import (
	"encoding/json"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	// EvidenceSignatureVerificationStatusVerified marks an evidence signature bridge result accepted by an external verifier.
	EvidenceSignatureVerificationStatusVerified = "verified"
	// EvidenceSignatureVerificationStatusNeedsBridge marks an evidence signature result that still needs deployment-owned verification.
	EvidenceSignatureVerificationStatusNeedsBridge = "needs_bridge"
	// EvidenceSignatureVerificationStatusRejected marks an evidence signature result that cannot be used for import.
	EvidenceSignatureVerificationStatusRejected = "rejected"
)

var (
	// sha256HexPattern matches lowercase or uppercase SHA-256 hex digests used by no-secret signature envelopes.
	sha256HexPattern = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
)

// ProviderFixtureSchemaLintReport describes provider-specific fixture shape validation for recorded request and response evidence.
type ProviderFixtureSchemaLintReport struct {
	// GeneratedAt is the UTC time when recorded fixtures were linted.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists one provider-operation fixture lint result or one provider-level missing-fixture blocker.
	Rows []ProviderFixtureSchemaLintRow `json:"rows"`
	// Summary stores compact row counters keyed by pass, warn, block, and provider totals.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level blockers, warnings, and informational observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that the linter validates redacted evidence shape and never verifies live provider eligibility.
	Explanation string `json:"explanation"`
}

// ProviderFixtureSchemaLintRow describes one provider-specific fixture schema decision.
type ProviderFixtureSchemaLintRow struct {
	// Provider is the normalized exchange, payment, wallet, or bridge provider key.
	Provider string `json:"provider"`
	// OperationKind is payment_checkout, remittance, exchange_order, withdrawal, staking_transaction, or smart_contract_call.
	OperationKind string `json:"operation_kind"`
	// FixtureID is the local recorded fixture identifier when the row represents a fixture.
	FixtureID string `json:"fixture_id,omitempty"`
	// FixtureSetID groups compatible provider request and response fixtures.
	FixtureSetID string `json:"fixture_set_id,omitempty"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// RequiredRequestFields lists provider-specific request fields required for this operation.
	RequiredRequestFields []string `json:"required_request_fields,omitempty"`
	// RequiredRequestAnyOf lists provider-specific request alternatives where at least one field must be present.
	RequiredRequestAnyOf [][]string `json:"required_request_any_of,omitempty"`
	// RequiredResponseAnyOf lists provider-specific response alternatives where at least one field should be present.
	RequiredResponseAnyOf [][]string `json:"required_response_any_of,omitempty"`
	// ObservedRequestFields lists normalized top-level and nested fields observed in the redacted request preview.
	ObservedRequestFields []string `json:"observed_request_fields,omitempty"`
	// ObservedResponseFields lists normalized top-level and nested fields observed in the redacted response preview.
	ObservedResponseFields []string `json:"observed_response_fields,omitempty"`
	// MissingRequestFields lists required request fields that were absent from the fixture.
	MissingRequestFields []string `json:"missing_request_fields,omitempty"`
	// MissingRequestAnyOf lists request alternative groups where none of the accepted fields were present.
	MissingRequestAnyOf [][]string `json:"missing_request_any_of,omitempty"`
	// MissingResponseAnyOf lists response alternative groups where none of the accepted fields were present.
	MissingResponseAnyOf [][]string `json:"missing_response_any_of,omitempty"`
	// ProviderRules summarizes provider-specific shape assumptions used by the linter.
	ProviderRules []string `json:"provider_rules,omitempty"`
	// ActivationGateRoute is the WebUI route where the operator can inspect the blocking activation decision.
	ActivationGateRoute string `json:"activation_gate_route,omitempty"`
	// Findings lists fixture-level blockers, warnings, and informational observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderMockScenarioReport describes deterministic mock scenarios for exchange-order lifecycle conformance tests.
type ProviderMockScenarioReport struct {
	// GeneratedAt is the UTC time when mock scenario coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists provider-specific scenario coverage and fixture requirements.
	Rows []ProviderMockScenarioRow `json:"rows"`
	// Summary stores compact row counters keyed by pass, warn, block, and scenario totals.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level warnings and blockers.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that mock scenarios validate local conformance only and do not emulate provider liquidity or legal eligibility.
	Explanation string `json:"explanation"`
}

// ProviderMockScenarioRow describes one provider-specific lifecycle mock scenario.
type ProviderMockScenarioRow struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// OperationKind identifies the operation family represented by the scenario.
	OperationKind string `json:"operation_kind"`
	// ScenarioID is partial_fill, cancel_replace, fee_rebate, or webhook_lifecycle.
	ScenarioID string `json:"scenario_id"`
	// Route is the deterministic local mock route for this scenario.
	Route string `json:"route"`
	// RequiredFixtureKinds lists recorded evidence families required before the scenario is considered covered.
	RequiredFixtureKinds []string `json:"required_fixture_kinds"`
	// FixtureSetIDs lists available fixture sets for the provider operation.
	FixtureSetIDs []string `json:"fixture_set_ids,omitempty"`
	// LifecycleEventIDs lists stored lifecycle events that support this scenario.
	LifecycleEventIDs []string `json:"lifecycle_event_ids,omitempty"`
	// WebhookVerificationIDs lists stored webhook-verification rows that support callback lifecycle checks.
	WebhookVerificationIDs []string `json:"webhook_verification_ids,omitempty"`
	// AcceptanceCriteria lists observable test expectations for the scenario.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Findings lists scenario-level blockers, warnings, and local observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// EvidenceSignatureVerificationRequest asks Manax to verify an evidence-pack signature envelope through no-secret metadata.
type EvidenceSignatureVerificationRequest struct {
	// Algorithm is the envelope algorithm or bridge expectation, for example external-ed25519-detached.
	Algorithm string `json:"algorithm"`
	// ContentDigestSHA256 is the evidence pack content digest that the operator claims was signed.
	ContentDigestSHA256 string `json:"content_digest_sha256"`
	// SignerReference is a non-secret env:, vault:, hardware:, or external signer reference.
	SignerReference string `json:"signer_reference,omitempty"`
	// SignatureDigestSHA256 fingerprints the externally generated detached signature without storing the raw signature.
	SignatureDigestSHA256 string `json:"signature_digest_sha256,omitempty"`
	// ExternalVerificationStatus is the result returned by deployment-owned verifier tooling.
	ExternalVerificationStatus string `json:"external_verification_status,omitempty"`
	// BridgeReference identifies the deployment-owned verifier bridge or CI job that produced the result.
	BridgeReference string `json:"bridge_reference,omitempty"`
	// Actor identifies the UI, CLI, or CI system requesting the verification.
	Actor string `json:"actor,omitempty"`
}

// EvidenceSignatureVerificationResult returns the local acceptance decision for an external evidence signature check.
type EvidenceSignatureVerificationResult struct {
	// GeneratedAt is the UTC time when the request was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Status is verified, needs_bridge, or rejected.
	Status string `json:"status"`
	// Allowed reports whether the signature evidence can be used for import or promotion decisions.
	Allowed bool `json:"allowed"`
	// ExpectedContentDigestSHA256 is the current local evidence pack digest.
	ExpectedContentDigestSHA256 string `json:"expected_content_digest_sha256"`
	// Request stores the redacted request metadata.
	Request EvidenceSignatureVerificationRequest `json:"request"`
	// Findings lists blockers, warnings, and informational observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states why raw signature material and private signing keys remain outside this process.
	Explanation string `json:"explanation"`
}

// BuildProviderFixtureSchemaLintReport validates recorded fixtures against provider-specific no-secret schema expectations.
func BuildProviderFixtureSchemaLintReport(workspace Workspace, now time.Time) ProviderFixtureSchemaLintReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ProviderFixtureSchemaLintRow, 0)
	findings := make([]PolicyFinding, 0)
	seenProviderOperation := make(map[string]struct{})
	for _, fixture := range workspace.ProviderRecordedFixtures {
		if !fixtureParticipatesInLint(fixture) {
			continue
		}
		row := buildProviderFixtureSchemaLintRow(fixture)
		rows = append(rows, row)
		findings = append(findings, row.Findings...)
		seenProviderOperation[row.Provider+"|"+row.OperationKind] = struct{}{}
	}
	for _, manifest := range LiveDirectProviderManifests() {
		provider := normalizeProvider(manifest.Provider)
		for _, operation := range manifest.OperationKinds {
			operation = strings.TrimSpace(operation)
			if _, ok := seenProviderOperation[provider+"|"+operation]; ok {
				continue
			}
			if manifest.AdapterKind != AdapterKindExchange || operation != LiveOperationExchangeOrder {
				continue
			}
			rule := providerFixtureSchemaRule(provider, operation)
			row := ProviderFixtureSchemaLintRow{Provider: provider, OperationKind: operation, Status: EvidenceStatusBlock, RequiredRequestFields: rule.RequiredRequestFields, RequiredRequestAnyOf: rule.RequiredRequestAnyOf, RequiredResponseAnyOf: rule.RequiredResponseAnyOf, ProviderRules: rule.ProviderRules, ActivationGateRoute: "/manax/deployment/activation?operation=" + operation + "&provider=" + provider, Findings: []PolicyFinding{{Severity: "blocker", Code: "provider_fixture_missing", Message: "No recorded fixture is available for provider-specific exchange-order schema linting."}}}
			rows = append(rows, row)
			findings = append(findings, row.Findings...)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			if rows[i].OperationKind == rows[j].OperationKind {
				return rows[i].FixtureID < rows[j].FixtureID
			}
			return rows[i].OperationKind < rows[j].OperationKind
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderFixtureSchemaLintReport{GeneratedAt: now, Rows: rows, Summary: summarizeFixtureSchemaLintRows(rows), Findings: dedupePolicyFindings(findings), Explanation: "The provider fixture schema linter validates redacted request and response evidence against provider-specific field expectations. It does not prove KYC status, account permissions, provider terms, liquidity, nonce correctness, or production readiness."}
}

// BuildProviderMockScenarioReport builds deterministic mock-scenario coverage for provider lifecycle tests.
func BuildProviderMockScenarioReport(workspace Workspace, now time.Time) ProviderMockScenarioReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ProviderMockScenarioRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		if manifest.AdapterKind != AdapterKindExchange || !contains(manifest.OperationKinds, LiveOperationExchangeOrder) {
			continue
		}
		provider := normalizeProvider(manifest.Provider)
		for _, scenario := range providerMockScenarioIDs() {
			row := buildProviderMockScenarioRow(workspace, provider, scenario)
			rows = append(rows, row)
			findings = append(findings, row.Findings...)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].ScenarioID < rows[j].ScenarioID
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderMockScenarioReport{GeneratedAt: now, Rows: rows, Summary: summarizeProviderMockScenarioRows(rows), Findings: dedupePolicyFindings(findings), Explanation: "Provider mock scenarios cover partial fills, cancel/replace, fee rebates, and webhook lifecycle transitions using local fixtures and lifecycle evidence. They are deterministic conformance tests, not simulations of real provider execution quality."}
}

// BuildEvidenceSignatureVerificationResult validates an external evidence-signature verdict without storing raw signatures or private keys.
func BuildEvidenceSignatureVerificationResult(pack EvidencePackReport, request EvidenceSignatureVerificationRequest, now time.Time) EvidenceSignatureVerificationResult {
	now = normalizeReportTime(now)
	request.Algorithm = bounded(strings.TrimSpace(request.Algorithm), 80)
	request.ContentDigestSHA256 = strings.ToLower(strings.TrimSpace(request.ContentDigestSHA256))
	request.SignerReference = bounded(strings.TrimSpace(request.SignerReference), 160)
	request.SignatureDigestSHA256 = strings.ToLower(strings.TrimSpace(request.SignatureDigestSHA256))
	request.ExternalVerificationStatus = strings.ToLower(strings.TrimSpace(request.ExternalVerificationStatus))
	request.BridgeReference = bounded(strings.TrimSpace(request.BridgeReference), 160)
	request.Actor = bounded(strings.TrimSpace(request.Actor), 80)
	findings := make([]PolicyFinding, 0)
	expected := strings.ToLower(strings.TrimSpace(pack.Envelope.ContentDigestSHA256))
	if expected == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "evidence_pack_digest_missing", Message: "The local evidence pack does not expose a content digest."})
	}
	if request.ContentDigestSHA256 == "" || !sha256HexPattern.MatchString(request.ContentDigestSHA256) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "content_digest_invalid", Message: "The supplied content digest is not a SHA-256 hex digest."})
	} else if expected != "" && request.ContentDigestSHA256 != expected {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "content_digest_mismatch", Message: "The supplied content digest does not match the current evidence pack."})
	}
	if request.SignatureDigestSHA256 == "" || !sha256HexPattern.MatchString(request.SignatureDigestSHA256) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "signature_digest_invalid", Message: "Only a SHA-256 digest of an external detached signature may be stored locally."})
	}
	if request.SignerReference == "" || !(strings.HasPrefix(request.SignerReference, "env:") || strings.HasPrefix(request.SignerReference, "vault:") || strings.HasPrefix(request.SignerReference, "hardware:") || strings.HasPrefix(request.SignerReference, "external:")) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "signer_reference_invalid", Message: "Signer reference must be a non-secret env:, vault:, hardware:, or external: handle."})
	}
	if request.ExternalVerificationStatus != EvidenceSignatureVerificationStatusVerified {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "external_signature_not_verified", Message: "Deployment-owned verifier did not report a verified external signature."})
	}
	status := EvidenceSignatureVerificationStatusVerified
	if hasBlocker(findings) {
		status = EvidenceSignatureVerificationStatusRejected
	} else if request.ExternalVerificationStatus != EvidenceSignatureVerificationStatusVerified {
		status = EvidenceSignatureVerificationStatusNeedsBridge
	}
	return EvidenceSignatureVerificationResult{GeneratedAt: now, Status: status, Allowed: status == EvidenceSignatureVerificationStatusVerified, ExpectedContentDigestSHA256: expected, Request: request, Findings: dedupePolicyFindings(findings), Explanation: "Manax verifies only no-secret signature metadata and an external verifier verdict. Raw detached signatures, private keys, and hardware-wallet pairing secrets must remain inside deployment-owned signer or CI tooling."}
}

// NewProviderScenarioMockHandler returns deterministic no-secret mock responses for provider lifecycle scenarios.
func NewProviderScenarioMockHandler(provider string) http.Handler {
	provider = normalizeProvider(provider)
	known := make(map[string]struct{})
	for _, scenario := range providerMockScenarioIDs() {
		known[scenario] = struct{}{}
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		segments := strings.Split(strings.Trim(request.URL.Path, "/"), "/")
		if len(segments) != 5 || segments[0] != "mock" || normalizeProvider(segments[1]) != provider || segments[2] != LiveOperationExchangeOrder || segments[3] != "scenarios" || request.Method != http.MethodPost {
			http.Error(writer, `{"error":"unknown mock scenario route"}`, http.StatusNotFound)
			return
		}
		scenario := strings.TrimSpace(segments[4])
		if _, ok := known[scenario]; !ok {
			http.Error(writer, `{"error":"unknown mock scenario"}`, http.StatusNotFound)
			return
		}
		payload, _ := json.Marshal(map[string]any{"provider": provider, "operation_kind": LiveOperationExchangeOrder, "scenario_id": scenario, "status": "accepted_mock_scenario", "no_live_execution": true, "requires_fixture_replay": true})
		writer.WriteHeader(http.StatusAccepted)
		_, _ = writer.Write(payload)
	})
}

// fixtureSchemaRule stores provider-specific field expectations for a recorded fixture.
type fixtureSchemaRule struct {
	// RequiredRequestFields lists request fields that must be present in every fixture for the rule.
	RequiredRequestFields []string
	// RequiredRequestAnyOf lists alternative request field groups where at least one field must be present.
	RequiredRequestAnyOf [][]string
	// RequiredResponseAnyOf lists alternative response field groups where at least one field should be present.
	RequiredResponseAnyOf [][]string
	// ProviderRules stores operator-facing notes explaining the provider-specific assumptions.
	ProviderRules []string
}

// buildProviderFixtureSchemaLintRow validates one fixture against provider-specific schema expectations.
func buildProviderFixtureSchemaLintRow(fixture ProviderRecordedFixtureRecord) ProviderFixtureSchemaLintRow {
	provider := normalizeProvider(fixture.Provider)
	operation := strings.TrimSpace(fixture.OperationKind)
	rule := providerFixtureSchemaRule(provider, operation)
	requestFields, requestParseFindings := extractPreviewFieldSet(fixture.RequestPreview, "request")
	responseFields, responseParseFindings := extractPreviewFieldSet(fixture.ResponsePreview, "response")
	findings := append([]PolicyFinding{}, requestParseFindings...)
	findings = append(findings, responseParseFindings...)
	missingRequired := missingFields(requestFields, rule.RequiredRequestFields)
	for _, field := range missingRequired {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "required_request_field_missing", Message: "Required provider request field is missing: " + field + "."})
	}
	missingAny := missingAnyGroups(requestFields, rule.RequiredRequestAnyOf)
	for _, group := range missingAny {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "required_request_alternative_missing", Message: "Provider request fixture must include at least one of: " + strings.Join(group, ", ") + "."})
	}
	missingResponseAny := missingAnyGroups(responseFields, rule.RequiredResponseAnyOf)
	for _, group := range missingResponseAny {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "response_evidence_alternative_missing", Message: "Provider response fixture should include at least one of: " + strings.Join(group, ", ") + "."})
	}
	status := EvidenceStatusPass
	if hasBlocker(findings) {
		status = EvidenceStatusBlock
	} else if hasWarning(findings) {
		status = EvidenceStatusWarn
	}
	return ProviderFixtureSchemaLintRow{Provider: provider, OperationKind: operation, FixtureID: fixture.ID, FixtureSetID: fixture.FixtureSetID, Status: status, RequiredRequestFields: rule.RequiredRequestFields, RequiredRequestAnyOf: rule.RequiredRequestAnyOf, RequiredResponseAnyOf: rule.RequiredResponseAnyOf, ObservedRequestFields: requestFields, ObservedResponseFields: responseFields, MissingRequestFields: missingRequired, MissingRequestAnyOf: missingAny, MissingResponseAnyOf: missingResponseAny, ProviderRules: rule.ProviderRules, ActivationGateRoute: "/manax/deployment/activation?operation=" + operation + "&provider=" + provider, Findings: dedupePolicyFindings(findings)}
}

// providerFixtureSchemaRule returns provider-specific field expectations for the fixture linter.
func providerFixtureSchemaRule(provider string, operation string) fixtureSchemaRule {
	provider = normalizeProvider(provider)
	operation = strings.TrimSpace(operation)
	if operation != LiveOperationExchangeOrder {
		return fixtureSchemaRule{RequiredRequestFields: []string{"operation_kind"}, RequiredResponseAnyOf: [][]string{{"status", "id", "reference"}}, ProviderRules: []string{"Non-exchange fixtures must at least preserve the operation family and a provider reference/status field."}}
	}
	switch provider {
	case LiveDirectProviderBinance:
		return fixtureSchemaRule{RequiredRequestFields: []string{"symbol", "side", "type"}, RequiredRequestAnyOf: [][]string{{"quantity", "quoteorderqty"}}, RequiredResponseAnyOf: [][]string{{"orderid", "clientorderid", "status"}}, ProviderRules: []string{"Binance Spot order fixtures should preserve symbol, side, type, and either base quantity or quote order quantity."}}
	case LiveDirectProviderKraken:
		return fixtureSchemaRule{RequiredRequestFields: []string{"pair", "type", "ordertype"}, RequiredRequestAnyOf: [][]string{{"volume", "volumequote"}}, RequiredResponseAnyOf: [][]string{{"txid", "status", "result"}}, ProviderRules: []string{"Kraken AddOrder fixtures should preserve pair, side type, ordertype, and volume-like sizing."}}
	case LiveDirectProviderKuCoin:
		return fixtureSchemaRule{RequiredRequestFields: []string{"symbol", "side", "type"}, RequiredRequestAnyOf: [][]string{{"size", "funds"}}, RequiredResponseAnyOf: [][]string{{"orderid", "clientoid", "code"}}, ProviderRules: []string{"KuCoin order fixtures should preserve symbol, side, type, and either size or funds."}}
	case LiveDirectProviderBybit:
		return fixtureSchemaRule{RequiredRequestFields: []string{"category", "symbol", "side", "ordertype"}, RequiredRequestAnyOf: [][]string{{"qty"}}, RequiredResponseAnyOf: [][]string{{"orderid", "orderlinkid", "retcode"}}, ProviderRules: []string{"Bybit V5 fixtures should preserve category, symbol, side, orderType, and qty."}}
	case LiveDirectProviderBitget:
		return fixtureSchemaRule{RequiredRequestFields: []string{"symbol", "side", "ordertype"}, RequiredRequestAnyOf: [][]string{{"size"}}, RequiredResponseAnyOf: [][]string{{"orderid", "clientoid", "code"}}, ProviderRules: []string{"Bitget V2 fixtures should preserve symbol, side, orderType, and size."}}
	case LiveDirectProviderCryptoCom:
		return fixtureSchemaRule{RequiredRequestFields: []string{"instrumentname", "side", "type"}, RequiredRequestAnyOf: [][]string{{"quantity", "notional"}}, RequiredResponseAnyOf: [][]string{{"id", "orderid", "code"}}, ProviderRules: []string{"Crypto.com fixtures should preserve instrument_name, side, type, and quantity or notional."}}
	case LiveDirectProviderBitfinex:
		return fixtureSchemaRule{RequiredRequestFields: []string{"symbol", "type", "amount"}, RequiredRequestAnyOf: [][]string{{"price", "flags", "cid"}}, RequiredResponseAnyOf: [][]string{{"id", "status", "notifyinfo"}}, ProviderRules: []string{"Bitfinex REST v2 fixtures should preserve symbol, type, amount, and at least one order option or client id field."}}
	case LiveDirectProviderHTX:
		return fixtureSchemaRule{RequiredRequestFields: []string{"accountid", "symbol", "type", "amount"}, RequiredRequestAnyOf: [][]string{{"price", "clientorderid"}}, RequiredResponseAnyOf: [][]string{{"id", "status", "data"}}, ProviderRules: []string{"HTX/Huobi fixtures should preserve account-id, symbol, type, amount, and a price or client order id signal."}}
	case LiveDirectProviderUpbit:
		return fixtureSchemaRule{RequiredRequestFields: []string{"market", "side", "ordtype"}, RequiredRequestAnyOf: [][]string{{"volume", "price"}}, RequiredResponseAnyOf: [][]string{{"uuid", "state", "identifier"}}, ProviderRules: []string{"Upbit fixtures should preserve market, side, ord_type, and volume or price according to order semantics."}}
	default:
		return fixtureSchemaRule{RequiredRequestFields: []string{"symbol", "side"}, RequiredRequestAnyOf: [][]string{{"quantity", "amount", "size", "volume", "qty"}}, RequiredResponseAnyOf: [][]string{{"id", "orderid", "status"}}, ProviderRules: []string{"Generic exchange fixtures should preserve symbol, side, a size field, and a provider order/status reference."}}
	}
}

// buildProviderMockScenarioRow creates one provider/scenario coverage row.
func buildProviderMockScenarioRow(workspace Workspace, provider string, scenario string) ProviderMockScenarioRow {
	fixtureIDs := fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, LiveOperationExchangeOrder)
	lifecycleIDs := lifecycleEventIDsForScenario(workspace.ProviderLifecycleEvents, provider, scenario)
	webhookIDs := webhookVerificationIDsForProvider(workspace.ProviderWebhookVerifications, provider)
	findings := make([]PolicyFinding, 0)
	if len(fixtureIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "scenario_fixture_missing", Message: "Mock scenario requires at least one recorded exchange_order fixture set for this provider."})
	}
	if scenario == "webhook_lifecycle" && len(webhookIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "webhook_verification_missing", Message: "Webhook lifecycle scenario requires provider webhook verification evidence."})
	}
	if scenario != "webhook_lifecycle" && len(lifecycleIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "lifecycle_event_missing", Message: "No provider lifecycle event currently supports this scenario."})
	}
	status := EvidenceStatusPass
	if hasBlocker(findings) {
		status = EvidenceStatusBlock
	} else if hasWarning(findings) {
		status = EvidenceStatusWarn
	}
	return ProviderMockScenarioRow{Provider: provider, OperationKind: LiveOperationExchangeOrder, ScenarioID: scenario, Route: "/mock/" + provider + "/" + LiveOperationExchangeOrder + "/scenarios/" + scenario, RequiredFixtureKinds: requiredFixtureKindsForScenario(scenario), FixtureSetIDs: fixtureIDs, LifecycleEventIDs: lifecycleIDs, WebhookVerificationIDs: webhookIDs, AcceptanceCriteria: acceptanceCriteriaForScenario(scenario), Status: status, Findings: findings}
}

// extractPreviewFieldSet parses a redacted JSON preview and returns normalized field names.
func extractPreviewFieldSet(preview string, label string) ([]string, []PolicyFinding) {
	preview = strings.TrimSpace(preview)
	if preview == "" {
		return nil, []PolicyFinding{{Severity: "blocker", Code: label + "_preview_missing", Message: "Fixture " + label + " preview is empty."}}
	}
	var value any
	if err := json.Unmarshal([]byte(preview), &value); err != nil {
		return nil, []PolicyFinding{{Severity: "warning", Code: label + "_preview_not_json", Message: "Fixture " + label + " preview is not valid JSON; schema lint fell back to missing-field findings."}}
	}
	fields := make([]string, 0)
	collectNormalizedJSONFields(value, &fields)
	return uniqueSortedStrings(fields), nil
}

// collectNormalizedJSONFields recursively records normalized JSON field names from maps and arrays.
func collectNormalizedJSONFields(value any, fields *[]string) {
	switch typed := value.(type) {
	case map[string]any:
		for key, nested := range typed {
			*fields = append(*fields, normalizeSchemaFieldName(key))
			collectNormalizedJSONFields(nested, fields)
		}
	case []any:
		for _, nested := range typed {
			collectNormalizedJSONFields(nested, fields)
		}
	}
}

// normalizeSchemaFieldName lowers provider field names and removes separators so camelCase and snake_case compare consistently.
func normalizeSchemaFieldName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "_", "")
	value = strings.ReplaceAll(value, "-", "")
	value = strings.ReplaceAll(value, ".", "")
	return value
}

// missingFields returns required fields that do not appear in the observed field set.
func missingFields(observed []string, required []string) []string {
	set := make(map[string]struct{}, len(observed))
	for _, field := range observed {
		set[normalizeSchemaFieldName(field)] = struct{}{}
	}
	missing := make([]string, 0)
	for _, field := range required {
		field = normalizeSchemaFieldName(field)
		if _, ok := set[field]; !ok {
			missing = append(missing, field)
		}
	}
	return uniqueSortedStrings(missing)
}

// missingAnyGroups returns alternative groups where none of the accepted fields were observed.
func missingAnyGroups(observed []string, groups [][]string) [][]string {
	set := make(map[string]struct{}, len(observed))
	for _, field := range observed {
		set[normalizeSchemaFieldName(field)] = struct{}{}
	}
	missing := make([][]string, 0)
	for _, group := range groups {
		matched := false
		normalized := make([]string, 0, len(group))
		for _, field := range group {
			field = normalizeSchemaFieldName(field)
			normalized = append(normalized, field)
			if _, ok := set[field]; ok {
				matched = true
			}
		}
		if !matched {
			missing = append(missing, uniqueSortedStrings(normalized))
		}
	}
	return missing
}

// fixtureParticipatesInLint reports whether a recorded fixture status is eligible for conformance linting.
func fixtureParticipatesInLint(fixture ProviderRecordedFixtureRecord) bool {
	status := strings.ToLower(strings.TrimSpace(fixture.Status))
	return status == "" || status == "active" || status == "accepted" || status == "passed" || status == "needs_review"
}

// providerMockScenarioIDs lists the lifecycle mock scenarios required for exchange-order conformance.
func providerMockScenarioIDs() []string {
	return []string{"cancel_replace", "fee_rebate", "partial_fill", "webhook_lifecycle"}
}

// requiredFixtureKindsForScenario lists evidence families expected before a scenario should pass.
func requiredFixtureKindsForScenario(scenario string) []string {
	switch scenario {
	case "partial_fill":
		return []string{"exchange_order_request", "partial_fill_lifecycle", "fee_snapshot"}
	case "cancel_replace":
		return []string{"exchange_order_request", "cancel_lifecycle", "replace_lifecycle"}
	case "fee_rebate":
		return []string{"fill_lifecycle", "maker_taker_fee", "rebate_or_discount"}
	case "webhook_lifecycle":
		return []string{"webhook_signature_verification", "provider_callback_payload", "idempotency_or_event_id"}
	default:
		return []string{"exchange_order_fixture"}
	}
}

// acceptanceCriteriaForScenario lists deterministic pass conditions for a mock scenario.
func acceptanceCriteriaForScenario(scenario string) []string {
	switch scenario {
	case "partial_fill":
		return []string{"mock returns accepted partial fill status", "reconciliation preserves remaining quantity", "fee row is linked to the fill"}
	case "cancel_replace":
		return []string{"mock returns cancel acknowledgement", "replacement order keeps the original correlation id", "ledger prevents duplicate open exposure"}
	case "fee_rebate":
		return []string{"mock exposes maker/taker fee and rebate fields", "PnL attribution applies fee asset consistently", "cost-basis export remains deterministic"}
	case "webhook_lifecycle":
		return []string{"webhook verifier fixture passes", "duplicate event id is idempotent", "signature failure remains blocked"}
	default:
		return []string{"scenario route returns accepted_mock_scenario", "no live provider network calls occur"}
	}
}

// lifecycleEventIDsForScenario returns lifecycle rows that can support a provider mock scenario.
func lifecycleEventIDsForScenario(events []ProviderLifecycleEventRecord, provider string, scenario string) []string {
	provider = normalizeProvider(provider)
	ids := make([]string, 0)
	for _, event := range events {
		if normalizeProvider(event.Provider) != provider {
			continue
		}
		kind := strings.ToLower(event.EventKind + " " + event.EventType + " " + event.Status + " " + event.PayloadPreview)
		switch scenario {
		case "partial_fill":
			if strings.Contains(kind, "partial") || strings.Contains(kind, "fill") {
				ids = append(ids, firstNonEmptyString(event.ID, event.ExternalReference))
			}
		case "cancel_replace":
			if strings.Contains(kind, "cancel") || strings.Contains(kind, "replace") {
				ids = append(ids, firstNonEmptyString(event.ID, event.ExternalReference))
			}
		case "fee_rebate":
			if strings.Contains(kind, "fee") || strings.Contains(kind, "rebate") || strings.Contains(kind, "fill") {
				ids = append(ids, firstNonEmptyString(event.ID, event.ExternalReference))
			}
		case "webhook_lifecycle":
			if event.EventKind == "webhook" || event.SignatureVerified {
				ids = append(ids, firstNonEmptyString(event.ID, event.ExternalReference))
			}
		}
	}
	return uniqueSortedStrings(ids)
}

// webhookVerificationIDsForProvider returns stored webhook verifier rows for one provider.
func webhookVerificationIDsForProvider(verifications []ProviderWebhookVerificationRecord, provider string) []string {
	provider = normalizeProvider(provider)
	ids := make([]string, 0)
	for _, verification := range verifications {
		if normalizeProvider(verification.Provider) != provider {
			continue
		}
		if verification.Verified {
			ids = append(ids, firstNonEmptyString(verification.ID, verification.EventType))
		}
	}
	return uniqueSortedStrings(ids)
}

// hasWarning reports whether findings include at least one warning.
func hasWarning(findings []PolicyFinding) bool {
	for _, finding := range findings {
		if finding.Severity == "warning" {
			return true
		}
	}
	return false
}

// summarizeFixtureSchemaLintRows builds compact counters for fixture schema lint results.
func summarizeFixtureSchemaLintRows(rows []ProviderFixtureSchemaLintRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	providers := make(map[string]struct{})
	for _, row := range rows {
		summary[row.Status]++
		providers[row.Provider] = struct{}{}
	}
	summary["providers"] = len(providers)
	return summary
}

// summarizeProviderMockScenarioRows builds compact counters for mock scenario coverage results.
func summarizeProviderMockScenarioRows(rows []ProviderMockScenarioRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	providers := make(map[string]struct{})
	for _, row := range rows {
		summary[row.Status]++
		providers[row.Provider] = struct{}{}
	}
	summary["providers"] = len(providers)
	return summary
}
