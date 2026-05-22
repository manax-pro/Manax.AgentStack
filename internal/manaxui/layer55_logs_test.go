package manaxui

import "testing"

func TestLayer55LogTriageSummarizesFailuresAndSlowRoutes(t *testing.T) {
	report := SummarizeLogTriage([]map[string]any{
		{"path": "/manax/api/people/provider-actions", "status": 500, "severity": "error", "duration_ms": float64(1500)},
		{"path": "/manax/api/people/provider-actions", "status": 403, "severity": "warn", "duration_ms": float64(30)},
	})
	if report.ErrorCount != 1 || report.AuthFailureCount != 1 || report.SlowRequestCount != 1 {
		t.Fatalf("unexpected triage counters: %+v", report)
	}
	if len(report.FailingRoutes) == 0 || report.FailingRoutes[0].Path != "/manax/api/people/provider-actions" {
		t.Fatalf("expected provider action route in failing routes: %+v", report)
	}
	if len(report.Recommendations) == 0 {
		t.Fatalf("expected actionable recommendations: %+v", report)
	}
}
