package spawner

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	// StatusRunning indicates the managed agent process is currently running.
	StatusRunning = "running"
	// StatusExited indicates the managed agent process exited cleanly with exit code 0.
	StatusExited = "exited"
	// StatusStopped indicates the managed agent process was stopped by an operator or shutdown.
	StatusStopped = "stopped"
	// StatusError indicates the managed agent process exited with a non-zero exit code or error.
	StatusError = "error"

	maxOutputLines    = 600
	maxInputChars     = 1024
	emitDebounceDelay = 600 * time.Millisecond
	worktreesDirName  = ".agents-view-worktrees"
)

// HookIngestor decouples the spawner from internal/store.
type HookIngestor interface {
	IngestHook(h model.HookEvent) model.ActivityEvent
}

// SpawnRequest specifies parameters for launching a managed coding agent.
type SpawnRequest struct {
	AgentKind   model.AgentKind `json:"agent_kind"` // claude, codex, gemini, aider, opencode, custom
	RepoPath    string          `json:"repo_path"`
	Prompt      string          `json:"prompt"`
	BranchName  string          `json:"branch_name,omitempty"`
	Model       string          `json:"model,omitempty"`
	UseWorktree *bool           `json:"use_worktree,omitempty"` // default true
	UsePTY      *bool           `json:"use_pty,omitempty"`
}

// ManagedRun represents the observable metadata and status of a spawned agent run.
type ManagedRun struct {
	ID           string          `json:"id"`
	AgentID      string          `json:"agent_id"`
	AgentName    string          `json:"agent_name"`
	AgentKind    model.AgentKind `json:"agent_kind"`
	RepoPath     string          `json:"repo_path"`
	WorktreePath string          `json:"worktree_path,omitempty"`
	Branch       string          `json:"branch,omitempty"`
	Prompt       string          `json:"prompt"`
	Model        string          `json:"model,omitempty"`
	PID          int             `json:"pid"`
	Status       string          `json:"status"` // running, exited, stopped, error
	ExitCode     *int            `json:"exit_code,omitempty"`
	Error        string          `json:"error,omitempty"`
	StartedAt    time.Time       `json:"started_at"`
	EndedAt      *time.Time      `json:"ended_at,omitempty"`
	OutputLines  int             `json:"output_lines"`
	PTYActive    bool            `json:"pty_active,omitempty"`
}

// OutputChunk returns an incremental slice of buffered output lines for a managed run.
type OutputChunk struct {
	RunID     string   `json:"run_id"`
	Status    string   `json:"status"`
	FromIndex int      `json:"from_index"`
	NextIndex int      `json:"next_index"`
	Lines     []string `json:"lines"`
}

// CleanupResult reports the outcome of removing a managed run's isolated git worktree.
type CleanupResult struct {
	OK           bool   `json:"ok"`
	WorktreePath string `json:"worktree_path,omitempty"`
	Branch       string `json:"branch,omitempty"`
	Message      string `json:"message"`
}

// MergeResult reports the outcome of merging a managed run's worktree branch back into its repo.
type MergeResult struct {
	OK      bool   `json:"ok"`
	Branch  string `json:"branch,omitempty"`
	Message string `json:"message"`
	Diff    string `json:"diff,omitempty"`
}

type managedProcess struct {
	mu          sync.RWMutex
	run         ManagedRun
	gitRepoRoot string
	runDir      string
	project     string
	cmd         *exec.Cmd

	stdinMu   sync.Mutex
	stdin     io.WriteCloser
	isPTY     bool
	ptyCloser io.Closer

	stopping bool
	doneCh   chan struct{}

	lines      []string
	baseIndex  int
	totalLines int
}

// Manager spawns, monitors, and manages isolated coding agent processes and their git worktrees.
type Manager struct {
	ingestor HookIngestor

	mu      sync.RWMutex
	runs    map[string]*managedProcess
	byAgent map[string]*managedProcess
	seq     atomic.Uint64
}

