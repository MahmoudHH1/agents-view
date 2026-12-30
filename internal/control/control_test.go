package control

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func initTempGitRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}

	dir := t.TempDir()
	mustRunGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}

	mustRunGit("init", "-b", "main")
	mustRunGit("config", "user.name", "Test User")
	mustRunGit("config", "user.email", "test@example.com")

	tracked := filepath.Join(dir, "main.go")
	if err := os.WriteFile(tracked, []byte("package main\n\nfunc main() {\n\tprintln(\"hello\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustRunGit("add", "main.go")
	mustRunGit("commit", "-m", "initial commit")

	return dir
}

func TestGetFileDiff_ModifiedStagedUntrackedClean(t *testing.T) {
	repo := initTempGitRepo(t)

	// 1. Clean committed file
	cleanRes, err := GetFileDiff(repo, "main.go")
	if err != nil {
		t.Fatalf("GetFileDiff clean failed: %v", err)
	}
	if cleanRes.Status != "clean" {
		t.Fatalf("expected clean status, got %q", cleanRes.Status)
	}
	if cleanRes.Branch != "main" {
		t.Fatalf("expected branch main, got %q", cleanRes.Branch)
	}
	if cleanRes.Worktree == "" {
		t.Fatalf("expected non-empty worktree")
	}

	// 2. Modified unstaged file
	tracked := filepath.Join(repo, "main.go")
	if err := os.WriteFile(tracked, []byte("package main\n\nfunc main() {\n\tprintln(\"hello world\")\n\tprintln(\"second line\")\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	modRes, err := GetFileDiff(repo, tracked)
	if err != nil {
		t.Fatalf("GetFileDiff modified failed: %v", err)
	}
	if modRes.Status != "modified" {
		t.Fatalf("expected modified status, got %q", modRes.Status)
	}
	if modRes.Added != 2 || modRes.Removed != 1 {
		t.Fatalf("expected added=2 removed=1, got added=%d removed=%d\ndiff:\n%s", modRes.Added, modRes.Removed, modRes.Diff)
	}
	if modRes.RelPath != "main.go" {
		t.Fatalf("expected rel_path main.go, got %q", modRes.RelPath)
	}

	// 3. Staged file (git add -> working tree diff empty, falls back to diff --cached)
	cmd := exec.Command("git", "-C", repo, "add", "main.go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git add failed: %v\n%s", err, string(out))
	}
	stagedRes, err := GetFileDiff(repo, "main.go")
	if err != nil {
		t.Fatalf("GetFileDiff staged failed: %v", err)
	}
	if stagedRes.Status != "modified" || stagedRes.Added != 2 || stagedRes.Removed != 1 {
		t.Fatalf("expected staged modified added=2 removed=1, got %+v", stagedRes)
	}

	// 4. Untracked file (verify 120-line preview cap + '+' prefix)
	var b strings.Builder
	for i := 1; i <= 150; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	untracked := filepath.Join(repo, "newfile.txt")
	if err := os.WriteFile(untracked, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	untrackedRes, err := GetFileDiff(repo, "newfile.txt")
	if err != nil {
		t.Fatalf("GetFileDiff untracked failed: %v", err)
	}
	if untrackedRes.Status != "untracked" {
		t.Fatalf("expected untracked status, got %q", untrackedRes.Status)
	}
	if untrackedRes.Added != 120 {
		t.Fatalf("expected 120 preview lines, got %d", untrackedRes.Added)
	}
	if !strings.Contains(untrackedRes.Diff, "+line 1\n") || strings.Contains(untrackedRes.Diff, "+line 121\n") {
		t.Fatalf("unexpected untracked diff preview:\n%s", untrackedRes.Diff)
	}
}

func TestGetFileDiff_TruncationCap(t *testing.T) {
	repo := initTempGitRepo(t)
	var big strings.Builder
	big.WriteString("package main\n\n")
	for i := 0; i < 600; i++ {
		fmt.Fprintf(&big, "// padding line %04d: %s\n", i, strings.Repeat("x", 80))
	}
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte(big.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := GetFileDiff(repo, "main.go")
	if err != nil {
		t.Fatalf("GetFileDiff failed: %v", err)
	}
	if len(res.Diff) > maxDiffBytes {
		t.Fatalf("expected diff length <= %d, got %d", maxDiffBytes, len(res.Diff))
	}
	if !strings.Contains(res.Diff, "truncated") {
		t.Fatalf("expected truncation marker in oversized diff")
	}
}

func TestGetFileDiff_PathTraversalAndUnavailable(t *testing.T) {
	repo := initTempGitRepo(t)

	// Path traversal attempts must return an error.
	if _, err := GetFileDiff(repo, "../etc/passwd"); err == nil {
		t.Fatalf("expected error for relative path traversal")
	}
	if _, err := GetFileDiff(repo, "/etc/passwd"); err == nil {
		t.Fatalf("expected error for absolute path outside workspace")
	}

	// Non-existent demo workspace must return Status: "unavailable" with nil error (no 500).
	res, err := GetFileDiff("/workspace/demo-nonexistent-repo-xyz", "src/app.go")
	if err != nil {
		t.Fatalf("expected nil error for unavailable workspace, got: %v", err)
	}
	if res.Status != "unavailable" {
		t.Fatalf("expected status unavailable, got %q", res.Status)
	}
	if res.Diff == "" {
		t.Fatalf("expected friendly unavailable message in Diff")
	}
}

func TestListWorktrees(t *testing.T) {
	repo := initTempGitRepo(t)

	// Add a secondary worktree on a new branch.
	wtDir := filepath.Join(t.TempDir(), "feature-wt")
	cmd := exec.Command("git", "-C", repo, "worktree", "add", "-b", "feature/test", wtDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git worktree add failed: %v\n%s", err, string(out))
	}

	wts, err := ListWorktrees(repo)
	if err != nil {
		t.Fatalf("ListWorktrees failed: %v", err)
	}
	if len(wts) != 2 {
		t.Fatalf("expected 2 worktrees, got %d: %+v", len(wts), wts)
	}

	branches := map[string]bool{}
	for _, wt := range wts {
		branches[wt.Branch] = true
		if wt.Head == "" {
			t.Fatalf("expected non-empty Head for worktree %+v", wt)
		}
	}
	if !branches["main"] || !branches["feature/test"] {
		t.Fatalf("expected main and feature/test branches, got %+v", wts)
	}
}

func TestParseWorktreesPorcelain(t *testing.T) {
	sample := `worktree /repo/main
HEAD 1111111111111111111111111111111111111111
branch refs/heads/main

worktree /repo/detached
HEAD 2222222222222222222222222222222222222222
detached

worktree /repo/bare.git
bare
`
	wts := parseWorktreesPorcelain(sample)
	if len(wts) != 3 {
		t.Fatalf("expected 3 worktrees, got %d", len(wts))
	}
	if wts[0].Branch != "main" || wts[0].Path != "/repo/main" {
		t.Fatalf("unexpected first worktree: %+v", wts[0])
	}
	if wts[1].Branch != "detached" {
		t.Fatalf("expected detached branch, got %+v", wts[1])
	}
	if !wts[2].Bare {
		t.Fatalf("expected bare=true, got %+v", wts[2])
	}
}

func TestStopAgentProcess_Safety(t *testing.T) {
	for _, pid := range []int{-1, 0, 1, os.Getpid(), os.Getppid()} {
		res := StopAgentProcess(pid)
		if res.OK {
			t.Fatalf("expected StopAgentProcess(%d) to be refused, got %+v", pid, res)
		}
	}

	if runtime.GOOS == "linux" {
		// Spawn a harmless non-agent process ("sleep") and verify StopAgentProcess refuses to signal it.
		cmd := exec.Command("sleep", "30")
		if err := cmd.Start(); err != nil {
			t.Skipf("cannot start sleep: %v", err)
		}
		defer func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}()

		res := StopAgentProcess(cmd.Process.Pid)
		if res.OK {
			t.Fatalf("expected StopAgentProcess to refuse non-agent sleep process, got %+v", res)
		}
		if !strings.Contains(res.Message, "known coding agent") {
			t.Fatalf("unexpected refusal message: %q", res.Message)
		}
	}
}

func TestKnownAgentCmdlineAndHelpers(t *testing.T) {
	allowed := []string{
		"/usr/local/bin/claude --dangerously-skip-permissions",
		"/usr/bin/node /home/user/.npm/codex",
		"python3 -m aider --model sonnet",
		"/opt/agy/antigravity serve",
	}
	for _, cmd := range allowed {
		if !isKnownAgentCmdline(cmd) {
			t.Fatalf("expected %q to match known agent", cmd)
		}
	}

	denied := []string{
		"/usr/sbin/sshd -D",
		"/lib/systemd/systemd --user",
		"sleep 30",
		"",
	}
	for _, cmd := range denied {
		if isKnownAgentCmdline(cmd) {
			t.Fatalf("expected %q NOT to match known agent", cmd)
		}
	}

	// Test /proc/<pid>/stat parser with spaces & parens inside comm.
	ppid, ok := parseProcStatPPID("4242 (my (weird) proc) S 1337 4242 1337 0 -1")
	if !ok || ppid != 1337 {
		t.Fatalf("expected ppid=1337, got ppid=%d ok=%v", ppid, ok)
	}

	// Test nudge text sanitization.
	if got := sanitizeNudgeText("  \x03\x1b[31mhello\nworld\x04  "); got != "[31mhello world" {
		t.Fatalf("unexpected sanitized text: %q", got)
	}
	if got := sanitizeNudgeText("\x00\x03\x04   "); got != "" {
		t.Fatalf("expected empty string for control-only input, got %q", got)
	}
	longText := strings.Repeat("a", 300)
	if got := sanitizeNudgeText(longText); len([]rune(got)) != maxNudgeChars {
		t.Fatalf("expected length %d, got %d", maxNudgeChars, len([]rune(got)))
	}

	// Test empty nudge returns clean failure without invoking tmux.
	nudgeRes := NudgeAgentTerminal(999999, "/tmp", "   \x03\n ")
	if nudgeRes.OK {
		t.Fatalf("expected empty nudge to fail")
	}

	// Test tmux pane matching priority: exact PID -> ancestor PID -> workspace fallback.
	panes := []tmuxPane{
		{Target: "work:0.0", PID: 100, Path: "/repo/a"},
		{Target: "work:1.0", PID: 200, Path: "/repo/b"},
	}
	if p, ok := matchTmuxPane(panes, 200, "/repo/a", nil); !ok || p.Target != "work:1.0" {
		t.Fatalf("expected exact PID match work:1.0, got %+v ok=%v", p, ok)
	}
	if p, ok := matchTmuxPane(panes, 555, "/repo/b", map[int]bool{100: true}); !ok || p.Target != "work:0.0" {
		t.Fatalf("expected ancestor PID match work:0.0, got %+v ok=%v", p, ok)
	}
	if p, ok := matchTmuxPane(panes, 999, "/repo/b", nil); !ok || p.Target != "work:1.0" {
		t.Fatalf("expected workspace fallback work:1.0, got %+v ok=%v", p, ok)
	}
	if _, ok := matchTmuxPane(panes, 999, "/repo/other", nil); ok {
		t.Fatalf("expected no match for unrelated PID and workspace")
	}
}

func TestApprovalBroker_AllowDenyOrderingAndOnChange(t *testing.T) {
	var (
		mu        sync.Mutex
		snapshots [][]ApprovalItem
	)
	var broker *ApprovalBroker
	broker = NewApprovalBroker(func(items []ApprovalItem) {
		// Calling Pending() inside onChange must not deadlock.
		_ = broker.Pending()
		cp := make([]ApprovalItem, len(items))
		copy(cp, items)
		mu.Lock()
		snapshots = append(snapshots, cp)
		mu.Unlock()
	})

	if got := broker.Pending(); len(got) != 0 {
		t.Fatalf("expected 0 pending initially, got %d", len(got))
	}
	if _, ok := broker.Resolve("missing-id", "allow", ""); ok {
		t.Fatalf("expected Resolve on unknown ID to return false")
	}

	resAllowCh := make(chan ApprovalDecision, 1)
	resDenyCh := make(chan ApprovalDecision, 1)

	go func() {
		resAllowCh <- broker.Request(context.Background(), ApprovalItem{
			AgentID:   "agent-1",
			AgentName: "Claude",
			Tool:      "Bash",
			Summary:   "Run go test ./...",
		}, 0) // default 90s
	}()

	// Wait until first request is registered so CreatedAt ordering is deterministic.
	deadline := time.Now().Add(2 * time.Second)
	for len(broker.Pending()) < 1 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(5 * time.Millisecond)

	go func() {
		resDenyCh <- broker.Request(context.Background(), ApprovalItem{
			AgentID:   "agent-2",
			AgentName: "Codex",
			Tool:      "Write",
			Summary:   "Modify deploy.yaml",
		}, 600*time.Second) // clamped to 300s
	}()

	for len(broker.Pending()) < 2 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	pending := broker.Pending()
	if len(pending) != 2 {
		t.Fatalf("expected 2 pending approvals, got %d", len(pending))
	}
	if pending[0].AgentID != "agent-1" || pending[1].AgentID != "agent-2" {
		t.Fatalf("expected oldest-first ordering [agent-1, agent-2], got [%s, %s]", pending[0].AgentID, pending[1].AgentID)
	}
	if pending[0].ID == "" || pending[1].ID == "" || pending[0].ID == pending[1].ID {
		t.Fatalf("expected distinct auto-generated IDs, got %q and %q", pending[0].ID, pending[1].ID)
	}
	if dur := pending[0].ExpiresAt.Sub(pending[0].CreatedAt); dur != defaultApprovalTimeout {
		t.Fatalf("expected default timeout %v, got %v", defaultApprovalTimeout, dur)
	}
	if dur := pending[1].ExpiresAt.Sub(pending[1].CreatedAt); dur != maxApprovalTimeout {
		t.Fatalf("expected clamped max timeout %v, got %v", maxApprovalTimeout, dur)
	}

	// Resolve first with "approve" (normalizes to "allow").
	dec1, ok := broker.Resolve(pending[0].ID, "approve", "Looks safe")
	if !ok || dec1.Decision != "allow" || dec1.Message != "Looks safe" {
		t.Fatalf("unexpected allow resolve result: dec=%+v ok=%v", dec1, ok)
	}
	gotAllow := <-resAllowCh
	if gotAllow.Decision != "allow" || gotAllow.ID != pending[0].ID || gotAllow.Message != "Looks safe" {
		t.Fatalf("unexpected decision delivered to Request 1: %+v", gotAllow)
	}

	// Resolving the same ID again must return false.
	if _, ok := broker.Resolve(pending[0].ID, "deny", ""); ok {
		t.Fatalf("expected second Resolve for same ID to return false")
	}

	// Resolve second with "deny".
	dec2, ok := broker.Resolve(pending[1].ID, "deny", "Blocked by reviewer")
	if !ok || dec2.Decision != "deny" || dec2.Message != "Blocked by reviewer" {
		t.Fatalf("unexpected deny resolve result: dec=%+v ok=%v", dec2, ok)
	}
	gotDeny := <-resDenyCh
	if gotDeny.Decision != "deny" || gotDeny.ID != pending[1].ID || gotDeny.Message != "Blocked by reviewer" {
		t.Fatalf("unexpected decision delivered to Request 2: %+v", gotDeny)
	}

	if got := broker.Pending(); len(got) != 0 {
		t.Fatalf("expected 0 pending after resolving all, got %d", len(got))
	}

	mu.Lock()
	defer mu.Unlock()
	if len(snapshots) < 4 {
		t.Fatalf("expected at least 4 onChange notifications (2 adds + 2 resolves), got %d", len(snapshots))
	}
	if len(snapshots[len(snapshots)-1]) != 0 {
		t.Fatalf("expected final onChange snapshot to be empty, got %+v", snapshots[len(snapshots)-1])
	}
}

func TestApprovalBroker_TimeoutAndCancelCleanup(t *testing.T) {
	// Verify clamping of small durations before lowering minApprovalTimeout for fast timer test.
	if got := clampApprovalTimeout(1 * time.Second); got != 5*time.Second {
		t.Fatalf("expected 1s to clamp to 5s, got %v", got)
	}
	if got := clampApprovalTimeout(0); got != 90*time.Second {
		t.Fatalf("expected 0 to default to 90s, got %v", got)
	}
	if got := clampApprovalTimeout(10 * time.Minute); got != 300*time.Second {
		t.Fatalf("expected 10m to clamp to 300s, got %v", got)
	}

	origMin := minApprovalTimeout
	minApprovalTimeout = 25 * time.Millisecond
	t.Cleanup(func() { minApprovalTimeout = origMin })

	var (
		mu     sync.Mutex
		counts []int
	)
	broker := NewApprovalBroker(func(items []ApprovalItem) {
		mu.Lock()
		counts = append(counts, len(items))
		mu.Unlock()
	})

	// 1. Real timer expiration cleans up pending map and notifies onChange.
	dec := broker.Request(context.Background(), ApprovalItem{
		AgentID: "agent-timeout",
		Tool:    "Bash",
		Summary: "Slow prompt",
	}, 30*time.Millisecond)
	if dec.Decision != "timeout" || dec.ID == "" {
		t.Fatalf("expected timeout decision with ID, got %+v", dec)
	}
	if len(broker.Pending()) != 0 {
		t.Fatalf("expected pending map to be cleaned up on timeout")
	}

	// 2. Context cancellation cleans up pending map and notifies onChange.
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	decCancel := broker.Request(ctx, ApprovalItem{
		AgentID: "agent-cancel",
		Tool:    "Edit",
		Summary: "Cancelled prompt",
	}, 5*time.Second)
	if decCancel.Decision != "timeout" || decCancel.ID == "" {
		t.Fatalf("expected timeout decision on ctx cancel, got %+v", decCancel)
	}
	if len(broker.Pending()) != 0 {
		t.Fatalf("expected pending map to be cleaned up on cancel")
	}

	mu.Lock()
	defer mu.Unlock()
	// Expected sequence: add(1), timeout(0), add(1), cancel(0)
	if !reflect.DeepEqual(counts, []int{1, 0, 1, 0}) {
		t.Fatalf("expected onChange pending counts [1 0 1 0], got %v", counts)
	}
}

func TestOpenFileInEditor_ValidationAndPriority(t *testing.T) {
	ws := t.TempDir()
	fileInWS := filepath.Join(ws, "src", "app.go")
	if err := os.MkdirAll(filepath.Dir(fileInWS), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fileInWS, []byte("package src\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outsideFile := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	escapeLink := filepath.Join(ws, "escape.txt")
	if err := os.Symlink(outsideFile, escapeLink); err != nil {
		t.Fatal(err)
	}

	// Path traversal & symlink escapes must be rejected.
	for _, tc := range []struct {
		name string
		ws   string
		fp   string
	}{
		{"relative traversal", ws, "../etc/passwd"},
		{"absolute outside", ws, outsideFile},
		{"symlink escape", ws, "escape.txt"},
		{"missing workspace", "/nonexistent/demo-workspace-xyz", "src/app.go"},
		{"empty workspace", "", "src/app.go"},
		{"empty file", ws, ""},
		{"missing file in workspace", ws, "does-not-exist.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := OpenFileInEditor(tc.ws, tc.fp)
			if res.OK {
				t.Fatalf("expected OpenFileInEditor(%q, %q) to fail, got %+v", tc.ws, tc.fp, res)
			}
		})
	}

	// Test editor priority order and invocation arguments with mocked LookPath + starter.
	origLookPath := lookPathFn
	origStart := startDetachedFn
	t.Cleanup(func() {
		lookPathFn = origLookPath
		startDetachedFn = origStart
	})

	var launchedBin string
	var launchedArgs []string
	startDetachedFn = func(name string, args ...string) error {
		launchedBin = name
		launchedArgs = append([]string(nil), args...)
		return nil
	}

	// 1. cursor wins over code and passes --goto.
	lookPathFn = func(file string) (string, error) {
		if file == "cursor" || file == "code" {
			return "/usr/local/bin/" + file, nil
		}
		return "", errors.New("not found")
	}
	res := OpenFileInEditor(ws, "src/app.go")
	if !res.OK || res.Method != "cursor" || !strings.Contains(res.Message, "src/app.go") {
		t.Fatalf("expected cursor launch success, got %+v", res)
	}
	if launchedBin != "/usr/local/bin/cursor" || !reflect.DeepEqual(launchedArgs, []string{"--goto", fileInWS}) {
		t.Fatalf("unexpected cursor launch: bin=%q args=%v", launchedBin, launchedArgs)
	}

	// 2. zed fallback when cursor/code absent passes absPath without --goto.
	lookPathFn = func(file string) (string, error) {
		if file == "zed" {
			return "/usr/bin/zed", nil
		}
		return "", errors.New("not found")
	}
	res = OpenFileInEditor(ws, fileInWS)
	if !res.OK || res.Method != "zed" {
		t.Fatalf("expected zed launch success, got %+v", res)
	}
	if launchedBin != "/usr/bin/zed" || !reflect.DeepEqual(launchedArgs, []string{fileInWS}) {
		t.Fatalf("unexpected zed launch: bin=%q args=%v", launchedBin, launchedArgs)
	}

	// 3. No editor installed returns clean failure.
	lookPathFn = func(string) (string, error) { return "", errors.New("not found") }
	res = OpenFileInEditor(ws, "src/app.go")
	if res.OK || res.Method != "none" {
		t.Fatalf("expected failure when no editor found, got %+v", res)
	}
}

func TestFocusAdapters_WezTermAndIDEFallback(t *testing.T) {
	// WezTerm pane matching: exact CWD -> subdir -> title basename.
	panes := []wezTermPane{
		{PaneID: 10, CWD: "file://myhost/home/dev/other", Title: "vim"},
		{PaneID: 11, CWD: "file://myhost/home/dev/agents_view/internal", Title: "go test"},
		{PaneID: 12, CWD: "file://myhost/home/dev/agents_view", Title: "claude"},
		{PaneID: 13, CWD: "/tmp", Title: "my-special-repo — zsh"},
	}

	if p, ok := matchWezTermPane(panes, "/home/dev/agents_view"); !ok || p.PaneID != 12 {
		t.Fatalf("expected exact CWD match pane 12, got %+v ok=%v", p, ok)
	}
	if p, ok := matchWezTermPane(panes[:2], "/home/dev/agents_view"); !ok || p.PaneID != 11 {
		t.Fatalf("expected subdir CWD match pane 11, got %+v ok=%v", p, ok)
	}
	if p, ok := matchWezTermPane(panes, "/work/my-special-repo"); !ok || p.PaneID != 13 {
		t.Fatalf("expected title match pane 13, got %+v ok=%v", p, ok)
	}
	if _, ok := matchWezTermPane(panes, "/work/unrelated"); ok {
		t.Fatalf("expected no WezTerm match for unrelated workspace")
	}

	// IDE workspace focus fallback: prefers cursor over code, passes workspace without -r.
	ws := t.TempDir()
	origLookPath := lookPathFn
	origStart := startDetachedFn
	t.Cleanup(func() {
		lookPathFn = origLookPath
		startDetachedFn = origStart
	})

	var gotBin string
	var gotArgs []string
	startDetachedFn = func(name string, args ...string) error {
		gotBin = name
		gotArgs = append([]string(nil), args...)
		return nil
	}
	lookPathFn = func(file string) (string, error) {
		if file == "code" {
			return "/usr/bin/code", nil
		}
		return "", errors.New("not found")
	}

	res, ok := focusIDEWorkspace(ws)
	if !ok || !res.OK || res.Method != "code" || res.Message != "Focused workspace in VS Code" {
		t.Fatalf("unexpected VS Code focus result: res=%+v ok=%v", res, ok)
	}
	if gotBin != "/usr/bin/code" || !reflect.DeepEqual(gotArgs, []string{ws}) {
		t.Fatalf("expected code invoked with [%s] (no -r), got bin=%q args=%v", ws, gotBin, gotArgs)
	}

	if _, ok := focusIDEWorkspace("/nonexistent/workspace-xyz"); ok {
		t.Fatalf("expected focusIDEWorkspace to fail for missing workspace")
	}
}
