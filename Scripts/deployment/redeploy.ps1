# Public template. Copy to redeploy-private.ps1 and fill host-specific values.
[CmdletBinding()]
param(
    [string]$ServerHost = $(if ($env:MANAX_SERVER_HOST) { $env:MANAX_SERVER_HOST } else { '<server-host-or-domain>' }),
    [string]$ServerUser = $(if ($env:MANAX_SERVER_USER) { $env:MANAX_SERVER_USER } else { '<ssh-user>' }),
    [string]$AgentDomain = $(if ($env:MANAX_AGENT_DOMAIN) { $env:MANAX_AGENT_DOMAIN } else { '<public-domain>' }),
    [string]$ServiceUser = $(if ($env:MANAX_AGENT_SERVICE_USER) { $env:MANAX_AGENT_SERVICE_USER } else { 'manax_agent' }),
    [string]$SshKey = $(if ($env:MANAX_SSH_KEY) { $env:MANAX_SSH_KEY } else { Join-Path $HOME '.ssh/id_rsa' })
)

$ErrorActionPreference = 'Stop'
$ModelProvider = if ($env:MANAX_MODEL_PROVIDER) { $env:MANAX_MODEL_PROVIDER } else { 'google_ai_studio' }
$DefaultModel = if ($env:MANAX_DEFAULT_MODEL) { $env:MANAX_DEFAULT_MODEL } else { '' }
$ModelBaseUrl = if ($env:MANAX_MODEL_BASE_URL) { $env:MANAX_MODEL_BASE_URL } else { '' }
$GatewayMaxRequestBytes = if ($env:MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES) { $env:MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES } else { '' }
$GatewayMaxAttempts = if ($env:MANAX_LLM_GATEWAY_MAX_ATTEMPTS) { $env:MANAX_LLM_GATEWAY_MAX_ATTEMPTS } else { '' }
$GatewayRetryBackoffMs = if ($env:MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS) { $env:MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS } else { '' }
$GatewayMaxRetryAfterMs = if ($env:MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS) { $env:MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS } else { '' }