// NewManager creates a new agent process Manager connected to the given HookIngestor.
func NewManager(ingestor HookIngestor) *Manager {
	return &Manager{
		ingestor: ingestor,
		runs:     make(map[string]*managedProcess),
		byAgent:  make(map[string]*managedProcess),
	}
}

// Spawn launches a coding agent process, optionally inside a freshly created isolated git worktree.
func (m *Manager) Spawn(req SpawnRequest) (ManagedRun, error) {
	rawRepo := strings.TrimSpace(req.RepoPath)
	if rawRepo == "" {
		return ManagedRun{}, errors.New("repo_path is required")
	}
	absRepo, err := filepath.Abs(filepath.Clean(rawRepo))
	if err != nil {
		return ManagedRun{}, fmt.Errorf("resolve repo_path: %w", err)
	}
	info, err := os.Stat(absRepo)
	if err != nil {
		return ManagedRun{}, fmt.Errorf("repo_path does not exist: %w", err)
	}
	if !info.IsDir() {
		return ManagedRun{}, fmt.Errorf("repo_path %q is not a directory", absRepo)
	}

	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" {
		return ManagedRun{}, errors.New("prompt is required")
	}

	kind := req.AgentKind
	if kind == "" {
		kind = model.KindClaude
	}
	modelName := strings.TrimSpace(req.Model)
	useWorktree := true
	if req.UseWorktree != nil {
		useWorktree = *req.UseWorktree
	}
	usePTY := false
	if req.UsePTY != nil {
		usePTY = *req.UsePTY
	}

	binName, args, err := buildAgentCommand(kind, prompt, modelName)
	if err != nil {
		return ManagedRun{}, err
	}

	id := m.nextID()
	shortID := id
	if len(shortID) > 8 {
		shortID = shortID[:8]
	}

	runDir := absRepo
	gitRepoRoot := ""
	worktreePath := ""
	branch := ""

	cleanupNewWorktree := func() {
		if worktreePath != "" && gitRepoRoot != "" {
			_, _ = runGit(gitRepoRoot, "worktree", "remove", "--force", worktreePath)
			_ = os.RemoveAll(worktreePath)
		}
		if branch != "" && gitRepoRoot != "" {
			_, _ = runGit(gitRepoRoot, "branch", "-D", branch)
		}
	}

	if useWorktree {
		if topOut, gitErr := runGit(absRepo, "rev-parse", "--show-toplevel"); gitErr == nil {
			repoRoot := filepath.Clean(strings.TrimSpace(topOut))
			if repoRoot != "" {
				gitRepoRoot = repoRoot
				slugSource := strings.TrimSpace(req.BranchName)
				if slugSource == "" {
					slugSource = prompt
				}
				slugSource = strings.TrimPrefix(slugSource, "av/")
				branchSlug := sanitizeSlug(slugSource, string(kind))
				branch = fmt.Sprintf("av/%s-%s", branchSlug, shortID)

				wtParent := filepath.Join(filepath.Dir(repoRoot), worktreesDirName)
				if mkErr := os.MkdirAll(wtParent, 0o755); mkErr != nil {
					return ManagedRun{}, fmt.Errorf("create worktrees directory: %w", mkErr)
				}
				wtPath := filepath.Join(wtParent, fmt.Sprintf("%s-%s", filepath.Base(repoRoot), shortID))
				if out, wtErr := runGit(repoRoot, "worktree", "add", "-b", branch, wtPath); wtErr != nil {
					return ManagedRun{}, fmt.Errorf("create git worktree: %w (%s)", wtErr, strings.TrimSpace(out))
				}
				worktreePath = wtPath
				runDir = wtPath
			}
		}
	}

	binPath, err := exec.LookPath(binName)
	if err != nil {
		cleanupNewWorktree()
		return ManagedRun{}, fmt.Errorf("CLI binary '%s' not found in PATH", binName)
	}

	cmd := exec.Command(binPath, args...)
	cmd.Dir = runDir

	var (
		stdinWriter io.WriteCloser
		outReader   io.ReadCloser
		outWriter   *os.File
		ptySlave    *os.File
		ptyCloser   io.Closer
		ptyActive   bool
	)

	if usePTY {
		if master, slave, ptyErr := openPTYFunc(); ptyErr == nil {
			ptyActive = true
			ptySlave = slave
			ptyFile := &onceCloseFile{f: master}
			ptyCloser = ptyFile
			stdinWriter = ptyFile
			outReader = ptyFile
			cmd.Stdin = slave
			cmd.Stdout = slave
			cmd.Stderr = slave
			configureCmdProcAttr(cmd, true)
		}
	}

	if !ptyActive {
		configureCmdProcAttr(cmd, false)
		stdinPipe, err := cmd.StdinPipe()
		if err != nil {
			cleanupNewWorktree()
			return ManagedRun{}, fmt.Errorf("create stdin pipe: %w", err)
		}
		pipeReader, pipeWriter, err := os.Pipe()
		if err != nil {
			_ = stdinPipe.Close()
			cleanupNewWorktree()
			return ManagedRun{}, fmt.Errorf("create output pipe: %w", err)
		}
		stdinWriter = stdinPipe
		outReader = pipeReader
		outWriter = pipeWriter
		cmd.Stdout = pipeWriter
		cmd.Stderr = pipeWriter
	}

	if usePTY || ptyActive {
		cmd.Env = withEnvOverrides(os.Environ(), map[string]string{
			"TERM":           "xterm-256color",
			"CLICOLOR_FORCE": "1",
		})
	}

	if err := cmd.Start(); err != nil {
		if ptyActive {
			_ = ptySlave.Close()
			_ = ptyCloser.Close()
		} else {
			_ = stdinWriter.Close()
			_ = outReader.Close()
			_ = outWriter.Close()
		}
		cleanupNewWorktree()
		return ManagedRun{}, fmt.Errorf("start agent process: %w", err)
	}
	if ptyActive {
		// Close parent's slave handle so master receives EOF/EIO as soon as the child exits.
		_ = ptySlave.Close()
	} else {
		// Close parent's write end so outReader receives EOF as soon as the child exits.
		_ = outWriter.Close()
	}

	now := time.Now()
	projectName := filepath.Base(absRepo)
	agentID := "managed-" + id
	agentName := fmt.Sprintf("%s (%s)", model.DisplayNameForKind(kind), projectName)

	proc := &managedProcess{
		run: ManagedRun{
			ID:           id,
			AgentID:      agentID,
			AgentName:    agentName,
			AgentKind:    kind,
			RepoPath:     absRepo,
			WorktreePath: worktreePath,
			Branch:       branch,
			Prompt:       prompt,
			Model:        modelName,
			PID:          cmd.Process.Pid,
			Status:       StatusRunning,
			StartedAt:    now,
			PTYActive:    ptyActive,
		},
		gitRepoRoot: gitRepoRoot,
		runDir:      runDir,
		project:     projectName,
		cmd:         cmd,
		stdin:       stdinWriter,
		isPTY:       ptyActive,
		ptyCloser:   ptyCloser,
		doneCh:      make(chan struct{}),
		lines:       make([]string, 0, 64),
	}

	m.mu.Lock()
	m.runs[id] = proc
	m.byAgent[agentID] = proc
	m.mu.Unlock()

	m.ingest(model.HookEvent{
		AgentID:   proc.run.AgentID,
		AgentName: proc.run.AgentName,
		AgentKind: proc.run.AgentKind,
		State:     model.StateCoding,
		Model:     proc.run.Model,
		Workspace: runDir,
		Project:   projectName,
		GitBranch: branch,
		Type:      "status",
		Tool:      "spawn",
		Summary:   truncate(prompt, 120),
	})

	readerDone := make(chan struct{})
	emitterDone := make(chan struct{})
	notifyCh := make(chan struct{}, 1)

	go m.readOutputLoop(proc, outReader, notifyCh, readerDone)
	go m.emitActivityLoop(proc, notifyCh, readerDone, emitterDone)
	go m.waitProcess(proc, readerDone, emitterDone)

	return proc.snapshot(), nil
}

