package store

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	maxEventsHistory       = 250
	maxTouchedFiles        = 30
	defaultSubagentIdleTTL = 5 * time.Minute
	autoStopCooldownWindow = 60 * time.Second
)

// Store maintains the live state of all discovered and reported agents and notifies SSE subscribers.
type Store struct {
	mu               sync.RWMutex
	agents           map[string]*model.Agent
	events           []model.ActivityEvent
	eventIDs         map[string]struct{}
	subscribers      map[chan model.FleetSnapshot]struct{}
	prunedSubagents  map[string]time.Time
	subagentIdleTTL  time.Duration
	guardrails       model.GuardrailConfig
	autoStopHandler  func(agent model.Agent, reason string)
	autoStopCooldown map[string]time.Time
	pendingApprovals []model.PendingApproval
	history          *HistoryRecorder
	ledger           *SpendLedger
	serverStart      time.Time
	hostname         string
	demoMode         bool
	seq              uint64
	snapVersion      uint64
	cachedSnapVer    uint64
	cachedSnapJSON   []byte
	cachedSnapAt     time.Time
	jsonMu           sync.Mutex
}

// New creates a new thread-safe Store.
func New() *Store {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "localhost"
	}
	return &Store{
		agents:           make(map[string]*model.Agent),
		events:           make([]model.ActivityEvent, 0, maxEventsHistory),
		eventIDs:         make(map[string]struct{}),
		subscribers:      make(map[chan model.FleetSnapshot]struct{}),
		prunedSubagents:  make(map[string]time.Time),
		subagentIdleTTL:  defaultSubagentIdleTTL,
		autoStopCooldown: make(map[string]time.Time),
		guardrails: model.GuardrailConfig{
			FleetBudgetUSD: 0,
			AgentBudgetUSD: 0,
			ContextWarnPct: 85,
			LoopThreshold:  4,
		},
		history:     newHistoryRecorder(),
		ledger:      newSpendLedger(),
		serverStart: time.Now(),
		hostname:    host,
	}
}

// GetGuardrails returns the active guardrail thresholds.
func (s *Store) GetGuardrails() model.GuardrailConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.guardrails
}

// SetGuardrails updates guardrail configuration, clamping invalid values safely, and broadcasts a fresh snapshot.
func (s *Store) SetGuardrails(cfg model.GuardrailConfig) model.GuardrailConfig {
	if math.IsNaN(cfg.FleetBudgetUSD) || math.IsInf(cfg.FleetBudgetUSD, 0) || cfg.FleetBudgetUSD < 0 {
		cfg.FleetBudgetUSD = 0
	}
	if math.IsNaN(cfg.AgentBudgetUSD) || math.IsInf(cfg.AgentBudgetUSD, 0) || cfg.AgentBudgetUSD < 0 {
		cfg.AgentBudgetUSD = 0
	}
	if cfg.ContextWarnPct < 0 {
		cfg.ContextWarnPct = 0
	} else if cfg.ContextWarnPct > 100 {
		cfg.ContextWarnPct = 100
	}
	if cfg.LoopThreshold < 0 {
		cfg.LoopThreshold = 0
	} else if cfg.LoopThreshold == 1 {
		cfg.LoopThreshold = 2
	} else if cfg.LoopThreshold > 100 {
		cfg.LoopThreshold = 100
	}

	s.mu.Lock()
	s.guardrails = cfg
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
	return cfg
}

// SetAutoStopHandler registers an optional callback invoked asynchronously when
// AutoStopOnLoop or AutoStopOnBudget guardrails trigger for an active agent.
func (s *Store) SetAutoStopHandler(fn func(agent model.Agent, reason string)) {
	s.mu.Lock()
	s.autoStopHandler = fn
	s.mu.Unlock()
}

