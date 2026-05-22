package manaxui

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLayer109DeploymentExecutionPlanRoutesAndExports(t *testing.T) {
	report := buildUICoverageReport(time.Unix(123, 0).UTC())
	if report.Layer != "layer110_operator_dossier_ui" {
		t.Fatalf("unexpected coverage layer: %s", report.Layer)
	}
	for _, want := range []string{"/manax/deployment/plan", "/manax/api/deployment/execution-plan", "/manax/api/deployment/contract-templates", "/manax/api/deployment/execution-plan.md", "manax-shell-v110"} {
		if !strings.Contains(serviceWorkerJS+deploymentExecutionPlanTemplate, want) && !coverageContains(report, want) {
			t.Fatalf("missing layer109 UI marker %q", want)
		}
	}
}

func TestLayer109ExecutionPlanAPIShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/execution-plan", nil)
	response := httptest.NewRecorder()
	handler.serveDeploymentExecutionPlanAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"deployment_execution_plan", "contract_templates", "capability", "payment_checkout", "telegram_send_search_join_read"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing execution-plan API marker %q in %s", want, body)
		}
	}
}

func TestLayer109ContractTemplatesAPIShape(t *testing.T) {
	handler := Handler{}
	request := httptest.NewRequest(http.MethodGet, "/manax/api/deployment/contract-templates", nil)
	response := httptest.NewRecorder()
	handler.serveDeploymentContractTemplatesAPI(response, request)
	body := response.Body.String()
	if response.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", response.Code, body)
	}
	for _, want := range []string{"contract_templates", "needs_review", "kyc:deployment-review-required", "template-high-risk-checkout-generic-bridge"} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing contract-template marker %q in %s", want, body)
		}
	}
}
