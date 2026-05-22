package comms

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"
)

// CommunicationPrivacyPreviewReport summarizes what the WebUI can safely show before an operator opens communication archives.
type CommunicationPrivacyPreviewReport struct {
	// GeneratedAt is the UTC time when the privacy preview was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists one redacted preview per conversation-like archive group.
	Rows []CommunicationPrivacyPreviewRow `json:"rows"`
	// Summary stores compact counters for dashboard cards and regression tests.
	Summary map[string]int `json:"summary"`
	// Findings lists privacy, provenance, and archive-quality observations.
	Findings []Finding `json:"findings,omitempty"`
	// Explanation describes the preview boundary for e-mail and Telegram archive drill-down.
	Explanation string `json:"explanation"`
}

// CommunicationPrivacyPreviewRow is a collapsed, redacted, click-through-safe archive preview.
type CommunicationPrivacyPreviewRow struct {
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// ConversationID is the local archive conversation key when present.
	ConversationID string `json:"conversation_id,omitempty"`
	// CounterpartyPreview is a redacted mailbox, handle, peer, or channel label.
	CounterpartyPreview string `json:"counterparty_preview,omitempty"`
	// LastMessageAt is the most recent archived message timestamp in the group.
	LastMessageAt time.Time `json:"last_message_at,omitempty"`
	// MessageIDs lists local archive row identifiers included in the preview group.
	MessageIDs []string `json:"message_ids"`
	// AgentAuthoredMessages counts outbound or agent-authored rows in the group.
	AgentAuthoredMessages int `json:"agent_authored_messages"`
	// UserCommandDigests lists user-command digests that produced messages in the group.
	UserCommandDigests []string `json:"user_command_digests,omitempty"`
	// RedactedPreview stores a bounded redacted excerpt that is safe for collapsed UI cards.
	RedactedPreview string `json:"redacted_preview,omitempty"`
	// RawPreviewDigestSHA256 fingerprints the unredacted preview material before redaction.
	RawPreviewDigestSHA256 string `json:"raw_preview_digest_sha256,omitempty"`
	// RiskLabels lists privacy labels such as personal_address, agent_authored, command_linked, or missing_conversation_id.
	RiskLabels []string `json:"risk_labels,omitempty"`
	// RequiresClickThrough reports whether the UI should require deliberate expansion before showing more archive detail.
	RequiresClickThrough bool `json:"requires_click_through"`
	// Findings lists row-level privacy or provenance observations.
	Findings []Finding `json:"findings,omitempty"`
}

// BuildCommunicationPrivacyPreview builds collapsed redacted archive previews for e-mail and Telegram drill-down pages.
func BuildCommunicationPrivacyPreview(workspace Workspace, now time.Time) CommunicationPrivacyPreviewReport {
	workspace.ensure()
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	rows := buildCommunicationPrivacyRows(workspace.Messages)
	findings := buildCommunicationPrivacyFindings(workspace, rows)
	return CommunicationPrivacyPreviewReport{GeneratedAt: now, Rows: rows, Summary: summarizeCommunicationPrivacyRows(rows), Findings: findings, Explanation: "Privacy previews show collapsed redacted conversation cards. Full archived e-mail or Telegram contents should remain behind an explicit click-through and should never include Telegram session material, SMTP passwords, API hashes, bearer tokens, or raw credentials."}
}

