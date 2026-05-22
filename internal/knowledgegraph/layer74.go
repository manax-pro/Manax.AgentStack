package knowledgegraph

import (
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
	// SourceFactProtectedBaselineCIGateOutcomePassed marks a CI gate run with no unapproved blocking replay drift.
	SourceFactProtectedBaselineCIGateOutcomePassed = "passed"
	// SourceFactProtectedBaselineCIGateOutcomeFailed marks a CI gate run with at least one unapproved blocking replay drift.
	SourceFactProtectedBaselineCIGateOutcomeFailed = "failed"
	// SourceFactProtectedBaselineCIGateOutcomeNoProtectedBaseline marks a CI gate run where no protected baseline could be selected.
	SourceFactProtectedBaselineCIGateOutcomeNoProtectedBaseline = "no_protected_baseline"

	// SourceFactProtectedBaselineCIGateExportFormatJSON renders the full CI gate report as formatted JSON.
	SourceFactProtectedBaselineCIGateExportFormatJSON = "json"
	// SourceFactProtectedBaselineCIGateExportFormatJSONL renders report-level and blocker-level CI records as newline-delimited JSON.
	SourceFactProtectedBaselineCIGateExportFormatJSONL = "jsonl"
	// SourceFactProtectedBaselineCIGateExportFormatCSV renders a compact blocker table for CI artifacts.
	SourceFactProtectedBaselineCIGateExportFormatCSV = "csv"
	// SourceFactProtectedBaselineCIGateExportFormatSARIF renders blockers as SARIF 2.1.0 results for GitHub code scanning.
	SourceFactProtectedBaselineCIGateExportFormatSARIF = "sarif"
	// SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations renders blockers as GitHub workflow command annotations.
	SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations = "github-annotations"
	// SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary renders a Markdown summary optimized for GITHUB_STEP_SUMMARY.
	SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary = "github-step-summary"
	// SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate renders a copy-paste accepted-drift override JSON template.
	SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate = "override-template"
)

// SourceFactReviewProtectedBaselineCIGateRequest configures one protected-baseline replay gate run.
type SourceFactReviewProtectedBaselineCIGateRequest struct {
	// BaselineID optionally selects one protected baseline; empty selects the newest protected baseline.
	BaselineID string `json:"baseline_id,omitempty"`
	// Status optionally restricts replayed tasks to one review status when the selected baseline stores broad filters.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts replayed tasks to one dashboard severity when the selected baseline stores broad filters.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts replay to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts replay to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restrict replay to explicit impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds replay items, blocker rows, and retained diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the CI job, CLI command, WebUI, or deployment surface running the gate.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation for why this CI gate was run.
	Note string `json:"note,omitempty"`
	// FailOnChangedEvidence upgrades changed_evidence replay outcomes from warnings to blocking CI failures.
	FailOnChangedEvidence bool `json:"fail_on_changed_evidence,omitempty"`
	// Override accepts explicit, local exceptions for known drift that has already been reviewed.
	Override SourceFactReviewProtectedBaselineCIGateOverride `json:"override,omitempty"`
	// EncodedOverride optionally carries a JSON override file body for API and CLI callers.
	EncodedOverride string `json:"encoded_override,omitempty"`
	// WebUIBaseURL optionally prefixes generated Knowledge Graph drilldown links in CI summaries.
	WebUIBaseURL string `json:"webui_base_url,omitempty"`
}

// SourceFactReviewProtectedBaselineCIGateOverride is an operator-owned exception file for accepted KG replay drift.
type SourceFactReviewProtectedBaselineCIGateOverride struct {
	// Version identifies the override schema version.
	Version int `json:"version"`
	// BaselineID optionally restricts the override to one protected baseline identifier.
	BaselineID string `json:"baseline_id,omitempty"`
	// ExpiresAt optionally expires every entry in this override file.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	// Reason stores a bounded human explanation for the override file.
	Reason string `json:"reason,omitempty"`
	// AcceptedDrifts lists explicit task-level drift exceptions.
	AcceptedDrifts []SourceFactReviewProtectedBaselineCIGateOverrideEntry `json:"accepted_drifts,omitempty"`
}

// SourceFactReviewProtectedBaselineCIGateOverrideEntry accepts one known replay drift item.
type SourceFactReviewProtectedBaselineCIGateOverrideEntry struct {
	// TaskID identifies the replay item whose blocking drift is accepted.
	TaskID string `json:"task_id"`
	// Outcome optionally restricts the entry to drifted, missing_source, missing_task, changed_evidence, or invalid_fixture.
	Outcome string `json:"outcome,omitempty"`
	// Field optionally restricts the entry to one field-level replay difference.
	Field string `json:"field,omitempty"`
	// RowHash optionally binds the entry to the exported fixture row hash.
	RowHash string `json:"row_hash,omitempty"`
	// Reason explains why this drift is accepted by the CI gate.
	Reason string `json:"reason"`
	// ExpiresAt optionally expires this individual drift override.
	ExpiresAt time.Time `json:"expires_at,omitempty"`
}

