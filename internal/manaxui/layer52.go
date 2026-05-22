package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"

	"manax/agent-stack/internal/knowledgegraph"
)

// serveKnowledgeBenchmarkAPI returns bounded empirical local graph-search measurements and explicit backend caveats.
func (h Handler) serveKnowledgeBenchmarkAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace, err := h.graphStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	benchmarkRequest := knowledgegraph.BenchmarkRequest{Iterations: parseBenchmarkIterations(request), IncludePlanningRows: true}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&benchmarkRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_graph_benchmark_json"})
			return
		}
	}
	report := knowledgegraph.BuildEmpiricalBenchmarkReport(workspace, benchmarkRequest)
	h.emit(request, "knowledge_benchmark", http.StatusOK, "rows="+strconv.Itoa(len(report.Rows))+" worst_p95_ms="+strconv.FormatFloat(report.Summary.WorstP95Millis, 'f', 3, 64))
	writeJSON(writer, http.StatusOK, map[string]any{"benchmark": report})
}

// parseBenchmarkIterations reads a bounded benchmark iteration override from the query string.
func parseBenchmarkIterations(request *http.Request) int {
	if request == nil {
		return 0
	}
	parsed, err := strconv.Atoi(request.URL.Query().Get("iterations"))
	if err != nil {
		return 0
	}
	return parsed
}
