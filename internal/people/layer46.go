package people

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// OntologyClaimDomainIdentity groups stable identifiers, aliases, names, and demographic facts explicitly supplied by the user.
	OntologyClaimDomainIdentity = "identity"
	// OntologyClaimDomainRelationship groups user-to-entity and entity-to-entity relationship properties.
	OntologyClaimDomainRelationship = "relationship"
	// OntologyClaimDomainLifecycle groups lifecycle, status, activity, and current-state properties.
	OntologyClaimDomainLifecycle = "lifecycle"
	// OntologyClaimDomainOrganization groups legal, market, jurisdiction, revenue, and operational properties of non-person entities.
	OntologyClaimDomainOrganization = "organization"
	// OntologyClaimDomainCommunication groups contactability, preferred channels, messenger handles, and communication preferences.
	OntologyClaimDomainCommunication = "communication"
	// OntologyClaimDomainPreference groups durable entity-specific preferences that remain reviewable before automation.
	OntologyClaimDomainPreference = "preference"
	// OntologyClaimDomainCapability groups skills, professions, roles, domains, and competency labels explicitly mentioned in conversation.
	OntologyClaimDomainCapability = "capability"
	// OntologyClaimDomainGovernance groups sensitivity, retention, verification, provenance, consent, and export-governance metadata.
	OntologyClaimDomainGovernance = "governance"
	// OntologyClaimDomainRisk groups explicit, non-secret risk, uncertainty, and compliance signals for organizations or institutions.
	OntologyClaimDomainRisk = "risk"
	// OntologyClaimDomainPlan groups explicit plans, intentions, follow-ups, reminders, and workflow commitments involving an entity.
	OntologyClaimDomainPlan = "plan"
)

const (
	// OntologyClaimSourceConversationHeuristic marks claims extracted by deterministic local text patterns from redacted conversation text.
	OntologyClaimSourceConversationHeuristic = "conversation_heuristic"
	// OntologyClaimSourceManual marks claims created or corrected directly by an operator through the Web UI or imported files.
	OntologyClaimSourceManual = "manual"
)

var (
	// ageOntologyPattern captures explicit age labels without trying to infer age from narrative descriptions.
	ageOntologyPattern = regexp.MustCompile(`(?i)(?:age|возраст)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=\-]?\s*(\d{1,3})`)
	// positionOntologyPattern captures explicit job title or role labels for a named person or the nearest labeled person.
	positionOntologyPattern = regexp.MustCompile(`(?i)(?:position|role|title|должность|роль|позиция)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,160})`)
	// importanceOntologyPattern captures operator-facing importance labels that determine review priority, not objective importance.
	importanceOntologyPattern = regexp.MustCompile(`(?i)(?:importance|важность|приоритет)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([\p{L}\p{N}_\- ]{2,64})`)
	// stateOntologyPattern captures explicit current-state labels such as active, inactive, watch, or needs_followup.
	stateOntologyPattern = regexp.MustCompile(`(?i)(?:current[_ -]?state|status|состояние|статус)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,160})`)
	// messengerOntologyPattern captures explicitly labeled messenger addresses without treating arbitrary handles as contact permissions.
	messengerOntologyPattern = regexp.MustCompile(`(?i)(telegram|tg|whatsapp|signal|viber|skype|messenger|телеграм|ватсап|вайбер)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*(@?[A-Za-z0-9_.\-]{2,80}|https?://[^\s]+)`)
	// affiliationOntologyPattern captures compact explicit affiliation triples from conversation text.
	affiliationOntologyPattern = regexp.MustCompile(`(?i)(?:affiliation|works at|member of|owns|partner of|аффилиация|работает в|участник|владеет)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,180})`)
	// legalNameOntologyPattern captures formal legal names for non-person entities.
	legalNameOntologyPattern = regexp.MustCompile(`(?i)(?:legal[_ -]?name|registered[_ -]?name|юридическое название|официальное название)\s*[:=]\s*([^\n\r]{2,180})`)
	// revenueOntologyPattern captures explicit revenue or monetization model labels for organizations.
	revenueOntologyPattern = regexp.MustCompile(`(?i)(?:revenue[_ -]?model|monetization|business[_ -]?model|модель дохода|монетизация|бизнес[- ]?модель)\s*[:=]\s*([^\n\r]{2,180})`)
	// successSignalOntologyPattern captures explicit non-secret success indicators for organizations.
	successSignalOntologyPattern = regexp.MustCompile(`(?i)(?:success[_ -]?signal|success|успех|сигнал успеха)\s*[:=]\s*([^\n\r]{2,180})`)
	// riskSignalOntologyPattern captures explicit non-secret risk indicators for organizations or institutions.
	riskSignalOntologyPattern = regexp.MustCompile(`(?i)(?:risk[_ -]?signal|risk|compliance[_ -]?risk|риск|сигнал риска)\s*[:=]\s*([^\n\r]{2,180})`)
	// skillOntologyPattern captures explicit skill or competency labels for a person.
	skillOntologyPattern = regexp.MustCompile(`(?i)(?:skill|skills|competency|навык|навыки|компетенция)\s*(?:of|у|для)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,200})`)
	// planOntologyPattern captures explicit follow-up plans or reminders involving a named entity.
	planOntologyPattern = regexp.MustCompile(`(?i)(?:plan|follow[_ -]?up|reminder|план|напомнить|следующее действие)\s*(?:for|для|по)?\s*([\p{L}][\p{L}\p{M}''\- ]{1,80})?\s*[:=]\s*([^\n\r]{2,240})`)
)

