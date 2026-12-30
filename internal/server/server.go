package server

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/automation"
	"github.com/MahmoudHH1/agents-view/internal/collector"
	"github.com/MahmoudHH1/agents-view/internal/control"
	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/otlp"
	"github.com/MahmoudHH1/agents-view/internal/playbooks"
	"github.com/MahmoudHH1/agents-view/internal/spawner"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

const (
	maxHookBodyBytes    = 1 << 20   // 1 MB
	maxOTLPBodyBytes    = 2 << 20   // 2 MB
	maxRelayBodyBytes   = 4 << 20   // 4 MB
	maxControlBodyBytes = 64 << 10  // 64 KB
	maxSpawnBodyBytes   = 256 << 10 // 256 KB
)

// Server serves the embedded Agents View dashboard and real-time telemetry API.
type Server struct {
	store         *store.Store
	demo          *collector.DemoEngine
	approvals     *control.ApprovalBroker
	spawner       *spawner.Manager
	playbooks     *playbooks.Manager
	automation    *automation.Engine
	webFS         fs.FS
	mux           *http.ServeMux
	addr          string
	etags         map[string]string
	shareMu       sync.RWMutex
	shareToken    string
	forceReadOnly bool
	autoStop      chan struct{}
	autoDone      chan struct{}
	shutdownOnce  sync.Once
}

// New constructs a configured HTTP Server.
func New(st *store.Store, demo *collector.DemoEngine, webAssets fs.FS, addr string) *Server {
	sp := spawner.NewManager(st)
	s := &Server{
		store:      st,
		demo:       demo,
		spawner:    sp,
		playbooks:  playbooks.NewManager(sp),
		automation: automation.NewEngine(),
		webFS:      webAssets,
		mux:        http.NewServeMux(),
		addr:       addr,
		etags:      buildAssetETags(webAssets),
		autoStop:   make(chan struct{}),
		autoDone:   make(chan struct{}),
	}
	s.approvals = control.NewApprovalBroker(func(items []control.ApprovalItem) {
		list := make([]model.PendingApproval, 0, len(items))
		for _, it := range items {
			list = append(list, model.PendingApproval{
				ID:        it.ID,
				AgentID:   it.AgentID,
				AgentName: it.AgentName,
				Tool:      it.Tool,
				Summary:   it.Summary,
				Detail:    it.Detail,
				CreatedAt: it.CreatedAt,
				ExpiresAt: it.ExpiresAt,
			})
		}
		s.store.SetPendingApprovals(list)
	})
	s.registerRoutes()
	go s.runAutomationLoop()
	return s
}

// SetShareConfig configures read-only sharing and optional share-token protection.
func (s *Server) SetShareConfig(token string, readOnly bool) {
	s.shareMu.Lock()
	s.shareToken = strings.TrimSpace(token)
	s.forceReadOnly = readOnly
	s.shareMu.Unlock()
}

// SetRulesFile configures persistent JSON storage for event automation rules.
func (s *Server) SetRulesFile(path string) error {
	if s.automation == nil {
		return nil
	}
	return s.automation.SetFile(path)
}

func (s *Server) runAutomationLoop() {
	defer close(s.autoDone)
	if s.store == nil || s.automation == nil {
		return
	}
	sub := s.store.Subscribe()
	defer s.store.Unsubscribe(sub)

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	const minEvalGap = 250 * time.Millisecond
	lastEval := time.Time{}

	evalNow := func() {
		s.automation.Evaluate(s.store.Snapshot())
		lastEval = time.Now()
	}

	for {
		select {
		case <-s.autoStop:
			return
		case _, ok := <-sub:
			if !ok {
				return
			}
			// Drain queued notifications.
		drain:
			for {
				select {
				case _, ok2 := <-sub:
					if !ok2 {
						return
					}
				default:
					break drain
				}
			}
			if time.Since(lastEval) >= minEvalGap {
				evalNow()
			}
		case <-ticker.C:
			evalNow()
		}
	}
}

func buildAssetETags(webAssets fs.FS) map[string]string {
	etags := make(map[string]string)
	if webAssets == nil {
		return etags
	}
	_ = fs.WalkDir(webAssets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		data, readErr := fs.ReadFile(webAssets, p)
		if readErr != nil {
			return nil
		}
		sum := sha256.Sum256(data)
		etag := fmt.Sprintf(`"%x"`, sum)
		urlPath := "/" + strings.TrimPrefix(filepath.ToSlash(p), "/")
		etags[urlPath] = etag
		if urlPath == "/index.html" {
			etags["/"] = etag
		}
		return nil
	})
	return etags
}

// Handler returns the root http.Handler (useful for testing).
func (s *Server) Handler() http.Handler {
	return withAPICacheAndCORS(s.withShareGuard(s.mux))
}

