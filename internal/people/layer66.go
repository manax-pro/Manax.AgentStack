package people

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// SourceFactEditActionEdit replaces the value of an existing editable source fact.
	SourceFactEditActionEdit = "edit"
	// SourceFactEditActionDelete removes an existing editable source fact when the record remains valid.
	SourceFactEditActionDelete = "delete"
	// SourceFactEditConfirmationPhrase is the explicit operator phrase required before persistence.
	SourceFactEditConfirmationPhrase = "APPLY"
)

var sourceFactSecretPattern = regexp.MustCompile(`(?i)(seed|mnemonic|private[_ -]?key|secret[_ -]?phrase|api[_ -]?secret|api[_ -]?key|passphrase|bearer[_ -]?token|access[_ -]?token)`)

// SourceFactEditRequest describes a graph-originated handoff into the people-memory fact editor.
type SourceFactEditRequest struct {
	// RecordID identifies the people-memory record that owns the editable fact.
	RecordID string `json:"record_id"`
	// FactPath is the dotted or indexed fact path returned by the source-fact backlink panel.
	FactPath string `json:"fact_path"`
	// Action is edit or delete.
	Action string `json:"action"`
	// NewValue is the replacement scalar value for edit operations.
	NewValue string `json:"new_value,omitempty"`
	// Claim optionally replaces an ontology_claims[index] entry with a full structured claim.
	Claim *OntologyClaim `json:"claim,omitempty"`
	// ObjectID carries the source knowledge-graph node or edge id that triggered the handoff.
	ObjectID string `json:"object_id,omitempty"`
	// ExpectedPreviousValue optionally protects against stale browser tabs by comparing the current fact value before apply.
	ExpectedPreviousValue string `json:"expected_previous_value,omitempty"`
	// Actor identifies the local UI, CLI, importer, or review surface that requested the edit.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded human explanation for verification history.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for non-dry-run writes.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for non-dry-run writes.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
	// DryRun validates and previews the edit without changing the workspace.
	DryRun bool `json:"dry_run"`
}

// SourceFactEditResult records validation, before/after values, and the updated record after a handoff edit.
type SourceFactEditResult struct {
	// GeneratedAt is the UTC time when validation or persistence completed.
	GeneratedAt time.Time `json:"generated_at"`
	// DryRun reports whether the operation was preview-only.
	DryRun bool `json:"dry_run"`
	// Allowed reports whether validation permits the edit.
	Allowed bool `json:"allowed"`
	// Changed reports whether a non-dry-run edit changed the stored record.
	Changed bool `json:"changed"`
	// RecordID identifies the affected people-memory record.
	RecordID string `json:"record_id"`
	// FactPath is the normalized fact path that was validated or edited.
	FactPath string `json:"fact_path"`
	// Action is the normalized action that was validated or edited.
	Action string `json:"action"`
	// BeforeFact is the compact value observed before the edit.
	BeforeFact SourceFactValue `json:"before_fact"`
	// AfterFact is the compact value that would exist, or now exists, after the edit.
	AfterFact SourceFactValue `json:"after_fact,omitempty"`
	// BeforeRecord is the normalized source record before the edit.
	BeforeRecord PersonRecord `json:"before_record"`
	// AfterRecord is the normalized source record after validation or persistence.
	AfterRecord PersonRecord `json:"after_record"`
	// Findings contains deterministic blockers, warnings, and informational notes.
	Findings []SourceFactEditFinding `json:"findings"`
	// Explanation states the provenance and rebuild boundary of the operation.
	Explanation string `json:"explanation"`
}

