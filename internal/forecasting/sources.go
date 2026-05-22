package forecasting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// openMeteoForecastResponse contains the subset of Open-Meteo forecast JSON used by the weather adapter.
type openMeteoForecastResponse struct {
	// Hourly contains hourly arrays with equal-length or partially available weather variables.
	Hourly struct {
		// Time contains ISO-like UTC timestamps for each hourly forecast row.
		Time []string `json:"time"`
		// Temperature2M contains air temperature values in degrees Celsius.
		Temperature2M []float64 `json:"temperature_2m"`
		// PrecipitationProbability contains precipitation probabilities in percent.
		PrecipitationProbability []float64 `json:"precipitation_probability"`
		// WindSpeed10M contains wind speed values in kilometers per hour.
		WindSpeed10M []float64 `json:"wind_speed_10m"`
	} `json:"hourly"`
}

// coinGeckoPricePoint contains the subset of CoinGecko simple-price data used by the crypto adapter.
type coinGeckoPricePoint struct {
	// USD is the quoted USD price for the asset when vsCurrency is usd.
	USD float64 `json:"usd"`
	// USD24hChange is the 24-hour percent change returned by CoinGecko when requested.
	USD24hChange float64 `json:"usd_24h_change"`
	// LastUpdatedAt is the upstream Unix timestamp for the price sample.
	LastUpdatedAt int64 `json:"last_updated_at"`
}

// githubLatestReleaseResponse contains the latest public GitHub release metadata used by the release adapter.
type githubLatestReleaseResponse struct {
	// TagName is the release tag returned by GitHub.
	TagName string `json:"tag_name"`
	// Name is the human-readable release name.
	Name string `json:"name"`
	// HTMLURL is the browser URL of the release page.
	HTMLURL string `json:"html_url"`
	// PublishedAt is the UTC timestamp at which the release was published.
	PublishedAt time.Time `json:"published_at"`
	// Prerelease reports whether the release is marked as a prerelease.
	Prerelease bool `json:"prerelease"`
}

// gdeltArticleListResponse contains the article list returned by the GDELT DOC API in JSON mode.
type gdeltArticleListResponse struct {
	// Articles is the list of matching news records returned by GDELT.
	Articles []gdeltArticle `json:"articles"`
}

// gdeltArticle contains the subset of a GDELT article record shown as forecast evidence.
type gdeltArticle struct {
	// Title is the upstream article headline.
	Title string `json:"title"`
	// URL is the article URL.
	URL string `json:"url"`
	// Domain is the publishing domain.
	Domain string `json:"domain"`
	// SourceCountry is the source-country code when GDELT provides one.
	SourceCountry string `json:"sourcecountry"`
	// SeenDate is the GDELT-seen timestamp in compact or ISO-like form.
	SeenDate string `json:"seendate"`
}

// openWeatherOneCallResponse contains the subset of OpenWeather One Call JSON used by the alert adapter.
type openWeatherOneCallResponse struct {
	// Alerts contains provider-normalized weather alerts for the requested point.
	Alerts []openWeatherAlert `json:"alerts"`
}

// openWeatherAlert contains one OpenWeather alert record.
type openWeatherAlert struct {
	// SenderName identifies the alerting authority or provider.
	SenderName string `json:"sender_name"`
	// Event is the alert event label.
	Event string `json:"event"`
	// Start is the Unix timestamp at which the alert starts.
	Start int64 `json:"start"`
	// End is the Unix timestamp at which the alert ends.
	End int64 `json:"end"`
	// Description is the human-readable alert text.
	Description string `json:"description"`
	// Tags contains provider classification tags.
	Tags []string `json:"tags"`
}

// alphaVantageGlobalQuoteResponse contains the Alpha Vantage GLOBAL_QUOTE payload shape.
type alphaVantageGlobalQuoteResponse struct {
	// GlobalQuote contains quote fields whose JSON names include ordinal prefixes in the upstream API.
	GlobalQuote map[string]string `json:"Global Quote"`
	// Note contains provider rate-limit or informational messages.
	Note string `json:"Note"`
	// Information contains provider informational messages for invalid or throttled requests.
	Information string `json:"Information"`
	// ErrorMessage contains provider validation errors.
	ErrorMessage string `json:"Error Message"`
}