// SourceFactReviewProtectedBaselineCIGateReport is the machine-readable CI decision over one protected replay baseline.
type SourceFactReviewProtectedBaselineCIGateReport struct {
	// GeneratedAt is the UTC time when the gate report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Outcome is passed, failed, or no_protected_baseline.
	Outcome string `json:"outcome"`
	// Passed reports whether the CI gate should exit successfully.
	Passed bool `json:"passed"`
	// Baseline stores the protected baseline used as the authority for this gate.
	Baseline SourceFactReviewReplayBaselineSummary `json:"baseline,omitempty"`
	// Request stores the normalized gate request without unbounded encoded override text.
	Request SourceFactReviewProtectedBaselineCIGateRequest `json:"request"`
	// Comparison contains the baseline-vs-current replay comparison produced by the replay layer.
	Comparison *SourceFactReviewReplayBaselineComparisonReport `json:"comparison,omitempty"`
	// ByOutcome counts current replay items by replay outcome.
	ByOutcome map[string]int `json:"by_outcome,omitempty"`
	// Blockers lists unapproved replay items that fail the CI gate.
	Blockers []SourceFactReviewProtectedBaselineCIGateBlocker `json:"blockers,omitempty"`
	// AllowedOverrides lists blocking replay items accepted by the explicit override file.
	AllowedOverrides []SourceFactReviewProtectedBaselineCIGateAllowedOverride `json:"allowed_overrides,omitempty"`
	// UnusedOverrides lists override entries that did not match any blocking current replay item.
	UnusedOverrides []SourceFactReviewProtectedBaselineCIGateOverrideEntry `json:"unused_overrides,omitempty"`
	// Findings contains deterministic CI interpretation notes.
	Findings []string `json:"findings,omitempty"`
	// ReportHash is a SHA-256 digest over the normalized gate outcome and blocker payload.
	ReportHash string `json:"report_hash"`
}

// SourceFactReviewProtectedBaselineCIGateBlocker is one unapproved replay item that fails CI.
type SourceFactReviewProtectedBaselineCIGateBlocker struct {
	// TaskID identifies the source-fact edit impact task that drifted.
	TaskID string `json:"task_id,omitempty"`
	// RecordID identifies the people-memory record affected by the drift.
	RecordID string `json:"record_id,omitempty"`
	// FactPath identifies the exact source-fact path affected by the drift.
	FactPath string `json:"fact_path,omitempty"`
	// Outcome is the replay outcome that made the item blocking.
	Outcome string `json:"outcome"`
	// RowHash links the blocker to the exported regression fixture when available.
	RowHash string `json:"row_hash,omitempty"`
	// Severity is the dashboard severity captured by the fixture or current task.
	Severity string `json:"severity,omitempty"`
	// DifferenceCount is the number of field-level replay differences.
	DifferenceCount int `json:"difference_count"`
	// Differences contains bounded field-level mismatch details useful in CI logs.
	Differences []SourceFactReviewAuditReplayDifference `json:"differences,omitempty"`
	// Message explains why the gate blocked this item.
	Message string `json:"message"`
}

// SourceFactReviewProtectedBaselineCIGateAllowedOverride records one blocker accepted by the override file.
type SourceFactReviewProtectedBaselineCIGateAllowedOverride struct {
	// Blocker stores the replay item that would otherwise fail the gate.
	Blocker SourceFactReviewProtectedBaselineCIGateBlocker `json:"blocker"`
	// Override stores the exact override entry that accepted the blocker.
	Override SourceFactReviewProtectedBaselineCIGateOverrideEntry `json:"override"`
}

// SourceFactReviewProtectedBaselineCIGateEncodedExport contains encoded CI gate report bytes and HTTP metadata.
type SourceFactReviewProtectedBaselineCIGateEncodedExport struct {
	// Format is the normalized export format.
	Format string `json:"format"`
	// MIMEType is the HTTP response content type for Data.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred download extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded gate report body.
	Data []byte `json:"-"`
}

