package knowledgegraph

import (
	"strings"
	"testing"
	"time"

	"manax/agent-stack/internal/people"
)

func TestLayer71AuditReplayReportsStableAndChangedEvidence(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20, Format: SourceFactReviewAuditFormatJSON})

	report, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("BuildSourceFactReviewAuditReplayReport failed: %v", err)
	}
	if report.CheckedFixtures != 1 || report.Stable != 1 || !report.BundleIntegrity.RowChainValid || !report.BundleIntegrity.BundleDigestValid {
		t.Fatalf("expected stable replay with valid bundle integrity: %#v", report)
	}

	changedEvidence := layer71SourceWorkspace(now, "Alice later supplied a richer engineering evidence snippet.")
	drifted, err := BuildSourceFactReviewAuditReplayReport(graph, changedEvidence, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("BuildSourceFactReviewAuditReplayReport changed evidence failed: %v", err)
	}
	if drifted.ChangedEvidence != 1 || drifted.Items[0].Outcome != SourceFactAuditReplayOutcomeChangedEvidence {
		t.Fatalf("expected changed evidence replay outcome: %#v", drifted)
	}
}

func TestLayer71AuditReplayDetectsMissingTaskAndTamperedBundle(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20})
	if len(bundle.Rows) != 1 {
		t.Fatalf("expected one row: %#v", bundle)
	}
	bundle.Rows[0].AfterValue = "tampered"

	emptyGraph := BuildFromPeople(source, 100, 100)
	report, err := BuildSourceFactReviewAuditReplayReport(emptyGraph, source, SourceFactReviewAuditReplayRequest{Bundle: &bundle, Limit: 20})
	if err != nil {
		t.Fatalf("BuildSourceFactReviewAuditReplayReport failed: %v", err)
	}
	if report.MissingTask != 1 || report.BundleIntegrity.RowChainValid || report.BundleIntegrity.BundleDigestValid {
		t.Fatalf("expected missing task and invalid bundle integrity: %#v", report)
	}
}

func TestLayer71AuditReplayDecodesJSONL(t *testing.T) {
	now := time.Now().UTC()
	source := layer71SourceWorkspace(now, "Alice said she is an engineer.")
	graph := layer71GraphWithTask(source, now)
	bundle := BuildSourceFactReviewDecisionAuditExport(graph, source, SourceFactReviewDecisionAuditExportRequest{Limit: 20, Format: SourceFactReviewAuditFormatJSONL})
	encoded, err := EncodeSourceFactReviewDecisionAuditExport(bundle, SourceFactReviewAuditFormatJSONL)
	if err != nil {
		t.Fatalf("EncodeSourceFactReviewDecisionAuditExport failed: %v", err)
	}
	decoded, err := DecodeSourceFactReviewDecisionAuditExport(encoded.Data, SourceFactReviewAuditFormatJSONL)
	if err != nil {
		t.Fatalf("DecodeSourceFactReviewDecisionAuditExport failed: %v", err)
	}
	if decoded.Manifest.ExportedRows != 1 || len(decoded.Rows) != 1 || len(decoded.RegressionFixtures) != 1 {
		t.Fatalf("unexpected decoded bundle: %#v", decoded)
	}
	report, err := BuildSourceFactReviewAuditReplayReport(graph, source, SourceFactReviewAuditReplayRequest{EncodedExport: string(encoded.Data), EncodedFormat: SourceFactReviewAuditFormatJSONL, Limit: 20})
	if err != nil {
		t.Fatalf("encoded replay failed: %v", err)
	}
	if report.Stable != 1 {
		t.Fatalf("expected encoded replay to be stable: %#v", report)
	}
	_, err = DecodeSourceFactReviewDecisionAuditExport([]byte("task_id,row_hash\n"), SourceFactReviewAuditFormatCSV)
	if err == nil || !strings.Contains(err.Error(), "omits full replay provenance") {
		t.Fatalf("expected CSV replay decode to be rejected, got %v", err)
	}
}

func layer71SourceWorkspace(now time.Time, evidence string) people.Workspace {
	record := people.NormalizeRecord(people.PersonRecord{
		ID:                 "alice",
		EntityKind:         people.EntityKindPerson,
		DisplayName:        "Alice Example",
		Profession:         "engineer",
		VerificationStatus: people.DefaultVerificationStatus,
		Confidence:         1,
		Source:             "manual",
		Evidence:           []people.EvidenceItem{{Timestamp: now, Source: "manual", Path: "/manax/people", TextPreview: evidence}},
		VerificationHistory: []people.VerificationEvent{{
			Timestamp: now,
			Status:    people.DefaultVerificationStatus,
			Actor:     "test",
			Note:      "source reviewed",
		}},
	})
	return people.Workspace{Records: []people.PersonRecord{record}}
}

func layer71GraphWithTask(source people.Workspace, now time.Time) Workspace {
	graph := BuildFromPeople(source, 100, 100)
	task := NewSourceFactEditImpactTask(people.SourceFactEditResult{
		Changed:      true,
		RecordID:     "alice",
		FactPath:     "profession",
		Action:       people.SourceFactEditActionEdit,
		BeforeFact:   people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "developer", DisplayText: "profession: developer", Present: true},
		AfterFact:    people.SourceFactValue{FactPath: "profession", FactKind: "record_field", Value: "engineer", DisplayText: "profession: engineer", Present: true},
		BeforeRecord: people.PersonRecord{ID: "alice"},
		AfterRecord:  source.Records[0],
	}, GraphImpactReport{UpdatedNodes: []NodeImpactChange{{Before: Node{ID: "profession:developer"}, After: Node{ID: "profession:engineer"}}}}, "person:alice", "test", "audit", now)
	graph.SourceFactEditImpactTasks = []SourceFactEditImpactTask{task}
	return graph
}
