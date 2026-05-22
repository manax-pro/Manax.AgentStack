package media

import (
	"strings"
	"testing"
)

func TestStoreUploadRejectsOversizedFiles(t *testing.T) {
	store, err := NewStore(t.TempDir(), 8, 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	_, err = store.StoreUpload(strings.NewReader("012345678"), "sample.txt", "text/plain", nil, "")
	if err == nil {
		t.Fatalf("expected oversized upload to be rejected")
	}
}

func TestStoreUploadTextPreviewAndVoiceDefaults(t *testing.T) {
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("hello rag world"), "../notes.md", "text/markdown", []string{"RAG", "rag"}, "test note")
	if err != nil {
		t.Fatalf("StoreUpload failed: %v", err)
	}
	if asset.OriginalName != "notes.md" {
		t.Fatalf("filename was not sanitized: %q", asset.OriginalName)
	}
	if asset.Kind != AssetKindText || asset.ExtractionStatus != ExtractionStatusReady || !strings.Contains(asset.TextPreview, "hello rag") {
		t.Fatalf("text extraction state was not populated: %#v", asset)
	}
	if len(asset.Tags) != 1 || asset.Tags[0] != "rag" {
		t.Fatalf("tags were not normalized: %#v", asset.Tags)
	}
	workspace, err := store.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if workspace.Settings.ReplyMode != ReplyModeVoice || !workspace.Settings.BrowserTTS {
		t.Fatalf("voice settings defaults are incorrect: %#v", workspace.Settings)
	}
}

func TestAudioUploadRequiresExternalVoicePipeline(t *testing.T) {
	store, err := NewStore(t.TempDir(), DefaultMaxUploadBytes, 10)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	asset, err := store.StoreUpload(strings.NewReader("not really wav"), "voice.wav", "audio/wav", nil, "")
	if err != nil {
		t.Fatalf("StoreUpload failed: %v", err)
	}
	if asset.Kind != AssetKindAudio || asset.ASRStatus != "asr_required" || asset.SpeakerSelectionStatus != "diarization_required" {
		t.Fatalf("audio status did not require ASR/diarization: %#v", asset)
	}
	readiness := store.Readiness()
	if readiness.ASRCommandEnv != "MANAX_ASR_COMMAND" || readiness.SpeakerPolicy != "loudest_average_speech_stem" {
		t.Fatalf("unexpected readiness report: %#v", readiness)
	}
}
