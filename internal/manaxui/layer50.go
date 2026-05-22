package manaxui

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
	"manax/agent-stack/internal/qualitygate"
)

// servePeopleClaimBulkReviewAPI previews or applies bounded bulk ontology-claim adjudication operations.
func (h Handler) servePeopleClaimBulkReviewAPI(writer http.ResponseWriter, request *http.Request) {
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodPost, http.MethodPatch:
		var reviewRequest people.OntologyClaimBulkReviewRequest
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&reviewRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_claim_bulk_review_json"})
			return
		}
		report, err := h.peopleStore.BulkReviewOntologyClaims(reviewRequest)
		if err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		event := "people_claim_bulk_preview"
		if !report.DryRun {
			event = "people_claim_bulk_apply"
		}
		h.emit(request, event, http.StatusOK, "planned="+strconv.Itoa(report.PlannedActions)+" applied="+strconv.Itoa(report.AppliedActions)+" failed="+strconv.Itoa(report.FailedActions))
		writeJSON(writer, http.StatusOK, map[string]any{"claim_bulk_review": report})
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveQualityExportAPI returns People and Graph quality diagnostics as JSONL or JSON for CI artifacts.
func (h Handler) serveQualityExportAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	exportRequest := qualitygate.ExportRequest{Format: strings.TrimSpace(request.URL.Query().Get("format")), IncludePeople: true, IncludeGraph: true, ArtifactName: strings.TrimSpace(request.URL.Query().Get("name"))}
	if request.Method == http.MethodPost {
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&exportRequest); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_quality_export_json"})
			return
		}
	}
	var peopleWorkspace *people.Workspace
	if h.peopleStore != nil && exportRequest.IncludePeople {
		workspace, err := h.peopleStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		peopleWorkspace = &workspace
	}
	var graphWorkspace *knowledgegraph.Workspace
	if h.graphStore != nil && exportRequest.IncludeGraph {
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		graphWorkspace = &workspace
	}
	if wantsSignedQualityExport(request) {
		algorithm := qualitygate.NormalizeSignatureAlgorithm(request.URL.Query().Get("algorithm"))
		exportRequest.SignatureAlgorithm = algorithm
		if algorithm == qualitygate.SignatureAlgorithmEd25519 {
			exportRequest.SigningKey = os.Getenv("MANAX_QUALITY_ED25519_PRIVATE_KEY")
		} else {
			exportRequest.SigningKey = os.Getenv("MANAX_QUALITY_SIGNING_KEY")
		}
	}
	artifact, err := qualitygate.BuildArtifact(exportRequest, peopleWorkspace, graphWorkspace)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "quality_export", http.StatusOK, "format="+artifact.Format+" blocking="+strconv.FormatBool(artifact.Summary.Blocking))
	writeJSON(writer, http.StatusOK, map[string]any{"quality_export": artifact})
}

// serveKnowledgeBackendPlanAPI returns a deterministic graph-backend contingency and migration plan.
func (h Handler) serveKnowledgeBackendPlanAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	input := knowledgegraph.BackendContingencyInput{ConfiguredEngine: h.cfg.KnowledgeGraph.Engine, KuzuExecutable: h.cfg.KnowledgeGraph.KuzuExecutable, KuzuAutoInstall: h.cfg.KnowledgeGraph.KuzuAutoInstall, KuzuSyncOnRebuild: h.cfg.KnowledgeGraph.KuzuSyncOnRebuild, KuzuManagedVersion: h.cfg.KnowledgeGraph.KuzuManagedVersion}
	if h.graphStore != nil {
		workspace, err := h.graphStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		input.NodeCount = len(workspace.Nodes)
		input.EdgeCount = len(workspace.Edges)
	}
	report := knowledgegraph.BuildBackendContingencyReport(input)
	h.emit(request, "knowledge_backend_plan", http.StatusOK, "recommended="+report.RecommendedEngine+" candidates="+strconv.Itoa(len(report.Candidates)))
	writeJSON(writer, http.StatusOK, map[string]any{"backend_plan": report})
}
