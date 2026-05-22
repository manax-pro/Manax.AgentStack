#!/usr/bin/env bash
# Public template. Copy to redeploy-private.sh and fill host-specific values.
set -Eeuo pipefail

SERVER_HOST="${MANAX_SERVER_HOST:-<server-host-or-domain>}"
SERVER_USER="${MANAX_SERVER_USER:-<ssh-user>}"
AGENT_DOMAIN="${MANAX_AGENT_DOMAIN:-<public-domain>}"
SERVICE_USER="${MANAX_AGENT_SERVICE_USER:-manax_agent}"
SITE_ROOT="${MANAX_AGENT_SITE_ROOT:-/home/${SERVICE_USER}/htdocs/${AGENT_DOMAIN}}"
DEST_DIR="${SITE_ROOT}/src"
SRC_DIR="${DEST_DIR}/Manax.AgentStack"
RELEASE_DIR="${DEST_DIR}/.Manax.AgentStack.release.$$"
FAILED_DIR="${DEST_DIR}/Manax.AgentStack.failed.$$"
PREVIOUS_DIR="${DEST_DIR}/Manax.AgentStack.previous"
TAR_REMOTE="${DEST_DIR}/Manax.AgentStack.tar"
WEBUI_SECRET_REMOTE="${DEST_DIR}/.manax-webui-password.upload.$$"
API_KEYS_REMOTE="${DEST_DIR}/.manax-api-keys.upload.$$"
GOOGLE_AI_KEYS_REMOTE="${DEST_DIR}/.manax-google-ai-studio-keys.upload.$$"
MODEL_PROVIDER="${MANAX_MODEL_PROVIDER:-google_ai_studio}"
DEFAULT_MODEL="${MANAX_DEFAULT_MODEL:-}"
MODEL_BASE_URL="${MANAX_MODEL_BASE_URL:-}"
GATEWAY_MAX_REQUEST_BYTES="${MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES:-}"
GATEWAY_MAX_ATTEMPTS="${MANAX_LLM_GATEWAY_MAX_ATTEMPTS:-}"
GATEWAY_RETRY_BACKOFF_MS="${MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS:-}"
GATEWAY_MAX_RETRY_AFTER_MS="${MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS:-}"
PUBLISH_SCRIPT="${SRC_DIR}/Scripts/deployment/publish_manax_agent_stack.sh"
SSH_KEY="${MANAX_SSH_KEY:-$HOME/.ssh/id_rsa}"
SSH_OPTS="${MANAX_SSH_OPTS:--o PreferredAuthentications=publickey -o PubkeyAuthentication=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR}"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
TAR_LOCAL="$(dirname "$PROJECT_ROOT")/Manax.AgentStack.tar"
WEBUI_SECRET_LOCAL=""
API_KEYS_LOCAL=""
GOOGLE_AI_KEYS_LOCAL=""

fail() { echo "ERROR: $*" >&2; exit 1; }
quote() { printf '%q' "$1"; }
cleanup_local() {
  [[ -z "$WEBUI_SECRET_LOCAL" ]] || rm -f "$WEBUI_SECRET_LOCAL" 2>/dev/null || true
  [[ -z "$API_KEYS_LOCAL" ]] || rm -f "$API_KEYS_LOCAL" 2>/dev/null || true
  [[ -z "$GOOGLE_AI_KEYS_LOCAL" ]] || rm -f "$GOOGLE_AI_KEYS_LOCAL" 2>/dev/null || true
}
trap cleanup_local EXIT

