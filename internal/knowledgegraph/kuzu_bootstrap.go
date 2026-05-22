package knowledgegraph

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// KuzuBootstrapModeAuto selects CSV bootstrap once a workspace crosses the configured threshold.
	KuzuBootstrapModeAuto = "auto"
	// KuzuBootstrapModeInline emits one self-contained script using CREATE statements for every row.
	KuzuBootstrapModeInline = "inline"
	// KuzuBootstrapModeCSV writes temporary CSV files and emits COPY statements for scalable imports.
	KuzuBootstrapModeCSV = "csv"
)

// KuzuBootstrapOptions controls how a graph workspace is encoded for Kuzu CLI synchronization.
type KuzuBootstrapOptions struct {
	// Mode is auto, inline, or csv. Empty selects auto.
	Mode string `json:"mode,omitempty"`
	// CSVDirectory receives generated node and edge CSV files when Mode resolves to csv.
	CSVDirectory string `json:"csv_directory,omitempty"`
	// CSVThreshold is the minimum node+edge count at which auto mode switches from inline to csv.
	CSVThreshold int `json:"csv_threshold,omitempty"`
}

// KuzuBootstrapArtifact contains a Kuzu CLI script and any sidecar files created for it.
type KuzuBootstrapArtifact struct {
	// Script is the Kuzu Cypher script that recreates schema and graph data.
	Script string `json:"script"`
	// Mode is inline or csv after option normalization.
	Mode string `json:"mode"`
	// Files lists generated sidecar CSV files that must remain available while Script is executed.
	Files []string `json:"files,omitempty"`
	// Directory is the directory containing generated sidecar files.
	Directory string `json:"directory,omitempty"`
}

const kuzuTimeFormat = "2006-01-02T15:04:05Z07:00"

// EncodeWorkspaceKuzuBootstrap creates a self-contained Kuzu CLI script with schema DDL and graph data.
func EncodeWorkspaceKuzuBootstrap(workspace Workspace) string {
	artifact, err := EncodeWorkspaceKuzuBootstrapWithOptions(workspace, KuzuBootstrapOptions{Mode: KuzuBootstrapModeInline})
	if err != nil {
		return "// MANAX Knowledge Graph Kuzu bootstrap failed: " + cypherString(err.Error()) + "\n"
	}
	return artifact.Script
}

// EncodeWorkspaceKuzuBootstrapWithOptions creates a Kuzu import script using inline CREATE or CSV COPY data loading.
func EncodeWorkspaceKuzuBootstrapWithOptions(workspace Workspace, options KuzuBootstrapOptions) (KuzuBootstrapArtifact, error) {
	workspace.ensure()
	mode := normalizeKuzuBootstrapMode(options.Mode)
	threshold := options.CSVThreshold
	if threshold <= 0 {
		threshold = 1000
	}
	if mode == KuzuBootstrapModeAuto {
		mode = KuzuBootstrapModeInline
		if len(workspace.Nodes)+len(workspace.Edges) >= threshold {
			mode = KuzuBootstrapModeCSV
		}
	}
	if mode == KuzuBootstrapModeCSV {
		return encodeWorkspaceKuzuCSVBootstrap(workspace, options)
	}
	return KuzuBootstrapArtifact{Script: encodeWorkspaceKuzuInlineBootstrap(workspace), Mode: KuzuBootstrapModeInline}, nil
}

func normalizeKuzuBootstrapMode(mode string) string {
	switch normalizeToken(mode) {
	case KuzuBootstrapModeInline:
		return KuzuBootstrapModeInline
	case KuzuBootstrapModeCSV:
		return KuzuBootstrapModeCSV
	default:
		return KuzuBootstrapModeAuto
	}
}

func encodeWorkspaceKuzuInlineBootstrap(workspace Workspace) string {
	var builder strings.Builder
	writeKuzuDDL(&builder)
	for _, node := range workspace.Nodes {
		builder.WriteString("CREATE (:ManaxNode {id: '")
		builder.WriteString(cypherString(node.ID))
		builder.WriteString("', kind: '")
		builder.WriteString(cypherString(node.Kind))
		builder.WriteString("', label: '")
		builder.WriteString(cypherString(node.Label))
		builder.WriteString("', attributes: '")
		builder.WriteString(cypherString(kuzuJSON(node.Attributes)))
		builder.WriteString("', source_ids: '")
		builder.WriteString(cypherString(kuzuStringList(node.SourceIDs)))
		builder.WriteString("', created_at: '")
		builder.WriteString(cypherString(node.CreatedAt.UTC().Format(kuzuTimeFormat)))
		builder.WriteString("', updated_at: '")
		builder.WriteString(cypherString(node.UpdatedAt.UTC().Format(kuzuTimeFormat)))
		builder.WriteString("'});\n")
	}
	for _, edge := range workspace.Edges {
		builder.WriteString("MATCH (a:ManaxNode {id: '")
		builder.WriteString(cypherString(edge.From))
		builder.WriteString("'}), (b:ManaxNode {id: '")
		builder.WriteString(cypherString(edge.To))
		builder.WriteString("'}) CREATE (a)-[:ManaxRel {id: '")
		builder.WriteString(cypherString(edge.ID))
		builder.WriteString("', predicate: '")
		builder.WriteString(cypherString(edge.Predicate))
		builder.WriteString("', context: '")
		builder.WriteString(cypherString(edge.Context))
		builder.WriteString("', confidence: ")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Confidence))
		builder.WriteString(", weight: ")
		builder.WriteString(fmt.Sprintf("%.6f", edge.Weight))
		builder.WriteString(", weight_components: '")
		builder.WriteString(cypherString(kuzuJSON(edge.WeightComponents)))
		builder.WriteString("', evidence_count: ")
		builder.WriteString(fmt.Sprintf("%d", edge.EvidenceCount))
		builder.WriteString(", source_ids: '")
		builder.WriteString(cypherString(kuzuStringList(edge.SourceIDs)))
		builder.WriteString("', created_at: '")
		builder.WriteString(cypherString(edge.CreatedAt.UTC().Format(kuzuTimeFormat)))
		builder.WriteString("', updated_at: '")
		builder.WriteString(cypherString(edge.UpdatedAt.UTC().Format(kuzuTimeFormat)))
		builder.WriteString("'}]->(b);\n")
	}
	return builder.String()
}