// OntologyClaim stores one typed, reviewable property extracted from conversation text or entered manually.
type OntologyClaim struct {
	// Domain is the top-level ontology namespace, for example identity, organization, communication, or governance.
	Domain string `json:"domain"`
	// Field is the normalized property name within Domain, for example age, role, market, jurisdiction, or birthday.
	Field string `json:"field"`
	// Value stores the bounded human-readable value associated with the property.
	Value string `json:"value"`
	// Unit stores an optional measurement unit for numeric or temporal values.
	Unit string `json:"unit,omitempty"`
	// Qualifier stores a bounded optional modifier such as work, personal, primary, inferred_from_label, or needs_confirmation.
	Qualifier string `json:"qualifier,omitempty"`
	// Confidence is the extraction or review confidence score in the [0,1] range.
	Confidence float64 `json:"confidence"`
	// Weight is the local graph-ranking weight in the [0,1] range.
	Weight float64 `json:"weight"`
	// Source identifies the extractor, importer, or manual workflow that created the claim.
	Source string `json:"source"`
	// VerificationStatus is needs_review, verified, or rejected for this individual property claim.
	VerificationStatus string `json:"verification_status"`
	// Sensitivity is a local handling label such as normal, personal, contact, confidential, or restricted.
	Sensitivity string `json:"sensitivity,omitempty"`
	// FirstSeenAt is the UTC time when this claim value was first observed.
	FirstSeenAt time.Time `json:"first_seen_at,omitempty"`
	// LastSeenAt is the UTC time when this claim value was most recently observed.
	LastSeenAt time.Time `json:"last_seen_at,omitempty"`
	// EvidenceCount counts retained evidence snippets or repeated observations that support the claim.
	EvidenceCount int `json:"evidence_count,omitempty"`
}

// OntologyFieldSpec describes one field that can appear in an entity dossier.
type OntologyFieldSpec struct {
	// Domain is the ontology namespace that owns the field.
	Domain string `json:"domain"`
	// Field is the stable normalized field token.
	Field string `json:"field"`
	// Label is the short human-facing field label shown in the Web UI.
	Label string `json:"label"`
	// Description explains what the field means and what it must not be used to infer.
	Description string `json:"description"`
	// AppliesTo lists entity kinds for which the field is meaningful.
	AppliesTo []string `json:"applies_to"`
	// Sensitivity is the default local handling class for newly extracted values.
	Sensitivity string `json:"sensitivity"`
	// ReviewRequired reports whether automation should wait for explicit operator confirmation.
	ReviewRequired bool `json:"review_required"`
	// Examples contains compact value examples used by no-code UI placeholders.
	Examples []string `json:"examples,omitempty"`
}

// OntologyRelationSpec describes one graph predicate that can be produced from entity dossiers.
type OntologyRelationSpec struct {
	// Predicate is the stable graph edge predicate.
	Predicate string `json:"predicate"`
	// Label is a short human-facing relationship label.
	Label string `json:"label"`
	// Description explains when this predicate should be used.
	Description string `json:"description"`
	// SourceKinds lists source entity kinds accepted by this predicate.
	SourceKinds []string `json:"source_kinds"`
	// TargetKinds lists target node kinds accepted by this predicate.
	TargetKinds []string `json:"target_kinds"`
	// Weighted reports whether the predicate participates in weighted graph ranking.
	Weighted bool `json:"weighted"`
	// AllowsParallelEdges reports whether the same endpoints may have multiple contexts in the local multigraph.
	AllowsParallelEdges bool `json:"allows_parallel_edges"`
}

// OntologyEntitySpec describes one top-level entity kind in the local private ontology.
type OntologyEntitySpec struct {
	// Kind is the stable entity kind token used in people records and graph nodes.
	Kind string `json:"kind"`
	// Label is the human-facing entity kind label.
	Label string `json:"label"`
	// Description explains the intended boundary of this entity kind.
	Description string `json:"description"`
	// RecommendedFields lists fields that should be populated before high-trust automation uses the entity.
	RecommendedFields []string `json:"recommended_fields"`
}

// OntologySchema describes the local private ontology used by People Memory and the Knowledge Graph UI.
type OntologySchema struct {
	// Version identifies the schema generation used by Web UI clients.
	Version int `json:"version"`
	// GeneratedAt is the UTC time when the schema document was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// EntityKinds lists all supported first-class entity roots.
	EntityKinds []OntologyEntitySpec `json:"entity_kinds"`
	// Fields lists reviewable structured property fields grouped by domain.
	Fields []OntologyFieldSpec `json:"fields"`
	// Relations lists graph predicates derived from structured entity properties.
	Relations []OntologyRelationSpec `json:"relations"`
	// Domains lists top-level claim domains accepted by OntologyClaim.
	Domains []string `json:"domains"`
	// SafetyBoundary explains why the schema is review-first and should not be treated as verified fact extraction.
	SafetyBoundary string `json:"safety_boundary"`
}

// EntityDossierQuery controls entity dossier filtering in the People Web UI.
type EntityDossierQuery struct {
	// Kind restricts results to a normalized entity kind when provided.
	Kind string `json:"kind,omitempty"`
	// Status restricts results to one verification status when provided.
	Status string `json:"status,omitempty"`
	// Search matches display names, notes, tags, facets, claims, and organization profile fields.
	Search string `json:"search,omitempty"`
	// Limit bounds the number of returned entity summaries.
	Limit int `json:"limit,omitempty"`
	// IncludeSensitive allows contact and sensitive claim previews in the local operator UI response.
	IncludeSensitive bool `json:"include_sensitive,omitempty"`
}

// DossierFieldCoverage stores one ontology coverage counter for the dossier dashboard.
type DossierFieldCoverage struct {
	// Field is the stable field or field group name.
	Field string `json:"field"`
	// Present counts records with at least one value in this field group.
	Present int `json:"present"`
	// Missing counts records without any value in this field group.
	Missing int `json:"missing"`
	// Ratio is Present divided by total eligible records.
	Ratio float64 `json:"ratio"`
}

