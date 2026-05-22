package knowledgegraph

import (
	"bytes"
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
	// SourceFactProtectedBaselineOverrideReviewOutcomeValid marks an accepted-drift override document that is narrow, current, and reviewable.
	SourceFactProtectedBaselineOverrideReviewOutcomeValid = "valid"
	// SourceFactProtectedBaselineOverrideReviewOutcomeInvalid marks an accepted-drift override document that must not be used by CI.
	SourceFactProtectedBaselineOverrideReviewOutcomeInvalid = "invalid"

	// SourceFactProtectedBaselineOverrideReviewFormatJSON renders the full override-review report as JSON.
	SourceFactProtectedBaselineOverrideReviewFormatJSON = "json"
	// SourceFactProtectedBaselineOverrideReviewFormatJSONL renders summary and entry rows as newline-delimited JSON.
	SourceFactProtectedBaselineOverrideReviewFormatJSONL = "jsonl"
	// SourceFactProtectedBaselineOverrideReviewFormatCSV renders a compact table of override-review entries.
	SourceFactProtectedBaselineOverrideReviewFormatCSV = "csv"
	// SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride renders only the sanitized override artifact when the review is valid.
	SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride = "reviewed-override"
)

// SourceFactReviewProtectedBaselineOverrideReviewRequest configures validation of an accepted-drift override document against current CI blockers.
type SourceFactReviewProtectedBaselineOverrideReviewRequest struct {
	// BaselineID optionally selects one protected baseline; empty selects the newest protected baseline.
	BaselineID string `json:"baseline_id,omitempty"`
	// Status optionally restricts replayed tasks to one review status.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts replayed tasks to one dashboard severity.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts replay to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts replay to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restrict replay to explicit impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds replay rows and override-review diagnostics.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, CI job, or deployment surface requesting the review.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation for why the override was reviewed.
	Note string `json:"note,omitempty"`
	// FailOnChangedEvidence upgrades changed_evidence replay outcomes to blocking rows during blocker discovery.
	FailOnChangedEvidence bool `json:"fail_on_changed_evidence,omitempty"`
	// Override carries a parsed override document when the caller does not use EncodedOverride.
	Override SourceFactReviewProtectedBaselineCIGateOverride `json:"override,omitempty"`
	// EncodedOverride optionally carries the raw JSON override document pasted in WebUI or read from a CLI file.
	EncodedOverride string `json:"encoded_override,omitempty"`
	// WebUIBaseURL optionally prefixes generated Knowledge Graph drilldown links in summary output.
	WebUIBaseURL string `json:"webui_base_url,omitempty"`
}

// SourceFactReviewProtectedBaselineOverrideReviewReport is the machine-readable review result for one accepted-drift override document.
type SourceFactReviewProtectedBaselineOverrideReviewReport struct {
	// GeneratedAt is the UTC time when the review was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Outcome is valid or invalid.
	Outcome string `json:"outcome"`
	// Valid reports whether the override can be used by CI without stale, broad, or unreviewed entries.
	Valid bool `json:"valid"`
	// Request stores the normalized request with raw override text removed.
	Request SourceFactReviewProtectedBaselineOverrideReviewRequest `json:"request"`
	// GateReport stores the current protected-baseline gate run without applying the candidate override.
	GateReport SourceFactReviewProtectedBaselineCIGateReport `json:"gate_report"`
	// Override stores the normalized candidate override after schema-level cleanup.
	Override SourceFactReviewProtectedBaselineCIGateOverride `json:"override"`
	// ReviewedOverride stores the sanitized override artifact that should be committed or passed to CI when Valid is true.
	ReviewedOverride SourceFactReviewProtectedBaselineCIGateOverride `json:"reviewed_override,omitempty"`
	// Entries stores one validation row for every candidate accepted-drift entry.
	Entries []SourceFactReviewProtectedBaselineOverrideReviewEntry `json:"entries,omitempty"`
	// Findings contains deterministic human-readable validation notes.
	Findings []string `json:"findings,omitempty"`
	// Checklist gives repeatable operator steps for turning a template into a reviewed override.
	Checklist []string `json:"checklist"`
	// ReportHash is a SHA-256 digest over the normalized review decision and accepted entries.
	ReportHash string `json:"report_hash"`
}