// List returns snapshots of all managed runs sorted newest-first.
func (m *Manager) List() []ManagedRun {
	m.mu.RLock()
	procs := make([]*managedProcess, 0, len(m.runs))
	for _, p := range m.runs {
		procs = append(procs, p)
	}
	m.mu.RUnlock()

	out := make([]ManagedRun, 0, len(procs))
	for _, p := range procs {
		out = append(out, p.snapshot())
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.After(out[j].StartedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// Get returns a managed run snapshot by its run ID.
func (m *Manager) Get(id string) (ManagedRun, bool) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return ManagedRun{}, false
	}
	return p.snapshot(), true
}

// GetByAgentID returns a managed run snapshot by its corresponding store AgentID.
func (m *Manager) GetByAgentID(agentID string) (ManagedRun, bool) {
	m.mu.RLock()
	p, ok := m.byAgent[agentID]
	m.mu.RUnlock()
	if !ok {
		return ManagedRun{}, false
	}
	return p.snapshot(), true
}

// GetOutput returns buffered terminal output lines starting at index since.
// If older lines have been evicted from the ring buffer, FromIndex reflects the oldest retained line.
func (m *Manager) GetOutput(id string, since int) (OutputChunk, bool) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return OutputChunk{}, false
	}

	if since < 0 {
		since = 0
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	from := since
	if from < p.baseIndex {
		from = p.baseIndex
	}
	if from > p.totalLines {
		from = p.totalLines
	}

	start := from - p.baseIndex
	count := len(p.lines) - start
	lines := make([]string, count)
	if count > 0 {
		copy(lines, p.lines[start:])
	}

	return OutputChunk{
		RunID:     p.run.ID,
		Status:    p.run.Status,
		FromIndex: from,
		NextIndex: p.totalLines,
		Lines:     lines,
	}, true
}

