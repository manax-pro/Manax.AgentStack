package comms

import (
	"sort"
	"strings"
	"time"
)

// CommunicationArchiveDrilldownReport summarizes e-mail and Telegram conversations, peers, public subscriptions, and command traces.
type CommunicationArchiveDrilldownReport struct {
	// GeneratedAt is the UTC time when the drill-down report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Conversations lists message archive groups by channel, conversation, and counterparty.
	Conversations []CommunicationConversationDrilldown `json:"conversations"`
	// Subscriptions lists Telegram channels, groups, supergroups, and users tracked by the bridge.
	Subscriptions []CommunicationSubscriptionDrilldown `json:"subscriptions"`
	// Dispatches lists no-secret dispatch evidence grouped by operation and channel.
	Dispatches []CommunicationDispatchDrilldown `json:"dispatches"`
	// Summary stores compact counters for WebUI cards.
	Summary map[string]int `json:"summary"`
	// Findings lists archive visibility, policy, and missing-evidence observations.
	Findings []Finding `json:"findings,omitempty"`
	// Explanation describes privacy and provenance boundaries for communication archives.
	Explanation string `json:"explanation"`
}

// CommunicationConversationDrilldown describes one archived conversation or peer thread.
type CommunicationConversationDrilldown struct {
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// ConversationID is the local thread identifier when available.
	ConversationID string `json:"conversation_id,omitempty"`
	// Counterparty is the redacted peer, mailbox, public handle, channel, or group label.
	Counterparty string `json:"counterparty,omitempty"`
	// DirectionCounts counts inbound, outbound, and bridge_result archive rows.
	DirectionCounts map[string]int `json:"direction_counts"`
	// OperationCounts counts operations represented in this conversation.
	OperationCounts map[string]int `json:"operation_counts"`
	// MessageIDs lists local message archive row identifiers.
	MessageIDs []string `json:"message_ids"`
	// LastMessageAt is the latest archive row timestamp.
	LastMessageAt time.Time `json:"last_message_at,omitempty"`
	// AgentAuthoredMessages counts outbound rows attributable to the local agent.
	AgentAuthoredMessages int `json:"agent_authored_messages"`
	// UserCommandDigests lists command digests that caused messages in this conversation.
	UserCommandDigests []string `json:"user_command_digests,omitempty"`
	// Preview stores a bounded redacted subject/body excerpt for collapsed UI cards.
	Preview string `json:"preview,omitempty"`
	// Findings lists missing conversation or provenance details.
	Findings []Finding `json:"findings,omitempty"`
}

// CommunicationSubscriptionDrilldown describes one Telegram tracked peer with archive and dispatch counters.
type CommunicationSubscriptionDrilldown struct {
	// ID is the local subscription identifier.
	ID string `json:"id"`
	// Kind is channel, group, supergroup, or user.
	Kind string `json:"kind"`
	// Handle is the public handle or bridge-visible peer identifier.
	Handle string `json:"handle"`
	// Status is tracked, joined, disabled, failed, or review_required.
	Status string `json:"status"`
	// JoinedByDispatchID links the subscription to the dispatch that requested the join when known.
	JoinedByDispatchID string `json:"joined_by_dispatch_id,omitempty"`
	// ArchivedMessages counts local archive rows that mention the handle.
	ArchivedMessages int `json:"archived_messages"`
	// Findings lists sidecar, policy, or archive observations for this subscription.
	Findings []Finding `json:"findings,omitempty"`
}

// CommunicationDispatchDrilldown describes dispatch evidence for one channel and operation.
type CommunicationDispatchDrilldown struct {
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Operation is email_send, email_receive, telegram_send, telegram_search_public, telegram_join_public, or telegram_read_public.
	Operation string `json:"operation"`
	// DispatchIDs lists local dispatch evidence rows.
	DispatchIDs []string `json:"dispatch_ids"`
	// Submitted counts dispatch rows that attempted SMTP or bridge submission.
	Submitted int `json:"submitted"`
	// DryRuns counts dispatch rows that only built previews.
	DryRuns int `json:"dry_runs"`
	// HTTPStatusCodes counts sidecar HTTP status codes when available.
	HTTPStatusCodes map[int]int `json:"http_status_codes,omitempty"`
	// Findings lists policy or evidence observations for this operation.
	Findings []Finding `json:"findings,omitempty"`
}

