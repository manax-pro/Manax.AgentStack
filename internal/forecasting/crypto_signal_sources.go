package forecasting

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
)

// coinGeckoTrendingResponse contains CoinGecko's public trending-search payload.
type coinGeckoTrendingResponse struct {
	// Coins contains ranked trending coins from the last 24 hours.
	Coins []coinGeckoTrendingCoin `json:"coins"`
}

// coinGeckoTrendingCoin wraps a CoinGecko trending coin item.
type coinGeckoTrendingCoin struct {
	// Item contains the ranked trending coin fields.
	Item coinGeckoTrendingItem `json:"item"`
}

// coinGeckoTrendingItem contains the normalized subset of one trending CoinGecko coin.
type coinGeckoTrendingItem struct {
	// ID is the CoinGecko coin identifier.
	ID string `json:"id"`
	// Name is the provider display name.
	Name string `json:"name"`
	// Symbol is the compact asset symbol.
	Symbol string `json:"symbol"`
	// MarketCapRank is the current market-cap rank when available.
	MarketCapRank int `json:"market_cap_rank"`
	// Score is the provider trending rank score; lower ranks are stronger signals.
	Score int `json:"score"`
	// Data contains optional market metrics included in the trending payload.
	Data coinGeckoTrendingData `json:"data"`
}

// coinGeckoTrendingData contains optional market data inside a trending CoinGecko item.
type coinGeckoTrendingData struct {
	// Price is the latest provider price when present.
	Price float64 `json:"price"`
	// PriceChangePercentage24h stores quote-currency-specific 24-hour change values.
	PriceChangePercentage24h map[string]float64 `json:"price_change_percentage_24h"`
	// MarketCap is a human formatted market-cap string when returned by the provider.
	MarketCap string `json:"market_cap"`
	// TotalVolume is a human formatted volume string when returned by the provider.
	TotalVolume string `json:"total_volume"`
}

// coinGeckoGlobalResponse contains CoinGecko's global crypto-market data wrapper.
type coinGeckoGlobalResponse struct {
	// Data contains aggregate market, volume, dominance, and change metrics.
	Data coinGeckoGlobalData `json:"data"`
}

// coinGeckoGlobalData contains global crypto-market aggregate metrics.
type coinGeckoGlobalData struct {
	// ActiveCryptocurrencies is the number of assets tracked by the provider.
	ActiveCryptocurrencies int `json:"active_cryptocurrencies"`
	// Markets is the number of markets tracked by the provider.
	Markets int `json:"markets"`
	// TotalMarketCap contains market capitalization values keyed by quote currency.
	TotalMarketCap map[string]float64 `json:"total_market_cap"`
	// TotalVolume contains trading volume values keyed by quote currency.
	TotalVolume map[string]float64 `json:"total_volume"`
	// MarketCapPercentage contains dominance percentages keyed by asset symbol.
	MarketCapPercentage map[string]float64 `json:"market_cap_percentage"`
	// MarketCapChangePercentage24hUSD is the global USD market-cap change over 24 hours.
	MarketCapChangePercentage24hUSD float64 `json:"market_cap_change_percentage_24h_usd"`
}

// dexScreenerBoost contains one DEX Screener boosted-token row.
type dexScreenerBoost struct {
	// URL is the provider page for the token or promotion.
	URL string `json:"url"`
	// ChainID identifies the blockchain network.
	ChainID string `json:"chainId"`
	// TokenAddress identifies the token contract on the chain.
	TokenAddress string `json:"tokenAddress"`
	// Amount is the recent boost amount when provided.
	Amount float64 `json:"amount"`
	// TotalAmount is the cumulative boost amount when provided.
	TotalAmount float64 `json:"totalAmount"`
	// Description contains optional token or promotion text.
	Description string `json:"description"`
}

// geckoTerminalPoolResponse contains the GeckoTerminal pool response wrapper.
type geckoTerminalPoolResponse struct {
	// Data contains one DEX pool resource.
	Data geckoTerminalPoolResource `json:"data"`
}

