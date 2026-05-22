package people

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"manax/agent-stack/internal/fileops"
)

const (
	// EntityKindPerson identifies a natural person record.
	EntityKindPerson = "person"
	// EntityKindCompany identifies a commercial company, legal entity, or business group.
	EntityKindCompany = "company"
	// EntityKindOrganization identifies a non-person organization that does not fit a narrower kind.
	EntityKindOrganization = "organization"
	// EntityKindInstitution identifies a public, educational, cultural, or formal institution.
	EntityKindInstitution = "institution"
	// EntityKindCommunity identifies a club, community, association, or informal group.
	EntityKindCommunity = "community"
	// EntityKindGovernment identifies a state, municipal, regulatory, or public-administration body.
	EntityKindGovernment = "government"
	// EntityKindUnknown preserves imported records whose ontology kind must still be reviewed.
	EntityKindUnknown = "unknown"

	// DefaultVerificationStatus is assigned to records created by the conversation extractor before operator review.
	DefaultVerificationStatus = "needs_review"
	// VerifiedStatus is used for records that the operator has explicitly confirmed in the Web UI.
	VerifiedStatus = "verified"
	// RejectedStatus is used for records that should remain visible as rejected extraction candidates instead of being silently lost.
	RejectedStatus = "rejected"
)

var (
	// emailPattern finds RFC-like email addresses in redacted conversation text before the stricter net/mail parser is applied.
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	// isoDatePattern finds ISO dates used for birthdays and other important dates.
	isoDatePattern = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}\b`)
	// labeledNamePattern finds conservative English and Russian name labels near personal data fields.
	labeledNamePattern = regexp.MustCompile(`(?i)(?:name|имя|контакт|person|человек)\s*[:=]\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})`)
	// birthdayPattern finds conservative birthday statements in English and Russian.
	birthdayPattern = regexp.MustCompile(`(?i)(?:birthday|birth date|день рождения|дата рождения)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=\-]?\s*(\d{4}-\d{2}-\d{2})`)
	// professionPattern finds explicitly labeled occupations without inferring from incidental text.
	professionPattern = regexp.MustCompile(`(?i)(?:profession|job|occupation|профессия|работает как|должность)\s*[:=]\s*([\p{L}\p{N}][\p{L}\p{N}\p{M}''\- /,.]{1,120})`)
	// organizationPattern finds explicitly labeled companies, organizations, institutions, communities, and agencies.
	organizationPattern = regexp.MustCompile(`(?i)(company|organization|organisation|institution|community|club|business group|agency|authority|ministry|компания|организация|учреждение|сообщество|клуб|бизнес[- ]?группа|агентство|министерство|инстанция)\s*[:=]\s*([\p{L}\p{N}][\p{L}\p{N}\p{M}''\- &.,/()]{1,160})`)
	// relationshipPattern finds explicit relationship labels between a mentioned person and the current user.
	relationshipPattern = regexp.MustCompile(`(?i)(?:relationship|relation|отношение|связь|родство|кем приходится)\s*(?:to user|к пользователю|для меня)?\s*[:=]\s*([\p{L}\p{M}_\- /]{2,80})`)
	// jurisdictionPattern finds explicitly labeled jurisdiction values for non-person entities.
	jurisdictionPattern = regexp.MustCompile(`(?i)(?:jurisdiction|юрисдикция)\s*[:=]\s*([\p{L}\p{N}][\p{L}\p{N}\p{M}''\- /,.]{1,120})`)
	// marketPattern finds explicitly labeled market-orientation values for organizations and companies.
	marketPattern = regexp.MustCompile(`(?i)(?:market|markets|рынок|рынки)\s*[:=]\s*([\p{L}\p{N}][\p{L}\p{N}\p{M}''\- /,.]{1,160})`)
	// preferencePattern finds explicitly labeled preferences without converting incidental statements into durable memory.
	preferencePattern = regexp.MustCompile(`(?i)(?:preference|предпочтение)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([\p{L}\p{N}_\- /]{1,64})\s*[:=,-]\s*([^\n\r]{2,240})`)
	// socialPattern finds explicitly labeled social handles or profile URLs.
	socialPattern = regexp.MustCompile(`(?i)(?:social|profile|account|соцсеть|профиль|аккаунт)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([A-Za-z0-9_.-]{2,40}|https?://[^\s]+)`)
)

// ContactPoint stores one operator-reviewable way to contact a person.
type ContactPoint struct {
	// Kind identifies the channel, for example email, phone, telegram, whatsapp, signal, or other.
	Kind string `json:"kind"`
	// Value stores the redacted or raw contact value according to the local privacy policy chosen by the operator.
	Value string `json:"value"`
	// Label is an optional human label such as work, personal, assistant, or emergency.
	Label string `json:"label,omitempty"`
	// Verified records whether the operator has explicitly confirmed that this contact point is usable.
	Verified bool `json:"verified"`
}

// SocialAccount stores one social-network or messenger profile reference for a person.
type SocialAccount struct {
	// Provider is the normalized platform name, for example linkedin, github, x, facebook, instagram, telegram, or vk.
	Provider string `json:"provider"`
	// Handle is the public handle, username, profile URL, or account identifier.
	Handle string `json:"handle"`
	// URL is an optional canonical HTTPS profile URL when known.
	URL string `json:"url,omitempty"`
	// Verified records whether the operator has explicitly confirmed the account.
	Verified bool `json:"verified"`
}

// ImportantDate stores a birthday, anniversary, deadline, or other person-related date.
type ImportantDate struct {
	// Kind classifies the date, for example birthday, anniversary, reminder, or custom.
	Kind string `json:"kind"`
	// Date is an ISO-8601 date string. Partial natural-language dates are intentionally not persisted as normalized dates.
	Date string `json:"date"`
	// Label is a human-readable explanation displayed in the People UI.
	Label string `json:"label,omitempty"`
	// ReminderEnabled records whether the agent may create a reminder after explicit operator confirmation.
	ReminderEnabled bool `json:"reminder_enabled"`
}

// Preference stores one explicit person-specific preference with provenance and review status.
type Preference struct {
	// Topic identifies the preference domain, for example food, travel, communication, gifts, work, or scheduling.
	Topic string `json:"topic"`
	// Value stores the explicit preference statement after normalization and length bounding.
	Value string `json:"value"`
	// Confidence is a bounded extraction confidence score, not a factual certainty.
	Confidence float64 `json:"confidence"`
	// Source explains where the preference came from, for example manual, conversation_heuristic, or imported.
	Source string `json:"source"`
}

// OntologyFacet stores one typed category, capability, property, market, jurisdiction, or other ontology tag.
type OntologyFacet struct {
	// Kind is the normalized facet namespace, for example market, jurisdiction, capability, community, or risk.
	Kind string `json:"kind"`
	// Value is the human-readable facet value shown in the entity registry and graph search UI.
	Value string `json:"value"`
	// Weight is a bounded local importance weight derived from explicit operator input or reviewed evidence.
	Weight float64 `json:"weight"`
	// Confidence is a bounded extraction or review confidence score, not a factual-certainty claim.
	Confidence float64 `json:"confidence"`
	// Source identifies the extractor, importer, or manual UI workflow that created the facet.
	Source string `json:"source"`
}

// Affiliation stores an explicit relation between the current record and another organization, community, or person.
type Affiliation struct {
	// EntityName is the display name of the linked entity before graph canonicalization.
	EntityName string `json:"entity_name"`
	// EntityKind is the coarse ontology kind of the linked entity, for example company, institution, community, or person.
	EntityKind string `json:"entity_kind,omitempty"`
	// Role is the explicit role held by the current entity in the linked entity.
	Role string `json:"role,omitempty"`
	// Relation is the explicit relationship predicate, for example works_at, owns, member_of, partner_of, or regulates.
	Relation string `json:"relation,omitempty"`
	// Confidence is a bounded confidence score attached to the affiliation evidence.
	Confidence float64 `json:"confidence"`
	// Source identifies where the affiliation came from, for example manual or conversation_heuristic.
	Source string `json:"source,omitempty"`
}