func encodeWorkspaceKuzuCSVBootstrap(workspace Workspace, options KuzuBootstrapOptions) (KuzuBootstrapArtifact, error) {
	dir := strings.TrimSpace(options.CSVDirectory)
	if dir == "" {
		return KuzuBootstrapArtifact{}, fmt.Errorf("kuzu CSV bootstrap directory is required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return KuzuBootstrapArtifact{}, err
	}
	nodesPath := filepath.Join(dir, "manax_nodes.csv")
	edgesPath := filepath.Join(dir, "manax_edges.csv")
	if err := writeKuzuNodesCSV(nodesPath, workspace.Nodes); err != nil {
		return KuzuBootstrapArtifact{}, err
	}
	if err := writeKuzuEdgesCSV(edgesPath, workspace.Edges); err != nil {
		return KuzuBootstrapArtifact{}, err
	}
	var builder strings.Builder
	writeKuzuDDL(&builder)
	builder.WriteString("COPY ManaxNode FROM '")
	builder.WriteString(cypherString(filepath.ToSlash(nodesPath)))
	builder.WriteString("' (HEADER=true);\n")
	builder.WriteString("COPY ManaxRel FROM '")
	builder.WriteString(cypherString(filepath.ToSlash(edgesPath)))
	builder.WriteString("' (HEADER=true);\n")
	return KuzuBootstrapArtifact{Script: builder.String(), Mode: KuzuBootstrapModeCSV, Files: []string{nodesPath, edgesPath}, Directory: dir}, nil
}

func writeKuzuDDL(builder *strings.Builder) {
	builder.WriteString("// MANAX Knowledge Graph Kuzu bootstrap. It recreates generic node/edge tables.\n")
	builder.WriteString("DROP TABLE IF EXISTS ManaxRel;\n")
	builder.WriteString("DROP TABLE IF EXISTS ManaxNode;\n")
	builder.WriteString("CREATE NODE TABLE ManaxNode(id STRING, kind STRING, label STRING, attributes STRING, source_ids STRING, created_at STRING, updated_at STRING, PRIMARY KEY(id));\n")
	builder.WriteString("CREATE REL TABLE ManaxRel(FROM ManaxNode TO ManaxNode, id STRING, predicate STRING, context STRING, confidence DOUBLE, weight DOUBLE, weight_components STRING, evidence_count INT64, source_ids STRING, created_at STRING, updated_at STRING);\n")
}

func writeKuzuNodesCSV(path string, nodes []Node) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"id", "kind", "label", "attributes", "source_ids", "created_at", "updated_at"}); err != nil {
		return err
	}
	for _, node := range nodes {
		if err := writer.Write([]string{node.ID, node.Kind, node.Label, kuzuJSON(node.Attributes), kuzuStringList(node.SourceIDs), node.CreatedAt.UTC().Format(kuzuTimeFormat), node.UpdatedAt.UTC().Format(kuzuTimeFormat)}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func writeKuzuEdgesCSV(path string, edges []Edge) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"FROM", "TO", "id", "predicate", "context", "confidence", "weight", "weight_components", "evidence_count", "source_ids", "created_at", "updated_at"}); err != nil {
		return err
	}
	for _, edge := range edges {
		if err := writer.Write([]string{edge.From, edge.To, edge.ID, edge.Predicate, edge.Context, fmt.Sprintf("%.6f", edge.Confidence), fmt.Sprintf("%.6f", edge.Weight), kuzuJSON(edge.WeightComponents), fmt.Sprintf("%d", edge.EvidenceCount), kuzuStringList(edge.SourceIDs), edge.CreatedAt.UTC().Format(kuzuTimeFormat), edge.UpdatedAt.UTC().Format(kuzuTimeFormat)}); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func kuzuJSON(value any) string {
	if value == nil {
		return "{}"
	}
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func kuzuStringList(values []string) string {
	if len(values) == 0 {
		return "[]"
	}
	copyValues := append([]string(nil), values...)
	sort.Strings(copyValues)
	data, err := json.Marshal(copyValues)
	if err != nil {
		return "[]"
	}
	return string(data)
}
