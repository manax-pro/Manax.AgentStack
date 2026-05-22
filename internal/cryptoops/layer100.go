package cryptoops

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// FinancialOperationPurchase records a payment intent for goods, services, tickets, subscriptions, or checkout flows.
	FinancialOperationPurchase = "purchase"
	// FinancialOperationRemittance records a transfer of value to another person or organization through a payment provider.
	FinancialOperationRemittance = "remittance"
	// FinancialOperationRecurring records a recurring payment instruction or subscription billing intent.
	FinancialOperationRecurring = "recurring_payment"
	// FinancialOperationCryptoTrade records an exchange-backed crypto trade in the unified financial ledger.
	FinancialOperationCryptoTrade = "crypto_trade"
	// FinancialOperationCryptoStake records staking, delegation, unstaking, or reward-bearing crypto activity.
	FinancialOperationCryptoStake = "crypto_staking"
	// FinancialOperationCryptoSwap records crypto-to-crypto or fiat-to-crypto exchange activity.
	FinancialOperationCryptoSwap = "crypto_swap"
	// FinancialOperationStatusPlanned marks a reviewed operation that is not executed by this local process.
	FinancialOperationStatusPlanned = "planned"
	// FinancialOperationStatusRecorded marks an externally completed operation recorded for audit and reconciliation.
	FinancialOperationStatusRecorded = "recorded"
	// FinancialOperationStatusRejected marks a request that failed local policy validation.
	FinancialOperationStatusRejected = "rejected"
	// ProviderSandboxProbeEnableEnv is the explicit opt-in required before a provider sandbox probe command can run.
	ProviderSandboxProbeEnableEnv = "MANAX_ENABLE_PROVIDER_SANDBOX_PROBE"
	// ProviderSandboxProbeAcceptance is the exact value required to allow the deployment-owned sandbox probe command.
	ProviderSandboxProbeAcceptance = "I_ACCEPT_PROVIDER_SANDBOX_PROBE_RISK"
	// ProviderSandboxProbeCommandEnv stores a JSON argv array for a deployment-owned no-secret sandbox probe command.
	ProviderSandboxProbeCommandEnv = "MANAX_PROVIDER_SANDBOX_PROBE_COMMAND"
)

