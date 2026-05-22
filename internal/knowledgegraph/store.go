package knowledgegraph

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"manax/agent-stack/internal/fileops"
	"manax/agent-stack/internal/people"
)

const (
	// NodePerson identifies a natural-person node derived from the people-memory workspace.
	NodePerson = "person"
	// NodeCompany identifies a company, legal entity, or commercial business group.
	NodeCompany = "company"
	// NodeOrganization identifies a non-person organization that does not fit a narrower node kind.
	NodeOrganization = "organization"
	// NodeInstitution identifies an educational, cultural, public, or formal institution.
	NodeInstitution = "institution"
	// NodeCommunity identifies a club, association, community, or informal business group.
	NodeCommunity = "community"
	// NodeGovernment identifies a state, municipal, regulatory, or public-administration body.
	NodeGovernment = "government"
	// NodeProfession identifies a profession or skill-like occupational category.
	NodeProfession = "profession"
	// NodeRelationship identifies a relationship category between the current user and a known entity.
	NodeRelationship = "relationship"
	// NodePreference identifies a preference topic or value associated with a person or organization.
	NodePreference = "preference"
	// NodeContactChannel identifies a contact channel without exposing the raw contact value in graph labels.
	NodeContactChannel = "contact_channel"
	// NodeImportantDate identifies a birthday, anniversary, deadline, or other important date bucket.
	NodeImportantDate = "important_date"
	// NodeOntologyFacet identifies a category, jurisdiction, market, capability, risk, or other ontology facet.
	NodeOntologyFacet = "ontology_facet"
	// NodeOntologyClaim identifies one generic typed entity property claim in the private ontology.
	NodeOntologyClaim = "ontology_claim"
	// NodeJurisdiction identifies a legal, fiscal, or operating jurisdiction.
	NodeJurisdiction = "jurisdiction"
	// NodeMarket identifies a market, industry, customer segment, or geographic market orientation.
	NodeMarket = "market"

	// EdgeHasContact links an entity to a contact-point category without exposing the contact value in graph labels.
	EdgeHasContact = "has_contact"
	// EdgeHasImportantDate links an entity to a birthday or other important date category.
	EdgeHasImportantDate = "has_important_date"
	// EdgeHasProfession links a person to an explicit profession node.
	EdgeHasProfession = "has_profession"
	// EdgeAffiliatedWith links a person or organization to another explicit entity.
	EdgeAffiliatedWith = "affiliated_with"
	// EdgeRelatedAs links an entity to the current user through an explicit relationship category.
	EdgeRelatedAs = "related_as"
	// EdgeHasPreference links an entity to an explicit preference node.
	EdgeHasPreference = "has_preference"
	// EdgeHasFacet links an entity to a typed ontology facet.
	EdgeHasFacet = "has_facet"
	// EdgeHasClaim links an entity to a generic typed ontology property claim.
	EdgeHasClaim = "has_claim"
	// EdgeInJurisdiction links a non-person entity to a jurisdiction node.
	EdgeInJurisdiction = "in_jurisdiction"
	// EdgeServesMarket links a non-person entity to a market-orientation node.
	EdgeServesMarket = "serves_market"
)

const (
	// SnapshotFormatJSON exports or imports the complete graph workspace as one JSON document.
	SnapshotFormatJSON = "json"
	// SnapshotFormatJSONL exports or imports graph nodes and edges as newline-delimited JSON records.
	SnapshotFormatJSONL = "jsonl"
	// SnapshotFormatGraphML exports graph snapshots for external graph visualization tools.
	SnapshotFormatGraphML = "graphml"
	// SnapshotFormatCypher exports idempotent Neo4j-compatible MERGE statements for inspection or migration.
	SnapshotFormatCypher = "cypher"
)

// ExportResult carries one encoded graph snapshot and response metadata for HTTP handlers.
type ExportResult struct {
	// Format is the normalized snapshot format that was used.
	Format string `json:"format"`
	// MIMEType is the HTTP content type suitable for the encoded snapshot.
	MIMEType string `json:"mime_type"`
	// FileExtension is the preferred file extension without a leading dot.
	FileExtension string `json:"file_extension"`
	// Data contains the encoded graph snapshot bytes.
	Data []byte `json:"-"`
}