// fetchWeather collects hourly Open-Meteo forecasts and converts each configured location into one live forecast.
func (i *Ingestor) fetchWeather(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	if len(i.activeConfig().WeatherLocations) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, location := range i.activeConfig().WeatherLocations {
		if strings.TrimSpace(location.Name) == "" {
			continue
		}
		values := url.Values{
			"latitude":      {fmt.Sprintf("%.6f", location.Latitude)},
			"longitude":     {fmt.Sprintf("%.6f", location.Longitude)},
			"hourly":        {"temperature_2m,precipitation_probability,wind_speed_10m"},
			"timezone":      {nonEmpty(location.Timezone, "UTC")},
			"forecast_days": {"2"},
		}
		selection := i.selectCredential("open_meteo_customer", i.activeConfig().OpenMeteoAPIKeyEnv)
		if selection != nil {
			values.Set("apikey", selection.Value)
		}
		endpoint := queryURL(withPath(i.endpoints.WeatherBaseURL, "/v1/forecast"), values)
		var response openMeteoForecastResponse
		status, err := i.getJSON(ctx, "weather", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := weatherForecastFromResponse(location, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// weatherForecastFromResponse computes risk-oriented weather metrics from an Open-Meteo hourly response.
func weatherForecastFromResponse(location configWeatherLocation, response openMeteoForecastResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	minTemp, maxTemp := minMax(response.Hourly.Temperature2M)
	maxPrecip := maxFloat(response.Hourly.PrecipitationProbability)
	maxWind := maxFloat(response.Hourly.WindSpeed10M)
	probability := clamp01(maxPrecip / 100)
	signals := []string{"weather", "public_source", "open_meteo"}
	if maxPrecip >= 60 {
		signals = append(signals, "precipitation_risk")
	}
	if maxWind >= 45 {
		signals = append(signals, "wind_risk")
	}
	if minTemp <= -10 || maxTemp >= 35 {
		signals = append(signals, "temperature_risk")
	}
	subject := nonEmpty(location.ID, location.Name)
	summary := fmt.Sprintf("Open-Meteo 48h hourly forecast for %s: precipitation probability max %.0f%%, wind speed max %.1f km/h, temperature range %.1f..%.1f °C. Probability is mapped from maximum precipitation probability; confidence reflects public model availability and payload completeness.", location.Name, maxPrecip, maxWind, minTemp, maxTemp)
	observation := SourceObservation{
		Kind:        "weather",
		Subject:     subject,
		Title:       "Weather watch: " + location.Name,
		Summary:     summary,
		URL:         "https://open-meteo.com/en/docs",
		SourceName:  "Open-Meteo",
		DedupKey:    "weather:" + normalizeDedupeKey(subject),
		Fingerprint: shortHash(summary, 24),
		ObservedAt:  now,
		Confidence:  payloadConfidence(len(response.Hourly.Time), 24, 0.84),
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "weather", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "weather-v1"},
	}
	return observation, forecastFromObservation(observation, "live-weather-"+shortHash(subject, 12), "48h", 6*time.Hour)
}

// fetchCrypto collects CoinGecko simple-price data and converts each asset pair into one volatility watch forecast.
func (i *Ingestor) fetchCrypto(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	if len(i.activeConfig().CryptoAssets) == 0 {
		return nil, nil, nil
	}
	ids := make([]string, 0, len(i.activeConfig().CryptoAssets))
	assetByID := make(map[string]configCryptoAsset, len(i.activeConfig().CryptoAssets))
	for _, asset := range i.activeConfig().CryptoAssets {
		id := strings.ToLower(strings.TrimSpace(asset.ID))
		if id == "" {
			continue
		}
		ids = append(ids, id)
		asset.ID = id
		assetByID[id] = asset
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}
	sort.Strings(ids)
	endpoint := queryURL(withPath(i.endpoints.CoinGeckoBaseURL, "/api/v3/simple/price"), url.Values{
		"ids":                     {strings.Join(ids, ",")},
		"vs_currencies":           {"usd"},
		"include_24hr_change":     {"true"},
		"include_last_updated_at": {"true"},
	})
	response := make(map[string]coinGeckoPricePoint)
	status, err := i.getJSON(ctx, "crypto", endpoint, &response)
	if err != nil {
		return nil, nil, err
	}
	now := time.Now().UTC()
	observations := make([]SourceObservation, 0, len(response))
	forecasts := make([]assistant.ForecastItem, 0, len(response))
	for _, id := range ids {
		point, ok := response[id]
		if !ok {
			continue
		}
		asset := assetByID[id]
		observation, forecast := cryptoForecastFromPoint(asset, point, endpoint, status, now)
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, nil
}

// cryptoForecastFromPoint converts one CoinGecko simple-price record into a volatility forecast.
func cryptoForecastFromPoint(asset configCryptoAsset, point coinGeckoPricePoint, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	assetName := nonEmpty(asset.Symbol, asset.ID)
	change := point.USD24hChange
	probability := clamp01(absFloat(change) / 15.0)
	signals := []string{"market", "crypto", "coingecko", "public_source"}
	if change >= 0 {
		signals = append(signals, "trend_up")
	} else {
		signals = append(signals, "trend_down")
	}
	if absFloat(change) >= 5 {
		signals = append(signals, "volatility")
	}
	var publishedAt *time.Time
	if point.LastUpdatedAt > 0 {
		updated := time.Unix(point.LastUpdatedAt, 0).UTC()
		publishedAt = &updated
	}
	subject := asset.ID + "/usd"
	summary := fmt.Sprintf("CoinGecko simple-price sample for %s/USD: price %.6f USD, 24h change %.2f%%. Probability estimates short-term volatility rather than direction; confidence reflects source freshness and availability.", assetName, point.USD, change)
	observation := SourceObservation{
		Kind:        "crypto",
		Subject:     subject,
		Title:       "Crypto volatility watch: " + strings.ToUpper(assetName) + "/USD",
		Summary:     summary,
		URL:         "https://www.coingecko.com/en/coins/" + url.PathEscape(asset.ID),
		SourceName:  "CoinGecko",
		DedupKey:    "crypto:" + normalizeDedupeKey(subject),
		Fingerprint: shortHash(summary, 24),
		ObservedAt:  now,
		PublishedAt: publishedAt,
		Confidence:  freshnessConfidence(publishedAt, now, 30*time.Minute, 0.80),
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "crypto", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "crypto-v1"},
	}
	return observation, forecastFromObservation(observation, "live-crypto-"+shortHash(subject, 12), "24h", 30*time.Minute)
}

// fetchGitHubReleases collects latest public release metadata for configured repositories.
func (i *Ingestor) fetchGitHubReleases(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	if len(i.activeConfig().GitHubRepositories) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, repo := range i.activeConfig().GitHubRepositories {
		owner := strings.TrimSpace(repo.Owner)
		name := strings.TrimSpace(repo.Name)
		if owner == "" || name == "" {
			continue
		}
		endpoint := withPath(i.endpoints.GitHubBaseURL, "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name)+"/releases/latest")
		var response githubLatestReleaseResponse
		status, err := i.getJSON(ctx, "github_release", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := githubForecastFromRelease(repo, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// githubForecastFromRelease converts GitHub latest-release metadata into a technology-release watch forecast.
func githubForecastFromRelease(repo configGitHubRepository, release githubLatestReleaseResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	subject := repo.Owner + "/" + repo.Name
	publishedAt := release.PublishedAt.UTC()
	if publishedAt.IsZero() {
		publishedAt = now
	}
	probability := clamp01(1 - now.Sub(publishedAt).Hours()/(24*30))
	if probability < 0.05 {
		probability = 0.05
	}
	signals := []string{"technology", "github_release", "public_source"}
	if release.Prerelease {
		signals = append(signals, "prerelease")
	} else {
		signals = append(signals, "stable_release")
	}
	summary := fmt.Sprintf("GitHub latest release for %s: tag %s, name %q, published %s. Probability is a recency signal for release-cycle attention, not a claim that another release is imminent.", subject, nonEmpty(release.TagName, "unknown"), release.Name, publishedAt.Format(time.RFC3339))
	observation := SourceObservation{
		Kind:        "github_release",
		Subject:     subject,
		Title:       "Technology release watch: " + subject,
		Summary:     summary,
		URL:         nonEmpty(release.HTMLURL, "https://github.com/"+subject+"/releases"),
		SourceName:  "GitHub Releases",
		DedupKey:    "github_release:" + normalizeDedupeKey(subject),
		Fingerprint: shortHash(subject+":"+release.TagName+":"+publishedAt.Format(time.RFC3339), 24),
		ObservedAt:  now,
		PublishedAt: &publishedAt,
		Confidence:  freshnessConfidence(&publishedAt, now, 24*time.Hour, 0.82),
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "github_release", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "github-release-v1"},
	}
	return observation, forecastFromObservation(observation, "live-github-"+shortHash(subject, 12), "release cycle", 24*time.Hour)
}

// fetchGDELTNews collects public news-volume signals for configured event-risk queries.
func (i *Ingestor) fetchGDELTNews(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	if len(i.activeConfig().GDELTQueries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, query := range i.activeConfig().GDELTQueries {
		name := strings.TrimSpace(query.Name)
		if name == "" || strings.TrimSpace(query.Query) == "" {
			continue
		}
		maxRecords := query.MaxRecords
		if maxRecords <= 0 || maxRecords > 100 {
			maxRecords = 20
		}
		endpoint := queryURL(withPath(i.endpoints.GDELTBaseURL, "/api/v2/doc/doc"), url.Values{
			"query":      {query.Query},
			"mode":       {"artlist"},
			"format":     {"json"},
			"maxrecords": {fmt.Sprintf("%d", maxRecords)},
			"sort":       {"hybridrel"},
		})
		var response gdeltArticleListResponse
		status, err := i.getJSON(ctx, "gdelt_news", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := gdeltForecastFromArticles(query, response.Articles, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// gdeltForecastFromArticles converts GDELT article-list matches into a news-risk monitoring forecast.
func gdeltForecastFromArticles(query configGDELTQuery, articles []gdeltArticle, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	name := strings.TrimSpace(query.Name)
	probability := clamp01(float64(len(articles)) / float64(maxInt(query.MaxRecords, 20)))
	if len(articles) == 0 {
		probability = 0
	}
	signals := []string{"news", "gdelt", "public_source", "news_volume"}
	if strings.Contains(strings.ToLower(name), "conflict") || strings.Contains(strings.ToLower(query.Query), "war") {
		signals = append(signals, "conflict_risk")
	}
	if strings.Contains(strings.ToLower(name), "government") || strings.Contains(strings.ToLower(query.Query), "government") {
		signals = append(signals, "political_risk")
	}
	sources := make([]assistant.Source, 0, minInt(len(articles), 5))
	var newest *time.Time
	for _, article := range articles {
		seen := parseGDELTTime(article.SeenDate)
		if seen != nil && (newest == nil || seen.After(*newest)) {
			copy := *seen
			newest = &copy
		}
		sources = append(sources, assistant.Source{Label: nonEmpty(article.Domain, "GDELT article"), URL: article.URL, Note: article.Title})
		if len(sources) >= 5 {
			break
		}
	}
	summary := fmt.Sprintf("GDELT DOC query %q returned %d articles. Probability maps current public-news volume to a monitoring-priority score; it is not a deterministic prediction of the event itself.", name, len(articles))
	observation := SourceObservation{
		Kind:        "gdelt_news",
		Subject:     name,
		Title:       "News risk watch: " + name,
		Summary:     summary,
		URL:         "https://www.gdeltproject.org/",
		SourceName:  "GDELT DOC",
		DedupKey:    "gdelt_news:" + normalizeDedupeKey(name),
		Fingerprint: shortHash(summary+firstArticleURL(articles), 24),
		ObservedAt:  now,
		PublishedAt: newest,
		Confidence:  clamp01(0.50 + float64(minInt(len(articles), 10))*0.04),
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "gdelt_news", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "gdelt-news-v1"},
	}
	forecast := forecastFromObservation(observation, "live-gdelt-"+shortHash(name, 12), nonEmpty(query.Horizon, "72h"), 2*time.Hour)
	if len(sources) > 0 {
		forecast.Sources = sources
	}
	return observation, forecast
}

// fetchOpenWeatherAlerts collects optional keyed OpenWeather alert records for configured locations.
func (i *Ingestor) fetchOpenWeatherAlerts(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.WeatherAlertLocations) == 0 {
		return nil, nil, nil
	}
	selection := i.selectCredential("openweather_alerts", cfg.OpenWeatherAPIKeyEnv)
	if selection == nil {
		return nil, nil, errors.New("OpenWeather alert ingestion has no available credential or all configured credentials are locally quota-exhausted")
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, location := range cfg.WeatherAlertLocations {
		if strings.TrimSpace(location.Name) == "" {
			continue
		}
		values := url.Values{
			"lat":     {fmt.Sprintf("%.6f", location.Latitude)},
			"lon":     {fmt.Sprintf("%.6f", location.Longitude)},
			"appid":   {selection.Value},
			"exclude": {"current,minutely,hourly,daily"},
		}
		if strings.TrimSpace(location.Language) != "" {
			values.Set("lang", strings.TrimSpace(location.Language))
		}
		endpoint := queryURL(withPath(i.endpoints.OpenWeatherBaseURL, "/data/3.0/onecall"), values)
		var response openWeatherOneCallResponse
		status, err := i.getJSON(ctx, "openweather_alerts", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := openWeatherAlertForecastFromResponse(location, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// openWeatherAlertForecastFromResponse converts One Call alerts into a weather-alert watch forecast.
func openWeatherAlertForecastFromResponse(location configWeatherAlertLocation, response openWeatherOneCallResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	subject := nonEmpty(location.ID, location.Name)
	alertCount := len(response.Alerts)
	probability := 0.0
	confidence := 0.74
	signals := []string{"weather", "weather_alert", "openweather", "keyed_source"}
	if alertCount > 0 {
		probability = clamp01(0.55 + float64(minInt(alertCount, 5))*0.08)
		confidence = 0.88
		signals = append(signals, "official_alert_active")
	}
	sources := make([]assistant.Source, 0, minInt(alertCount, 5))
	var newest *time.Time
	for _, alert := range response.Alerts {
		start := unixTimePtr(alert.Start)
		if start != nil && (newest == nil || start.After(*newest)) {
			copy := *start
			newest = &copy
		}
		note := strings.TrimSpace(alert.Event + ": " + boundedString(alert.Description, 500))
		sources = append(sources, assistant.Source{Label: nonEmpty(alert.SenderName, "OpenWeather alert"), URL: "https://openweathermap.org/api/one-call-3", Note: note})
		for _, tag := range alert.Tags {
			signals = append(signals, tag)
		}
		if len(sources) >= 5 {
			break
		}
	}
	summary := fmt.Sprintf("OpenWeather One Call alert check for %s returned %d active alert records. Probability maps alert presence and count to operational review priority, not to meteorological certainty.", location.Name, alertCount)
	observation := SourceObservation{
		Kind:        "openweather_alerts",
		Subject:     subject,
		Title:       "Weather alert watch: " + location.Name,
		Summary:     summary,
		URL:         "https://openweathermap.org/api/one-call-3",
		SourceName:  "OpenWeather One Call",
		DedupKey:    "openweather_alerts:" + normalizeDedupeKey(subject),
		Fingerprint: shortHash(summary+firstSourceNote(sources), 24),
		ObservedAt:  now,
		PublishedAt: newest,
		Confidence:  confidence,
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "openweather_alerts", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "openweather-alerts-v1"},
	}
	forecast := forecastFromObservation(observation, "live-openweather-"+shortHash(subject, 12), "48h", 1*time.Hour)
	if len(sources) > 0 {
		forecast.Sources = sources
	}
	return observation, forecast
}

// fetchAlphaVantageMarkets collects optional keyed Alpha Vantage quote records for configured market symbols.
func (i *Ingestor) fetchAlphaVantageMarkets(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.MarketSymbols) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, symbol := range cfg.MarketSymbols {
		selection := i.selectCredential("alphavantage_market", cfg.AlphaVantageAPIKeyEnv)
		if selection == nil {
			failures = append(failures, "Alpha Vantage market ingestion has no available credential or all configured credentials are locally quota-exhausted")
			continue
		}
		ticker := strings.ToUpper(strings.TrimSpace(symbol.Symbol))
		if ticker == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.AlphaVantageBaseURL, "/query"), url.Values{
			"function": {"GLOBAL_QUOTE"},
			"symbol":   {ticker},
			"apikey":   {selection.Value},
		})
		var response alphaVantageGlobalQuoteResponse
		status, err := i.getJSON(ctx, "alphavantage_market", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if providerMessage := alphaVantageProviderMessage(response); providerMessage != "" {
			failures = append(failures, providerMessage)
			continue
		}
		observation, forecast := alphaVantageForecastFromQuote(symbol, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// alphaVantageForecastFromQuote converts an Alpha Vantage GLOBAL_QUOTE payload into a market-volatility watch.
func alphaVantageForecastFromQuote(symbol configMarketSymbol, response alphaVantageGlobalQuoteResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	quote := response.GlobalQuote
	ticker := strings.ToUpper(nonEmpty(symbol.Symbol, quote["01. symbol"]))
	label := nonEmpty(symbol.Name, ticker)
	price := parseFloatLoose(quote["05. price"])
	changePercent := parsePercentLoose(quote["10. change percent"])
	probability := clamp01(absFloat(changePercent) / 8.0)
	signals := []string{"market", "alphavantage", "keyed_source"}
	if changePercent >= 0 {
		signals = append(signals, "trend_up")
	} else {
		signals = append(signals, "trend_down")
	}
	if absFloat(changePercent) >= 2 {
		signals = append(signals, "market_volatility")
	}
	summary := fmt.Sprintf("Alpha Vantage GLOBAL_QUOTE for %s: price %.6f, change %.2f%%. Probability maps absolute latest quote change to a short-horizon volatility watch score.", label, price, changePercent)
	observation := SourceObservation{
		Kind:        "alphavantage_market",
		Subject:     ticker,
		Title:       "Market quote watch: " + label,
		Summary:     summary,
		URL:         "https://www.alphavantage.co/documentation/",
		SourceName:  "Alpha Vantage",
		DedupKey:    "alphavantage_market:" + normalizeDedupeKey(ticker),
		Fingerprint: shortHash(summary, 24),
		ObservedAt:  now,
		Confidence:  payloadConfidence(len(quote), 8, 0.84),
		Probability: &probability,
		Signals:     signals,
		Provenance:  Provenance{Adapter: "alphavantage_market", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "alphavantage-global-quote-v1"},
	}
	return observation, forecastFromObservation(observation, "live-alphavantage-"+shortHash(ticker, 12), nonEmpty(symbol.Horizon, "24h"), 30*time.Minute)
}

// fetchStructuredFeeds collects operator-supplied commercial JSON feeds through configurable field extraction.
func (i *Ingestor) fetchStructuredFeeds(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	feeds := i.activeConfig().StructuredFeeds
	if len(feeds) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, feed := range feeds {
		feed.Name = strings.TrimSpace(feed.Name)
		feed.Kind = normalizeToken(nonEmpty(feed.Kind, "structured_feed"), 64)
		if feed.Name == "" || strings.TrimSpace(feed.URL) == "" {
			continue
		}
		validation := ValidateStructuredFeed(feed, i.activeConfig())
		if !validation.OK {
			failures = append(failures, "structured feed "+feed.Name+" rejected: "+strings.Join(validation.Errors, "; "))
			continue
		}
		var payload any
		status, err := i.getJSONWithRequest(ctx, sourcePolicyName(feed.Kind), feed.URL, &payload, structuredFeedAuth(feed))
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := structuredForecastsFromPayload(feed, payload, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// structuredForecastsFromPayload normalizes one arbitrary JSON payload using configured dot paths.
func structuredForecastsFromPayload(feed configStructuredFeed, payload any, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	items := extractItems(payload, feed.ItemsPath)
	maxItems := feed.MaxItems
	if maxItems <= 0 || maxItems > 100 {
		maxItems = 10
	}
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	observations := make([]SourceObservation, 0, len(items))
	forecasts := make([]assistant.ForecastItem, 0, len(items))
	kind := normalizeToken(nonEmpty(feed.Kind, "structured_feed"), 64)
	if kind == "" {
		kind = "structured_feed"
	}
	for index, item := range items {
		subject := nonEmpty(stringAtPath(item, feed.SubjectPath), nonEmpty(feed.Subject, feed.Name))
		title := nonEmpty(stringAtPath(item, feed.TitlePath), feed.Name)
		summary := nonEmpty(stringAtPath(item, feed.SummaryPath), "Structured feed "+feed.Name+" returned an item without configured summary text.")
		evidenceURL := stringAtPath(item, feed.URLPath)
		probability := numericAtPath(item, feed.ProbabilityPath, 0.5)
		confidence := numericAtPath(item, feed.ConfidencePath, 0.62)
		publishedAt := timeAtPath(item, feed.PublishedAtPath)
		signals := append([]string{"structured_feed", "keyed_source"}, feed.Signals...)
		observation := SourceObservation{
			Kind:        kind,
			Subject:     subject,
			Title:       "Structured feed watch: " + title,
			Summary:     boundedString(summary, 2000),
			URL:         evidenceURL,
			SourceName:  feed.Name,
			DedupKey:    kind + ":" + normalizeDedupeKey(subject+":"+title),
			Fingerprint: shortHash(summary+evidenceURL+strconv.Itoa(index), 24),
			ObservedAt:  now,
			PublishedAt: publishedAt,
			Confidence:  clamp01(confidence),
			Probability: &probability,
			Signals:     signals,
			Provenance:  Provenance{Adapter: kind, Endpoint: sanitizeEndpoint(feed.URL), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "structured-feed-v1"},
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-structured-"+shortHash(observation.DedupKey, 12), nonEmpty(feed.Horizon, "72h"), 2*time.Hour))
	}
	return observations, forecasts
}

// alphaVantageProviderMessage extracts non-quote provider messages that should be surfaced as source failures.
func alphaVantageProviderMessage(response alphaVantageGlobalQuoteResponse) string {
	for _, value := range []string{response.ErrorMessage, response.Note, response.Information} {
		if strings.TrimSpace(value) != "" {
			return boundedString(value, 240)
		}
	}
	if len(response.GlobalQuote) == 0 {
		return "Alpha Vantage GLOBAL_QUOTE returned an empty quote payload"
	}
	return ""
}

// sourcePolicyName maps custom structured feed kinds to the shared structured-feed policy when needed.
func sourcePolicyName(kind string) string {
	kind = normalizeToken(kind, 64)
	switch kind {
	case "", "structured_feed":
		return "structured_feed"
	case "geopolitical_risk_feed", "weather_risk_feed", "market_risk_feed", "release_risk_feed":
		return "structured_feed"
	default:
		return kind
	}
}

// structuredFeedAuth returns a request mutator that attaches a feed-specific token header.
func structuredFeedAuth(feed configStructuredFeed) func(*http.Request) {
	key := sourceSecret(feed.APIKeyEnv)
	if key == "" || strings.TrimSpace(feed.AuthHeader) == "" {
		return nil
	}
	header := strings.TrimSpace(feed.AuthHeader)
	scheme := strings.TrimSpace(feed.AuthScheme)
	return func(req *http.Request) {
		value := key
		if scheme != "" {
			value = scheme + " " + key
		}
		req.Header.Set(header, value)
	}
}

// extractItems returns configured JSON array items or wraps the root object as a single item.
func extractItems(payload any, path string) []any {
	if strings.TrimSpace(path) != "" {
		payload = valueAtPath(payload, path)
	}
	switch value := payload.(type) {
	case []any:
		return value
	case nil:
		return nil
	default:
		return []any{value}
	}
}

// valueAtPath traverses maps and arrays using a simple dot path with optional numeric array indexes.
func valueAtPath(value any, path string) any {
	path = strings.TrimSpace(path)
	if path == "" {
		return value
	}
	current := value
	for _, part := range strings.Split(path, ".") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		switch node := current.(type) {
		case map[string]any:
			current = node[part]
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	return current
}

// stringAtPath extracts a string-ish value from a JSON item path.
func stringAtPath(value any, path string) string {
	v := valueAtPath(value, path)
	switch typed := v.(type) {
	case string:
		return strings.TrimSpace(typed)
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}

// numericAtPath extracts a bounded numeric score, accepting either [0,1] values or percentages.
func numericAtPath(value any, path string, fallback float64) float64 {
	if strings.TrimSpace(path) == "" {
		return clamp01(fallback)
	}
	v := valueAtPath(value, path)
	var parsed float64
	var ok bool
	switch typed := v.(type) {
	case float64:
		parsed = typed
		ok = true
	case int:
		parsed = float64(typed)
		ok = true
	case json.Number:
		if f, err := typed.Float64(); err == nil {
			parsed = f
			ok = true
		}
	case string:
		clean := strings.TrimSuffix(strings.TrimSpace(typed), "%")
		if f, err := strconv.ParseFloat(clean, 64); err == nil {
			parsed = f
			ok = true
		}
	}
	if !ok {
		return clamp01(fallback)
	}
	if parsed > 1 {
		parsed = parsed / 100
	}
	return clamp01(parsed)
}

// timeAtPath extracts an RFC3339 or Unix timestamp from a JSON item path.
func timeAtPath(value any, path string) *time.Time {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	v := valueAtPath(value, path)
	switch typed := v.(type) {
	case string:
		return parseFlexibleTime(typed)
	case float64:
		return unixTimePtr(int64(typed))
	case json.Number:
		if i, err := typed.Int64(); err == nil {
			return unixTimePtr(i)
		}
	}
	return nil
}

// parseFlexibleTime parses common provider timestamp formats.
func parseFlexibleTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	if seconds, err := strconv.ParseInt(value, 10, 64); err == nil && seconds > 0 {
		return unixTimePtr(seconds)
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}

// unixTimePtr converts positive Unix seconds to a UTC time pointer.
func unixTimePtr(value int64) *time.Time {
	if value <= 0 {
		return nil
	}
	parsed := time.Unix(value, 0).UTC()
	return &parsed
}

// parseFloatLoose parses provider numeric strings and returns zero when absent.
func parseFloatLoose(value string) float64 {
	parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil {
		return 0
	}
	return parsed
}

// parsePercentLoose parses percentage strings such as -1.23% and returns percentage points.
func parsePercentLoose(value string) float64 {
	return parseFloatLoose(strings.TrimSuffix(strings.TrimSpace(value), "%"))
}

// firstSourceNote returns the first retained source note for evidence fingerprinting.
func firstSourceNote(sources []assistant.Source) string {
	for _, source := range sources {
		if strings.TrimSpace(source.Note) != "" {
			return source.Note
		}
	}
	return ""
}

// configWeatherLocation aliases the config type locally to keep source functions concise.
type configWeatherLocation = config.ForecastingWeatherLocation

// configCryptoAsset aliases the config type locally to keep source functions concise.
type configCryptoAsset = config.ForecastingCryptoAsset

// configGitHubRepository aliases the config type locally to keep source functions concise.
type configGitHubRepository = config.ForecastingGitHubRepository

// configGDELTQuery aliases the config type locally to keep source functions concise.
type configGDELTQuery = config.ForecastingGDELTQuery

// configWeatherAlertLocation aliases the config type locally to keep source functions concise.
type configWeatherAlertLocation = config.ForecastingWeatherAlertLocation

// configMarketSymbol aliases the config type locally to keep source functions concise.
type configMarketSymbol = config.ForecastingMarketSymbol

// configStructuredFeed aliases the config type locally to keep source functions concise.
type configStructuredFeed = config.ForecastingStructuredFeed

// minMax returns the minimum and maximum values from a non-empty array, or zeros for missing data.
func minMax(values []float64) (float64, float64) {
	if len(values) == 0 {
		return 0, 0
	}
	minValue := values[0]
	maxValue := values[0]
	for _, value := range values[1:] {
		if value < minValue {
			minValue = value
		}
		if value > maxValue {
			maxValue = value
		}
	}
	return minValue, maxValue
}

// maxFloat returns the largest value in values or zero for an empty slice.
func maxFloat(values []float64) float64 {
	var maxValue float64
	for index, value := range values {
		if index == 0 || value > maxValue {
			maxValue = value
		}
	}
	return maxValue
}

// absFloat returns the absolute value of a float64.
func absFloat(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}

// payloadConfidence maps source row count to a bounded confidence score.
func payloadConfidence(rowCount int, expectedRows int, ceiling float64) float64 {
	if expectedRows <= 0 {
		return clamp01(ceiling)
	}
	completeness := clamp01(float64(rowCount) / float64(expectedRows))
	return clamp01(0.35 + completeness*(ceiling-0.35))
}

// freshnessConfidence reduces confidence as an upstream timestamp becomes stale relative to a freshness target.
func freshnessConfidence(publishedAt *time.Time, now time.Time, targetFreshness time.Duration, ceiling float64) float64 {
	if publishedAt == nil || publishedAt.IsZero() || targetFreshness <= 0 {
		return clamp01(ceiling * 0.75)
	}
	age := now.Sub(publishedAt.UTC())
	if age < 0 {
		age = 0
	}
	return clamp01(0.30 + (ceiling-0.30)*(1/(1+age.Hours()/targetFreshness.Hours())))
}

// joinFailures combines source-specific failures into one adapter error while preserving partial successful output.
func joinFailures(failures []string) error {
	if len(failures) == 0 {
		return nil
	}
	return errors.New(strings.Join(failures, "; "))
}

// nonEmpty returns value when it is not empty and fallback otherwise.
func nonEmpty(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return strings.TrimSpace(value)
	}
	return fallback
}

// minInt returns the smaller integer argument.
func minInt(left int, right int) int {
	if left < right {
		return left
	}
	return right
}

// parseGDELTTime parses common GDELT seen-date formats without failing the whole adapter.
func parseGDELTTime(value string) *time.Time {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	layouts := []string{"20060102150405", "2006-01-02T15:04:05Z", time.RFC3339, "20060102"}
	for _, layout := range layouts {
		parsed, err := time.Parse(layout, value)
		if err == nil {
			utc := parsed.UTC()
			return &utc
		}
	}
	return nil
}

// firstArticleURL returns the first non-empty URL from article results for evidence fingerprinting.
func firstArticleURL(articles []gdeltArticle) string {
	for _, article := range articles {
		if strings.TrimSpace(article.URL) != "" {
			return strings.TrimSpace(article.URL)
		}
	}
	return ""
}
