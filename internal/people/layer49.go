package people

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// CurrentPeopleWorkspaceVersion is the latest durable people-workspace schema version understood by this build.
	CurrentPeopleWorkspaceVersion = 2

	// OntologyClaimReviewActionApprove marks a claim as operator-approved without changing the claim value.
	OntologyClaimReviewActionApprove = "approve"
	// OntologyClaimReviewActionReject marks a claim as rejected while keeping it available for audit and future correction.
	OntologyClaimReviewActionReject = "reject"
	// OntologyClaimReviewActionEdit replaces a selected claim with a manually corrected normalized claim.
	OntologyClaimReviewActionEdit = "edit"
)

// WorkspaceMigrationStep describes one deterministic schema migration applied to an in-memory people workspace.
type WorkspaceMigrationStep struct {
	// FromVersion is the schema version seen before this migration step.
	FromVersion int `json:"from_version"`
	// ToVersion is the schema version produced by this migration step.
	ToVersion int `json:"to_version"`
	// Code is a stable machine-readable migration identifier.
	Code string `json:"code"`
	// Explanation explains the exact local normalization or metadata backfill performed by the migration.
	Explanation string `json:"explanation"`
}

// WorkspaceMigrationReport summarizes whether a people workspace needs versioned normalization before safe automation.
type WorkspaceMigrationReport struct {
	// CurrentVersion is the schema version present in the input workspace after zero-value normalization.
	CurrentVersion int `json:"current_version"`
	// TargetVersion is the latest schema version supported by the running binary.
	TargetVersion int `json:"target_version"`
	// NeedsMigration reports whether the workspace version is older than the running schema.
	NeedsMigration bool `json:"needs_migration"`
	// Steps contains deterministic migrations that would be applied by the store loader.
	Steps []WorkspaceMigrationStep `json:"steps,omitempty"`
	// Explanation states the safety boundary of the migration report.
	Explanation string `json:"explanation"`
}

// OntologyClaimReviewDecision describes one claim-level adjudication operation requested by the operator UI.
type OntologyClaimReviewDecision struct {
	// RecordID identifies the entity whose claim should be adjudicated.
	RecordID string `json:"record_id"`
	// ClaimKey is the stable digest returned by OntologyClaimKey for the selected claim.
	ClaimKey string `json:"claim_key,omitempty"`
	// ClaimIndex is a zero-based fallback index into the normalized claim slice when ClaimKey is not supplied.
	ClaimIndex int `json:"claim_index,omitempty"`
	// Action is approve, reject, or edit.
	Action string `json:"action"`
	// Status optionally overrides the verification status after an edit; it is ignored for approve and reject.
	Status string `json:"status,omitempty"`
	// Replacement contains the corrected claim for edit actions.
	Replacement *OntologyClaim `json:"replacement,omitempty"`
	// PromoteToStructuredFields copies approved high-value claims into first-class record fields when safe and deterministic.
	PromoteToStructuredFields bool `json:"promote_to_structured_fields,omitempty"`
	// Actor identifies the local operator, UI, importer, or automation that performed the adjudication.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded review note appended to the entity verification history.
	Note string `json:"note,omitempty"`
}

// OntologyClaimReviewResult returns the stored record and the exact claim affected by one adjudication decision.
type OntologyClaimReviewResult struct {
	// Record contains the normalized stored entity after claim adjudication.
	Record PersonRecord `json:"record"`
	// ClaimKey is the stable digest for the affected claim after normalization.
	ClaimKey string `json:"claim_key"`
	// ClaimIndex is the normalized zero-based claim index after the operation.
	ClaimIndex int `json:"claim_index"`
	// Claim contains the affected normalized claim after the operation.
	Claim OntologyClaim `json:"claim"`
	// Diff contains field-level before/after changes for visual review and audit previews.
	Diff []OntologyClaimFieldDiff `json:"diff,omitempty"`
	// Validation contains pre-apply schema and automation-safety checks for the adjudication decision.
	Validation OntologyClaimValidationReport `json:"validation,omitempty"`
	// PromotedFields lists first-class record fields populated from an approved claim.
	PromotedFields []string `json:"promoted_fields,omitempty"`
	// Explanation explains why the operation was accepted and what was intentionally not automated.
	Explanation string `json:"explanation"`
}

