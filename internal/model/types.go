package model

import "time"

// AgentKind identifies the coding agent product.
type AgentKind string

const (
	KindClaude      AgentKind = "claude"
	KindCodex       AgentKind = "codex"
	KindAntigravity AgentKind = "antigravity"
	KindGemini      AgentKind = "gemini"
	KindOpenCode    AgentKind = "opencode"
	KindAider       AgentKind = "aider"
	KindCursor      AgentKind = "cursor"
	KindWindsurf    AgentKind = "windsurf"
	KindCopilot     AgentKind = "copilot"
	KindCustom      AgentKind = "custom"
)

// AgentState represents the real-time activity state of an agent.
type AgentState string

const (
	StateCoding     AgentState = "coding"
	StateThinking   AgentState = "thinking"
	StateRunningCmd AgentState = "running_cmd"
	StateReading    AgentState = "reading"
	StateWaiting    AgentState = "waiting"
	StateIdle       AgentState = "idle"
	StateError      AgentState = "error"
)

// TokenUsage tracks LLM token consumption for a session.
type TokenUsage struct {
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	CacheRead int64 `json:"cache_read"`
}

// Total returns total tokens processed.
func (t TokenUsage) Total() int64 {
	return t.Input + t.Output
}

// ActivityEvent represents a single observed action by an agent.
type ActivityEvent struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	AgentKind AgentKind `json:"agent_kind"`
	Timestamp time.Time `json:"timestamp"`
	Type      string    `json:"type"` // tool_call, command, file_edit, file_read, thinking, message, status, error
	Tool      string    `json:"tool,omitempty"`
	Summary   string    `json:"summary"`
	Detail    string    `json:"detail,omitempty"`
	FilePath   string    `json:"file_path,omitempty"`
	ExitCode   *int      `json:"exit_code,omitempty"`
	DurationMs int64     `json:"duration_ms,omitempty"`
	TraceID    string    `json:"trace_id,omitempty"`
	SpanID     string    `json:"span_id,omitempty"`
	Source     string    `json:"source"` // transcript, process, hook, demo
}

// Agent represents a monitored coding agent instance/session.
type Agent struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Kind           AgentKind      `json:"kind"`
	State          AgentState     `json:"state"`
	Model          string         `json:"model,omitempty"`
	Workspace      string         `json:"workspace,omitempty"`
	Project        string         `json:"project,omitempty"`
	GitBranch      string         `json:"git_branch,omitempty"`
	Node           string         `json:"node,omitempty"`
	Worktree       string         `json:"worktree,omitempty"`
	PID            int            `json:"pid,omitempty"`
	CPUPercent     float64        `json:"cpu_percent,omitempty"`
	MemPercent     float64        `json:"mem_percent,omitempty"`
	CurrentAction  string         `json:"current_action,omitempty"`
	CurrentTool    string         `json:"current_tool,omitempty"`
	CurrentFile    string         `json:"current_file,omitempty"`
	Tokens         TokenUsage     `json:"tokens"`
	EstimatedCost  float64        `json:"estimated_cost_usd"`
	ToolCounts     map[string]int `json:"tool_counts,omitempty"`
	TouchedFiles   []string       `json:"touched_files,omitempty"`
	Source         string         `json:"source"` // process, transcript, hook, demo
	SessionID      string         `json:"session_id,omitempty"`
	TranscriptPath string         `json:"transcript_path,omitempty"`
	IsSubagent     bool           `json:"is_subagent,omitempty"`
	ParentID       string         `json:"parent_id,omitempty"`
	ParentName     string         `json:"parent_name,omitempty"`
	Role           string         `json:"role,omitempty"`
	StartedAt      time.Time      `json:"started_at"`
	LastActivityAt time.Time      `json:"last_activity_at"`
	Archived       bool           `json:"archived,omitempty"`
	Demo           bool           `json:"demo,omitempty"`
}

// FileConflict flags when multiple active agents touch the same file.
type FileConflict struct {
	FilePath   string   `json:"file_path"`
	AgentIDs   []string `json:"agent_ids"`
	AgentNames []string `json:"agent_names"`
}

// FleetStats summarizes metrics across all monitored agents.
type FleetStats struct {
	TotalAgents       int        `json:"total_agents"`
	LeadAgents        int        `json:"lead_agents"`
	Subagents         int        `json:"subagents"`
	ArchivedSubagents int        `json:"archived_subagents,omitempty"`
	ActiveAgents      int        `json:"active_agents"`
	IdleAgents       int        `json:"idle_agents"`
	ErrorAgents      int        `json:"error_agents"`
	ConflictCount    int        `json:"conflict_count"`
	TotalEvents      int        `json:"total_events"`
	TotalToolCall    int        `json:"total_tool_calls"`
	Tokens           TokenUsage `json:"tokens"`
	EstimatedCostUSD float64    `json:"estimated_cost_usd"`
}

