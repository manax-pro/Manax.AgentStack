package people

import (
	"errors"
	"fmt"
	"net/mail"
	"sort"
	"strings"
	"time"
)

const (
	// ManualFactActionAdd creates a verified manual ontology claim on a reviewed entity record.
	ManualFactActionAdd = "add"
	// ManualFactActionEdit replaces an existing ontology claim after the same validation gate used by claim adjudication.
	ManualFactActionEdit = "edit"
	// ManualFactActionDelete removes an ontology claim while preserving a verification-history tombstone.
	ManualFactActionDelete = "delete"

	// ProviderActionSendEmail prepares or executes a user-confirmed outbound email action through an approved provider adapter.
	ProviderActionSendEmail = "send_email"
	// ProviderActionSendMessage prepares or executes a user-confirmed messenger action through an approved provider adapter.
	ProviderActionSendMessage = "send_message"
	// ProviderActionCreateCalendarReminder prepares or executes a user-confirmed calendar reminder action through an approved provider adapter.
	ProviderActionCreateCalendarReminder = "create_calendar_reminder"

	// ProviderAdapterLocalOutbox records provider-ready payloads in the private people workspace without contacting an external service.
	ProviderAdapterLocalOutbox = "local_outbox"
	// ProviderAdapterMailto returns a mailto URL for the browser instead of transmitting the email from the server.
	ProviderAdapterMailto = "mailto"
	// ProviderAdapterICS returns an iCalendar payload for calendar import instead of writing to a remote calendar.
	ProviderAdapterICS = "ics"
	// ProviderAdapterWebhook sends the payload only to an explicitly configured HTTPS or loopback webhook adapter after confirmation.
	ProviderAdapterWebhook = "webhook"
)

var (
	// providerAllowedActions maps provider adapters to the action kinds they may carry after policy validation.
	providerAllowedActions = map[string]map[string]struct{}{
		ProviderAdapterLocalOutbox: {ProviderActionSendEmail: {}, ProviderActionSendMessage: {}, ProviderActionCreateCalendarReminder: {}},
		ProviderAdapterMailto:      {ProviderActionSendEmail: {}},
		ProviderAdapterICS:         {ProviderActionCreateCalendarReminder: {}},
		ProviderAdapterWebhook:     {ProviderActionSendEmail: {}, ProviderActionSendMessage: {}, ProviderActionCreateCalendarReminder: {}},
	}
	// actionRequiredScopes lists explicit local scopes required before any non-dry-run provider action is accepted.
	actionRequiredScopes = map[string][]string{
		ProviderActionSendEmail:              {"message.send"},
		ProviderActionSendMessage:            {"message.send"},
		ProviderActionCreateCalendarReminder: {"calendar.write"},
	}
)

// ManualOntologyFactRequest describes one operator-authored ontology fact add, edit, or delete operation.
type ManualOntologyFactRequest struct {
	// RecordID identifies the entity record whose manual ontology claim should be changed.
	RecordID string `json:"record_id"`
	// ClaimKey identifies the existing claim for edit and delete actions.
	ClaimKey string `json:"claim_key,omitempty"`
	// Action is add, edit, or delete.
	Action string `json:"action"`
	// Claim contains the new manual fact for add and edit actions.
	Claim OntologyClaim `json:"claim,omitempty"`
	// Actor identifies the local UI, CLI, or importer that requested the change.
	Actor string `json:"actor,omitempty"`
	// Note stores the operator explanation that appears in verification history.
	Note string `json:"note,omitempty"`
}

