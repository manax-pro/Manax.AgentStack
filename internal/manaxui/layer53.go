package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

// servePeopleClaimValidationAPI returns field-level validation for a claim adjudication request without persistence.
func (h Handler) servePeopleClaimValidationAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var decision people.OntologyClaimReviewDecision
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&decision); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_claim_validation_json"})
		return
	}
	workspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	report := people.BuildOntologyClaimValidationReport(workspace, decision)
	status := http.StatusOK
	if report.Blocking {
		status = http.StatusUnprocessableEntity
	}
	h.emit(request, "people_claim_validation", status, "record_id="+report.RecordID+" valid="+strconv.FormatBool(report.Valid))
	writeJSON(writer, status, map[string]any{"claim_validation": report})
}

// serveKnowledgeKuzuBenchmarkAPI runs or skips a disposable Kuzu benchmark using the configured CLI path.
func (h Handler) serveKnowledgeKuzuBenchmarkAPI(writer http.ResponseWriter, request *http.Request) {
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
	benchmarkRequest := knowledgegraph.KuzuDisposableBenchmarkRequest{Arguments: h.cfg.KnowledgeGraph.KuzuArguments, BootstrapMode: h.cfg.KnowledgeGraph.KuzuBootstrapMode, CSVThreshold: h.cfg.KnowledgeGraph.KuzuCSVThreshold, TimeoutMillis: int((20 * time.Second).Milliseconds())}
	if h.cfg.KnowledgeGraph.Engine == "kuzu_cli" {
		benchmarkRequest.Executable = h.cfg.KnowledgeGraph.KuzuExecutable
	}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&benchmarkRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_kuzu_benchmark_json"})
			return
		}
	}
	report := knowledgegraph.RunDisposableKuzuBenchmark(request.Context(), workspace, benchmarkRequest)
	status := http.StatusOK
	if report.Status == knowledgegraph.KuzuBenchmarkStatusFailed {
		status = http.StatusBadGateway
	}
	h.emit(request, "knowledge_kuzu_benchmark", status, "status="+report.Status+" duration_ms="+strconv.FormatInt(report.TotalDurationMillis, 10))
	writeJSON(writer, status, map[string]any{"kuzu_benchmark": report})
}