// ClaimReviewQueueQuery filters the claim-review queue without requiring callers to download the entire people workspace.
type ClaimReviewQueueQuery struct {
	// Dossier embeds entity-level filters such as kind, status, search, and limit.
	Dossier EntityDossierQuery `json:"dossier"`
	// Domain filters claims to one ontology domain, for example communication, identity, organization, or capability.
	Domain string `json:"domain,omitempty"`
	// Field filters claims to one normalized field within Domain.
	Field string `json:"field,omitempty"`
	// IncludeVerified includes already-approved claims in the queue for audit review.
	IncludeVerified bool `json:"include_verified,omitempty"`
	// IncludeRejected includes rejected claims in the queue for possible reversal or correction.
	IncludeRejected bool `json:"include_rejected,omitempty"`
	// ConflictOnly keeps only claims that participate in a same-record domain.field conflict.
	ConflictOnly bool `json:"conflict_only,omitempty"`
}

// ClaimReviewQueueItem is one operator-reviewable claim row with enough surrounding context for UI adjudication.
type ClaimReviewQueueItem struct {
	// RecordID identifies the entity that owns the claim.
	RecordID string `json:"record_id"`
	// DisplayName is the human-facing entity label.
	DisplayName string `json:"display_name"`
	// EntityKind is the coarse entity ontology kind.
	EntityKind string `json:"entity_kind"`
	// ClaimKey is the stable digest used by the review API.
	ClaimKey string `json:"claim_key"`
	// ClaimIndex is the zero-based index in the normalized record claim slice.
	ClaimIndex int `json:"claim_index"`
	// Claim is the normalized ontology claim to review.
	Claim OntologyClaim `json:"claim"`
	// Conflict reports whether another non-rejected claim has a different value for the same domain.field.
	Conflict bool `json:"conflict"`
	// AutomationSensitive reports whether the claim may influence contacts, reminders, provider actions, or exports.
	AutomationSensitive bool `json:"automation_sensitive"`
	// RecommendedAction is the deterministic next action for this claim row.
	RecommendedAction string `json:"recommended_action"`
	// Reasons explains why the claim appears in the queue.
	Reasons []string `json:"reasons,omitempty"`
}

// ClaimReviewQueueReport is the bounded review queue used by the Web UI and regression tests.
type ClaimReviewQueueReport struct {
	// GeneratedAt is the UTC time when the queue was built.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized query used for this report.
	Query ClaimReviewQueueQuery `json:"query"`
	// TotalRecords is the number of records in the source workspace before filtering.
	TotalRecords int `json:"total_records"`
	// ReturnedClaims is the number of claim rows returned after filtering.
	ReturnedClaims int `json:"returned_claims"`
	// ReviewPendingClaims counts returned claims whose status is needs_review.
	ReviewPendingClaims int `json:"review_pending_claims"`
	// VerifiedClaims counts returned claims whose status is verified.
	VerifiedClaims int `json:"verified_claims"`
	// RejectedClaims counts returned claims whose status is rejected.
	RejectedClaims int `json:"rejected_claims"`
	// ConflictClaims counts returned claims that participate in a same-record field conflict.
	ConflictClaims int `json:"conflict_claims"`
	// AutomationSensitiveClaims counts returned claims that may block high-impact automation.
	AutomationSensitiveClaims int `json:"automation_sensitive_claims"`
	// Items contains sorted review rows.
	Items []ClaimReviewQueueItem `json:"items,omitempty"`
	// Recommendations contains aggregate operator guidance for the queue.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states the safety boundary for claim-level review.
	Explanation string `json:"explanation"`
}