// Shutdown gracefully stops managed child processes, playbooks, and automation loops.
func (s *Server) Shutdown() {
	s.shutdownOnce.Do(func() {
		if s.autoStop != nil {
			close(s.autoStop)
			if s.autoDone != nil {
				<-s.autoDone
			}
		}
		if s.playbooks != nil {
			s.playbooks.Shutdown()
		}
		if s.spawner != nil {
			s.spawner.Shutdown()
		}
	})
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("/api/health", s.handleHealth)
	s.mux.HandleFunc("/api/snapshot", s.handleSnapshot)
	s.mux.HandleFunc("/api/agents", s.handleAgents)
	s.mux.HandleFunc("/api/agents/", s.handleAgentByID)
	s.mux.HandleFunc("/api/events", s.handleEvents)
	s.mux.HandleFunc("/api/hooks/claude", s.handleClaudeHook)
	s.mux.HandleFunc("/api/stream", s.handleStream)
	s.mux.HandleFunc("/api/demo", s.handleDemo)
	s.mux.HandleFunc("/api/prune-idle", s.handlePruneIdle)
	s.mux.HandleFunc("/api/relay", s.handleRelay)
	s.mux.HandleFunc("/api/diff", s.handleDiff)
	s.mux.HandleFunc("/api/open-file", s.handleOpenFile)
	s.mux.HandleFunc("/api/worktrees", s.handleWorktrees)
	s.mux.HandleFunc("/api/history", s.handleHistory)
	s.mux.HandleFunc("/api/history/", s.handleHistoryFrame)
	s.mux.HandleFunc("/api/guardrails", s.handleGuardrails)
	s.mux.HandleFunc("/api/analytics", s.handleAnalytics)
	s.mux.HandleFunc("/api/spend-digest", s.handleSpendDigest)
	s.mux.HandleFunc("/api/approvals", s.handleApprovals)
	s.mux.HandleFunc("/api/approvals/request", s.handleApprovalRequest)
	s.mux.HandleFunc("/api/approvals/", s.handleApprovalResolve)
	s.mux.HandleFunc("/api/runs", s.handleRuns)
	s.mux.HandleFunc("/api/runs/", s.handleRunByID)
	s.mux.HandleFunc("/api/spawn", s.handleSpawn)
	s.mux.HandleFunc("/api/playbooks", s.handlePlaybooks)
	s.mux.HandleFunc("/api/playbooks/launch", s.handlePlaybooksLaunch)
	s.mux.HandleFunc("/api/playbooks/runs", s.handlePlaybookRuns)
	s.mux.HandleFunc("/api/playbooks/runs/", s.handlePlaybookRunByID)
	s.mux.HandleFunc("/api/automation/rules", s.handleAutomationRules)
	s.mux.HandleFunc("/api/automation/rules/", s.handleAutomationRuleByID)
	s.mux.HandleFunc("/api/automation/events", s.handleAutomationEvents)
	s.mux.HandleFunc("/v1/traces", s.handleOTLPTraces)

	if s.webFS != nil {
		fileServer := http.FileServer(http.FS(s.webFS))
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/v1/") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-cache, must-revalidate")
			if etag, ok := s.etags[r.URL.Path]; ok {
				w.Header().Set("ETag", etag)
				if etagMatches(r.Header.Get("If-None-Match"), etag) {
					w.WriteHeader(http.StatusNotModified)
					return
				}
			}
			fileServer.ServeHTTP(w, r)
		})
	}
}

func (s *Server) demoScale() int {
	if s.demo != nil {
		return s.demo.Scale()
	}
	return 0
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.shareMu.RLock()
	shareEnabled := s.shareToken != "" || s.forceReadOnly
	s.shareMu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":        "ok",
		"demo_mode":     s.store.DemoMode(),
		"demo_scale":    s.demoScale(),
		"read_only":     s.isReadOnlyRequest(r),
		"share_enabled": shareEnabled,
		"timestamp":     time.Now().UTC(),
	})
}

func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		snap := automation.RedactSnapshot(s.store.Snapshot())
		snap.ReadOnly = true
		writeJSON(w, http.StatusOK, snap)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(s.store.SnapshotJSON())
	_, _ = w.Write([]byte("\n"))
}

func (s *Server) handleAgents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	snap := s.store.Snapshot()
	if s.isReadOnlyRequest(r) {
		snap = automation.RedactSnapshot(snap)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"agents": snap.Agents,
		"stats":  snap.Stats,
	})
}

