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

	"manax/agent-stack/internal/config"
)

// TestCredentialPoolRotatesAfterLocalQuotaExhaustion verifies that local quota accounting suppresses an exhausted credential and selects the next configured token.
func TestCredentialPoolRotatesAfterLocalQuotaExhaustion(t *testing.T) {
	t.Setenv("L24_PROVIDER_KEY_A", "alpha")
	t.Setenv("L24_PROVIDER_KEY_B", "beta")
	cfg := config.Default()
	cfg.Forecasting.CredentialPools = []config.ForecastingCredentialPool{{Source: "alphavantage_market", EnvNames: []string{"L24_PROVIDER_KEY_A", "L24_PROVIDER_KEY_B"}, DayQuota: 1}}
	ingestor := NewIngestor(cfg.Forecasting, nil, nil, SourceEndpoints{})
	first := ingestor.selectCredential("alphavantage_market", "")
	if first == nil || first.Value != "alpha" {
		t.Fatalf("expected first credential alpha, got %#v", first)
	}
	ingestor.recordCredentialUse(first, http.StatusOK)
	second := ingestor.selectCredential("alphavantage_market", "")
	if second == nil || second.Value != "beta" {
		t.Fatalf("expected quota rotation to beta, got %#v", second)
	}
	statuses := ingestor.credentialStatuses(time.Now().UTC())
	if len(statuses) != 2 {
		t.Fatalf("expected two redacted credential statuses, got %#v", statuses)
	}
	if strings.Contains(statuses[0].CredentialID, "alpha") || strings.Contains(statuses[1].CredentialID, "beta") {
		t.Fatalf("credential status leaked raw secret values: %#v", statuses)
	}
}

