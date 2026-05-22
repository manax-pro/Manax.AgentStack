package knowledgegraph

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

const (
	// SourceFactAuditReplayOutcomeStable marks a fixture whose current task, evidence, and impact still match the exported audit row.
	SourceFactAuditReplayOutcomeStable = "stable"
	// SourceFactAuditReplayOutcomeDrifted marks a fixture whose current queue state or graph-impact counters changed.
	SourceFactAuditReplayOutcomeDrifted = "drifted"
	// SourceFactAuditReplayOutcomeMissingSource marks a fixture whose people-memory record or exact source fact no longer resolves.
	SourceFactAuditReplayOutcomeMissingSource = "missing_source"
	// SourceFactAuditReplayOutcomeChangedEvidence marks a fixture whose source evidence or verification-history digest changed without structural task drift.
	SourceFactAuditReplayOutcomeChangedEvidence = "changed_evidence"
	// SourceFactAuditReplayOutcomeMissingTask marks a fixture whose source-fact edit impact task no longer exists in the graph workspace.
	SourceFactAuditReplayOutcomeMissingTask = "missing_task"
	// SourceFactAuditReplayOutcomeInvalidFixture marks a malformed fixture that cannot be replayed deterministically.
	SourceFactAuditReplayOutcomeInvalidFixture = "invalid_fixture"
)

// SourceFactReviewAuditReplayRequest describes an audit replay or drift-check operation over exported KG review fixtures.
type SourceFactReviewAuditReplayRequest struct {
	// Bundle optionally supplies the complete audit export created by Layer 70.
	Bundle *SourceFactReviewDecisionAuditBundle `json:"bundle,omitempty"`
	// RegressionFixtures optionally supplies compact fixture rows when a full audit bundle is not available.
	RegressionFixtures []SourceFactReviewRegressionFixture `json:"regression_fixtures,omitempty"`
	// EncodedExport optionally supplies a JSON or JSONL encoded Layer 70 export for replay.
	EncodedExport string `json:"encoded_export,omitempty"`
	// EncodedFormat identifies the format used by EncodedExport. CSV is intentionally not replayable because it omits full provenance.
	EncodedFormat string `json:"encoded_format,omitempty"`
	// Status optionally restricts replay to fixtures captured for one queue status.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts replay to fixtures captured for one dashboard severity.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts replay to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts replay to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts replay to explicit source-fact impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds replay items and retained diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator surface requesting the replay.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for why the replay was created.
	Note string `json:"note,omitempty"`
}

// SourceFactReviewAuditReplayReport compares exported KG review fixtures against the current people and graph workspaces.
type SourceFactReviewAuditReplayReport struct {
	// GeneratedAt is the UTC time when the replay report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Request stores the normalized replay filters and interpretation options.
	Request SourceFactReviewAuditReplayRequest `json:"request"`
	// BundleIntegrity stores local hash-chain and bundle-digest validation results when a bundle was supplied.
	BundleIntegrity SourceFactReviewAuditBundleIntegrityReport `json:"bundle_integrity"`
	// TotalFixtures is the number of replay fixtures available after bundle or encoded export decoding.
	TotalFixtures int `json:"total_fixtures"`
	// CheckedFixtures is the number of fixtures included in this bounded replay response.
	CheckedFixtures int `json:"checked_fixtures"`
	// Stable counts fixtures that still match the current queue, source evidence, and graph-impact counters.
	Stable int `json:"stable"`
	// Drifted counts fixtures whose status, severity, source-fact value, graph-impact counters, or row hash changed.
	Drifted int `json:"drifted"`
	// MissingSource counts fixtures whose people-memory source record or exact fact path no longer resolves.
	MissingSource int `json:"missing_source"`
	// ChangedEvidence counts fixtures whose source evidence or verification history changed while the task still resolves.
	ChangedEvidence int `json:"changed_evidence"`
	// MissingTask counts fixtures whose source-fact edit impact task no longer exists in the graph workspace.
	MissingTask int `json:"missing_task"`
	// InvalidFixture counts malformed fixtures that cannot be replayed deterministically.
	InvalidFixture int `json:"invalid_fixture"`
	// ByOutcome counts replay items by stable, drifted, missing_source, changed_evidence, missing_task, or invalid_fixture.
	ByOutcome map[string]int `json:"by_outcome"`
	// Items contains bounded per-fixture replay results ordered by outcome severity and source path.
	Items []SourceFactReviewAuditReplayItem `json:"items"`
	// Findings contains deterministic replay warnings and operator interpretation notes.
	Findings []string `json:"findings,omitempty"`
	// Checklist gives repeatable operator steps for interpreting replay drift before accepting or reverting KG changes.
	Checklist []string `json:"checklist"`
}

