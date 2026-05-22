package forecasting

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// binanceTicker24hResponse contains the Binance 24-hour ticker fields used for crypto volatility and pump watches.
type binanceTicker24hResponse struct {
	// Symbol is the Binance spot pair identifier.
	Symbol string `json:"symbol"`
	// LastPrice is the most recent trade price encoded as text.
	LastPrice string `json:"lastPrice"`
	// PriceChangePercent is the 24-hour percentage change encoded as text.
	PriceChangePercent string `json:"priceChangePercent"`
	// Volume is the 24-hour base-asset volume encoded as text.
	Volume string `json:"volume"`
	// QuoteVolume is the 24-hour quote-asset volume encoded as text.
	QuoteVolume string `json:"quoteVolume"`
	// Count is the 24-hour trade count.
	Count int `json:"count"`
	// CloseTime is the end of the 24-hour ticker window in Unix milliseconds.
	CloseTime int64 `json:"closeTime"`
}

// coinbaseStatsResponse contains Coinbase Exchange product statistics used for public crypto-market watches.
type coinbaseStatsResponse struct {
	// Open is the 24-hour opening price encoded as text.
	Open string `json:"open"`
	// High is the 24-hour high price encoded as text.
	High string `json:"high"`
	// Low is the 24-hour low price encoded as text.
	Low string `json:"low"`
	// Last is the latest price encoded as text.
	Last string `json:"last"`
	// Volume is the 24-hour product volume encoded as text.
	Volume string `json:"volume"`
}

// krakenTickerResponse contains Kraken public ticker results keyed by provider-normalized pair names.
type krakenTickerResponse struct {
	// Error contains provider errors when the public ticker request is invalid or rate-limited.
	Error []string `json:"error"`
	// Result contains pair ticker records keyed by Kraken's internal pair identifier.
	Result map[string]krakenTicker `json:"result"`
}

// krakenTicker contains one Kraken pair ticker payload.
type krakenTicker struct {
	// Close contains latest trade price and lot volume values.
	Close []string `json:"c"`
	// Volume contains today and 24-hour base volumes.
	Volume []string `json:"v"`
	// Open is the 24-hour opening price encoded as text.
	Open string `json:"o"`
	// High contains today and 24-hour high prices.
	High []string `json:"h"`
	// Low contains today and 24-hour low prices.
	Low []string `json:"l"`
	// Trades contains today and 24-hour trade counts.
	Trades []int `json:"t"`
}

// coinPaprikaTickerResponse contains the CoinPaprika ticker fields used for public crypto-market watches.
type coinPaprikaTickerResponse struct {
	// ID is the provider asset identifier.
	ID string `json:"id"`
	// Name is the provider asset display name.
	Name string `json:"name"`
	// Symbol is the provider asset symbol.
	Symbol string `json:"symbol"`
	// LastUpdated is the provider update timestamp.
	LastUpdated string `json:"last_updated"`
	// Quotes contains quoted metrics keyed by quote currency.
	Quotes map[string]coinPaprikaQuote `json:"quotes"`
}

// coinPaprikaQuote contains quoted CoinPaprika market metrics.
type coinPaprikaQuote struct {
	// Price is the current quote price.
	Price float64 `json:"price"`
	// Volume24h is the 24-hour traded volume.
	Volume24h float64 `json:"volume_24h"`
	// MarketCap is the quoted market capitalization.
	MarketCap float64 `json:"market_cap"`
	// PercentChange1h is the 1-hour percentage change.
	PercentChange1h float64 `json:"percent_change_1h"`
	// PercentChange24h is the 24-hour percentage change.
	PercentChange24h float64 `json:"percent_change_24h"`
	// PercentChange7d is the 7-day percentage change.
	PercentChange7d float64 `json:"percent_change_7d"`
}

// coinloreTickerResponse contains the CoinLore ticker response shape used by the public adapter.
type coinloreTickerResponse []coinloreTicker