// SendInput writes a sanitized line of text followed by a newline to an active run's stdin pipe.
func (m *Manager) SendInput(id, text string) error {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}

	p.mu.RLock()
	status := p.run.Status
	stopping := p.stopping
	p.mu.RUnlock()

	if status != StatusRunning || stopping {
		return fmt.Errorf("run %q is not running (status: %s)", id, status)
	}

	sanitized := sanitizeInput(text)

	p.stdinMu.Lock()
	defer p.stdinMu.Unlock()
	if p.stdin == nil {
		return fmt.Errorf("run %q stdin is closed", id)
	}
	if _, err := io.WriteString(p.stdin, sanitized+"\n"); err != nil {
		return fmt.Errorf("write to stdin: %w", err)
	}
	return nil
}

// Stop gracefully terminates a running managed agent process group via SIGTERM.
func (m *Manager) Stop(id string) error {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("run %q not found", id)
	}

	p.mu.Lock()
	if p.run.Status != StatusRunning {
		status := p.run.Status
		p.mu.Unlock()
		return fmt.Errorf("run %q is not running (status: %s)", id, status)
	}
	p.stopping = true
	pid := p.run.PID
	p.mu.Unlock()

	p.closeStdin()

	if pid > 0 {
		if err := terminateProcess(p.cmd, pid, false); err != nil {
			return fmt.Errorf("send SIGTERM to process group %d: %w", pid, err)
		}
		go func(cmd *exec.Cmd, pgid int, done <-chan struct{}) {
			timer := time.NewTimer(5 * time.Second)
			defer timer.Stop()
			select {
			case <-done:
			case <-timer.C:
				_ = terminateProcess(cmd, pgid, true)
			}
		}(p.cmd, pid, p.doneCh)
	}
	return nil
}

