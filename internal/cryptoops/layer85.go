package cryptoops

import (
	"fmt"
	"strings"
	"time"
)

const (
	// AutoTradingDefaultRunCooldownSeconds is the default duplicate-suppression window for one scheduler key.
	AutoTradingDefaultRunCooldownSeconds = 60
	// AutoTradingDefaultReservationTimeoutSeconds is the default time after which an unfinished running reservation is considered stale.
	AutoTradingDefaultReservationTimeoutSeconds = 900
)

// applyAutoTradingIdempotencyDefaults normalizes scheduler duplicate-suppression fields after account selection.
func applyAutoTradingIdempotencyDefaults(request AutoTradingKernelRequest, now time.Time) AutoTradingKernelRequest {
	request.IdempotencyKey = normalizeAutoTradingIdempotencyKey(request.IdempotencyKey)
	if request.RunCooldownSeconds <= 0 {
		request.RunCooldownSeconds = AutoTradingDefaultRunCooldownSeconds
	}
	if request.RunCooldownSeconds > 86400 {
		request.RunCooldownSeconds = 86400
	}
	if request.ReservationTimeoutSeconds <= 0 {
		request.ReservationTimeoutSeconds = AutoTradingDefaultReservationTimeoutSeconds
	}
	if request.ReservationTimeoutSeconds > 86400 {
		request.ReservationTimeoutSeconds = 86400
	}
	if request.IdempotencyKey == "" {
		request.IdempotencyKey = deriveAutoTradingIdempotencyKey(request, now)
	}
	return request
}

// reserveAutoTradingRun atomically creates a running reservation before order intents or live orders can be generated.
func (s *Store) reserveAutoTradingRun(request AutoTradingKernelRequest, portfolio PortfolioState, now time.Time) (*AutoTradingRunRecord, []PolicyFinding, bool, error) {
	if s == nil {
		return nil, nil, false, fmt.Errorf("crypto store is disabled")
	}
	if request.DryRun {
		return nil, []PolicyFinding{{Severity: "info", Code: "auto_trading_reservation_dry_run", Message: "Dry-run auto-trading request did not persist a run-level reservation."}}, true, nil
	}
	if request.AllowConcurrent {
		return nil, []PolicyFinding{{Severity: "warning", Code: "auto_trading_reservation_bypassed", Message: "allow_concurrent=true bypassed run-level reservation; use only for controlled experiments."}}, true, nil
	}
	reservationKey := autoTradingReservationKey(request)
	if reservationKey == "" {
		return nil, []PolicyFinding{{Severity: "blocker", Code: "auto_trading_reservation_key_missing", Message: "A run-level reservation key could not be derived."}}, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, nil, false, err
	}
	workspace.ensure()
	for _, existing := range workspace.AutoTradingRuns {
		if existing.ReservationKey != reservationKey {
			continue
		}
		if existing.Status == AutoTradingRunStatusRunning {
			age := now.Sub(existing.UpdatedAt)
			if age <= time.Duration(request.ReservationTimeoutSeconds)*time.Second {
				copy := existing
				return &copy, []PolicyFinding{{Severity: "blocker", Code: "auto_trading_run_already_running", Message: "A recent auto-trading scheduler pass with the same idempotency key is still running."}}, false, nil
			}
			break
		}
		age := now.Sub(existing.UpdatedAt)
		if age <= time.Duration(request.RunCooldownSeconds)*time.Second {
			copy := existing
			return &copy, []PolicyFinding{{Severity: "blocker", Code: "auto_trading_run_cooldown_active", Message: "A recent auto-trading scheduler pass with the same idempotency key is still inside the configured cooldown window."}}, false, nil
		}
		break
	}
	findings := []PolicyFinding{{Severity: "info", Code: "auto_trading_run_reserved", Message: "Run-level reservation was persisted before order scheduling."}}
	reservation := AutoTradingRunRecord{ID: stableID("auto_trading_run", "reservation", reservationKey), CreatedAt: now, UpdatedAt: now, Status: AutoTradingRunStatusRunning, Mode: request.Mode, StrategyApplicationID: request.StrategyApplicationID, ExchangeAccountID: request.ExchangeAccountID, Provider: portfolio.Provider, IdempotencyKey: request.IdempotencyKey, ReservationKey: reservationKey, PortfolioState: portfolio, Findings: append([]PolicyFinding{}, findings...), Actor: request.Actor, Note: request.Note}
	reservation.PayloadDigestSHA256 = digestStrings("auto_trading_reservation", request.StrategyApplicationID, request.ExchangeAccountID, request.Mode, request.EndpointMode, request.IdempotencyKey, reservationKey)
	workspace.AutoTradingRuns = appendOrReplaceAutoTradingRun(workspace.AutoTradingRuns, reservation, s.maxActions)
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return nil, nil, false, err
	}
	return &reservation, findings, true, nil
}

