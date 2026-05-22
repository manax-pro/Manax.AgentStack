package cryptoops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

const (
	// ProviderSnapshotWorkerEnableEnv is the explicit process-level opt-in required before a provider pull command can run.
	ProviderSnapshotWorkerEnableEnv = "MANAX_ENABLE_PROVIDER_SNAPSHOT_WORKER"
	// ProviderSnapshotWorkerAcceptance is the exact value required to enable command-backed provider balance and fill pulls.
	ProviderSnapshotWorkerAcceptance = "I_ACCEPT_PROVIDER_SNAPSHOT_WORKER_RISK"
	// ProviderSnapshotCommandEnv contains a JSON argv array for a deployment-owned read-only provider snapshot command.
	ProviderSnapshotCommandEnv = "MANAX_PROVIDER_BALANCE_FILL_COMMAND"
	// ProviderSnapshotStatusImported records a normalized snapshot that was accepted into the no-secret workspace.
	ProviderSnapshotStatusImported = "imported"
	// ProviderSnapshotStatusRejected records a snapshot rejected by local validation before persistence.
	ProviderSnapshotStatusRejected = "rejected"
	// ProviderSnapshotSourceManual identifies snapshots submitted through WebUI/API JSON rather than a command worker.
	ProviderSnapshotSourceManual = "manual"
	// ProviderSnapshotSourceCommand identifies snapshots returned by the deployment-owned provider snapshot worker.
	ProviderSnapshotSourceCommand = "command_worker"
)

