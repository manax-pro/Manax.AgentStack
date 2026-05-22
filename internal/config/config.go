package config

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"manax/agent-stack/internal/fileops"
)

// Default deployment identifiers used when no operator-specific config is provided.
const (
	// defaultDomain is the public hostname used when no deployment-specific domain has been supplied.
	defaultDomain = "agent.manax.pro"
	// defaultServiceUser is the unprivileged Linux account used by the default production deployment.
	defaultServiceUser = "manax_agent"
)

// Validation patterns used to keep generated shell, PM2, and Linux account values safe.
var (
	// environmentNamePattern matches POSIX-compatible environment variable names accepted by deployment scripts and PM2.
	environmentNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// serviceUserPattern restricts automatically created Linux accounts to conservative system-user names.
	serviceUserPattern = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
)

// Secret validation constants shared by direct environment and file-backed secret loading.
const (
	// secretFileEnvSuffix is appended to a secret environment variable name to find a file-backed alternative.
	secretFileEnvSuffix = "_FILE"
	// minPublicSecretLength rejects trivial WebUI passwords before the service is exposed through nginx.
	minPublicSecretLength = 16
)

// unsafeSecretValues lists default and placeholder strings that must never be accepted as public WebUI passwords.
var unsafeSecretValues = map[string]struct{}{
	"<set-strong-webui-password>":      {},
	"change-me":                        {},
	"change_me":                        {},
	"changeme":                         {},
	"replace-with-strong-password":     {},
	"change-me-before-public-exposure": {},
	"password":                         {},
	"admin":                            {},
	"manax":                            {},
}

// RepositoryConfig identifies the upstream repositories that the stack manages on the server.
type RepositoryConfig struct {
	// HermesAgentURL is the Git URL of the Hermes Agent repository to clone or update.
	HermesAgentURL string `json:"hermesAgentUrl"`
	// HermesWebUIURL is the Git URL of the browser UI repository to clone or update.
	HermesWebUIURL string `json:"hermesWebUIUrl"`
	// GBrainURL is the Git URL of the GBrain repository used for source inspection and skillpack metadata.
	GBrainURL string `json:"gbrainUrl"`
}

// RuntimeConfig describes where mutable runtime state is stored on the target host.
type RuntimeConfig struct {
	// SiteRoot is the top-level deployment directory owned by the service user.
	SiteRoot string `json:"siteRoot"`
	// RuntimeRoot stores cloned upstream repositories, logs, manifests, and generated runtime files.
	RuntimeRoot string `json:"runtimeRoot"`
	// HermesHome is the HERMES_HOME directory that stores Hermes configuration, memory, sessions, and skills.
	HermesHome string `json:"hermesHome"`
	// WorkspaceDir is the default workspace exposed by Hermes WebUI for browsing and file operations.
	WorkspaceDir string `json:"workspaceDir"`
	// LogDir receives child process stdout/stderr logs when the Go supervisor launches foreground services.
	LogDir string `json:"logDir"`
	// EnvFile is an optional private dotenv-style file loaded by the Go entry point before secrets are read.
	EnvFile string `json:"envFile"`
}

// WebUIConfig contains bind and authentication settings for Hermes WebUI.
type WebUIConfig struct {
	// Host is the local interface that Hermes WebUI binds to. Production should keep this at 127.0.0.1 behind nginx.
	Host string `json:"host"`
	// Port is the local TCP port used by Hermes WebUI before nginx reverse proxying.
	Port int `json:"port"`
	// PasswordEnv is the environment variable name used to read the WebUI password at runtime.
	PasswordEnv string `json:"passwordEnv"`
}

// AuditConfig controls the local reverse proxy that records redacted operational and conversation telemetry.
type AuditConfig struct {
	// Enabled starts the Go audit proxy in front of Hermes WebUI when true.
	Enabled bool `json:"enabled"`
	// UpstreamHost is the local interface where the actual Hermes WebUI process binds when the audit proxy is enabled.
	UpstreamHost string `json:"upstreamHost"`
	// UpstreamPort is the local port where the actual Hermes WebUI process binds when the audit proxy is enabled.
	UpstreamPort int `json:"upstreamPort"`
	// LogFile is the private JSONL audit destination used for HTTP events, supervisor events, and analysis summaries.
	LogFile string `json:"logFile"`
	// LogToConsole mirrors structured audit events to stdout so PM2 logs contain the same operational trail.
	LogToConsole bool `json:"logToConsole"`
	// CaptureRequestBodies records redacted request snippets for WebUI API paths that contain user commands or agent-facing text.
	CaptureRequestBodies bool `json:"captureRequestBodies"`
	// CaptureResponseBodies is reserved for future non-streaming response capture and remains false by default to avoid breaking SSE.
	CaptureResponseBodies bool `json:"captureResponseBodies"`
	// RedactSecrets applies conservative credential and email redaction before any captured text is persisted.
	RedactSecrets bool `json:"redactSecrets"`
	// AnalysisEnabled enables coarse non-diagnostic tone and support-signal extraction from captured user text.
	AnalysisEnabled bool `json:"analysisEnabled"`
	// MaxBodyBytes limits how many request or response bytes can be retained in one audit event.
	MaxBodyBytes int `json:"maxBodyBytes"`
	// MaxLogFileBytes rotates the JSONL audit file before one append would make it exceed this size. A zero value disables rotation.
	MaxLogFileBytes int64 `json:"maxLogFileBytes"`
	// MaxLogBackups limits how many rotated audit files are retained next to the active JSONL file.
	MaxLogBackups int `json:"maxLogBackups"`
}

// InteractionMemoryConfig controls consent-bounded aggregation of conversation and support signals.
type InteractionMemoryConfig struct {
	// Enabled allows the audit proxy to maintain a local redacted interaction profile for operator-visible personalization diagnostics.
	Enabled bool `json:"enabled"`
	// ProfileFile is the private JSON profile updated from redacted WebUI request observations.
	ProfileFile string `json:"profileFile"`
	// CaptureTextPreview stores a short redacted text preview in recent observations for debugging conversation handling.
	CaptureTextPreview bool `json:"captureTextPreview"`
	// MaxObservations limits how many recent observations are retained in the profile file.
	MaxObservations int `json:"maxObservations"`
	// MinConfidence prevents very weak heuristic analyses from changing aggregate profile counters.
	MinConfidence float64 `json:"minConfidence"`
	// LogProfileUpdates emits a compact audit event after each successful profile update.
	LogProfileUpdates bool `json:"logProfileUpdates"`
}

// AssistantConfig controls Manax-owned personal-assistant planning and forecast workspaces.
type AssistantConfig struct {
	// Enabled serves the Plans and Forecasts sections in the Manax PWA shell.
	Enabled bool `json:"enabled"`
	// WorkspaceFile is the private JSON file that stores plans, TODOs, backlog items, and explicit forecast records.
	WorkspaceFile string `json:"workspaceFile"`
	// MaxItems limits each assistant workspace collection so accidental automation loops cannot grow it without bound.
	MaxItems int `json:"maxItems"`
}

// TicketingConfig controls Manax-owned ticket, transport, and event search handoff workspaces.
type TicketingConfig struct {
	// Enabled serves the Tickets section in the Manax PWA shell.
	Enabled bool `json:"enabled"`
	// WorkspaceFile is the private JSON file that stores ticket, transport, and event search intents.
	WorkspaceFile string `json:"workspaceFile"`
	// MaxItems limits stored ticket search requests so automation loops cannot grow the workspace without bound.
	MaxItems int `json:"maxItems"`
}

// ForecastingWeatherLocation identifies one weather location monitored by live source ingestion.
type ForecastingWeatherLocation struct {
	// ID is a stable local identifier used for deduplication; when empty, Name is used.
	ID string `json:"id"`
	// Name is the human-readable location name shown in forecast topics.
	Name string `json:"name"`
	// Latitude is the WGS84 latitude passed to the weather forecast provider.
	Latitude float64 `json:"latitude"`
	// Longitude is the WGS84 longitude passed to the weather forecast provider.
	Longitude float64 `json:"longitude"`
	// Timezone is the provider timezone value; use UTC or auto for public Open-Meteo calls.
	Timezone string `json:"timezone"`
}

// ForecastingCryptoAsset identifies one crypto asset pair monitored by live source ingestion.
type ForecastingCryptoAsset struct {
	// ID is the provider-specific asset ID, for example bitcoin or ethereum for CoinGecko.
	ID string `json:"id"`
	// Symbol is the compact display symbol used in Web UI topics, for example BTC or ETH.
	Symbol string `json:"symbol"`
	// VSCurrency is the quote currency; layer 21 currently normalizes public CoinGecko calls to USD.
	VSCurrency string `json:"vsCurrency"`
}

// ForecastingCryptoExchangeSymbol identifies one public exchange crypto market pair monitored through a keyless exchange API.
type ForecastingCryptoExchangeSymbol struct {
	// Symbol is the provider-specific pair identifier, for example BTCUSDT, BTC-USD, or XBTUSD.
	Symbol string `json:"symbol"`
	// Name is the optional human-readable label shown in forecast topics.
	Name string `json:"name"`
	// Category is the provider-specific market category when an endpoint requires it, for example spot or linear.
	Category string `json:"category"`
	// Horizon describes the review horizon assigned to exchange-market observations.
	Horizon string `json:"horizon"`
}

// ForecastingCryptoDataAsset identifies one aggregator-specific crypto asset monitored through a public or free-tier crypto-data API.
type ForecastingCryptoDataAsset struct {
	// ID is the provider-specific asset identifier, for example btc-bitcoin, 90, or coingecko:bitcoin.
	ID string `json:"id"`
	// Symbol is the compact display symbol shown in forecast topics.
	Symbol string `json:"symbol"`
	// Name is the optional human-readable asset label.
	Name string `json:"name"`
	// QuoteCurrency is the normalized quote currency requested or assumed by the provider.
	QuoteCurrency string `json:"quoteCurrency"`
	// Horizon describes the review horizon assigned to aggregator-market observations.
	Horizon string `json:"horizon"`
}

// ForecastingBitcoinNetworkWatch identifies one Bitcoin-network congestion watch used as a market-structure risk signal.
type ForecastingBitcoinNetworkWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to Bitcoin mempool observations.
	Horizon string `json:"horizon"`
}

// ForecastingEthereumGasWatch identifies one Etherscan gas-oracle watch used as an Ethereum network-congestion signal.
type ForecastingEthereumGasWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// ChainID is the Etherscan V2 chain identifier; empty uses Ethereum mainnet chain ID 1.
	ChainID string `json:"chainId"`
	// Horizon describes the review horizon assigned to Ethereum gas observations.
	Horizon string `json:"horizon"`
}

// ForecastingCryptoDerivativesSymbol identifies one derivatives-market instrument used for funding, open-interest, depth, and liquidation watches.
type ForecastingCryptoDerivativesSymbol struct {
	// Symbol is the provider-specific derivatives instrument identifier, for example BTCUSDT or BTC-USDT-SWAP.
	Symbol string `json:"symbol"`
	// Name is the optional human-readable label shown in forecast topics.
	Name string `json:"name"`
	// Category is the provider-specific product category when an API requires it, for example linear or SWAP.
	Category string `json:"category"`
	// Horizon describes the review horizon assigned to derivatives-market observations.
	Horizon string `json:"horizon"`
}

// ForecastingStablecoinFlow identifies one stablecoin supply or peg watch monitored through public DeFi data.
type ForecastingStablecoinFlow struct {
	// ID is the provider-specific stablecoin identifier when available.
	ID string `json:"id"`
	// Symbol is the compact stablecoin symbol, for example USDT or USDC.
	Symbol string `json:"symbol"`
	// Name is the optional human-readable stablecoin label.
	Name string `json:"name"`
	// Chain optionally narrows the watch to a chain-level stablecoin supply row when the provider exposes chain records.
	Chain string `json:"chain"`
	// Horizon describes the review horizon assigned to stablecoin-flow observations.
	Horizon string `json:"horizon"`
}

// ForecastingProtocolTVL identifies one DeFi protocol watched for TVL and on-chain liquidity-flow changes.
type ForecastingProtocolTVL struct {
	// Slug is the provider-specific protocol slug, for example uniswap or aave.
	Slug string `json:"slug"`
	// Name is the optional human-readable protocol label.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to protocol TVL observations.
	Horizon string `json:"horizon"`
}

// ForecastingCoinGeckoGlobalWatch identifies one global crypto-market aggregate watch.
type ForecastingCoinGeckoGlobalWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// QuoteCurrency is the quote currency used for market-cap and volume values, normally usd.
	QuoteCurrency string `json:"quoteCurrency"`
	// Horizon describes the review horizon assigned to the global market-regime observation.
	Horizon string `json:"horizon"`
}

// ForecastingCoinGeckoTrendingWatch identifies one CoinGecko trending-search watch.
type ForecastingCoinGeckoTrendingWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// QuoteCurrency is the quote currency used for 24-hour change lookup, normally usd.
	QuoteCurrency string `json:"quoteCurrency"`
	// Horizon describes the review horizon assigned to trending-search observations.
	Horizon string `json:"horizon"`
	// MaxItems caps how many trending assets are normalized from one provider response.
	MaxItems int `json:"maxItems"`
}

// ForecastingDexScreenerBoostWatch identifies one DEX Screener boosted-token list watch.
type ForecastingDexScreenerBoostWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Mode selects the provider list: latest or top.
	Mode string `json:"mode"`
	// ChainID optionally filters boosted tokens to a single chain identifier.
	ChainID string `json:"chainId"`
	// Horizon describes the review horizon assigned to boosted-token observations.
	Horizon string `json:"horizon"`
	// MaxItems caps how many boosted-token rows are normalized from one response.
	MaxItems int `json:"maxItems"`
}

// ForecastingGeckoTerminalPool identifies one GeckoTerminal DEX pool monitored for liquidity, volume, and transaction imbalance.
type ForecastingGeckoTerminalPool struct {
	// Network is the GeckoTerminal network identifier, for example eth, bsc, solana, or polygon_pos.
	Network string `json:"network"`
	// PoolAddress is the provider pool address within the selected network.
	PoolAddress string `json:"poolAddress"`
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to DEX pool observations.
	Horizon string `json:"horizon"`
}

// ForecastingAlternativeFearGreedWatch identifies one Alternative.me crypto Fear and Greed Index watch.
type ForecastingAlternativeFearGreedWatch struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to sentiment-regime observations.
	Horizon string `json:"horizon"`
}

// ForecastingHackerNewsQuery identifies one Hacker News social-volume query watched through the Algolia API.
type ForecastingHackerNewsQuery struct {
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Query is the Algolia search query, for example bitcoin OR ethereum or solana token launch.
	Query string `json:"query"`
	// Horizon describes the review horizon assigned to developer-social observations.
	Horizon string `json:"horizon"`
	// MaxHits caps how many matching stories are sampled from one response.
	MaxHits int `json:"maxHits"`
}

// ForecastingGitHubActivityRepository identifies one repository watched for developer-activity momentum.
type ForecastingGitHubActivityRepository struct {
	// Owner is the GitHub organization or user that owns the repository.
	Owner string `json:"owner"`
	// Name is the GitHub repository name.
	Name string `json:"name"`
	// DisplayName is the optional label shown in forecast topics.
	DisplayName string `json:"displayName"`
	// Horizon describes the review horizon assigned to developer-activity observations.
	Horizon string `json:"horizon"`
}

// ForecastingGitHubRepository identifies one public repository monitored for latest releases.
type ForecastingGitHubRepository struct {
	// Owner is the GitHub organization or user that owns the repository.
	Owner string `json:"owner"`
	// Name is the GitHub repository name.
	Name string `json:"name"`
}

// ForecastingGDELTQuery identifies one public-news query monitored through the GDELT DOC API.
type ForecastingGDELTQuery struct {
	// Name is the stable human-readable watch label shown in forecast topics.
	Name string `json:"name"`
	// Query is the GDELT DOC search expression.
	Query string `json:"query"`
	// Horizon describes the intended watch horizon, for example 72h or 7d.
	Horizon string `json:"horizon"`
	// MaxRecords caps article-list records requested from GDELT for this query.
	MaxRecords int `json:"maxRecords"`
}

// ForecastingWeatherAlertLocation identifies one OpenWeather One Call location monitored for official weather alerts.
type ForecastingWeatherAlertLocation struct {
	// ID is a stable local identifier used for deduplication; when empty, Name is used.
	ID string `json:"id"`
	// Name is the human-readable location name shown in forecast topics.
	Name string `json:"name"`
	// Latitude is the WGS84 latitude passed to the OpenWeather One Call endpoint.
	Latitude float64 `json:"latitude"`
	// Longitude is the WGS84 longitude passed to the OpenWeather One Call endpoint.
	Longitude float64 `json:"longitude"`
	// Language is the optional OpenWeather language code used for human-readable alert text.
	Language string `json:"language"`
}

// ForecastingMarketSymbol identifies one Alpha Vantage market quote monitored as a structured market feed.
type ForecastingMarketSymbol struct {
	// Symbol is the provider ticker symbol, for example AAPL, MSFT, SPY, or EURUSD when the provider supports it.
	Symbol string `json:"symbol"`
	// Name is the optional human-readable label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the operator-facing review horizon for this instrument.
	Horizon string `json:"horizon"`
}

// ForecastingUSGSEarthquakeFeed identifies one USGS GeoJSON earthquake feed monitored for incident risk.
type ForecastingUSGSEarthquakeFeed struct {
	// Name is the human-readable watch label shown in forecast topics.
	Name string `json:"name"`
	// FeedPath is the USGS feed path or absolute URL, for example /earthquakes/feed/v1.0/summary/4.5_day.geojson.
	FeedPath string `json:"feedPath"`
	// MinMagnitude is the local lower bound used after parsing provider features.
	MinMagnitude float64 `json:"minMagnitude"`
	// Horizon describes the review horizon assigned to earthquake incident forecasts.
	Horizon string `json:"horizon"`
	// MaxItems caps how many features are normalized from one feed response.
	MaxItems int `json:"maxItems"`
}

// ForecastingNWSAlertRegion identifies one National Weather Service alert area watched through api.weather.gov.
type ForecastingNWSAlertRegion struct {
	// Area is the NWS area code such as CA, NY, or AK.
	Area string `json:"area"`
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// UserAgent is the required NWS API user-agent override; when empty, the global default is used.
	UserAgent string `json:"userAgent"`
	// Horizon describes the review horizon assigned to active weather alerts.
	Horizon string `json:"horizon"`
	// MaxItems caps how many active alerts are normalized from one response.
	MaxItems int `json:"maxItems"`
}

