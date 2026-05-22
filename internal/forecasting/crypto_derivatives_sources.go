package forecasting

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// binanceFuturesOpenInterestResponse contains the Binance USD-M open-interest snapshot.
type binanceFuturesOpenInterestResponse struct {
	// Symbol is the Binance futures instrument identifier.
	Symbol string `json:"symbol"`
	// OpenInterest is the current open interest encoded as text.
	OpenInterest string `json:"openInterest"`
	// Time is the upstream Unix timestamp in milliseconds.
	Time int64 `json:"time"`
}

// binanceFuturesPremiumIndexResponse contains mark price, index price, and current funding information.
type binanceFuturesPremiumIndexResponse struct {
	// Symbol is the Binance futures instrument identifier.
	Symbol string `json:"symbol"`
	// MarkPrice is the current mark price encoded as text.
	MarkPrice string `json:"markPrice"`
	// IndexPrice is the current index price encoded as text.
	IndexPrice string `json:"indexPrice"`
	// LastFundingRate is the latest funding rate encoded as a decimal fraction.
	LastFundingRate string `json:"lastFundingRate"`
	// NextFundingTime is the next funding timestamp in Unix milliseconds.
	NextFundingTime int64 `json:"nextFundingTime"`
	// Time is the upstream Unix timestamp in milliseconds.
	Time int64 `json:"time"`
}

// binanceFuturesDepthResponse contains a limited Binance USD-M futures order-book snapshot.
type binanceFuturesDepthResponse struct {
	// LastUpdateID is the provider order-book update sequence.
	LastUpdateID int64 `json:"lastUpdateId"`
	// Bids contains price/quantity levels encoded as text pairs.
	Bids [][]string `json:"bids"`
	// Asks contains price/quantity levels encoded as text pairs.
	Asks [][]string `json:"asks"`
	// TransactionTime is the matching-engine timestamp in Unix milliseconds when available.
	TransactionTime int64 `json:"T"`
	// EventTime is the event timestamp in Unix milliseconds when available.
	EventTime int64 `json:"E"`
}

// binanceFuturesForceOrder contains one aggregate liquidation order row when the public endpoint returns recent force orders.
type binanceFuturesForceOrder struct {
	// Symbol is the Binance futures instrument identifier.
	Symbol string `json:"symbol"`
	// Side is the liquidated order side.
	Side string `json:"side"`
	// Price is the liquidation order price encoded as text.
	Price string `json:"price"`
	// OriginalQuantity is the liquidation order size encoded as text.
	OriginalQuantity string `json:"origQty"`
	// ExecutedQuantity is the executed liquidation size encoded as text.
	ExecutedQuantity string `json:"executedQty"`
	// AveragePrice is the average executed price encoded as text.
	AveragePrice string `json:"averagePrice"`
	// Time is the order timestamp in Unix milliseconds.
	Time int64 `json:"time"`
}

// bybitDerivativesResponse contains the Bybit V5 derivatives ticker wrapper.
type bybitDerivativesResponse struct {
	// ReturnCode is zero when the Bybit request succeeded.
	ReturnCode int `json:"retCode"`
	// ReturnMessage contains a provider error or informational message.
	ReturnMessage string `json:"retMsg"`
	// Result contains one or more derivatives ticker rows.
	Result bybitDerivativesResult `json:"result"`
}

// bybitDerivativesResult contains Bybit derivatives ticker rows.
type bybitDerivativesResult struct {
	// Category is the requested derivatives category.
	Category string `json:"category"`
	// List contains derivatives ticker rows.
	List []bybitDerivativesTicker `json:"list"`
}

// bybitDerivativesTicker contains funding, open-interest, and market data for one Bybit contract.
type bybitDerivativesTicker struct {
	// Symbol is the Bybit instrument identifier.
	Symbol string `json:"symbol"`
	// LastPrice is the latest traded price encoded as text.
	LastPrice string `json:"lastPrice"`
	// Price24hPercent is the 24-hour fractional change encoded as text.
	Price24hPercent string `json:"price24hPcnt"`
	// Volume24h is the 24-hour base volume encoded as text.
	Volume24h string `json:"volume24h"`
	// Turnover24h is the 24-hour quote turnover encoded as text.
	Turnover24h string `json:"turnover24h"`
	// OpenInterest is the current open interest encoded as text.
	OpenInterest string `json:"openInterest"`
	// OpenInterestValue is the current open-interest notional value encoded as text.
	OpenInterestValue string `json:"openInterestValue"`
	// FundingRate is the latest funding rate encoded as a decimal fraction.
	FundingRate string `json:"fundingRate"`
	// NextFundingTime is the next funding timestamp in Unix milliseconds encoded as text.
	NextFundingTime string `json:"nextFundingTime"`
}

