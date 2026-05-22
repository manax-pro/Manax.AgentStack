package knowledgegraph

import (
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer69EvidenceDrilldownResolvesTaskFactEvidenceAndDecision(t *testing.T) {
	now := time.Now().UTC()
	record := people.NormalizeRecord(people.PersonRecord{
		ID:                 "alice",
		EntityKind:         people.EntityKindPerson,
		DisplayName:        "Alice Example",
		Profession:         "engineer",
		VerificationStatus: people.DefaultVerificationStatus,
		Confidence:         0.91,
		Source:             "manual",
		Evidence: []people.EvidenceItem{{
			Timestamp:   now,
			Source:      "manual_note",
			Path:        "/manax/people",
			TextPreview: "Alice explicitly said she is an engineer.",
		}},
		VerificationHistory: []people.VerificationEvent{{
			Timestamp: now,
			Status:    people.DefaultVerificationStatus,
			Actor:     "test",
			Note:      "queued for review",
		}},
	})
	source := people.Workspace{Records: []people.PersonRecord{record}}
	graph := BuildFromPeople(source, 100, 100)
	task := NewSourceFactEditImpactTask(people.SourceFactEditResult{
		Changed:  true,
		RecordID: "alice",
		FactPath: "profession",
		Action:   people.SourceFactEditActionEdit,
		BeforeFact: people.SourceFactValue{
			FactPath:    "profession",
			FactKind:    "record_field",
			DisplayText: "profession: developer",
			Value:       "developer",
			Present:     true,
		},
		AfterFact: people.SourceFactValue{
			FactPath:    "profession",
			FactKind:    "record_field",
			DisplayText: "profession: engineer",
			Value:       "engineer",
			Present:     true,
		},
		BeforeRecord: people.PersonRecord{ID: "alice"},
		AfterRecord:  record,
	}, GraphImpactReport{UpdatedNodes: []NodeImpactChange{{Before: Node{ID: "node:old"}, After: Node{ID: "node:new"}}}}, "person:alice", "test", "review", now)
	graph.SourceFactEditImpactTasks = []SourceFactEditImpactTask{task}
	report := BuildSourceFactReviewEvidenceDrilldown(graph, source, SourceFactReviewDrilldownRequest{TaskID: task.ID, Limit: 20})
	if !report.TaskFound || report.Task == nil || report.DashboardRow == nil {
		t.Fatalf("expected task and dashboard row in drilldown: %#v", report)
	}
	if report.SourceRecord == nil || report.SourceRecord.CurrentFact.Value != "engineer" || len(report.SourceRecord.Evidence) != 1 || len(report.SourceRecord.VerificationHistory) != 1 {
		t.Fatalf("expected exact fact, evidence, and history: %#v", report.SourceRecord)
	}
	if report.DecisionPanel.RecommendedAction != "accept" || !report.DecisionPanel.CanAccept || !report.DecisionPanel.CanRollback {
		t.Fatalf("unexpected decision panel: %#v", report.DecisionPanel)
	}
	if report.GraphImpact == nil || len(report.GraphImpact.UpdatedNodes) != 1 {
		t.Fatalf("expected graph impact in drilldown: %#v", report.GraphImpact)
	}
}

func TestLayer69OntologyClaimBacklinkDoesNotDuplicateFacts(t *testing.T) {
	claim := people.OntologyClaim{Domain: "skills", Field: "language", Value: "go", Confidence: 0.9, Weight: 0.8, Source: "manual"}
	record := people.NormalizeRecord(people.PersonRecord{ID: "alice", EntityKind: people.EntityKindPerson, DisplayName: "Alice", OntologyClaims: []people.OntologyClaim{claim}})
	object := sourceFactGraphObject{objectType: SourceFactObjectNode, id: "claim", label: "skills:language:go", node: &Node{Kind: NodeOntologyClaim, Label: "skills:language:go", Attributes: map[string]string{"domain": "skills", "field": "language"}}}
	link := buildSourcePeopleRecordLink(record, object)
	if len(link.EditableFacts) != 1 {
		t.Fatalf("expected exactly one ontology claim fact after dedupe and duplicate-append fix, got %#v", link.EditableFacts)
	}
}