// geckoTerminalPoolResource contains the resource identifier and pool attributes.
type geckoTerminalPoolResource struct {
	// ID is the provider resource identifier.
	ID string `json:"id"`
	// Type is the JSON:API resource type.
	Type string `json:"type"`
	// Attributes contains pool market, volume, transaction, and liquidity metrics.
	Attributes geckoTerminalPoolAttributes `json:"attributes"`
}

// geckoTerminalPoolAttributes contains the pool metrics used by the DEX liquidity watch.
type geckoTerminalPoolAttributes struct {
	// Name is the provider pool display name.
	Name string `json:"name"`
	// Address is the pool contract address.
	Address string `json:"address"`
	// BaseTokenPriceUSD is the base-token price encoded as text.
	BaseTokenPriceUSD string `json:"base_token_price_usd"`
	// QuoteTokenPriceUSD is the quote-token price encoded as text.
	QuoteTokenPriceUSD string `json:"quote_token_price_usd"`
	// ReserveInUSD is the pool liquidity/reserve value encoded as text.
	ReserveInUSD string `json:"reserve_in_usd"`
	// FDVUSD is the fully diluted valuation encoded as text.
	FDVUSD string `json:"fdv_usd"`
	// VolumeUSD contains volume windows keyed by interval, for example h1 and h24.
	VolumeUSD map[string]float64 `json:"volume_usd"`
	// PriceChangePercentage contains percentage-change windows keyed by interval.
	PriceChangePercentage map[string]string `json:"price_change_percentage"`
	// Transactions contains buy/sell transaction counts keyed by interval.
	Transactions map[string]geckoTerminalTransactionWindow `json:"transactions"`
}

// geckoTerminalTransactionWindow contains buy and sell counts for one interval.
type geckoTerminalTransactionWindow struct {
	// Buys is the number of buy transactions in the interval.
	Buys int `json:"buys"`
	// Sells is the number of sell transactions in the interval.
	Sells int `json:"sells"`
}

// alternativeFearGreedResponse contains Alternative.me's Fear and Greed Index payload.
type alternativeFearGreedResponse struct {
	// Name is the provider index name.
	Name string `json:"name"`
	// Data contains one or more index rows.
	Data []alternativeFearGreedPoint `json:"data"`
	// Metadata contains provider-side error information.
	Metadata map[string]any `json:"metadata"`
}

// alternativeFearGreedPoint contains one Fear and Greed Index row.
type alternativeFearGreedPoint struct {
	// Value is the 0-100 index value encoded as text.
	Value string `json:"value"`
	// ValueClassification is the provider sentiment class.
	ValueClassification string `json:"value_classification"`
	// Timestamp is the provider Unix timestamp encoded as text.
	Timestamp string `json:"timestamp"`
	// TimeUntilUpdate is the provider update countdown encoded as text.
	TimeUntilUpdate string `json:"time_until_update"`
}

// hackerNewsSearchResponse contains Algolia Hacker News search results.
type hackerNewsSearchResponse struct {
	// Hits contains matched stories and comments.
	Hits []hackerNewsHit `json:"hits"`
	// NbHits is the total number of matches reported by Algolia.
	NbHits int `json:"nbHits"`
}

// hackerNewsHit contains one Hacker News search hit.
type hackerNewsHit struct {
	// Title is the story title when the hit is a story.
	Title string `json:"title"`
	// StoryTitle is the parent story title when the hit is a comment.
	StoryTitle string `json:"story_title"`
	// URL is the linked story URL when available.
	URL string `json:"url"`
	// Author is the Hacker News account name.
	Author string `json:"author"`
	// Points is the story score when available.
	Points int `json:"points"`
	// NumComments is the story comment count when available.
	NumComments int `json:"num_comments"`
	// CreatedAtUnix is the hit creation timestamp in Unix seconds.
	CreatedAtUnix int64 `json:"created_at_i"`
}

