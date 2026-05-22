package people

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

const (
	// PrivacyGovernanceFormatJSON identifies the canonical JSON governance export format.
	PrivacyGovernanceFormatJSON = "json"
	// PrivacyGovernanceFormatJSONL identifies the newline-delimited governance export format used by audit pipelines.
	PrivacyGovernanceFormatJSONL = "jsonl"
	// PrivacyGovernanceFormatPDF identifies the compact local PDF governance summary format.
	PrivacyGovernanceFormatPDF = "pdf"
)

const (
	// CalendarAdapterProviderICS identifies the local iCalendar export adapter.
	CalendarAdapterProviderICS = "ics"
	// CalendarAdapterProviderGoogle identifies a Google Calendar handoff plan without embedding user secrets.
	CalendarAdapterProviderGoogle = "google_calendar"
	// CalendarAdapterProviderMicrosoft identifies a Microsoft Graph calendar handoff plan without embedding user secrets.
	CalendarAdapterProviderMicrosoft = "microsoft_graph"
	// CalendarAdapterProviderCalDAV identifies a CalDAV handoff plan for self-hosted or provider-hosted calendars.
	CalendarAdapterProviderCalDAV = "caldav"
	// CalendarAdapterProviderWebhook identifies a generic operator-owned HTTP handoff target.
	CalendarAdapterProviderWebhook = "generic_webhook"
)

// AnnotationReviewerAssignmentPolicy describes how the annotation dashboard distributes review and adjudication tasks.
type AnnotationReviewerAssignmentPolicy struct {
	// Reviewers lists independent reviewer identifiers. Empty input falls back to one local reviewer queue.
	Reviewers []string `json:"reviewers,omitempty"`
	// MaxAssignmentsPerReviewer limits the number of queue rows assigned to each reviewer in one report.
	MaxAssignmentsPerReviewer int `json:"max_assignments_per_reviewer,omitempty"`
	// IncludeCandidates adds fresh duplicate candidates that still need ordinary pair labeling.
	IncludeCandidates bool `json:"include_candidates"`
	// IncludeHardNegatives adds stratified hard-negative candidates for false-merge resistance.
	IncludeHardNegatives bool `json:"include_hard_negatives"`
	// ProtocolPolicy controls reviewer agreement thresholds and hard-negative score thresholds.
	ProtocolPolicy AnnotationProtocolPolicy `json:"protocol_policy"`
	// DueAfterHours sets a review deadline relative to report generation. Zero uses a seven-day default.
	DueAfterHours int `json:"due_after_hours,omitempty"`
}

// AnnotationReviewerAssignment is one deterministic work item for a reviewer or adjudicator.
type AnnotationReviewerAssignment struct {
	// ID is a stable local queue identifier derived from source, pair, and reviewer.
	ID string `json:"id"`
	// Queue is review, adjudication, or hard_negative.
	Queue string `json:"queue"`
	// Reviewer is the reviewer identifier selected by deterministic load balancing.
	Reviewer string `json:"reviewer"`
	// PairKey is the stable unordered key for the entity pair.
	PairKey string `json:"pair_key"`
	// LeftID identifies the first entity record in the assigned pair.
	LeftID string `json:"left_id"`
	// RightID identifies the second entity record in the assigned pair.
	RightID string `json:"right_id"`
	// Left stores a bounded display preview for the first entity.
	Left EntityLinkRecordPreview `json:"left"`
	// Right stores a bounded display preview for the second entity.
	Right EntityLinkRecordPreview `json:"right"`
	// SuggestedLabel stores same_entity, different_entity, or review_unknown when the queue can infer a useful starting label.
	SuggestedLabel string `json:"suggested_label"`
	// Priority is a deterministic ordering score where larger values should be reviewed first.
	Priority float64 `json:"priority"`
	// Reasons contains duplicate-score or protocol reasons useful to the reviewer.
	Reasons []string `json:"reasons,omitempty"`
	// DueAt is the suggested local deadline for completing the assignment.
	DueAt time.Time `json:"due_at"`
}