// Node stores one canonical graph vertex.
type Node struct {
	// ID is a stable local identifier derived from kind and normalized label.
	ID string `json:"id"`
	// Kind is a coarse type such as person, company, organization, institution, community, jurisdiction, or preference.
	Kind string `json:"kind"`
	// Label is the human-readable display label shown in the Knowledge Graph UI.
	Label string `json:"label"`
	// SourceIDs contains IDs of workspace records that contributed this node.
	SourceIDs []string `json:"source_ids,omitempty"`
	// Attributes contains bounded non-secret metadata useful for filtering, search, and inspection.
	Attributes map[string]string `json:"attributes,omitempty"`
	// CreatedAt is the UTC time when the node was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the node was last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// Edge stores one directed relationship between two graph nodes.
type Edge struct {
	// ID is a stable local identifier derived from source, predicate, target, context, and source record.
	ID string `json:"id"`
	// From is the source node ID.
	From string `json:"from"`
	// To is the target node ID.
	To string `json:"to"`
	// Predicate describes the relationship, for example affiliated_with or has_preference.
	Predicate string `json:"predicate"`
	// Context distinguishes parallel edges between the same endpoints and predicate in the local multigraph.
	Context string `json:"context,omitempty"`
	// Confidence is a bounded score inherited from the strongest source evidence.
	Confidence float64 `json:"confidence"`
	// Weight is a bounded graph-ranking weight derived from confidence, verification status, importance, and evidence count.
	Weight float64 `json:"weight"`
	// WeightComponents explains the non-secret inputs used to compute Weight.
	WeightComponents map[string]float64 `json:"weight_components,omitempty"`
	// EvidenceCount is the number of evidence or review records attached to the source memory item.
	EvidenceCount int `json:"evidence_count,omitempty"`
	// SourceIDs contains IDs of workspace records that contributed this edge.
	SourceIDs []string `json:"source_ids,omitempty"`
	// CreatedAt is the UTC time when the edge was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the edge was last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// Workspace is the durable private graph document managed by Store.
type Workspace struct {
	// Version identifies the graph schema for future migrations.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the graph workspace was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when any graph node or edge was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Nodes contains graph vertices sorted by kind and label.
	Nodes []Node `json:"nodes"`
	// Edges contains directed weighted multigraph edges sorted by weight, predicate, and endpoint.
	Edges []Edge `json:"edges"`
	// BuildInfo contains metadata about the last automatic rebuild.
	BuildInfo BuildInfo `json:"build_info"`
	// SavedViews stores operator-owned graph canvas/search presets.
	SavedViews []SavedView `json:"saved_views,omitempty"`
	// Corrections stores rebuild-safe operator node and edge edits layered over automatic projections.
	Corrections []GraphCorrection `json:"corrections,omitempty"`
	// SourceFactEditImpactTasks stores reviewable source-fact edits and their before/after graph impact.
	SourceFactEditImpactTasks []SourceFactEditImpactTask `json:"source_fact_edit_impact_tasks,omitempty"`
	// SourceFactReviewReplayBaselines stores named replay baselines for long-running KG regression control.
	SourceFactReviewReplayBaselines []SourceFactReviewReplayBaseline `json:"source_fact_review_replay_baselines,omitempty"`
}

// BuildInfo records deterministic graph-build provenance.
type BuildInfo struct {
	// BuiltAt is the UTC time when the graph was last rebuilt from source workspaces.
	BuiltAt time.Time `json:"built_at,omitempty"`
	// Source is the graph builder source, for example people_workspace.
	Source string `json:"source,omitempty"`
	// SourceRecordCount is the number of source records considered by the builder.
	SourceRecordCount int `json:"source_record_count,omitempty"`
	// NodeCount is the number of nodes written by the builder.
	NodeCount int `json:"node_count,omitempty"`
	// EdgeCount is the number of edges written by the builder.
	EdgeCount int `json:"edge_count,omitempty"`
	// Caveat states the interpretation boundary of the graph.
	Caveat string `json:"caveat,omitempty"`
}

// SearchQuery contains no-code graph and text search parameters accepted by the Web UI.
type SearchQuery struct {
	// Text is a full-text or natural-language query matched against labels, attributes, predicates, and common helper phrases.
	Text string `json:"text"`
	// Kind optionally restricts returned nodes to one normalized node kind.
	Kind string `json:"kind,omitempty"`
	// Predicate optionally restricts returned edges to one normalized relationship predicate.
	Predicate string `json:"predicate,omitempty"`
	// NodeID optionally asks for the neighborhood around one known node.
	NodeID string `json:"node_id,omitempty"`
	// Limit bounds returned nodes and edges for low-latency Web UI rendering.
	Limit int `json:"limit,omitempty"`
}

// SearchResult stores ranked graph-search output and beginner-friendly suggestions.
type SearchResult struct {
	// Query is the normalized query that was executed.
	Query SearchQuery `json:"query"`
	// Nodes contains matching or neighboring nodes ordered by score and label.
	Nodes []Node `json:"nodes"`
	// Edges contains matching or incident edges ordered by score and weight.
	Edges []Edge `json:"edges"`
	// Suggestions contains clickable query examples for graph beginners.
	Suggestions []string `json:"suggestions"`
	// Explanation describes how the query was interpreted.
	Explanation string `json:"explanation"`
}

// SavedView stores one operator-owned graph canvas/search preset.
type SavedView struct {
	// ID is a stable local identifier generated from name and creation time when absent.
	ID string `json:"id"`
	// Name is the operator-visible label for the saved graph view.
	Name string `json:"name"`
	// CreatedAt is the UTC time when this saved view was first persisted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when the saved view was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Query stores the beginner-friendly graph search parameters that produced the view.
	Query SearchQuery `json:"query"`
	// HideWeakEdges records whether low-weight edges should be hidden by default.
	HideWeakEdges bool `json:"hide_weak_edges"`
	// ClusterByKind records whether the canvas should group nodes by ontology kind.
	ClusterByKind bool `json:"cluster_by_kind"`
	// CollapsedKinds lists node kinds hidden behind cluster summaries in the UI.
	CollapsedKinds []string `json:"collapsed_kinds,omitempty"`
	// MinWeight stores the minimum edge weight applied when the view is restored.
	MinWeight float64 `json:"min_weight"`
	// NodePositions stores optional saved canvas coordinates keyed by node ID.
	NodePositions map[string]CanvasPoint `json:"node_positions,omitempty"`
	// EdgeVisibility stores predicate-level visibility flags; false hides a relationship type in the restored view.
	EdgeVisibility map[string]bool `json:"edge_visibility,omitempty"`
	// LockedNodeIDs lists node IDs whose saved coordinates should not be moved by generated layouts.
	LockedNodeIDs []string `json:"locked_node_ids,omitempty"`
	// ClusterAssignments stores optional operator-visible node-to-cluster labels for saved canvas organization.
	ClusterAssignments map[string]string `json:"cluster_assignments,omitempty"`
}

// Summary returns compact counters for the Knowledge Graph UI and status endpoint.
func (w Workspace) Summary() map[string]any {
	byKind := map[string]int{}
	byPredicate := map[string]int{}
	weighted := 0
	for _, node := range w.Nodes {
		byKind[node.Kind]++
	}
	for _, edge := range w.Edges {
		byPredicate[edge.Predicate]++
		if edge.Weight > 0 {
			weighted++
		}
	}
	return map[string]any{"version": w.Version, "updated_at": w.UpdatedAt, "nodes": len(w.Nodes), "edges": len(w.Edges), "weighted_edges": weighted, "by_kind": byKind, "by_predicate": byPredicate, "build_info": w.BuildInfo, "saved_views": len(w.SavedViews), "corrections": len(w.Corrections), "correction_report": BuildGraphCorrectionReport(w), "source_fact_edit_impact_tasks": len(w.SourceFactEditImpactTasks), "source_fact_edit_impact_queue": BuildSourceFactEditImpactQueueReport(w, 20), "source_fact_review_replay_baselines": len(w.SourceFactReviewReplayBaselines), "source_fact_review_replay_baseline_registry": BuildSourceFactReviewReplayBaselineRegistryReport(w), "source_fact_review_replay_baseline_retention": func() SourceFactReviewReplayBaselineRetentionReport {
		report, _ := BuildSourceFactReviewReplayBaselineRetentionReport(w, SourceFactReviewReplayBaselineRetentionRequest{DryRun: true})
		return report
	}()}
}

// Store serializes access to the private graph workspace.
type Store struct {
	// path is the private JSON file containing graph nodes and edges.
	path string
	// maxNodes bounds graph growth from automated workspace rebuilds.
	maxNodes int
	// maxEdges bounds graph edge growth from automated workspace rebuilds.
	maxEdges int
	// mu serializes read-modify-write operations and atomic file replacement.
	mu sync.Mutex
}

// NewStore creates a private graph store without overwriting an existing file.
func NewStore(path string, maxNodes int, maxEdges int) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("knowledge graph path is empty")
	}
	if maxNodes <= 0 {
		maxNodes = 20000
	}
	if maxEdges <= 0 {
		maxEdges = 100000
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create knowledge graph directory: %w", err)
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
		return nil, fmt.Errorf("failed to inspect knowledge graph: %w", err)
	}
	return &Store{path: path, maxNodes: maxNodes, maxEdges: maxEdges}, nil
}

