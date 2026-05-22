package forecasting

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestValidateStructuredFeedRejectsPrivateDNS verifies that hostnames resolving to private IPs are blocked.
func TestValidateStructuredFeedRejectsPrivateDNS(t *testing.T) {
	feed := config.ForecastingStructuredFeed{Name: "internal", URL: "https://metadata.example.local/feed.json"}
	cfg := config.ForecastingConfig{StructuredFeedAllowedHosts: []string{"metadata.example.local"}}
	result := validateStructuredFeed(feed, cfg, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	})
	if result.OK {
		t.Fatalf("expected private DNS answer to be rejected: %+v", result)
	}
	if len(result.Errors) == 0 {
		t.Fatalf("expected blocking validation error")
	}
}

// TestValidateStructuredFeedAllowsPublicDNS verifies that public DNS answers are retained for operator diagnostics.
func TestValidateStructuredFeedAllowsPublicDNS(t *testing.T) {
	feed := config.ForecastingStructuredFeed{Name: "public", URL: "https://api.example.com/feed.json"}
	cfg := config.ForecastingConfig{StructuredFeedAllowedHosts: []string{"api.example.com"}}
	result := validateStructuredFeed(feed, cfg, func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}, nil
	})
	if !result.OK {
		t.Fatalf("expected public DNS answer to be accepted: %+v", result)
	}
	if len(result.ResolvedIPs) != 1 || result.ResolvedIPs[0] != "93.184.216.34" {
		t.Fatalf("unexpected resolved IP diagnostics: %+v", result.ResolvedIPs)
	}
}

// TestPublicSourceForecastConversions verifies representative layer25 source normalizers without using the network.
func TestPublicSourceForecastConversions(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	earthquakeObservations, earthquakeForecasts := usgsForecastsFromResponse(config.ForecastingUSGSEarthquakeFeed{Name: "major quakes", MinMagnitude: 4.5, MaxItems: 5}, usgsEarthquakeResponse{Features: []usgsEarthquakeFeature{{ID: "us1000", Properties: usgsEarthquakeProperties{Magnitude: 5.6, Place: "10 km S of Example", Time: now.Add(-time.Hour).UnixMilli(), URL: "https://earthquake.example/event/us1000", Title: "M 5.6 - Example"}}}}, "https://earthquake.usgs.gov/feed.geojson", 200, now)
	if len(earthquakeObservations) != 1 || len(earthquakeForecasts) != 1 {
		t.Fatalf("expected one earthquake observation and forecast")
	}
	if earthquakeObservations[0].Kind != "usgs_earthquake" || earthquakeObservations[0].Probability == nil {
		t.Fatalf("unexpected earthquake observation: %+v", earthquakeObservations[0])
	}

	nwsObservations, nwsForecasts := nwsForecastsFromResponse(config.ForecastingNWSAlertRegion{Area: "CA", Name: "California", MaxItems: 5}, nwsAlertsResponse{Features: []nwsAlertFeature{{ID: "https://api.weather.gov/alerts/1", Properties: nwsAlertProperties{Event: "Flood Warning", Severity: "Severe", Urgency: "Immediate", Certainty: "Likely", Headline: "Flood Warning", Effective: now.Format(time.RFC3339)}}}}, "https://api.weather.gov/alerts/active?area=CA", 200, now)
	if len(nwsObservations) != 1 || len(nwsForecasts) != 1 {
		t.Fatalf("expected one NWS observation and forecast")
	}
	if nwsObservations[0].Probability == nil || *nwsObservations[0].Probability < 0.7 {
		t.Fatalf("expected high alert probability, got %+v", nwsObservations[0].Probability)
	}

	wbObservation, wbForecast := worldBankForecastFromRows(config.ForecastingWorldBankIndicator{Country: "US", Indicator: "NY.GDP.MKTP.KD.ZG", Name: "US GDP growth"}, worldBankIndicatorResponse{{Indicator: worldBankNamedValue{ID: "NY.GDP.MKTP.KD.ZG", Value: "GDP growth"}, Country: worldBankNamedValue{ID: "US", Value: "United States"}, Date: "2025", Value: floatPtr(2.3)}}, "https://api.worldbank.org/v2/country/US/indicator/NY.GDP.MKTP.KD.ZG", 200, now)
	if wbObservation.Kind != "worldbank_indicator" || wbForecast.ID == "" {
		t.Fatalf("unexpected World Bank conversion: %+v %+v", wbObservation, wbForecast)
	}

	nvdObservations, nvdForecasts := nvdForecastsFromResponse(config.ForecastingNVDQuery{Name: "OpenSSL", Keyword: "OpenSSL", CVSSMin: 7}, nvdCVEResponse{Vulnerabilities: []nvdVulnerability{{CVE: nvdCVE{ID: "CVE-2026-0001", Published: now.Format(time.RFC3339), Descriptions: []nvdDescription{{Lang: "en", Value: "Example OpenSSL vulnerability."}}, Metrics: nvdMetrics{CVSSMetricV31: []nvdCVSSMetric{{CVSSData: nvdCVSSData{BaseScore: 9.8, BaseSeverity: "CRITICAL"}}}}}}}}, "https://services.nvd.nist.gov/rest/json/cves/2.0", 200, now)
	if len(nvdObservations) != 1 || len(nvdForecasts) != 1 {
		t.Fatalf("expected one NVD observation and forecast")
	}
	if nvdObservations[0].Probability == nil || *nvdObservations[0].Probability < 0.9 {
		t.Fatalf("expected CVSS-derived high probability")
	}
}

