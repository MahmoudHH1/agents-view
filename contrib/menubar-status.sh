#!/bin/sh
# Agents View — Lightweight Menu-Bar / Status-Bar Companion
# Works out of the box with:
#   - macOS SwiftBar / xbar (symlink as agents-view.3s.sh in your plugins folder)
#   - Linux Waybar ("exec": "/path/to/menubar-status.sh --waybar")
#   - Polybar / SketchyBar / tmux status-right (default compact output)
#
# Environment:
#   AGENTS_VIEW_URL="http://127.0.0.1:7788"

set -eu

URL="${AGENTS_VIEW_URL:-http://127.0.0.1:7788}"
MODE="${1:-compact}"

SNAP="$(curl -fsS --max-time 1 "${URL}/api/snapshot" 2>/dev/null || true)"
if [ -z "$SNAP" ]; then
  if [ "$MODE" = "--waybar" ]; then
    printf '{"text":"○ Agents View","tooltip":"Agents View offline (%s)","class":"offline"}\n' "$URL"
  elif [ "$MODE" = "--swiftbar" ]; then
    printf '○ AV\n---\nAgents View offline | color=#888888\nOpen Dashboard | href=%s\n' "$URL"
  else
    printf '○ AV offline\n'
  fi
  exit 0
fi

python3 - "$SNAP" "$URL" "$MODE" <<'PY'
import json, sys
snap = json.loads(sys.argv[1])
url = sys.argv[2]
mode = sys.argv[3]

stats = snap.get("stats") or {}
active = int(stats.get("active_agents") or 0)
subs = int(stats.get("subagents") or 0)
cost = float(stats.get("estimated_cost_usd") or 0.0)
agents = snap.get("agents") or []
waiting = sum(1 for a in agents if a.get("state") == "waiting")
errors = sum(1 for a in agents if a.get("state") == "error")
approvals = snap.get("pending_approvals") or []
alerts = [a for a in (snap.get("alerts") or []) if a.get("severity") in ("critical", "warning")]

dot = "●"
cls = "ok"
if errors > 0 or len(approvals) > 0:
    cls = "critical"
elif waiting > 0 or len(alerts) > 0:
    cls = "warning"

parts = [f"{dot} {active} active"]
if len(approvals) > 0:
    parts.append(f"{len(approvals)} approve")
elif waiting > 0:
    parts.append(f"{waiting} wait")
if errors > 0:
    parts.append(f"{errors} err")
parts.append(f"${cost:.2f}")
text = " · ".join(parts)

if mode == "--waybar":
    tip = f"Agents View ({url})\\nActive: {active} | Subagents: {subs} | Waiting: {waiting} | Errors: {errors} | Spend: ${cost:.2f}"
    print(json.dumps({"text": text, "tooltip": tip, "class": cls}))
elif mode == "--swiftbar":
    color = "#e06b72" if cls == "critical" else ("#e2a43b" if cls == "warning" else "#4db896")
    print(f"{text} | color={color}")
    print("---")
    print(f"Open 3D Studio | href={url}")
    print(f"Active: {active} · Subagents: {subs} · Spend: ${cost:.2f}")
    if approvals:
        print("---")
        print(f"Pending Approvals ({len(approvals)}) | color=#e06b72")
        for ap in approvals[:5]:
            print(f"  {ap.get('agent_name','Agent')}: {ap.get('tool','')} | href={url}")
    if agents:
        print("---")
        for a in agents[:10]:
            st = (a.get("state") or "idle").upper()
            print(f"{a.get('name','Agent')} [{st}] | href={url}")
else:
    print(text)
PY
