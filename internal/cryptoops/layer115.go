package cryptoops

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// EvidencePackImportModeReviewOnly accepts unsigned or stale packs only for manual review and never for promotion.
	EvidencePackImportModeReviewOnly = "review_only"
	// EvidencePackImportModePromote requires a verified external signature and non-stale evidence metadata.
	EvidencePackImportModePromote = "promote"
	// EvidencePackImportMaxAge is the default evidence freshness window for promotion decisions.
	EvidencePackImportMaxAge = 24 * time.Hour
)

// ProviderSchemaPackRecord stores a deployment-reviewed provider schema version without provider credentials.
type ProviderSchemaPackRecord struct {
	// ID is the stable local schema-pack identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the schema-pack record was created.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// UpdatedAt is the UTC time when the schema-pack record was last modified.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// Provider identifies the exchange, payment processor, wallet bridge, or communications provider.
	Provider string `json:"provider"`
	// OperationKind identifies the live operation covered by the schema pack.
	OperationKind string `json:"operation_kind"`
	// APIFamily is the provider-specific API family, for example spot_rest or orders_v2.
	APIFamily string `json:"api_family"`
	// APIVersion is the provider-specific API version or deployment-owned compatibility label.
	APIVersion string `json:"api_version"`
	// FixtureSetID links this schema pack to recorded redacted provider fixtures.
	FixtureSetID string `json:"fixture_set_id,omitempty"`
	// CanonicalRuleDigestSHA256 fingerprints the local field expectations used by the conformance linter.
	CanonicalRuleDigestSHA256 string `json:"canonical_rule_digest_sha256,omitempty"`
	// FixtureSchemaDigestSHA256 fingerprints the reviewed fixture-derived request and response schema.
	FixtureSchemaDigestSHA256 string `json:"fixture_schema_digest_sha256,omitempty"`
	// Status is active, needs_review, expired, rejected, or archived.
	Status string `json:"status"`
	// ReviewedByReference is a non-secret operator, CI, or ticket reference for the review.
	ReviewedByReference string `json:"reviewed_by_reference,omitempty"`
	// ReviewSignatureDigestSHA256 fingerprints a deployment-owned review signature without storing raw signature material.
	ReviewSignatureDigestSHA256 string `json:"review_signature_digest_sha256,omitempty"`
	// EffectiveFrom is the first UTC time when the schema pack may be used for activation evidence.
	EffectiveFrom time.Time `json:"effective_from,omitempty"`
	// ExpiresAt is the UTC expiration time after which the schema pack must be reviewed again.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// Notes stores bounded no-secret review context.
	Notes string `json:"notes,omitempty"`
}

// ProviderTermsRegionPackRecord stores deployment-owned provider terms, region, KYC, sanctions, and restricted-use evidence.
type ProviderTermsRegionPackRecord struct {
	// ID is the stable local terms-region pack identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this terms-region pack was created.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// UpdatedAt is the UTC time when this terms-region pack was last modified.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// Provider identifies the payment, exchange, remittance, or signer provider.
	Provider string `json:"provider"`
	// OperationKinds lists operation kinds covered by this pack.
	OperationKinds []string `json:"operation_kinds"`
	// Regions lists ISO-like deployment region labels covered by this pack.
	Regions []string `json:"regions"`
	// RestrictedMerchantCategories lists adult, casino, gambling, betting, or other restricted categories explicitly reviewed.
	RestrictedMerchantCategories []string `json:"restricted_merchant_categories,omitempty"`
	// TermsReference is a non-secret contract, ticket, URL slug, or document reference for provider terms.
	TermsReference string `json:"terms_reference,omitempty"`
	// RegionPolicyReference is a non-secret reference to the deployment region policy.
	RegionPolicyReference string `json:"region_policy_reference,omitempty"`
	// KYCPolicyReference is a non-secret reference to the deployment KYC policy.
	KYCPolicyReference string `json:"kyc_policy_reference,omitempty"`
	// SanctionsPolicyReference is a non-secret reference to the sanctions-screening policy.
	SanctionsPolicyReference string `json:"sanctions_policy_reference,omitempty"`
	// MerchantCategoryPolicyReference is a non-secret reference to restricted merchant-category handling.
	MerchantCategoryPolicyReference string `json:"merchant_category_policy_reference,omitempty"`
	// CustodyPolicyReference is a non-secret reference to custody, signer, wallet, withdrawal, and liability boundaries.
	CustodyPolicyReference string `json:"custody_policy_reference,omitempty"`
	// Status is active, needs_review, expired, rejected, or archived.
	Status string `json:"status"`
	// ReviewedByReference is a non-secret operator, CI, or ticket reference for the latest review.
	ReviewedByReference string `json:"reviewed_by_reference,omitempty"`
	// ReviewSignatureDigestSHA256 fingerprints a deployment-owned review signature without storing raw signature material.
	ReviewSignatureDigestSHA256 string `json:"review_signature_digest_sha256,omitempty"`
	// EffectiveFrom is the first UTC time when this pack may support activation evidence.
	EffectiveFrom time.Time `json:"effective_from,omitempty"`
	// ExpiresAt is the UTC expiration time after which the pack must be reviewed again.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// Notes stores bounded no-secret review context.
	Notes string `json:"notes,omitempty"`
}

