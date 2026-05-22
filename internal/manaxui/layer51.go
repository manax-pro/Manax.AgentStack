package manaxui

import (
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
)

// serveKnowledgeMigrationMatrixAPI returns graph-backend migration gates, evidence requirements, and rollback triggers.
func (h Handler) serveKnowledgeMigrationMatrixAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	input := knowledgegraph.MigrationMatrixInput{CurrentBackend: h.cfg.KnowledgeGraph.Engine, TargetBackend: request.URL.Query().Get("target")}
	if h.graphStore != nil {
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		input.NodeCount = len(workspace.Nodes)
		input.EdgeCount = len(workspace.Edges)
	}
	report := knowledgegraph.BuildBackendMigrationMatrix(input)
	h.emit(request, "knowledge_migration_matrix", http.StatusOK, "rows="+strconv.Itoa(len(report.Rows))+" target="+report.Input.TargetBackend)
	writeJSON(writer, http.StatusOK, map[string]any{"migration_matrix": report})
}

// wantsSignedQualityExport reports whether the API caller requested an HMAC detached signature for the quality artifact.
func wantsSignedQualityExport(request *http.Request) bool {
	if request == nil {
		return false
	}
	value := strings.ToLower(strings.TrimSpace(request.URL.Query().Get("sign")))
	return value == "1" || value == "true" || value == "yes"
}