// OntologyClaimKey returns a stable digest for one normalized ontology claim.
func OntologyClaimKey(claim OntologyClaim) string {
	claims := normalizeOntologyClaims([]OntologyClaim{claim})
	if len(claims) == 0 {
		return ""
	}
	claim = claims[0]
	raw := strings.Join([]string{claim.Domain, claim.Field, claim.Value, claim.Unit, claim.Qualifier}, "\x00")
	digest := sha256.Sum256([]byte(raw))
	return "claim-" + hex.EncodeToString(digest[:])[:24]
}

// BuildWorkspaceMigrationReport returns a dry-run schema migration report for a people workspace.
func BuildWorkspaceMigrationReport(workspace Workspace) WorkspaceMigrationReport {
	version := workspace.Version
	if version == 0 {
		version = 1
	}
	report := WorkspaceMigrationReport{CurrentVersion: version, TargetVersion: CurrentPeopleWorkspaceVersion, NeedsMigration: version < CurrentPeopleWorkspaceVersion, Explanation: "People workspace migrations are deterministic local schema-normalization steps. They do not enrich facts from external sources and they do not approve review-pending data."}
	for _, step := range plannedWorkspaceMigrationSteps(version) {
		report.Steps = append(report.Steps, step)
	}
	return report
}

// BuildClaimReviewQueue returns a bounded, deterministic claim-level adjudication queue.
func BuildClaimReviewQueue(workspace Workspace, query ClaimReviewQueueQuery) ClaimReviewQueueReport {
	workspace.ensure()
	query = normalizeClaimReviewQueueQuery(query)
	report := ClaimReviewQueueReport{GeneratedAt: time.Now().UTC(), Query: query, TotalRecords: len(workspace.Records), Explanation: "Claim review is property-level adjudication. Approving a claim makes it locally trusted, but provider writes and message sends still require their own final operator action."}
	limit := query.Dossier.Limit
	for _, record := range workspace.Records {
		record = NormalizeRecord(record)
		if !matchesDossierQuery(record, query.Dossier) {
			continue
		}
		conflicts := claimConflictKeys(record)
		for index, claim := range record.OntologyClaims {
			if !matchesClaimReviewStatus(claim, query) || !matchesClaimReviewField(claim, query) {
				continue
			}
			key := claimFieldKey(claim)
			if query.ConflictOnly && !conflicts[key] {
				continue
			}
			item := buildClaimReviewQueueItem(record, claim, index, conflicts[key])
			report.Items = append(report.Items, item)
			countClaimReviewItem(&report, item)
			if len(report.Items) >= limit {
				break
			}
		}
		if len(report.Items) >= limit {
			break
		}
	}
	sort.SliceStable(report.Items, func(left int, right int) bool {
		if claimReviewPriority(report.Items[left]) != claimReviewPriority(report.Items[right]) {
			return claimReviewPriority(report.Items[left]) > claimReviewPriority(report.Items[right])
		}
		if report.Items[left].DisplayName != report.Items[right].DisplayName {
			return report.Items[left].DisplayName < report.Items[right].DisplayName
		}
		return report.Items[left].Claim.Domain+report.Items[left].Claim.Field < report.Items[right].Claim.Domain+report.Items[right].Claim.Field
	})
	report.ReturnedClaims = len(report.Items)
	report.Recommendations = claimReviewRecommendations(report)
	return report
}

// MigrationReport reads the workspace file before in-memory normalization and reports pending schema migrations.
func (s *Store) MigrationReport() (WorkspaceMigrationReport, error) {
	if s == nil {
		return WorkspaceMigrationReport{}, errors.New("people store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) || len(data) == 0 {
		return BuildWorkspaceMigrationReport(newWorkspace()), nil
	}
	if err != nil {
		return WorkspaceMigrationReport{}, err
	}
	var workspace Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return WorkspaceMigrationReport{}, fmt.Errorf("failed to parse people workspace for migration report: %w", err)
	}
	return BuildWorkspaceMigrationReport(workspace), nil
}