func (s *Server) handleAgentByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/agents/"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}

	if parts := strings.SplitN(rest, "/", 2); len(parts) == 2 {
		id, action := parts[0], parts[1]
		if id == "" {
			http.NotFound(w, r)
			return
		}
		switch action {
		case "focus":
			s.handleAgentFocus(w, r, id)
		case "stop":
			s.handleAgentStop(w, r, id)
		case "nudge":
			s.handleAgentNudge(w, r, id)
		case "transcript":
			s.handleAgentTranscript(w, r, id)
		default:
			http.NotFound(w, r)
		}
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := rest
	snap := s.store.Snapshot()
	if s.isReadOnlyRequest(r) {
		snap = automation.RedactSnapshot(snap)
	}
	var agent model.Agent
	found := false
	for _, ag := range snap.Agents {
		if ag.ID == id {
			agent = ag
			found = true
			break
		}
	}
	if !found {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	var agentEvents []model.ActivityEvent
	for _, ev := range snap.Events {
		if ev.AgentID == id {
			agentEvents = append(agentEvents, ev)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"agent":  agent,
		"events": agentEvents,
	})
}

func (s *Server) handleAgentFocus(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agent, ok := s.store.GetAgent(id)
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	res := control.FocusAgentTerminal(agent.PID, agent.Workspace)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAgentStop(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agent, ok := s.store.GetAgent(id)
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	if agent.Demo {
		s.store.MarkAgentStopped(id)
		writeJSON(w, http.StatusOK, control.ActionResult{
			OK:      true,
			Method:  "demo",
			Message: "Stopped simulated agent",
		})
		return
	}
	res := control.StopAgentProcess(agent.PID)
	if res.OK {
		s.store.MarkAgentStopped(id)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAgentNudge(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	agent, ok := s.store.GetAgent(id)
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	body, okRead := readLimitedBody(w, r, maxControlBodyBytes)
	if !okRead {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	if agent.Demo {
		text := strings.TrimSpace(req.Text)
		if text == "" {
			writeJSON(w, http.StatusOK, control.ActionResult{
				OK:      false,
				Method:  "demo",
				Message: "Nudge text must not be empty.",
			})
			return
		}
		s.store.IngestHook(model.HookEvent{
			AgentID:    agent.ID,
			AgentName:  agent.Name,
			AgentKind:  agent.Kind,
			State:      model.StateCoding,
			Model:      agent.Model,
			Workspace:  agent.Workspace,
			Project:    agent.Project,
			GitBranch:  agent.GitBranch,
			Node:       agent.Node,
			Type:       "status",
			Summary:    "Operator reply: " + text,
			IsSubagent: agent.IsSubagent,
			ParentID:   agent.ParentID,
			ParentName: agent.ParentName,
			Role:       agent.Role,
		})
		writeJSON(w, http.StatusOK, control.ActionResult{
			OK:      true,
			Method:  "demo",
			Message: "Sent reply to simulated agent",
		})
		return
	}
	res := control.NudgeAgentTerminal(agent.PID, agent.Workspace, req.Text)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAgentTranscript(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "read-only share session"})
		return
	}
	agent, ok := s.store.GetAgent(id)
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}

	limit := 40
	if rawLimit := strings.TrimSpace(r.URL.Query().Get("limit")); rawLimit != "" {
		if parsed, err := strconv.Atoi(rawLimit); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	if limit > 100 {
		limit = 100
	}

	if strings.TrimSpace(agent.TranscriptPath) != "" {
		entries, err := collector.TailTranscript(agent.TranscriptPath, agent.Kind, limit)
		if err == nil {
			if entries == nil {
				entries = []model.TranscriptEntry{}
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"agent_id": id,
				"entries":  entries,
				"source":   "transcript",
			})
			return
		}
		fallback := synthesizeTranscriptFromEvents(agent, s.store.Snapshot().Events, limit)
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"agent_id": id,
			"entries":  fallback,
			"source":   "events",
			"error":    err.Error(),
		})
		return
	}

	entries := synthesizeTranscriptFromEvents(agent, s.store.Snapshot().Events, limit)
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"agent_id": id,
		"entries":  entries,
		"source":   "events",
	})
}