// ProviderSchemaRegistryReport describes versioned provider schema-pack coverage by API family and operation.
type ProviderSchemaRegistryReport struct {
	// GeneratedAt is the UTC time when schema registry coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists provider-operation schema version coverage.
	Rows []ProviderSchemaRegistryRow `json:"rows"`
	// Summary stores compact counters by status, provider, and API family.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level schema registry blockers and warnings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that schema packs are deployment evidence and not live provider permission.
	Explanation string `json:"explanation"`
}

// ProviderSchemaRegistryRow links one provider-operation to fixture lint and versioned schema evidence.
type ProviderSchemaRegistryRow struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationKind is the live operation covered by the row.
	OperationKind string `json:"operation_kind"`
	// APIFamily is the expected provider API family.
	APIFamily string `json:"api_family"`
	// APIVersion is the expected provider API version or compatibility label.
	APIVersion string `json:"api_version"`
	// RequiredRequestFields lists mandatory request fields from the local schema rule.
	RequiredRequestFields []string `json:"required_request_fields,omitempty"`
	// RequiredRequestAnyOf lists alternative request field groups accepted by the local schema rule.
	RequiredRequestAnyOf [][]string `json:"required_request_any_of,omitempty"`
	// RequiredResponseAnyOf lists alternative response field groups accepted by the local schema rule.
	RequiredResponseAnyOf [][]string `json:"required_response_any_of,omitempty"`
	// CanonicalRuleDigestSHA256 fingerprints the expected local schema rule.
	CanonicalRuleDigestSHA256 string `json:"canonical_rule_digest_sha256"`
	// SchemaPackIDs lists matching deployment-reviewed schema packs.
	SchemaPackIDs []string `json:"schema_pack_ids,omitempty"`
	// FixtureSetIDs lists matching redacted fixture sets.
	FixtureSetIDs []string `json:"fixture_set_ids,omitempty"`
	// ReviewSignatureDigests lists non-secret review-signature digests available for matching schema packs.
	ReviewSignatureDigests []string `json:"review_signature_digests,omitempty"`
	// ActivationGateRoute is the UI route where blocking operation gates can be inspected.
	ActivationGateRoute string `json:"activation_gate_route"`
	// Status is pass, warn, or block for this schema registry row.
	Status string `json:"status"`
	// Findings lists row-level blockers, warnings, and observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// MockReplayTranscriptReport describes deterministic replay transcripts and lifecycle diffs for provider mocks.
type MockReplayTranscriptReport struct {
	// GeneratedAt is the UTC time when mock replay transcript coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists provider-scenario replay transcript rows.
	Rows []MockReplayTranscriptRow `json:"rows"`
	// Summary stores compact status and transition counters.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level replay transcript warnings and blockers.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that replay transcripts verify local lifecycle determinism only.
	Explanation string `json:"explanation"`
}

// MockReplayTranscriptRow compares expected mock lifecycle transitions to observed no-secret events.
type MockReplayTranscriptRow struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// ScenarioID is partial_fill, cancel_replace, fee_rebate, or webhook_lifecycle.
	ScenarioID string `json:"scenario_id"`
	// TranscriptID is the stable deterministic transcript identifier.
	TranscriptID string `json:"transcript_id"`
	// ExpectedTransitions lists canonical lifecycle states expected for this scenario.
	ExpectedTransitions []string `json:"expected_transitions"`
	// ObservedTransitions lists lifecycle states derived from stored events and verifier evidence.
	ObservedTransitions []string `json:"observed_transitions,omitempty"`
	// MissingTransitions lists expected states not supported by stored evidence.
	MissingTransitions []string `json:"missing_transitions,omitempty"`
	// UnexpectedTransitions lists observed states outside the deterministic scenario model.
	UnexpectedTransitions []string `json:"unexpected_transitions,omitempty"`
	// FixtureSetIDs lists matching fixture sets used by the replay model.
	FixtureSetIDs []string `json:"fixture_set_ids,omitempty"`
	// LifecycleEventIDs lists stored lifecycle events that contributed to the observed transcript.
	LifecycleEventIDs []string `json:"lifecycle_event_ids,omitempty"`
	// WebhookVerificationIDs lists stored webhook verification rows used by webhook lifecycle scenarios.
	WebhookVerificationIDs []string `json:"webhook_verification_ids,omitempty"`
	// DeterministicDiff describes the lifecycle diff in a compact operator-facing form.
	DeterministicDiff string `json:"deterministic_diff"`
	// Status is pass, warn, or block.
	Status string `json:"status"`
	// Findings lists replay transcript blockers, warnings, and observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// EvidencePackImportGateSpec describes the no-secret import gate used before promoting evidence packs.
type EvidencePackImportGateSpec struct {
	// Route is the API route that evaluates import requests.
	Route string `json:"route"`
	// Method is the HTTP method used by the route.
	Method string `json:"method"`
	// RequiredFields lists request fields required for promote mode.
	RequiredFields []string `json:"required_fields"`
	// SupportedModes lists review_only and promote import modes.
	SupportedModes []string `json:"supported_modes"`
	// MaxPromoteAge describes the freshness window used by the promotion gate.
	MaxPromoteAge string `json:"max_promote_age"`
	// AcceptanceCriteria lists objective pass/fail criteria.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// Boundary explains why the gate evaluates metadata rather than importing secrets or raw signatures.
	Boundary string `json:"boundary"`
}

