package people

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"
)

// ProviderActionAuditFieldDiff describes one operator-visible change between a raw provider-action request and the normalized payload.
type ProviderActionAuditFieldDiff struct {
	// Field is the payload or policy field being compared.
	Field string `json:"field"`
	// Requested is the bounded value supplied by the UI or API before normalization.
	Requested string `json:"requested,omitempty"`
	// Normalized is the bounded value that would be persisted or dispatched after policy processing.
	Normalized string `json:"normalized,omitempty"`
	// Changed reports whether normalization changed the visible value.
	Changed bool `json:"changed"`
	// Redacted reports whether Requested or Normalized has been privacy-redacted for audit display.
	Redacted bool `json:"redacted,omitempty"`
}

// ProviderActionAuditPreview is a non-secret visual review envelope shown before any provider-backed action is applied.
type ProviderActionAuditPreview struct {
	// GeneratedAt is the UTC time when the audit preview was built.
	GeneratedAt time.Time `json:"generated_at"`
	// RecordID identifies the people-memory record targeted by the action.
	RecordID string `json:"record_id,omitempty"`
	// DisplayName is the reviewed entity label when the target record exists.
	DisplayName string `json:"display_name,omitempty"`
	// Action is the normalized provider action kind.
	Action string `json:"action,omitempty"`
	// Provider is the normalized provider adapter.
	Provider string `json:"provider,omitempty"`
	// DryRun reports whether the current request is preview-only.
	DryRun bool `json:"dry_run"`
	// WillPersist reports whether the request can append an audit record to the people workspace.
	WillPersist bool `json:"will_persist"`
	// WillExternalDispatch reports whether the request can contact a deployment-owned external adapter.
	WillExternalDispatch bool `json:"will_external_dispatch"`
	// PayloadDigestSHA256 is a digest of the exact normalized payload object, used to compare preview and apply attempts.
	PayloadDigestSHA256 string `json:"payload_digest_sha256,omitempty"`
	// FieldDiffs lists visible request-to-payload differences for operator review.
	FieldDiffs []ProviderActionAuditFieldDiff `json:"field_diffs,omitempty"`
	// ConfirmationChecklist lists local gates that must pass before a non-dry-run action is accepted.
	ConfirmationChecklist []string `json:"confirmation_checklist"`
	// Blockers repeats blocker-level policy findings in a compact visual-review form.
	Blockers []string `json:"blockers,omitempty"`
	// Warnings repeats warning-level policy findings in a compact visual-review form.
	Warnings []string `json:"warnings,omitempty"`
	// Explanation states the execution boundary for provider-backed actions.
	Explanation string `json:"explanation"`
}

// ProviderActionDispatchUpdate records the result of an external provider-adapter dispatch without storing secrets.
type ProviderActionDispatchUpdate struct {
	// ActionID identifies the persisted provider action to update.
	ActionID string `json:"action_id"`
	// Status is skipped, sent, rejected, or failed.
	Status string `json:"status"`
	// StatusCode is the HTTP response code returned by a webhook adapter when available.
	StatusCode int `json:"status_code,omitempty"`
	// EndpointHost is the non-secret host portion of the adapter endpoint.
	EndpointHost string `json:"endpoint_host,omitempty"`
	// Error stores a bounded non-secret dispatch error message.
	Error string `json:"error,omitempty"`
}

// BuildProviderActionAuditPreview builds the visual audit envelope used by WebUI and API clients before execution.
func BuildProviderActionAuditPreview(workspace Workspace, request ProviderActionRequest, result ProviderActionResult) ProviderActionAuditPreview {
	workspace.ensure()
	record, found := findRecordByID(workspace.Records, request.RecordID)
	preview := ProviderActionAuditPreview{
		GeneratedAt:          result.GeneratedAt,
		RecordID:             strings.TrimSpace(request.RecordID),
		Action:               normalizeProviderAction(request.Action),
		Provider:             normalizeProviderAdapter(request.Provider),
		DryRun:               request.DryRun,
		WillPersist:          result.Allowed && !request.DryRun,
		WillExternalDispatch: result.Allowed && !request.DryRun && normalizeProviderAdapter(request.Provider) == ProviderAdapterWebhook,
		PayloadDigestSHA256:  providerPayloadDigest(result.Payload),
		ConfirmationChecklist: []string{
			"target record is verified",
			"recipient or date comes from verified local data or explicit reviewed input",
			"provider adapter is allowed for this action kind",
			"required scopes are granted for non-dry-run execution",
			"deployment terms are accepted for non-dry-run execution",
			"operator typed APPLY for non-dry-run execution",
		},
		Explanation: "Provider-action audit preview compares the operator request with the normalized provider payload before persistence or dispatch. It is not a provider-specific OAuth consent screen and does not store secrets.",
	}
	if found {
		preview.DisplayName = record.DisplayName
	}
	preview.FieldDiffs = []ProviderActionAuditFieldDiff{
		providerActionFieldDiff("recipient", request.Recipient, result.Payload.Recipient, true),
		providerActionFieldDiff("subject", request.Subject, result.Payload.Subject, false),
		providerActionFieldDiff("body", request.Body, result.Payload.Body, true),
		providerActionFieldDiff("date", request.Date, result.Payload.Date, false),
		providerActionFieldDiff("provider", request.Provider, result.Payload.Provider, false),
	}
	for _, finding := range result.Findings {
		switch finding.Severity {
		case "blocker":
			preview.Blockers = append(preview.Blockers, finding.Code+": "+finding.Message)
		case "warning":
			preview.Warnings = append(preview.Warnings, finding.Code+": "+finding.Message)
		}
	}
	return preview
}

