package forecasting

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// Default endpoint constants used by the public-source adapters.
const (
	// defaultWeatherBaseURL is the Open-Meteo API origin used for keyless weather forecast ingestion.
	defaultWeatherBaseURL = "https://api.open-meteo.com"
	// defaultCoinGeckoBaseURL is the CoinGecko public API origin used for keyless crypto price ingestion.
	defaultCoinGeckoBaseURL = "https://api.coingecko.com"
	// defaultGitHubBaseURL is the GitHub REST API origin used for public latest-release checks.
	defaultGitHubBaseURL = "https://api.github.com"
	// defaultGDELTBaseURL is the GDELT DOC API origin used for public news-volume monitoring.
	defaultGDELTBaseURL = "https://api.gdeltproject.org"
	// defaultOpenWeatherBaseURL is the OpenWeather API origin used for optional keyed weather-alert ingestion.
	defaultOpenWeatherBaseURL = "https://api.openweathermap.org"
	// defaultAlphaVantageBaseURL is the Alpha Vantage API origin used for optional keyed market quote ingestion.
	defaultAlphaVantageBaseURL = "https://www.alphavantage.co"
	// defaultFinnhubBaseURL is the Finnhub API origin used for optional keyed market quote ingestion.
	defaultFinnhubBaseURL = "https://finnhub.io"
	// defaultFrankfurterBaseURL is the Frankfurter API origin used for keyless currency exchange-rate ingestion.
	defaultFrankfurterBaseURL = "https://api.frankfurter.app"
	// defaultCoinCapBaseURL is the CoinCap API origin used as a keyless crypto-market fallback.
	defaultCoinCapBaseURL = "https://api.coincap.io"
	// defaultBinanceBaseURL is the Binance Spot API origin used for public exchange ticker signals.
	defaultBinanceBaseURL = "https://api.binance.com"
	// defaultBinanceFuturesBaseURL is the Binance USD-M Futures API origin used for public derivatives-market signals.
	defaultBinanceFuturesBaseURL = "https://fapi.binance.com"
	// defaultCoinbaseBaseURL is the Coinbase Exchange API origin used for public exchange ticker signals.
	defaultCoinbaseBaseURL = "https://api.exchange.coinbase.com"
	// defaultKrakenBaseURL is the Kraken Spot REST API origin used for public exchange ticker signals.
	defaultKrakenBaseURL = "https://api.kraken.com"
	// defaultCoinPaprikaBaseURL is the CoinPaprika API origin used for public crypto-asset ticker signals.
	defaultCoinPaprikaBaseURL = "https://api.coinpaprika.com"
	// defaultCoinloreBaseURL is the CoinLore API origin used for public crypto-asset ticker signals.
	defaultCoinloreBaseURL = "https://api.coinlore.net"
	// defaultDefiLlamaBaseURL is the DefiLlama free API origin used for DeFi price signals.
	defaultDefiLlamaBaseURL = "https://coins.llama.fi"
	// defaultDefiLlamaStablecoinsBaseURL is the DefiLlama stablecoin API origin used for peg and supply-flow signals.
	defaultDefiLlamaStablecoinsBaseURL = "https://stablecoins.llama.fi"
	// defaultDefiLlamaTVLBaseURL is the DefiLlama TVL API origin used for protocol-level liquidity-flow signals.
	defaultDefiLlamaTVLBaseURL = "https://api.llama.fi"
	// defaultCryptoCompareBaseURL is the CryptoCompare API origin used for optional keyed crypto data.
	defaultCryptoCompareBaseURL = "https://min-api.cryptocompare.com"
	// defaultOKXBaseURL is the OKX public REST origin used for spot ticker signals.
	defaultOKXBaseURL = "https://www.okx.com"
	// defaultKuCoinBaseURL is the KuCoin public REST origin used for spot market statistics.
	defaultKuCoinBaseURL = "https://api.kucoin.com"
	// defaultBybitBaseURL is the Bybit public REST origin used for V5 spot ticker signals.
	defaultBybitBaseURL = "https://api.bybit.com"
	// defaultBitfinexBaseURL is the Bitfinex public REST origin used for V2 ticker signals.
	defaultBitfinexBaseURL = "https://api-pub.bitfinex.com"
	// defaultBitstampBaseURL is the Bitstamp public REST origin used for ticker signals.
	defaultBitstampBaseURL = "https://www.bitstamp.net"
	// defaultGateIOBaseURL is the Gate.io public REST origin used for spot ticker signals.
	defaultGateIOBaseURL = "https://api.gateio.ws"
	// defaultMEXCBaseURL is the MEXC public REST origin used for spot ticker signals.
	defaultMEXCBaseURL = "https://api.mexc.com"
	// defaultCoinMarketCapBaseURL is the CoinMarketCap API origin used for keyed latest-quote data.
	defaultCoinMarketCapBaseURL = "https://pro-api.coinmarketcap.com"
	// defaultUSGSEarthquakeBaseURL is the USGS origin used for keyless earthquake GeoJSON feeds.
	defaultUSGSEarthquakeBaseURL = "https://earthquake.usgs.gov"
	// defaultNWSBaseURL is the National Weather Service API origin used for keyless active alerts.
	defaultNWSBaseURL = "https://api.weather.gov"
	// defaultWorldBankBaseURL is the World Bank Indicators API origin used for keyless macroeconomic series.
	defaultWorldBankBaseURL = "https://api.worldbank.org"
	// defaultBLSBaseURL is the Bureau of Labor Statistics API origin used for labor-market series.
	defaultBLSBaseURL = "https://api.bls.gov"
	// defaultFREDBaseURL is the FRED API origin used for keyed economic series.
	defaultFREDBaseURL = "https://api.stlouisfed.org"
	// defaultNVDBaseURL is the NVD API origin used for CVE technology-risk signals.
	defaultNVDBaseURL = "https://services.nvd.nist.gov"
	// defaultReliefWebBaseURL is the ReliefWeb API origin used for humanitarian reports.
	defaultReliefWebBaseURL = "https://api.reliefweb.int"
	// defaultArxivBaseURL is the arXiv API origin used for research-trend signals.
	defaultArxivBaseURL = "https://export.arxiv.org"
	// defaultDexScreenerBaseURL is the DEX Screener public API origin used for boosted-token attention signals.
	defaultDexScreenerBaseURL = "https://api.dexscreener.com"
	// defaultGeckoTerminalBaseURL is the GeckoTerminal public API origin used for DEX pool liquidity signals.
	defaultGeckoTerminalBaseURL = "https://api.geckoterminal.com"
	// defaultAlternativeMeBaseURL is the Alternative.me API origin used for crypto sentiment-regime signals.
	defaultAlternativeMeBaseURL = "https://api.alternative.me"
	// defaultHackerNewsAlgoliaBaseURL is the Hacker News Algolia API origin used for developer-community social-volume signals.
	defaultHackerNewsAlgoliaBaseURL = "https://hn.algolia.com"
	// defaultMempoolSpaceBaseURL is the mempool.space API origin used for Bitcoin fee-pressure signals.
	defaultMempoolSpaceBaseURL = "https://mempool.space"
	// defaultEtherscanBaseURL is the Etherscan V2 API origin used for Ethereum gas-oracle signals.
	defaultEtherscanBaseURL = "https://api.etherscan.io"
)