// OrganizationProfile stores structured non-person details for companies, institutions, communities, and public bodies.
type OrganizationProfile struct {
	// LegalName is the registered or formal name when it differs from the display name.
	LegalName string `json:"legal_name,omitempty"`
	// EntityType is a reviewed legal or social type, for example LLC, university, regulator, club, DAO, or nonprofit.
	EntityType string `json:"entity_type,omitempty"`
	// Jurisdiction is the explicitly stated legal, fiscal, or operating jurisdiction.
	Jurisdiction string `json:"jurisdiction,omitempty"`
	// ActivitySummary describes what the organization does without claiming verified financial facts.
	ActivitySummary string `json:"activity_summary,omitempty"`
	// MarketOrientation lists reviewed markets, regions, industries, or customer segments.
	MarketOrientation []string `json:"market_orientation,omitempty"`
	// SuccessSignals stores explicit non-secret success indicators such as growth, adoption, awards, or reputation.
	SuccessSignals []string `json:"success_signals,omitempty"`
	// RiskSignals stores explicit non-secret risk indicators such as litigation, sanctions, dependency, or instability.
	RiskSignals []string `json:"risk_signals,omitempty"`
	// RevenueModel describes how the organization is said to earn money when explicitly known.
	RevenueModel string `json:"revenue_model,omitempty"`
}

// VerificationEvent records one review workflow decision so operators can audit why a record is trusted or rejected.
type VerificationEvent struct {
	// Timestamp is the UTC time when the review decision or status transition was recorded.
	Timestamp time.Time `json:"timestamp"`
	// Status is the resulting verification status after the transition.
	Status string `json:"status"`
	// Actor identifies the local UI, importer, or extractor responsible for the transition.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded human explanation for the transition.
	Note string `json:"note,omitempty"`
}

// PrivacyPolicy stores local retention and sensitivity metadata for one personal-memory record.
type PrivacyPolicy struct {
	// Sensitivity is a local handling label such as normal, personal, contact, confidential, or restricted.
	Sensitivity string `json:"sensitivity,omitempty"`
	// Retention is an operator-facing retention label such as keep, review_30d, review_1y, or erase_on_request.
	Retention string `json:"retention,omitempty"`
	// FieldRetention maps structured field groups to retention labels such as keep, review_30d, review_1y, or erase_on_request.
	FieldRetention map[string]string `json:"field_retention,omitempty"`
	// ExportAllowed records whether this record may be included in local exports after explicit operator action.
	ExportAllowed bool `json:"export_allowed"`
	// ReminderAllowed records whether verified important dates may be handed to the reminder subsystem.
	ReminderAllowed bool `json:"reminder_allowed"`
}

// EvidenceItem preserves compact provenance for a person-memory field without duplicating a full conversation transcript.
type EvidenceItem struct {
	// Timestamp is the UTC time when the evidence was recorded.
	Timestamp time.Time `json:"timestamp"`
	// RequestID correlates extracted evidence with the audit-log request record.
	RequestID string `json:"request_id,omitempty"`
	// Path is the WebUI route that produced the observed text.
	Path string `json:"path,omitempty"`
	// Source describes the extractor or UI action that produced this evidence.
	Source string `json:"source"`
	// TextPreview is a bounded redacted snippet used for operator verification.
	TextPreview string `json:"text_preview,omitempty"`
}

// PersonRecord stores a reviewable local contact, relationship, and preference profile.
type PersonRecord struct {
	// ID is a stable local identifier generated from durable entity attributes when absent.
	ID string `json:"id"`
	// EntityKind classifies the record as person, company, organization, institution, community, government, or unknown.
	EntityKind string `json:"entity_kind"`
	// CreatedAt is the UTC time when the record first entered the workspace.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the record was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// DisplayName is the preferred full name shown in the Web UI.
	DisplayName string `json:"display_name"`
	// GivenName is the optional first or given name.
	GivenName string `json:"given_name,omitempty"`
	// FamilyName is the optional last or family name.
	FamilyName string `json:"family_name,omitempty"`
	// Age is an explicitly supplied age. It is not computed from ambiguous natural-language text.
	Age int `json:"age,omitempty"`
	// Profession is an explicitly supplied profession or occupation.
	Profession string `json:"profession,omitempty"`
	// Organization is an explicitly supplied company, institution, or community name.
	Organization string `json:"organization,omitempty"`
	// Position is an explicitly supplied role or position in an organization.
	Position string `json:"position,omitempty"`
	// RelationshipToUser is an explicit relationship label such as colleague, friend, spouse, parent, or client.
	RelationshipToUser string `json:"relationship_to_user,omitempty"`
	// ImportanceToUser is an explicit local importance label such as low, normal, high, critical, or watch.
	ImportanceToUser string `json:"importance_to_user,omitempty"`
	// CurrentState is a reviewed current-status label such as active, inactive, uncertain, needs_followup, or archived.
	CurrentState string `json:"current_state,omitempty"`
	// StatusSummary stores a bounded human explanation of the current state or importance.
	StatusSummary string `json:"status_summary,omitempty"`
	// LegalProfile stores structured company, organization, institution, community, or government-body details.
	LegalProfile OrganizationProfile `json:"legal_profile,omitempty"`
	// Affiliations stores explicit links to organizations, communities, legal entities, or other persons.
	Affiliations []Affiliation `json:"affiliations,omitempty"`
	// OntologyFacets stores reviewable categories, properties, jurisdictions, markets, capabilities, risks, and other facets.
	OntologyFacets []OntologyFacet `json:"ontology_facets,omitempty"`
	// OntologyClaims stores generic typed property claims for fields that do not justify another first-class struct.
	OntologyClaims []OntologyClaim `json:"ontology_claims,omitempty"`
	// Tags contains operator-visible filter labels that do not fit a narrower structured field.
	Tags []string `json:"tags,omitempty"`
	// PrivacyPolicy stores per-record retention and sensitivity handling metadata.
	PrivacyPolicy PrivacyPolicy `json:"privacy_policy,omitempty"`
	// VerificationHistory records status transitions and review notes for explainable memory governance.
	VerificationHistory []VerificationEvent `json:"verification_history,omitempty"`
	// Notes contains operator-authored context that does not fit more structured fields.
	Notes string `json:"notes,omitempty"`
	// Contacts contains verified or review-pending email, phone, and messenger addresses.
	Contacts []ContactPoint `json:"contacts,omitempty"`
	// SocialAccounts contains social-network and public-profile handles.
	SocialAccounts []SocialAccount `json:"social_accounts,omitempty"`
	// ImportantDates contains birthdays and other dates eligible for reminder creation after confirmation.
	ImportantDates []ImportantDate `json:"important_dates,omitempty"`
	// Preferences contains explicit person-specific preferences.
	Preferences []Preference `json:"preferences,omitempty"`
	// Evidence contains bounded provenance for manual and heuristic changes.
	Evidence []EvidenceItem `json:"evidence,omitempty"`
	// VerificationStatus is needs_review, verified, or rejected.
	VerificationStatus string `json:"verification_status"`
	// Confidence is a bounded extraction confidence score. Manual records should use 1.0.
	Confidence float64 `json:"confidence"`
	// Source is manual, conversation_heuristic, imported, or another configured source label.
	Source string `json:"source"`
}

// Workspace is the durable private JSON document managed by Store.
type Workspace struct {
	// Version identifies the on-disk schema for future migrations.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the people workspace was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when any person record was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Records contains local people, contact, relationship, and preference records.
	Records []PersonRecord `json:"records"`
	// CalendarActions contains explicit local reminder confirmations and reversals.
	CalendarActions []CalendarAction `json:"calendar_actions,omitempty"`
	// ProviderActions contains user-confirmed provider-backed action records prepared by the local confirmation policy.
	ProviderActions []ProviderActionRecord `json:"provider_actions,omitempty"`
	// CorpusAnnotations contains operator-reviewed duplicate-linking pair labels used by regression fixtures.
	CorpusAnnotations []EntityLinkAnnotation `json:"corpus_annotations,omitempty"`
}

// Summary returns compact counters for the People UI and status endpoint.
func (w Workspace) Summary() map[string]any {
	byStatus := map[string]int{}
	byKind := map[string]int{}
	contacts := 0
	dates := 0
	preferences := 0
	facets := 0
	claims := 0
	affiliations := 0
	for _, record := range w.Records {
		status := strings.TrimSpace(record.VerificationStatus)
		if status == "" {
			status = DefaultVerificationStatus
		}
		byStatus[status]++
		kind := strings.TrimSpace(record.EntityKind)
		if kind == "" {
			kind = EntityKindPerson
		}
		byKind[kind]++
		contacts += len(record.Contacts)
		dates += len(record.ImportantDates)
		preferences += len(record.Preferences)
		facets += len(record.OntologyFacets)
		claims += len(record.OntologyClaims)
		affiliations += len(record.Affiliations)
	}
	return map[string]any{"version": w.Version, "updated_at": w.UpdatedAt, "total": len(w.Records), "by_status": byStatus, "by_kind": byKind, "contacts": contacts, "important_dates": dates, "preferences": preferences, "ontology_facets": facets, "ontology_claims": claims, "affiliations": affiliations, "calendar_actions": len(w.CalendarActions), "provider_actions": len(w.ProviderActions), "corpus_annotations": len(w.CorpusAnnotations)}
}

