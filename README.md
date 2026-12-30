<div align="center">
  <img src="web/favicon.svg" alt="Agents View Logo" width="76" height="76" />
  <h1>Agents View</h1>
  <p>
    <strong>The local 3D Architectural Studio &amp; 100-Agent Mission Control for every coding agent and subagent running on your machine.</strong>
  </p>
  <p>
    Watch, orchestrate, approve, and debug <strong>Claude Code</strong>, <strong>Codex CLI</strong>, <strong>Antigravity (<code>agy</code>)</strong>, <strong>Gemini CLI</strong>, <strong>OpenCode</strong>, <strong>Aider</strong>, <strong>Cursor</strong>, <strong>Windsurf</strong>, <strong>Copilot CLI</strong>, and any <strong>OpenTelemetry / webhook</strong> agent in real time — packaged as a <strong>single ~9 MB zero-dependency Go binary</strong> with Three.js embedded offline.
  </p>

  <p>
    <a href="https://github.com/MahmoudHH1/agents-view/releases"><img src="https://img.shields.io/badge/Release-v2.0.0-d97757?style=flat-square" alt="Release v2.0.0" /></a>
    <a href="https://go.dev/"><img src="https://img.shields.io/badge/Go-1.22%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.22+" /></a>
    <a href="go.mod"><img src="https://img.shields.io/badge/External%20Deps-0-4db896?style=flat-square" alt="Zero External Dependencies" /></a>
    <a href="#3d-architectural-studio--100-agent-scaling"><img src="https://img.shields.io/badge/3D%20Engine-Three.js%20GPU--Instanced-c75d3b?style=flat-square" alt="Three.js GPU Instanced" /></a>
    <a href="#privacy--security"><img src="https://img.shields.io/badge/Privacy-100%25%20Localhost-1c1a17?style=flat-square" alt="100% Localhost" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-4db896?style=flat-square" alt="MIT License" /></a>
  </p>

  <p>
    <a href="#quick-start">Quick Start</a> ·
    <a href="#installation">Installation</a> ·
    <a href="#real-screenshots">Screenshots</a> ·
    <a href="#what-you-get">Features</a> ·
    <a href="#supported-coding-agents">Supported Agents</a> ·
    <a href="#architecture">Architecture</a> ·
    <a href="#http-sse--otlp-api">API</a> ·
    <a href="#release-plan--roadmap">Roadmap</a>
  </p>
</div>

---

## Real Screenshots

> Every image below is captured directly from the live running Agents View v2.0.0 web application via `make screenshots` (zero mockups).

<p align="center">
  <img src="docs/studio-daylight.png" alt="Agents View v2.0.0 — Chalk Ivory 6-Room 3D Architectural Studio & Detached Telemetry Inspector" width="100%" />
  <br />
  <sub><strong>Chalk Ivory 6-Room 3D Architectural Studio</strong> — Orthographic GPU-instanced cutaway with live room annotations, mechanical robots + grounded mini companions, panoramic courtyard garden, and Detached Telemetry Inspector.</sub>
</p>

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/studio-obsidian.png" alt="Agents View v2.0.0 — Warm Obsidian 3D Observatory" width="100%" />
      <br />
      <sub><strong>Warm Obsidian 3D Observatory</strong> — Press <code>L</code> to cycle Chalk Ivory → Warm Espresso → Warm Obsidian.</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/fleet-matrix-100.png" alt="Agents View v2.0.0 — 100-Agent Spatial Fleet Matrix" width="100%" />
      <br />
      <sub><strong>100-Agent Spatial Fleet Matrix (<code>G</code> / <code>Tab</code>)</strong> — Groups 100+ parallel agents into Lead → Subagent Squad Cards with an Attention Bar.</sub>
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/playbooks-dag.png" alt="Agents View v2.0.0 — Swarm Playbooks Multi-Agent DAG Orchestrator" width="100%" />
      <br />
      <sub><strong>Swarm Playbooks DAG Orchestrator (<code>P</code>)</strong> — 1-click parallel review squads &amp; sequential multi-agent pipelines.</sub>
    </td>
    <td width="50%" align="center">
      <img src="docs/files-topology.png" alt="Agents View v2.0.0 — Files & Worktree Topology" width="100%" />
      <br />
      <sub><strong>Files &amp; Worktree Topology</strong> — Spot shared-package overlaps before merge conflicts occur and manage isolated worktrees.</sub>
    </td>
  </tr>
