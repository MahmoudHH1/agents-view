package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	defaultCooldownSec = 60
	maxRuleEvents      = 80
	webhookTimeout     = 5 * time.Second
	commandTimeout     = 30 * time.Second
	maxOutputChars     = 300
)

// Trigger constants supported by Rule.Trigger.
const (
	TriggerOnError     = "on_error"
	TriggerOnStuckLoop = "on_stuck_loop"
	TriggerOnWaiting   = "on_waiting"
	TriggerOnBudget    = "on_budget"
	TriggerOnComplete  = "on_complete"
	TriggerOnConflict  = "on_conflict"
)

// Action constants supported by Rule.Action.
const (
	ActionWebhook = "webhook"
	ActionCommand = "command"
	ActionNotify  = "notify"
)

// Rule defines an IFTTT-style event automation rule evaluated against fleet snapshots.
type Rule struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Enabled     bool   `json:"enabled"`
	Trigger     string `json:"trigger"`                // on_error, on_stuck_loop, on_waiting, on_budget, on_complete, on_conflict
	WaitSeconds int    `json:"wait_seconds,omitempty"` // for on_waiting duration threshold
	Action      string `json:"action"`                 // webhook, command, notify
	WebhookURL  string `json:"webhook_url,omitempty"`
	Command     string `json:"command,omitempty"`
	CooldownSec int    `json:"cooldown_sec,omitempty"` // default 60
}

// RuleEvent records an audit entry whenever an automation rule executes.
type RuleEvent struct {
	ID        string    `json:"id"`
	RuleID    string    `json:"rule_id"`
	RuleName  string    `json:"rule_name"`
	Trigger   string    `json:"trigger"`
	AgentID   string    `json:"agent_id,omitempty"`
	AgentName string    `json:"agent_name,omitempty"`
	Action    string    `json:"action"`
	OK        bool      `json:"ok"`
	Result    string    `json:"result"`
	Timestamp time.Time `json:"timestamp"`
}

type triggerMatch struct {
	subjectID string
	agentID   string
	agentName string
	workspace string
	isDemo    bool
	message   string
}

type dispatchItem struct {
	rule  Rule
	match triggerMatch
}

