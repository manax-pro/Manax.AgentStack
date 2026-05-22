package people

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

const (
	// CalendarActionCreateBirthdayReminder identifies an explicit birthday-reminder creation request.
	CalendarActionCreateBirthdayReminder = "create_birthday_reminder"
	// CalendarActionRevokeBirthdayReminder identifies an explicit reversal of a previously confirmed reminder.
	CalendarActionRevokeBirthdayReminder = "revoke_birthday_reminder"
	// CalendarActionStatusConfirmed marks a reminder action that may be exported to local calendar tooling.
	CalendarActionStatusConfirmed = "confirmed"
	// CalendarActionStatusRevoked marks a reminder action that must no longer be exported to local calendar tooling.
	CalendarActionStatusRevoked = "revoked"
)

// CalendarActionRequest describes an explicit operator request to confirm or revoke a reminder action.
type CalendarActionRequest struct {
	// Action is confirm_birthday_reminder or revoke_birthday_reminder.
	Action string `json:"action"`
	// PersonID identifies the verified entity that owns a birthday reminder.
	PersonID string `json:"person_id,omitempty"`
	// Date optionally narrows confirmation to one birthday date when a record has several birthday-like dates.
	Date string `json:"date,omitempty"`
	// ActionID identifies an existing calendar action when revoking a confirmed operation.
	ActionID string `json:"action_id,omitempty"`
	// Actor identifies the UI, adapter, or local workflow responsible for the request.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation used in the reversible audit trail.
	Note string `json:"note,omitempty"`
}