// bybitOrderBookResponse contains a limited Bybit order-book snapshot.
type bybitOrderBookResponse struct {
	// ReturnCode is zero when the Bybit request succeeded.
	ReturnCode int `json:"retCode"`
	// ReturnMessage contains a provider error or informational message.
	ReturnMessage string `json:"retMsg"`
	// Result contains bid and ask depth rows.
	Result bybitOrderBookResult `json:"result"`
}

// bybitOrderBookResult contains Bybit bid and ask levels.
type bybitOrderBookResult struct {
	// Symbol is the Bybit instrument identifier.
	Symbol string `json:"s"`
	// Bids contains price/quantity levels encoded as text pairs.
	Bids [][]string `json:"b"`
	// Asks contains price/quantity levels encoded as text pairs.
	Asks [][]string `json:"a"`
	// Timestamp is the upstream Unix timestamp in milliseconds encoded as text.
	Timestamp string `json:"ts"`
}

// okxFundingRateResponse contains the OKX funding-rate response wrapper.
type okxFundingRateResponse struct {
	// Code is the OKX response code; zero indicates success.
	Code string `json:"code"`
	// Message contains provider error details when Code is non-zero.
	Message string `json:"msg"`
	// Data contains one or more funding-rate rows.
	Data []okxFundingRate `json:"data"`
}

// okxFundingRate contains one OKX funding-rate row.
type okxFundingRate struct {
	// InstrumentID is the OKX swap instrument identifier.
	InstrumentID string `json:"instId"`
	// FundingRate is the current funding rate encoded as a decimal fraction.
	FundingRate string `json:"fundingRate"`
	// FundingTime is the funding timestamp in Unix milliseconds encoded as text.
	FundingTime string `json:"fundingTime"`
	// NextFundingRate is the estimated next funding rate encoded as a decimal fraction.
	NextFundingRate string `json:"nextFundingRate"`
	// NextFundingTime is the next funding timestamp in Unix milliseconds encoded as text.
	NextFundingTime string `json:"nextFundingTime"`
}

// okxOpenInterestResponse contains the OKX open-interest response wrapper.
type okxOpenInterestResponse struct {
	// Code is the OKX response code; zero indicates success.
	Code string `json:"code"`
	// Message contains provider error details when Code is non-zero.
	Message string `json:"msg"`
	// Data contains one or more open-interest rows.
	Data []okxOpenInterest `json:"data"`
}

// okxOpenInterest contains one OKX open-interest row.
type okxOpenInterest struct {
	// InstrumentID is the OKX swap instrument identifier.
	InstrumentID string `json:"instId"`
	// OpenInterest is the current contract open interest encoded as text.
	OpenInterest string `json:"oi"`
	// OpenInterestCurrency is the current open-interest value in currency units encoded as text.
	OpenInterestCurrency string `json:"oiCcy"`
	// Timestamp is the upstream Unix timestamp in milliseconds encoded as text.
	Timestamp string `json:"ts"`
}

// okxBooksResponse contains the OKX order-book response wrapper.
type okxBooksResponse struct {
	// Code is the OKX response code; zero indicates success.
	Code string `json:"code"`
	// Message contains provider error details when Code is non-zero.
	Message string `json:"msg"`
	// Data contains one or more order-book snapshots.
	Data []okxBook `json:"data"`
}

// okxBook contains one OKX order-book snapshot.
type okxBook struct {
	// Bids contains price/quantity levels encoded as text arrays.
	Bids [][]string `json:"bids"`
	// Asks contains price/quantity levels encoded as text arrays.
	Asks [][]string `json:"asks"`
	// Timestamp is the upstream Unix timestamp in milliseconds encoded as text.
	Timestamp string `json:"ts"`
}

// defiLlamaStablecoinsResponse contains the DefiLlama stablecoin list response.
type defiLlamaStablecoinsResponse struct {
	// PeggedAssets contains stablecoin supply, chain, and peg records.
	PeggedAssets []defiLlamaStablecoinAsset `json:"peggedAssets"`
}

// defiLlamaStablecoinAsset contains one DefiLlama stablecoin supply and peg row.
type defiLlamaStablecoinAsset struct {
	// ID is the provider stablecoin identifier as either a string or number.
	ID any `json:"id"`
	// Name is the human-readable stablecoin name.
	Name string `json:"name"`
	// Symbol is the stablecoin symbol.
	Symbol string `json:"symbol"`
	// Price is the latest provider price when includePrices is enabled.
	Price float64 `json:"price"`
	// PegType describes the target peg, for example peggedUSD.
	PegType string `json:"pegType"`
	// Circulating contains current circulating supply values keyed by peg unit.
	Circulating map[string]float64 `json:"circulating"`
	// CirculatingPrevDay contains previous-day circulating supply values keyed by peg unit.
	CirculatingPrevDay map[string]float64 `json:"circulatingPrevDay"`
	// CirculatingPrevWeek contains previous-week circulating supply values keyed by peg unit.
	CirculatingPrevWeek map[string]float64 `json:"circulatingPrevWeek"`
	// ChainCirculating contains optional chain-level circulating supply values keyed by chain.
	ChainCirculating map[string]map[string]float64 `json:"chainCirculating"`
}