// AnnotationQueueReport combines reviewer assignment, adjudication backlog, and stratified hard-negative coverage.
type AnnotationQueueReport struct {
	// GeneratedAt is the UTC time used to build this queue snapshot.
	GeneratedAt time.Time `json:"generated_at"`
	// Policy is the normalized assignment policy applied to the report.
	Policy AnnotationReviewerAssignmentPolicy `json:"policy"`
	// Assignments contains bounded reviewer work items sorted by queue, reviewer, and priority.
	Assignments []AnnotationReviewerAssignment `json:"assignments"`
	// AdjudicationQueue contains the subset of assignments that require a final adjudication decision.
	AdjudicationQueue []AnnotationReviewerAssignment `json:"adjudication_queue"`
	// HardNegativeStrata reports sampled hard negatives by language/script and entity-kind pair.
	HardNegativeStrata []HardNegativeStratum `json:"hard_negative_strata"`
	// ReviewerLoad counts assigned rows by reviewer for reviewer balancing diagnostics.
	ReviewerLoad map[string]int `json:"reviewer_load"`
	// Summary stores compact counts for the Web UI.
	Summary map[string]int `json:"summary"`
	// Explanation states the quality boundary of this queue builder.
	Explanation string `json:"explanation"`
}

// HardNegativeStratum groups similar negative candidates by language/script and entity-kind pair.
type HardNegativeStratum struct {
	// Key is the stable stratum identifier used for round-robin sampling.
	Key string `json:"key"`
	// LanguageScript is inferred from names and notes when no explicit language tag exists.
	LanguageScript string `json:"language_script"`
	// LeftKind is the normalized entity kind of the left record.
	LeftKind string `json:"left_kind"`
	// RightKind is the normalized entity kind of the right record.
	RightKind string `json:"right_kind"`
	// CandidatesSeen counts all candidate pairs found in this stratum before the global limit is applied.
	CandidatesSeen int `json:"candidates_seen"`
	// Samples contains bounded queue candidates selected from this stratum.
	Samples []HardNegativeSample `json:"samples"`
}

// PrivacyGovernanceArtifact is a downloadable governance export with digest and optional detached HMAC signature.
type PrivacyGovernanceArtifact struct {
	// GeneratedAt is the UTC time when the artifact was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Format is json, jsonl, or pdf.
	Format string `json:"format"`
	// FileName is the recommended local file name for operator download.
	FileName string `json:"file_name"`
	// MIMEType is the content type associated with Content or ContentBase64.
	MIMEType string `json:"mime_type"`
	// SizeBytes is the encoded artifact size before JSON wrapping.
	SizeBytes int `json:"size_bytes"`
	// DigestSHA256 is the SHA-256 digest of the encoded artifact bytes.
	DigestSHA256 string `json:"digest_sha256"`
	// SignatureAlgorithm identifies the detached signature algorithm when Signature is present.
	SignatureAlgorithm string `json:"signature_algorithm,omitempty"`
	// DetachedSignature is the HMAC-SHA256 over DigestSHA256 when the caller supplied an HMAC key.
	DetachedSignature string `json:"detached_signature,omitempty"`
	// Content stores text formats directly for JSON and JSONL artifacts.
	Content string `json:"content,omitempty"`
	// ContentBase64 stores binary formats, currently PDF, without corrupting the JSON response.
	ContentBase64 string `json:"content_base64,omitempty"`
	// Explanation describes verification and privacy boundaries for the generated artifact.
	Explanation string `json:"explanation"`
}

// CalendarAdapterConfig describes a provider handoff plan for birthday reminder export.
type CalendarAdapterConfig struct {
	// Provider is ics, google_calendar, microsoft_graph, caldav, or generic_webhook.
	Provider string `json:"provider"`
	// AuthReference names a local secret, OAuth profile, or vault entry without storing the secret in people memory.
	AuthReference string `json:"auth_reference,omitempty"`
	// Endpoint stores a non-secret provider endpoint for CalDAV or webhook handoff.
	Endpoint string `json:"endpoint,omitempty"`
	// CalendarID names the target calendar when the provider supports multiple calendars.
	CalendarID string `json:"calendar_id,omitempty"`
	// DryRun prevents external write attempts and returns only a verifiable handoff plan.
	DryRun bool `json:"dry_run"`
}

// CalendarAdapterOperation describes one safe calendar action that can be sent to a provider adapter.
type CalendarAdapterOperation struct {
	// ActionID is the local calendar action identifier or deterministic birthday reminder identifier.
	ActionID string `json:"action_id"`
	// Operation is the provider-neutral operation name.
	Operation string `json:"operation"`
	// Provider is the normalized target provider selected by the operator.
	Provider string `json:"provider"`
	// Summary is the calendar event title.
	Summary string `json:"summary"`
	// Date is the ISO birthday date used for the recurring event seed.
	Date string `json:"date"`
	// UID is the stable iCalendar UID used for idempotent provider writes.
	UID string `json:"uid"`
	// PersonID identifies the people-memory record that owns the reminder.
	PersonID string `json:"person_id"`
}

