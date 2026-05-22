#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

packages="$(go list ./...)"
while IFS= read -r package; do
  [ -n "$package" ] || continue
  printf '==> go test %s\n' "$package"
  go test -timeout 180s "$package"
done <<< "$packages"

printf '==> go build ./cmd/manax-agent-stack\n'
go build ./cmd/manax-agent-stack
