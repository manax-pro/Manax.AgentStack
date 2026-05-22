#!/usr/bin/env bash
# Runs the MANAX Knowledge Graph protected-baseline gate and writes CI artifacts.
set -u -o pipefail

CONFIG_PATH="${MANAX_KG_BASELINE_CONFIG:-config/manax-agent-stack-private.json}"
BASELINE_ID="${MANAX_KG_BASELINE_ID:-}"
OVERRIDE_FILE="${MANAX_KG_BASELINE_OVERRIDE_FILE:-}"
FAIL_CHANGED_EVIDENCE="${MANAX_KG_BASELINE_FAIL_CHANGED_EVIDENCE:-0}"
LIMIT="${MANAX_KG_BASELINE_LIMIT:-120}"
WEBUI_BASE_URL="${MANAX_KG_BASELINE_WEBUI_URL:-}"
REPORT_DIR="${MANAX_KG_BASELINE_REPORT_DIR:-artifacts/kg-baseline-gate}"
BIN_PATH="${REPORT_DIR}/manax-agent-stack"
JSON_REPORT="${REPORT_DIR}/kg-baseline-gate.json"
JSONL_REPORT="${REPORT_DIR}/kg-baseline-gate.jsonl"
CSV_REPORT="${REPORT_DIR}/kg-baseline-gate.csv"
SARIF_REPORT="${REPORT_DIR}/kg-baseline-gate.sarif"
ANNOTATIONS_REPORT="${REPORT_DIR}/kg-baseline-gate.github-annotations.txt"
OVERRIDE_TEMPLATE_REPORT="${REPORT_DIR}/kg-baseline-gate.override-template.json"
OVERRIDE_REVIEW_REPORT="${REPORT_DIR}/kg-baseline-gate.override-review.json"
REVIEWED_OVERRIDE_REPORT="${REPORT_DIR}/kg-baseline-gate.reviewed-override.json"
SUMMARY_REPORT="${REPORT_DIR}/kg-baseline-gate.summary.md"

mkdir -p "${REPORT_DIR}"

if [[ ! -f "${CONFIG_PATH}" ]]; then
  cat > "${SUMMARY_REPORT}" <<SUMMARY
# KG protected baseline gate

Result: failed before gate execution.

