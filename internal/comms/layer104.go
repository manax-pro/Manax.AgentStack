package comms

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/smtp"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// CurrentWorkspaceVersion is the schema version for the communication archive workspace.
	CurrentWorkspaceVersion = 4
	// LiveExecutionGateEnv names the process-level kill switch required before outbound e-mail or Telegram bridge calls are sent.
	LiveExecutionGateEnv = "MANAX_COMMS_LIVE_EXECUTION"
	// LiveExecutionGateValue is the exact value accepted by the communication dispatch gate.
	LiveExecutionGateValue = "enabled"
	// ConfirmationPhrase is the exact final operator phrase required for non-dry-run communication dispatch.
	ConfirmationPhrase = "SEND"
)

const (
	// ChannelEmail identifies the SMTP or e-mail gateway communication channel.
	ChannelEmail = "email"
	// ChannelTelegram identifies the deployment-owned Telegram MTProto bridge communication channel.
	ChannelTelegram = "telegram"
)

const (
	// OperationEmailSend creates and optionally sends one outbound e-mail message.
	OperationEmailSend = "email_send"
	// OperationEmailReceive requests an inbound mail poll through a deployment-owned e-mail gateway.
	OperationEmailReceive = "email_receive"
	// OperationTelegramSend creates and optionally sends one Telegram message through the MTProto bridge.
	OperationTelegramSend = "telegram_send"
	// OperationTelegramSearchPublic searches public Telegram channels or groups through the MTProto bridge.
	OperationTelegramSearchPublic = "telegram_search_public"
	// OperationTelegramJoinPublic requests joining or subscribing to one public Telegram channel or group through the MTProto bridge.
	OperationTelegramJoinPublic = "telegram_join_public"
	// OperationTelegramReadPublic requests recent public channel or group messages through the MTProto bridge.
	OperationTelegramReadPublic = "telegram_read_public"
)

var (
	// rawSecretPattern detects accidental secret-bearing text before it can enter communication archives or bridge payloads.
	rawSecretPattern = regexp.MustCompile(`(?i)(seed|mnemonic|private[_ -]?key|secret[_ -]?phrase|api[_ -]?secret|password\s*[:=]|bearer\s+[a-z0-9._\-]{16,})`)
	// emailAddressPattern accepts conservative mailbox syntax for outbound recipient validation.
	emailAddressPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
)

// Store persists no-secret communication governance state, outbound dispatch evidence, inbound excerpts, and Telegram subscription metadata.
type Store struct {
	// path is the private JSON workspace file used by the communication control plane.
	path string
	// maxRecords caps archived message evidence to prevent unbounded growth from automation loops.
	maxRecords int
	// mu serializes load-modify-save operations on the communication workspace.
	mu sync.Mutex
}

// NewStore creates a communication store backed by a private JSON workspace file.
func NewStore(path string, maxRecords int) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("communication workspace path is required")
	}
	if maxRecords <= 0 {
		maxRecords = 5000
	}
	return &Store{path: path, maxRecords: maxRecords}, nil
}

// Path returns the private workspace path used by the communication store.
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// Workspace contains no-secret e-mail and Telegram message archives, subscriptions, and dispatch evidence.
type Workspace struct {
	// Version is the on-disk schema version.
	Version int `json:"version"`
	// CreatedAt is the first time this workspace was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the most recent workspace update time.
	UpdatedAt time.Time `json:"updated_at"`
	// Messages stores redacted inbound and outbound communication evidence.
	Messages []MessageRecord `json:"messages,omitempty"`
	// TelegramSubscriptions stores public Telegram channels and groups joined or tracked by the agent bridge.
	TelegramSubscriptions []TelegramSubscriptionRecord `json:"telegram_subscriptions,omitempty"`
	// Dispatches stores request/response evidence for outbound and bridge operations.
	Dispatches []DispatchRecord `json:"dispatches,omitempty"`
	// TelegramBridgePolicies stores MTProto sidecar rate-limit, flood-wait, session-isolation, and peer-safety controls.
	TelegramBridgePolicies []TelegramBridgePolicyRecord `json:"telegram_bridge_policies,omitempty"`
	// TelegramSidecarExecutions stores no-secret evidence for flood-wait-aware MTProto sidecar operations.
	TelegramSidecarExecutions []TelegramSidecarExecutionRecord `json:"telegram_sidecar_executions,omitempty"`
}

// Summary returns compact counters for status panels.
func (w Workspace) Summary() map[string]any {
	channels := make(map[string]int)
	operations := make(map[string]int)
	for _, message := range w.Messages {
		channels[message.Channel]++
	}
	for _, dispatch := range w.Dispatches {
		operations[dispatch.Operation]++
	}
	return map[string]any{"version": w.Version, "messages": len(w.Messages), "telegram_subscriptions": len(w.TelegramSubscriptions), "dispatches": len(w.Dispatches), "telegram_bridge_policies": len(w.TelegramBridgePolicies), "telegram_sidecar_executions": len(w.TelegramSidecarExecutions), "channels": channels, "operations": operations, "updated_at": w.UpdatedAt}
}

