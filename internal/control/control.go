package control

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

var (
	lookPathFn      = exec.LookPath
	startDetachedFn = startDetached
)

const (
	cmdTimeout        = 3 * time.Second
	maxDiffBytes      = 24 * 1024
	maxUntrackedLines = 120
	maxNudgeChars     = 256
)

// DiffResult contains a live git diff (or untracked file preview) for a file inside a workspace.
type DiffResult struct {
	FilePath string `json:"file_path"`
	RelPath  string `json:"rel_path"`
	Branch   string `json:"branch,omitempty"`
	Worktree string `json:"worktree,omitempty"`
	Status   string `json:"status"` // modified, untracked, clean, unavailable
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Diff     string `json:"diff"`
}

// WorktreeInfo describes a git worktree associated with a repository.
type WorktreeInfo struct {
	Path   string `json:"path"`
	Branch string `json:"branch"`
	Head   string `json:"head,omitempty"`
	Bare   bool   `json:"bare,omitempty"`
}

// ActionResult reports the outcome of a terminal focus, nudge, or process control action.
type ActionResult struct {
	OK      bool   `json:"ok"`
	Method  string `json:"method"`
	Message string `json:"message"`
}

// GetFileDiff inspects a file's live git diff (working tree, staged, or untracked preview)
// inside workspace. Path traversal outside workspace is rejected with an error.
// If the workspace does not exist on disk (e.g., Demo mode paths), it returns Status: "unavailable"
// with a friendly message and a nil error.
func GetFileDiff(workspace, filePath string) (DiffResult, error) {
	ws := strings.TrimSpace(workspace)
	fp := strings.TrimSpace(filePath)
	if ws == "" {
		return DiffResult{
			FilePath: fp,
			Status:   "unavailable",
			Diff:     "Workspace path is empty.",
		}, nil
	}
	if fp == "" {
		return DiffResult{
			Status: "unavailable",
			Diff:   "File path is empty.",
		}, errors.New("file path is required")
	}

	absWS, absTarget, slashRel, wsErrMsg, err := resolveSafeWorkspaceFile(ws, fp)
	if wsErrMsg != "" {
		return DiffResult{
			FilePath: fp,
			Status:   "unavailable",
			Diff:     wsErrMsg,
		}, nil
	}
	if err != nil {
		return DiffResult{FilePath: fp, Status: "unavailable"}, err
	}

	res := DiffResult{
		FilePath: absTarget,
		RelPath:  slashRel,
	}

	// Verify workspace is a git repository and capture metadata.
	toplevelOut, err := runGit(absWS, "rev-parse", "--show-toplevel")
	if err != nil {
		res.Status = "unavailable"
		res.Diff = "Workspace is not a git repository."
		return res, nil
	}
	res.Worktree = strings.TrimSpace(toplevelOut)

	if branchOut, bErr := runGit(absWS, "rev-parse", "--abbrev-ref", "HEAD"); bErr == nil {
		res.Branch = strings.TrimSpace(branchOut)
	}

	// 1. Try unstaged working-tree diff.
	diffOut, err := runGit(absWS, "diff", "--", slashRel)
	if err == nil && strings.TrimSpace(diffOut) != "" {
		res.Status = "modified"
		res.Added, res.Removed = countDiffLines(diffOut)
		res.Diff = truncateDiff(diffOut, maxDiffBytes)
		return res, nil
	}

	// 2. Try staged diff.
	cachedOut, err := runGit(absWS, "diff", "--cached", "--", slashRel)
	if err == nil && strings.TrimSpace(cachedOut) != "" {
		res.Status = "modified"
		res.Added, res.Removed = countDiffLines(cachedOut)
		res.Diff = truncateDiff(cachedOut, maxDiffBytes)
		return res, nil
	}

	// 3. Check porcelain status for untracked files.
	statusOut, err := runGit(absWS, "status", "--porcelain", "--", slashRel)
	if err == nil && strings.TrimSpace(statusOut) != "" {
		if strings.HasPrefix(statusOut, "?? ") || strings.Contains(statusOut, "\n?? ") {
			preview, added, pErr := buildUntrackedPreview(absTarget, slashRel)
			if pErr != nil {
				res.Status = "untracked"
				res.Diff = fmt.Sprintf("Untracked file (%v).", pErr)
				return res, nil
			}
			res.Status = "untracked"
			res.Added = added
			res.Removed = 0
			res.Diff = truncateDiff(preview, maxDiffBytes)
			return res, nil
		}
	}

	res.Status = "clean"
	res.Diff = ""
	return res, nil
}