// CleanupWorktree removes a finished run's isolated git worktree and optionally deletes its branch.
func (m *Manager) CleanupWorktree(id string, deleteBranch bool) (CleanupResult, error) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return CleanupResult{}, fmt.Errorf("run %q not found", id)
	}

	p.mu.RLock()
	status := p.run.Status
	wtPath := p.run.WorktreePath
	branch := p.run.Branch
	repoRoot := p.gitRepoRoot
	p.mu.RUnlock()

	if status == StatusRunning {
		msg := "cannot remove worktree while agent run is still running"
		return CleanupResult{OK: false, WorktreePath: wtPath, Branch: branch, Message: msg}, errors.New(msg)
	}
	if wtPath == "" || repoRoot == "" {
		msg := "run does not have an isolated worktree"
		return CleanupResult{OK: false, Message: msg}, errors.New(msg)
	}

	absWT, err := verifyManagedWorktreePath(wtPath, repoRoot)
	if err != nil {
		return CleanupResult{OK: false, WorktreePath: wtPath, Branch: branch, Message: err.Error()}, err
	}

	if out, rmErr := runGit(repoRoot, "worktree", "remove", "--force", absWT); rmErr != nil {
		if _, statErr := os.Stat(absWT); errors.Is(statErr, os.ErrNotExist) {
			_, _ = runGit(repoRoot, "worktree", "prune")
		} else {
			msg := fmt.Sprintf("failed to remove worktree: %s", strings.TrimSpace(out))
			return CleanupResult{OK: false, WorktreePath: absWT, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, rmErr)
		}
	}

	deletedBranch := ""
	if deleteBranch && branch != "" {
		if out, brErr := runGit(repoRoot, "branch", "-D", branch); brErr != nil {
			msg := fmt.Sprintf("worktree removed, but failed to delete branch %s: %s", branch, strings.TrimSpace(out))
			p.mu.Lock()
			p.run.WorktreePath = ""
			p.mu.Unlock()
			return CleanupResult{OK: false, WorktreePath: absWT, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, brErr)
		}
		deletedBranch = branch
	}

	p.mu.Lock()
	p.run.WorktreePath = ""
	if deletedBranch != "" {
		p.run.Branch = ""
	}
	p.mu.Unlock()

	msg := fmt.Sprintf("removed worktree %s", filepath.Base(absWT))
	if deletedBranch != "" {
		msg = fmt.Sprintf("removed worktree %s and deleted branch %s", filepath.Base(absWT), deletedBranch)
	}
	return CleanupResult{
		OK:           true,
		WorktreePath: absWT,
		Branch:       branch,
		Message:      msg,
	}, nil
}

// MergeWorktree merges a finished run's committed worktree branch into its parent repository.
func (m *Manager) MergeWorktree(id string) (MergeResult, error) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return MergeResult{}, fmt.Errorf("run %q not found", id)
	}

	p.mu.RLock()
	status := p.run.Status
	wtPath := p.run.WorktreePath
	branch := p.run.Branch
	repoRoot := p.gitRepoRoot
	p.mu.RUnlock()

	if status == StatusRunning {
		msg := "cannot merge worktree while agent run is still running"
		return MergeResult{OK: false, Branch: branch, Message: msg}, errors.New(msg)
	}
	if wtPath == "" || branch == "" || repoRoot == "" {
		msg := "run does not have a worktree branch to merge"
		return MergeResult{OK: false, Branch: branch, Message: msg}, errors.New(msg)
	}

	if _, err := os.Stat(wtPath); err != nil {
		msg := fmt.Sprintf("worktree path does not exist: %s", wtPath)
		return MergeResult{OK: false, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, err)
	}

	statusOut, err := runGit(wtPath, "status", "--porcelain")
	if err != nil {
		msg := fmt.Sprintf("failed to inspect worktree git status: %s", strings.TrimSpace(statusOut))
		return MergeResult{OK: false, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, err)
	}
	if strings.TrimSpace(statusOut) != "" {
		msg := "worktree has uncommitted changes; please commit them in the worktree before merging to avoid losing work"
		return MergeResult{OK: false, Branch: branch, Message: msg}, errors.New(msg)
	}

	diffStat, _ := runGit(repoRoot, "diff", "--stat", "HEAD..."+branch)
	mergeOut, err := runGit(repoRoot, "merge", "--no-edit", branch)
	if err != nil {
		msg := fmt.Sprintf("git merge %s failed: %s", branch, strings.TrimSpace(mergeOut))
		return MergeResult{OK: false, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, err)
	}

	msg := strings.TrimSpace(mergeOut)
	if msg == "" {
		msg = fmt.Sprintf("merged branch %s cleanly", branch)
	}
	return MergeResult{
		OK:      true,
		Branch:  branch,
		Message: msg,
		Diff:    strings.TrimSpace(diffStat),
	}, nil
}