// MessageRecord stores one no-secret inbound or outbound communication archive row.
type MessageRecord struct {
	// ID is the stable local message archive identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the record was created.
	CreatedAt time.Time `json:"created_at"`
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Direction is outbound, inbound, or bridge_result.
	Direction string `json:"direction"`
	// Operation is the normalized communication operation that produced this row.
	Operation string `json:"operation"`
	// Status is draft, sent, received, skipped, failed, or rejected.
	Status string `json:"status"`
	// ConversationID links related e-mail or Telegram messages without exposing provider session secrets.
	ConversationID string `json:"conversation_id,omitempty"`
	// Counterparty is the recipient, sender, channel handle, group handle, or public peer identifier.
	Counterparty string `json:"counterparty,omitempty"`
	// SubjectPreview is a bounded redacted e-mail subject or Telegram topic preview.
	SubjectPreview string `json:"subject_preview,omitempty"`
	// BodyPreview is a bounded redacted message excerpt.
	BodyPreview string `json:"body_preview,omitempty"`
	// BodyDigestSHA256 fingerprints the full redacted body text used by this record.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
	// ProviderMessageID stores a provider-visible message id or bridge id when one was returned.
	ProviderMessageID string `json:"provider_message_id,omitempty"`
	// UserCommandDigestSHA256 fingerprints the redacted instruction that caused the communication.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// UserCommandPreview stores a bounded redacted operator instruction excerpt for drill-down.
	UserCommandPreview string `json:"user_command_preview,omitempty"`
	// Findings lists policy and execution observations associated with the message.
	Findings []Finding `json:"findings,omitempty"`
}

// TelegramSubscriptionRecord stores one public Telegram channel or group tracked by the agent bridge.
type TelegramSubscriptionRecord struct {
	// ID is the stable local subscription identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the row was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the row was last updated.
	UpdatedAt time.Time `json:"updated_at"`
	// Kind is channel, group, supergroup, or user.
	Kind string `json:"kind"`
	// Handle is the public username, invite-safe public handle, or bridge-visible peer id.
	Handle string `json:"handle"`
	// TitlePreview is a bounded redacted public title preview.
	TitlePreview string `json:"title_preview,omitempty"`
	// Status is tracked, joined, disabled, failed, or review_required.
	Status string `json:"status"`
	// JoinedByDispatchID identifies the dispatch that requested join or subscription.
	JoinedByDispatchID string `json:"joined_by_dispatch_id,omitempty"`
	// Notes stores bounded operator context without credentials or private invitation material.
	Notes string `json:"notes,omitempty"`
}

// DispatchRecord stores no-secret request and response evidence for one communication operation.
type DispatchRecord struct {
	// ID is the stable local dispatch identifier.
	ID string `json:"id"`
	// CreatedAt is the UTC time when this dispatch was prepared.
	CreatedAt time.Time `json:"created_at"`
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Operation is the normalized communication operation.
	Operation string `json:"operation"`
	// DryRun reports whether no provider call was attempted.
	DryRun bool `json:"dry_run"`
	// Submitted reports whether SMTP or a bridge HTTP call was attempted.
	Submitted bool `json:"submitted"`
	// RequestDigestSHA256 fingerprints the redacted prepared request preview.
	RequestDigestSHA256 string `json:"request_digest_sha256"`
	// ResponseDigestSHA256 fingerprints the redacted provider or bridge response when available.
	ResponseDigestSHA256 string `json:"response_digest_sha256,omitempty"`
	// HTTPStatusCode stores the bridge HTTP status code when the operation used an HTTP bridge.
	HTTPStatusCode int `json:"http_status_code,omitempty"`
	// UserCommandDigestSHA256 fingerprints the redacted instruction that caused this dispatch.
	UserCommandDigestSHA256 string `json:"user_command_digest_sha256,omitempty"`
	// Findings lists policy and execution findings.
	Findings []Finding `json:"findings,omitempty"`
}

// Finding describes one blocker, warning, or informational note for a communication operation.
type Finding struct {
	// Severity is blocker, warning, or info.
	Severity string `json:"severity"`
	// Code is a stable machine-readable finding identifier.
	Code string `json:"code"`
	// Message is the operator-facing explanation.
	Message string `json:"message"`
}

// EnvVariable documents one environment variable consumed by a communication gateway.
type EnvVariable struct {
	// Name is the exact environment variable name.
	Name string `json:"name"`
	// Secret reports whether the variable contains secret material.
	Secret bool `json:"secret"`
	// Purpose explains how the gateway uses the variable.
	Purpose string `json:"purpose"`
	// ExampleReference is the no-secret env: reference form used in deployment notes.
	ExampleReference string `json:"example_reference"`
}

// GatewayManifest describes one communication gateway and the secrets it expects from deployment-owned env or vault state.
type GatewayManifest struct {
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Gateway is smtp, email_bridge, or telegram_mtproto_bridge.
	Gateway string `json:"gateway"`
	// Operations lists operations implemented by the gateway.
	Operations []string `json:"operations"`
	// RequiredEnv lists required variables for live submission.
	RequiredEnv []EnvVariable `json:"required_env"`
	// OptionalEnv lists optional variables used for bridge endpoints, sender identity, and tuning.
	OptionalEnv []EnvVariable `json:"optional_env,omitempty"`
	// SafetyNotes summarizes non-negotiable local control-plane boundaries.
	SafetyNotes []string `json:"safety_notes"`
}

