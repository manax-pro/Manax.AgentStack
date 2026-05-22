package knowledgegraph

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	// SourceFactReviewReplayBaselineStatusCandidate marks a baseline that can be compared, promoted, or pruned by retention.
	SourceFactReviewReplayBaselineStatusCandidate = "candidate"
	// SourceFactReviewReplayBaselineStatusProtected marks a baseline that is retained as a regression authority and cannot be deleted accidentally.
	SourceFactReviewReplayBaselineStatusProtected = "protected"
	// SourceFactReviewReplayBaselineStatusArchived marks a baseline that is kept for history but is eligible for retention pruning.
	SourceFactReviewReplayBaselineStatusArchived = "archived"

	// SourceFactReviewReplayBaselinePolicyExportFormatJSON renders the full policy or retention report as JSON.
	SourceFactReviewReplayBaselinePolicyExportFormatJSON = "json"
	// SourceFactReviewReplayBaselinePolicyExportFormatJSONL renders compact baseline policy rows as newline-delimited JSON.
	SourceFactReviewReplayBaselinePolicyExportFormatJSONL = "jsonl"
	// SourceFactReviewReplayBaselinePolicyExportFormatCSV renders compact baseline policy rows as CSV.
	SourceFactReviewReplayBaselinePolicyExportFormatCSV = "csv"
)

