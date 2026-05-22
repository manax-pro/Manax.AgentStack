package forecasting

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// usgsEarthquakeResponse contains the subset of the USGS GeoJSON feature collection used by the earthquake adapter.
type usgsEarthquakeResponse struct {
	// Features contains earthquake event features returned by the GeoJSON feed.
	Features []usgsEarthquakeFeature `json:"features"`
}

// usgsEarthquakeFeature contains one USGS GeoJSON feature.
type usgsEarthquakeFeature struct {
	// ID is the provider event identifier.
	ID string `json:"id"`
	// Properties contains event metadata used for forecasting evidence.
	Properties usgsEarthquakeProperties `json:"properties"`
}

// usgsEarthquakeProperties contains one earthquake event's display and magnitude fields.
type usgsEarthquakeProperties struct {
	// Magnitude is the event magnitude.
	Magnitude float64 `json:"mag"`
	// Place is the provider location description.
	Place string `json:"place"`
	// Time is the provider Unix timestamp in milliseconds.
	Time int64 `json:"time"`
	// Updated is the provider Unix update timestamp in milliseconds.
	Updated int64 `json:"updated"`
	// URL is the provider event details URL.
	URL string `json:"url"`
	// Title is the provider event title.
	Title string `json:"title"`
}

// nwsAlertsResponse contains the subset of api.weather.gov alert JSON-LD used by the alert adapter.
type nwsAlertsResponse struct {
	// Features contains active weather-alert features.
	Features []nwsAlertFeature `json:"features"`
}

// nwsAlertFeature contains one NWS alert feature.
type nwsAlertFeature struct {
	// ID is the provider alert identifier or URL.
	ID string `json:"id"`
	// Properties contains alert metadata.
	Properties nwsAlertProperties `json:"properties"`
}

// nwsAlertProperties contains one active weather alert's risk fields.
type nwsAlertProperties struct {
	// AreaDesc is the human-readable affected area string.
	AreaDesc string `json:"areaDesc"`
	// Event is the alert event type.
	Event string `json:"event"`
	// Severity is the provider severity label.
	Severity string `json:"severity"`
	// Certainty is the provider certainty label.
	Certainty string `json:"certainty"`
	// Urgency is the provider urgency label.
	Urgency string `json:"urgency"`
	// Headline is a compact headline when provided.
	Headline string `json:"headline"`
	// Description is the detailed alert description.
	Description string `json:"description"`
	// Effective is the alert effective time.
	Effective string `json:"effective"`
	// Expires is the alert expiration time.
	Expires string `json:"expires"`
	// SenderName is the issuing office or authority.
	SenderName string `json:"senderName"`
}

// worldBankIndicatorResponse is decoded as the second element of the World Bank indicator response array.
type worldBankIndicatorResponse []worldBankIndicatorPoint

// worldBankIndicatorPoint contains one World Bank indicator value row.
type worldBankIndicatorPoint struct {
	// Indicator contains the provider indicator ID and name.
	Indicator worldBankNamedValue `json:"indicator"`
	// Country contains the provider country ID and name.
	Country worldBankNamedValue `json:"country"`
	// Date is the observation year.
	Date string `json:"date"`
	// Value is the numeric indicator value when available.
	Value *float64 `json:"value"`
}

// worldBankNamedValue contains an ID/name pair embedded in World Bank rows.
type worldBankNamedValue struct {
	// ID is the provider identifier.
	ID string `json:"id"`
	// Value is the display name.
	Value string `json:"value"`
}

// blsTimeseriesResponse contains the BLS public API response shape used by the labor adapter.
type blsTimeseriesResponse struct {
	// Status is the BLS response status string.
	Status string `json:"status"`
	// Message contains BLS error or warning text.
	Message []string `json:"message"`
	// Results wraps returned series.
	Results struct {
		// Series contains requested time series.
		Series []blsSeries `json:"series"`
	} `json:"Results"`
}

// blsSeries contains one BLS time series.
type blsSeries struct {
	// SeriesID is the returned BLS series identifier.
	SeriesID string `json:"seriesID"`
	// Data contains the newest period rows returned by BLS.
	Data []blsDataPoint `json:"data"`
}

// blsDataPoint contains one BLS period observation.
type blsDataPoint struct {
	// Year is the observation year.
	Year string `json:"year"`
	// Period is the BLS period code, for example M01.
	Period string `json:"period"`
	// PeriodName is the human-readable period label.
	PeriodName string `json:"periodName"`
	// Value is the numeric value encoded as text.
	Value string `json:"value"`
}