// SourceEndpoints allows tests and air-gapped staging to replace public API origins with local HTTP servers.
type SourceEndpoints struct {
	// WeatherBaseURL is the base URL for the Open-Meteo-compatible weather endpoint.
	WeatherBaseURL string
	// CoinGeckoBaseURL is the base URL for the CoinGecko-compatible simple price endpoint.
	CoinGeckoBaseURL string
	// GitHubBaseURL is the base URL for the GitHub-compatible release endpoint.
	GitHubBaseURL string
	// GDELTBaseURL is the base URL for the GDELT-compatible DOC endpoint.
	GDELTBaseURL string
	// OpenWeatherBaseURL is the base URL for the OpenWeather One Call-compatible endpoint.
	OpenWeatherBaseURL string
	// AlphaVantageBaseURL is the base URL for the Alpha Vantage-compatible query endpoint.
	AlphaVantageBaseURL string
	// FinnhubBaseURL is the base URL for the Finnhub-compatible quote endpoint.
	FinnhubBaseURL string
	// FrankfurterBaseURL is the base URL for the Frankfurter-compatible latest FX endpoint.
	FrankfurterBaseURL string
	// CoinCapBaseURL is the base URL for the CoinCap-compatible asset endpoint.
	CoinCapBaseURL string
	// BinanceBaseURL is the base URL for Binance Spot-compatible 24-hour ticker endpoints.
	BinanceBaseURL string
	// BinanceFuturesBaseURL is the base URL for Binance USD-M Futures-compatible derivatives endpoints.
	BinanceFuturesBaseURL string
	// CoinbaseBaseURL is the base URL for Coinbase Exchange-compatible product statistics endpoints.
	CoinbaseBaseURL string
	// KrakenBaseURL is the base URL for Kraken-compatible public ticker endpoints.
	KrakenBaseURL string
	// CoinPaprikaBaseURL is the base URL for CoinPaprika-compatible ticker endpoints.
	CoinPaprikaBaseURL string
	// CoinloreBaseURL is the base URL for CoinLore-compatible ticker endpoints.
	CoinloreBaseURL string
	// DefiLlamaBaseURL is the base URL for DefiLlama-compatible current-price endpoints.
	DefiLlamaBaseURL string
	// DefiLlamaStablecoinsBaseURL is the base URL for DefiLlama-compatible stablecoin supply endpoints.
	DefiLlamaStablecoinsBaseURL string
	// DefiLlamaTVLBaseURL is the base URL for DefiLlama-compatible protocol TVL endpoints.
	DefiLlamaTVLBaseURL string
	// CryptoCompareBaseURL is the base URL for CryptoCompare-compatible price endpoints.
	CryptoCompareBaseURL string
	// OKXBaseURL is the base URL for OKX-compatible market ticker endpoints.
	OKXBaseURL string
	// KuCoinBaseURL is the base URL for KuCoin-compatible market statistics endpoints.
	KuCoinBaseURL string
	// BybitBaseURL is the base URL for Bybit-compatible V5 market ticker endpoints.
	BybitBaseURL string
	// BitfinexBaseURL is the base URL for Bitfinex-compatible public ticker endpoints.
	BitfinexBaseURL string
	// BitstampBaseURL is the base URL for Bitstamp-compatible ticker endpoints.
	BitstampBaseURL string
	// GateIOBaseURL is the base URL for Gate.io-compatible spot ticker endpoints.
	GateIOBaseURL string
	// MEXCBaseURL is the base URL for MEXC-compatible 24-hour ticker endpoints.
	MEXCBaseURL string
	// CoinMarketCapBaseURL is the base URL for CoinMarketCap-compatible latest quote endpoints.
	CoinMarketCapBaseURL string
	// USGSEarthquakeBaseURL is the base URL for USGS-compatible earthquake GeoJSON feeds.
	USGSEarthquakeBaseURL string
	// NWSBaseURL is the base URL for api.weather.gov-compatible active alert endpoints.
	NWSBaseURL string
	// WorldBankBaseURL is the base URL for World Bank-compatible indicator endpoints.
	WorldBankBaseURL string
	// BLSBaseURL is the base URL for BLS-compatible public-data endpoints.
	BLSBaseURL string
	// FREDBaseURL is the base URL for FRED-compatible economic series endpoints.
	FREDBaseURL string
	// NVDBaseURL is the base URL for NVD-compatible CVE endpoints.
	NVDBaseURL string
	// ReliefWebBaseURL is the base URL for ReliefWeb-compatible report endpoints.
	ReliefWebBaseURL string
	// ArxivBaseURL is the base URL for arXiv-compatible Atom search endpoints.
	ArxivBaseURL string
	// DexScreenerBaseURL is the base URL for DEX Screener-compatible boosted-token endpoints.
	DexScreenerBaseURL string
	// GeckoTerminalBaseURL is the base URL for GeckoTerminal-compatible DEX pool endpoints.
	GeckoTerminalBaseURL string
	// AlternativeMeBaseURL is the base URL for Alternative.me-compatible sentiment endpoints.
	AlternativeMeBaseURL string
	// HackerNewsAlgoliaBaseURL is the base URL for Hacker News Algolia-compatible search endpoints.
	HackerNewsAlgoliaBaseURL string
	// MempoolSpaceBaseURL is the base URL for mempool.space-compatible Bitcoin network endpoints.
	MempoolSpaceBaseURL string
	// EtherscanBaseURL is the base URL for Etherscan-compatible gas-oracle endpoints.
	EtherscanBaseURL string
}

// SourceObservation is one normalized piece of external evidence collected during live forecasting.
type SourceObservation struct {
	// ID is a stable short hash derived from the normalized deduplication key.
	ID string `json:"id"`
	// Kind identifies the source adapter that emitted the observation.
	Kind string `json:"kind"`
	// Subject is the normalized entity under observation.
	Subject string `json:"subject"`
	// Title is a short human-readable observation title.
	Title string `json:"title"`
	// Summary explains the extracted signal without storing a full upstream payload.
	Summary string `json:"summary"`
	// URL is a canonical upstream URL when the source exposes one.
	URL string `json:"url,omitempty"`
	// SourceName is a compact display label for the provider or upstream item.
	SourceName string `json:"source_name"`
	// DedupKey is the normalized key used to merge repeated observations across runs.
	DedupKey string `json:"dedupe_key"`
	// Fingerprint changes when the material evidence values inside the observation change.
	Fingerprint string `json:"fingerprint"`
	// ObservedAt is the UTC time when Manax collected the observation.
	ObservedAt time.Time `json:"observed_at"`
	// PublishedAt is the upstream publication or last-update time when available.
	PublishedAt *time.Time `json:"published_at,omitempty"`
	// FirstSeenAt is the UTC time when this deduplication key first entered the local state store.
	FirstSeenAt time.Time `json:"first_seen_at"`
	// LastSeenAt is the UTC time when this deduplication key was most recently refreshed.
	LastSeenAt time.Time `json:"last_seen_at"`
	// SeenCount counts successful ingestion runs that observed the same deduplication key.
	SeenCount int `json:"seen_count"`
	// Confidence is a bounded [0,1] confidence estimate for the observation quality.
	Confidence float64 `json:"confidence"`
	// Probability is an optional bounded [0,1] event probability derived from source-specific fields.
	Probability *float64 `json:"probability,omitempty"`
	// Signals contains normalized UI filter tokens derived from the source data.
	Signals []string `json:"signals,omitempty"`
	// Provenance records how the observation was retrieved and normalized.
	Provenance Provenance `json:"provenance"`
}

// Provenance describes where and how one source observation was collected.
type Provenance struct {
	// Adapter is the Manax source adapter name that produced the observation.
	Adapter string `json:"adapter"`
	// Endpoint is the upstream endpoint path or full URL used for retrieval, without credentials.
	Endpoint string `json:"endpoint"`
	// HTTPStatus is the last HTTP response status seen while collecting the observation.
	HTTPStatus int `json:"http_status"`
	// RetrievedAt is the UTC time when the upstream response was obtained.
	RetrievedAt time.Time `json:"retrieved_at"`
	// NormalizerVersion is a stable local version label for source-specific normalization logic.
	NormalizerVersion string `json:"normalizer_version"`
}

// SourceHealthEntry records source-specific throttling and failure state across ingestion runs.
type SourceHealthEntry struct {
	// Source is the normalized adapter name tracked by this health record.
	Source string `json:"source"`
	// LastRequestAt is the UTC time when the latest outbound request to this source was attempted.
	LastRequestAt time.Time `json:"last_request_at,omitempty"`
	// BackoffUntil is the UTC time before which local retry/backoff policy should suppress this source.
	BackoffUntil time.Time `json:"backoff_until,omitempty"`
	// ConsecutiveFailures counts consecutive request failures since the last successful response.
	ConsecutiveFailures int `json:"consecutive_failures"`
	// LastHTTPStatus is the most recent non-zero upstream HTTP status code.
	LastHTTPStatus int `json:"last_http_status,omitempty"`
	// LastError stores a bounded, redacted description of the most recent request failure.
	LastError string `json:"last_error,omitempty"`
	// RateLimitRemaining stores the last parsed X-RateLimit-Remaining value when the upstream exposes it.
	RateLimitRemaining int `json:"rate_limit_remaining,omitempty"`
	// RateLimitResetAt stores the last parsed X-RateLimit-Reset timestamp when the upstream exposes it.
	RateLimitResetAt time.Time `json:"rate_limit_reset_at,omitempty"`
}

// IngestionState is the private JSON document that stores deduplicated source observations.
type IngestionState struct {
	// Version identifies the on-disk schema for future migrations.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the source-ingestion state file was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when any observation was last merged into the state file.
	UpdatedAt time.Time `json:"updated_at"`
	// LastRunAt is the UTC time when the most recent ingestion run started.
	LastRunAt time.Time `json:"last_run_at,omitempty"`
	// Observations contains the bounded deduplicated observation set.
	Observations []SourceObservation `json:"observations"`
	// SourceHealth contains persisted source-specific backoff and rate-limit diagnostics.
	SourceHealth map[string]SourceHealthEntry `json:"source_health,omitempty"`
	// CredentialUsage contains redacted local API-key quota counters used for provider rotation.
	CredentialUsage map[string]CredentialUsageEntry `json:"credential_usage,omitempty"`
}

// SourceRunReport summarizes one live-forecasting source adapter execution.
type SourceRunReport struct {
	// Source is the adapter name, for example weather, crypto, github_release, or gdelt_news.
	Source string `json:"source"`
	// StartedAt is the UTC time when the adapter started.
	StartedAt time.Time `json:"started_at"`
	// CompletedAt is the UTC time when the adapter finished.
	CompletedAt time.Time `json:"completed_at"`
	// ObservationCount is the number of normalized observations returned by the adapter.
	ObservationCount int `json:"observation_count"`
	// ForecastCount is the number of assistant forecast records returned by the adapter.
	ForecastCount int `json:"forecast_count"`
	// CalibrationAppliedCount is the number of observations adjusted by empirical calibration buckets.
	CalibrationAppliedCount int `json:"calibration_applied_count"`
	// Error contains a sanitized adapter failure message when the source failed.
	Error string `json:"error,omitempty"`
}

