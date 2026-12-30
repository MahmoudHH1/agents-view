package collector

import (
	"context"
	"fmt"
	"math/rand"
	"path/filepath"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

type demoStep struct {
	state   model.AgentState
	evType  string
	tool    string
	summary string
	file    string
	inTok   int64
	outTok  int64
	cache   int64
	cpu     float64
	mem     float64
	errCode *int
}

type demoBlueprint struct {
	agent model.Agent
	steps []demoStep
	idx   int
}

const (
	defaultDemoScale = 9
	minDemoScale     = 1
	maxDemoScale     = 250
)

// DemoEngine simulates a lively multi-agent local workstation so users can preview the UI instantly.
type DemoEngine struct {
	store  *store.Store
	mu     sync.Mutex
	wg     sync.WaitGroup
	cancel context.CancelFunc
	active bool
	scale  int
}

// NewDemoEngine creates a controllable DemoEngine.
func NewDemoEngine(st *store.Store) *DemoEngine {
	return &DemoEngine{
		store: st,
		scale: defaultDemoScale,
	}
}

func clampDemoScale(scale int) int {
	if scale <= 0 {
		return defaultDemoScale
	}
	if scale < minDemoScale {
		return minDemoScale
	}
	if scale > maxDemoScale {
		return maxDemoScale
	}
	return scale
}

// Start activates demo mode using the current configured scale (or default 9).
func (d *DemoEngine) Start() {
	d.mu.Lock()
	scale := d.scale
	d.mu.Unlock()
	d.StartWithScale(scale)
}

// StartWithScale activates demo mode with the requested number of simulated agents (clamped to [1, 250]).
// If already running at the same scale it is a no-op; if running at a different scale it cleanly restarts.
func (d *DemoEngine) StartWithScale(scale int) {
	scale = clampDemoScale(scale)

	d.mu.Lock()
	if d.active && d.scale == scale {
		d.mu.Unlock()
		return
	}
	wasActive := d.active
	d.mu.Unlock()

	if wasActive {
		d.Stop()
	}

	d.mu.Lock()
	if d.active {
		if d.scale == scale {
			d.mu.Unlock()
			return
		}
		d.mu.Unlock()
		d.Stop()
		d.mu.Lock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.active = true
	d.scale = scale
	d.wg.Add(1)
	d.mu.Unlock()

	now := time.Now()
	var fleet []*demoBlueprint
	if scale <= 14 {
		fleet = buildDemoFleet(now)
		if scale < len(fleet) {
			fleet = fleet[:scale]
		}
	} else {
		fleet = buildSwarmDemoFleet(now, scale)
	}

	initialAgents := make([]model.Agent, 0, len(fleet))
	initialEvents := make([]model.ActivityEvent, 0, len(fleet))
	for i, bp := range fleet {
		initialAgents = append(initialAgents, bp.agent)
		evType := seedEventType(bp.agent.State, bp.agent.CurrentTool)
		initialEvents = append(initialEvents, model.ActivityEvent{
			ID:        fmt.Sprintf("demo-seed-%d-%d", now.UnixNano(), i),
			AgentID:   bp.agent.ID,
			AgentName: bp.agent.Name,
			AgentKind: bp.agent.Kind,
			Timestamp: now.Add(-time.Duration(i*2) * time.Second),
			Type:      evType,
			Tool:      bp.agent.CurrentTool,
			Summary:   bp.agent.CurrentAction,
			FilePath:  bp.agent.CurrentFile,
			Source:    "demo",
		})
	}

	d.store.SetDemoMode(true)
	d.store.RecordBatch(initialAgents, initialEvents)
	go d.loop(ctx, fleet)
}

func seedEventType(state model.AgentState, tool string) string {
	switch state {
	case model.StateError:
		return "error"
	case model.StateThinking:
		return "thinking"
	case model.StateWaiting, model.StateIdle:
		if tool == "" {
			return "status"
		}
	}
	return store.ClassifyToolEvent(tool)
}

// Stop disables demo mode and removes simulated agents from the store.
func (d *DemoEngine) Stop() {
	d.mu.Lock()
	if !d.active {
		d.mu.Unlock()
		return
	}
	cancel := d.cancel
	d.cancel = nil
	d.active = false
	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	d.wg.Wait()
	d.store.SetDemoMode(false)
}

// Active reports whether the demo simulation is running.
func (d *DemoEngine) Active() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.active
}

// Scale returns the active simulated fleet scale, or 0 when demo mode is inactive.
func (d *DemoEngine) Scale() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.active {
		return 0
	}
	return d.scale
}

