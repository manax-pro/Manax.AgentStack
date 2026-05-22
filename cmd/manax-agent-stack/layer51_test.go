package main

import "testing"

func TestLayer51ParseQualityExportSignatureFlags(t *testing.T) {
	cli, err := parseCommandLine([]string{"quality-export", "--format", "json", "--out", "report.json", "--signature-out", "report.sig.json", "--signing-key-env", "MANAX_TEST_KEY"})
	if err != nil {
		t.Fatalf("parseCommandLine failed: %v", err)
	}
	if cli.qualityFormat != "json" || cli.qualityOutputPath != "report.json" || cli.qualitySignatureOutputPath != "report.sig.json" || cli.qualitySigningKeyEnv != "MANAX_TEST_KEY" {
		t.Fatalf("signature flags were not parsed: %#v", cli)
	}
}
