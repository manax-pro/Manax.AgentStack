#!/usr/bin/env bash
# Runs a deployment-owned extractor through Firejail with a small filesystem and resource sandbox.
# Usage: run_extractor_firejail.sh --memory-mb 1024 --timeout-seconds 120 -- command arg...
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
exec timeout "${TIMEOUT_SECONDS}s" firejail --quiet --private-tmp --nonewprivs --caps.drop=all --rlimit-nproc=128 --rlimit-as="$((MEMORY_MB * 1024 * 1024))" -- "$@"