func buildDemoFleet(now time.Time) []*demoBlueprint {
	exitOne := 1
	exitZero := 0

	return []*demoBlueprint{
		{
			agent: model.Agent{
				ID:             "demo-claude-1",
				Name:           "Claude Code · payments-api",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-sonnet-4-6",
				Workspace:      "/workspace/payments-api",
				Project:        "payments-api",
				GitBranch:      "feat/idempotency-keys",
				PID:            41820,
				CPUPercent:     14.2,
				MemPercent:     3.8,
				CurrentAction:  "Refactoring webhook signature middleware",
				CurrentTool:    "Edit",
				CurrentFile:    "/workspace/payments-api/internal/webhook/verify.go",
				Tokens:         model.TokenUsage{Input: 48200, Output: 9400, CacheRead: 31500},
				ToolCounts:     map[string]int{"Read": 9, "Edit": 6, "Bash": 4, "Grep": 3},
				TouchedFiles:   []string{"/workspace/payments-api/internal/webhook/verify.go", "/workspace/payments-api/internal/ledger/idempotency.go"},
				Source:         "demo",
				StartedAt:      now.Add(-14 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateReading, evType: "file_read", tool: "Read", summary: "Read · idempotency_test.go", file: "/workspace/payments-api/internal/ledger/idempotency_test.go", inTok: 3100, outTok: 420, cache: 2800, cpu: 6.5, mem: 3.8},
				{state: model.StateThinking, evType: "thinking", tool: "", summary: "Analyzing replay-attack edge cases", inTok: 1800, outTok: 950, cache: 4100, cpu: 12.1, mem: 3.9},
				{state: model.StateCoding, evType: "file_edit", tool: "Edit", summary: "Edit · verify.go (constant-time HMAC)", file: "/workspace/payments-api/internal/webhook/verify.go", inTok: 2900, outTok: 1450, cache: 5200, cpu: 15.8, mem: 4.0},
				{state: model.StateRunningCmd, evType: "command", tool: "Bash", summary: "Bash: go test -race ./internal/webhook/...", file: "/workspace/payments-api/internal/webhook/verify.go", inTok: 1100, outTok: 320, cache: 2000, cpu: 28.4, mem: 4.3, errCode: &exitZero},
				{state: model.StateWaiting, evType: "status", tool: "", summary: "All 18 webhook tests passed · awaiting review", inTok: 600, outTok: 280, cache: 1000, cpu: 1.2, mem: 3.7},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-codex-1",
				Name:           "Codex CLI · agents-view",
				Kind:           model.KindCodex,
				State:          model.StateRunningCmd,
				Model:          "gpt-5-codex",
				Workspace:      "/workspace/agents-view",
				Project:        "agents-view",
				GitBranch:      "main",
				PID:            42105,
				CPUPercent:     22.6,
				MemPercent:     4.1,
				CurrentAction:  "Running benchmark suite for SSE fan-out",
				CurrentTool:    "shell",
				CurrentFile:    "/workspace/agents-view/internal/store/store_test.go",
				Tokens:         model.TokenUsage{Input: 36400, Output: 11200, CacheRead: 19800},
				ToolCounts:     map[string]int{"apply_patch": 8, "shell": 7, "read_file": 5},
				TouchedFiles:   []string{"/workspace/agents-view/internal/store/store.go", "/workspace/agents-view/internal/server/server.go"},
				Source:         "demo",
				StartedAt:      now.Add(-9 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "apply_patch", summary: "apply_patch · store.go (lock-free snapshot copy)", file: "/workspace/agents-view/internal/store/store.go", inTok: 2600, outTok: 1200, cache: 3100, cpu: 16.4, mem: 4.1},
				{state: model.StateRunningCmd, evType: "command", tool: "shell", summary: "shell: go test -bench=. ./internal/store", inTok: 950, outTok: 280, cache: 1400, cpu: 34.2, mem: 4.5, errCode: &exitZero},
				{state: model.StateReading, evType: "file_read", tool: "read_file", summary: "read_file · server.go", file: "/workspace/agents-view/internal/server/server.go", inTok: 2200, outTok: 310, cache: 2100, cpu: 5.8, mem: 4.0},
				{state: model.StateError, evType: "error", tool: "shell", summary: "shell: race detected in test_sse_close (exit 1)", file: "/workspace/agents-view/internal/server/server_test.go", inTok: 1200, outTok: 410, cache: 900, cpu: 19.0, mem: 4.2, errCode: &exitOne},
				{state: model.StateCoding, evType: "file_edit", tool: "apply_patch", summary: "apply_patch · server.go (fix SSE channel teardown)", file: "/workspace/agents-view/internal/server/server.go", inTok: 2800, outTok: 1350, cache: 3400, cpu: 14.9, mem: 4.1},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-agy-1",
				Name:           "Antigravity · agents-view",
				Kind:           model.KindAntigravity,
				State:          model.StateThinking,
				Model:          "gemini-2.5-pro",
				Workspace:      "/workspace/agents-view",
				Project:        "agents-view",
				GitBranch:      "feat/studio-canvas",
				PID:            42990,
				CPUPercent:     11.4,
				MemPercent:     5.2,
				CurrentAction:  "Designing workstation canvas animations",
				CurrentTool:    "edit_file",
				CurrentFile:    "/workspace/agents-view/web/js/canvas.js",
				Tokens:         model.TokenUsage{Input: 62500, Output: 14800, CacheRead: 44100},
				ToolCounts:     map[string]int{"read_file": 11, "edit_file": 9, "run_command": 5, "write_file": 4},
				TouchedFiles:   []string{"/workspace/agents-view/web/js/canvas.js", "/workspace/agents-view/web/styles.css"},
				Source:         "demo",
				StartedAt:      now.Add(-19 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "edit_file", summary: "edit_file · canvas.js (animated packet beams)", file: "/workspace/agents-view/web/js/canvas.js", inTok: 3900, outTok: 1900, cache: 6100, cpu: 13.7, mem: 5.3},
				{state: model.StateCoding, evType: "file_edit", tool: "edit_file", summary: "edit_file · styles.css (glassmorphic HUD)", file: "/workspace/agents-view/web/styles.css", inTok: 2100, outTok: 1120, cache: 4000, cpu: 9.8, mem: 5.1},
				{state: model.StateRunningCmd, evType: "command", tool: "run_command", summary: "run_command: go build ./cmd/agents-view", inTok: 900, outTok: 250, cache: 1800, cpu: 27.5, mem: 5.4, errCode: &exitZero},
				{state: model.StateThinking, evType: "thinking", tool: "", summary: "Planning multi-agent workspace cluster layout", inTok: 2400, outTok: 1080, cache: 5200, cpu: 11.2, mem: 5.2},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-opencode-1",
				Name:           "OpenCode · design-system",
				Kind:           model.KindOpenCode,
				State:          model.StateReading,
				Model:          "claude-3-7-sonnet",
				Workspace:      "/workspace/design-system",
				Project:        "design-system",
				GitBranch:      "chore/tokens-v3",
				PID:            43211,
				CPUPercent:     6.8,
				MemPercent:     2.4,
				CurrentAction:  "Auditing color contrast across dark tokens",
				CurrentTool:    "grep",
				CurrentFile:    "/workspace/design-system/tokens/dark.json",
				Tokens:         model.TokenUsage{Input: 21300, Output: 5100, CacheRead: 11200},
				ToolCounts:     map[string]int{"grep": 7, "read": 6, "write": 3},
				TouchedFiles:   []string{"/workspace/design-system/tokens/dark.json", "/workspace/design-system/src/Button.tsx"},
				Source:         "demo",
				StartedAt:      now.Add(-6 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateReading, evType: "file_read", tool: "grep", summary: "grep · scanning contrast ratios in tokens/", file: "/workspace/design-system/tokens/dark.json", inTok: 1600, outTok: 390, cache: 1400, cpu: 7.4, mem: 2.4},
				{state: model.StateCoding, evType: "file_edit", tool: "write", summary: "write · Button.tsx (focus-visible ring)", file: "/workspace/design-system/src/Button.tsx", inTok: 2300, outTok: 980, cache: 2100, cpu: 11.6, mem: 2.6},
				{state: model.StateRunningCmd, evType: "command", tool: "bash", summary: "bash: pnpm test --filter @ui/tokens", inTok: 800, outTok: 210, cache: 900, cpu: 21.1, mem: 2.9, errCode: &exitZero},
				{state: model.StateIdle, evType: "status", tool: "", summary: "Token migration complete · idle", inTok: 300, outTok: 120, cache: 400, cpu: 0.4, mem: 2.2},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-aider-1",
				Name:           "Aider · payments-api",
				Kind:           model.KindAider,
				State:          model.StateWaiting,
				Model:          "deepseek-r1",
				Workspace:      "/workspace/payments-api",
				Project:        "payments-api",
				GitBranch:      "docs/openapi-spec",
				PID:            43588,
				CPUPercent:     1.8,
				MemPercent:     1.9,
				CurrentAction:  "Waiting for commit approval",
				CurrentTool:    "git_diff",
				CurrentFile:    "/workspace/payments-api/api/openapi.yaml",
				Tokens:         model.TokenUsage{Input: 14900, Output: 4300, CacheRead: 6200},
				ToolCounts:     map[string]int{"edit": 4, "git_diff": 3, "read": 5},
				TouchedFiles:   []string{"/workspace/payments-api/api/openapi.yaml"},
				Source:         "demo",
				StartedAt:      now.Add(-11 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "edit", summary: "edit · openapi.yaml (add /v2/payouts schema)", file: "/workspace/payments-api/api/openapi.yaml", inTok: 1900, outTok: 870, cache: 1200, cpu: 8.9, mem: 2.1},
				{state: model.StateRunningCmd, evType: "command", tool: "shell", summary: "shell: spectral lint api/openapi.yaml", inTok: 600, outTok: 180, cache: 500, cpu: 14.3, mem: 2.2, errCode: &exitZero},
				{state: model.StateWaiting, evType: "status", tool: "", summary: "OpenAPI lint clean · waiting for next prompt", inTok: 400, outTok: 140, cache: 300, cpu: 0.9, mem: 1.9},
			},
		},
		// --- Dedicated Spawned Subagent Micro-Drones (linked to Parent Lead Agents!) ---
		{
			agent: model.Agent{
				ID:             "demo-sub-claude-tests",
				Name:           "Test Runner · payments-api",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-haiku-4-5",
				Workspace:      "/workspace/payments-api",
				Project:        "payments-api",
				GitBranch:      "feat/idempotency-keys",
				IsSubagent:     true,
				ParentID:       "demo-claude-1",
				ParentName:     "Claude Code · payments-api",
				Role:           "Test Runner",
				CPUPercent:     9.4,
				MemPercent:     1.2,
				CurrentAction:  "Generating HMAC replay edge-case tests",
				CurrentTool:    "Edit",
				CurrentFile:    "/workspace/payments-api/internal/webhook/verify_test.go",
				Tokens:         model.TokenUsage{Input: 12400, Output: 3100, CacheRead: 8200},
				ToolCounts:     map[string]int{"Edit": 5, "Bash": 4, "Read": 3},
				TouchedFiles:   []string{"/workspace/payments-api/internal/webhook/verify_test.go"},
				Source:         "demo",
				StartedAt:      now.Add(-5 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "Edit", summary: "Edit · verify_test.go (clock-skew fuzz tests)", file: "/workspace/payments-api/internal/webhook/verify_test.go", inTok: 1400, outTok: 620, cache: 1800, cpu: 10.2, mem: 1.3},
				{state: model.StateRunningCmd, evType: "command", tool: "Bash", summary: "Bash: go test -v ./internal/webhook/...", file: "/workspace/payments-api/internal/webhook/verify_test.go", inTok: 700, outTok: 210, cache: 900, cpu: 18.5, mem: 1.5, errCode: &exitZero},
				{state: model.StateCoding, evType: "file_edit", tool: "Edit", summary: "Edit · verify_test.go (reporting 24/24 PASS to Lead)", file: "/workspace/payments-api/internal/webhook/verify_test.go", inTok: 900, outTok: 340, cache: 1100, cpu: 7.1, mem: 1.2},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-sub-claude-sec",
				Name:           "Security Auditor · payments-api",
				Kind:           model.KindClaude,
				State:          model.StateReading,
				Model:          "claude-haiku-4-5",
				Workspace:      "/workspace/payments-api",
				Project:        "payments-api",
				GitBranch:      "feat/idempotency-keys",
				IsSubagent:     true,
				ParentID:       "demo-claude-1",
				ParentName:     "Claude Code · payments-api",
				Role:           "Security Auditor",
				CPUPercent:     5.1,
				MemPercent:     1.0,
				CurrentAction:  "Auditing constant-time signature comparisons",
				CurrentTool:    "Grep",
				CurrentFile:    "/workspace/payments-api/internal/webhook/crypto.go",
				Tokens:         model.TokenUsage{Input: 9800, Output: 1950, CacheRead: 6400},
				ToolCounts:     map[string]int{"Grep": 6, "Read": 5},
				TouchedFiles:   []string{"/workspace/payments-api/internal/webhook/crypto.go"},
				Source:         "demo",
				StartedAt:      now.Add(-4 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateReading, evType: "file_read", tool: "Grep", summary: "Grep · scanning subtle.ConstantTimeCompare usage", file: "/workspace/payments-api/internal/webhook/crypto.go", inTok: 1200, outTok: 280, cache: 1600, cpu: 5.4, mem: 1.0},
				{state: model.StateThinking, evType: "thinking", tool: "", summary: "Verifying nonce TTL bounds for parent Lead", inTok: 850, outTok: 410, cache: 1100, cpu: 6.2, mem: 1.1},
				{state: model.StateCoding, evType: "file_edit", tool: "Edit", summary: "Edit · security_audit.md (0 critical findings)", file: "/workspace/payments-api/docs/security_audit.md", inTok: 1100, outTok: 520, cache: 1300, cpu: 8.0, mem: 1.1},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-sub-agy-lookdev",
				Name:           "Look-Dev Scout · agents-view",
				Kind:           model.KindAntigravity,
				State:          model.StateCoding,
				Model:          "gemini-2.5-flash",
				Workspace:      "/workspace/agents-view",
				Project:        "agents-view",
				GitBranch:      "feat/studio-canvas",
				IsSubagent:     true,
				ParentID:       "demo-agy-1",
				ParentName:     "Antigravity · agents-view",
				Role:           "Look-Dev Scout",
				CPUPercent:     7.8,
				MemPercent:     1.6,
				CurrentAction:  "Tuning Golden Sunset sky dome shaders",
				CurrentTool:    "edit_file",
				CurrentFile:    "/workspace/agents-view/web/js/scene_env.js",
				Tokens:         model.TokenUsage{Input: 18600, Output: 4200, CacheRead: 11500},
				ToolCounts:     map[string]int{"read_file": 7, "edit_file": 5},
				TouchedFiles:   []string{"/workspace/agents-view/web/js/scene_env.js"},
				Source:         "demo",
				StartedAt:      now.Add(-7 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "edit_file", summary: "edit_file · scene_env.js (parallax skyline bloom)", file: "/workspace/agents-view/web/js/scene_env.js", inTok: 1800, outTok: 790, cache: 2400, cpu: 8.6, mem: 1.6},
				{state: model.StateReading, evType: "file_read", tool: "read_file", summary: "read_file · robots.js (tether spline points)", file: "/workspace/agents-view/web/js/robots.js", inTok: 1300, outTok: 260, cache: 1900, cpu: 5.2, mem: 1.5},
				{state: model.StateThinking, evType: "thinking", tool: "", summary: "Syncing shader palette with Antigravity Lead", inTok: 1100, outTok: 480, cache: 1700, cpu: 7.4, mem: 1.5},
			},
		},
		{
			agent: model.Agent{
				ID:             "demo-sub-codex-bench",
				Name:           "Bench Worker · agents-view",
				Kind:           model.KindCodex,
				State:          model.StateCoding,
				Model:          "gpt-5-mini",
				Workspace:      "/workspace/agents-view",
				Project:        "agents-view",
				GitBranch:      "main",
				IsSubagent:     true,
				ParentID:       "demo-codex-1",
				ParentName:     "Codex CLI · agents-view",
				Role:           "Bench Worker",
				CPUPercent:     14.8,
				MemPercent:     1.8,
				CurrentAction:  "Profiling 200-client SSE fan-out latency",
				CurrentTool:    "shell",
				CurrentFile:    "/workspace/agents-view/internal/store/bench_test.go",
				Tokens:         model.TokenUsage{Input: 11200, Output: 2800, CacheRead: 5900},
				ToolCounts:     map[string]int{"shell": 6, "apply_patch": 3},
				TouchedFiles:   []string{"/workspace/agents-view/internal/store/bench_test.go"},
				Source:         "demo",
				StartedAt:      now.Add(-6 * time.Minute),
				LastActivityAt: now,
				Demo:           true,
			},
			steps: []demoStep{
				{state: model.StateCoding, evType: "file_edit", tool: "apply_patch", summary: "apply_patch · bench_test.go (zero-alloc snapshot bench)", file: "/workspace/agents-view/internal/store/bench_test.go", inTok: 1200, outTok: 540, cache: 1100, cpu: 11.4, mem: 1.7},
				{state: model.StateRunningCmd, evType: "command", tool: "shell", summary: "shell: go test -bench=BenchmarkFanout ./internal/store", file: "/workspace/agents-view/internal/store/bench_test.go", inTok: 650, outTok: 190, cache: 800, cpu: 22.1, mem: 1.9, errCode: &exitZero},
				{state: model.StateReading, evType: "file_read", tool: "read_file", summary: "read_file · store.go (verifying mutex hold time)", file: "/workspace/agents-view/internal/store/store.go", inTok: 950, outTok: 240, cache: 1000, cpu: 6.0, mem: 1.7},
			},
		},
	}
}

