package forecasting

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestCryptoVolatilitySignals verifies that large 24-hour crypto moves are surfaced as explicit pump/dump watch signals.
func TestCryptoVolatilitySignals(t *testing.T) {
	signals := cryptoSignals("binance", 14.2, 120_000_000, 250_000)
	if !hasString(signals, "pump_or_dump_watch") {
		t.Fatalf("expected pump_or_dump_watch signal in %v", signals)
	}
	if !hasString(signals, "high_volume") {
		t.Fatalf("expected high_volume signal in %v", signals)
	}
	probability := cryptoVolatilityProbability(14.2, 120_000_000, 250_000)
	if probability <= 0.5 || probability > 1 {
		t.Fatalf("unexpected bounded volatility probability: %.3f", probability)
	}
}

// TestCryptoSourceNormalizers checks that public exchange and aggregator payloads are normalized into forecast records.
func TestCryptoSourceNormalizers(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	obs, forecast := binanceForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "BTCUSDT", Name: "Bitcoin/USDT"}, binanceTicker24hResponse{Symbol: "BTCUSDT", LastPrice: "70000", PriceChangePercent: "12.5", QuoteVolume: "250000000", Count: 345678, CloseTime: now.UnixMilli()}, "https://api.binance.com/api/v3/ticker/24hr?symbol=BTCUSDT", 200, now)
	if obs.Kind != "binance_crypto" || forecast.SourceKind != "binance_crypto" || obs.Probability == nil {
		t.Fatalf("unexpected Binance normalization: %#v %#v", obs, forecast)
	}
	if !hasString(obs.Signals, "pump_or_dump_watch") {
		t.Fatalf("expected Binance pump/dump watch signal in %v", obs.Signals)
	}

	obs, forecast = coinbaseForecastFromStats(config.ForecastingCryptoExchangeSymbol{Symbol: "BTC-USD", Name: "Bitcoin/USD"}, coinbaseStatsResponse{Open: "62000", Last: "70000", Volume: "12000"}, "https://api.exchange.coinbase.com/products/BTC-USD/stats", 200, now)
	if obs.Kind != "coinbase_crypto" || forecast.Origin != "live_ingestion" || obs.Probability == nil {
		t.Fatalf("unexpected Coinbase normalization: %#v %#v", obs, forecast)
	}

	obs, forecast, err := krakenForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "XBTUSD", Name: "Bitcoin/USD"}, krakenTickerResponse{Result: map[string]krakenTicker{"XXBTZUSD": {Close: []string{"70000", "0"}, Open: "62000", Volume: []string{"10", "4000"}, Trades: []int{10, 200000}}}}, "https://api.kraken.com/0/public/Ticker?pair=XBTUSD", 200, now)
	if err != nil || obs.Kind != "kraken_crypto" || forecast.SourceKind != "kraken_crypto" {
		t.Fatalf("unexpected Kraken normalization: obs=%#v forecast=%#v err=%v", obs, forecast, err)
	}

	obs, forecast = coinPaprikaForecastFromTicker(config.ForecastingCryptoDataAsset{ID: "btc-bitcoin", Symbol: "BTC", Name: "Bitcoin"}, coinPaprikaTickerResponse{ID: "btc-bitcoin", Symbol: "BTC", Name: "Bitcoin", Quotes: map[string]coinPaprikaQuote{"USD": {Price: 70000, Volume24h: 250000000, PercentChange24h: 11.1}}}, "https://api.coinpaprika.com/v1/tickers/btc-bitcoin", 200, now)
	if obs.Kind != "coinpaprika_crypto" || forecast.SourceKind != "coinpaprika_crypto" {
		t.Fatalf("unexpected CoinPaprika normalization: %#v %#v", obs, forecast)
	}

	obs, forecast = coinloreForecastFromTicker(config.ForecastingCryptoDataAsset{ID: "90", Symbol: "BTC", Name: "Bitcoin"}, coinloreTicker{ID: "90", Symbol: "BTC", Name: "Bitcoin", PriceUSD: "70000", PercentChange24h: "10.2", Volume24: "250000000"}, "https://api.coinlore.net/api/ticker/?id=90", 200, now)
	if obs.Kind != "coinlore_crypto" || forecast.SourceKind != "coinlore_crypto" {
		t.Fatalf("unexpected CoinLore normalization: %#v %#v", obs, forecast)
	}

	obs, forecast = defiLlamaForecastFromPrice(config.ForecastingCryptoDataAsset{ID: "coingecko:bitcoin", Symbol: "BTC", Name: "Bitcoin"}, defiLlamaPricesResponse{Coins: map[string]defiLlamaCoinPrice{"coingecko:bitcoin": {Price: 70000, Symbol: "BTC", Timestamp: now.Unix(), Confidence: 0.92}}}, "https://coins.llama.fi/prices/current/coingecko:bitcoin", 200, now)
	if obs.Kind != "defillama_crypto" || forecast.SourceKind != "defillama_crypto" || obs.Probability == nil {
		t.Fatalf("unexpected DefiLlama normalization: %#v %#v", obs, forecast)
	}

	obs, forecast, err = cryptoCompareForecastFromPrice(config.ForecastingCryptoDataAsset{Symbol: "BTC", Name: "Bitcoin", QuoteCurrency: "USD"}, cryptoComparePriceFullResponse{RAW: map[string]map[string]cryptoCompareQuote{"BTC": {"USD": {FromSymbol: "BTC", ToSymbol: "USD", Price: 70000, ChangePct24Hour: 12.0, Volume24HourTo: 250000000, LastUpdate: now.Unix()}}}}, "https://min-api.cryptocompare.com/data/pricemultifull?api_key=redacted", 200, now)
	if err != nil || obs.Kind != "cryptocompare_crypto" || forecast.SourceKind != "cryptocompare_crypto" {
		t.Fatalf("unexpected CryptoCompare normalization: obs=%#v forecast=%#v err=%v", obs, forecast, err)
	}
}

