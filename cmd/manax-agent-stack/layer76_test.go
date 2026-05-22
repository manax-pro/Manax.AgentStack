package main

import "testing"

func TestLayer76KGBaselineGateAcceptsSARIFAndGitHubAnnotationFormats(t *testing.T) {
	for _, format := range []string{"sarif", "github-annotations"} {
		cli, err := parseCommandLine([]string{"kg-baseline-gate", "--config", "config/private.json", "--format", format, "--out", "artifacts/kg-baseline-gate/out." + format})
		if err != nil {
			t.Fatalf("parseCommandLine failed for %s: %v", format, err)
		}
		if cli.action != "kg-baseline-gate" || cli.qualityFormat != format || cli.qualityOutputPath == "" {
			t.Fatalf("format %s was not parsed: %#v", format, cli)
		}
	}
}