// SourceFactValue renders one editable source fact in a stable machine-readable form.
type SourceFactValue struct {
	// FactPath is the path used by the editor and backlink panel.
	FactPath string `json:"fact_path"`
	// FactKind classifies the path as record_field, contact, date, preference, affiliation, ontology_facet, ontology_claim, or record.
	FactKind string `json:"fact_kind"`
	// DisplayText is a bounded human-readable rendering of the fact.
	DisplayText string `json:"display_text"`
	// Value is the scalar value edited by the handoff when applicable.
	Value string `json:"value,omitempty"`
	// ClaimKey identifies ontology claims independently of their array index.
	ClaimKey string `json:"claim_key,omitempty"`
	// Present reports whether the path resolved to a current fact.
	Present bool `json:"present"`
}

// SourceFactEditFinding describes one validation or audit message for source-fact handoff edits.
type SourceFactEditFinding struct {
	// Severity is blocker, warning, or info.
	Severity string `json:"severity"`
	// Code is a stable machine-readable finding identifier.
	Code string `json:"code"`
	// Message is the operator-facing explanation.
	Message string `json:"message"`
}

// ApplySourceFactEdit validates and optionally persists one exact source-fact edit from the Knowledge Graph panel.
func (s *Store) ApplySourceFactEdit(request SourceFactEditRequest) (SourceFactEditResult, error) {
	if s == nil {
		return SourceFactEditResult{}, errors.New("people store is disabled")
	}
	request = normalizeSourceFactEditRequest(request)
	now := time.Now().UTC()
	result := SourceFactEditResult{GeneratedAt: now, DryRun: request.DryRun, RecordID: request.RecordID, FactPath: request.FactPath, Action: request.Action, Explanation: "Source-fact handoff edits change the primary people-memory fact, then the Knowledge Graph must be rebuilt to verify graph impact."}
	if request.RecordID == "" {
		result.addFinding("blocker", "record_id_required", "record_id is required.")
		return result, errors.New("record_id is required")
	}
	if request.FactPath == "" {
		result.addFinding("blocker", "fact_path_required", "fact_path is required.")
		return result, errors.New("fact_path is required")
	}
	if request.Action != SourceFactEditActionEdit && request.Action != SourceFactEditActionDelete {
		result.addFinding("blocker", "unsupported_action", "source-fact handoff supports only edit and delete actions.")
		return result, errors.New("unsupported source fact edit action")
	}
	if !request.DryRun && (!request.Confirmed || request.ConfirmationPhrase != SourceFactEditConfirmationPhrase) {
		result.addFinding("blocker", "confirmation_required", "non-dry-run source-fact edits require confirmed=true and confirmation_phrase=APPLY.")
		return result, errors.New("source fact edit requires explicit APPLY confirmation")
	}
	if sourceFactEditContainsSecret(request) {
		result.addFinding("blocker", "secret_like_payload", "source-fact edits must not contain seed phrases, private keys, API secrets, or bearer tokens.")
		return result, errors.New("source fact edit contains raw secret material")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return result, err
	}
	idx := findRecordIndexByID(workspace.Records, request.RecordID)
	if idx < 0 {
		result.addFinding("blocker", "record_not_found", "record_id does not resolve to a current people-memory record.")
		return result, fmt.Errorf("people record %q not found", request.RecordID)
	}
	before := NormalizeRecord(workspace.Records[idx])
	result.BeforeRecord = before
	beforeFact, err := ReadSourceFactValue(before, request.FactPath)
	if err != nil {
		result.addFinding("blocker", "fact_path_not_found", err.Error())
		return result, err
	}
	result.BeforeFact = beforeFact
	if request.ExpectedPreviousValue != "" && request.ExpectedPreviousValue != beforeFact.Value {
		result.addFinding("blocker", "stale_previous_value", "the current fact value no longer matches expected_previous_value; refresh backlinks before applying.")
		return result, errors.New("source fact edit expected_previous_value mismatch")
	}
	after := before
	if err := applySourceFactEditToRecord(&after, request, now); err != nil {
		result.addFinding("blocker", "apply_failed", err.Error())
		return result, err
	}
	after = NormalizeRecord(after)
	if err := ValidateRecord(after); err != nil {
		result.addFinding("blocker", "record_validation_failed", err.Error())
		return result, err
	}
	result.AfterRecord = after
	if request.Action == SourceFactEditActionDelete {
		result.AfterFact = SourceFactValue{FactPath: request.FactPath, FactKind: beforeFact.FactKind, DisplayText: "deleted", Present: false}
	} else if afterFact, readErr := ReadSourceFactValue(after, request.FactPath); readErr == nil {
		result.AfterFact = afterFact
	}
	result.Allowed = true
	if request.DryRun {
		result.addFinding("info", "dry_run", "the source fact edit is valid but was not persisted.")
		return result, nil
	}
	if recordsEquivalent(before, after) {
		result.addFinding("info", "no_change", "the normalized source fact edit does not change the stored record.")
		result.AfterRecord = before
		return result, nil
	}
	workspace.Records[idx] = after
	workspace.UpdatedAt = now
	s.sortWorkspace(&workspace)
	if err := s.saveLocked(workspace); err != nil {
		return result, err
	}
	result.Changed = true
	result.addFinding("info", "persisted", "the source fact edit was persisted; rebuild the Knowledge Graph and review before/after impact.")
	return result, nil
}

