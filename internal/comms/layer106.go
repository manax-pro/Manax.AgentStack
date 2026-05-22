package comms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	// TelegramSidecarExecutionGateEnv enables real calls to the deployment-owned Telegram MTProto sidecar.
	TelegramSidecarExecutionGateEnv = "MANAX_TELEGRAM_SIDECAR_EXECUTION"
	// TelegramSidecarExecutionGateValue is the exact value required for non-dry-run sidecar execution.
	TelegramSidecarExecutionGateValue = "enabled"
)

// TelegramSidecarExecutionRequest asks the deployment-owned Telegram sidecar to execute one flood-wait-aware operation.
type TelegramSidecarExecutionRequest struct {
	// PolicyID optionally selects a stored Telegram bridge policy.
	PolicyID string `json:"policy_id,omitempty"`
	// Operation selects telegram_send, telegram_search_public, telegram_join_public, or telegram_read_public.
	Operation string `json:"operation"`
	// TargetHandle contains the public user, channel, group, or peer handle.
	TargetHandle string `json:"target_handle,omitempty"`
	// ConversationID links the operation to an archived conversation when known.
	ConversationID string `json:"conversation_id,omitempty"`
	// Query contains a search expression or read filter.
	Query string `json:"query,omitempty"`
	// Body contains an outbound Telegram message or sidecar payload excerpt.
	Body string `json:"body,omitempty"`
	// MaxItems limits search or read result counts.
	MaxItems int `json:"max_items,omitempty"`
	// UserCommand stores a bounded redacted excerpt of the instruction that caused the sidecar operation.
	UserCommand string `json:"user_command,omitempty"`
	// GrantedScopes lists explicit local scopes accepted by the operator.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records acceptance of account, anti-spam, and archiving responsibilities.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal SEND for non-dry-run sidecar submission.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun builds a preview without sidecar submission.
	DryRun bool `json:"dry_run"`
	// SubmitNetwork requests a sidecar HTTP call when all local gates pass.
	SubmitNetwork bool `json:"submit_network"`
}

// TelegramSidecarExecutionRecord stores no-secret evidence for one MTProto sidecar request.
type TelegramSidecarExecutionRecord struct {
	// ID is the stable local sidecar execution identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this operation was evaluated.
	CreatedAt time.Time `json:"created_at"`
	// PolicyID is the stored bridge policy used for this operation.
	PolicyID string `json:"policy_id,omitempty"`
	// Operation is the normalized Telegram operation.
	Operation string `json:"operation"`
	// TargetHandle is the public peer, channel, group, or handle.
	TargetHandle string `json:"target_handle,omitempty"`
	// DryRun reports whether no sidecar call was attempted.
	DryRun bool `json:"dry_run"`
	// Submitted reports whether the sidecar HTTP call was attempted.
	Submitted bool `json:"submitted"`
	// RequestDigestSHA256 fingerprints the redacted sidecar request preview.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// ResponseDigestSHA256 fingerprints the bounded redacted sidecar response when available.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// HTTPStatusCode stores the sidecar HTTP status code when submitted.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// FloodWaitSeconds stores a bridge-reported Telegram FLOOD_WAIT delay when present.
	FloodWaitSeconds int `json:"flood_wait_seconds,omitempty"`
	// UserCommandDigestSHA256 fingerprints the redacted user instruction.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// Findings lists local and sidecar policy observations.
	Findings []Finding `json:"findings,omitempty"`
}

// TelegramSidecarExecutionResult returns local policy outcome and optional sidecar response evidence.
type TelegramSidecarExecutionResult struct {
	// GeneratedAt is the UTC time when the request was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy allowed the operation.
	Allowed bool `json:"allowed"`
	// Submitted reports whether the external sidecar call was attempted.
	Submitted bool `json:"submitted"`
	// RequestPreview stores the redacted sidecar request body.
	RequestPreview string `json:"request_preview"`
	// ResponsePreview stores the bounded redacted sidecar response.
	ResponsePreview string `json:"response_preview,omitempty"`
	// Record stores durable no-secret sidecar evidence.
	Record TelegramSidecarExecutionRecord `json:"record"`
	// Findings lists local and sidecar policy observations.
	Findings []Finding `json:"findings"`
}