// ListWorktrees inspects git worktrees for workspace using `git worktree list --porcelain`.
func ListWorktrees(workspace string) ([]WorktreeInfo, error) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return nil, errors.New("workspace path is required")
	}
	absWS, err := filepath.Abs(filepath.Clean(ws))
	if err != nil {
		return nil, fmt.Errorf("invalid workspace path: %w", err)
	}
	info, err := os.Stat(absWS)
	if err != nil || !info.IsDir() {
		return nil, fmt.Errorf("workspace %q is not accessible", workspace)
	}

	out, err := runGit(absWS, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("git worktree list failed: %w", err)
	}
	return parseWorktreesPorcelain(out), nil
}

func parseWorktreesPorcelain(out string) []WorktreeInfo {
	var worktrees []WorktreeInfo
	var cur *WorktreeInfo

	flush := func() {
		if cur != nil && cur.Path != "" {
			worktrees = append(worktrees, *cur)
		}
		cur = nil
	}

	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(line, "worktree "):
			flush()
			cur = &WorktreeInfo{Path: strings.TrimSpace(strings.TrimPrefix(line, "worktree "))}
		case strings.HasPrefix(line, "HEAD "):
			if cur != nil {
				cur.Head = strings.TrimSpace(strings.TrimPrefix(line, "HEAD "))
			}
		case strings.HasPrefix(line, "branch "):
			if cur != nil {
				ref := strings.TrimSpace(strings.TrimPrefix(line, "branch "))
				cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
			}
		case line == "detached":
			if cur != nil && cur.Branch == "" {
				cur.Branch = "detached"
			}
		case line == "bare":
			if cur != nil {
				cur.Bare = true
			}
		}
	}
	flush()
	return worktrees
}

// OpenFileInEditor validates that filePath is safely contained inside workspace and opens it
// in the first installed editor (cursor, code, zed, subl, or OS fallback xdg-open/open).
func OpenFileInEditor(workspace, filePath string) ActionResult {
	ws := strings.TrimSpace(workspace)
	fp := strings.TrimSpace(filePath)
	if ws == "" {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: "Workspace path is empty.",
		}
	}
	if fp == "" {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: "File path is required.",
		}
	}

	_, absTarget, slashRel, wsErrMsg, err := resolveSafeWorkspaceFile(ws, fp)
	if wsErrMsg != "" {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: wsErrMsg,
		}
	}
	if err != nil {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: fmt.Sprintf("Refused to open file: %v", err),
		}
	}

	if _, err := os.Stat(absTarget); err != nil {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: fmt.Sprintf("File %q is not accessible on this host.", slashRel),
		}
	}

	type editorCandidate struct {
		name string
		args []string
	}

	candidates := []editorCandidate{
		{name: "cursor", args: []string{"--goto", absTarget}},
		{name: "code", args: []string{"--goto", absTarget}},
		{name: "zed", args: []string{absTarget}},
		{name: "subl", args: []string{absTarget}},
	}
	if runtime.GOOS == "darwin" {
		candidates = append(candidates, editorCandidate{name: "open", args: []string{absTarget}})
	} else {
		candidates = append(candidates, editorCandidate{name: "xdg-open", args: []string{absTarget}})
	}

	var lastErr error
	for _, cand := range candidates {
		bin, err := lookPathFn(cand.name)
		if err != nil {
			continue
		}
		if err := startDetachedFn(bin, cand.args...); err != nil {
			lastErr = err
			continue
		}
		return ActionResult{
			OK:      true,
			Method:  cand.name,
			Message: fmt.Sprintf("Opened %s in %s", slashRel, cand.name),
		}
	}

	if lastErr != nil {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: fmt.Sprintf("Failed to launch editor: %v", lastErr),
		}
	}
	return ActionResult{
		OK:      false,
		Method:  "none",
		Message: "No supported editor found in PATH (cursor, code, zed, subl, xdg-open/open).",
	}
}

