package cryptoops

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"
)

const (
	// ProviderPnLAttributionStatusImported marks a persisted attribution row derived from a non-duplicate provider fill.
	ProviderPnLAttributionStatusImported = "imported"
	// ProviderPnLAttributionStatusDuplicate marks a preview row that was already present in the attribution ledger.
	ProviderPnLAttributionStatusDuplicate = "duplicate"
	// ProviderPnLAttributionSourceProviderSnapshot identifies attribution rows derived from ProviderAccountSnapshot fills.
	ProviderPnLAttributionSourceProviderSnapshot = "provider_snapshot"
)

// ProviderPnLAttributionRecord stores one deduplicated no-secret realized cash-flow row derived from a provider fill.
type ProviderPnLAttributionRecord struct {
	// ID is the stable local attribution identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this attribution row was created locally.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when this row was last normalized or re-imported.
	UpdatedAt time.Time `json:"updated_at"`
	// Status is imported or duplicate for preview rows.
	Status string `json:"status"`
	// Source identifies the no-secret source family that produced this attribution row.
	Source string `json:"source"`
	// SnapshotID identifies the provider account snapshot that contained the source fill.
	SnapshotID string `json:"snapshot_id,omitempty"`
	// FillID stores the provider fill id when available.
	FillID string `json:"fill_id,omitempty"`
	// FillKeySHA256 is the stable duplicate key used to prevent repeated PnL attribution.
	FillKeySHA256 string `json:"fill_key_sha256"`
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// ExchangeAccountID identifies the local exchange account represented by the source fill.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// StrategyApplicationID links the fill to an auto-trading strategy application when a live execution can be matched.
	StrategyApplicationID string `json:"strategy_application_id,omitempty"`
	// ExecutionID links the fill to a locally submitted live execution when known.
	ExecutionID string `json:"execution_id,omitempty"`
	// ClientOrderID stores the provider-visible client order idempotency key when available.
	ClientOrderID string `json:"client_order_id,omitempty"`
	// ExternalReference stores a provider order, trade, or transaction id without credentials.
	ExternalReference string `json:"external_reference,omitempty"`
	// TradeTime is the provider-reported execution time when available.
	TradeTime time.Time `json:"trade_time,omitempty"`
	// Symbol is the provider-visible market symbol.
	Symbol string `json:"symbol,omitempty"`
	// Side is buy or sell.
	Side string `json:"side,omitempty"`
	// BaseAsset is the normalized asset whose position changed.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset is the normalized quote or cash asset whose balance changed.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// FilledAmount is the provider-reported base quantity.
	FilledAmount string `json:"filled_amount,omitempty"`
	// AveragePrice is the provider-reported average fill price.
	AveragePrice string `json:"average_price,omitempty"`
	// Notional is the positive quote notional derived from amount times price when parseable.
	Notional string `json:"notional,omitempty"`
	// BaseDelta is the signed base-asset position delta.
	BaseDelta string `json:"base_delta,omitempty"`
	// QuoteCashDelta is the signed quote-asset cash delta after fees when the fee is in the quote asset.
	QuoteCashDelta string `json:"quote_cash_delta,omitempty"`
	// FeeAmount is the provider-reported fee amount.
	FeeAmount string `json:"fee_amount,omitempty"`
	// FeeAsset is the normalized asset used for the provider fee.
	FeeAsset string `json:"fee_asset,omitempty"`
	// PayloadDigestSHA256 fingerprints the normalized no-secret attribution row for audit replay.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
	// Findings lists attribution warnings, such as weak fill keys or unparseable decimals.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderPnLAssetSummary aggregates position, cash-flow, and fee counters for one asset.
type ProviderPnLAssetSummary struct {
	// Asset is the normalized asset symbol summarized by this row.
	Asset string `json:"asset"`
	// BaseDelta sums signed base deltas for fills where the asset is the base side.
	BaseDelta string `json:"base_delta,omitempty"`
	// QuoteCashDelta sums signed quote cash deltas for fills where the asset is the quote side.
	QuoteCashDelta string `json:"quote_cash_delta,omitempty"`
	// FeePaid sums fees charged in this asset.
	FeePaid string `json:"fee_paid,omitempty"`
	// FillCount counts attribution rows that affected this asset.
	FillCount int `json:"fill_count"`
}

// ProviderPnLAttributionRequest controls previewing and persisting the deduplicated PnL attribution ledger.
type ProviderPnLAttributionRequest struct {
	// Provider optionally limits attribution to a single provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID optionally limits attribution to a single local exchange account.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Persist controls whether newly derived rows are written to the workspace.
	Persist bool `json:"persist"`
	// Rebuild controls whether existing rows for the selected scope are replaced before persistence.
	Rebuild bool `json:"rebuild"`
	// Actor identifies the UI, CLI, or automation surface that requested attribution.
	Actor string `json:"actor,omitempty"`
}

// ProviderPnLAttributionResult returns the generated attribution rows and summary counters.
type ProviderPnLAttributionResult struct {
	// GeneratedAt is the UTC time when this report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether attribution could be safely built for the requested scope.
	Allowed bool `json:"allowed"`
	// Persisted reports whether new attribution rows were saved to the workspace.
	Persisted bool `json:"persisted"`
	// Provider is the normalized provider filter used for this report.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID is the local exchange-account filter used for this report.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// NewRows counts attribution rows not already present in the persisted ledger.
	NewRows int `json:"new_rows"`
	// DuplicateRows counts source fills that were skipped because their fill key was already attributed.
	DuplicateRows int `json:"duplicate_rows"`
	// Records lists the derived attribution rows for preview or persistence diagnostics.
	Records []ProviderPnLAttributionRecord `json:"records"`
	// AssetSummary stores per-asset aggregate deltas derived from Records.
	AssetSummary []ProviderPnLAssetSummary `json:"asset_summary"`
	// Findings lists validation and attribution diagnostics.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderSnapshotFixture validates a recorded exchange snapshot against expected no-secret reconciliation properties.
type ProviderSnapshotFixture struct {
	// Name is a stable fixture name used in reports.
	Name string `json:"name"`
	// Snapshot is the no-secret provider snapshot fixture payload.
	Snapshot ProviderAccountSnapshot `json:"snapshot"`
	// ExpectedProvider optionally asserts the normalized provider key.
	ExpectedProvider string `json:"expected_provider,omitempty"`
	// ExpectedBalanceAssets lists assets that must appear in the snapshot balance rows.
	ExpectedBalanceAssets []string `json:"expected_balance_assets,omitempty"`
	// ExpectedFillCount optionally asserts the number of fill rows when positive.
	ExpectedFillCount int `json:"expected_fill_count,omitempty"`
	// ExpectedDuplicateFillKeys optionally asserts duplicate keys that should already collide within the fixture itself.
	ExpectedDuplicateFillKeys int `json:"expected_duplicate_fill_keys,omitempty"`
	// RequireFees requires every fill to expose fee amount and fee asset.
	RequireFees bool `json:"require_fees,omitempty"`
	// RequireTimestamps requires every fill to expose a trade timestamp.
	RequireTimestamps bool `json:"require_timestamps,omitempty"`
}

// ProviderSnapshotFixtureReport summarizes validation of recorded provider balance/fill fixtures.
type ProviderSnapshotFixtureReport struct {
	// GeneratedAt is the UTC time when fixture validation ran.
	GeneratedAt time.Time `json:"generated_at"`
	// FixtureCount is the number of fixtures evaluated.
	FixtureCount int `json:"fixture_count"`
	// Passed reports whether all fixtures passed blocker-free validation.
	Passed bool `json:"passed"`
	// Findings lists fixture-specific warnings and blockers.
	Findings []PolicyFinding `json:"findings"`
}

// ProviderPnLAttributions returns the current persisted no-secret provider PnL attribution ledger.
func (s *Store) ProviderPnLAttributions() ([]ProviderPnLAttributionRecord, error) {
	if s == nil {
		return nil, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	return append([]ProviderPnLAttributionRecord{}, workspace.ProviderPnLAttributions...), nil
}

// BuildProviderPnLAttributionLedger derives deduplicated realized cash-flow rows from persisted provider snapshots.
func (s *Store) BuildProviderPnLAttributionLedger(request ProviderPnLAttributionRequest) (ProviderPnLAttributionResult, error) {
	if s == nil {
		return ProviderPnLAttributionResult{}, errors.New("crypto store is disabled")
	}
	request = normalizeProviderPnLAttributionRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return ProviderPnLAttributionResult{}, err
	}
	result := buildProviderPnLAttributionResult(workspace, request, time.Now().UTC())
	if !result.Allowed || !request.Persist {
		return result, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err = s.loadLocked()
	if err != nil {
		return ProviderPnLAttributionResult{}, err
	}
	workspace.ensure()
	rows := workspace.ProviderPnLAttributions
	if request.Rebuild {
		rows = removeProviderPnLAttributionScope(rows, request.Provider, request.ExchangeAccountID)
	}
	existing := existingProviderPnLKeys(rows)
	persisted := 0
	for _, row := range result.Records {
		if row.Status == ProviderPnLAttributionStatusDuplicate {
			continue
		}
		if _, ok := existing[row.FillKeySHA256]; ok {
			continue
		}
		rows = append([]ProviderPnLAttributionRecord{row}, rows...)
		existing[row.FillKeySHA256] = struct{}{}
		persisted++
	}
	if len(rows) > s.maxActions {
		rows = rows[:s.maxActions]
	}
	workspace.ProviderPnLAttributions = rows
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return ProviderPnLAttributionResult{}, err
	}
	result.Persisted = persisted > 0
	return result, nil
}

// ValidateProviderSnapshotFixtures checks recorded exchange balance/fill fixtures against schema-level expectations.
func ValidateProviderSnapshotFixtures(fixtures []ProviderSnapshotFixture, now time.Time) ProviderSnapshotFixtureReport {
	report := ProviderSnapshotFixtureReport{GeneratedAt: now.UTC(), FixtureCount: len(fixtures), Passed: true, Findings: []PolicyFinding{}}
	add := func(severity string, code string, message string) {
		report.Findings = append(report.Findings, PolicyFinding{Severity: severity, Code: code, Message: message})
		if severity == "blocker" {
			report.Passed = false
		}
	}
	if len(fixtures) == 0 {
		add("blocker", "provider_fixtures_required", "At least one recorded provider snapshot fixture is required.")
		return report
	}
	for index, fixture := range fixtures {
		name := strings.TrimSpace(fixture.Name)
		if name == "" {
			name = fmt.Sprintf("fixture_%d", index+1)
		}
		originalFills := append([]ProviderAccountFill{}, fixture.Snapshot.Fills...)
		snapshot := normalizeProviderAccountSnapshot(fixture.Snapshot, ProviderSnapshotIngestionRequest{}, now)
		if snapshot.Provider == "" {
			add("blocker", "provider_required", name+": fixture snapshot requires provider.")
		}
		if fixture.ExpectedProvider != "" && snapshot.Provider != normalizeProvider(fixture.ExpectedProvider) {
			add("blocker", "provider_mismatch", name+": provider did not match expected provider.")
		}
		if fixture.ExpectedFillCount > 0 && len(snapshot.Fills) != fixture.ExpectedFillCount {
			add("blocker", "fill_count_mismatch", fmt.Sprintf("%s: expected %d fills, got %d.", name, fixture.ExpectedFillCount, len(snapshot.Fills)))
		}
		balanceAssets := map[string]struct{}{}
		for _, balance := range snapshot.Balances {
			balanceAssets[normalizeAsset(balance.Asset)] = struct{}{}
		}
		for _, asset := range fixture.ExpectedBalanceAssets {
			if _, ok := balanceAssets[normalizeAsset(asset)]; !ok {
				add("blocker", "balance_asset_missing", name+": expected balance asset missing: "+normalizeAsset(asset))
			}
		}
		fillKeys := map[string]int{}
		for fillIndex, fill := range snapshot.Fills {
			originalTradeTimeMissing := fillIndex < len(originalFills) && originalFills[fillIndex].TradeTime.IsZero()
			key := providerFillKey(fill)
			if key == "" {
				add("warning", "weak_fill_key", name+": fill has no strong provider/execution key.")
			}
			fillKeys[key]++
			if fixture.RequireFees && (strings.TrimSpace(fill.FeeAmount) == "" || strings.TrimSpace(fill.FeeAsset) == "") {
				add("blocker", "fee_missing", name+": every fill must include fee amount and fee asset.")
			}
			if fixture.RequireTimestamps && originalTradeTimeMissing {
				add("blocker", "trade_time_missing", name+": every fill must include trade_time.")
			}
		}
		duplicates := 0
		for key, count := range fillKeys {
			if key != "" && count > 1 {
				duplicates += count - 1
			}
		}
		if fixture.ExpectedDuplicateFillKeys > 0 && duplicates != fixture.ExpectedDuplicateFillKeys {
			add("blocker", "duplicate_fill_key_mismatch", fmt.Sprintf("%s: expected %d duplicate fill keys, got %d.", name, fixture.ExpectedDuplicateFillKeys, duplicates))
		}
	}
	return report
}

func normalizeProviderPnLAttributionRequest(request ProviderPnLAttributionRequest) ProviderPnLAttributionRequest {
	request.Provider = normalizeProvider(request.Provider)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.Actor = bounded(strings.TrimSpace(request.Actor), 80)
	return request
}

func buildProviderPnLAttributionResult(workspace Workspace, request ProviderPnLAttributionRequest, now time.Time) ProviderPnLAttributionResult {
	result := ProviderPnLAttributionResult{GeneratedAt: now, Allowed: true, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, Records: []ProviderPnLAttributionRecord{}, Findings: []PolicyFinding{}}
	add := func(severity string, code string, message string) {
		result.Findings = append(result.Findings, PolicyFinding{Severity: severity, Code: code, Message: message})
		if severity == "blocker" {
			result.Allowed = false
		}
	}
	if len(workspace.ProviderAccountSnapshots) == 0 {
		add("blocker", "provider_snapshots_required", "Provider PnL attribution requires at least one persisted provider account snapshot.")
		return result
	}
	existing := existingProviderPnLKeys(workspace.ProviderPnLAttributions)
	seenInBuild := map[string]struct{}{}
	applicationByExecution := mapLiveExecutionToStrategyApplication(workspace.AutoTradingRuns)
	for _, snapshot := range workspace.ProviderAccountSnapshots {
		if request.Provider != "" && snapshot.Provider != request.Provider {
			continue
		}
		if request.ExchangeAccountID != "" && snapshot.ExchangeAccountID != request.ExchangeAccountID {
			continue
		}
		if snapshot.Status != "" && snapshot.Status != ProviderSnapshotStatusImported {
			continue
		}
		for _, fill := range snapshot.Fills {
			key := providerFillKey(fill)
			if key == "" {
				result.Findings = append(result.Findings, PolicyFinding{Severity: "warning", Code: "weak_fill_key_skipped", Message: "A provider fill was skipped because its duplicate key is too weak for persisted PnL attribution."})
				continue
			}
			row := providerPnLAttributionFromFill(snapshot, fill, applicationByExecution, now)
			if _, ok := existing[key]; ok {
				row.Status = ProviderPnLAttributionStatusDuplicate
				result.DuplicateRows++
			} else if _, ok := seenInBuild[key]; ok {
				row.Status = ProviderPnLAttributionStatusDuplicate
				result.DuplicateRows++
			} else {
				result.NewRows++
				seenInBuild[key] = struct{}{}
			}
			result.Records = append(result.Records, row)
		}
	}
	if len(result.Records) == 0 {
		add("warning", "no_attributable_fills", "No provider fills matched the requested attribution scope.")
	}
	result.AssetSummary = summarizeProviderPnLAssets(result.Records)
	sort.SliceStable(result.Records, func(left int, right int) bool {
		return result.Records[left].CreatedAt.After(result.Records[right].CreatedAt)
	})
	return result
}

func providerPnLAttributionFromFill(snapshot ProviderAccountSnapshot, fill ProviderAccountFill, applicationByExecution map[string]string, now time.Time) ProviderPnLAttributionRecord {
	key := providerFillKey(fill)
	fill = normalizeProviderAccountFill(fill, snapshot, now)
	record := ProviderPnLAttributionRecord{ID: stableID("provider_pnl", key), CreatedAt: now, UpdatedAt: now, Status: ProviderPnLAttributionStatusImported, Source: ProviderPnLAttributionSourceProviderSnapshot, SnapshotID: snapshot.ID, FillID: fill.FillID, FillKeySHA256: key, Provider: fill.Provider, ExchangeAccountID: fill.ExchangeAccountID, StrategyApplicationID: applicationByExecution[fill.ExecutionID], ExecutionID: fill.ExecutionID, ClientOrderID: fill.ClientOrderID, ExternalReference: fill.ExternalReference, TradeTime: fill.TradeTime, Symbol: fill.Symbol, Side: fill.Side, BaseAsset: fill.BaseAsset, QuoteAsset: fill.QuoteAsset, FilledAmount: fill.FilledAmount, AveragePrice: fill.AveragePrice, BaseDelta: fill.PositionDelta, QuoteCashDelta: fill.QuoteCashDelta, FeeAmount: fill.FeeAmount, FeeAsset: fill.FeeAsset, Findings: append([]PolicyFinding{}, fill.Findings...)}
	if filled, okFilled := parseDecimalAmount(fill.FilledAmount); okFilled {
		if price, okPrice := parseDecimalAmount(fill.AveragePrice); okPrice {
			record.Notional = new(big.Rat).Mul(filled, price).FloatString(10)
		}
	}
	if record.Notional == "" {
		record.Findings = append(record.Findings, PolicyFinding{Severity: "warning", Code: "notional_unavailable", Message: "Fill amount or average price could not be parsed for notional attribution."})
	}
	record.PayloadDigestSHA256 = providerPnLAttributionPayloadDigest(record)
	return record
}

func summarizeProviderPnLAssets(records []ProviderPnLAttributionRecord) []ProviderPnLAssetSummary {
	type acc struct {
		base, quote, fee *big.Rat
		count            int
	}
	byAsset := map[string]*acc{}
	ensure := func(asset string) *acc {
		asset = normalizeAsset(asset)
		if asset == "" {
			asset = "UNKNOWN"
		}
		if byAsset[asset] == nil {
			byAsset[asset] = &acc{base: new(big.Rat), quote: new(big.Rat), fee: new(big.Rat)}
		}
		return byAsset[asset]
	}
	for _, record := range records {
		if record.Status == ProviderPnLAttributionStatusDuplicate {
			continue
		}
		if delta, ok := parseSignedRat(record.BaseDelta); ok {
			row := ensure(record.BaseAsset)
			row.base.Add(row.base, delta)
			row.count++
		}
		if delta, ok := parseSignedRat(record.QuoteCashDelta); ok {
			row := ensure(record.QuoteAsset)
			row.quote.Add(row.quote, delta)
			row.count++
		}
		if fee, ok := parseDecimalAmount(record.FeeAmount); ok {
			row := ensure(record.FeeAsset)
			row.fee.Add(row.fee, fee)
			row.count++
		}
	}
	assets := make([]string, 0, len(byAsset))
	for asset := range byAsset {
		assets = append(assets, asset)
	}
	sort.Strings(assets)
	out := make([]ProviderPnLAssetSummary, 0, len(assets))
	for _, asset := range assets {
		row := byAsset[asset]
		out = append(out, ProviderPnLAssetSummary{Asset: asset, BaseDelta: row.base.FloatString(10), QuoteCashDelta: row.quote.FloatString(10), FeePaid: row.fee.FloatString(10), FillCount: row.count})
	}
	return out
}

func mapLiveExecutionToStrategyApplication(runs []AutoTradingRunRecord) map[string]string {
	out := map[string]string{}
	for _, run := range runs {
		for _, decision := range run.Decisions {
			if decision.LiveExecutionID != "" && run.StrategyApplicationID != "" {
				out[decision.LiveExecutionID] = run.StrategyApplicationID
			}
		}
	}
	return out
}

func existingProviderPnLKeys(rows []ProviderPnLAttributionRecord) map[string]struct{} {
	out := map[string]struct{}{}
	for _, row := range rows {
		if row.FillKeySHA256 != "" && row.Status != ProviderPnLAttributionStatusDuplicate {
			out[row.FillKeySHA256] = struct{}{}
		}
	}
	return out
}

func removeProviderPnLAttributionScope(rows []ProviderPnLAttributionRecord, provider string, accountID string) []ProviderPnLAttributionRecord {
	out := make([]ProviderPnLAttributionRecord, 0, len(rows))
	for _, row := range rows {
		if provider != "" && row.Provider != provider {
			out = append(out, row)
			continue
		}
		if accountID != "" && row.ExchangeAccountID != accountID {
			out = append(out, row)
			continue
		}
		if provider == "" && accountID == "" {
			continue
		}
	}
	return out
}

func parseSignedRat(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, ",_") {
		return nil, false
	}
	rat, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, false
	}
	return rat, true
}

func providerPnLAttributionPayloadDigest(record ProviderPnLAttributionRecord) string {
	copyRecord := record
	copyRecord.ID = ""
	copyRecord.PayloadDigestSHA256 = ""
	copyRecord.CreatedAt = time.Time{}
	copyRecord.UpdatedAt = time.Time{}
	data, err := json.Marshal(copyRecord)
	if err != nil {
		return ""
	}
	return digestStrings(string(data))
}