func synthesizeTranscriptFromEvents(agent model.Agent, events []model.ActivityEvent, limit int) []model.TranscriptEntry {
	if limit <= 0 {
		limit = 40
	}
	matched := make([]model.ActivityEvent, 0, limit)
	for _, ev := range events {
		if ev.AgentID == agent.ID {
			matched = append(matched, ev)
			if len(matched) >= limit {
				break
			}
		}
	}

	entries := make([]model.TranscriptEntry, 0, len(matched))
	for i := len(matched) - 1; i >= 0; i-- {
		ev := matched[i]
		role := "assistant"
		title := strings.TrimSpace(ev.Summary)
		switch {
		case ev.Type == "error" || (ev.ExitCode != nil && *ev.ExitCode != 0):
			role = "error"
			if title == "" {
				title = "Error"
			}
		case ev.Type == "thinking":
			role = "thinking"
			if title == "" {
				title = "Thinking"
			}
		case ev.Type == "tool_call" || ev.Type == "command" || ev.Type == "file_edit" || ev.Type == "file_read" || ev.Tool != "":
			role = "tool"
			if title == "" && ev.Tool != "" {
				title = ev.Tool
			}
		case strings.HasPrefix(ev.Summary, "Operator reply:"):
			role = "user"
		case ev.Type == "status":
			role = "output"
		}

		content := strings.TrimSpace(ev.Detail)
		if content == "" {
			if ev.FilePath != "" && ev.Summary != "" && !strings.Contains(ev.Summary, ev.FilePath) {
				content = ev.Summary + "\n" + ev.FilePath
			} else if ev.Summary != "" {
				content = ev.Summary
			} else if ev.FilePath != "" {
				content = ev.FilePath
			} else if ev.Tool != "" {
				content = ev.Tool
			} else {
				content = "Activity update"
			}
		} else if ev.FilePath != "" && !strings.Contains(content, ev.FilePath) {
			content = ev.FilePath + "\n" + content
		}

		entries = append(entries, model.TranscriptEntry{
			Timestamp: ev.Timestamp,
			Role:      role,
			Tool:      ev.Tool,
			Title:     title,
			Content:   content,
			ExitCode:  ev.ExitCode,
		})
	}

	if len(entries) == 0 && strings.TrimSpace(agent.CurrentAction) != "" {
		entries = append(entries, model.TranscriptEntry{
			Timestamp: agent.LastActivityAt,
			Role:      "assistant",
			Tool:      agent.CurrentTool,
			Title:     agent.CurrentTool,
			Content:   strings.TrimSpace(agent.CurrentAction),
		})
	}
	return entries
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		snap := s.store.Snapshot()
		if s.isReadOnlyRequest(r) {
			snap = automation.RedactSnapshot(snap)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"events": snap.Events,
		})
	case http.MethodPost:
		s.ingestHookRequest(w, r, "")
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleClaudeHook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.ingestHookRequest(w, r, model.KindClaude)
}

func (s *Server) ingestHookRequest(w http.ResponseWriter, r *http.Request, defaultKind model.AgentKind) {
	r.Body = http.MaxBytesReader(w, r.Body, maxHookBodyBytes)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return
	}
	var hook model.HookEvent
	if err := json.Unmarshal(body, &hook); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	if hook.AgentKind == "" && defaultKind != "" {
		hook.AgentKind = defaultKind
	}
	ev := s.store.IngestHook(hook)
	resp := map[string]interface{}{
		"accepted": true,
		"event":    ev,
	}
	if ev.FilePath != "" {
		if conflict := s.store.CheckFileConflict(ev.AgentID, ev.FilePath); conflict != nil {
			resp["conflict_warning"] = conflict
		}
	}
	writeJSON(w, http.StatusAccepted, resp)
}

func (s *Server) handleOTLPTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxOTLPBodyBytes)
	if !ok {
		return
	}
	res, err := otlp.IngestHTTPJSON(body, s.store)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"accepted_spans": res.AcceptedSpans,
		"dropped_spans":  res.DroppedSpans,
	})
}

func (s *Server) handleRelay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxRelayBodyBytes)
	if !ok {
		return
	}
	var req struct {
		Node   string                `json:"node"`
		Agents []model.Agent         `json:"agents"`
		Events []model.ActivityEvent `json:"events"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	req.Node = strings.TrimSpace(req.Node)
	if req.Node == "" {
		req.Node = "remote"
	}
	s.store.IngestRelay(req.Node, req.Agents, req.Events)
	writeJSON(w, http.StatusAccepted, map[string]interface{}{
		"ok":     true,
		"node":   req.Node,
		"agents": len(req.Agents),
		"events": len(req.Events),
	})
}

func (s *Server) handleDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "read-only share session"})
		return
	}
	file := strings.TrimSpace(r.URL.Query().Get("file"))
	if file == "" {
		http.Error(w, "file query parameter is required", http.StatusBadRequest)
		return
	}
	workspace := strings.TrimSpace(r.URL.Query().Get("workspace"))
	if workspace == "" {
		if agentID := strings.TrimSpace(r.URL.Query().Get("agent_id")); agentID != "" {
			if agent, ok := s.store.GetAgent(agentID); ok {
				workspace = agent.Workspace
			}
		}
	}
	diffRes, err := control.GetFileDiff(workspace, file)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, diffRes)
}

func (s *Server) handleOpenFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxControlBodyBytes)
	if !ok {
		return
	}
	var req struct {
		AgentID   string `json:"agent_id"`
		Workspace string `json:"workspace"`
		File      string `json:"file"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	workspace := strings.TrimSpace(req.Workspace)
	if workspace == "" {
		if agentID := strings.TrimSpace(req.AgentID); agentID != "" {
			if agent, ok := s.store.GetAgent(agentID); ok {
				workspace = agent.Workspace
			}
		}
	}
	res := control.OpenFileInEditor(workspace, req.File)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleWorktrees(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	workspace := strings.TrimSpace(r.URL.Query().Get("workspace"))
	if workspace == "" {
		if agentID := strings.TrimSpace(r.URL.Query().Get("agent_id")); agentID != "" {
			if agent, ok := s.store.GetAgent(agentID); ok {
				workspace = agent.Workspace
			}
		}
	}
	list, err := control.ListWorktrees(workspace)
	if list == nil {
		list = []control.WorktreeInfo{}
	}
	resp := map[string]interface{}{
		"worktrees": list,
	}
	if err != nil {
		resp["error"] = err.Error()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		frames := s.store.HistorySummaries()
		if frames == nil {
			frames = []model.HistoryFrameSummary{}
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"frames": frames,
		})
	case http.MethodDelete:
		s.store.ClearHistory()
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok": true,
		})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleHistoryFrame(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	rawIdx := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/history/"), "/")
	idx, err := strconv.Atoi(rawIdx)
	if err != nil || idx < 0 {
		http.Error(w, "invalid history index", http.StatusBadRequest)
		return
	}
	frame, ok := s.store.HistoryFrame(idx)
	if !ok {
		http.Error(w, "history frame not found", http.StatusNotFound)
		return
	}
	if s.isReadOnlyRequest(r) {
		frame.Snapshot = automation.RedactSnapshot(frame.Snapshot)
		frame.Snapshot.ReadOnly = true
	}
	writeJSON(w, http.StatusOK, frame)
}