// DispatchRequest asks Manax to prepare, archive, and optionally submit an e-mail or Telegram operation.
type DispatchRequest struct {
	// Channel selects email or telegram.
	Channel string `json:"channel"`
	// Operation selects email_send, email_receive, telegram_send, telegram_search_public, telegram_join_public, or telegram_read_public.
	Operation string `json:"operation"`
	// To contains one e-mail recipient or Telegram peer handle for send operations.
	To string `json:"to,omitempty"`
	// CC contains comma-separated e-mail CC recipients.
	CC string `json:"cc,omitempty"`
	// Subject contains the e-mail subject or Telegram topic summary.
	Subject string `json:"subject,omitempty"`
	// Body contains the outbound message body or bridge query payload.
	Body string `json:"body,omitempty"`
	// Query contains a public Telegram search query or e-mail gateway search expression.
	Query string `json:"query,omitempty"`
	// TargetHandle contains a Telegram public channel, group, or user handle for search, join, read, or send.
	TargetHandle string `json:"target_handle,omitempty"`
	// ConversationID links the operation to a local e-mail thread or Telegram dialog.
	ConversationID string `json:"conversation_id,omitempty"`
	// MaxItems limits inbound poll or read operations.
	MaxItems int `json:"max_items,omitempty"`
	// UserCommand stores the redacted instruction that caused the operation.
	UserCommand string `json:"user_command,omitempty"`
	// GrantedScopes lists explicit local communication scopes accepted by the operator.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// TermsAccepted records explicit acceptance of provider terms, account authorization, anti-spam policy, and audit archiving.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records final operator confirmation.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal SEND before non-dry-run dispatch.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun builds a preview without SMTP or bridge submission.
	DryRun bool `json:"dry_run"`
	// SubmitNetwork requests actual SMTP or bridge submission when DryRun is false and the global environment gate is enabled.
	SubmitNetwork bool `json:"submit_network"`
	// Actor identifies the UI, CLI, importer, or agent subsystem that created the operation.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded no-secret operator rationale.
	Note string `json:"note,omitempty"`
}

// PreparedRequest stores a redacted preview of the SMTP or bridge request.
type PreparedRequest struct {
	// Method is SMTP_SEND or an HTTP method.
	Method string `json:"method"`
	// URL is the bridge endpoint or SMTP host reference with secrets removed.
	URL string `json:"url"`
	// Headers contains redacted bridge headers when the gateway uses HTTP.
	Headers map[string]string `json:"headers,omitempty"`
	// BodyPreview is a bounded redacted request excerpt.
	BodyPreview string `json:"body_preview,omitempty"`
	// BodyDigestSHA256 fingerprints the full redacted request body.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
}

// GatewayResponse stores a bounded redacted SMTP or bridge response summary.
type GatewayResponse struct {
	// StatusCode is the HTTP status for bridge calls or 250 for successful SMTP sends.
	StatusCode int `json:"status_code"`
	// HeaderPreview stores non-secret response headers for bridge calls.
	HeaderPreview map[string]string `json:"header_preview,omitempty"`
	// BodyPreview contains a bounded provider response excerpt with secrets removed.
	BodyPreview string `json:"body_preview,omitempty"`
	// BodyDigestSHA256 fingerprints the response body preview.
	BodyDigestSHA256 string `json:"body_digest_sha256,omitempty"`
}

