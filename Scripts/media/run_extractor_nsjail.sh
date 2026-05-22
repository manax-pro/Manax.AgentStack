#!/usr/bin/env bash
# Runs a deployment-owned extractor through nsjail. Mount policy must be reviewed per deployment.
# Usage: run_extractor_nsjail.sh --memory-mb 1024 --timeout-seconds 120 -- command arg...
set -euo pipefail
MEMORY_MB=1024
TIMEOUT_SECONDS=120
while [[ $# -gt 0 ]]; do
  case "$1" in
    --memory-mb) MEMORY_MB="${2:?}"; shift 2 ;;
    --timeout-seconds) TIMEOUT_SECONDS="${2:?}"; shift 2 ;;
    --cpu-seconds) shift 2 ;;
    --) shift; break ;;
    *) break ;;
  esac
done
if [[ $# -eq 0 ]]; then
  echo '{"text":"","findings":["missing extractor command"]}' >&2
  exit 64
fi
exec nsjail --quiet --mode o --time_limit "$TIMEOUT_SECONDS" --rlimit_as "$MEMORY_MB" --rlimit_nproc 128 --disable_proc --keep_env -- "$@"