// ReadSourceFactValue returns a compact editable value for one supported source-fact path.
func ReadSourceFactValue(record PersonRecord, path string) (SourceFactValue, error) {
	record = NormalizeRecord(record)
	path = strings.TrimSpace(path)
	switch path {
	case "record":
		return SourceFactValue{FactPath: path, FactKind: "record", DisplayText: record.DisplayName, Value: record.DisplayName, Present: true}, nil
	case "display_name":
		return sourceFactValue(path, "record_field", "display_name: "+record.DisplayName, record.DisplayName), nil
	case "profession":
		return sourceFactValue(path, "record_field", "profession: "+record.Profession, record.Profession), nil
	case "organization":
		return sourceFactValue(path, "record_field", "organization: "+record.Organization, record.Organization), nil
	case "position":
		return sourceFactValue(path, "record_field", "position: "+record.Position, record.Position), nil
	case "relationship_to_user":
		return sourceFactValue(path, "record_field", "relationship_to_user: "+record.RelationshipToUser, record.RelationshipToUser), nil
	case "importance_to_user":
		return sourceFactValue(path, "record_field", "importance_to_user: "+record.ImportanceToUser, record.ImportanceToUser), nil
	case "current_state":
		return sourceFactValue(path, "record_field", "current_state: "+record.CurrentState, record.CurrentState), nil
	case "status_summary":
		return sourceFactValue(path, "record_field", "status_summary: "+record.StatusSummary, record.StatusSummary), nil
	case "notes":
		return sourceFactValue(path, "record_field", "notes: "+record.Notes, record.Notes), nil
	case "legal_profile.jurisdiction":
		return sourceFactValue(path, "record_field", "legal_profile.jurisdiction: "+record.LegalProfile.Jurisdiction, record.LegalProfile.Jurisdiction), nil
	}
	base, index, ok := parseIndexedSourceFactPath(path)
	if !ok {
		return SourceFactValue{}, fmt.Errorf("unsupported source fact path %q", path)
	}
	switch base {
	case "legal_profile.market_orientation":
		if index < 0 || index >= len(record.LegalProfile.MarketOrientation) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		return sourceFactValue(path, "record_field", path+": "+record.LegalProfile.MarketOrientation[index], record.LegalProfile.MarketOrientation[index]), nil
	case "contacts":
		if index < 0 || index >= len(record.Contacts) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.Contacts[index]
		return sourceFactValue(path, "contact", item.Kind+":"+item.Label, item.Value), nil
	case "important_dates":
		if index < 0 || index >= len(record.ImportantDates) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.ImportantDates[index]
		return sourceFactValue(path, "date", item.Kind+":"+item.Date, item.Date), nil
	case "preferences":
		if index < 0 || index >= len(record.Preferences) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.Preferences[index]
		return sourceFactValue(path, "preference", item.Topic+":"+item.Value, item.Value), nil
	case "affiliations":
		if index < 0 || index >= len(record.Affiliations) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.Affiliations[index]
		return sourceFactValue(path, "affiliation", item.EntityName+" / "+item.Relation, item.EntityName), nil
	case "ontology_facets":
		if index < 0 || index >= len(record.OntologyFacets) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.OntologyFacets[index]
		return sourceFactValue(path, "ontology_facet", item.Kind+":"+item.Value, item.Value), nil
	case "ontology_claims":
		if index < 0 || index >= len(record.OntologyClaims) {
			return SourceFactValue{}, fmt.Errorf("source fact path %q is out of range", path)
		}
		item := record.OntologyClaims[index]
		value := sourceFactValue(path, "ontology_claim", item.Domain+"."+item.Field+" = "+item.Value, item.Value)
		value.ClaimKey = OntologyClaimKey(item)
		return value, nil
	}
	return SourceFactValue{}, fmt.Errorf("unsupported source fact path %q", path)
}

