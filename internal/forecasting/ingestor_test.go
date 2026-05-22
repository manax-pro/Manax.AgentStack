package forecasting

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// TestRunOnceNormalizesDeduplicatesAndUpsertsForecasts verifies end-to-end source ingestion without public network calls.
func TestRunOnceNormalizesDeduplicatesAndUpsertsForecasts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		switch {
		case request.URL.Path == "/v1/forecast":
			_, _ = writer.Write([]byte(`{"hourly":{"time":["2026-05-19T00:00","2026-05-19T01:00"],"temperature_2m":[12.5,15.0],"precipitation_probability":[20,80],"wind_speed_10m":[10,48]}}`))
		case request.URL.Path == "/api/v3/simple/price":
			_, _ = writer.Write([]byte(`{"bitcoin":{"usd":100000,"usd_24h_change":6.5,"last_updated_at":1770000000}}`))
		case request.URL.Path == "/repos/golang/go/releases/latest":
			_, _ = writer.Write([]byte(`{"tag_name":"go1.26.0","name":"Go 1.26","html_url":"https://github.com/golang/go/releases/tag/go1.26.0","published_at":"2026-05-19T10:00:00Z","prerelease":false}`))
		case request.URL.Path == "/api/v2/doc/doc":
			_, _ = writer.Write([]byte(`{"articles":[{"title":"Border conflict escalates","url":"https://example.test/a","domain":"example.test","sourcecountry":"US","seendate":"20260519110000"}]}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	workspacePath := filepath.Join(t.TempDir(), "assistant-workspace.json")
	store, err := assistant.NewStore(workspacePath, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	statePath := filepath.Join(t.TempDir(), "forecasting-state.json")
	cfg := config.ForecastingConfig{
		Enabled:                true,
		StateFile:              statePath,
		RefreshIntervalSeconds: 60,
		HTTPTimeoutSeconds:     2,
		MaxObservations:        100,
		WeatherLocations:       []config.ForecastingWeatherLocation{{ID: "test-city", Name: "Test City", Latitude: 1, Longitude: 2, Timezone: "UTC"}},
		CryptoAssets:           []config.ForecastingCryptoAsset{{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"}},
		GitHubRepositories:     []config.ForecastingGitHubRepository{{Owner: "golang", Name: "go"}},
		GDELTQueries:           []config.ForecastingGDELTQuery{{Name: "conflict escalation", Query: "war OR conflict", Horizon: "72h", MaxRecords: 20}},
	}
	ingestor := NewIngestor(cfg, store, server.Client(), SourceEndpoints{WeatherBaseURL: server.URL, CoinGeckoBaseURL: server.URL, GitHubBaseURL: server.URL, GDELTBaseURL: server.URL})

	report, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce failed: %v report=%+v", err, report)
	}
	if report.ObservationCount != 4 || report.NewObservationCount != 4 || report.ForecastUpsertCount != 4 {
		t.Fatalf("unexpected first report: %+v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Forecasts) != 4 {
		t.Fatalf("expected 4 live forecasts, got %d: %#v", len(snapshot.Forecasts), snapshot.Forecasts)
	}
	for _, forecast := range snapshot.Forecasts {
		if forecast.Origin != "live_ingestion" || forecast.DedupeKey == "" || forecast.EvidenceFingerprint == "" || forecast.LastObservedAt == nil || forecast.NextReviewAt == nil {
			t.Fatalf("forecast missing live provenance fields: %#v", forecast)
		}
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatalf("state file missing: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("forecasting state file must be private, got %04o", mode)
	}

	secondReport, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("second RunOnce failed: %v report=%+v", err, secondReport)
	}
	if secondReport.NewObservationCount != 0 || secondReport.UpdatedObservationCount != 4 {
		t.Fatalf("deduplication did not refresh existing observations: %+v", secondReport)
	}
}

// TestStatusCopiesLastReport verifies status callers cannot mutate the ingestor's retained report pointer.
func TestStatusCopiesLastReport(t *testing.T) {
	store, err := assistant.NewStore(filepath.Join(t.TempDir(), "assistant.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cfg := config.ForecastingConfig{Enabled: true, StateFile: filepath.Join(t.TempDir(), "state.json"), RefreshIntervalSeconds: 60, HTTPTimeoutSeconds: 1, MaxObservations: 100}
	ingestor := NewIngestor(cfg, store, &http.Client{Timeout: time.Second}, SourceEndpoints{})
	report, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce without sources should not fail: %v", err)
	}
	if report.ObservationCount != 0 {
		t.Fatalf("unexpected report for empty source config: %+v", report)
	}
	status := ingestor.Status()
	if status.LastReport == nil {
		t.Fatal("expected status to include the last report")
	}
	status.LastReport.StateFile = "mutated"
	if strings.Contains(ingestor.Status().LastReport.StateFile, "mutated") {
		t.Fatal("status exposed mutable last report pointer")
	}
}

// TestRetryPolicyRetriesTransientUpstreamFailure verifies that source-specific retry policy can recover from a transient 5xx response.
func TestRetryPolicyRetriesTransientUpstreamFailure(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		writer.Header().Set("Content-Type", "application/json")
		if requests == 1 {
			http.Error(writer, "temporary", http.StatusInternalServerError)
			return
		}
		_, _ = writer.Write([]byte(`{"bitcoin":{"usd":100000,"usd_24h_change":4.0,"last_updated_at":1770000000}}`))
	}))
	defer server.Close()

	store, err := assistant.NewStore(filepath.Join(t.TempDir(), "assistant.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cfg := config.ForecastingConfig{
		Enabled:                true,
		StateFile:              filepath.Join(t.TempDir(), "state.json"),
		RefreshIntervalSeconds: 60,
		HTTPTimeoutSeconds:     2,
		MaxObservations:        100,
		CryptoAssets:           []config.ForecastingCryptoAsset{{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"}},
		SourcePolicies:         []config.ForecastingSourcePolicy{{Source: "crypto", MinIntervalSeconds: 1, MaxAttempts: 2, BaseBackoffMillis: 1, MaxBackoffSeconds: 1}},
	}
	cfg.Normalize()
	ingestor := NewIngestor(cfg, store, server.Client(), SourceEndpoints{CoinGeckoBaseURL: server.URL})

	report, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce should recover from retryable 500: %v report=%+v", err, report)
	}
	if requests != 2 {
		t.Fatalf("expected exactly 2 upstream attempts, got %d", requests)
	}
	if report.ForecastUpsertCount != 1 {
		t.Fatalf("expected one forecast after retry, got %+v", report)
	}
	health := ingestor.Status().SourceHealth["crypto"]
	if health.ConsecutiveFailures != 0 || health.LastHTTPStatus != http.StatusOK {
		t.Fatalf("source health did not reset after success: %+v", health)
	}
}

// TestCalibrationAdjustsObservationScores verifies that empirical calibration buckets alter matching observations and forecasts.
func TestCalibrationAdjustsObservationScores(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"bitcoin":{"usd":100000,"usd_24h_change":6.0,"last_updated_at":1770000000}}`))
	}))
	defer server.Close()

	dir := t.TempDir()
	calibrationPath := filepath.Join(dir, "calibration.json")
	if err := os.WriteFile(calibrationPath, []byte(`{"version":1,"buckets":[{"source_kind":"crypto","signal":"volatility","sample_count":100,"predicted_mean":0.40,"observed_frequency":0.90,"confidence_multiplier":0.50}]}`), 0o600); err != nil {
		t.Fatalf("write calibration: %v", err)
	}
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
		Calibration:            config.ForecastingCalibrationConfig{Enabled: true, File: calibrationPath, MinSamples: 20},
		CryptoAssets:           []config.ForecastingCryptoAsset{{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"}},
		SourcePolicies:         []config.ForecastingSourcePolicy{{Source: "crypto", MinIntervalSeconds: 1, MaxAttempts: 1, BaseBackoffMillis: 1, MaxBackoffSeconds: 1}},
	}
	cfg.Normalize()
	ingestor := NewIngestor(cfg, store, server.Client(), SourceEndpoints{CoinGeckoBaseURL: server.URL})

	report, err := ingestor.RunOnce(context.Background())
	if err != nil {
		t.Fatalf("RunOnce failed: %v report=%+v", err, report)
	}
	if report.CalibrationAppliedCount != 1 {
		t.Fatalf("expected calibration to apply once, got %+v", report)
	}
	snapshot, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if len(snapshot.Forecasts) != 1 || snapshot.Forecasts[0].Probability == nil {
		t.Fatalf("missing calibrated forecast: %#v", snapshot.Forecasts)
	}
	if *snapshot.Forecasts[0].Probability <= 0.40 {
		t.Fatalf("expected calibrated probability above raw 0.40, got %#v", snapshot.Forecasts[0].Probability)
	}
	if !strings.Contains(strings.Join(snapshot.Forecasts[0].Signals, ","), "calibrated") {
		t.Fatalf("expected calibrated signal, got %#v", snapshot.Forecasts[0].Signals)
	}
}

