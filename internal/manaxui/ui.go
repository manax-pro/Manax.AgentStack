package manaxui

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/assistant"
	"manax/agent-stack/internal/auth"
	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/config"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/forecasting"
	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/media"
	"manax/agent-stack/internal/people"
	"manax/agent-stack/internal/tickets"
)

// EventSink receives Manax-owned UI events that should be mirrored into the audit stream.
type EventSink interface {
	// EmitManaxUIEvent records one authenticated Manax control-plane action without exposing secrets.
	EmitManaxUIEvent(request *http.Request, eventType string, status int, detail string)
}

// Handler serves the Manax-owned control-plane UI mounted by the reverse proxy.
type Handler struct {
	// cfg contains route, PWA, audit log, and profile file settings.
	cfg config.StackConfig
	// auth validates sign-in credentials, API keys, and signed session cookies.
	auth *auth.Manager
	// sink mirrors durable Manax-owned UI operations into the structured audit log.
	sink EventSink
	// assistantStore persists local plans, TODO items, backlog entries, and explicit forecast records.
	assistantStore *assistant.Store
	// assistantStoreError records initialization failure details for the status API without exposing stack traces.
	assistantStoreError string
	// forecastingIngestor runs optional public-source live forecast ingestion for authenticated operators.
	forecastingIngestor *forecasting.Ingestor
	// ticketStore persists ticket, transport, and event search intents shown in the Tickets section.
	ticketStore *tickets.Store
	// ticketStoreError records initialization failure details for the status API without exposing stack traces.
	ticketStoreError string
	// peopleStore persists structured people, contacts, relationship, date, and preference records.
	peopleStore *people.Store
	// peopleStoreError records initialization failure details for the status API without exposing stack traces.
	peopleStoreError string
	// graphStore persists a local knowledge-graph projection from explicit and review-pending records.
	graphStore *knowledgegraph.Store
	// graphStoreError records initialization failure details for the status API without exposing stack traces.
	graphStoreError string
	// cryptoStore persists non-secret wallet metadata, exchange connector references, and crypto action audit records.
	cryptoStore *cryptoops.Store
	// cryptoStoreError records initialization failure details for the crypto operations API.
	cryptoStoreError string
	// kuzuInstallResult records the startup managed Kuzu CLI check for status and diagnostics.
	kuzuInstallResult knowledgegraph.KuzuInstallResult
	// mediaStore persists uploaded files and browser voice-mode preferences for RAG and voice workflows.
	mediaStore *media.Store
	// mediaStoreError records initialization failure details for the media API without exposing filesystem stack traces.
	mediaStoreError string
	// commsStore persists no-secret e-mail and Telegram communication archives and dispatch evidence.
	commsStore *comms.Store
	// commsStoreError records initialization failure details for the communications API.
	commsStoreError string
}

// NewHandler creates a UI handler for sign-in, logs, profile, manifest, service-worker, plan, and forecast endpoints.
func NewHandler(cfg config.StackConfig, authManager *auth.Manager, sinks ...EventSink) Handler {
	var store *assistant.Store
	var storeError string
	if cfg.Assistant.Enabled {
		created, err := assistant.NewStore(cfg.Assistant.WorkspaceFile, cfg.Assistant.MaxItems)
		if err == nil {
			store = created
		} else {
			storeError = err.Error()
		}
	}
	var ingestor *forecasting.Ingestor
	if cfg.Forecasting.Enabled && store != nil {
		ingestor = forecasting.NewIngestor(cfg.Forecasting, store, nil, forecasting.SourceEndpoints{})
	}
	var ticketStore *tickets.Store
	var ticketStoreError string
	if cfg.Ticketing.Enabled {
		created, err := tickets.NewStore(cfg.Ticketing.WorkspaceFile, cfg.Ticketing.MaxItems)
		if err == nil {
			ticketStore = created
		} else {
			ticketStoreError = err.Error()
		}
	}
	var peopleStore *people.Store
	var peopleStoreError string
	if cfg.PersonalMemory.Enabled {
		created, err := people.NewStore(cfg.PersonalMemory.WorkspaceFile, cfg.PersonalMemory.MaxRecords)
		if err == nil {
			peopleStore = created
		} else {
			peopleStoreError = err.Error()
		}
	}
	var graphStore *knowledgegraph.Store
	var graphStoreError string
	if cfg.KnowledgeGraph.Enabled {
		created, err := knowledgegraph.NewStore(cfg.KnowledgeGraph.GraphFile, cfg.KnowledgeGraph.MaxNodes, cfg.KnowledgeGraph.MaxEdges)
		if err == nil {
			graphStore = created
		} else {
			graphStoreError = err.Error()
		}
	}
	return NewHandlerWithStores(cfg, authManager, store, storeError, ingestor, ticketStore, ticketStoreError, peopleStore, peopleStoreError, graphStore, graphStoreError, sinks...)
}

// NewHandlerWithStore creates a UI handler around already initialized assistant and forecasting stores.
func NewHandlerWithStore(cfg config.StackConfig, authManager *auth.Manager, store *assistant.Store, storeError string, ingestor *forecasting.Ingestor, sinks ...EventSink) Handler {
	return NewHandlerWithStores(cfg, authManager, store, storeError, ingestor, nil, "", nil, "", nil, "", sinks...)
}

// NewHandlerWithStores creates a UI handler around already initialized assistant, forecasting, ticket, people, and graph stores.
func NewHandlerWithStores(cfg config.StackConfig, authManager *auth.Manager, store *assistant.Store, storeError string, ingestor *forecasting.Ingestor, ticketStore *tickets.Store, ticketStoreError string, peopleStore *people.Store, peopleStoreError string, graphStore *knowledgegraph.Store, graphStoreError string, sinks ...EventSink) Handler {
	var sink EventSink
	if len(sinks) > 0 {
		sink = sinks[0]
	}
	cfg, kuzuInstallResult := ensureConfiguredKuzuCLI(context.Background(), cfg)
	cryptoStore, cryptoStoreError := newCryptoOperationsStore(cfg)
	mediaStore, mediaStoreError := newMediaStore(cfg)
	commsStore, commsStoreError := newCommsStore(cfg)
	return Handler{cfg: cfg, auth: authManager, sink: sink, assistantStore: store, assistantStoreError: storeError, forecastingIngestor: ingestor, ticketStore: ticketStore, ticketStoreError: ticketStoreError, peopleStore: peopleStore, peopleStoreError: peopleStoreError, graphStore: graphStore, graphStoreError: graphStoreError, cryptoStore: cryptoStore, cryptoStoreError: cryptoStoreError, kuzuInstallResult: kuzuInstallResult, mediaStore: mediaStore, mediaStoreError: mediaStoreError, commsStore: commsStore, commsStoreError: commsStoreError}
}

// IsPublicAsset reports whether path can be served before authentication.
func (h Handler) IsPublicAsset(path string) bool {
	return path == h.cfg.Auth.LoginPath || path == "/manifest.webmanifest" || path == "/sw.js" || path == "/manax/app.js" || path == "/manax/crypto.js" || path == "/manax/icon.svg" || path == "/manax/offline"
}

// ServeHTTP dispatches Manax-owned routes and returns false when the caller should proxy upstream.
func (h Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) bool {
	switch request.URL.Path {
	case "/manax":
		h.requireBrowser(writer, request, h.serveDashboardPage)
		return true
	case h.cfg.Auth.LoginPath:
		h.serveSignIn(writer, request)
		return true
	case "/manax/sign-out":
		h.serveSignOut(writer, request)
		return true
	case h.cfg.Auth.LogsPath:
		h.requireBrowser(writer, request, h.serveLogsPage)
		return true
	case "/manax/profile":
		h.requireBrowser(writer, request, h.serveProfilePage)
		return true
	case "/manax/plans":
		h.requireBrowser(writer, request, h.servePlansPage)
		return true
	case "/manax/forecasts":
		h.requireBrowser(writer, request, h.serveForecastsPage)
		return true
	case "/manax/crypto":
		h.requireBrowser(writer, request, h.serveCryptoPage)
		return true
	case "/manax/crypto/reconciliation":
		h.requireBrowser(writer, request, h.serveCryptoReconciliationPage)
		return true
	case "/manax/crypto/pnl":
		h.requireBrowser(writer, request, h.serveCryptoPnLPage)
		return true
	case "/manax/crypto/readiness":
		h.requireBrowser(writer, request, h.serveCryptoReadinessPage)
		return true
	case "/manax/finance":
		h.requireBrowser(writer, request, h.serveFinancialPage)
		return true
	case "/manax/finance/governance":
		h.requireBrowser(writer, request, h.serveFinanceGovernancePage)
		return true
	case "/manax/live":
		h.requireBrowser(writer, request, h.serveLiveGovernancePage)
		return true
	case "/manax/live/direct":
		h.requireBrowser(writer, request, h.serveLiveDirectPage)
		return true
	case "/manax/live/operations":
		h.requireBrowser(writer, request, h.serveLiveOperationsPage)
		return true
	case "/manax/live/sidecars":
		h.requireBrowser(writer, request, h.serveSidecarEvidencePage)
		return true
	case "/manax/live/deployment":
		h.requireBrowser(writer, request, h.serveDeploymentReadinessPage)
		return true
	case "/manax/deployment":
		h.requireBrowser(writer, request, h.serveDeploymentPreflightPage)
		return true
	case "/manax/deployment/plan":
		h.requireBrowser(writer, request, h.serveDeploymentExecutionPlanPage)
		return true
	case "/manax/deployment/dossier":
		h.requireBrowser(writer, request, h.serveOperatorDossierPage)
		return true
	case "/manax/deployment/activation":
		h.requireBrowser(writer, request, h.serveOperatorActivationPage)
		return true
	case "/manax/deployment/evidence":
		h.requireBrowser(writer, request, h.serveOperatorEvidenceCockpitPage)
		return true
	case "/manax/deployment/maturity":
		h.requireBrowser(writer, request, h.serveOperatorEvidenceMaturityPage)
		return true
	case "/manax/deployment/conformance":
		h.requireBrowser(writer, request, h.serveOperatorConformancePage)
		return true
	case "/manax/deployment/reliability":
		h.requireBrowser(writer, request, h.serveOperatorReliabilityPage)
		return true
	case "/manax/wellness":
		h.requireBrowser(writer, request, h.serveWellnessPage)
		return true
	case "/manax/coverage":
		h.requireBrowser(writer, request, h.serveUICoveragePage)
		return true
	case "/manax/media":
		h.requireBrowser(writer, request, h.serveMediaPage)
		return true
	case "/manax/media/rag":
		h.requireBrowser(writer, request, h.serveMediaRAGPage)
		return true
	case "/manax/comms":
		h.requireBrowser(writer, request, h.serveCommunicationsPage)
		return true
	case "/manax/tickets":
		h.requireBrowser(writer, request, h.serveTicketsPage)
		return true
	case "/manax/people":
		h.requireBrowser(writer, request, h.servePeoplePage)
		return true
	case "/manax/knowledge":
		h.requireBrowser(writer, request, h.serveKnowledgePage)
		return true
	case "/manax/api/logs":
		h.requireAuthenticated(writer, request, h.serveLogsAPI)
		return true
	case "/manax/api/profile":
		h.requireAuthenticated(writer, request, h.serveProfileAPI)
		return true
	case "/manax/api/profile/insights":
		h.requireAuthenticated(writer, request, h.serveProfileInsightsAPI)
		return true
	case "/manax/api/wellness/insights":
		h.requireAuthenticated(writer, request, h.serveWellnessInsightsAPI)
		return true
	case "/manax/api/status":
		h.requireAuthenticated(writer, request, h.serveStatusAPI)
		return true
	case "/manax/api/ui/coverage":
		h.requireAuthenticated(writer, request, h.serveUICoverageAPI)
		return true
	case "/manax/api/deployment/readiness":
		h.requireAuthenticated(writer, request, h.serveDeploymentReadinessAPI)
		return true
	case "/manax/api/deployment/env-checklist":
		h.requireAuthenticated(writer, request, h.serveDeploymentEnvChecklistAPI)
		return true
	case "/manax/api/deployment/execution-plan":
		h.requireAuthenticated(writer, request, h.serveDeploymentExecutionPlanAPI)
		return true
	case "/manax/api/deployment/contract-templates":
		h.requireAuthenticated(writer, request, h.serveDeploymentContractTemplatesAPI)
		return true
	case "/manax/api/deployment/execution-plan.md":
		h.requireAuthenticated(writer, request, h.serveDeploymentExecutionPlanMarkdownAPI)
		return true
	case "/manax/api/deployment/execution-plan/tasks.csv":
		h.requireAuthenticated(writer, request, h.serveDeploymentExecutionPlanTasksCSVAPI)
		return true
	case "/manax/api/deployment/operator-dossier":
		h.requireAuthenticated(writer, request, h.serveOperatorDossierAPI)
		return true
	case "/manax/api/deployment/operator-dossier.md":
		h.requireAuthenticated(writer, request, h.serveOperatorDossierMarkdownAPI)
		return true
	case "/manax/api/deployment/activation-gates":
		h.requireAuthenticated(writer, request, h.serveOperatorActivationAPI)
		return true
	case "/manax/api/deployment/activation-gates.md":
		h.requireAuthenticated(writer, request, h.serveOperatorActivationMarkdownAPI)
		return true
	case "/manax/api/deployment/evidence-cockpit":
		h.requireAuthenticated(writer, request, h.serveOperatorEvidenceCockpitAPI)
		return true
	case "/manax/api/deployment/evidence-cockpit.md":
		h.requireAuthenticated(writer, request, h.serveOperatorEvidenceCockpitMarkdownAPI)
		return true
	case "/manax/api/deployment/evidence-maturity":
		h.requireAuthenticated(writer, request, h.serveOperatorEvidenceMaturityAPI)
		return true
	case "/manax/api/deployment/evidence-maturity.md":
		h.requireAuthenticated(writer, request, h.serveOperatorEvidenceMaturityMarkdownAPI)
		return true
	case "/manax/api/deployment/operator-conformance":
		h.requireAuthenticated(writer, request, h.serveOperatorConformanceAPI)
		return true
	case "/manax/api/deployment/operator-conformance.md":
		h.requireAuthenticated(writer, request, h.serveOperatorConformanceMarkdownAPI)
		return true
	case "/manax/api/deployment/evidence-signature-verification":
		h.requireAuthenticated(writer, request, h.serveEvidenceSignatureVerificationAPI)
		return true
	case "/manax/api/deployment/operator-reliability":
		h.requireAuthenticated(writer, request, h.serveOperatorReliabilityAPI)
		return true
	case "/manax/api/deployment/operator-reliability.md":
		h.requireAuthenticated(writer, request, h.serveOperatorReliabilityMarkdownAPI)
		return true
	case "/manax/api/deployment/evidence-pack-import-gate":
		h.requireAuthenticated(writer, request, h.serveEvidencePackImportGateAPI)
		return true
	case "/manax/api/media/assets":
		h.requireAuthenticated(writer, request, h.serveMediaAssetsAPI)
		return true
	case "/manax/api/media/settings":
		h.requireAuthenticated(writer, request, h.serveMediaSettingsAPI)
		return true
	case "/manax/api/media/voice-readiness":
		h.requireAuthenticated(writer, request, h.serveMediaVoiceReadinessAPI)
		return true
	case "/manax/api/media/extraction-jobs":
		h.requireAuthenticated(writer, request, h.serveMediaExtractionJobsAPI)
		return true
	case "/manax/api/media/rag-index":
		h.requireAuthenticated(writer, request, h.serveMediaRAGIndexAPI)
		return true
	case "/manax/api/media/rag-search":
		h.requireAuthenticated(writer, request, h.serveMediaRAGSearchAPI)
		return true
	case "/manax/api/media/rag-approval":
		h.requireAuthenticated(writer, request, h.serveMediaRAGApprovalAPI)
		return true
	case "/manax/api/media/rag-vectors":
		h.requireAuthenticated(writer, request, h.serveMediaRAGVectorAPI)
		return true
	case "/manax/api/media/extraction-fixtures":
		h.requireAuthenticated(writer, request, h.serveMediaExtractionFixturesAPI)
		return true
	case "/manax/api/media/isolation-readiness":
		h.requireAuthenticated(writer, request, h.serveMediaIsolationReadinessAPI)
		return true
	case "/manax/api/media/audio-fixtures":
		h.requireAuthenticated(writer, request, h.serveMediaAudioFixturesAPI)
		return true
	case "/manax/api/media/document-fixtures":
		h.requireAuthenticated(writer, request, h.serveMediaDocumentFixturesAPI)
		return true
	case "/manax/api/media/rag-embeddings":
		h.requireAuthenticated(writer, request, h.serveMediaRAGEmbeddingAPI)
		return true
	case "/manax/api/comms/gateways":
		h.requireAuthenticated(writer, request, h.serveCommunicationGatewaysAPI)
		return true
	case "/manax/api/comms/dispatch":
		h.requireAuthenticated(writer, request, h.serveCommunicationDispatchAPI)
		return true
	case "/manax/api/comms/archive":
		h.requireAuthenticated(writer, request, h.serveCommunicationArchiveAPI)
		return true
	case "/manax/api/comms/telegram-bridge-policy":
		h.requireAuthenticated(writer, request, h.serveCommunicationBridgePolicyAPI)
		return true
	case "/manax/api/comms/coverage":
		h.requireAuthenticated(writer, request, h.serveCommunicationCoverageAPI)
		return true
	case "/manax/api/comms/telegram-sidecar":
		h.requireAuthenticated(writer, request, h.serveTelegramSidecarAPI)
		return true
	case "/manax/api/plans":
		h.requireAuthenticated(writer, request, h.servePlansAPI)
		return true
	case "/manax/api/forecasts":
		h.requireAuthenticated(writer, request, h.serveForecastsAPI)
		return true
	case "/manax/api/crypto-forecasts":
		h.requireAuthenticated(writer, request, h.serveCryptoForecastsAPI)
		return true
	case "/manax/api/crypto/wallets":
		h.requireAuthenticated(writer, request, h.serveCryptoWalletsAPI)
		return true
	case "/manax/api/crypto/exchanges":
		h.requireAuthenticated(writer, request, h.serveCryptoExchangesAPI)
		return true
	case "/manax/api/crypto/actions":
		h.requireAuthenticated(writer, request, h.serveCryptoActionsAPI)
		return true
	case "/manax/api/crypto/policy":
		h.requireAuthenticated(writer, request, h.serveCryptoPolicyAPI)
		return true
	case "/manax/api/crypto/connectors":
		h.requireAuthenticated(writer, request, h.serveCryptoConnectorsAPI)
		return true
	case "/manax/api/crypto/allowlists":
		h.requireAuthenticated(writer, request, h.serveCryptoAllowlistsAPI)
		return true
	case "/manax/api/crypto/risk-limits":
		h.requireAuthenticated(writer, request, h.serveCryptoRiskLimitsAPI)
		return true
	case "/manax/api/crypto/strategies":
		h.requireAuthenticated(writer, request, h.serveCryptoStrategiesAPI)
		return true
	case "/manax/api/crypto/strategy-applications":
		h.requireAuthenticated(writer, request, h.serveCryptoStrategyApplicationsAPI)
		return true
	case "/manax/api/crypto/secrets":
		h.requireAuthenticated(writer, request, h.serveCryptoSecretsAPI)
		return true
	case "/manax/api/crypto/strategy-events":
		h.requireAuthenticated(writer, request, h.serveCryptoStrategyEventsAPI)
		return true
	case "/manax/api/crypto/secret-hygiene":
		h.requireAuthenticated(writer, request, h.serveCryptoSecretHygieneAPI)
		return true
	case "/manax/api/crypto/live-preflight":
		h.requireAuthenticated(writer, request, h.serveCryptoLivePreflightAPI)
		return true
	case "/manax/api/crypto/live-orders":
		h.requireAuthenticated(writer, request, h.serveCryptoLiveOrdersAPI)
		return true
	case "/manax/api/crypto/live-order-reconciliation":
		h.requireAuthenticated(writer, request, h.serveCryptoLiveOrderReconciliationAPI)
		return true
	case "/manax/api/crypto/auto-trading-kernel":
		h.requireAuthenticated(writer, request, h.serveCryptoAutoTradingKernelAPI)
		return true
	case "/manax/api/crypto/order-intents":
		h.requireAuthenticated(writer, request, h.serveCryptoOrderIntentsAPI)
		return true
	case "/manax/api/crypto/strategy-governance":
		h.requireAuthenticated(writer, request, h.serveCryptoStrategyGovernanceAPI)
		return true
	case "/manax/api/crypto/symbol-metadata":
		h.requireAuthenticated(writer, request, h.serveCryptoSymbolMetadataAPI)
		return true
	case "/manax/api/crypto/conformance":
		h.requireAuthenticated(writer, request, h.serveCryptoConformanceAPI)
		return true
	case "/manax/api/crypto/audit-correlations":
		h.requireAuthenticated(writer, request, h.serveCryptoAuditCorrelationsAPI)
		return true
	case "/manax/api/crypto/auto-trading-simulation":
		h.requireAuthenticated(writer, request, h.serveCryptoAutoTradingSimulationAPI)
		return true
	case "/manax/api/crypto/portfolio-reconciliation":
		h.requireAuthenticated(writer, request, h.serveCryptoPortfolioReconciliationAPI)
		return true
	case "/manax/api/crypto/provider-snapshots":
		h.requireAuthenticated(writer, request, h.serveCryptoProviderSnapshotsAPI)
		return true
	case "/manax/api/crypto/provider-snapshots/pull":
		h.requireAuthenticated(writer, request, h.serveCryptoProviderSnapshotPullAPI)
		return true
	case "/manax/api/crypto/provider-pnl-attribution":
		h.requireAuthenticated(writer, request, h.serveCryptoProviderPnLAttributionAPI)
		return true
	case "/manax/api/crypto/provider-fixtures":
		h.requireAuthenticated(writer, request, h.serveCryptoProviderFixturesAPI)
		return true
	case "/manax/api/crypto/live-readiness":
		h.requireAuthenticated(writer, request, h.serveCryptoLiveReadinessAPI)
		return true
	case "/manax/api/crypto/pnl-cost-basis":
		h.requireAuthenticated(writer, request, h.serveCryptoPnLCostBasisAPI)
		return true
	case "/manax/api/crypto/provider-fixture-contracts":
		h.requireAuthenticated(writer, request, h.serveCryptoProviderFixtureContractsAPI)
		return true
	case "/manax/api/crypto/sandbox-probe":
		h.requireAuthenticated(writer, request, h.serveCryptoSandboxProbeAPI)
		return true
	case "/manax/api/crypto/readiness-wizard":
		h.requireAuthenticated(writer, request, h.serveCryptoReadinessWizardAPI)
		return true
	case "/manax/api/crypto/portfolio-cashflows":
		h.requireAuthenticated(writer, request, h.serveCryptoPortfolioCashFlowsAPI)
		return true
	case "/manax/api/crypto/portfolio-ledger-reconciliation":
		h.requireAuthenticated(writer, request, h.serveCryptoPortfolioLedgerReconciliationAPI)
		return true
	case "/manax/api/crypto/wallet-simulation":
		h.requireAuthenticated(writer, request, h.serveCryptoWalletSimulationAPI)
		return true
	case "/manax/api/finance/payment-services":
		h.requireAuthenticated(writer, request, h.servePaymentServicesAPI)
		return true
	case "/manax/api/finance/operations":
		h.requireAuthenticated(writer, request, h.serveFinancialOperationsAPI)
		return true
	case "/manax/api/finance/export":
		h.requireAuthenticated(writer, request, h.serveFinancialExportAPI)
		return true
	case "/manax/api/finance/provider-execution-plan":
		h.requireAuthenticated(writer, request, h.servePaymentProviderExecutionPlanAPI)
		return true
	case "/manax/api/finance/operation-drilldown":
		h.requireAuthenticated(writer, request, h.serveFinancialOperationDrilldownAPI)
		return true
	case "/manax/api/live/adapter-contracts":
		h.requireAuthenticated(writer, request, h.serveLiveAdapterContractsAPI)
		return true
	case "/manax/api/live/external-handoff":
		h.requireAuthenticated(writer, request, h.serveLiveExternalHandoffAPI)
		return true
	case "/manax/api/live/direct-providers":
		h.requireAuthenticated(writer, request, h.serveLiveDirectProvidersAPI)
		return true
	case "/manax/api/live/direct-dispatch":
		h.requireAuthenticated(writer, request, h.serveLiveDirectDispatchAPI)
		return true
	case "/manax/api/live/capability-matrix":
		h.requireAuthenticated(writer, request, h.serveLiveCapabilityMatrixAPI)
		return true
	case "/manax/api/live/recorded-fixtures":
		h.requireAuthenticated(writer, request, h.serveProviderRecordedFixturesAPI)
		return true
	case "/manax/api/live/redacted-fixture-upload":
		h.requireAuthenticated(writer, request, h.serveRedactedFixtureUploadAPI)
		return true
	case "/manax/api/live/lifecycle-events":
		h.requireAuthenticated(writer, request, h.serveProviderLifecycleEventsAPI)
		return true
	case "/manax/api/live/wallet-broadcast-policies":
		h.requireAuthenticated(writer, request, h.serveWalletBroadcastPoliciesAPI)
		return true
	case "/manax/api/live/fixture-gaps":
		h.requireAuthenticated(writer, request, h.serveProviderFixtureGapAPI)
		return true
	case "/manax/api/live/webhook-verify":
		h.requireAuthenticated(writer, request, h.serveProviderWebhookVerificationAPI)
		return true
	case "/manax/api/live/wallet-bridge":
		h.requireAuthenticated(writer, request, h.serveWalletBridgeDispatchAPI)
		return true
	case "/manax/api/live/fixture-capture-runs":
		h.requireAuthenticated(writer, request, h.serveProviderFixtureCaptureRunAPI)
		return true
	case "/manax/api/live/webhook-verifier-profiles":
		h.requireAuthenticated(writer, request, h.serveWebhookVerifierBridgeProfilesAPI)
		return true
	case "/manax/api/live/webhook-verifier-bridge":
		h.requireAuthenticated(writer, request, h.serveWebhookVerifierBridgeAPI)
		return true
	case "/manax/api/live/walletconnect-chain-policies":
		h.requireAuthenticated(writer, request, h.serveWalletConnectChainPoliciesAPI)
		return true
	case "/manax/api/crypto/opening-balances":
		h.requireAuthenticated(writer, request, h.serveCryptoOpeningBalancesAPI)
		return true
	case "/manax/api/crypto/tax-lot-export":
		h.requireAuthenticated(writer, request, h.serveCryptoTaxLotExportAPI)
		return true
	case "/manax/api/crypto/tax-lot-export-profile":
		h.requireAuthenticated(writer, request, h.serveTaxLotProfileExportAPI)
		return true
	case "/manax/api/crypto/tax-profiles":
		h.requireAuthenticated(writer, request, h.serveTaxExportProfilesAPI)
		return true
	case "/manax/api/crypto/tax-adapter-profiles":
		h.requireAuthenticated(writer, request, h.serveTaxAdapterProfilesAPI)
		return true
	case "/manax/api/comms/sidecar-driver":
		h.requireAuthenticated(writer, request, h.serveCommunicationSidecarDriverAPI)
		return true
	case "/manax/api/comms/capability-audit":
		h.requireAuthenticated(writer, request, h.serveCommunicationCapabilityAuditAPI)
		return true
	case "/manax/api/tickets":
		h.requireAuthenticated(writer, request, h.serveTicketsAPI)
		return true
	case "/manax/api/people":
		h.requireAuthenticated(writer, request, h.servePeopleAPI)
		return true
	case "/manax/api/people/review":
		h.requireAuthenticated(writer, request, h.servePeopleReviewAPI)
		return true
	case "/manax/api/people/duplicates":
		h.requireAuthenticated(writer, request, h.servePeopleDuplicatesAPI)
		return true
	case "/manax/api/people/merge":
		h.requireAuthenticated(writer, request, h.servePeopleMergeAPI)
		return true
	case "/manax/api/people/merge/resolve":
		h.requireAuthenticated(writer, request, h.servePeopleMergeResolveAPI)
		return true
	case "/manax/api/people/merge/plan":
		h.requireAuthenticated(writer, request, h.servePeopleMergePlanAPI)
		return true
	case "/manax/api/people/retention":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionAPI)
		return true
	case "/manax/api/people/retention/presets":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionPresetsAPI)
		return true
	case "/manax/api/people/retention/bulk":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionBulkAPI)
		return true
	case "/manax/api/people/retention/calendar":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionCalendarAPI)
		return true
	case "/manax/api/people/retention/review":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionReviewAPI)
		return true
	case "/manax/api/people/retention/policy":
		h.requireAuthenticated(writer, request, h.servePeopleRetentionPolicyAPI)
		return true
	case "/manax/api/people/provenance":
		h.requireAuthenticated(writer, request, h.servePeopleProvenanceAPI)
		return true
	case "/manax/api/people/reminders.ics":
		h.requireAuthenticated(writer, request, h.servePeopleRemindersICS)
		return true
	case "/manax/api/people/calendar":
		h.requireAuthenticated(writer, request, h.servePeopleCalendarAPI)
		return true
	case "/manax/api/people/linking-eval":
		h.requireAuthenticated(writer, request, h.servePeopleLinkingEvalAPI)
		return true
	case "/manax/api/people/linking-eval/gate":
		h.requireAuthenticated(writer, request, h.servePeopleLinkingEvalGateAPI)
		return true
	case "/manax/api/people/linking-eval/fixture":
		h.requireAuthenticated(writer, request, h.servePeopleLinkingEvalFixtureAPI)
		return true
	case "/manax/api/people/linking-corpus":
		h.requireAuthenticated(writer, request, h.servePeopleLinkingCorpusAPI)
		return true
	case "/manax/api/people/linking-annotations":
		h.requireAuthenticated(writer, request, h.servePeopleLinkingAnnotationsAPI)
		return true
	case "/manax/api/people/annotation-protocol":
		h.requireAuthenticated(writer, request, h.servePeopleAnnotationProtocolAPI)
		return true
	case "/manax/api/people/annotation-queue":
		h.requireAuthenticated(writer, request, h.servePeopleAnnotationQueueAPI)
		return true
	case "/manax/api/people/privacy-audit":
		h.requireAuthenticated(writer, request, h.servePeoplePrivacyAuditAPI)
		return true
	case "/manax/api/people/privacy-audit/export":
		h.requireAuthenticated(writer, request, h.servePeoplePrivacyAuditExportAPI)
		return true
	case "/manax/api/people/ontology":
		h.requireAuthenticated(writer, request, h.servePeopleOntologyAPI)
		return true
	case "/manax/api/people/dossier":
		h.requireAuthenticated(writer, request, h.servePeopleDossierAPI)
		return true
	case "/manax/api/people/dossier/readiness":
		h.requireAuthenticated(writer, request, h.servePeopleDossierReadinessAPI)
		return true
	case "/manax/api/people/dossier/quality":
		h.requireAuthenticated(writer, request, h.servePeopleDossierQualityAPI)
		return true
	case "/manax/api/people/dossier/claim-review":
		h.requireAuthenticated(writer, request, h.servePeopleClaimReviewAPI)
		return true
	case "/manax/api/people/dossier/claim-review/validate":
		h.requireAuthenticated(writer, request, h.servePeopleClaimValidationAPI)
		return true
	case "/manax/api/people/dossier/claim-review/bulk":
		h.requireAuthenticated(writer, request, h.servePeopleClaimBulkReviewAPI)
		return true
	case "/manax/api/people/facts":
		h.requireAuthenticated(writer, request, h.servePeopleFactsAPI)
		return true
	case "/manax/api/people/provider-actions":
		h.requireAuthenticated(writer, request, h.servePeopleProviderActionsAPI)
		return true
	case "/manax/api/people/migration":
		h.requireAuthenticated(writer, request, h.servePeopleMigrationAPI)
		return true
	case "/manax/api/people/ontology-schema":
		h.requireAuthenticated(writer, request, h.servePeopleOntologySchemaAPI)
		return true
	case "/manax/api/people/calendar-adapter":
		h.requireAuthenticated(writer, request, h.servePeopleCalendarAdapterAPI)
		return true
	case "/manax/api/knowledge":
		h.requireAuthenticated(writer, request, h.serveKnowledgeAPI)
		return true
	case "/manax/api/knowledge/search":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSearchAPI)
		return true
	case "/manax/api/knowledge/search-plan":
		h.requireAuthenticated(writer, request, h.serveKnowledgeGuidedSearchAPI)
		return true
	case "/manax/api/knowledge/quality":
		h.requireAuthenticated(writer, request, h.serveKnowledgeQualityAPI)
		return true
	case "/manax/api/knowledge/backend-plan":
		h.requireAuthenticated(writer, request, h.serveKnowledgeBackendPlanAPI)
		return true
	case "/manax/api/knowledge/migration-matrix":
		h.requireAuthenticated(writer, request, h.serveKnowledgeMigrationMatrixAPI)
		return true
	case "/manax/api/knowledge/benchmark":
		h.requireAuthenticated(writer, request, h.serveKnowledgeBenchmarkAPI)
		return true
	case "/manax/api/knowledge/kuzu/benchmark":
		h.requireAuthenticated(writer, request, h.serveKnowledgeKuzuBenchmarkAPI)
		return true
	case "/manax/api/quality/export":
		h.requireAuthenticated(writer, request, h.serveQualityExportAPI)
		return true
	case "/manax/api/quality/trust-roots":
		h.requireAuthenticated(writer, request, h.serveQualityTrustRootsAPI)
		return true
	case "/manax/api/quality/trust-roots/registry":
		h.requireAuthenticated(writer, request, h.serveQualityTrustRootRegistryAPI)
		return true
	case "/manax/api/knowledge/export":
		h.requireAuthenticated(writer, request, h.serveKnowledgeExportAPI)
		return true
	case "/manax/api/knowledge/import":
		h.requireAuthenticated(writer, request, h.serveKnowledgeImportAPI)
		return true
	case "/manax/api/knowledge/kuzu":
		h.requireAuthenticated(writer, request, h.serveKnowledgeKuzuAPI)
		return true
	case "/manax/api/knowledge/kuzu/query":
		h.requireAuthenticated(writer, request, h.serveKnowledgeKuzuQueryAPI)
		return true
	case "/manax/api/knowledge/kuzu/install":
		h.requireAuthenticated(writer, request, h.serveKnowledgeKuzuInstallAPI)
		return true
	case "/manax/api/knowledge/kuzu/smoke":
		h.requireAuthenticated(writer, request, h.serveKnowledgeKuzuSmokeAPI)
		return true
	case "/manax/api/knowledge/layout":
		h.requireAuthenticated(writer, request, h.serveKnowledgeLayoutAPI)
		return true
	case "/manax/api/knowledge/projection":
		h.requireAuthenticated(writer, request, h.serveKnowledgeProjectionAPI)
		return true
	case "/manax/api/knowledge/projection/drilldown":
		h.requireAuthenticated(writer, request, h.serveKnowledgeProjectionDrillDownAPI)
		return true
	case "/manax/api/knowledge/projection/overlay":
		h.requireAuthenticated(writer, request, h.serveKnowledgeProjectionOverlayAPI)
		return true
	case "/manax/api/knowledge/corrections":
		h.requireAuthenticated(writer, request, h.serveKnowledgeCorrectionsAPI)
		return true
	case "/manax/api/knowledge/effective-view":
		h.requireAuthenticated(writer, request, h.serveKnowledgeEffectiveViewAPI)
		return true
	case "/manax/api/knowledge/source-backlinks":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceBacklinksAPI)
		return true
	case "/manax/api/knowledge/source-edit-handoff":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditHandoffAPI)
		return true
	case "/manax/api/knowledge/source-edit-impact-queue":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditImpactQueueAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-dashboard":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewDashboardAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-drilldown":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewDrilldownAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-audit-export":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewAuditExportAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-audit-replay":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewAuditReplayAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-baselines":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewBaselinesAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-baseline-policy":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewBaselinePolicyAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-ci-gate":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewCIGateAPI)
		return true
	case "/manax/api/knowledge/source-edit-review-override-review":
		h.requireAuthenticated(writer, request, h.serveKnowledgeSourceEditReviewOverrideReviewAPI)
		return true
	case "/manax/api/knowledge/views":
		h.requireAuthenticated(writer, request, h.serveKnowledgeViewsAPI)
		return true
	case "/manax/api/forecasting":
		h.requireAuthenticated(writer, request, h.serveForecastingAPI)
		return true
	case "/manax/api/forecasting/presets":
		h.requireAuthenticated(writer, request, h.serveForecastingPresetsAPI)
		return true
	case "/manax/api/forecasting/outcomes":
		h.requireAuthenticated(writer, request, h.serveForecastingOutcomesAPI)
		return true
	case "/manax/api/forecasting/entities":
		h.requireAuthenticated(writer, request, h.serveForecastingEntitiesAPI)
		return true
	case "/manax/api/forecasting/structured-feed/preview":
		h.requireAuthenticated(writer, request, h.serveStructuredFeedPreviewAPI)
		return true
	case "/manax/api/forecasting/structured-feed/history":
		h.requireAuthenticated(writer, request, h.serveStructuredFeedHistoryAPI)
		return true
	case "/manifest.webmanifest":
		h.serveManifest(writer, request)
		return true
	case "/sw.js":
		h.serveServiceWorker(writer, request)
		return true
	case "/manax/app.js":
		h.serveAppJS(writer, request)
		return true
	case "/manax/crypto.js":
		h.serveCryptoJS(writer, request)
		return true
	case "/manax/icon.svg":
		h.serveIcon(writer, request)
		return true
	case "/manax/offline":
		h.serveOffline(writer, request)
		return true
	}
	return false
}

// requireBrowser redirects unauthenticated browsers to the sign-in page.
func (h Handler) requireBrowser(writer http.ResponseWriter, request *http.Request, next func(http.ResponseWriter, *http.Request)) {
	if h.auth.AuthenticateRequest(request).Authenticated {
		next(writer, request)
		return
	}
	h.redirectToSignIn(writer, request)
}

// requireAuthenticated returns JSON 401 for unauthenticated control-plane API calls.
func (h Handler) requireAuthenticated(writer http.ResponseWriter, request *http.Request, next func(http.ResponseWriter, *http.Request)) {
	now := time.Now()
	rateKey := authAttemptKey(request, "api:"+request.URL.Path)
	if decision := h.auth.RateLimit(rateKey, now); decision.Limited {
		writer.Header().Set("Retry-After", strconv.Itoa(int(decision.RetryAfter.Seconds()+1)))
		writeJSON(writer, http.StatusTooManyRequests, map[string]any{"error": "rate_limited"})
		return
	}
	result := h.auth.AuthenticateRequest(request)
	if result.Authenticated {
		if !h.auth.UnsafeCookieRequestAllowed(request, result) {
			writeJSON(writer, http.StatusForbidden, map[string]any{"error": "same_origin_required"})
			return
		}
		h.auth.RecordSuccess(rateKey)
		next(writer, request)
		return
	}
	h.auth.RecordFailure(rateKey, now)
	writeJSON(writer, http.StatusUnauthorized, map[string]any{"error": "authentication_required"})
}

// serveSignIn renders the login form or accepts a username/password sign-in POST.
func (h Handler) serveSignIn(writer http.ResponseWriter, request *http.Request) {
	if request.Method == http.MethodGet || request.Method == http.MethodHead {
		h.writeHTML(writer, signInTemplate, map[string]any{"Title": h.cfg.PWA.AppName, "LoginPath": h.cfg.Auth.LoginPath})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := request.ParseForm(); err != nil {
		h.writeHTMLStatus(writer, http.StatusBadRequest, signInTemplate, map[string]any{"Title": h.cfg.PWA.AppName, "LoginPath": h.cfg.Auth.LoginPath, "Error": "Invalid form body."})
		return
	}
	username := strings.TrimSpace(request.Form.Get("username"))
	password := request.Form.Get("password")
	now := time.Now()
	rateKey := authAttemptKey(request, username)
	if decision := h.auth.RateLimit(rateKey, now); decision.Limited {
		writer.Header().Set("Retry-After", strconv.Itoa(int(decision.RetryAfter.Seconds()+1)))
		h.writeHTMLStatus(writer, http.StatusTooManyRequests, signInTemplate, map[string]any{"Title": h.cfg.PWA.AppName, "LoginPath": h.cfg.Auth.LoginPath, "Error": "Too many failed sign-in attempts. Wait before retrying."})
		return
	}
	if username != h.cfg.Auth.Username || !h.auth.ValidAPIKey(password) {
		h.auth.RecordFailure(rateKey, now)
		h.writeHTMLStatus(writer, http.StatusUnauthorized, signInTemplate, map[string]any{"Title": h.cfg.PWA.AppName, "LoginPath": h.cfg.Auth.LoginPath, "Error": "Invalid username or token."})
		return
	}
	h.auth.RecordSuccess(rateKey)
	cookie, err := h.auth.IssueSessionCookie(now)
	if err != nil {
		http.Error(writer, "session could not be created", http.StatusInternalServerError)
		return
	}
	http.SetCookie(writer, cookie)
	http.Redirect(writer, request, "/manax", http.StatusSeeOther)
}

// serveSignOut clears the local Manax browser session and redirects to sign-in.
func (h Handler) serveSignOut(writer http.ResponseWriter, request *http.Request) {
	http.SetCookie(writer, h.auth.ClearSessionCookie())
	http.Redirect(writer, request, h.cfg.Auth.LoginPath, http.StatusSeeOther)
}

// serveDashboardPage renders the authenticated Manax control-plane landing page.
func (h Handler) serveDashboardPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, dashboardTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveLogsPage renders the log viewer shell; data is loaded through /manax/api/logs.
func (h Handler) serveLogsPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, logsTemplate, map[string]any{"Title": h.cfg.PWA.AppName, "LogsPath": h.cfg.Auth.LogsPath})
}

// serveProfilePage renders the interaction profile viewer shell; data is loaded through /manax/api/profile.
func (h Handler) serveProfilePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, profileTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveLogsAPI returns a bounded tail of audit JSONL events for authenticated users.
func (h Handler) serveLogsAPI(writer http.ResponseWriter, request *http.Request) {
	limit := h.cfg.Auth.MaxLogEvents
	if raw := request.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= h.cfg.Auth.MaxLogEvents {
			limit = parsed
		}
	}
	events, err := TailJSONLines(h.cfg.Audit.LogFile, limit)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	filtered := FilterLogEvents(events, LogFilter{
		Severity:   strings.TrimSpace(request.URL.Query().Get("severity")),
		Category:   strings.TrimSpace(request.URL.Query().Get("category")),
		Type:       strings.TrimSpace(request.URL.Query().Get("type")),
		Actor:      strings.TrimSpace(request.URL.Query().Get("actor")),
		RouteGroup: strings.TrimSpace(request.URL.Query().Get("route_group")),
		Search:     strings.TrimSpace(request.URL.Query().Get("q")),
	})
	writeJSON(writer, http.StatusOK, map[string]any{"events": filtered, "limit": limit, "source": h.cfg.Audit.LogFile, "returned": len(filtered), "available": len(events), "summary": SummarizeLogEvents(filtered), "timeline": SummarizeLogTimeline(filtered), "forensics": SummarizeLogForensics(filtered), "triage": SummarizeLogTriage(filtered), "retention": map[string]any{"max_log_file_bytes": h.cfg.Audit.MaxLogFileBytes, "max_log_backups": h.cfg.Audit.MaxLogBackups}})
}

// servePlansPage renders the local plan/TODO/backlog board shell.
func (h Handler) servePlansPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, plansTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveForecastsPage renders the explicit forecast registry shell.
func (h Handler) serveForecastsPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, forecastsTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveCryptoPage renders the crypto-specific market forecast dashboard shell.
func (h Handler) serveCryptoPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, cryptoTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveTicketsPage renders the ticket, transport, and local event search workspace shell.
func (h Handler) serveTicketsPage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, ticketsTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// servePeoplePage renders the structured people, contacts, dates, and preferences workspace shell.
func (h Handler) servePeoplePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, peopleTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// serveKnowledgePage renders the local knowledge graph workspace shell.
func (h Handler) serveKnowledgePage(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, knowledgeTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// servePlansAPI exposes authenticated CRUD operations for local plan items.
func (h Handler) servePlansAPI(writer http.ResponseWriter, request *http.Request) {
	if h.assistantStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "assistant_workspace_disabled"})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.assistantStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		insights := assistant.BuildInsights(workspace, time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"plans": workspace.Plans, "workspace": workspaceSummary(workspace), "insights": insights, "plan_insights": insights.PlanInsights})
	case http.MethodPost, http.MethodPut:
		var item assistant.PlanItem
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&item); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_plan_json"})
			return
		}
		stored, err := h.assistantStore.UpsertPlan(item)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "assistant_plan_upsert", http.StatusOK, "plan_id="+stored.ID+" state="+string(stored.State))
		writeJSON(writer, http.StatusOK, map[string]any{"plan": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.assistantStore.DeletePlan(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "assistant_plan_delete", http.StatusOK, "plan_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveForecastsAPI exposes authenticated CRUD operations for explicit forecast records.
func (h Handler) serveForecastsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.assistantStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "assistant_workspace_disabled"})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.assistantStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		insights := assistant.BuildInsights(workspace, time.Now().UTC())
		writeJSON(writer, http.StatusOK, map[string]any{"forecasts": workspace.Forecasts, "workspace": workspaceSummary(workspace), "insights": insights, "forecast_insights": insights.ForecastInsights})
	case http.MethodPost, http.MethodPut:
		var item assistant.ForecastItem
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&item); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_forecast_json"})
			return
		}
		stored, err := h.assistantStore.UpsertForecast(item)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "assistant_forecast_upsert", http.StatusOK, "forecast_id="+stored.ID+" state="+string(stored.State)+" confidence="+strconvFormat(stored.Confidence))
		writeJSON(writer, http.StatusOK, map[string]any{"forecast": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.assistantStore.DeleteForecast(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "assistant_forecast_delete", http.StatusOK, "forecast_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveCryptoForecastsAPI returns only crypto, derivatives, on-chain, social-volume, and developer-activity forecasts.
func (h Handler) serveCryptoForecastsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.assistantStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "assistant_workspace_disabled"})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.assistantStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	insights := assistant.BuildInsights(workspace, time.Now().UTC())
	filtered := filterCryptoForecasts(workspace.Forecasts)
	writeJSON(writer, http.StatusOK, map[string]any{
		"forecasts":         filtered,
		"forecast_insights": filterForecastInsights(insights.ForecastInsights, filtered),
		"summary":           summarizeCryptoForecasts(filtered),
		"workspace":         workspaceSummary(workspace),
	})
}

// serveTicketsAPI exposes authenticated CRUD operations for ticket, transport, and event search intents.
func (h Handler) serveTicketsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.ticketStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "ticket_workspace_disabled", "init_error": h.ticketStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.ticketStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"tickets": workspace.Requests, "workspace": workspace.Summary(), "file": h.cfg.Ticketing.WorkspaceFile})
	case http.MethodPost, http.MethodPut:
		var item tickets.SearchRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&item); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_ticket_request_json"})
			return
		}
		stored, err := h.ticketStore.Upsert(item)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "ticket_search_upsert", http.StatusOK, "ticket_id="+stored.ID+" category="+string(stored.Category)+" links="+strconv.Itoa(len(stored.ProviderLinks)))
		writeJSON(writer, http.StatusOK, map[string]any{"ticket": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.ticketStore.Delete(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "ticket_search_delete", http.StatusOK, "ticket_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleAPI exposes authenticated CRUD operations for structured people-memory records.
func (h Handler) servePeopleAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.peopleStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"people": workspace.Records, "workspace": workspace.Summary(), "file": h.cfg.PersonalMemory.WorkspaceFile, "extraction": map[string]any{"enabled": h.cfg.PersonalMemory.AutoExtractFromConversations, "min_confidence": h.cfg.PersonalMemory.MinExtractionConfidence}})
	case http.MethodPost, http.MethodPut:
		var record people.PersonRecord
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&record); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_person_json"})
			return
		}
		stored, err := h.peopleStore.Upsert(record)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		graphSummary := h.rebuildGraphFromPeople()
		h.emit(request, "people_record_upsert", http.StatusOK, "person_id="+stored.ID+" status="+stored.VerificationStatus)
		writeJSON(writer, http.StatusOK, map[string]any{"person": stored, "graph": graphSummary})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.peopleStore.Delete(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		graphSummary := h.rebuildGraphFromPeople()
		h.emit(request, "people_record_delete", http.StatusOK, "person_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted, "graph": graphSummary})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleReviewAPI records an explicit verification decision for one people-memory entity.
func (h Handler) servePeopleReviewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_people_review_json"})
		return
	}
	stored, err := h.peopleStore.Review(body.ID, body.Status, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_record_review", http.StatusOK, "person_id="+stored.ID+" status="+stored.VerificationStatus)
	writeJSON(writer, http.StatusOK, map[string]any{"person": stored, "graph": graphSummary})
}

// servePeopleDuplicatesAPI returns likely duplicate entity records for explicit operator review.
func (h Handler) servePeopleDuplicatesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	limit := 50
	if raw := request.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			limit = parsed
		}
	}
	items, err := h.peopleStore.DuplicateCandidates(limit)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"duplicates": items, "count": len(items)})
}

// servePeopleMergeAPI merges explicitly selected duplicate entity records into a primary record.
func (h Handler) servePeopleMergeAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		PrimaryID    string   `json:"primary_id"`
		DuplicateIDs []string `json:"duplicate_ids"`
		Note         string   `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_people_merge_json"})
		return
	}
	stored, err := h.peopleStore.Merge(body.PrimaryID, body.DuplicateIDs, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_record_merge", http.StatusOK, "person_id="+stored.ID+" duplicates="+strconv.Itoa(len(body.DuplicateIDs)))
	writeJSON(writer, http.StatusOK, map[string]any{"person": stored, "graph": graphSummary})
}

// servePeopleMergeResolveAPI merges duplicates while applying explicit operator field choices.
func (h Handler) servePeopleMergeResolveAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		PrimaryID    string            `json:"primary_id"`
		DuplicateIDs []string          `json:"duplicate_ids"`
		FieldValues  map[string]string `json:"field_values"`
		Note         string            `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_people_merge_resolve_json"})
		return
	}
	stored, plan, err := h.peopleStore.MergeWithDecisions(body.PrimaryID, body.DuplicateIDs, people.MergeDecisionSet{FieldValues: body.FieldValues}, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_record_merge_resolved", http.StatusOK, "person_id="+stored.ID+" decisions="+strconv.Itoa(len(body.FieldValues)))
	writeJSON(writer, http.StatusOK, map[string]any{"person": stored, "plan": plan, "graph": graphSummary})
}

// servePeopleMergePlanAPI returns a field-level impact preview for a duplicate merge.
func (h Handler) servePeopleMergePlanAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body := struct {
		PrimaryID    string   `json:"primary_id"`
		DuplicateIDs []string `json:"duplicate_ids"`
	}{PrimaryID: request.URL.Query().Get("primary_id")}
	if raw := request.URL.Query().Get("duplicate_ids"); raw != "" {
		body.DuplicateIDs = strings.Split(raw, ",")
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_people_merge_plan_json"})
			return
		}
	}
	plan, err := h.peopleStore.MergePlan(body.PrimaryID, body.DuplicateIDs)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"plan": plan})
}

// servePeopleRetentionAPI returns or applies the field-level retention governance queue.
func (h Handler) servePeopleRetentionAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		report, err := h.peopleStore.RetentionReport(time.Now().UTC())
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"retention": report})
	case http.MethodPost:
		var body struct {
			Apply bool   `json:"apply"`
			Note  string `json:"note"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_people_retention_json"})
			return
		}
		if !body.Apply {
			report, err := h.peopleStore.RetentionReport(time.Now().UTC())
			if err != nil {
				writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"retention": report})
			return
		}
		report, err := h.peopleStore.ApplyRetentionSweep(time.Now().UTC(), "manax_webui", body.Note)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		graphSummary := h.rebuildGraphFromPeople()
		h.emit(request, "people_retention_sweep", http.StatusOK, "changed_records="+strconv.Itoa(report.ChangedRecords)+" erased_fields="+strconv.Itoa(report.ErasedFields))
		writeJSON(writer, http.StatusOK, map[string]any{"retention": report, "graph": graphSummary})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleRetentionPresetsAPI returns reusable retention policy presets for the structured UI.
func (h Handler) servePeopleRetentionPresetsAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"presets": people.DefaultRetentionPolicyPresets()})
}

// servePeopleRetentionBulkAPI applies a non-destructive bulk retention metadata decision.
func (h Handler) servePeopleRetentionBulkAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Decision people.RetentionBulkDecision `json:"decision"`
		Note     string                       `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_retention_bulk_json"})
		return
	}
	result, err := h.peopleStore.ApplyRetentionBulkDecision(body.Decision, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_retention_bulk_update", http.StatusOK, "records="+strconv.Itoa(result.UpdatedRecords)+" fields="+strconv.Itoa(result.UpdatedFields))
	writeJSON(writer, http.StatusOK, map[string]any{"result": result, "workspace": result.Workspace.Summary(), "people": result.Workspace.Records, "graph": graphSummary})
}

// servePeopleRetentionPolicyAPI edits retention labels without erasing any data.
func (h Handler) servePeopleRetentionPolicyAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost && request.Method != http.MethodPut {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Updates []people.RetentionPolicyUpdate `json:"updates"`
		Note    string                         `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_retention_policy_json"})
		return
	}
	workspace, err := h.peopleStore.UpdateRetentionPolicies(body.Updates, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_retention_policy_update", http.StatusOK, "updates="+strconv.Itoa(len(body.Updates)))
	writeJSON(writer, http.StatusOK, map[string]any{"workspace": workspace.Summary(), "people": workspace.Records, "graph": graphSummary})
}

// servePeopleProvenanceAPI returns an advisory evidence-vs-record diff for one entity.
func (h Handler) servePeopleProvenanceAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	diff, err := h.peopleStore.ProvenanceDiff(request.URL.Query().Get("id"))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"provenance": diff})
}

// servePeopleRemindersICS exports explicitly confirmed birthday reminders as a local iCalendar document.
func (h Handler) servePeopleRemindersICS(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	data := people.ExportConfirmedBirthdayRemindersICS(workspace, "-//Manax//AgentStack Confirmed Birthday Reminders//EN")
	if request.URL.Query().Get("unconfirmed") == "1" {
		data = people.ExportBirthdayRemindersICS(workspace, "-//Manax//AgentStack Verified Birthday Reminders//EN")
	}
	writer.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-confirmed-birthdays.ics")
	_, _ = writer.Write([]byte(data))
}

// servePeopleCalendarAPI exposes explicit local calendar-reminder confirmations and reversals.
func (h Handler) servePeopleCalendarAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_workspace_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		actions, err := h.peopleStore.CalendarActions()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"actions": actions, "count": len(actions)})
	case http.MethodPost:
		var body people.CalendarActionRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_calendar_action_json"})
			return
		}
		body.Actor = "manax_webui"
		switch strings.TrimSpace(body.Action) {
		case "confirm_birthday_reminder", people.CalendarActionCreateBirthdayReminder:
			action, err := h.peopleStore.ConfirmBirthdayReminder(body.PersonID, body.Date, body.Actor, body.Note)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "people_calendar_confirm", http.StatusOK, "action_id="+action.ID+" person_id="+action.PersonID)
			writeJSON(writer, http.StatusOK, map[string]any{"action": action})
		case people.CalendarActionRevokeBirthdayReminder:
			action, err := h.peopleStore.RevokeCalendarAction(body.ActionID, body.Actor, body.Note)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "people_calendar_revoke", http.StatusOK, "action_id="+action.ID)
			writeJSON(writer, http.StatusOK, map[string]any{"action": action})
		default:
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_calendar_action"})
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleLinkingEvalAPI evaluates duplicate-linking quality on a labeled operator-supplied pair corpus.
func (h Handler) servePeopleLinkingEvalAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Cases            []people.EntityLinkEvaluationCase `json:"cases"`
		Threshold        float64                           `json:"threshold"`
		FalseMergeBudget float64                           `json:"false_merge_budget"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_entity_linking_eval_json"})
		return
	}
	result := people.EvaluateEntityLinking(body.Cases, body.Threshold, body.FalseMergeBudget)
	h.emit(request, "people_entity_linking_eval", http.StatusOK, "cases="+strconv.Itoa(result.Total)+" false_merge_rate="+strconvFormat(result.FalseMergeRate))
	writeJSON(writer, http.StatusOK, map[string]any{"evaluation": result})
}

// servePeopleLinkingEvalGateAPI applies CI-style thresholds to a labeled entity-linking evaluation payload.
func (h Handler) servePeopleLinkingEvalGateAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Cases            []people.EntityLinkEvaluationCase `json:"cases"`
		Threshold        float64                           `json:"threshold"`
		FalseMergeBudget float64                           `json:"false_merge_budget"`
		Gate             people.EntityLinkGateThresholds   `json:"gate"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_entity_linking_gate_json"})
		return
	}
	result := people.EvaluateEntityLinkingGate(body.Cases, body.Threshold, body.FalseMergeBudget, body.Gate)
	status := http.StatusOK
	if !result.Passed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "people_entity_linking_gate", status, "passed="+strconv.FormatBool(result.Passed)+" cases="+strconv.Itoa(result.Evaluation.Total))
	writeJSON(writer, status, map[string]any{"gate": result})
}

// serveKnowledgeAPI exposes the local graph projection and rebuild operation.
func (h Handler) serveKnowledgeAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"graph": workspace, "summary": workspace.Summary(), "file": h.cfg.KnowledgeGraph.GraphFile, "engine": h.cfg.KnowledgeGraph.Engine})
	case http.MethodPost:
		summary := h.rebuildGraphFromPeople()
		if errText, _ := summary["error"].(string); errText != "" {
			writeJSON(writer, http.StatusInternalServerError, summary)
			return
		}
		h.emit(request, "knowledge_graph_rebuild", http.StatusOK, "nodes="+strconv.Itoa(intFromAny(summary["nodes"]))+" edges="+strconv.Itoa(intFromAny(summary["edges"])))
		writeJSON(writer, http.StatusOK, summary)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSearchAPI exposes full-text, typed, and neighborhood graph search for the PWA.
func (h Handler) serveKnowledgeSearchAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := knowledgegraph.SearchQuery{
		Text:      strings.TrimSpace(request.URL.Query().Get("q")),
		Kind:      strings.TrimSpace(request.URL.Query().Get("kind")),
		Predicate: strings.TrimSpace(request.URL.Query().Get("predicate")),
		NodeID:    strings.TrimSpace(request.URL.Query().Get("node_id")),
	}
	if raw := request.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			query.Limit = parsed
		}
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&query); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_knowledge_search_json"})
			return
		}
	}
	result, err := h.graphStore.Search(query)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_search", http.StatusOK, "nodes="+strconv.Itoa(len(result.Nodes))+" edges="+strconv.Itoa(len(result.Edges)))
	writeJSON(writer, http.StatusOK, result)
}

// serveKnowledgeExportAPI exports the graph in JSON, JSONL, GraphML, or Cypher format.
func (h Handler) serveKnowledgeExportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	export, err := h.graphStore.Export(request.URL.Query().Get("format"))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", export.MIMEType)
	writer.Header().Set("Content-Disposition", "attachment; filename=manax-knowledge-graph."+export.FileExtension)
	_, _ = writer.Write(export.Data)
}

// serveKnowledgeImportAPI imports an operator-supplied JSON or JSONL graph snapshot.
func (h Handler) serveKnowledgeImportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, 8<<20))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_snapshot_body"})
		return
	}
	workspace, err := h.graphStore.ImportSnapshot(data, request.URL.Query().Get("format"))
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_import", http.StatusOK, "nodes="+strconv.Itoa(len(workspace.Nodes))+" edges="+strconv.Itoa(len(workspace.Edges)))
	writeJSON(writer, http.StatusOK, map[string]any{"summary": workspace.Summary(), "graph": workspace})
}

// serveKnowledgeViewsAPI exposes saved graph search/canvas views.
func (h Handler) serveKnowledgeViewsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		views, err := h.graphStore.SavedViews()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"views": views, "count": len(views)})
	case http.MethodPost, http.MethodPut:
		var view knowledgegraph.SavedView
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&view); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_view_json"})
			return
		}
		stored, err := h.graphStore.SaveView(view)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "knowledge_graph_view_save", http.StatusOK, "view_id="+stored.ID)
		writeJSON(writer, http.StatusOK, map[string]any{"view": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		deleted, err := h.graphStore.DeleteView(id)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "knowledge_graph_view_delete", http.StatusOK, "view_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeKuzuAPI reports optional Kuzu sync configuration and can run an explicit best-effort sync.
func (h Handler) serveKnowledgeKuzuAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]any{"engine": h.cfg.KnowledgeGraph.Engine, "enabled": h.cfg.KnowledgeGraph.Engine == "kuzu_cli", "database_path": h.cfg.KnowledgeGraph.KuzuDatabasePath, "snapshot_file": h.cfg.KnowledgeGraph.KuzuCypherSnapshotFile, "sync_on_rebuild": h.cfg.KnowledgeGraph.KuzuSyncOnRebuild, "install": h.kuzuInstallResult})
	case http.MethodPost:
		if h.cfg.KnowledgeGraph.Engine == "kuzu_cli" {
			h.ensureKuzuForRequest(request.Context())
		}
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		result := h.syncKuzuWorkspace(request.Context(), workspace, true)
		if result["error"] != nil {
			writeJSON(writer, http.StatusBadGateway, result)
			return
		}
		h.emit(request, "knowledge_graph_kuzu_sync", http.StatusOK, "status="+stringFromAny(result["status"]))
		writeJSON(writer, http.StatusOK, result)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeKuzuQueryAPI executes an explicit Kuzu CLI query when the optional backend is configured.
func (h Handler) serveKnowledgeKuzuQueryAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_kuzu_query_json"})
		return
	}
	if h.cfg.KnowledgeGraph.Engine == "kuzu_cli" {
		h.ensureKuzuForRequest(request.Context())
	}
	result, err := knowledgegraph.RunKuzuQuery(request.Context(), knowledgegraph.KuzuSyncConfig{Enabled: h.cfg.KnowledgeGraph.Engine == "kuzu_cli", Executable: h.cfg.KnowledgeGraph.KuzuExecutable, DatabasePath: h.cfg.KnowledgeGraph.KuzuDatabasePath, Arguments: h.cfg.KnowledgeGraph.KuzuArguments, SnapshotFile: h.cfg.KnowledgeGraph.KuzuCypherSnapshotFile, Timeout: 10 * time.Second, BootstrapMode: h.cfg.KnowledgeGraph.KuzuBootstrapMode, CSVDirectory: h.cfg.KnowledgeGraph.KuzuCSVSnapshotDir, CSVThreshold: h.cfg.KnowledgeGraph.KuzuCSVThreshold}, knowledgegraph.KuzuQueryRequest{Query: body.Query, OutputMode: "csv", MaxRows: 100, Timeout: 10 * time.Second})
	if err != nil {
		h.emit(request, "knowledge_graph_kuzu_query", http.StatusBadGateway, "status="+result.Status)
		writeJSON(writer, http.StatusBadGateway, map[string]any{"result": result, "error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_kuzu_query", http.StatusOK, "status="+result.Status)
	writeJSON(writer, http.StatusOK, map[string]any{"result": result})
}

// serveKnowledgeLayoutAPI computes deterministic graph canvas coordinates for the current graph snapshot.
func (h Handler) serveKnowledgeLayoutAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	options := knowledgegraph.LayoutOptions{ClusterByKind: true}
	if raw := request.URL.Query().Get("min_weight"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
			options.MinWeight = parsed
		}
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&options); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_layout_json"})
			return
		}
	}
	workspace, err := h.graphStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	layout := knowledgegraph.ForceLayoutWorkspace(workspace, options)
	h.emit(request, "knowledge_graph_layout", http.StatusOK, "nodes="+strconv.Itoa(len(layout.Positions)))
	writeJSON(writer, http.StatusOK, map[string]any{"layout": layout})
}

// splitCSV normalizes a comma-separated query parameter used by compact graph UI controls.
func splitCSV(value string) []string {
	parts := strings.Split(value, ",")
	items := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			items = append(items, part)
		}
	}
	return items
}

// serveKnowledgeProjectionAPI builds a collapsed graph projection with cluster meta-nodes and bundled edges.
func (h Handler) serveKnowledgeProjectionAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	options := knowledgegraph.ClusterProjectionOptions{CollapseKinds: []string{"contact_channel", "preference", "important_date"}, Limit: 300}
	if raw := request.URL.Query().Get("collapse_kinds"); raw != "" {
		options.CollapseKinds = splitCSV(raw)
	}
	if raw := request.URL.Query().Get("hidden_predicates"); raw != "" {
		options.HiddenPredicates = splitCSV(raw)
	}
	if raw := request.URL.Query().Get("min_weight"); raw != "" {
		if parsed, err := strconv.ParseFloat(raw, 64); err == nil {
			options.MinWeight = parsed
		}
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&options); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_projection_json"})
			return
		}
	}
	workspace, err := h.graphStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	projection := knowledgegraph.BuildClusterProjection(workspace, options)
	h.emit(request, "knowledge_graph_projection", http.StatusOK, "nodes="+strconv.Itoa(len(projection.Nodes))+" bundles="+strconv.Itoa(len(projection.Bundles)))
	writeJSON(writer, http.StatusOK, map[string]any{"projection": projection, "options": options})
}

// serveKnowledgeProjectionDrillDownAPI expands a collapsed cluster or bundled edge into original graph elements.
func (h Handler) serveKnowledgeProjectionDrillDownAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	query := knowledgegraph.ProjectionDrillDownRequest{NodeID: strings.TrimSpace(request.URL.Query().Get("node_id")), EdgeID: strings.TrimSpace(request.URL.Query().Get("edge_id")), SourceNodeIDs: splitCSV(request.URL.Query().Get("source_node_ids")), SourceEdgeIDs: splitCSV(request.URL.Query().Get("source_edge_ids"))}
	if raw := request.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			query.Limit = parsed
		}
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&query); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_drilldown_json"})
			return
		}
	}
	result, err := h.graphStore.ProjectionDrillDown(query)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_projection_drilldown", http.StatusOK, "nodes="+strconv.Itoa(len(result.Nodes))+" edges="+strconv.Itoa(len(result.Edges)))
	writeJSON(writer, http.StatusOK, map[string]any{"drilldown": result})
}

// serveKnowledgeProjectionOverlayAPI expands a projection selection into a nested overlay payload with local layout coordinates.
func (h Handler) serveKnowledgeProjectionOverlayAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body := knowledgegraph.NestedOverlayRequest{DrillDown: knowledgegraph.ProjectionDrillDownRequest{NodeID: strings.TrimSpace(request.URL.Query().Get("node_id")), EdgeID: strings.TrimSpace(request.URL.Query().Get("edge_id")), SourceNodeIDs: splitCSV(request.URL.Query().Get("source_node_ids")), SourceEdgeIDs: splitCSV(request.URL.Query().Get("source_edge_ids")), Limit: 160}, Layout: knowledgegraph.LayoutOptions{Width: 760, Height: 420, Iterations: 60}}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_overlay_json"})
			return
		}
	}
	result, err := h.graphStore.ProjectionOverlay(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "knowledge_graph_projection_overlay", http.StatusOK, "nodes="+strconv.Itoa(len(result.DrillDown.Nodes))+" edges="+strconv.Itoa(len(result.DrillDown.Edges)))
	writeJSON(writer, http.StatusOK, map[string]any{"overlay": result})
}

// rebuildGraphFromPeople updates the graph projection when both workspaces are enabled.
func (h Handler) rebuildGraphFromPeople() map[string]any {
	if h.graphStore == nil || h.peopleStore == nil || !h.cfg.KnowledgeGraph.AutoBuildFromPeople {
		return map[string]any{"enabled": h.cfg.KnowledgeGraph.Enabled, "rebuilt": false}
	}
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		return map[string]any{"rebuilt": false, "error": err.Error()}
	}
	graphWorkspace, err := h.graphStore.RebuildFromPeople(peopleWorkspace)
	if err != nil {
		return map[string]any{"rebuilt": false, "error": err.Error()}
	}
	summary := graphWorkspace.Summary()
	summary["rebuilt"] = true
	summary["kuzu"] = h.syncKuzuWorkspace(context.Background(), graphWorkspace, false)
	return summary
}

// syncKuzuWorkspace performs optional Kuzu CLI synchronization according to KnowledgeGraph config.
func (h Handler) syncKuzuWorkspace(ctx context.Context, workspace knowledgegraph.Workspace, explicit bool) map[string]any {
	if h.cfg.KnowledgeGraph.Engine != "kuzu_cli" {
		return map[string]any{"enabled": false, "status": "skipped", "reason": "engine is not kuzu_cli"}
	}
	if !explicit && !h.cfg.KnowledgeGraph.KuzuSyncOnRebuild {
		return map[string]any{"enabled": true, "status": "skipped", "reason": "kuzuSyncOnRebuild is false"}
	}
	result, err := knowledgegraph.SyncWorkspaceToKuzu(ctx, workspace, knowledgegraph.KuzuSyncConfig{
		Enabled:       true,
		Executable:    h.cfg.KnowledgeGraph.KuzuExecutable,
		DatabasePath:  h.cfg.KnowledgeGraph.KuzuDatabasePath,
		Arguments:     h.cfg.KnowledgeGraph.KuzuArguments,
		SnapshotFile:  h.cfg.KnowledgeGraph.KuzuCypherSnapshotFile,
		Timeout:       15 * time.Second,
		BootstrapMode: h.cfg.KnowledgeGraph.KuzuBootstrapMode,
		CSVDirectory:  h.cfg.KnowledgeGraph.KuzuCSVSnapshotDir,
		CSVThreshold:  h.cfg.KnowledgeGraph.KuzuCSVThreshold,
	})
	payload := map[string]any{"enabled": result.Enabled, "status": result.Status, "executable": result.Executable, "database_path": result.DatabasePath, "snapshot_file": result.SnapshotFile, "command": result.Command, "duration_millis": result.DurationMillis, "output_preview": result.OutputPreview, "bootstrap_mode": result.BootstrapMode, "bootstrap_files": result.BootstrapFiles}
	if err != nil {
		payload["error"] = err.Error()
		if result.Error != "" {
			payload["detail"] = result.Error
		}
	}
	return payload
}

// stringFromAny formats one small JSON-like value for audit detail strings.
func stringFromAny(value any) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// intFromAny extracts a small JSON-like integer for audit detail formatting.
func intFromAny(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	default:
		return 0
	}
}

// ensureConfiguredKuzuCLI performs the bounded startup Kuzu CLI check requested by the graph configuration.
func ensureConfiguredKuzuCLI(ctx context.Context, cfg config.StackConfig) (config.StackConfig, knowledgegraph.KuzuInstallResult) {
	result, err := knowledgegraph.EnsureKuzuCLI(ctx, knowledgegraph.KuzuInstallConfig{
		Enabled:             cfg.KnowledgeGraph.Enabled && cfg.KnowledgeGraph.Engine == "kuzu_cli",
		AutoInstall:         cfg.KnowledgeGraph.KuzuAutoInstall,
		Executable:          cfg.KnowledgeGraph.KuzuExecutable,
		InstallDir:          cfg.KnowledgeGraph.KuzuInstallDir,
		Version:             cfg.KnowledgeGraph.KuzuManagedVersion,
		DownloadBaseURL:     cfg.KnowledgeGraph.KuzuDownloadBaseURL,
		ExpectedSHA256:      cfg.KnowledgeGraph.KuzuExpectedSHA256,
		ChecksumManifestURL: cfg.KnowledgeGraph.KuzuChecksumManifestURL,
		RequireChecksum:     cfg.KnowledgeGraph.KuzuRequireChecksum,
		SignatureURL:        cfg.KnowledgeGraph.KuzuSignatureURL,
		SignatureVerifier:   cfg.KnowledgeGraph.KuzuSignatureVerifier,
		RequireSignature:    cfg.KnowledgeGraph.KuzuRequireSignature,
		Timeout:             90 * time.Second,
	})
	if err != nil && result.Error == "" {
		result.Error = err.Error()
	}
	if result.Executable != "" && (result.Status == "already_present" || result.Status == "managed_present" || result.Status == "installed") {
		cfg.KnowledgeGraph.KuzuExecutable = result.Executable
	}
	return cfg, result
}

// ensureKuzuForRequest re-runs the managed Kuzu check before an explicit Kuzu operation.
func (h *Handler) ensureKuzuForRequest(ctx context.Context) knowledgegraph.KuzuInstallResult {
	updated, result := ensureConfiguredKuzuCLI(ctx, h.cfg)
	h.cfg = updated
	h.kuzuInstallResult = result
	return result
}

// servePeopleRetentionCalendarAPI returns a deadline-oriented retention review calendar.
func (h Handler) servePeopleRetentionCalendarAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.peopleStore.RetentionCalendar(time.Now().UTC())
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"calendar": report})
}

// servePeopleRetentionReviewAPI applies retention calendar decisions without requiring raw JSON edits.
func (h Handler) servePeopleRetentionReviewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Decision people.RetentionBulkReviewDecision `json:"decision"`
		Note     string                             `json:"note"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_retention_review_json"})
		return
	}
	result, err := h.peopleStore.ApplyRetentionBulkReviewDecision(body.Decision, "manax_webui", body.Note)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	graphSummary := h.rebuildGraphFromPeople()
	h.emit(request, "people_retention_bulk_review", http.StatusOK, "action="+result.Action+" changed_records="+strconv.Itoa(result.ChangedRecords)+" erased_fields="+strconv.Itoa(result.ErasedFields))
	writeJSON(writer, http.StatusOK, map[string]any{"result": result, "workspace": result.Workspace.Summary(), "people": result.Workspace.Records, "graph": graphSummary})
}

// servePeopleLinkingEvalFixtureAPI loads a labeled fixture file and evaluates its regression gate.
func (h Handler) servePeopleLinkingEvalFixtureAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path             string                          `json:"path"`
		Threshold        float64                         `json:"threshold,omitempty"`
		FalseMergeBudget float64                         `json:"false_merge_budget,omitempty"`
		Gate             people.EntityLinkGateThresholds `json:"gate,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_entity_link_fixture_json"})
		return
	}
	fixture, err := people.LoadEntityLinkFixtureFile(body.Path)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	threshold := fixture.Threshold
	if body.Threshold > 0 {
		threshold = body.Threshold
	}
	budget := fixture.FalseMergeBudget
	if body.FalseMergeBudget > 0 {
		budget = body.FalseMergeBudget
	}
	gate := fixture.Gate
	if body.Gate.MinPrecision > 0 || body.Gate.MinRecall > 0 || body.Gate.MinF1 > 0 || body.Gate.MaxFalseMergeRate > 0 || body.Gate.MinTotal > 0 || body.Gate.MaxFalsePositives > 0 {
		gate = body.Gate
	}
	result := people.EvaluateEntityLinkingGate(fixture.Cases, threshold, budget, gate)
	status := http.StatusOK
	if !result.Passed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "people_entity_linking_fixture_gate", status, "passed="+strconv.FormatBool(result.Passed)+" total="+strconv.Itoa(result.Evaluation.Total))
	writeJSON(writer, status, map[string]any{"fixture_path": body.Path, "result": result})
}

// servePeopleLinkingCorpusAPI returns corpus-quality diagnostics for a labeled entity-linking fixture file.
func (h Handler) servePeopleLinkingCorpusAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_entity_link_corpus_json"})
		return
	}
	report, err := people.LoadAndAnalyzeEntityLinkFixtureFile(body.Path)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	status := http.StatusOK
	if !report.Evaluation.Passed {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "people_entity_linking_corpus_report", status, "total="+strconv.Itoa(report.Total)+" warnings="+strconv.Itoa(len(report.Warnings)))
	writeJSON(writer, status, map[string]any{"fixture_path": body.Path, "corpus": report})
}

// servePeopleLinkingAnnotationsAPI exposes operator-reviewed pair labels for corpus construction.
func (h Handler) servePeopleLinkingAnnotationsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		limit := 50
		if raw := request.URL.Query().Get("limit"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil {
				limit = parsed
			}
		}
		workspace, err := h.peopleStore.EntityLinkAnnotationWorkspace(limit)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"annotations": workspace})
	case http.MethodPost, http.MethodPut:
		var body people.EntityLinkAnnotationRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_entity_link_annotation_json"})
			return
		}
		if strings.TrimSpace(body.Annotator) == "" {
			body.Annotator = "manax_webui"
		}
		annotation, err := h.peopleStore.SaveEntityLinkAnnotation(body)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "people_entity_linking_annotation", http.StatusOK, "case_id="+annotation.CaseID+" status="+annotation.Status)
		writeJSON(writer, http.StatusOK, map[string]any{"annotation": annotation})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeopleAnnotationProtocolAPI reports reviewer agreement, adjudication needs, and hard-negative samples for entity-linking corpus work.
func (h Handler) servePeopleAnnotationProtocolAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		report, err := h.peopleStore.AnnotationProtocolReport(people.AnnotationProtocolPolicy{})
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "people_entity_linking_protocol", http.StatusOK, "pairs="+strconv.Itoa(len(report.PairAgreements))+" adjudication="+strconv.Itoa(len(report.NeedsAdjudication)))
		writeJSON(writer, http.StatusOK, map[string]any{"protocol": report})
	case http.MethodPost:
		var body struct {
			Policy       people.AnnotationProtocolPolicy      `json:"policy"`
			Adjudication people.EntityLinkAdjudicationRequest `json:"adjudication"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_annotation_protocol_json"})
			return
		}
		if strings.TrimSpace(body.Adjudication.LeftID) != "" || strings.TrimSpace(body.Adjudication.RightID) != "" {
			if strings.TrimSpace(body.Adjudication.Adjudicator) == "" {
				body.Adjudication.Adjudicator = "manax_webui"
			}
			annotation, report, err := h.peopleStore.AdjudicateEntityLinkPair(body.Adjudication)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "people_entity_linking_adjudication", http.StatusOK, "case_id="+annotation.CaseID)
			writeJSON(writer, http.StatusOK, map[string]any{"annotation": annotation, "protocol": report})
			return
		}
		report, err := h.peopleStore.AnnotationProtocolReport(body.Policy)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "people_entity_linking_protocol", http.StatusOK, "pairs="+strconv.Itoa(len(report.PairAgreements))+" hard_negatives="+strconv.Itoa(len(report.HardNegatives)))
		writeJSON(writer, http.StatusOK, map[string]any{"protocol": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// servePeoplePrivacyAuditAPI reports field-level privacy governance gaps without changing stored data.
func (h Handler) servePeoplePrivacyAuditAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := h.peopleStore.PrivacyAudit()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "people_privacy_audit", http.StatusOK, "issues="+strconv.Itoa(len(report.Issues)))
	writeJSON(writer, http.StatusOK, map[string]any{"privacy_audit": report})
}

// servePeoplePrivacyAuditExportAPI builds a digestable privacy-governance report with optional local HMAC signing.
func (h Handler) servePeoplePrivacyAuditExportAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body people.PrivacyGovernanceExportRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_privacy_governance_export_json"})
		return
	}
	if strings.TrimSpace(body.Format) != "" {
		artifact, err := h.peopleStore.PrivacyGovernanceArtifact(body)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "people_privacy_governance_artifact", http.StatusOK, "format="+artifact.Format+" signed="+strconv.FormatBool(artifact.DetachedSignature != ""))
		writeJSON(writer, http.StatusOK, map[string]any{"governance_artifact": artifact})
		return
	}
	export, err := h.peopleStore.PrivacyGovernanceExport(body)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "people_privacy_governance_export", http.StatusOK, "issues="+strconv.Itoa(len(export.PrivacyAudit.Issues))+" signed="+strconv.FormatBool(export.Signature != ""))
	writeJSON(writer, http.StatusOK, map[string]any{"governance_report": export})
}

// servePeopleOntologyAPI reports coverage of structured ontology fields in the entity registry.
func (h Handler) servePeopleOntologyAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_memory_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := people.BuildOntologyCoverageReport(workspace)
	h.emit(request, "people_ontology_coverage", http.StatusOK, "records="+strconv.Itoa(report.TotalRecords)+" recommendations="+strconv.Itoa(len(report.ReviewRecommendations)))
	writeJSON(writer, http.StatusOK, map[string]any{"ontology": report})
}

// serveKnowledgeKuzuInstallAPI reports or executes the managed local Kuzu CLI installer.
func (h *Handler) serveKnowledgeKuzuInstallAPI(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, map[string]any{"install": h.kuzuInstallResult, "engine": h.cfg.KnowledgeGraph.Engine})
	case http.MethodPost:
		result := h.ensureKuzuForRequest(request.Context())
		status := http.StatusOK
		if result.Status == "failed" || result.Status == "unsupported" || result.Status == "checksum_required" || result.Status == "checksum_mismatch" || result.Status == "signature_required" || result.Status == "signature_failed" {
			status = http.StatusBadGateway
		}
		h.emit(request, "knowledge_graph_kuzu_install", status, "status="+result.Status)
		writeJSON(writer, status, map[string]any{"install": result, "engine": h.cfg.KnowledgeGraph.Engine})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeKuzuSmokeAPI runs an explicit managed Kuzu install and COPY bootstrap smoke test.
func (h *Handler) serveKnowledgeKuzuSmokeAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	installCfg := knowledgegraph.KuzuInstallConfig{
		Enabled:             h.cfg.KnowledgeGraph.Engine == "kuzu_cli",
		AutoInstall:         h.cfg.KnowledgeGraph.KuzuAutoInstall,
		Executable:          h.cfg.KnowledgeGraph.KuzuExecutable,
		InstallDir:          h.cfg.KnowledgeGraph.KuzuInstallDir,
		Version:             h.cfg.KnowledgeGraph.KuzuManagedVersion,
		DownloadBaseURL:     h.cfg.KnowledgeGraph.KuzuDownloadBaseURL,
		ExpectedSHA256:      h.cfg.KnowledgeGraph.KuzuExpectedSHA256,
		ChecksumManifestURL: h.cfg.KnowledgeGraph.KuzuChecksumManifestURL,
		RequireChecksum:     h.cfg.KnowledgeGraph.KuzuRequireChecksum,
		SignatureURL:        h.cfg.KnowledgeGraph.KuzuSignatureURL,
		SignatureVerifier:   h.cfg.KnowledgeGraph.KuzuSignatureVerifier,
		RequireSignature:    h.cfg.KnowledgeGraph.KuzuRequireSignature,
		Timeout:             120 * time.Second,
	}
	syncCfg := knowledgegraph.KuzuSyncConfig{Enabled: true, DatabasePath: h.cfg.KnowledgeGraph.KuzuDatabasePath, Arguments: h.cfg.KnowledgeGraph.KuzuArguments, SnapshotFile: h.cfg.KnowledgeGraph.KuzuCypherSnapshotFile, Timeout: 45 * time.Second, BootstrapMode: h.cfg.KnowledgeGraph.KuzuBootstrapMode, CSVDirectory: h.cfg.KnowledgeGraph.KuzuCSVSnapshotDir, CSVThreshold: h.cfg.KnowledgeGraph.KuzuCSVThreshold}
	var body knowledgegraph.KuzuManagedSmokeRequest
	if request.Body != nil && request.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_kuzu_smoke_json"})
			return
		}
	}
	if body.Install.Enabled || body.Install.Executable != "" || body.Install.InstallDir != "" {
		installCfg = body.Install
	}
	if body.Sync.DatabasePath != "" || body.Sync.SnapshotFile != "" || body.Sync.Executable != "" {
		syncCfg = body.Sync
	}
	result, err := knowledgegraph.RunManagedKuzuSmokeTest(request.Context(), knowledgegraph.KuzuManagedSmokeRequest{Install: installCfg, Sync: syncCfg, SkipQuery: body.SkipQuery})
	status := http.StatusOK
	if err != nil || result.Status == "failed" {
		status = http.StatusBadGateway
	}
	h.emit(request, "knowledge_graph_kuzu_smoke", status, "status="+result.Status)
	writeJSON(writer, status, map[string]any{"smoke": result})
}

// serveForecastingAPI exposes status and operator-triggered runs for live source ingestion.
func (h Handler) serveForecastingAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	switch request.Method {
	case http.MethodGet:
		writeJSON(writer, http.StatusOK, h.forecastingIngestor.Status())
	case http.MethodPost:
		status := h.forecastingIngestor.Status()
		sourceCount := status.WeatherSources + status.WeatherAlertSources + status.CryptoSources + status.CoinCapCryptoSources +
			status.BinanceCryptoSources + status.CoinbaseCryptoSources + status.KrakenCryptoSources + status.CoinPaprikaCryptoSources +
			status.CoinloreCryptoSources + status.DefiLlamaCryptoSources + status.CryptoCompareCryptoSources + status.OKXCryptoSources +
			status.KuCoinCryptoSources + status.BybitCryptoSources + status.BitfinexCryptoSources + status.BitstampCryptoSources +
			status.GateIOCryptoSources + status.MEXCCryptoSources + status.CoinMarketCapCryptoSources + status.BinanceFuturesSources +
			status.BybitDerivativesSources + status.OKXDerivativesSources + status.DefiLlamaStablecoinSources + status.DefiLlamaTVLSources +
			status.MarketSources + status.FinnhubMarketSources + status.CurrencyPairSources + status.GitHubSources + status.GDELTSources +
			status.USGSEarthquakeSources + status.NWSAlertSources + status.WorldBankSources + status.BLSSources + status.FREDSources +
			status.NVDSources + status.ReliefWebSources + status.ArxivSources + status.StructuredFeedSources
		ctx, cancel := context.WithTimeout(request.Context(), time.Duration(h.cfg.Forecasting.HTTPTimeoutSeconds*maxInt(sourceCount, 1)+15)*time.Second)
		defer cancel()
		report, err := h.forecastingIngestor.RunOnce(ctx)
		if err != nil {
			h.emit(request, "forecasting_manual_run_error", http.StatusInternalServerError, err.Error())
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"report": report, "error": err.Error()})
			return
		}
		h.emit(request, "forecasting_manual_run", http.StatusOK, "forecasts="+strconv.Itoa(report.ForecastUpsertCount)+" observations="+strconv.Itoa(report.ObservationCount))
		writeJSON(writer, http.StatusOK, map[string]any{"report": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveForecastingPresetsAPI exposes runtime watch-list presets used by future live-ingestion runs.
func (h Handler) serveForecastingPresetsAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	switch request.Method {
	case http.MethodGet:
		presets, err := h.forecastingIngestor.GetWatchPresets()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"presets": presets, "counts": presets.Counts(), "file": h.cfg.Forecasting.PresetsFile})
	case http.MethodPut:
		var presets forecasting.WatchPresets
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&presets); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_forecasting_presets_json"})
			return
		}
		stored, err := h.forecastingIngestor.SaveWatchPresets(presets)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "forecasting_presets_update", http.StatusOK, "weather="+strconv.Itoa(len(stored.WeatherLocations))+" weather_alerts="+strconv.Itoa(len(stored.WeatherAlertLocations))+" crypto="+strconv.Itoa(len(stored.CryptoAssets))+" coincap="+strconv.Itoa(len(stored.CoinCapCryptoAssets))+" binance_depth="+strconv.Itoa(len(stored.BinanceDepthSymbols))+" binance_klines="+strconv.Itoa(len(stored.BinanceKlineSymbols))+" kraken_ohlc="+strconv.Itoa(len(stored.KrakenOHLCPairs))+" okx_candles="+strconv.Itoa(len(stored.OKXCandleSymbols))+" coingecko_chart="+strconv.Itoa(len(stored.CoinGeckoMarketChartAssets))+" mempool="+strconv.Itoa(len(stored.MempoolBitcoinWatches))+" etherscan_gas="+strconv.Itoa(len(stored.EtherscanGasWatches))+" markets="+strconv.Itoa(len(stored.MarketSymbols))+" finnhub="+strconv.Itoa(len(stored.FinnhubMarketSymbols))+" fx="+strconv.Itoa(len(stored.CurrencyPairs))+" github="+strconv.Itoa(len(stored.GitHubRepositories))+" gdelt="+strconv.Itoa(len(stored.GDELTQueries))+" structured_feeds="+strconv.Itoa(len(stored.StructuredFeeds))+" entity_aliases="+strconv.Itoa(len(stored.EntityAliases)))
		writeJSON(writer, http.StatusOK, map[string]any{"presets": stored, "counts": stored.Counts(), "file": h.cfg.Forecasting.PresetsFile})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveForecastingOutcomesAPI exposes labeled forecast outcomes used for empirical calibration.
func (h Handler) serveForecastingOutcomesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	switch request.Method {
	case http.MethodGet:
		dataset, err := h.forecastingIngestor.ListOutcomes()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"outcomes": dataset, "summary": dataset.OutcomeSummary(), "calibration_report": dataset.CalibrationReport(10), "file": h.cfg.Forecasting.Calibration.OutcomesFile})
	case http.MethodPost, http.MethodPut:
		var record forecasting.OutcomeRecord
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&record); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_forecasting_outcome_json"})
			return
		}
		stored, err := h.forecastingIngestor.UpsertOutcome(record)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "forecasting_outcome_upsert", http.StatusOK, "outcome_id="+stored.ID+" source="+stored.SourceKind)
		writeJSON(writer, http.StatusOK, map[string]any{"outcome": stored})
	case http.MethodDelete:
		id := strings.TrimSpace(request.URL.Query().Get("id"))
		if id == "" {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "id_required"})
			return
		}
		deleted, err := h.forecastingIngestor.DeleteOutcome(id)
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "forecasting_outcome_delete", http.StatusOK, "outcome_id="+id+" deleted="+strconv.FormatBool(deleted))
		writeJSON(writer, http.StatusOK, map[string]any{"deleted": deleted})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveForecastingEntitiesAPI exposes runtime entity-alias groups used for cross-source canonicalization.
func (h Handler) serveForecastingEntitiesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	switch request.Method {
	case http.MethodGet:
		doc, err := h.forecastingIngestor.GetEntityAliases()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		evaluation := forecasting.EvaluateEntityLinking(h.cfg.Forecasting)
		writeJSON(writer, http.StatusOK, map[string]any{"entity_aliases": doc, "file": h.cfg.Forecasting.EntityAliasesFile, "evaluation": evaluation, "evaluation_file": h.cfg.Forecasting.EntityLinking.EvaluationFile})
	case http.MethodPut:
		var doc forecasting.EntityAliasDocument
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&doc); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_forecasting_entity_aliases_json"})
			return
		}
		stored, err := h.forecastingIngestor.SaveEntityAliases(doc)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "forecasting_entity_aliases_update", http.StatusOK, "aliases="+strconv.Itoa(len(stored.Aliases)))
		writeJSON(writer, http.StatusOK, map[string]any{"entity_aliases": stored, "file": h.cfg.Forecasting.EntityAliasesFile})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveStructuredFeedHistoryAPI returns persisted structured-feed preview samples and schema-diff diagnostics.
func (h Handler) serveStructuredFeedHistoryAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	history, err := h.forecastingIngestor.GetStructuredFeedPreviewHistory()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"history": history, "file": h.cfg.Forecasting.StructuredFeedPreviewHistoryFile})
}

// serveStructuredFeedPreviewAPI validates a structured-feed preset before the operator saves or runs it.
func (h Handler) serveStructuredFeedPreviewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.forecastingIngestor == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "forecasting_disabled", "enabled": h.cfg.Forecasting.Enabled})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var feed config.ForecastingStructuredFeed
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&feed); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_structured_feed_json"})
		return
	}
	preview, err := h.forecastingIngestor.PreviewStructuredFeed(request.Context(), feed)
	if err != nil {
		h.emit(request, "forecasting_structured_feed_preview", http.StatusBadGateway, err.Error())
		writeJSON(writer, http.StatusOK, map[string]any{"preview": preview, "validation": preview.Validation, "live_error": preview.LiveError})
		return
	}
	h.emit(request, "forecasting_structured_feed_preview", http.StatusOK, "items="+strconv.Itoa(preview.ItemCount)+" normalized="+strconv.Itoa(preview.NormalizedCount))
	writeJSON(writer, http.StatusOK, map[string]any{"preview": preview, "validation": preview.Validation})
}

// workspaceSummary returns small metadata used by dashboard cards without duplicating full item lists.
func workspaceSummary(workspace assistant.Workspace) map[string]any {
	return map[string]any{"version": workspace.Version, "updated_at": workspace.UpdatedAt, "plans": len(workspace.Plans), "forecasts": len(workspace.Forecasts)}
}

// filterCryptoForecasts selects market, crypto, derivatives, on-chain, social, and developer activity forecasts for the dedicated crypto dashboard.
func filterCryptoForecasts(items []assistant.ForecastItem) []assistant.ForecastItem {
	filtered := make([]assistant.ForecastItem, 0, len(items))
	for _, item := range items {
		if isCryptoForecast(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered
}

// isCryptoForecast reports whether one forecast belongs to the crypto market intelligence surface.
func isCryptoForecast(item assistant.ForecastItem) bool {
	text := strings.ToLower(strings.Join([]string{item.Topic, item.Horizon, item.SourceKind, item.Subject, item.Rationale, strings.Join(item.Signals, " ")}, " "))
	markers := []string{
		"crypto", "bitcoin", "ethereum", "mempool", "gas", "fee_pressure", "stablecoin", "defi", "token", "asset", "pump", "dump", "volatility", "liquidity", "tvl", "funding", "open_interest", "order_book", "liquidation", "futures", "derivative",
		"coingecko", "coincap", "binance", "binance_depth", "binance_agg_trades", "binance_klines", "coinbase", "kraken", "kraken_ohlc", "coinpaprika", "coinlore", "defillama", "cryptocompare", "okx", "okx_candles", "okx_trades", "kucoin", "kucoin_candles", "bybit", "bybit_klines", "bitfinex", "bitstamp", "gateio", "mexc", "coinmarketcap", "dexscreener", "geckoterminal", "alternative_fng", "hackernews_social", "github_activity", "coingecko_market_chart", "mempool_bitcoin", "etherscan_gas",
	}
	for _, marker := range markers {
		if strings.Contains(text, marker) {
			return true
		}
	}
	return false
}

// filterForecastInsights returns insight records for the forecasts included in a filtered API response.
func filterForecastInsights(insights map[string]assistant.ForecastInsight, items []assistant.ForecastItem) map[string]assistant.ForecastInsight {
	filtered := make(map[string]assistant.ForecastInsight, len(items))
	for _, item := range items {
		if insight, ok := insights[item.ID]; ok {
			filtered[item.ID] = insight
		}
	}
	return filtered
}

// summarizeCryptoForecasts builds compact counters for the dedicated crypto market dashboard.
func summarizeCryptoForecasts(items []assistant.ForecastItem) map[string]any {
	byState := make(map[string]int)
	bySource := make(map[string]int)
	reviewDue := 0
	active := 0
	now := time.Now().UTC()
	for _, item := range items {
		state := strings.TrimSpace(string(item.State))
		if state == "" {
			state = string(assistant.ForecastWatching)
		}
		byState[state]++
		if state == string(assistant.ForecastActive) || state == string(assistant.ForecastWatching) {
			active++
		}
		kind := strings.TrimSpace(item.SourceKind)
		if kind == "" {
			kind = "manual"
		}
		bySource[kind]++
		if item.NextReviewAt != nil && !item.NextReviewAt.After(now) {
			reviewDue++
		}
	}
	return map[string]any{"total": len(items), "active_or_watching": active, "review_due": reviewDue, "by_state": byState, "by_source": bySource}
}

// emit mirrors one Manax-owned UI action into the configured audit sink when present.
func (h Handler) emit(request *http.Request, eventType string, status int, detail string) {
	if h.sink != nil {
		h.sink.EmitManaxUIEvent(request, eventType, status, detail)
	}
}

// strconvFormat formats bounded confidence values for compact audit details.
func strconvFormat(value float64) string {
	return strconv.FormatFloat(value, 'f', 2, 64)
}

// serveProfileAPI returns the current redacted interaction profile JSON.
func (h Handler) serveProfileAPI(writer http.ResponseWriter, request *http.Request) {
	data, err := os.ReadFile(h.cfg.InteractionMemory.ProfileFile)
	if os.IsNotExist(err) {
		writeJSON(writer, http.StatusOK, map[string]any{"profile": nil, "source": h.cfg.InteractionMemory.ProfileFile})
		return
	}
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = writer.Write(data)
}

// serveStatusAPI returns a small authenticated status document for the Manax shell.
func (h Handler) serveStatusAPI(writer http.ResponseWriter, request *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"app": map[string]any{
			"name":       h.cfg.PWA.AppName,
			"short_name": h.cfg.PWA.ShortName,
			"pwa":        h.cfg.PWA.Enabled,
		},
		"auth": map[string]any{
			"enabled":     h.cfg.Auth.Enabled,
			"username":    h.cfg.Auth.Username,
			"header_name": h.cfg.Auth.HeaderName,
			"session_ttl": h.cfg.Auth.SessionTTLHours,
		},
		"audit": map[string]any{
			"enabled":                h.cfg.Audit.Enabled,
			"capture_request_bodies": h.cfg.Audit.CaptureRequestBodies,
			"analysis_enabled":       h.cfg.Audit.AnalysisEnabled,
			"log_file":               h.cfg.Audit.LogFile,
			"max_log_file_bytes":     h.cfg.Audit.MaxLogFileBytes,
			"max_log_backups":        h.cfg.Audit.MaxLogBackups,
		},
		"interaction_memory": map[string]any{
			"enabled":          h.cfg.InteractionMemory.Enabled,
			"max_observations": h.cfg.InteractionMemory.MaxObservations,
			"min_confidence":   h.cfg.InteractionMemory.MinConfidence,
		},
		"assistant": map[string]any{
			"enabled":          h.cfg.Assistant.Enabled,
			"workspace_file":   h.cfg.Assistant.WorkspaceFile,
			"max_items":        h.cfg.Assistant.MaxItems,
			"store_available":  h.assistantStore != nil,
			"store_init_error": h.assistantStoreError,
		},
		"ticketing": map[string]any{
			"enabled":          h.cfg.Ticketing.Enabled,
			"workspace_file":   h.cfg.Ticketing.WorkspaceFile,
			"max_items":        h.cfg.Ticketing.MaxItems,
			"store_available":  h.ticketStore != nil,
			"store_init_error": h.ticketStoreError,
		},
		"personal_memory": map[string]any{
			"enabled":                         h.cfg.PersonalMemory.Enabled,
			"workspace_file":                  h.cfg.PersonalMemory.WorkspaceFile,
			"max_records":                     h.cfg.PersonalMemory.MaxRecords,
			"auto_extract_from_conversations": h.cfg.PersonalMemory.AutoExtractFromConversations,
			"min_extraction_confidence":       h.cfg.PersonalMemory.MinExtractionConfidence,
			"store_available":                 h.peopleStore != nil,
			"store_init_error":                h.peopleStoreError,
		},
		"knowledge_graph": map[string]any{
			"enabled":                h.cfg.KnowledgeGraph.Enabled,
			"engine":                 h.cfg.KnowledgeGraph.Engine,
			"graph_file":             h.cfg.KnowledgeGraph.GraphFile,
			"max_nodes":              h.cfg.KnowledgeGraph.MaxNodes,
			"max_edges":              h.cfg.KnowledgeGraph.MaxEdges,
			"auto_build_from_people": h.cfg.KnowledgeGraph.AutoBuildFromPeople,
			"kuzu_auto_install":      h.cfg.KnowledgeGraph.KuzuAutoInstall,
			"kuzu_install":           h.kuzuInstallResult,
			"store_available":        h.graphStore != nil,
			"store_init_error":       h.graphStoreError,
		},
		"crypto_operations": map[string]any{
			"store_available":  h.cryptoStore != nil,
			"store_init_error": h.cryptoStoreError,
			"workspace_file":   cryptoStorePath(h.cryptoStore),
			"policy":           cryptoops.Policy(),
		},
		"forecasting": h.forecastingStatus(),
		"media":       map[string]any{"store_available": h.mediaStore != nil, "store_init_error": h.mediaStoreError, "upload_root": mediaStoreRoot(h.mediaStore), "max_upload_bytes": mediaStoreMaxUploadBytes(h.mediaStore)},
		"model_provider": map[string]any{
			"provider":                       h.cfg.ModelProvider.Provider,
			"hermes_provider":                h.cfg.EffectiveHermesProvider(),
			"default_model":                  h.cfg.ModelProvider.DefaultModel,
			"base_url":                       h.cfg.EffectiveModelBaseURL(),
			"local_gateway_enabled":          h.cfg.ModelProvider.LocalGatewayEnabled,
			"api_key_env":                    h.cfg.ModelProvider.APIKeyEnv,
			"api_keys_file_env":              h.cfg.ModelProvider.APIKeysFileEnv,
			"gateway_max_request_bytes":      h.cfg.ModelProvider.GatewayMaxRequestBytes,
			"gateway_max_attempts":           h.cfg.ModelProvider.GatewayMaxAttempts,
			"gateway_retry_backoff_millis":   h.cfg.ModelProvider.GatewayRetryBackoffMillis,
			"gateway_max_retry_after_millis": h.cfg.ModelProvider.GatewayMaxRetryAfterMillis,
		},
	})
}

// forecastingStatus returns machine-readable live-ingestion status without requiring the caller to hit a second endpoint.
func (h Handler) forecastingStatus() any {
	if h.forecastingIngestor == nil {
		return map[string]any{"enabled": h.cfg.Forecasting.Enabled, "available": false, "state_file": h.cfg.Forecasting.StateFile, "presets_file": h.cfg.Forecasting.PresetsFile}
	}
	status := h.forecastingIngestor.Status()
	return map[string]any{
		"enabled":                         status.Enabled,
		"available":                       true,
		"state_file":                      status.StateFile,
		"presets_file":                    status.PresetsFile,
		"structured_preview_history_file": h.cfg.Forecasting.StructuredFeedPreviewHistoryFile,
		"entity_linking_evaluation_file":  h.cfg.Forecasting.EntityLinking.EvaluationFile,
		"refresh_interval_seconds":        status.RefreshIntervalSeconds,
		"http_timeout_seconds":            status.HTTPTimeoutSeconds,
		"calibration_enabled":             status.CalibrationEnabled,
		"weather_sources":                 status.WeatherSources,
		"crypto_sources":                  status.CryptoSources,
		"coincap_crypto_sources":          status.CoinCapCryptoSources,
		"binance_crypto_sources":          status.BinanceCryptoSources,
		"binance_depth_sources":           status.BinanceDepthSources,
		"binance_kline_sources":           status.BinanceKlineSources,
		"coinbase_crypto_sources":         status.CoinbaseCryptoSources,
		"kraken_crypto_sources":           status.KrakenCryptoSources,
		"kraken_ohlc_sources":             status.KrakenOHLCSources,
		"coinpaprika_sources":             status.CoinPaprikaCryptoSources,
		"coinlore_sources":                status.CoinloreCryptoSources,
		"defillama_crypto_sources":        status.DefiLlamaCryptoSources,
		"cryptocompare_sources":           status.CryptoCompareCryptoSources,
		"coingecko_market_chart_sources":  status.CoinGeckoMarketChartSources,
		"mempool_bitcoin_sources":         status.MempoolBitcoinSources,
		"etherscan_gas_sources":           status.EtherscanGasSources,
		"okx_crypto_sources":              status.OKXCryptoSources,
		"okx_candle_sources":              status.OKXCandleSources,
		"kucoin_crypto_sources":           status.KuCoinCryptoSources,
		"bybit_crypto_sources":            status.BybitCryptoSources,
		"bitfinex_crypto_sources":         status.BitfinexCryptoSources,
		"bitstamp_crypto_sources":         status.BitstampCryptoSources,
		"gateio_crypto_sources":           status.GateIOCryptoSources,
		"mexc_crypto_sources":             status.MEXCCryptoSources,
		"coinmarketcap_sources":           status.CoinMarketCapCryptoSources,
		"binance_futures_sources":         status.BinanceFuturesSources,
		"bybit_derivative_sources":        status.BybitDerivativesSources,
		"okx_derivative_sources":          status.OKXDerivativesSources,
		"stablecoin_sources":              status.DefiLlamaStablecoinSources,
		"tvl_sources":                     status.DefiLlamaTVLSources,
		"coingecko_global_sources":        status.CoinGeckoGlobalSources,
		"coingecko_trending_sources":      status.CoinGeckoTrendingSources,
		"dexscreener_boost_sources":       status.DexScreenerBoostSources,
		"geckoterminal_pool_sources":      status.GeckoTerminalPoolSources,
		"alternative_fng_sources":         status.AlternativeFearGreedSources,
		"hackernews_social_sources":       status.HackerNewsSocialSources,
		"github_activity_sources":         status.GitHubActivitySources,
		"github_sources":                  status.GitHubSources,
		"gdelt_sources":                   status.GDELTSources,
		"weather_alert_sources":           status.WeatherAlertSources,
		"market_sources":                  status.MarketSources,
		"structured_feed_sources":         status.StructuredFeedSources,
		"entity_alias_groups":             status.EntityAliasGroups,
		"outcome_summary":                 status.OutcomeSummary,
		"preset_counts":                   status.PresetCounts,
		"source_health":                   status.SourceHealth,
		"last_report":                     status.LastReport,
	}
}

// serveManifest returns a PWA manifest for installable browser usage.
func (h Handler) serveManifest(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "application/manifest+json; charset=utf-8")
	manifest := map[string]any{
		"name":             h.cfg.PWA.AppName,
		"short_name":       h.cfg.PWA.ShortName,
		"start_url":        "/manax",
		"scope":            "/",
		"display":          "standalone",
		"background_color": h.cfg.PWA.BackgroundColor,
		"theme_color":      h.cfg.PWA.ThemeColor,
		"description":      "Self-hosted MANAX agent Web UI with authenticated audit logs, plans, forecasts, and local interaction profile diagnostics.",
		"shortcuts": []map[string]string{
			{"name": "Agent UI", "url": "/"},
			{"name": "Plans", "url": "/manax/plans"},
			{"name": "Forecasts", "url": "/manax/forecasts"},
			{"name": "Crypto Markets", "url": "/manax/crypto"},
			{"name": "Provider Reconciliation", "url": "/manax/crypto/reconciliation"},
			{"name": "Provider PnL", "url": "/manax/crypto/pnl"},
			{"name": "Tickets", "url": "/manax/tickets"},
			{"name": "People Memory", "url": "/manax/people"},
			{"name": "Knowledge Graph", "url": "/manax/knowledge"},
			{"name": "Wellness Insights", "url": "/manax/wellness"},
			{"name": "Media and Voice", "url": "/manax/media"},
			{"name": "Audit Logs", "url": h.cfg.Auth.LogsPath},
			{"name": "Interaction Profile", "url": "/manax/profile"},
		},
		"icons": []map[string]string{
			{"src": "/manax/icon.svg", "sizes": "any", "type": "image/svg+xml", "purpose": "any maskable"},
		},
	}
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(writer).Encode(manifest)
}

// serveServiceWorker returns the service worker used for offline shell caching and update activation.
func (h Handler) serveServiceWorker(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	writer.Header().Set("Service-Worker-Allowed", "/")
	_, _ = writer.Write([]byte(serviceWorkerJS))
}

// serveAppJS returns the browser helper that registers the service worker and shows update prompts.
func (h Handler) serveAppJS(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = writer.Write([]byte(appJS))
}

// serveCryptoJS returns browser-side logic for the crypto market intelligence page.
func (h Handler) serveCryptoJS(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = writer.Write([]byte(cryptoPageJS))
}

// serveIcon returns a small maskable SVG icon referenced by the PWA manifest.
func (h Handler) serveIcon(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Content-Type", "image/svg+xml")
	_, _ = writer.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512"><rect width="512" height="512" rx="96" fill="#111827"/><path d="M112 352V160h56l88 112 88-112h56v192h-56V249l-68 86h-40l-68-86v103z" fill="#93c5fd"/></svg>`))
}

// serveOffline renders the offline fallback page used by the service worker for navigation requests.
func (h Handler) serveOffline(writer http.ResponseWriter, request *http.Request) {
	h.writeHTML(writer, offlineTemplate, map[string]any{"Title": h.cfg.PWA.AppName})
}

// redirectToSignIn sends browsers to the sign-in route and keeps API calls machine-readable.
func (h Handler) redirectToSignIn(writer http.ResponseWriter, request *http.Request) {
	if strings.HasPrefix(request.URL.Path, "/api/") || strings.HasPrefix(request.URL.Path, "/manax/api/") {
		writeJSON(writer, http.StatusUnauthorized, map[string]any{"error": "authentication_required"})
		return
	}
	http.Redirect(writer, request, h.cfg.Auth.LoginPath, http.StatusSeeOther)
}

// authAttemptKey builds a bounded key for rate-limiting browser sign-in attempts.
func authAttemptKey(request *http.Request, username string) string {
	return clientAddress(request) + "|" + strings.ToLower(strings.TrimSpace(username))
}

// clientAddress extracts the best available address for UI-level throttling without trusting arbitrary ports.
func clientAddress(request *http.Request) string {
	if request == nil {
		return "unknown"
	}
	if forwarded := strings.TrimSpace(request.Header.Get("X-Forwarded-For")); forwarded != "" {
		if comma := strings.Index(forwarded, ","); comma >= 0 {
			forwarded = forwarded[:comma]
		}
		return strings.TrimSpace(forwarded)
	}
	if realIP := strings.TrimSpace(request.Header.Get("X-Real-IP")); realIP != "" {
		return realIP
	}
	if host, _, err := net.SplitHostPort(request.RemoteAddr); err == nil {
		return host
	}
	if strings.TrimSpace(request.RemoteAddr) == "" {
		return "unknown"
	}
	return request.RemoteAddr
}

// writeHTML renders a small Manax-owned HTML page with shared security and PWA headers.
func (h Handler) writeHTML(writer http.ResponseWriter, body string, data map[string]any) {
	h.writeHTMLStatus(writer, http.StatusOK, body, data)
}

// writeHTMLStatus renders a Manax-owned HTML page using an explicit HTTP status code.
func (h Handler) writeHTMLStatus(writer http.ResponseWriter, status int, body string, data map[string]any) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	tpl := template.Must(template.New("page").Parse(body))
	_ = tpl.Execute(writer, data)
}

// maxInt returns the larger integer argument.
func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

// writeJSON writes a JSON response with no-store cache semantics for control-plane APIs.
func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

// LogFilter describes optional predicates applied by the log viewer API after tailing recent JSONL records.
type LogFilter struct {
	// Severity matches the derived audit severity field when present.
	Severity string
	// Category matches the derived audit category field when present.
	Category string
	// Type matches the stable audit event type when present.
	Type string
	// Actor matches the derived audit actor field when present.
	Actor string
	// RouteGroup matches the derived route group for HTTP and UI events.
	RouteGroup string
	// Search performs a case-insensitive substring match over the JSON representation of an event.
	Search string
}

// FilterLogEvents applies UI-level filters to already-decoded log events without mutating the input slice.
func FilterLogEvents(events []map[string]any, filter LogFilter) []map[string]any {
	if filter.Severity == "" && filter.Category == "" && filter.Type == "" && filter.Actor == "" && filter.RouteGroup == "" && filter.Search == "" {
		return events
	}
	severity := strings.ToLower(filter.Severity)
	category := strings.ToLower(filter.Category)
	eventType := strings.ToLower(filter.Type)
	actor := strings.ToLower(filter.Actor)
	routeGroup := strings.ToLower(filter.RouteGroup)
	search := strings.ToLower(filter.Search)
	filtered := make([]map[string]any, 0, len(events))
	for _, event := range events {
		if severity != "" && strings.ToLower(stringField(event, "severity")) != severity {
			continue
		}
		if category != "" && strings.ToLower(stringField(event, "category")) != category {
			continue
		}
		if eventType != "" && strings.ToLower(stringField(event, "type")) != eventType {
			continue
		}
		if actor != "" && strings.ToLower(stringField(event, "actor")) != actor {
			continue
		}
		if routeGroup != "" && strings.ToLower(stringField(event, "route_group")) != routeGroup {
			continue
		}
		if search != "" {
			data, _ := json.Marshal(event)
			if !strings.Contains(strings.ToLower(string(data)), search) {
				continue
			}
		}
		filtered = append(filtered, event)
	}
	return filtered
}

// LogSummary contains aggregate counts used by the log console header.
type LogSummary struct {
	// Total is the number of events included in the summarized result set.
	Total int `json:"total"`
	// BySeverity counts events by derived severity.
	BySeverity map[string]int `json:"by_severity"`
	// ByCategory counts events by derived category.
	ByCategory map[string]int `json:"by_category"`
	// ByActor counts events by derived actor.
	ByActor map[string]int `json:"by_actor"`
}

// SummarizeLogEvents computes compact aggregate counters for the currently visible log result set.
func SummarizeLogEvents(events []map[string]any) LogSummary {
	summary := LogSummary{Total: len(events), BySeverity: make(map[string]int), ByCategory: make(map[string]int), ByActor: make(map[string]int)}
	for _, event := range events {
		incrementSummary(summary.BySeverity, stringField(event, "severity"))
		incrementSummary(summary.ByCategory, stringField(event, "category"))
		incrementSummary(summary.ByActor, stringField(event, "actor"))
	}
	return summary
}

// incrementSummary increments a non-empty aggregate bucket or the unknown bucket when value is empty.
func incrementSummary(counts map[string]int, value string) {
	if value == "" {
		value = "unknown"
	}
	counts[value]++
}

// stringField returns a string-valued field from an event map or an empty string for absent/non-string fields.
func stringField(event map[string]any, key string) string {
	value, _ := event[key].(string)
	return value
}

// TailJSONLines returns the last limit JSON records from a JSONL file while preserving decode failures as raw fields.
func TailJSONLines(path string, limit int) ([]map[string]any, error) {
	lines, err := tailLines(path, limit)
	if err != nil {
		return nil, err
	}
	events := make([]map[string]any, 0, len(lines))
	for _, line := range lines {
		var parsed map[string]any
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			parsed = map[string]any{"type": "unparsed_log_line", "body": line}
		}
		events = append(events, parsed)
	}
	return events, nil
}

// tailLines reads a bounded suffix of a log file from the end so the log UI does not rescan large audit files on each refresh.
func tailLines(path string, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 100
	}
	file, err := os.Open(filepath.Clean(path))
	if os.IsNotExist(err) {
		return []string{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() == 0 {
		return []string{}, nil
	}

	const chunkSize int64 = 64 * 1024
	const maxTailReadBytes int64 = 32 * 1024 * 1024
	position := info.Size()
	readBytes := int64(0)
	newlineCount := 0
	chunks := make([][]byte, 0, 8)
	for position > 0 && newlineCount <= limit && readBytes < maxTailReadBytes {
		size := chunkSize
		if position < size {
			size = position
		}
		position -= size
		chunk := make([]byte, size)
		if _, err := file.ReadAt(chunk, position); err != nil {
			return nil, err
		}
		readBytes += size
		newlineCount += bytes.Count(chunk, []byte{'\n'})
		chunks = append(chunks, chunk)
	}

	data := make([]byte, 0, readBytes)
	for i := len(chunks) - 1; i >= 0; i-- {
		data = append(data, chunks[i]...)
	}
	parts := strings.Split(string(data), "\n")
	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimRight(part, "\r")
		if strings.TrimSpace(part) != "" {
			lines = append(lines, part)
		}
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return lines, nil
}

// dashboardTemplate renders the authenticated MANAX control-plane landing page.
const dashboardTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Control Plane</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/" data-i18n="nav.agent">Agent UI</a><a href="/manax/plans" data-i18n="nav.plans">Plans</a><a href="/manax/forecasts" data-i18n="nav.forecasts">Forecasts</a><a href="/manax/crypto" data-i18n="nav.crypto">Crypto</a><a href="/manax/tickets" data-i18n="nav.tickets">Tickets</a><a href="/manax/people" data-i18n="nav.people">People</a><a href="/manax/knowledge" data-i18n="nav.knowledge">Knowledge</a><a href="/manax/coverage">Coverage</a><a href="/manax/media">Media</a><a href="/manax/logs" data-i18n="nav.logs">Logs</a><a href="/manax/profile" data-i18n="nav.profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out" data-i18n="nav.signout">Sign out</a></nav><main><h1>MANAX control plane</h1><p class="muted">Authenticated local shell for the agent Web UI, audit telemetry, interaction profile, and installable PWA controls.</p><section class="grid"><a class="tile" href="/"><strong>Agent UI</strong><span>Open the upstream Hermes WebUI through the Manax auth and audit gateway.</span></a><a class="tile" href="/manax/plans"><strong>Plans</strong><span>Manage Backlog, Staged, InProgress, and Done assistant tasks.</span></a><a class="tile" href="/manax/forecasts"><strong>Forecasts</strong><span>Track explicit event forecasts with confidence, rationale, sources, and review dates.</span></a><a class="tile" href="/manax/crypto"><strong>Crypto markets</strong><span>Review crypto asset, derivatives, stablecoin, social-volume, and developer-activity forecasts with evidence and confidence.</span></a><a class="tile" href="/manax/tickets"><strong>Tickets</strong><span>Store travel, cinema, theatre, museum, exhibition, train, bus, and flight search intents with safe purchase handoff links.</span></a><a class="tile" href="/manax/people"><strong>Entity memory</strong><span>Review people, organizations, contacts, birthdays, preferences, jurisdictions, markets, privacy policy, and duplicate suggestions.</span></a><a class="tile" href="/manax/knowledge"><strong>Knowledge graph</strong><span>Search, visualize, rebuild, import, and export the weighted local entity graph.</span></a><a class="tile" href="/manax/coverage"><strong>UI coverage matrix</strong><span>Audit which recent backend capabilities have first-class WebUI/PWA controls and which remain partial or backend-only.</span></a><a class="tile" href="/manax/media"><strong>Media and voice</strong><span>Upload files for RAG staging, inspect ASR/VAD/diarization readiness, and control browser speech output.</span></a><a class="tile" href="/manax/logs"><strong>Audit logs</strong><span>Inspect redacted request, auth, profile, supervisor, and proxy events.</span></a><a class="tile" href="/manax/profile"><strong>Interaction profile</strong><span>Review current support signals, topics, intents, preferences, and caveats.</span></a></section><section class="card wide"><h2>Runtime status</h2><pre id="status">Loading...</pre></section></main><script>fetch('/manax/api/status').then(r=>r.json()).then(j=>{document.getElementById('status').textContent=JSON.stringify(j,null,2)}).catch(e=>{document.getElementById('status').textContent=String(e)});</script></body></html>`

// signInTemplate renders the local authentication form for browser sessions.
const signInTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Sign In</title><style>` + baseCSS + `</style></head>
<body><main class="card"><h1>MANAX Sign-In</h1><p>Authenticate with username <code>manax</code> and one configured Manax token. No upstream WebUI content is shown before sign-in.</p><p class="muted">Programmatic callers should send the same token in the configured <code>X-Api-Key</code> header. Browser sessions use a signed HttpOnly cookie after login so raw tokens are not stored in JavaScript-accessible storage.</p>{{if .Error}}<p class="error">{{.Error}}</p>{{end}}<form method="post" action="{{.LoginPath}}"><label>Username<input name="username" autocomplete="username" required value="manax"></label><label>Manax token<input name="password" type="password" autocomplete="current-password" required></label><button type="submit">Sign in</button></form></main></body></html>`

// logsTemplate renders the interactive audit-log viewer used by the MANAX shell.
const logsTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Logs</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Audit logs</h1><p>Redacted, explainable JSONL events from the Manax auth gateway, audit proxy, supervisor, interaction profile, and upstream WebUI transport.</p><section class="toolbar"><label>Limit <input id="limit" type="number" min="1" max="5000" value="300"></label><label>Severity <select id="severity"><option value="">Any</option><option>info</option><option>warn</option><option>error</option></select></label><label>Category <select id="category"><option value="">Any</option><option>auth</option><option>http</option><option>profile</option><option>supervisor</option><option>llm</option><option>assistant</option><option>forecasting</option><option>ticketing</option><option>people</option><option>knowledge_graph</option><option>system</option></select></label><label>Actor <input id="actor" placeholder="auth_gateway, manax_ui, supervisor"></label><label>Route group <input id="route_group" placeholder="hermes_api, manax_control"></label><label>Search <input id="query" placeholder="path, request id, tag, explanation"></label><label>Auto refresh <select id="auto"><option value="0">Off</option><option value="5">5s</option><option value="15">15s</option><option value="60">60s</option></select></label><button id="refresh">Refresh</button><button id="pause">Pause live</button><button id="copy">Copy selected</button><button id="download">Download JSON</button></section><section id="summary" class="summary">Loading summary...</section><div id="stats" class="muted">Loading...</div><table id="table" aria-label="Audit event table"><thead><tr><th>Time</th><th>Severity</th><th>Category</th><th>Actor</th><th>Type</th><th>Route</th><th>Summary</th><th>Status</th><th>Auth</th><th>Tags</th></tr></thead><tbody></tbody></table><details open><summary>Selected/raw JSON</summary><pre id="logs">Loading...</pre></details></main><script>let lastPayload=null,selected=null,timer=null,paused=false;function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}function chip(k,v){return '<span class="pill">'+esc(k)+': '+esc(v||0)+'</span>'}function counters(o){return Object.keys(o||{}).sort().map(k=>chip(k,o[k])).join(' ')}function rowClass(e){return 'sev-'+esc(e.severity||'info')}async function load(){if(paused)return;const p=new URLSearchParams();['limit','severity','category','actor','route_group'].forEach(function(id){const v=document.getElementById(id).value;if(v)p.set(id,v)});const q=document.getElementById('query').value;if(q)p.set('q',q);const r=await fetch('/manax/api/logs?'+p.toString());const j=await r.json();lastPayload=j;const rows=(j.events||[]).slice().reverse();const f=j.forensics||{};document.getElementById('summary').innerHTML='<strong>Total:</strong> '+esc((j.summary||{}).total||0)+' '+counters((j.summary||{}).by_severity)+' '+counters((j.summary||{}).by_category)+' '+counters((j.summary||{}).by_actor)+'<br><strong>Forensics:</strong> '+((f.issues||[]).map(x=>'<span class="pill sev-'+esc(x.severity||'info')+'">'+esc(x.code)+': '+esc(x.count)+'</span>').join(' ')||'<span class="muted">no issues in loaded window</span>')+'<br><strong>Triage:</strong> '+(((j.triage||{}).recommendations||[]).map(x=>'<span class="pill">'+esc(x)+'</span>').join(' ')||'<span class="muted">no triage recommendations</span>');const retention=j.retention||{};document.getElementById('stats').textContent='Showing '+(j.returned||rows.length)+' of '+(j.available||rows.length)+' tailed events from '+j.source+'; retention '+(retention.max_log_file_bytes||0)+' bytes x '+(retention.max_log_backups||0)+' backups; updated '+new Date().toLocaleTimeString();document.getElementById('logs').textContent=JSON.stringify(selected||j,null,2);document.querySelector('#table tbody').innerHTML=rows.map(function(e,i){const explanation=e.analysis&&e.analysis.explanation?e.analysis.explanation:'';return '<tr data-index="'+i+'"><td>'+esc(e.timestamp)+'</td><td><span class="pill '+rowClass(e)+'">'+esc(e.severity||'info')+'</span></td><td>'+esc(e.category)+'</td><td>'+esc(e.actor)+'</td><td><code>'+esc(e.type)+'</code></td><td>'+esc(e.route_group||e.path||'')+'</td><td>'+esc(e.summary||e.detail||e.error||explanation||'')+'</td><td>'+esc(e.status||'')+'</td><td>'+esc(e.auth_method||'')+'</td><td>'+esc((e.tags||[]).join(', '))+'</td></tr>'}).join('');Array.from(document.querySelectorAll('#table tbody tr')).forEach(function(row){row.onclick=function(){selected=rows[Number(row.dataset.index)];document.getElementById('logs').textContent=JSON.stringify(selected,null,2);Array.from(document.querySelectorAll('#table tbody tr')).forEach(r=>r.classList.remove('selected'));row.classList.add('selected')}})}function download(){if(!lastPayload)return;const blob=new Blob([JSON.stringify(lastPayload,null,2)],{type:'application/json'});const a=document.createElement('a');a.href=URL.createObjectURL(blob);a.download='manax-audit-log-export.json';a.click();URL.revokeObjectURL(a.href)}function copySelected(){navigator.clipboard&&navigator.clipboard.writeText(JSON.stringify(selected||lastPayload||{},null,2))}function schedule(){if(timer)clearInterval(timer);const seconds=Number(document.getElementById('auto').value||0);if(seconds>0)timer=setInterval(load,seconds*1000)}document.getElementById('refresh').onclick=function(){selected=null;load()};document.getElementById('download').onclick=download;document.getElementById('copy').onclick=copySelected;document.getElementById('pause').onclick=function(){paused=!paused;this.textContent=paused?'Resume live':'Pause live'};document.getElementById('auto').onchange=schedule;['limit','severity','category'].forEach(function(id){document.getElementById(id).onchange=function(){selected=null;load()}});['actor','route_group','query'].forEach(function(id){document.getElementById(id).onkeydown=function(e){if(e.key==='Enter'){selected=null;load()}}});schedule();load();</script></body></html>`

// profileTemplate renders the interaction-profile diagnostics collected by the audit analyzer.
const profileTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Profile</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Interaction profile</h1><p>Consent-bounded support and topic signals. This is not a psychological diagnosis, not a weakness dossier, and not a basis for manipulation.</p><section id="cards" class="grid"></section><section class="card wide"><h2>Explainable recommendations</h2><div id="profile-insights" class="grid"></div></section><details open><summary>Raw profile JSON</summary><pre id="profile">Loading...</pre></details></main><script>function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}function top(o){return Object.entries(o||{}).sort((a,b)=>b[1]-a[1]).slice(0,8).map(([k,v])=>'<span class="pill">'+esc(k)+': '+esc(v)+'</span>').join(' ')}function card(title,body){return '<article class="tile"><strong>'+esc(title)+'</strong><span>'+body+'</span></article>'}fetch('/manax/api/profile').then(r=>r.json()).then(j=>{document.getElementById('profile').textContent=JSON.stringify(j,null,2);const p=j.profile||j;const st=p.current_state||{};document.getElementById('cards').innerHTML=card('Current tone',esc(st.estimated_tone||'not enough data')+'<br>'+esc(st.explanation||''))+card('Support signals',top(p.support_signal_counts))+card('Topics',top(p.topic_counts))+card('Task intents',top(p.interaction_intent_counts))+card('Preferences',top(p.operator_preference_counts))+card('Professional skills',top(p.professional_skill_counts))+card('Social context',top(p.social_context_counts))+card('Planning signals',top(p.planning_signal_counts))+card('Observations',esc(p.total_observations||0))}).catch(e=>{document.getElementById('profile').textContent=String(e)});fetch('/manax/api/profile/insights').then(r=>r.json()).then(j=>{const x=j.profile_insights||{};document.getElementById('profile-insights').innerHTML=(x.recommendations||[]).map(r=>card(r.area,esc(r.recommendation)+'<br>Evidence: '+(r.evidence||[]).map(e=>esc(e.signal)+': '+esc(e.count)).join(', '))).join('')||card('No recommendation','Not enough aggregate signal volume yet.');}).catch(e=>{document.getElementById('profile-insights').textContent=String(e)});</script></body></html>`

// plansTemplate renders the assistant plan board and task-management controls.
const plansTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Plans</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Plans / TODO</h1><p class="muted">A private assistant board for ideas, backlog, staged tasks, active work, and completed items. The API returns derived due/overdue/stale diagnostics; the persisted JSON remains the source of truth.</p><section id="plan-overview" class="grid"></section><section id="plan-error" class="error"></section><section class="card wide"><h2 id="plan-form-title">New or updated plan</h2><form id="plan-form" class="toolbar"><input id="plan-id" type="hidden"><label>Title<input id="plan-title" required placeholder="Write the email, compare product prices, prepare deployment..."></label><label>State<select id="plan-state"><option value="backlog">Backlog</option><option value="staged">Staged</option><option value="in_progress">InProgress</option><option value="done">Done</option></select></label><label>Priority<input id="plan-priority" placeholder="normal, high, critical"></label><label>Due at<input id="plan-due" type="datetime-local"></label><label>Tags<input id="plan-tags" placeholder="email, shopping, deploy"></label><label>Description<input id="plan-description" placeholder="Context, next action, constraints"></label><button type="submit">Save plan</button><button id="plan-clear" type="button">Clear form</button></form></section><section id="plan-board" class="kanban"></section><details><summary>Raw workspace payload</summary><pre id="plans-raw">Loading...</pre></details></main><script>let currentPlans=[];function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function arr(v){return String(v||'').split(',').map(x=>x.trim()).filter(Boolean)}function due(){const v=document.getElementById('plan-due').value;if(!v)return null;return new Date(v).toISOString()}function localDateTime(v){if(!v)return '';const d=new Date(v);if(Number.isNaN(d.getTime()))return '';const z=n=>String(n).padStart(2,'0');return d.getFullYear()+'-'+z(d.getMonth()+1)+'-'+z(d.getDate())+'T'+z(d.getHours())+':'+z(d.getMinutes())}function card(title,body){return '<article class="tile"><strong>'+esc(title)+'</strong><span>'+body+'</span></article>'}function renderPlanSummary(j){const p=((j.insights||{}).plans)||{};const s=p.by_state||{};document.getElementById('plan-overview').innerHTML=card('Total plans',esc(p.total||0))+card('Workflow','Backlog '+esc(s.backlog||0)+'<br>Staged '+esc(s.staged||0)+'<br>InProgress '+esc(s.in_progress||0)+'<br>Done '+esc(s.done||0))+card('Attention','Overdue '+esc(p.overdue||0)+'<br>Due soon '+esc(p.due_soon||0)+'<br>Stale '+esc(p.stale||0))+card('Priorities',Object.entries(p.by_priority||{}).map(([k,v])=>esc(k)+': '+esc(v)).join('<br>')||'No priority labels.')}function fillPlanForm(p){document.getElementById('plan-id').value=p.id||'';document.getElementById('plan-title').value=p.title||'';document.getElementById('plan-state').value=p.state||'backlog';document.getElementById('plan-priority').value=p.priority||'';document.getElementById('plan-due').value=localDateTime(p.due_at);document.getElementById('plan-tags').value=(p.tags||[]).join(', ');document.getElementById('plan-description').value=p.description||'';document.getElementById('plan-form-title').textContent=p.id?'Edit plan '+p.id:'New or updated plan';window.scrollTo({top:0,behavior:'smooth'})}async function savePlan(item){const r=await fetch('/manax/api/plans',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(item)});if(!r.ok){throw new Error(await r.text())}}async function loadPlans(){try{const r=await fetch('/manax/api/plans');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));currentPlans=j.plans||[];document.getElementById('plan-error').textContent='';document.getElementById('plans-raw').textContent=JSON.stringify(j,null,2);renderPlanSummary(j);const insights=j.plan_insights||{};const states=['backlog','staged','in_progress','done'];const names={backlog:'Backlog',staged:'Staged',in_progress:'InProgress',done:'Done'};document.getElementById('plan-board').innerHTML=states.map(st=>'<section class="lane"><h2>'+names[st]+'</h2>'+((currentPlans.filter(p=>p.state===st).map(p=>{const i=insights[p.id]||{};const due=p.due_at?'<br>Due: '+esc(p.due_at):'';const moves=states.filter(x=>x!==p.state).map(x=>'<button data-move="'+esc(x)+'" data-id="'+esc(p.id)+'">Move '+names[x]+'</button>').join('');return '<article class="item"><strong>'+esc(p.title)+'</strong><p>'+esc(p.description||'')+'</p><small>Priority: '+esc(p.priority||'none')+'<br>Review: '+esc(i.review_label||'ok')+due+'<br>Tags: '+esc((p.tags||[]).join(', ')||'none')+'</small><br><button data-edit="'+esc(p.id)+'">Edit</button>'+moves+'<button data-delete="'+esc(p.id)+'">Delete</button></article>'}).join(''))||'<p class="muted">No items.</p>')+'</section>').join('');document.querySelectorAll('button[data-edit]').forEach(b=>b.onclick=()=>fillPlanForm(currentPlans.find(p=>p.id===b.dataset.edit)||{}));document.querySelectorAll('button[data-move]').forEach(b=>b.onclick=async()=>{const item=Object.assign({},currentPlans.find(p=>p.id===b.dataset.id)||{});item.state=b.dataset.move;await savePlan(item);loadPlans()});document.querySelectorAll('button[data-delete]').forEach(b=>b.onclick=async()=>{await fetch('/manax/api/plans?id='+encodeURIComponent(b.dataset.delete),{method:'DELETE'});loadPlans()})}catch(e){document.getElementById('plan-error').textContent=String(e)}}document.getElementById('plan-form').onsubmit=async e=>{e.preventDefault();const body={id:document.getElementById('plan-id').value,title:document.getElementById('plan-title').value,state:document.getElementById('plan-state').value,priority:document.getElementById('plan-priority').value,description:document.getElementById('plan-description').value,tags:arr(document.getElementById('plan-tags').value),due_at:due()};try{await savePlan(body);e.target.reset();document.getElementById('plan-form-title').textContent='New or updated plan';loadPlans()}catch(err){document.getElementById('plan-error').textContent=String(err)}};document.getElementById('plan-clear').onclick=()=>{document.getElementById('plan-form').reset();document.getElementById('plan-id').value='';document.getElementById('plan-form-title').textContent='New or updated plan'};loadPlans();</script></body></html>`

// forecastsTemplate renders explicit forecasts and live source-ingestion diagnostics.
const forecastsTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Forecasts</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Forecasts</h1><p class="muted">Explicit forecasts, autonomous source ingestion, watch presets, entity canonicalization, and labeled outcomes used for empirical calibration.</p><section id="forecast-overview" class="grid"></section><section id="forecast-error" class="error"></section><section class="card wide"><h2>Live source ingestion</h2><p class="muted">The ingestion layer normalizes public and configured commercial signals into explainable forecast records with provenance, deduplication, calibration, source health, and review scheduling.</p><button id="forecasting-run" type="button">Run live ingestion now</button><pre id="forecasting-status">Loading...</pre></section><section class="card wide"><h2>Form-based watch preset editor</h2><p class="muted">These forms append runtime presets to the JSON file. Static deployment config remains authoritative and is merged with these presets at each ingestion run.</p><h3>Weather and alerts</h3><form id="preset-weather-form" class="toolbar"><label>Name<input id="preset-weather-name" placeholder="Chisinau weather"></label><label>Latitude<input id="preset-weather-lat" type="number" step="0.0001" placeholder="47.0105"></label><label>Longitude<input id="preset-weather-lon" type="number" step="0.0001" placeholder="28.8638"></label><label>Timezone<input id="preset-weather-tz" placeholder="Europe/Chisinau"></label><button type="submit">Add weather watch</button></form><form id="preset-alert-form" class="toolbar"><label>Name<input id="preset-alert-name" placeholder="Weather alerts"></label><label>Latitude<input id="preset-alert-lat" type="number" step="0.0001"></label><label>Longitude<input id="preset-alert-lon" type="number" step="0.0001"></label><label>Language<input id="preset-alert-lang" placeholder="en"></label><button type="submit">Add OpenWeather alert watch</button></form><h3>Markets and releases</h3><form id="preset-crypto-form" class="toolbar"><label>CoinGecko ID<input id="preset-crypto-id" placeholder="bitcoin"></label><label>Display symbol<input id="preset-crypto-symbol" placeholder="BTC"></label><button type="submit">Add CoinGecko watch</button></form><form id="preset-coincap-form" class="toolbar"><label>CoinCap ID<input id="preset-coincap-id" placeholder="bitcoin"></label><label>Display symbol<input id="preset-coincap-symbol" placeholder="BTC"></label><button type="submit">Add CoinCap fallback watch</button></form><form id="preset-binance-form" class="toolbar"><label>Binance symbol<input id="preset-binance-symbol" placeholder="BTCUSDT"></label><label>Name<input id="preset-binance-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-binance-horizon" placeholder="24h"></label><button type="submit">Add Binance crypto watch</button></form><form id="preset-coinbase-form" class="toolbar"><label>Coinbase product<input id="preset-coinbase-product" placeholder="BTC-USD"></label><label>Name<input id="preset-coinbase-name" placeholder="Bitcoin/USD"></label><label>Horizon<input id="preset-coinbase-horizon" placeholder="24h"></label><button type="submit">Add Coinbase Exchange watch</button></form><form id="preset-kraken-form" class="toolbar"><label>Kraken pair<input id="preset-kraken-pair" placeholder="XBTUSD"></label><label>Name<input id="preset-kraken-name" placeholder="Bitcoin/USD"></label><label>Horizon<input id="preset-kraken-horizon" placeholder="24h"></label><button type="submit">Add Kraken crypto watch</button></form><form id="preset-coinpaprika-form" class="toolbar"><label>CoinPaprika ID<input id="preset-coinpaprika-id" placeholder="btc-bitcoin"></label><label>Symbol<input id="preset-coinpaprika-symbol" placeholder="BTC"></label><label>Name<input id="preset-coinpaprika-name" placeholder="Bitcoin"></label><button type="submit">Add CoinPaprika watch</button></form><form id="preset-coinlore-form" class="toolbar"><label>CoinLore ID<input id="preset-coinlore-id" placeholder="90"></label><label>Symbol<input id="preset-coinlore-symbol" placeholder="BTC"></label><label>Name<input id="preset-coinlore-name" placeholder="Bitcoin"></label><button type="submit">Add CoinLore watch</button></form><form id="preset-defillama-form" class="toolbar"><label>DefiLlama coin ID<input id="preset-defillama-id" placeholder="coingecko:bitcoin"></label><label>Symbol<input id="preset-defillama-symbol" placeholder="BTC"></label><label>Name<input id="preset-defillama-name" placeholder="Bitcoin"></label><button type="submit">Add DefiLlama price watch</button></form><form id="preset-cryptocompare-form" class="toolbar"><label>CryptoCompare symbol<input id="preset-cryptocompare-symbol" placeholder="BTC"></label><label>Name<input id="preset-cryptocompare-name" placeholder="Bitcoin"></label><label>Quote<input id="preset-cryptocompare-quote" placeholder="USD"></label><button type="submit">Add CryptoCompare free-tier watch</button></form><form id="preset-okx-form" class="toolbar"><label>OKX instrument<input id="preset-okx-symbol" placeholder="BTC-USDT"></label><label>Name<input id="preset-okx-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-okx-horizon" placeholder="24h"></label><button type="submit">Add OKX watch</button></form><form id="preset-kucoin-form" class="toolbar"><label>KuCoin symbol<input id="preset-kucoin-symbol" placeholder="BTC-USDT"></label><label>Name<input id="preset-kucoin-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-kucoin-horizon" placeholder="24h"></label><button type="submit">Add KuCoin watch</button></form><form id="preset-bybit-form" class="toolbar"><label>Bybit symbol<input id="preset-bybit-symbol" placeholder="BTCUSDT"></label><label>Name<input id="preset-bybit-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-bybit-horizon" placeholder="24h"></label><button type="submit">Add Bybit watch</button></form><form id="preset-bitfinex-form" class="toolbar"><label>Bitfinex symbol<input id="preset-bitfinex-symbol" placeholder="tBTCUSD"></label><label>Name<input id="preset-bitfinex-name" placeholder="Bitcoin/USD"></label><label>Horizon<input id="preset-bitfinex-horizon" placeholder="24h"></label><button type="submit">Add Bitfinex watch</button></form><form id="preset-bitstamp-form" class="toolbar"><label>Bitstamp market<input id="preset-bitstamp-symbol" placeholder="btcusd"></label><label>Name<input id="preset-bitstamp-name" placeholder="Bitcoin/USD"></label><label>Horizon<input id="preset-bitstamp-horizon" placeholder="24h"></label><button type="submit">Add Bitstamp watch</button></form><form id="preset-gateio-form" class="toolbar"><label>Gate.io pair<input id="preset-gateio-symbol" placeholder="BTC_USDT"></label><label>Name<input id="preset-gateio-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-gateio-horizon" placeholder="24h"></label><button type="submit">Add Gate.io watch</button></form><form id="preset-mexc-form" class="toolbar"><label>MEXC symbol<input id="preset-mexc-symbol" placeholder="BTCUSDT"></label><label>Name<input id="preset-mexc-name" placeholder="Bitcoin/USDT"></label><label>Horizon<input id="preset-mexc-horizon" placeholder="24h"></label><button type="submit">Add MEXC watch</button></form><form id="preset-coinmarketcap-form" class="toolbar"><label>CoinMarketCap symbol<input id="preset-coinmarketcap-symbol" placeholder="BTC"></label><label>Name<input id="preset-coinmarketcap-name" placeholder="Bitcoin"></label><label>Quote<input id="preset-coinmarketcap-quote" placeholder="USD"></label><button type="submit">Add CoinMarketCap free-plan watch</button></form><h3>Derivatives and on-chain liquidity</h3><form id="preset-binance-futures-form" class="toolbar"><label>Binance Futures symbol<input id="preset-binance-futures-symbol" placeholder="BTCUSDT"></label><label>Name<input id="preset-binance-futures-name" placeholder="Bitcoin USD-M perpetual"></label><label>Horizon<input id="preset-binance-futures-horizon" placeholder="8h"></label><button type="submit">Add Binance futures watch</button></form><form id="preset-bybit-derivatives-form" class="toolbar"><label>Bybit derivatives symbol<input id="preset-bybit-derivatives-symbol" placeholder="BTCUSDT"></label><label>Name<input id="preset-bybit-derivatives-name" placeholder="Bitcoin USDT perpetual"></label><label>Category<input id="preset-bybit-derivatives-category" placeholder="linear"></label><label>Horizon<input id="preset-bybit-derivatives-horizon" placeholder="8h"></label><button type="submit">Add Bybit derivatives watch</button></form><form id="preset-okx-derivatives-form" class="toolbar"><label>OKX instrument<input id="preset-okx-derivatives-symbol" placeholder="BTC-USDT-SWAP"></label><label>Name<input id="preset-okx-derivatives-name" placeholder="Bitcoin USDT swap"></label><label>Category<input id="preset-okx-derivatives-category" placeholder="SWAP"></label><label>Horizon<input id="preset-okx-derivatives-horizon" placeholder="8h"></label><button type="submit">Add OKX derivatives watch</button></form><form id="preset-defillama-stablecoin-form" class="toolbar"><label>Stablecoin ID<input id="preset-defillama-stablecoin-id" placeholder="1"></label><label>Symbol<input id="preset-defillama-stablecoin-symbol" placeholder="USDT"></label><label>Name<input id="preset-defillama-stablecoin-name" placeholder="Tether"></label><label>Chain<input id="preset-defillama-stablecoin-chain" placeholder="optional"></label><button type="submit">Add stablecoin-flow watch</button></form><form id="preset-defillama-tvl-form" class="toolbar"><label>Protocol slug<input id="preset-defillama-tvl-slug" placeholder="aave"></label><label>Name<input id="preset-defillama-tvl-name" placeholder="Aave"></label><label>Horizon<input id="preset-defillama-tvl-horizon" placeholder="24h"></label><button type="submit">Add protocol TVL watch</button></form><form id="preset-market-form" class="toolbar"><label>Market symbol<input id="preset-market-symbol" placeholder="MSFT"></label><label>Name<input id="preset-market-name" placeholder="Microsoft"></label><label>Horizon<input id="preset-market-horizon" placeholder="1 trading day"></label><button type="submit">Add Alpha Vantage watch</button></form><form id="preset-finnhub-form" class="toolbar"><label>Finnhub symbol<input id="preset-finnhub-symbol" placeholder="MSFT"></label><label>Name<input id="preset-finnhub-name" placeholder="Microsoft"></label><label>Horizon<input id="preset-finnhub-horizon" placeholder="1 trading day"></label><button type="submit">Add Finnhub watch</button></form><form id="preset-fx-form" class="toolbar"><label>Base<input id="preset-fx-base" placeholder="USD"></label><label>Quote<input id="preset-fx-quote" placeholder="EUR"></label><label>Name<input id="preset-fx-name" placeholder="USD/EUR"></label><label>Horizon<input id="preset-fx-horizon" placeholder="24h"></label><button type="submit">Add keyless FX watch</button></form><h3>Public institutions, incidents, labor, vulnerabilities, and research</h3><form id="preset-usgs-form" class="toolbar"><label>Name<input id="preset-usgs-name" placeholder="M4.5+ global earthquakes"></label><label>Feed path<input id="preset-usgs-path" placeholder="/earthquakes/feed/v1.0/summary/4.5_day.geojson"></label><label>Min magnitude<input id="preset-usgs-min" type="number" step="0.1" placeholder="4.5"></label><label>Max items<input id="preset-usgs-max" type="number" min="1" max="100" value="20"></label><button type="submit">Add USGS earthquake watch</button></form><form id="preset-nws-form" class="toolbar"><label>NWS area<input id="preset-nws-area" placeholder="CA"></label><label>Name<input id="preset-nws-name" placeholder="California active alerts"></label><label>User-Agent<input id="preset-nws-agent" placeholder="Manax-AgentStack-LiveForecasting/1.1"></label><button type="submit">Add NWS alert watch</button></form><form id="preset-worldbank-form" class="toolbar"><label>Country<input id="preset-worldbank-country" placeholder="US"></label><label>Indicator<input id="preset-worldbank-indicator" placeholder="NY.GDP.MKTP.KD.ZG"></label><label>Name<input id="preset-worldbank-name" placeholder="US GDP growth"></label><button type="submit">Add World Bank watch</button></form><form id="preset-bls-form" class="toolbar"><label>BLS series<input id="preset-bls-series" placeholder="LNS14000000"></label><label>Name<input id="preset-bls-name" placeholder="US unemployment rate"></label><button type="submit">Add BLS labor watch</button></form><form id="preset-fred-form" class="toolbar"><label>FRED series<input id="preset-fred-series" placeholder="UNRATE"></label><label>Name<input id="preset-fred-name" placeholder="US unemployment rate"></label><button type="submit">Add FRED economic watch</button></form><form id="preset-nvd-form" class="toolbar"><label>Name<input id="preset-nvd-name" placeholder="OpenSSL CVEs"></label><label>Keyword<input id="preset-nvd-keyword" placeholder="OpenSSL"></label><label>CVSS min<input id="preset-nvd-cvss" type="number" step="0.1" value="7.0"></label><button type="submit">Add NVD CVE watch</button></form><form id="preset-reliefweb-form" class="toolbar"><label>Name<input id="preset-reliefweb-name" placeholder="Sudan humanitarian reports"></label><label>Query<input id="preset-reliefweb-query" placeholder="conflict displacement"></label><label>Country<input id="preset-reliefweb-country" placeholder="Sudan"></label><button type="submit">Add ReliefWeb watch</button></form><form id="preset-arxiv-form" class="toolbar"><label>Name<input id="preset-arxiv-name" placeholder="LLM agents research"></label><label>Search query<input id="preset-arxiv-query" placeholder="all:LLM agents"></label><label>Max results<input id="preset-arxiv-max" type="number" min="1" max="50" value="10"></label><button type="submit">Add arXiv research watch</button></form><form id="preset-github-form" class="toolbar"><label>Owner<input id="preset-github-owner" placeholder="openai"></label><label>Repository<input id="preset-github-repo" placeholder="openai-python"></label><button type="submit">Add GitHub release watch</button></form><h3>News and structured feeds</h3><form id="preset-gdelt-form" class="toolbar"><label>Name<input id="preset-gdelt-name" placeholder="government crisis"></label><label>Query<input id="preset-gdelt-query" placeholder="government crisis Moldova"></label><label>Horizon<input id="preset-gdelt-horizon" placeholder="7 days"></label><label>Max records<input id="preset-gdelt-max" type="number" min="1" max="250" value="50"></label><button type="submit">Add GDELT watch</button></form><form id="preset-feed-form" class="toolbar"><label>Name<input id="preset-feed-name" placeholder="Commercial geopolitical feed"></label><label>Kind<input id="preset-feed-kind" placeholder="geopolitical_risk_feed"></label><label>URL<input id="preset-feed-url" placeholder="https://provider.example/api/events"></label><label>API key env<input id="preset-feed-key-env" placeholder="PROVIDER_API_KEY"></label><label>Auth header<input id="preset-feed-auth-header" placeholder="Authorization"></label><label>Auth scheme<input id="preset-feed-auth-scheme" placeholder="Bearer"></label><label>Items path<input id="preset-feed-items-path" placeholder="data.events"></label><label>Title path<input id="preset-feed-title-path" placeholder="title"></label><label>Summary path<input id="preset-feed-summary-path" placeholder="summary"></label><label>Subject path<input id="preset-feed-subject-path" placeholder="country"></label><label>URL path<input id="preset-feed-url-path" placeholder="url"></label><label>Probability path<input id="preset-feed-prob-path" placeholder="probability"></label><label>Confidence path<input id="preset-feed-conf-path" placeholder="confidence"></label><label>Published-at path<input id="preset-feed-time-path" placeholder="published_at"></label><label>Signals<input id="preset-feed-signals" placeholder="conflict, government"></label><button type="button" id="preset-feed-preview">Validate structured feed</button><button type="submit">Add structured feed</button></form><h3>Entity aliases</h3><form id="preset-entity-form" class="toolbar"><label>Canonical subject<input id="preset-entity-canonical" placeholder="Moldova government"></label><label>Aliases<input id="preset-entity-aliases" placeholder="Republic of Moldova cabinet, Moldovan government"></label><label>Tags<input id="preset-entity-tags" placeholder="country:MD, politics"></label><button type="submit">Add entity alias group</button></form><pre id="preset-form-status">No form change yet.</pre></section><section class="card wide"><h2>Runtime watch presets JSON</h2><p class="muted">Raw editor for advanced changes. The form editor above writes into the same document.</p><textarea id="forecasting-presets" rows="16" style="width:100%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #475569;background:#020617;color:#e5e7eb;font-family:ui-monospace,SFMono-Regular,Consolas,monospace"></textarea><button id="forecasting-presets-load" type="button">Reload presets</button><button id="forecasting-presets-save" type="button">Save presets</button><pre id="forecasting-presets-status">Loading...</pre></section><section class="card wide"><h2>Runtime entity aliases JSON</h2><p class="muted">Canonicalization groups reduce duplicate forecasts when different sources use different names for the same event, region, asset, or organization.</p><textarea id="forecasting-entities" rows="10" style="width:100%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #475569;background:#020617;color:#e5e7eb;font-family:ui-monospace,SFMono-Regular,Consolas,monospace"></textarea><button id="forecasting-entities-load" type="button">Reload aliases</button><button id="forecasting-entities-save" type="button">Save aliases</button><pre id="forecasting-entities-status">Loading...</pre></section><section class="card wide"><h2>Labeled outcomes and calibration evidence</h2><p class="muted">Outcome labels are used by the empirical calibration layer. They are factual resolution records, not model predictions.</p><form id="outcome-form" class="toolbar"><input id="outcome-id" type="hidden"><label>Forecast ID<input id="outcome-forecast-id" placeholder="forecast id"></label><label>Dedupe key<input id="outcome-dedupe-key" placeholder="source:subject:signal"></label><label>Source kind<input id="outcome-source-kind" placeholder="gdelt_news"></label><label>Subject<input id="outcome-subject" placeholder="canonical subject"></label><label>Signal<input id="outcome-signal" placeholder="signal name"></label><label>Predicted probability<input id="outcome-probability" type="number" min="0" max="1" step="0.01"></label><label>Predicted confidence<input id="outcome-confidence" type="number" min="0" max="1" step="0.01"></label><label>Happened<select id="outcome-happened"><option value="true">true</option><option value="false">false</option></select></label><label>Observed at<input id="outcome-observed-at" type="datetime-local"></label><label>Note<input id="outcome-note" placeholder="resolution note"></label><button type="submit">Save outcome label</button><button id="outcome-clear" type="button">Clear outcome</button></form><pre id="outcomes-status">Loading...</pre><details><summary>Raw outcomes</summary><pre id="outcomes-raw">Loading...</pre></details></section><section class="card wide"><h2 id="forecast-form-title">New or updated forecast</h2><form id="forecast-form" class="toolbar"><input id="forecast-id" type="hidden"><label>Topic<input id="forecast-topic" required placeholder="fuel prices, Gemini release, conflict risk, weather..."></label><label>State<select id="forecast-state"><option value="watching">Watching</option><option value="active">Active</option><option value="resolved">Resolved</option><option value="archived">Archived</option></select></label><label>Horizon<input id="forecast-horizon" placeholder="24h, this week, Q3, 12 months"></label><label>Confidence<input id="forecast-confidence" type="number" min="0" max="1" step="0.01" value="0.50"></label><label>Probability<input id="forecast-probability" type="number" min="0" max="1" step="0.01" placeholder="optional"></label><label>Next review<input id="forecast-next-review" type="datetime-local"></label><label>Signals<input id="forecast-signals" placeholder="trend, volatility, source_disagreement"></label><label>Sources<input id="forecast-sources" placeholder="Label|https://source|note; Another source|https://..."></label><label>Rationale<input id="forecast-rationale" placeholder="Why this confidence/probability is assigned"></label><label>Outcome<input id="forecast-outcome" placeholder="Resolution result, if known"></label><button type="submit">Save forecast</button><button id="forecast-clear" type="button">Clear form</button></form></section><section id="forecast-list" class="grid"></section><details><summary>Raw forecast workspace</summary><pre id="forecasts-raw">Loading...</pre></details></main><script>
let currentForecasts=[];let currentPresets={};function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}function arr(v){return String(v||'').split(',').map(function(x){return x.trim()}).filter(Boolean)}function num(id){const v=document.getElementById(id).value;return v===''?0:Number(v)}function optionalNum(id){const v=document.getElementById(id).value;return v===''?null:Number(v)}function sources(v){return String(v||'').split(';').map(function(x){return x.trim()}).filter(Boolean).map(function(x){const p=x.split('|');return {label:p[0]||'',url:p[1]||'',note:p[2]||''}})}function sourcesText(s){return (s||[]).map(function(x){return [x.label||'',x.url||'',x.note||''].join('|')}).join('; ')}function dateOrNull(id){const v=document.getElementById(id).value;if(!v)return null;return new Date(v).toISOString()}function localDateTime(v){if(!v)return '';const d=new Date(v);if(Number.isNaN(d.getTime()))return '';const z=function(n){return String(n).padStart(2,'0')};return d.getFullYear()+'-'+z(d.getMonth()+1)+'-'+z(d.getDate())+'T'+z(d.getHours())+':'+z(d.getMinutes())}function card(title,body){return '<article class="tile"><strong>'+esc(title)+'</strong><span>'+body+'</span></article>'}function ensurePresets(){currentPresets=currentPresets||{};['weatherLocations','cryptoAssets','githubRepositories','gdeltQueries','weatherAlertLocations','marketSymbols','finnhubMarketSymbols','coinCapCryptoAssets','binanceCryptoSymbols','coinbaseCryptoProducts','krakenCryptoPairs','coinPaprikaCryptoAssets','coinloreCryptoAssets','defiLlamaCryptoCoins','cryptoCompareCryptoAssets','currencyPairs','usgsEarthquakeFeeds','nwsAlertRegions','worldBankIndicators','blsSeries','fredSeries','nvdQueries','reliefWebQueries','arxivQueries','structuredFeeds','entityAliases'].forEach(function(k){if(!Array.isArray(currentPresets[k]))currentPresets[k]=[]});return currentPresets}function syncPresetText(){document.getElementById('forecasting-presets').value=JSON.stringify(ensurePresets(),null,2)}async function savePresetsObject(){const r=await fetch('/manax/api/forecasting/presets',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(ensurePresets())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));currentPresets=j.presets||{};syncPresetText();document.getElementById('forecasting-presets-status').textContent=JSON.stringify({counts:j.counts,file:j.file,saved:true},null,2);await loadForecasting()}function addPreset(key,item){ensurePresets()[key].push(item);syncPresetText();return savePresetsObject()}function renderForecastSummary(j){const f=((j.insights||{}).forecasts)||{};const s=f.by_state||{};const g=f.by_evidence_grade||{};document.getElementById('forecast-overview').innerHTML=card('Total forecasts',esc(f.total||0))+card('Lifecycle','Watching '+esc(s.watching||0)+'<br>Active '+esc(s.active||0)+'<br>Resolved '+esc(s.resolved||0)+'<br>Archived '+esc(s.archived||0))+card('Review pressure','Due '+esc(f.review_due||0)+'<br>Overdue '+esc(f.review_overdue||0)+'<br>Without sources '+esc(f.without_sources||0)+'<br>Without rationale '+esc(f.without_rationale||0))+card('Grounding','Ungrounded '+esc(g.ungrounded||0)+'<br>Weak '+esc(g.weak||0)+'<br>Moderate '+esc(g.moderate||0)+'<br>Strong '+esc(g.strong||0))}async function loadForecasting(){try{const r=await fetch('/manax/api/forecasting');const j=await r.json();document.getElementById('forecasting-status').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('forecasting-status').textContent=String(e)}}async function runForecasting(){const b=document.getElementById('forecasting-run');b.disabled=true;b.textContent='Running...';try{const r=await fetch('/manax/api/forecasting',{method:'POST'});const j=await r.json();document.getElementById('forecasting-status').textContent=JSON.stringify(j,null,2);await loadForecasts();await loadForecasting();await loadOutcomes()}catch(e){document.getElementById('forecasting-status').textContent=String(e)}finally{b.disabled=false;b.textContent='Run live ingestion now'}}async function loadPresets(){try{const r=await fetch('/manax/api/forecasting/presets');const j=await r.json();currentPresets=j.presets||{};syncPresetText();document.getElementById('forecasting-presets-status').textContent=JSON.stringify({counts:j.counts,file:j.file},null,2)}catch(e){document.getElementById('forecasting-presets-status').textContent=String(e)}}async function savePresets(){const b=document.getElementById('forecasting-presets-save');b.disabled=true;b.textContent='Saving...';try{currentPresets=JSON.parse(document.getElementById('forecasting-presets').value||'{}');await savePresetsObject()}catch(e){document.getElementById('forecasting-presets-status').textContent=String(e)}finally{b.disabled=false;b.textContent='Save presets'}}async function loadEntities(){try{const r=await fetch('/manax/api/forecasting/entities');const j=await r.json();document.getElementById('forecasting-entities').value=JSON.stringify(j.entity_aliases||{},null,2);document.getElementById('forecasting-entities-status').textContent=JSON.stringify({file:j.file,aliases:((j.entity_aliases||{}).aliases||[]).length},null,2)}catch(e){document.getElementById('forecasting-entities-status').textContent=String(e)}}async function saveEntities(){try{const body=JSON.parse(document.getElementById('forecasting-entities').value||'{}');const r=await fetch('/manax/api/forecasting/entities',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('forecasting-entities').value=JSON.stringify(j.entity_aliases||{},null,2);document.getElementById('forecasting-entities-status').textContent=JSON.stringify({file:j.file,saved:true,aliases:((j.entity_aliases||{}).aliases||[]).length},null,2);await loadForecasting()}catch(e){document.getElementById('forecasting-entities-status').textContent=String(e)}}async function loadOutcomes(){try{const r=await fetch('/manax/api/forecasting/outcomes');const j=await r.json();document.getElementById('outcomes-raw').textContent=JSON.stringify(j,null,2);document.getElementById('outcomes-status').textContent=JSON.stringify({summary:j.summary,file:j.file},null,2)}catch(e){document.getElementById('outcomes-status').textContent=String(e)}}async function saveOutcome(body){const r=await fetch('/manax/api/forecasting/outcomes',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('outcomes-status').textContent=JSON.stringify({saved:j.outcome},null,2);await loadOutcomes();await loadForecasting()}function fillOutcomeForm(f){document.getElementById('outcome-id').value='';document.getElementById('outcome-forecast-id').value=f.id||'';document.getElementById('outcome-dedupe-key').value=f.dedupe_key||'';document.getElementById('outcome-source-kind').value=f.source_kind||'';document.getElementById('outcome-subject').value=f.subject||f.topic||'';document.getElementById('outcome-signal').value=(f.signals||[])[0]||'';document.getElementById('outcome-probability').value=f.probability==null?'':f.probability;document.getElementById('outcome-confidence').value=f.confidence==null?'':f.confidence;document.getElementById('outcome-observed-at').value=localDateTime(new Date().toISOString());document.getElementById('outcome-note').value='';window.scrollTo({top:0,behavior:'smooth'})}function fillForecastForm(f){document.getElementById('forecast-id').value=f.id||'';document.getElementById('forecast-topic').value=f.topic||'';document.getElementById('forecast-state').value=f.state||'watching';document.getElementById('forecast-horizon').value=f.horizon||'';document.getElementById('forecast-confidence').value=f.confidence==null?'0.50':f.confidence;document.getElementById('forecast-probability').value=f.probability==null?'':f.probability;document.getElementById('forecast-next-review').value=localDateTime(f.next_review_at);document.getElementById('forecast-signals').value=(f.signals||[]).join(', ');document.getElementById('forecast-sources').value=sourcesText(f.sources);document.getElementById('forecast-rationale').value=f.rationale||'';document.getElementById('forecast-outcome').value=f.outcome||'';document.getElementById('forecast-form-title').textContent=f.id?'Edit forecast '+f.id:'New or updated forecast';window.scrollTo({top:0,behavior:'smooth'})}async function saveForecast(item){const r=await fetch('/manax/api/forecasts',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(item)});if(!r.ok){throw new Error(await r.text())}}async function loadForecasts(){try{const r=await fetch('/manax/api/forecasts');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));currentForecasts=j.forecasts||[];document.getElementById('forecast-error').textContent='';document.getElementById('forecasts-raw').textContent=JSON.stringify(j,null,2);renderForecastSummary(j);const insights=j.forecast_insights||{};document.getElementById('forecast-list').innerHTML=currentForecasts.map(function(f){const i=insights[f.id]||{};const probability=f.probability==null?'-':f.probability;return '<article class="tile"><strong>'+esc(f.topic)+'</strong><span>State: '+esc(f.state)+'<br>Confidence: '+esc(f.confidence)+' ('+esc(i.confidence_band||'')+') Probability: '+esc(probability)+'<br>Grounding: '+esc(i.evidence_grade||'unknown')+'; Review: '+esc(i.review_label||'ok')+'<br>Origin: '+esc(f.origin||'manual')+' Source: '+esc(f.source_kind||'')+'<br>Subject: '+esc(f.subject||'')+'<br>Horizon: '+esc(f.horizon||'')+'<br>Sources: '+esc(i.source_count||0)+' Signals: '+esc((f.signals||[]).join(', ')||'none')+'</span><p>'+esc(f.rationale||'No rationale yet.')+'</p><details><summary>Sources, reasoning, outcome, provenance</summary><pre>'+esc(JSON.stringify({sources:f.sources||[],origin:f.origin||'',source_kind:f.source_kind||'',subject:f.subject||'',dedupe_key:f.dedupe_key||'',evidence_fingerprint:f.evidence_fingerprint||'',last_observed_at:f.last_observed_at||null,rationale:f.rationale||'',outcome:f.outcome||'',next_review_at:f.next_review_at||null,diagnostics:i},null,2))+'</pre></details><button data-edit="'+esc(f.id)+'">Edit</button><button data-label="'+esc(f.id)+'">Label outcome</button><button data-resolve="'+esc(f.id)+'">Resolve</button><button data-archive="'+esc(f.id)+'">Archive</button><button data-delete="'+esc(f.id)+'">Delete</button></article>'}).join('')||'<p class="muted">No forecasts yet.</p>';document.querySelectorAll('button[data-edit]').forEach(function(b){b.onclick=function(){fillForecastForm(currentForecasts.find(function(f){return f.id===b.dataset.edit})||{})}});document.querySelectorAll('button[data-label]').forEach(function(b){b.onclick=function(){fillOutcomeForm(currentForecasts.find(function(f){return f.id===b.dataset.label})||{})}});document.querySelectorAll('button[data-resolve]').forEach(function(b){b.onclick=async function(){const item=Object.assign({},currentForecasts.find(function(f){return f.id===b.dataset.resolve})||{});item.state='resolved';await saveForecast(item);loadForecasts()}});document.querySelectorAll('button[data-archive]').forEach(function(b){b.onclick=async function(){const item=Object.assign({},currentForecasts.find(function(f){return f.id===b.dataset.archive})||{});item.state='archived';await saveForecast(item);loadForecasts()}});document.querySelectorAll('button[data-delete]').forEach(function(b){b.onclick=async function(){await fetch('/manax/api/forecasts?id='+encodeURIComponent(b.dataset.delete),{method:'DELETE'});loadForecasts()}})}catch(e){document.getElementById('forecast-error').textContent=String(e)}}
document.getElementById('forecast-form').onsubmit=async function(e){e.preventDefault();const prob=document.getElementById('forecast-probability').value;const body={id:document.getElementById('forecast-id').value,topic:document.getElementById('forecast-topic').value,state:document.getElementById('forecast-state').value,horizon:document.getElementById('forecast-horizon').value,confidence:Number(document.getElementById('forecast-confidence').value),probability:prob===''?null:Number(prob),next_review_at:dateOrNull('forecast-next-review'),signals:arr(document.getElementById('forecast-signals').value),sources:sources(document.getElementById('forecast-sources').value),rationale:document.getElementById('forecast-rationale').value,outcome:document.getElementById('forecast-outcome').value};try{await saveForecast(body);e.target.reset();document.getElementById('forecast-confidence').value='0.50';document.getElementById('forecast-form-title').textContent='New or updated forecast';loadForecasts()}catch(err){document.getElementById('forecast-error').textContent=String(err)}};
document.getElementById('outcome-form').onsubmit=async function(e){e.preventDefault();const body={id:document.getElementById('outcome-id').value,forecast_id:document.getElementById('outcome-forecast-id').value,dedupe_key:document.getElementById('outcome-dedupe-key').value,source_kind:document.getElementById('outcome-source-kind').value,subject:document.getElementById('outcome-subject').value,signal:document.getElementById('outcome-signal').value,predicted_probability:optionalNum('outcome-probability'),predicted_confidence:optionalNum('outcome-confidence'),happened:document.getElementById('outcome-happened').value==='true',observed_at:dateOrNull('outcome-observed-at')||new Date().toISOString(),note:document.getElementById('outcome-note').value};try{await saveOutcome(body);e.target.reset()}catch(err){document.getElementById('outcomes-status').textContent=String(err)}};
document.getElementById('preset-weather-form').onsubmit=function(e){e.preventDefault();addPreset('weatherLocations',{name:document.getElementById('preset-weather-name').value,latitude:num('preset-weather-lat'),longitude:num('preset-weather-lon'),timezone:document.getElementById('preset-weather-tz').value}).then(function(){document.getElementById('preset-form-status').textContent='weather watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-alert-form').onsubmit=function(e){e.preventDefault();addPreset('weatherAlertLocations',{name:document.getElementById('preset-alert-name').value,latitude:num('preset-alert-lat'),longitude:num('preset-alert-lon'),language:document.getElementById('preset-alert-lang').value}).then(function(){document.getElementById('preset-form-status').textContent='weather alert watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-crypto-form').onsubmit=function(e){e.preventDefault();addPreset('cryptoAssets',{id:document.getElementById('preset-crypto-id').value,symbol:document.getElementById('preset-crypto-symbol').value}).then(function(){document.getElementById('preset-form-status').textContent='CoinGecko crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-coincap-form').onsubmit=function(e){e.preventDefault();addPreset('coinCapCryptoAssets',{id:document.getElementById('preset-coincap-id').value,symbol:document.getElementById('preset-coincap-symbol').value}).then(function(){document.getElementById('preset-form-status').textContent='CoinCap fallback crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-binance-form').onsubmit=function(e){e.preventDefault();addPreset('binanceCryptoSymbols',{symbol:document.getElementById('preset-binance-symbol').value,name:document.getElementById('preset-binance-name').value,horizon:document.getElementById('preset-binance-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='Binance crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-coinbase-form').onsubmit=function(e){e.preventDefault();addPreset('coinbaseCryptoProducts',{symbol:document.getElementById('preset-coinbase-product').value,name:document.getElementById('preset-coinbase-name').value,horizon:document.getElementById('preset-coinbase-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='Coinbase Exchange crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-kraken-form').onsubmit=function(e){e.preventDefault();addPreset('krakenCryptoPairs',{symbol:document.getElementById('preset-kraken-pair').value,name:document.getElementById('preset-kraken-name').value,horizon:document.getElementById('preset-kraken-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='Kraken crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-coinpaprika-form').onsubmit=function(e){e.preventDefault();addPreset('coinPaprikaCryptoAssets',{id:document.getElementById('preset-coinpaprika-id').value,symbol:document.getElementById('preset-coinpaprika-symbol').value,name:document.getElementById('preset-coinpaprika-name').value,quoteCurrency:'USD'}).then(function(){document.getElementById('preset-form-status').textContent='CoinPaprika crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-coinlore-form').onsubmit=function(e){e.preventDefault();addPreset('coinloreCryptoAssets',{id:document.getElementById('preset-coinlore-id').value,symbol:document.getElementById('preset-coinlore-symbol').value,name:document.getElementById('preset-coinlore-name').value,quoteCurrency:'USD'}).then(function(){document.getElementById('preset-form-status').textContent='CoinLore crypto watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-defillama-form').onsubmit=function(e){e.preventDefault();addPreset('defiLlamaCryptoCoins',{id:document.getElementById('preset-defillama-id').value,symbol:document.getElementById('preset-defillama-symbol').value,name:document.getElementById('preset-defillama-name').value,quoteCurrency:'USD'}).then(function(){document.getElementById('preset-form-status').textContent='DefiLlama crypto price watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-cryptocompare-form').onsubmit=function(e){e.preventDefault();addPreset('cryptoCompareCryptoAssets',{symbol:document.getElementById('preset-cryptocompare-symbol').value,name:document.getElementById('preset-cryptocompare-name').value,quoteCurrency:document.getElementById('preset-cryptocompare-quote').value||'USD'}).then(function(){document.getElementById('preset-form-status').textContent='CryptoCompare free-tier watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
function addExchangePreset(formId,key,symbolId,nameId,horizonId,label){document.getElementById(formId).onsubmit=function(e){e.preventDefault();addPreset(key,{symbol:document.getElementById(symbolId).value,name:document.getElementById(nameId).value,horizon:document.getElementById(horizonId).value||'24h'}).then(function(){document.getElementById('preset-form-status').textContent=label+' watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};}
addExchangePreset('preset-okx-form','okxCryptoSymbols','preset-okx-symbol','preset-okx-name','preset-okx-horizon','OKX');
addExchangePreset('preset-kucoin-form','kuCoinCryptoSymbols','preset-kucoin-symbol','preset-kucoin-name','preset-kucoin-horizon','KuCoin');
addExchangePreset('preset-bybit-form','bybitCryptoSymbols','preset-bybit-symbol','preset-bybit-name','preset-bybit-horizon','Bybit');
addExchangePreset('preset-bitfinex-form','bitfinexCryptoSymbols','preset-bitfinex-symbol','preset-bitfinex-name','preset-bitfinex-horizon','Bitfinex');
addExchangePreset('preset-bitstamp-form','bitstampCryptoSymbols','preset-bitstamp-symbol','preset-bitstamp-name','preset-bitstamp-horizon','Bitstamp');
addExchangePreset('preset-gateio-form','gateIOCryptoSymbols','preset-gateio-symbol','preset-gateio-name','preset-gateio-horizon','Gate.io');
addExchangePreset('preset-mexc-form','mexcCryptoSymbols','preset-mexc-symbol','preset-mexc-name','preset-mexc-horizon','MEXC');
document.getElementById('preset-coinmarketcap-form').onsubmit=function(e){e.preventDefault();addPreset('coinMarketCapCryptoAssets',{symbol:document.getElementById('preset-coinmarketcap-symbol').value,name:document.getElementById('preset-coinmarketcap-name').value,quoteCurrency:document.getElementById('preset-coinmarketcap-quote').value||'USD'}).then(function(){document.getElementById('preset-form-status').textContent='CoinMarketCap free-plan watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-binance-futures-form').onsubmit=function(e){e.preventDefault();addPreset('binanceFuturesSymbols',{symbol:document.getElementById('preset-binance-futures-symbol').value,name:document.getElementById('preset-binance-futures-name').value,horizon:document.getElementById('preset-binance-futures-horizon').value||'8h'}).then(function(){document.getElementById('preset-form-status').textContent='Binance futures watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-bybit-derivatives-form').onsubmit=function(e){e.preventDefault();addPreset('bybitDerivativesSymbols',{symbol:document.getElementById('preset-bybit-derivatives-symbol').value,name:document.getElementById('preset-bybit-derivatives-name').value,category:document.getElementById('preset-bybit-derivatives-category').value||'linear',horizon:document.getElementById('preset-bybit-derivatives-horizon').value||'8h'}).then(function(){document.getElementById('preset-form-status').textContent='Bybit derivatives watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-okx-derivatives-form').onsubmit=function(e){e.preventDefault();addPreset('okxDerivativesInstruments',{symbol:document.getElementById('preset-okx-derivatives-symbol').value,name:document.getElementById('preset-okx-derivatives-name').value,category:document.getElementById('preset-okx-derivatives-category').value||'SWAP',horizon:document.getElementById('preset-okx-derivatives-horizon').value||'8h'}).then(function(){document.getElementById('preset-form-status').textContent='OKX derivatives watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-defillama-stablecoin-form').onsubmit=function(e){e.preventDefault();addPreset('defiLlamaStablecoins',{id:document.getElementById('preset-defillama-stablecoin-id').value,symbol:document.getElementById('preset-defillama-stablecoin-symbol').value,name:document.getElementById('preset-defillama-stablecoin-name').value,chain:document.getElementById('preset-defillama-stablecoin-chain').value,horizon:'24h'}).then(function(){document.getElementById('preset-form-status').textContent='DefiLlama stablecoin-flow watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-defillama-tvl-form').onsubmit=function(e){e.preventDefault();addPreset('defiLlamaProtocols',{slug:document.getElementById('preset-defillama-tvl-slug').value,name:document.getElementById('preset-defillama-tvl-name').value,horizon:document.getElementById('preset-defillama-tvl-horizon').value||'24h'}).then(function(){document.getElementById('preset-form-status').textContent='DefiLlama protocol TVL watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-market-form').onsubmit=function(e){e.preventDefault();addPreset('marketSymbols',{symbol:document.getElementById('preset-market-symbol').value,name:document.getElementById('preset-market-name').value,horizon:document.getElementById('preset-market-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='Alpha Vantage market watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-finnhub-form').onsubmit=function(e){e.preventDefault();addPreset('finnhubMarketSymbols',{symbol:document.getElementById('preset-finnhub-symbol').value,name:document.getElementById('preset-finnhub-name').value,horizon:document.getElementById('preset-finnhub-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='Finnhub market watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-fx-form').onsubmit=function(e){e.preventDefault();addPreset('currencyPairs',{base:document.getElementById('preset-fx-base').value,quote:document.getElementById('preset-fx-quote').value,name:document.getElementById('preset-fx-name').value,horizon:document.getElementById('preset-fx-horizon').value}).then(function(){document.getElementById('preset-form-status').textContent='FX watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-usgs-form').onsubmit=function(e){e.preventDefault();addPreset('usgsEarthquakeFeeds',{name:document.getElementById('preset-usgs-name').value,feedPath:document.getElementById('preset-usgs-path').value,minMagnitude:optionalNum('preset-usgs-min')||0,maxItems:Number(document.getElementById('preset-usgs-max').value||20)}).then(function(){document.getElementById('preset-form-status').textContent='USGS earthquake watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-nws-form').onsubmit=function(e){e.preventDefault();addPreset('nwsAlertRegions',{area:document.getElementById('preset-nws-area').value,name:document.getElementById('preset-nws-name').value,userAgent:document.getElementById('preset-nws-agent').value}).then(function(){document.getElementById('preset-form-status').textContent='NWS alert watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-worldbank-form').onsubmit=function(e){e.preventDefault();addPreset('worldBankIndicators',{country:document.getElementById('preset-worldbank-country').value,indicator:document.getElementById('preset-worldbank-indicator').value,name:document.getElementById('preset-worldbank-name').value}).then(function(){document.getElementById('preset-form-status').textContent='World Bank watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-bls-form').onsubmit=function(e){e.preventDefault();addPreset('blsSeries',{seriesId:document.getElementById('preset-bls-series').value,name:document.getElementById('preset-bls-name').value}).then(function(){document.getElementById('preset-form-status').textContent='BLS watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-fred-form').onsubmit=function(e){e.preventDefault();addPreset('fredSeries',{seriesId:document.getElementById('preset-fred-series').value,name:document.getElementById('preset-fred-name').value}).then(function(){document.getElementById('preset-form-status').textContent='FRED watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-nvd-form').onsubmit=function(e){e.preventDefault();addPreset('nvdQueries',{name:document.getElementById('preset-nvd-name').value,keyword:document.getElementById('preset-nvd-keyword').value,cvssMin:Number(document.getElementById('preset-nvd-cvss').value||0)}).then(function(){document.getElementById('preset-form-status').textContent='NVD watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-reliefweb-form').onsubmit=function(e){e.preventDefault();addPreset('reliefWebQueries',{name:document.getElementById('preset-reliefweb-name').value,query:document.getElementById('preset-reliefweb-query').value,country:document.getElementById('preset-reliefweb-country').value}).then(function(){document.getElementById('preset-form-status').textContent='ReliefWeb watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-arxiv-form').onsubmit=function(e){e.preventDefault();addPreset('arxivQueries',{name:document.getElementById('preset-arxiv-name').value,searchQuery:document.getElementById('preset-arxiv-query').value,maxResults:Number(document.getElementById('preset-arxiv-max').value||10)}).then(function(){document.getElementById('preset-form-status').textContent='arXiv watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-github-form').onsubmit=function(e){e.preventDefault();addPreset('githubRepositories',{owner:document.getElementById('preset-github-owner').value,name:document.getElementById('preset-github-repo').value}).then(function(){document.getElementById('preset-form-status').textContent='GitHub watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-gdelt-form').onsubmit=function(e){e.preventDefault();addPreset('gdeltQueries',{name:document.getElementById('preset-gdelt-name').value,query:document.getElementById('preset-gdelt-query').value,horizon:document.getElementById('preset-gdelt-horizon').value,maxRecords:Number(document.getElementById('preset-gdelt-max').value||50)}).then(function(){document.getElementById('preset-form-status').textContent='GDELT watch saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
function structuredFeedFormValue(){return {name:document.getElementById('preset-feed-name').value,kind:document.getElementById('preset-feed-kind').value,url:document.getElementById('preset-feed-url').value,apiKeyEnv:document.getElementById('preset-feed-key-env').value,authHeader:document.getElementById('preset-feed-auth-header').value,authScheme:document.getElementById('preset-feed-auth-scheme').value,itemsPath:document.getElementById('preset-feed-items-path').value,titlePath:document.getElementById('preset-feed-title-path').value,summaryPath:document.getElementById('preset-feed-summary-path').value,subjectPath:document.getElementById('preset-feed-subject-path').value,urlPath:document.getElementById('preset-feed-url-path').value,probabilityPath:document.getElementById('preset-feed-prob-path').value,confidencePath:document.getElementById('preset-feed-conf-path').value,publishedAtPath:document.getElementById('preset-feed-time-path').value,signals:arr(document.getElementById('preset-feed-signals').value)}}
document.getElementById('preset-feed-preview').onclick=async function(){try{const r=await fetch('/manax/api/forecasting/structured-feed/preview',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(structuredFeedFormValue())});const j=await r.json();document.getElementById('preset-form-status').textContent=JSON.stringify(j,null,2)}catch(err){document.getElementById('preset-form-status').textContent=String(err)}};
document.getElementById('preset-feed-form').onsubmit=function(e){e.preventDefault();addPreset('structuredFeeds',structuredFeedFormValue()).then(function(){document.getElementById('preset-form-status').textContent='structured feed saved';e.target.reset()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('preset-entity-form').onsubmit=function(e){e.preventDefault();addPreset('entityAliases',{canonical:document.getElementById('preset-entity-canonical').value,aliases:arr(document.getElementById('preset-entity-aliases').value),tags:arr(document.getElementById('preset-entity-tags').value)}).then(function(){document.getElementById('preset-form-status').textContent='entity alias group saved';e.target.reset();loadEntities()}).catch(function(err){document.getElementById('preset-form-status').textContent=String(err)});};
document.getElementById('forecast-clear').onclick=function(){document.getElementById('forecast-form').reset();document.getElementById('forecast-id').value='';document.getElementById('forecast-confidence').value='0.50';document.getElementById('forecast-form-title').textContent='New or updated forecast'};document.getElementById('outcome-clear').onclick=function(){document.getElementById('outcome-form').reset();document.getElementById('outcome-id').value=''};document.getElementById('forecasting-run').onclick=runForecasting;document.getElementById('forecasting-presets-load').onclick=loadPresets;document.getElementById('forecasting-presets-save').onclick=savePresets;document.getElementById('forecasting-entities-load').onclick=loadEntities;document.getElementById('forecasting-entities-save').onclick=saveEntities;loadForecasting();loadPresets();loadEntities();loadOutcomes();loadForecasts();</script></body></html>`

// ticketsTemplate renders the ticket, transport, and event search workspace.
const ticketsTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script>
<title>{{.Title}} Tickets</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Tickets / travel / events</h1><p class="muted">Private search workspace for flights, trains, buses, cinema, theatre, museums, exhibitions, and public events. Manax stores intent and generates provider/API handoff links; purchases and payments require explicit user action on the provider site.</p><section id="tickets-overview" class="grid"></section><section id="tickets-error" class="error"></section><section class="card wide"><h2>New or updated search</h2><form id="tickets-form" class="toolbar"><input id="ticket-id" type="hidden"><label>Category<select id="ticket-category"><option value="flight">Flight</option><option value="train">Train</option><option value="bus">Bus</option><option value="cinema">Cinema</option><option value="theatre">Theatre</option><option value="museum">Museum / exhibition</option><option value="event">Generic event</option></select></label><label>Query<input id="ticket-query" placeholder="movie, play, museum, concert, exhibition"></label><label>Origin<input id="ticket-origin" placeholder="city, airport, station"></label><label>Destination<input id="ticket-destination" placeholder="city, airport, station"></label><label>Location<input id="ticket-location" placeholder="city or venue area"></label><label>Start date<input id="ticket-start" type="date"></label><label>End date<input id="ticket-end" type="date"></label><label>Adults<input id="ticket-adults" type="number" min="0" max="9" value="1"></label><label>Max price<input id="ticket-price" type="number" min="0" step="0.01"></label><label>Currency<input id="ticket-currency" maxlength="3" placeholder="EUR"></label><label>Notes<input id="ticket-notes" placeholder="time window, baggage, refundable, seats"></label><button type="submit">Save search</button><button id="ticket-clear" type="button">Clear</button></form></section><section id="tickets-list" class="grid"></section><details><summary>Raw ticket workspace</summary><pre id="tickets-raw">Loading...</pre></details></main><script>function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function val(id){return document.getElementById(id).value.trim()}function fill(x){document.getElementById('ticket-id').value=x.id||'';document.getElementById('ticket-category').value=x.category||'flight';document.getElementById('ticket-query').value=x.query||'';document.getElementById('ticket-origin').value=x.origin||'';document.getElementById('ticket-destination').value=x.destination||'';document.getElementById('ticket-location').value=x.location||'';document.getElementById('ticket-start').value=(x.start_date||'').slice(0,10);document.getElementById('ticket-end').value=(x.end_date||'').slice(0,10);document.getElementById('ticket-adults').value=x.adults||1;document.getElementById('ticket-price').value=x.max_price||'';document.getElementById('ticket-currency').value=x.currency||'';document.getElementById('ticket-notes').value=x.notes||'';window.scrollTo({top:0,behavior:'smooth'})}function links(xs){return (xs||[]).map(l=>'<li><a href="'+esc(l.url)+'" target="_blank" rel="noreferrer">'+esc(l.label||l.provider)+'</a><br><small>'+esc(l.note||'')+(l.requires_user_confirmation?' Purchase/payment only after explicit user confirmation.':'')+'</small></li>').join('')||'<li>No provider links.</li>'}function render(j){const w=j.workspace||{};const by=w.by_category||{};document.getElementById('tickets-overview').innerHTML=card('Stored searches',esc(w.total||0))+card('By category',Object.keys(by).sort().map(k=>esc(k)+': '+esc(by[k])).join('<br>')||'No searches yet.')+card('Workspace file',esc(j.file||''));document.getElementById('tickets-raw').textContent=JSON.stringify(j,null,2);const rows=j.tickets||[];document.getElementById('tickets-list').innerHTML=rows.map(x=>'<article class="tile"><strong>'+esc((x.category||'ticket')+': '+(x.query||x.origin+' -> '+x.destination||x.location||x.id))+'</strong><span>Origin: '+esc(x.origin||'-')+'<br>Destination: '+esc(x.destination||'-')+'<br>Location: '+esc(x.location||'-')+'<br>Dates: '+esc(x.start_date||'-')+' / '+esc(x.end_date||'-')+'<br>Budget: '+esc(x.max_price||'-')+' '+esc(x.currency||'')+'</span><p>'+esc(x.notes||'')+'</p><details open><summary>Provider handoff links</summary><ul>'+links(x.provider_links)+'</ul></details><button data-edit="'+esc(x.id)+'">Edit</button><button data-delete="'+esc(x.id)+'">Delete</button></article>').join('')||'<p class="muted">No ticket searches yet.</p>';document.querySelectorAll('button[data-edit]').forEach(b=>b.onclick=()=>fill(rows.find(x=>x.id===b.dataset.edit)||{}));document.querySelectorAll('button[data-delete]').forEach(b=>b.onclick=async()=>{await fetch('/manax/api/tickets?id='+encodeURIComponent(b.dataset.delete),{method:'DELETE'});load()})}async function load(){try{const r=await fetch('/manax/api/tickets');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('tickets-error').textContent='';render(j)}catch(e){document.getElementById('tickets-error').textContent=String(e)}}document.getElementById('tickets-form').onsubmit=async e=>{e.preventDefault();const body={id:val('ticket-id'),category:val('ticket-category'),query:val('ticket-query'),origin:val('ticket-origin'),destination:val('ticket-destination'),location:val('ticket-location'),start_date:val('ticket-start'),end_date:val('ticket-end'),adults:Number(val('ticket-adults')||0),max_price:Number(val('ticket-price')||0),currency:val('ticket-currency'),notes:val('ticket-notes')};try{const r=await fetch('/manax/api/tickets',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));e.target.reset();document.getElementById('ticket-adults').value=1;load()}catch(err){document.getElementById('tickets-error').textContent=String(err)}};document.getElementById('ticket-clear').onclick=()=>{document.getElementById('tickets-form').reset();document.getElementById('ticket-id').value='';document.getElementById('ticket-adults').value=1};load();</script></body></html>`

// offlineTemplate renders the cached fallback page shown when the PWA shell is offline.
const peopleTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} Entity Memory</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav>
<main><h1>Entity memory</h1><p class="muted">Reviewable ontology registry for people, companies, institutions, communities, government bodies, contacts, birthdays, preferences, jurisdictions, markets, and explicit affiliations. Automatic extraction creates review-pending records only.</p><section id="people-overview" class="grid"></section><section id="people-error" class="error"></section>
<section class="toolbar"><label>Search <input id="people-search" placeholder="name, market, jurisdiction, contact kind"></label><label>Kind <select id="people-kind"><option value="">Any</option><option value="person">Person</option><option value="company">Company</option><option value="organization">Organization</option><option value="institution">Institution</option><option value="community">Community</option><option value="government">Government</option><option value="unknown">Unknown</option></select></label><label>Status <select id="people-filter-status"><option value="">Any</option><option value="needs_review">Needs review</option><option value="verified">Verified</option><option value="rejected">Rejected</option></select></label><button id="people-refresh">Refresh</button><a class="tile" href="/manax/api/people/reminders.ics">Download verified birthday ICS</a></section>
<section class="split"><section class="card wide"><h2>Entity editor</h2><form id="people-form"><input id="entity-id" type="hidden"><label>Kind <select id="entity-kind"><option value="person">Person</option><option value="company">Company</option><option value="organization">Organization</option><option value="institution">Institution</option><option value="community">Community</option><option value="government">Government</option><option value="unknown">Unknown</option></select></label><label>Display name <input id="entity-name" required maxlength="160"></label><label>Given name <input id="entity-given" maxlength="80"></label><label>Family name <input id="entity-family" maxlength="80"></label><label>Relationship to user <input id="entity-relationship" maxlength="80" placeholder="colleague, client, friend, parent"></label><label>Profession / role <input id="entity-profession" maxlength="160"></label><label>Organization <input id="entity-organization" maxlength="160"></label><label>Position <input id="entity-position" maxlength="160"></label><label>Importance <select id="entity-importance"><option value="normal">Normal</option><option value="low">Low</option><option value="high">High</option><option value="critical">Critical</option><option value="watch">Watch</option></select></label><label>Current state <input id="entity-state" maxlength="80" placeholder="active, inactive, uncertain, needs_followup"></label><label>Status summary <textarea id="entity-status-summary" rows="2" maxlength="500"></textarea></label><label>Legal/entity type <input id="entity-legal-type" maxlength="80" placeholder="LLC, regulator, university, club"></label><label>Jurisdiction <input id="entity-jurisdiction" maxlength="120"></label><label>Activity summary <textarea id="entity-activity" rows="3" maxlength="500"></textarea></label><label>Markets, comma-separated <input id="entity-markets" maxlength="500"></label><label>Email <input id="entity-email" type="email" maxlength="200"></label><label>Social/profile URL or handle <input id="entity-social" maxlength="240"></label><label>Birthday <input id="entity-birthday" type="date"></label><label><input id="entity-reminder" type="checkbox" style="width:auto"> Enable birthday reminder after verification</label><label>Preference topic <input id="entity-pref-topic" maxlength="64" placeholder="food, gifts, communication"></label><label>Preference value <input id="entity-pref-value" maxlength="500"></label><label>Ontology facets, one kind:value per line <textarea id="entity-facets" rows="4" placeholder="market:EU\nrisk:litigation\ncapability:software"></textarea></label><label>Privacy sensitivity <select id="entity-sensitivity"><option value="personal">Personal</option><option value="normal">Normal</option><option value="contact">Contact</option><option value="confidential">Confidential</option><option value="restricted">Restricted</option></select></label><label>Record retention <select id="entity-retention"><option value="keep">Keep</option><option value="review_30d">Review 30d</option><option value="review_90d">Review 90d</option><option value="review_1y">Review 1y</option><option value="erase_on_request">Erase on request</option></select></label><label>Field retention, one field:policy per line <textarea id="entity-field-retention" rows="3" placeholder="contacts:review_1y&#10;preferences:erase_1y&#10;evidence:erase_90d"></textarea></label><label><input id="entity-export-allowed" type="checkbox" style="width:auto"> Allow explicit local export</label><label><input id="entity-reminder-allowed" type="checkbox" style="width:auto"> Allow verified birthday reminder export</label><label>Verification <select id="entity-verification"><option value="needs_review">Needs review</option><option value="verified">Verified</option><option value="rejected">Rejected</option></select></label><label>Notes <textarea id="entity-notes" rows="4" maxlength="2000"></textarea></label><button type="submit">Save entity</button><button id="entity-clear" type="button">Clear</button></form></section>
<section><section class="card wide"><h2>Duplicate review</h2><p class="muted">Suggestions use exact names, shared email, social profile, organization, and relationship. Nothing is merged without pressing Merge. Use Plan to inspect field conflicts before applying a merge.</p><button id="duplicates-load">Find duplicates</button><div id="duplicates-list"></div></section><section class="card wide"><h2>Retention governance</h2><p class="muted">Dry-run shows due review/erase actions. Apply only erases due field groups with erase_* policies; review_* items remain visible for manual review.</p><button id="retention-load">Load retention queue</button><button id="retention-calendar-load" type="button">Load retention calendar</button><button id="retention-apply" class="danger">Apply due erasures</button><div id="retention-list"></div><div id="retention-calendar"></div></section><section class="card wide"><h2>Retention policy editor</h2><p class="muted">Structured presets cover common cases; JSON remains available for exact field-retention edits.</p><label>Preset <select id="retention-preset"><option value="">No preset</option></select></label><label>Record IDs <input id="retention-bulk-records" placeholder="optional comma-separated ids"></label><label>Fields <input id="retention-bulk-fields" placeholder="contacts,evidence,preferences"></label><label>Retention label <input id="retention-bulk-label" placeholder="review_90d, erase_1y"></label><label><input id="retention-bulk-due" type="checkbox" style="width:auto"> Apply only to due queue</label><button id="retention-bulk-apply" type="button">Apply structured retention decision</button><p class="muted">Advanced JSON update example: {&quot;updates&quot;:[{&quot;record_id&quot;:&quot;id&quot;,&quot;field_retention&quot;:{&quot;contacts&quot;:&quot;erase_1y&quot;}}]}</p><textarea id="retention-policy-json" rows="5"></textarea><button id="retention-policy-apply" type="button">Apply JSON retention policy edits</button></section><section class="card wide"><h2>Calendar adapter audit</h2><p class="muted">Birthday reminders require verified records, reminder permission, and explicit confirmation. Confirmed reminders can be reversed and then disappear from the confirmed ICS export.</p><button id="calendar-load" type="button">Load calendar actions</button><div id="calendar-list"></div></section><section class="card wide"><h2>Entity-linking evaluator</h2><p class="muted">Paste a labeled pair corpus JSON with cases, threshold, false_merge_budget, and optional gate thresholds. The gate endpoint returns HTTP 422 when regression thresholds fail.</p><textarea id="linking-eval-json" rows="5" placeholder="{&quot;threshold&quot;:0.7,&quot;false_merge_budget&quot;:0.02,&quot;gate&quot;:{&quot;min_precision&quot;:0.98,&quot;max_false_merge_rate&quot;:0.01},&quot;cases&quot;:[]}"></textarea><button id="linking-eval-run" type="button">Run evaluator</button><button id="linking-gate-run" type="button">Run CI gate</button><label>Fixture path <input id="linking-fixture-path" placeholder="internal/people/testdata/entity_linking_seed.json"></label><button id="linking-fixture-run" type="button">Run fixture file gate</button><button id="linking-corpus-run" type="button">Analyze corpus quality</button><button id="linking-annotations-load" type="button">Corpus annotation queue</button><button id="ontology-run" type="button">Ontology coverage</button><button id="privacy-audit-run" type="button">Privacy audit</button><button id="annotation-protocol-run" type="button">Annotation protocol</button><button id="annotation-queue-run" type="button">Reviewer queue</button><button id="ontology-schema-run" type="button">Ontology schema</button><button id="dossier-run" type="button">Entity dossier</button><button id="readiness-run" type="button">Readiness gates</button><button id="quality-run" type="button">Ontology quality</button><button id="claim-review-run" type="button">Claim review queue</button><button id="claim-validate" type="button">Validate selected edit</button><button id="claim-bulk-preview" type="button">Bulk preview</button><button id="claim-bulk-apply" type="button">Bulk approve visible</button><button id="quality-export-run" type="button">CI quality export</button><button id="migration-run" type="button">Workspace migration</button><button id="calendar-adapter-plan" type="button">Calendar adapter plan</button><button id="privacy-export-run" type="button">Signed governance export</button><button id="manual-fact-add" type="button">Add fact</button><button id="provider-action-history" type="button">Provider action history</button><button id="trust-roots-run" type="button">Trust roots</button></section><section class="card wide"><h2>Corpus annotation queue</h2><p class="muted">Approve or reject proposed pair labels before they become evaluator fixture rows.</p><div id="linking-annotations"></div></section><section class="card wide"><h2>Entity ontology dossier</h2><p class="muted">High-density structured registry for persons, companies, institutions, communities, agencies, contacts, claims, review gaps, and graph-ready properties. Sensitive contact values remain hidden unless explicitly requested through the local API.</p><div id="dossier-list" class="grid"></div></section><section class="card wide"><h2>Ontology data quality</h2><p class="muted">Deterministic consistency checks for conflicts, invalid contacts, stale personal data, sparse organization profiles, and privacy/export blockers.</p><div id="quality-list" class="grid"></div></section><section class="card wide"><h2>Claim-level ontology review</h2><p class="muted">Approve, reject, or edit individual extracted claims before they can influence graph ranking, contact actions, reminders, or provider workflows. Bulk operations always have a dry-run preview path.</p><div id="claim-editor" class="item" hidden><strong>Side-by-side claim editor</strong><p class="muted">Review the current claim and the edited claim before apply. This panel is local and does not prove external factual truth.</p><section class="grid"><article class="tile"><strong>Before</strong><span id="claim-edit-before">No claim selected.</span></article><article class="tile"><strong>After</strong><span id="claim-edit-after">No edit prepared.</span></article></section><label>Domain <input id="claim-edit-domain"></label><label>Field <input id="claim-edit-field"></label><label>Value <textarea id="claim-edit-value" rows="3"></textarea></label><label>Sensitivity <select id="claim-edit-sensitivity"><option>normal</option><option>personal</option><option>contact</option><option>confidential</option><option>restricted</option></select></label><label>Status <select id="claim-edit-status"><option>verified</option><option>needs_review</option><option>rejected</option></select></label><button id="claim-edit-submit" type="button">Save edited claim</button><button id="claim-edit-cancel" type="button">Cancel</button></div><div id="claim-diff-preview-panel" class="item"><strong>Visual edited-claim diff</strong><p class="muted">Single and bulk preview rows expose field-level Before -> After changes before apply.</p></div><div id="claim-bulk-preview-panel" class="item">No bulk preview loaded.</div><div id="claim-validation-list" class="grid"></div><div id="claim-review-list" class="grid"></div></section><section class="card wide"><h2>Manual fact editor</h2><p class="muted">Correct, add, or delete user-visible ontology facts without external side effects. Select a claim with Edit to prefill record and claim key, or enter them manually.</p><label>Record ID <input id="fact-record" placeholder="entity id"></label><label>Claim key <input id="fact-claim-key" placeholder="for edit/delete"></label><label>Domain <input id="fact-domain" placeholder="identity, relationship, communication"></label><label>Field <input id="fact-field" placeholder="birthday, skill, preferred_channel"></label><label>Value <textarea id="fact-value" rows="3"></textarea></label><button id="manual-fact-submit-add" type="button">Add manual fact</button><button id="manual-fact-submit-edit" type="button">Save corrected fact</button><button id="manual-fact-submit-delete" class="danger" type="button">Delete fact</button><div id="manual-fact-result" class="item">No manual fact operation yet.</div></section><section class="card wide"><h2>Provider-backed actions</h2><p class="muted">Actions require verified local data, explicit scopes, accepted terms, and APPLY confirmation. Default local_outbox records an auditable provider-ready payload without contacting any external provider.</p><label>Record ID <input id="provider-record" placeholder="verified entity id"></label><label>Action <select id="provider-action"><option>send_email</option><option>send_message</option><option>create_calendar_reminder</option></select></label><label>Provider <select id="provider-name"><option>local_outbox</option><option>mailto</option><option>ics</option><option>webhook</option></select></label><label>Granted scopes <input id="provider-scopes" value="message.send,calendar.write"></label><label>Recipient override <input id="provider-recipient" placeholder="optional verified target"></label><label>Subject <input id="provider-subject" placeholder="subject or reminder title"></label><label>Body <textarea id="provider-body" rows="4"></textarea></label><label>Date <input id="provider-date" placeholder="YYYY-MM-DD"></label><label>Webhook endpoint <input id="provider-endpoint" placeholder="https://adapter.example/actions"></label><label>Auth reference <input id="provider-auth" placeholder="secret-manager/provider-ref, not a secret"></label><label><input id="provider-terms" type="checkbox" style="width:auto"> Terms accepted</label><label><input id="provider-confirmed" type="checkbox" style="width:auto"> Confirmed</label><label>Confirmation phrase <input id="provider-phrase" placeholder="APPLY"></label><button id="provider-action-preview" type="button">Preview provider action</button><button id="provider-action-apply" type="button">Apply provider action</button><div id="provider-action-result" class="item">No provider action loaded.</div><div id="provider-audit-preview" class="item">No visual provider audit preview yet.</div></section><section class="card wide"><h2>Trust-root registry</h2><p class="muted">Local provenance registry for signed quality artifacts and Ed25519 key rotation review. Private keys are never stored here.</p><label>Current key ID <input id="trust-current-key" placeholder="ci-quality-2026-q2"></label><label>Rotation days <input id="trust-rotation-days" type="number" value="180"></label><label>Roots JSON <textarea id="trust-roots-json" rows="5" placeholder='[{"key_id":"ci-quality","algorithm":"Ed25519","public_key_base64":"..."}]'></textarea></label><button id="trust-roots-load" type="button">Load registry</button><button id="trust-roots-save" type="button">Save registry</button><button id="trust-roots-delete" class="danger" type="button">Delete registry</button><div id="trust-roots-list" class="grid"></div></section><section class="card wide"><h2>Automation readiness gates</h2><p class="muted">Preflight checks prevent unverified contacts, guessed birthdays, or review-pending claims from being used for outbound automation.</p><div id="readiness-list" class="grid"></div></section><section class="card wide"><h2>Merge/provenance/details</h2><div id="people-detail" class="item">Select Plan, Provenance, Calendar, Dossier, Retention, Evaluator, or Corpus actions.</div></section><section class="card wide"><h2>Stored entities</h2><div id="people-list" class="grid"></div></section></section></section><details><summary>Raw entity payload</summary><pre id="people-raw">Loading...</pre></details></main><script>
let PEOPLE=[];function esc(v){return String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function val(id){return document.getElementById(id).value.trim()}function checked(id){return document.getElementById(id).checked}function setChecked(id,v){document.getElementById(id).checked=!!v}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function list(xs,fn){return (xs||[]).map(fn).join('<br>')||'None'}function csv(v){return v.split(',').map(x=>x.trim()).filter(Boolean)}function facets(v){return v.split('\n').map(x=>x.trim()).filter(Boolean).map(x=>{const i=x.indexOf(':');return i<0?{kind:'tag',value:x,weight:0.7,confidence:1,source:'manual'}:{kind:x.slice(0,i).trim(),value:x.slice(i+1).trim(),weight:0.7,confidence:1,source:'manual'}})}function facetsText(xs){return (xs||[]).map(x=>(x.kind||'tag')+':'+(x.value||'')).join('\n')}function retentionMap(v){const out={};v.split('\n').map(x=>x.trim()).filter(Boolean).forEach(x=>{const i=x.indexOf(':');if(i>0){out[x.slice(0,i).trim()]=x.slice(i+1).trim()}});return out}function retentionText(m){return Object.keys(m||{}).sort().map(k=>k+':'+m[k]).join('\n')}function render(j){document.getElementById('people-raw').textContent=JSON.stringify(j,null,2);const w=j.workspace||{};const by=w.by_status||{};const kinds=w.by_kind||{};document.getElementById('people-overview').innerHTML=card('Records',esc(w.total||0))+card('Kinds',Object.keys(kinds).sort().map(k=>esc(k)+': '+esc(kinds[k])).join('<br>')||'None')+card('Verification',Object.keys(by).sort().map(k=>esc(k)+': '+esc(by[k])).join('<br>')||'None')+card('Structured fields','Contacts: '+esc(w.contacts||0)+'<br>Dates: '+esc(w.important_dates||0)+'<br>Prefs: '+esc(w.preferences||0)+'<br>Facets: '+esc(w.ontology_facets||0)+'<br>Claims: '+esc(w.ontology_claims||0));PEOPLE=j.people||[];renderList()}function recordText(x){return [x.display_name,x.entity_kind,x.relationship_to_user,x.profession,x.organization,x.position,x.importance_to_user,x.current_state,x.status_summary,x.legal_profile&&x.legal_profile.jurisdiction,(x.legal_profile&&x.legal_profile.market_orientation||[]).join(' '),(x.contacts||[]).map(c=>c.kind+' '+c.value).join(' '),(x.ontology_facets||[]).map(f=>f.kind+' '+f.value).join(' '),(x.ontology_claims||[]).map(c=>c.domain+' '+c.field+' '+c.value).join(' ')].join(' ').toLowerCase()}function renderList(){const q=val('people-search').toLowerCase();const k=val('people-kind');const st=val('people-filter-status');const rows=PEOPLE.filter(x=>(!q||recordText(x).includes(q))&&(!k||x.entity_kind===k)&&(!st||(x.verification_status||'needs_review')===st));document.getElementById('people-list').innerHTML=rows.map(x=>'<article class="tile"><strong>'+esc(x.display_name||x.id)+'</strong><span>Kind: '+esc(x.entity_kind||'person')+'<br>Status: '+esc(x.verification_status||'needs_review')+'<br>Importance: '+esc(x.importance_to_user||'-')+'<br>Relationship: '+esc(x.relationship_to_user||'-')+'<br>Profession: '+esc(x.profession||'-')+'<br>Organization: '+esc(x.organization||'-')+'<br>Jurisdiction: '+esc((x.legal_profile||{}).jurisdiction||'-')+'<br>Markets: '+esc(((x.legal_profile||{}).market_orientation||[]).join(', ')||'-')+'<br>Contacts:<br>'+list(x.contacts,c=>esc(c.kind)+': '+esc(c.value)+(c.verified?' verified':' review'))+'<br>Dates:<br>'+list(x.important_dates,d=>esc(d.kind)+': '+esc(d.date)+(d.reminder_enabled?' reminder':''))+'<br>Facets:<br>'+list(x.ontology_facets,f=>esc(f.kind)+': '+esc(f.value))+'<br>Claims:<br>'+list(x.ontology_claims,c=>esc(c.domain)+'.'+esc(c.field)+': '+esc(c.value))+'</span><p>'+esc(x.notes||'')+'</p><button data-edit="'+esc(x.id)+'">Edit</button><button data-provenance="'+esc(x.id)+'">Provenance</button><button data-calendar="'+esc(x.id)+'">Confirm birthday</button><button data-verify="'+esc(x.id)+'">Verify</button><button data-reject="'+esc(x.id)+'" class="danger">Reject</button><button data-delete="'+esc(x.id)+'" class="danger">Delete</button></article>').join('')||'<p class="muted">No matching entities.</p>';document.querySelectorAll('button[data-edit]').forEach(b=>b.onclick=()=>fill(PEOPLE.find(x=>x.id===b.dataset.edit)||{}));document.querySelectorAll('button[data-provenance]').forEach(b=>b.onclick=()=>loadProvenance(b.dataset.provenance));document.querySelectorAll('button[data-calendar]').forEach(b=>b.onclick=()=>confirmBirthday(b.dataset.calendar));document.querySelectorAll('button[data-delete]').forEach(b=>b.onclick=async()=>{await fetch('/manax/api/people?id='+encodeURIComponent(b.dataset.delete),{method:'DELETE'});load()});document.querySelectorAll('button[data-verify]').forEach(b=>b.onclick=()=>review(b.dataset.verify,'verified'));document.querySelectorAll('button[data-reject]').forEach(b=>b.onclick=()=>review(b.dataset.reject,'rejected'))}function fill(x){document.getElementById('entity-id').value=x.id||'';document.getElementById('entity-kind').value=x.entity_kind||'person';document.getElementById('entity-name').value=x.display_name||'';document.getElementById('entity-given').value=x.given_name||'';document.getElementById('entity-family').value=x.family_name||'';document.getElementById('entity-relationship').value=x.relationship_to_user||'';document.getElementById('entity-profession').value=x.profession||'';document.getElementById('entity-organization').value=x.organization||'';document.getElementById('entity-position').value=x.position||'';document.getElementById('entity-importance').value=x.importance_to_user||'normal';document.getElementById('entity-state').value=x.current_state||'';document.getElementById('entity-status-summary').value=x.status_summary||'';const lp=x.legal_profile||{};document.getElementById('entity-legal-type').value=lp.entity_type||'';document.getElementById('entity-jurisdiction').value=lp.jurisdiction||'';document.getElementById('entity-activity').value=lp.activity_summary||'';document.getElementById('entity-markets').value=(lp.market_orientation||[]).join(', ');document.getElementById('entity-email').value=((x.contacts||[]).find(c=>c.kind==='email')||{}).value||'';const sa=(x.social_accounts||[])[0]||{};document.getElementById('entity-social').value=sa.url||sa.handle||'';document.getElementById('entity-birthday').value=(((x.important_dates||[]).find(d=>d.kind==='birthday')||{}).date||'').slice(0,10);setChecked('entity-reminder',!!(((x.important_dates||[]).find(d=>d.kind==='birthday')||{}).reminder_enabled));document.getElementById('entity-pref-topic').value=((x.preferences||[])[0]||{}).topic||'';document.getElementById('entity-pref-value').value=((x.preferences||[])[0]||{}).value||'';document.getElementById('entity-facets').value=facetsText(x.ontology_facets||[]);const pp=x.privacy_policy||{};document.getElementById('entity-sensitivity').value=pp.sensitivity||'personal';document.getElementById('entity-retention').value=pp.retention||'keep';document.getElementById('entity-field-retention').value=retentionText(pp.field_retention||{});setChecked('entity-export-allowed',!!pp.export_allowed);setChecked('entity-reminder-allowed',!!pp.reminder_allowed);document.getElementById('entity-verification').value=x.verification_status||'needs_review';document.getElementById('entity-notes').value=x.notes||'';scrollTo({top:0,behavior:'smooth'})}async function review(id,status){const r=await fetch('/manax/api/people/review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({id:id,status:status,note:'webui quick review'})});if(!r.ok)document.getElementById('people-error').textContent=await r.text();load()}async function load(){try{const r=await fetch('/manax/api/people');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('people-error').textContent='';render(j)}catch(e){document.getElementById('people-error').textContent=String(e)}}document.getElementById('people-form').onsubmit=async e=>{e.preventDefault();const email=val('entity-email');const birthday=val('entity-birthday');const prefTopic=val('entity-pref-topic');const prefValue=val('entity-pref-value');const social=val('entity-social');const body={id:val('entity-id'),entity_kind:val('entity-kind'),display_name:val('entity-name'),given_name:val('entity-given'),family_name:val('entity-family'),relationship_to_user:val('entity-relationship'),profession:val('entity-profession'),organization:val('entity-organization'),position:val('entity-position'),importance_to_user:val('entity-importance'),current_state:val('entity-state'),status_summary:val('entity-status-summary'),legal_profile:{entity_type:val('entity-legal-type'),jurisdiction:val('entity-jurisdiction'),activity_summary:val('entity-activity'),market_orientation:csv(val('entity-markets'))},privacy_policy:{sensitivity:val('entity-sensitivity'),retention:val('entity-retention'),export_allowed:checked('entity-export-allowed'),reminder_allowed:checked('entity-reminder-allowed'),field_retention:retentionMap(val('entity-field-retention'))},notes:val('entity-notes'),verification_status:val('entity-verification'),confidence:1,source:'manual',contacts:email?[{kind:'email',value:email,verified:true}]:[],social_accounts:social?[{provider:'other',handle:social,url:social.startsWith('http')?social:''}]:[],important_dates:birthday?[{kind:'birthday',date:birthday,label:'Birthday',reminder_enabled:checked('entity-reminder')}]:[],preferences:(prefTopic&&prefValue)?[{topic:prefTopic,value:prefValue,confidence:1,source:'manual'}]:[],ontology_facets:facets(val('entity-facets'))};try{const r=await fetch('/manax/api/people',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));e.target.reset();document.getElementById('entity-verification').value='needs_review';document.getElementById('entity-kind').value='person';load()}catch(err){document.getElementById('people-error').textContent=String(err)}};async function loadDuplicates(){const r=await fetch('/manax/api/people/duplicates');const j=await r.json();if(!r.ok){document.getElementById('duplicates-list').textContent=JSON.stringify(j);return}document.getElementById('duplicates-list').innerHTML=(j.duplicates||[]).map(d=>'<article class="item"><strong>'+Math.round(d.score*100)+'% duplicate candidate</strong><br><span>'+esc((d.reasons||[]).join(', '))+'</span><pre>'+esc((d.records||[]).map(r=>r.display_name+' ['+r.id+']').join('\n'))+'</pre><button data-plan-primary="'+esc(d.primary_id)+'" data-plan-dups="'+esc((d.duplicate_ids||[]).join(','))+'">Plan</button><button data-merge-primary="'+esc(d.primary_id)+'" data-merge-dups="'+esc((d.duplicate_ids||[]).join(','))+'">Merge into primary</button></article>').join('')||'<p class="muted">No high-confidence duplicate candidates.</p>';document.querySelectorAll('button[data-plan-primary]').forEach(b=>b.onclick=()=>loadMergePlan(b.dataset.planPrimary,b.dataset.planDups.split(',').filter(Boolean)));document.querySelectorAll('button[data-merge-primary]').forEach(b=>b.onclick=async()=>{await fetch('/manax/api/people/merge',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({primary_id:b.dataset.mergePrimary,duplicate_ids:b.dataset.mergeDups.split(',').filter(Boolean),note:'merged from duplicate review UI'})});await load();await loadDuplicates()})}async function loadMergePlan(primary,dups){const r=await fetch('/manax/api/people/merge/plan',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({primary_id:primary,duplicate_ids:dups})});const j=await r.json();const plan=j.plan||{};const conflicts=plan.conflicts||[];const rows=conflicts.map(c=>{const opts=[c.recommended_value,c.primary_value].concat(c.duplicate_values||[]).filter((v,i,a)=>v&&a.indexOf(v)===i).map(v=>'<option value="'+esc(v)+'">'+esc(v)+'</option>').join('');return '<label>'+esc(c.field)+'<select data-merge-field="'+esc(c.field)+'">'+opts+'</select></label><span class="muted">'+esc(c.severity)+' - '+esc(c.resolution)+'</span>'}).join('')||'<p class="muted">No scalar conflicts. Collection additions are shown below.</p>';document.getElementById('people-detail').innerHTML='<h3>Merge wizard</h3><p class="muted">Primary '+esc(primary)+'; duplicates '+esc(dups.join(','))+'</p>'+rows+'<pre>'+esc(JSON.stringify({additions:plan.additions||[],safe_to_merge:plan.safe_to_merge},null,2))+'</pre><button id="merge-resolve-apply">Apply merge with selected values</button>';document.getElementById('merge-resolve-apply').onclick=async()=>{const values={};document.querySelectorAll('[data-merge-field]').forEach(x=>{if(x.value)values[x.dataset.mergeField]=x.value});const rr=await fetch('/manax/api/people/merge/resolve',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({primary_id:primary,duplicate_ids:dups,field_values:values,note:'resolved from merge wizard'})});const jj=await rr.json();document.getElementById('people-detail').textContent=JSON.stringify(jj,null,2);await load();await loadDuplicates()}}async function loadProvenance(id){const r=await fetch('/manax/api/people/provenance?id='+encodeURIComponent(id));const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}async function loadRetention(){const r=await fetch('/manax/api/people/retention');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const items=((j.retention||{}).items||[]);document.getElementById('retention-list').innerHTML=items.map(x=>'<article class="item"><strong>'+esc(x.action)+' '+esc(x.field||'record')+'</strong><br><span>'+esc(x.display_name)+'<br>'+esc(x.retention)+' due='+esc(x.due)+' age='+esc(x.age_days)+'d<br>'+esc(x.reason)+'</span></article>').join('')||'<p class="muted">No retention actions.</p>'}async function loadRetentionCalendar(){const r=await fetch('/manax/api/people/retention/calendar');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const buckets=((j.calendar||{}).buckets||[]);document.getElementById('retention-calendar').innerHTML='<section class="toolbar"><label>Action <select id="retention-review-action"><option value="mark_reviewed">Mark reviewed</option><option value="extend_30d">Extend 30d</option><option value="extend_90d">Extend 90d</option><option value="extend_1y">Extend 1y</option><option value="erase_due">Erase selected due fields</option></select></label><label><input id="retention-review-due" type="checkbox" style="width:auto" checked> Due only</label><button id="retention-review-apply" type="button">Apply selected review decision</button></section>'+buckets.map(b=>'<article class="item"><strong>'+esc(b.label)+' ('+esc((b.items||[]).length)+')</strong><br>'+((b.items||[]).map(x=>'<label style="display:block"><input class="retention-review-item" type="checkbox" style="width:auto" data-record="'+esc(x.record_id)+'" data-field="'+esc(x.field||'')+'" '+(x.due?'checked':'')+'> '+esc(x.display_name)+' - '+esc(x.action)+' '+esc(x.field||'record')+' - '+esc(x.retention)+' - due '+esc((x.due_at||'').slice(0,10)||x.due)+'</label>').join('')||'<span class="muted">No items.</span>')+'</article>').join('');const btn=document.getElementById('retention-review-apply');if(btn)btn.onclick=applyRetentionReview}async function applyRetentionReview(){const selected=Array.from(document.querySelectorAll('.retention-review-item:checked'));const records=[...new Set(selected.map(x=>x.dataset.record).filter(Boolean))];const fields=[...new Set(selected.map(x=>x.dataset.field).filter(Boolean))];const action=val('retention-review-action');const due=document.getElementById('retention-review-due')?checked('retention-review-due'):true;const body={decision:{record_ids:records,fields:fields,action:action,due_only:due},note:'retention calendar review from WebUI'};const r=await fetch('/manax/api/people/retention/review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await load();await loadRetentionCalendar()}async function applyRetention(){const r=await fetch('/manax/api/people/retention',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({apply:true,note:'applied from WebUI retention panel'})});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await load();await loadRetention()}async function applyRetentionPolicy(){try{const raw=document.getElementById('retention-policy-json').value||'{\"updates\":[]}';const body=JSON.parse(raw);const r=await fetch('/manax/api/people/retention/policy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await load()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadRetentionPresets(){const r=await fetch('/manax/api/people/retention/presets');const j=await r.json();const sel=document.getElementById('retention-preset');if(sel){sel.innerHTML='<option value="">No preset</option>'+((j.presets||[]).map(p=>'<option value="'+esc(p.id)+'">'+esc(p.label)+'</option>').join(''))}}async function applyRetentionBulk(){const body={decision:{preset_id:val('retention-preset'),record_ids:csv(val('retention-bulk-records')),fields:csv(val('retention-bulk-fields')),retention:val('retention-bulk-label'),apply_to_due_only:checked('retention-bulk-due')},note:'structured retention editor'};const r=await fetch('/manax/api/people/retention/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await load();await loadRetention()}async function confirmBirthday(id){const rec=PEOPLE.find(x=>x.id===id)||{};const b=(rec.important_dates||[]).find(d=>d.kind==='birthday');if(!b){document.getElementById('people-detail').textContent='No birthday date on selected record.';return}const r=await fetch('/manax/api/people/calendar',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'confirm_birthday_reminder',person_id:id,date:b.date,note:'confirmed from entity card'})});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await loadCalendar()}async function loadCalendar(){const r=await fetch('/manax/api/people/calendar');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);document.getElementById('calendar-list').innerHTML=(j.actions||[]).map(a=>'<article class=\"item\"><strong>'+esc(a.action)+' '+esc(a.status)+'</strong><br><span>'+esc(a.display_name)+' '+esc(a.date)+'<br>'+esc(a.id)+'</span><br><button data-revoke-calendar=\"'+esc(a.id)+'\">Revoke</button></article>').join('')||'<p class=\"muted\">No calendar actions.</p>';document.querySelectorAll('button[data-revoke-calendar]').forEach(b=>b.onclick=async()=>{const r=await fetch('/manax/api/people/calendar',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({action:'revoke_birthday_reminder',action_id:b.dataset.revokeCalendar,note:'revoked from WebUI'})});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await loadCalendar()})}async function runLinkingEval(){try{const body=JSON.parse(document.getElementById('linking-eval-json').value||'{\"cases\":[]}');const r=await fetch('/manax/api/people/linking-eval',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function runLinkingGate(){try{const body=JSON.parse(document.getElementById('linking-eval-json').value||'{\"cases\":[]}');const r=await fetch('/manax/api/people/linking-eval/gate',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function runLinkingFixture(){try{const body={path:val('linking-fixture-path')||'internal/people/testdata/entity_linking_seed.json'};const r=await fetch('/manax/api/people/linking-eval/fixture',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function runLinkingCorpus(){try{const body={path:val('linking-fixture-path')||'internal/people/testdata/entity_linking_seed.json'};const r=await fetch('/manax/api/people/linking-corpus',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadOntologyCoverage(){try{const r=await fetch('/manax/api/people/ontology');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadLinkingAnnotations(){try{const r=await fetch('/manax/api/people/linking-annotations?limit=50');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const a=j.annotations||{};const rows=[...(a.candidates||[]),...(a.annotations||[])];document.getElementById('linking-annotations').innerHTML=rows.map(x=>'<article class="item"><strong>'+esc(x.case_id||x.id)+'</strong><br>'+esc((x.left||{}).display_name)+' <b>↔</b> '+esc((x.right||{}).display_name)+'<br>Score: '+esc(Math.round((x.score||0)*1000)/1000)+'; Status: '+esc(x.status)+'<br>Reasons: '+esc((x.reasons||[]).join(', '))+'<br><button data-ann="approve" data-left="'+esc(x.left_id)+'" data-right="'+esc(x.right_id)+'">Approve same</button><button data-ann="different" data-left="'+esc(x.left_id)+'" data-right="'+esc(x.right_id)+'">Approve different</button><button data-ann="reject" data-left="'+esc(x.left_id)+'" data-right="'+esc(x.right_id)+'">Reject row</button></article>').join('')||'<p class="muted">No pair candidates.</p>';document.querySelectorAll('button[data-ann]').forEach(b=>b.onclick=()=>saveAnnotation(b.dataset.left,b.dataset.right,b.dataset.ann))}catch(e){document.getElementById('people-error').textContent=String(e)}}async function saveAnnotation(left,right,mode){try{const body={left_id:left,right_id:right,same_entity:mode==='approve',status:mode==='reject'?'rejected':'approved',annotator:'manax_webui'};const r=await fetch('/manax/api/people/linking-annotations',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await loadLinkingAnnotations()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadPrivacyAudit(){try{const r=await fetch('/manax/api/people/privacy-audit');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadAnnotationProtocol(){try{const r=await fetch('/manax/api/people/annotation-protocol');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadAnnotationQueue(){try{const body={reviewers:['reviewer_a','reviewer_b'],include_candidates:true,include_hard_negatives:true,protocol_policy:{min_reviewers:2,agreement_threshold:0.67,hard_negative_limit:80,hard_negative_min_score:0.25,hard_negative_max_score:0.69}};const r=await fetch('/manax/api/people/annotation-queue',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadOntologySchema(){try{const r=await fetch('/manax/api/people/ontology-schema');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadEntityDossier(){try{const params=new URLSearchParams();const q=val('people-search');const k=val('people-kind');const st=val('people-filter-status');if(q)params.set('q',q);if(k)params.set('kind',k);if(st)params.set('status',st);params.set('limit','120');const r=await fetch('/manax/api/people/dossier?'+params.toString());const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const d=j.dossier||{};document.getElementById('dossier-list').innerHTML=(d.records||[]).map(x=>'<article class="tile"><strong>'+esc(x.display_name||x.id)+'</strong><span>Kind: '+esc(x.entity_kind)+'<br>Status: '+esc(x.verification_status)+'<br>Completeness: '+esc(Math.round((x.completeness_ratio||0)*100))+'%<br>Contacts: '+esc(x.contact_count||0)+'; Social: '+esc(x.social_count||0)+'; Dates: '+esc(x.important_date_count||0)+'<br>Claims: '+esc(x.claim_count||0)+'; Facets: '+esc(x.facet_count||0)+'<br>Missing: '+esc((x.missing_fields||[]).join(', ')||'-')+'<br>Warnings: '+esc((x.review_warnings||[]).join('; ')||'-')+'</span></article>').join('')||'<p class="muted">No dossier rows.</p>'}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadEntityQuality(){try{const params=new URLSearchParams();const q=val('people-search');const k=val('people-kind');const st=val('people-filter-status');if(q)params.set('q',q);if(k)params.set('kind',k);if(st)params.set('status',st);params.set('limit','120');const r=await fetch('/manax/api/people/dossier/quality?'+params.toString());const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const d=j.quality||{};document.getElementById('quality-list').innerHTML=(d.issues||[]).slice(0,24).map(x=>'<article class="tile"><strong>'+esc((x.severity||'info').toUpperCase())+' - '+esc(x.code||'issue')+'</strong><span>'+esc(x.display_name||x.record_id||'-')+'<br>Field: '+esc(x.field||'-')+'<br>'+esc(x.explanation||'')+'<br>Action: '+esc(x.recommended_action||'-')+'</span></article>').join('')||'<p class="muted">No quality issues for current filter.</p>'}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadEntityReadiness(){try{const params=new URLSearchParams();const q=val('people-search');const k=val('people-kind');const st=val('people-filter-status');if(q)params.set('q',q);if(k)params.set('kind',k);if(st)params.set('status',st);params.set('limit','120');const r=await fetch('/manax/api/people/dossier/readiness?'+params.toString());const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const d=j.readiness||{};document.getElementById('readiness-list').innerHTML=(d.records||[]).map(x=>'<article class="tile"><strong>'+esc(x.display_name||x.id)+'</strong><span>Kind: '+esc(x.entity_kind)+'<br>Status: '+esc(x.verification_status)+'<br>Readiness: '+esc(Math.round((x.overall_readiness||0)*100))+'%<br>Review debt: '+esc(x.review_debt||0)+'<br>'+((x.actions||[]).map(a=>esc(a.action)+': '+(a.ready?'ready':'blocked')+' ('+esc(Math.round((a.score||0)*100))+'%)').join('<br>')||'No action gates')+'<br>Next: '+esc((x.recommended_next_steps||[]).join('; ')||'-')+'</span></article>').join('')||'<p class="muted">No readiness rows.</p>'}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadClaimReviewQueue(){try{const params=new URLSearchParams();const q=val('people-search');const k=val('people-kind');const st=val('people-filter-status');if(q)params.set('q',q);if(k)params.set('kind',k);if(st)params.set('status',st);params.set('limit','120');const r=await fetch('/manax/api/people/dossier/claim-review?'+params.toString());const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const d=j.claim_review||{};document.getElementById('claim-review-list').innerHTML=(d.items||[]).map(x=>'<article class="tile"><strong>'+esc(x.display_name||x.record_id)+'</strong><span>'+esc((x.claim||{}).domain)+'.'+esc((x.claim||{}).field)+': '+esc((x.claim||{}).value)+'<br>Status: '+esc((x.claim||{}).verification_status||'needs_review')+'<br>Sensitivity: '+esc((x.claim||{}).sensitivity||'normal')+'<br>Reasons: '+esc((x.reasons||[]).join(', ')||'-')+'<br>Next: '+esc(x.recommended_action||'-')+'</span><button data-claim-action="approve" data-record="'+esc(x.record_id)+'" data-key="'+esc(x.claim_key)+'">Approve</button><button data-claim-action="reject" data-record="'+esc(x.record_id)+'" data-key="'+esc(x.claim_key)+'" class="danger">Reject</button><button data-claim-action="edit" data-record="'+esc(x.record_id)+'" data-key="'+esc(x.claim_key)+'" data-domain="'+esc((x.claim||{}).domain)+'" data-field="'+esc((x.claim||{}).field)+'" data-value="'+esc((x.claim||{}).value)+'" data-status="'+esc((x.claim||{}).verification_status||'needs_review')+'" data-sensitivity="'+esc((x.claim||{}).sensitivity||'normal')+'">Edit</button></article>').join('')||'<p class="muted">No claim review rows.</p>';document.querySelectorAll('button[data-claim-action]').forEach(b=>b.onclick=()=>applyClaimReview(b.dataset))}catch(e){document.getElementById('people-error').textContent=String(e)}}let CLAIM_EDIT=null;function claimText(c){return 'Domain: '+esc(c.domain||'-')+'<br>Field: '+esc(c.field||'-')+'<br>Value: '+esc(c.value||'-')+'<br>Status: '+esc(c.verification_status||'-')+'<br>Sensitivity: '+esc(c.sensitivity||'normal')}function updateClaimEditPreview(){if(!CLAIM_EDIT)return;const after={domain:val('claim-edit-domain'),field:val('claim-edit-field'),value:val('claim-edit-value'),verification_status:val('claim-edit-status'),sensitivity:val('claim-edit-sensitivity')};document.getElementById('claim-edit-before').innerHTML=claimText(CLAIM_EDIT.before||{});document.getElementById('claim-edit-after').innerHTML=claimText(after)}function renderClaimDiffResponse(result){const rows=((result||{}).diff||[]).map(d=>'<article class="tile"><strong>'+esc(d.field)+'</strong><span>Before: '+esc(d.before||'<empty>')+'<br>After: '+esc(d.after||'<empty>')+'<br>Severity: '+esc(d.severity||'-')+'<br>'+esc(d.explanation||'')+'</span></article>').join('');document.getElementById('claim-diff-preview-panel').innerHTML='<strong>Visual edited-claim diff</strong><section class="grid">'+(rows||'<p class="muted">No field-level diff returned.</p>')+'</section>'}function renderClaimValidation(v){const rows=((v||{}).findings||[]).map(f=>'<article class="tile"><strong>'+esc(f.severity||'info')+' - '+esc(f.code||'')+'</strong><span>Field: '+esc(f.field||'-')+'<br>'+esc(f.message||'')+'</span></article>').join('');document.getElementById('claim-validation-list').innerHTML='<article class="tile"><strong>Claim validation</strong><span>Valid: '+esc((v||{}).valid)+'<br>Blocking: '+esc((v||{}).blocking)+'<br>'+esc((v||{}).explanation||'')+'</span></article>'+(rows||'<article class="tile"><strong>No validation findings</strong><span>No local blockers were found.</span></article>')}async function validateClaimEditor(){if(!CLAIM_EDIT){document.getElementById('claim-validation-list').innerHTML='<p class="muted">Select a claim with Edit before validating.</p>';return}try{const body={record_id:CLAIM_EDIT.record,claim_key:CLAIM_EDIT.key,action:'edit',actor:'manax_webui',status:val('claim-edit-status'),replacement:{domain:val('claim-edit-domain'),field:val('claim-edit-field'),value:val('claim-edit-value'),confidence:0.9,weight:0.9,source:'manual',verification_status:val('claim-edit-status'),sensitivity:val('claim-edit-sensitivity')}};const r=await fetch('/manax/api/people/dossier/claim-review/validate',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok&&r.status!==422)throw new Error(JSON.stringify(j));renderClaimValidation(j.claim_validation||{});document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}function openClaimEditor(d){CLAIM_EDIT={record:d.record,key:d.key,before:{domain:d.domain||'',field:d.field||'',value:d.value||'',verification_status:d.status||'needs_review',sensitivity:d.sensitivity||'normal'}};document.getElementById('claim-edit-domain').value=d.domain||'';document.getElementById('claim-edit-field').value=d.field||'';document.getElementById('claim-edit-value').value=d.value||'';document.getElementById('claim-edit-sensitivity').value=d.sensitivity||'normal';document.getElementById('claim-edit-status').value='verified';document.getElementById('claim-editor').hidden=false;updateClaimEditPreview();prefillFactFromClaim();document.getElementById('claim-edit-value').focus()}function closeClaimEditor(){CLAIM_EDIT=null;document.getElementById('claim-editor').hidden=true}async function submitClaimEditor(){if(!CLAIM_EDIT)return;try{const body={record_id:CLAIM_EDIT.record,claim_key:CLAIM_EDIT.key,action:'edit',actor:'manax_webui',promote_to_structured_fields:true,status:val('claim-edit-status'),replacement:{domain:val('claim-edit-domain'),field:val('claim-edit-field'),value:val('claim-edit-value'),confidence:0.9,weight:0.9,source:'manual',verification_status:val('claim-edit-status'),sensitivity:val('claim-edit-sensitivity')}};const r=await fetch('/manax/api/people/dossier/claim-review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);renderClaimDiffResponse(j.claim_review_result||j);closeClaimEditor();await loadClaimReviewQueue();await load()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function applyClaimReview(d){try{if(d.claimAction==='edit'){openClaimEditor(d);return}let body={record_id:d.record,claim_key:d.key,action:d.claimAction,actor:'manax_webui',promote_to_structured_fields:true};const r=await fetch('/manax/api/people/dossier/claim-review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);renderClaimDiffResponse(j.claim_review_result||j);await loadClaimReviewQueue();await load()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function bulkClaimReview(dryRun){try{const body={selection_mode:'queue',query:{dossier:{limit:50,include_sensitive:checked('include-sensitive')}},default_action:'approve',promote_to_structured_fields:true,dry_run:dryRun,max_items:50,actor:'manax_webui_bulk',note:dryRun?'bulk preview':'bulk approved from visible review queue'};const r=await fetch('/manax/api/people/dossier/claim-review/bulk',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('claim-bulk-preview-panel').textContent=JSON.stringify(j.claim_bulk_review||j,null,2);document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);await loadClaimReviewQueue();if(!dryRun)await load()}catch(e){document.getElementById('people-error').textContent=String(e)}}function prefillFactFromClaim(){if(!CLAIM_EDIT)return;document.getElementById('fact-record').value=CLAIM_EDIT.record||'';document.getElementById('fact-claim-key').value=CLAIM_EDIT.key||'';document.getElementById('fact-domain').value=(CLAIM_EDIT.before||{}).domain||'';document.getElementById('fact-field').value=(CLAIM_EDIT.before||{}).field||'';document.getElementById('fact-value').value=(CLAIM_EDIT.before||{}).value||'';document.getElementById('provider-record').value=CLAIM_EDIT.record||''}async function applyManualFact(action){try{const body={record_id:val('fact-record'),claim_key:val('fact-claim-key'),action:action,actor:'manax_webui',note:'manual fact '+action,claim:{domain:val('fact-domain'),field:val('fact-field'),value:val('fact-value'),confidence:1,weight:0.9,source:'manual',verification_status:'verified',sensitivity:'normal'}};const r=await fetch('/manax/api/people/facts',{method:action==='delete'?'DELETE':'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('manual-fact-result').textContent=JSON.stringify(j.manual_fact||j,null,2);document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);if(!r.ok)throw new Error(JSON.stringify(j));await load();await loadClaimReviewQueue()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function runProviderAction(dryRun){try{const body={record_id:val('provider-record'),action:val('provider-action'),provider:val('provider-name'),recipient:val('provider-recipient'),subject:val('provider-subject'),body:val('provider-body'),date:val('provider-date'),endpoint:val('provider-endpoint'),auth_reference:val('provider-auth'),granted_scopes:csv(val('provider-scopes')),terms_accepted:checked('provider-terms'),confirmed:checked('provider-confirmed'),confirmation_phrase:val('provider-phrase'),dry_run:dryRun,actor:'manax_webui_provider'};const r=await fetch('/manax/api/people/provider-actions',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('provider-action-result').textContent=JSON.stringify(j.provider_action||j,null,2);document.getElementById('provider-audit-preview').textContent=JSON.stringify((j.provider_action||{}).audit_preview||j,null,2);document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);if(!r.ok)throw new Error(JSON.stringify(j));await load()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadProviderActions(){try{const r=await fetch('/manax/api/people/provider-actions?limit=25');const j=await r.json();document.getElementById('provider-action-result').textContent=JSON.stringify(j,null,2);document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);if(!r.ok)throw new Error(JSON.stringify(j))}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadTrustRoots(){try{const r=await fetch('/manax/api/quality/trust-roots/registry');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);const reg=j.trust_root_registry||{};document.getElementById('trust-current-key').value=reg.current_key_id||'';document.getElementById('trust-rotation-days').value=reg.rotation_days||180;document.getElementById('trust-roots-json').value=JSON.stringify(reg.roots||[],null,2);renderTrustRoots(j)}catch(e){document.getElementById('people-error').textContent=String(e)}}function renderTrustRoots(j){const t=j.trust_roots||{};document.getElementById('trust-roots-list').innerHTML=card('Trust roots','Roots: '+esc((t.roots||[]).length)+'<br>Blockers: '+esc((t.blockers||[]).join(', ')||'-')+'<br>Warnings: '+esc((t.warnings||[]).join(', ')||'-')+'<br>'+esc((t.recommendations||[]).join(' | ')))}async function saveTrustRoots(){try{const roots=JSON.parse(document.getElementById('trust-roots-json').value||'[]');const body={current_key_id:val('trust-current-key'),rotation_days:Number(val('trust-rotation-days')||180),roots:roots};const r=await fetch('/manax/api/quality/trust-roots/registry',{method:'PUT',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);if(!r.ok)throw new Error(JSON.stringify(j));renderTrustRoots(j)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function deleteTrustRoots(){try{const r=await fetch('/manax/api/quality/trust-roots/registry',{method:'DELETE'});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2);if(!r.ok)throw new Error(JSON.stringify(j));await loadTrustRoots()}catch(e){document.getElementById('people-error').textContent=String(e)}}async function exportQualityArtifact(){try{const r=await fetch('/manax/api/quality/export?format=jsonl&sign=1&algorithm=ed25519');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('people-detail').textContent=JSON.stringify(j.quality_export||j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadMigrationReport(){try{const r=await fetch('/manax/api/people/migration');const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function loadCalendarAdapterPlan(){try{const r=await fetch('/manax/api/people/calendar-adapter',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({provider:'ics',dry_run:true})});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}async function exportPrivacyGovernance(){try{const signer=prompt('Signer ID','manax_webui')||'manax_webui';const key=prompt('Optional HMAC key. Leave empty for digest-only report.','')||'';const r=await fetch('/manax/api/people/privacy-audit/export',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({signer_id:signer,hmac_key:key,format:'jsonl',detached_signature:true,include_records:false})});const j=await r.json();document.getElementById('people-detail').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('people-error').textContent=String(e)}}['people-search','people-kind','people-filter-status'].forEach(id=>document.getElementById(id).oninput=renderList);document.getElementById('people-refresh').onclick=load;document.getElementById('duplicates-load').onclick=loadDuplicates;document.getElementById('retention-load').onclick=loadRetention;document.getElementById('retention-calendar-load').onclick=loadRetentionCalendar;document.getElementById('retention-apply').onclick=applyRetention;document.getElementById('retention-policy-apply').onclick=applyRetentionPolicy;document.getElementById('retention-bulk-apply').onclick=applyRetentionBulk;document.getElementById('calendar-load').onclick=loadCalendar;document.getElementById('linking-eval-run').onclick=runLinkingEval;document.getElementById('linking-gate-run').onclick=runLinkingGate;document.getElementById('linking-fixture-run').onclick=runLinkingFixture;document.getElementById('linking-corpus-run').onclick=runLinkingCorpus;document.getElementById('linking-annotations-load').onclick=loadLinkingAnnotations;document.getElementById('ontology-run').onclick=loadOntologyCoverage;document.getElementById('privacy-audit-run').onclick=loadPrivacyAudit;document.getElementById('annotation-protocol-run').onclick=loadAnnotationProtocol;document.getElementById('annotation-queue-run').onclick=loadAnnotationQueue;document.getElementById('ontology-schema-run').onclick=loadOntologySchema;document.getElementById('dossier-run').onclick=loadEntityDossier;document.getElementById('readiness-run').onclick=loadEntityReadiness;document.getElementById('quality-run').onclick=loadEntityQuality;document.getElementById('claim-review-run').onclick=loadClaimReviewQueue;document.getElementById('migration-run').onclick=loadMigrationReport;document.getElementById('claim-edit-submit').onclick=submitClaimEditor;document.getElementById('claim-edit-cancel').onclick=closeClaimEditor;['claim-edit-domain','claim-edit-field','claim-edit-value','claim-edit-sensitivity','claim-edit-status'].forEach(id=>document.getElementById(id).oninput=updateClaimEditPreview);document.getElementById('claim-validate').onclick=validateClaimEditor;document.getElementById('claim-bulk-preview').onclick=()=>bulkClaimReview(true);document.getElementById('claim-bulk-apply').onclick=()=>bulkClaimReview(false);document.getElementById('quality-export-run').onclick=exportQualityArtifact;document.getElementById('calendar-adapter-plan').onclick=loadCalendarAdapterPlan;document.getElementById('privacy-export-run').onclick=exportPrivacyGovernance;document.getElementById('manual-fact-add').onclick=()=>applyManualFact('add');document.getElementById('manual-fact-submit-add').onclick=()=>applyManualFact('add');document.getElementById('manual-fact-submit-edit').onclick=()=>applyManualFact('edit');document.getElementById('manual-fact-submit-delete').onclick=()=>applyManualFact('delete');document.getElementById('provider-action-preview').onclick=()=>runProviderAction(true);document.getElementById('provider-action-apply').onclick=()=>runProviderAction(false);document.getElementById('provider-action-history').onclick=loadProviderActions;document.getElementById('trust-roots-run').onclick=loadTrustRoots;document.getElementById('trust-roots-load').onclick=loadTrustRoots;document.getElementById('trust-roots-save').onclick=saveTrustRoots;document.getElementById('trust-roots-delete').onclick=deleteTrustRoots;document.getElementById('entity-clear').onclick=()=>{document.getElementById('people-form').reset();document.getElementById('entity-id').value='';document.getElementById('entity-kind').value='person';document.getElementById('entity-verification').value='needs_review'};loadRetentionPresets();load();</script><script defer src="/manax/app.js"></script></body></html>`

const knowledgeTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} Knowledge Graph</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav>
<main><h1>Knowledge graph</h1><p class="muted">Weighted multigraph projection from verified and review-pending entity records. Search accepts simple phrases such as birthdays, contacts, markets, jurisdictions, people, companies, or neighbors of Alice.</p><section id="graph-overview" class="grid"></section><section id="graph-error" class="error"></section>
<section class="toolbar"><label>Search <input id="graph-q" placeholder="people, contacts, markets, neighbors of Alice"></label><label>Node kind <select id="graph-kind"><option value="">Auto/any</option><option>person</option><option>company</option><option>organization</option><option>institution</option><option>community</option><option>government</option><option>market</option><option>jurisdiction</option><option>preference</option><option>contact_channel</option><option>important_date</option></select></label><label>Predicate <select id="graph-predicate"><option value="">Auto/any</option><option>affiliated_with</option><option>has_profession</option><option>related_as</option><option>has_preference</option><option>has_contact</option><option>has_important_date</option><option>has_facet</option><option>in_jurisdiction</option><option>serves_market</option></select></label><label>Min weight <input id="graph-min-weight" type="number" min="0" max="1" step="0.05" value="0"></label><button id="graph-search">Search</button><button id="graph-guided">Guided search</button><button id="graph-quality">Quality report</button><button id="graph-backend-plan">Backend plan</button><button id="graph-migration-matrix">Migration matrix</button><button id="graph-benchmark">Benchmark</button><button id="graph-kuzu-benchmark">Kuzu disposable benchmark</button><button id="graph-rebuild">Rebuild</button></section><section id="graph-chips"></section>
<section class="card wide"><h2>Graph quality</h2><p class="muted">Local graph linting for dangling edges, duplicate IDs, raw contact-label leaks, missing weight explanations, and multigraph context gaps.</p><div id="graph-quality-list" class="grid"></div></section><section class="card wide"><h2>Graph backend contingency</h2><p class="muted">Local backend plan for embedded JSON, Kuzu CLI synchronization, GBrain/PGLite bridge, and external graph engines. No downloads or external writes are performed by this report.</p><div id="graph-backend-list" class="grid"></div></section><section class="card wide"><h2>Graph migration matrix</h2><p class="muted">Conservative migration evidence matrix with acceptance gates and rollback triggers. It is not a fabricated benchmark.</p><div id="graph-migration-matrix-list" class="grid"></div></section><section class="card wide"><h2>Empirical graph benchmark</h2><p class="muted">Measures the embedded JSON graph search path on the current workspace. Optional backend rows are evidence checklists, not fabricated benchmark numbers.</p><div id="graph-benchmark-list" class="grid"></div></section><section class="card wide"><h2>Disposable Kuzu benchmark</h2><p class="muted">Runs only when a Kuzu CLI executable is configured. It uses a temporary snapshot and never replaces the embedded JSON authority graph.</p><div id="graph-kuzu-benchmark-list" class="grid"></div></section>
<section class="card wide"><h2>Visual graph</h2><p class="muted">Click a node to run neighborhood search. Shift-click or Alt-click a node to lock/unlock its saved coordinate; locked nodes are drawn in amber and stay fixed during computed layouts.</p><section class="toolbar"><button id="graph-zoom-in" type="button">Zoom in</button><button id="graph-zoom-out" type="button">Zoom out</button><button id="graph-reset-view" type="button">Reset view</button><label><input id="graph-hide-weak" type="checkbox" style="width:auto"> Hide weak edges</label><label><input id="graph-edge-labels" type="checkbox" style="width:auto" checked> Edge labels</label><label><input id="graph-cluster-kind" type="checkbox" style="width:auto" checked> Cluster by kind</label><label>Collapse kind <select id="graph-collapse-kind"><option value="">None</option><option>person</option><option>company</option><option>organization</option><option>institution</option><option>community</option><option>government</option><option>preference</option><option>contact_channel</option><option>important_date</option><option>market</option><option>jurisdiction</option></select></label><button id="graph-toggle-collapse" type="button">Toggle collapse</button><label>Hide predicates <input id="graph-hidden-predicates" placeholder="has_contact,has_preference"></label><section id="graph-predicate-matrix" class="item"></section><button id="graph-layout" type="button">Compute force layout</button><button id="graph-projection" type="button">Cluster projection</button><button id="graph-drilldown" type="button">Drill down selection</button><button id="graph-overlay" type="button">Nested overlay</button><label>Saved view <select id="graph-saved-view"><option value="">Unsaved/current</option></select></label><button id="graph-save-view" type="button">Save view</button><button id="graph-delete-view" type="button">Delete view</button><button id="graph-kuzu-sync" type="button">Sync Kuzu</button><button id="graph-kuzu-install" type="button">Ensure Kuzu CLI</button><button id="graph-kuzu-smoke" type="button">Managed Kuzu smoke</button></section><svg id="graph-svg" class="graphbox" role="img" aria-label="Knowledge graph overview"></svg><section id="graph-overlay-panel" class="item" style="display:none"><h3>Nested overlay panel</h3><p class="muted">Overlay renders selected drill-down nodes without replacing the main canvas.</p><button id="graph-overlay-close" type="button">Close overlay</button><svg id="graph-overlay-svg" class="graphbox" role="img" aria-label="Nested graph overlay"></svg><pre id="graph-overlay-raw"></pre></section><pre id="graph-explanation"></pre></section>
<section class="grid"><a class="tile" href="/manax/api/knowledge/export?format=json">Export JSON</a><a class="tile" href="/manax/api/knowledge/export?format=jsonl">Export JSONL</a><a class="tile" href="/manax/api/knowledge/export?format=graphml">Export GraphML</a><a class="tile" href="/manax/api/knowledge/export?format=cypher">Export Cypher</a><a class="tile" href="/manax/api/knowledge/kuzu">Kuzu status JSON</a></section><section class="card wide"><h2>Kuzu query</h2><p class="muted">Explicit operator query against configured kuzu_cli backend. Disabled unless knowledgeGraph.engine is kuzu_cli.</p><textarea id="kuzu-query" rows="4" placeholder="MATCH (n) RETURN n LIMIT 10;"></textarea><button id="kuzu-query-run" type="button">Run Kuzu query</button></section><section class="card wide"><h2>Import JSON/JSONL snapshot</h2><p class="muted">Imports replace the current graph snapshot. Rebuild from people memory remains the source-of-truth recovery path.</p><label>Format <select id="import-format"><option value="json">JSON</option><option value="jsonl">JSONL</option></select></label><textarea id="import-body" rows="6" placeholder="Paste trusted graph snapshot JSON or JSONL"></textarea><button id="graph-import">Import snapshot</button></section>
<section class="card wide"><h2>Graph correction overlay</h2><p class="muted">Rebuild-safe operator edits for presentation and review. Correct the source people-memory record when the underlying fact is wrong; use this overlay for graph-specific labels, tombstones, and manual relationship display fixes.</p><div class="toolbar"><input id="graph-correction-id" placeholder="correction id optional"><select id="graph-correction-operation"><option value="upsert">upsert</option><option value="delete">delete</option></select><select id="graph-correction-target"><option value="node">node</option><option value="edge">edge</option></select><input id="graph-correction-target-id" placeholder="target id for delete or existing id"><input id="graph-correction-kind" placeholder="node kind"><input id="graph-correction-label" placeholder="node label"><input id="graph-correction-from" placeholder="edge from node id"><input id="graph-correction-to" placeholder="edge to node id"><input id="graph-correction-predicate" placeholder="edge predicate"><input id="graph-correction-weight" placeholder="edge weight 0..1"><input id="graph-correction-reason" placeholder="reason"><label><input id="graph-correction-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-correction-phrase" placeholder="type APPLY"><button id="graph-correction-apply" type="button">Apply correction</button><button id="graph-correction-delete" type="button">Delete correction</button></div><div id="graph-correction-panel" class="grid"></div><details><summary>Correction governance JSON</summary><pre id="graph-correction-raw">Loading...</pre></details></section><section class="card wide"><h2>Effective-view diff review</h2><p class="muted">Review the chain from generated graph projection to user correction and final effective graph result. This panel is for audit and provenance review before export, Kuzu sync, or downstream use.</p><div class="toolbar"><input id="graph-effective-limit" placeholder="limit" value="120"><button id="graph-effective-refresh" type="button">Refresh effective view</button></div><div id="graph-effective-summary" class="grid"></div><div id="graph-effective-steps" class="grid"></div><details><summary>Effective-view JSON</summary><pre id="graph-effective-raw">Loading...</pre></details></section><section class="card wide"><h2>Source-fact backlinks</h2><p class="muted">Trace an effective graph node or edge back to source people-memory records, exact editable facts, evidence snippets, and review history. Use this before changing graph corrections, exports, or Kuzu sync.</p><div class="toolbar"><input id="graph-backlink-object" placeholder="node or edge id"><input id="graph-backlink-limit" placeholder="limit" value="80"><button id="graph-backlink-refresh" type="button">Trace source facts</button></div><div id="graph-backlink-summary" class="grid"></div><div id="graph-backlink-list" class="grid"></div><details><summary>Source-fact backlink JSON</summary><pre id="graph-backlink-raw">Loading...</pre></details></section><section class="card wide"><h2>Source-fact edit handoff</h2><p class="muted">Open an editable source fact from the KG backlink panel, validate the proposed change, apply it with APPLY, rebuild the graph, and inspect before/after graph impact.</p><div class="toolbar"><input id="graph-edit-object" placeholder="graph object id"><input id="graph-edit-record" placeholder="people record id"><input id="graph-edit-path" placeholder="fact path"><select id="graph-edit-action"><option value="edit">edit</option><option value="delete">delete</option></select><input id="graph-edit-value" placeholder="new value"><input id="graph-edit-expected" placeholder="expected previous value"><input id="graph-edit-note" placeholder="note"><label><input id="graph-edit-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-edit-phrase" placeholder="type APPLY"><button id="graph-edit-preview" type="button">Validate edit</button><button id="graph-edit-apply" type="button">Apply + rebuild</button></div><div id="graph-edit-summary" class="grid"></div><div id="graph-edit-impact" class="grid"></div><details><summary>Source-fact edit handoff JSON</summary><pre id="graph-edit-raw">Not loaded.</pre></details></section><section class="card wide"><h2>Source-fact edit impact queue</h2><p class="muted">Review every source-fact handoff that changed the graph. Accept the impact, mark it for follow-up, or run a reverse source-fact edit rollback before Kuzu export or downstream automation.</p><div class="toolbar"><input id="graph-impact-task" placeholder="impact task id"><select id="graph-impact-status"><option value="accepted">accepted</option><option value="needs_followup">needs_followup</option><option value="reverted">reverted</option></select><input id="graph-impact-note" placeholder="review or rollback note"><label><input id="graph-impact-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-impact-phrase" placeholder="type APPLY"><button id="graph-impact-refresh" type="button">Refresh impact queue</button><button id="graph-impact-status-apply" type="button">Apply status</button><button id="graph-impact-rollback" type="button">Rollback through source fact</button></div><div id="graph-impact-summary" class="grid"></div><div id="graph-impact-list" class="grid"></div><details><summary>Source-fact edit impact queue JSON</summary><pre id="graph-impact-raw">Not loaded.</pre></details></section><section class="card wide"><h2>Source-fact edit review dashboard</h2><p class="muted">Group pending source-fact graph-impact tasks by record, exact fact path, and severity. Batch-accept only low-risk reversible edits; destructive and high-impact edits remain manual-review only.</p><div class="toolbar"><select id="graph-review-status"><option value="">all statuses</option><option value="pending_review">pending_review</option><option value="accepted">accepted</option><option value="needs_followup">needs_followup</option><option value="reverted">reverted</option></select><select id="graph-review-severity"><option value="">all severities</option><option value="low">low</option><option value="moderate">moderate</option><option value="high">high</option><option value="destructive">destructive</option></select><input id="graph-review-record" placeholder="record id filter"><input id="graph-review-path" placeholder="fact path filter"><input id="graph-review-limit" placeholder="limit" value="120"><input id="graph-review-task-ids" placeholder="optional task ids, comma-separated"><input id="graph-review-note" placeholder="batch review note"><label><input id="graph-review-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-review-phrase" placeholder="type APPLY"><button id="graph-review-refresh" type="button">Refresh review dashboard</button><button id="graph-review-batch-accept" type="button">Batch accept low-risk</button></div><div id="graph-review-summary" class="grid"></div><div id="graph-review-groups" class="grid"></div><div id="graph-review-tasks" class="grid"></div><details><summary>Source-fact edit review dashboard JSON</summary><pre id="graph-review-raw">Not loaded.</pre></details></section><section class="card wide"><h2>Source-fact review evidence drilldown</h2><p class="muted">Inspect one dashboard task in a single panel: exact source fact, evidence snippets, verification history, graph before/after impact, and accept / follow-up / rollback decisions.</p><div class="toolbar"><input id="graph-drill-task" placeholder="task id"><input id="graph-drill-object" placeholder="object id optional"><input id="graph-drill-record" placeholder="record id optional"><input id="graph-drill-path" placeholder="fact path optional"><input id="graph-drill-limit" placeholder="limit" value="80"><input id="graph-drill-note" placeholder="decision note"><label><input id="graph-drill-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-drill-phrase" placeholder="type APPLY"><button id="graph-drill-refresh" type="button">Refresh drilldown</button><button id="graph-drill-accept" type="button">Accept</button><button id="graph-drill-followup" type="button">Needs follow-up</button><button id="graph-drill-rollback" type="button">Rollback</button></div><div id="graph-drill-summary" class="grid"></div><div id="graph-drill-source" class="grid"></div><div id="graph-drill-impact" class="grid"></div><details><summary>Source-fact review drilldown JSON</summary><pre id="graph-drill-raw">Not loaded.</pre></details></section><section class="card wide"><h2>Source-fact review audit export</h2><p class="muted">Export evidence-backed review decisions as a local hash-sealed audit bundle. JSON keeps full provenance; JSONL is suitable for append-only review evidence; CSV is spreadsheet-friendly.</p><div class="toolbar"><select id="graph-audit-status"><option value="">all statuses</option><option value="pending_review">pending_review</option><option value="accepted">accepted</option><option value="needs_followup">needs_followup</option><option value="reverted">reverted</option></select><select id="graph-audit-severity"><option value="">all severities</option><option value="low">low</option><option value="moderate">moderate</option><option value="high">high</option><option value="destructive">destructive</option></select><select id="graph-audit-format"><option value="json">json</option><option value="jsonl">jsonl</option><option value="csv">csv</option></select><input id="graph-audit-record" placeholder="record id filter"><input id="graph-audit-path" placeholder="fact path filter"><input id="graph-audit-task-ids" placeholder="task ids comma-separated"><input id="graph-audit-limit" placeholder="limit" value="120"><input id="graph-audit-note" placeholder="export note"><button id="graph-audit-refresh" type="button">Build audit export</button><button id="graph-audit-download" type="button">Download export</button></div><div id="graph-audit-summary" class="grid"></div><div id="graph-audit-rows" class="grid"></div><details><summary>Source-fact review audit export JSON / preview</summary><pre id="graph-audit-raw">Not loaded.</pre></details></section><section class="card wide"><h2>Source-fact review audit replay and drift checker</h2><p class="muted">Replay a Layer 70 audit bundle or compact regression fixtures against the current people and graph workspaces. The report classifies each fixture as stable, drifted, missing_source, changed_evidence, or missing_task before downstream KG export.</p><div class="toolbar"><select id="graph-replay-status"><option value="">all statuses</option><option value="pending_review">pending_review</option><option value="accepted">accepted</option><option value="needs_followup">needs_followup</option><option value="reverted">reverted</option></select><select id="graph-replay-severity"><option value="">all severities</option><option value="low">low</option><option value="moderate">moderate</option><option value="high">high</option><option value="destructive">destructive</option></select><input id="graph-replay-record" placeholder="record id filter"><input id="graph-replay-path" placeholder="fact path filter"><input id="graph-replay-task-ids" placeholder="task ids comma-separated"><input id="graph-replay-limit" placeholder="limit" value="120"><select id="graph-replay-format"><option value="json">json</option><option value="jsonl">jsonl</option></select><input id="graph-replay-note" placeholder="replay note"><button id="graph-replay-current" type="button">Replay current audit bundle</button><button id="graph-replay-pasted" type="button">Replay pasted export</button></div><textarea id="graph-replay-encoded" rows="7" placeholder="Optional pasted Layer 70 JSON or JSONL audit export. Leave empty to generate and replay a current bundle."></textarea><div id="graph-replay-summary" class="grid"></div><div id="graph-replay-items" class="grid"></div><details><summary>Source-fact review replay JSON</summary><pre id="graph-replay-raw">Not loaded.</pre></details></section><section class="card wide"><h2>KG replay baseline registry</h2><p class="muted">Save named replay baselines, compare future KG audit replays against them, keep a drift timeline, and export baseline + replay deltas for regression control.</p><div class="toolbar"><input id="graph-baseline-id" placeholder="baseline id"><input id="graph-baseline-name" placeholder="baseline name"><input id="graph-baseline-tags" placeholder="tags comma-separated"><input id="graph-baseline-note" placeholder="baseline or comparison note"><input id="graph-baseline-limit" placeholder="limit" value="120"><select id="graph-baseline-format"><option value="json">json</option><option value="jsonl">jsonl</option><option value="csv">csv</option></select><label><input id="graph-baseline-save-timeline" type="checkbox" style="width:auto"> save timeline</label><label><input id="graph-baseline-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-baseline-phrase" placeholder="type APPLY"><button id="graph-baseline-refresh" type="button">Refresh baselines</button><button id="graph-baseline-save" type="button">Save named baseline</button><button id="graph-baseline-compare" type="button">Compare baseline</button><button id="graph-baseline-download" type="button">Download delta</button><button id="graph-baseline-delete" type="button">Delete baseline</button></div><div id="graph-baseline-summary" class="grid"></div><div id="graph-baseline-list" class="grid"></div><div id="graph-baseline-comparison" class="grid"></div><details><summary>KG replay baseline registry JSON</summary><pre id="graph-baseline-raw">Not loaded.</pre></details></section><section class="card wide"><h2>KG replay baseline promotion and retention policy</h2><p class="muted">Promote replay baselines to protected regression authorities, archive old candidates, preview retention pruning, and prevent accidental deletion of protected baselines.</p><div class="toolbar"><input id="graph-baseline-policy-id" placeholder="baseline id"><select id="graph-baseline-policy-status"><option value="candidate">candidate</option><option value="protected">protected</option><option value="archived">archived</option></select><input id="graph-baseline-policy-protected-id" placeholder="protected baseline id for promotion check"><label><input id="graph-baseline-policy-allow-regression" type="checkbox" style="width:auto"> allow regression</label><input id="graph-baseline-policy-max-candidate" placeholder="max candidates" value="12"><input id="graph-baseline-policy-max-archived" placeholder="max archived" value="40"><input id="graph-baseline-policy-max-tag" placeholder="max per tag"><select id="graph-baseline-policy-format"><option value="json">json</option><option value="jsonl">jsonl</option><option value="csv">csv</option></select><input id="graph-baseline-policy-note" placeholder="policy note"><label><input id="graph-baseline-policy-confirmed" type="checkbox" style="width:auto"> confirmed</label><input id="graph-baseline-policy-phrase" placeholder="type APPLY"><button id="graph-baseline-policy-refresh" type="button">Refresh policy</button><button id="graph-baseline-policy-update" type="button">Update status</button><button id="graph-baseline-policy-dry-run" type="button">Retention dry-run</button><button id="graph-baseline-policy-enforce" type="button">Enforce retention</button><button id="graph-baseline-policy-download" type="button">Download retention report</button></div><div id="graph-baseline-policy-summary" class="grid"></div><div id="graph-baseline-policy-list" class="grid"></div><details><summary>KG replay baseline policy JSON</summary><pre id="graph-baseline-policy-raw">Not loaded.</pre></details></section><section class="card wide"><h2>KG protected baseline CI gate</h2><p class="muted">Replay the current Knowledge Graph review state against a protected baseline, fail on unapproved regression outcomes, and export a machine-readable CI report. Use an explicit override JSON only for accepted drift.</p><div class="toolbar"><input id="graph-ci-baseline" placeholder="protected baseline id; newest protected if empty"><select id="graph-ci-format"><option value="json">json</option><option value="jsonl">jsonl</option><option value="csv">csv</option><option value="sarif">sarif</option><option value="github-annotations">github annotations</option><option value="github-step-summary">GitHub step summary</option><option value="override-template">override template</option></select><input id="graph-ci-limit" placeholder="limit" value="120"><input id="graph-ci-note" placeholder="CI note"><label><input id="graph-ci-fail-evidence" type="checkbox" style="width:auto"> fail changed_evidence</label><button id="graph-ci-run" type="button">Run CI gate</button><button id="graph-ci-download" type="button">Download CI report</button></div><textarea id="graph-ci-override" rows="5" placeholder='Optional override JSON: {"version":1,"baseline_id":"...","accepted_drifts":[{"task_id":"...","outcome":"drifted","reason":"accepted by review"}]}'></textarea><div id="graph-ci-summary" class="grid"></div><div id="graph-ci-blockers" class="grid"></div><details><summary>KG protected baseline CI gate JSON</summary><pre id="graph-ci-raw">Not loaded.</pre></details></section><section class="card wide"><h2>KG accepted-drift override review workflow</h2><p class="muted">Validate accepted-drift override JSON before CI uses it. The review rejects TODO reasons, stale task_id/outcome/row_hash entries, overbroad entries, expired entries, and baseline mismatches.</p><div class="toolbar"><input id="graph-override-baseline" placeholder="protected baseline id; defaults to CI baseline"><select id="graph-override-format"><option value="json">json</option><option value="jsonl">jsonl</option><option value="csv">csv</option><option value="reviewed-override">reviewed override</option></select><input id="graph-override-limit" placeholder="limit" value="120"><input id="graph-override-note" placeholder="review note"><label><input id="graph-override-fail-evidence" type="checkbox" style="width:auto"> fail changed_evidence</label><button id="graph-override-review" type="button">Review override</button><button id="graph-override-download" type="button">Download reviewed artifact</button></div><textarea id="graph-override-json" rows="6" placeholder='Paste override template JSON and replace TODO reasons before reviewing.'></textarea><div id="graph-override-summary" class="grid"></div><div id="graph-override-entries" class="grid"></div><details><summary>KG accepted-drift override review JSON</summary><pre id="graph-override-raw">Not loaded.</pre></details></section><section class="split"><section class="card wide"><h2>Nodes</h2><div id="graph-nodes" class="grid"></div></section><section class="card wide"><h2>Edges</h2><div id="graph-edges" class="grid"></div></section></section><details><summary>Raw graph payload</summary><pre id="graph-raw">Loading...</pre></details></main><script>
let GRAPH_DATA={nodes:[],edges:[],saved_views:[]},LAST={nodes:[],edges:[]},LAST_PROJECTION=null,LAST_SELECTED=null;function esc(v){return String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))}function val(id){return document.getElementById(id).value.trim()}function card(t,b){return '<article class="tile"><strong>'+esc(t)+'</strong><span>'+b+'</span></article>'}function pairs(o){return Object.keys(o||{}).sort().map(k=>esc(k)+': '+esc(o[k])).join('<br>')||'None'}function renderOverview(j){document.getElementById('graph-raw').textContent=JSON.stringify(j,null,2);const s=j.summary||{};document.getElementById('graph-overview').innerHTML=card('Engine',esc(j.engine||'embedded_json'))+card('Nodes / edges',esc(s.nodes||0)+' / '+esc(s.edges||0))+card('Weighted edges',esc(s.weighted_edges||0))+card('Correction overlay',esc(s.corrections||0))+card('Node kinds',pairs(s.by_kind))+card('Predicates',pairs(s.by_predicate))+card('Graph file',esc(j.file||''));GRAPH_DATA=j.graph||{nodes:[],edges:[],saved_views:[],corrections:[]};LAST={nodes:(GRAPH_DATA.nodes||[]).slice(0,80),edges:(GRAPH_DATA.edges||[]).slice(0,160)};renderSavedViews((GRAPH_DATA.saved_views||[]));renderPredicateMatrix();renderGraphCorrections({corrections:GRAPH_DATA.corrections||[],graph_correction_report:s.correction_report||{}});renderResult(LAST,'Full graph preview')}function nodeById(id){return (GRAPH_DATA.nodes||[]).find(n=>n.id===id)||(LAST.nodes||[]).find(n=>n.id===id)||{id:id,label:id,kind:'node'}}function filterWeight(edges){const mw=Number(val('graph-min-weight')||0);return edges.filter(e=>!Number.isFinite(mw)||Number(e.weight||0)>=mw)}function drawOverlayPanel(overlay){const panel=document.getElementById('graph-overlay-panel');const raw=document.getElementById('graph-overlay-raw');const svg=document.getElementById('graph-overlay-svg');if(!panel||!svg)return;panel.style.display='block';if(raw)raw.textContent=JSON.stringify(overlay,null,2);const nodes=((overlay||{}).drilldown||{}).nodes||[];const edges=((overlay||{}).drilldown||{}).edges||[];const positions=(((overlay||{}).layout||{}).positions)||{};const w=760,h=420;svg.setAttribute('viewBox','0 0 '+w+' '+h);function pos(n,i){const p=positions[n.id];if(p)return{x:Number(p.x||0),y:Number(p.y||0)};const a=2*Math.PI*i/Math.max(1,nodes.length);return{x:w/2+Math.cos(a)*Math.min(300,120+nodes.length*3),y:h/2+Math.sin(a)*Math.min(160,90+nodes.length*2)}}const by={};nodes.forEach((n,i)=>by[n.id]=pos(n,i));function safe(v){return esc(String(v==null?'':v))}let html='';edges.slice(0,260).forEach(e=>{const a=by[e.from],b=by[e.to];if(!a||!b)return;html+='<line x1="'+a.x+'" y1="'+a.y+'" x2="'+b.x+'" y2="'+b.y+'" class="edgepath"><title>'+safe(e.predicate||'edge')+'</title></line>'});nodes.slice(0,160).forEach((n,i)=>{const p=by[n.id];html+='<g><circle cx="'+p.x+'" cy="'+p.y+'" r="12" class="nodecircle"><title>'+safe(n.id)+'</title></circle><text x="'+(p.x+15)+'" y="'+(p.y+4)+'" font-size="11" fill="#e5e7eb">'+safe(n.label||n.id)+'</text></g>'});svg.innerHTML=html}function closeOverlayPanel(){const panel=document.getElementById('graph-overlay-panel');if(panel)panel.style.display='none'}function renderResult(r,explain){LAST={nodes:r.nodes||[],edges:filterWeight(r.edges||[])};document.getElementById('graph-explanation').textContent=explain||r.explanation||'';document.getElementById('graph-nodes').innerHTML=(LAST.nodes||[]).map(n=>card(n.kind||'node',esc(n.label||n.id)+'<br><small>'+esc(n.id)+'</small><br><button data-neighbor="'+esc(n.id)+'">Neighbors</button> <button data-backlink-object="'+esc(n.id)+'" type="button">Source facts</button>')).join('')||'<p class="muted">No nodes.</p>';document.getElementById('graph-edges').innerHTML=(LAST.edges||[]).map(e=>card(e.predicate||'edge',esc((nodeById(e.from).label||e.from))+' -> '+esc((nodeById(e.to).label||e.to))+'<br>weight: '+Number(e.weight||0).toFixed(2)+' confidence: '+Number(e.confidence||0).toFixed(2)+'<br><small>'+esc(e.context||'')+'</small><br><button data-backlink-object="'+esc(e.id)+'" type="button">Source facts</button>')).join('')||'<p class="muted">No edges.</p>';document.querySelectorAll('button[data-neighbor]').forEach(b=>b.onclick=()=>search({node_id:b.dataset.neighbor,limit:120}));document.querySelectorAll('[data-backlink-object]').forEach(b=>b.onclick=()=>{document.getElementById('graph-backlink-object').value=b.dataset.backlinkObject;loadSourceBacklinks()});draw()}let VIEW={zoom:1,x:0,y:0,drag:false,last:null,collapsed:{},positions:{},edgeVisibility:{},locked:{}};function draw(){const svg=document.getElementById('graph-svg');const w=svg.clientWidth||900,h=svg.clientHeight||520;svg.setAttribute('viewBox',VIEW.x+' '+VIEW.y+' '+(w/VIEW.zoom)+' '+(h/VIEW.zoom));svg.innerHTML='';let nodes=(LAST.nodes||[]).slice(0,120);let edges=(LAST.edges||[]).filter(e=>nodes.some(n=>n.id===e.from)&&nodes.some(n=>n.id===e.to));if(document.getElementById('graph-hide-weak')&&document.getElementById('graph-hide-weak').checked)edges=edges.filter(e=>Number(e.weight||0)>=0.5);const hiddenPreds=csv(val('graph-hidden-predicates')).reduce((m,x)=>{m[x]=true;return m},{});Object.keys(VIEW.edgeVisibility||{}).forEach(k=>{if(VIEW.edgeVisibility[k]===false)hiddenPreds[k]=true});edges=edges.filter(e=>!hiddenPreds[e.predicate||'']);const collapsed=VIEW.collapsed||{};nodes=nodes.filter(n=>!collapsed[n.kind||'node']);edges=edges.filter(e=>nodes.some(n=>n.id===e.from)&&nodes.some(n=>n.id===e.to)).slice(0,260);const pos={};const cx=w/2,cy=h/2;const cluster=document.getElementById('graph-cluster-kind')&&document.getElementById('graph-cluster-kind').checked;const kinds=[...new Set(nodes.map(n=>n.kind||'node'))].sort();nodes.forEach((n,i)=>{if(VIEW.positions&&VIEW.positions[n.id]){pos[n.id]=VIEW.positions[n.id];return}const group=Math.max(0,kinds.indexOf(n.kind||'node'));const total=cluster?Math.max(1,nodes.filter(x=>(x.kind||'node')===(n.kind||'node')).length):nodes.length;const offset=cluster?nodes.filter((x,idx)=>idx<=i&&(x.kind||'node')===(n.kind||'node')).length-1:i;const a=2*Math.PI*offset/Math.max(1,total);const ring=cluster?120+group*75:Math.max(130,Math.min(w,h)/2-70);const gx=cluster?cx+Math.cos(2*Math.PI*group/Math.max(1,kinds.length))*120:cx;const gy=cluster?cy+Math.sin(2*Math.PI*group/Math.max(1,kinds.length))*80:cy;pos[n.id]={x:gx+ring*Math.cos(a),y:gy+ring*Math.sin(a)}});VIEW.positions=pos;function el(name,attrs,text){const e=document.createElementNS('http://www.w3.org/2000/svg',name);Object.keys(attrs||{}).forEach(k=>e.setAttribute(k,attrs[k]));if(text)e.textContent=text;svg.appendChild(e);return e}edges.forEach((e,i)=>{const a=pos[e.from],b=pos[e.to];if(!a||!b)return;const bundled=Number(e.evidence_count||0)>1||String(e.context||'').includes('bundled');const dx=b.x-a.x,dy=b.y-a.y;const mx=(a.x+b.x)/2,my=(a.y+b.y)/2;const norm=Math.max(1,Math.sqrt(dx*dx+dy*dy));const bend=bundled?Math.min(80,18+4*Number(e.evidence_count||1)):0;const cxp=mx-dy/norm*bend,cyp=my+dx/norm*bend;const d=bundled?'M '+a.x+' '+a.y+' Q '+cxp+' '+cyp+' '+b.x+' '+b.y:'M '+a.x+' '+a.y+' L '+b.x+' '+b.y;const path=el('path',{class:'edgepath',d:d,fill:'none','stroke-width':String(1+2*Number(e.weight||0))});path.onclick=ev=>{ev.stopPropagation();LAST_SELECTED={edge_id:e.id,source_edge_ids:e.source_ids||[]};};if(document.getElementById('graph-edge-labels')&&document.getElementById('graph-edge-labels').checked)el('text',{x:cxp,y:cyp,fill:'#93c5fd','font-size':'10'},String(e.predicate||'edge').slice(0,32)+(bundled?' x'+String(e.evidence_count||1):''))});nodes.forEach(n=>{const p=pos[n.id];const g=el('g',{class:'nodecircle',tabindex:'0'});const c=document.createElementNS('http://www.w3.org/2000/svg','circle');c.setAttribute('cx',p.x);c.setAttribute('cy',p.y);c.setAttribute('r','13');c.setAttribute('fill',VIEW.locked&&VIEW.locked[n.id]?'#b45309':'#2563eb');c.setAttribute('stroke','#bfdbfe');g.appendChild(c);const t=document.createElementNS('http://www.w3.org/2000/svg','text');t.setAttribute('x',p.x+16);t.setAttribute('y',p.y+4);t.setAttribute('fill','#e5e7eb');t.setAttribute('font-size','12');t.textContent=(n.kind?('['+n.kind+'] '):'')+(n.label||n.id).slice(0,34);g.appendChild(t);g.onmousedown=e=>{e.stopPropagation();VIEW.nodeDrag={id:n.id,x:e.clientX,y:e.clientY}};g.onclick=e=>{if(VIEW.suppressClick){VIEW.suppressClick=false;return}if(e.altKey||e.shiftKey){VIEW.locked=VIEW.locked||{};VIEW.locked[n.id]=!VIEW.locked[n.id];draw();return}LAST_SELECTED={node_id:n.id,source_node_ids:n.source_ids||[]};if(n.kind==='cluster')drillDownSelection();else search({node_id:n.id,limit:120})};svg.appendChild(g)})}function objectLabel(o){if(!o)return '<span class="muted">none</span>';return '<code>'+esc(o.id||'')+'</code><br>'+esc(o.kind||o.predicate||'')+' - '+esc(o.label||((o.from||'')+' -> '+(o.to||'')))+'<br><small>'+esc((o.source_ids||[]).join(', '))+'</small>'}function renderEffectiveView(j){const review=j.effective_view_review||j||{};const raw=document.getElementById('graph-effective-raw');const summary=document.getElementById('graph-effective-summary');const steps=document.getElementById('graph-effective-steps');if(raw)raw.textContent=JSON.stringify(j,null,2);if(!summary||!steps)return;summary.innerHTML=card('Projection -> effective',esc(review.auto_projection_nodes||0)+' / '+esc(review.auto_projection_edges||0)+' -> '+esc(review.effective_nodes||0)+' / '+esc(review.effective_edges||0))+card('Corrections',esc(review.correction_count||0))+card('Change kinds',pairs(review.by_change||{}))+card('Findings',(review.findings||[]).map(esc).join('<br>')||'No effective-view findings.');steps.innerHTML=(review.steps||[]).slice(0,Number(val('graph-effective-limit')||120)).map(s=>'<article class="tile"><strong>'+esc(s.change_kind||'change')+'</strong><span><b>Correction</b><br><code>'+esc(s.correction_id||'')+'</code><br>'+esc(s.operation||'')+' '+esc(s.target||'')+' '+esc(s.target_id||'')+'<br><b>Auto projection</b><br>'+objectLabel(s.previous_node||s.previous_edge)+'<br><b>User correction</b><br>'+objectLabel(s.correction_node||s.correction_edge)+'<br><b>Effective graph</b><br>'+objectLabel(s.effective_node||s.effective_edge)+'<br><small>'+esc(s.explanation||'')+'</small></span><button data-correction-use="'+esc(s.correction_id||'')+'" type="button">Use id</button></article>').join('')||'<p class="muted">No correction diff rows.</p>';document.querySelectorAll('[data-correction-use]').forEach(b=>b.onclick=()=>{document.getElementById('graph-correction-id').value=b.dataset.correctionUse;document.getElementById('graph-correction-target-id').value=b.dataset.correctionUse})}async function loadEffectiveView(){try{const limit=encodeURIComponent(val('graph-effective-limit')||'120');const r=await fetch('/manax/api/knowledge/effective-view?limit='+limit);const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderEffectiveView(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceBacklinks(j){const report=j.source_fact_backlinks||j||{};const raw=document.getElementById('graph-backlink-raw');const summary=document.getElementById('graph-backlink-summary');const listBox=document.getElementById('graph-backlink-list');if(raw)raw.textContent=JSON.stringify(j,null,2);if(!summary||!listBox)return;summary.innerHTML=card('Objects',esc(report.returned_graph_objects||0)+' / '+esc(report.total_graph_objects||0))+card('Backlinks',esc(report.total_backlinks||0))+card('Missing sources',esc(report.missing_source_records||0))+card('Manual graph objects',esc(report.manual_graph_objects||0))+card('Findings',(report.findings||[]).map(esc).join('<br>')||'No findings.');listBox.innerHTML=(report.items||[]).map(item=>{const records=(item.records||[]).map(rec=>{const facts=(rec.editable_facts||[]).map(f=>esc(f.fact_path)+' - '+esc(f.fact_kind)+'<br><small>'+esc(f.display_text||'')+'</small><br><small>edit: '+esc(f.edit_endpoint||'')+(f.claim_key?' - claim: '+esc(f.claim_key):'')+'</small><br><button data-source-edit-object="'+esc(item.object_id||'')+'" data-source-edit-record="'+esc(rec.record_id||'')+'" data-source-edit-path="'+esc(f.fact_path||'')+'" data-source-edit-value="'+esc(f.value||'')+'" type="button">Open editable fact</button>').join('<hr>')||'No exact fact match';return '<article class="tile"><strong>'+esc(rec.display_name||rec.record_id)+'</strong><span>'+esc(rec.entity_kind||'')+' - '+esc(rec.verification_status||'')+'<br>ID: '+esc(rec.record_id||'')+'<br>Facts:<br>'+facts+'<br>Evidence: '+esc((rec.evidence||[]).length)+' - Review events: '+esc((rec.review_history||[]).length)+'</span></article>'}).join('');return '<article class="tile wide"><strong>'+esc(item.object_type)+' - '+esc(item.object_label||item.object_id)+'</strong><span>ID: '+esc(item.object_id||'')+'<br>Predicate: '+esc(item.predicate||'-')+'<br>Sources: '+esc((item.source_ids||[]).join(', ')||'-')+'<br>Corrections: '+esc((item.correction_ids||[]).join(', ')||'-')+'<br>Missing: '+esc((item.missing_source_ids||[]).join(', ')||'-')+'<br>'+esc(item.explanation||'')+'</span><section class="grid">'+records+'</section></article>'}).join('')||'<p class="muted">No source-fact backlinks.</p>';document.querySelectorAll('[data-source-edit-object]').forEach(b=>b.onclick=()=>openSourceFactEditHandoff(b.dataset.sourceEditObject,b.dataset.sourceEditRecord,b.dataset.sourceEditPath,b.dataset.sourceEditValue))}async function loadSourceBacklinks(){try{const limit=encodeURIComponent(val('graph-backlink-limit')||'80');const objectId=encodeURIComponent(val('graph-backlink-object')||'');const r=await fetch('/manax/api/knowledge/source-backlinks?limit='+limit+'&object_id='+objectId);const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceBacklinks(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function openSourceFactEditHandoff(objectId,recordId,factPath,value){document.getElementById('graph-edit-object').value=objectId||'';document.getElementById('graph-edit-record').value=recordId||'';document.getElementById('graph-edit-path').value=factPath||'';document.getElementById('graph-edit-value').value=value||'';document.getElementById('graph-edit-expected').value=value||'';document.getElementById('graph-edit-action').value='edit';loadSourceFactEditHandoff()}async function loadSourceFactEditHandoff(){try{const q='object_id='+encodeURIComponent(val('graph-edit-object'))+'&record_id='+encodeURIComponent(val('graph-edit-record'))+'&fact_path='+encodeURIComponent(val('graph-edit-path'))+'&limit=80';const r=await fetch('/manax/api/knowledge/source-edit-handoff?'+q);const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactEditHandoff(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactEditHandoff(j){const h=(j.source_fact_edit_handoff)||j||{};const raw=document.getElementById('graph-edit-raw');const summary=document.getElementById('graph-edit-summary');const impact=document.getElementById('graph-edit-impact');if(raw)raw.textContent=JSON.stringify(j,null,2);if(h.prefill){document.getElementById('graph-edit-object').value=h.prefill.object_id||document.getElementById('graph-edit-object').value;document.getElementById('graph-edit-record').value=h.prefill.record_id||document.getElementById('graph-edit-record').value;document.getElementById('graph-edit-path').value=h.prefill.fact_path||document.getElementById('graph-edit-path').value;document.getElementById('graph-edit-value').value=h.prefill.new_value||document.getElementById('graph-edit-value').value;document.getElementById('graph-edit-expected').value=h.prefill.expected_previous_value||document.getElementById('graph-edit-expected').value}const er=h.edit_result||{};if(summary)summary.innerHTML=card('Allowed / changed',esc(er.allowed||false)+' / '+esc(er.changed||false))+card('Record / path',esc(er.record_id||val('graph-edit-record'))+'<br>'+esc(er.fact_path||val('graph-edit-path')))+card('Before',esc(((er.before_fact||{}).display_text)||((h.prefill||{}).expected_previous_value)||''))+card('After',esc(((er.after_fact||{}).display_text)||((h.prefill||{}).new_value)||''))+card('Findings',((er.findings||[]).map(f=>esc(f.severity)+': '+esc(f.code)+'<br>'+esc(f.message)).join('<hr>')||'No edit findings.'));const gi=h.graph_impact||{};if(impact)impact.innerHTML=card('Graph impact',esc((gi.added_nodes||[]).length)+' added nodes<br>'+esc((gi.removed_nodes||[]).length)+' removed nodes<br>'+esc((gi.updated_nodes||[]).length)+' updated nodes<br>'+esc((gi.added_edges||[]).length)+' added edges<br>'+esc((gi.removed_edges||[]).length)+' removed edges<br>'+esc((gi.updated_edges||[]).length)+' updated edges')+card('Impact findings',(gi.findings||[]).map(esc).join('<br>')||'No graph impact yet.')}async function submitSourceFactEdit(dryRun){try{const body={limit:80,edit:{record_id:val('graph-edit-record'),fact_path:val('graph-edit-path'),action:val('graph-edit-action')||'edit',new_value:val('graph-edit-value'),object_id:val('graph-edit-object'),expected_previous_value:val('graph-edit-expected'),note:val('graph-edit-note'),confirmed:document.getElementById('graph-edit-confirmed').checked,confirmation_phrase:val('graph-edit-phrase'),dry_run:!!dryRun}};const r=await fetch('/manax/api/knowledge/source-edit-handoff',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactEditHandoff(j);if(!dryRun)await load()}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function loadSourceFactImpactQueue(){try{const r=await fetch('/manax/api/knowledge/source-edit-impact-queue?limit=120');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactImpactQueue(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactImpactQueue(j){const q=((j.source_fact_edit_impact_queue||{}).queue)||j.queue||{};const raw=document.getElementById('graph-impact-raw');const summary=document.getElementById('graph-impact-summary');const list=document.getElementById('graph-impact-list');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Tasks / pending',esc(q.total_tasks||0)+' / '+esc(q.pending_review||0))+card('Rollback available',esc(q.rollback_available||0))+card('By status',pairs(q.by_status||{}))+card('Findings',(q.findings||[]).map(esc).join('<br>')||'No queue findings.');if(list){list.innerHTML=(q.tasks||[]).map(t=>'<article class="tile"><strong>'+esc(t.status)+' - '+esc(t.fact_path)+'</strong><span><small>'+esc(t.id)+'</small><br>'+esc((t.before_fact||{}).display_text||'')+' -> '+esc((t.after_fact||{}).display_text||'')+'<br>Graph changes: '+esc((((t.graph_impact||{}).added_nodes)||[]).length)+' added nodes, '+esc((((t.graph_impact||{}).removed_nodes)||[]).length)+' removed nodes, '+esc((((t.graph_impact||{}).updated_nodes)||[]).length)+' updated nodes<br>Rollback: '+esc(((t.rollback||{}).available)?'available':'not available')+'<br><button data-impact-task="'+esc(t.id)+'" type="button">Use task</button></span></article>').join('')||'<p class="muted">No source-fact edit impact tasks.</p>';document.querySelectorAll('[data-impact-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-impact-task').value=b.dataset.impactTask})}}async function updateSourceFactImpactStatus(){try{const body={task_id:val('graph-impact-task'),status_update:{task_id:val('graph-impact-task'),status:val('graph-impact-status'),note:val('graph-impact-note'),confirmed:document.getElementById('graph-impact-confirmed').checked,confirmation_phrase:val('graph-impact-phrase')},confirmed:document.getElementById('graph-impact-confirmed').checked,confirmation_phrase:val('graph-impact-phrase'),limit:120};const r=await fetch('/manax/api/knowledge/source-edit-impact-queue',{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactImpactQueue(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function rollbackSourceFactImpact(){try{const body={action:'rollback',task_id:val('graph-impact-task'),note:val('graph-impact-note'),confirmed:document.getElementById('graph-impact-confirmed').checked,confirmation_phrase:val('graph-impact-phrase'),limit:120};const r=await fetch('/manax/api/knowledge/source-edit-impact-queue',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactImpactQueue(j);await load();await loadSourceFactReviewDashboard()}catch(e){document.getElementById('graph-error').textContent=String(e)}}function reviewDashboardQuery(){const p=new URLSearchParams();[['status','graph-review-status'],['severity','graph-review-severity'],['record_id','graph-review-record'],['fact_path','graph-review-path'],['limit','graph-review-limit']].forEach(x=>{const v=val(x[1]);if(v)p.set(x[0],v)});return p.toString()}function reviewDashboardBody(){return {action:'batch_accept_low_risk',status:val('graph-review-status'),severity:val('graph-review-severity'),record_id:val('graph-review-record'),fact_path:val('graph-review-path'),limit:Number(val('graph-review-limit')||120),task_ids:csv(val('graph-review-task-ids')),note:val('graph-review-note'),confirmed:document.getElementById('graph-review-confirmed').checked,confirmation_phrase:val('graph-review-phrase')}}async function loadSourceFactReviewDashboard(){try{const qs=reviewDashboardQuery();const r=await fetch('/manax/api/knowledge/source-edit-review-dashboard'+(qs?'?'+qs:''));const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewDashboard(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewDashboard(j){const d=((j.source_fact_edit_review_dashboard||{}).dashboard)||j.dashboard||{};const raw=document.getElementById('graph-review-raw');const summary=document.getElementById('graph-review-summary');const groups=document.getElementById('graph-review-groups');const tasks=document.getElementById('graph-review-tasks');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Tasks / pending',esc(d.total_tasks||0)+' / '+esc(d.pending_review||0))+card('Batch low-risk',esc(d.batch_accept_eligible||0)+' eligible<br>'+esc(d.low_risk_pending||0)+' low-risk pending')+card('Manual review',esc(d.manual_review_required||0)+' required<br>high: '+esc(d.high_impact_pending||0)+' destructive: '+esc(d.destructive_pending||0))+card('By severity',pairs(d.by_severity||{}))+card('Findings',(d.findings||[]).map(esc).join('<br>')||'No dashboard findings.');if(groups)groups.innerHTML=(d.groups||[]).map(g=>'<article class="tile"><strong>'+esc(g.severity)+' - '+esc(g.fact_path||'fact')+'</strong><span>Record: '+esc(g.record_id||'')+'<br>Status: '+esc(g.status||'')+'<br>Tasks: '+esc(g.count||0)+' pending: '+esc(g.pending_review||0)+'<br>Batch eligible: '+esc(g.batch_accept_eligible||0)+' manual: '+esc(g.manual_review_required||0)+'<br>Graph changes: '+esc(g.change_count||0)+'<br><small>'+esc((g.task_ids||[]).join(', '))+'</small><br><button data-review-group-tasks="'+esc((g.task_ids||[]).join(','))+'" type="button">Use group task ids</button></span></article>').join('')||'<p class="muted">No grouped review tasks.</p>';if(tasks){tasks.innerHTML=(d.tasks||[]).map(t=>'<article class="tile"><strong>'+esc(t.severity)+' - '+esc(t.status)+' - '+esc(t.fact_path)+'</strong><span><small>'+esc(t.task_id)+'</small><br>'+esc(t.before_value||'')+' -> '+esc(t.after_value||'')+'<br>Record: '+esc(t.record_id||'')+' Object: '+esc(t.object_id||'')+'<br>Changes: '+esc(t.change_count||0)+' (nodes +'+esc(t.added_nodes||0)+' / -'+esc(t.removed_nodes||0)+', edges +'+esc(t.added_edges||0)+' / -'+esc(t.removed_edges||0)+')<br>Rollback: '+esc(t.rollback_available?'available':'not available')+' - Batch: '+esc(t.batch_accept_eligible?'eligible':'manual')+'<br>'+((t.review_reasons||[]).map(esc).join('<br>'))+'<br><button data-review-task="'+esc(t.task_id)+'" type="button">Use task id</button> <button data-impact-task="'+esc(t.task_id)+'" type="button">Open in queue</button> <button data-drill-task="'+esc(t.task_id)+'" data-drill-object="'+esc(t.object_id||'')+'" data-drill-record="'+esc(t.record_id||'')+'" data-drill-path="'+esc(t.fact_path||'')+'" type="button">Evidence drilldown</button></span></article>').join('')||'<p class="muted">No dashboard task rows.</p>'}document.querySelectorAll('[data-review-group-tasks]').forEach(b=>b.onclick=()=>{document.getElementById('graph-review-task-ids').value=b.dataset.reviewGroupTasks});document.querySelectorAll('[data-review-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-review-task-ids').value=b.dataset.reviewTask});document.querySelectorAll('[data-impact-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-impact-task').value=b.dataset.impactTask});document.querySelectorAll('[data-drill-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-drill-task').value=b.dataset.drillTask||'';document.getElementById('graph-drill-object').value=b.dataset.drillObject||'';document.getElementById('graph-drill-record').value=b.dataset.drillRecord||'';document.getElementById('graph-drill-path').value=b.dataset.drillPath||'';loadSourceFactReviewDrilldown()})}function drilldownQuery(){const p=new URLSearchParams();[['task_id','graph-drill-task'],['object_id','graph-drill-object'],['record_id','graph-drill-record'],['fact_path','graph-drill-path'],['limit','graph-drill-limit']].forEach(x=>{const v=val(x[1]);if(v)p.set(x[0],v)});return p.toString()}function drilldownBody(action){return {action:action,task_id:val('graph-drill-task'),object_id:val('graph-drill-object'),record_id:val('graph-drill-record'),fact_path:val('graph-drill-path'),limit:Number(val('graph-drill-limit')||80),note:val('graph-drill-note'),confirmed:document.getElementById('graph-drill-confirmed').checked,confirmation_phrase:val('graph-drill-phrase')}}async function loadSourceFactReviewDrilldown(){try{const qs=drilldownQuery();const r=await fetch('/manax/api/knowledge/source-edit-review-drilldown'+(qs?'?'+qs:''));const j=await r.json();if(!r.ok&&r.status!==404)throw new Error(JSON.stringify(j));renderSourceFactReviewDrilldown(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderFactValue(f){if(!f)return '<span class="muted">none</span>';return '<b>'+esc(f.fact_path||'')+'</b> - '+esc(f.fact_kind||'')+'<br>'+esc(f.display_text||f.value||'')+'<br><small>present: '+esc(f.present?'yes':'no')+(f.claim_key?' - claim: '+esc(f.claim_key):'')+'</small>'}function renderGraphImpactMini(g){if(!g)return 'No graph impact.';return 'nodes +'+esc((g.added_nodes||[]).length)+' / -'+esc((g.removed_nodes||[]).length)+' / updated '+esc((g.updated_nodes||[]).length)+'<br>edges +'+esc((g.added_edges||[]).length)+' / -'+esc((g.removed_edges||[]).length)+' / updated '+esc((g.updated_edges||[]).length)+'<br>'+(g.findings||[]).map(esc).join('<br>')}function renderSourceFactReviewDrilldown(j){const d=((j.source_fact_review_drilldown||{}).drilldown)||j.drilldown||{};const raw=document.getElementById('graph-drill-raw');const summary=document.getElementById('graph-drill-summary');const source=document.getElementById('graph-drill-source');const impact=document.getElementById('graph-drill-impact');if(raw)raw.textContent=JSON.stringify(j,null,2);const row=d.dashboard_row||{};const decision=d.decision_panel||{};if(summary)summary.innerHTML=card('Task',esc(d.task_found?'found':'not found')+'<br><small>'+esc((d.task||{}).id||val('graph-drill-task'))+'</small>')+card('Severity / status',esc(row.severity||'')+' / '+esc(row.status||''))+card('Decision',esc(decision.recommended_action||'inspect_evidence')+'<br>accept: '+esc(decision.can_accept?'yes':'no')+' follow-up: '+esc(decision.can_mark_needs_followup?'yes':'no')+' rollback: '+esc(decision.can_rollback?'yes':'no'))+card('Findings',(d.findings||[]).map(esc).join('<br>')||'No drilldown findings.');const rec=d.source_record||{};if(source)source.innerHTML=rec.record_id?card('Exact source fact',renderFactValue(rec.current_fact))+card('Before -> after',renderFactValue(rec.before_fact)+'<hr>'+renderFactValue(rec.after_fact))+card('Source record',esc(rec.display_name||'')+'<br>'+esc(rec.entity_kind||'')+' - '+esc(rec.verification_status||'')+' - confidence '+esc(rec.confidence||0))+card('Evidence snippets',(rec.evidence||[]).map(e=>esc(e.source||'evidence')+': '+esc(e.text_preview||'')+'<br><small>'+esc(e.path||'')+'</small>').join('<hr>')||'No retained evidence snippets.')+card('Verification history',(rec.verification_history||[]).map(e=>esc(e.status||'')+' - '+esc(e.actor||'')+'<br><small>'+esc(e.note||'')+'</small>').join('<hr>')||'No verification history.'):card('Source record','No source record resolved.');if(impact)impact.innerHTML=card('Graph before/after',renderGraphImpactMini(d.graph_impact))+card('Backlinks',esc(((d.source_backlinks||{}).returned_graph_objects)||0)+' graph object(s)<br>'+(((d.source_backlinks||{}).items||[]).map(x=>esc(x.object_label||x.object_id)+'<br>'+esc(x.explanation||'')).join('<hr>')||'No backlink rows.'))+card('Decision reasons',(decision.reasons||[]).map(esc).join('<br>')||'No decision reasons.')}async function postSourceFactReviewDrilldown(action){try{const r=await fetch('/manax/api/knowledge/source-edit-review-drilldown',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(drilldownBody(action))});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewDrilldown(j);await loadSourceFactImpactQueue();await loadSourceFactReviewDashboard()}catch(e){document.getElementById('graph-error').textContent=String(e)}}function reviewAuditBody(){return{status:val('graph-audit-status'),severity:val('graph-audit-severity'),record_id:val('graph-audit-record'),fact_path:val('graph-audit-path'),task_ids:csv(val('graph-audit-task-ids')),format:val('graph-audit-format')||'json',limit:Number(val('graph-audit-limit')||120),actor:'manax_webui_kg_review_audit_export',note:val('graph-audit-note')}}async function loadSourceFactReviewAuditExport(){try{const r=await fetch('/manax/api/knowledge/source-edit-review-audit-export',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(reviewAuditBody())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewAuditExport(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewAuditExport(j){const report=(j.source_fact_review_audit_export||{});const bundle=report.bundle||{};const manifest=bundle.manifest||{};const rows=bundle.rows||[];const summary=document.getElementById('graph-audit-summary');const list=document.getElementById('graph-audit-rows');const raw=document.getElementById('graph-audit-raw');if(raw)raw.textContent=JSON.stringify(j,null,2)+(report.encoded_preview?'\n\n--- encoded preview ---\n'+report.encoded_preview:'');if(summary)summary.innerHTML=card('Rows / format',esc(manifest.exported_rows||0)+' / '+esc(manifest.format||''))+card('Bundle digest','<code>'+esc(manifest.bundle_digest||'')+'</code><br>Tip: <code>'+esc(manifest.chain_tip_hash||'')+'</code>')+card('Status',pairs(manifest.by_status||{}))+card('Severity',pairs(manifest.by_severity||{}))+card('Findings',(bundle.findings||[]).map(esc).join('<br>')||'No audit findings.');if(list)list.innerHTML=rows.slice(0,80).map(r=>'<article class="tile"><strong>'+esc(r.severity||'review')+' - '+esc(r.status||'')+'</strong><span><code>'+esc(r.task_id||'')+'</code><br>'+esc(r.record_id||'')+' - '+esc(r.fact_path||'')+'<br>'+esc(r.before_value||'')+' -> '+esc(r.after_value||'')+'<br>impact: '+esc(((r.graph_impact_summary||{}).change_count)||0)+' change(s)<br>evidence: '+esc(r.evidence_count||0)+' - history: '+esc(r.verification_history_count||0)+'<br><small>'+esc(r.row_hash||'')+'</small></span><button data-audit-drill="'+esc(r.task_id||'')+'" type="button">Open drilldown</button></article>').join('')||'<p class="muted">No audit rows.</p>';document.querySelectorAll('[data-audit-drill]').forEach(b=>b.onclick=()=>{document.getElementById('graph-drill-task').value=b.dataset.auditDrill;loadSourceFactReviewDrilldown()})}function downloadSourceFactReviewAuditExport(){const body=reviewAuditBody();const q=new URLSearchParams();Object.keys(body).forEach(k=>{const v=body[k];if(Array.isArray(v)){if(v.length)q.set(k,v.join(','))}else if(v!==''&&v!==0&&v!=null)q.set(k,String(v))});q.set('download','1');location.href='/manax/api/knowledge/source-edit-review-audit-export?'+q.toString()}function reviewReplayBody(usePasted){const body={status:val('graph-replay-status'),severity:val('graph-replay-severity'),record_id:val('graph-replay-record'),fact_path:val('graph-replay-path'),task_ids:csv(val('graph-replay-task-ids')),encoded_format:val('graph-replay-format')||'json',limit:Number(val('graph-replay-limit')||120),actor:'manax_webui_kg_review_audit_replay',note:val('graph-replay-note')};const encoded=val('graph-replay-encoded');if(usePasted&&encoded)body.encoded_export=encoded;return body}async function loadSourceFactReviewAuditReplay(usePasted){try{const r=await fetch('/manax/api/knowledge/source-edit-review-audit-replay',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(reviewReplayBody(usePasted))});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewAuditReplay(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewAuditReplay(j){const wrapper=j.source_fact_review_audit_replay||{};const report=wrapper.replay||{};const integrity=report.bundle_integrity||{};const items=report.items||[];const summary=document.getElementById('graph-replay-summary');const list=document.getElementById('graph-replay-items');const raw=document.getElementById('graph-replay-raw');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Checked / total',esc(report.checked_fixtures||0)+' / '+esc(report.total_fixtures||0))+card('Outcomes',pairs(report.by_outcome||{}))+card('Integrity','rows: '+esc(integrity.row_count||0)+' - fixtures: '+esc(integrity.fixture_count||0)+'<br>row chain: '+esc(integrity.row_chain_valid)+'<br>bundle digest: '+esc(integrity.bundle_digest_valid))+card('Findings',(report.findings||[]).map(esc).join('<br>')||'No replay findings.');if(list)list.innerHTML=items.slice(0,100).map(it=>{const f=it.fixture||{};const diffs=(it.differences||[]).map(d=>esc(d.severity)+' / '+esc(d.field)+': '+esc(d.expected)+' -> '+esc(d.current)).join('<br>')||'No differences.';return '<article class="tile"><strong>'+esc(it.outcome||'replay')+' - '+esc(f.status||'')+' - '+esc(f.severity||'')+'</strong><span><code>'+esc(f.task_id||'')+'</code><br>'+esc(f.record_id||'')+' - '+esc(f.fact_path||'')+'<br>'+esc(f.before_value||'')+' -> '+esc(f.after_value||'')+'<br>expected impact: '+esc(((f.impact_summary||{}).change_count)||0)+' - current impact: '+esc(((it.current_impact_summary||{}).change_count)||0)+'<br>evidence: '+esc(it.expected_evidence_digest||'-')+' -> '+esc(it.current_evidence_digest||'-')+'<br>'+diffs+'</span><button data-replay-drill="'+esc(f.task_id||'')+'" type="button">Evidence drilldown</button></article>'}).join('')||'<p class="muted">No replay items.</p>';document.querySelectorAll('[data-replay-drill]').forEach(b=>b.onclick=()=>{document.getElementById('graph-drill-task').value=b.dataset.replayDrill;loadSourceFactReviewDrilldown()})}function baselineBody(action){return {action:action,baseline_id:val('graph-baseline-id'),name:val('graph-baseline-name'),status:val('graph-replay-status'),severity:val('graph-replay-severity'),record_id:val('graph-replay-record'),fact_path:val('graph-replay-path'),task_ids:csv(val('graph-replay-task-ids')),limit:Number(val('graph-baseline-limit')||120),actor:'manax_webui_kg_replay_baseline',note:val('graph-baseline-note'),tags:csv(val('graph-baseline-tags')),save_timeline:document.getElementById('graph-baseline-save-timeline').checked,format:val('graph-baseline-format')||'json',confirmed:document.getElementById('graph-baseline-confirmed').checked,confirmation_phrase:val('graph-baseline-phrase')}}async function loadSourceFactReviewReplayBaselines(){try{const r=await fetch('/manax/api/knowledge/source-edit-review-baselines');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewReplayBaselines(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function postSourceFactReviewReplayBaseline(action){try{const r=await fetch('/manax/api/knowledge/source-edit-review-baselines',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(baselineBody(action))});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewReplayBaselines(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewReplayBaselines(j){const wrapper=j.source_fact_review_replay_baselines||{};const registry=wrapper.registry||{};const rows=(registry.baselines||[]);const cmp=wrapper.comparison||{};const summary=document.getElementById('graph-baseline-summary');const list=document.getElementById('graph-baseline-list');const comp=document.getElementById('graph-baseline-comparison');const raw=document.getElementById('graph-baseline-raw');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Saved baselines',esc(registry.total_baselines||0))+card('Registry findings',(registry.findings||[]).map(esc).join('<br>')||'No baseline findings.')+card('Latest comparison',cmp.outcome?esc(cmp.outcome)+'<br>'+pairs((cmp.current_replay||{}).by_outcome||{}):'No comparison loaded.');if(list)list.innerHTML=rows.map(b=>'<article class="tile"><strong>'+esc(b.name||b.id)+'</strong><span><code>'+esc(b.id||'')+'</code><br>fixtures: '+esc(b.fixture_count||0)+' - initial stable/drifted: '+esc(b.stable||0)+' / '+esc(b.drifted||0)+'<br>last: '+esc(b.last_outcome||'-')+' - timeline: '+esc(b.timeline_count||0)+'<br>digest: '+esc(b.bundle_digest||'-')+'</span><button data-baseline-use="'+esc(b.id||'')+'" type="button">Use baseline</button></article>').join('')||'<p class="muted">No replay baselines.</p>';if(comp)comp.innerHTML=cmp.outcome?card('Outcome',esc(cmp.outcome))+card('Delta',pairs(cmp.delta||{}))+card('Timeline',(cmp.timeline||[]).slice(-8).map(t=>esc(t.timestamp)+' - '+esc(t.outcome)+' - stable '+esc(t.stable)+' drifted '+esc(t.drifted)).join('<br>')||'No saved timeline.')+(cmp.items||[]).slice(0,80).map(it=>'<article class="tile"><strong>'+esc(it.current_outcome||'-')+' vs '+esc(it.baseline_outcome||'-')+'</strong><span><code>'+esc(it.task_id||'')+'</code><br>'+esc(it.record_id||'')+' - '+esc(it.fact_path||'')+'<br>'+esc(it.summary||'')+'</span></article>').join(''):'<p class="muted">No baseline comparison loaded.</p>';document.querySelectorAll('[data-baseline-use]').forEach(b=>b.onclick=()=>{document.getElementById('graph-baseline-id').value=b.dataset.baselineUse})}function downloadSourceFactReviewReplayBaseline(){const body=baselineBody('compare_baseline');const params=new URLSearchParams({baseline_id:body.baseline_id,compare:'1',download:'1',format:body.format,limit:String(body.limit),note:body.note});window.location='/manax/api/knowledge/source-edit-review-baselines?'+params.toString()}function baselinePolicyBody(action){return {action:action,baseline_id:val('graph-baseline-policy-id')||val('graph-baseline-id'),status:val('graph-baseline-policy-status'),protected_baseline_id:val('graph-baseline-policy-protected-id'),allow_regression:document.getElementById('graph-baseline-policy-allow-regression').checked,max_candidate:Number(val('graph-baseline-policy-max-candidate')||12),max_archived:Number(val('graph-baseline-policy-max-archived')||40),max_per_tag:Number(val('graph-baseline-policy-max-tag')||0),dry_run:action!=='enforce_retention',format:val('graph-baseline-policy-format')||'json',actor:'manax_webui_kg_replay_baseline_policy',note:val('graph-baseline-policy-note'),confirmed:document.getElementById('graph-baseline-policy-confirmed').checked,confirmation_phrase:val('graph-baseline-policy-phrase')}}async function loadSourceFactReviewReplayBaselinePolicy(){try{const b=baselinePolicyBody('retention_dry_run');const params=new URLSearchParams({max_candidate:String(b.max_candidate),max_archived:String(b.max_archived),max_per_tag:String(b.max_per_tag),note:b.note});const r=await fetch('/manax/api/knowledge/source-edit-review-baseline-policy?'+params.toString());const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewReplayBaselinePolicy(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function postSourceFactReviewReplayBaselinePolicy(action){try{const r=await fetch('/manax/api/knowledge/source-edit-review-baseline-policy',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(baselinePolicyBody(action))});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewReplayBaselinePolicy(j);await loadSourceFactReviewReplayBaselines()}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewReplayBaselinePolicy(j){const wrapper=j.source_fact_review_replay_baseline_policy||{};const retention=wrapper.retention||{};const registry=wrapper.registry||{};const update=wrapper.policy_update||{};const summary=document.getElementById('graph-baseline-policy-summary');const list=document.getElementById('graph-baseline-policy-list');const raw=document.getElementById('graph-baseline-policy-raw');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Retained / total',esc(retention.retained_baselines||0)+' / '+esc(retention.total_baselines||0))+card('By status',pairs(retention.by_status||{}))+card('Selected for deletion',(retention.deleted_baseline_ids||[]).map(esc).join('<br>')||'None')+card('Policy update',update.new_status?esc(update.previous_status)+' -> '+esc(update.new_status):'No status update loaded.')+card('Findings',(retention.findings||[]).concat(update.findings||[]).map(esc).join('<br>')||'No policy findings.');if(list)list.innerHTML=(retention.baselines||registry.baselines||[]).map(b=>'<article class="tile"><strong>'+esc(b.name||b.id)+'</strong><span><code>'+esc(b.id||'')+'</code><br>status: '+esc(b.status||'candidate')+' - fixtures: '+esc(b.fixture_count||0)+' - tag(s): '+esc((b.tags||[]).join(', '))+'<br>last: '+esc(b.last_outcome||'-')+' - timeline: '+esc(b.timeline_count||0)+'</span><button data-baseline-policy-use="'+esc(b.id||'')+'" type="button">Use baseline</button></article>').join('')||'<p class="muted">No baseline policy rows.</p>';document.querySelectorAll('[data-baseline-policy-use]').forEach(b=>b.onclick=()=>{document.getElementById('graph-baseline-policy-id').value=b.dataset.baselinePolicyUse;document.getElementById('graph-baseline-id').value=b.dataset.baselinePolicyUse})}function downloadSourceFactReviewReplayBaselinePolicy(){const b=baselinePolicyBody('retention_dry_run');const params=new URLSearchParams({download:'1',format:b.format,max_candidate:String(b.max_candidate),max_archived:String(b.max_archived),max_per_tag:String(b.max_per_tag),note:b.note});window.location='/manax/api/knowledge/source-edit-review-baseline-policy?'+params.toString()}function ciGateBody(){return {baseline_id:val('graph-ci-baseline')||val('graph-baseline-policy-id')||val('graph-baseline-id'),limit:Number(val('graph-ci-limit')||120),actor:'manax_webui_kg_protected_baseline_ci_gate',note:val('graph-ci-note'),fail_on_changed_evidence:document.getElementById('graph-ci-fail-evidence').checked,encoded_override:document.getElementById('graph-ci-override').value,format:val('graph-ci-format')||'json',webui_base_url:window.location.origin}}async function runSourceFactReviewCIGate(){try{const r=await fetch('/manax/api/knowledge/source-edit-review-ci-gate',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(ciGateBody())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewCIGate(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactReviewCIGate(j){const report=j.source_fact_review_protected_baseline_ci_gate||j||{};const raw=document.getElementById('graph-ci-raw');const summary=document.getElementById('graph-ci-summary');const blockers=document.getElementById('graph-ci-blockers');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Gate',esc(report.outcome||'not_run')+' - passed: '+esc(report.passed))+card('Baseline',esc(((report.baseline||{}).name)||'')+'<br><small>'+esc(((report.baseline||{}).id)||'')+'</small>')+card('Replay outcomes',pairs(report.by_outcome||{}))+card('Overrides',esc((report.allowed_overrides||[]).length)+' accepted - '+esc((report.unused_overrides||[]).length)+' unused')+card('Report hash',esc(report.report_hash||''));if(blockers)blockers.innerHTML=(report.blockers||[]).map(b=>'<article class="tile"><strong>'+esc(b.outcome||'blocker')+'</strong><span><code>'+esc(b.task_id||'')+'</code><br>'+esc(b.record_id||'')+' - '+esc(b.fact_path||'')+'<br>'+esc(b.message||'')+'<br><small>'+esc(b.row_hash||'')+'</small><br><button data-drill-task="'+esc(b.task_id||'')+'" type="button">Evidence drilldown</button></span></article>').join('')||'<p class="muted">No CI blockers.</p>';document.querySelectorAll('[data-drill-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-drill-task').value=b.dataset.drillTask;loadSourceFactReviewDrilldown()})}function downloadSourceFactReviewCIGate(){const b=ciGateBody();const params=new URLSearchParams({download:'1',format:b.format,baseline_id:b.baseline_id,limit:String(b.limit),note:b.note,fail_changed_evidence:String(!!b.fail_on_changed_evidence),override:b.encoded_override,webui_base_url:window.location.origin});window.location='/manax/api/knowledge/source-edit-review-ci-gate?'+params.toString()}function overrideReviewBody(){const overrideText=val('graph-override-json')||document.getElementById('graph-ci-override').value;return {baseline_id:val('graph-override-baseline')||val('graph-ci-baseline')||val('graph-baseline-policy-id')||val('graph-baseline-id'),limit:Number(val('graph-override-limit')||val('graph-ci-limit')||120),actor:'manax_webui_kg_accepted_drift_override_review',note:val('graph-override-note'),fail_on_changed_evidence:document.getElementById('graph-override-fail-evidence').checked,encoded_override:overrideText,format:val('graph-override-format')||'json',webui_base_url:window.location.origin}}async function reviewSourceFactOverride(){try{const r=await fetch('/manax/api/knowledge/source-edit-review-override-review',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(overrideReviewBody())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactOverrideReview(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderSourceFactOverrideReview(j){const report=j.source_fact_review_protected_baseline_override_review||j||{};const raw=document.getElementById('graph-override-raw');const summary=document.getElementById('graph-override-summary');const entries=document.getElementById('graph-override-entries');if(raw)raw.textContent=JSON.stringify(j,null,2);if(summary)summary.innerHTML=card('Override review',esc(report.outcome||'not_run')+' - valid: '+esc(report.valid))+card('Baseline',esc((((report.gate_report||{}).baseline||{}).name)||'')+'<br><small>'+esc((((report.gate_report||{}).baseline||{}).id)||'')+'</small>')+card('Entries',esc((report.entries||[]).length)+' reviewed')+card('Report hash',esc(report.report_hash||''))+card('Findings',(report.findings||[]).map(esc).join('<br>')||'No findings.');if(entries)entries.innerHTML=(report.entries||[]).map(e=>'<article class="tile"><strong>'+esc(e.valid?'valid':'invalid')+' #'+esc(e.index)+'</strong><span><code>'+esc(((e.entry||{}).task_id)||'')+'</code><br>'+esc(((e.entry||{}).outcome)||'')+' - '+esc(((e.entry||{}).row_hash)||'')+'<br>'+((e.reasons||[]).map(esc).join('<br>')||'Matches current blocker.')+'<br><button data-drill-task="'+esc(((e.entry||{}).task_id)||'')+'" type="button">Evidence drilldown</button></span></article>').join('')||'<p class="muted">No override entries.</p>';document.querySelectorAll('[data-drill-task]').forEach(b=>b.onclick=()=>{document.getElementById('graph-drill-task').value=b.dataset.drillTask;loadSourceFactReviewDrilldown()})}function downloadSourceFactOverrideReview(){const b=overrideReviewBody();const params=new URLSearchParams({download:'1',format:b.format,baseline_id:b.baseline_id,limit:String(b.limit),note:b.note,fail_changed_evidence:String(!!b.fail_on_changed_evidence),override:b.encoded_override,webui_base_url:window.location.origin});window.location='/manax/api/knowledge/source-edit-review-override-review?'+params.toString()}async function batchAcceptSourceFactReviewDashboard(){try{const r=await fetch('/manax/api/knowledge/source-edit-review-dashboard',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(reviewDashboardBody())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderSourceFactReviewDashboard(j);await loadSourceFactImpactQueue()}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderGraphCorrections(j){const report=j.graph_correction_report||{};const rows=j.corrections||[];const panel=document.getElementById('graph-correction-panel');const raw=document.getElementById('graph-correction-raw');if(raw)raw.textContent=JSON.stringify({corrections:rows,graph_correction_report:report},null,2);if(!panel)return;panel.innerHTML=card('Corrections',esc(report.total||rows.length||0)+'<br>Manual nodes: '+esc(report.manual_nodes||0)+'<br>Manual edges: '+esc(report.manual_edges||0)+'<br>Tombstones: '+esc(report.tombstones||0))+card('Findings',(report.findings||[]).map(esc).join('<br>')||'No correction findings.')+rows.slice(0,40).map(c=>'<article class="tile"><strong>'+esc(c.operation)+' '+esc(c.target)+'</strong><span>'+esc(c.id)+'<br>Target: '+esc(c.target_id||'')+'<br>Reason: '+esc(c.reason||'')+'</span><button data-correction-use="'+esc(c.id)+'" type="button">Use id</button></article>').join('');document.querySelectorAll('[data-correction-use]').forEach(b=>b.onclick=()=>{document.getElementById('graph-correction-id').value=b.dataset.correctionUse;document.getElementById('graph-correction-target-id').value=b.dataset.correctionUse})}function buildGraphCorrection(){const target=val('graph-correction-target');const operation=val('graph-correction-operation');const id=val('graph-correction-id');const targetId=val('graph-correction-target-id');const body={id:id,operation:operation,target:target,target_id:targetId,reason:val('graph-correction-reason'),actor:'manax_webui_graph_overlay',confirmed:document.getElementById('graph-correction-confirmed').checked,confirmation_phrase:val('graph-correction-phrase')};if(operation==='upsert'&&target==='node'){body.node={id:targetId,kind:val('graph-correction-kind')||'ontology_facet',label:val('graph-correction-label')||targetId,attributes:{source:'operator_overlay'}}}if(operation==='upsert'&&target==='edge'){body.edge={id:targetId,from:val('graph-correction-from'),to:val('graph-correction-to'),predicate:val('graph-correction-predicate')||'has_facet',weight:Number(val('graph-correction-weight')||0.75),confidence:Number(val('graph-correction-weight')||0.75),context:'operator_overlay'}}return body}async function applyGraphCorrection(){const r=await fetch('/manax/api/knowledge/corrections',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildGraphCorrection())});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderGraphCorrections(j);await load();await loadEffectiveView()}async function deleteGraphCorrection(){const id=val('graph-correction-id');if(!id)throw new Error('correction id is required');const r=await fetch('/manax/api/knowledge/corrections?id='+encodeURIComponent(id),{method:'DELETE'});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderGraphCorrections(j);await load();await loadEffectiveView()}async function loadGraphCorrections(){try{const r=await fetch('/manax/api/knowledge/corrections');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderGraphCorrections(j)}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function load(){try{const r=await fetch('/manax/api/knowledge');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('graph-error').textContent='';renderOverview(j);renderChips(['show people','show companies','find birthdays','find contacts','find preferences','find markets','find jurisdictions'])}catch(e){document.getElementById('graph-error').textContent=String(e)}}function renderChips(xs){document.getElementById('graph-chips').innerHTML=(xs||[]).map(x=>'<span class="chip" data-chip="'+esc(x)+'">'+esc(x)+'</span>').join('');document.querySelectorAll('[data-chip]').forEach(c=>c.onclick=()=>{document.getElementById('graph-q').value=c.dataset.chip;search()})}function renderSavedViews(xs){const s=document.getElementById('graph-saved-view');if(!s)return;s.innerHTML='<option value="">Unsaved/current</option>'+(xs||[]).map(v=>'<option value="'+esc(v.id)+'">'+esc(v.name||v.id)+'</option>').join('')}function renderPredicateMatrix(){const box=document.getElementById('graph-predicate-matrix');if(!box)return;const preds=[...new Set((GRAPH_DATA.edges||[]).map(e=>e.predicate||'edge'))].sort();box.innerHTML='<strong>Edge-type visibility</strong><br>'+preds.map(p=>'<label class="pill"><input type="checkbox" data-edge-predicate="'+esc(p)+'" '+(VIEW.edgeVisibility[p]===false?'':'checked')+' style="width:auto"> '+esc(p)+'</label>').join('');box.querySelectorAll('[data-edge-predicate]').forEach(x=>x.onchange=()=>{VIEW.edgeVisibility[x.dataset.edgePredicate]=x.checked;draw()})}async function loadViews(){try{const r=await fetch('/manax/api/knowledge/views');const j=await r.json();if(r.ok)renderSavedViews(j.views||[])}catch(e){}}function currentViewPayload(){return {name:prompt('View name','Knowledge view')||'Knowledge view',query:{text:val('graph-q'),kind:val('graph-kind'),predicate:val('graph-predicate'),limit:160},hide_weak_edges:document.getElementById('graph-hide-weak').checked,cluster_by_kind:document.getElementById('graph-cluster-kind').checked,collapsed_kinds:Object.keys(VIEW.collapsed||{}).filter(k=>VIEW.collapsed[k]),min_weight:Number(val('graph-min-weight')||0),node_positions:VIEW.positions||{},edge_visibility:VIEW.edgeVisibility||{},locked_node_ids:Object.keys(VIEW.locked||{}).filter(k=>VIEW.locked[k]),cluster_assignments:{}}}async function search(override){try{const body=Object.assign({text:val('graph-q'),kind:val('graph-kind'),predicate:val('graph-predicate'),limit:160},override||{});const r=await fetch('/manax/api/knowledge/search',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderResult(j,j.explanation);renderChips(j.suggestions||[])}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function graphQuality(){try{const r=await fetch('/manax/api/knowledge/quality');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const q=j.quality||{};document.getElementById('graph-explanation').textContent=JSON.stringify(q,null,2);document.getElementById('graph-quality-list').innerHTML=(q.issues||[]).slice(0,24).map(x=>'<article class="tile"><strong>'+esc((x.severity||'info').toUpperCase())+' - '+esc(x.code||'issue')+'</strong><span>Node: '+esc(x.node_id||'-')+'<br>Edge: '+esc(x.edge_id||'-')+'<br>'+esc(x.explanation||'')+'<br>Action: '+esc(x.recommended_action||'-')+'</span></article>').join('')||'<p class="muted">No graph-quality issues detected.</p>'}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function graphBackendPlan(){try{const r=await fetch('/manax/api/knowledge/backend-plan');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const p=j.backend_plan||{};document.getElementById('graph-explanation').textContent=JSON.stringify(p,null,2);document.getElementById('graph-backend-list').innerHTML=card('Recommended',esc(p.recommended_engine||'-'))+(p.candidates||[]).map(x=>'<article class="tile"><strong>'+esc(x.engine)+' - '+esc(x.status)+'</strong><span>Score: '+esc((typeof x.score==='number'?x.score.toFixed(2):x.score||0))+'<br>Reads: '+esc(x.read_model||'')+'<br>Writes: '+esc(x.write_model||'')+'<br>Risks:<br>'+list(x.risks||[],r=>esc(r))+'<br>Actions:<br>'+list(x.required_actions||[],a=>esc(a))+'</span></article>').join('')+card('Migration plan',list(p.migration_plan||[],x=>esc(x)))}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function graphMigrationMatrix(){try{const r=await fetch('/manax/api/knowledge/migration-matrix');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const m=j.migration_matrix||{};document.getElementById('graph-explanation').textContent=JSON.stringify(m,null,2);document.getElementById('graph-migration-matrix-list').innerHTML=(m.rows||[]).map(x=>'<article class="tile"><strong>'+esc(x.backend)+' - '+esc(x.scenario)+'</strong><span>Fit: '+esc(x.estimated_fit||'')+'<br>Risk: '+esc(x.risk||'')+'<br>Score: '+esc((typeof x.score==='number'?x.score.toFixed(2):x.score||0))+'<br>Acceptance gates:<br>'+list(x.acceptance_gates||[],g=>esc(g))+'<br>Rollback:<br>'+list(x.rollback_triggers||[],g=>esc(g))+'</span></article>').join('')||'<p class="muted">No migration matrix rows.</p>'}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function graphBenchmark(){try{const r=await fetch('/manax/api/knowledge/benchmark?iterations=8');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const b=j.benchmark||{};document.getElementById('graph-explanation').textContent=JSON.stringify(b,null,2);document.getElementById('graph-benchmark-list').innerHTML=(b.rows||[]).map(x=>'<article class="tile"><strong>'+esc(x.backend)+' - '+esc(x.scenario)+'</strong><span>Iterations: '+esc(x.iterations||0)+'<br>P50: '+esc(typeof x.p50_millis==='number'?x.p50_millis.toFixed(3):x.p50_millis||0)+' ms<br>P95: '+esc(typeof x.p95_millis==='number'?x.p95_millis.toFixed(3):x.p95_millis||0)+' ms<br>Results: '+esc(x.result_nodes||0)+' nodes / '+esc(x.result_edges||0)+' edges<br>Risk: '+esc(x.risk||'')+'<br>'+esc(x.explanation||'')+'</span></article>').join('')||'<p class="muted">No benchmark rows.</p>'}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function kuzuDisposableBenchmark(){try{const r=await fetch('/manax/api/knowledge/kuzu/benchmark');const j=await r.json();const b=j.kuzu_benchmark||{};document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2);document.getElementById('graph-kuzu-benchmark-list').innerHTML='<article class="tile"><strong>'+esc(b.status||'unknown')+'</strong><span>Nodes: '+esc(b.node_count||0)+'<br>Edges: '+esc(b.edge_count||0)+'<br>Duration: '+esc(b.total_duration_millis||0)+' ms<br>Sync: '+esc((b.sync||{}).status||'')+'<br>Query: '+esc((b.query||{}).status||'')+'<br>'+esc(b.explanation||'')+'</span></article>'+((b.recommendations||[]).map(x=>'<article class="tile"><strong>Recommendation</strong><span>'+esc(x)+'</span></article>').join(''))}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function guidedSearch(){try{const body={text:val('graph-q'),limit:160};const r=await fetch('/manax/api/knowledge/search-plan',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));const g=j.guided_search||{};document.getElementById('graph-kind').value=(g.primary_query||{}).kind||'';document.getElementById('graph-predicate').value=(g.primary_query||{}).predicate||'';document.getElementById('graph-explanation').textContent=JSON.stringify({explanation:g.explanation,facets:g.facets,next_steps:g.next_steps},null,2);renderResult(g.primary_result||{},g.explanation);renderChips((g.next_steps||[]).map(x=>({label:x.label,query:x.description})).concat((g.facets||[]).map(x=>({label:x.kind+': '+x.value,query:x.example_query}))))}catch(e){document.getElementById('graph-error').textContent=String(e)}}document.getElementById('graph-search').onclick=()=>search();document.getElementById('graph-guided').onclick=guidedSearch;document.getElementById('graph-quality').onclick=graphQuality;document.getElementById('graph-backend-plan').onclick=graphBackendPlan;document.getElementById('graph-migration-matrix').onclick=graphMigrationMatrix;document.getElementById('graph-benchmark').onclick=graphBenchmark;document.getElementById('graph-kuzu-benchmark').onclick=kuzuDisposableBenchmark;document.getElementById('graph-min-weight').oninput=()=>renderResult(LAST,document.getElementById('graph-explanation').textContent);document.getElementById('graph-hide-weak').onchange=draw;document.getElementById('graph-edge-labels').onchange=draw;document.getElementById('graph-cluster-kind').onchange=draw;document.getElementById('graph-toggle-collapse').onclick=()=>{const k=val('graph-collapse-kind');if(k){VIEW.collapsed[k]=!VIEW.collapsed[k];draw()}};document.getElementById('graph-hidden-predicates').oninput=draw;document.getElementById('graph-layout').onclick=async()=>{const body={min_weight:Number(val('graph-min-weight')||0),hidden_predicates:csv(val('graph-hidden-predicates')),cluster_by_kind:document.getElementById('graph-cluster-kind').checked,width:960,height:640,iterations:100,initial_positions:VIEW.positions||{},locked_node_ids:Object.keys(VIEW.locked||{}).filter(k=>VIEW.locked[k])};const r=await fetch('/manax/api/knowledge/layout',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(j.layout&&j.layout.positions){VIEW.positions=j.layout.positions;document.getElementById('graph-explanation').textContent=JSON.stringify(j.layout,null,2);draw()}};document.getElementById('graph-projection').onclick=async()=>{const body={collapse_kinds:Object.keys(VIEW.collapsed||{}).filter(k=>VIEW.collapsed[k]),hidden_predicates:csv(val('graph-hidden-predicates')),min_weight:Number(val('graph-min-weight')||0),limit:400};if(body.collapse_kinds.length===0)body.collapse_kinds=['contact_channel','preference','important_date'];const r=await fetch('/manax/api/knowledge/projection',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(j.projection){LAST_PROJECTION=j.projection;LAST={nodes:j.projection.nodes||[],edges:j.projection.edges||[]};document.getElementById('graph-explanation').textContent=JSON.stringify({explanation:j.projection.explanation,clusters:j.projection.clusters,bundles:j.projection.bundles},null,2);renderResult(LAST,j.projection.explanation)}};async function drillDownSelection(){try{const body=LAST_SELECTED||{};if(!body.node_id&&!body.edge_id&&(body.source_node_ids||[]).length===0&&(body.source_edge_ids||[]).length===0){document.getElementById('graph-explanation').textContent='Select a cluster node or bundled edge first.';return}const r=await fetch('/manax/api/knowledge/projection/drilldown',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2);if(j.drilldown){renderResult({nodes:j.drilldown.nodes||[],edges:j.drilldown.edges||[]},j.drilldown.explanation)}}catch(e){document.getElementById('graph-error').textContent=String(e)}}async function overlaySelection(){try{const sel=LAST_SELECTED||{};if(!sel.node_id&&!sel.edge_id&&(sel.source_node_ids||[]).length===0&&(sel.source_edge_ids||[]).length===0){document.getElementById('graph-explanation').textContent='Select a cluster node or bundled edge first.';return}const body={drilldown:Object.assign({limit:180},sel),layout:{width:760,height:420,iterations:80,cluster_by_kind:true},include_boundary_edges:true};const r=await fetch('/manax/api/knowledge/projection/overlay',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2);if(j.overlay&&j.overlay.drilldown){drawOverlayPanel(j.overlay)}}catch(e){document.getElementById('graph-error').textContent=String(e)}}function applyKnowledgeDeepLinkPrefill(){const q=new URLSearchParams(window.location.search||'');function set(id,names){for(const name of names){const v=q.get(name);if(v){const el=document.getElementById(id);if(el)el.value=v;return}}}set('graph-drill-task',['kg_drill_task','task_id']);set('graph-drill-object',['kg_drill_object','object_id']);set('graph-drill-record',['kg_drill_record','record_id']);set('graph-drill-path',['kg_drill_path','fact_path']);set('graph-ci-baseline',['kg_baseline_id','baseline_id']);if(q.get('kg_panel')==='source-fact-review-drilldown'){setTimeout(()=>{const el=document.getElementById('graph-drill-summary');if(el)el.scrollIntoView({behavior:'smooth',block:'start'})},400)}}applyKnowledgeDeepLinkPrefill();document.getElementById('graph-drilldown').onclick=drillDownSelection;document.getElementById('graph-overlay').onclick=overlaySelection;document.getElementById('graph-overlay-close').onclick=closeOverlayPanel;document.getElementById('graph-save-view').onclick=async()=>{try{const r=await fetch('/manax/api/knowledge/views',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(currentViewPayload())});const j=await r.json();document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2);await loadViews()}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('graph-delete-view').onclick=async()=>{const id=val('graph-saved-view');if(!id)return;await fetch('/manax/api/knowledge/views?id='+encodeURIComponent(id),{method:'DELETE'});await loadViews()};document.getElementById('graph-saved-view').onchange=async()=>{const id=val('graph-saved-view');if(!id)return;const r=await fetch('/manax/api/knowledge/views');const j=await r.json();const v=(j.views||[]).find(x=>x.id===id);if(!v)return;document.getElementById('graph-q').value=(v.query||{}).text||'';document.getElementById('graph-kind').value=(v.query||{}).kind||'';document.getElementById('graph-predicate').value=(v.query||{}).predicate||'';document.getElementById('graph-min-weight').value=v.min_weight||0;document.getElementById('graph-hide-weak').checked=!!v.hide_weak_edges;document.getElementById('graph-cluster-kind').checked=!!v.cluster_by_kind;VIEW.collapsed={};(v.collapsed_kinds||[]).forEach(k=>VIEW.collapsed[k]=true);VIEW.positions=v.node_positions||{};VIEW.edgeVisibility=v.edge_visibility||{};VIEW.locked={};(v.locked_node_ids||[]).forEach(k=>VIEW.locked[k]=true);document.getElementById('graph-hidden-predicates').value=Object.keys(VIEW.edgeVisibility).filter(k=>VIEW.edgeVisibility[k]===false).join(',');search(v.query||{})};document.getElementById('graph-zoom-in').onclick=()=>{VIEW.zoom=Math.min(4,VIEW.zoom*1.25);draw()};document.getElementById('graph-zoom-out').onclick=()=>{VIEW.zoom=Math.max(.4,VIEW.zoom/1.25);draw()};document.getElementById('graph-reset-view').onclick=()=>{VIEW={zoom:1,x:0,y:0,drag:false,last:null,collapsed:{},positions:{},edgeVisibility:{},locked:{}};draw()};const svgPan=document.getElementById('graph-svg');svgPan.onmousedown=e=>{VIEW.drag=true;VIEW.last={x:e.clientX,y:e.clientY}};svgPan.onmouseup=()=>{VIEW.drag=false;VIEW.nodeDrag=null};svgPan.onmouseleave=()=>{VIEW.drag=false;VIEW.nodeDrag=null};svgPan.onmousemove=e=>{if(VIEW.nodeDrag){const p=VIEW.positions[VIEW.nodeDrag.id]||{x:0,y:0};p.x+=(e.clientX-VIEW.nodeDrag.x)/VIEW.zoom;p.y+=(e.clientY-VIEW.nodeDrag.y)/VIEW.zoom;VIEW.positions[VIEW.nodeDrag.id]=p;VIEW.nodeDrag={id:VIEW.nodeDrag.id,x:e.clientX,y:e.clientY};VIEW.suppressClick=true;draw();return}if(!VIEW.drag||!VIEW.last)return;VIEW.x-=(e.clientX-VIEW.last.x)/VIEW.zoom;VIEW.y-=(e.clientY-VIEW.last.y)/VIEW.zoom;VIEW.last={x:e.clientX,y:e.clientY};draw()};svgPan.onwheel=e=>{e.preventDefault();VIEW.zoom=Math.max(.4,Math.min(4,VIEW.zoom*(e.deltaY<0?1.12:.88)));draw()};document.getElementById('graph-kuzu-sync').onclick=async()=>{try{const r=await fetch('/manax/api/knowledge/kuzu',{method:'POST'});const j=await r.json();document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('graph-kuzu-install').onclick=async()=>{try{const r=await fetch('/manax/api/knowledge/kuzu/install',{method:'POST'});const j=await r.json();document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('graph-kuzu-smoke').onclick=async()=>{try{const r=await fetch('/manax/api/knowledge/kuzu/smoke',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({})});const j=await r.json();document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('graph-rebuild').onclick=async function(){this.disabled=true;try{const r=await fetch('/manax/api/knowledge',{method:'POST'});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));await load()}catch(e){document.getElementById('graph-error').textContent=String(e)}finally{this.disabled=false}};document.getElementById('graph-import').onclick=async()=>{try{const fmt=encodeURIComponent(val('import-format')||'json');const r=await fetch('/manax/api/knowledge/import?format='+fmt,{method:'POST',body:document.getElementById('import-body').value});const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));await load()}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('kuzu-query-run').onclick=async()=>{try{const r=await fetch('/manax/api/knowledge/kuzu/query',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({query:document.getElementById('kuzu-query').value})});const j=await r.json();document.getElementById('graph-explanation').textContent=JSON.stringify(j,null,2)}catch(e){document.getElementById('graph-error').textContent=String(e)}};document.getElementById('graph-correction-apply').onclick=()=>applyGraphCorrection().catch(e=>{document.getElementById('graph-error').textContent=String(e)});document.getElementById('graph-correction-delete').onclick=()=>deleteGraphCorrection().catch(e=>{document.getElementById('graph-error').textContent=String(e)});document.getElementById('graph-effective-refresh').onclick=()=>loadEffectiveView();document.getElementById('graph-backlink-refresh').onclick=()=>loadSourceBacklinks();document.getElementById('graph-edit-preview').onclick=()=>submitSourceFactEdit(true);document.getElementById('graph-edit-apply').onclick=()=>submitSourceFactEdit(false);document.getElementById('graph-impact-refresh').onclick=()=>loadSourceFactImpactQueue();document.getElementById('graph-impact-status-apply').onclick=()=>updateSourceFactImpactStatus();document.getElementById('graph-impact-rollback').onclick=()=>rollbackSourceFactImpact();document.getElementById('graph-review-refresh').onclick=()=>loadSourceFactReviewDashboard();document.getElementById('graph-review-batch-accept').onclick=()=>batchAcceptSourceFactReviewDashboard();document.getElementById('graph-drill-refresh').onclick=()=>loadSourceFactReviewDrilldown();document.getElementById('graph-drill-accept').onclick=()=>postSourceFactReviewDrilldown('accept');document.getElementById('graph-drill-followup').onclick=()=>postSourceFactReviewDrilldown('needs_followup');document.getElementById('graph-drill-rollback').onclick=()=>postSourceFactReviewDrilldown('rollback');document.getElementById('graph-audit-refresh').onclick=()=>loadSourceFactReviewAuditExport();document.getElementById('graph-audit-download').onclick=()=>downloadSourceFactReviewAuditExport();document.getElementById('graph-replay-current').onclick=()=>loadSourceFactReviewAuditReplay(false);document.getElementById('graph-replay-pasted').onclick=()=>loadSourceFactReviewAuditReplay(true);document.getElementById('graph-baseline-refresh').onclick=()=>loadSourceFactReviewReplayBaselines();document.getElementById('graph-baseline-save').onclick=()=>postSourceFactReviewReplayBaseline('save_baseline');document.getElementById('graph-baseline-compare').onclick=()=>postSourceFactReviewReplayBaseline('compare_baseline');document.getElementById('graph-baseline-download').onclick=()=>downloadSourceFactReviewReplayBaseline();document.getElementById('graph-baseline-delete').onclick=()=>postSourceFactReviewReplayBaseline('delete_baseline');document.getElementById('graph-baseline-policy-refresh').onclick=()=>loadSourceFactReviewReplayBaselinePolicy();document.getElementById('graph-baseline-policy-update').onclick=()=>postSourceFactReviewReplayBaselinePolicy('update_status');document.getElementById('graph-baseline-policy-dry-run').onclick=()=>postSourceFactReviewReplayBaselinePolicy('retention_dry_run');document.getElementById('graph-baseline-policy-enforce').onclick=()=>postSourceFactReviewReplayBaselinePolicy('enforce_retention');document.getElementById('graph-baseline-policy-download').onclick=()=>downloadSourceFactReviewReplayBaselinePolicy();document.getElementById('graph-ci-run').onclick=()=>runSourceFactReviewCIGate();document.getElementById('graph-ci-download').onclick=()=>downloadSourceFactReviewCIGate();document.getElementById('graph-override-review').onclick=()=>reviewSourceFactOverride();document.getElementById('graph-override-download').onclick=()=>downloadSourceFactOverrideReview();load();loadViews();loadGraphCorrections();loadEffectiveView();loadSourceBacklinks();loadSourceFactImpactQueue();loadSourceFactReviewDashboard();loadSourceFactReviewDrilldown();loadSourceFactReviewAuditExport();loadSourceFactReviewAuditReplay(false);loadSourceFactReviewReplayBaselines();loadSourceFactReviewReplayBaselinePolicy();runSourceFactReviewCIGate();reviewSourceFactOverride();</script><script defer src="/manax/app.js"></script></body></html>`

const offlineTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{.Title}} Offline</title><style>` + baseCSS + `</style></head><body><main class="card"><h1>Offline</h1><p>The MANAX shell is cached, but the agent runtime requires a live connection to the server.</p></main></body></html>`

// baseCSS contains the shared MANAX PWA stylesheet embedded into server-rendered pages.
const baseCSS = `body{margin:0;font-family:system-ui,-apple-system,Segoe UI,sans-serif;background:#0b1120;color:#e5e7eb}main{max-width:1240px;margin:42px auto;padding:0 24px}.card{max-width:520px;background:#111827;border:1px solid #334155;border-radius:16px;padding:32px}.wide{max-width:none}.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:16px;margin:20px 0}.tile{display:block;text-decoration:none;color:#e5e7eb;background:#111827;border:1px solid #334155;border-radius:16px;padding:18px}.tile strong{display:block;margin-bottom:8px}.tile span{color:#94a3b8}label{display:block;margin:18px 0 8px}input,textarea{width:100%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #475569;background:#020617;color:#e5e7eb}textarea{resize:vertical}button{margin-top:18px;padding:12px 18px;border:0;border-radius:10px;background:#2563eb;color:white;font-weight:700;cursor:pointer}pre{white-space:pre-wrap;word-break:break-word;background:#020617;border:1px solid #334155;border-radius:12px;padding:16px;max-height:70vh;overflow:auto}.error{color:#fca5a5}nav{display:flex;gap:16px;padding:16px 24px;background:#111827;border-bottom:1px solid #334155;position:sticky;top:0;z-index:5}a{color:#93c5fd}code{background:#020617;padding:2px 5px;border-radius:5px}.toolbar{display:grid;grid-template-columns:repeat(auto-fit,minmax(170px,1fr));gap:12px;align-items:end;margin:18px 0}.toolbar button{height:44px;margin-top:0}.lang{width:auto;margin-left:auto}select{width:100%;box-sizing:border-box;padding:12px;border-radius:10px;border:1px solid #475569;background:#020617;color:#e5e7eb}table{width:100%;border-collapse:collapse;background:#020617;border:1px solid #334155;border-radius:12px;overflow:hidden}th,td{text-align:left;vertical-align:top;padding:10px;border-bottom:1px solid #1f2937;font-size:13px}th{background:#111827}.pill{display:inline-block;padding:2px 8px;margin:2px;border-radius:999px;background:#334155}.sev-warn{background:#92400e}.sev-error{background:#7f1d1d}.muted{color:#94a3b8;margin:8px 0 16px}.summary{background:#111827;border:1px solid #334155;border-radius:12px;padding:12px;margin:16px 0}tr{cursor:pointer}tr:hover{background:#0f172a}tr.selected{outline:2px solid #60a5fa;background:#172554}.kanban{display:grid;grid-template-columns:repeat(auto-fit,minmax(240px,1fr));gap:16px}.lane{background:#020617;border:1px solid #334155;border-radius:16px;padding:12px}.item{background:#111827;border:1px solid #334155;border-radius:12px;padding:12px;margin:10px 0}.graphbox{width:100%;height:520px;background:#020617;border:1px solid #334155;border-radius:16px}.nodecircle{cursor:pointer}.edgepath{stroke:#64748b;stroke-width:1.4;opacity:.72}.chip{display:inline-block;margin:4px 6px 4px 0;padding:6px 10px;border-radius:999px;background:#1e293b;color:#bfdbfe;cursor:pointer}.split{display:grid;grid-template-columns:minmax(260px,380px) 1fr;gap:16px}.danger{background:#7f1d1d}@media(max-width:900px){.split{grid-template-columns:1fr}}.item button{margin-right:8px;margin-top:10px}[dir="rtl"] body{text-align:right}[dir="rtl"] th,[dir="rtl"] td{text-align:right}[dir="rtl"] .lang{margin-left:0;margin-right:auto}@media(max-width:700px){main{margin:24px auto;padding:0 14px}nav{overflow:auto}.toolbar{grid-template-columns:1fr}table{display:block;overflow-x:auto}}`

// cryptoTemplate renders a crypto-focused intelligence page over the persisted forecast and crypto-operations registries.
const cryptoTemplate = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<link rel="manifest" href="/manifest.webmanifest"><meta name="theme-color" content="#111827"><script defer src="/manax/app.js"></script><script defer src="/manax/crypto.js"></script>
<title>{{.Title}} Crypto Markets</title><style>` + baseCSS + `</style></head>
<body><nav><a href="/manax">Control</a><a href="/">Agent UI</a><a href="/manax/plans">Plans</a><a href="/manax/forecasts">Forecasts</a><a href="/manax/crypto">Crypto</a><a href="/manax/finance">Finance</a><a href="/manax/tickets">Tickets</a><a href="/manax/people">People</a><a href="/manax/knowledge">Knowledge</a><a href="/manax/wellness">Wellness</a><a href="/manax/logs">Logs</a><a href="/manax/profile">Profile</a><select id="manax-language" class="lang"><option value="en">EN</option><option value="ru">RU</option><option value="uk">UK</option><option value="de">DE</option><option value="fr">FR</option><option value="ar">AR</option></select><a href="/manax/sign-out">Sign out</a></nav><main><h1>Crypto market intelligence and guarded operations</h1><p class="muted">Dedicated view for crypto forecasts, wallet metadata, exchange connector references, and policy-gated operation plans. This surface never stores or displays raw seed phrases, private keys, exchange secrets, or passphrases. Open <a href="/manax/crypto/reconciliation">Provider balance/fill reconciliation</a> and <a href="/manax/crypto/pnl">Provider PnL attribution</a> for read-only provider snapshots and portfolio-state updates.</p><section id="crypto-overview" class="grid"></section><section id="crypto-error" class="error"></section><section class="card wide"><h2>Live ingestion controls</h2><p class="muted">Manual runs use the same quota-aware provider pools, backoff, source health, provenance, and deduplication as the scheduler.</p><button id="crypto-run" type="button">Run ingestion now</button><a class="button" href="/manax/forecasts">Open full forecast registry</a><pre id="crypto-status">Loading...</pre></section><section class="card wide"><h2>Wallet registry</h2><p class="muted">Add watch-only addresses, WalletConnect/session references, hardware-wallet references, or env: secret references. Raw seed phrases and private keys are rejected by the API.</p><div class="toolbar"><input id="wallet-label" placeholder="Label"><select id="wallet-kind"><option value="watch_only">watch_only</option><option value="walletconnect">walletconnect</option><option value="hardware">hardware</option><option value="secret_reference">secret_reference</option></select><input id="wallet-chain" placeholder="ethereum, bitcoin, litecoin"><input id="wallet-address" placeholder="public address"><input id="wallet-secret" placeholder="env:OPTIONAL_SECRET_REF"><input id="wallet-session" placeholder="session reference"><button id="wallet-add" type="button">Add/update wallet</button></div><div id="wallet-list" class="grid"></div></section><section class="card wide"><h2>Exchange connector registry</h2><p class="muted">Connector records store only env: references. Direct live trading uses server-side direct clients only after terms, scopes, duplicate-submission reservation, provider success-envelope validation, and explicit confirmation gates.</p><div class="toolbar"><select id="exchange-provider"></select><input id="exchange-label" placeholder="Account label"><input id="exchange-key-ref" placeholder="env:API_KEY"><input id="exchange-secret-ref" placeholder="env:API_SECRET"><input id="exchange-pass-ref" placeholder="env:PASSPHRASE optional"><input id="exchange-permissions" placeholder="market.read,exchange.trade"><label><input id="exchange-terms" type="checkbox"> terms accepted</label><button id="exchange-add" type="button">Add/update connector</button></div><div id="connector-list" class="grid"></div><div id="exchange-list" class="grid"></div></section><section class="card wide"><h2>Connector implementation matrix</h2><p class="muted">Provider-specific public API submission is intentionally delegated to deployment-owned adapters. This matrix defines the normalized adapter contract, credential-reference requirements, endpoint families, and local readiness.</p><button id="connector-refresh" type="button">Refresh connector matrix</button><div id="connector-matrix" class="grid"></div><details><summary>Connector readiness JSON</summary><pre id="connector-readiness">Loading...</pre></details></section><section class="card wide"><h2>Crypto allowlists and risk limits</h2><p class="muted">Non-dry-run trading, transfers, staking, and contract calls are blocked unless matching allowlists and risk limits exist. Raw secrets are rejected.</p><div class="toolbar"><select id="allow-kind"><option value="recipient">recipient</option><option value="contract">contract</option><option value="provider">provider</option><option value="chain">chain</option></select><input id="allow-label" placeholder="label"><input id="allow-provider" placeholder="provider"><input id="allow-chain" placeholder="chain"><input id="allow-address" placeholder="recipient or contract address"><input id="allow-asset" placeholder="asset"><input id="allow-actions" placeholder="operation kinds"><button id="allow-add" type="button">Add/update allowlist</button></div><div id="allow-list" class="grid"></div><div class="toolbar"><input id="risk-label" placeholder="label"><select id="risk-action"><option value="">any action</option><option>buy</option><option>sell</option><option>swap</option><option>transfer</option><option>stake</option><option>unstake</option><option>contract_call</option></select><input id="risk-provider" placeholder="provider"><input id="risk-chain" placeholder="chain"><input id="risk-asset" placeholder="asset"><input id="risk-max" placeholder="max amount"><input id="risk-slippage" placeholder="max slippage bps"><button id="risk-add" type="button">Add/update risk limit</button></div><div id="risk-list" class="grid"></div></section><section class="card wide"><h2>Strategy lab: HODL, staking, rebalancing, and pump-risk research</h2><p class="muted">Develop and review strategy templates. Pump-risk strategies are observation/risk-avoidance tools and are blocked from live adapter handoff by local policy.</p><div class="toolbar"><input id="strategy-name" placeholder="strategy name"><select id="strategy-kind"><option value="dca_hodl">dca_hodl</option><option value="staking_yield">staking_yield</option><option value="pump_risk_watch">pump_risk_watch</option><option value="rebalance">rebalance</option></select><input id="strategy-assets" placeholder="BTC,ETH,USDT"><input id="strategy-confidence" placeholder="confidence 0..1"><input id="strategy-progress" placeholder="progress %"><button id="strategy-add" type="button">Add/update strategy</button></div><div id="strategy-list" class="grid"></div><h3>Apply strategy preview</h3><div class="toolbar"><select id="strategy-apply-id"></select><select id="strategy-apply-mode"><option value="paper">paper</option><option value="manual_approval">manual_approval</option><option value="adapter_handoff">adapter_handoff</option></select><input id="strategy-apply-assets" placeholder="assets"><input id="strategy-apply-providers" placeholder="providers"><select id="strategy-apply-exchange"></select><select id="strategy-apply-wallet"></select><input id="strategy-apply-max" placeholder="max allocation"><input id="strategy-apply-pamm" placeholder="PAMM coefficient"><input id="strategy-apply-lamm" placeholder="LAMM coefficient"><input id="strategy-apply-scopes" placeholder="strategy.apply,risk.manage"><input id="strategy-apply-endpoint" placeholder="adapter endpoint"><input id="strategy-apply-auth" placeholder="env:ADAPTER_TOKEN"><label><input id="strategy-apply-terms" type="checkbox"> terms</label><label><input id="strategy-apply-confirmed" type="checkbox"> confirmed</label><input id="strategy-apply-phrase" placeholder="APPLY"><button id="strategy-preview" type="button">Preview strategy</button><button id="strategy-apply" type="button">Record application</button></div><section id="strategy-preview-panel" class="summary">No strategy preview yet.</section><div id="strategy-application-list" class="grid"></div></section><section class="card wide"><h2>Encrypted secret vault and managed custody inventory</h2><p class="muted">Import exchange API keys, passphrases, private keys, or seed phrases only into the local encrypted vault. Plaintext is accepted only in this STORE-confirmed form, encrypted immediately, never displayed again, and then referenced as vault:secret_id.</p><div class="toolbar"><select id="secret-kind"><option value="exchange_api_key">exchange_api_key</option><option value="exchange_api_secret">exchange_api_secret</option><option value="exchange_passphrase">exchange_passphrase</option><option value="wallet_private_key">wallet_private_key</option><option value="wallet_seed_phrase">wallet_seed_phrase</option><option value="adapter_bearer_token">adapter_bearer_token</option></select><input id="secret-label" placeholder="label"><input id="secret-provider" placeholder="provider"><input id="secret-chain" placeholder="chain"><input id="secret-address" placeholder="public wallet address"><input id="secret-master-env" placeholder="MANAX_CRYPTO_VAULT_MASTER_KEY"><input id="secret-value" type="password" autocomplete="off" placeholder="secret value to encrypt once"><label><input id="secret-allow" type="checkbox"> allow import</label><label><input id="secret-confirmed" type="checkbox"> confirmed</label><input id="secret-phrase" placeholder="STORE"><button id="secret-import" type="button">Encrypt and import</button></div><p class="muted">Use the returned vault: reference in wallet or exchange connector records. The inventory below shows which wallets/exchanges are controlled by env: or vault: references without exposing secret values.</p><section id="secret-import-result" class="summary">No secret import yet.</section><div id="secret-inventory" class="grid"></div></section><section class="card wide"><h2>Strategy execution journal and PnL</h2><p class="muted">Record paper-trading fills, manual approvals, adapter callbacks, and PnL deltas for strategy applications. This is the local audit and performance ledger; it is not a hidden auto-trading loop.</p><div class="toolbar"><input id="strategy-event-application" placeholder="strategy application id"><select id="strategy-event-kind"><option>planned_order</option><option>submitted_order</option><option>fill</option><option>cancel</option><option>pnl_update</option><option>rebalance</option><option>note</option></select><select id="strategy-event-status"><option>planned</option><option>submitted</option><option>filled</option><option>failed</option><option>rejected</option><option>canceled</option><option>note</option></select><input id="strategy-event-provider" placeholder="provider"><input id="strategy-event-asset" placeholder="asset"><input id="strategy-event-action" placeholder="buy/sell/swap/stake"><input id="strategy-event-amount" placeholder="amount"><input id="strategy-event-price" placeholder="price"><input id="strategy-event-pnl" placeholder="PnL delta"><input id="strategy-event-note" placeholder="note"><button id="strategy-event-add" type="button">Add execution event</button></div><div id="strategy-execution-reports" class="grid"></div></section><section class="card wide"><h2>Layer 60 custody hygiene, live preflight, and strategy governance</h2><p class="muted">Use this section before any deployment-owned live adapter is enabled. It inventories secret references without revealing values, validates direct live exchange order intent, and summarizes strategy risk ledger health.</p><button id="secret-hygiene-refresh" type="button">Refresh secret hygiene</button><div id="secret-hygiene-panel" class="grid"></div><h3>Direct live exchange preflight</h3><p class="muted">This validates local policy only and does not submit an order. Direct submission remains process-kill-switch guarded and should run only behind a hardened deployment adapter.</p><div class="toolbar"><select id="live-exchange"></select><select id="live-action"><option>buy</option><option>sell</option><option>swap</option></select><input id="live-symbol" placeholder="BTCUSDT"><input id="live-asset" placeholder="BTC"><input id="live-quote" placeholder="USDT"><input id="live-amount" placeholder="amount"><select id="live-order-type"><option>market</option><option>limit</option><option>post_only</option><option>stop_limit</option></select><input id="live-limit-price" placeholder="limit price"><input id="live-slippage" placeholder="slippage bps"><input id="live-client-order" placeholder="client order id"><input id="live-scopes" placeholder="exchange.trade,risk.manage"><label><input id="live-terms" type="checkbox"> terms</label><label><input id="live-confirmed" type="checkbox"> confirmed</label><input id="live-phrase" placeholder="APPLY"><button id="live-preflight" type="button">Validate live preflight</button></div><section id="live-preflight-panel" class="summary">No live preflight yet.</section><h3>Strategy governance</h3><button id="strategy-governance-refresh" type="button">Refresh strategy governance</button><section id="strategy-governance-panel" class="summary">No strategy governance report yet.</section></section><section class="card wide"><h2>Exchange order intent staging</h2><p class="muted">Prepare provider-neutral buy/sell intents for human review and deployment-owned exchange adapters. This section records no raw secrets and never submits, signs, cancels, amends, or broadcasts orders.</p><div class="toolbar"><select id="order-intent-exchange"></select><select id="order-intent-side"><option value="buy">buy</option><option value="sell">sell</option></select><input id="order-intent-symbol" placeholder="BTCUSDT or XBT/USD"><input id="order-intent-base" placeholder="BTC"><input id="order-intent-quote" placeholder="USDT"><input id="order-intent-amount" placeholder="amount"><select id="order-intent-type"><option value="market">market</option><option value="limit">limit</option><option value="post_only">post_only</option><option value="stop_limit">stop_limit</option></select><input id="order-intent-price" placeholder="limit price"><input id="order-intent-slippage" placeholder="max slippage bps"><input id="order-intent-tif" placeholder="GTC / IOC / FOK"><input id="order-intent-client-id" placeholder="client order id"><input id="order-intent-scopes" value="exchange.trade,risk.manage"><label><input id="order-intent-terms" type="checkbox"> terms</label><label><input id="order-intent-confirmed" type="checkbox"> confirmed</label><input id="order-intent-phrase" placeholder="APPLY"><button id="order-intent-preview" type="button">Preview intent</button><button id="order-intent-record" type="button">Record prepared intent</button></div><section id="order-intent-panel" class="summary">No order intent yet.</section><section class="summary" id="order-intent-governance-panel">No order-intent governance report yet.</section><div class="toolbar"><input id="order-intent-status-id" placeholder="intent id"><select id="order-intent-status"><option value="disabled">disabled</option><option value="rejected">rejected</option><option value="expired">expired</option><option value="externally_executed">externally_executed</option></select><input id="order-intent-external-ref" placeholder="external reference"><input id="order-intent-status-reason" placeholder="status reason"><label><input id="order-intent-status-confirmed" type="checkbox"> status confirmed</label><input id="order-intent-status-phrase" placeholder="APPLY"><button id="order-intent-status-update" type="button">Update intent status</button><button id="order-intent-delete" type="button">Delete intent</button></div><div id="order-intent-list" class="grid"></div><details><summary>Provider execution profiles</summary><pre id="provider-execution-profiles">Loading...</pre></details></section><section class="card wide"><h2>Direct live exchange order execution</h2><p class="muted">Server-side live spot order submission for providers with implemented in-process signing clients: Binance, Kraken, KuCoin, Bybit, Upbit, Bitget, Crypto.com Exchange, Bitfinex, HTX/Huobi, BTC-Trade UA, Qutrade, Garantex, and Crexsoft. Browser state never receives API secrets. Sandbox remains limited to providers that expose a separately configured test endpoint; production additionally requires MANAX_CRYPTO_ENABLE_PRODUCTION_LIVE=I_ACCEPT_PRODUCTION_CRYPTO_ORDER_RISK.</p><div class="toolbar"><input id="live-order-intent-id" placeholder="prepared order intent id optional"><select id="live-order-exchange"></select><select id="live-order-endpoint"><option value="sandbox">sandbox/testnet</option><option value="production">production</option></select><select id="live-order-side"><option value="buy">buy</option><option value="sell">sell</option></select><input id="live-order-symbol" placeholder="BTCUSDT / BTC_USDT / btc_uah"><input id="live-order-base" placeholder="BTC"><input id="live-order-quote" placeholder="USDT"><input id="live-order-amount" placeholder="amount"><select id="live-order-type"><option value="market">market</option><option value="limit">limit</option></select><input id="live-order-price" placeholder="limit price"><input id="live-provider-account-id" placeholder="provider account id, required by HTX"><input id="live-order-tif" placeholder="GTC"><input id="live-order-client-id" placeholder="client order id"><input id="live-order-scopes" value="exchange.trade,risk.manage"><label><input id="live-order-terms" type="checkbox"> terms</label><label><input id="live-order-confirmed" type="checkbox"> confirmed</label><input id="live-order-phrase" placeholder="APPLY"><label><input id="live-order-submit" type="checkbox"> submit to provider</label><button id="live-order-execute" type="button">Execute / preview live order</button></div><section id="live-order-panel" class="summary">No live order execution yet.</section><div id="live-order-list" class="grid"></div><h3>Live order reconciliation, cancel, and replace</h3><p class="muted">Poll provider order status, submit provider-specific cancel requests, or perform cancel-then-submit replacement after explicit confirmation. Replacement reuses the direct-live safety gates and records a separate no-secret reconciliation ledger.</p><div class="toolbar"><input id="live-reconcile-execution-id" placeholder="live execution id"><select id="live-reconcile-action"><option value="status">status</option><option value="cancel">cancel</option><option value="replace">replace</option></select><input id="live-reconcile-external-ref" placeholder="provider order id optional"><input id="live-reconcile-client-id" placeholder="client order id optional"><input id="live-reconcile-scopes" value="market.read,exchange.cancel,risk.manage"><label><input id="live-reconcile-terms" type="checkbox"> terms</label><label><input id="live-reconcile-confirmed" type="checkbox"> confirmed</label><input id="live-reconcile-phrase" placeholder="APPLY"><label><input id="live-reconcile-submit" type="checkbox"> submit lifecycle request</label><button id="live-reconcile-run" type="button">Poll / cancel / replace</button></div><p class="muted">For replace, fill the live order form above with the replacement order before pressing this button.</p><section id="live-reconcile-panel" class="summary">No live reconciliation yet.</section><div id="live-reconcile-list" class="grid"></div></section><section class="card wide"><h2>Structured exchange metadata, conformance, and audit correlation</h2><p class="muted">Editable table-style controls for symbol precision, fee, rate-limit, and mark-price metadata. Rows are stored as no-secret operator metadata and can enrich auto-trading requests without using raw exchange credentials.</p><div class="toolbar"><select id="meta-provider"></select><input id="meta-symbol" placeholder="BTCUSDT"><input id="meta-base" placeholder="BTC"><input id="meta-quote" placeholder="USDT"><input id="meta-price-decimals" placeholder="price decimals"><input id="meta-quantity-decimals" placeholder="quantity decimals"><input id="meta-min-quantity" placeholder="min quantity"><input id="meta-min-notional" placeholder="min notional"><input id="meta-maker-fee" placeholder="maker fee bps"><input id="meta-taker-fee" placeholder="taker fee bps"><select id="meta-endpoint"><option value="">any endpoint</option><option value="sandbox">sandbox</option><option value="production">production</option></select><input id="meta-rpm" placeholder="max req/min"><input id="meta-p95" placeholder="p95 ms"><input id="meta-mark" placeholder="mark price"><input id="meta-source" placeholder="manual / fixture / sandbox_probe"><button id="meta-add" type="button">Add/update metadata row</button><button id="meta-refresh" type="button">Refresh metadata</button></div><div id="symbol-metadata-panel" class="grid"></div><div class="toolbar"><button id="conformance-refresh" type="button">Refresh conformance report</button><button id="correlation-refresh" type="button">Refresh audit correlations</button><input id="simulation-run-id" placeholder="auto-trading run id optional"><input id="simulation-slippage" placeholder="slippage bps" value="25"><button id="simulation-run" type="button">Run dry-run simulator</button></div><div id="conformance-panel" class="grid"></div><section id="correlation-panel" class="summary">No audit correlation report yet.</section><section id="simulation-panel" class="summary">No dry-run simulation yet.</section></section><section class="card wide"><h2>Auto-trading safety kernel</h2><p class="muted">State-machine pass for portfolio state, fill reconciliation, exchange precision/min-notional filters, fee attribution, latency/rate-limit budget, drawdown kill-switches, stale-order policy, and paper/manual/live scheduler modes. Live mode still requires MANAX_CRYPTO_ENABLE_AUTOTRADING_LIVE, all direct-live kill switches, and APPLY gates.</p><div class="toolbar"><select id="auto-app"></select><select id="auto-exchange"></select><select id="auto-mode"><option value="paper">paper</option><option value="manual">manual</option><option value="live">live</option></select><select id="auto-endpoint"><option value="sandbox">sandbox</option><option value="production">production</option></select><input id="auto-quote" placeholder="USDT"><input id="auto-order-type" placeholder="market or limit"><input id="auto-idempotency" placeholder="idempotency key optional"><input id="auto-cooldown" placeholder="cooldown seconds" value="60"><input id="auto-reservation-timeout" placeholder="reservation timeout seconds" value="900"><input id="auto-max-run-notional" placeholder="max run notional"><input id="auto-max-portfolio-age" placeholder="max portfolio age seconds" value="900"><label><input id="auto-require-live-models" type="checkbox" checked> require live readiness models</label><input id="auto-max-drawdown" placeholder="max drawdown bps" value="500"><input id="auto-max-notional" placeholder="max order notional"><input id="auto-max-open" placeholder="max open orders" value="5"><input id="auto-stale" placeholder="stale seconds" value="3600"><textarea id="auto-portfolio" rows="4" placeholder='{"equity_baseline":"1000","equity_mark":"1000","balances":[{"asset":"USDT","free":"1000","updated_at":"2026-05-22T00:00:00Z"}]}'></textarea><button id="auto-stamp-portfolio" type="button">Stamp portfolio timestamps</button><span id="auto-notional-guard" class="muted">Manual/live runs require explicit balance or position timestamps and mark_prices or limit prices for buy/swap notional checks; max_open_orders blocks when the cap is already full.</span><textarea id="auto-filters" rows="4" placeholder='[{"symbol":"BTCUSDT","price_decimals":2,"quantity_decimals":6,"min_notional":"5","status":"active"}]'></textarea><textarea id="auto-fees" rows="3" placeholder='[{"provider":"binance","symbol":"BTCUSDT","taker_fee_bps":10,"status":"active"}]'></textarea><textarea id="auto-rate" rows="3" placeholder='[{"provider":"binance","endpoint_mode":"sandbox","max_requests_per_minute":20,"status":"active"}]'></textarea><textarea id="auto-marks" rows="3" placeholder='{"BTC":"65000","BTCUSDT":"65000"}'></textarea><input id="auto-scopes" placeholder="strategy.autotrade,risk.manage,exchange.trade"><label><input id="auto-hard-stop" type="checkbox" checked> hard stop on mismatch</label><label><input id="auto-cancel-stale" type="checkbox"> cancel stale</label><label><input id="auto-allow-concurrent" type="checkbox"> allow concurrent experiment</label><label><input id="auto-execute-live" type="checkbox"> execute live</label><label><input id="auto-submit-live" type="checkbox"> submit live</label><label><input id="auto-terms" type="checkbox"> terms</label><label><input id="auto-confirmed" type="checkbox"> confirmed</label><input id="auto-phrase" placeholder="APPLY"><button id="auto-run" type="button">Run auto-trading kernel</button></div><section id="auto-panel" class="summary">No auto-trading kernel run yet.</section><div id="auto-list" class="grid"></div></section><section class="card wide"><h2>Crypto action planner</h2><p class="muted">Preview buy, sell, swap, transfer/payment, staking, unstaking, and smart-contract calls. Non-dry-run actions require scopes, terms, confirmation, and APPLY. Webhook execution calls only a deployment-owned adapter.</p><div class="toolbar"><select id="action-kind"><option>buy</option><option>sell</option><option>swap</option><option>transfer</option><option>stake</option><option>unstake</option><option>contract_call</option></select><select id="action-executor"><option value="local_outbox">local_outbox</option><option value="webhook">webhook</option></select><select id="action-wallet"></select><select id="action-exchange"></select><input id="action-chain" placeholder="chain"><input id="action-provider" placeholder="provider"><input id="action-asset" placeholder="asset/token"><input id="action-quote" placeholder="quote asset"><input id="action-amount" placeholder="amount"><input id="action-recipient" placeholder="recipient address"><input id="action-contract" placeholder="contract address"><input id="action-method" placeholder="method"><input id="action-scopes" placeholder="granted scopes"><input id="action-endpoint" placeholder="webhook endpoint"><input id="action-auth" placeholder="env:ADAPTER_TOKEN"><label><input id="action-terms" type="checkbox"> terms</label><label><input id="action-confirmed" type="checkbox"> confirmed</label><input id="action-phrase" placeholder="APPLY"><button id="action-preview" type="button">Preview</button><button id="action-apply" type="button">Apply</button></div><section id="action-preview-panel" class="summary">No crypto operation preview yet.</section><div id="action-list" class="grid"></div></section><section class="card wide"><h2>Candlestick-style forecast diagnostics</h2><p class="muted">This deterministic mini-chart uses available crypto forecast confidence/probability records as a visual diagnostic. It is not a price chart and not a trading signal.</p><svg id="crypto-candles" viewBox="0 0 900 220" role="img" aria-label="Crypto forecast diagnostics"></svg></section><section class="card wide"><h2>Calibration report</h2><p class="muted">Brier score, expected calibration error, and reliability buckets are computed from operator-labeled historical outcomes. Empty reports mean the corpus is not large enough yet.</p><div id="crypto-calibration" class="grid"></div><details><summary>Raw calibration report</summary><pre id="crypto-calibration-raw">Loading...</pre></details></section><section class="card wide"><h2>Crypto forecasts</h2><div id="crypto-list" class="grid"></div></section><details><summary>Raw crypto payloads</summary><pre id="crypto-raw">Loading...</pre></details></main></body></html>`

// cryptoPageJS contains the browser-side renderer for crypto-specific forecasts and guarded operations.
const cryptoPageJS = `(function(){
let cryptoState={wallets:[],exchange_accounts:[],connectors:[],actions:[],policy:{},allowlists:[],risk_limits:[],implementation_specs:[],connector_readiness:[],provider_execution_profiles:[],strategies:[],strategy_applications:[],exchange_order_intents:[],secret_hygiene:null,strategy_governance:null,auto_trading_runs:[],portfolio_states:[],auto_trading_policy:{},symbol_metadata:[],conformance:null,audit_correlations:null};
function esc(s){return String(s==null?'':s).replace(/[&<>"']/g,function(c){return {'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]})}
function card(title,body){return '<article class="tile"><strong>'+esc(title)+'</strong><span>'+body+'</span></article>'}
function confidence(v){if(v==null)return 'unknown';const n=Number(v);if(!Number.isFinite(n))return 'unknown';if(n>=0.8)return 'very high';if(n>=0.65)return 'high';if(n>=0.45)return 'medium';return 'low'}
function probability(v){if(v==null)return '-';const n=Number(v);return Number.isFinite(n)?Math.round(n*1000)/10+'%':esc(v)}
function csv(id){return String(document.getElementById(id).value||'').split(',').map(s=>s.trim()).filter(Boolean)}
async function jsonFetch(url,opt){const r=await fetch(url,opt||{});const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}
function renderOverview(j){const s=j.summary||{};const bySource=s.by_source||{};const sources=Object.keys(bySource).sort().map(k=>esc(k)+': '+esc(bySource[k])).join('<br>')||'No crypto sources yet.';document.getElementById('crypto-overview').innerHTML=card('Forecasts',esc(s.total||0))+card('Active / watching',esc(s.active_or_watching||0))+card('Wallets',esc(cryptoState.wallets.length))+card('Exchange connectors',esc(cryptoState.exchange_accounts.length))+card('Sources',sources)}
function sourceList(f){return (f.sources||[]).map(function(s){return '<li>'+esc(s.label||'source')+(s.url?' - <a href="'+esc(s.url)+'" rel="noreferrer" target="_blank">open</a>':'')+'<br><small>'+esc(s.note||'')+'</small></li>'}).join('')||'<li>No explicit source records.</li>'}
function renderForecasts(j){const insights=j.forecast_insights||{};const rows=j.forecasts||[];document.getElementById('crypto-list').innerHTML=rows.map(function(f){const i=insights[f.id]||{};return '<article class="tile"><strong>'+esc(f.topic||f.subject||f.id)+'</strong><span>Source: '+esc(f.source_kind||'manual')+'<br>Subject: '+esc(f.subject||'')+'<br>State: '+esc(f.state||'watching')+'<br>Confidence: '+esc(f.confidence)+' ('+esc(i.confidence_band||confidence(f.confidence))+')<br>Probability: '+probability(f.probability)+'<br>Evidence: '+esc(i.evidence_grade||'unknown')+'; Review: '+esc(i.review_label||'ok')+'<br>Signals: '+esc((f.signals||[]).join(', ')||'none')+'</span><p>'+esc(f.rationale||'No rationale recorded.')</p><details><summary>Argumentation, sources, provenance</summary><ul>'+sourceList(f)+'</ul><pre>'+esc(JSON.stringify({origin:f.origin,source_kind:f.source_kind,subject:f.subject,dedupe_key:f.dedupe_key,evidence_fingerprint:f.evidence_fingerprint,last_observed_at:f.last_observed_at,next_review_at:f.next_review_at,signals:f.signals,diagnostics:i},null,2))+'</pre></details></article>'}).join('')||'<p class="muted">No crypto-specific forecasts yet. Add watches in the Forecasts page or run ingestion after configuring crypto sources.</p>';renderCandles(rows)}
function renderCandles(rows){const svg=document.getElementById('crypto-candles');if(!svg)return;const data=(rows||[]).slice(0,24);if(!data.length){svg.innerHTML='<text x="20" y="110" fill="currentColor">No crypto forecast diagnostics yet.</text>';return}let out='<line x1="30" y1="190" x2="870" y2="190" stroke="currentColor" opacity="0.3"/>';data.forEach((f,i)=>{const x=50+i*34;const p=Number(f.probability||f.confidence||0.5);const c=Number(f.confidence||0.5);const high=190-Math.max(0.05,Math.min(0.95,Math.max(p,c)))*160;const low=190-Math.max(0.05,Math.min(0.95,Math.min(p,c)))*160;const open=190-Math.max(0.05,Math.min(0.95,c))*160;const close=190-Math.max(0.05,Math.min(0.95,p))*160;const y=Math.min(open,close);const h=Math.max(4,Math.abs(open-close));out+='<line x1="'+x+'" x2="'+x+'" y1="'+high+'" y2="'+low+'" stroke="currentColor"/><rect x="'+(x-8)+'" y="'+y+'" width="16" height="'+h+'" fill="none" stroke="currentColor"/><title>'+esc(f.topic||f.subject||f.id)+'</title>'});svg.innerHTML=out}
function renderWallets(){const sel=document.getElementById('action-wallet');sel.innerHTML='<option value="">wallet...</option>'+cryptoState.wallets.map(w=>'<option value="'+esc(w.id)+'">'+esc((w.label||w.address)+' / '+w.chain)+'</option>').join('');document.getElementById('wallet-list').innerHTML=cryptoState.wallets.map(w=>'<article class="tile"><strong>'+esc(w.label||w.id)+'</strong><span>'+esc(w.kind)+' / '+esc(w.chain)+'<br>'+esc(w.address)+'<br>Status: '+esc(w.status)+'<br>Control: '+esc(w.agent_control)+'<br>Secret ref: '+esc(w.secret_reference||'-')+'</span><button data-wallet-delete="'+esc(w.id)+'" type="button">Delete</button></article>').join('')||'<p class="muted">No wallets registered.</p>';document.querySelectorAll('[data-wallet-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/wallets?id='+encodeURIComponent(b.dataset.walletDelete),{method:'DELETE'});await loadOperations()})}
function renderExchanges(){const provider=document.getElementById('exchange-provider');provider.innerHTML=cryptoState.connectors.map(c=>'<option value="'+esc(c.provider)+'">'+esc(c.display_name)+'</option>').join('');const metaProvider=document.getElementById('meta-provider');if(metaProvider)metaProvider.innerHTML=provider.innerHTML;const sel=document.getElementById('action-exchange');sel.innerHTML='<option value="">exchange...</option>'+cryptoState.exchange_accounts.map(a=>'<option value="'+esc(a.id)+'">'+esc((a.label||a.provider)+' / '+a.provider)+'</option>').join('');const liveSel=document.getElementById('live-exchange');if(liveSel)liveSel.innerHTML=sel.innerHTML;const orderSel=document.getElementById('order-intent-exchange');if(orderSel)orderSel.innerHTML=sel.innerHTML;const liveOrderSel=document.getElementById('live-order-exchange');if(liveOrderSel)liveOrderSel.innerHTML=sel.innerHTML;document.getElementById('connector-list').innerHTML=cryptoState.connectors.map(c=>'<article class="tile"><strong>'+esc(c.display_name)+'</strong><span>Provider: '+esc(c.provider)+'<br>Capabilities: '+esc((c.capabilities||[]).join(', '))+'<br>Secret refs: '+esc((c.required_secret_refs||[]).join(', '))+'<br>Live direct adapter: '+esc(c.live_adapter)+'</span></article>').join('');document.getElementById('exchange-list').innerHTML=cryptoState.exchange_accounts.map(a=>'<article class="tile"><strong>'+esc(a.label||a.provider)+'</strong><span>'+esc(a.provider)+'<br>Permissions: '+esc((a.permissions||[]).join(', '))+'<br>Terms: '+esc(a.terms_accepted)+'<br>Status: '+esc(a.status)+'<br>Key ref: '+esc(a.api_key_reference||'-')+'</span><button data-exchange-delete="'+esc(a.id)+'" type="button">Delete</button></article>').join('')||'<p class="muted">No exchange connectors registered.</p>';document.querySelectorAll('[data-exchange-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/exchanges?id='+encodeURIComponent(b.dataset.exchangeDelete),{method:'DELETE'});await loadOperations()})}
function renderActions(){document.getElementById('action-list').innerHTML=cryptoState.actions.map(a=>'<article class="tile"><strong>'+esc(a.payload&&a.payload.kind||a.id)+'</strong><span>Status: '+esc(a.status)+'<br>Executor: '+esc(a.payload&&a.payload.executor)+'<br>Asset: '+esc(a.payload&&a.payload.asset)+' '+esc(a.payload&&a.payload.amount)+'<br>Digest: '+esc(a.payload&&a.payload.payload_digest_sha256)+'<br>Dispatch: '+esc(a.dispatch_status||'-')+'</span><details><summary>Audit preview</summary><pre>'+esc(JSON.stringify(a.preview,null,2))+'</pre></details></article>').join('')||'<p class="muted">No crypto actions recorded.</p>'}
function renderConnectorMatrix(){const box=document.getElementById('connector-matrix');if(!box)return;box.innerHTML=cryptoState.implementation_specs.map(s=>'<article class="tile"><strong>'+esc(s.display_name||s.provider)+'</strong><span>Provider: '+esc(s.provider)+'<br>Status: '+esc(s.live_adapter_status)+'<br>Credentials: '+esc((s.credential_references||[]).join(', '))+'<br>Actions: '+esc((s.supported_actions||[]).join(', '))+'<br>Endpoints: '+esc((s.endpoints||[]).map(e=>e.capability).join(', '))+'</span><details><summary>Adapter contract</summary><pre>'+esc(JSON.stringify(s,null,2))+'</pre></details></article>').join('')||'<p class="muted">No connector specs.</p>';const ready=document.getElementById('connector-readiness');if(ready)ready.textContent=JSON.stringify(cryptoState.connector_readiness||[],null,2)}
function renderAllowlists(){const box=document.getElementById('allow-list');if(!box)return;box.innerHTML=cryptoState.allowlists.map(x=>'<article class="tile"><strong>'+esc(x.label||x.kind||x.id)+'</strong><span>Kind: '+esc(x.kind)+'<br>Provider: '+esc(x.provider||'-')+'<br>Chain: '+esc(x.chain||'-')+'<br>Address: '+esc(x.address||'-')+'<br>Asset: '+esc(x.asset||'-')+'<br>Actions: '+esc((x.operation_kinds||[]).join(', ')||'-')+'<br>Status: '+esc(x.status)+'</span><button data-allow-delete="'+esc(x.id)+'" type="button">Delete</button></article>').join('')||'<p class="muted">No allowlist entries.</p>';document.querySelectorAll('[data-allow-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/allowlists?id='+encodeURIComponent(b.dataset.allowDelete),{method:'DELETE'});await loadOperations()})}
function renderRiskLimits(){const box=document.getElementById('risk-list');if(!box)return;box.innerHTML=cryptoState.risk_limits.map(x=>'<article class="tile"><strong>'+esc(x.label||x.action_kind||x.id)+'</strong><span>Action: '+esc(x.action_kind||'any')+'<br>Provider: '+esc(x.provider||'-')+'<br>Chain: '+esc(x.chain||'-')+'<br>Asset: '+esc(x.asset||'-')+'<br>Max amount: '+esc(x.max_amount||'-')+'<br>Max slippage: '+esc(x.max_slippage_bps||'-')+' bps<br>Status: '+esc(x.status)+'</span><button data-risk-delete="'+esc(x.id)+'" type="button">Delete</button></article>').join('')||'<p class="muted">No risk limits.</p>';document.querySelectorAll('[data-risk-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/risk-limits?id='+encodeURIComponent(b.dataset.riskDelete),{method:'DELETE'});await loadOperations()})}
function renderSecrets(){const box=document.getElementById('secret-inventory');if(!box)return;box.innerHTML=(cryptoState.secret_inventory||[]).map(x=>'<article class="tile"><strong>'+esc(x.label||x.reference)+'</strong><span>Ref: '+esc(x.reference)+'<br>Source: '+esc(x.source)+' Kind: '+esc(x.kind||'-')+'<br>Provider: '+esc(x.provider||'-')+' Chain: '+esc(x.chain||'-')+'<br>Address: '+esc(x.address||'-')+'<br>Status: '+esc(x.status)+' Present: '+esc(x.present)+'<br>Bound to: '+esc((x.bound_to||[]).join(', ')||'-')+'</span><button data-secret-delete="'+esc(x.reference)+'" type="button">Delete vault secret</button></article>').join('')||'<p class="muted">No env: or vault: secret references yet.</p>';document.querySelectorAll('[data-secret-delete]').forEach(b=>b.onclick=async()=>{if(!b.dataset.secretDelete.startsWith('vault:'))return;await jsonFetch('/manax/api/crypto/secrets?id='+encodeURIComponent(b.dataset.secretDelete),{method:'DELETE'});await loadOperations()});renderSecretHygiene()}
function renderStrategyEvents(){const box=document.getElementById('strategy-execution-reports');if(!box)return;box.innerHTML=(cryptoState.strategy_execution_reports||[]).map(r=>'<article class="tile"><strong>'+esc(r.application_id||'application')+'</strong><span>Events: '+esc(r.event_count)+'<br>Approx PnL delta: '+esc(r.approximate_pnl_delta)+'<br>Status: '+esc(JSON.stringify(r.by_status||{}))+'<br>Actions: '+esc(JSON.stringify(r.by_action||{}))+'</span><details><summary>Execution events</summary><pre>'+esc(JSON.stringify(r.events||[],null,2))+'</pre></details></article>').join('')||'<p class="muted">No strategy execution events recorded.</p>'}
function renderStrategies(){const applySel=document.getElementById('strategy-apply-id');if(applySel)applySel.innerHTML='<option value="">strategy...</option>'+cryptoState.strategies.map(s=>'<option value="'+esc(s.id)+'">'+esc((s.name||s.id)+' / '+s.kind)+'</option>').join('');const autoApp=document.getElementById('auto-app');if(autoApp)autoApp.innerHTML='<option value="">strategy application...</option>'+cryptoState.strategy_applications.map(a=>'<option value="'+esc(a.id)+'">'+esc((a.preview&&a.preview.strategy_name||a.id)+' / '+(a.preview&&a.preview.mode||''))+'</option>').join('');const applyEx=document.getElementById('strategy-apply-exchange');if(applyEx)applyEx.innerHTML='<option value="">exchange...</option>'+cryptoState.exchange_accounts.map(a=>'<option value="'+esc(a.id)+'">'+esc((a.label||a.provider)+' / '+a.provider)+'</option>').join('');const autoEx=document.getElementById('auto-exchange');if(autoEx)autoEx.innerHTML='<option value="">exchange...</option>'+cryptoState.exchange_accounts.map(a=>'<option value="'+esc(a.id)+'">'+esc((a.label||a.provider)+' / '+a.provider)+'</option>').join('');const applyWallet=document.getElementById('strategy-apply-wallet');if(applyWallet)applyWallet.innerHTML='<option value="">wallet...</option>'+cryptoState.wallets.map(w=>'<option value="'+esc(w.id)+'">'+esc((w.label||w.address)+' / '+w.chain)+'</option>').join('');document.getElementById('strategy-list').innerHTML=cryptoState.strategies.map(s=>'<article class="tile"><strong>'+esc(s.name||s.id)+'</strong><span>'+esc(s.kind)+' / '+esc(s.status)+'<br>Progress: '+esc(s.progress_percent)+'%<br>Confidence: '+esc(s.confidence)+'<br>Assets: '+esc((s.assets||[]).join(', '))+'<br>Risk: '+esc(s.risk_profile)+'</span><p>'+esc(s.description||'')+'</p><details><summary>Evidence, rules, readiness</summary><pre>'+esc(JSON.stringify({evidence:s.evidence,rules:s.rules,pump_premise_signals:s.pump_premise_signals,readiness_findings:s.readiness_findings},null,2))+'</pre></details><button data-strategy-delete="'+esc(s.id)+'" type="button">Delete saved copy</button></article>').join('')||'<p class="muted">No strategies available.</p>';document.querySelectorAll('[data-strategy-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/strategies?id='+encodeURIComponent(b.dataset.strategyDelete),{method:'DELETE'});await loadOperations()});document.getElementById('strategy-application-list').innerHTML=cryptoState.strategy_applications.map(a=>'<article class="tile"><strong>'+esc(a.preview&&a.preview.strategy_name||a.id)+'</strong><span>Status: '+esc(a.status)+'<br>Mode: '+esc(a.preview&&a.preview.mode)+'<br>Assets: '+esc(a.preview&&a.preview.assets&&a.preview.assets.join(', '))+'<br>PnL: '+esc(a.preview&&a.preview.simulated_pnl&&JSON.stringify(a.preview.simulated_pnl))+'</span><details><summary>Application preview</summary><pre>'+esc(JSON.stringify(a.preview,null,2))+'</pre></details></article>').join('')||'<p class="muted">No strategy applications recorded.</p>'}
function buildStrategyApplication(dry){return {strategy_id:document.getElementById('strategy-apply-id').value,mode:document.getElementById('strategy-apply-mode').value,assets:csv('strategy-apply-assets'),providers:csv('strategy-apply-providers'),exchange_account_ids:[document.getElementById('strategy-apply-exchange').value].filter(Boolean),wallet_ids:[document.getElementById('strategy-apply-wallet').value].filter(Boolean),max_allocation:document.getElementById('strategy-apply-max').value,pamm_coefficient:document.getElementById('strategy-apply-pamm').value,lamm_coefficient:document.getElementById('strategy-apply-lamm').value,granted_scopes:csv('strategy-apply-scopes'),endpoint:document.getElementById('strategy-apply-endpoint').value,auth_reference:document.getElementById('strategy-apply-auth').value,terms_accepted:document.getElementById('strategy-apply-terms').checked,confirmed:document.getElementById('strategy-apply-confirmed').checked,confirmation_phrase:document.getElementById('strategy-apply-phrase').value,dry_run:dry,actor:'crypto_pwa'}}
function renderStrategyPreview(j){document.getElementById('strategy-preview-panel').innerHTML='<pre>'+esc(JSON.stringify(j,null,2))+'</pre>'}
function renderActionPreview(j){const r=j.crypto_action||{};const p=r.preview||{};const findings=(p.findings||[]).map(f=>'<li>'+esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)+'</li>').join('')||'<li>No findings.</li>';const diffs=(p.field_diffs||[]).map(d=>'<tr><td>'+esc(d.field)+'</td><td>'+esc(d.requested)+'</td><td>'+esc(d.normalized)+'</td><td>'+esc(d.changed)+'</td></tr>').join('');document.getElementById('action-preview-panel').innerHTML='<strong>Allowed: '+esc(p.allowed)+'</strong><br>Will persist: '+esc(p.will_persist)+'; external dispatch: '+esc(p.will_external_dispatch)+'<br>Digest: '+esc(p.payload_digest_sha256||'')+'<ul>'+findings+'</ul><table><thead><tr><th>Field</th><th>Requested</th><th>Normalized</th><th>Changed</th></tr></thead><tbody>'+diffs+'</tbody></table><details open><summary>Payload</summary><pre>'+esc(JSON.stringify(r.payload||{},null,2))+'</pre></details>'}

function renderSecretHygiene(){const box=document.getElementById('secret-hygiene-panel');if(!box)return;const r=cryptoState.secret_hygiene||{};const findings=(r.findings||[]).map(f=>card((f.severity||'info')+' / '+(f.code||'finding'),esc(f.message||'')+'<br><span class="muted">'+esc((f.references||[]).join(', ')||'-')+'</span>')).join('');box.innerHTML=card('Vault secrets',esc(r.vault_secrets||0))+card('Env references',esc(r.environment_references||0))+card('Missing references',esc(r.missing_references||0))+card('Managed wallets',esc(r.managed_wallets||0))+card('Managed exchanges',esc(r.managed_exchanges||0))+(findings||card('Findings','No findings yet.'))}
function renderStrategyGovernance(){const box=document.getElementById('strategy-governance-panel');if(!box)return;const r=cryptoState.strategy_governance||{};box.innerHTML=card('Strategies',esc(r.strategy_count||0))+card('Applications',esc(r.application_count||0))+card('Events',esc(r.event_count||0))+card('Findings',(r.findings||[]).map(f=>esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)).join('<br>')||'No findings.')+'<details><summary>Raw governance report</summary><pre>'+esc(JSON.stringify(r,null,2))+'</pre></details>'}
function renderLivePreflight(j){const r=j.live_preflight_report||{};document.getElementById('live-preflight-panel').innerHTML=card('Allowed',esc(r.allowed))+card('Direct live enabled',esc(r.direct_live_enabled))+card('Digest',esc(r.payload_digest_sha256||'-'))+card('Findings',(r.findings||[]).map(f=>esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)).join('<br>')||'No findings.')+'<details><summary>Raw preflight</summary><pre>'+esc(JSON.stringify(r,null,2))+'</pre></details>'}
function renderLiveOrders(j){const result=(j&&j.live_exchange_order_execution)||null;const panel=document.getElementById('live-order-panel');if(panel&&result){panel.innerHTML=card('Allowed',esc(result.allowed))+card('Submitted',esc(result.submitted))+card('Provider',esc(result.provider||'-'))+card('Endpoint',esc(result.endpoint_mode||'-'))+card('Findings',(result.findings||[]).map(f=>esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)).join('<br>')||'No findings.')+(result.record?card('Execution record',esc(result.record.id||'-')+'<br>external: '+esc(result.record.external_reference||'-')):'')+'<details open><summary>Raw live execution</summary><pre>'+esc(JSON.stringify(result,null,2))+'</pre></details>'}const list=document.getElementById('live-order-list');if(list)list.innerHTML=(cryptoState.live_exchange_order_executions||[]).map(r=>card((r.status||'live')+' / '+(r.id||''),esc(r.provider||'-')+' '+esc(r.side||'-')+' '+esc(r.symbol||'-')+' amount '+esc(r.amount||'-')+'<br>endpoint: '+esc(r.endpoint_mode||'-')+'<br>HTTP: '+esc(r.http_status_code||'-')+'<br>external: '+esc(r.external_reference||'-')+'<br><span class="muted">'+esc(r.payload_digest_sha256||'-')+'</span>')).join('')||card('Live execution ledger','No direct live order execution records.')}
function renderOrderIntents(j){const report=(j&&j.exchange_order_intent_report)||null;const record=(j&&j.exchange_order_intent)||null;const panel=document.getElementById('order-intent-panel');if(panel&&report){panel.innerHTML=card('Allowed',esc(report.allowed))+card('Will persist',esc(report.will_persist))+card('Provider',esc(report.provider||'-'))+card('Digest',esc(report.payload_digest_sha256||'-'))+card('Findings',(report.findings||[]).map(f=>esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)).join('<br>')||'No findings.')+(record?card('Record',esc(record.id||'-')):'')+'<details open><summary>Raw order-intent report</summary><pre>'+esc(JSON.stringify(report,null,2))+'</pre></details>'}const gov=cryptoState.exchange_order_intent_governance||{};const gp=document.getElementById('order-intent-governance-panel');if(gp)gp.innerHTML=card('Intent governance','Total '+esc(gov.total||0)+'<br>Stale prepared '+esc(gov.stale_prepared||0))+card('Status',Object.entries(gov.by_status||{}).map(([k,v])=>esc(k)+': '+esc(v)).join('<br>')||'none')+card('Findings',(gov.findings||[]).map(f=>esc(f.severity)+' / '+esc(f.code)+': '+esc(f.message)).join('<br>')||'No findings.');const list=document.getElementById('order-intent-list');if(list)list.innerHTML=(cryptoState.exchange_order_intents||[]).map(r=>card((r.status||'intent')+' / '+(r.id||''),esc((r.report&&r.report.provider)||'-')+' '+esc((r.report&&r.report.side)||'-')+' '+esc((r.report&&r.report.symbol)||'-')+' amount '+esc((r.report&&r.report.amount)||'-')+'<br>external: '+esc(r.external_reference||'-')+'<br>reason: '+esc(r.status_reason||'-')+'<br><button data-order-intent-id="'+esc(r.id||'')+'">Use id</button><br><span class="muted">'+esc((r.report&&r.report.payload_digest_sha256)||'-')+'</span>')).join('')||card('Prepared intents','No prepared exchange order intents.');document.querySelectorAll('button[data-order-intent-id]').forEach(b=>b.onclick=()=>{document.getElementById('order-intent-status-id').value=b.dataset.orderIntentId||''});const profiles=document.getElementById('provider-execution-profiles');if(profiles)profiles.textContent=JSON.stringify(cryptoState.provider_execution_profiles||[],null,2)}
function buildOrderIntent(dry){return {exchange_account_id:document.getElementById('order-intent-exchange').value,action_kind:document.getElementById('order-intent-side').value,side:document.getElementById('order-intent-side').value,symbol:document.getElementById('order-intent-symbol').value,base_asset:document.getElementById('order-intent-base').value,quote_asset:document.getElementById('order-intent-quote').value,amount:document.getElementById('order-intent-amount').value,order_type:document.getElementById('order-intent-type').value,limit_price:document.getElementById('order-intent-price').value,max_slippage_bps:Number(document.getElementById('order-intent-slippage').value||0),time_in_force:document.getElementById('order-intent-tif').value,client_order_id:document.getElementById('order-intent-client-id').value,granted_scopes:csv('order-intent-scopes'),terms_accepted:document.getElementById('order-intent-terms').checked,confirmed:document.getElementById('order-intent-confirmed').checked,confirmation_phrase:document.getElementById('order-intent-phrase').value,dry_run:dry,actor:'crypto_pwa'}}
async function postOrderIntent(dry){const r=await fetch('/manax/api/crypto/order-intents',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildOrderIntent(dry))});const j=await r.json().catch(()=>({}));renderOrderIntents(j);if(!r.ok)throw new Error(JSON.stringify(j));return j}
async function updateOrderIntentStatus(){const body={id:document.getElementById('order-intent-status-id').value,status:document.getElementById('order-intent-status').value,external_reference:document.getElementById('order-intent-external-ref').value,reason:document.getElementById('order-intent-status-reason').value,confirmed:document.getElementById('order-intent-status-confirmed').checked,confirmation_phrase:document.getElementById('order-intent-status-phrase').value,actor:'crypto_pwa'};const r=await fetch('/manax/api/crypto/order-intents',{method:'PATCH',headers:{'Content-Type':'application/json'},body:JSON.stringify(body)});const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}
async function deleteOrderIntent(){const id=document.getElementById('order-intent-status-id').value.trim();if(!id)throw new Error('order intent id required');const r=await fetch('/manax/api/crypto/order-intents?id='+encodeURIComponent(id),{method:'DELETE'});const j=await r.json().catch(()=>({}));if(!r.ok)throw new Error(JSON.stringify(j));return j}
async function refreshSecretHygiene(){const j=await jsonFetch('/manax/api/crypto/secret-hygiene');cryptoState.secret_hygiene=j.secret_hygiene_report||{};renderSecretHygiene()}
async function refreshStrategyGovernance(){const j=await jsonFetch('/manax/api/crypto/strategy-governance');cryptoState.strategy_governance=j.strategy_governance_report||{};renderStrategyGovernance()}
function buildLivePreflight(){return {exchange_account_id:document.getElementById('live-exchange').value,action_kind:document.getElementById('live-action').value,symbol:document.getElementById('live-symbol').value,asset:document.getElementById('live-asset').value,quote_asset:document.getElementById('live-quote').value,amount:document.getElementById('live-amount').value,order_type:document.getElementById('live-order-type').value,limit_price:document.getElementById('live-limit-price').value,slippage_bps:Number(document.getElementById('live-slippage').value||0),client_order_id:document.getElementById('live-client-order').value,granted_scopes:csv('live-scopes'),terms_accepted:document.getElementById('live-terms').checked,confirmed:document.getElementById('live-confirmed').checked,confirmation_phrase:document.getElementById('live-phrase').value}}
function buildLiveOrder(){return {exchange_order_intent_id:document.getElementById('live-order-intent-id').value,exchange_account_id:document.getElementById('live-order-exchange').value,endpoint_mode:document.getElementById('live-order-endpoint').value,action_kind:document.getElementById('live-order-side').value,side:document.getElementById('live-order-side').value,symbol:document.getElementById('live-order-symbol').value,base_asset:document.getElementById('live-order-base').value,quote_asset:document.getElementById('live-order-quote').value,amount:document.getElementById('live-order-amount').value,order_type:document.getElementById('live-order-type').value,limit_price:document.getElementById('live-order-price').value,time_in_force:document.getElementById('live-order-tif').value,client_order_id:document.getElementById('live-order-client-id').value,provider_account_id:document.getElementById('live-provider-account-id').value,granted_scopes:csv('live-order-scopes'),terms_accepted:document.getElementById('live-order-terms').checked,confirmed:document.getElementById('live-order-confirmed').checked,confirmation_phrase:document.getElementById('live-order-phrase').value,submit:document.getElementById('live-order-submit').checked,actor:'crypto_pwa'}}
function buildLiveReconciliation(){const action=document.getElementById('live-reconcile-action').value;const body={execution_id:document.getElementById('live-reconcile-execution-id').value,action:action,external_reference:document.getElementById('live-reconcile-external-ref').value,client_order_id:document.getElementById('live-reconcile-client-id').value,granted_scopes:csv('live-reconcile-scopes'),terms_accepted:document.getElementById('live-reconcile-terms').checked,confirmed:document.getElementById('live-reconcile-confirmed').checked,confirmation_phrase:document.getElementById('live-reconcile-phrase').value,submit:document.getElementById('live-reconcile-submit').checked,actor:'crypto_pwa'};if(action==='replace')body.replacement_order=buildLiveOrder();return body}
function renderLiveReconciliations(j){if(j&&j.live_exchange_order_reconciliation){document.getElementById('live-reconcile-panel').innerHTML='<pre>'+esc(JSON.stringify(j.live_exchange_order_reconciliation,null,2))+'</pre>'}const rows=(j&&j.live_exchange_order_reconciliations)||cryptoState.live_exchange_order_reconciliations||[];const el=document.getElementById('live-reconcile-list');if(!el)return;el.innerHTML=rows.slice(0,40).map(r=>'<article class="card"><b>'+esc(r.action||'')+' '+esc(r.status||'')+'</b><p class="muted">'+esc(r.provider||'')+' '+esc(r.symbol||'')+' state='+esc((r.status_snapshot&&r.status_snapshot.state)||'')+'</p><p><code>'+esc(r.id||'')+'</code></p><p>order: '+esc(r.external_reference||'')+' client: '+esc(r.client_order_id||'')+'</p></article>').join('')||'<p class="muted">No reconciliation records yet.</p>'}
function buildAction(dry){return {kind:document.getElementById('action-kind').value,executor:document.getElementById('action-executor').value,wallet_id:document.getElementById('action-wallet').value,exchange_account_id:document.getElementById('action-exchange').value,chain:document.getElementById('action-chain').value,provider:document.getElementById('action-provider').value,asset:document.getElementById('action-asset').value,quote_asset:document.getElementById('action-quote').value,amount:document.getElementById('action-amount').value,recipient_address:document.getElementById('action-recipient').value,contract_address:document.getElementById('action-contract').value,method:document.getElementById('action-method').value,granted_scopes:csv('action-scopes'),endpoint:document.getElementById('action-endpoint').value,auth_reference:document.getElementById('action-auth').value,terms_accepted:document.getElementById('action-terms').checked,confirmed:document.getElementById('action-confirmed').checked,confirmation_phrase:document.getElementById('action-phrase').value,dry_run:dry,actor:'manax_crypto_ui'}}
function renderCalibration(j){const report=j.calibration_report||{};document.getElementById('crypto-calibration-raw').textContent=JSON.stringify(report,null,2);const buckets=(report.buckets||[]).map(b=>'['+Math.round((b.lower_bound||0)*100)+'-'+Math.round((b.upper_bound||0)*100)+'%]: n='+esc(b.sample_count)+' pred='+probability(b.predicted_mean)+' obs='+probability(b.observed_frequency)+' gap='+probability(b.absolute_gap)).join('<br>')||'No non-empty buckets.';document.getElementById('crypto-calibration').innerHTML=card('Outcome labels',esc(report.total||0))+card('Brier score',esc(report.brier_score==null?'-':Number(report.brier_score).toFixed(4)))+card('ECE',esc(report.expected_calibration_error==null?'-':Number(report.expected_calibration_error).toFixed(4)))+card('Reliability buckets',buckets)}
async function loadCalibration(){try{const r=await fetch('/manax/api/forecasting/outcomes');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));renderCalibration(j)}catch(e){document.getElementById('crypto-calibration').innerHTML=card('Calibration unavailable',esc(e))}}

function parseJSONBox(id,fallback){const raw=String(document.getElementById(id).value||'').trim();if(!raw)return fallback;try{return JSON.parse(raw)}catch(e){throw new Error(id+': '+e.message)}}
function stampPortfolioTimestamps(){const box=document.getElementById('auto-portfolio');const portfolio=parseJSONBox('auto-portfolio',{});const now=new Date().toISOString();(portfolio.balances||[]).forEach(x=>{if(!x.updated_at)x.updated_at=now});(portfolio.positions||[]).forEach(x=>{if(!x.updated_at)x.updated_at=now});box.value=JSON.stringify(portfolio,null,2)}
function buildAutoTradingKernel(){const portfolio=parseJSONBox('auto-portfolio',{});return {strategy_application_id:document.getElementById('auto-app').value,exchange_account_id:document.getElementById('auto-exchange').value,mode:document.getElementById('auto-mode').value,endpoint_mode:document.getElementById('auto-endpoint').value,idempotency_key:document.getElementById('auto-idempotency').value,run_cooldown_seconds:Number(document.getElementById('auto-cooldown').value||60),reservation_timeout_seconds:Number(document.getElementById('auto-reservation-timeout').value||900),allow_concurrent:document.getElementById('auto-allow-concurrent').checked,quote_asset:document.getElementById('auto-quote').value||'USDT',order_type:document.getElementById('auto-order-type').value||'market',max_drawdown_bps:Number(document.getElementById('auto-max-drawdown').value||500),max_order_notional:document.getElementById('auto-max-notional').value,max_run_notional:document.getElementById('auto-max-run-notional').value,max_portfolio_age_seconds:Number(document.getElementById('auto-max-portfolio-age').value||900),require_live_readiness_models:document.getElementById('auto-require-live-models').checked,max_open_orders:Number(document.getElementById('auto-max-open').value||5),stale_order_max_age_seconds:Number(document.getElementById('auto-stale').value||3600),hard_stop_on_reconciliation_mismatch:document.getElementById('auto-hard-stop').checked,cancel_stale_orders:document.getElementById('auto-cancel-stale').checked,execute_live:document.getElementById('auto-execute-live').checked,submit_live:document.getElementById('auto-submit-live').checked,portfolio_state:portfolio,precision_filters:parseJSONBox('auto-filters',[]),fee_models:parseJSONBox('auto-fees',[]),latency_rate_limits:parseJSONBox('auto-rate',[]),mark_prices:parseJSONBox('auto-marks',{}),granted_scopes:csv('auto-scopes'),terms_accepted:document.getElementById('auto-terms').checked,confirmed:document.getElementById('auto-confirmed').checked,confirmation_phrase:document.getElementById('auto-phrase').value,actor:'crypto_pwa',note:'Auto-trading kernel run from WebUI'}}
function renderAutoTrading(j){if(j&&j.auto_trading_kernel){document.getElementById('auto-panel').innerHTML='<pre>'+esc(JSON.stringify(j.auto_trading_kernel,null,2))+'</pre>'}const rows=(j&&j.auto_trading_runs)||cryptoState.auto_trading_runs||[];const el=document.getElementById('auto-list');if(!el)return;el.innerHTML=rows.slice(0,30).map(r=>'<article class="tile"><strong>'+esc(r.mode)+' '+esc(r.status)+'</strong><span>Run: '+esc(r.id)+'<br>Idempotency: '+esc(r.idempotency_key||'')+'<br>Reservation: '+esc(r.reservation_key||'')+'<br>Provider: '+esc(r.provider||'')+'<br>Application: '+esc(r.strategy_application_id||'')+'<br>Drawdown: '+esc(r.portfolio_state&&r.portfolio_state.drawdown_bps||0)+' bps<br>Decisions: '+esc((r.decisions||[]).length)+'</span><details><summary>Run details</summary><pre>'+esc(JSON.stringify(r,null,2))+'</pre></details></article>').join('')||'<p class="muted">No auto-trading kernel runs yet.</p>'}

function renderLayer91Panels(){const meta=document.getElementById('symbol-metadata-panel');if(meta)meta.innerHTML=(cryptoState.symbol_metadata||[]).slice(0,80).map(r=>'<article class="tile"><strong>'+esc(r.provider)+' '+esc(r.symbol)+'</strong><span>Base/quote: '+esc(r.base_asset||'-')+'/'+esc(r.quote_asset||'-')+'<br>Precision: p'+esc(r.price_decimals||0)+' q'+esc(r.quantity_decimals||0)+'<br>Min: qty '+esc(r.min_quantity||'-')+' notional '+esc(r.min_notional||'-')+'<br>Fees: maker '+esc(r.maker_fee_bps||0)+' bps / taker '+esc(r.taker_fee_bps||0)+' bps<br>Endpoint: '+esc(r.endpoint_mode||'any')+'; RPM: '+esc(r.max_requests_per_minute||0)+'; Mark: '+esc(r.mark_price||'-')+'<br>Status: '+esc(r.status)+'; Expires: '+esc(r.expires_at||'-')+'</span><button data-meta-delete="'+esc(r.id)+'" type="button">Delete</button></article>').join('')||'<p class="muted">No symbol metadata rows yet.</p>';document.querySelectorAll('[data-meta-delete]').forEach(b=>b.onclick=async()=>{await jsonFetch('/manax/api/crypto/symbol-metadata?id='+encodeURIComponent(b.dataset.metaDelete),{method:'DELETE'});await loadOperations()});const conf=document.getElementById('conformance-panel');if(conf&&cryptoState.conformance){conf.innerHTML=(cryptoState.conformance.providers||[]).map(p=>'<article class="tile"><strong>'+esc(p.provider)+'</strong><span>Direct live: '+esc(p.direct_live_client)+'<br>Lifecycle: '+esc(p.lifecycle_client)+'<br>Sandbox: '+esc(p.sandbox_supported)+'<br>Metadata rows: '+esc(p.metadata_rows)+'<br>Accounts: '+esc(p.accounts)+'</span><details><summary>Findings</summary><pre>'+esc(JSON.stringify(p.findings||[],null,2))+'</pre></details></article>').join('')}const corr=document.getElementById('correlation-panel');if(corr&&cryptoState.audit_correlations)corr.innerHTML='<pre>'+esc(JSON.stringify(cryptoState.audit_correlations,null,2))+'</pre>'}
function buildSymbolMetadata(){return {provider:document.getElementById('meta-provider').value,symbol:document.getElementById('meta-symbol').value,base_asset:document.getElementById('meta-base').value,quote_asset:document.getElementById('meta-quote').value,price_decimals:Number(document.getElementById('meta-price-decimals').value||0),quantity_decimals:Number(document.getElementById('meta-quantity-decimals').value||0),min_quantity:document.getElementById('meta-min-quantity').value,min_notional:document.getElementById('meta-min-notional').value,maker_fee_bps:Number(document.getElementById('meta-maker-fee').value||0),taker_fee_bps:Number(document.getElementById('meta-taker-fee').value||0),endpoint_mode:document.getElementById('meta-endpoint').value,max_requests_per_minute:Number(document.getElementById('meta-rpm').value||0),p95_latency_ms:Number(document.getElementById('meta-p95').value||0),mark_price:document.getElementById('meta-mark').value,source:document.getElementById('meta-source').value||'manual',status:'active'}}
async function refreshConformanceAndCorrelations(){const [cf,cr]=await Promise.all([jsonFetch('/manax/api/crypto/conformance'),jsonFetch('/manax/api/crypto/audit-correlations')]);cryptoState.conformance=cf.conformance;cryptoState.audit_correlations=cr.audit_correlations;renderLayer91Panels()}
async function loadOperations(){const [w,e,a,p,c,al,rl,st,se,ev,hy,sg,oi,lo,lr,ak,sm,cf,cr]=await Promise.all([jsonFetch('/manax/api/crypto/wallets'),jsonFetch('/manax/api/crypto/exchanges'),jsonFetch('/manax/api/crypto/actions'),jsonFetch('/manax/api/crypto/policy'),jsonFetch('/manax/api/crypto/connectors'),jsonFetch('/manax/api/crypto/allowlists'),jsonFetch('/manax/api/crypto/risk-limits'),jsonFetch('/manax/api/crypto/strategies'),jsonFetch('/manax/api/crypto/secrets'),jsonFetch('/manax/api/crypto/strategy-events'),jsonFetch('/manax/api/crypto/secret-hygiene'),jsonFetch('/manax/api/crypto/strategy-governance'),jsonFetch('/manax/api/crypto/order-intents'),jsonFetch('/manax/api/crypto/live-orders'),jsonFetch('/manax/api/crypto/live-order-reconciliation'),jsonFetch('/manax/api/crypto/auto-trading-kernel'),jsonFetch('/manax/api/crypto/symbol-metadata'),jsonFetch('/manax/api/crypto/conformance'),jsonFetch('/manax/api/crypto/audit-correlations')]);cryptoState.wallets=w.wallets||[];cryptoState.exchange_accounts=e.exchange_accounts||[];cryptoState.actions=a.actions||[];cryptoState.connectors=p.connectors||e.connectors||[];cryptoState.policy=p.policy||{};cryptoState.implementation_specs=c.implementation_specs||[];cryptoState.connector_readiness=c.readiness||[];cryptoState.allowlists=al.allowlists||[];cryptoState.risk_limits=rl.risk_limits||[];cryptoState.strategies=st.strategies||[];cryptoState.strategy_applications=st.strategy_applications||[];cryptoState.secret_inventory=se.secret_inventory||[];cryptoState.strategy_execution_reports=ev.strategy_execution_reports||[];cryptoState.secret_hygiene=hy.secret_hygiene_report||{};cryptoState.strategy_governance=sg.strategy_governance_report||{};cryptoState.exchange_order_intents=oi.exchange_order_intents||[];cryptoState.provider_execution_profiles=oi.provider_execution_profiles||[];cryptoState.exchange_order_intent_governance=oi.exchange_order_intent_governance||{};cryptoState.live_exchange_order_executions=lo.live_exchange_order_executions||[];cryptoState.direct_live_policy=lo.direct_live_policy||{};cryptoState.live_exchange_order_reconciliations=lr.live_exchange_order_reconciliations||[];cryptoState.live_reconciliation_policy=lr.live_reconciliation_policy||{};cryptoState.auto_trading_runs=ak.auto_trading_runs||[];cryptoState.portfolio_states=ak.portfolio_states||[];cryptoState.auto_trading_policy=ak.auto_trading_policy||{};cryptoState.symbol_metadata=sm.symbol_metadata||[];cryptoState.conformance=cf.conformance||null;cryptoState.audit_correlations=cr.audit_correlations||null;renderWallets();renderExchanges();renderActions();renderConnectorMatrix();renderAllowlists();renderRiskLimits();renderSecrets();renderStrategies();renderStrategyEvents();renderStrategyGovernance();renderOrderIntents();renderLiveOrders();renderLiveReconciliations(lr);renderAutoTrading(ak);renderLayer91Panels()}
async function loadCrypto(){try{await loadOperations();const r=await fetch('/manax/api/crypto-forecasts');const j=await r.json();if(!r.ok)throw new Error(JSON.stringify(j));document.getElementById('crypto-error').textContent='';document.getElementById('crypto-raw').textContent=JSON.stringify({forecasts:j,operations:cryptoState},null,2);renderOverview(j);renderForecasts(j);await loadCalibration();const st=await fetch('/manax/api/status').then(r=>r.json());document.getElementById('crypto-status').textContent=JSON.stringify({forecasting:st.forecasting,crypto_operations:st.crypto_operations},null,2)}catch(e){document.getElementById('crypto-error').textContent=String(e)}}
document.addEventListener('DOMContentLoaded',function(){const run=document.getElementById('crypto-run');if(run){run.onclick=async function(){this.disabled=true;document.getElementById('crypto-status').textContent='Running ingestion...';try{const r=await fetch('/manax/api/forecasting',{method:'POST'});const j=await r.json();document.getElementById('crypto-status').textContent=JSON.stringify(j,null,2);await loadCrypto()}catch(e){document.getElementById('crypto-status').textContent=String(e)}finally{this.disabled=false}}}document.getElementById('wallet-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/wallets',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({label:document.getElementById('wallet-label').value,kind:document.getElementById('wallet-kind').value,chain:document.getElementById('wallet-chain').value,address:document.getElementById('wallet-address').value,secret_reference:document.getElementById('wallet-secret').value,session_reference:document.getElementById('wallet-session').value,status:'active'})});await loadCrypto()};document.getElementById('exchange-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/exchanges',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({provider:document.getElementById('exchange-provider').value,label:document.getElementById('exchange-label').value,api_key_reference:document.getElementById('exchange-key-ref').value,secret_reference:document.getElementById('exchange-secret-ref').value,passphrase_reference:document.getElementById('exchange-pass-ref').value,permissions:csv('exchange-permissions'),terms_accepted:document.getElementById('exchange-terms').checked,status:'active'})});await loadCrypto()};document.getElementById('action-preview').onclick=async()=>{const j=await jsonFetch('/manax/api/crypto/actions',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildAction(true))});renderActionPreview(j)};document.getElementById('action-apply').onclick=async()=>{const j=await jsonFetch('/manax/api/crypto/actions',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildAction(false))});renderActionPreview(j);await loadCrypto()};const crefresh=document.getElementById('connector-refresh');if(crefresh)crefresh.onclick=loadOperations;document.getElementById('allow-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/allowlists',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({kind:document.getElementById('allow-kind').value,label:document.getElementById('allow-label').value,provider:document.getElementById('allow-provider').value,chain:document.getElementById('allow-chain').value,address:document.getElementById('allow-address').value,asset:document.getElementById('allow-asset').value,operation_kinds:csv('allow-actions'),status:'active'})});await loadOperations()};document.getElementById('risk-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/risk-limits',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({label:document.getElementById('risk-label').value,action_kind:document.getElementById('risk-action').value,provider:document.getElementById('risk-provider').value,chain:document.getElementById('risk-chain').value,asset:document.getElementById('risk-asset').value,max_amount:document.getElementById('risk-max').value,max_slippage_bps:Number(document.getElementById('risk-slippage').value||0),status:'active'})});await loadOperations()};document.getElementById('strategy-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/strategies',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({name:document.getElementById('strategy-name').value,kind:document.getElementById('strategy-kind').value,assets:csv('strategy-assets'),confidence:Number(document.getElementById('strategy-confidence').value||0),progress_percent:Number(document.getElementById('strategy-progress').value||0),status:'draft',risk_profile:'balanced',description:'User-authored strategy draft from Crypto PWA',rules:[{condition:'manual review',action_kind:'buy',asset:(csv('strategy-assets')[0]||'BTC'),quote_asset:'USDT',max_allocation:'0.01'}]})});await loadOperations()};document.getElementById('strategy-preview').onclick=async()=>{const j=await jsonFetch('/manax/api/crypto/strategy-applications',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildStrategyApplication(true))});renderStrategyPreview(j)};document.getElementById('strategy-apply').onclick=async()=>{const j=await jsonFetch('/manax/api/crypto/strategy-applications',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildStrategyApplication(false))});renderStrategyPreview(j);await loadOperations()};document.getElementById('secret-import').onclick=async()=>{const j=await jsonFetch('/manax/api/crypto/secrets',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({kind:document.getElementById('secret-kind').value,label:document.getElementById('secret-label').value,provider:document.getElementById('secret-provider').value,chain:document.getElementById('secret-chain').value,address:document.getElementById('secret-address').value,master_key_env:document.getElementById('secret-master-env').value,secret_value:document.getElementById('secret-value').value,allow_secret_import:document.getElementById('secret-allow').checked,confirmed:document.getElementById('secret-confirmed').checked,confirmation_phrase:document.getElementById('secret-phrase').value,status:'active'})});document.getElementById('secret-import-result').innerHTML='<pre>'+esc(JSON.stringify(j,null,2))+'</pre>';document.getElementById('secret-value').value='';await loadOperations()};document.getElementById('secret-hygiene-refresh').onclick=()=>refreshSecretHygiene().catch(e=>{document.getElementById('secret-hygiene-panel').textContent=String(e)});document.getElementById('strategy-governance-refresh').onclick=()=>refreshStrategyGovernance().catch(e=>{document.getElementById('strategy-governance-panel').textContent=String(e)});const orderPreview=document.getElementById('order-intent-preview');if(orderPreview)orderPreview.onclick=async()=>{try{await postOrderIntent(true)}catch(e){document.getElementById('order-intent-panel').innerHTML+='<pre>'+esc(String(e))+'</pre>'}};const orderRecord=document.getElementById('order-intent-record');if(orderRecord)orderRecord.onclick=async()=>{try{await postOrderIntent(false);await loadOperations()}catch(e){document.getElementById('order-intent-panel').innerHTML+='<pre>'+esc(String(e))+'</pre>'}};const orderStatus=document.getElementById('order-intent-status-update');if(orderStatus)orderStatus.onclick=async()=>{try{await updateOrderIntentStatus();await loadOperations()}catch(e){document.getElementById('order-intent-panel').innerHTML+='<pre>'+esc(String(e))+'</pre>'}};const orderDelete=document.getElementById('order-intent-delete');if(orderDelete)orderDelete.onclick=async()=>{try{await deleteOrderIntent();await loadOperations()}catch(e){document.getElementById('order-intent-panel').innerHTML+='<pre>'+esc(String(e))+'</pre>'}};document.getElementById('live-preflight').onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/live-preflight',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildLivePreflight())});renderLivePreflight(j)}catch(e){document.getElementById('live-preflight-panel').textContent=String(e)}};const liveOrderButton=document.getElementById('live-order-execute');if(liveOrderButton)liveOrderButton.onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/live-orders',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildLiveOrder())});renderLiveOrders(j);await loadOperations()}catch(e){document.getElementById('live-order-panel').textContent=String(e)}};const liveReconcileButton=document.getElementById('live-reconcile-run');if(liveReconcileButton)liveReconcileButton.onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/live-order-reconciliation',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildLiveReconciliation())});renderLiveReconciliations(j);await loadOperations()}catch(e){document.getElementById('live-reconcile-panel').textContent=String(e)}};const autoStampButton=document.getElementById('auto-stamp-portfolio');if(autoStampButton)autoStampButton.onclick=()=>stampPortfolioTimestamps();const autoRunButton=document.getElementById('auto-run');if(autoRunButton)autoRunButton.onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/auto-trading-kernel',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildAutoTradingKernel())});renderAutoTrading(j);await loadOperations()}catch(e){document.getElementById('auto-panel').textContent=String(e)}};const metaAdd=document.getElementById('meta-add');if(metaAdd)metaAdd.onclick=async()=>{try{await jsonFetch('/manax/api/crypto/symbol-metadata',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify(buildSymbolMetadata())});await loadOperations()}catch(e){document.getElementById('symbol-metadata-panel').textContent=String(e)}};const metaRefresh=document.getElementById('meta-refresh');if(metaRefresh)metaRefresh.onclick=()=>loadOperations().catch(e=>{document.getElementById('symbol-metadata-panel').textContent=String(e)});const confRefresh=document.getElementById('conformance-refresh');if(confRefresh)confRefresh.onclick=()=>refreshConformanceAndCorrelations().catch(e=>{document.getElementById('conformance-panel').textContent=String(e)});const corrRefresh=document.getElementById('correlation-refresh');if(corrRefresh)corrRefresh.onclick=()=>refreshConformanceAndCorrelations().catch(e=>{document.getElementById('correlation-panel').textContent=String(e)});const reconciliationRun=document.getElementById('portfolio-reconciliation-run');if(reconciliationRun)reconciliationRun.onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/portfolio-reconciliation',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({provider:document.getElementById('meta-provider').value,quote_asset:document.getElementById('meta-quote').value||'USDT',actor:'crypto_pwa'})});document.getElementById('portfolio-reconciliation-panel').innerHTML='<pre>'+esc(JSON.stringify(j.portfolio_reconciliation,null,2))+'</pre>'}catch(e){document.getElementById('portfolio-reconciliation-panel').textContent=String(e)}};const simRun=document.getElementById('simulation-run');if(simRun)simRun.onclick=async()=>{try{const j=await jsonFetch('/manax/api/crypto/auto-trading-simulation',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({run_id:document.getElementById('simulation-run-id').value,slippage_bps:Number(document.getElementById('simulation-slippage').value||25),actor:'crypto_pwa'})});document.getElementById('simulation-panel').innerHTML='<pre>'+esc(JSON.stringify(j.simulation,null,2))+'</pre>'}catch(e){document.getElementById('simulation-panel').textContent=String(e)}};document.getElementById('strategy-event-add').onclick=async()=>{await jsonFetch('/manax/api/crypto/strategy-events',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({application_id:document.getElementById('strategy-event-application').value,event_kind:document.getElementById('strategy-event-kind').value,status:document.getElementById('strategy-event-status').value,provider:document.getElementById('strategy-event-provider').value,asset:document.getElementById('strategy-event-asset').value,action_kind:document.getElementById('strategy-event-action').value,amount:document.getElementById('strategy-event-amount').value,price:document.getElementById('strategy-event-price').value,pnl_delta:document.getElementById('strategy-event-pnl').value,note:document.getElementById('strategy-event-note').value,source:'crypto_pwa'})});await loadOperations()};loadCrypto()});
})();`

// serviceWorkerJS contains the service-worker script that caches the MANAX PWA shell.
const serviceWorkerJS = `const CACHE='manax-shell-v115'; // previous cache markers: manax-shell-v114 manax-shell-v113 manax-shell-v112 manax-shell-v111 manax-shell-v110 manax-shell-v109 manax-shell-v108 manax-shell-v107 manax-shell-v106 manax-shell-v105 manax-shell-v104 manax-shell-v103 manax-shell-v102 manax-shell-v101 manax-shell-v100 manax-shell-v99 manax-shell-v98 manax-shell-v97 manax-shell-v96 manax-shell-v95 manax-shell-v94 manax-shell-v93 manax-shell-v92 manax-shell-v91 manax-shell-v90 manax-shell-v89 manax-shell-v88 manax-shell-v87 manax-shell-v86 manax-shell-v85 manax-shell-v84 manax-shell-v83 manax-shell-v82 manax-shell-v81 manax-shell-v80 manax-shell-v79 manax-shell-v78 manax-shell-v77
const SHELL=['/manax','/manax/sign-in','/manax/logs','/manax/profile','/manax/plans','/manax/forecasts','/manax/crypto','/manax/finance','/manax/finance/governance','/manax/live','/manax/live/direct','/manax/live/operations','/manax/live/sidecars','/manax/live/deployment','/manax/deployment','/manax/deployment/plan','/manax/deployment/dossier','/manax/deployment/activation','/manax/deployment/evidence','/manax/deployment/maturity','/manax/deployment/conformance','/manax/deployment/reliability','/manax/crypto/reconciliation','/manax/crypto/pnl','/manax/crypto/readiness','/manax/tickets','/manax/people','/manax/knowledge','/manax/wellness','/manax/coverage','/manax/media','/manax/media/rag','/manax/comms','/manax/offline','/manifest.webmanifest','/manax/app.js','/manax/crypto.js','/manax/icon.svg'];
self.addEventListener('install',event=>{event.waitUntil(caches.open(CACHE).then(cache=>cache.addAll(SHELL)).then(()=>self.skipWaiting()))});
self.addEventListener('activate',event=>{event.waitUntil(caches.keys().then(keys=>Promise.all(keys.filter(k=>k!==CACHE).map(k=>caches.delete(k)))).then(()=>self.clients.claim()).then(()=>self.clients.matchAll({type:'window'})).then(clients=>clients.forEach(client=>client.postMessage({type:'MANAX_SW_ACTIVATED'}))))});
self.addEventListener('message',event=>{if(event.data&&event.data.type==='MANAX_SKIP_WAITING')self.skipWaiting()});
self.addEventListener('fetch',event=>{const req=event.request;const url=new URL(req.url);if(url.origin!==location.origin||req.method!=='GET')return;if(url.pathname.startsWith('/api/')||url.pathname.startsWith('/manax/api/'))return;if(req.mode==='navigate'){event.respondWith(fetch(req).catch(()=>caches.match(url.pathname).then(cached=>cached||caches.match('/manax/offline'))));return}if(SHELL.includes(url.pathname)){event.respondWith(caches.match(req).then(cached=>cached||fetch(req).then(resp=>{if(resp&&resp.ok)caches.open(CACHE).then(cache=>cache.put(req,resp.clone()));return resp})));return}});`

// appJS contains browser-side localization, installation, and service-worker update logic.
const appJS = `(function(){const M={en:{'nav.agent':'Agent UI','nav.plans':'Plans','nav.forecasts':'Forecasts','nav.crypto':'Crypto','nav.finance':'Finance','nav.tickets':'Tickets','nav.people':'People','nav.knowledge':'Knowledge','nav.wellness':'Wellness','nav.logs':'Logs','nav.profile':'Profile','nav.signout':'Sign out'},ru:{'nav.agent':'Агент','nav.plans':'Планы','nav.forecasts':'Прогнозы','nav.crypto':'Крипто','nav.finance':'Финансы','nav.tickets':'Билеты','nav.people':'Люди','nav.knowledge':'Граф','nav.wellness':'Здоровье','nav.logs':'Логи','nav.profile':'Профиль','nav.signout':'Выход'},uk:{'nav.agent':'Агент','nav.plans':'Плани','nav.forecasts':'Прогнози','nav.crypto':'Крипто','nav.finance':'Финансы','nav.tickets':'Билеты','nav.people':'Люди','nav.knowledge':'Граф','nav.wellness':'Здоровье','nav.logs':'Логи','nav.profile':'Профіль','nav.signout':'Вихід'},de:{'nav.agent':'Agent','nav.plans':'Pläne','nav.forecasts':'Prognosen','nav.crypto':'Krypto','nav.tickets':'Tickets','nav.people':'People','nav.knowledge':'Knowledge','nav.wellness':'Wellness','nav.logs':'Logs','nav.profile':'Profil','nav.signout':'Abmelden'},fr:{'nav.agent':'Agent','nav.plans':'Plans','nav.forecasts':'Prévisions','nav.crypto':'Crypto','nav.finance':'Finance','nav.tickets':'Tickets','nav.logs':'Journaux','nav.profile':'Profil','nav.signout':'Déconnexion'},ar:{'nav.agent':'الوكيل','nav.plans':'الخطط','nav.forecasts':'التوقعات','nav.crypto':'العملات الرقمية','nav.finance':'المالية','nav.tickets':'التذاكر','nav.people':'الأشخاص','nav.knowledge':'الرسم المعرفي','nav.logs':'السجلات','nav.profile':'الملف','nav.signout':'تسجيل الخروج'}};function lang(){const s=localStorage.getItem('manax.lang');if(s&&M[s])return s;const n=(navigator.language||'en').slice(0,2);return M[n]?n:'en'}function applyLang(v){if(!M[v])v='en';localStorage.setItem('manax.lang',v);document.documentElement.lang=v;document.documentElement.dir=v==='ar'?'rtl':'ltr';document.querySelectorAll('[data-i18n]').forEach(e=>{const k=e.getAttribute('data-i18n');if(M[v][k])e.textContent=M[v][k]});document.querySelectorAll('#manax-language').forEach(e=>{e.value=v;e.onchange=()=>applyLang(e.value)})}function banner(id,text,button,handler){let bar=document.getElementById(id);if(bar)return;bar=document.createElement('div');bar.id=id;bar.style.cssText='position:fixed;left:16px;right:16px;bottom:16px;z-index:2147483647;background:#111827;color:#e5e7eb;border:1px solid #60a5fa;border-radius:12px;padding:12px 16px;font:14px system-ui;box-shadow:0 10px 30px #0008';bar.innerHTML=text+(button?' <button style="margin-left:12px;padding:8px 12px;border:0;border-radius:8px;background:#2563eb;color:white;font-weight:700">'+button+'</button>':'');if(button)bar.querySelector('button').onclick=handler;document.body.appendChild(bar)}document.addEventListener('DOMContentLoaded',()=>applyLang(lang()));window.addEventListener('offline',()=>banner('manax-offline','You are offline. Cached MANAX shell pages remain available.',null,null));window.addEventListener('online',()=>{const b=document.getElementById('manax-offline');if(b)b.remove()});if(!('serviceWorker'in navigator))return;let refreshing=false;let deferredInstall=null;window.addEventListener('beforeinstallprompt',e=>{e.preventDefault();deferredInstall=e;banner('manax-install','Install MANAX as a Progressive Web App on this device.','Install',()=>{const b=document.getElementById('manax-install');if(b)b.remove();deferredInstall.prompt();deferredInstall=null})});function showUpdate(reg){if(!reg||!reg.waiting)return;banner('manax-update-bar','A MANAX Web UI update is ready.','Update',()=>{reg.waiting.postMessage({type:'MANAX_SKIP_WAITING'})})}navigator.serviceWorker.register('/sw.js').then(reg=>{reg.addEventListener('updatefound',()=>{const worker=reg.installing;if(worker)worker.addEventListener('statechange',()=>{if(worker.state==='installed'&&navigator.serviceWorker.controller)showUpdate(reg)})});if(reg.waiting)showUpdate(reg)});navigator.serviceWorker.addEventListener('controllerchange',()=>{if(refreshing)return;refreshing=true;location.reload()});navigator.serviceWorker.addEventListener('message',e=>{if(e.data&&e.data.type==='MANAX_SW_ACTIVATED'&&navigator.serviceWorker.controller)location.reload()})})();`