func normalizeSourceFactEditRequest(request SourceFactEditRequest) SourceFactEditRequest {
	request.RecordID = sanitizeID(request.RecordID)
	request.FactPath = strings.TrimSpace(request.FactPath)
	request.Action = strings.ToLower(strings.TrimSpace(request.Action))
	if request.Action == "" {
		request.Action = SourceFactEditActionEdit
	}
	request.NewValue = boundedHumanText(request.NewValue, 500)
	request.ObjectID = boundedHumanText(request.ObjectID, 160)
	request.ExpectedPreviousValue = boundedHumanText(request.ExpectedPreviousValue, 500)
	request.Actor = boundedHumanText(request.Actor, 80)
	request.Note = boundedHumanText(request.Note, 240)
	request.ConfirmationPhrase = strings.TrimSpace(request.ConfirmationPhrase)
	if request.Claim != nil {
		claims := normalizeOntologyClaims([]OntologyClaim{*request.Claim})
		if len(claims) > 0 {
			claim := claims[0]
			request.Claim = &claim
		} else {
			request.Claim = nil
		}
	}
	return request
}

func applySourceFactEditToRecord(record *PersonRecord, request SourceFactEditRequest, now time.Time) error {
	if record == nil {
		return errors.New("record is nil")
	}
	beforePath := request.FactPath
	if request.Action == SourceFactEditActionDelete && beforePath == "display_name" {
		return errors.New("display_name cannot be deleted from a record; delete the whole record instead")
	}
	if base, index, ok := parseIndexedSourceFactPath(beforePath); ok {
		return applyIndexedSourceFactEdit(record, base, index, request, now)
	}
	if request.Action == SourceFactEditActionDelete {
		return clearScalarSourceFact(record, beforePath, now, request)
	}
	return setScalarSourceFact(record, beforePath, request.NewValue, now, request)
}

func setScalarSourceFact(record *PersonRecord, path string, value string, now time.Time, request SourceFactEditRequest) error {
	value = boundedHumanText(value, 500)
	switch path {
	case "display_name":
		if value == "" {
			return errors.New("display_name cannot be empty")
		}
		record.DisplayName = boundedHumanText(value, 120)
	case "profession":
		record.Profession = boundedHumanText(value, 160)
	case "organization":
		record.Organization = boundedHumanText(value, 160)
	case "position":
		record.Position = boundedHumanText(value, 160)
	case "relationship_to_user":
		record.RelationshipToUser = normalizeLooseToken(value, 80)
	case "importance_to_user":
		record.ImportanceToUser = normalizeLooseToken(value, 64)
	case "current_state":
		record.CurrentState = normalizeLooseToken(value, 64)
	case "status_summary":
		record.StatusSummary = boundedHumanText(value, 400)
	case "notes":
		record.Notes = boundedText(value, 2000)
	case "legal_profile.jurisdiction":
		record.LegalProfile.Jurisdiction = boundedHumanText(value, 120)
	default:
		return fmt.Errorf("unsupported scalar source fact path %q", path)
	}
	stampSourceFactEdit(record, now, request)
	return nil
}