// FocusAgentTerminal attempts to focus the terminal pane or IDE window running the agent
// identified by pid and/or workspace using multi-terminal fallbacks:
// tmux -> Kitty -> WezTerm -> macOS AppleScript -> Linux wmctrl/xdotool -> Cursor/VS Code workspace.
func FocusAgentTerminal(pid int, workspace string) ActionResult {
	if pane, ok := findTmuxPane(pid, workspace); ok {
		if err := focusTmuxPane(pane.Target); err == nil {
			return ActionResult{
				OK:      true,
				Method:  "tmux",
				Message: fmt.Sprintf("Focused tmux pane %s", pane.Target),
			}
		}
	}

	if res, ok := focusKittyWindow(pid, workspace); ok {
		return res
	}

	if res, ok := focusWezTermPane(workspace); ok {
		return res
	}

	if runtime.GOOS == "darwin" {
		if res, ok := focusMacOSWindow(workspace); ok {
			return res
		}
	}

	if runtime.GOOS == "linux" {
		if res, ok := focusLinuxWindow(workspace); ok {
			return res
		}
	}

	if res, ok := focusIDEWorkspace(workspace); ok {
		return res
	}

	return ActionResult{
		OK:      false,
		Method:  "none",
		Message: fmt.Sprintf("No active terminal or IDE window found for this agent (PID %d).", pid),
	}
}

// NudgeAgentTerminal sends a sanitized text prompt followed by Enter to the agent's tmux pane.
func NudgeAgentTerminal(pid int, workspace, text string) ActionResult {
	clean := sanitizeNudgeText(text)
	if clean == "" {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: "Nudge text must not be empty.",
		}
	}

	pane, ok := findTmuxPane(pid, workspace)
	if !ok {
		return ActionResult{
			OK:      false,
			Method:  "none",
			Message: fmt.Sprintf("No active tmux pane found for this agent (PID %d).", pid),
		}
	}

	if _, err := runCmd("tmux", "send-keys", "-t", pane.Target, "-l", "--", clean); err != nil {
		return ActionResult{
			OK:      false,
			Method:  "tmux",
			Message: fmt.Sprintf("Failed to send text to tmux pane %s: %v", pane.Target, err),
		}
	}
	if _, err := runCmd("tmux", "send-keys", "-t", pane.Target, "Enter"); err != nil {
		return ActionResult{
			OK:      false,
			Method:  "tmux",
			Message: fmt.Sprintf("Failed to submit Enter to tmux pane %s: %v", pane.Target, err),
		}
	}

	return ActionResult{
		OK:      true,
		Method:  "tmux",
		Message: fmt.Sprintf("Sent nudge to tmux pane %s", pane.Target),
	}
}

// knownAgentPatterns lists command substrings permitted for graceful SIGTERM termination.
var knownAgentPatterns = []string{
	"claude",
	"codex",
	"agy",
	"antigravity",
	"gemini",
	"opencode",
	"aider",
	"cursor",
	"windsurf",
	"copilot",
	"node",
	"python",
}

// StopAgentProcess sends a graceful SIGTERM to a verified coding-agent process.
// It strictly refuses pid <= 1, the current process, its parent process, or any process
// whose /proc/<pid>/cmdline (on Linux) does not match a known coding agent pattern.
func StopAgentProcess(pid int) ActionResult {
	if pid <= 1 {
		return ActionResult{
			OK:      false,
			Method:  "sigterm",
			Message: fmt.Sprintf("Refused to signal protected PID %d.", pid),
		}
	}
	if pid == os.Getpid() {
		return ActionResult{
			OK:      false,
			Method:  "sigterm",
			Message: fmt.Sprintf("Refused to signal current server process (PID %d).", pid),
		}
	}
	if pid == os.Getppid() {
		return ActionResult{
			OK:      false,
			Method:  "sigterm",
			Message: fmt.Sprintf("Refused to signal parent process (PID %d).", pid),
		}
	}

	if runtime.GOOS == "linux" {
		cmdline, err := readProcCmdline(pid)
		if err != nil {
			return ActionResult{
				OK:      false,
				Method:  "sigterm",
				Message: fmt.Sprintf("Process PID %d is not running or inaccessible.", pid),
			}
		}
		if !isKnownAgentCmdline(cmdline) {
			return ActionResult{
				OK:      false,
				Method:  "sigterm",
				Message: fmt.Sprintf("Refused to signal PID %d: command does not match a known coding agent.", pid),
			}
		}
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return ActionResult{
			OK:      false,
			Method:  "sigterm",
			Message: fmt.Sprintf("Failed to send SIGTERM to PID %d: %v", pid, err),
		}
	}

	return ActionResult{
		OK:      true,
		Method:  "sigterm",
		Message: fmt.Sprintf("Sent SIGTERM to PID %d", pid),
	}
}

