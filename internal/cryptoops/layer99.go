package cryptoops

import (
	"errors"
	"math/big"
	"sort"
	"strings"
	"time"
)

const (
	// CostBasisModeFIFO consumes open acquisition lots in chronological order.
	CostBasisModeFIFO = "fifo"
	// CostBasisModeLIFO consumes open acquisition lots in reverse chronological order.
	CostBasisModeLIFO = "lifo"
	// CostBasisModeAverageCost maintains one rolling weighted-average lot per asset and quote pair.
	CostBasisModeAverageCost = "average_cost"
	// ProviderLivePolicyStatusAllowed marks a provider whose direct live adapter is not locally policy-blocked.
	ProviderLivePolicyStatusAllowed = "allowed"
	// ProviderLivePolicyStatusManualReview marks a provider that needs deployment-specific contract and market-health review.
	ProviderLivePolicyStatusManualReview = "manual_review"
	// ProviderLivePolicyStatusRestricted marks a provider that is blocked by local policy before signing or submission.
	ProviderLivePolicyStatusRestricted = "restricted"
)

// ProviderPnLCostBasisRequest controls local lot-based cost-basis attribution for provider fills.
type ProviderPnLCostBasisRequest struct {
	// Provider optionally limits the report to one normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID optionally limits the report to one local exchange account.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// BaseAsset optionally limits the report to one base asset.
	BaseAsset string `json:"base_asset,omitempty"`
	// QuoteAsset optionally limits the report to one quote asset.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// Mode is fifo, lifo, or average_cost.
	Mode string `json:"mode,omitempty"`
	// IncludeOpenLots controls whether detailed remaining acquisition lots are returned.
	IncludeOpenLots bool `json:"include_open_lots"`
	// MarkPrices maps asset, symbol, or asset+quote keys to quote prices for unrealized PnL.
	MarkPrices map[string]string `json:"mark_prices,omitempty"`
	// Rows supplies an optional in-memory attribution ledger; when empty, persisted workspace rows are used.
	Rows []ProviderPnLAttributionRecord `json:"rows,omitempty"`
}

