#!/usr/bin/env bash
# File: Scripts/deployment/publish_manax_agent_stack.sh
# Purpose: build, install, validate, and restart the MANAX agent stack on Ubuntu 24.04.
set -Eeuo pipefail

readonly AGENT_DOMAIN="${MANAX_AGENT_DOMAIN:-agent.manax.pro}"
readonly SERVICE_USER="${MANAX_AGENT_SERVICE_USER:-manax_agent}"
readonly SITE_ROOT="${MANAX_AGENT_SITE_ROOT:-/home/${SERVICE_USER}/htdocs/${AGENT_DOMAIN}}"
readonly SRC_ROOT="${MANAX_AGENT_SRC_ROOT:-${SITE_ROOT}/src/Manax.AgentStack}"
readonly APP_ROOT="${MANAX_AGENT_APP_ROOT:-${SITE_ROOT}/app}"
readonly BINARY_PATH="${APP_ROOT}/manax-agent-stack"
readonly BINARY_STAGE="${APP_ROOT}/manax-agent-stack.next.$$"
readonly BINARY_PREVIOUS="${APP_ROOT}/manax-agent-stack.previous"
readonly PM2_CONFIG_PATH="${APP_ROOT}/production.config.js"
readonly PM2_CONFIG_STAGE="${APP_ROOT}/production.config.js.next.$$"
readonly PM2_CONFIG_PREVIOUS="${APP_ROOT}/production.config.js.previous"
readonly CONFIG_PATH="${MANAX_AGENT_CONFIG:-${SRC_ROOT}/config/manax-agent-stack-private.json}"
readonly PASSWORD_FILE="${MANAX_WEBUI_PASSWORD_FILE:-${SITE_ROOT}/secrets/webui-password}"
readonly PASSWORD_SOURCE_FILE="${MANAX_WEBUI_PASSWORD_SOURCE_FILE:-}"
readonly API_KEYS_FILE="${MANAX_API_KEYS_FILE:-${SITE_ROOT}/secrets/api-keys}"
readonly GOOGLE_AI_STUDIO_KEYS_FILE="${MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE:-${SITE_ROOT}/secrets/google-ai-studio-api-keys}"
readonly ENV_FILE="${MANAX_ENV_FILE:-${SITE_ROOT}/.env}"
readonly API_KEYS_SOURCE_FILE="${MANAX_API_KEYS_SOURCE_FILE:-}"
readonly GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE="${MANAX_GOOGLE_AI_STUDIO_API_KEYS_SOURCE_FILE:-}"
readonly PM2_SERVICE_NAME="${MANAX_AGENT_PM2_NAME:-manax-agent-stack}"
readonly GO_VERSION="${MANAX_GO_VERSION:-1.22.12}"
readonly GO_SHA256="${MANAX_GO_SHA256:-}"
readonly WEBUI_PORT="${MANAX_WEBUI_PORT:-8787}"
readonly GBRAIN_PORT="${MANAX_GBRAIN_PORT:-8788}"
readonly AUDIT_UPSTREAM_PORT="${MANAX_AUDIT_UPSTREAM_PORT:-18787}"
readonly MODEL_PROVIDER="${MANAX_MODEL_PROVIDER:-google_ai_studio}"
readonly DEFAULT_MODEL="${MANAX_DEFAULT_MODEL:-}"
readonly MODEL_BASE_URL="${MANAX_MODEL_BASE_URL:-}"
readonly GATEWAY_MAX_REQUEST_BYTES="${MANAX_LLM_GATEWAY_MAX_REQUEST_BYTES:-}"
readonly GATEWAY_MAX_ATTEMPTS="${MANAX_LLM_GATEWAY_MAX_ATTEMPTS:-}"
readonly GATEWAY_RETRY_BACKOFF_MS="${MANAX_LLM_GATEWAY_RETRY_BACKOFF_MS:-}"
readonly GATEWAY_MAX_RETRY_AFTER_MS="${MANAX_LLM_GATEWAY_MAX_RETRY_AFTER_MS:-}"
readonly HEALTH_TIMEOUT_SECONDS="${MANAX_HEALTH_TIMEOUT_SECONDS:-120}"
readonly SKIP_GO_TESTS="${MANAX_SKIP_GO_TESTS:-0}"
WEBUI_PASSWORD_VALUE=""
API_KEYS_VALUE=""
GOOGLE_AI_STUDIO_KEYS_VALUE=""
APP_RELEASE_ACTIVATED=0

