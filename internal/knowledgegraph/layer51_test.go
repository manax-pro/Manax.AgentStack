package knowledgegraph

import "testing"

func TestLayer51BackendMigrationMatrixAvoidsFakeBenchmarkClaims(t *testing.T) {
	report := BuildBackendMigrationMatrix(MigrationMatrixInput{CurrentBackend: "embedded_json", TargetBackend: "kuzu_cli", NodeCount: 100000, EdgeCount: 400000})
	if len(report.Rows) < 4 || len(report.Recommendations) == 0 {
		t.Fatalf("unexpected matrix report: %#v", report)
	}
	foundKuzu := false
	for _, row := range report.Rows {
		if row.Backend == "kuzu_cli" {
			foundKuzu = true
			if len(row.AcceptanceGates) == 0 || len(row.RollbackTriggers) == 0 || len(row.RequiredEvidence) == 0 {
				t.Fatalf("expected gates/evidence on kuzu row: %#v", row)
			}
		}
	}
	if !foundKuzu {
		t.Fatalf("expected kuzu row: %#v", report.Rows)
	}
	if report.Explanation == "" {
		t.Fatalf("expected explanation")
	}
}