// SourceFactReviewProtectedBaselineOverrideReviewEntry describes validation of one accepted-drift override entry.
type SourceFactReviewProtectedBaselineOverrideReviewEntry struct {
	// Index is the zero-based position of this entry in the supplied override document.
	Index int `json:"index"`
	// Entry stores the normalized candidate accepted-drift entry.
	Entry SourceFactReviewProtectedBaselineCIGateOverrideEntry `json:"entry"`
	// MatchedBlocker stores the exact current blocker accepted by Entry, when the entry is current and narrow enough.
	MatchedBlocker *SourceFactReviewProtectedBaselineCIGateBlocker `json:"matched_blocker,omitempty"`
	// Valid reports whether this entry is safe to retain in a reviewed override file.
	Valid bool `json:"valid"`
	// Reasons contains deterministic entry-level validation findings.
	Reasons []string `json:"reasons,omitempty"`
}

// SourceFactReviewProtectedBaselineOverrideReviewEncodedExport contains encoded override-review output and HTTP metadata.
type SourceFactReviewProtectedBaselineOverrideReviewEncodedExport struct {
	// Format is the normalized export format.
	Format string `json:"format"`
	// MIMEType is the HTTP response content type for Data.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred download extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded override-review body.
	Data []byte `json:"-"`
}

// SourceFactReviewProtectedBaselineOverrideReview validates accepted-drift override JSON against current CI blockers.
func (s *Store) SourceFactReviewProtectedBaselineOverrideReview(source people.Workspace, request SourceFactReviewProtectedBaselineOverrideReviewRequest) (SourceFactReviewProtectedBaselineOverrideReviewReport, error) {
	if s == nil {
		return SourceFactReviewProtectedBaselineOverrideReviewReport{}, errors.New("knowledge graph store is disabled")
	}
	request = normalizeSourceFactReviewProtectedBaselineOverrideReviewRequest(request)
	rawGateRequest := SourceFactReviewProtectedBaselineCIGateRequest{BaselineID: request.BaselineID, Status: request.Status, Severity: request.Severity, RecordID: request.RecordID, FactPath: request.FactPath, TaskIDs: request.TaskIDs, Limit: request.Limit, Actor: request.Actor, Note: request.Note, FailOnChangedEvidence: request.FailOnChangedEvidence, WebUIBaseURL: request.WebUIBaseURL}
	gateReport, err := s.SourceFactReviewProtectedBaselineCIGate(source, rawGateRequest)
	if err != nil {
		return SourceFactReviewProtectedBaselineOverrideReviewReport{}, err
	}
	return BuildSourceFactReviewProtectedBaselineOverrideReviewReport(gateReport, request), nil
}