// ReviewOntologyClaim applies one claim-level approve, reject, or edit decision to the people workspace.
func (s *Store) ReviewOntologyClaim(decision OntologyClaimReviewDecision) (OntologyClaimReviewResult, error) {
	if s == nil {
		return OntologyClaimReviewResult{}, errors.New("people store is disabled")
	}
	decision.RecordID = sanitizeID(decision.RecordID)
	if decision.RecordID == "" {
		return OntologyClaimReviewResult{}, errors.New("record_id is required")
	}
	decision.Action = normalizeLooseToken(decision.Action, 32)
	if decision.Action == "" {
		decision.Action = OntologyClaimReviewActionApprove
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return OntologyClaimReviewResult{}, err
	}
	validation := BuildOntologyClaimValidationReport(workspace, decision)
	if validation.Blocking {
		return OntologyClaimReviewResult{}, errors.New("claim validation failed: " + firstClaimValidationError(validation))
	}
	for index := range workspace.Records {
		if workspace.Records[index].ID != decision.RecordID {
			continue
		}
		result, err := applyOntologyClaimDecision(&workspace.Records[index], decision)
		if err != nil {
			return OntologyClaimReviewResult{}, err
		}
		result.Validation = validation
		now := time.Now().UTC()
		workspace.Records[index].UpdatedAt = now
		workspace.Records[index].VerificationHistory = normalizeVerificationHistory(append(workspace.Records[index].VerificationHistory, VerificationEvent{Timestamp: now, Status: workspace.Records[index].VerificationStatus, Actor: boundedHumanText(decision.Actor, 80), Note: boundedHumanText(claimReviewHistoryNote(decision, result), 240)}))
		workspace.Records[index] = NormalizeRecord(workspace.Records[index])
		workspace.UpdatedAt = now
		s.sortWorkspace(&workspace)
		if err := s.saveLocked(workspace); err != nil {
			return OntologyClaimReviewResult{}, err
		}
		return result, nil
	}
	return OntologyClaimReviewResult{}, errors.New("people record not found")
}

// migrateWorkspace upgrades a loaded workspace to the current in-memory schema without approving or deleting facts.
func migrateWorkspace(workspace *Workspace) {
	if workspace == nil {
		return
	}
	if workspace.Version == 0 {
		workspace.Version = 1
	}
	if workspace.Version < 2 {
		migrateWorkspaceV1ToV2(workspace)
		workspace.Version = 2
	}
	if workspace.Version < CurrentPeopleWorkspaceVersion {
		workspace.Version = CurrentPeopleWorkspaceVersion
	}
}

// migrateWorkspaceV1ToV2 backfills ontology-claim timestamps and evidence counts introduced by the claim-review UI.
func migrateWorkspaceV1ToV2(workspace *Workspace) {
	fallback := workspace.UpdatedAt
	if fallback.IsZero() {
		fallback = time.Now().UTC()
	}
	for recordIndex := range workspace.Records {
		recordFallback := workspace.Records[recordIndex].UpdatedAt
		if recordFallback.IsZero() {
			recordFallback = fallback
		}
		for claimIndex := range workspace.Records[recordIndex].OntologyClaims {
			claim := &workspace.Records[recordIndex].OntologyClaims[claimIndex]
			if claim.FirstSeenAt.IsZero() {
				claim.FirstSeenAt = recordFallback
			}
			if claim.LastSeenAt.IsZero() {
				claim.LastSeenAt = recordFallback
			}
			if claim.EvidenceCount <= 0 {
				claim.EvidenceCount = 1
			}
			if strings.TrimSpace(claim.VerificationStatus) == "" {
				claim.VerificationStatus = DefaultVerificationStatus
			}
		}
	}
}

// plannedWorkspaceMigrationSteps returns human-readable steps for migrations newer than version.
func plannedWorkspaceMigrationSteps(version int) []WorkspaceMigrationStep {
	steps := make([]WorkspaceMigrationStep, 0, 1)
	if version < 2 {
		steps = append(steps, WorkspaceMigrationStep{FromVersion: 1, ToVersion: 2, Code: "backfill_ontology_claim_review_metadata", Explanation: "Backfill ontology claim first_seen_at, last_seen_at, evidence_count, and verification status defaults so claim-level review can be audited deterministically."})
	}
	return steps
}