// Alert represents an active operational guardrail or anomaly alert.
type Alert struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`     // stuck_loop, budget_exceeded, agent_budget, context_high, file_conflict, error, waiting
	Severity  string    `json:"severity"` // critical, warning, info
	AgentID   string    `json:"agent_id,omitempty"`
	AgentName string    `json:"agent_name,omitempty"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// GuardrailConfig configures spend limits, context warnings, and loop detection thresholds.
type GuardrailConfig struct {
	FleetBudgetUSD   float64 `json:"fleet_budget_usd"` // 0 = disabled
	AgentBudgetUSD   float64 `json:"agent_budget_usd"` // 0 = disabled
	ContextWarnPct   int     `json:"context_warn_pct"` // default 85
	LoopThreshold    int     `json:"loop_threshold"`   // default 4
	AutoStopOnLoop   bool    `json:"auto_stop_on_loop"`
	AutoStopOnBudget bool    `json:"auto_stop_on_budget"`
}

// TranscriptEntry represents a normalized message, tool call, or output entry from an agent transcript.
type TranscriptEntry struct {
	Timestamp time.Time `json:"timestamp,omitempty"`
	Role      string    `json:"role"` // assistant, tool, output, error, user, thinking
	Tool      string    `json:"tool,omitempty"`
	Title     string    `json:"title,omitempty"`
	Content   string    `json:"content"`
	ExitCode  *int      `json:"exit_code,omitempty"`
}