// DossierRecordSummary is a compact structured entity card for high-density UI rendering.
type DossierRecordSummary struct {
	// ID is the stable local people-memory identifier.
	ID string `json:"id"`
	// DisplayName is the normalized entity label.
	DisplayName string `json:"display_name"`
	// EntityKind is person, company, organization, institution, community, government, or unknown.
	EntityKind string `json:"entity_kind"`
	// VerificationStatus is needs_review, verified, or rejected.
	VerificationStatus string `json:"verification_status"`
	// ImportanceToUser is the local priority label when known.
	ImportanceToUser string `json:"importance_to_user,omitempty"`
	// CurrentState is the reviewable status label when known.
	CurrentState string `json:"current_state,omitempty"`
	// CompletenessRatio estimates how much of the recommended ontology is populated for this entity.
	CompletenessRatio float64 `json:"completeness_ratio"`
	// ContactCount counts stored contact points without exposing values by default.
	ContactCount int `json:"contact_count"`
	// SocialCount counts stored social profiles.
	SocialCount int `json:"social_count"`
	// ImportantDateCount counts birthdays, anniversaries, and reminders.
	ImportantDateCount int `json:"important_date_count"`
	// PreferenceCount counts durable entity-specific preferences.
	PreferenceCount int `json:"preference_count"`
	// AffiliationCount counts explicit entity-to-entity links.
	AffiliationCount int `json:"affiliation_count"`
	// ClaimCount counts generic ontology claims.
	ClaimCount int `json:"claim_count"`
	// FacetCount counts typed ontology facets.
	FacetCount int `json:"facet_count"`
	// MissingFields lists high-value ontology gaps for this entity.
	MissingFields []string `json:"missing_fields,omitempty"`
	// Claims contains bounded claim previews when the caller requests sensitive data or the claim is non-sensitive.
	Claims []OntologyClaim `json:"claims,omitempty"`
	// ReviewWarnings contains actionable warnings for verification and automation readiness.
	ReviewWarnings []string `json:"review_warnings,omitempty"`
}

// EntityDossierReport summarizes the entire structured entity registry for the high-density People UI.
type EntityDossierReport struct {
	// GeneratedAt is the UTC time used to assemble the report.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized filter applied to the report.
	Query EntityDossierQuery `json:"query"`
	// TotalRecords counts all records in the normalized workspace before filtering.
	TotalRecords int `json:"total_records"`
	// ReturnedRecords counts record summaries returned after filtering and limiting.
	ReturnedRecords int `json:"returned_records"`
	// ByKind counts all records by entity kind.
	ByKind map[string]int `json:"by_kind"`
	// ByVerificationStatus counts all records by verification status.
	ByVerificationStatus map[string]int `json:"by_verification_status"`
	// ByClaimDomain counts generic ontology claims by domain.
	ByClaimDomain map[string]int `json:"by_claim_domain"`
	// FieldCoverage stores high-value ontology field group coverage.
	FieldCoverage []DossierFieldCoverage `json:"field_coverage"`
	// Records contains compact summaries optimized for large Web UI tables.
	Records []DossierRecordSummary `json:"records"`
	// Recommendations contains short maintenance recommendations ordered by likely practical value.
	Recommendations []string `json:"recommendations,omitempty"`
	// Explanation states how the report should be interpreted.
	Explanation string `json:"explanation"`
}

