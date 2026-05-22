package knowledgegraph

import (
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/people"
)

const (
	// SourceFactObjectNode identifies a knowledge-graph node in source-fact backlink rows.
	SourceFactObjectNode = "node"
	// SourceFactObjectEdge identifies a knowledge-graph edge in source-fact backlink rows.
	SourceFactObjectEdge = "edge"
	// SourceFactGraphCorrectionPrefix prefixes source identifiers created by graph correction overlay entries.
	SourceFactGraphCorrectionPrefix = "graph_correction:"
)

// SourceFactBacklinkQuery selects effective graph objects whose source people-memory facts should be traced.
type SourceFactBacklinkQuery struct {
	// ObjectID optionally restricts the report to one effective node or edge identifier.
	ObjectID string `json:"object_id,omitempty"`
	// Limit bounds the number of graph objects returned for Web UI rendering latency.
	Limit int `json:"limit,omitempty"`
}

// SourceFactBacklinkReport explains how effective graph objects map back to editable people-memory facts.
type SourceFactBacklinkReport struct {
	// GeneratedAt is the UTC time when the report was assembled.
	GeneratedAt time.Time `json:"generated_at"`
	// Query is the normalized backlink query that produced the report.
	Query SourceFactBacklinkQuery `json:"query"`
	// TotalGraphObjects is the number of effective graph objects considered before the limit was applied.
	TotalGraphObjects int `json:"total_graph_objects"`
	// ReturnedGraphObjects is the number of graph objects included in Items.
	ReturnedGraphObjects int `json:"returned_graph_objects"`
	// TotalBacklinks is the number of people-memory record links returned across all objects.
	TotalBacklinks int `json:"total_backlinks"`
	// MissingSourceRecords counts source identifiers that no longer resolve to people-memory records.
	MissingSourceRecords int `json:"missing_source_records"`
	// ManualGraphObjects counts graph objects whose provenance comes only from graph correction overlay entries.
	ManualGraphObjects int `json:"manual_graph_objects"`
	// Items contains object-level provenance rows ordered by object type and label.
	Items []SourceFactBacklinkItem `json:"items"`
	// Findings contains deterministic warnings and observations for operator review.
	Findings []string `json:"findings,omitempty"`
	// Checklist gives no-code review steps for preserving graph provenance while editing facts.
	Checklist []string `json:"checklist"`
}

// SourceFactBacklinkItem links one effective graph node or edge to its source records and editable facts.
type SourceFactBacklinkItem struct {
	// ObjectType is node or edge.
	ObjectType string `json:"object_type"`
	// ObjectID is the stable effective graph object identifier.
	ObjectID string `json:"object_id"`
	// ObjectLabel is a compact human-readable label for the graph object.
	ObjectLabel string `json:"object_label"`
	// Predicate is populated for edge objects and empty for node objects.
	Predicate string `json:"predicate,omitempty"`
	// SourceIDs contains the normalized non-empty source identifiers attached to the graph object.
	SourceIDs []string `json:"source_ids,omitempty"`
	// CorrectionIDs contains graph correction identifiers that contributed this object.
	CorrectionIDs []string `json:"correction_ids,omitempty"`
	// Records contains people-memory backlinks for source identifiers that resolve to records.
	Records []SourcePeopleRecordLink `json:"records,omitempty"`
	// MissingSourceIDs contains non-correction source identifiers that no longer resolve to records.
	MissingSourceIDs []string `json:"missing_source_ids,omitempty"`
	// Explanation describes the graph-object provenance in user-facing language.
	Explanation string `json:"explanation"`
}