// SourceFactReviewAuditBundleIntegrityReport validates the local hash-seal properties of an audit bundle.
type SourceFactReviewAuditBundleIntegrityReport struct {
	// Present reports whether a full audit bundle was provided or decoded.
	Present bool `json:"present"`
	// RowCount is the number of full audit rows in the bundle.
	RowCount int `json:"row_count"`
	// FixtureCount is the number of compact regression fixtures in the bundle.
	FixtureCount int `json:"fixture_count"`
	// ManifestRowsMatch reports whether Manifest.ExportedRows equals the row count.
	ManifestRowsMatch bool `json:"manifest_rows_match"`
	// RowChainValid reports whether every row hash and previous-row hash linkage still validates.
	RowChainValid bool `json:"row_chain_valid"`
	// BundleDigestValid reports whether the manifest bundle digest recalculates to the exported digest.
	BundleDigestValid bool `json:"bundle_digest_valid"`
	// FixturesMatchRows reports whether each regression fixture still points to an exported row hash.
	FixturesMatchRows bool `json:"fixtures_match_rows"`
	// ChainTipHash is the last validated row hash.
	ChainTipHash string `json:"chain_tip_hash,omitempty"`
	// ExpectedBundleDigest is the recalculated digest over the manifest and row hash chain.
	ExpectedBundleDigest string `json:"expected_bundle_digest,omitempty"`
	// ActualBundleDigest is the digest stored in the exported manifest.
	ActualBundleDigest string `json:"actual_bundle_digest,omitempty"`
	// Findings contains integrity warnings and normalization notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewAuditReplayItem is one fixture replay result against the current people and graph workspaces.
type SourceFactReviewAuditReplayItem struct {
	// Outcome is stable, drifted, missing_source, changed_evidence, missing_task, or invalid_fixture.
	Outcome string `json:"outcome"`
	// Fixture stores the exported compact regression fixture being replayed.
	Fixture SourceFactReviewRegressionFixture `json:"fixture"`
	// ExportedRow stores the full audit row when the replay input included a matching Layer 70 bundle row.
	ExportedRow *SourceFactReviewDecisionAuditRow `json:"exported_row,omitempty"`
	// CurrentTask stores the current dashboard row for the same impact task when it still resolves.
	CurrentTask *SourceFactEditReviewTask `json:"current_task,omitempty"`
	// CurrentSourceFact stores the current exact source-fact value when the people record and path still resolve.
	CurrentSourceFact *people.SourceFactValue `json:"current_source_fact,omitempty"`
	// ExpectedImpactSummary stores graph-impact counters captured by the export fixture.
	ExpectedImpactSummary SourceFactReviewGraphImpactSummary `json:"expected_impact_summary"`
	// CurrentImpactSummary stores graph-impact counters recomputed from the current queued task.
	CurrentImpactSummary SourceFactReviewGraphImpactSummary `json:"current_impact_summary"`
	// ExpectedEvidenceDigest stores the evidence digest captured by the export fixture.
	ExpectedEvidenceDigest string `json:"expected_evidence_digest,omitempty"`
	// CurrentEvidenceDigest stores the evidence digest recomputed from the current people-memory source record.
	CurrentEvidenceDigest string `json:"current_evidence_digest,omitempty"`
	// ExpectedVerificationHistoryDigest stores the verification-history digest captured by the export fixture.
	ExpectedVerificationHistoryDigest string `json:"expected_verification_history_digest,omitempty"`
	// CurrentVerificationHistoryDigest stores the verification-history digest recomputed from the current source record.
	CurrentVerificationHistoryDigest string `json:"current_verification_history_digest,omitempty"`
	// CurrentRowHash stores the full current audit row hash when a full exported row was available for comparison.
	CurrentRowHash string `json:"current_row_hash,omitempty"`
	// SourceBacklinkCount records how many current graph-to-people backlinks resolve for the task object id.
	SourceBacklinkCount int `json:"source_backlink_count,omitempty"`
	// MissingSourceIDs records graph object source identifiers that no longer resolve through the backlink report.
	MissingSourceIDs []string `json:"missing_source_ids,omitempty"`
	// Differences contains machine-readable field-level drift findings.
	Differences []SourceFactReviewAuditReplayDifference `json:"differences,omitempty"`
	// Findings contains operator-facing interpretation notes for this replay item.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewAuditReplayDifference records one expected-versus-current mismatch found during replay.
type SourceFactReviewAuditReplayDifference struct {
	// Field names the fixture, task, source, evidence, or impact field that drifted.
	Field string `json:"field"`
	// Expected is the exported fixture or audit-row value.
	Expected string `json:"expected,omitempty"`
	// Current is the value recomputed from the current workspaces.
	Current string `json:"current,omitempty"`
	// Severity is info, warning, or blocker for operator review.
	Severity string `json:"severity"`
	// Message explains the practical consequence of the mismatch.
	Message string `json:"message"`
}

// SourceFactReviewAuditReplay validates and replays exported review fixtures against the current Store snapshot.
func (s *Store) SourceFactReviewAuditReplay(source people.Workspace, request SourceFactReviewAuditReplayRequest) (SourceFactReviewAuditReplayReport, error) {
	if s == nil {
		return SourceFactReviewAuditReplayReport{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactReviewAuditReplayReport{}, err
	}
	return BuildSourceFactReviewAuditReplayReport(workspace, source, request)
}

// BuildSourceFactReviewAuditReplayReport compares a Layer 70 audit export or fixture set with the current workspaces.
func BuildSourceFactReviewAuditReplayReport(graph Workspace, source people.Workspace, request SourceFactReviewAuditReplayRequest) (SourceFactReviewAuditReplayReport, error) {
	graph.ensure()
	request = normalizeSourceFactReviewReplayRequest(request)
	bundle, hasBundle, err := sourceFactReviewReplayBundleFromRequest(request)
	if err != nil {
		return SourceFactReviewAuditReplayReport{}, err
	}
	fixtures := replayFixturesFromRequest(request, bundle, hasBundle)
	report := SourceFactReviewAuditReplayReport{
		GeneratedAt:     time.Now().UTC(),
		Request:         request,
		BundleIntegrity: ValidateSourceFactReviewDecisionAuditBundle(bundle, hasBundle),
		TotalFixtures:   len(fixtures),
		ByOutcome:       map[string]int{},
		Checklist: []string{
			"Start with missing_task and missing_source items; those indicate provenance gaps before comparing graph-impact counters.",
			"Treat drifted graph-impact counters as review blockers until the underlying source-fact edit or graph correction is explained.",
			"Changed-evidence items may be acceptable when only evidence snippets were enriched, but they should be re-exported after review.",
			"Use a fresh audit export after accepting, rolling back, or marking follow-up tasks so future replays compare against current decisions.",
		},
	}
	rowsByTask := sourceFactReviewAuditRowsByTask(bundle.Rows)
	tasksByID := sourceFactImpactTasksByID(graph.SourceFactEditImpactTasks)
	for _, fixture := range fixtures {
		if len(report.Items) >= request.Limit {
			break
		}
		if !sourceFactReviewReplayFixtureMatches(fixture, request) {
			continue
		}
		item := replaySourceFactReviewFixture(graph, source, fixture, rowsByTask[fixture.TaskID], tasksByID[fixture.TaskID], request.Limit)
		report.Items = append(report.Items, item)
		report.ByOutcome[item.Outcome]++
	}
	report.CheckedFixtures = len(report.Items)
	report.Stable = report.ByOutcome[SourceFactAuditReplayOutcomeStable]
	report.Drifted = report.ByOutcome[SourceFactAuditReplayOutcomeDrifted]
	report.MissingSource = report.ByOutcome[SourceFactAuditReplayOutcomeMissingSource]
	report.ChangedEvidence = report.ByOutcome[SourceFactAuditReplayOutcomeChangedEvidence]
	report.MissingTask = report.ByOutcome[SourceFactAuditReplayOutcomeMissingTask]
	report.InvalidFixture = report.ByOutcome[SourceFactAuditReplayOutcomeInvalidFixture]
	appendSourceFactReviewAuditReplayFindings(&report)
	sortSourceFactReviewAuditReplayItems(report.Items)
	return report, nil
}

// ValidateSourceFactReviewDecisionAuditBundle verifies row hashes, row chaining, fixture linkage, and bundle digest metadata.
func ValidateSourceFactReviewDecisionAuditBundle(bundle SourceFactReviewDecisionAuditBundle, present bool) SourceFactReviewAuditBundleIntegrityReport {
	report := SourceFactReviewAuditBundleIntegrityReport{Present: present, RowCount: len(bundle.Rows), FixtureCount: len(bundle.RegressionFixtures), RowChainValid: true, BundleDigestValid: true, FixturesMatchRows: true}
	if !present {
		report.RowChainValid = false
		report.BundleDigestValid = false
		report.FixturesMatchRows = len(bundle.RegressionFixtures) == 0
		report.Findings = append(report.Findings, "No full audit bundle was supplied; replay will compare compact fixtures but cannot validate row chain or bundle digest.")
		return report
	}
	report.ManifestRowsMatch = bundle.Manifest.ExportedRows == len(bundle.Rows)
	if !report.ManifestRowsMatch {
		report.Findings = append(report.Findings, "Audit manifest exported_rows does not match the number of rows in the bundle.")
	}
	previous := ""
	rowHashes := map[string]struct{}{}
	for index, row := range bundle.Rows {
		if row.PreviousRowHash != previous {
			report.RowChainValid = false
			report.Findings = append(report.Findings, fmt.Sprintf("Row %d has previous_row_hash %q but expected %q.", index+1, row.PreviousRowHash, previous))
		}
		expected := sourceFactReviewRowDigest(row)
		if row.RowHash != expected {
			report.RowChainValid = false
			report.Findings = append(report.Findings, fmt.Sprintf("Row %d hash does not match its canonical payload.", index+1))
		}
		if row.RowHash != "" {
			rowHashes[row.RowHash] = struct{}{}
		}
		previous = row.RowHash
	}
	report.ChainTipHash = previous
	if bundle.Manifest.ChainTipHash != "" && bundle.Manifest.ChainTipHash != previous {
		report.RowChainValid = false
		report.Findings = append(report.Findings, "Audit manifest chain_tip_hash does not match the last row hash.")
	}
	report.ExpectedBundleDigest = sourceFactReviewBundleDigest(bundle.Manifest, bundle.Rows)
	report.ActualBundleDigest = bundle.Manifest.BundleDigest
	report.BundleDigestValid = report.ExpectedBundleDigest == bundle.Manifest.BundleDigest
	if !report.BundleDigestValid {
		report.Findings = append(report.Findings, "Audit bundle digest does not match the current manifest and row chain.")
	}
	for _, fixture := range bundle.RegressionFixtures {
		if fixture.RowHash == "" {
			report.FixturesMatchRows = false
			report.Findings = append(report.Findings, "At least one regression fixture does not contain a row_hash.")
			continue
		}
		if _, ok := rowHashes[fixture.RowHash]; !ok {
			report.FixturesMatchRows = false
			report.Findings = append(report.Findings, "At least one regression fixture references a row_hash that is not present in the bundle rows.")
		}
	}
	if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, "The supplied audit bundle row chain, fixture linkage, and bundle digest validated locally.")
	}
	return report
}

// DecodeSourceFactReviewDecisionAuditExport decodes a JSON or JSONL audit export produced by EncodeSourceFactReviewDecisionAuditExport.
func DecodeSourceFactReviewDecisionAuditExport(data []byte, format string) (SourceFactReviewDecisionAuditBundle, error) {
	format = normalizeSourceFactReviewAuditFormat(format)
	switch format {
	case SourceFactReviewAuditFormatJSON:
		var bundle SourceFactReviewDecisionAuditBundle
		if err := json.Unmarshal(bytes.TrimSpace(data), &bundle); err != nil {
			return SourceFactReviewDecisionAuditBundle{}, err
		}
		return bundle, nil
	case SourceFactReviewAuditFormatJSONL:
		return decodeSourceFactReviewAuditJSONL(data)
	default:
		return SourceFactReviewDecisionAuditBundle{}, fmt.Errorf("review audit replay supports json and jsonl exports; %s omits full replay provenance", format)
	}
}

func decodeSourceFactReviewAuditJSONL(data []byte) (SourceFactReviewDecisionAuditBundle, error) {
	var bundle SourceFactReviewDecisionAuditBundle
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var header struct {
			RecordType string `json:"record_type"`
		}
		if err := json.Unmarshal(line, &header); err != nil {
			return SourceFactReviewDecisionAuditBundle{}, err
		}
		switch header.RecordType {
		case "manifest":
			var record struct {
				Manifest SourceFactReviewDecisionAuditManifest `json:"manifest"`
			}
			if err := json.Unmarshal(line, &record); err != nil {
				return SourceFactReviewDecisionAuditBundle{}, err
			}
			bundle.Manifest = record.Manifest
		case "row", "review_decision":
			var record struct {
				Row SourceFactReviewDecisionAuditRow `json:"row"`
			}
			if err := json.Unmarshal(line, &record); err != nil {
				return SourceFactReviewDecisionAuditBundle{}, err
			}
			bundle.Rows = append(bundle.Rows, record.Row)
		case "fixture", "regression_fixture":
			var record struct {
				Fixture SourceFactReviewRegressionFixture `json:"fixture"`
			}
			if err := json.Unmarshal(line, &record); err != nil {
				return SourceFactReviewDecisionAuditBundle{}, err
			}
			bundle.RegressionFixtures = append(bundle.RegressionFixtures, record.Fixture)
		default:
			return SourceFactReviewDecisionAuditBundle{}, fmt.Errorf("unsupported review audit JSONL record type %q", header.RecordType)
		}
	}
	if err := scanner.Err(); err != nil {
		return SourceFactReviewDecisionAuditBundle{}, err
	}
	return bundle, nil
}

