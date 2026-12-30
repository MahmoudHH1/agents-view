package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

const (
	maxSessionAge       = 24 * time.Hour
	activeWindow        = 15 * time.Second
	waitingWindow       = 2 * time.Minute
	maxEventsPerSession = 35
	defaultSubagentTTL  = 5 * time.Minute
)

type fileSig struct {
	modTime   time.Time
	size      int64
	lastCheck time.Time
	archived  bool
}

// LogCollector watches local session transcripts for Antigravity, Claude Code, Codex CLI, and Gemini CLI.
type LogCollector struct {
	store           *store.Store
	interval        time.Duration
	subagentIdleTTL time.Duration
	roots           []string
	mu              sync.Mutex
	cache           map[string]fileSig
}

// NewLogCollector builds a zero-config local transcript collector.
func NewLogCollector(st *store.Store, interval time.Duration, extraRoots ...string) *LogCollector {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	return &LogCollector{
		store:           st,
		interval:        interval,
		subagentIdleTTL: defaultSubagentTTL,
		roots:           discoverHomeRoots(extraRoots),
		cache:           make(map[string]fileSig),
	}
}

// SetSubagentIdleTTL configures the idle threshold after which unchanged subagent files are marked archived.
func (l *LogCollector) SetSubagentIdleTTL(d time.Duration) {
	if d <= 0 {
		return
	}
	l.mu.Lock()
	l.subagentIdleTTL = d
	l.mu.Unlock()
}

// Run polls local session log directories until ctx is canceled.
func (l *LogCollector) Run(ctx context.Context) {
	l.ScanOnce()
	ticker := time.NewTicker(l.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.ScanOnce()
		}
	}
}

// ScanOnce scans all known agent log locations and records fresh observations.
func (l *LogCollector) ScanOnce() {
	var agents []model.Agent
	var events []model.ActivityEvent
	visited := make(map[string]struct{})

	for _, root := range l.roots {
		// 1. Antigravity (agy) transcripts
		agyDirs := []string{
			filepath.Join(root, ".gemini", "antigravity-cli", "brain"),
			filepath.Join(root, "snap", "antigravity-cli", "common", ".gemini", "antigravity-cli", "brain"),
		}
		for _, dir := range agyDirs {
			a, e := l.scanAntigravityDir(dir, visited)
			agents = append(agents, a...)
			events = append(events, e...)
		}

		// 2. Claude Code transcripts
		claudeDir := filepath.Join(root, ".claude", "projects")
		a, e := l.scanClaudeDir(claudeDir, visited)
		agents = append(agents, a...)
		events = append(events, e...)

		// 3. Codex CLI transcripts
		codexDir := filepath.Join(root, ".codex", "sessions")
		a, e = l.scanCodexDir(codexDir, visited)
		agents = append(agents, a...)
		events = append(events, e...)

		// 4. Gemini CLI chats
		geminiDir := filepath.Join(root, ".gemini", "tmp")
		a, e = l.scanGeminiDir(geminiDir, visited)
		agents = append(agents, a...)
		events = append(events, e...)
	}

	l.pruneCache(visited)

	if len(agents) > 0 || len(events) > 0 {
		l.store.RecordBatch(agents, events)
	}
}

func discoverHomeRoots(extra []string) []string {
	seen := make(map[string]struct{})
	var roots []string
	add := func(p string) {
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		if _, ok := seen[clean]; ok {
			return
		}
		if info, err := os.Stat(clean); err == nil && info.IsDir() {
			seen[clean] = struct{}{}
			roots = append(roots, clean)
		}
	}

	if h, err := os.UserHomeDir(); err == nil {
		add(h)
		// If running inside a snap confinement (e.g. /home/user/snap/app/common), also include /home/user.
		if idx := strings.Index(h, string(filepath.Separator)+"snap"+string(filepath.Separator)); idx > 0 {
			add(h[:idx])
		}
	}
	if u := os.Getenv("USER"); u != "" {
		add(filepath.Join("/home", u))
		add(filepath.Join("/Users", u))
	}
	for _, r := range extra {
		add(r)
	}
	return roots
}

