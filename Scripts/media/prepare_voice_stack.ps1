$ErrorActionPreference = "Stop"
$Root = if ($env:MANAX_VOICE_ROOT) { $env:MANAX_VOICE_ROOT } else { Join-Path $HOME ".manax\voice" }
$Python = if ($env:PYTHON_BIN) { $env:PYTHON_BIN } else { "python" }
New-Item -ItemType Directory -Force -Path $Root | Out-Null
$Venv = Join-Path $Root ".venv"
if (-not (Test-Path $Venv)) { & $Python -m venv $Venv }
$VenvPython = Join-Path $Venv "Scripts\python.exe"
& $VenvPython -m pip install --upgrade pip wheel setuptools
& $VenvPython -m pip install faster-whisper silero-vad soundfile numpy
$Script = Join-Path $Root "asr_transcribe.py"
@'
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
'@ | Set-Content -Encoding UTF8 $Script
$AsrCommand = ConvertTo-Json @($VenvPython, $Script, "{input}") -Compress
Write-Host "Voice stack prepared under $Root"
Write-Host "Set these environment variables for the Go service if you want deployment-owned extractors:"
Write-Host "  MANAX_ENABLE_MEDIA_EXTRACTOR_WORKER=I_ACCEPT_MEDIA_EXTRACTOR_RISK"
Write-Host "  MANAX_ASR_COMMAND=$AsrCommand"
Write-Host "  MANAX_VAD_COMMAND=<optional deployment VAD JSON argv>"
Write-Host "  MANAX_DIARIZATION_COMMAND=<optional deployment diarization JSON argv using loudest-average-speech-stem policy>"
Write-Host "The Go worker expects extractor stdout to be JSON with at least: {`"text`":`"...`"}."