validate_webui_password() {
  [[ -n "${MANAX_WEBUI_PASSWORD:-}" ]] || fail "Set MANAX_WEBUI_PASSWORD or edit redeploy-private.sh."
  [[ "$MANAX_WEBUI_PASSWORD" != *$'\n'* && "$MANAX_WEBUI_PASSWORD" != *$'\r'* ]] || fail "MANAX_WEBUI_PASSWORD must be single-line."
  (( ${#MANAX_WEBUI_PASSWORD} >= 16 )) || fail "MANAX_WEBUI_PASSWORD must contain at least 16 characters."
  case "${MANAX_WEBUI_PASSWORD,,}" in
    '<set-strong-webui-password>'|'change-me'|'change_me'|'changeme'|'replace-with-strong-password'|'change-me-before-public-exposure'|'password'|'admin'|'manax') fail "Replace unsafe MANAX_WEBUI_PASSWORD." ;;
  esac
}

validate_model_provider() {
  case "${MODEL_PROVIDER,,}" in
    openrouter|google_ai_studio|google|gemini|google-ai-studio|google_ai) ;;
    *) fail "MANAX_MODEL_PROVIDER must be openrouter or google_ai_studio." ;;
  esac
}

validate_google_ai_keys() {
  case "${MODEL_PROVIDER,,}" in
    google_ai_studio|google|gemini|google-ai-studio|google_ai) ;;
    *) return 0 ;;
  esac
  [[ -n "${MANAX_GOOGLE_AI_STUDIO_API_KEYS:-}" ]] || fail "Set MANAX_GOOGLE_AI_STUDIO_API_KEYS when MANAX_MODEL_PROVIDER=google_ai_studio."
  local count=0 entry lower
  while IFS= read -r entry; do
    entry="${entry//$'\r'/}"
    [[ -n "${entry//[[:space:]]/}" ]] || continue
    lower="${entry,,}"
    (( ${#entry} >= 16 )) || fail "Every MANAX_GOOGLE_AI_STUDIO_API_KEYS entry must contain at least 16 characters."
    case "$lower" in
      '<set-google-ai-studio-api-key>'|'change-me'|'changeme'|'password'|'admin'|'manax') fail "Replace unsafe MANAX_GOOGLE_AI_STUDIO_API_KEYS entry." ;;
    esac
    count=$((count + 1))
  done <<< "$(printf '%s\n' "$MANAX_GOOGLE_AI_STUDIO_API_KEYS" | tr ',;' '\n\n')"
  (( count > 0 )) || fail "MANAX_GOOGLE_AI_STUDIO_API_KEYS must contain at least one token."
}

validate_api_keys() {
  [[ -n "${MANAX_API_KEYS:-}" ]] || fail "Set MANAX_API_KEYS to one or more comma-, semicolon-, or newline-separated raw API keys or sha256: digests."
  local count=0 entry lower
  while IFS= read -r entry; do
    entry="${entry//$'\r'/}"
    [[ -n "${entry//[[:space:]]/}" ]] || continue
    lower="${entry,,}"
    (( ${#entry} >= 16 )) || fail "Every MANAX_API_KEYS entry must contain at least 16 characters."
    case "$lower" in
      '<set-api-key>'|'change-me'|'changeme'|'password'|'admin'|'manax') fail "Replace unsafe MANAX_API_KEYS entry." ;;
    esac
    count=$((count + 1))
  done <<< "$(printf '%s\n' "$MANAX_API_KEYS" | tr ',;' '\n\n')"
  (( count > 0 )) || fail "MANAX_API_KEYS must contain at least one token or digest."
}

[[ "$SERVER_HOST" != "<server-host-or-domain>" ]] || fail "Set MANAX_SERVER_HOST or edit redeploy-private.sh."
[[ "$SERVER_USER" != "<ssh-user>" ]] || fail "Set MANAX_SERVER_USER or edit redeploy-private.sh."
[[ "$AGENT_DOMAIN" != "<public-domain>" ]] || fail "Set MANAX_AGENT_DOMAIN or edit redeploy-private.sh."
validate_webui_password
validate_api_keys
validate_model_provider
validate_google_ai_keys
[[ -f "$SSH_KEY" ]] || fail "SSH key not found: $SSH_KEY"
[[ "$AGENT_DOMAIN" =~ ^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$ ]] || fail "MANAX_AGENT_DOMAIN must be a bare DNS hostname."
[[ "$SERVICE_USER" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || fail "MANAX_AGENT_SERVICE_USER must be a conservative Linux account name."

WEBUI_SECRET_LOCAL="$(mktemp)"
chmod 600 "$WEBUI_SECRET_LOCAL"
printf '%s\n' "$MANAX_WEBUI_PASSWORD" > "$WEBUI_SECRET_LOCAL"
API_KEYS_LOCAL="$(mktemp)"
chmod 600 "$API_KEYS_LOCAL"
printf '%s\n' "$MANAX_API_KEYS" > "$API_KEYS_LOCAL"
case "${MODEL_PROVIDER,,}" in
  google_ai_studio|google|gemini|google-ai-studio|google_ai)
    GOOGLE_AI_KEYS_LOCAL="$(mktemp)"
    chmod 600 "$GOOGLE_AI_KEYS_LOCAL"
    printf '%s\n' "$MANAX_GOOGLE_AI_STUDIO_API_KEYS" > "$GOOGLE_AI_KEYS_LOCAL"
    ;;
esac

remote_env="MANAX_AGENT_DOMAIN=$(quote "$AGENT_DOMAIN") MANAX_AGENT_SERVICE_USER=$(quote "$SERVICE_USER") MANAX_AGENT_SITE_ROOT=$(quote "$SITE_ROOT") MANAX_WEBUI_PASSWORD_SOURCE_FILE=$(quote "$WEBUI_SECRET_REMOTE") MANAX_API_KEYS_SOURCE_FILE=$(quote "$API_KEYS_REMOTE") MANAX_DEPLOY_SRC_DIR=$(quote "$SRC_DIR") MANAX_DEPLOY_RELEASE_DIR=$(quote "$RELEASE_DIR") MANAX_DEPLOY_FAILED_DIR=$(quote "$FAILED_DIR") MANAX_DEPLOY_PREVIOUS_DIR=$(quote "$PREVIOUS_DIR") MANAX_DEPLOY_TAR_REMOTE=$(quote "$TAR_REMOTE") MANAX_DEPLOY_WEBUI_SECRET_SOURCE_FILE=$(quote "$WEBUI_SECRET_REMOTE") MANAX_DEPLOY_API_KEYS_SOURCE_FILE=$(quote "$API_KEYS_REMOTE") MANAX_MODEL_PROVIDER=$(quote "$MODEL_PROVIDER") MANAX_DEFAULT_MODEL=$(quote "$DEFAULT_MODEL") MANAX_MODEL_BASE_URL=$(quote "$MODEL_BASE_URL") MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES=$(quote "$GATEWAY_MAX_REQUEST_BYTES") MANAX_LLM_GATEWAY_MAX_ATTEMPTS=$(quote "$GATEWAY_MAX_ATTEMPTS") MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS=$(quote "$GATEWAY_RETRY_BACKOFF_MS") MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS=$(quote "$GATEWAY_MAX_RETRY_AFTER_MS") MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE=$(quote "$GOOGLE_AI_KEYS_REMOTE") MANAX_DEPLOY_PUBLISH_SCRIPT=$(quote "$PUBLISH_SCRIPT")"

remote_script='set -Eeuo pipefail
rollback() {
  status=$?
  rm -f "$MANAX_DEPLOY_WEBUI_SECRET_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE" "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" "$MANAX_DEPLOY_TAR_REMOTE" 2>/dev/null || true
  if [ "$status" -ne 0 ]; then
    echo "ERROR: remote deployment failed; attempting source-tree rollback" >&2
    rm -rf "$MANAX_DEPLOY_FAILED_DIR" 2>/dev/null || true
    if [ -d "$MANAX_DEPLOY_SRC_DIR" ]; then mv "$MANAX_DEPLOY_SRC_DIR" "$MANAX_DEPLOY_FAILED_DIR" 2>/dev/null || true; fi
    if [ -d "$MANAX_DEPLOY_PREVIOUS_DIR" ]; then mv "$MANAX_DEPLOY_PREVIOUS_DIR" "$MANAX_DEPLOY_SRC_DIR" 2>/dev/null || true; echo "INFO: previous source tree restored" >&2; fi
  fi
  exit "$status"
}
trap rollback EXIT
chmod 600 "$MANAX_DEPLOY_WEBUI_SECRET_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE"
if [ -s "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" ]; then chmod 600 "$MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE"; export MANAX_GOOGLE_AI_STUDIO_API_KEYS_SOURCE_FILE="$MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE"; fi
rm -rf "$MANAX_DEPLOY_RELEASE_DIR"
mkdir -p "$MANAX_DEPLOY_RELEASE_DIR"
tar -xf "$MANAX_DEPLOY_TAR_REMOTE" -C "$MANAX_DEPLOY_RELEASE_DIR" --strip-components=1
rm -rf "$MANAX_DEPLOY_PREVIOUS_DIR"
if [ -d "$MANAX_DEPLOY_SRC_DIR" ]; then mv "$MANAX_DEPLOY_SRC_DIR" "$MANAX_DEPLOY_PREVIOUS_DIR"; fi
mv "$MANAX_DEPLOY_RELEASE_DIR" "$MANAX_DEPLOY_SRC_DIR"
chmod +x "$MANAX_DEPLOY_PUBLISH_SCRIPT"
"$MANAX_DEPLOY_PUBLISH_SCRIPT"
trap - EXIT
rm -f "$MANAX_DEPLOY_WEBUI_SECRET_SOURCE_FILE" "$MANAX_DEPLOY_API_KEYS_SOURCE_FILE" "${MANAX_DEPLOY_GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE:-}" "$MANAX_DEPLOY_TAR_REMOTE" 2>/dev/null || true
'

echo "[1/7] Creating source tarball."
rm -f "$TAR_LOCAL"
tar \
  --exclude='.git' \
  --exclude='bin' \
  --exclude='obj' \
  --exclude='dist' \
  --exclude='runtime' \
  --exclude='secrets' \
  --exclude='.cache' \
  --exclude='.data' \
  --exclude='.models' \
  --exclude='.gocache' \
  --exclude='.gomodcache' \
  --exclude='.env' \
  --exclude='.env.*' \
  --exclude='*.log' \
  --exclude='*.jsonl' \
  --exclude='*.tar' \
  --exclude='*.tar.gz' \
  --exclude='*.zip' \
  --exclude='coverage.out' \
  --exclude='*.prof' \
  --exclude='*-private.*' \
  --exclude='config/*-private.json' \
  -cf "$TAR_LOCAL" \
  -C "$(dirname "$PROJECT_ROOT")" "$(basename "$PROJECT_ROOT")"

echo "[2/7] Creating remote source directory."
ssh -i "$SSH_KEY" $SSH_OPTS "${SERVER_USER}@${SERVER_HOST}" "mkdir -p $(quote "$DEST_DIR")"

echo "[3/7] Uploading tarball."
scp -i "$SSH_KEY" $SSH_OPTS "$TAR_LOCAL" "${SERVER_USER}@${SERVER_HOST}:${TAR_REMOTE}"

echo "[4/7] Uploading WebUI password through a temporary secret file."
scp -i "$SSH_KEY" $SSH_OPTS "$WEBUI_SECRET_LOCAL" "${SERVER_USER}@${SERVER_HOST}:${WEBUI_SECRET_REMOTE}"

echo "[5/7] Uploading Manax API keys through a temporary secret file."
scp -i "$SSH_KEY" $SSH_OPTS "$API_KEYS_LOCAL" "${SERVER_USER}@${SERVER_HOST}:${API_KEYS_REMOTE}"

if [[ -n "$GOOGLE_AI_KEYS_LOCAL" ]]; then
  echo "[6/7] Uploading Google AI Studio API keys through a temporary secret file."
  scp -i "$SSH_KEY" $SSH_OPTS "$GOOGLE_AI_KEYS_LOCAL" "${SERVER_USER}@${SERVER_HOST}:${GOOGLE_AI_KEYS_REMOTE}"
else
  echo "[6/7] Google AI Studio API key upload skipped for MANAX_MODEL_PROVIDER=${MODEL_PROVIDER}."
fi

echo "[7/7] Extracting and publishing on server."
ssh -i "$SSH_KEY" $SSH_OPTS "${SERVER_USER}@${SERVER_HOST}" "${remote_env} bash -lc $(quote "$remote_script")"

echo "Deployment completed: https://${AGENT_DOMAIN}"