func resolveSafeWorkspaceFile(workspace, filePath string) (absWS, absTarget, slashRel, wsUnavailableMsg string, err error) {
	absWS, err = filepath.Abs(filepath.Clean(workspace))
	if err != nil {
		return "", "", "", fmt.Sprintf("Invalid workspace path %q.", workspace), nil
	}

	info, statErr := os.Stat(absWS)
	if statErr != nil || !info.IsDir() {
		return "", "", "", fmt.Sprintf("Workspace %q is not accessible on this host.", workspace), nil
	}

	var targetPath string
	if filepath.IsAbs(filePath) {
		targetPath = filepath.Clean(filePath)
	} else {
		targetPath = filepath.Clean(filepath.Join(absWS, filePath))
	}

	absTarget, err = filepath.Abs(targetPath)
	if err != nil {
		return "", "", "", "", fmt.Errorf("invalid file path: %w", err)
	}

	relPath, err := filepath.Rel(absWS, absTarget)
	if err != nil || isOutsideWorkspace(relPath) {
		return "", "", "", "", fmt.Errorf("path %q is outside workspace %q", filePath, workspace)
	}

	// Guard against symlinks escaping the workspace when both paths can be resolved.
	if evalWS, wsErr := filepath.EvalSymlinks(absWS); wsErr == nil {
		if evalTarget, tErr := filepath.EvalSymlinks(absTarget); tErr == nil {
			if evalRel, rErr := filepath.Rel(evalWS, evalTarget); rErr != nil || isOutsideWorkspace(evalRel) {
				return "", "", "", "", fmt.Errorf("symlink %q escapes workspace %q", filePath, workspace)
			}
		}
	}

	return absWS, absTarget, filepath.ToSlash(relPath), "", nil
}

func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func isOutsideWorkspace(relPath string) bool {
	if relPath == "" {
		return true
	}
	if filepath.IsAbs(relPath) {
		return true
	}
	if relPath == ".." || strings.HasPrefix(relPath, ".."+string(os.PathSeparator)) {
		return true
	}
	return false
}

func runGit(dir string, args ...string) (string, error) {
	fullArgs := append([]string{"-C", dir}, args...)
	return runCmd("git", fullArgs...)
}

func runCmd(name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg != "" {
			return stdout.String(), fmt.Errorf("%w: %s", err, errMsg)
		}
		return stdout.String(), err
	}
	return stdout.String(), nil
}

func countDiffLines(diff string) (added, removed int) {
	scanner := bufio.NewScanner(strings.NewReader(diff))
	// Allow long lines in minified files without stopping prematurely.
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---") {
			continue
		}
		if strings.HasPrefix(line, "+") {
			added++
		} else if strings.HasPrefix(line, "-") {
			removed++
		}
	}
	return added, removed
}

func truncateDiff(diff string, maxBytes int) string {
	if len(diff) <= maxBytes {
		return diff
	}
	const notice = "\n... (diff truncated)\n"
	limit := maxBytes - len(notice)
	if limit <= 0 {
		return diff[:maxBytes]
	}
	cut := diff[:limit]
	// Prefer breaking on the last newline for cleaner output.
	if idx := strings.LastIndexByte(cut, '\n'); idx > limit/2 {
		cut = cut[:idx]
	}
	return cut + notice
}

