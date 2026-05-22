$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Resolve-Path (Join-Path $ScriptDir "..")
Set-Location $RepoRoot

$artifactPath = if ($env:MANAX_QUALITY_ARTIFACT_PATH) { $env:MANAX_QUALITY_ARTIFACT_PATH } else { "artifacts/manax-quality-report.jsonl" }
$signaturePath = if ($env:MANAX_QUALITY_SIGNATURE_PATH) { $env:MANAX_QUALITY_SIGNATURE_PATH } else { "$artifactPath.sig.json" }
$publicKeyPath = if ($env:MANAX_QUALITY_PUBLIC_KEY_PATH) { $env:MANAX_QUALITY_PUBLIC_KEY_PATH } else { "artifacts/manax-quality-ed25519.public" }
$trustRootsPath = if ($env:MANAX_QUALITY_TRUST_ROOTS_PATH) { $env:MANAX_QUALITY_TRUST_ROOTS_PATH } else { "" }

Write-Host "==> go build ./cmd/manax-agent-stack"
go build ./cmd/manax-agent-stack

$argsList = @("quality-verify", "--artifact", $artifactPath, "--signature", $signaturePath)
if ($trustRootsPath) {
    $argsList += @("--trust-roots", $trustRootsPath, "--require-trusted-root")
} elseif (Test-Path $publicKeyPath) {
    $argsList += @("--public-key", $publicKeyPath)
}

Write-Host "==> ./manax-agent-stack $($argsList -join ' ')"
./manax-agent-stack @argsList
