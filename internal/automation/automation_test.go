package automation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

func waitForEvents(t *testing.T, eng *Engine, want int, timeout time.Duration) []RuleEvent {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		evs := eng.Events()
		if len(evs) >= want {
			return evs
		}
		time.Sleep(15 * time.Millisecond)
	}
	evs := eng.Events()
	t.Fatalf("timed out waiting for %d automation events; got %d (%+v)", want, len(evs), evs)
	return nil
}

func TestDefaultStarterRulesAndValidation(t *testing.T) {
	eng := NewEngine()
	rules := eng.ListRules()
	if len(rules) != 3 {
		t.Fatalf("expected 3 starter rules, got %d", len(rules))
	}
	wantIDs := []string{"rule-test-on-complete", "rule-stuck-webhook", "rule-waiting-notify"}
	for i, id := range wantIDs {
		if rules[i].ID != id {
			t.Errorf("rule[%d].ID = %q, want %q", i, rules[i].ID, id)
		}
		if rules[i].Enabled {
			t.Errorf("starter rule %q should be disabled by default", id)
		}
	}

	// Invalid trigger
	if _, err := eng.UpsertRule(Rule{Trigger: "bogus", Action: ActionNotify}); err == nil {
		t.Fatal("expected error for invalid trigger")
	}
	// Invalid action
	if _, err := eng.UpsertRule(Rule{Trigger: TriggerOnError, Action: "email"}); err == nil {
		t.Fatal("expected error for invalid action")
	}
	// Invalid webhook scheme
	if _, err := eng.UpsertRule(Rule{
		Trigger:    TriggerOnError,
		Action:     ActionWebhook,
		WebhookURL: "ftp://example.com/hook",
	}); err == nil {
		t.Fatal("expected error for non-http webhook_url")
	}
	// Valid rule with blank ID and zero CooldownSec
	created, err := eng.UpsertRule(Rule{
		Name:       "Custom Error Notify",
		Enabled:    true,
		Trigger:    TriggerOnError,
		Action:     ActionNotify,
		WebhookURL: "https://hooks.example.com/abc",
	})
	if err != nil {
		t.Fatalf("UpsertRule failed: %v", err)
	}
	if created.ID == "" {
		t.Fatal("expected generated ID for blank rule ID")
	}
	if created.CooldownSec != 60 {
		t.Fatalf("expected default CooldownSec=60, got %d", created.CooldownSec)
	}

	if !eng.DeleteRule(created.ID) {
		t.Fatalf("DeleteRule(%q) returned false", created.ID)
	}
	if eng.DeleteRule("non-existent") {
		t.Fatal("DeleteRule(non-existent) returned true")
	}
}