// DuplicateCandidate describes a likely pair or cluster of records that an operator may merge after review.
type DuplicateCandidate struct {
	// PrimaryID is the best current target record for a merge operation.
	PrimaryID string `json:"primary_id"`
	// DuplicateIDs contains possible duplicates that can be merged into PrimaryID after operator approval.
	DuplicateIDs []string `json:"duplicate_ids"`
	// Score is a deterministic similarity score in the [0,1] range.
	Score float64 `json:"score"`
	// Reasons explains the non-secret signals that produced the duplicate suggestion.
	Reasons []string `json:"reasons"`
	// Records contains the involved normalized records so the Web UI can render a review card without a second round trip.
	Records []PersonRecord `json:"records"`
}

// BirthdayReminder is a verified reminder candidate derived from an important birthday date.
type BirthdayReminder struct {
	// PersonID is the verified record that owns the reminder candidate.
	PersonID string `json:"person_id"`
	// DisplayName is the human-readable person label used in the calendar summary.
	DisplayName string `json:"display_name"`
	// Date is the ISO date originally stored in the verified important-date record.
	Date string `json:"date"`
	// UID is the stable iCalendar event identifier for this birthday reminder.
	UID string `json:"uid"`
}

// CalendarAction stores one explicit local reminder-adapter operation and its reversible audit state.
type CalendarAction struct {
	// ID is the stable local identifier for this confirmed or revoked reminder operation.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the operation was first recorded.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the operation status last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Action describes the intended external calendar operation, for example create_birthday_reminder.
	Action string `json:"action"`
	// Status is confirmed, revoked, or failed. Only confirmed non-revoked actions are exported to confirmed ICS.
	Status string `json:"status"`
	// PersonID is the verified entity record that owns the reminder.
	PersonID string `json:"person_id"`
	// DisplayName is copied from the source record for audit readability after future edits.
	DisplayName string `json:"display_name"`
	// Date is the ISO date associated with the birthday reminder.
	Date string `json:"date"`
	// UID is the stable iCalendar UID used when exporting this confirmed operation.
	UID string `json:"uid"`
	// Actor identifies the UI, importer, or future adapter that confirmed or revoked the action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded operator explanation for the action.
	Note string `json:"note,omitempty"`
	// ReversalOf points to the original action ID when this record represents an explicit reversal.
	ReversalOf string `json:"reversal_of,omitempty"`
}

// Store serializes access to the private people-memory workspace.
type Store struct {
	// path is the private JSON file containing people records.
	path string
	// maxRecords bounds accidental growth caused by repeated extraction loops.
	maxRecords int
	// mu serializes read-modify-write operations and atomic file replacement.
	mu sync.Mutex
}

// NewStore creates a private people-memory store without overwriting an existing file.
func NewStore(path string, maxRecords int) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("people workspace path is empty")
	}
	if maxRecords <= 0 {
		maxRecords = 5000
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create people workspace directory: %w", err)
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		workspace := newWorkspace()
		data, marshalErr := json.MarshalIndent(workspace, "", "  ")
		if marshalErr != nil {
			return nil, marshalErr
		}
		if writeErr := fileops.WriteFileAtomic(path, append(data, '\n'), 0o600); writeErr != nil {
			return nil, writeErr
		}
	} else if err != nil {
		return nil, fmt.Errorf("failed to inspect people workspace: %w", err)
	}
	return &Store{path: path, maxRecords: maxRecords}, nil
}