// TestWatchPresetsMergeIntoEffectiveConfig verifies that Web UI presets extend source lists without modifying static config.
func TestWatchPresetsMergeIntoEffectiveConfig(t *testing.T) {
	dir := t.TempDir()
	presetsPath := filepath.Join(dir, "presets.json")
	presets := WatchPresets{CryptoAssets: []config.ForecastingCryptoAsset{{ID: "ethereum", Symbol: "ETH", VSCurrency: "usd"}}}
	if err := SaveWatchPresets(presetsPath, presets); err != nil {
		t.Fatalf("SaveWatchPresets failed: %v", err)
	}
	store, err := assistant.NewStore(filepath.Join(dir, "assistant.json"), 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	cfg := config.ForecastingConfig{Enabled: true, StateFile: filepath.Join(dir, "state.json"), PresetsFile: presetsPath, RefreshIntervalSeconds: 60, HTTPTimeoutSeconds: 1, MaxObservations: 100, CryptoAssets: []config.ForecastingCryptoAsset{{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"}}}
	cfg.Normalize()
	ingestor := NewIngestor(cfg, store, &http.Client{Timeout: time.Second}, SourceEndpoints{})
	effective := ingestor.effectiveConfig()
	if len(effective.CryptoAssets) != 2 {
		t.Fatalf("expected static plus preset crypto assets, got %#v", effective.CryptoAssets)
	}
	status := ingestor.Status()
	if status.PresetCounts.CryptoAssets != 1 {
		t.Fatalf("expected one preset crypto asset in status, got %+v", status.PresetCounts)
	}
}

// TestBuildClusterReportsDetectsDisagreement verifies cross-source disagreement diagnostics on overlapping subjects.
func TestBuildClusterReportsDetectsDisagreement(t *testing.T) {
	low := 0.1
	high := 0.9
	reports := BuildClusterReports([]SourceObservation{
		{Kind: "weather", Subject: "moldova", Confidence: 0.40, Probability: &low},
		{Kind: "gdelt_news", Subject: "moldova", Confidence: 0.90, Probability: &high},
	})
	if len(reports) != 1 || !reports[0].Disagreement {
		t.Fatalf("expected one disagreement cluster, got %#v", reports)
	}
}
