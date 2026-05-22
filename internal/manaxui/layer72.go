package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"manax/agent-stack/internal/knowledgegraph"
)

// SourceFactReviewReplayBaselineAPIRequest carries registry actions for KG replay baselines.
type SourceFactReviewReplayBaselineAPIRequest struct {
	// Action selects save_baseline, compare_baseline, or delete_baseline for POST requests.
	Action string `json:"action,omitempty"`
	// BaselineID identifies the saved baseline to compare, export, or delete.
	BaselineID string `json:"baseline_id,omitempty"`
	// Name is the operator-readable baseline name used by save_baseline.
	Name string `json:"name,omitempty"`
	// Status optionally restricts a new baseline to impact tasks with one status.
	Status string `json:"status,omitempty"`
	// Severity optionally restricts a new baseline to one review severity.
	Severity string `json:"severity,omitempty"`
	// RecordID optionally restricts a new baseline to one people-memory record.
	RecordID string `json:"record_id,omitempty"`
	// FactPath optionally restricts a new baseline to one exact source-fact path.
	FactPath string `json:"fact_path,omitempty"`
	// TaskIDs optionally restricts a baseline to explicit impact task identifiers.
	TaskIDs []string `json:"task_ids,omitempty"`
	// Limit bounds baseline fixtures, replay rows, and comparison deltas.
	Limit int `json:"limit,omitempty"`
	// Actor identifies the UI, CLI, importer, or operator surface running the action.
	Actor string `json:"actor,omitempty"`
	// Note stores a bounded explanation for the action.
	Note string `json:"note,omitempty"`
	// Tags stores optional baseline labels for UI grouping.
	Tags []string `json:"tags,omitempty"`
	// SaveTimeline records whether compare_baseline should append a timeline point.
	SaveTimeline bool `json:"save_timeline"`
	// Format selects json, jsonl, or csv for comparison exports.
	Format string `json:"format,omitempty"`
	// Confirmed records explicit final operator confirmation for write actions.
	Confirmed bool `json:"confirmed"`
	// ConfirmationPhrase must equal APPLY for write actions.
	ConfirmationPhrase string `json:"confirmation_phrase,omitempty"`
}

// SourceFactReviewReplayBaselineAPIReport is the Web API envelope for baseline registry actions.
type SourceFactReviewReplayBaselineAPIReport struct {
	// Registry contains current saved baseline summaries after the requested action.
	Registry knowledgegraph.SourceFactReviewReplayBaselineRegistryReport `json:"registry"`
	// Baseline contains the saved baseline created or replaced by save_baseline.
	Baseline *knowledgegraph.SourceFactReviewReplayBaseline `json:"baseline,omitempty"`
	// Comparison contains the latest baseline-vs-current replay comparison.
	Comparison *knowledgegraph.SourceFactReviewReplayBaselineComparisonReport `json:"comparison,omitempty"`
	// Deleted reports whether delete_baseline removed a saved baseline.
	Deleted bool `json:"deleted,omitempty"`
}

// serveKnowledgeSourceEditReviewBaselinesAPI exposes the KG replay baseline registry, comparison, and export surface.
func (h Handler) serveKnowledgeSourceEditReviewBaselinesAPI(writer http.ResponseWriter, request *http.Request) {
	if h.graphStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "knowledge_graph_disabled", "init_error": h.graphStoreError})
		return
	}
	if h.peopleStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "people_store_disabled", "init_error": h.peopleStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		h.serveKnowledgeSourceEditReviewBaselinesGet(writer, request)
	case http.MethodPost:
		h.serveKnowledgeSourceEditReviewBaselinesPost(writer, request)
	case http.MethodDelete:
		h.serveKnowledgeSourceEditReviewBaselinesDelete(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveKnowledgeSourceEditReviewBaselinesGet lists baselines or compares one baseline without mutating its timeline.
func (h Handler) serveKnowledgeSourceEditReviewBaselinesGet(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	baselineID := strings.TrimSpace(query.Get("baseline_id"))
	compare := query.Get("compare") == "1" || strings.EqualFold(query.Get("compare"), "true")
	download := query.Get("download") == "1" || strings.EqualFold(query.Get("download"), "true")
	limit, _ := strconv.Atoi(query.Get("limit"))
	format := query.Get("format")
	if baselineID != "" && (compare || download) {
		peopleWorkspace, err := h.peopleStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		comparison, err := h.graphStore.CompareSourceFactReviewReplayBaseline(peopleWorkspace, knowledgegraph.SourceFactReviewReplayBaselineCompareRequest{BaselineID: baselineID, Limit: limit, Actor: "manax_webui_kg_replay_baseline_get", Note: query.Get("note")})
		if err != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
			return
		}
		if download {
			h.writeSourceFactReviewReplayBaselineComparisonDownload(writer, comparison, format)
			return
		}
		registry, _ := h.graphStore.SourceFactReviewReplayBaselineRegistry()
		writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baselines": SourceFactReviewReplayBaselineAPIReport{Registry: registry, Comparison: &comparison}})
		return
	}
	registry, err := h.graphStore.SourceFactReviewReplayBaselineRegistry()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baselines": SourceFactReviewReplayBaselineAPIReport{Registry: registry}})
}

