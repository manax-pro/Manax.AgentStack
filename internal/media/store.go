package media

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"manax/agent-stack/internal/fileops"
)

const (
	// CurrentWorkspaceVersion is the on-disk schema version for uploaded media and voice settings.
	CurrentWorkspaceVersion = 4
	// DefaultMaxUploadBytes caps one browser upload at 100 MiB to avoid accidental disk exhaustion.
	DefaultMaxUploadBytes int64 = 100 * 1024 * 1024
)

const (
	// AssetKindAudio identifies an uploaded audio or video container that may need VAD, ASR, or diarization.
	AssetKindAudio = "audio"
	// AssetKindImage identifies an uploaded image that may require OCR or vision extraction before RAG indexing.
	AssetKindImage = "image"
	// AssetKindText identifies a plain text-like file whose preview can be extracted locally without external tools.
	AssetKindText = "text"
	// AssetKindDocument identifies a structured document that needs an external parser before text is trusted.
	AssetKindDocument = "document"
	// AssetKindArchive identifies an archive whose contents should be unpacked only by an explicit future pipeline.
	AssetKindArchive = "archive"
	// AssetKindBinary identifies an opaque upload that should remain stored but not automatically indexed.
	AssetKindBinary = "binary"
)

const (
	// ExtractionStatusReady means text preview is already available and may be used by a RAG pre-indexer.
	ExtractionStatusReady = "ready"
	// ExtractionStatusStored means the file is stored but no text extraction has been performed.
	ExtractionStatusStored = "stored"
	// ExtractionStatusExternalRequired means the file needs OCR, ASR, document parsing, or another external extractor.
	ExtractionStatusExternalRequired = "external_required"
	// ExtractionStatusRejected means the asset is intentionally excluded from automated indexing.
	ExtractionStatusRejected = "rejected"
)

const (
	// ReplyModeVoice asks the browser shell to speak agent replies when the Web Speech API is available.
	ReplyModeVoice = "voice"
	// ReplyModeText keeps assistant replies silent and text-only.
	ReplyModeText = "text"
)

// Asset stores no-secret metadata for one uploaded file in the local media/RAG staging area.
type Asset struct {
	// ID is the stable local asset identifier used by WebUI APIs.
	ID string `json:"id"`
	// CreatedAt is the UTC time when the upload was accepted.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when metadata was last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// OriginalName is the bounded browser-supplied filename after path components have been stripped.
	OriginalName string `json:"original_name"`
	// StoredName is the collision-resistant filename used below the private upload root.
	StoredName string `json:"stored_name"`
	// RelativePath is the upload-root-relative path used for server-side retrieval.
	RelativePath string `json:"relative_path"`
	// ContentType is the browser-provided or extension-inferred MIME type.
	ContentType string `json:"content_type"`
	// SizeBytes is the exact number of bytes persisted for this asset.
	SizeBytes int64 `json:"size_bytes"`
	// SHA256 is the hexadecimal digest of the stored bytes.
	SHA256 string `json:"sha256"`
	// Kind classifies the asset for extraction and UI presentation.
	Kind string `json:"kind"`
	// ExtractionStatus describes whether local text preview exists or an external extractor is needed.
	ExtractionStatus string `json:"extraction_status"`
	// ASRStatus describes voice-transcription readiness for audio-like assets.
	ASRStatus string `json:"asr_status,omitempty"`
	// SpeakerSelectionStatus records whether the loudest-average-speech policy still needs diarization output.
	SpeakerSelectionStatus string `json:"speaker_selection_status,omitempty"`
	// TextPreview stores a bounded UTF-8 preview for text-like files; it is not a full document index.
	TextPreview string `json:"text_preview,omitempty"`
	// RAGEligible reports whether a future RAG indexer may consider this asset after extraction gates pass.
	RAGEligible bool `json:"rag_eligible"`
	// Tags stores operator-supplied grouping labels for upload management.
	Tags []string `json:"tags,omitempty"`
	// Note stores bounded operator context about why the file was uploaded.
	Note string `json:"note,omitempty"`
	// Findings lists ingestion warnings that should remain visible in the UI.
	Findings []string `json:"findings,omitempty"`
}