// PaymentServiceDescriptor describes one payment, payout, remittance, or subscription provider visible to the operator.
type PaymentServiceDescriptor struct {
	// Provider is the normalized provider key used by local payment-operation requests.
	Provider string `json:"provider"`
	// DisplayName is the provider-facing product or company name.
	DisplayName string `json:"display_name"`
	// RegionalAvailability summarizes account availability at a policy level and must be reviewed before production use.
	RegionalAvailability string `json:"regional_availability"`
	// IndividualEligibility summarizes whether personal, sole-trader, or creator accounts are commonly represented.
	IndividualEligibility string `json:"individual_eligibility"`
	// APIModel lists the dominant API/auth model that a deployment-owned adapter would use.
	APIModel string `json:"api_model"`
	// PaymentCapabilities lists inbound payment, checkout, subscription, wallet, bank, or card capabilities.
	PaymentCapabilities []string `json:"payment_capabilities"`
	// PayoutCapabilities lists payout, refund, wallet-transfer, or remittance capabilities.
	PayoutCapabilities []string `json:"payout_capabilities"`
	// CurrencyNotes summarizes currency support without promising current account eligibility.
	CurrencyNotes string `json:"currency_notes"`
	// SubscriptionNotes summarizes whether recurring billing or subscription use is represented.
	SubscriptionNotes string `json:"subscription_notes"`
	// PolicyStatus is allowed, manual_review, or restricted for the local generic control plane.
	PolicyStatus string `json:"policy_status"`
	// RequiredOperatorControls lists controls that remain outside this generic archive.
	RequiredOperatorControls []string `json:"required_operator_controls"`
	// Findings lists warnings and caveats for UI display.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// FinancialOperationRequest is the no-secret request body used to record or plan one payment or financial operation.
type FinancialOperationRequest struct {
	// OperationType is purchase, remittance, recurring_payment, crypto_trade, crypto_staking, or crypto_swap.
	OperationType string `json:"operation_type"`
	// Provider identifies the payment provider or exchange used by the operation.
	Provider string `json:"provider"`
	// MerchantCategory classifies the merchant or counterparty domain, for example tickets, ecommerce, adult, gambling, casino, gaming, SaaS, or crypto.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// Counterparty is a bounded recipient, merchant, exchange, wallet, or provider-visible counterparty label.
	Counterparty string `json:"counterparty,omitempty"`
	// Amount is the requested amount in human-readable decimal form.
	Amount string `json:"amount"`
	// Currency is the fiat currency, crypto asset, or token symbol used by Amount.
	Currency string `json:"currency"`
	// Asset is the crypto asset or instrument involved in crypto operations.
	Asset string `json:"asset,omitempty"`
	// QuoteAsset is the quote asset or settlement currency involved in crypto operations.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Recurrence is empty, once, daily, weekly, monthly, yearly, or provider_managed.
	Recurrence string `json:"recurrence,omitempty"`
	// DueAt is the intended payment or review deadline when known.
	DueAt time.Time `json:"due_at,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the user instruction that led to the operation.
	UserCommand string `json:"user_command,omitempty"`
	// RelatedActionID links this ledger row to a crypto ActionRecord when applicable.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// StrategyApplicationID links this ledger row to a strategy application when applicable.
	StrategyApplicationID string `json:"strategy_application_id,omitempty"`
	// ExternalReference stores a provider-visible transaction, invoice, checkout, subscription, or order reference when already completed externally.
	ExternalReference string `json:"external_reference,omitempty"`
	// OutcomeSummary stores bounded result text for externally completed operations.
	OutcomeSummary string `json:"outcome_summary,omitempty"`
	// GrantedScopes lists locally granted scopes for payment ledger changes.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit acceptance of provider, regional, merchant-category, and tax/accounting terms.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation for non-dry-run persistence.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run persistence.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns policy and preview results without writing a ledger row.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or assistant subsystem that created the request.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator context.
	Note string `json:"note,omitempty"`
}

// FinancialOperationRecord stores one no-secret financial ledger row that can be shown, paginated, and exported.
type FinancialOperationRecord struct {
	// ID is the stable local ledger identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the row was created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the row was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is planned, recorded, or rejected.
	Status string `json:"status"`
	// OperationType is the normalized operation type.
	OperationType string `json:"operation_type"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// MerchantCategory is the normalized merchant or counterparty category.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// Counterparty is a bounded no-secret merchant or recipient label.
	Counterparty string `json:"counterparty,omitempty"`
	// Amount is the positive decimal amount.
	Amount string `json:"amount"`
	// Currency is the normalized fiat or crypto currency symbol.
	Currency string `json:"currency"`
	// Asset is the crypto asset or instrument involved in crypto operations.
	Asset string `json:"asset,omitempty"`
	// QuoteAsset is the quote asset or settlement currency involved in crypto operations.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Recurrence stores once, daily, weekly, monthly, yearly, or provider_managed.
	Recurrence string `json:"recurrence,omitempty"`
	// DueAt is the intended payment or review deadline when supplied.
	DueAt time.Time `json:"due_at,omitempty"`
	// UserCommandDigestSHA256 fingerprints the user instruction that caused the row.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// UserCommandPreview stores a bounded redacted excerpt of the instruction for audit traceability.
	UserCommandPreview string `json:"user_command_preview,omitempty"`
	// RelatedActionID links this row to a crypto action record when applicable.
	RelatedActionID string `json:"related_action_id,omitempty"`
	// StrategyApplicationID links this row to a trading or staking strategy application when applicable.
	StrategyApplicationID string `json:"strategy_application_id,omitempty"`
	// ExternalReferenceDigestSHA256 fingerprints provider references without exposing full transaction identifiers.
	ExternalReferenceDigestSHA256 string `json:"external_reference_digest_sha256,omitempty"`
	// OutcomeSummary stores bounded externally observed results.
	OutcomeSummary string `json:"outcome_summary,omitempty"`
	// Actor identifies the subsystem or operator surface that wrote the row.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator context.
	Note string `json:"note,omitempty"`
	// Findings lists validation warnings and policy caveats attached to this row.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// FinancialOperationResult returns policy findings and the optional persisted ledger row.
type FinancialOperationResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether blocking local policy gates passed.
	Allowed bool `json:"allowed"`
	// DryRun reports whether persistence was suppressed.
	DryRun bool `json:"dry_run"`
	// RequiredScopes lists scopes required for non-dry-run ledger persistence.
	RequiredScopes []string `json:"required_scopes"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []PolicyFinding `json:"findings"`
	// Record contains the normalized ledger row preview or persisted record.
	Record FinancialOperationRecord `json:"record"`
	// Explanation describes the execution boundary.
	Explanation string `json:"explanation"`
}

// FinancialLedgerRequest filters the no-secret financial ledger for WebUI pagination and exports.
type FinancialLedgerRequest struct {
	// Provider optionally filters rows by provider.
	Provider string `json:"provider,omitempty"`
	// OperationType optionally filters rows by operation type.
	OperationType string `json:"operation_type,omitempty"`
	// MerchantCategory optionally filters rows by merchant category.
	MerchantCategory string `json:"merchant_category,omitempty"`
	// Currency optionally filters rows by currency.
	Currency string `json:"currency,omitempty"`
	// Search optionally matches bounded visible text fields.
	Search string `json:"search,omitempty"`
	// Page is the one-based page number.
	Page int `json:"page,omitempty"`
	// PageSize is the bounded number of rows per page.
	PageSize int `json:"page_size,omitempty"`
}

// FinancialLedgerReport is the paginated financial-operation view consumed by the WebUI.
type FinancialLedgerReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Page is the one-based page number returned.
	Page int `json:"page"`
	// PageSize is the bounded page size returned.
	PageSize int `json:"page_size"`
	// TotalRows is the number of matching rows before pagination.
	TotalRows int `json:"total_rows"`
	// TotalPages is the number of pages available for the current filter.
	TotalPages int `json:"total_pages"`
	// Rows contains the current page of matching ledger rows.
	Rows []FinancialOperationRecord `json:"rows"`
	// Summary stores count and amount totals by operation type, provider, and currency.
	Summary map[string]any `json:"summary"`
	// Explanation describes the ledger boundary.
	Explanation string `json:"explanation"`
}

// ProviderFillNormalizationFixture checks one provider-specific normalized fill contract.
type ProviderFillNormalizationFixture struct {
	// Name identifies the fixture in reports and CI logs.
	Name string `json:"name"`
	// Provider is the expected normalized provider key.
	Provider string `json:"provider"`
	// RequirePartialFill requires at least one fill to contain a partially filled amount marker.
	RequirePartialFill bool `json:"require_partial_fill,omitempty"`
	// RequireFeeInBase requires at least one fee charged in the base asset.
	RequireFeeInBase bool `json:"require_fee_in_base,omitempty"`
	// RequireFeeInQuote requires at least one fee charged in the quote asset.
	RequireFeeInQuote bool `json:"require_fee_in_quote,omitempty"`
	// RequireMakerTaker requires at least one maker/taker flag in fill findings or external reference text.
	RequireMakerTaker bool `json:"require_maker_taker,omitempty"`
	// RequireRebate requires at least one negative fee amount representing a rebate.
	RequireRebate bool `json:"require_rebate,omitempty"`
	// Snapshot contains no-secret balances and fills produced by a recorded provider adapter.
	Snapshot ProviderAccountSnapshot `json:"snapshot"`
}

// ProviderFillNormalizationFixtureResult describes one fixture validation result.
type ProviderFillNormalizationFixtureResult struct {
	// Name identifies the validated fixture.
	Name string `json:"name"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// Passed reports whether the fixture satisfied all requested contract checks.
	Passed bool `json:"passed"`
	// FillCount counts normalized fill rows.
	FillCount int `json:"fill_count"`
	// Findings lists blockers, warnings, and info notes for this fixture.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderFillNormalizationFixtureReport summarizes a batch of provider fill normalization contracts.
type ProviderFillNormalizationFixtureReport struct {
	// GeneratedAt is the UTC time when the report was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// Passed reports whether every fixture passed.
	Passed bool `json:"passed"`
	// Results contains per-fixture validation results.
	Results []ProviderFillNormalizationFixtureResult `json:"results"`
	// Summary stores compact pass/fail counts.
	Summary map[string]int `json:"summary"`
	// Explanation describes the fixture contract boundary.
	Explanation string `json:"explanation"`
}

// ProviderSandboxProbeRequest configures a deployment-owned live sandbox probe without exposing credentials.
type ProviderSandboxProbeRequest struct {
	// Provider identifies the exchange provider to pass as no-secret command context.
	Provider string `json:"provider"`
	// EndpointMode is normally sandbox; production is blocked by this probe layer.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// Symbol optionally identifies the market symbol to probe.
	Symbol string `json:"symbol,omitempty"`
	// DryRun returns readiness and command digest without launching the command.
	DryRun bool `json:"dry_run"`
	// TimeoutSeconds bounds the probe command runtime.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// MaxOutputBytes bounds stdout and stderr retained in the result.
	MaxOutputBytes int `json:"max_output_bytes,omitempty"`
	// Actor identifies the UI, CLI, or scheduler surface.
	Actor string `json:"actor,omitempty"`
}

// ProviderSandboxProbeResult reports command readiness and redacted output for one sandbox probe.
type ProviderSandboxProbeResult struct {
	// GeneratedAt is the UTC time when the result was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized provider key.
	Provider string `json:"provider"`
	// EndpointMode is the normalized endpoint mode.
	EndpointMode string `json:"endpoint_mode"`
	// DryRun reports whether no command was launched.
	DryRun bool `json:"dry_run"`
	// Enabled reports whether the explicit opt-in environment variable was set.
	Enabled bool `json:"enabled"`
	// CommandConfigured reports whether the command environment variable is non-empty and parseable.
	CommandConfigured bool `json:"command_configured"`
	// CommandDigestSHA256 fingerprints the argv without exposing arguments that may contain local paths.
	CommandDigestSHA256 string `json:"command_digest_sha256,omitempty"`
	// ExitCode stores the probe process exit code when run.
	ExitCode int `json:"exit_code,omitempty"`
	// RuntimeMs stores command runtime when run.
	RuntimeMs int64 `json:"runtime_ms,omitempty"`
	// OutputPreview stores bounded redacted stdout.
	OutputPreview string `json:"output_preview,omitempty"`
	// ErrorPreview stores bounded redacted stderr or execution failure text.
	ErrorPreview string `json:"error_preview,omitempty"`
	// Findings lists blockers, warnings, and info notes.
	Findings []PolicyFinding `json:"findings"`
	// Explanation describes the probe boundary.
	Explanation string `json:"explanation"`
}

// TradingReadinessWizardStep describes one gate in the end-to-end auto-trading readiness sequence.
type TradingReadinessWizardStep struct {
	// Key is the stable gate identifier.
	Key string `json:"key"`
	// Label is the operator-visible gate label.
	Label string `json:"label"`
	// Status is ready, blocked, or review.
	Status string `json:"status"`
	// EvidenceCount counts local records that support this gate.
	EvidenceCount int `json:"evidence_count"`
	// MissingControls lists controls that still need operator action.
	MissingControls []string `json:"missing_controls,omitempty"`
}

// TradingReadinessWizardReport summarizes the sequential readiness gate state for a provider.
type TradingReadinessWizardReport struct {
	// GeneratedAt is the UTC time when the report was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized provider filter.
	Provider string `json:"provider,omitempty"`
	// Steps lists the ordered readiness gates.
	Steps []TradingReadinessWizardStep `json:"steps"`
	// Ready reports whether every gate is ready.
	Ready bool `json:"ready"`
	// Explanation describes the intended use of the wizard.
	Explanation string `json:"explanation"`
}

// PaymentServiceRegistry returns the local operator-review registry derived from the current payment-provider research table.
func PaymentServiceRegistry() []PaymentServiceDescriptor {
	return []PaymentServiceDescriptor{
		paymentService("stripe", "Stripe", "US, Europe, and other supported countries; not global", "individual or sole-trader style accounts may be available where supported; KYC required", "secret keys, OAuth/Connect", []string{"cards", "wallets", "checkout", "invoices", "subscriptions"}, []string{"refunds", "Connect payouts"}, "135+ payment currencies; settlement depends on account country", "Billing, invoices, and subscriptions supported", "manual_review"),
		paymentService("paypal", "PayPal", "many countries; account-country support varies", "personal accounts can send/receive in some regions; merchant/API use is usually business-profile dependent", "REST API through OAuth2", []string{"checkout", "invoices", "buttons", "wallet payments"}, []string{"payouts", "refunds", "wallet payments"}, "currency support depends on account country and payment type", "Subscriptions API supported where account policy allows", "manual_review"),
		paymentService("square", "Square", "US, Canada, UK, Ireland, France, Spain, Japan, Australia", "sole proprietor or unincorporated business account patterns", "Payments API, Subscriptions API", []string{"cards", "POS", "online payments"}, []string{"refunds", "seller transfers"}, "usually local settlement currency", "Subscriptions supported; not a general external bill-payment wallet", "manual_review"),
		paymentService("gocardless", "GoCardless", "Europe, UK, US, and other direct-debit markets", "sole-trader style accounts may be possible where supported", "REST API", []string{"bank debit", "direct debit", "recurring payments"}, []string{"refunds", "settlement payouts"}, "scheme and country dependent", "strong fit for recurring direct-debit subscriptions", "manual_review"),
		paymentService("paysera", "Paysera", "Europe and selected non-EU countries; account verification required", "personal wallet accounts may exist; merchant checkout requires review", "wallet, checkout, transfer, recurring APIs", []string{"wallet", "checkout", "bank/card methods by country"}, []string{"wallet transfers", "transfer API"}, "multi-currency; exact list account/product dependent", "recurring use may be available through provider-specific products", "manual_review"),
		paymentService("bunq", "bunq", "EEA account markets", "personal bank accounts exist; merchant acquiring is not the core model", "API key, OAuth", []string{"request payments", "SEPA-related flows"}, []string{"SEPA payments from own account"}, "mostly EUR/SEPA and account-specific", "can pay invoices/subscriptions as a bank-account workflow", "manual_review"),
		paymentService("wise", "Wise", "many countries; API access and account eligibility vary", "personal profiles can exist; API self-service is business/small-business oriented in documentation", "personal token or API token", []string{"Wise account top-up oriented flows"}, []string{"transfers API", "supported payouts"}, "multi-currency Wise account", "can pay transfers or invoices as bank-like remittance; not a merchant subscription gateway", "manual_review"),
		paymentService("paddle", "Paddle", "global for digital products/SaaS under merchant-of-record model", "individual or sole-trader verification paths may be represented", "unified API", []string{"cards", "wallets", "checkout", "subscriptions"}, []string{"seller payouts"}, "30+ currencies and 200+ markets as product/account policy permits", "strong SaaS/subscription fit; not arbitrary external payments", "manual_review"),
		paymentService("lemon_squeezy", "Lemon Squeezy", "global where payout rails and PayPal/bank support exist", "creator/individual model is represented; payout can depend on PayPal/bank setup", "API and webhooks", []string{"checkout", "cards", "PayPal", "Apple Pay", "Google Pay", "local methods"}, []string{"seller payouts"}, "multi-currency; payout often described in USD/PayPal-like rails", "license API, SaaS billing, and subscriptions", "manual_review"),
		paymentService("gumroad", "Gumroad", "global creator platform with country restrictions", "individual creators are a core account pattern", "OAuth2/API tokens", []string{"digital products", "memberships"}, []string{"creator payouts"}, "depends on country and payout method", "memberships and recurring products are supported; not a general payment rail", "manual_review"),
		paymentService("dodo_payments", "Dodo Payments", "merchant-of-record for SaaS, games, and digital products; country/KYC must be checked", "individual scenarios are represented by the operator-supplied table; verify before use", "API/SDK", []string{"payments", "checkout"}, []string{"seller payouts"}, "many countries and markets; exact currencies account-dependent", "subscriptions/billing for external payments may fit product policy", "manual_review"),
		paymentService("polar", "Polar", "merchant-of-record model where Stripe-connected payout is available", "only if payout setup can be completed", "API/webhooks", []string{"checkout", "usage billing"}, []string{"payout through Stripe-connected account"}, "depends on Stripe/Polar setup", "subscriptions and usage billing; unsuitable where Stripe payout is unavailable", "manual_review"),
	}
}

// RecordFinancialOperation validates and optionally persists a no-secret payment or financial operation row.
func (s *Store) RecordFinancialOperation(request FinancialOperationRequest) (FinancialOperationResult, error) {
	if s == nil {
		return FinancialOperationResult{}, errors.New("crypto store is disabled")
	}
	request = normalizeFinancialOperationRequest(request)
	now := time.Now().UTC()
	findings := evaluateFinancialOperationPolicy(request)
	record := buildFinancialOperationRecord(request, now, findings)
	allowed := !hasBlocker(findings)
	result := FinancialOperationResult{GeneratedAt: now, Allowed: allowed, DryRun: request.DryRun, RequiredScopes: requiredFinancialScopes(request), Findings: findings, Record: record, Explanation: "This ledger stores no-secret payment, remittance, subscription, crypto-trade, staking, and exchange-operation audit rows. It does not submit card payments, casino/adult/gambling transactions, remittances, withdrawals, exchange orders, or blockchain transactions; those require deployment-owned adapters, provider terms review, and explicit external confirmation."}
	if !allowed {
		result.Record.Status = FinancialOperationStatusRejected
		return result, nil
	}
	if request.DryRun {
		return result, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return FinancialOperationResult{}, err
	}
	workspace.ensure()
	workspace.FinancialOperations = append([]FinancialOperationRecord{record}, workspace.FinancialOperations...)
	if len(workspace.FinancialOperations) > s.maxActions {
		workspace.FinancialOperations = workspace.FinancialOperations[:s.maxActions]
	}
	if err := s.saveLocked(workspace); err != nil {
		return FinancialOperationResult{}, err
	}
	result.Record = record
	return result, nil
}

// BuildFinancialLedgerReport returns a paginated no-secret financial ledger report.
func (s *Store) BuildFinancialLedgerReport(request FinancialLedgerRequest) (FinancialLedgerReport, error) {
	if s == nil {
		return FinancialLedgerReport{}, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return FinancialLedgerReport{}, err
	}
	return BuildFinancialLedgerReport(workspace.FinancialOperations, request, time.Now().UTC()), nil
}

// BuildFinancialLedgerReport returns a paginated no-secret financial ledger report from explicit rows.
func BuildFinancialLedgerReport(rows []FinancialOperationRecord, request FinancialLedgerRequest, now time.Time) FinancialLedgerReport {
	request = normalizeFinancialLedgerRequest(request)
	filtered := make([]FinancialOperationRecord, 0, len(rows))
	for _, row := range rows {
		if request.Provider != "" && row.Provider != request.Provider {
			continue
		}
		if request.OperationType != "" && row.OperationType != request.OperationType {
			continue
		}
		if request.MerchantCategory != "" && row.MerchantCategory != request.MerchantCategory {
			continue
		}
		if request.Currency != "" && row.Currency != request.Currency {
			continue
		}
		if request.Search != "" && !strings.Contains(strings.ToLower(row.Provider+" "+row.OperationType+" "+row.MerchantCategory+" "+row.Counterparty+" "+row.UserCommandPreview+" "+row.Note), request.Search) {
			continue
		}
		filtered = append(filtered, row)
	}
	sort.SliceStable(filtered, func(i, j int) bool { return filtered[i].CreatedAt.After(filtered[j].CreatedAt) })
	total := len(filtered)
	totalPages := 0
	if total > 0 {
		totalPages = (total + request.PageSize - 1) / request.PageSize
	}
	start := (request.Page - 1) * request.PageSize
	if start > total {
		start = total
	}
	end := start + request.PageSize
	if end > total {
		end = total
	}
	pageRows := append([]FinancialOperationRecord{}, filtered[start:end]...)
	return FinancialLedgerReport{GeneratedAt: now, Page: request.Page, PageSize: request.PageSize, TotalRows: total, TotalPages: totalPages, Rows: pageRows, Summary: summarizeFinancialRows(filtered), Explanation: "Amounts are grouped by operation, provider, and currency. Cross-currency totals are intentionally not converted inside the ledger report."}
}

// ExportFinancialLedgerCSV serializes filtered financial rows as UTF-8 CSV suitable for spreadsheet import.
func ExportFinancialLedgerCSV(report FinancialLedgerReport) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"created_at", "status", "operation_type", "provider", "merchant_category", "counterparty", "amount", "currency", "asset", "quote_asset", "recurrence", "due_at", "related_action_id", "strategy_application_id", "user_command_digest_sha256", "user_command_preview", "outcome_summary", "actor", "note", "finding_codes"}); err != nil {
		return nil, err
	}
	for _, row := range report.Rows {
		if err := writer.Write([]string{row.CreatedAt.Format(time.RFC3339), row.Status, row.OperationType, row.Provider, row.MerchantCategory, row.Counterparty, row.Amount, row.Currency, row.Asset, row.QuoteAsset, row.Recurrence, formatTime(row.DueAt), row.RelatedActionID, row.StrategyApplicationID, row.UserCommandDigestSHA256, row.UserCommandPreview, row.OutcomeSummary, row.Actor, row.Note, findingCodes(row.Findings)}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}

// ExportFinancialLedgerExcelXML serializes filtered financial rows as SpreadsheetML that Excel can open without third-party dependencies.
func ExportFinancialLedgerExcelXML(report FinancialLedgerReport) []byte {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0"?>` + "\n")
	buf.WriteString(`<?mso-application progid="Excel.Sheet"?>` + "\n")
	buf.WriteString(`<Workbook xmlns="urn:schemas-microsoft-com:office:spreadsheet" xmlns:ss="urn:schemas-microsoft-com:office:spreadsheet"><Worksheet ss:Name="FinancialLedger"><Table>`)
	writeExcelRow(&buf, []string{"created_at", "status", "operation_type", "provider", "merchant_category", "counterparty", "amount", "currency", "asset", "quote_asset", "recurrence", "due_at", "related_action_id", "strategy_application_id", "user_command_digest_sha256", "user_command_preview", "outcome_summary", "actor", "note", "finding_codes"})
	for _, row := range report.Rows {
		writeExcelRow(&buf, []string{row.CreatedAt.Format(time.RFC3339), row.Status, row.OperationType, row.Provider, row.MerchantCategory, row.Counterparty, row.Amount, row.Currency, row.Asset, row.QuoteAsset, row.Recurrence, formatTime(row.DueAt), row.RelatedActionID, row.StrategyApplicationID, row.UserCommandDigestSHA256, row.UserCommandPreview, row.OutcomeSummary, row.Actor, row.Note, findingCodes(row.Findings)})
	}
	buf.WriteString(`</Table></Worksheet></Workbook>`)
	return buf.Bytes()
}

// ValidateProviderFillNormalizationFixtures validates recorded provider fixtures for fee, partial-fill, rebate, and maker/taker contracts.
func ValidateProviderFillNormalizationFixtures(fixtures []ProviderFillNormalizationFixture, now time.Time) ProviderFillNormalizationFixtureReport {
	results := make([]ProviderFillNormalizationFixtureResult, 0, len(fixtures))
	passedAll := true
	for _, fixture := range fixtures {
		result := validateProviderFillNormalizationFixture(fixture)
		if !result.Passed {
			passedAll = false
		}
		results = append(results, result)
	}
	summary := map[string]int{"total": len(results)}
	for _, result := range results {
		if result.Passed {
			summary["passed"]++
		} else {
			summary["failed"]++
		}
	}
	return ProviderFillNormalizationFixtureReport{GeneratedAt: now, Passed: passedAll, Results: results, Summary: summary, Explanation: "These fixture gates validate normalized no-secret fill rows only. They do not prove that live signing, nonce handling, pagination, provider outages, KYC rules, or withdrawal policies are production-safe."}
}

// RunProviderSandboxProbe returns readiness and optional command output for a deployment-owned sandbox probe.
func RunProviderSandboxProbe(ctx context.Context, request ProviderSandboxProbeRequest, now time.Time) ProviderSandboxProbeResult {
	if ctx == nil {
		ctx = context.Background()
	}
	request.Provider = normalizeProvider(request.Provider)
	request.EndpointMode = normalizeEndpointMode(request.EndpointMode)
	request.Symbol = strings.ToUpper(strings.TrimSpace(request.Symbol))
	if request.TimeoutSeconds <= 0 || request.TimeoutSeconds > 120 {
		request.TimeoutSeconds = 30
	}
	if request.MaxOutputBytes <= 0 || request.MaxOutputBytes > 1<<20 {
		request.MaxOutputBytes = 64 << 10
	}
	argv, configured, parseErr := readJSONArgv(os.Getenv(ProviderSandboxProbeCommandEnv))
	enabled := os.Getenv(ProviderSandboxProbeEnableEnv) == ProviderSandboxProbeAcceptance
	findings := make([]PolicyFinding, 0, 4)
	add := func(severity, code, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if request.Provider == "" || !providerSupported(request.Provider) {
		add("blocker", "provider_invalid", "Sandbox probe requires a supported provider key.")
	}
	if request.EndpointMode != LiveExchangeEndpointSandbox {
		add("blocker", "sandbox_only", "This probe runner intentionally supports sandbox endpoint mode only.")
	}
	if parseErr != nil {
		add("blocker", "probe_command_invalid", parseErr.Error())
	}
	if !configured {
		add("blocker", "probe_command_missing", "Set MANAX_PROVIDER_SANDBOX_PROBE_COMMAND to a JSON argv array before running probes.")
	}
	if !enabled {
		add("blocker", "probe_worker_not_enabled", "Set MANAX_ENABLE_PROVIDER_SANDBOX_PROBE=I_ACCEPT_PROVIDER_SANDBOX_PROBE_RISK before running probes.")
	}
	result := ProviderSandboxProbeResult{GeneratedAt: now, Provider: request.Provider, EndpointMode: request.EndpointMode, DryRun: request.DryRun, Enabled: enabled, CommandConfigured: configured, Findings: findings, Explanation: "Sandbox probes are delegated to deployment-owned commands. This layer only adds opt-in, timeout, output caps, and redaction."}
	if configured {
		result.CommandDigestSHA256 = digestStrings(argv...)
	}
	if request.DryRun || hasBlocker(findings) {
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(request.TimeoutSeconds)*time.Second)
	defer cancel()
	argv = append(argv, "--provider", request.Provider, "--endpoint-mode", request.EndpointMode)
	if request.Symbol != "" {
		argv = append(argv, "--symbol", request.Symbol)
	}
	started := time.Now()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	stdout, stderr, exitCode, err := runProbeCommand(cmd, request.MaxOutputBytes)
	result.RuntimeMs = time.Since(started).Milliseconds()
	result.ExitCode = exitCode
	result.OutputPreview = redactSensitiveText(string(stdout), request.MaxOutputBytes)
	result.ErrorPreview = redactSensitiveText(string(stderr), request.MaxOutputBytes)
	if err != nil {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "probe_command_failed", Message: bounded(err.Error(), 240)})
	}
	return result
}

