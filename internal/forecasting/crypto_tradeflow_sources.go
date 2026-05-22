package forecasting

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// binanceAggTrade contains one compressed aggregate trade returned by the Binance public market-data API.
type binanceAggTrade struct {
	// AggregateID is the provider aggregate trade identifier.
	AggregateID int64 `json:"a"`
	// Price is the execution price encoded as provider text.
	Price string `json:"p"`
	// Quantity is the executed base-asset quantity encoded as provider text.
	Quantity string `json:"q"`
	// FirstTradeID is the first raw trade identifier included in this aggregate.
	FirstTradeID int64 `json:"f"`
	// LastTradeID is the last raw trade identifier included in this aggregate.
	LastTradeID int64 `json:"l"`
	// TradeTimeMillis is the provider trade time in Unix milliseconds.
	TradeTimeMillis int64 `json:"T"`
	// BuyerIsMaker is true when the buyer was the maker, which implies sell-side taker pressure.
	BuyerIsMaker bool `json:"m"`
}

// bybitKlineResponse contains the V5 market kline wrapper used for spot and derivatives candle watches.
type bybitKlineResponse struct {
	// RetCode is zero when the provider call succeeds.
	RetCode int `json:"retCode"`
	// RetMsg is the provider diagnostic message.
	RetMsg string `json:"retMsg"`
	// Result contains provider kline rows.
	Result struct {
		// Category is the market category returned by Bybit, for example spot or linear.
		Category string `json:"category"`
		// Symbol is the provider symbol returned by Bybit.
		Symbol string `json:"symbol"`
		// List contains newest-first OHLCV rows encoded as strings.
		List [][]string `json:"list"`
	} `json:"result"`
}

// kuCoinCandleResponse contains the public KuCoin candle wrapper.
type kuCoinCandleResponse struct {
	// Code is the KuCoin response code where 200000 indicates success.
	Code string `json:"code"`
	// Data contains candle rows encoded as provider strings.
	Data [][]string `json:"data"`
}

// okxTradesResponse contains recent public OKX trades for one instrument.
type okxTradesResponse struct {
	// Code is the OKX response code where 0 indicates success.
	Code string `json:"code"`
	// Msg is a provider diagnostic message for non-zero codes.
	Msg string `json:"msg"`
	// Data contains recent trade rows.
	Data []okxTrade `json:"data"`
}

// okxTrade contains one OKX recent trade row.
type okxTrade struct {
	// InstID is the provider instrument identifier.
	InstID string `json:"instId"`
	// TradeID is the provider trade identifier.
	TradeID string `json:"tradeId"`
	// Price is the trade price encoded as provider text.
	Price string `json:"px"`
	// Size is the trade size encoded as provider text.
	Size string `json:"sz"`
	// Side is buy or sell from the provider perspective.
	Side string `json:"side"`
	// TimestampMillis is the provider trade timestamp in Unix milliseconds encoded as text.
	TimestampMillis string `json:"ts"`
}

// normalizedTradeFlow stores provider-independent signed notional aggregates for trade-burst scoring.
type normalizedTradeFlow struct {
	// TradeCount is the number of usable trades in the sampled window.
	TradeCount int
	// BuyNotional is the sum of trades classified as aggressive buy pressure.
	BuyNotional float64
	// SellNotional is the sum of trades classified as aggressive sell pressure.
	SellNotional float64
	// FirstSeenAt is the oldest trade timestamp in the sample when available.
	FirstSeenAt time.Time
	// LastSeenAt is the newest trade timestamp in the sample when available.
	LastSeenAt time.Time
}

