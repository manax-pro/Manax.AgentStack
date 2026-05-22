package knowledgegraph

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

const (
	// SourceFactReviewAuditFormatJSON encodes the complete review-audit bundle as formatted JSON.
	SourceFactReviewAuditFormatJSON = "json"
	// SourceFactReviewAuditFormatJSONL encodes the manifest and task rows as newline-delimited JSON records.
	SourceFactReviewAuditFormatJSONL = "jsonl"
	// SourceFactReviewAuditFormatCSV encodes a compact spreadsheet-friendly task ledger.
	SourceFactReviewAuditFormatCSV = "csv"
)

// SourceFactReviewDecisionAuditExportRequest filters and formats the KG source-fact review decision audit bundle.
type SourceFactReviewDecisionAuditExportRequest struct {
	// Status optionally restricts exported rows to pending_review, accepted, reverted, or needs_followup.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts exported rows to low, moderate, high, or destructive tasks.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts exported rows to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts exported rows to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts the export to an explicit set of task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Format is json, jsonl, or csv.
	Format string `json:"format,omitempty"`
	// Limit bounds the number of audit rows and retained evidence sections.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator surface requesting the export.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for why this export was created.
	Note string `json:"note,omitempty"`
}

// SourceFactReviewDecisionAuditBundle is a hash-sealed local export of source-fact review decisions and evidence.
type SourceFactReviewDecisionAuditBundle struct {
	// Manifest stores bundle-level metadata, filters, counters, and integrity digests.
	Manifest SourceFactReviewDecisionAuditManifest `json:"manifest"`
	// Rows contains deterministic task-level audit entries ordered by review severity and recency.
	Rows []SourceFactReviewDecisionAuditRow `json:"rows"`
	// RegressionFixtures contains compact fixtures that can be used to detect future KG rebuild drift.
	RegressionFixtures []SourceFactReviewRegressionFixture `json:"regression_fixtures"`
	// Findings contains deterministic warnings and export interpretation notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewDecisionAuditManifest stores export-level provenance and integrity metadata.
type SourceFactReviewDecisionAuditManifest struct {
	// GeneratedAt is the UTC time when the audit bundle was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Format is the normalized requested export format.
	Format string `json:"format"`
	// Actor identifies the UI, CLI, importer, or operator surface that requested the export.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation for the export.
	Note string `json:"note,omitempty"`
	// Request stores the normalized filters used for the export.
	Request SourceFactReviewDecisionAuditExportRequest `json:"request"`
	// TotalWorkspaceTasks is the number of queued source-fact edit impact tasks in the graph workspace.
	TotalWorkspaceTasks int `json:"total_workspace_tasks"`
	// ExportedRows is the number of task rows included in the bounded export.
	ExportedRows int `json:"exported_rows"`
	// ByStatus counts exported rows by queue status.
	ByStatus map[string]int `json:"by_status"`
	// BySeverity counts exported rows by dashboard severity.
	BySeverity map[string]int `json:"by_severity"`
	// BundleDigest is a SHA-256 digest over the normalized manifest and row hash chain.
	BundleDigest string `json:"bundle_digest"`
	// HashAlgorithm identifies the local integrity hash used by RowHash and BundleDigest.
	HashAlgorithm string `json:"hash_algorithm"`
	// ChainTipHash is the hash of the last exported row in the deterministic row chain.
	ChainTipHash string `json:"chain_tip_hash,omitempty"`
	// Interpretation states the security boundary of the local export digest.
	Interpretation string `json:"interpretation"`
}

// SourceFactReviewDecisionAuditRow is one evidence-backed review-decision row in a local audit bundle.
type SourceFactReviewDecisionAuditRow struct {
	// Sequence is the one-based row order used in the hash chain and exported CSV.
	Sequence int `json:"sequence"`
	// RowHash is a SHA-256 digest over this row's canonical review payload and PreviousRowHash.
	RowHash string `json:"row_hash"`
	// PreviousRowHash links this row to the previous exported row for tamper-evident local review.
	PreviousRowHash string `json:"previous_row_hash,omitempty"`
	// TaskID identifies the queued source-fact edit impact task.
	TaskID string `json:"task_id"`
	// Status is the task status at export time.
	Status string `json:"status"`
	// Severity is the dashboard severity at export time.
	Severity string `json:"severity"`
	// RecordID identifies the changed people-memory record.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact edited source-fact path.
	FactPath string `json:"fact_path"`
	// Action records the original source-fact edit action.
	Action string `json:"action"`
	// ObjectID identifies the graph object that initiated the source-fact edit, when known.
	ObjectID string `json:"object_id,omitempty"`
	// BeforeValue is the source-fact scalar value before the edit.
	BeforeValue string `json:"before_value,omitempty"`
	// AfterValue is the source-fact scalar value after the edit.
	AfterValue string `json:"after_value,omitempty"`
	// ReviewActor identifies the operator or subsystem that last reviewed this task.
	ReviewActor string `json:"review_actor,omitempty"`
	// ReviewNote stores the latest bounded review explanation.
	ReviewNote string `json:"review_note,omitempty"`
	// ReviewHistory stores chronological review status transitions.
	ReviewHistory []SourceFactEditImpactReviewEvent `json:"review_history,omitempty"`
	// EvidenceCount is the number of source evidence snippets included in the drilldown.
	EvidenceCount int `json:"evidence_count"`
	// VerificationHistoryCount is the number of source review-history events included in the drilldown.
	VerificationHistoryCount int `json:"verification_history_count"`
	// EvidenceDigest is a SHA-256 digest over the retained source evidence snippets.
	EvidenceDigest string `json:"evidence_digest,omitempty"`
	// VerificationHistoryDigest is a SHA-256 digest over the retained verification-history events.
	VerificationHistoryDigest string `json:"verification_history_digest,omitempty"`
	// GraphImpactSummary stores compact before/after graph change counters.
	GraphImpactSummary SourceFactReviewGraphImpactSummary `json:"graph_impact_summary"`
	// DecisionReasons explains the deterministic review recommendation visible in the drilldown panel.
	DecisionReasons []string `json:"decision_reasons,omitempty"`
	// DrilldownFindings contains deterministic evidence and provenance warnings.
	DrilldownFindings []string `json:"drilldown_findings,omitempty"`
	// SourceRecord stores the current exact source fact and bounded evidence context, when still resolvable.
	SourceRecord *SourceFactReviewSourceRecord `json:"source_record,omitempty"`
}

// SourceFactReviewGraphImpactSummary contains compact graph before/after counters for CSV and regression fixtures.
type SourceFactReviewGraphImpactSummary struct {
	// ChangeCount is the total number of added, removed, and updated graph objects.
	ChangeCount int `json:"change_count"`
	// AddedNodes counts graph nodes added by the source-fact edit.
	AddedNodes int `json:"added_nodes"`
	// RemovedNodes counts graph nodes removed by the source-fact edit.
	RemovedNodes int `json:"removed_nodes"`
	// UpdatedNodes counts graph nodes updated by the source-fact edit.
	UpdatedNodes int `json:"updated_nodes"`
	// AddedEdges counts graph edges added by the source-fact edit.
	AddedEdges int `json:"added_edges"`
	// RemovedEdges counts graph edges removed by the source-fact edit.
	RemovedEdges int `json:"removed_edges"`
	// UpdatedEdges counts graph edges updated by the source-fact edit.
	UpdatedEdges int `json:"updated_edges"`
}

// SourceFactReviewRegressionFixture stores compact invariants for future KG rebuild regression tests.
type SourceFactReviewRegressionFixture struct {
	// FixtureID is a deterministic local fixture identifier derived from the task id and row hash.
	FixtureID string `json:"fixture_id"`
	// TaskID identifies the source-fact edit impact task represented by this fixture.
	TaskID string `json:"task_id"`
	// RowHash links the fixture to the full audit row payload.
	RowHash string `json:"row_hash"`
	// RecordID identifies the source people-memory record.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact source-fact path.
	FactPath string `json:"fact_path"`
	// Status is the task status captured by the export.
	Status string `json:"status"`
	// Severity is the dashboard severity captured by the export.
	Severity string `json:"severity"`
	// Action records the original source-fact edit action.
	Action string `json:"action"`
	// BeforeValue is the expected source-fact value before the edit.
	BeforeValue string `json:"before_value,omitempty"`
	// AfterValue is the expected source-fact value after the edit.
	AfterValue string `json:"after_value,omitempty"`
	// ImpactSummary stores expected graph-impact counters for future drift detection.
	ImpactSummary SourceFactReviewGraphImpactSummary `json:"impact_summary"`
	// EvidenceDigest is the digest of retained evidence snippets at export time.
	EvidenceDigest string `json:"evidence_digest,omitempty"`
	// VerificationHistoryDigest is the digest of retained verification-history events at export time.
	VerificationHistoryDigest string `json:"verification_history_digest,omitempty"`
}

// SourceFactReviewAuditEncodedExport contains bytes and HTTP metadata for one encoded audit bundle.
type SourceFactReviewAuditEncodedExport struct {
	// Format is the normalized export format.
	Format string `json:"format"`
	// MIMEType is the HTTP response content type for Data.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred download extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded export body.
	Data []byte `json:"-"`
}

// SourceFactReviewDecisionAuditExport returns a hash-sealed review-decision export over the current graph and people workspaces.
func (s *Store) SourceFactReviewDecisionAuditExport(source people.Workspace, request SourceFactReviewDecisionAuditExportRequest) (SourceFactReviewDecisionAuditBundle, error) {
	if s == nil {
		return SourceFactReviewDecisionAuditBundle{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactReviewDecisionAuditBundle{}, err
	}
	return BuildSourceFactReviewDecisionAuditExport(workspace, source, request), nil
}

// BuildSourceFactReviewDecisionAuditExport builds a deterministic local audit bundle without mutating stores.
func BuildSourceFactReviewDecisionAuditExport(graph Workspace, source people.Workspace, request SourceFactReviewDecisionAuditExportRequest) SourceFactReviewDecisionAuditBundle {
	graph.ensure()
	request = normalizeSourceFactReviewDecisionAuditExportRequest(request)
	dashboardRequest := SourceFactEditReviewDashboardRequest{Status: request.Status, Severity: request.Severity, RecordID: request.RecordID, FactPath: request.FactPath, Limit: request.Limit, TaskIDs: request.TaskIDs}
	dashboard := BuildSourceFactEditReviewDashboard(graph, dashboardRequest)
	bundle := SourceFactReviewDecisionAuditBundle{Manifest: SourceFactReviewDecisionAuditManifest{GeneratedAt: time.Now().UTC(), Format: request.Format, Actor: request.Actor, Note: request.Note, Request: request, TotalWorkspaceTasks: len(graph.SourceFactEditImpactTasks), ByStatus: map[string]int{}, BySeverity: map[string]int{}, HashAlgorithm: "sha256", Interpretation: "Local hash-sealed audit export. BundleDigest and RowHash provide tamper evidence for this file; they are not a remote notarization or external legal signature."}}
	previousHash := ""
	for _, row := range dashboard.Tasks {
		if len(bundle.Rows) >= request.Limit {
			break
		}
		drilldown := BuildSourceFactReviewEvidenceDrilldown(graph, source, SourceFactReviewDrilldownRequest{TaskID: row.TaskID, ObjectID: row.ObjectID, RecordID: row.RecordID, FactPath: row.FactPath, Limit: request.Limit})
		auditRow := buildSourceFactReviewDecisionAuditRow(len(bundle.Rows)+1, previousHash, row, drilldown)
		previousHash = auditRow.RowHash
		bundle.Rows = append(bundle.Rows, auditRow)
		bundle.RegressionFixtures = append(bundle.RegressionFixtures, buildSourceFactReviewRegressionFixture(auditRow))
		bundle.Manifest.ByStatus[auditRow.Status]++
		bundle.Manifest.BySeverity[auditRow.Severity]++
	}
	bundle.Manifest.ExportedRows = len(bundle.Rows)
	bundle.Manifest.ChainTipHash = previousHash
	bundle.Manifest.BundleDigest = sourceFactReviewBundleDigest(bundle.Manifest, bundle.Rows)
	appendSourceFactReviewAuditFindings(&bundle, dashboard)
	return bundle
}

// EncodeSourceFactReviewDecisionAuditExport renders an audit bundle as JSON, JSONL, or CSV bytes.
func EncodeSourceFactReviewDecisionAuditExport(bundle SourceFactReviewDecisionAuditBundle, format string) (SourceFactReviewAuditEncodedExport, error) {
	format = normalizeSourceFactReviewAuditFormat(format)
	switch format {
	case SourceFactReviewAuditFormatJSON:
		data, err := json.MarshalIndent(bundle, "", "  ")
		if err != nil {
			return SourceFactReviewAuditEncodedExport{}, err
		}
		return SourceFactReviewAuditEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SourceFactReviewAuditFormatJSONL:
		data, err := encodeSourceFactReviewAuditJSONL(bundle)
		if err != nil {
			return SourceFactReviewAuditEncodedExport{}, err
		}
		return SourceFactReviewAuditEncodedExport{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: data}, nil
	case SourceFactReviewAuditFormatCSV:
		data, err := encodeSourceFactReviewAuditCSV(bundle)
		if err != nil {
			return SourceFactReviewAuditEncodedExport{}, err
		}
		return SourceFactReviewAuditEncodedExport{Format: format, MIMEType: "text/csv; charset=utf-8", FileExtension: "csv", Data: data}, nil
	default:
		return SourceFactReviewAuditEncodedExport{}, fmt.Errorf("unsupported review audit export format %q", format)
	}
}

func buildSourceFactReviewDecisionAuditRow(sequence int, previousHash string, dashboardRow SourceFactEditReviewTask, drilldown SourceFactReviewEvidenceDrilldownReport) SourceFactReviewDecisionAuditRow {
	row := SourceFactReviewDecisionAuditRow{
		Sequence:                 sequence,
		PreviousRowHash:          previousHash,
		TaskID:                   dashboardRow.TaskID,
		Status:                   dashboardRow.Status,
		Severity:                 dashboardRow.Severity,
		RecordID:                 dashboardRow.RecordID,
		FactPath:                 dashboardRow.FactPath,
		Action:                   dashboardRow.Action,
		ObjectID:                 dashboardRow.ObjectID,
		BeforeValue:              dashboardRow.BeforeValue,
		AfterValue:               dashboardRow.AfterValue,
		ReviewActor:              dashboardRow.Task.ReviewActor,
		ReviewNote:               dashboardRow.Task.ReviewNote,
		ReviewHistory:            append([]SourceFactEditImpactReviewEvent(nil), dashboardRow.Task.ReviewHistory...),
		GraphImpactSummary:       sourceFactReviewImpactSummary(dashboardRow),
		DecisionReasons:          append([]string(nil), drilldown.DecisionPanel.Reasons...),
		DrilldownFindings:        append([]string(nil), drilldown.Findings...),
		EvidenceCount:            0,
		VerificationHistoryCount: 0,
	}
	if drilldown.SourceRecord != nil {
		record := *drilldown.SourceRecord
		row.SourceRecord = &record
		row.EvidenceCount = len(record.Evidence)
		row.VerificationHistoryCount = len(record.VerificationHistory)
		row.EvidenceDigest = digestJSON(record.Evidence)
		row.VerificationHistoryDigest = digestJSON(record.VerificationHistory)
	}
	row.RowHash = sourceFactReviewRowDigest(row)
	return row
}

func buildSourceFactReviewRegressionFixture(row SourceFactReviewDecisionAuditRow) SourceFactReviewRegressionFixture {
	return SourceFactReviewRegressionFixture{FixtureID: "kg-review-fixture:" + shortDigest(row.TaskID+":"+row.RowHash), TaskID: row.TaskID, RowHash: row.RowHash, RecordID: row.RecordID, FactPath: row.FactPath, Status: row.Status, Severity: row.Severity, Action: row.Action, BeforeValue: row.BeforeValue, AfterValue: row.AfterValue, ImpactSummary: row.GraphImpactSummary, EvidenceDigest: row.EvidenceDigest, VerificationHistoryDigest: row.VerificationHistoryDigest}
}

func sourceFactReviewImpactSummary(row SourceFactEditReviewTask) SourceFactReviewGraphImpactSummary {
	return SourceFactReviewGraphImpactSummary{ChangeCount: row.ChangeCount, AddedNodes: row.AddedNodes, RemovedNodes: row.RemovedNodes, UpdatedNodes: row.UpdatedNodes, AddedEdges: row.AddedEdges, RemovedEdges: row.RemovedEdges, UpdatedEdges: row.UpdatedEdges}
}

func normalizeSourceFactReviewDecisionAuditExportRequest(request SourceFactReviewDecisionAuditExportRequest) SourceFactReviewDecisionAuditExportRequest {
	if strings.TrimSpace(request.Status) != "" {
		request.Status = normalizeSourceFactImpactStatus(request.Status)
	}
	request.Severity = normalizeSourceFactReviewSeverity(request.Severity)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.TaskIDs = normalizeReviewTaskIDs(request.TaskIDs)
	request.Format = normalizeSourceFactReviewAuditFormat(request.Format)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	return request
}

func normalizeSourceFactReviewAuditFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case SourceFactReviewAuditFormatJSONL:
		return SourceFactReviewAuditFormatJSONL
	case SourceFactReviewAuditFormatCSV:
		return SourceFactReviewAuditFormatCSV
	default:
		return SourceFactReviewAuditFormatJSON
	}
}