// fredObservationsResponse contains the FRED observations response shape.
type fredObservationsResponse struct {
	// Observations contains returned economic observations.
	Observations []fredObservation `json:"observations"`
}

// fredObservation contains one FRED economic observation.
type fredObservation struct {
	// Date is the observation date.
	Date string `json:"date"`
	// Value is the observation value, where . indicates missing data.
	Value string `json:"value"`
}

// nvdCVEResponse contains the subset of the NVD CVE API response used by the technology-risk adapter.
type nvdCVEResponse struct {
	// TotalResults is the total number of matching CVE records.
	TotalResults int `json:"totalResults"`
	// Vulnerabilities contains returned CVE wrapper objects.
	Vulnerabilities []nvdVulnerability `json:"vulnerabilities"`
}

// nvdVulnerability wraps one NVD CVE object.
type nvdVulnerability struct {
	// CVE contains CVE metadata, descriptions, and metrics.
	CVE nvdCVE `json:"cve"`
}

// nvdCVE contains the subset of an NVD CVE record used for forecast evidence.
type nvdCVE struct {
	// ID is the CVE identifier.
	ID string `json:"id"`
	// Published is the CVE publication timestamp.
	Published string `json:"published"`
	// LastModified is the CVE last-modified timestamp.
	LastModified string `json:"lastModified"`
	// Descriptions contains localized CVE descriptions.
	Descriptions []nvdDescription `json:"descriptions"`
	// Metrics contains CVSS metrics in version-specific arrays.
	Metrics nvdMetrics `json:"metrics"`
}

// nvdDescription contains one localized CVE description.
type nvdDescription struct {
	// Lang is the language code.
	Lang string `json:"lang"`
	// Value is the CVE description text.
	Value string `json:"value"`
}

// nvdMetrics contains CVSS score arrays exposed by NVD.
type nvdMetrics struct {
	// CVSSMetricV31 contains CVSS v3.1 scores.
	CVSSMetricV31 []nvdCVSSMetric `json:"cvssMetricV31"`
	// CVSSMetricV30 contains CVSS v3.0 scores.
	CVSSMetricV30 []nvdCVSSMetric `json:"cvssMetricV30"`
	// CVSSMetricV2 contains CVSS v2 scores.
	CVSSMetricV2 []nvdCVSSMetric `json:"cvssMetricV2"`
}

// nvdCVSSMetric contains one CVSS score wrapper.
type nvdCVSSMetric struct {
	// CVSSData contains normalized score fields.
	CVSSData nvdCVSSData `json:"cvssData"`
	// BaseSeverity is the provider severity label when present.
	BaseSeverity string `json:"baseSeverity"`
}

// nvdCVSSData contains one CVSS base score.
type nvdCVSSData struct {
	// BaseScore is the CVSS base score.
	BaseScore float64 `json:"baseScore"`
	// BaseSeverity is an alternate provider severity label.
	BaseSeverity string `json:"baseSeverity"`
}

// reliefWebResponse contains the subset of ReliefWeb list response used by the humanitarian adapter.
type reliefWebResponse struct {
	// Data contains report records returned by ReliefWeb.
	Data []reliefWebItem `json:"data"`
	// TotalCount is the total number of matching records when exposed.
	TotalCount int `json:"totalCount"`
}

// reliefWebItem contains one ReliefWeb content item.
type reliefWebItem struct {
	// ID is the provider item identifier.
	ID string `json:"id"`
	// Href is the provider API item URL.
	Href string `json:"href"`
	// Fields contains selected report fields.
	Fields reliefWebFields `json:"fields"`
}

// reliefWebFields contains selected ReliefWeb report fields.
type reliefWebFields struct {
	// Title is the report title.
	Title string `json:"title"`
	// Body is the report body or excerpt when requested.
	Body string `json:"body"`
	// Date contains report dates.
	Date reliefWebDate `json:"date"`
	// URL is the canonical report URL.
	URL string `json:"url"`
	// Country contains affected countries when present.
	Country []reliefWebNamedField `json:"country"`
	// Disaster contains disaster labels when present.
	Disaster []reliefWebNamedField `json:"disaster"`
	// Source contains source organization labels when present.
	Source []reliefWebNamedField `json:"source"`
}

// reliefWebDate contains original and changed timestamps for a ReliefWeb report.
type reliefWebDate struct {
	// Created is the report creation timestamp.
	Created string `json:"created"`
	// Original is the report original publication timestamp.
	Original string `json:"original"`
}