// TelegramSidecarReadinessReport summarizes whether Telegram automation can run through an isolated sidecar.
type TelegramSidecarReadinessReport struct {
	// GeneratedAt is the UTC time when readiness was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// ActivePolicies counts active per-user bridge policies.
	ActivePolicies int `json:"active_policies"`
	// SidecarURLConfigured reports whether MANAX_TELEGRAM_MTPROTO_BRIDGE_URL is set.
	SidecarURLConfigured bool `json:"sidecar_url_configured"`
	// ExecutionGateEnabled reports whether MANAX_TELEGRAM_SIDECAR_EXECUTION=enabled is set.
	ExecutionGateEnabled bool `json:"execution_gate_enabled"`
	// RecentExecutions counts persisted sidecar execution evidence rows.
	RecentExecutions int `json:"recent_executions"`
	// Ready reports whether a live sidecar can be used after normal operator confirmation gates.
	Ready bool `json:"ready"`
	// Findings lists missing pieces and safety notes.
	Findings []Finding `json:"findings,omitempty"`
}

// ExecuteTelegramSidecar validates sidecar policy, previews the operation, optionally submits it, and archives no-secret evidence.
func (s *Store) ExecuteTelegramSidecar(ctx context.Context, request TelegramSidecarExecutionRequest, client *http.Client) (TelegramSidecarExecutionResult, error) {
	if s == nil {
		return TelegramSidecarExecutionResult{}, errors.New("communication store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	normalized := normalizeTelegramSidecarExecutionRequest(request)
	workspace, err := s.Snapshot()
	if err != nil {
		return TelegramSidecarExecutionResult{}, err
	}
	policy, policyFound := findTelegramPolicy(workspace.TelegramBridgePolicies, normalized.PolicyID)
	findings := validateTelegramSidecarExecution(normalized, policy, policyFound)
	preview := buildTelegramSidecarPreview(normalized, policy)
	allowed := !hasBlocker(findings)
	submitted := false
	responsePreview := ""
	status := 0
	floodWait := 0
	if allowed && normalized.SubmitNetwork && !normalized.DryRun {
		if os.Getenv(TelegramSidecarExecutionGateEnv) != TelegramSidecarExecutionGateValue {
			findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_execution_gate_disabled", Message: "Set MANAX_TELEGRAM_SIDECAR_EXECUTION=enabled before Telegram sidecar network submission."})
			allowed = false
		} else {
			if client == nil {
				client = &http.Client{Timeout: 30 * time.Second}
			}
			response, err := submitTelegramSidecar(ctx, client, preview)
			if err != nil {
				findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_submit_failed", Message: bounded(err.Error(), 240)})
				allowed = false
			} else {
				submitted = true
				status = response.StatusCode
				responsePreview = response.BodyPreview
				floodWait = parseFloodWaitSeconds(response.BodyPreview)
				if floodWait > 0 && policy.FloodWaitMode == TelegramFloodWaitModeBlock {
					findings = append(findings, Finding{Severity: "blocker", Code: "telegram_flood_wait_returned", Message: "Telegram sidecar reported FLOOD_WAIT_" + strconv.Itoa(floodWait) + "; policy is block, not queue."})
					allowed = false
				}
				if response.StatusCode < 200 || response.StatusCode > 299 {
					findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_rejected", Message: "Telegram sidecar returned non-success status " + strconv.Itoa(response.StatusCode) + "."})
					allowed = false
				}
			}
		}
	}
	record := TelegramSidecarExecutionRecord{ID: stableID("tg_sidecar", normalized.Operation, normalized.TargetHandle, normalized.UserCommand), CreatedAt: now, PolicyID: policy.ID, Operation: normalized.Operation, TargetHandle: normalized.TargetHandle, DryRun: normalized.DryRun, Submitted: submitted, RequestDigestSHA256: digestStrings(preview.BodyPreview), ResponseDigestSHA256: digestStrings(responsePreview), HTTPStatusCode: status, FloodWaitSeconds: floodWait, UserCommandDigestSHA256: digestStrings(normalized.UserCommand), Findings: findings}
	if err := s.persistTelegramSidecarExecution(record, now); err != nil {
		return TelegramSidecarExecutionResult{}, err
	}
	return TelegramSidecarExecutionResult{GeneratedAt: now, Allowed: allowed, Submitted: submitted, RequestPreview: preview.BodyPreview, ResponsePreview: responsePreview, Record: record, Findings: findings}, nil
}

// BuildTelegramSidecarReadiness builds a compact readiness report for the MTProto sidecar boundary.
func BuildTelegramSidecarReadiness(workspace Workspace, now time.Time) TelegramSidecarReadinessReport {
	workspace.ensure()
	active := activeTelegramBridgePolicies(workspace.TelegramBridgePolicies)
	urlConfigured := strings.TrimSpace(os.Getenv("MANAX_TELEGRAM_MTPROTO_BRIDGE_URL")) != ""
	gateEnabled := os.Getenv(TelegramSidecarExecutionGateEnv) == TelegramSidecarExecutionGateValue
	findings := make([]Finding, 0, 4)
	if active == 0 {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_policy_missing", Message: "At least one active per-user Telegram bridge policy is required."})
	}
	if !urlConfigured {
		findings = append(findings, Finding{Severity: "warning", Code: "telegram_sidecar_url_missing", Message: "MANAX_TELEGRAM_MTPROTO_BRIDGE_URL is not configured."})
	}
	if !gateEnabled {
		findings = append(findings, Finding{Severity: "info", Code: "telegram_sidecar_live_gate_disabled", Message: "Live sidecar execution remains disabled until MANAX_TELEGRAM_SIDECAR_EXECUTION=enabled."})
	}
	return TelegramSidecarReadinessReport{GeneratedAt: now, ActivePolicies: active, SidecarURLConfigured: urlConfigured, ExecutionGateEnabled: gateEnabled, RecentExecutions: len(workspace.TelegramSidecarExecutions), Ready: active > 0 && urlConfigured, Findings: findings}
}

// BuildTelegramSidecarReadiness builds the readiness report from the current store snapshot.
func (s *Store) BuildTelegramSidecarReadiness() (TelegramSidecarReadinessReport, error) {
	if s == nil {
		return TelegramSidecarReadinessReport{}, errors.New("communication store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return TelegramSidecarReadinessReport{}, err
	}
	return BuildTelegramSidecarReadiness(workspace, time.Now().UTC()), nil
}

func (s *Store) persistTelegramSidecarExecution(record TelegramSidecarExecutionRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.TelegramSidecarExecutions = append([]TelegramSidecarExecutionRecord{record}, workspace.TelegramSidecarExecutions...)
	if len(workspace.TelegramSidecarExecutions) > s.maxRecords {
		workspace.TelegramSidecarExecutions = workspace.TelegramSidecarExecutions[:s.maxRecords]
	}
	workspace.UpdatedAt = now
	return s.saveLocked(workspace)
}

func normalizeTelegramSidecarExecutionRequest(request TelegramSidecarExecutionRequest) TelegramSidecarExecutionRequest {
	request.PolicyID = bounded(request.PolicyID, 160)
	request.Operation = strings.ToLower(strings.TrimSpace(request.Operation))
	request.TargetHandle = bounded(strings.TrimSpace(request.TargetHandle), 220)
	request.ConversationID = bounded(request.ConversationID, 180)
	request.Query = redactSensitiveText(request.Query, 500)
	request.Body = redactSensitiveText(request.Body, 6000)
	request.UserCommand = redactSensitiveText(request.UserCommand, 500)
	request.GrantedScopes = normalizeListLower(request.GrantedScopes)
	if request.MaxItems <= 0 || request.MaxItems > 100 {
		request.MaxItems = 25
	}
	return request
}

func findTelegramPolicy(policies []TelegramBridgePolicyRecord, id string) (TelegramBridgePolicyRecord, bool) {
	for _, policy := range policies {
		if policy.Status != "active" {
			continue
		}
		if id == "" || policy.ID == id {
			return policy, true
		}
	}
	return TelegramBridgePolicyRecord{}, false
}

func validateTelegramSidecarExecution(request TelegramSidecarExecutionRequest, policy TelegramBridgePolicyRecord, policyFound bool) []Finding {
	findings := make([]Finding, 0, 10)
	if request.Operation != OperationTelegramSend && request.Operation != OperationTelegramSearchPublic && request.Operation != OperationTelegramJoinPublic && request.Operation != OperationTelegramReadPublic {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_operation_invalid", Message: "Operation must be telegram_send, telegram_search_public, telegram_join_public, or telegram_read_public."})
	}
	if !policyFound {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_policy_missing", Message: "An active Telegram bridge policy is required."})
	} else if policy.SessionIsolationMode != TelegramSessionIsolationPerUser {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_session_isolation_invalid", Message: "Telegram sidecar policy must use per_user session isolation."})
	}
	if request.Operation != OperationTelegramSearchPublic && request.TargetHandle == "" {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_target_required", Message: "Target handle is required except for public search operations."})
	}
	if request.Operation == OperationTelegramSend && strings.TrimSpace(request.Body) == "" {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_body_required", Message: "Telegram send requires a message body."})
	}
	requiredScope := "comms." + request.Operation
	if !contains(request.GrantedScopes, requiredScope) {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_scope_missing", Message: "Granted scopes must include " + requiredScope + "."})
	}
	if !request.TermsAccepted || !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_confirmation_required", Message: "Telegram sidecar execution requires terms, confirmation, and SEND phrase."})
	}
	if rawSecretPattern.MatchString(request.Body) || rawSecretPattern.MatchString(request.Query) || rawSecretPattern.MatchString(request.UserCommand) {
		findings = append(findings, Finding{Severity: "blocker", Code: "telegram_sidecar_raw_secret_rejected", Message: "Telegram sidecar requests must not contain passwords, bearer tokens, API secrets, private keys, or seed phrases."})
	}
	return findings
}

func buildTelegramSidecarPreview(request TelegramSidecarExecutionRequest, policy TelegramBridgePolicyRecord) PreparedRequest {
	body, _ := json.Marshal(map[string]any{"operation": request.Operation, "target_handle": request.TargetHandle, "conversation_id": request.ConversationID, "query": request.Query, "body_preview": bounded(request.Body, 1000), "max_items": request.MaxItems, "policy_id": policy.ID, "flood_wait_mode": policy.FloodWaitMode, "session_isolation_mode": policy.SessionIsolationMode})
	return PreparedRequest{Method: http.MethodPost, URL: bounded(os.Getenv("MANAX_TELEGRAM_MTPROTO_BRIDGE_URL"), 300), Headers: map[string]string{"Authorization": "Bearer ***", "Content-Type": "application/json"}, BodyPreview: string(body), BodyDigestSHA256: digestStrings(string(body))}
}

func submitTelegramSidecar(ctx context.Context, client *http.Client, request PreparedRequest) (GatewayResponse, error) {
	if request.URL == "" {
		return GatewayResponse{}, errors.New("MANAX_TELEGRAM_MTPROTO_BRIDGE_URL is required")
	}
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, request.URL, strings.NewReader(request.BodyPreview))
	if err != nil {
		return GatewayResponse{}, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if token := os.Getenv("MANAX_TELEGRAM_MTPROTO_BRIDGE_TOKEN"); token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return GatewayResponse{}, err
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return GatewayResponse{StatusCode: response.StatusCode, HeaderPreview: redactHTTPHeaders(response.Header), BodyPreview: bounded(redactSensitiveText(string(body), 4000), 4000), BodyDigestSHA256: digestStrings(string(body))}, nil
}

func parseFloodWaitSeconds(body string) int {
	upper := strings.ToUpper(body)
	index := strings.Index(upper, "FLOOD_WAIT_")
	if index < 0 {
		return 0
	}
	start := index + len("FLOOD_WAIT_")
	end := start
	for end < len(upper) && upper[end] >= '0' && upper[end] <= '9' {
		end++
	}
	if end == start {
		return 0
	}
	seconds, _ := strconv.Atoi(upper[start:end])
	return seconds
}