func replaySourceFactReviewFixture(graph Workspace, source people.Workspace, fixture SourceFactReviewRegressionFixture, exportedRow *SourceFactReviewDecisionAuditRow, currentTask SourceFactEditImpactTask, limit int) SourceFactReviewAuditReplayItem {
	item := SourceFactReviewAuditReplayItem{Outcome: SourceFactAuditReplayOutcomeStable, Fixture: fixture, ExportedRow: cloneAuditRow(exportedRow), ExpectedImpactSummary: fixture.ImpactSummary, ExpectedEvidenceDigest: fixture.EvidenceDigest, ExpectedVerificationHistoryDigest: fixture.VerificationHistoryDigest}
	if fixture.TaskID == "" || fixture.RecordID == "" || fixture.FactPath == "" {
		item.Outcome = SourceFactAuditReplayOutcomeInvalidFixture
		item.addDifference("fixture", "complete task_id/record_id/fact_path", "missing required fixture identity", "blocker", "The regression fixture is malformed and cannot be matched to current workspaces.")
		return item
	}
	if currentTask.ID == "" {
		item.Outcome = SourceFactAuditReplayOutcomeMissingTask
		item.addDifference("task_id", fixture.TaskID, "missing", "blocker", "The exported impact task no longer exists in the current graph workspace.")
		return item
	}
	currentTask = normalizeSourceFactEditImpactTask(currentTask)
	currentRow := BuildSourceFactEditReviewTask(currentTask)
	item.CurrentTask = &currentRow
	item.CurrentImpactSummary = sourceFactReviewImpactSummary(currentRow)
	drilldown := BuildSourceFactReviewEvidenceDrilldown(graph, source, SourceFactReviewDrilldownRequest{TaskID: fixture.TaskID, ObjectID: currentTask.ObjectID, RecordID: fixture.RecordID, FactPath: fixture.FactPath, Limit: limit})
	if drilldown.SourceRecord != nil {
		current := drilldown.SourceRecord.CurrentFact
		item.CurrentSourceFact = &current
		item.CurrentEvidenceDigest = digestJSON(drilldown.SourceRecord.Evidence)
		item.CurrentVerificationHistoryDigest = digestJSON(drilldown.SourceRecord.VerificationHistory)
	} else {
		item.addDifference("source_record", fixture.RecordID+"/"+fixture.FactPath, "missing", "blocker", "The current people-memory source record or exact fact path no longer resolves.")
	}
	if currentTask.ObjectID != "" {
		backlinks := BuildSourceFactBacklinkReport(graph, source, SourceFactBacklinkQuery{ObjectID: currentTask.ObjectID, Limit: limit})
		item.SourceBacklinkCount = backlinks.TotalBacklinks
		for _, backlink := range backlinks.Items {
			item.MissingSourceIDs = append(item.MissingSourceIDs, backlink.MissingSourceIDs...)
		}
		item.MissingSourceIDs = normalizeStringSet(item.MissingSourceIDs)
	}
	if exportedRow != nil {
		auditRow := buildSourceFactReviewDecisionAuditRow(exportedRow.Sequence, exportedRow.PreviousRowHash, currentRow, drilldown)
		item.CurrentRowHash = auditRow.RowHash
		if exportedRow.RowHash != auditRow.RowHash {
			item.addDifference("row_hash", exportedRow.RowHash, auditRow.RowHash, "warning", "The full audit row hash changed after replaying against current workspaces.")
		}
	}
	compareReplayString(&item, "status", fixture.Status, currentRow.Status, "Task review status changed after the audit export.")
	compareReplayString(&item, "severity", fixture.Severity, currentRow.Severity, "Dashboard severity changed after replay.")
	compareReplayString(&item, "action", fixture.Action, currentRow.Action, "Source-fact edit action changed after replay.")
	compareReplayString(&item, "before_value", fixture.BeforeValue, currentRow.BeforeValue, "The captured before source-fact value changed.")
	compareReplayString(&item, "after_value", fixture.AfterValue, currentRow.AfterValue, "The captured after source-fact value changed.")
	compareReplayImpactSummary(&item, fixture.ImpactSummary, item.CurrentImpactSummary)
	if fixture.EvidenceDigest != item.CurrentEvidenceDigest {
		item.addDifference("evidence_digest", fixture.EvidenceDigest, item.CurrentEvidenceDigest, "warning", "Source evidence snippets changed after the audit export.")
	}
	if fixture.VerificationHistoryDigest != item.CurrentVerificationHistoryDigest {
		item.addDifference("verification_history_digest", fixture.VerificationHistoryDigest, item.CurrentVerificationHistoryDigest, "warning", "Source verification history changed after the audit export.")
	}
	classifySourceFactReplayOutcome(&item)
	appendSourceFactReplayItemFindings(&item)
	return item
}