type webhookPayload struct {
	Text      string `json:"text"`
	Content   string `json:"content"`
	Title     string `json:"title"`
	Trigger   string `json:"trigger"`
	AgentName string `json:"agent_name,omitempty"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// Engine evaluates automation rules against incoming fleet snapshots and executes
// configured actions (webhooks, local commands, or audit notifications) with per-subject cooldowns.
type Engine struct {
	mu           sync.Mutex
	rules        []Rule
	filePath     string
	events       []RuleEvent // newest first, capped at maxRuleEvents
	prevStates   map[string]model.AgentState
	waitingSince map[string]time.Time
	lastFired    map[string]time.Time // key: ruleID + "\x00" + subjectID
	httpClient   *http.Client
	now          func() time.Time
	seq          atomic.Uint64
}

// NewEngine creates a new automation Engine preloaded with disabled starter template rules.
func NewEngine() *Engine {
	return &Engine{
		rules:        defaultRules(),
		events:       make([]RuleEvent, 0, maxRuleEvents),
		prevStates:   make(map[string]model.AgentState),
		waitingSince: make(map[string]time.Time),
		lastFired:    make(map[string]time.Time),
		httpClient: &http.Client{
			Timeout: webhookTimeout,
		},
		now: time.Now,
	}
}

func defaultRules() []Rule {
	return []Rule{
		{
			ID:          "rule-test-on-complete",
			Name:        "Run go test on completion",
			Enabled:     false,
			Trigger:     TriggerOnComplete,
			Action:      ActionCommand,
			Command:     "go test ./...",
			CooldownSec: 120,
		},
		{
			ID:          "rule-stuck-webhook",
			Name:        "Alert Slack/Discord on stuck loop",
			Enabled:     false,
			Trigger:     TriggerOnStuckLoop,
			Action:      ActionWebhook,
			CooldownSec: 120,
		},
		{
			ID:          "rule-waiting-notify",
			Name:        "Flag agents waiting > 2m",
			Enabled:     false,
			Trigger:     TriggerOnWaiting,
			WaitSeconds: 120,
			Action:      ActionNotify,
			CooldownSec: 180,
		},
	}
}

// SetFile configures optional JSON persistence for automation rules.
// If the file already exists and is non-empty, its rules are loaded immediately.
func (e *Engine) SetFile(path string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.filePath = path
	if path == "" {
		return nil
	}

	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}

	var loaded []Rule
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return err
	}
	for i := range loaded {
		if loaded[i].CooldownSec <= 0 {
			loaded[i].CooldownSec = defaultCooldownSec
		}
	}
	if loaded == nil {
		loaded = []Rule{}
	}
	e.rules = loaded
	return nil
}

// ListRules returns a copy of all configured rules.
func (e *Engine) ListRules() []Rule {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := make([]Rule, len(e.rules))
	copy(out, e.rules)
	return out
}

// UpsertRule validates and inserts or updates an automation rule, persisting if configured.
func (e *Engine) UpsertRule(r Rule) (Rule, error) {
	r.ID = strings.TrimSpace(r.ID)
	r.Name = strings.TrimSpace(r.Name)
	r.Trigger = strings.TrimSpace(r.Trigger)
	r.Action = strings.TrimSpace(r.Action)
	r.WebhookURL = strings.TrimSpace(r.WebhookURL)
	r.Command = strings.TrimSpace(r.Command)

	if !isValidTrigger(r.Trigger) {
		return Rule{}, fmt.Errorf("invalid trigger %q", r.Trigger)
	}
	if !isValidAction(r.Action) {
		return Rule{}, fmt.Errorf("invalid action %q", r.Action)
	}
	if r.WebhookURL != "" {
		if err := validateWebhookURL(r.WebhookURL); err != nil {
			return Rule{}, err
		}
	}
	if r.ID == "" {
		r.ID = e.nextID("rule")
	}
	if r.Name == "" {
		r.Name = fmt.Sprintf("%s (%s)", r.Trigger, r.Action)
	}
	if r.CooldownSec <= 0 {
		r.CooldownSec = defaultCooldownSec
	}
	if r.WaitSeconds < 0 {
		r.WaitSeconds = 0
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	prev := make([]Rule, len(e.rules))
	copy(prev, e.rules)

	updated := false
	for i := range e.rules {
		if e.rules[i].ID == r.ID {
			e.rules[i] = r
			updated = true
			break
		}
	}
	if !updated {
		e.rules = append(e.rules, r)
	}

	if err := e.saveLocked(); err != nil {
		e.rules = prev
		return Rule{}, err
	}
	return r, nil
}

// DeleteRule removes a rule by ID and persists the updated rule list.
// It returns true if a rule with the given ID existed and was deleted.
func (e *Engine) DeleteRule(id string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	idx := -1
	for i := range e.rules {
		if e.rules[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return false
	}

	e.rules = append(e.rules[:idx], e.rules[idx+1:]...)
	prefix := id + "\x00"
	for k := range e.lastFired {
		if strings.HasPrefix(k, prefix) {
			delete(e.lastFired, k)
		}
	}
	_ = e.saveLocked()
	return true
}

// Events returns up to the 80 most recent triggered automation events, newest first.
func (e *Engine) Events() []RuleEvent {
	e.mu.Lock()
	defer e.mu.Unlock()

	out := make([]RuleEvent, len(e.events))
	copy(out, e.events)
	return out
}

// Evaluate inspects a fleet snapshot, updates state-transition trackers, and dispatches
// any enabled rules whose trigger conditions are satisfied and not in cooldown.
func (e *Engine) Evaluate(snap model.FleetSnapshot) {
	evalTime := snap.Timestamp
	if evalTime.IsZero() {
		evalTime = e.now()
	}

	e.mu.Lock()

	agentsByID := make(map[string]model.Agent, len(snap.Agents))
	completed := make([]triggerMatch, 0)
	errorAgents := make(map[string]bool)
	errorMatches := make([]triggerMatch, 0)

	for _, a := range snap.Agents {
		agentsByID[a.ID] = a

		prev, hadPrev := e.prevStates[a.ID]
		e.prevStates[a.ID] = a.State

		if a.State == model.StateWaiting {
			if _, ok := e.waitingSince[a.ID]; !ok {
				e.waitingSince[a.ID] = evalTime
			}
		} else {
			delete(e.waitingSince, a.ID)
		}

		if hadPrev && isWorkingState(prev) && a.State == model.StateIdle {
			completed = append(completed, triggerMatch{
				subjectID: a.ID,
				agentID:   a.ID,
				agentName: a.Name,
				workspace: a.Workspace,
				isDemo:    a.Demo,
				message:   fmt.Sprintf("Agent %s completed work (%s -> idle)", agentLabel(a.Name, a.ID), prev),
			})
		}

		if a.State == model.StateError {
			errorAgents[a.ID] = true
			msg := strings.TrimSpace(a.CurrentAction)
			if msg == "" {
				msg = fmt.Sprintf("Agent %s entered error state", agentLabel(a.Name, a.ID))
			}
			errorMatches = append(errorMatches, triggerMatch{
				subjectID: a.ID,
				agentID:   a.ID,
				agentName: a.Name,
				workspace: a.Workspace,
				isDemo:    a.Demo,
				message:   msg,
			})
		}
	}

	// Prune departed agents from tracking maps.
	for id := range e.prevStates {
		if _, ok := agentsByID[id]; !ok {
			delete(e.prevStates, id)
		}
	}
	for id := range e.waitingSince {
		if _, ok := agentsByID[id]; !ok {
			delete(e.waitingSince, id)
		}
	}

	// Collect alert-driven matches.
	stuckMatches := make([]triggerMatch, 0)
	budgetMatches := make([]triggerMatch, 0)
	for _, al := range snap.Alerts {
		switch al.Type {
		case "error":
			if al.AgentID != "" && errorAgents[al.AgentID] {
				continue
			}
			errorMatches = append(errorMatches, matchFromAlert(al, agentsByID, "Error alert triggered"))
		case "stuck_loop":
			stuckMatches = append(stuckMatches, matchFromAlert(al, agentsByID, "Stuck loop detected"))
		case "budget_exceeded", "agent_budget":
			budgetMatches = append(budgetMatches, matchFromAlert(al, agentsByID, "Budget threshold exceeded"))
		}
	}

	// Collect conflict matches.
	conflictMatches := make([]triggerMatch, 0, len(snap.Conflicts))
	for _, c := range snap.Conflicts {
		subj := c.FilePath
		if subj == "" {
			subj = "conflict"
		}
		var firstID, workspace string
		isDemo := false
		for _, aid := range c.AgentIDs {
			if firstID == "" {
				firstID = aid
			}
			if a, ok := agentsByID[aid]; ok {
				if workspace == "" {
					workspace = a.Workspace
				}
				if a.Demo {
					isDemo = true
				}
			}
		}
		names := strings.Join(c.AgentNames, ", ")
		if names == "" {
			names = strings.Join(c.AgentIDs, ", ")
		}
		msg := fmt.Sprintf("File conflict on %s", c.FilePath)
		if names != "" {
			msg = fmt.Sprintf("File conflict on %s (%s)", c.FilePath, names)
		}
		conflictMatches = append(conflictMatches, triggerMatch{
			subjectID: subj,
			agentID:   firstID,
			agentName: names,
			workspace: workspace,
			isDemo:    isDemo,
			message:   msg,
		})
	}

	// Evaluate enabled rules and apply cooldowns under mutex.
	var dispatches []dispatchItem
	for _, rule := range e.rules {
		if !rule.Enabled {
			continue
		}

		var matches []triggerMatch
		switch rule.Trigger {
		case TriggerOnComplete:
			matches = completed
		case TriggerOnError:
			matches = errorMatches
		case TriggerOnStuckLoop:
			matches = stuckMatches
		case TriggerOnBudget:
			matches = budgetMatches
		case TriggerOnConflict:
			matches = conflictMatches
		case TriggerOnWaiting:
			threshold := time.Duration(rule.WaitSeconds) * time.Second
			for _, a := range snap.Agents {
				if a.State != model.StateWaiting {
					continue
				}
				since, ok := e.waitingSince[a.ID]
				if !ok {
					continue
				}
				waited := evalTime.Sub(since)
				if waited >= threshold {
					matches = append(matches, triggerMatch{
						subjectID: a.ID,
						agentID:   a.ID,
						agentName: a.Name,
						workspace: a.Workspace,
						isDemo:    a.Demo,
						message:   fmt.Sprintf("Agent %s waiting for %s", agentLabel(a.Name, a.ID), waited.Round(time.Second)),
					})
				}
			}
		}

		cooldownSec := rule.CooldownSec
		if cooldownSec <= 0 {
			cooldownSec = defaultCooldownSec
		}
		cooldown := time.Duration(cooldownSec) * time.Second

		for _, m := range matches {
			if rule.Action == ActionCommand && m.isDemo {
				continue
			}
			key := rule.ID + "\x00" + m.subjectID
			if last, ok := e.lastFired[key]; ok && evalTime.Sub(last) < cooldown {
				continue
			}
			e.lastFired[key] = evalTime
			dispatches = append(dispatches, dispatchItem{rule: rule, match: m})
		}
	}

	e.mu.Unlock()

	for _, d := range dispatches {
		switch d.rule.Action {
		case ActionNotify:
			e.recordEvent(RuleEvent{
				ID:        e.nextID("evt"),
				RuleID:    d.rule.ID,
				RuleName:  d.rule.Name,
				Trigger:   d.rule.Trigger,
				AgentID:   d.match.agentID,
				AgentName: d.match.agentName,
				Action:    d.rule.Action,
				OK:        true,
				Result:    d.match.message,
				Timestamp: e.now(),
			})
		case ActionWebhook:
			go e.execWebhook(d.rule, d.match)
		case ActionCommand:
			go e.execCommand(d.rule, d.match)
		}
	}
}

func (e *Engine) execWebhook(rule Rule, m triggerMatch) {
	ev := RuleEvent{
		ID:        e.nextID("evt"),
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Trigger:   rule.Trigger,
		AgentID:   m.agentID,
		AgentName: m.agentName,
		Action:    rule.Action,
		Timestamp: e.now(),
	}

	if rule.WebhookURL == "" {
		ev.OK = false
		ev.Result = "webhook_url is empty"
		e.recordEvent(ev)
		return
	}

	title := fmt.Sprintf("[Agents View] %s", rule.Name)
	text := m.message
	if m.agentName != "" && !strings.Contains(text, m.agentName) {
		text = fmt.Sprintf("[%s] %s: %s", rule.Name, m.agentName, m.message)
	} else {
		text = fmt.Sprintf("[%s] %s", rule.Name, m.message)
	}

	payload := webhookPayload{
		Text:      text,
		Content:   text,
		Title:     title,
		Trigger:   rule.Trigger,
		AgentName: m.agentName,
		Message:   m.message,
		Timestamp: e.now().UTC().Format(time.RFC3339),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		ev.OK = false
		ev.Result = fmt.Sprintf("marshal error: %v", err)
		e.recordEvent(ev)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), webhookTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rule.WebhookURL, bytes.NewReader(body))
	if err != nil {
		ev.OK = false
		ev.Result = fmt.Sprintf("request error: %v", err)
		e.recordEvent(ev)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "agents-view-automation/2.0")

	resp, err := e.httpClient.Do(req)
	if err != nil {
		ev.OK = false
		ev.Result = fmt.Sprintf("webhook failed: %v", err)
		ev.Timestamp = e.now()
		e.recordEvent(ev)
		return
	}
	defer resp.Body.Close()

	respSnippet, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
	ev.Timestamp = e.now()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		ev.OK = true
		ev.Result = fmt.Sprintf("HTTP %d", resp.StatusCode)
	} else {
		ev.OK = false
		snippet := strings.TrimSpace(string(respSnippet))
		if snippet != "" {
			ev.Result = fmt.Sprintf("HTTP %d: %s", resp.StatusCode, tailChars(snippet, maxOutputChars))
		} else {
			ev.Result = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}
	e.recordEvent(ev)
}

func (e *Engine) execCommand(rule Rule, m triggerMatch) {
	ev := RuleEvent{
		ID:        e.nextID("evt"),
		RuleID:    rule.ID,
		RuleName:  rule.Name,
		Trigger:   rule.Trigger,
		AgentID:   m.agentID,
		AgentName: m.agentName,
		Action:    rule.Action,
		Timestamp: e.now(),
	}

	if strings.TrimSpace(rule.Command) == "" {
		ev.OK = false
		ev.Result = "command is empty"
		e.recordEvent(ev)
		return
	}
	if m.workspace == "" {
		ev.OK = false
		ev.Result = "agent workspace not set"
		e.recordEvent(ev)
		return
	}
	info, err := os.Stat(m.workspace)
	if err != nil || !info.IsDir() {
		ev.OK = false
		ev.Result = "workspace directory does not exist"
		e.recordEvent(ev)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "sh", "-c", rule.Command)
	cmd.Dir = m.workspace

	out, err := cmd.CombinedOutput()
	tail := tailChars(strings.TrimSpace(string(out)), maxOutputChars)
	ev.Timestamp = e.now()

	if err == nil {
		ev.OK = true
		if tail != "" {
			ev.Result = fmt.Sprintf("exit 0: %s", tail)
		} else {
			ev.Result = "exit 0"
		}
		e.recordEvent(ev)
		return
	}

	ev.OK = false
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		if tail != "" {
			ev.Result = fmt.Sprintf("timeout after 30s: %s", tail)
		} else {
			ev.Result = "timeout after 30s"
		}
		e.recordEvent(ev)
		return
	}

	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		if tail != "" {
			ev.Result = fmt.Sprintf("exit %d: %s", exitErr.ExitCode(), tail)
		} else {
			ev.Result = fmt.Sprintf("exit %d", exitErr.ExitCode())
		}
		e.recordEvent(ev)
		return
	}

	ev.Result = fmt.Sprintf("command error: %v", err)
	e.recordEvent(ev)
}

func (e *Engine) recordEvent(ev RuleEvent) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if len(e.events) >= maxRuleEvents {
		e.events = e.events[:maxRuleEvents-1]
	}
	e.events = append([]RuleEvent{ev}, e.events...)
}

func (e *Engine) saveLocked() error {
	if e.filePath == "" {
		return nil
	}
	dir := filepath.Dir(e.filePath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	data, err := json.MarshalIndent(e.rules, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".automation-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, e.filePath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (e *Engine) nextID(prefix string) string {
	n := e.seq.Add(1)
	return fmt.Sprintf("%s-%d-%d", prefix, e.now().UnixNano(), n)
}

func isValidTrigger(t string) bool {
	switch t {
	case TriggerOnError, TriggerOnStuckLoop, TriggerOnWaiting, TriggerOnBudget, TriggerOnComplete, TriggerOnConflict:
		return true
	default:
		return false
	}
}

func isValidAction(a string) bool {
	switch a {
	case ActionWebhook, ActionCommand, ActionNotify:
		return true
	default:
		return false
	}
}

func validateWebhookURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid webhook_url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return fmt.Errorf("webhook_url must use http:// or https:// with a valid host")
	}
	return nil
}

func isWorkingState(s model.AgentState) bool {
	return s == model.StateCoding || s == model.StateRunningCmd || s == model.StateThinking
}

func matchFromAlert(al model.Alert, agentsByID map[string]model.Agent, fallbackMsg string) triggerMatch {
	subj := al.AgentID
	if subj == "" {
		subj = al.ID
	}
	if subj == "" {
		subj = al.Type
	}
	name := al.AgentName
	var workspace string
	isDemo := false
	if al.AgentID != "" {
		if a, ok := agentsByID[al.AgentID]; ok {
			if name == "" {
				name = a.Name
			}
			workspace = a.Workspace
			isDemo = a.Demo
		}
	}
	msg := strings.TrimSpace(al.Message)
	if msg == "" {
		msg = fallbackMsg
	}
	return triggerMatch{
		subjectID: subj,
		agentID:   al.AgentID,
		agentName: name,
		workspace: workspace,
		isDemo:    isDemo,
		message:   msg,
	}
}

func agentLabel(name, id string) string {
	if strings.TrimSpace(name) != "" {
		return name
	}
	return id
}

func tailChars(s string, maxChars int) string {
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	return string(runes[len(runes)-maxChars:])
}

// --- Read-Only Share Snapshot Redactor ---

var (
	reWinHomeWithSep = regexp.MustCompile(`(?i)[A-Z]:[\\/]Users[\\/][^\\/\s"'` + "`" + `:,;)\]}]+[\\/]`)
	reWinHomeBare    = regexp.MustCompile(`(?i)[A-Z]:[\\/]Users[\\/][^\\/\s"'` + "`" + `:,;)\]}]+`)
	reUnixHome       = regexp.MustCompile(`/(?:Users|home)/[^/\s"'` + "`" + `:,;)\]}]+`)
	reBearerToken    = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/=-]{6,}`)
	reSecretToken    = regexp.MustCompile(`\b(?:sk-(?:ant-|proj-)?[A-Za-z0-9_-]{8,}|gh[pousr]_[A-Za-z0-9_]{8,}|github_pat_[A-Za-z0-9_]{12,}|xox[baprs]-[A-Za-z0-9-]{8,}|AIza[0-9A-Za-z_-]{20,}|AKIA[0-9A-Z]{16})\b`)
)