// SourceFactReviewReplayBaselinePolicyUpdateRequest changes one replay baseline's retention status.
type SourceFactReviewReplayBaselinePolicyUpdateRequest struct {
	// BaselineID identifies the baseline whose status should be changed.
	BaselineID string `json:"baseline_id"`
	// Status is the target retention status: candidate, protected, or archived.
	Status string `json:"status"`
	// ProtectedBaselineID optionally names the protected baseline used as the authority before promoting a candidate.
	ProtectedBaselineID string `json:"protected_baseline_id,omitempty"`
	// AllowRegression explicitly permits a candidate promotion even when it regresses against the selected protected baseline.
	AllowRegression bool `json:"allow_regression,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator context changing the policy.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the policy change.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for the policy change.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for policy changes.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselineRetentionRequest describes one retention enforcement or dry-run operation.
type SourceFactReviewReplayBaselineRetentionRequest struct {
	// MaxCandidate is the maximum number of candidate baselines to retain; zero uses the default.
	MaxCandidate int `json:"max_candidate,omitempty"`
	// MaxArchived is the maximum number of archived baselines to retain; zero uses the default.
	MaxArchived int `json:"max_archived,omitempty"`
	// MaxPerTag is the maximum number of non-protected baselines to retain for any one tag; zero disables tag pruning.
	MaxPerTag int `json:"max_per_tag,omitempty"`
	// DryRun reports what would be removed without mutating the workspace.
	DryRun bool `json:"dry_run"`
	// Actor identifies the UI, CLI, importer, or operator context enforcing retention.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the retention run.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for non-dry-run retention enforcement.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run retention enforcement.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselinePolicyUpdateReport describes the result of one retention-status change.
type SourceFactReviewReplayBaselinePolicyUpdateReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Baseline stores the updated baseline summary.
	Baseline SourceFactReviewReplayBaselineSummary `json:"baseline"`
	// PreviousStatus stores the status before the update.
	PreviousStatus string `json:"previous_status"`
	// NewStatus stores the status after the update.
	NewStatus string `json:"new_status"`
	// ProtectedComparison contains the candidate-vs-protected comparison used during protected promotion.
	ProtectedComparison *SourceFactReviewReplayBaselinePairComparison `json:"protected_comparison,omitempty"`
	// Registry contains the post-update registry summary.
	Registry SourceFactReviewReplayBaselineRegistryReport `json:"registry"`
	// Findings contains deterministic interpretation notes for the UI and audit log.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewReplayBaselinePairComparison compares two saved baselines without reading the current workspace.
type SourceFactReviewReplayBaselinePairComparison struct {
	// GeneratedAt is the UTC time when the comparison was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// ProtectedBaseline is the authority baseline used as the left side of the comparison.
	ProtectedBaseline SourceFactReviewReplayBaselineSummary `json:"protected_baseline"`
	// CandidateBaseline is the candidate baseline being promoted or inspected.
	CandidateBaseline SourceFactReviewReplayBaselineSummary `json:"candidate_baseline"`
	// Outcome is stable, improved, changed, or regressed from protected to candidate.
	Outcome string `json:"outcome"`
	// Delta stores candidate-minus-protected replay counter changes.
	Delta SourceFactReviewReplayBaselineDelta `json:"delta"`
	// Findings contains deterministic comparison interpretation notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewReplayBaselineRetentionReport describes retention limits, deletions, and protected-baseline safeguards.
type SourceFactReviewReplayBaselineRetentionReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// DryRun reports whether the operation mutated the workspace.
	DryRun bool `json:"dry_run"`
	// TotalBaselines is the number of baselines before retention enforcement.
	TotalBaselines int `json:"total_baselines"`
	// RetainedBaselines is the number of baselines retained after enforcement or simulated enforcement.
	RetainedBaselines int `json:"retained_baselines"`
	// ByStatus counts retained baselines by normalized retention status.
	ByStatus map[string]int `json:"by_status"`
	// ByTag counts retained baselines by tag.
	ByTag map[string]int `json:"by_tag,omitempty"`
	// DeletedBaselineIDs lists non-protected baselines deleted or selected for deletion in dry-run mode.
	DeletedBaselineIDs []string `json:"deleted_baseline_ids,omitempty"`
	// ProtectedBaselineIDs lists baselines skipped by retention because protected baselines are deletion-protected.
	ProtectedBaselineIDs []string `json:"protected_baseline_ids,omitempty"`
	// CandidateLimit is the effective max retained candidate count.
	CandidateLimit int `json:"candidate_limit"`
	// ArchivedLimit is the effective max retained archived count.
	ArchivedLimit int `json:"archived_limit"`
	// PerTagLimit is the effective max retained non-protected baseline count per tag.
	PerTagLimit int `json:"per_tag_limit,omitempty"`
	// Baselines contains retained baseline summaries after simulated or actual enforcement.
	Baselines []SourceFactReviewReplayBaselineSummary `json:"baselines"`
	// Findings contains deterministic retention interpretation notes.
	Findings []string `json:"findings,omitempty"`
}

// SourceFactReviewReplayBaselinePolicyEncodedExport contains bytes and HTTP metadata for policy and retention exports.
type SourceFactReviewReplayBaselinePolicyEncodedExport struct {
	// Format is the normalized export format.
	Format string `json:"format"`
	// MIMEType is the HTTP response content type for Data.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred download extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded export body.
	Data []byte `json:"-"`
}

// UpdateSourceFactReviewReplayBaselinePolicy changes one baseline status and enforces protected-promotion safeguards.
func (s *Store) UpdateSourceFactReviewReplayBaselinePolicy(request SourceFactReviewReplayBaselinePolicyUpdateRequest) (SourceFactReviewReplayBaselinePolicyUpdateReport, error) {
	if s == nil {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewReplayBaselinePolicyUpdateRequest(request)
	if err := requireSourceFactReviewBaselineConfirmation(request.Confirmed, request.ConfirmationPhrase); err != nil {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, err
	}
	if request.BaselineID == "" {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, errors.New("baseline id is required")
	}
	if request.Status == "" {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, errors.New("baseline status is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, err
	}
	index := sourceFactReviewReplayBaselineIndex(workspace.SourceFactReviewReplayBaselines, request.BaselineID)
	if index < 0 {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, errors.New("baseline not found")
	}
	baseline := normalizeSourceFactReviewReplayBaseline(workspace.SourceFactReviewReplayBaselines[index])
	previousStatus := baseline.Status
	now := time.Now().UTC()
	report := SourceFactReviewReplayBaselinePolicyUpdateReport{GeneratedAt: now, PreviousStatus: previousStatus, NewStatus: request.Status}
	if request.Status == SourceFactReviewReplayBaselineStatusProtected {
		comparison := buildProtectedPromotionComparison(workspace.SourceFactReviewReplayBaselines, baseline.ID, request.ProtectedBaselineID)
		if comparison != nil {
			report.ProtectedComparison = comparison
			if comparison.Outcome == "regressed" && !request.AllowRegression {
				return SourceFactReviewReplayBaselinePolicyUpdateReport{}, errors.New("candidate baseline regresses against protected baseline; set allow_regression=true only after manual review")
			}
		}
	}
	baseline.Status = request.Status
	baseline.UpdatedAt = now
	if request.Actor != "" || request.Note != "" {
		baseline.Timeline = append(baseline.Timeline, SourceFactReviewReplayBaselineTimelineEntry{Timestamp: now, Actor: request.Actor, Note: boundedImpactText("policy status "+previousStatus+" -> "+request.Status+". "+request.Note, 240), Outcome: "policy_update", Stable: baseline.InitialReplay.Stable, Drifted: baseline.InitialReplay.Drifted, MissingSource: baseline.InitialReplay.MissingSource, ChangedEvidence: baseline.InitialReplay.ChangedEvidence, MissingTask: baseline.InitialReplay.MissingTask, InvalidFixture: baseline.InitialReplay.InvalidFixture, BundleDigest: baseline.BundleManifest.BundleDigest})
		baseline.Timeline = normalizeSourceFactReviewReplayBaselineTimeline(baseline.Timeline)
	}
	workspace.SourceFactReviewReplayBaselines[index] = baseline
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return SourceFactReviewReplayBaselinePolicyUpdateReport{}, err
	}
	report.Baseline = sourceFactReviewReplayBaselineSummary(baseline)
	report.Registry = BuildSourceFactReviewReplayBaselineRegistryReport(workspace)
	report.Findings = append(report.Findings, "Baseline status was updated from "+previousStatus+" to "+request.Status+".")
	if request.Status == SourceFactReviewReplayBaselineStatusProtected {
		report.Findings = append(report.Findings, "Protected baselines cannot be deleted by default and are excluded from automatic retention pruning.")
	}
	return report, nil
}

// EnforceSourceFactReviewReplayBaselineRetention applies or previews retention pruning for non-protected replay baselines.
func (s *Store) EnforceSourceFactReviewReplayBaselineRetention(request SourceFactReviewReplayBaselineRetentionRequest) (SourceFactReviewReplayBaselineRetentionReport, error) {
	if s == nil {
		return SourceFactReviewReplayBaselineRetentionReport{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewReplayBaselineRetentionRequest(request)
	if !request.DryRun {
		if err := requireSourceFactReviewBaselineConfirmation(request.Confirmed, request.ConfirmationPhrase); err != nil {
			return SourceFactReviewReplayBaselineRetentionReport{}, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SourceFactReviewReplayBaselineRetentionReport{}, err
	}
	report, retained := BuildSourceFactReviewReplayBaselineRetentionReport(workspace, request)
	if request.DryRun || len(report.DeletedBaselineIDs) == 0 {
		return report, nil
	}
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(retained)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return SourceFactReviewReplayBaselineRetentionReport{}, err
	}
	report.DryRun = false
	report.RetainedBaselines = len(workspace.SourceFactReviewReplayBaselines)
	report.Baselines = sourceFactReviewReplayBaselineSummaries(workspace.SourceFactReviewReplayBaselines)
	return report, nil
}

// BuildSourceFactReviewReplayBaselineRetentionReport evaluates baseline retention without requiring a Store.
func BuildSourceFactReviewReplayBaselineRetentionReport(workspace Workspace, request SourceFactReviewReplayBaselineRetentionRequest) (SourceFactReviewReplayBaselineRetentionReport, []SourceFactReviewReplayBaseline) {
	workspace.ensure()
	request = normalizeSourceFactReviewReplayBaselineRetentionRequest(request)
	baselines := normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
	keep := make([]bool, len(baselines))
	for index := range keep {
		keep[index] = true
	}
	protectedIDs := []string{}
	for index, baseline := range baselines {
		if baseline.Status == SourceFactReviewReplayBaselineStatusProtected {
			protectedIDs = appendUnique(protectedIDs, baseline.ID)
			continue
		}
		if baseline.Status == SourceFactReviewReplayBaselineStatusCandidate && request.MaxCandidate > 0 && countPreviousBaselinesByStatus(baselines, keep, index, SourceFactReviewReplayBaselineStatusCandidate) >= request.MaxCandidate {
			keep[index] = false
		}
		if baseline.Status == SourceFactReviewReplayBaselineStatusArchived && request.MaxArchived > 0 && countPreviousBaselinesByStatus(baselines, keep, index, SourceFactReviewReplayBaselineStatusArchived) >= request.MaxArchived {
			keep[index] = false
		}
	}
	if request.MaxPerTag > 0 {
		seenByTag := map[string]int{}
		for index, baseline := range baselines {
			if !keep[index] || baseline.Status == SourceFactReviewReplayBaselineStatusProtected {
				continue
			}
			deleteForTag := false
			for _, tag := range baseline.Tags {
				seenByTag[tag]++
				if seenByTag[tag] > request.MaxPerTag {
					deleteForTag = true
				}
			}
			if deleteForTag {
				keep[index] = false
			}
		}
	}
	retained := make([]SourceFactReviewReplayBaseline, 0, len(baselines))
	deleted := []string{}
	for index, baseline := range baselines {
		if keep[index] {
			retained = append(retained, baseline)
			continue
		}
		deleted = append(deleted, baseline.ID)
	}
	retained = normalizeSourceFactReviewReplayBaselines(retained)
	report := SourceFactReviewReplayBaselineRetentionReport{GeneratedAt: time.Now().UTC(), DryRun: request.DryRun, TotalBaselines: len(baselines), RetainedBaselines: len(retained), ByStatus: sourceFactReviewReplayBaselineStatusCounts(retained), ByTag: sourceFactReviewReplayBaselineTagCounts(retained), DeletedBaselineIDs: deleted, ProtectedBaselineIDs: protectedIDs, CandidateLimit: request.MaxCandidate, ArchivedLimit: request.MaxArchived, PerTagLimit: request.MaxPerTag, Baselines: sourceFactReviewReplayBaselineSummaries(retained)}
	if len(deleted) == 0 {
		report.Findings = append(report.Findings, "Retention policy did not select any non-protected baselines for deletion.")
	} else if request.DryRun {
		report.Findings = append(report.Findings, fmt.Sprintf("Retention dry-run selected %d non-protected baselines for deletion.", len(deleted)))
	} else {
		report.Findings = append(report.Findings, fmt.Sprintf("Retention policy deleted %d non-protected baselines.", len(deleted)))
	}
	if len(protectedIDs) > 0 {
		report.Findings = append(report.Findings, "Protected baselines were retained regardless of candidate, archived, or tag limits.")
	}
	return report, retained
}

// EncodeSourceFactReviewReplayBaselineRetentionReport renders a retention report as JSON, JSONL, or CSV bytes.
func EncodeSourceFactReviewReplayBaselineRetentionReport(report SourceFactReviewReplayBaselineRetentionReport, format string) (SourceFactReviewReplayBaselinePolicyEncodedExport, error) {
	format = normalizeSourceFactReviewReplayBaselinePolicyExportFormat(format)
	switch format {
	case SourceFactReviewReplayBaselinePolicyExportFormatJSON:
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return SourceFactReviewReplayBaselinePolicyEncodedExport{}, err
		}
		return SourceFactReviewReplayBaselinePolicyEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SourceFactReviewReplayBaselinePolicyExportFormatJSONL:
		var builder strings.Builder
		for _, baseline := range report.Baselines {
			data, err := json.Marshal(map[string]any{"record_type": "retained_baseline", "baseline": baseline})
			if err != nil {
				return SourceFactReviewReplayBaselinePolicyEncodedExport{}, err
			}
			builder.Write(data)
			builder.WriteByte('\n')
		}
		for _, id := range report.DeletedBaselineIDs {
			data, err := json.Marshal(map[string]any{"record_type": "deleted_baseline", "baseline_id": id})
			if err != nil {
				return SourceFactReviewReplayBaselinePolicyEncodedExport{}, err
			}
			builder.Write(data)
			builder.WriteByte('\n')
		}
		return SourceFactReviewReplayBaselinePolicyEncodedExport{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: []byte(builder.String())}, nil
	case SourceFactReviewReplayBaselinePolicyExportFormatCSV:
		data, err := encodeSourceFactReviewReplayBaselineRetentionCSV(report)
		if err != nil {
			return SourceFactReviewReplayBaselinePolicyEncodedExport{}, err
		}
		return SourceFactReviewReplayBaselinePolicyEncodedExport{Format: format, MIMEType: "text/csv; charset=utf-8", FileExtension: "csv", Data: data}, nil
	default:
		return SourceFactReviewReplayBaselinePolicyEncodedExport{}, fmt.Errorf("unsupported replay baseline policy export format %q", format)
	}
}

func compareSourceFactReviewReplayBaselines(left SourceFactReviewReplayBaseline, right SourceFactReviewReplayBaseline) SourceFactReviewReplayBaselinePairComparison {
	left = normalizeSourceFactReviewReplayBaseline(left)
	right = normalizeSourceFactReviewReplayBaseline(right)
	delta := sourceFactReviewReplayBaselineDelta(left.InitialReplay, right.InitialReplay)
	report := SourceFactReviewReplayBaselinePairComparison{GeneratedAt: time.Now().UTC(), ProtectedBaseline: sourceFactReviewReplayBaselineSummary(left), CandidateBaseline: sourceFactReviewReplayBaselineSummary(right), Delta: delta, Outcome: classifySourceFactReviewReplayBaselineOutcome(delta)}
	switch report.Outcome {
	case "regressed":
		report.Findings = append(report.Findings, "Candidate baseline has worse replay counters than the protected baseline.")
	case "improved":
		report.Findings = append(report.Findings, "Candidate baseline improves replay counters relative to the protected baseline.")
	case "changed":
		report.Findings = append(report.Findings, "Candidate baseline changed replay counters without a blocking regression.")
	default:
		report.Findings = append(report.Findings, "Candidate baseline matches the protected baseline counters.")
	}
	return report
}

func buildProtectedPromotionComparison(baselines []SourceFactReviewReplayBaseline, candidateID string, protectedID string) *SourceFactReviewReplayBaselinePairComparison {
	candidateIndex := sourceFactReviewReplayBaselineIndex(baselines, candidateID)
	if candidateIndex < 0 {
		return nil
	}
	protectedIndex := -1
	if protectedID != "" {
		protectedIndex = sourceFactReviewReplayBaselineIndex(baselines, protectedID)
	}
	if protectedIndex < 0 {
		for index, baseline := range normalizeSourceFactReviewReplayBaselines(baselines) {
			if baseline.ID != candidateID && baseline.Status == SourceFactReviewReplayBaselineStatusProtected {
				protectedIndex = sourceFactReviewReplayBaselineIndex(baselines, baseline.ID)
				break
			}
			_ = index
		}
	}
	if protectedIndex < 0 || protectedIndex == candidateIndex {
		return nil
	}
	comparison := compareSourceFactReviewReplayBaselines(baselines[protectedIndex], baselines[candidateIndex])
	return &comparison
}

func sourceFactReviewReplayBaselineIndex(baselines []SourceFactReviewReplayBaseline, id string) int {
	id = strings.TrimSpace(id)
	for index, baseline := range baselines {
		if strings.TrimSpace(baseline.ID) == id {
			return index
		}
	}
	return -1
}

func sourceFactReviewReplayBaselineSummaries(baselines []SourceFactReviewReplayBaseline) []SourceFactReviewReplayBaselineSummary {
	baselines = normalizeSourceFactReviewReplayBaselines(baselines)
	result := make([]SourceFactReviewReplayBaselineSummary, 0, len(baselines))
	for _, baseline := range baselines {
		result = append(result, sourceFactReviewReplayBaselineSummary(baseline))
	}
	return result
}

func sourceFactReviewReplayBaselineStatusCounts(baselines []SourceFactReviewReplayBaseline) map[string]int {
	counts := map[string]int{SourceFactReviewReplayBaselineStatusCandidate: 0, SourceFactReviewReplayBaselineStatusProtected: 0, SourceFactReviewReplayBaselineStatusArchived: 0}
	for _, baseline := range baselines {
		counts[normalizeSourceFactReviewReplayBaselineStatus(baseline.Status)]++
	}
	return counts
}

func sourceFactReviewReplayBaselineTagCounts(baselines []SourceFactReviewReplayBaseline) map[string]int {
	counts := map[string]int{}
	for _, baseline := range baselines {
		for _, tag := range baseline.Tags {
			counts[tag]++
		}
	}
	return counts
}

func countPreviousBaselinesByStatus(baselines []SourceFactReviewReplayBaseline, keep []bool, before int, status string) int {
	count := 0
	for index := 0; index < before && index < len(baselines); index++ {
		if keep[index] && baselines[index].Status == status {
			count++
		}
	}
	return count
}

func normalizeSourceFactReviewReplayBaselinePolicyUpdateRequest(request SourceFactReviewReplayBaselinePolicyUpdateRequest) SourceFactReviewReplayBaselinePolicyUpdateRequest {
	request.BaselineID = strings.TrimSpace(request.BaselineID)
	request.Status = normalizeSourceFactReviewReplayBaselineStatus(request.Status)
	request.ProtectedBaselineID = strings.TrimSpace(request.ProtectedBaselineID)
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	return request
}

func normalizeSourceFactReviewReplayBaselineRetentionRequest(request SourceFactReviewReplayBaselineRetentionRequest) SourceFactReviewReplayBaselineRetentionRequest {
	if request.MaxCandidate <= 0 || request.MaxCandidate > 200 {
		request.MaxCandidate = 12
	}
	if request.MaxArchived <= 0 || request.MaxArchived > 500 {
		request.MaxArchived = 40
	}
	if request.MaxPerTag < 0 || request.MaxPerTag > 200 {
		request.MaxPerTag = 0
	}
	request.Actor = boundedImpactText(request.Actor, 80)
	request.Note = boundedImpactText(request.Note, 240)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	return request
}

func normalizeSourceFactReviewReplayBaselineStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case SourceFactReviewReplayBaselineStatusProtected:
		return SourceFactReviewReplayBaselineStatusProtected
	case SourceFactReviewReplayBaselineStatusArchived:
		return SourceFactReviewReplayBaselineStatusArchived
	default:
		return SourceFactReviewReplayBaselineStatusCandidate
	}
}

func normalizeSourceFactReviewReplayBaselinePolicyExportFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case SourceFactReviewReplayBaselinePolicyExportFormatJSONL:
		return SourceFactReviewReplayBaselinePolicyExportFormatJSONL
	case SourceFactReviewReplayBaselinePolicyExportFormatCSV:
		return SourceFactReviewReplayBaselinePolicyExportFormatCSV
	default:
		return SourceFactReviewReplayBaselinePolicyExportFormatJSON
	}
}

func encodeSourceFactReviewReplayBaselineRetentionCSV(report SourceFactReviewReplayBaselineRetentionReport) ([]byte, error) {
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	if err := writer.Write([]string{"baseline_id", "name", "status", "fixture_count", "timeline_count", "bundle_digest", "deleted_by_retention"}); err != nil {
		return nil, err
	}
	deleted := map[string]struct{}{}
	for _, id := range report.DeletedBaselineIDs {
		deleted[id] = struct{}{}
	}
	for _, baseline := range report.Baselines {
		_, isDeleted := deleted[baseline.ID]
		if err := writer.Write([]string{baseline.ID, baseline.Name, baseline.Status, fmt.Sprintf("%d", baseline.FixtureCount), fmt.Sprintf("%d", baseline.TimelineCount), baseline.BundleDigest, fmt.Sprintf("%t", isDeleted)}); err != nil {
			return nil, err
		}
	}
	for _, id := range report.DeletedBaselineIDs {
		if err := writer.Write([]string{id, "", "", "0", "0", "", "true"}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return []byte(builder.String()), nil
}
