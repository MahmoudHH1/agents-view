package playbooks

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/spawner"
)

const (
	// Execution statuses.
	StatusRunning   = "running"
	StatusCompleted = "completed"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"

	// Step statuses.
	StepPending   = "pending"
	StepRunning   = "running"
	StepCompleted = "completed"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
	StepCancelled = "cancelled"

	defaultPollInterval = 250 * time.Millisecond
	prevOutputTailLines = 30
	maxSummaryRunes     = 240
)

// Runner abstracts *spawner.Manager so the DAG orchestrator can spawn, monitor,
// read output from, and stop managed agent runs.
type Runner interface {
	Spawn(req spawner.SpawnRequest) (spawner.ManagedRun, error)
	Get(id string) (spawner.ManagedRun, bool)
	GetOutput(id string, since int) (spawner.OutputChunk, bool)
	Stop(id string) error
}

// PlaybookStep defines a single agent node inside a playbook DAG.
type PlaybookStep struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	AgentKind   model.AgentKind `json:"agent_kind"`
	Prompt      string          `json:"prompt"` // supports {{goal}} and {{prev_output}}
	DependsOn   []string        `json:"depends_on,omitempty"`
	UseWorktree bool            `json:"use_worktree"`
	Model       string          `json:"model,omitempty"`
}

// PlaybookTemplate describes a reusable multi-agent workflow template.
type PlaybookTemplate struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Mode        string         `json:"mode"` // "parallel", "pipeline", "hybrid"
	BuiltIn     bool           `json:"built_in"`
	Steps       []PlaybookStep `json:"steps"`
}

// LaunchRequest configures a new playbook execution.
type LaunchRequest struct {
	TemplateID string            `json:"template_id"`
	RepoPath   string            `json:"repo_path"`
	Goal       string            `json:"goal"`
	AgentKind  model.AgentKind   `json:"agent_kind,omitempty"` // optional override for all steps
	Custom     *PlaybookTemplate `json:"custom,omitempty"`
}

