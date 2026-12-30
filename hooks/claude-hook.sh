#!/usr/bin/env bash
# Pipe a Claude Code hook JSON payload from stdin directly into Agents View.
set -euo pipefail

AGENTS_VIEW_URL="${AGENTS_VIEW_URL:-http://127.0.0.1:7788}"

curl -sS --max-time 1 \
  -X POST "${AGENTS_VIEW_URL}/api/events" \
  -H "Content-Type: application/json" \
  --data-binary @- >/dev/null 2>&1 || true