// SourcePeopleRecordLink describes one people-memory record behind an effective graph object.
type SourcePeopleRecordLink struct {
	// RecordID identifies the editable people-memory record.
	RecordID string `json:"record_id"`
	// DisplayName is the current record label shown in the People UI.
	DisplayName string `json:"display_name"`
	// EntityKind is the normalized people-memory entity kind.
	EntityKind string `json:"entity_kind"`
	// VerificationStatus is the current record-level review status.
	VerificationStatus string `json:"verification_status"`
	// Source identifies the extractor, importer, or manual workflow that created the record.
	Source string `json:"source,omitempty"`
	// Confidence is the current record-level confidence score.
	Confidence float64 `json:"confidence"`
	// EditableFacts contains exact field or claim rows that likely produced the graph object.
	EditableFacts []EditableSourceFact `json:"editable_facts,omitempty"`
	// Evidence contains bounded provenance snippets retained by people-memory governance.
	Evidence []people.EvidenceItem `json:"evidence,omitempty"`
	// ReviewHistory contains record-level verification transitions relevant to trust review.
	ReviewHistory []people.VerificationEvent `json:"review_history,omitempty"`
	// EditEndpoint is the API endpoint for record-level edits.
	EditEndpoint string `json:"edit_endpoint"`
	// Explanation explains how this record should be edited without losing provenance.
	Explanation string `json:"explanation"`
}

// EditableSourceFact identifies one exact record field or ontology claim that can be corrected from the People UI/API.
type EditableSourceFact struct {
	// FactPath is a stable dotted path such as profession, preferences[0], or ontology_claims[2].
	FactPath string `json:"fact_path"`
	// FactKind is record_field, contact, date, preference, affiliation, ontology_facet, or ontology_claim.
	FactKind string `json:"fact_kind"`
	// DisplayText is a bounded operator-readable rendering of the fact.
	DisplayText string `json:"display_text"`
	// Value is the primary editable value associated with the fact.
	Value string `json:"value,omitempty"`
	// ClaimKey identifies ontology-claim facts for /manax/api/people/facts and claim-review APIs.
	ClaimKey string `json:"claim_key,omitempty"`
	// ClaimIndex is the zero-based ontology-claim index when FactKind is ontology_claim.
	ClaimIndex int `json:"claim_index,omitempty"`
	// EditEndpoint is the preferred API endpoint for editing this fact.
	EditEndpoint string `json:"edit_endpoint"`
	// DeleteEndpoint is the preferred API endpoint for deleting this fact when supported.
	DeleteEndpoint string `json:"delete_endpoint,omitempty"`
	// ReviewEndpoint is the preferred API endpoint for approve/reject review actions when supported.
	ReviewEndpoint string `json:"review_endpoint,omitempty"`
	// MatchedBy explains why this fact was selected for the graph object.
	MatchedBy string `json:"matched_by"`
}

