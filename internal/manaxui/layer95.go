package manaxui

import (
	"encoding/json"
	"net/http"

	"manax/agent-stack/internal/media"
)

// serveMediaRAGVectorAPI builds or searches the local sparse-vector RAG index over approved chunks.
func (h Handler) serveMediaRAGVectorAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	switch request.Method {
	case http.MethodGet:
		workspace, err := h.mediaStore.Snapshot()
		if err != nil {
			writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"vectors": workspace.RAGVectors, "vector_count": len(workspace.RAGVectors)})
	case http.MethodPost:
		var envelope struct {
			Action string `json:"action"`
			media.RAGVectorIndexRequest
			Search media.RAGVectorSearchRequest `json:"search"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&envelope); err != nil {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_rag_vector_json"})
			return
		}
		switch envelope.Action {
		case "", "build":
			result, err := h.mediaStore.BuildRAGVectorIndex(envelope.RAGVectorIndexRequest)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "media_rag_vector_build", http.StatusOK, "vectors="+formatInt64(int64(result.VectorsIndexed))+" total="+formatInt64(int64(result.TotalVectors)))
			writeJSON(writer, http.StatusOK, map[string]any{"result": result})
		case "search":
			result, err := h.mediaStore.SearchRAGVector(envelope.Search)
			if err != nil {
				writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
				return
			}
			h.emit(request, "media_rag_vector_search", http.StatusOK, "query="+envelope.Search.Query+" hits="+formatInt64(int64(len(result.Hits))))
			writeJSON(writer, http.StatusOK, map[string]any{"result": result})
		default:
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "unsupported_rag_vector_action"})
		}
	default:
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// serveMediaExtractionFixturesAPI validates golden ASR/OCR/document-parser fixtures without running external commands.
func (h Handler) serveMediaExtractionFixturesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var envelope struct {
		Fixtures []media.ExtractionFixture `json:"fixtures"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&envelope); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_extraction_fixture_json"})
		return
	}
	report := media.ValidateExtractionFixtures(envelope.Fixtures)
	h.emit(request, "media_extraction_fixture_validate", http.StatusOK, "passed="+formatInt64(int64(report.Passed))+" failed="+formatInt64(int64(report.Failed)))
	writeJSON(writer, http.StatusOK, map[string]any{"report": report})
}

// serveMediaIsolationReadinessAPI reports backend extractor sandbox-wrapper readiness for operator review.
func (h Handler) serveMediaIsolationReadinessAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	if request.Method != http.MethodGet {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"isolation": h.mediaStore.IsolationReadiness()})
}