func compareReplayString(item *SourceFactReviewAuditReplayItem, field string, expected string, current string, message string) {
	if expected != current {
		item.addDifference(field, expected, current, "warning", message)
	}
}

func compareReplayImpactSummary(item *SourceFactReviewAuditReplayItem, expected SourceFactReviewGraphImpactSummary, current SourceFactReviewGraphImpactSummary) {
	if expected.ChangeCount != current.ChangeCount {
		item.addDifference("impact.change_count", fmt.Sprint(expected.ChangeCount), fmt.Sprint(current.ChangeCount), "blocker", "Total graph-impact change count changed after replay.")
	}
	if expected.AddedNodes != current.AddedNodes {
		item.addDifference("impact.added_nodes", fmt.Sprint(expected.AddedNodes), fmt.Sprint(current.AddedNodes), "blocker", "Added-node count changed after replay.")
	}
	if expected.RemovedNodes != current.RemovedNodes {
		item.addDifference("impact.removed_nodes", fmt.Sprint(expected.RemovedNodes), fmt.Sprint(current.RemovedNodes), "blocker", "Removed-node count changed after replay.")
	}
	if expected.UpdatedNodes != current.UpdatedNodes {
		item.addDifference("impact.updated_nodes", fmt.Sprint(expected.UpdatedNodes), fmt.Sprint(current.UpdatedNodes), "blocker", "Updated-node count changed after replay.")
	}
	if expected.AddedEdges != current.AddedEdges {
		item.addDifference("impact.added_edges", fmt.Sprint(expected.AddedEdges), fmt.Sprint(current.AddedEdges), "blocker", "Added-edge count changed after replay.")
	}
	if expected.RemovedEdges != current.RemovedEdges {
		item.addDifference("impact.removed_edges", fmt.Sprint(expected.RemovedEdges), fmt.Sprint(current.RemovedEdges), "blocker", "Removed-edge count changed after replay.")
	}
	if expected.UpdatedEdges != current.UpdatedEdges {
		item.addDifference("impact.updated_edges", fmt.Sprint(expected.UpdatedEdges), fmt.Sprint(current.UpdatedEdges), "blocker", "Updated-edge count changed after replay.")
	}
}