// EvidencePackImportGateRequest asks Manax to evaluate whether an evidence pack can be imported or promoted.
type EvidencePackImportGateRequest struct {
	// Mode is review_only or promote.
	Mode string `json:"mode"`
	// ContentDigestSHA256 is the evidence pack content digest claimed by the import candidate.
	ContentDigestSHA256 string `json:"content_digest_sha256"`
	// EvidencePackGeneratedAt is the candidate pack generation time when supplied by deployment tooling.
	EvidencePackGeneratedAt time.Time `json:"evidence_pack_generated_at,omitempty"`
	// SourceReference identifies the no-secret artifact, CI run, bucket object, or operator ticket that supplied the pack.
	SourceReference string `json:"source_reference,omitempty"`
	// SignatureVerification contains no-secret external verifier metadata for the candidate pack.
	SignatureVerification EvidenceSignatureVerificationRequest `json:"signature_verification"`
	// Actor identifies the UI, CLI, or CI system requesting the import decision.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret import rationale.
	Note string `json:"note,omitempty"`
}

// EvidencePackImportGateResult returns the local import or promotion decision for an evidence pack.
type EvidencePackImportGateResult struct {
	// GeneratedAt is the UTC time when the request was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Status is review_only, accepted, or rejected.
	Status string `json:"status"`
	// ReviewAllowed reports whether the pack may be opened for manual review.
	ReviewAllowed bool `json:"review_allowed"`
	// PromoteAllowed reports whether the pack may be promoted as activation evidence.
	PromoteAllowed bool `json:"promote_allowed"`
	// ExpectedContentDigestSHA256 is the current local evidence pack digest.
	ExpectedContentDigestSHA256 string `json:"expected_content_digest_sha256"`
	// Request stores the normalized no-secret import request.
	Request EvidencePackImportGateRequest `json:"request"`
	// SignatureVerification stores the local evaluation of the external verifier metadata.
	SignatureVerification EvidenceSignatureVerificationResult `json:"signature_verification"`
	// Findings lists blockers, warnings, and informational observations.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states the no-secret import boundary.
	Explanation string `json:"explanation"`
}

// ProviderTermsRegionPackReport describes deployment-owned terms and region-policy coverage by provider and operation.
type ProviderTermsRegionPackReport struct {
	// GeneratedAt is the UTC time when terms and region coverage was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists provider-operation terms and region evidence rows.
	Rows []ProviderTermsRegionPackRow `json:"rows"`
	// Summary stores compact status, provider, and risk counters.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level terms and region policy gaps.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation states that deployment packs must be reviewed outside generic code generation.
	Explanation string `json:"explanation"`
}

// ProviderTermsRegionPackRow links one provider operation to reviewed terms, region, KYC, sanctions, and custody evidence.
type ProviderTermsRegionPackRow struct {
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// OperationKind is the live operation covered by the row.
	OperationKind string `json:"operation_kind"`
	// PackIDs lists matching deployment-owned terms-region pack identifiers.
	PackIDs []string `json:"pack_ids,omitempty"`
	// Regions lists regions covered by matching packs.
	Regions []string `json:"regions,omitempty"`
	// RestrictedMerchantCategories lists restricted merchant categories explicitly covered by matching packs.
	RestrictedMerchantCategories []string `json:"restricted_merchant_categories,omitempty"`
	// TermsReferences lists non-secret terms references present in matching packs.
	TermsReferences []string `json:"terms_references,omitempty"`
	// PolicyReferences lists KYC, region, sanctions, merchant-category, and custody policy references.
	PolicyReferences []string `json:"policy_references,omitempty"`
	// ReviewSignatureDigests lists non-secret review-signature digests for matching packs.
	ReviewSignatureDigests []string `json:"review_signature_digests,omitempty"`
	// ExpiresAt stores the earliest matching pack expiration time.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// ActivationGateRoute is the UI route where the corresponding live operation can be inspected.
	ActivationGateRoute string `json:"activation_gate_route"`
	// Status is pass, warn, or block for this terms-region row.
	Status string `json:"status"`
	// Findings lists terms, region, KYC, sanctions, merchant-category, custody, and review gaps.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// BuildVersionedProviderSchemaRegistryReport evaluates provider schema version coverage against recorded fixture evidence.
func BuildVersionedProviderSchemaRegistryReport(workspace Workspace, now time.Time) ProviderSchemaRegistryReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ProviderSchemaRegistryRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		provider := normalizeProvider(manifest.Provider)
		for _, operation := range manifest.OperationKinds {
			operation = strings.TrimSpace(operation)
			row := buildProviderSchemaRegistryRow(workspace, provider, operation, now)
			rows = append(rows, row)
			findings = append(findings, row.Findings...)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].OperationKind < rows[j].OperationKind
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderSchemaRegistryReport{GeneratedAt: now, Rows: rows, Summary: summarizeProviderSchemaRegistryRows(rows), Findings: dedupePolicyFindings(findings), Explanation: "The versioned schema registry ties provider API family/version labels to redacted fixture sets and local linter rules. It is drift-control evidence only and does not prove provider terms, KYC, regional eligibility, account permissions, or live execution safety."}
}

