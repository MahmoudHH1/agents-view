package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/collector"
	"github.com/MahmoudHH1/agents-view/internal/control"
	"github.com/MahmoudHH1/agents-view/internal/hooks"
	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/server"
	"github.com/MahmoudHH1/agents-view/internal/store"
	"github.com/MahmoudHH1/agents-view/web"
)

var version = "2.0.0"

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install-hooks":
			runInstallHooks(os.Args[2:])
			return
		case "relay":
			runRelay(os.Args[2:])
			return
		case "status":
			runStatus(os.Args[2:])
			return
		}
	}

	var (
		host        = flag.String("host", "127.0.0.1", "Host interface to bind to")
		port        = flag.Int("port", 7788, "HTTP port for the Agents View dashboard")
		demo        = flag.Bool("demo", false, "Start with simulated multi-agent demo fleet enabled")
		demoScale   = flag.Int("demo-scale", 9, "Number of simulated agents when --demo is enabled (1-250)")
		noOpen      = flag.Bool("no-open", false, "Do not automatically open the browser on startup")
		headless    = flag.Bool("headless", false, "Run headless without opening a browser and print compact single-line logs")
		pollSec     = flag.Int("poll", 2, "Collector polling interval in seconds")
		subagentTTL = flag.Duration("subagent-ttl", 5*time.Minute, "Idle TTL before archiving completed subagents")
		watchDirs   = flag.String("watch", "", "Optional comma-separated extra home/session root directories to scan")
		budget      = flag.Float64("budget", 0, "Optional initial fleet spend budget guardrail in USD (0 = disabled)")
		historyFile = flag.String("history-file", "", "Optional JSONL file path for persistent session replay history")
		ledgerFile  = flag.String("ledger-file", defaultLedgerFile(), `JSON file path for persistent daily spend ledger (pass "" or "none" to disable)`)
		rulesFile   = flag.String("rules-file", defaultRulesFile(), `JSON file path for persistent event automation rules (pass "" or "none" to disable)`)
		shareToken  = flag.String("share-token", "", "Optional secret token for redacted read-only sharing (?token=<token>)")
		readOnly    = flag.Bool("read-only", false, "Force redacted read-only viewer mode for all sessions")
		showVer     = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *showVer {
		fmt.Printf("agents-view v%s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st := store.New()
	st.SetSubagentIdleTTL(*subagentTTL)
	st.SetAutoStopHandler(func(agent model.Agent, reason string) {
		if agent.Demo {
			st.MarkAgentStopped(agent.ID)
			log.Printf("auto-stop guardrail triggered for demo agent %s (%s): %s", agent.Name, agent.ID, reason)
			return
		}
		if agent.PID > 1 {
			res := control.StopAgentProcess(agent.PID)
			if res.OK {
				st.MarkAgentStopped(agent.ID)
				log.Printf("auto-stop guardrail triggered for %s (PID %d): %s", agent.Name, agent.PID, reason)
			} else {
				log.Printf("auto-stop guardrail failed for %s (PID %d): %s (%s)", agent.Name, agent.PID, res.Message, reason)
			}
		}
	})
	if *budget > 0 {
		cfg := st.GetGuardrails()
		cfg.FleetBudgetUSD = *budget
		st.SetGuardrails(cfg)
	}
	if strings.TrimSpace(*historyFile) != "" {
		if err := st.SetHistoryFile(strings.TrimSpace(*historyFile)); err != nil {
			log.Printf("warning: failed to load history file %q: %v", *historyFile, err)
		}
	}
	if lf := strings.TrimSpace(*ledgerFile); lf != "" && !strings.EqualFold(lf, "none") {
		if err := st.SetLedgerFile(lf); err != nil {
			log.Printf("warning: persistent spend ledger disabled (%q): %v", lf, err)
		}
	}
	pollInterval := time.Duration(*pollSec) * time.Second
	if pollInterval < time.Second {
		pollInterval = time.Second
	}

	extraRoots := parseWatchDirs(*watchDirs)

	procCollector := collector.NewProcessCollector(st, pollInterval)
	logCollector := collector.NewLogCollector(st, pollInterval, extraRoots...)
	logCollector.SetSubagentIdleTTL(*subagentTTL)
	demoEngine := collector.NewDemoEngine(st)

	go procCollector.Run(ctx)
	go logCollector.Run(ctx)
	if *demo {
		demoEngine.StartWithScale(*demoScale)
	}

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	srv := server.New(st, demoEngine, web.Assets, addr)
	srv.SetShareConfig(*shareToken, *readOnly)
	if rf := strings.TrimSpace(*rulesFile); rf != "" && !strings.EqualFold(rf, "none") {
		if err := srv.SetRulesFile(rf); err != nil {
			log.Printf("warning: persistent automation rules disabled (%q): %v", rf, err)
		}
	}
	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext:       func(_ net.Listener) context.Context { return ctx },
	}

	url := fmt.Sprintf("http://%s", addr)
	if *headless {
		mode := "live"
		if *demo {
			mode = fmt.Sprintf("demo:%d", demoEngine.Scale())
		}
		if *readOnly {
			mode += ",read-only"
		} else if strings.TrimSpace(*shareToken) != "" {
			mode += ",share-token"
		}
		fmt.Printf("agents-view v%s listening on %s (mode=%s poll=%s)\n", version, url, mode, pollInterval)
	} else {
		printBanner(url, *demo, demoEngine.Scale(), pollInterval, *shareToken, *readOnly)
	}

	if !*noOpen && !*headless {
		go func() {
			time.Sleep(350 * time.Millisecond)
			openBrowser(url)
		}()
	}

	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		demoEngine.Stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
		srv.Shutdown()
	}()

	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		srv.Shutdown()
		log.Fatalf("server error: %v", err)
	}
	<-shutdownDone
}

