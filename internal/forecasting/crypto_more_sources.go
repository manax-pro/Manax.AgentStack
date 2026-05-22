package forecasting

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// okxTickerResponse contains the OKX market ticker response wrapper.
type okxTickerResponse struct {
	// Code is the OKX response code; non-zero values indicate provider-side failure.
	Code string `json:"code"`
	// Message contains a provider error or informational message.
	Message string `json:"msg"`
	// Data contains one or more instrument ticker rows.
	Data []okxTicker `json:"data"`
}

// okxTicker contains one OKX instrument ticker row.
type okxTicker struct {
	// InstrumentID is the OKX instrument identifier, for example BTC-USDT.
	InstrumentID string `json:"instId"`
	// Last is the latest traded price encoded as text.
	Last string `json:"last"`
	// Open24h is the 24-hour opening price encoded as text.
	Open24h string `json:"open24h"`
	// VolumeCurrency24h is the 24-hour quote-currency volume encoded as text.
	VolumeCurrency24h string `json:"volCcy24h"`
	// Volume24h is the 24-hour base-asset volume encoded as text.
	Volume24h string `json:"vol24h"`
	// Timestamp is the upstream Unix timestamp in milliseconds encoded as text.
	Timestamp string `json:"ts"`
}

// kuCoinStatsResponse contains the KuCoin 24-hour statistics response wrapper.
type kuCoinStatsResponse struct {
	// Code is the KuCoin response code; 200000 means success.
	Code string `json:"code"`
	// Data contains one symbol statistics row.
	Data kuCoinStats `json:"data"`
}

// kuCoinStats contains one KuCoin 24-hour market statistics row.
type kuCoinStats struct {
	// Symbol is the KuCoin symbol, for example BTC-USDT.
	Symbol string `json:"symbol"`
	// Last is the latest traded price encoded as text.
	Last string `json:"last"`
	// ChangeRate is the 24-hour fractional change encoded as text.
	ChangeRate string `json:"changeRate"`
	// Volume is the 24-hour base-asset volume encoded as text.
	Volume string `json:"vol"`
	// VolumeValue is the 24-hour quote-asset volume encoded as text.
	VolumeValue string `json:"volValue"`
	// Time is the upstream Unix timestamp in milliseconds.
	Time int64 `json:"time"`
}

// bybitTickerResponse contains the Bybit V5 ticker response wrapper.
type bybitTickerResponse struct {
	// ReturnCode is zero when the Bybit request succeeded.
	ReturnCode int `json:"retCode"`
	// ReturnMessage contains a provider error or informational message.
	ReturnMessage string `json:"retMsg"`
	// Result contains the ticker list returned by the provider.
	Result bybitTickerResult `json:"result"`
}

// bybitTickerResult contains Bybit ticker rows.
type bybitTickerResult struct {
	// Category is the requested product category such as spot.
	Category string `json:"category"`
	// List contains one or more symbol ticker rows.
	List []bybitTicker `json:"list"`
}

// bybitTicker contains one Bybit symbol ticker row.
type bybitTicker struct {
	// Symbol is the Bybit symbol, for example BTCUSDT.
	Symbol string `json:"symbol"`
	// LastPrice is the latest price encoded as text.
	LastPrice string `json:"lastPrice"`
	// PreviousPrice24h is the 24-hour previous price encoded as text when available.
	PreviousPrice24h string `json:"prevPrice24h"`
	// Price24hPercent is the 24-hour fractional change encoded as text.
	Price24hPercent string `json:"price24hPcnt"`
	// Volume24h is the 24-hour base volume encoded as text.
	Volume24h string `json:"volume24h"`
	// Turnover24h is the 24-hour quote volume encoded as text.
	Turnover24h string `json:"turnover24h"`
}

// bitfinexTickerResponse contains the compact Bitfinex V2 ticker array.
type bitfinexTickerResponse []float64