// fetchBinanceAggTrades collects Binance compressed aggregate trades and converts them into trade-flow burst watches.
func (i *Ingestor) fetchBinanceAggTrades(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BinanceAggTradeSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BinanceAggTradeSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.BinanceBaseURL, "/api/v3/aggTrades"), url.Values{"symbol": {pair}, "limit": {"1000"}})
		var response []binanceAggTrade
		status, err := i.getJSON(ctx, "binance_agg_trades", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		flow := tradeFlowFromBinanceAggTrades(response)
		observation, forecast := tradeFlowForecast("binance_agg_trades", "Binance Aggregate Trades", symbol, flow, endpoint, status, time.Now().UTC(), "binance-agg-trades-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchBybitKlines collects Bybit V5 klines and converts them into cross-exchange momentum watches.
func (i *Ingestor) fetchBybitKlines(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BybitKlineSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BybitKlineSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		category := strings.TrimSpace(nonEmpty(symbol.Category, "spot"))
		endpoint := queryURL(withPath(i.endpoints.BybitBaseURL, "/v5/market/kline"), url.Values{"category": {category}, "symbol": {pair}, "interval": {"15"}, "limit": {"24"}})
		var response bybitKlineResponse
		status, err := i.getJSON(ctx, "bybit_klines", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if response.RetCode != 0 {
			failures = append(failures, fmt.Sprintf("Bybit kline returned %d: %s", response.RetCode, response.RetMsg))
			continue
		}
		observation, forecast := candleMomentumForecast("bybit_klines", "Bybit Klines", "bybit_klines", symbol, rowsFromBybitKlines(response.Result.List), endpoint, status, time.Now().UTC(), "bybit-klines-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchKuCoinCandles collects KuCoin public candles and converts them into cross-exchange momentum watches.
func (i *Ingestor) fetchKuCoinCandles(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.KuCoinCandleSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.KuCoinCandleSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.KuCoinBaseURL, "/api/v1/market/candles"), url.Values{"symbol": {pair}, "type": {"15min"}})
		var response kuCoinCandleResponse
		status, err := i.getJSON(ctx, "kucoin_candles", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if response.Code != "" && response.Code != "200000" {
			failures = append(failures, "KuCoin candles returned code "+response.Code)
			continue
		}
		observation, forecast := candleMomentumForecast("kucoin_candles", "KuCoin Candles", "kucoin_candles", symbol, rowsFromKuCoinCandles(response.Data), endpoint, status, time.Now().UTC(), "kucoin-candles-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// fetchOKXTrades collects recent OKX trades and converts them into trade-flow burst watches.
func (i *Ingestor) fetchOKXTrades(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.OKXTradeSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.OKXTradeSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/market/trades"), url.Values{"instId": {pair}, "limit": {"100"}})
		var response okxTradesResponse
		status, err := i.getJSON(ctx, "okx_trades", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if response.Code != "" && response.Code != "0" {
			failures = append(failures, fmt.Sprintf("OKX trades returned %s: %s", response.Code, response.Msg))
			continue
		}
		flow := tradeFlowFromOKXTrades(response.Data)
		observation, forecast := tradeFlowForecast("okx_trades", "OKX Trades", symbol, flow, endpoint, status, time.Now().UTC(), "okx-trades-v1")
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// tradeFlowForecast converts signed recent-trade aggregates into an explainable pressure watch.
func tradeFlowForecast(kind string, sourceName string, symbol config.ForecastingCryptoExchangeSymbol, flow normalizedTradeFlow, endpoint string, status int, now time.Time, normalizerVersion string) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
	label := nonEmpty(symbol.Name, pair)
	total := flow.BuyNotional + flow.SellNotional
	imbalance := notionalOrderBookImbalance(flow.BuyNotional, flow.SellNotional)
	probability := clamp01(0.15 + absFloat(imbalance)*0.55 + clamp01(log10Positive(total)/9.0)*0.20 + clamp01(float64(flow.TradeCount)/1000.0)*0.10)
	side := "balanced"
	if imbalance >= 0.15 {
		side = "buy-pressure"
	} else if imbalance <= -0.15 {
		side = "sell-pressure"
	}
	summary := fmt.Sprintf("%s recent trade flow for %s: trades %d, buy notional %.2f, sell notional %.2f, taker-flow imbalance %.4f (%s). Probability is a trade-burst and pressure watch score, not a deterministic price forecast.", sourceName, label, flow.TradeCount, flow.BuyNotional, flow.SellNotional, imbalance, side)
	signals := append(cryptoSignals(kind, imbalance*100, total, flow.TradeCount), "trade_flow", "microstructure", "burst_watch")
	if side == "buy-pressure" {
		signals = append(signals, "aggressive_buy_pressure")
	} else if side == "sell-pressure" {
		signals = append(signals, "aggressive_sell_pressure")
	}
	observation := SourceObservation{Kind: kind, Subject: pair, Title: "Crypto trade-flow burst watch: " + label, Summary: summary, URL: cryptoProviderURL(sourceName, pair), SourceName: sourceName, DedupKey: kind + ":" + normalizeDedupeKey(pair), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: timePtr(flow.LastSeenAt), Confidence: payloadConfidence(flow.TradeCount, 100, 0.80), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: kind, Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: normalizerVersion}}
	return observation, forecastFromObservation(observation, "live-"+kind+"-"+shortHash(pair, 12), nonEmpty(symbol.Horizon, "2h"), 10*time.Minute)
}

// tradeFlowFromBinanceAggTrades converts Binance aggregate trades into signed notional pressure aggregates.
func tradeFlowFromBinanceAggTrades(trades []binanceAggTrade) normalizedTradeFlow {
	flow := normalizedTradeFlow{}
	for _, trade := range trades {
		price := parseFloatLoose(trade.Price)
		quantity := parseFloatLoose(trade.Quantity)
		if price <= 0 || quantity <= 0 {
			continue
		}
		notional := price * quantity
		if trade.BuyerIsMaker {
			flow.SellNotional += notional
		} else {
			flow.BuyNotional += notional
		}
		flow.TradeCount++
		mergeTradeTime(&flow, millisTime(trade.TradeTimeMillis))
	}
	return flow
}

// tradeFlowFromOKXTrades converts OKX recent trades into signed notional pressure aggregates.
func tradeFlowFromOKXTrades(trades []okxTrade) normalizedTradeFlow {
	flow := normalizedTradeFlow{}
	for _, trade := range trades {
		price := parseFloatLoose(trade.Price)
		size := parseFloatLoose(trade.Size)
		if price <= 0 || size <= 0 {
			continue
		}
		notional := price * size
		switch strings.ToLower(strings.TrimSpace(trade.Side)) {
		case "buy":
			flow.BuyNotional += notional
		case "sell":
			flow.SellNotional += notional
		default:
			continue
		}
		flow.TradeCount++
		mergeTradeTime(&flow, millisTime(int64(parseFloatLoose(trade.TimestampMillis))))
	}
	return flow
}

// mergeTradeTime expands the time bounds stored in a trade-flow aggregate.
func mergeTradeTime(flow *normalizedTradeFlow, value time.Time) {
	if flow == nil || value.IsZero() {
		return
	}
	if flow.FirstSeenAt.IsZero() || value.Before(flow.FirstSeenAt) {
		flow.FirstSeenAt = value
	}
	if flow.LastSeenAt.IsZero() || value.After(flow.LastSeenAt) {
		flow.LastSeenAt = value
	}
}

// rowsFromBybitKlines converts Bybit newest-first string arrays into chronological candle rows.
func rowsFromBybitKlines(rows [][]string) []candleRow {
	out := make([]candleRow, 0, len(rows))
	for _, row := range rows {
		if len(row) < 6 {
			continue
		}
		out = append(out, candleRow{OpenTime: millisTime(int64(parseFloatLoose(row[0]))), Open: parseFloatLoose(row[1]), High: parseFloatLoose(row[2]), Low: parseFloatLoose(row[3]), Close: parseFloatLoose(row[4]), Volume: parseFloatLoose(row[5])})
	}
	sort.SliceStable(out, func(left int, right int) bool { return out[left].OpenTime.Before(out[right].OpenTime) })
	return out
}

// rowsFromKuCoinCandles converts KuCoin string arrays into chronological candle rows.
func rowsFromKuCoinCandles(rows [][]string) []candleRow {
	out := make([]candleRow, 0, len(rows))
	for _, row := range rows {
		if len(row) < 6 {
			continue
		}
		out = append(out, candleRow{OpenTime: time.Unix(int64(parseFloatLoose(row[0])), 0).UTC(), Open: parseFloatLoose(row[1]), Close: parseFloatLoose(row[2]), High: parseFloatLoose(row[3]), Low: parseFloatLoose(row[4]), Volume: parseFloatLoose(row[5])})
	}
	sort.SliceStable(out, func(left int, right int) bool { return out[left].OpenTime.Before(out[right].OpenTime) })
	return out
}

// _ keeps json imported even when future provider structs are build-pruned by tests that only inspect signatures.
var _ json.RawMessage
