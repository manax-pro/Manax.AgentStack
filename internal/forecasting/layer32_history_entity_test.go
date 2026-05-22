package forecasting

import (
	"path/filepath"
	"testing"

	"manax/agent-stack/internal/config"
)

// TestLayer32StructuredPreviewHistoryPersistsSchemaDiff verifies persistent preview history records path deltas.
func TestLayer32StructuredPreviewHistoryPersistsSchemaDiff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preview-history.json")
	first, err := AppendStructuredFeedPreviewHistory(path, 10, StructuredFeedPreviewHistoryEntry{
		FeedName:          "Risk Feed",
		Kind:              "structured_feed",
		Endpoint:          "https://example.com/feed.json",
		ValidationOK:      true,
		ItemCount:         1,
		NormalizedCount:   1,
		SampleFingerprint: "a",
		SchemaPaths:       []string{"title", "asset.symbol"},
	})
	if err != nil {
		t.Fatalf("first append failed: %v", err)
	}
	if len(first.Entries) != 1 || first.Entries[0].SchemaDiff.Changed {
		t.Fatalf("unexpected first history entry: %+v", first.Entries)
	}
	second, err := AppendStructuredFeedPreviewHistory(path, 10, StructuredFeedPreviewHistoryEntry{
		FeedName:          "Risk Feed",
		Kind:              "structured_feed",
		Endpoint:          "https://example.com/feed.json",
		ValidationOK:      true,
		ItemCount:         1,
		NormalizedCount:   1,
		SampleFingerprint: "b",
		SchemaPaths:       []string{"title", "asset.symbol", "score"},
	})
	if err != nil {
		t.Fatalf("second append failed: %v", err)
	}
	if len(second.Entries) != 2 || !second.Entries[0].SchemaDiff.Changed {
		t.Fatalf("expected schema change: %+v", second.Entries)
	}
	if len(second.Entries[0].SchemaDiff.AddedPaths) != 1 || second.Entries[0].SchemaDiff.AddedPaths[0] != "score" {
		t.Fatalf("unexpected added paths: %+v", second.Entries[0].SchemaDiff)
	}
}

// TestLayer32EntityEvaluationRespectsFalseMergeBudget verifies the conservative multilingual resolver stays within the configured budget.
func TestLayer32EntityEvaluationRespectsFalseMergeBudget(t *testing.T) {
	cfg := config.Default().Forecasting
	cfg.EntityAliases = append(cfg.EntityAliases, config.ForecastingEntityAlias{
		Canonical: "Bitcoin",
		Aliases:   []string{"BTC", "Биткоин", "比特币"},
	})
	cfg.EntityLinking.Enabled = true
	cfg.EntityLinking.FalseMergeBudget = 0.02
	report := EvaluateEntityLinking(cfg)
	if report.CaseCount == 0 {
		t.Fatal("expected built-in multilingual evaluation cases")
	}
	if !report.Accepted {
		t.Fatalf("expected conservative linker to stay within budget: %+v", report)
	}
	if report.FalseMergeRate > cfg.EntityLinking.FalseMergeBudget {
		t.Fatalf("false merge rate exceeded budget: %+v", report)
	}
}
