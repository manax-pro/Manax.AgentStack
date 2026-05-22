package comms

import (
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// TelegramFloodWaitModeBlock blocks Telegram bridge dispatches when the sidecar reports FLOOD_WAIT or a local cooldown is active.
	TelegramFloodWaitModeBlock = "block"
	// TelegramFloodWaitModeQueue tells the sidecar to queue non-urgent reads or sends until the flood-wait window expires.
	TelegramFloodWaitModeQueue = "queue"
	// TelegramSessionIsolationPerUser requires one Telegram MTProto session namespace per human operator.
	TelegramSessionIsolationPerUser = "per_user"
)

// TelegramBridgePolicyRecord stores deployment-owned MTProto bridge controls without session files, API hashes, or user passwords.
type TelegramBridgePolicyRecord struct {
	// ID is the stable local bridge policy identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this policy was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when this policy was last modified.
	UpdatedAt time.Time `json:"updated_at"`
	// BridgeID identifies the deployment-owned Telegram bridge instance.
	BridgeID string `json:"bridge_id"`
	// SessionIsolationMode records the isolation boundary for user sessions.
	SessionIsolationMode string `json:"session_isolation_mode"`
	// FloodWaitMode is block or queue.
	FloodWaitMode string `json:"flood_wait_mode"`
	// MinSendIntervalSeconds caps outbound Telegram send frequency.
	MinSendIntervalSeconds int `json:"min_send_interval_seconds"`
	// MaxReadsPerMinute caps public-channel read requests.
	MaxReadsPerMinute int `json:"max_reads_per_minute"`
	// MaxJoinsPerDay caps public join/subscribe requests.
	MaxJoinsPerDay int `json:"max_joins_per_day"`
	// PeerAllowlist lists public handles or peer prefixes allowed for outbound actions.
	PeerAllowlist []string `json:"peer_allowlist,omitempty"`
	// Status is active, needs_review, disabled, or rejected.
	Status string `json:"status"`
	// Findings lists local policy observations.
	Findings []Finding `json:"findings,omitempty"`
}

// TelegramBridgePolicyRequest carries MTProto bridge safety controls from UI or CLI.
type TelegramBridgePolicyRequest struct {
	// ID optionally updates an existing bridge policy.
	ID string `json:"id,omitempty"`
	// BridgeID identifies the deployment-owned Telegram bridge instance.
	BridgeID string `json:"bridge_id"`
	// SessionIsolationMode records the isolation boundary for user sessions.
	SessionIsolationMode string `json:"session_isolation_mode,omitempty"`
	// FloodWaitMode is block or queue.
	FloodWaitMode string `json:"flood_wait_mode,omitempty"`
	// MinSendIntervalSeconds caps outbound Telegram send frequency.
	MinSendIntervalSeconds int `json:"min_send_interval_seconds,omitempty"`
	// MaxReadsPerMinute caps public-channel read requests.
	MaxReadsPerMinute int `json:"max_reads_per_minute,omitempty"`
	// MaxJoinsPerDay caps public join/subscribe requests.
	MaxJoinsPerDay int `json:"max_joins_per_day,omitempty"`
	// PeerAllowlist lists public handles or peer prefixes allowed for outbound actions.
	PeerAllowlist []string `json:"peer_allowlist,omitempty"`
	// Status is active, needs_review, disabled, or rejected.
	Status string `json:"status,omitempty"`
}

// TelegramBridgePolicyResult returns policy validation and persistence state.
type TelegramBridgePolicyResult struct {
	// GeneratedAt is the UTC time when this policy was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local validation accepted the policy.
	Allowed bool `json:"allowed"`
	// Policy stores the normalized bridge policy.
	Policy TelegramBridgePolicyRecord `json:"policy"`
	// Findings lists validation blockers, warnings, and informational notes.
	Findings []Finding `json:"findings"`
}

// CommunicationCoverageReport summarizes which communication capabilities are represented in gateway manifests, archive rows, and bridge policies.
type CommunicationCoverageReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Rows lists operation coverage observations.
	Rows []CommunicationCoverageRow `json:"rows"`
	// Summary stores compact counters for dashboard cards.
	Summary map[string]int `json:"summary"`
	// Findings lists warnings and blockers for missing deployment policy pieces.
	Findings []Finding `json:"findings,omitempty"`
}