// ProviderPnLCostBasisLot records a remaining acquisition lot after realized dispositions have been matched.
type ProviderPnLCostBasisLot struct {
	// ID is a deterministic local lot identifier derived from the source fill.
	ID string `json:"id"`
	// Asset is the base asset held by this lot.
	Asset string `json:"asset"`
	// QuoteAsset is the cash or quote asset used for cost attribution.
	QuoteAsset string `json:"quote_asset"`
	// SourceFillKeySHA256 identifies the source provider fill without storing provider credentials.
	SourceFillKeySHA256 string `json:"source_fill_key_sha256,omitempty"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the local exchange account represented by the source fill.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// AcquiredAt is the provider trade time used for FIFO or LIFO ordering.
	AcquiredAt time.Time `json:"acquired_at,omitempty"`
	// OriginalQuantity is the net base quantity originally assigned to the lot.
	OriginalQuantity string `json:"original_quantity"`
	// RemainingQuantity is the base quantity not yet matched to a disposition.
	RemainingQuantity string `json:"remaining_quantity"`
	// UnitCost is the quote-asset cost per base unit.
	UnitCost string `json:"unit_cost"`
	// RemainingCost is the quote-asset cost still attached to the remaining quantity.
	RemainingCost string `json:"remaining_cost"`
	// Findings lists lot-local attribution caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderPnLCostBasisLotUse records how much of one lot was consumed by one sell disposition.
type ProviderPnLCostBasisLotUse struct {
	// LotID identifies the acquisition lot consumed by the disposition.
	LotID string `json:"lot_id"`
	// Quantity is the base quantity consumed from the lot.
	Quantity string `json:"quantity"`
	// Cost is the quote-asset cost allocated from the lot.
	Cost string `json:"cost"`
}

// ProviderPnLCostBasisDisposition records one realized sell-side cost-basis attribution.
type ProviderPnLCostBasisDisposition struct {
	// SellFillKeySHA256 identifies the source sell fill without storing provider credentials.
	SellFillKeySHA256 string `json:"sell_fill_key_sha256,omitempty"`
	// Provider is the normalized exchange provider.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID identifies the local exchange account represented by the sell fill.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// Asset is the base asset sold by this disposition.
	Asset string `json:"asset"`
	// QuoteAsset is the quote asset used for proceeds and cost-basis accounting.
	QuoteAsset string `json:"quote_asset"`
	// TradeTime is the provider-reported sell execution time when available.
	TradeTime time.Time `json:"trade_time,omitempty"`
	// Quantity is the base quantity sold.
	Quantity string `json:"quantity"`
	// Proceeds is the positive quote-asset amount received after quote-asset fees when available.
	Proceeds string `json:"proceeds"`
	// AllocatedCost is the cost basis consumed from open acquisition lots.
	AllocatedCost string `json:"allocated_cost"`
	// RealizedPnL is proceeds minus allocated cost.
	RealizedPnL string `json:"realized_pnl"`
	// AverageExitPrice is proceeds divided by sold quantity.
	AverageExitPrice string `json:"average_exit_price,omitempty"`
	// Lots lists the acquisition lots consumed by this disposition.
	Lots []ProviderPnLCostBasisLotUse `json:"lots,omitempty"`
	// Findings lists disposition-local attribution caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderPnLCostBasisAssetReport summarizes realized and unrealized PnL for one base/quote pair.
type ProviderPnLCostBasisAssetReport struct {
	// Asset is the normalized base asset.
	Asset string `json:"asset"`
	// QuoteAsset is the quote asset used for cost and PnL reporting.
	QuoteAsset string `json:"quote_asset"`
	// Mode is the cost-basis matching mode used for this report.
	Mode string `json:"mode"`
	// BoughtQuantity is the total base quantity assigned to acquisition lots.
	BoughtQuantity string `json:"bought_quantity"`
	// SoldQuantity is the total base quantity matched to sell dispositions.
	SoldQuantity string `json:"sold_quantity"`
	// RemainingQuantity is the base quantity still open after all dispositions.
	RemainingQuantity string `json:"remaining_quantity"`
	// CostBasis is the quote-asset cost still attached to open lots.
	CostBasis string `json:"cost_basis"`
	// AverageCost is cost_basis divided by remaining_quantity when a position remains.
	AverageCost string `json:"average_cost,omitempty"`
	// RealizedPnL is the cumulative proceeds minus allocated cost for matched sells.
	RealizedPnL string `json:"realized_pnl"`
	// UnrealizedPnL is marked value minus open cost basis when a mark price is supplied.
	UnrealizedPnL string `json:"unrealized_pnl,omitempty"`
	// MarkPrice is the mark price used for unrealized PnL.
	MarkPrice string `json:"mark_price,omitempty"`
	// OpenLots lists remaining acquisition lots when IncludeOpenLots is true.
	OpenLots []ProviderPnLCostBasisLot `json:"open_lots,omitempty"`
	// Dispositions lists realized sell-side cost-basis matches.
	Dispositions []ProviderPnLCostBasisDisposition `json:"dispositions,omitempty"`
	// Findings lists report-local caveats and validation warnings.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderPnLCostBasisReport returns deterministic local realized/unrealized attribution for provider fills.
type ProviderPnLCostBasisReport struct {
	// GeneratedAt is the UTC time when this report was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// Mode is fifo, lifo, or average_cost.
	Mode string `json:"mode"`
	// Provider is the normalized provider filter used for the report.
	Provider string `json:"provider,omitempty"`
	// ExchangeAccountID is the exchange-account filter used for the report.
	ExchangeAccountID string `json:"exchange_account_id,omitempty"`
	// QuoteAsset is the quote-asset filter used for the report.
	QuoteAsset string `json:"quote_asset,omitempty"`
	// AssetReports lists per-asset cost-basis summaries.
	AssetReports []ProviderPnLCostBasisAssetReport `json:"asset_reports"`
	// TotalRealizedPnL sums realized PnL across all included asset reports.
	TotalRealizedPnL string `json:"total_realized_pnl"`
	// TotalUnrealizedPnL sums unrealized PnL across reports that supplied mark prices.
	TotalUnrealizedPnL string `json:"total_unrealized_pnl,omitempty"`
	// Findings lists request-level caveats and validation warnings.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the accounting boundary for operators.
	Explanation string `json:"explanation"`
}

// ProviderOperationalReadinessRequest filters the live-provider readiness matrix.
type ProviderOperationalReadinessRequest struct {
	// Provider optionally limits the readiness matrix to one provider.
	Provider string `json:"provider,omitempty"`
	// EndpointMode is sandbox or production and controls sandbox support checks.
	EndpointMode string `json:"endpoint_mode,omitempty"`
}

// ProviderOperationalReadinessRow describes one provider's direct-live and policy readiness state.
type ProviderOperationalReadinessRow struct {
	// Provider is the normalized exchange provider key.
	Provider string `json:"provider"`
	// DisplayName is the operator-facing provider name from the connector manifest.
	DisplayName string `json:"display_name"`
	// PolicyStatus is allowed, manual_review, or restricted.
	PolicyStatus string `json:"policy_status"`
	// DirectLiveClient reports whether the in-process direct order client is available and policy-allowed.
	DirectLiveClient bool `json:"direct_live_client"`
	// LifecycleClient reports whether status, cancel, and replace clients are available and policy-allowed.
	LifecycleClient bool `json:"lifecycle_client"`
	// SandboxSupported reports whether sandbox endpoint mode is supported by the in-process client.
	SandboxSupported bool `json:"sandbox_supported"`
	// Accounts counts registered local exchange accounts for this provider.
	Accounts int `json:"accounts"`
	// ActiveAccounts counts registered active local exchange accounts for this provider.
	ActiveAccounts int `json:"active_accounts"`
	// MetadataRows counts active symbol-metadata rows for this provider.
	MetadataRows int `json:"metadata_rows"`
	// MissingControls lists controls still required before automated trading should run.
	MissingControls []string `json:"missing_controls,omitempty"`
	// RequiredOperatorControls lists non-code controls that must remain deployment-owned.
	RequiredOperatorControls []string `json:"required_operator_controls"`
	// Findings lists provider-local policy and readiness caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
}

// ProviderOperationalReadinessReport summarizes direct-live provider readiness across the workspace.
type ProviderOperationalReadinessReport struct {
	// GeneratedAt is the UTC time when the report was generated.
	GeneratedAt time.Time `json:"generated_at"`
	// EndpointMode is the requested endpoint mode.
	EndpointMode string `json:"endpoint_mode"`
	// Rows lists provider-level readiness entries.
	Rows []ProviderOperationalReadinessRow `json:"rows"`
	// Summary stores compact count-by-status and capability totals.
	Summary map[string]int `json:"summary"`
	// Findings lists report-level caveats.
	Findings []PolicyFinding `json:"findings,omitempty"`
	// Explanation describes the policy boundary for direct-live trading.
	Explanation string `json:"explanation"`
}

type costBasisWorkingLot struct {
	id          string
	asset       string
	quote       string
	fillKey     string
	provider    string
	accountID   string
	acquiredAt  time.Time
	originalQty *big.Rat
	remaining   *big.Rat
	cost        *big.Rat
	findings    []PolicyFinding
}

type costBasisAssetState struct {
	asset        string
	quote        string
	lots         []costBasisWorkingLot
	bought       *big.Rat
	sold         *big.Rat
	realized     *big.Rat
	dispositions []ProviderPnLCostBasisDisposition
	findings     []PolicyFinding
}

// BuildProviderPnLCostBasisReport builds a persisted-workspace cost-basis report unless request.Rows supplies an explicit ledger.
func (s *Store) BuildProviderPnLCostBasisReport(request ProviderPnLCostBasisRequest) (ProviderPnLCostBasisReport, error) {
	if s == nil {
		return ProviderPnLCostBasisReport{}, errors.New("crypto store is disabled")
	}
	request = normalizeProviderPnLCostBasisRequest(request)
	if len(request.Rows) > 0 {
		return BuildProviderPnLCostBasisReport(request.Rows, request, time.Now().UTC()), nil
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return ProviderPnLCostBasisReport{}, err
	}
	return BuildProviderPnLCostBasisReport(workspace.ProviderPnLAttributions, request, time.Now().UTC()), nil
}

// BuildProviderPnLCostBasisReport converts normalized fill attribution rows into FIFO, LIFO, or average-cost PnL.
func BuildProviderPnLCostBasisReport(rows []ProviderPnLAttributionRecord, request ProviderPnLCostBasisRequest, now time.Time) ProviderPnLCostBasisReport {
	request = normalizeProviderPnLCostBasisRequest(request)
	report := ProviderPnLCostBasisReport{GeneratedAt: now, Mode: request.Mode, Provider: request.Provider, ExchangeAccountID: request.ExchangeAccountID, QuoteAsset: request.QuoteAsset, AssetReports: []ProviderPnLCostBasisAssetReport{}, TotalRealizedPnL: "0.0000000000", Explanation: "This report is a local no-secret accounting view. It uses provider fill attribution rows and never signs, submits, withdraws, or stores raw exchange secrets."}
	states := map[string]*costBasisAssetState{}
	ordered := append([]ProviderPnLAttributionRecord{}, rows...)
	sort.SliceStable(ordered, func(left int, right int) bool {
		leftTime := costBasisRowTime(ordered[left])
		rightTime := costBasisRowTime(ordered[right])
		if !leftTime.Equal(rightTime) {
			return leftTime.Before(rightTime)
		}
		if ordered[left].ID != ordered[right].ID {
			return ordered[left].ID < ordered[right].ID
		}
		return ordered[left].FillKeySHA256 < ordered[right].FillKeySHA256
	})
	for _, row := range ordered {
		if !costBasisRowInScope(row, request) {
			continue
		}
		asset := normalizeAsset(row.BaseAsset)
		quote := normalizeAsset(row.QuoteAsset)
		if asset == "" || quote == "" {
			report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "cost_basis_asset_missing", Message: "A PnL attribution row was skipped because base_asset or quote_asset is missing."})
			continue
		}
		state := ensureCostBasisState(states, asset, quote)
		side := costBasisRowSide(row)
		switch side {
		case ActionBuy:
			applyCostBasisBuy(state, row, request)
		case ActionSell:
			applyCostBasisSell(state, row, request)
		default:
			state.findings = append(state.findings, PolicyFinding{Severity: "warning", Code: "cost_basis_side_unknown", Message: "A PnL attribution row was skipped because side could not be normalized to buy or sell."})
		}
	}
	keys := make([]string, 0, len(states))
	for key := range states {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	totalRealized := new(big.Rat)
	totalUnrealized := new(big.Rat)
	unrealizedAvailable := false
	for _, key := range keys {
		assetReport := buildCostBasisAssetReport(states[key], request)
		report.AssetReports = append(report.AssetReports, assetReport)
		if realized, ok := parseSignedRat(assetReport.RealizedPnL); ok {
			totalRealized.Add(totalRealized, realized)
		}
		if unrealized, ok := parseSignedRat(assetReport.UnrealizedPnL); ok {
			totalUnrealized.Add(totalUnrealized, unrealized)
			unrealizedAvailable = true
		}
	}
	if len(report.AssetReports) == 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "cost_basis_no_rows", Message: "No provider PnL attribution rows matched the requested cost-basis scope."})
	}
	report.TotalRealizedPnL = ratDecimal(totalRealized)
	if unrealizedAvailable {
		report.TotalUnrealizedPnL = ratDecimal(totalUnrealized)
	}
	return report
}

// BuildProviderOperationalReadinessReport builds a static, no-secret readiness matrix for direct-live exchange providers.
func BuildProviderOperationalReadinessReport(workspace Workspace, request ProviderOperationalReadinessRequest, now time.Time) ProviderOperationalReadinessReport {
	workspace.ensure()
	request.Provider = normalizeProvider(request.Provider)
	request.EndpointMode = strings.ToLower(strings.TrimSpace(request.EndpointMode))
	if request.EndpointMode == "" {
		request.EndpointMode = LiveExchangeEndpointSandbox
	}
	report := ProviderOperationalReadinessReport{GeneratedAt: now, EndpointMode: request.EndpointMode, Rows: []ProviderOperationalReadinessRow{}, Summary: map[string]int{}, Explanation: "Readiness is intentionally conservative. A provider is not ready for automated trading until direct-live support, policy status, active account metadata, allowlists, risk limits, symbol metadata, and endpoint-mode controls are all present."}
	for _, connector := range ConnectorsManifest() {
		provider := normalizeProvider(connector.Provider)
		if request.Provider != "" && provider != request.Provider {
			continue
		}
		row := providerOperationalReadinessRow(workspace, connector, request.EndpointMode)
		report.Rows = append(report.Rows, row)
		report.Summary["total"]++
		report.Summary[row.PolicyStatus]++
		if row.DirectLiveClient {
			report.Summary["direct_live_client"]++
		}
		if row.LifecycleClient {
			report.Summary["lifecycle_client"]++
		}
		if len(row.MissingControls) == 0 {
			report.Summary["ready"]++
		}
	}
	if len(report.Rows) == 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "provider_not_in_manifest", Message: "No connector manifest row matched the requested provider filter."})
	}
	return report
}

func normalizeProviderPnLCostBasisRequest(request ProviderPnLCostBasisRequest) ProviderPnLCostBasisRequest {
	request.Provider = normalizeProvider(request.Provider)
	request.ExchangeAccountID = strings.TrimSpace(request.ExchangeAccountID)
	request.BaseAsset = normalizeAsset(request.BaseAsset)
	request.QuoteAsset = normalizeAsset(request.QuoteAsset)
	request.Mode = strings.ToLower(strings.TrimSpace(request.Mode))
	switch request.Mode {
	case CostBasisModeFIFO, CostBasisModeLIFO, CostBasisModeAverageCost:
	default:
		request.Mode = CostBasisModeFIFO
	}
	if request.MarkPrices == nil {
		request.MarkPrices = map[string]string{}
	}
	return request
}

func costBasisRowInScope(row ProviderPnLAttributionRecord, request ProviderPnLCostBasisRequest) bool {
	if row.Status == ProviderPnLAttributionStatusDuplicate {
		return false
	}
	if request.Provider != "" && normalizeProvider(row.Provider) != request.Provider {
		return false
	}
	if request.ExchangeAccountID != "" && strings.TrimSpace(row.ExchangeAccountID) != request.ExchangeAccountID {
		return false
	}
	if request.BaseAsset != "" && normalizeAsset(row.BaseAsset) != request.BaseAsset {
		return false
	}
	if request.QuoteAsset != "" && normalizeAsset(row.QuoteAsset) != request.QuoteAsset {
		return false
	}
	return true
}

func costBasisRowTime(row ProviderPnLAttributionRecord) time.Time {
	if !row.TradeTime.IsZero() {
		return row.TradeTime.UTC()
	}
	if !row.CreatedAt.IsZero() {
		return row.CreatedAt.UTC()
	}
	return time.Time{}
}

func costBasisRowSide(row ProviderPnLAttributionRecord) string {
	side := strings.ToLower(strings.TrimSpace(row.Side))
	if side == ActionBuy || side == ActionSell {
		return side
	}
	if delta, ok := parseSignedRat(row.BaseDelta); ok {
		if delta.Sign() > 0 {
			return ActionBuy
		}
		if delta.Sign() < 0 {
			return ActionSell
		}
	}
	return ""
}

func ensureCostBasisState(states map[string]*costBasisAssetState, asset string, quote string) *costBasisAssetState {
	key := asset + ":" + quote
	if states[key] == nil {
		states[key] = &costBasisAssetState{asset: asset, quote: quote, bought: new(big.Rat), sold: new(big.Rat), realized: new(big.Rat)}
	}
	return states[key]
}

func applyCostBasisBuy(state *costBasisAssetState, row ProviderPnLAttributionRecord, request ProviderPnLCostBasisRequest) {
	qty, qtyOK := costBasisQuantity(row, ActionBuy)
	cost, costOK := costBasisBuyCost(row)
	if !qtyOK || !costOK || qty.Sign() <= 0 || cost.Sign() < 0 {
		state.findings = append(state.findings, PolicyFinding{Severity: "warning", Code: "cost_basis_buy_unparseable", Message: "A buy fill could not be assigned to an acquisition lot because quantity or cost was unparseable."})
		return
	}
	lot := costBasisWorkingLot{id: stableID("cost_basis_lot", row.FillKeySHA256, row.ID, state.asset, state.quote), asset: state.asset, quote: state.quote, fillKey: row.FillKeySHA256, provider: row.Provider, accountID: row.ExchangeAccountID, acquiredAt: costBasisRowTime(row), originalQty: cloneRat(qty), remaining: cloneRat(qty), cost: cloneRat(cost), findings: append([]PolicyFinding{}, row.Findings...)}
	state.bought.Add(state.bought, qty)
	state.lots = append(state.lots, lot)
	if request.Mode == CostBasisModeAverageCost {
		state.lots = collapseAverageCostLots(state)
	}
}

func applyCostBasisSell(state *costBasisAssetState, row ProviderPnLAttributionRecord, request ProviderPnLCostBasisRequest) {
	qty, qtyOK := costBasisQuantity(row, ActionSell)
	proceeds, proceedsOK := costBasisSellProceeds(row)
	if !qtyOK || !proceedsOK || qty.Sign() <= 0 {
		state.findings = append(state.findings, PolicyFinding{Severity: "warning", Code: "cost_basis_sell_unparseable", Message: "A sell fill could not be matched because quantity or proceeds was unparseable."})
		return
	}
	uses, allocated, findings := consumeCostBasisLots(state, qty, request.Mode)
	realized := new(big.Rat).Sub(proceeds, allocated)
	state.sold.Add(state.sold, qty)
	state.realized.Add(state.realized, realized)
	disposition := ProviderPnLCostBasisDisposition{SellFillKeySHA256: row.FillKeySHA256, Provider: row.Provider, ExchangeAccountID: row.ExchangeAccountID, Asset: state.asset, QuoteAsset: state.quote, TradeTime: costBasisRowTime(row), Quantity: ratDecimal(qty), Proceeds: ratDecimal(proceeds), AllocatedCost: ratDecimal(allocated), RealizedPnL: ratDecimal(realized), Lots: uses, Findings: findings}
	if qty.Sign() > 0 {
		disposition.AverageExitPrice = ratDecimal(new(big.Rat).Quo(proceeds, qty))
	}
	state.dispositions = append(state.dispositions, disposition)
	state.findings = append(state.findings, findings...)
}

func costBasisQuantity(row ProviderPnLAttributionRecord, side string) (*big.Rat, bool) {
	if delta, ok := parseSignedRat(row.BaseDelta); ok && delta.Sign() != 0 {
		if side == ActionBuy && delta.Sign() > 0 {
			return cloneRat(delta), true
		}
		if side == ActionSell && delta.Sign() < 0 {
			return absRat(delta), true
		}
	}
	filled, ok := parseDecimalAmount(row.FilledAmount)
	if !ok {
		return nil, false
	}
	qty := cloneRat(filled)
	if side == ActionBuy && normalizeAsset(row.FeeAsset) == normalizeAsset(row.BaseAsset) {
		if fee, feeOK := parseDecimalAmount(row.FeeAmount); feeOK && fee.Cmp(qty) < 0 {
			qty.Sub(qty, fee)
		}
	}
	return qty, qty.Sign() > 0
}

func costBasisBuyCost(row ProviderPnLAttributionRecord) (*big.Rat, bool) {
	if delta, ok := parseSignedRat(row.QuoteCashDelta); ok && delta.Sign() < 0 {
		return absRat(delta), true
	}
	if notional, ok := costBasisNotional(row); ok {
		cost := notional
		if normalizeAsset(row.FeeAsset) == normalizeAsset(row.QuoteAsset) {
			if fee, feeOK := parseDecimalAmount(row.FeeAmount); feeOK {
				cost.Add(cost, fee)
			}
		}
		return cost, true
	}
	return nil, false
}

func costBasisSellProceeds(row ProviderPnLAttributionRecord) (*big.Rat, bool) {
	if delta, ok := parseSignedRat(row.QuoteCashDelta); ok && delta.Sign() > 0 {
		return cloneRat(delta), true
	}
	if notional, ok := costBasisNotional(row); ok {
		proceeds := notional
		if normalizeAsset(row.FeeAsset) == normalizeAsset(row.QuoteAsset) {
			if fee, feeOK := parseDecimalAmount(row.FeeAmount); feeOK {
				proceeds.Sub(proceeds, fee)
			}
		}
		if proceeds.Sign() < 0 {
			return new(big.Rat), true
		}
		return proceeds, true
	}
	return nil, false
}

func costBasisNotional(row ProviderPnLAttributionRecord) (*big.Rat, bool) {
	if notional, ok := parseDecimalAmount(row.Notional); ok {
		return cloneRat(notional), true
	}
	filled, filledOK := parseDecimalAmount(row.FilledAmount)
	price, priceOK := parseDecimalAmount(row.AveragePrice)
	if !filledOK || !priceOK {
		return nil, false
	}
	return new(big.Rat).Mul(filled, price), true
}

func collapseAverageCostLots(state *costBasisAssetState) []costBasisWorkingLot {
	qty := new(big.Rat)
	cost := new(big.Rat)
	var first costBasisWorkingLot
	for index, lot := range state.lots {
		if index == 0 {
			first = lot
		}
		qty.Add(qty, lot.remaining)
		cost.Add(cost, lot.cost)
	}
	if qty.Sign() <= 0 {
		return nil
	}
	first.id = stableID("cost_basis_average_lot", state.asset, state.quote)
	first.originalQty = cloneRat(qty)
	first.remaining = cloneRat(qty)
	first.cost = cloneRat(cost)
	first.findings = append(first.findings, PolicyFinding{Severity: "info", Code: "average_cost_lot", Message: "Open acquisition lots were collapsed into a weighted-average cost lot."})
	return []costBasisWorkingLot{first}
}

func consumeCostBasisLots(state *costBasisAssetState, quantity *big.Rat, mode string) ([]ProviderPnLCostBasisLotUse, *big.Rat, []PolicyFinding) {
	uses := []ProviderPnLCostBasisLotUse{}
	allocated := new(big.Rat)
	remainingToConsume := cloneRat(quantity)
	indexes := make([]int, 0, len(state.lots))
	for index := range state.lots {
		if state.lots[index].remaining.Sign() > 0 {
			indexes = append(indexes, index)
		}
	}
	sort.SliceStable(indexes, func(left int, right int) bool {
		l := state.lots[indexes[left]]
		r := state.lots[indexes[right]]
		if !l.acquiredAt.Equal(r.acquiredAt) {
			if mode == CostBasisModeLIFO {
				return l.acquiredAt.After(r.acquiredAt)
			}
			return l.acquiredAt.Before(r.acquiredAt)
		}
		if mode == CostBasisModeLIFO {
			return l.id > r.id
		}
		return l.id < r.id
	})
	for _, index := range indexes {
		if remainingToConsume.Sign() <= 0 {
			break
		}
		lot := &state.lots[index]
		useQty := minRat(lot.remaining, remainingToConsume)
		if useQty.Sign() <= 0 {
			continue
		}
		lotCost := new(big.Rat)
		if lot.remaining.Sign() > 0 {
			lotCost.Quo(new(big.Rat).Mul(lot.cost, useQty), lot.remaining)
		}
		lot.remaining.Sub(lot.remaining, useQty)
		lot.cost.Sub(lot.cost, lotCost)
		remainingToConsume.Sub(remainingToConsume, useQty)
		allocated.Add(allocated, lotCost)
		uses = append(uses, ProviderPnLCostBasisLotUse{LotID: lot.id, Quantity: ratDecimal(useQty), Cost: ratDecimal(lotCost)})
	}
	findings := []PolicyFinding{}
	if remainingToConsume.Sign() > 0 {
		findings = append(findings, PolicyFinding{Severity: "warning", Code: "cost_basis_short_position", Message: "Sell quantity exceeded available acquisition lots; realized PnL is based only on locally known open lots."})
	}
	return uses, allocated, findings
}

func buildCostBasisAssetReport(state *costBasisAssetState, request ProviderPnLCostBasisRequest) ProviderPnLCostBasisAssetReport {
	remainingQty := new(big.Rat)
	costBasis := new(big.Rat)
	openLots := []ProviderPnLCostBasisLot{}
	for _, lot := range state.lots {
		if lot.remaining.Sign() <= 0 {
			continue
		}
		remainingQty.Add(remainingQty, lot.remaining)
		costBasis.Add(costBasis, lot.cost)
		if request.IncludeOpenLots {
			openLots = append(openLots, costBasisPublicLot(lot))
		}
	}
	report := ProviderPnLCostBasisAssetReport{Asset: state.asset, QuoteAsset: state.quote, Mode: request.Mode, BoughtQuantity: ratDecimal(state.bought), SoldQuantity: ratDecimal(state.sold), RemainingQuantity: ratDecimal(remainingQty), CostBasis: ratDecimal(costBasis), RealizedPnL: ratDecimal(state.realized), Dispositions: append([]ProviderPnLCostBasisDisposition{}, state.dispositions...), Findings: dedupePolicyFindings(state.findings)}
	if remainingQty.Sign() > 0 {
		report.AverageCost = ratDecimal(new(big.Rat).Quo(costBasis, remainingQty))
	}
	if request.IncludeOpenLots {
		report.OpenLots = openLots
	}
	if mark, ok := costBasisMarkPrice(request, state.asset, state.quote); ok {
		report.MarkPrice = ratDecimal(mark)
		markedValue := new(big.Rat).Mul(remainingQty, mark)
		report.UnrealizedPnL = ratDecimal(new(big.Rat).Sub(markedValue, costBasis))
	} else if remainingQty.Sign() > 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "mark_price_missing", Message: "Open quantity remains, but no mark price was supplied for unrealized PnL."})
	}
	return report
}

func costBasisPublicLot(lot costBasisWorkingLot) ProviderPnLCostBasisLot {
	unitCost := new(big.Rat)
	if lot.remaining.Sign() > 0 {
		unitCost.Quo(lot.cost, lot.remaining)
	}
	return ProviderPnLCostBasisLot{ID: lot.id, Asset: lot.asset, QuoteAsset: lot.quote, SourceFillKeySHA256: lot.fillKey, Provider: lot.provider, ExchangeAccountID: lot.accountID, AcquiredAt: lot.acquiredAt, OriginalQuantity: ratDecimal(lot.originalQty), RemainingQuantity: ratDecimal(lot.remaining), UnitCost: ratDecimal(unitCost), RemainingCost: ratDecimal(lot.cost), Findings: append([]PolicyFinding{}, lot.findings...)}
}

func costBasisMarkPrice(request ProviderPnLCostBasisRequest, asset string, quote string) (*big.Rat, bool) {
	candidates := []string{asset, asset + quote, asset + ":" + quote, asset + "/" + quote}
	for _, candidate := range candidates {
		if value, ok := request.MarkPrices[candidate]; ok {
			if parsed, parsedOK := parseDecimalAmount(value); parsedOK {
				return parsed, true
			}
		}
	}
	return nil, false
}

func providerOperationalReadinessRow(workspace Workspace, connector ExchangeConnector, endpointMode string) ProviderOperationalReadinessRow {
	provider := normalizeProvider(connector.Provider)
	status := providerPolicyStatus(provider)
	row := ProviderOperationalReadinessRow{Provider: provider, DisplayName: connector.DisplayName, PolicyStatus: status, DirectLiveClient: liveProviderImplemented(provider), LifecycleClient: liveProviderReconciliationImplemented(provider, LiveExchangeReconciliationActionStatus) && liveProviderReconciliationImplemented(provider, LiveExchangeReconciliationActionCancel) && liveProviderReconciliationImplemented(provider, LiveExchangeReconciliationActionReplace), SandboxSupported: liveProviderSandboxSupported(provider), RequiredOperatorControls: []string{"ip_restricted_api_keys", "withdrawals_disabled", "terms_and_region_review", "symbol_precision_and_fee_metadata", "balance_and_fill_reconciliation", "drawdown_kill_switch"}}
	for _, account := range workspace.ExchangeAccounts {
		if normalizeProvider(account.Provider) != provider {
			continue
		}
		row.Accounts++
		if strings.EqualFold(account.Status, "active") {
			row.ActiveAccounts++
		}
	}
	for _, metadata := range workspace.SymbolMetadata {
		if normalizeProvider(metadata.Provider) == provider && strings.EqualFold(metadata.Status, "active") {
			row.MetadataRows++
		}
	}
	if status == ProviderLivePolicyStatusRestricted {
		row.Findings = append(row.Findings, providerPolicyFinding(provider))
		row.MissingControls = append(row.MissingControls, "provider_policy_clearance")
	}
	if status == ProviderLivePolicyStatusManualReview {
		row.Findings = append(row.Findings, providerPolicyFinding(provider))
		row.MissingControls = append(row.MissingControls, "provider_contract_and_market_health_review")
	}
	if !row.DirectLiveClient {
		row.MissingControls = append(row.MissingControls, "direct_live_client")
	}
	if !row.LifecycleClient {
		row.MissingControls = append(row.MissingControls, "status_cancel_replace_lifecycle_client")
	}
	if endpointMode == LiveExchangeEndpointSandbox && !row.SandboxSupported {
		row.MissingControls = append(row.MissingControls, "sandbox_endpoint")
	}
	if row.ActiveAccounts == 0 {
		row.MissingControls = append(row.MissingControls, "active_exchange_account")
	}
	if row.MetadataRows == 0 {
		row.MissingControls = append(row.MissingControls, "symbol_metadata")
	}
	if !hasActiveProviderAllowlist(workspace, provider) {
		row.MissingControls = append(row.MissingControls, "provider_allowlist")
	}
	if !hasAnyActiveRiskLimit(workspace, provider) {
		row.MissingControls = append(row.MissingControls, "provider_risk_limit")
	}
	row.MissingControls = sortedUniqueStrings(row.MissingControls)
	return row
}

func providerPolicyStatus(provider string) string {
	switch normalizeProvider(provider) {
	case "garantex":
		return ProviderLivePolicyStatusRestricted
	case "btc_trade_ua", "qutrade", "crexsoft":
		return ProviderLivePolicyStatusManualReview
	default:
		return ProviderLivePolicyStatusAllowed
	}
}

func providerPolicyRestricted(provider string) bool {
	return providerPolicyStatus(provider) == ProviderLivePolicyStatusRestricted
}

func providerPolicyFinding(provider string) PolicyFinding {
	switch normalizeProvider(provider) {
	case "garantex":
		return PolicyFinding{Severity: "blocker", Code: "provider_policy_restricted", Message: "This provider is blocked by local policy pending independent sanctions, jurisdiction, KYC, liquidity, and legal review before any direct signing or lifecycle action can be enabled."}
	case "btc_trade_ua", "qutrade", "crexsoft":
		return PolicyFinding{Severity: "warning", Code: "provider_manual_review_required", Message: "This smaller or less-standardized provider requires a pinned API contract, symbol mapping, liquidity, fee, nonce, rate-limit, and market-health review before automated trading can be trusted."}
	default:
		return PolicyFinding{Severity: "info", Code: "provider_policy_allowed", Message: "No local provider policy restriction is configured for this provider."}
	}
}

func sortedUniqueStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func cloneRat(value *big.Rat) *big.Rat {
	if value == nil {
		return new(big.Rat)
	}
	return new(big.Rat).Set(value)
}

func absRat(value *big.Rat) *big.Rat {
	if value == nil {
		return new(big.Rat)
	}
	return new(big.Rat).Abs(value)
}

func minRat(left *big.Rat, right *big.Rat) *big.Rat {
	if left.Cmp(right) <= 0 {
		return cloneRat(left)
	}
	return cloneRat(right)
}

func ratDecimal(value *big.Rat) string {
	if value == nil {
		return "0.0000000000"
	}
	if value.Sign() == 0 {
		return "0.0000000000"
	}
	return value.FloatString(10)
}