// CalendarAdapterPlan is a provider-neutral calendar handoff report for UI review and later live adapters.
type CalendarAdapterPlan struct {
	// GeneratedAt is the UTC time when the plan was computed.
	GeneratedAt time.Time `json:"generated_at"`
	// Provider is the normalized target provider.
	Provider string `json:"provider"`
	// Ready reports whether the plan has enough local configuration to be executed by a live adapter.
	Ready bool `json:"ready"`
	// DryRun reports whether the plan deliberately avoided provider writes.
	DryRun bool `json:"dry_run"`
	// Operations contains idempotent create/update operations to hand to an adapter.
	Operations []CalendarAdapterOperation `json:"operations"`
	// ICSPreview contains the local iCalendar payload for provider-agnostic export or preview.
	ICSPreview string `json:"ics_preview,omitempty"`
	// Warnings contains missing-auth, missing-endpoint, and no-candidate diagnostics.
	Warnings []string `json:"warnings,omitempty"`
	// Explanation describes why live external writes are not performed by this local plan builder.
	Explanation string `json:"explanation"`
}

// EntityOntologySection describes one group of structured fields exposed in the People ontology UI.
type EntityOntologySection struct {
	// ID is a stable UI and export identifier for the section.
	ID string `json:"id"`
	// Title is a concise human-readable label for the section.
	Title string `json:"title"`
	// Fields lists structured fields that belong to the section.
	Fields []string `json:"fields"`
	// AppliesTo lists entity kinds where the section is most relevant.
	AppliesTo []string `json:"applies_to"`
	// Rationale explains why this section exists in the ontology model.
	Rationale string `json:"rationale"`
}

// EntityOntologySchema summarizes the durable entity ontology available to the local agent.
type EntityOntologySchema struct {
	// Version identifies this schema snapshot for UI and export compatibility checks.
	Version int `json:"version"`
	// EntityKinds lists normalized entity classes supported by the registry.
	EntityKinds []string `json:"entity_kinds"`
	// Sections groups fields by UI intent and governance boundary.
	Sections []EntityOntologySection `json:"sections"`
	// RequiredByKind lists fields that should be reviewed for each major entity kind.
	RequiredByKind map[string][]string `json:"required_by_kind"`
	// Explanation describes the schema boundary.
	Explanation string `json:"explanation"`
}

// AnnotationReviewQueue returns deterministic reviewer assignments for the current workspace.
func (s *Store) AnnotationReviewQueue(policy AnnotationReviewerAssignmentPolicy) (AnnotationQueueReport, error) {
	if s == nil {
		return AnnotationQueueReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return AnnotationQueueReport{}, err
	}
	return BuildAnnotationReviewQueue(workspace, policy), nil
}