// StepState tracks the live execution status of a single PlaybookStep.
type StepState struct {
	StepID    string     `json:"step_id"`
	Name      string     `json:"name"`
	Status    string     `json:"status"` // pending, running, completed, failed, skipped, cancelled
	RunID     string     `json:"run_id,omitempty"`
	AgentID   string     `json:"agent_id,omitempty"`
	Error     string     `json:"error,omitempty"`
	Summary   string     `json:"summary,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	EndedAt   *time.Time `json:"ended_at,omitempty"`
}

// PlaybookExecution represents a running or completed playbook DAG execution.
type PlaybookExecution struct {
	ID           string      `json:"id"`
	TemplateID   string      `json:"template_id"`
	TemplateName string      `json:"template_name"`
	RepoPath     string      `json:"repo_path"`
	Goal         string      `json:"goal"`
	Status       string      `json:"status"` // running, completed, failed, cancelled
	Steps        []StepState `json:"steps"`
	StartedAt    time.Time   `json:"started_at"`
	EndedAt      *time.Time  `json:"ended_at,omitempty"`
}

// BuiltInTemplates returns fresh copies of the 4 curated built-in swarm playbooks.
func BuiltInTemplates() []PlaybookTemplate {
	return []PlaybookTemplate{
		{
			ID:          "pr-review-squad",
			Name:        "PR Review Squad",
			Description: "Three concurrent specialist reviewers audit security, performance, and edge cases in isolated worktrees.",
			Mode:        "parallel",
			BuiltIn:     true,
			Steps: []PlaybookStep{
				{
					ID:          "security",
					Name:        "Security Auditor",
					AgentKind:   model.KindClaude,
					Prompt:      "Audit the repository changes for security vulnerabilities, injection risks, auth/permission flaws, and secret leaks related to: {{goal}}. Report concrete findings with file paths and line numbers.",
					UseWorktree: true,
				},
				{
					ID:          "perf",
					Name:        "Performance Profiler",
					AgentKind:   model.KindClaude,
					Prompt:      "Review the codebase for algorithmic bottlenecks, unnecessary allocations, N+1 queries, lock contention, and hot-path regressions related to: {{goal}}. Provide actionable optimization recommendations.",
					UseWorktree: true,
				},
				{
					ID:          "edge-cases",
					Name:        "Edge-Case Tester",
					AgentKind:   model.KindClaude,
					Prompt:      "Identify missing boundary checks, race conditions, error-handling gaps, and untested edge cases related to: {{goal}}. Add or propose targeted regression tests.",
					UseWorktree: true,
				},
			},
		},
		{
			ID:          "feature-pipeline",
			Name:        "Feature Pipeline DAG",
			Description: "Three-stage sequential pipeline: Architect designs the plan, Implementer builds it, and Test & Fixer verifies and polishes.",
			Mode:        "pipeline",
			BuiltIn:     true,
			Steps: []PlaybookStep{
				{
					ID:          "arch",
					Name:        "Architect",
					AgentKind:   model.KindClaude,
					Prompt:      "Analyze the codebase and produce a concise, concrete implementation plan (files to create/edit, interfaces, edge cases, and test strategy) for: {{goal}}.",
					UseWorktree: true,
				},
				{
					ID:          "impl",
					Name:        "Implementer",
					AgentKind:   model.KindClaude,
					Prompt:      "Implement the following feature cleanly according to the architect's plan.\n\nGoal:\n{{goal}}\n\nArchitect Plan:\n{{prev_output}}",
					DependsOn:   []string{"arch"},
					UseWorktree: true,
				},
				{
					ID:          "test-fix",
					Name:        "Test & Fixer",
					AgentKind:   model.KindClaude,
					Prompt:      "Write thorough tests, run the test suite, and fix any failures or edge cases for the implemented feature.\n\nGoal:\n{{goal}}\n\nImplementation Summary:\n{{prev_output}}",
					DependsOn:   []string{"impl"},
					UseWorktree: true,
				},
			},
		},
		{
			ID:          "bug-hunt-duo",
			Name:        "Bug Hunt Duo",
			Description: "Two-stage bug resolution pipeline: Root-Cause Investigator diagnoses the issue, then Patch & Regression Test fixes and locks it down.",
			Mode:        "pipeline",
			BuiltIn:     true,
			Steps: []PlaybookStep{
				{
					ID:          "investigate",
					Name:        "Root-Cause Investigator",
					AgentKind:   model.KindClaude,
					Prompt:      "Reproduce and trace the root cause of the following bug. Identify the exact files, symbols, and conditions triggering it without making speculative edits.\n\nBug:\n{{goal}}",
					UseWorktree: true,
				},
				{
					ID:          "patch",
					Name:        "Patch & Regression Test",
					AgentKind:   model.KindClaude,
					Prompt:      "Implement a minimal, clean fix for the bug and add a regression test that fails without the fix and passes with it.\n\nBug:\n{{goal}}\n\nInvestigation Findings:\n{{prev_output}}",
					DependsOn:   []string{"investigate"},
					UseWorktree: true,
				},
			},
		},
		{
			ID:          "docs-and-tests",
			Name:        "Docs & Test Polish",
			Description: "Two concurrent agents expand test coverage and update documentation and READMEs in parallel.",
			Mode:        "parallel",
			BuiltIn:     true,
			Steps: []PlaybookStep{
				{
					ID:          "tests",
					Name:        "Test Coverage Writer",
					AgentKind:   model.KindClaude,
					Prompt:      "Audit test coverage and add comprehensive unit and integration tests for: {{goal}}. Run tests to verify all pass.",
					UseWorktree: true,
				},
				{
					ID:          "docs",
					Name:        "Docs & README Updater",
					AgentKind:   model.KindClaude,
					Prompt:      "Update documentation, code comments, usage examples, and README sections to accurately reflect: {{goal}}.",
					UseWorktree: true,
				},
			},
		},
	}
}

// Templates returns all built-in templates plus any custom templates defined in
// <repoPath>/.agents-view/playbooks.json if present and valid.
func Templates(repoPath string) []PlaybookTemplate {
	templates := BuiltInTemplates()
	repoPath = strings.TrimSpace(repoPath)
	if repoPath == "" {
		return templates
	}

	custom := loadRepoTemplates(repoPath)
	if len(custom) == 0 {
		return templates
	}

	indexByID := make(map[string]int, len(templates))
	for i, t := range templates {
		indexByID[t.ID] = i
	}

	for _, ct := range custom {
		if idx, exists := indexByID[ct.ID]; exists {
			templates[idx] = ct
		} else {
			indexByID[ct.ID] = len(templates)
			templates = append(templates, ct)
		}
	}
	return templates
}

func loadRepoTemplates(repoPath string) []PlaybookTemplate {
	path := filepath.Join(repoPath, ".agents-view", "playbooks.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	var parsed []PlaybookTemplate
	if err := json.Unmarshal(data, &parsed); err != nil {
		var wrapper struct {
			Playbooks []PlaybookTemplate `json:"playbooks"`
			Templates []PlaybookTemplate `json:"templates"`
		}
		if err2 := json.Unmarshal(data, &wrapper); err2 != nil {
			return nil
		}
		if len(wrapper.Playbooks) > 0 {
			parsed = wrapper.Playbooks
		} else {
			parsed = wrapper.Templates
		}
	}

	out := make([]PlaybookTemplate, 0, len(parsed))
	for _, t := range parsed {
		t.ID = strings.TrimSpace(t.ID)
		t.Name = strings.TrimSpace(t.Name)
		t.Description = strings.TrimSpace(t.Description)
		t.Mode = strings.TrimSpace(t.Mode)
		t.BuiltIn = false

		if t.ID == "" || len(t.Steps) == 0 {
			continue
		}
		if t.Name == "" {
			t.Name = t.ID
		}
		if t.Mode == "" {
			t.Mode = inferMode(t.Steps)
		}
		out = append(out, cloneTemplate(t))
	}
	return out
}

func inferMode(steps []PlaybookStep) string {
	hasDeps := false
	maxDeps := 0
	depCounts := make(map[string]int, len(steps))
	for _, s := range steps {
		if len(s.DependsOn) > 0 {
			hasDeps = true
		}
		if len(s.DependsOn) > maxDeps {
			maxDeps = len(s.DependsOn)
		}
		for _, d := range s.DependsOn {
			depCounts[d]++
		}
	}
	if !hasDeps {
		return "parallel"
	}
	if maxDeps == 1 {
		roots := 0
		fanOut := false
		for _, s := range steps {
			if len(s.DependsOn) == 0 {
				roots++
			}
			if depCounts[s.ID] > 1 {
				fanOut = true
			}
		}
		if roots == 1 && !fanOut {
			return "pipeline"
		}
	}
	return "hybrid"
}

type managedExecution struct {
	mu          sync.RWMutex
	exec        PlaybookExecution
	steps       []PlaybookStep
	stepIndex   map[string]int
	cancelled   bool
	ctx         context.Context
	cancel      context.CancelFunc
}

// Manager orchestrates multi-agent playbook DAG executions using a Runner.
type Manager struct {
	runner       Runner
	pollInterval time.Duration

	mu         sync.RWMutex
	executions map[string]*managedExecution
	seq        atomic.Uint64
	wg         sync.WaitGroup
}

// NewManager creates a new playbook DAG Manager backed by the given Runner.
func NewManager(runner Runner) *Manager {
	return &Manager{
		runner:       runner,
		pollInterval: defaultPollInterval,
		executions:   make(map[string]*managedExecution),
	}
}

// Templates returns built-in templates plus any custom templates in repoPath.
func (m *Manager) Templates(repoPath string) []PlaybookTemplate {
	return Templates(repoPath)
}

// Launch validates the playbook template and dependency DAG, registers a new
// PlaybookExecution, and starts a background DAG scheduler goroutine.
func (m *Manager) Launch(req LaunchRequest) (PlaybookExecution, error) {
	if m.runner == nil {
		return PlaybookExecution{}, errors.New("playbook runner is not configured")
	}

	repoPath := strings.TrimSpace(req.RepoPath)
	if repoPath == "" {
		return PlaybookExecution{}, errors.New("repo_path is required")
	}

	tmpl, err := resolveTemplate(req, repoPath)
	if err != nil {
		return PlaybookExecution{}, err
	}

	if err := validateTemplate(tmpl); err != nil {
		return PlaybookExecution{}, err
	}

	// Normalize steps and apply optional agent kind override.
	steps := make([]PlaybookStep, len(tmpl.Steps))
	stepIndex := make(map[string]int, len(tmpl.Steps))
	states := make([]StepState, len(tmpl.Steps))
	for i, s := range tmpl.Steps {
		s.ID = strings.TrimSpace(s.ID)
		s.Name = strings.TrimSpace(s.Name)
		if s.Name == "" {
			s.Name = s.ID
		}
		if req.AgentKind != "" {
			s.AgentKind = req.AgentKind
		} else if s.AgentKind == "" {
			s.AgentKind = model.KindClaude
		}
		if len(s.DependsOn) > 0 {
			deps := make([]string, len(s.DependsOn))
			for j, d := range s.DependsOn {
				deps[j] = strings.TrimSpace(d)
			}
			s.DependsOn = deps
		}
		steps[i] = s
		stepIndex[s.ID] = i
		states[i] = StepState{
			StepID: s.ID,
			Name:   s.Name,
			Status: StepPending,
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	id := m.nextID()

	me := &managedExecution{
		exec: PlaybookExecution{
			ID:           id,
			TemplateID:   tmpl.ID,
			TemplateName: tmpl.Name,
			RepoPath:     repoPath,
			Goal:         strings.TrimSpace(req.Goal),
			Status:       StatusRunning,
			Steps:        states,
			StartedAt:    now,
		},
		steps:     steps,
		stepIndex: stepIndex,
		ctx:       ctx,
		cancel:    cancel,
	}

	m.mu.Lock()
	m.executions[id] = me
	m.mu.Unlock()

	snap := me.snapshot()

	m.wg.Add(1)
	go m.runExecution(me)

	return snap, nil
}

// ListExecutions returns snapshots of all playbook executions sorted newest-first.
func (m *Manager) ListExecutions() []PlaybookExecution {
	m.mu.RLock()
	list := make([]*managedExecution, 0, len(m.executions))
	for _, me := range m.executions {
		list = append(list, me)
	}
	m.mu.RUnlock()

	out := make([]PlaybookExecution, 0, len(list))
	for _, me := range list {
		out = append(out, me.snapshot())
	}

	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.After(out[j].StartedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// GetExecution returns a snapshot of a single playbook execution by ID.
func (m *Manager) GetExecution(id string) (PlaybookExecution, bool) {
	m.mu.RLock()
	me, ok := m.executions[id]
	m.mu.RUnlock()
	if !ok {
		return PlaybookExecution{}, false
	}
	return me.snapshot(), true
}

// Cancel cancels a running playbook execution and stops all of its active agent runs.
func (m *Manager) Cancel(id string) error {
	m.mu.RLock()
	me, ok := m.executions[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("playbook execution %q not found", id)
	}

	var activeRunIDs []string
	var cancelFn context.CancelFunc

	me.mu.Lock()
	if me.exec.Status != StatusRunning {
		status := me.exec.Status
		me.mu.Unlock()
		return fmt.Errorf("playbook execution %q is not running (status: %s)", id, status)
	}
	me.cancelled = true
	cancelFn = me.cancel
	now := time.Now()
	for i := range me.exec.Steps {
		st := &me.exec.Steps[i]
		if st.Status == StepRunning && st.RunID != "" {
			activeRunIDs = append(activeRunIDs, st.RunID)
		}
		if st.Status == StepRunning || st.Status == StepPending {
			st.Status = StepCancelled
			ended := now
			st.EndedAt = &ended
		}
	}
	me.exec.Status = StatusCancelled
	ended := now
	me.exec.EndedAt = &ended
	me.mu.Unlock()

	if cancelFn != nil {
		cancelFn()
	}
	for _, runID := range activeRunIDs {
		_ = m.runner.Stop(runID)
	}
	return nil
}

// Shutdown cancels all active playbook executions and waits for scheduler goroutines to exit.
func (m *Manager) Shutdown() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.executions))
	for id, me := range m.executions {
		me.mu.RLock()
		running := me.exec.Status == StatusRunning
		me.mu.RUnlock()
		if running {
			ids = append(ids, id)
		}
	}
	m.mu.RUnlock()

	for _, id := range ids {
		_ = m.Cancel(id)
	}

	m.wg.Wait()
}

func (m *Manager) runExecution(me *managedExecution) {
	defer m.wg.Done()
	defer me.cancel()

	interval := m.pollInterval
	if interval <= 0 {
		interval = defaultPollInterval
	}

	if m.advance(me) {
		return
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-me.ctx.Done():
			m.finalizeCancelled(me)
			return
		case <-ticker.C:
			if m.advance(me) {
				return
			}
		}
	}
}

// advance polls active runs, propagates dependency failures, launches ready steps
// in parallel, and settles the execution if all steps have finished.
// It returns true when the execution has reached a terminal state.
func (m *Manager) advance(me *managedExecution) bool {
	if me.ctx.Err() != nil {
		m.finalizeCancelled(me)
		return true
	}

	// 1. Poll running steps outside of me.mu.
	type runningStep struct {
		idx   int
		runID string
	}
	me.mu.RLock()
	if me.cancelled || me.exec.Status != StatusRunning {
		me.mu.RUnlock()
		return true
	}
	var running []runningStep
	for i := range me.exec.Steps {
		if me.exec.Steps[i].Status == StepRunning && me.exec.Steps[i].RunID != "" {
			running = append(running, runningStep{idx: i, runID: me.exec.Steps[i].RunID})
		}
	}
	me.mu.RUnlock()

	for _, rs := range running {
		run, ok := m.runner.Get(rs.runID)
		if !ok {
			now := time.Now()
			me.mu.Lock()
			if me.exec.Steps[rs.idx].Status == StepRunning {
				me.exec.Steps[rs.idx].Status = StepFailed
				me.exec.Steps[rs.idx].Error = fmt.Sprintf("managed run %q not found", rs.runID)
				ended := now
				me.exec.Steps[rs.idx].EndedAt = &ended
			}
			me.mu.Unlock()
			continue
		}

		if run.Status == spawner.StatusRunning {
			continue
		}

		var lines []string
		if chunk, ok := m.runner.GetOutput(rs.runID, 0); ok {
			lines = chunk.Lines
		}
		summary := extractSummary(lines)

		ended := time.Now()
		if run.EndedAt != nil {
			ended = *run.EndedAt
		}

		me.mu.Lock()
		st := &me.exec.Steps[rs.idx]
		if st.Status == StepRunning {
			switch run.Status {
			case spawner.StatusExited:
				st.Status = StepCompleted
				if summary != "" {
					st.Summary = summary
				} else {
					st.Summary = "Completed"
				}
			case spawner.StatusStopped:
				st.Status = StepCancelled
				if run.Error != "" {
					st.Error = run.Error
				} else {
					st.Error = "stopped"
				}
				if summary != "" {
					st.Summary = summary
				}
			default:
				st.Status = StepFailed
				if run.Error != "" {
					st.Error = run.Error
				} else if run.ExitCode != nil {
					st.Error = fmt.Sprintf("exited with code %d", *run.ExitCode)
				} else {
					st.Error = "agent run failed"
				}
				if summary != "" {
					st.Summary = summary
				}
			}
			t := ended
			st.EndedAt = &t
		}
		me.mu.Unlock()
	}

	// 2. Propagate skips and collect ready pending steps.
	type readyLaunch struct {
		idx         int
		step        PlaybookStep
		depRunIDs   []string
		depNames    []string
		repoPath    string
		goal        string
		templateID  string
	}

	me.mu.Lock()
	if me.cancelled || me.exec.Status != StatusRunning {
		me.mu.Unlock()
		return true
	}

	propagateSkipsLocked(me)

	var toLaunch []readyLaunch
	for i, step := range me.steps {
		if me.exec.Steps[i].Status != StepPending {
			continue
		}
		ready := true
		var depRunIDs []string
		var depNames []string
		for _, depID := range step.DependsOn {
			depIdx := me.stepIndex[depID]
			depState := me.exec.Steps[depIdx]
			if depState.Status != StepCompleted {
				ready = false
				break
			}
			depRunIDs = append(depRunIDs, depState.RunID)
			depNames = append(depNames, depState.Name)
		}
		if ready {
			toLaunch = append(toLaunch, readyLaunch{
				idx:        i,
				step:       step,
				depRunIDs:  depRunIDs,
				depNames:   depNames,
				repoPath:   me.exec.RepoPath,
				goal:       me.exec.Goal,
				templateID: me.exec.TemplateID,
			})
		}
	}
	me.mu.Unlock()

	// 3. Launch all ready steps in parallel.
	if len(toLaunch) > 0 && me.ctx.Err() == nil {
		var launchWG sync.WaitGroup
		for _, item := range toLaunch {
			item := item
			launchWG.Add(1)
			go func() {
				defer launchWG.Done()

				prevOutput := m.collectPrevOutput(item.depRunIDs, item.depNames)
				prompt := renderPrompt(item.step.Prompt, item.goal, prevOutput)

				if me.ctx.Err() != nil {
					return
				}

				useWT := item.step.UseWorktree
				run, err := m.runner.Spawn(spawner.SpawnRequest{
					AgentKind:   item.step.AgentKind,
					RepoPath:    item.repoPath,
					Prompt:      prompt,
					BranchName:  fmt.Sprintf("%s-%s", item.templateID, item.step.ID),
					Model:       item.step.Model,
					UseWorktree: &useWT,
				})

				now := time.Now()
				me.mu.Lock()
				if me.cancelled || me.ctx.Err() != nil {
					me.mu.Unlock()
					if err == nil && run.ID != "" {
						_ = m.runner.Stop(run.ID)
					}
					return
				}

				st := &me.exec.Steps[item.idx]
				if err != nil {
					st.Status = StepFailed
					st.Error = err.Error()
					ended := now
					st.EndedAt = &ended
				} else {
					st.Status = StepRunning
					st.RunID = run.ID
					st.AgentID = run.AgentID
					started := run.StartedAt
					if started.IsZero() {
						started = now
					}
					st.StartedAt = &started
				}
				me.mu.Unlock()
			}()
		}
		launchWG.Wait()
	}

	// 4. Re-propagate skips (in case any spawn failed) and check if execution settled.
	me.mu.Lock()
	defer me.mu.Unlock()

	if me.cancelled {
		return true
	}

	propagateSkipsLocked(me)

	allDone := true
	anyFailed := false
	anyCancelled := false
	for _, st := range me.exec.Steps {
		switch st.Status {
		case StepPending, StepRunning:
			allDone = false
		case StepFailed:
			anyFailed = true
		case StepCancelled:
			anyCancelled = true
		}
	}

	if !allDone {
		return false
	}

	now := time.Now()
	switch {
	case anyFailed:
		me.exec.Status = StatusFailed
	case anyCancelled:
		me.exec.Status = StatusCancelled
	default:
		me.exec.Status = StatusCompleted
	}
	me.exec.EndedAt = &now
	return true
}

func (m *Manager) finalizeCancelled(me *managedExecution) {
	var activeRunIDs []string
	now := time.Now()

	me.mu.Lock()
	me.cancelled = true
	for i := range me.exec.Steps {
		st := &me.exec.Steps[i]
		if st.Status == StepRunning && st.RunID != "" {
			activeRunIDs = append(activeRunIDs, st.RunID)
		}
		if st.Status == StepRunning || st.Status == StepPending {
			st.Status = StepCancelled
			ended := now
			st.EndedAt = &ended
		}
	}
	if me.exec.Status == StatusRunning {
		me.exec.Status = StatusCancelled
	}
	if me.exec.EndedAt == nil {
		ended := now
		me.exec.EndedAt = &ended
	}
	me.mu.Unlock()

	for _, runID := range activeRunIDs {
		_ = m.runner.Stop(runID)
	}
}

func propagateSkipsLocked(me *managedExecution) {
	for {
		changed := false
		for i, step := range me.steps {
			if me.exec.Steps[i].Status != StepPending {
				continue
			}
			for _, depID := range step.DependsOn {
				depIdx := me.stepIndex[depID]
				depStatus := me.exec.Steps[depIdx].Status
				if depStatus == StepFailed || depStatus == StepCancelled || depStatus == StepSkipped {
					now := time.Now()
					me.exec.Steps[i].Status = StepSkipped
					me.exec.Steps[i].Error = fmt.Sprintf("skipped: dependency %q %s", depID, depStatus)
					me.exec.Steps[i].EndedAt = &now
					changed = true
					break
				}
			}
		}
		if !changed {
			break
		}
	}
}

func (m *Manager) collectPrevOutput(depRunIDs []string, depNames []string) string {
	if len(depRunIDs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(depRunIDs))
	for i, runID := range depRunIDs {
		if runID == "" {
			continue
		}
		chunk, ok := m.runner.GetOutput(runID, 0)
		if !ok || len(chunk.Lines) == 0 {
			continue
		}
		lines := chunk.Lines
		if len(lines) > prevOutputTailLines {
			lines = lines[len(lines)-prevOutputTailLines:]
		}
		body := strings.TrimSpace(strings.Join(lines, "\n"))
		if body == "" {
			continue
		}
		if len(depRunIDs) > 1 && i < len(depNames) && depNames[i] != "" {
			parts = append(parts, fmt.Sprintf("[%s]\n%s", depNames[i], body))
		} else {
			parts = append(parts, body)
		}
	}
	return strings.Join(parts, "\n\n")
}

func renderPrompt(tmpl, goal, prevOutput string) string {
	replacer := strings.NewReplacer(
		"{{goal}}", goal,
		"{{prev_output}}", prevOutput,
	)
	return strings.TrimSpace(replacer.Replace(tmpl))
}

func extractSummary(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	var tail []string
	for i := len(lines) - 1; i >= 0 && len(tail) < 3; i-- {
		s := strings.TrimSpace(lines[i])
		if s != "" {
			tail = append(tail, s)
		}
	}
	if len(tail) == 0 {
		return ""
	}
	// Reverse to restore chronological order.
	for i, j := 0, len(tail)-1; i < j; i, j = i+1, j-1 {
		tail[i], tail[j] = tail[j], tail[i]
	}
	joined := strings.Join(tail, " | ")
	return truncateRunes(joined, maxSummaryRunes)
}

func truncateRunes(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func resolveTemplate(req LaunchRequest, repoPath string) (PlaybookTemplate, error) {
	if req.Custom != nil {
		t := cloneTemplate(*req.Custom)
		t.ID = strings.TrimSpace(t.ID)
		if t.ID == "" {
			t.ID = "custom"
		}
		t.Name = strings.TrimSpace(t.Name)
		if t.Name == "" {
			t.Name = "Custom Playbook"
		}
		t.BuiltIn = false
		if t.Mode == "" && len(t.Steps) > 0 {
			t.Mode = inferMode(t.Steps)
		}
		return t, nil
	}

	tmplID := strings.TrimSpace(req.TemplateID)
	if tmplID == "" {
		return PlaybookTemplate{}, errors.New("template_id or custom playbook is required")
	}

	for _, t := range Templates(repoPath) {
		if t.ID == tmplID {
			return t, nil
		}
	}
	return PlaybookTemplate{}, fmt.Errorf("playbook template %q not found", tmplID)
}

// validateTemplate checks step validity, dependency existence, and rejects cycles.
func validateTemplate(t PlaybookTemplate) error {
	if len(t.Steps) == 0 {
		return errors.New("playbook must contain at least one step")
	}

	seen := make(map[string]int, len(t.Steps))
	for i, s := range t.Steps {
		id := strings.TrimSpace(s.ID)
		if id == "" {
			return fmt.Errorf("step at index %d has empty id", i)
		}
		if _, dup := seen[id]; dup {
			return fmt.Errorf("duplicate step id %q", id)
		}
		if strings.TrimSpace(s.Prompt) == "" {
			return fmt.Errorf("step %q has empty prompt", id)
		}
		seen[id] = i
	}

	// Build adjacency list and in-degree table for Kahn's cycle check.
	inDegree := make(map[string]int, len(t.Steps))
	dependents := make(map[string][]string, len(t.Steps))
	for _, s := range t.Steps {
		id := strings.TrimSpace(s.ID)
		if _, ok := inDegree[id]; !ok {
			inDegree[id] = 0
		}
		dupDep := make(map[string]struct{}, len(s.DependsOn))
		for _, rawDep := range s.DependsOn {
			dep := strings.TrimSpace(rawDep)
			if dep == id {
				return fmt.Errorf("dependency cycle detected: step %q depends on itself", id)
			}
			if _, ok := seen[dep]; !ok {
				return fmt.Errorf("step %q depends on unknown step %q", id, dep)
			}
			if _, already := dupDep[dep]; already {
				continue
			}
			dupDep[dep] = struct{}{}
			dependents[dep] = append(dependents[dep], id)
			inDegree[id]++
		}
	}

	queue := make([]string, 0, len(t.Steps))
	for _, s := range t.Steps {
		id := strings.TrimSpace(s.ID)
		if inDegree[id] == 0 {
			queue = append(queue, id)
		}
	}

	visited := 0
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		visited++
		for _, next := range dependents[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}

	if visited != len(t.Steps) {
		return errors.New("dependency cycle detected in playbook steps")
	}
	return nil
}

func cloneTemplate(t PlaybookTemplate) PlaybookTemplate {
	out := t
	if len(t.Steps) > 0 {
		out.Steps = make([]PlaybookStep, len(t.Steps))
		for i, s := range t.Steps {
			sc := s
			if len(s.DependsOn) > 0 {
				sc.DependsOn = append([]string(nil), s.DependsOn...)
			}
			out.Steps[i] = sc
		}
	}
	return out
}

func (me *managedExecution) snapshot() PlaybookExecution {
	me.mu.RLock()
	defer me.mu.RUnlock()

	cp := me.exec
	if me.exec.EndedAt != nil {
		t := *me.exec.EndedAt
		cp.EndedAt = &t
	}
	cp.Steps = make([]StepState, len(me.exec.Steps))
	for i, st := range me.exec.Steps {
		sc := st
		if st.StartedAt != nil {
			t := *st.StartedAt
			sc.StartedAt = &t
		}
		if st.EndedAt != nil {
			t := *st.EndedAt
			sc.EndedAt = &t
		}
		cp.Steps[i] = sc
	}
	return cp
}

func (m *Manager) nextID() string {
	n := m.seq.Add(1)
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("pb-%d-%s", n, hex.EncodeToString(b[:]))
}