// VoiceSettings stores browser and server voice-mode preferences without storing microphone audio.
type VoiceSettings struct {
	// ReplyMode is voice or text and controls the default browser response-mode toggle.
	ReplyMode string `json:"reply_mode"`
	// BrowserTTS enables in-browser speech synthesis when the user's browser exposes speechSynthesis.
	BrowserTTS bool `json:"browser_tts"`
	// Language is the preferred BCP-47 language tag for browser TTS and future ASR hints.
	Language string `json:"language,omitempty"`
	// SpeakerPolicy describes how diarization output should be reduced to the target user speaker.
	SpeakerPolicy string `json:"speaker_policy"`
	// MaxUploadBytes repeats the upload cap so the browser can render an accurate constraint.
	MaxUploadBytes int64 `json:"max_upload_bytes"`
}

// VoiceReadiness reports deployment-side voice pipeline configuration without executing untrusted commands.
type VoiceReadiness struct {
	// UploadRoot is the private directory where uploaded files are stored.
	UploadRoot string `json:"upload_root"`
	// MaxUploadBytes is the maximum accepted upload size in bytes.
	MaxUploadBytes int64 `json:"max_upload_bytes"`
	// ASRCommandEnv is the environment variable that may contain a deployment-owned ASR command.
	ASRCommandEnv string `json:"asr_command_env"`
	// ASRConfigured reports whether ASRCommandEnv is non-empty in the current process environment.
	ASRConfigured bool `json:"asr_configured"`
	// VADCommandEnv is the environment variable that may contain a deployment-owned VAD command.
	VADCommandEnv string `json:"vad_command_env"`
	// VADConfigured reports whether VADCommandEnv is non-empty in the current process environment.
	VADConfigured bool `json:"vad_configured"`
	// DiarizationCommandEnv is the environment variable that may contain a deployment-owned diarization command.
	DiarizationCommandEnv string `json:"diarization_command_env"`
	// DiarizationConfigured reports whether DiarizationCommandEnv is non-empty in the current process environment.
	DiarizationConfigured bool `json:"diarization_configured"`
	// OCRCommandEnv is the environment variable that may contain a deployment-owned image OCR command.
	OCRCommandEnv string `json:"ocr_command_env"`
	// OCRConfigured reports whether OCRCommandEnv is non-empty in the current process environment.
	OCRConfigured bool `json:"ocr_configured"`
	// DocumentParserCommandEnv is the environment variable that may contain a deployment-owned document parser command.
	DocumentParserCommandEnv string `json:"document_parser_command_env"`
	// DocumentParserConfigured reports whether DocumentParserCommandEnv is non-empty in the current process environment.
	DocumentParserConfigured bool `json:"document_parser_configured"`
	// WorkerEnableEnv is the opt-in environment variable required for backend extractor process startup.
	WorkerEnableEnv string `json:"worker_enable_env"`
	// WorkerEnabled reports whether WorkerEnableEnv contains the exact accepted risk phrase.
	WorkerEnabled bool `json:"worker_enabled"`
	// CommandFormat describes the preferred safe command configuration syntax.
	CommandFormat string `json:"command_format"`
	// BrowserTTSMode documents that response speech is intentionally browser-side by default.
	BrowserTTSMode string `json:"browser_tts_mode"`
	// SpeakerPolicy documents the target-speaker reduction policy required after diarization.
	SpeakerPolicy string `json:"speaker_policy"`
	// Notes lists operational caveats that the UI should show before promising transcription quality.
	Notes []string `json:"notes"`
}

// Workspace is the durable JSON index for uploaded assets and voice-mode preferences.
type Workspace struct {
	// Version identifies the stored schema for future migrations.
	Version int `json:"version"`
	// CreatedAt is the UTC time when the media workspace was initialized.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the UTC time when an asset or setting last changed.
	UpdatedAt time.Time `json:"updated_at"`
	// Settings stores browser-visible voice-mode preferences.
	Settings VoiceSettings `json:"settings"`
	// Assets contains newest-first upload metadata.
	Assets []Asset `json:"assets"`
	// ExtractionJobs contains newest-first extractor jobs for ASR, OCR, diarization, and text parsing workflows.
	ExtractionJobs []ExtractionJob `json:"extraction_jobs,omitempty"`
	// RAGChunks contains chunk-level text provenance built from accepted assets and extraction outputs.
	RAGChunks []RAGChunk `json:"rag_chunks,omitempty"`
	// RAGVectors contains local sparse embedding records derived from approved RAG chunks.
	RAGVectors []RAGVectorRecord `json:"rag_vectors,omitempty"`
}

