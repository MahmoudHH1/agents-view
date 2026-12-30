#!/usr/bin/env bash
# Send a custom coding-agent telemetry event to a local Agents View server.
# Usage: ./hooks/send-event.sh <agent_kind> <agent_name> <state> <summary> [file_path]
set -euo pipefail

AGENTS_VIEW_URL="${AGENTS_VIEW_URL:-http://127.0.0.1:7788}"
KIND="${1:-custom}"
NAME="${2:-Custom Agent}"
STATE="${3:-coding}"
SUMMARY="${4:-Working on task}"
FILE_PATH="${5:-}"
WORKSPACE="${PWD}"

python3 - "$KIND" "$NAME" "$STATE" "$SUMMARY" "$FILE_PATH" "$WORKSPACE" <<'PY' | \
  curl -sS --max-time 2 -X POST "${AGENTS_VIEW_URL}/api/events" -H "Content-Type: application/json" --data-binary @-
import json, sys
kind, name, state, summary, file_path, workspace = sys.argv[1:7]
payload = {
    "agent_kind": kind,
    "agent_name": name,
    "state": state,
    "summary": summary,
    "workspace": workspace,
}
if file_path:
    payload["file_path"] = file_path
print(json.dumps(payload))
PY
echo ""
