package manaxui

import (
	"encoding/json"
	"net/http"

	"manax/agent-stack/internal/media"
)

// serveMediaAudioFixturesAPI validates ASR/VAD/diarization golden fixtures with transcript, segment, and loudness checks.
func (h Handler) serveMediaAudioFixturesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var envelope struct {
		Fixtures []media.AudioGoldenFixture `json:"fixtures"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&envelope); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_audio_fixture_json"})
		return
	}
	report := media.ValidateAudioGoldenFixtures(envelope.Fixtures)
	h.emit(request, "media_audio_fixture_validate", http.StatusOK, "passed="+formatInt64(int64(report.Passed))+" failed="+formatInt64(int64(report.Failed)))
	writeJSON(writer, http.StatusOK, map[string]any{"report": report})
}

// serveMediaDocumentFixturesAPI validates OCR, PDF, presentation, and spreadsheet parser fixtures with source provenance checks.
func (h Handler) serveMediaDocumentFixturesAPI(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var envelope struct {
		Fixtures []media.DocumentGoldenFixture `json:"fixtures"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2<<20)).Decode(&envelope); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_document_fixture_json"})
		return
	}
	report := media.ValidateDocumentGoldenFixtures(envelope.Fixtures)
	h.emit(request, "media_document_fixture_validate", http.StatusOK, "passed="+formatInt64(int64(report.Passed))+" failed="+formatInt64(int64(report.Failed)))
	writeJSON(writer, http.StatusOK, map[string]any{"report": report})
}

// serveMediaRAGEmbeddingAPI builds dense command-backed embeddings for approved RAG chunks.
func (h Handler) serveMediaRAGEmbeddingAPI(writer http.ResponseWriter, request *http.Request) {
	if h.mediaStore == nil {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": "media_store_disabled", "init_error": h.mediaStoreError})
		return
	}
	if request.Method != http.MethodPost {
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req media.RAGEmbeddingIndexRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "invalid_rag_embedding_json"})
		return
	}
	result, err := h.mediaStore.BuildExternalRAGEmbeddingIndex(request.Context(), req)
	if err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	h.emit(request, "media_rag_embedding_build", http.StatusOK, "allowed="+boolString(result.Allowed)+" indexed="+formatInt64(int64(result.VectorsIndexed)))
	writeJSON(writer, http.StatusOK, map[string]any{"result": result})
}