// autoTradingBlockedByReservationResult returns a non-mutating duplicate-reservation report.
func autoTradingBlockedByReservationResult(request AutoTradingKernelRequest, portfolio PortfolioState, reservation *AutoTradingRunRecord, findings []PolicyFinding) AutoTradingKernelResult {
	reservationKey := autoTradingReservationKey(request)
	return AutoTradingKernelResult{GeneratedAt: time.Now().UTC(), Allowed: false, Status: AutoTradingRunStatusBlocked, Mode: request.Mode, IdempotencyKey: request.IdempotencyKey, ReservationKey: reservationKey, Run: reservation, PortfolioState: portfolio, Findings: dedupePolicyFindings(findings), Checklist: autoTradingChecklist()}
}

// appendOrReplaceAutoTradingRun writes the newest version of a run while preserving ledger bounds.
func appendOrReplaceAutoTradingRun(runs []AutoTradingRunRecord, run AutoTradingRunRecord, maxRecords int) []AutoTradingRunRecord {
	for index := range runs {
		if runs[index].ID == run.ID {
			if run.CreatedAt.IsZero() {
				run.CreatedAt = runs[index].CreatedAt
			}
			runs[index] = run
			return runs
		}
	}
	runs = append([]AutoTradingRunRecord{run}, runs...)
	if maxRecords > 0 && len(runs) > maxRecords {
		runs = runs[:maxRecords]
	}
	return runs
}

// autoTradingReservationKey returns the deterministic namespace used for duplicate run suppression.
func autoTradingReservationKey(request AutoTradingKernelRequest) string {
	if request.IdempotencyKey == "" {
		return ""
	}
	return stableID("auto_trading_reservation", request.StrategyApplicationID, request.ExchangeAccountID, request.Mode, request.EndpointMode, request.IdempotencyKey)
}

// deriveAutoTradingIdempotencyKey creates a stable time-window key when the caller does not supply one.
func deriveAutoTradingIdempotencyKey(request AutoTradingKernelRequest, now time.Time) string {
	cooldown := request.RunCooldownSeconds
	if cooldown <= 0 {
		cooldown = AutoTradingDefaultRunCooldownSeconds
	}
	window := now.Unix() / int64(cooldown)
	return stableID("auto_trading_idempotency", request.StrategyApplicationID, request.ExchangeAccountID, request.Mode, request.EndpointMode, request.QuoteAsset, fmt.Sprintf("%d", window))
}

// normalizeAutoTradingIdempotencyKey trims unsafe key characters while preserving operator-readable namespaces.
func normalizeAutoTradingIdempotencyKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var builder strings.Builder
	builder.Grow(len(value))
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			builder.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			builder.WriteRune(r)
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '-' || r == '_' || r == '.' || r == ':':
			builder.WriteRune(r)
		}
		if builder.Len() >= 120 {
			break
		}
	}
	return builder.String()
}