// ConfirmBirthdayReminder records an explicit local confirmation for a verified birthday reminder candidate.
func (s *Store) ConfirmBirthdayReminder(personID string, date string, actor string, note string) (CalendarAction, error) {
	if s == nil {
		return CalendarAction{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return CalendarAction{}, err
	}
	action, changed, err := confirmBirthdayReminder(&workspace, personID, date, actor, note)
	if err != nil {
		return CalendarAction{}, err
	}
	if changed {
		if err := s.saveLocked(workspace); err != nil {
			return CalendarAction{}, err
		}
	}
	return action, nil
}

// RevokeCalendarAction records an explicit reversal for one previously confirmed local calendar action.
func (s *Store) RevokeCalendarAction(actionID string, actor string, note string) (CalendarAction, error) {
	if s == nil {
		return CalendarAction{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return CalendarAction{}, err
	}
	action, changed, err := revokeCalendarAction(&workspace, actionID, actor, note)
	if err != nil {
		return CalendarAction{}, err
	}
	if changed {
		if err := s.saveLocked(workspace); err != nil {
			return CalendarAction{}, err
		}
	}
	return action, nil
}

// CalendarActions returns a sorted copy of the durable reminder-action audit trail.
func (s *Store) CalendarActions() ([]CalendarAction, error) {
	if s == nil {
		return nil, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	return calendarActionsSnapshot(workspace), nil
}

// ExportConfirmedBirthdayRemindersICS encodes only explicitly confirmed and non-revoked birthday reminders.
func ExportConfirmedBirthdayRemindersICS(workspace Workspace, productID string) string {
	workspace.ensure()
	active := activeCalendarActions(workspace)
	var builder strings.Builder
	builder.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:")
	builder.WriteString(icsText(nonEmptyString(productID, "-//Manax//AgentStack//EN")))
	builder.WriteString("\r\nCALSCALE:GREGORIAN\r\n")
	for _, action := range active {
		if action.Action != CalendarActionCreateBirthdayReminder || action.Status != CalendarActionStatusConfirmed || !validISODate(action.Date) {
			continue
		}
		date := strings.ReplaceAll(action.Date, "-", "")
		builder.WriteString("BEGIN:VEVENT\r\n")
		builder.WriteString("UID:")
		builder.WriteString(icsText(action.UID))
		builder.WriteString("\r\nSUMMARY:")
		builder.WriteString(icsText("Birthday: " + action.DisplayName))
		builder.WriteString("\r\nDTSTART;VALUE=DATE:")
		builder.WriteString(date)
		builder.WriteString("\r\nRRULE:FREQ=YEARLY\r\nTRANSP:TRANSPARENT\r\nEND:VEVENT\r\n")
	}
	builder.WriteString("END:VCALENDAR\r\n")
	return builder.String()
}

func confirmBirthdayReminder(workspace *Workspace, personID string, date string, actor string, note string) (CalendarAction, bool, error) {
	workspace.ensure()
	personID = strings.TrimSpace(personID)
	date = strings.TrimSpace(date)
	if personID == "" {
		return CalendarAction{}, false, errors.New("person_id is required")
	}
	var record *PersonRecord
	for index := range workspace.Records {
		if workspace.Records[index].ID == personID {
			record = &workspace.Records[index]
			break
		}
	}
	if record == nil {
		return CalendarAction{}, false, fmt.Errorf("person record not found: %s", personID)
	}
	if record.VerificationStatus != VerifiedStatus {
		return CalendarAction{}, false, errors.New("birthday reminders require a verified entity record")
	}
	if !record.PrivacyPolicy.ReminderAllowed {
		return CalendarAction{}, false, errors.New("birthday reminders require privacy_policy.reminder_allowed")
	}
	reminder, err := reminderFromRecord(*record, date)
	if err != nil {
		return CalendarAction{}, false, err
	}
	for _, existing := range activeCalendarActions(*workspace) {
		if existing.PersonID == reminder.PersonID && existing.Date == reminder.Date && existing.Action == CalendarActionCreateBirthdayReminder {
			return existing, false, nil
		}
	}
	now := time.Now().UTC()
	action := CalendarAction{ID: deterministicTextID("cal", reminder.PersonID, reminder.Date, now.Format(time.RFC3339Nano)), CreatedAt: now, UpdatedAt: now, Action: CalendarActionCreateBirthdayReminder, Status: CalendarActionStatusConfirmed, PersonID: reminder.PersonID, DisplayName: reminder.DisplayName, Date: reminder.Date, UID: reminder.UID, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(note, 500)}
	workspace.CalendarActions = append(workspace.CalendarActions, action)
	workspace.UpdatedAt = now
	return action, true, nil
}

func revokeCalendarAction(workspace *Workspace, actionID string, actor string, note string) (CalendarAction, bool, error) {
	workspace.ensure()
	actionID = strings.TrimSpace(actionID)
	if actionID == "" {
		return CalendarAction{}, false, errors.New("action_id is required")
	}
	now := time.Now().UTC()
	for index := range workspace.CalendarActions {
		if workspace.CalendarActions[index].ID != actionID {
			continue
		}
		if workspace.CalendarActions[index].Status == CalendarActionStatusRevoked {
			return workspace.CalendarActions[index], false, nil
		}
		workspace.CalendarActions[index].Status = CalendarActionStatusRevoked
		workspace.CalendarActions[index].UpdatedAt = now
		workspace.CalendarActions[index].Actor = boundedHumanText(actor, 80)
		workspace.CalendarActions[index].Note = boundedHumanText(note, 500)
		reversal := workspace.CalendarActions[index]
		reversal.ID = deterministicTextID("cal-rev", actionID, now.Format(time.RFC3339Nano))
		reversal.CreatedAt = now
		reversal.UpdatedAt = now
		reversal.Action = CalendarActionRevokeBirthdayReminder
		reversal.Status = CalendarActionStatusRevoked
		reversal.ReversalOf = actionID
		workspace.CalendarActions = append(workspace.CalendarActions, reversal)
		workspace.UpdatedAt = now
		return workspace.CalendarActions[index], true, nil
	}
	return CalendarAction{}, false, fmt.Errorf("calendar action not found: %s", actionID)
}

func reminderFromRecord(record PersonRecord, date string) (BirthdayReminder, error) {
	for _, item := range record.ImportantDates {
		if item.Kind != "birthday" || !item.ReminderEnabled || !validISODate(item.Date) {
			continue
		}
		if date != "" && item.Date != date {
			continue
		}
		displayName := record.DisplayName
		if strings.TrimSpace(displayName) == "" {
			displayName = displayNameFromRecord(record)
		}
		return BirthdayReminder{PersonID: record.ID, DisplayName: displayName, Date: item.Date, UID: deterministicTextID("birthday", record.ID, item.Date) + "@manax.local"}, nil
	}
	return BirthdayReminder{}, errors.New("verified reminder-enabled birthday date not found")
}

func activeCalendarActions(workspace Workspace) []CalendarAction {
	revoked := map[string]struct{}{}
	for _, action := range workspace.CalendarActions {
		if action.Status == CalendarActionStatusRevoked {
			revoked[action.ID] = struct{}{}
			if action.ReversalOf != "" {
				revoked[action.ReversalOf] = struct{}{}
			}
		}
	}
	result := make([]CalendarAction, 0, len(workspace.CalendarActions))
	seen := map[string]struct{}{}
	for _, action := range workspace.CalendarActions {
		if action.Action != CalendarActionCreateBirthdayReminder || action.Status != CalendarActionStatusConfirmed {
			continue
		}
		if _, blocked := revoked[action.ID]; blocked {
			continue
		}
		key := action.PersonID + "\x00" + action.Date
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, action)
	}
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].Date == result[right].Date {
			return result[left].DisplayName < result[right].DisplayName
		}
		return result[left].Date < result[right].Date
	})
	return result
}

func calendarActionsSnapshot(workspace Workspace) []CalendarAction {
	workspace.ensure()
	result := append([]CalendarAction(nil), workspace.CalendarActions...)
	sort.SliceStable(result, func(left int, right int) bool {
		if result[left].CreatedAt.Equal(result[right].CreatedAt) {
			return result[left].ID < result[right].ID
		}
		return result[left].CreatedAt.Before(result[right].CreatedAt)
	})
	return result
}