// Shutdown gracefully stops all currently running managed agent processes.
func (m *Manager) Shutdown() {
	m.mu.RLock()
	active := make([]*managedProcess, 0)
	for _, p := range m.runs {
		p.mu.Lock()
		if p.run.Status == StatusRunning {
			p.stopping = true
			active = append(active, p)
		}
		p.mu.Unlock()
	}
	m.mu.RUnlock()

	if len(active) == 0 {
		return
	}

	for _, p := range active {
		p.closeStdin()
		p.mu.RLock()
		pid := p.run.PID
		p.mu.RUnlock()
		if pid > 0 {
			_ = terminateProcess(p.cmd, pid, false)
		}
	}

	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()

	for _, p := range active {
		select {
		case <-p.doneCh:
		case <-deadline.C:
			for _, rem := range active {
				rem.mu.RLock()
				pid := rem.run.PID
				stillRunning := rem.run.Status == StatusRunning
				rem.mu.RUnlock()
				if stillRunning && pid > 0 {
					_ = terminateProcess(rem.cmd, pid, true)
				}
			}
			killWait := time.NewTimer(1 * time.Second)
			for _, rem := range active {
				select {
				case <-rem.doneCh:
				case <-killWait.C:
				}
			}
			killWait.Stop()
			return
		}
	}
}

func (m *Manager) readOutputLoop(p *managedProcess, r io.ReadCloser, notifyCh chan<- struct{}, done chan<- struct{}) {
	defer close(done)
	defer r.Close()

	reader := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			cleaned := strings.TrimRight(line, "\r\n")
			p.appendLine(cleaned)
			select {
			case notifyCh <- struct{}{}:
			default:
			}
		}
		if err != nil {
			return
		}
	}
}

func (m *Manager) emitActivityLoop(p *managedProcess, notifyCh <-chan struct{}, readerDone <-chan struct{}, done chan<- struct{}) {
	defer close(done)

	var timer *time.Timer
	var timerC <-chan time.Time
	lastEmit := time.Time{}

	stopTimer := func() {
		if timer != nil {
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer = nil
			timerC = nil
		}
	}
	defer stopTimer()

	emitLatest := func() {
		line, ok := p.lastLine()
		if !ok || strings.TrimSpace(line) == "" {
			return
		}
		state, evType := classifyOutputLine(line)
		p.mu.RLock()
		ev := model.HookEvent{
			AgentID:   p.run.AgentID,
			AgentName: p.run.AgentName,
			AgentKind: p.run.AgentKind,
			State:     state,
			Model:     p.run.Model,
			Workspace: p.runDir,
			Project:   p.project,
			GitBranch: p.run.Branch,
			Type:      evType,
			Summary:   truncate(strings.TrimSpace(line), 120),
		}
		p.mu.RUnlock()
		m.ingest(ev)
		lastEmit = time.Now()
	}

	for {
		select {
		case <-readerDone:
			return
		case <-notifyCh:
			if lastEmit.IsZero() || time.Since(lastEmit) >= emitDebounceDelay {
				stopTimer()
				emitLatest()
			} else if timer == nil {
				wait := emitDebounceDelay - time.Since(lastEmit)
				if wait <= 0 {
					wait = emitDebounceDelay
				}
				timer = time.NewTimer(wait)
				timerC = timer.C
			}
		case <-timerC:
			timer = nil
			timerC = nil
			emitLatest()
		}
	}
}