func TestOnCompleteCommandRuleAndDemoSkip(t *testing.T) {
	eng := NewEngine()
	ws := t.TempDir()
	marker := filepath.Join(ws, "ran.txt")

	_, err := eng.UpsertRule(Rule{
		ID:          "rule-test-on-complete",
		Name:        "Run marker command on completion",
		Enabled:     true,
		Trigger:     TriggerOnComplete,
		Action:      ActionCommand,
		Command:     "pwd > ran.txt && echo completed-ok",
		CooldownSec: 60,
	})
	if err != nil {
		t.Fatalf("UpsertRule: %v", err)
	}

	t0 := time.Now().UTC()

	// Initial idle snapshot must NOT fire on_complete.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0,
		Agents: []model.Agent{
			{ID: "a1", Name: "Claude-1", State: model.StateIdle, Workspace: ws},
			{ID: "demo-1", Name: "DemoBot", State: model.StateCoding, Workspace: ws, Demo: true},
		},
	})
	time.Sleep(50 * time.Millisecond)
	if len(eng.Events()) != 0 {
		t.Fatalf("expected 0 events on initial idle snapshot, got %d", len(eng.Events()))
	}

	// Reading -> idle is NOT a coding/running_cmd/thinking -> idle transition.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(2 * time.Second),
		Agents: []model.Agent{
			{ID: "a1", Name: "Claude-1", State: model.StateReading, Workspace: ws},
			{ID: "demo-1", Name: "DemoBot", State: model.StateIdle, Workspace: ws, Demo: true},
		},
	})
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(4 * time.Second),
		Agents: []model.Agent{
			{ID: "a1", Name: "Claude-1", State: model.StateIdle, Workspace: ws},
			{ID: "demo-1", Name: "DemoBot", State: model.StateIdle, Workspace: ws, Demo: true},
		},
	})
	time.Sleep(50 * time.Millisecond)
	if len(eng.Events()) != 0 {
		t.Fatalf("expected 0 events for reading->idle and Demo agent command skip, got %+v", eng.Events())
	}

	// Real transition: coding -> idle on non-demo agent must run the command in ws.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(6 * time.Second),
		Agents: []model.Agent{
			{ID: "a1", Name: "Claude-1", State: model.StateCoding, Workspace: ws},
		},
	})
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(8 * time.Second),
		Agents: []model.Agent{
			{ID: "a1", Name: "Claude-1", State: model.StateIdle, Workspace: ws},
		},
	})

	evs := waitForEvents(t, eng, 1, 5*time.Second)
	ev := evs[0]
	if !ev.OK {
		t.Fatalf("expected command event OK=true, got false: %q", ev.Result)
	}
	if ev.RuleID != "rule-test-on-complete" || ev.AgentID != "a1" || ev.Trigger != TriggerOnComplete {
		t.Fatalf("unexpected event metadata: %+v", ev)
	}
	if !strings.Contains(ev.Result, "exit 0") || !strings.Contains(ev.Result, "completed-ok") {
		t.Fatalf("unexpected command result: %q", ev.Result)
	}

	raw, err := os.ReadFile(marker)
	if err != nil {
		t.Fatalf("expected marker file in workspace: %v", err)
	}
	gotDir := strings.TrimSpace(string(raw))
	wantDir, _ := filepath.EvalSymlinks(ws)
	gotReal, _ := filepath.EvalSymlinks(gotDir)
	if gotReal != wantDir {
		t.Fatalf("command ran in %q, want workspace %q", gotReal, wantDir)
	}
}