// TestCredentialPoolReadsPrivateTokenFile verifies that multiple credentials can be loaded from a private file path referenced by an environment variable.
func TestCredentialPoolReadsPrivateTokenFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tokens.txt")
	if err := os.WriteFile(path, []byte("# comment\nprimary=file-alpha\nfile-beta\n"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	t.Setenv("L24_TOKENS_FILE", path)
	candidates := credentialCandidates(config.ForecastingCredentialPool{Source: "coingecko_demo", FileEnvName: "L24_TOKENS_FILE"})
	if len(candidates) != 2 {
		t.Fatalf("expected two file credentials, got %#v", candidates)
	}
	if candidates[0].Label != "primary" || candidates[0].Value != "file-alpha" || candidates[1].Value != "file-beta" {
		t.Fatalf("unexpected file credential parsing: %#v", candidates)
	}
}

// TestStructuredFeedValidationBlocksPrivateByDefault checks that structured-feed SSRF hardening rejects obvious private endpoints unless explicitly enabled.
func TestStructuredFeedValidationBlocksPrivateByDefault(t *testing.T) {
	cfg := config.Default().Forecasting
	blocked := ValidateStructuredFeed(config.ForecastingStructuredFeed{Name: "local", URL: "http://127.0.0.1/feed.json"}, cfg)
	if blocked.OK || len(blocked.Errors) == 0 {
		t.Fatalf("expected private HTTP endpoint to be blocked, got %#v", blocked)
	}
	cfg.AllowPrivateStructuredFeedHosts = true
	allowed := ValidateStructuredFeed(config.ForecastingStructuredFeed{Name: "local", URL: "http://127.0.0.1/feed.json"}, cfg)
	if !allowed.OK || len(allowed.Warnings) == 0 {
		t.Fatalf("expected private endpoint to be warning-only when explicitly enabled, got %#v", allowed)
	}
}

// TestStructuredFeedValidationAllowsConfiguredSuffix checks host allowlist suffix matching for commercial feed domains.
func TestStructuredFeedValidationAllowsConfiguredSuffix(t *testing.T) {
	cfg := config.Default().Forecasting
	cfg.StructuredFeedAllowedHosts = []string{".example.com"}
	ok := ValidateStructuredFeed(config.ForecastingStructuredFeed{Name: "feed", URL: "https://risk.example.com/data.json"}, cfg)
	if !ok.OK {
		t.Fatalf("expected suffix-allowlisted feed to pass, got %#v", ok)
	}
	blocked := ValidateStructuredFeed(config.ForecastingStructuredFeed{Name: "feed", URL: "https://evil.test/data.json"}, cfg)
	if blocked.OK {
		t.Fatalf("expected non-allowlisted feed to be blocked, got %#v", blocked)
	}
}

// TestEntityResolverTokenOverlap verifies conservative token-overlap entity linking beyond exact alias containment.
func TestEntityResolverTokenOverlap(t *testing.T) {
	resolver := NewEntityResolver(config.ForecastingConfig{EntityAliases: []config.ForecastingEntityAlias{{Canonical: "Moldova government", Aliases: []string{"Republic of Moldova cabinet"}}}})
	resolution, ok := resolver.Resolve("Moldova cabinet")
	if !ok || resolution.Canonical != "Moldova government" {
		t.Fatalf("expected token-overlap entity link, got %#v, %v", resolution, ok)
	}
}

// TestAdditionalFreeTierAdapters verifies normalization for added keyless FX and crypto fallback providers without external network calls.
func TestAdditionalFreeTierAdapters(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	fxObservation, fxForecast := frankfurterForecastFromRate(config.ForecastingCurrencyPair{Base: "USD", Quote: "EUR", Name: "USD/EUR"}, frankfurterLatestResponse{Base: "USD", Date: "2026-05-19", Rates: map[string]float64{"EUR": 0.92}}, "https://api.frankfurter.app/latest?from=USD&to=EUR", http.StatusOK, now)
	if fxObservation.Kind != "frankfurter_fx" || fxForecast.SourceKind != "frankfurter_fx" || fxObservation.Provenance.HTTPStatus != http.StatusOK {
		t.Fatalf("unexpected FX normalization: %#v %#v", fxObservation, fxForecast)
	}
	cryptoObservation, cryptoForecast := coinCapForecastFromAsset(config.ForecastingCryptoAsset{ID: "bitcoin", Symbol: "BTC"}, coinCapAsset{ID: "bitcoin", Symbol: "BTC", Name: "Bitcoin", PriceUSD: "100000.00", ChangePercent24Hr: "6.5"}, "https://api.coincap.io/v2/assets/bitcoin", http.StatusOK, now)
	if cryptoObservation.Kind != "coincap_crypto" || cryptoForecast.SourceKind != "coincap_crypto" || cryptoObservation.Probability == nil || *cryptoObservation.Probability <= 0 {
		t.Fatalf("unexpected CoinCap normalization: %#v %#v", cryptoObservation, cryptoForecast)
	}
}

// TestFinnhubAdapterUsesCredentialPool verifies that Finnhub quote ingestion appends the selected credential while persisting only sanitized provenance.
func TestFinnhubAdapterUsesCredentialPool(t *testing.T) {
	t.Setenv("L24_FINNHUB_KEY", "secret-finnhub")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("token"); got != "secret-finnhub" {
			t.Fatalf("expected Finnhub token in upstream request, got %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"c":123.45,"d":1.2,"dp":0.98,"t":1779192000}`))
	}))
	defer server.Close()
	cfg := config.Default().Forecasting
	cfg.FinnhubAPIKeyEnv = "L24_FINNHUB_KEY"
	cfg.CredentialPools = []config.ForecastingCredentialPool{{Source: "finnhub_market", EnvNames: []string{"L24_FINNHUB_KEY"}, DayQuota: 10}}
	cfg.FinnhubMarketSymbols = []config.ForecastingMarketSymbol{{Symbol: "AAPL", Name: "Apple", Horizon: "24h"}}
	ingestor := NewIngestor(cfg, nil, nil, SourceEndpoints{FinnhubBaseURL: server.URL})
	observations, forecasts, err := ingestor.fetchFinnhubMarkets(context.Background())
	if err != nil {
		t.Fatalf("fetchFinnhubMarkets failed: %v", err)
	}
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("expected one Finnhub observation and forecast, got %#v %#v", observations, forecasts)
	}
	if strings.Contains(observations[0].Provenance.Endpoint, "secret-finnhub") {
		t.Fatalf("sanitized provenance leaked Finnhub token: %s", observations[0].Provenance.Endpoint)
	}
}