// ClusterReport summarizes cross-source agreement and disagreement for one observation cluster.
type ClusterReport struct {
	// Key is the normalized cluster identity derived from subject tokens.
	Key string `json:"key"`
	// Subject is the display subject shared by the clustered observations.
	Subject string `json:"subject"`
	// SourceKinds lists distinct adapter kinds present in the cluster.
	SourceKinds []string `json:"source_kinds"`
	// ObservationCount is the number of observations assigned to the cluster.
	ObservationCount int `json:"observation_count"`
	// ConfidenceSpread is max(confidence)-min(confidence) within the cluster.
	ConfidenceSpread float64 `json:"confidence_spread"`
	// ProbabilitySpread is max(probability)-min(probability) across observations that expose probabilities.
	ProbabilitySpread float64 `json:"probability_spread"`
	// Disagreement is true when cross-source probability or confidence spread exceeds conservative review thresholds.
	Disagreement bool `json:"disagreement"`
}

// RunReport summarizes a complete live-forecasting ingestion pass.
type RunReport struct {
	// StartedAt is the UTC time when the pass started.
	StartedAt time.Time `json:"started_at"`
	// CompletedAt is the UTC time when the pass completed.
	CompletedAt time.Time `json:"completed_at"`
	// SourceReports contains per-adapter result summaries.
	SourceReports []SourceRunReport `json:"source_reports"`
	// ObservationCount is the number of normalized observations collected before deduplication.
	ObservationCount int `json:"observation_count"`
	// NewObservationCount is the number of deduplication keys first seen during this pass.
	NewObservationCount int `json:"new_observation_count"`
	// UpdatedObservationCount is the number of previously known deduplication keys refreshed during this pass.
	UpdatedObservationCount int `json:"updated_observation_count"`
	// ForecastUpsertCount is the number of assistant forecast records written by this pass.
	ForecastUpsertCount int `json:"forecast_upsert_count"`
	// CalibrationAppliedCount is the number of observations whose scores were adjusted by empirical buckets.
	CalibrationAppliedCount int `json:"calibration_applied_count"`
	// ClusterReports contains cross-source clustering and disagreement diagnostics for the pass.
	ClusterReports []ClusterReport `json:"cluster_reports,omitempty"`
	// ClusterCount is the number of cross-source clusters retained in ClusterReports.
	ClusterCount int `json:"cluster_count"`
	// DisagreementCount is the number of retained clusters marked as source-disagreement candidates.
	DisagreementCount int `json:"disagreement_count"`
	// ErrorCount is the number of source adapters or persistence operations that failed.
	ErrorCount int `json:"error_count"`
	// StateFile is the private JSON file that stores deduplicated source observations.
	StateFile string `json:"state_file"`
}

// Status is returned by the Web UI to explain live-ingestion configuration and the most recent run.
type Status struct {
	// Enabled reports whether the live-forecasting scheduler is enabled.
	Enabled bool `json:"enabled"`
	// StateFile is the private JSON file used for provenance and deduplication state.
	StateFile string `json:"state_file"`
	// PresetsFile is the private JSON file used for operator-editable runtime watch presets.
	PresetsFile string `json:"presets_file,omitempty"`
	// RefreshIntervalSeconds is the scheduler cadence in seconds.
	RefreshIntervalSeconds int `json:"refresh_interval_seconds"`
	// HTTPTimeoutSeconds is the per-upstream request timeout in seconds.
	HTTPTimeoutSeconds int `json:"http_timeout_seconds"`
	// CalibrationEnabled reports whether empirical score calibration is enabled.
	CalibrationEnabled bool `json:"calibration_enabled"`
	// WeatherSources is the number of configured weather locations.
	WeatherSources int `json:"weather_sources"`
	// CryptoSources is the number of configured CoinGecko crypto asset pairs.
	CryptoSources int `json:"crypto_sources"`
	// CoinCapCryptoSources is the number of configured CoinCap crypto asset pairs.
	CoinCapCryptoSources int `json:"coincap_crypto_sources"`
	// BinanceCryptoSources is the number of configured Binance public exchange pairs.
	BinanceCryptoSources int `json:"binance_crypto_sources"`
	// CoinbaseCryptoSources is the number of configured Coinbase Exchange products.
	CoinbaseCryptoSources int `json:"coinbase_crypto_sources"`
	// KrakenCryptoSources is the number of configured Kraken public exchange pairs.
	KrakenCryptoSources int `json:"kraken_crypto_sources"`
	// CoinPaprikaCryptoSources is the number of configured CoinPaprika public ticker assets.
	CoinPaprikaCryptoSources int `json:"coinpaprika_crypto_sources"`
	// CoinloreCryptoSources is the number of configured CoinLore public ticker assets.
	CoinloreCryptoSources int `json:"coinlore_crypto_sources"`
	// DefiLlamaCryptoSources is the number of configured DefiLlama free price assets.
	DefiLlamaCryptoSources int `json:"defillama_crypto_sources"`
	// CryptoCompareCryptoSources is the number of configured CryptoCompare keyed/free-tier assets.
	CryptoCompareCryptoSources int `json:"cryptocompare_crypto_sources"`
	// OKXCryptoSources is the number of configured OKX public spot instruments.
	OKXCryptoSources int `json:"okx_crypto_sources"`
	// KuCoinCryptoSources is the number of configured KuCoin public spot symbols.
	KuCoinCryptoSources int `json:"kucoin_crypto_sources"`
	// BybitCryptoSources is the number of configured Bybit public spot symbols.
	BybitCryptoSources int `json:"bybit_crypto_sources"`
	// BitfinexCryptoSources is the number of configured Bitfinex public ticker symbols.
	BitfinexCryptoSources int `json:"bitfinex_crypto_sources"`
	// BitstampCryptoSources is the number of configured Bitstamp public ticker symbols.
	BitstampCryptoSources int `json:"bitstamp_crypto_sources"`
	// GateIOCryptoSources is the number of configured Gate.io public spot pairs.
	GateIOCryptoSources int `json:"gateio_crypto_sources"`
	// MEXCCryptoSources is the number of configured MEXC public spot pairs.
	MEXCCryptoSources int `json:"mexc_crypto_sources"`
	// CoinMarketCapCryptoSources is the number of configured CoinMarketCap keyed/free-plan assets.
	CoinMarketCapCryptoSources int `json:"coinmarketcap_crypto_sources"`
	// BinanceDepthSources is the number of configured Binance public order-book depth pairs.
	BinanceDepthSources int `json:"binance_depth_sources"`
	// BinanceKlineSources is the number of configured Binance public recent-candle pairs.
	BinanceKlineSources int `json:"binance_kline_sources"`
	// KrakenOHLCSources is the number of configured Kraken public OHLC pairs.
	KrakenOHLCSources int `json:"kraken_ohlc_sources"`
	// OKXCandleSources is the number of configured OKX public candle instruments.
	OKXCandleSources int `json:"okx_candle_sources"`
	// CoinGeckoMarketChartSources is the number of configured CoinGecko market-chart assets.
	CoinGeckoMarketChartSources int `json:"coingecko_market_chart_sources"`
	// MempoolBitcoinSources is the number of configured Bitcoin mempool-congestion watches.
	MempoolBitcoinSources int `json:"mempool_bitcoin_sources"`
	// EtherscanGasSources is the number of configured Ethereum gas-oracle watches.
	EtherscanGasSources int `json:"etherscan_gas_sources"`
	// BinanceFuturesSources is the number of configured Binance USD-M futures derivatives instruments.
	BinanceFuturesSources int `json:"binance_futures_sources"`
	// BybitDerivativesSources is the number of configured Bybit derivatives instruments.
	BybitDerivativesSources int `json:"bybit_derivatives_sources"`
	// OKXDerivativesSources is the number of configured OKX derivatives instruments.
	OKXDerivativesSources int `json:"okx_derivatives_sources"`
	// DefiLlamaStablecoinSources is the number of configured stablecoin peg and supply-flow watches.
	DefiLlamaStablecoinSources int `json:"defillama_stablecoin_sources"`
	// DefiLlamaTVLSources is the number of configured protocol TVL and on-chain liquidity-flow watches.
	DefiLlamaTVLSources int `json:"defillama_tvl_sources"`
	// CoinGeckoGlobalSources is the number of configured global crypto market aggregate watches.
	CoinGeckoGlobalSources int `json:"coingecko_global_sources"`
	// CoinGeckoTrendingSources is the number of configured CoinGecko trending-search watches.
	CoinGeckoTrendingSources int `json:"coingecko_trending_sources"`
	// DexScreenerBoostSources is the number of configured DEX Screener boosted-token watches.
	DexScreenerBoostSources int `json:"dexscreener_boost_sources"`
	// GeckoTerminalPoolSources is the number of configured GeckoTerminal DEX pool watches.
	GeckoTerminalPoolSources int `json:"geckoterminal_pool_sources"`
	// AlternativeFearGreedSources is the number of configured crypto sentiment-regime watches.
	AlternativeFearGreedSources int `json:"alternative_fng_sources"`
	// HackerNewsSocialSources is the number of configured Hacker News social-volume queries.
	HackerNewsSocialSources int `json:"hackernews_social_sources"`
	// GitHubActivitySources is the number of configured GitHub repository-activity watches.
	GitHubActivitySources int `json:"github_activity_sources"`
	// GitHubSources is the number of configured GitHub repositories.
	GitHubSources int `json:"github_sources"`
	// GDELTSources is the number of configured GDELT news queries.
	GDELTSources int `json:"gdelt_sources"`
	// WeatherAlertSources is the number of configured OpenWeather alert locations.
	WeatherAlertSources int `json:"weather_alert_sources"`
	// MarketSources is the number of configured Alpha Vantage market symbols.
	MarketSources int `json:"market_sources"`
	// FinnhubMarketSources is the number of configured Finnhub market symbols.
	FinnhubMarketSources int `json:"finnhub_market_sources"`
	// CurrencyPairSources is the number of configured keyless FX currency pairs.
	CurrencyPairSources int `json:"currency_pair_sources"`
	// USGSEarthquakeSources is the number of configured USGS earthquake feeds.
	USGSEarthquakeSources int `json:"usgs_earthquake_sources"`
	// NWSAlertSources is the number of configured NWS active-alert areas.
	NWSAlertSources int `json:"nws_alert_sources"`
	// WorldBankSources is the number of configured World Bank indicator series.
	WorldBankSources int `json:"worldbank_sources"`
	// BLSSources is the number of configured BLS labor-market series.
	BLSSources int `json:"bls_sources"`
	// FREDSources is the number of configured FRED economic series.
	FREDSources int `json:"fred_sources"`
	// NVDSources is the number of configured NVD CVE queries.
	NVDSources int `json:"nvd_sources"`
	// ReliefWebSources is the number of configured ReliefWeb report queries.
	ReliefWebSources int `json:"reliefweb_sources"`
	// ArxivSources is the number of configured arXiv research queries.
	ArxivSources int `json:"arxiv_sources"`
	// StructuredFeedSources is the number of configured operator-supplied structured feeds.
	StructuredFeedSources int `json:"structured_feed_sources"`
	// EntityAliasGroups is the number of configured static and runtime entity-alias groups.
	EntityAliasGroups int `json:"entity_alias_groups"`
	// OutcomeSummary reports the current labeled-outcome dataset size when available.
	OutcomeSummary OutcomeSummary `json:"outcome_summary"`
	// PresetCounts reports additional watch-list entries loaded from the Web UI presets file.
	PresetCounts WatchPresetCounts `json:"preset_counts"`
	// SourceHealth reports persisted source-specific rate-limit and backoff state.
	SourceHealth map[string]SourceHealthEntry `json:"source_health,omitempty"`
	// CredentialStatus reports redacted credential-pool availability and local free-tier quota counters.
	CredentialStatus []CredentialStatus `json:"credential_status,omitempty"`
	// LastReport is the most recent run report retained in memory by the current process.
	LastReport *RunReport `json:"last_report,omitempty"`
}