// BuildTradingReadinessWizardReport returns the ordered gate state for provider-specific auto-trading readiness.
func BuildTradingReadinessWizardReport(workspace Workspace, provider string, now time.Time) TradingReadinessWizardReport {
	provider = normalizeProvider(provider)
	providerFilter := func(rowProvider string) bool { return provider == "" || normalizeProvider(rowProvider) == provider }
	steps := []TradingReadinessWizardStep{
		wizardStep("metadata", "Provider and symbol metadata", countIfSymbolMetadata(workspace.SymbolMetadata, providerFilter), []string{"active symbol metadata", "precision filters", "fee model", "rate-limit model", "mark-price model"}),
		wizardStep("provider_snapshot", "Read-only provider balance/fill snapshot", countIfProviderSnapshots(workspace.ProviderAccountSnapshots, providerFilter), []string{"recent no-secret provider snapshot", "balance rows", "fill rows"}),
		wizardStep("fixture_gate", "Recorded provider fixture gates", countIfProviderFixtures(workspace.ProviderAccountSnapshots, providerFilter), []string{"recorded_fixture snapshot source", "fee rows", "timestamps", "duplicate-key checks"}),
		wizardStep("pnl_attribution", "Provider PnL attribution", countIfPnL(workspace.ProviderPnLAttributions, providerFilter), []string{"deduplicated provider PnL attribution rows"}),
		wizardStep("portfolio_state", "Portfolio state reconciliation", countIfPortfolio(workspace.PortfolioStates, providerFilter), []string{"portfolio state snapshot", "balance reconciliation", "cash-flow adjustment review"}),
		wizardStep("risk_controls", "Allowlists and risk limits", countIfAllowlists(workspace.Allowlists)+countIfRiskLimits(workspace.RiskLimits), []string{"active provider allowlist", "active recipient/contract allowlist where needed", "active risk limit"}),
		wizardStep("auto_trading", "Auto-trading runs and audit correlations", countIfAutoRuns(workspace.AutoTradingRuns, providerFilter), []string{"paper/manual run history", "idempotency key", "kill-switch policy", "audit correlation trail"}),
	}
	ready := true
	for index := range steps {
		if steps[index].EvidenceCount <= 0 {
			steps[index].Status = "blocked"
			ready = false
		} else if len(steps[index].MissingControls) > 0 {
			steps[index].Status = "review"
		} else {
			steps[index].Status = "ready"
		}
	}
	return TradingReadinessWizardReport{GeneratedAt: now, Provider: provider, Steps: steps, Ready: ready, Explanation: "The wizard is sequential: do not enable live or automated trading until each gate is ready or explicitly accepted by a deployment-specific governance process."}
}