// bitstampTickerResponse contains the Bitstamp ticker response fields used by the adapter.
type bitstampTickerResponse struct {
	// Last is the latest traded price encoded as text.
	Last string `json:"last"`
	// Open is the 24-hour opening price encoded as text.
	Open string `json:"open"`
	// Volume is the 24-hour base volume encoded as text.
	Volume string `json:"volume"`
	// PercentChange24 is the 24-hour percentage change encoded as text.
	PercentChange24 string `json:"percent_change_24"`
	// Timestamp is the upstream Unix timestamp encoded as text.
	Timestamp string `json:"timestamp"`
}

// gateIOTickerResponse contains Gate.io spot ticker rows.
type gateIOTickerResponse []gateIOTicker

// gateIOTicker contains one Gate.io spot ticker row.
type gateIOTicker struct {
	// CurrencyPair is the Gate.io pair identifier, for example BTC_USDT.
	CurrencyPair string `json:"currency_pair"`
	// Last is the latest traded price encoded as text.
	Last string `json:"last"`
	// ChangePercentage is the 24-hour percentage change encoded as text.
	ChangePercentage string `json:"change_percentage"`
	// BaseVolume is the 24-hour base-asset volume encoded as text.
	BaseVolume string `json:"base_volume"`
	// QuoteVolume is the 24-hour quote-asset volume encoded as text.
	QuoteVolume string `json:"quote_volume"`
	// High24h is the 24-hour high price encoded as text.
	High24h string `json:"high_24h"`
	// Low24h is the 24-hour low price encoded as text.
	Low24h string `json:"low_24h"`
}

// mexcTicker24hResponse contains the MEXC 24-hour ticker fields used by the adapter.
type mexcTicker24hResponse struct {
	// Symbol is the MEXC spot pair identifier.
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
}

// coinMarketCapQuotesResponse contains the CoinMarketCap latest-quotes response wrapper.
type coinMarketCapQuotesResponse struct {
	// Status contains provider status and error details.
	Status coinMarketCapStatus `json:"status"`
	// Data contains quote records keyed by symbol or provider asset ID.
	Data map[string]coinMarketCapAsset `json:"data"`
}

// coinMarketCapStatus contains provider status metadata.
type coinMarketCapStatus struct {
	// Timestamp is the upstream response timestamp.
	Timestamp string `json:"timestamp"`
	// ErrorCode is non-zero when the provider rejected or failed the request.
	ErrorCode int `json:"error_code"`
	// ErrorMessage contains provider failure details when ErrorCode is non-zero.
	ErrorMessage string `json:"error_message"`
}

// coinMarketCapAsset contains one CoinMarketCap asset quote record.
type coinMarketCapAsset struct {
	// ID is the provider numeric asset identifier.
	ID int `json:"id"`
	// Name is the human-readable asset name.
	Name string `json:"name"`
	// Symbol is the compact asset symbol.
	Symbol string `json:"symbol"`
	// LastUpdated is the provider update timestamp.
	LastUpdated string `json:"last_updated"`
	// Quote contains market metrics keyed by quote currency.
	Quote map[string]coinMarketCapQuote `json:"quote"`
}

// coinMarketCapQuote contains one quoted CoinMarketCap market snapshot.
type coinMarketCapQuote struct {
	// Price is the current quote price.
	Price float64 `json:"price"`
	// Volume24h is the 24-hour traded volume.
	Volume24h float64 `json:"volume_24h"`
	// PercentChange1h is the 1-hour percentage change.
	PercentChange1h float64 `json:"percent_change_1h"`
	// PercentChange24h is the 24-hour percentage change.
	PercentChange24h float64 `json:"percent_change_24h"`
	// PercentChange7d is the 7-day percentage change.
	PercentChange7d float64 `json:"percent_change_7d"`
	// MarketCap is the quoted market capitalization.
	MarketCap float64 `json:"market_cap"`
	// LastUpdated is the provider update timestamp for this quote.
	LastUpdated string `json:"last_updated"`
}