func (s *Server) handleGuardrails(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, s.store.GetGuardrails())
	case http.MethodPost:
		body, ok := readLimitedBody(w, r, maxControlBodyBytes)
		if !ok {
			return
		}
		var cfg model.GuardrailConfig
		if err := json.Unmarshal(body, &cfg); err != nil {
			http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
			return
		}
		applied := s.store.SetGuardrails(cfg)
		writeJSON(w, http.StatusOK, applied)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAnalytics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.store.Snapshot().Analytics)
}

func (s *Server) handleSpendDigest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, s.store.SpendDigest())
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"approvals": []control.ApprovalItem{},
		})
		return
	}
	pending := s.approvals.Pending()
	if pending == nil {
		pending = []control.ApprovalItem{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"approvals": pending,
	})
}

func (s *Server) handleApprovalRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxHookBodyBytes)
	if !ok {
		return
	}

	var req struct {
		ID            string                 `json:"id"`
		AgentID       string                 `json:"agent_id"`
		AgentName     string                 `json:"agent_name"`
		Tool          string                 `json:"tool"`
		Summary       string                 `json:"summary"`
		Detail        string                 `json:"detail"`
		TimeoutSec    int                    `json:"timeout_sec"`
		SessionID     string                 `json:"session_id"`
		HookEventName string                 `json:"hook_event_name"`
		ToolName      string                 `json:"tool_name"`
		ToolInput     map[string]interface{} `json:"tool_input"`
		CWD           string                 `json:"cwd"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}

	tool := strings.TrimSpace(req.Tool)
	if tool == "" {
		tool = strings.TrimSpace(req.ToolName)
	}
	if tool == "" {
		tool = "Tool"
	}

	agentID := strings.TrimSpace(req.AgentID)
	agentName := strings.TrimSpace(req.AgentName)
	sessionID := strings.TrimSpace(req.SessionID)

	if agentID == "" && sessionID != "" {
		snap := s.store.Snapshot()
		for _, a := range snap.Agents {
			if a.SessionID == sessionID && !a.IsSubagent {
				agentID = a.ID
				if agentName == "" {
					agentName = a.Name
				}
				break
			}
		}
		if agentID == "" {
			sid := sessionID
			if len(sid) > 10 {
				sid = sid[:10]
			}
			agentID = "claude-" + sid
		}
	} else if agentID != "" && agentName == "" {
		if a, exists := s.store.GetAgent(agentID); exists {
			agentName = a.Name
		}
	}

	if agentName == "" {
		base := "Agent"
		if req.HookEventName != "" || sessionID != "" || req.ToolName != "" {
			base = "Claude Code"
		}
		if cwd := strings.TrimSpace(req.CWD); cwd != "" {
			agentName = fmt.Sprintf("%s · %s", base, filepath.Base(cwd))
		} else {
			agentName = base
		}
	}

	cmdStr, filePath, desc := extractApprovalToolInput(req.ToolInput)

	summary := strings.TrimSpace(req.Summary)
	if summary == "" {
		switch {
		case cmdStr != "":
			summary = fmt.Sprintf("%s: %s", tool, truncateApprovalText(cmdStr, 80))
		case filePath != "":
			summary = fmt.Sprintf("%s %s", tool, filepath.Base(filePath))
		case desc != "":
			summary = fmt.Sprintf("%s: %s", tool, truncateApprovalText(desc, 80))
		default:
			summary = fmt.Sprintf("Approve %s", tool)
		}
	}

	detail := strings.TrimSpace(req.Detail)
	if detail == "" {
		switch {
		case cmdStr != "":
			detail = cmdStr
			if cwd := strings.TrimSpace(req.CWD); cwd != "" {
				detail += "\ncwd: " + cwd
			}
		case filePath != "":
			detail = filePath
			if cwd := strings.TrimSpace(req.CWD); cwd != "" {
				detail += "\ncwd: " + cwd
			}
		case len(req.ToolInput) > 0:
			if raw, err := json.MarshalIndent(req.ToolInput, "", "  "); err == nil {
				detail = truncateApprovalText(string(raw), 1200)
			}
		}
	}

	timeout := 85 * time.Second
	if req.TimeoutSec > 0 {
		timeout = time.Duration(req.TimeoutSec) * time.Second
	}

	item := control.ApprovalItem{
		ID:        strings.TrimSpace(req.ID),
		AgentID:   agentID,
		AgentName: agentName,
		Tool:      tool,
		Summary:   summary,
		Detail:    detail,
	}

	dec := s.approvals.Request(r.Context(), item, timeout)
	if dec.Decision == "timeout" {
		writeJSON(w, http.StatusOK, map[string]interface{}{})
		return
	}

	hookDecision := map[string]interface{}{
		"behavior": dec.Decision,
	}
	if dec.Message != "" {
		hookDecision["message"] = dec.Message
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"decision": dec.Decision,
		"hookSpecificOutput": map[string]interface{}{
			"hookEventName": "PermissionRequest",
			"decision":      hookDecision,
		},
	})
}

func (s *Server) handleApprovalResolve(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/approvals/"), "/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	if id == "request" {
		s.handleApprovalRequest(w, r)
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxControlBodyBytes)
	if !ok {
		return
	}
	var req struct {
		Decision string `json:"decision"`
		Message  string `json:"message"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid JSON payload: "+err.Error(), http.StatusBadRequest)
		return
	}
	dec, found := s.approvals.Resolve(id, req.Decision, req.Message)
	if !found {
		http.Error(w, "approval not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, dec)
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"runs": []spawner.ManagedRun{},
		})
		return
	}
	runs := s.spawner.List()
	if runs == nil {
		runs = []spawner.ManagedRun{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"runs": runs,
	})
}

