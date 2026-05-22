package knowledgegraph

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer70ReviewDecisionAuditExportSealsRowsAndFixtures(t *testing.T) {
	now := time.Now().UTC()
	record := people.NormalizeRecord(people.PersonRecord{
		ID:                 "alice",
		EntityKind:         people.EntityKindPerson,
		DisplayName:        "Alice Example",
		Profession:         "engineer",
		VerificationStatus: people.DefaultVerificationStatus,
		Confidence:         1,
		Source:             "manual",
		Evidence:           []people.EvidenceItem{{Timestamp: now, Source: "manual", Path: "/manax/people", TextPreview: "Alice said she is an engineer."}},
		VerificationHistory: []people.VerificationEvent{{
			Timestamp: now,
			Status:    people.DefaultVerificationStatus,
			Actor:     "test",
			Note:      "source reviewed",
		}},
	})
	source := people.Workspace{Records: []people.PersonRecord{record}}
	graph := BuildFromPeople(source, 100, 100)
	task := NewSourceFactEditImpactTask(people.SourceFactEditResult{
		Changed:      true,
		RecordID:     "alice",
		FactPath:     "profession",
		Action:       people.SourceFactEditActionEdit,
		BeforeFact:   people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "developer", DisplayText: "profession: developer", Present: true},
		AfterFact:    people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "engineer", DisplayText: "profession: engineer", Present: true},
		BeforeRecord: people.PersonRecord{ID: "alice"},
		AfterRecord:  record,
	}, GraphImpactReport{UpdatedNodes: []NodeImpactChange{{Before: Node{ID: "profession:developer"}, After: Node{ID: "profession:engineer"}}}}, "person:alice", "test", "audit", now)
	graph.SourceFactEditImpactTasks = []SourceFactEditImpactTask{task}

	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Format: SourceFactReviewAuditFormatJSONL, Limit: 20, Actor: "test", Note: "review export"})
	if bundle.Manifest.ExportedRows != 1 || bundle.Manifest.BundleDigest == "" || bundle.Manifest.ChainTipHash == "" {
		t.Fatalf("expected one hash-sealed audit row: %#v", bundle.Manifest)
	}
	if len(bundle.Rows) != 1 || bundle.Rows[0].RowHash == "" || bundle.Rows[0].EvidenceCount != 1 || bundle.Rows[0].VerificationHistoryCount != 1 {
		t.Fatalf("expected row evidence and hash metadata: %#v", bundle.Rows)
	}
	if len(bundle.RegressionFixtures) != 1 || bundle.RegressionFixtures[0].RowHash != bundle.Rows[0].RowHash {
		t.Fatalf("expected regression fixture linked to row hash: %#v", bundle.RegressionFixtures)
	}

	jsonl, err := EncodeSourceFactReviewDecisionAuditExport(bundle, SourceFactReviewAuditFormatJSONL)
	if err != nil || !strings.Contains(string(jsonl.Data), "review_decision") || !strings.Contains(string(jsonl.Data), "regression_fixture") {
		t.Fatalf("unexpected JSONL export err=%v body=%s", err, string(jsonl.Data))
	}
	csv, err := EncodeSourceFactReviewDecisionAuditExport(bundle, SourceFactReviewAuditFormatCSV)
	if err != nil || !strings.Contains(string(csv.Data), "row_hash") || !strings.Contains(string(csv.Data), "bundle_digest") {
		t.Fatalf("unexpected CSV export err=%v body=%s", err, string(csv.Data))
	}
}
