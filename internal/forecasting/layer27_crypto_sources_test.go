package forecasting

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestLayer27CryptoExchangeNormalizers verifies that the additional exchange ticker adapters preserve provider identity, volatility signals, and normalized provenance.
func TestLayer27CryptoExchangeNormalizers(t *testing.T) {
	now := time.Date(2026, 5, 19, 13, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		kind      string
		normalize func() (SourceObservation, error)
	}{
		{name: "okx", kind: "okx_crypto", normalize: func() (SourceObservation, error) {
			obs, _, err := okxForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "BTC-USDT", Name: "Bitcoin/USDT"}, okxTickerResponse{Code: "0", Data: []okxTicker{{InstrumentID: "BTC-USDT", Last: "70000", Open24h: "62000", VolumeCurrency24h: "250000000", Timestamp: "1780000000000"}}}, "https://www.okx.com/api/v5/market/ticker?instId=BTC-USDT", 200, now)
			return obs, err
		}},
		{name: "kucoin", kind: "kucoin_crypto", normalize: func() (SourceObservation, error) {
			obs, _, err := kuCoinForecastFromStats(config.ForecastingCryptoExchangeSymbol{Symbol: "BTC-USDT", Name: "Bitcoin/USDT"}, kuCoinStatsResponse{Code: "200000", Data: kuCoinStats{Symbol: "BTC-USDT", Last: "70000", ChangeRate: "0.125", VolumeValue: "250000000", Time: now.UnixMilli()}}, "https://api.kucoin.com/api/v1/market/stats?symbol=BTC-USDT", 200, now)
			return obs, err
		}},
		{name: "bybit", kind: "bybit_crypto", normalize: func() (SourceObservation, error) {
			obs, _, err := bybitForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "BTCUSDT", Name: "Bitcoin/USDT"}, bybitTickerResponse{ReturnCode: 0, Result: bybitTickerResult{Category: "spot", List: []bybitTicker{{Symbol: "BTCUSDT", LastPrice: "70000", Price24hPercent: "0.12", Turnover24h: "250000000"}}}}, "https://api.bybit.com/v5/market/tickers?category=spot&symbol=BTCUSDT", 200, now)
			return obs, err
		}},
		{name: "bitfinex", kind: "bitfinex_crypto", normalize: func() (SourceObservation, error) {
			obs, _, err := bitfinexForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "tBTCUSD", Name: "Bitcoin/USD"}, bitfinexTickerResponse{0, 0, 0, 0, 0, 0.12, 70000, 4000, 72000, 61000}, "https://api-pub.bitfinex.com/v2/ticker/tBTCUSD", 200, now)
			return obs, err
		}},
		{name: "bitstamp", kind: "bitstamp_crypto", normalize: func() (SourceObservation, error) {
			obs, _ := bitstampForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "btcusd", Name: "Bitcoin/USD"}, bitstampTickerResponse{Last: "70000", Open: "62000", Volume: "4000", Timestamp: "1780000000"}, "https://www.bitstamp.net/api/v2/ticker/btcusd/", 200, now)
			return obs, nil
		}},
		{name: "gateio", kind: "gateio_crypto", normalize: func() (SourceObservation, error) {
			obs, _, err := gateIOForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "BTC_USDT", Name: "Bitcoin/USDT"}, gateIOTickerResponse{{CurrencyPair: "BTC_USDT", Last: "70000", ChangePercentage: "12.5", QuoteVolume: "250000000"}}, "https://api.gateio.ws/api/v4/spot/tickers?currency_pair=BTC_USDT", 200, now)
			return obs, err
		}},
		{name: "mexc", kind: "mexc_crypto", normalize: func() (SourceObservation, error) {
			obs, _ := mexcForecastFromTicker(config.ForecastingCryptoExchangeSymbol{Symbol: "BTCUSDT", Name: "Bitcoin/USDT"}, mexcTicker24hResponse{Symbol: "BTCUSDT", LastPrice: "70000", PriceChangePercent: "12.5", QuoteVolume: "250000000", Count: 345678}, "https://api.mexc.com/api/v3/ticker/24hr?symbol=BTCUSDT", 200, now)
			return obs, nil
		}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			observation, err := testCase.normalize()
			if err != nil {
				t.Fatalf("normalization failed: %v", err)
			}
			if observation.Kind != testCase.kind || observation.Provenance.Adapter != testCase.kind {
				t.Fatalf("unexpected provider identity: %#v", observation)
			}
			if !hasString(observation.Signals, "pump_or_dump_watch") {
				t.Fatalf("expected pump_or_dump_watch signal in %v", observation.Signals)
			}
			if observation.Probability == nil || *observation.Probability <= 0.5 {
				t.Fatalf("expected bounded volatility probability above neutral, got %#v", observation.Probability)
			}
		})
	}
}

