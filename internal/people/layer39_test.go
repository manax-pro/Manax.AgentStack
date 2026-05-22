package people

import (
	"path/filepath"
	"testing"
	"time"
)

func TestLayer39EntityLinkingSeedFixtureGate(t *testing.T) {
	fixture, err := LoadEntityLinkFixtureFile(filepath.Join("testdata", "entity_linking_seed.json"))
	if err != nil {
		t.Fatalf("LoadEntityLinkFixtureFile failed: %v", err)
	}
	result := EvaluateEntityLinkingGate(fixture.Cases, fixture.Threshold, fixture.FalseMergeBudget, fixture.Gate)
	if !result.Passed {
		t.Fatalf("expected seed fixture gate to pass: %#v", result)
	}
	if result.Evaluation.Total < fixture.Gate.MinTotal {
		t.Fatalf("expected fixture to satisfy minimum total: %#v", result)
	}
}

func TestLayer39RetentionCalendarBucketsDueItems(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	report := BuildRetentionReport(Workspace{Records: []PersonRecord{{ID: "r1", DisplayName: "A", EntityKind: EntityKindPerson, CreatedAt: now.Add(-40 * 24 * time.Hour), UpdatedAt: now.Add(-40 * 24 * time.Hour), PrivacyPolicy: PrivacyPolicy{Retention: "review_30d", FieldRetention: map[string]string{"contacts": "erase_90d"}}}}}, now, true)
	calendar := BuildRetentionCalendar(report, now)
	if calendar.Total == 0 || calendar.DueNow == 0 {
		t.Fatalf("expected due retention calendar items: %#v", calendar)
	}
	if len(calendar.Buckets) == 0 || len(calendar.Buckets[0].Items) == 0 {
		t.Fatalf("expected past-due bucket to contain review item: %#v", calendar)
	}
}
