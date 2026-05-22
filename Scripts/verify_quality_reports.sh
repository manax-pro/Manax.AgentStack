#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

artifact_path="${MANAX_QUALITY_ARTIFACT_PATH:-artifacts/manax-quality-report.jsonl}"
signature_path="${MANAX_QUALITY_SIGNATURE_PATH:-$artifact_path.sig.json}"
public_key_path="${MANAX_QUALITY_PUBLIC_KEY_PATH:-artifacts/manax-quality-ed25519.public}"
trust_roots_path="${MANAX_QUALITY_TRUST_ROOTS_PATH:-}"

printf '==> go build ./cmd/manax-agent-stack\n'
go build ./cmd/manax-agent-stack

args=(quality-verify --artifact "$artifact_path" --signature "$signature_path")
if [ -n "$trust_roots_path" ]; then
  args+=(--trust-roots "$trust_roots_path" --require-trusted-root)
elif [ -f "$public_key_path" ]; then
  args+=(--public-key "$public_key_path")
fi

printf '==> %s\n' "./manax-agent-stack ${args[*]}"
./manax-agent-stack "${args[@]}"
