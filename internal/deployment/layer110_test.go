package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

// TestLayer110OperatorDossierSummarizesRequestedFeatureFamilies verifies that the dossier gives a single no-secret view over finance, crypto, communications, media, and UI parity.
func TestLayer110OperatorDossierSummarizesRequestedFeatureFamilies(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	cryptoWorkspace := cryptoops.Workspace{
		Strategies:           []cryptoops.TradingStrategy{{ID: "strategy-1", Name: "paper momentum", Status: "draft"}},
		StrategyApplications: []cryptoops.StrategyApplicationRecord{{ID: "application-1"}},
		AutoTradingRuns:      []cryptoops.AutoTradingRunRecord{{ID: "run-1", Status: "completed", Mode: "paper"}},
	}
	commsWorkspace := comms.Workspace{}
	mediaWorkspace := media.Workspace{}
	voice := media.VoiceReadiness{ASRCommandEnv: "MANAX_ASR_COMMAND", VADCommandEnv: "MANAX_VAD_COMMAND", DiarizationCommandEnv: "MANAX_DIARIZATION_COMMAND", OCRCommandEnv: "MANAX_OCR_COMMAND", DocumentParserCommandEnv: "MANAX_DOCUMENT_PARSER_COMMAND"}
	report := BuildReadinessReport(cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	dossier := BuildOperatorImplementationDossier(report, cryptoWorkspace, commsWorkspace, mediaWorkspace, voice, now)
	if dossier.Layer != "layer110_operator_dossier" {
		t.Fatalf("unexpected dossier layer: %s", dossier.Layer)
	}
	if dossier.Summary["capability_reviews"] < 6 || dossier.Summary["technical_plan_phases"] < 6 {
		t.Fatalf("dossier summary is too small: %#v", dossier.Summary)
	}
	serialized := ExportOperatorImplementationDossierMarkdown(dossier)
	for _, want := range []string{"finance-payments-remittance-high-risk-checkout", "communications-email-telegram-archive", "voice-files-rag-media", "auto-trading-loop-strategy-governance", "WalletConnect", "Non-negotiable boundaries"} {
		if !strings.Contains(serialized, want) {
			t.Fatalf("dossier markdown missing %q:\n%s", want, serialized)
		}
	}
	for _, warning := range dossier.NonNegotiableBoundaries {
		if strings.Contains(strings.ToLower(warning), "store raw private keys") && !strings.Contains(strings.ToLower(warning), "must not") {
			t.Fatalf("custody boundary is ambiguous: %s", warning)
		}
	}
}

// TestLayer110OperatorDossierAutoTradingEvidenceStatus verifies that auto-trading remains not-live-ready until provider metadata, reconciliation, and attribution evidence exist.
func TestLayer110OperatorDossierAutoTradingEvidenceStatus(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 30, 0, 0, time.UTC)
	cryptoWorkspace := cryptoops.Workspace{
		Strategies:              []cryptoops.TradingStrategy{{ID: "strategy-1", Name: "paper momentum", Status: "draft"}},
		StrategyApplications:    []cryptoops.StrategyApplicationRecord{{ID: "application-1"}},
		AutoTradingRuns:         []cryptoops.AutoTradingRunRecord{{ID: "run-1", Status: "completed", Mode: "paper"}},
		ProviderPnLAttributions: []cryptoops.ProviderPnLAttributionRecord{{ID: "pnl-1", Provider: "kraken", BaseAsset: "BTC", QuoteAsset: "EUR", FilledAmount: "0.01"}},
		SymbolMetadata:          []cryptoops.SymbolMetadataRecord{{ID: "sym-1", Provider: "kraken", Symbol: "BTCEUR", Status: "active"}},
	}
	report := BuildReadinessReport(cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	dossier := BuildOperatorImplementationDossier(report, cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	var found OperatorCapabilityReview
	for _, row := range dossier.CapabilityReviews {
		if row.ID == "auto-trading-loop-strategy-governance" {
			found = row
			break
		}
	}
	if found.ID == "" {
		t.Fatal("auto-trading dossier row was not generated")
	}
	if found.Status != OperatorDossierStatusReady {
		t.Fatalf("expected ready auto-trading dossier row after evidence rows, got %#v", found)
	}
	if len(found.BlockingControls) == 0 || len(found.UnsafeShortcutWarnings) == 0 {
		t.Fatalf("expected blocking controls and unsafe shortcut warnings: %#v", found)
	}
}
