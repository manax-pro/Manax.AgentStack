$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Resolve-Path (Join-Path $ScriptDir "..")
Set-Location $RepoRoot

$configPath = if ($env:MANAX_CONFIG_PATH) { $env:MANAX_CONFIG_PATH } else { "config/manax-agent-stack.example.json" }
$outDir = if ($env:MANAX_QUALITY_ARTIFACT_DIR) { $env:MANAX_QUALITY_ARTIFACT_DIR } else { "artifacts" }
New-Item -ItemType Directory -Force -Path $outDir | Out-Null

Write-Host "==> go build ./cmd/manax-agent-stack"
go build ./cmd/manax-agent-stack

$outPath = Join-Path $outDir "manax-quality-report.jsonl"
$signaturePath = if ($env:MANAX_QUALITY_SIGNATURE_PATH) { $env:MANAX_QUALITY_SIGNATURE_PATH } else { "$outPath.sig.json" }
if ($env:MANAX_QUALITY_ED25519_PRIVATE_KEY) {
    Write-Host "==> quality-export $outPath with Ed25519 detached signature $signaturePath"
    ./manax-agent-stack quality-export --config $configPath --format jsonl --out $outPath --signature-out $signaturePath --signature-algorithm ed25519 --signing-key-env MANAX_QUALITY_ED25519_PRIVATE_KEY
} elseif ($env:MANAX_QUALITY_SIGNING_KEY) {
    Write-Host "==> quality-export $outPath with HMAC detached signature $signaturePath"
    ./manax-agent-stack quality-export --config $configPath --format jsonl --out $outPath --signature-out $signaturePath --signature-algorithm hmac-sha256 --signing-key-env MANAX_QUALITY_SIGNING_KEY
} else {
    Write-Host "==> quality-export $outPath without detached signature; set MANAX_QUALITY_ED25519_PRIVATE_KEY or MANAX_QUALITY_SIGNING_KEY to sign"
    ./manax-agent-stack quality-export --config $configPath --format jsonl --out $outPath
}
