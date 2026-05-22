package deployment

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/comms"
	"manax/agent-stack/internal/cryptoops"
	"manax/agent-stack/internal/media"
)

func TestBuildDeploymentExecutionPlanIncludesRequiredLiveAssertions(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	cryptoWorkspace := cryptoops.Workspace{DeploymentAdapterContracts: []cryptoops.DeploymentAdapterContract{{ID: "c1", Status: "active", Provider: cryptoops.LiveDirectProviderBinance, OperationKinds: []string{cryptoops.LiveOperationExchangeOrder}}}, ProviderRecordedFixtures: []cryptoops.ProviderRecordedFixtureRecord{{Provider: cryptoops.LiveDirectProviderBinance, OperationKind: cryptoops.LiveOperationExchangeOrder}}}
	report := BuildReadinessReport(cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	plan := BuildDeploymentExecutionPlan(report, cryptoWorkspace, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	if plan.GeneratedAt != now {
		t.Fatalf("unexpected generated time: %s", plan.GeneratedAt)
	}
	seen := map[string]CapabilityAssertion{}
	for _, assertion := range plan.Assertions {
		seen[assertion.Capability] = assertion
	}
	for _, required := range []string{cryptoops.LiveOperationPaymentCheckout, cryptoops.LiveOperationRemittance, cryptoops.LiveOperationExchangeOrder, cryptoops.LiveOperationWithdrawal, cryptoops.LiveOperationStakingTransaction, cryptoops.LiveOperationSmartContractCall, "email_send", "telegram_send_search_join_read", "uploaded_file_rag"} {
		assertion, ok := seen[required]
		if !ok {
			t.Fatalf("missing assertion %s", required)
		}
		if !assertion.Required {
			t.Fatalf("assertion %s was not marked required", required)
		}
		if !assertion.CodeSurfacePresent {
			t.Fatalf("assertion %s should have code surface coverage", required)
		}
	}
	if !seen[cryptoops.LiveOperationExchangeOrder].DeploymentReady {
		t.Fatalf("exchange order should be deployment-ready with active contract and fixture")
	}
}

func TestBuildDeploymentAdapterContractTemplatesAreNoSecretNeedsReview(t *testing.T) {
	templates := BuildDeploymentAdapterContractTemplates(time.Now().UTC())
	if len(templates) < len(cryptoops.LiveDirectProviderManifests()) {
		t.Fatalf("expected at least one template per live direct provider")
	}
	highRiskTemplate := false
	for _, template := range templates {
		if template.Status != "needs_review" {
			t.Fatalf("template %s must not be active by default", template.ID)
		}
		if strings.Contains(strings.ToLower(template.CredentialReference), "sk_") || strings.Contains(strings.ToLower(template.CredentialReference), "secret=") {
			t.Fatalf("template %s appears to contain raw secret material", template.ID)
		}
		if len(template.HighRiskMerchantCategories) > 0 {
			highRiskTemplate = true
		}
	}
	if !highRiskTemplate {
		t.Fatalf("expected an explicit high-risk merchant template")
	}
}

func TestExportDeploymentPlanMarkdownAndCSV(t *testing.T) {
	now := time.Date(2026, 5, 22, 12, 0, 0, 0, time.UTC)
	report := BuildReadinessReport(cryptoops.Workspace{}, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	plan := BuildDeploymentExecutionPlan(report, cryptoops.Workspace{}, comms.Workspace{}, media.Workspace{}, media.VoiceReadiness{}, now)
	markdown := ExportDeploymentPlanMarkdown(plan)
	if !strings.Contains(markdown, "Manax deployment execution plan") || !strings.Contains(markdown, "Capability assertions") {
		t.Fatalf("markdown export missing expected sections: %s", markdown)
	}
	csvText, err := ExportDeploymentTasksCSV(plan)
	if err != nil {
		t.Fatalf("csv export failed: %v", err)
	}
	if !strings.Contains(csvText, "id,area,title,status") || !strings.Contains(csvText, "godoc-audit-next-batch") {
		t.Fatalf("csv export missing expected content: %s", csvText)
	}
}