// CommunicationCoverageRow describes coverage for one e-mail or Telegram operation.
type CommunicationCoverageRow struct {
	// Operation is email_send, email_receive, telegram_send, telegram_search_public, telegram_join_public, or telegram_read_public.
	Operation string `json:"operation"`
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Gateway is smtp, email_bridge, or telegram_mtproto_bridge.
	Gateway string `json:"gateway"`
	// RequiredScopes lists scopes required by the operation.
	RequiredScopes []string `json:"required_scopes"`
	// ArchivedMessages counts local no-secret message records for this operation.
	ArchivedMessages int `json:"archived_messages"`
	// Dispatches counts request/response dispatch evidence rows for this operation.
	Dispatches int `json:"dispatches"`
	// BridgePolicies counts active Telegram bridge policies relevant to this operation.
	BridgePolicies int `json:"bridge_policies"`
	// Ready reports whether the manifest exists and, for Telegram, at least one active sidecar policy exists.
	Ready bool `json:"ready"`
	// Notes stores concise readiness detail.
	Notes []string `json:"notes"`
}

// UpsertTelegramBridgePolicy validates and stores one Telegram MTProto sidecar policy.
func (s *Store) UpsertTelegramBridgePolicy(request TelegramBridgePolicyRequest) (TelegramBridgePolicyResult, error) {
	if s == nil {
		return TelegramBridgePolicyResult{}, errors.New("communication store is disabled")
	}
	now := time.Now().UTC()
	policy, findings := buildTelegramBridgePolicy(request, now)
	allowed := !hasBlocker(findings)
	if allowed {
		s.mu.Lock()
		defer s.mu.Unlock()
		workspace, err := s.loadLocked()
		if err != nil {
			return TelegramBridgePolicyResult{}, err
		}
		workspace.ensure()
		workspace.TelegramBridgePolicies = upsertTelegramBridgePolicy(workspace.TelegramBridgePolicies, policy)
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return TelegramBridgePolicyResult{}, err
		}
	}
	return TelegramBridgePolicyResult{GeneratedAt: now, Allowed: allowed, Policy: policy, Findings: findings}, nil
}

// BuildCommunicationCoverage builds a coverage report over e-mail and Telegram gateway capabilities.
func BuildCommunicationCoverage(workspace Workspace, now time.Time) CommunicationCoverageReport {
	workspace.ensure()
	manifests := GatewayManifests()
	rows := make([]CommunicationCoverageRow, 0, len(operationSet()))
	findings := make([]Finding, 0)
	activePolicies := activeTelegramBridgePolicies(workspace.TelegramBridgePolicies)
	for _, operation := range operationSet() {
		manifest, found := manifestForOperation(manifests, operation)
		messages := messagesForOperation(workspace.Messages, operation)
		dispatches := dispatchesForOperation(workspace.Dispatches, operation)
		policyCount := 0
		ready := found
		notes := []string{"gateway manifest present", "secrets remain in env/vault or deployment sidecar"}
		if strings.HasPrefix(operation, "telegram_") {
			policyCount = activePolicies
			ready = ready && policyCount > 0
			notes = append(notes, "Telegram operations require MTProto sidecar policy with flood-wait and session-isolation controls")
		}
		if !ready {
			findings = append(findings, Finding{Severity: "warning", Code: "communication_operation_not_ready_" + operation, Message: "Operation " + operation + " is missing a manifest or required sidecar policy."})
		}
		rows = append(rows, CommunicationCoverageRow{Operation: operation, Channel: manifest.Channel, Gateway: manifest.Gateway, RequiredScopes: requiredScopes(operation), ArchivedMessages: messages, Dispatches: dispatches, BridgePolicies: policyCount, Ready: ready, Notes: notes})
	}
	summary := map[string]int{"operations": len(rows), "ready": 0, "archived_messages": len(workspace.Messages), "dispatches": len(workspace.Dispatches), "telegram_bridge_policies": len(workspace.TelegramBridgePolicies)}
	for _, row := range rows {
		if row.Ready {
			summary["ready"]++
		}
	}
	return CommunicationCoverageReport{GeneratedAt: now, Rows: rows, Summary: summary, Findings: findings}
}

