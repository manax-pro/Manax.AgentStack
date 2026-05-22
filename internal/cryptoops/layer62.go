package cryptoops

import (
	"errors"
	"sort"
	"strings"
	"time"
)

const (
	// ExchangeOrderIntentStatusRejected marks an intent that the operator or a governance pass rejected before any adapter handoff.
	ExchangeOrderIntentStatusRejected = "rejected"
	// ExchangeOrderIntentStatusDisabled marks an intent that remains in the audit ledger but must not be handed to an adapter.
	ExchangeOrderIntentStatusDisabled = "disabled"
	// ExchangeOrderIntentStatusExternallyExecuted marks an intent that a deployment-owned adapter reports as executed outside this archive.
	ExchangeOrderIntentStatusExternallyExecuted = "externally_executed"
	// ExchangeOrderIntentStatusExpired marks an old intent whose market assumptions are no longer fresh enough for execution.
	ExchangeOrderIntentStatusExpired = "expired"
)

const (
	// defaultOrderIntentFreshnessWindow is the conservative age after which a prepared market intent needs renewed review.
	defaultOrderIntentFreshnessWindow = 24 * time.Hour
)

// ExchangeOrderIntentStatusUpdate describes an explicit operator update to a persisted order intent.
type ExchangeOrderIntentStatusUpdate struct {
	// ID is the persisted exchange order intent identifier.
	ID string `json:"id"`
	// Status is disabled, rejected, expired, or externally_executed.
	Status string `json:"status"`
	// ExternalReference is a non-secret adapter, exchange, or reconciliation reference for externally executed intents.
	ExternalReference string `json:"external_reference,omitempty"`
	// Reason records bounded operator rationale for audit review without accepting credential material.
	Reason string `json:"reason,omitempty"`
	// Actor identifies the UI, CLI, or importer that requested the lifecycle change.
	Actor string `json:"actor,omitempty"`
	// Confirmed records explicit final operator confirmation for lifecycle changes.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY before the lifecycle change is accepted.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// ExchangeOrderIntentGovernanceReport summarizes lifecycle, duplication, and freshness risk in the intent ledger.
type ExchangeOrderIntentGovernanceReport struct {
	// GeneratedAt is the UTC time when the report was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Total is the number of persisted exchange order intents.
	Total int `json:"total"`
	// ByStatus counts order intents by lifecycle status.
	ByStatus map[string]int `json:"by_status"`
	// ByProvider counts order intents by normalized exchange provider.
	ByProvider map[string]int `json:"by_provider"`
	// BySymbol counts order intents by provider-visible symbol.
	BySymbol map[string]int `json:"by_symbol"`
	// StalePrepared is the number of prepared intents older than the freshness window.
	StalePrepared int `json:"stale_prepared"`
	// DuplicatePayloadDigests maps duplicate order-intent payload digests to their record IDs.
	DuplicatePayloadDigests map[string][]string `json:"duplicate_payload_digests,omitempty"`
	// Findings lists deterministic operational observations for the UI and audit log.
	Findings []PolicyFinding `json:"findings"`
	// Checklist lists controls that should be completed before any deployment-owned adapter consumes prepared intents.
	Checklist []string `json:"checklist"`
}

// UpdateExchangeOrderIntentStatus changes a persisted no-secret order-intent lifecycle state behind APPLY confirmation.
func (s *Store) UpdateExchangeOrderIntentStatus(update ExchangeOrderIntentStatusUpdate) (ExchangeOrderIntentRecord, error) {
	if s == nil {
		return ExchangeOrderIntentRecord{}, errors.New("crypto store is disabled")
	}
	update = normalizeExchangeOrderIntentStatusUpdate(update)
	if err := validateExchangeOrderIntentStatusUpdate(update); err != nil {
		return ExchangeOrderIntentRecord{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExchangeOrderIntentRecord{}, err
	}
	for index := range workspace.ExchangeOrderIntents {
		if workspace.ExchangeOrderIntents[index].ID != update.ID {
			continue
		}
		now := time.Now().UTC()
		workspace.ExchangeOrderIntents[index].UpdatedAt = now
		workspace.ExchangeOrderIntents[index].Status = update.Status
		workspace.ExchangeOrderIntents[index].ExternalReference = update.ExternalReference
		workspace.ExchangeOrderIntents[index].StatusReason = update.Reason
		workspace.ExchangeOrderIntents[index].StatusActor = update.Actor
		workspace.ExchangeOrderIntents[index].StatusChangedAt = now
		workspace.UpdatedAt = now
		if err := s.saveLocked(workspace); err != nil {
			return ExchangeOrderIntentRecord{}, err
		}
		return workspace.ExchangeOrderIntents[index], nil
	}
	return ExchangeOrderIntentRecord{}, errors.New("exchange order intent not found")
}

// DeleteExchangeOrderIntent removes one persisted order intent by local identifier after operator review.
func (s *Store) DeleteExchangeOrderIntent(id string) (bool, error) {
	if s == nil {
		return false, errors.New("crypto store is disabled")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return false, errors.New("exchange order intent id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	filtered := workspace.ExchangeOrderIntents[:0]
	deleted := false
	for _, record := range workspace.ExchangeOrderIntents {
		if record.ID == id {
			deleted = true
			continue
		}
		filtered = append(filtered, record)
	}
	workspace.ExchangeOrderIntents = filtered
	if deleted {
		workspace.UpdatedAt = time.Now().UTC()
		if err := s.saveLocked(workspace); err != nil {
			return false, err
		}
	}
	return deleted, nil
}

// BuildExchangeOrderIntentGovernanceReport audits persisted order intents for freshness and lifecycle hygiene.
func (s *Store) BuildExchangeOrderIntentGovernanceReport(now time.Time) (ExchangeOrderIntentGovernanceReport, error) {
	if s == nil {
		return ExchangeOrderIntentGovernanceReport{}, errors.New("crypto store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return ExchangeOrderIntentGovernanceReport{}, err
	}
	return BuildExchangeOrderIntentGovernanceReport(workspace, now), nil
}

// BuildExchangeOrderIntentGovernanceReport builds a deterministic ledger report from an in-memory workspace snapshot.
func BuildExchangeOrderIntentGovernanceReport(workspace Workspace, now time.Time) ExchangeOrderIntentGovernanceReport {
	workspace.ensure()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	report := ExchangeOrderIntentGovernanceReport{GeneratedAt: now.UTC(), ByStatus: map[string]int{}, ByProvider: map[string]int{}, BySymbol: map[string]int{}, DuplicatePayloadDigests: map[string][]string{}, Checklist: []string{"Expire or re-preview prepared intents older than the freshness window.", "Keep externally executed intents reconciled with adapter and exchange references.", "Disable or reject stale intents before changing connector credentials or risk limits.", "Do not hand duplicate payload digests to live adapters without idempotency review."}}
	for _, record := range workspace.ExchangeOrderIntents {
		status := normalizeExchangeOrderIntentStatus(record.Status)
		if status == "" {
			status = ExchangeOrderIntentStatusPrepared
		}
		report.Total++
		report.ByStatus[status]++
		provider := strings.TrimSpace(record.Report.Provider)
		if provider == "" {
			provider = "unknown"
		}
		report.ByProvider[provider]++
		symbol := strings.TrimSpace(record.Report.Symbol)
		if symbol == "" {
			symbol = "unknown"
		}
		report.BySymbol[symbol]++
		if record.Report.PayloadDigestSHA256 != "" {
			report.DuplicatePayloadDigests[record.Report.PayloadDigestSHA256] = append(report.DuplicatePayloadDigests[record.Report.PayloadDigestSHA256], record.ID)
		}
		if status == ExchangeOrderIntentStatusPrepared && !record.CreatedAt.IsZero() && now.Sub(record.CreatedAt) > defaultOrderIntentFreshnessWindow {
			report.StalePrepared++
		}
		if status == ExchangeOrderIntentStatusExternallyExecuted && strings.TrimSpace(record.ExternalReference) == "" {
			report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "executed_reference_missing", Message: "An externally executed order intent has no non-secret external reference for reconciliation."})
		}
	}
	for digest, ids := range report.DuplicatePayloadDigests {
		if len(ids) < 2 {
			delete(report.DuplicatePayloadDigests, digest)
			continue
		}
		sort.Strings(ids)
		report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "duplicate_order_intent_payload", Message: "Multiple order-intent records share the same normalized payload digest; review idempotency before adapter handoff."})
	}
	if report.StalePrepared > 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "warning", Code: "stale_prepared_intents", Message: "Prepared order intents older than the freshness window should be expired, disabled, or re-previewed before any adapter handoff."})
	}
	if report.Total == 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "info", Code: "order_intent_ledger_empty", Message: "No exchange order intents have been recorded."})
	} else if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, PolicyFinding{Severity: "info", Code: "order_intent_governance_clean", Message: "No stale, duplicate, or unreconciled order-intent findings were detected."})
	}
	return report
}