// ManualOntologyFactResult records the normalized result of one manual fact operation.
type ManualOntologyFactResult struct {
	// GeneratedAt is the UTC time when the operation completed.
	GeneratedAt time.Time `json:"generated_at"`
	// RecordID identifies the affected entity record.
	RecordID string `json:"record_id"`
	// Action is the normalized action applied by the store.
	Action string `json:"action"`
	// ClaimKey is the stable key of the affected claim after normalization.
	ClaimKey string `json:"claim_key,omitempty"`
	// Before is the previous claim for edit and delete operations.
	Before *OntologyClaim `json:"before,omitempty"`
	// After is the new claim for add and edit operations.
	After *OntologyClaim `json:"after,omitempty"`
	// Validation contains field-level validation for add and edit operations.
	Validation OntologyClaimValidationReport `json:"validation,omitempty"`
	// Record returns the updated entity record for immediate Web UI refresh.
	Record PersonRecord `json:"record"`
	// Explanation states the governance boundary of this manual fact operation.
	Explanation string `json:"explanation"`
}

// ProviderActionRequest describes a provider-backed action that must pass local policy gates before execution.
type ProviderActionRequest struct {
	// RecordID identifies the entity record that owns the contact, birthday, or social target.
	RecordID string `json:"record_id"`
	// Action is send_email, send_message, or create_calendar_reminder.
	Action string `json:"action"`
	// Provider is local_outbox, mailto, ics, or webhook.
	Provider string `json:"provider"`
	// Channel selects a contact channel such as email, telegram, whatsapp, signal, or calendar.
	Channel string `json:"channel,omitempty"`
	// Recipient optionally overrides the verified contact value when the caller already chose a target from the UI.
	Recipient string `json:"recipient,omitempty"`
	// Subject is used for email and calendar-summary payloads.
	Subject string `json:"subject,omitempty"`
	// Body is the bounded human-authored message body or calendar description.
	Body string `json:"body,omitempty"`
	// Date stores an ISO date for calendar reminder actions.
	Date string `json:"date,omitempty"`
	// Endpoint is the configured webhook URL when Provider is webhook.
	Endpoint string `json:"endpoint,omitempty"`
	// GrantedScopes lists the locally granted scopes attached to the selected auth reference.
	GrantedScopes []string `json:"granted_scopes,omitempty"`
	// AuthReference is a non-secret operator-owned identifier for the auth material used outside People memory.
	AuthReference string `json:"auth_reference,omitempty"`
	// TermsAccepted records explicit acceptance of the provider terms configured for the deployment.
	TermsAccepted bool `json:"terms_accepted"`
	// Confirmed records the final operator confirmation required for non-dry-run provider actions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY to prevent accidental writes from incidental clicks.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun returns a policy plan and payload preview without persisting an executed provider action.
	DryRun bool `json:"dry_run"`
	// Actor identifies the local UI, CLI, or importer requesting the action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation for the provider action audit trail.
	Note string `json:"note,omitempty"`
}

// ProviderActionFinding describes one policy blocker, warning, or informational note for provider-backed actions.
type ProviderActionFinding struct {
	// Severity is blocker, warning, or info.
	Severity string `json:"severity"`
	// Code is a stable machine-readable finding identifier.
	Code string `json:"code"`
	// Message is the operator-facing explanation.
	Message string `json:"message"`
}

// ProviderActionPayload stores the provider-neutral payload created after local readiness checks.
type ProviderActionPayload struct {
	// Kind mirrors the requested provider action.
	Kind string `json:"kind"`
	// Provider is the adapter that will handle the payload.
	Provider string `json:"provider"`
	// Recipient is the verified communication or calendar target.
	Recipient string `json:"recipient,omitempty"`
	// Subject is the normalized message subject or calendar title.
	Subject string `json:"subject,omitempty"`
	// Body is the bounded operator-authored message body or calendar description.
	Body string `json:"body,omitempty"`
	// Date is the ISO date used by calendar reminder payloads.
	Date string `json:"date,omitempty"`
	// URL contains a browser handoff URL for adapters such as mailto.
	URL string `json:"url,omitempty"`
	// ICS contains an iCalendar payload for import-oriented calendar adapters.
	ICS string `json:"ics,omitempty"`
}