// PrivacyGovernanceArtifact returns a downloadable JSON, JSONL, or PDF governance artifact.
func (s *Store) PrivacyGovernanceArtifact(request PrivacyGovernanceExportRequest) (PrivacyGovernanceArtifact, error) {
	if s == nil {
		return PrivacyGovernanceArtifact{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return PrivacyGovernanceArtifact{}, err
	}
	return BuildPrivacyGovernanceArtifact(workspace, request), nil
}

// CalendarAdapterPlan returns a provider-neutral plan for exporting confirmed reminder actions.
func (s *Store) CalendarAdapterPlan(config CalendarAdapterConfig) (CalendarAdapterPlan, error) {
	if s == nil {
		return CalendarAdapterPlan{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return CalendarAdapterPlan{}, err
	}
	return BuildCalendarAdapterPlan(workspace, config), nil
}

// DefaultEntityOntologySchema returns the expanded entity ontology used by the Web UI and exporters.
func DefaultEntityOntologySchema() EntityOntologySchema {
	return EntityOntologySchema{Version: 45, EntityKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment, EntityKindUnknown}, Sections: []EntityOntologySection{{ID: "identity", Title: "Identity and canonical naming", Fields: []string{"display_name", "given_name", "family_name", "legal_name", "entity_type", "aliases"}, AppliesTo: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, Rationale: "Stable identity fields reduce duplicate records and make graph nodes explainable."}, {ID: "relationship", Title: "Relationship to current user", Fields: []string{"relationship_to_user", "importance_to_user", "current_state", "status_summary", "affiliations"}, AppliesTo: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, Rationale: "The agent should distinguish factual entity attributes from local relevance to the current user."}, {ID: "contact", Title: "Contact and social channels", Fields: []string{"contacts", "social_accounts", "messengers", "verified"}, AppliesTo: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity}, Rationale: "Outbound communication requires explicit review and channel verification."}, {ID: "organization", Title: "Legal and operating profile", Fields: []string{"jurisdiction", "activity_summary", "market_orientation", "success_signals", "risk_signals"}, AppliesTo: []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, Rationale: "Non-person entities need jurisdiction and activity context before automation or analysis."}, {ID: "preferences", Title: "Preferences and important dates", Fields: []string{"preferences", "important_dates", "birthday", "reminder_enabled"}, AppliesTo: []string{EntityKindPerson}, Rationale: "Personalized reminders and messages should be based on explicit, reviewable evidence."}, {ID: "governance", Title: "Privacy, provenance, and retention", Fields: []string{"privacy_policy", "verification_status", "verification_history", "evidence", "retention"}, AppliesTo: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment, EntityKindUnknown}, Rationale: "Durable personal memory requires provenance, review status, and retention controls."}}, RequiredByKind: map[string][]string{EntityKindPerson: {"display_name", "relationship_to_user", "importance_to_user", "privacy_policy", "verification_status"}, EntityKindCompany: {"display_name", "jurisdiction", "activity_summary", "market_orientation", "privacy_policy", "verification_status"}, EntityKindOrganization: {"display_name", "activity_summary", "privacy_policy", "verification_status"}, EntityKindInstitution: {"display_name", "jurisdiction", "activity_summary", "privacy_policy", "verification_status"}, EntityKindCommunity: {"display_name", "activity_summary", "privacy_policy", "verification_status"}, EntityKindGovernment: {"display_name", "jurisdiction", "activity_summary", "privacy_policy", "verification_status"}}, Explanation: "This schema is a local review ontology. It organizes explicit data already retained in the workspace and does not infer sensitive personal attributes without reviewed evidence."}
}

