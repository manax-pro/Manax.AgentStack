package forecasting

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// binanceDepthResponse contains the public Binance spot order book used for imbalance scoring.
type binanceDepthResponse struct {
	// LastUpdateID is the provider sequence marker for the returned depth snapshot.
	LastUpdateID int64 `json:"lastUpdateId"`
	// Bids contains price and quantity tuples encoded as provider strings.
	Bids [][]string `json:"bids"`
	// Asks contains price and quantity tuples encoded as provider strings.
	Asks [][]string `json:"asks"`
}

// binanceKlineResponse contains raw Binance kline rows because the upstream endpoint returns arrays, not named objects.
type binanceKlineResponse [][]any

// krakenOHLCResponse contains Kraken OHLC results keyed by the provider pair identifier plus an optional last cursor.
type krakenOHLCResponse struct {
	// Error contains provider-side request errors.
	Error []string `json:"error"`
	// Result contains OHLC rows keyed by Kraken pair plus the last cursor entry.
	Result map[string]json.RawMessage `json:"result"`
}

// okxCandlesResponse contains OKX candle rows for one public instrument.
type okxCandlesResponse struct {
	// Code is the OKX response code where 0 indicates success.
	Code string `json:"code"`
	// Msg is a provider diagnostic message for non-zero codes.
	Msg string `json:"msg"`
	// Data contains newest-first candle rows encoded as strings.
	Data [][]string `json:"data"`
}

// coinGeckoMarketChartResponse contains recent CoinGecko market chart arrays used for momentum scoring.
type coinGeckoMarketChartResponse struct {
	// Prices contains timestamp and price pairs.
	Prices [][]float64 `json:"prices"`
	// MarketCaps contains timestamp and market capitalization pairs.
	MarketCaps [][]float64 `json:"market_caps"`
	// TotalVolumes contains timestamp and volume pairs.
	TotalVolumes [][]float64 `json:"total_volumes"`
}

// mempoolRecommendedFeesResponse contains mempool.space fee-rate recommendations in sats/vB.
type mempoolRecommendedFeesResponse struct {
	// FastestFee is the recommended fee rate for fastest inclusion.
	FastestFee float64 `json:"fastestFee"`
	// HalfHourFee is the recommended fee rate for roughly half-hour inclusion.
	HalfHourFee float64 `json:"halfHourFee"`
	// HourFee is the recommended fee rate for roughly one-hour inclusion.
	HourFee float64 `json:"hourFee"`
	// EconomyFee is the recommended lower-priority fee rate.
	EconomyFee float64 `json:"economyFee"`
	// MinimumFee is the minimum relayed fee rate.
	MinimumFee float64 `json:"minimumFee"`
}

// etherscanGasOracleResponse contains the Etherscan gas oracle wrapper.
type etherscanGasOracleResponse struct {
	// Status is the provider status code encoded as text.
	Status string `json:"status"`
	// Message is the provider status text.
	Message string `json:"message"`
	// Result contains the gas-oracle values when the request succeeds.
	Result etherscanGasOracleResult `json:"result"`
}

// etherscanGasOracleResult contains gas price estimates and base-fee diagnostics in gwei.
type etherscanGasOracleResult struct {
	// SafeGasPrice is the low-priority gas price encoded as text.
	SafeGasPrice string `json:"SafeGasPrice"`
	// ProposeGasPrice is the normal-priority gas price encoded as text.
	ProposeGasPrice string `json:"ProposeGasPrice"`
	// FastGasPrice is the high-priority gas price encoded as text.
	FastGasPrice string `json:"FastGasPrice"`
	// SuggestBaseFee is the current suggested base fee encoded as text.
	SuggestBaseFee string `json:"suggestBaseFee"`
	// GasUsedRatio contains recent block gas-used ratios encoded as a comma-separated string.
	GasUsedRatio string `json:"gasUsedRatio"`
}