// normalizeClaimReviewQueueQuery bounds and normalizes claim-review filters.
func normalizeClaimReviewQueueQuery(query ClaimReviewQueueQuery) ClaimReviewQueueQuery {
	query.Dossier = normalizeDossierQuery(query.Dossier)
	query.Domain = normalizeOntologyDomain(query.Domain)
	query.Field = normalizeLooseToken(query.Field, 80)
	if query.Dossier.Limit <= 0 || query.Dossier.Limit > 500 {
		query.Dossier.Limit = 160
	}
	return query
}

// matchesClaimReviewStatus reports whether a claim status should be visible in a queue query.
func matchesClaimReviewStatus(claim OntologyClaim, query ClaimReviewQueueQuery) bool {
	status := normalizeVerificationStatus(claim.VerificationStatus)
	if status == VerifiedStatus {
		return query.IncludeVerified
	}
	if status == RejectedStatus {
		return query.IncludeRejected
	}
	return true
}

// matchesClaimReviewField reports whether a claim passes domain and field filters.
func matchesClaimReviewField(claim OntologyClaim, query ClaimReviewQueueQuery) bool {
	if query.Domain != "" && claim.Domain != query.Domain {
		return false
	}
	if query.Field != "" && claim.Field != query.Field {
		return false
	}
	return true
}

// buildClaimReviewQueueItem constructs one review-row with risk and next-action hints.
func buildClaimReviewQueueItem(record PersonRecord, claim OntologyClaim, index int, conflict bool) ClaimReviewQueueItem {
	item := ClaimReviewQueueItem{RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, ClaimKey: OntologyClaimKey(claim), ClaimIndex: index, Claim: claim, Conflict: conflict, AutomationSensitive: claimAutomationSensitive(claim)}
	if claim.VerificationStatus == DefaultVerificationStatus {
		item.Reasons = append(item.Reasons, "claim_needs_review")
	}
	if conflict {
		item.Reasons = append(item.Reasons, "conflicting_values_for_same_field")
	}
	if item.AutomationSensitive {
		item.Reasons = append(item.Reasons, "automation_sensitive_claim")
	}
	if conflict {
		item.RecommendedAction = "edit or reject obsolete conflicting values before approving automation"
	} else if item.AutomationSensitive {
		item.RecommendedAction = "verify source evidence before approval; do not use for outbound automation without final confirmation"
	} else {
		item.RecommendedAction = "approve if the evidence preview matches the intended local fact; otherwise edit or reject"
	}
	return item
}

// countClaimReviewItem updates queue counters for one emitted item.
func countClaimReviewItem(report *ClaimReviewQueueReport, item ClaimReviewQueueItem) {
	switch item.Claim.VerificationStatus {
	case VerifiedStatus:
		report.VerifiedClaims++
	case RejectedStatus:
		report.RejectedClaims++
	default:
		report.ReviewPendingClaims++
	}
	if item.Conflict {
		report.ConflictClaims++
	}
	if item.AutomationSensitive {
		report.AutomationSensitiveClaims++
	}
}

// claimReviewPriority maps review rows to deterministic sort priority.
func claimReviewPriority(item ClaimReviewQueueItem) int {
	priority := 0
	if item.Claim.VerificationStatus == DefaultVerificationStatus {
		priority += 8
	}
	if item.Conflict {
		priority += 6
	}
	if item.AutomationSensitive {
		priority += 4
	}
	if item.Claim.Sensitivity == "contact" || item.Claim.Sensitivity == "personal" {
		priority += 2
	}
	return priority
}

// claimReviewRecommendations converts queue counters into compact operator guidance.
func claimReviewRecommendations(report ClaimReviewQueueReport) []string {
	recommendations := make([]string, 0, 5)
	if report.ConflictClaims > 0 {
		recommendations = append(recommendations, "Resolve conflicting domain.field claim values before graph ranking or automation readiness decisions.")
	}
	if report.AutomationSensitiveClaims > 0 {
		recommendations = append(recommendations, "Review contact, birthday, preferred-channel, and follow-up claims before enabling message, calendar, or provider actions.")
	}
	if report.ReviewPendingClaims > 0 {
		recommendations = append(recommendations, "Approve, edit, or reject review-pending claims from the highest-priority records first.")
	}
	if len(recommendations) == 0 {
		recommendations = append(recommendations, "No blocking claim-review rows were found for the current filter.")
	}
	return recommendations
}