// BuildExpandedOntologySchema returns the local schema used to structure people, institutions, communities, and legal entities.
func BuildExpandedOntologySchema() OntologySchema {
	now := time.Now().UTC()
	kinds := []OntologyEntitySpec{
		{Kind: EntityKindPerson, Label: "Person", Description: "A natural person mentioned by the current user or imported into local memory.", RecommendedFields: []string{"display_name", "relationship_to_user", "current_state", "importance_to_user", "contacts_or_social", "preferences_or_dates", "verification_status"}},
		{Kind: EntityKindCompany, Label: "Company / legal entity", Description: "A commercial legal entity, business group, startup, partnership, or corporate actor.", RecommendedFields: []string{"display_name", "legal_profile.entity_type", "legal_profile.jurisdiction", "legal_profile.activity_summary", "legal_profile.market_orientation", "current_state", "importance_to_user", "verification_status"}},
		{Kind: EntityKindOrganization, Label: "Organization", Description: "A formal or informal organization that is not better represented as company, institution, community, or government.", RecommendedFields: []string{"display_name", "legal_profile.activity_summary", "affiliations", "ontology_facets", "current_state", "verification_status"}},
		{Kind: EntityKindInstitution, Label: "Institution", Description: "An educational, cultural, public, or formal institution with social or legal continuity.", RecommendedFields: []string{"display_name", "legal_profile.jurisdiction", "legal_profile.activity_summary", "affiliations", "current_state", "verification_status"}},
		{Kind: EntityKindCommunity, Label: "Community / club", Description: "A club, association, community, user group, network, or informal collective.", RecommendedFields: []string{"display_name", "relationship_to_user", "activity_summary", "affiliations", "current_state", "verification_status"}},
		{Kind: EntityKindGovernment, Label: "Government body", Description: "A state, municipal, regulator, ministry, public agency, or corporate-public authority.", RecommendedFields: []string{"display_name", "legal_profile.jurisdiction", "legal_profile.activity_summary", "contacts_or_social", "current_state", "verification_status"}},
	}
	fields := []OntologyFieldSpec{
		fieldSpec(OntologyClaimDomainIdentity, "display_name", "Display name", "Primary local label for the entity; not proof of legal identity.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "personal", true, "Alice Example", "Acme LLC"),
		fieldSpec(OntologyClaimDomainIdentity, "age", "Age", "Explicitly supplied age; should be reviewed because it can become stale.", []string{EntityKindPerson}, "personal", true, "35"),
		fieldSpec(OntologyClaimDomainIdentity, "birthday", "Birthday", "Verified birthday or birthday candidate used only after reminder confirmation.", []string{EntityKindPerson}, "personal", true, "1990-01-02"),
		fieldSpec(OntologyClaimDomainRelationship, "relationship_to_user", "Relationship to user", "How the current user says this entity relates to them.", []string{EntityKindPerson, EntityKindCommunity, EntityKindCompany, EntityKindOrganization}, "personal", true, "colleague", "client", "friend"),
		fieldSpec(OntologyClaimDomainCapability, "profession", "Profession", "Explicitly stated profession, role family, or occupational category.", []string{EntityKindPerson}, "normal", true, "software engineer", "lawyer"),
		fieldSpec(OntologyClaimDomainCapability, "skill", "Skill", "Explicitly stated skill or capability; not inferred competence scoring.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindCommunity}, "normal", true, "Go", "finance", "operations"),
		fieldSpec(OntologyClaimDomainCommunication, "contact", "Contact point", "Email, phone, messenger, or profile value whose usage still requires operator confirmation.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "contact", true, "email", "telegram"),
		fieldSpec(OntologyClaimDomainCommunication, "preferred_channel", "Preferred channel", "Explicit communication channel preference for this entity.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization}, "personal", true, "email", "telegram"),
		fieldSpec(OntologyClaimDomainPreference, "preference", "Preference", "Explicit entity-specific preference with provenance and confidence.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindCommunity}, "personal", true, "food: vegetarian", "communication: short emails"),
		fieldSpec(OntologyClaimDomainLifecycle, "current_state", "Current state", "Explicit current status such as active, watch, inactive, uncertain, or needs_followup.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "normal", true, "active", "watch"),
		fieldSpec(OntologyClaimDomainLifecycle, "importance_to_user", "Importance to user", "Local prioritization label supplied by the user or reviewer; not objective public importance.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "personal", true, "high", "critical"),
		fieldSpec(OntologyClaimDomainOrganization, "legal_name", "Legal name", "Registered or formal name when explicitly known.", []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindGovernment}, "normal", true, "Acme Incorporated"),
		fieldSpec(OntologyClaimDomainOrganization, "jurisdiction", "Jurisdiction", "Explicit legal, fiscal, operating, or public-authority jurisdiction.", []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindGovernment}, "normal", true, "EU", "Moldova"),
		fieldSpec(OntologyClaimDomainOrganization, "market", "Market", "Market, region, customer segment, or domain orientation.", []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity}, "normal", true, "travel", "crypto"),
		fieldSpec(OntologyClaimDomainOrganization, "revenue_model", "Revenue model", "Explicitly described monetization or operating model.", []string{EntityKindCompany, EntityKindOrganization}, "normal", true, "subscription", "marketplace fees"),
		fieldSpec(OntologyClaimDomainRisk, "success_signal", "Success signal", "Explicit non-secret success indicator such as adoption, growth, award, or reputation.", []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity}, "normal", true, "rapid adoption"),
		fieldSpec(OntologyClaimDomainRisk, "risk_signal", "Risk signal", "Explicit non-secret risk or uncertainty indicator; not hidden risk scoring.", []string{EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "normal", true, "litigation", "unstable funding"),
		fieldSpec(OntologyClaimDomainPlan, "follow_up", "Follow-up", "Explicit future action or reminder involving this entity.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "personal", true, "send proposal next week"),
		fieldSpec(OntologyClaimDomainGovernance, "retention", "Retention", "Local retention policy for this entity or field group.", []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, "governance", true, "review_30d", "erase_on_request"),
	}
	relations := []OntologyRelationSpec{
		{Predicate: "has_claim", Label: "has claim", Description: "Links an entity node to a normalized ontology claim node.", SourceKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, TargetKinds: []string{"ontology_claim"}, Weighted: true, AllowsParallelEdges: true},
		{Predicate: "has_contact", Label: "has contact", Description: "Links an entity to a contact-channel bucket without exposing raw contact values in graph labels.", SourceKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, TargetKinds: []string{"contact_channel"}, Weighted: true, AllowsParallelEdges: true},
		{Predicate: "affiliated_with", Label: "affiliated with", Description: "Links an entity to a named organization, community, institution, company, or person.", SourceKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, TargetKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindInstitution, EntityKindCommunity, EntityKindGovernment}, Weighted: true, AllowsParallelEdges: true},
		{Predicate: "related_as", Label: "related as", Description: "Links an entity to a local relationship category for the current user.", SourceKinds: []string{EntityKindPerson, EntityKindCompany, EntityKindOrganization, EntityKindCommunity}, TargetKinds: []string{"relationship"}, Weighted: true, AllowsParallelEdges: false},
	}
	return OntologySchema{Version: 2, GeneratedAt: now, EntityKinds: kinds, Fields: fields, Relations: relations, Domains: []string{OntologyClaimDomainIdentity, OntologyClaimDomainRelationship, OntologyClaimDomainLifecycle, OntologyClaimDomainOrganization, OntologyClaimDomainCommunication, OntologyClaimDomainPreference, OntologyClaimDomainCapability, OntologyClaimDomainGovernance, OntologyClaimDomainRisk, OntologyClaimDomainPlan}, SafetyBoundary: "The ontology is a local, review-first memory schema. Extracted values are candidates, not verified facts, and automation should use verified records or explicit operator confirmations for high-impact actions."}
}

// BuildEntityDossierReport creates high-density registry diagnostics for the People Web UI.
func BuildEntityDossierReport(workspace Workspace, query EntityDossierQuery) EntityDossierReport {
	workspace.ensure()
	query = normalizeDossierQuery(query)
	report := EntityDossierReport{GeneratedAt: time.Now().UTC(), Query: query, ByKind: map[string]int{}, ByVerificationStatus: map[string]int{}, ByClaimDomain: map[string]int{}, Explanation: "Dossier summaries are derived from local structured memory. They expose coverage, verification, and automation-readiness gaps without claiming that review-pending extractions are facts."}
	coverage := map[string]*DossierFieldCoverage{}
	for _, raw := range workspace.Records {
		record := NormalizeRecord(raw)
		report.TotalRecords++
		increment(report.ByKind, record.EntityKind)
		increment(report.ByVerificationStatus, record.VerificationStatus)
		for _, claim := range record.OntologyClaims {
			increment(report.ByClaimDomain, claim.Domain)
		}
		summary := summarizeDossierRecord(record, query.IncludeSensitive)
		for _, field := range recommendedCoverageFields(record) {
			trackCoverage(coverage, field, !containsString(summary.MissingFields, field))
		}
		if !matchesDossierQuery(record, query) {
			continue
		}
		report.Records = append(report.Records, summary)
	}
	report.FieldCoverage = coverageSlice(coverage)
	sort.SliceStable(report.Records, func(i int, j int) bool {
		if report.Records[i].CompletenessRatio != report.Records[j].CompletenessRatio {
			return report.Records[i].CompletenessRatio < report.Records[j].CompletenessRatio
		}
		if report.Records[i].VerificationStatus != report.Records[j].VerificationStatus {
			return report.Records[i].VerificationStatus == DefaultVerificationStatus
		}
		return report.Records[i].DisplayName < report.Records[j].DisplayName
	})
	if len(report.Records) > query.Limit {
		report.Records = report.Records[:query.Limit]
	}
	report.ReturnedRecords = len(report.Records)
	report.Recommendations = dossierRecommendations(report)
	return report
}

// ExtractOntologyCandidates builds additional review-pending records and claims from explicit labels not handled by the baseline extractor.
func ExtractOntologyCandidates(text string, now time.Time, evidence EvidenceItem) []PersonRecord {
	records := map[string]PersonRecord{}
	for _, match := range ageOntologyPattern.FindAllStringSubmatch(text, 8) {
		if len(match) < 3 {
			continue
		}
		age, err := strconv.Atoi(match[2])
		if err != nil || age <= 0 || age > 130 {
			continue
		}
		record := baseCandidate(nameFromOptionalCapture(text, match[1]), now, evidence)
		record.Age = age
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainIdentity, "age", strconv.Itoa(age), "years", "", 0.62, "personal", now))
		record.Confidence = 0.62
		mergeCandidate(records, record)
	}
	for _, match := range positionOntologyPattern.FindAllStringSubmatch(text, 8) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		record.Position = boundedHumanText(submatch(match, 2), 160)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCapability, "role", record.Position, "", "", 0.58, "normal", now))
		record.Confidence = 0.58
		mergeCandidate(records, record)
	}
	for _, match := range importanceOntologyPattern.FindAllStringSubmatch(text, 8) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		record.ImportanceToUser = normalizeLooseToken(submatch(match, 2), 64)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainLifecycle, "importance_to_user", record.ImportanceToUser, "", "local_priority", 0.57, "personal", now))
		record.Confidence = 0.57
		mergeCandidate(records, record)
	}
	for _, match := range stateOntologyPattern.FindAllStringSubmatch(text, 8) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		record.CurrentState = normalizeLooseToken(submatch(match, 2), 64)
		record.StatusSummary = boundedHumanText(submatch(match, 2), 180)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainLifecycle, "current_state", record.CurrentState, "", "reviewable_status", 0.55, "normal", now))
		record.Confidence = 0.55
		mergeCandidate(records, record)
	}
	for _, match := range messengerOntologyPattern.FindAllStringSubmatch(text, 10) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 2)), now, evidence)
		kind := normalizeMessengerKind(submatch(match, 1))
		value := strings.TrimSpace(submatch(match, 3))
		record.Contacts = append(record.Contacts, ContactPoint{Kind: kind, Value: value, Label: "messenger", Verified: false})
		record.SocialAccounts = append(record.SocialAccounts, socialAccountFromValue(value))
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCommunication, "messenger", kind, "", "contact_candidate", 0.63, "contact", now))
		record.Confidence = 0.63
		mergeCandidate(records, record)
	}
	for _, match := range affiliationOntologyPattern.FindAllStringSubmatch(text, 8) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		entity := cleanOrganizationName(submatch(match, 2))
		if entity == "" {
			continue
		}
		record.Affiliations = append(record.Affiliations, Affiliation{EntityName: entity, EntityKind: EntityKindOrganization, Relation: "affiliated_with", Confidence: 0.55, Source: OntologyClaimSourceConversationHeuristic})
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainRelationship, "affiliation", entity, "", "candidate", 0.55, "normal", now))
		record.Confidence = 0.55
		mergeCandidate(records, record)
	}
	for _, match := range skillOntologyPattern.FindAllStringSubmatch(text, 8) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		for _, skill := range splitClaimValues(submatch(match, 2), 12) {
			record.OntologyFacets = append(record.OntologyFacets, OntologyFacet{Kind: "skill", Value: skill, Weight: 0.55, Confidence: 0.55, Source: OntologyClaimSourceConversationHeuristic})
			record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainCapability, "skill", skill, "", "explicit", 0.55, "normal", now))
		}
		record.Confidence = 0.55
		mergeCandidate(records, record)
	}
	for _, match := range planOntologyPattern.FindAllStringSubmatch(text, 6) {
		record := baseCandidate(nameFromOptionalCapture(text, submatch(match, 1)), now, evidence)
		value := boundedHumanText(submatch(match, 2), 240)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainPlan, "follow_up", value, "", "needs_confirmation", 0.52, "personal", now))
		record.Confidence = 0.52
		mergeCandidate(records, record)
	}
	for _, record := range ExtractOrganizationOntologyCandidates(text, now, evidence) {
		mergeCandidate(records, record)
	}
	result := make([]PersonRecord, 0, len(records))
	for _, record := range records {
		result = append(result, NormalizeRecord(record))
	}
	sort.SliceStable(result, func(i int, j int) bool { return result[i].DisplayName < result[j].DisplayName })
	return result
}