func classifySourceFactReplayOutcome(item *SourceFactReviewAuditReplayItem) {
	if item.Outcome == SourceFactAuditReplayOutcomeInvalidFixture || item.Outcome == SourceFactAuditReplayOutcomeMissingTask {
		return
	}
	missingSource := false
	changedEvidence := false
	drifted := false
	for _, difference := range item.Differences {
		switch difference.Field {
		case "source_record":
			missingSource = true
		case "evidence_digest", "verification_history_digest", "row_hash":
			changedEvidence = true
		default:
			drifted = true
		}
	}
	switch {
	case missingSource:
		item.Outcome = SourceFactAuditReplayOutcomeMissingSource
	case drifted:
		item.Outcome = SourceFactAuditReplayOutcomeDrifted
	case changedEvidence:
		item.Outcome = SourceFactAuditReplayOutcomeChangedEvidence
	default:
		item.Outcome = SourceFactAuditReplayOutcomeStable
	}
}

func (item *SourceFactReviewAuditReplayItem) addDifference(field string, expected string, current string, severity string, message string) {
	item.Differences = append(item.Differences, SourceFactReviewAuditReplayDifference{Field: field, Expected: expected, Current: current, Severity: severity, Message: message})
}

func appendSourceFactReplayItemFindings(item *SourceFactReviewAuditReplayItem) {
	if item == nil {
		return
	}
	switch item.Outcome {
	case SourceFactAuditReplayOutcomeStable:
		item.Findings = append(item.Findings, "The fixture replayed without task, source-fact, evidence, or graph-impact drift.")
	case SourceFactAuditReplayOutcomeChangedEvidence:
		item.Findings = append(item.Findings, "Evidence or verification history changed; inspect the source record and create a fresh audit export after review.")
	case SourceFactAuditReplayOutcomeMissingSource:
		item.Findings = append(item.Findings, "The source people-memory record or exact fact path no longer resolves; review deletions/imports before trusting the graph decision.")
	case SourceFactAuditReplayOutcomeMissingTask:
		item.Findings = append(item.Findings, "The queued graph-impact task no longer exists; check graph workspace imports, task cleanup, or rollback history.")
	case SourceFactAuditReplayOutcomeDrifted:
		item.Findings = append(item.Findings, "The replay found decision or graph-impact drift; do not reuse the exported decision without manual review.")
	case SourceFactAuditReplayOutcomeInvalidFixture:
		item.Findings = append(item.Findings, "The fixture lacks required identity fields and cannot be replayed.")
	}
	if len(item.MissingSourceIDs) > 0 {
		item.Findings = append(item.Findings, "The current graph backlink report includes source ids that no longer resolve to people-memory records.")
	}
}