</table>

<details>
  <summary><strong>More Views — Event Automation Rules (IFTTT), Spend Ledger &amp; Guardrails (<code>A</code>)</strong></summary>
  <br />
  <p align="center">
    <img src="docs/automation-analytics.png" alt="Agents View v2.0.0 — Event Automation Rules & Spend Analytics" width="100%" />
    <br />
    <sub><strong>Event Automation &amp; Ops (<code>A</code>)</strong> — Configure IFTTT rules (webhooks, shell commands, alerts), auto-stop guardrails, and persistent <code>Today / 7d / 30d</code> spend breakdowns.</sub>
  </p>
</details>

---

## Why Agents View?

Running **one** coding agent in a terminal is easy. Running **10 to 100+ parallel agents and subagents** across multiple repositories, branches, and remote devboxes turns into tab chaos:

- **Zero visibility into subagents:** You don't know which spawned worker is stuck in a retry loop, waiting for a `PermissionRequest`, or quietly burning $15 of tokens.
- **Silent file collisions:** Two agents editing the same package or file overwrite each other's work before you notice.
- **No unified control plane:** Switching between tmux panes, Kitty windows, `git worktree`, GitHub PRs, and CI failure logs breaks flow.

**Agents View solves all of this in one local binary** — zero cloud account, zero API keys, zero npm runtime, zero external Go dependencies.

---

## Quick Start

```bash
# 1. Start with zero-config auto-discovery (opens http://127.0.0.1:7788)
agents-view

# 2. Or preview immediately with simulated multi-agent fleets
agents-view --demo                      # 9-agent Studio Demo
agents-view --demo --demo-scale 100     # 100-agent Parallel Swarm Demo

# 3. Auto-configure Claude Code hooks (+ interactive Approve/Deny in UI!)
agents-view install-hooks --approvals

# 4. Run headless in the background with budget caps & replay history
agents-view --headless --budget 10.00 --history-file ~/.agents-view/history.jsonl

# 5. Share a redacted read-only livestream / team view
agents-view --host 0.0.0.0 --share-token my-team-secret
# → http://<your-ip>:7788/?token=my-team-secret  (home paths, PIDs & secrets auto-redacted)

# 6. Status-bar / menu-bar widget (SwiftBar, Waybar, SketchyBar, tmux)
agents-view status
./contrib/menubar-status.sh --waybar    # or --swiftbar
```

---

## Installation

### Option 1 — One-Line Installer (Linux & macOS · No Go Required)
Downloads the prebuilt release binary for your OS/architecture and verifies its SHA-256 checksum:

```bash
curl -fsSL https://raw.githubusercontent.com/MahmoudHH1/agents-view/main/install.sh | sh
```

### Option 2 — `go install` (Linux, macOS & Windows · Go 1.22+)

```bash
go install github.com/MahmoudHH1/agents-view/cmd/agents-view@latest
```

### Option 3 — Homebrew (macOS & Linux)

```bash
brew install --build-from-source https://raw.githubusercontent.com/MahmoudHH1/agents-view/main/Formula/agents-view.rb

# Optional: run automatically as a background login service
brew services start agents-view
```

