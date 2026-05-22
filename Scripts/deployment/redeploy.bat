@echo off
setlocal EnableExtensions DisableDelayedExpansion
REM Public template. Copy to redeploy-private.bat and fill host-specific values.
REM This wrapper delegates to redeploy.ps1 so Windows deployments use the same rollback,
REM secret-transport, API-key upload, tarball-exclusion, and validation logic as the primary PowerShell path.

if defined SERVER_HOST if not defined MANAX_SERVER_HOST set "MANAX_SERVER_HOST=%SERVER_HOST%"
if defined SERVER_USER if not defined MANAX_SERVER_USER set "MANAX_SERVER_USER=%SERVER_USER%"
if defined AGENT_DOMAIN if not defined MANAX_AGENT_DOMAIN set "MANAX_AGENT_DOMAIN=%AGENT_DOMAIN%"
if defined SERVICE_USER if not defined MANAX_AGENT_SERVICE_USER set "MANAX_AGENT_SERVICE_USER=%SERVICE_USER%"
if defined SSH_KEY_WIN if not defined MANAX_SSH_KEY set "MANAX_SSH_KEY=%SSH_KEY_WIN%"

if not defined MANAX_WEBUI_PASSWORD (
  echo ERROR: Set MANAX_WEBUI_PASSWORD. 1>&2
  exit /b 1
)
if not defined MANAX_API_KEYS (
  echo ERROR: Set MANAX_API_KEYS to one or more accepted Manax API keys. 1>&2
  exit /b 1
)

powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0redeploy.ps1"
exit /b %ERRORLEVEL%