// BuildMockReplayTranscriptReport evaluates deterministic provider mock transcripts and lifecycle diffs.
func BuildMockReplayTranscriptReport(workspace Workspace, now time.Time) MockReplayTranscriptReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]MockReplayTranscriptRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		if manifest.AdapterKind != AdapterKindExchange || !contains(manifest.OperationKinds, LiveOperationExchangeOrder) {
			continue
		}
		provider := normalizeProvider(manifest.Provider)
		for _, scenario := range providerMockScenarioIDs() {
			row := buildMockReplayTranscriptRow(workspace, provider, scenario)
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
	return MockReplayTranscriptReport{GeneratedAt: now, Rows: rows, Summary: summarizeMockReplayTranscriptRows(rows), Findings: dedupePolicyFindings(findings), Explanation: "Mock replay transcripts compare deterministic expected lifecycle transitions to no-secret stored fixtures, lifecycle events, and webhook verifier evidence. They validate local control-plane determinism only and do not emulate market liquidity, provider account eligibility, or legal permission."}
}

// BuildEvidencePackImportGateSpec returns the API contract for signed evidence-pack import decisions.
func BuildEvidencePackImportGateSpec() EvidencePackImportGateSpec {
	return EvidencePackImportGateSpec{Route: "/manax/api/deployment/evidence-pack-import-gate", Method: "POST", RequiredFields: []string{"mode", "content_digest_sha256", "signature_verification.algorithm", "signature_verification.signature_digest_sha256", "signature_verification.signer_reference", "signature_verification.external_verification_status"}, SupportedModes: []string{EvidencePackImportModeReviewOnly, EvidencePackImportModePromote}, MaxPromoteAge: EvidencePackImportMaxAge.String(), AcceptanceCriteria: []string{"review_only mode may open unsigned or stale packs for manual inspection but cannot promote them", "promote mode requires the candidate content digest to match the current hash-chain digest", "promote mode requires valid external signature verifier metadata", "promote mode requires candidate generation time within the freshness window", "raw signatures, private signing keys, provider secrets, and wallet secrets are not accepted"}, Boundary: "The import gate evaluates evidence-pack digests and external verifier metadata. It intentionally does not import raw secret material, detached signature bodies, private keys, provider credentials, Telegram sessions, SMTP passwords, card data, or wallet seeds."}
}

// BuildEvidencePackImportGateResult evaluates whether a candidate evidence pack may be reviewed or promoted.
func BuildEvidencePackImportGateResult(pack EvidencePackReport, request EvidencePackImportGateRequest, now time.Time) EvidencePackImportGateResult {
	now = normalizeReportTime(now)
	request.Mode = normalizeEvidencePackImportMode(request.Mode)
	request.ContentDigestSHA256 = strings.ToLower(strings.TrimSpace(request.ContentDigestSHA256))
	request.SourceReference = bounded(strings.TrimSpace(request.SourceReference), 180)
	request.Actor = bounded(strings.TrimSpace(request.Actor), 80)
	request.Note = bounded(strings.TrimSpace(request.Note), 500)
	if strings.TrimSpace(request.SignatureVerification.ContentDigestSHA256) == "" {
		request.SignatureVerification.ContentDigestSHA256 = request.ContentDigestSHA256
	}
	signature := BuildEvidenceSignatureVerificationResult(pack, request.SignatureVerification, now)
	findings := make([]PolicyFinding, 0, len(signature.Findings)+4)
	findings = append(findings, signature.Findings...)
	expectedDigest := strings.ToLower(strings.TrimSpace(pack.Envelope.ContentDigestSHA256))
	if request.ContentDigestSHA256 == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "import_content_digest_required", Message: "Evidence-pack import requires content_digest_sha256."})
	} else if request.ContentDigestSHA256 != expectedDigest {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "import_content_digest_mismatch", Message: "Candidate evidence pack digest does not match the current local hash-chain digest."})
	}
	if request.EvidencePackGeneratedAt.IsZero() {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "import_generated_at_missing", Message: "Candidate evidence pack generation time is missing; promote mode requires freshness evidence."})
	} else if now.Sub(request.EvidencePackGeneratedAt.UTC()) > EvidencePackImportMaxAge {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "import_pack_stale", Message: "Candidate evidence pack is older than the promotion freshness window."})
	} else if request.EvidencePackGeneratedAt.After(now.Add(5 * time.Minute)) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "import_pack_from_future", Message: "Candidate evidence pack generation time is in the future."})
	}
	if request.SourceReference == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "import_source_reference_missing", Message: "No source_reference identifies the CI run, artifact, ticket, or operator review that supplied the candidate pack."})
	}
	promoteAllowed := request.Mode == EvidencePackImportModePromote && signature.Allowed && !hasBlocker(findings)
	status := "rejected"
	if promoteAllowed {
		status = "accepted"
	} else if request.Mode == EvidencePackImportModeReviewOnly {
		status = EvidencePackImportModeReviewOnly
	}
	return EvidencePackImportGateResult{GeneratedAt: now, Status: status, ReviewAllowed: true, PromoteAllowed: promoteAllowed, ExpectedContentDigestSHA256: expectedDigest, Request: request, SignatureVerification: signature, Findings: dedupePolicyFindings(findings), Explanation: "The signed evidence-pack import gate permits manual review for unsigned or stale packs but requires matching digest, fresh timestamp, and external verifier acceptance before promotion. It does not store raw signatures, signing keys, provider credentials, wallet secrets, or session material."}
}