func runInstallHooks(args []string) {
	fs := flag.NewFlagSet("install-hooks", flag.ExitOnError)
	port := fs.Int("port", 7788, "Agents View server port")
	host := fs.String("host", "127.0.0.1", "Agents View server host")
	settingsPath := fs.String("settings", "", "Path to Claude Code settings.json (default: ~/.claude/settings.json)")
	dryRun := fs.Bool("dry-run", false, "Preview hook changes without writing to disk")
	approvals := fs.Bool("approvals", false, "Also install Claude Code PermissionRequest hook for interactive dashboard approvals")
	_ = fs.Parse(args)

	endpoint := "http://" + net.JoinHostPort(*host, strconv.Itoa(*port))
	res, err := hooks.InstallClaudeHooksWithOptions(*settingsPath, endpoint, *dryRun, *approvals)
	if err != nil {
		log.Fatalf("install-hooks failed: %v", err)
	}

	fmt.Printf("Claude Code Hooks\n")
	fmt.Printf("  Settings : %s\n", res.SettingsPath)
	fmt.Printf("  Endpoint : %s\n", res.Endpoint)
	if *approvals {
		fmt.Printf("  Approvals: enabled (PermissionRequest -> %s/api/approvals/request)\n", res.Endpoint)
	}
	switch {
	case res.DryRun:
		fmt.Printf("  Status   : dry-run (changed=%v, no files written)\n", res.Changed)
		if res.PreviewJSON != "" {
			fmt.Printf("\nPreview (%s):\n%s", res.SettingsPath, res.PreviewJSON)
		}
	case res.Changed:
		fmt.Printf("  Status   : installed/updated\n")
		if res.BackupPath != "" {
			fmt.Printf("  Backup   : %s\n", res.BackupPath)
		}
	default:
		fmt.Printf("  Status   : already up to date (no changes needed)\n")
	}

	fmt.Printf("\nShell / Codex / Cursor / OpenCode snippet:\n%s", hooks.SnippetForShell(res.Endpoint))
}

func runRelay(args []string) {
	fs := flag.NewFlagSet("relay", flag.ExitOnError)
	to := fs.String("to", "http://127.0.0.1:7788", "Target Agents View hub URL (e.g. http://127.0.0.1:7788)")
	name := fs.String("name", "", "Node name for relayed agents (defaults to local hostname)")
	pollSec := fs.Int("poll", 2, "Collector poll & relay push interval in seconds")
	watchDirs := fs.String("watch", "", "Optional comma-separated extra home/session root directories to scan")
	_ = fs.Parse(args)

	targetBase := strings.TrimRight(strings.TrimSpace(*to), "/")
	if targetBase == "" || (!strings.HasPrefix(targetBase, "http://") && !strings.HasPrefix(targetBase, "https://")) {
		log.Fatalf("invalid --to URL %q (expected http:// or https://)", *to)
	}
	relayURL := targetBase + "/api/relay"

	nodeName := strings.TrimSpace(*name)
	if nodeName == "" {
		if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
			nodeName = strings.TrimSpace(h)
		} else {
			nodeName = "remote"
		}
	}

	pollInterval := time.Duration(*pollSec) * time.Second
	if pollInterval < time.Second {
		pollInterval = time.Second
	}

	extraRoots := parseWatchDirs(*watchDirs)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st := store.New()
	procCollector := collector.NewProcessCollector(st, pollInterval)
	logCollector := collector.NewLogCollector(st, pollInterval, extraRoots...)
	go procCollector.Run(ctx)
	go logCollector.Run(ctx)

	client := &http.Client{Timeout: 5 * time.Second}

	type relayPayload struct {
		Node   string                `json:"node"`
		Agents []model.Agent         `json:"agents"`
		Events []model.ActivityEvent `json:"events"`
	}

	fmt.Printf("agents-view relay v%s · node=%s -> %s (every %s)\n", version, nodeName, relayURL, pollInterval)

	push := func() {
		snap := st.Snapshot()
		body, err := json.Marshal(relayPayload{
			Node:   nodeName,
			Agents: snap.Agents,
			Events: snap.Events,
		})
		if err != nil {
			log.Printf("relay marshal error: %v", err)
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, relayURL, bytes.NewReader(body))
		if err != nil {
			log.Printf("relay request error: %v", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() == nil {
				log.Printf("relay push failed (%s): %v", relayURL, err)
			}
			return
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Printf("relay hub returned HTTP %d", resp.StatusCode)
		}
	}

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			push()
		}
	}
}