// claimConflictKeys returns domain.field keys with multiple non-rejected values on one record.
func claimConflictKeys(record PersonRecord) map[string]bool {
	values := map[string]map[string]struct{}{}
	for _, claim := range record.OntologyClaims {
		if claim.VerificationStatus == RejectedStatus {
			continue
		}
		key := claimFieldKey(claim)
		if key == "" {
			continue
		}
		if values[key] == nil {
			values[key] = map[string]struct{}{}
		}
		values[key][strings.ToLower(strings.TrimSpace(claim.Value))] = struct{}{}
	}
	conflicts := map[string]bool{}
	for key, fieldValues := range values {
		if len(fieldValues) > 1 {
			conflicts[key] = true
		}
	}
	return conflicts
}

// claimFieldKey returns the stable domain.field key for conflict grouping.
func claimFieldKey(claim OntologyClaim) string {
	claim.Domain = normalizeOntologyDomain(claim.Domain)
	claim.Field = normalizeLooseToken(claim.Field, 80)
	if claim.Domain == "" || claim.Field == "" {
		return ""
	}
	return claim.Domain + "." + claim.Field
}

// claimAutomationSensitive reports whether a claim can affect contact, reminder, provider, export, or plan automation.
func claimAutomationSensitive(claim OntologyClaim) bool {
	if claim.Sensitivity == "contact" || claim.Sensitivity == "personal" || claim.Sensitivity == "confidential" || claim.Sensitivity == "restricted" {
		return true
	}
	switch claim.Domain {
	case OntologyClaimDomainCommunication, OntologyClaimDomainGovernance, OntologyClaimDomainPlan:
		return true
	case OntologyClaimDomainIdentity:
		return claim.Field == "birthday" || claim.Field == "age"
	default:
		return false
	}
}

// applyOntologyClaimDecision mutates one normalized record according to an operator claim-review decision.
func applyOntologyClaimDecision(record *PersonRecord, decision OntologyClaimReviewDecision) (OntologyClaimReviewResult, error) {
	if record == nil {
		return OntologyClaimReviewResult{}, errors.New("record is nil")
	}
	*record = NormalizeRecord(*record)
	claimIndex := findClaimIndex(record.OntologyClaims, decision.ClaimKey, decision.ClaimIndex)
	if claimIndex < 0 {
		return OntologyClaimReviewResult{}, errors.New("ontology claim not found")
	}
	claim := record.OntologyClaims[claimIndex]
	beforeClaim := claim
	now := time.Now().UTC()
	switch decision.Action {
	case OntologyClaimReviewActionApprove:
		claim.VerificationStatus = VerifiedStatus
		claim.Source = nonEmptyString(claim.Source, OntologyClaimSourceManual)
		claim.LastSeenAt = now
	case OntologyClaimReviewActionReject:
		claim.VerificationStatus = RejectedStatus
		claim.LastSeenAt = now
	case OntologyClaimReviewActionEdit:
		if decision.Replacement == nil {
			return OntologyClaimReviewResult{}, errors.New("replacement claim is required for edit")
		}
		old := claim
		claim = *decision.Replacement
		claim.Source = OntologyClaimSourceManual
		if decision.Status != "" {
			claim.VerificationStatus = normalizeVerificationStatus(decision.Status)
		} else if claim.VerificationStatus == "" {
			claim.VerificationStatus = DefaultVerificationStatus
		}
		if claim.Confidence == 0 {
			claim.Confidence = maxFloat(old.Confidence, 0.75)
		}
		if claim.Weight == 0 {
			claim.Weight = maxFloat(old.Weight, claim.Confidence)
		}
		if claim.FirstSeenAt.IsZero() {
			claim.FirstSeenAt = old.FirstSeenAt
		}
		if claim.FirstSeenAt.IsZero() {
			claim.FirstSeenAt = now
		}
		claim.LastSeenAt = now
		if claim.EvidenceCount == 0 {
			claim.EvidenceCount = maxInt(old.EvidenceCount, 1)
		}
	default:
		return OntologyClaimReviewResult{}, fmt.Errorf("unsupported ontology claim review action: %s", decision.Action)
	}
	claim = normalizeSingleOntologyClaim(claim)
	record.OntologyClaims[claimIndex] = claim
	promoted := []string{}
	if decision.PromoteToStructuredFields && claim.VerificationStatus == VerifiedStatus {
		promoted = promoteVerifiedClaim(record, claim)
	}
	record.OntologyClaims = normalizeOntologyClaims(record.OntologyClaims)
	claimIndex = findClaimIndex(record.OntologyClaims, OntologyClaimKey(claim), -1)
	if claimIndex < 0 {
		return OntologyClaimReviewResult{}, errors.New("reviewed claim disappeared during normalization")
	}
	return OntologyClaimReviewResult{Record: NormalizeRecord(*record), ClaimKey: OntologyClaimKey(record.OntologyClaims[claimIndex]), ClaimIndex: claimIndex, Claim: record.OntologyClaims[claimIndex], Diff: BuildOntologyClaimDiff(beforeClaim, record.OntologyClaims[claimIndex]), PromotedFields: promoted, Explanation: "The selected ontology claim was adjudicated locally. Provider writes, messages, and calendar actions remain gated by separate readiness checks."}, nil
}