// ProviderAccountFill stores one no-secret provider fill or trade row normalized for double-counting checks.
type ProviderAccountFill struct {
	// ID is the stable local fill identifier derived from provider, account, symbol, external ids, and numeric fields.
	ID string `json:"id"`
	// TradeTime is the provider-reported execution time when available.
	TradeTime time.Time `json:"trade_time,omitempty"`
	// ExecutionID links the fill back to a locally submitted live execution when the provider response can be matched.
	ExecutionID string `json:"execution_id,omitempty"`
	// ExternalReference stores a provider order, trade, or transaction id without exposing credentials.
	ExternalReference string `json:"external_reference,omitempty"`
	// ClientOrderID stores the client idempotency key echoed by the provider when available.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// FillID stores a provider fill id when the exchange exposes a separate fill-level identifier.
	FillID string `json:"fill_id,omitempty"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the local exchange account represented by this fill.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol,omitempty"`
	// Side is buy or sell.
	Side string `json:"side,omitempty"`
	// BaseAsset is the normalized base asset affected by PositionDelta.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the normalized quote asset affected by QuoteCashDelta.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// FilledAmount is the provider-reported base quantity.
	FilledAmount string `json:"filled_amount,omitempty"`
	// AveragePrice is the provider-reported average execution price.
	AveragePrice string `json:"average_price,omitempty"`
	// FeeAmount is the provider-reported aggregate fee amount for this fill row.
	FeeAmount string `json:"fee_amount,omitempty"`
	// FeeAsset is the normalized fee asset when available.
	FeeAsset string `json:"fee_asset,omitempty"`
	// PositionDelta is a signed base-asset delta derived from side and filled amount when parseable.
	PositionDelta string `json:"position_delta,omitempty"`
	// QuoteCashDelta is a signed quote-asset cash delta derived from side, notional, and fee when parseable.
	QuoteCashDelta string `json:"quote_cash_delta,omitempty"`
	// PayloadDigestSHA256 fingerprints the normalized no-secret fill row for audit and duplicate detection.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
	// Findings lists validation warnings for this fill row.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderAccountSnapshot stores one read-only provider balance/fill snapshot without API keys, signatures, or raw responses.
type ProviderAccountSnapshot struct {
	// ID is the stable local snapshot identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the snapshot was accepted locally.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when local metadata was last normalized.
	UpdatedAt time.Time `json:"updated_at"`
	// ObservedAt is the provider or worker timestamp for the balance/fill view.
	ObservedAt time.Time `json:"observed_at,omitempty"`
	// Status is imported or rejected.
	Status string `json:"status"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// ExchangeAccountID identifies the local exchange account represented by this snapshot.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// EndpointMode records production or sandbox for the account view when known.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// Source identifies manual, command_worker, sandbox_fixture, or another bounded no-secret source.
	Source string `json:"source,omitempty"`
	// ExternalReference stores a no-secret provider snapshot id or fixture id.
	ExternalReference string `json:"external_reference,omitempty"`
	// CommandDigestSHA256 fingerprints the command argv when the snapshot came from a command worker.
	CommandDigestSHA256 string `json:"command_digest_sha256,omitempty"`
	// Balances contains available/locked/total account balances normalized into PortfolioBalance rows.
	Balances []PortfolioBalance `json:"balances,omitempty"`
	// Fills contains normalized provider fills that may be matched to local live executions.
	Fills []ProviderAccountFill `json:"fills,omitempty"`
	// PayloadDigestSHA256 fingerprints the normalized no-secret snapshot payload.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
	// Findings lists snapshot-level validation warnings or blockers.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Actor identifies the UI, CLI, or worker that submitted the snapshot.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator context without credential material.
	Note string `json:"note,omitempty"`
}

// ProviderSnapshotIngestionRequest configures validation and persistence for one provider account snapshot.
type ProviderSnapshotIngestionRequest struct {
	// Snapshot is the no-secret provider account snapshot to validate and optionally persist.
	Snapshot ProviderAccountSnapshot `json:"snapshot"`
	// Persist controls whether the normalized snapshot is written to the workspace.
	Persist bool `json:"persist"`
	// ApplyPortfolioState controls whether balance rows are converted into a portfolio state snapshot.
	ApplyPortfolioState bool `json:"apply_portfolio_state"`
	// QuoteAsset is the reporting quote asset for generated portfolio state.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Actor identifies the UI, CLI, or worker that requested ingestion.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator context for the ingestion report.
	Note string `json:"note,omitempty"`
}

// ProviderSnapshotPullRequest configures a command-backed read-only provider balance/fill pull.
type ProviderSnapshotPullRequest struct {
	// ExchangeAccountID identifies the registered local exchange account to pull.
	ExchangeAccountID string `json:"exchange_account_id"`
	// Provider overrides account provider selection when no exchange account id is available.
	Provider string `json:"provider,omitempty"`
	// EndpointMode is production or sandbox and is passed to the worker only as no-secret context.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// Persist controls whether the returned snapshot is written to the workspace.
	Persist bool `json:"persist"`
	// ApplyPortfolioState controls whether returned balances become a portfolio state snapshot.
	ApplyPortfolioState bool `json:"apply_portfolio_state"`
	// QuoteAsset is the reporting quote asset for generated portfolio state.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// TimeoutSeconds bounds the provider snapshot command runtime.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
	// MaxOutputBytes caps provider snapshot stdout to prevent runaway worker output.
	MaxOutputBytes int `json:"max_output_bytes,omitempty"`
	// DryRun reports readiness and selected account metadata without starting a command.
	DryRun bool `json:"dry_run,omitempty"`
	// Actor identifies the UI, CLI, or automation surface that requested the pull.
	Actor string `json:"actor,omitempty"`
}

// ProviderSnapshotIngestionResult summarizes snapshot validation, duplicate-fill detection, and optional portfolio persistence.
type ProviderSnapshotIngestionResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether validation accepted the snapshot for persistence.
	Allowed bool `json:"allowed"`
	// Persisted reports whether the snapshot was written to the workspace.
	Persisted bool `json:"persisted"`
	// PortfolioApplied reports whether balances were converted into a stored portfolio state.
	PortfolioApplied bool `json:"portfolio_applied"`
	// DuplicateFills counts fill rows already seen in previous persisted snapshots.
	DuplicateFills int `json:"duplicate_fills"`
	// NewFills counts fill rows not previously seen in persisted snapshots.
	NewFills int `json:"new_fills"`
	// Snapshot stores the normalized snapshot returned to the caller.
	Snapshot ProviderAccountSnapshot `json:"snapshot"`
	// PortfolioState stores the generated no-secret portfolio state when requested and available.
	PortfolioState *PortfolioState `json:"portfolio_state,omitempty"`
	// Findings lists validation, duplicate, and persistence diagnostics.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderSnapshotPullResult summarizes command-backed provider balance/fill pull readiness and ingestion.
type ProviderSnapshotPullResult struct {
	// GeneratedAt is the UTC time when the pull result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether opt-in, command configuration, and account validation permitted execution.
	Allowed bool `json:"allowed"`
	// Submitted reports whether a provider snapshot command was started.
	Submitted bool `json:"submitted"`
	// Provider is the normalized provider selected for the pull.
	Provider string `json:"provider"`
	// ExchangeAccountID identifies the local exchange account selected for the pull.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// EndpointMode records production or sandbox selection.
	EndpointMode string `json:"endpoint_mode,omitempty"`
	// CommandDigestSHA256 fingerprints the configured command argv without exposing arguments that may contain paths.
	CommandDigestSHA256 string `json:"command_digest_sha256,omitempty"`
	// Ingestion stores the validation and persistence result for the returned snapshot when a command ran.
	Ingestion *ProviderSnapshotIngestionResult `json:"ingestion,omitempty"`
	// Findings lists readiness, command, and validation diagnostics.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderSnapshotReadiness reports whether the deployment can run read-only provider balance/fill snapshot workers.
type ProviderSnapshotReadiness struct {
	// WorkerEnableEnv is the opt-in environment variable required before provider snapshot commands can run.
	WorkerEnableEnv string `json:"worker_enable_env"`
	// WorkerEnabled reports whether WorkerEnableEnv contains the exact accepted risk phrase.
	WorkerEnabled bool `json:"worker_enabled"`
	// CommandEnv is the environment variable that contains the JSON argv provider snapshot command.
	CommandEnv string `json:"command_env"`
	// CommandConfigured reports whether CommandEnv is non-empty.
	CommandConfigured bool `json:"command_configured"`
	// CommandFormat documents the supported command syntax and placeholders.
	CommandFormat string `json:"command_format"`
	// Notes lists operational boundaries the WebUI should show before a pull is trusted.
	Notes []string `json:"notes"`
}

// ProviderSnapshotReadiness returns no-secret provider snapshot worker configuration state for WebUI status panels.
func BuildProviderSnapshotReadiness() ProviderSnapshotReadiness {
	return ProviderSnapshotReadiness{WorkerEnableEnv: ProviderSnapshotWorkerEnableEnv, WorkerEnabled: os.Getenv(ProviderSnapshotWorkerEnableEnv) == ProviderSnapshotWorkerAcceptance, CommandEnv: ProviderSnapshotCommandEnv, CommandConfigured: strings.TrimSpace(os.Getenv(ProviderSnapshotCommandEnv)) != "", CommandFormat: `JSON argv array, for example ["/opt/manax/exchange/pull_snapshot.py","--provider","{provider}","--account","{exchange_account_id}","--endpoint","{endpoint_mode}"]`, Notes: []string{"The worker must be read-only; withdrawal permissions must remain disabled.", "The command must emit one ProviderAccountSnapshot JSON object on stdout.", "The WebUI never supplies shell strings or credentials; commands are selected only from server-side environment variables."}}
}

// IngestProviderAccountSnapshot validates a no-secret provider account snapshot and optionally persists it.
func (s *Store) IngestProviderAccountSnapshot(request ProviderSnapshotIngestionRequest) (ProviderSnapshotIngestionResult, error) {
	if s == nil {
		return ProviderSnapshotIngestionResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	request.Actor = bounded(request.Actor, 80)
	request.Note = bounded(request.Note, 500)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	if request.QuoteAsset == "" {
		request.QuoteAsset = "USDT"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ProviderSnapshotIngestionResult{}, err
	}
	workspace.ensure()
	snapshot := normalizeProviderAccountSnapshot(request.Snapshot, request, now)
	result := buildProviderSnapshotIngestionResult(workspace, snapshot, request, now)
	if !result.Allowed || !request.Persist {
		return result, nil
	}
	workspace.ProviderAccountSnapshots = appendProviderAccountSnapshot(workspace.ProviderAccountSnapshots, snapshot, s.maxActions)
	if request.ApplyPortfolioState && len(snapshot.Balances) > 0 {
		portfolio := portfolioStateFromProviderSnapshot(snapshot, request.QuoteAsset, now)
		workspace.PortfolioStates = appendOrReplacePortfolioState(workspace.PortfolioStates, portfolio, s.maxActions)
		result.PortfolioApplied = true
		result.PortfolioState = &portfolio
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return result, err
	}
	result.Persisted = true
	return result, nil
}

// RunProviderSnapshotPull runs a deployment-owned read-only provider snapshot command and ingests its JSON output.
func (s *Store) RunProviderSnapshotPull(ctx context.Context, request ProviderSnapshotPullRequest) (ProviderSnapshotPullResult, error) {
	if s == nil {
		return ProviderSnapshotPullResult{}, errors.New("crypto store is disabled")
	}
	now := time.Now().UTC()
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Provider = normalizeProvider(request.Provider)
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" {
		request.EndpointMode = LiveExchangeEndpointSandbox
	}
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	if request.QuoteAsset == "" {
		request.QuoteAsset = "USDT"
	}
	request.Actor = bounded(request.Actor, 80)
	result := ProviderSnapshotPullResult{GeneratedAt: now, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, EndpointMode: request.EndpointMode}
	workspace, err := s.Snapshot()
	if err != nil {
		return result, err
	}
	account, accountOK := chooseProviderSnapshotAccount(workspace, request)
	if accountOK {
		result.ExchangeAccountID = account.ID
		result.Provider = account.Provider
		if request.Provider == "" {
			request.Provider = account.Provider
		}
		if request.ExchangeAccountID == "" {
			request.ExchangeAccountID = account.ID
		}
	}
	if request.Provider == "" {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "provider_required", Message: "A provider or active exchange account is required before a snapshot pull can run."})
	}
	if request.ExchangeAccountID == "" {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "warning", Code: "exchange_account_missing", Message: "No local exchange account id was supplied; the worker receives provider-only context."})
	}
	if os.Getenv(ProviderSnapshotWorkerEnableEnv) != ProviderSnapshotWorkerAcceptance {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "provider_snapshot_worker_disabled", Message: "Provider snapshot worker execution requires explicit server-side opt-in."})
	}
	commandText := strings.TrimSpace(os.Getenv(ProviderSnapshotCommandEnv))
	if commandText == "" {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "provider_snapshot_command_missing", Message: "Provider snapshot command is not configured."})
	}
	argv, err := parseProviderSnapshotCommand(commandText)
	if err != nil {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "provider_snapshot_command_invalid", Message: bounded(err.Error(), 240)})
	}
	if len(argv) > 0 {
		result.CommandDigestSHA256 = digestStrings(argv...)
	}
	if hasBlocker(result.Findings) || request.DryRun {
		return result, nil
	}
	result.Allowed = true
	expanded := expandProviderSnapshotCommand(argv, request)
	snapshot, stderr, runErr := runProviderSnapshotCommand(ctx, expanded, request)
	result.Submitted = true
	if stderr != "" {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "info", Code: "provider_snapshot_worker_stderr", Message: bounded(stderr, 400)})
	}
	if runErr != nil {
		result.Findings = append(result.Findings, PolicyFinding{Severity: "blocker", Code: "provider_snapshot_worker_failed", Message: bounded(runErr.Error(), 240)})
		return result, nil
	}
	snapshot.Provider = firstNonEmpty(snapshot.Provider, request.Provider)
	snapshot.ExchangeAccountID = firstNonEmpty(snapshot.ExchangeAccountID, request.ExchangeAccountID)
	snapshot.EndpointMode = firstNonEmpty(snapshot.EndpointMode, request.EndpointMode)
	snapshot.Source = ProviderSnapshotSourceCommand
	snapshot.CommandDigestSHA256 = result.CommandDigestSHA256
	ingestion, err := s.IngestProviderAccountSnapshot(ProviderSnapshotIngestionRequest{Snapshot: snapshot, Persist: request.Persist, ApplyPortfolioState: request.ApplyPortfolioState, QuoteAsset: request.QuoteAsset, Actor: firstNonEmpty(request.Actor, "provider_snapshot_worker"), Note: "Command-backed read-only provider balance/fill snapshot."})
	if err != nil {
		return result, err
	}
	result.Ingestion = &ingestion
	result.Findings = append(result.Findings, ingestion.Findings...)
	return result, nil
}

func normalizeProviderAccountSnapshot(snapshot ProviderAccountSnapshot, request ProviderSnapshotIngestionRequest, now time.Time) ProviderAccountSnapshot {
	snapshot.Provider = normalizeProvider(snapshot.Provider)
	snapshot.ExchangeAccountID = strings.TrimSpace(snapshot.ExchangeAccountID)
	snapshot.EndpointMode = strings.ToLower(strings.TrimSpace(snapshot.EndpointMode))
	snapshot.Source = bounded(firstNonEmpty(snapshot.Source, ProviderSnapshotSourceManual), 80)
	snapshot.ExternalReference = bounded(snapshot.ExternalReference, 180)
	snapshot.CommandDigestSHA256 = bounded(snapshot.CommandDigestSHA256, 128)
	snapshot.Actor = bounded(firstNonEmpty(snapshot.Actor, request.Actor), 80)
	snapshot.Note = bounded(firstNonEmpty(snapshot.Note, request.Note), 500)
	if snapshot.CreatedAt.IsZero() {
		snapshot.CreatedAt = now
	}
	snapshot.UpdatedAt = now
	if snapshot.ObservedAt.IsZero() {
		snapshot.ObservedAt = now
	}
	snapshot.Status = ProviderSnapshotStatusImported
	for index := range snapshot.Balances {
		snapshot.Balances[index].Asset = normalizeAsset(snapshot.Balances[index].Asset)
		snapshot.Balances[index].Free = bounded(snapshot.Balances[index].Free, 80)
		snapshot.Balances[index].Locked = bounded(snapshot.Balances[index].Locked, 80)
		snapshot.Balances[index].Total = bounded(snapshot.Balances[index].Total, 80)
		snapshot.Balances[index].Source = bounded(firstNonEmpty(snapshot.Balances[index].Source, "provider_snapshot"), 120)
		if snapshot.Balances[index].UpdatedAt.IsZero() {
			snapshot.Balances[index].UpdatedAt = snapshot.ObservedAt
		}
	}
	for index := range snapshot.Fills {
		snapshot.Fills[index] = normalizeProviderAccountFill(snapshot.Fills[index], snapshot, now)
	}
	snapshot.PayloadDigestSHA256 = providerSnapshotPayloadDigest(snapshot)
	if snapshot.ID == "" {
		snapshot.ID = stableID("provider_snapshot", snapshot.Provider, snapshot.ExchangeAccountID, snapshot.ExternalReference, snapshot.PayloadDigestSHA256)
	}
	return snapshot
}

func normalizeProviderAccountFill(fill ProviderAccountFill, snapshot ProviderAccountSnapshot, now time.Time) ProviderAccountFill {
	fill.Provider = normalizeProvider(firstNonEmpty(fill.Provider, snapshot.Provider))
	fill.ExchangeAccountID = strings.TrimSpace(firstNonEmpty(fill.ExchangeAccountID, snapshot.ExchangeAccountID))
	fill.ExecutionID = strings.TrimSpace(fill.ExecutionID)
	fill.ExternalReference = bounded(fill.ExternalReference, 180)
	fill.ClientOrderID = bounded(fill.ClientOrderID, 180)
	fill.FillID = bounded(fill.FillID, 180)
	fill.Symbol = strings.ToUpper(bounded(fill.Symbol, 40))
	fill.Side = strings.ToLower(strings.TrimSpace(fill.Side))
	fill.BaseAsset = normalizeAsset(fill.BaseAsset)
	fill.QuoteAsset = normalizeAsset(fill.QuoteAsset)
	fill.FilledAmount = bounded(fill.FilledAmount, 80)
	fill.AveragePrice = bounded(fill.AveragePrice, 80)
	fill.FeeAmount = bounded(fill.FeeAmount, 80)
	fill.FeeAsset = normalizeAsset(fill.FeeAsset)
	fill.PositionDelta = bounded(fill.PositionDelta, 80)
	fill.QuoteCashDelta = bounded(fill.QuoteCashDelta, 80)
	if fill.TradeTime.IsZero() {
		fill.TradeTime = snapshot.ObservedAt
		if fill.TradeTime.IsZero() {
			fill.TradeTime = now
		}
	}
	if fill.PositionDelta == "" || fill.QuoteCashDelta == "" {
		fill = deriveProviderFillDeltas(fill)
	}
	fill.PayloadDigestSHA256 = providerFillPayloadDigest(fill)
	if fill.ID == "" {
		fill.ID = stableID("provider_fill", fill.Provider, fill.ExchangeAccountID, providerFillKey(fill))
	}
	return fill
}

func deriveProviderFillDeltas(fill ProviderAccountFill) ProviderAccountFill {
	filled, okFilled := parseDecimalAmount(fill.FilledAmount)
	price, okPrice := parseDecimalAmount(fill.AveragePrice)
	fee, okFee := parseSignedDecimal(fill.FeeAmount)
	if !okFee {
		fee = big.NewRat(0, 1)
	}
	if !okFilled || !okPrice {
		fill.Findings = append(fill.Findings, PolicyFinding{Severity: "warning", Code: "fill_delta_unparseable", Message: "Filled amount or average price is missing or unparseable; position and quote deltas were not derived."})
		return fill
	}
	notional := new(big.Rat).Mul(filled, price)
	position := new(big.Rat).Set(filled)
	quote := new(big.Rat).Neg(new(big.Rat).Add(notional, fee))
	if fill.Side == "sell" {
		position.Neg(position)
		quote = new(big.Rat).Sub(notional, fee)
	}
	fill.PositionDelta = position.FloatString(10)
	fill.QuoteCashDelta = quote.FloatString(10)
	return fill
}

func buildProviderSnapshotIngestionResult(workspace Workspace, snapshot ProviderAccountSnapshot, request ProviderSnapshotIngestionRequest, now time.Time) ProviderSnapshotIngestionResult {
	result := ProviderSnapshotIngestionResult{GeneratedAt: now, Snapshot: snapshot, Findings: make([]PolicyFinding, 0, 6)}
	add := func(severity string, code string, message string) {
		result.Findings = append(result.Findings, PolicyFinding{Severity: severity, Code: code, Message: message})
	}
	if snapshot.Provider == "" {
		add("blocker", "provider_required", "Provider account snapshots require a normalized provider key.")
	}
	if len(snapshot.Balances) == 0 && len(snapshot.Fills) == 0 {
		add("blocker", "snapshot_empty", "Provider account snapshots require at least one balance or fill row.")
	}
	if snapshot.ExchangeAccountID != "" {
		if _, ok := findExchange(workspace.ExchangeAccounts, snapshot.ExchangeAccountID); !ok {
			add("warning", "exchange_account_not_active", "The snapshot references an exchange account that is not currently active with accepted terms.")
		}
	}
	seen := existingProviderFillKeys(workspace.ProviderAccountSnapshots)
	for _, fill := range snapshot.Fills {
		key := providerFillKey(fill)
		if key == "" {
			add("warning", "fill_key_weak", "A fill row lacks fill_id, external_reference, client_order_id, and execution_id; double-counting protection is weaker for that row.")
		}
		if _, ok := seen[key]; ok && key != "" {
			result.DuplicateFills++
		} else {
			result.NewFills++
		}
	}
	if result.DuplicateFills > 0 {
		add("warning", "duplicate_provider_fills", fmt.Sprintf("%d fill rows were already present in previous provider snapshots and must not be counted again for PnL attribution.", result.DuplicateFills))
	}
	result.Allowed = !hasBlocker(result.Findings)
	if !result.Allowed {
		result.Snapshot.Status = ProviderSnapshotStatusRejected
	}
	return result
}

func appendProviderAccountSnapshot(snapshots []ProviderAccountSnapshot, snapshot ProviderAccountSnapshot, maxRecords int) []ProviderAccountSnapshot {
	out := make([]ProviderAccountSnapshot, 0, len(snapshots)+1)
	out = append(out, snapshot)
	for _, existing := range snapshots {
		if existing.ID == snapshot.ID {
			continue
		}
		out = append(out, existing)
	}
	if maxRecords <= 0 {
		maxRecords = 2000
	}
	if len(out) > maxRecords {
		out = out[:maxRecords]
	}
	return out
}

func portfolioStateFromProviderSnapshot(snapshot ProviderAccountSnapshot, quoteAsset string, now time.Time) PortfolioState {
	balances := append([]PortfolioBalance{}, snapshot.Balances...)
	for index := range balances {
		balances[index].Source = "provider_snapshot:" + snapshot.ID
		if balances[index].UpdatedAt.IsZero() {
			balances[index].UpdatedAt = snapshot.ObservedAt
		}
	}
	state := PortfolioState{ExchangeAccountID: snapshot.ExchangeAccountID, Provider: snapshot.Provider, QuoteAsset: normalizeAsset(quoteAsset), Balances: balances, Findings: []PolicyFinding{{Severity: "info", Code: "provider_snapshot_applied", Message: "Portfolio state was generated from a read-only provider balance/fill snapshot."}}}
	state.ID = stableID("portfolio_state_provider", snapshot.Provider, snapshot.ExchangeAccountID, snapshot.ID)
	return normalizePortfolioState(state, snapshot.ExchangeAccountID, snapshot.Provider, quoteAsset, now)
}

func existingProviderFillKeys(snapshots []ProviderAccountSnapshot) map[string]struct{} {
	keys := make(map[string]struct{})
	for _, snapshot := range snapshots {
		for _, fill := range snapshot.Fills {
			key := providerFillKey(fill)
			if key != "" {
				keys[key] = struct{}{}
			}
		}
	}
	return keys
}

func providerFillKey(fill ProviderAccountFill) string {
	parts := []string{normalizeProvider(fill.Provider), strings.TrimSpace(fill.ExchangeAccountID), strings.ToUpper(strings.TrimSpace(fill.Symbol)), strings.ToLower(strings.TrimSpace(fill.Side)), strings.TrimSpace(fill.FillID), strings.TrimSpace(fill.ExternalReference), strings.TrimSpace(fill.ClientOrderID), strings.TrimSpace(fill.ExecutionID), fill.TradeTime.UTC().Format(time.RFC3339Nano), strings.TrimSpace(fill.FilledAmount), strings.TrimSpace(fill.AveragePrice)}
	if strings.Join(parts[4:8], "") == "" && strings.TrimSpace(fill.FilledAmount) == "" {
		return ""
	}
	return digestStrings(parts...)
}

func providerSnapshotPayloadDigest(snapshot ProviderAccountSnapshot) string {
	copySnapshot := snapshot
	copySnapshot.ID = ""
	copySnapshot.PayloadDigestSHA256 = ""
	copySnapshot.CreatedAt = time.Time{}
	copySnapshot.UpdatedAt = time.Time{}
	data, err := json.Marshal(copySnapshot)
	if err != nil {
		return ""
	}
	return digestStrings(string(data))
}

func providerFillPayloadDigest(fill ProviderAccountFill) string {
	copyFill := fill
	copyFill.ID = ""
	copyFill.PayloadDigestSHA256 = ""
	data, err := json.Marshal(copyFill)
	if err != nil {
		return ""
	}
	return digestStrings(string(data))
}

func chooseProviderSnapshotAccount(workspace Workspace, request ProviderSnapshotPullRequest) (ExchangeAccount, bool) {
	if request.ExchangeAccountID != "" {
		return findExchange(workspace.ExchangeAccounts, request.ExchangeAccountID)
	}
	provider := normalizeProvider(request.Provider)
	for _, account := range workspace.ExchangeAccounts {
		if account.Status == "active" && account.TermsAccepted && account.Provider == provider {
			return account, true
		}
	}
	return ExchangeAccount{}, false
}

func parseProviderSnapshotCommand(value string) ([]string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, errors.New("provider snapshot command is empty")
	}
	var argv []string
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&argv); err != nil {
		return nil, fmt.Errorf("provider snapshot command must be a JSON argv array: %w", err)
	}
	if len(argv) == 0 || strings.TrimSpace(argv[0]) == "" {
		return nil, errors.New("provider snapshot command argv is empty")
	}
	for index := range argv {
		argv[index] = strings.TrimSpace(argv[index])
		if argv[index] == "" {
			return nil, fmt.Errorf("provider snapshot command argument %d is empty", index)
		}
	}
	return argv, nil
}

func expandProviderSnapshotCommand(argv []string, request ProviderSnapshotPullRequest) []string {
	out := append([]string{}, argv...)
	replacements := map[string]string{"{provider}": request.Provider, "{exchange_account_id}": request.ExchangeAccountID, "{endpoint_mode}": request.EndpointMode, "{quote_asset}": request.QuoteAsset, "{actor}": request.Actor}
	for index, arg := range out {
		for key, value := range replacements {
			arg = strings.ReplaceAll(arg, key, value)
		}
		out[index] = arg
	}
	return out
}

func runProviderSnapshotCommand(ctx context.Context, argv []string, request ProviderSnapshotPullRequest) (ProviderAccountSnapshot, string, error) {
	timeout := time.Duration(request.TimeoutSeconds) * time.Second
	if timeout <= 0 || timeout > 10*time.Minute {
		timeout = 90 * time.Second
	}
	maxOutput := request.MaxOutputBytes
	if maxOutput <= 0 || maxOutput > 4<<20 {
		maxOutput = 1 << 20
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	var stdout limitedProviderSnapshotBuffer
	var stderr limitedProviderSnapshotBuffer
	stdout.maxBytes = int(maxOutput)
	stderr.maxBytes = 64 << 10
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ProviderAccountSnapshot{}, stderr.String(), ctx.Err()
		}
		return ProviderAccountSnapshot{}, stderr.String(), err
	}
	decoder := json.NewDecoder(bytes.NewReader(stdout.Bytes()))
	decoder.DisallowUnknownFields()
	var snapshot ProviderAccountSnapshot
	if err := decoder.Decode(&snapshot); err != nil {
		return ProviderAccountSnapshot{}, stderr.String(), fmt.Errorf("provider snapshot stdout did not match schema: %w", err)
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return ProviderAccountSnapshot{}, stderr.String(), errors.New("provider snapshot stdout contains trailing JSON data")
	}
	return snapshot, stderr.String(), nil
}

type limitedProviderSnapshotBuffer struct {
	buf       bytes.Buffer
	maxBytes  int
	truncated bool
}

func (b *limitedProviderSnapshotBuffer) Write(p []byte) (int, error) {
	if b.maxBytes <= 0 {
		return len(p), nil
	}
	remaining := b.maxBytes - b.buf.Len()
	if remaining <= 0 {
		b.truncated = true
		return len(p), nil
	}
	if len(p) > remaining {
		_, _ = b.buf.Write(p[:remaining])
		b.truncated = true
		return len(p), nil
	}
	_, _ = b.buf.Write(p)
	return len(p), nil
}

func (b *limitedProviderSnapshotBuffer) Bytes() []byte { return b.buf.Bytes() }

func (b *limitedProviderSnapshotBuffer) String() string {
	value := b.buf.String()
	if b.truncated {
		return value + "...[truncated]"
	}
	return value
}

func sortedProviderSnapshots(snapshots []ProviderAccountSnapshot) []ProviderAccountSnapshot {
	out := append([]ProviderAccountSnapshot{}, snapshots...)
	sort.SliceStable(out, func(i int, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}
