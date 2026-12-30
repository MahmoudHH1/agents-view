package spawner

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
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

func TestSpawnUsePTYPreservesANSI(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `printf '\033[32mgreen-ok\033[0m\n'; echo "TERM=$TERM CLICOLOR_FORCE=$CLICOLOR_FORCE"`,
		UseWorktree: boolPtr(false),
		UsePTY:      boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn with UsePTY=true failed: %v", err)
	}

	waitForCondition(t, 5*time.Second, "PTY ANSI run exits", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	chunk, ok := mgr.GetOutput(run.ID, 0)
	if !ok {
		t.Fatalf("GetOutput failed")
	}

	wantANSI := "\x1b[32mgreen-ok\x1b[0m"
	foundANSI := false
	foundEnv := false
	for _, line := range chunk.Lines {
		if strings.Contains(line, wantANSI) {
			foundANSI = true
		}
		if strings.Contains(line, "TERM=xterm-256color") && strings.Contains(line, "CLICOLOR_FORCE=1") {
			foundEnv = true
		}
	}
	if !foundANSI {
		t.Fatalf("expected raw ANSI sequence %q in output, got lines=%q (pty_active=%v)", wantANSI, chunk.Lines, run.PTYActive)
	}
	if !foundEnv {
		t.Fatalf("expected TERM=xterm-256color and CLICOLOR_FORCE=1 in output, got lines=%q", chunk.Lines)
	}

	// If real PTY is active on this host, verify interactive SendInput and 100x32 window size.
	if run.PTYActive {
		interactive, err := mgr.Spawn(SpawnRequest{
			AgentKind:   model.KindCustom,
			RepoPath:    repo,
			Prompt:      `stty size; echo ready; read line; echo "pty-got:$line"`,
			UseWorktree: boolPtr(false),
			UsePTY:      boolPtr(true),
		})
		if err != nil {
			t.Fatalf("Spawn interactive PTY failed: %v", err)
		}
		if !interactive.PTYActive {
			t.Fatalf("expected interactive.PTYActive=true")
		}

		waitForCondition(t, 5*time.Second, "PTY interactive ready", func() bool {
			c, ok := mgr.GetOutput(interactive.ID, 0)
			if !ok {
				return false
			}
			for _, line := range c.Lines {
				if strings.TrimSpace(line) == "ready" {
					return true
				}
			}
			return false
		})

		if err := mgr.SendInput(interactive.ID, "hello-pty"); err != nil {
			t.Fatalf("SendInput over PTY failed: %v", err)
		}

		waitForCondition(t, 5*time.Second, "PTY interactive exits", func() bool {
			r, ok := mgr.Get(interactive.ID)
			return ok && r.Status == StatusExited
		})

		out, _ := mgr.GetOutput(interactive.ID, 0)
		foundSize := false
		foundReply := false
		for _, line := range out.Lines {
			if strings.Contains(line, "32 100") {
				foundSize = true
			}
			if strings.Contains(line, "pty-got:hello-pty") {
				foundReply = true
			}
		}
		if !foundSize {
			t.Fatalf("expected 32x100 PTY winsize ('32 100'), got lines=%q", out.Lines)
		}
		if !foundReply {
			t.Fatalf("expected 'pty-got:hello-pty' from PTY SendInput, got lines=%q", out.Lines)
		}
	}
}

func TestSpawnUsePTYFallbackToPipes(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	origOpenPTY := openPTYFunc
	openPTYFunc = func() (*os.File, *os.File, error) {
		return nil, nil, errors.New("simulated /dev/ptmx unavailable")
	}
	defer func() { openPTYFunc = origOpenPTY }()

	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `printf '\033[32mgreen-ok\033[0m\n'; echo "TERM=$TERM CLICOLOR_FORCE=$CLICOLOR_FORCE"`,
		UseWorktree: boolPtr(false),
		UsePTY:      boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn with PTY fallback failed: %v", err)
	}
	if run.PTYActive {
		t.Fatalf("expected PTYActive=false when openPTY fails")
	}

	waitForCondition(t, 5*time.Second, "PTY fallback run exits", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	chunk, ok := mgr.GetOutput(run.ID, 0)
	if !ok {
		t.Fatalf("GetOutput failed")
	}
	foundANSI := false
	for _, line := range chunk.Lines {
		if strings.Contains(line, "\x1b[32mgreen-ok\x1b[0m") {
			foundANSI = true
			break
		}
	}
	if !foundANSI {
		t.Fatalf("expected ANSI output to survive pipe fallback, got lines=%q", chunk.Lines)
	}
}

