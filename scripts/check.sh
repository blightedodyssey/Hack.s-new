#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

if [[ "$(id -u)" -eq 0 ]]; then
  echo "error: do not run scripts/check.sh as root (uid 0)." >&2
  echo "On Linux, root has CAP_SYS_PTRACE, which masks /proc/<pid>/environ permission checks tested by internal/procs." >&2
  exit 1
fi

echo "==> go vet ./..."
go vet ./...

echo "==> betterleaks"
if command -v betterleaks >/dev/null 2>&1; then
  unset BETTERLEAKS_VALIDATE BETTERLEAKS_ANALYZE
  betterleaks git --config "$ROOT/.betterleaks.toml" \
    --revision=HEAD --include=merges,commit-messages \
    --git-max-blob-mib=100 --no-allow-signatures --redact --no-banner .
  betterleaks fs --config "$ROOT/.betterleaks.toml" \
    --no-allow-signatures --redact --no-banner .
else
  echo "WARNING: betterleaks not found on PATH; secret scan was skipped." >&2
  echo "Install betterleaks v2.0.3 to run the .betterleaks.toml scan locally, or set REQUIRE_BETTERLEAKS=1 to fail when missing." >&2
  if [[ "${REQUIRE_BETTERLEAKS:-0}" == "1" ]]; then
    exit 1
  fi
fi

echo "==> go test -count=1 ./..."
go test -count=1 ./...