func (m *Manager) waitProcess(p *managedProcess, readerDone <-chan struct{}, emitterDone <-chan struct{}) {
	defer close(p.doneCh)

	waitErr := p.cmd.Wait()
	p.closeStdin()

	// Wait for output reader and activity emitter to drain cleanly so output is complete before status changes.
	select {
	case <-readerDone:
	case <-time.After(2 * time.Second):
	}
	p.closePTY()
	select {
	case <-emitterDone:
	case <-time.After(1 * time.Second):
	}

	now := time.Now()
	exitCode := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			exitCode = -1
		}
	}

	p.mu.Lock()
	code := exitCode
	ended := now
	p.run.ExitCode = &code
	p.run.EndedAt = &ended

	var finalState model.AgentState
	var finalType string
	var finalSummary string
	durationMs := now.Sub(p.run.StartedAt).Milliseconds()

	switch {
	case p.stopping:
		p.run.Status = StatusStopped
		finalState = model.StateIdle
		finalType = "status"
		finalSummary = "Stopped by operator"
	case waitErr == nil:
		p.run.Status = StatusExited
		finalState = model.StateIdle
		finalType = "status"
		finalSummary = fmt.Sprintf("Completed (exit 0) in %s", now.Sub(p.run.StartedAt).Round(time.Millisecond))
	default:
		p.run.Status = StatusError
		p.run.Error = waitErr.Error()
		finalState = model.StateError
		finalType = "error"
		finalSummary = fmt.Sprintf("Exited with code %d", code)
	}

	ev := model.HookEvent{
		AgentID:    p.run.AgentID,
		AgentName:  p.run.AgentName,
		AgentKind:  p.run.AgentKind,
		State:      finalState,
		Model:      p.run.Model,
		Workspace:  p.runDir,
		Project:    p.project,
		GitBranch:  p.run.Branch,
		Type:       finalType,
		Summary:    finalSummary,
		ExitCode:   &code,
		DurationMs: durationMs,
	}
	if p.run.Error != "" {
		ev.Error = p.run.Error
	}
	p.mu.Unlock()

	m.ingest(ev)
}

func (m *Manager) ingest(h model.HookEvent) {
	if m.ingestor != nil {
		m.ingestor.IngestHook(h)
	}
}

func (m *Manager) nextID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	n := m.seq.Add(1)
	return fmt.Sprintf("%08x", (uint64(time.Now().UnixNano())^n)&0xffffffff)
}

func (p *managedProcess) appendLine(line string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.lines) >= maxOutputLines {
		copy(p.lines, p.lines[1:])
		p.lines[len(p.lines)-1] = line
		p.baseIndex++
	} else {
		p.lines = append(p.lines, line)
	}
	p.totalLines = p.baseIndex + len(p.lines)
	p.run.OutputLines = p.totalLines
}

func (p *managedProcess) lastLine() (string, bool) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if len(p.lines) == 0 {
		return "", false
	}
	return p.lines[len(p.lines)-1], true
}

func (p *managedProcess) closeStdin() {
	p.stdinMu.Lock()
	defer p.stdinMu.Unlock()
	if p.stdin != nil {
		if !p.isPTY {
			_ = p.stdin.Close()
		}
		p.stdin = nil
	}
}

func (p *managedProcess) closePTY() {
	if p.ptyCloser != nil {
		_ = p.ptyCloser.Close()
	}
}

var openPTYFunc = openPTY

type onceCloseFile struct {
	f    *os.File
	once sync.Once
}

func (o *onceCloseFile) Read(b []byte) (int, error)  { return o.f.Read(b) }
func (o *onceCloseFile) Write(b []byte) (int, error) { return o.f.Write(b) }
func (o *onceCloseFile) Close() error {
	var err error
	o.once.Do(func() {
		err = o.f.Close()
	})
	return err
}