// normalizeSingleOntologyClaim returns one normalized claim or an empty claim when the payload is invalid.
func normalizeSingleOntologyClaim(claim OntologyClaim) OntologyClaim {
	claims := normalizeOntologyClaims([]OntologyClaim{claim})
	if len(claims) == 0 {
		return OntologyClaim{}
	}
	return claims[0]
}

// findClaimIndex locates a claim by stable key first and by bounded fallback index second.
func findClaimIndex(claims []OntologyClaim, claimKey string, fallbackIndex int) int {
	claimKey = strings.TrimSpace(claimKey)
	if claimKey != "" {
		for index, claim := range claims {
			if OntologyClaimKey(claim) == claimKey {
				return index
			}
		}
	}
	if fallbackIndex >= 0 && fallbackIndex < len(claims) {
		return fallbackIndex
	}
	return -1
}

// claimReviewHistoryNote builds the bounded verification-history note for claim adjudication.
func claimReviewHistoryNote(decision OntologyClaimReviewDecision, result OntologyClaimReviewResult) string {
	parts := []string{"ontology_claim", decision.Action, result.Claim.Domain + "." + result.Claim.Field}
	if len(result.PromotedFields) > 0 {
		parts = append(parts, "promoted="+strings.Join(result.PromotedFields, ","))
	}
	if strings.TrimSpace(decision.Note) != "" {
		parts = append(parts, decision.Note)
	}
	return strings.Join(parts, "; ")
}