// BuildCommunicationArchiveDrilldown builds a privacy-preserving archive drill-down for WebUI peer and command review.
func BuildCommunicationArchiveDrilldown(workspace Workspace, now time.Time) CommunicationArchiveDrilldownReport {
	workspace.ensure()
	if now.IsZero() {
		now = time.Now().UTC()
	} else {
		now = now.UTC()
	}
	conversations := buildCommunicationConversationDrilldowns(workspace.Messages)
	subscriptions := buildCommunicationSubscriptionDrilldowns(workspace)
	dispatches := buildCommunicationDispatchDrilldowns(workspace.Dispatches)
	findings := buildCommunicationDrilldownFindings(workspace, conversations, subscriptions)
	return CommunicationArchiveDrilldownReport{GeneratedAt: now, Conversations: conversations, Subscriptions: subscriptions, Dispatches: dispatches, Summary: summarizeCommunicationDrilldown(conversations, subscriptions, dispatches), Findings: findings, Explanation: "Communication archives store bounded redacted evidence. UI drill-down should remain collapsed by default and should expose filters for channel, peer, command digest, agent-authored rows, and public Telegram subscriptions."}
}

// buildCommunicationConversationDrilldowns groups message archive rows by channel and conversation key.
func buildCommunicationConversationDrilldowns(messages []MessageRecord) []CommunicationConversationDrilldown {
	groups := make(map[string]*CommunicationConversationDrilldown)
	for _, message := range messages {
		channel := strings.ToLower(strings.TrimSpace(message.Channel))
		conversationID := strings.TrimSpace(message.ConversationID)
		counterparty := strings.TrimSpace(message.Counterparty)
		key := channel + "|" + firstNonEmpty(conversationID, counterparty, message.ID)
		row := groups[key]
		if row == nil {
			row = &CommunicationConversationDrilldown{Channel: channel, ConversationID: conversationID, Counterparty: counterparty, DirectionCounts: map[string]int{}, OperationCounts: map[string]int{}, MessageIDs: []string{}}
			groups[key] = row
		}
		row.DirectionCounts[strings.ToLower(strings.TrimSpace(message.Direction))]++
		row.OperationCounts[strings.ToLower(strings.TrimSpace(message.Operation))]++
		row.MessageIDs = append(row.MessageIDs, message.ID)
		if message.Direction == "outbound" {
			row.AgentAuthoredMessages++
		}
		if message.UserCommandDigestSHA256 != "" {
			row.UserCommandDigests = append(row.UserCommandDigests, message.UserCommandDigestSHA256)
		}
		if message.CreatedAt.After(row.LastMessageAt) {
			row.LastMessageAt = message.CreatedAt
			row.Preview = firstNonEmpty(message.SubjectPreview, message.BodyPreview)
		}
		if message.ConversationID == "" {
			row.Findings = append(row.Findings, Finding{Severity: "warning", Code: "conversation_id_missing", Message: "Message archive row lacks conversation_id; drill-down falls back to counterparty or message id."})
		}
	}
	out := make([]CommunicationConversationDrilldown, 0, len(groups))
	for _, row := range groups {
		row.MessageIDs = uniqueCommsStrings(row.MessageIDs)
		row.UserCommandDigests = uniqueCommsStrings(row.UserCommandDigests)
		row.Findings = dedupeCommsFindings(row.Findings)
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LastMessageAt.Equal(out[j].LastMessageAt) {
			return out[i].Channel+out[i].ConversationID+out[i].Counterparty < out[j].Channel+out[j].ConversationID+out[j].Counterparty
		}
		return out[i].LastMessageAt.After(out[j].LastMessageAt)
	})
	return out
}

// buildCommunicationSubscriptionDrilldowns prepares public Telegram subscription rows for archive review.
func buildCommunicationSubscriptionDrilldowns(workspace Workspace) []CommunicationSubscriptionDrilldown {
	rows := make([]CommunicationSubscriptionDrilldown, 0, len(workspace.TelegramSubscriptions))
	for _, subscription := range workspace.TelegramSubscriptions {
		row := CommunicationSubscriptionDrilldown{ID: subscription.ID, Kind: subscription.Kind, Handle: subscription.Handle, Status: subscription.Status, JoinedByDispatchID: subscription.JoinedByDispatchID, ArchivedMessages: countMessagesForHandle(workspace.Messages, subscription.Handle)}
		if subscription.Status == "joined" && subscription.JoinedByDispatchID == "" {
			row.Findings = append(row.Findings, Finding{Severity: "warning", Code: "joined_dispatch_missing", Message: "Joined subscription has no joined_by_dispatch_id evidence."})
		}
		if row.ArchivedMessages == 0 {
			row.Findings = append(row.Findings, Finding{Severity: "info", Code: "subscription_archive_empty", Message: "No archived messages currently reference this Telegram handle."})
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Handle < rows[j].Handle })
	return rows
}