// Snapshot returns a normalized copy of the graph workspace.
func (s *Store) Snapshot() (Workspace, error) {
	if s == nil {
		return newWorkspace(), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// RebuildFromPeople replaces the graph with a deterministic weighted multigraph projection of the people workspace.
func (s *Store) RebuildFromPeople(source people.Workspace) (Workspace, error) {
	if s == nil {
		return Workspace{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	existing, _ := s.loadLocked()
	workspace := BuildFromPeople(source, s.maxNodes, s.maxEdges)
	workspace.SavedViews = append([]SavedView(nil), existing.SavedViews...)
	workspace.Corrections = normalizeGraphCorrections(existing.Corrections)
	workspace.SourceFactEditImpactTasks = normalizeSourceFactEditImpactTasks(existing.SourceFactEditImpactTasks)
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(existing.SourceFactReviewReplayBaselines)
	applyGraphCorrections(&workspace)
	if err := s.saveLocked(workspace); err != nil {
		return Workspace{}, err
	}
	return workspace, nil
}

// Search returns a bounded ranked node and edge subset from the current graph workspace.
func (s *Store) Search(query SearchQuery) (SearchResult, error) {
	if s == nil {
		return SearchResult{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return SearchResult{}, err
	}
	return SearchWorkspace(workspace, query), nil
}

// Export encodes the current graph workspace in a migration-friendly snapshot format.
func (s *Store) Export(format string) (ExportResult, error) {
	if s == nil {
		return ExportResult{}, errors.New("knowledge graph store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return ExportResult{}, err
	}
	return ExportWorkspace(workspace, format)
}

// ImportSnapshot replaces the current graph workspace from a trusted operator-supplied JSON or JSONL snapshot.
func (s *Store) ImportSnapshot(data []byte, format string) (Workspace, error) {
	if s == nil {
		return Workspace{}, errors.New("knowledge graph store is disabled")
	}
	workspace, err := DecodeWorkspaceSnapshot(data, format)
	if err != nil {
		return Workspace{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace.Corrections = normalizeGraphCorrections(workspace.Corrections)
	workspace.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(workspace.SourceFactReviewReplayBaselines)
	applyGraphCorrections(&workspace)
	if err := s.saveLocked(workspace); err != nil {
		return Workspace{}, err
	}
	return workspace, nil
}

// ExportWorkspace encodes one graph workspace as JSON, JSONL, GraphML, or Cypher without mutating it.
func ExportWorkspace(workspace Workspace, format string) (ExportResult, error) {
	workspace.ensure()
	format = normalizeSnapshotFormat(format)
	switch format {
	case SnapshotFormatJSON:
		data, err := json.MarshalIndent(workspace, "", "  ")
		if err != nil {
			return ExportResult{}, err
		}
		return ExportResult{Format: format, MIMEType: "application/json; charset=utf-8", FileExtension: "json", Data: append(data, '\n')}, nil
	case SnapshotFormatJSONL:
		data, err := encodeWorkspaceJSONL(workspace)
		if err != nil {
			return ExportResult{}, err
		}
		return ExportResult{Format: format, MIMEType: "application/x-ndjson; charset=utf-8", FileExtension: "jsonl", Data: data}, nil
	case SnapshotFormatGraphML:
		return ExportResult{Format: format, MIMEType: "application/graphml+xml; charset=utf-8", FileExtension: "graphml", Data: []byte(encodeWorkspaceGraphML(workspace))}, nil
	case SnapshotFormatCypher:
		return ExportResult{Format: format, MIMEType: "text/plain; charset=utf-8", FileExtension: "cypher", Data: []byte(encodeWorkspaceCypher(workspace))}, nil
	default:
		return ExportResult{}, fmt.Errorf("unsupported graph export format: %s", format)
	}
}

// DecodeWorkspaceSnapshot decodes a complete graph workspace from JSON or JSONL snapshot bytes.
func DecodeWorkspaceSnapshot(data []byte, format string) (Workspace, error) {
	format = normalizeSnapshotFormat(format)
	switch format {
	case SnapshotFormatJSON:
		workspace := newWorkspace()
		if err := json.Unmarshal(data, &workspace); err != nil {
			return Workspace{}, fmt.Errorf("failed to parse graph JSON snapshot: %w", err)
		}
		workspace.ensure()
		return workspace, nil
	case SnapshotFormatJSONL:
		return decodeWorkspaceJSONL(data)
	default:
		return Workspace{}, fmt.Errorf("graph import supports json and jsonl only, not %s", format)
	}
}

// BuildFromPeople creates a graph projection from review-pending and verified people-memory records.
func BuildFromPeople(source people.Workspace, maxNodes int, maxEdges int) Workspace {
	if maxNodes <= 0 {
		maxNodes = 20000
	}
	if maxEdges <= 0 {
		maxEdges = 100000
	}
	now := time.Now().UTC()
	builder := graphBuilder{nodes: map[string]Node{}, edges: map[string]Edge{}, now: now, maxNodes: maxNodes, maxEdges: maxEdges}
	for _, record := range source.Records {
		record = people.NormalizeRecord(record)
		if record.VerificationStatus == people.RejectedStatus {
			continue
		}
		kind := nodeKindFromEntity(record.EntityKind)
		attributes := recordAttributes(record)
		entityNode := builder.node(kind, record.DisplayName, record.ID, attributes)
		edgeContext := record.ID
		baseWeight := recordWeight(record)
		if record.Organization != "" {
			orgNode := builder.node(NodeOrganization, record.Organization, record.ID, map[string]string{"source_field": "organization"})
			builder.edge(entityNode.ID, orgNode.ID, EdgeAffiliatedWith, record.Confidence, baseWeight, len(record.Evidence), edgeContext, record.ID, map[string]float64{"record": baseWeight})
		}
		if record.Profession != "" && kind == NodePerson {
			professionNode := builder.node(NodeProfession, record.Profession, record.ID, nil)
			builder.edge(entityNode.ID, professionNode.ID, EdgeHasProfession, record.Confidence, baseWeight, len(record.Evidence), edgeContext, record.ID, map[string]float64{"record": baseWeight})
		}
		if record.RelationshipToUser != "" {
			relationshipNode := builder.node(NodeRelationship, record.RelationshipToUser, record.ID, nil)
			builder.edge(entityNode.ID, relationshipNode.ID, EdgeRelatedAs, record.Confidence, baseWeight, len(record.Evidence), edgeContext, record.ID, map[string]float64{"record": baseWeight})
		}
		if record.LegalProfile.Jurisdiction != "" {
			jurisdictionNode := builder.node(NodeJurisdiction, record.LegalProfile.Jurisdiction, record.ID, nil)
			builder.edge(entityNode.ID, jurisdictionNode.ID, EdgeInJurisdiction, record.Confidence, baseWeight, len(record.Evidence), edgeContext, record.ID, map[string]float64{"record": baseWeight})
		}
		for _, market := range record.LegalProfile.MarketOrientation {
			marketNode := builder.node(NodeMarket, market, record.ID, nil)
			builder.edge(entityNode.ID, marketNode.ID, EdgeServesMarket, record.Confidence, baseWeight, len(record.Evidence), edgeContext+"|market|"+market, record.ID, map[string]float64{"record": baseWeight})
		}
		for _, contact := range record.Contacts {
			label := contact.Kind
			if contact.Label != "" {
				label += ":" + contact.Label
			}
			contactNode := builder.node(NodeContactChannel, label, record.ID, map[string]string{"verified": fmt.Sprintf("%t", contact.Verified)})
			contactWeight := baseWeight
			if contact.Verified {
				contactWeight = clamp01(contactWeight + 0.10)
			}
			builder.edge(entityNode.ID, contactNode.ID, EdgeHasContact, record.Confidence, contactWeight, len(record.Evidence), edgeContext+"|contact|"+label, record.ID, map[string]float64{"record": baseWeight})
		}
		for _, date := range record.ImportantDates {
			dateNode := builder.node(NodeImportantDate, date.Kind+":"+date.Date, record.ID, map[string]string{"reminder_enabled": fmt.Sprintf("%t", date.ReminderEnabled)})
			builder.edge(entityNode.ID, dateNode.ID, EdgeHasImportantDate, record.Confidence, baseWeight, len(record.Evidence), edgeContext+"|date|"+date.Kind+"|"+date.Date, record.ID, map[string]float64{"record": baseWeight})
		}
		for _, preference := range record.Preferences {
			preferenceNode := builder.node(NodePreference, preference.Topic+":"+preference.Value, record.ID, map[string]string{"source": preference.Source})
			preferenceWeight := clamp01((baseWeight + preference.Confidence) / 2)
			builder.edge(entityNode.ID, preferenceNode.ID, EdgeHasPreference, preference.Confidence, preferenceWeight, len(record.Evidence), edgeContext+"|preference|"+preference.Topic+"|"+preference.Value, record.ID, map[string]float64{"record": baseWeight, "preference": preference.Confidence})
		}
		for _, affiliation := range record.Affiliations {
			linkedKind := nodeKindFromEntity(affiliation.EntityKind)
			linkedNode := builder.node(linkedKind, affiliation.EntityName, record.ID, map[string]string{"role": affiliation.Role})
			predicate := nonEmptyToken(affiliation.Relation, EdgeAffiliatedWith)
			affiliationWeight := clamp01((baseWeight + affiliation.Confidence) / 2)
			builder.edge(entityNode.ID, linkedNode.ID, predicate, affiliation.Confidence, affiliationWeight, len(record.Evidence), edgeContext+"|affiliation|"+affiliation.EntityName+"|"+predicate, record.ID, map[string]float64{"record": baseWeight, "affiliation": affiliation.Confidence})
		}
		for _, facet := range record.OntologyFacets {
			facetKind := NodeOntologyFacet
			if facet.Kind == "market" {
				facetKind = NodeMarket
			} else if facet.Kind == "jurisdiction" {
				facetKind = NodeJurisdiction
			}
			facetNode := builder.node(facetKind, facet.Kind+":"+facet.Value, record.ID, map[string]string{"facet_kind": facet.Kind, "source": facet.Source})
			facetWeight := clamp01((baseWeight + facet.Weight + facet.Confidence) / 3)
			builder.edge(entityNode.ID, facetNode.ID, EdgeHasFacet, facet.Confidence, facetWeight, len(record.Evidence), edgeContext+"|facet|"+facet.Kind+"|"+facet.Value, record.ID, map[string]float64{"record": baseWeight, "facet": facet.Weight, "confidence": facet.Confidence})
		}
		for _, claim := range record.OntologyClaims {
			claimNode := builder.node(NodeOntologyClaim, claim.Domain+":"+claim.Field+":"+claim.Value, record.ID, map[string]string{"domain": claim.Domain, "field": claim.Field, "source": claim.Source, "verification_status": claim.VerificationStatus, "sensitivity": claim.Sensitivity})
			claimWeight := clamp01((baseWeight + claim.Weight + claim.Confidence) / 3)
			builder.edge(entityNode.ID, claimNode.ID, EdgeHasClaim, claim.Confidence, claimWeight, len(record.Evidence)+claim.EvidenceCount, edgeContext+"|claim|"+claim.Domain+"|"+claim.Field+"|"+claim.Value, record.ID, map[string]float64{"record": baseWeight, "claim": claim.Weight, "confidence": claim.Confidence})
		}
	}
	workspace := Workspace{Version: 2, CreatedAt: now, UpdatedAt: now, Nodes: builder.nodeSlice(), Edges: builder.edgeSlice()}
	workspace.BuildInfo = BuildInfo{BuiltAt: now, Source: "people_workspace", SourceRecordCount: len(source.Records), NodeCount: len(workspace.Nodes), EdgeCount: len(workspace.Edges), Caveat: "Local weighted multigraph projection from explicit or review-pending records; edges are not hidden psychological or social-strength inferences."}
	return workspace
}

// SearchWorkspace ranks nodes and edges by textual, typed, predicate, and neighborhood criteria.
func SearchWorkspace(workspace Workspace, query SearchQuery) SearchResult {
	workspace.ensure()
	query = normalizeSearchQuery(query)
	terms := searchTerms(query.Text)
	if query.NodeID == "" {
		query.NodeID = nodeIDFromNeighborQuery(workspace, query.Text)
	}
	kindHint, predicateHint := inferQueryHints(query.Text)
	if query.Kind == "" {
		query.Kind = kindHint
	}
	if query.Predicate == "" {
		query.Predicate = predicateHint
	}
	nodeScores := map[string]float64{}
	edgeScores := map[string]float64{}
	if query.NodeID != "" {
		for _, edge := range workspace.Edges {
			if edge.From == query.NodeID || edge.To == query.NodeID {
				edgeScores[edge.ID] = 1 + edge.Weight
				nodeScores[edge.From] = 0.8
				nodeScores[edge.To] = 0.8
			}
		}
		nodeScores[query.NodeID] = 2
	}
	for _, node := range workspace.Nodes {
		if query.Kind != "" && node.Kind != query.Kind {
			continue
		}
		score := scoreNode(node, terms)
		if score > 0 || len(terms) == 0 && query.NodeID == "" {
			nodeScores[node.ID] = maxFloat(nodeScores[node.ID], score+kindDefaultScore(query.Kind))
		}
	}
	for _, edge := range workspace.Edges {
		if query.Predicate != "" && edge.Predicate != query.Predicate {
			continue
		}
		score := scoreEdge(edge, terms)
		if score > 0 || len(terms) == 0 && query.NodeID == "" {
			edgeScores[edge.ID] = maxFloat(edgeScores[edge.ID], score+edge.Weight)
			nodeScores[edge.From] = maxFloat(nodeScores[edge.From], 0.25)
			nodeScores[edge.To] = maxFloat(nodeScores[edge.To], 0.25)
		}
	}
	if len(nodeScores) == 0 && len(edgeScores) == 0 && query.NodeID == "" && (query.Kind != "" || query.Predicate != "") {
		applyTypedSearchFallback(workspace, query, nodeScores, edgeScores)
	}
	nodes := rankedNodes(workspace.Nodes, nodeScores, query.Limit)
	edges := rankedEdges(workspace.Edges, edgeScores, query.Limit)
	return SearchResult{Query: query, Nodes: nodes, Edges: edges, Suggestions: graphSearchSuggestions(workspace), Explanation: searchExplanation(query, len(nodes), len(edges))}
}

// applyTypedSearchFallback turns beginner phrases such as "find skills" into typed browsing when full-text terms do not match labels.
func applyTypedSearchFallback(workspace Workspace, query SearchQuery, nodeScores map[string]float64, edgeScores map[string]float64) {
	for _, node := range workspace.Nodes {
		if query.Kind == "" || node.Kind == query.Kind {
			nodeScores[node.ID] = maxFloat(nodeScores[node.ID], kindDefaultScore(query.Kind)+0.1)
		}
	}
	for _, edge := range workspace.Edges {
		if query.Predicate != "" && edge.Predicate != query.Predicate {
			continue
		}
		edgeScores[edge.ID] = maxFloat(edgeScores[edge.ID], edge.Weight+0.05)
		nodeScores[edge.From] = maxFloat(nodeScores[edge.From], 0.2)
		nodeScores[edge.To] = maxFloat(nodeScores[edge.To], 0.2)
	}
}

// loadLocked reads the graph workspace file. The caller must hold s.mu.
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
		return Workspace{}, fmt.Errorf("failed to parse knowledge graph: %w", err)
	}
	workspace.ensure()
	return workspace, nil
}

// saveLocked atomically persists the graph workspace. The caller must hold s.mu.
func (s *Store) saveLocked(workspace Workspace) error {
	workspace.ensure()
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(s.path, append(data, '\n'), 0o600)
}

// newWorkspace returns an initialized empty graph workspace document.
func newWorkspace() Workspace {
	now := time.Now().UTC()
	return Workspace{Version: 6, CreatedAt: now, UpdatedAt: now, Nodes: []Node{}, Edges: []Edge{}, SavedViews: []SavedView{}, Corrections: []GraphCorrection{}, SourceFactEditImpactTasks: []SourceFactEditImpactTask{}, SourceFactReviewReplayBaselines: []SourceFactReviewReplayBaseline{}, BuildInfo: BuildInfo{Caveat: "Graph is empty until a people-memory rebuild is run."}}
}

// ensure initializes missing fields after JSON loading.
func (w *Workspace) ensure() {
	if w.SavedViews == nil {
		w.SavedViews = []SavedView{}
	}
	if w.Corrections == nil {
		w.Corrections = []GraphCorrection{}
	}
	if w.SourceFactEditImpactTasks == nil {
		w.SourceFactEditImpactTasks = []SourceFactEditImpactTask{}
	}
	if w.SourceFactReviewReplayBaselines == nil {
		w.SourceFactReviewReplayBaselines = []SourceFactReviewReplayBaseline{}
	}
	if w.Version == 0 {
		w.Version = 1
	}
	if w.Version < 3 && len(w.Corrections) > 0 {
		w.Version = 3
	}
	if w.Version < 4 && len(w.SourceFactEditImpactTasks) > 0 {
		w.Version = 4
	}
	if w.Version < 5 && len(w.SourceFactReviewReplayBaselines) > 0 {
		w.Version = 5
	}
	if w.Version < 6 && len(w.SourceFactReviewReplayBaselines) > 0 {
		w.Version = 6
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now().UTC()
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = w.CreatedAt
	}
	if w.Nodes == nil {
		w.Nodes = []Node{}
	}
	if w.Edges == nil {
		w.Edges = []Edge{}
	}
	for index := range w.Edges {
		if w.Edges[index].Weight == 0 && w.Edges[index].Confidence > 0 {
			w.Edges[index].Weight = w.Edges[index].Confidence
		}
	}
	w.SourceFactEditImpactTasks = normalizeSourceFactEditImpactTasks(w.SourceFactEditImpactTasks)
	w.SourceFactReviewReplayBaselines = normalizeSourceFactReviewReplayBaselines(w.SourceFactReviewReplayBaselines)
	sortNodes(w.Nodes)
	sortEdges(w.Edges)
}

// graphBuilder accumulates deduplicated nodes and weighted multigraph edges during one deterministic rebuild.
type graphBuilder struct {
	// nodes stores graph nodes by stable ID.
	nodes map[string]Node
	// edges stores graph edges by stable ID.
	edges map[string]Edge
	// now is the single timestamp assigned during this rebuild.
	now time.Time
	// maxNodes bounds graph growth.
	maxNodes int
	// maxEdges bounds graph growth.
	maxEdges int
}

// node returns a deduplicated graph node and merges source identifiers.
func (b *graphBuilder) node(kind string, label string, sourceID string, attributes map[string]string) Node {
	kind = normalizeToken(kind)
	label = boundedLabel(label)
	if kind == "" {
		kind = "unknown"
	}
	if label == "" {
		label = "unknown"
	}
	id := stableID("node", kind, label)
	existing, ok := b.nodes[id]
	if !ok {
		if len(b.nodes) >= b.maxNodes {
			return Node{ID: id, Kind: kind, Label: label}
		}
		existing = Node{ID: id, Kind: kind, Label: label, CreatedAt: b.now, UpdatedAt: b.now, Attributes: map[string]string{}}
	}
	existing.UpdatedAt = b.now
	existing.SourceIDs = appendUnique(existing.SourceIDs, sourceID)
	if len(attributes) > 0 {
		if existing.Attributes == nil {
			existing.Attributes = map[string]string{}
		}
		for key, value := range attributes {
			key = normalizeToken(key)
			value = boundedLabel(value)
			if key != "" && value != "" {
				existing.Attributes[key] = value
			}
		}
	}
	b.nodes[id] = existing
	return existing
}

// edge returns a weighted multigraph edge and merges duplicate source identifiers.
func (b *graphBuilder) edge(from string, to string, predicate string, confidence float64, weight float64, evidenceCount int, context string, sourceID string, components map[string]float64) Edge {
	predicate = normalizeToken(predicate)
	context = boundedLabel(context)
	if from == "" || to == "" || predicate == "" {
		return Edge{}
	}
	id := stableID("edge", from, predicate, to, context)
	existing, ok := b.edges[id]
	if !ok {
		if len(b.edges) >= b.maxEdges {
			return Edge{ID: id, From: from, To: to, Predicate: predicate, Context: context}
		}
		existing = Edge{ID: id, From: from, To: to, Predicate: predicate, Context: context, CreatedAt: b.now, UpdatedAt: b.now, WeightComponents: map[string]float64{}}
	}
	existing.UpdatedAt = b.now
	confidence = clamp01(confidence)
	weight = clamp01(weight)
	if confidence > existing.Confidence {
		existing.Confidence = confidence
	}
	if weight > existing.Weight {
		existing.Weight = weight
	}
	if evidenceCount > existing.EvidenceCount {
		existing.EvidenceCount = evidenceCount
	}
	existing.SourceIDs = appendUnique(existing.SourceIDs, sourceID)
	if len(components) > 0 {
		if existing.WeightComponents == nil {
			existing.WeightComponents = map[string]float64{}
		}
		for key, value := range components {
			key = normalizeToken(key)
			if key != "" {
				existing.WeightComponents[key] = clamp01(value)
			}
		}
	}
	b.edges[id] = existing
	return existing
}

// nodeSlice returns sorted nodes for durable output.
func (b *graphBuilder) nodeSlice() []Node {
	items := make([]Node, 0, len(b.nodes))
	for _, item := range b.nodes {
		items = append(items, item)
	}
	sortNodes(items)
	return items
}

// edgeSlice returns sorted edges for durable output.
func (b *graphBuilder) edgeSlice() []Edge {
	items := make([]Edge, 0, len(b.edges))
	for _, item := range b.edges {
		items = append(items, item)
	}
	sortEdges(items)
	return items
}

// recordAttributes returns non-secret graph node attributes derived from one normalized people-memory record.
func recordAttributes(record people.PersonRecord) map[string]string {
	attributes := map[string]string{
		"verification_status": record.VerificationStatus,
		"source":              record.Source,
		"entity_kind":         record.EntityKind,
	}
	optionalAttributes(attributes, "importance", record.ImportanceToUser)
	optionalAttributes(attributes, "current_state", record.CurrentState)
	optionalAttributes(attributes, "relationship", record.RelationshipToUser)
	optionalAttributes(attributes, "position", record.Position)
	optionalAttributes(attributes, "organization", record.Organization)
	optionalAttributes(attributes, "profession", record.Profession)
	optionalAttributes(attributes, "jurisdiction", record.LegalProfile.Jurisdiction)
	optionalAttributes(attributes, "entity_type", record.LegalProfile.EntityType)
	optionalAttributes(attributes, "sensitivity", record.PrivacyPolicy.Sensitivity)
	optionalAttributes(attributes, "retention", record.PrivacyPolicy.Retention)
	return attributes
}

// optionalAttributes adds one bounded attribute when value is not empty.
func optionalAttributes(attributes map[string]string, key string, value string) {
	value = boundedLabel(value)
	if value != "" {
		attributes[key] = value
	}
}

// nodeKindFromEntity maps people-memory entity kinds to graph node kinds.
func nodeKindFromEntity(kind string) string {
	switch peopleKind := normalizeToken(kind); peopleKind {
	case people.EntityKindCompany:
		return NodeCompany
	case people.EntityKindInstitution:
		return NodeInstitution
	case people.EntityKindCommunity:
		return NodeCommunity
	case people.EntityKindGovernment:
		return NodeGovernment
	case people.EntityKindOrganization:
		return NodeOrganization
	case people.EntityKindPerson, "":
		return NodePerson
	default:
		return peopleKind
	}
}

// recordWeight computes a ranking weight from explicit confidence, review status, importance, and provenance density.
func recordWeight(record people.PersonRecord) float64 {
	confidence := clamp01(record.Confidence)
	statusBoost := 0.0
	switch record.VerificationStatus {
	case people.VerifiedStatus:
		statusBoost = 0.20
	case people.DefaultVerificationStatus:
		statusBoost = 0.05
	}
	importanceBoost := 0.0
	switch record.ImportanceToUser {
	case "critical":
		importanceBoost = 0.20
	case "high", "important", "watch":
		importanceBoost = 0.12
	case "low":
		importanceBoost = -0.05
	}
	evidenceBoost := 0.0
	if len(record.Evidence) > 0 {
		evidenceBoost = 0.03
	}
	if len(record.VerificationHistory) > 0 {
		evidenceBoost += 0.03
	}
	return clamp01(confidence + statusBoost + importanceBoost + evidenceBoost)
}

// Search scoring helpers and utility functions are intentionally deterministic for stable UI results.
func normalizeSearchQuery(query SearchQuery) SearchQuery {
	query.Text = boundedLabel(query.Text)
	query.Kind = normalizeToken(query.Kind)
	query.Predicate = normalizeToken(query.Predicate)
	query.NodeID = boundedLabel(query.NodeID)
	if query.Limit <= 0 || query.Limit > 500 {
		query.Limit = 80
	}
	return query
}

// nodeIDFromNeighborQuery resolves beginner phrases such as "neighbors of Alice" to the best matching node ID.
func nodeIDFromNeighborQuery(workspace Workspace, text string) string {
	lower := strings.ToLower(strings.TrimSpace(text))
	prefixes := []string{"neighbors of ", "neighbours of ", "links of ", "связи ", "соседи "}
	label := ""
	for _, prefix := range prefixes {
		if strings.HasPrefix(lower, prefix) {
			label = strings.TrimSpace(text[len(prefix):])
			break
		}
	}
	if label == "" {
		return ""
	}
	needle := strings.ToLower(label)
	bestID := ""
	bestScore := 0
	for _, node := range workspace.Nodes {
		candidate := strings.ToLower(node.Label)
		score := 0
		if candidate == needle {
			score = 3
		} else if strings.Contains(candidate, needle) || strings.Contains(needle, candidate) {
			score = 2
		}
		if score > bestScore {
			bestID = node.ID
			bestScore = score
		}
	}
	return bestID
}

// inferQueryHints maps beginner natural-language requests to graph types and predicates.
func inferQueryHints(text string) (string, string) {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "birthday") || strings.Contains(lower, "день рождения") || strings.Contains(lower, "birth"):
		return NodeImportantDate, EdgeHasImportantDate
	case strings.Contains(lower, "contact") || strings.Contains(lower, "email") || strings.Contains(lower, "telegram") || strings.Contains(lower, "контакт"):
		return NodeContactChannel, EdgeHasContact
	case strings.Contains(lower, "company") || strings.Contains(lower, "organization") || strings.Contains(lower, "компания") || strings.Contains(lower, "организация"):
		return NodeOrganization, EdgeAffiliatedWith
	case strings.Contains(lower, "market") || strings.Contains(lower, "рынок"):
		return NodeMarket, EdgeServesMarket
	case strings.Contains(lower, "jurisdiction") || strings.Contains(lower, "юрисдикция"):
		return NodeJurisdiction, EdgeInJurisdiction
	case strings.Contains(lower, "skill") || strings.Contains(lower, "навык") || strings.Contains(lower, "competenc"):
		return NodeOntologyClaim, EdgeHasClaim
	case strings.Contains(lower, "risk") || strings.Contains(lower, "риск") || strings.Contains(lower, "success") || strings.Contains(lower, "успех"):
		return NodeOntologyClaim, EdgeHasClaim
	case strings.Contains(lower, "follow") || strings.Contains(lower, "plan") || strings.Contains(lower, "план") || strings.Contains(lower, "напом"):
		return NodeOntologyClaim, EdgeHasClaim
	case strings.Contains(lower, "preference") || strings.Contains(lower, "предпочт"):
		return NodePreference, EdgeHasPreference
	case strings.Contains(lower, "relationship") || strings.Contains(lower, "связ") || strings.Contains(lower, "родств"):
		return NodeRelationship, EdgeRelatedAs
	case strings.Contains(lower, "person") || strings.Contains(lower, "people") || strings.Contains(lower, "человек") || strings.Contains(lower, "люд"):
		return NodePerson, ""
	default:
		return "", ""
	}
}

// searchTerms returns normalized terms that must be explainable rather than opaque embedding matches.
func searchTerms(text string) []string {
	text = strings.ToLower(text)
	terms := strings.FieldsFunc(text, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r))
	})
	result := make([]string, 0, len(terms))
	seen := map[string]struct{}{}
	for _, term := range terms {
		term = strings.TrimSpace(term)
		if len([]rune(term)) < 2 {
			continue
		}
		if _, ok := seen[term]; ok {
			continue
		}
		seen[term] = struct{}{}
		result = append(result, term)
	}
	return result
}

// scoreNode returns a deterministic full-text score for one node.
func scoreNode(node Node, terms []string) float64 {
	if len(terms) == 0 {
		return 0.1
	}
	haystack := strings.ToLower(node.Kind + " " + node.Label + " " + attributesText(node.Attributes))
	score := 0.0
	for _, term := range terms {
		if strings.Contains(haystack, term) {
			score += 1
		}
	}
	return score
}

// scoreEdge returns a deterministic full-text score for one edge.
func scoreEdge(edge Edge, terms []string) float64 {
	if len(terms) == 0 {
		return edge.Weight
	}
	haystack := strings.ToLower(edge.Predicate + " " + edge.Context)
	score := 0.0
	for _, term := range terms {
		if strings.Contains(haystack, term) {
			score += 1
		}
	}
	return score
}

// attributesText concatenates sorted attributes for deterministic search scoring.
func attributesText(attributes map[string]string) string {
	keys := make([]string, 0, len(attributes))
	for key := range attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys)*2)
	for _, key := range keys {
		parts = append(parts, key, attributes[key])
	}
	return strings.Join(parts, " ")
}