// coinloreTicker contains one CoinLore ticker row.
type coinloreTicker struct {
	// ID is the CoinLore numeric asset identifier encoded as text.
	ID string `json:"id"`
	// Symbol is the compact asset symbol.
	Symbol string `json:"symbol"`
	// Name is the human-readable asset name.
	Name string `json:"name"`
	// PriceUSD is the current USD price encoded as text.
	PriceUSD string `json:"price_usd"`
	// PercentChange1h is the 1-hour percentage change encoded as text.
	PercentChange1h string `json:"percent_change_1h"`
	// PercentChange24h is the 24-hour percentage change encoded as text.
	PercentChange24h string `json:"percent_change_24h"`
	// PercentChange7d is the 7-day percentage change encoded as text.
	PercentChange7d string `json:"percent_change_7d"`
	// Volume24 is the 24-hour volume encoded as text.
	Volume24 string `json:"volume24"`
	// MarketCapUSD is the market capitalization encoded as text.
	MarketCapUSD string `json:"market_cap_usd"`
}

// defiLlamaPricesResponse contains DefiLlama current-price records keyed by chain:address or adapter-specific coin IDs.
type defiLlamaPricesResponse struct {
	// Coins contains price records keyed by the requested DefiLlama coin IDs.
	Coins map[string]defiLlamaCoinPrice `json:"coins"`
}

// defiLlamaCoinPrice contains one DefiLlama current-price record.
type defiLlamaCoinPrice struct {
	// Price is the current USD price.
	Price float64 `json:"price"`
	// Symbol is the asset symbol when exposed by the upstream source.
	Symbol string `json:"symbol"`
	// Timestamp is the upstream Unix timestamp.
	Timestamp int64 `json:"timestamp"`
	// Confidence is an upstream confidence value when provided.
	Confidence float64 `json:"confidence"`
}

// cryptoComparePriceFullResponse contains the CryptoCompare full-price response used by keyed/free-tier crypto watches.
type cryptoComparePriceFullResponse struct {
	// RAW contains machine-readable market metrics by base and quote symbol.
	RAW map[string]map[string]cryptoCompareQuote `json:"RAW"`
	// Message contains provider warnings or rate-limit notices.
	Message string `json:"Message"`
	// Response contains provider status strings, for example Error.
	Response string `json:"Response"`
}

// cryptoCompareQuote contains one CryptoCompare quote record.
type cryptoCompareQuote struct {
	// FromSymbol is the base asset symbol.
	FromSymbol string `json:"FROMSYMBOL"`
	// ToSymbol is the quote asset symbol.
	ToSymbol string `json:"TOSYMBOL"`
	// Price is the current quote price.
	Price float64 `json:"PRICE"`
	// ChangePct24Hour is the 24-hour percentage change.
	ChangePct24Hour float64 `json:"CHANGEPCT24HOUR"`
	// Volume24Hour is the base volume over the last 24 hours.
	Volume24Hour float64 `json:"VOLUME24HOUR"`
	// Volume24HourTo is the quote volume over the last 24 hours.
	Volume24HourTo float64 `json:"VOLUME24HOURTO"`
	// LastUpdate is the upstream Unix timestamp.
	LastUpdate int64 `json:"LASTUPDATE"`
}