// RedactSnapshot returns a deep-copied, privacy-safe FleetSnapshot suitable for
// read-only sharing. It never mutates the input snapshot.
func RedactSnapshot(snap model.FleetSnapshot) model.FleetSnapshot {
	out := snap
	out.PendingApprovals = nil

	if snap.Agents != nil {
		out.Agents = make([]model.Agent, len(snap.Agents))
		for i, a := range snap.Agents {
			cp := a
			cp.PID = 0
			cp.TranscriptPath = ""
			cp.Workspace = redactPath(a.Workspace)
			cp.Worktree = redactPath(a.Worktree)
			cp.CurrentFile = redactPath(a.CurrentFile)
			cp.CurrentAction = redactText(a.CurrentAction)
			if a.ToolCounts != nil {
				cp.ToolCounts = make(map[string]int, len(a.ToolCounts))
				for k, v := range a.ToolCounts {
					cp.ToolCounts[k] = v
				}
			}
			if a.TouchedFiles != nil {
				cp.TouchedFiles = make([]string, len(a.TouchedFiles))
				for j, f := range a.TouchedFiles {
					cp.TouchedFiles[j] = redactPath(f)
				}
			}
			out.Agents[i] = cp
		}
	}

	if snap.Events != nil {
		out.Events = make([]model.ActivityEvent, len(snap.Events))
		for i, ev := range snap.Events {
			cp := ev
			cp.Summary = redactText(ev.Summary)
			cp.Detail = redactText(ev.Detail)
			cp.FilePath = redactPath(ev.FilePath)
			if ev.ExitCode != nil {
				code := *ev.ExitCode
				cp.ExitCode = &code
			}
			out.Events[i] = cp
		}
	}

	if snap.Conflicts != nil {
		out.Conflicts = make([]model.FileConflict, len(snap.Conflicts))
		for i, c := range snap.Conflicts {
			cp := model.FileConflict{
				FilePath: redactPath(c.FilePath),
			}
			if c.AgentIDs != nil {
				cp.AgentIDs = append([]string(nil), c.AgentIDs...)
			}
			if c.AgentNames != nil {
				cp.AgentNames = append([]string(nil), c.AgentNames...)
			}
			out.Conflicts[i] = cp
		}
	}

	if snap.Alerts != nil {
		out.Alerts = make([]model.Alert, len(snap.Alerts))
		for i, al := range snap.Alerts {
			cp := al
			cp.Message = redactText(al.Message)
			out.Alerts[i] = cp
		}
	}

	out.Analytics = redactAnalytics(snap.Analytics)
	return out
}