func normalizeEndpointMode(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" || value == "test" || value == "testnet" {
		return LiveExchangeEndpointSandbox
	}
	return value
}

func paymentService(provider, name, regions, eligibility, api string, payments, payouts []string, currencies, subscriptions, status string) PaymentServiceDescriptor {
	return PaymentServiceDescriptor{Provider: provider, DisplayName: name, RegionalAvailability: regions, IndividualEligibility: eligibility, APIModel: api, PaymentCapabilities: payments, PayoutCapabilities: payouts, CurrencyNotes: currencies, SubscriptionNotes: subscriptions, PolicyStatus: status, RequiredOperatorControls: []string{"current provider terms", "KYC/account eligibility", "country support", "restricted merchant category policy", "chargeback/refund handling", "tax/accounting review"}, Findings: []PolicyFinding{{Severity: "warning", Code: "provider_terms_required", Message: "Use this registry as operator-reviewed metadata; verify current provider terms before any adapter executes payments."}}}
}

func normalizeFinancialOperationRequest(request FinancialOperationRequest) FinancialOperationRequest {
	request.OperationType = strings.ToLower(strings.TrimSpace(request.OperationType))
	request.Provider = normalizeProvider(strings.TrimSpace(request.Provider))
	request.MerchantCategory = strings.ToLower(strings.TrimSpace(request.MerchantCategory))
	request.Counterparty = bounded(request.Counterparty, 160)
	request.Amount = bounded(request.Amount, 80)
	request.Currency = normalizeAsset(request.Currency)
	request.Asset = normalizeAsset(request.Asset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Recurrence = normalizeRecurrence(request.Recurrence)
	request.UserCommand = bounded(request.UserCommand, 500)
	request.RelatedActionID = bounded(request.RelatedActionID, 120)
	request.StrategyApplicationID = bounded(request.StrategyApplicationID, 120)
	request.ExternalReference = bounded(request.ExternalReference, 180)
	request.OutcomeSummary = bounded(request.OutcomeSummary, 500)
	request.GrantedScopes = normalizeList(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	return request
}

func normalizeFinancialLedgerRequest(request FinancialLedgerRequest) FinancialLedgerRequest {
	request.Provider = normalizeProvider(request.Provider)
	request.OperationType = strings.ToLower(strings.TrimSpace(request.OperationType))
	request.MerchantCategory = strings.ToLower(strings.TrimSpace(request.MerchantCategory))
	request.Currency = normalizeAsset(request.Currency)
	request.Search = strings.ToLower(strings.TrimSpace(request.Search))
	if request.Page <= 0 {
		request.Page = 1
	}
	if request.PageSize <= 0 {
		request.PageSize = 25
	}
	if request.PageSize > 500 {
		request.PageSize = 500
	}
	return request
}

func evaluateFinancialOperationPolicy(request FinancialOperationRequest) []PolicyFinding {
	findings := make([]PolicyFinding, 0, 8)
	add := func(severity, code, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if !financialOperationSupported(request.OperationType) {
		add("blocker", "operation_type_invalid", "Unsupported financial operation type.")
	}
	if request.Provider == "" {
		add("blocker", "provider_required", "A payment provider, remittance provider, or exchange provider is required.")
	} else if !paymentOrCryptoProviderSupported(request.Provider) {
		add("blocker", "provider_unsupported", "Provider is not represented by the local payment or crypto registry.")
	}
	if request.Amount == "" || !positiveDecimal(request.Amount) {
		add("blocker", "amount_invalid", "A positive decimal amount is required.")
	}
	if request.Currency == "" {
		add("blocker", "currency_required", "A fiat currency, crypto asset, or token symbol is required.")
	}
	for _, scope := range requiredFinancialScopes(request) {
		if !contains(request.GrantedScopes, scope) {
			add("blocker", "scope_missing", "Missing required scope: "+scope)
		}
	}
	if !request.TermsAccepted && !request.DryRun {
		add("blocker", "terms_not_accepted", "Non-dry-run financial ledger rows require explicit provider, regional, merchant-category, tax, and responsibility terms acceptance.")
	}
	if !request.Confirmed && !request.DryRun {
		add("blocker", "confirmation_required", "Non-dry-run financial ledger rows require explicit confirmation.")
	}
	if !request.DryRun && request.ConfirmationPhrase != ConfirmationPhrase {
		add("blocker", "confirmation_phrase_required", "Type APPLY before persisting a non-dry-run financial operation row.")
	}
	if isHighRiskMerchantCategory(request.MerchantCategory) {
		add("warning", "high_risk_merchant_category", "Adult, casino, gambling, and similar merchant categories require provider-specific terms, age/region checks, and explicit external compliance review. This local row is audit metadata, not payment execution.")
	}
	if request.OperationType == FinancialOperationRemittance {
		add("warning", "remittance_policy_review", "Remittance can trigger licensing, sanctions, fraud, and beneficiary verification rules; execute only through a compliant provider adapter.")
	}
	return findings
}

func buildFinancialOperationRecord(request FinancialOperationRequest, now time.Time, findings []PolicyFinding) FinancialOperationRecord {
	status := FinancialOperationStatusPlanned
	if request.ExternalReference != "" || request.OutcomeSummary != "" {
		status = FinancialOperationStatusRecorded
	}
	commandDigest := ""
	if request.UserCommand != "" {
		commandDigest = digestStrings(request.UserCommand)
	}
	externalDigest := ""
	if request.ExternalReference != "" {
		externalDigest = digestStrings(request.ExternalReference)
	}
	id := stableID("finop", request.OperationType, request.Provider, request.Counterparty, request.Amount, request.Currency, request.UserCommand, request.RelatedActionID, request.ExternalReference, now.Format(time.RFC3339Nano))
	return FinancialOperationRecord{ID: id, CreatedAt: now, UpdatedAt: now, Status: status, OperationType: request.OperationType, Provider: request.Provider, MerchantCategory: request.MerchantCategory, Counterparty: request.Counterparty, Amount: request.Amount, Currency: request.Currency, Asset: request.Asset, QuoteAsset: request.QuoteAsset, Recurrence: request.Recurrence, DueAt: request.DueAt, UserCommandDigestSHA256: commandDigest, UserCommandPreview: redactSensitiveText(request.UserCommand, 500), RelatedActionID: request.RelatedActionID, StrategyApplicationID: request.StrategyApplicationID, ExternalReferenceDigestSHA256: externalDigest, OutcomeSummary: request.OutcomeSummary, Actor: request.Actor, Note: request.Note, Findings: findings}
}

func financialOperationSupported(kind string) bool {
	switch kind {
	case FinancialOperationPurchase, FinancialOperationRemittance, FinancialOperationRecurring, FinancialOperationCryptoTrade, FinancialOperationCryptoStake, FinancialOperationCryptoSwap:
		return true
	default:
		return false
	}
}

func requiredFinancialScopes(request FinancialOperationRequest) []string {
	switch request.OperationType {
	case FinancialOperationPurchase:
		return []string{"payment.record"}
	case FinancialOperationRemittance:
		return []string{"payment.record", "payment.remittance"}
	case FinancialOperationRecurring:
		return []string{"payment.record", "payment.recurring"}
	case FinancialOperationCryptoTrade, FinancialOperationCryptoSwap:
		return []string{"payment.record", "exchange.trade"}
	case FinancialOperationCryptoStake:
		return []string{"payment.record", "defi.stake"}
	default:
		return []string{"payment.record"}
	}
}

func paymentOrCryptoProviderSupported(provider string) bool {
	if providerSupported(provider) {
		return true
	}
	for _, item := range PaymentServiceRegistry() {
		if item.Provider == provider {
			return true
		}
	}
	return false
}

func positiveDecimal(value string) bool {
	parsed, ok := new(big.Rat).SetString(strings.TrimSpace(value))
	return ok && parsed.Sign() > 0
}

func isHighRiskMerchantCategory(category string) bool {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "adult", "casino", "gambling", "gaming_gambling", "betting", "lottery":
		return true
	default:
		return false
	}
}

func normalizeRecurrence(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "once", "daily", "weekly", "monthly", "yearly", "provider_managed":
		return strings.ToLower(strings.TrimSpace(value))
	default:
		return "provider_managed"
	}
}

func summarizeFinancialRows(rows []FinancialOperationRecord) map[string]any {
	byOperation := map[string]int{}
	byProvider := map[string]int{}
	byCurrency := map[string]string{}
	for _, row := range rows {
		byOperation[row.OperationType]++
		byProvider[row.Provider]++
		if amount, ok := new(big.Rat).SetString(row.Amount); ok {
			current, _ := new(big.Rat).SetString(byCurrency[row.Currency])
			if current == nil {
				current = new(big.Rat)
			}
			current.Add(current, amount)
			byCurrency[row.Currency] = current.FloatString(8)
		}
	}
	return map[string]any{"by_operation": byOperation, "by_provider": byProvider, "amount_by_currency": byCurrency}
}

func validateProviderFillNormalizationFixture(fixture ProviderFillNormalizationFixture) ProviderFillNormalizationFixtureResult {
	provider := normalizeProvider(firstNonEmptyString(fixture.Provider, fixture.Snapshot.Provider))
	findings := make([]PolicyFinding, 0, 8)
	add := func(severity, code, message string) {
		findings = append(findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if fixture.Name == "" {
		add("warning", "fixture_name_missing", "Fixture name is recommended for CI traceability.")
	}
	if provider == "" || !providerSupported(provider) {
		add("blocker", "provider_invalid", "Fixture requires a supported provider key.")
	}
	if len(fixture.Snapshot.Fills) == 0 {
		add("blocker", "fills_missing", "Fixture must contain at least one normalized fill row.")
	}
	if fixture.Snapshot.Provider != "" && normalizeProvider(fixture.Snapshot.Provider) != provider {
		add("blocker", "provider_mismatch", "Fixture provider and snapshot provider do not match.")
	}
	stats := inspectFixtureFills(fixture.Snapshot.Fills)
	if fixture.RequirePartialFill && !stats.partial {
		add("blocker", "partial_fill_missing", "Fixture requires a partial-fill row but none was detected.")
	}
	if fixture.RequireFeeInBase && !stats.feeInBase {
		add("blocker", "fee_in_base_missing", "Fixture requires a fee charged in base asset.")
	}
	if fixture.RequireFeeInQuote && !stats.feeInQuote {
		add("blocker", "fee_in_quote_missing", "Fixture requires a fee charged in quote asset.")
	}
	if fixture.RequireMakerTaker && !stats.makerTaker {
		add("blocker", "maker_taker_missing", "Fixture requires maker/taker information.")
	}
	if fixture.RequireRebate && !stats.rebate {
		add("blocker", "rebate_missing", "Fixture requires a negative fee rebate row.")
	}
	return ProviderFillNormalizationFixtureResult{Name: fixture.Name, Provider: provider, Passed: !hasBlocker(findings), FillCount: len(fixture.Snapshot.Fills), Findings: findings}
}

type fixtureFillStats struct {
	partial    bool
	feeInBase  bool
	feeInQuote bool
	makerTaker bool
	rebate     bool
}

func inspectFixtureFills(fills []ProviderAccountFill) fixtureFillStats {
	var stats fixtureFillStats
	for _, fill := range fills {
		feeAsset := normalizeAsset(fill.FeeAsset)
		if feeAsset != "" && feeAsset == normalizeAsset(fill.BaseAsset) {
			stats.feeInBase = true
		}
		if feeAsset != "" && feeAsset == normalizeAsset(fill.QuoteAsset) {
			stats.feeInQuote = true
		}
		if strings.Contains(strings.ToLower(fill.ExternalReference+" "+fill.ClientOrderID+" "+fill.FillID), "partial") {
			stats.partial = true
		}
		if strings.Contains(strings.ToLower(fill.ExternalReference+" "+fill.ClientOrderID+" "+fill.FillID), "maker") || strings.Contains(strings.ToLower(fill.ExternalReference+" "+fill.ClientOrderID+" "+fill.FillID), "taker") {
			stats.makerTaker = true
		}
		for _, finding := range fill.Findings {
			code := strings.ToLower(finding.Code + " " + finding.Message)
			if strings.Contains(code, "partial") {
				stats.partial = true
			}
			if strings.Contains(code, "maker") || strings.Contains(code, "taker") {
				stats.makerTaker = true
			}
		}
		if fee, ok := new(big.Rat).SetString(fill.FeeAmount); ok && fee.Sign() < 0 {
			stats.rebate = true
		}
	}
	return stats
}

func runProbeCommand(cmd *exec.Cmd, limit int) ([]byte, []byte, int, error) {
	var stdout, stderr limitedBuffer
	stdout.limit = limit
	stderr.limit = limit
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	return stdout.Bytes(), stderr.Bytes(), exitCode, err
}

type limitedBuffer struct {
	limit int
	data  []byte
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 || len(b.data) >= b.limit {
		return len(p), nil
	}
	remaining := b.limit - len(b.data)
	if len(p) > remaining {
		b.data = append(b.data, p[:remaining]...)
		return len(p), nil
	}
	b.data = append(b.data, p...)
	return len(p), nil
}

func (b *limitedBuffer) Bytes() []byte { return append([]byte{}, b.data...) }

func redactSensitiveText(value string, limit int) string {
	value = bounded(value, limit)
	for _, token := range []string{"api_key", "secret", "token", "passphrase", "private_key", "seed", "mnemonic", "authorization"} {
		value = strings.ReplaceAll(value, token, "redacted")
		value = strings.ReplaceAll(value, strings.ToUpper(token), "REDACTED")
	}
	return value
}

func readJSONArgv(raw string) ([]string, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, false, nil
	}
	var argv []string
	if err := json.Unmarshal([]byte(raw), &argv); err != nil {
		return nil, true, fmt.Errorf("sandbox probe command must be a JSON string array: %w", err)
	}
	cleaned := make([]string, 0, len(argv))
	for _, item := range argv {
		item = strings.TrimSpace(item)
		if item != "" {
			cleaned = append(cleaned, item)
		}
	}
	if len(cleaned) == 0 {
		return nil, true, errors.New("sandbox probe command argv array is empty")
	}
	return cleaned, true, nil
}

func wizardStep(key, label string, evidence int, controls []string) TradingReadinessWizardStep {
	missing := []string{}
	if evidence <= 0 {
		missing = append(missing, controls...)
	}
	return TradingReadinessWizardStep{Key: key, Label: label, EvidenceCount: evidence, MissingControls: missing}
}

func countIfSymbolMetadata(rows []SymbolMetadataRecord, filter func(string) bool) int {
	count := 0
	for _, row := range rows {
		if row.Status == "active" && filter(row.Provider) {
			count++
		}
	}
	return count
}

func countIfProviderSnapshots(rows []ProviderAccountSnapshot, filter func(string) bool) int {
	count := 0
	for _, row := range rows {
		if row.Status == ProviderSnapshotStatusImported && filter(row.Provider) {
			count++
		}
	}
	return count
}

func countIfProviderFixtures(rows []ProviderAccountSnapshot, filter func(string) bool) int {
	count := 0
	for _, row := range rows {
		if strings.Contains(strings.ToLower(row.Source), "fixture") && filter(row.Provider) {
			count++
		}
	}
	return count
}

func countIfPnL(rows []ProviderPnLAttributionRecord, filter func(string) bool) int {
	count := 0
	for _, row := range rows {
		if row.Status == ProviderPnLAttributionStatusImported && filter(row.Provider) {
			count++
		}
	}
	return count
}

func countIfPortfolio(rows []PortfolioState, filter func(string) bool) int {
	count := 0
	for _, row := range rows {
		if filter(row.Provider) {
			count++
		}
	}
	return count
}

func countIfAllowlists(rows []AllowlistEntry) int {
	count := 0
	for _, row := range rows {
		if row.Status == "active" {
			count++
		}
	}
	return count
}

func countIfRiskLimits(rows []RiskLimit) int {
	count := 0
	for _, row := range rows {
		if row.Status == "active" {
			count++
		}
	}
	return count
}

func countIfAutoRuns(rows []AutoTradingRunRecord, filter func(string) bool) int {
	count := 0
	for _, run := range rows {
		if run.Provider == "" || filter(run.Provider) {
			count++
		}
	}
	return count
}

func writeExcelRow(buf *bytes.Buffer, values []string) {
	buf.WriteString("<Row>")
	for _, value := range values {
		buf.WriteString(`<Cell><Data ss:Type="String">`)
		buf.WriteString(excelEscape(value))
		buf.WriteString(`</Data></Cell>`)
	}
	buf.WriteString("</Row>")
}

func excelEscape(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	value = strings.ReplaceAll(value, "\"", "&quot;")
	return value
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func findingCodes(findings []PolicyFinding) string {
	codes := make([]string, 0, len(findings))
	for _, finding := range findings {
		if finding.Code != "" {
			codes = append(codes, finding.Severity+":"+finding.Code)
		}
	}
	return strings.Join(codes, ";")
}

func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func parsePositiveIntQuery(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