// reliefWebNamedField contains a provider name field.
type reliefWebNamedField struct {
	// Name is the human-readable field name.
	Name string `json:"name"`
}

// arxivFeed contains the subset of arXiv Atom feed metadata used by the research adapter.
type arxivFeed struct {
	// Entries contains returned paper entries.
	Entries []arxivEntry `xml:"entry"`
}

// arxivEntry contains one arXiv Atom entry.
type arxivEntry struct {
	// ID is the canonical arXiv entry URL.
	ID string `xml:"id"`
	// Title is the paper title.
	Title string `xml:"title"`
	// Summary is the paper abstract.
	Summary string `xml:"summary"`
	// Published is the publication timestamp.
	Published string `xml:"published"`
	// Updated is the update timestamp.
	Updated string `xml:"updated"`
}

// fetchUSGSEarthquakes collects keyless USGS earthquake GeoJSON feeds for incident monitoring.
func (i *Ingestor) fetchUSGSEarthquakes(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.USGSEarthquakeFeeds) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, feed := range cfg.USGSEarthquakeFeeds {
		endpoint := resolveSourceURL(i.endpoints.USGSEarthquakeBaseURL, feed.FeedPath)
		var response usgsEarthquakeResponse
		status, err := i.getJSON(ctx, "usgs_earthquake", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := usgsForecastsFromResponse(feed, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// usgsForecastsFromResponse converts USGS earthquake features into event-risk observations.
func usgsForecastsFromResponse(feed config.ForecastingUSGSEarthquakeFeed, response usgsEarthquakeResponse, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	maxItems := boundedPositive(feed.MaxItems, 20, 100)
	features := append([]usgsEarthquakeFeature{}, response.Features...)
	sort.SliceStable(features, func(left int, right int) bool {
		return features[left].Properties.Magnitude > features[right].Properties.Magnitude
	})
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, feature := range features {
		if len(observations) >= maxItems || feature.Properties.Magnitude < feed.MinMagnitude {
			continue
		}
		place := nonEmpty(feature.Properties.Place, feature.ID)
		publishedAt := unixMillisPtr(feature.Properties.Time)
		probability := clamp01(feature.Properties.Magnitude / 9.0)
		summary := fmt.Sprintf("USGS earthquake event %s near %s: magnitude %.1f. Probability is a watch-priority score derived from magnitude; it is not a prediction of aftershocks.", feature.ID, place, feature.Properties.Magnitude)
		observation := SourceObservation{Kind: "usgs_earthquake", Subject: place, Title: "Earthquake incident watch: " + place, Summary: summary, URL: nonEmpty(feature.Properties.URL, "https://earthquake.usgs.gov/earthquakes/feed/"), SourceName: "USGS Earthquake Hazards Program", DedupKey: "usgs_earthquake:" + normalizeDedupeKey(nonEmpty(feature.ID, place)), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 7*24*time.Hour, 0.86), Probability: &probability, Signals: []string{"incident", "earthquake", "usgs", "public_source"}, Provenance: Provenance{Adapter: "usgs_earthquake", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "usgs-earthquake-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-usgs-"+shortHash(observation.DedupKey, 12), nonEmpty(feed.Horizon, "24h"), 6*time.Hour))
	}
	return observations, forecasts
}

// fetchNWSAlerts collects keyless National Weather Service active alerts for configured areas.
func (i *Ingestor) fetchNWSAlerts(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.NWSAlertRegions) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, region := range cfg.NWSAlertRegions {
		area := strings.ToUpper(strings.TrimSpace(region.Area))
		if area == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.NWSBaseURL, "/alerts/active"), url.Values{"area": {area}})
		var response nwsAlertsResponse
		status, err := i.getJSONWithRequest(ctx, "nws_alerts", endpoint, &response, func(req *http.Request) {
			req.Header.Set("User-Agent", nonEmpty(region.UserAgent, "Manax-AgentStack-LiveForecasting/1.1 (operator-configured)"))
		})
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := nwsForecastsFromResponse(region, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// nwsForecastsFromResponse converts active NWS alerts into weather-hazard observations.
func nwsForecastsFromResponse(region config.ForecastingNWSAlertRegion, response nwsAlertsResponse, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	maxItems := boundedPositive(region.MaxItems, 20, 100)
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, feature := range response.Features {
		if len(observations) >= maxItems {
			break
		}
		props := feature.Properties
		subject := nonEmpty(region.Name, region.Area)
		publishedAt := parseFlexibleTime(props.Effective)
		probability := nwsProbability(props.Severity, props.Urgency, props.Certainty)
		summary := fmt.Sprintf("NWS active alert for %s: %s; severity=%s, urgency=%s, certainty=%s. %s", subject, nonEmpty(props.Headline, props.Event), props.Severity, props.Urgency, props.Certainty, boundedString(props.Description, 500))
		observation := SourceObservation{Kind: "nws_alerts", Subject: subject, Title: "NWS alert: " + nonEmpty(props.Event, subject), Summary: summary, URL: nonEmpty(feature.ID, "https://api.weather.gov/alerts"), SourceName: "National Weather Service", DedupKey: "nws_alerts:" + normalizeDedupeKey(nonEmpty(feature.ID, summary)), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(len(props.Event)+len(props.Severity)+len(props.Certainty), 16, 0.88), Probability: &probability, Signals: []string{"weather", "alert", "nws", "public_source"}, Provenance: Provenance{Adapter: "nws_alerts", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "nws-alerts-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-nws-"+shortHash(observation.DedupKey, 12), nonEmpty(region.Horizon, "24h"), 2*time.Hour))
	}
	return observations, forecasts
}

// fetchWorldBankIndicators collects keyless World Bank indicator values for configured country series.
func (i *Ingestor) fetchWorldBankIndicators(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.WorldBankIndicators) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, series := range cfg.WorldBankIndicators {
		country := strings.ToUpper(strings.TrimSpace(series.Country))
		indicator := strings.TrimSpace(series.Indicator)
		if country == "" || indicator == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.WorldBankBaseURL, "/v2/country/"+url.PathEscape(country)+"/indicator/"+url.PathEscape(indicator)), url.Values{"format": {"json"}, "per_page": {"3"}})
		var raw []json.RawMessage
		status, err := i.getJSON(ctx, "worldbank_indicator", endpoint, &raw)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		if len(raw) < 2 {
			continue
		}
		var rows worldBankIndicatorResponse
		if err := json.Unmarshal(raw[1], &rows); err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := worldBankForecastFromRows(series, rows, endpoint, status, time.Now().UTC())
		if observation.Title != "" {
			observations = append(observations, observation)
			forecasts = append(forecasts, forecast)
		}
	}
	return observations, forecasts, joinFailures(failures)
}

