package knowledgegraph

import (
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer47GuidedSearchMapsBeginnerContactIntent(t *testing.T) {
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	graph := BuildFromPeople(people.Workspace{Version: 1, Records: []people.PersonRecord{{
		ID:                 "alice",
		DisplayName:        "Alice Petrov",
		EntityKind:         people.EntityKindPerson,
		VerificationStatus: people.VerifiedStatus,
		Contacts:           []people.ContactPoint{{Kind: "email", Value: "alice@example.test", Verified: true}},
		Confidence:         1,
		Source:             "manual",
		UpdatedAt:          now,
	}}}, 100, 100)
	plan := BuildGuidedSearchPlan(graph, "who can I contact", 20)
	if plan.PrimaryQuery.Kind != NodeContactChannel || plan.PrimaryQuery.Predicate != EdgeHasContact {
		t.Fatalf("guided search did not target contacts: %#v", plan.PrimaryQuery)
	}
	if len(plan.PrimaryResult.Nodes) == 0 || len(plan.Facets) == 0 || len(plan.NextSteps) == 0 {
		t.Fatalf("guided plan is missing UI payload: %#v", plan)
	}
}