func redactAnalytics(in model.FleetAnalytics) model.FleetAnalytics {
	out := in

	if in.ByModel != nil {
		out.ByModel = append([]model.AnalyticsBucket(nil), in.ByModel...)
	}
	if in.ByRepo != nil {
		out.ByRepo = make([]model.AnalyticsBucket, len(in.ByRepo))
		for i, b := range in.ByRepo {
			b.Key = redactPath(b.Key)
			out.ByRepo[i] = b
		}
	}
	if in.ByNode != nil {
		out.ByNode = append([]model.AnalyticsBucket(nil), in.ByNode...)
	}
	if in.FileHotspots != nil {
		out.FileHotspots = make([]model.FileHotspot, len(in.FileHotspots))
		for i, h := range in.FileHotspots {
			cp := h
			cp.FilePath = redactPath(h.FilePath)
			cp.PackageDir = redactPath(h.PackageDir)
			cp.Repo = redactPath(h.Repo)
			if h.AgentIDs != nil {
				cp.AgentIDs = append([]string(nil), h.AgentIDs...)
			}
			if h.AgentNames != nil {
				cp.AgentNames = append([]string(nil), h.AgentNames...)
			}
			out.FileHotspots[i] = cp
		}
	}
	if in.PackageOverlaps != nil {
		out.PackageOverlaps = make([]model.PackageOverlap, len(in.PackageOverlaps))
		for i, p := range in.PackageOverlaps {
			cp := p
			cp.PackageDir = redactPath(p.PackageDir)
			cp.Repo = redactPath(p.Repo)
			if p.Files != nil {
				cp.Files = make([]string, len(p.Files))
				for j, f := range p.Files {
					cp.Files[j] = redactPath(f)
				}
			}
			if p.AgentIDs != nil {
				cp.AgentIDs = append([]string(nil), p.AgentIDs...)
			}
			if p.AgentNames != nil {
				cp.AgentNames = append([]string(nil), p.AgentNames...)
			}
			out.PackageOverlaps[i] = cp
		}
	}
	if in.Insights != nil {
		out.Insights = make([]model.EfficiencyInsight, len(in.Insights))
		for i, ins := range in.Insights {
			cp := ins
			cp.Title = redactText(ins.Title)
			cp.Detail = redactText(ins.Detail)
			cp.ActionHint = redactText(ins.ActionHint)
			out.Insights[i] = cp
		}
	}
	return out
}

func redactPath(p string) string {
	if p == "" {
		return ""
	}
	s := reWinHomeWithSep.ReplaceAllString(p, "~/")
	s = reWinHomeBare.ReplaceAllString(s, "~")
	s = reUnixHome.ReplaceAllString(s, "~")
	s = reSecretToken.ReplaceAllString(s, "[redacted]")
	return s
}

func redactText(s string) string {
	if s == "" {
		return ""
	}
	out := reBearerToken.ReplaceAllString(s, "[redacted]")
	out = reSecretToken.ReplaceAllString(out, "[redacted]")
	out = reWinHomeWithSep.ReplaceAllString(out, "~/")
	out = reWinHomeBare.ReplaceAllString(out, "~")
	out = reUnixHome.ReplaceAllString(out, "~")
	return out
}
