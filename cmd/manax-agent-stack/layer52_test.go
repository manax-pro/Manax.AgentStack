package main

import "testing"

func TestLayer52ParsePublicKeyQualityFlags(t *testing.T) {
	cli, err := parseCommandLine([]string{"quality-export", "--format", "json", "--out", "report.json", "--signature-out", "report.sig.json", "--signature-algorithm", "ed25519", "--signing-key-env", "MANAX_QUALITY_ED25519_PRIVATE_KEY"})
	if err != nil {
		t.Fatalf("parseCommandLine failed: %v", err)
	}
	if cli.qualitySignatureAlgorithm != "ed25519" || cli.qualitySigningKeyEnv != "MANAX_QUALITY_ED25519_PRIVATE_KEY" {
		t.Fatalf("public-key signature flags were not parsed: %#v", cli)
	}
}

func TestLayer52ParseQualityKeygenFlags(t *testing.T) {
	cli, err := parseCommandLine([]string{"quality-keygen", "--out", "private.key", "--public-key-out", "public.key"})
	if err != nil {
		t.Fatalf("parseCommandLine failed: %v", err)
	}
	if cli.action != "quality-keygen" || cli.qualityOutputPath != "private.key" || cli.qualityPublicKeyOutputPath != "public.key" {
		t.Fatalf("quality-keygen flags were not parsed: %#v", cli)
	}
}