// Ingestor collects public-source signals, deduplicates them, and writes explainable assistant forecast records.
type Ingestor struct {
	// cfg contains scheduler, state-file, source, and HTTP timeout settings.
	cfg config.ForecastingConfig
	// store receives normalized live forecast records.
	store *assistant.Store
	// client executes outbound HTTP requests. Tests can inject a local-server client.
	client *http.Client
	// endpoints contains public or test API origins for each source adapter.
	endpoints SourceEndpoints
	// policies contains source-specific retry, cooldown, and backoff behavior keyed by adapter name.
	policies map[string]config.ForecastingSourcePolicy
	// sourceHealth contains persisted source-specific health loaded at the start of each run.
	sourceHealth map[string]SourceHealthEntry
	// credentialUsage contains redacted local quota counters loaded at the start of each run.
	credentialUsage map[string]CredentialUsageEntry
	// runCfg contains the current effective config including Web UI presets during one serialized run.
	runCfg config.ForecastingConfig
	// calibrator adjusts probability and confidence estimates using optional outcome buckets.
	calibrator Calibrator
	// mu serializes RunOnce and protects lastReport.
	mu sync.Mutex
	// lastReport stores the most recent run summary for the Web UI status endpoint.
	lastReport *RunReport
}

// NewIngestor creates a source-ingestion engine for public live-forecasting signals.
func NewIngestor(cfg config.ForecastingConfig, store *assistant.Store, client *http.Client, endpoints SourceEndpoints) *Ingestor {
	cfg.Normalize()
	if client == nil {
		client = &http.Client{Timeout: time.Duration(cfg.HTTPTimeoutSeconds) * time.Second}
	}
	endpoints = normalizeEndpoints(endpoints)
	return &Ingestor{cfg: cfg, store: store, client: client, endpoints: endpoints, policies: policiesBySource(cfg.SourcePolicies), sourceHealth: map[string]SourceHealthEntry{}, credentialUsage: map[string]CredentialUsageEntry{}, runCfg: cfg, calibrator: LoadCalibrator(cfg.Calibration)}
}