func (l *LogCollector) shouldParse(path string, info os.FileInfo, visited map[string]struct{}) bool {
	if info == nil || info.IsDir() {
		return false
	}
	if time.Since(info.ModTime()) > maxSessionAge {
		return false
	}
	if visited != nil {
		visited[path] = struct{}{}
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if prev, ok := l.cache[path]; ok && prev.modTime.Equal(info.ModTime()) && prev.size == info.Size() {
		if prev.archived {
			return false
		}
		// Unchanged files older than 5 minutes don't need periodic re-evaluation.
		if time.Since(info.ModTime()) > 5*time.Minute {
			return false
		}
		// Throttle unchanged active/waiting files so we only re-evaluate recency transitions every ~15s.
		if now.Sub(prev.lastCheck) < 15*time.Second {
			return false
		}
	}
	l.cache[path] = fileSig{
		modTime:   info.ModTime(),
		size:      info.Size(),
		lastCheck: now,
	}
	return true
}

func (l *LogCollector) pruneCache(visited map[string]struct{}) {
	l.mu.Lock()
	var candidates []string
	for p := range l.cache {
		if _, seen := visited[p]; !seen {
			candidates = append(candidates, p)
		}
	}
	l.mu.Unlock()

	if len(candidates) == 0 {
		return
	}

	var stale []string
	for _, p := range candidates {
		info, err := os.Stat(p)
		if err != nil || time.Since(info.ModTime()) > maxSessionAge {
			stale = append(stale, p)
		}
	}
	if len(stale) == 0 {
		return
	}

	l.mu.Lock()
	for _, p := range stale {
		if _, seen := visited[p]; !seen {
			delete(l.cache, p)
		}
	}
	l.mu.Unlock()
}

func (l *LogCollector) markArchivedIfEligible(path string, agent model.Agent) {
	if !agent.IsSubagent || model.IsActiveState(agent.State) || agent.State == model.StateError {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.Since(agent.LastActivityAt) > l.subagentIdleTTL {
		if sig, ok := l.cache[path]; ok {
			sig.archived = true
			l.cache[path] = sig
		}
	}
}

// --- Antigravity (agy) parser ---

type agyEntry struct {
	StepIndex       int       `json:"step_index"`
	Type            string    `json:"type"`
	Status          string    `json:"status"`
	Error           string    `json:"error"`
	CreatedAt       time.Time `json:"created_at"`
	Model           string    `json:"model"`
	Content         string    `json:"content"`
	InputTokens     int64     `json:"input_tokens"`
	CacheReadTokens int64     `json:"cache_read_tokens"`
	OutputTokens    int64     `json:"output_tokens"`
	Thinking        string    `json:"thinking"`
	ExitCode        *int      `json:"exit_code"`
	ToolCalls       []struct {
		Name string                 `json:"name"`
		Args map[string]interface{} `json:"args"`
	} `json:"tool_calls"`
}

var agySenderRe = regexp.MustCompile(`sender=([0-9a-fA-F-]{8,36})`)

func (l *LogCollector) scanAntigravityDir(brainDir string, visited map[string]struct{}) ([]model.Agent, []model.ActivityEvent) {
	entries, err := os.ReadDir(brainDir)
	if err != nil {
		return nil, nil
	}

	var agents []model.Agent
	var events []model.ActivityEvent

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sessionID := e.Name()
		transcript := filepath.Join(brainDir, sessionID, ".system_generated", "logs", "transcript.jsonl")
		info, err := os.Stat(transcript)
		if err != nil || !l.shouldParse(transcript, info, visited) {
			continue
		}
		agent, evs, ok := ParseAntigravityTranscript(transcript, sessionID, info.ModTime())
		if ok {
			l.markArchivedIfEligible(transcript, agent)
			agents = append(agents, agent)
			events = append(events, evs...)
		}
	}
	resolveParentNames(agents)
	return agents, events
}

// ParseAntigravityTranscript parses an Antigravity transcript.jsonl into an Agent and recent ActivityEvents.
func ParseAntigravityTranscript(path, sessionID string, modTime time.Time) (model.Agent, []model.ActivityEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return model.Agent{}, nil, false
	}
	defer f.Close()

	short := shortID(sessionID, 8)
	agentID := "agy-" + short

	agent := model.Agent{
		ID:             agentID,
		Name:           "Antigravity · " + short,
		Kind:           model.KindAntigravity,
		State:          model.StateIdle,
		Source:         "transcript",
		SessionID:      sessionID,
		TranscriptPath: path,
		ToolCounts:     make(map[string]int),
		LastActivityAt: modTime,
	}

	var events []model.ActivityEvent
	var lastEventType string
	var lastTool string
	var lastAction string
	var lastStatus string
	var workspace string
	var fallbackWorkspace string
	touchedMap := make(map[string]struct{})
	var touched []string
	seenUserOrModel := false

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec agyEntry
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}

		lastStatus = rec.Status
		ts := rec.CreatedAt
		if ts.IsZero() {
			ts = modTime
		}
		if agent.StartedAt.IsZero() || ts.Before(agent.StartedAt) {
			agent.StartedAt = ts
		}
		if ts.After(agent.LastActivityAt) {
			agent.LastActivityAt = ts
		}
		if rec.Model != "" {
			agent.Model = prettifyModel(rec.Model)
		}
		agent.Tokens.Input += rec.InputTokens
		agent.Tokens.Output += rec.OutputTokens
		agent.Tokens.CacheRead += rec.CacheReadTokens

		// Only an initial SYSTEM_MESSAGE (before any USER_INPUT / PLANNER_RESPONSE / USER_REQUEST / MODEL_RESPONSE)
		// with sender=<parent-uuid> indicates this conversation was spawned as a subagent; later SYSTEM_MESSAGEs on a Lead are subagent replies!
		if !agent.IsSubagent && !seenUserOrModel && rec.Type == "SYSTEM_MESSAGE" && rec.Content != "" {
			if m := agySenderRe.FindStringSubmatch(rec.Content); len(m) == 2 && m[1] != sessionID {
				parentShort := shortID(m[1], 8)
				agent.IsSubagent = true
				agent.ParentID = "agy-" + parentShort
				agent.Role = "Subagent"
				if idx := strings.Index(rec.Content, "Act as a"); idx >= 0 {
					snippet := rec.Content[idx:]
					if star1 := strings.Index(snippet, "**"); star1 >= 0 {
						rest := snippet[star1+2:]
						if star2 := strings.Index(rest, "**"); star2 > 0 && star2 < 42 {
							agent.Role = strings.TrimSpace(rest[:star2])
						}
					}
				}
			}
		}
		if rec.Type == "USER_INPUT" || rec.Type == "PLANNER_RESPONSE" || rec.Type == "USER_REQUEST" || rec.Type == "MODEL_RESPONSE" || len(rec.ToolCalls) > 0 {
			seenUserOrModel = true
		}

		if len(rec.ToolCalls) > 0 {
			for idx, tc := range rec.ToolCalls {
				tool := tc.Name
				if tool == "" {
					continue
				}
				agent.ToolCounts[tool]++
				evType := store.ClassifyToolEvent(tool)
				filePath := extractArgPath(tc.Args)
				if filePath != "" {
					if _, seen := touchedMap[filePath]; !seen {
						touchedMap[filePath] = struct{}{}
						touched = append(touched, filePath)
					}
					if isInternalAgentPath(filePath) {
						if fallbackWorkspace == "" {
							fallbackWorkspace = inferWorkspaceFromPath(filePath)
						}
					} else if workspace == "" {
						workspace = inferWorkspaceFromPath(filePath)
					}
					agent.CurrentFile = filePath
				}
				summary := summarizeToolCall(tool, tc.Args, filePath)
				lastEventType = evType
				lastTool = tool
				lastAction = summary
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-s%d-t%d", agentID, rec.StepIndex, idx),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindAntigravity,
					Timestamp: ts,
					Type:      evType,
					Tool:      tool,
					Summary:   summary,
					FilePath:  filePath,
					Source:    "transcript",
				})
			}
		}

		if rec.Type == "ERROR_MESSAGE" || rec.Status == "ERROR" || rec.Error != "" {
			errSummary := "Agent error encountered"
			if rec.Error != "" {
				errSummary = truncateStr(rec.Error, 76)
			} else if rec.Content != "" {
				errSummary = truncateStr(rec.Content, 76)
			}
			lastEventType = "error"
			lastAction = errSummary
			events = append(events, model.ActivityEvent{
				ID:        fmt.Sprintf("%s-s%d-err", agentID, rec.StepIndex),
				AgentID:   agentID,
				AgentName: agent.Name,
				AgentKind: model.KindAntigravity,
				Timestamp: ts,
				Type:      "error",
				Summary:   errSummary,
				ExitCode:  rec.ExitCode,
				Source:    "transcript",
			})
		} else if len(rec.ToolCalls) == 0 && rec.Thinking != "" {
			lastEventType = "thinking"
			lastAction = "Reasoning through next step"
			events = append(events, model.ActivityEvent{
				ID:        fmt.Sprintf("%s-s%d-think", agentID, rec.StepIndex),
				AgentID:   agentID,
				AgentName: agent.Name,
				AgentKind: model.KindAntigravity,
				Timestamp: ts,
				Type:      "thinking",
				Summary:   "Planning & reasoning",
				Source:    "transcript",
			})
		} else if rec.ExitCode != nil && *rec.ExitCode != 0 {
			lastEventType = "error"
			lastAction = fmt.Sprintf("Command exited with code %d", *rec.ExitCode)
			events = append(events, model.ActivityEvent{
				ID:        fmt.Sprintf("%s-s%d-err", agentID, rec.StepIndex),
				AgentID:   agentID,
				AgentName: agent.Name,
				AgentKind: model.KindAntigravity,
				Timestamp: ts,
				Type:      "error",
				Summary:   lastAction,
				ExitCode:  rec.ExitCode,
				Source:    "transcript",
			})
		}
	}

	if workspace == "" {
		workspace = fallbackWorkspace
	}
	if workspace != "" {
		agent.Workspace = workspace
		agent.Project = filepath.Base(workspace)
		agent.GitBranch = DetectGitBranch(workspace)
		if agent.IsSubagent && agent.Role != "" && agent.Role != "Subagent" {
			agent.Name = agent.Role + " · " + agent.Project
		} else if agent.IsSubagent {
			agent.Name = "Subagent · " + agent.Project
		} else {
			agent.Name = "Antigravity · " + agent.Project
		}
		for i := range events {
			events[i].AgentName = agent.Name
		}
	} else if agent.IsSubagent && agent.Role != "" {
		agent.Name = agent.Role + " · " + short
		for i := range events {
			events[i].AgentName = agent.Name
		}
	}

	agent.CurrentTool = lastTool
	agent.CurrentAction = lastAction
	if agent.CurrentAction == "" {
		agent.CurrentAction = "Session active"
	}
	agent.TouchedFiles = reverseSlice(touched)
	if lastStatus == "RUNNING" && time.Since(modTime) <= waitingWindow {
		agent.State = store.StateFromToolAndType(lastTool, lastEventType)
	} else {
		agent.State = inferStateFromRecency(modTime, lastTool, lastEventType)
	}

	if len(events) > maxEventsPerSession {
		events = events[len(events)-maxEventsPerSession:]
	}
	return agent, events, true
}