// buildCommunicationPrivacyRows groups archived messages into collapsed preview cards.
func buildCommunicationPrivacyRows(messages []MessageRecord) []CommunicationPrivacyPreviewRow {
	groups := make(map[string]*CommunicationPrivacyPreviewRow)
	for _, message := range messages {
		channel := strings.ToLower(strings.TrimSpace(message.Channel))
		conversationID := strings.TrimSpace(message.ConversationID)
		counterparty := strings.TrimSpace(message.Counterparty)
		key := channel + "|" + firstNonEmpty(conversationID, counterparty, message.ID)
		row := groups[key]
		if row == nil {
			row = &CommunicationPrivacyPreviewRow{Channel: channel, ConversationID: conversationID, CounterpartyPreview: redactArchiveCounterparty(counterparty), MessageIDs: []string{}, RiskLabels: []string{}}
			groups[key] = row
		}
		row.MessageIDs = append(row.MessageIDs, message.ID)
		if strings.EqualFold(message.Direction, "outbound") {
			row.AgentAuthoredMessages++
			row.RiskLabels = append(row.RiskLabels, "agent_authored")
		}
		if message.UserCommandDigestSHA256 != "" {
			row.UserCommandDigests = append(row.UserCommandDigests, message.UserCommandDigestSHA256)
			row.RiskLabels = append(row.RiskLabels, "command_linked")
		}
		if conversationID == "" {
			row.RiskLabels = append(row.RiskLabels, "missing_conversation_id")
			row.Findings = append(row.Findings, Finding{Severity: "warning", Code: "conversation_id_missing", Message: "This archive group falls back to counterparty or message id because conversation_id is missing."})
		}
		preview := firstNonEmpty(message.SubjectPreview, message.BodyPreview)
		if message.CreatedAt.After(row.LastMessageAt) {
			row.LastMessageAt = message.CreatedAt
			row.RawPreviewDigestSHA256 = communicationDigest(preview)
			row.RedactedPreview = redactSensitiveText(preview, 240)
		}
		if looksLikeDirectAddress(counterparty) {
			row.RiskLabels = append(row.RiskLabels, "personal_address")
		}
	}
	rows := make([]CommunicationPrivacyPreviewRow, 0, len(groups))
	for _, row := range groups {
		row.MessageIDs = uniqueCommsStrings(row.MessageIDs)
		row.UserCommandDigests = uniqueCommsStrings(row.UserCommandDigests)
		row.RiskLabels = uniqueCommsStrings(row.RiskLabels)
		row.Findings = dedupeCommsFindings(row.Findings)
		row.RequiresClickThrough = len(row.RiskLabels) > 0 || row.AgentAuthoredMessages > 0
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].LastMessageAt.Equal(rows[j].LastMessageAt) {
			return rows[i].Channel+rows[i].ConversationID+rows[i].CounterpartyPreview < rows[j].Channel+rows[j].ConversationID+rows[j].CounterpartyPreview
		}
		return rows[i].LastMessageAt.After(rows[j].LastMessageAt)
	})
	return rows
}

// buildCommunicationPrivacyFindings reports archive-level privacy observations.
func buildCommunicationPrivacyFindings(workspace Workspace, rows []CommunicationPrivacyPreviewRow) []Finding {
	findings := make([]Finding, 0)
	if len(workspace.Messages) == 0 {
		findings = append(findings, Finding{Severity: "info", Code: "communication_archive_empty", Message: "No archived e-mail or Telegram message rows are currently available for privacy preview."})
	}
	for _, row := range rows {
		if row.RequiresClickThrough {
			findings = append(findings, Finding{Severity: "info", Code: "click_through_required", Message: "At least one communication preview contains agent-authored, command-linked, or direct-address metadata and should remain collapsed by default."})
			break
		}
	}
	return dedupeCommsFindings(findings)
}

// summarizeCommunicationPrivacyRows builds compact counters for privacy-preview dashboards.
func summarizeCommunicationPrivacyRows(rows []CommunicationPrivacyPreviewRow) map[string]int {
	summary := map[string]int{"conversation_previews": len(rows)}
	for _, row := range rows {
		summary["messages"] += len(row.MessageIDs)
		summary["agent_authored_messages"] += row.AgentAuthoredMessages
		if row.RequiresClickThrough {
			summary["click_through_required"]++
		}
		for _, label := range row.RiskLabels {
			summary["risk_"+label]++
		}
	}
	return summary
}

// redactArchiveCounterparty masks direct e-mail usernames while keeping enough text for operator navigation.
func redactArchiveCounterparty(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.Contains(value, "@") && !strings.HasPrefix(value, "@") {
		parts := strings.SplitN(value, "@", 2)
		if len(parts) == 2 {
			return "***@" + parts[1]
		}
	}
	return redactSensitiveText(value, 160)
}

// looksLikeDirectAddress reports whether a counterparty appears to be a mailbox rather than a public Telegram handle.
func looksLikeDirectAddress(value string) bool {
	value = strings.TrimSpace(value)
	return strings.Contains(value, "@") && !strings.HasPrefix(value, "@")
}

// communicationDigest returns a SHA-256 digest for archived preview source text.
func communicationDigest(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