type swarmLeadSpec struct {
	kind     model.AgentKind
	model    string
	subModel string
	project  string
	branch   string
	editTool string
	readTool string
	cmdTool  string
	grepTool string
	files    []string
	cmdLine  string
}

type swarmRoleSpec struct {
	role   string
	slug   string
	action string
	cmd    string
}

func swarmInitialState(idx int) model.AgentState {
	// Deterministic permutation over 0..99 (gcd(29, 100) == 1) producing:
	// ~55% coding, ~15% running_cmd, ~10% thinking, ~8% reading, ~4% waiting, ~3% error, ~5% idle.
	p := (idx*29 + 7) % 100
	switch {
	case p < 55:
		return model.StateCoding
	case p < 70:
		return model.StateRunningCmd
	case p < 80:
		return model.StateThinking
	case p < 88:
		return model.StateReading
	case p < 92:
		return model.StateWaiting
	case p < 95:
		return model.StateError
	default:
		return model.StateIdle
	}
}

func buildSwarmDemoFleet(now time.Time, total int) []*demoBlueprint {
	exitZero := 0
	exitOne := 1

	leadSpecs := []swarmLeadSpec{
		{
			kind: model.KindClaude, model: "claude-sonnet-4-6", subModel: "claude-haiku-4-5",
			project: "payments-api", branch: "feat/idempotency-keys",
			editTool: "Edit", readTool: "Read", cmdTool: "Bash", grepTool: "Grep",
			files:   []string{"internal/webhook/verify.go", "internal/ledger/idempotency.go", "internal/payouts/retry.go", "internal/webhook/crypto.go"},
			cmdLine: "go test -race ./internal/webhook/...",
		},
		{
			kind: model.KindCodex, model: "gpt-5-codex", subModel: "gpt-5-mini",
			project: "agents-view", branch: "feat/swarm-100",
			editTool: "apply_patch", readTool: "read_file", cmdTool: "shell", grepTool: "grep",
			files:   []string{"internal/store/store.go", "internal/server/server.go", "internal/collector/demo.go", "internal/store/bench_test.go"},
			cmdLine: "go test -bench=BenchmarkFanout ./internal/store",
		},
		{
			kind: model.KindAntigravity, model: "gemini-2.5-pro", subModel: "gemini-2.5-flash",
			project: "checkout-web", branch: "feat/one-click-pay",
			editTool: "edit_file", readTool: "read_file", cmdTool: "run_command", grepTool: "grep",
			files:   []string{"src/checkout/CartSummary.tsx", "src/checkout/PaymentForm.tsx", "src/hooks/usePaymentIntent.ts", "src/api/orders.ts"},
			cmdLine: "pnpm test --filter checkout-web",
		},
		{
			kind: model.KindGemini, model: "gemini-2.5-pro", subModel: "gemini-2.5-flash",
			project: "search-indexer", branch: "perf/hnsw-sharding",
			editTool: "edit_file", readTool: "read_file", cmdTool: "run_command", grepTool: "grep",
			files:   []string{"pkg/index/hnsw.go", "pkg/query/rerank.go", "pkg/ingest/pipeline.go", "pkg/shard/router.go"},
			cmdLine: "go test ./pkg/index/...",
		},
		{
			kind: model.KindOpenCode, model: "claude-3-7-sonnet", subModel: "claude-3-5-haiku",
			project: "auth-gateway", branch: "fix/oidc-pkce-refresh",
			editTool: "write", readTool: "read", cmdTool: "bash", grepTool: "grep",
			files:   []string{"internal/oidc/pkce.go", "internal/jwt/rotate.go", "internal/session/cookie.go", "internal/rbac/policy.go"},
			cmdLine: "go test ./internal/oidc/...",
		},
		{
			kind: model.KindAider, model: "deepseek-r1", subModel: "deepseek-chat",
			project: "billing-worker", branch: "feat/usage-metering",
			editTool: "edit", readTool: "read", cmdTool: "shell", grepTool: "git_diff",
			files:   []string{"worker/meter/aggregator.py", "worker/invoice/render.py", "worker/stripe/sync.py", "worker/queue/consumer.py"},
			cmdLine: "pytest -q worker/tests/",
		},
		{
			kind: model.KindCursor, model: "claude-sonnet-4-6", subModel: "claude-haiku-4-5",
			project: "ml-pipeline", branch: "feat/feature-store-v2",
			editTool: "edit_file", readTool: "read_file", cmdTool: "run_command", grepTool: "grep",
			files:   []string{"pipelines/features/embed.py", "pipelines/eval/metrics.py", "pipelines/serve/batcher.py", "pipelines/train/lora.py"},
			cmdLine: "pytest -q pipelines/eval/",
		},
		{
			kind: model.KindWindsurf, model: "claude-sonnet-4-6", subModel: "claude-haiku-4-5",
			project: "design-system", branch: "chore/tokens-v3",
			editTool: "edit_file", readTool: "read_file", cmdTool: "run_command", grepTool: "grep",
			files:   []string{"tokens/dark.json", "src/components/Button.tsx", "src/components/Dialog.tsx", "src/theme/contrast.ts"},
			cmdLine: "pnpm test --filter @ui/tokens",
		},
		{
			kind: model.KindCopilot, model: "gpt-5", subModel: "gpt-5-mini",
			project: "mobile-sdk", branch: "feat/offline-queue",
			editTool: "edit_file", readTool: "read_file", cmdTool: "bash", grepTool: "grep",
			files:   []string{"Sources/Sync/OfflineQueue.swift", "Sources/Net/RetryClient.swift", "Sources/Cache/SQLiteStore.swift", "Sources/Auth/Keychain.swift"},
			cmdLine: "swift test --filter OfflineQueueTests",
		},
		{
			kind: model.KindClaude, model: "claude-opus-4-6", subModel: "claude-haiku-4-5",
			project: "infra-terraform", branch: "ops/multi-region-eks",
			editTool: "Edit", readTool: "Read", cmdTool: "Bash", grepTool: "Grep",
			files:   []string{"modules/eks/nodegroups.tf", "modules/vpc/peering.tf", "envs/prod/main.tf", "modules/rds/replica.tf"},
			cmdLine: "terraform validate && tflint",
		},
		{
			kind: model.KindCodex, model: "gpt-5-codex", subModel: "gpt-5-mini",
			project: "docs-portal", branch: "docs/api-v3-guides",
			editTool: "apply_patch", readTool: "read_file", cmdTool: "shell", grepTool: "grep",
			files:   []string{"content/api/webhooks.mdx", "content/guides/streaming.mdx", "src/components/CodeTabs.tsx", "scripts/check-links.mjs"},
			cmdLine: "pnpm run check-links",
		},
		{
			kind: model.KindAntigravity, model: "gemini-2.5-pro", subModel: "gemini-2.5-flash",
			project: "realtime-sync", branch: "feat/crdt-compaction",
			editTool: "edit_file", readTool: "read_file", cmdTool: "run_command", grepTool: "grep",
			files:   []string{"src/crdt/merkle.rs", "src/ws/fanout.rs", "src/storage/wal.rs", "src/protocol/delta.rs"},
			cmdLine: "cargo test --release crdt::",
		},
	}

	roles := []swarmRoleSpec{
		{"Test Runner", "test-runner", "Executing parallel unit & race test suites", "go test -race ./..."},
		{"Doc Scout", "doc-scout", "Indexing API contracts and migration notes", "mdlint docs/"},
		{"Type Checker", "type-checker", "Verifying strict type signatures across modules", "tsc --noEmit"},
		{"Perf Profiler", "perf-profiler", "Profiling p99 latency and heap allocations", "go test -bench=. -benchmem"},
		{"Schema Auditor", "schema-auditor", "Validating OpenAPI and database schema invariants", "spectral lint openapi.yaml"},
		{"Migration Bot", "migration-bot", "Verifying backward-compatible DDL migrations", "migrate validate ./migrations"},
		{"Lint Guard", "lint-guard", "Running static analysis and formatting checks", "golangci-lint run ./..."},
		{"API Fuzzer", "api-fuzzer", "Fuzzing boundary payloads and timeout paths", "go test -fuzz=FuzzHandler -fuzztime=5s"},
		{"Diff Reviewer", "diff-reviewer", "Auditing staged hunks for regression risks", "git diff --stat"},
		{"Cache Tuner", "cache-tuner", "Tuning cache TTLs and tag invalidation keys", "bench-cache --burst"},
		{"SQL Planner", "sql-planner", "Inspecting EXPLAIN ANALYZE query plans", "sqlcheck --explain"},
		{"UI Snapshot", "ui-snapshot", "Capturing visual regression snapshots", "playwright test --grep snapshot"},
		{"Security Auditor", "sec-auditor", "Auditing constant-time crypto and secret hygiene", "gosec ./..."},
		{"Bundle Analyzer", "bundle-analyzer", "Measuring bundle chunks and tree-shaking", "vite build --report"},
		{"Trace Collector", "trace-collector", "Verifying OpenTelemetry span propagation", "otel-verify --strict"},
		{"Mock Builder", "mock-builder", "Regenerating deterministic service test stubs", "mockgen ./..."},
		{"Contract Tester", "contract-tester", "Running consumer-driven contract assertions", "pact-verifier run"},
		{"Log Triage", "log-triage", "Clustering structured error signatures", "logcheck --level=error"},
		{"Dep Upgrader", "dep-upgrader", "Auditing transitive dependency advisories", "govulncheck ./..."},
		{"Edge Verifier", "edge-verifier", "Validating edge routing headers and redirects", "edge-check --routes"},
		{"Chaos Probe", "chaos-probe", "Injecting transient latency fault scenarios", "chaos-test --p99=250ms"},
	}

	leadCount := len(leadSpecs)
	if total < 24 {
		leadCount = total / 3
		if leadCount < 3 {
			leadCount = 3
		}
		if leadCount > len(leadSpecs) {
			leadCount = len(leadSpecs)
		}
	}

	fleet := make([]*demoBlueprint, 0, total)
	leads := make([]model.Agent, 0, leadCount)

	stateActionAndTool := func(st model.AgentState, spec swarmLeadSpec, file, roleAction, cmd string) (string, string, float64) {
		base := filepath.Base(file)
		switch st {
		case model.StateCoding:
			return fmt.Sprintf("%s · %s (%s)", spec.editTool, base, roleAction), spec.editTool, 12.5
		case model.StateRunningCmd:
			return fmt.Sprintf("%s: %s", spec.cmdTool, cmd), spec.cmdTool, 24.8
		case model.StateThinking:
			return fmt.Sprintf("Planning next steps for %s", base), "", 9.2
		case model.StateReading:
			return fmt.Sprintf("%s · inspecting %s", spec.readTool, base), spec.readTool, 6.1
		case model.StateWaiting:
			return fmt.Sprintf("Checks green on %s · awaiting review", base), "", 1.4
		case model.StateError:
			return fmt.Sprintf("%s: test failure in %s (exit 1)", spec.cmdTool, base), spec.cmdTool, 17.5
		default:
			return fmt.Sprintf("Completed pass on %s · idle", base), "", 0.5
		}
	}

	// 1. Build Lead Agents
	for i := 0; i < leadCount; i++ {
		spec := leadSpecs[i]
		ws := "/workspace/" + spec.project
		primaryFile := ws + "/" + spec.files[0]
		secondFile := ws + "/" + spec.files[1]
		thirdFile := ws + "/" + spec.files[2]

		state := swarmInitialState(i)
		if i < 2 {
			// Keep Leads 0 and 1 actively coding on primary files for deliberate conflict detection.
			state = model.StateCoding
		}
		action, tool, baseCPU := stateActionAndTool(state, spec, primaryFile, "implementing core changes", spec.cmdLine)

		leadID := fmt.Sprintf("demo-swarm-lead-%02d", i+1)
		leadName := fmt.Sprintf("%s · %s", model.DisplayNameForKind(spec.kind), spec.project)

		inTok := int64(28000 + (i*7319)%52000)
		outTok := int64(6400 + (i*2131)%14500)
		cacheTok := int64(16000 + (i*5413)%38000)

		agent := model.Agent{
			ID:            leadID,
			Name:          leadName,
			Kind:          spec.kind,
			State:         state,
			Model:         spec.model,
			Workspace:     ws,
			Project:       spec.project,
			GitBranch:     spec.branch,
			PID:           44000 + i*17,
			CPUPercent:    baseCPU + float64(i%5)*0.7,
			MemPercent:    2.6 + float64(i%4)*0.65,
			CurrentAction: action,
			CurrentTool:   tool,
			CurrentFile:   primaryFile,
			Tokens:        model.TokenUsage{Input: inTok, Output: outTok, CacheRead: cacheTok},
			ToolCounts: map[string]int{
				spec.editTool: 6 + (i % 7),
				spec.readTool: 8 + (i % 9),
				spec.cmdTool:  4 + (i % 5),
				spec.grepTool: 3 + (i % 6),
			},
			TouchedFiles:   []string{primaryFile, secondFile, thirdFile},
			Source:         "demo",
			StartedAt:      now.Add(-time.Duration(8+i*2) * time.Minute),
			LastActivityAt: now.Add(-time.Duration(i*2) * time.Second),
			Demo:           true,
		}

		steps := []demoStep{
			{state: model.StateCoding, evType: "file_edit", tool: spec.editTool, summary: fmt.Sprintf("%s · %s (refining core path)", spec.editTool, filepath.Base(primaryFile)), file: primaryFile, inTok: 2400, outTok: 1150, cache: 3200, cpu: 14.2, mem: agent.MemPercent},
			{state: model.StateReading, evType: "file_read", tool: spec.readTool, summary: fmt.Sprintf("%s · %s", spec.readTool, filepath.Base(secondFile)), file: secondFile, inTok: 1800, outTok: 360, cache: 2100, cpu: 6.4, mem: agent.MemPercent},
			{state: model.StateRunningCmd, evType: "command", tool: spec.cmdTool, summary: fmt.Sprintf("%s: %s", spec.cmdTool, spec.cmdLine), file: primaryFile, inTok: 950, outTok: 290, cache: 1400, cpu: 26.5, mem: agent.MemPercent + 0.3, errCode: &exitZero},
			{state: model.StateThinking, evType: "thinking", tool: "", summary: fmt.Sprintf("Coordinating subagent swarm on %s", spec.project), inTok: 1500, outTok: 680, cache: 2500, cpu: 10.4, mem: agent.MemPercent},
			{state: model.StateCoding, evType: "file_edit", tool: spec.editTool, summary: fmt.Sprintf("%s · %s (merging subagent patches)", spec.editTool, filepath.Base(thirdFile)), file: thirdFile, inTok: 2100, outTok: 980, cache: 2800, cpu: 15.1, mem: agent.MemPercent},
		}

		leads = append(leads, agent)
		fleet = append(fleet, &demoBlueprint{agent: agent, steps: steps, idx: i % len(steps)})
	}

	// 2. Build Subagents distributed evenly across Leads
	subCount := total - leadCount
	perLeadAssigned := make([]int, leadCount)

	for s := 0; s < subCount; s++ {
		idx := leadCount + s
		leadIdx := s % leadCount
		slot := perLeadAssigned[leadIdx]
		perLeadAssigned[leadIdx]++

		lead := leads[leadIdx]
		spec := leadSpecs[leadIdx]
		roleSpec := roles[slot%len(roles)]
		roleName := roleSpec.role
		if slot >= len(roles) {
			roleName = fmt.Sprintf("%s %d", roleSpec.role, slot/len(roles)+1)
		}

		ws := lead.Workspace
		state := swarmInitialState(idx)

		// Assign a distinct file per subagent, except two deliberate shared-file collisions
		// with Leads 0 and 1 so conflict detection lights up cleanly.
		var primaryFile string
		isCollision := (s == 0 && leadIdx == 0) || (s == 1 && leadIdx == 1)
		if isCollision {
			primaryFile = lead.CurrentFile
			if !model.IsActiveState(state) {
				state = model.StateCoding
			}
		} else {
			baseRel := spec.files[(slot+1)%len(spec.files)]
			dir := filepath.Dir(baseRel)
			ext := filepath.Ext(baseRel)
			stem := baseRel[:len(baseRel)-len(ext)]
			primaryFile = fmt.Sprintf("%s/%s_%s_%02d%s", ws, stem, roleSpec.slug, slot+1, ext)
			if dir == "." {
				primaryFile = fmt.Sprintf("%s/%s_%02d%s", ws, roleSpec.slug, slot+1, ext)
			}
		}
		secondaryFile := fmt.Sprintf("%s/%s", ws, spec.files[(slot+2)%len(spec.files)])

		action, tool, baseCPU := stateActionAndTool(state, spec, primaryFile, roleSpec.action, roleSpec.cmd)

		inTok := int64(5200 + (s*1913)%18500)
		outTok := int64(1400 + (s*757)%5600)
		cacheTok := int64(3100 + (s*1301)%12400)
		mem := 0.9 + float64(s%6)*0.22

		agent := model.Agent{
			ID:            fmt.Sprintf("demo-swarm-sub-%03d", s+1),
			Name:          fmt.Sprintf("%s · %s", roleName, spec.project),
			Kind:          spec.kind,
			State:         state,
			Model:         spec.subModel,
			Workspace:     ws,
			Project:       spec.project,
			GitBranch:     spec.branch,
			IsSubagent:    true,
			ParentID:      lead.ID,
			ParentName:    lead.Name,
			Role:          roleName,
			CPUPercent:    baseCPU*0.65 + float64(s%5)*0.4,
			MemPercent:    mem,
			CurrentAction: action,
			CurrentTool:   tool,
			CurrentFile:   primaryFile,
			Tokens:        model.TokenUsage{Input: inTok, Output: outTok, CacheRead: cacheTok},
			ToolCounts: map[string]int{
				spec.editTool: 2 + (s % 5),
				spec.readTool: 3 + (s % 6),
				spec.cmdTool:  1 + (s % 4),
				spec.grepTool: 2 + (s % 4),
			},
			TouchedFiles:   []string{primaryFile},
			Source:         "demo",
			StartedAt:      now.Add(-time.Duration(2+(s%14)) * time.Minute),
			LastActivityAt: now.Add(-time.Duration(s%35) * time.Second),
			Demo:           true,
		}

		steps := []demoStep{
			{state: model.StateCoding, evType: "file_edit", tool: spec.editTool, summary: fmt.Sprintf("%s · %s (%s)", spec.editTool, filepath.Base(primaryFile), roleName), file: primaryFile, inTok: 1100, outTok: 480, cache: 1500, cpu: 9.2, mem: mem},
			{state: model.StateRunningCmd, evType: "command", tool: spec.cmdTool, summary: fmt.Sprintf("%s: %s", spec.cmdTool, roleSpec.cmd), file: primaryFile, inTok: 620, outTok: 190, cache: 840, cpu: 17.6, mem: mem + 0.2, errCode: &exitZero},
			{state: model.StateReading, evType: "file_read", tool: spec.readTool, summary: fmt.Sprintf("%s · %s", spec.readTool, filepath.Base(secondaryFile)), file: secondaryFile, inTok: 940, outTok: 210, cache: 1120, cpu: 4.8, mem: mem},
			{state: model.StateThinking, evType: "thinking", tool: "", summary: fmt.Sprintf("Reporting %s findings to %s", roleName, lead.Name), inTok: 700, outTok: 310, cache: 920, cpu: 5.9, mem: mem},
		}
		if s%17 == 0 {
			steps = append(steps, demoStep{
				state: model.StateError, evType: "error", tool: spec.cmdTool,
				summary: fmt.Sprintf("%s: flaky assertion in %s (exit 1)", spec.cmdTool, filepath.Base(primaryFile)),
				file:    primaryFile, inTok: 810, outTok: 270, cache: 650, cpu: 14.1, mem: mem + 0.1, errCode: &exitOne,
			})
		}

		fleet = append(fleet, &demoBlueprint{agent: agent, steps: steps, idx: s % len(steps)})
	}

	return fleet
}