func TestOnStuckLoopWebhookAndCooldownDedup(t *testing.T) {
	var hits atomic.Int32
	payloadCh := make(chan webhookPayload, 4)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var p webhookPayload
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Errorf("decode webhook payload: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		hits.Add(1)
		payloadCh <- p
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	eng := NewEngine()
	_, err := eng.UpsertRule(Rule{
		ID:          "rule-stuck-webhook",
		Name:        "Alert Slack/Discord on stuck loop",
		Enabled:     true,
		Trigger:     TriggerOnStuckLoop,
		Action:      ActionWebhook,
		WebhookURL:  srv.URL,
		CooldownSec: 120,
	})
	if err != nil {
		t.Fatalf("UpsertRule: %v", err)
	}

	t0 := time.Now().UTC()
	snap := model.FleetSnapshot{
		Timestamp: t0,
		Agents: []model.Agent{
			{ID: "a-stuck", Name: "Codex-Loop", State: model.StateRunningCmd},
		},
		Alerts: []model.Alert{
			{
				ID:        "al-1",
				Type:      "stuck_loop",
				Severity:  "warning",
				AgentID:   "a-stuck",
				AgentName: "Codex-Loop",
				Message:   "Agent repeated failing command 5 times",
				Timestamp: t0,
			},
		},
	}

	// First fire -> webhook called.
	eng.Evaluate(snap)

	select {
	case p := <-payloadCh:
		if p.Trigger != TriggerOnStuckLoop {
			t.Errorf("payload.Trigger = %q, want %q", p.Trigger, TriggerOnStuckLoop)
		}
		if p.AgentName != "Codex-Loop" {
			t.Errorf("payload.AgentName = %q, want Codex-Loop", p.AgentName)
		}
		if p.Text == "" || p.Content == "" || p.Title == "" || p.Timestamp == "" {
			t.Errorf("expected non-empty text/content/title/timestamp, got %+v", p)
		}
		if !strings.Contains(p.Message, "5 times") {
			t.Errorf("unexpected payload.Message: %q", p.Message)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for webhook request")
	}

	evs := waitForEvents(t, eng, 1, 3*time.Second)
	if !evs[0].OK || !strings.Contains(evs[0].Result, "HTTP 200") {
		t.Fatalf("expected HTTP 200 OK event, got %+v", evs[0])
	}

	// Second evaluation within 120s cooldown -> must be deduplicated!
	snap.Timestamp = t0.Add(30 * time.Second)
	eng.Evaluate(snap)
	time.Sleep(100 * time.Millisecond)
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected cooldown dedup (1 webhook hit), got %d", got)
	}

	// Third evaluation after cooldown expires -> fires again!
	snap.Timestamp = t0.Add(125 * time.Second)
	eng.Evaluate(snap)
	select {
	case <-payloadCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for post-cooldown webhook")
	}
	if got := hits.Load(); got != 2 {
		t.Fatalf("expected 2 webhook hits after cooldown, got %d", got)
	}
}

func TestOnWaitingThresholdLogic(t *testing.T) {
	eng := NewEngine()
	_, err := eng.UpsertRule(Rule{
		ID:          "rule-waiting-notify",
		Name:        "Flag agents waiting > 2m",
		Enabled:     true,
		Trigger:     TriggerOnWaiting,
		WaitSeconds: 120,
		Action:      ActionNotify,
		CooldownSec: 180,
	})
	if err != nil {
		t.Fatalf("UpsertRule: %v", err)
	}

	t0 := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)

	// Enters waiting at t0 -> 0s waited -> no fire.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0,
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateWaiting}},
	})
	if len(eng.Events()) != 0 {
		t.Fatalf("expected 0 events at t0, got %d", len(eng.Events()))
	}

	// Still waiting at t0 + 90s -> below 120s threshold -> no fire.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(90 * time.Second),
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateWaiting}},
	})
	if len(eng.Events()) != 0 {
		t.Fatalf("expected 0 events at 90s, got %d", len(eng.Events()))
	}

	// Still waiting at t0 + 125s -> exceeds 120s threshold -> fires!
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(125 * time.Second),
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateWaiting}},
	})
	evs := eng.Events()
	if len(evs) != 1 {
		t.Fatalf("expected 1 waiting event at 125s, got %d", len(evs))
	}
	if !evs[0].OK || evs[0].Trigger != TriggerOnWaiting || evs[0].AgentID != "w1" {
		t.Fatalf("unexpected waiting event: %+v", evs[0])
	}

	// Agent resumes coding (resets waitingSince) then enters waiting again after cooldown.
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(200 * time.Second),
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateCoding}},
	})
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(350 * time.Second),
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateWaiting}},
	})
	// Only 0s in new wait period -> should NOT fire yet.
	if len(eng.Events()) != 1 {
		t.Fatalf("expected wait timer reset after leaving waiting state, got %d events", len(eng.Events()))
	}
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0.Add(475 * time.Second),
		Agents:    []model.Agent{{ID: "w1", Name: "WaitAgent", State: model.StateWaiting}},
	})
	if len(eng.Events()) != 2 {
		t.Fatalf("expected second waiting event after full new wait threshold, got %d", len(eng.Events()))
	}
}

func TestOtherTriggersErrorBudgetConflictAndEventCap(t *testing.T) {
	eng := NewEngine()
	for _, r := range []Rule{
		{ID: "r-err", Name: "Err", Enabled: true, Trigger: TriggerOnError, Action: ActionNotify, CooldownSec: 1},
		{ID: "r-bud", Name: "Budget", Enabled: true, Trigger: TriggerOnBudget, Action: ActionNotify, CooldownSec: 1},
		{ID: "r-cnf", Name: "Conflict", Enabled: true, Trigger: TriggerOnConflict, Action: ActionNotify, CooldownSec: 1},
	} {
		if _, err := eng.UpsertRule(r); err != nil {
			t.Fatalf("UpsertRule %s: %v", r.ID, err)
		}
	}

	t0 := time.Now().UTC()
	eng.Evaluate(model.FleetSnapshot{
		Timestamp: t0,
		Agents: []model.Agent{
			{ID: "a-err", Name: "ErrAgent", State: model.StateError, CurrentAction: "build failed"},
		},
		Alerts: []model.Alert{
			{ID: "b1", Type: "budget_exceeded", Message: "Fleet exceeded $10.00"},
		},
		Conflicts: []model.FileConflict{
			{FilePath: "internal/app.go", AgentIDs: []string{"a1", "a2"}, AgentNames: []string{"A1", "A2"}},
		},
	})

	evs := eng.Events()
	if len(evs) != 3 {
		t.Fatalf("expected 3 events (error, budget, conflict), got %d: %+v", len(evs), evs)
	}

	// Verify 80-event cap and newest-first order.
	for i := 0; i < 90; i++ {
		eng.recordEvent(RuleEvent{
			ID:     "cap-" + time.Duration(i).String(),
			RuleID: "r-err",
			Result: strings.Repeat("x", 1),
		})
	}
	all := eng.Events()
	if len(all) != maxRuleEvents {
		t.Fatalf("expected events capped at %d, got %d", maxRuleEvents, len(all))
	}
	if all[0].ID != "cap-89ns" {
		t.Fatalf("expected newest event first (cap-89ns), got %q", all[0].ID)
	}
}

func TestPersistenceRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "automation-rules.json")

	eng1 := NewEngine()
	if err := eng1.SetFile(path); err != nil {
		t.Fatalf("SetFile (new file): %v", err)
	}

	added, err := eng1.UpsertRule(Rule{
		Name:        "Budget Slack Alert",
		Enabled:     true,
		Trigger:     TriggerOnBudget,
		Action:      ActionWebhook,
		WebhookURL:  "https://hooks.slack.com/services/T00/B00/XXX",
		CooldownSec: 300,
	})
	if err != nil {
		t.Fatalf("UpsertRule: %v", err)
	}
	if !eng1.DeleteRule("rule-waiting-notify") {
		t.Fatal("expected rule-waiting-notify to be deleted")
	}

	// Reload into a brand-new engine from disk.
	eng2 := NewEngine()
	if err := eng2.SetFile(path); err != nil {
		t.Fatalf("SetFile (reload): %v", err)
	}
	loaded := eng2.ListRules()
	if len(loaded) != 3 {
		t.Fatalf("expected 3 rules after reload (3 defaults - 1 deleted + 1 added), got %d", len(loaded))
	}

	foundAdded := false
	for _, r := range loaded {
		if r.ID == "rule-waiting-notify" {
			t.Fatal("deleted rule reappeared after reload")
		}
		if r.ID == added.ID {
			foundAdded = true
			if !r.Enabled || r.WebhookURL != added.WebhookURL || r.CooldownSec != 300 {
				t.Fatalf("reloaded rule mismatch: %+v", r)
			}
		}
	}
	if !foundAdded {
		t.Fatalf("added rule %q not found after reload", added.ID)
	}
}