func buildUntrackedPreview(absPath, slashRel string) (string, int, error) {
	f, err := os.Open(absPath)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()

	// Check initial bytes for binary NUL content.
	peek := make([]byte, 512)
	n, rErr := f.Read(peek)
	if rErr != nil && !errors.Is(rErr, io.EOF) {
		return "", 0, rErr
	}
	if bytes.IndexByte(peek[:n], 0) >= 0 {
		return fmt.Sprintf("Binary file %s (untracked)", slashRel), 0, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", 0, err
	}

	var lines []string
	truncatedByLines := false
	scanner := bufio.NewScanner(io.LimitReader(f, maxDiffBytes*2))
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for scanner.Scan() {
		if len(lines) >= maxUntrackedLines {
			truncatedByLines = true
			break
		}
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return "", 0, err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", slashRel, len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if truncatedByLines {
		fmt.Fprintf(&b, "... (showing first %d lines of untracked file)\n", maxUntrackedLines)
	}
	return b.String(), len(lines), nil
}

type tmuxPane struct {
	Target string
	PID    int
	Path   string
}

func findTmuxPane(pid int, workspace string) (tmuxPane, bool) {
	if _, err := exec.LookPath("tmux"); err != nil {
		return tmuxPane{}, false
	}
	out, err := runCmd("tmux", "list-panes", "-a", "-F", "#{session_name}:#{window_index}.#{pane_index}\t#{pane_pid}\t#{pane_current_path}")
	if err != nil || strings.TrimSpace(out) == "" {
		return tmuxPane{}, false
	}
	panes := parseTmuxPanes(out)
	return matchTmuxPane(panes, pid, workspace, procAncestors(pid))
}

func parseTmuxPanes(out string) []tmuxPane {
	var panes []tmuxPane
	scanner := bufio.NewScanner(strings.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		panePID, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil {
			continue
		}
		panes = append(panes, tmuxPane{
			Target: strings.TrimSpace(parts[0]),
			PID:    panePID,
			Path:   filepath.Clean(strings.TrimSpace(parts[2])),
		})
	}
	return panes
}

func matchTmuxPane(panes []tmuxPane, pid int, workspace string, ancestors map[int]bool) (tmuxPane, bool) {
	if pid > 0 {
		for _, p := range panes {
			if p.PID == pid {
				return p, true
			}
		}
		if len(ancestors) > 0 {
			for _, p := range panes {
				if ancestors[p.PID] {
					return p, true
				}
			}
		}
	}

	ws := strings.TrimSpace(workspace)
	if ws != "" {
		cleanWS := filepath.Clean(ws)
		for _, p := range panes {
			if p.Path == cleanWS {
				return p, true
			}
		}
	}
	return tmuxPane{}, false
}

func focusTmuxPane(target string) error {
	// Target format is "session:window.pane".
	windowTarget := target
	if dot := strings.LastIndexByte(target, '.'); dot > 0 {
		windowTarget = target[:dot]
	}
	sessionTarget := windowTarget
	if colon := strings.IndexByte(windowTarget, ':'); colon > 0 {
		sessionTarget = windowTarget[:colon]
	}

	if _, err := runCmd("tmux", "select-window", "-t", windowTarget); err != nil {
		return err
	}
	if _, err := runCmd("tmux", "select-pane", "-t", target); err != nil {
		return err
	}
	// Best-effort switch-client (may fail if no client is currently attached).
	_, _ = runCmd("tmux", "switch-client", "-t", sessionTarget)
	return nil
}

func focusKittyWindow(pid int, workspace string) (ActionResult, bool) {
	if strings.TrimSpace(os.Getenv("KITTY_LISTEN_ON")) == "" {
		return ActionResult{}, false
	}
	if _, err := lookPathFn("kitty"); err != nil {
		return ActionResult{}, false
	}

	if pid > 0 {
		if _, err := runCmd("kitty", "@", "focus-window", "--match", fmt.Sprintf("pid:%d", pid)); err == nil {
			return ActionResult{
				OK:      true,
				Method:  "kitty",
				Message: fmt.Sprintf("Focused Kitty window for PID %d", pid),
			}, true
		}
	}

	ws := strings.TrimSpace(workspace)
	if ws != "" {
		cleanWS := filepath.Clean(ws)
		if _, err := runCmd("kitty", "@", "focus-window", "--match", "cwd:"+cleanWS); err == nil {
			return ActionResult{
				OK:      true,
				Method:  "kitty",
				Message: fmt.Sprintf("Focused Kitty window for %s", filepath.Base(cleanWS)),
			}, true
		}
	}

	return ActionResult{}, false
}

type wezTermPane struct {
	PaneID int    `json:"pane_id"`
	CWD    string `json:"cwd"`
	Title  string `json:"title"`
}

