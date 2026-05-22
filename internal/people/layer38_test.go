package people

import "testing"

func TestRetentionPolicyPresetsAreDeterministicAndCloned(t *testing.T) {
	first, ok := RetentionPresetByID("strict_private")
	if !ok {
		t.Fatal("expected strict_private preset")
	}
	first.FieldRetention["contacts"] = "keep"
	second, ok := RetentionPresetByID("strict_private")
	if !ok {
		t.Fatal("expected strict_private preset on second lookup")
	}
	if second.FieldRetention["contacts"] != "erase_90d" {
		t.Fatalf("preset map was not cloned: %#v", second.FieldRetention)
	}
}

func TestApplyRetentionBulkDecisionUsesPresetWithoutErasingData(t *testing.T) {
	record := NormalizeRecord(PersonRecord{ID: "alice", DisplayName: "Alice", EntityKind: EntityKindPerson, VerificationStatus: VerifiedStatus, Confidence: 1, Source: "manual", Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}, PrivacyPolicy: PrivacyPolicy{Retention: "keep", FieldRetention: map[string]string{"contacts": "keep"}}})
	store := newLayer37Store(t, Workspace{Records: []PersonRecord{record}})
	result, err := store.ApplyRetentionBulkDecision(RetentionBulkDecision{RecordIDs: []string{"alice"}, PresetID: "strict_private"}, "test", "apply preset")
	if err != nil {
		t.Fatalf("ApplyRetentionBulkDecision failed: %v", err)
	}
	if result.UpdatedRecords != 1 || result.UpdatedFields == 0 {
		t.Fatalf("expected one updated record and field changes: %#v", result)
	}
	stored := result.Workspace.Records[0]
	if len(stored.Contacts) != 1 {
		t.Fatalf("bulk policy update must not erase contacts: %#v", stored)
	}
	if stored.PrivacyPolicy.Sensitivity != "restricted" || stored.PrivacyPolicy.FieldRetention["contacts"] != "erase_90d" {
		t.Fatalf("preset was not applied: %#v", stored.PrivacyPolicy)
	}
}

func TestEntityLinkingGateFailsUnsafeFalseMerge(t *testing.T) {
	cases := []EntityLinkEvaluationCase{
		{ID: "same", SameEntity: true, Left: PersonRecord{DisplayName: "Alice", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}, Right: PersonRecord{DisplayName: "Alice", EntityKind: EntityKindPerson, Contacts: []ContactPoint{{Kind: "email", Value: "alice@example.com"}}}},
		{ID: "unsafe", SameEntity: false, Left: PersonRecord{DisplayName: "Bob", EntityKind: EntityKindPerson, Organization: "Example"}, Right: PersonRecord{DisplayName: "Bob", EntityKind: EntityKindPerson, Organization: "Example"}},
	}
	result := EvaluateEntityLinkingGate(cases, 0.5, 0.01, EntityLinkGateThresholds{MinPrecision: 0.99, MaxFalseMergeRate: 0.01, MinTotal: 2})
	if result.Passed {
		t.Fatalf("expected gate to fail unsafe merge regression: %#v", result)
	}
	if len(result.Violations) == 0 {
		t.Fatalf("expected gate violations: %#v", result)
	}
}