// TestCryptoCompareCredentialPoolRedactsEndpoint verifies keyed free-tier requests rotate through the credential layer without exposing secrets in provenance.
func TestCryptoCompareCredentialPoolRedactsEndpoint(t *testing.T) {
	t.Setenv("CRYPTOCOMPARE_API_KEY", "secret-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("api_key"); got != "secret-token" {
			t.Fatalf("unexpected CryptoCompare api_key: %q", got)
		}
		_ = json.NewEncoder(w).Encode(cryptoComparePriceFullResponse{RAW: map[string]map[string]cryptoCompareQuote{"BTC": {"USD": {FromSymbol: "BTC", ToSymbol: "USD", Price: 70000, ChangePct24Hour: 13, Volume24HourTo: 100000000, LastUpdate: time.Now().Unix()}}}})
	}))
	defer server.Close()

	cfg := config.Default().Forecasting
	cfg.Enabled = true
	cfg.HTTPTimeoutSeconds = 2
	cfg.CryptoCompareCryptoAssets = []config.ForecastingCryptoDataAsset{{Symbol: "BTC", Name: "Bitcoin", QuoteCurrency: "USD"}}
	cfg.CredentialPools = []config.ForecastingCredentialPool{{Source: "cryptocompare_crypto", EnvNames: []string{"CRYPTOCOMPARE_API_KEY"}, MinuteQuota: 10}}
	ingestor := NewIngestor(cfg, nil, server.Client(), SourceEndpoints{CryptoCompareBaseURL: server.URL})
	observations, forecasts, err := ingestor.fetchCryptoCompareCrypto(context.Background())
	if err != nil {
		t.Fatalf("fetchCryptoCompareCrypto failed: %v", err)
	}
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("unexpected result counts: observations=%d forecasts=%d", len(observations), len(forecasts))
	}
	if strings.Contains(observations[0].Provenance.Endpoint, "secret-token") {
		t.Fatalf("provenance leaked API key: %s", observations[0].Provenance.Endpoint)
	}
}

// TestPinnedDialContextRejectsPrivateDNS verifies fetch-time DNS pinning blocks rebinding to private addresses before a socket is opened.
func TestPinnedDialContextRejectsPrivateDNS(t *testing.T) {
	dial := pinnedDialContext(func(context.Context, string) ([]net.IPAddr, error) {
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	})
	_, err := dial(context.Background(), "tcp", "api.example.com:443")
	if err == nil || !strings.Contains(err.Error(), "private DNS answer") {
		t.Fatalf("expected private DNS answer rejection, got %v", err)
	}
}

// hasString reports whether values contains target.
func hasString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