// defiLlamaProtocolResponse contains the DefiLlama protocol TVL response subset used for liquidity-flow watches.
type defiLlamaProtocolResponse struct {
	// Name is the provider protocol display name.
	Name string `json:"name"`
	// Symbol is an optional protocol symbol.
	Symbol string `json:"symbol"`
	// Slug is the provider protocol slug.
	Slug string `json:"slug"`
	// TVL contains historical total TVL points.
	TVL []defiLlamaTVLPoint `json:"tvl"`
	// CurrentChainTVLs contains current chain-level TVL values when exposed by the provider.
	CurrentChainTVLs map[string]float64 `json:"currentChainTvls"`
}

// defiLlamaTVLPoint contains one DefiLlama historical TVL point.
type defiLlamaTVLPoint struct {
	// Date is the Unix timestamp for the TVL point.
	Date int64 `json:"date"`
	// TotalLiquidityUSD is the total liquidity in USD.
	TotalLiquidityUSD float64 `json:"totalLiquidityUSD"`
}

// derivativeMarketSample is a normalized internal snapshot for futures and swap risk signals.
type derivativeMarketSample struct {
	// SourceKind is the adapter kind that emitted the normalized derivatives sample.
	SourceKind string
	// SourceName is the display provider name.
	SourceName string
	// SignalProvider is the normalized provider token used in filter signals.
	SignalProvider string
	// Pair is the derivatives instrument identifier.
	Pair string
	// Label is the human-readable instrument name.
	Label string
	// Price is the current mark, last, or reference price.
	Price float64
	// PriceChangePercent is the short-horizon or 24-hour price change when available.
	PriceChangePercent float64
	// OpenInterest is the current contract or notional open interest.
	OpenInterest float64
	// FundingRate is the current funding rate as a decimal fraction.
	FundingRate float64
	// OrderBookImbalance is the bounded bid/ask notional imbalance in [-1, 1].
	OrderBookImbalance float64
	// LiquidationNotional is the approximate recent liquidation notional when available.
	LiquidationNotional float64
	// Endpoint is the representative upstream endpoint used in provenance.
	Endpoint string
	// Status is the representative upstream HTTP status.
	Status int
	// PublishedAt is the upstream timestamp when available.
	PublishedAt *time.Time
	// Horizon is the review horizon stored in the forecast record.
	Horizon string
	// NormalizerVersion is the source-specific normalizer version label.
	NormalizerVersion string
}