func (s *Server) handleSpawn(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxSpawnBodyBytes)
	if !ok {
		return
	}
	var req spawner.SpawnRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON payload: " + err.Error(),
		})
		return
	}
	run, err := s.spawner.Spawn(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) handleRunByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/runs/"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}

	if parts := strings.SplitN(rest, "/", 2); len(parts) == 2 {
		id, action := parts[0], parts[1]
		if id == "" || strings.Contains(action, "/") {
			http.NotFound(w, r)
			return
		}
		switch action {
		case "output":
			s.handleRunOutput(w, r, id)
		case "input":
			s.handleRunInput(w, r, id)
		case "stop":
			s.handleRunStop(w, r, id)
		case "cleanup":
			s.handleRunCleanup(w, r, id)
		case "merge":
			s.handleRunMerge(w, r, id)
		case "pr":
			s.handleRunPR(w, r, id)
		case "ci":
			s.handleRunCI(w, r, id)
		case "fix-ci":
			s.handleRunFixCI(w, r, id)
		default:
			http.NotFound(w, r)
		}
		return
	}

	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	run, ok := s.spawner.Get(rest)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	writeJSON(w, http.StatusOK, run)
}

func (s *Server) handleRunOutput(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	since := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("since")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed >= 0 {
			since = parsed
		}
	}
	chunk, ok := s.spawner.GetOutput(id, since)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "run not found"})
		return
	}
	writeJSON(w, http.StatusOK, chunk)
}