func TestCreatePRAndCheckPRStatusFallback(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	// Missing run returns error
	if _, err := mgr.CreatePR("missing", "", ""); err == nil {
		t.Fatalf("expected CreatePR to fail for missing run")
	}
	if _, err := mgr.CheckPRStatus("missing"); err == nil {
		t.Fatalf("expected CheckPRStatus to fail for missing run")
	}

	// Run without worktree cannot open a PR
	noWT, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `echo "no worktree"`,
		UseWorktree: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("Spawn without worktree failed: %v", err)
	}
	waitForCondition(t, 5*time.Second, "no-worktree run exits", func() bool {
		r, ok := mgr.Get(noWT.ID)
		return ok && r.Status == StatusExited
	})
	if res, err := mgr.CreatePR(noWT.ID, "", ""); err == nil || res.OK {
		t.Fatalf("expected CreatePR to reject run without worktree, got res=%+v err=%v", res, err)
	}

	// Worktree run with a commit and no git origin remote -> graceful fallback
	run, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `echo "feature" > pr_test.txt && git add pr_test.txt && git commit -m "add pr_test"`,
		BranchName:  "pr-fallback",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn worktree run failed: %v", err)
	}
	waitForCondition(t, 5*time.Second, "worktree commit run exits", func() bool {
		r, ok := mgr.Get(run.ID)
		return ok && r.Status == StatusExited
	})

	prRes, err := mgr.CreatePR(run.ID, "", "")
	if err != nil {
		t.Fatalf("expected CreatePR graceful fallback (nil err), got err=%v", err)
	}
	if prRes.OK {
		t.Fatalf("expected PRResult.OK=false without remote/gh, got %+v", prRes)
	}
	if prRes.Branch != run.Branch {
		t.Fatalf("expected branch %q, got %q", run.Branch, prRes.Branch)
	}
	if !strings.Contains(prRes.Command, "git push -u origin") || !strings.Contains(prRes.Command, "gh pr create") {
		t.Fatalf("expected suggested terminal command, got %q", prRes.Command)
	}

	ciRes, err := mgr.CheckPRStatus(run.ID)
	if err != nil {
		t.Fatalf("expected CheckPRStatus graceful fallback (nil err), got err=%v", err)
	}
	if ciRes.OK || ciRes.Status != "unavailable" || ciRes.Branch != run.Branch {
		t.Fatalf("unexpected CIStatusResult fallback: %+v", ciRes)
	}

	// Verify computeCIStatus aggregation rules
	if got := computeCIStatus([]CICheck{{Name: "build", State: "SUCCESS"}}); got != "passing" {
		t.Fatalf("expected passing, got %q", got)
	}
	if got := computeCIStatus([]CICheck{{Name: "build", State: "SUCCESS"}, {Name: "lint", State: "IN_PROGRESS"}}); got != "pending" {
		t.Fatalf("expected pending, got %q", got)
	}
	if got := computeCIStatus([]CICheck{{Name: "lint", State: "PENDING"}, {Name: "test", State: "COMPLETED", Conclusion: "FAILURE"}}); got != "failing" {
		t.Fatalf("expected failing, got %q", got)
	}

	if _, err := mgr.CleanupWorktree(run.ID, true); err != nil {
		t.Fatalf("CleanupWorktree failed: %v", err)
	}
}

func TestAutoFixCISpawnsInsideExistingWorktree(t *testing.T) {
	repo := initTestGitRepo(t)
	mgr := NewManager(nil)
	defer mgr.Shutdown()

	origRun, err := mgr.Spawn(SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repo,
		Prompt:      `echo "initial work" > app.txt`,
		BranchName:  "ci-fix-test",
		UseWorktree: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("Spawn original run failed: %v", err)
	}
	waitForCondition(t, 5*time.Second, "original run exits", func() bool {
		r, ok := mgr.Get(origRun.ID)
		return ok && r.Status == StatusExited
	})

	failureLog := "FAIL TestAuth: expected 200 got 401"
	fixRun, err := mgr.AutoFixCI(origRun.ID, failureLog)
	if err != nil {
		t.Fatalf("AutoFixCI failed: %v", err)
	}
	if fixRun.ID == origRun.ID {
		t.Fatalf("expected AutoFixCI to spawn a new run ID")
	}
	if fixRun.AgentKind != model.KindCustom {
		t.Fatalf("expected AgentKind=%q, got %q", model.KindCustom, fixRun.AgentKind)
	}
	if fixRun.RepoPath != origRun.WorktreePath {
		t.Fatalf("expected AutoFixCI to reuse existing worktree %q, got RepoPath=%q", origRun.WorktreePath, fixRun.RepoPath)
	}
	if fixRun.WorktreePath != "" {
		t.Fatalf("expected AutoFixCI to run with UseWorktree=false, got nested WorktreePath=%q", fixRun.WorktreePath)
	}
	if !strings.Contains(fixRun.Prompt, failureLog) {
		t.Fatalf("expected fix run prompt to contain failure log %q, got %q", failureLog, fixRun.Prompt)
	}

	waitForCondition(t, 5*time.Second, "AutoFixCI run exits", func() bool {
		r, ok := mgr.Get(fixRun.ID)
		return ok && r.Status == StatusExited
	})

	chunk, ok := mgr.GetOutput(fixRun.ID, 0)
	if !ok {
		t.Fatalf("GetOutput for fixRun failed")
	}
	foundFailure := false
	for _, line := range chunk.Lines {
		if strings.Contains(line, failureLog) {
			foundFailure = true
			break
		}
	}
	if !foundFailure {
		t.Fatalf("expected AutoFixCI output to contain %q, got lines=%q", failureLog, chunk.Lines)
	}

	// Also verify AutoFixCI works gracefully with blank failureLog
	fixRunBlank, err := mgr.AutoFixCI(origRun.ID, "")
	if err != nil {
		t.Fatalf("AutoFixCI with blank failureLog failed: %v", err)
	}
	waitForCondition(t, 5*time.Second, "AutoFixCI blank-log run exits", func() bool {
		r, ok := mgr.Get(fixRunBlank.ID)
		return ok && r.Status == StatusExited
	})

	if _, err := mgr.CleanupWorktree(origRun.ID, true); err != nil {
		t.Fatalf("CleanupWorktree failed: %v", err)
	}
}
