package main

import "testing"

func TestLayer75KGBaselineGateFlagsSupportCIPolicy(t *testing.T) {
	cli, err := parseCommandLine([]string{"kg-baseline-gate", "--config", "config/private.json", "--baseline-id", "protected", "--override-file", ".github/manax/kg-baseline-gate.override.json", "--fail-changed-evidence", "--limit", "77", "--format", "csv", "--out", "artifacts/kg-baseline-gate.csv"})
	if err != nil {
		t.Fatalf("parseCommandLine failed: %v", err)
	}
	if cli.action != "kg-baseline-gate" || cli.configPath != "config/private.json" || cli.kgBaselineID != "protected" || cli.kgGateOverridePath != ".github/manax/kg-baseline-gate.override.json" || !cli.kgGateFailChangedEvidence || cli.kgGateLimit != 77 || cli.qualityFormat != "csv" || cli.qualityOutputPath != "artifacts/kg-baseline-gate.csv" {
		t.Fatalf("kg-baseline-gate CI flags were not parsed: %#v", cli)
	}
}