// githubRepositoryActivityResponse contains GitHub repository-level activity metadata.
type githubRepositoryActivityResponse struct {
	// FullName is the owner/name repository identifier.
	FullName string `json:"full_name"`
	// HTMLURL is the browser URL for the repository.
	HTMLURL string `json:"html_url"`
	// StargazersCount is the current star count.
	StargazersCount int `json:"stargazers_count"`
	// ForksCount is the current fork count.
	ForksCount int `json:"forks_count"`
	// OpenIssuesCount is the current open issues count.
	OpenIssuesCount int `json:"open_issues_count"`
	// PushedAt is the last pushed timestamp.
	PushedAt string `json:"pushed_at"`
}

// githubCommitActivity contains the subset of a GitHub commit row used for developer-activity scoring.
type githubCommitActivity struct {
	// SHA is the commit identifier.
	SHA string `json:"sha"`
	// Commit contains author and message metadata.
	Commit githubCommitActivityDetail `json:"commit"`
}

// githubCommitActivityDetail contains commit-message and timestamp metadata.
type githubCommitActivityDetail struct {
	// Message is the commit subject and body.
	Message string `json:"message"`
	// Author contains the commit author timestamp.
	Author githubCommitActivityActor `json:"author"`
}

// githubCommitActivityActor contains a commit actor timestamp.
type githubCommitActivityActor struct {
	// Date is the commit timestamp.
	Date time.Time `json:"date"`
}

