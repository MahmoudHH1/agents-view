package spawner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	prCreateTimeout = 15 * time.Second
	ciCheckTimeout  = 10 * time.Second
)

// PRResult reports the outcome of creating a GitHub pull request for a managed run's branch.
type PRResult struct {
	OK      bool   `json:"ok"`
	URL     string `json:"url,omitempty"`
	Branch  string `json:"branch,omitempty"`
	Message string `json:"message"`
	Command string `json:"command,omitempty"` // suggested gh command if gh unavailable
}

// CICheck represents a single CI status check on a pull request.
type CICheck struct {
	Name       string `json:"name"`
	State      string `json:"state"`
	Conclusion string `json:"conclusion,omitempty"`
	Link       string `json:"link,omitempty"`
}

// CIStatusResult reports aggregated GitHub PR CI check statuses for a managed run's branch.
type CIStatusResult struct {
	OK      bool      `json:"ok"`
	Branch  string    `json:"branch,omitempty"`
	Status  string    `json:"status"` // passing, failing, pending, unavailable
	Checks  []CICheck `json:"checks,omitempty"`
	Message string    `json:"message,omitempty"`
}

// CreatePR pushes a managed run's worktree branch and opens a GitHub pull request via gh CLI.
// If gh or a git origin remote is unavailable on the host, it returns a graceful fallback result
// with a suggested terminal command instead of failing hard.
func (m *Manager) CreatePR(id, title, body string) (PRResult, error) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return PRResult{}, fmt.Errorf("run %q not found", id)
	}

	p.mu.RLock()
	branch := p.run.Branch
	wtPath := p.run.WorktreePath
	prompt := p.run.Prompt
	p.mu.RUnlock()

	if branch == "" || wtPath == "" {
		msg := "run does not have an isolated worktree branch for a pull request"
		return PRResult{OK: false, Branch: branch, Message: msg}, errors.New(msg)
	}
	if _, err := os.Stat(wtPath); err != nil {
		msg := fmt.Sprintf("worktree path does not exist: %s", wtPath)
		return PRResult{OK: false, Branch: branch, Message: msg}, fmt.Errorf("%s: %w", msg, err)
	}

	title = strings.TrimSpace(title)
	if title == "" {
		title = fmt.Sprintf("feat: %s", truncate(singleLine(prompt), 64))
	}

	body = strings.TrimSpace(body)
	if body == "" {
		body = buildDefaultPRBody(wtPath, prompt)
	}

	suggestedCmd := fmt.Sprintf(
		"git push -u origin %s && gh pr create --head %s --title %s",
		shellQuote(branch),
		shellQuote(branch),
		shellQuote(title),
	)

	_, ghErr := exec.LookPath("gh")
	originOut, originErr := runGit(wtPath, "remote", "get-url", "origin")
	if ghErr != nil || originErr != nil || strings.TrimSpace(originOut) == "" {
		return PRResult{
			OK:      false,
			Branch:  branch,
			Message: "gh CLI or git origin remote unavailable on this host — run the suggested command in your terminal",
			Command: suggestedCmd,
		}, nil
	}

	pushCtx, pushCancel := context.WithTimeout(context.Background(), prCreateTimeout)
	defer pushCancel()
	pushOut, pushErr := runCommandCombined(pushCtx, wtPath, "git", "-C", wtPath, "push", "-u", "origin", branch)
	if pushErr != nil {
		msg := fmt.Sprintf("git push failed: %s", strings.TrimSpace(pushOut))
		return PRResult{
			OK:      false,
			Branch:  branch,
			Message: msg,
			Command: suggestedCmd,
		}, fmt.Errorf("%s: %w", msg, pushErr)
	}

	prCtx, prCancel := context.WithTimeout(context.Background(), prCreateTimeout)
	defer prCancel()
	prOut, prErr := runCommandCombined(prCtx, wtPath, "gh", "pr", "create", "--head", branch, "--title", title, "--body", body)
	if prErr != nil {
		msg := fmt.Sprintf("gh pr create failed: %s", strings.TrimSpace(prOut))
		return PRResult{
			OK:      false,
			Branch:  branch,
			Message: msg,
			Command: suggestedCmd,
		}, fmt.Errorf("%s: %w", msg, prErr)
	}

	prURL := extractPRURL(prOut)
	return PRResult{
		OK:      true,
		URL:     prURL,
		Branch:  branch,
		Message: "Pull request created",
	}, nil
}