// ExtractOrganizationOntologyCandidates extracts deeper organization properties from explicit labels in text.
func ExtractOrganizationOntologyCandidates(text string, now time.Time, evidence EvidenceItem) []PersonRecord {
	orgName := cleanOrganizationName(firstSubmatch(organizationPattern, text, 2))
	if orgName == "" {
		return nil
	}
	kind := entityKindFromLabel(firstSubmatch(organizationPattern, text, 1))
	record := baseCandidate(orgName, now, evidence)
	record.EntityKind = kind
	record.LegalProfile.EntityType = boundedHumanText(firstSubmatch(organizationPattern, text, 1), 80)
	record.LegalProfile.LegalName = boundedHumanText(firstSubmatch(legalNameOntologyPattern, text, 1), 180)
	record.LegalProfile.RevenueModel = boundedHumanText(firstSubmatch(revenueOntologyPattern, text, 1), 180)
	if signal := boundedHumanText(firstSubmatch(successSignalOntologyPattern, text, 1), 180); signal != "" {
		record.LegalProfile.SuccessSignals = append(record.LegalProfile.SuccessSignals, signal)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainRisk, "success_signal", signal, "", "explicit", 0.56, "normal", now))
	}
	if signal := boundedHumanText(firstSubmatch(riskSignalOntologyPattern, text, 1), 180); signal != "" {
		record.LegalProfile.RiskSignals = append(record.LegalProfile.RiskSignals, signal)
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainRisk, "risk_signal", signal, "", "explicit", 0.56, "normal", now))
	}
	if record.LegalProfile.LegalName != "" {
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainOrganization, "legal_name", record.LegalProfile.LegalName, "", "explicit", 0.58, "normal", now))
	}
	if record.LegalProfile.RevenueModel != "" {
		record.OntologyClaims = append(record.OntologyClaims, newOntologyClaim(OntologyClaimDomainOrganization, "revenue_model", record.LegalProfile.RevenueModel, "", "explicit", 0.55, "normal", now))
	}
	if record.LegalProfile.IsZero() && len(record.OntologyClaims) == 0 {
		return nil
	}
	record.Confidence = 0.56
	return []PersonRecord{record}
}

