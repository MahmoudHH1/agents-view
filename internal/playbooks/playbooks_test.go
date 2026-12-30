package playbooks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/spawner"
)

// Compile-time verification that *spawner.Manager implements Runner.
var _ Runner = (*spawner.Manager)(nil)

type mockRunRecord struct {
	run    spawner.ManagedRun
	output []string
	req    spawner.SpawnRequest
}

type mockRunner struct {
	mu          sync.Mutex
	seq         atomic.Int64
	runs        map[string]*mockRunRecord
	spawnOrder  []string
	stoppedIDs  []string
	onSpawn     func(id string, req spawner.SpawnRequest)
	spawnErrFor func(req spawner.SpawnRequest) error
}

func newMockRunner() *mockRunner {
	return &mockRunner{
		runs: make(map[string]*mockRunRecord),
	}
}

func (r *mockRunner) Spawn(req spawner.SpawnRequest) (spawner.ManagedRun, error) {
	if r.spawnErrFor != nil {
		if err := r.spawnErrFor(req); err != nil {
			return spawner.ManagedRun{}, err
		}
	}

	n := r.seq.Add(1)
	id := fmt.Sprintf("run-%d", n)
	now := time.Now()
	run := spawner.ManagedRun{
		ID:        id,
		AgentID:   "managed-" + id,
		AgentKind: req.AgentKind,
		RepoPath:  req.RepoPath,
		Branch:    req.BranchName,
		Prompt:    req.Prompt,
		Model:     req.Model,
		Status:    spawner.StatusRunning,
		StartedAt: now,
	}

	r.mu.Lock()
	r.runs[id] = &mockRunRecord{run: run, req: req}
	r.spawnOrder = append(r.spawnOrder, id)
	cb := r.onSpawn
	r.mu.Unlock()

	if cb != nil {
		cb(id, req)
	}
	return run, nil
}

func (r *mockRunner) Get(id string) (spawner.ManagedRun, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.runs[id]
	if !ok {
		return spawner.ManagedRun{}, false
	}
	return rec.run, true
}

func (r *mockRunner) GetOutput(id string, since int) (spawner.OutputChunk, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.runs[id]
	if !ok {
		return spawner.OutputChunk{}, false
	}
	if since < 0 {
		since = 0
	}
	if since > len(rec.output) {
		since = len(rec.output)
	}
	lines := make([]string, len(rec.output)-since)
	copy(lines, rec.output[since:])
	return spawner.OutputChunk{
		RunID:     id,
		Status:    rec.run.Status,
		FromIndex: since,
		NextIndex: len(rec.output),
		Lines:     lines,
	}, true
}

func (r *mockRunner) Stop(id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.runs[id]
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}
	r.stoppedIDs = append(r.stoppedIDs, id)
	if rec.run.Status == spawner.StatusRunning {
		now := time.Now()
		rec.run.Status = spawner.StatusStopped
		rec.run.EndedAt = &now
	}
	return nil
}

func (r *mockRunner) finishRun(id, status, errMsg string, lines []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	rec, ok := r.runs[id]
	if !ok {
		return
	}
	now := time.Now()
	rec.output = append([]string(nil), lines...)
	rec.run.Status = status
	rec.run.Error = errMsg
	rec.run.EndedAt = &now
	if status == spawner.StatusExited {
		code := 0
		rec.run.ExitCode = &code
	} else if status == spawner.StatusError {
		code := 1
		rec.run.ExitCode = &code
	}
}

func (r *mockRunner) spawnCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.spawnOrder)
}

func (r *mockRunner) requestFor(id string) spawner.SpawnRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.runs[id].req
}

func (r *mockRunner) stoppedSnapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.stoppedIDs...)
}