// buildCommunicationDispatchDrilldowns groups request/response evidence by channel and operation.
func buildCommunicationDispatchDrilldowns(dispatches []DispatchRecord) []CommunicationDispatchDrilldown {
	groups := make(map[string]*CommunicationDispatchDrilldown)
	for _, dispatch := range dispatches {
		channel := strings.ToLower(strings.TrimSpace(dispatch.Channel))
		operation := strings.ToLower(strings.TrimSpace(dispatch.Operation))
		key := channel + "|" + operation
		row := groups[key]
		if row == nil {
			row = &CommunicationDispatchDrilldown{Channel: channel, Operation: operation, DispatchIDs: []string{}, HTTPStatusCodes: map[int]int{}}
			groups[key] = row
		}
		row.DispatchIDs = append(row.DispatchIDs, dispatch.ID)
		if dispatch.Submitted {
			row.Submitted++
		}
		if dispatch.DryRun {
			row.DryRuns++
		}
		if dispatch.HTTPStatusCode != 0 {
			row.HTTPStatusCodes[dispatch.HTTPStatusCode]++
		}
		if !dispatch.Submitted && !dispatch.DryRun {
			row.Findings = append(row.Findings, Finding{Severity: "warning", Code: "dispatch_not_submitted_or_dryrun", Message: "Dispatch row is neither submitted nor marked as dry-run."})
		}
	}
	out := make([]CommunicationDispatchDrilldown, 0, len(groups))
	for _, row := range groups {
		row.DispatchIDs = uniqueCommsStrings(row.DispatchIDs)
		row.Findings = dedupeCommsFindings(row.Findings)
		out = append(out, *row)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Channel+out[i].Operation < out[j].Channel+out[j].Operation })
	return out
}

// buildCommunicationDrilldownFindings reports archive-level gaps visible to the operator.
func buildCommunicationDrilldownFindings(workspace Workspace, conversations []CommunicationConversationDrilldown, subscriptions []CommunicationSubscriptionDrilldown) []Finding {
	findings := make([]Finding, 0)
	if len(workspace.Messages) == 0 && len(workspace.Dispatches) > 0 {
		findings = append(findings, Finding{Severity: "warning", Code: "dispatches_without_messages", Message: "Dispatch evidence exists but the communication archive has no message rows."})
	}
	if len(workspace.TelegramSubscriptions) > 0 && len(workspace.TelegramBridgePolicies) == 0 {
		findings = append(findings, Finding{Severity: "warning", Code: "telegram_policy_missing", Message: "Telegram subscriptions exist without a recorded MTProto bridge policy."})
	}
	if len(conversations) == 0 && len(subscriptions) == 0 {
		findings = append(findings, Finding{Severity: "info", Code: "archive_empty", Message: "No communication archive rows are currently present."})
	}
	return dedupeCommsFindings(findings)
}

// summarizeCommunicationDrilldown builds counters for the archive drill-down report.
func summarizeCommunicationDrilldown(conversations []CommunicationConversationDrilldown, subscriptions []CommunicationSubscriptionDrilldown, dispatches []CommunicationDispatchDrilldown) map[string]int {
	summary := map[string]int{"conversations": len(conversations), "subscriptions": len(subscriptions), "dispatch_groups": len(dispatches)}
	for _, conversation := range conversations {
		summary["messages"] += len(conversation.MessageIDs)
		summary["agent_authored_messages"] += conversation.AgentAuthoredMessages
	}
	for _, subscription := range subscriptions {
		if subscription.Status == "joined" {
			summary["joined_subscriptions"]++
		}
	}
	for _, dispatch := range dispatches {
		summary["submitted_dispatches"] += dispatch.Submitted
		summary["dry_run_dispatches"] += dispatch.DryRuns
	}
	return summary
}

// countMessagesForHandle counts archive rows whose counterparty contains a public Telegram handle.
func countMessagesForHandle(messages []MessageRecord, handle string) int {
	handle = strings.ToLower(strings.TrimSpace(handle))
	if handle == "" {
		return 0
	}
	count := 0
	for _, message := range messages {
		if strings.Contains(strings.ToLower(message.Counterparty), handle) {
			count++
		}
	}
	return count
}

// uniqueCommsStrings returns stable unique strings after trimming empty values.
func uniqueCommsStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// dedupeCommsFindings removes duplicate finding codes while preserving deterministic order.
func dedupeCommsFindings(findings []Finding) []Finding {
	seen := make(map[string]struct{}, len(findings))
	out := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		key := finding.Severity + "|" + finding.Code + "|" + finding.Message
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, finding)
	}
	return out
}
