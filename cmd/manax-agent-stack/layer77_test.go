package main

import "testing"

func TestLayer77KGBaselineGateAcceptsSummaryOverrideAndWebUILinkFlags(t *testing.T) {
	for _, format := range []string{"github-step-summary", "override-template", "markdown"} {
		cli, err := parseCommandLine([]string{"kg-baseline-gate", "--config", "config/private.json", "--format", format, "--webui-base-url", "https://agent.example", "--out", "artifacts/kg-baseline-gate/out"})
		if err != nil {
			t.Fatalf("parseCommandLine failed for %s: %v", format, err)
		}
		if cli.action != "kg-baseline-gate" || cli.qualityFormat != format || cli.kgGateWebUIBaseURL != "https://agent.example" || cli.qualityOutputPath == "" {
			t.Fatalf("format %s was not parsed: %#v", format, cli)
		}
	}
}