// BuildAnnotationReviewQueue computes reviewer tasks from protocol gaps, duplicate candidates, and stratified negatives.
func BuildAnnotationReviewQueue(workspace Workspace, policy AnnotationReviewerAssignmentPolicy) AnnotationQueueReport {
	workspace.ensure()
	policy = normalizeAnnotationReviewerAssignmentPolicy(policy)
	now := time.Now().UTC()
	dueAt := now.Add(time.Duration(policy.DueAfterHours) * time.Hour)
	load := map[string]int{}
	assignments := make([]AnnotationReviewerAssignment, 0)
	adjudication := make([]AnnotationReviewerAssignment, 0)
	protocol := BuildAnnotationProtocolReport(workspace, policy.ProtocolPolicy)
	for _, pair := range protocol.NeedsAdjudication {
		reviewer := chooseReviewer(policy.Reviewers, load, policy.MaxAssignmentsPerReviewer)
		if reviewer == "" {
			continue
		}
		item := AnnotationReviewerAssignment{ID: deterministicTextID("assign", "adjudication", pair.PairKey, reviewer), Queue: "adjudication", Reviewer: reviewer, PairKey: pair.PairKey, LeftID: pair.LeftID, RightID: pair.RightID, Left: pair.Left, Right: pair.Right, SuggestedLabel: pair.ConsensusLabel, Priority: 1 - pair.AgreementRatio, Reasons: []string{fmt.Sprintf("reviewers=%d", pair.ReviewerCount), fmt.Sprintf("agreement=%.3f", pair.AgreementRatio)}, DueAt: dueAt}
		assignments = append(assignments, item)
		adjudication = append(adjudication, item)
		load[reviewer]++
	}
	if policy.IncludeCandidates {
		for _, candidate := range FindDuplicateCandidates(workspace, policy.ProtocolPolicy.HardNegativeLimit) {
			if len(candidate.Records) < 2 {
				continue
			}
			reviewer := chooseReviewer(policy.Reviewers, load, policy.MaxAssignmentsPerReviewer)
			if reviewer == "" {
				continue
			}
			left := previewFromRecord(candidate.Records[0])
			right := previewFromRecord(candidate.Records[1])
			assignments = append(assignments, AnnotationReviewerAssignment{ID: deterministicTextID("assign", "review", pairKey(left.ID, right.ID), reviewer), Queue: "review", Reviewer: reviewer, PairKey: pairKey(left.ID, right.ID), LeftID: left.ID, RightID: right.ID, Left: left, Right: right, SuggestedLabel: "same_entity", Priority: candidate.Score, Reasons: candidate.Reasons, DueAt: dueAt})
			load[reviewer]++
		}
	}
	strata := []HardNegativeStratum(nil)
	if policy.IncludeHardNegatives {
		strata = BuildStratifiedHardNegativeSamples(workspace, policy.ProtocolPolicy, 5)
		for _, sample := range FlattenHardNegativeStrata(strata, policy.ProtocolPolicy.HardNegativeLimit) {
			reviewer := chooseReviewer(policy.Reviewers, load, policy.MaxAssignmentsPerReviewer)
			if reviewer == "" {
				continue
			}
			assignments = append(assignments, AnnotationReviewerAssignment{ID: deterministicTextID("assign", "hard-negative", sample.CaseID, reviewer), Queue: "hard_negative", Reviewer: reviewer, PairKey: pairKey(sample.Left.ID, sample.Right.ID), LeftID: sample.Left.ID, RightID: sample.Right.ID, Left: sample.Left, Right: sample.Right, SuggestedLabel: "different_entity", Priority: sample.Score, Reasons: sample.Reasons, DueAt: dueAt})
			load[reviewer]++
		}
	}
	sort.SliceStable(assignments, func(i int, j int) bool {
		if assignments[i].Queue != assignments[j].Queue {
			return assignments[i].Queue < assignments[j].Queue
		}
		if assignments[i].Reviewer != assignments[j].Reviewer {
			return assignments[i].Reviewer < assignments[j].Reviewer
		}
		if assignments[i].Priority != assignments[j].Priority {
			return assignments[i].Priority > assignments[j].Priority
		}
		return assignments[i].ID < assignments[j].ID
	})
	return AnnotationQueueReport{GeneratedAt: now, Policy: policy, Assignments: assignments, AdjudicationQueue: adjudication, HardNegativeStrata: strata, ReviewerLoad: load, Summary: map[string]int{"assignments": len(assignments), "adjudication": len(adjudication), "hard_negative_strata": len(strata)}, Explanation: "Reviewer assignments are deterministic and local. They improve queue organization but still require independent reviewer governance and external corpus sampling for production claims."}
}

// BuildStratifiedHardNegativeSamples returns similar but sub-threshold pairs grouped by script and entity-kind pair.
func BuildStratifiedHardNegativeSamples(workspace Workspace, policy AnnotationProtocolPolicy, maxPerStratum int) []HardNegativeStratum {
	workspace.ensure()
	policy = normalizeAnnotationProtocolPolicy(policy)
	if maxPerStratum <= 0 || maxPerStratum > 50 {
		maxPerStratum = 5
	}
	seen := map[string]struct{}{}
	for _, annotation := range workspace.CorpusAnnotations {
		seen[pairKey(annotation.LeftID, annotation.RightID)] = struct{}{}
	}
	byKey := map[string]*HardNegativeStratum{}
	for leftIndex := 0; leftIndex < len(workspace.Records); leftIndex++ {
		for rightIndex := leftIndex + 1; rightIndex < len(workspace.Records); rightIndex++ {
			left := NormalizeRecord(workspace.Records[leftIndex])
			right := NormalizeRecord(workspace.Records[rightIndex])
			key := pairKey(left.ID, right.ID)
			if key == "" {
				continue
			}
			if _, ok := seen[key]; ok {
				continue
			}
			score, reasons := duplicateScore(left, right)
			if score < policy.HardNegativeMinScore || score > policy.HardNegativeMaxScore || sharedEmail(left, right) || sharedSocialAccount(left, right) {
				continue
			}
			language := inferLanguageScript(left, right)
			leftKind, rightKind := orderedKinds(left.EntityKind, right.EntityKind)
			stratumKey := language + "|" + leftKind + "|" + rightKind
			stratum := byKey[stratumKey]
			if stratum == nil {
				stratum = &HardNegativeStratum{Key: stratumKey, LanguageScript: language, LeftKind: leftKind, RightKind: rightKind}
				byKey[stratumKey] = stratum
			}
			stratum.CandidatesSeen++
			stratum.Samples = append(stratum.Samples, HardNegativeSample{CaseID: "hard-negative-" + stablePairSuffix(left.ID, right.ID), Left: previewFromRecord(left), Right: previewFromRecord(right), Score: score, Reasons: reasons})
		}
	}
	strata := make([]HardNegativeStratum, 0, len(byKey))
	for _, stratum := range byKey {
		sort.SliceStable(stratum.Samples, func(i int, j int) bool {
			if stratum.Samples[i].Score != stratum.Samples[j].Score {
				return stratum.Samples[i].Score > stratum.Samples[j].Score
			}
			return stratum.Samples[i].CaseID < stratum.Samples[j].CaseID
		})
		if len(stratum.Samples) > maxPerStratum {
			stratum.Samples = stratum.Samples[:maxPerStratum]
		}
		strata = append(strata, *stratum)
	}
	sort.SliceStable(strata, func(i int, j int) bool {
		if strata[i].CandidatesSeen != strata[j].CandidatesSeen {
			return strata[i].CandidatesSeen > strata[j].CandidatesSeen
		}
		return strata[i].Key < strata[j].Key
	})
	return strata
}

