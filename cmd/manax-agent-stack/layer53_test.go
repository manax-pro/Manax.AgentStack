package main

import "testing"

func TestLayer53QualityVerifyFlagsAreParsed(t *testing.T) {
	cli, err := parseCommandLine([]string{"quality-verify", "--artifact", "report.jsonl", "--signature", "report.sig.json", "--public-key", "public.key", "--trust-roots", "trust-roots.json", "--require-trusted-root"})
	if err != nil {
		t.Fatalf("parseCommandLine failed: %v", err)
	}
	if cli.action != "quality-verify" || cli.qualityArtifactPath != "report.jsonl" || cli.qualitySignaturePath != "report.sig.json" || cli.qualityPublicKeyPath != "public.key" || cli.qualityTrustRootsPath != "trust-roots.json" || !cli.qualityRequireTrustedRoot {
		t.Fatalf("quality-verify flags were not parsed: %#v", cli)
	}
}
