package knowledgegraph

import (
	"encoding/json"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// sourceFactReviewProtectedBaselineCIGateSummaryBlockerGroup aggregates CI blockers for PR step summaries.
type sourceFactReviewProtectedBaselineCIGateSummaryBlockerGroup struct {
	// Outcome is the replay outcome shared by the grouped blockers.
	Outcome string `json:"outcome"`
	// Severity is the dashboard severity shared by the grouped blockers.
	Severity string `json:"severity"`
	// Count is the number of blockers in this outcome/severity bucket.
	Count int `json:"count"`
}

// encodeSourceFactReviewProtectedBaselineCIGateGitHubStepSummary renders a compact Markdown report for GitHub step summaries.
func encodeSourceFactReviewProtectedBaselineCIGateGitHubStepSummary(report SourceFactReviewProtectedBaselineCIGateReport) []byte {
	var builder strings.Builder
	builder.WriteString("# KG protected baseline gate\n\n")
	builder.WriteString("| Field | Value |\n|---|---|\n")
	builder.WriteString("| Outcome | `" + markdownInline(report.Outcome) + "` |\n")
	builder.WriteString("| Passed | `" + markdownInline(boolText(report.Passed)) + "` |\n")
	builder.WriteString("| Baseline | `" + markdownInline(report.Baseline.ID) + "` " + markdownText(report.Baseline.Name) + " |\n")
	builder.WriteString("| Report hash | `" + markdownInline(report.ReportHash) + "` |\n")
	builder.WriteString("| Blockers | `" + markdownInline(intText(len(report.Blockers))) + "` |\n")
	builder.WriteString("| Accepted overrides | `" + markdownInline(intText(len(report.AllowedOverrides))) + "` |\n")
	builder.WriteString("\n")

	if len(report.Findings) > 0 {
		builder.WriteString("## Findings\n\n")
		for _, finding := range report.Findings {
			builder.WriteString("- " + markdownText(finding) + "\n")
		}
		builder.WriteString("\n")
	}

	groups := sourceFactReviewProtectedBaselineCIGateBlockerGroups(report.Blockers)
	if len(groups) > 0 {
		builder.WriteString("## Blocker groups\n\n")
		builder.WriteString("| Outcome | Severity | Count |\n|---|---|---:|\n")
		for _, group := range groups {
			builder.WriteString("| `" + markdownInline(group.Outcome) + "` | `" + markdownInline(group.Severity) + "` | " + intText(group.Count) + " |\n")
		}
		builder.WriteString("\n")
	}

	if len(report.Blockers) > 0 {
		builder.WriteString("## Blockers\n\n")
		for _, blocker := range report.Blockers {
			link := sourceFactReviewProtectedBaselineCIGateDeepLink(report.Request.WebUIBaseURL, blocker)
			builder.WriteString("<details>\n<summary><code>" + markdownInline(blocker.Outcome) + "</code> <code>" + markdownInline(blocker.Severity) + "</code> " + markdownText(blocker.FactPath) + "</summary>\n\n")
			builder.WriteString("- Task: `" + markdownInline(blocker.TaskID) + "`\n")
			builder.WriteString("- Record: `" + markdownInline(blocker.RecordID) + "`\n")
			builder.WriteString("- Fact path: `" + markdownInline(blocker.FactPath) + "`\n")
			builder.WriteString("- Row hash: `" + markdownInline(blocker.RowHash) + "`\n")
			builder.WriteString("- Message: " + markdownText(blocker.Message) + "\n")
			if link != "" {
				builder.WriteString("- WebUI drilldown: [open evidence drilldown](" + markdownURL(link) + ")\n")
			}
			if len(blocker.Differences) > 0 {
				builder.WriteString("\nDifferences:\n\n")
				for _, diff := range blocker.Differences {
					builder.WriteString("- `" + markdownInline(diff.Field) + "`: baseline `" + markdownInline(diff.Expected) + "`, current `" + markdownInline(diff.Current) + "`\n")
				}
			}
			builder.WriteString("\nAccepted-drift override entry:\n\n```json\n")
			builder.WriteString(sourceFactReviewProtectedBaselineCIGateOverrideEntryJSON(blocker))
			builder.WriteString("\n```\n\n</details>\n\n")
		}
		builder.WriteString("## Copy-paste accepted-drift override file\n\n")
		builder.WriteString("```json\n")
		if data, err := encodeSourceFactReviewProtectedBaselineCIGateOverrideTemplate(report); err == nil {
			builder.Write(data)
		} else {
			builder.WriteString("{}\n")
		}
		builder.WriteString("```\n")
	}
	return []byte(builder.String())
}

// encodeSourceFactReviewProtectedBaselineCIGateOverrideTemplate renders a ready-to-edit accepted-drift override JSON document.
func encodeSourceFactReviewProtectedBaselineCIGateOverrideTemplate(report SourceFactReviewProtectedBaselineCIGateReport) ([]byte, error) {
	override := SourceFactReviewProtectedBaselineCIGateOverride{Version: 1, BaselineID: report.Baseline.ID, Reason: "TODO: explain why these Knowledge Graph replay drifts were accepted after manual review."}
	for _, blocker := range report.Blockers {
		override.AcceptedDrifts = append(override.AcceptedDrifts, SourceFactReviewProtectedBaselineCIGateOverrideEntry{TaskID: blocker.TaskID, Outcome: blocker.Outcome, RowHash: blocker.RowHash, Reason: "TODO: explain the accepted drift for this task."})
	}
	override = normalizeSourceFactReviewProtectedBaselineCIGateOverride(override)
	payload := map[string]any{"version": override.Version, "baseline_id": override.BaselineID, "reason": override.Reason, "accepted_drifts": override.AcceptedDrifts, "generated_at": time.Now().UTC(), "report_hash": report.ReportHash}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// sourceFactReviewProtectedBaselineCIGateOverrideEntryJSON renders one override entry as a JSON object for Markdown summaries.
func sourceFactReviewProtectedBaselineCIGateOverrideEntryJSON(blocker SourceFactReviewProtectedBaselineCIGateBlocker) string {
	entry := SourceFactReviewProtectedBaselineCIGateOverrideEntry{TaskID: blocker.TaskID, Outcome: blocker.Outcome, RowHash: blocker.RowHash, Reason: "TODO: explain the accepted drift for this task."}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(data)
}

// sourceFactReviewProtectedBaselineCIGateBlockerGroups groups blockers by outcome and severity for PR summaries.
func sourceFactReviewProtectedBaselineCIGateBlockerGroups(blockers []SourceFactReviewProtectedBaselineCIGateBlocker) []sourceFactReviewProtectedBaselineCIGateSummaryBlockerGroup {
	counts := map[string]sourceFactReviewProtectedBaselineCIGateSummaryBlockerGroup{}
	for _, blocker := range blockers {
		outcome := strings.TrimSpace(blocker.Outcome)
		severity := strings.TrimSpace(blocker.Severity)
		if outcome == "" {
			outcome = "unknown"
		}
		if severity == "" {
			severity = "unknown"
		}
		key := outcome + "\x00" + severity
		group := counts[key]
		group.Outcome = outcome
		group.Severity = severity
		group.Count++
		counts[key] = group
	}
	groups := make([]sourceFactReviewProtectedBaselineCIGateSummaryBlockerGroup, 0, len(counts))
	for _, group := range counts {
		groups = append(groups, group)
	}
	sort.SliceStable(groups, func(left int, right int) bool {
		if groups[left].Outcome != groups[right].Outcome {
			return groups[left].Outcome < groups[right].Outcome
		}
		return groups[left].Severity < groups[right].Severity
	})
	return groups
}

// sourceFactReviewProtectedBaselineCIGateDeepLink builds a WebUI URL that pre-fills the evidence drilldown panel.
func sourceFactReviewProtectedBaselineCIGateDeepLink(baseURL string, blocker SourceFactReviewProtectedBaselineCIGateBlocker) string {
	baseURL = normalizeSourceFactReviewProtectedBaselineCIGateWebUIBaseURL(baseURL)
	if baseURL == "" {
		baseURL = "/manax/knowledge"
	} else {
		baseURL = strings.TrimRight(baseURL, "/") + "/manax/knowledge"
	}
	query := url.Values{}
	query.Set("kg_panel", "source-fact-review-drilldown")
	if blocker.TaskID != "" {
		query.Set("kg_drill_task", blocker.TaskID)
	}
	if blocker.RecordID != "" {
		query.Set("kg_drill_record", blocker.RecordID)
	}
	if blocker.FactPath != "" {
		query.Set("kg_drill_path", blocker.FactPath)
	}
	return baseURL + "?" + query.Encode()
}

// normalizeSourceFactReviewProtectedBaselineCIGateWebUIBaseURL bounds and normalizes optional WebUI deep-link prefixes.
func normalizeSourceFactReviewProtectedBaselineCIGateWebUIBaseURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\r\n\t <>\"") || len(raw) > 240 {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return strings.TrimRight(raw, "/")
	}
	if strings.Contains(raw, ".") && !strings.Contains(raw, "://") {
		return "https://" + strings.TrimRight(raw, "/")
	}
	if strings.HasPrefix(raw, "/") {
		return strings.TrimRight(raw, "/")
	}
	return ""
}

func markdownText(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func markdownInline(value string) string {
	value = markdownText(value)
	value = strings.ReplaceAll(value, "`", "'")
	value = strings.ReplaceAll(value, "|", "/")
	return value
}

func markdownURL(value string) string {
	value = strings.ReplaceAll(value, ")", "%29")
	value = strings.ReplaceAll(value, " ", "%20")
	return value
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func intText(value int) string {
	return strconv.Itoa(value)
}