// SourceFactReviewProtectedBaselineCIGate replays a protected baseline and returns a CI pass/fail decision.
func (s *Store) SourceFactReviewProtectedBaselineCIGate(source people.Workspace, request SourceFactReviewProtectedBaselineCIGateRequest) (SourceFactReviewProtectedBaselineCIGateReport, error) {
	if s == nil {
		return SourceFactReviewProtectedBaselineCIGateReport{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewProtectedBaselineCIGateRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactReviewProtectedBaselineCIGateReport{}, err
	}
	baseline, ok := selectSourceFactReviewProtectedBaseline(workspace.SourceFactReviewReplayBaselines, request.BaselineID)
	if !ok {
		report := SourceFactReviewProtectedBaselineCIGateReport{GeneratedAt: time.Now().UTC(), Outcome: SourceFactProtectedBaselineCIGateOutcomeNoProtectedBaseline, Passed: false, Request: sanitizeSourceFactReviewProtectedBaselineCIGateRequest(request), Findings: []string{"No protected replay baseline is available for the CI gate."}}
		report.ReportHash = sourceFactReviewProtectedBaselineCIGateReportHash(report)
		return report, nil
	}
	request.BaselineID = baseline.ID
	comparison, err := s.CompareSourceFactReviewReplayBaseline(source, SourceFactReviewReplayBaselineCompareRequest{BaselineID: baseline.ID, Limit: request.Limit, Actor: request.Actor, Note: request.Note})
	if err != nil {
		return SourceFactReviewProtectedBaselineCIGateReport{}, err
	}
	return BuildSourceFactReviewProtectedBaselineCIGateReport(baseline, comparison, request), nil
}

// BuildSourceFactReviewProtectedBaselineCIGateReport converts a replay comparison into a deterministic CI decision.
func BuildSourceFactReviewProtectedBaselineCIGateReport(baseline SourceFactReviewReplayBaseline, comparison SourceFactReviewReplayBaselineComparisonReport, request SourceFactReviewProtectedBaselineCIGateRequest) SourceFactReviewProtectedBaselineCIGateReport {
	request = normalizeSourceFactReviewProtectedBaselineCIGateRequest(request)
	baseline = normalizeSourceFactReviewReplayBaseline(baseline)
	override := normalizeSourceFactReviewProtectedBaselineCIGateOverride(request.Override)
	now := time.Now().UTC()
	report := SourceFactReviewProtectedBaselineCIGateReport{GeneratedAt: now, Outcome: SourceFactProtectedBaselineCIGateOutcomePassed, Passed: true, Baseline: sourceFactReviewReplayBaselineSummary(baseline), Request: sanitizeSourceFactReviewProtectedBaselineCIGateRequest(request), Comparison: &comparison, ByOutcome: map[string]int{}}
	overrideMatched := make([]bool, len(override.AcceptedDrifts))
	if baseline.Status != SourceFactReviewReplayBaselineStatusProtected {
		report.Blockers = append(report.Blockers, SourceFactReviewProtectedBaselineCIGateBlocker{TaskID: baseline.ID, Outcome: "baseline_not_protected", Severity: "blocker", Message: "The selected baseline is not protected; promote it through baseline policy before using it as a CI authority."})
	}
	for _, item := range comparison.CurrentReplay.Items {
		report.ByOutcome[item.Outcome]++
		if !sourceFactReviewProtectedBaselineCIGateOutcomeBlocks(item.Outcome, request.FailOnChangedEvidence) {
			continue
		}
		blocker := sourceFactReviewProtectedBaselineCIGateBlocker(item)
		matched := -1
		for index, entry := range override.AcceptedDrifts {
			if sourceFactReviewProtectedBaselineCIGateOverrideMatches(entry, baseline.ID, item, blocker, now, override) {
				matched = index
				break
			}
		}
		if matched >= 0 {
			overrideMatched[matched] = true
			report.AllowedOverrides = append(report.AllowedOverrides, SourceFactReviewProtectedBaselineCIGateAllowedOverride{Blocker: blocker, Override: override.AcceptedDrifts[matched]})
			continue
		}
		report.Blockers = append(report.Blockers, blocker)
	}
	for index, entry := range override.AcceptedDrifts {
		if !overrideMatched[index] {
			report.UnusedOverrides = append(report.UnusedOverrides, entry)
		}
	}
	if comparison.Outcome == "regressed" && len(report.Blockers) == 0 {
		report.Findings = append(report.Findings, "Baseline comparison outcome is regressed, but every blocking replay item was accepted by the override file.")
	}
	if len(report.Blockers) > 0 {
		report.Passed = false
		report.Outcome = SourceFactProtectedBaselineCIGateOutcomeFailed
		report.Findings = append(report.Findings, fmt.Sprintf("CI gate failed with %d unapproved blocking replay items.", len(report.Blockers)))
	} else {
		report.Findings = append(report.Findings, "CI gate passed: no unapproved blocking replay drift was found against the protected baseline.")
	}
	if len(report.AllowedOverrides) > 0 {
		report.Findings = append(report.Findings, fmt.Sprintf("%d blocking replay items were accepted by explicit override entries.", len(report.AllowedOverrides)))
	}
	if len(report.UnusedOverrides) > 0 {
		report.Findings = append(report.Findings, fmt.Sprintf("%d override entries did not match current blocking replay items.", len(report.UnusedOverrides)))
	}
	sortSourceFactReviewProtectedBaselineCIGateBlockers(report.Blockers)
	sortSourceFactReviewProtectedBaselineCIGateAllowedOverrides(report.AllowedOverrides)
	report.ReportHash = sourceFactReviewProtectedBaselineCIGateReportHash(report)
	return report
}

// DecodeSourceFactReviewProtectedBaselineCIGateOverride parses a JSON override file for accepted replay drift.
func DecodeSourceFactReviewProtectedBaselineCIGateOverride(data []byte) (SourceFactReviewProtectedBaselineCIGateOverride, error) {
	if len(strings.TrimSpace(string(data))) == 0 {
		return SourceFactReviewProtectedBaselineCIGateOverride{}, nil
	}
	var override SourceFactReviewProtectedBaselineCIGateOverride
	if err := json.Unmarshal(data, &override); err != nil {
		return SourceFactReviewProtectedBaselineCIGateOverride{}, err
	}
	return normalizeSourceFactReviewProtectedBaselineCIGateOverride(override), nil
}

// EncodeSourceFactReviewProtectedBaselineCIGateReport renders a CI gate report as JSON, JSONL, CSV, SARIF, or GitHub annotation bytes.
func EncodeSourceFactReviewProtectedBaselineCIGateReport(report SourceFactReviewProtectedBaselineCIGateReport, format string) (SourceFactReviewProtectedBaselineCIGateEncodedExport, error) {
	format = normalizeSourceFactReviewProtectedBaselineCIGateExportFormat(format)
	switch format {
	case SourceFactProtectedBaselineCIGateExportFormatJSON:
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SourceFactProtectedBaselineCIGateExportFormatJSONL:
		data, err := encodeSourceFactReviewProtectedBaselineCIGateJSONL(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: data}, nil
	case SourceFactProtectedBaselineCIGateExportFormatCSV:
		data, err := encodeSourceFactReviewProtectedBaselineCIGateCSV(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "text/csv; charset=utf-8", FileExtension: "csv", Data: data}, nil
	case SourceFactProtectedBaselineCIGateExportFormatSARIF:
		data, err := encodeSourceFactReviewProtectedBaselineCIGateSARIF(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "application/sarif+json; charset=utf-8", FileExtension: "sarif", Data: data}, nil
	case SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations:
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "text/plain; charset=utf-8", FileExtension: "annotations.txt", Data: encodeSourceFactReviewProtectedBaselineCIGateGitHubAnnotations(report)}, nil
	case SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary:
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "text/markdown; charset=utf-8", FileExtension: "summary.md", Data: encodeSourceFactReviewProtectedBaselineCIGateGitHubStepSummary(report)}, nil
	case SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate:
		data, err := encodeSourceFactReviewProtectedBaselineCIGateOverrideTemplate(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "override-template.json", Data: data}, nil
	default:
		return SourceFactReviewProtectedBaselineCIGateEncodedExport{}, fmt.Errorf("unsupported protected baseline CI gate export format %q", format)
	}
}