// BuildSourceFactReviewProtectedBaselineOverrideReviewReport validates candidate override entries against one raw CI gate report.
func BuildSourceFactReviewProtectedBaselineOverrideReviewReport(gateReport SourceFactReviewProtectedBaselineCIGateReport, request SourceFactReviewProtectedBaselineOverrideReviewRequest) SourceFactReviewProtectedBaselineOverrideReviewReport {
	request = normalizeSourceFactReviewProtectedBaselineOverrideReviewRequest(request)
	override := request.Override
	report := SourceFactReviewProtectedBaselineOverrideReviewReport{GeneratedAt: time.Now().UTC(), Outcome: SourceFactProtectedBaselineOverrideReviewOutcomeValid, Valid: true, Request: sanitizeSourceFactReviewProtectedBaselineOverrideReviewRequest(request), GateReport: gateReport, Override: override, Checklist: []string{"Replace every TODO reason with a concrete manual-review explanation.", "Keep task_id, outcome, and row_hash in each accepted drift entry.", "Run the override review again before committing the reviewed override artifact.", "Pass only the reviewed override artifact to kg-baseline-gate."}}
	if gateReport.Baseline.ID == "" {
		report.Valid = false
		report.Findings = append(report.Findings, "No protected baseline was selected; override entries cannot be reviewed without a baseline authority.")
	}
	if override.BaselineID == "" {
		report.Valid = false
		report.Findings = append(report.Findings, "Override baseline_id is required so the artifact cannot be reused against another protected baseline.")
	} else if gateReport.Baseline.ID != "" && override.BaselineID != gateReport.Baseline.ID {
		report.Valid = false
		report.Findings = append(report.Findings, "Override baseline_id does not match the selected protected baseline.")
	}
	if !sourceFactReviewProtectedBaselineCIGateReasonLooksReviewed(override.Reason) {
		report.Valid = false
		report.Findings = append(report.Findings, "Override file reason is missing, too generic, or still contains TODO/template text.")
	}
	if !override.ExpiresAt.IsZero() && time.Now().UTC().After(override.ExpiresAt) {
		report.Valid = false
		report.Findings = append(report.Findings, "Override file has expired.")
	}
	blockers := map[string][]SourceFactReviewProtectedBaselineCIGateBlocker{}
	for _, blocker := range gateReport.Blockers {
		blockers[blocker.TaskID] = append(blockers[blocker.TaskID], blocker)
	}
	seen := map[string]struct{}{}
	for index, entry := range override.AcceptedDrifts {
		row := SourceFactReviewProtectedBaselineOverrideReviewEntry{Index: index, Entry: entry, Valid: true}
		if entry.TaskID == "" || strings.Contains(entry.TaskID, "*") {
			row.Valid = false
			row.Reasons = append(row.Reasons, "task_id is required and must not be a wildcard")
		}
		if entry.Outcome == "" || strings.Contains(entry.Outcome, "*") {
			row.Valid = false
			row.Reasons = append(row.Reasons, "outcome is required and must not be a wildcard")
		}
		if entry.RowHash == "" || strings.Contains(entry.RowHash, "*") {
			row.Valid = false
			row.Reasons = append(row.Reasons, "row_hash is required and must not be a wildcard")
		}
		if !sourceFactReviewProtectedBaselineCIGateReasonLooksReviewed(entry.Reason) {
			row.Valid = false
			row.Reasons = append(row.Reasons, "entry reason is missing, too generic, or still contains TODO/template text")
		}
		if !entry.ExpiresAt.IsZero() && time.Now().UTC().After(entry.ExpiresAt) {
			row.Valid = false
			row.Reasons = append(row.Reasons, "entry has expired")
		}
		key := entry.TaskID + "\x00" + entry.Outcome + "\x00" + entry.RowHash + "\x00" + entry.Field
		if _, ok := seen[key]; ok {
			row.Valid = false
			row.Reasons = append(row.Reasons, "duplicate override entry")
		}
		seen[key] = struct{}{}
		matched := sourceFactReviewProtectedBaselineOverrideReviewMatch(entry, blockers[entry.TaskID])
		if matched == nil {
			row.Valid = false
			row.Reasons = append(row.Reasons, "entry does not match a current blocking replay item by task_id, outcome, row_hash, and optional field")
		} else {
			copyBlocker := *matched
			row.MatchedBlocker = &copyBlocker
		}
		if !row.Valid {
			report.Valid = false
		}
		report.Entries = append(report.Entries, row)
	}
	if len(override.AcceptedDrifts) == 0 && len(gateReport.Blockers) > 0 {
		report.Valid = false
		report.Findings = append(report.Findings, "Override contains no accepted_drift entries while the current gate still has blockers.")
	}
	matchedCount := 0
	reviewed := SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: override.BaselineID, Reason: override.Reason, ExpiresAt: override.ExpiresAt}
	for _, row := range report.Entries {
		if row.Valid {
			matchedCount++
			reviewed.AcceptedDrifts = append(reviewed.AcceptedDrifts, row.Entry)
		}
	}
	reviewed = normalizeSourceFactReviewProtectedBaselineCIGateOverride(reviewed)
	if report.Valid {
		report.ReviewedOverride = reviewed
		report.Findings = append(report.Findings, fmt.Sprintf("Override review passed with %d current, narrow, manually explained accepted-drift entries.", matchedCount))
	} else {
		report.Outcome = SourceFactProtectedBaselineOverrideReviewOutcomeInvalid
		report.Findings = append(report.Findings, "Override review failed; do not pass this file to kg-baseline-gate.")
	}
	sortSourceFactReviewProtectedBaselineOverrideReviewEntries(report.Entries)
	report.ReportHash = sourceFactReviewProtectedBaselineOverrideReviewReportHash(report)
	return report
}