// Status returns the current live-forecasting configuration and the last in-memory run report.
func (i *Ingestor) Status() Status {
	if i == nil {
		return Status{}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	var last *RunReport
	if i.lastReport != nil {
		copy := *i.lastReport
		last = &copy
	}
	effective := i.effectiveConfig()
	presets := i.loadPresetsLenient()
	health := cloneSourceHealth(i.sourceHealth)
	credentials := i.credentialStatuses(time.Now().UTC())
	outcomes, _ := LoadOutcomeDataset(effective.Calibration.OutcomesFile)
	aliasCount := len(effective.EntityAliases)
	if aliasDoc, err := LoadEntityAliasDocument(effective.EntityAliasesFile); err == nil {
		aliasCount += len(aliasDoc.Aliases)
	}
	return Status{
		Enabled:                     effective.Enabled,
		StateFile:                   effective.StateFile,
		PresetsFile:                 effective.PresetsFile,
		RefreshIntervalSeconds:      effective.RefreshIntervalSeconds,
		HTTPTimeoutSeconds:          effective.HTTPTimeoutSeconds,
		CalibrationEnabled:          effective.Calibration.Enabled,
		WeatherSources:              len(effective.WeatherLocations),
		CryptoSources:               len(effective.CryptoAssets),
		CoinCapCryptoSources:        len(effective.CoinCapCryptoAssets),
		BinanceCryptoSources:        len(effective.BinanceCryptoSymbols),
		CoinbaseCryptoSources:       len(effective.CoinbaseCryptoProducts),
		KrakenCryptoSources:         len(effective.KrakenCryptoPairs),
		CoinPaprikaCryptoSources:    len(effective.CoinPaprikaCryptoAssets),
		CoinloreCryptoSources:       len(effective.CoinloreCryptoAssets),
		DefiLlamaCryptoSources:      len(effective.DefiLlamaCryptoCoins),
		CryptoCompareCryptoSources:  len(effective.CryptoCompareCryptoAssets),
		OKXCryptoSources:            len(effective.OKXCryptoSymbols),
		KuCoinCryptoSources:         len(effective.KuCoinCryptoSymbols),
		BybitCryptoSources:          len(effective.BybitCryptoSymbols),
		BitfinexCryptoSources:       len(effective.BitfinexCryptoSymbols),
		BitstampCryptoSources:       len(effective.BitstampCryptoSymbols),
		GateIOCryptoSources:         len(effective.GateIOCryptoSymbols),
		MEXCCryptoSources:           len(effective.MEXCCryptoSymbols),
		CoinMarketCapCryptoSources:  len(effective.CoinMarketCapCryptoAssets),
		BinanceDepthSources:         len(effective.BinanceDepthSymbols),
		BinanceKlineSources:         len(effective.BinanceKlineSymbols),
		KrakenOHLCSources:           len(effective.KrakenOHLCPairs),
		OKXCandleSources:            len(effective.OKXCandleSymbols),
		CoinGeckoMarketChartSources: len(effective.CoinGeckoMarketChartAssets),
		MempoolBitcoinSources:       len(effective.MempoolBitcoinWatches),
		EtherscanGasSources:         len(effective.EtherscanGasWatches),
		BinanceFuturesSources:       len(effective.BinanceFuturesSymbols),
		BybitDerivativesSources:     len(effective.BybitDerivativesSymbols),
		OKXDerivativesSources:       len(effective.OKXDerivativesInstruments),
		DefiLlamaStablecoinSources:  len(effective.DefiLlamaStablecoins),
		DefiLlamaTVLSources:         len(effective.DefiLlamaProtocols),
		CoinGeckoGlobalSources:      len(effective.CoinGeckoGlobalWatches),
		CoinGeckoTrendingSources:    len(effective.CoinGeckoTrendingWatches),
		DexScreenerBoostSources:     len(effective.DexScreenerBoostWatches),
		GeckoTerminalPoolSources:    len(effective.GeckoTerminalPools),
		AlternativeFearGreedSources: len(effective.AlternativeFearGreedWatches),
		HackerNewsSocialSources:     len(effective.HackerNewsQueries),
		GitHubActivitySources:       len(effective.GitHubActivityRepositories),
		GitHubSources:               len(effective.GitHubRepositories),
		GDELTSources:                len(effective.GDELTQueries),
		WeatherAlertSources:         len(effective.WeatherAlertLocations),
		MarketSources:               len(effective.MarketSymbols),
		FinnhubMarketSources:        len(effective.FinnhubMarketSymbols),
		CurrencyPairSources:         len(effective.CurrencyPairs),
		USGSEarthquakeSources:       len(effective.USGSEarthquakeFeeds),
		NWSAlertSources:             len(effective.NWSAlertRegions),
		WorldBankSources:            len(effective.WorldBankIndicators),
		BLSSources:                  len(effective.BLSSeries),
		FREDSources:                 len(effective.FREDSeries),
		NVDSources:                  len(effective.NVDQueries),
		ReliefWebSources:            len(effective.ReliefWebQueries),
		ArxivSources:                len(effective.ArxivQueries),
		StructuredFeedSources:       len(effective.StructuredFeeds),
		EntityAliasGroups:           aliasCount,
		OutcomeSummary:              outcomes.OutcomeSummary(),
		PresetCounts:                presets.Counts(),
		SourceHealth:                health,
		CredentialStatus:            credentials,
		LastReport:                  last,
	}
}

// RunOnce executes all enabled source adapters once and persists normalized observations and assistant forecasts.
func (i *Ingestor) RunOnce(ctx context.Context) (RunReport, error) {
	if i == nil {
		return RunReport{}, errors.New("forecasting ingestor is disabled")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	started := time.Now().UTC()
	report := RunReport{StartedAt: started, StateFile: i.cfg.StateFile}
	if !i.cfg.Enabled {
		report.CompletedAt = time.Now().UTC()
		i.lastReport = &report
		return report, nil
	}
	if i.store == nil {
		report.CompletedAt = time.Now().UTC()
		report.ErrorCount++
		i.lastReport = &report
		return report, errors.New("assistant store is required for live forecasting")
	}

	i.runCfg = i.effectiveConfig()
	if i.runCfg.EntityLinking.Enabled {
		_ = SaveEntityLinkEvaluationReport(i.runCfg.EntityLinking.EvaluationFile, EvaluateEntityLinking(i.runCfg))
	}
	i.calibrator = LoadCalibrator(i.runCfg.Calibration)
	loadedState, loadErr := i.loadState()
	if loadErr == nil {
		i.sourceHealth = cloneSourceHealth(loadedState.SourceHealth)
		i.credentialUsage = cloneCredentialUsage(loadedState.CredentialUsage)
	} else {
		report.ErrorCount++
	}
	observations, forecasts := i.collect(ctx, &report)
	observations = i.applyEntityResolution(observations)
	forecasts = rebuildForecastsFromObservations(observations, forecasts)
	observations, forecasts, calibratedCount := i.applyCalibration(observations, forecasts)
	report.CalibrationAppliedCount = calibratedCount
	report.ClusterReports = BuildClusterReports(observations)
	report.ClusterCount = len(report.ClusterReports)
	for _, cluster := range report.ClusterReports {
		if cluster.Disagreement {
			report.DisagreementCount++
		}
	}
	forecasts = append(forecasts, clusterForecastsFromReports(report.ClusterReports, started)...)
	report.ObservationCount = len(observations)
	state, err := i.mergeObservations(observations, started)
	if err != nil {
		report.ErrorCount++
	} else {
		report.NewObservationCount = state.NewCount
		report.UpdatedObservationCount = state.UpdatedCount
	}
	for _, forecast := range forecasts {
		if _, err := i.store.UpsertForecast(forecast); err != nil {
			report.ErrorCount++
			continue
		}
		report.ForecastUpsertCount++
	}
	report.CompletedAt = time.Now().UTC()
	i.lastReport = &report
	if err != nil {
		return report, err
	}
	if loadErr != nil {
		return report, loadErr
	}
	if report.ErrorCount > 0 {
		return report, fmt.Errorf("live forecasting completed with %d errors", report.ErrorCount)
	}
	return report, nil
}

// Start runs live ingestion immediately and then at the configured interval until ctx is cancelled.
func (i *Ingestor) Start(ctx context.Context, onReport func(RunReport, error)) {
	if i == nil || !i.cfg.Enabled {
		return
	}
	interval := time.Duration(i.cfg.RefreshIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	go func() {
		i.runAndNotify(ctx, onReport)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				i.runAndNotify(ctx, onReport)
			}
		}
	}()
}

// runAndNotify executes one pass and calls the optional completion callback.
func (i *Ingestor) runAndNotify(ctx context.Context, onReport func(RunReport, error)) {
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(maxInt(i.cfg.HTTPTimeoutSeconds*maxInt(i.sourceCount(), 1)+10, 30))*time.Second)
	defer cancel()
	report, err := i.RunOnce(runCtx)
	if onReport != nil {
		onReport(report, err)
	}
}

// collect runs each source adapter and accumulates observations and forecasts while preserving per-source errors.
func (i *Ingestor) collect(ctx context.Context, report *RunReport) ([]SourceObservation, []assistant.ForecastItem) {
	var observations []SourceObservation
	var forecasts []assistant.ForecastItem
	runners := []struct {
		name string
		run  func(context.Context) ([]SourceObservation, []assistant.ForecastItem, error)
	}{
		{name: "weather", run: i.fetchWeather},
		{name: "crypto", run: i.fetchCrypto},
		{name: "github_release", run: i.fetchGitHubReleases},
		{name: "gdelt_news", run: i.fetchGDELTNews},
		{name: "openweather_alerts", run: i.fetchOpenWeatherAlerts},
		{name: "alphavantage_market", run: i.fetchAlphaVantageMarkets},
		{name: "finnhub_market", run: i.fetchFinnhubMarkets},
		{name: "frankfurter_fx", run: i.fetchFrankfurterFX},
		{name: "coincap_crypto", run: i.fetchCoinCapCrypto},
		{name: "binance_crypto", run: i.fetchBinanceCrypto},
		{name: "binance_depth", run: i.fetchBinanceDepth},
		{name: "binance_agg_trades", run: i.fetchBinanceAggTrades},
		{name: "binance_klines", run: i.fetchBinanceKlines},
		{name: "coinbase_crypto", run: i.fetchCoinbaseCrypto},
		{name: "kraken_crypto", run: i.fetchKrakenCrypto},
		{name: "kraken_ohlc", run: i.fetchKrakenOHLC},
		{name: "coinpaprika_crypto", run: i.fetchCoinPaprikaCrypto},
		{name: "coinlore_crypto", run: i.fetchCoinloreCrypto},
		{name: "defillama_crypto", run: i.fetchDefiLlamaCrypto},
		{name: "cryptocompare_crypto", run: i.fetchCryptoCompareCrypto},
		{name: "okx_crypto", run: i.fetchOKXCrypto},
		{name: "okx_candles", run: i.fetchOKXCandles},
		{name: "okx_trades", run: i.fetchOKXTrades},
		{name: "kucoin_crypto", run: i.fetchKuCoinCrypto},
		{name: "kucoin_candles", run: i.fetchKuCoinCandles},
		{name: "bybit_crypto", run: i.fetchBybitCrypto},
		{name: "bybit_klines", run: i.fetchBybitKlines},
		{name: "bitfinex_crypto", run: i.fetchBitfinexCrypto},
		{name: "bitstamp_crypto", run: i.fetchBitstampCrypto},
		{name: "gateio_crypto", run: i.fetchGateIOCrypto},
		{name: "mexc_crypto", run: i.fetchMEXCCrypto},
		{name: "coinmarketcap_crypto", run: i.fetchCoinMarketCapCrypto},
		{name: "coingecko_market_chart", run: i.fetchCoinGeckoMarketCharts},
		{name: "mempool_bitcoin", run: i.fetchMempoolBitcoin},
		{name: "etherscan_gas", run: i.fetchEtherscanGas},
		{name: "binance_futures", run: i.fetchBinanceFutures},
		{name: "bybit_derivatives", run: i.fetchBybitDerivatives},
		{name: "okx_derivatives", run: i.fetchOKXDerivatives},
		{name: "defillama_stablecoin", run: i.fetchDefiLlamaStablecoins},
		{name: "defillama_tvl", run: i.fetchDefiLlamaProtocols},
		{name: "coingecko_global", run: i.fetchCoinGeckoGlobal},
		{name: "coingecko_trending", run: i.fetchCoinGeckoTrending},
		{name: "dexscreener_boosts", run: i.fetchDexScreenerBoosts},
		{name: "geckoterminal_pool", run: i.fetchGeckoTerminalPools},
		{name: "alternative_fng", run: i.fetchAlternativeFearGreed},
		{name: "hackernews_social", run: i.fetchHackerNewsQueries},
		{name: "github_activity", run: i.fetchGitHubActivity},
		{name: "usgs_earthquake", run: i.fetchUSGSEarthquakes},
		{name: "nws_alerts", run: i.fetchNWSAlerts},
		{name: "worldbank_indicator", run: i.fetchWorldBankIndicators},
		{name: "bls_labor", run: i.fetchBLSSeries},
		{name: "fred_economic", run: i.fetchFREDSeries},
		{name: "nvd_cve", run: i.fetchNVDQueries},
		{name: "reliefweb_reports", run: i.fetchReliefWebReports},
		{name: "arxiv_research", run: i.fetchArxivQueries},
		{name: "structured_feed", run: i.fetchStructuredFeeds},
	}
	for _, runner := range runners {
		started := time.Now().UTC()
		obs, items, err := runner.run(ctx)
		sourceReport := SourceRunReport{Source: runner.name, StartedAt: started, CompletedAt: time.Now().UTC(), ObservationCount: len(obs), ForecastCount: len(items)}
		if err != nil {
			sourceReport.Error = err.Error()
			report.ErrorCount++
		}
		report.SourceReports = append(report.SourceReports, sourceReport)
		observations = append(observations, obs...)
		forecasts = append(forecasts, items...)
	}
	return observations, forecasts
}