// TestCoinMarketCapCredentialHeaderAndRedaction verifies that CoinMarketCap requests use the configured header credential while provenance remains redacted.
func TestCoinMarketCapCredentialHeaderAndRedaction(t *testing.T) {
	t.Setenv("COINMARKETCAP_API_KEY", "secret-cmc-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-CMC_PRO_API_KEY"); got != "secret-cmc-token" {
			t.Fatalf("unexpected CoinMarketCap header credential: %q", got)
		}
		_ = json.NewEncoder(w).Encode(coinMarketCapQuotesResponse{Status: coinMarketCapStatus{Timestamp: time.Now().UTC().Format(time.RFC3339)}, Data: map[string]coinMarketCapAsset{"BTC": {Name: "Bitcoin", Symbol: "BTC", LastUpdated: time.Now().UTC().Format(time.RFC3339), Quote: map[string]coinMarketCapQuote{"USD": {Price: 70000, Volume24h: 250000000, PercentChange1h: 2.2, PercentChange24h: 12.1, PercentChange7d: 18.4, MarketCap: 1400000000000, LastUpdated: time.Now().UTC().Format(time.RFC3339)}}}}})
	}))
	defer server.Close()

	cfg := config.Default().Forecasting
	cfg.Enabled = true
	cfg.HTTPTimeoutSeconds = 2
	cfg.CoinMarketCapCryptoAssets = []config.ForecastingCryptoDataAsset{{Symbol: "BTC", Name: "Bitcoin", QuoteCurrency: "USD"}}
	cfg.CredentialPools = []config.ForecastingCredentialPool{{Source: "coinmarketcap_crypto", EnvNames: []string{"COINMARKETCAP_API_KEY"}, MinuteQuota: 10, MonthQuota: 10000}}
	ingestor := NewIngestor(cfg, nil, server.Client(), SourceEndpoints{CoinMarketCapBaseURL: server.URL})
	observations, forecasts, err := ingestor.fetchCoinMarketCapCrypto(context.Background())
	if err != nil {
		t.Fatalf("fetchCoinMarketCapCrypto failed: %v", err)
	}
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("unexpected result counts: observations=%d forecasts=%d", len(observations), len(forecasts))
	}
	if strings.Contains(observations[0].Provenance.Endpoint, "secret-cmc-token") {
		t.Fatalf("provenance leaked CoinMarketCap API key: %s", observations[0].Provenance.Endpoint)
	}
	if observations[0].Kind != "coinmarketcap_crypto" || forecasts[0].SourceKind != "coinmarketcap_crypto" {
		t.Fatalf("unexpected CoinMarketCap normalization: %#v %#v", observations[0], forecasts[0])
	}
}

// TestCryptoSignalsHaveOneDirectionalTrend verifies that the shared crypto signal helper does not emit duplicated directional markers.
func TestCryptoSignalsHaveOneDirectionalTrend(t *testing.T) {
	signals := cryptoSignals("okx", 12.4, 250000000, 0)
	count := 0
	for _, signal := range signals {
		if signal == "trend_up" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("expected exactly one trend_up signal, got %d in %v", count, signals)
	}
}