// FlattenHardNegativeStrata returns a balanced round-robin list from stratified candidates.
func FlattenHardNegativeStrata(strata []HardNegativeStratum, limit int) []HardNegativeSample {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	result := make([]HardNegativeSample, 0, limit)
	for offset := 0; len(result) < limit; offset++ {
		added := false
		for _, stratum := range strata {
			if offset >= len(stratum.Samples) {
				continue
			}
			result = append(result, stratum.Samples[offset])
			added = true
			if len(result) == limit {
				return result
			}
		}
		if !added {
			break
		}
	}
	return result
}

// BuildPrivacyGovernanceArtifact builds a downloadable governance artifact in JSON, JSONL, or PDF form.
func BuildPrivacyGovernanceArtifact(workspace Workspace, request PrivacyGovernanceExportRequest) PrivacyGovernanceArtifact {
	format := normalizeGovernanceFormat(request.Format)
	export := BuildPrivacyGovernanceExport(workspace, request)
	now := time.Now().UTC()
	var raw []byte
	var mime string
	var filename string
	if format == PrivacyGovernanceFormatJSONL {
		raw = []byte(buildGovernanceJSONL(export))
		mime = "application/x-ndjson"
		filename = "manax-privacy-governance.jsonl"
	} else if format == PrivacyGovernanceFormatPDF {
		raw = buildGovernancePDF(export)
		mime = "application/pdf"
		filename = "manax-privacy-governance.pdf"
	} else {
		raw, _ = json.MarshalIndent(export, "", "  ")
		raw = append(raw, '\n')
		mime = "application/json"
		filename = "manax-privacy-governance.json"
	}
	digest := sha256.Sum256(raw)
	artifact := PrivacyGovernanceArtifact{GeneratedAt: now, Format: format, FileName: filename, MIMEType: mime, SizeBytes: len(raw), DigestSHA256: hex.EncodeToString(digest[:]), Explanation: "Detached signatures are only verifiable when the HMAC key is managed outside the exported artifact. PDF output is a compact local summary, not a legal attestation."}
	if strings.TrimSpace(request.HMACKey) != "" {
		mac := hmac.New(sha256.New, []byte(request.HMACKey))
		_, _ = mac.Write([]byte(artifact.DigestSHA256))
		artifact.SignatureAlgorithm = "hmac-sha256"
		artifact.DetachedSignature = hex.EncodeToString(mac.Sum(nil))
	}
	if format == PrivacyGovernanceFormatPDF {
		artifact.ContentBase64 = base64.StdEncoding.EncodeToString(raw)
	} else {
		artifact.Content = string(raw)
	}
	return artifact
}