The configured stack config does not exist: \`${CONFIG_PATH}\`.
Create a CI-safe private config or set \`MANAX_KG_BASELINE_CONFIG\` to a checked-in/test fixture config whose people-memory and graph workspaces contain a protected replay baseline.
SUMMARY
  echo "ERROR: stack config not found: ${CONFIG_PATH}" >&2
  exit 1
fi

if [[ -n "${OVERRIDE_FILE}" && ! -f "${OVERRIDE_FILE}" ]]; then
  echo "INFO: accepted-drift override file is not present: ${OVERRIDE_FILE}" >&2
  OVERRIDE_FILE=""
fi

echo "INFO: building manax-agent-stack for KG protected baseline gate" >&2
go build -o "${BIN_PATH}" ./cmd/manax-agent-stack

base_args=(kg-baseline-gate --config "${CONFIG_PATH}" --limit "${LIMIT}")
if [[ -n "${WEBUI_BASE_URL}" ]]; then
  base_args+=(--webui-base-url "${WEBUI_BASE_URL}")
fi
if [[ -n "${BASELINE_ID}" ]]; then
  base_args+=(--baseline-id "${BASELINE_ID}")
fi
if [[ -n "${OVERRIDE_FILE}" ]]; then
  base_args+=(--override-file "${OVERRIDE_FILE}")
fi
if [[ "${FAIL_CHANGED_EVIDENCE}" == "1" || "${FAIL_CHANGED_EVIDENCE}" == "true" ]]; then
  base_args+=(--fail-changed-evidence)
fi

if [[ -n "${OVERRIDE_FILE}" ]]; then
  echo "INFO: reviewing accepted-drift override before running KG gate" >&2
  review_args=(kg-baseline-override-review --config "${CONFIG_PATH}" --limit "${LIMIT}" --override-file "${OVERRIDE_FILE}")
  if [[ -n "${WEBUI_BASE_URL}" ]]; then
    review_args+=(--webui-base-url "${WEBUI_BASE_URL}")
  fi
  if [[ -n "${BASELINE_ID}" ]]; then
    review_args+=(--baseline-id "${BASELINE_ID}")
  fi
  if [[ "${FAIL_CHANGED_EVIDENCE}" == "1" || "${FAIL_CHANGED_EVIDENCE}" == "true" ]]; then
    review_args+=(--fail-changed-evidence)
  fi
  "${BIN_PATH}" "${review_args[@]}" --format json --out "${OVERRIDE_REVIEW_REPORT}"
  "${BIN_PATH}" "${review_args[@]}" --format reviewed-override --out "${REVIEWED_OVERRIDE_REPORT}"
  OVERRIDE_FILE="${REVIEWED_OVERRIDE_REPORT}"
  base_args=(kg-baseline-gate --config "${CONFIG_PATH}" --limit "${LIMIT}")
  if [[ -n "${WEBUI_BASE_URL}" ]]; then
    base_args+=(--webui-base-url "${WEBUI_BASE_URL}")
  fi
  if [[ -n "${BASELINE_ID}" ]]; then
    base_args+=(--baseline-id "${BASELINE_ID}")
  fi
  base_args+=(--override-file "${OVERRIDE_FILE}")
  if [[ "${FAIL_CHANGED_EVIDENCE}" == "1" || "${FAIL_CHANGED_EVIDENCE}" == "true" ]]; then
    base_args+=(--fail-changed-evidence)
  fi
fi

json_status=0
"${BIN_PATH}" "${base_args[@]}" --format json --out "${JSON_REPORT}" || json_status=$?
jsonl_status=0
"${BIN_PATH}" "${base_args[@]}" --format jsonl --out "${JSONL_REPORT}" || jsonl_status=$?
csv_status=0
"${BIN_PATH}" "${base_args[@]}" --format csv --out "${CSV_REPORT}" || csv_status=$?
sarif_status=0
"${BIN_PATH}" "${base_args[@]}" --format sarif --out "${SARIF_REPORT}" || sarif_status=$?
annotations_status=0
"${BIN_PATH}" "${base_args[@]}" --format github-annotations --out "${ANNOTATIONS_REPORT}" || annotations_status=$?
summary_status=0
"${BIN_PATH}" "${base_args[@]}" --format github-step-summary --out "${SUMMARY_REPORT}" || summary_status=$?
override_template_status=0
"${BIN_PATH}" "${base_args[@]}" --format override-template --out "${OVERRIDE_TEMPLATE_REPORT}" || override_template_status=$?
if [[ -f "${ANNOTATIONS_REPORT}" ]]; then
  cat "${ANNOTATIONS_REPORT}"
fi
if [[ -n "${GITHUB_STEP_SUMMARY:-}" && -f "${SUMMARY_REPORT}" ]]; then
  cat "${SUMMARY_REPORT}" >> "${GITHUB_STEP_SUMMARY}"
fi

if [[ ${json_status} -ne 0 ]]; then
  exit "${json_status}"
fi
if [[ ${jsonl_status} -ne 0 ]]; then
  exit "${jsonl_status}"
fi
if [[ ${csv_status} -ne 0 ]]; then
  exit "${csv_status}"
fi
if [[ ${sarif_status} -ne 0 ]]; then
  exit "${sarif_status}"
fi
if [[ ${annotations_status} -ne 0 ]]; then
  exit "${annotations_status}"
fi
if [[ ${summary_status} -ne 0 ]]; then
  exit "${summary_status}"
fi
exit "${override_template_status}"
