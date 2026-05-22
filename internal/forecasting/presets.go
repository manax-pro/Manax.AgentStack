package forecasting

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/fileops"
)

// WatchPresets is the operator-editable runtime watch list stored outside the static deployment config.
type WatchPresets struct {
	// Version identifies the preset-file schema for future migrations.
	Version int `json:"version"`
	// UpdatedAt is the UTC time when the preset file was most recently written by Manax.
	UpdatedAt time.Time `json:"updated_at"`
	// WeatherLocations contains additional weather watch locations appended to the static config.
	WeatherLocations []config.ForecastingWeatherLocation `json:"weatherLocations"`
	// WeatherAlertLocations contains additional OpenWeather alert watch locations appended to the static config.
	WeatherAlertLocations []config.ForecastingWeatherAlertLocation `json:"weatherAlertLocations"`
	// CryptoAssets contains additional CoinGecko crypto assets appended to the static config.
	CryptoAssets []config.ForecastingCryptoAsset `json:"cryptoAssets"`
	// CoinCapCryptoAssets contains additional CoinCap crypto assets appended to the static config.
	CoinCapCryptoAssets []config.ForecastingCryptoAsset `json:"coinCapCryptoAssets"`
	// BinanceCryptoSymbols contains additional Binance spot pairs appended to the static config.
	BinanceCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"binanceCryptoSymbols"`
	// BinanceDepthSymbols contains additional Binance order-book depth pairs appended to the static config.
	BinanceDepthSymbols []config.ForecastingCryptoExchangeSymbol `json:"binanceDepthSymbols"`
	// BinanceAggTradeSymbols contains additional Binance aggregate-trade pairs appended to the static config.
	BinanceAggTradeSymbols []config.ForecastingCryptoExchangeSymbol `json:"binanceAggTradeSymbols"`
	// BinanceKlineSymbols contains additional Binance recent-candle pairs appended to the static config.
	BinanceKlineSymbols []config.ForecastingCryptoExchangeSymbol `json:"binanceKlineSymbols"`
	// CoinbaseCryptoProducts contains additional Coinbase Exchange products appended to the static config.
	CoinbaseCryptoProducts []config.ForecastingCryptoExchangeSymbol `json:"coinbaseCryptoProducts"`
	// KrakenCryptoPairs contains additional Kraken spot pairs appended to the static config.
	KrakenCryptoPairs []config.ForecastingCryptoExchangeSymbol `json:"krakenCryptoPairs"`
	// KrakenOHLCPairs contains additional Kraken OHLC pairs appended to the static config.
	KrakenOHLCPairs []config.ForecastingCryptoExchangeSymbol `json:"krakenOHLCPairs"`
	// CoinPaprikaCryptoAssets contains additional CoinPaprika asset IDs appended to the static config.
	CoinPaprikaCryptoAssets []config.ForecastingCryptoDataAsset `json:"coinPaprikaCryptoAssets"`
	// CoinloreCryptoAssets contains additional CoinLore numeric asset IDs appended to the static config.
	CoinloreCryptoAssets []config.ForecastingCryptoDataAsset `json:"coinloreCryptoAssets"`
	// DefiLlamaCryptoCoins contains additional DefiLlama coin IDs appended to the static config.
	DefiLlamaCryptoCoins []config.ForecastingCryptoDataAsset `json:"defiLlamaCryptoCoins"`
	// CryptoCompareCryptoAssets contains additional CryptoCompare keyed/free-tier assets appended to the static config.
	CryptoCompareCryptoAssets []config.ForecastingCryptoDataAsset `json:"cryptoCompareCryptoAssets"`
	// OKXCryptoSymbols contains additional OKX spot instruments appended to the static config.
	OKXCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"okxCryptoSymbols"`
	// OKXCandleSymbols contains additional OKX candle instruments appended to the static config.
	OKXCandleSymbols []config.ForecastingCryptoExchangeSymbol `json:"okxCandleSymbols"`
	// OKXTradeSymbols contains additional OKX recent-trade instruments appended to the static config.
	OKXTradeSymbols []config.ForecastingCryptoExchangeSymbol `json:"okxTradeSymbols"`
	// KuCoinCryptoSymbols contains additional KuCoin spot symbols appended to the static config.
	KuCoinCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"kuCoinCryptoSymbols"`
	// KuCoinCandleSymbols contains additional KuCoin candle symbols appended to the static config.
	KuCoinCandleSymbols []config.ForecastingCryptoExchangeSymbol `json:"kuCoinCandleSymbols"`
	// BybitCryptoSymbols contains additional Bybit spot symbols appended to the static config.
	BybitCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"bybitCryptoSymbols"`
	// BybitKlineSymbols contains additional Bybit kline symbols appended to the static config.
	BybitKlineSymbols []config.ForecastingCryptoExchangeSymbol `json:"bybitKlineSymbols"`
	// BitfinexCryptoSymbols contains additional Bitfinex ticker symbols appended to the static config.
	BitfinexCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"bitfinexCryptoSymbols"`
	// BitstampCryptoSymbols contains additional Bitstamp market symbols appended to the static config.
	BitstampCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"bitstampCryptoSymbols"`
	// GateIOCryptoSymbols contains additional Gate.io spot pairs appended to the static config.
	GateIOCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"gateIOCryptoSymbols"`
	// MEXCCryptoSymbols contains additional MEXC spot pairs appended to the static config.
	MEXCCryptoSymbols []config.ForecastingCryptoExchangeSymbol `json:"mexcCryptoSymbols"`
	// CoinMarketCapCryptoAssets contains additional CoinMarketCap keyed/free-plan assets appended to the static config.
	CoinMarketCapCryptoAssets []config.ForecastingCryptoDataAsset `json:"coinMarketCapCryptoAssets"`
	// CoinGeckoMarketChartAssets contains additional CoinGecko market-chart assets appended to the static config.
	CoinGeckoMarketChartAssets []config.ForecastingCryptoDataAsset `json:"coinGeckoMarketChartAssets"`
	// MempoolBitcoinWatches contains additional Bitcoin mempool-congestion watches appended to the static config.
	MempoolBitcoinWatches []config.ForecastingBitcoinNetworkWatch `json:"mempoolBitcoinWatches"`
	// EtherscanGasWatches contains additional Etherscan gas-oracle watches appended to the static config.
	EtherscanGasWatches []config.ForecastingEthereumGasWatch `json:"etherscanGasWatches"`
	// BinanceFuturesSymbols contains additional Binance USD-M futures instruments appended to the static config.
	BinanceFuturesSymbols []config.ForecastingCryptoDerivativesSymbol `json:"binanceFuturesSymbols"`
	// BybitDerivativesSymbols contains additional Bybit derivatives instruments appended to the static config.
	BybitDerivativesSymbols []config.ForecastingCryptoDerivativesSymbol `json:"bybitDerivativesSymbols"`
	// OKXDerivativesInstruments contains additional OKX swap instruments appended to the static config.
	OKXDerivativesInstruments []config.ForecastingCryptoDerivativesSymbol `json:"okxDerivativesInstruments"`
	// DefiLlamaStablecoins contains additional stablecoin peg and supply-flow watches appended to the static config.
	DefiLlamaStablecoins []config.ForecastingStablecoinFlow `json:"defiLlamaStablecoins"`
	// DefiLlamaProtocols contains additional DeFi protocol TVL watches appended to the static config.
	DefiLlamaProtocols []config.ForecastingProtocolTVL `json:"defiLlamaProtocols"`
	// CoinGeckoGlobalWatches contains additional global crypto-market aggregate watches appended to the static config.
	CoinGeckoGlobalWatches []config.ForecastingCoinGeckoGlobalWatch `json:"coinGeckoGlobalWatches"`
	// CoinGeckoTrendingWatches contains additional CoinGecko trending-search watches appended to the static config.
	CoinGeckoTrendingWatches []config.ForecastingCoinGeckoTrendingWatch `json:"coinGeckoTrendingWatches"`
	// DexScreenerBoostWatches contains additional DEX Screener boosted-token watches appended to the static config.
	DexScreenerBoostWatches []config.ForecastingDexScreenerBoostWatch `json:"dexScreenerBoostWatches"`
	// GeckoTerminalPools contains additional GeckoTerminal DEX pool watches appended to the static config.
	GeckoTerminalPools []config.ForecastingGeckoTerminalPool `json:"geckoTerminalPools"`
	// AlternativeFearGreedWatches contains additional crypto sentiment-regime watches appended to the static config.
	AlternativeFearGreedWatches []config.ForecastingAlternativeFearGreedWatch `json:"alternativeFearGreedWatches"`
	// HackerNewsQueries contains additional developer-social queries appended to the static config.
	HackerNewsQueries []config.ForecastingHackerNewsQuery `json:"hackerNewsQueries"`
	// GitHubActivityRepositories contains additional repository-activity watches appended to the static config.
	GitHubActivityRepositories []config.ForecastingGitHubActivityRepository `json:"githubActivityRepositories"`
	// MarketSymbols contains additional Alpha Vantage market symbols appended to the static config.
	MarketSymbols []config.ForecastingMarketSymbol `json:"marketSymbols"`
	// FinnhubMarketSymbols contains additional Finnhub market symbols appended to the static config.
	FinnhubMarketSymbols []config.ForecastingMarketSymbol `json:"finnhubMarketSymbols"`
	// CurrencyPairs contains additional keyless FX pairs appended to the static config.
	CurrencyPairs []config.ForecastingCurrencyPair `json:"currencyPairs"`
	// USGSEarthquakeFeeds contains additional USGS GeoJSON feeds appended to the static config.
	USGSEarthquakeFeeds []config.ForecastingUSGSEarthquakeFeed `json:"usgsEarthquakeFeeds"`
	// NWSAlertRegions contains additional National Weather Service alert areas appended to the static config.
	NWSAlertRegions []config.ForecastingNWSAlertRegion `json:"nwsAlertRegions"`
	// WorldBankIndicators contains additional World Bank indicator watches appended to the static config.
	WorldBankIndicators []config.ForecastingWorldBankIndicator `json:"worldBankIndicators"`
	// BLSSeries contains additional BLS labor-market series appended to the static config.
	BLSSeries []config.ForecastingBLSSeries `json:"blsSeries"`
	// FREDSeries contains additional FRED economic series appended to the static config.
	FREDSeries []config.ForecastingFREDSeries `json:"fredSeries"`
	// NVDQueries contains additional NVD CVE watches appended to the static config.
	NVDQueries []config.ForecastingNVDQuery `json:"nvdQueries"`
	// ReliefWebQueries contains additional ReliefWeb report watches appended to the static config.
	ReliefWebQueries []config.ForecastingReliefWebQuery `json:"reliefWebQueries"`
	// ArxivQueries contains additional arXiv research-trend watches appended to the static config.
	ArxivQueries []config.ForecastingArxivQuery `json:"arxivQueries"`
	// GitHubRepositories contains additional GitHub repositories appended to the static config.
	GitHubRepositories []config.ForecastingGitHubRepository `json:"githubRepositories"`
	// GDELTQueries contains additional GDELT news-risk queries appended to the static config.
	GDELTQueries []config.ForecastingGDELTQuery `json:"gdeltQueries"`
	// StructuredFeeds contains additional commercial JSON feeds appended to the static config.
	StructuredFeeds []config.ForecastingStructuredFeed `json:"structuredFeeds"`
	// EntityAliases contains additional canonicalization rules appended to the static config.
	EntityAliases []config.ForecastingEntityAlias `json:"entityAliases"`
}

// WatchPresetCounts summarizes how many runtime presets are present in each source category.
type WatchPresetCounts struct {
	// WeatherLocations is the number of runtime weather locations.
	WeatherLocations int `json:"weather_locations"`
	// WeatherAlertLocations is the number of runtime OpenWeather alert locations.
	WeatherAlertLocations int `json:"weather_alert_locations"`
	// CryptoAssets is the number of runtime CoinGecko crypto asset entries.
	CryptoAssets int `json:"crypto_assets"`
	// CoinCapCryptoAssets is the number of runtime CoinCap crypto asset entries.
	CoinCapCryptoAssets int `json:"coincap_crypto_assets"`
	// BinanceCryptoSymbols is the number of runtime Binance spot-pair entries.
	BinanceCryptoSymbols int `json:"binance_crypto_symbols"`
	// BinanceDepthSymbols is the number of runtime Binance depth-pair entries.
	BinanceDepthSymbols int `json:"binance_depth_symbols"`
	// BinanceAggTradeSymbols is the number of runtime Binance aggregate-trade entries.
	BinanceAggTradeSymbols int `json:"binance_agg_trade_symbols"`
	// BinanceKlineSymbols is the number of runtime Binance kline-pair entries.
	BinanceKlineSymbols int `json:"binance_kline_symbols"`
	// CoinbaseCryptoProducts is the number of runtime Coinbase product entries.
	CoinbaseCryptoProducts int `json:"coinbase_crypto_products"`
	// KrakenCryptoPairs is the number of runtime Kraken pair entries.
	KrakenCryptoPairs int `json:"kraken_crypto_pairs"`
	// KrakenOHLCPairs is the number of runtime Kraken OHLC pair entries.
	KrakenOHLCPairs int `json:"kraken_ohlc_pairs"`
	// CoinPaprikaCryptoAssets is the number of runtime CoinPaprika asset entries.
	CoinPaprikaCryptoAssets int `json:"coinpaprika_crypto_assets"`
	// CoinloreCryptoAssets is the number of runtime CoinLore asset entries.
	CoinloreCryptoAssets int `json:"coinlore_crypto_assets"`
	// DefiLlamaCryptoCoins is the number of runtime DefiLlama coin entries.
	DefiLlamaCryptoCoins int `json:"defillama_crypto_coins"`
	// CryptoCompareCryptoAssets is the number of runtime CryptoCompare asset entries.
	CryptoCompareCryptoAssets int `json:"cryptocompare_crypto_assets"`
	// OKXCryptoSymbols is the number of runtime OKX spot-instrument entries.
	OKXCryptoSymbols int `json:"okx_crypto_symbols"`
	// OKXCandleSymbols is the number of runtime OKX candle-instrument entries.
	OKXCandleSymbols int `json:"okx_candle_symbols"`
	// OKXTradeSymbols is the number of runtime OKX trade-flow entries.
	OKXTradeSymbols int `json:"okx_trade_symbols"`
	// KuCoinCryptoSymbols is the number of runtime KuCoin spot-symbol entries.
	KuCoinCryptoSymbols int `json:"kucoin_crypto_symbols"`
	// KuCoinCandleSymbols is the number of runtime KuCoin candle entries.
	KuCoinCandleSymbols int `json:"kucoin_candle_symbols"`
	// BybitCryptoSymbols is the number of runtime Bybit spot-symbol entries.
	BybitCryptoSymbols int `json:"bybit_crypto_symbols"`
	// BybitKlineSymbols is the number of runtime Bybit kline entries.
	BybitKlineSymbols int `json:"bybit_kline_symbols"`
	// BitfinexCryptoSymbols is the number of runtime Bitfinex ticker-symbol entries.
	BitfinexCryptoSymbols int `json:"bitfinex_crypto_symbols"`
	// BitstampCryptoSymbols is the number of runtime Bitstamp market-symbol entries.
	BitstampCryptoSymbols int `json:"bitstamp_crypto_symbols"`
	// GateIOCryptoSymbols is the number of runtime Gate.io spot-pair entries.
	GateIOCryptoSymbols int `json:"gateio_crypto_symbols"`
	// MEXCCryptoSymbols is the number of runtime MEXC spot-pair entries.
	MEXCCryptoSymbols int `json:"mexc_crypto_symbols"`
	// CoinMarketCapCryptoAssets is the number of runtime CoinMarketCap asset entries.
	CoinMarketCapCryptoAssets int `json:"coinmarketcap_crypto_assets"`
	// CoinGeckoMarketChartAssets is the number of runtime CoinGecko market-chart asset entries.
	CoinGeckoMarketChartAssets int `json:"coingecko_market_chart_assets"`
	// MempoolBitcoinWatches is the number of runtime Bitcoin mempool-congestion watches.
	MempoolBitcoinWatches int `json:"mempool_bitcoin_watches"`
	// EtherscanGasWatches is the number of runtime Etherscan gas-oracle watches.
	EtherscanGasWatches int `json:"etherscan_gas_watches"`
	// BinanceFuturesSymbols is the number of runtime Binance USD-M futures entries.
	BinanceFuturesSymbols int `json:"binance_futures_symbols"`
	// BybitDerivativesSymbols is the number of runtime Bybit derivatives entries.
	BybitDerivativesSymbols int `json:"bybit_derivatives_symbols"`
	// OKXDerivativesInstruments is the number of runtime OKX derivatives entries.
	OKXDerivativesInstruments int `json:"okx_derivatives_instruments"`
	// DefiLlamaStablecoins is the number of runtime stablecoin-flow watch entries.
	DefiLlamaStablecoins int `json:"defillama_stablecoins"`
	// DefiLlamaProtocols is the number of runtime DeFi protocol TVL entries.
	DefiLlamaProtocols int `json:"defillama_protocols"`
	// CoinGeckoGlobalWatches is the number of runtime global crypto-market watches.
	CoinGeckoGlobalWatches int `json:"coingecko_global_watches"`
	// CoinGeckoTrendingWatches is the number of runtime CoinGecko trending-search watches.
	CoinGeckoTrendingWatches int `json:"coingecko_trending_watches"`
	// DexScreenerBoostWatches is the number of runtime DEX Screener boosted-token watches.
	DexScreenerBoostWatches int `json:"dexscreener_boost_watches"`
	// GeckoTerminalPools is the number of runtime GeckoTerminal DEX pool watches.
	GeckoTerminalPools int `json:"geckoterminal_pools"`
	// AlternativeFearGreedWatches is the number of runtime crypto sentiment-regime watches.
	AlternativeFearGreedWatches int `json:"alternative_fng_watches"`
	// HackerNewsQueries is the number of runtime Hacker News social-volume queries.
	HackerNewsQueries int `json:"hackernews_queries"`
	// GitHubActivityRepositories is the number of runtime GitHub repository-activity watches.
	GitHubActivityRepositories int `json:"github_activity_repositories"`
	// MarketSymbols is the number of runtime Alpha Vantage market-symbol entries.
	MarketSymbols int `json:"market_symbols"`
	// FinnhubMarketSymbols is the number of runtime Finnhub market-symbol entries.
	FinnhubMarketSymbols int `json:"finnhub_market_symbols"`
	// CurrencyPairs is the number of runtime keyless FX pair entries.
	CurrencyPairs int `json:"currency_pairs"`
	// USGSEarthquakeFeeds is the number of runtime USGS earthquake feed entries.
	USGSEarthquakeFeeds int `json:"usgs_earthquake_feeds"`
	// NWSAlertRegions is the number of runtime NWS alert region entries.
	NWSAlertRegions int `json:"nws_alert_regions"`
	// WorldBankIndicators is the number of runtime World Bank indicator entries.
	WorldBankIndicators int `json:"worldbank_indicators"`
	// BLSSeries is the number of runtime BLS labor-market series entries.
	BLSSeries int `json:"bls_series"`
	// FREDSeries is the number of runtime FRED economic series entries.
	FREDSeries int `json:"fred_series"`
	// NVDQueries is the number of runtime NVD CVE query entries.
	NVDQueries int `json:"nvd_queries"`
	// ReliefWebQueries is the number of runtime ReliefWeb report query entries.
	ReliefWebQueries int `json:"reliefweb_queries"`
	// ArxivQueries is the number of runtime arXiv research query entries.
	ArxivQueries int `json:"arxiv_queries"`
	// GitHubRepositories is the number of runtime GitHub release watches.
	GitHubRepositories int `json:"github_repositories"`
	// GDELTQueries is the number of runtime GDELT query watches.
	GDELTQueries int `json:"gdelt_queries"`
	// StructuredFeeds is the number of runtime commercial structured feeds.
	StructuredFeeds int `json:"structured_feeds"`
	// EntityAliases is the number of runtime entity-alias groups.
	EntityAliases int `json:"entity_aliases"`
}

// Counts returns source-category counts for the preset document.
func (p WatchPresets) Counts() WatchPresetCounts {
	return WatchPresetCounts{WeatherLocations: len(p.WeatherLocations), WeatherAlertLocations: len(p.WeatherAlertLocations), CryptoAssets: len(p.CryptoAssets), CoinCapCryptoAssets: len(p.CoinCapCryptoAssets), BinanceCryptoSymbols: len(p.BinanceCryptoSymbols), BinanceDepthSymbols: len(p.BinanceDepthSymbols), BinanceAggTradeSymbols: len(p.BinanceAggTradeSymbols), BinanceKlineSymbols: len(p.BinanceKlineSymbols), CoinbaseCryptoProducts: len(p.CoinbaseCryptoProducts), KrakenCryptoPairs: len(p.KrakenCryptoPairs), KrakenOHLCPairs: len(p.KrakenOHLCPairs), CoinPaprikaCryptoAssets: len(p.CoinPaprikaCryptoAssets), CoinloreCryptoAssets: len(p.CoinloreCryptoAssets), DefiLlamaCryptoCoins: len(p.DefiLlamaCryptoCoins), CryptoCompareCryptoAssets: len(p.CryptoCompareCryptoAssets), OKXCryptoSymbols: len(p.OKXCryptoSymbols), OKXCandleSymbols: len(p.OKXCandleSymbols), OKXTradeSymbols: len(p.OKXTradeSymbols), KuCoinCryptoSymbols: len(p.KuCoinCryptoSymbols), KuCoinCandleSymbols: len(p.KuCoinCandleSymbols), BybitCryptoSymbols: len(p.BybitCryptoSymbols), BybitKlineSymbols: len(p.BybitKlineSymbols), BitfinexCryptoSymbols: len(p.BitfinexCryptoSymbols), BitstampCryptoSymbols: len(p.BitstampCryptoSymbols), GateIOCryptoSymbols: len(p.GateIOCryptoSymbols), MEXCCryptoSymbols: len(p.MEXCCryptoSymbols), CoinMarketCapCryptoAssets: len(p.CoinMarketCapCryptoAssets), CoinGeckoMarketChartAssets: len(p.CoinGeckoMarketChartAssets), MempoolBitcoinWatches: len(p.MempoolBitcoinWatches), EtherscanGasWatches: len(p.EtherscanGasWatches), BinanceFuturesSymbols: len(p.BinanceFuturesSymbols), BybitDerivativesSymbols: len(p.BybitDerivativesSymbols), OKXDerivativesInstruments: len(p.OKXDerivativesInstruments), DefiLlamaStablecoins: len(p.DefiLlamaStablecoins), DefiLlamaProtocols: len(p.DefiLlamaProtocols), CoinGeckoGlobalWatches: len(p.CoinGeckoGlobalWatches), CoinGeckoTrendingWatches: len(p.CoinGeckoTrendingWatches), DexScreenerBoostWatches: len(p.DexScreenerBoostWatches), GeckoTerminalPools: len(p.GeckoTerminalPools), AlternativeFearGreedWatches: len(p.AlternativeFearGreedWatches), HackerNewsQueries: len(p.HackerNewsQueries), GitHubActivityRepositories: len(p.GitHubActivityRepositories), MarketSymbols: len(p.MarketSymbols), FinnhubMarketSymbols: len(p.FinnhubMarketSymbols), CurrencyPairs: len(p.CurrencyPairs), USGSEarthquakeFeeds: len(p.USGSEarthquakeFeeds), NWSAlertRegions: len(p.NWSAlertRegions), WorldBankIndicators: len(p.WorldBankIndicators), BLSSeries: len(p.BLSSeries), FREDSeries: len(p.FREDSeries), NVDQueries: len(p.NVDQueries), ReliefWebQueries: len(p.ReliefWebQueries), ArxivQueries: len(p.ArxivQueries), GitHubRepositories: len(p.GitHubRepositories), GDELTQueries: len(p.GDELTQueries), StructuredFeeds: len(p.StructuredFeeds), EntityAliases: len(p.EntityAliases)}
}

// LoadWatchPresets reads an operator-editable watch-list preset file without requiring that the file already exist.
func LoadWatchPresets(path string) (WatchPresets, error) {
	presets := newWatchPresets()
	if strings.TrimSpace(path) == "" {
		return presets, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return presets, nil
	}
	if err != nil {
		return WatchPresets{}, err
	}
	if err := json.Unmarshal(data, &presets); err != nil {
		return WatchPresets{}, err
	}
	presets.ensure()
	return presets, nil
}

// SaveWatchPresets writes an operator-editable watch-list preset file with private filesystem permissions.
func SaveWatchPresets(path string, presets WatchPresets) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("forecasting presets file path is empty")
	}
	presets.ensure()
	presets.UpdatedAt = time.Now().UTC()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(presets, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// GetWatchPresets returns the runtime presets currently visible to this ingestor.
func (i *Ingestor) GetWatchPresets() (WatchPresets, error) {
	if i == nil {
		return newWatchPresets(), nil
	}
	return LoadWatchPresets(i.cfg.PresetsFile)
}

// SaveWatchPresets replaces the runtime presets visible to future ingestion runs.
func (i *Ingestor) SaveWatchPresets(presets WatchPresets) (WatchPresets, error) {
	if i == nil {
		return WatchPresets{}, errors.New("forecasting ingestor is disabled")
	}
	presets.ensure()
	if err := SaveWatchPresets(i.cfg.PresetsFile, presets); err != nil {
		return WatchPresets{}, err
	}
	return LoadWatchPresets(i.cfg.PresetsFile)
}

// effectiveConfig returns static forecasting config plus operator-editable watch presets.
func (i *Ingestor) effectiveConfig() config.ForecastingConfig {
	if i == nil {
		return config.ForecastingConfig{}
	}
	cfg := i.cfg
	presets := i.loadPresetsLenient()
	cfg.WeatherLocations = mergeWeatherLocations(cfg.WeatherLocations, presets.WeatherLocations)
	cfg.WeatherAlertLocations = mergeWeatherAlertLocations(cfg.WeatherAlertLocations, presets.WeatherAlertLocations)
	cfg.CryptoAssets = mergeCryptoAssets(cfg.CryptoAssets, presets.CryptoAssets)
	cfg.CoinCapCryptoAssets = mergeCryptoAssets(cfg.CoinCapCryptoAssets, presets.CoinCapCryptoAssets)
	cfg.BinanceCryptoSymbols = mergeCryptoExchangeSymbols(cfg.BinanceCryptoSymbols, presets.BinanceCryptoSymbols)
	cfg.BinanceDepthSymbols = mergeCryptoExchangeSymbols(cfg.BinanceDepthSymbols, presets.BinanceDepthSymbols)
	cfg.BinanceAggTradeSymbols = mergeCryptoExchangeSymbols(cfg.BinanceAggTradeSymbols, presets.BinanceAggTradeSymbols)
	cfg.BinanceKlineSymbols = mergeCryptoExchangeSymbols(cfg.BinanceKlineSymbols, presets.BinanceKlineSymbols)
	cfg.CoinbaseCryptoProducts = mergeCryptoExchangeSymbols(cfg.CoinbaseCryptoProducts, presets.CoinbaseCryptoProducts)
	cfg.KrakenCryptoPairs = mergeCryptoExchangeSymbols(cfg.KrakenCryptoPairs, presets.KrakenCryptoPairs)
	cfg.KrakenOHLCPairs = mergeCryptoExchangeSymbols(cfg.KrakenOHLCPairs, presets.KrakenOHLCPairs)
	cfg.CoinPaprikaCryptoAssets = mergeCryptoDataAssets(cfg.CoinPaprikaCryptoAssets, presets.CoinPaprikaCryptoAssets)
	cfg.CoinloreCryptoAssets = mergeCryptoDataAssets(cfg.CoinloreCryptoAssets, presets.CoinloreCryptoAssets)
	cfg.DefiLlamaCryptoCoins = mergeCryptoDataAssets(cfg.DefiLlamaCryptoCoins, presets.DefiLlamaCryptoCoins)
	cfg.CryptoCompareCryptoAssets = mergeCryptoDataAssets(cfg.CryptoCompareCryptoAssets, presets.CryptoCompareCryptoAssets)
	cfg.OKXCryptoSymbols = mergeCryptoExchangeSymbols(cfg.OKXCryptoSymbols, presets.OKXCryptoSymbols)
	cfg.OKXCandleSymbols = mergeCryptoExchangeSymbols(cfg.OKXCandleSymbols, presets.OKXCandleSymbols)
	cfg.OKXTradeSymbols = mergeCryptoExchangeSymbols(cfg.OKXTradeSymbols, presets.OKXTradeSymbols)
	cfg.KuCoinCryptoSymbols = mergeCryptoExchangeSymbols(cfg.KuCoinCryptoSymbols, presets.KuCoinCryptoSymbols)
	cfg.KuCoinCandleSymbols = mergeCryptoExchangeSymbols(cfg.KuCoinCandleSymbols, presets.KuCoinCandleSymbols)
	cfg.BybitCryptoSymbols = mergeCryptoExchangeSymbols(cfg.BybitCryptoSymbols, presets.BybitCryptoSymbols)
	cfg.BybitKlineSymbols = mergeCryptoExchangeSymbols(cfg.BybitKlineSymbols, presets.BybitKlineSymbols)
	cfg.BitfinexCryptoSymbols = mergeCryptoExchangeSymbols(cfg.BitfinexCryptoSymbols, presets.BitfinexCryptoSymbols)
	cfg.BitstampCryptoSymbols = mergeCryptoExchangeSymbols(cfg.BitstampCryptoSymbols, presets.BitstampCryptoSymbols)
	cfg.GateIOCryptoSymbols = mergeCryptoExchangeSymbols(cfg.GateIOCryptoSymbols, presets.GateIOCryptoSymbols)
	cfg.MEXCCryptoSymbols = mergeCryptoExchangeSymbols(cfg.MEXCCryptoSymbols, presets.MEXCCryptoSymbols)
	cfg.CoinMarketCapCryptoAssets = mergeCryptoDataAssets(cfg.CoinMarketCapCryptoAssets, presets.CoinMarketCapCryptoAssets)
	cfg.CoinGeckoMarketChartAssets = mergeCryptoDataAssets(cfg.CoinGeckoMarketChartAssets, presets.CoinGeckoMarketChartAssets)
	cfg.MempoolBitcoinWatches = mergeBitcoinNetworkWatches(cfg.MempoolBitcoinWatches, presets.MempoolBitcoinWatches)
	cfg.EtherscanGasWatches = mergeEthereumGasWatches(cfg.EtherscanGasWatches, presets.EtherscanGasWatches)
	cfg.BinanceFuturesSymbols = mergeCryptoDerivativesSymbols(cfg.BinanceFuturesSymbols, presets.BinanceFuturesSymbols)
	cfg.BybitDerivativesSymbols = mergeCryptoDerivativesSymbols(cfg.BybitDerivativesSymbols, presets.BybitDerivativesSymbols)
	cfg.OKXDerivativesInstruments = mergeCryptoDerivativesSymbols(cfg.OKXDerivativesInstruments, presets.OKXDerivativesInstruments)
	cfg.DefiLlamaStablecoins = mergeStablecoinFlows(cfg.DefiLlamaStablecoins, presets.DefiLlamaStablecoins)
	cfg.DefiLlamaProtocols = mergeProtocolTVLs(cfg.DefiLlamaProtocols, presets.DefiLlamaProtocols)
	cfg.CoinGeckoGlobalWatches = mergeCoinGeckoGlobalWatches(cfg.CoinGeckoGlobalWatches, presets.CoinGeckoGlobalWatches)
	cfg.CoinGeckoTrendingWatches = mergeCoinGeckoTrendingWatches(cfg.CoinGeckoTrendingWatches, presets.CoinGeckoTrendingWatches)
	cfg.DexScreenerBoostWatches = mergeDexScreenerBoostWatches(cfg.DexScreenerBoostWatches, presets.DexScreenerBoostWatches)
	cfg.GeckoTerminalPools = mergeGeckoTerminalPools(cfg.GeckoTerminalPools, presets.GeckoTerminalPools)
	cfg.AlternativeFearGreedWatches = mergeAlternativeFearGreedWatches(cfg.AlternativeFearGreedWatches, presets.AlternativeFearGreedWatches)
	cfg.HackerNewsQueries = mergeHackerNewsQueries(cfg.HackerNewsQueries, presets.HackerNewsQueries)
	cfg.GitHubActivityRepositories = mergeGitHubActivityRepositories(cfg.GitHubActivityRepositories, presets.GitHubActivityRepositories)
	cfg.MarketSymbols = mergeMarketSymbols(cfg.MarketSymbols, presets.MarketSymbols)
	cfg.FinnhubMarketSymbols = mergeMarketSymbols(cfg.FinnhubMarketSymbols, presets.FinnhubMarketSymbols)
	cfg.CurrencyPairs = mergeCurrencyPairs(cfg.CurrencyPairs, presets.CurrencyPairs)
	cfg.USGSEarthquakeFeeds = mergeUSGSEarthquakeFeeds(cfg.USGSEarthquakeFeeds, presets.USGSEarthquakeFeeds)
	cfg.NWSAlertRegions = mergeNWSAlertRegions(cfg.NWSAlertRegions, presets.NWSAlertRegions)
	cfg.WorldBankIndicators = mergeWorldBankIndicators(cfg.WorldBankIndicators, presets.WorldBankIndicators)
	cfg.BLSSeries = mergeBLSSeries(cfg.BLSSeries, presets.BLSSeries)
	cfg.FREDSeries = mergeFREDSeries(cfg.FREDSeries, presets.FREDSeries)
	cfg.NVDQueries = mergeNVDQueries(cfg.NVDQueries, presets.NVDQueries)
	cfg.ReliefWebQueries = mergeReliefWebQueries(cfg.ReliefWebQueries, presets.ReliefWebQueries)
	cfg.ArxivQueries = mergeArxivQueries(cfg.ArxivQueries, presets.ArxivQueries)
	cfg.GitHubRepositories = mergeGitHubRepositories(cfg.GitHubRepositories, presets.GitHubRepositories)
	cfg.GDELTQueries = mergeGDELTQueries(cfg.GDELTQueries, presets.GDELTQueries)
	cfg.StructuredFeeds = mergeStructuredFeeds(cfg.StructuredFeeds, presets.StructuredFeeds)
	cfg.EntityAliases = mergeEntityAliases(cfg.EntityAliases, presets.EntityAliases)
	cfg.Normalize()
	return cfg
}

// activeConfig returns the run-scoped config while an ingestion pass is executing, otherwise the base config.
func (i *Ingestor) activeConfig() config.ForecastingConfig {
	if i == nil {
		return config.ForecastingConfig{}
	}
	if i.runCfg.StateFile != "" {
		return i.runCfg
	}
	return i.cfg
}

// loadPresetsLenient loads presets and degrades to an empty preset document if the file is absent or malformed.
func (i *Ingestor) loadPresetsLenient() WatchPresets {
	presets, err := LoadWatchPresets(i.cfg.PresetsFile)
	if err != nil {
		return newWatchPresets()
	}
	return presets
}

// newWatchPresets returns an empty preset document with initialized slices.
func newWatchPresets() WatchPresets {
	return WatchPresets{Version: 1, UpdatedAt: time.Now().UTC(), WeatherLocations: []config.ForecastingWeatherLocation{}, WeatherAlertLocations: []config.ForecastingWeatherAlertLocation{}, CryptoAssets: []config.ForecastingCryptoAsset{}, CoinCapCryptoAssets: []config.ForecastingCryptoAsset{}, BinanceCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, BinanceDepthSymbols: []config.ForecastingCryptoExchangeSymbol{}, BinanceAggTradeSymbols: []config.ForecastingCryptoExchangeSymbol{}, BinanceKlineSymbols: []config.ForecastingCryptoExchangeSymbol{}, CoinbaseCryptoProducts: []config.ForecastingCryptoExchangeSymbol{}, KrakenCryptoPairs: []config.ForecastingCryptoExchangeSymbol{}, KrakenOHLCPairs: []config.ForecastingCryptoExchangeSymbol{}, CoinPaprikaCryptoAssets: []config.ForecastingCryptoDataAsset{}, CoinloreCryptoAssets: []config.ForecastingCryptoDataAsset{}, DefiLlamaCryptoCoins: []config.ForecastingCryptoDataAsset{}, CryptoCompareCryptoAssets: []config.ForecastingCryptoDataAsset{}, OKXCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, OKXCandleSymbols: []config.ForecastingCryptoExchangeSymbol{}, OKXTradeSymbols: []config.ForecastingCryptoExchangeSymbol{}, KuCoinCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, KuCoinCandleSymbols: []config.ForecastingCryptoExchangeSymbol{}, BybitCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, BybitKlineSymbols: []config.ForecastingCryptoExchangeSymbol{}, BitfinexCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, BitstampCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, GateIOCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, MEXCCryptoSymbols: []config.ForecastingCryptoExchangeSymbol{}, CoinMarketCapCryptoAssets: []config.ForecastingCryptoDataAsset{}, CoinGeckoMarketChartAssets: []config.ForecastingCryptoDataAsset{}, MempoolBitcoinWatches: []config.ForecastingBitcoinNetworkWatch{}, EtherscanGasWatches: []config.ForecastingEthereumGasWatch{}, BinanceFuturesSymbols: []config.ForecastingCryptoDerivativesSymbol{}, BybitDerivativesSymbols: []config.ForecastingCryptoDerivativesSymbol{}, OKXDerivativesInstruments: []config.ForecastingCryptoDerivativesSymbol{}, DefiLlamaStablecoins: []config.ForecastingStablecoinFlow{}, DefiLlamaProtocols: []config.ForecastingProtocolTVL{}, CoinGeckoGlobalWatches: []config.ForecastingCoinGeckoGlobalWatch{}, CoinGeckoTrendingWatches: []config.ForecastingCoinGeckoTrendingWatch{}, DexScreenerBoostWatches: []config.ForecastingDexScreenerBoostWatch{}, GeckoTerminalPools: []config.ForecastingGeckoTerminalPool{}, AlternativeFearGreedWatches: []config.ForecastingAlternativeFearGreedWatch{}, HackerNewsQueries: []config.ForecastingHackerNewsQuery{}, GitHubActivityRepositories: []config.ForecastingGitHubActivityRepository{}, MarketSymbols: []config.ForecastingMarketSymbol{}, FinnhubMarketSymbols: []config.ForecastingMarketSymbol{}, CurrencyPairs: []config.ForecastingCurrencyPair{}, USGSEarthquakeFeeds: []config.ForecastingUSGSEarthquakeFeed{}, NWSAlertRegions: []config.ForecastingNWSAlertRegion{}, WorldBankIndicators: []config.ForecastingWorldBankIndicator{}, BLSSeries: []config.ForecastingBLSSeries{}, FREDSeries: []config.ForecastingFREDSeries{}, NVDQueries: []config.ForecastingNVDQuery{}, ReliefWebQueries: []config.ForecastingReliefWebQuery{}, ArxivQueries: []config.ForecastingArxivQuery{}, GitHubRepositories: []config.ForecastingGitHubRepository{}, GDELTQueries: []config.ForecastingGDELTQuery{}, StructuredFeeds: []config.ForecastingStructuredFeed{}, EntityAliases: []config.ForecastingEntityAlias{}}
}

// ensure repairs missing fields after JSON loading or client submission.
func (p *WatchPresets) ensure() {
	if p.Version == 0 {
		p.Version = 1
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
	if p.WeatherLocations == nil {
		p.WeatherLocations = []config.ForecastingWeatherLocation{}
	}
	if p.WeatherAlertLocations == nil {
		p.WeatherAlertLocations = []config.ForecastingWeatherAlertLocation{}
	}
	if p.CryptoAssets == nil {
		p.CryptoAssets = []config.ForecastingCryptoAsset{}
	}
	if p.CoinCapCryptoAssets == nil {
		p.CoinCapCryptoAssets = []config.ForecastingCryptoAsset{}
	}
	if p.BinanceCryptoSymbols == nil {
		p.BinanceCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BinanceDepthSymbols == nil {
		p.BinanceDepthSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BinanceAggTradeSymbols == nil {
		p.BinanceAggTradeSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BinanceKlineSymbols == nil {
		p.BinanceKlineSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.CoinbaseCryptoProducts == nil {
		p.CoinbaseCryptoProducts = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.KrakenCryptoPairs == nil {
		p.KrakenCryptoPairs = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.KrakenOHLCPairs == nil {
		p.KrakenOHLCPairs = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.CoinPaprikaCryptoAssets == nil {
		p.CoinPaprikaCryptoAssets = []config.ForecastingCryptoDataAsset{}
	}
	if p.CoinloreCryptoAssets == nil {
		p.CoinloreCryptoAssets = []config.ForecastingCryptoDataAsset{}
	}
	if p.DefiLlamaCryptoCoins == nil {
		p.DefiLlamaCryptoCoins = []config.ForecastingCryptoDataAsset{}
	}
	if p.CryptoCompareCryptoAssets == nil {
		p.CryptoCompareCryptoAssets = []config.ForecastingCryptoDataAsset{}
	}
	if p.OKXCryptoSymbols == nil {
		p.OKXCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.OKXCandleSymbols == nil {
		p.OKXCandleSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.OKXTradeSymbols == nil {
		p.OKXTradeSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.KuCoinCryptoSymbols == nil {
		p.KuCoinCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.KuCoinCandleSymbols == nil {
		p.KuCoinCandleSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BybitCryptoSymbols == nil {
		p.BybitCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BybitKlineSymbols == nil {
		p.BybitKlineSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BitfinexCryptoSymbols == nil {
		p.BitfinexCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.BitstampCryptoSymbols == nil {
		p.BitstampCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.GateIOCryptoSymbols == nil {
		p.GateIOCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.MEXCCryptoSymbols == nil {
		p.MEXCCryptoSymbols = []config.ForecastingCryptoExchangeSymbol{}
	}
	if p.CoinMarketCapCryptoAssets == nil {
		p.CoinMarketCapCryptoAssets = []config.ForecastingCryptoDataAsset{}
	}
	if p.CoinGeckoMarketChartAssets == nil {
		p.CoinGeckoMarketChartAssets = []config.ForecastingCryptoDataAsset{}
	}
	if p.MempoolBitcoinWatches == nil {
		p.MempoolBitcoinWatches = []config.ForecastingBitcoinNetworkWatch{}
	}
	if p.EtherscanGasWatches == nil {
		p.EtherscanGasWatches = []config.ForecastingEthereumGasWatch{}
	}
	if p.BinanceFuturesSymbols == nil {
		p.BinanceFuturesSymbols = []config.ForecastingCryptoDerivativesSymbol{}
	}
	if p.BybitDerivativesSymbols == nil {
		p.BybitDerivativesSymbols = []config.ForecastingCryptoDerivativesSymbol{}
	}
	if p.OKXDerivativesInstruments == nil {
		p.OKXDerivativesInstruments = []config.ForecastingCryptoDerivativesSymbol{}
	}
	if p.DefiLlamaStablecoins == nil {
		p.DefiLlamaStablecoins = []config.ForecastingStablecoinFlow{}
	}
	if p.DefiLlamaProtocols == nil {
		p.DefiLlamaProtocols = []config.ForecastingProtocolTVL{}
	}
	if p.CoinGeckoGlobalWatches == nil {
		p.CoinGeckoGlobalWatches = []config.ForecastingCoinGeckoGlobalWatch{}
	}
	if p.CoinGeckoTrendingWatches == nil {
		p.CoinGeckoTrendingWatches = []config.ForecastingCoinGeckoTrendingWatch{}
	}
	if p.DexScreenerBoostWatches == nil {
		p.DexScreenerBoostWatches = []config.ForecastingDexScreenerBoostWatch{}
	}
	if p.GeckoTerminalPools == nil {
		p.GeckoTerminalPools = []config.ForecastingGeckoTerminalPool{}
	}
	if p.AlternativeFearGreedWatches == nil {
		p.AlternativeFearGreedWatches = []config.ForecastingAlternativeFearGreedWatch{}
	}
	if p.HackerNewsQueries == nil {
		p.HackerNewsQueries = []config.ForecastingHackerNewsQuery{}
	}
	if p.GitHubActivityRepositories == nil {
		p.GitHubActivityRepositories = []config.ForecastingGitHubActivityRepository{}
	}
	if p.MarketSymbols == nil {
		p.MarketSymbols = []config.ForecastingMarketSymbol{}
	}
	if p.FinnhubMarketSymbols == nil {
		p.FinnhubMarketSymbols = []config.ForecastingMarketSymbol{}
	}
	if p.CurrencyPairs == nil {
		p.CurrencyPairs = []config.ForecastingCurrencyPair{}
	}
	if p.USGSEarthquakeFeeds == nil {
		p.USGSEarthquakeFeeds = []config.ForecastingUSGSEarthquakeFeed{}
	}
	if p.NWSAlertRegions == nil {
		p.NWSAlertRegions = []config.ForecastingNWSAlertRegion{}
	}
	if p.WorldBankIndicators == nil {
		p.WorldBankIndicators = []config.ForecastingWorldBankIndicator{}
	}
	if p.BLSSeries == nil {
		p.BLSSeries = []config.ForecastingBLSSeries{}
	}
	if p.FREDSeries == nil {
		p.FREDSeries = []config.ForecastingFREDSeries{}
	}
	if p.NVDQueries == nil {
		p.NVDQueries = []config.ForecastingNVDQuery{}
	}
	if p.ReliefWebQueries == nil {
		p.ReliefWebQueries = []config.ForecastingReliefWebQuery{}
	}
	if p.ArxivQueries == nil {
		p.ArxivQueries = []config.ForecastingArxivQuery{}
	}
	if p.GitHubRepositories == nil {
		p.GitHubRepositories = []config.ForecastingGitHubRepository{}
	}
	if p.GDELTQueries == nil {
		p.GDELTQueries = []config.ForecastingGDELTQuery{}
	}
	if p.StructuredFeeds == nil {
		p.StructuredFeeds = []config.ForecastingStructuredFeed{}
	}
	if p.EntityAliases == nil {
		p.EntityAliases = []config.ForecastingEntityAlias{}
	}
}

// mergeWeatherLocations appends unique runtime weather locations to static config entries.
func mergeWeatherLocations(base []config.ForecastingWeatherLocation, extra []config.ForecastingWeatherLocation) []config.ForecastingWeatherLocation {
	result := append([]config.ForecastingWeatherLocation{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.ID+"|"+item.Name))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.ID + "|" + item.Name))
		if key == "|" || strings.TrimSpace(item.Name) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeWeatherAlertLocations appends unique runtime OpenWeather alert locations to static config entries.
func mergeWeatherAlertLocations(base []config.ForecastingWeatherAlertLocation, extra []config.ForecastingWeatherAlertLocation) []config.ForecastingWeatherAlertLocation {
	result := append([]config.ForecastingWeatherAlertLocation{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.ID+"|"+item.Name))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.ID + "|" + item.Name))
		if key == "|" || strings.TrimSpace(item.Name) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCryptoAssets appends unique runtime crypto assets to static config entries.
func mergeCryptoAssets(base []config.ForecastingCryptoAsset, extra []config.ForecastingCryptoAsset) []config.ForecastingCryptoAsset {
	result := append([]config.ForecastingCryptoAsset{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.ID))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.ID))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.VSCurrency == "" {
			item.VSCurrency = "usd"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCryptoExchangeSymbols appends unique runtime public-exchange crypto pairs to static config entries.
func mergeCryptoExchangeSymbols(base []config.ForecastingCryptoExchangeSymbol, extra []config.ForecastingCryptoExchangeSymbol) []config.ForecastingCryptoExchangeSymbol {
	result := append([]config.ForecastingCryptoExchangeSymbol{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Symbol))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Symbol))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCryptoDataAssets appends unique runtime crypto-data aggregator assets to static config entries.
func mergeCryptoDataAssets(base []config.ForecastingCryptoDataAsset, extra []config.ForecastingCryptoDataAsset) []config.ForecastingCryptoDataAsset {
	result := append([]config.ForecastingCryptoDataAsset{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.ID+"|"+item.Symbol))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.ID + "|" + item.Symbol))
		if key == "|" || strings.TrimSpace(item.ID) == "" && strings.TrimSpace(item.Symbol) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.QuoteCurrency == "" {
			item.QuoteCurrency = "usd"
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeBitcoinNetworkWatches appends unique runtime Bitcoin network watches to static config entries.
func mergeBitcoinNetworkWatches(base []config.ForecastingBitcoinNetworkWatch, extra []config.ForecastingBitcoinNetworkWatch) []config.ForecastingBitcoinNetworkWatch {
	result := append([]config.ForecastingBitcoinNetworkWatch{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		key := strings.ToLower(strings.TrimSpace(item.Name))
		if key == "" {
			key = "bitcoin-network"
		}
		seen[key] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name))
		if key == "" {
			key = "bitcoin-network"
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "6h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeEthereumGasWatches appends unique runtime Ethereum gas watches to static config entries.
func mergeEthereumGasWatches(base []config.ForecastingEthereumGasWatch, extra []config.ForecastingEthereumGasWatch) []config.ForecastingEthereumGasWatch {
	result := append([]config.ForecastingEthereumGasWatch{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.TrimSpace(item.ChainID+"|"+item.Name)] = struct{}{}
	}
	for _, item := range extra {
		key := strings.TrimSpace(item.ChainID + "|" + item.Name)
		if key == "|" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.ChainID == "" {
			item.ChainID = "1"
		}
		if item.Horizon == "" {
			item.Horizon = "6h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCryptoDerivativesSymbols appends unique runtime derivatives instruments to static config entries.
func mergeCryptoDerivativesSymbols(base []config.ForecastingCryptoDerivativesSymbol, extra []config.ForecastingCryptoDerivativesSymbol) []config.ForecastingCryptoDerivativesSymbol {
	result := append([]config.ForecastingCryptoDerivativesSymbol{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Symbol+"|"+item.Category))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Symbol + "|" + item.Category))
		if key == "|" || strings.TrimSpace(item.Symbol) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "8h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeStablecoinFlows appends unique runtime stablecoin-flow watches to static config entries.
func mergeStablecoinFlows(base []config.ForecastingStablecoinFlow, extra []config.ForecastingStablecoinFlow) []config.ForecastingStablecoinFlow {
	result := append([]config.ForecastingStablecoinFlow{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.ID+"|"+item.Symbol+"|"+item.Chain))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.ID + "|" + item.Symbol + "|" + item.Chain))
		if key == "||" || strings.TrimSpace(item.ID) == "" && strings.TrimSpace(item.Symbol) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeProtocolTVLs appends unique runtime protocol TVL watches to static config entries.
func mergeProtocolTVLs(base []config.ForecastingProtocolTVL, extra []config.ForecastingProtocolTVL) []config.ForecastingProtocolTVL {
	result := append([]config.ForecastingProtocolTVL{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Slug))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Slug))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCoinGeckoGlobalWatches appends unique runtime global crypto-market watches to static config entries.
func mergeCoinGeckoGlobalWatches(base []config.ForecastingCoinGeckoGlobalWatch, extra []config.ForecastingCoinGeckoGlobalWatch) []config.ForecastingCoinGeckoGlobalWatch {
	result := append([]config.ForecastingCoinGeckoGlobalWatch{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.QuoteCurrency))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.QuoteCurrency))
		if key == "|" {
			key = "global|usd"
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.QuoteCurrency == "" {
			item.QuoteCurrency = "usd"
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCoinGeckoTrendingWatches appends unique runtime trending-search watches to static config entries.
func mergeCoinGeckoTrendingWatches(base []config.ForecastingCoinGeckoTrendingWatch, extra []config.ForecastingCoinGeckoTrendingWatch) []config.ForecastingCoinGeckoTrendingWatch {
	result := append([]config.ForecastingCoinGeckoTrendingWatch{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.QuoteCurrency))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.QuoteCurrency))
		if key == "|" {
			key = "trending|usd"
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.QuoteCurrency == "" {
			item.QuoteCurrency = "usd"
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		if item.MaxItems == 0 {
			item.MaxItems = 15
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeDexScreenerBoostWatches appends unique runtime DEX Screener boost watches to static config entries.
func mergeDexScreenerBoostWatches(base []config.ForecastingDexScreenerBoostWatch, extra []config.ForecastingDexScreenerBoostWatch) []config.ForecastingDexScreenerBoostWatch {
	result := append([]config.ForecastingDexScreenerBoostWatch{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.Mode+"|"+item.ChainID))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.Mode + "|" + item.ChainID))
		if key == "||" {
			key = "boosts|latest|"
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Mode == "" {
			item.Mode = "latest"
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		if item.MaxItems == 0 {
			item.MaxItems = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeGeckoTerminalPools appends unique runtime GeckoTerminal pool watches to static config entries.
func mergeGeckoTerminalPools(base []config.ForecastingGeckoTerminalPool, extra []config.ForecastingGeckoTerminalPool) []config.ForecastingGeckoTerminalPool {
	result := append([]config.ForecastingGeckoTerminalPool{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Network+":"+item.PoolAddress))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Network + ":" + item.PoolAddress))
		if key == ":" || strings.TrimSpace(item.Network) == "" || strings.TrimSpace(item.PoolAddress) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeAlternativeFearGreedWatches appends unique runtime sentiment-regime watches to static config entries.
func mergeAlternativeFearGreedWatches(base []config.ForecastingAlternativeFearGreedWatch, extra []config.ForecastingAlternativeFearGreedWatch) []config.ForecastingAlternativeFearGreedWatch {
	result := append([]config.ForecastingAlternativeFearGreedWatch{}, base...)
	if len(extra) == 0 {
		return result
	}
	if len(result) == 0 {
		result = append(result, extra[0])
	}
	for index := range result {
		if result[index].Horizon == "" {
			result[index].Horizon = "24h"
		}
	}
	return result
}

// mergeHackerNewsQueries appends unique runtime Hacker News social-volume queries to static config entries.
func mergeHackerNewsQueries(base []config.ForecastingHackerNewsQuery, extra []config.ForecastingHackerNewsQuery) []config.ForecastingHackerNewsQuery {
	result := append([]config.ForecastingHackerNewsQuery{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.Query))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.Query))
		if key == "|" || strings.TrimSpace(item.Query) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		if item.MaxHits == 0 {
			item.MaxHits = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeGitHubActivityRepositories appends unique runtime repository-activity watches to static config entries.
func mergeGitHubActivityRepositories(base []config.ForecastingGitHubActivityRepository, extra []config.ForecastingGitHubActivityRepository) []config.ForecastingGitHubActivityRepository {
	result := append([]config.ForecastingGitHubActivityRepository{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Owner+"/"+item.Name))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Owner + "/" + item.Name))
		if key == "/" || strings.TrimSpace(item.Owner) == "" || strings.TrimSpace(item.Name) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "7d"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeMarketSymbols appends unique runtime market symbols to static config entries.
func mergeMarketSymbols(base []config.ForecastingMarketSymbol, extra []config.ForecastingMarketSymbol) []config.ForecastingMarketSymbol {
	result := append([]config.ForecastingMarketSymbol{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Symbol))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Symbol))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeCurrencyPairs appends unique runtime FX pairs to static config entries.
func mergeCurrencyPairs(base []config.ForecastingCurrencyPair, extra []config.ForecastingCurrencyPair) []config.ForecastingCurrencyPair {
	result := append([]config.ForecastingCurrencyPair{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Base+"/"+item.Quote))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Base + "/" + item.Quote))
		if key == "/" || strings.TrimSpace(item.Base) == "" || strings.TrimSpace(item.Quote) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeUSGSEarthquakeFeeds appends unique runtime USGS earthquake feeds to static config entries.
func mergeUSGSEarthquakeFeeds(base []config.ForecastingUSGSEarthquakeFeed, extra []config.ForecastingUSGSEarthquakeFeed) []config.ForecastingUSGSEarthquakeFeed {
	result := append([]config.ForecastingUSGSEarthquakeFeed{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.FeedPath))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.FeedPath))
		if key == "|" || strings.TrimSpace(item.FeedPath) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		if item.MaxItems == 0 {
			item.MaxItems = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeNWSAlertRegions appends unique runtime NWS alert areas to static config entries.
func mergeNWSAlertRegions(base []config.ForecastingNWSAlertRegion, extra []config.ForecastingNWSAlertRegion) []config.ForecastingNWSAlertRegion {
	result := append([]config.ForecastingNWSAlertRegion{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Area))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Area))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "24h"
		}
		if item.MaxItems == 0 {
			item.MaxItems = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeWorldBankIndicators appends unique runtime World Bank indicators to static config entries.
func mergeWorldBankIndicators(base []config.ForecastingWorldBankIndicator, extra []config.ForecastingWorldBankIndicator) []config.ForecastingWorldBankIndicator {
	result := append([]config.ForecastingWorldBankIndicator{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.Country+":"+item.Indicator))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.Country + ":" + item.Indicator))
		if key == ":" || strings.TrimSpace(item.Country) == "" || strings.TrimSpace(item.Indicator) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "1y"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeBLSSeries appends unique runtime BLS series to static config entries.
func mergeBLSSeries(base []config.ForecastingBLSSeries, extra []config.ForecastingBLSSeries) []config.ForecastingBLSSeries {
	result := append([]config.ForecastingBLSSeries{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.SeriesID))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.SeriesID))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "1m"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeFREDSeries appends unique runtime FRED series to static config entries.
func mergeFREDSeries(base []config.ForecastingFREDSeries, extra []config.ForecastingFREDSeries) []config.ForecastingFREDSeries {
	result := append([]config.ForecastingFREDSeries{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToUpper(strings.TrimSpace(item.SeriesID))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToUpper(strings.TrimSpace(item.SeriesID))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "1m"
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeNVDQueries appends unique runtime NVD queries to static config entries.
func mergeNVDQueries(base []config.ForecastingNVDQuery, extra []config.ForecastingNVDQuery) []config.ForecastingNVDQuery {
	result := append([]config.ForecastingNVDQuery{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.Keyword))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.Keyword))
		if key == "|" || strings.TrimSpace(item.Keyword) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "7d"
		}
		if item.MaxResults == 0 {
			item.MaxResults = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeReliefWebQueries appends unique runtime ReliefWeb queries to static config entries.
func mergeReliefWebQueries(base []config.ForecastingReliefWebQuery, extra []config.ForecastingReliefWebQuery) []config.ForecastingReliefWebQuery {
	result := append([]config.ForecastingReliefWebQuery{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.Query+"|"+item.Country))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.Query + "|" + item.Country))
		if key == "||" || strings.TrimSpace(item.Query) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "72h"
		}
		if item.Limit == 0 {
			item.Limit = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeArxivQueries appends unique runtime arXiv research queries to static config entries.
func mergeArxivQueries(base []config.ForecastingArxivQuery, extra []config.ForecastingArxivQuery) []config.ForecastingArxivQuery {
	result := append([]config.ForecastingArxivQuery{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.SearchQuery))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.SearchQuery))
		if key == "|" || strings.TrimSpace(item.SearchQuery) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "7d"
		}
		if item.MaxResults == 0 {
			item.MaxResults = 10
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeGitHubRepositories appends unique runtime release watches to static config entries.
func mergeGitHubRepositories(base []config.ForecastingGitHubRepository, extra []config.ForecastingGitHubRepository) []config.ForecastingGitHubRepository {
	result := append([]config.ForecastingGitHubRepository{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Owner+"/"+item.Name))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Owner + "/" + item.Name))
		if key == "/" || strings.TrimSpace(item.Owner) == "" || strings.TrimSpace(item.Name) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeGDELTQueries appends unique runtime news-risk queries to static config entries.
func mergeGDELTQueries(base []config.ForecastingGDELTQuery, extra []config.ForecastingGDELTQuery) []config.ForecastingGDELTQuery {
	result := append([]config.ForecastingGDELTQuery{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name))
		if key == "" || strings.TrimSpace(item.Query) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Horizon == "" {
			item.Horizon = "72h"
		}
		if item.MaxRecords == 0 {
			item.MaxRecords = 20
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i int, j int) bool { return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name) })
	return result
}

// mergeStructuredFeeds appends unique runtime structured feeds to static config entries.
func mergeStructuredFeeds(base []config.ForecastingStructuredFeed, extra []config.ForecastingStructuredFeed) []config.ForecastingStructuredFeed {
	result := append([]config.ForecastingStructuredFeed{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Name+"|"+item.URL))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Name + "|" + item.URL))
		if key == "|" || strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.URL) == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		if item.Kind == "" {
			item.Kind = "structured_feed"
		}
		if item.Horizon == "" {
			item.Horizon = "72h"
		}
		if item.MaxItems == 0 {
			item.MaxItems = 10
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// mergeEntityAliases appends unique runtime entity aliases to static config entries.
func mergeEntityAliases(base []config.ForecastingEntityAlias, extra []config.ForecastingEntityAlias) []config.ForecastingEntityAlias {
	result := append([]config.ForecastingEntityAlias{}, base...)
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, item := range result {
		seen[strings.ToLower(strings.TrimSpace(item.Canonical))] = struct{}{}
	}
	for _, item := range extra {
		key := strings.ToLower(strings.TrimSpace(item.Canonical))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}