// DispatchResult returns local policy evaluation, prepared request preview, optional response, and durable archive rows.
type DispatchResult struct {
	// GeneratedAt is the UTC time when the operation was evaluated.
	GeneratedAt time.Time `json:"generated_at"`
	// Allowed reports whether local policy allowed submission.
	Allowed bool `json:"allowed"`
	// Submitted reports whether SMTP or an HTTP bridge call was attempted.
	Submitted bool `json:"submitted"`
	// DryRun reports whether no provider call was attempted.
	DryRun bool `json:"dry_run"`
	// Channel is email or telegram.
	Channel string `json:"channel"`
	// Operation is the normalized communication operation.
	Operation string `json:"operation"`
	// RequiredEnvironment describes the gateway selected for this operation.
	RequiredEnvironment GatewayManifest `json:"required_environment"`
	// PreparedRequest stores a redacted request preview.
	PreparedRequest PreparedRequest `json:"prepared_request"`
	// Response stores the redacted SMTP or bridge response when a call was attempted.
	Response *GatewayResponse `json:"response,omitempty"`
	// Message stores the archived message row created by the operation.
	Message *MessageRecord `json:"message,omitempty"`
	// Subscription stores the Telegram subscription row created by a join operation.
	Subscription *TelegramSubscriptionRecord `json:"subscription,omitempty"`
	// Record stores the dispatch archive row.
	Record DispatchRecord `json:"record"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []Finding `json:"findings"`
	// Explanation summarizes the local safety and audit boundary.
	Explanation string `json:"explanation"`
}

// GatewayManifests returns deterministic no-secret gateway environment documentation for the WebUI.
func GatewayManifests() []GatewayManifest {
	manifests := []GatewayManifest{
		{Channel: ChannelEmail, Gateway: "smtp", Operations: []string{OperationEmailSend}, RequiredEnv: []EnvVariable{{Name: "MANAX_SMTP_HOST", Secret: false, Purpose: "SMTP host used for outbound e-mail.", ExampleReference: "env:MANAX_SMTP_HOST"}, {Name: "MANAX_SMTP_PORT", Secret: false, Purpose: "SMTP port, usually 587 for STARTTLS-capable submission.", ExampleReference: "env:MANAX_SMTP_PORT"}, {Name: "MANAX_SMTP_USERNAME", Secret: true, Purpose: "SMTP username.", ExampleReference: "env:MANAX_SMTP_USERNAME"}, {Name: "MANAX_SMTP_PASSWORD", Secret: true, Purpose: "SMTP password or app password.", ExampleReference: "env:MANAX_SMTP_PASSWORD"}, {Name: "MANAX_SMTP_FROM", Secret: false, Purpose: "Authorized sender mailbox.", ExampleReference: "env:MANAX_SMTP_FROM"}}, SafetyNotes: []string{"Archives a redacted body digest and preview for every send attempt.", "Does not accept raw SMTP credentials from browser JSON."}},
		{Channel: ChannelEmail, Gateway: "email_bridge", Operations: []string{OperationEmailReceive}, RequiredEnv: []EnvVariable{{Name: "MANAX_EMAIL_GATEWAY_URL", Secret: false, Purpose: "Deployment-owned inbound e-mail gateway endpoint.", ExampleReference: "env:MANAX_EMAIL_GATEWAY_URL"}}, OptionalEnv: []EnvVariable{{Name: "MANAX_EMAIL_GATEWAY_TOKEN", Secret: true, Purpose: "Optional bearer token for the inbound e-mail gateway.", ExampleReference: "env:MANAX_EMAIL_GATEWAY_TOKEN"}}, SafetyNotes: []string{"Inbound IMAP/OAuth/provider-specific mailbox access is kept in a deployment-owned gateway.", "Bridge responses are bounded, redacted, and archived only as excerpts."}},
		{Channel: ChannelTelegram, Gateway: "telegram_mtproto_bridge", Operations: []string{OperationTelegramSend, OperationTelegramSearchPublic, OperationTelegramJoinPublic, OperationTelegramReadPublic}, RequiredEnv: []EnvVariable{{Name: "MANAX_TELEGRAM_MTPROTO_BRIDGE_URL", Secret: false, Purpose: "Deployment-owned Telegram MTProto bridge endpoint.", ExampleReference: "env:MANAX_TELEGRAM_MTPROTO_BRIDGE_URL"}, {Name: "MANAX_TELEGRAM_MTPROTO_BRIDGE_TOKEN", Secret: true, Purpose: "Bearer token used by Manax to call the MTProto bridge.", ExampleReference: "env:MANAX_TELEGRAM_MTPROTO_BRIDGE_TOKEN"}}, OptionalEnv: []EnvVariable{{Name: "TELEGRAM_API_ID", Secret: true, Purpose: "Telegram API id owned by the bridge deployment.", ExampleReference: "env:TELEGRAM_API_ID"}, {Name: "TELEGRAM_API_HASH", Secret: true, Purpose: "Telegram API hash owned by the bridge deployment.", ExampleReference: "env:TELEGRAM_API_HASH"}, {Name: "TELEGRAM_SESSION_FILE", Secret: true, Purpose: "Bridge-local Telegram user session file path.", ExampleReference: "env:TELEGRAM_SESSION_FILE"}}, SafetyNotes: []string{"MTProto user sessions stay in the bridge process, not in the Manax workspace.", "Search, join, read, and send operations require explicit scopes and audit archiving."}},
	}
	sort.SliceStable(manifests, func(i int, j int) bool {
		if manifests[i].Channel == manifests[j].Channel {
			return manifests[i].Gateway < manifests[j].Gateway
		}
		return manifests[i].Channel < manifests[j].Channel
	})
	return manifests
}

// Snapshot loads and returns the current communication workspace.
func (s *Store) Snapshot() (Workspace, error) {
	if s == nil {
		return Workspace{}, errors.New("communication store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// Dispatch validates, previews, optionally submits, and archives an e-mail or Telegram operation.
func (s *Store) Dispatch(ctx context.Context, request DispatchRequest, client *http.Client) (DispatchResult, error) {
	if s == nil {
		return DispatchResult{}, errors.New("communication store is disabled")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := time.Now().UTC()
	request = normalizeDispatchRequest(request)
	manifest, manifestFound := findManifest(request.Channel, request.Operation)
	findings := validateDispatchRequest(request, manifest, manifestFound)
	prepared, preparedFindings := prepareRequest(ctx, request)
	findings = append(findings, preparedFindings...)
	allowed := !hasBlocker(findings)
	submitted := false
	var response *GatewayResponse
	if allowed && request.SubmitNetwork && !request.DryRun {
		if client == nil {
			client = &http.Client{Timeout: 20 * time.Second}
		}
		res, err := submitPrepared(ctx, client, request, prepared)
		if err != nil {
			findings = append(findings, Finding{Severity: "blocker", Code: "communication_submit_failed", Message: bounded(err.Error(), 240)})
			allowed = false
		} else {
			response = &res
			submitted = true
			if res.StatusCode < 200 || res.StatusCode > 299 {
				findings = append(findings, Finding{Severity: "blocker", Code: "communication_provider_rejected", Message: "Communication gateway returned non-success status " + strconv.Itoa(res.StatusCode) + "."})
				allowed = false
			}
		}
	}
	message := buildMessageRecord(request, response, findings, now, submitted)
	var subscription *TelegramSubscriptionRecord
	if request.Operation == OperationTelegramJoinPublic {
		row := buildTelegramSubscription(request, now, message.ID)
		subscription = &row
	}
	record := buildDispatchRecord(request, prepared, response, findings, now, submitted)
	if err := s.persistDispatch(message, subscription, record, now); err != nil {
		return DispatchResult{}, err
	}
	explanation := "Communication dispatch is gated by env/vault credentials, explicit local scopes, SEND confirmation, global MANAX_COMMS_LIVE_EXECUTION=enabled, and durable redacted archiving. SMTP credentials, Telegram MTProto session files, tokens, user passwords, and private mailbox contents are not accepted in WebUI JSON."
	return DispatchResult{GeneratedAt: now, Allowed: allowed, Submitted: submitted, DryRun: request.DryRun, Channel: request.Channel, Operation: request.Operation, RequiredEnvironment: manifest, PreparedRequest: prepared, Response: response, Message: &message, Subscription: subscription, Record: record, Findings: findings, Explanation: explanation}, nil
}

func (s *Store) persistDispatch(message MessageRecord, subscription *TelegramSubscriptionRecord, record DispatchRecord, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return err
	}
	workspace.ensure()
	workspace.Messages = append([]MessageRecord{message}, workspace.Messages...)
	workspace.Dispatches = append([]DispatchRecord{record}, workspace.Dispatches...)
	if subscription != nil {
		workspace.TelegramSubscriptions = upsertTelegramSubscription(workspace.TelegramSubscriptions, *subscription)
	}
	if len(workspace.Messages) > s.maxRecords {
		workspace.Messages = workspace.Messages[:s.maxRecords]
	}
	if len(workspace.Dispatches) > s.maxRecords {
		workspace.Dispatches = workspace.Dispatches[:s.maxRecords]
	}
	if len(workspace.TelegramSubscriptions) > s.maxRecords {
		workspace.TelegramSubscriptions = workspace.TelegramSubscriptions[:s.maxRecords]
	}
	if len(workspace.TelegramBridgePolicies) > s.maxRecords {
		workspace.TelegramBridgePolicies = workspace.TelegramBridgePolicies[:s.maxRecords]
	}
	if len(workspace.TelegramSidecarExecutions) > s.maxRecords {
		workspace.TelegramSidecarExecutions = workspace.TelegramSidecarExecutions[:s.maxRecords]
	}
	workspace.UpdatedAt = now
	return s.saveLocked(workspace)
}

func (s *Store) loadLocked() (Workspace, error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return Workspace{}, err
	}
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		now := time.Now().UTC()
		workspace := Workspace{Version: CurrentWorkspaceVersion, CreatedAt: now, UpdatedAt: now}
		return workspace, s.saveLocked(workspace)
	}
	if err != nil {
		return Workspace{}, err
	}
	var workspace Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return Workspace{}, err
	}
	workspace.ensure()
	return workspace, nil
}

func (s *Store) saveLocked(workspace Workspace) error {
	workspace.ensure()
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

func (w *Workspace) ensure() {
	now := time.Now().UTC()
	if w.Version == 0 {
		w.Version = CurrentWorkspaceVersion
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = now
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = w.CreatedAt
	}
	if w.Version < CurrentWorkspaceVersion {
		w.Version = CurrentWorkspaceVersion
	}
}

func normalizeDispatchRequest(request DispatchRequest) DispatchRequest {
	request.Channel = strings.ToLower(strings.TrimSpace(request.Channel))
	request.Operation = strings.ToLower(strings.TrimSpace(request.Operation))
	request.To = bounded(request.To, 400)
	request.CC = bounded(request.CC, 400)
	request.Subject = redactSensitiveText(request.Subject, 300)
	request.Body = redactSensitiveText(request.Body, 6000)
	request.Query = redactSensitiveText(request.Query, 500)
	request.TargetHandle = strings.TrimSpace(bounded(request.TargetHandle, 220))
	request.ConversationID = bounded(request.ConversationID, 180)
	if request.MaxItems <= 0 || request.MaxItems > 100 {
		request.MaxItems = 25
	}
	request.UserCommand = redactSensitiveText(request.UserCommand, 700)
	request.GrantedScopes = normalizeListLower(request.GrantedScopes)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	request.Actor = bounded(request.Actor, 120)
	request.Note = redactSensitiveText(request.Note, 500)
	if request.Channel == "" {
		switch {
		case strings.HasPrefix(request.Operation, "email_"):
			request.Channel = ChannelEmail
		case strings.HasPrefix(request.Operation, "telegram_"):
			request.Channel = ChannelTelegram
		}
	}
	return request
}

func validateDispatchRequest(request DispatchRequest, manifest GatewayManifest, manifestFound bool) []Finding {
	findings := make([]Finding, 0, 12)
	if !manifestFound {
		findings = append(findings, Finding{Severity: "blocker", Code: "gateway_manifest_missing", Message: "No communication gateway manifest matches the requested channel and operation."})
	}
	if request.Channel != ChannelEmail && request.Channel != ChannelTelegram {
		findings = append(findings, Finding{Severity: "blocker", Code: "channel_invalid", Message: "Communication channel must be email or telegram."})
	}
	if !contains(operationSet(), request.Operation) {
		findings = append(findings, Finding{Severity: "blocker", Code: "operation_invalid", Message: "Unsupported communication operation."})
	}
	if rawSecretPattern.MatchString(request.Subject + "\n" + request.Body + "\n" + request.Query + "\n" + request.UserCommand + "\n" + request.Note) {
		findings = append(findings, Finding{Severity: "blocker", Code: "raw_secret_text_rejected", Message: "Communication metadata must not contain passwords, API secrets, seed phrases, private keys, or bearer tokens."})
	}
	switch request.Operation {
	case OperationEmailSend:
		if request.To == "" || !validRecipientList(request.To, 10) {
			findings = append(findings, Finding{Severity: "blocker", Code: "email_recipients_invalid", Message: "Outbound e-mail requires 1-10 syntactically valid recipients."})
		}
		if request.Subject == "" || request.Body == "" {
			findings = append(findings, Finding{Severity: "blocker", Code: "email_content_required", Message: "Outbound e-mail requires subject and body."})
		}
	case OperationTelegramSend:
		if firstNonEmpty(request.TargetHandle, request.To, request.ConversationID) == "" {
			findings = append(findings, Finding{Severity: "blocker", Code: "telegram_peer_required", Message: "Telegram send requires a target handle, peer id, or conversation id."})
		}
		if request.Body == "" {
			findings = append(findings, Finding{Severity: "blocker", Code: "telegram_body_required", Message: "Telegram send requires a message body."})
		}
	case OperationTelegramSearchPublic:
		if request.Query == "" {
			findings = append(findings, Finding{Severity: "blocker", Code: "telegram_query_required", Message: "Telegram public search requires a query."})
		}
	case OperationTelegramJoinPublic, OperationTelegramReadPublic:
		if request.TargetHandle == "" {
			findings = append(findings, Finding{Severity: "blocker", Code: "telegram_target_required", Message: "Telegram join/read requires a public target handle."})
		}
	}
	if request.SubmitNetwork && request.DryRun {
		findings = append(findings, Finding{Severity: "blocker", Code: "submit_conflicts_with_dry_run", Message: "submit_network=true cannot be combined with dry_run=true."})
	}
	if !request.DryRun {
		if !request.TermsAccepted {
			findings = append(findings, Finding{Severity: "blocker", Code: "terms_not_accepted", Message: "Communication dispatch requires explicit acceptance of provider terms, account authorization, anti-spam policy, and audit archiving."})
		}
		if !request.Confirmed || request.ConfirmationPhrase != ConfirmationPhrase {
			findings = append(findings, Finding{Severity: "blocker", Code: "confirmation_required", Message: "Communication dispatch requires confirmation and SEND."})
		}
		for _, scope := range requiredScopes(request.Operation) {
			if !contains(request.GrantedScopes, scope) {
				findings = append(findings, Finding{Severity: "blocker", Code: "scope_missing", Message: "Missing required scope: " + scope})
			}
		}
	}
	if request.SubmitNetwork && !request.DryRun {
		if os.Getenv(LiveExecutionGateEnv) != LiveExecutionGateValue {
			findings = append(findings, Finding{Severity: "blocker", Code: "global_comms_execution_disabled", Message: "Set MANAX_COMMS_LIVE_EXECUTION=enabled only in the target deployment to permit SMTP or Telegram bridge submission."})
		}
		for _, item := range manifest.RequiredEnv {
			if strings.TrimSpace(os.Getenv(item.Name)) == "" {
				findings = append(findings, Finding{Severity: "blocker", Code: "required_env_missing", Message: "Missing required environment variable: " + item.Name})
			}
		}
	}
	return findings
}

func prepareRequest(ctx context.Context, request DispatchRequest) (PreparedRequest, []Finding) {
	switch request.Operation {
	case OperationEmailSend:
		return prepareSMTPRequest(request), nil
	case OperationEmailReceive:
		return prepareBridgeRequest(ctx, request, "MANAX_EMAIL_GATEWAY_URL", "MANAX_EMAIL_GATEWAY_TOKEN")
	case OperationTelegramSend, OperationTelegramSearchPublic, OperationTelegramJoinPublic, OperationTelegramReadPublic:
		return prepareBridgeRequest(ctx, request, "MANAX_TELEGRAM_MTPROTO_BRIDGE_URL", "MANAX_TELEGRAM_MTPROTO_BRIDGE_TOKEN")
	default:
		return PreparedRequest{}, []Finding{{Severity: "blocker", Code: "prepare_operation_unsupported", Message: "No communication request builder exists for the requested operation."}}
	}
}

func prepareSMTPRequest(request DispatchRequest) PreparedRequest {
	host := strings.TrimSpace(os.Getenv("MANAX_SMTP_HOST"))
	port := strings.TrimSpace(os.Getenv("MANAX_SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	if host == "" {
		host = "env:MANAX_SMTP_HOST"
	}
	body := buildSMTPMessage(request, strings.TrimSpace(os.Getenv("MANAX_SMTP_FROM")))
	return PreparedRequest{Method: "SMTP_SEND", URL: host + ":" + port, BodyPreview: redactSensitiveText(body, 1200), BodyDigestSHA256: digestStrings(body)}
}

func prepareBridgeRequest(ctx context.Context, request DispatchRequest, urlEnv string, tokenEnv string) (PreparedRequest, []Finding) {
	_ = ctx
	endpoint := strings.TrimSpace(os.Getenv(urlEnv))
	if endpoint == "" {
		endpoint = "env:" + urlEnv
	}
	payload := map[string]any{"channel": request.Channel, "operation": request.Operation, "to": request.To, "cc": request.CC, "subject": request.Subject, "body": request.Body, "query": request.Query, "target_handle": request.TargetHandle, "conversation_id": request.ConversationID, "max_items": request.MaxItems, "actor": request.Actor, "note": request.Note}
	data, _ := json.Marshal(payload)
	headers := map[string]string{"Content-Type": "application/json", "Authorization": "Bearer env:" + tokenEnv}
	if token := strings.TrimSpace(os.Getenv(tokenEnv)); token != "" {
		headers["Authorization"] = "Bearer " + token
	}
	findings := make([]Finding, 0, 1)
	if _, err := url.ParseRequestURI(endpoint); err != nil {
		findings = append(findings, Finding{Severity: "blocker", Code: "bridge_endpoint_invalid", Message: "Bridge endpoint is not a valid URL or is only an env reference preview."})
	}
	return PreparedRequest{Method: http.MethodPost, URL: endpoint, Headers: redactStringMap(headers), BodyPreview: redactSensitiveText(string(data), 1200), BodyDigestSHA256: digestStrings(string(data))}, findings
}

func submitPrepared(ctx context.Context, client *http.Client, request DispatchRequest, prepared PreparedRequest) (GatewayResponse, error) {
	if request.Operation == OperationEmailSend {
		return submitSMTP(request)
	}
	payload := map[string]any{"channel": request.Channel, "operation": request.Operation, "to": request.To, "cc": request.CC, "subject": request.Subject, "body": request.Body, "query": request.Query, "target_handle": request.TargetHandle, "conversation_id": request.ConversationID, "max_items": request.MaxItems, "actor": request.Actor, "note": request.Note}
	data, _ := json.Marshal(payload)
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, prepared.URL, bytes.NewReader(data))
	if err != nil {
		return GatewayResponse{}, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if request.Channel == ChannelTelegram {
		if token := strings.TrimSpace(os.Getenv("MANAX_TELEGRAM_MTPROTO_BRIDGE_TOKEN")); token != "" {
			httpRequest.Header.Set("Authorization", "Bearer "+token)
		}
	} else if token := strings.TrimSpace(os.Getenv("MANAX_EMAIL_GATEWAY_TOKEN")); token != "" {
		httpRequest.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(httpRequest)
	if err != nil {
		return GatewayResponse{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return GatewayResponse{}, err
	}
	return GatewayResponse{StatusCode: response.StatusCode, HeaderPreview: redactHTTPHeaders(response.Header), BodyPreview: redactSensitiveText(string(body), 1600), BodyDigestSHA256: digestStrings(string(body))}, nil
}

func submitSMTP(request DispatchRequest) (GatewayResponse, error) {
	host := strings.TrimSpace(os.Getenv("MANAX_SMTP_HOST"))
	port := strings.TrimSpace(os.Getenv("MANAX_SMTP_PORT"))
	if port == "" {
		port = "587"
	}
	from := strings.TrimSpace(os.Getenv("MANAX_SMTP_FROM"))
	username := strings.TrimSpace(os.Getenv("MANAX_SMTP_USERNAME"))
	password := os.Getenv("MANAX_SMTP_PASSWORD")
	if host == "" || from == "" || username == "" || password == "" {
		return GatewayResponse{}, errors.New("SMTP host, sender, username, and password must be configured in environment variables")
	}
	recipients := splitRecipients(request.To + "," + request.CC)
	auth := smtp.PlainAuth("", username, password, host)
	message := []byte(buildSMTPMessage(request, from))
	if err := smtp.SendMail(host+":"+port, auth, from, recipients, message); err != nil {
		return GatewayResponse{}, err
	}
	return GatewayResponse{StatusCode: 250, BodyPreview: "SMTP send accepted by local SMTP client.", BodyDigestSHA256: digestStrings("smtp_accepted", request.To, request.Subject)}, nil
}

func buildSMTPMessage(request DispatchRequest, from string) string {
	if from == "" {
		from = "env:MANAX_SMTP_FROM"
	}
	var builder strings.Builder
	builder.WriteString("From: " + from + "\r\n")
	builder.WriteString("To: " + request.To + "\r\n")
	if request.CC != "" {
		builder.WriteString("Cc: " + request.CC + "\r\n")
	}
	builder.WriteString("Subject: " + sanitizeHeader(request.Subject) + "\r\n")
	builder.WriteString("MIME-Version: 1.0\r\n")
	builder.WriteString("Content-Type: text/plain; charset=utf-8\r\n")
	builder.WriteString("X-Manax-Audit-Digest: " + digestStrings(request.UserCommand, request.Body) + "\r\n")
	builder.WriteString("\r\n")
	builder.WriteString(request.Body)
	return builder.String()
}

func buildMessageRecord(request DispatchRequest, response *GatewayResponse, findings []Finding, now time.Time, submitted bool) MessageRecord {
	status := "draft"
	if !request.DryRun && !hasBlocker(findings) {
		status = "skipped"
	}
	if submitted {
		status = "sent"
	}
	if hasBlocker(findings) {
		status = "rejected"
	}
	if request.Operation == OperationEmailReceive || request.Operation == OperationTelegramReadPublic || request.Operation == OperationTelegramSearchPublic {
		if submitted {
			status = "received"
		} else if request.DryRun {
			status = "draft"
		}
	}
	providerMessageID := ""
	if response != nil {
		providerMessageID = extractProviderMessageID(response.BodyPreview)
	}
	body := firstNonEmpty(request.Body, request.Query, request.TargetHandle, responsePreview(response))
	return MessageRecord{ID: stableID("comm_msg", request.Channel, request.Operation, request.To, request.TargetHandle, request.Subject, body, now.Format(time.RFC3339Nano)), CreatedAt: now, Channel: request.Channel, Direction: messageDirection(request.Operation), Operation: request.Operation, Status: status, ConversationID: request.ConversationID, Counterparty: firstNonEmpty(request.TargetHandle, request.To), SubjectPreview: bounded(request.Subject, 240), BodyPreview: bounded(redactSensitiveText(body, 1200), 1200), BodyDigestSHA256: digestStrings(body), ProviderMessageID: providerMessageID, UserCommandDigestSHA256: digestStrings(request.UserCommand), UserCommandPreview: bounded(request.UserCommand, 500), Findings: findings}
}

func buildTelegramSubscription(request DispatchRequest, now time.Time, dispatchID string) TelegramSubscriptionRecord {
	return TelegramSubscriptionRecord{ID: stableID("tg_sub", request.TargetHandle), CreatedAt: now, UpdatedAt: now, Kind: "channel_or_group", Handle: request.TargetHandle, TitlePreview: bounded(firstNonEmpty(request.Subject, request.TargetHandle), 240), Status: "joined", JoinedByDispatchID: dispatchID, Notes: bounded(request.Note, 500)}
}

func buildDispatchRecord(request DispatchRequest, prepared PreparedRequest, response *GatewayResponse, findings []Finding, now time.Time, submitted bool) DispatchRecord {
	previewData, _ := json.Marshal(prepared)
	responseDigest := ""
	status := 0
	if response != nil {
		responseDigest = response.BodyDigestSHA256
		status = response.StatusCode
	}
	return DispatchRecord{ID: stableID("comm_dispatch", request.Channel, request.Operation, string(previewData), now.Format(time.RFC3339Nano)), CreatedAt: now, Channel: request.Channel, Operation: request.Operation, DryRun: request.DryRun, Submitted: submitted, RequestDigestSHA256: digestStrings(string(previewData)), ResponseDigestSHA256: responseDigest, HTTPStatusCode: status, UserCommandDigestSHA256: digestStrings(request.UserCommand), Findings: findings}
}

func findManifest(channel string, operation string) (GatewayManifest, bool) {
	for _, manifest := range GatewayManifests() {
		if manifest.Channel == channel && contains(manifest.Operations, operation) {
			return manifest, true
		}
	}
	return GatewayManifest{}, false
}

func requiredScopes(operation string) []string {
	switch operation {
	case OperationEmailSend:
		return []string{"comms.email.send"}
	case OperationEmailReceive:
		return []string{"comms.email.receive"}
	case OperationTelegramSend:
		return []string{"comms.telegram.send"}
	case OperationTelegramSearchPublic:
		return []string{"comms.telegram.search_public"}
	case OperationTelegramJoinPublic:
		return []string{"comms.telegram.join_public"}
	case OperationTelegramReadPublic:
		return []string{"comms.telegram.read_public"}
	default:
		return []string{"comms.review"}
	}
}

func operationSet() []string {
	return []string{OperationEmailSend, OperationEmailReceive, OperationTelegramSend, OperationTelegramSearchPublic, OperationTelegramJoinPublic, OperationTelegramReadPublic}
}

func validRecipientList(value string, max int) bool {
	recipients := splitRecipients(value)
	if len(recipients) == 0 || len(recipients) > max {
		return false
	}
	for _, recipient := range recipients {
		if !emailAddressPattern.MatchString(recipient) {
			return false
		}
	}
	return true
}

func splitRecipients(value string) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '\n' || r == '\t' })
	result := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		lower := strings.ToLower(part)
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		result = append(result, part)
	}
	return result
}

func upsertTelegramSubscription(rows []TelegramSubscriptionRecord, row TelegramSubscriptionRecord) []TelegramSubscriptionRecord {
	for index := range rows {
		if strings.EqualFold(rows[index].Handle, row.Handle) {
			row.CreatedAt = rows[index].CreatedAt
			rows[index] = row
			return rows
		}
	}
	return append([]TelegramSubscriptionRecord{row}, rows...)
}

func messageDirection(operation string) string {
	switch operation {
	case OperationEmailReceive, OperationTelegramSearchPublic, OperationTelegramReadPublic:
		return "inbound"
	default:
		return "outbound"
	}
}

func extractProviderMessageID(body string) string {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(body), &parsed); err != nil {
		return ""
	}
	for _, key := range []string{"message_id", "id", "provider_message_id", "telegram_message_id"} {
		if value, ok := parsed[key]; ok {
			return bounded(fmt.Sprint(value), 180)
		}
	}
	return ""
}

func responsePreview(response *GatewayResponse) string {
	if response == nil {
		return ""
	}
	return response.BodyPreview
}

func redactHTTPHeaders(headers http.Header) map[string]string {
	result := make(map[string]string, len(headers))
	for key, values := range headers {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "cookie") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") {
			result[key] = "REDACTED"
			continue
		}
		result[key] = bounded(strings.Join(values, ","), 200)
	}
	return result
}

func redactStringMap(headers map[string]string) map[string]string {
	result := make(map[string]string, len(headers))
	for key, value := range headers {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "token") || strings.Contains(lower, "secret") || strings.Contains(lower, "password") {
			result[key] = "REDACTED"
			continue
		}
		result[key] = bounded(value, 200)
	}
	return result
}

func sanitizeHeader(value string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(value)
}

func hasBlocker(findings []Finding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

func contains(values []string, expected string) bool {
	expected = strings.ToLower(strings.TrimSpace(expected))
	for _, value := range values {
		if strings.ToLower(strings.TrimSpace(value)) == expected {
			return true
		}
	}
	return false
}

func normalizeListLower(values []string) []string {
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

func redactSensitiveText(value string, limit int) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = rawSecretPattern.ReplaceAllString(value, "REDACTED")
	return bounded(value, limit)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			return value
		}
	}
	return ""
}

func digestStrings(values ...string) string {
	h := sha256.New()
	for _, value := range values {
		_, _ = h.Write([]byte(strings.TrimSpace(value)))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func stableID(prefix string, values ...string) string {
	digest := digestStrings(values...)
	if len(digest) > 16 {
		digest = digest[:16]
	}
	return prefix + "_" + digest
}

func bounded(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}