func withEnvOverrides(base []string, overrides map[string]string) []string {
	out := make([]string, 0, len(base)+len(overrides))
	seen := make(map[string]bool, len(overrides))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok {
			if val, exists := overrides[k]; exists {
				out = append(out, k+"="+val)
				seen[k] = true
				continue
			}
		}
		out = append(out, kv)
	}
	for k, v := range overrides {
		if !seen[k] {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func (p *managedProcess) snapshot() ManagedRun {
	p.mu.RLock()
	defer p.mu.RUnlock()
	cp := p.run
	if p.run.ExitCode != nil {
		v := *p.run.ExitCode
		cp.ExitCode = &v
	}
	if p.run.EndedAt != nil {
		t := *p.run.EndedAt
		cp.EndedAt = &t
	}
	return cp
}

func buildAgentCommand(kind model.AgentKind, prompt, modelName string) (string, []string, error) {
	switch kind {
	case model.KindClaude:
		args := []string{"-p", prompt, "--output-format", "text"}
		if modelName != "" {
			args = append(args, "--model", modelName)
		}
		return "claude", args, nil
	case model.KindCodex:
		args := []string{"exec", prompt}
		if modelName != "" {
			args = append(args, "-m", modelName)
		}
		return "codex", args, nil
	case model.KindGemini:
		args := []string{"-p", prompt}
		if modelName != "" {
			args = append(args, "-m", modelName)
		}
		return "gemini", args, nil
	case model.KindAider:
		args := []string{"--message", prompt, "--yes-always"}
		if modelName != "" {
			args = append(args, "--model", modelName)
		}
		return "aider", args, nil
	case model.KindOpenCode:
		return "opencode", []string{"run", prompt}, nil
	case model.KindCustom:
		return "sh", []string{"-c", prompt}, nil
	default:
		return "", nil, fmt.Errorf("unsupported agent kind %q", kind)
	}
}

func verifyManagedWorktreePath(wtPath, repoRoot string) (string, error) {
	absWT, err := filepath.Abs(filepath.Clean(wtPath))
	if err != nil {
		return "", fmt.Errorf("resolve worktree path: %w", err)
	}
	absRepo, err := filepath.Abs(filepath.Clean(repoRoot))
	if err != nil {
		return "", fmt.Errorf("resolve repo path: %w", err)
	}
	if absWT == absRepo {
		return "", errors.New("refusing to remove main repository directory")
	}
	parentDir := filepath.Dir(absWT)
	if filepath.Base(parentDir) != worktreesDirName {
		return "", fmt.Errorf("refusing to remove path outside %s: %s", worktreesDirName, absWT)
	}
	return absWT, nil
}

func runGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func sanitizeSlug(s, fallback string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case r == '-' || r == '_' || r == '/' || unicode.IsSpace(r):
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 32 {
			break
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = strings.Trim(strings.ToLower(fallback), "-")
	}
	if slug == "" {
		slug = "task"
	}
	return slug
}

func sanitizeInput(s string) string {
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.TrimRight(s, "\n")
	runes := []rune(s)
	if len(runes) > maxInputChars {
		return string(runes[:maxInputChars])
	}
	return s
}

func truncate(s string, maxLen int) string {
	if maxLen <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return string(runes[:maxLen])
	}
	return string(runes[:maxLen-3]) + "..."
}

func classifyOutputLine(line string) (model.AgentState, string) {
	lower := strings.ToLower(strings.TrimSpace(line))
	if strings.Contains(lower, "error:") ||
		strings.Contains(lower, "fatal:") ||
		strings.Contains(lower, "panic:") ||
		strings.Contains(lower, "traceback") {
		return model.StateError, "error"
	}
	if strings.HasPrefix(lower, "$ ") ||
		strings.HasPrefix(lower, "+ ") ||
		strings.Contains(lower, "running ") ||
		strings.Contains(lower, "go test") ||
		strings.Contains(lower, "npm ") ||
		strings.Contains(lower, "pytest") {
		return model.StateRunningCmd, "command"
	}
	return model.StateCoding, "message"
}
