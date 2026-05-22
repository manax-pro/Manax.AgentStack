package forecasting

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// TestOutcomeFileBuildsEmpiricalCalibrationBuckets verifies that labeled outcomes can become calibration buckets without a manually authored bucket file.
func TestOutcomeFileBuildsEmpiricalCalibrationBuckets(t *testing.T) {
	dir := t.TempDir()
	outcomesPath := filepath.Join(dir, "outcomes.json")
	dataset := OutcomeDataset{Records: []OutcomeRecord{
		{ID: "a", SourceKind: "structured_feed", Signal: "conflict", PredictedProbability: 0.20, PredictedConfidence: 0.80, Happened: true, ObservedAt: time.Now().UTC()},
		{ID: "b", SourceKind: "structured_feed", Signal: "conflict", PredictedProbability: 0.30, PredictedConfidence: 0.70, Happened: true, ObservedAt: time.Now().UTC()},
	}}
	if err := SaveOutcomeDataset(outcomesPath, dataset); err != nil {
		t.Fatalf("SaveOutcomeDataset failed: %v", err)
	}
	calibrator := LoadCalibrator(config.ForecastingCalibrationConfig{Enabled: true, OutcomesFile: outcomesPath, AutoBuildFromOutcomes: true, OutcomeMinSamples: 2, MinSamples: 2})
	probability := 0.25
	observation := SourceObservation{Kind: "structured_feed", Subject: "test", Title: "test", Summary: "test", Confidence: 0.80, Probability: &probability, Signals: []string{"conflict"}}
	calibrated, applied := calibrator.Apply(observation)
	if !applied {
		t.Fatal("expected outcome-derived calibration bucket to apply")
	}
	if calibrated.Probability == nil || *calibrated.Probability <= probability {
		t.Fatalf("expected calibrated probability to increase, got %#v", calibrated.Probability)
	}
}