func TestRedactSnapshotDeepCopyAndScrubbing(t *testing.T) {
	exitCode := 1
	orig := model.FleetSnapshot{
		Timestamp: time.Now().UTC(),
		HostName:  "dev-box",
		Stats: model.FleetStats{
			TotalAgents:      1,
			ActiveAgents:     1,
			EstimatedCostUSD: 1.42,
			Tokens:           model.TokenUsage{Input: 1000, Output: 500},
		},
		PendingApprovals: []model.PendingApproval{
			{ID: "pa-1", AgentID: "a1", Tool: "Bash", Summary: "rm -rf /tmp/foo"},
		},
		Agents: []model.Agent{
			{
				ID:             "a1",
				Name:           "Claude-Main",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Workspace:      "/Users/alice/projects/secret-app",
				Worktree:       "/home/bob/worktrees/feature-x",
				PID:            42424,
				TranscriptPath: "/Users/alice/.claude/projects/session-1.jsonl",
				CurrentFile:    `C:\Users\charlie\repo\internal\auth.go`,
				CurrentAction:  "Editing /home/alice/repo/.env with sk-proj-abc1234567890XYZ",
				Tokens:         model.TokenUsage{Input: 1000, Output: 500},
				EstimatedCost:  1.42,
				ToolCounts:     map[string]int{"Edit": 4},
				TouchedFiles:   []string{"/Users/alice/projects/secret-app/main.go"},
			},
		},
		Events: []model.ActivityEvent{
			{
				ID:       "ev-1",
				AgentID:  "a1",
				Summary:  "Called API with Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9 and sk-ant-api03-secretvalue12345",
				Detail:   "ghp_1234567890abcdefghij xoxb-123456-789012-abcdefg in /home/mahmoud/projects/agents_view/main.go",
				FilePath: "/home/mahmoud/projects/agents_view/main.go",
				ExitCode: &exitCode,
			},
		},
		Conflicts: []model.FileConflict{
			{
				FilePath:   "/Users/alice/projects/secret-app/shared.go",
				AgentIDs:   []string{"a1", "a2"},
				AgentNames: []string{"Claude-Main", "Codex-2"},
			},
		},
		Alerts: []model.Alert{
			{
				ID:      "al-1",
				Type:    "error",
				Message: "Token sk-1234567890abcdef failed at /home/alice/repo/run.sh",
			},
		},
		Analytics: model.FleetAnalytics{
			CacheHitPct: 72.5,
			ByModel:     []model.AnalyticsBucket{{Key: "claude-sonnet-4", Agents: 1, Tokens: 1500, CostUSD: 1.42}},
			ByRepo:      []model.AnalyticsBucket{{Key: "/Users/alice/projects/secret-app", Agents: 1}},
			FileHotspots: []model.FileHotspot{
				{
					FilePath:   "/Users/alice/projects/secret-app/main.go",
					PackageDir: "/Users/alice/projects/secret-app/cmd",
					AgentIDs:   []string{"a1"},
					AgentNames: []string{"Claude-Main"},
					TouchCount: 3,
				},
			},
			PackageOverlaps: []model.PackageOverlap{
				{
					PackageDir: "/home/alice/repo/pkg",
					Files:      []string{"/home/alice/repo/pkg/a.go"},
					AgentIDs:   []string{"a1", "a2"},
					AgentNames: []string{"A1", "A2"},
				},
			},
			Insights: []model.EfficiencyInsight{
				{
					ID:     "i1",
					Title:  "Leaked Bearer secretToken123456",
					Detail: "Found in /Users/alice/app/config.go",
				},
			},
		},
	}

	redacted := RedactSnapshot(orig)

	// 1. Sensitive fields cleared.
	if len(redacted.PendingApprovals) != 0 {
		t.Fatalf("expected PendingApprovals cleared, got %d", len(redacted.PendingApprovals))
	}
	ra := redacted.Agents[0]
	if ra.PID != 0 {
		t.Errorf("expected PID=0, got %d", ra.PID)
	}
	if ra.TranscriptPath != "" {
		t.Errorf("expected empty TranscriptPath, got %q", ra.TranscriptPath)
	}

	// 2. Home paths stripped.
	if ra.Workspace != "~/projects/secret-app" {
		t.Errorf("Workspace = %q, want ~/projects/secret-app", ra.Workspace)
	}
	if ra.Worktree != "~/worktrees/feature-x" {
		t.Errorf("Worktree = %q, want ~/worktrees/feature-x", ra.Worktree)
	}
	if !strings.HasPrefix(ra.CurrentFile, "~/") || strings.Contains(ra.CurrentFile, "charlie") {
		t.Errorf("Windows home path not scrubbed: %q", ra.CurrentFile)
	}
	if ra.TouchedFiles[0] != "~/projects/secret-app/main.go" {
		t.Errorf("TouchedFiles[0] = %q, want ~/projects/secret-app/main.go", ra.TouchedFiles[0])
	}
	if redacted.Conflicts[0].FilePath != "~/projects/secret-app/shared.go" {
		t.Errorf("Conflicts[0].FilePath = %q", redacted.Conflicts[0].FilePath)
	}
	if redacted.Analytics.ByRepo[0].Key != "~/projects/secret-app" {
		t.Errorf("Analytics.ByRepo[0].Key = %q", redacted.Analytics.ByRepo[0].Key)
	}
	if redacted.Analytics.FileHotspots[0].FilePath != "~/projects/secret-app/main.go" {
		t.Errorf("Analytics.FileHotspots[0].FilePath = %q", redacted.Analytics.FileHotspots[0].FilePath)
	}

	// 3. Secrets scrubbed to [redacted].
	re := redacted.Events[0]
	for _, leaked := range []string{"eyJhbGci", "sk-ant-api03", "ghp_12345", "xoxb-123456", "mahmoud"} {
		if strings.Contains(re.Summary, leaked) || strings.Contains(re.Detail, leaked) {
			t.Errorf("secret/path %q leaked into redacted event: summary=%q detail=%q", leaked, re.Summary, re.Detail)
		}
	}
	if !strings.Contains(re.Summary, "[redacted]") || !strings.Contains(re.Detail, "[redacted]") {
		t.Errorf("expected [redacted] markers in summary/detail: summary=%q detail=%q", re.Summary, re.Detail)
	}
	if strings.Contains(ra.CurrentAction, "sk-proj-") || strings.Contains(ra.CurrentAction, "/home/alice") {
		t.Errorf("CurrentAction not scrubbed: %q", ra.CurrentAction)
	}
	if strings.Contains(redacted.Alerts[0].Message, "sk-123456") || strings.Contains(redacted.Alerts[0].Message, "/home/alice") {
		t.Errorf("Alert message not scrubbed: %q", redacted.Alerts[0].Message)
	}
	if strings.Contains(redacted.Analytics.Insights[0].Title, "secretToken123456") {
		t.Errorf("Insight title not scrubbed: %q", redacted.Analytics.Insights[0].Title)
	}

	// 4. Studio/stats/analytics preserved.
	if redacted.Stats.EstimatedCostUSD != 1.42 || redacted.Stats.Tokens.Input != 1000 {
		t.Errorf("Stats not preserved: %+v", redacted.Stats)
	}
	if redacted.Analytics.CacheHitPct != 72.5 || len(redacted.Analytics.ByModel) != 1 {
		t.Errorf("Analytics not preserved: %+v", redacted.Analytics)
	}
	if ra.State != model.StateCoding || ra.Name != "Claude-Main" {
		t.Errorf("Agent studio state not preserved: %+v", ra)
	}

	// 5. Original snapshot MUST NOT be mutated, even when mutating redacted slices/maps!
	redacted.Agents[0].Name = "MUTATED"
	redacted.Agents[0].ToolCounts["Edit"] = 999
	redacted.Agents[0].TouchedFiles[0] = "MUTATED"
	*redacted.Events[0].ExitCode = 42
	redacted.Conflicts[0].AgentIDs[0] = "MUTATED"
	redacted.Analytics.ByModel[0].Key = "MUTATED"
	redacted.Analytics.FileHotspots[0].AgentNames[0] = "MUTATED"
	redacted.Analytics.PackageOverlaps[0].Files[0] = "MUTATED"

	if orig.Agents[0].PID != 42424 || orig.Agents[0].TranscriptPath == "" {
		t.Fatal("original agent PID/TranscriptPath was mutated")
	}
	if orig.Agents[0].Workspace != "/Users/alice/projects/secret-app" {
		t.Fatalf("original Workspace mutated: %q", orig.Agents[0].Workspace)
	}
	if orig.Agents[0].Name != "Claude-Main" || orig.Agents[0].ToolCounts["Edit"] != 4 || orig.Agents[0].TouchedFiles[0] != "/Users/alice/projects/secret-app/main.go" {
		t.Fatal("original agent fields/maps/slices mutated via redacted copy")
	}
	if len(orig.PendingApprovals) != 1 {
		t.Fatal("original PendingApprovals mutated")
	}
	if *orig.Events[0].ExitCode != 1 || !strings.Contains(orig.Events[0].Summary, "sk-ant-api03") {
		t.Fatal("original Event mutated")
	}
	if orig.Conflicts[0].AgentIDs[0] != "a1" {
		t.Fatal("original Conflict mutated")
	}
	if orig.Analytics.ByModel[0].Key != "claude-sonnet-4" ||
		orig.Analytics.FileHotspots[0].AgentNames[0] != "Claude-Main" ||
		orig.Analytics.PackageOverlaps[0].Files[0] != "/home/alice/repo/pkg/a.go" {
		t.Fatal("original Analytics slices mutated")
	}
}