func clearScalarSourceFact(record *PersonRecord, path string, now time.Time, request SourceFactEditRequest) error {
	switch path {
	case "profession":
		record.Profession = ""
	case "organization":
		record.Organization = ""
	case "position":
		record.Position = ""
	case "relationship_to_user":
		record.RelationshipToUser = ""
	case "importance_to_user":
		record.ImportanceToUser = ""
	case "current_state":
		record.CurrentState = ""
	case "status_summary":
		record.StatusSummary = ""
	case "notes":
		record.Notes = ""
	case "legal_profile.jurisdiction":
		record.LegalProfile.Jurisdiction = ""
	default:
		return fmt.Errorf("source fact path %q cannot be deleted by the source-fact handoff", path)
	}
	stampSourceFactEdit(record, now, request)
	return nil
}

func applyIndexedSourceFactEdit(record *PersonRecord, base string, index int, request SourceFactEditRequest, now time.Time) error {
	if index < 0 {
		return errors.New("source fact index is negative")
	}
	delete := request.Action == SourceFactEditActionDelete
	value := request.NewValue
	switch base {
	case "legal_profile.market_orientation":
		if index >= len(record.LegalProfile.MarketOrientation) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.LegalProfile.MarketOrientation = removeStringAt(record.LegalProfile.MarketOrientation, index)
		} else {
			record.LegalProfile.MarketOrientation[index] = boundedHumanText(value, 80)
		}
	case "contacts":
		if index >= len(record.Contacts) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.Contacts = removeContactAt(record.Contacts, index)
		} else {
			record.Contacts[index].Value = boundedText(value, 240)
		}
	case "important_dates":
		if index >= len(record.ImportantDates) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.ImportantDates = removeImportantDateAt(record.ImportantDates, index)
		} else {
			record.ImportantDates[index].Date = boundedHumanText(value, 32)
		}
	case "preferences":
		if index >= len(record.Preferences) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.Preferences = removePreferenceAt(record.Preferences, index)
		} else {
			record.Preferences[index].Value = boundedHumanText(value, 180)
		}
	case "affiliations":
		if index >= len(record.Affiliations) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.Affiliations = removeAffiliationAt(record.Affiliations, index)
		} else {
			record.Affiliations[index].EntityName = boundedHumanText(value, 160)
		}
	case "ontology_facets":
		if index >= len(record.OntologyFacets) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.OntologyFacets = removeOntologyFacetAt(record.OntologyFacets, index)
		} else {
			record.OntologyFacets[index].Value = boundedHumanText(value, 180)
		}
	case "ontology_claims":
		if index >= len(record.OntologyClaims) {
			return fmt.Errorf("source fact path %q is out of range", request.FactPath)
		}
		if delete {
			record.OntologyClaims = removeOntologyClaimAt(record.OntologyClaims, index)
		} else if request.Claim != nil {
			claims := normalizeOntologyClaims([]OntologyClaim{*request.Claim})
			if len(claims) == 0 {
				return errors.New("replacement ontology claim is empty after normalization")
			}
			claims[0].LastSeenAt = now
			record.OntologyClaims[index] = claims[0]
		} else {
			record.OntologyClaims[index].Value = boundedHumanText(value, 240)
			record.OntologyClaims[index].Source = OntologyClaimSourceManual
			record.OntologyClaims[index].VerificationStatus = VerifiedStatus
			record.OntologyClaims[index].LastSeenAt = now
		}
	default:
		return fmt.Errorf("unsupported indexed source fact path %q", request.FactPath)
	}
	stampSourceFactEdit(record, now, request)
	return nil
}