// worldBankForecastFromRows converts latest World Bank observations into a macroeconomic monitor item.
func worldBankForecastFromRows(series config.ForecastingWorldBankIndicator, rows worldBankIndicatorResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	var latest *worldBankIndicatorPoint
	for index := range rows {
		if rows[index].Value != nil {
			latest = &rows[index]
			break
		}
	}
	if latest == nil {
		return SourceObservation{}, assistant.ForecastItem{}
	}
	label := nonEmpty(series.Name, latest.Country.Value+" "+latest.Indicator.Value)
	value := *latest.Value
	probability := clamp01(absFloat(value) / 10.0)
	publishedAt := parseFlexibleTime(latest.Date + "-12-31")
	summary := fmt.Sprintf("World Bank indicator %s for %s: latest value %.4f for %s. Probability is a review-priority score derived from absolute indicator magnitude and must be interpreted with domain context.", latest.Indicator.ID, latest.Country.Value, value, latest.Date)
	observation := SourceObservation{Kind: "worldbank_indicator", Subject: nonEmpty(series.Country, latest.Country.ID) + ":" + nonEmpty(series.Indicator, latest.Indicator.ID), Title: "World Bank indicator watch: " + label, Summary: summary, URL: "https://data.worldbank.org/indicator/" + url.PathEscape(nonEmpty(series.Indicator, latest.Indicator.ID)), SourceName: "World Bank Indicators API", DedupKey: "worldbank_indicator:" + normalizeDedupeKey(series.Country+":"+series.Indicator), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 450*24*time.Hour, 0.74), Probability: &probability, Signals: []string{"macro", "world_bank", "public_source"}, Provenance: Provenance{Adapter: "worldbank_indicator", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "worldbank-indicator-v1"}}
	return observation, forecastFromObservation(observation, "live-worldbank-"+shortHash(observation.DedupKey, 12), nonEmpty(series.Horizon, "1y"), 7*24*time.Hour)
}