// SetPendingApprovals updates the list of pending interactive approvals and broadcasts a fresh snapshot.
func (s *Store) SetPendingApprovals(list []model.PendingApproval) {
	var cp []model.PendingApproval
	if len(list) > 0 {
		cp = make([]model.PendingApproval, len(list))
		copy(cp, list)
	}
	s.mu.Lock()
	s.pendingApprovals = cp
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// CheckFileConflict reports whether any OTHER active non-archived agent is currently editing
// or has recently touched filePath. Returns nil if no collision exists.
func (s *Store) CheckFileConflict(agentID, filePath string) *model.FileConflict {
	if strings.TrimSpace(filePath) == "" {
		return nil
	}
	target := filepath.Clean(filePath)
	now := time.Now()

	s.mu.RLock()
	defer s.mu.RUnlock()

	var others []model.Agent
	for _, a := range s.agents {
		if a.ID == agentID {
			continue
		}
		if !model.IsActiveState(a.State) || s.isSubagentArchivedLocked(a, now) {
			continue
		}
		matched := false
		if a.CurrentFile != "" && filepath.Clean(a.CurrentFile) == target {
			matched = true
		} else if now.Sub(a.LastActivityAt) <= 5*time.Minute {
			for _, tf := range a.TouchedFiles {
				if tf != "" && filepath.Clean(tf) == target {
					matched = true
					break
				}
			}
		}
		if matched {
			others = append(others, *a)
		}
	}
	if len(others) == 0 {
		return nil
	}
	sort.Slice(others, func(i, j int) bool {
		return others[i].ID < others[j].ID
	})
	ids := make([]string, 0, len(others))
	names := make([]string, 0, len(others))
	for _, ag := range others {
		ids = append(ids, ag.ID)
		names = append(names, ag.Name)
	}
	return &model.FileConflict{
		FilePath:   filePath,
		AgentIDs:   ids,
		AgentNames: names,
	}
}

// IngestRelay namespaces and tags agents/events relayed from a remote node and merges them into the store.
func (s *Store) IngestRelay(node string, agents []model.Agent, events []model.ActivityEvent) {
	node = strings.TrimSpace(node)
	if node == "" {
		node = "remote"
	}
	prefix := node + ":"

	taggedAgents := make([]model.Agent, 0, len(agents))
	for _, a := range agents {
		cp := cloneAgent(a)
		if cp.ID != "" && !strings.HasPrefix(cp.ID, prefix) {
			cp.ID = prefix + cp.ID
		}
		if cp.ParentID != "" && !strings.HasPrefix(cp.ParentID, prefix) {
			cp.ParentID = prefix + cp.ParentID
		}
		cp.Node = node
		cp.Source = "relay"
		taggedAgents = append(taggedAgents, cp)
	}

	taggedEvents := make([]model.ActivityEvent, 0, len(events))
	for _, ev := range events {
		cp := ev
		if cp.ID != "" && !strings.HasPrefix(cp.ID, prefix) {
			cp.ID = prefix + cp.ID
		}
		if cp.AgentID != "" && !strings.HasPrefix(cp.AgentID, prefix) {
			cp.AgentID = prefix + cp.AgentID
		}
		cp.Source = "relay"
		taggedEvents = append(taggedEvents, cp)
	}

	s.RecordBatch(taggedAgents, taggedEvents)
}

// MarkAgentStopped marks an agent idle with an operator stop action, records a status event, and broadcasts.
func (s *Store) MarkAgentStopped(id string) bool {
	s.mu.Lock()
	ag, ok := s.agents[id]
	if !ok {
		s.mu.Unlock()
		return false
	}
	now := time.Now()
	ag.State = model.StateIdle
	ag.CurrentAction = "Stopped by operator"
	ag.CurrentTool = ""
	ag.CurrentFile = ""
	ag.LastActivityAt = now

	s.seq++
	s.addEventLocked(model.ActivityEvent{
		ID:        fmt.Sprintf("stop-%d-%d", now.UnixNano(), s.seq),
		AgentID:   ag.ID,
		AgentName: ag.Name,
		AgentKind: ag.Kind,
		Timestamp: now,
		Type:      "status",
		Summary:   "Stopped by operator",
		Source:    "operator",
	})
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
	return true
}

// SetSubagentIdleTTL configures how long an idle non-error subagent remains visible before archiving.
func (s *Store) SetSubagentIdleTTL(d time.Duration) {
	if d < 0 {
		return
	}
	s.mu.Lock()
	s.subagentIdleTTL = d
	s.snapVersion++
	s.mu.Unlock()
}

// PruneIdleSubagents immediately archives all currently idle non-error subagents and prevents
// unchanged transcript re-scans from resurrecting them until new activity occurs.
func (s *Store) PruneIdleSubagents() int {
	s.mu.Lock()
	now := time.Now()
	pruned := 0
	for id, a := range s.agents {
		if !a.IsSubagent || model.IsActiveState(a.State) || a.State == model.StateError {
			continue
		}
		if s.isSubagentArchivedLocked(a, now) {
			continue
		}
		s.prunedSubagents[id] = a.LastActivityAt
		a.Archived = true
		pruned++
	}
	evicted := s.evictStaleLocked(now)
	var snap model.FleetSnapshot
	var ver uint64
	changed := pruned > 0 || evicted
	if changed {
		s.snapVersion++
		ver = s.snapVersion
		snap = s.snapshotLocked()
	}
	s.mu.Unlock()
	if changed {
		s.broadcast(snap, ver)
	}
	return pruned
}

// Subscribe registers a channel to receive live FleetSnapshot updates.
func (s *Store) Subscribe() chan model.FleetSnapshot {
	ch := make(chan model.FleetSnapshot, 8)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	return ch
}

// Unsubscribe removes a subscriber channel.
func (s *Store) Unsubscribe(ch chan model.FleetSnapshot) {
	s.mu.Lock()
	if _, ok := s.subscribers[ch]; ok {
		delete(s.subscribers, ch)
		close(ch)
	}
	s.mu.Unlock()
}

// SetDemoMode updates the demo mode flag and cleans demo agents when disabled.
func (s *Store) SetDemoMode(enabled bool) {
	s.mu.Lock()
	s.demoMode = enabled
	if !enabled {
		for id, a := range s.agents {
			if a.Demo {
				delete(s.agents, id)
			}
		}
		filtered := s.events[:0]
		for _, ev := range s.events {
			if ev.Source != "demo" {
				filtered = append(filtered, ev)
			} else {
				delete(s.eventIDs, ev.ID)
			}
		}
		s.events = filtered
	}
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// DemoMode reports whether demo mode is currently active.
func (s *Store) DemoMode() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.demoMode
}

// UpsertAgent merges an agent observation into the store.
func (s *Store) UpsertAgent(incoming model.Agent) {
	s.mu.Lock()
	s.upsertAgentLocked(incoming)
	s.evictStaleLocked(time.Now())
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// SyncProcessAgents replaces live process-only agents while preserving transcript/hook metadata.
func (s *Store) SyncProcessAgents(discovered []model.Agent) {
	s.mu.Lock()
	changed := false
	seen := make(map[string]struct{}, len(discovered))
	for _, a := range discovered {
		seen[a.ID] = struct{}{}
		if existing, ok := s.agents[a.ID]; !ok {
			changed = true
		} else if existing.State != a.State ||
			math.Abs(existing.CPUPercent-a.CPUPercent) >= 1.0 ||
			existing.Workspace != a.Workspace ||
			existing.PID != a.PID ||
			existing.SessionID != a.SessionID {
			changed = true
		}
		s.upsertAgentLocked(a)
	}
	// Mark disappeared process-sourced agents as idle or remove stale ones.
	now := time.Now()
	for id, existing := range s.agents {
		if existing.Source == "process" && !existing.Demo {
			if _, ok := seen[id]; !ok {
				if now.Sub(existing.LastActivityAt) > 2*time.Minute {
					delete(s.agents, id)
					changed = true
				} else if existing.State != model.StateIdle || existing.PID != 0 {
					existing.State = model.StateIdle
					existing.PID = 0
					existing.CPUPercent = 0
					existing.CurrentAction = "Process exited"
					changed = true
				}
			}
		}
	}
	if s.evictStaleLocked(now) {
		changed = true
	}
	if !changed {
		s.mu.Unlock()
		return
	}
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// RecordBatch updates multiple agents and events in a single lock/broadcast cycle.
func (s *Store) RecordBatch(agents []model.Agent, events []model.ActivityEvent) {
	if len(agents) == 0 && len(events) == 0 {
		return
	}
	s.mu.Lock()
	for _, a := range agents {
		s.upsertAgentLocked(a)
	}
	for _, ev := range events {
		s.addEventLocked(ev)
	}
	s.evictStaleLocked(time.Now())
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// RecordEvent records a single ActivityEvent and updates the associated agent if needed.
func (s *Store) RecordEvent(ev model.ActivityEvent) {
	s.mu.Lock()
	s.addEventLocked(ev)
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
}

// IngestHook normalizes an incoming webhook or Claude Code hook event and updates the store.
func (s *Store) IngestHook(h model.HookEvent) model.ActivityEvent {
	now := time.Now()

	kind := h.AgentKind
	if kind == "" {
		if h.HookEventName != "" || h.ToolName != "" {
			kind = model.KindClaude
		} else {
			kind = model.KindCustom
		}
	}

	workspace := h.Workspace
	if workspace == "" {
		workspace = h.CWD
	}

	project := h.Project
	if project == "" && workspace != "" {
		project = filepath.Base(workspace)
	}

	tool := h.Tool
	if tool == "" {
		tool = h.ToolName
	}

	filePath := h.FilePath
	if filePath == "" && h.ToolInput != nil {
		for _, k := range []string{"file_path", "path", "Path", "TargetFile", "filename"} {
			if v, ok := h.ToolInput[k].(string); ok && v != "" {
				filePath = v
				break
			}
		}
	}

	evLower := strings.ToLower(h.HookEventName)
	evType := h.Type
	state := h.State
	summary := h.Summary
	detail := h.Detail

	isSubHook := h.IsSubagent || h.ParentID != "" || evLower == "subagentstart" || evLower == "subagentstop"
	role := h.Role
	if role == "" && h.AgentType != "" {
		role = h.AgentType
	}
	if isSubHook && role == "" {
		role = "Subagent"
	}

	if h.HookEventName != "" && evType == "" {
		switch evLower {
		case "pretooluse", "posttooluse":
			evType = ClassifyToolEvent(tool)
		case "posttoolusefailure":
			evType = "error"
			if state == "" {
				state = model.StateError
			}
		case "subagentstart":
			evType = "status"
			if state == "" {
				state = model.StateThinking
			}
		case "subagentstop":
			evType = "status"
			if state == "" {
				state = model.StateIdle
			}
		case "sessionend", "stop":
			evType = "status"
			if state == "" {
				state = model.StateIdle
			}
		case "notification":
			evType = "status"
			if state == "" {
				state = model.StateWaiting
			}
		default:
			evType = "status"
		}
	}
	if evType == "" {
		if tool != "" {
			evType = ClassifyToolEvent(tool)
		} else {
			evType = "status"
		}
	}
	if state == "" {
		state = StateFromToolAndType(tool, evType)
	}
	if summary == "" {
		switch evLower {
		case "subagentstart":
			summary = fmt.Sprintf("Subagent started: %s", role)
		case "subagentstop":
			summary = fmt.Sprintf("Subagent finished: %s", role)
		case "sessionend":
			summary = "Session ended"
		case "posttoolusefailure":
			if h.Error != "" && tool != "" {
				summary = fmt.Sprintf("%s failed: %s", tool, truncate(h.Error, 60))
			} else if h.Error != "" {
				summary = truncate(h.Error, 72)
			} else if tool != "" {
				summary = fmt.Sprintf("%s failed", tool)
			} else {
				summary = "Tool execution failed"
			}
		default:
			if tool != "" && filePath != "" {
				summary = fmt.Sprintf("%s %s", tool, filepath.Base(filePath))
			} else if tool != "" {
				if cmd, ok := h.ToolInput["command"].(string); ok && cmd != "" {
					summary = fmt.Sprintf("%s: %s", tool, truncate(cmd, 72))
				} else {
					summary = fmt.Sprintf("Invoked %s", tool)
				}
			} else if h.HookEventName != "" {
				summary = fmt.Sprintf("Hook event: %s", h.HookEventName)
			} else {
				summary = "Activity reported"
			}
		}
	}

	s.mu.Lock()
	// Resolve Lead and Subagent IDs safely so SubagentStart/SubagentStop NEVER overwrite a parent Lead.
	parentID := h.ParentID
	leadBySession := ""
	if h.SessionID != "" {
		for id, a := range s.agents {
			if !a.IsSubagent && a.SessionID == h.SessionID {
				leadBySession = id
				break
			}
		}
	}
	if isSubHook && parentID == "" && h.SessionID != "" {
		if leadBySession != "" {
			parentID = leadBySession
		} else if kind == model.KindClaude {
			parentID = "claude-" + shortID(h.SessionID, 10)
		} else {
			parentID = fmt.Sprintf("hook-%s-%s", kind, shortHash(h.SessionID))
		}
	}

	agentID := h.AgentID
	if isSubHook {
		if agentID == "" || agentID == parentID {
			agentID = fmt.Sprintf("hook-%s-sub-%s", kind, shortHash(h.SessionID+"|"+role+"|"+h.AgentName))
		} else if existing, ok := s.agents[agentID]; ok && !existing.IsSubagent {
			agentID = fmt.Sprintf("hook-%s-sub-%s", kind, shortHash(agentID+"|"+h.SessionID+"|"+role))
		}
	} else if agentID == "" {
		if leadBySession != "" {
			agentID = leadBySession
		} else if kind == model.KindClaude && h.SessionID != "" {
			agentID = "claude-" + shortID(h.SessionID, 10)
		} else if h.SessionID != "" {
			agentID = fmt.Sprintf("hook-%s-%s", kind, shortHash(h.SessionID))
		} else if h.AgentName != "" {
			agentID = fmt.Sprintf("hook-%s-%s", kind, shortHash(h.AgentName+workspace))
		} else {
			agentID = fmt.Sprintf("hook-%s-default", kind)
		}
	}

	agentName := h.AgentName
	if agentName == "" {
		if isSubHook {
			if project != "" {
				agentName = fmt.Sprintf("%s · %s", role, project)
			} else {
				agentName = role
			}
		} else if existing, ok := s.agents[agentID]; ok && project == "" && existing.Project != "" {
			agentName = existing.Name
		} else {
			agentName = model.DisplayNameForKind(kind)
			if project != "" {
				agentName = fmt.Sprintf("%s · %s", agentName, project)
			}
		}
	}

	sessionID := h.SessionID
	if isSubHook && (parentID != "" || evLower == "subagentstart" || evLower == "subagentstop") {
		// Claude SubagentStart/SubagentStop send the parent Lead's session_id; do not attach it to the subagent.
		sessionID = ""
	}

	s.seq++
	ev := model.ActivityEvent{
		ID:         fmt.Sprintf("hook-%d-%d", now.UnixNano(), s.seq),
		AgentID:    agentID,
		AgentName:  agentName,
		AgentKind:  kind,
		Timestamp:  now,
		Type:       evType,
		Tool:       tool,
		Summary:    summary,
		Detail:     detail,
		FilePath:   filePath,
		ExitCode:   h.ExitCode,
		DurationMs: h.DurationMs,
		TraceID:    h.TraceID,
		SpanID:     h.SpanID,
		Source:     "hook",
	}

	agent := model.Agent{
		ID:             agentID,
		Name:           agentName,
		Kind:           kind,
		State:          state,
		Model:          h.Model,
		Workspace:      workspace,
		Project:        project,
		GitBranch:      h.GitBranch,
		Node:           h.Node,
		CurrentAction:  summary,
		CurrentTool:    tool,
		CurrentFile:    filePath,
		Source:         "hook",
		SessionID:      sessionID,
		IsSubagent:     isSubHook,
		ParentID:       parentID,
		ParentName:     h.ParentName,
		Role:           role,
		StartedAt:      now,
		LastActivityAt: now,
	}
	if h.Tokens != nil {
		agent.Tokens = *h.Tokens
	}

	s.upsertAgentLocked(agent)
	if existing, ok := s.agents[agentID]; ok {
		if tool != "" {
			if existing.ToolCounts == nil {
				existing.ToolCounts = make(map[string]int)
			}
			existing.ToolCounts[tool]++
		}
		if filePath != "" {
			existing.TouchedFiles = prependUnique(existing.TouchedFiles, filePath, maxTouchedFiles)
		}
	}
	s.addEventLocked(ev)
	s.evictStaleLocked(now)
	s.snapVersion++
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.Unlock()
	s.broadcast(snap, ver)
	return ev
}

// Snapshot returns a point-in-time deep copy of the fleet state.
func (s *Store) Snapshot() model.FleetSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked()
}

// SnapshotJSON returns pre-marshaled JSON bytes of the latest FleetSnapshot, rebuilding at most once per version.
func (s *Store) SnapshotJSON() []byte {
	now := time.Now()
	s.mu.RLock()
	if len(s.cachedSnapJSON) > 0 && s.cachedSnapVer == s.snapVersion && now.Sub(s.cachedSnapAt) < 5*time.Second {
		data := s.cachedSnapJSON
		s.mu.RUnlock()
		return data
	}
	s.mu.RUnlock()

	s.jsonMu.Lock()
	defer s.jsonMu.Unlock()

	now = time.Now()
	s.mu.RLock()
	if len(s.cachedSnapJSON) > 0 && s.cachedSnapVer == s.snapVersion && now.Sub(s.cachedSnapAt) < 5*time.Second {
		data := s.cachedSnapJSON
		s.mu.RUnlock()
		return data
	}
	ver := s.snapVersion
	snap := s.snapshotLocked()
	s.mu.RUnlock()

	data, err := json.Marshal(snap)
	if err != nil {
		return []byte("{}")
	}

	s.mu.Lock()
	if ver >= s.cachedSnapVer {
		s.cachedSnapVer = ver
		s.cachedSnapJSON = data
		s.cachedSnapAt = time.Now()
	}
	s.mu.Unlock()
	return data
}

// GetAgent returns a single agent by ID.
func (s *Store) GetAgent(id string) (model.Agent, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.agents[id]
	if !ok {
		return model.Agent{}, false
	}
	return cloneAgent(*a), true
}

func (s *Store) upsertAgentLocked(incoming model.Agent) {
	if incoming.ID == "" {
		return
	}
	incomingHasTS := !incoming.LastActivityAt.IsZero()
	now := time.Now()
	if incoming.LastActivityAt.IsZero() {
		incoming.LastActivityAt = now
	}
	if incoming.StartedAt.IsZero() {
		incoming.StartedAt = incoming.LastActivityAt
	}
	if incoming.Project == "" && incoming.Workspace != "" {
		incoming.Project = filepath.Base(incoming.Workspace)
	}
	if incoming.Name == "" {
		incoming.Name = model.DisplayNameForKind(incoming.Kind)
	}
	if incoming.ParentID != "" {
		incoming.IsSubagent = true
	}

	if prunedAt, wasPruned := s.prunedSubagents[incoming.ID]; wasPruned {
		if model.IsActiveState(incoming.State) || incoming.LastActivityAt.After(prunedAt) {
			delete(s.prunedSubagents, incoming.ID)
			incoming.Archived = false
		} else {
			incoming.Archived = true
		}
	}

	existing, ok := s.agents[incoming.ID]
	if !ok {
		cp := cloneAgent(incoming)
		s.agents[incoming.ID] = &cp
		return
	}

	// Guard against stale transcript/process polls overwriting fresher real-time hook/event states.
	preserveActivity := false
	if incomingHasTS && existing.LastActivityAt.After(incoming.LastActivityAt) {
		preserveActivity = true
	} else if (existing.Source == "hook" || existing.Source == "event") &&
		(incoming.Source == "transcript" || incoming.Source == "process") &&
		now.Sub(existing.LastActivityAt) < 12*time.Second &&
		!incoming.LastActivityAt.After(existing.LastActivityAt) {
		preserveActivity = true
	}

	if !preserveActivity || !model.IsActiveState(existing.State) {
		existing.Archived = incoming.Archived
	}

	// Merge preserving richer fields when updating from lighter probes (e.g., process poll).
	if incoming.Name != "" && (incoming.Project != "" || existing.Project == "") {
		existing.Name = incoming.Name
	}
	if incoming.Kind != "" {
		existing.Kind = incoming.Kind
	}
	if !preserveActivity {
		if incoming.State != "" {
			existing.State = incoming.State
		}
		if incoming.Source != "" {
			existing.Source = incoming.Source
		}
	}
	if incoming.Model != "" {
		existing.Model = incoming.Model
	}
	if incoming.Workspace != "" {
		existing.Workspace = incoming.Workspace
	}
	if incoming.Project != "" {
		existing.Project = incoming.Project
	}
	if incoming.GitBranch != "" {
		existing.GitBranch = incoming.GitBranch
	}
	if incoming.Node != "" {
		existing.Node = incoming.Node
	}
	if incoming.Worktree != "" {
		existing.Worktree = incoming.Worktree
	}
	if incoming.PID > 0 {
		existing.PID = incoming.PID
	}
	if incoming.CPUPercent > 0 || incoming.Source == "process" || incoming.Demo {
		existing.CPUPercent = incoming.CPUPercent
	}
	if incoming.MemPercent > 0 || incoming.Source == "process" || incoming.Demo {
		existing.MemPercent = incoming.MemPercent
	}
	if !preserveActivity {
		if incoming.CurrentAction != "" {
			existing.CurrentAction = incoming.CurrentAction
		}
		if incoming.CurrentTool != "" {
			existing.CurrentTool = incoming.CurrentTool
		}
		if incoming.CurrentFile != "" {
			existing.CurrentFile = incoming.CurrentFile
		}
	}
	if incoming.Tokens.Input > existing.Tokens.Input {
		existing.Tokens.Input = incoming.Tokens.Input
	}
	if incoming.Tokens.Output > existing.Tokens.Output {
		existing.Tokens.Output = incoming.Tokens.Output
	}
	if incoming.Tokens.CacheRead > existing.Tokens.CacheRead {
		existing.Tokens.CacheRead = incoming.Tokens.CacheRead
	}
	if len(incoming.ToolCounts) > 0 {
		if existing.ToolCounts == nil {
			existing.ToolCounts = make(map[string]int, len(incoming.ToolCounts))
		}
		for k, v := range incoming.ToolCounts {
			if v > existing.ToolCounts[k] {
				existing.ToolCounts[k] = v
			}
		}
	}
	if len(incoming.TouchedFiles) > 0 {
		for i := len(incoming.TouchedFiles) - 1; i >= 0; i-- {
			existing.TouchedFiles = prependUnique(existing.TouchedFiles, incoming.TouchedFiles[i], maxTouchedFiles)
		}
	}
	if incoming.SessionID != "" {
		existing.SessionID = incoming.SessionID
	}
	if incoming.TranscriptPath != "" {
		existing.TranscriptPath = incoming.TranscriptPath
	}
	if incoming.IsSubagent {
		existing.IsSubagent = true
	}
	if incoming.ParentID != "" {
		existing.ParentID = incoming.ParentID
		existing.IsSubagent = true
	}
	if incoming.ParentName != "" {
		existing.ParentName = incoming.ParentName
	}
	if incoming.Role != "" {
		existing.Role = incoming.Role
	}
	if !incoming.StartedAt.IsZero() && (existing.StartedAt.IsZero() || incoming.StartedAt.Before(existing.StartedAt)) {
		existing.StartedAt = incoming.StartedAt
	}
	if incoming.LastActivityAt.After(existing.LastActivityAt) {
		existing.LastActivityAt = incoming.LastActivityAt
	}
	if incoming.Demo {
		existing.Demo = true
	}
}

func (s *Store) addEventLocked(ev model.ActivityEvent) {
	if ev.ID == "" {
		s.seq++
		ev.ID = fmt.Sprintf("ev-%d-%d", time.Now().UnixNano(), s.seq)
	}
	if _, exists := s.eventIDs[ev.ID]; exists {
		return
	}
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now()
	}
	s.eventIDs[ev.ID] = struct{}{}
	s.events = append(s.events, ev)

	// Sort newest-first and trim history.
	sort.SliceStable(s.events, func(i, j int) bool {
		return s.events[i].Timestamp.After(s.events[j].Timestamp)
	})
	if len(s.events) > maxEventsHistory {
		for _, dropped := range s.events[maxEventsHistory:] {
			delete(s.eventIDs, dropped.ID)
		}
		s.events = s.events[:maxEventsHistory]
	}
}

func (s *Store) isSubagentArchivedLocked(a *model.Agent, now time.Time) bool {
	if !a.IsSubagent || model.IsActiveState(a.State) || a.State == model.StateError {
		return false
	}
	if a.Archived {
		return true
	}
	if s.subagentIdleTTL >= 0 && now.Sub(a.LastActivityAt) > s.subagentIdleTTL {
		return true
	}
	if prunedAt, ok := s.prunedSubagents[a.ID]; ok && !a.LastActivityAt.After(prunedAt) {
		return true
	}
	return false
}

func normWorkspace(w string) string {
	if w == "" {
		return ""
	}
	return filepath.Clean(w)
}

func isWorkspaceSubpathOrParent(a, b string) bool {
	if a == "" || b == "" || a == "/" || b == "/" {
		return false
	}
	sa := filepath.ToSlash(a)
	sb := filepath.ToSlash(b)
	return strings.HasPrefix(sa, sb+"/") || strings.HasPrefix(sb, sa+"/")
}

func (s *Store) evictStaleLocked(now time.Time) bool {
	const maxAgentAge = 48 * time.Hour
	evicted := false
	for id, a := range s.agents {
		if a.Source != "process" && !a.Demo && now.Sub(a.LastActivityAt) > maxAgentAge {
			delete(s.agents, id)
			evicted = true
		}
	}
	for id := range s.prunedSubagents {
		if _, ok := s.agents[id]; !ok {
			delete(s.prunedSubagents, id)
		}
	}
	return evicted
}

func (s *Store) snapshotLocked() model.FleetSnapshot {
	now := time.Now()
	clones := make(map[string]*model.Agent, len(s.agents))
	for id, a := range s.agents {
		cp := cloneAgent(*a)
		clones[id] = &cp
	}

	// Dedup any hook Lead into a matching transcript Lead sharing the same non-empty SessionID.
	transcriptLeadsBySession := make(map[string]*model.Agent)
	for _, cp := range clones {
		if !cp.IsSubagent && !cp.Demo && cp.Source == "transcript" && cp.SessionID != "" {
			if existing, ok := transcriptLeadsBySession[cp.SessionID]; !ok || cp.LastActivityAt.After(existing.LastActivityAt) {
				transcriptLeadsBySession[cp.SessionID] = cp
			}
		}
	}
	hookRemap := make(map[string]string)
	for id, cp := range clones {
		if cp.IsSubagent || cp.Demo || cp.Source != "hook" || cp.SessionID == "" {
			continue
		}
		target := transcriptLeadsBySession[cp.SessionID]
		if target == nil || target.ID == id {
			continue
		}
		mergeHookLeadIntoTranscript(target, cp, now)
		hookRemap[id] = target.ID
		delete(clones, id)
	}
	if len(hookRemap) > 0 {
		for _, cp := range clones {
			if newParent, ok := hookRemap[cp.ParentID]; ok {
				cp.ParentID = newParent
				if p := clones[newParent]; p != nil {
					cp.ParentName = p.Name
				}
			}
		}
	}

	var nonProcLeads []*model.Agent
	var procAgents []*model.Agent
	for _, cp := range clones {
		if cp.Source == "process" && !cp.Demo {
			procAgents = append(procAgents, cp)
		} else if cp.Source != "process" && cp.Source != "relay" && !cp.IsSubagent && !cp.Demo {
			nonProcLeads = append(nonProcLeads, cp)
		}
	}

	sortLeads := func(list []*model.Agent) {
		sort.Slice(list, func(i, j int) bool {
			ai := model.IsActiveState(list[i].State)
			aj := model.IsActiveState(list[j].State)
			if ai != aj {
				return ai
			}
			if !list[i].LastActivityAt.Equal(list[j].LastActivityAt) {
				return list[i].LastActivityAt.After(list[j].LastActivityAt)
			}
			return list[i].ID < list[j].ID
		})
	}
	sortLeads(nonProcLeads)

	sort.Slice(procAgents, func(i, j int) bool {
		ai := model.IsActiveState(procAgents[i].State)
		aj := model.IsActiveState(procAgents[j].State)
		if ai != aj {
			return ai
		}
		if procAgents[i].CPUPercent != procAgents[j].CPUPercent {
			return procAgents[i].CPUPercent > procAgents[j].CPUPercent
		}
		if procAgents[i].PID != procAgents[j].PID {
			return procAgents[i].PID < procAgents[j].PID
		}
		return procAgents[i].ID < procAgents[j].ID
	})

	mergedProcessIDs := make(map[string]struct{})

	// Pass 1: Exact SessionID match against ALL non-process Leads (active OR idle).
	leadsBySession := make(map[string]*model.Agent, len(nonProcLeads))
	for _, cp := range nonProcLeads {
		if cp.SessionID != "" {
			if _, exists := leadsBySession[cp.SessionID]; !exists {
				leadsBySession[cp.SessionID] = cp
			}
		}
	}
	for _, proc := range procAgents {
		if proc.SessionID == "" {
			continue
		}
		if target := leadsBySession[proc.SessionID]; target != nil {
			if target.PID == 0 {
				target.PID = proc.PID
				target.CPUPercent = proc.CPUPercent
				target.MemPercent = proc.MemPercent
			} else {
				target.CPUPercent += proc.CPUPercent
				target.MemPercent += proc.MemPercent
			}
			mergedProcessIDs[proc.ID] = struct{}{}
		}
	}

	// Pass 2: Kind + NormalizedWorkspace match (active OR idle within 24h), exact first then parent/subdir prefix.
	leadsByKey := make(map[string][]*model.Agent)
	leadsByKind := make(map[model.AgentKind][]*model.Agent)
	for _, cp := range nonProcLeads {
		if now.Sub(cp.LastActivityAt) > 24*time.Hour {
			continue
		}
		ws := normWorkspace(cp.Workspace)
		if ws == "" {
			continue
		}
		key := string(cp.Kind) + "|" + ws
		leadsByKey[key] = append(leadsByKey[key], cp)
		leadsByKind[cp.Kind] = append(leadsByKind[cp.Kind], cp)
	}
	for k := range leadsByKey {
		sortLeads(leadsByKey[k])
	}
	for k := range leadsByKind {
		sortLeads(leadsByKind[k])
	}

	for _, proc := range procAgents {
		if _, merged := mergedProcessIDs[proc.ID]; merged {
			continue
		}
		pws := normWorkspace(proc.Workspace)
		if pws == "" {
			continue
		}
		var target *model.Agent
		var fallbackTarget *model.Agent
		exactKey := string(proc.Kind) + "|" + pws
		for _, cand := range leadsByKey[exactKey] {
			if fallbackTarget == nil {
				fallbackTarget = cand
			}
			if cand.PID == 0 {
				target = cand
				break
			}
		}
		if target == nil {
			for _, cand := range leadsByKind[proc.Kind] {
				if isWorkspaceSubpathOrParent(pws, normWorkspace(cand.Workspace)) {
					if fallbackTarget == nil {
						fallbackTarget = cand
					}
					if cand.PID == 0 {
						target = cand
						break
					}
				}
			}
		}
		if target != nil {
			target.PID = proc.PID
			target.CPUPercent = proc.CPUPercent
			target.MemPercent = proc.MemPercent
			mergedProcessIDs[proc.ID] = struct{}{}
		} else if fallbackTarget != nil && shouldAbsorbExtraProcess(proc, fallbackTarget) {
			fallbackTarget.CPUPercent += proc.CPUPercent
			fallbackTarget.MemPercent += proc.MemPercent
			mergedProcessIDs[proc.ID] = struct{}{}
		}
	}

	agents := make([]model.Agent, 0, len(clones)-len(mergedProcessIDs))
	var stats model.FleetStats

	for id, a := range clones {
		if _, merged := mergedProcessIDs[id]; merged {
			continue
		}
		cp := *a
		if cp.ParentID != "" && cp.ParentName == "" {
			if p, ok := clones[cp.ParentID]; ok {
				cp.ParentName = p.Name
			}
		}
		cp.EstimatedCost = estimateCostUSD(cp.Model, cp.Kind, cp.Tokens)

		if s.isSubagentArchivedLocked(&cp, now) {
			stats.ArchivedSubagents++
			stats.Tokens.Input += cp.Tokens.Input
			stats.Tokens.Output += cp.Tokens.Output
			stats.Tokens.CacheRead += cp.Tokens.CacheRead
			stats.EstimatedCostUSD += cp.EstimatedCost
			for _, count := range cp.ToolCounts {
				stats.TotalToolCall += count
			}
			continue
		}

		agents = append(agents, cp)

		stats.TotalAgents++
		if cp.IsSubagent {
			stats.Subagents++
		} else {
			stats.LeadAgents++
		}
		if cp.State == model.StateError {
			stats.ErrorAgents++
		} else if model.IsActiveState(cp.State) {
			stats.ActiveAgents++
		} else {
			stats.IdleAgents++
		}
		stats.Tokens.Input += cp.Tokens.Input
		stats.Tokens.Output += cp.Tokens.Output
		stats.Tokens.CacheRead += cp.Tokens.CacheRead
		stats.EstimatedCostUSD += cp.EstimatedCost
		for _, count := range cp.ToolCounts {
			stats.TotalToolCall += count
		}
	}

	// Disambiguate duplicate Lead names and duplicate per-Parent Subagent names on snapshot copies only.
	leadNameCounts := make(map[string]int)
	type subNameKey struct {
		parentID string
		name     string
	}
	subNameCounts := make(map[subNameKey]int)
	for _, ag := range agents {
		if !ag.IsSubagent {
			leadNameCounts[ag.Name]++
		} else {
			subNameCounts[subNameKey{parentID: ag.ParentID, name: ag.Name}]++
		}
	}
	renamedNames := make(map[string]string)
	for i := range agents {
		ag := &agents[i]
		dup := false
		if !ag.IsSubagent {
			dup = leadNameCounts[ag.Name] > 1
		} else {
			dup = subNameCounts[subNameKey{parentID: ag.ParentID, name: ag.Name}] > 1
		}
		if dup {
			if tag := shortIDTag(ag.ID); tag != "" {
				ag.Name = fmt.Sprintf("%s #%s", ag.Name, tag)
				renamedNames[ag.ID] = ag.Name
			}
		}
	}
	if len(renamedNames) > 0 {
		for i := range agents {
			if agents[i].IsSubagent && agents[i].ParentID != "" {
				if pName, ok := renamedNames[agents[i].ParentID]; ok {
					agents[i].ParentName = pName
				}
			}
		}
	}

	fileTouchers := make(map[string][]model.Agent)
	for _, ag := range agents {
		if model.IsActiveState(ag.State) && ag.CurrentFile != "" {
			fileTouchers[ag.CurrentFile] = append(fileTouchers[ag.CurrentFile], ag)
		}
	}

	var conflicts []model.FileConflict
	for fp, list := range fileTouchers {
		if len(list) >= 2 {
			sort.Slice(list, func(i, j int) bool {
				return list[i].ID < list[j].ID
			})
			ids := make([]string, 0, len(list))
			names := make([]string, 0, len(list))
			for _, ag := range list {
				ids = append(ids, ag.ID)
				names = append(names, ag.Name)
			}
			conflicts = append(conflicts, model.FileConflict{
				FilePath:   fp,
				AgentIDs:   ids,
				AgentNames: names,
			})
		}
	}
	sort.Slice(conflicts, func(i, j int) bool {
		return conflicts[i].FilePath < conflicts[j].FilePath
	})
	stats.ConflictCount = len(conflicts)

	sort.Slice(agents, func(i, j int) bool {
		ai := model.IsActiveState(agents[i].State)
		aj := model.IsActiveState(agents[j].State)
		if ai != aj {
			return ai
		}
		if !agents[i].LastActivityAt.Equal(agents[j].LastActivityAt) {
			return agents[i].LastActivityAt.After(agents[j].LastActivityAt)
		}
		return agents[i].ID < agents[j].ID
	})

	events := make([]model.ActivityEvent, len(s.events))
	copy(events, s.events)
	stats.TotalEvents = len(events)

	alerts := s.detectAlertsLocked(now, agents, stats, conflicts, events)
	analytics := s.computeAnalyticsLocked(agents, conflicts, events)

	var approvals []model.PendingApproval
	if len(s.pendingApprovals) > 0 {
		approvals = make([]model.PendingApproval, len(s.pendingApprovals))
		copy(approvals, s.pendingApprovals)
	}

	return model.FleetSnapshot{
		Timestamp:        now,
		ServerStart:      s.serverStart,
		DemoMode:         s.demoMode,
		HostName:         s.hostname,
		Stats:            stats,
		Conflicts:        conflicts,
		Alerts:           alerts,
		PendingApprovals: approvals,
		Guardrails:       s.guardrails,
		Analytics:        analytics,
		Agents:           agents,
		Events:           events,
	}
}

func (s *Store) detectAlertsLocked(now time.Time, agents []model.Agent, stats model.FleetStats, conflicts []model.FileConflict, events []model.ActivityEvent) []model.Alert {
	cfg := s.guardrails
	var alerts []model.Alert

	// 1. Stuck-loop detection over the last 3 minutes per active/error agent.
	if cfg.LoopThreshold > 0 {
		cutoff := now.Add(-3 * time.Minute)
		agentByID := make(map[string]model.Agent, len(agents))
		for _, ag := range agents {
			if model.IsActiveState(ag.State) || ag.State == model.StateError {
				agentByID[ag.ID] = ag
			}
		}

		type agentWindow struct {
			errCount   int
			lastErrMsg string
			lastErrTS  time.Time
			sigCounts  map[string]int
			sigLabels  map[string]string
			sigLastTS  map[string]time.Time
		}
		windows := make(map[string]*agentWindow, len(agentByID))
		for _, ev := range events {
			if _, ok := agentByID[ev.AgentID]; !ok {
				continue
			}
			if !ev.Timestamp.IsZero() && ev.Timestamp.Before(cutoff) {
				continue
			}
			w := windows[ev.AgentID]
			if w == nil {
				w = &agentWindow{
					sigCounts: make(map[string]int),
					sigLabels: make(map[string]string),
					sigLastTS: make(map[string]time.Time),
				}
				windows[ev.AgentID] = w
			}
			ts := ev.Timestamp
			if ts.IsZero() {
				ts = now
			}
			isErr := ev.Type == "error" || (ev.ExitCode != nil && *ev.ExitCode != 0)
			if isErr {
				w.errCount++
				if w.lastErrTS.IsZero() || ts.After(w.lastErrTS) {
					w.lastErrTS = ts
					w.lastErrMsg = ev.Summary
				}
			}
			toolNorm := strings.ToLower(strings.TrimSpace(ev.Tool))
			sumNorm := strings.ToLower(strings.TrimSpace(ev.Summary))
			if toolNorm != "" || sumNorm != "" {
				sig := toolNorm + "|" + sumNorm
				w.sigCounts[sig]++
				if _, exists := w.sigLabels[sig]; !exists {
					if ev.Tool != "" && ev.Summary != "" {
						w.sigLabels[sig] = fmt.Sprintf("%s: %s", ev.Tool, truncate(ev.Summary, 48))
					} else if ev.Summary != "" {
						w.sigLabels[sig] = truncate(ev.Summary, 56)
					} else {
						w.sigLabels[sig] = ev.Tool
					}
				}
				if ts.After(w.sigLastTS[sig]) {
					w.sigLastTS[sig] = ts
				}
			}
		}

		for id, w := range windows {
			ag := agentByID[id]
			if w.errCount >= cfg.LoopThreshold {
				msg := fmt.Sprintf("%s repeated %d failing actions in 3m", ag.Name, w.errCount)
				if w.lastErrMsg != "" {
					msg = fmt.Sprintf("%s repeated %d failures in 3m (%s)", ag.Name, w.errCount, truncate(w.lastErrMsg, 56))
				}
				alerts = append(alerts, model.Alert{
					ID:        "stuck_loop:" + ag.ID,
					Type:      "stuck_loop",
					Severity:  "critical",
					AgentID:   ag.ID,
					AgentName: ag.Name,
					Message:   msg,
					Timestamp: w.lastErrTS,
				})
				continue
			}
			bestSig := ""
			bestCount := 0
			for sig, cnt := range w.sigCounts {
				if cnt > bestCount || (cnt == bestCount && sig < bestSig) {
					bestSig = sig
					bestCount = cnt
				}
			}
			if bestCount >= cfg.LoopThreshold {
				ts := w.sigLastTS[bestSig]
				if ts.IsZero() {
					ts = now
				}
				alerts = append(alerts, model.Alert{
					ID:        "stuck_loop:" + ag.ID,
					Type:      "stuck_loop",
					Severity:  "critical",
					AgentID:   ag.ID,
					AgentName: ag.Name,
					Message:   fmt.Sprintf("%s repeated %q %dx in 3m", ag.Name, w.sigLabels[bestSig], bestCount),
					Timestamp: ts,
				})
			}
		}
	}

	// 2. Fleet budget exceeded alert.
	if cfg.FleetBudgetUSD > 0 && stats.EstimatedCostUSD >= cfg.FleetBudgetUSD {
		alerts = append(alerts, model.Alert{
			ID:        "budget_exceeded:fleet",
			Type:      "budget_exceeded",
			Severity:  "critical",
			Message:   fmt.Sprintf("Fleet spend $%.2f exceeded budget limit $%.2f", stats.EstimatedCostUSD, cfg.FleetBudgetUSD),
			Timestamp: now,
		})
	}

	// 3. Per-agent budget, context usage, error, and waiting alerts.
	for _, ag := range agents {
		ts := ag.LastActivityAt
		if ts.IsZero() {
			ts = now
		}
		if cfg.AgentBudgetUSD > 0 && ag.EstimatedCost >= cfg.AgentBudgetUSD {
			alerts = append(alerts, model.Alert{
				ID:        "agent_budget:" + ag.ID,
				Type:      "agent_budget",
				Severity:  "warning",
				AgentID:   ag.ID,
				AgentName: ag.Name,
				Message:   fmt.Sprintf("%s spend $%.2f exceeded agent budget $%.2f", ag.Name, ag.EstimatedCost, cfg.AgentBudgetUSD),
				Timestamp: ts,
			})
		}
		if cfg.ContextWarnPct > 0 {
			used := ag.Tokens.Input + ag.Tokens.Output
			limit := estimateContextLimit(ag.Model, ag.Kind)
			if limit > 0 {
				pct := float64(used) / float64(limit) * 100.0
				if pct >= float64(cfg.ContextWarnPct) {
					alerts = append(alerts, model.Alert{
						ID:        "context_high:" + ag.ID,
						Type:      "context_high",
						Severity:  "warning",
						AgentID:   ag.ID,
						AgentName: ag.Name,
						Message:   fmt.Sprintf("%s context window at %.0f%% (%d / %d tokens)", ag.Name, pct, used, limit),
						Timestamp: ts,
					})
				}
			}
		}
		if ag.State == model.StateError {
			action := ag.CurrentAction
			if action == "" {
				action = "Agent reported an error"
			}
			alerts = append(alerts, model.Alert{
				ID:        "error:" + ag.ID,
				Type:      "error",
				Severity:  "critical",
				AgentID:   ag.ID,
				AgentName: ag.Name,
				Message:   fmt.Sprintf("%s: %s", ag.Name, truncate(action, 72)),
				Timestamp: ts,
			})
		}
		if ag.State == model.StateWaiting {
			action := ag.CurrentAction
			if action == "" {
				action = "Waiting for input"
			}
			alerts = append(alerts, model.Alert{
				ID:        "waiting:" + ag.ID,
				Type:      "waiting",
				Severity:  "info",
				AgentID:   ag.ID,
				AgentName: ag.Name,
				Message:   fmt.Sprintf("%s: %s", ag.Name, truncate(action, 72)),
				Timestamp: ts,
			})
		}
	}

	// 4. Active file conflicts.
	for _, c := range conflicts {
		alerts = append(alerts, model.Alert{
			ID:        "file_conflict:" + shortHash(c.FilePath),
			Type:      "file_conflict",
			Severity:  "warning",
			Message:   fmt.Sprintf("File conflict on %s (%s)", filepath.Base(c.FilePath), strings.Join(c.AgentNames, ", ")),
			Timestamp: now,
		})
	}

	sort.Slice(alerts, func(i, j int) bool {
		ri := alertSeverityRank(alerts[i].Severity)
		rj := alertSeverityRank(alerts[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if !alerts[i].Timestamp.Equal(alerts[j].Timestamp) {
			return alerts[i].Timestamp.After(alerts[j].Timestamp)
		}
		return alerts[i].ID < alerts[j].ID
	})

	return alerts
}

func alertSeverityRank(sev string) int {
	switch sev {
	case "critical":
		return 0
	case "warning":
		return 1
	case "info":
		return 2
	default:
		return 3
	}
}

func estimateContextLimit(modelName string, kind model.AgentKind) int64 {
	m := strings.ToLower(modelName)
	switch {
	case strings.Contains(m, "gemini") || kind == model.KindGemini || kind == model.KindAntigravity:
		return 1_000_000
	case strings.Contains(m, "codex") || strings.Contains(m, "gpt-5") || kind == model.KindCodex:
		return 400_000
	default:
		return 200_000
	}
}

func (s *Store) computeAnalyticsLocked(agents []model.Agent, conflicts []model.FileConflict, events []model.ActivityEvent) model.FleetAnalytics {
	const (
		maxFileHotspots       = 32
		maxPackageOverlaps    = 16
		maxOverlapInsights    = 3
		maxEfficiencyInsights = 12
	)

	byModel := make(map[string]*model.AnalyticsBucket)
	byRepo := make(map[string]*model.AnalyticsBucket)
	byNode := make(map[string]*model.AnalyticsBucket)

	addBucket := func(m map[string]*model.AnalyticsBucket, key string, ag model.Agent) {
		b := m[key]
		if b == nil {
			b = &model.AnalyticsBucket{Key: key}
			m[key] = b
		}
		b.Agents++
		b.Tokens += ag.Tokens.Total()
		b.CostUSD += ag.EstimatedCost
	}

	var totalInput, totalCacheRead int64
	for _, ag := range agents {
		modelKey := ag.Model
		if modelKey == "" {
			if ag.Kind != "" {
				modelKey = string(ag.Kind)
			} else {
				modelKey = "unknown"
			}
		}
		repoKey := ag.Project
		if repoKey == "" && ag.Workspace != "" {
			repoKey = filepath.Base(ag.Workspace)
		}
		if repoKey == "" {
			repoKey = "unknown"
		}
		nodeKey := ag.Node
		if nodeKey == "" {
			nodeKey = s.hostname
		}

		addBucket(byModel, modelKey, ag)
		addBucket(byRepo, repoKey, ag)
		addBucket(byNode, nodeKey, ag)

		totalInput += ag.Tokens.Input
		totalCacheRead += ag.Tokens.CacheRead
	}

	toSortedSlice := func(m map[string]*model.AnalyticsBucket) []model.AnalyticsBucket {
		if len(m) == 0 {
			return nil
		}
		out := make([]model.AnalyticsBucket, 0, len(m))
		for _, b := range m {
			out = append(out, *b)
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i].CostUSD != out[j].CostUSD {
				return out[i].CostUSD > out[j].CostUSD
			}
			if out[i].Tokens != out[j].Tokens {
				return out[i].Tokens > out[j].Tokens
			}
			return out[i].Key < out[j].Key
		})
		return out
	}

	var cacheHitPct float64
	if denom := totalInput + totalCacheRead; denom > 0 {
		cacheHitPct = float64(totalCacheRead) / float64(denom) * 100.0
	}

	var latencySum int64
	var latencyCount int
	eventFileCounts := make(map[string]int)
	errCountByAgent := make(map[string]int)
	for _, ev := range events {
		if ev.DurationMs > 0 {
			latencySum += ev.DurationMs
			latencyCount++
		}
		if fp := cleanFilePath(ev.FilePath); fp != "" {
			eventFileCounts[fp]++
		}
		if ev.AgentID != "" && (ev.Type == "error" || (ev.ExitCode != nil && *ev.ExitCode != 0)) {
			errCountByAgent[ev.AgentID]++
		}
	}
	var avgLatency float64
	if latencyCount > 0 {
		avgLatency = float64(latencySum) / float64(latencyCount)
	}

	// Build conflict lookup map.
	conflictFiles := make(map[string]bool, len(conflicts))
	for _, c := range conflicts {
		if fp := cleanFilePath(c.FilePath); fp != "" {
			conflictFiles[fp] = true
		}
	}

	// 1. File Hotspots across all non-archived agents (CurrentFile + TouchedFiles, deduped per agent).
	type hotspotAcc struct {
		filePath    string
		pkgDir      string
		repo        string
		agents      map[string]string // agentID -> agentName
		activeCount int
		mentions    int
	}
	hotspotMap := make(map[string]*hotspotAcc)

	// 2. Package Overlaps across active non-archived agents.
	type pkgAcc struct {
		pkgDir string
		repo   string
		files  map[string]struct{}
		agents map[string]string // agentID -> agentName
	}
	pkgMap := make(map[string]*pkgAcc)

	for _, ag := range agents {
		if ag.Archived {
			continue
		}
		seenFiles := make(map[string]struct{})
		collectFile := func(raw string) {
			fp := cleanFilePath(raw)
			if fp == "" {
				return
			}
			seenFiles[fp] = struct{}{}
		}
		collectFile(ag.CurrentFile)
		for _, tf := range ag.TouchedFiles {
			collectFile(tf)
		}
		if len(seenFiles) == 0 {
			continue
		}

		repo := agentRepoName(ag)
		isActive := model.IsActiveState(ag.State)

		for fp := range seenFiles {
			pkgDir := filepath.Dir(fp)
			h := hotspotMap[fp]
			if h == nil {
				h = &hotspotAcc{
					filePath: fp,
					pkgDir:   pkgDir,
					repo:     repo,
					agents:   make(map[string]string),
				}
				hotspotMap[fp] = h
			} else if h.repo == "" && repo != "" {
				h.repo = repo
			}
			if _, exists := h.agents[ag.ID]; !exists {
				h.agents[ag.ID] = ag.Name
				h.mentions++
				if isActive {
					h.activeCount++
				}
			}

			if isActive && pkgDir != "" && pkgDir != "." && pkgDir != "/" {
				p := pkgMap[pkgDir]
				if p == nil {
					p = &pkgAcc{
						pkgDir: pkgDir,
						repo:   repo,
						files:  make(map[string]struct{}),
						agents: make(map[string]string),
					}
					pkgMap[pkgDir] = p
				} else if p.repo == "" && repo != "" {
					p.repo = repo
				}
				p.files[fp] = struct{}{}
				p.agents[ag.ID] = ag.Name
			}
		}
	}

	fileHasConflict := make(map[string]bool, len(hotspotMap))
	var hotspots []model.FileHotspot
	if len(hotspotMap) > 0 {
		hotspots = make([]model.FileHotspot, 0, len(hotspotMap))
		for fp, h := range hotspotMap {
			ids, names := sortedAgentPairs(h.agents)
			hasConflict := conflictFiles[fp] || h.activeCount >= 2
			fileHasConflict[fp] = hasConflict
			hotspots = append(hotspots, model.FileHotspot{
				FilePath:    h.filePath,
				PackageDir:  h.pkgDir,
				Repo:        h.repo,
				AgentIDs:    ids,
				AgentNames:  names,
				TouchCount:  h.mentions + eventFileCounts[fp],
				HasConflict: hasConflict,
			})
		}
		sort.Slice(hotspots, func(i, j int) bool {
			if hotspots[i].HasConflict != hotspots[j].HasConflict {
				return hotspots[i].HasConflict
			}
			if len(hotspots[i].AgentIDs) != len(hotspots[j].AgentIDs) {
				return len(hotspots[i].AgentIDs) > len(hotspots[j].AgentIDs)
			}
			if hotspots[i].TouchCount != hotspots[j].TouchCount {
				return hotspots[i].TouchCount > hotspots[j].TouchCount
			}
			return hotspots[i].FilePath < hotspots[j].FilePath
		})
		if len(hotspots) > maxFileHotspots {
			hotspots = hotspots[:maxFileHotspots]
		}
	}

	var overlaps []model.PackageOverlap
	for _, p := range pkgMap {
		if len(p.agents) < 2 {
			continue
		}
		ids, names := sortedAgentPairs(p.agents)
		files := make([]string, 0, len(p.files))
		hasConflict := false
		for fp := range p.files {
			files = append(files, fp)
			if fileHasConflict[fp] {
				hasConflict = true
			}
		}
		sort.Strings(files)
		overlaps = append(overlaps, model.PackageOverlap{
			PackageDir:  p.pkgDir,
			Repo:        p.repo,
			Files:       files,
			AgentIDs:    ids,
			AgentNames:  names,
			HasConflict: hasConflict,
		})
	}
	if len(overlaps) > 0 {
		sort.Slice(overlaps, func(i, j int) bool {
			if overlaps[i].HasConflict != overlaps[j].HasConflict {
				return overlaps[i].HasConflict
			}
			if len(overlaps[i].AgentIDs) != len(overlaps[j].AgentIDs) {
				return len(overlaps[i].AgentIDs) > len(overlaps[j].AgentIDs)
			}
			if len(overlaps[i].Files) != len(overlaps[j].Files) {
				return len(overlaps[i].Files) > len(overlaps[j].Files)
			}
			return overlaps[i].PackageDir < overlaps[j].PackageDir
		})
		if len(overlaps) > maxPackageOverlaps {
			overlaps = overlaps[:maxPackageOverlaps]
		}
	}

	// 3. Actionable Efficiency Insights.
	var insights []model.EfficiencyInsight
	for _, ag := range agents {
		if ag.Archived {
			continue
		}
		// Low prompt cache hit.
		if ag.Tokens.Input >= 40_000 {
			denom := ag.Tokens.Input + ag.Tokens.CacheRead
			cachePct := float64(ag.Tokens.CacheRead) / float64(denom) * 100.0
			if cachePct < 25.0 {
				insights = append(insights, model.EfficiencyInsight{
					ID:         "low_cache:" + ag.ID,
					Kind:       "low_cache",
					Severity:   "info",
					AgentID:    ag.ID,
					AgentName:  ag.Name,
					Title:      "Low prompt cache hit",
					Detail:     fmt.Sprintf("%s is at %.0f%% cache hit across %s input tokens", ag.Name, cachePct, formatTokenCount(ag.Tokens.Input)),
					ActionHint: "Stabilize system prompt or keep long-lived sessions warm",
				})
			}
		}

		// Bloated context window pressure (active agents >= 75% of context limit).
		if model.IsActiveState(ag.State) {
			used := ag.Tokens.Input + ag.Tokens.Output
			limit := estimateContextLimit(ag.Model, ag.Kind)
			if limit > 0 {
				pct := float64(used) / float64(limit) * 100.0
				if pct >= 75.0 {
					insights = append(insights, model.EfficiencyInsight{
						ID:         "high_context:" + ag.ID,
						Kind:       "high_context",
						Severity:   "warning",
						AgentID:    ag.ID,
						AgentName:  ag.Name,
						Title:      "Context window pressure",
						Detail:     fmt.Sprintf("%s at %.0f%% of %s context", ag.Name, pct, formatTokenCount(limit)),
						ActionHint: "Run /compact or split work into a fresh subagent",
					})
				}
			}
		}

		// High error rate / retry loop (>= 3 error events in recent snapshot window).
		if errCount := errCountByAgent[ag.ID]; errCount >= 3 {
			insights = append(insights, model.EfficiencyInsight{
				ID:         "retry_loop:" + ag.ID,
				Kind:       "retry_loop",
				Severity:   "warning",
				AgentID:    ag.ID,
				AgentName:  ag.Name,
				Title:      "Repeated command/tool failures",
				Detail:     fmt.Sprintf("%s hit %d recent errors", ag.Name, errCount),
				ActionHint: "Inspect Live Log tab to unblock or redirect",
			})
		}
	}

	// Shared package overlap insights (top 3 overlaps).
	overlapLimit := len(overlaps)
	if overlapLimit > maxOverlapInsights {
		overlapLimit = maxOverlapInsights
	}
	for _, ov := range overlaps[:overlapLimit] {
		sev := "info"
		if ov.HasConflict {
			sev = "warning"
		}
		insights = append(insights, model.EfficiencyInsight{
			ID:         "pkg_overlap:" + shortHash(ov.PackageDir),
			Kind:       "pkg_overlap",
			Severity:   sev,
			Title:      "Shared package activity",
			Detail:     fmt.Sprintf("%d agents editing %s", len(ov.AgentIDs), ov.PackageDir),
			ActionHint: "Isolate parallel agents in separate git worktrees",
		})
	}

	if len(insights) > 0 {
		sort.Slice(insights, func(i, j int) bool {
			ri := alertSeverityRank(insights[i].Severity)
			rj := alertSeverityRank(insights[j].Severity)
			if ri != rj {
				return ri < rj
			}
			return insights[i].ID < insights[j].ID
		})
		if len(insights) > maxEfficiencyInsights {
			insights = insights[:maxEfficiencyInsights]
		}
	}

	return model.FleetAnalytics{
		ByModel:          toSortedSlice(byModel),
		ByRepo:           toSortedSlice(byRepo),
		ByNode:           toSortedSlice(byNode),
		CacheHitPct:      cacheHitPct,
		AvgToolLatencyMs: avgLatency,
		FileHotspots:     hotspots,
		PackageOverlaps:  overlaps,
		Insights:         insights,
	}
}

func cleanFilePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func agentRepoName(ag model.Agent) string {
	if ag.Workspace != "" {
		base := filepath.Base(filepath.Clean(ag.Workspace))
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	if ag.Project != "" {
		base := filepath.Base(filepath.Clean(ag.Project))
		if base != "" && base != "." && base != "/" {
			return base
		}
	}
	return ""
}

func sortedAgentPairs(m map[string]string) ([]string, []string) {
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = m[id]
	}
	return ids, names
}

func formatTokenCount(n int64) string {
	if n >= 1_000_000 {
		if n%1_000_000 == 0 {
			return fmt.Sprintf("%dM", n/1_000_000)
		}
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000.0)
	}
	if n >= 1_000 {
		if n%1_000 == 0 {
			return fmt.Sprintf("%dk", n/1_000)
		}
		return fmt.Sprintf("%.1fk", float64(n)/1_000.0)
	}
	return fmt.Sprintf("%d", n)
}

// estimateCostUSD computes an approximate USD spend from token counts and model pricing tiers.
func estimateCostUSD(modelName string, kind model.AgentKind, tok model.TokenUsage) float64 {
	if tok.Input == 0 && tok.Output == 0 && tok.CacheRead == 0 {
		return 0
	}
	m := strings.ToLower(modelName)
	// Per-million-token approximate rates (input, output, cache_read)
	inRate, outRate, cacheRate := 3.0, 15.0, 0.30
	switch {
	case strings.Contains(m, "opus"):
		inRate, outRate, cacheRate = 15.0, 75.0, 1.50
	case strings.Contains(m, "haiku") || strings.Contains(m, "flash") || strings.Contains(m, "mini"):
		inRate, outRate, cacheRate = 0.80, 4.0, 0.08
	case strings.Contains(m, "deepseek"):
		inRate, outRate, cacheRate = 0.55, 2.19, 0.14
	case strings.Contains(m, "gemini") || kind == model.KindAntigravity || kind == model.KindGemini:
		inRate, outRate, cacheRate = 1.25, 10.0, 0.31
	case strings.Contains(m, "codex") || strings.Contains(m, "gpt") || kind == model.KindCodex:
		inRate, outRate, cacheRate = 2.50, 10.0, 0.25
	}
	cost := (float64(tok.Input)*inRate + float64(tok.Output)*outRate + float64(tok.CacheRead)*cacheRate) / 1_000_000.0
	return cost
}

func mergeHookLeadIntoTranscript(target, hook *model.Agent, now time.Time) {
	hookIsFresher := hook.LastActivityAt.After(target.LastActivityAt) ||
		(now.Sub(hook.LastActivityAt) < 12*time.Second && !target.LastActivityAt.After(hook.LastActivityAt))
	if hookIsFresher {
		if hook.State != "" {
			target.State = hook.State
		}
		if hook.CurrentAction != "" {
			target.CurrentAction = hook.CurrentAction
		}
		if hook.CurrentTool != "" {
			target.CurrentTool = hook.CurrentTool
		}
		if hook.CurrentFile != "" {
			target.CurrentFile = hook.CurrentFile
		}
	}
	if target.Model == "" && hook.Model != "" {
		target.Model = hook.Model
	}
	if target.Workspace == "" && hook.Workspace != "" {
		target.Workspace = hook.Workspace
	}
	if target.Project == "" && hook.Project != "" {
		target.Project = hook.Project
	}
	if target.GitBranch == "" && hook.GitBranch != "" {
		target.GitBranch = hook.GitBranch
	}
	if target.Node == "" && hook.Node != "" {
		target.Node = hook.Node
	}
	if target.Worktree == "" && hook.Worktree != "" {
		target.Worktree = hook.Worktree
	}
	if target.TranscriptPath == "" && hook.TranscriptPath != "" {
		target.TranscriptPath = hook.TranscriptPath
	}
	if target.PID == 0 && hook.PID > 0 {
		target.PID = hook.PID
	}
	if hook.Tokens.Input > target.Tokens.Input {
		target.Tokens.Input = hook.Tokens.Input
	}
	if hook.Tokens.Output > target.Tokens.Output {
		target.Tokens.Output = hook.Tokens.Output
	}
	if hook.Tokens.CacheRead > target.Tokens.CacheRead {
		target.Tokens.CacheRead = hook.Tokens.CacheRead
	}
	if len(hook.ToolCounts) > 0 {
		if target.ToolCounts == nil {
			target.ToolCounts = make(map[string]int, len(hook.ToolCounts))
		}
		for k, v := range hook.ToolCounts {
			if v > target.ToolCounts[k] {
				target.ToolCounts[k] = v
			}
		}
	}
	for i := len(hook.TouchedFiles) - 1; i >= 0; i-- {
		target.TouchedFiles = prependUnique(target.TouchedFiles, hook.TouchedFiles[i], maxTouchedFiles)
	}
	if !hook.StartedAt.IsZero() && (target.StartedAt.IsZero() || hook.StartedAt.Before(target.StartedAt)) {
		target.StartedAt = hook.StartedAt
	}
	if hook.LastActivityAt.After(target.LastActivityAt) {
		target.LastActivityAt = hook.LastActivityAt
	}
}

func shouldAbsorbExtraProcess(proc, target *model.Agent) bool {
	if !model.IsActiveState(proc.State) || proc.State == model.StateWaiting {
		return true
	}
	return proc.CPUPercent <= target.CPUPercent || proc.CPUPercent < 15.0
}

func shortID(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func shortIDTag(id string) string {
	if len(id) <= 4 {
		return id
	}
	return id[len(id)-4:]
}

func (s *Store) broadcast(snap model.FleetSnapshot, ver uint64) {
	if s.history != nil {
		s.history.Record(snap)
	}
	if s.ledger != nil {
		s.ledger.Observe(snap)
	}
	s.evaluateAutoStops(snap)

	s.mu.RLock()
	hasSubs := len(s.subscribers) > 0
	s.mu.RUnlock()
	if !hasSubs {
		return
	}
	if data, err := json.Marshal(snap); err == nil {
		s.mu.Lock()
		if ver >= s.cachedSnapVer {
			s.cachedSnapVer = ver
			s.cachedSnapJSON = data
			s.cachedSnapAt = time.Now()
		}
		s.mu.Unlock()
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subscribers {
		select {
		case ch <- snap:
		default:
			// Coalesce latest-wins: drain stale frame so slow SSE subscriber gets latest snapshot.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- snap:
			default:
			}
		}
	}
}

type autoStopTrigger struct {
	agent  model.Agent
	reason string
}

func (s *Store) evaluateAutoStops(snap model.FleetSnapshot) {
	cfg := snap.Guardrails
	if (!cfg.AutoStopOnLoop && !cfg.AutoStopOnBudget) || len(snap.Alerts) == 0 {
		return
	}

	s.mu.Lock()
	fn := s.autoStopHandler
	if fn == nil {
		s.mu.Unlock()
		return
	}

	now := time.Now()
	if len(s.autoStopCooldown) > 64 {
		for id, ts := range s.autoStopCooldown {
			if now.Sub(ts) > 5*time.Minute {
				delete(s.autoStopCooldown, id)
			}
		}
	}

	activeAgents := make(map[string]model.Agent, len(snap.Agents))
	for _, ag := range snap.Agents {
		if ag.Archived {
			continue
		}
		if model.IsActiveState(ag.State) || ag.State == model.StateError {
			activeAgents[ag.ID] = cloneAgent(ag)
		}
	}

	var triggers []autoStopTrigger
	trySchedule := func(ag model.Agent, reason string) {
		if last, ok := s.autoStopCooldown[ag.ID]; ok && now.Sub(last) < autoStopCooldownWindow {
			return
		}
		s.autoStopCooldown[ag.ID] = now
		triggers = append(triggers, autoStopTrigger{agent: ag, reason: reason})
	}

	for _, al := range snap.Alerts {
		switch al.Type {
		case "stuck_loop":
			if !cfg.AutoStopOnLoop || al.AgentID == "" {
				continue
			}
			if ag, ok := activeAgents[al.AgentID]; ok {
				trySchedule(ag, fmt.Sprintf("Auto-stop (loop): %s", al.Message))
			}
		case "agent_budget":
			if !cfg.AutoStopOnBudget || al.AgentID == "" {
				continue
			}
			if ag, ok := activeAgents[al.AgentID]; ok {
				trySchedule(ag, fmt.Sprintf("Auto-stop (agent budget): %s", al.Message))
			}
		case "budget_exceeded":
			if !cfg.AutoStopOnBudget {
				continue
			}
			for _, ag := range snap.Agents {
				if activeAg, ok := activeAgents[ag.ID]; ok {
					trySchedule(activeAg, fmt.Sprintf("Auto-stop (fleet budget): %s", al.Message))
				}
			}
		}
	}
	s.mu.Unlock()

	for _, trig := range triggers {
		go fn(trig.agent, trig.reason)
	}
}

func cloneAgent(a model.Agent) model.Agent {
	if a.ToolCounts != nil {
		tc := make(map[string]int, len(a.ToolCounts))
		for k, v := range a.ToolCounts {
			tc[k] = v
		}
		a.ToolCounts = tc
	}
	if a.TouchedFiles != nil {
		tf := make([]string, len(a.TouchedFiles))
		copy(tf, a.TouchedFiles)
		a.TouchedFiles = tf
	}
	return a
}

func prependUnique(list []string, item string, limit int) []string {
	out := make([]string, 0, len(list)+1)
	out = append(out, item)
	for _, v := range list {
		if v != item {
			out = append(out, v)
		}
		if len(out) >= limit {
			break
		}
	}
	return out
}

func shortHash(v string) string {
	sum := sha1.Sum([]byte(v))
	return hex.EncodeToString(sum[:4])
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if len(runes) <= max || max < 2 {
		return s
	}
	return string(runes[:max-1]) + "…"
}

// ClassifyToolEvent maps a tool name to a normalized event type.
func ClassifyToolEvent(tool string) string {
	t := strings.ToLower(tool)
	switch {
	case strings.Contains(t, "edit") || strings.Contains(t, "write") || strings.Contains(t, "patch") || strings.Contains(t, "replace") || strings.Contains(t, "create"):
		return "file_edit"
	case strings.Contains(t, "read") || strings.Contains(t, "grep") || strings.Contains(t, "find") || strings.Contains(t, "glob") || strings.Contains(t, "search") || strings.Contains(t, "list") || strings.Contains(t, "view"):
		return "file_read"
	case strings.Contains(t, "bash") || strings.Contains(t, "command") || strings.Contains(t, "shell") || strings.Contains(t, "exec") || strings.Contains(t, "terminal"):
		return "command"
	default:
		return "tool_call"
	}
}

// StateFromToolAndType determines the best visual AgentState for a tool/event.
func StateFromToolAndType(tool, evType string) model.AgentState {
	switch evType {
	case "file_edit":
		return model.StateCoding
	case "file_read":
		return model.StateReading
	case "command":
		return model.StateRunningCmd
	case "thinking":
		return model.StateThinking
	case "error":
		return model.StateError
	default:
		if tool != "" {
			return model.StateCoding
		}
		return model.StateThinking
	}
}
