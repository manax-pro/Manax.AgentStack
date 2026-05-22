package forecasting

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// finnhubQuoteResponse contains the subset of Finnhub quote JSON required by the market adapter.
type finnhubQuoteResponse struct {
	// CurrentPrice is the current quote price.
	CurrentPrice float64 `json:"c"`
	// Change is the absolute quote change.
	Change float64 `json:"d"`
	// PercentChange is the percent quote change.
	PercentChange float64 `json:"dp"`
	// Timestamp is the upstream Unix timestamp for the quote sample.
	Timestamp int64 `json:"t"`
}

// frankfurterLatestResponse contains the subset of Frankfurter latest FX JSON used by the currency adapter.
type frankfurterLatestResponse struct {
	// Amount is the base amount represented by the returned rates.
	Amount float64 `json:"amount"`
	// Base is the normalized base currency returned by the provider.
	Base string `json:"base"`
	// Date is the provider date for the returned exchange-rate sample.
	Date string `json:"date"`
	// Rates maps quote currency codes to exchange rates.
	Rates map[string]float64 `json:"rates"`
}

// coinCapAssetResponse contains the CoinCap asset endpoint wrapper.
type coinCapAssetResponse struct {
	// Data contains the requested asset market snapshot.
	Data coinCapAsset `json:"data"`
}

// coinCapAsset contains one CoinCap asset market snapshot.
type coinCapAsset struct {
	// ID is the provider asset identifier.
	ID string `json:"id"`
	// Symbol is the provider display symbol.
	Symbol string `json:"symbol"`
	// Name is the provider display name.
	Name string `json:"name"`
	// PriceUSD is the current USD price encoded as a string.
	PriceUSD string `json:"priceUsd"`
	// ChangePercent24Hr is the 24-hour percentage change encoded as a string.
	ChangePercent24Hr string `json:"changePercent24Hr"`
}