// fetchBinanceFutures collects Binance USD-M futures depth, funding, open-interest, and liquidation-stress samples.
func (i *Ingestor) fetchBinanceFutures(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BinanceFuturesSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BinanceFuturesSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		depthEndpoint := queryURL(withPath(i.endpoints.BinanceFuturesBaseURL, "/fapi/v1/depth"), url.Values{"symbol": {pair}, "limit": {"20"}})
		openInterestEndpoint := queryURL(withPath(i.endpoints.BinanceFuturesBaseURL, "/fapi/v1/openInterest"), url.Values{"symbol": {pair}})
		premiumEndpoint := queryURL(withPath(i.endpoints.BinanceFuturesBaseURL, "/fapi/v1/premiumIndex"), url.Values{"symbol": {pair}})
		forceEndpoint := queryURL(withPath(i.endpoints.BinanceFuturesBaseURL, "/fapi/v1/allForceOrders"), url.Values{"symbol": {pair}, "limit": {"20"}})
		var depth binanceFuturesDepthResponse
		depthStatus, err := i.getJSON(ctx, "binance_futures", depthEndpoint, &depth)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var openInterest binanceFuturesOpenInterestResponse
		openStatus, err := i.getJSON(ctx, "binance_futures", openInterestEndpoint, &openInterest)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var premium binanceFuturesPremiumIndexResponse
		premiumStatus, err := i.getJSON(ctx, "binance_futures", premiumEndpoint, &premium)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var forceOrders []binanceFuturesForceOrder
		forceStatus, forceErr := i.getJSON(ctx, "binance_futures", forceEndpoint, &forceOrders)
		if forceErr != nil {
			forceStatus = 0
		}
		sample := binanceFuturesSample(symbol, depth, openInterest, premium, forceOrders, coalesceStatus(premiumStatus, openStatus, depthStatus, forceStatus), premiumEndpoint, time.Now().UTC())
		observation, forecast := derivativesObservation(sample)
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// binanceFuturesSample normalizes raw Binance derivatives payloads into one risk-signal sample.
func binanceFuturesSample(symbol config.ForecastingCryptoDerivativesSymbol, depth binanceFuturesDepthResponse, openInterest binanceFuturesOpenInterestResponse, premium binanceFuturesPremiumIndexResponse, forceOrders []binanceFuturesForceOrder, status int, endpoint string, now time.Time) derivativeMarketSample {
	pair := strings.ToUpper(nonEmpty(premium.Symbol, nonEmpty(openInterest.Symbol, symbol.Symbol)))
	publishedAt := millisTimePtr(coalesceInt64(premium.Time, openInterest.Time, depth.EventTime, depth.TransactionTime))
	return derivativeMarketSample{SourceKind: "binance_futures", SourceName: "Binance USD-M Futures", SignalProvider: "binance_futures", Pair: pair, Label: nonEmpty(symbol.Name, pair), Price: parseFloatLoose(premium.MarkPrice), OpenInterest: parseFloatLoose(openInterest.OpenInterest), FundingRate: parseFloatLoose(premium.LastFundingRate), OrderBookImbalance: orderBookImbalance(depth.Bids, depth.Asks), LiquidationNotional: binanceLiquidationNotional(forceOrders), Endpoint: endpoint, Status: status, PublishedAt: fallbackTimePtr(publishedAt, now), Horizon: nonEmpty(symbol.Horizon, "8h"), NormalizerVersion: "binance-futures-derivatives-v1"}
}

// fetchBybitDerivatives collects Bybit derivatives ticker and order-book samples.
func (i *Ingestor) fetchBybitDerivatives(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BybitDerivativesSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BybitDerivativesSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		category := strings.ToLower(nonEmpty(symbol.Category, "linear"))
		if pair == "" {
			continue
		}
		tickerEndpoint := queryURL(withPath(i.endpoints.BybitBaseURL, "/v5/market/tickers"), url.Values{"category": {category}, "symbol": {pair}})
		bookEndpoint := queryURL(withPath(i.endpoints.BybitBaseURL, "/v5/market/orderbook"), url.Values{"category": {category}, "symbol": {pair}, "limit": {"25"}})
		var ticker bybitDerivativesResponse
		tickerStatus, err := i.getJSON(ctx, "bybit_derivatives", tickerEndpoint, &ticker)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var book bybitOrderBookResponse
		bookStatus, err := i.getJSON(ctx, "bybit_derivatives", bookEndpoint, &book)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		sample, err := bybitDerivativesSample(symbol, ticker, book, coalesceStatus(tickerStatus, bookStatus), tickerEndpoint, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := derivativesObservation(sample)
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// bybitDerivativesSample normalizes Bybit derivatives ticker and depth payloads into one risk-signal sample.
func bybitDerivativesSample(symbol config.ForecastingCryptoDerivativesSymbol, response bybitDerivativesResponse, book bybitOrderBookResponse, status int, endpoint string, now time.Time) (derivativeMarketSample, error) {
	if response.ReturnCode != 0 {
		return derivativeMarketSample{}, fmt.Errorf("Bybit derivatives ticker returned code %d: %s", response.ReturnCode, response.ReturnMessage)
	}
	if book.ReturnCode != 0 {
		return derivativeMarketSample{}, fmt.Errorf("Bybit derivatives orderbook returned code %d: %s", book.ReturnCode, book.ReturnMessage)
	}
	if len(response.Result.List) == 0 {
		return derivativeMarketSample{}, fmt.Errorf("Bybit derivatives ticker returned no rows for %s", symbol.Symbol)
	}
	ticker := response.Result.List[0]
	pair := strings.ToUpper(nonEmpty(ticker.Symbol, symbol.Symbol))
	publishedAt := millisStringTimePtr(book.Result.Timestamp)
	return derivativeMarketSample{SourceKind: "bybit_derivatives", SourceName: "Bybit Derivatives", SignalProvider: "bybit_derivatives", Pair: pair, Label: nonEmpty(symbol.Name, pair), Price: parseFloatLoose(ticker.LastPrice), PriceChangePercent: parseFractionalPercent(ticker.Price24hPercent), OpenInterest: maxPairFloat(parseFloatLoose(ticker.OpenInterestValue), parseFloatLoose(ticker.OpenInterest)), FundingRate: parseFloatLoose(ticker.FundingRate), OrderBookImbalance: orderBookImbalance(book.Result.Bids, book.Result.Asks), Endpoint: endpoint, Status: status, PublishedAt: fallbackTimePtr(publishedAt, now), Horizon: nonEmpty(symbol.Horizon, "8h"), NormalizerVersion: "bybit-derivatives-v1"}, nil
}

// fetchOKXDerivatives collects OKX swap funding, open-interest, and depth samples.
func (i *Ingestor) fetchOKXDerivatives(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.OKXDerivativesInstruments) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.OKXDerivativesInstruments {
		instrument := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		category := strings.ToUpper(nonEmpty(symbol.Category, "SWAP"))
		if instrument == "" {
			continue
		}
		fundingEndpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/public/funding-rate"), url.Values{"instId": {instrument}})
		interestEndpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/public/open-interest"), url.Values{"instType": {category}, "instId": {instrument}})
		bookEndpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/market/books"), url.Values{"instId": {instrument}, "sz": {"20"}})
		var funding okxFundingRateResponse
		fundingStatus, err := i.getJSON(ctx, "okx_derivatives", fundingEndpoint, &funding)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var interest okxOpenInterestResponse
		interestStatus, err := i.getJSON(ctx, "okx_derivatives", interestEndpoint, &interest)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		var book okxBooksResponse
		bookStatus, err := i.getJSON(ctx, "okx_derivatives", bookEndpoint, &book)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		sample, err := okxDerivativesSample(symbol, funding, interest, book, coalesceStatus(fundingStatus, interestStatus, bookStatus), fundingEndpoint, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := derivativesObservation(sample)
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// okxDerivativesSample normalizes OKX funding, open-interest, and order-book payloads into one risk-signal sample.
func okxDerivativesSample(symbol config.ForecastingCryptoDerivativesSymbol, funding okxFundingRateResponse, interest okxOpenInterestResponse, book okxBooksResponse, status int, endpoint string, now time.Time) (derivativeMarketSample, error) {
	if funding.Code != "" && funding.Code != "0" {
		return derivativeMarketSample{}, fmt.Errorf("OKX funding-rate returned code %s: %s", funding.Code, funding.Message)
	}
	if interest.Code != "" && interest.Code != "0" {
		return derivativeMarketSample{}, fmt.Errorf("OKX open-interest returned code %s: %s", interest.Code, interest.Message)
	}
	if book.Code != "" && book.Code != "0" {
		return derivativeMarketSample{}, fmt.Errorf("OKX order-book returned code %s: %s", book.Code, book.Message)
	}
	if len(funding.Data) == 0 || len(interest.Data) == 0 || len(book.Data) == 0 {
		return derivativeMarketSample{}, fmt.Errorf("OKX derivatives payload was incomplete for %s", symbol.Symbol)
	}
	fundingRow := funding.Data[0]
	interestRow := interest.Data[0]
	bookRow := book.Data[0]
	pair := strings.ToUpper(nonEmpty(fundingRow.InstrumentID, nonEmpty(interestRow.InstrumentID, symbol.Symbol)))
	publishedAt := millisStringTimePtr(nonEmpty(interestRow.Timestamp, bookRow.Timestamp))
	return derivativeMarketSample{SourceKind: "okx_derivatives", SourceName: "OKX Derivatives", SignalProvider: "okx_derivatives", Pair: pair, Label: nonEmpty(symbol.Name, pair), OpenInterest: maxPairFloat(parseFloatLoose(interestRow.OpenInterestCurrency), parseFloatLoose(interestRow.OpenInterest)), FundingRate: parseFloatLoose(nonEmpty(fundingRow.NextFundingRate, fundingRow.FundingRate)), OrderBookImbalance: orderBookImbalance(bookRow.Bids, bookRow.Asks), Endpoint: endpoint, Status: status, PublishedAt: fallbackTimePtr(publishedAt, now), Horizon: nonEmpty(symbol.Horizon, "8h"), NormalizerVersion: "okx-derivatives-v1"}, nil
}

// fetchDefiLlamaStablecoins collects stablecoin peg and supply-flow samples from DefiLlama's public stablecoin dataset.
func (i *Ingestor) fetchDefiLlamaStablecoins(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.DefiLlamaStablecoins) == 0 {
		return nil, nil, nil
	}
	endpoint := queryURL(withPath(i.endpoints.DefiLlamaStablecoinsBaseURL, "/stablecoins"), url.Values{"includePrices": {"true"}})
	var response defiLlamaStablecoinsResponse
	status, err := i.getJSON(ctx, "defillama_stablecoin", endpoint, &response)
	if err != nil {
		return nil, nil, err
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, watch := range cfg.DefiLlamaStablecoins {
		asset, ok := findDefiLlamaStablecoin(response.PeggedAssets, watch)
		if !ok {
			continue
		}
		observation, forecast := defiLlamaStablecoinObservation(watch, asset, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, nil
}

// fetchDefiLlamaProtocols collects protocol TVL changes as public on-chain liquidity-flow samples.
func (i *Ingestor) fetchDefiLlamaProtocols(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.DefiLlamaProtocols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, protocol := range cfg.DefiLlamaProtocols {
		slug := strings.ToLower(strings.TrimSpace(protocol.Slug))
		if slug == "" {
			continue
		}
		endpoint := withPath(i.endpoints.DefiLlamaTVLBaseURL, "/protocol/"+url.PathEscape(slug))
		var response defiLlamaProtocolResponse
		status, err := i.getJSON(ctx, "defillama_tvl", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := defiLlamaProtocolObservation(protocol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// derivativesObservation builds a normalized observation and forecast for one derivatives-market risk sample.
func derivativesObservation(sample derivativeMarketSample) (SourceObservation, assistant.ForecastItem) {
	probability := derivativesStressProbability(sample)
	fundingPercent := sample.FundingRate * 100
	summary := fmt.Sprintf("%s derivatives sample for %s: price %.8f, price change %.2f%%, open interest %.4f, funding %.4f%%, order-book imbalance %.3f, recent liquidation notional %.2f. Probability is a short-horizon derivatives stress and pump/dump watch score, not a deterministic directional forecast.", sample.SourceName, sample.Label, sample.Price, sample.PriceChangePercent, sample.OpenInterest, fundingPercent, sample.OrderBookImbalance, sample.LiquidationNotional)
	observation := SourceObservation{Kind: sample.SourceKind, Subject: sample.Pair, Title: "Crypto derivatives stress watch: " + sample.Label, Summary: summary, URL: cryptoDerivativesURL(sample.SourceName, sample.Pair), SourceName: sample.SourceName, DedupKey: sample.SourceKind + ":" + normalizeDedupeKey(sample.Pair), Fingerprint: shortHash(summary, 24), ObservedAt: time.Now().UTC(), PublishedAt: sample.PublishedAt, Confidence: payloadConfidence(nonZeroFloatCount(sample.Price, sample.OpenInterest, sample.FundingRate, sample.OrderBookImbalance, sample.LiquidationNotional), 4, 0.84), Probability: &probability, Signals: derivativesSignals(sample), Provenance: Provenance{Adapter: sample.SourceKind, Endpoint: sanitizeEndpoint(sample.Endpoint), HTTPStatus: sample.Status, RetrievedAt: time.Now().UTC(), NormalizerVersion: sample.NormalizerVersion}}
	return observation, forecastFromObservation(observation, "live-"+sample.SourceKind+"-"+shortHash(sample.Pair, 12), sample.Horizon, 15*time.Minute)
}

// defiLlamaStablecoinObservation builds a stablecoin peg and supply-flow observation.
func defiLlamaStablecoinObservation(watch config.ForecastingStablecoinFlow, asset defiLlamaStablecoinAsset, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	id := stablecoinID(asset)
	symbol := strings.ToUpper(nonEmpty(watch.Symbol, asset.Symbol))
	label := nonEmpty(watch.Name, nonEmpty(asset.Name, symbol))
	current := stablecoinSupply(asset.Circulating, asset.PegType)
	previousDay := stablecoinSupply(asset.CirculatingPrevDay, asset.PegType)
	previousWeek := stablecoinSupply(asset.CirculatingPrevWeek, asset.PegType)
	flow1d := percentChange(previousDay, current)
	flow7d := percentChange(previousWeek, current)
	pegDeviation := 0.0
	if asset.Price != 0 {
		pegDeviation = (asset.Price - 1) * 100
	}
	probability := clamp01(0.18 + math.Min(math.Abs(flow1d)/20, 0.22) + math.Min(math.Abs(flow7d)/35, 0.22) + math.Min(math.Abs(pegDeviation)/2, 0.30))
	summary := fmt.Sprintf("DefiLlama stablecoin flow for %s: price %.6f, peg deviation %.3f%%, circulating %.2f, 1d flow %.2f%%, 7d flow %.2f%%. Probability is a stablecoin-liquidity and peg-stress watch score.", label, asset.Price, pegDeviation, current, flow1d, flow7d)
	observation := SourceObservation{Kind: "defillama_stablecoin", Subject: strings.ToLower(nonEmpty(id, symbol)), Title: "Stablecoin flow and peg watch: " + label, Summary: summary, URL: "https://defillama.com/stablecoins", SourceName: "DefiLlama Stablecoins", DedupKey: "defillama_stablecoin:" + normalizeDedupeKey(nonEmpty(id, symbol)), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(asset.Price, current, previousDay, previousWeek), 4, 0.82), Probability: &probability, Signals: stablecoinSignals(flow1d, flow7d, pegDeviation), Provenance: Provenance{Adapter: "defillama_stablecoin", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "defillama-stablecoins-v1"}}
	return observation, forecastFromObservation(observation, "live-defillama-stablecoin-"+shortHash(nonEmpty(id, symbol), 12), nonEmpty(watch.Horizon, "24h"), 60*time.Minute)
}

// defiLlamaProtocolObservation builds a protocol TVL liquidity-flow observation.
func defiLlamaProtocolObservation(watch config.ForecastingProtocolTVL, response defiLlamaProtocolResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if len(response.TVL) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("DefiLlama protocol %s returned no TVL points", watch.Slug)
	}
	latest := response.TVL[len(response.TVL)-1]
	previous := latest
	if len(response.TVL) > 1 {
		previous = response.TVL[len(response.TVL)-2]
	}
	change := percentChange(previous.TotalLiquidityUSD, latest.TotalLiquidityUSD)
	label := nonEmpty(watch.Name, nonEmpty(response.Name, watch.Slug))
	slug := strings.ToLower(nonEmpty(response.Slug, watch.Slug))
	probability := clamp01(0.18 + math.Min(math.Abs(change)/25, 0.35) + math.Min(math.Log10(math.Max(latest.TotalLiquidityUSD, 1))/25, 0.20))
	publishedAt := unixTimePtr(latest.Date)
	summary := fmt.Sprintf("DefiLlama protocol TVL for %s: latest TVL %.2f USD, previous point %.2f USD, change %.2f%%. Probability is an on-chain liquidity-flow watch score.", label, latest.TotalLiquidityUSD, previous.TotalLiquidityUSD, change)
	observation := SourceObservation{Kind: "defillama_tvl", Subject: slug, Title: "On-chain liquidity-flow watch: " + label, Summary: summary, URL: "https://defillama.com/protocol/" + url.PathEscape(slug), SourceName: "DefiLlama TVL", DedupKey: "defillama_tvl:" + normalizeDedupeKey(slug), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 48*time.Hour, 0.80), Probability: &probability, Signals: tvlSignals(change), Provenance: Provenance{Adapter: "defillama_tvl", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "defillama-protocol-tvl-v1"}}
	return observation, forecastFromObservation(observation, "live-defillama-tvl-"+shortHash(slug, 12), nonEmpty(watch.Horizon, "24h"), 2*time.Hour), nil
}

// derivativesStressProbability maps funding, open-interest, depth imbalance, and liquidations into a bounded watch score.
func derivativesStressProbability(sample derivativeMarketSample) float64 {
	fundingStress := math.Min(math.Abs(sample.FundingRate)*250, 0.28)
	imbalanceStress := math.Min(math.Abs(sample.OrderBookImbalance)*0.35, 0.35)
	liquidationStress := 0.0
	if sample.LiquidationNotional > 0 {
		liquidationStress = math.Min(math.Log10(sample.LiquidationNotional+1)/25, 0.24)
	}
	priceStress := math.Min(math.Abs(sample.PriceChangePercent)/35, 0.20)
	return clamp01(0.12 + fundingStress + imbalanceStress + liquidationStress + priceStress)
}

// derivativesSignals returns compact filter tokens for derivatives stress observations.
func derivativesSignals(sample derivativeMarketSample) []string {
	signals := []string{"crypto", "derivatives", "market", sample.SignalProvider, "open_interest", "funding_rate", "order_book_imbalance", "pump_watch"}
	if math.Abs(sample.OrderBookImbalance) >= 0.20 {
		signals = append(signals, "depth_imbalance")
	}
	if math.Abs(sample.FundingRate) >= 0.0005 {
		signals = append(signals, "funding_stress")
	}
	if sample.LiquidationNotional > 0 {
		signals = append(signals, "liquidations")
	}
	return normalizeSignals(signals)
}

// stablecoinSignals returns compact filter tokens for stablecoin flow observations.
func stablecoinSignals(flow1d float64, flow7d float64, pegDeviation float64) []string {
	signals := []string{"crypto", "stablecoin", "stablecoin_flow", "on_chain_flow", "defillama", "liquidity"}
	if math.Abs(pegDeviation) >= 0.10 {
		signals = append(signals, "peg_stress")
	}
	if flow1d > 0 || flow7d > 0 {
		signals = append(signals, "stablecoin_inflow")
	}
	if flow1d < 0 || flow7d < 0 {
		signals = append(signals, "stablecoin_outflow")
	}
	return normalizeSignals(signals)
}

// tvlSignals returns compact filter tokens for protocol liquidity-flow observations.
func tvlSignals(change float64) []string {
	signals := []string{"crypto", "defi", "tvl", "on_chain_flow", "liquidity"}
	if change > 0 {
		signals = append(signals, "tvl_inflow")
	}
	if change < 0 {
		signals = append(signals, "tvl_outflow")
	}
	if math.Abs(change) >= 5 {
		signals = append(signals, "flow_spike")
	}
	return normalizeSignals(signals)
}

// orderBookImbalance computes bid-vs-ask notional imbalance from price/quantity depth rows.
func orderBookImbalance(bids [][]string, asks [][]string) float64 {
	bidNotional := orderBookSideNotional(bids)
	askNotional := orderBookSideNotional(asks)
	denominator := bidNotional + askNotional
	if denominator <= 0 {
		return 0
	}
	return clampFloat((bidNotional-askNotional)/denominator, -1, 1)
}

// orderBookSideNotional sums price*quantity notional for a limited depth side.
func orderBookSideNotional(rows [][]string) float64 {
	var total float64
	for _, row := range rows {
		if len(row) < 2 {
			continue
		}
		total += parseFloatLoose(row[0]) * parseFloatLoose(row[1])
	}
	return total
}

// binanceLiquidationNotional sums approximate notional across recent Binance futures liquidation rows.
func binanceLiquidationNotional(orders []binanceFuturesForceOrder) float64 {
	var total float64
	for _, order := range orders {
		price := parseFloatLoose(nonEmpty(order.AveragePrice, order.Price))
		quantity := parseFloatLoose(nonEmpty(order.ExecutedQuantity, order.OriginalQuantity))
		total += price * quantity
	}
	return total
}

// findDefiLlamaStablecoin returns the first stablecoin row matching the configured watch by ID, symbol, or name.
func findDefiLlamaStablecoin(assets []defiLlamaStablecoinAsset, watch config.ForecastingStablecoinFlow) (defiLlamaStablecoinAsset, bool) {
	id := strings.ToLower(strings.TrimSpace(watch.ID))
	symbol := strings.ToUpper(strings.TrimSpace(watch.Symbol))
	name := strings.ToLower(strings.TrimSpace(watch.Name))
	for _, asset := range assets {
		assetID := strings.ToLower(stablecoinID(asset))
		assetSymbol := strings.ToUpper(strings.TrimSpace(asset.Symbol))
		assetName := strings.ToLower(strings.TrimSpace(asset.Name))
		if id != "" && assetID == id || symbol != "" && assetSymbol == symbol || name != "" && assetName == name {
			return asset, true
		}
	}
	return defiLlamaStablecoinAsset{}, false
}

// stablecoinID formats a DefiLlama stablecoin ID whose JSON type can vary between string and number.
func stablecoinID(asset defiLlamaStablecoinAsset) string {
	switch value := asset.ID.(type) {
	case string:
		return strings.TrimSpace(value)
	case float64:
		return fmt.Sprintf("%.0f", value)
	case int:
		return fmt.Sprintf("%d", value)
	default:
		return ""
	}
}

// stablecoinSupply selects the best available supply value from a peg-keyed DefiLlama supply map.
func stablecoinSupply(values map[string]float64, pegType string) float64 {
	if len(values) == 0 {
		return 0
	}
	if pegType != "" {
		if value, ok := values[pegType]; ok {
			return value
		}
	}
	if value, ok := values["peggedUSD"]; ok {
		return value
	}
	for _, value := range values {
		return value
	}
	return 0
}

// cryptoDerivativesURL returns a human-facing provider URL for derivatives instruments where one is obvious.
func cryptoDerivativesURL(sourceName string, pair string) string {
	switch strings.ToLower(sourceName) {
	case "binance usd-m futures":
		return "https://www.binance.com/en/futures/" + strings.ToUpper(url.PathEscape(pair))
	case "bybit derivatives":
		return "https://www.bybit.com/trade/usdt/" + strings.ToUpper(url.PathEscape(pair))
	case "okx derivatives":
		return "https://www.okx.com/trade-swap/" + strings.ToLower(url.PathEscape(pair))
	default:
		return ""
	}
}

// coalesceStatus returns the first non-zero HTTP status code from left to right.
func coalesceStatus(values ...int) int {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

// coalesceInt64 returns the first non-zero int64 value from left to right.
func coalesceInt64(values ...int64) int64 {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}

// fallbackTimePtr returns fallback when value is nil or zero.
func fallbackTimePtr(value *time.Time, fallback time.Time) *time.Time {
	if value != nil && !value.IsZero() {
		return value
	}
	return &fallback
}

// maxPairFloat returns the larger floating-point argument.
func maxPairFloat(left float64, right float64) float64 {
	if left > right {
		return left
	}
	return right
}