func appendSourceFactReviewAuditReplayFindings(report *SourceFactReviewAuditReplayReport) {
	if report == nil {
		return
	}
	if report.TotalFixtures == 0 {
		report.Findings = append(report.Findings, "No regression fixtures were supplied or generated; replay could not compare KG review decisions.")
		return
	}
	if report.CheckedFixtures == 0 {
		report.Findings = append(report.Findings, "Replay filters matched no fixtures; loosen status, severity, record_id, fact_path, or task_ids filters.")
	}
	if report.MissingTask > 0 || report.MissingSource > 0 || report.Drifted > 0 {
		report.Findings = append(report.Findings, "Replay found blocking drift; inspect missing_task, missing_source, and drifted items before Kuzu export or downstream automation.")
	}
	if report.ChangedEvidence > 0 {
		report.Findings = append(report.Findings, "Replay found changed evidence; rebuild the audit export after manually confirming the new evidence context.")
	}
	if report.Stable == report.CheckedFixtures && report.CheckedFixtures > 0 {
		report.Findings = append(report.Findings, "All checked fixtures replayed as stable against the current people and graph workspaces.")
	}
	if report.BundleIntegrity.Present && (!report.BundleIntegrity.RowChainValid || !report.BundleIntegrity.BundleDigestValid || !report.BundleIntegrity.FixturesMatchRows) {
		report.Findings = append(report.Findings, "The supplied audit bundle did not pass local integrity checks; treat replay output as diagnostic only.")
	}
}