func waitForCondition(t *testing.T, timeout time.Duration, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func TestBuiltInTemplates(t *testing.T) {
	tmpls := BuiltInTemplates()
	if len(tmpls) != 4 {
		t.Fatalf("expected 4 built-in templates, got %d", len(tmpls))
	}

	byID := make(map[string]PlaybookTemplate, len(tmpls))
	for _, tmpl := range tmpls {
		if !tmpl.BuiltIn {
			t.Errorf("template %q should have BuiltIn=true", tmpl.ID)
		}
		if err := validateTemplate(tmpl); err != nil {
			t.Errorf("built-in template %q failed validation: %v", tmpl.ID, err)
		}
		byID[tmpl.ID] = tmpl
	}

	pr := byID["pr-review-squad"]
	if pr.Mode != "parallel" || len(pr.Steps) != 3 {
		t.Errorf("pr-review-squad unexpected: mode=%q steps=%d", pr.Mode, len(pr.Steps))
	}
	for _, s := range pr.Steps {
		if !s.UseWorktree {
			t.Errorf("pr-review-squad step %q should use worktree", s.ID)
		}
	}

	fp := byID["feature-pipeline"]
	if fp.Mode != "pipeline" || len(fp.Steps) != 3 {
		t.Errorf("feature-pipeline unexpected: mode=%q steps=%d", fp.Mode, len(fp.Steps))
	}
	if fp.Steps[0].ID != "arch" || fp.Steps[1].ID != "impl" {
		t.Errorf("feature-pipeline step IDs mismatch: %+v", fp.Steps)
	}
	if len(fp.Steps[1].DependsOn) != 1 || fp.Steps[1].DependsOn[0] != "arch" {
		t.Errorf("feature-pipeline impl depends_on mismatch: %+v", fp.Steps[1].DependsOn)
	}
	if len(fp.Steps[2].DependsOn) != 1 || fp.Steps[2].DependsOn[0] != "impl" {
		t.Errorf("feature-pipeline test-fix depends_on mismatch: %+v", fp.Steps[2].DependsOn)
	}

	if _, ok := byID["bug-hunt-duo"]; !ok {
		t.Errorf("missing bug-hunt-duo template")
	}
	if _, ok := byID["docs-and-tests"]; !ok {
		t.Errorf("missing docs-and-tests template")
	}
}

func TestParallelThreeStepLaunch(t *testing.T) {
	runner := newMockRunner()
	mgr := NewManager(runner)
	mgr.pollInterval = 10 * time.Millisecond
	defer mgr.Shutdown()

	exec, err := mgr.Launch(LaunchRequest{
		TemplateID: "pr-review-squad",
		RepoPath:   "/repo/demo",
		Goal:       "Review PR #42 auth refactor",
		AgentKind:  model.KindCodex,
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}
	if exec.Status != StatusRunning {
		t.Fatalf("expected initial status running, got %q", exec.Status)
	}

	// All 3 steps must be spawned concurrently before any of them finishes.
	waitForCondition(t, 2*time.Second, func() bool {
		return runner.spawnCount() == 3
	}, "all 3 parallel steps to spawn")

	mid, ok := mgr.GetExecution(exec.ID)
	if !ok {
		t.Fatalf("GetExecution returned false")
	}
	for _, st := range mid.Steps {
		if st.Status != StepRunning {
			t.Fatalf("expected step %q running concurrently, got %q", st.StepID, st.Status)
		}
		req := runner.requestFor(st.RunID)
		if req.AgentKind != model.KindCodex {
			t.Errorf("expected agent kind override codex, got %q", req.AgentKind)
		}
		if req.UseWorktree == nil || !*req.UseWorktree {
			t.Errorf("expected UseWorktree=true for step %q", st.StepID)
		}
		if !strings.Contains(req.Prompt, "Review PR #42 auth refactor") {
			t.Errorf("prompt missing goal substitution for step %q: %q", st.StepID, req.Prompt)
		}
	}

	// Complete all 3 runs with output lines.
	for _, st := range mid.Steps {
		runner.finishRun(st.RunID, spawner.StatusExited, "", []string{
			"Scanning files...",
			"Findings for " + st.StepID + ": all clear",
		})
	}

	waitForCondition(t, 2*time.Second, func() bool {
		cur, _ := mgr.GetExecution(exec.ID)
		return cur.Status == StatusCompleted
	}, "parallel execution completion")

	final, _ := mgr.GetExecution(exec.ID)
	if final.EndedAt == nil {
		t.Errorf("expected EndedAt to be set")
	}
	for _, st := range final.Steps {
		if st.Status != StepCompleted {
			t.Errorf("step %q expected completed, got %q", st.StepID, st.Status)
		}
		if !strings.Contains(st.Summary, "Findings for "+st.StepID) {
			t.Errorf("step %q summary missing final output: %q", st.StepID, st.Summary)
		}
	}

	list := mgr.ListExecutions()
	if len(list) != 1 || list[0].ID != exec.ID {
		t.Errorf("ListExecutions unexpected: %+v", list)
	}
}

func TestSequentialDAGAndPrevOutputPropagation(t *testing.T) {
	runner := newMockRunner()
	mgr := NewManager(runner)
	mgr.pollInterval = 10 * time.Millisecond
	defer mgr.Shutdown()

	exec, err := mgr.Launch(LaunchRequest{
		TemplateID: "feature-pipeline",
		RepoPath:   "/repo/app",
		Goal:       "Add webhook retries",
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}

	// Stage 1: only "arch" should spawn first.
	waitForCondition(t, 2*time.Second, func() bool {
		cur, _ := mgr.GetExecution(exec.ID)
		return cur.Steps[0].Status == StepRunning
	}, "arch step running")

	time.Sleep(30 * time.Millisecond)
	if runner.spawnCount() != 1 {
		t.Fatalf("expected only 1 spawned step while arch is running, got %d", runner.spawnCount())
	}

	// Produce 40 lines from arch so we verify only the last 30 lines are forwarded.
	archLines := make([]string, 40)
	for i := 0; i < 40; i++ {
		archLines[i] = fmt.Sprintf("arch-line-%02d", i+1)
	}
	cur, _ := mgr.GetExecution(exec.ID)
	runner.finishRun(cur.Steps[0].RunID, spawner.StatusExited, "", archLines)

	// Stage 2: "impl" should now spawn with arch's last 30 lines in {{prev_output}}.
	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Steps[1].Status == StepRunning
	}, "impl step running")

	cur, _ = mgr.GetExecution(exec.ID)
	if cur.Steps[2].Status != StepPending {
		t.Fatalf("expected test-fix still pending, got %q", cur.Steps[2].Status)
	}
	implReq := runner.requestFor(cur.Steps[1].RunID)
	if strings.Contains(implReq.Prompt, "arch-line-01") || strings.Contains(implReq.Prompt, "arch-line-10") {
		t.Errorf("impl prompt should only contain last 30 lines, found older line in:\n%s", implReq.Prompt)
	}
	if !strings.Contains(implReq.Prompt, "arch-line-11") || !strings.Contains(implReq.Prompt, "arch-line-40") {
		t.Errorf("impl prompt missing tail 30 lines from arch:\n%s", implReq.Prompt)
	}
	if !strings.Contains(implReq.Prompt, "Add webhook retries") {
		t.Errorf("impl prompt missing goal:\n%s", implReq.Prompt)
	}

	runner.finishRun(cur.Steps[1].RunID, spawner.StatusExited, "", []string{
		"Edited internal/webhook/retry.go",
		"Implemented exponential backoff",
	})

	// Stage 3: "test-fix" should spawn with impl's output.
	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Steps[2].Status == StepRunning
	}, "test-fix step running")

	cur, _ = mgr.GetExecution(exec.ID)
	testReq := runner.requestFor(cur.Steps[2].RunID)
	if !strings.Contains(testReq.Prompt, "Implemented exponential backoff") {
		t.Errorf("test-fix prompt missing impl prev_output:\n%s", testReq.Prompt)
	}

	runner.finishRun(cur.Steps[2].RunID, spawner.StatusExited, "", []string{"PASS: all 12 tests green"})

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Status == StatusCompleted
	}, "pipeline completion")

	final, _ := mgr.GetExecution(exec.ID)
	for _, st := range final.Steps {
		if st.Status != StepCompleted {
			t.Errorf("expected step %q completed, got %q", st.StepID, st.Status)
		}
	}
}