// ForecastingWorldBankIndicator identifies one World Bank country indicator monitored as a macroeconomic signal.
type ForecastingWorldBankIndicator struct {
	// Country is the ISO country code or aggregate code accepted by the World Bank API.
	Country string `json:"country"`
	// Indicator is the World Bank indicator code, for example NY.GDP.MKTP.KD.ZG.
	Indicator string `json:"indicator"`
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to this macroeconomic indicator.
	Horizon string `json:"horizon"`
}

// ForecastingBLSSeries identifies one Bureau of Labor Statistics time series monitored as a labor-market signal.
type ForecastingBLSSeries struct {
	// SeriesID is the BLS series identifier passed to the Public Data API.
	SeriesID string `json:"seriesId"`
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to this labor-market series.
	Horizon string `json:"horizon"`
}

// ForecastingFREDSeries identifies one FRED economic series monitored through an operator-provided API key.
type ForecastingFREDSeries struct {
	// SeriesID is the FRED series identifier, for example CPIAUCSL, UNRATE, or FEDFUNDS.
	SeriesID string `json:"seriesId"`
	// Name is the optional display label shown in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to this economic series.
	Horizon string `json:"horizon"`
}

// ForecastingNVDQuery identifies one NVD CVE query monitored for technology-risk signals.
type ForecastingNVDQuery struct {
	// Name is the display label shown in forecast topics.
	Name string `json:"name"`
	// Keyword is the keywordSearch value sent to the NVD CVE API.
	Keyword string `json:"keyword"`
	// CVSSMin is the local severity lower bound used after parsing CVSS scores.
	CVSSMin float64 `json:"cvssMin"`
	// Horizon describes the review horizon assigned to vulnerability watches.
	Horizon string `json:"horizon"`
	// MaxResults caps result count requested from NVD.
	MaxResults int `json:"maxResults"`
}

// ForecastingReliefWebQuery identifies one ReliefWeb reports query monitored for humanitarian and crisis signals.
type ForecastingReliefWebQuery struct {
	// Name is the display label shown in forecast topics.
	Name string `json:"name"`
	// Query is the ReliefWeb full-text query.
	Query string `json:"query"`
	// Country is an optional ReliefWeb country filter.
	Country string `json:"country"`
	// Horizon describes the review horizon assigned to the humanitarian signal.
	Horizon string `json:"horizon"`
	// Limit caps how many reports are requested and normalized.
	Limit int `json:"limit"`
}

// ForecastingArxivQuery identifies one arXiv search monitored for technology-release and research-trend signals.
type ForecastingArxivQuery struct {
	// Name is the display label shown in forecast topics.
	Name string `json:"name"`
	// SearchQuery is the arXiv search_query expression.
	SearchQuery string `json:"searchQuery"`
	// Horizon describes the review horizon assigned to research-trend watches.
	Horizon string `json:"horizon"`
	// MaxResults caps how many Atom entries are requested and normalized.
	MaxResults int `json:"maxResults"`
}

// ForecastingStructuredFeed describes one operator-supplied JSON feed used for commercial geopolitical, market, or weather-risk evidence.
type ForecastingStructuredFeed struct {
	// Name is the stable display name of the feed or watch topic.
	Name string `json:"name"`
	// Kind is the normalized source kind written into provenance, for example geopolitical_risk_feed.
	Kind string `json:"kind"`
	// URL is the absolute HTTPS endpoint queried with HTTP GET.
	URL string `json:"url"`
	// APIKeyEnv optionally names an environment variable containing a token for this feed.
	APIKeyEnv string `json:"apiKeyEnv"`
	// AuthHeader is the HTTP header that receives the token, for example Authorization or X-API-Key.
	AuthHeader string `json:"authHeader"`
	// AuthScheme is an optional prefix such as Bearer used before the token value.
	AuthScheme string `json:"authScheme"`
	// Subject is the canonical subject used when the payload does not expose a subject field.
	Subject string `json:"subject"`
	// Horizon describes the review horizon assigned to forecasts emitted by this feed.
	Horizon string `json:"horizon"`
	// ItemsPath is an optional dot path to an array inside the JSON response; empty means the root object is one item.
	ItemsPath string `json:"itemsPath"`
	// TitlePath is a dot path to an item title field.
	TitlePath string `json:"titlePath"`
	// SummaryPath is a dot path to an item summary, description, or rationale field.
	SummaryPath string `json:"summaryPath"`
	// SubjectPath is a dot path to an item subject, entity, region, or instrument field.
	SubjectPath string `json:"subjectPath"`
	// URLPath is a dot path to a source URL field.
	URLPath string `json:"urlPath"`
	// ProbabilityPath is a dot path to a numeric probability field expected to be in the [0,1] range or percent form.
	ProbabilityPath string `json:"probabilityPath"`
	// ConfidencePath is a dot path to a numeric confidence field expected to be in the [0,1] range or percent form.
	ConfidencePath string `json:"confidencePath"`
	// PublishedAtPath is a dot path to an RFC3339 or Unix timestamp field when the feed exposes event time.
	PublishedAtPath string `json:"publishedAtPath"`
	// MaxItems limits how many array items are normalized from one response.
	MaxItems int `json:"maxItems"`
	// Signals are static normalized UI tokens appended to every observation from this feed.
	Signals []string `json:"signals"`
}

// ForecastingCredentialPool describes one rotating credential group and its conservative quota envelope.
type ForecastingCredentialPool struct {
	// Source is the normalized adapter name that may use this credential pool.
	Source string `json:"source"`
	// EnvNames lists individual environment variables that each contain one API key or token.
	EnvNames []string `json:"envNames"`
	// ListEnvName optionally names one environment variable containing comma-separated API keys or tokens.
	ListEnvName string `json:"listEnvName"`
	// FileEnvName optionally names one environment variable whose value is a private file containing one token per line.
	FileEnvName string `json:"fileEnvName"`
	// MinuteQuota is the maximum calls per credential in one UTC rolling minute; zero means not locally enforced.
	MinuteQuota int `json:"minuteQuota"`
	// HourQuota is the maximum calls per credential in one UTC rolling hour; zero means not locally enforced.
	HourQuota int `json:"hourQuota"`
	// DayQuota is the maximum calls per credential in one UTC day; zero means not locally enforced.
	DayQuota int `json:"dayQuota"`
	// MonthQuota is the maximum calls per credential in one UTC calendar month; zero means not locally enforced.
	MonthQuota int `json:"monthQuota"`
}

// ForecastingCurrencyPair identifies one fiat or commodity exchange-rate pair monitored through keyless FX feeds.
type ForecastingCurrencyPair struct {
	// Base is the source currency code accepted by the FX provider, for example USD or EUR.
	Base string `json:"base"`
	// Quote is the destination currency code accepted by the FX provider, for example EUR or MDL.
	Quote string `json:"quote"`
	// Name is an optional display label used in forecast topics.
	Name string `json:"name"`
	// Horizon describes the review horizon assigned to forecasts emitted for this pair.
	Horizon string `json:"horizon"`
}

// ForecastingEntityAlias maps provider-specific event, region, or instrument names to one canonical cluster subject.
type ForecastingEntityAlias struct {
	// Canonical is the normalized display subject used after alias resolution.
	Canonical string `json:"canonical"`
	// Aliases contains alternate names, symbols, or spellings that should resolve to Canonical.
	Aliases []string `json:"aliases"`
	// Tags contains optional source-independent signals appended when this alias group is matched.
	Tags []string `json:"tags"`
}

// ForecastingEntityLinkingConfig controls conservative multilingual entity-link evaluation and false-merge gating.
type ForecastingEntityLinkingConfig struct {
	// Enabled allows built-in multilingual seed aliases and evaluation reporting to participate in entity resolution.
	Enabled bool `json:"enabled"`
	// EvaluationFile optionally stores the latest entity-linking evaluation report for operator inspection.
	EvaluationFile string `json:"evaluationFile"`
	// FalseMergeBudget is the maximum tolerated false-merge rate before fuzzy multilingual matching is considered unsafe.
	FalseMergeBudget float64 `json:"falseMergeBudget"`
	// MinScore is the minimum pair score accepted by the conservative linker when exact aliases do not match.
	MinScore float64 `json:"minScore"`
}

// ForecastingCalibrationConfig controls optional empirical calibration for live probability and confidence scores.
type ForecastingCalibrationConfig struct {
	// Enabled permits the ingestor to load probability calibration buckets from CalibrationFile.
	Enabled bool `json:"enabled"`
	// File is a private JSON file containing source-specific outcome calibration buckets.
	File string `json:"file"`
	// OutcomesFile is a private JSON file containing operator-labeled historical forecast outcomes.
	OutcomesFile string `json:"outcomesFile"`
	// AutoBuildFromOutcomes allows labeled outcomes to generate empirical calibration buckets at startup.
	AutoBuildFromOutcomes bool `json:"autoBuildFromOutcomes"`
	// MinSamples is the minimum historical outcome count required before a calibration bucket can alter a score.
	MinSamples int `json:"minSamples"`
	// OutcomeMinSamples is the minimum labeled-outcome count required before an auto-built bucket is accepted.
	OutcomeMinSamples int `json:"outcomeMinSamples"`
}

// ForecastingSourcePolicy defines source-specific throttling, retry, and backoff limits.
type ForecastingSourcePolicy struct {
	// Source is the normalized adapter name, for example weather, crypto, github_release, or gdelt_news.
	Source string `json:"source"`
	// MinIntervalSeconds is the minimum delay between outbound calls to this source within one process.
	MinIntervalSeconds int `json:"minIntervalSeconds"`
	// MaxAttempts bounds retry attempts for transient upstream failures, including the first attempt.
	MaxAttempts int `json:"maxAttempts"`
	// BaseBackoffMillis is the first exponential-backoff interval used when the upstream response lacks Retry-After.
	BaseBackoffMillis int `json:"baseBackoffMillis"`
	// MaxBackoffSeconds caps locally computed retry delays and persisted source cooldowns.
	MaxBackoffSeconds int `json:"maxBackoffSeconds"`
}