function Quote-Bash([string]$Value) {
    $singleQuote = [char]39
    $escaped = $Value.Replace([string]$singleQuote, "$singleQuote`"$singleQuote`"$singleQuote")
    return "$singleQuote$escaped$singleQuote"
}

function Assert-Strong-Secret([string]$Name, [string]$Value) {
    if ([string]::IsNullOrWhiteSpace($Value)) { throw "Set $Name." }
    if ($Value.Contains("`n") -or $Value.Contains("`r")) { throw "$Name must be a single-line secret." }
    if ($Value.Length -lt 16) { throw "$Name must contain at least 16 characters." }
    $lower = $Value.ToLowerInvariant()
    if (@('<set-strong-webui-password>', '<set-one-or-more-manax-api-keys>', 'change-me', 'change_me', 'changeme', 'replace-with-strong-password', 'change-me-before-public-exposure', 'password', 'admin', 'manax') -contains $lower) {
        throw "Replace placeholder or unsafe $Name."
    }
}

function Test-GoogleModelProvider([string]$Value) {
    $normalized = $Value.ToLowerInvariant()
    return @('google_ai_studio', 'google', 'gemini', 'google-ai-studio', 'google_ai') -contains $normalized
}

function Assert-Model-Provider([string]$Value) {
    $normalized = $Value.ToLowerInvariant()
    if (@('openrouter', 'google_ai_studio', 'google', 'gemini', 'google-ai-studio', 'google_ai') -notcontains $normalized) {
        throw 'MANAX_MODEL_PROVIDER must be openrouter or google_ai_studio.'
    }
}

function Assert-Google-Ai-Key-Set([string]$Value) {
    if (-not (Test-GoogleModelProvider $ModelProvider)) { return }
    if ([string]::IsNullOrWhiteSpace($Value)) { throw 'Set MANAX_GOOGLE_AI_STUDIO_API_KEYS when MANAX_MODEL_PROVIDER=google_ai_studio.' }
    $parts = $Value -split '[,;\n]'
    $valid = 0
    foreach ($part in $parts) {
        $trimmed = $part.Trim()
        if ($trimmed.Length -eq 0) { continue }
        if ($trimmed.Length -lt 16) { throw 'Every raw MANAX_GOOGLE_AI_STUDIO_API_KEYS entry must contain at least 16 characters.' }
        $lower = $trimmed.ToLowerInvariant()
        if (@('<set-google-ai-studio-api-key>', 'change-me', 'change_me', 'changeme', 'password', 'admin', 'manax') -contains $lower) { throw 'Replace placeholder or unsafe MANAX_GOOGLE_AI_STUDIO_API_KEYS entry.' }
        $valid++
    }
    if ($valid -eq 0) { throw 'MANAX_GOOGLE_AI_STUDIO_API_KEYS did not contain any usable entries.' }
}

function Assert-Api-Key-Set([string]$Value) {
    if ([string]::IsNullOrWhiteSpace($Value)) { throw 'Set MANAX_API_KEYS to one or more accepted Manax API keys, separated by newlines, commas, or semicolons.' }
    if ($Value.Contains("`r")) { throw 'MANAX_API_KEYS must not contain carriage returns.' }
    $parts = $Value -split '[,;\n]'
    $valid = 0
    foreach ($part in $parts) {
        $trimmed = $part.Trim()
        if ($trimmed.Length -eq 0) { continue }
        if ($trimmed.StartsWith('sha256:')) {
            $digest = $trimmed.Substring(7)
            if ($digest -notmatch '^[a-fA-F0-9]{64}$') { throw 'sha256 API key digests must contain 64 hexadecimal characters.' }
            $valid++
            continue
        }
        if ($trimmed.Length -lt 16) { throw 'Every raw MANAX_API_KEYS entry must contain at least 16 characters.' }
        $lower = $trimmed.ToLowerInvariant()
        if (@('<set-one-or-more-manax-api-keys>', 'change-me', 'change_me', 'changeme', 'password', 'admin', 'manax') -contains $lower) { throw 'Replace placeholder or unsafe MANAX_API_KEYS entry.' }
        $valid++
    }
    if ($valid -eq 0) { throw 'MANAX_API_KEYS did not contain any usable entries.' }
}

if ($ServerHost -eq '<server-host-or-domain>') { throw 'Set -ServerHost or MANAX_SERVER_HOST.' }
if ($ServerUser -eq '<ssh-user>') { throw 'Set -ServerUser or MANAX_SERVER_USER.' }
if ($AgentDomain -eq '<public-domain>') { throw 'Set -AgentDomain or MANAX_AGENT_DOMAIN.' }
Assert-Strong-Secret 'MANAX_WEBUI_PASSWORD' $env:MANAX_WEBUI_PASSWORD
Assert-Api-Key-Set $env:MANAX_API_KEYS
Assert-Model-Provider $ModelProvider
Assert-Google-Ai-Key-Set $env:MANAX_GOOGLE_AI_STUDIO_API_KEYS
if ($AgentDomain -notmatch '^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$') { throw 'AgentDomain must be a bare DNS hostname.' }
if ($ServiceUser -notmatch '^[a-z_][a-z0-9_-]{0,31}$') { throw 'ServiceUser must be a conservative Linux account name.' }
if (-not (Test-Path $SshKey)) { throw "SSH key not found: $SshKey" }

$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectRoot = Resolve-Path (Join-Path $ScriptDir '../..')
$ParentDir = Split-Path -Parent $ProjectRoot
$TarLocal = Join-Path $ParentDir 'Manax.AgentStack.tar'
$SecretLocal = Join-Path ([System.IO.Path]::GetTempPath()) ("manax-agent-stack-webui-password-{0}.txt" -f [Guid]::NewGuid())
$ApiKeysLocal = Join-Path ([System.IO.Path]::GetTempPath()) ("manax-agent-stack-api-keys-{0}.txt" -f [Guid]::NewGuid())
$GoogleAiKeysLocal = if (Test-GoogleModelProvider $ModelProvider) { Join-Path ([System.IO.Path]::GetTempPath()) ("manax-agent-stack-google-ai-studio-keys-{0}.txt" -f [Guid]::NewGuid()) } else { '' }
$SiteRoot = "/home/$ServiceUser/htdocs/$AgentDomain"
$DestDir = "$SiteRoot/src"
$SrcDir = "$DestDir/Manax.AgentStack"
$ReleaseDir = "$DestDir/.Manax.AgentStack.release.$PID"
$PreviousDir = "$DestDir/Manax.AgentStack.previous"
$FailedDir = "$DestDir/Manax.AgentStack.failed.$PID"
$RemoteTar = "$DestDir/Manax.AgentStack.tar"
$SecretRemote = "$DestDir/.manax-webui-password.upload.$PID"
$ApiKeysRemote = "$DestDir/.manax-api-keys.upload.$PID"
$GoogleAiKeysRemote = "$DestDir/.manax-google-ai-studio-keys.upload.$PID"
$PublishScript = "$SrcDir/Scripts/deployment/publish_manax_agent_stack.sh"
$SshOptions = @('-o', 'PreferredAuthentications=publickey', '-o', 'PubkeyAuthentication=yes', '-o', 'StrictHostKeyChecking=no', '-o', 'UserKnownHostsFile=/dev/null', '-o', 'LogLevel=ERROR')

try {
    [System.IO.File]::WriteAllText($SecretLocal, $env:MANAX_WEBUI_PASSWORD + "`n", [System.Text.UTF8Encoding]::new($false))
    [System.IO.File]::WriteAllText($ApiKeysLocal, $env:MANAX_API_KEYS.TrimEnd() + "`n", [System.Text.UTF8Encoding]::new($false))
    if ($GoogleAiKeysLocal) { [System.IO.File]::WriteAllText($GoogleAiKeysLocal, $env:MANAX_GOOGLE_AI_STUDIO_API_KEYS.TrimEnd() + "`n", [System.Text.UTF8Encoding]::new($false)) }

    Write-Host '[1/5] Creating source tarball.'
    if (Test-Path $TarLocal) { Remove-Item $TarLocal -Force }
    tar --exclude='.git' --exclude='bin' --exclude='obj' --exclude='dist' --exclude='runtime' --exclude='secrets' --exclude='.cache' --exclude='.data' --exclude='.models' --exclude='.gocache' --exclude='.gomodcache' --exclude='.env' --exclude='.env.*' --exclude='*.log' --exclude='*.jsonl' --exclude='*.tar' --exclude='*.tar.gz' --exclude='*.zip' --exclude='coverage.out' --exclude='*.prof' --exclude='*-private.*' --exclude='config/*-private.json' -cf $TarLocal -C $ParentDir 'Manax.AgentStack'

    Write-Host '[2/5] Creating remote source directory.'
    ssh -i $SshKey @SshOptions "$ServerUser@$ServerHost" "mkdir -p $(Quote-Bash $DestDir)"

    Write-Host '[3/5] Uploading tarball.'
    scp -i $SshKey @SshOptions $TarLocal "${ServerUser}@${ServerHost}:$RemoteTar"

    Write-Host '[4/5] Uploading WebUI and API secrets through temporary files.'
    scp -i $SshKey @SshOptions $SecretLocal "${ServerUser}@${ServerHost}:$SecretRemote"
    scp -i $SshKey @SshOptions $ApiKeysLocal "${ServerUser}@${ServerHost}:$ApiKeysRemote"
    if ($GoogleAiKeysLocal) {
        Write-Host '[5/6] Uploading Google AI Studio API keys through a temporary file.'
        scp -i $SshKey @SshOptions $GoogleAiKeysLocal "${ServerUser}@${ServerHost}:$GoogleAiKeysRemote"
    }

    Write-Host '[6/6] Extracting and publishing on server.'
    $remoteEnv = "MANAX_AGENT_DOMAIN=$(Quote-Bash $AgentDomain) MANAX_AGENT_SERVICE_USER=$(Quote-Bash $ServiceUser) MANAX_AGENT_SITE_ROOT=$(Quote-Bash $SiteRoot) MANAX_WEBUI_PASSWORD_SOURCE_FILE=$(Quote-Bash $SecretRemote) MANAX_API_KEYS_SOURCE_FILE=$(Quote-Bash $ApiKeysRemote) MANAX_DEPLOY_SRC_DIR=$(Quote-Bash $SrcDir) MANAX_DEPLOY_RELEASE_DIR=$(Quote-Bash $ReleaseDir) MANAX_DEPLOY_FAILED_DIR=$(Quote-Bash $FailedDir) MANAX_DEPLOY_PREVIOUS_DIR=$(Quote-Bash $PreviousDir) MANAX_DEPLOY_TAR_REMOTE=$(Quote-Bash $RemoteTar) MANAX_DEPLOY_PASSWORD_SOURCE_FILE=$(Quote-Bash $SecretRemote) MANAX_DEPLOY_API_KEYS_SOURCE_FILE=$(Quote-Bash $ApiKeysRemote) MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE=$(Quote-Bash $GoogleAiKeysRemote) MANAX_MODEL_PROVIDER=$(Quote-Bash $ModelProvider) MANAX_DEFAULT_MODEL=$(Quote-Bash $DefaultModel) MANAX_MODEL_BASE_URL=$(Quote-Bash $ModelBaseUrl) MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES=$(Quote-Bash $GatewayMaxRequestBytes) MANAX_LLM_GATEWAY_MAX_ATTEMPTS=$(Quote-Bash $GatewayMaxAttempts) MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS=$(Quote-Bash $GatewayRetryBackoffMs) MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS=$(Quote-Bash $GatewayMaxRetryAfterMs) MANAX_DEPLOY_PUBLISH_SCRIPT=$(Quote-Bash $PublishScript)"
    $remoteScript = 'set -Eeuo pipefail; rollback(){ status=$?; rm -f "$MANAX_DEPLOY_PASSWORD_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE" "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" "$MANAX_DEPLOY_TAR_REMOTE" 2>/dev/null || true; if [ "$status" -ne 0 ]; then echo "ERROR: remote deployment failed; attempting source-tree rollback" >&2; rm -rf "$MANAX_DEPLOY_FAILED_DIR" 2>/dev/null || true; if [ -d "$MANAX_DEPLOY_SRC_DIR" ]; then mv "$MANAX_DEPLOY_SRC_DIR" "$MANAX_DEPLOY_FAILED_DIR" 2>/dev/null || true; fi; if [ -d "$MANAX_DEPLOY_PREVIOUS_DIR" ]; then mv "$MANAX_DEPLOY_PREVIOUS_DIR" "$MANAX_DEPLOY_SRC_DIR" 2>/dev/null || true; echo "INFO: previous source tree restored" >&2; fi; fi; exit "$status"; }; trap rollback EXIT; chmod 600 "$MANAX_DEPLOY_PASSWORD_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE"; if [ -s "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" ]; then chmod 600 "$MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE"; export MANAX_GOOGLE_AI_STUDIO_API_KEYS_SOURCE_FILE="$MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE"; fi; rm -rf "$MANAX_DEPLOY_RELEASE_DIR"; mkdir -p "$MANAX_DEPLOY_RELEASE_DIR"; tar -xf "$MANAX_DEPLOY_TAR_REMOTE" -C "$MANAX_DEPLOY_RELEASE_DIR" --strip-components=1; rm -rf "$MANAX_DEPLOY_PREVIOUS_DIR"; if [ -d "$MANAX_DEPLOY_SRC_DIR" ]; then mv "$MANAX_DEPLOY_SRC_DIR" "$MANAX_DEPLOY_PREVIOUS_DIR"; fi; mv "$MANAX_DEPLOY_RELEASE_DIR" "$MANAX_DEPLOY_SRC_DIR"; chmod +x "$MANAX_DEPLOY_PUBLISH_SCRIPT"; "$MANAX_DEPLOY_PUBLISH_SCRIPT"; trap - EXIT; rm -f "$MANAX_DEPLOY_PASSWORD_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE" "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" "$MANAX_DEPLOY_TAR_REMOTE" 2>/dev/null || true'
    $remoteCommand = "$remoteEnv bash -lc $(Quote-Bash $remoteScript)"
    ssh -i $SshKey @SshOptions "$ServerUser@$ServerHost" $remoteCommand

    Write-Host "Deployment completed: https://$AgentDomain"
}
finally {
    if (Test-Path $SecretLocal) { Remove-Item $SecretLocal -Force -ErrorAction SilentlyContinue }
    if (Test-Path $ApiKeysLocal) { Remove-Item $ApiKeysLocal -Force -ErrorAction SilentlyContinue }
    if ($GoogleAiKeysLocal -and (Test-Path $GoogleAiKeysLocal)) { Remove-Item $GoogleAiKeysLocal -Force -ErrorAction SilentlyContinue }
}