func TestDependencyFailureShortCircuitsToSkipped(t *testing.T) {
	runner := newMockRunner()
	mgr := NewManager(runner)
	mgr.pollInterval = 10 * time.Millisecond
	defer mgr.Shutdown()

	exec, err := mgr.Launch(LaunchRequest{
		TemplateID: "feature-pipeline",
		RepoPath:   "/repo/app",
		Goal:       "Refactor database driver",
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Steps[0].Status == StepRunning
	}, "arch step running")

	cur, _ := mgr.GetExecution(exec.ID)
	runner.finishRun(cur.Steps[0].RunID, spawner.StatusError, "exit status 1", []string{"fatal: syntax error"})

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Status == StatusFailed
	}, "execution to fail after arch error")

	final, _ := mgr.GetExecution(exec.ID)
	if final.Steps[0].Status != StepFailed {
		t.Errorf("expected arch failed, got %q", final.Steps[0].Status)
	}
	if final.Steps[1].Status != StepSkipped {
		t.Errorf("expected impl skipped, got %q", final.Steps[1].Status)
	}
	if final.Steps[2].Status != StepSkipped {
		t.Errorf("expected test-fix skipped, got %q", final.Steps[2].Status)
	}
	if runner.spawnCount() != 1 {
		t.Errorf("downstream steps should never have spawned; spawnCount=%d", runner.spawnCount())
	}
}

