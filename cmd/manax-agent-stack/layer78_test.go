package main

import "testing"

func TestLayer78KGBaselineOverrideReviewCommandParses(t *testing.T) {
	for _, format := range []string{"json", "jsonl", "csv", "reviewed-override"} {
		cli, err := parseCommandLine([]string{"kg-baseline-override-review", "--config", "config/private.json", "--baseline-id", "protected", "--override-file", ".github/manax/kg-baseline-gate.override.json", "--format", format, "--out", "artifacts/kg-baseline-gate/override-review"})
		if err != nil {
			t.Fatalf("parseCommandLine failed for %s: %v", format, err)
		}
		if cli.action != "kg-baseline-override-review" || cli.kgBaselineID != "protected" || cli.kgGateOverridePath == "" || cli.qualityFormat != format || cli.qualityOutputPath == "" {
			t.Fatalf("format %s was not parsed: %#v", format, cli)
		}
	}
}