// normalizeExchangeOrderIntentStatusUpdate bounds and canonicalizes an operator lifecycle update.
func normalizeExchangeOrderIntentStatusUpdate(update ExchangeOrderIntentStatusUpdate) ExchangeOrderIntentStatusUpdate {
	update.ID = strings.TrimSpace(update.ID)
	update.Status = normalizeExchangeOrderIntentStatus(update.Status)
	update.ExternalReference = bounded(strings.TrimSpace(update.ExternalReference), 180)
	update.Reason = bounded(strings.TrimSpace(update.Reason), 500)
	update.Actor = bounded(strings.TrimSpace(update.Actor), 80)
	update.ConfirmationPhrase = strings.TrimSpace(update.ConfirmationPhrase)
	return update
}

// validateExchangeOrderIntentStatusUpdate enforces confirmation, lifecycle, and no-secret rules for status updates.
func validateExchangeOrderIntentStatusUpdate(update ExchangeOrderIntentStatusUpdate) error {
	if update.ID == "" {
		return errors.New("exchange order intent id is required")
	}
	if update.Status == "" {
		return errors.New("exchange order intent status is invalid")
	}
	if !update.Confirmed || update.ConfirmationPhrase != ConfirmationPhrase {
		return errors.New("exchange order intent status update requires confirmed=true and confirmation_phrase=APPLY")
	}
	if containsRawSecret(update.ExternalReference) || containsRawSecret(update.Reason) || containsRawSecret(update.Actor) {
		return errors.New("exchange order intent lifecycle update contains raw secret material")
	}
	if update.Status == ExchangeOrderIntentStatusExternallyExecuted && update.ExternalReference == "" {
		return errors.New("externally_executed intents require a non-secret external_reference")
	}
	return nil
}

// normalizeExchangeOrderIntentStatus maps user-facing lifecycle values to stable ledger statuses.
func normalizeExchangeOrderIntentStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case ExchangeOrderIntentStatusPrepared:
		return ExchangeOrderIntentStatusPrepared
	case ExchangeOrderIntentStatusRejected:
		return ExchangeOrderIntentStatusRejected
	case ExchangeOrderIntentStatusDisabled:
		return ExchangeOrderIntentStatusDisabled
	case ExchangeOrderIntentStatusExternallyExecuted, "executed":
		return ExchangeOrderIntentStatusExternallyExecuted
	case ExchangeOrderIntentStatusExpired:
		return ExchangeOrderIntentStatusExpired
	default:
		return ""
	}
}
