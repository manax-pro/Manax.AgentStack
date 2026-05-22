package knowledgegraph

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

const (
	// SourceFactReviewBaselineConfirmationPhrase is the explicit phrase required to create, update, compare-with-history, or delete a replay baseline.
	SourceFactReviewBaselineConfirmationPhrase = SourceFactImpactReviewConfirmationPhrase

	// SourceFactReviewBaselineExportFormatJSON renders the full baseline comparison report as JSON.
	SourceFactReviewBaselineExportFormatJSON = "json"
	// SourceFactReviewBaselineExportFormatJSONL renders the baseline, latest replay, and per-item deltas as newline-delimited JSON.
	SourceFactReviewBaselineExportFormatJSONL = "jsonl"
	// SourceFactReviewBaselineExportFormatCSV renders the compact per-fixture baseline delta table as CSV.
	SourceFactReviewBaselineExportFormatCSV = "csv"
)

// SourceFactReviewReplayBaseline stores a named replay baseline for repeated KG regression checks.
type SourceFactReviewReplayBaseline struct {
	// ID is a stable local baseline identifier used by API and UI controls.
	ID string `json:"id"`
	// Name is the operator-readable baseline name.
	Name string `json:"name"`
	// CreatedAt is the UTC time when the baseline was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the baseline metadata or timeline was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Actor identifies the UI, CLI, importer, or operator context that created the baseline.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for why the baseline exists.
	Note string `json:"note,omitempty"`
	// Tags stores optional bounded labels used to group baselines in the review UI.
	Tags []string `json:"tags,omitempty"`
	// Status controls retention, deletion protection, and promotion workflow for the replay baseline.
	Status string `json:"status,omitempty"`
	// Filters records the normalized audit export and replay filters used to build the baseline.
	Filters SourceFactReviewAuditReplayRequest `json:"filters"`
	// BundleManifest stores the local hash-sealed export manifest captured at baseline creation time.
	BundleManifest SourceFactReviewDecisionAuditManifest `json:"bundle_manifest"`
	// Fixtures stores compact regression invariants used to replay the baseline against future workspaces.
	Fixtures []SourceFactReviewRegressionFixture `json:"fixtures"`
	// InitialReplay stores the bounded replay result captured when the baseline was saved.
	InitialReplay SourceFactReviewAuditReplayReport `json:"initial_replay"`
	// Timeline stores chronological comparison snapshots created by later baseline replay checks.
	Timeline []SourceFactReviewReplayBaselineTimelineEntry `json:"timeline,omitempty"`
}