// fetchOKXCrypto collects OKX public ticker samples for configured spot instruments.
func (i *Ingestor) fetchOKXCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.OKXCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.OKXCryptoSymbols {
		instrument := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if instrument == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.OKXBaseURL, "/api/v5/market/ticker"), url.Values{"instId": {instrument}})
		var response okxTickerResponse
		status, err := i.getJSON(ctx, "okx_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := okxForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// okxForecastFromTicker converts one OKX ticker response into a crypto-market watch.
func okxForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response okxTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if response.Code != "" && response.Code != "0" {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("OKX ticker returned code %s: %s", response.Code, response.Message)
	}
	if len(response.Data) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("OKX ticker returned no rows for %s", symbol.Symbol)
	}
	ticker := response.Data[0]
	pair := strings.ToUpper(nonEmpty(ticker.InstrumentID, symbol.Symbol))
	price := parseFloatLoose(ticker.Last)
	open := parseFloatLoose(ticker.Open24h)
	change := percentChange(open, price)
	quoteVolume := parseFloatLoose(ticker.VolumeCurrency24h)
	publishedAt := millisStringTimePtr(ticker.Timestamp)
	observation, forecast := cryptoMarketObservation("okx_crypto", "OKX", "okx", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, publishedAt, nonEmpty(symbol.Horizon, "24h"), "okx-ticker-v1")
	return observation, forecast, nil
}

// fetchKuCoinCrypto collects KuCoin public 24-hour statistics for configured spot symbols.
func (i *Ingestor) fetchKuCoinCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.KuCoinCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.KuCoinCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.KuCoinBaseURL, "/api/v1/market/stats"), url.Values{"symbol": {pair}})
		var response kuCoinStatsResponse
		status, err := i.getJSON(ctx, "kucoin_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := kuCoinForecastFromStats(symbol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// kuCoinForecastFromStats converts one KuCoin stats payload into a crypto-market watch.
func kuCoinForecastFromStats(symbol config.ForecastingCryptoExchangeSymbol, response kuCoinStatsResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if response.Code != "" && response.Code != "200000" {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("KuCoin stats returned code %s", response.Code)
	}
	pair := strings.ToUpper(nonEmpty(response.Data.Symbol, symbol.Symbol))
	price := parseFloatLoose(response.Data.Last)
	change := parseFractionalPercent(response.Data.ChangeRate)
	quoteVolume := parseFloatLoose(response.Data.VolumeValue)
	if quoteVolume == 0 {
		quoteVolume = parseFloatLoose(response.Data.Volume) * price
	}
	publishedAt := millisTimePtr(response.Data.Time)
	observation, forecast := cryptoMarketObservation("kucoin_crypto", "KuCoin", "kucoin", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, publishedAt, nonEmpty(symbol.Horizon, "24h"), "kucoin-stats-v1")
	return observation, forecast, nil
}

// fetchBybitCrypto collects Bybit V5 ticker samples for configured spot symbols.
func (i *Ingestor) fetchBybitCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BybitCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BybitCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.BybitBaseURL, "/v5/market/tickers"), url.Values{"category": {"spot"}, "symbol": {pair}})
		var response bybitTickerResponse
		status, err := i.getJSON(ctx, "bybit_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := bybitForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// bybitForecastFromTicker converts one Bybit ticker payload into a crypto-market watch.
func bybitForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response bybitTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if response.ReturnCode != 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Bybit ticker returned code %d: %s", response.ReturnCode, response.ReturnMessage)
	}
	if len(response.Result.List) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Bybit ticker returned no rows for %s", symbol.Symbol)
	}
	ticker := response.Result.List[0]
	pair := strings.ToUpper(nonEmpty(ticker.Symbol, symbol.Symbol))
	price := parseFloatLoose(ticker.LastPrice)
	change := parseFractionalPercent(ticker.Price24hPercent)
	if change == 0 {
		change = percentChange(parseFloatLoose(ticker.PreviousPrice24h), price)
	}
	quoteVolume := parseFloatLoose(ticker.Turnover24h)
	if quoteVolume == 0 {
		quoteVolume = parseFloatLoose(ticker.Volume24h) * price
	}
	observation, forecast := cryptoMarketObservation("bybit_crypto", "Bybit", "bybit", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, nil, nonEmpty(symbol.Horizon, "24h"), "bybit-tickers-v1")
	return observation, forecast, nil
}