// Snapshot returns a normalized copy of the people workspace.
func (s *Store) Snapshot() (Workspace, error) {
	if s == nil {
		return newWorkspace(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// Upsert creates or updates one person record and returns the stored item.
func (s *Store) Upsert(record PersonRecord) (PersonRecord, error) {
	if s == nil {
		return PersonRecord{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PersonRecord{}, err
	}
	stored, changed, err := upsertRecord(&workspace, record, s.maxRecords)
	if err != nil {
		return PersonRecord{}, err
	}
	if changed {
		workspace.UpdatedAt = time.Now().UTC()
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return PersonRecord{}, err
		}
	}
	return stored, nil
}

// Delete removes a person record by ID and reports whether it existed.
func (s *Store) Delete(id string) (bool, error) {
	if s == nil {
		return false, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	id = sanitizeID(id)
	records := workspace.Records[:0]
	deleted := false
	for _, item := range workspace.Records {
		if item.ID == id {
			deleted = true
			continue
		}
		records = append(records, item)
	}
	workspace.Records = records
	if deleted {
		workspace.UpdatedAt = time.Now().UTC()
		return true, s.saveLocked(workspace)
	}
	return false, nil
}

// Review changes one record verification status while preserving a durable review history entry.
func (s *Store) Review(id string, status string, actor string, note string) (PersonRecord, error) {
	if s == nil {
		return PersonRecord{}, errors.New("people store is disabled")
	}
	status = normalizeVerificationStatus(status)
	id = sanitizeID(id)
	if id == "" {
		return PersonRecord{}, errors.New("id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PersonRecord{}, err
	}
	for index := range workspace.Records {
		if workspace.Records[index].ID != id {
			continue
		}
		now := time.Now().UTC()
		workspace.Records[index].VerificationStatus = status
		workspace.Records[index].UpdatedAt = now
		workspace.Records[index].VerificationHistory = normalizeVerificationHistory(append(workspace.Records[index].VerificationHistory, VerificationEvent{Timestamp: now, Status: status, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(note, 240)}))
		stored := workspace.Records[index]
		workspace.UpdatedAt = now
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return PersonRecord{}, err
		}
		return stored, nil
	}
	return PersonRecord{}, errors.New("people record not found")
}

// DuplicateCandidates returns bounded, reviewable merge suggestions without changing the workspace.
func (s *Store) DuplicateCandidates(limit int) ([]DuplicateCandidate, error) {
	if s == nil {
		return nil, errors.New("people store is disabled")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	return FindDuplicateCandidates(workspace, limit), nil
}

// Merge combines explicitly selected duplicate records into one primary record and removes the duplicates.
func (s *Store) Merge(primaryID string, duplicateIDs []string, actor string, note string) (PersonRecord, error) {
	if s == nil {
		return PersonRecord{}, errors.New("people store is disabled")
	}
	primaryID = sanitizeID(primaryID)
	if primaryID == "" {
		return PersonRecord{}, errors.New("primary_id is required")
	}
	cleanDuplicates := make([]string, 0, len(duplicateIDs))
	for _, id := range duplicateIDs {
		id = sanitizeID(id)
		if id != "" && id != primaryID {
			cleanDuplicates = append(cleanDuplicates, id)
		}
	}
	if len(cleanDuplicates) == 0 {
		return PersonRecord{}, errors.New("duplicate_ids are required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PersonRecord{}, err
	}
	primaryIndex := -1
	duplicateSet := map[string]struct{}{}
	for _, id := range cleanDuplicates {
		duplicateSet[id] = struct{}{}
	}
	for index := range workspace.Records {
		if workspace.Records[index].ID == primaryID {
			primaryIndex = index
			break
		}
	}
	if primaryIndex < 0 {
		return PersonRecord{}, errors.New("primary people record not found")
	}
	merged := workspace.Records[primaryIndex]
	foundDuplicates := 0
	remaining := make([]PersonRecord, 0, len(workspace.Records))
	for _, record := range workspace.Records {
		if record.ID == primaryID {
			continue
		}
		if _, ok := duplicateSet[record.ID]; ok {
			merged = mergeRecords(merged, record)
			foundDuplicates++
			continue
		}
		remaining = append(remaining, record)
	}
	if foundDuplicates == 0 {
		return PersonRecord{}, errors.New("no duplicate records were found")
	}
	now := time.Now().UTC()
	merged.ID = primaryID
	merged.UpdatedAt = now
	merged.VerificationHistory = normalizeVerificationHistory(append(merged.VerificationHistory, VerificationEvent{Timestamp: now, Status: merged.VerificationStatus, Actor: boundedHumanText(actor, 80), Note: boundedHumanText(nonEmptyString(note, "merged duplicate records"), 240)}))
	remaining = append(remaining, NormalizeRecord(merged))
	workspace.Records = remaining
	workspace.UpdatedAt = now
	s.sortWorkspace(&workspace)
	if err := s.saveLocked(workspace); err != nil {
		return PersonRecord{}, err
	}
	return NormalizeRecord(merged), nil
}

// ObserveText extracts conservative review-pending entity records from one redacted conversation body.
func (s *Store) ObserveText(requestID string, path string, text string) ([]PersonRecord, error) {
	return s.ObserveTextFiltered(requestID, path, text, 0)
}

// ObserveTextFiltered extracts review-pending entity records whose confidence reaches the supplied minimum before persistence.
func (s *Store) ObserveTextFiltered(requestID string, path string, text string, minConfidence float64) ([]PersonRecord, error) {
	if s == nil || strings.TrimSpace(text) == "" {
		return nil, nil
	}
	threshold := clamp01(minConfidence)
	candidates := ExtractCandidates(text, requestID, path)
	if len(candidates) == 0 {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return nil, err
	}
	stored := make([]PersonRecord, 0, len(candidates))
	changed := false
	for _, candidate := range candidates {
		if candidate.Confidence < threshold {
			continue
		}
		record, didChange, upsertErr := upsertRecord(&workspace, candidate, s.maxRecords)
		if upsertErr != nil {
			return stored, upsertErr
		}
		if didChange {
			changed = true
			stored = append(stored, record)
		}
	}
	if changed {
		workspace.UpdatedAt = time.Now().UTC()
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return stored, err
		}
	}
	return stored, nil
}

// ExtractCandidates builds conservative review-pending person records from explicit labels and contact-like data.
func ExtractCandidates(text string, requestID string, path string) []PersonRecord {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	preview := boundedText(text, 360)
	now := time.Now().UTC()
	evidence := EvidenceItem{Timestamp: now, RequestID: requestID, Path: path, Source: "conversation_heuristic", TextPreview: preview}
	byKey := map[string]PersonRecord{}
	for _, address := range emailPattern.FindAllString(text, 16) {
		parsed, err := mail.ParseAddress(address)
		if err != nil || parsed.Address == "" {
			continue
		}
		name := candidateNameNear(text, address)
		if name == "" {
			name = strings.Split(parsed.Address, "@")[0]
		}
		record := baseCandidate(name, now, evidence)
		record.Contacts = []ContactPoint{{Kind: "email", Value: parsed.Address, Verified: false}}
		record.Confidence = 0.72
		mergeCandidate(byKey, record)
	}
	for _, match := range labeledNamePattern.FindAllStringSubmatch(text, 16) {
		if len(match) < 2 {
			continue
		}
		name := cleanHumanName(match[1])
		if name == "" {
			continue
		}
		record := baseCandidate(name, now, evidence)
		record.Confidence = 0.55
		mergeCandidate(byKey, record)
	}
	for _, match := range birthdayPattern.FindAllStringSubmatch(text, 16) {
		if len(match) < 3 || !validISODate(match[2]) {
			continue
		}
		name := cleanHumanName(match[1])
		if name == "" {
			name = "Unknown person"
		}
		record := baseCandidate(name, now, evidence)
		record.ImportantDates = []ImportantDate{{Kind: "birthday", Date: match[2], Label: "Birthday extracted from conversation", ReminderEnabled: false}}
		record.Confidence = 0.68
		mergeCandidate(byKey, record)
	}
	for _, match := range professionPattern.FindAllStringSubmatch(text, 8) {
		if len(match) < 2 {
			continue
		}
		profession := boundedText(match[1], 120)
		if profession == "" {
			continue
		}
		name := firstLabeledName(text)
		if name == "" {
			name = "Unknown person"
		}
		record := baseCandidate(name, now, evidence)
		record.Profession = profession
		record.Confidence = 0.5
		mergeCandidate(byKey, record)
	}
	for _, match := range organizationPattern.FindAllStringSubmatch(text, 12) {
		if len(match) < 3 {
			continue
		}
		name := cleanOrganizationName(match[2])
		if name == "" {
			continue
		}
		record := baseCandidate(name, now, evidence)
		record.EntityKind = entityKindFromLabel(match[1])
		record.LegalProfile.EntityType = boundedHumanText(match[1], 80)
		record.LegalProfile.ActivitySummary = boundedHumanText(firstMatchGroup(text, `(?i)(?:activity|деятельность)\s*[:=]\s*([^\n\r]{2,180})`), 180)
		record.LegalProfile.Jurisdiction = boundedHumanText(firstSubmatch(jurisdictionPattern, text, 1), 120)
		if market := boundedHumanText(firstSubmatch(marketPattern, text, 1), 160); market != "" {
			record.LegalProfile.MarketOrientation = []string{market}
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: "market", Value: market, Weight: 0.55, Confidence: 0.55, Source: "conversation_heuristic"})
		}
		if record.LegalProfile.Jurisdiction != "" {
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: "jurisdiction", Value: record.LegalProfile.Jurisdiction, Weight: 0.55, Confidence: 0.55, Source: "conversation_heuristic"})
		}
		record.Confidence = 0.58
		mergeCandidate(byKey, record)
	}
	for _, match := range relationshipPattern.FindAllStringSubmatch(text, 8) {
		if len(match) < 2 {
			continue
		}
		name := firstLabeledName(text)
		if name == "" {
			name = "Unknown person"
		}
		record := baseCandidate(name, now, evidence)
		record.RelationshipToUser = normalizeLooseToken(match[1], 80)
		record.Confidence = 0.52
		mergeCandidate(byKey, record)
	}
	for _, match := range preferencePattern.FindAllStringSubmatch(text, 8) {
		if len(match) < 4 {
			continue
		}
		name := cleanHumanName(match[1])
		if name == "" {
			name = firstLabeledName(text)
		}
		if name == "" {
			name = "Unknown person"
		}
		record := baseCandidate(name, now, evidence)
		record.Preferences = []Preference{{Topic: match[2], Value: match[3], Confidence: 0.54, Source: "conversation_heuristic"}}
		record.Confidence = 0.54
		mergeCandidate(byKey, record)
	}
	for _, match := range socialPattern.FindAllStringSubmatch(text, 8) {
		if len(match) < 3 {
			continue
		}
		name := cleanHumanName(match[1])
		if name == "" {
			name = firstLabeledName(text)
		}
		if name == "" {
			name = "Unknown person"
		}
		record := baseCandidate(name, now, evidence)
		record.SocialAccounts = []SocialAccount{socialAccountFromValue(match[2])}
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCommunication, "social_account", match[2], "", "profile_candidate", 0.57, "contact", now))
		record.Confidence = 0.57
		mergeCandidate(byKey, record)
	}
	for _, record := range ExtractOntologyCandidates(text, now, evidence) {
		mergeCandidate(byKey, record)
	}
	for _, record := range ExtractAdvancedOntologyCandidates(text, now, evidence) {
		mergeCandidate(byKey, record)
	}
	records := make([]PersonRecord, 0, len(byKey))
	for _, record := range byKey {
		records = append(records, NormalizeRecord(record))
	}
	sort.SliceStable(records, func(i int, j int) bool { return records[i].DisplayName < records[j].DisplayName })
	return records
}

// FindDuplicateCandidates identifies likely duplicate records by exact name, shared contact, and shared social handle signals.
func FindDuplicateCandidates(workspace Workspace, limit int) []DuplicateCandidate {
	workspace.ensure()
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	candidates := make([]DuplicateCandidate, 0)
	seen := map[string]struct{}{}
	for i := 0; i < len(workspace.Records); i++ {
		left := NormalizeRecord(workspace.Records[i])
		for j := i + 1; j < len(workspace.Records); j++ {
			right := NormalizeRecord(workspace.Records[j])
			score, reasons := duplicateScore(left, right)
			if score < 0.72 {
				continue
			}
			primary, duplicate := preferredMergeOrder(left, right)
			key := primary.ID + "|" + duplicate.ID
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			candidates = append(candidates, DuplicateCandidate{PrimaryID: primary.ID, DuplicateIDs: []string{duplicate.ID}, Score: score, Reasons: reasons, Records: []PersonRecord{primary, duplicate}})
		}
	}
	sort.SliceStable(candidates, func(i int, j int) bool {
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].PrimaryID < candidates[j].PrimaryID
	})
	if len(candidates) > limit {
		return candidates[:limit]
	}
	return candidates
}

