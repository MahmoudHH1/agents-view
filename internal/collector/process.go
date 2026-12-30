package collector

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

// ProcessCollector periodically scans local OS processes for known coding agents.
type ProcessCollector struct {
	store    *store.Store
	interval time.Duration
	selfPID  int
}

// NewProcessCollector creates a process scanner with the given polling interval.
func NewProcessCollector(st *store.Store, interval time.Duration) *ProcessCollector {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	return &ProcessCollector{
		store:    st,
		interval: interval,
		selfPID:  os.Getpid(),
	}
}

// Run starts polling until ctx is canceled.
func (p *ProcessCollector) Run(ctx context.Context) {
	p.ScanOnce()
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.ScanOnce()
		}
	}
}

// ScanOnce inspects currently running processes and syncs matches into the store.
func (p *ProcessCollector) ScanOnce() {
	var agents []model.Agent
	if runtime.GOOS == "windows" {
		agents = p.scanWindows()
	} else {
		agents = p.scanUnix()
	}
	p.store.SyncProcessAgents(agents)
}

func (p *ProcessCollector) scanUnix() []model.Agent {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid=,pcpu=,pmem=,comm=,args=")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	now := time.Now()
	var found []model.Agent
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 1 || pid == p.selfPID {
			continue
		}
		cpuPct, _ := strconv.ParseFloat(fields[1], 64)
		memPct, _ := strconv.ParseFloat(fields[2], 64)
		comm := fields[3]
		args := strings.Join(fields[4:], " ")

		kind, ok := MatchAgentProcess(comm, args)
		if !ok {
			continue
		}

		workspace := readProcessCWD(pid)
		if isIdleIDEHelper(kind, args, workspace, cpuPct) {
			continue
		}
		project := ""
		branch := ""
		if workspace != "" {
			project = filepath.Base(workspace)
			branch = DetectGitBranch(workspace)
		}

		state := model.StateWaiting
		action := "Standing by (process active)"
		if cpuPct >= 15.0 {
			state = model.StateCoding
			action = fmt.Sprintf("Active coding (%.1f%% CPU)", cpuPct)
		} else if cpuPct >= 5.0 {
			state = model.StateThinking
			action = fmt.Sprintf("Active processing (%.1f%% CPU)", cpuPct)
		}

		sessionID := readProcessSessionID(pid, kind)

		name := model.DisplayNameForKind(kind)
		if project != "" {
			name = fmt.Sprintf("%s · %s", name, project)
		} else {
			name = fmt.Sprintf("%s #%d", name, pid)
		}

		found = append(found, model.Agent{
			ID:             fmt.Sprintf("proc-%s-%d", kind, pid),
			Name:           name,
			Kind:           kind,
			State:          state,
			Workspace:      workspace,
			Project:        project,
			GitBranch:      branch,
			PID:            pid,
			CPUPercent:     cpuPct,
			MemPercent:     memPct,
			CurrentAction:  action,
			Source:         "process",
			SessionID:      sessionID,
			StartedAt:      now,
			LastActivityAt: now,
		})
	}
	return found
}

func (p *ProcessCollector) scanWindows() []model.Agent {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "tasklist", "/FO", "CSV", "/NH")
	out, err := cmd.Output()
	if err != nil {
		return nil
	}

	now := time.Now()
	var found []model.Agent
	scanner := bufio.NewScanner(bytes.NewReader(out))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		parts := strings.Split(line, ",")
		if len(parts) < 2 {
			continue
		}
		image := strings.Trim(parts[0], "\"")
		pidStr := strings.Trim(parts[1], "\"")
		pid, err := strconv.Atoi(pidStr)
		if err != nil || pid == p.selfPID {
			continue
		}

		kind, ok := MatchAgentProcess(image, image)
		if !ok {
			continue
		}

		found = append(found, model.Agent{
			ID:             fmt.Sprintf("proc-%s-%d", kind, pid),
			Name:           fmt.Sprintf("%s #%d", model.DisplayNameForKind(kind), pid),
			Kind:           kind,
			State:          model.StateWaiting,
			PID:            pid,
			CurrentAction:  "Process running",
			Source:         "process",
			StartedAt:      now,
			LastActivityAt: now,
		})
	}
	return found
}