// EncodeSourceFactReviewProtectedBaselineOverrideReviewReport renders an override-review report as JSON, JSONL, CSV, or reviewed override JSON.
func EncodeSourceFactReviewProtectedBaselineOverrideReviewReport(report SourceFactReviewProtectedBaselineOverrideReviewReport, format string) (SourceFactReviewProtectedBaselineOverrideReviewEncodedExport, error) {
	format = normalizeSourceFactReviewProtectedBaselineOverrideReviewFormat(format)
	switch format {
	case SourceFactProtectedBaselineOverrideReviewFormatJSON:
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SourceFactProtectedBaselineOverrideReviewFormatJSONL:
		data, err := encodeSourceFactReviewProtectedBaselineOverrideReviewJSONL(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: data}, nil
	case SourceFactProtectedBaselineOverrideReviewFormatCSV:
		data, err := encodeSourceFactReviewProtectedBaselineOverrideReviewCSV(report)
		if err != nil {
			return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{Format: format, MIMEType: "text/csv; charset=utf-8", FileExtension: "csv", Data: data}, nil
	case SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride:
		if !report.Valid {
			return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, errors.New("reviewed override export is only available after a valid override review")
		}
		payload := map[string]any{"version": report.ReviewedOverride.Version, "baseline_id": report.ReviewedOverride.BaselineID, "reason": report.ReviewedOverride.Reason, "accepted_drifts": report.ReviewedOverride.AcceptedDrifts, "reviewed_at": report.GeneratedAt, "review_report_hash": report.ReportHash, "gate_report_hash": report.GateReport.ReportHash}
		if !report.ReviewedOverride.ExpiresAt.IsZero() {
			payload["expires_at"] = report.ReviewedOverride.ExpiresAt
		}
		data, err := json.MarshalIndent(payload, "", "  ")
		if err != nil {
			return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, err
		}
		return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "reviewed-override.json", Data: append(data, '\n')}, nil
	default:
		return SourceFactReviewProtectedBaselineOverrideReviewEncodedExport{}, fmt.Errorf("unsupported protected baseline override-review export format %q", format)
	}
}

func normalizeSourceFactReviewProtectedBaselineOverrideReviewRequest(request SourceFactReviewProtectedBaselineOverrideReviewRequest) SourceFactReviewProtectedBaselineOverrideReviewRequest {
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
		var override SourceFactReviewProtectedBaselineCIGateOverride
		if err := json.Unmarshal([]byte(request.EncodedOverride), &override); err == nil {
			request.Override = override
		}
	}
	request.EncodedOverride = ""
	request.Override = normalizeSourceFactReviewProtectedBaselineCIGateOverrideForReview(request.Override)
	request.WebUIBaseURL = normalizeSourceFactReviewProtectedBaselineCIGateWebUIBaseURL(request.WebUIBaseURL)
	return request
}

func normalizeSourceFactReviewProtectedBaselineCIGateOverrideForReview(override SourceFactReviewProtectedBaselineCIGateOverride) SourceFactReviewProtectedBaselineCIGateOverride {
	override.BaselineID = strings.TrimSpace(override.BaselineID)
	override.Reason = boundedImpactText(override.Reason, 240)
	if override.Version == 0 {
		override.Version = 1
	}
	entries := make([]SourceFactReviewProtectedBaselineCIGateOverrideEntry, 0, len(override.AcceptedDrifts))
	for _, entry := range override.AcceptedDrifts {
		entry.TaskID = strings.TrimSpace(entry.TaskID)
		entry.Outcome = strings.TrimSpace(entry.Outcome)
		entry.Field = strings.TrimSpace(entry.Field)
		entry.RowHash = strings.TrimSpace(entry.RowHash)
		entry.Reason = boundedImpactText(entry.Reason, 240)
		entries = append(entries, entry)
	}
	override.AcceptedDrifts = entries
	return override
}

func sanitizeSourceFactReviewProtectedBaselineOverrideReviewRequest(request SourceFactReviewProtectedBaselineOverrideReviewRequest) SourceFactReviewProtectedBaselineOverrideReviewRequest {
	request.EncodedOverride = ""
	return request
}

func sourceFactReviewProtectedBaselineOverrideReviewMatch(entry SourceFactReviewProtectedBaselineCIGateOverrideEntry, blockers []SourceFactReviewProtectedBaselineCIGateBlocker) *SourceFactReviewProtectedBaselineCIGateBlocker {
	for i := range blockers {
		blocker := &blockers[i]
		if entry.TaskID != blocker.TaskID || entry.Outcome != blocker.Outcome || entry.RowHash != blocker.RowHash {
			continue
		}
		if entry.Field != "" {
			matchedField := false
			for _, diff := range blocker.Differences {
				if diff.Field == entry.Field {
					matchedField = true
					break
				}
			}
			if !matchedField {
				continue
			}
		}
		return blocker
	}
	return nil
}