// VerifiedBirthdayReminders returns only verified, explicitly reminder-enabled birthday records.
func VerifiedBirthdayReminders(workspace Workspace) []BirthdayReminder {
	workspace.ensure()
	reminders := make([]BirthdayReminder, 0)
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		if record.VerificationStatus != VerifiedStatus || !record.PrivacyPolicy.ReminderAllowed {
			continue
		}
		for _, date := range record.ImportantDates {
			if date.Kind != "birthday" || !date.ReminderEnabled || !validISODate(date.Date) {
				continue
			}
			reminders = append(reminders, BirthdayReminder{PersonID: record.ID, DisplayName: record.DisplayName, Date: date.Date, UID: deterministicTextID("birthday", record.ID, date.Date) + "@manax.local"})
		}
	}
	sort.SliceStable(reminders, func(i int, j int) bool {
		if reminders[i].Date != reminders[j].Date {
			return reminders[i].Date < reminders[j].Date
		}
		return reminders[i].DisplayName < reminders[j].DisplayName
	})
	return reminders
}

// ExportBirthdayRemindersICS emits a local iCalendar file for verified birthdays only.
func ExportBirthdayRemindersICS(workspace Workspace, productID string) string {
	if strings.TrimSpace(productID) == "" {
		productID = "-//Manax//AgentStack Birthday Reminders//EN"
	}
	var builder strings.Builder
	builder.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:")
	builder.WriteString(icsText(productID))
	builder.WriteString("\r\nCALSCALE:GREGORIAN\r\nMETHOD:PUBLISH\r\n")
	now := time.Now().UTC().Format("20060102T150405Z")
	for _, reminder := range VerifiedBirthdayReminders(workspace) {
		builder.WriteString("BEGIN:VEVENT\r\nUID:")
		builder.WriteString(icsText(reminder.UID))
		builder.WriteString("\r\nDTSTAMP:")
		builder.WriteString(now)
		builder.WriteString("\r\nDTSTART;VALUE=DATE:")
		builder.WriteString(strings.ReplaceAll(reminder.Date, "-", ""))
		builder.WriteString("\r\nRRULE:FREQ=YEARLY\r\nSUMMARY:")
		builder.WriteString(icsText("Birthday: " + reminder.DisplayName))
		builder.WriteString("\r\nEND:VEVENT\r\n")
	}
	builder.WriteString("END:VCALENDAR\r\n")
	return builder.String()
}

// NormalizeRecord trims, bounds, deduplicates, and fills safe defaults for one person record.
func NormalizeRecord(record PersonRecord) PersonRecord {
	record.ID = sanitizeID(record.ID)
	record.EntityKind = normalizeEntityKind(record.EntityKind)
	record.DisplayName = boundedHumanText(record.DisplayName, 120)
	record.GivenName = boundedHumanText(record.GivenName, 80)
	record.FamilyName = boundedHumanText(record.FamilyName, 80)
	record.Profession = boundedHumanText(record.Profession, 160)
	record.Organization = boundedHumanText(record.Organization, 160)
	record.Position = boundedHumanText(record.Position, 160)
	record.RelationshipToUser = normalizeLooseToken(record.RelationshipToUser, 80)
	record.ImportanceToUser = normalizeLooseToken(record.ImportanceToUser, 64)
	record.CurrentState = normalizeLooseToken(record.CurrentState, 64)
	record.StatusSummary = boundedHumanText(record.StatusSummary, 400)
	record.LegalProfile = normalizeOrganizationProfile(record.LegalProfile)
	record.Affiliations = normalizeAffiliations(record.Affiliations)
	record.OntologyFacets = normalizeOntologyFacets(record.OntologyFacets)
	record.OntologyClaims = normalizeOntologyClaims(record.OntologyClaims)
	record.Tags = normalizeStringList(record.Tags, 48, 64)
	record.PrivacyPolicy = normalizePrivacyPolicy(record.PrivacyPolicy)
	record.VerificationHistory = normalizeVerificationHistory(record.VerificationHistory)
	record.Notes = boundedText(record.Notes, 2000)
	if record.Age < 0 || record.Age > 130 {
		record.Age = 0
	}
	if record.VerificationStatus == "" {
		record.VerificationStatus = DefaultVerificationStatus
	}
	switch record.VerificationStatus {
	case DefaultVerificationStatus, VerifiedStatus, RejectedStatus:
	default:
		record.VerificationStatus = DefaultVerificationStatus
	}
	if record.Source == "" {
		record.Source = "manual"
	}
	if record.Confidence < 0 {
		record.Confidence = 0
	}
	if record.Confidence > 1 {
		record.Confidence = 1
	}
	record.Contacts = normalizeContacts(record.Contacts)
	record.SocialAccounts = normalizeSocialAccounts(record.SocialAccounts)
	record.ImportantDates = normalizeImportantDates(record.ImportantDates)
	record.Preferences = normalizePreferences(record.Preferences)
	record.Evidence = normalizeEvidence(record.Evidence)
	if record.DisplayName == "" {
		record.DisplayName = displayNameFromRecord(record)
	}
	if record.VerificationHistory == nil {
		record.VerificationHistory = []VerificationEvent{}
	}
	return record
}

// ValidateRecord rejects records that are too ambiguous to be safely persisted.
func ValidateRecord(record PersonRecord) error {
	record = NormalizeRecord(record)
	if record.DisplayName == "" {
		return errors.New("display_name is required")
	}
	if len(record.Contacts) == 0 && len(record.ImportantDates) == 0 && len(record.Preferences) == 0 && len(record.Affiliations) == 0 && len(record.OntologyFacets) == 0 && len(record.OntologyClaims) == 0 && record.Profession == "" && record.Organization == "" && record.Position == "" && record.RelationshipToUser == "" && record.ImportanceToUser == "" && record.CurrentState == "" && record.StatusSummary == "" && record.LegalProfile.IsZero() && record.Notes == "" {
		return errors.New("at least one structured entity field is required")
	}
	return nil
}

// loadLocked reads the people workspace file. The caller must hold s.mu.
func (s *Store) loadLocked() (Workspace, error) {
	workspace := newWorkspace()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return workspace, nil
	}
	if err != nil {
		return Workspace{}, err
	}
	if err := json.Unmarshal(data, &workspace); err != nil {
		return Workspace{}, fmt.Errorf("failed to parse people workspace: %w", err)
	}
	workspace.ensure()
	return workspace, nil
}

// saveLocked atomically persists the people workspace. The caller must hold s.mu.
func (s *Store) saveLocked(workspace Workspace) error {
	workspace.ensure()
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(s.path, append(data, '\n'), 0o600)
}

// sortWorkspace keeps people API output deterministic and review-needed records first.
func (s *Store) sortWorkspace(workspace *Workspace) {
	sort.SliceStable(workspace.Records, func(i int, j int) bool {
		left := workspace.Records[i]
		right := workspace.Records[j]
		if left.VerificationStatus != right.VerificationStatus {
			return left.VerificationStatus == DefaultVerificationStatus
		}
		if !left.UpdatedAt.Equal(right.UpdatedAt) {
			return left.UpdatedAt.After(right.UpdatedAt)
		}
		return left.DisplayName < right.DisplayName
	})
}

// newWorkspace returns an initialized empty people workspace document.
func newWorkspace() Workspace {
	now := time.Now().UTC()
	return Workspace{Version: CurrentPeopleWorkspaceVersion, CreatedAt: now, UpdatedAt: now, Records: []PersonRecord{}, CalendarActions: []CalendarAction{}, CorpusAnnotations: []EntityLinkAnnotation{}}
}

// ensure initializes missing fields after JSON loading.
func (w *Workspace) ensure() {
	if w.CalendarActions == nil {
		w.CalendarActions = []CalendarAction{}
	}
	if w.CorpusAnnotations == nil {
		w.CorpusAnnotations = []EntityLinkAnnotation{}
	}
	if w.Version == 0 {
		w.Version = 1
	}
	migrateWorkspace(w)
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now().UTC()
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = w.CreatedAt
	}
	if w.Records == nil {
		w.Records = []PersonRecord{}
	}
	for index := range w.Records {
		w.Records[index] = NormalizeRecord(w.Records[index])
	}
}

// upsertRecord merges one normalized record into a workspace by ID, email, or normalized display name.
func upsertRecord(workspace *Workspace, record PersonRecord, maxRecords int) (PersonRecord, bool, error) {
	now := time.Now().UTC()
	record = NormalizeRecord(record)
	if err := ValidateRecord(record); err != nil {
		return PersonRecord{}, false, err
	}
	if record.ID == "" {
		record.ID = deterministicRecordID(record)
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = now
	}
	record.UpdatedAt = now
	match := findRecordIndex(workspace.Records, record)
	if match >= 0 {
		existing := workspace.Records[match]
		record.CreatedAt = existing.CreatedAt
		record = mergeRecords(existing, record)
		record.UpdatedAt = now
		workspace.Records[match] = record
		return record, true, nil
	}
	if len(workspace.Records) >= maxRecords {
		return PersonRecord{}, false, fmt.Errorf("people record limit exceeded: %d", maxRecords)
	}
	workspace.Records = append(workspace.Records, record)
	return record, true, nil
}