// fetchBitfinexCrypto collects Bitfinex public ticker arrays for configured symbols.
func (i *Ingestor) fetchBitfinexCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BitfinexCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BitfinexCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := withPath(i.endpoints.BitfinexBaseURL, "/v2/ticker/"+url.PathEscape(pair))
		var response bitfinexTickerResponse
		status, err := i.getJSON(ctx, "bitfinex_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := bitfinexForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// bitfinexForecastFromTicker converts one Bitfinex compact ticker array into a crypto-market watch.
func bitfinexForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response bitfinexTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if len(response) < 10 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Bitfinex ticker returned %d fields for %s", len(response), symbol.Symbol)
	}
	pair := strings.ToUpper(symbol.Symbol)
	price := response[6]
	change := response[5] * 100
	quoteVolume := response[7] * price
	observation, forecast := cryptoMarketObservation("bitfinex_crypto", "Bitfinex", "bitfinex", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, nil, nonEmpty(symbol.Horizon, "24h"), "bitfinex-ticker-v1")
	return observation, forecast, nil
}

// fetchBitstampCrypto collects Bitstamp public ticker samples for configured symbols.
func (i *Ingestor) fetchBitstampCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BitstampCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.BitstampCryptoSymbols {
		pair := strings.ToLower(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := withPath(i.endpoints.BitstampBaseURL, "/api/v2/ticker/"+url.PathEscape(pair)+"/")
		var response bitstampTickerResponse
		status, err := i.getJSON(ctx, "bitstamp_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := bitstampForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// bitstampForecastFromTicker converts one Bitstamp ticker payload into a crypto-market watch.
func bitstampForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response bitstampTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(symbol.Symbol)
	price := parseFloatLoose(response.Last)
	change := parsePercentLoose(response.PercentChange24)
	if change == 0 {
		change = percentChange(parseFloatLoose(response.Open), price)
	}
	quoteVolume := parseFloatLoose(response.Volume) * price
	publishedAt := unixStringTimePtr(response.Timestamp)
	return cryptoMarketObservation("bitstamp_crypto", "Bitstamp", "bitstamp", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, publishedAt, nonEmpty(symbol.Horizon, "24h"), "bitstamp-ticker-v1")
}

// fetchGateIOCrypto collects Gate.io public spot ticker samples for configured currency pairs.
func (i *Ingestor) fetchGateIOCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.GateIOCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.GateIOCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.GateIOBaseURL, "/api/v4/spot/tickers"), url.Values{"currency_pair": {pair}})
		var response gateIOTickerResponse
		status, err := i.getJSON(ctx, "gateio_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := gateIOForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// gateIOForecastFromTicker converts one Gate.io ticker response into a crypto-market watch.
func gateIOForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response gateIOTickerResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if len(response) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Gate.io ticker returned no rows for %s", symbol.Symbol)
	}
	ticker := response[0]
	pair := strings.ToUpper(nonEmpty(ticker.CurrencyPair, symbol.Symbol))
	price := parseFloatLoose(ticker.Last)
	change := parsePercentLoose(ticker.ChangePercentage)
	quoteVolume := parseFloatLoose(ticker.QuoteVolume)
	if quoteVolume == 0 {
		quoteVolume = parseFloatLoose(ticker.BaseVolume) * price
	}
	observation, forecast := cryptoMarketObservation("gateio_crypto", "Gate.io", "gateio", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, 0, endpoint, status, now, nil, nonEmpty(symbol.Horizon, "24h"), "gateio-ticker-v1")
	return observation, forecast, nil
}