func focusWezTermPane(workspace string) (ActionResult, bool) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return ActionResult{}, false
	}
	if _, err := lookPathFn("wezterm"); err != nil {
		return ActionResult{}, false
	}

	out, err := runCmd("wezterm", "cli", "list", "--format", "json")
	if err != nil || strings.TrimSpace(out) == "" {
		return ActionResult{}, false
	}

	var panes []wezTermPane
	if err := json.Unmarshal([]byte(out), &panes); err != nil {
		return ActionResult{}, false
	}

	pane, ok := matchWezTermPane(panes, ws)
	if !ok {
		return ActionResult{}, false
	}

	if _, err := runCmd("wezterm", "cli", "activate-pane", "--pane-id", strconv.Itoa(pane.PaneID)); err != nil {
		return ActionResult{}, false
	}

	return ActionResult{
		OK:      true,
		Method:  "wezterm",
		Message: fmt.Sprintf("Focused WezTerm pane %d", pane.PaneID),
	}, true
}

func normalizeWezTermCWD(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "file://") {
		if u, err := url.Parse(raw); err == nil && u.Path != "" {
			return filepath.Clean(u.Path)
		}
		raw = strings.TrimPrefix(raw, "file://")
	}
	return filepath.Clean(raw)
}

func matchWezTermPane(panes []wezTermPane, workspace string) (wezTermPane, bool) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return wezTermPane{}, false
	}
	cleanWS := filepath.Clean(ws)
	wsPrefix := cleanWS + string(os.PathSeparator)

	// 1. Exact CWD match.
	for _, p := range panes {
		if cwd := normalizeWezTermCWD(p.CWD); cwd != "" && cwd == cleanWS {
			return p, true
		}
	}
	// 2. Subdirectory of workspace.
	for _, p := range panes {
		if cwd := normalizeWezTermCWD(p.CWD); cwd != "" && strings.HasPrefix(cwd, wsPrefix) {
			return p, true
		}
	}
	// 3. Title contains workspace basename.
	base := strings.ToLower(filepath.Base(cleanWS))
	if base != "" && base != "." && base != string(os.PathSeparator) {
		for _, p := range panes {
			if strings.Contains(strings.ToLower(p.Title), base) {
				return p, true
			}
		}
	}
	return wezTermPane{}, false
}

func focusMacOSWindow(workspace string) (ActionResult, bool) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return ActionResult{}, false
	}
	base := filepath.Base(filepath.Clean(ws))
	if base == "" || base == "." || base == string(os.PathSeparator) {
		return ActionResult{}, false
	}
	if _, err := lookPathFn("osascript"); err != nil {
		return ActionResult{}, false
	}

	const script = `on run argv
	set targetName to item 1 of argv
	tell application "System Events"
		set runningApps to name of every application process
	end tell

	if runningApps contains "iTerm2" then
		tell application "iTerm2"
			repeat with w in windows
				repeat with t in tabs of w
					repeat with s in sessions of t
						if (name of s) contains targetName then
							select t
							select s
							set index of w to 1
							activate
							return "iTerm2"
						end if
					end repeat
				end repeat
			end repeat
		end tell
	end if

	if runningApps contains "Terminal" then
		tell application "Terminal"
			repeat with w in windows
				repeat with t in tabs of w
					if (custom title of t) contains targetName or (name of w) contains targetName then
						set selected tab of w to t
						set index of w to 1
						activate
						return "Terminal"
					end if
				end repeat
			end repeat
		end tell
	end if

	repeat with appName in {"Cursor", "Visual Studio Code"}
		set appStr to appName as text
		if runningApps contains appStr then
			tell application "System Events"
				tell process appStr
					repeat with w in windows
						if (name of w) contains targetName then
							perform action "AXRaise" of w
							set frontmost to true
							return appStr
						end if
					end repeat
				end tell
			end tell
		end if
	end repeat

	return ""
end run`

	out, err := runCmd("osascript", "-e", script, "--", base)
	if err != nil {
		return ActionResult{}, false
	}
	appName := strings.TrimSpace(out)
	if appName == "" {
		return ActionResult{}, false
	}
	return ActionResult{
		OK:      true,
		Method:  "applescript",
		Message: fmt.Sprintf("Focused %s window matching %q", appName, base),
	}, true
}