// findRecordIndex returns the most conservative duplicate match for a candidate record.
func findRecordIndex(records []PersonRecord, candidate PersonRecord) int {
	for index, record := range records {
		if candidate.ID != "" && record.ID == candidate.ID {
			return index
		}
		if sharedEmail(record, candidate) {
			return index
		}
		if normalizeNameKey(record.DisplayName) != "" && normalizeNameKey(record.DisplayName) == normalizeNameKey(candidate.DisplayName) {
			return index
		}
	}
	return -1
}

// mergeRecords preserves verified existing fields while appending new non-duplicate evidence and structured values.
func mergeRecords(existing PersonRecord, incoming PersonRecord) PersonRecord {
	result := existing
	if result.EntityKind == "" || result.EntityKind == EntityKindUnknown || result.EntityKind == EntityKindPerson && incoming.EntityKind != EntityKindPerson {
		result.EntityKind = incoming.EntityKind
	}
	if result.DisplayName == "" || result.DisplayName == "Unknown person" {
		result.DisplayName = incoming.DisplayName
	}
	if result.GivenName == "" {
		result.GivenName = incoming.GivenName
	}
	if result.FamilyName == "" {
		result.FamilyName = incoming.FamilyName
	}
	if result.Age == 0 {
		result.Age = incoming.Age
	}
	if result.Profession == "" {
		result.Profession = incoming.Profession
	}
	if result.Organization == "" {
		result.Organization = incoming.Organization
	}
	if result.Position == "" {
		result.Position = incoming.Position
	}
	if result.RelationshipToUser == "" {
		result.RelationshipToUser = incoming.RelationshipToUser
	}
	if result.ImportanceToUser == "" {
		result.ImportanceToUser = incoming.ImportanceToUser
	}
	if result.CurrentState == "" {
		result.CurrentState = incoming.CurrentState
	}
	if result.StatusSummary == "" {
		result.StatusSummary = incoming.StatusSummary
	}
	result.LegalProfile = mergeOrganizationProfile(result.LegalProfile, incoming.LegalProfile)
	if result.Notes == "" {
		result.Notes = incoming.Notes
	}
	if result.VerificationStatus != VerifiedStatus && incoming.VerificationStatus == VerifiedStatus {
		result.VerificationStatus = VerifiedStatus
	}
	if incoming.Confidence > result.Confidence {
		result.Confidence = incoming.Confidence
	}
	result.Contacts = normalizeContacts(append(result.Contacts, incoming.Contacts...))
	result.SocialAccounts = normalizeSocialAccounts(append(result.SocialAccounts, incoming.SocialAccounts...))
	result.ImportantDates = normalizeImportantDates(append(result.ImportantDates, incoming.ImportantDates...))
	result.Preferences = normalizePreferences(append(result.Preferences, incoming.Preferences...))
	result.Affiliations = normalizeAffiliations(append(result.Affiliations, incoming.Affiliations...))
	result.OntologyFacets = normalizeOntologyFacets(append(result.OntologyFacets, incoming.OntologyFacets...))
	result.OntologyClaims = normalizeOntologyClaims(append(result.OntologyClaims, incoming.OntologyClaims...))
	result.Tags = normalizeStringList(append(result.Tags, incoming.Tags...), 48, 64)
	result.VerificationHistory = normalizeVerificationHistory(append(result.VerificationHistory, incoming.VerificationHistory...))
	if result.PrivacyPolicy.Sensitivity == "" {
		result.PrivacyPolicy.Sensitivity = incoming.PrivacyPolicy.Sensitivity
	}
	if result.PrivacyPolicy.Retention == "" {
		result.PrivacyPolicy.Retention = incoming.PrivacyPolicy.Retention
	}
	result.PrivacyPolicy.ExportAllowed = result.PrivacyPolicy.ExportAllowed || incoming.PrivacyPolicy.ExportAllowed
	result.PrivacyPolicy.ReminderAllowed = result.PrivacyPolicy.ReminderAllowed || incoming.PrivacyPolicy.ReminderAllowed
	result.Evidence = normalizeEvidence(append(result.Evidence, incoming.Evidence...))
	return NormalizeRecord(result)
}

// baseCandidate constructs a review-pending extracted record with shared provenance.
func baseCandidate(name string, now time.Time, evidence EvidenceItem) PersonRecord {
	return PersonRecord{CreatedAt: now, UpdatedAt: now, EntityKind: EntityKindPerson, DisplayName: cleanHumanName(name), Evidence: []EvidenceItem{evidence}, VerificationStatus: DefaultVerificationStatus, Confidence: 0.5, Source: "conversation_heuristic", PrivacyPolicy: PrivacyPolicy{Sensitivity: "personal", Retention: "keep"}}
}

// mergeCandidate merges a candidate into a local extraction map using the deterministic ID key.
func mergeCandidate(records map[string]PersonRecord, record PersonRecord) {
	record = NormalizeRecord(record)
	key := deterministicRecordID(record)
	if existing, ok := records[key]; ok {
		record = mergeRecords(existing, record)
	}
	records[key] = record
}

// deterministicRecordID creates a stable ID from email or normalized display name.
func deterministicRecordID(record PersonRecord) string {
	key := normalizeEntityKind(record.EntityKind) + ":" + normalizeNameKey(record.DisplayName)
	for _, contact := range record.Contacts {
		if contact.Kind == "email" && contact.Value != "" {
			key = "email:" + strings.ToLower(contact.Value)
			break
		}
	}
	digest := sha256.Sum256([]byte(key))
	return normalizeEntityKind(record.EntityKind) + "-" + hex.EncodeToString(digest[:])[:20]
}

// sharedEmail reports whether two records contain the same normalized email contact.
func sharedEmail(left PersonRecord, right PersonRecord) bool {
	seen := map[string]struct{}{}
	for _, contact := range left.Contacts {
		if contact.Kind == "email" && contact.Value != "" {
			seen[strings.ToLower(contact.Value)] = struct{}{}
		}
	}
	for _, contact := range right.Contacts {
		if contact.Kind == "email" && contact.Value != "" {
			if _, ok := seen[strings.ToLower(contact.Value)]; ok {
				return true
			}
		}
	}
	return false
}

// displayNameFromRecord derives the least ambiguous display name available in the record.
func displayNameFromRecord(record PersonRecord) string {
	name := strings.TrimSpace(strings.Join(nonEmpty(record.GivenName, record.FamilyName), " "))
	if name != "" {
		return name
	}
	for _, contact := range record.Contacts {
		if contact.Kind == "email" && contact.Value != "" {
			return strings.Split(contact.Value, "@")[0]
		}
	}
	return "Unknown person"
}

// candidateNameNear tries to find a labeled name near an email address without performing broad named-entity recognition.
func candidateNameNear(text string, email string) string {
	index := strings.Index(text, email)
	if index < 0 {
		return firstLabeledName(text)
	}
	start := index - 160
	if start < 0 {
		start = 0
	}
	end := index + len(email) + 80
	if end > len(text) {
		end = len(text)
	}
	near := text[start:end]
	if name := firstLabeledName(near); name != "" {
		return name
	}
	return ""
}

// firstLabeledName returns the first explicit name label in a text fragment.
func firstLabeledName(text string) string {
	match := labeledNamePattern.FindStringSubmatch(text)
	if len(match) < 2 {
		return ""
	}
	return cleanHumanName(match[1])
}

// cleanHumanName removes punctuation and generic trailing terms from an extracted name candidate.
func cleanHumanName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, " :;,.-()[]{}\"'`«»")
	value = boundedHumanText(value, 120)
	if value == "" {
		return ""
	}
	fields := strings.Fields(value)
	if len(fields) > 6 {
		fields = fields[:6]
	}
	value = strings.Join(fields, " ")
	letters := 0
	for _, r := range value {
		if unicode.IsLetter(r) {
			letters++
		}
	}
	if letters < 2 {
		return ""
	}
	return value
}

