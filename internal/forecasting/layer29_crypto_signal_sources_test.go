package forecasting

import (
	"testing"
	"time"

	"manax/agent-stack/internal/config"
)

// TestCoinGeckoTrendingBuildsAttentionForecasts verifies that trending-search payloads become bounded attention forecasts.
func TestCoinGeckoTrendingBuildsAttentionForecasts(t *testing.T) {
	now := time.Now().UTC()
	response := coinGeckoTrendingResponse{Coins: []coinGeckoTrendingCoin{
		{Item: coinGeckoTrendingItem{
			ID:            "bitcoin",
			Name:          "Bitcoin",
			Symbol:        "BTC",
			MarketCapRank: 1,
			Score:         1,
			Data: coinGeckoTrendingData{
				Price:                    100000,
				PriceChangePercentage24h: map[string]float64{"usd": 4.2},
				MarketCap:                "$1.9T",
				TotalVolume:              "$80B",
			},
		}},
	}}
	observations, forecasts := coinGeckoTrendingForecasts(config.ForecastingCoinGeckoTrendingWatch{Name: "Trending", QuoteCurrency: "usd", MaxItems: 5}, response, "https://api.coingecko.com/api/v3/search/trending", 200, now)
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("expected one trending observation and forecast, got %d/%d", len(observations), len(forecasts))
	}
	if forecasts[0].SourceKind != "coingecko_trending" || !containsSignal(forecasts[0].Signals, "social_volume") {
		t.Fatalf("unexpected trending forecast: %+v", forecasts[0])
	}
	if forecasts[0].Probability == nil || *forecasts[0].Probability <= 0.2 {
		t.Fatalf("expected bounded attention probability, got %+v", forecasts[0].Probability)
	}
}

// TestDexScreenerBoostsBuildPumpWatchSignals verifies that paid-boost payloads are normalized as promotional attention signals.
func TestDexScreenerBoostsBuildPumpWatchSignals(t *testing.T) {
	now := time.Now().UTC()
	response := []dexScreenerBoost{{URL: "https://dexscreener.com/solana/example", ChainID: "solana", TokenAddress: "So11111111111111111111111111111111111111112", Amount: 10, TotalAmount: 100, Description: "Boosted token"}}
	observations, forecasts := dexScreenerBoostForecasts(config.ForecastingDexScreenerBoostWatch{Name: "Latest boosts", Mode: "latest", MaxItems: 5}, response, "https://api.dexscreener.com/token-boosts/latest/v1", 200, now)
	if len(observations) != 1 || len(forecasts) != 1 {
		t.Fatalf("expected one boost observation and forecast, got %d/%d", len(observations), len(forecasts))
	}
	if forecasts[0].SourceKind != "dexscreener_boosts" || !containsSignal(forecasts[0].Signals, "pump_watch") || !containsSignal(forecasts[0].Signals, "paid_attention") {
		t.Fatalf("unexpected boost forecast signals: %+v", forecasts[0])
	}
}

// TestGeckoTerminalPoolBuildsLiquidityForecast verifies DEX-pool normalization for liquidity and transaction pressure.
func TestGeckoTerminalPoolBuildsLiquidityForecast(t *testing.T) {
	now := time.Now().UTC()
	response := geckoTerminalPoolResponse{Data: geckoTerminalPoolResource{ID: "eth_0xpool", Attributes: geckoTerminalPoolAttributes{Name: "WETH / USDC", BaseTokenPriceUSD: "2500", QuoteTokenPriceUSD: "1", ReserveInUSD: "1500000", VolumeUSD: map[string]float64{"h24": 500000}, PriceChangePercentage: map[string]string{"h24": "9.5"}, Transactions: map[string]geckoTerminalTransactionWindow{"h24": {Buys: 180, Sells: 90}}}}}
	observation, forecast := geckoTerminalPoolForecast(config.ForecastingGeckoTerminalPool{Name: "ETH pool", Network: "eth", PoolAddress: "0xpool", Horizon: "24h"}, response, "https://api.geckoterminal.com/api/v2/networks/eth/pools/0xpool", 200, now)
	if observation.Kind != "geckoterminal_pool" || forecast.SourceKind != "geckoterminal_pool" {
		t.Fatalf("unexpected pool kind: observation=%s forecast=%s", observation.Kind, forecast.SourceKind)
	}
	if !containsSignal(forecast.Signals, "liquidity") || !containsSignal(forecast.Signals, "pool_activity") {
		t.Fatalf("expected liquidity and buy-pressure signals, got %#v", forecast.Signals)
	}
}

// TestSentimentSocialAndDeveloperActivitySources verifies sentiment, social-volume, and GitHub activity normalizers.
func TestSentimentSocialAndDeveloperActivitySources(t *testing.T) {
	now := time.Now().UTC()
	fearObservation, fearForecast, err := alternativeFearGreedForecast(config.ForecastingAlternativeFearGreedWatch{Name: "Fear and Greed"}, alternativeFearGreedResponse{Data: []alternativeFearGreedPoint{{Value: "84", ValueClassification: "Extreme Greed", Timestamp: "1700000000"}}}, "https://api.alternative.me/fng/?limit=1&format=json", 200, now)
	if err != nil {
		t.Fatalf("fear and greed normalization failed: %v", err)
	}
	if fearObservation.Kind != "alternative_fng" || !containsSignal(fearForecast.Signals, "fear_greed") {
		t.Fatalf("unexpected fear and greed forecast: %+v", fearForecast)
	}

	hnObservation, hnForecast := hackerNewsForecast(config.ForecastingHackerNewsQuery{Name: "HN crypto", Query: "bitcoin", MaxHits: 20}, hackerNewsSearchResponse{Hits: []hackerNewsHit{{Title: "Bitcoin scaling", URL: "https://example.test", Points: 120, NumComments: 50, CreatedAtUnix: now.Unix()}}}, "https://hn.algolia.com/api/v1/search?query=bitcoin", 200, now)
	if hnObservation.Kind != "hackernews_social" || !containsSignal(hnForecast.Signals, "social_volume") {
		t.Fatalf("unexpected HN forecast: %+v", hnForecast)
	}

	commitTime := now.Add(-2 * time.Hour)
	githubObservation, githubForecast := githubActivityForecast(config.ForecastingGitHubActivityRepository{Owner: "bitcoin", Name: "bitcoin", DisplayName: "Bitcoin Core"}, githubRepositoryActivityResponse{FullName: "bitcoin/bitcoin", HTMLURL: "https://github.com/bitcoin/bitcoin", StargazersCount: 80000, ForksCount: 36000, OpenIssuesCount: 1000, PushedAt: now.Format(time.RFC3339)}, []githubCommitActivity{{SHA: "abc", Commit: githubCommitActivityDetail{Author: githubCommitActivityActor{Date: commitTime}}}}, "https://api.github.com/repos/bitcoin/bitcoin", 200, now)
	if githubObservation.Kind != "github_activity" || !containsSignal(githubForecast.Signals, "developer_activity") {
		t.Fatalf("unexpected GitHub activity forecast: %+v", githubForecast)
	}
}