func stampSourceFactEdit(record *PersonRecord, now time.Time, request SourceFactEditRequest) {
	record.UpdatedAt = now
	actor := nonEmptyString(request.Actor, "kg_source_fact_handoff")
	note := nonEmptyString(request.Note, "source-fact handoff "+request.Action+" "+request.FactPath)
	if request.ObjectID != "" {
		note += " from graph object " + request.ObjectID
	}
	record.VerificationStatus = DefaultVerificationStatus
	record.VerificationHistory = normalizeVerificationHistory(append(record.VerificationHistory, VerificationEvent{Timestamp: now, Status: DefaultVerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(note, 240)}))
	record.Evidence = normalizeEvidence(append(record.Evidence, EvidenceItem{Timestamp: now, Source: "kg_source_fact_handoff", Path: request.FactPath, TextPreview: boundedHumanText(note, 240)}))
}

func sourceFactValue(path string, kind string, text string, value string) SourceFactValue {
	return SourceFactValue{FactPath: path, FactKind: kind, DisplayText: boundedHumanText(text, 360), Value: boundedHumanText(value, 500), Present: strings.TrimSpace(value) != ""}
}

func parseIndexedSourceFactPath(path string) (string, int, bool) {
	path = strings.TrimSpace(path)
	open := strings.LastIndex(path, "[")
	if open <= 0 || !strings.HasSuffix(path, "]") {
		return "", 0, false
	}
	index, err := strconv.Atoi(path[open+1 : len(path)-1])
	if err != nil {
		return "", 0, false
	}
	return path[:open], index, true
}

func sourceFactEditContainsSecret(request SourceFactEditRequest) bool {
	values := []string{request.RecordID, request.FactPath, request.NewValue, request.ObjectID, request.ExpectedPreviousValue, request.Actor, request.Note}
	if request.Claim != nil {
		values = append(values, request.Claim.Domain, request.Claim.Field, request.Claim.Value, request.Claim.Unit, request.Claim.Qualifier, request.Claim.Source, request.Claim.Sensitivity)
	}
	for _, value := range values {
		if sourceFactSecretPattern.MatchString(value) || strings.Count(strings.TrimSpace(value), " ") >= 11 && strings.Contains(strings.ToLower(value), "seed") {
			return true
		}
	}
	return false
}

func recordsEquivalent(left PersonRecord, right PersonRecord) bool {
	left = NormalizeRecord(left)
	right = NormalizeRecord(right)
	left.UpdatedAt = time.Time{}
	right.UpdatedAt = time.Time{}
	left.VerificationHistory = nil
	right.VerificationHistory = nil
	left.Evidence = nil
	right.Evidence = nil
	return fmt.Sprintf("%#v", left) == fmt.Sprintf("%#v", right)
}

func (r *SourceFactEditResult) addFinding(severity string, code string, message string) {
	if r == nil {
		return
	}
	r.Findings = append(r.Findings, SourceFactEditFinding{Severity: severity, Code: code, Message: message})
}

func removeStringAt(items []string, index int) []string {
	return append(items[:index], items[index+1:]...)
}
func removeContactAt(items []ContactPoint, index int) []ContactPoint {
	return append(items[:index], items[index+1:]...)
}
func removeImportantDateAt(items []ImportantDate, index int) []ImportantDate {
	return append(items[:index], items[index+1:]...)
}
func removePreferenceAt(items []Preference, index int) []Preference {
	return append(items[:index], items[index+1:]...)
}
func removeAffiliationAt(items []Affiliation, index int) []Affiliation {
	return append(items[:index], items[index+1:]...)
}
func removeOntologyFacetAt(items []OntologyFacet, index int) []OntologyFacet {
	return append(items[:index], items[index+1:]...)
}
func removeOntologyClaimAt(items []OntologyClaim, index int) []OntologyClaim {
	return append(items[:index], items[index+1:]...)
}