func sourceFactReviewRowDigest(row SourceFactReviewDecisionAuditRow) string {
	clone := row
	clone.RowHash = ""
	return digestJSON(clone)
}

func sourceFactReviewBundleDigest(manifest SourceFactReviewDecisionAuditManifest, rows []SourceFactReviewDecisionAuditRow) string {
	clone := manifest
	clone.BundleDigest = ""
	payload := struct {
		Manifest SourceFactReviewDecisionAuditManifest `json:"manifest"`
		Rows     []SourceFactReviewDecisionAuditRow    `json:"rows"`
	}{Manifest: clone, Rows: rows}
	return digestJSON(payload)
}

func digestJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "sha256:error"
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func shortDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:8])
}

func encodeSourceFactReviewAuditJSONL(bundle SourceFactReviewDecisionAuditBundle) ([]byte, error) {
	var buf bytes.Buffer
	manifestLine := struct {
		RecordType string                                `json:"record_type"`
		Manifest   SourceFactReviewDecisionAuditManifest `json:"manifest"`
	}{RecordType: "manifest", Manifest: bundle.Manifest}
	if err := writeJSONLRecord(&buf, manifestLine); err != nil {
		return nil, err
	}
	for _, row := range bundle.Rows {
		line := struct {
			RecordType string                           `json:"record_type"`
			Row        SourceFactReviewDecisionAuditRow `json:"row"`
		}{RecordType: "review_decision", Row: row}
		if err := writeJSONLRecord(&buf, line); err != nil {
			return nil, err
		}
	}
	for _, fixture := range bundle.RegressionFixtures {
		line := struct {
			RecordType string                            `json:"record_type"`
			Fixture    SourceFactReviewRegressionFixture `json:"fixture"`
		}{RecordType: "regression_fixture", Fixture: fixture}
		if err := writeJSONLRecord(&buf, line); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func writeJSONLRecord(buf *bytes.Buffer, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	buf.Write(data)
	buf.WriteByte('\n')
	return nil
}

func encodeSourceFactReviewAuditCSV(bundle SourceFactReviewDecisionAuditBundle) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	headers := []string{"sequence", "task_id", "status", "severity", "record_id", "fact_path", "action", "object_id", "before_value", "after_value", "review_actor", "change_count", "added_nodes", "removed_nodes", "updated_nodes", "added_edges", "removed_edges", "updated_edges", "evidence_count", "verification_history_count", "row_hash", "previous_row_hash", "bundle_digest"}
	if err := writer.Write(headers); err != nil {
		return nil, err
	}
	for _, row := range bundle.Rows {
		record := []string{fmt.Sprintf("%d", row.Sequence), row.TaskID, row.Status, row.Severity, row.RecordID, row.FactPath, row.Action, row.ObjectID, row.BeforeValue, row.AfterValue, row.ReviewActor, fmt.Sprintf("%d", row.GraphImpactSummary.ChangeCount), fmt.Sprintf("%d", row.GraphImpactSummary.AddedNodes), fmt.Sprintf("%d", row.GraphImpactSummary.RemovedNodes), fmt.Sprintf("%d", row.GraphImpactSummary.UpdatedNodes), fmt.Sprintf("%d", row.GraphImpactSummary.AddedEdges), fmt.Sprintf("%d", row.GraphImpactSummary.RemovedEdges), fmt.Sprintf("%d", row.GraphImpactSummary.UpdatedEdges), fmt.Sprintf("%d", row.EvidenceCount), fmt.Sprintf("%d", row.VerificationHistoryCount), row.RowHash, row.PreviousRowHash, bundle.Manifest.BundleDigest}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func appendSourceFactReviewAuditFindings(bundle *SourceFactReviewDecisionAuditBundle, dashboard SourceFactEditReviewDashboardReport) {
	if bundle == nil {
		return
	}
	if bundle.Manifest.ExportedRows == 0 {
		bundle.Findings = append(bundle.Findings, "No source-fact review decision rows matched the export filter.")
		return
	}
	if dashboard.ManualReviewRequired > 0 {
		bundle.Findings = append(bundle.Findings, "The exported dashboard scope includes tasks that require individual evidence review before acceptance.")
	}
	if dashboard.DestructivePending > 0 {
		bundle.Findings = append(bundle.Findings, "The exported dashboard scope includes destructive pending tasks; retain the JSON or JSONL bundle before rollback or source correction.")
	}
	if len(bundle.RegressionFixtures) > 0 {
		bundle.Findings = append(bundle.Findings, "Regression fixtures capture source-fact values, evidence digests, and graph-impact counters for future KG rebuild drift checks.")
	}
}

func sortedAuditRows(rows []SourceFactReviewDecisionAuditRow) []SourceFactReviewDecisionAuditRow {
	rows = append([]SourceFactReviewDecisionAuditRow(nil), rows...)
	sort.SliceStable(rows, func(left int, right int) bool {
		if rows[left].Sequence != rows[right].Sequence {
			return rows[left].Sequence < rows[right].Sequence
		}
		return rows[left].TaskID < rows[right].TaskID
	})
	return rows
}
