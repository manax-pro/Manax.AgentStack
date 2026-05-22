package manaxui

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"manax/agent-stack/internal/knowledgegraph"
	"manax/agent-stack/internal/people"
)

// SourceFactEditHandoffRequest wraps a people-memory source-fact edit with graph-review options.
type SourceFactEditHandoffRequest struct {
	// Edit contains the exact source-fact edit that should be validated or applied.
	Edit people.SourceFactEditRequest `json:"edit"`
	// Limit bounds graph-impact and backlink rows in the response.
	Limit int `json:"limit,omitempty"`
}

// SourceFactEditHandoffReport connects a KG-selected source fact to validation, apply, rebuild, and graph-impact review.
type SourceFactEditHandoffReport struct {
	// Checklist lists the safe operator sequence from graph object to source fact and back to graph impact.
	Checklist []string `json:"checklist"`
	// Prefill stores a safe edit request built from source-fact backlinks when available.
	Prefill *people.SourceFactEditRequest `json:"prefill,omitempty"`
	// SourceBacklinks contains the graph-object to people-memory fact trace before the edit.
	SourceBacklinks *knowledgegraph.SourceFactBacklinkReport `json:"source_backlinks,omitempty"`
	// EditResult contains validation and before/after record data for POST/PATCH requests.
	EditResult *people.SourceFactEditResult `json:"edit_result,omitempty"`
	// GraphRebuild contains the compact rebuild summary returned after a persisted edit.
	GraphRebuild map[string]any `json:"graph_rebuild,omitempty"`
	// GraphImpact contains the before/after effective graph diff after a persisted edit.
	GraphImpact *knowledgegraph.GraphImpactReport `json:"graph_impact,omitempty"`
	// AfterSourceBacklinks retraces the selected object after apply and rebuild.
	AfterSourceBacklinks *knowledgegraph.SourceFactBacklinkReport `json:"after_source_backlinks,omitempty"`
}

// serveKnowledgeSourceEditHandoffAPI exposes the source-fact edit handoff from Knowledge Graph review panels.
func (h Handler) serveKnowledgeSourceEditHandoffAPI(writer http.ResponseWriter, request *http.Request) {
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
		h.serveKnowledgeSourceEditHandoffPreview(writer, request)
	case http.MethodPost, http.MethodPatch:
		h.serveKnowledgeSourceEditHandoffApply(writer, request)
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h Handler) serveKnowledgeSourceEditHandoffPreview(writer http.ResponseWriter, request *http.Request) {
	limit, _ := strconv.Atoi(request.URL.Query().Get("limit"))
	query := knowledgegraph.SourceFactBacklinkQuery{ObjectID: strings.TrimSpace(request.URL.Query().Get("object_id")), Limit: limit}
	peopleWorkspace, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	backlinks, err := h.graphStore.SourceFactBacklinkReview(peopleWorkspace, query)
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	prefill := buildSourceFactEditPrefill(backlinks, request.URL.Query().Get("record_id"), request.URL.Query().Get("fact_path"))
	report := SourceFactEditHandoffReport{Checklist: sourceFactEditHandoffChecklist(), Prefill: prefill, SourceBacklinks: &backlinks}
	h.emit(request, "knowledge_source_fact_edit_handoff_preview", http.StatusOK, "objects="+strconv.Itoa(backlinks.ReturnedGraphObjects)+" backlinks="+strconv.Itoa(backlinks.TotalBacklinks))
	writeJSON(writer, http.StatusOK, map[string]any{"source_fact_edit_handoff": report})
}