// kindDefaultScore gives no-term typed browsing a small deterministic score.
func kindDefaultScore(kind string) float64 {
	if kind != "" {
		return 0.2
	}
	return 0
}

// rankedNodes returns the highest-scoring nodes with stable tie-breaking.
func rankedNodes(nodes []Node, scores map[string]float64, limit int) []Node {
	items := make([]Node, 0, len(scores))
	for _, node := range nodes {
		if scores[node.ID] > 0 {
			items = append(items, node)
		}
	}
	sort.SliceStable(items, func(i int, j int) bool {
		if scores[items[i].ID] != scores[items[j].ID] {
			return scores[items[i].ID] > scores[items[j].ID]
		}
		if items[i].Kind != items[j].Kind {
			return items[i].Kind < items[j].Kind
		}
		return items[i].Label < items[j].Label
	})
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

// rankedEdges returns the highest-scoring edges with stable tie-breaking.
func rankedEdges(edges []Edge, scores map[string]float64, limit int) []Edge {
	items := make([]Edge, 0, len(scores))
	for _, edge := range edges {
		if scores[edge.ID] > 0 {
			items = append(items, edge)
		}
	}
	sort.SliceStable(items, func(i int, j int) bool {
		if scores[items[i].ID] != scores[items[j].ID] {
			return scores[items[i].ID] > scores[items[j].ID]
		}
		if items[i].Weight != items[j].Weight {
			return items[i].Weight > items[j].Weight
		}
		if items[i].Predicate != items[j].Predicate {
			return items[i].Predicate < items[j].Predicate
		}
		if items[i].From != items[j].From {
			return items[i].From < items[j].From
		}
		return items[i].To < items[j].To
	})
	if len(items) > limit {
		return items[:limit]
	}
	return items
}

// graphSearchSuggestions builds noob-friendly examples from the currently populated graph.
func graphSearchSuggestions(workspace Workspace) []string {
	suggestions := []string{"show people", "show companies", "find birthdays", "find contacts", "find preferences", "find markets", "find jurisdictions", "find skills", "find risk signals", "find follow-ups"}
	if len(workspace.Nodes) > 0 {
		suggestions = append(suggestions, "neighbors of "+workspace.Nodes[0].Label)
	}
	return suggestions
}

// searchExplanation explains the normalized graph search without exposing internal scoring minutiae.
func searchExplanation(query SearchQuery, nodes int, edges int) string {
	parts := []string{fmt.Sprintf("returned %d nodes and %d edges", nodes, edges)}
	if query.Text != "" {
		parts = append(parts, "text="+query.Text)
	}
	if query.Kind != "" {
		parts = append(parts, "kind="+query.Kind)
	}
	if query.Predicate != "" {
		parts = append(parts, "predicate="+query.Predicate)
	}
	if query.NodeID != "" {
		parts = append(parts, "neighborhood="+query.NodeID)
	}
	return strings.Join(parts, "; ")
}

// normalizeSnapshotFormat maps operator-facing aliases to one supported graph snapshot format token.
func normalizeSnapshotFormat(format string) string {
	format = normalizeToken(format)
	switch format {
	case "", "workspace", "graph", "application_json":
		return SnapshotFormatJSON
	case "ndjson", "json_lines", "jsonlines":
		return SnapshotFormatJSONL
	case "xml":
		return SnapshotFormatGraphML
	case "neo4j", "cql":
		return SnapshotFormatCypher
	default:
		return format
	}
}

// jsonlRecord is the durable envelope used by the JSONL graph snapshot codec.
type jsonlRecord struct {
	// Type distinguishes metadata, node, and edge lines.
	Type string `json:"type"`
	// Version stores the workspace schema version on metadata lines.
	Version int `json:"version,omitempty"`
	// CreatedAt stores the workspace creation time on metadata lines.
	CreatedAt time.Time `json:"created_at,omitempty"`
	// UpdatedAt stores the workspace update time on metadata lines.
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// BuildInfo stores graph-build provenance on metadata lines.
	BuildInfo BuildInfo `json:"build_info,omitempty"`
	// Node stores one graph node on node lines.
	Node *Node `json:"node,omitempty"`
	// Edge stores one graph edge on edge lines.
	Edge *Edge `json:"edge,omitempty"`
}

// encodeWorkspaceJSONL writes graph metadata, nodes, and edges as stable newline-delimited JSON records.
func encodeWorkspaceJSONL(workspace Workspace) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	if err := encoder.Encode(jsonlRecord{Type: "workspace", Version: workspace.Version, CreatedAt: workspace.CreatedAt, UpdatedAt: workspace.UpdatedAt, BuildInfo: workspace.BuildInfo}); err != nil {
		return nil, err
	}
	for _, node := range workspace.Nodes {
		nodeCopy := node
		if err := encoder.Encode(jsonlRecord{Type: "node", Node: &nodeCopy}); err != nil {
			return nil, err
		}
	}
	for _, edge := range workspace.Edges {
		edgeCopy := edge
		if err := encoder.Encode(jsonlRecord{Type: "edge", Edge: &edgeCopy}); err != nil {
			return nil, err
		}
	}
	return buffer.Bytes(), nil
}