func defaultLedgerFile() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".agents-view", "spend-ledger.json")
}

func defaultRulesFile() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	return filepath.Join(home, ".agents-view", "automation-rules.json")
}

func runStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	baseURL := fs.String("url", "http://127.0.0.1:7788", "Agents View server URL")
	asJSON := fs.Bool("json", false, "Output status summary as JSON (Waybar/scripting friendly)")
	_ = fs.Parse(args)

	target := strings.TrimRight(strings.TrimSpace(*baseURL), "/")
	if target == "" {
		target = "http://127.0.0.1:7788"
	}

	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Get(target + "/api/snapshot")
	if err != nil {
		printOfflineStatus(*asJSON, fmt.Sprintf("Agents View unreachable (%s): %v", target, err))
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		printOfflineStatus(*asJSON, fmt.Sprintf("Agents View returned HTTP %d", resp.StatusCode))
		os.Exit(1)
	}

	var snap model.FleetSnapshot
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&snap); err != nil {
		printOfflineStatus(*asJSON, fmt.Sprintf("Failed to decode snapshot: %v", err))
		os.Exit(1)
	}

	active := snap.Stats.ActiveAgents
	waiting := 0
	for _, ag := range snap.Agents {
		if ag.State == model.StateWaiting {
			waiting++
		}
	}
	approvals := len(snap.PendingApprovals)
	errCount := snap.Stats.ErrorAgents

	icon := "○"
	if active > 0 || errCount > 0 || approvals > 0 {
		icon = "●"
	}

	parts := []string{fmt.Sprintf("%s %d active", icon, active)}
	if waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d wait", waiting))
	}
	if approvals > 0 {
		parts = append(parts, fmt.Sprintf("%d approve", approvals))
	}
	if errCount > 0 {
		parts = append(parts, fmt.Sprintf("%d err", errCount))
	}
	parts = append(parts, fmt.Sprintf("$%.2f", snap.Stats.EstimatedCostUSD))
	line := strings.Join(parts, " · ")

	if *asJSON {
		class := "idle"
		switch {
		case errCount > 0:
			class = "error"
		case approvals > 0 || waiting > 0:
			class = "waiting"
		case active > 0:
			class = "active"
		}
		tooltip := fmt.Sprintf("Agents View (%s): %d total · %d active · %d wait · %d approve · %d err · $%.2f",
			target, snap.Stats.TotalAgents, active, waiting, approvals, errCount, snap.Stats.EstimatedCostUSD)
		_ = json.NewEncoder(os.Stdout).Encode(map[string]interface{}{
			"text":              line,
			"tooltip":           tooltip,
			"class":             class,
			"online":            true,
			"total_agents":      snap.Stats.TotalAgents,
			"active_agents":     active,
			"waiting_agents":    waiting,
			"error_agents":      errCount,
			"pending_approvals": approvals,
			"conflicts":         snap.Stats.ConflictCount,
			"alerts":            len(snap.Alerts),
			"cost_usd":          snap.Stats.EstimatedCostUSD,
		})
		return
	}

	fmt.Println(line)
}

func printOfflineStatus(asJSON bool, tooltip string) {
	if asJSON {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]interface{}{
			"text":    "○ offline",
			"tooltip": tooltip,
			"class":   "offline",
			"online":  false,
		})
		return
	}
	fmt.Println("○ offline")
}

func parseWatchDirs(raw string) []string {
	var dirs []string
	if raw == "" {
		return dirs
	}
	for _, part := range strings.Split(raw, ",") {
		if p := strings.TrimSpace(part); p != "" {
			dirs = append(dirs, p)
		}
	}
	return dirs
}

func printBanner(url string, demo bool, demoScale int, poll time.Duration, shareToken string, readOnly bool) {
	mode := "Live Auto-Discovery (processes + transcripts + webhooks)"
	if demo {
		mode = fmt.Sprintf("Live Auto-Discovery + Demo Fleet (%d agents)", demoScale)
	}
	if readOnly {
		mode = "READ-ONLY Redacted · " + mode
	}
	shareLine := ""
	if tok := strings.TrimSpace(shareToken); tok != "" {
		shareLine = fmt.Sprintf("\n  ║   Share URL : %-46s ║", truncateBanner(url+"/?token="+tok, 46))
	}
	fmt.Printf(`
  ╔══════════════════════════════════════════════════════════════╗
  ║   AGENTS VIEW  v%-7s · Local Coding Agent Observatory     ║
  ╠══════════════════════════════════════════════════════════════╣
  ║   Dashboard : %-46s ║
  ║   Event API : %-46s ║
  ║   Mode      : %-46s ║
  ║   Poll      : every %-40s ║%s
  ╚══════════════════════════════════════════════════════════════╝
  Press Ctrl+C to stop.
`, version, url, url+"/api/events", truncateBanner(mode, 46), poll, shareLine)
}

func truncateBanner(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "…"
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