func (h Handler) serveKnowledgeSourceEditHandoffApply(writer http.ResponseWriter, request *http.Request) {
	var body SourceFactEditHandoffRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_source_fact_edit_handoff_json"})
		return
	}
	if body.Limit <= 0 || body.Limit > 250 {
		body.Limit = 80
	}
	if body.Edit.Actor == "" {
		body.Edit.Actor = "manax_webui_kg_source_fact_handoff"
	}
	beforeGraph, err := h.graphStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	beforePeople, err := h.peopleStore.Snapshot()
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	beforeBacklinks := knowledgegraph.BuildSourceFactBacklinkReport(beforeGraph, beforePeople, knowledgegraph.SourceFactBacklinkQuery{ObjectID: body.Edit.ObjectID, Limit: body.Limit})
	editResult, editErr := h.peopleStore.ApplySourceFactEdit(body.Edit)
	report := SourceFactEditHandoffReport{Checklist: sourceFactEditHandoffChecklist(), SourceBacklinks: &beforeBacklinks, EditResult: &editResult}
	status := http.StatusOK
	if editErr != nil {
		status = http.StatusUnprocessableEntity
		h.emit(request, "knowledge_source_fact_edit_handoff_apply", status, "record_id="+body.Edit.RecordID+" fact_path="+body.Edit.FactPath)
		writeJSON(writer, status, map[string]any{"error": editErr.Error(), "source_fact_edit_handoff": report})
		return
	}
	if !body.Edit.DryRun && editResult.Changed {
		report.GraphRebuild = h.rebuildGraphFromPeople()
		afterGraph, graphErr := h.graphStore.Snapshot()
		if graphErr != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": graphErr.Error(), "source_fact_edit_handoff": report})
			return
		}
		afterPeople, peopleErr := h.peopleStore.Snapshot()
		if peopleErr != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": peopleErr.Error(), "source_fact_edit_handoff": report})
			return
		}
		impact := knowledgegraph.BuildGraphImpactReport(beforeGraph, afterGraph, body.Edit.ObjectID, body.Limit)
		afterBacklinks := knowledgegraph.BuildSourceFactBacklinkReport(afterGraph, afterPeople, knowledgegraph.SourceFactBacklinkQuery{ObjectID: body.Edit.ObjectID, Limit: body.Limit})
		report.GraphImpact = &impact
		report.AfterSourceBacklinks = &afterBacklinks
		if _, queueErr := h.graphStore.RecordSourceFactEditImpactTask(editResult, impact, body.Edit.ObjectID, body.Edit.Actor, body.Edit.Note); queueErr != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": queueErr.Error(), "source_fact_edit_handoff": report})
			return
		}
	}
	h.emit(request, "knowledge_source_fact_edit_handoff_apply", status, "record_id="+editResult.RecordID+" fact_path="+editResult.FactPath+" changed="+strconv.FormatBool(editResult.Changed))
	writeJSON(writer, status, map[string]any{"source_fact_edit_handoff": report})
}

func buildSourceFactEditPrefill(report knowledgegraph.SourceFactBacklinkReport, recordID string, factPath string) *people.SourceFactEditRequest {
	recordID = strings.TrimSpace(recordID)
	factPath = strings.TrimSpace(factPath)
	for _, item := range report.Items {
		for _, record := range item.Records {
			if recordID != "" && record.RecordID != recordID {
				continue
			}
			for _, fact := range record.EditableFacts {
				if factPath != "" && fact.FactPath != factPath {
					continue
				}
				return &people.SourceFactEditRequest{RecordID: record.RecordID, FactPath: fact.FactPath, Action: people.SourceFactEditActionEdit, NewValue: fact.Value, ObjectID: item.ObjectID, ExpectedPreviousValue: fact.Value, Actor: "manax_webui_kg_source_fact_handoff", DryRun: true}
			}
		}
	}
	return nil
}

func sourceFactEditHandoffChecklist() []string {
	return []string{
		"Trace the effective graph object to a source people-memory fact before editing.",
		"Preview the exact fact edit as dry_run=true and confirm the before/after value.",
		"Apply only with confirmed=true and confirmation_phrase=APPLY.",
		"Rebuild the Knowledge Graph immediately after persistence.",
		"Review graph_impact and retrace source backlinks before export, Kuzu sync, or downstream automation.",
	}
}