// SourceFactBacklinkReview returns a cross-store graph-to-people provenance report.
func (s *Store) SourceFactBacklinkReview(source people.Workspace, query SourceFactBacklinkQuery) (SourceFactBacklinkReport, error) {
	if s == nil {
		return SourceFactBacklinkReport{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := s.Snapshot()
	if err != nil {
		return SourceFactBacklinkReport{}, err
	}
	return BuildSourceFactBacklinkReport(workspace, source, query), nil
}

// BuildSourceFactBacklinkReport traces effective graph nodes and edges back to source people-memory records.
func BuildSourceFactBacklinkReport(graph Workspace, source people.Workspace, query SourceFactBacklinkQuery) SourceFactBacklinkReport {
	graph.ensure()
	query.ObjectID = strings.TrimSpace(query.ObjectID)
	if query.Limit <= 0 || query.Limit > 500 {
		query.Limit = 120
	}
	records := peopleRecordsByID(source)
	report := SourceFactBacklinkReport{GeneratedAt: time.Now().UTC(), Query: query, Checklist: []string{"Start from the effective graph object, then open the linked people-memory record before editing graph-specific corrections.", "Use /manax/api/people/facts for ontology-claim add/edit/delete operations and /manax/api/people for record-level structured fields.", "Review evidence and verification history before deleting a source fact; a graph correction tombstone should be used only when the graph presentation is wrong.", "Manual graph-correction objects may not have people-memory backlinks; preserve their correction reason if they must remain graph-only."}}
	objects := collectSourceFactGraphObjects(graph, query.ObjectID)
	report.TotalGraphObjects = len(objects)
	for _, object := range objects {
		if len(report.Items) >= query.Limit {
			break
		}
		item := buildSourceFactBacklinkItem(object, records)
		report.ReturnedGraphObjects++
		report.TotalBacklinks += len(item.Records)
		report.MissingSourceRecords += len(item.MissingSourceIDs)
		if len(item.Records) == 0 && len(item.CorrectionIDs) > 0 {
			report.ManualGraphObjects++
		}
		report.Items = append(report.Items, item)
	}
	appendSourceFactFindings(&report)
	return report
}

type sourceFactGraphObject struct {
	objectType string
	id         string
	label      string
	predicate  string
	sourceIDs  []string
	node       *Node
	edge       *Edge
}

func collectSourceFactGraphObjects(graph Workspace, objectID string) []sourceFactGraphObject {
	items := make([]sourceFactGraphObject, 0, len(graph.Nodes)+len(graph.Edges))
	for _, node := range graph.Nodes {
		if objectID != "" && node.ID != objectID {
			continue
		}
		copy := node
		items = append(items, sourceFactGraphObject{objectType: SourceFactObjectNode, id: node.ID, label: node.Label, sourceIDs: normalizeStringSet(node.SourceIDs), node: &copy})
	}
	for _, edge := range graph.Edges {
		if objectID != "" && edge.ID != objectID {
			continue
		}
		copy := edge
		items = append(items, sourceFactGraphObject{objectType: SourceFactObjectEdge, id: edge.ID, label: edge.From + " -> " + edge.To, predicate: edge.Predicate, sourceIDs: normalizeStringSet(edge.SourceIDs), edge: &copy})
	}
	sort.SliceStable(items, func(left int, right int) bool {
		if items[left].objectType != items[right].objectType {
			return items[left].objectType < items[right].objectType
		}
		if items[left].label != items[right].label {
			return items[left].label < items[right].label
		}
		return items[left].id < items[right].id
	})
	return items
}

func buildSourceFactBacklinkItem(object sourceFactGraphObject, records map[string]people.PersonRecord) SourceFactBacklinkItem {
	item := SourceFactBacklinkItem{ObjectType: object.objectType, ObjectID: object.id, ObjectLabel: object.label, Predicate: object.predicate, SourceIDs: append([]string(nil), object.sourceIDs...)}
	seenRecords := map[string]struct{}{}
	for _, sourceID := range object.sourceIDs {
		if strings.HasPrefix(sourceID, SourceFactGraphCorrectionPrefix) {
			item.CorrectionIDs = append(item.CorrectionIDs, strings.TrimPrefix(sourceID, SourceFactGraphCorrectionPrefix))
			continue
		}
		record, ok := records[sourceID]
		if !ok {
			item.MissingSourceIDs = append(item.MissingSourceIDs, sourceID)
			continue
		}
		if _, seen := seenRecords[record.ID]; seen {
			continue
		}
		seenRecords[record.ID] = struct{}{}
		item.Records = append(item.Records, buildSourcePeopleRecordLink(record, object))
	}
	item.CorrectionIDs = normalizeStringSet(item.CorrectionIDs)
	item.MissingSourceIDs = normalizeStringSet(item.MissingSourceIDs)
	item.Explanation = explainSourceFactBacklinkItem(item)
	return item
}

func buildSourcePeopleRecordLink(record people.PersonRecord, object sourceFactGraphObject) SourcePeopleRecordLink {
	record = people.NormalizeRecord(record)
	facts := matchEditableSourceFacts(record, object)
	if len(facts) == 0 {
		facts = append(facts, fallbackEditableSourceFact(record))
	}
	return SourcePeopleRecordLink{RecordID: record.ID, DisplayName: record.DisplayName, EntityKind: record.EntityKind, VerificationStatus: record.VerificationStatus, Source: record.Source, Confidence: record.Confidence, EditableFacts: facts, Evidence: append([]people.EvidenceItem(nil), record.Evidence...), ReviewHistory: append([]people.VerificationEvent(nil), record.VerificationHistory...), EditEndpoint: "/manax/api/people", Explanation: "Open the source record and edit the listed field or claim; rebuilding the graph will then update the generated projection without losing provenance."}
}

func peopleRecordsByID(workspace people.Workspace) map[string]people.PersonRecord {
	records := make(map[string]people.PersonRecord, len(workspace.Records))
	for _, record := range workspace.Records {
		record = people.NormalizeRecord(record)
		if record.ID != "" {
			records[record.ID] = record
		}
	}
	return records
}

func matchEditableSourceFacts(record people.PersonRecord, object sourceFactGraphObject) []EditableSourceFact {
	facts := make([]EditableSourceFact, 0, 8)
	label := normalizedCompareText(object.label)
	predicate := normalizeToken(object.predicate)
	if object.node != nil {
		appendNodeFactMatches(&facts, record, *object.node, label)
		return dedupeEditableFacts(facts)
	}
	if object.edge == nil {
		return nil
	}
	appendEdgeFactMatches(&facts, record, *object.edge, predicate)
	return dedupeEditableFacts(facts)
}

func appendNodeFactMatches(facts *[]EditableSourceFact, record people.PersonRecord, node Node, label string) {
	if normalizedCompareText(record.DisplayName) == label {
		*facts = append(*facts, recordFieldFact("display_name", record.DisplayName, "node label equals record display name"))
	}
	if normalizedCompareText(record.Profession) == label {
		*facts = append(*facts, recordFieldFact("profession", record.Profession, "node label equals record profession"))
	}
	if normalizedCompareText(record.Organization) == label {
		*facts = append(*facts, recordFieldFact("organization", record.Organization, "node label equals record organization"))
	}
	if normalizedCompareText(record.RelationshipToUser) == label {
		*facts = append(*facts, recordFieldFact("relationship_to_user", record.RelationshipToUser, "node label equals relationship-to-user field"))
	}
	if normalizedCompareText(record.LegalProfile.Jurisdiction) == label {
		*facts = append(*facts, recordFieldFact("legal_profile.jurisdiction", record.LegalProfile.Jurisdiction, "node label equals legal-profile jurisdiction"))
	}
	for index, market := range record.LegalProfile.MarketOrientation {
		if normalizedCompareText(market) == label {
			*facts = append(*facts, recordFieldFact(indexedPath("legal_profile.market_orientation", index), market, "node label equals one market-orientation value"))
		}
	}
	for index, contact := range record.Contacts {
		rendered := contact.Kind
		if contact.Label != "" {
			rendered += ":" + contact.Label
		}
		if normalizedCompareText(rendered) == label || normalizedCompareText(contact.Kind) == label {
			*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("contacts", index), FactKind: "contact", DisplayText: rendered, Value: contact.Value, EditEndpoint: "/manax/api/people", MatchedBy: "node label equals contact channel label"})
		}
	}
	for index, date := range record.ImportantDates {
		rendered := date.Kind + ":" + date.Date
		if normalizedCompareText(rendered) == label {
			*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("important_dates", index), FactKind: "date", DisplayText: rendered, Value: date.Date, EditEndpoint: "/manax/api/people", MatchedBy: "node label equals important-date bucket"})
		}
	}
	for index, preference := range record.Preferences {
		rendered := preference.Topic + ":" + preference.Value
		if normalizedCompareText(rendered) == label || normalizedCompareText(preference.Value) == label {
			*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("preferences", index), FactKind: "preference", DisplayText: rendered, Value: preference.Value, EditEndpoint: "/manax/api/people", MatchedBy: "node label equals preference value"})
		}
	}
	for index, affiliation := range record.Affiliations {
		if normalizedCompareText(affiliation.EntityName) == label {
			*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("affiliations", index), FactKind: "affiliation", DisplayText: affiliation.EntityName, Value: affiliation.EntityName, EditEndpoint: "/manax/api/people", MatchedBy: "node label equals affiliation entity"})
		}
	}
	for index, facet := range record.OntologyFacets {
		rendered := facet.Kind + ":" + facet.Value
		if normalizedCompareText(rendered) == label || normalizedCompareText(facet.Value) == label {
			*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("ontology_facets", index), FactKind: "ontology_facet", DisplayText: rendered, Value: facet.Value, EditEndpoint: "/manax/api/people", MatchedBy: "node label equals ontology facet"})
		}
	}
	for index, claim := range record.OntologyClaims {
		rendered := claim.Domain + ":" + claim.Field + ":" + claim.Value
		if normalizedCompareText(rendered) == label || normalizedCompareText(claim.Value) == label || nodeMatchesClaimAttributes(node, claim) {
			*facts = append(*facts, ontologyClaimFact(index, claim, "node label or attributes match ontology claim"))
		}
	}
}