// decodeWorkspaceJSONL reads a graph JSONL snapshot created by encodeWorkspaceJSONL.
func decodeWorkspaceJSONL(data []byte) (Workspace, error) {
	workspace := newWorkspace()
	decoder := json.NewDecoder(bytes.NewReader(data))
	for {
		var line jsonlRecord
		if err := decoder.Decode(&line); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return Workspace{}, fmt.Errorf("failed to parse graph JSONL snapshot: %w", err)
		}
		switch line.Type {
		case "workspace":
			if line.Version > 0 {
				workspace.Version = line.Version
			}
			if !line.CreatedAt.IsZero() {
				workspace.CreatedAt = line.CreatedAt
			}
			if !line.UpdatedAt.IsZero() {
				workspace.UpdatedAt = line.UpdatedAt
			}
			workspace.BuildInfo = line.BuildInfo
		case "node":
			if line.Node != nil {
				workspace.Nodes = append(workspace.Nodes, *line.Node)
			}
		case "edge":
			if line.Edge != nil {
				workspace.Edges = append(workspace.Edges, *line.Edge)
			}
		case "":
			continue
		default:
			return Workspace{}, fmt.Errorf("unsupported graph JSONL record type: %s", line.Type)
		}
	}
	workspace.ensure()
	return workspace, nil
}