func focusLinuxWindow(workspace string) (ActionResult, bool) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return ActionResult{}, false
	}
	base := filepath.Base(filepath.Clean(ws))
	if base == "" || base == "." || base == string(os.PathSeparator) {
		return ActionResult{}, false
	}

	if _, err := lookPathFn("wmctrl"); err == nil {
		if _, err := runCmd("wmctrl", "-a", base); err == nil {
			return ActionResult{
				OK:      true,
				Method:  "wmctrl",
				Message: fmt.Sprintf("Focused window matching %q via wmctrl", base),
			}, true
		}
	}

	if _, err := lookPathFn("xdotool"); err == nil {
		if _, err := runCmd("xdotool", "search", "--name", base, "windowactivate"); err == nil {
			return ActionResult{
				OK:      true,
				Method:  "xdotool",
				Message: fmt.Sprintf("Focused window matching %q via xdotool", base),
			}, true
		}
	}

	return ActionResult{}, false
}

func focusIDEWorkspace(workspace string) (ActionResult, bool) {
	ws := strings.TrimSpace(workspace)
	if ws == "" {
		return ActionResult{}, false
	}
	absWS, err := filepath.Abs(filepath.Clean(ws))
	if err != nil {
		return ActionResult{}, false
	}
	info, err := os.Stat(absWS)
	if err != nil || !info.IsDir() {
		return ActionResult{}, false
	}

	ides := []struct {
		bin   string
		label string
	}{
		{bin: "cursor", label: "Cursor"},
		{bin: "code", label: "VS Code"},
	}

	for _, ide := range ides {
		binPath, err := lookPathFn(ide.bin)
		if err != nil {
			continue
		}
		// Invoke without -r so the IDE raises the existing window for this folder
		// rather than replacing another open workspace window.
		if err := startDetachedFn(binPath, absWS); err == nil {
			return ActionResult{
				OK:      true,
				Method:  ide.bin,
				Message: fmt.Sprintf("Focused workspace in %s", ide.label),
			}, true
		}
	}

	return ActionResult{}, false
}

func procAncestors(pid int) map[int]bool {
	if runtime.GOOS != "linux" || pid <= 1 {
		return nil
	}
	ancestors := make(map[int]bool)
	cur := pid
	for depth := 0; depth < 64 && cur > 1; depth++ {
		ppid, ok := readProcPPID(cur)
		if !ok || ppid <= 1 || ancestors[ppid] {
			break
		}
		ancestors[ppid] = true
		cur = ppid
	}
	return ancestors
}

func readProcPPID(pid int) (int, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, false
	}
	return parseProcStatPPID(string(data))
}

func parseProcStatPPID(statContent string) (int, bool) {
	// /proc/<pid>/stat format: "<pid> (<comm>) <state> <ppid> ..."
	// comm may contain spaces or parentheses, so locate the final ')'.
	idx := strings.LastIndexByte(statContent, ')')
	if idx < 0 || idx+1 >= len(statContent) {
		return 0, false
	}
	fields := strings.Fields(statContent[idx+1:])
	if len(fields) < 2 {
		return 0, false
	}
	ppid, err := strconv.Atoi(fields[1])
	if err != nil {
		return 0, false
	}
	return ppid, true
}

func readProcCmdline(pid int) (string, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return "", err
	}
	return string(bytes.ReplaceAll(data, []byte{0}, []byte{' '})), nil
}

func isKnownAgentCmdline(cmdline string) bool {
	lower := strings.ToLower(strings.TrimSpace(cmdline))
	if lower == "" {
		return false
	}
	fields := strings.Fields(lower)
	for _, field := range fields {
		base := filepath.Base(field)
		for _, pat := range knownAgentPatterns {
			if base == pat || strings.HasPrefix(base, pat) || strings.Contains(base, pat) {
				return true
			}
		}
	}
	return false
}

func sanitizeNudgeText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if unicode.IsControl(r) {
			if r == '\t' || r == '\n' || r == '\r' {
				b.WriteByte(' ')
			}
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	runes := []rune(clean)
	if len(runes) > maxNudgeChars {
		clean = strings.TrimSpace(string(runes[:maxNudgeChars]))
	}
	return clean
}