// BuildProviderTermsRegionPackReport evaluates deployment-owned terms, region, KYC, sanctions, merchant-category, and custody coverage.
func BuildProviderTermsRegionPackReport(workspace Workspace, now time.Time) ProviderTermsRegionPackReport {
	workspace.ensure()
	now = normalizeReportTime(now)
	rows := make([]ProviderTermsRegionPackRow, 0)
	findings := make([]PolicyFinding, 0)
	for _, manifest := range LiveDirectProviderManifests() {
		provider := normalizeProvider(manifest.Provider)
		for _, operation := range manifest.OperationKinds {
			row := buildProviderTermsRegionPackRow(workspace, provider, strings.TrimSpace(operation), now)
			rows = append(rows, row)
			findings = append(findings, row.Findings...)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Provider == rows[j].Provider {
			return rows[i].OperationKind < rows[j].OperationKind
		}
		return rows[i].Provider < rows[j].Provider
	})
	return ProviderTermsRegionPackReport{GeneratedAt: now, Rows: rows, Summary: summarizeProviderTermsRegionRows(rows), Findings: dedupePolicyFindings(findings), Explanation: "Provider terms/region packs are deployment-owned evidence for KYC, region, sanctions, restricted merchant categories, custody, fee, withdrawal, and responsibility review. Generic code cannot infer those permissions from connector support or fixture schema conformance."}
}

// buildProviderSchemaRegistryRow creates one versioned schema coverage row for a provider operation.
func buildProviderSchemaRegistryRow(workspace Workspace, provider string, operation string, now time.Time) ProviderSchemaRegistryRow {
	rule := providerFixtureSchemaRule(provider, operation)
	apiFamily, apiVersion := providerAPIFamilyVersion(provider, operation)
	canonicalDigest := digestStrings(provider, operation, apiFamily, apiVersion, strings.Join(rule.RequiredRequestFields, ","), fmt.Sprint(rule.RequiredRequestAnyOf), fmt.Sprint(rule.RequiredResponseAnyOf))
	fixtureSetIDs := fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, operation)
	packs := matchingProviderSchemaPacks(workspace.ProviderSchemaPacks, provider, operation)
	packIDs := make([]string, 0, len(packs))
	signatures := make([]string, 0, len(packs))
	findings := make([]PolicyFinding, 0)
	if len(fixtureSetIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_registry_fixture_missing", Message: "Versioned schema registry requires at least one redacted fixture set for this provider operation."})
	}
	if len(packs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_pack_missing", Message: "No deployment-reviewed schema pack covers this provider operation and API family."})
	}
	for _, pack := range packs {
		packIDs = append(packIDs, firstNonEmptyString(pack.ID, stableID("schema_pack", provider, operation, pack.APIFamily, pack.APIVersion)))
		if strings.TrimSpace(pack.ReviewSignatureDigestSHA256) != "" {
			signatures = append(signatures, pack.ReviewSignatureDigestSHA256)
		}
		findings = append(findings, evaluateSchemaPack(pack, canonicalDigest, fixtureSetIDs, now)...)
	}
	status := EvidenceStatusPass
	if hasBlocker(findings) {
		status = EvidenceStatusBlock
	} else if hasWarning(findings) {
		status = EvidenceStatusWarn
	}
	return ProviderSchemaRegistryRow{Provider: provider, OperationKind: operation, APIFamily: apiFamily, APIVersion: apiVersion, RequiredRequestFields: rule.RequiredRequestFields, RequiredRequestAnyOf: rule.RequiredRequestAnyOf, RequiredResponseAnyOf: rule.RequiredResponseAnyOf, CanonicalRuleDigestSHA256: canonicalDigest, SchemaPackIDs: uniqueSortedStrings(packIDs), FixtureSetIDs: fixtureSetIDs, ReviewSignatureDigests: uniqueSortedStrings(signatures), ActivationGateRoute: "/manax/deployment/activation?operation=" + operation + "&provider=" + provider, Status: status, Findings: dedupePolicyFindings(findings)}
}

// buildMockReplayTranscriptRow creates one deterministic lifecycle diff row.
func buildMockReplayTranscriptRow(workspace Workspace, provider string, scenario string) MockReplayTranscriptRow {
	expected := expectedTransitionsForScenario(scenario)
	observed := observedTransitionsForScenario(workspace, provider, scenario)
	missing := differenceStrings(expected, observed)
	unexpected := differenceStrings(observed, expected)
	fixtureIDs := fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, LiveOperationExchangeOrder)
	lifecycleIDs := lifecycleEventIDsForScenario(workspace.ProviderLifecycleEvents, provider, scenario)
	webhookIDs := webhookVerificationIDsForProvider(workspace.ProviderWebhookVerifications, provider)
	findings := make([]PolicyFinding, 0)
	if len(fixtureIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "replay_fixture_missing", Message: "Replay transcript requires at least one exchange_order fixture set for this provider."})
	}
	if scenario == "webhook_lifecycle" && len(webhookIDs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "replay_webhook_verifier_missing", Message: "Webhook replay requires verified webhook evidence for the provider."})
	}
	if len(missing) > 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "replay_transitions_missing", Message: "Stored lifecycle evidence does not cover every deterministic transition expected by this mock scenario."})
	}
	if len(unexpected) > 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "replay_transitions_unexpected", Message: "Stored lifecycle evidence contains transitions outside the deterministic scenario model."})
	}
	status := EvidenceStatusPass
	if hasBlocker(findings) {
		status = EvidenceStatusBlock
	} else if hasWarning(findings) {
		status = EvidenceStatusWarn
	}
	return MockReplayTranscriptRow{Provider: provider, ScenarioID: scenario, TranscriptID: stableID("mock_replay", provider, scenario, strings.Join(expected, ">")), ExpectedTransitions: expected, ObservedTransitions: observed, MissingTransitions: missing, UnexpectedTransitions: unexpected, FixtureSetIDs: fixtureIDs, LifecycleEventIDs: lifecycleIDs, WebhookVerificationIDs: webhookIDs, DeterministicDiff: formatLifecycleDiff(missing, unexpected), Status: status, Findings: dedupePolicyFindings(findings)}
}