// --- Claude Code parser ---

type claudeEntry struct {
	Type              string    `json:"type"`
	Timestamp         time.Time `json:"timestamp"`
	SessionID         string    `json:"sessionId"`
	ParentSessionID   string    `json:"parentSessionId"`
	IsSidechain       bool      `json:"isSidechain"`
	IsAPIErrorMessage bool      `json:"isApiErrorMessage"`
	CWD               string    `json:"cwd"`
	GitBranch         string    `json:"gitBranch"`
	Message           *struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
		Usage   *struct {
			InputTokens         int64 `json:"input_tokens"`
			OutputTokens        int64 `json:"output_tokens"`
			CacheReadTokens     int64 `json:"cache_read_input_tokens"`
			CacheCreationTokens int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

type claudeContentBlock struct {
	Type    string                 `json:"type"`
	Name    string                 `json:"name"`
	Input   map[string]interface{} `json:"input"`
	IsError bool                   `json:"is_error"`
	Content json.RawMessage        `json:"content"`
}

type datedFile struct {
	path string
	info os.FileInfo
}

func (l *LogCollector) scanClaudeDir(projectsDir string, visited map[string]struct{}) ([]model.Agent, []model.ActivityEvent) {
	if _, err := os.Stat(projectsDir); err != nil {
		return nil, nil
	}

	var leadFiles []datedFile
	var subFiles []datedFile
	_ = filepath.WalkDir(projectsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || time.Since(info.ModTime()) > maxSessionAge {
			return nil
		}
		entry := datedFile{path: path, info: info}
		if strings.Contains(filepath.ToSlash(path), "/subagents/") {
			subFiles = append(subFiles, entry)
		} else {
			leadFiles = append(leadFiles, entry)
		}
		return nil
	})

	sortByNewest := func(s []datedFile) {
		sort.Slice(s, func(i, j int) bool {
			return s[i].info.ModTime().After(s[j].info.ModTime())
		})
	}
	sortByNewest(leadFiles)
	sortByNewest(subFiles)
	if len(leadFiles) > 16 {
		leadFiles = leadFiles[:16]
	}
	if len(subFiles) > 32 {
		subFiles = subFiles[:32]
	}

	files := make([]datedFile, 0, len(leadFiles)+len(subFiles))
	files = append(files, leadFiles...)
	files = append(files, subFiles...)

	var agents []model.Agent
	var events []model.ActivityEvent
	for _, f := range files {
		if !l.shouldParse(f.path, f.info, visited) {
			continue
		}
		agent, evs, ok := ParseClaudeTranscript(f.path, f.info.ModTime())
		if ok {
			l.markArchivedIfEligible(f.path, agent)
			agents = append(agents, agent)
			events = append(events, evs...)
		}
	}
	resolveParentNames(agents)
	return agents, events
}

// ParseClaudeTranscript parses a Claude Code session JSONL file.
func ParseClaudeTranscript(path string, modTime time.Time) (model.Agent, []model.ActivityEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return model.Agent{}, nil, false
	}
	defer f.Close()

	base := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	isSubPath := strings.Contains(filepath.ToSlash(path), "/subagents/")
	trimmedBase := strings.TrimPrefix(base, "agent-")
	short := shortID(trimmedBase, 10)
	agentID := "claude-" + short
	if isSubPath {
		agentID = "claude-sub-" + short
	}
	agent := model.Agent{
		ID:             agentID,
		Name:           "Claude Code · " + short,
		Kind:           model.KindClaude,
		State:          model.StateIdle,
		Source:         "transcript",
		SessionID:      base,
		TranscriptPath: path,
		IsSubagent:     isSubPath,
		ToolCounts:     make(map[string]int),
		LastActivityAt: modTime,
	}
	if isSubPath {
		agent.Role = "Subagent"
		parentDir := filepath.Base(filepath.Dir(filepath.Dir(path)))
		if len(parentDir) >= 8 {
			agent.ParentID = "claude-" + shortID(parentDir, 10)
		}
	}

	var events []model.ActivityEvent
	var lastEventType, lastTool, lastAction string
	touchedMap := make(map[string]struct{})
	var touched []string
	usageByMsg := make(map[string]model.TokenUsage)
	var anonTokens model.TokenUsage

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec claudeEntry
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}

		ts := rec.Timestamp
		if ts.IsZero() {
			ts = modTime
		}
		if agent.StartedAt.IsZero() || ts.Before(agent.StartedAt) {
			agent.StartedAt = ts
		}
		if ts.After(agent.LastActivityAt) {
			agent.LastActivityAt = ts
		}
		if rec.CWD != "" {
			agent.Workspace = rec.CWD
			agent.Project = filepath.Base(rec.CWD)
		}
		if rec.GitBranch != "" {
			agent.GitBranch = rec.GitBranch
		}
		if rec.SessionID != "" {
			agent.SessionID = rec.SessionID
		}
		if rec.IsSidechain {
			agent.IsSubagent = true
			if agent.Role == "" {
				agent.Role = "Subagent"
			}
		}
		if rec.ParentSessionID != "" && agent.ParentID == "" {
			agent.ParentID = "claude-" + shortID(rec.ParentSessionID, 10)
			agent.IsSubagent = true
			if agent.Role == "" {
				agent.Role = "Subagent"
			}
		}
		if rec.IsAPIErrorMessage {
			lastEventType = "error"
			lastAction = "Claude API error"
			events = append(events, model.ActivityEvent{
				ID:        fmt.Sprintf("%s-l%d-apierr", agentID, lineNo),
				AgentID:   agentID,
				AgentName: agent.Name,
				AgentKind: model.KindClaude,
				Timestamp: ts,
				Type:      "error",
				Summary:   lastAction,
				Source:    "transcript",
			})
		}
		if rec.Message == nil {
			continue
		}
		if rec.Message.Model != "" {
			agent.Model = prettifyModel(rec.Message.Model)
		}
		if rec.Message.Usage != nil {
			u := model.TokenUsage{
				Input:     rec.Message.Usage.InputTokens + rec.Message.Usage.CacheCreationTokens,
				Output:    rec.Message.Usage.OutputTokens,
				CacheRead: rec.Message.Usage.CacheReadTokens,
			}
			if rec.Message.ID != "" {
				prev := usageByMsg[rec.Message.ID]
				if u.Input > prev.Input {
					prev.Input = u.Input
				}
				if u.Output > prev.Output {
					prev.Output = u.Output
				}
				if u.CacheRead > prev.CacheRead {
					prev.CacheRead = u.CacheRead
				}
				usageByMsg[rec.Message.ID] = prev
			} else {
				anonTokens.Input += u.Input
				anonTokens.Output += u.Output
				anonTokens.CacheRead += u.CacheRead
			}
		}

		var blocks []claudeContentBlock
		if len(rec.Message.Content) > 0 && rec.Message.Content[0] == '[' {
			_ = json.Unmarshal(rec.Message.Content, &blocks)
		}
		for idx, b := range blocks {
			switch b.Type {
			case "tool_use":
				tool := b.Name
				if tool == "" {
					continue
				}
				agent.ToolCounts[tool]++
				evType := store.ClassifyToolEvent(tool)
				filePath := extractArgPath(b.Input)
				if filePath != "" {
					if _, seen := touchedMap[filePath]; !seen {
						touchedMap[filePath] = struct{}{}
						touched = append(touched, filePath)
					}
					agent.CurrentFile = filePath
				}
				summary := summarizeToolCall(tool, b.Input, filePath)
				lastEventType = evType
				lastTool = tool
				lastAction = summary
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-l%d-b%d", agentID, lineNo, idx),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindClaude,
					Timestamp: ts,
					Type:      evType,
					Tool:      tool,
					Summary:   summary,
					FilePath:  filePath,
					Source:    "transcript",
				})
			case "tool_result":
				if b.IsError {
					errMsg := extractRawContentText(b.Content)
					if errMsg == "" {
						errMsg = "Tool execution failed"
					}
					errMsg = truncateStr(errMsg, 76)
					lastEventType = "error"
					lastAction = errMsg
					events = append(events, model.ActivityEvent{
						ID:        fmt.Sprintf("%s-l%d-b%d-err", agentID, lineNo, idx),
						AgentID:   agentID,
						AgentName: agent.Name,
						AgentKind: model.KindClaude,
						Timestamp: ts,
						Type:      "error",
						Summary:   errMsg,
						Source:    "transcript",
					})
				}
			case "thinking":
				lastEventType = "thinking"
				lastAction = "Thinking deeply..."
			}
		}
	}

	agent.Tokens = anonTokens
	for _, u := range usageByMsg {
		agent.Tokens.Input += u.Input
		agent.Tokens.Output += u.Output
		agent.Tokens.CacheRead += u.CacheRead
	}

	if agent.Project != "" {
		if agent.IsSubagent {
			agent.Name = "Claude Subagent · " + agent.Project
		} else {
			agent.Name = "Claude Code · " + agent.Project
		}
		for i := range events {
			events[i].AgentName = agent.Name
		}
	}
	if agent.GitBranch == "" && agent.Workspace != "" {
		agent.GitBranch = DetectGitBranch(agent.Workspace)
	}
	agent.CurrentTool = lastTool
	agent.CurrentAction = lastAction
	if agent.CurrentAction == "" {
		agent.CurrentAction = "Session active"
	}
	agent.TouchedFiles = reverseSlice(touched)
	agent.State = inferStateFromRecency(modTime, lastTool, lastEventType)

	if len(events) > maxEventsPerSession {
		events = events[len(events)-maxEventsPerSession:]
	}
	return agent, events, true
}