// Store persists uploaded-file metadata and file bytes below one private upload root.
type Store struct {
	// root is the private directory containing the JSON index and uploaded blobs.
	root string
	// indexPath is the private JSON index file for asset metadata and voice settings.
	indexPath string
	// maxUploadBytes bounds individual uploads before they reach durable storage.
	maxUploadBytes int64
	// maxAssets bounds the retained metadata ledger so repeated uploads cannot grow it without limit.
	maxAssets int
	// mu serializes index load-modify-save operations and blob filename allocation.
	mu sync.Mutex
}

// NewStore creates or opens a private media store below root.
func NewStore(root string, maxUploadBytes int64, maxAssets int) (*Store, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, errors.New("media store root is required")
	}
	if maxUploadBytes <= 0 {
		maxUploadBytes = DefaultMaxUploadBytes
	}
	if maxAssets <= 0 {
		maxAssets = 1000
	}
	if err := os.MkdirAll(filepath.Join(root, "blobs"), 0o700); err != nil {
		return nil, fmt.Errorf("failed to create media blob directory: %w", err)
	}
	store := &Store{root: root, indexPath: filepath.Join(root, "media-workspace.json"), maxUploadBytes: maxUploadBytes, maxAssets: maxAssets}
	if _, err := os.Stat(store.indexPath); errors.Is(err, os.ErrNotExist) {
		workspace := newWorkspace(maxUploadBytes)
		if err := store.saveWorkspace(workspace); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, fmt.Errorf("failed to inspect media workspace: %w", err)
	}
	return store, nil
}

// Root returns the private media storage root.
func (s *Store) Root() string {
	if s == nil {
		return ""
	}
	return s.root
}

// MaxUploadBytes returns the configured per-file upload cap.
func (s *Store) MaxUploadBytes() int64 {
	if s == nil || s.maxUploadBytes <= 0 {
		return DefaultMaxUploadBytes
	}
	return s.maxUploadBytes
}

// Snapshot returns the current media workspace without exposing full file contents.
func (s *Store) Snapshot() (Workspace, error) {
	if s == nil {
		return newWorkspace(DefaultMaxUploadBytes), nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadLocked()
}

// UpsertSettings stores browser voice-mode preferences after normalization.
func (s *Store) UpsertSettings(settings VoiceSettings) (VoiceSettings, error) {
	if s == nil {
		return VoiceSettings{}, errors.New("media store is disabled")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return VoiceSettings{}, err
	}
	workspace.Settings = normalizeVoiceSettings(settings, s.maxUploadBytes)
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return VoiceSettings{}, err
	}
	return workspace.Settings, nil
}