func selectSourceFactReviewProtectedBaseline(baselines []SourceFactReviewReplayBaseline, id string) (SourceFactReviewReplayBaseline, bool) {
	baselines = normalizeSourceFactReviewReplayBaselines(baselines)
	id = strings.TrimSpace(id)
	if id != "" {
		for _, baseline := range baselines {
			if baseline.ID == id && baseline.Status == SourceFactReviewReplayBaselineStatusProtected {
				return baseline, true
			}
		}
		return SourceFactReviewReplayBaseline{}, false
	}
	var selected SourceFactReviewReplayBaseline
	ok := false
	for _, baseline := range baselines {
		if baseline.Status != SourceFactReviewReplayBaselineStatusProtected {
			continue
		}
		if !ok || baseline.UpdatedAt.After(selected.UpdatedAt) || baseline.UpdatedAt.Equal(selected.UpdatedAt) && baseline.CreatedAt.After(selected.CreatedAt) {
			selected = baseline
			ok = true
		}
	}
	return selected, ok
}

func sourceFactReviewProtectedBaselineCIGateOutcomeBlocks(outcome string, failChangedEvidence bool) bool {
	switch strings.TrimSpace(outcome) {
	case SourceFactAuditReplayOutcomeDrifted, SourceFactAuditReplayOutcomeMissingSource, SourceFactAuditReplayOutcomeMissingTask, SourceFactAuditReplayOutcomeInvalidFixture:
		return true
	case SourceFactAuditReplayOutcomeChangedEvidence:
		return failChangedEvidence
	default:
		return false
	}
}

