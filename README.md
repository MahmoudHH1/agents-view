# Agents View

> **A local, zero-config 3D Architectural Studio & 100-Agent Mission Control for every coding agent and subagent running on your machine.**

Watch and control **Claude Code**, **OpenAI Codex CLI**, **Google Antigravity (`agy`)**, **Gemini CLI**, **OpenCode**, **Aider**, **Cursor**, **Windsurf**, **Copilot CLI**, and any **OpenTelemetry / webhook** agent — plus all of their **spawned Subagents** — inside an orthographic **Chalk Ivory / Warm Obsidian / Warm Espresso 3D Architectural Studio** and a **100-Agent Spatial Fleet Matrix**.

Packaged as a **single zero-dependency Go binary** (~8.7 MB) with Three.js and the full web UI embedded offline.

[![Release](https://img.shields.io/badge/Release-v2.0.0-d97757.svg)](https://github.com/MahmoudHH1/agents-view/releases)
[![Go](https://img.shields.io/badge/Go-1.22%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Three.js](https://img.shields.io/badge/3D%20Studio-Three.js%20GPU--Instanced-C75D3B.svg)](#3d-architectural-studio--100-agent-scaling)
[![Zero Dependencies](https://img.shields.io/badge/Dependencies-0%20External-4db896.svg)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-4db896.svg)](LICENSE)
[![Privacy](https://img.shields.io/badge/Privacy-100%25%20Localhost-1c1a17.svg)](#privacy--security)

<p align="center">
  <img src="docs/studio-daylight.jpg" alt="Agents View v2.0.0 — Chalk Ivory 6-Room Architectural 3D Studio & Live ANSI Telemetry Inspector" width="100%" />
  <br />
  <sub><em>Chalk Ivory 6-Room 3D Architectural Studio with live room annotations, mechanical robots + mini companions, panoramic courtyard garden, and Live ANSI Terminal + PR/CI Inspector.</em></sub>
</p>

<p align="center">
  <img src="docs/mission-control-playbooks.jpg" alt="Agents View v2.0.0 — Warm Obsidian 100-Agent Spatial Fleet Matrix & Swarm Playbooks DAG Orchestrator" width="100%" />
  <br />
  <sub><em>Warm Obsidian Mission Control: 100-Agent Spatial Fleet Matrix (Swarms + Files & Topology), Swarm Playbooks Multi-Agent DAG Orchestrator, and GitHub PR / CI status.</em></sub>
</p>

<p align="center">
  <img src="docs/studio-obsidian.jpg" alt="Agents View — Warm Obsidian Multi-Room 3D Observatory" width="100%" />
  <br />
  <sub><em>Warm Obsidian 3D Observatory mood (press <code>L</code> to cycle Chalk Ivory → Warm Obsidian → Warm Espresso).</em></sub>
</p>

---

## Installation

### Option 1: One-Line Installer (Linux & macOS — No Go Required)

Downloads the prebuilt release binary for your OS/architecture and verifies its SHA-256 checksum:

```bash
curl -fsSL https://raw.githubusercontent.com/MahmoudHH1/agents-view/main/install.sh | sh
```

### Option 2: `go install` (Linux, macOS & Windows · Go 1.22+)

```bash
go install github.com/MahmoudHH1/agents-view/cmd/agents-view@latest
```

### Option 3: Homebrew (macOS & Linux)

```bash
brew install --build-from-source https://raw.githubusercontent.com/MahmoudHH1/agents-view/main/Formula/agents-view.rb

# Optional: run silently as a background login service
brew services start agents-view
```

### Option 4: Prebuilt Binaries & Build from Source

Download prebuilt binaries for **Linux (`amd64`/`arm64`)**, **macOS (`amd64`/`arm64`)**, and **Windows (`amd64`)** from [GitHub Releases](https://github.com/MahmoudHH1/agents-view/releases), or build locally:

```bash
git clone https://github.com/MahmoudHH1/agents-view.git
cd agents-view
make build
./bin/agents-view
```

---

## Quick Start (30 Seconds)

```bash
# 1. Start Agents View with zero-config local auto-discovery (opens http://127.0.0.1:7788)
agents-view

# 2. Or preview immediately with simulated agents
agents-view --demo                      # 9-agent Studio Demo
agents-view --demo --demo-scale 100     # 100-agent Parallel Swarm Demo

# 3. Optional: Auto-configure Claude Code hooks (add --approvals for interactive Approve/Deny!)
agents-view install-hooks --approvals

# 4. Optional: Run headless in the background with spend guardrails & session replay history
agents-view --headless --budget 10.00 --history-file ~/.agents-view/history.jsonl

# 5. Optional: Share a redacted read-only livestream / team view
agents-view --host 0.0.0.0 --share-token my-team-secret
# Share http://<your-ip>:7788/?token=my-team-secret (home paths, PIDs & secrets auto-redacted; writes blocked)

# 6. Optional: Status-bar / menu-bar summary (SwiftBar, Waybar, SketchyBar, tmux)
agents-view status
./contrib/menubar-status.sh --waybar     # or --swiftbar
```

Open **http://127.0.0.1:7788** in any browser.

---

## What You Get

### 3D Architectural Studio & 100-Agent Scaling
- **Orthographic 6-Room Architectural Cutaway Studio (GPU-Instanced at 60 FPS):** Warm matte-plaster walls, natural oak planks, soft daylight shadows, and an always-visible **Panoramic Courtyard Garden** window across **Chalk Ivory** (default), **Warm Obsidian**, and **Warm Espresso** moods (`L`).
- **6 Annotated Rooms with Live Agent Counts & Collision-Free A\* Navigation:** Every room displays its exact status meaning and live count — click any room tag to fly there:

| Live Status | Annotated 3D Room | Robot Behavior |
| :--- | :--- | :--- |
| **`coding`** / **`waiting`** / **`error`** | **Coding Studio** | Sits at minimalist oak desk typing, waving (`waiting`), or pulsing crimson (`error`) |
| **`running_cmd`** | **Server Vault** | Walks to the 3 glass-partitioned server racks & animated status LEDs |
| **`thinking`** | **Hologram Room** | Gathers around the circular architectural wireframe hologram table |
| **`reading`** | **Archive Gallery** | Walks to the floor-to-ceiling light-oak bookshelves & reading lectern |
| **`idle`** | **Espresso Lounge** | Relaxes by the cream boucle L-sofa & espresso bar |
| **Subagents** | **Subagent Pod Lab** / **Companion Formation** | Grounded Mini Companion Bots physically follow their Lead across rooms; condense into clean desk-side **Squad Status Pips** at 100-agent scale and expand on click or alert |

- **100-Agent Spatial Fleet Matrix (`G` / `Tab`) & Architectural Floorplan Mini-Map:** Toggle to a full-bleed swarm grid grouping 100+ parallel agents into **Lead → Subagent Squad Cards** with a pinned **Attention Bar**, or stay in 3D using the auto-appearing **100-Agent Floorplan Mini-Map** (click any bay to fly there), **state-reactive desk monitors**, and **semantic action whisper chips** (`Edit store.go`, `go test ✓`, `Needs review`).

### Interactive Mission Control, Swarm Playbooks & Worktree Orchestration
- **Swarm Playbooks — Multi-Agent DAG Orchestrator (`P`):** Launch curated 1-click parallel squads (**PR Review Squad**, **Parallel Refactor**) and sequential multi-agent pipelines (**Implement → Test → Review**, **Bug Hunt & Fix**) — or define custom playbooks in `.agents-view/playbooks.json` — with live DAG step cards, `{{goal}}` / `{{prev_output}}` piping, and 1-click cancellation.
- **Worktree-Isolated Agent Spawner + POSIX PTY Terminal (`Shift+N` / `+ Spawn`):** Launch Claude Code, Codex CLI, Gemini CLI, Aider, OpenCode, or custom shell commands in automatically provisioned `git worktree` sandboxes (`av/<branch>`) with optional zero-dependency **POSIX PTY** allocation, **true ANSI color rendering**, interactive stdin, **Merge Branch**, and **Clean Worktree** controls.
- **GitHub PR & CI Auto-Fix Loop:** Push a finished worktree branch and open a GitHub PR (`Create PR`) directly from the Inspector or Fleet Topology, check live GitHub Actions status (`CI`), and spawn a targeted **`Fix CI`** agent directly inside the existing worktree to repair failing checks.
- **Event Automation Rules — IFTTT for Agents (`A` → Automation):** Configure persistent event-driven rules (`on_error`, `on_stuck_loop`, `on_waiting`, `on_budget`, `on_complete`, `on_conflict`) that fire **Slack/Discord webhooks**, run **local shell commands** (e.g. `go test ./...`), or log audit notifications with per-agent cooldowns.
- **Shareable Read-Only Team / Livestream Mode (`--share-token` / `--read-only`):** Share a live view of your 3D Studio with teammates or on stream. Automatically redacts home directory paths (`/home/<user>/...` → `~/...`), PIDs, transcript paths, pending approvals, and secret tokens (`sk-...`, `ghp_...`, `Bearer ...`), shows a `READ-ONLY` badge, and blocks all mutating actions with `403 Forbidden`.
- **Files & Worktree Topology View (Inside Fleet Matrix):** Toggle between **Swarms** and **Files & Topology** to see package-level overlaps *before* merge conflicts occur, hot files, and managed isolated worktrees.
- **Actionable Cost & Efficiency Insights (`A`):** Automatic hints flagging low prompt-cache hit rates (`< 25%`), bloated context windows (`>= 75%` — suggest `/compact`), repeated failures, and shared-package overlap.
- **PWA Standalone Desktop App:** Includes crisp SVG favicon and `manifest.json` — click **Install App** in Chrome, Arc, or Edge to run Agents View as a dedicated desktop window.
- **Live Log / Transcript Stream Tab:** Tail the last ~40 assistant thoughts, tool calls, and command outputs directly from Claude Code, Codex CLI, Antigravity, and Gemini transcripts inside the Inspector.
- **Interactive Approve / Deny (`PermissionRequest` Hooks):** Enable `agents-view install-hooks --approvals` to approve or deny Claude Code tool permission prompts directly from the floating approval bar or Inspector.
- **Live Git Diff & 1-Click Open in Editor:** Click any touched file in the Inspector's **Files** tab to view colorized unified `git diff` hunks, or click **`Open ↗`** to jump straight into Cursor, VS Code, Zed, or Sublime.
- **Multi-Terminal Focus, Nudge & Safe Stop:** Focus an agent's terminal across **tmux, Kitty, WezTerm, macOS iTerm2/Terminal, Linux wmctrl/xdotool, and Cursor/VS Code**, send quick replies to `waiting` agents, or send a safety-checked `SIGTERM`.
- **Active File-Conflict Guard:** `POST /api/events` automatically returns a `conflict_warning` payload whenever two active agents collide on the same file.
- **Auto-Stop Guardrails & Persistent `Today / 7d / 30d` Spend Ledger (`A`):** Configure fleet/per-agent USD budget caps, context-window warnings (`85%`), stuck-loop detection, opt-in **Auto-Stop on Stuck Loop / Budget Cap**, optional OS notifications, and persistent multi-day spend charts by **Model**, **Repo**, and **Node**.
- **Session Replay Timelapse Scrubber (`Y`):** Scrub and replay up to 360 recorded fleet frames at `1× / 2× / 4×` directly inside the 3D Studio & Fleet Matrix (with optional JSONL persistence via `--history-file`).
- **Menu-Bar & Status-Bar Companion:** Run `agents-view status` or wire [contrib/menubar-status.sh](contrib/menubar-status.sh) into **SwiftBar/xbar**, **Waybar**, **Polybar**, **SketchyBar**, or **tmux** (`● 6 active · 1 wait · $1.42`).

---

## Supported Coding Agents

| Agent | Auto Process Discovery | Auto Transcript Parsing | Token & Cost Telemetry | Instant Hooks / OTLP |
| :--- | :---: | :---: | :---: | :---: |
| **Claude Code** (`claude`) | ✅ | ✅ `~/.claude/projects/` (+ subagents) | ✅ | ✅ `agents-view install-hooks` |
| **OpenAI Codex CLI** (`codex`) | ✅ | ✅ `~/.codex/sessions/` | ✅ | ✅ `POST /api/events` |
| **Google Antigravity** (`agy`) | ✅ | ✅ `antigravity-cli/brain/` | ✅ | ✅ `POST /api/events` |
| **Gemini CLI** (`gemini`) | ✅ | ✅ `~/.gemini/tmp/` | ✅ | ✅ `POST /api/events` |
| **OpenCode** (`opencode`) | ✅ | — | Via hooks/OTLP | ✅ `POST /api/events` |
| **Aider** (`aider`) | ✅ | — | Via hooks/OTLP | ✅ `POST /api/events` |
| **Cursor / Windsurf / Copilot CLI** | ✅ | — | Via hooks/OTLP | ✅ `POST /api/events` |
| **Any OTLP / Custom Framework** | — | — | ✅ | ✅ `POST /v1/traces` or `/api/events` |

---

## Connecting Hooks, OpenTelemetry & Remote Machines

### 1. Claude Code (1-Command Auto-Install)
```bash
# Preview changes without modifying anything
agents-view install-hooks --dry-run

# Install idempotently into ~/.claude/settings.json (creates .bak backup)
agents-view install-hooks
```

### 2. Any Agent or Script (Webhook)
```bash
./hooks/send-event.sh codex "Codex · payments-api" running_cmd "Running go test -race ./..."
```

### 3. OpenTelemetry Traces (`POST /v1/traces`)
Point any OTLP/HTTP JSON exporter (Vercel AI SDK, LangGraph, CrewAI, custom agents) at Agents View:
```bash
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT="http://127.0.0.1:7788/v1/traces"
```

### 4. Multi-Machine / Remote Devbox Relay (over SSH Tunnel)
Forward agents running on remote devboxes or cloud sandboxes into your local 3D Studio:
```bash
# On your laptop: open a reverse SSH tunnel to your local Agents View port
ssh -R 7788:127.0.0.1:7788 devbox

# On the remote devbox: run the lightweight relay forwarder
agents-view relay --to http://127.0.0.1:7788 --name devbox-1
```

---

## CLI Reference

### Server Flags (`agents-view [flags]`)

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--port` | `7788` | HTTP port for the dashboard and API |
| `--host` | `127.0.0.1` | Host interface to bind to |
| `--demo` | `false` | Start with simulated demo fleet enabled |
| `--demo-scale` | `9` | Number of simulated agents when `--demo` is enabled (`1–250`) |
| `--no-open` | `false` | Do not automatically open the browser on startup |
| `--headless` | `false` | Quiet background mode (implies `--no-open`) |
| `--budget` | `0` | Initial fleet spend alert cap in USD (`0` = disabled) |
| `--history-file` | `""` | Optional JSONL file path for persistent session replay history |
| `--ledger-file` | `~/.agents-view/spend-ledger.json` | Daily/7d/30d spend ledger JSON path (`none` to disable) |
| `--rules-file` | `~/.agents-view/automation-rules.json` | Event automation rules JSON path (`none` to disable) |
| `--share-token` | `""` | Optional secret token for redacted read-only sharing (`?token=<token>`) |
| `--read-only` | `false` | Force redacted read-only viewer mode for all sessions |
| `--poll` | `2` | Auto-discovery polling interval in seconds |
| `--subagent-ttl` | `5m` | Idle TTL before archiving completed subagents |
| `--watch` | `""` | Comma-separated extra home/session root directories to scan |
| `--version` | `false` | Print version and exit |

### Subcommands
- `agents-view install-hooks [--port 7788] [--host 127.0.0.1] [--settings <path>] [--approvals] [--dry-run]`
- `agents-view relay --to <url> [--name <node>] [--poll 2] [--watch <dirs>]`
- `agents-view status [--url http://127.0.0.1:7788] [--json]`

---

## Keyboard Shortcuts

| Key | Action |
| :--- | :--- |
| **`1–9` / `R`** | Fly to room (`1` Overview · `2` Desks · `3` Vault · `4` Holo · `5` Lounge · `6` Pod Lab · `7/8` Garden · `9` Archive) |
| **`G` / `Tab`** | Toggle **100-Agent Spatial Fleet Matrix** ↔ **3D Studio** |
| **`⌘K` / `/`** | Quick Jump Command Palette (agents, files, rooms, Demo 9 / Swarm 100, actions) |
| **`Shift+N`** | Open **`+ Spawn Agent`** modal (launch in isolated git worktree + optional PTY) |
| **`P`** | Open **Swarm Playbooks** modal (1-click multi-agent DAG squads & pipelines) |
| **`I`** | Toggle detached slide-over **Telemetry Inspector** |
| **`A`** | Open **Alerts, Guardrails, Cost Analytics, Automation Rules & OTLP/Relay** |
| **`Y`** | Toggle **Session Replay Timelapse Scrubber** |
| **`L`** | Cycle mood (**Chalk Ivory** → **Warm Obsidian** → **Warm Espresso**) |
| **`B` / `N`** | Toggle Studio/Campus backdrop (`B`) · Labels Auto/All (`N`) |
| **`V` / `F` / `D` / `O`** | Robot POV (`V`) · Follow-Cam (`F`) · Director Tour (`D`) · Auto-Orbit (`O`) |
| **`S` / `M` / `H`** | PNG Snapshot (`S`) · Studio Audio (`M`) · Hide Idle Subs (`H`) |
| **`Esc` / `?`** | Close modal / clear selection / exit Replay · Toggle Shortcuts popover |

---

## Architecture

```mermaid
flowchart LR
    subgraph Local["Local Machine & Remote Relays (100% Localhost by Default)"]
        P["Process Scanner\n(ps / /proc / tasklist)"]
        L["Transcript Parsers\n(~/.claude, ~/.codex,\n~/.gemini, agy brain)"]
        H["Hooks, OTLP & Relay\n(/api/events, /v1/traces,\n/api/relay)"]

        S[("Thread-Safe State Store\nGuardrails · Loop Guard\nAnalytics · Spend Ledger\nSession Replay Ring")]

        SP["Worktree & PTY Spawner\n(git worktree · /dev/ptmx\nGitHub PR & CI Auto-Fix)"]
        PB["Swarm Playbooks\n(Parallel Squads & DAG\nPipelines)"]
        AU["Event Automation & Share\n(IFTTT Rules · Webhooks\nRead-Only Redactor)"]
        C["Mission Control\n(git diff · Editor · Focus\nApprovals · Safe SIGTERM)"]

        UI["Embedded Web App\nGPU-Instanced 3D Studio\n100-Agent Fleet Matrix\nANSI Terminal & Playbooks"]
    end

    P --> S
    L --> S
    H --> S
    SP --> S
    PB --> SP
    S --> AU
    S -- "Coalesced SSE (/api/stream)" --> UI
    UI -- "Launch / Cancel" --> PB
    UI -- "Spawn / PTY / PR / Fix CI" --> SP
    UI -- "Diff / Focus / Approve / Stop" --> C
    UI -- "Rules / Redacted View" --> AU
```

---

## Release Plan & Roadmap

| Milestone | Status | Highlights |
| :--- | :---: | :--- |
| **v1.0.0 — 3D Studio & Mission Control** | ✅ Shipped | 6-room orthographic GPU-instanced 3D Studio (Chalk Ivory / Warm Obsidian / Warm Espresso), collision-free A\* navigation, mechanical Lead + Companion subagents, 100-Agent Spatial Fleet Matrix, Files & Worktree Topology, Worktree Spawner, Live Transcripts, Interactive `PermissionRequest` Approvals, Live Git Diff + Editor open, Multi-Terminal Focus/Nudge/Stop, Guardrails + Auto-Stop + 30d Spend Ledger, Session Replay Timelapse, OTLP `/v1/traces`, SSH Relay, PWA, and Menu-Bar script |
| **v2.0.0 — Autonomous Swarm Orchestration** | ✅ Shipped | **Swarm Playbooks** (Multi-Agent DAG parallel squads & pipelines), zero-dependency **POSIX PTY + True ANSI Color Terminal**, **GitHub PR & CI Auto-Fix Loop** (`Create PR`, `CI`, `Fix CI`), **Event Automation Rules** (IFTTT triggers → webhooks / commands / notifications), and **Shareable Read-Only Team / Livestream Mode** (`--share-token` / `--read-only` with automatic path & secret redaction) |
| **v2.1+ — Planned Next** | 🗺️ Planned | Visual drag-and-drop Playbook DAG editor, macOS/BSD PTY support (`openpty`), multi-repo workspace switcher, custom cost-rate overrides for local/self-hosted models (Ollama / vLLM), and native GitLab MR / Linear issue connectors |

---

## HTTP, SSE & OTLP API

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/` | `GET` | Embedded 3D Studio & 100-Agent Fleet Matrix web UI |
| `/api/stream` | `GET` | Coalesced Server-Sent Events (`event: snapshot`) live stream |
| `/api/snapshot` | `GET` | Full JSON snapshot (agents, stats, conflicts, alerts, analytics, events) |
| `/api/events` | `GET / POST` | Read recent events or push webhook event (returns `conflict_warning` on collision) |
| `/v1/traces` | `POST` | OpenTelemetry OTLP/HTTP JSON span ingestion |
| `/api/relay` | `POST` | Multi-machine remote agent batch ingestion (`node`-tagged) |
| `/api/spawn` | `POST` | Launch a coding agent in an isolated `git worktree` (optional `use_pty: true`) |
| `/api/runs` | `GET` | List managed runs (`/api/runs/{id}/output\|input\|stop\|merge\|cleanup\|pr\|ci\|fix-ci`) |
| `/api/playbooks` | `GET` | List built-in and `.agents-view/playbooks.json` multi-agent DAG templates |
| `/api/playbooks/launch` | `POST` | Launch a Swarm Playbook DAG execution (`/api/playbooks/runs`, `/runs/{id}/cancel`) |
| `/api/automation/rules` | `GET / POST` | List or upsert IFTTT automation rules (`DELETE /api/automation/rules/{id}`, `GET /api/automation/events`) |
| `/api/diff` | `GET` | Live local `git diff` (`?agent_id=...&file=...`) |
| `/api/open-file` | `POST` | Open a workspace-confined file in Cursor, VS Code, Zed, or Sublime |
| `/api/worktrees` | `GET` | Local git worktrees list (`?workspace=...`) |
| `/api/agents/{id}/transcript` | `GET` | Tail the last ~40 live transcript/output entries for an agent |
| `/api/agents/{id}/focus` | `POST` | Jump to agent's terminal (tmux, Kitty, WezTerm, macOS, wmctrl, Cursor/VS Code) |
| `/api/agents/{id}/nudge` | `POST` | Send interactive reply text (`{"text":"yes"}`) to a `waiting` agent |
| `/api/agents/{id}/stop` | `POST` | Send safety-checked graceful `SIGTERM` to a local coding-agent PID |
| `/api/approvals` | `GET` | List pending interactive tool approval requests |
| `/api/approvals/request` | `POST` | Blocking `PermissionRequest` hook endpoint (waits for Approve/Deny in UI) |
| `/api/approvals/{id}` | `POST` | Resolve pending approval (`{"decision": "allow" \| "deny"}`) |
| `/api/history` | `GET / DELETE` | List or clear recorded session replay frames (`/api/history/{index}` returns full frame) |
| `/api/guardrails` | `GET / POST` | Read or update budget caps, context %, loop threshold, and auto-stop flags |
| `/api/analytics` | `GET` | Spend & token breakdown by model, repo, node, and cache hit rate |
| `/api/spend-digest` | `GET` | Persistent `Today / 7d / 30d` spend & token history |
| `/api/demo` | `GET / POST` | Inspect or toggle demo fleet (`{"enabled": true, "scale": 100}`) |
| `/api/prune-idle` | `POST` | Archive idle subagents immediately |
| `/api/health` | `GET` | Health check (`status`, `demo_mode`, `demo_scale`) |

---

## Privacy & Security

- **100% Local & Offline:** Binds to `127.0.0.1` by default, embeds Three.js directly in the Go binary, and makes **zero** outbound network requests.
- **Strict Localhost CORS & Workspace Sandboxing:** Mutating API requests enforce localhost-only `Origin` checks, `git diff` strictly confines file paths inside the agent's workspace (blocking path traversal and symlink escapes), and `stop` verifies the target PID is an active coding-agent process before sending `SIGTERM`.

---

## Development

```bash
make test     # Run unit & HTTP integration tests across all packages
make vet      # Run go vet
make build    # Build local binary into ./bin/agents-view
make release  # Cross-compile Linux, macOS, and Windows binaries into ./dist/
```

## License

[MIT](LICENSE)
