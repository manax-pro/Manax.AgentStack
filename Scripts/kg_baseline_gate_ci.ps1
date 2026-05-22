<#
Runs the MANAX Knowledge Graph protected-baseline gate and writes CI artifacts on Windows runners.
#>
$ErrorActionPreference = "Stop"

$configPath = if ($env:MANAX_KG_BASELINE_CONFIG) { $env:MANAX_KG_BASELINE_CONFIG } else { "config/manax-agent-stack-private.json" }
$baselineId = if ($env:MANAX_KG_BASELINE_ID) { $env:MANAX_KG_BASELINE_ID } else { "" }
$overrideFile = if ($env:MANAX_KG_BASELINE_OVERRIDE_FILE) { $env:MANAX_KG_BASELINE_OVERRIDE_FILE } else { "" }
$failChangedEvidence = if ($env:MANAX_KG_BASELINE_FAIL_CHANGED_EVIDENCE) { $env:MANAX_KG_BASELINE_FAIL_CHANGED_EVIDENCE } else { "0" }
$limit = if ($env:MANAX_KG_BASELINE_LIMIT) { $env:MANAX_KG_BASELINE_LIMIT } else { "120" }
$webUIBaseUrl = if ($env:MANAX_KG_BASELINE_WEBUI_URL) { $env:MANAX_KG_BASELINE_WEBUI_URL } else { "" }
$reportDir = if ($env:MANAX_KG_BASELINE_REPORT_DIR) { $env:MANAX_KG_BASELINE_REPORT_DIR } else { "artifacts/kg-baseline-gate" }
$binPath = Join-Path $reportDir "manax-agent-stack.exe"
$jsonReport = Join-Path $reportDir "kg-baseline-gate.json"
$jsonlReport = Join-Path $reportDir "kg-baseline-gate.jsonl"
$csvReport = Join-Path $reportDir "kg-baseline-gate.csv"
$sarifReport = Join-Path $reportDir "kg-baseline-gate.sarif"
$annotationsReport = Join-Path $reportDir "kg-baseline-gate.github-annotations.txt"
$overrideTemplateReport = Join-Path $reportDir "kg-baseline-gate.override-template.json"
$overrideReviewReport = Join-Path $reportDir "kg-baseline-gate.override-review.json"
$reviewedOverrideReport = Join-Path $reportDir "kg-baseline-gate.reviewed-override.json"
$summaryReport = Join-Path $reportDir "kg-baseline-gate.summary.md"

New-Item -ItemType Directory -Force -Path $reportDir | Out-Null

if (-not (Test-Path -LiteralPath $configPath)) {
    @"
# KG protected baseline gate

Result: failed before gate execution.

The configured stack config does not exist: `$configPath`.
"@ | Set-Content -LiteralPath $summaryReport -Encoding UTF8
    Write-Error "stack config not found: $configPath"
}

if ($overrideFile -and -not (Test-Path -LiteralPath $overrideFile)) {
    Write-Host "INFO: accepted-drift override file is not present: $overrideFile"
    $overrideFile = ""
}

go build -o $binPath ./cmd/manax-agent-stack

$baseArgs = @("kg-baseline-gate", "--config", $configPath, "--limit", $limit)
if ($webUIBaseUrl) { $baseArgs += @("--webui-base-url", $webUIBaseUrl) }
if ($baselineId) { $baseArgs += @("--baseline-id", $baselineId) }
if ($overrideFile) { $baseArgs += @("--override-file", $overrideFile) }
if ($failChangedEvidence -eq "1" -or $failChangedEvidence -eq "true") { $baseArgs += "--fail-changed-evidence" }

if ($overrideFile) {
    Write-Host "INFO: reviewing accepted-drift override before running KG gate"
    $reviewArgs = @("kg-baseline-override-review", "--config", $configPath, "--limit", $limit, "--override-file", $overrideFile)
    if ($webUIBaseUrl) { $reviewArgs += @("--webui-base-url", $webUIBaseUrl) }
    if ($baselineId) { $reviewArgs += @("--baseline-id", $baselineId) }
    if ($failChangedEvidence -eq "1" -or $failChangedEvidence -eq "true") { $reviewArgs += "--fail-changed-evidence" }
    & $binPath @reviewArgs --format json --out $overrideReviewReport
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    & $binPath @reviewArgs --format reviewed-override --out $reviewedOverrideReport
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    $overrideFile = $reviewedOverrideReport
    $baseArgs = @("kg-baseline-gate", "--config", $configPath, "--limit", $limit)
    if ($webUIBaseUrl) { $baseArgs += @("--webui-base-url", $webUIBaseUrl) }
    if ($baselineId) { $baseArgs += @("--baseline-id", $baselineId) }
    $baseArgs += @("--override-file", $overrideFile)
    if ($failChangedEvidence -eq "1" -or $failChangedEvidence -eq "true") { $baseArgs += "--fail-changed-evidence" }
}

function Invoke-GateFormat([string]$format, [string]$outputPath) {
    & $binPath @baseArgs --format $format --out $outputPath
    return $LASTEXITCODE
}

$jsonStatus = Invoke-GateFormat "json" $jsonReport
$jsonlStatus = Invoke-GateFormat "jsonl" $jsonlReport
$csvStatus = Invoke-GateFormat "csv" $csvReport
$sarifStatus = Invoke-GateFormat "sarif" $sarifReport
$annotationsStatus = Invoke-GateFormat "github-annotations" $annotationsReport
$summaryStatus = Invoke-GateFormat "github-step-summary" $summaryReport
$overrideTemplateStatus = Invoke-GateFormat "override-template" $overrideTemplateReport
if (Test-Path -LiteralPath $annotationsReport) { Get-Content -LiteralPath $annotationsReport }
if ($env:GITHUB_STEP_SUMMARY -and (Test-Path -LiteralPath $summaryReport)) {
    Get-Content -LiteralPath $summaryReport | Add-Content -LiteralPath $env:GITHUB_STEP_SUMMARY -Encoding UTF8
}

if ($jsonStatus -ne 0) { exit $jsonStatus }
if ($jsonlStatus -ne 0) { exit $jsonlStatus }
if ($csvStatus -ne 0) { exit $csvStatus }
if ($sarifStatus -ne 0) { exit $sarifStatus }
if ($annotationsStatus -ne 0) { exit $annotationsStatus }
if ($summaryStatus -ne 0) { exit $summaryStatus }
exit $overrideTemplateStatus
