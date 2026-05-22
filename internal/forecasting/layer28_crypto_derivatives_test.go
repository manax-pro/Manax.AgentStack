package forecasting

import (
	"math"
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestBinanceFuturesSampleBuildsDerivativesRiskObservation verifies order-book, funding, open-interest, and liquidation normalization.
func TestBinanceFuturesSampleBuildsDerivativesRiskObservation(t *testing.T) {
	depth := binanceFuturesDepthResponse{Bids: [][]string{{"100", "2"}, {"99", "1"}}, Asks: [][]string{{"101", "1"}, {"102", "1"}}, EventTime: 1700000000000}
	interest := binanceFuturesOpenInterestResponse{Symbol: "BTCUSDT", OpenInterest: "12345", Time: 1700000000000}
	premium := binanceFuturesPremiumIndexResponse{Symbol: "BTCUSDT", MarkPrice: "100.5", LastFundingRate: "0.001", Time: 1700000000000}
	orders := []binanceFuturesForceOrder{{Symbol: "BTCUSDT", Price: "100", OriginalQuantity: "3", ExecutedQuantity: "2"}}
	sample := binanceFuturesSample(config.ForecastingCryptoDerivativesSymbol{Symbol: "BTCUSDT", Name: "Bitcoin perpetual"}, depth, interest, premium, orders, 200, "https://fapi.binance.com/fapi/v1/premiumIndex?symbol=BTCUSDT", time.Now().UTC())
	observation, forecast := derivativesObservation(sample)
	if observation.Kind != "binance_futures" || forecast.SourceKind != "binance_futures" {
		t.Fatalf("unexpected kind: observation=%s forecast=%s", observation.Kind, forecast.SourceKind)
	}
	if sample.OrderBookImbalance <= 0 {
		t.Fatalf("expected positive bid imbalance, got %.4f", sample.OrderBookImbalance)
	}
	if sample.LiquidationNotional != 200 {
		t.Fatalf("unexpected liquidation notional: %.2f", sample.LiquidationNotional)
	}
	if forecast.Probability == nil || *forecast.Probability <= 0.2 {
		t.Fatalf("expected derivatives stress probability, got %+v", forecast.Probability)
	}
	if !containsSignal(observation.Signals, "funding_stress") || !containsSignal(observation.Signals, "liquidations") {
		t.Fatalf("expected funding and liquidation signals, got %#v", observation.Signals)
	}
}

// TestDefiLlamaStablecoinObservationBuildsFlowSignals verifies stablecoin supply-flow and peg-deviation scoring.
func TestDefiLlamaStablecoinObservationBuildsFlowSignals(t *testing.T) {
	asset := defiLlamaStablecoinAsset{ID: "1", Name: "Tether", Symbol: "USDT", Price: 0.997, PegType: "peggedUSD", Circulating: map[string]float64{"peggedUSD": 1000}, CirculatingPrevDay: map[string]float64{"peggedUSD": 900}, CirculatingPrevWeek: map[string]float64{"peggedUSD": 800}}
	observation, forecast := defiLlamaStablecoinObservation(config.ForecastingStablecoinFlow{Symbol: "USDT"}, asset, "https://stablecoins.llama.fi/stablecoins?includePrices=true", 200, time.Now().UTC())
	if observation.Kind != "defillama_stablecoin" || forecast.SourceKind != "defillama_stablecoin" {
		t.Fatalf("unexpected stablecoin kind: observation=%s forecast=%s", observation.Kind, forecast.SourceKind)
	}
	if !containsSignal(observation.Signals, "stablecoin_inflow") || !containsSignal(observation.Signals, "peg_stress") {
		t.Fatalf("expected inflow and peg stress signals, got %#v", observation.Signals)
	}
	if forecast.Probability == nil || *forecast.Probability <= 0.2 {
		t.Fatalf("expected stablecoin flow probability, got %+v", forecast.Probability)
	}
}

// TestCalibrationReportComputesBrierAndECE verifies formal calibration metrics over labeled outcomes.
func TestCalibrationReportComputesBrierAndECE(t *testing.T) {
	dataset := OutcomeDataset{Records: []OutcomeRecord{
		{SourceKind: "binance_futures", PredictedProbability: 0.9, Happened: true},
		{SourceKind: "binance_futures", PredictedProbability: 0.8, Happened: false},
		{SourceKind: "defillama_stablecoin", PredictedProbability: 0.2, Happened: false},
		{SourceKind: "defillama_stablecoin", PredictedProbability: 0.1, Happened: true},
	}}
	report := dataset.CalibrationReport(5)
	if report.Total != 4 || report.BucketCount == 0 {
		t.Fatalf("unexpected report counts: %+v", report)
	}
	if math.Abs(report.BrierScore-0.375) > 0.0001 {
		t.Fatalf("unexpected brier score: %.6f", report.BrierScore)
	}
	if report.ExpectedCalibrationError <= 0 {
		t.Fatalf("expected positive ECE, got %.6f", report.ExpectedCalibrationError)
	}
	if report.BySourceKind["binance_futures"].SampleCount != 2 {
		t.Fatalf("missing source report: %+v", report.BySourceKind)
	}
}

// containsSignal reports whether a normalized signal list contains the requested signal.
func containsSignal(signals []string, target string) bool {
	for _, signal := range signals {
		if signal == target {
			return true
		}
	}
	return false
}
