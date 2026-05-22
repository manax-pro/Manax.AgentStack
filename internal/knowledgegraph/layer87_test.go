package knowledgegraph

import "testing"

// TestLayer87GuidedSearchMapsRelationshipAndCategoryPhrases verifies beginner wording for social links and categories.
func TestLayer87GuidedSearchMapsRelationshipAndCategoryPhrases(t *testing.T) {
	relationship := SearchQuery{Text: "show social connections"}
	applyGuidedSearchIntent(&relationship)
	if relationship.Kind != NodeRelationship || relationship.Predicate != EdgeRelatedAs {
		t.Fatalf("relationship phrase was not mapped to relationship browsing: %+v", relationship)
	}
	category := SearchQuery{Text: "who belongs to which categories"}
	applyGuidedSearchIntent(&category)
	if category.Kind != NodeOntologyFacet || category.Predicate != EdgeHasFacet {
		t.Fatalf("category phrase was not mapped to facet browsing: %+v", category)
	}
}