// fetchBinanceCrypto collects public Binance 24-hour ticker samples for configured spot pairs.
func (i *Ingestor) fetchBinanceCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BinanceCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BinanceCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.BinanceBaseURL, "/api/v3/ticker/24hr"), url.Values{"symbol": {pair}})
		var response binanceTicker24hResponse
		status, err := i.getJSON(ctx, "binance_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := binanceForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// binanceForecastFromTicker converts one Binance 24-hour ticker payload into a volatility and pump-risk watch.
func binanceForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response binanceTicker24hResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(nonEmpty(response.Symbol, symbol.Symbol))
	label := nonEmpty(symbol.Name, pair)
	price := parseFloatLoose(response.LastPrice)
	change := parsePercentLoose(response.PriceChangePercent)
	volume := parseFloatLoose(response.QuoteVolume)
	probability := cryptoVolatilityProbability(change, volume, response.Count)
	publishedAt := millisTimePtr(response.CloseTime)
	summary := fmt.Sprintf("Binance 24h ticker for %s: last price %.8f, change %.2f%%, quote volume %.2f, trades %d. Probability is a short-horizon volatility/pump watch score, not a deterministic directional forecast.", label, price, change, volume, response.Count)
	observation := SourceObservation{Kind: "binance_crypto", Subject: pair, Title: "Crypto exchange volatility watch: " + label, Summary: summary, URL: "https://www.binance.com/en/trade/" + url.PathEscape(pair), SourceName: "Binance", DedupKey: "binance_crypto:" + normalizeDedupeKey(pair), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(4, 5, 0.82), Probability: &probability, Signals: cryptoSignals("binance", change, volume, response.Count), Provenance: Provenance{Adapter: "binance_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "binance-24hr-v1"}}
	return observation, forecastFromObservation(observation, "live-binance-"+shortHash(pair, 12), nonEmpty(symbol.Horizon, "24h"), 20*time.Minute)
}

// fetchCoinbaseCrypto collects Coinbase Exchange 24-hour product statistics for configured products.
func (i *Ingestor) fetchCoinbaseCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinbaseCryptoProducts) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, product := range cfg.CoinbaseCryptoProducts {
		id := strings.ToUpper(strings.TrimSpace(product.Symbol))
		if id == "" {
			continue
		}
		endpoint := withPath(i.endpoints.CoinbaseBaseURL, "/products/"+url.PathEscape(id)+"/stats")
		var response coinbaseStatsResponse
		status, err := i.getJSON(ctx, "coinbase_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := coinbaseForecastFromStats(product, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinbaseForecastFromStats converts one Coinbase Exchange stats payload into a crypto-market watch.
func coinbaseForecastFromStats(product config.ForecastingCryptoExchangeSymbol, response coinbaseStatsResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	id := strings.ToUpper(product.Symbol)
	label := nonEmpty(product.Name, id)
	last := parseFloatLoose(response.Last)
	open := parseFloatLoose(response.Open)
	change := percentChange(open, last)
	volume := parseFloatLoose(response.Volume)
	probability := cryptoVolatilityProbability(change, volume*last, 0)
	summary := fmt.Sprintf("Coinbase Exchange 24h stats for %s: last price %.8f, open %.8f, implied change %.2f%%, base volume %.4f. Probability is a short-horizon volatility watch score.", label, last, open, change, volume)
	observation := SourceObservation{Kind: "coinbase_crypto", Subject: id, Title: "Crypto exchange volatility watch: " + label, Summary: summary, URL: "https://exchange.coinbase.com/trade/" + url.PathEscape(id), SourceName: "Coinbase Exchange", DedupKey: "coinbase_crypto:" + normalizeDedupeKey(id), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(last, open, volume), 3, 0.78), Probability: &probability, Signals: cryptoSignals("coinbase", change, volume*last, 0), Provenance: Provenance{Adapter: "coinbase_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coinbase-stats-v1"}}
	return observation, forecastFromObservation(observation, "live-coinbase-"+shortHash(id, 12), nonEmpty(product.Horizon, "24h"), 20*time.Minute)
}

// fetchKrakenCrypto collects Kraken public ticker samples for configured spot pairs.
func (i *Ingestor) fetchKrakenCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.KrakenCryptoPairs) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, pair := range cfg.KrakenCryptoPairs {
		id := strings.ToUpper(strings.TrimSpace(pair.Symbol))
		if id == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.KrakenBaseURL, "/0/public/Ticker"), url.Values{"pair": {id}})
		var response krakenTickerResponse
		status, err := i.getJSON(ctx, "kraken_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, forecast, err := krakenForecastFromTicker(pair, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, obs)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// krakenForecastFromTicker converts one Kraken ticker payload into a crypto-market watch.
func krakenForecastFromTicker(pair config.ForecastingCryptoExchangeSymbol, response krakenTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if len(response.Error) > 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Kraken ticker returned errors: %s", strings.Join(response.Error, "; "))
	}
	var ticker krakenTicker
	var key string
	for key, ticker = range response.Result {
		break
	}
	if key == "" {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Kraken ticker returned no result for %s", pair.Symbol)
	}
	id := strings.ToUpper(nonEmpty(pair.Symbol, key))
	label := nonEmpty(pair.Name, id)
	last := firstFloat(ticker.Close)
	open := parseFloatLoose(ticker.Open)
	change := percentChange(open, last)
	volume := secondFloat(ticker.Volume)
	trades := secondInt(ticker.Trades)
	probability := cryptoVolatilityProbability(change, volume*last, trades)
	summary := fmt.Sprintf("Kraken public ticker for %s: last price %.8f, open %.8f, implied change %.2f%%, 24h volume %.4f, trades %d. Probability is a volatility/pump watch score.", label, last, open, change, volume, trades)
	observation := SourceObservation{Kind: "kraken_crypto", Subject: id, Title: "Crypto exchange volatility watch: " + label, Summary: summary, URL: "https://www.kraken.com/prices/" + strings.ToLower(url.PathEscape(id)), SourceName: "Kraken", DedupKey: "kraken_crypto:" + normalizeDedupeKey(id), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(last, open, volume)+nonZeroIntCount(trades), 4, 0.78), Probability: &probability, Signals: cryptoSignals("kraken", change, volume*last, trades), Provenance: Provenance{Adapter: "kraken_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "kraken-ticker-v1"}}
	return observation, forecastFromObservation(observation, "live-kraken-"+shortHash(id, 12), nonEmpty(pair.Horizon, "24h"), 20*time.Minute), nil
}

// fetchCoinPaprikaCrypto collects CoinPaprika public ticker samples for configured asset IDs.
func (i *Ingestor) fetchCoinPaprikaCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinPaprikaCryptoAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CoinPaprikaCryptoAssets {
		id := strings.TrimSpace(asset.ID)
		if id == "" {
			continue
		}
		endpoint := withPath(i.endpoints.CoinPaprikaBaseURL, "/v1/tickers/"+url.PathEscape(id))
		var response coinPaprikaTickerResponse
		status, err := i.getJSON(ctx, "coinpaprika_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := coinPaprikaForecastFromTicker(asset, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinPaprikaForecastFromTicker converts one CoinPaprika ticker response into a crypto-market watch.
func coinPaprikaForecastFromTicker(asset config.ForecastingCryptoDataAsset, response coinPaprikaTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	quoteKey := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "usd"))
	quote := response.Quotes[quoteKey]
	id := nonEmpty(response.ID, asset.ID)
	symbol := strings.ToUpper(nonEmpty(response.Symbol, asset.Symbol))
	label := nonEmpty(asset.Name, nonEmpty(response.Name, nonEmpty(symbol, id)))
	probability := cryptoVolatilityProbability(quote.PercentChange24h, quote.Volume24h, 0)
	publishedAt := parseFlexibleTime(response.LastUpdated)
	summary := fmt.Sprintf("CoinPaprika ticker for %s/%s: price %.8f, 1h %.2f%%, 24h %.2f%%, 7d %.2f%%, volume %.2f. Probability is a volatility/pump watch score.", label, quoteKey, quote.Price, quote.PercentChange1h, quote.PercentChange24h, quote.PercentChange7d, quote.Volume24h)
	observation := SourceObservation{Kind: "coinpaprika_crypto", Subject: strings.ToLower(id) + "/" + strings.ToLower(quoteKey), Title: "Crypto market-data watch: " + label + "/" + quoteKey, Summary: summary, URL: "https://coinpaprika.com/coin/" + url.PathEscape(id), SourceName: "CoinPaprika", DedupKey: "coinpaprika_crypto:" + normalizeDedupeKey(id+"/"+quoteKey), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 6*time.Hour, 0.82), Probability: &probability, Signals: cryptoSignals("coinpaprika", quote.PercentChange24h, quote.Volume24h, 0), Provenance: Provenance{Adapter: "coinpaprika_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coinpaprika-ticker-v1"}}
	return observation, forecastFromObservation(observation, "live-coinpaprika-"+shortHash(id+quoteKey, 12), nonEmpty(asset.Horizon, "24h"), 30*time.Minute)
}

