package forecasting

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestLayer30BinanceDepthForecastScoresOrderBookImbalance verifies depth snapshots produce explicit microstructure signals.
func TestLayer30BinanceDepthForecastScoresOrderBookImbalance(t *testing.T) {
	now := time.Date(2026, 5, 20, 6, 0, 0, 0, time.UTC)
	obs, forecast := binanceDepthForecast(config.ForecastingCryptoExchangeSymbol{Symbol: "BTCUSDT", Name: "Bitcoin/USDT"}, binanceDepthResponse{LastUpdateID: 10, Bids: [][]string{{"70000", "2"}, {"69990", "1"}}, Asks: [][]string{{"70010", "0.5"}, {"70020", "0.25"}}}, "https://api.binance.com/api/v3/depth?symbol=BTCUSDT&limit=100", 200, now)
	if obs.Kind != "binance_depth" || forecast.SourceKind != "binance_depth" {
		t.Fatalf("expected binance_depth kind, got observation=%s forecast=%s", obs.Kind, forecast.SourceKind)
	}
	if forecast.Probability == nil || *forecast.Probability <= 0.5 {
		t.Fatalf("expected strong order-book pressure probability, got %#v", forecast.Probability)
	}
	if !hasLayer30Signal(obs.Signals, "order_book") || !hasLayer30Signal(obs.Signals, "bid_imbalance") {
		t.Fatalf("expected order_book and bid_imbalance signals, got %v", obs.Signals)
	}
}

// TestLayer30CandleMomentumForecastSummarizesWindow verifies cross-provider candle rows produce momentum signals.
func TestLayer30CandleMomentumForecastSummarizesWindow(t *testing.T) {
	now := time.Date(2026, 5, 20, 6, 0, 0, 0, time.UTC)
	rows := []candleRow{{Open: 100, High: 102, Low: 99, Close: 100, Volume: 1000, Trades: 10}, {Open: 100, High: 117, Low: 99, Close: 116, Volume: 5000, Trades: 120}}
	obs, forecast := candleMomentumForecast("binance_klines", "Binance Klines", "binance_klines", config.ForecastingCryptoExchangeSymbol{Symbol: "ETHUSDT", Name: "Ethereum/USDT"}, rows, "https://api.binance.com/api/v3/klines?symbol=ETHUSDT", 200, now, "test-v1")
	if !strings.Contains(obs.Summary, "window change 16.00%") {
		t.Fatalf("expected window change in summary, got %s", obs.Summary)
	}
	if forecast.Probability == nil || *forecast.Probability <= 0.6 {
		t.Fatalf("expected high momentum probability, got %#v", forecast.Probability)
	}
	if !hasLayer30Signal(obs.Signals, "momentum") || !hasLayer30Signal(obs.Signals, "pump_or_dump_watch") {
		t.Fatalf("expected momentum and pump_or_dump_watch signals, got %v", obs.Signals)
	}
}

// TestLayer30EtherscanGasForecastRedactsAPIKey verifies gas-oracle provenance removes query credentials.
func TestLayer30EtherscanGasForecastRedactsAPIKey(t *testing.T) {
	now := time.Date(2026, 5, 20, 6, 0, 0, 0, time.UTC)
	obs, forecast, err := etherscanGasForecast(config.ForecastingEthereumGasWatch{Name: "Ethereum mainnet", ChainID: "1"}, etherscanGasOracleResponse{Status: "1", Message: "OK", Result: etherscanGasOracleResult{SafeGasPrice: "10", ProposeGasPrice: "15", FastGasPrice: "80", SuggestBaseFee: "20", GasUsedRatio: "0.8,0.9"}}, "https://api.etherscan.io/v2/api?module=gastracker&action=gasoracle&apikey=secret", 200, now)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(obs.Provenance.Endpoint, "secret") || strings.Contains(obs.Provenance.Endpoint, "apikey") {
		t.Fatalf("expected redacted endpoint, got %s", obs.Provenance.Endpoint)
	}
	if forecast.Probability == nil || *forecast.Probability <= 0.5 {
		t.Fatalf("expected gas pressure probability, got %#v", forecast.Probability)
	}
	if !hasLayer30Signal(obs.Signals, "network_congestion") || !hasLayer30Signal(obs.Signals, "high_fee_pressure") {
		t.Fatalf("expected congestion signals, got %v", obs.Signals)
	}
}

// TestLayer30PresetCountsIncludeMicrostructureSources verifies runtime preset diagnostics include the new watch families.
func TestLayer30PresetCountsIncludeMicrostructureSources(t *testing.T) {
	presets := newWatchPresets()
	presets.BinanceDepthSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTCUSDT"}}
	presets.BinanceKlineSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "ETHUSDT"}}
	presets.KrakenOHLCPairs = []config.ForecastingCryptoExchangeSymbol{{Symbol: "XBTUSD"}}
	presets.OKXCandleSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTC-USDT"}}
	presets.CoinGeckoMarketChartAssets = []config.ForecastingCryptoDataAsset{{ID: "bitcoin"}}
	presets.MempoolBitcoinWatches = []config.ForecastingBitcoinNetworkWatch{{Name: "BTC fees"}}
	presets.EtherscanGasWatches = []config.ForecastingEthereumGasWatch{{ChainID: "1"}}
	counts := presets.Counts()
	if counts.BinanceDepthSymbols != 1 || counts.BinanceKlineSymbols != 1 || counts.KrakenOHLCPairs != 1 || counts.OKXCandleSymbols != 1 || counts.CoinGeckoMarketChartAssets != 1 || counts.MempoolBitcoinWatches != 1 || counts.EtherscanGasWatches != 1 {
		t.Fatalf("microstructure counts missing: %+v", counts)
	}
}

// TestLayer30PresetMergeKeepsRuntimeBitcoinWatches verifies static watches do not suppress distinct runtime Bitcoin-network watches.
func TestLayer30PresetMergeKeepsRuntimeBitcoinWatches(t *testing.T) {
	merged := mergeBitcoinNetworkWatches(
		[]config.ForecastingBitcoinNetworkWatch{{Name: "primary", Horizon: "6h"}},
		[]config.ForecastingBitcoinNetworkWatch{{Name: "secondary"}},
	)
	if len(merged) != 2 {
		t.Fatalf("expected distinct runtime Bitcoin watch to be retained, got %+v", merged)
	}
	if merged[1].Horizon != "6h" {
		t.Fatalf("expected default runtime Bitcoin horizon, got %q", merged[1].Horizon)
	}
}

// hasLayer30Signal reports whether one normalized signal token is present in a test slice.
func hasLayer30Signal(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}
