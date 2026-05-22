package comms

import (
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

// SidecarDriverEnvVariable documents one environment variable used by the deployable Telegram sidecar wrapper.
type SidecarDriverEnvVariable struct {
	// Name is the exact environment variable name.
	Name string `json:"name"`
	// Secret reports whether the value contains credentials or session-sensitive material.
	Secret bool `json:"secret"`
	// Required reports whether the variable is required before the sidecar can execute live MTProto work.
	Required bool `json:"required"`
	// Purpose explains how the sidecar wrapper uses the variable.
	Purpose string `json:"purpose"`
}

// TelegramSidecarDriverManifest describes the standalone sidecar binary shipped with the project.
type TelegramSidecarDriverManifest struct {
	// Binary is the Go command path for the sidecar wrapper.
	Binary string `json:"binary"`
	// Operations lists Telegram operations accepted by the wrapper protocol.
	Operations []string `json:"operations"`
	// RequiredEnv lists environment variables required by the sidecar.
	RequiredEnv []SidecarDriverEnvVariable `json:"required_env"`
	// OptionalEnv lists tuning variables for timeout, address, and queue behavior.
	OptionalEnv []SidecarDriverEnvVariable `json:"optional_env,omitempty"`
	// Protocol summarizes the JSON stdin/stdout contract between the wrapper and the deployment-owned MTProto driver.
	Protocol string `json:"protocol"`
	// SafetyNotes summarizes non-negotiable session, flood-wait, and no-secret archive boundaries.
	SafetyNotes []string `json:"safety_notes"`
}

// CommunicationCapabilityAuditReport summarizes whether e-mail and Telegram automation surfaces are configured and auditable.
type CommunicationCapabilityAuditReport struct {
	// GeneratedAt is the UTC time when the report was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// EmailSendReady reports whether SMTP send can run after normal dispatch gates.
	EmailSendReady bool `json:"email_send_ready"`
	// EmailReceiveReady reports whether the inbound e-mail gateway can run after normal dispatch gates.
	EmailReceiveReady bool `json:"email_receive_ready"`
	// TelegramBridgeReady reports whether the generic Telegram bridge is configured.
	TelegramBridgeReady bool `json:"telegram_bridge_ready"`
	// TelegramSidecarReady reports whether the deployable Telegram sidecar wrapper is configured.
	TelegramSidecarReady bool `json:"telegram_sidecar_ready"`
	// ArchivedMessages counts no-secret communication archive rows.
	ArchivedMessages int `json:"archived_messages"`
	// ArchivedDispatches counts no-secret gateway dispatch evidence rows.
	ArchivedDispatches int `json:"archived_dispatches"`
	// TelegramSubscriptions counts tracked Telegram public subscriptions.
	TelegramSubscriptions int `json:"telegram_subscriptions"`
	// TelegramSidecarExecutions counts sidecar execution evidence rows.
	TelegramSidecarExecutions int `json:"telegram_sidecar_executions"`
	// Findings lists missing configuration and safety observations.
	Findings []Finding `json:"findings,omitempty"`
}

// TelegramSidecarDriverManifestSpec returns the runtime contract for the included sidecar wrapper.
func TelegramSidecarDriverManifestSpec() TelegramSidecarDriverManifest {
	return TelegramSidecarDriverManifest{
		Binary:     "cmd/manax-telegram-sidecar",
		Operations: []string{OperationTelegramSend, OperationTelegramSearchPublic, OperationTelegramJoinPublic, OperationTelegramReadPublic},
		RequiredEnv: []SidecarDriverEnvVariable{
			{Name: "MANAX_TELEGRAM_DRIVER_COMMAND", Secret: false, Required: true, Purpose: "Executable command that performs real MTProto work after receiving one JSON request on stdin."},
			{Name: "MANAX_TELEGRAM_SESSION_ROOT", Secret: true, Required: true, Purpose: "Private directory where per-user Telegram session material is isolated by the sidecar."},
		},
		OptionalEnv: []SidecarDriverEnvVariable{
			{Name: "MANAX_TELEGRAM_SIDECAR_ADDR", Secret: false, Required: false, Purpose: "HTTP listen address for the wrapper; defaults to 127.0.0.1:8797."},
			{Name: "MANAX_TELEGRAM_DRIVER_TIMEOUT_SECONDS", Secret: false, Required: false, Purpose: "Per-operation driver timeout; defaults to 60 seconds."},
			{Name: "MANAX_TELEGRAM_SIDECAR_MAX_QUEUE", Secret: false, Required: false, Purpose: "Maximum concurrent in-flight driver operations; defaults to one for conservative flood-wait control."},
			{Name: "MANAX_TELEGRAM_API_ID", Secret: true, Required: false, Purpose: "Optional API id passed to the deployment-owned MTProto driver through environment."},
			{Name: "MANAX_TELEGRAM_API_HASH", Secret: true, Required: false, Purpose: "Optional API hash passed to the deployment-owned MTProto driver through environment."},
		},
		Protocol:    "The wrapper accepts POST /execute with operation, target_handle, query, body, max_items, user_id, session_policy, and dry_run. It injects a per-user session_path into the JSON sent to MANAX_TELEGRAM_DRIVER_COMMAND and expects JSON with status, verified, flood_wait_seconds, messages, subscriptions, and body_preview.",
		SafetyNotes: []string{"The Go wrapper does not store Telegram API hashes, session files, or account passwords in Manax workspaces.", "Session isolation is path-based and per user; deployment drivers must not share MTProto session files between users.", "FLOOD_WAIT_X responses are parsed and surfaced to Manax instead of being hidden inside retry loops.", "Automated Telegram joins and sends must remain within account terms, peer allowlists, and local anti-spam policy."},
	}
}

// BuildCommunicationCapabilityAudit evaluates configuration and archival coverage for e-mail and Telegram automation.
func BuildCommunicationCapabilityAudit(workspace Workspace, now time.Time) CommunicationCapabilityAuditReport {
	workspace.ensure()
	findings := make([]Finding, 0, 10)
	emailSendReady := envAllSet("MANAX_SMTP_HOST", "MANAX_SMTP_PORT", "MANAX_SMTP_USERNAME", "MANAX_SMTP_PASSWORD", "MANAX_SMTP_FROM")
	if !emailSendReady {
		findings = append(findings, Finding{Severity: "warning", Code: "smtp_env_incomplete", Message: "SMTP send requires MANAX_SMTP_HOST, MANAX_SMTP_PORT, MANAX_SMTP_USERNAME, MANAX_SMTP_PASSWORD, and MANAX_SMTP_FROM."})
	}
	emailReceiveReady := envAllSet("MANAX_EMAIL_GATEWAY_URL")
	if !emailReceiveReady {
		findings = append(findings, Finding{Severity: "warning", Code: "email_gateway_missing", Message: "Inbound e-mail polling requires MANAX_EMAIL_GATEWAY_URL and the deployment-owned gateway credentials."})
	}
	telegramBridgeReady := envAllSet("MANAX_TELEGRAM_MTPROTO_BRIDGE_URL")
	if !telegramBridgeReady {
		findings = append(findings, Finding{Severity: "warning", Code: "telegram_bridge_missing", Message: "Generic Telegram bridge dispatch requires MANAX_TELEGRAM_MTPROTO_BRIDGE_URL."})
	}
	telegramSidecarReady := envAllSet("MANAX_TELEGRAM_DRIVER_COMMAND", "MANAX_TELEGRAM_SESSION_ROOT")
	if !telegramSidecarReady {
		findings = append(findings, Finding{Severity: "warning", Code: "telegram_sidecar_driver_missing", Message: "The deployable Telegram sidecar requires MANAX_TELEGRAM_DRIVER_COMMAND and MANAX_TELEGRAM_SESSION_ROOT."})
	}
	return CommunicationCapabilityAuditReport{GeneratedAt: now, EmailSendReady: emailSendReady, EmailReceiveReady: emailReceiveReady, TelegramBridgeReady: telegramBridgeReady, TelegramSidecarReady: telegramSidecarReady, ArchivedMessages: len(workspace.Messages), ArchivedDispatches: len(workspace.Dispatches), TelegramSubscriptions: len(workspace.TelegramSubscriptions), TelegramSidecarExecutions: len(workspace.TelegramSidecarExecutions), Findings: findings}
}

// BuildCommunicationCapabilityAudit evaluates communication readiness from the current store snapshot.
func (s *Store) BuildCommunicationCapabilityAudit() (CommunicationCapabilityAuditReport, error) {
	if s == nil {
		return CommunicationCapabilityAuditReport{}, nil
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return CommunicationCapabilityAuditReport{}, err
	}
	return BuildCommunicationCapabilityAudit(workspace, time.Now().UTC()), nil
}

// TelegramSidecarDriverReadiness returns deterministic startup checks for the standalone sidecar wrapper.
func TelegramSidecarDriverReadiness() map[string]any {
	manifest := TelegramSidecarDriverManifestSpec()
	configured := map[string]bool{}
	missing := make([]string, 0)
	for _, variable := range append(append([]SidecarDriverEnvVariable{}, manifest.RequiredEnv...), manifest.OptionalEnv...) {
		present := strings.TrimSpace(os.Getenv(variable.Name)) != ""
		configured[variable.Name] = present
		if variable.Required && !present {
			missing = append(missing, variable.Name)
		}
	}
	sort.Strings(missing)
	return map[string]any{"generated_at": time.Now().UTC(), "manifest": manifest, "configured": configured, "missing_required_env": missing, "ready": len(missing) == 0, "timeout_seconds": parseEnvInt("MANAX_TELEGRAM_DRIVER_TIMEOUT_SECONDS", 60), "max_queue": parseEnvInt("MANAX_TELEGRAM_SIDECAR_MAX_QUEUE", 1)}
}

func envAllSet(names ...string) bool {
	for _, name := range names {
		if strings.TrimSpace(os.Getenv(name)) == "" {
			return false
		}
	}
	return true
}

func parseEnvInt(name string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(name)))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