func sourceFactReviewProtectedBaselineCIGateReasonLooksReviewed(reason string) bool {
	reason = strings.TrimSpace(strings.ToLower(reason))
	if len(reason) < 12 {
		return false
	}
	bad := []string{"todo", "tbd", "fixme", "template", "explain the accepted drift", "explain why", "accepted by review", "accepted drift"}
	for _, fragment := range bad {
		if strings.Contains(reason, fragment) {
			return false
		}
	}
	return true
}

func normalizeSourceFactReviewProtectedBaselineOverrideReviewFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case SourceFactProtectedBaselineOverrideReviewFormatJSONL:
		return SourceFactProtectedBaselineOverrideReviewFormatJSONL
	case SourceFactProtectedBaselineOverrideReviewFormatCSV:
		return SourceFactProtectedBaselineOverrideReviewFormatCSV
	case SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride:
		return SourceFactProtectedBaselineOverrideReviewFormatReviewedOverride
	default:
		return SourceFactProtectedBaselineOverrideReviewFormatJSON
	}
}

func encodeSourceFactReviewProtectedBaselineOverrideReviewJSONL(report SourceFactReviewProtectedBaselineOverrideReviewReport) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	if err := encoder.Encode(map[string]any{"kind": "summary", "outcome": report.Outcome, "valid": report.Valid, "baseline_id": report.GateReport.Baseline.ID, "report_hash": report.ReportHash, "entry_count": len(report.Entries)}); err != nil {
		return nil, err
	}
	for _, entry := range report.Entries {
		if err := encoder.Encode(map[string]any{"kind": "entry", "index": entry.Index, "valid": entry.Valid, "task_id": entry.Entry.TaskID, "outcome": entry.Entry.Outcome, "row_hash": entry.Entry.RowHash, "reasons": entry.Reasons}); err != nil {
			return nil, err
		}
	}
	return buffer.Bytes(), nil
}

func encodeSourceFactReviewProtectedBaselineOverrideReviewCSV(report SourceFactReviewProtectedBaselineOverrideReviewReport) ([]byte, error) {
	var buffer bytes.Buffer
	writer := csv.NewWriter(&buffer)
	if err := writer.Write([]string{"index", "valid", "task_id", "outcome", "row_hash", "field", "matched", "reasons"}); err != nil {
		return nil, err
	}
	for _, entry := range report.Entries {
		matched := "false"
		if entry.MatchedBlocker != nil {
			matched = "true"
		}
		if err := writer.Write([]string{fmt.Sprintf("%d", entry.Index), fmt.Sprintf("%t", entry.Valid), entry.Entry.TaskID, entry.Entry.Outcome, entry.Entry.RowHash, entry.Entry.Field, matched, strings.Join(entry.Reasons, "; ")}); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buffer.Bytes(), writer.Error()
}

func sortSourceFactReviewProtectedBaselineOverrideReviewEntries(entries []SourceFactReviewProtectedBaselineOverrideReviewEntry) {
	sort.SliceStable(entries, func(left int, right int) bool {
		if entries[left].Entry.TaskID != entries[right].Entry.TaskID {
			return entries[left].Entry.TaskID < entries[right].Entry.TaskID
		}
		if entries[left].Entry.Outcome != entries[right].Entry.Outcome {
			return entries[left].Entry.Outcome < entries[right].Entry.Outcome
		}
		return entries[left].Index < entries[right].Index
	})
}

func sourceFactReviewProtectedBaselineOverrideReviewReportHash(report SourceFactReviewProtectedBaselineOverrideReviewReport) string {
	payload := struct {
		Outcome string                                                 `json:"outcome"`
		Valid   bool                                                   `json:"valid"`
		Base    string                                                 `json:"baseline_id"`
		Entries []SourceFactReviewProtectedBaselineOverrideReviewEntry `json:"entries"`
	}{Outcome: report.Outcome, Valid: report.Valid, Base: report.GateReport.Baseline.ID, Entries: report.Entries}
	return digestJSON(payload)
}
