package manaxui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/forecasting"
)

// TestTailJSONLinesReturnsBoundedDecodedTail verifies the log viewer API reads only the requested recent JSONL records.
func TestTailJSONLinesReturnsBoundedDecodedTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit-events.jsonl")
	content := strings.Join([]string{
		`{"type":"first","sequence":1}`,
		`{"type":"second","sequence":2}`,
		`not-json`,
		`{"type":"fourth","sequence":4}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write log failed: %v", err)
	}
	events, err := TailJSONLines(path, 2)
	if err != nil {
		t.Fatalf("TailJSONLines failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 events, got %d", len(events))
	}
	if events[0]["type"] != "unparsed_log_line" || events[1]["type"] != "fourth" {
		t.Fatalf("unexpected tail events: %#v", events)
	}
}

// TestLogsAPIRequiresAuthentication verifies Manax-owned log endpoints are not exposed before sign-in or API-key authentication.
func TestLogsAPIRequiresAuthentication(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)

	unauthorizedRecorder := httptest.NewRecorder()
	unauthorizedRequest := httptest.NewRequest(http.MethodGet, "/manax/api/logs", nil)
	if !handler.ServeHTTP(unauthorizedRecorder, unauthorizedRequest) {
		t.Fatal("expected Manax UI handler to own logs API path")
	}
	if unauthorizedRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before auth, got %d", unauthorizedRecorder.Code)
	}

	authorizedRecorder := httptest.NewRecorder()
	authorizedRequest := httptest.NewRequest(http.MethodGet, "/manax/api/logs", nil)
	authorizedRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(authorizedRecorder, authorizedRequest) {
		t.Fatal("expected Manax UI handler to own logs API path")
	}
	if authorizedRecorder.Code != http.StatusOK {
		t.Fatalf("expected 200 with API key, got %d", authorizedRecorder.Code)
	}
}

// TestManifestUsesPWAContentType verifies installable-app metadata is served with the browser-specific manifest media type.
func TestManifestUsesPWAContentType(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)
	if !handler.ServeHTTP(recorder, request) {
		t.Fatal("expected Manax UI handler to serve manifest")
	}
	if got := recorder.Header().Get("Content-Type"); !strings.Contains(got, "application/manifest+json") {
		t.Fatalf("unexpected manifest content type: %q", got)
	}
}

// TestFilterLogEventsSupportsExplainabilityFields verifies the log API can filter by derived severity and category fields.
func TestFilterLogEventsSupportsExplainabilityFields(t *testing.T) {
	events := []map[string]any{
		{"type": "http_response", "severity": "info", "category": "http", "summary": "ok"},
		{"type": "auth_rejected", "severity": "warn", "category": "auth", "summary": "rejected"},
		{"type": "profile_update", "severity": "info", "category": "profile", "summary": "topic politics"},
	}
	filtered := FilterLogEvents(events, LogFilter{Severity: "warn", Category: "auth"})
	if len(filtered) != 1 || filtered[0]["type"] != "auth_rejected" {
		t.Fatalf("unexpected filtered events: %#v", filtered)
	}
	searched := FilterLogEvents(events, LogFilter{Search: "politics"})
	if len(searched) != 1 || searched[0]["type"] != "profile_update" {
		t.Fatalf("unexpected search events: %#v", searched)
	}
}

// TestDashboardRequiresAuthentication verifies the PWA start page is a protected control-plane route.
func TestDashboardRequiresAuthentication(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)

	unauthorized := httptest.NewRecorder()
	if !handler.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, "/manax", nil)) {
		t.Fatal("expected Manax UI handler to own dashboard route")
	}
	if unauthorized.Code != http.StatusSeeOther {
		t.Fatalf("expected dashboard redirect before auth, got %d", unauthorized.Code)
	}

	authorized := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/manax", nil)
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(authorized, request) {
		t.Fatal("expected Manax UI handler to own dashboard route")
	}
	if authorized.Code != http.StatusOK || !strings.Contains(authorized.Body.String(), "MANAX control plane") {
		t.Fatalf("unexpected dashboard response: %d %s", authorized.Code, authorized.Body.String())
	}
}

// TestManifestStartsAtControlPlane verifies installed PWAs open the Manax shell instead of bypassing it.
func TestManifestStartsAtControlPlane(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)
	recorder := httptest.NewRecorder()
	if !handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/manifest.webmanifest", nil)) {
		t.Fatal("expected manifest route")
	}
	if !strings.Contains(recorder.Body.String(), `"start_url":"/manax"`) {
		t.Fatalf("manifest did not start at control plane: %s", recorder.Body.String())
	}
}

// TestSummarizeLogEventsCountsExplainabilityBuckets verifies log summaries support the dashboard counters.
func TestSummarizeLogEventsCountsExplainabilityBuckets(t *testing.T) {
	summary := SummarizeLogEvents([]map[string]any{
		{"severity": "info", "category": "http", "actor": "hermes_webui_proxy"},
		{"severity": "warn", "category": "auth", "actor": "auth_gateway"},
		{"severity": "warn", "category": "auth", "actor": "auth_gateway"},
	})
	if summary.Total != 3 || summary.BySeverity["warn"] != 2 || summary.ByCategory["auth"] != 2 || summary.ByActor["auth_gateway"] != 2 {
		t.Fatalf("unexpected summary: %#v", summary)
	}
}

// TestTailJSONLinesHandlesLargeFilesFromEnd verifies that tailing remains correct when the file contains many older records.
func TestTailJSONLinesHandlesLargeFilesFromEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit-events.jsonl")
	var builder strings.Builder
	for i := 0; i < 2000; i++ {
		builder.WriteString(`{"type":"old"}`)
		builder.WriteByte('\n')
	}
	builder.WriteString(`{"type":"target","sequence":2001}`)
	builder.WriteByte('\n')
	if err := os.WriteFile(path, []byte(builder.String()), 0o600); err != nil {
		t.Fatalf("write log failed: %v", err)
	}
	events, err := TailJSONLines(path, 1)
	if err != nil {
		t.Fatalf("TailJSONLines failed: %v", err)
	}
	if len(events) != 1 || events[0]["type"] != "target" {
		t.Fatalf("unexpected tail: %#v", events)
	}
}

// TestSignInRateLimitsRepeatedFailures verifies the browser login form throttles repeated invalid token submissions.
func TestSignInRateLimitsRepeatedFailures(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.Auth.LoginRateLimitMaxFailures = 1
	cfg.Auth.LoginRateLimitWindowSeconds = 60
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)
	for i, expected := range []int{http.StatusUnauthorized, http.StatusTooManyRequests} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodPost, cfg.Auth.LoginPath, strings.NewReader("username=manax&password=bad-token"))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		request.RemoteAddr = "192.0.2.10:12345"
		if !handler.ServeHTTP(recorder, request) {
			t.Fatal("expected sign-in route to be handled")
		}
		if recorder.Code != expected {
			t.Fatalf("attempt %d expected %d, got %d", i, expected, recorder.Code)
		}
	}
}

// TestServiceWorkerDoesNotRuntimeCacheAuthenticatedAPI verifies live API routes are excluded from service-worker caching.
func TestServiceWorkerDoesNotRuntimeCacheAuthenticatedAPI(t *testing.T) {
	if !strings.Contains(serviceWorkerJS, "url.pathname.startsWith('/api/')") || !strings.Contains(serviceWorkerJS, "url.pathname.startsWith('/manax/api/')") {
		t.Fatalf("service worker does not exclude live API routes: %s", serviceWorkerJS)
	}
	if strings.Contains(serviceWorkerJS, "cache.put(req,copy)") {
		t.Fatalf("service worker should not dynamically cache authenticated navigation bodies: %s", serviceWorkerJS)
	}
}

// TestLogsAPIReportsRetentionPolicy verifies the log console exposes rotation settings
// so operators can understand whether they are viewing only the active audit stream.
func TestLogsAPIReportsRetentionPolicy(t *testing.T) {
	cfg := config.Default()
	tmp := t.TempDir()
	cfg.Audit.LogFile = filepath.Join(tmp, "audit-events.jsonl")
	cfg.Audit.MaxLogFileBytes = 12345
	cfg.Audit.MaxLogBackups = 7
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	if err := os.WriteFile(cfg.Audit.LogFile, []byte(`{"type":"http_response","severity":"info"}`+"\n"), 0o600); err != nil {
		t.Fatalf("write log failed: %v", err)
	}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/manax/api/logs", nil)
	request.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(recorder, request) {
		t.Fatal("expected logs API route to be handled")
	}
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d: %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	if !strings.Contains(body, `"max_log_file_bytes":12345`) || !strings.Contains(body, `"max_log_backups":7`) {
		t.Fatalf("retention policy missing from response: %s", body)
	}
}

// TestServiceWorkerHasSingleSkipWaitingHandler guards against duplicated update handlers
// that make PWA update behavior harder to reason about during incident review.
func TestServiceWorkerHasSingleSkipWaitingHandler(t *testing.T) {
	if count := strings.Count(serviceWorkerJS, "MANAX_SKIP_WAITING"); count != 1 {
		t.Fatalf("expected exactly one service-worker skip-waiting handler, got %d: %s", count, serviceWorkerJS)
	}
	if !strings.Contains(serviceWorkerJS, "manax-shell-v77") {
		t.Fatalf("expected current layer cache version in service worker: %s", serviceWorkerJS)
	}
}

// TestAssistantPlansAndForecastsAPIs verifies that Manax-owned assistant workspace routes are authenticated and mutable.
func TestAssistantPlansAndForecastsAPIs(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.LogDir = t.TempDir()
	cfg.Assistant.WorkspaceFile = filepath.Join(cfg.Runtime.LogDir, "assistant-workspace.json")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	handler := NewHandler(cfg, manager)

	planBody := strings.NewReader(`{"title":"Prepare forecast review","state":"staged","tags":["Forecast","forecast"]}`)
	planRequest := httptest.NewRequest(http.MethodPost, "/manax/api/plans", planBody)
	planRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	planRequest.Header.Set("Content-Type", "application/json")
	planRecorder := httptest.NewRecorder()
	if !handler.ServeHTTP(planRecorder, planRequest) {
		t.Fatal("expected plans API route to be handled")
	}
	if planRecorder.Code != http.StatusOK {
		t.Fatalf("expected plan upsert HTTP 200, got %d: %s", planRecorder.Code, planRecorder.Body.String())
	}

	forecastBody := strings.NewReader(`{"topic":"Fuel transport cost risk","state":"active","confidence":0.51,"sources":[{"label":"operator note"}]}`)
	forecastRequest := httptest.NewRequest(http.MethodPost, "/manax/api/forecasts", forecastBody)
	forecastRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	forecastRequest.Header.Set("Content-Type", "application/json")
	forecastRecorder := httptest.NewRecorder()
	if !handler.ServeHTTP(forecastRecorder, forecastRequest) {
		t.Fatal("expected forecasts API route to be handled")
	}
	if forecastRecorder.Code != http.StatusOK {
		t.Fatalf("expected forecast upsert HTTP 200, got %d: %s", forecastRecorder.Code, forecastRecorder.Body.String())
	}

	getRecorder := httptest.NewRecorder()
	getRequest := httptest.NewRequest(http.MethodGet, "/manax/api/plans", nil)
	getRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(getRecorder, getRequest) || !strings.Contains(getRecorder.Body.String(), "Prepare forecast review") {
		t.Fatalf("plan list missing stored item: code=%d body=%s", getRecorder.Code, getRecorder.Body.String())
	}
	var plansResponse map[string]any
	if err := json.Unmarshal(getRecorder.Body.Bytes(), &plansResponse); err != nil {
		t.Fatalf("decode plans response failed: %v", err)
	}
	if plansResponse["insights"] == nil || plansResponse["plan_insights"] == nil {
		t.Fatalf("plans response did not expose derived insights: %#v", plansResponse)
	}

	forecastGetRecorder := httptest.NewRecorder()
	forecastGetRequest := httptest.NewRequest(http.MethodGet, "/manax/api/forecasts", nil)
	forecastGetRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(forecastGetRecorder, forecastGetRequest) || !strings.Contains(forecastGetRecorder.Body.String(), "Fuel transport cost risk") {
		t.Fatalf("forecast list missing stored item: code=%d body=%s", forecastGetRecorder.Code, forecastGetRecorder.Body.String())
	}
	var forecastsResponse map[string]any
	if err := json.Unmarshal(forecastGetRecorder.Body.Bytes(), &forecastsResponse); err != nil {
		t.Fatalf("decode forecasts response failed: %v", err)
	}
	if forecastsResponse["insights"] == nil || forecastsResponse["forecast_insights"] == nil {
		t.Fatalf("forecasts response did not expose derived insights: %#v", forecastsResponse)
	}

	statusRecorder := httptest.NewRecorder()
	statusRequest := httptest.NewRequest(http.MethodGet, "/manax/api/status", nil)
	statusRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(statusRecorder, statusRequest) {
		t.Fatal("expected status API route to be handled")
	}
	if statusRecorder.Code != http.StatusOK || !strings.Contains(statusRecorder.Body.String(), `"store_available":true`) {
		t.Fatalf("status response did not expose assistant store availability: code=%d body=%s", statusRecorder.Code, statusRecorder.Body.String())
	}
}

// TestPWAShellIncludesAssistantAndLocalization verifies that installable shell assets include the new assistant sections and language controls.
func TestPWAShellIncludesAssistantAndLocalization(t *testing.T) {
	if !strings.Contains(serviceWorkerJS, "/manax/plans") || !strings.Contains(serviceWorkerJS, "/manax/forecasts") || !strings.Contains(serviceWorkerJS, "/manax/crypto") {
		t.Fatalf("service worker shell does not cache assistant sections: %s", serviceWorkerJS)
	}
	if !strings.Contains(appJS, "document.documentElement.dir") || !strings.Contains(appJS, "'ar'") {
		t.Fatalf("app JS does not include RTL language handling: %s", appJS)
	}
}

// TestCryptoForecastsAPIAndPageExposeDedicatedMarketView verifies that crypto market intelligence has a dedicated authenticated surface.
func TestCryptoForecastsAPIAndPageExposeDedicatedMarketView(t *testing.T) {
	cfg := config.Default()
	cfg.Runtime.LogDir = t.TempDir()
	cfg.Assistant.WorkspaceFile = filepath.Join(cfg.Runtime.LogDir, "assistant-workspace.json")
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	store, err := assistant.NewStore(cfg.Assistant.WorkspaceFile, cfg.Assistant.MaxItems)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	_, err = store.UpsertForecast(assistant.ForecastItem{Topic: "BTC pump watch", State: assistant.ForecastActive, Confidence: 0.71, SourceKind: "dexscreener_boosts", Subject: "btc", Signals: []string{"pump_watch", "social_volume"}})
	if err != nil {
		t.Fatalf("UpsertForecast failed: %v", err)
	}
	handler := NewHandlerWithStore(cfg, manager, store, "", nil)

	pageRecorder := httptest.NewRecorder()
	pageRequest := httptest.NewRequest(http.MethodGet, "/manax/crypto", nil)
	pageRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(pageRecorder, pageRequest) {
		t.Fatal("expected crypto page route to be handled")
	}
	if pageRecorder.Code != http.StatusOK || !strings.Contains(pageRecorder.Body.String(), "Crypto market intelligence") {
		t.Fatalf("crypto page response is incomplete: code=%d body=%s", pageRecorder.Code, pageRecorder.Body.String())
	}

	apiRecorder := httptest.NewRecorder()
	apiRequest := httptest.NewRequest(http.MethodGet, "/manax/api/crypto-forecasts", nil)
	apiRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(apiRecorder, apiRequest) {
		t.Fatal("expected crypto forecast API route to be handled")
	}
	if apiRecorder.Code != http.StatusOK || !strings.Contains(apiRecorder.Body.String(), "BTC pump watch") || !strings.Contains(apiRecorder.Body.String(), "pump_watch") {
		t.Fatalf("crypto forecast API did not return stored crypto item: code=%d body=%s", apiRecorder.Code, apiRecorder.Body.String())
	}
}

// TestForecastingAPIReportsStatusAndRunsIngestion verifies authenticated operators can inspect and trigger live source ingestion.
func TestForecastingAPIReportsStatusAndRunsIngestion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == "/api/v3/simple/price" {
			_, _ = writer.Write([]byte(`{"bitcoin":{"usd":100000,"usd_24h_change":4.0,"last_updated_at":1770000000}}`))
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	cfg.Assistant.WorkspaceFile = filepath.Join(t.TempDir(), "assistant.json")
	cfg.Forecasting.StateFile = filepath.Join(t.TempDir(), "forecasting.json")
	cfg.Forecasting.RefreshIntervalSeconds = 60
	cfg.Forecasting.HTTPTimeoutSeconds = 2
	cfg.Forecasting.WeatherLocations = nil
	cfg.Forecasting.CryptoAssets = []config.ForecastingCryptoAsset{{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"}}
	cfg.Forecasting.GitHubRepositories = nil
	cfg.Forecasting.GDELTQueries = nil
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	store, err := assistant.NewStore(cfg.Assistant.WorkspaceFile, cfg.Assistant.MaxItems)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	ingestor := forecasting.NewIngestor(cfg.Forecasting, store, server.Client(), forecasting.SourceEndpoints{CoinGeckoBaseURL: server.URL})
	handler := NewHandlerWithStore(cfg, manager, store, "", ingestor)

	statusRecorder := httptest.NewRecorder()
	statusRequest := httptest.NewRequest(http.MethodGet, "/manax/api/forecasting", nil)
	statusRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(statusRecorder, statusRequest) || statusRecorder.Code != http.StatusOK || !strings.Contains(statusRecorder.Body.String(), `"crypto_sources":1`) {
		t.Fatalf("unexpected forecasting status response: code=%d body=%s", statusRecorder.Code, statusRecorder.Body.String())
	}

	runRecorder := httptest.NewRecorder()
	runRequest := httptest.NewRequest(http.MethodPost, "/manax/api/forecasting", nil)
	runRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	if !handler.ServeHTTP(runRecorder, runRequest) || runRecorder.Code != http.StatusOK || !strings.Contains(runRecorder.Body.String(), `"forecast_upsert_count":1`) {
		t.Fatalf("unexpected forecasting run response: code=%d body=%s", runRecorder.Code, runRecorder.Body.String())
	}
}

// TestForecastingPresetsAPIStoresRuntimeWatchList verifies that authenticated Web UI can edit runtime source-ingestion presets.
func TestForecastingPresetsAPIStoresRuntimeWatchList(t *testing.T) {
	cfg := config.Default()
	cfg.Auth.APIKeyHashes = []string{config.HashAPIKey("unit-test-api-key-material-abcdef")}
	dir := t.TempDir()
	cfg.Assistant.WorkspaceFile = filepath.Join(dir, "assistant.json")
	cfg.Forecasting.StateFile = filepath.Join(dir, "forecasting.json")
	cfg.Forecasting.PresetsFile = filepath.Join(dir, "presets.json")
	cfg.Forecasting.RefreshIntervalSeconds = 60
	cfg.Forecasting.HTTPTimeoutSeconds = 2
	cfg.Forecasting.WeatherLocations = nil
	cfg.Forecasting.CryptoAssets = nil
	cfg.Forecasting.GitHubRepositories = nil
	cfg.Forecasting.GDELTQueries = nil
	manager, err := auth.NewManager(cfg.Auth)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	store, err := assistant.NewStore(cfg.Assistant.WorkspaceFile, cfg.Assistant.MaxItems)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	ingestor := forecasting.NewIngestor(cfg.Forecasting, store, &http.Client{Timeout: time.Second}, forecasting.SourceEndpoints{})
	handler := NewHandlerWithStore(cfg, manager, store, "", ingestor)

	body := strings.NewReader(`{"version":1,"cryptoAssets":[{"id":"bitcoin","symbol":"BTC","vsCurrency":"usd"}],"gdeltQueries":[{"name":"government crisis","query":"government crisis","horizon":"7d","maxRecords":10}]}`)
	putRequest := httptest.NewRequest(http.MethodPut, "/manax/api/forecasting/presets", body)
	putRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	putRequest.Header.Set("Content-Type", "application/json")
	putRecorder := httptest.NewRecorder()
	if !handler.ServeHTTP(putRecorder, putRequest) || putRecorder.Code != http.StatusOK {
		t.Fatalf("unexpected presets PUT response: code=%d body=%s", putRecorder.Code, putRecorder.Body.String())
	}
	if !strings.Contains(putRecorder.Body.String(), `"crypto_assets":1`) || !strings.Contains(putRecorder.Body.String(), `"gdelt_queries":1`) {
		t.Fatalf("preset counts missing from PUT response: %s", putRecorder.Body.String())
	}

	getRequest := httptest.NewRequest(http.MethodGet, "/manax/api/forecasting/presets", nil)
	getRequest.Header.Set(cfg.Auth.HeaderName, "unit-test-api-key-material-abcdef")
	getRecorder := httptest.NewRecorder()
	if !handler.ServeHTTP(getRecorder, getRequest) || getRecorder.Code != http.StatusOK || !strings.Contains(getRecorder.Body.String(), "government crisis") {
		t.Fatalf("unexpected presets GET response: code=%d body=%s", getRecorder.Code, getRecorder.Body.String())
	}
}