// serveKnowledgeSourceEditReviewBaselinesPost runs save_baseline, compare_baseline, or delete_baseline actions.
func (h Handler) serveKnowledgeSourceEditReviewBaselinesPost(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactReviewReplayBaselineAPIRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_review_replay_baseline_json"})
		return
	}
	action := strings.TrimSpace(body.Action)
	if action == "" {
		action = "compare_baseline"
	}
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	var saved *knowledgegraph.SourceFactReviewReplayBaseline
	var comparison *knowledgegraph.SourceFactReviewReplayBaselineComparisonReport
	deleted := false
	switch action {
	case "save_baseline":
		baseline, saveErr := h.graphStore.SaveSourceFactReviewReplayBaseline(peopleWorkspace, knowledgegraph.SourceFactReviewReplayBaselineSaveRequest{ID: body.BaselineID, Name: body.Name, Status: body.Status, Severity: body.Severity, RecordID: body.RecordID, FactPath: body.FactPath, TaskIDs: body.TaskIDs, Limit: body.Limit, Actor: body.Actor, Note: body.Note, Tags: body.Tags, Confirmed: body.Confirmed, ConfirmationPhrase: body.ConfirmationPhrase})
		if saveErr != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": saveErr.Error()})
			return
		}
		saved = &baseline
		h.emit(request, "knowledge_source_fact_review_replay_baseline_save", http.StatusOK, "baseline_id="+baseline.ID)
	case "compare_baseline":
		result, compareErr := h.graphStore.CompareSourceFactReviewReplayBaseline(peopleWorkspace, knowledgegraph.SourceFactReviewReplayBaselineCompareRequest{BaselineID: body.BaselineID, Limit: body.Limit, Actor: body.Actor, Note: body.Note, SaveTimeline: body.SaveTimeline, Confirmed: body.Confirmed, ConfirmationPhrase: body.ConfirmationPhrase})
		if compareErr != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": compareErr.Error()})
			return
		}
		comparison = &result
		h.emit(request, "knowledge_source_fact_review_replay_baseline_compare", http.StatusOK, "baseline_id="+body.BaselineID+" outcome="+result.Outcome)
	case "delete_baseline":
		removed, deleteErr := h.graphStore.DeleteSourceFactReviewReplayBaseline(knowledgegraph.SourceFactReviewReplayBaselineDeleteRequest{BaselineID: body.BaselineID, Actor: body.Actor, Note: body.Note, Confirmed: body.Confirmed, ConfirmationPhrase: body.ConfirmationPhrase})
		if deleteErr != nil {
			writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": deleteErr.Error()})
			return
		}
		deleted = removed
		h.emit(request, "knowledge_source_fact_review_replay_baseline_delete", http.StatusOK, "baseline_id="+body.BaselineID)
	default:
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_source_fact_review_replay_baseline_action"})
		return
	}
	registry, _ := h.graphStore.SourceFactReviewReplayBaselineRegistry()
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baselines": SourceFactReviewReplayBaselineAPIReport{Registry: registry, Baseline: saved, Comparison: comparison, Deleted: deleted}})
}

// serveKnowledgeSourceEditReviewBaselinesDelete deletes one replay baseline through query parameters.
func (h Handler) serveKnowledgeSourceEditReviewBaselinesDelete(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	removed, err := h.graphStore.DeleteSourceFactReviewReplayBaseline(knowledgegraph.SourceFactReviewReplayBaselineDeleteRequest{BaselineID: query.Get("baseline_id"), Actor: query.Get("actor"), Note: query.Get("note"), Confirmed: query.Get("confirmed") == "true" || query.Get("confirmed") == "1", ConfirmationPhrase: query.Get("confirmation_phrase")})
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	registry, _ := h.graphStore.SourceFactReviewReplayBaselineRegistry()
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_review_replay_baselines": SourceFactReviewReplayBaselineAPIReport{Registry: registry, Deleted: removed}})
}

func (h Handler) writeSourceFactReviewReplayBaselineComparisonDownload(writer http.ResponseWriter, comparison knowledgegraph.SourceFactReviewReplayBaselineComparisonReport, format string) {
	encoded, err := knowledgegraph.EncodeSourceFactReviewReplayBaselineComparisonExport(comparison, format)
	if err != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	filename := "kg-review-replay-baseline-" + time.Now().UTC().Format("20060102T150405Z") + "." + encoded.FileExtension
	writer.Header().Set("Content-Type", encoded.MIMEType)
	writer.Header().Set("Content-Disposition", "attachment; filename=\""+filename+"\"")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(encoded.Data)
}