// SourceFactReviewReplayBaselineSaveRequest creates or updates one named KG replay baseline.
type SourceFactReviewReplayBaselineSaveRequest struct {
	// ID optionally updates an existing baseline instead of creating a new one.
	ID string `json:"id,omitempty"`
	// Name is the required operator-readable baseline name.
	Name string `json:"name"`
	// Status optionally restricts the baseline to impact tasks with one review status.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts the baseline to impact tasks with one dashboard severity.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts the baseline to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts the baseline to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts the baseline to explicit impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds baseline fixtures, replay items, and retained diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator context creating the baseline.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the baseline.
	Note string `json:"note,omitempty"`
	// Tags stores optional bounded labels for UI grouping.
	Tags []string `json:"tags,omitempty"`
	// Confirmed records explicit final operator confirmation for baseline creation or replacement.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for baseline creation or replacement.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselineCompareRequest compares the current KG replay result against a saved baseline.
type SourceFactReviewReplayBaselineCompareRequest struct {
	// BaselineID identifies the saved baseline to replay and compare.
	BaselineID string `json:"baseline_id"`
	// Limit bounds replay items, deltas, and retained diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator context running the comparison.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the comparison.
	Note string `json:"note,omitempty"`
	// SaveTimeline records whether the comparison should be appended to the baseline timeline.
	SaveTimeline bool `json:"save_timeline"`
	// Confirmed records explicit final operator confirmation for writing the comparison to the baseline timeline.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY when SaveTimeline is true.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselineDeleteRequest deletes a saved KG replay baseline.
type SourceFactReviewReplayBaselineDeleteRequest struct {
	// BaselineID identifies the saved baseline to delete.
	BaselineID string `json:"baseline_id"`
	// Actor identifies the UI, CLI, importer, or operator context deleting the baseline.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the deletion.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for deletion.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for deletion.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// AllowProtectedDeletion permits deletion of protected baselines after an explicit policy-level override.
	AllowProtectedDeletion bool `json:"allow_protected_deletion,omitempty"`
}

// SourceFactReviewReplayBaselineRegistryReport lists saved baselines and registry-level governance findings.
type SourceFactReviewReplayBaselineRegistryReport struct {
	// GeneratedAt is the UTC time when the registry report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// TotalBaselines is the number of saved replay baselines in the graph workspace.
	TotalBaselines int `json:"total_baselines"`
	// Baselines contains bounded, deterministic baseline summaries.
	Baselines []SourceFactReviewReplayBaselineSummary `json:"baselines"`
	// Findings contains deterministic registry interpretation notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewReplayBaselineSummary is a compact UI row for one saved replay baseline.
type SourceFactReviewReplayBaselineSummary struct {
	// ID is the saved baseline identifier.
	ID string `json:"id"`
	// Name is the operator-readable baseline name.
	Name string `json:"name"`
	// CreatedAt is the UTC time when the baseline was first saved.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the baseline or timeline last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Actor identifies the operator context that created the baseline.
	Actor string `json:"actor,omitempty"`
	// Note stores the bounded baseline explanation.
	Note string `json:"note,omitempty"`
	// Tags stores optional labels for UI grouping.
	Tags []string `json:"tags,omitempty"`
	// FixtureCount is the number of compact fixtures retained by the baseline.
	FixtureCount int `json:"fixture_count"`
	// Stable is the initial baseline stable fixture count.
	Stable int `json:"stable"`
	// Drifted is the initial baseline drifted fixture count.
	Drifted int `json:"drifted"`
	// MissingSource is the initial baseline missing-source fixture count.
	MissingSource int `json:"missing_source"`
	// ChangedEvidence is the initial baseline changed-evidence fixture count.
	ChangedEvidence int `json:"changed_evidence"`
	// MissingTask is the initial baseline missing-task fixture count.
	MissingTask int `json:"missing_task"`
	// LastOutcome is the latest saved comparison outcome, when the baseline has a timeline.
	LastOutcome string `json:"last_outcome,omitempty"`
	// LastComparedAt is the UTC timestamp of the latest saved comparison.
	LastComparedAt time.Time `json:"last_compared_at,omitempty"`
	// TimelineCount is the number of saved comparison snapshots.
	TimelineCount int `json:"timeline_count"`
	// BundleDigest is the local hash-sealed audit bundle digest captured at baseline creation time.
	BundleDigest string `json:"bundle_digest,omitempty"`
	// Status controls retention, deletion protection, and promotion workflow for the replay baseline.
	Status string `json:"status"`
}

// SourceFactReviewReplayBaselineComparisonReport compares a current replay result with a saved baseline snapshot.
type SourceFactReviewReplayBaselineComparisonReport struct {
	// GeneratedAt is the UTC time when the comparison was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Baseline stores the compact baseline summary used for comparison.
	Baseline SourceFactReviewReplayBaselineSummary `json:"baseline"`
	// CurrentReplay stores the current replay result computed from baseline fixtures.
	CurrentReplay SourceFactReviewAuditReplayReport `json:"current_replay"`
	// Outcome is stable, improved, regressed, or changed after comparing baseline and current replay counters.
	Outcome string `json:"outcome"`
	// Delta stores counter-level differences between current replay and the saved initial baseline replay.
	Delta SourceFactReviewReplayBaselineDelta `json:"delta"`
	// Items contains bounded per-fixture deltas between the initial baseline replay and the current replay.
	Items []SourceFactReviewReplayBaselineItemDelta `json:"items"`
	// Timeline contains the saved comparison timeline including the current snapshot when SaveTimeline was used.
	Timeline []SourceFactReviewReplayBaselineTimelineEntry `json:"timeline,omitempty"`
	// Findings contains deterministic comparison interpretation notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewReplayBaselineDelta stores aggregate current-minus-baseline replay counter changes.
type SourceFactReviewReplayBaselineDelta struct {
	// StableDelta is current stable count minus initial baseline stable count.
	StableDelta int `json:"stable_delta"`
	// DriftedDelta is current drifted count minus initial baseline drifted count.
	DriftedDelta int `json:"drifted_delta"`
	// MissingSourceDelta is current missing-source count minus initial baseline missing-source count.
	MissingSourceDelta int `json:"missing_source_delta"`
	// ChangedEvidenceDelta is current changed-evidence count minus initial baseline changed-evidence count.
	ChangedEvidenceDelta int `json:"changed_evidence_delta"`
	// MissingTaskDelta is current missing-task count minus initial baseline missing-task count.
	MissingTaskDelta int `json:"missing_task_delta"`
	// InvalidFixtureDelta is current invalid-fixture count minus initial baseline invalid-fixture count.
	InvalidFixtureDelta int `json:"invalid_fixture_delta"`
	// CheckedFixturesDelta is current checked fixture count minus initial baseline checked fixture count.
	CheckedFixturesDelta int `json:"checked_fixtures_delta"`
}

// SourceFactReviewReplayBaselineItemDelta compares one baseline replay item with the current replay item for the same task.
type SourceFactReviewReplayBaselineItemDelta struct {
	// TaskID identifies the source-fact impact task being compared.
	TaskID string `json:"task_id"`
	// RecordID identifies the source people-memory record.
	RecordID string `json:"record_id"`
	// FactPath identifies the exact source-fact path.
	FactPath string `json:"fact_path"`
	// BaselineOutcome is the replay outcome captured by the baseline.
	BaselineOutcome string `json:"baseline_outcome,omitempty"`
	// CurrentOutcome is the replay outcome computed from the current workspace.
	CurrentOutcome string `json:"current_outcome,omitempty"`
	// OutcomeChanged reports whether the replay outcome changed for this task.
	OutcomeChanged bool `json:"outcome_changed"`
	// DifferenceDelta is the current difference count minus the baseline difference count.
	DifferenceDelta int `json:"difference_delta"`
	// Summary explains the item-level comparison for the UI.
	Summary string `json:"summary"`
}

// SourceFactReviewReplayBaselineTimelineEntry stores one saved comparison point for drift timeline rendering.
type SourceFactReviewReplayBaselineTimelineEntry struct {
	// Timestamp is the UTC time when the comparison was run.
	Timestamp time.Time `json:"timestamp"`
	// Actor identifies the UI, CLI, importer, or operator context that ran the comparison.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the comparison.
	Note string `json:"note,omitempty"`
	// Outcome is the comparison-level stable, improved, regressed, or changed result.
	Outcome string `json:"outcome"`
	// Stable counts current stable replay fixtures at this timeline point.
	Stable int `json:"stable"`
	// Drifted counts current drifted replay fixtures at this timeline point.
	Drifted int `json:"drifted"`
	// MissingSource counts current missing-source replay fixtures at this timeline point.
	MissingSource int `json:"missing_source"`
	// ChangedEvidence counts current changed-evidence replay fixtures at this timeline point.
	ChangedEvidence int `json:"changed_evidence"`
	// MissingTask counts current missing-task replay fixtures at this timeline point.
	MissingTask int `json:"missing_task"`
	// InvalidFixture counts current invalid-fixture replay fixtures at this timeline point.
	InvalidFixture int `json:"invalid_fixture"`
	// BundleDigest stores the baseline bundle digest used by this comparison.
	BundleDigest string `json:"bundle_digest,omitempty"`
}

// SourceFactReviewReplayBaselineEncodedExport contains bytes and HTTP metadata for one baseline comparison export.
type SourceFactReviewReplayBaselineEncodedExport struct {
	// Format is the normalized export format.
	Format string `json:"format"`
	// MIMEType is the HTTP response content type for Data.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred download extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded export body.
	Data []byte `json:"-"`
}

// SaveSourceFactReviewReplayBaseline creates or replaces a named baseline from the current graph and people workspaces.
func (s *Store) SaveSourceFactReviewReplayBaseline(source people.Workspace, request SourceFactReviewReplayBaselineSaveRequest) (SourceFactReviewReplayBaseline, error) {
	if s == nil {
		return SourceFactReviewReplayBaseline{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewReplayBaselineSaveRequest(request)
	if err := requireSourceFactReviewBaselineConfirmation(request.Confirmed, request.ConfirmationPhrase); err != nil {
		return SourceFactReviewReplayBaseline{}, err
	}
	if request.Name == "" {
		return SourceFactReviewReplayBaseline{}, errors.New("baseline name is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactReviewReplayBaseline{}, err
	}
	bundle := BuildSourceFactReviewDecisionAuditExport(workspace, source, SourceFactReviewDecisionAuditExportRequest{Status: request.Status, Severity: request.Severity, RecordID: request.RecordID, FactPath: request.FactPath, TaskIDs: request.TaskIDs, Format: SourceFactReviewAuditFormatJSON, Limit: request.Limit, Actor: request.Actor, Note: request.Note})
	replayRequest := SourceFactReviewAuditReplayRequest{Bundle: &bundle, Status: request.Status, Severity: request.Severity, RecordID: request.RecordID, FactPath: request.FactPath, TaskIDs: request.TaskIDs, Limit: request.Limit, Actor: request.Actor, Note: request.Note}
	replay, err := BuildSourceFactReviewAuditReplayReport(workspace, source, replayRequest)
	if err != nil {
		return SourceFactReviewReplayBaseline{}, err
	}
	now := time.Now().UTC()
	baseline := SourceFactReviewReplayBaseline{ID: request.ID, Name: request.Name, CreatedAt: now, UpdatedAt: now, Actor: request.Actor, Note: request.Note, Tags: request.Tags, Status: SourceFactReviewReplayBaselineStatusCandidate, Filters: normalizeSourceFactReviewReplayRequest(SourceFactReviewAuditReplayRequest{Status: request.Status, Severity: request.Severity, RecordID: request.RecordID, FactPath: request.FactPath, TaskIDs: request.TaskIDs, Limit: request.Limit, Actor: request.Actor, Note: request.Note}), BundleManifest: bundle.Manifest, Fixtures: normalizeSourceFactReviewReplayFixtures(bundle.RegressionFixtures), InitialReplay: replay}
	if baseline.ID == "" {
		baseline.ID = stableID("kg-replay-baseline", baseline.Name, now.Format(time.RFC3339Nano), bundle.Manifest.BundleDigest)
	}
	for index := range workspace.SourceFactReviewReplayBaselines {
		if workspace.SourceFactReviewReplayBaselines[index].ID == baseline.ID {
			baseline.CreatedAt = workspace.SourceFactReviewReplayBaselines[index].CreatedAt
			baseline.Timeline = append([]SourceFactReviewReplayBaselineTimelineEntry(nil), workspace.SourceFactReviewReplayBaselines[index].Timeline...)
			workspace.SourceFactReviewReplayBaselines[index] = baseline
			workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
			workspace.UpdatedAt = now
			return baseline, s.saveLocked(workspace)
		}
	}
	workspace.SourceFactReviewReplayBaselines = append(workspace.SourceFactReviewReplayBaselines, baseline)
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
	workspace.UpdatedAt = now
	return baseline, s.saveLocked(workspace)
}

// SourceFactReviewReplayBaselineRegistry returns deterministic summaries of saved replay baselines.
func (s *Store) SourceFactReviewReplayBaselineRegistry() (SourceFactReviewReplayBaselineRegistryReport, error) {
	if s == nil {
		return SourceFactReviewReplayBaselineRegistryReport{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactReviewReplayBaselineRegistryReport{}, err
	}
	return BuildSourceFactReviewReplayBaselineRegistryReport(workspace), nil
}

// CompareSourceFactReviewReplayBaseline replays one saved baseline against current workspaces and optionally saves a timeline point.
func (s *Store) CompareSourceFactReviewReplayBaseline(source people.Workspace, request SourceFactReviewReplayBaselineCompareRequest) (SourceFactReviewReplayBaselineComparisonReport, error) {
	if s == nil {
		return SourceFactReviewReplayBaselineComparisonReport{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewReplayBaselineCompareRequest(request)
	if request.BaselineID == "" {
		return SourceFactReviewReplayBaselineComparisonReport{}, errors.New("baseline id is required")
	}
	if request.SaveTimeline {
		if err := requireSourceFactReviewBaselineConfirmation(request.Confirmed, request.ConfirmationPhrase); err != nil {
			return SourceFactReviewReplayBaselineComparisonReport{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactReviewReplayBaselineComparisonReport{}, err
	}
	index := -1
	for candidateIndex, baseline := range workspace.SourceFactReviewReplayBaselines {
		if baseline.ID == request.BaselineID {
			index = candidateIndex
			break
		}
	}
	if index < 0 {
		return SourceFactReviewReplayBaselineComparisonReport{}, errors.New("baseline not found")
	}
	baseline := normalizeSourceFactReviewReplayBaseline(workspace.SourceFactReviewReplayBaselines[index])
	replayRequest := baseline.Filters
	replayRequest.Bundle = nil
	replayRequest.RegressionFixtures = append([]SourceFactReviewRegressionFixture(nil), baseline.Fixtures...)
	replayRequest.Actor = request.Actor
	replayRequest.Note = request.Note
	if request.Limit > 0 {
		replayRequest.Limit = request.Limit
	}
	currentReplay, err := BuildSourceFactReviewAuditReplayReport(workspace, source, replayRequest)
	if err != nil {
		return SourceFactReviewReplayBaselineComparisonReport{}, err
	}
	report := BuildSourceFactReviewReplayBaselineComparison(baseline, currentReplay)
	report.GeneratedAt = time.Now().UTC()
	if request.SaveTimeline {
		entry := sourceFactReviewReplayBaselineTimelineEntry(report, request.Actor, request.Note)
		baseline.Timeline = append(baseline.Timeline, entry)
		baseline.Timeline = normalizeSourceFactReviewReplayBaselineTimeline(baseline.Timeline)
		baseline.UpdatedAt = entry.Timestamp
		workspace.SourceFactReviewReplayBaselines[index] = baseline
		workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
		workspace.UpdatedAt = entry.Timestamp
		if err := s.saveLocked(workspace); err != nil {
			return SourceFactReviewReplayBaselineComparisonReport{}, err
		}
		report.Timeline = append([]SourceFactReviewReplayBaselineTimelineEntry(nil), baseline.Timeline...)
	}
	return report, nil
}

// DeleteSourceFactReviewReplayBaseline removes one saved replay baseline after explicit confirmation.
func (s *Store) DeleteSourceFactReviewReplayBaseline(request SourceFactReviewReplayBaselineDeleteRequest) (bool, error) {
	if s == nil {
		return false, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewReplayBaselineDeleteRequest(request)
	if request.BaselineID == "" {
		return false, errors.New("baseline id is required")
	}
	if err := requireSourceFactReviewBaselineConfirmation(request.Confirmed, request.ConfirmationPhrase); err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	kept := workspace.SourceFactReviewReplayBaselines[:0]
	deleted := false
	for _, baseline := range workspace.SourceFactReviewReplayBaselines {
		baseline = normalizeSourceFactReviewReplayBaseline(baseline)
		if baseline.ID == request.BaselineID {
			if baseline.Status == SourceFactReviewReplayBaselineStatusProtected && !request.AllowProtectedDeletion {
				return false, errors.New("protected baseline deletion requires allow_protected_deletion=true after policy review")
			}
			deleted = true
			continue
		}
		kept = append(kept, baseline)
	}
	if !deleted {
		return false, nil
	}
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(kept)
	workspace.UpdatedAt = time.Now().UTC()
	return true, s.saveLocked(workspace)
}

// BuildSourceFactReviewReplayBaselineRegistryReport creates a deterministic baseline registry summary without mutating a store.
func BuildSourceFactReviewReplayBaselineRegistryReport(workspace Workspace) SourceFactReviewReplayBaselineRegistryReport {
	workspace.ensure()
	report := SourceFactReviewReplayBaselineRegistryReport{GeneratedAt: time.Now().UTC(), TotalBaselines: len(workspace.SourceFactReviewReplayBaselines)}
	for _, baseline := range normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines) {
		report.Baselines = append(report.Baselines, sourceFactReviewReplayBaselineSummary(baseline))
	}
	if report.TotalBaselines == 0 {
		report.Findings = append(report.Findings, "No replay baselines are saved yet; create one after accepting important KG review decisions.")
	} else {
		report.Findings = append(report.Findings, "Replay baselines are local regression-control snapshots. Re-run comparisons after KG rebuilds, correction overlay imports, or people-memory edits.")
	}
	return report
}

// BuildSourceFactReviewReplayBaselineComparison compares a saved baseline with a current replay report.
func BuildSourceFactReviewReplayBaselineComparison(baseline SourceFactReviewReplayBaseline, current SourceFactReviewAuditReplayReport) SourceFactReviewReplayBaselineComparisonReport {
	baseline = normalizeSourceFactReviewReplayBaseline(baseline)
	report := SourceFactReviewReplayBaselineComparisonReport{GeneratedAt: time.Now().UTC(), Baseline: sourceFactReviewReplayBaselineSummary(baseline), CurrentReplay: current, Delta: sourceFactReviewReplayBaselineDelta(baseline.InitialReplay, current), Timeline: append([]SourceFactReviewReplayBaselineTimelineEntry(nil), baseline.Timeline...)}
	report.Outcome = classifySourceFactReviewReplayBaselineOutcome(report.Delta)
	report.Items = buildSourceFactReviewReplayBaselineItemDeltas(baseline.InitialReplay.Items, current.Items)
	appendSourceFactReviewReplayBaselineComparisonFindings(&report)
	return report
}

// EncodeSourceFactReviewReplayBaselineComparisonExport renders a baseline comparison as JSON, JSONL, or CSV bytes.
func EncodeSourceFactReviewReplayBaselineComparisonExport(report SourceFactReviewReplayBaselineComparisonReport, format string) (SourceFactReviewReplayBaselineEncodedExport, error) {
	format = normalizeSourceFactReviewReplayBaselineExportFormat(format)
	switch format {
	case SourceFactReviewBaselineExportFormatJSON:
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return SourceFactReviewReplayBaselineEncodedExport{}, err
		}
		return SourceFactReviewReplayBaselineEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SourceFactReviewBaselineExportFormatJSONL:
		data, err := encodeSourceFactReviewReplayBaselineJSONL(report)
		if err != nil {
			return SourceFactReviewReplayBaselineEncodedExport{}, err
		}
		return SourceFactReviewReplayBaselineEncodedExport{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: data}, nil
	case SourceFactReviewBaselineExportFormatCSV:
		data, err := encodeSourceFactReviewReplayBaselineCSV(report)
		if err != nil {
			return SourceFactReviewReplayBaselineEncodedExport{}, err
		}
		return SourceFactReviewReplayBaselineEncodedExport{Format: format, MIMEType: "text/csv; charset=utf-8", FileExtension: "csv", Data: data}, nil
	default:
		return SourceFactReviewReplayBaselineEncodedExport{}, fmt.Errorf("unsupported replay baseline export format %q", format)
	}
}

func sourceFactReviewReplayBaselineSummary(baseline SourceFactReviewReplayBaseline) SourceFactReviewReplayBaselineSummary {
	summary := SourceFactReviewReplayBaselineSummary{ID: baseline.ID, Name: baseline.Name, CreatedAt: baseline.CreatedAt, UpdatedAt: baseline.UpdatedAt, Actor: baseline.Actor, Note: baseline.Note, Tags: append([]string(nil), baseline.Tags...), Status: normalizeSourceFactReviewReplayBaselineStatus(baseline.Status), FixtureCount: len(baseline.Fixtures), Stable: baseline.InitialReplay.Stable, Drifted: baseline.InitialReplay.Drifted, MissingSource: baseline.InitialReplay.MissingSource, ChangedEvidence: baseline.InitialReplay.ChangedEvidence, MissingTask: baseline.InitialReplay.MissingTask, TimelineCount: len(baseline.Timeline), BundleDigest: baseline.BundleManifest.BundleDigest}
	if len(baseline.Timeline) > 0 {
		last := baseline.Timeline[len(baseline.Timeline)-1]
		summary.LastOutcome = last.Outcome
		summary.LastComparedAt = last.Timestamp
	}
	return summary
}

func sourceFactReviewReplayBaselineDelta(initial SourceFactReviewAuditReplayReport, current SourceFactReviewAuditReplayReport) SourceFactReviewReplayBaselineDelta {
	return SourceFactReviewReplayBaselineDelta{StableDelta: current.Stable - initial.Stable, DriftedDelta: current.Drifted - initial.Drifted, MissingSourceDelta: current.MissingSource - initial.MissingSource, ChangedEvidenceDelta: current.ChangedEvidence - initial.ChangedEvidence, MissingTaskDelta: current.MissingTask - initial.MissingTask, InvalidFixtureDelta: current.InvalidFixture - initial.InvalidFixture, CheckedFixturesDelta: current.CheckedFixtures - initial.CheckedFixtures}
}

func classifySourceFactReviewReplayBaselineOutcome(delta SourceFactReviewReplayBaselineDelta) string {
	if delta.DriftedDelta > 0 || delta.MissingSourceDelta > 0 || delta.MissingTaskDelta > 0 || delta.InvalidFixtureDelta > 0 {
		return "regressed"
	}
	if delta.DriftedDelta < 0 || delta.MissingSourceDelta < 0 || delta.MissingTaskDelta < 0 || delta.ChangedEvidenceDelta < 0 || delta.StableDelta > 0 {
		return "improved"
	}
	if delta.ChangedEvidenceDelta != 0 || delta.CheckedFixturesDelta != 0 || delta.StableDelta != 0 {
		return "changed"
	}
	return "stable"
}

func buildSourceFactReviewReplayBaselineItemDeltas(initial []SourceFactReviewAuditReplayItem, current []SourceFactReviewAuditReplayItem) []SourceFactReviewReplayBaselineItemDelta {
	initialByTask := map[string]SourceFactReviewAuditReplayItem{}
	currentByTask := map[string]SourceFactReviewAuditReplayItem{}
	keys := map[string]struct{}{}
	for _, item := range initial {
		key := item.Fixture.TaskID
		if key == "" {
			key = item.Fixture.RecordID + "\x00" + item.Fixture.FactPath
		}
		initialByTask[key] = item
		keys[key] = struct{}{}
	}
	for _, item := range current {
		key := item.Fixture.TaskID
		if key == "" {
			key = item.Fixture.RecordID + "\x00" + item.Fixture.FactPath
		}
		currentByTask[key] = item
		keys[key] = struct{}{}
	}
	result := make([]SourceFactReviewReplayBaselineItemDelta, 0, len(keys))
	for key := range keys {
		left := initialByTask[key]
		right := currentByTask[key]
		recordID := nonEmptyImpactText(left.Fixture.RecordID, right.Fixture.RecordID)
		factPath := nonEmptyImpactText(left.Fixture.FactPath, right.Fixture.FactPath)
		item := SourceFactReviewReplayBaselineItemDelta{TaskID: nonEmptyImpactText(left.Fixture.TaskID, right.Fixture.TaskID), RecordID: recordID, FactPath: factPath, BaselineOutcome: left.Outcome, CurrentOutcome: right.Outcome, OutcomeChanged: left.Outcome != right.Outcome, DifferenceDelta: len(right.Differences) - len(left.Differences)}
		switch {
		case left.Outcome == "":
			item.Summary = "Task appears only in the current replay result."
		case right.Outcome == "":
			item.Summary = "Task appears only in the saved baseline replay result."
		case item.OutcomeChanged:
			item.Summary = "Replay outcome changed from " + left.Outcome + " to " + right.Outcome + "."
		case item.DifferenceDelta != 0:
			item.Summary = "Replay outcome stayed the same, but the number of field-level differences changed."
		default:
			item.Summary = "Replay outcome and field-level difference count are unchanged."
		}
		result = append(result, item)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].OutcomeChanged != result[right].OutcomeChanged {
			return result[left].OutcomeChanged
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

func sourceFactReviewReplayBaselineTimelineEntry(report SourceFactReviewReplayBaselineComparisonReport, actor string, note string) SourceFactReviewReplayBaselineTimelineEntry {
	return SourceFactReviewReplayBaselineTimelineEntry{Timestamp: time.Now().UTC(), Actor: boundedImpactText(actor, 80), Note: boundedImpactText(note, 240), Outcome: report.Outcome, Stable: report.CurrentReplay.Stable, Drifted: report.CurrentReplay.Drifted, MissingSource: report.CurrentReplay.MissingSource, ChangedEvidence: report.CurrentReplay.ChangedEvidence, MissingTask: report.CurrentReplay.MissingTask, InvalidFixture: report.CurrentReplay.InvalidFixture, BundleDigest: report.Baseline.BundleDigest}
}

func appendSourceFactReviewReplayBaselineComparisonFindings(report *SourceFactReviewReplayBaselineComparisonReport) {
	if report == nil {
		return
	}
	switch report.Outcome {
	case "stable":
		report.Findings = append(report.Findings, "Current replay matches the saved baseline counters and item outcomes.")
	case "improved":
		report.Findings = append(report.Findings, "Current replay has fewer blocking drift outcomes or more stable fixtures than the saved baseline.")
	case "changed":
		report.Findings = append(report.Findings, "Current replay changed without adding blocking drift; inspect changed evidence and fixture count deltas before refreshing the baseline.")
	case "regressed":
		report.Findings = append(report.Findings, "Current replay regressed against the saved baseline; inspect missing_task, missing_source, drifted, and invalid_fixture items before accepting KG changes.")
	}
	if len(report.Items) == 0 {
		report.Findings = append(report.Findings, "No replay items were available for item-level baseline comparison.")
	}
}

func normalizeSourceFactReviewReplayBaselineSaveRequest(request SourceFactReviewReplayBaselineSaveRequest) SourceFactReviewReplayBaselineSaveRequest {
	request.ID = strings.TrimSpace(request.ID)
	request.Name = boundedImpactText(request.Name, 120)
	request.Status = strings.TrimSpace(request.Status)
	if request.Status != "" {
		request.Status = normalizeSourceFactImpactStatus(request.Status)
	}
	request.Severity = normalizeSourceFactReviewSeverity(request.Severity)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.TaskIDs = normalizeReviewTaskIDs(request.TaskIDs)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	request.Tags = normalizeSourceFactReviewReplayBaselineTags(request.Tags)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	return request
}

func normalizeSourceFactReviewReplayBaselineCompareRequest(request SourceFactReviewReplayBaselineCompareRequest) SourceFactReviewReplayBaselineCompareRequest {
	request.BaselineID = strings.TrimSpace(request.BaselineID)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	return request
}

func normalizeSourceFactReviewReplayBaselineDeleteRequest(request SourceFactReviewReplayBaselineDeleteRequest) SourceFactReviewReplayBaselineDeleteRequest {
	request.BaselineID = strings.TrimSpace(request.BaselineID)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	return request
}

func normalizeSourceFactReviewReplayBaselines(baselines []SourceFactReviewReplayBaseline) []SourceFactReviewReplayBaseline {
	result := make([]SourceFactReviewReplayBaseline, 0, len(baselines))
	seen := map[string]struct{}{}
	for _, baseline := range baselines {
		baseline = normalizeSourceFactReviewReplayBaseline(baseline)
		if baseline.ID == "" || baseline.Name == "" {
			continue
		}
		if _, ok := seen[baseline.ID]; ok {
			continue
		}
		seen[baseline.ID] = struct{}{}
		result = append(result, baseline)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].UpdatedAt.Equal(result[right].UpdatedAt) {
			return result[left].Name < result[right].Name
		}
		return result[left].UpdatedAt.After(result[right].UpdatedAt)
	})
	return result
}

func normalizeSourceFactReviewReplayBaseline(baseline SourceFactReviewReplayBaseline) SourceFactReviewReplayBaseline {
	baseline.ID = strings.TrimSpace(baseline.ID)
	baseline.Name = boundedImpactText(baseline.Name, 120)
	baseline.Actor = boundedImpactText(baseline.Actor, 80)
	baseline.Note = boundedImpactText(baseline.Note, 240)
	baseline.Tags = normalizeSourceFactReviewReplayBaselineTags(baseline.Tags)
	baseline.Status = normalizeSourceFactReviewReplayBaselineStatus(baseline.Status)
	baseline.Filters = normalizeSourceFactReviewReplayRequest(baseline.Filters)
	baseline.Fixtures = normalizeSourceFactReviewReplayFixtures(baseline.Fixtures)
	baseline.Timeline = normalizeSourceFactReviewReplayBaselineTimeline(baseline.Timeline)
	if baseline.CreatedAt.IsZero() {
		baseline.CreatedAt = time.Now().UTC()
	}
	if baseline.UpdatedAt.IsZero() {
		baseline.UpdatedAt = baseline.CreatedAt
	}
	return baseline
}

func normalizeSourceFactReviewReplayBaselineTags(tags []string) []string {
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = boundedImpactText(tag, 40)
		if tag != "" {
			result = appendUnique(result, tag)
		}
	}
	sort.Strings(result)
	return result
}

func normalizeSourceFactReviewReplayBaselineTimeline(timeline []SourceFactReviewReplayBaselineTimelineEntry) []SourceFactReviewReplayBaselineTimelineEntry {
	result := make([]SourceFactReviewReplayBaselineTimelineEntry, 0, len(timeline))
	for _, entry := range timeline {
		entry.Actor = boundedImpactText(entry.Actor, 80)
		entry.Note = boundedImpactText(entry.Note, 240)
		entry.Outcome = boundedImpactText(entry.Outcome, 40)
		if entry.Timestamp.IsZero() {
			entry.Timestamp = time.Now().UTC()
		}
		result = append(result, entry)
	}
	sort.SliceStable(result, func(left int, right int) bool { return result[left].Timestamp.Before(result[right].Timestamp) })
	if len(result) > 100 {
		result = result[len(result)-100:]
	}
	return result
}

func requireSourceFactReviewBaselineConfirmation(confirmed bool, phrase string) error {
	if !confirmed || strings.TrimSpace(phrase) != SourceFactReviewBaselineConfirmationPhrase {
		return errors.New("baseline operation requires confirmed=true and confirmation_phrase=APPLY")
	}
	return nil
}

func normalizeSourceFactReviewReplayBaselineExportFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case SourceFactReviewBaselineExportFormatJSONL:
		return SourceFactReviewBaselineExportFormatJSONL
	case SourceFactReviewBaselineExportFormatCSV:
		return SourceFactReviewBaselineExportFormatCSV
	default:
		return SourceFactReviewBaselineExportFormatJSON
	}
}

func encodeSourceFactReviewReplayBaselineJSONL(report SourceFactReviewReplayBaselineComparisonReport) ([]byte, error) {
	var builder strings.Builder
	records := []any{
		map[string]any{"record_type": "baseline", "baseline": report.Baseline},
		map[string]any{"record_type": "comparison", "outcome": report.Outcome, "delta": report.Delta, "generated_at": report.GeneratedAt},
	}
	for _, timeline := range report.Timeline {
		records = append(records, map[string]any{"record_type": "timeline", "timeline": timeline})
	}
	for _, item := range report.Items {
		records = append(records, map[string]any{"record_type": "delta", "delta": item})
	}
	for _, record := range records {
		data, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		builder.Write(data)
		builder.WriteByte('\n')
	}
	return []byte(builder.String()), nil
}

func encodeSourceFactReviewReplayBaselineCSV(report SourceFactReviewReplayBaselineComparisonReport) ([]byte, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"baseline_id", "baseline_name", "comparison_outcome", "task_id", "record_id", "fact_path", "baseline_outcome", "current_outcome", "outcome_changed", "difference_delta", "summary"}); err != nil {
		return nil, err
	}
	for _, item := range report.Items {
		if err := writer.Write([]string{report.Baseline.ID, report.Baseline.Name, report.Outcome, item.TaskID, item.RecordID, item.FactPath, item.BaselineOutcome, item.CurrentOutcome, fmt.Sprintf("%t", item.OutcomeChanged), fmt.Sprintf("%d", item.DifferenceDelta), item.Summary}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return []byte(builder.String()), nil
}
