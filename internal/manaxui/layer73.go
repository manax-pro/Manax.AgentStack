package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactReviewReplayBaselinePolicyAPIRequest carries baseline promotion and retention actions.
type SourceFactReviewReplayBaselinePolicyAPIRequest struct {
	// Action selects update_status, retention_dry_run, or enforce_retention for POST requests.
	Action string `json:"action,omitempty"`
	// BaselineID identifies the saved baseline whose policy status should be changed.
	BaselineID string `json:"baseline_id,omitempty"`
	// Status is the requested baseline status: candidate, protected, or archived.
	Status string `json:"status,omitempty"`
	// ProtectedBaselineID optionally identifies the protected authority baseline used for promotion comparison.
	ProtectedBaselineID string `json:"protected_baseline_id,omitempty"`
	// AllowRegression permits protected promotion despite a regressed candidate-vs-protected comparison.
	AllowRegression bool `json:"allow_regression,omitempty"`
	// MaxCandidate bounds candidate baselines during retention enforcement.
	MaxCandidate int `json:"max_candidate,omitempty"`
	// MaxArchived bounds archived baselines during retention enforcement.
	MaxArchived int `json:"max_archived,omitempty"`
	// MaxPerTag bounds non-protected baselines retained for any one tag.
	MaxPerTag int `json:"max_per_tag,omitempty"`
	// DryRun reports what retention would delete without mutating the workspace.
	DryRun bool `json:"dry_run"`
	// Format selects json, jsonl, or csv for retention report downloads.
	Format string `json:"format,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator surface running the action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the policy action.
	Note string `json:"note,omitempty"`
	// Confirmed records explicit final operator confirmation for mutating policy actions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for mutating policy actions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselinePolicyAPIReport is the Web API envelope for policy and retention actions.
type SourceFactReviewReplayBaselinePolicyAPIReport struct {
	// Registry contains current saved baseline summaries after the requested action.
	Registry knowledgegraph.SourceFactReviewReplayBaselineRegistryReport `json:"registry"`
	// Retention contains the current retention report or retention enforcement result.
	Retention knowledgegraph.SourceFactReviewReplayBaselineRetentionReport `json:"retention"`
	// PolicyUpdate contains the status-change report when update_status was requested.
	PolicyUpdate *knowledgegraph.SourceFactReviewReplayBaselinePolicyUpdateReport `json:"policy_update,omitempty"`
}

// serveKnowledgeSourceEditReviewBaselinePolicyAPI exposes baseline promotion, deletion protection, and retention controls.
func (h Handler) serveKnowledgeSourceEditReviewBaselinePolicyAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		h.serveKnowledgeSourceEditReviewBaselinePolicyGet(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewBaselinePolicyPost(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewBaselinePolicyGet returns or downloads the current baseline retention report.
func (h Handler) serveKnowledgeSourceEditReviewBaselinePolicyGet(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	maxCandidate, _ := strconv.Atoi(query.Get("max_candidate"))
	maxArchived, _ := strconv.Atoi(query.Get("max_archived"))
	maxPerTag, _ := strconv.Atoi(query.Get("max_per_tag"))
	workspace, err := h.graphStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	retention, _ := knowledgegraph.BuildSourceFactReviewReplayBaselineRetentionReport(workspace, knowledgegraph.SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: maxCandidate, MaxArchived: maxArchived, MaxPerTag: maxPerTag, DryRun: true, Actor: "manax_webui_kg_replay_baseline_policy_get", Note: query.Get("note")})
	if query.Get("download") == "1" || strings.EqualFold(query.Get("download"), "true") {
		h.writeSourceFactReviewReplayBaselineRetentionDownload(writer, retention, query.Get("format"))
		return
	}
	registry, _ := h.graphStore.SourceFactReviewReplayBaselineRegistry()
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baseline_policy": SourceFactReviewReplayBaselinePolicyAPIReport{Registry: registry, Retention: retention}})
}

// serveKnowledgeSourceEditReviewBaselinePolicyPost runs status updates or retention enforcement.
func (h Handler) serveKnowledgeSourceEditReviewBaselinePolicyPost(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewReplayBaselinePolicyAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_replay_baseline_policy_json"})
		return
	}
	action := strings.TrimSpace(body.Action)
	if action == "" {
		action = "retention_dry_run"
	}
	var update *knowledgegraph.SourceFactReviewReplayBaselinePolicyUpdateReport
	var retention knowledgegraph.SourceFactReviewReplayBaselineRetentionReport
	var err error
	switch action {
	case "update_status":
		result, updateErr := h.graphStore.UpdateSourceFactReviewReplayBaselinePolicy(knowledgegraph.SourceFactReviewReplayBaselinePolicyUpdateRequest{BaselineID: body.BaselineID, Status: body.Status, ProtectedBaselineID: body.ProtectedBaselineID, AllowRegression: body.AllowRegression, Actor: body.Actor, Note: body.Note, Confirmed: body.Confirmed, ConfirmationPhrase: body.ConfirmationPhrase})
		if updateErr != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": updateErr.Error()})
			return
		}
		update = &result
		h.emit(request, "knowledge_source_fact_review_replay_baseline_policy_update", http.StatusOK, "baseline_id="+body.BaselineID+" status="+body.Status)
	case "enforce_retention", "retention_dry_run":
		dryRun := body.DryRun || action == "retention_dry_run"
		retention, err = h.graphStore.EnforceSourceFactReviewReplayBaselineRetention(knowledgegraph.SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: body.MaxCandidate, MaxArchived: body.MaxArchived, MaxPerTag: body.MaxPerTag, DryRun: dryRun, Actor: body.Actor, Note: body.Note, Confirmed: body.Confirmed, ConfirmationPhrase: body.ConfirmationPhrase})
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		h.emit(request, "knowledge_source_fact_review_replay_baseline_retention", http.StatusOK, "dry_run="+strconv.FormatBool(dryRun)+" deleted="+strconv.Itoa(len(retention.DeletedBaselineIDs)))
	default:
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_source_fact_review_replay_baseline_policy_action"})
		return
	}
	registry, _ := h.graphStore.SourceFactReviewReplayBaselineRegistry()
	if retention.GeneratedAt.IsZero() {
		workspace, _ := h.graphStore.Snapshot()
		retention, _ = knowledgegraph.BuildSourceFactReviewReplayBaselineRetentionReport(workspace, knowledgegraph.SourceFactReviewReplayBaselineRetentionRequest{MaxCandidate: body.MaxCandidate, MaxArchived: body.MaxArchived, MaxPerTag: body.MaxPerTag, DryRun: true})
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baseline_policy": SourceFactReviewReplayBaselinePolicyAPIReport{Registry: registry, Retention: retention, PolicyUpdate: update}})
}

// writeSourceFactReviewReplayBaselineRetentionDownload writes one retention report using the requested export format.
func (h Handler) writeSourceFactReviewReplayBaselineRetentionDownload(writer http.ResponseWriter, report knowledgegraph.SourceFactReviewReplayBaselineRetentionReport, format string) {
	encoded, err := knowledgegraph.EncodeSourceFactReviewReplayBaselineRetentionReport(report, format)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	filename := "kg-review-replay-baseline-retention-" + time.Now().UTC().Format("20060102T150405Z") + "." + encoded.FileExtension
	writer.Header().Set("Content-Type", encoded.MIMEType)
	writer.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(encoded.Data)
}