func sourceFactReviewReplayBundleFromRequest(request SourceFactReviewAuditReplayRequest) (SourceFactReviewDecisionAuditBundle, bool, error) {
	if request.Bundle != nil {
		return *request.Bundle, true, nil
	}
	if strings.TrimSpace(request.EncodedExport) != "" {
		bundle, err := DecodeSourceFactReviewDecisionAuditExport([]byte(request.EncodedExport), request.EncodedFormat)
		return bundle, true, err
	}
	if len(request.RegressionFixtures) > 0 {
		return SourceFactReviewDecisionAuditBundle{RegressionFixtures: append([]SourceFactReviewRegressionFixture(nil), request.RegressionFixtures...)}, false, nil
	}
	return SourceFactReviewDecisionAuditBundle{}, false, nil
}

func replayFixturesFromRequest(request SourceFactReviewAuditReplayRequest, bundle SourceFactReviewDecisionAuditBundle, hasBundle bool) []SourceFactReviewRegressionFixture {
	if hasBundle && len(bundle.RegressionFixtures) > 0 {
		return normalizeSourceFactReviewReplayFixtures(bundle.RegressionFixtures)
	}
	return normalizeSourceFactReviewReplayFixtures(request.RegressionFixtures)
}

func normalizeSourceFactReviewReplayRequest(request SourceFactReviewAuditReplayRequest) SourceFactReviewAuditReplayRequest {
	request.Status = strings.TrimSpace(request.Status)
	if request.Status != "" {
		request.Status = normalizeSourceFactImpactStatus(request.Status)
	}
	request.Severity = normalizeSourceFactReviewSeverity(request.Severity)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.TaskIDs = normalizeReviewTaskIDs(request.TaskIDs)
	request.EncodedFormat = normalizeSourceFactReviewAuditFormat(request.EncodedFormat)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	return request
}

