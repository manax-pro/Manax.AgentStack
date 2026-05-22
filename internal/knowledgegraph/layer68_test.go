package knowledgegraph

import (
	"path/filepath"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer68ReviewDashboardClassifiesGroupsAndBatchAcceptsLowRisk(t *testing.T) {
	now := time.Now().UTC()
	low := newLayer68Task("alice", "profession", people.SourceFactEditActionEdit, "developer", "engineer", GraphImpactReport{AddedNodes: []Node{{ID: "profession:engineer", Kind: NodeProfession, Label: "engineer"}}}, now)
	high := newLayer68Task("alice", "preferences[0]", people.SourceFactEditActionEdit, "old", "new", GraphImpactReport{AddedNodes: []Node{{ID: "n1"}, {ID: "n2"}, {ID: "n3"}, {ID: "n4"}, {ID: "n5"}, {ID: "n6"}}}, now.Add(time.Second))
	destructive := newLayer68Task("bob", "affiliations[0]", people.SourceFactEditActionDelete, "old", "", GraphImpactReport{RemovedEdges: []Edge{{ID: "edge:old"}}}, now.Add(2*time.Second))
	workspace := Workspace{SourceFactEditImpactTasks: []SourceFactEditImpactTask{low, high, destructive}}
	report := BuildSourceFactEditReviewDashboard(workspace, SourceFactEditReviewDashboardRequest{Limit: 20})
	if report.TotalTasks != 3 || report.PendingReview != 3 || report.LowRiskPending != 1 || report.HighImpactPending != 1 || report.DestructivePending != 1 || report.BatchAcceptEligible != 1 || report.ManualReviewRequired != 2 {
		t.Fatalf("unexpected dashboard counters: %#v", report)
	}
	if len(report.Groups) < 3 || len(report.BatchAcceptEligibleTaskIDs) != 1 || report.BatchAcceptEligibleTaskIDs[0] != low.ID {
		t.Fatalf("unexpected dashboard grouping: %#v", report)
	}

	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	store.mu.Lock()
	stored, err := store.loadLocked()
	if err != nil {
		store.mu.Unlock()
		t.Fatalf("loadLocked failed: %v", err)
	}
	stored.SourceFactEditImpactTasks = []SourceFactEditImpactTask{low, high, destructive}
	if err := store.saveLocked(stored); err != nil {
		store.mu.Unlock()
		t.Fatalf("saveLocked failed: %v", err)
	}
	store.mu.Unlock()

	result, err := store.BatchAcceptLowRiskSourceFactEditReviewTasks(SourceFactEditReviewDashboardRequest{Confirmed: true, ConfirmationPhrase: SourceFactReviewDashboardConfirmationPhrase, Actor: "test", Note: "accept low risk"})
	if err != nil {
		t.Fatalf("BatchAcceptLowRiskSourceFactEditReviewTasks failed: %v", err)
	}
	if len(result.AcceptedTaskIDs) != 1 || result.AcceptedTaskIDs[0] != low.ID || result.Dashboard.PendingReview != 2 {
		t.Fatalf("unexpected batch accept result: %#v", result)
	}
	accepted, err := store.FindSourceFactEditImpactTask(low.ID)
	if err != nil {
		t.Fatalf("FindSourceFactEditImpactTask failed: %v", err)
	}
	if accepted.Status != SourceFactImpactStatusAccepted || len(accepted.ReviewHistory) < 2 {
		t.Fatalf("low-risk task was not accepted with review history: %#v", accepted)
	}
}

func TestLayer68ReviewDashboardRejectsUnconfirmedBatchAccept(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "graph.json"), 100, 100)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	_, err = store.BatchAcceptLowRiskSourceFactEditReviewTasks(SourceFactEditReviewDashboardRequest{Confirmed: false})
	if err == nil {
		t.Fatal("expected unconfirmed batch accept to fail")
	}
}

func newLayer68Task(recordID string, factPath string, action string, before string, after string, impact GraphImpactReport, now time.Time) SourceFactEditImpactTask {
	return NewSourceFactEditImpactTask(people.SourceFactEditResult{
		Changed:  true,
		RecordID: recordID,
		FactPath: factPath,
		Action:   action,
		BeforeFact: people.SourceFactValue{
			FactPath:    factPath,
			FactKind:    "record_field",
			Value:       before,
			DisplayText: factPath + ": " + before,
			Present:     true,
		},
		AfterFact: people.SourceFactValue{
			FactPath:    factPath,
			FactKind:    "record_field",
			Value:       after,
			DisplayText: factPath + ": " + after,
			Present:     after != "",
		},
		BeforeRecord: people.PersonRecord{ID: recordID},
		AfterRecord:  people.PersonRecord{ID: recordID},
	}, impact, "person:"+recordID, "test", "layer68", now)
}