// normalizeOntologyClaims trims, bounds, deduplicates, and clamps generic ontology claims.
func normalizeOntologyClaims(items []OntologyClaim) []OntologyClaim {
	result := make([]OntologyClaim, 0, len(items))
	seen := map[string]int{}
	for _, item := range items {
		item.Domain = normalizeOntologyDomain(item.Domain)
		item.Field = normalizeLooseToken(item.Field, 80)
		item.Value = boundedHumanText(item.Value, 500)
		item.Unit = normalizeLooseToken(item.Unit, 32)
		item.Qualifier = normalizeLooseToken(item.Qualifier, 80)
		item.Confidence = clamp01(item.Confidence)
		item.Weight = clamp01(item.Weight)
		item.Source = normalizeLooseToken(item.Source, 80)
		if item.Source == "" {
			item.Source = OntologyClaimSourceManual
		}
		item.VerificationStatus = normalizeVerificationStatus(item.VerificationStatus)
		item.Sensitivity = normalizeLooseToken(item.Sensitivity, 48)
		if item.Sensitivity == "" {
			item.Sensitivity = "normal"
		}
		if item.Domain == "" || item.Field == "" || item.Value == "" {
			continue
		}
		if item.FirstSeenAt.IsZero() && !item.LastSeenAt.IsZero() {
			item.FirstSeenAt = item.LastSeenAt
		}
		if item.LastSeenAt.IsZero() && !item.FirstSeenAt.IsZero() {
			item.LastSeenAt = item.FirstSeenAt
		}
		if item.EvidenceCount < 0 {
			item.EvidenceCount = 0
		}
		key := strings.ToLower(item.Domain + "|" + item.Field + "|" + item.Value + "|" + item.Qualifier)
		if existingIndex, ok := seen[key]; ok {
			existing := result[existingIndex]
			if item.Confidence > existing.Confidence {
				existing.Confidence = item.Confidence
			}
			if item.Weight > existing.Weight {
				existing.Weight = item.Weight
			}
			if claimStatusRank(item.VerificationStatus) > claimStatusRank(existing.VerificationStatus) {
				existing.VerificationStatus = item.VerificationStatus
			}
			existing.EvidenceCount += maxInt(item.EvidenceCount, 1)
			if existing.FirstSeenAt.IsZero() || (!item.FirstSeenAt.IsZero() && item.FirstSeenAt.Before(existing.FirstSeenAt)) {
				existing.FirstSeenAt = item.FirstSeenAt
			}
			if item.LastSeenAt.After(existing.LastSeenAt) {
				existing.LastSeenAt = item.LastSeenAt
			}
			result[existingIndex] = existing
			continue
		}
		seen[key] = len(result)
		if item.EvidenceCount == 0 {
			item.EvidenceCount = 1
		}
		result = append(result, item)
	}
	sort.SliceStable(result, func(i int, j int) bool {
		if result[i].Domain != result[j].Domain {
			return result[i].Domain < result[j].Domain
		}
		if result[i].Field != result[j].Field {
			return result[i].Field < result[j].Field
		}
		return result[i].Value < result[j].Value
	})
	if len(result) > 160 {
		result = result[:160]
	}
	return result
}