// --- Codex CLI parser ---

type codexEntry struct {
	Timestamp time.Time       `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

func (l *LogCollector) scanCodexDir(sessionsDir string, visited map[string]struct{}) ([]model.Agent, []model.ActivityEvent) {
	if _, err := os.Stat(sessionsDir); err != nil {
		return nil, nil
	}
	var files []datedFile
	_ = filepath.WalkDir(sessionsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || time.Since(info.ModTime()) > maxSessionAge {
			return nil
		}
		files = append(files, datedFile{path: path, info: info})
		return nil
	})

	sort.Slice(files, func(i, j int) bool {
		return files[i].info.ModTime().After(files[j].info.ModTime())
	})
	if len(files) > 24 {
		files = files[:24]
	}

	var agents []model.Agent
	var events []model.ActivityEvent
	for _, f := range files {
		if !l.shouldParse(f.path, f.info, visited) {
			continue
		}
		agent, evs, ok := ParseCodexTranscript(f.path, f.info.ModTime())
		if ok {
			l.markArchivedIfEligible(f.path, agent)
			agents = append(agents, agent)
			events = append(events, evs...)
		}
	}
	resolveParentNames(agents)
	return agents, events
}

func codexShortID(id string) string {
	if len(id) > 10 {
		return id[len(id)-8:]
	}
	return id
}

// ParseCodexTranscript parses an OpenAI Codex CLI rollout JSONL log.
func ParseCodexTranscript(path string, modTime time.Time) (model.Agent, []model.ActivityEvent, bool) {
	f, err := os.Open(path)
	if err != nil {
		return model.Agent{}, nil, false
	}
	defer f.Close()

	base := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	short := codexShortID(base)
	agentID := "codex-" + short

	agent := model.Agent{
		ID:             agentID,
		Name:           "Codex CLI · " + short,
		Kind:           model.KindCodex,
		State:          model.StateIdle,
		Source:         "transcript",
		SessionID:      base,
		TranscriptPath: path,
		ToolCounts:     make(map[string]int),
		LastActivityAt: modTime,
	}

	var events []model.ActivityEvent
	var lastEventType, lastTool, lastAction string
	touchedMap := make(map[string]struct{})
	var touched []string
	turnCompleted := false

	addTouched := func(fp string) {
		if fp == "" {
			return
		}
		if _, seen := touchedMap[fp]; !seen {
			touchedMap[fp] = struct{}{}
			touched = append(touched, fp)
		}
		agent.CurrentFile = fp
	}

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rec codexEntry
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			continue
		}
		ts := rec.Timestamp
		if ts.IsZero() {
			ts = modTime
		}
		if agent.StartedAt.IsZero() || ts.Before(agent.StartedAt) {
			agent.StartedAt = ts
		}
		if ts.After(agent.LastActivityAt) {
			agent.LastActivityAt = ts
		}

		var payload map[string]interface{}
		if len(rec.Payload) > 0 {
			_ = json.Unmarshal(rec.Payload, &payload)
		}
		if payload == nil {
			continue
		}

		switch rec.Type {
		case "session_meta", "turn_context":
			if id, ok := payload["id"].(string); ok && id != "" {
				agent.SessionID = id
			}
			if cwd, ok := payload["cwd"].(string); ok && cwd != "" {
				agent.Workspace = cwd
				agent.Project = filepath.Base(cwd)
			}
			if m, ok := payload["model"].(string); ok && m != "" {
				agent.Model = prettifyModel(m)
			}
			if src, ok := payload["source"].(map[string]interface{}); ok {
				if sub, ok := src["subagent"].(map[string]interface{}); ok {
					agent.IsSubagent = true
					info := sub
					if tsMap, ok := sub["thread_spawn"].(map[string]interface{}); ok {
						info = tsMap
					}
					if ptid, ok := info["parent_thread_id"].(string); ok && ptid != "" {
						agent.ParentID = "codex-" + codexShortID(ptid)
					}
					if role, ok := info["agent_role"].(string); ok && role != "" {
						agent.Role = role
					}
					if nick, ok := info["agent_nickname"].(string); ok && nick != "" && agent.Role == "" {
						agent.Role = nick
					}
					if agent.Role == "" {
						agent.Role = "Subagent"
					}
				}
			}
			if role, ok := payload["agent_role"].(string); ok && role != "" && agent.Role == "" {
				agent.Role = role
			}
			if nick, ok := payload["agent_nickname"].(string); ok && nick != "" && agent.Role == "" {
				agent.Role = nick
			}
		case "response_item":
			pType, _ := payload["type"].(string)
			switch pType {
			case "function_call", "custom_tool_call":
				turnCompleted = false
				tool, _ := payload["name"].(string)
				if tool == "" {
					if pType == "custom_tool_call" {
						tool = "apply_patch"
					} else {
						tool = "shell"
					}
				}
				agent.ToolCounts[tool]++
				var argsMap map[string]interface{}
				if rawArgs, ok := payload["arguments"].(string); ok {
					_ = json.Unmarshal([]byte(rawArgs), &argsMap)
				}
				evType := store.ClassifyToolEvent(tool)
				filePath := extractArgPath(argsMap)
				if filePath == "" {
					if inputStr, ok := payload["input"].(string); ok && inputStr != "" {
						patchPaths := extractApplyPatchPaths(inputStr)
						for _, pp := range patchPaths {
							addTouched(pp)
							if filePath == "" {
								filePath = pp
							}
						}
					}
				} else {
					addTouched(filePath)
				}
				summary := summarizeToolCall(tool, argsMap, filePath)
				lastEventType = evType
				lastTool = tool
				lastAction = summary
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-l%d", agentID, lineNo),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindCodex,
					Timestamp: ts,
					Type:      evType,
					Tool:      tool,
					Summary:   summary,
					FilePath:  filePath,
					Source:    "transcript",
				})
			case "local_shell_call":
				turnCompleted = false
				tool := "shell"
				agent.ToolCounts[tool]++
				var cmdStr string
				if action, ok := payload["action"].(map[string]interface{}); ok {
					switch cmdVal := action["command"].(type) {
					case []interface{}:
						parts := make([]string, 0, len(cmdVal))
						for _, p := range cmdVal {
							if ps, ok := p.(string); ok {
								parts = append(parts, ps)
							}
						}
						cmdStr = strings.Join(parts, " ")
					case string:
						cmdStr = cmdVal
					}
					if wd, ok := action["working_directory"].(string); ok && wd != "" && agent.Workspace == "" {
						agent.Workspace = wd
						agent.Project = filepath.Base(wd)
					}
				}
				summary := "shell"
				if cmdStr != "" {
					summary = fmt.Sprintf("shell: %s", truncateStr(cmdStr, 60))
				}
				lastEventType = "command"
				lastTool = tool
				lastAction = summary
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-l%d", agentID, lineNo),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindCodex,
					Timestamp: ts,
					Type:      "command",
					Tool:      tool,
					Summary:   summary,
					Source:    "transcript",
				})
			case "function_call_output", "custom_tool_call_output":
				if errSummary, exitCode, isErr := detectCodexOutputError(payload); isErr {
					lastEventType = "error"
					lastAction = errSummary
					events = append(events, model.ActivityEvent{
						ID:        fmt.Sprintf("%s-l%d-err", agentID, lineNo),
						AgentID:   agentID,
						AgentName: agent.Name,
						AgentKind: model.KindCodex,
						Timestamp: ts,
						Type:      "error",
						Tool:      lastTool,
						Summary:   errSummary,
						ExitCode:  exitCode,
						Source:    "transcript",
					})
				}
			case "reasoning":
				turnCompleted = false
				lastEventType = "thinking"
				lastAction = "Reasoning..."
			}
		case "event_msg":
			if info, ok := payload["info"].(map[string]interface{}); ok {
				if usage, ok := info["total_token_usage"].(map[string]interface{}); ok {
					if v, ok := usage["input_tokens"].(float64); ok {
						agent.Tokens.Input = int64(v)
					}
					if v, ok := usage["output_tokens"].(float64); ok {
						agent.Tokens.Output = int64(v)
					}
					if v, ok := usage["cached_input_tokens"].(float64); ok {
						agent.Tokens.CacheRead = int64(v)
					}
				}
			}
			evType, _ := payload["type"].(string)
			switch evType {
			case "error", "stream_error":
				msg, _ := payload["message"].(string)
				if msg == "" {
					msg, _ = payload["error"].(string)
				}
				if msg == "" {
					msg = "Codex stream error"
				}
				msg = truncateStr(msg, 76)
				lastEventType = "error"
				lastAction = msg
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-l%d-ev-err", agentID, lineNo),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindCodex,
					Timestamp: ts,
					Type:      "error",
					Summary:   msg,
					Source:    "transcript",
				})
			case "turn_aborted":
				turnCompleted = true
				lastEventType = "status"
				lastAction = "Turn aborted"
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-l%d-abort", agentID, lineNo),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindCodex,
					Timestamp: ts,
					Type:      "status",
					Summary:   lastAction,
					Source:    "transcript",
				})
			case "task_complete":
				turnCompleted = true
				lastEventType = "status"
				lastAction = "Turn complete · waiting for input"
			case "task_started", "user_message":
				turnCompleted = false
			}
		}
	}

	if agent.Project != "" {
		if agent.IsSubagent && agent.Role != "" && agent.Role != "Subagent" {
			agent.Name = agent.Role + " · " + agent.Project
		} else if agent.IsSubagent {
			agent.Name = "Codex Subagent · " + agent.Project
		} else {
			agent.Name = "Codex CLI · " + agent.Project
		}
		for i := range events {
			events[i].AgentName = agent.Name
		}
	} else if agent.IsSubagent && agent.Role != "" {
		agent.Name = agent.Role + " · " + short
		for i := range events {
			events[i].AgentName = agent.Name
		}
	}
	if agent.Workspace != "" {
		agent.GitBranch = DetectGitBranch(agent.Workspace)
	}
	agent.CurrentTool = lastTool
	agent.CurrentAction = lastAction
	if agent.CurrentAction == "" {
		agent.CurrentAction = "Session active"
	}
	agent.TouchedFiles = reverseSlice(touched)
	if turnCompleted && lastEventType != "error" {
		if time.Since(modTime) <= waitingWindow {
			agent.State = model.StateWaiting
		} else {
			agent.State = model.StateIdle
		}
	} else {
		agent.State = inferStateFromRecency(modTime, lastTool, lastEventType)
	}

	if len(events) > maxEventsPerSession {
		events = events[len(events)-maxEventsPerSession:]
	}
	return agent, events, true
}

// --- Gemini CLI parser ---

type geminiChatFile struct {
	SessionID   string    `json:"sessionId"`
	ProjectHash string    `json:"projectHash"`
	Workspace   string    `json:"workspace"`
	CWD         string    `json:"cwd"`
	StartTime   time.Time `json:"startTime"`
	LastUpdated time.Time `json:"lastUpdated"`
	Messages    []struct {
		ID        string    `json:"id"`
		Timestamp time.Time `json:"timestamp"`
		Type      string    `json:"type"`
		Model     string    `json:"model"`
		Content   json.RawMessage `json:"content"`
		Tokens    *struct {
			Input    int64 `json:"input"`
			Output   int64 `json:"output"`
			Cached   int64 `json:"cached"`
			Thoughts int64 `json:"thoughts"`
			Tool     int64 `json:"tool"`
		} `json:"tokens"`
		ToolCalls []struct {
			ID     string                 `json:"id"`
			Name   string                 `json:"name"`
			Args   map[string]interface{} `json:"args"`
			Status string                 `json:"status"`
		} `json:"toolCalls"`
	} `json:"messages"`
}

func (l *LogCollector) scanGeminiDir(tmpDir string, visited map[string]struct{}) ([]model.Agent, []model.ActivityEvent) {
	if _, err := os.Stat(tmpDir); err != nil {
		return nil, nil
	}
	var files []datedFile
	_ = filepath.WalkDir(tmpDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
			return nil
		}
		slashPath := filepath.ToSlash(path)
		if !strings.Contains(slashPath, "/chats/") && !strings.HasPrefix(d.Name(), "session-") {
			return nil
		}
		info, statErr := d.Info()
		if statErr != nil || time.Since(info.ModTime()) > maxSessionAge {
			return nil
		}
		files = append(files, datedFile{path: path, info: info})
		return nil
	})

	sort.Slice(files, func(i, j int) bool {
		return files[i].info.ModTime().After(files[j].info.ModTime())
	})
	if len(files) > 24 {
		files = files[:24]
	}

	var agents []model.Agent
	var events []model.ActivityEvent
	for _, f := range files {
		if !l.shouldParse(f.path, f.info, visited) {
			continue
		}
		agent, evs, ok := ParseGeminiTranscript(f.path, f.info.ModTime())
		if ok {
			agents = append(agents, agent)
			events = append(events, evs...)
		}
	}
	return agents, events
}

// ParseGeminiTranscript parses a Gemini CLI session/chat JSON file.
func ParseGeminiTranscript(path string, modTime time.Time) (model.Agent, []model.ActivityEvent, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return model.Agent{}, nil, false
	}

	base := strings.TrimSuffix(filepath.Base(path), ".json")
	short := base
	if len(short) > 12 {
		short = short[len(short)-8:]
	}
	agentID := "gemini-" + short

	agent := model.Agent{
		ID:             agentID,
		Name:           "Gemini CLI · " + short,
		Kind:           model.KindGemini,
		State:          inferStateFromRecency(modTime, "", "thinking"),
		CurrentAction:  "Gemini CLI session",
		Source:         "transcript",
		SessionID:      base,
		TranscriptPath: path,
		ToolCounts:     make(map[string]int),
		StartedAt:      modTime,
		LastActivityAt: modTime,
	}

	var chat geminiChatFile
	if err := json.Unmarshal(data, &chat); err != nil {
		return agent, nil, true
	}

	if chat.SessionID != "" {
		agent.SessionID = chat.SessionID
	}
	if !chat.StartTime.IsZero() {
		agent.StartedAt = chat.StartTime
	}
	if !chat.LastUpdated.IsZero() && chat.LastUpdated.After(agent.LastActivityAt) {
		agent.LastActivityAt = chat.LastUpdated
	}

	workspace := chat.Workspace
	if workspace == "" {
		workspace = chat.CWD
	}
	if workspace == "" {
		// Check for .project_root in ~/.gemini/tmp/<project_hash>/.project_root
		projectDir := filepath.Dir(path)
		if filepath.Base(projectDir) == "chats" {
			projectDir = filepath.Dir(projectDir)
		}
		if rootBytes, readErr := os.ReadFile(filepath.Join(projectDir, ".project_root")); readErr == nil {
			if candidate := strings.TrimSpace(string(rootBytes)); candidate != "" {
				workspace = candidate
			}
		}
	}

	var events []model.ActivityEvent
	var lastEventType, lastTool, lastAction string
	touchedMap := make(map[string]struct{})
	var touched []string
	var fallbackWorkspace string

	for msgIdx, msg := range chat.Messages {
		ts := msg.Timestamp
		if ts.IsZero() {
			ts = modTime
		}
		if agent.StartedAt.IsZero() || ts.Before(agent.StartedAt) {
			agent.StartedAt = ts
		}
		if ts.After(agent.LastActivityAt) {
			agent.LastActivityAt = ts
		}
		if msg.Model != "" {
			agent.Model = prettifyModel(msg.Model)
		}
		if msg.Tokens != nil {
			agent.Tokens.Input += msg.Tokens.Input
			agent.Tokens.Output += msg.Tokens.Output + msg.Tokens.Thoughts + msg.Tokens.Tool
			agent.Tokens.CacheRead += msg.Tokens.Cached
		}

		if len(msg.ToolCalls) > 0 {
			for tcIdx, tc := range msg.ToolCalls {
				if tc.Name == "" {
					continue
				}
				agent.ToolCounts[tc.Name]++
				evType := store.ClassifyToolEvent(tc.Name)
				if strings.EqualFold(tc.Status, "error") {
					evType = "error"
				}
				filePath := extractArgPath(tc.Args)
				if filePath != "" {
					if _, seen := touchedMap[filePath]; !seen {
						touchedMap[filePath] = struct{}{}
						touched = append(touched, filePath)
					}
					if isInternalAgentPath(filePath) {
						if fallbackWorkspace == "" {
							fallbackWorkspace = inferWorkspaceFromPath(filePath)
						}
					} else if workspace == "" {
						workspace = inferWorkspaceFromPath(filePath)
					}
					agent.CurrentFile = filePath
				}
				summary := summarizeToolCall(tc.Name, tc.Args, filePath)
				lastEventType = evType
				lastTool = tc.Name
				lastAction = summary
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-m%d-t%d", agentID, msgIdx, tcIdx),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindGemini,
					Timestamp: ts,
					Type:      evType,
					Tool:      tc.Name,
					Summary:   summary,
					FilePath:  filePath,
					Source:    "transcript",
				})
			}
		} else if msg.Type == "error" {
			errMsg := extractRawContentText(msg.Content)
			if errMsg == "" {
				errMsg = "Gemini CLI error"
			}
			errMsg = truncateStr(errMsg, 76)
			lastEventType = "error"
			lastAction = errMsg
			events = append(events, model.ActivityEvent{
				ID:        fmt.Sprintf("%s-m%d-err", agentID, msgIdx),
				AgentID:   agentID,
				AgentName: agent.Name,
				AgentKind: model.KindGemini,
				Timestamp: ts,
				Type:      "error",
				Summary:   errMsg,
				Source:    "transcript",
			})
		} else if msg.Type == "gemini" {
			txt := extractRawContentText(msg.Content)
			if txt != "" {
				lastEventType = "message"
				lastAction = truncateStr(txt, 76)
				events = append(events, model.ActivityEvent{
					ID:        fmt.Sprintf("%s-m%d-msg", agentID, msgIdx),
					AgentID:   agentID,
					AgentName: agent.Name,
					AgentKind: model.KindGemini,
					Timestamp: ts,
					Type:      "message",
					Summary:   lastAction,
					Source:    "transcript",
				})
			}
		}
	}

	if workspace == "" {
		workspace = fallbackWorkspace
	}
	if workspace != "" {
		agent.Workspace = workspace
		agent.Project = filepath.Base(workspace)
		agent.GitBranch = DetectGitBranch(workspace)
		agent.Name = "Gemini CLI · " + agent.Project
		for i := range events {
			events[i].AgentName = agent.Name
		}
	}
	agent.CurrentTool = lastTool
	if lastAction != "" {
		agent.CurrentAction = lastAction
	}
	agent.TouchedFiles = reverseSlice(touched)
	agent.State = inferStateFromRecency(modTime, lastTool, lastEventType)

	if len(events) > maxEventsPerSession {
		events = events[len(events)-maxEventsPerSession:]
	}
	return agent, events, true
}

// --- Helpers ---

func shortID(s string, maxLen int) string {
	if maxLen <= 0 || len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}

func resolveParentNames(agents []model.Agent) {
	byID := make(map[string]string, len(agents))
	for _, a := range agents {
		byID[a.ID] = a.Name
	}
	for i := range agents {
		if agents[i].ParentID != "" && agents[i].ParentName == "" {
			if pn, ok := byID[agents[i].ParentID]; ok {
				agents[i].ParentName = pn
			}
		}
	}
}

func extractApplyPatchPaths(input string) []string {
	var paths []string
	seen := make(map[string]struct{})
	prefixes := []string{
		"*** Update File: ",
		"*** Add File: ",
		"*** Delete File: ",
		"*** Move to: ",
	}
	for _, line := range strings.Split(input, "\n") {
		line = strings.TrimSpace(line)
		for _, pfx := range prefixes {
			if strings.HasPrefix(line, pfx) {
				fp := strings.TrimSpace(strings.TrimPrefix(line, pfx))
				if fp != "" {
					if _, ok := seen[fp]; !ok {
						seen[fp] = struct{}{}
						paths = append(paths, fp)
					}
				}
				break
			}
		}
	}
	return paths
}

func detectCodexOutputError(payload map[string]interface{}) (string, *int, bool) {
	var exitCode *int
	if meta, ok := payload["metadata"].(map[string]interface{}); ok {
		if ec, ok := meta["exit_code"].(float64); ok {
			v := int(ec)
			exitCode = &v
			if v != 0 {
				return fmt.Sprintf("Command failed (exit %d)", v), exitCode, true
			}
		}
	}
	if isErr, ok := payload["is_error"].(bool); ok && isErr {
		return "Tool execution error", exitCode, true
	}
	if st, ok := payload["status"].(string); ok && (strings.EqualFold(st, "error") || strings.EqualFold(st, "failed")) {
		return "Tool execution failed", exitCode, true
	}
	if errVal, ok := payload["error"].(string); ok && strings.TrimSpace(errVal) != "" {
		return truncateStr(errVal, 76), exitCode, true
	}
	if outStr, ok := payload["output"].(string); ok {
		trimmed := strings.TrimSpace(outStr)
		if strings.HasPrefix(trimmed, "Exit code: ") && !strings.HasPrefix(trimmed, "Exit code: 0") {
			firstLine := strings.SplitN(trimmed, "\n", 2)[0]
			return truncateStr(firstLine, 76), exitCode, true
		}
		if strings.HasPrefix(trimmed, "apply_patch verification failed") ||
			strings.HasPrefix(trimmed, "Command failed") ||
			strings.HasPrefix(trimmed, "Error:") {
			firstLine := strings.SplitN(trimmed, "\n", 2)[0]
			return truncateStr(firstLine, 76), exitCode, true
		}
	}
	return "", nil, false
}

func extractRawContentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &parts); err == nil {
		for _, p := range parts {
			if strings.TrimSpace(p.Text) != "" {
				return strings.TrimSpace(p.Text)
			}
		}
	}
	return ""
}

func isInternalAgentPath(p string) bool {
	if p == "" {
		return true
	}
	s := filepath.ToSlash(p)
	for _, marker := range []string{
		"/.gemini/antigravity-cli/",
		"/brain/",
		"/scratch/",
		"/builtin/",
		"/tmp/",
		"/.claude/",
		"/.codex/",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

func inferStateFromRecency(modTime time.Time, lastTool, lastEventType string) model.AgentState {
	age := time.Since(modTime)
	switch {
	case age <= activeWindow:
		return store.StateFromToolAndType(lastTool, lastEventType)
	case age <= waitingWindow:
		return model.StateWaiting
	default:
		return model.StateIdle
	}
}

func extractArgPath(args map[string]interface{}) string {
	if args == nil {
		return ""
	}
	for _, key := range []string{"file_path", "path", "Path", "TargetFile", "AbsolutePath", "SearchPath", "filename", "workdir"} {
		if raw, ok := args[key].(string); ok {
			cleaned := strings.Trim(strings.TrimSpace(raw), "\"'")
			if cleaned != "" {
				return cleaned
			}
		}
	}
	return ""
}

func summarizeToolCall(tool string, args map[string]interface{}, filePath string) string {
	if args != nil {
		for _, k := range []string{"toolSummary", "description", "Description"} {
			if s, ok := args[k].(string); ok {
				cleaned := strings.Trim(strings.TrimSpace(s), "\"'")
				if cleaned != "" {
					return truncateStr(cleaned, 76)
				}
			}
		}
		for _, k := range []string{"CommandLine", "command", "cmd"} {
			if s, ok := args[k].(string); ok {
				cleaned := strings.Trim(strings.TrimSpace(s), "\"'")
				if cleaned != "" {
					return fmt.Sprintf("%s: %s", tool, truncateStr(cleaned, 60))
				}
			}
		}
	}
	if filePath != "" {
		return fmt.Sprintf("%s · %s", tool, filepath.Base(filePath))
	}
	return fmt.Sprintf("Called %s", tool)
}

var projectPathRe = regexp.MustCompile(`^(/home/[^/]+/(?:projects|code|src|work|dev|repos)/[^/]+|/Users/[^/]+/(?:projects|code|src|work|dev|repos)/[^/]+)`)

var workspaceRootMarkers = []string{".git", "go.mod", "package.json", "Cargo.toml", "pyproject.toml"}

func inferWorkspaceFromPath(p string) string {
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	cur := clean
	if info, err := os.Stat(clean); err != nil || !info.IsDir() {
		cur = filepath.Dir(clean)
	}
	for i := 0; i < 6; i++ {
		if cur == "" || cur == "." || cur == "/" {
			break
		}
		for _, marker := range workspaceRootMarkers {
			if _, err := os.Stat(filepath.Join(cur, marker)); err == nil {
				return cur
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	if m := projectPathRe.FindString(p); m != "" {
		return m
	}
	dir := filepath.Dir(p)
	if dir != "." && dir != "/" {
		return dir
	}
	return ""
}

func prettifyModel(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "models/")
	if len(s) > 36 {
		return s[:36]
	}
	return s
}

func truncateStr(s string, max int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if len(runes) <= max || max < 2 {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func reverseSlice(in []string) []string {
	out := make([]string, len(in))
	for i := range in {
		out[i] = in[len(in)-1-i]
	}
	return out
}