func appendEdgeFactMatches(facts *[]EditableSourceFact, record people.PersonRecord, edge Edge, predicate string) {
	context := normalizedCompareText(edge.Context)
	switch predicate {
	case EdgeAffiliatedWith:
		if record.Organization != "" {
			*facts = append(*facts, recordFieldFact("organization", record.Organization, "edge predicate affiliated_with can be projected from organization"))
		}
		for index, affiliation := range record.Affiliations {
			if contextContains(context, affiliation.EntityName) || contextContains(context, affiliation.Relation) {
				*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("affiliations", index), FactKind: "affiliation", DisplayText: affiliation.EntityName + " / " + affiliation.Relation, Value: affiliation.EntityName, EditEndpoint: "/manax/api/people", MatchedBy: "edge context references affiliation"})
			}
		}
	case EdgeHasProfession:
		if record.Profession != "" {
			*facts = append(*facts, recordFieldFact("profession", record.Profession, "edge predicate has_profession is projected from profession"))
		}
	case EdgeRelatedAs:
		if record.RelationshipToUser != "" {
			*facts = append(*facts, recordFieldFact("relationship_to_user", record.RelationshipToUser, "edge predicate related_as is projected from relationship_to_user"))
		}
	case EdgeInJurisdiction:
		if record.LegalProfile.Jurisdiction != "" {
			*facts = append(*facts, recordFieldFact("legal_profile.jurisdiction", record.LegalProfile.Jurisdiction, "edge predicate in_jurisdiction is projected from jurisdiction"))
		}
	case EdgeServesMarket:
		for index, market := range record.LegalProfile.MarketOrientation {
			if contextContains(context, market) {
				*facts = append(*facts, recordFieldFact(indexedPath("legal_profile.market_orientation", index), market, "edge context references market-orientation value"))
			}
		}
	case EdgeHasContact:
		for index, contact := range record.Contacts {
			label := contact.Kind
			if contact.Label != "" {
				label += ":" + contact.Label
			}
			if contextContains(context, label) || contextContains(context, contact.Kind) {
				*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("contacts", index), FactKind: "contact", DisplayText: label, Value: contact.Value, EditEndpoint: "/manax/api/people", MatchedBy: "edge context references contact channel"})
			}
		}
	case EdgeHasImportantDate:
		for index, date := range record.ImportantDates {
			if contextContains(context, date.Kind) || contextContains(context, date.Date) {
				*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("important_dates", index), FactKind: "date", DisplayText: date.Kind + ":" + date.Date, Value: date.Date, EditEndpoint: "/manax/api/people", MatchedBy: "edge context references important date"})
			}
		}
	case EdgeHasPreference:
		for index, preference := range record.Preferences {
			if contextContains(context, preference.Topic) || contextContains(context, preference.Value) {
				*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("preferences", index), FactKind: "preference", DisplayText: preference.Topic + ":" + preference.Value, Value: preference.Value, EditEndpoint: "/manax/api/people", MatchedBy: "edge context references preference"})
			}
		}
	case EdgeHasFacet:
		for index, facet := range record.OntologyFacets {
			if contextContains(context, facet.Kind) || contextContains(context, facet.Value) {
				*facts = append(*facts, EditableSourceFact{FactPath: indexedPath("ontology_facets", index), FactKind: "ontology_facet", DisplayText: facet.Kind + ":" + facet.Value, Value: facet.Value, EditEndpoint: "/manax/api/people", MatchedBy: "edge context references ontology facet"})
			}
		}
	case EdgeHasClaim:
		for index, claim := range record.OntologyClaims {
			if contextContains(context, claim.Domain) || contextContains(context, claim.Field) || contextContains(context, claim.Value) {
				*facts = append(*facts, ontologyClaimFact(index, claim, "edge context references ontology claim"))
			}
		}
	}
}