func TestCancelStopsActiveRuns(t *testing.T) {
	runner := newMockRunner()
	mgr := NewManager(runner)
	mgr.pollInterval = 10 * time.Millisecond
	defer mgr.Shutdown()

	exec, err := mgr.Launch(LaunchRequest{
		TemplateID: "bug-hunt-duo",
		RepoPath:   "/repo/app",
		Goal:       "Fix memory leak in cache",
	})
	if err != nil {
		t.Fatalf("Launch failed: %v", err)
	}

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Steps[0].Status == StepRunning
	}, "investigate step running")

	cur, _ := mgr.GetExecution(exec.ID)
	activeRunID := cur.Steps[0].RunID

	if err := mgr.Cancel(exec.ID); err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}

	final, ok := mgr.GetExecution(exec.ID)
	if !ok {
		t.Fatalf("GetExecution returned false")
	}
	if final.Status != StatusCancelled {
		t.Errorf("expected execution status cancelled, got %q", final.Status)
	}
	if final.EndedAt == nil {
		t.Errorf("expected EndedAt to be populated on cancel")
	}
	for _, st := range final.Steps {
		if st.Status != StepCancelled {
			t.Errorf("expected step %q cancelled, got %q", st.StepID, st.Status)
		}
	}

	stopped := runner.stoppedSnapshot()
	found := false
	for _, id := range stopped {
		if id == activeRunID {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected runner.Stop(%q) to be called; stopped=%v", activeRunID, stopped)
	}

	// Second cancel should error since execution is no longer running.
	if err := mgr.Cancel(exec.ID); err == nil {
		t.Errorf("expected error cancelling an already-cancelled execution")
	}
}

func TestCycleAndValidationRejection(t *testing.T) {
	runner := newMockRunner()
	mgr := NewManager(runner)
	defer mgr.Shutdown()

	cases := []struct {
		name  string
		steps []PlaybookStep
	}{
		{
			name: "two-node cycle",
			steps: []PlaybookStep{
				{ID: "a", Name: "A", Prompt: "do a", DependsOn: []string{"b"}},
				{ID: "b", Name: "B", Prompt: "do b", DependsOn: []string{"a"}},
			},
		},
		{
			name: "three-node cycle with root",
			steps: []PlaybookStep{
				{ID: "root", Name: "Root", Prompt: "start"},
				{ID: "a", Name: "A", Prompt: "a", DependsOn: []string{"root", "c"}},
				{ID: "b", Name: "B", Prompt: "b", DependsOn: []string{"a"}},
				{ID: "c", Name: "C", Prompt: "c", DependsOn: []string{"b"}},
			},
		},
		{
			name: "self dependency",
			steps: []PlaybookStep{
				{ID: "self", Name: "Self", Prompt: "loop", DependsOn: []string{"self"}},
			},
		},
		{
			name: "unknown dependency",
			steps: []PlaybookStep{
				{ID: "a", Name: "A", Prompt: "a", DependsOn: []string{"missing"}},
			},
		},
		{
			name:  "empty steps",
			steps: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := mgr.Launch(LaunchRequest{
				RepoPath: "/repo/test",
				Goal:     "test validation",
				Custom: &PlaybookTemplate{
					ID:    "bad-" + tc.name,
					Name:  "Bad Playbook",
					Steps: tc.steps,
				},
			})
			if err == nil {
				t.Fatalf("expected Launch error for %s, got nil", tc.name)
			}
		})
	}
}