// fetchBLSSeries collects Bureau of Labor Statistics public data series for labor-market monitoring.
func (i *Ingestor) fetchBLSSeries(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.BLSSeries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, series := range cfg.BLSSeries {
		id := strings.TrimSpace(series.SeriesID)
		if id == "" {
			continue
		}
		values := url.Values{"latest": {"true"}}
		selection := i.selectCredential("bls_labor", cfg.BLSAPIKeyEnv)
		if selection != nil {
			values.Set("registrationkey", selection.Value)
		}
		endpoint := queryURL(withPath(i.endpoints.BLSBaseURL, "/publicAPI/v2/timeseries/data/"+url.PathEscape(id)), values)
		var response blsTimeseriesResponse
		status, err := i.getJSON(ctx, "bls_labor", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := blsForecastFromResponse(series, response, endpoint, status, time.Now().UTC())
		if observation.Title != "" {
			observations = append(observations, observation)
			forecasts = append(forecasts, forecast)
		}
	}
	return observations, forecasts, joinFailures(failures)
}

// blsForecastFromResponse converts one BLS series response into a labor-market watch forecast.
func blsForecastFromResponse(series config.ForecastingBLSSeries, response blsTimeseriesResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	if len(response.Results.Series) == 0 || len(response.Results.Series[0].Data) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}
	}
	row := response.Results.Series[0].Data[0]
	value := parseFloatLoose(row.Value)
	label := nonEmpty(series.Name, series.SeriesID)
	probability := clamp01(absFloat(value) / 20.0)
	summary := fmt.Sprintf("BLS labor-market series %s latest value: %.4f for %s %s. Probability is a review-priority score derived from absolute level and is not a causal forecast.", series.SeriesID, value, row.PeriodName, row.Year)
	publishedAt := parseFlexibleTime(row.Year + "-12-31")
	observation := SourceObservation{Kind: "bls_labor", Subject: series.SeriesID, Title: "BLS labor-market watch: " + label, Summary: summary, URL: "https://www.bls.gov/data/", SourceName: "U.S. Bureau of Labor Statistics", DedupKey: "bls_labor:" + normalizeDedupeKey(series.SeriesID), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(len(row.Value)+len(row.Year)+len(row.Period), 8, 0.76), Probability: &probability, Signals: []string{"labor_market", "us_government", "bls", "public_source"}, Provenance: Provenance{Adapter: "bls_labor", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "bls-series-v1"}}
	return observation, forecastFromObservation(observation, "live-bls-"+shortHash(series.SeriesID, 12), nonEmpty(series.Horizon, "1m"), 24*time.Hour)
}

// fetchFREDSeries collects keyed FRED observations for configured economic series.
func (i *Ingestor) fetchFREDSeries(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.FREDSeries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, series := range cfg.FREDSeries {
		id := strings.TrimSpace(series.SeriesID)
		if id == "" {
			continue
		}
		selection := i.selectCredential("fred_economic", cfg.FREDAPIKeyEnv)
		if selection == nil {
			failures = append(failures, requireCredentialError("FRED economic series").Error())
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.FREDBaseURL, "/fred/series/observations"), url.Values{"series_id": {id}, "api_key": {selection.Value}, "file_type": {"json"}, "limit": {"2"}, "sort_order": {"desc"}})
		var response fredObservationsResponse
		status, err := i.getJSON(ctx, "fred_economic", endpoint, &response)
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := fredForecastFromResponse(series, response, endpoint, status, time.Now().UTC())
		if observation.Title != "" {
			observations = append(observations, observation)
			forecasts = append(forecasts, forecast)
		}
	}
	return observations, forecasts, joinFailures(failures)
}

// fredForecastFromResponse converts FRED observations into an economic watch forecast.
func fredForecastFromResponse(series config.ForecastingFREDSeries, response fredObservationsResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	var latest *fredObservation
	for index := range response.Observations {
		if strings.TrimSpace(response.Observations[index].Value) != "." && strings.TrimSpace(response.Observations[index].Value) != "" {
			latest = &response.Observations[index]
			break
		}
	}
	if latest == nil {
		return SourceObservation{}, assistant.ForecastItem{}
	}
	value := parseFloatLoose(latest.Value)
	label := nonEmpty(series.Name, series.SeriesID)
	probability := clamp01(absFloat(value) / 20.0)
	publishedAt := parseFlexibleTime(latest.Date)
	summary := fmt.Sprintf("FRED economic series %s latest value: %.4f on %s. Probability is a watch-priority score derived from absolute level and requires series-specific calibration.", series.SeriesID, value, latest.Date)
	observation := SourceObservation{Kind: "fred_economic", Subject: series.SeriesID, Title: "FRED economic watch: " + label, Summary: summary, URL: "https://fred.stlouisfed.org/series/" + url.PathEscape(series.SeriesID), SourceName: "FRED", DedupKey: "fred_economic:" + normalizeDedupeKey(series.SeriesID), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 90*24*time.Hour, 0.78), Probability: &probability, Signals: []string{"macro", "fred", "keyed_source"}, Provenance: Provenance{Adapter: "fred_economic", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "fred-series-v1"}}
	return observation, forecastFromObservation(observation, "live-fred-"+shortHash(series.SeriesID, 12), nonEmpty(series.Horizon, "1m"), 24*time.Hour)
}