func sourceFactReviewProtectedBaselineCIGateBlocker(item SourceFactReviewAuditReplayItem) SourceFactReviewProtectedBaselineCIGateBlocker {
	blocker := SourceFactReviewProtectedBaselineCIGateBlocker{TaskID: item.Fixture.TaskID, RecordID: item.Fixture.RecordID, FactPath: item.Fixture.FactPath, Outcome: item.Outcome, RowHash: item.Fixture.RowHash, Severity: item.Fixture.Severity, DifferenceCount: len(item.Differences), Differences: item.Differences}
	if blocker.Severity == "" && item.CurrentTask != nil {
		blocker.Severity = item.CurrentTask.Severity
	}
	switch item.Outcome {
	case SourceFactAuditReplayOutcomeDrifted:
		blocker.Message = "Replay item drifted from the protected baseline."
	case SourceFactAuditReplayOutcomeMissingSource:
		blocker.Message = "Replay source record or exact source fact no longer resolves."
	case SourceFactAuditReplayOutcomeMissingTask:
		blocker.Message = "Replay impact task is missing from the current graph workspace."
	case SourceFactAuditReplayOutcomeInvalidFixture:
		blocker.Message = "Replay fixture is invalid and cannot be trusted as a CI invariant."
	case SourceFactAuditReplayOutcomeChangedEvidence:
		blocker.Message = "Replay evidence changed and this gate is configured to fail on changed_evidence."
	default:
		blocker.Message = "Replay item blocks the protected-baseline CI gate."
	}
	return blocker
}