func recordFieldFact(path string, value string, matchedBy string) EditableSourceFact {
	return EditableSourceFact{FactPath: path, FactKind: "record_field", DisplayText: path + ": " + value, Value: value, EditEndpoint: "/manax/api/people", MatchedBy: matchedBy}
}

func ontologyClaimFact(index int, claim people.OntologyClaim, matchedBy string) EditableSourceFact {
	return EditableSourceFact{FactPath: indexedPath("ontology_claims", index), FactKind: "ontology_claim", DisplayText: claim.Domain + "." + claim.Field + " = " + claim.Value, Value: claim.Value, ClaimKey: people.OntologyClaimKey(claim), ClaimIndex: index, EditEndpoint: "/manax/api/people/facts", DeleteEndpoint: "/manax/api/people/facts", ReviewEndpoint: "/manax/api/people/dossier/claim-review", MatchedBy: matchedBy}
}

func fallbackEditableSourceFact(record people.PersonRecord) EditableSourceFact {
	return EditableSourceFact{FactPath: "record", FactKind: "record", DisplayText: record.DisplayName, Value: record.DisplayName, EditEndpoint: "/manax/api/people", MatchedBy: "graph object source_id resolves to this record, but no narrower field match was deterministic"}
}

func nodeMatchesClaimAttributes(node Node, claim people.OntologyClaim) bool {
	if node.Attributes == nil {
		return false
	}
	return normalizedCompareText(node.Attributes["domain"]) == normalizedCompareText(claim.Domain) && normalizedCompareText(node.Attributes["field"]) == normalizedCompareText(claim.Field)
}