// fetchFinnhubMarkets collects optional keyed Finnhub quote records for configured market symbols.
func (i *Ingestor) fetchFinnhubMarkets(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.FinnhubMarketSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.FinnhubMarketSymbols {
		selection := i.selectCredential("finnhub_market", cfg.FinnhubAPIKeyEnv)
		if selection == nil {
			failures = append(failures, "Finnhub market ingestion has no available credential or all configured credentials are locally quota-exhausted")
			continue
		}
		ticker := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if ticker == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.FinnhubBaseURL, "/api/v1/quote"), url.Values{"symbol": {ticker}, "token": {selection.Value}})
		var response finnhubQuoteResponse
		status, err := i.getJSON(ctx, "finnhub_market", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := finnhubForecastFromQuote(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// finnhubForecastFromQuote converts one Finnhub quote payload into a market-volatility watch forecast.
func finnhubForecastFromQuote(symbol config.ForecastingMarketSymbol, response finnhubQuoteResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	ticker := strings.ToUpper(symbol.Symbol)
	label := nonEmpty(symbol.Name, ticker)
	probability := clamp01(absFloat(response.PercentChange) / 8.0)
	signals := []string{"market", "finnhub", "keyed_source"}
	if response.PercentChange >= 0 {
		signals = append(signals, "trend_up")
	} else {
		signals = append(signals, "trend_down")
	}
	if absFloat(response.PercentChange) >= 2 {
		signals = append(signals, "market_volatility")
	}
	var publishedAt *time.Time
	if response.Timestamp > 0 {
		publishedAt = unixTimePtr(response.Timestamp)
	}
	summary := fmt.Sprintf("Finnhub quote for %s: price %.6f, change %.6f, percent change %.2f%%. Probability maps absolute latest quote change to a short-horizon volatility watch score.", label, response.CurrentPrice, response.Change, response.PercentChange)
	payloadFields := 0
	if response.CurrentPrice != 0 {
		payloadFields++
	}
	if response.Timestamp > 0 {
		payloadFields++
	}
	if response.Change != 0 || response.PercentChange != 0 {
		payloadFields++
	}
	observation := SourceObservation{Kind: "finnhub_market", Subject: ticker, Title: "Market quote watch: " + label, Summary: summary, URL: "https://finnhub.io/docs/api/quote", SourceName: "Finnhub", DedupKey: "finnhub_market:" + normalizeDedupeKey(ticker), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(payloadFields, 3, 0.78), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: "finnhub_market", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "finnhub-quote-v1"}}
	return observation, forecastFromObservation(observation, "live-finnhub-"+shortHash(ticker, 12), nonEmpty(symbol.Horizon, "24h"), 30*time.Minute)
}

// fetchFrankfurterFX collects keyless Frankfurter latest-rate records for configured fiat currency pairs.
func (i *Ingestor) fetchFrankfurterFX(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CurrencyPairs) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, pair := range cfg.CurrencyPairs {
		base := strings.ToUpper(strings.TrimSpace(pair.Base))
		quote := strings.ToUpper(strings.TrimSpace(pair.Quote))
		if base == "" || quote == "" || base == quote {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.FrankfurterBaseURL, "/latest"), url.Values{"from": {base}, "to": {quote}})
		var response frankfurterLatestResponse
		status, err := i.getJSON(ctx, "frankfurter_fx", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := frankfurterForecastFromRate(pair, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// frankfurterForecastFromRate converts one Frankfurter latest-rate payload into an FX-watch forecast.
func frankfurterForecastFromRate(pair config.ForecastingCurrencyPair, response frankfurterLatestResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	base := strings.ToUpper(nonEmpty(pair.Base, response.Base))
	quote := strings.ToUpper(pair.Quote)
	rate := response.Rates[quote]
	if rate == 0 && len(response.Rates) == 1 {
		for currency, value := range response.Rates {
			quote = strings.ToUpper(currency)
			rate = value
		}
	}
	label := nonEmpty(pair.Name, base+"/"+quote)
	probability := clamp01(absFloat(rate-1.0) / 0.25)
	publishedAt := parseFlexibleTime(response.Date)
	summary := fmt.Sprintf("Frankfurter latest exchange rate for %s: %.6f. Probability is a watch-priority score derived from distance to parity and is not a directional forecast.", label, rate)
	observation := SourceObservation{Kind: "frankfurter_fx", Subject: base + "/" + quote, Title: "FX rate watch: " + label, Summary: summary, URL: "https://www.frankfurter.app/docs/", SourceName: "Frankfurter", DedupKey: "frankfurter_fx:" + normalizeDedupeKey(base+"/"+quote), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 48*time.Hour, 0.78), Probability: &probability, Signals: []string{"market", "fx", "frankfurter", "public_source"}, Provenance: Provenance{Adapter: "frankfurter_fx", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "frankfurter-fx-v1"}}
	return observation, forecastFromObservation(observation, "live-frankfurter-"+shortHash(base+quote, 12), nonEmpty(pair.Horizon, "24h"), 6*time.Hour)
}

// fetchCoinCapCrypto collects keyless CoinCap asset records as a crypto-market fallback source.
func (i *Ingestor) fetchCoinCapCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinCapCryptoAssets) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, asset := range cfg.CoinCapCryptoAssets {
		id := strings.ToLower(strings.TrimSpace(asset.ID))
		if id == "" {
			continue
		}
		endpoint := withPath(i.endpoints.CoinCapBaseURL, "/v2/assets/"+url.PathEscape(id))
		var response coinCapAssetResponse
		status, err := i.getJSON(ctx, "coincap_crypto", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := coinCapForecastFromAsset(asset, response.Data, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinCapForecastFromAsset converts one CoinCap asset payload into a crypto volatility forecast.
func coinCapForecastFromAsset(asset config.ForecastingCryptoAsset, point coinCapAsset, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	id := nonEmpty(point.ID, asset.ID)
	symbol := strings.ToUpper(nonEmpty(point.Symbol, asset.Symbol))
	label := nonEmpty(point.Name, nonEmpty(symbol, id))
	price := parseFloatLoose(point.PriceUSD)
	change := parsePercentLoose(point.ChangePercent24Hr)
	probability := clamp01(absFloat(change) / 15.0)
	signals := []string{"market", "crypto", "coincap", "public_source"}
	if change >= 0 {
		signals = append(signals, "trend_up")
	} else {
		signals = append(signals, "trend_down")
	}
	if absFloat(change) >= 5 {
		signals = append(signals, "volatility")
	}
	summary := fmt.Sprintf("CoinCap asset sample for %s/USD: price %.6f USD, 24h change %.2f%%. Probability estimates short-term volatility rather than direction.", label, price, change)
	observation := SourceObservation{Kind: "coincap_crypto", Subject: strings.ToLower(id) + "/usd", Title: "Crypto volatility watch: " + label + "/USD", Summary: summary, URL: "https://coincap.io/assets/" + url.PathEscape(id), SourceName: "CoinCap", DedupKey: "coincap_crypto:" + normalizeDedupeKey(id+"/usd"), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(len(point.ID)+len(point.PriceUSD)+len(point.ChangePercent24Hr), 16, 0.72), Probability: &probability, Signals: signals, Provenance: Provenance{Adapter: "coincap_crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coincap-asset-v1"}}
	return observation, forecastFromObservation(observation, "live-coincap-"+shortHash(id, 12), "24h", 30*time.Minute)
}

// requireCredentialError formats a deterministic missing-credential error for optional keyed providers.
func requireCredentialError(provider string) error {
	return errors.New(provider + " has no available credential or all configured credentials are locally quota-exhausted")
}
