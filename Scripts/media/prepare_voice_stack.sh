#!/usr/bin/env bash
set -euo pipefail
ROOT="${MANAX_VOICE_ROOT:-${HOME}/.manax/voice}"
PYTHON_BIN="${PYTHON_BIN:-python3}"
mkdir -p "$ROOT"
if [ ! -d "$ROOT/.venv" ]; then
  "$PYTHON_BIN" -m venv "$ROOT/.venv"
fi
"$ROOT/.venv/bin/python" -m pip install --upgrade pip wheel setuptools
"$ROOT/.venv/bin/python" -m pip install faster-whisper silero-vad soundfile numpy
cat > "$ROOT/asr_transcribe.py" <<'PY'
import json
import os
import sys
from faster_whisper import WhisperModel

if len(sys.argv) < 2:
    raise SystemExit("usage: asr_transcribe.py <audio-file>")
model_name = os.environ.get("MANAX_ASR_MODEL", "small")
device = os.environ.get("MANAX_ASR_DEVICE", "cpu")
compute_type = os.environ.get("MANAX_ASR_COMPUTE_TYPE", "int8")
model = WhisperModel(model_name, device=device, compute_type=compute_type)
segments, info = model.transcribe(sys.argv[1], vad_filter=True)
segments = list(segments)
text = " ".join((s.text or "").strip() for s in segments).strip()
print(json.dumps({
    "text": text,
    "language": info.language,
    "external_reference": "faster-whisper",
    "findings": ["language_probability=" + str(info.language_probability)],
}, ensure_ascii=False))
PY
cat <<MSG
Voice stack prepared under $ROOT
Set these environment variables for the Go service if you want deployment-owned extractors:
  MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER=I_ACCEPT_MEDIA_EXTRACTOR_RISK
  MANAX_ASR_COMMAND=["$ROOT/.venv/bin/python","$ROOT/asr_transcribe.py","{input}"]
  MANAX_VAD_COMMAND=<optional deployment VAD JSON argv>
  MANAX_DIARIZATION_COMMAND=<optional deployment diarization JSON argv using loudest-average-speech-stem policy>
The Go worker expects extractor stdout to be JSON with at least: {"text":"..."}.
MSG