// TestLayer25PresetsMerge verifies that new runtime watch categories merge into the effective forecasting config.
func TestLayer25PresetsMerge(t *testing.T) {
	presets := newWatchPresets()
	presets.USGSEarthquakeFeeds = []config.ForecastingUSGSEarthquakeFeed{{Name: "M4.5", FeedPath: "/earthquakes/feed/v1.0/summary/4.5_day.geojson"}}
	presets.NWSAlertRegions = []config.ForecastingNWSAlertRegion{{Area: "CA"}}
	presets.WorldBankIndicators = []config.ForecastingWorldBankIndicator{{Country: "US", Indicator: "NY.GDP.MKTP.KD.ZG"}}
	presets.BLSSeries = []config.ForecastingBLSSeries{{SeriesID: "LNS14000000"}}
	presets.FREDSeries = []config.ForecastingFREDSeries{{SeriesID: "UNRATE"}}
	presets.NVDQueries = []config.ForecastingNVDQuery{{Name: "OpenSSL", Keyword: "OpenSSL"}}
	presets.ReliefWebQueries = []config.ForecastingReliefWebQuery{{Name: "Sudan", Query: "conflict"}}
	presets.ArxivQueries = []config.ForecastingArxivQuery{{Name: "LLM agents", SearchQuery: "all:LLM agents"}}
	counts := presets.Counts()
	if counts.USGSEarthquakeFeeds != 1 || counts.NWSAlertRegions != 1 || counts.WorldBankIndicators != 1 || counts.BLSSeries != 1 || counts.FREDSeries != 1 || counts.NVDQueries != 1 || counts.ReliefWebQueries != 1 || counts.ArxivQueries != 1 {
		t.Fatalf("unexpected counts: %+v", counts)
	}
}

// TestStructuredFeedPreviewFetchesLiveSample verifies live payload sampling and dot-path diagnostics.
func TestStructuredFeedPreviewFetchesLiveSample(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"items":[{"title":"Risk alert","summary":"Synthetic risk signal","subject":"Example region","url":"https://example.com/evidence","probability":0.7,"confidence":0.8,"api_key":"secret"}]}`))
	}))
	defer server.Close()
	cfg := config.ForecastingConfig{Enabled: true, HTTPTimeoutSeconds: 3, AllowPrivateStructuredFeedHosts: true}
	cfg.Normalize()
	ingestor := NewIngestor(cfg, nil, server.Client(), SourceEndpoints{})
	preview, err := ingestor.PreviewStructuredFeed(context.Background(), config.ForecastingStructuredFeed{
		Name:            "risk",
		Kind:            "geopolitical_risk_feed",
		URL:             server.URL,
		ItemsPath:       "items",
		TitlePath:       "title",
		SummaryPath:     "summary",
		SubjectPath:     "subject",
		URLPath:         "url",
		ProbabilityPath: "probability",
		ConfidencePath:  "confidence",
	})
	if err != nil {
		t.Fatalf("preview failed: %v", err)
	}
	if !preview.Validation.OK || preview.ItemCount != 1 || preview.NormalizedCount != 1 {
		t.Fatalf("unexpected preview summary: %+v", preview)
	}
	if preview.SampleObservation == nil || preview.SampleForecast == nil {
		t.Fatalf("expected normalized sample observation and forecast: %+v", preview)
	}
	foundProbability := false
	for _, check := range preview.PathChecks {
		if check.Field == "probabilityPath" && check.Found && check.ValueKind == "number" {
			foundProbability = true
		}
	}
	if !foundProbability {
		t.Fatalf("expected probability path diagnostic: %+v", preview.PathChecks)
	}
	sample, ok := preview.SamplePayload.(map[string]any)
	if !ok || sample["api_key"] != "[redacted]" {
		t.Fatalf("expected redacted sample payload: %+v", preview.SamplePayload)
	}
}

// TestSanitizeEndpointRedactsLayer25Credentials verifies that query-string API keys never reach provenance.
func TestSanitizeEndpointRedactsLayer25Credentials(t *testing.T) {
	sanitized := sanitizeEndpoint("https://example.com/feed?registrationkey=bls&appid=openweather&apiKey=mixed&safe=1")
	if sanitized != "https://example.com/feed?safe=1" {
		t.Fatalf("unexpected sanitized endpoint: %s", sanitized)
	}
}

// floatPtr returns a pointer to a float literal for test fixture construction.
func floatPtr(value float64) *float64 {
	return &value
}
