package forecasting

import (
	"encoding/json"
	"strings"
	"testing"

	"manax/agent-stack/internal/config"
)

// TestLayer31TradeFlowForecastClassifiesPressure verifies recent-trade normalizers emit directional pressure signals without implying deterministic prediction.
func TestLayer31TradeFlowForecastClassifiesPressure(t *testing.T) {
	flow := tradeFlowFromBinanceAggTrades([]binanceAggTrade{
		{Price: "100", Quantity: "2", TradeTimeMillis: 1700000000000, BuyerIsMaker: false},
		{Price: "100", Quantity: "1", TradeTimeMillis: 1700000005000, BuyerIsMaker: true},
	})
	if flow.TradeCount != 2 {
		t.Fatalf("unexpected trade count: %+v", flow)
	}
	if flow.BuyNotional <= flow.SellNotional {
		t.Fatalf("expected buy-side pressure: %+v", flow)
	}
	observation, _ := tradeFlowForecast("binance_agg_trades", "Binance Aggregate Trades", config.ForecastingCryptoExchangeSymbol{Symbol: "BTCUSDT", Horizon: "2h"}, flow, "https://api.binance.com/api/v3/aggTrades?symbol=BTCUSDT", 200, flow.LastSeenAt, "test")
	if !containsString(observation.Signals, "aggressive_buy_pressure") {
		t.Fatalf("expected aggressive_buy_pressure signal: %+v", observation.Signals)
	}
	if observation.Probability == nil || *observation.Probability <= 0 {
		t.Fatalf("expected positive watch probability: %+v", observation.Probability)
	}
	if !strings.Contains(observation.Summary, "not a deterministic price forecast") {
		t.Fatalf("expected non-oracle disclaimer in summary: %s", observation.Summary)
	}
}

// TestLayer31CandleRowsParseProviderShapes verifies new free-source candle adapters normalize chronological OHLCV rows.
func TestLayer31CandleRowsParseProviderShapes(t *testing.T) {
	bybitRows := rowsFromBybitKlines([][]string{{"1700000900000", "102", "103", "101", "102.5", "9"}, {"1700000000000", "100", "102", "99", "101", "10"}})
	if len(bybitRows) != 2 || !bybitRows[0].OpenTime.Before(bybitRows[1].OpenTime) || bybitRows[0].Close != 101 {
		t.Fatalf("unexpected Bybit rows: %+v", bybitRows)
	}
	kucoinRows := rowsFromKuCoinCandles([][]string{{"1700000900", "102", "102.5", "103", "101", "9"}, {"1700000000", "100", "101", "102", "99", "10"}})
	if len(kucoinRows) != 2 || !kucoinRows[0].OpenTime.Before(kucoinRows[1].OpenTime) || kucoinRows[0].Close != 101 {
		t.Fatalf("unexpected KuCoin rows: %+v", kucoinRows)
	}
}

// TestLayer31StructuredPreviewSuggestsPaths verifies live structured-feed preview exposes schema path suggestions for the UI.
func TestLayer31StructuredPreviewSuggestsPaths(t *testing.T) {
	var sample any
	if err := json.Unmarshal([]byte(`{"headline":"Risk alert","asset":{"symbol":"BTC"},"score":0.7,"url":"https://example.com/a","published_at":"2026-05-20T00:00:00Z"}`), &sample); err != nil {
		t.Fatalf("decode sample: %v", err)
	}
	paths := enumerateJSONPaths(sample, 4, 64)
	suggestions := suggestStructuredFeedPaths(paths)
	if len(suggestions["titlePath"]) == 0 || len(suggestions["subjectPath"]) == 0 || len(suggestions["probabilityPath"]) == 0 {
		t.Fatalf("expected title, subject, and probability suggestions, got paths=%v suggestions=%v", paths, suggestions)
	}
}

// TestLayer31WatchPresetCountsIncludeTradeflowSources verifies runtime preset status covers the new source families.
func TestLayer31WatchPresetCountsIncludeTradeflowSources(t *testing.T) {
	presets := newWatchPresets()
	presets.BinanceAggTradeSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTCUSDT"}}
	presets.OKXTradeSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTC-USDT"}}
	presets.KuCoinCandleSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTC-USDT"}}
	presets.BybitKlineSymbols = []config.ForecastingCryptoExchangeSymbol{{Symbol: "BTCUSDT"}}
	counts := presets.Counts()
	if counts.BinanceAggTradeSymbols != 1 || counts.OKXTradeSymbols != 1 || counts.KuCoinCandleSymbols != 1 || counts.BybitKlineSymbols != 1 {
		t.Fatalf("missing layer31 counts: %+v", counts)
	}
}

// containsString reports whether values contains needle.
func containsString(values []string, needle string) bool {
	for _, value := range values {
		if value == needle {
			return true
		}
	}
	return false
}