// newOntologyClaim creates one normalized review-pending claim candidate.
func newOntologyClaim(domain string, field string, value string, unit string, qualifier string, confidence float64, sensitivity string, now time.Time) OntologyClaim {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	confidence = clamp01(confidence)
	return OntologyClaim{Domain: domain, Field: field, Value: value, Unit: unit, Qualifier: qualifier, Confidence: confidence, Weight: confidence, Source: OntologyClaimSourceConversationHeuristic, VerificationStatus: DefaultVerificationStatus, Sensitivity: sensitivity, FirstSeenAt: now.UTC(), LastSeenAt: now.UTC(), EvidenceCount: 1}
}

// normalizeOntologyDomain maps imported claim domains to stable schema domains.
func normalizeOntologyDomain(value string) string {
	value = normalizeLooseToken(value, 64)
	switch value {
	case "id", "identity", "identifier", "name", "birthday", "age":
		return OntologyClaimDomainIdentity
	case "relation", "relationship", "affiliation", "social":
		return OntologyClaimDomainRelationship
	case "status", "state", "lifecycle", "activity":
		return OntologyClaimDomainLifecycle
	case "org", "organization", "company", "business", "institution", "government", "market", "jurisdiction", "revenue":
		return OntologyClaimDomainOrganization
	case "contact", "communication", "messenger", "email", "channel":
		return OntologyClaimDomainCommunication
	case "preference", "likes", "dislikes":
		return OntologyClaimDomainPreference
	case "skill", "capability", "profession", "role", "competency":
		return OntologyClaimDomainCapability
	case "privacy", "retention", "governance", "consent", "provenance":
		return OntologyClaimDomainGovernance
	case "risk", "success", "compliance", "uncertainty":
		return OntologyClaimDomainRisk
	case "plan", "intent", "follow_up", "reminder":
		return OntologyClaimDomainPlan
	default:
		return value
	}
}

func fieldSpec(domain string, field string, label string, description string, appliesTo []string, sensitivity string, reviewRequired bool, examples ...string) OntologyFieldSpec {
	return OntologyFieldSpec{Domain: domain, Field: field, Label: label, Description: description, AppliesTo: appliesTo, Sensitivity: sensitivity, ReviewRequired: reviewRequired, Examples: examples}
}

func normalizeDossierQuery(query EntityDossierQuery) EntityDossierQuery {
	rawKind := strings.TrimSpace(query.Kind)
	if rawKind == "" {
		query.Kind = ""
	} else {
		query.Kind = normalizeEntityKind(rawKind)
	}
	query.Status = normalizeLooseToken(query.Status, 64)
	query.Search = strings.ToLower(boundedHumanText(query.Search, 160))
	if query.Limit <= 0 || query.Limit > 500 {
		query.Limit = 120
	}
	return query
}

func summarizeDossierRecord(record PersonRecord, includeSensitive bool) DossierRecordSummary {
	missing := recordMissingOntologyFields(record)
	recommended := recommendedCoverageFields(record)
	complete := 1.0
	if len(recommended) > 0 {
		complete = 1 - float64(len(missing))/float64(len(recommended))
	}
	summary := DossierRecordSummary{ID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, VerificationStatus: record.VerificationStatus, ImportanceToUser: record.ImportanceToUser, CurrentState: record.CurrentState, CompletenessRatio: clamp01(complete), ContactCount: len(record.Contacts), SocialCount: len(record.SocialAccounts), ImportantDateCount: len(record.ImportantDates), PreferenceCount: len(record.Preferences), AffiliationCount: len(record.Affiliations), ClaimCount: len(record.OntologyClaims), FacetCount: len(record.OntologyFacets), MissingFields: missing}
	for _, claim := range record.OntologyClaims {
		if includeSensitive || claim.Sensitivity == "" || claim.Sensitivity == "normal" || claim.Sensitivity == "governance" {
			summary.Claims = append(summary.Claims, claim)
		}
		if claim.VerificationStatus == DefaultVerificationStatus {
			summary.ReviewWarnings = appendUniqueHuman(summary.ReviewWarnings, "claim needs review: "+claim.Domain+"."+claim.Field)
		}
	}
	if record.VerificationStatus == DefaultVerificationStatus {
		summary.ReviewWarnings = appendUniqueHuman(summary.ReviewWarnings, "record needs review before high-impact automation")
	}
	if len(record.Contacts) > 0 && !hasVerifiedContact(record) {
		summary.ReviewWarnings = appendUniqueHuman(summary.ReviewWarnings, "contact values are present but not verified")
	}
	if len(missing) > 0 {
		summary.ReviewWarnings = appendUniqueHuman(summary.ReviewWarnings, "missing high-value fields: "+strings.Join(missing, ", "))
	}
	return summary
}

func recommendedCoverageFields(record PersonRecord) []string {
	base := []string{"display_name", "verification_status", "importance_to_user", "current_state", "privacy_retention"}
	if record.EntityKind == EntityKindPerson {
		return append(base, "relationship_to_user", "contact_or_social", "preference_or_date")
	}
	if record.EntityKind == EntityKindUnknown {
		return base
	}
	return append(base, "organization_activity", "organization_jurisdiction", "organization_market")
}