func TestCustomRepoPlaybooksLoading(t *testing.T) {
	tmpRepo := t.TempDir()
	cfgDir := filepath.Join(tmpRepo, ".agents-view")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	customJSON := `[
  {
    "id": "release-squad",
    "name": "Release Squad",
    "description": "Prepare changelog and verify build in parallel, then tag release.",
    "steps": [
      {
        "id": "changelog",
        "name": "Changelog Author",
        "agent_kind": "claude",
        "prompt": "Generate changelog for {{goal}}",
        "use_worktree": true
      },
      {
        "id": "verify",
        "name": "Build Verifier",
        "agent_kind": "codex",
        "prompt": "Run full release verification for {{goal}}",
        "use_worktree": true
      },
      {
        "id": "publish",
        "name": "Release Notes Summarizer",
        "agent_kind": "claude",
        "prompt": "Combine outputs for {{goal}}:\n{{prev_output}}",
        "depends_on": ["changelog", "verify"],
        "use_worktree": false
      }
    ]
  }
]`
	if err := os.WriteFile(filepath.Join(cfgDir, "playbooks.json"), []byte(customJSON), 0o644); err != nil {
		t.Fatalf("write playbooks.json: %v", err)
	}

	tmpls := Templates(tmpRepo)
	if len(tmpls) != 5 {
		t.Fatalf("expected 5 templates (4 built-in + 1 custom), got %d", len(tmpls))
	}

	var custom *PlaybookTemplate
	for i := range tmpls {
		if tmpls[i].ID == "release-squad" {
			custom = &tmpls[i]
			break
		}
	}
	if custom == nil {
		t.Fatalf("custom playbook release-squad not loaded")
	}
	if custom.BuiltIn {
		t.Errorf("custom playbook should have BuiltIn=false")
	}
	if custom.Mode != "hybrid" {
		t.Errorf("expected inferred mode hybrid, got %q", custom.Mode)
	}

	// Launch the custom playbook loaded from disk and verify hybrid fan-in execution!
	runner := newMockRunner()
	mgr := NewManager(runner)
	mgr.pollInterval = 10 * time.Millisecond
	defer mgr.Shutdown()

	exec, err := mgr.Launch(LaunchRequest{
		TemplateID: "release-squad",
		RepoPath:   tmpRepo,
		Goal:       "v2.0.0",
	})
	if err != nil {
		t.Fatalf("Launch custom playbook failed: %v", err)
	}

	waitForCondition(t, 2*time.Second, func() bool {
		return runner.spawnCount() == 2
	}, "2 parallel root steps of custom hybrid playbook")

	cur, _ := mgr.GetExecution(exec.ID)
	runner.finishRun(cur.Steps[0].RunID, spawner.StatusExited, "", []string{"changelog-ready"})
	runner.finishRun(cur.Steps[1].RunID, spawner.StatusExited, "", []string{"build-green"})

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Steps[2].Status == StepRunning
	}, "fan-in publish step running")

	cur, _ = mgr.GetExecution(exec.ID)
	pubReq := runner.requestFor(cur.Steps[2].RunID)
	if !strings.Contains(pubReq.Prompt, "changelog-ready") || !strings.Contains(pubReq.Prompt, "build-green") {
		t.Errorf("fan-in prompt missing both upstream outputs:\n%s", pubReq.Prompt)
	}

	runner.finishRun(cur.Steps[2].RunID, spawner.StatusExited, "", []string{"release notes finalized"})

	waitForCondition(t, 2*time.Second, func() bool {
		c, _ := mgr.GetExecution(exec.ID)
		return c.Status == StatusCompleted
	}, "custom hybrid playbook completion")
}