// fetchNVDQueries collects NVD CVE matches for configured technology-risk keywords.
func (i *Ingestor) fetchNVDQueries(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.NVDQueries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, query := range cfg.NVDQueries {
		keyword := strings.TrimSpace(query.Keyword)
		if keyword == "" {
			continue
		}
		selection := i.selectCredential("nvd_cve", cfg.NVDAPIKeyEnv)
		values := url.Values{"keywordSearch": {keyword}, "resultsPerPage": {fmt.Sprint(boundedPositive(query.MaxResults, 20, 100))}}
		endpoint := queryURL(withPath(i.endpoints.NVDBaseURL, "/rest/json/cves/2.0"), values)
		var response nvdCVEResponse
		status, err := i.getJSONWithRequest(ctx, "nvd_cve", endpoint, &response, func(req *http.Request) {
			if selection != nil {
				req.Header.Set("apiKey", selection.Value)
			}
		})
		i.recordCredentialUse(selection, status)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := nvdForecastsFromResponse(query, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// nvdForecastsFromResponse converts NVD CVE records into technology-risk observations.
func nvdForecastsFromResponse(query config.ForecastingNVDQuery, response nvdCVEResponse, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, item := range response.Vulnerabilities {
		score, severity := nvdMaxScore(item.CVE.Metrics)
		if score < query.CVSSMin {
			continue
		}
		desc := nvdEnglishDescription(item.CVE.Descriptions)
		publishedAt := parseFlexibleTime(item.CVE.Published)
		probability := clamp01(score / 10.0)
		subject := nonEmpty(query.Name, query.Keyword)
		summary := fmt.Sprintf("NVD CVE match for %s: %s score %.1f severity %s. %s", subject, item.CVE.ID, score, severity, boundedString(desc, 500))
		observation := SourceObservation{Kind: "nvd_cve", Subject: subject, Title: "CVE risk watch: " + item.CVE.ID, Summary: summary, URL: "https://nvd.nist.gov/vuln/detail/" + url.PathEscape(item.CVE.ID), SourceName: "NVD", DedupKey: "nvd_cve:" + normalizeDedupeKey(item.CVE.ID), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(len(item.CVE.ID)+len(desc), 32, 0.82), Probability: &probability, Signals: []string{"technology_risk", "security", "cve", "nvd", "public_source"}, Provenance: Provenance{Adapter: "nvd_cve", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "nvd-cve-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-nvd-"+shortHash(item.CVE.ID, 12), nonEmpty(query.Horizon, "7d"), 12*time.Hour))
	}
	return observations, forecasts
}

// fetchReliefWebReports collects keyless ReliefWeb reports for humanitarian and crisis monitoring.
func (i *Ingestor) fetchReliefWebReports(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.ReliefWebQueries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, query := range cfg.ReliefWebQueries {
		values := url.Values{"appname": {"manax-agent-stack"}, "profile": {"list"}, "limit": {fmt.Sprint(boundedPositive(query.Limit, 20, 100))}, "fields[include][]": {"title", "body", "date", "url", "country", "disaster", "source"}}
		if strings.TrimSpace(query.Query) != "" {
			values.Set("query[value]", query.Query)
		}
		if strings.TrimSpace(query.Country) != "" {
			values.Set("filter[field]", "country.name")
			values.Set("filter[value]", query.Country)
		}
		endpoint := queryURL(withPath(i.endpoints.ReliefWebBaseURL, "/v1/reports"), values)
		var response reliefWebResponse
		status, err := i.getJSON(ctx, "reliefweb_reports", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := reliefWebForecastsFromResponse(query, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// reliefWebForecastsFromResponse converts ReliefWeb reports into humanitarian-signal observations.
func reliefWebForecastsFromResponse(query config.ForecastingReliefWebQuery, response reliefWebResponse, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, item := range response.Data {
		title := strings.TrimSpace(item.Fields.Title)
		if title == "" {
			continue
		}
		subject := nonEmpty(query.Name, nonEmpty(firstReliefWebName(item.Fields.Country), query.Query))
		publishedAt := parseFlexibleTime(nonEmpty(item.Fields.Date.Original, item.Fields.Date.Created))
		probability := clamp01(float64(response.TotalCount) / 100.0)
		summary := fmt.Sprintf("ReliefWeb report for %s: %s. Source=%s disaster=%s. Query hit count is used as an urgency proxy, not as a direct probability of escalation.", subject, title, firstReliefWebName(item.Fields.Source), firstReliefWebName(item.Fields.Disaster))
		observation := SourceObservation{Kind: "reliefweb_reports", Subject: subject, Title: "Humanitarian signal: " + title, Summary: summary, URL: nonEmpty(item.Fields.URL, item.Href), SourceName: "ReliefWeb", DedupKey: "reliefweb_reports:" + normalizeDedupeKey(nonEmpty(item.ID, title)), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 14*24*time.Hour, 0.78), Probability: &probability, Signals: []string{"humanitarian", "crisis", "reliefweb", "public_source"}, Provenance: Provenance{Adapter: "reliefweb_reports", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "reliefweb-reports-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-reliefweb-"+shortHash(observation.DedupKey, 12), nonEmpty(query.Horizon, "72h"), 12*time.Hour))
	}
	return observations, forecasts
}

// fetchArxivQueries collects arXiv Atom search results for research and technology-release monitoring.
func (i *Ingestor) fetchArxivQueries(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.ArxivQueries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, query := range cfg.ArxivQueries {
		if strings.TrimSpace(query.SearchQuery) == "" {
			continue
		}
		endpoint := queryURL(withPath(i.endpoints.ArxivBaseURL, "/api/query"), url.Values{"search_query": {query.SearchQuery}, "sortBy": {"submittedDate"}, "sortOrder": {"descending"}, "max_results": {fmt.Sprint(boundedPositive(query.MaxResults, 10, 50))}})
		var response arxivFeed
		status, err := i.getXML(ctx, "arxiv_research", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := arxivForecastsFromFeed(query, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// arxivForecastsFromFeed converts arXiv Atom entries into research-trend observations.
func arxivForecastsFromFeed(query config.ForecastingArxivQuery, response arxivFeed, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	for _, entry := range response.Entries {
		title := compactWhitespace(entry.Title)
		if title == "" {
			continue
		}
		publishedAt := parseFlexibleTime(entry.Published)
		probability := clamp01(float64(len(response.Entries)) / 20.0)
		subject := nonEmpty(query.Name, query.SearchQuery)
		summary := fmt.Sprintf("arXiv research trend for %s: %s. Entry count is used as a research-activity signal, not as evidence that a technology is production-ready.", subject, title)
		observation := SourceObservation{Kind: "arxiv_research", Subject: subject, Title: "Research trend: " + title, Summary: summary, URL: strings.TrimSpace(entry.ID), SourceName: "arXiv", DedupKey: "arxiv_research:" + normalizeDedupeKey(nonEmpty(entry.ID, title)), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 30*24*time.Hour, 0.70), Probability: &probability, Signals: []string{"research", "technology", "arxiv", "public_source"}, Provenance: Provenance{Adapter: "arxiv_research", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "arxiv-atom-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-arxiv-"+shortHash(observation.DedupKey, 12), nonEmpty(query.Horizon, "7d"), 24*time.Hour))
	}
	return observations, forecasts
}

// getXML executes a bounded GET request and decodes an XML response with source retry/backoff tracking.
func (i *Ingestor) getXML(ctx context.Context, source string, endpoint string, target any) (int, error) {
	source = normalizeToken(source, 64)
	policy := i.policyForSource(source)
	if err := i.waitForSourceWindow(ctx, source, policy); err != nil {
		return 0, err
	}
	attempts := policy.MaxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	var lastStatus int
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		status, retryAfter, err := i.getXMLAttempt(ctx, source, endpoint, target)
		lastStatus = status
		if err == nil {
			i.recordSourceSuccess(source, status)
			return status, nil
		}
		lastErr = err
		if !retryableStatus(status) || attempt == attempts {
			i.recordSourceFailure(source, status, err, retryAfter, policy)
			break
		}
		delay := boundedRetryDelay(retryAfter, policy, attempt)
		i.recordSourceFailure(source, status, err, delay, policy)
		select {
		case <-ctx.Done():
			return lastStatus, ctx.Err()
		case <-time.After(delay):
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("source request failed")
	}
	return lastStatus, lastErr
}

// getXMLAttempt performs one authenticated HTTP GET attempt and decodes XML.
func (i *Ingestor) getXMLAttempt(ctx context.Context, source string, endpoint string, target any) (int, time.Duration, error) {
	cfg := i.activeConfig()
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.HTTPTimeoutSeconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Accept", "application/atom+xml, application/xml, text/xml")
	req.Header.Set("User-Agent", "Manax-AgentStack-LiveForecasting/1.1")
	now := time.Now().UTC()
	i.updateLastRequest(source, now)
	resp, err := i.client.Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	retryAfter := parseRetryAfter(resp.Header, now)
	i.captureRateLimitHeaders(source, resp.Header, now)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, retryAfter, fmt.Errorf("GET %s returned HTTP %d", sanitizeEndpoint(endpoint), resp.StatusCode)
	}
	decoder := xml.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	if err := decoder.Decode(target); err != nil {
		return resp.StatusCode, retryAfter, err
	}
	return resp.StatusCode, retryAfter, nil
}

// resolveSourceURL combines a base URL with either an absolute source URL or provider-relative path.
func resolveSourceURL(baseURL string, pathOrURL string) string {
	pathOrURL = strings.TrimSpace(pathOrURL)
	if strings.HasPrefix(pathOrURL, "https://") || strings.HasPrefix(pathOrURL, "http://") {
		return pathOrURL
	}
	if pathOrURL == "" {
		return baseURL
	}
	return withPath(baseURL, pathOrURL)
}

// unixMillisPtr converts positive Unix milliseconds to a UTC time pointer.
func unixMillisPtr(value int64) *time.Time {
	if value <= 0 {
		return nil
	}
	parsed := time.UnixMilli(value).UTC()
	return &parsed
}

// boundedPositive returns a positive config value capped for request-size safety.
func boundedPositive(value int, fallback int, ceiling int) int {
	if value <= 0 {
		value = fallback
	}
	if ceiling > 0 && value > ceiling {
		return ceiling
	}
	return value
}

// nwsProbability maps NWS qualitative severity labels to a bounded watch-priority probability.
func nwsProbability(severity string, urgency string, certainty string) float64 {
	score := 0.25
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "extreme":
		score += 0.45
	case "severe":
		score += 0.35
	case "moderate":
		score += 0.20
	case "minor":
		score += 0.10
	}
	switch strings.ToLower(strings.TrimSpace(urgency)) {
	case "immediate":
		score += 0.15
	case "expected":
		score += 0.10
	}
	switch strings.ToLower(strings.TrimSpace(certainty)) {
	case "observed":
		score += 0.10
	case "likely":
		score += 0.08
	}
	return clamp01(score)
}

// nvdMaxScore returns the maximum available CVSS score and severity label from an NVD metrics object.
func nvdMaxScore(metrics nvdMetrics) (float64, string) {
	maxScore := 0.0
	severity := "unknown"
	consider := func(metric nvdCVSSMetric) {
		if metric.CVSSData.BaseScore > maxScore {
			maxScore = metric.CVSSData.BaseScore
			severity = nonEmpty(metric.BaseSeverity, metric.CVSSData.BaseSeverity)
		}
	}
	for _, metric := range metrics.CVSSMetricV31 {
		consider(metric)
	}
	for _, metric := range metrics.CVSSMetricV30 {
		consider(metric)
	}
	for _, metric := range metrics.CVSSMetricV2 {
		consider(metric)
	}
	return maxScore, severity
}

// nvdEnglishDescription returns the first English CVE description, falling back to any description.
func nvdEnglishDescription(descriptions []nvdDescription) string {
	for _, description := range descriptions {
		if strings.EqualFold(description.Lang, "en") {
			return description.Value
		}
	}
	if len(descriptions) > 0 {
		return descriptions[0].Value
	}
	return ""
}

// firstReliefWebName returns the first named field value from a ReliefWeb array.
func firstReliefWebName(values []reliefWebNamedField) string {
	for _, value := range values {
		if strings.TrimSpace(value.Name) != "" {
			return strings.TrimSpace(value.Name)
		}
	}
	return ""
}

// compactWhitespace collapses provider strings that contain Atom or HTML-style line wrapping.
func compactWhitespace(value string) string {
	return strings.Join(strings.Fields(value), " ")
}