// sourceCount returns the number of configured external source units.
func (i *Ingestor) sourceCount() int {
	if i == nil {
		return 0
	}
	cfg := i.activeConfig()
	return len(cfg.WeatherLocations) + len(cfg.WeatherAlertLocations) + len(cfg.CryptoAssets) + len(cfg.CoinCapCryptoAssets) + len(cfg.BinanceCryptoSymbols) + len(cfg.BinanceDepthSymbols) + len(cfg.BinanceAggTradeSymbols) + len(cfg.BinanceKlineSymbols) + len(cfg.CoinbaseCryptoProducts) + len(cfg.KrakenCryptoPairs) + len(cfg.KrakenOHLCPairs) + len(cfg.CoinPaprikaCryptoAssets) + len(cfg.CoinloreCryptoAssets) + len(cfg.DefiLlamaCryptoCoins) + len(cfg.CryptoCompareCryptoAssets) + len(cfg.OKXCryptoSymbols) + len(cfg.OKXCandleSymbols) + len(cfg.OKXTradeSymbols) + len(cfg.KuCoinCryptoSymbols) + len(cfg.KuCoinCandleSymbols) + len(cfg.BybitCryptoSymbols) + len(cfg.BybitKlineSymbols) + len(cfg.BitfinexCryptoSymbols) + len(cfg.BitstampCryptoSymbols) + len(cfg.GateIOCryptoSymbols) + len(cfg.MEXCCryptoSymbols) + len(cfg.CoinMarketCapCryptoAssets) + len(cfg.CoinGeckoMarketChartAssets) + len(cfg.MempoolBitcoinWatches) + len(cfg.EtherscanGasWatches) + len(cfg.BinanceFuturesSymbols) + len(cfg.BybitDerivativesSymbols) + len(cfg.OKXDerivativesInstruments) + len(cfg.DefiLlamaStablecoins) + len(cfg.DefiLlamaProtocols) + len(cfg.CoinGeckoGlobalWatches) + len(cfg.CoinGeckoTrendingWatches) + len(cfg.DexScreenerBoostWatches) + len(cfg.GeckoTerminalPools) + len(cfg.AlternativeFearGreedWatches) + len(cfg.HackerNewsQueries) + len(cfg.GitHubActivityRepositories) + len(cfg.MarketSymbols) + len(cfg.FinnhubMarketSymbols) + len(cfg.CurrencyPairs) + len(cfg.USGSEarthquakeFeeds) + len(cfg.NWSAlertRegions) + len(cfg.WorldBankIndicators) + len(cfg.BLSSeries) + len(cfg.FREDSeries) + len(cfg.NVDQueries) + len(cfg.ReliefWebQueries) + len(cfg.ArxivQueries) + len(cfg.GitHubRepositories) + len(cfg.GDELTQueries) + len(cfg.StructuredFeeds)
}

// rebuildForecastsFromObservations keeps forecast records aligned with post-collection observation normalization.
func rebuildForecastsFromObservations(observations []SourceObservation, forecasts []assistant.ForecastItem) []assistant.ForecastItem {
	if len(observations) == 0 || len(forecasts) == 0 {
		return forecasts
	}
	limit := minInt(len(observations), len(forecasts))
	for index := 0; index < limit; index++ {
		observation := observations[index]
		forecast := forecasts[index]
		if forecast.SourceKind != "" && observation.Kind != "" && forecast.SourceKind != observation.Kind {
			continue
		}
		forecasts[index] = forecastFromObservation(observation, forecast.ID, forecast.Horizon, nextReviewDuration(forecast, observation.ObservedAt))
	}
	return forecasts
}

// mergeResult records how many deduplication keys were newly inserted or refreshed.
type mergeResult struct {
	// NewCount is the number of observations not present before the merge.
	NewCount int
	// UpdatedCount is the number of observations whose deduplication key already existed.
	UpdatedCount int
}

// mergeObservations loads, deduplicates, bounds, and atomically saves source-ingestion state.
func (i *Ingestor) mergeObservations(observations []SourceObservation, now time.Time) (mergeResult, error) {
	state, err := i.loadState()
	if err != nil {
		return mergeResult{}, err
	}
	state.LastRunAt = now
	state.UpdatedAt = now
	byKey := make(map[string]int, len(state.Observations))
	for index := range state.Observations {
		byKey[state.Observations[index].DedupKey] = index
	}
	result := mergeResult{}
	for _, observation := range observations {
		observation = normalizeObservation(observation, now)
		if observation.DedupKey == "" {
			continue
		}
		if index, ok := byKey[observation.DedupKey]; ok {
			previous := state.Observations[index]
			observation.FirstSeenAt = previous.FirstSeenAt
			observation.SeenCount = previous.SeenCount + 1
			state.Observations[index] = observation
			result.UpdatedCount++
			continue
		}
		observation.FirstSeenAt = now
		observation.SeenCount = 1
		byKey[observation.DedupKey] = len(state.Observations)
		state.Observations = append(state.Observations, observation)
		result.NewCount++
	}
	sort.SliceStable(state.Observations, func(left int, right int) bool {
		return state.Observations[left].LastSeenAt.After(state.Observations[right].LastSeenAt)
	})
	cfg := i.activeConfig()
	if cfg.MaxObservations > 0 && len(state.Observations) > cfg.MaxObservations {
		state.Observations = state.Observations[:cfg.MaxObservations]
	}
	state.SourceHealth = cloneSourceHealth(i.sourceHealth)
	state.CredentialUsage = cloneCredentialUsage(i.credentialUsage)
	return result, i.saveState(state)
}

// loadState reads the private source-ingestion state file or creates an empty state document in memory.
func (i *Ingestor) loadState() (IngestionState, error) {
	state := newState()
	data, err := os.ReadFile(i.activeConfig().StateFile)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return state, nil
	}
	if err != nil {
		return IngestionState{}, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return IngestionState{}, fmt.Errorf("failed to parse forecasting source-ingestion state: %w", err)
	}
	state.ensure()
	return state, nil
}

// saveState atomically writes the source-ingestion state file with private permissions.
func (i *Ingestor) saveState(state IngestionState) error {
	state.ensure()
	stateFile := i.activeConfig().StateFile
	if err := os.MkdirAll(filepath.Dir(stateFile), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(stateFile, append(data, '\n'), 0o600)
}

// newState returns an initialized empty source-ingestion state document.
func newState() IngestionState {
	now := time.Now().UTC()
	return IngestionState{Version: 1, CreatedAt: now, UpdatedAt: now, Observations: []SourceObservation{}, SourceHealth: map[string]SourceHealthEntry{}}
}

// ensure repairs zero-valued fields after loading older state files.
func (s *IngestionState) ensure() {
	if s.Version == 0 {
		s.Version = 1
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = time.Now().UTC()
	}
	if s.UpdatedAt.IsZero() {
		s.UpdatedAt = s.CreatedAt
	}
	if s.Observations == nil {
		s.Observations = []SourceObservation{}
	}
	if s.SourceHealth == nil {
		s.SourceHealth = map[string]SourceHealthEntry{}
	}
	if s.CredentialUsage == nil {
		s.CredentialUsage = map[string]CredentialUsageEntry{}
	}
}

// getJSON executes a bounded GET request with source-specific authentication, retry, and cooldown handling.
func (i *Ingestor) getJSON(ctx context.Context, source string, endpoint string, target any) (int, error) {
	return i.getJSONWithRequest(ctx, source, endpoint, target, nil)
}

// getJSONWithRequest executes a bounded GET request and lets a source adapter attach custom headers.
func (i *Ingestor) getJSONWithRequest(ctx context.Context, source string, endpoint string, target any, configure func(*http.Request)) (int, error) {
	source = normalizeToken(source, 64)
	policy := i.policyForSource(source)
	if err := i.waitForSourceWindow(ctx, source, policy); err != nil {
		return 0, err
	}
	attempts := policy.MaxAttempts
	if attempts <= 0 {
		attempts = 1
	}
	var lastStatus int
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		status, retryAfter, err := i.getJSONAttempt(ctx, source, endpoint, target, configure)
		lastStatus = status
		if err == nil {
			i.recordSourceSuccess(source, status)
			return status, nil
		}
		lastErr = err
		if !retryableStatus(status) || attempt == attempts {
			i.recordSourceFailure(source, status, err, retryAfter, policy)
			break
		}
		delay := boundedRetryDelay(retryAfter, policy, attempt)
		i.recordSourceFailure(source, status, err, delay, policy)
		if delay > 0 {
			select {
			case <-ctx.Done():
				return lastStatus, ctx.Err()
			case <-time.After(delay):
			}
		}
	}
	if lastErr == nil {
		lastErr = errors.New("source request failed")
	}
	return lastStatus, lastErr
}

