#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

echo "== locale parity =="
node scripts/validate_locales.js
echo "== UI tests =="
node --experimental-strip-types --test ui/tests/*.test.mjs
echo "== offline verifier tests =="
# Node 22.12 requires the flag to import node:sqlite.
node --experimental-sqlite --test scripts/*_test.mjs

# Go embeds ui/dist. The bundle builder already runs the full UI build.
case "${1:-}" in
  "") npm --prefix ui run build ;;
  --bundle) ./build_macos_app.sh ;;
  *) echo "Usage: scripts/quality_gate.sh [--bundle]" >&2; exit 2 ;;
esac

echo "== go vet =="
go vet ./...
echo "== go test =="
go test ./...
echo "quality gates passed"