// UpdateProviderActionDispatchStatus records the actual webhook dispatch status after the adapter call returns.
func (s *Store) UpdateProviderActionDispatchStatus(update ProviderActionDispatchUpdate) (ProviderActionRecord, error) {
	if s == nil {
		return ProviderActionRecord{}, errPeopleStoreDisabled()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ProviderActionRecord{}, err
	}
	workspace.ensure()
	id := strings.TrimSpace(update.ActionID)
	for index := range workspace.ProviderActions {
		if workspace.ProviderActions[index].ID != id {
			continue
		}
		now := time.Now().UTC()
		workspace.ProviderActions[index].UpdatedAt = now
		workspace.ProviderActions[index].DispatchedAt = now
		workspace.ProviderActions[index].DispatchStatus = normalizeDispatchStatus(update.Status)
		workspace.ProviderActions[index].DispatchStatusCode = update.StatusCode
		workspace.ProviderActions[index].DispatchEndpointHost = boundedText(update.EndpointHost, 160)
		workspace.ProviderActions[index].DispatchError = boundedText(update.Error, 400)
		if workspace.ProviderActions[index].DispatchStatus == "sent" {
			workspace.ProviderActions[index].Status = "sent"
		} else if workspace.ProviderActions[index].DispatchStatus == "failed" || workspace.ProviderActions[index].DispatchStatus == "rejected" {
			workspace.ProviderActions[index].Status = "failed"
		}
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ProviderActionRecord{}, err
		}
		return workspace.ProviderActions[index], nil
	}
	return ProviderActionRecord{}, errProviderActionNotFound(id)
}

// providerActionFieldDiff compares raw operator input with normalized provider output for visual review.
func providerActionFieldDiff(field string, requested string, normalized string, redact bool) ProviderActionAuditFieldDiff {
	requested = boundedText(strings.TrimSpace(requested), 180)
	normalized = boundedText(strings.TrimSpace(normalized), 180)
	if redact {
		requested = redactProviderAuditValue(requested)
		normalized = redactProviderAuditValue(normalized)
	}
	return ProviderActionAuditFieldDiff{Field: field, Requested: requested, Normalized: normalized, Changed: requested != normalized, Redacted: redact}
}

// providerPayloadDigest returns a stable digest over the normalized payload preview.
func providerPayloadDigest(payload ProviderActionPayload) string {
	data, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// redactProviderAuditValue keeps audit previews useful without exposing full message bodies or contact handles.
func redactProviderAuditValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if strings.Contains(value, "@") {
		parts := strings.SplitN(value, "@", 2)
		local := parts[0]
		if len(local) > 2 {
			local = local[:2] + "..."
		}
		return local + "@" + parts[1]
	}
	if len(value) <= 24 {
		return value
	}
	return value[:16] + "..." + value[len(value)-4:]
}

// normalizeDispatchStatus maps adapter-specific dispatch outcomes to stable provider-action history labels.
func normalizeDispatchStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "sent", "skipped", "rejected", "failed":
		return strings.ToLower(strings.TrimSpace(status))
	default:
		return "failed"
	}
}

// errPeopleStoreDisabled returns a consistent error without importing errors into every small layer file.
func errPeopleStoreDisabled() error {
	return errorsNew("people store is disabled")
}

// errProviderActionNotFound returns a stable not-found error for dispatch history updates.
func errProviderActionNotFound(id string) error {
	return errorsNew("provider action not found: " + id)
}

// errorsNew is a tiny indirection that keeps layer55 imports stable while returning ordinary errors.
func errorsNew(message string) error {
	return &peopleLayer55Error{message: message}
}

// peopleLayer55Error stores small static errors used by layer55 helpers.
type peopleLayer55Error struct {
	// message is the stable error text returned by Error.
	message string
}

// Error returns the stable layer55 error message.
func (e *peopleLayer55Error) Error() string {
	return e.message
}