// BuildCalendarAdapterPlan derives provider-neutral calendar operations from confirmed or eligible birthday reminders.
func BuildCalendarAdapterPlan(workspace Workspace, config CalendarAdapterConfig) CalendarAdapterPlan {
	workspace.ensure()
	provider := normalizeCalendarProvider(config.Provider)
	plan := CalendarAdapterPlan{GeneratedAt: time.Now().UTC(), Provider: provider, DryRun: config.DryRun, Explanation: "This plan is a deterministic local handoff. Live provider writes require a configured adapter and an operator-owned auth reference; secrets are not stored in people memory."}
	plan.ICSPreview = ExportBirthdayRemindersICS(workspace, "-//Manax//AgentStack//BirthdayReminders//EN")
	seenOperations := map[string]struct{}{}
	appendOperation := func(operation CalendarAdapterOperation) {
		key := operation.Provider + "|" + operation.PersonID + "|" + operation.Date + "|" + operation.UID
		if _, ok := seenOperations[key]; ok {
			return
		}
		seenOperations[key] = struct{}{}
		plan.Operations = append(plan.Operations, operation)
	}
	for _, reminder := range VerifiedBirthdayReminders(workspace) {
		appendOperation(CalendarAdapterOperation{ActionID: deterministicTextID("cal-op", reminder.PersonID, reminder.Date, provider), Operation: CalendarActionCreateBirthdayReminder, Provider: provider, Summary: "Birthday: " + reminder.DisplayName, Date: reminder.Date, UID: reminder.UID, PersonID: reminder.PersonID})
	}
	for _, action := range activeCalendarActions(workspace) {
		if action.Action != CalendarActionCreateBirthdayReminder || action.Status != CalendarActionStatusConfirmed {
			continue
		}
		appendOperation(CalendarAdapterOperation{ActionID: action.ID, Operation: action.Action, Provider: provider, Summary: "Birthday: " + action.DisplayName, Date: action.Date, UID: action.UID, PersonID: action.PersonID})
	}
	if len(plan.Operations) == 0 {
		plan.Warnings = append(plan.Warnings, "no verified reminder-enabled birthdays or confirmed reminder actions found")
	}
	if provider != CalendarAdapterProviderICS && strings.TrimSpace(config.AuthReference) == "" {
		plan.Warnings = append(plan.Warnings, "external calendar provider requires auth_reference")
	}
	if (provider == CalendarAdapterProviderCalDAV || provider == CalendarAdapterProviderWebhook) && strings.TrimSpace(config.Endpoint) == "" {
		plan.Warnings = append(plan.Warnings, "selected provider requires endpoint")
	}
	plan.Ready = len(plan.Operations) > 0 && len(plan.Warnings) == 0
	if provider == CalendarAdapterProviderICS && len(plan.Operations) > 0 {
		plan.Ready = true
	}
	return plan
}

// normalizeAnnotationReviewerAssignmentPolicy bounds queue settings and removes duplicate reviewer identifiers.
func normalizeAnnotationReviewerAssignmentPolicy(policy AnnotationReviewerAssignmentPolicy) AnnotationReviewerAssignmentPolicy {
	policy.ProtocolPolicy = normalizeAnnotationProtocolPolicy(policy.ProtocolPolicy)
	if len(policy.Reviewers) == 0 {
		policy.Reviewers = []string{"local_reviewer"}
	}
	cleaned := make([]string, 0, len(policy.Reviewers))
	seen := map[string]struct{}{}
	for _, reviewer := range policy.Reviewers {
		reviewer = normalizeLooseToken(reviewer, 80)
		if reviewer == "" {
			continue
		}
		if _, ok := seen[reviewer]; ok {
			continue
		}
		seen[reviewer] = struct{}{}
		cleaned = append(cleaned, reviewer)
	}
	if len(cleaned) == 0 {
		cleaned = []string{"local_reviewer"}
	}
	policy.Reviewers = cleaned
	if policy.MaxAssignmentsPerReviewer <= 0 || policy.MaxAssignmentsPerReviewer > 500 {
		policy.MaxAssignmentsPerReviewer = 100
	}
	if policy.DueAfterHours <= 0 || policy.DueAfterHours > 24*90 {
		policy.DueAfterHours = 24 * 7
	}
	return policy
}

// chooseReviewer selects the currently least-loaded reviewer without exceeding the per-reviewer cap.
func chooseReviewer(reviewers []string, load map[string]int, maxPerReviewer int) string {
	best := ""
	bestLoad := int(^uint(0) >> 1)
	for _, reviewer := range reviewers {
		current := load[reviewer]
		if current >= maxPerReviewer {
			continue
		}
		if best == "" || current < bestLoad || current == bestLoad && reviewer < best {
			best = reviewer
			bestLoad = current
		}
	}
	return best
}