// fetchCoinGeckoTrending collects CoinGecko trending-search coins as social-interest crypto signals.
func (i *Ingestor) fetchCoinGeckoTrending(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinGeckoTrendingWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.CoinGeckoTrendingWatches {
		endpoint := withPath(i.endpoints.CoinGeckoBaseURL, "/api/v3/search/trending")
		var response coinGeckoTrendingResponse
		status, err := i.getJSON(ctx, "coingecko_trending", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := coinGeckoTrendingForecasts(watch, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinGeckoTrendingForecasts converts one trending-search payload into ranked social-interest forecasts.
func coinGeckoTrendingForecasts(watch config.ForecastingCoinGeckoTrendingWatch, response coinGeckoTrendingResponse, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	limit := watch.MaxItems
	if limit <= 0 || limit > 15 {
		limit = 15
	}
	label := nonEmpty(watch.Name, "CoinGecko trending crypto assets")
	observations := make([]SourceObservation, 0, minInt(len(response.Coins), limit))
	forecasts := make([]assistant.ForecastItem, 0, minInt(len(response.Coins), limit))
	for index, coin := range response.Coins {
		if index >= limit {
			break
		}
		item := coin.Item
		id := strings.ToLower(strings.TrimSpace(nonEmpty(item.ID, item.Symbol)))
		if id == "" {
			continue
		}
		assetLabel := nonEmpty(item.Name, strings.ToUpper(item.Symbol))
		change := item.Data.PriceChangePercentage24h[strings.ToLower(nonEmpty(watch.QuoteCurrency, "usd"))]
		probability := clamp01(0.18 + math.Max(0, float64(limit-index))/float64(limit)*0.40 + math.Min(math.Abs(change)/30, 0.22))
		summary := fmt.Sprintf("CoinGecko trending search signal for %s under %s: rank %d, symbol %s, market-cap rank %d, 24h change %.2f%%. This is a social/attention signal, not a deterministic price forecast.", assetLabel, label, index+1, strings.ToUpper(item.Symbol), item.MarketCapRank, change)
		observation := SourceObservation{Kind: "coingecko_trending", Subject: id, Title: "Crypto social-interest watch: " + assetLabel, Summary: summary, URL: "https://www.coingecko.com/en/coins/" + url.PathEscape(id), SourceName: "CoinGecko Trending", DedupKey: "coingecko_trending:" + normalizeDedupeKey(id), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(limit-index, limit, 0.76), Probability: &probability, Signals: normalizeSignals(append(cryptoSignals("coingecko_trending", change, 0, 0), "social_volume", "trending_search")), Provenance: Provenance{Adapter: "coingecko_trending", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coingecko-trending-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-coingecko-trending-"+shortHash(id, 12), nonEmpty(watch.Horizon, "24h"), 30*time.Minute))
	}
	return observations, forecasts
}

// fetchCoinGeckoGlobal collects global crypto-market aggregate data.
func (i *Ingestor) fetchCoinGeckoGlobal(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.CoinGeckoGlobalWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.CoinGeckoGlobalWatches {
		endpoint := withPath(i.endpoints.CoinGeckoBaseURL, "/api/v3/global")
		var response coinGeckoGlobalResponse
		status, err := i.getJSON(ctx, "coingecko_global", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := coinGeckoGlobalForecast(watch, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// coinGeckoGlobalForecast converts aggregate market data into a broad market-regime forecast.
func coinGeckoGlobalForecast(watch config.ForecastingCoinGeckoGlobalWatch, response coinGeckoGlobalResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	quote := strings.ToLower(nonEmpty(watch.QuoteCurrency, "usd"))
	marketCap := response.Data.TotalMarketCap[quote]
	volume := response.Data.TotalVolume[quote]
	change := response.Data.MarketCapChangePercentage24hUSD
	btcDominance := response.Data.MarketCapPercentage["btc"]
	probability := cryptoVolatilityProbability(change, volume, 0)
	label := nonEmpty(watch.Name, "global crypto market")
	summary := fmt.Sprintf("CoinGecko global crypto market signal for %s: market cap %.2f %s, volume %.2f %s, 24h market-cap change %.2f%%, BTC dominance %.2f%%, active assets %d, markets %d.", label, marketCap, strings.ToUpper(quote), volume, strings.ToUpper(quote), change, btcDominance, response.Data.ActiveCryptocurrencies, response.Data.Markets)
	observation := SourceObservation{Kind: "coingecko_global", Subject: normalizeDedupeKey(label), Title: "Global crypto market-regime watch: " + label, Summary: summary, URL: "https://www.coingecko.com/", SourceName: "CoinGecko Global", DedupKey: "coingecko_global:" + normalizeDedupeKey(label), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(4, 4, 0.78), Probability: &probability, Signals: normalizeSignals(append(cryptoSignals("coingecko_global", change, volume, 0), "market_regime", "global_market_cap")), Provenance: Provenance{Adapter: "coingecko_global", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "coingecko-global-v1"}}
	return observation, forecastFromObservation(observation, "live-coingecko-global-"+shortHash(label, 12), nonEmpty(watch.Horizon, "24h"), 30*time.Minute)
}

// fetchDexScreenerBoosts collects DEX Screener boosted-token lists.
func (i *Ingestor) fetchDexScreenerBoosts(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.DexScreenerBoostWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.DexScreenerBoostWatches {
		path := "/token-boosts/latest/v1"
		if strings.EqualFold(strings.TrimSpace(watch.Mode), "top") {
			path = "/token-boosts/top/v1"
		}
		endpoint := withPath(i.endpoints.DexScreenerBaseURL, path)
		var response []dexScreenerBoost
		status, err := i.getJSON(ctx, "dexscreener_boosts", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		obs, items := dexScreenerBoostForecasts(watch, response, endpoint, status, time.Now().UTC())
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts, joinFailures(failures)
}

// dexScreenerBoostForecasts converts boosted-token rows into early-attention DEX forecasts.
func dexScreenerBoostForecasts(watch config.ForecastingDexScreenerBoostWatch, response []dexScreenerBoost, endpoint string, status int, now time.Time) ([]SourceObservation, []assistant.ForecastItem) {
	limit := watch.MaxItems
	if limit <= 0 || limit > 30 {
		limit = 20
	}
	chainFilter := strings.ToLower(strings.TrimSpace(watch.ChainID))
	observations := make([]SourceObservation, 0, minInt(len(response), limit))
	forecasts := make([]assistant.ForecastItem, 0, minInt(len(response), limit))
	for _, item := range response {
		if len(observations) >= limit {
			break
		}
		if chainFilter != "" && strings.ToLower(strings.TrimSpace(item.ChainID)) != chainFilter {
			continue
		}
		subject := strings.ToLower(strings.TrimSpace(item.ChainID + ":" + item.TokenAddress))
		if subject == ":" || strings.TrimSpace(item.TokenAddress) == "" {
			continue
		}
		probability := clamp01(0.18 + math.Min(math.Log10(item.TotalAmount+1)/8, 0.28) + math.Min(math.Log10(item.Amount+1)/8, 0.18))
		label := nonEmpty(watch.Name, "DEX Screener boosted tokens")
		summary := fmt.Sprintf("DEX Screener boost signal for %s under %s: chain %s, token %s, amount %.2f, total amount %.2f. Boosts are paid/attention signals and require independent liquidity validation.", subject, label, item.ChainID, item.TokenAddress, item.Amount, item.TotalAmount)
		observation := SourceObservation{Kind: "dexscreener_boosts", Subject: subject, Title: "DEX boosted-token watch: " + subject, Summary: summary, URL: nonEmpty(item.URL, "https://dexscreener.com/"+url.PathEscape(item.ChainID)+"/"+url.PathEscape(item.TokenAddress)), SourceName: "DEX Screener", DedupKey: "dexscreener_boosts:" + normalizeDedupeKey(subject), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(len(observations)+1, limit, 0.70), Probability: &probability, Signals: normalizeSignals([]string{"crypto", "dex", "boosted_token", "social_volume", "paid_attention", "pump_watch", "dexscreener"}), Provenance: Provenance{Adapter: "dexscreener_boosts", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "dexscreener-boosts-v1"}}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecastFromObservation(observation, "live-dexscreener-boost-"+shortHash(subject, 12), nonEmpty(watch.Horizon, "24h"), 30*time.Minute))
	}
	return observations, forecasts
}

// fetchGeckoTerminalPools collects GeckoTerminal DEX pool liquidity and transaction metrics.
func (i *Ingestor) fetchGeckoTerminalPools(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.GeckoTerminalPools) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, pool := range cfg.GeckoTerminalPools {
		network := strings.TrimSpace(pool.Network)
		address := strings.TrimSpace(pool.PoolAddress)
		if network == "" || address == "" {
			continue
		}
		endpoint := withPath(i.endpoints.GeckoTerminalBaseURL, "/api/v2/networks/"+url.PathEscape(network)+"/pools/"+url.PathEscape(address))
		var response geckoTerminalPoolResponse
		status, err := i.getJSON(ctx, "geckoterminal_pool", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := geckoTerminalPoolForecast(pool, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// geckoTerminalPoolForecast converts one GeckoTerminal pool payload into a DEX-liquidity forecast.
func geckoTerminalPoolForecast(pool config.ForecastingGeckoTerminalPool, response geckoTerminalPoolResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	attributes := response.Data.Attributes
	name := nonEmpty(pool.Name, nonEmpty(attributes.Name, pool.Network+":"+pool.PoolAddress))
	price := parseFloatLoose(attributes.BaseTokenPriceUSD)
	liquidity := parseFloatLoose(attributes.ReserveInUSD)
	volume24h := attributes.VolumeUSD["h24"]
	change24h := parseFloatLoose(attributes.PriceChangePercentage["h24"])
	transactions := attributes.Transactions["h24"]
	tradeCount := transactions.Buys + transactions.Sells
	buyRatio := 0.0
	if tradeCount > 0 {
		buyRatio = float64(transactions.Buys) / float64(tradeCount)
	}
	probability := clamp01(cryptoVolatilityProbability(change24h, volume24h, tradeCount) + math.Min(math.Abs(buyRatio-0.5), 0.18) + math.Min(math.Log10(liquidity+1)/50, 0.08))
	subject := strings.ToLower(nonEmpty(attributes.Address, pool.PoolAddress))
	summary := fmt.Sprintf("GeckoTerminal DEX pool signal for %s: price %.8f USD, liquidity %.2f USD, 24h volume %.2f USD, 24h change %.2f%%, buys %d, sells %d.", name, price, liquidity, volume24h, change24h, transactions.Buys, transactions.Sells)
	observation := SourceObservation{Kind: "geckoterminal_pool", Subject: subject, Title: "DEX pool liquidity watch: " + name, Summary: summary, URL: "https://www.geckoterminal.com/" + url.PathEscape(pool.Network) + "/pools/" + url.PathEscape(subject), SourceName: "GeckoTerminal", DedupKey: "geckoterminal_pool:" + normalizeDedupeKey(pool.Network+":"+subject), Fingerprint: shortHash(summary, 24), ObservedAt: now, Confidence: payloadConfidence(5, 6, 0.74), Probability: &probability, Signals: normalizeSignals(append(cryptoSignals("geckoterminal", change24h, volume24h, tradeCount), "dex", "liquidity", "on_chain_flow", "pool_activity")), Provenance: Provenance{Adapter: "geckoterminal_pool", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "geckoterminal-pool-v1"}}
	return observation, forecastFromObservation(observation, "live-geckoterminal-pool-"+shortHash(pool.Network+":"+subject, 12), nonEmpty(pool.Horizon, "24h"), 30*time.Minute)
}

// fetchAlternativeFearGreed collects the free Alternative.me crypto sentiment index.
func (i *Ingestor) fetchAlternativeFearGreed(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.AlternativeFearGreedWatches) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.AlternativeFearGreedWatches {
		endpoint := queryURL(withPath(i.endpoints.AlternativeMeBaseURL, "/fng/"), url.Values{"limit": {"1"}, "format": {"json"}})
		var response alternativeFearGreedResponse
		status, err := i.getJSON(ctx, "alternative_fng", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast, err := alternativeFearGreedForecast(watch, response, endpoint, status, time.Now().UTC())
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// alternativeFearGreedForecast converts one index row into a broad crypto sentiment forecast.
func alternativeFearGreedForecast(watch config.ForecastingAlternativeFearGreedWatch, response alternativeFearGreedResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem, error) {
	if len(response.Data) == 0 {
		return SourceObservation{}, assistant.ForecastItem{}, fmt.Errorf("Alternative.me Fear and Greed response contained no data")
	}
	point := response.Data[0]
	value := parseFloatLoose(point.Value)
	publishedAt := unixTimePtr(int64(parseFloatLoose(point.Timestamp)))
	extremity := math.Abs(value-50) / 50
	probability := clamp01(0.15 + extremity*0.55)
	label := nonEmpty(watch.Name, "crypto fear and greed")
	summary := fmt.Sprintf("Alternative.me Fear and Greed signal for %s: index %.0f/100 classified as %s. Extremes can mark sentiment crowding; this is not a directional trading forecast.", label, value, point.ValueClassification)
	observation := SourceObservation{Kind: "alternative_fng", Subject: normalizeDedupeKey(label), Title: "Crypto sentiment watch: " + label, Summary: summary, URL: "https://alternative.me/crypto/fear-and-greed-index/", SourceName: "Alternative.me Fear and Greed", DedupKey: "alternative_fng:" + normalizeDedupeKey(label), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: freshnessConfidence(publishedAt, now, 36*time.Hour, 0.72), Probability: &probability, Signals: normalizeSignals([]string{"crypto", "sentiment", "fear_greed", "social_volume", "market_regime", "alternative_me"}), Provenance: Provenance{Adapter: "alternative_fng", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "alternative-fng-v1"}}
	return observation, forecastFromObservation(observation, "live-alternative-fng-"+shortHash(label, 12), nonEmpty(watch.Horizon, "24h"), 6*time.Hour), nil
}

// fetchHackerNewsQueries collects developer-community discussion volume for configured crypto or technology queries.
func (i *Ingestor) fetchHackerNewsQueries(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.HackerNewsQueries) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, watch := range cfg.HackerNewsQueries {
		query := strings.TrimSpace(watch.Query)
		if query == "" {
			continue
		}
		limit := watch.MaxHits
		if limit <= 0 || limit > 50 {
			limit = 20
		}
		values := url.Values{"query": {query}, "tags": {"story"}, "hitsPerPage": {strconv.Itoa(limit)}}
		endpoint := queryURL(withPath(i.endpoints.HackerNewsAlgoliaBaseURL, "/api/v1/search"), values)
		var response hackerNewsSearchResponse
		status, err := i.getJSON(ctx, "hackernews_social", endpoint, &response)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		observation, forecast := hackerNewsForecast(watch, response, endpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// hackerNewsForecast converts Hacker News discussion volume into a developer-social attention signal.
func hackerNewsForecast(watch config.ForecastingHackerNewsQuery, response hackerNewsSearchResponse, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	maxPoints := 0
	comments := 0
	latest := time.Time{}
	for _, hit := range response.Hits {
		if hit.Points > maxPoints {
			maxPoints = hit.Points
		}
		comments += maxInt(hit.NumComments, 0)
		if hit.CreatedAtUnix > 0 {
			created := time.Unix(hit.CreatedAtUnix, 0).UTC()
			if created.After(latest) {
				latest = created
			}
		}
	}
	publishedAt := (*time.Time)(nil)
	if !latest.IsZero() {
		publishedAt = &latest
	}
	probability := clamp01(0.12 + math.Min(float64(response.NbHits)/250, 0.30) + math.Min(math.Log10(float64(maxPoints)+1)/8, 0.20) + math.Min(math.Log10(float64(comments)+1)/8, 0.18))
	label := nonEmpty(watch.Name, watch.Query)
	summary := fmt.Sprintf("Hacker News social-volume signal for %s: %d total matches, %d sampled hits, maximum story score %d, sampled comments %d. This captures developer-community attention, not market causality.", label, response.NbHits, len(response.Hits), maxPoints, comments)
	observation := SourceObservation{Kind: "hackernews_social", Subject: normalizeDedupeKey(label), Title: "Developer social-volume watch: " + label, Summary: summary, URL: "https://hn.algolia.com/?q=" + url.QueryEscape(watch.Query), SourceName: "Hacker News Algolia", DedupKey: "hackernews_social:" + normalizeDedupeKey(label), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: publishedAt, Confidence: payloadConfidence(len(response.Hits), maxInt(watch.MaxHits, 10), 0.68), Probability: &probability, Signals: normalizeSignals([]string{"crypto", "developer_activity", "social_volume", "hackernews", "community_attention"}), Provenance: Provenance{Adapter: "hackernews_social", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "hackernews-social-v1"}}
	return observation, forecastFromObservation(observation, "live-hackernews-"+shortHash(label, 12), nonEmpty(watch.Horizon, "24h"), 2*time.Hour)
}

// fetchGitHubActivity collects repository activity signals for crypto and infrastructure projects.
func (i *Ingestor) fetchGitHubActivity(ctx context.Context) ([]SourceObservation, []assistant.ForecastItem, error) {
	cfg := i.activeConfig()
	if len(cfg.GitHubActivityRepositories) == 0 {
		return nil, nil, nil
	}
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	var failures []string
	for _, repo := range cfg.GitHubActivityRepositories {
		owner := strings.TrimSpace(repo.Owner)
		name := strings.TrimSpace(repo.Name)
		if owner == "" || name == "" {
			continue
		}
		repoEndpoint := withPath(i.endpoints.GitHubBaseURL, "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name))
		var repoResponse githubRepositoryActivityResponse
		status, err := i.getJSON(ctx, "github_activity", repoEndpoint, &repoResponse)
		if err != nil {
			failures = append(failures, err.Error())
			continue
		}
		since := time.Now().UTC().Add(-7 * 24 * time.Hour).Format(time.RFC3339)
		commitsEndpoint := queryURL(withPath(i.endpoints.GitHubBaseURL, "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name)+"/commits"), url.Values{"per_page": {"30"}, "since": {since}})
		var commits []githubCommitActivity
		commitStatus, err := i.getJSON(ctx, "github_activity", commitsEndpoint, &commits)
		if err != nil {
			failures = append(failures, err.Error())
		}
		if commitStatus != 0 {
			status = commitStatus
		}
		observation, forecast := githubActivityForecast(repo, repoResponse, commits, repoEndpoint, status, time.Now().UTC())
		observations = append(observations, observation)
		forecasts = append(forecasts, forecast)
	}
	return observations, forecasts, joinFailures(failures)
}

// githubActivityForecast converts GitHub repository and commit metadata into a developer-activity forecast.
func githubActivityForecast(repo config.ForecastingGitHubActivityRepository, meta githubRepositoryActivityResponse, commits []githubCommitActivity, endpoint string, status int, now time.Time) (SourceObservation, assistant.ForecastItem) {
	subject := strings.ToLower(nonEmpty(meta.FullName, repo.Owner+"/"+repo.Name))
	pushedAt := parseFlexibleTime(meta.PushedAt)
	commitCount := len(commits)
	probability := clamp01(0.12 + math.Min(float64(commitCount)/30, 0.35) + math.Min(math.Log10(float64(meta.StargazersCount)+1)/12, 0.20) + freshnessConfidence(pushedAt, now, 14*24*time.Hour, 0.20))
	label := nonEmpty(repo.DisplayName, subject)
	summary := fmt.Sprintf("GitHub developer-activity signal for %s: %d commits sampled over the last 7 days, %d stars, %d forks, %d open issues, last push %s. Developer activity is a project-momentum signal, not a direct price forecast.", label, commitCount, meta.StargazersCount, meta.ForksCount, meta.OpenIssuesCount, nonEmpty(meta.PushedAt, "unknown"))
	observation := SourceObservation{Kind: "github_activity", Subject: subject, Title: "Developer-activity watch: " + label, Summary: summary, URL: nonEmpty(meta.HTMLURL, "https://github.com/"+subject), SourceName: "GitHub Activity", DedupKey: "github_activity:" + normalizeDedupeKey(subject), Fingerprint: shortHash(summary, 24), ObservedAt: now, PublishedAt: pushedAt, Confidence: freshnessConfidence(pushedAt, now, 14*24*time.Hour, 0.72), Probability: &probability, Signals: normalizeSignals([]string{"crypto", "developer_activity", "github", "repository_activity", "project_momentum"}), Provenance: Provenance{Adapter: "github_activity", Endpoint: sanitizeEndpoint(endpoint), HTTPStatus: status, RetrievedAt: now, NormalizerVersion: "github-activity-v1"}}
	return observation, forecastFromObservation(observation, "live-github-activity-"+shortHash(subject, 12), nonEmpty(repo.Horizon, "7d"), 6*time.Hour)
}

// firstSortedFloat returns the first float value by deterministic key order.
func firstSortedFloat(values map[string]float64) float64 {
	if len(values) == 0 {
		return 0
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return values[keys[0]]
}

// requestJSONWithUserAgent customizes a request with a provider-specific User-Agent header.
func requestJSONWithUserAgent(userAgent string) func(*http.Request) {
	return func(request *http.Request) {
		if strings.TrimSpace(userAgent) != "" {
			request.Header.Set("User-Agent", strings.TrimSpace(userAgent))
		}
	}
}
