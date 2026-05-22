#!/usr/bin/env bash
# Runs a deployment-owned extractor under a transient systemd scope.
# Usage: run_extractor_systemd.sh --cpu-seconds 120 --memory-mb 1024 --timeout-seconds 120 -- command arg...
set -euo pipefail
CPU_SECONDS=120
MEMORY_MB=1024
TIMEOUT_SECONDS=120
while [[ $# -gt 0 ]]; do
  case "$1" in
    --cpu-seconds) CPU_SECONDS="${2:?}"; shift 2 ;;
    --memory-mb) MEMORY_MB="${2:?}"; shift 2 ;;
    --timeout-seconds) TIMEOUT_SECONDS="${2:?}"; shift 2 ;;
    --) shift; break ;;
    *) break ;;
  esac
done
if [[ $# -eq 0 ]]; then
  echo '{"text":"","findings":["missing extractor command"]}' >&2
  exit 64
fi
exec systemd-run --quiet --wait --collect --same-dir --pipe \
  -p "CPUQuota=100%" \
  -p "MemoryMax=${MEMORY_MB}M" \
  -p "RuntimeMaxSec=${TIMEOUT_SECONDS}" \
  -p "TasksMax=128" \
  -p "NoNewPrivileges=yes" \
  -p "PrivateTmp=yes" \
  -- "$@"