// BuildCommunicationCoverage builds a coverage report from the current store snapshot.
func (s *Store) BuildCommunicationCoverage() (CommunicationCoverageReport, error) {
	if s == nil {
		return CommunicationCoverageReport{}, errors.New("communication store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return CommunicationCoverageReport{}, err
	}
	return BuildCommunicationCoverage(workspace, time.Now().UTC()), nil
}

func buildTelegramBridgePolicy(request TelegramBridgePolicyRequest, now time.Time) (TelegramBridgePolicyRecord, []Finding) {
	bridgeID := bounded(strings.TrimSpace(request.BridgeID), 120)
	sessionIsolation := strings.ToLower(strings.TrimSpace(request.SessionIsolationMode))
	if sessionIsolation == "" {
		sessionIsolation = TelegramSessionIsolationPerUser
	}
	floodWait := strings.ToLower(strings.TrimSpace(request.FloodWaitMode))
	if floodWait == "" {
		floodWait = TelegramFloodWaitModeBlock
	}
	status := strings.ToLower(strings.TrimSpace(request.Status))
	if status == "" {
		status = "active"
	}
	minSend := request.MinSendIntervalSeconds
	if minSend <= 0 {
		minSend = 3
	}
	maxReads := request.MaxReadsPerMinute
	if maxReads <= 0 {
		maxReads = 20
	}
	maxJoins := request.MaxJoinsPerDay
	if maxJoins <= 0 {
		maxJoins = 10
	}
	findings := make([]Finding, 0, 8)
	if bridgeID == "" {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_bridge_id_required", Message: "Bridge id is required."})
	}
	if sessionIsolation != TelegramSessionIsolationPerUser {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_session_isolation_invalid", Message: "Only per_user session isolation is accepted by the local governance layer."})
	}
	if floodWait != TelegramFloodWaitModeBlock && floodWait != TelegramFloodWaitModeQueue {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_flood_wait_mode_invalid", Message: "Flood-wait mode must be block or queue."})
	}
	if minSend < 1 {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_send_interval_invalid", Message: "Minimum send interval must be positive."})
	}
	id := strings.TrimSpace(request.ID)
	if id == "" {
		id = stableID("tg_bridge_policy", bridgeID, sessionIsolation)
	}
	return TelegramBridgePolicyRecord{ID: id, CreatedAt: now, UpdatedAt: now, BridgeID: bridgeID, SessionIsolationMode: sessionIsolation, FloodWaitMode: floodWait, MinSendIntervalSeconds: minSend, MaxReadsPerMinute: maxReads, MaxJoinsPerDay: maxJoins, PeerAllowlist: normalizeBridgeAllowlist(request.PeerAllowlist), Status: status, Findings: findings}, findings
}

func upsertTelegramBridgePolicy(rows []TelegramBridgePolicyRecord, row TelegramBridgePolicyRecord) []TelegramBridgePolicyRecord {
	for index := range rows {
		if rows[index].ID == row.ID {
			row.CreatedAt = rows[index].CreatedAt
			rows[index] = row
			return rows
		}
	}
	return append([]TelegramBridgePolicyRecord{row}, rows...)
}

func normalizeBridgeAllowlist(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.ToLower(strings.TrimSpace(value))
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func activeTelegramBridgePolicies(rows []TelegramBridgePolicyRecord) int {
	count := 0
	for _, row := range rows {
		if strings.EqualFold(row.Status, "active") {
			count++
		}
	}
	return count
}

func manifestForOperation(manifests []GatewayManifest, operation string) (GatewayManifest, bool) {
	for _, manifest := range manifests {
		if contains(manifest.Operations, operation) {
			return manifest, true
		}
	}
	return GatewayManifest{}, false
}

func messagesForOperation(messages []MessageRecord, operation string) int {
	count := 0
	for _, message := range messages {
		if strings.EqualFold(message.Operation, operation) {
			count++
		}
	}
	return count
}

func dispatchesForOperation(dispatches []DispatchRecord, operation string) int {
	count := 0
	for _, dispatch := range dispatches {
		if strings.EqualFold(dispatch.Operation, operation) {
			count++
		}
	}
	return count
}