// inferLanguageScript assigns a coarse script label used for hard-negative stratification.
func inferLanguageScript(left PersonRecord, right PersonRecord) string {
	text := left.DisplayName + " " + right.DisplayName + " " + left.Notes + " " + right.Notes + " " + left.Organization + " " + right.Organization
	for _, r := range text {
		switch {
		case r >= '\u0400' && r <= '\u04ff':
			return "cyrillic"
		case r >= '\u0600' && r <= '\u06ff':
			return "arabic"
		case r >= '\u0590' && r <= '\u05ff':
			return "hebrew"
		case r >= '\u4e00' && r <= '\u9fff':
			return "cjk"
		}
	}
	for _, r := range text {
		if unicode.IsLetter(r) {
			return "latin_or_unspecified"
		}
	}
	return "unspecified"
}

// orderedKinds returns normalized entity kinds in a stable lexical order for stratum keys.
func orderedKinds(left string, right string) (string, string) {
	left = normalizeEntityKind(left)
	right = normalizeEntityKind(right)
	if left > right {
		return right, left
	}
	return left, right
}

// normalizeGovernanceFormat converts UI aliases to the supported governance artifact formats.
func normalizeGovernanceFormat(format string) string {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case PrivacyGovernanceFormatJSONL, "ndjson":
		return PrivacyGovernanceFormatJSONL
	case PrivacyGovernanceFormatPDF:
		return PrivacyGovernanceFormatPDF
	default:
		return PrivacyGovernanceFormatJSON
	}
}

// normalizeCalendarProvider converts provider aliases to the supported calendar adapter identifiers.
func normalizeCalendarProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case CalendarAdapterProviderGoogle, "google", "gcal":
		return CalendarAdapterProviderGoogle
	case CalendarAdapterProviderMicrosoft, "microsoft", "outlook", "graph":
		return CalendarAdapterProviderMicrosoft
	case CalendarAdapterProviderCalDAV:
		return CalendarAdapterProviderCalDAV
	case CalendarAdapterProviderWebhook, "webhook":
		return CalendarAdapterProviderWebhook
	default:
		return CalendarAdapterProviderICS
	}
}

// buildGovernanceJSONL serializes the governance report into one JSON object per audit domain.
func buildGovernanceJSONL(export PrivacyGovernanceExport) string {
	var builder strings.Builder
	writeLine := func(kind string, value any) {
		payload, _ := json.Marshal(map[string]any{"kind": kind, "value": value})
		builder.Write(payload)
		builder.WriteByte('\n')
	}
	writeLine("privacy_audit", export.PrivacyAudit)
	writeLine("ontology_coverage", export.OntologyCoverage)
	writeLine("corpus_quality", export.CorpusQuality)
	for _, record := range export.Records {
		writeLine("record_preview", record)
	}
	writeLine("digest", map[string]string{"sha256": export.DigestSHA256, "signature_algorithm": export.SignatureAlgorithm, "signature": export.Signature})
	return builder.String()
}

// buildGovernancePDF creates a compact self-contained PDF summary without external dependencies.
func buildGovernancePDF(export PrivacyGovernanceExport) []byte {
	lines := []string{"Manax.AgentStack Privacy Governance Export", "Generated: " + export.GeneratedAt.Format(time.RFC3339), "Privacy issues: " + fmt.Sprint(len(export.PrivacyAudit.Issues)), "Ontology records: " + fmt.Sprint(export.OntologyCoverage.TotalRecords), "Corpus cases: " + fmt.Sprint(export.CorpusQuality.Total), "Digest: " + export.DigestSHA256, "Boundary: local governance summary, not a legal attestation"}
	content := "BT /F1 11 Tf 50 780 Td"
	for index, line := range lines {
		if index > 0 {
			content += " 0 -18 Td"
		}
		content += " (" + pdfEscape(line) + ") Tj"
	}
	content += " ET"
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 4 0 R >> >> /Contents 5 0 R >>", "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>", fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, obj)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&out, "trailer << /Root 1 0 R /Size %d >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return out.Bytes()
}

// pdfEscape escapes text used inside a PDF string literal.
func pdfEscape(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `(`, `\(`)
	value = strings.ReplaceAll(value, `)`, `\)`)
	return value
}
