#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

config_path="${MANAX_CONFIG_PATH:-config/manax-agent-stack.example.json}"
out_dir="${MANAX_QUALITY_ARTIFACT_DIR:-artifacts}"
artifact_path="$out_dir/manax-quality-report.jsonl"
signature_path="${MANAX_QUALITY_SIGNATURE_PATH:-$artifact_path.sig.json}"
mkdir -p "$out_dir"

printf '==> go build ./cmd/manax-agent-stack\n'
go build ./cmd/manax-agent-stack

if [ -n "${MANAX_QUALITY_ED25519_PRIVATE_KEY:-}" ]; then
  printf '==> quality-export %s with Ed25519 detached signature %s\n' "$artifact_path" "$signature_path"
  ./manax-agent-stack quality-export --config "$config_path" --format jsonl --out "$artifact_path" --signature-out "$signature_path" --signature-algorithm ed25519 --signing-key-env MANAX_QUALITY_ED25519_PRIVATE_KEY
elif [ -n "${MANAX_QUALITY_SIGNING_KEY:-}" ]; then
  printf '==> quality-export %s with HMAC detached signature %s\n' "$artifact_path" "$signature_path"
  ./manax-agent-stack quality-export --config "$config_path" --format jsonl --out "$artifact_path" --signature-out "$signature_path" --signature-algorithm hmac-sha256 --signing-key-env MANAX_QUALITY_SIGNING_KEY
else
  printf '==> quality-export %s without detached signature; set MANAX_QUALITY_ED25519_PRIVATE_KEY or MANAX_QUALITY_SIGNING_KEY to sign\n' "$artifact_path"
  ./manax-agent-stack quality-export --config "$config_path" --format jsonl --out "$artifact_path"
fi
