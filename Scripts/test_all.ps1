$ErrorActionPreference = "Stop"

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$RepoRoot = Resolve-Path (Join-Path $ScriptDir "..")
Set-Location $RepoRoot

$packages = go list ./...
foreach ($package in $packages) {
    if ([string]::IsNullOrWhiteSpace($package)) {
        continue
    }
    Write-Host "==> go test $package"
    go test -timeout 180s $package
}

Write-Host "==> go build ./cmd/manax-agent-stack"
go build ./cmd/manax-agent-stack