// getJSONAttempt performs one authenticated HTTP GET attempt and returns any upstream-requested retry delay.
func (i *Ingestor) getJSONAttempt(ctx context.Context, source string, endpoint string, target any, configure func(*http.Request)) (int, time.Duration, error) {
	cfg := i.activeConfig()
	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.HTTPTimeoutSeconds)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Manax-AgentStack-LiveForecasting/1.1")
	i.applySourceAuth(req, source)
	if configure != nil {
		configure(req)
	}
	now := time.Now().UTC()
	i.updateLastRequest(source, now)
	resp, err := i.clientForSource(source).Do(req)
	if err != nil {
		return 0, 0, err
	}
	defer resp.Body.Close()
	retryAfter := parseRetryAfter(resp.Header, now)
	i.captureRateLimitHeaders(source, resp.Header, now)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return resp.StatusCode, retryAfter, fmt.Errorf("GET %s returned HTTP %d", sanitizeEndpoint(endpoint), resp.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	if err := decoder.Decode(target); err != nil {
		return resp.StatusCode, retryAfter, err
	}
	return resp.StatusCode, retryAfter, nil
}

// normalizeEndpoints fills public defaults and trims trailing slashes.
func normalizeEndpoints(endpoints SourceEndpoints) SourceEndpoints {
	if endpoints.WeatherBaseURL == "" {
		endpoints.WeatherBaseURL = defaultWeatherBaseURL
	}
	if endpoints.CoinGeckoBaseURL == "" {
		endpoints.CoinGeckoBaseURL = defaultCoinGeckoBaseURL
	}
	if endpoints.GitHubBaseURL == "" {
		endpoints.GitHubBaseURL = defaultGitHubBaseURL
	}
	if endpoints.GDELTBaseURL == "" {
		endpoints.GDELTBaseURL = defaultGDELTBaseURL
	}
	if endpoints.OpenWeatherBaseURL == "" {
		endpoints.OpenWeatherBaseURL = defaultOpenWeatherBaseURL
	}
	if endpoints.AlphaVantageBaseURL == "" {
		endpoints.AlphaVantageBaseURL = defaultAlphaVantageBaseURL
	}
	if endpoints.FinnhubBaseURL == "" {
		endpoints.FinnhubBaseURL = defaultFinnhubBaseURL
	}
	if endpoints.FrankfurterBaseURL == "" {
		endpoints.FrankfurterBaseURL = defaultFrankfurterBaseURL
	}
	if endpoints.CoinCapBaseURL == "" {
		endpoints.CoinCapBaseURL = defaultCoinCapBaseURL
	}
	if endpoints.BinanceBaseURL == "" {
		endpoints.BinanceBaseURL = defaultBinanceBaseURL
	}
	if endpoints.BinanceFuturesBaseURL == "" {
		endpoints.BinanceFuturesBaseURL = defaultBinanceFuturesBaseURL
	}
	if endpoints.CoinbaseBaseURL == "" {
		endpoints.CoinbaseBaseURL = defaultCoinbaseBaseURL
	}
	if endpoints.KrakenBaseURL == "" {
		endpoints.KrakenBaseURL = defaultKrakenBaseURL
	}
	if endpoints.CoinPaprikaBaseURL == "" {
		endpoints.CoinPaprikaBaseURL = defaultCoinPaprikaBaseURL
	}
	if endpoints.CoinloreBaseURL == "" {
		endpoints.CoinloreBaseURL = defaultCoinloreBaseURL
	}
	if endpoints.DefiLlamaBaseURL == "" {
		endpoints.DefiLlamaBaseURL = defaultDefiLlamaBaseURL
	}
	if endpoints.DefiLlamaStablecoinsBaseURL == "" {
		endpoints.DefiLlamaStablecoinsBaseURL = defaultDefiLlamaStablecoinsBaseURL
	}
	if endpoints.DefiLlamaTVLBaseURL == "" {
		endpoints.DefiLlamaTVLBaseURL = defaultDefiLlamaTVLBaseURL
	}
	if endpoints.CryptoCompareBaseURL == "" {
		endpoints.CryptoCompareBaseURL = defaultCryptoCompareBaseURL
	}
	if endpoints.OKXBaseURL == "" {
		endpoints.OKXBaseURL = defaultOKXBaseURL
	}
	if endpoints.KuCoinBaseURL == "" {
		endpoints.KuCoinBaseURL = defaultKuCoinBaseURL
	}
	if endpoints.BybitBaseURL == "" {
		endpoints.BybitBaseURL = defaultBybitBaseURL
	}
	if endpoints.BitfinexBaseURL == "" {
		endpoints.BitfinexBaseURL = defaultBitfinexBaseURL
	}
	if endpoints.BitstampBaseURL == "" {
		endpoints.BitstampBaseURL = defaultBitstampBaseURL
	}
	if endpoints.GateIOBaseURL == "" {
		endpoints.GateIOBaseURL = defaultGateIOBaseURL
	}
	if endpoints.MEXCBaseURL == "" {
		endpoints.MEXCBaseURL = defaultMEXCBaseURL
	}
	if endpoints.CoinMarketCapBaseURL == "" {
		endpoints.CoinMarketCapBaseURL = defaultCoinMarketCapBaseURL
	}
	if endpoints.USGSEarthquakeBaseURL == "" {
		endpoints.USGSEarthquakeBaseURL = defaultUSGSEarthquakeBaseURL
	}
	if endpoints.NWSBaseURL == "" {
		endpoints.NWSBaseURL = defaultNWSBaseURL
	}
	if endpoints.WorldBankBaseURL == "" {
		endpoints.WorldBankBaseURL = defaultWorldBankBaseURL
	}
	if endpoints.BLSBaseURL == "" {
		endpoints.BLSBaseURL = defaultBLSBaseURL
	}
	if endpoints.FREDBaseURL == "" {
		endpoints.FREDBaseURL = defaultFREDBaseURL
	}
	if endpoints.NVDBaseURL == "" {
		endpoints.NVDBaseURL = defaultNVDBaseURL
	}
	if endpoints.ReliefWebBaseURL == "" {
		endpoints.ReliefWebBaseURL = defaultReliefWebBaseURL
	}
	if endpoints.ArxivBaseURL == "" {
		endpoints.ArxivBaseURL = defaultArxivBaseURL
	}
	if endpoints.DexScreenerBaseURL == "" {
		endpoints.DexScreenerBaseURL = defaultDexScreenerBaseURL
	}
	if endpoints.GeckoTerminalBaseURL == "" {
		endpoints.GeckoTerminalBaseURL = defaultGeckoTerminalBaseURL
	}
	if endpoints.AlternativeMeBaseURL == "" {
		endpoints.AlternativeMeBaseURL = defaultAlternativeMeBaseURL
	}
	if endpoints.HackerNewsAlgoliaBaseURL == "" {
		endpoints.HackerNewsAlgoliaBaseURL = defaultHackerNewsAlgoliaBaseURL
	}
	if endpoints.MempoolSpaceBaseURL == "" {
		endpoints.MempoolSpaceBaseURL = defaultMempoolSpaceBaseURL
	}
	if endpoints.EtherscanBaseURL == "" {
		endpoints.EtherscanBaseURL = defaultEtherscanBaseURL
	}
	endpoints.WeatherBaseURL = strings.TrimRight(endpoints.WeatherBaseURL, "/")
	endpoints.CoinGeckoBaseURL = strings.TrimRight(endpoints.CoinGeckoBaseURL, "/")
	endpoints.GitHubBaseURL = strings.TrimRight(endpoints.GitHubBaseURL, "/")
	endpoints.GDELTBaseURL = strings.TrimRight(endpoints.GDELTBaseURL, "/")
	endpoints.OpenWeatherBaseURL = strings.TrimRight(endpoints.OpenWeatherBaseURL, "/")
	endpoints.AlphaVantageBaseURL = strings.TrimRight(endpoints.AlphaVantageBaseURL, "/")
	endpoints.FinnhubBaseURL = strings.TrimRight(endpoints.FinnhubBaseURL, "/")
	endpoints.FrankfurterBaseURL = strings.TrimRight(endpoints.FrankfurterBaseURL, "/")
	endpoints.CoinCapBaseURL = strings.TrimRight(endpoints.CoinCapBaseURL, "/")
	endpoints.BinanceBaseURL = strings.TrimRight(endpoints.BinanceBaseURL, "/")
	endpoints.BinanceFuturesBaseURL = strings.TrimRight(endpoints.BinanceFuturesBaseURL, "/")
	endpoints.CoinbaseBaseURL = strings.TrimRight(endpoints.CoinbaseBaseURL, "/")
	endpoints.KrakenBaseURL = strings.TrimRight(endpoints.KrakenBaseURL, "/")
	endpoints.CoinPaprikaBaseURL = strings.TrimRight(endpoints.CoinPaprikaBaseURL, "/")
	endpoints.CoinloreBaseURL = strings.TrimRight(endpoints.CoinloreBaseURL, "/")
	endpoints.DefiLlamaBaseURL = strings.TrimRight(endpoints.DefiLlamaBaseURL, "/")
	endpoints.DefiLlamaStablecoinsBaseURL = strings.TrimRight(endpoints.DefiLlamaStablecoinsBaseURL, "/")
	endpoints.DefiLlamaTVLBaseURL = strings.TrimRight(endpoints.DefiLlamaTVLBaseURL, "/")
	endpoints.CryptoCompareBaseURL = strings.TrimRight(endpoints.CryptoCompareBaseURL, "/")
	endpoints.OKXBaseURL = strings.TrimRight(endpoints.OKXBaseURL, "/")
	endpoints.KuCoinBaseURL = strings.TrimRight(endpoints.KuCoinBaseURL, "/")
	endpoints.BybitBaseURL = strings.TrimRight(endpoints.BybitBaseURL, "/")
	endpoints.BitfinexBaseURL = strings.TrimRight(endpoints.BitfinexBaseURL, "/")
	endpoints.BitstampBaseURL = strings.TrimRight(endpoints.BitstampBaseURL, "/")
	endpoints.GateIOBaseURL = strings.TrimRight(endpoints.GateIOBaseURL, "/")
	endpoints.MEXCBaseURL = strings.TrimRight(endpoints.MEXCBaseURL, "/")
	endpoints.CoinMarketCapBaseURL = strings.TrimRight(endpoints.CoinMarketCapBaseURL, "/")
	endpoints.USGSEarthquakeBaseURL = strings.TrimRight(endpoints.USGSEarthquakeBaseURL, "/")
	endpoints.NWSBaseURL = strings.TrimRight(endpoints.NWSBaseURL, "/")
	endpoints.WorldBankBaseURL = strings.TrimRight(endpoints.WorldBankBaseURL, "/")
	endpoints.BLSBaseURL = strings.TrimRight(endpoints.BLSBaseURL, "/")
	endpoints.FREDBaseURL = strings.TrimRight(endpoints.FREDBaseURL, "/")
	endpoints.NVDBaseURL = strings.TrimRight(endpoints.NVDBaseURL, "/")
	endpoints.ReliefWebBaseURL = strings.TrimRight(endpoints.ReliefWebBaseURL, "/")
	endpoints.ArxivBaseURL = strings.TrimRight(endpoints.ArxivBaseURL, "/")
	endpoints.DexScreenerBaseURL = strings.TrimRight(endpoints.DexScreenerBaseURL, "/")
	endpoints.GeckoTerminalBaseURL = strings.TrimRight(endpoints.GeckoTerminalBaseURL, "/")
	endpoints.AlternativeMeBaseURL = strings.TrimRight(endpoints.AlternativeMeBaseURL, "/")
	endpoints.HackerNewsAlgoliaBaseURL = strings.TrimRight(endpoints.HackerNewsAlgoliaBaseURL, "/")
	endpoints.MempoolSpaceBaseURL = strings.TrimRight(endpoints.MempoolSpaceBaseURL, "/")
	endpoints.EtherscanBaseURL = strings.TrimRight(endpoints.EtherscanBaseURL, "/")
	return endpoints
}