// StoreUpload persists one uploaded stream and appends its no-secret metadata to the index.
func (s *Store) StoreUpload(reader io.Reader, originalName string, contentType string, tags []string, note string) (Asset, error) {
	if s == nil {
		return Asset{}, errors.New("media store is disabled")
	}
	if reader == nil {
		return Asset{}, errors.New("upload reader is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return Asset{}, err
	}
	now := time.Now().UTC()
	name := sanitizeFilename(originalName)
	if name == "" {
		name = "upload.bin"
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext == "" {
		exts, _ := mime.ExtensionsByType(contentType)
		if len(exts) > 0 {
			ext = exts[0]
		}
	}
	id := newID("media", now, name)
	storedName := id + ext
	relativePath := filepath.ToSlash(filepath.Join("blobs", now.Format("20060102"), storedName))
	absolutePath := filepath.Join(s.root, filepath.FromSlash(relativePath))
	if err := os.MkdirAll(filepath.Dir(absolutePath), 0o700); err != nil {
		return Asset{}, fmt.Errorf("failed to create media upload directory: %w", err)
	}
	tmp := absolutePath + ".tmp"
	file, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return Asset{}, fmt.Errorf("failed to create temporary media upload: %w", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	hash := sha256.New()
	limited := &io.LimitedReader{R: reader, N: s.maxUploadBytes + 1}
	written, copyErr := io.Copy(io.MultiWriter(file, hash), limited)
	if copyErr != nil {
		_ = file.Close()
		return Asset{}, fmt.Errorf("failed to store media upload: %w", copyErr)
	}
	if written > s.maxUploadBytes {
		_ = file.Close()
		return Asset{}, fmt.Errorf("upload exceeds %d byte limit", s.maxUploadBytes)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return Asset{}, fmt.Errorf("failed to sync media upload: %w", err)
	}
	if err := file.Close(); err != nil {
		return Asset{}, fmt.Errorf("failed to close media upload: %w", err)
	}
	if err := os.Rename(tmp, absolutePath); err != nil {
		return Asset{}, fmt.Errorf("failed to finalize media upload: %w", err)
	}
	cleanup = false
	if contentType = strings.TrimSpace(contentType); contentType == "" {
		contentType = mime.TypeByExtension(ext)
	}
	kind := classifyAssetKind(contentType, ext)
	asset := Asset{ID: id, CreatedAt: now, UpdatedAt: now, OriginalName: name, StoredName: storedName, RelativePath: relativePath, ContentType: contentType, SizeBytes: written, SHA256: hex.EncodeToString(hash.Sum(nil)), Kind: kind, Tags: normalizeTags(tags), Note: bounded(note, 500)}
	asset = enrichExtractionState(asset, absolutePath)
	workspace.Assets = append([]Asset{asset}, workspace.Assets...)
	if len(workspace.Assets) > s.maxAssets {
		workspace.Assets = workspace.Assets[:s.maxAssets]
	}
	workspace.UpdatedAt = now
	if err := s.saveLocked(workspace); err != nil {
		return Asset{}, err
	}
	return asset, nil
}

// Delete removes one asset metadata record and attempts to remove its stored blob.
func (s *Store) Delete(id string) (bool, error) {
	if s == nil {
		return false, errors.New("media store is disabled")
	}
	id = sanitizeID(id)
	if id == "" {
		return false, errors.New("asset id is required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	workspace, err := s.loadLocked()
	if err != nil {
		return false, err
	}
	kept := workspace.Assets[:0]
	var removed *Asset
	for index := range workspace.Assets {
		asset := workspace.Assets[index]
		if asset.ID == id {
			copyAsset := asset
			removed = &copyAsset
			continue
		}
		kept = append(kept, asset)
	}
	if removed == nil {
		return false, nil
	}
	workspace.Assets = kept
	workspace.UpdatedAt = time.Now().UTC()
	if err := s.saveLocked(workspace); err != nil {
		return false, err
	}
	_ = os.Remove(filepath.Join(s.root, filepath.FromSlash(removed.RelativePath)))
	return true, nil
}

// Readiness returns current voice-pipeline readiness based on deployment-owned environment variables.
func (s *Store) Readiness() VoiceReadiness {
	root := ""
	maxUploadBytes := DefaultMaxUploadBytes
	if s != nil {
		root = s.root
		maxUploadBytes = s.MaxUploadBytes()
	}
	workerEnabled := os.Getenv(MediaExtractorWorkerEnableEnv) == MediaExtractorWorkerAcceptance
	return VoiceReadiness{UploadRoot: root, MaxUploadBytes: maxUploadBytes, ASRCommandEnv: "MANAX_ASR_COMMAND", ASRConfigured: strings.TrimSpace(os.Getenv("MANAX_ASR_COMMAND")) != "", VADCommandEnv: "MANAX_VAD_COMMAND", VADConfigured: strings.TrimSpace(os.Getenv("MANAX_VAD_COMMAND")) != "", DiarizationCommandEnv: "MANAX_DIARIZATION_COMMAND", DiarizationConfigured: strings.TrimSpace(os.Getenv("MANAX_DIARIZATION_COMMAND")) != "", OCRCommandEnv: "MANAX_OCR_COMMAND", OCRConfigured: strings.TrimSpace(os.Getenv("MANAX_OCR_COMMAND")) != "", DocumentParserCommandEnv: "MANAX_DOCUMENT_PARSER_COMMAND", DocumentParserConfigured: strings.TrimSpace(os.Getenv("MANAX_DOCUMENT_PARSER_COMMAND")) != "", WorkerEnableEnv: MediaExtractorWorkerEnableEnv, WorkerEnabled: workerEnabled, CommandFormat: `preferred JSON argv, for example ["/path/to/asr","--input","{input}"]`, BrowserTTSMode: "web_speech_api", SpeakerPolicy: "loudest_average_speech_stem", Notes: []string{"Uploads are stored locally and indexed as metadata immediately.", "Text-like files receive a bounded local preview; images, PDFs, office files, and audio require configured extractors before RAG ingestion.", "Server-side extractor commands run only when MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER contains the explicit acceptance phrase and commands are supplied by deployment-owned environment variables.", "Target speaker selection is defined as the diarized speech stem with the highest average loudness over the whole uploaded audio."}}
}

func (s *Store) loadLocked() (Workspace, error) {
	data, err := os.ReadFile(s.indexPath)
	if errors.Is(err, os.ErrNotExist) {
		return newWorkspace(s.maxUploadBytes), nil
	}
	if err != nil {
		return Workspace{}, err
	}
	var workspace Workspace
	if err := json.Unmarshal(data, &workspace); err != nil {
		return Workspace{}, err
	}
	workspace.ensure(s.maxUploadBytes)
	return workspace, nil
}

func (s *Store) saveWorkspace(workspace Workspace) error {
	workspace.ensure(s.maxUploadBytes)
	return s.saveLocked(workspace)
}

func (s *Store) saveLocked(workspace Workspace) error {
	workspace.ensure(s.maxUploadBytes)
	data, err := json.MarshalIndent(workspace, "", "  ")
	if err != nil {
		return err
	}
	return fileops.WriteFileAtomic(s.indexPath, append(data, '\n'), 0o600)
}

func newWorkspace(maxUploadBytes int64) Workspace {
	now := time.Now().UTC()
	return Workspace{Version: CurrentWorkspaceVersion, CreatedAt: now, UpdatedAt: now, Settings: normalizeVoiceSettings(VoiceSettings{}, maxUploadBytes), Assets: []Asset{}}
}

func (w *Workspace) ensure(maxUploadBytes int64) {
	if w.Version <= 0 || w.Version < CurrentWorkspaceVersion {
		w.Version = CurrentWorkspaceVersion
	}
	if w.CreatedAt.IsZero() {
		w.CreatedAt = time.Now().UTC()
	}
	if w.UpdatedAt.IsZero() {
		w.UpdatedAt = w.CreatedAt
	}
	w.Settings = normalizeVoiceSettings(w.Settings, maxUploadBytes)
	if w.Assets == nil {
		w.Assets = []Asset{}
	}
	if w.ExtractionJobs == nil {
		w.ExtractionJobs = []ExtractionJob{}
	}
	if w.RAGChunks == nil {
		w.RAGChunks = []RAGChunk{}
	}
	if w.RAGVectors == nil {
		w.RAGVectors = []RAGVectorRecord{}
	}
	sort.SliceStable(w.Assets, func(i int, j int) bool { return w.Assets[i].CreatedAt.After(w.Assets[j].CreatedAt) })
}

func normalizeVoiceSettings(settings VoiceSettings, maxUploadBytes int64) VoiceSettings {
	settings.ReplyMode = strings.ToLower(strings.TrimSpace(settings.ReplyMode))
	if settings.ReplyMode == "" {
		settings.ReplyMode = ReplyModeVoice
	}
	if settings.ReplyMode != ReplyModeVoice && settings.ReplyMode != ReplyModeText {
		settings.ReplyMode = ReplyModeText
	}
	settings.BrowserTTS = settings.ReplyMode == ReplyModeVoice || settings.BrowserTTS
	settings.Language = bounded(strings.TrimSpace(settings.Language), 32)
	if settings.Language == "" {
		settings.Language = "en-US"
	}
	settings.SpeakerPolicy = "loudest_average_speech_stem"
	if maxUploadBytes <= 0 {
		maxUploadBytes = DefaultMaxUploadBytes
	}
	settings.MaxUploadBytes = maxUploadBytes
	return settings
}

func enrichExtractionState(asset Asset, absolutePath string) Asset {
	asset.RAGEligible = true
	switch asset.Kind {
	case AssetKindText:
		preview, err := readTextPreview(absolutePath, 64*1024)
		if err == nil && preview != "" {
			asset.TextPreview = preview
			asset.ExtractionStatus = ExtractionStatusReady
			return asset
		}
		asset.ExtractionStatus = ExtractionStatusStored
	case AssetKindAudio:
		asset.ExtractionStatus = ExtractionStatusExternalRequired
		asset.ASRStatus = "asr_required"
		asset.SpeakerSelectionStatus = "diarization_required"
	case AssetKindImage, AssetKindDocument:
		asset.ExtractionStatus = ExtractionStatusExternalRequired
	default:
		asset.ExtractionStatus = ExtractionStatusStored
		asset.RAGEligible = false
	}
	return asset
}

func readTextPreview(path string, limit int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return "", err
	}
	text := strings.TrimSpace(string(data))
	text = strings.ReplaceAll(text, "\x00", "")
	return bounded(text, int(limit)), nil
}

func classifyAssetKind(contentType string, ext string) string {
	contentType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	ext = strings.ToLower(strings.TrimSpace(ext))
	if strings.HasPrefix(contentType, "audio/") || strings.HasPrefix(contentType, "video/") || containsExt(ext, ".wav", ".mp3", ".m4a", ".ogg", ".flac", ".webm", ".mp4", ".mov") {
		return AssetKindAudio
	}
	if strings.HasPrefix(contentType, "image/") || containsExt(ext, ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".tif", ".tiff") {
		return AssetKindImage
	}
	if strings.HasPrefix(contentType, "text/") || containsExt(ext, ".txt", ".md", ".json", ".jsonl", ".csv", ".tsv", ".log", ".yaml", ".yml") {
		return AssetKindText
	}
	if containsExt(ext, ".pdf", ".doc", ".docx", ".ppt", ".pptx", ".xls", ".xlsx", ".odt", ".rtf") {
		return AssetKindDocument
	}
	if containsExt(ext, ".zip", ".tar", ".gz", ".tgz", ".7z", ".rar") {
		return AssetKindArchive
	}
	return AssetKindBinary
}

func containsExt(value string, items ...string) bool {
	for _, item := range items {
		if value == item {
			return true
		}
	}
	return false
}

func sanitizeFilename(value string) string {
	value = filepath.Base(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "\x00", "")
	if value == "." || value == string(filepath.Separator) {
		return ""
	}
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-' || r == ' ' {
			builder.WriteRune(r)
		}
	}
	return bounded(strings.TrimSpace(builder.String()), 160)
}

func sanitizeID(value string) string {
	value = strings.TrimSpace(value)
	var builder strings.Builder
	for _, r := range value {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			builder.WriteRune(r)
		}
	}
	return bounded(builder.String(), 96)
}

func normalizeTags(tags []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(tags))
	for _, tag := range tags {
		tag = strings.ToLower(strings.TrimSpace(tag))
		if tag == "" {
			continue
		}
		tag = bounded(tag, 40)
		if _, ok := seen[tag]; ok {
			continue
		}
		seen[tag] = struct{}{}
		result = append(result, tag)
	}
	sort.Strings(result)
	return result
}

func bounded(value string, limit int) string {
	value = strings.TrimSpace(value)
	if limit <= 0 || len(value) <= limit {
		return value
	}
	return value[:limit]
}

func newID(prefix string, now time.Time, parts ...string) string {
	hash := sha256.New()
	_, _ = io.WriteString(hash, prefix)
	_, _ = io.WriteString(hash, now.Format(time.RFC3339Nano))
	for _, part := range parts {
		_, _ = io.WriteString(hash, "|")
		_, _ = io.WriteString(hash, part)
	}
	return prefix + "_" + hex.EncodeToString(hash.Sum(nil))[:24]
}