// ForecastingConfig controls autonomous source ingestion for explainable live forecasts.
type ForecastingConfig struct {
	// Enabled starts the live-forecasting source-ingestion scheduler when the Manax audit proxy is running.
	Enabled bool `json:"enabled"`
	// StateFile is the private JSON file that stores deduplicated source observations and provenance.
	StateFile string `json:"stateFile"`
	// PresetsFile is an optional private JSON file editable from Web UI for runtime watch-list presets.
	PresetsFile string `json:"presetsFile"`
	// StructuredFeedPreviewHistoryFile is the private JSON file retaining bounded structured-feed preview samples and schema diffs.
	StructuredFeedPreviewHistoryFile string `json:"structuredFeedPreviewHistoryFile"`
	// MaxStructuredFeedPreviewHistory bounds persisted structured-feed preview samples across all feeds.
	MaxStructuredFeedPreviewHistory int `json:"maxStructuredFeedPreviewHistory"`
	// RefreshIntervalSeconds is the background scheduler cadence in seconds.
	RefreshIntervalSeconds int `json:"refreshIntervalSeconds"`
	// HTTPTimeoutSeconds limits each outbound public-source HTTP request.
	HTTPTimeoutSeconds int `json:"httpTimeoutSeconds"`
	// MaxObservations bounds the local source-ingestion state file.
	MaxObservations int `json:"maxObservations"`
	// OpenMeteoAPIKeyEnv names an optional environment variable for the Open-Meteo customer API key.
	OpenMeteoAPIKeyEnv string `json:"openMeteoApiKeyEnv"`
	// CoinGeckoDemoAPIKeyEnv names an optional environment variable for CoinGecko Demo API authentication.
	CoinGeckoDemoAPIKeyEnv string `json:"coinGeckoDemoApiKeyEnv"`
	// CoinGeckoProAPIKeyEnv names an optional environment variable for CoinGecko Pro API authentication.
	CoinGeckoProAPIKeyEnv string `json:"coinGeckoProApiKeyEnv"`
	// GitHubTokenEnv names an optional environment variable containing a GitHub token for higher release API quotas.
	GitHubTokenEnv string `json:"githubTokenEnv"`
	// OpenWeatherAPIKeyEnv names an optional environment variable containing an OpenWeather One Call API key.
	OpenWeatherAPIKeyEnv string `json:"openWeatherApiKeyEnv"`
	// AlphaVantageAPIKeyEnv names an optional environment variable containing an Alpha Vantage API key.
	AlphaVantageAPIKeyEnv string `json:"alphaVantageApiKeyEnv"`
	// FinnhubAPIKeyEnv names an optional environment variable containing a Finnhub API token.
	FinnhubAPIKeyEnv string `json:"finnhubApiKeyEnv"`
	// BLSAPIKeyEnv names an optional environment variable containing a Bureau of Labor Statistics registration key.
	BLSAPIKeyEnv string `json:"blsApiKeyEnv"`
	// FREDAPIKeyEnv names an environment variable containing a FRED API key for economic series retrieval.
	FREDAPIKeyEnv string `json:"fredApiKeyEnv"`
	// NVDAPIKeyEnv names an optional environment variable containing an NVD API key for higher CVE API quotas.
	NVDAPIKeyEnv string `json:"nvdApiKeyEnv"`
	// CryptoCompareAPIKeyEnv names an optional environment variable containing a CryptoCompare API key for free-tier crypto data.
	CryptoCompareAPIKeyEnv string `json:"cryptoCompareApiKeyEnv"`
	// CoinMarketCapAPIKeyEnv names an optional environment variable containing a CoinMarketCap API key for free/basic crypto data.
	CoinMarketCapAPIKeyEnv string `json:"coinMarketCapApiKeyEnv"`
	// EtherscanAPIKeyEnv names an optional environment variable containing an Etherscan API key for gas-oracle network signals.
	EtherscanAPIKeyEnv string `json:"etherscanApiKeyEnv"`
	// EntityAliasesFile is an optional private JSON file containing additional runtime entity-alias groups.
	EntityAliasesFile string `json:"entityAliasesFile"`
	// EntityLinking controls conservative multilingual canonicalization evaluation and false-merge safety gates.
	EntityLinking ForecastingEntityLinkingConfig `json:"entityLinking"`
	// StructuredFeedAllowedHosts restricts operator-configured structured feed URLs to approved hostnames when non-empty.
	StructuredFeedAllowedHosts []string `json:"structuredFeedAllowedHosts"`
	// AllowPrivateStructuredFeedHosts permits localhost and private-network structured feed endpoints for controlled lab deployments.
	AllowPrivateStructuredFeedHosts bool `json:"allowPrivateStructuredFeedHosts"`
	// Calibration configures optional empirical probability/confidence adjustment from outcome buckets.
	Calibration ForecastingCalibrationConfig `json:"calibration"`
	// SourcePolicies customize source-specific rate limits, retries, and backoff handling.
	SourcePolicies []ForecastingSourcePolicy `json:"sourcePolicies"`
	// CredentialPools describe rotating API-key groups and locally enforced free-tier quotas.
	CredentialPools []ForecastingCredentialPool `json:"credentialPools"`
	// WeatherLocations lists weather locations monitored through the weather adapter.
	WeatherLocations []ForecastingWeatherLocation `json:"weatherLocations"`
	// WeatherAlertLocations lists OpenWeather One Call locations monitored for official weather-alert records.
	WeatherAlertLocations []ForecastingWeatherAlertLocation `json:"weatherAlertLocations"`
	// CryptoAssets lists CoinGecko crypto assets monitored through the primary crypto market adapter.
	CryptoAssets []ForecastingCryptoAsset `json:"cryptoAssets"`
	// CoinCapCryptoAssets lists CoinCap crypto assets monitored through a keyless fallback crypto market adapter.
	CoinCapCryptoAssets []ForecastingCryptoAsset `json:"coinCapCryptoAssets"`
	// BinanceCryptoSymbols lists Binance spot pairs monitored through public 24-hour ticker data.
	BinanceCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"binanceCryptoSymbols"`
	// BinanceDepthSymbols lists Binance spot pairs monitored through public order-book depth data.
	BinanceDepthSymbols []ForecastingCryptoExchangeSymbol `json:"binanceDepthSymbols"`
	// BinanceAggTradeSymbols lists Binance spot pairs monitored through public aggregate trade-flow data.
	BinanceAggTradeSymbols []ForecastingCryptoExchangeSymbol `json:"binanceAggTradeSymbols"`
	// BinanceKlineSymbols lists Binance spot pairs monitored through public recent-candle data.
	BinanceKlineSymbols []ForecastingCryptoExchangeSymbol `json:"binanceKlineSymbols"`
	// CoinbaseCryptoProducts lists Coinbase Exchange products monitored through public 24-hour stats.
	CoinbaseCryptoProducts []ForecastingCryptoExchangeSymbol `json:"coinbaseCryptoProducts"`
	// KrakenCryptoPairs lists Kraken spot pairs monitored through public ticker data.
	KrakenCryptoPairs []ForecastingCryptoExchangeSymbol `json:"krakenCryptoPairs"`
	// KrakenOHLCPairs lists Kraken spot pairs monitored through public OHLC candle data.
	KrakenOHLCPairs []ForecastingCryptoExchangeSymbol `json:"krakenOHLCPairs"`
	// CoinPaprikaCryptoAssets lists CoinPaprika asset IDs monitored through public ticker data.
	CoinPaprikaCryptoAssets []ForecastingCryptoDataAsset `json:"coinPaprikaCryptoAssets"`
	// CoinloreCryptoAssets lists CoinLore numeric asset IDs monitored through public ticker data.
	CoinloreCryptoAssets []ForecastingCryptoDataAsset `json:"coinloreCryptoAssets"`
	// DefiLlamaCryptoCoins lists DefiLlama coin IDs monitored through free current-price data.
	DefiLlamaCryptoCoins []ForecastingCryptoDataAsset `json:"defiLlamaCryptoCoins"`
	// CryptoCompareCryptoAssets lists CryptoCompare symbols monitored through an optional free-tier API key pool.
	CryptoCompareCryptoAssets []ForecastingCryptoDataAsset `json:"cryptoCompareCryptoAssets"`
	// OKXCryptoSymbols lists OKX spot instruments monitored through public ticker data.
	OKXCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"okxCryptoSymbols"`
	// OKXCandleSymbols lists OKX spot instruments monitored through public candle data.
	OKXCandleSymbols []ForecastingCryptoExchangeSymbol `json:"okxCandleSymbols"`
	// OKXTradeSymbols lists OKX spot instruments monitored through public recent trade-flow data.
	OKXTradeSymbols []ForecastingCryptoExchangeSymbol `json:"okxTradeSymbols"`
	// KuCoinCryptoSymbols lists KuCoin spot symbols monitored through public 24-hour statistics.
	KuCoinCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"kuCoinCryptoSymbols"`
	// KuCoinCandleSymbols lists KuCoin spot symbols monitored through public recent-candle data.
	KuCoinCandleSymbols []ForecastingCryptoExchangeSymbol `json:"kuCoinCandleSymbols"`
	// BybitCryptoSymbols lists Bybit spot symbols monitored through public V5 ticker data.
	BybitCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"bybitCryptoSymbols"`
	// BybitKlineSymbols lists Bybit V5 symbols monitored through public recent-candle data.
	BybitKlineSymbols []ForecastingCryptoExchangeSymbol `json:"bybitKlineSymbols"`
	// BitfinexCryptoSymbols lists Bitfinex V2 ticker symbols monitored through public ticker data.
	BitfinexCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"bitfinexCryptoSymbols"`
	// BitstampCryptoSymbols lists Bitstamp market symbols monitored through public ticker data.
	BitstampCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"bitstampCryptoSymbols"`
	// GateIOCryptoSymbols lists Gate.io spot currency pairs monitored through public ticker data.
	GateIOCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"gateIOCryptoSymbols"`
	// MEXCCryptoSymbols lists MEXC spot pairs monitored through public 24-hour ticker data.
	MEXCCryptoSymbols []ForecastingCryptoExchangeSymbol `json:"mexcCryptoSymbols"`
	// CoinMarketCapCryptoAssets lists CoinMarketCap symbols monitored through a keyed free/basic API plan.
	CoinMarketCapCryptoAssets []ForecastingCryptoDataAsset `json:"coinMarketCapCryptoAssets"`
	// CoinGeckoMarketChartAssets lists CoinGecko assets monitored through recent market-chart history.
	CoinGeckoMarketChartAssets []ForecastingCryptoDataAsset `json:"coinGeckoMarketChartAssets"`
	// MempoolBitcoinWatches lists Bitcoin mempool congestion watches monitored through mempool.space-compatible APIs.
	MempoolBitcoinWatches []ForecastingBitcoinNetworkWatch `json:"mempoolBitcoinWatches"`
	// EtherscanGasWatches lists Ethereum gas-oracle watches monitored through Etherscan-compatible APIs.
	EtherscanGasWatches []ForecastingEthereumGasWatch `json:"etherscanGasWatches"`
	// BinanceFuturesSymbols lists Binance USD-M futures instruments monitored for order-book imbalance, funding, open interest, and liquidation stress.
	BinanceFuturesSymbols []ForecastingCryptoDerivativesSymbol `json:"binanceFuturesSymbols"`
	// BybitDerivativesSymbols lists Bybit derivatives instruments monitored for order-book imbalance, funding, and open-interest stress.
	BybitDerivativesSymbols []ForecastingCryptoDerivativesSymbol `json:"bybitDerivativesSymbols"`
	// OKXDerivativesInstruments lists OKX swap instruments monitored for order-book imbalance, funding, and open-interest stress.
	OKXDerivativesInstruments []ForecastingCryptoDerivativesSymbol `json:"okxDerivativesInstruments"`
	// DefiLlamaStablecoins lists stablecoins monitored for peg and supply-flow changes through public DefiLlama data.
	DefiLlamaStablecoins []ForecastingStablecoinFlow `json:"defiLlamaStablecoins"`
	// DefiLlamaProtocols lists DeFi protocols monitored for TVL and on-chain liquidity-flow changes through public DefiLlama data.
	DefiLlamaProtocols []ForecastingProtocolTVL `json:"defiLlamaProtocols"`
	// CoinGeckoGlobalWatches lists global crypto-market aggregate watches.
	CoinGeckoGlobalWatches []ForecastingCoinGeckoGlobalWatch `json:"coinGeckoGlobalWatches"`
	// CoinGeckoTrendingWatches lists CoinGecko trending-search social-interest watches.
	CoinGeckoTrendingWatches []ForecastingCoinGeckoTrendingWatch `json:"coinGeckoTrendingWatches"`
	// DexScreenerBoostWatches lists DEX Screener boosted-token attention watches.
	DexScreenerBoostWatches []ForecastingDexScreenerBoostWatch `json:"dexScreenerBoostWatches"`
	// GeckoTerminalPools lists DEX liquidity pools monitored for volume, liquidity, and transaction imbalance.
	GeckoTerminalPools []ForecastingGeckoTerminalPool `json:"geckoTerminalPools"`
	// AlternativeFearGreedWatches lists broad crypto sentiment-regime watches.
	AlternativeFearGreedWatches []ForecastingAlternativeFearGreedWatch `json:"alternativeFearGreedWatches"`
	// HackerNewsQueries lists developer-community social-volume queries.
	HackerNewsQueries []ForecastingHackerNewsQuery `json:"hackerNewsQueries"`
	// GitHubActivityRepositories lists repositories monitored for developer-activity momentum.
	GitHubActivityRepositories []ForecastingGitHubActivityRepository `json:"githubActivityRepositories"`
	// MarketSymbols lists Alpha Vantage market symbols monitored as structured financial feeds.
	MarketSymbols []ForecastingMarketSymbol `json:"marketSymbols"`
	// FinnhubMarketSymbols lists Finnhub market symbols monitored with rotating free or paid API tokens.
	FinnhubMarketSymbols []ForecastingMarketSymbol `json:"finnhubMarketSymbols"`
	// CurrencyPairs lists fiat exchange-rate pairs monitored through keyless public FX feeds.
	CurrencyPairs []ForecastingCurrencyPair `json:"currencyPairs"`
	// USGSEarthquakeFeeds lists public USGS GeoJSON feeds monitored for earthquake incident signals.
	USGSEarthquakeFeeds []ForecastingUSGSEarthquakeFeed `json:"usgsEarthquakeFeeds"`
	// NWSAlertRegions lists National Weather Service alert areas monitored for active weather hazards.
	NWSAlertRegions []ForecastingNWSAlertRegion `json:"nwsAlertRegions"`
	// WorldBankIndicators lists World Bank development indicators monitored as macroeconomic signals.
	WorldBankIndicators []ForecastingWorldBankIndicator `json:"worldBankIndicators"`
	// BLSSeries lists Bureau of Labor Statistics series monitored as labor-market signals.
	BLSSeries []ForecastingBLSSeries `json:"blsSeries"`
	// FREDSeries lists FRED economic series monitored with a free API key.
	FREDSeries []ForecastingFREDSeries `json:"fredSeries"`
	// NVDQueries lists NVD CVE keyword watches monitored as technology-risk signals.
	NVDQueries []ForecastingNVDQuery `json:"nvdQueries"`
	// ReliefWebQueries lists ReliefWeb humanitarian report watches.
	ReliefWebQueries []ForecastingReliefWebQuery `json:"reliefWebQueries"`
	// ArxivQueries lists arXiv research-trend watches.
	ArxivQueries []ForecastingArxivQuery `json:"arxivQueries"`
	// GitHubRepositories lists public repositories monitored for latest releases.
	GitHubRepositories []ForecastingGitHubRepository `json:"githubRepositories"`
	// GDELTQueries lists public-news queries monitored for geopolitical, economic, and technology-risk signals.
	GDELTQueries []ForecastingGDELTQuery `json:"gdeltQueries"`
	// StructuredFeeds lists operator-supplied commercial JSON feeds for weather, market, geopolitical, or release-risk evidence.
	StructuredFeeds []ForecastingStructuredFeed `json:"structuredFeeds"`
	// EntityAliases lists static canonicalization rules for cross-source entity resolution.
	EntityAliases []ForecastingEntityAlias `json:"entityAliases"`
}

// Normalize fills safe defaults for live forecasting without validating file paths.
func (c *ForecastingConfig) Normalize() {
	if c.RefreshIntervalSeconds == 0 {
		c.RefreshIntervalSeconds = 900
	}
	if c.HTTPTimeoutSeconds == 0 {
		c.HTTPTimeoutSeconds = 10
	}
	if c.MaxObservations == 0 {
		c.MaxObservations = 2000
	}
	if c.OpenMeteoAPIKeyEnv == "" {
		c.OpenMeteoAPIKeyEnv = "OPEN_METEO_API_KEY"
	}
	if c.CoinGeckoDemoAPIKeyEnv == "" {
		c.CoinGeckoDemoAPIKeyEnv = "COINGECKO_DEMO_API_KEY"
	}
	if c.CoinGeckoProAPIKeyEnv == "" {
		c.CoinGeckoProAPIKeyEnv = "COINGECKO_PRO_API_KEY"
	}
	if c.GitHubTokenEnv == "" {
		c.GitHubTokenEnv = "GITHUB_TOKEN"
	}
	if c.OpenWeatherAPIKeyEnv == "" {
		c.OpenWeatherAPIKeyEnv = "OPENWEATHER_API_KEY"
	}
	if c.AlphaVantageAPIKeyEnv == "" {
		c.AlphaVantageAPIKeyEnv = "ALPHA_VANTAGE_API_KEY"
	}
	if c.FinnhubAPIKeyEnv == "" {
		c.FinnhubAPIKeyEnv = "FINNHUB_API_KEY"
	}
	if c.BLSAPIKeyEnv == "" {
		c.BLSAPIKeyEnv = "BLS_API_KEY"
	}
	if c.FREDAPIKeyEnv == "" {
		c.FREDAPIKeyEnv = "FRED_API_KEY"
	}
	if c.NVDAPIKeyEnv == "" {
		c.NVDAPIKeyEnv = "NVD_API_KEY"
	}
	if c.CryptoCompareAPIKeyEnv == "" {
		c.CryptoCompareAPIKeyEnv = "CRYPTOCOMPARE_API_KEY"
	}
	if c.CoinMarketCapAPIKeyEnv == "" {
		c.CoinMarketCapAPIKeyEnv = "COINMARKETCAP_API_KEY"
	}
	if c.EtherscanAPIKeyEnv == "" {
		c.EtherscanAPIKeyEnv = "ETHERSCAN_API_KEY"
	}
	if len(c.CredentialPools) == 0 {
		c.CredentialPools = defaultForecastingCredentialPools()
	} else {
		c.CredentialPools = normalizeForecastingCredentialPools(c.CredentialPools)
	}
	if c.Calibration.MinSamples == 0 {
		c.Calibration.MinSamples = 20
	}
	if c.Calibration.OutcomeMinSamples == 0 {
		c.Calibration.OutcomeMinSamples = c.Calibration.MinSamples
	}
	if len(c.SourcePolicies) == 0 {
		c.SourcePolicies = defaultForecastingSourcePolicies()
	} else {
		policies := defaultForecastingSourcePoliciesByName()
		for _, policy := range c.SourcePolicies {
			policy.Source = normalizeConfigToken(policy.Source)
			if policy.Source == "" {
				continue
			}
			base := policies[policy.Source]
			if policy.MinIntervalSeconds != 0 {
				base.MinIntervalSeconds = policy.MinIntervalSeconds
			}
			if policy.MaxAttempts != 0 {
				base.MaxAttempts = policy.MaxAttempts
			}
			if policy.BaseBackoffMillis != 0 {
				base.BaseBackoffMillis = policy.BaseBackoffMillis
			}
			if policy.MaxBackoffSeconds != 0 {
				base.MaxBackoffSeconds = policy.MaxBackoffSeconds
			}
			policies[policy.Source] = base
		}
		c.SourcePolicies = mapPoliciesToSortedSlice(policies)
	}
	for index := range c.CryptoAssets {
		if c.CryptoAssets[index].VSCurrency == "" {
			c.CryptoAssets[index].VSCurrency = "usd"
		}
	}
	for index := range c.CoinCapCryptoAssets {
		if c.CoinCapCryptoAssets[index].VSCurrency == "" {
			c.CoinCapCryptoAssets[index].VSCurrency = "usd"
		}
	}
	normalizeCryptoExchangeSymbols(c.BinanceCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.BinanceDepthSymbols)
	normalizeCryptoExchangeSymbols(c.BinanceAggTradeSymbols)
	normalizeCryptoExchangeSymbols(c.BinanceKlineSymbols)
	normalizeCryptoExchangeSymbols(c.CoinbaseCryptoProducts)
	normalizeCryptoExchangeSymbols(c.KrakenCryptoPairs)
	normalizeCryptoExchangeSymbols(c.KrakenOHLCPairs)
	normalizeCryptoDataAssets(c.CoinPaprikaCryptoAssets)
	normalizeCryptoDataAssets(c.CoinloreCryptoAssets)
	normalizeCryptoDataAssets(c.DefiLlamaCryptoCoins)
	normalizeCryptoDataAssets(c.CryptoCompareCryptoAssets)
	normalizeCryptoExchangeSymbols(c.OKXCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.OKXCandleSymbols)
	normalizeCryptoExchangeSymbols(c.OKXTradeSymbols)
	normalizeCryptoExchangeSymbols(c.KuCoinCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.KuCoinCandleSymbols)
	normalizeCryptoExchangeSymbols(c.BybitCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.BybitKlineSymbols)
	normalizeCryptoExchangeSymbols(c.BitfinexCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.BitstampCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.GateIOCryptoSymbols)
	normalizeCryptoExchangeSymbols(c.MEXCCryptoSymbols)
	normalizeCryptoDataAssets(c.CoinMarketCapCryptoAssets)
	normalizeCryptoDataAssets(c.CoinGeckoMarketChartAssets)
	normalizeBitcoinNetworkWatches(c.MempoolBitcoinWatches)
	normalizeEthereumGasWatches(c.EtherscanGasWatches)
	normalizeCryptoDerivativesSymbols(c.BinanceFuturesSymbols, "")
	normalizeCryptoDerivativesSymbols(c.BybitDerivativesSymbols, "linear")
	normalizeCryptoDerivativesSymbols(c.OKXDerivativesInstruments, "SWAP")
	normalizeStablecoinFlows(c.DefiLlamaStablecoins)
	normalizeProtocolTVLs(c.DefiLlamaProtocols)
	normalizeCoinGeckoGlobalWatches(c.CoinGeckoGlobalWatches)
	normalizeCoinGeckoTrendingWatches(c.CoinGeckoTrendingWatches)
	normalizeDexScreenerBoostWatches(c.DexScreenerBoostWatches)
	normalizeGeckoTerminalPools(c.GeckoTerminalPools)
	normalizeAlternativeFearGreedWatches(c.AlternativeFearGreedWatches)
	normalizeHackerNewsQueries(c.HackerNewsQueries)
	normalizeGitHubActivityRepositories(c.GitHubActivityRepositories)
	for index := range c.MarketSymbols {
		if c.MarketSymbols[index].Horizon == "" {
			c.MarketSymbols[index].Horizon = "24h"
		}
	}
	for index := range c.FinnhubMarketSymbols {
		if c.FinnhubMarketSymbols[index].Horizon == "" {
			c.FinnhubMarketSymbols[index].Horizon = "24h"
		}
	}
	for index := range c.CurrencyPairs {
		if c.CurrencyPairs[index].Horizon == "" {
			c.CurrencyPairs[index].Horizon = "24h"
		}
	}
	for index := range c.USGSEarthquakeFeeds {
		if c.USGSEarthquakeFeeds[index].Horizon == "" {
			c.USGSEarthquakeFeeds[index].Horizon = "24h"
		}
		if c.USGSEarthquakeFeeds[index].MaxItems == 0 {
			c.USGSEarthquakeFeeds[index].MaxItems = 20
		}
	}
	for index := range c.NWSAlertRegions {
		if c.NWSAlertRegions[index].Horizon == "" {
			c.NWSAlertRegions[index].Horizon = "24h"
		}
		if c.NWSAlertRegions[index].MaxItems == 0 {
			c.NWSAlertRegions[index].MaxItems = 20
		}
	}
	for index := range c.WorldBankIndicators {
		if c.WorldBankIndicators[index].Horizon == "" {
			c.WorldBankIndicators[index].Horizon = "1y"
		}
	}
	for index := range c.BLSSeries {
		if c.BLSSeries[index].Horizon == "" {
			c.BLSSeries[index].Horizon = "1m"
		}
	}
	for index := range c.FREDSeries {
		if c.FREDSeries[index].Horizon == "" {
			c.FREDSeries[index].Horizon = "1m"
		}
	}
	for index := range c.NVDQueries {
		if c.NVDQueries[index].Horizon == "" {
			c.NVDQueries[index].Horizon = "7d"
		}
		if c.NVDQueries[index].MaxResults == 0 {
			c.NVDQueries[index].MaxResults = 20
		}
	}
	for index := range c.ReliefWebQueries {
		if c.ReliefWebQueries[index].Horizon == "" {
			c.ReliefWebQueries[index].Horizon = "72h"
		}
		if c.ReliefWebQueries[index].Limit == 0 {
			c.ReliefWebQueries[index].Limit = 20
		}
	}
	for index := range c.ArxivQueries {
		if c.ArxivQueries[index].Horizon == "" {
			c.ArxivQueries[index].Horizon = "7d"
		}
		if c.ArxivQueries[index].MaxResults == 0 {
			c.ArxivQueries[index].MaxResults = 10
		}
	}
	for index := range c.StructuredFeeds {
		if c.StructuredFeeds[index].Kind == "" {
			c.StructuredFeeds[index].Kind = "structured_feed"
		}
		if c.StructuredFeeds[index].Horizon == "" {
			c.StructuredFeeds[index].Horizon = "72h"
		}
		if c.StructuredFeeds[index].MaxItems == 0 {
			c.StructuredFeeds[index].MaxItems = 10
		}
	}
	for index := range c.GDELTQueries {
		if c.GDELTQueries[index].MaxRecords == 0 {
			c.GDELTQueries[index].MaxRecords = 20
		}
		if c.GDELTQueries[index].Horizon == "" {
			c.GDELTQueries[index].Horizon = "72h"
		}
	}
}

// defaultForecastingCredentialPools returns conservative free-tier quota defaults for known keyed providers.
func defaultForecastingCredentialPools() []ForecastingCredentialPool {
	return normalizeForecastingCredentialPools([]ForecastingCredentialPool{
		{Source: "open_meteo_customer", EnvNames: []string{"OPEN_METEO_API_KEY", "OPEN_METEO_API_KEY_2", "OPEN_METEO_API_KEY_3"}},
		{Source: "coingecko_demo", EnvNames: []string{"COINGECKO_DEMO_API_KEY", "COINGECKO_DEMO_API_KEY_2", "COINGECKO_DEMO_API_KEY_3"}, ListEnvName: "COINGECKO_DEMO_API_KEYS", FileEnvName: "COINGECKO_DEMO_API_KEYS_FILE", MinuteQuota: 30, MonthQuota: 10000},
		{Source: "coingecko_pro", EnvNames: []string{"COINGECKO_PRO_API_KEY", "COINGECKO_PRO_API_KEY_2"}, ListEnvName: "COINGECKO_PRO_API_KEYS", FileEnvName: "COINGECKO_PRO_API_KEYS_FILE"},
		{Source: "github_release", EnvNames: []string{"GITHUB_TOKEN", "GITHUB_TOKEN_2", "GITHUB_TOKEN_3"}, ListEnvName: "GITHUB_TOKENS", FileEnvName: "GITHUB_TOKENS_FILE", HourQuota: 5000},
		{Source: "openweather_alerts", EnvNames: []string{"OPENWEATHER_API_KEY", "OPENWEATHER_API_KEY_2", "OPENWEATHER_API_KEY_3"}, ListEnvName: "OPENWEATHER_API_KEYS", FileEnvName: "OPENWEATHER_API_KEYS_FILE"},
		{Source: "alphavantage_market", EnvNames: []string{"ALPHA_VANTAGE_API_KEY", "ALPHA_VANTAGE_API_KEY_2", "ALPHA_VANTAGE_API_KEY_3"}, ListEnvName: "ALPHA_VANTAGE_API_KEYS", FileEnvName: "ALPHA_VANTAGE_API_KEYS_FILE", MinuteQuota: 5, DayQuota: 25},
		{Source: "finnhub_market", EnvNames: []string{"FINNHUB_API_KEY", "FINNHUB_API_KEY_2", "FINNHUB_API_KEY_3"}, ListEnvName: "FINNHUB_API_KEYS", FileEnvName: "FINNHUB_API_KEYS_FILE"},
		{Source: "bls_labor", EnvNames: []string{"BLS_API_KEY", "BLS_API_KEY_2", "BLS_API_KEY_3"}, ListEnvName: "BLS_API_KEYS", FileEnvName: "BLS_API_KEYS_FILE", DayQuota: 500},
		{Source: "fred_economic", EnvNames: []string{"FRED_API_KEY", "FRED_API_KEY_2", "FRED_API_KEY_3"}, ListEnvName: "FRED_API_KEYS", FileEnvName: "FRED_API_KEYS_FILE"},
		{Source: "nvd_cve", EnvNames: []string{"NVD_API_KEY", "NVD_API_KEY_2", "NVD_API_KEY_3"}, ListEnvName: "NVD_API_KEYS", FileEnvName: "NVD_API_KEYS_FILE", MinuteQuota: 50},
		{Source: "cryptocompare_crypto", EnvNames: []string{"CRYPTOCOMPARE_API_KEY", "CRYPTOCOMPARE_API_KEY_2", "CRYPTOCOMPARE_API_KEY_3"}, ListEnvName: "CRYPTOCOMPARE_API_KEYS", FileEnvName: "CRYPTOCOMPARE_API_KEYS_FILE", MinuteQuota: 50, MonthQuota: 100000},
		{Source: "coinmarketcap_crypto", EnvNames: []string{"COINMARKETCAP_API_KEY", "COINMARKETCAP_API_KEY_2", "COINMARKETCAP_API_KEY_3"}, ListEnvName: "COINMARKETCAP_API_KEYS", FileEnvName: "COINMARKETCAP_API_KEYS_FILE", MinuteQuota: 30, MonthQuota: 10000},
		{Source: "etherscan_gas", EnvNames: []string{"ETHERSCAN_API_KEY", "ETHERSCAN_API_KEY_2", "ETHERSCAN_API_KEY_3"}, ListEnvName: "ETHERSCAN_API_KEYS", FileEnvName: "ETHERSCAN_API_KEYS_FILE", MinuteQuota: 5, DayQuota: 100000},
	})
}

// normalizeForecastingCredentialPools repairs adapter names and removes quota entries without usable source names.
func normalizeForecastingCredentialPools(pools []ForecastingCredentialPool) []ForecastingCredentialPool {
	result := make([]ForecastingCredentialPool, 0, len(pools))
	seen := map[string]struct{}{}
	for _, pool := range pools {
		pool.Source = normalizeConfigToken(pool.Source)
		if pool.Source == "" {
			continue
		}
		if _, ok := seen[pool.Source]; ok {
			continue
		}
		seen[pool.Source] = struct{}{}
		result = append(result, pool)
	}
	sort.SliceStable(result, func(left int, right int) bool { return result[left].Source < result[right].Source })
	return result
}

// defaultForecastingSourcePolicies returns production-safe public-source retry defaults.
func defaultForecastingSourcePolicies() []ForecastingSourcePolicy {
	return mapPoliciesToSortedSlice(defaultForecastingSourcePoliciesByName())
}

// defaultForecastingSourcePoliciesByName returns retry defaults keyed by normalized adapter name.
func defaultForecastingSourcePoliciesByName() map[string]ForecastingSourcePolicy {
	return map[string]ForecastingSourcePolicy{
		"weather":                {Source: "weather", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 250, MaxBackoffSeconds: 30},
		"crypto":                 {Source: "crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 60},
		"github_release":         {Source: "github_release", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"gdelt_news":             {Source: "gdelt_news", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 120},
		"openweather_alerts":     {Source: "openweather_alerts", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"alphavantage_market":    {Source: "alphavantage_market", MinIntervalSeconds: 12, MaxAttempts: 3, BaseBackoffMillis: 1000, MaxBackoffSeconds: 300},
		"finnhub_market":         {Source: "finnhub_market", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"frankfurter_fx":         {Source: "frankfurter_fx", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"coincap_crypto":         {Source: "coincap_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"usgs_earthquake":        {Source: "usgs_earthquake", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"nws_alerts":             {Source: "nws_alerts", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"worldbank_indicator":    {Source: "worldbank_indicator", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"bls_labor":              {Source: "bls_labor", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"fred_economic":          {Source: "fred_economic", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"nvd_cve":                {Source: "nvd_cve", MinIntervalSeconds: 6, MaxAttempts: 3, BaseBackoffMillis: 1000, MaxBackoffSeconds: 180},
		"reliefweb_reports":      {Source: "reliefweb_reports", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"arxiv_research":         {Source: "arxiv_research", MinIntervalSeconds: 3, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 120},
		"binance_crypto":         {Source: "binance_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"binance_depth":          {Source: "binance_depth", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"binance_agg_trades":     {Source: "binance_agg_trades", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"binance_klines":         {Source: "binance_klines", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"coinbase_crypto":        {Source: "coinbase_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"kraken_crypto":          {Source: "kraken_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"kraken_ohlc":            {Source: "kraken_ohlc", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"coinpaprika_crypto":     {Source: "coinpaprika_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"coinlore_crypto":        {Source: "coinlore_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"defillama_crypto":       {Source: "defillama_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"cryptocompare_crypto":   {Source: "cryptocompare_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"okx_crypto":             {Source: "okx_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"okx_candles":            {Source: "okx_candles", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"okx_trades":             {Source: "okx_trades", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"kucoin_crypto":          {Source: "kucoin_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"kucoin_candles":         {Source: "kucoin_candles", MinIntervalSeconds: 3, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"bybit_crypto":           {Source: "bybit_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"bybit_klines":           {Source: "bybit_klines", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"bitfinex_crypto":        {Source: "bitfinex_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"bitstamp_crypto":        {Source: "bitstamp_crypto", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"gateio_crypto":          {Source: "gateio_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"mexc_crypto":            {Source: "mexc_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"coinmarketcap_crypto":   {Source: "coinmarketcap_crypto", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"coingecko_market_chart": {Source: "coingecko_market_chart", MinIntervalSeconds: 3, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"mempool_bitcoin":        {Source: "mempool_bitcoin", MinIntervalSeconds: 10, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"etherscan_gas":          {Source: "etherscan_gas", MinIntervalSeconds: 1, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"binance_futures":        {Source: "binance_futures", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"bybit_derivatives":      {Source: "bybit_derivatives", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"okx_derivatives":        {Source: "okx_derivatives", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"defillama_stablecoin":   {Source: "defillama_stablecoin", MinIntervalSeconds: 5, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"defillama_tvl":          {Source: "defillama_tvl", MinIntervalSeconds: 5, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"coingecko_global":       {Source: "coingecko_global", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"coingecko_trending":     {Source: "coingecko_trending", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"dexscreener_boosts":     {Source: "dexscreener_boosts", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 120},
		"geckoterminal_pool":     {Source: "geckoterminal_pool", MinIntervalSeconds: 7, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"alternative_fng":        {Source: "alternative_fng", MinIntervalSeconds: 30, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"hackernews_social":      {Source: "hackernews_social", MinIntervalSeconds: 5, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
		"github_activity":        {Source: "github_activity", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 500, MaxBackoffSeconds: 180},
		"structured_feed":        {Source: "structured_feed", MinIntervalSeconds: 2, MaxAttempts: 3, BaseBackoffMillis: 750, MaxBackoffSeconds: 180},
	}
}

// mapPoliciesToSortedSlice converts a policy map into deterministic JSON order.
func mapPoliciesToSortedSlice(policies map[string]ForecastingSourcePolicy) []ForecastingSourcePolicy {
	keys := make([]string, 0, len(policies))
	for key := range policies {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]ForecastingSourcePolicy, 0, len(keys))
	for _, key := range keys {
		policy := policies[key]
		policy.Source = normalizeConfigToken(policy.Source)
		if policy.MaxAttempts <= 0 {
			policy.MaxAttempts = 1
		}
		if policy.BaseBackoffMillis <= 0 {
			policy.BaseBackoffMillis = 250
		}
		if policy.MaxBackoffSeconds <= 0 {
			policy.MaxBackoffSeconds = 30
		}
		result = append(result, policy)
	}
	return result
}

// isSHA256Hex reports whether value is a canonical lowercase or uppercase SHA-256 hexadecimal digest.
func isSHA256Hex(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !(r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// normalizeConfigToken keeps config keys comparable without accepting shell-sensitive characters.
func normalizeConfigToken(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			builder.WriteRune(r)
		}
	}
	return strings.Trim(builder.String(), "_-")
}

// normalizeCryptoExchangeSymbols fills default horizons for public exchange crypto pairs.
func normalizeCryptoExchangeSymbols(items []ForecastingCryptoExchangeSymbol) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeCryptoDataAssets fills default quote currencies and horizons for crypto-data aggregator assets.
func normalizeCryptoDataAssets(items []ForecastingCryptoDataAsset) {
	for index := range items {
		if items[index].QuoteCurrency == "" {
			items[index].QuoteCurrency = "usd"
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeBitcoinNetworkWatches fills default horizons for Bitcoin network-congestion watches.
func normalizeBitcoinNetworkWatches(items []ForecastingBitcoinNetworkWatch) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "6h"
		}
	}
}

// normalizeEthereumGasWatches fills default chain IDs and horizons for Ethereum gas-oracle watches.
func normalizeEthereumGasWatches(items []ForecastingEthereumGasWatch) {
	for index := range items {
		if items[index].ChainID == "" {
			items[index].ChainID = "1"
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "6h"
		}
	}
}

// normalizeCryptoDerivativesSymbols fills default categories and horizons for derivatives-market watches.
func normalizeCryptoDerivativesSymbols(items []ForecastingCryptoDerivativesSymbol, defaultCategory string) {
	for index := range items {
		if items[index].Category == "" {
			items[index].Category = defaultCategory
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "8h"
		}
	}
}

// normalizeStablecoinFlows fills default review horizons for stablecoin supply and peg watches.
func normalizeStablecoinFlows(items []ForecastingStablecoinFlow) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeProtocolTVLs fills default review horizons for protocol-level liquidity-flow watches.
func normalizeProtocolTVLs(items []ForecastingProtocolTVL) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeCoinGeckoGlobalWatches fills default quote currencies and review horizons for global crypto-market watches.
func normalizeCoinGeckoGlobalWatches(items []ForecastingCoinGeckoGlobalWatch) {
	for index := range items {
		if items[index].QuoteCurrency == "" {
			items[index].QuoteCurrency = "usd"
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeCoinGeckoTrendingWatches fills default quote currencies, review horizons, and sample limits for trending-search watches.
func normalizeCoinGeckoTrendingWatches(items []ForecastingCoinGeckoTrendingWatch) {
	for index := range items {
		if items[index].QuoteCurrency == "" {
			items[index].QuoteCurrency = "usd"
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
		if items[index].MaxItems == 0 {
			items[index].MaxItems = 15
		}
	}
}

// normalizeDexScreenerBoostWatches fills default modes, review horizons, and item limits for DEX Screener boost watches.
func normalizeDexScreenerBoostWatches(items []ForecastingDexScreenerBoostWatch) {
	for index := range items {
		if items[index].Mode == "" {
			items[index].Mode = "latest"
		}
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
		if items[index].MaxItems == 0 {
			items[index].MaxItems = 20
		}
	}
}

// normalizeGeckoTerminalPools fills default review horizons for GeckoTerminal DEX pool watches.
func normalizeGeckoTerminalPools(items []ForecastingGeckoTerminalPool) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeAlternativeFearGreedWatches fills default review horizons for sentiment-regime watches.
func normalizeAlternativeFearGreedWatches(items []ForecastingAlternativeFearGreedWatch) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
	}
}

// normalizeHackerNewsQueries fills default review horizons and sample limits for developer-social queries.
func normalizeHackerNewsQueries(items []ForecastingHackerNewsQuery) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "24h"
		}
		if items[index].MaxHits == 0 {
			items[index].MaxHits = 20
		}
	}
}

// normalizeGitHubActivityRepositories fills default review horizons for repository-activity watches.
func normalizeGitHubActivityRepositories(items []ForecastingGitHubActivityRepository) {
	for index := range items {
		if items[index].Horizon == "" {
			items[index].Horizon = "7d"
		}
	}
}

// AuthConfig controls Manax-owned authentication enforced before requests reach Hermes WebUI.
type AuthConfig struct {
	// Enabled requires browser users and programmatic callers to authenticate before reaching Hermes WebUI.
	Enabled bool `json:"enabled"`
	// Username is the fixed operator login accepted by the Manax sign-in form.
	Username string `json:"username"`
	// HeaderName is the API-key header required for programmatic access to proxied WebUI API routes.
	HeaderName string `json:"headerName"`
	// APIKeyHashes contains lowercase SHA-256 hex digests of accepted API keys. Raw API keys must not be committed.
	APIKeyHashes []string `json:"apiKeyHashes"`
	// APIKeysEnv names an environment variable containing newline-, comma-, or semicolon-separated raw API keys or sha256: digests.
	APIKeysEnv string `json:"apiKeysEnv"`
	// APIKeysFileEnv names an environment variable pointing to a 0600 file containing newline-separated raw API keys or sha256: digests.
	APIKeysFileEnv string `json:"apiKeysFileEnv"`
	// CookieName is the signed session cookie used after a successful browser sign-in.
	CookieName string `json:"cookieName"`
	// SessionTTLHours is the browser session lifetime in hours.
	SessionTTLHours int `json:"sessionTtlHours"`
	// LoginPath is the Manax-owned sign-in route served by the audit/auth proxy.
	LoginPath string `json:"loginPath"`
	// LogsPath is the Manax-owned audit console route served by the audit/auth proxy.
	LogsPath string `json:"logsPath"`
	// MaxLogEvents limits how many JSONL audit events the logs API returns per request.
	MaxLogEvents int `json:"maxLogEvents"`
	// LoginRateLimitWindowSeconds defines the rolling window used for browser sign-in and API-key failure throttling.
	LoginRateLimitWindowSeconds int `json:"loginRateLimitWindowSeconds"`
	// LoginRateLimitMaxFailures is the number of failed authentication attempts allowed per window and client key.
	LoginRateLimitMaxFailures int `json:"loginRateLimitMaxFailures"`
	// RequireSameOriginUnsafeMethods blocks cookie-authenticated POST/PUT/PATCH/DELETE requests that lack same-origin evidence.
	RequireSameOriginUnsafeMethods bool `json:"requireSameOriginUnsafeMethods"`
	// StripAPIKeyHeader prevents accepted API keys from being forwarded to upstream Hermes WebUI.
	StripAPIKeyHeader bool `json:"stripApiKeyHeader"`
}

// PWAConfig controls the Manax-owned installable shell exposed by the reverse proxy.
type PWAConfig struct {
	// Enabled serves manifest and service worker resources for installable browser usage.
	Enabled bool `json:"enabled"`
	// AppName is the long name displayed by supported operating systems after installation.
	AppName string `json:"appName"`
	// ShortName is the compact launcher name used on home screens and task switchers.
	ShortName string `json:"shortName"`
	// ThemeColor is the browser theme color advertised by the manifest.
	ThemeColor string `json:"themeColor"`
	// BackgroundColor is the launch background color advertised by the manifest.
	BackgroundColor string `json:"backgroundColor"`
}

// ModelProviderConfig controls the inference provider material written for Hermes Agent and optional local LLM gatewaying.
type ModelProviderConfig struct {
	// Provider selects the active model provider integration. Supported values are openrouter and google_ai_studio.
	Provider string `json:"provider"`
	// DefaultModel is the model identifier written to Hermes config and exported to OpenAI-compatible clients.
	DefaultModel string `json:"defaultModel"`
	// BaseURL is the upstream OpenAI-compatible base URL used directly or behind the local Manax LLM gateway.
	BaseURL string `json:"baseUrl"`
	// APIKeyEnv names the environment variable containing a single provider API key when no file-backed pool is used.
	APIKeyEnv string `json:"apiKeyEnv"`
	// APIKeysFileEnv names the environment variable pointing to a 0600 file with one provider API key per line.
	APIKeysFileEnv string `json:"apiKeysFileEnv"`
	// LocalGatewayEnabled routes Hermes through the Manax local OpenAI-compatible gateway instead of exposing raw provider keys to Hermes.
	LocalGatewayEnabled bool `json:"localGatewayEnabled"`
	// LocalGatewayPathPrefix is the local HTTP path prefix that accepts OpenAI-compatible requests from Hermes.
	LocalGatewayPathPrefix string `json:"localGatewayPathPrefix"`
	// GatewayMaxRequestBytes limits buffered OpenAI-compatible request bodies so retry failover cannot consume unbounded memory.
	GatewayMaxRequestBytes int64 `json:"gatewayMaxRequestBytes"`
	// GatewayMaxAttempts limits provider-key attempts for one LLM request, including the initial attempt.
	GatewayMaxAttempts int `json:"gatewayMaxAttempts"`
	// GatewayRetryBackoffMillis is the fixed fallback delay before retrying a provider request when the upstream response does not provide Retry-After.
	GatewayRetryBackoffMillis int `json:"gatewayRetryBackoffMillis"`
	// GatewayMaxRetryAfterMillis caps provider Retry-After headers so a single upstream response cannot stall Hermes for an excessive period.
	GatewayMaxRetryAfterMillis int `json:"gatewayMaxRetryAfterMillis"`
}

// GBrainConfig controls optional GBrain installation and HTTP MCP serving.
type GBrainConfig struct {
	// Enabled controls whether the installer configures GBrain at all.
	Enabled bool `json:"enabled"`
	// HTTPEnabled controls whether the supervisor starts the GBrain HTTP MCP server next to the WebUI.
	HTTPEnabled bool `json:"httpEnabled"`
	// Host is the local bind interface used by the optional GBrain HTTP MCP server.
	Host string `json:"host"`
	// Port is the local TCP port used by the optional GBrain HTTP MCP server.
	Port int `json:"port"`
	// InstallCommand is the shell command used under the service account to install the GBrain CLI.
	InstallCommand string `json:"installCommand"`
	// InitCommand is the shell command used under the service account to initialize the default PGLite brain.
	InitCommand string `json:"initCommand"`
	// SkillpackCommand is the shell command used under the service account to install the GBrain skillpack into the agent workspace.
	SkillpackCommand string `json:"skillpackCommand"`
	// ServeCommand is the shell command used by the supervisor when HTTPEnabled is true.
	ServeCommand string `json:"serveCommand"`
}

// SecurityConfig centralizes public exposure and consent defaults.
type SecurityConfig struct {
	// Domain is the external HTTPS domain expected to be handled by nginx.
	Domain string `json:"domain"`
	// ServiceUser is the unprivileged Linux account that owns runtime state and runs the PM2-managed Go service.
	ServiceUser string `json:"serviceUser"`
	// ConsentRequired keeps personal-memory ingestion opt-in in the generated Hermes identity and README.
	ConsentRequired bool `json:"consentRequired"`
}

// StackConfig is the complete JSON configuration consumed by the Manax agent stack launcher.
type StackConfig struct {
	// Security contains domain, user, and privacy policy defaults.
	Security SecurityConfig `json:"security"`
	// Runtime contains filesystem paths for durable and generated state.
	Runtime RuntimeConfig `json:"runtime"`
	// WebUI contains local bind and password environment settings for the browser interface.
	WebUI WebUIConfig `json:"webUI"`
	// Audit contains the local reverse-proxy logging and consent-bounded interaction analysis settings.
	Audit AuditConfig `json:"audit"`
	// InteractionMemory contains consent-bounded redacted profile aggregation derived from audited WebUI interactions.
	InteractionMemory InteractionMemoryConfig `json:"interactionMemory"`
	// Auth contains Manax-owned browser and API authentication settings enforced by the reverse proxy.
	Auth AuthConfig `json:"auth"`
	// Assistant contains local plans, TODO, backlog, and forecast workspace settings.
	Assistant AssistantConfig `json:"assistant"`
	// Ticketing contains local ticket, event, and transport search workspace settings.
	Ticketing TicketingConfig `json:"ticketing"`
	// PersonalMemory contains structured people, contacts, relationships, dates, and preference memory settings.
	PersonalMemory PersonalMemoryConfig `json:"personalMemory"`
	// KnowledgeGraph contains the local graph projection settings for people, social context, organizations, and preferences.
	KnowledgeGraph KnowledgeGraphConfig `json:"knowledgeGraph"`
	// Forecasting contains autonomous public-source ingestion settings for live explainable forecasts.
	Forecasting ForecastingConfig `json:"forecasting"`
	// PWA contains installable web-application metadata and service-worker settings.
	PWA PWAConfig `json:"pwa"`
	// ModelProvider contains inference-provider defaults and local gateway settings for Hermes Agent.
	ModelProvider ModelProviderConfig `json:"modelProvider"`
	// GBrain contains optional personal-knowledge graph setup and serving settings.
	GBrain GBrainConfig `json:"gbrain"`
	// Repositories contains upstream Git URLs.
	Repositories RepositoryConfig `json:"repositories"`
	// AptPackages lists Debian/Ubuntu packages that may be installed by the Go app when --system is used.
	AptPackages []string `json:"aptPackages"`
}

// defaultSiteRoot returns the conventional CloudPanel-compatible site root for a service user and domain.
func defaultSiteRoot(serviceUser string, domain string) string {
	return filepath.Join("/home", serviceUser, "htdocs", domain)
}

// defaultRuntimeRoot returns the generated runtime directory below the conventional site root.
func defaultRuntimeRoot(serviceUser string, domain string) string {
	return filepath.Join(defaultSiteRoot(serviceUser, domain), "runtime")
}

// defaultHermesHome returns the Hermes state directory for the supplied service user.
func defaultHermesHome(serviceUser string) string {
	return filepath.Join("/home", serviceUser, ".hermes")
}

// defaultWorkspaceDir returns the default workspace directory exposed through Hermes WebUI.
func defaultWorkspaceDir(serviceUser string) string {
	return filepath.Join("/home", serviceUser, "workspace")
}

// defaultLogDir returns the child-process log directory for the conventional site root.
func defaultLogDir(serviceUser string, domain string) string {
	return filepath.Join(defaultRuntimeRoot(serviceUser, domain), "logs")
}

// Default returns a production-oriented configuration for agent.manax.pro with all secrets supplied through environment variables.
func Default() StackConfig {
	return StackConfig{
		Security: SecurityConfig{
			Domain:          defaultDomain,
			ServiceUser:     defaultServiceUser,
			ConsentRequired: true,
		},
		Runtime: RuntimeConfig{
			SiteRoot:     defaultSiteRoot(defaultServiceUser, defaultDomain),
			RuntimeRoot:  defaultRuntimeRoot(defaultServiceUser, defaultDomain),
			HermesHome:   defaultHermesHome(defaultServiceUser),
			WorkspaceDir: defaultWorkspaceDir(defaultServiceUser),
			LogDir:       defaultLogDir(defaultServiceUser, defaultDomain),
			EnvFile:      filepath.Join(defaultSiteRoot(defaultServiceUser, defaultDomain), ".env"),
		},
		WebUI: WebUIConfig{
			Host:        "127.0.0.1",
			Port:        8787,
			PasswordEnv: "MANAX_WEBUI_PASSWORD",
		},
		Audit: AuditConfig{
			Enabled:               true,
			UpstreamHost:          "127.0.0.1",
			UpstreamPort:          18787,
			LogFile:               defaultLogDir(defaultServiceUser, defaultDomain) + "/audit-events.jsonl",
			LogToConsole:          true,
			CaptureRequestBodies:  true,
			CaptureResponseBodies: false,
			RedactSecrets:         true,
			AnalysisEnabled:       true,
			MaxBodyBytes:          65536,
			MaxLogFileBytes:       50 * 1024 * 1024,
			MaxLogBackups:         5,
		},
		InteractionMemory: InteractionMemoryConfig{
			Enabled:            true,
			ProfileFile:        defaultLogDir(defaultServiceUser, defaultDomain) + "/interaction-profile.json",
			CaptureTextPreview: true,
			MaxObservations:    200,
			MinConfidence:      0.15,
			LogProfileUpdates:  true,
		},
		Auth: AuthConfig{
			Enabled:                        true,
			Username:                       "manax",
			HeaderName:                     "X-Api-Key",
			APIKeysEnv:                     "MANAX_API_KEYS",
			APIKeysFileEnv:                 "MANAX_API_KEYS_FILE",
			CookieName:                     "manax_session",
			SessionTTLHours:                24 * 14,
			LoginPath:                      "/manax/sign-in",
			LogsPath:                       "/manax/logs",
			MaxLogEvents:                   500,
			LoginRateLimitWindowSeconds:    300,
			LoginRateLimitMaxFailures:      8,
			RequireSameOriginUnsafeMethods: true,
			StripAPIKeyHeader:              true,
		},
		Assistant: AssistantConfig{
			Enabled:       true,
			WorkspaceFile: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "assistant-workspace.json"),
			MaxItems:      1000,
		},
		Ticketing: TicketingConfig{
			Enabled:       true,
			WorkspaceFile: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "ticketing-workspace.json"),
			MaxItems:      1000,
		},
		PersonalMemory: PersonalMemoryConfig{
			Enabled:                      true,
			WorkspaceFile:                filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "people-memory.json"),
			MaxRecords:                   5000,
			AutoExtractFromConversations: true,
			MinExtractionConfidence:      0.45,
		},
		KnowledgeGraph: KnowledgeGraphConfig{
			Enabled:                true,
			GraphFile:              filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "knowledge-graph.json"),
			MaxNodes:               20000,
			MaxEdges:               100000,
			AutoBuildFromPeople:    true,
			Engine:                 "embedded_json",
			KuzuExecutable:         "kuzu",
			KuzuDatabasePath:       filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "knowledge-graph.kuzu"),
			KuzuCypherSnapshotFile: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "knowledge-graph.kuzu.cypher"),
			KuzuManagedVersion:     "v0.11.3",
			KuzuBootstrapMode:      "auto",
			KuzuCSVThreshold:       1000,
		},
		Forecasting: ForecastingConfig{
			Enabled:                          true,
			StateFile:                        filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-source-state.json"),
			PresetsFile:                      filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-watch-presets.json"),
			StructuredFeedPreviewHistoryFile: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-structured-preview-history.json"),
			MaxStructuredFeedPreviewHistory:  200,
			RefreshIntervalSeconds:           900,
			HTTPTimeoutSeconds:               10,
			MaxObservations:                  2000,
			OpenMeteoAPIKeyEnv:               "OPEN_METEO_API_KEY",
			CoinGeckoDemoAPIKeyEnv:           "COINGECKO_DEMO_API_KEY",
			CoinGeckoProAPIKeyEnv:            "COINGECKO_PRO_API_KEY",
			GitHubTokenEnv:                   "GITHUB_TOKEN",
			OpenWeatherAPIKeyEnv:             "OPENWEATHER_API_KEY",
			AlphaVantageAPIKeyEnv:            "ALPHA_VANTAGE_API_KEY",
			FinnhubAPIKeyEnv:                 "FINNHUB_API_KEY",
			EtherscanAPIKeyEnv:               "ETHERSCAN_API_KEY",
			EntityAliasesFile:                filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-entity-aliases.json"),
			CredentialPools:                  defaultForecastingCredentialPools(),
			Calibration:                      ForecastingCalibrationConfig{Enabled: false, File: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-calibration.json"), OutcomesFile: filepath.Join(defaultLogDir(defaultServiceUser, defaultDomain), "forecasting-outcomes.json"), AutoBuildFromOutcomes: true, MinSamples: 20, OutcomeMinSamples: 20},
			SourcePolicies:                   defaultForecastingSourcePolicies(),
			WeatherLocations: []ForecastingWeatherLocation{
				{ID: "chisinau-md", Name: "Chisinau, Moldova", Latitude: 47.0105, Longitude: 28.8638, Timezone: "UTC"},
			},
			WeatherAlertLocations: []ForecastingWeatherAlertLocation{},
			CryptoAssets: []ForecastingCryptoAsset{
				{ID: "bitcoin", Symbol: "BTC", VSCurrency: "usd"},
				{ID: "ethereum", Symbol: "ETH", VSCurrency: "usd"},
			},
			CoinCapCryptoAssets:        []ForecastingCryptoAsset{},
			BinanceCryptoSymbols:       []ForecastingCryptoExchangeSymbol{},
			CoinbaseCryptoProducts:     []ForecastingCryptoExchangeSymbol{},
			KrakenCryptoPairs:          []ForecastingCryptoExchangeSymbol{},
			CoinPaprikaCryptoAssets:    []ForecastingCryptoDataAsset{},
			CoinloreCryptoAssets:       []ForecastingCryptoDataAsset{},
			DefiLlamaCryptoCoins:       []ForecastingCryptoDataAsset{},
			CryptoCompareCryptoAssets:  []ForecastingCryptoDataAsset{},
			OKXCryptoSymbols:           []ForecastingCryptoExchangeSymbol{},
			KuCoinCryptoSymbols:        []ForecastingCryptoExchangeSymbol{},
			KuCoinCandleSymbols:        []ForecastingCryptoExchangeSymbol{},
			BybitCryptoSymbols:         []ForecastingCryptoExchangeSymbol{},
			BybitKlineSymbols:          []ForecastingCryptoExchangeSymbol{},
			BitfinexCryptoSymbols:      []ForecastingCryptoExchangeSymbol{},
			BitstampCryptoSymbols:      []ForecastingCryptoExchangeSymbol{},
			GateIOCryptoSymbols:        []ForecastingCryptoExchangeSymbol{},
			MEXCCryptoSymbols:          []ForecastingCryptoExchangeSymbol{},
			CoinMarketCapCryptoAssets:  []ForecastingCryptoDataAsset{},
			CoinGeckoMarketChartAssets: []ForecastingCryptoDataAsset{},
			MempoolBitcoinWatches:      []ForecastingBitcoinNetworkWatch{},
			EtherscanGasWatches:        []ForecastingEthereumGasWatch{},
			BinanceFuturesSymbols:      []ForecastingCryptoDerivativesSymbol{},
			BybitDerivativesSymbols:    []ForecastingCryptoDerivativesSymbol{},
			OKXDerivativesInstruments:  []ForecastingCryptoDerivativesSymbol{},
			DefiLlamaStablecoins:       []ForecastingStablecoinFlow{},
			DefiLlamaProtocols:         []ForecastingProtocolTVL{},
			MarketSymbols:              []ForecastingMarketSymbol{},
			FinnhubMarketSymbols:       []ForecastingMarketSymbol{},
			CurrencyPairs:              []ForecastingCurrencyPair{},
			GitHubRepositories: []ForecastingGitHubRepository{
				{Owner: "golang", Name: "go"},
				{Owner: "microsoft", Name: "TypeScript"},
			},
			GDELTQueries: []ForecastingGDELTQuery{
				{Name: "conflict escalation", Query: "war OR missile OR escalation OR border conflict", Horizon: "72h", MaxRecords: 20},
				{Name: "government crisis", Query: "government crisis OR no confidence vote OR coalition collapse", Horizon: "7d", MaxRecords: 20},
				{Name: "technology release", Query: "software release OR AI model release OR developer preview", Horizon: "7d", MaxRecords: 20},
			},
			StructuredFeeds: []ForecastingStructuredFeed{},
			EntityAliases: []ForecastingEntityAlias{
				{Canonical: "Chisinau, Moldova", Aliases: []string{"chisinau-md", "Chișinău", "Chisinau"}, Tags: []string{"moldova", "local_weather"}},
				{Canonical: "technology release", Aliases: []string{"software release", "AI model release", "developer preview"}, Tags: []string{"technology"}},
			},
		},
		PWA: PWAConfig{
			Enabled:         true,
			AppName:         "MANAX Agent",
			ShortName:       "MANAX",
			ThemeColor:      "#111827",
			BackgroundColor: "#0b1120",
		},
		ModelProvider: ModelProviderConfig{
			Provider:                   "openrouter",
			DefaultModel:               "openrouter/auto",
			BaseURL:                    "https://openrouter.ai/api/v1",
			APIKeyEnv:                  "OPENROUTER_API_KEY",
			APIKeysFileEnv:             "OPENROUTER_API_KEY_FILE",
			LocalGatewayEnabled:        false,
			LocalGatewayPathPrefix:     "/manax/llm/openai/",
			GatewayMaxRequestBytes:     4 * 1024 * 1024,
			GatewayMaxAttempts:         3,
			GatewayRetryBackoffMillis:  250,
			GatewayMaxRetryAfterMillis: 10000,
		},
		GBrain: GBrainConfig{
			Enabled:          true,
			HTTPEnabled:      true,
			Host:             "127.0.0.1",
			Port:             8788,
			InstallCommand:   "export PATH=\"$HOME/.bun/bin:$PATH\"; bun install -g github:garrytan/gbrain",
			InitCommand:      "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain init --pglite || true",
			SkillpackCommand: "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain skillpack install || true",
			ServeCommand:     "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain serve --http --host 127.0.0.1 --port 8788",
		},
		Repositories: RepositoryConfig{
			HermesAgentURL: "https://github.com/NousResearch/hermes-agent.git",
			HermesWebUIURL: "https://github.com/nesquena/hermes-webui.git",
			GBrainURL:      "https://github.com/garrytan/gbrain.git",
		},
		AptPackages: []string{
			"ca-certificates",
			"curl",
			"coreutils",
			"git",
			"python3",
			"python3-venv",
			"python3-pip",
			"build-essential",
			"pkg-config",
			"unzip",
			"tar",
			"nodejs",
			"npm",
			"sudo",
		},
	}
}

// Load reads a JSON configuration file or returns Default when the file path is empty.
func Load(path string) (StackConfig, error) {
	if path == "" {
		cfg := Default()
		cfg.Normalize()
		return cfg, cfg.Validate()
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StackConfig{}, fmt.Errorf("configuration file does not exist: %s", path)
		}
		return StackConfig{}, err
	}

	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return StackConfig{}, err
	}

	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return StackConfig{}, err
	}

	return cfg, nil
}

// Save writes a human-readable JSON configuration file, creating its parent directory when required.
func Save(path string, cfg StackConfig) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}

	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	return fileops.WriteFileAtomic(path, append(data, '\n'), 0o600)
}

// Normalize fills derived defaults and repairs stale default-derived paths after domain or service-user overrides.
func (c *StackConfig) Normalize() {
	if c.Security.Domain == "" {
		c.Security.Domain = defaultDomain
	}
	if c.Security.ServiceUser == "" {
		c.Security.ServiceUser = defaultServiceUser
	}

	oldSiteRoot := defaultSiteRoot(defaultServiceUser, defaultDomain)
	oldRuntimeRoot := defaultRuntimeRoot(defaultServiceUser, defaultDomain)
	oldHermesHome := defaultHermesHome(defaultServiceUser)
	oldWorkspaceDir := defaultWorkspaceDir(defaultServiceUser)
	oldLogDir := defaultLogDir(defaultServiceUser, defaultDomain)
	oldEnvFile := filepath.Join(oldSiteRoot, ".env")
	oldAuditLogFile := filepath.Join(oldLogDir, "audit-events.jsonl")
	oldProfileFile := filepath.Join(oldLogDir, "interaction-profile.json")
	oldAssistantWorkspaceFile := filepath.Join(oldLogDir, "assistant-workspace.json")
	oldTicketingWorkspaceFile := filepath.Join(oldLogDir, "ticketing-workspace.json")
	oldPeopleMemoryFile := filepath.Join(oldLogDir, "people-memory.json")
	oldKnowledgeGraphFile := filepath.Join(oldLogDir, "knowledge-graph.json")
	oldForecastingStateFile := filepath.Join(oldLogDir, "forecasting-source-state.json")
	oldForecastingPresetsFile := filepath.Join(oldLogDir, "forecasting-watch-presets.json")
	oldForecastingPreviewHistoryFile := filepath.Join(oldLogDir, "forecasting-structured-preview-history.json")
	oldForecastingCalibrationFile := filepath.Join(oldLogDir, "forecasting-calibration.json")
	oldForecastingOutcomesFile := filepath.Join(oldLogDir, "forecasting-outcomes.json")
	oldForecastingEntityAliasesFile := filepath.Join(oldLogDir, "forecasting-entity-aliases.json")
	oldForecastingEntityLinkingEvaluationFile := filepath.Join(oldLogDir, "forecasting-entity-linking-evaluation.json")
	identityChanged := c.Security.Domain != defaultDomain || c.Security.ServiceUser != defaultServiceUser

	if c.Runtime.SiteRoot == "" || identityChanged && c.Runtime.SiteRoot == oldSiteRoot {
		c.Runtime.SiteRoot = defaultSiteRoot(c.Security.ServiceUser, c.Security.Domain)
	}
	if c.Runtime.RuntimeRoot == "" || identityChanged && c.Runtime.RuntimeRoot == oldRuntimeRoot {
		c.Runtime.RuntimeRoot = filepath.Join(c.Runtime.SiteRoot, "runtime")
	}
	if c.Runtime.HermesHome == "" || identityChanged && c.Runtime.HermesHome == oldHermesHome {
		c.Runtime.HermesHome = defaultHermesHome(c.Security.ServiceUser)
	}
	if c.Runtime.WorkspaceDir == "" || identityChanged && c.Runtime.WorkspaceDir == oldWorkspaceDir {
		c.Runtime.WorkspaceDir = defaultWorkspaceDir(c.Security.ServiceUser)
	}
	if c.Runtime.LogDir == "" || identityChanged && c.Runtime.LogDir == oldLogDir {
		c.Runtime.LogDir = filepath.Join(c.Runtime.RuntimeRoot, "logs")
	}
	if c.Runtime.EnvFile == "" || identityChanged && c.Runtime.EnvFile == oldEnvFile {
		c.Runtime.EnvFile = filepath.Join(c.Runtime.SiteRoot, ".env")
	}
	if c.WebUI.Host == "" {
		c.WebUI.Host = "127.0.0.1"
	}
	if c.WebUI.Port == 0 {
		c.WebUI.Port = 8787
	}
	if c.WebUI.PasswordEnv == "" {
		c.WebUI.PasswordEnv = "MANAX_WEBUI_PASSWORD"
	}
	if c.Audit.Enabled {
		if c.Audit.UpstreamHost == "" {
			c.Audit.UpstreamHost = c.WebUI.Host
		}
		if c.Audit.UpstreamPort == 0 {
			if c.WebUI.Port <= 55535 {
				c.Audit.UpstreamPort = c.WebUI.Port + 10000
			} else {
				c.Audit.UpstreamPort = c.WebUI.Port - 10000
			}
		}
		if c.Audit.LogFile == "" || identityChanged && c.Audit.LogFile == oldAuditLogFile {
			c.Audit.LogFile = filepath.Join(c.Runtime.LogDir, "audit-events.jsonl")
		}
		if c.Audit.MaxBodyBytes == 0 {
			c.Audit.MaxBodyBytes = 65536
		}
		if c.Audit.MaxLogFileBytes == 0 {
			c.Audit.MaxLogFileBytes = 50 * 1024 * 1024
		}
		if c.Audit.MaxLogBackups == 0 {
			c.Audit.MaxLogBackups = 5
		}
	}
	if c.InteractionMemory.Enabled {
		if c.InteractionMemory.ProfileFile == "" || identityChanged && c.InteractionMemory.ProfileFile == oldProfileFile {
			c.InteractionMemory.ProfileFile = filepath.Join(c.Runtime.LogDir, "interaction-profile.json")
		}
		if c.InteractionMemory.MaxObservations == 0 {
			c.InteractionMemory.MaxObservations = 200
		}
		if c.InteractionMemory.MinConfidence == 0 {
			c.InteractionMemory.MinConfidence = 0.15
		}
	}
	if c.Auth.Enabled {
		if c.Auth.Username == "" {
			c.Auth.Username = "manax"
		}
		if c.Auth.HeaderName == "" {
			c.Auth.HeaderName = "X-Api-Key"
		}
		if c.Auth.APIKeysEnv == "" {
			c.Auth.APIKeysEnv = "MANAX_API_KEYS"
		}
		if c.Auth.APIKeysFileEnv == "" {
			c.Auth.APIKeysFileEnv = "MANAX_API_KEYS_FILE"
		}
		if c.Auth.CookieName == "" {
			c.Auth.CookieName = "manax_session"
		}
		if c.Auth.SessionTTLHours == 0 {
			c.Auth.SessionTTLHours = 24 * 14
		}
		if c.Auth.LoginPath == "" {
			c.Auth.LoginPath = "/manax/sign-in"
		}
		if c.Auth.LogsPath == "" {
			c.Auth.LogsPath = "/manax/logs"
		}
		if c.Auth.MaxLogEvents == 0 {
			c.Auth.MaxLogEvents = 500
		}
		if c.Auth.LoginRateLimitWindowSeconds == 0 {
			c.Auth.LoginRateLimitWindowSeconds = 300
		}
		if c.Auth.LoginRateLimitMaxFailures == 0 {
			c.Auth.LoginRateLimitMaxFailures = 8
		}
	}
	if c.Assistant.Enabled {
		if c.Assistant.WorkspaceFile == "" || identityChanged && c.Assistant.WorkspaceFile == oldAssistantWorkspaceFile {
			c.Assistant.WorkspaceFile = filepath.Join(c.Runtime.LogDir, "assistant-workspace.json")
		}
		if c.Assistant.MaxItems == 0 {
			c.Assistant.MaxItems = 1000
		}
	}
	if c.Ticketing.Enabled {
		if c.Ticketing.WorkspaceFile == "" || identityChanged && c.Ticketing.WorkspaceFile == oldTicketingWorkspaceFile {
			c.Ticketing.WorkspaceFile = filepath.Join(c.Runtime.LogDir, "ticketing-workspace.json")
		}
		if c.Ticketing.MaxItems == 0 {
			c.Ticketing.MaxItems = 1000
		}
	}
	if c.PersonalMemory.Enabled {
		if c.PersonalMemory.WorkspaceFile == "" || identityChanged && c.PersonalMemory.WorkspaceFile == oldPeopleMemoryFile {
			c.PersonalMemory.WorkspaceFile = filepath.Join(c.Runtime.LogDir, "people-memory.json")
		}
		if c.PersonalMemory.MaxRecords == 0 {
			c.PersonalMemory.MaxRecords = 5000
		}
		if c.PersonalMemory.MinExtractionConfidence == 0 {
			c.PersonalMemory.MinExtractionConfidence = 0.45
		}
	}
	if c.KnowledgeGraph.Enabled {
		if c.KnowledgeGraph.GraphFile == "" || identityChanged && c.KnowledgeGraph.GraphFile == oldKnowledgeGraphFile {
			c.KnowledgeGraph.GraphFile = filepath.Join(c.Runtime.LogDir, "knowledge-graph.json")
		}
		if c.KnowledgeGraph.MaxNodes == 0 {
			c.KnowledgeGraph.MaxNodes = 20000
		}
		if c.KnowledgeGraph.MaxEdges == 0 {
			c.KnowledgeGraph.MaxEdges = 100000
		}
		if c.KnowledgeGraph.Engine == "" {
			c.KnowledgeGraph.Engine = "embedded_json"
		}
		c.KnowledgeGraph.Engine = normalizeConfigToken(c.KnowledgeGraph.Engine)
		if c.KnowledgeGraph.KuzuExecutable == "" {
			c.KnowledgeGraph.KuzuExecutable = "kuzu"
		}
		if c.KnowledgeGraph.KuzuManagedVersion == "" {
			c.KnowledgeGraph.KuzuManagedVersion = "v0.11.3"
		}
		c.KnowledgeGraph.KuzuExpectedSHA256 = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(c.KnowledgeGraph.KuzuExpectedSHA256, "sha256:")))
		c.KnowledgeGraph.KuzuChecksumManifestURL = strings.TrimSpace(c.KnowledgeGraph.KuzuChecksumManifestURL)
		c.KnowledgeGraph.KuzuSignatureURL = strings.TrimSpace(c.KnowledgeGraph.KuzuSignatureURL)
		c.KnowledgeGraph.KuzuBootstrapMode = normalizeConfigToken(c.KnowledgeGraph.KuzuBootstrapMode)
		if c.KnowledgeGraph.KuzuBootstrapMode == "" {
			c.KnowledgeGraph.KuzuBootstrapMode = "auto"
		}
		if c.KnowledgeGraph.KuzuCSVThreshold <= 0 {
			c.KnowledgeGraph.KuzuCSVThreshold = 1000
		}
		if c.KnowledgeGraph.Engine == "kuzu_cli" && !c.KnowledgeGraph.KuzuAutoInstall {
			c.KnowledgeGraph.KuzuAutoInstall = true
		}
		if c.KnowledgeGraph.KuzuDatabasePath == "" || identityChanged && c.KnowledgeGraph.KuzuDatabasePath == filepath.Join(oldLogDir, "knowledge-graph.kuzu") {
			c.KnowledgeGraph.KuzuDatabasePath = filepath.Join(c.Runtime.LogDir, "knowledge-graph.kuzu")
		}
		if c.KnowledgeGraph.KuzuCypherSnapshotFile == "" || identityChanged && c.KnowledgeGraph.KuzuCypherSnapshotFile == filepath.Join(oldLogDir, "knowledge-graph.kuzu.cypher") {
			c.KnowledgeGraph.KuzuCypherSnapshotFile = filepath.Join(c.Runtime.LogDir, "knowledge-graph.kuzu.cypher")
		}
		if c.KnowledgeGraph.KuzuInstallDir == "" || identityChanged && c.KnowledgeGraph.KuzuInstallDir == filepath.Join(oldLogDir, "tools", "kuzu") {
			c.KnowledgeGraph.KuzuInstallDir = filepath.Join(c.Runtime.LogDir, "tools", "kuzu")
		}
		if c.KnowledgeGraph.KuzuCSVSnapshotDir == "" || identityChanged && c.KnowledgeGraph.KuzuCSVSnapshotDir == filepath.Join(oldLogDir, "knowledge-graph.kuzu.csv") {
			c.KnowledgeGraph.KuzuCSVSnapshotDir = filepath.Join(c.Runtime.LogDir, "knowledge-graph.kuzu.csv")
		}
	}
	if c.Forecasting.StateFile == "" || identityChanged && c.Forecasting.StateFile == oldForecastingStateFile {
		c.Forecasting.StateFile = filepath.Join(c.Runtime.LogDir, "forecasting-source-state.json")
	}
	if c.Forecasting.PresetsFile == "" || identityChanged && c.Forecasting.PresetsFile == oldForecastingPresetsFile {
		c.Forecasting.PresetsFile = filepath.Join(c.Runtime.LogDir, "forecasting-watch-presets.json")
	}
	if c.Forecasting.StructuredFeedPreviewHistoryFile == "" || identityChanged && c.Forecasting.StructuredFeedPreviewHistoryFile == oldForecastingPreviewHistoryFile {
		c.Forecasting.StructuredFeedPreviewHistoryFile = filepath.Join(c.Runtime.LogDir, "forecasting-structured-preview-history.json")
	}
	if c.Forecasting.Calibration.File == "" || identityChanged && c.Forecasting.Calibration.File == oldForecastingCalibrationFile {
		c.Forecasting.Calibration.File = filepath.Join(c.Runtime.LogDir, "forecasting-calibration.json")
	}
	if c.Forecasting.Calibration.OutcomesFile == "" || identityChanged && c.Forecasting.Calibration.OutcomesFile == oldForecastingOutcomesFile {
		c.Forecasting.Calibration.OutcomesFile = filepath.Join(c.Runtime.LogDir, "forecasting-outcomes.json")
	}
	if c.Forecasting.EntityAliasesFile == "" || identityChanged && c.Forecasting.EntityAliasesFile == oldForecastingEntityAliasesFile {
		c.Forecasting.EntityAliasesFile = filepath.Join(c.Runtime.LogDir, "forecasting-entity-aliases.json")
	}
	if c.Forecasting.EntityLinking.EvaluationFile == "" || identityChanged && c.Forecasting.EntityLinking.EvaluationFile == oldForecastingEntityLinkingEvaluationFile {
		c.Forecasting.EntityLinking.EvaluationFile = filepath.Join(c.Runtime.LogDir, "forecasting-entity-linking-evaluation.json")
	}
	c.Forecasting.Normalize()
	if c.PWA.Enabled {
		if c.PWA.AppName == "" {
			c.PWA.AppName = "MANAX Agent"
		}
		if c.PWA.ShortName == "" {
			c.PWA.ShortName = "MANAX"
		}
		if c.PWA.ThemeColor == "" {
			c.PWA.ThemeColor = "#111827"
		}
		if c.PWA.BackgroundColor == "" {
			c.PWA.BackgroundColor = "#0b1120"
		}
	}
	if c.ModelProvider.Provider == "" {
		c.ModelProvider.Provider = "openrouter"
	}
	c.ModelProvider.Provider = strings.ToLower(strings.TrimSpace(c.ModelProvider.Provider))
	switch c.ModelProvider.Provider {
	case "google", "gemini", "google_ai", "google-ai-studio":
		c.ModelProvider.Provider = "google_ai_studio"
	case "openrouter":
		c.ModelProvider.Provider = "openrouter"
	}
	if c.ModelProvider.LocalGatewayPathPrefix == "" {
		c.ModelProvider.LocalGatewayPathPrefix = "/manax/llm/openai/"
	}
	if !strings.HasSuffix(c.ModelProvider.LocalGatewayPathPrefix, "/") {
		c.ModelProvider.LocalGatewayPathPrefix += "/"
	}

	if c.ModelProvider.GatewayMaxRequestBytes == 0 {
		c.ModelProvider.GatewayMaxRequestBytes = 4 * 1024 * 1024
	}
	if c.ModelProvider.GatewayMaxAttempts == 0 {
		c.ModelProvider.GatewayMaxAttempts = 3
	}
	if c.ModelProvider.GatewayRetryBackoffMillis == 0 {
		c.ModelProvider.GatewayRetryBackoffMillis = 250
	}
	if c.ModelProvider.GatewayMaxRetryAfterMillis == 0 {
		c.ModelProvider.GatewayMaxRetryAfterMillis = 10000
	}
	switch c.ModelProvider.Provider {
	case "google_ai_studio":
		if c.ModelProvider.DefaultModel == "" || c.ModelProvider.DefaultModel == "openrouter/auto" {
			c.ModelProvider.DefaultModel = "gemini-2.5-flash"
		}
		if c.ModelProvider.BaseURL == "" || c.ModelProvider.BaseURL == "https://openrouter.ai/api/v1" {
			c.ModelProvider.BaseURL = "https://generativelanguage.googleapis.com/v1beta/openai/"
		}
		if c.ModelProvider.APIKeyEnv == "" || c.ModelProvider.APIKeyEnv == "OPENROUTER_API_KEY" {
			c.ModelProvider.APIKeyEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS"
		}
		if c.ModelProvider.APIKeysFileEnv == "" || c.ModelProvider.APIKeysFileEnv == "OPENROUTER_API_KEY_FILE" {
			c.ModelProvider.APIKeysFileEnv = "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE"
		}
		c.ModelProvider.LocalGatewayEnabled = true
	case "openrouter":
		if c.ModelProvider.DefaultModel == "" {
			c.ModelProvider.DefaultModel = "openrouter/auto"
		}
		if c.ModelProvider.BaseURL == "" {
			c.ModelProvider.BaseURL = "https://openrouter.ai/api/v1"
		}
		if c.ModelProvider.APIKeyEnv == "" {
			c.ModelProvider.APIKeyEnv = "OPENROUTER_API_KEY"
		}
		if c.ModelProvider.APIKeysFileEnv == "" {
			c.ModelProvider.APIKeysFileEnv = "OPENROUTER_API_KEY_FILE"
		}
	}

	if c.GBrain.Host == "" {
		c.GBrain.Host = "127.0.0.1"
	}
	if c.GBrain.Port == 0 {
		c.GBrain.Port = 8788
	}
	if c.GBrain.Enabled && c.GBrain.InstallCommand == "" {
		c.GBrain.InstallCommand = "export PATH=\"$HOME/.bun/bin:$PATH\"; bun install -g github:garrytan/gbrain"
	}
	if c.GBrain.Enabled && c.GBrain.InitCommand == "" {
		c.GBrain.InitCommand = "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain init --pglite || true"
	}
	if c.GBrain.Enabled && c.GBrain.SkillpackCommand == "" {
		c.GBrain.SkillpackCommand = "export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain skillpack install || true"
	}
	if c.GBrain.Enabled && c.GBrain.HTTPEnabled && c.GBrain.ServeCommand == "" {
		c.GBrain.ServeCommand = fmt.Sprintf("export PATH=\"$HOME/.bun/bin:$PATH\"; gbrain serve --http --host %s --port %d", c.GBrain.Host, c.GBrain.Port)
	}
	if c.Repositories.HermesAgentURL == "" {
		c.Repositories.HermesAgentURL = "https://github.com/NousResearch/hermes-agent.git"
	}
	if c.Repositories.HermesWebUIURL == "" {
		c.Repositories.HermesWebUIURL = "https://github.com/nesquena/hermes-webui.git"
	}
	if c.Repositories.GBrainURL == "" {
		c.Repositories.GBrainURL = "https://github.com/garrytan/gbrain.git"
	}
}

// Validate rejects configuration that cannot be used safely by deployment automation.
func (c StackConfig) Validate() error {
	if err := validateDomainName(c.Security.Domain); err != nil {
		return err
	}
	if !serviceUserPattern.MatchString(c.Security.ServiceUser) {
		return fmt.Errorf("security.serviceUser must be a conservative Linux account name, got %q", c.Security.ServiceUser)
	}
	if err := requireAbsolutePath("runtime.siteRoot", c.Runtime.SiteRoot); err != nil {
		return err
	}
	if err := requireAbsolutePath("runtime.runtimeRoot", c.Runtime.RuntimeRoot); err != nil {
		return err
	}
	if err := requireAbsolutePath("runtime.hermesHome", c.Runtime.HermesHome); err != nil {
		return err
	}
	if err := requireAbsolutePath("runtime.workspaceDir", c.Runtime.WorkspaceDir); err != nil {
		return err
	}
	if err := requireAbsolutePath("runtime.logDir", c.Runtime.LogDir); err != nil {
		return err
	}
	if net.ParseIP(c.WebUI.Host) == nil && c.WebUI.Host != "localhost" {
		return fmt.Errorf("webUI.host must be an IP address or localhost, got %q", c.WebUI.Host)
	}
	if c.WebUI.Port < 1 || c.WebUI.Port > 65535 {
		return fmt.Errorf("invalid webUI.port: %d", c.WebUI.Port)
	}
	if !environmentNamePattern.MatchString(c.WebUI.PasswordEnv) {
		return fmt.Errorf("webUI.passwordEnv must be a valid environment variable name, got %q", c.WebUI.PasswordEnv)
	}
	if c.Audit.Enabled {
		if net.ParseIP(c.Audit.UpstreamHost) == nil && c.Audit.UpstreamHost != "localhost" {
			return fmt.Errorf("audit.upstreamHost must be an IP address or localhost, got %q", c.Audit.UpstreamHost)
		}
		if c.Audit.UpstreamPort < 1 || c.Audit.UpstreamPort > 65535 {
			return fmt.Errorf("invalid audit.upstreamPort: %d", c.Audit.UpstreamPort)
		}
		if c.Audit.UpstreamHost == c.WebUI.Host && c.Audit.UpstreamPort == c.WebUI.Port {
			return errors.New("audit upstream endpoint cannot reuse the public WebUI bind address")
		}
		if err := requireAbsolutePath("audit.logFile", c.Audit.LogFile); err != nil {
			return err
		}
		if c.Audit.MaxBodyBytes < 1024 || c.Audit.MaxBodyBytes > 1048576 {
			return fmt.Errorf("audit.maxBodyBytes must be between 1024 and 1048576, got %d", c.Audit.MaxBodyBytes)
		}
		if c.Audit.MaxLogFileBytes < 0 || c.Audit.MaxLogFileBytes > 10*1024*1024*1024 {
			return fmt.Errorf("audit.maxLogFileBytes must be between 0 and 10737418240, got %d", c.Audit.MaxLogFileBytes)
		}
		if c.Audit.MaxLogBackups < 0 || c.Audit.MaxLogBackups > 100 {
			return fmt.Errorf("audit.maxLogBackups must be between 0 and 100, got %d", c.Audit.MaxLogBackups)
		}
	}
	if c.InteractionMemory.Enabled {
		if err := requireAbsolutePath("interactionMemory.profileFile", c.InteractionMemory.ProfileFile); err != nil {
			return err
		}
		if c.InteractionMemory.MaxObservations < 10 || c.InteractionMemory.MaxObservations > 10000 {
			return fmt.Errorf("interactionMemory.maxObservations must be between 10 and 10000, got %d", c.InteractionMemory.MaxObservations)
		}
		if c.InteractionMemory.MinConfidence < 0 || c.InteractionMemory.MinConfidence > 1 {
			return fmt.Errorf("interactionMemory.minConfidence must be between 0 and 1, got %f", c.InteractionMemory.MinConfidence)
		}
	}
	if c.Auth.Enabled {
		if strings.TrimSpace(c.Auth.Username) == "" {
			return errors.New("auth.username is required when auth.enabled is true")
		}
		if !isSafeHTTPHeaderName(c.Auth.HeaderName) {
			return fmt.Errorf("auth.headerName must be a conservative HTTP header name, got %q", c.Auth.HeaderName)
		}
		if !environmentNamePattern.MatchString(c.Auth.APIKeysEnv) {
			return fmt.Errorf("auth.apiKeysEnv must be a valid environment variable name, got %q", c.Auth.APIKeysEnv)
		}
		if !environmentNamePattern.MatchString(c.Auth.APIKeysFileEnv) {
			return fmt.Errorf("auth.apiKeysFileEnv must be a valid environment variable name, got %q", c.Auth.APIKeysFileEnv)
		}
		if !isSafeCookieName(c.Auth.CookieName) {
			return fmt.Errorf("auth.cookieName must be a conservative cookie name, got %q", c.Auth.CookieName)
		}
		if c.Auth.SessionTTLHours < 1 || c.Auth.SessionTTLHours > 24*365 {
			return fmt.Errorf("auth.sessionTtlHours must be between 1 and 8760, got %d", c.Auth.SessionTTLHours)
		}
		if !strings.HasPrefix(c.Auth.LoginPath, "/") || !strings.HasPrefix(c.Auth.LogsPath, "/") {
			return errors.New("auth.loginPath and auth.logsPath must be absolute URL paths")
		}
		if c.Auth.MaxLogEvents < 1 || c.Auth.MaxLogEvents > 5000 {
			return fmt.Errorf("auth.maxLogEvents must be between 1 and 5000, got %d", c.Auth.MaxLogEvents)
		}
		if c.Auth.LoginRateLimitWindowSeconds < 10 || c.Auth.LoginRateLimitWindowSeconds > 86400 {
			return fmt.Errorf("auth.loginRateLimitWindowSeconds must be between 10 and 86400, got %d", c.Auth.LoginRateLimitWindowSeconds)
		}
		if c.Auth.LoginRateLimitMaxFailures < 1 || c.Auth.LoginRateLimitMaxFailures > 1000 {
			return fmt.Errorf("auth.loginRateLimitMaxFailures must be between 1 and 1000, got %d", c.Auth.LoginRateLimitMaxFailures)
		}
		for _, digest := range c.Auth.APIKeyHashes {
			if !IsSHA256HexDigest(digest) {
				return errors.New("auth.apiKeyHashes contains a non-SHA-256 digest")
			}
		}
	}
	if c.Assistant.Enabled {
		if err := requireAbsolutePath("assistant.workspaceFile", c.Assistant.WorkspaceFile); err != nil {
			return err
		}
		if c.Assistant.MaxItems < 10 || c.Assistant.MaxItems > 100000 {
			return fmt.Errorf("assistant.maxItems must be between 10 and 100000, got %d", c.Assistant.MaxItems)
		}
	}
	if c.Ticketing.Enabled {
		if err := requireAbsolutePath("ticketing.workspaceFile", c.Ticketing.WorkspaceFile); err != nil {
			return err
		}
		if c.Ticketing.MaxItems < 10 || c.Ticketing.MaxItems > 100000 {
			return fmt.Errorf("ticketing.maxItems must be between 10 and 100000, got %d", c.Ticketing.MaxItems)
		}
	}
	if c.PersonalMemory.Enabled {
		if err := requireAbsolutePath("personalMemory.workspaceFile", c.PersonalMemory.WorkspaceFile); err != nil {
			return err
		}
		if c.PersonalMemory.MaxRecords < 10 || c.PersonalMemory.MaxRecords > 100000 {
			return fmt.Errorf("personalMemory.maxRecords must be between 10 and 100000, got %d", c.PersonalMemory.MaxRecords)
		}
		if c.PersonalMemory.MinExtractionConfidence < 0 || c.PersonalMemory.MinExtractionConfidence > 1 {
			return fmt.Errorf("personalMemory.minExtractionConfidence must be between 0 and 1, got %f", c.PersonalMemory.MinExtractionConfidence)
		}
	}
	if c.KnowledgeGraph.Enabled {
		if err := requireAbsolutePath("knowledgeGraph.graphFile", c.KnowledgeGraph.GraphFile); err != nil {
			return err
		}
		if c.KnowledgeGraph.MaxNodes < 10 || c.KnowledgeGraph.MaxNodes > 1000000 {
			return fmt.Errorf("knowledgeGraph.maxNodes must be between 10 and 1000000, got %d", c.KnowledgeGraph.MaxNodes)
		}
		if c.KnowledgeGraph.MaxEdges < 10 || c.KnowledgeGraph.MaxEdges > 5000000 {
			return fmt.Errorf("knowledgeGraph.maxEdges must be between 10 and 5000000, got %d", c.KnowledgeGraph.MaxEdges)
		}
		if c.KnowledgeGraph.Engine != "embedded_json" && c.KnowledgeGraph.Engine != "kuzu_cli" && c.KnowledgeGraph.Engine != "gbrain_pglite" && c.KnowledgeGraph.Engine != "external" {
			return fmt.Errorf("knowledgeGraph.engine must be embedded_json, kuzu_cli, gbrain_pglite, or external, got %q", c.KnowledgeGraph.Engine)
		}
		if c.KnowledgeGraph.Engine == "kuzu_cli" {
			if err := requireAbsolutePath("knowledgeGraph.kuzuDatabasePath", c.KnowledgeGraph.KuzuDatabasePath); err != nil {
				return err
			}
			if c.KnowledgeGraph.KuzuCypherSnapshotFile != "" {
				if err := requireAbsolutePath("knowledgeGraph.kuzuCypherSnapshotFile", c.KnowledgeGraph.KuzuCypherSnapshotFile); err != nil {
					return err
				}
			}
			if c.KnowledgeGraph.KuzuAutoInstall {
				if err := requireAbsolutePath("knowledgeGraph.kuzuInstallDir", c.KnowledgeGraph.KuzuInstallDir); err != nil {
					return err
				}
				if !strings.HasPrefix(c.KnowledgeGraph.KuzuManagedVersion, "v") {
					return fmt.Errorf("knowledgeGraph.kuzuManagedVersion must be a pinned tag such as v0.11.3, got %q", c.KnowledgeGraph.KuzuManagedVersion)
				}
				if c.KnowledgeGraph.KuzuExpectedSHA256 != "" && !isSHA256Hex(c.KnowledgeGraph.KuzuExpectedSHA256) {
					return fmt.Errorf("knowledgeGraph.kuzuExpectedSha256 must be a 64-character SHA-256 hex digest")
				}
				if c.KnowledgeGraph.KuzuRequireChecksum && c.KnowledgeGraph.KuzuExpectedSHA256 == "" && c.KnowledgeGraph.KuzuChecksumManifestURL == "" {
					return fmt.Errorf("knowledgeGraph.kuzuRequireChecksum requires kuzuExpectedSha256 or kuzuChecksumManifestUrl")
				}
				if c.KnowledgeGraph.KuzuRequireSignature && (c.KnowledgeGraph.KuzuSignatureURL == "" || len(c.KnowledgeGraph.KuzuSignatureVerifier) == 0) {
					return fmt.Errorf("knowledgeGraph.kuzuRequireSignature requires kuzuSignatureUrl and kuzuSignatureVerifier")
				}
			}
			if c.KnowledgeGraph.KuzuBootstrapMode != "auto" && c.KnowledgeGraph.KuzuBootstrapMode != "inline" && c.KnowledgeGraph.KuzuBootstrapMode != "csv" {
				return fmt.Errorf("knowledgeGraph.kuzuBootstrapMode must be auto, inline, or csv, got %q", c.KnowledgeGraph.KuzuBootstrapMode)
			}
			if c.KnowledgeGraph.KuzuCSVSnapshotDir != "" {
				if err := requireAbsolutePath("knowledgeGraph.kuzuCsvSnapshotDir", c.KnowledgeGraph.KuzuCSVSnapshotDir); err != nil {
					return err
				}
			}
		}
	}
	if c.Forecasting.Enabled {
		if !c.Assistant.Enabled {
			return errors.New("forecasting.enabled requires assistant.enabled")
		}
		if err := requireAbsolutePath("forecasting.stateFile", c.Forecasting.StateFile); err != nil {
			return err
		}
		if strings.TrimSpace(c.Forecasting.PresetsFile) != "" {
			if err := requireAbsolutePath("forecasting.presetsFile", c.Forecasting.PresetsFile); err != nil {
				return err
			}
		}
		if strings.TrimSpace(c.Forecasting.StructuredFeedPreviewHistoryFile) != "" {
			if err := requireAbsolutePath("forecasting.structuredFeedPreviewHistoryFile", c.Forecasting.StructuredFeedPreviewHistoryFile); err != nil {
				return err
			}
		}
		if c.Forecasting.MaxStructuredFeedPreviewHistory < 1 || c.Forecasting.MaxStructuredFeedPreviewHistory > 10000 {
			return fmt.Errorf("forecasting.maxStructuredFeedPreviewHistory must be between 1 and 10000, got %d", c.Forecasting.MaxStructuredFeedPreviewHistory)
		}
		if c.Forecasting.Calibration.Enabled {
			if err := requireAbsolutePath("forecasting.calibration.file", c.Forecasting.Calibration.File); err != nil {
				return err
			}
			if c.Forecasting.Calibration.MinSamples < 1 || c.Forecasting.Calibration.MinSamples > 1000000 {
				return fmt.Errorf("forecasting.calibration.minSamples must be between 1 and 1000000, got %d", c.Forecasting.Calibration.MinSamples)
			}
		}
		if strings.TrimSpace(c.Forecasting.Calibration.OutcomesFile) != "" {
			if err := requireAbsolutePath("forecasting.calibration.outcomesFile", c.Forecasting.Calibration.OutcomesFile); err != nil {
				return err
			}
		}
		if c.Forecasting.Calibration.OutcomeMinSamples < 1 || c.Forecasting.Calibration.OutcomeMinSamples > 1000000 {
			return fmt.Errorf("forecasting.calibration.outcomeMinSamples must be between 1 and 1000000, got %d", c.Forecasting.Calibration.OutcomeMinSamples)
		}
		if strings.TrimSpace(c.Forecasting.EntityAliasesFile) != "" {
			if err := requireAbsolutePath("forecasting.entityAliasesFile", c.Forecasting.EntityAliasesFile); err != nil {
				return err
			}
		}
		if strings.TrimSpace(c.Forecasting.EntityLinking.EvaluationFile) != "" {
			if err := requireAbsolutePath("forecasting.entityLinking.evaluationFile", c.Forecasting.EntityLinking.EvaluationFile); err != nil {
				return err
			}
		}
		if c.Forecasting.EntityLinking.FalseMergeBudget < 0 || c.Forecasting.EntityLinking.FalseMergeBudget > 0.5 {
			return fmt.Errorf("forecasting.entityLinking.falseMergeBudget must be between 0 and 0.5, got %f", c.Forecasting.EntityLinking.FalseMergeBudget)
		}
		if c.Forecasting.EntityLinking.MinScore < 0 || c.Forecasting.EntityLinking.MinScore > 1 {
			return fmt.Errorf("forecasting.entityLinking.minScore must be between 0 and 1, got %f", c.Forecasting.EntityLinking.MinScore)
		}
		if c.Forecasting.RefreshIntervalSeconds < 60 || c.Forecasting.RefreshIntervalSeconds > 86400 {
			return fmt.Errorf("forecasting.refreshIntervalSeconds must be between 60 and 86400, got %d", c.Forecasting.RefreshIntervalSeconds)
		}
		if c.Forecasting.HTTPTimeoutSeconds < 1 || c.Forecasting.HTTPTimeoutSeconds > 120 {
			return fmt.Errorf("forecasting.httpTimeoutSeconds must be between 1 and 120, got %d", c.Forecasting.HTTPTimeoutSeconds)
		}
		if c.Forecasting.MaxObservations < 10 || c.Forecasting.MaxObservations > 100000 {
			return fmt.Errorf("forecasting.maxObservations must be between 10 and 100000, got %d", c.Forecasting.MaxObservations)
		}
		for _, policy := range c.Forecasting.SourcePolicies {
			if strings.TrimSpace(policy.Source) == "" {
				return errors.New("forecasting.sourcePolicies.source is required")
			}
			if policy.MinIntervalSeconds < 0 || policy.MinIntervalSeconds > 3600 {
				return fmt.Errorf("forecasting source policy %q minIntervalSeconds must be between 0 and 3600", policy.Source)
			}
			if policy.MaxAttempts < 1 || policy.MaxAttempts > 6 {
				return fmt.Errorf("forecasting source policy %q maxAttempts must be between 1 and 6", policy.Source)
			}
			if policy.BaseBackoffMillis < 1 || policy.BaseBackoffMillis > 60000 {
				return fmt.Errorf("forecasting source policy %q baseBackoffMillis must be between 1 and 60000", policy.Source)
			}
			if policy.MaxBackoffSeconds < 1 || policy.MaxBackoffSeconds > 3600 {
				return fmt.Errorf("forecasting source policy %q maxBackoffSeconds must be between 1 and 3600", policy.Source)
			}
		}
		for _, location := range c.Forecasting.WeatherLocations {
			if strings.TrimSpace(location.Name) == "" {
				return errors.New("forecasting.weatherLocations.name is required")
			}
			if location.Latitude < -90 || location.Latitude > 90 || location.Longitude < -180 || location.Longitude > 180 {
				return fmt.Errorf("forecasting weather location %q has invalid coordinates", location.Name)
			}
		}
		for _, location := range c.Forecasting.WeatherAlertLocations {
			if strings.TrimSpace(location.Name) == "" {
				return errors.New("forecasting.weatherAlertLocations.name is required")
			}
			if location.Latitude < -90 || location.Latitude > 90 || location.Longitude < -180 || location.Longitude > 180 {
				return fmt.Errorf("forecasting weather alert location %q has invalid coordinates", location.Name)
			}
		}
		for _, asset := range c.Forecasting.CryptoAssets {
			if strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.cryptoAssets.id is required")
			}
			if strings.TrimSpace(asset.VSCurrency) != "usd" {
				return errors.New("forecasting.cryptoAssets.vsCurrency currently supports only usd")
			}
		}
		for _, asset := range c.Forecasting.CoinCapCryptoAssets {
			if strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.coinCapCryptoAssets.id is required")
			}
		}
		for _, symbol := range c.Forecasting.BinanceCryptoSymbols {
			if strings.TrimSpace(symbol.Symbol) == "" {
				return errors.New("forecasting.binanceCryptoSymbols.symbol is required")
			}
		}
		for _, product := range c.Forecasting.CoinbaseCryptoProducts {
			if strings.TrimSpace(product.Symbol) == "" {
				return errors.New("forecasting.coinbaseCryptoProducts.symbol is required")
			}
		}
		for _, pair := range c.Forecasting.KrakenCryptoPairs {
			if strings.TrimSpace(pair.Symbol) == "" {
				return errors.New("forecasting.krakenCryptoPairs.symbol is required")
			}
		}
		for _, asset := range c.Forecasting.CoinPaprikaCryptoAssets {
			if strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.coinPaprikaCryptoAssets.id is required")
			}
		}
		for _, asset := range c.Forecasting.CoinloreCryptoAssets {
			if strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.coinloreCryptoAssets.id is required")
			}
		}
		for _, asset := range c.Forecasting.DefiLlamaCryptoCoins {
			if strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.defiLlamaCryptoCoins.id is required")
			}
		}
		for _, asset := range c.Forecasting.CryptoCompareCryptoAssets {
			if strings.TrimSpace(asset.Symbol) == "" && strings.TrimSpace(asset.ID) == "" {
				return errors.New("forecasting.cryptoCompareCryptoAssets.symbol or id is required")
			}
		}
		for _, symbol := range c.Forecasting.BinanceFuturesSymbols {
			if strings.TrimSpace(symbol.Symbol) == "" {
				return errors.New("forecasting.binanceFuturesSymbols.symbol is required")
			}
		}
		for _, symbol := range c.Forecasting.BybitDerivativesSymbols {
			if strings.TrimSpace(symbol.Symbol) == "" {
				return errors.New("forecasting.bybitDerivativesSymbols.symbol is required")
			}
		}
		for _, symbol := range c.Forecasting.OKXDerivativesInstruments {
			if strings.TrimSpace(symbol.Symbol) == "" {
				return errors.New("forecasting.okxDerivativesInstruments.symbol is required")
			}
		}
		for _, asset := range c.Forecasting.DefiLlamaStablecoins {
			if strings.TrimSpace(asset.ID) == "" && strings.TrimSpace(asset.Symbol) == "" {
				return errors.New("forecasting.defiLlamaStablecoins.id or symbol is required")
			}
		}
		for _, protocol := range c.Forecasting.DefiLlamaProtocols {
			if strings.TrimSpace(protocol.Slug) == "" {
				return errors.New("forecasting.defiLlamaProtocols.slug is required")
			}
		}
		for _, symbol := range c.Forecasting.MarketSymbols {
			if strings.TrimSpace(symbol.Symbol) == "" {
				return errors.New("forecasting.marketSymbols.symbol is required")
			}
		}
		for _, repo := range c.Forecasting.GitHubRepositories {
			if strings.TrimSpace(repo.Owner) == "" || strings.TrimSpace(repo.Name) == "" {
				return errors.New("forecasting.githubRepositories.owner and name are required")
			}
		}
		for _, query := range c.Forecasting.GDELTQueries {
			if strings.TrimSpace(query.Name) == "" || strings.TrimSpace(query.Query) == "" {
				return errors.New("forecasting.gdeltQueries.name and query are required")
			}
			if query.MaxRecords < 1 || query.MaxRecords > 100 {
				return fmt.Errorf("forecasting GDELT query %q maxRecords must be between 1 and 100", query.Name)
			}
		}
		for _, feed := range c.Forecasting.StructuredFeeds {
			if strings.TrimSpace(feed.Name) == "" || strings.TrimSpace(feed.URL) == "" {
				return errors.New("forecasting.structuredFeeds.name and url are required")
			}
			if !strings.HasPrefix(feed.URL, "https://") && !strings.HasPrefix(feed.URL, "http://127.0.0.1") && !strings.HasPrefix(feed.URL, "http://localhost") {
				return fmt.Errorf("forecasting structured feed %q must use https or localhost http", feed.Name)
			}
			if feed.APIKeyEnv != "" && !environmentNamePattern.MatchString(feed.APIKeyEnv) {
				return fmt.Errorf("forecasting structured feed %q apiKeyEnv must be a valid environment variable name", feed.Name)
			}
			if feed.AuthHeader != "" && !isSafeHTTPHeaderName(feed.AuthHeader) {
				return fmt.Errorf("forecasting structured feed %q authHeader must be a safe HTTP header name", feed.Name)
			}
			if feed.MaxItems < 1 || feed.MaxItems > 100 {
				return fmt.Errorf("forecasting structured feed %q maxItems must be between 1 and 100", feed.Name)
			}
		}
		for _, alias := range c.Forecasting.EntityAliases {
			if strings.TrimSpace(alias.Canonical) == "" {
				return errors.New("forecasting.entityAliases.canonical is required")
			}
		}
	}
	if c.PWA.Enabled {
		if strings.TrimSpace(c.PWA.AppName) == "" || strings.TrimSpace(c.PWA.ShortName) == "" {
			return errors.New("pwa.appName and pwa.shortName are required when pwa.enabled is true")
		}
		if !isHexColor(c.PWA.ThemeColor) || !isHexColor(c.PWA.BackgroundColor) {
			return errors.New("pwa.themeColor and pwa.backgroundColor must be #RRGGBB colors")
		}
	}
	if c.ModelProvider.Provider != "openrouter" && c.ModelProvider.Provider != "google_ai_studio" {
		return fmt.Errorf("modelProvider.provider must be openrouter or google_ai_studio, got %q", c.ModelProvider.Provider)
	}
	if strings.TrimSpace(c.ModelProvider.DefaultModel) == "" {
		return errors.New("modelProvider.defaultModel is required")
	}
	if strings.TrimSpace(c.ModelProvider.BaseURL) == "" {
		return errors.New("modelProvider.baseUrl is required")
	}
	if !strings.HasPrefix(c.ModelProvider.BaseURL, "http://") && !strings.HasPrefix(c.ModelProvider.BaseURL, "https://") {
		return fmt.Errorf("modelProvider.baseUrl must be an absolute HTTP(S) URL, got %q", c.ModelProvider.BaseURL)
	}
	if !environmentNamePattern.MatchString(c.ModelProvider.APIKeyEnv) {
		return fmt.Errorf("modelProvider.apiKeyEnv must be a valid environment variable name, got %q", c.ModelProvider.APIKeyEnv)
	}
	if !environmentNamePattern.MatchString(c.ModelProvider.APIKeysFileEnv) {
		return fmt.Errorf("modelProvider.apiKeysFileEnv must be a valid environment variable name, got %q", c.ModelProvider.APIKeysFileEnv)
	}
	if !strings.HasPrefix(c.ModelProvider.LocalGatewayPathPrefix, "/") || !strings.HasSuffix(c.ModelProvider.LocalGatewayPathPrefix, "/") {
		return fmt.Errorf("modelProvider.localGatewayPathPrefix must be an absolute slash-terminated path, got %q", c.ModelProvider.LocalGatewayPathPrefix)
	}
	if c.ModelProvider.LocalGatewayEnabled && c.ModelProvider.Provider != "google_ai_studio" {
		return errors.New("modelProvider.localGatewayEnabled is currently supported only for google_ai_studio")
	}

	if c.ModelProvider.GatewayMaxRequestBytes < 1024 || c.ModelProvider.GatewayMaxRequestBytes > 64*1024*1024 {
		return fmt.Errorf("modelProvider.gatewayMaxRequestBytes must be between 1024 and 67108864, got %d", c.ModelProvider.GatewayMaxRequestBytes)
	}
	if c.ModelProvider.GatewayMaxAttempts < 1 || c.ModelProvider.GatewayMaxAttempts > 20 {
		return fmt.Errorf("modelProvider.gatewayMaxAttempts must be between 1 and 20, got %d", c.ModelProvider.GatewayMaxAttempts)
	}
	if c.ModelProvider.GatewayRetryBackoffMillis < 0 || c.ModelProvider.GatewayRetryBackoffMillis > 30000 {
		return fmt.Errorf("modelProvider.gatewayRetryBackoffMillis must be between 0 and 30000, got %d", c.ModelProvider.GatewayRetryBackoffMillis)
	}
	if c.ModelProvider.GatewayMaxRetryAfterMillis < 0 || c.ModelProvider.GatewayMaxRetryAfterMillis > 120000 {
		return fmt.Errorf("modelProvider.gatewayMaxRetryAfterMillis must be between 0 and 120000, got %d", c.ModelProvider.GatewayMaxRetryAfterMillis)
	}
	if c.ModelProvider.Provider == "google_ai_studio" && !c.Audit.Enabled {
		return errors.New("google_ai_studio provider requires audit proxy because the local LLM gateway is mounted there")
	}

	if c.GBrain.Enabled && c.GBrain.HTTPEnabled {
		if net.ParseIP(c.GBrain.Host) == nil && c.GBrain.Host != "localhost" {
			return fmt.Errorf("gbrain.host must be an IP address or localhost, got %q", c.GBrain.Host)
		}
		if c.GBrain.Port < 1 || c.GBrain.Port > 65535 {
			return fmt.Errorf("invalid gbrain.port: %d", c.GBrain.Port)
		}
		if c.GBrain.Host == c.WebUI.Host && c.GBrain.Port == c.WebUI.Port {
			return errors.New("gbrain HTTP endpoint cannot reuse the WebUI bind address")
		}
		if c.Audit.Enabled && c.GBrain.Host == c.Audit.UpstreamHost && c.GBrain.Port == c.Audit.UpstreamPort {
			return errors.New("gbrain HTTP endpoint cannot reuse the audited Hermes WebUI upstream bind address")
		}
		if strings.TrimSpace(c.GBrain.ServeCommand) == "" {
			return errors.New("gbrain.serveCommand is required when gbrain.httpEnabled is true")
		}
	}
	if strings.TrimSpace(c.Repositories.HermesAgentURL) == "" {
		return errors.New("repositories.hermesAgentUrl is required")
	}
	if strings.TrimSpace(c.Repositories.HermesWebUIURL) == "" {
		return errors.New("repositories.hermesWebUIUrl is required")
	}
	if c.GBrain.Enabled && strings.TrimSpace(c.Repositories.GBrainURL) == "" {
		return errors.New("repositories.gbrainUrl is required when gbrain.enabled is true")
	}
	return nil
}

// HermesAgentDir returns the managed checkout location for Hermes Agent.
func (c StackConfig) HermesAgentDir() string {
	return filepath.Join(c.Runtime.RuntimeRoot, "repos", "hermes-agent")
}

// HermesWebUIDir returns the managed checkout location for Hermes WebUI.
func (c StackConfig) HermesWebUIDir() string {
	return filepath.Join(c.Runtime.RuntimeRoot, "repos", "hermes-webui")
}

// GBrainDir returns the managed checkout location for the GBrain repository.
func (c StackConfig) GBrainDir() string {
	return filepath.Join(c.Runtime.RuntimeRoot, "repos", "gbrain")
}

// WebUIRuntimeHost returns the interface where the Hermes WebUI child process should bind.
func (c StackConfig) WebUIRuntimeHost() string {
	if c.Audit.Enabled {
		return c.Audit.UpstreamHost
	}
	return c.WebUI.Host
}

// WebUIRuntimePort returns the port where the Hermes WebUI child process should bind.
func (c StackConfig) WebUIRuntimePort() int {
	if c.Audit.Enabled {
		return c.Audit.UpstreamPort
	}
	return c.WebUI.Port
}

// LocalLLMGatewayBaseURL returns the OpenAI-compatible base URL used by Hermes when routing through the Manax LLM gateway.
func (c StackConfig) LocalLLMGatewayBaseURL() string {
	path := c.ModelProvider.LocalGatewayPathPrefix
	if path == "" {
		path = "/manax/llm/openai/"
	}
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return fmt.Sprintf("http://%s:%d%s", c.WebUI.Host, c.WebUI.Port, path)
}

// EffectiveModelBaseURL returns the OpenAI-compatible base URL that should be written into Hermes configuration.
func (c StackConfig) EffectiveModelBaseURL() string {
	if c.ModelProvider.Provider == "google_ai_studio" && c.ModelProvider.LocalGatewayEnabled {
		return c.LocalLLMGatewayBaseURL()
	}
	return c.ModelProvider.BaseURL
}

// EffectiveHermesProvider returns the Hermes provider label used for the generated config and runtime environment.
func (c StackConfig) EffectiveHermesProvider() string {
	if c.ModelProvider.Provider == "google_ai_studio" {
		return "custom"
	}
	return c.ModelProvider.Provider
}

// IsSHA256HexDigest reports whether value is a lowercase or uppercase SHA-256 hex digest.
func IsSHA256HexDigest(value string) bool {
	value = strings.TrimSpace(value)
	if len(value) != sha256.Size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

// HashAPIKey returns the lowercase SHA-256 hex digest used for constant-time API-key comparison.
func HashAPIKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// EqualSecretDigest compares a raw secret against a SHA-256 hex digest without leaking comparison timing.
func EqualSecretDigest(secret string, digest string) bool {
	computed := HashAPIKey(secret)
	return subtle.ConstantTimeCompare([]byte(computed), []byte(strings.ToLower(strings.TrimSpace(digest)))) == 1
}

// isSafeHTTPHeaderName applies a conservative token check for generated reverse-proxy header names.
func isSafeHTTPHeaderName(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// isSafeCookieName applies the same conservative token policy to session-cookie names.
func isSafeCookieName(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// isHexColor accepts CSS #RRGGBB colors for PWA manifest metadata.
func isHexColor(value string) bool {
	if len(value) != 7 || value[0] != '#' {
		return false
	}
	_, err := hex.DecodeString(value[1:])
	return err == nil
}

// ValidateSecretFile verifies that path references an absolute, regular, private secret file.
func ValidateSecretFile(path string) error {
	if !filepath.IsAbs(path) {
		return fmt.Errorf("secret file path must be absolute, got %q", path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("failed to inspect secret file %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("secret file path must point to a regular file, got %s", path)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("secret file %s must not grant group/other permissions; current mode is %04o", path, info.Mode().Perm())
	}
	return nil
}

// ReadRequiredSecret reads a secret from NAME or, when NAME is unset or blank, from NAME_FILE.
func ReadRequiredSecret(name string) (string, error) {
	value := os.Getenv(name)
	if strings.TrimSpace(value) != "" {
		if err := ValidateRequiredSecret(name, value); err != nil {
			return "", err
		}
		return value, nil
	}

	fileEnvName := name + secretFileEnvSuffix
	filePath := strings.TrimSpace(os.Getenv(fileEnvName))
	if filePath == "" {
		return "", ValidateRequiredSecret(name, value)
	}
	if err := ValidateSecretFile(filePath); err != nil {
		return "", fmt.Errorf("%s is invalid: %w", fileEnvName, err)
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to read %s from %s: %w", name, filePath, err)
	}
	secret := strings.TrimRight(string(data), "\r\n")
	if err := ValidateRequiredSecret(name, secret); err != nil {
		return "", err
	}
	return secret, nil
}

// ReadSecretList reads one or more provider/API secrets from NAME or NAME_FILE using comma, semicolon, or newline separators.
func ReadSecretList(name string, fileEnvName string) ([]string, error) {
	values := splitSecretList(os.Getenv(name))
	if len(values) == 0 {
		filePath := strings.TrimSpace(os.Getenv(fileEnvName))
		if filePath != "" {
			if err := ValidateSecretFile(filePath); err != nil {
				return nil, fmt.Errorf("%s is invalid: %w", fileEnvName, err)
			}
			data, err := os.ReadFile(filePath)
			if err != nil {
				return nil, fmt.Errorf("failed to read %s from %s: %w", name, filePath, err)
			}
			values = splitSecretList(string(data))
		}
	}
	if len(values) == 0 {
		return nil, fmt.Errorf("%s or %s is required", name, fileEnvName)
	}
	for _, value := range values {
		if err := ValidateRequiredSecret(name, value); err != nil {
			return nil, err
		}
	}
	return values, nil
}

// splitSecretList parses comma-, semicolon-, and newline-separated secret lists while ignoring comments in files.
func splitSecretList(raw string) []string {
	var values []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		for _, part := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ';' }) {
			part = strings.TrimSpace(part)
			if part != "" && !strings.HasPrefix(part, "#") {
				values = append(values, part)
			}
		}
	}
	return values
}

// ValidateRequiredSecret rejects missing, short, or well-known placeholder values before public WebUI exposure.
func ValidateRequiredSecret(name string, value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("%s is required", name)
	}
	if strings.ContainsAny(value, "\r\n") {
		return fmt.Errorf("%s must be a single-line secret", name)
	}
	if len([]rune(trimmed)) < minPublicSecretLength {
		return fmt.Errorf("%s must contain at least %d characters", name, minPublicSecretLength)
	}
	if _, unsafe := unsafeSecretValues[strings.ToLower(trimmed)]; unsafe {
		return fmt.Errorf("%s still contains a placeholder or unsafe default value", name)
	}
	return nil
}

// validateDomainName rejects URLs, whitespace, path fragments, and malformed DNS labels in the public hostname.
func validateDomainName(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return errors.New("security.domain is required")
	}
	if strings.Contains(trimmed, "://") || strings.ContainsAny(trimmed, "/\\ \t\r\n") {
		return fmt.Errorf("security.domain must be a bare hostname, got %q", value)
	}
	if trimmed == "localhost" || net.ParseIP(trimmed) != nil {
		return nil
	}
	if len(trimmed) > 253 {
		return fmt.Errorf("security.domain is too long: %d characters", len(trimmed))
	}
	labels := strings.Split(trimmed, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return fmt.Errorf("security.domain contains an invalid DNS label: %q", label)
		}
		for index, r := range label {
			valid := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-'
			if !valid {
				return fmt.Errorf("security.domain contains an invalid DNS character %q in label %q", r, label)
			}
			if (index == 0 || index == len(label)-1) && r == '-' {
				return fmt.Errorf("security.domain label cannot start or end with a hyphen: %q", label)
			}
		}
	}
	return nil
}

// requireAbsolutePath validates that a host path is absolute and not empty after trimming whitespace.
func requireAbsolutePath(name string, path string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("%s is required", name)
	}
	if !filepath.IsAbs(path) {
		return fmt.Errorf("%s must be an absolute path, got %q", name, path)
	}
	return nil
}