// fetchMEXCCrypto collects MEXC public 24-hour ticker samples for configured spot pairs.
func (i *Ingestor) fetchMEXCCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.MEXCCryptoSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.MEXCCryptoSymbols {
		pair := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if pair == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.MEXCBaseURL, "/api/v3/ticker/24hr"), url.Values{"symbol": {pair}})
		var response mexcTicker24hResponse
		status, err := i.getJSON(ctx, "mexc_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := mexcForecastFromTicker(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// mexcForecastFromTicker converts one MEXC 24-hour ticker payload into a crypto-market watch.
func mexcForecastFromTicker(symbol config.ForecastingCryptoExchangeSymbol, response mexcTicker24hResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	pair := strings.ToUpper(nonEmpty(response.Symbol, symbol.Symbol))
	price := parseFloatLoose(response.LastPrice)
	change := parsePercentLoose(response.PriceChangePercent)
	quoteVolume := parseFloatLoose(response.QuoteVolume)
	if quoteVolume == 0 {
		quoteVolume = parseFloatLoose(response.Volume) * price
	}
	return cryptoMarketObservation("mexc_crypto", "MEXC", "mexc", pair, nonEmpty(symbol.Name, pair), price, change, quoteVolume, response.Count, endpoint, status, now, nil, nonEmpty(symbol.Horizon, "24h"), "mexc-24hr-v1")
}

// fetchCoinMarketCapCrypto collects optional keyed CoinMarketCap latest quote records for configured assets.
func (i *Ingestor) fetchCoinMarketCapCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinMarketCapCryptoAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CoinMarketCapCryptoAssets {
		base := strings.ToUpper(nonEmpty(asset.Symbol, asset.ID))
		quote := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "USD"))
		if base == "" {
			continue
		}
		selection := i.selectCredential("coinmarketcap_crypto", cfg.CoinMarketCapAPIKeyEnv)
		if selection == nil {
			failures = append(failures, "CoinMarketCap crypto ingestion has no available credential or all configured credentials are locally quota-exhausted")
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.CoinMarketCapBaseURL, "/v2/cryptocurrency/quotes/latest"), url.Values{"symbol": {base}, "convert": {quote}})
		var response coinMarketCapQuotesResponse
		status, err := i.getJSONWithRequest(ctx, "coinmarketcap_crypto", endpoint, &response, func(req *http.Request) {
			req.Header.Set("X-CMC_PRO_API_KEY", selection.Value)
		})
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := coinMarketCapForecastFromQuote(asset, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinMarketCapForecastFromQuote converts one CoinMarketCap latest quote payload into a crypto-market watch.
func coinMarketCapForecastFromQuote(asset config.ForecastingCryptoDataAsset, response coinMarketCapQuotesResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if response.Status.ErrorCode != 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("CoinMarketCap returned error %d: %s", response.Status.ErrorCode, response.Status.ErrorMessage)
	}
	base := strings.ToUpper(nonEmpty(asset.Symbol, asset.ID))
	quoteSymbol := strings.ToUpper(nonEmpty(asset.QuoteCurrency, "USD"))
	var item coinMarketCapAsset
	if value, ok := response.Data[base]; ok {
		item = value
	} else if len(response.Data) == 1 {
		for _, value := range response.Data {
			item = value
		}
	} else {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("CoinMarketCap response did not include %s", base)
	}
	quote, ok := item.Quote[quoteSymbol]
	if !ok && len(item.Quote) == 1 {
		for currency, value := range item.Quote {
			quoteSymbol = strings.ToUpper(currency)
			quote = value
			ok = true
		}
	}
	if !ok {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("CoinMarketCap response did not include quote %s for %s", quoteSymbol, base)
	}
	label := nonEmpty(asset.Name, nonEmpty(item.Name, base))
	publishedAt := parseFlexibleTime(nonEmpty(quote.LastUpdated, item.LastUpdated))
	probability := cryptoVolatilityProbability(quote.PercentChange24h, quote.Volume24h, 0)
	summary := fmt.Sprintf("CoinMarketCap latest quote for %s/%s: price %.8f, 1h %.2f%%, 24h %.2f%%, 7d %.2f%%, volume %.2f, market cap %.2f. Probability is a volatility/pump watch score, not a deterministic price forecast.", label, quoteSymbol, quote.Price, quote.PercentChange1h, quote.PercentChange24h, quote.PercentChange7d, quote.Volume24h, quote.MarketCap)
	observation := SourceObservation{Kind: "coinmarketcap_crypto", Subject: strings.ToLower(base + "/" + quoteSymbol), Title: "Crypto market-data watch: " + label + "/" + quoteSymbol, Summary: summary, URL: "https://coinmarketcap.com/currencies/" + strings.ToLower(url.PathEscape(label)), SourceName: "CoinMarketCap", DedupKey: "coinmarketcap_crypto:" + normalizeDedupeKey(base+"/"+quoteSymbol), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 6*time.Hour, 0.84), Probability: &probability, Signals: cryptoSignals("coinmarketcap", quote.PercentChange24h, quote.Volume24h, 0), Provenance: Provenance{Adapter: "coinmarketcap_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coinmarketcap-quotes-v1"}}
	return observation, forecastFromObservation(observation, "live-coinmarketcap-"+shortHash(base+quoteSymbol, 12), nonEmpty(asset.Horizon, "24h"), 30*time.Minute), nil
}