// fetchCoinloreCrypto collects CoinLore public ticker samples for configured numeric asset IDs.
func (i *Ingestor) fetchCoinloreCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinloreCryptoAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CoinloreCryptoAssets {
		id := strings.TrimSpace(asset.ID)
		if id == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.CoinloreBaseURL, "/api/ticker/"), url.Values{"id": {id}})
		var response coinloreTickerResponse
		status, err := i.getJSON(ctx, "coinlore_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if len(response) == 0 {
			failures = append(failures, "CoinLore returned no ticker rows for "+id)
			continue
		}
		observation, forecast := coinloreForecastFromTicker(asset, response[0], endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinloreForecastFromTicker converts one CoinLore ticker row into a crypto-market watch.
func coinloreForecastFromTicker(asset config.ForecastingCryptoDataAsset, ticker coinloreTicker, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	id := nonEmpty(ticker.ID, asset.ID)
	symbol := strings.ToUpper(nonEmpty(ticker.Symbol, asset.Symbol))
	label := nonEmpty(asset.Name, nonEmpty(ticker.Name, nonEmpty(symbol, id)))
	price := parseFloatLoose(ticker.PriceUSD)
	change := parsePercentLoose(ticker.PercentChange24h)
	volume := parseFloatLoose(ticker.Volume24)
	probability := cryptoVolatilityProbability(change, volume, 0)
	summary := fmt.Sprintf("CoinLore ticker for %s/USD: price %.8f, 1h %s%%, 24h %.2f%%, 7d %s%%, volume %.2f. Probability is a volatility/pump watch score.", label, price, ticker.PercentChange1h, change, ticker.PercentChange7d, volume)
	observation := SourceObservation{Kind: "coinlore_crypto", Subject: strings.ToLower(id) + "/usd", Title: "Crypto market-data watch: " + label + "/USD", Summary: summary, URL: "https://www.coinlore.com/coin/" + url.PathEscape(strings.ToLower(label)), SourceName: "CoinLore", DedupKey: "coinlore_crypto:" + normalizeDedupeKey(id+"/usd"), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(nonZeroFloatCount(price, change, volume), 3, 0.74), Probability: &probability, Signals: cryptoSignals("coinlore", change, volume, 0), Provenance: Provenance{Adapter: "coinlore_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coinlore-ticker-v1"}}
	return observation, forecastFromObservation(observation, "live-coinlore-"+shortHash(id, 12), nonEmpty(asset.Horizon, "24h"), 30*time.Minute)
}

// fetchDefiLlamaCrypto collects DefiLlama free current-price samples for configured coin IDs.
func (i *Ingestor) fetchDefiLlamaCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.DefiLlamaCryptoCoins) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.DefiLlamaCryptoCoins {
		id := strings.TrimSpace(asset.ID)
		if id == "" {
			continue
		}
		endpoint := withPath(i.endpoints.DefiLlamaBaseURL, "/prices/current/"+url.PathEscape(id))
		var response defiLlamaPricesResponse
		status, err := i.getJSON(ctx, "defillama_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := defiLlamaForecastFromPrice(asset, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// defiLlamaForecastFromPrice converts one DefiLlama current-price response into a DeFi price-watch forecast.
func defiLlamaForecastFromPrice(asset config.ForecastingCryptoDataAsset, response defiLlamaPricesResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	id := strings.TrimSpace(asset.ID)
	point := response.Coins[id]
	if point.Price == 0 && len(response.Coins) == 1 {
		for key, value := range response.Coins {
			id = key
			point = value
		}
	}
	symbol := strings.ToUpper(nonEmpty(point.Symbol, asset.Symbol))
	label := nonEmpty(asset.Name, nonEmpty(symbol, id))
	confidence := clamp01(nonZeroOr(point.Confidence, 0.68))
	probability := clamp01(0.25 + confidence*0.35)
	publishedAt := unixTimePtr(point.Timestamp)
	summary := fmt.Sprintf("DefiLlama current price for %s: price %.8f USD, upstream confidence %.2f. Probability is a source-review priority score because the endpoint does not expose 24h movement.", label, point.Price, point.Confidence)
	observation := SourceObservation{Kind: "defillama_crypto", Subject: strings.ToLower(id), Title: "DeFi crypto price watch: " + label, Summary: summary, URL: "https://defillama.com", SourceName: "DefiLlama", DedupKey: "defillama_crypto:" + normalizeDedupeKey(id), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 24*time.Hour, confidence), Probability: &probability, Signals: []string{"market", "crypto", "defillama", "defi", "public_source"}, Provenance: Provenance{Adapter: "defillama_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "defillama-price-v1"}}
	return observation, forecastFromObservation(observation, "live-defillama-"+shortHash(id, 12), nonEmpty(asset.Horizon, "24h"), 60*time.Minute)
}

// fetchCryptoCompareCrypto collects optional keyed CryptoCompare full-price records for configured assets.
func (i *Ingestor) fetchCryptoCompareCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CryptoCompareCryptoAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CryptoCompareCryptoAssets {
		base := strings.ToUpper(nonEmpty(asset.Symbol, asset.ID))
		quote := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "USD"))
		if base == "" {
			continue
		}
		selection := i.selectCredential("cryptocompare_crypto", cfg.CryptoCompareAPIKeyEnv)
		if selection == nil {
			failures = append(failures, "CryptoCompare crypto ingestion has no available credential or all configured credentials are locally quota-exhausted")
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.CryptoCompareBaseURL, "/data/pricemultifull"), url.Values{"fsyms": {base}, "tsyms": {quote}, "api_key": {selection.Value}})
		var response cryptoComparePriceFullResponse
		status, err := i.getJSON(ctx, "cryptocompare_crypto", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := cryptoCompareForecastFromPrice(asset, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// cryptoCompareForecastFromPrice converts one CryptoCompare full-price payload into a crypto-market watch.
func cryptoCompareForecastFromPrice(asset config.ForecastingCryptoDataAsset, response cryptoComparePriceFullResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if strings.EqualFold(response.Response, "Error") {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("CryptoCompare returned error: %s", response.Message)
	}
	base := strings.ToUpper(nonEmpty(asset.Symbol, asset.ID))
	quoteSymbol := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "USD"))
	quotes := response.RAW[base]
	quote, ok := quotes[quoteSymbol]
	if !ok {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("CryptoCompare response did not include %s/%s", base, quoteSymbol)
	}
	label := nonEmpty(asset.Name, base)
	probability := cryptoVolatilityProbability(quote.ChangePct24Hour, quote.Volume24HourTo, 0)
	publishedAt := unixTimePtr(quote.LastUpdate)
	summary := fmt.Sprintf("CryptoCompare full price for %s/%s: price %.8f, 24h change %.2f%%, base volume %.4f, quote volume %.2f. Probability is a volatility/pump watch score.", label, quoteSymbol, quote.Price, quote.ChangePct24Hour, quote.Volume24Hour, quote.Volume24HourTo)
	observation := SourceObservation{Kind: "cryptocompare_crypto", Subject: strings.ToLower(base + "/" + quoteSymbol), Title: "Crypto market-data watch: " + label + "/" + quoteSymbol, Summary: summary, URL: "https://www.cryptocompare.com/coins/" + strings.ToLower(url.PathEscape(base)) + "/overview/" + quoteSymbol, SourceName: "CryptoCompare", DedupKey: "cryptocompare_crypto:" + normalizeDedupeKey(base+"/"+quoteSymbol), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 6*time.Hour, 0.82), Probability: &probability, Signals: cryptoSignals("cryptocompare", quote.ChangePct24Hour, quote.Volume24HourTo, 0), Provenance: Provenance{Adapter: "cryptocompare_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "cryptocompare-pricemultifull-v1"}}
	return observation, forecastFromObservation(observation, "live-cryptocompare-"+shortHash(base+quoteSymbol, 12), nonEmpty(asset.Horizon, "24h"), 30*time.Minute), nil
}

// cryptoVolatilityProbability maps price change, quote volume, and trade count into a bounded watch score.
func cryptoVolatilityProbability(changePercent float64, quoteVolume float64, tradeCount int) float64 {
	changeScore := clamp01(absFloat(changePercent) / 12.0)
	volumeScore := clamp01(log10Positive(quoteVolume) / 10.0)
	tradeScore := clamp01(log10Positive(float64(tradeCount)) / 7.0)
	return clamp01(0.15 + changeScore*0.55 + volumeScore*0.20 + tradeScore*0.10)
}

// cryptoSignals returns provider and market-state tokens used by WebUI filtering and clustering.
func cryptoSignals(provider string, changePercent float64, quoteVolume float64, tradeCount int) []string {
	signals := []string{"market", "crypto", normalizeToken(provider, 32), "public_source"}
	if changePercent >= 0 {
		signals = append(signals, "trend_up")
	} else {
		signals = append(signals, "trend_down")
	}
	magnitude := absFloat(changePercent)
	if magnitude >= 5 {
		signals = append(signals, "volatility")
	}
	if magnitude >= 10 {
		signals = append(signals, "pump_or_dump_watch")
	}
	if quoteVolume > 0 && log10Positive(quoteVolume) >= 7 {
		signals = append(signals, "high_volume")
	}
	if tradeCount > 0 && log10Positive(float64(tradeCount)) >= 5 {
		signals = append(signals, "high_trade_count")
	}
	return signals
}

// percentChange returns the percentage change from previous to current while avoiding division by zero.
func percentChange(previous float64, current float64) float64 {
	if previous == 0 {
		return 0
	}
	return (current - previous) / previous * 100
}

// firstFloat returns the first parseable float64 in values.
func firstFloat(values []string) float64 {
	for _, value := range values {
		if parsed := parseFloatLoose(value); parsed != 0 {
			return parsed
		}
	}
	return 0
}

// secondFloat returns the second parseable float64 in values or falls back to the first value.
func secondFloat(values []string) float64 {
	if len(values) > 1 {
		return parseFloatLoose(values[1])
	}
	return firstFloat(values)
}

// secondInt returns the second integer in values or falls back to the first value.
func secondInt(values []int) int {
	if len(values) > 1 {
		return values[1]
	}
	if len(values) == 1 {
		return values[0]
	}
	return 0
}

// nonZeroFloatCount counts how many values are materially non-zero.
func nonZeroFloatCount(values ...float64) int {
	count := 0
	for _, value := range values {
		if value != 0 {
			count++
		}
	}
	return count
}

// nonZeroIntCount counts how many integer values are non-zero.
func nonZeroIntCount(values ...int) int {
	count := 0
	for _, value := range values {
		if value != 0 {
			count++
		}
	}
	return count
}

// nonZeroOr returns value when non-zero and fallback otherwise.
func nonZeroOr(value float64, fallback float64) float64 {
	if value != 0 {
		return value
	}
	return fallback
}

// log10Positive computes a small integer-free decimal magnitude proxy without importing math for one bounded heuristic.
func log10Positive(value float64) float64 {
	if value <= 0 {
		return 0
	}
	var result float64
	for value >= 10 {
		value /= 10
		result++
		if result >= 20 {
			break
		}
	}
	return result
}

// millisTimePtr converts positive Unix milliseconds to a UTC time pointer.
func millisTimePtr(value int64) *time.Time {
	if value <= 0 {
		return nil
	}
	parsed := time.UnixMilli(value).UTC()
	return &parsed
}
