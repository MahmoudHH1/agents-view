package spawner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mahmoud/agents-view/internal/model"
)

type recordingIngestor struct {
	mu     sync.Mutex
	events []model.HookEvent
}

func (r *recordingIngestor) IngestHook(h model.HookEvent) model.ActivityEvent {
	r.mu.Lock()
	r.events = append(r.events, h)
	r.mu.Unlock()
	return model.ActivityEvent{
		AgentID:   h.AgentID,
		AgentName: h.AgentName,
		AgentKind: h.AgentKind,
		Type:      h.Type,
		Summary:   h.Summary,
	}
}

func (r *recordingIngestor) snapshot() []model.HookEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := make([]model.HookEvent, len(r.events))
	copy(cp, r.events)
	return cp
}

func initTestGitRepo(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	repo := filepath.Join(base, "demo-repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	runCmd := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runCmd("init")
	runCmd("config", "user.name", "Agents View Test")
	runCmd("config", "user.email", "test@agents-view.local")
	if err := os.WriteFile(filepath.Join(repo, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatalf("write README: %v", err)
	}
	runCmd("add", "README.md")
	runCmd("commit", "-m", "initial commit")
	return repo
}

func waitForCondition(t *testing.T, timeout time.Duration, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for: %s", desc)
}

func boolPtr(b bool) *bool { return &b }

func TestSpawnWorktreeInteractiveIOAndCleanup(t *testing.T) {
	repo := initTestGitRepo(t)
	ing := &recordingIngestor{}
	mgr := NewManager(ing)
	defer mgr.Shutdown()

	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `echo hello && read line && echo "got:$line"`,
		BranchName:  "feat/io-test",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}

	if run.Status != StatusRunning {
		t.Fatalf("expected status %q, got %q", StatusRunning, run.Status)
	}
	if run.PID <= 0 {
		t.Fatalf("expected positive PID, got %d", run.PID)
	}
	if run.WorktreePath == "" {
		t.Fatalf("expected isolated WorktreePath to be set")
	}
	if filepath.Base(filepath.Dir(run.WorktreePath)) != worktreesDirName {
		t.Fatalf("expected worktree inside %s, got %s", worktreesDirName, run.WorktreePath)
	}
	if _, err := os.Stat(run.WorktreePath); err != nil {
		t.Fatalf("expected worktree directory to exist: %v", err)
	}
	if !strings.HasPrefix(run.Branch, "av/feat-io-test-") {
		t.Fatalf("unexpected branch name %q", run.Branch)
	}

	// Verify Get, GetByAgentID, and List
	if got, ok := mgr.Get(run.ID); !ok || got.ID != run.ID {
		t.Fatalf("Get(%q) failed: ok=%v", run.ID, ok)
	}
	if got, ok := mgr.GetByAgentID(run.AgentID); !ok || got.ID != run.ID {
		t.Fatalf("GetByAgentID(%q) failed: ok=%v", run.AgentID, ok)
	}
	if list := mgr.List(); len(list) != 1 || list[0].ID != run.ID {
		t.Fatalf("List() returned unexpected runs: %+v", list)
	}

	// Wait until "hello" appears in output
	var nextIdx int
	waitForCondition(t, 5*time.Second, "output contains hello", func() bool {
		chunk, ok := mgr.GetOutput(run.ID, 0)
		if !ok {
			return false
		}
		for _, line := range chunk.Lines {
			if line == "hello" {
				nextIdx = chunk.NextIndex
				return true
			}
		}
		return false
	})

	// CleanupWorktree must refuse while running
	if _, err := mgr.CleanupWorktree(run.ID, true); err == nil {
		t.Fatalf("expected CleanupWorktree to refuse while run is running")
	}

	// Send live stdin input
	if err := mgr.SendInput(run.ID, "world"); err != nil {
		t.Fatalf("SendInput failed: %v", err)
	}

	// Wait for process to exit cleanly with code 0
	waitForCondition(t, 5*time.Second, "run exits cleanly", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	finalRun, ok := mgr.Get(run.ID)
	if !ok {
		t.Fatalf("Get after exit failed")
	}
	if finalRun.ExitCode == nil || *finalRun.ExitCode != 0 {
		t.Fatalf("expected exit code 0, got %v", finalRun.ExitCode)
	}
	if finalRun.EndedAt == nil {
		t.Fatalf("expected EndedAt to be set")
	}

	// Verify incremental GetOutput received "got:world"
	chunk, ok := mgr.GetOutput(run.ID, nextIdx)
	if !ok {
		t.Fatalf("GetOutput failed")
	}
	foundGotWorld := false
	for _, line := range chunk.Lines {
		if line == "got:world" {
			foundGotWorld = true
			break
		}
	}
	if !foundGotWorld {
		full, _ := mgr.GetOutput(run.ID, 0)
		t.Fatalf("expected incremental output to contain 'got:world', got chunk=%+v full=%+v", chunk, full)
	}

	// Verify SendInput rejects finished run
	if err := mgr.SendInput(run.ID, "late"); err == nil {
		t.Fatalf("expected SendInput to fail on exited run")
	}

	// Verify HookEvents were ingested (at least spawn + completion)
	events := ing.snapshot()
	if len(events) < 2 {
		t.Fatalf("expected at least 2 hook events, got %d", len(events))
	}
	if events[0].Tool != "spawn" || events[0].AgentID != run.AgentID {
		t.Fatalf("unexpected initial hook event: %+v", events[0])
	}
	lastEv := events[len(events)-1]
	if lastEv.State != model.StateIdle || lastEv.ExitCode == nil || *lastEv.ExitCode != 0 {
		t.Fatalf("unexpected final hook event: %+v", lastEv)
	}

	// Cleanup worktree and delete branch; verify main repo remains untouched
	wtPath := run.WorktreePath
	res, err := mgr.CleanupWorktree(run.ID, true)
	if err != nil {
		t.Fatalf("CleanupWorktree failed: %v", err)
	}
	if !res.OK {
		t.Fatalf("expected CleanupResult.OK=true, got %+v", res)
	}
	if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
		t.Fatalf("expected worktree %s to be removed, stat err=%v", wtPath, err)
	}
	if _, err := os.Stat(filepath.Join(repo, "README.md")); err != nil {
		t.Fatalf("main repo README.md should remain intact: %v", err)
	}
}

func TestStopLongRunningProcess(t *testing.T) {
	repo := initTestGitRepo(t)
	ing := &recordingIngestor{}
	mgr := NewManager(ing)
	defer mgr.Shutdown()

	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      "sleep 30",
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}
	if run.WorktreePath != "" {
		t.Fatalf("expected no worktree when UseWorktree=false, got %q", run.WorktreePath)
	}

	if err := mgr.Stop(run.ID); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	waitForCondition(t, 5*time.Second, "stopped process terminates", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusStopped
	})

	stopped, _ := mgr.Get(run.ID)
	if stopped.EndedAt == nil {
		t.Fatalf("expected EndedAt to be set after Stop")
	}
}