// cryptoMarketObservation builds a normalized observation and forecast for one exchange ticker source.
func cryptoMarketObservation(kind string, sourceName string, signalProvider string, pair string, label string, price float64, changePercent float64, quoteVolume float64, tradeCount int, endpoint string, status int, now time.Time, publishedAt *time.Time, horizon string, normalizerVersion string) (SourceObservation, assistant.ForecastItem) {
	probability := cryptoVolatilityProbability(changePercent, quoteVolume, tradeCount)
	summary := fmt.Sprintf("%s ticker for %s: last price %.8f, 24h change %.2f%%, quote volume %.2f, trades %d. Probability is a volatility/pump watch score and must be calibrated against historical outcomes before being read as a statistical probability.", sourceName, label, price, changePercent, quoteVolume, tradeCount)
	observation := SourceObservation{Kind: kind, Subject: pair, Title: "Crypto exchange volatility watch: " + label, Summary: summary, URL: cryptoProviderURL(sourceName, pair), SourceName: sourceName, DedupKey: kind + ":" + normalizeDedupeKey(pair), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(nonZeroFloatCount(price, changePercent, quoteVolume)+nonZeroIntCount(tradeCount), 4, 0.80), Probability: &probability, Signals: cryptoSignals(signalProvider, changePercent, quoteVolume, tradeCount), Provenance: Provenance{Adapter: kind, Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: normalizerVersion}}
	return observation, forecastFromObservation(observation, "live-"+kind+"-"+shortHash(pair, 12), horizon, 20*time.Minute)
}

// cryptoProviderURL returns a stable public reference URL for an exchange pair when the provider has an obvious browser route.
func cryptoProviderURL(sourceName string, pair string) string {
	switch strings.ToLower(sourceName) {
	case "okx":
		return "https://www.okx.com/trade-spot/" + strings.ToLower(url.PathEscape(pair))
	case "kucoin":
		return "https://www.kucoin.com/trade/" + strings.ToUpper(url.PathEscape(pair))
	case "bybit":
		return "https://www.bybit.com/en/trade/spot/" + strings.ToUpper(url.PathEscape(pair))
	case "bitfinex":
		return "https://trading.bitfinex.com/t/" + strings.ToUpper(url.PathEscape(strings.TrimPrefix(pair, "t")))
	case "bitstamp":
		return "https://www.bitstamp.net/markets/" + strings.ToLower(url.PathEscape(pair))
	case "gate.io":
		return "https://www.gate.com/trade/" + strings.ToUpper(url.PathEscape(pair))
	case "mexc":
		return "https://www.mexc.com/exchange/" + strings.ToUpper(url.PathEscape(pair))
	default:
		return ""
	}
}

// parseFractionalPercent parses provider values where 0.05 represents 5 percent while preserving explicit percent strings.
func parseFractionalPercent(value string) float64 {
	trimmed := strings.TrimSpace(value)
	parsed := parsePercentLoose(trimmed)
	if strings.Contains(trimmed, "%") {
		return parsed
	}
	if parsed <= 1 && parsed >= -1 {
		return parsed * 100
	}
	return parsed
}

// millisStringTimePtr converts a textual Unix-millisecond timestamp to a UTC time pointer.
func millisStringTimePtr(value string) *time.Time {
	return millisTimePtr(int64(parseFloatLoose(value)))
}

// unixStringTimePtr converts a textual Unix-second timestamp to a UTC time pointer.
func unixStringTimePtr(value string) *time.Time {
	return unixTimePtr(int64(parseFloatLoose(value)))
}
