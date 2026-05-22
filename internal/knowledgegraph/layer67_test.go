package knowledgegraph

import (
	"path/filepath"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer67ImpactQueueSurvivesRebuildAndStatusUpdate(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(filepath.Join(dir, "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	before := Workspace{Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice"}}}
	after := Workspace{Nodes: []Node{{ID: "person:alice", Kind: NodePerson, Label: "Alice"}, {ID: "profession:engineer", Kind: NodeProfession, Label: "engineer"}}}
	impact := BuildGraphImpactReport(before, after, "person:alice", 50)
	edit := people.SourceFactEditResult{Changed: true, RecordID: "alice", FactPath: "profession", Action: people.SourceFactEditActionEdit, BeforeFact: people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "developer", DisplayText: "profession: developer", Present: true}, AfterFact: people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "engineer", DisplayText: "profession: engineer", Present: true}, BeforeRecord: people.PersonRecord{ID: "alice"}, AfterRecord: people.PersonRecord{ID: "alice"}}
	task, err := store.RecordSourceFactEditImpactTask(edit, impact, "person:alice", "test", "queue impact")
	if err != nil {
		t.Fatalf("RecordSourceFactEditImpactTask failed: %v", err)
	}
	peopleWorkspace := people.Workspace{Records: []people.PersonRecord{{ID: "alice", DisplayName: "Alice", Profession: "engineer", VerificationStatus: people.VerifiedStatus, EntityKind: people.EntityKindPerson, Confidence: 1, Source: "manual"}}}
	if _, err := store.RebuildFromPeople(peopleWorkspace); err != nil {
		t.Fatalf("RebuildFromPeople failed: %v", err)
	}
	report, err := store.SourceFactEditImpactQueue(20)
	if err != nil {
		t.Fatalf("SourceFactEditImpactQueue failed: %v", err)
	}
	if report.TotalTasks != 1 || report.PendingReview != 1 || report.Tasks[0].ID != task.ID || !report.Tasks[0].Rollback.Available {
		t.Fatalf("unexpected queue report: %#v", report)
	}
	updated, err := store.UpdateSourceFactEditImpactTaskStatus(SourceFactEditImpactStatusUpdate{TaskID: task.ID, Status: SourceFactImpactStatusAccepted, Actor: "reviewer", Note: "accepted", Confirmed: true, ConfirmationPhrase: SourceFactImpactReviewConfirmationPhrase})
	if err != nil {
		t.Fatalf("UpdateSourceFactEditImpactTaskStatus failed: %v", err)
	}
	if updated.Status != SourceFactImpactStatusAccepted || len(updated.ReviewHistory) < 2 {
		t.Fatalf("unexpected updated task: %#v", updated)
	}
}

func TestLayer67ImpactQueueRejectsUnconfirmedStatus(t *testing.T) {
	task := NewSourceFactEditImpactTask(people.SourceFactEditResult{Changed: true, RecordID: "alice", FactPath: "profession", Action: people.SourceFactEditActionEdit, BeforeFact: people.SourceFactValue{FactPath: "profession", Value: "a", Present: true}, AfterFact: people.SourceFactValue{FactPath: "profession", Value: "b", Present: true}}, GraphImpactReport{}, "person:alice", "test", "", time.Now().UTC())
	workspace := Workspace{SourceFactEditImpactTasks: []SourceFactEditImpactTask{task}}
	report := BuildSourceFactEditImpactQueueReport(workspace, 10)
	if report.TotalTasks != 1 || report.RollbackAvailable != 1 || len(report.Findings) == 0 {
		t.Fatalf("unexpected report: %#v", report)
	}
}