func dedupeEditableFacts(facts []EditableSourceFact) []EditableSourceFact {
	seen := map[string]struct{}{}
	result := make([]EditableSourceFact, 0, len(facts))
	for _, fact := range facts {
		key := fact.FactPath + "|" + fact.ClaimKey + "|" + fact.DisplayText
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, fact)
	}
	sort.SliceStable(result, func(left int, right int) bool { return result[left].FactPath < result[right].FactPath })
	return result
}

func indexedPath(base string, index int) string {
	return base + "[" + strconv.Itoa(index) + "]"
}

func normalizedCompareText(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(value))), " ")
}

func contextContains(context string, value string) bool {
	value = normalizedCompareText(value)
	return value != "" && strings.Contains(context, value)
}

func explainSourceFactBacklinkItem(item SourceFactBacklinkItem) string {
	if len(item.Records) > 0 {
		return "This effective graph object keeps source_id links to editable people-memory records. Review the listed facts before changing corrections or exports."
	}
	if len(item.CorrectionIDs) > 0 {
		return "This effective graph object is produced by graph correction overlay entries and does not currently resolve to a people-memory source fact."
	}
	if len(item.MissingSourceIDs) > 0 {
		return "This effective graph object references source records that are no longer present in people memory. Rebuild or repair provenance before using it downstream."
	}
	return "This effective graph object has no source identifiers; treat it as low-provenance until reviewed."
}

func appendSourceFactFindings(report *SourceFactBacklinkReport) {
	if report == nil {
		return
	}
	if report.ReturnedGraphObjects == 0 {
		report.Findings = append(report.Findings, "No effective graph objects matched the backlink query.")
		return
	}
	if report.MissingSourceRecords > 0 {
		report.Findings = append(report.Findings, "Some graph source identifiers do not resolve to current people-memory records; rebuild or inspect deleted records before trusting downstream graph exports.")
	}
	if report.ManualGraphObjects > 0 {
		report.Findings = append(report.Findings, "Some graph objects originate only from correction overlay entries; keep their correction reasons explicit because they cannot be edited as source people-memory facts.")
	}
	if len(report.Findings) == 0 {
		report.Findings = append(report.Findings, "All returned graph objects resolve to source people-memory records or explicit correction provenance.")
	}
}