// TestEntityResolutionCanonicalizesDedupeKeys verifies alias-based canonicalization before clustering and forecast persistence.
func TestEntityResolutionCanonicalizesDedupeKeys(t *testing.T) {
	dir := t.TempDir()
	aliasesPath := filepath.Join(dir, "aliases.json")
	if err := SaveEntityAliasDocument(aliasesPath, EntityAliasDocument{Aliases: []config.ForecastingEntityAlias{{Canonical: "Moldova Government", Aliases: []string{"Republic of Moldova cabinet", "Moldovan government"}, Tags: []string{"politics"}}}}); err != nil {
		t.Fatalf("SaveEntityAliasDocument failed: %v", err)
	}
	store, err := assistant.NewStore(filepath.Join(dir, "assistant.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	ingestor := NewIngestor(config.ForecastingConfig{Enabled: true, EntityAliasesFile: aliasesPath, StateFile: filepath.Join(dir, "state.json")}, store, &http.Client{Timeout: time.Second}, SourceEndpoints{})
	observations := ingestor.applyEntityResolution([]SourceObservation{{Kind: "gdelt_news", Subject: "Republic of Moldova cabinet", Title: "Crisis watch", DedupKey: "gdelt_news:republic-of-moldova-cabinet", Fingerprint: "abc", Signals: []string{"government"}}})
	if len(observations) != 1 {
		t.Fatalf("expected one observation, got %d", len(observations))
	}
	if observations[0].Subject != "Moldova Government" || observations[0].DedupKey != "gdelt_news:moldova-government" {
		t.Fatalf("entity resolution did not canonicalize subject and dedupe key: %#v", observations[0])
	}
	joined := strings.Join(observations[0].Signals, ",")
	if !strings.Contains(joined, "entity_resolved") || !strings.Contains(joined, "politics") {
		t.Fatalf("entity resolution did not preserve diagnostic tags: %#v", observations[0].Signals)
	}
}

// TestStructuredFeedAdapterNormalizesCommercialPayload verifies the generic JSON adapter used for keyed commercial feeds.
func TestStructuredFeedAdapterNormalizesCommercialPayload(t *testing.T) {
	payload := map[string]any{"data": map[string]any{"events": []any{map[string]any{"title": "Cabinet risk rises", "summary": "A structured provider reports elevated cabinet instability.", "country": "Moldova", "url": "https://provider.example/e1", "probability": 0.72, "confidence": 0.88, "published_at": "2026-05-19T12:00:00Z"}}}}
	feed := config.ForecastingStructuredFeed{Name: "Provider", Kind: "geopolitical_risk_feed", ItemsPath: "data.events", TitlePath: "title", SummaryPath: "summary", SubjectPath: "country", URLPath: "url", ProbabilityPath: "probability", ConfidencePath: "confidence", PublishedAtPath: "published_at", Signals: []string{"government"}, Horizon: "7 days"}
	observations, forecasts := structuredForecastsFromPayload(feed, payload, http.StatusOK, time.Date(2026, 5, 19, 12, 1, 0, 0, time.UTC))
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("expected one normalized item, got observations=%d forecasts=%d", len(observations), len(forecasts))
	}
	if observations[0].Kind != "geopolitical_risk_feed" || observations[0].Subject != "Moldova" || observations[0].Probability == nil || *observations[0].Probability != 0.72 {
		t.Fatalf("unexpected normalized observation: %#v", observations[0])
	}
	if observations[0].Provenance.HTTPStatus != http.StatusOK || observations[0].Provenance.NormalizerVersion == "" {
		t.Fatalf("missing provenance: %#v", observations[0].Provenance)
	}
}

// TestOpenWeatherAndAlphaVantageAdaptersUseKeyedEndpoints verifies keyed adapters against local HTTP servers without leaking keys into provenance.
func TestOpenWeatherAndAlphaVantageAdaptersUseKeyedEndpoints(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch request.URL.Path {
		case "/data/3.0/onecall":
			if request.URL.Query().Get("appid") != "secret-weather" {
				http.Error(writer, "missing weather key", http.StatusUnauthorized)
				return
			}
			_, _ = writer.Write([]byte(`{"alerts":[{"sender_name":"met office","event":"Wind warning","start":1770000000,"end":1770003600,"description":"Strong wind warning"}]}`))
		case "/query":
			if request.URL.Query().Get("apikey") != "secret-market" {
				http.Error(writer, "missing market key", http.StatusUnauthorized)
				return
			}
			_, _ = writer.Write([]byte(`{"Global Quote":{"01. symbol":"MSFT","05. price":"400.12","10. change percent":"2.50%"}}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	t.Setenv("OPENWEATHER_TEST_KEY", "secret-weather")
	t.Setenv("ALPHAVANTAGE_TEST_KEY", "secret-market")
	dir := t.TempDir()
	store, err := assistant.NewStore(filepath.Join(dir, "assistant.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cfg := config.ForecastingConfig{
		Enabled:                true,
		StateFile:              filepath.Join(dir, "state.json"),
		RefreshIntervalSeconds: 60,
		HTTPTimeoutSeconds:     2,
		MaxObservations:        100,
		OpenWeatherAPIKeyEnv:   "OPENWEATHER_TEST_KEY",
		AlphaVantageAPIKeyEnv:  "ALPHAVANTAGE_TEST_KEY",
		WeatherAlertLocations:  []config.ForecastingWeatherAlertLocation{{Name: "Test Alerts", Latitude: 47.0, Longitude: 28.0, Language: "en"}},
		MarketSymbols:          []config.ForecastingMarketSymbol{{Symbol: "MSFT", Name: "Microsoft"}},
		SourcePolicies: []config.ForecastingSourcePolicy{
			{Source: "openweather_alerts", MinIntervalSeconds: 1, MaxAttempts: 1, BaseBackoffMillis: 1, MaxBackoffSeconds: 1},
			{Source: "alphavantage_market", MinIntervalSeconds: 1, MaxAttempts: 1, BaseBackoffMillis: 1, MaxBackoffSeconds: 1},
		},
	}
	cfg.Normalize()
	ingestor := NewIngestor(cfg, store, server.Client(), SourceEndpoints{OpenWeatherBaseURL: server.URL, AlphaVantageBaseURL: server.URL})
	report, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce failed: %v report=%+v", err, report)
	}
	if report.ForecastUpsertCount != 2 {
		t.Fatalf("expected two keyed forecasts, got %+v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	for _, forecast := range snapshot.Forecasts {
		for _, source := range forecast.Sources {
			if strings.Contains(source.URL, "secret-weather") || strings.Contains(source.URL, "secret-market") {
				t.Fatalf("secret leaked into forecast source URL: %#v", source.URL)
			}
		}
	}
}