// CheckPRStatus inspects GitHub CI checks for a managed run's branch via gh CLI.
func (m *Manager) CheckPRStatus(id string) (CIStatusResult, error) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return CIStatusResult{}, fmt.Errorf("run %q not found", id)
	}

	p.mu.RLock()
	branch := p.run.Branch
	wtPath := p.run.WorktreePath
	repoRoot := p.gitRepoRoot
	runDir := p.runDir
	p.mu.RUnlock()

	if branch == "" {
		return CIStatusResult{
			OK:      false,
			Status:  "unavailable",
			Message: "run does not have an associated git branch",
		}, nil
	}

	if _, err := exec.LookPath("gh"); err != nil {
		return CIStatusResult{
			OK:      false,
			Branch:  branch,
			Status:  "unavailable",
			Message: "gh CLI unavailable",
		}, nil
	}

	workDir := wtPath
	if workDir == "" {
		workDir = repoRoot
	}
	if workDir == "" {
		workDir = runDir
	}
	if originOut, originErr := runGit(workDir, "remote", "get-url", "origin"); originErr != nil || strings.TrimSpace(originOut) == "" {
		return CIStatusResult{
			OK:      false,
			Branch:  branch,
			Status:  "unavailable",
			Message: "git origin remote unavailable",
		}, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), ciCheckTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "gh", "pr", "checks", branch, "--json", "name,state,conclusion,link")
	cmd.Dir = workDir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmdErr := cmd.Run()

	// Note: gh pr checks may exit non-zero (e.g. exit 1 on failing checks, exit 8 on pending)
	// while still writing valid JSON to stdout.
	rawOut := bytes.TrimSpace(stdout.Bytes())
	var checks []CICheck
	if len(rawOut) > 0 && json.Unmarshal(rawOut, &checks) == nil {
		status := computeCIStatus(checks)
		return CIStatusResult{
			OK:      true,
			Branch:  branch,
			Status:  status,
			Checks:  checks,
			Message: fmt.Sprintf("%d CI check(s): %s", len(checks), status),
		}, nil
	}

	msg := strings.TrimSpace(stderr.String())
	if msg == "" {
		msg = strings.TrimSpace(string(rawOut))
	}
	if msg == "" && cmdErr != nil {
		msg = cmdErr.Error()
	}
	if msg == "" {
		msg = "unable to query CI checks"
	}
	return CIStatusResult{
		OK:      false,
		Branch:  branch,
		Status:  "unavailable",
		Message: msg,
	}, nil
}