// ProviderActionRecord stores one confirmed provider-backed action in the private workspace audit trail.
type ProviderActionRecord struct {
	// ID is a stable deterministic identifier for the provider action.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the provider action was accepted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the provider action status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// RecordID identifies the source entity record.
	RecordID string `json:"record_id"`
	// Action is send_email, send_message, or create_calendar_reminder.
	Action string `json:"action"`
	// Provider is local_outbox, mailto, ics, or webhook.
	Provider string `json:"provider"`
	// Status is preview, prepared, queued, sent, failed, or rejected.
	Status string `json:"status"`
	// Payload contains the provider-neutral message or calendar payload.
	Payload ProviderActionPayload `json:"payload"`
	// AuthReference is a non-secret reference to operator-owned auth material.
	AuthReference string `json:"auth_reference,omitempty"`
	// Actor identifies the local UI, CLI, or importer that created the action.
	Actor string `json:"actor,omitempty"`
	// Note stores bounded operator context for later audit review.
	Note string `json:"note,omitempty"`
	// Findings preserves policy warnings visible at the time of execution.
	Findings []ProviderActionFinding `json:"findings,omitempty"`
	// DispatchStatus records the last external adapter dispatch state after a webhook attempt.
	DispatchStatus string `json:"dispatch_status,omitempty"`
	// DispatchStatusCode records the HTTP status returned by a webhook adapter when available.
	DispatchStatusCode int `json:"dispatch_status_code,omitempty"`
	// DispatchEndpointHost stores the non-secret host portion of the dispatch endpoint.
	DispatchEndpointHost string `json:"dispatch_endpoint_host,omitempty"`
	// DispatchError stores a bounded non-secret dispatch failure explanation.
	DispatchError string `json:"dispatch_error,omitempty"`
	// DispatchedAt is the UTC time when an external adapter dispatch completed.
	DispatchedAt time.Time `json:"dispatched_at,omitempty"`
}

// ProviderActionResult returns policy findings, payload preview, and optional persisted action metadata.
type ProviderActionResult struct {
	// GeneratedAt is the UTC time when the result was built.
	GeneratedAt time.Time `json:"generated_at"`
	// DryRun reports whether the operation was preview-only.
	DryRun bool `json:"dry_run"`
	// Allowed reports whether policy gates permit the action.
	Allowed bool `json:"allowed"`
	// Findings lists blockers, warnings, and informational notes.
	Findings []ProviderActionFinding `json:"findings"`
	// RequiredScopes lists scopes required by the action kind.
	RequiredScopes []string `json:"required_scopes"`
	// Payload contains the normalized provider payload preview.
	Payload ProviderActionPayload `json:"payload"`
	// Record stores the persisted action when a non-dry-run request is accepted.
	Record *ProviderActionRecord `json:"record,omitempty"`
	// AuditPreview contains a non-secret visual comparison between the raw request and normalized provider payload.
	AuditPreview ProviderActionAuditPreview `json:"audit_preview"`
	// Explanation states the confirmation and provider boundary.
	Explanation string `json:"explanation"`
}