// promoteVerifiedClaim copies deterministic approved claims into first-class fields without overwriting existing reviewed values.
func promoteVerifiedClaim(record *PersonRecord, claim OntologyClaim) []string {
	promoted := make([]string, 0, 3)
	value := boundedHumanText(claim.Value, 500)
	if value == "" {
		return promoted
	}
	switch claim.Domain + "." + claim.Field {
	case OntologyClaimDomainIdentity + ".age":
		age, err := strconv.Atoi(value)
		if err == nil && age > 0 && age <= 130 && record.Age == 0 {
			record.Age = age
			promoted = append(promoted, "age")
		}
	case OntologyClaimDomainIdentity + ".birthday":
		if validISODate(value) && !hasImportantDate(*record, "birthday", value) {
			record.ImportantDates = append(record.ImportantDates, ImportantDate{Kind: "birthday", Date: value, Label: "Approved ontology claim", ReminderEnabled: false})
			promoted = append(promoted, "important_dates.birthday")
		}
	case OntologyClaimDomainCapability + ".role":
		if record.Position == "" {
			record.Position = boundedHumanText(value, 160)
			promoted = append(promoted, "position")
		}
	case OntologyClaimDomainCapability + ".skill":
		if !hasFacet(*record, "skill", value) {
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: "skill", Value: value, Weight: maxFloat(claim.Weight, 0.7), Confidence: maxFloat(claim.Confidence, 0.7), Source: OntologyClaimSourceManual})
			promoted = append(promoted, "ontology_facets.skill")
		}
	case OntologyClaimDomainLifecycle + ".importance_to_user":
		if record.ImportanceToUser == "" {
			record.ImportanceToUser = normalizeLooseToken(value, 64)
			promoted = append(promoted, "importance_to_user")
		}
	case OntologyClaimDomainLifecycle + ".current_state":
		if record.CurrentState == "" {
			record.CurrentState = normalizeLooseToken(value, 64)
			promoted = append(promoted, "current_state")
		}
	case OntologyClaimDomainOrganization + ".jurisdiction":
		if record.LegalProfile.Jurisdiction == "" {
			record.LegalProfile.Jurisdiction = boundedHumanText(value, 120)
			promoted = append(promoted, "legal_profile.jurisdiction")
		}
	case OntologyClaimDomainOrganization + ".market":
		if !hasStringFold(record.LegalProfile.MarketOrientation, value) {
			record.LegalProfile.MarketOrientation = append(record.LegalProfile.MarketOrientation, boundedHumanText(value, 160))
			promoted = append(promoted, "legal_profile.market_orientation")
		}
	case OntologyClaimDomainOrganization + ".entity_type":
		if record.LegalProfile.EntityType == "" {
			record.LegalProfile.EntityType = boundedHumanText(value, 80)
			promoted = append(promoted, "legal_profile.entity_type")
		}
	case OntologyClaimDomainOrganization + ".activity_summary":
		if record.LegalProfile.ActivitySummary == "" {
			record.LegalProfile.ActivitySummary = boundedHumanText(value, 400)
			promoted = append(promoted, "legal_profile.activity_summary")
		}
	case OntologyClaimDomainCommunication + ".preferred_channel":
		if !hasFacet(*record, "preferred_channel", value) {
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: "preferred_channel", Value: value, Weight: maxFloat(claim.Weight, 0.7), Confidence: maxFloat(claim.Confidence, 0.7), Source: OntologyClaimSourceManual})
			promoted = append(promoted, "ontology_facets.preferred_channel")
		}
	}
	return promoted
}

// hasImportantDate reports whether a normalized record already contains one date.
func hasImportantDate(record PersonRecord, kind string, date string) bool {
	kind = normalizeLooseToken(kind, 40)
	for _, item := range record.ImportantDates {
		if item.Kind == kind && item.Date == date {
			return true
		}
	}
	return false
}

// hasFacet reports whether a normalized record already contains one ontology facet.
func hasFacet(record PersonRecord, kind string, value string) bool {
	kind = normalizeLooseToken(kind, 40)
	value = strings.ToLower(strings.TrimSpace(value))
	for _, item := range record.OntologyFacets {
		if item.Kind == kind && strings.ToLower(strings.TrimSpace(item.Value)) == value {
			return true
		}
	}
	return false
}

// hasStringFold reports whether a list already contains a value using case-insensitive comparison.
func hasStringFold(items []string, value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, item := range items {
		if strings.ToLower(strings.TrimSpace(item)) == value {
			return true
		}
	}
	return false
}

// claimStatusRank assigns deterministic precedence when duplicate claims with different statuses are merged.
func claimStatusRank(status string) int {
	switch normalizeVerificationStatus(status) {
	case VerifiedStatus:
		return 3
	case DefaultVerificationStatus:
		return 2
	case RejectedStatus:
		return 1
	default:
		return 0
	}
}

// maxFloat returns the larger of two floating-point values.
func maxFloat(left float64, right float64) float64 {
	if left > right {
		return left
	}
	return right
}