func (d *DemoEngine) loop(ctx context.Context, fleet []*demoBlueprint) {
	defer d.wg.Done()
	if len(fleet) == 0 {
		return
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	isLarge := len(fleet) > 16
	interval := 2600 * time.Millisecond
	if isLarge {
		interval = 1300 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	seq := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			batchSize := 1
			if isLarge {
				batchSize = 4 + rng.Intn(4) // 4..7 agents per tick
				if batchSize > len(fleet) {
					batchSize = len(fleet)
				}
			}

			ts := time.Now()
			batchAgents := make([]model.Agent, 0, batchSize)
			batchEvents := make([]model.ActivityEvent, 0, batchSize)
			picked := make(map[int]struct{}, batchSize)

			for len(batchAgents) < batchSize {
				idx := rng.Intn(len(fleet))
				if _, dup := picked[idx]; dup {
					continue
				}
				picked[idx] = struct{}{}

				seq++
				bp := fleet[idx]
				step := bp.steps[bp.idx%len(bp.steps)]
				bp.idx++

				bp.agent.State = step.state
				bp.agent.CurrentAction = step.summary
				bp.agent.CurrentTool = step.tool
				if step.file != "" {
					bp.agent.CurrentFile = step.file
					bp.agent.TouchedFiles = append([]string{step.file}, bp.agent.TouchedFiles...)
					if len(bp.agent.TouchedFiles) > 12 {
						bp.agent.TouchedFiles = bp.agent.TouchedFiles[:12]
					}
				}
				bp.agent.Tokens.Input += step.inTok
				bp.agent.Tokens.Output += step.outTok
				bp.agent.Tokens.CacheRead += step.cache
				bp.agent.CPUPercent = step.cpu + (rng.Float64()*2.4 - 1.2)
				if bp.agent.CPUPercent < 0.2 {
					bp.agent.CPUPercent = 0.2
				}
				bp.agent.MemPercent = step.mem
				bp.agent.LastActivityAt = ts
				if step.tool != "" {
					if bp.agent.ToolCounts == nil {
						bp.agent.ToolCounts = make(map[string]int)
					}
					bp.agent.ToolCounts[step.tool]++
				}

				detail := ""
				if step.file != "" {
					detail = fmt.Sprintf("File: %s (%s)", filepath.Base(step.file), bp.agent.Project)
				}

				ev := model.ActivityEvent{
					ID:        fmt.Sprintf("demo-ev-%d-%d", ts.UnixNano(), seq),
					AgentID:   bp.agent.ID,
					AgentName: bp.agent.Name,
					AgentKind: bp.agent.Kind,
					Timestamp: ts,
					Type:      step.evType,
					Tool:      step.tool,
					Summary:   step.summary,
					Detail:    detail,
					FilePath:  step.file,
					ExitCode:  step.errCode,
					Source:    "demo",
				}

				batchAgents = append(batchAgents, bp.agent)
				batchEvents = append(batchEvents, ev)
			}

			d.store.RecordBatch(batchAgents, batchEvents)
		}
	}
}