// ApplyManualOntologyFact atomically adds, edits, or deletes a manually curated ontology fact.
func (s *Store) ApplyManualOntologyFact(request ManualOntologyFactRequest) (ManualOntologyFactResult, error) {
	if s == nil {
		return ManualOntologyFactResult{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ManualOntologyFactResult{}, err
	}
	workspace.ensure()
	id := strings.TrimSpace(request.RecordID)
	if id == "" {
		return ManualOntologyFactResult{}, errors.New("record_id is required")
	}
	idx := findRecordIndexByID(workspace.Records, id)
	if idx < 0 {
		return ManualOntologyFactResult{}, fmt.Errorf("record %q not found", id)
	}
	now := time.Now().UTC()
	action := strings.ToLower(strings.TrimSpace(request.Action))
	if action == "" {
		action = ManualFactActionAdd
	}
	record := workspace.Records[idx]
	result := ManualOntologyFactResult{GeneratedAt: now, RecordID: id, Action: action, Explanation: "Manual ontology fact edits are local, auditable corrections. They do not prove external truth and do not trigger provider actions."}
	switch action {
	case ManualFactActionAdd:
		claim := normalizeManualOntologyClaim(request.Claim, now)
		validation := OntologyClaimValidationReport{GeneratedAt: now, Valid: true, RecordID: id, Action: action, After: claim, Explanation: "Manual fact add validation checks normalized schema fields before persistence."}
		if claim.Domain == "" || claim.Field == "" || claim.Value == "" {
			validation.Valid = false
			validation.Blocking = true
			validation.Findings = append(validation.Findings, OntologyClaimValidationFinding{Field: "claim", Code: "manual_fact_required_fields", Severity: ClaimValidationSeverityError, Message: "domain, field, and value are required for a manual fact."})
		}
		result.Validation = validation
		if validation.Blocking {
			return result, errors.New("manual fact failed validation")
		}
		record.OntologyClaims = append(record.OntologyClaims, claim)
		result.ClaimKey = OntologyClaimKey(claim)
		result.After = &claim
	case ManualFactActionEdit:
		claimIndex := findClaimIndex(record.OntologyClaims, request.ClaimKey, -1)
		if claimIndex < 0 {
			return result, fmt.Errorf("claim %q not found", request.ClaimKey)
		}
		before := record.OntologyClaims[claimIndex]
		claim := normalizeManualOntologyClaim(request.Claim, now)
		if claim.Domain == "" {
			claim.Domain = before.Domain
		}
		if claim.Field == "" {
			claim.Field = before.Field
		}
		if claim.Source == "" {
			claim.Source = OntologyClaimSourceManual
		}
		claim.FirstSeenAt = firstTime(before.FirstSeenAt, now)
		claim.LastSeenAt = now
		validation := BuildOntologyClaimValidationReport(workspace, OntologyClaimReviewDecision{RecordID: id, ClaimKey: request.ClaimKey, Action: "edit", Replacement: &claim, Status: claim.VerificationStatus, Actor: request.Actor, Note: request.Note})
		result.Validation = validation
		if validation.Blocking {
			return result, errors.New("manual fact failed validation")
		}
		record.OntologyClaims[claimIndex] = claim
		result.ClaimKey = OntologyClaimKey(claim)
		result.Before = &before
		result.After = &claim
	case ManualFactActionDelete:
		claimIndex := findClaimIndex(record.OntologyClaims, request.ClaimKey, -1)
		if claimIndex < 0 {
			return result, fmt.Errorf("claim %q not found", request.ClaimKey)
		}
		before := record.OntologyClaims[claimIndex]
		record.OntologyClaims = append(record.OntologyClaims[:claimIndex], record.OntologyClaims[claimIndex+1:]...)
		result.ClaimKey = request.ClaimKey
		result.Before = &before
	default:
		return result, fmt.Errorf("unsupported manual fact action %q", request.Action)
	}
	record.UpdatedAt = now
	record.VerificationHistory = append(record.VerificationHistory, VerificationEvent{Timestamp: now, Actor: firstNonEmptyString(request.Actor, "manual_fact_ui"), Status: firstNonEmptyString(record.VerificationStatus, DefaultVerificationStatus), Note: boundedText(firstNonEmptyString(request.Note, "manual ontology fact "+action), 400)})
	workspace.Records[idx] = NormalizeRecord(record)
	workspace.UpdatedAt = now
	s.sortWorkspace(&workspace)
	if err := s.saveLocked(workspace); err != nil {
		return result, err
	}
	for _, updated := range workspace.Records {
		if updated.ID == id {
			result.Record = updated
			break
		}
	}
	return result, nil
}

// ProviderAction validates, previews, and optionally persists a provider-backed action after explicit confirmation.
func (s *Store) ProviderAction(request ProviderActionRequest) (ProviderActionResult, error) {
	if s == nil {
		return ProviderActionResult{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ProviderActionResult{}, err
	}
	workspace.ensure()
	result := BuildProviderActionResult(workspace, request)
	if !result.Allowed {
		return result, errors.New("provider action blocked by local policy")
	}
	if request.DryRun {
		return result, nil
	}
	now := result.GeneratedAt
	actionRecord := ProviderActionRecord{ID: deterministicTextID("provider-action", request.RecordID, request.Action, request.Provider, result.Payload.Recipient, result.Payload.Subject, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, RecordID: strings.TrimSpace(request.RecordID), Action: normalizeProviderAction(request.Action), Provider: normalizeProviderAdapter(request.Provider), Status: "prepared", Payload: result.Payload, AuthReference: boundedText(request.AuthReference, 160), Actor: firstNonEmptyString(request.Actor, "provider_action_ui"), Note: boundedText(request.Note, 400), Findings: result.Findings}
	workspace.ProviderActions = append(workspace.ProviderActions, actionRecord)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return result, err
	}
	result.Record = &actionRecord
	return result, nil
}

// ProviderActionHistory returns recent provider-backed action records for the Web UI.
func (s *Store) ProviderActionHistory(limit int) ([]ProviderActionRecord, error) {
	if s == nil {
		return nil, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	workspace.ensure()
	actions := append([]ProviderActionRecord(nil), workspace.ProviderActions...)
	sort.SliceStable(actions, func(i int, j int) bool { return actions[i].CreatedAt.After(actions[j].CreatedAt) })
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if len(actions) > limit {
		actions = actions[:limit]
	}
	return actions, nil
}

// BuildProviderActionResult evaluates local readiness gates and produces a provider-neutral payload preview.
func BuildProviderActionResult(workspace Workspace, request ProviderActionRequest) ProviderActionResult {
	workspace.ensure()
	now := time.Now().UTC()
	action := normalizeProviderAction(request.Action)
	provider := normalizeProviderAdapter(request.Provider)
	result := ProviderActionResult{GeneratedAt: now, DryRun: request.DryRun, RequiredScopes: actionRequiredScopes[action], Explanation: "Provider-backed actions are disabled by default, require verified local data, explicit scopes, accepted terms, and a final APPLY confirmation before any non-dry-run action is persisted or dispatched."}
	record, found := findRecordByID(workspace.Records, request.RecordID)
	add := func(severity, code, message string) {
		result.Findings = append(result.Findings, ProviderActionFinding{Severity: severity, Code: code, Message: message})
	}
	if !found {
		add("blocker", "record_not_found", "The selected entity record does not exist.")
	}
	if action == "" {
		add("blocker", "unsupported_action", "The requested provider action is not supported.")
	}
	if provider == "" {
		add("blocker", "unsupported_provider", "The selected provider adapter is not supported.")
	} else if _, ok := providerAllowedActions[provider][action]; !ok && action != "" {
		add("blocker", "provider_action_mismatch", "The selected provider adapter is not allowed to handle this action kind.")
	}
	if found && record.VerificationStatus != VerifiedStatus {
		add("blocker", "record_not_verified", "Provider actions require a verified entity record.")
	}
	if !request.DryRun {
		if !request.TermsAccepted {
			add("blocker", "terms_not_accepted", "Provider terms must be accepted for this deployment before non-dry-run actions.")
		}
		if !request.Confirmed || strings.TrimSpace(request.ConfirmationPhrase) != "APPLY" {
			add("blocker", "explicit_confirmation_missing", "Type APPLY and submit a confirmed request before a provider action can be persisted.")
		}
		missing := missingScopes(actionRequiredScopes[action], request.GrantedScopes)
		if len(missing) > 0 {
			add("blocker", "missing_scopes", "Missing required scopes: "+strings.Join(missing, ", "))
		}
		if provider == ProviderAdapterWebhook && strings.TrimSpace(request.AuthReference) == "" {
			add("blocker", "auth_reference_missing", "Webhook-backed actions require a non-secret auth_reference to external credentials.")
		}
	}
	payload, payloadFindings := buildProviderPayload(record, found, action, provider, request)
	result.Payload = payload
	result.Findings = append(result.Findings, payloadFindings...)
	result.Allowed = !hasProviderBlockers(result.Findings)
	result.AuditPreview = BuildProviderActionAuditPreview(workspace, request, result)
	return result
}

// normalizeManualOntologyClaim prepares an operator-authored claim for durable storage.
func normalizeManualOntologyClaim(claim OntologyClaim, now time.Time) OntologyClaim {
	claim.Domain = normalizeOntologyDomain(claim.Domain)
	claim.Field = normalizeLooseToken(claim.Field, 80)
	claim.Value = boundedText(strings.TrimSpace(claim.Value), 500)
	claim.Source = firstNonEmptyString(claim.Source, OntologyClaimSourceManual)
	claim.VerificationStatus = firstNonEmptyString(claim.VerificationStatus, VerifiedStatus)
	claim.Sensitivity = firstNonEmptyString(claim.Sensitivity, "normal")
	if claim.Confidence <= 0 {
		claim.Confidence = 1
	}
	if claim.Weight <= 0 {
		claim.Weight = 0.9
	}
	if claim.FirstSeenAt.IsZero() {
		claim.FirstSeenAt = now
	}
	claim.LastSeenAt = now
	if claim.EvidenceCount <= 0 {
		claim.EvidenceCount = 1
	}
	return claim
}

// normalizeProviderAction returns the canonical provider action or an empty string when unsupported.
func normalizeProviderAction(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case ProviderActionSendEmail, "email":
		return ProviderActionSendEmail
	case ProviderActionSendMessage, "message":
		return ProviderActionSendMessage
	case ProviderActionCreateCalendarReminder, "calendar", "birthday_reminder":
		return ProviderActionCreateCalendarReminder
	default:
		return ""
	}
}

// normalizeProviderAdapter returns the canonical provider adapter or an empty string when unsupported.
func normalizeProviderAdapter(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", ProviderAdapterLocalOutbox, "outbox":
		return ProviderAdapterLocalOutbox
	case ProviderAdapterMailto:
		return ProviderAdapterMailto
	case ProviderAdapterICS, "ical", "calendar_ics":
		return ProviderAdapterICS
	case ProviderAdapterWebhook, "http_webhook":
		return ProviderAdapterWebhook
	default:
		return ""
	}
}

// buildProviderPayload creates a provider-neutral payload from verified local contact and date data.
func buildProviderPayload(record PersonRecord, found bool, action string, provider string, request ProviderActionRequest) (ProviderActionPayload, []ProviderActionFinding) {
	findings := []ProviderActionFinding{}
	add := func(severity, code, message string) {
		findings = append(findings, ProviderActionFinding{Severity: severity, Code: code, Message: message})
	}
	payload := ProviderActionPayload{Kind: action, Provider: provider, Subject: boundedText(request.Subject, 160), Body: boundedText(request.Body, 4000), Date: strings.TrimSpace(request.Date)}
	if !found || action == "" || provider == "" {
		return payload, findings
	}
	recipient := strings.TrimSpace(request.Recipient)
	switch action {
	case ProviderActionSendEmail:
		if recipient == "" {
			recipient = firstVerifiedContact(record, "email")
		}
		if recipient == "" {
			add("blocker", "verified_email_missing", "A verified email contact is required for send_email.")
		} else if _, err := mail.ParseAddress(recipient); err != nil {
			add("blocker", "invalid_email_recipient", "The selected email recipient is not a valid address.")
		}
		payload.Recipient = recipient
		if payload.Subject == "" {
			payload.Subject = "Message for " + record.DisplayName
		}
		if provider == ProviderAdapterMailto && recipient != "" {
			payload.URL = "mailto:" + recipient + "?subject=" + urlQueryEscape(payload.Subject) + "&body=" + urlQueryEscape(payload.Body)
		}
	case ProviderActionSendMessage:
		if recipient == "" {
			recipient = firstVerifiedContact(record, strings.TrimSpace(request.Channel))
		}
		if recipient == "" {
			add("blocker", "verified_message_channel_missing", "A verified messenger/contact channel is required for send_message.")
		}
		payload.Recipient = recipient
		if payload.Subject == "" {
			payload.Subject = "Message"
		}
	case ProviderActionCreateCalendarReminder:
		if payload.Date == "" {
			payload.Date = firstBirthdayDate(record)
		}
		if !validISODate(payload.Date) {
			add("blocker", "valid_calendar_date_missing", "A valid ISO date is required for a calendar reminder.")
		}
		payload.Recipient = record.DisplayName
		if payload.Subject == "" {
			payload.Subject = "Birthday: " + record.DisplayName
		}
		if provider == ProviderAdapterICS && validISODate(payload.Date) {
			payload.ICS = buildProviderReminderICS(record, payload)
		}
	}
	if provider == ProviderAdapterWebhook && strings.TrimSpace(request.Endpoint) == "" {
		add("blocker", "webhook_endpoint_missing", "Webhook provider actions require an endpoint.")
	}
	return payload, findings
}

// firstVerifiedContact returns the first verified contact value matching the requested kind.
func firstVerifiedContact(record PersonRecord, kind string) string {
	normalizedKind := strings.ToLower(strings.TrimSpace(kind))
	for _, contact := range record.Contacts {
		if !contact.Verified {
			continue
		}
		if normalizedKind == "" || strings.EqualFold(contact.Kind, normalizedKind) {
			return strings.TrimSpace(contact.Value)
		}
	}
	return ""
}

// firstBirthdayDate returns the first birthday date that is either reminder-enabled or explicitly reviewed on the record.
func firstBirthdayDate(record PersonRecord) string {
	for _, date := range record.ImportantDates {
		if strings.EqualFold(date.Kind, "birthday") && date.ReminderEnabled {
			return strings.TrimSpace(date.Date)
		}
	}
	for _, date := range record.ImportantDates {
		if strings.EqualFold(date.Kind, "birthday") {
			return strings.TrimSpace(date.Date)
		}
	}
	return ""
}

// hasProviderBlockers reports whether any provider-action policy finding blocks execution.
func hasProviderBlockers(findings []ProviderActionFinding) bool {
	for _, finding := range findings {
		if finding.Severity == "blocker" {
			return true
		}
	}
	return false
}

// missingScopes returns required scopes absent from the granted scope list.
func missingScopes(required []string, granted []string) []string {
	have := map[string]struct{}{}
	for _, scope := range granted {
		have[strings.ToLower(strings.TrimSpace(scope))] = struct{}{}
	}
	missing := []string{}
	for _, scope := range required {
		if _, ok := have[strings.ToLower(scope)]; !ok {
			missing = append(missing, scope)
		}
	}
	return missing
}

// buildProviderReminderICS builds a minimal iCalendar payload for one birthday reminder provider handoff.
func buildProviderReminderICS(record PersonRecord, payload ProviderActionPayload) string {
	compactDate := strings.ReplaceAll(payload.Date, "-", "")
	uid := deterministicTextID("provider-ics", record.ID, compactDate)
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Manax.AgentStack//ProviderActions//EN\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTART;VALUE=DATE:" + compactDate + "\r\nSUMMARY:" + icsText(payload.Subject) + "\r\nDESCRIPTION:" + icsText(payload.Body) + "\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
}

// urlQueryEscape encodes a small query-string fragment without importing a larger web adapter layer into people.
func urlQueryEscape(value string) string {
	replacer := strings.NewReplacer("%", "%25", " ", "%20", "\n", "%0A", "\r", "", "&", "%26", "?", "%3F", "=", "%3D", "#", "%23")
	return replacer.Replace(value)
}

// firstTime returns value unless it is zero, otherwise fallback.
func firstTime(value time.Time, fallback time.Time) time.Time {
	if value.IsZero() {
		return fallback
	}
	return value
}

// firstNonEmptyString returns the first non-empty trimmed string from values.
func firstNonEmptyString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