// normalizeObservation fills hashes, timestamps, and bounded fields for a source observation.
func normalizeObservation(observation SourceObservation, now time.Time) SourceObservation {
	observation.Kind = normalizeToken(observation.Kind, 64)
	observation.Subject = strings.TrimSpace(observation.Subject)
	observation.Title = boundedString(observation.Title, 240)
	observation.Summary = boundedString(observation.Summary, 2000)
	observation.URL = strings.TrimSpace(observation.URL)
	observation.SourceName = boundedString(observation.SourceName, 120)
	observation.DedupKey = normalizeDedupeKey(observation.DedupKey)
	if observation.DedupKey == "" {
		observation.DedupKey = normalizeDedupeKey(observation.Kind + ":" + observation.Subject + ":" + observation.Title)
	}
	if observation.ID == "" {
		observation.ID = "obs-" + shortHash(observation.DedupKey, 16)
	}
	if observation.Fingerprint == "" {
		observation.Fingerprint = shortHash(observation.Kind+"|"+observation.Subject+"|"+observation.Summary+"|"+observation.URL, 24)
	}
	if observation.ObservedAt.IsZero() {
		observation.ObservedAt = now
	}
	observation.LastSeenAt = now
	if observation.FirstSeenAt.IsZero() {
		observation.FirstSeenAt = now
	}
	observation.Confidence = clamp01(observation.Confidence)
	if observation.Probability != nil {
		value := clamp01(*observation.Probability)
		observation.Probability = &value
	}
	observation.Signals = normalizeSignals(observation.Signals)
	observation.Provenance.Adapter = normalizeToken(observation.Provenance.Adapter, 64)
	observation.Provenance.Endpoint = strings.TrimSpace(observation.Provenance.Endpoint)
	if observation.Provenance.RetrievedAt.IsZero() {
		observation.Provenance.RetrievedAt = now
	}
	if observation.Provenance.NormalizerVersion == "" {
		observation.Provenance.NormalizerVersion = "v1"
	}
	return observation
}

// forecastFromObservation converts one normalized observation into a durable assistant forecast record.
func forecastFromObservation(observation SourceObservation, id string, horizon string, reviewAfter time.Duration) assistant.ForecastItem {
	now := observation.ObservedAt.UTC()
	reviewAt := now.Add(reviewAfter)
	state := assistant.ForecastActive
	if observation.Probability == nil {
		state = assistant.ForecastWatching
	}
	return assistant.ForecastItem{
		ID:                  id,
		Topic:               observation.Title,
		Horizon:             horizon,
		State:               state,
		Confidence:          clamp01(observation.Confidence),
		Probability:         observation.Probability,
		Rationale:           observation.Summary,
		Signals:             observation.Signals,
		Sources:             []assistant.Source{{Label: observation.SourceName, URL: observation.URL, Note: observation.Summary}},
		Origin:              "live_ingestion",
		SourceKind:          observation.Kind,
		Subject:             observation.Subject,
		DedupeKey:           observation.DedupKey,
		EvidenceFingerprint: observation.Fingerprint,
		LastObservedAt:      &now,
		NextReviewAt:        &reviewAt,
	}
}

// normalizeDedupeKey makes externally derived deduplication keys stable and storage-safe.
func normalizeDedupeKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == ':' || r == '/' || r == '-' || r == '_' || r == '.' {
			builder.WriteRune(r)
		} else if r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == '|' {
			builder.WriteByte('-')
		}
		if builder.Len() >= 180 {
			break
		}
	}
	return strings.Trim(builder.String(), "-_.:/")
}

// normalizeToken lowercases and bounds compact machine-oriented labels.
func normalizeToken(value string, maxLength int) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			builder.WriteRune(r)
		} else if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
			builder.WriteByte('_')
		}
		if maxLength > 0 && builder.Len() >= maxLength {
			break
		}
	}
	return strings.Trim(builder.String(), "-_.")
}

// normalizeSignals trims and deduplicates UI filter tokens.
func normalizeSignals(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = normalizeToken(value, 64)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
		if len(result) >= 16 {
			break
		}
	}
	return result
}

// boundedString trims whitespace and caps text fields retained in private state.
func boundedString(value string, maxLength int) string {
	value = strings.TrimSpace(value)
	if maxLength > 0 && len(value) > maxLength {
		value = value[:maxLength]
	}
	return value
}

// shortHash returns a hex SHA-256 prefix with a caller-supplied maximum length.
func shortHash(value string, length int) string {
	sum := sha256.Sum256([]byte(value))
	encoded := hex.EncodeToString(sum[:])
	if length > 0 && length < len(encoded) {
		return encoded[:length]
	}
	return encoded
}

// clamp01 bounds probabilities and confidence scores to the closed interval [0,1].
func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

// clampFloat bounds value to the caller-supplied closed interval.
func clampFloat(value float64, minValue float64, maxValue float64) float64 {
	if value < minValue {
		return minValue
	}
	if value > maxValue {
		return maxValue
	}
	return value
}

// withPath appends an API path to a configured base URL.
func withPath(baseURL string, path string) string {
	return strings.TrimRight(baseURL, "/") + path
}

// queryURL appends encoded query parameters to an endpoint URL.
func queryURL(endpoint string, values url.Values) string {
	if len(values) == 0 {
		return endpoint
	}
	return endpoint + "?" + values.Encode()
}

// maxInt returns the larger integer argument.
func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}