// buildProviderTermsRegionPackRow creates one provider operation terms-region coverage row.
func buildProviderTermsRegionPackRow(workspace Workspace, provider string, operation string, now time.Time) ProviderTermsRegionPackRow {
	packs := matchingProviderTermsRegionPacks(workspace.ProviderTermsRegionPacks, provider, operation)
	packIDs := make([]string, 0, len(packs))
	regions := make([]string, 0)
	categories := make([]string, 0)
	terms := make([]string, 0)
	policies := make([]string, 0)
	signatures := make([]string, 0)
	var earliest time.Time
	findings := make([]PolicyFinding, 0)
	if len(packs) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "terms_region_pack_missing", Message: "No deployment-owned terms/region pack covers this provider operation."})
	}
	for _, pack := range packs {
		packIDs = append(packIDs, firstNonEmptyString(pack.ID, stableID("terms_region", provider, operation)))
		regions = append(regions, pack.Regions...)
		categories = append(categories, pack.RestrictedMerchantCategories...)
		terms = append(terms, pack.TermsReference)
		policies = append(policies, pack.RegionPolicyReference, pack.KYCPolicyReference, pack.SanctionsPolicyReference, pack.MerchantCategoryPolicyReference, pack.CustodyPolicyReference)
		signatures = append(signatures, pack.ReviewSignatureDigestSHA256)
		if !pack.ExpiresAt.IsZero() && (earliest.IsZero() || pack.ExpiresAt.Before(earliest)) {
			earliest = pack.ExpiresAt.UTC()
		}
		findings = append(findings, evaluateTermsRegionPack(pack, operation, now)...)
	}
	if isRestrictedMerchantOperation(operation) && len(categories) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "restricted_category_policy_missing", Message: "Restricted checkout operation requires explicit adult/casino/gambling/betting merchant-category coverage."})
	}
	status := EvidenceStatusPass
	if hasBlocker(findings) {
		status = EvidenceStatusBlock
	} else if hasWarning(findings) {
		status = EvidenceStatusWarn
	}
	return ProviderTermsRegionPackRow{Provider: provider, OperationKind: operation, PackIDs: uniqueSortedStrings(packIDs), Regions: uniqueSortedStrings(regions), RestrictedMerchantCategories: uniqueSortedStrings(categories), TermsReferences: uniqueSortedStrings(terms), PolicyReferences: uniqueSortedStrings(policies), ReviewSignatureDigests: uniqueSortedStrings(signatures), ExpiresAt: earliest, ActivationGateRoute: "/manax/deployment/activation?operation=" + operation + "&provider=" + provider, Status: status, Findings: dedupePolicyFindings(findings)}
}

// providerAPIFamilyVersion returns stable deployment-owned API family labels for schema registry rows.
func providerAPIFamilyVersion(provider string, operation string) (string, string) {
	if operation != LiveOperationExchangeOrder {
		return operation, "deployment_contract_v1"
	}
	switch normalizeProvider(provider) {
	case LiveDirectProviderBinance:
		return "spot_rest", "v3"
	case LiveDirectProviderKraken:
		return "spot_rest", "private_add_order_v0"
	case LiveDirectProviderKuCoin:
		return "spot_rest", "v1_orders"
	case LiveDirectProviderBybit:
		return "unified_trading_rest", "v5"
	case LiveDirectProviderBitget:
		return "spot_rest", "v2"
	case LiveDirectProviderCryptoCom:
		return "exchange_rest", "v1_private_create_order"
	case LiveDirectProviderBitfinex:
		return "rest", "v2_auth_order_submit"
	case LiveDirectProviderHTX:
		return "spot_rest", "v1_order_orders_place"
	case LiveDirectProviderUpbit:
		return "exchange_rest", "v1_orders"
	default:
		return "provider_rest", "deployment_contract_v1"
	}
}

// matchingProviderSchemaPacks returns schema packs that cover a provider operation.
func matchingProviderSchemaPacks(packs []ProviderSchemaPackRecord, provider string, operation string) []ProviderSchemaPackRecord {
	provider = normalizeProvider(provider)
	operation = strings.TrimSpace(operation)
	matched := make([]ProviderSchemaPackRecord, 0)
	for _, pack := range packs {
		if normalizeProvider(pack.Provider) != provider || strings.TrimSpace(pack.OperationKind) != operation {
			continue
		}
		matched = append(matched, pack)
	}
	return matched
}

// matchingProviderTermsRegionPacks returns terms-region packs that cover a provider operation.
func matchingProviderTermsRegionPacks(packs []ProviderTermsRegionPackRecord, provider string, operation string) []ProviderTermsRegionPackRecord {
	provider = normalizeProvider(provider)
	operation = strings.TrimSpace(operation)
	matched := make([]ProviderTermsRegionPackRecord, 0)
	for _, pack := range packs {
		if normalizeProvider(pack.Provider) != provider {
			continue
		}
		if len(pack.OperationKinds) == 0 || contains(pack.OperationKinds, operation) {
			matched = append(matched, pack)
		}
	}
	return matched
}