// AutoFixCI launches a focused fix agent directly inside an existing run's worktree
// (reusing the same branch with UseWorktree=false) using the provided failure log or failing CI checks.
func (m *Manager) AutoFixCI(id, failureLog string) (ManagedRun, error) {
	m.mu.RLock()
	p, ok := m.runs[id]
	m.mu.RUnlock()
	if !ok {
		return ManagedRun{}, fmt.Errorf("run %q not found", id)
	}

	run := p.snapshot()
	wt := run.WorktreePath
	if wt == "" {
		wt = run.RepoPath
	}

	details := strings.TrimSpace(failureLog)
	if details == "" {
		if ciStatus, err := m.CheckPRStatus(id); err == nil && len(ciStatus.Checks) > 0 {
			var failing []string
			for _, check := range ciStatus.Checks {
				if isFailingCheck(check) {
					entry := check.Name
					if check.Conclusion != "" {
						entry += fmt.Sprintf(" (%s)", check.Conclusion)
					} else if check.State != "" {
						entry += fmt.Sprintf(" (%s)", check.State)
					}
					if check.Link != "" {
						entry += " - " + check.Link
					}
					failing = append(failing, "- "+entry)
				}
			}
			if len(failing) > 0 {
				details = "Failing CI checks:\n" + strings.Join(failing, "\n")
			}
		}
		if details == "" {
			details = "CI checks failed on this branch. Inspect build and test failures and fix them."
		}
	}

	var pb strings.Builder
	if run.Branch != "" {
		fmt.Fprintf(&pb, "Fix the failing CI checks on branch %s.\n", run.Branch)
	} else {
		pb.WriteString("Fix the failing CI checks in this workspace.\n")
	}
	if run.Prompt != "" {
		fmt.Fprintf(&pb, "Original task: %s\n", truncate(singleLine(run.Prompt), 200))
	}
	pb.WriteString("\nCI failure details:\n")
	pb.WriteString(truncate(details, 4000))
	pb.WriteString("\n\nApply the minimal fix directly in this worktree, verify tests pass, and commit your fix on the current branch.")

	fixPrompt := pb.String()
	spawnPrompt := fixPrompt
	if run.AgentKind == model.KindCustom {
		spawnPrompt = fmt.Sprintf("printf '%%s\\n' %s", shellQuote(fixPrompt))
	}

	useWorktree := false
	req := SpawnRequest{
		AgentKind:   run.AgentKind,
		RepoPath:    wt,
		Prompt:      spawnPrompt,
		Model:       run.Model,
		UseWorktree: &useWorktree,
	}
	if run.PTYActive {
		usePTY := true
		req.UsePTY = &usePTY
	}
	return m.Spawn(req)
}

func buildDefaultPRBody(wtPath, prompt string) string {
	var b strings.Builder
	b.WriteString("## Summary\n\n")
	if trimmed := strings.TrimSpace(prompt); trimmed != "" {
		b.WriteString(truncate(trimmed, 500))
		b.WriteString("\n")
	} else {
		b.WriteString("Automated changes created by Agents View.\n")
	}

	if logOut, err := runGit(wtPath, "log", "-n", "5", "--oneline"); err == nil {
		if trimmed := strings.TrimSpace(logOut); trimmed != "" {
			b.WriteString("\n## Recent Commits\n\n```\n")
			b.WriteString(trimmed)
			b.WriteString("\n```\n")
		}
	}

	if diffOut, err := runGit(wtPath, "diff", "--stat", "HEAD~1"); err == nil {
		if trimmed := strings.TrimSpace(diffOut); trimmed != "" {
			b.WriteString("\n## Diff Summary\n\n```\n")
			b.WriteString(trimmed)
			b.WriteString("\n```\n")
		}
	}

	return b.String()
}

func computeCIStatus(checks []CICheck) string {
	hasPending := false
	for _, c := range checks {
		if isFailingCheck(c) {
			return "failing"
		}
		if isPendingCheck(c) {
			hasPending = true
		}
	}
	if hasPending {
		return "pending"
	}
	return "passing"
}

func isFailingCheck(c CICheck) bool {
	for _, v := range []string{strings.ToUpper(strings.TrimSpace(c.State)), strings.ToUpper(strings.TrimSpace(c.Conclusion))} {
		switch v {
		case "FAIL", "FAILURE", "ERROR", "TIMED_OUT", "CANCELLED", "STARTUP_FAILURE", "ACTION_REQUIRED":
			return true
		}
	}
	return false
}

func isPendingCheck(c CICheck) bool {
	for _, v := range []string{strings.ToUpper(strings.TrimSpace(c.State)), strings.ToUpper(strings.TrimSpace(c.Conclusion))} {
		switch v {
		case "PENDING", "IN_PROGRESS", "QUEUED", "WAITING", "EXPECTED", "REQUESTED":
			return true
		}
	}
	return false
}

func runCommandCombined(ctx context.Context, dir, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func extractPRURL(output string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "https://") || strings.HasPrefix(line, "http://") {
			return line
		}
	}
	return strings.TrimSpace(output)
}

func singleLine(s string) string {
	fields := strings.Fields(s)
	return strings.Join(fields, " ")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