func TestMergeWorktreeGuardsAndCleanMerge(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	// Create a run that leaves an uncommitted file first
	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `echo "draft" > feature.txt`,
		BranchName:  "merge-test",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}

	waitForCondition(t, 5*time.Second, "draft run finishes", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	// MergeWorktree should refuse because of uncommitted changes
	if res, err := mgr.MergeWorktree(run.ID); err == nil || res.OK {
		t.Fatalf("expected MergeWorktree to refuse uncommitted changes, got res=%+v err=%v", res, err)
	}

	// Commit the change inside the worktree
	if out, err := runGit(run.WorktreePath, "add", "feature.txt"); err != nil {
		t.Fatalf("git add in worktree failed: %v (%s)", err, out)
	}
	if out, err := runGit(run.WorktreePath, "commit", "-m", "add feature.txt"); err != nil {
		t.Fatalf("git commit in worktree failed: %v (%s)", err, out)
	}

	// Now MergeWorktree should succeed cleanly
	mergeRes, err := mgr.MergeWorktree(run.ID)
	if err != nil || !mergeRes.OK {
		t.Fatalf("expected MergeWorktree to succeed, got res=%+v err=%v", mergeRes, err)
	}
	data, err := os.ReadFile(filepath.Join(repo, "feature.txt"))
	if err != nil {
		t.Fatalf("expected feature.txt merged into main repo: %v", err)
	}
	if strings.TrimSpace(string(data)) != "draft" {
		t.Fatalf("unexpected merged file content: %q", string(data))
	}

	if _, err := mgr.CleanupWorktree(run.ID, true); err != nil {
		t.Fatalf("CleanupWorktree after merge failed: %v", err)
	}
}

func TestRingBufferOverflowOffset(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	total := maxOutputLines + 50
	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      fmt.Sprintf(`i=1; while [ "$i" -le %d ]; do echo "line-$i"; i=$((i+1)); done`, total),
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Spawn failed: %v", err)
	}

	waitForCondition(t, 5*time.Second, "ring buffer test exits", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	chunk, ok := mgr.GetOutput(run.ID, 0)
	if !ok {
		t.Fatalf("GetOutput failed")
	}
	if chunk.FromIndex != 50 || chunk.NextIndex != total || len(chunk.Lines) != maxOutputLines {
		t.Fatalf("unexpected ring buffer chunk: from=%d next=%d len=%d", chunk.FromIndex, chunk.NextIndex, len(chunk.Lines))
	}
	if chunk.Lines[0] != "line-51" || chunk.Lines[len(chunk.Lines)-1] != fmt.Sprintf("line-%d", total) {
		t.Fatalf("unexpected boundary lines: first=%q last=%q", chunk.Lines[0], chunk.Lines[len(chunk.Lines)-1])
	}
}