### Option 4 — Prebuilt Binaries & Build from Source
Download binaries for **Linux (`amd64`/`arm64`)**, **macOS (`amd64`/`arm64`)**, and **Windows (`amd64`)** from [GitHub Releases](https://github.com/MahmoudHH1/agents-view/releases), or build locally:

```bash
git clone https://github.com/MahmoudHH1/agents-view.git
cd agents-view
make build
./bin/agents-view
```

---

## What You Get

### 3D Architectural Studio & 100-Agent Scaling
- **6-Room Orthographic GPU-Instanced Studio (60 FPS for 1 to 260+ Agents):** Warm matte-plaster walls, natural oak planks, soft architectural shadows, and an always-visible **Panoramic Courtyard Garden** across **Chalk Ivory** (default), **Warm Espresso**, and **Warm Obsidian** moods (`L`).
- **Annotated Rooms with Live Agent Counts & Collision-Free A\* Pathfinding:** Every room displays its exact status meaning and live count — click any room tag to glide the camera there:

| Live Status | Annotated 3D Room | Robot Behavior |
| :--- | :--- | :--- |
| **`coding`** / **`waiting`** / **`error`** | **Coding Studio** | Sits at minimalist oak desk typing, waving (`waiting`), or pulsing crimson (`error`) |
| **`running_cmd`** | **Server Vault** | Walks around furniture to the 3 glass-partitioned server racks & live status LEDs |
| **`thinking`** | **Hologram Room** | Gathers around the circular architectural wireframe hologram table |
| **`reading`** | **Archive Gallery** | Walks to the floor-to-ceiling light-oak bookshelves & reading lectern |
| **`idle`** | **Espresso Lounge** | Relaxes by the cream boucle L-sofa & espresso bar |
| **Subagents** | **Subagent Pod Lab** / **Companion Formation** | Grounded Mini Companion Bots physically follow their Lead across rooms; condense into clean desk-side **Squad Status Pips** above 15 agents and expand on click or alert |

- **100-Agent Spatial Fleet Matrix (`G` / `Tab`) & Floorplan Mini-Map:** Switch instantly between the 3D Studio and a full-bleed swarm grid grouping 100+ parallel agents into **Lead → Subagent Squad Cards** with a pinned **Attention Bar**, or stay in 3D with the **Floorplan Mini-Map**, **reactive desk monitors**, and **action whisper chips** (`Edit store.go`, `go test ✓`, `Needs review`).

### Autonomous Swarm Orchestration (New in v2.0.0)
- **Swarm Playbooks — Multi-Agent DAG Orchestrator (`P`):** Launch curated 1-click parallel squads (**PR Review Squad**, **Docs & Tests Duo**) and sequential pipelines (**Feature Pipeline: Implement → Test → Review**, **Bug Hunt Duo**) — or add custom repo templates in `.agents-view/playbooks.json` — with `{{goal}}` and `{{prev_output}}` piping, live step pills, and 1-click cancellation.
- **Worktree-Isolated Agent Spawner + POSIX PTY Terminal (`Shift+N`):** Spawn Claude Code, Codex CLI, Gemini CLI, Aider, OpenCode, or custom shell commands in automatically provisioned `git worktree` sandboxes (`av/<branch>`), complete with optional zero-dependency **POSIX PTY** allocation, **XSS-safe true ANSI color rendering**, interactive stdin, **Merge Branch**, and **Clean Worktree** controls.
- **GitHub PR & CI Auto-Fix Loop:** Push a completed worktree branch and open a GitHub PR (`Create PR`) directly from the Inspector or Fleet Topology, check live GitHub Actions status (`CI`), and spawn a targeted **`Fix CI`** agent directly inside the existing worktree to repair failing checks.
- **Event Automation Rules — IFTTT for Agents (`A` → Automation):** Configure persistent rules (`on_error`, `on_stuck_loop`, `on_waiting`, `on_budget`, `on_complete`, `on_conflict`) that post to **Slack/Discord webhooks**, execute **local shell commands** (e.g. `go test ./...`), or record audit alerts with per-agent cooldowns.
- **Shareable Read-Only Team / Livestream Mode (`--share-token` / `--read-only`):** Share a live view of your 3D Studio over LAN, Tailscale, or tunnel. Automatically redacts home directory paths (`/home/<user>/...` → `~/...`), PIDs, transcript paths, pending approvals, and secret tokens (`sk-...`, `ghp_...`, `Bearer ...`), displays a `READ-ONLY` badge, hides mutating controls, and blocks all write endpoints with `403 Forbidden`.

### Interactive Mission Control & Observability
- **Files & Worktree Topology View:** Inspect package-level overlaps *before* merge conflicts occur, hot files, and managed worktree lifecycles.
- **Interactive Approve / Deny (`PermissionRequest` Hooks):** Run `agents-view install-hooks --approvals` to approve or deny Claude Code tool prompts straight from the floating banner or Inspector.
- **Live Log / Transcript Stream + Live Git Diff + `Open ↗` in Editor:** Tail assistant thoughts and command outputs, inspect colorized unified `git diff` hunks, or jump straight into **Cursor, VS Code, Zed, or Sublime**.
- **Multi-Terminal Focus, Nudge & Safe `SIGTERM` Stop:** Jump directly to an agent's terminal (**tmux, Kitty, WezTerm, macOS iTerm2/Terminal, Linux wmctrl/xdotool, Cursor/VS Code**), send quick replies to `waiting` agents, or cleanly terminate a verified coding-agent PID.
- **Auto-Stop Guardrails, Actionable Insights & `Today / 7d / 30d` Spend Ledger (`A`):** Fleet/per-agent USD budget caps, context-window warnings (`85%`), stuck-loop detection, opt-in Auto-Stop, prompt-cache efficiency tips, and persistent multi-day spend breakdowns by **Model**, **Repo**, and **Node**.
- **Session Replay Timelapse Scrubber (`Y`):** Scrub and replay up to 360 recorded fleet frames at `1× / 2× / 4×` right inside the 3D Studio & Fleet Matrix (with optional `--history-file` JSONL persistence).
- **Installable PWA & Menu-Bar Companion:** Install as a standalone desktop window in Chrome/Arc/Edge, or wire [contrib/menubar-status.sh](contrib/menubar-status.sh) into **SwiftBar, Waybar, Polybar, SketchyBar, or tmux**.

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

## Connecting Hooks, OpenTelemetry & Remote Devboxes

### 1. Claude Code (1-Command Idempotent Setup)
```bash
agents-view install-hooks --dry-run      # Preview changes first
agents-view install-hooks --approvals    # Install hooks + interactive Approve/Deny (.bak backup created)
```

### 2. Any Agent or Script (Webhook)
```bash
./hooks/send-event.sh codex "Codex · payments-api" running_cmd "Running go test ./..."
```

### 3. OpenTelemetry Traces (`POST /v1/traces`)
Point any OTLP/HTTP JSON exporter (Vercel AI SDK, LangGraph, CrewAI, custom agents) at Agents View:
```bash
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT="http://127.0.0.1:7788/v1/traces"
```

### 4. Multi-Machine / Remote Devbox Relay (over SSH Tunnel)
```bash
# On your laptop: open a reverse SSH tunnel to your local Agents View port
ssh -R 7788:127.0.0.1:7788 devbox

# On the remote devbox: forward local agents into your laptop's 3D Studio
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
| `--ledger-file` | `~/.agents-view/spend-ledger.json` | Persistent `Today / 7d / 30d` spend ledger (`none` to disable) |
| `--rules-file` | `~/.agents-view/automation-rules.json` | Persistent IFTTT event automation rules (`none` to disable) |
| `--share-token` | `""` | Secret token for redacted read-only sharing (`?token=<token>`) |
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
| **`Shift+N`** | Open **`+ Spawn Agent`** modal (isolated `git worktree` + optional POSIX PTY) |
| **`P`** | Open **Swarm Playbooks** modal (1-click multi-agent DAG squads & pipelines) |
| **`I`** | Toggle detached slide-over **Telemetry Inspector** |
| **`A`** | Open **Alerts, Guardrails, Cost Analytics, Automation Rules & OTLP/Relay** |
| **`Y`** | Toggle **Session Replay Timelapse Scrubber** |
| **`L`** | Cycle mood (**Chalk Ivory** → **Warm Espresso** → **Warm Obsidian**) |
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

## HTTP, SSE & OTLP API

<details>
  <summary><strong>Click to expand complete API reference (27 endpoints)</strong></summary>
  <br />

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
| `/api/playbooks/launch` | `POST` | Launch a Swarm Playbook DAG execution |
| `/api/playbooks/runs` | `GET` | List playbook executions (`/api/playbooks/runs/{id}`, `POST .../cancel`) |
| `/api/automation/rules` | `GET / POST` | List or upsert IFTTT automation rules (`DELETE /api/automation/rules/{id}`) |
| `/api/automation/events` | `GET` | Recent automation rule audit log |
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
| `/api/analytics` | `GET` | Spend & token breakdown by model, repo, node, hotspots, and cache hit rate |
| `/api/spend-digest` | `GET` | Persistent `Today / 7d / 30d` spend & token history |
| `/api/demo` | `GET / POST` | Inspect or toggle demo fleet (`{"enabled": true, "scale": 100}`) |
| `/api/prune-idle` | `POST` | Archive idle subagents immediately |
| `/api/health` | `GET` | Health check (`status`, `demo_mode`, `demo_scale`, `read_only`, `share_enabled`) |

</details>

---

## Release Plan & Roadmap

| Milestone | Status | Highlights |
| :--- | :---: | :--- |
| **v1.0.0 — 3D Studio & Mission Control** | ✅ Shipped | 6-room orthographic GPU-instanced 3D Studio (Chalk Ivory / Warm Espresso / Warm Obsidian), collision-free A\* navigation, mechanical Lead + Companion subagents, 100-Agent Spatial Fleet Matrix, Files & Worktree Topology, Worktree Spawner, Live Transcripts, Interactive `PermissionRequest` Approvals, Live Git Diff + Editor open, Multi-Terminal Focus/Nudge/Stop, Guardrails + Auto-Stop + 30d Spend Ledger, Session Replay Timelapse, OTLP `/v1/traces`, SSH Relay, PWA, and Menu-Bar script |
| **v2.0.0 — Autonomous Swarm Orchestration** | ✅ Shipped | **Swarm Playbooks** (Multi-Agent DAG parallel squads & pipelines), zero-dependency **POSIX PTY + True ANSI Color Terminal**, **GitHub PR & CI Auto-Fix Loop** (`Create PR`, `CI`, `Fix CI`), **Event Automation Rules** (IFTTT triggers → webhooks / commands / alerts), and **Shareable Read-Only Team / Livestream Mode** (`--share-token` / `--read-only` with automatic path & secret redaction) |
| **v2.1+ — Planned Next** | 🗺️ Planned | Visual drag-and-drop Playbook DAG builder, macOS/BSD `openpty` PTY support, multi-repo workspace switcher, custom cost tables for local/self-hosted models (Ollama / vLLM), and native GitLab MR / Linear issue connectors |

---

## Privacy & Security

- **100% Local & Offline by Default:** Binds to `127.0.0.1`, embeds Three.js directly inside the binary, and makes **zero** outbound telemetry calls (automation webhooks only fire if you explicitly configure a rule).
- **Strict Localhost CORS & Workspace Sandboxing:** Mutating endpoints enforce localhost-only `Origin` checks, `git diff` / `open-file` strictly confine paths inside the agent's workspace (blocking `..` and symlink escapes), and `stop` verifies the target PID is a known coding-agent process before sending `SIGTERM`.
- **Safe Read-Only Sharing (`--share-token` / `--read-only`):** Constant-time token validation, automatic home-path / PID / transcript / API-key redaction, and `403` enforcement on all mutating endpoints.

---

## Development

```bash
make test         # Run unit & HTTP integration tests across all 9 packages
make vet          # Run go vet across all packages
make build        # Build local binary into ./bin/agents-view
make screenshots  # Capture 6 real Retina screenshots from the live app into docs/
make release      # Cross-compile Linux, macOS & Windows binaries into ./dist/
```

## License

[MIT](LICENSE)