func normalizeSourceFactReviewReplayFixtures(fixtures []SourceFactReviewRegressionFixture) []SourceFactReviewRegressionFixture {
	result := make([]SourceFactReviewRegressionFixture, 0, len(fixtures))
	seen := map[string]struct{}{}
	for _, fixture := range fixtures {
		fixture.TaskID = strings.TrimSpace(fixture.TaskID)
		fixture.RecordID = strings.TrimSpace(fixture.RecordID)
		fixture.FactPath = strings.TrimSpace(fixture.FactPath)
		fixture.Status = strings.TrimSpace(fixture.Status)
		if fixture.Status != "" {
			fixture.Status = normalizeSourceFactImpactStatus(fixture.Status)
		}
		fixture.Severity = normalizeSourceFactReviewSeverity(fixture.Severity)
		fixture.Action = strings.TrimSpace(fixture.Action)
		key := fixture.TaskID + "\x00" + fixture.RecordID + "\x00" + fixture.FactPath
		if key == "\x00\x00" {
			key = fixture.FixtureID
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, fixture)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		leftSeverity := sourceFactReviewReplayOutcomeRank(result[left].Severity)
		rightSeverity := sourceFactReviewReplayOutcomeRank(result[right].Severity)
		if leftSeverity != rightSeverity {
			return leftSeverity > rightSeverity
		}
		if result[left].RecordID != result[right].RecordID {
			return result[left].RecordID < result[right].RecordID
		}
		if result[left].FactPath != result[right].FactPath {
			return result[left].FactPath < result[right].FactPath
		}
		return result[left].TaskID < result[right].TaskID
	})
	return result
}

func sourceFactReviewReplayFixtureMatches(fixture SourceFactReviewRegressionFixture, request SourceFactReviewAuditReplayRequest) bool {
	if request.Status != "" && fixture.Status != request.Status {
		return false
	}
	if request.Severity != "" && fixture.Severity != request.Severity {
		return false
	}
	if request.RecordID != "" && fixture.RecordID != request.RecordID {
		return false
	}
	if request.FactPath != "" && fixture.FactPath != request.FactPath {
		return false
	}
	if len(request.TaskIDs) > 0 {
		for _, taskID := range request.TaskIDs {
			if fixture.TaskID == taskID {
				return true
			}
		}
		return false
	}
	return true
}

func sourceFactReviewAuditRowsByTask(rows []SourceFactReviewDecisionAuditRow) map[string]*SourceFactReviewDecisionAuditRow {
	result := map[string]*SourceFactReviewDecisionAuditRow{}
	for index := range rows {
		row := rows[index]
		if row.TaskID == "" {
			continue
		}
		copy := row
		result[row.TaskID] = &copy
	}
	return result
}

func sourceFactImpactTasksByID(tasks []SourceFactEditImpactTask) map[string]SourceFactEditImpactTask {
	result := map[string]SourceFactEditImpactTask{}
	for _, task := range normalizeSourceFactEditImpactTasks(tasks) {
		result[task.ID] = task
	}
	return result
}

func cloneAuditRow(row *SourceFactReviewDecisionAuditRow) *SourceFactReviewDecisionAuditRow {
	if row == nil {
		return nil
	}
	copy := *row
	return &copy
}

func sortSourceFactReviewAuditReplayItems(items []SourceFactReviewAuditReplayItem) {
	sort.SliceStable(items, func(left int, right int) bool {
		leftRank := sourceFactReviewReplayOutcomeRank(items[left].Outcome)
		rightRank := sourceFactReviewReplayOutcomeRank(items[right].Outcome)
		if leftRank != rightRank {
			return leftRank > rightRank
		}
		if items[left].Fixture.RecordID != items[right].Fixture.RecordID {
			return items[left].Fixture.RecordID < items[right].Fixture.RecordID
		}
		if items[left].Fixture.FactPath != items[right].Fixture.FactPath {
			return items[left].Fixture.FactPath < items[right].Fixture.FactPath
		}
		return items[left].Fixture.TaskID < items[right].Fixture.TaskID
	})
}

func sourceFactReviewReplayOutcomeRank(outcome string) int {
	switch outcome {
	case SourceFactAuditReplayOutcomeMissingTask, SourceFactAuditReplayOutcomeMissingSource:
		return 6
	case SourceFactAuditReplayOutcomeDrifted:
		return 5
	case SourceFactAuditReplayOutcomeChangedEvidence:
		return 4
	case SourceFactAuditReplayOutcomeInvalidFixture:
		return 3
	case SourceFactReviewSeverityDestructive:
		return 4
	case SourceFactReviewSeverityHigh:
		return 3
	case SourceFactReviewSeverityModerate:
		return 2
	case SourceFactAuditReplayOutcomeStable, SourceFactReviewSeverityLow:
		return 1
	default:
		return 0
	}
}