// PendingApproval represents an interactive tool or action approval awaiting operator decision.
type PendingApproval struct {
	ID        string    `json:"id"`
	AgentID   string    `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	Tool      string    `json:"tool"`
	Summary   string    `json:"summary"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// DailySpendPoint aggregates cumulative usage and cost metrics for a single calendar day.
type DailySpendPoint struct {
	Date        string  `json:"date"` // YYYY-MM-DD
	Tokens      int64   `json:"tokens"`
	CacheRead   int64   `json:"cache_read"`
	CostUSD     float64 `json:"cost_usd"`
	ErrorCount  int     `json:"error_count"`
	FilesEdited int     `json:"files_edited"`
}

// SpendDigest summarizes rolling today, 7-day, and 30-day fleet spend and token totals.
type SpendDigest struct {
	TodayUSD   float64           `json:"today_usd"`
	Last7dUSD  float64           `json:"last_7d_usd"`
	Last30dUSD float64           `json:"last_30d_usd"`
	TodayTok   int64             `json:"today_tokens"`
	Last7dTok  int64             `json:"last_7d_tokens"`
	Last30dTok int64             `json:"last_30d_tokens"`
	Days       []DailySpendPoint `json:"days"`
}

// AnalyticsBucket aggregates agent counts, tokens, and cost for a single dimension key.
type AnalyticsBucket struct {
	Key     string  `json:"key"`
	Agents  int     `json:"agents"`
	Tokens  int64   `json:"tokens"`
	CostUSD float64 `json:"cost_usd"`
}

// FileHotspot summarizes cross-agent touch frequency and contention on a file.
type FileHotspot struct {
	FilePath    string   `json:"file_path"`
	PackageDir  string   `json:"package_dir"`
	Repo        string   `json:"repo,omitempty"`
	AgentIDs    []string `json:"agent_ids"`
	AgentNames  []string `json:"agent_names"`
	TouchCount  int      `json:"touch_count"`
	HasConflict bool     `json:"has_conflict"`
}

// PackageOverlap flags when multiple active agents touch files in the same package directory.
type PackageOverlap struct {
	PackageDir  string   `json:"package_dir"`
	Repo        string   `json:"repo,omitempty"`
	Files       []string `json:"files"`
	AgentIDs    []string `json:"agent_ids"`
	AgentNames  []string `json:"agent_names"`
	HasConflict bool     `json:"has_conflict"`
}

// EfficiencyInsight highlights an actionable cost, context, overlap, or reliability issue.
type EfficiencyInsight struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`     // low_cache, high_context, retry_loop, pkg_overlap
	Severity   string `json:"severity"` // warning, info
	AgentID    string `json:"agent_id,omitempty"`
	AgentName  string `json:"agent_name,omitempty"`
	Title      string `json:"title"`
	Detail     string `json:"detail"`
	ActionHint string `json:"action_hint"`
}

// FleetAnalytics summarizes cost, cache efficiency, latency, and swarm intelligence across the fleet.
type FleetAnalytics struct {
	ByModel          []AnalyticsBucket   `json:"by_model,omitempty"`
	ByRepo           []AnalyticsBucket   `json:"by_repo,omitempty"`
	ByNode           []AnalyticsBucket   `json:"by_node,omitempty"`
	CacheHitPct      float64             `json:"cache_hit_pct"`
	AvgToolLatencyMs float64             `json:"avg_tool_latency_ms,omitempty"`
	FileHotspots     []FileHotspot       `json:"file_hotspots,omitempty"`
	PackageOverlaps  []PackageOverlap    `json:"package_overlaps,omitempty"`
	Insights         []EfficiencyInsight `json:"insights,omitempty"`
}

// HistoryFrameSummary provides lightweight metadata for a recorded replay frame.
type HistoryFrameSummary struct {
	Index       int       `json:"index"`
	Timestamp   time.Time `json:"timestamp"`
	TotalAgents int       `json:"total_agents"`
	ActiveCount int       `json:"active_count"`
	AlertCount  int       `json:"alert_count"`
	CostUSD     float64   `json:"cost_usd"`
}

// HistoryFrame wraps a recorded historical FleetSnapshot with its buffer index.
type HistoryFrame struct {
	Index    int           `json:"index"`
	Snapshot FleetSnapshot `json:"snapshot"`
}

// FleetSnapshot is the full state broadcast to connected UI clients.
type FleetSnapshot struct {
	Timestamp        time.Time         `json:"timestamp"`
	ServerStart      time.Time         `json:"server_start"`
	DemoMode         bool              `json:"demo_mode"`
	ReadOnly         bool              `json:"read_only,omitempty"`
	HostName         string            `json:"hostname"`
	Stats            FleetStats        `json:"stats"`
	Conflicts        []FileConflict    `json:"conflicts,omitempty"`
	Alerts           []Alert           `json:"alerts,omitempty"`
	PendingApprovals []PendingApproval `json:"pending_approvals,omitempty"`
	Guardrails       GuardrailConfig   `json:"guardrails"`
	Analytics        FleetAnalytics    `json:"analytics"`
	Agents           []Agent           `json:"agents"`
	Events           []ActivityEvent   `json:"events"`
}

// HookEvent is the payload accepted by POST /api/events.
// It supports both native agents-view payloads and Claude Code hook payloads.
type HookEvent struct {
	// Native fields
	AgentID   string     `json:"agent_id,omitempty"`
	AgentName string     `json:"agent_name,omitempty"`
	AgentKind AgentKind  `json:"agent_kind,omitempty"`
	State     AgentState `json:"state,omitempty"`
	Model     string     `json:"model,omitempty"`
	Workspace string     `json:"workspace,omitempty"`
	Project   string     `json:"project,omitempty"`
	GitBranch  string      `json:"git_branch,omitempty"`
	Node       string      `json:"node,omitempty"`
	Type       string      `json:"type,omitempty"`
	Tool       string      `json:"tool,omitempty"`
	Summary    string      `json:"summary,omitempty"`
	Detail     string      `json:"detail,omitempty"`
	FilePath   string      `json:"file_path,omitempty"`
	ExitCode   *int        `json:"exit_code,omitempty"`
	DurationMs int64       `json:"duration_ms,omitempty"`
	TraceID    string      `json:"trace_id,omitempty"`
	SpanID     string      `json:"span_id,omitempty"`
	Tokens     *TokenUsage `json:"tokens,omitempty"`
	IsSubagent bool        `json:"is_subagent,omitempty"`
	ParentID   string      `json:"parent_id,omitempty"`
	ParentName string      `json:"parent_name,omitempty"`
	Role       string      `json:"role,omitempty"`

	// Claude Code / generic hook compatibility fields
	SessionID     string                 `json:"session_id,omitempty"`
	HookEventName string                 `json:"hook_event_name,omitempty"`
	ToolName      string                 `json:"tool_name,omitempty"`
	ToolInput     map[string]interface{} `json:"tool_input,omitempty"`
	CWD           string                 `json:"cwd,omitempty"`
	AgentType     string                 `json:"agent_type,omitempty"`
	Error         string                 `json:"error,omitempty"`
}

// IsActiveState returns true if the agent is actively performing work.
func IsActiveState(s AgentState) bool {
	switch s {
	case StateCoding, StateThinking, StateRunningCmd, StateReading, StateWaiting:
		return true
	default:
		return false
	}
}

// DisplayNameForKind returns a human-readable display name for an AgentKind.
func DisplayNameForKind(k AgentKind) string {
	switch k {
	case KindClaude:
		return "Claude Code"
	case KindCodex:
		return "Codex CLI"
	case KindAntigravity:
		return "Antigravity"
	case KindGemini:
		return "Gemini CLI"
	case KindOpenCode:
		return "OpenCode"
	case KindAider:
		return "Aider"
	case KindCursor:
		return "Cursor"
	case KindWindsurf:
		return "Windsurf"
	case KindCopilot:
		return "Copilot CLI"
	default:
		return "Custom Agent"
	}
}