func recordMissingOntologyFields(record PersonRecord) []string {
	missing := make([]string, 0)
	addMissing := func(field string, present bool) {
		if !present {
			missing = append(missing, field)
		}
	}
	addMissing("display_name", record.DisplayName != "")
	addMissing("verification_status", record.VerificationStatus != "")
	addMissing("importance_to_user", record.ImportanceToUser != "")
	addMissing("current_state", record.CurrentState != "")
	addMissing("privacy_retention", record.PrivacyPolicy.Retention != "")
	if record.EntityKind == EntityKindPerson {
		addMissing("relationship_to_user", record.RelationshipToUser != "")
		addMissing("contact_or_social", len(record.Contacts)+len(record.SocialAccounts) > 0)
		addMissing("preference_or_date", len(record.Preferences)+len(record.ImportantDates) > 0)
	} else if record.EntityKind != EntityKindUnknown {
		addMissing("organization_activity", record.LegalProfile.ActivitySummary != "")
		addMissing("organization_jurisdiction", record.LegalProfile.Jurisdiction != "")
		addMissing("organization_market", len(record.LegalProfile.MarketOrientation) > 0)
	}
	return missing
}

func matchesDossierQuery(record PersonRecord, query EntityDossierQuery) bool {
	if query.Kind != "" && record.EntityKind != query.Kind {
		return false
	}
	if query.Status != "" && record.VerificationStatus != query.Status {
		return false
	}
	if query.Search == "" {
		return true
	}
	haystack := strings.ToLower(record.DisplayName + " " + record.GivenName + " " + record.FamilyName + " " + record.Profession + " " + record.Organization + " " + record.Position + " " + record.RelationshipToUser + " " + record.ImportanceToUser + " " + record.CurrentState + " " + record.StatusSummary + " " + record.Notes + " " + record.LegalProfile.ActivitySummary + " " + record.LegalProfile.Jurisdiction + " " + record.LegalProfile.RevenueModel + " " + strings.Join(record.Tags, " ") + " " + strings.Join(record.LegalProfile.MarketOrientation, " "))
	for _, facet := range record.OntologyFacets {
		haystack += " " + strings.ToLower(facet.Kind+" "+facet.Value)
	}
	for _, claim := range record.OntologyClaims {
		haystack += " " + strings.ToLower(claim.Domain+" "+claim.Field+" "+claim.Value)
	}
	return strings.Contains(haystack, query.Search)
}

func trackCoverage(items map[string]*DossierFieldCoverage, field string, present bool) {
	item := items[field]
	if item == nil {
		item = &DossierFieldCoverage{Field: field}
		items[field] = item
	}
	if present {
		item.Present++
	} else {
		item.Missing++
	}
}

func coverageSlice(items map[string]*DossierFieldCoverage) []DossierFieldCoverage {
	result := make([]DossierFieldCoverage, 0, len(items))
	for _, item := range items {
		total := item.Present + item.Missing
		if total > 0 {
			item.Ratio = float64(item.Present) / float64(total)
		}
		result = append(result, *item)
	}
	sort.SliceStable(result, func(i int, j int) bool {
		if result[i].Ratio != result[j].Ratio {
			return result[i].Ratio < result[j].Ratio
		}
		return result[i].Field < result[j].Field
	})
	return result
}

func dossierRecommendations(report EntityDossierReport) []string {
	recs := make([]string, 0)
	if report.TotalRecords == 0 {
		return []string{"entity registry is empty; add or extract explicit entities before graph automation"}
	}
	if report.ByVerificationStatus[DefaultVerificationStatus] > 0 {
		recs = append(recs, "review unverified entity records before enabling contact, calendar, or provider automation")
	}
	for _, coverage := range report.FieldCoverage {
		if coverage.Ratio < 0.5 {
			recs = append(recs, "improve ontology coverage for "+coverage.Field)
		}
	}
	if report.ByClaimDomain[OntologyClaimDomainCommunication] > 0 {
		recs = append(recs, "verify contact and messenger claims before sending messages on the user's behalf")
	}
	sort.Strings(recs)
	if len(recs) > 12 {
		return recs[:12]
	}
	return recs
}

func nameFromOptionalCapture(text string, value string) string {
	name := cleanHumanName(value)
	if name != "" {
		return name
	}
	if name = firstLabeledName(text); name != "" {
		return name
	}
	return "Unknown person"
}

func submatch(match []string, index int) string {
	if index < 0 || index >= len(match) {
		return ""
	}
	return strings.TrimSpace(match[index])
}

func normalizeMessengerKind(value string) string {
	value = normalizeLooseToken(value, 40)
	switch value {
	case "tg", "telegram", "телеграм":
		return "telegram"
	case "whatsapp", "ватсап":
		return "whatsapp"
	case "signal":
		return "signal"
	case "viber", "вайбер":
		return "viber"
	case "skype":
		return "skype"
	default:
		return "messenger"
	}
}

func splitClaimValues(value string, limit int) []string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ';' || r == '/' || r == '|' })
	result := make([]string, 0, len(parts))
	seen := map[string]struct{}{}
	for _, part := range parts {
		part = boundedHumanText(part, 80)
		if part == "" {
			continue
		}
		key := strings.ToLower(part)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, part)
		if len(result) >= limit {
			break
		}
	}
	return result
}

func hasVerifiedContact(record PersonRecord) bool {
	for _, contact := range record.Contacts {
		if contact.Verified {
			return true
		}
	}
	return false
}

func appendUniqueHuman(items []string, value string) []string {
	value = boundedHumanText(value, 220)
	if value == "" {
		return items
	}
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func maxInt(left int, right int) int {
	if left > right {
		return left
	}
	return right
}