// MatchAgentProcess classifies a process command + argument string into a known AgentKind.
func MatchAgentProcess(comm, args string) (model.AgentKind, bool) {
	commL := strings.ToLower(strings.TrimSuffix(filepath.Base(comm), ".exe"))
	argsL := strings.ToLower(args)

	// Ignore our own monitor and common system helpers/grep/ps commands.
	if strings.Contains(argsL, "agents-view") || strings.Contains(argsL, "agents_view") {
		return "", false
	}
	if commL == "ps" || commL == "grep" || commL == "rg" || commL == "awk" || commL == "sed" || commL == "tail" {
		return "", false
	}

	// Tokenize args to match executable names cleanly without substring false positives.
	tokens := strings.Fields(argsL)
	hasBinary := func(names ...string) bool {
		for _, n := range names {
			if commL == n {
				return true
			}
			for _, tok := range tokens {
				base := strings.TrimSuffix(filepath.Base(tok), ".exe")
				if base == n {
					return true
				}
			}
		}
		return false
	}

	switch {
	case hasBinary("claude") || strings.Contains(argsL, "@anthropic-ai/claude-code") || strings.Contains(argsL, "/claude-code"):
		return model.KindClaude, true
	case hasBinary("codex") || strings.Contains(argsL, "@openai/codex") || strings.Contains(argsL, "/codex-cli"):
		return model.KindCodex, true
	case hasBinary("agy", "antigravity", "antigravity-cli") || strings.Contains(argsL, "antigravity-cli/"):
		// Avoid matching helper subshells or language servers unless it's the CLI binary.
		if strings.Contains(argsL, "language_server") || strings.Contains(argsL, "agents_view") {
			return "", false
		}
		return model.KindAntigravity, true
	case hasBinary("gemini") || strings.Contains(argsL, "@google/gemini-cli"):
		return model.KindGemini, true
	case hasBinary("opencode") || strings.Contains(argsL, "opencode-ai"):
		return model.KindOpenCode, true
	case hasBinary("aider") || strings.Contains(argsL, "aider-chat"):
		return model.KindAider, true
	case hasBinary("cursor-agent") || (hasBinary("cursor") && strings.Contains(argsL, "agent")):
		return model.KindCursor, true
	case hasBinary("windsurf") && strings.Contains(argsL, "agent"):
		return model.KindWindsurf, true
	case strings.Contains(argsL, "gh copilot") || hasBinary("github-copilot-cli", "copilot-cli"):
		return model.KindCopilot, true
	default:
		return "", false
	}
}

func isIdleIDEHelper(kind model.AgentKind, args, workspace string, cpuPct float64) bool {
	if kind == model.KindCodex && strings.Contains(strings.ToLower(args), "app-server") && workspace == "" && cpuPct < 0.2 {
		return true
	}
	return false
}

var sessionUUIDRe = regexp.MustCompile(`[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}`)

func readProcessSessionID(pid int, kind model.AgentKind) string {
	if runtime.GOOS != "linux" || pid <= 0 {
		return ""
	}
	fdDir := fmt.Sprintf("/proc/%d/fd", pid)
	entries, err := os.ReadDir(fdDir)
	if err != nil {
		return ""
	}
	for _, entry := range entries {
		target, err := os.Readlink(filepath.Join(fdDir, entry.Name()))
		if err != nil {
			continue
		}
		if sid := extractSessionIDFromFDTarget(target, kind); sid != "" {
			return sid
		}
	}
	return ""
}

func extractSessionIDFromFDTarget(target string, kind model.AgentKind) string {
	s := filepath.ToSlash(target)
	switch kind {
	case model.KindAntigravity:
		if strings.Contains(s, "/presence/") && strings.HasSuffix(s, ".lock") {
			return sessionUUIDRe.FindString(filepath.Base(s))
		}
		if strings.Contains(s, "/conversations/") && strings.HasSuffix(s, ".db") {
			return sessionUUIDRe.FindString(filepath.Base(s))
		}
		if idx := strings.Index(s, "/brain/"); idx >= 0 {
			rest := s[idx+len("/brain/"):]
			if slash := strings.IndexByte(rest, '/'); slash >= 0 {
				rest = rest[:slash]
			}
			return sessionUUIDRe.FindString(rest)
		}
	case model.KindClaude:
		if strings.Contains(s, "/.claude/projects/") && strings.HasSuffix(s, ".jsonl") && !strings.Contains(s, "/subagents/") {
			return sessionUUIDRe.FindString(filepath.Base(s))
		}
	case model.KindCodex:
		if strings.Contains(s, "/.codex/sessions/") && strings.HasSuffix(s, ".jsonl") {
			return sessionUUIDRe.FindString(filepath.Base(s))
		}
	}
	return ""
}

func readProcessCWD(pid int) string {
	if runtime.GOOS != "linux" {
		return ""
	}
	target, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid))
	if err != nil {
		return ""
	}
	return target
}

// DetectGitBranch reads the current git branch by inspecting .git/HEAD upwards from dir.
func DetectGitBranch(dir string) string {
	if dir == "" {
		return ""
	}
	cur := dir
	for i := 0; i < 6; i++ {
		headPath := filepath.Join(cur, ".git", "HEAD")
		data, err := os.ReadFile(headPath)
		if err == nil {
			line := strings.TrimSpace(string(data))
			if strings.HasPrefix(line, "ref: refs/heads/") {
				return strings.TrimPrefix(line, "ref: refs/heads/")
			}
			if len(line) >= 7 {
				return line[:7]
			}
			return ""
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return ""
}