// encodeWorkspaceGraphML creates a small GraphML document with GraphML data fields for labels and weights.
func encodeWorkspaceGraphML(workspace Workspace) string {
	var builder strings.Builder
	builder.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	builder.WriteString("<graphml xmlns=\"http://graphml.graphdrawing.org/xmlns\">\n")
	builder.WriteString("  <key id=\"kind\" for=\"node\" attr.name=\"kind\" attr.type=\"string\"/>\n")
	builder.WriteString("  <key id=\"label\" for=\"node\" attr.name=\"label\" attr.type=\"string\"/>\n")
	builder.WriteString("  <key id=\"predicate\" for=\"edge\" attr.name=\"predicate\" attr.type=\"string\"/>\n")
	builder.WriteString("  <key id=\"weight\" for=\"edge\" attr.name=\"weight\" attr.type=\"double\"/>\n")
	builder.WriteString("  <key id=\"confidence\" for=\"edge\" attr.name=\"confidence\" attr.type=\"double\"/>\n")
	builder.WriteString("  <graph id=\"manax_knowledge\" edgedefault=\"directed\">\n")
	for _, node := range workspace.Nodes {
		builder.WriteString("    <node id=\"")
		builder.WriteString(xmlText(node.ID))
		builder.WriteString("\">\n")
		builder.WriteString("      <data key=\"kind\">")
		builder.WriteString(xmlText(node.Kind))
		builder.WriteString("</data>\n")
		builder.WriteString("      <data key=\"label\">")
		builder.WriteString(xmlText(node.Label))
		builder.WriteString("</data>\n")
		builder.WriteString("    </node>\n")
	}
	for _, edge := range workspace.Edges {
		builder.WriteString("    <edge id=\"")
		builder.WriteString(xmlText(edge.ID))
		builder.WriteString("\" source=\"")
		builder.WriteString(xmlText(edge.From))
		builder.WriteString("\" target=\"")
		builder.WriteString(xmlText(edge.To))
		builder.WriteString("\">\n")
		builder.WriteString("      <data key=\"predicate\">")
		builder.WriteString(xmlText(edge.Predicate))
		builder.WriteString("</data>\n")
		builder.WriteString("      <data key=\"weight\">")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Weight))
		builder.WriteString("</data>\n")
		builder.WriteString("      <data key=\"confidence\">")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Confidence))
		builder.WriteString("</data>\n")
		builder.WriteString("    </edge>\n")
	}
	builder.WriteString("  </graph>\n</graphml>\n")
	return builder.String()
}