// evaluateSchemaPack returns validation findings for one versioned schema pack.
func evaluateSchemaPack(pack ProviderSchemaPackRecord, canonicalDigest string, fixtureSetIDs []string, now time.Time) []PolicyFinding {
	findings := make([]PolicyFinding, 0)
	status := strings.ToLower(strings.TrimSpace(pack.Status))
	if status != "active" && status != "accepted" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_pack_not_active", Message: "Schema pack is not active or accepted."})
	}
	if strings.TrimSpace(pack.APIFamily) == "" || strings.TrimSpace(pack.APIVersion) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_pack_version_missing", Message: "Schema pack must declare api_family and api_version."})
	}
	if strings.TrimSpace(pack.FixtureSetID) == "" || !contains(fixtureSetIDs, pack.FixtureSetID) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_pack_fixture_unlinked", Message: "Schema pack is not linked to an available redacted fixture set."})
	}
	if strings.TrimSpace(pack.CanonicalRuleDigestSHA256) != "" && !strings.EqualFold(pack.CanonicalRuleDigestSHA256, canonicalDigest) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "schema_pack_rule_digest_mismatch", Message: "Schema pack was reviewed against a different local schema rule digest."})
	}
	if strings.TrimSpace(pack.ReviewedByReference) == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "schema_pack_review_reference_missing", Message: "Schema pack lacks a no-secret reviewed_by_reference."})
	}
	if strings.TrimSpace(pack.ReviewSignatureDigestSHA256) == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "schema_pack_review_signature_missing", Message: "Schema pack lacks a review signature digest."})
	}
	findings = append(findings, evaluateExpiryWindow("schema_pack", pack.EffectiveFrom, pack.ExpiresAt, now)...)
	return findings
}

// evaluateTermsRegionPack returns validation findings for one deployment-owned terms-region pack.
func evaluateTermsRegionPack(pack ProviderTermsRegionPackRecord, operation string, now time.Time) []PolicyFinding {
	findings := make([]PolicyFinding, 0)
	status := strings.ToLower(strings.TrimSpace(pack.Status))
	if status != "active" && status != "accepted" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "terms_region_pack_not_active", Message: "Terms/region pack is not active or accepted."})
	}
	if len(pack.Regions) == 0 {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "terms_region_regions_missing", Message: "Terms/region pack must list covered deployment regions."})
	}
	if strings.TrimSpace(pack.TermsReference) == "" || strings.TrimSpace(pack.RegionPolicyReference) == "" || strings.TrimSpace(pack.KYCPolicyReference) == "" || strings.TrimSpace(pack.SanctionsPolicyReference) == "" {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: "terms_region_policy_reference_missing", Message: "Terms/region pack must reference provider terms, region, KYC, and sanctions policy evidence."})
	}
	if operation == LiveOperationWithdrawal || operation == LiveOperationStakingTransaction || operation == LiveOperationSmartContractCall {
		if strings.TrimSpace(pack.CustodyPolicyReference) == "" {
			findings = append(findings, PolicyFinding{Severity: "blocker", Code: "custody_policy_reference_missing", Message: "Wallet, withdrawal, staking, and contract operations require a custody/signer policy reference."})
		}
	}
	if strings.TrimSpace(pack.ReviewedByReference) == "" || strings.TrimSpace(pack.ReviewSignatureDigestSHA256) == "" {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "terms_region_review_signature_missing", Message: "Terms/region pack should include reviewed_by_reference and review_signature_digest_sha256."})
	}
	findings = append(findings, evaluateExpiryWindow("terms_region_pack", pack.EffectiveFrom, pack.ExpiresAt, now)...)
	return findings
}

// evaluateExpiryWindow validates effective and expiration windows for reviewed deployment evidence.
func evaluateExpiryWindow(prefix string, effectiveFrom time.Time, expiresAt time.Time, now time.Time) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 2)
	if !effectiveFrom.IsZero() && effectiveFrom.UTC().After(now) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: prefix + "_not_yet_effective", Message: "Reviewed evidence is not yet effective."})
	}
	if expiresAt.IsZero() {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: prefix + "_expiry_missing", Message: "Reviewed evidence has no expiration date."})
	} else if !expiresAt.UTC().After(now) {
		findings = append(findings, PolicyFinding{Severity: "blocker", Code: prefix + "_expired", Message: "Reviewed evidence has expired."})
	} else if expiresAt.UTC().Sub(now) <= 30*24*time.Hour {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: prefix + "_expires_soon", Message: "Reviewed evidence expires within 30 days."})
	}
	return findings
}

// expectedTransitionsForScenario returns canonical lifecycle states for one mock replay scenario.
func expectedTransitionsForScenario(scenario string) []string {
	switch scenario {
	case "partial_fill":
		return []string{"intent_accepted", "provider_ack", "partial_fill", "fee_recorded", "remaining_quantity_open", "reconciled"}
	case "cancel_replace":
		return []string{"intent_accepted", "provider_ack", "cancel_requested", "cancel_ack", "replace_requested", "replacement_ack", "exposure_reconciled"}
	case "fee_rebate":
		return []string{"intent_accepted", "provider_ack", "fill_recorded", "fee_recorded", "rebate_recorded", "pnl_attributed"}
	case "webhook_lifecycle":
		return []string{"callback_received", "signature_verified", "event_idempotent", "payload_redacted", "state_reconciled"}
	default:
		return []string{"intent_accepted", "provider_ack", "reconciled"}
	}
}