func (s *Server) handleRunInput(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxControlBodyBytes)
	if !ok {
		return
	}
	var req struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON payload: " + err.Error(),
		})
		return
	}
	if err := s.spawner.SendInput(id, req.Text); err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunStop(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := s.spawner.Stop(id); err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRunCleanup(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxControlBodyBytes)
	if !ok {
		return
	}
	var req struct {
		DeleteBranch bool `json:"delete_branch"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid JSON payload: " + err.Error(),
			})
			return
		}
	}
	res, err := s.spawner.CleanupWorktree(id, req.DeleteBranch)
	if err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRunMerge(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	res, err := s.spawner.MergeWorktree(id)
	if err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRunPR(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxControlBodyBytes)
	if !ok {
		return
	}
	var req struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid JSON payload: " + err.Error(),
			})
			return
		}
	}
	res, err := s.spawner.CreatePR(id, req.Title, req.Body)
	if err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRunCI(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "read-only share session"})
		return
	}
	res, err := s.spawner.CheckPRStatus(id)
	if err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRunFixCI(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxSpawnBodyBytes)
	if !ok {
		return
	}
	var req struct {
		FailureLog string `json:"failure_log"`
	}
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid JSON payload: " + err.Error(),
			})
			return
		}
	}
	run, err := s.spawner.AutoFixCI(id, req.FailureLog)
	if err != nil {
		status := http.StatusBadRequest
		if _, exists := s.spawner.Get(id); !exists {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, run)
}

func (s *Server) handlePlaybooks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	repo := strings.TrimSpace(r.URL.Query().Get("repo"))
	if s.isReadOnlyRequest(r) {
		repo = ""
	}
	templates := s.playbooks.Templates(repo)
	if templates == nil {
		templates = []playbooks.PlaybookTemplate{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"templates": templates,
	})
}

func (s *Server) handlePlaybooksLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, ok := readLimitedBody(w, r, maxSpawnBodyBytes)
	if !ok {
		return
	}
	var req playbooks.LaunchRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "invalid JSON payload: " + err.Error(),
		})
		return
	}
	execState, err := s.playbooks.Launch(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, execState)
}

func (s *Server) handlePlaybookRuns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"executions": []playbooks.PlaybookExecution{},
		})
		return
	}
	execs := s.playbooks.ListExecutions()
	if execs == nil {
		execs = []playbooks.PlaybookExecution{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"executions": execs,
	})
}

func (s *Server) handlePlaybookRunByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/playbooks/runs/"), "/")
	if rest == "" {
		http.NotFound(w, r)
		return
	}
	if parts := strings.SplitN(rest, "/", 2); len(parts) == 2 {
		id, action := parts[0], parts[1]
		if id == "" || action != "cancel" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := s.playbooks.Cancel(id); err != nil {
			status := http.StatusBadRequest
			if _, exists := s.playbooks.GetExecution(id); !exists {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "read-only share session"})
		return
	}
	execState, ok := s.playbooks.GetExecution(rest)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "playbook execution not found"})
		return
	}
	writeJSON(w, http.StatusOK, execState)
}

func (s *Server) handleAutomationRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if s.isReadOnlyRequest(r) {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"rules": []automation.Rule{},
			})
			return
		}
		rules := s.automation.ListRules()
		if rules == nil {
			rules = []automation.Rule{}
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"rules": rules,
		})
	case http.MethodPost:
		body, ok := readLimitedBody(w, r, maxControlBodyBytes)
		if !ok {
			return
		}
		var rule automation.Rule
		if err := json.Unmarshal(body, &rule); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{
				"error": "invalid JSON payload: " + err.Error(),
			})
			return
		}
		saved, err := s.automation.UpsertRule(rule)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, saved)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleAutomationRuleByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/automation/rules/"), "/")
	if id == "" || strings.Contains(id, "/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !s.automation.DeleteRule(id) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "automation rule not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAutomationEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.isReadOnlyRequest(r) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"events": []automation.RuleEvent{},
		})
		return
	}
	events := s.automation.Events()
	if events == nil {
		events = []automation.RuleEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"events": events,
	})
}

func extractApprovalToolInput(input map[string]interface{}) (cmdStr, filePath, desc string) {
	if len(input) == 0 {
		return "", "", ""
	}
	for _, k := range []string{"command", "cmd"} {
		if v, ok := input[k].(string); ok && strings.TrimSpace(v) != "" {
			cmdStr = strings.TrimSpace(v)
			break
		}
	}
	for _, k := range []string{"file_path", "path", "Path", "TargetFile", "filename"} {
		if v, ok := input[k].(string); ok && strings.TrimSpace(v) != "" {
			filePath = strings.TrimSpace(v)
			break
		}
	}
	if v, ok := input["description"].(string); ok && strings.TrimSpace(v) != "" {
		desc = strings.TrimSpace(v)
	}
	return cmdStr, filePath, desc
}

func truncateApprovalText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 || len(s) <= max {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max-1]) + "…"
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return nil, false
		}
		http.Error(w, "failed to read body", http.StatusBadRequest)
		return nil, false
	}
	return body, true
}

func (s *Server) handlePruneIdle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pruned := s.store.PruneIdleSubagents()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"pruned": pruned,
	})
}

func (s *Server) handleDemo(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"demo_mode":  s.store.DemoMode(),
			"demo_scale": s.demoScale(),
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Enabled *bool `json:"enabled"`
		Scale   int   `json:"scale"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)

	target := !s.store.DemoMode()
	if req.Scale > 0 && req.Enabled == nil {
		target = true
	}
	if req.Enabled != nil {
		target = *req.Enabled
	}

	if s.demo != nil {
		if target {
			if req.Scale > 0 {
				s.demo.StartWithScale(req.Scale)
			} else {
				s.demo.Start()
			}
		} else {
			s.demo.Stop()
		}
	} else {
		s.store.SetDemoMode(target)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"demo_mode":  s.store.DemoMode(),
		"demo_scale": s.demoScale(),
	})
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	rc := http.NewResponseController(w)
	sub := s.store.Subscribe()
	defer s.store.Unsubscribe(sub)

	readOnly := s.isReadOnlyRequest(r)
	send := func() error {
		var data []byte
		if readOnly {
			snap := automation.RedactSnapshot(s.store.Snapshot())
			snap.ReadOnly = true
			var err error
			data, err = json.Marshal(snap)
			if err != nil {
				return err
			}
		} else {
			data = s.store.SnapshotJSON()
		}
		_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", data); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	const minInterval = 200 * time.Millisecond

	// Send initial snapshot immediately.
	if err := send(); err != nil {
		return
	}
	lastSent := time.Now()

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	var (
		flushTimer *time.Timer
		flushCh    <-chan time.Time
		pending    bool
	)
	stopFlushTimer := func() {
		if flushTimer != nil {
			if !flushTimer.Stop() {
				select {
				case <-flushTimer.C:
				default:
				}
			}
			flushCh = nil
		}
	}
	defer stopFlushTimer()

	drainSub := func() bool {
		for {
			select {
			case _, ok2 := <-sub:
				if !ok2 {
					return false
				}
			default:
				return true
			}
		}
	}

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-sub:
			if !ok {
				return
			}
			// Drain any newer queued notifications so slow clients catch up immediately.
			if !drainSub() {
				return
			}
			elapsed := time.Since(lastSent)
			if elapsed >= minInterval {
				stopFlushTimer()
				pending = false
				if err := send(); err != nil {
					return
				}
				lastSent = time.Now()
			} else if !pending {
				pending = true
				wait := minInterval - elapsed
				if flushTimer == nil {
					flushTimer = time.NewTimer(wait)
				} else {
					flushTimer.Reset(wait)
				}
				flushCh = flushTimer.C
			}
		case <-flushCh:
			flushCh = nil
			if !drainSub() {
				return
			}
			if !pending {
				continue
			}
			pending = false
			if err := send(); err != nil {
				return
			}
			lastSent = time.Now()
		case <-heartbeat.C:
			_ = rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if _, err := fmt.Fprintf(w, ": heartbeat %d\n\n", time.Now().Unix()); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func etagMatches(ifNoneMatch, etag string) bool {
	if ifNoneMatch == "" {
		return false
	}
	for _, part := range strings.Split(ifNoneMatch, ",") {
		cand := strings.TrimSpace(part)
		if cand == "*" || cand == etag || strings.TrimPrefix(cand, "W/") == etag {
			return true
		}
	}
	return false
}

func isAllowedOrigin(origin string) bool {
	if origin == "" || strings.Contains(origin, "#") {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func (s *Server) extractRequestShareToken(r *http.Request) string {
	if t := strings.TrimSpace(r.URL.Query().Get("token")); t != "" {
		return t
	}
	if auth := strings.TrimSpace(r.Header.Get("Authorization")); len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		if t := strings.TrimSpace(auth[7:]); t != "" {
			return t
		}
	}
	if t := strings.TrimSpace(r.Header.Get("X-Share-Token")); t != "" {
		return t
	}
	if c, err := r.Cookie("av_share_token"); err == nil {
		if t := strings.TrimSpace(c.Value); t != "" {
			return t
		}
	}
	return ""
}

func tokenMatches(provided, expected string) bool {
	if provided == "" || expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func isLoopbackRemote(remoteAddr string) bool {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) isReadOnlyRequest(r *http.Request) bool {
	s.shareMu.RLock()
	token := s.shareToken
	force := s.forceReadOnly
	s.shareMu.RUnlock()
	if force {
		return true
	}
	if token == "" {
		return false
	}
	return tokenMatches(s.extractRequestShareToken(r), token)
}

func (s *Server) withShareGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.shareMu.RLock()
		token := s.shareToken
		force := s.forceReadOnly
		s.shareMu.RUnlock()

		provided := s.extractRequestShareToken(r)
		matchedToken := token != "" && tokenMatches(provided, token)

		// If a remote (non-localhost) client connects while share-token protection is enabled,
		// require a matching share token and confine them to read-only access.
		if token != "" && !isLoopbackRemote(r.RemoteAddr) && !matchedToken {
			writeJSON(w, http.StatusUnauthorized, map[string]string{
				"error": "share token required for remote access",
			})
			return
		}

		// Persist valid ?token=... into an HttpOnly cookie on page navigation so asset and SSE
		// calls from the shared browser tab inherit read-only share mode automatically.
		if matchedToken && strings.TrimSpace(r.URL.Query().Get("token")) != "" && r.Method == http.MethodGet &&
			!strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/v1/") {
			http.SetCookie(w, &http.Cookie{
				Name:     "av_share_token",
				Value:    token,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteLaxMode,
			})
		}

		if (force || matchedToken) && r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": "read-only share session",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}

func withAPICacheAndCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/v1/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin != "" {
			if isAllowedOrigin(origin) {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Share-Token")
			} else if r.Method == http.MethodOptions ||
				r.Method == http.MethodPost ||
				r.Method == http.MethodPut ||
				r.Method == http.MethodDelete ||
				r.Method == http.MethodPatch {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