// encodeWorkspaceCypher writes idempotent MERGE statements suitable for manual Neo4j import review.
func encodeWorkspaceCypher(workspace Workspace) string {
	var builder strings.Builder
	builder.WriteString("// MANAX Knowledge Graph snapshot. Review before importing into an external database.\n")
	for _, node := range workspace.Nodes {
		builder.WriteString("MERGE (n:ManaxNode {id: '")
		builder.WriteString(cypherString(node.ID))
		builder.WriteString("'}) SET n.kind = '")
		builder.WriteString(cypherString(node.Kind))
		builder.WriteString("', n.label = '")
		builder.WriteString(cypherString(node.Label))
		builder.WriteString("';\n")
	}
	for _, edge := range workspace.Edges {
		builder.WriteString("MATCH (a:ManaxNode {id: '")
		builder.WriteString(cypherString(edge.From))
		builder.WriteString("'}), (b:ManaxNode {id: '")
		builder.WriteString(cypherString(edge.To))
		builder.WriteString("'}) MERGE (a)-[r:MANAX_REL {id: '")
		builder.WriteString(cypherString(edge.ID))
		builder.WriteString("'}]->(b) SET r.predicate = '")
		builder.WriteString(cypherString(edge.Predicate))
		builder.WriteString("', r.context = '")
		builder.WriteString(cypherString(edge.Context))
		builder.WriteString("', r.weight = ")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Weight))
		builder.WriteString(", r.confidence = ")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Confidence))
		builder.WriteString(";\n")
	}
	return builder.String()
}