// fetchBinanceDepth collects spot order-book depth snapshots and converts them into imbalance watches.
func (i *Ingestor) fetchBinanceDepth(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BinanceDepthSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BinanceDepthSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.BinanceBaseURL, "/api/v3/depth"), url.Values{"symbol": {pair}, "limit": {"100"}})
		var response binanceDepthResponse
		status, err := i.getJSON(ctx, "binance_depth", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := binanceDepthForecast(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// binanceDepthForecast converts one Binance depth response into a spot order-book imbalance watch.
func binanceDepthForecast(symbol config.ForecastingCryptoExchangeSymbol, response binanceDepthResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
	label := nonEmpty(symbol.Name, pair)
	bidNotional, bidLevels := depthNotional(response.Bids)
	askNotional, askLevels := depthNotional(response.Asks)
	imbalance := notionalOrderBookImbalance(bidNotional, askNotional)
	probability := clamp01(0.20 + absFloat(imbalance)*0.65 + clamp01(log10Positive(bidNotional+askNotional)/10.0)*0.15)
	side := "balanced"
	if imbalance >= 0.12 {
		side = "bid-heavy"
	} else if imbalance <= -0.12 {
		side = "ask-heavy"
	}
	summary := fmt.Sprintf("Binance order-book depth for %s: bid notional %.2f across %d levels, ask notional %.2f across %d levels, imbalance %.4f (%s). Probability is an order-book pressure watch score, not a deterministic directional forecast.", label, bidNotional, bidLevels, askNotional, askLevels, imbalance, side)
	signals := append(cryptoSignals("binance_depth", imbalance*100, bidNotional+askNotional, bidLevels+askLevels), "order_book", "microstructure")
	if side == "bid-heavy" {
		signals = append(signals, "bid_imbalance")
	} else if side == "ask-heavy" {
		signals = append(signals, "ask_imbalance")
	}
	observation := SourceObservation{Kind: "binance_depth", Subject: pair, Title: "Crypto order-book imbalance watch: " + label, Summary: summary, URL: "https://www.binance.com/en/trade/" + url.PathEscape(pair), SourceName: "Binance Depth", DedupKey: "binance_depth:" + normalizeDedupeKey(pair), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(bidLevels+askLevels, 120, 0.82), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: "binance_depth", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "binance-depth-v1"}}
	return observation, forecastFromObservation(observation, "live-binance-depth-"+shortHash(pair, 12), nonEmpty(symbol.Horizon, "4h"), 10*time.Minute)
}

// fetchBinanceKlines collects recent spot candles and converts them into momentum and volume acceleration watches.
func (i *Ingestor) fetchBinanceKlines(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BinanceKlineSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BinanceKlineSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.BinanceBaseURL, "/api/v3/klines"), url.Values{"symbol": {pair}, "interval": {"15m"}, "limit": {"16"}})
		var response binanceKlineResponse
		status, err := i.getJSON(ctx, "binance_klines", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := candleMomentumForecast("binance_klines", "Binance Klines", "binance_klines", symbol, rowsFromBinanceKlines(response), endpoint, status, time.Now().UTC(), "binance-klines-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchKrakenOHLC collects Kraken OHLC rows and converts them into public momentum watches.
func (i *Ingestor) fetchKrakenOHLC(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.KrakenOHLCPairs) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.KrakenOHLCPairs {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.KrakenBaseURL, "/0/public/OHLC"), url.Values{"pair": {pair}, "interval": {"15"}})
		var response krakenOHLCResponse
		status, err := i.getJSON(ctx, "kraken_ohlc", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if len(response.Error) > 0 {
			failures = append(failures, strings.Join(response.Error, "; "))
			continue
		}
		rows := rowsFromKrakenOHLC(response.Result)
		observation, forecast := candleMomentumForecast("kraken_ohlc", "Kraken OHLC", "kraken_ohlc", symbol, rows, endpoint, status, time.Now().UTC(), "kraken-ohlc-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchOKXCandles collects OKX spot candle rows and converts them into momentum watches.
func (i *Ingestor) fetchOKXCandles(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.OKXCandleSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.OKXCandleSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/market/candles"), url.Values{"instId": {pair}, "bar": {"15m"}, "limit": {"16"}})
		var response okxCandlesResponse
		status, err := i.getJSON(ctx, "okx_candles", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if response.Code != "" && response.Code != "0" {
			failures = append(failures, nonEmpty(response.Msg, "OKX returned non-zero response code "+response.Code))
			continue
		}
		observation, forecast := candleMomentumForecast("okx_candles", "OKX Candles", "okx_candles", symbol, rowsFromOKXCandles(response.Data), endpoint, status, time.Now().UTC(), "okx-candles-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchCoinGeckoMarketCharts collects recent price and volume history from CoinGecko market-chart endpoints.
func (i *Ingestor) fetchCoinGeckoMarketCharts(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinGeckoMarketChartAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CoinGeckoMarketChartAssets {
		id := strings.ToLower(strings.TrimSpace(asset.ID))
		if id == "" {
			continue
		}
		quote := strings.ToLower(nonEmpty(asset.QuoteCurrency, "usd"))
		endpoint := queryURL(withPath(i.endpoints.CoinGeckoBaseURL, "/api/v3/coins/"+url.PathEscape(id)+"/market_chart"), url.Values{"vs_currency": {quote}, "days": {"1"}})
		var response coinGeckoMarketChartResponse
		status, err := i.getJSON(ctx, "coingecko_market_chart", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := coinGeckoMarketChartForecast(asset, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinGeckoMarketChartForecast converts one market-chart payload into a recent momentum watch.
func coinGeckoMarketChartForecast(asset config.ForecastingCryptoDataAsset, response coinGeckoMarketChartResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	base := strings.ToLower(strings.TrimSpace(asset.ID))
	quote := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "USD"))
	label := nonEmpty(asset.Name, nonEmpty(asset.Symbol, base))
	rows := rowsFromMarketChart(response)
	observation, forecast := candleMomentumForecast("coingecko_market_chart", "CoinGecko Market Chart", "coingecko_market_chart", config.ForecastingCryptoExchangeSymbol{Symbol: base + "/" + quote, Name: label, Horizon: asset.Horizon}, rows, endpoint, status, now, "coingecko-market-chart-v1")
	observation.URL = "https://www.coingecko.com/en/coins/" + url.PathEscape(base)
	return observation, forecast
}

// fetchMempoolBitcoin collects keyless Bitcoin fee-pressure signals from mempool.space-compatible APIs.
func (i *Ingestor) fetchMempoolBitcoin(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.MempoolBitcoinWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.MempoolBitcoinWatches {
		endpoint := withPath(i.endpoints.MempoolSpaceBaseURL, "/api/v1/fees/recommended")
		var response mempoolRecommendedFeesResponse
		status, err := i.getJSON(ctx, "mempool_bitcoin", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := mempoolBitcoinForecast(watch, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// mempoolBitcoinForecast converts recommended fee rates into a Bitcoin network-congestion watch.
func mempoolBitcoinForecast(watch config.ForecastingBitcoinNetworkWatch, response mempoolRecommendedFeesResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	label := nonEmpty(watch.Name, "Bitcoin mempool")
	spread := response.FastestFee - response.HourFee
	probability := clamp01(0.15 + clamp01(response.FastestFee/150.0)*0.65 + clamp01(spread/80.0)*0.20)
	summary := fmt.Sprintf("mempool.space recommended Bitcoin fees for %s: fastest %.2f sat/vB, half-hour %.2f sat/vB, hour %.2f sat/vB, economy %.2f sat/vB, minimum %.2f sat/vB. Probability is a network congestion and fee-pressure watch score.", label, response.FastestFee, response.HalfHourFee, response.HourFee, response.EconomyFee, response.MinimumFee)
	signals := []string{"market", "crypto", "bitcoin", "mempool", "fee_pressure", "network_congestion", "public_source"}
	if response.FastestFee >= 50 {
		signals = append(signals, "high_fee_pressure")
	}
	observation := SourceObservation{Kind: "mempool_bitcoin", Subject: "bitcoin-network", Title: "Bitcoin network congestion watch: " + label, Summary: summary, URL: "https://mempool.space/", SourceName: "mempool.space", DedupKey: "mempool_bitcoin:bitcoin-network", Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(response.FastestFee, response.HalfHourFee, response.HourFee, response.EconomyFee), 4, 0.80), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: "mempool_bitcoin", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "mempool-fees-v1"}}
	return observation, forecastFromObservation(observation, "live-mempool-bitcoin", nonEmpty(watch.Horizon, "6h"), 15*time.Minute)
}

// fetchEtherscanGas collects Etherscan gas-oracle samples with optional credential rotation and quota accounting.
func (i *Ingestor) fetchEtherscanGas(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.EtherscanGasWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.EtherscanGasWatches {
		chainID := strings.TrimSpace(nonEmpty(watch.ChainID, "1"))
		values := url.Values{"chainid": {chainID}, "module": {"gastracker"}, "action": {"gasoracle"}}
		selection := i.selectCredential("etherscan_gas", cfg.EtherscanAPIKeyEnv)
		if selection != nil {
			values.Set("apikey", selection.Value)
		}
		endpoint := queryURL(withPath(i.endpoints.EtherscanBaseURL, "/v2/api"), values)
		var response etherscanGasOracleResponse
		status, err := i.getJSON(ctx, "etherscan_gas", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := etherscanGasForecast(watch, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// etherscanGasForecast converts one gas-oracle response into an Ethereum network-congestion watch.
func etherscanGasForecast(watch config.ForecastingEthereumGasWatch, response etherscanGasOracleResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if response.Status != "" && response.Status != "1" {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Etherscan gas oracle returned %s: %s", response.Status, response.Message)
	}
	chainID := nonEmpty(watch.ChainID, "1")
	label := nonEmpty(watch.Name, "Ethereum gas chain "+chainID)
	safeGas := parseFloatLoose(response.Result.SafeGasPrice)
	proposeGas := parseFloatLoose(response.Result.ProposeGasPrice)
	fastGas := parseFloatLoose(response.Result.FastGasPrice)
	baseFee := parseFloatLoose(response.Result.SuggestBaseFee)
	usedRatio := averageCSVFloats(response.Result.GasUsedRatio)
	probability := clamp01(0.15 + clamp01(fastGas/150.0)*0.45 + clamp01(baseFee/100.0)*0.25 + clamp01(usedRatio)*0.15)
	summary := fmt.Sprintf("Etherscan gas oracle for %s: safe %.2f gwei, proposed %.2f gwei, fast %.2f gwei, suggested base fee %.4f gwei, recent gas-used ratio %.4f. Probability is an Ethereum network congestion and fee-pressure watch score.", label, safeGas, proposeGas, fastGas, baseFee, usedRatio)
	signals := []string{"market", "crypto", "ethereum", "gas", "fee_pressure", "network_congestion", "public_source"}
	if fastGas >= 50 || usedRatio >= 0.75 {
		signals = append(signals, "high_fee_pressure")
	}
	observation := SourceObservation{Kind: "etherscan_gas", Subject: "ethereum-chain-" + chainID, Title: "Ethereum gas pressure watch: " + label, Summary: summary, URL: "https://etherscan.io/gastracker", SourceName: "Etherscan", DedupKey: "etherscan_gas:" + normalizeDedupeKey(chainID), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(safeGas, proposeGas, fastGas, baseFee), 4, 0.82), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: "etherscan_gas", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "etherscan-gas-v1"}}
	return observation, forecastFromObservation(observation, "live-etherscan-gas-"+shortHash(chainID, 12), nonEmpty(watch.Horizon, "6h"), 10*time.Minute), nil
}

// candleRow is a normalized OHLCV row used by cross-provider momentum scoring.
type candleRow struct {
	// OpenTime is the provider candle-open timestamp when available.
	OpenTime time.Time
	// Open is the candle open price.
	Open float64
	// High is the candle high price.
	High float64
	// Low is the candle low price.
	Low float64
	// Close is the candle close price.
	Close float64
	// Volume is the base or quote volume depending on the provider.
	Volume float64
	// Trades is the number of trades in the candle when provided.
	Trades int
}

// candleMomentumForecast converts recent OHLCV rows into a normalized momentum and volume-acceleration watch.
func candleMomentumForecast(kind string, sourceName string, signalProvider string, symbol config.ForecastingCryptoExchangeSymbol, rows []candleRow, endpoint string, status int, now time.Time, normalizerVersion string) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
	label := nonEmpty(symbol.Name, pair)
	first, last := firstLastValidCandle(rows)
	change := percentChange(first.Close, last.Close)
	rangePct := percentChange(last.Low, last.High)
	volume := totalCandleVolume(rows)
	trades := totalCandleTrades(rows)
	probability := clamp01(cryptoVolatilityProbability(change, volume, trades)*0.75 + clamp01(absFloat(rangePct)/16.0)*0.25)
	summary := fmt.Sprintf("%s recent candle history for %s: first close %.8f, latest close %.8f, window change %.2f%%, last-candle range %.2f%%, cumulative volume %.2f, trades %d. Probability is a momentum/volatility watch score, not a deterministic price forecast.", sourceName, label, first.Close, last.Close, change, rangePct, volume, trades)
	signals := append(cryptoSignals(signalProvider, change, volume, trades), "candles", "momentum")
	if absFloat(rangePct) >= 5 {
		signals = append(signals, "wide_intraperiod_range")
	}
	observation := SourceObservation{Kind: kind, Subject: pair, Title: "Crypto candle momentum watch: " + label, Summary: summary, URL: cryptoProviderURL(strings.TrimSuffix(sourceName, " Klines"), pair), SourceName: sourceName, DedupKey: kind + ":" + normalizeDedupeKey(pair), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: timePtr(last.OpenTime), Confidence: payloadConfidence(len(rows), 12, 0.82), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: kind, Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: normalizerVersion}}
	return observation, forecastFromObservation(observation, "live-"+kind+"-"+shortHash(pair, 12), nonEmpty(symbol.Horizon, "6h"), 15*time.Minute)
}

// rowsFromBinanceKlines converts Binance array-form kline rows into normalized candle rows.
func rowsFromBinanceKlines(response binanceKlineResponse) []candleRow {
	rows := make([]candleRow, 0, len(response))
	for _, row := range response {
		if len(row) < 6 {
			continue
		}
		rows = append(rows, candleRow{OpenTime: millisAnyTime(row[0]), Open: anyFloat(row[1]), High: anyFloat(row[2]), Low: anyFloat(row[3]), Close: anyFloat(row[4]), Volume: anyFloat(row[5]), Trades: anyIntAt(row, 8)})
	}
	return rows
}

// rowsFromKrakenOHLC converts Kraken result rows into normalized candle rows.
func rowsFromKrakenOHLC(result map[string]json.RawMessage) []candleRow {
	for key, raw := range result {
		if key == "last" {
			continue
		}
		var providerRows [][]any
		if err := json.Unmarshal(raw, &providerRows); err != nil {
			continue
		}
		rows := make([]candleRow, 0, len(providerRows))
		for _, row := range providerRows {
			if len(row) < 7 {
				continue
			}
			rows = append(rows, candleRow{OpenTime: unixAnyTime(row[0]), Open: anyFloat(row[1]), High: anyFloat(row[2]), Low: anyFloat(row[3]), Close: anyFloat(row[4]), Volume: anyFloat(row[6]), Trades: anyIntAt(row, 8)})
		}
		return rows
	}
	return nil
}

// rowsFromOKXCandles converts OKX string-array candle rows into normalized chronological candle rows.
func rowsFromOKXCandles(data [][]string) []candleRow {
	rows := make([]candleRow, 0, len(data))
	for _, row := range data {
		if len(row) < 6 {
			continue
		}
		rows = append(rows, candleRow{OpenTime: millisTime(int64(parseFloatLoose(row[0]))), Open: parseFloatLoose(row[1]), High: parseFloatLoose(row[2]), Low: parseFloatLoose(row[3]), Close: parseFloatLoose(row[4]), Volume: parseFloatLoose(row[5]), Trades: 0})
	}
	for left, right := 0, len(rows)-1; left < right; left, right = left+1, right-1 {
		rows[left], rows[right] = rows[right], rows[left]
	}
	return rows
}

// rowsFromMarketChart converts CoinGecko market-chart price and volume arrays into normalized rows.
func rowsFromMarketChart(response coinGeckoMarketChartResponse) []candleRow {
	limit := minInt(len(response.Prices), len(response.TotalVolumes))
	rows := make([]candleRow, 0, limit)
	for index := 0; index < limit; index++ {
		if len(response.Prices[index]) < 2 || len(response.TotalVolumes[index]) < 2 {
			continue
		}
		price := response.Prices[index][1]
		rows = append(rows, candleRow{OpenTime: millisTime(int64(response.Prices[index][0])), Open: price, High: price, Low: price, Close: price, Volume: response.TotalVolumes[index][1]})
	}
	return rows
}

// depthNotional returns the cumulative price*quantity notional and count of usable levels.
func depthNotional(levels [][]string) (float64, int) {
	var total float64
	var count int
	for _, level := range levels {
		if len(level) < 2 {
			continue
		}
		price := parseFloatLoose(level[0])
		quantity := parseFloatLoose(level[1])
		if price <= 0 || quantity <= 0 {
			continue
		}
		total += price * quantity
		count++
	}
	return total, count
}

// orderBookImbalance returns (bid-ask)/(bid+ask) and degrades to zero for empty books.
func notionalOrderBookImbalance(bidNotional float64, askNotional float64) float64 {
	denominator := bidNotional + askNotional
	if denominator <= 0 {
		return 0
	}
	return (bidNotional - askNotional) / denominator
}

// firstLastValidCandle returns the first and last non-zero candle close values from rows.
func firstLastValidCandle(rows []candleRow) (candleRow, candleRow) {
	var first candleRow
	var last candleRow
	for _, row := range rows {
		if row.Close <= 0 {
			continue
		}
		if first.Close == 0 {
			first = row
		}
		last = row
	}
	if first.Close == 0 {
		first = candleRow{Close: 0}
	}
	if last.Close == 0 {
		last = first
	}
	return first, last
}

// totalCandleVolume sums positive candle volumes.
func totalCandleVolume(rows []candleRow) float64 {
	var total float64
	for _, row := range rows {
		if row.Volume > 0 {
			total += row.Volume
		}
	}
	return total
}

// totalCandleTrades sums positive candle trade counts.
func totalCandleTrades(rows []candleRow) int {
	var total int
	for _, row := range rows {
		if row.Trades > 0 {
			total += row.Trades
		}
	}
	return total
}

// anyFloat converts provider array values into float64 without panicking on unexpected types.
func anyFloat(value any) float64 {
	switch typed := value.(type) {
	case float64:
		return typed
	case string:
		return parseFloatLoose(typed)
	case json.Number:
		parsed, _ := typed.Float64()
		return parsed
	default:
		return 0
	}
}

// anyIntAt converts one provider array position into int without panicking on short rows.
func anyIntAt(row []any, index int) int {
	if index < 0 || index >= len(row) {
		return 0
	}
	return int(anyFloat(row[index]))
}

// millisAnyTime converts a provider array value containing Unix milliseconds into UTC time.
func millisAnyTime(value any) time.Time {
	return millisTime(int64(anyFloat(value)))
}

// unixAnyTime converts a provider array value containing Unix seconds into UTC time.
func unixAnyTime(value any) time.Time {
	seconds := int64(anyFloat(value))
	if seconds <= 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0).UTC()
}

// millisTime converts positive Unix milliseconds into UTC time.
func millisTime(value int64) time.Time {
	if value <= 0 {
		return time.Time{}
	}
	return time.UnixMilli(value).UTC()
}

// timePtr returns a pointer to value unless value is the zero time.
func timePtr(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	utc := value.UTC()
	return &utc
}

// averageCSVFloats returns the arithmetic mean of comma-separated provider numeric values.
func averageCSVFloats(value string) float64 {
	parts := strings.Split(value, ",")
	var sum float64
	var count int
	for _, part := range parts {
		parsed := parseFloatLoose(part)
		if parsed <= 0 {
			continue
		}
		sum += parsed
		count++
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}