// observedTransitionsForScenario derives coarse lifecycle states from stored no-secret evidence.
func observedTransitionsForScenario(workspace Workspace, provider string, scenario string) []string {
	provider = normalizeProvider(provider)
	transitions := make([]string, 0)
	if len(fixtureSetIDsForProviderOperation(workspace.ProviderRecordedFixtures, provider, LiveOperationExchangeOrder)) > 0 {
		transitions = append(transitions, "intent_accepted", "provider_ack")
	}
	for _, event := range workspace.ProviderLifecycleEvents {
		if normalizeProvider(event.Provider) != provider {
			continue
		}
		text := strings.ToLower(event.EventKind + " " + event.EventType + " " + event.Status + " " + event.PayloadPreview)
		if strings.Contains(text, "partial") {
			transitions = append(transitions, "partial_fill", "remaining_quantity_open")
		}
		if strings.Contains(text, "fill") {
			transitions = append(transitions, "fill_recorded")
		}
		if strings.Contains(text, "fee") {
			transitions = append(transitions, "fee_recorded")
		}
		if strings.Contains(text, "rebate") || strings.Contains(text, "discount") {
			transitions = append(transitions, "rebate_recorded")
		}
		if strings.Contains(text, "cancel") {
			transitions = append(transitions, "cancel_requested", "cancel_ack")
		}
		if strings.Contains(text, "replace") {
			transitions = append(transitions, "replace_requested", "replacement_ack")
		}
		if strings.Contains(text, "reconcile") || event.EventKind == ProviderLifecycleEventReconciliation || event.Status == "reconciled" {
			transitions = append(transitions, "reconciled", "state_reconciled", "exposure_reconciled")
		}
		if event.EventKind == ProviderLifecycleEventWebhook {
			transitions = append(transitions, "callback_received", "payload_redacted")
		}
		if event.SignatureVerified {
			transitions = append(transitions, "signature_verified")
		}
		if event.ExternalReference != "" {
			transitions = append(transitions, "event_idempotent")
		}
	}
	for _, attribution := range workspace.ProviderPnLAttributions {
		if normalizeProvider(attribution.Provider) == provider {
			transitions = append(transitions, "pnl_attributed")
		}
	}
	return uniqueSortedStrings(transitions)
}

// differenceStrings returns sorted strings in left that do not appear in right.
func differenceStrings(left []string, right []string) []string {
	set := make(map[string]struct{}, len(right))
	for _, value := range right {
		set[value] = struct{}{}
	}
	out := make([]string, 0)
	for _, value := range left {
		if _, ok := set[value]; !ok {
			out = append(out, value)
		}
	}
	return uniqueSortedStrings(out)
}

// formatLifecycleDiff renders a compact deterministic lifecycle diff for UI disabled-state messages.
func formatLifecycleDiff(missing []string, unexpected []string) string {
	parts := make([]string, 0, 2)
	if len(missing) > 0 {
		parts = append(parts, "missing="+strings.Join(missing, ","))
	}
	if len(unexpected) > 0 {
		parts = append(parts, "unexpected="+strings.Join(unexpected, ","))
	}
	if len(parts) == 0 {
		return "transcript matches expected deterministic lifecycle"
	}
	return strings.Join(parts, "; ")
}

// normalizeEvidencePackImportMode normalizes import mode and defaults to review-only safety.
func normalizeEvidencePackImportMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case EvidencePackImportModePromote:
		return EvidencePackImportModePromote
	default:
		return EvidencePackImportModeReviewOnly
	}
}

// isRestrictedMerchantOperation reports whether merchant-category evidence is mandatory for an operation.
func isRestrictedMerchantOperation(operation string) bool {
	return operation == LiveOperationPaymentCheckout || operation == LiveOperationRemittance
}

// summarizeProviderSchemaRegistryRows builds compact counters for schema registry rows.
func summarizeProviderSchemaRegistryRows(rows []ProviderSchemaRegistryRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	providers := make(map[string]struct{})
	families := make(map[string]struct{})
	for _, row := range rows {
		summary[row.Status]++
		providers[row.Provider] = struct{}{}
		families[row.APIFamily+"/"+row.APIVersion] = struct{}{}
	}
	summary["providers"] = len(providers)
	summary["api_families"] = len(families)
	return summary
}

// summarizeMockReplayTranscriptRows builds compact counters for replay transcript rows.
func summarizeMockReplayTranscriptRows(rows []MockReplayTranscriptRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	providers := make(map[string]struct{})
	for _, row := range rows {
		summary[row.Status]++
		summary["expected_transitions"] += len(row.ExpectedTransitions)
		summary["missing_transitions"] += len(row.MissingTransitions)
		providers[row.Provider] = struct{}{}
	}
	summary["providers"] = len(providers)
	return summary
}

// summarizeProviderTermsRegionRows builds compact counters for terms-region pack rows.
func summarizeProviderTermsRegionRows(rows []ProviderTermsRegionPackRow) map[string]int {
	summary := map[string]int{"rows": len(rows)}
	providers := make(map[string]struct{})
	for _, row := range rows {
		summary[row.Status]++
		providers[row.Provider] = struct{}{}
		if len(row.RestrictedMerchantCategories) > 0 {
			summary["restricted_category_rows"]++
		}
	}
	summary["providers"] = len(providers)
	return summary
}