fail() { echo "ERROR: $*" >&2; exit 1; }
log() { echo "[INFO] $*"; }
require_cmd() { command -v "$1" >/dev/null 2>&1 || fail "Command not found: $1"; }
service_home() { getent passwd "$SERVICE_USER" | cut -d: -f6; }

cleanup_publish() {
  local status=$?
  rm -f "$BINARY_STAGE" "$PM2_CONFIG_STAGE" 2>/dev/null || true
  if [[ "$status" -ne 0 && "$APP_RELEASE_ACTIVATED" == "1" ]]; then
    echo "ERROR: publish failed after app activation; restoring previous binary/config when available" >&2
    if [[ -f "$BINARY_PREVIOUS" ]]; then mv -f "$BINARY_PREVIOUS" "$BINARY_PATH" 2>/dev/null || true; chmod 755 "$BINARY_PATH" 2>/dev/null || true; fi
    if [[ -f "$PM2_CONFIG_PREVIOUS" ]]; then mv -f "$PM2_CONFIG_PREVIOUS" "$PM2_CONFIG_PATH" 2>/dev/null || true; fi
  fi
  exit "$status"
}
trap cleanup_publish EXIT

validate_api_key_material() {
  local count=0 entry lower
  while IFS= read -r entry; do
    entry="${entry//$'\r'/}"
    [[ -n "${entry//[[:space:]]/}" ]] || continue
    lower="${entry,,}"
    (( ${#entry} >= 16 )) || fail "Every Manax API key or sha256 digest entry must contain at least 16 characters."
    case "$lower" in
      '<set-api-key>'|'change-me'|'changeme'|'password'|'admin'|'manax') fail "Replace placeholder or unsafe Manax API key material." ;;
    esac
    count=$((count + 1))
  done <<< "$(printf '%s\n' "$1" | tr ',;' '\n\n')"
  (( count > 0 )) || fail "At least one Manax API key or sha256 digest is required."
}

ensure_secret_inputs() {
  if [[ -n "${MANAX_WEBUI_PASSWORD:-}" ]]; then
    WEBUI_PASSWORD_VALUE="$MANAX_WEBUI_PASSWORD"
  elif [[ -n "$PASSWORD_SOURCE_FILE" ]]; then
    [[ -f "$PASSWORD_SOURCE_FILE" ]] || fail "MANAX_WEBUI_PASSWORD_SOURCE_FILE does not exist: $PASSWORD_SOURCE_FILE"
    WEBUI_PASSWORD_VALUE="$(<"$PASSWORD_SOURCE_FILE")"
  else
    fail "MANAX_WEBUI_PASSWORD or MANAX_WEBUI_PASSWORD_SOURCE_FILE is required for a publicly exposed WebUI deployment."
  fi
  [[ "$WEBUI_PASSWORD_VALUE" != *$'\n'* && "$WEBUI_PASSWORD_VALUE" != *$'\r'* ]] || fail "WebUI password must be a single-line secret."
  (( ${#WEBUI_PASSWORD_VALUE} >= 16 )) || fail "WebUI password must contain at least 16 characters."
  case "${WEBUI_PASSWORD_VALUE,,}" in
    '<set-strong-webui-password>'|'change-me'|'change_me'|'changeme'|'replace-with-strong-password'|'change-me-before-public-exposure'|'password'|'admin'|'manax') fail "Replace the placeholder or unsafe WebUI password before deployment." ;;
  esac

  if [[ -n "${MANAX_API_KEYS:-}" ]]; then
    API_KEYS_VALUE="$MANAX_API_KEYS"
  elif [[ -n "$API_KEYS_SOURCE_FILE" ]]; then
    [[ -f "$API_KEYS_SOURCE_FILE" ]] || fail "MANAX_API_KEYS_SOURCE_FILE does not exist: $API_KEYS_SOURCE_FILE"
    API_KEYS_VALUE="$(<"$API_KEYS_SOURCE_FILE")"
  else
    fail "MANAX_API_KEYS or MANAX_API_KEYS_SOURCE_FILE is required for the Manax auth gateway."
  fi
  validate_api_key_material "$API_KEYS_VALUE"

  if [[ "${MODEL_PROVIDER,,}" == "google_ai_studio" || "${MODEL_PROVIDER,,}" == "google" || "${MODEL_PROVIDER,,}" == "gemini" ]]; then
    if [[ -n "${MANAX_GOOGLE_AI_STUDIO_API_KEYS:-}" ]]; then
      GOOGLE_AI_STUDIO_KEYS_VALUE="$MANAX_GOOGLE_AI_STUDIO_API_KEYS"
    elif [[ -n "$GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE" ]]; then
      [[ -f "$GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE" ]] || fail "MANAX_GOOGLE_AI_STUDIO_API_KEYS_SOURCE_FILE does not exist: $GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE"
      GOOGLE_AI_STUDIO_KEYS_VALUE="$(<"$GOOGLE_AI_STUDIO_KEYS_SOURCE_FILE")"
    else
      fail "MANAX_GOOGLE_AI_STUDIO_API_KEYS or MANAX_GOOGLE_AI_STUDIO_API_KEYS_SOURCE_FILE is required when MANAX_MODEL_PROVIDER=google_ai_studio."
    fi
    validate_api_key_material "$GOOGLE_AI_STUDIO_KEYS_VALUE"
  fi
}

ensure_safe_identifiers() {
  [[ "$AGENT_DOMAIN" =~ ^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$ ]] || fail "MANAX_AGENT_DOMAIN must be a bare DNS hostname."
  [[ "$SERVICE_USER" =~ ^[a-z_][a-z0-9_-]{0,31}$ ]] || fail "MANAX_AGENT_SERVICE_USER must be a conservative Linux account name."
}

ensure_service_user() { if ! id -u "$SERVICE_USER" >/dev/null 2>&1; then useradd --create-home --shell /bin/bash "$SERVICE_USER"; fi; }

ensure_go() {
  if command -v go >/dev/null 2>&1; then log "Go already exists: $(go version)"; return; fi
  require_cmd curl
  local arch archive tmp
  arch="$(uname -m)"
  case "$arch" in x86_64|amd64) archive="go${GO_VERSION}.linux-amd64.tar.gz" ;; aarch64|arm64) archive="go${GO_VERSION}.linux-arm64.tar.gz" ;; *) fail "Unsupported CPU architecture for automatic Go install: $arch" ;; esac
  tmp="/tmp/${archive}"
  log "Installing Go ${GO_VERSION}"
  curl --fail --show-error --silent --location "https://go.dev/dl/${archive}" -o "$tmp"
  if [[ -n "$GO_SHA256" ]]; then require_cmd sha256sum; printf '%s  %s\n' "$GO_SHA256" "$tmp" | sha256sum -c -; else log "MANAX_GO_SHA256 is not set; skipping optional Go tarball checksum verification."; fi
  rm -rf /usr/local/go
  tar -C /usr/local -xzf "$tmp"
  ln -sf /usr/local/go/bin/go /usr/local/bin/go
}

ensure_pm2() {
  local home npm_prefix pm2_bin
  if ! command -v npm >/dev/null 2>&1 || ! command -v node >/dev/null 2>&1; then apt-get update; DEBIAN_FRONTEND=noninteractive apt-get install -y nodejs npm; fi
  home="$(service_home)"
  npm_prefix="${home}/.npm-global"
  pm2_bin="${npm_prefix}/bin/pm2"
  if [[ ! -x "$pm2_bin" ]]; then
    log "Installing PM2 under ${SERVICE_USER}"
    sudo -H -u "$SERVICE_USER" bash -lc "set -euo pipefail; mkdir -p '$npm_prefix'; npm config set prefix '$npm_prefix'; npm install -g pm2"
  fi
  sudo -H -u "$SERVICE_USER" bash -lc "grep -q '.npm-global/bin' ~/.profile 2>/dev/null || printf '\nexport PATH=\"\$HOME/.npm-global/bin:\$PATH\"\n' >> ~/.profile"
}

build_app() {
  require_cmd go
  mkdir -p "$APP_ROOT"
  cd "$SRC_ROOT"
  if [[ "$SKIP_GO_TESTS" != "1" ]]; then log "Running Go tests before publishing"; go test ./...; fi
  log "Building staged manax-agent-stack binary"
  rm -f "$BINARY_STAGE" "$PM2_CONFIG_STAGE"
  go build -trimpath -ldflags='-s -w' -o "$BINARY_STAGE" ./cmd/manax-agent-stack
  chmod 755 "$BINARY_STAGE"
  cp -f "${SRC_ROOT}/production.config.js" "$PM2_CONFIG_STAGE"
}

activate_app_release() {
  log "Activating staged application binary"
  rm -f "$BINARY_PREVIOUS" "$PM2_CONFIG_PREVIOUS"
  if [[ -f "$BINARY_PATH" ]]; then mv -f "$BINARY_PATH" "$BINARY_PREVIOUS"; fi
  if [[ -f "$PM2_CONFIG_PATH" ]]; then mv -f "$PM2_CONFIG_PATH" "$PM2_CONFIG_PREVIOUS"; fi
  mv -f "$BINARY_STAGE" "$BINARY_PATH"
  mv -f "$PM2_CONFIG_STAGE" "$PM2_CONFIG_PATH"
  chmod 755 "$BINARY_PATH"
  APP_RELEASE_ACTIVATED=1
}

write_runtime_config() {
  local config_dir home
  config_dir="$(dirname "$CONFIG_PATH")"
  home="$(service_home)"
  mkdir -p "$config_dir"
  local model_args=()
  if [[ -n "$MODEL_PROVIDER" ]]; then model_args+=(--model-provider "$MODEL_PROVIDER"); fi
  if [[ -n "$DEFAULT_MODEL" ]]; then model_args+=(--default-model "$DEFAULT_MODEL"); fi
  if [[ -n "$MODEL_BASE_URL" ]]; then model_args+=(--model-base-url "$MODEL_BASE_URL"); fi
  if [[ -n "$GATEWAY_MAX_REQUEST_BYTES" ]]; then model_args+=(--gateway-max-request-bytes "$GATEWAY_MAX_REQUEST_BYTES"); fi
  if [[ -n "$GATEWAY_MAX_ATTEMPTS" ]]; then model_args+=(--gateway-max-attempts "$GATEWAY_MAX_ATTEMPTS"); fi
  if [[ -n "$GATEWAY_RETRY_BACKOFF_MS" ]]; then model_args+=(--gateway-retry-backoff-ms "$GATEWAY_RETRY_BACKOFF_MS"); fi
  if [[ -n "$GATEWAY_MAX_RETRY_AFTER_MS" ]]; then model_args+=(--gateway-max-retry-after-ms "$GATEWAY_MAX_RETRY_AFTER_MS"); fi
  "$BINARY_STAGE" init-config --overwrite --config "$CONFIG_PATH" --domain "$AGENT_DOMAIN" --service-user "$SERVICE_USER" --site-root "$SITE_ROOT" --hermes-home "${home}/.hermes" --workspace-dir "${home}/workspace" --webui-port "$WEBUI_PORT" --gbrain-port "$GBRAIN_PORT" --audit-upstream-port "$AUDIT_UPSTREAM_PORT" "${model_args[@]}"
  chmod 600 "$CONFIG_PATH"
  chown "$SERVICE_USER:$SERVICE_USER" "$CONFIG_PATH"
}

write_secret_file() {
  local value="$1" path="$2" label="$3" dir tmp
  dir="$(dirname "$path")"
  install -d -m 700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$dir"
  tmp="$(mktemp "${dir}/.${label}.XXXXXX")"
  chmod 600 "$tmp"
  if ! printf '%s\n' "$value" > "$tmp"; then rm -f "$tmp"; fail "Failed to write temporary ${label} file."; fi
  chown "$SERVICE_USER:$SERVICE_USER" "$tmp"
  chmod 600 "$tmp"
  mv -f "$tmp" "$path"
}

write_env_file() {
  local dir tmp
  dir="$(dirname "$ENV_FILE")"
  install -d -m 755 -o "$SERVICE_USER" -g "$SERVICE_USER" "$dir"
  tmp="$(mktemp "${dir}/.manax-env.XXXXXX")"
  chmod 600 "$tmp"
  {
    printf 'MANAX_WEBUI_PASSWORD_FILE=%s\n' "$PASSWORD_FILE"
    printf 'MANAX_API_KEYS_FILE=%s\n' "$API_KEYS_FILE"
  } > "$tmp"
  chown "$SERVICE_USER:$SERVICE_USER" "$tmp"
  chmod 600 "$tmp"
  mv -f "$tmp" "$ENV_FILE"
}

run_application_install() {
  log "Running dependency installation through the Go application"
  MANAX_WEBUI_PASSWORD_FILE="$PASSWORD_FILE" MANAX_API_KEYS_FILE="$API_KEYS_FILE" MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE="$GOOGLE_AI_STUDIO_KEYS_FILE" "$BINARY_STAGE" install --system --config "$CONFIG_PATH"
}

start_pm2() {
  local home npm_prefix pm2_bin app_root_q pm2_bin_q
  home="$(service_home)"
  npm_prefix="${home}/.npm-global"
  pm2_bin="${npm_prefix}/bin/pm2"
  [[ -x "$pm2_bin" ]] || fail "PM2 is missing: $pm2_bin"
  install -d -m 755 -o "$SERVICE_USER" -g "$SERVICE_USER" "$APP_ROOT" "$SITE_ROOT" "$home/.hermes" "$home/workspace"
  install -d -m 700 -o "$SERVICE_USER" -g "$SERVICE_USER" "$(dirname "$PASSWORD_FILE")" "$(dirname "$API_KEYS_FILE")" "$(dirname "$GOOGLE_AI_STUDIO_KEYS_FILE")"
  chown "$SERVICE_USER:$SERVICE_USER" "$BINARY_PATH" "$PM2_CONFIG_PATH" "$CONFIG_PATH" "$PASSWORD_FILE" "$API_KEYS_FILE" "$GOOGLE_AI_STUDIO_KEYS_FILE" "$ENV_FILE" 2>/dev/null || true
  printf -v app_root_q '%q' "$APP_ROOT"
  printf -v pm2_bin_q '%q' "$pm2_bin"
  log "Starting ${PM2_SERVICE_NAME} through PM2"
  sudo -H -u "$SERVICE_USER" env "PATH=${npm_prefix}/bin:/usr/local/go/bin:/usr/local/bin:${PATH}" "MANAX_AGENT_SITE_ROOT=${SITE_ROOT}" "MANAX_AGENT_CONFIG=${CONFIG_PATH}" "MANAX_WEBUI_PASSWORD_FILE=${PASSWORD_FILE}" "MANAX_API_KEYS_FILE=${API_KEYS_FILE}" "MANAX_GOOGLE_AI_STUDIO_API_KEYS_FILE=${GOOGLE_AI_STUDIO_KEYS_FILE}" "MANAX_ENV_FILE=${ENV_FILE}" bash -lc "set -euo pipefail; cd ${app_root_q}; ${pm2_bin_q} startOrReload production.config.js --env production --update-env; ${pm2_bin_q} save"
  env PATH="${npm_prefix}/bin:${PATH}" "$pm2_bin" startup systemd -u "$SERVICE_USER" --hp "$home" >/dev/null 2>&1 || true
  systemctl enable "pm2-${SERVICE_USER}" >/dev/null 2>&1 || true
}

wait_for_webui_health() {
  local deadline url
  url="http://127.0.0.1:${WEBUI_PORT}/health"
  deadline=$((SECONDS + HEALTH_TIMEOUT_SECONDS))
  log "Waiting for WebUI health endpoint: ${url}"
  while (( SECONDS < deadline )); do
    if curl --fail --silent --show-error --max-time 3 "$url" >/dev/null 2>&1; then log "WebUI health check passed: ${url}"; return 0; fi
    sleep 2
  done
  fail "WebUI did not become healthy within ${HEALTH_TIMEOUT_SECONDS}s. Check PM2 logs for ${PM2_SERVICE_NAME}."
}

main() {
  [[ "$(id -u)" == "0" ]] || fail "Run this script as root or through sudo."
  ensure_secret_inputs
  ensure_safe_identifiers
  ensure_service_user
  install -d -m 755 -o "$SERVICE_USER" -g "$SERVICE_USER" "$SITE_ROOT" "$APP_ROOT"
  apt-get update
  DEBIAN_FRONTEND=noninteractive apt-get install -y ca-certificates curl coreutils git tar nodejs npm sudo
  ensure_go
  ensure_pm2
  build_app
  write_runtime_config
  write_secret_file "$WEBUI_PASSWORD_VALUE" "$PASSWORD_FILE" "webui-password"
  write_secret_file "$API_KEYS_VALUE" "$API_KEYS_FILE" "api-keys"
  if [[ -n "$GOOGLE_AI_STUDIO_KEYS_VALUE" ]]; then write_secret_file "$GOOGLE_AI_STUDIO_KEYS_VALUE" "$GOOGLE_AI_STUDIO_KEYS_FILE" "google-ai-studio-api-keys"; fi
  write_env_file
  run_application_install
  activate_app_release
  start_pm2
  wait_for_webui_health
  log "Deployment completed: https://${AGENT_DOMAIN} -> http://127.0.0.1:${WEBUI_PORT}"
}

main "$@"