// xmlText escapes a string for inclusion in XML text or attributes.
func xmlText(value string) string {
	var buffer bytes.Buffer
	for _, r := range value {
		switch r {
		case '&':
			buffer.WriteString("&amp;")
		case '<':
			buffer.WriteString("&lt;")
		case '>':
			buffer.WriteString("&gt;")
		case '"':
			buffer.WriteString("&quot;")
		case '\'':
			buffer.WriteString("&apos;")
		default:
			buffer.WriteRune(r)
		}
	}
	return buffer.String()
}

// cypherString escapes one value for single-quoted Cypher string literals.
func cypherString(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "'", "\\'")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return value
}

// stableID returns a compact deterministic hash for graph nodes and edges.
func stableID(prefix string, parts ...string) string {
	digest := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return prefix + "-" + hex.EncodeToString(digest[:])[:20]
}

// normalizeToken converts graph kinds and predicates to compact stable tokens.
func normalizeToken(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			builder.WriteRune(r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			builder.WriteRune(r)
		} else if r == ' ' || r == '/' || r == '.' || r == ':' {
			builder.WriteByte('_')
		}
		if builder.Len() >= 80 {
			break
		}
	}
	return strings.Trim(builder.String(), "_-")
}

// boundedLabel trims and bounds human-readable graph labels.
func boundedLabel(value string) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) > 180 {
		value = string(runes[:180])
	}
	return strings.TrimSpace(value)
}

// appendUnique appends one non-empty string when it is not already present.
func appendUnique(items []string, value string) []string {
	value = strings.TrimSpace(value)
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

// sortNodes orders nodes deterministically for durable storage and UI rendering.
func sortNodes(nodes []Node) {
	sort.SliceStable(nodes, func(i int, j int) bool {
		if nodes[i].Kind != nodes[j].Kind {
			return nodes[i].Kind < nodes[j].Kind
		}
		return nodes[i].Label < nodes[j].Label
	})
}

// sortEdges orders edges by importance first, then by stable identifiers.
func sortEdges(edges []Edge) {
	sort.SliceStable(edges, func(i int, j int) bool {
		if edges[i].Weight != edges[j].Weight {
			return edges[i].Weight > edges[j].Weight
		}
		if edges[i].Predicate != edges[j].Predicate {
			return edges[i].Predicate < edges[j].Predicate
		}
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		return edges[i].To < edges[j].To
	})
}

// nonEmptyToken returns value when it is not empty and fallback otherwise.
func nonEmptyToken(value string, fallback string) string {
	value = normalizeToken(value)
	if value != "" {
		return value
	}
	return fallback
}

// maxFloat returns the larger of two float64 values.
func maxFloat(left float64, right float64) float64 {
	if left > right {
		return left
	}
	return right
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