// validISODate reports whether value is a syntactically valid ISO date.
func validISODate(value string) bool {
	if !isoDatePattern.MatchString(value) {
		return false
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// normalizeContacts trims, validates, deduplicates, and bounds contact points.
func normalizeContacts(items []ContactPoint) []ContactPoint {
	result := make([]ContactPoint, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.Kind = normalizeLooseToken(item.Kind, 32)
		if item.Kind == "" {
			item.Kind = "other"
		}
		item.Value = boundedText(item.Value, 240)
		item.Label = boundedHumanText(item.Label, 80)
		if item.Value == "" {
			continue
		}
		if item.Kind == "email" {
			parsed, err := mail.ParseAddress(item.Value)
			if err != nil || parsed.Address == "" {
				continue
			}
			item.Value = strings.ToLower(parsed.Address)
		}
		key := item.Kind + "|" + strings.ToLower(item.Value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeSocialAccounts trims, deduplicates, and bounds social-account records.
func normalizeSocialAccounts(items []SocialAccount) []SocialAccount {
	result := make([]SocialAccount, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.Provider = normalizeLooseToken(item.Provider, 48)
		item.Handle = boundedText(item.Handle, 240)
		item.URL = boundedText(item.URL, 512)
		if item.Provider == "" || item.Handle == "" {
			continue
		}
		key := item.Provider + "|" + strings.ToLower(item.Handle)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeImportantDates trims, validates, deduplicates, and bounds person-related dates.
func normalizeImportantDates(items []ImportantDate) []ImportantDate {
	result := make([]ImportantDate, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.Kind = normalizeLooseToken(item.Kind, 40)
		if item.Kind == "" {
			item.Kind = "custom"
		}
		item.Date = strings.TrimSpace(item.Date)
		item.Label = boundedHumanText(item.Label, 120)
		if !validISODate(item.Date) {
			continue
		}
		key := item.Kind + "|" + item.Date
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizePreferences trims, deduplicates, and bounds explicit preferences.
func normalizePreferences(items []Preference) []Preference {
	result := make([]Preference, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.Topic = normalizeLooseToken(item.Topic, 64)
		item.Value = boundedHumanText(item.Value, 500)
		item.Source = normalizeLooseToken(item.Source, 64)
		if item.Topic == "" || item.Value == "" {
			continue
		}
		if item.Confidence < 0 {
			item.Confidence = 0
		}
		if item.Confidence > 1 {
			item.Confidence = 1
		}
		key := item.Topic + "|" + strings.ToLower(item.Value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeEvidence trims, bounds, and keeps a small newest-first provenance tail.
func normalizeEvidence(items []EvidenceItem) []EvidenceItem {
	result := make([]EvidenceItem, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		if item.Timestamp.IsZero() {
			item.Timestamp = time.Now().UTC()
		}
		item.RequestID = sanitizeID(item.RequestID)
		item.Path = boundedText(item.Path, 160)
		item.Source = normalizeLooseToken(item.Source, 80)
		if item.Source == "" {
			item.Source = "manual"
		}
		item.TextPreview = boundedText(item.TextPreview, 500)
		key := item.RequestID + "|" + item.Source + "|" + item.TextPreview
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i int, j int) bool { return result[i].Timestamp.After(result[j].Timestamp) })
	if len(result) > 20 {
		result = result[:20]
	}
	return result
}

// IsZero reports whether the organization profile contains no structured non-person attributes.
func (p OrganizationProfile) IsZero() bool {
	return p.LegalName == "" && p.EntityType == "" && p.Jurisdiction == "" && p.ActivitySummary == "" && len(p.MarketOrientation) == 0 && len(p.SuccessSignals) == 0 && len(p.RiskSignals) == 0 && p.RevenueModel == ""
}

// normalizeEntityKind maps imported and extracted entity labels into stable ontology roots.
func normalizeEntityKind(value string) string {
	value = normalizeLooseToken(value, 48)
	switch value {
	case "person", "human", "человек", "персона", "contact", "контакт", "":
		return EntityKindPerson
	case "company", "business", "business_group", "legal_entity", "llc", "ltd", "corp", "corporation", "компания", "бизнес", "бизнес_группа":
		return EntityKindCompany
	case "institution", "university", "school", "учреждение", "институт", "университет", "школа":
		return EntityKindInstitution
	case "community", "club", "association", "сообщество", "клуб", "ассоциация":
		return EntityKindCommunity
	case "government", "agency", "authority", "ministry", "state_body", "государство", "агентство", "министерство", "инстанция", "орган_власти":
		return EntityKindGovernment
	case "organization", "organisation", "org", "организация":
		return EntityKindOrganization
	case "unknown":
		return EntityKindUnknown
	default:
		return value
	}
}

// entityKindFromLabel classifies one organization-extractor label into a stable entity kind.
func entityKindFromLabel(value string) string {
	return normalizeEntityKind(value)
}

// cleanOrganizationName removes punctuation and oversized fragments from a non-person entity name.
func cleanOrganizationName(value string) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, " :;,.-()[]{}\"'`«»")
	value = boundedHumanText(value, 160)
	if value == "" {
		return ""
	}
	fields := strings.Fields(value)
	if len(fields) > 10 {
		fields = fields[:10]
	}
	value = strings.Join(fields, " ")
	letters := 0
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			letters++
		}
	}
	if letters < 2 {
		return ""
	}
	return value
}

// firstSubmatch returns one bounded capture group from a precompiled regular expression.
func firstSubmatch(pattern *regexp.Regexp, text string, group int) string {
	if pattern == nil || group < 0 {
		return ""
	}
	match := pattern.FindStringSubmatch(text)
	if len(match) <= group {
		return ""
	}
	return strings.TrimSpace(match[group])
}

// firstMatchGroup compiles one local pattern and returns its first capture group for rarely used optional extractors.
func firstMatchGroup(text string, expression string) string {
	pattern, err := regexp.Compile(expression)
	if err != nil {
		return ""
	}
	return firstSubmatch(pattern, text, 1)
}

// socialAccountFromValue normalizes a raw social handle or profile URL into a review-pending social account record.
func socialAccountFromValue(value string) SocialAccount {
	value = strings.TrimSpace(strings.TrimRight(value, ".,;"))
	lower := strings.ToLower(value)
	provider := "other"
	if strings.Contains(lower, "linkedin") {
		provider = "linkedin"
	} else if strings.Contains(lower, "github") {
		provider = "github"
	} else if strings.Contains(lower, "twitter") || strings.Contains(lower, "x.com") {
		provider = "x"
	} else if strings.Contains(lower, "facebook") {
		provider = "facebook"
	} else if strings.Contains(lower, "instagram") {
		provider = "instagram"
	} else if strings.Contains(lower, "t.me") || strings.Contains(lower, "telegram") {
		provider = "telegram"
	}
	account := SocialAccount{Provider: provider, Handle: value}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		account.URL = value
	}
	return account
}

// normalizeOrganizationProfile trims, bounds, and deduplicates non-person organization fields.
func normalizeOrganizationProfile(profile OrganizationProfile) OrganizationProfile {
	profile.LegalName = boundedHumanText(profile.LegalName, 180)
	profile.EntityType = normalizeLooseToken(profile.EntityType, 80)
	profile.Jurisdiction = boundedHumanText(profile.Jurisdiction, 120)
	profile.ActivitySummary = boundedHumanText(profile.ActivitySummary, 500)
	profile.MarketOrientation = normalizeStringList(profile.MarketOrientation, 80, 24)
	profile.SuccessSignals = normalizeStringList(profile.SuccessSignals, 120, 24)
	profile.RiskSignals = normalizeStringList(profile.RiskSignals, 120, 24)
	profile.RevenueModel = boundedHumanText(profile.RevenueModel, 180)
	return profile
}

// mergeOrganizationProfile preserves existing reviewed fields while appending new list values.
func mergeOrganizationProfile(existing OrganizationProfile, incoming OrganizationProfile) OrganizationProfile {
	if existing.LegalName == "" {
		existing.LegalName = incoming.LegalName
	}
	if existing.EntityType == "" {
		existing.EntityType = incoming.EntityType
	}
	if existing.Jurisdiction == "" {
		existing.Jurisdiction = incoming.Jurisdiction
	}
	if existing.ActivitySummary == "" {
		existing.ActivitySummary = incoming.ActivitySummary
	}
	if existing.RevenueModel == "" {
		existing.RevenueModel = incoming.RevenueModel
	}
	existing.MarketOrientation = normalizeStringList(append(existing.MarketOrientation, incoming.MarketOrientation...), 80, 24)
	existing.SuccessSignals = normalizeStringList(append(existing.SuccessSignals, incoming.SuccessSignals...), 120, 24)
	existing.RiskSignals = normalizeStringList(append(existing.RiskSignals, incoming.RiskSignals...), 120, 24)
	return normalizeOrganizationProfile(existing)
}

// normalizeAffiliations trims, bounds, and deduplicates explicit entity-to-entity affiliations.
func normalizeAffiliations(items []Affiliation) []Affiliation {
	result := make([]Affiliation, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.EntityName = boundedHumanText(item.EntityName, 160)
		item.EntityKind = normalizeEntityKind(item.EntityKind)
		item.Role = boundedHumanText(item.Role, 120)
		item.Relation = normalizeLooseToken(item.Relation, 80)
		item.Source = normalizeLooseToken(item.Source, 80)
		item.Confidence = clamp01(item.Confidence)
		if item.EntityName == "" {
			continue
		}
		if item.Relation == "" {
			item.Relation = "related_to"
		}
		key := strings.ToLower(item.EntityKind + "|" + item.EntityName + "|" + item.Relation + "|" + item.Role)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeOntologyFacets trims, bounds, deduplicates, and clamps facet weights.
func normalizeOntologyFacets(items []OntologyFacet) []OntologyFacet {
	result := make([]OntologyFacet, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item.Kind = normalizeLooseToken(item.Kind, 64)
		item.Value = boundedHumanText(item.Value, 180)
		item.Weight = clamp01(item.Weight)
		item.Confidence = clamp01(item.Confidence)
		item.Source = normalizeLooseToken(item.Source, 80)
		if item.Kind == "" || item.Value == "" {
			continue
		}
		key := strings.ToLower(item.Kind + "|" + item.Value)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	return result
}

// normalizeStringList trims, deduplicates, and bounds a small ordered list.
func normalizeStringList(items []string, maxRunes int, maxItems int) []string {
	if maxItems <= 0 {
		maxItems = len(items)
	}
	result := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		item = boundedHumanText(item, maxRunes)
		if item == "" {
			continue
		}
		key := strings.ToLower(item)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
		if len(result) >= maxItems {
			break
		}
	}
	return result
}

// normalizePrivacyPolicy fills conservative defaults for per-record privacy governance metadata.
func normalizePrivacyPolicy(policy PrivacyPolicy) PrivacyPolicy {
	policy.Sensitivity = normalizeLooseToken(policy.Sensitivity, 40)
	policy.Retention = normalizeLooseToken(policy.Retention, 40)
	if policy.Sensitivity == "" {
		policy.Sensitivity = "personal"
	}
	if policy.Retention == "" {
		policy.Retention = "keep"
	}
	if len(policy.FieldRetention) > 0 {
		normalized := make(map[string]string, len(policy.FieldRetention))
		for field, retention := range policy.FieldRetention {
			field = normalizeLooseToken(field, 64)
			retention = normalizeLooseToken(retention, 40)
			if field != "" && retention != "" {
				normalized[field] = retention
			}
		}
		policy.FieldRetention = normalized
	}
	return policy
}

// normalizeVerificationStatus maps arbitrary UI input to the supported review states.
func normalizeVerificationStatus(status string) string {
	switch strings.TrimSpace(status) {
	case VerifiedStatus:
		return VerifiedStatus
	case RejectedStatus:
		return RejectedStatus
	default:
		return DefaultVerificationStatus
	}
}

// normalizeVerificationHistory trims, bounds, deduplicates, and keeps a compact newest-first review history.
func normalizeVerificationHistory(items []VerificationEvent) []VerificationEvent {
	result := make([]VerificationEvent, 0, len(items))
	seen := map[string]struct{}{}
	for _, item := range items {
		if item.Timestamp.IsZero() {
			item.Timestamp = time.Now().UTC()
		}
		item.Status = normalizeVerificationStatus(item.Status)
		item.Actor = boundedHumanText(item.Actor, 80)
		item.Note = boundedHumanText(item.Note, 240)
		key := item.Timestamp.Format(time.RFC3339Nano) + "|" + item.Status + "|" + item.Actor + "|" + item.Note
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i int, j int) bool { return result[i].Timestamp.After(result[j].Timestamp) })
	if len(result) > 32 {
		result = result[:32]
	}
	return result
}

// duplicateScore assigns a conservative deterministic score and reasons for one possible duplicate pair.
func duplicateScore(left PersonRecord, right PersonRecord) (float64, []string) {
	if left.ID == "" || right.ID == "" || left.ID == right.ID {
		return 0, nil
	}
	if left.EntityKind != right.EntityKind && left.EntityKind != EntityKindUnknown && right.EntityKind != EntityKindUnknown {
		return 0, nil
	}
	score := 0.0
	reasons := make([]string, 0, 4)
	if normalizeNameKey(left.DisplayName) != "" && normalizeNameKey(left.DisplayName) == normalizeNameKey(right.DisplayName) {
		score += 0.62
		reasons = append(reasons, "same_display_name")
	}
	if sharedEmail(left, right) {
		score += 0.55
		reasons = append(reasons, "shared_email")
	}
	if sharedSocialAccount(left, right) {
		score += 0.42
		reasons = append(reasons, "shared_social_account")
	}
	if left.Organization != "" && normalizeNameKey(left.Organization) == normalizeNameKey(right.Organization) {
		score += 0.12
		reasons = append(reasons, "same_organization")
	}
	if left.RelationshipToUser != "" && left.RelationshipToUser == right.RelationshipToUser {
		score += 0.08
		reasons = append(reasons, "same_relationship")
	}
	return clamp01(score), reasons
}

// preferredMergeOrder chooses the safer primary record for a suggested merge.
func preferredMergeOrder(left PersonRecord, right PersonRecord) (PersonRecord, PersonRecord) {
	leftRank := recordMergeRank(left)
	rightRank := recordMergeRank(right)
	if rightRank > leftRank {
		return right, left
	}
	return left, right
}

// recordMergeRank scores records so verified and richer records become the default merge target.
func recordMergeRank(record PersonRecord) int {
	rank := len(record.Contacts)*2 + len(record.SocialAccounts)*2 + len(record.ImportantDates) + len(record.Preferences) + len(record.OntologyFacets) + len(record.Affiliations)
	if record.VerificationStatus == VerifiedStatus {
		rank += 100
	}
	if record.Source == "manual" {
		rank += 20
	}
	return rank
}

// sharedSocialAccount reports whether two records expose the same normalized social provider and handle.
func sharedSocialAccount(left PersonRecord, right PersonRecord) bool {
	seen := map[string]struct{}{}
	for _, account := range left.SocialAccounts {
		key := strings.ToLower(strings.TrimSpace(account.Provider + "|" + account.Handle + "|" + account.URL))
		if key != "|" {
			seen[key] = struct{}{}
		}
	}
	for _, account := range right.SocialAccounts {
		key := strings.ToLower(strings.TrimSpace(account.Provider + "|" + account.Handle + "|" + account.URL))
		if _, ok := seen[key]; ok {
			return true
		}
	}
	return false
}

// deterministicTextID returns a compact stable identifier for exported reminder records.
func deterministicTextID(prefix string, parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return prefix + "-" + hex.EncodeToString(digest[:])[:20]
}

// icsText escapes a value for iCalendar text fields.
func icsText(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, ";", "\\;")
	value = strings.ReplaceAll(value, ",", "\\,")
	value = strings.ReplaceAll(value, "\r\n", "\\n")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, "\r", "\\n")
	return value
}

// nonEmptyString returns value when it contains non-space text and fallback otherwise.
func nonEmptyString(value string, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

// clamp01 bounds confidence and weight values to the closed interval [0,1].
func clamp01(value float64) float64 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

// normalizeNameKey builds a comparison key for names without losing non-Latin letters.
func normalizeNameKey(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		}
	}
	return builder.String()
}

// normalizeLooseToken converts labels to lowercase ASCII-ish tokens while preserving separators used by the UI.
func normalizeLooseToken(value string, maxLength int) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			builder.WriteRune(r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		} else if r == ' ' || r == '/' || r == '.' {
			builder.WriteByte('_')
		}
		if maxLength > 0 && builder.Len() >= maxLength {
			break
		}
	}
	return strings.Trim(builder.String(), "_-")
}

// sanitizeID normalizes user-supplied IDs to conservative local identifier syntax.
func sanitizeID(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			builder.WriteRune(r)
		}
		if builder.Len() >= 96 {
			break
		}
	}
	return builder.String()
}

// boundedHumanText trims Unicode text and prevents invalid UTF-8 truncation.
func boundedHumanText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	value = strings.Trim(value, "\x00")
	return boundedText(value, maxRunes)
}

// boundedText trims and caps text by rune count.
func boundedText(value string, maxRunes int) string {
	value = strings.TrimSpace(value)
	if maxRunes <= 0 {
		return value
	}
	if utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	runes := []rune(value)
	return strings.TrimSpace(string(runes[:maxRunes]))
}

// nonEmpty returns non-empty string values in their original order.
func nonEmpty(values ...string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}