func sourceFactReviewProtectedBaselineCIGateOverrideMatches(entry SourceFactReviewProtectedBaselineCIGateOverrideEntry, baselineID string, item SourceFactReviewAuditReplayItem, blocker SourceFactReviewProtectedBaselineCIGateBlocker, now time.Time, file SourceFactReviewProtectedBaselineCIGateOverride) bool {
	if file.BaselineID != "" && file.BaselineID != baselineID {
		return false
	}
	if !file.ExpiresAt.IsZero() && now.After(file.ExpiresAt) {
		return false
	}
	if !entry.ExpiresAt.IsZero() && now.After(entry.ExpiresAt) {
		return false
	}
	if entry.TaskID == "" || entry.TaskID != blocker.TaskID {
		return false
	}
	if entry.Outcome != "" && entry.Outcome != blocker.Outcome {
		return false
	}
	if entry.RowHash != "" && entry.RowHash != blocker.RowHash && entry.RowHash != item.Fixture.RowHash {
		return false
	}
	if entry.Field != "" {
		matched := false
		for _, diff := range item.Differences {
			if diff.Field == entry.Field {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	if !sourceFactReviewProtectedBaselineCIGateReasonLooksReviewed(entry.Reason) {
		return false
	}
	if file.Reason != "" && !sourceFactReviewProtectedBaselineCIGateReasonLooksReviewed(file.Reason) {
		return false
	}
	return true
}

func normalizeSourceFactReviewProtectedBaselineCIGateRequest(request SourceFactReviewProtectedBaselineCIGateRequest) SourceFactReviewProtectedBaselineCIGateRequest {
	request.BaselineID = strings.TrimSpace(request.BaselineID)
	if strings.TrimSpace(request.Status) != "" {
		request.Status = normalizeSourceFactImpactStatus(request.Status)
	}
	request.Severity = normalizeSourceFactReviewSeverity(request.Severity)
	request.RecordID = strings.TrimSpace(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.TaskIDs = normalizeReviewTaskIDs(request.TaskIDs)
	if request.Limit <= 0 || request.Limit > 500 {
		request.Limit = 120
	}
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	if strings.TrimSpace(request.EncodedOverride) != "" {
		if override, err := DecodeSourceFactReviewProtectedBaselineCIGateOverride([]byte(request.EncodedOverride)); err == nil {
			request.Override = override
		}
	}
	request.EncodedOverride = ""
	request.Override = normalizeSourceFactReviewProtectedBaselineCIGateOverride(request.Override)
	request.WebUIBaseURL = normalizeSourceFactReviewProtectedBaselineCIGateWebUIBaseURL(request.WebUIBaseURL)
	return request
}

func sanitizeSourceFactReviewProtectedBaselineCIGateRequest(request SourceFactReviewProtectedBaselineCIGateRequest) SourceFactReviewProtectedBaselineCIGateRequest {
	request.EncodedOverride = ""
	return request
}

func normalizeSourceFactReviewProtectedBaselineCIGateOverride(override SourceFactReviewProtectedBaselineCIGateOverride) SourceFactReviewProtectedBaselineCIGateOverride {
	override.BaselineID = strings.TrimSpace(override.BaselineID)
	override.Reason = boundedImpactText(override.Reason, 240)
	if override.Version == 0 {
		override.Version = 1
	}
	entries := make([]SourceFactReviewProtectedBaselineCIGateOverrideEntry, 0, len(override.AcceptedDrifts))
	seen := map[string]struct{}{}
	for _, entry := range override.AcceptedDrifts {
		entry.TaskID = strings.TrimSpace(entry.TaskID)
		entry.Outcome = strings.TrimSpace(entry.Outcome)
		entry.Field = strings.TrimSpace(entry.Field)
		entry.RowHash = strings.TrimSpace(entry.RowHash)
		entry.Reason = boundedImpactText(entry.Reason, 240)
		if entry.TaskID == "" || entry.Reason == "" {
			continue
		}
		key := entry.TaskID + "\x00" + entry.Outcome + "\x00" + entry.Field + "\x00" + entry.RowHash
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		entries = append(entries, entry)
	}
	sort.SliceStable(entries, func(left int, right int) bool {
		if entries[left].TaskID != entries[right].TaskID {
			return entries[left].TaskID < entries[right].TaskID
		}
		if entries[left].Outcome != entries[right].Outcome {
			return entries[left].Outcome < entries[right].Outcome
		}
		return entries[left].Field < entries[right].Field
	})
	override.AcceptedDrifts = entries
	return override
}

func normalizeSourceFactReviewProtectedBaselineCIGateExportFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case SourceFactProtectedBaselineCIGateExportFormatJSONL:
		return SourceFactProtectedBaselineCIGateExportFormatJSONL
	case SourceFactProtectedBaselineCIGateExportFormatCSV:
		return SourceFactProtectedBaselineCIGateExportFormatCSV
	case SourceFactProtectedBaselineCIGateExportFormatSARIF:
		return SourceFactProtectedBaselineCIGateExportFormatSARIF
	case SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations, "annotations", "github_annotation", "github_annotations":
		return SourceFactProtectedBaselineCIGateExportFormatGitHubAnnotations
	case SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary, "summary", "github_summary", "github-summary", "markdown", "md":
		return SourceFactProtectedBaselineCIGateExportFormatGitHubStepSummary
	case SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate, "override", "override_template", "accepted-drift-template":
		return SourceFactProtectedBaselineCIGateExportFormatOverrideTemplate
	default:
		return SourceFactProtectedBaselineCIGateExportFormatJSON
	}
}

func sortSourceFactReviewProtectedBaselineCIGateBlockers(blockers []SourceFactReviewProtectedBaselineCIGateBlocker) {
	sort.SliceStable(blockers, func(left int, right int) bool {
		if blockers[left].Outcome != blockers[right].Outcome {
			return blockers[left].Outcome < blockers[right].Outcome
		}
		if blockers[left].RecordID != blockers[right].RecordID {
			return blockers[left].RecordID < blockers[right].RecordID
		}
		if blockers[left].FactPath != blockers[right].FactPath {
			return blockers[left].FactPath < blockers[right].FactPath
		}
		return blockers[left].TaskID < blockers[right].TaskID
	})
}

func sortSourceFactReviewProtectedBaselineCIGateAllowedOverrides(overrides []SourceFactReviewProtectedBaselineCIGateAllowedOverride) {
	sort.SliceStable(overrides, func(left int, right int) bool {
		return overrides[left].Blocker.TaskID < overrides[right].Blocker.TaskID
	})
}

func sourceFactReviewProtectedBaselineCIGateReportHash(report SourceFactReviewProtectedBaselineCIGateReport) string {
	payload := struct {
		Outcome          string                                           `json:"outcome"`
		Passed           bool                                             `json:"passed"`
		BaselineID       string                                           `json:"baseline_id,omitempty"`
		Blockers         []SourceFactReviewProtectedBaselineCIGateBlocker `json:"blockers,omitempty"`
		AllowedOverrides int                                              `json:"allowed_overrides"`
	}{Outcome: report.Outcome, Passed: report.Passed, BaselineID: report.Baseline.ID, Blockers: report.Blockers, AllowedOverrides: len(report.AllowedOverrides)}
	data, _ := json.Marshal(payload)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func encodeSourceFactReviewProtectedBaselineCIGateJSONL(report SourceFactReviewProtectedBaselineCIGateReport) ([]byte, error) {
	var builder strings.Builder
	summary, err := json.Marshal(map[string]any{"record_type": "ci_gate_summary", "outcome": report.Outcome, "passed": report.Passed, "baseline": report.Baseline, "report_hash": report.ReportHash, "blocker_count": len(report.Blockers), "allowed_override_count": len(report.AllowedOverrides)})
	if err != nil {
		return nil, err
	}
	builder.Write(summary)
	builder.WriteByte('\n')
	for _, blocker := range report.Blockers {
		data, err := json.Marshal(map[string]any{"record_type": "ci_gate_blocker", "blocker": blocker})
		if err != nil {
			return nil, err
		}
		builder.Write(data)
		builder.WriteByte('\n')
	}
	for _, override := range report.AllowedOverrides {
		data, err := json.Marshal(map[string]any{"record_type": "ci_gate_allowed_override", "allowed_override": override})
		if err != nil {
			return nil, err
		}
		builder.Write(data)
		builder.WriteByte('\n')
	}
	return []byte(builder.String()), nil
}

func encodeSourceFactReviewProtectedBaselineCIGateSARIF(report SourceFactReviewProtectedBaselineCIGateReport) ([]byte, error) {
	rules := []map[string]any{
		sourceFactReviewProtectedBaselineCIGateSARIFRule(SourceFactAuditReplayOutcomeDrifted, "KG replay drift", "The current KG replay result differs from the protected baseline fixture."),
		sourceFactReviewProtectedBaselineCIGateSARIFRule(SourceFactAuditReplayOutcomeMissingSource, "Missing source fact", "The source people-memory record or exact editable fact referenced by a protected baseline fixture no longer resolves."),
		sourceFactReviewProtectedBaselineCIGateSARIFRule(SourceFactAuditReplayOutcomeMissingTask, "Missing impact task", "The source-fact edit impact task referenced by a protected baseline fixture no longer exists in the graph workspace."),
		sourceFactReviewProtectedBaselineCIGateSARIFRule(SourceFactAuditReplayOutcomeInvalidFixture, "Invalid replay fixture", "A protected baseline regression fixture is malformed or cannot be trusted as a CI invariant."),
		sourceFactReviewProtectedBaselineCIGateSARIFRule(SourceFactAuditReplayOutcomeChangedEvidence, "Changed review evidence", "The review evidence associated with a protected baseline fixture changed and the CI gate is configured to treat that as blocking."),
	}
	results := make([]map[string]any, 0, len(report.Blockers))
	for _, blocker := range report.Blockers {
		results = append(results, sourceFactReviewProtectedBaselineCIGateSARIFResult(report, blocker))
	}
	document := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []map[string]any{{
			"tool": map[string]any{"driver": map[string]any{
				"name":           "Manax KG protected baseline gate",
				"informationUri": "docs/kg-protected-baseline-gate.md",
				"rules":          rules,
			}},
			"automationDetails": map[string]any{"id": "manax/kg-protected-baseline-gate"},
			"invocations":       []map[string]any{{"executionSuccessful": report.Passed, "properties": map[string]any{"outcome": report.Outcome, "baseline_id": report.Baseline.ID, "report_hash": report.ReportHash}}},
			"results":           results,
			"properties":        map[string]any{"baseline_id": report.Baseline.ID, "baseline_name": report.Baseline.Name, "outcome": report.Outcome, "passed": report.Passed, "report_hash": report.ReportHash, "blocker_count": len(report.Blockers), "allowed_override_count": len(report.AllowedOverrides)},
		}},
	}
	data, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func sourceFactReviewProtectedBaselineCIGateSARIFRule(outcome string, name string, description string) map[string]any {
	return map[string]any{
		"id":               sourceFactReviewProtectedBaselineCIGateSARIFRuleID(outcome),
		"name":             name,
		"shortDescription": map[string]any{"text": name},
		"fullDescription":  map[string]any{"text": description},
		"help":             map[string]any{"text": "Review the source-fact evidence drilldown, decide whether the drift is accepted, and record an explicit accepted-drift override only after manual review."},
		"properties":       map[string]any{"precision": "high", "tags": []string{"knowledge-graph", "baseline", "regression-gate"}},
	}
}

func sourceFactReviewProtectedBaselineCIGateSARIFResult(report SourceFactReviewProtectedBaselineCIGateReport, blocker SourceFactReviewProtectedBaselineCIGateBlocker) map[string]any {
	message := strings.TrimSpace(fmt.Sprintf("%s task=%s record=%s fact_path=%s outcome=%s differences=%d", blocker.Message, blocker.TaskID, blocker.RecordID, blocker.FactPath, blocker.Outcome, blocker.DifferenceCount))
	if message == "" {
		message = "KG protected baseline replay produced an unapproved blocker."
	}
	result := map[string]any{
		"ruleId":  sourceFactReviewProtectedBaselineCIGateSARIFRuleID(blocker.Outcome),
		"level":   "error",
		"message": map[string]any{"text": message},
		"locations": []map[string]any{{"physicalLocation": map[string]any{
			"artifactLocation": map[string]any{"uri": "docs/kg-protected-baseline-gate.md"},
			"region":           map[string]any{"startLine": 1, "startColumn": 1},
		}}},
		"partialFingerprints": map[string]any{"task_id": blocker.TaskID, "row_hash": blocker.RowHash, "report_hash": report.ReportHash},
		"properties":          map[string]any{"baseline_id": report.Baseline.ID, "baseline_name": report.Baseline.Name, "task_id": blocker.TaskID, "record_id": blocker.RecordID, "fact_path": blocker.FactPath, "replay_outcome": blocker.Outcome, "severity": blocker.Severity, "difference_count": blocker.DifferenceCount, "row_hash": blocker.RowHash, "report_hash": report.ReportHash},
	}
	if len(blocker.Differences) > 0 {
		result["properties"].(map[string]any)["differences"] = blocker.Differences
	}
	return result
}

func sourceFactReviewProtectedBaselineCIGateSARIFRuleID(outcome string) string {
	outcome = strings.TrimSpace(outcome)
	if outcome == "" {
		outcome = "unknown"
	}
	return "manax.kg.baseline." + strings.ReplaceAll(outcome, "_", "-")
}

func encodeSourceFactReviewProtectedBaselineCIGateGitHubAnnotations(report SourceFactReviewProtectedBaselineCIGateReport) []byte {
	var builder strings.Builder
	if len(report.Blockers) == 0 {
		builder.WriteString("::notice file=docs/kg-protected-baseline-gate.md,line=1,title=")
		builder.WriteString(githubWorkflowCommandProperty("KG protected baseline gate"))
		builder.WriteString("::")
		builder.WriteString(githubWorkflowCommandMessage(fmt.Sprintf("passed baseline=%s outcome=%s report_hash=%s", report.Baseline.ID, report.Outcome, report.ReportHash)))
		builder.WriteByte('\n')
		return []byte(builder.String())
	}
	for _, blocker := range report.Blockers {
		builder.WriteString("::error file=docs/kg-protected-baseline-gate.md,line=1,title=")
		builder.WriteString(githubWorkflowCommandProperty("KG baseline drift: " + blocker.Outcome))
		builder.WriteString("::")
		builder.WriteString(githubWorkflowCommandMessage(fmt.Sprintf("task=%s record=%s fact_path=%s severity=%s differences=%d message=%s", blocker.TaskID, blocker.RecordID, blocker.FactPath, blocker.Severity, blocker.DifferenceCount, blocker.Message)))
		builder.WriteByte('\n')
	}
	for _, allowed := range report.AllowedOverrides {
		builder.WriteString("::warning file=docs/kg-protected-baseline-gate.md,line=1,title=")
		builder.WriteString(githubWorkflowCommandProperty("KG accepted drift override"))
		builder.WriteString("::")
		builder.WriteString(githubWorkflowCommandMessage(fmt.Sprintf("task=%s outcome=%s reason=%s", allowed.Blocker.TaskID, allowed.Blocker.Outcome, allowed.Override.Reason)))
		builder.WriteByte('\n')
	}
	return []byte(builder.String())
}

func githubWorkflowCommandProperty(value string) string {
	value = githubWorkflowCommandMessage(value)
	value = strings.ReplaceAll(value, ":", "%3A")
	value = strings.ReplaceAll(value, ",", "%2C")
	return value
}

func githubWorkflowCommandMessage(value string) string {
	value = strings.ReplaceAll(value, "%", "%25")
	value = strings.ReplaceAll(value, "\r", "%0D")
	value = strings.ReplaceAll(value, "\n", "%0A")
	return value
}

func encodeSourceFactReviewProtectedBaselineCIGateCSV(report SourceFactReviewProtectedBaselineCIGateReport) ([]byte, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"baseline_id", "passed", "outcome", "task_id", "record_id", "fact_path", "replay_outcome", "severity", "difference_count", "row_hash", "message"}); err != nil {
		return nil, err
	}
	if len(report.Blockers) == 0 {
		if err := writer.Write([]string{report.Baseline.ID, fmt.Sprintf("%t", report.Passed), report.Outcome, "", "", "", "", "", "0", "", ""}); err != nil {
			return nil, err
		}
	}
	for _, blocker := range report.Blockers {
		if err := writer.Write([]string{report.Baseline.ID, fmt.Sprintf("%t", report.Passed), report.Outcome, blocker.TaskID, blocker.RecordID, blocker.FactPath, blocker.Outcome, blocker.Severity, fmt.Sprintf("%d", blocker.DifferenceCount), blocker.RowHash, blocker.Message}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return []byte(builder.String()), nil
}
