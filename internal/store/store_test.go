package store

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

func TestStoreIngestClaudeHookAndSnapshot(t *testing.T) {
	st := New()
	sub := st.Subscribe()
	defer st.Unsubscribe(sub)

	ev := st.IngestHook(model.HookEvent{
		SessionID:     "sess-1234",
		HookEventName: "PreToolUse",
		ToolName:      "Edit",
		CWD:           "/home/dev/projects/my-app",
		ToolInput: map[string]interface{}{
			"file_path": "/home/dev/projects/my-app/main.go",
		},
	})

	if ev.AgentKind != model.KindClaude {
		t.Fatalf("expected kind claude, got %q", ev.AgentKind)
	}
	if ev.Type != "file_edit" {
		t.Fatalf("expected event type file_edit, got %q", ev.Type)
	}
	if ev.FilePath != "/home/dev/projects/my-app/main.go" {
		t.Fatalf("unexpected file_path: %q", ev.FilePath)
	}

	select {
	case snap := <-sub:
		if snap.Stats.TotalAgents != 1 || snap.Stats.ActiveAgents != 1 {
			t.Fatalf("unexpected stats: %+v", snap.Stats)
		}
		if len(snap.Events) != 1 {
			t.Fatalf("expected 1 event, got %d", len(snap.Events))
		}
		if snap.Agents[0].ToolCounts["Edit"] != 1 {
			t.Fatalf("expected Edit count 1, got %v", snap.Agents[0].ToolCounts)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for subscriber broadcast")
	}
}

func TestStoreDemoModeCleanup(t *testing.T) {
	st := New()
	st.SetDemoMode(true)
	st.RecordBatch(
		[]model.Agent{
			{ID: "demo-1", Name: "Demo Claude", Kind: model.KindClaude, State: model.StateCoding, Source: "demo", Demo: true},
			{ID: "real-1", Name: "Real Codex", Kind: model.KindCodex, State: model.StateWaiting, Source: "transcript"},
		},
		[]model.ActivityEvent{
			{ID: "e-demo", AgentID: "demo-1", Summary: "demo", Source: "demo"},
			{ID: "e-real", AgentID: "real-1", Summary: "real", Source: "transcript"},
		},
	)

	if len(st.Snapshot().Agents) != 2 {
		t.Fatalf("expected 2 agents")
	}

	st.SetDemoMode(false)
	snap := st.Snapshot()
	if len(snap.Agents) != 1 || snap.Agents[0].ID != "real-1" {
		t.Fatalf("expected only real agent after disabling demo mode, got %+v", snap.Agents)
	}
	if len(snap.Events) != 1 || snap.Events[0].ID != "e-real" {
		t.Fatalf("expected only real event after disabling demo mode, got %+v", snap.Events)
	}
}

func TestStoreConflictGuardAndCostEstimate(t *testing.T) {
	st := New()
	st.RecordBatch([]model.Agent{
		{
			ID:          "a1",
			Name:        "Claude · app",
			Kind:        model.KindClaude,
			State:       model.StateCoding,
			Model:       "claude-sonnet-4-6",
			CurrentFile: "/repo/server.go",
			Tokens:      model.TokenUsage{Input: 100_000, Output: 20_000, CacheRead: 50_000},
			Source:      "transcript",
		},
		{
			ID:          "a2",
			Name:        "Codex · app",
			Kind:        model.KindCodex,
			State:       model.StateReading,
			Model:       "gpt-5-codex",
			CurrentFile: "/repo/server.go",
			Tokens:      model.TokenUsage{Input: 50_000, Output: 10_000},
			Source:      "transcript",
		},
	}, nil)

	snap := st.Snapshot()
	if snap.Stats.ConflictCount != 1 || len(snap.Conflicts) != 1 {
		t.Fatalf("expected 1 file conflict on /repo/server.go, got %+v", snap.Conflicts)
	}
	if snap.Conflicts[0].FilePath != "/repo/server.go" {
		t.Fatalf("unexpected conflict path: %s", snap.Conflicts[0].FilePath)
	}
	if snap.Stats.EstimatedCostUSD <= 0.5 {
		t.Fatalf("expected positive estimated fleet cost, got %f", snap.Stats.EstimatedCostUSD)
	}
}

func TestStoreLeadAndSubagentHierarchy(t *testing.T) {
	st := New()
	st.IngestHook(model.HookEvent{
		AgentID:   "lead-claude",
		AgentName: "Claude Code · core",
		AgentKind: model.KindClaude,
		State:     model.StateCoding,
		Summary:   "Editing core.go",
	})
	st.IngestHook(model.HookEvent{
		AgentID:    "sub-runner",
		AgentName:  "Test Runner · core",
		AgentKind:  model.KindClaude,
		State:      model.StateRunningCmd,
		IsSubagent: true,
		ParentID:   "lead-claude",
		Role:       "Test Runner",
		Summary:    "Running unit tests",
	})

	snap := st.Snapshot()
	if snap.Stats.LeadAgents != 1 || snap.Stats.Subagents != 1 {
		t.Fatalf("expected 1 lead + 1 subagent, got lead=%d sub=%d", snap.Stats.LeadAgents, snap.Stats.Subagents)
	}
	var foundSub *model.Agent
	for i := range snap.Agents {
		if snap.Agents[i].ID == "sub-runner" {
			foundSub = &snap.Agents[i]
		}
	}
	if foundSub == nil || !foundSub.IsSubagent || foundSub.ParentName != "Claude Code · core" || foundSub.Role != "Test Runner" {
		t.Fatalf("unexpected subagent metadata: %+v", foundSub)
	}
}

func TestStoreProcessTranscriptDedup(t *testing.T) {
	st := New()
	now := time.Now()

	// Idle transcript Lead #1 matched by exact SessionID (even when workspace differs or empty)
	// Idle transcript Lead #2 matched by (Kind, NormalizedWorkspace) subdir prefix (no IsActiveState gate!)
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-sess1",
			Name:           "Claude Code · alpha",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			SessionID:      "uuid-1111",
			Workspace:      "/home/dev/projects/alpha",
			Source:         "transcript",
			LastActivityAt: now.Add(-10 * time.Minute),
		},
		{
			ID:             "codex-sess2",
			Name:           "Codex CLI · beta",
			Kind:           model.KindCodex,
			State:          model.StateIdle,
			SessionID:      "uuid-2222",
			Workspace:      "/home/dev/projects/beta",
			Source:         "transcript",
			LastActivityAt: now.Add(-15 * time.Minute),
		},
	}, nil)

	st.SyncProcessAgents([]model.Agent{
		{
			ID:             "proc-claude-101",
			Name:           "Claude Code #101",
			Kind:           model.KindClaude,
			State:          model.StateWaiting,
			PID:            101,
			CPUPercent:     1.2,
			MemPercent:     2.3,
			SessionID:      "uuid-1111",
			Source:         "process",
			LastActivityAt: now,
		},
		{
			ID:             "proc-codex-202",
			Name:           "Codex CLI · sub",
			Kind:           model.KindCodex,
			State:          model.StateWaiting,
			PID:            202,
			CPUPercent:     3.4,
			MemPercent:     1.5,
			Workspace:      "/home/dev/projects/beta/cmd/api/",
			Source:         "process",
			LastActivityAt: now,
		},
	})

	snap := st.Snapshot()
	if len(snap.Agents) != 2 {
		t.Fatalf("expected 2 merged Lead agents (no duplicate process pods), got %d: %+v", len(snap.Agents), snap.Agents)
	}
	byID := map[string]model.Agent{}
	for _, a := range snap.Agents {
		byID[a.ID] = a
	}
	if byID["claude-sess1"].PID != 101 || byID["claude-sess1"].CPUPercent != 1.2 {
		t.Fatalf("expected claude-sess1 to receive PID 101 via SessionID match, got %+v", byID["claude-sess1"])
	}
	if byID["codex-sess2"].PID != 202 || byID["codex-sess2"].CPUPercent != 3.4 {
		t.Fatalf("expected codex-sess2 to receive PID 202 via idle workspace prefix match, got %+v", byID["codex-sess2"])
	}
	if snap.Events == nil {
		t.Fatal("expected snap.Events to be non-nil slice")
	}
}

func TestStoreSubagentIdleTTLAndPrune(t *testing.T) {
	st := New()
	st.SetSubagentIdleTTL(5 * time.Minute)
	now := time.Now()
	tOld := now.Add(-10 * time.Minute)
	tRecent := now.Add(-30 * time.Second)

	st.RecordBatch([]model.Agent{
		{
			ID:             "lead-1",
			Name:           "Claude Code · app",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Tokens:         model.TokenUsage{Input: 1000, Output: 500},
			ToolCounts:     map[string]int{"Edit": 2},
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "sub-ttl-expired",
			Name:           "Sub Old",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			IsSubagent:     true,
			ParentID:       "lead-1",
			Tokens:         model.TokenUsage{Input: 4000, Output: 1000},
			ToolCounts:     map[string]int{"Read": 5},
			Source:         "transcript",
			LastActivityAt: tOld,
		},
		{
			ID:             "sub-recent-idle",
			Name:           "Sub Recent Idle",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			IsSubagent:     true,
			ParentID:       "lead-1",
			Tokens:         model.TokenUsage{Input: 2000, Output: 500},
			ToolCounts:     map[string]int{"Grep": 3},
			Source:         "transcript",
			LastActivityAt: tRecent,
		},
	}, nil)

	snap := st.Snapshot()
	if snap.Stats.ArchivedSubagents != 1 {
		t.Fatalf("expected 1 TTL-archived subagent, got %d", snap.Stats.ArchivedSubagents)
	}
	if snap.Stats.TotalAgents != 2 || snap.Stats.Subagents != 1 || snap.Stats.IdleAgents != 1 {
		t.Fatalf("unexpected visible agent counts: %+v", snap.Stats)
	}
	// FleetStats must still include archived subagent's tokens, cost, and tool calls!
	if snap.Stats.Tokens.Input != 7000 || snap.Stats.Tokens.Output != 2000 || snap.Stats.TotalToolCall != 10 {
		t.Fatalf("expected archived subagent stats preserved, got %+v", snap.Stats)
	}
	if snap.Stats.EstimatedCostUSD <= 0 {
		t.Fatalf("expected positive cost including archived subagent")
	}

	// PruneIdleSubagents should archive sub-recent-idle (and not double-count already archived sub-ttl-expired).
	pruned := st.PruneIdleSubagents()
	if pruned != 1 {
		t.Fatalf("expected 1 newly pruned subagent, got %d", pruned)
	}
	snap = st.Snapshot()
	if snap.Stats.ArchivedSubagents != 2 || snap.Stats.Subagents != 0 {
		t.Fatalf("expected 2 archived and 0 visible subagents after prune, got %+v", snap.Stats)
	}

	// Re-recording sub-recent-idle with the SAME LastActivityAt must NOT resurrect it!
	st.RecordBatch([]model.Agent{
		{
			ID:             "sub-recent-idle",
			Name:           "Sub Recent Idle",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			IsSubagent:     true,
			ParentID:       "lead-1",
			Source:         "transcript",
			LastActivityAt: tRecent,
		},
	}, nil)
	if s2 := st.Snapshot(); s2.Stats.Subagents != 0 {
		t.Fatalf("pruned subagent resurrected by unchanged scan! %+v", s2.Stats)
	}

	// New activity wakes it back up cleanly.
	st.RecordBatch([]model.Agent{
		{
			ID:             "sub-recent-idle",
			Name:           "Sub Recent Idle",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			IsSubagent:     true,
			ParentID:       "lead-1",
			Source:         "transcript",
			LastActivityAt: now.Add(time.Second),
		},
	}, nil)
	if s3 := st.Snapshot(); s3.Stats.Subagents != 1 {
		t.Fatalf("expected subagent to un-archive on new activity, got %+v", s3.Stats)
	}
}

func TestStoreClaudeSubagentHookDoesNotClobberLead(t *testing.T) {
	st := New()
	st.IngestHook(model.HookEvent{
		SessionID:     "lead-sess-xyz",
		HookEventName: "PreToolUse",
		ToolName:      "Edit",
		CWD:           "/home/dev/projects/core",
	})

	// SubagentStart / SubagentStop arrive with the parent Lead's session_id!
	st.IngestHook(model.HookEvent{
		SessionID:     "lead-sess-xyz",
		HookEventName: "SubagentStart",
		AgentType:     "Explore",
		CWD:           "/home/dev/projects/core",
	})
	st.IngestHook(model.HookEvent{
		SessionID:     "lead-sess-xyz",
		HookEventName: "SubagentStop",
		AgentType:     "Explore",
		CWD:           "/home/dev/projects/core",
	})

	snap := st.Snapshot()
	if snap.Stats.LeadAgents != 1 || snap.Stats.Subagents != 1 {
		t.Fatalf("expected 1 lead + 1 subagent, got %+v (agents=%+v)", snap.Stats, snap.Agents)
	}
	for _, a := range snap.Agents {
		if !a.IsSubagent {
			if a.Name != "Claude Code · core" {
				t.Fatalf("Lead name was clobbered: %q", a.Name)
			}
			if a.State != model.StateCoding {
				t.Fatalf("Lead state was clobbered: %s", a.State)
			}
		} else {
			if a.State != model.StateIdle || a.Role != "Explore" {
				t.Fatalf("unexpected subagent state/role: %+v", a)
			}
		}
	}

	// PostToolUseFailure and SessionEnd on Lead
	st.IngestHook(model.HookEvent{
		SessionID:     "lead-sess-xyz",
		HookEventName: "PostToolUseFailure",
		ToolName:      "Bash",
		Error:         "exit status 2",
	})
	snap = st.Snapshot()
	var lead model.Agent
	for _, a := range snap.Agents {
		if !a.IsSubagent {
			lead = a
		}
	}
	if lead.State != model.StateError || lead.Name != "Claude Code · core" {
		t.Fatalf("expected Lead in StateError with preserved name, got %+v", lead)
	}

	st.IngestHook(model.HookEvent{
		SessionID:     "lead-sess-xyz",
		HookEventName: "SessionEnd",
	})
	snap = st.Snapshot()
	for _, a := range snap.Agents {
		if !a.IsSubagent && a.State != model.StateIdle {
			t.Fatalf("expected Lead idle after SessionEnd, got %s", a.State)
		}
	}
}

func TestStoreRecencyAndHookPriorityGuard(t *testing.T) {
	st := New()
	now := time.Now()

	st.IngestHook(model.HookEvent{
		SessionID:     "sess-recency-1",
		HookEventName: "PreToolUse",
		ToolName:      "Edit",
		CWD:           "/home/dev/projects/app",
		ToolInput: map[string]interface{}{
			"file_path": "/home/dev/projects/app/main.go",
		},
	})

	// Older transcript poll must NOT overwrite fresher hook state/action/tool/file,
	// while still updating tokens and model.
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-sess-recen",
			Name:           "Claude Code · app",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			Model:          "claude-sonnet-4-6",
			CurrentAction:  "Old transcript summary",
			CurrentTool:    "Read",
			CurrentFile:    "/home/dev/projects/app/old.go",
			Tokens:         model.TokenUsage{Input: 4200, Output: 900},
			Source:         "transcript",
			SessionID:      "sess-recency-1",
			LastActivityAt: now.Add(-5 * time.Second),
		},
	}, nil)

	ag, ok := st.GetAgent("claude-sess-recen")
	if !ok {
		t.Fatal("expected agent claude-sess-recen to exist")
	}
	if ag.State != model.StateCoding {
		t.Fatalf("expected hook state coding to be preserved, got %s", ag.State)
	}
	if ag.CurrentTool != "Edit" || ag.CurrentFile != "/home/dev/projects/app/main.go" {
		t.Fatalf("expected hook tool/file preserved, got tool=%q file=%q", ag.CurrentTool, ag.CurrentFile)
	}
	if ag.Tokens.Input != 4200 || ag.Model != "claude-sonnet-4-6" {
		t.Fatalf("expected tokens and model updated, got tokens=%+v model=%q", ag.Tokens, ag.Model)
	}
}

func TestStoreSnapshotDisambiguationStable(t *testing.T) {
	st := New()
	now := time.Now()

	// Batch 1: first Lead + two same-named Subagents
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-1111aaaa",
			Name:           "Claude Code · repo",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "sub-aaaa1111",
			Name:           "Explore · repo",
			Kind:           model.KindClaude,
			State:          model.StateReading,
			IsSubagent:     true,
			ParentID:       "claude-1111aaaa",
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "sub-bbbb2222",
			Name:           "Explore · repo",
			Kind:           model.KindClaude,
			State:          model.StateReading,
			IsSubagent:     true,
			ParentID:       "claude-1111aaaa",
			Source:         "transcript",
			LastActivityAt: now,
		},
	}, nil)

	// Batch 2: second Lead with same name (as if first Lead was cached and skipped in batch 2)
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-2222bbbb",
			Name:           "Claude Code · repo",
			Kind:           model.KindClaude,
			State:          model.StateWaiting,
			Source:         "transcript",
			LastActivityAt: now,
		},
	}, nil)

	snap := st.Snapshot()
	byID := map[string]model.Agent{}
	for _, a := range snap.Agents {
		byID[a.ID] = a
	}
	if byID["claude-1111aaaa"].Name != "Claude Code · repo #aaaa" {
		t.Fatalf("unexpected disambiguated lead 1 name: %q", byID["claude-1111aaaa"].Name)
	}
	if byID["claude-2222bbbb"].Name != "Claude Code · repo #bbbb" {
		t.Fatalf("unexpected disambiguated lead 2 name: %q", byID["claude-2222bbbb"].Name)
	}
	if byID["sub-aaaa1111"].Name != "Explore · repo #1111" || byID["sub-bbbb2222"].Name != "Explore · repo #2222" {
		t.Fatalf("unexpected disambiguated subagent names: %q, %q", byID["sub-aaaa1111"].Name, byID["sub-bbbb2222"].Name)
	}
	if byID["sub-aaaa1111"].ParentName != "Claude Code · repo #aaaa" {
		t.Fatalf("expected subagent ParentName to use disambiguated lead name, got %q", byID["sub-aaaa1111"].ParentName)
	}

	// Re-updating only Lead 1 in a subsequent batch must keep disambiguation stable and never mutate base name.
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-1111aaaa",
			Name:           "Claude Code · repo",
			Kind:           model.KindClaude,
			State:          model.StateThinking,
			Source:         "transcript",
			LastActivityAt: now.Add(time.Second),
		},
	}, nil)
	snap2 := st.Snapshot()
	for _, a := range snap2.Agents {
		if a.ID == "claude-1111aaaa" && a.Name != "Claude Code · repo #aaaa" {
			t.Fatalf("disambiguated name flickered on partial batch: %q", a.Name)
		}
	}
	raw, _ := st.GetAgent("claude-1111aaaa")
	if raw.Name != "Claude Code · repo" {
		t.Fatalf("expected stored base name untouched, got %q", raw.Name)
	}
}

func TestStoreHookBeforeTranscriptLeadDedup(t *testing.T) {
	st := New()
	now := time.Now()
	sessID := "abc1234567890-uuid"

	// 1. Claude hook arrives BEFORE transcript is scanned.
	st.IngestHook(model.HookEvent{
		SessionID:     sessID,
		HookEventName: "PreToolUse",
		ToolName:      "Bash",
		CWD:           "/home/dev/projects/core",
	})

	// 2. Transcript arrives with ParseClaudeTranscript ID ("claude-" + 10 chars of sessID).
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-abc1234567",
			Name:           "Claude Code · core",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			SessionID:      sessID,
			Workspace:      "/home/dev/projects/core",
			Source:         "transcript",
			LastActivityAt: now.Add(-2 * time.Second),
		},
	}, nil)

	snap := st.Snapshot()
	if snap.Stats.LeadAgents != 1 || len(snap.Agents) != 1 {
		t.Fatalf("expected 1 merged Claude Lead (not 2), got %d: %+v", len(snap.Agents), snap.Agents)
	}
	if snap.Agents[0].State != model.StateRunningCmd {
		t.Fatalf("expected fresher hook state running_cmd preserved, got %s", snap.Agents[0].State)
	}

	// 3. Cross-ID hook Lead + transcript Lead with matching SessionID in snapshotLocked()
	st.RecordBatch([]model.Agent{
		{
			ID:             "hook-codex-99",
			Name:           "Codex CLI · api",
			Kind:           model.KindCodex,
			State:          model.StateCoding,
			CurrentAction:  "Editing api.go",
			SessionID:      "codex-sess-99",
			Source:         "hook",
			LastActivityAt: now,
		},
		{
			ID:             "codex-99",
			Name:           "Codex CLI · api",
			Kind:           model.KindCodex,
			State:          model.StateIdle,
			SessionID:      "codex-sess-99",
			Source:         "transcript",
			LastActivityAt: now.Add(-3 * time.Second),
		},
		{
			ID:             "sub-of-hook",
			Name:           "Worker · api",
			Kind:           model.KindCodex,
			State:          model.StateReading,
			IsSubagent:     true,
			ParentID:       "hook-codex-99",
			Source:         "hook",
			LastActivityAt: now,
		},
	}, nil)

	snap2 := st.Snapshot()
	if snap2.Stats.LeadAgents != 2 {
		t.Fatalf("expected 2 Leads total (1 claude + 1 deduped codex), got %d: %+v", snap2.Stats.LeadAgents, snap2.Agents)
	}
	for _, a := range snap2.Agents {
		if a.ID == "hook-codex-99" {
			t.Fatalf("expected hook-codex-99 to be merged into codex-99")
		}
		if a.ID == "codex-99" && a.State != model.StateCoding {
			t.Fatalf("expected codex-99 to inherit fresher hook state coding, got %s", a.State)
		}
		if a.ID == "sub-of-hook" && a.ParentID != "codex-99" {
			t.Fatalf("expected sub-of-hook ParentID remapped to codex-99, got %q", a.ParentID)
		}
	}
}

func TestStoreMultiPIDAbsorptionEvictionAndSnapshotJSON(t *testing.T) {
	st := New()
	now := time.Now()

	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-lead",
			Name:           "Claude Code · ws",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			SessionID:      "sess-multi",
			Workspace:      "/home/dev/projects/ws",
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "dead-old-agent",
			Name:           "Old Agent",
			Kind:           model.KindCodex,
			State:          model.StateIdle,
			Source:         "transcript",
			LastActivityAt: now.Add(-49 * time.Hour),
		},
	}, nil)

	st.SyncProcessAgents([]model.Agent{
		{
			ID:             "proc-claude-1001",
			Name:           "Claude Code · ws",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			PID:            1001,
			CPUPercent:     12.5,
			MemPercent:     1.0,
			SessionID:      "sess-multi",
			Workspace:      "/home/dev/projects/ws",
			Source:         "process",
			LastActivityAt: now,
		},
		{
			ID:             "proc-claude-1002",
			Name:           "Claude Code · ws",
			Kind:           model.KindClaude,
			State:          model.StateWaiting,
			PID:            1002,
			CPUPercent:     3.5,
			MemPercent:     0.5,
			SessionID:      "sess-multi",
			Workspace:      "/home/dev/projects/ws",
			Source:         "process",
			LastActivityAt: now,
		},
		{
			ID:             "proc-claude-1003",
			Name:           "Claude Code · ws",
			Kind:           model.KindClaude,
			State:          model.StateWaiting,
			PID:            1003,
			CPUPercent:     2.0,
			MemPercent:     0.25,
			Workspace:      "/home/dev/projects/ws",
			Source:         "process",
			LastActivityAt: now,
		},
	})

	snap := st.Snapshot()
	if len(snap.Agents) != 1 {
		t.Fatalf("expected 1 Lead (49h old evicted + 3 PIDs absorbed), got %d: %+v", len(snap.Agents), snap.Agents)
	}
	if snap.Agents[0].PID != 1001 || snap.Agents[0].CPUPercent != 18.0 {
		t.Fatalf("expected primary PID 1001 with absorbed CPU 18.0, got PID=%d CPU=%v", snap.Agents[0].PID, snap.Agents[0].CPUPercent)
	}

	raw := st.SnapshotJSON()
	var decoded model.FleetSnapshot
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("SnapshotJSON returned invalid JSON: %v", err)
	}
	if len(decoded.Agents) != 1 || decoded.Agents[0].ID != "claude-lead" {
		t.Fatalf("unexpected SnapshotJSON payload: %+v", decoded.Agents)
	}
}

func TestStoreStuckLoopDetection(t *testing.T) {
	st := New()
	defaults := st.GetGuardrails()
	if defaults.ContextWarnPct != 85 || defaults.LoopThreshold != 4 || defaults.FleetBudgetUSD != 0 || defaults.AgentBudgetUSD != 0 {
		t.Fatalf("unexpected default guardrails: %+v", defaults)
	}

	// Verify clamping in SetGuardrails
	clamped := st.SetGuardrails(model.GuardrailConfig{
		FleetBudgetUSD: -10,
		AgentBudgetUSD: math.NaN(),
		ContextWarnPct: 150,
		LoopThreshold:  1,
	})
	if clamped.FleetBudgetUSD != 0 || clamped.AgentBudgetUSD != 0 || clamped.ContextWarnPct != 100 || clamped.LoopThreshold != 2 {
		t.Fatalf("unexpected clamped guardrails: %+v", clamped)
	}

	st.SetGuardrails(model.GuardrailConfig{ContextWarnPct: 85, LoopThreshold: 4})
	now := time.Now()
	exit1 := 1

	st.RecordBatch(
		[]model.Agent{
			{ID: "loop-same", Name: "Loop Same", Kind: model.KindClaude, State: model.StateRunningCmd, Source: "hook", LastActivityAt: now},
			{ID: "loop-err", Name: "Loop Err", Kind: model.KindCodex, State: model.StateError, Source: "hook", LastActivityAt: now},
			{ID: "loop-old", Name: "Loop Old", Kind: model.KindClaude, State: model.StateCoding, Source: "hook", LastActivityAt: now},
		},
		[]model.ActivityEvent{
			// 4 identical tool+summary calls within 3m -> stuck_loop
			{ID: "s1", AgentID: "loop-same", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-30 * time.Second)},
			{ID: "s2", AgentID: "loop-same", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-20 * time.Second)},
			{ID: "s3", AgentID: "loop-same", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-10 * time.Second)},
			{ID: "s4", AgentID: "loop-same", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-5 * time.Second)},
			// 4 failures within 3m -> stuck_loop
			{ID: "e1", AgentID: "loop-err", Type: "error", Tool: "Bash", Summary: "exit 1", ExitCode: &exit1, Timestamp: now.Add(-40 * time.Second)},
			{ID: "e2", AgentID: "loop-err", Type: "error", Tool: "Bash", Summary: "exit 2", ExitCode: &exit1, Timestamp: now.Add(-30 * time.Second)},
			{ID: "e3", AgentID: "loop-err", Type: "error", Tool: "Bash", Summary: "exit 3", ExitCode: &exit1, Timestamp: now.Add(-20 * time.Second)},
			{ID: "e4", AgentID: "loop-err", Type: "error", Tool: "Bash", Summary: "exit 4", ExitCode: &exit1, Timestamp: now.Add(-10 * time.Second)},
			// 4 identical events older than 3m -> NOT a stuck_loop
			{ID: "o1", AgentID: "loop-old", Type: "file_edit", Tool: "Edit", Summary: "Edit main.go", Timestamp: now.Add(-6 * time.Minute)},
			{ID: "o2", AgentID: "loop-old", Type: "file_edit", Tool: "Edit", Summary: "Edit main.go", Timestamp: now.Add(-5 * time.Minute)},
			{ID: "o3", AgentID: "loop-old", Type: "file_edit", Tool: "Edit", Summary: "Edit main.go", Timestamp: now.Add(-4 * time.Minute)},
			{ID: "o4", AgentID: "loop-old", Type: "file_edit", Tool: "Edit", Summary: "Edit main.go", Timestamp: now.Add(-3*time.Minute - 5*time.Second)},
		},
	)

	snap := st.Snapshot()
	stuckByAgent := map[string]model.Alert{}
	for _, al := range snap.Alerts {
		if al.Type == "stuck_loop" {
			stuckByAgent[al.AgentID] = al
		}
	}
	if al, ok := stuckByAgent["loop-same"]; !ok || al.Severity != "critical" {
		t.Fatalf("expected critical stuck_loop for loop-same, got %+v", stuckByAgent)
	}
	if al, ok := stuckByAgent["loop-err"]; !ok || al.Severity != "critical" {
		t.Fatalf("expected critical stuck_loop for loop-err, got %+v", stuckByAgent)
	}
	if _, ok := stuckByAgent["loop-old"]; ok {
		t.Fatalf("did not expect stuck_loop for events outside 3m window: %+v", stuckByAgent["loop-old"])
	}
}

func TestStoreBudgetAndContextAlertsAndOrdering(t *testing.T) {
	st := New()
	st.SetGuardrails(model.GuardrailConfig{
		FleetBudgetUSD: 5.0,
		AgentBudgetUSD: 2.0,
		ContextWarnPct: 85,
		LoopThreshold:  4,
	})
	now := time.Now()

	st.RecordBatch([]model.Agent{
		{
			ID:             "opus-heavy",
			Name:           "Claude Opus",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Model:          "claude-opus-4-6",
			Tokens:         model.TokenUsage{Input: 160_000, Output: 20_000}, // 180k/200k = 90% >= 85%; cost = 2.4 + 1.5 = $3.90 >= $2
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "codex-mid",
			Name:           "Codex Mid",
			Kind:           model.KindCodex,
			State:          model.StateWaiting,
			Model:          "gpt-5-codex",
			Tokens:         model.TokenUsage{Input: 300_000, Output: 50_000}, // 350k/400k = 87.5% >= 85%; cost = 0.75 + 0.50 = $1.25; fleet = $5.15 >= $5
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "gemini-ok",
			Name:           "Gemini OK",
			Kind:           model.KindGemini,
			State:          model.StateReading,
			Model:          "gemini-2.5-pro",
			Tokens:         model.TokenUsage{Input: 250_000, Output: 10_000}, // 260k/1M = 26% < 85%
			Source:         "transcript",
			LastActivityAt: now,
		},
	}, nil)

	snap := st.Snapshot()
	byKey := map[string]model.Alert{}
	for _, al := range snap.Alerts {
		byKey[al.ID] = al
	}

	if al, ok := byKey["budget_exceeded:fleet"]; !ok || al.Severity != "critical" {
		t.Fatalf("expected critical budget_exceeded alert, got %+v", snap.Alerts)
	}
	if al, ok := byKey["agent_budget:opus-heavy"]; !ok || al.Severity != "warning" {
		t.Fatalf("expected warning agent_budget alert for opus-heavy, got %+v", snap.Alerts)
	}
	if _, ok := byKey["agent_budget:codex-mid"]; ok {
		t.Fatalf("did not expect agent_budget alert for codex-mid ($1.25 < $2.00)")
	}
	if _, ok := byKey["context_high:opus-heavy"]; !ok {
		t.Fatalf("expected context_high alert for opus-heavy (90%%)")
	}
	if _, ok := byKey["context_high:codex-mid"]; !ok {
		t.Fatalf("expected context_high alert for codex-mid (87.5%% of 400k)")
	}
	if _, ok := byKey["context_high:gemini-ok"]; ok {
		t.Fatalf("did not expect context_high alert for gemini-ok (26%% of 1M)")
	}
	if al, ok := byKey["waiting:codex-mid"]; !ok || al.Severity != "info" {
		t.Fatalf("expected info waiting alert for codex-mid")
	}

	// Verify strict severity ordering: critical -> warning -> info
	lastRank := -1
	for _, al := range snap.Alerts {
		rank := alertSeverityRank(al.Severity)
		if rank < lastRank {
			t.Fatalf("alerts not sorted by severity: %+v", snap.Alerts)
		}
		lastRank = rank
	}
}

func TestStoreCheckFileConflict(t *testing.T) {
	st := New()
	now := time.Now()

	st.RecordBatch([]model.Agent{
		{
			ID:             "active-editor",
			Name:           "Claude · app",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			CurrentFile:    "/repo/internal/store/store.go",
			TouchedFiles:   []string{"/repo/internal/store/history.go"},
			Source:         "hook",
			LastActivityAt: now,
		},
		{
			ID:             "idle-editor",
			Name:           "Idle Agent",
			Kind:           model.KindCodex,
			State:          model.StateIdle,
			CurrentFile:    "/repo/only_idle.go",
			Source:         "hook",
			LastActivityAt: now,
		},
		{
			ID:             "archived-sub",
			Name:           "Old Sub",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			IsSubagent:     true,
			ParentID:       "active-editor",
			CurrentFile:    "/repo/archived.go",
			Archived:       true,
			Source:         "transcript",
			LastActivityAt: now.Add(-10 * time.Minute),
		},
	}, nil)

	// Other agent editing CurrentFile triggers conflict
	if c := st.CheckFileConflict("other-agent", "/repo/internal/store/store.go"); c == nil || len(c.AgentIDs) != 1 || c.AgentIDs[0] != "active-editor" {
		t.Fatalf("expected conflict with active-editor on store.go, got %+v", c)
	}
	// Other agent recently touched file in TouchedFiles triggers conflict
	if c := st.CheckFileConflict("other-agent", "/repo/internal/store/history.go"); c == nil || c.AgentIDs[0] != "active-editor" {
		t.Fatalf("expected conflict with active-editor on recently touched history.go, got %+v", c)
	}
	// Same agent checking its own file does NOT self-conflict
	if c := st.CheckFileConflict("active-editor", "/repo/internal/store/store.go"); c != nil {
		t.Fatalf("expected no self-conflict, got %+v", c)
	}
	// Idle or archived agents do NOT cause conflicts
	if c := st.CheckFileConflict("other-agent", "/repo/only_idle.go"); c != nil {
		t.Fatalf("expected no conflict with idle agent, got %+v", c)
	}
	if c := st.CheckFileConflict("other-agent", "/repo/archived.go"); c != nil {
		t.Fatalf("expected no conflict with archived subagent, got %+v", c)
	}
}

func TestStoreAnalyticsAndHookTraceFields(t *testing.T) {
	st := New()
	ev := st.IngestHook(model.HookEvent{
		AgentID:    "claude-1",
		AgentName:  "Claude · web",
		AgentKind:  model.KindClaude,
		Model:      "claude-opus-4-6",
		Project:    "web-app",
		Node:       "devbox-1",
		Tool:       "Bash",
		Summary:    "npm test",
		DurationMs: 400,
		TraceID:    "trace-abc",
		SpanID:     "span-123",
		Tokens:     &model.TokenUsage{Input: 100_000, Output: 10_000, CacheRead: 300_000},
	})
	if ev.DurationMs != 400 || ev.TraceID != "trace-abc" || ev.SpanID != "span-123" {
		t.Fatalf("expected hook trace/duration fields propagated, got %+v", ev)
	}

	st.RecordBatch(
		[]model.Agent{
			{
				ID:       "codex-1",
				Name:     "Codex · api",
				Kind:     model.KindCodex,
				State:    model.StateCoding,
				Model:    "gpt-5-codex",
				Project:  "api-svc",
				Node:     "devbox-2",
				Worktree: "/wt/feat-auth",
				Tokens:   model.TokenUsage{Input: 100_000, Output: 10_000, CacheRead: 100_000},
				Source:   "transcript",
			},
		},
		[]model.ActivityEvent{
			{ID: "ev-lat", AgentID: "codex-1", Type: "command", Tool: "Bash", Summary: "go test", DurationMs: 200},
		},
	)

	ag, ok := st.GetAgent("codex-1")
	if !ok || ag.Node != "devbox-2" || ag.Worktree != "/wt/feat-auth" {
		t.Fatalf("expected Node and Worktree preserved, got %+v", ag)
	}

	snap := st.Snapshot()
	an := snap.Analytics
	if len(an.ByModel) != 2 || an.ByModel[0].Key != "claude-opus-4-6" || an.ByModel[1].Key != "gpt-5-codex" {
		t.Fatalf("unexpected ByModel analytics ordering: %+v", an.ByModel)
	}
	if len(an.ByRepo) != 2 || an.ByRepo[0].Key != "web-app" {
		t.Fatalf("unexpected ByRepo analytics: %+v", an.ByRepo)
	}
	if len(an.ByNode) != 2 || an.ByNode[0].Key != "devbox-1" || an.ByNode[1].Key != "devbox-2" {
		t.Fatalf("unexpected ByNode analytics: %+v", an.ByNode)
	}
	// Total input = 200k, total cache_read = 400k -> 400k / 600k * 100 = 66.666...%
	if math.Abs(an.CacheHitPct-66.6667) > 0.1 {
		t.Fatalf("expected CacheHitPct ~66.67, got %v", an.CacheHitPct)
	}
	// Latency events: 400ms and 200ms -> avg 300ms
	if math.Abs(an.AvgToolLatencyMs-300.0) > 0.01 {
		t.Fatalf("expected AvgToolLatencyMs 300, got %v", an.AvgToolLatencyMs)
	}
}

func TestStoreIngestRelayAndMarkAgentStopped(t *testing.T) {
	st := New()
	now := time.Now()

	st.IngestRelay("gpu-box-01",
		[]model.Agent{
			{
				ID:             "lead-1",
				Name:           "Claude Remote",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Workspace:      "/srv/repo",
				LastActivityAt: now,
			},
			{
				ID:             "gpu-box-01:sub-1", // already prefixed
				Name:           "Sub Remote",
				Kind:           model.KindClaude,
				State:          model.StateReading,
				IsSubagent:     true,
				ParentID:       "lead-1",
				LastActivityAt: now,
			},
		},
		[]model.ActivityEvent{
			{ID: "ev-1", AgentID: "lead-1", Type: "file_edit", Tool: "Edit", Summary: "Edit remote.go", Timestamp: now},
		},
	)

	// Local process in same workspace path must NOT merge into remote relay agent
	st.SyncProcessAgents([]model.Agent{
		{
			ID:             "proc-claude-999",
			Name:           "Local Claude",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			PID:            999,
			Workspace:      "/srv/repo",
			Source:         "process",
			LastActivityAt: now,
		},
	})

	snap := st.Snapshot()
	byID := map[string]model.Agent{}
	for _, a := range snap.Agents {
		byID[a.ID] = a
	}
	lead, ok := byID["gpu-box-01:lead-1"]
	if !ok || lead.Node != "gpu-box-01" || lead.Source != "relay" || lead.PID != 0 {
		t.Fatalf("unexpected relayed lead agent: %+v", lead)
	}
	sub, ok := byID["gpu-box-01:sub-1"]
	if !ok || sub.ParentID != "gpu-box-01:lead-1" || sub.Node != "gpu-box-01" {
		t.Fatalf("unexpected relayed subagent: %+v", sub)
	}
	if _, ok := byID["proc-claude-999"]; !ok {
		t.Fatalf("expected local process agent not absorbed into remote relay agent")
	}

	// MarkAgentStopped transitions agent to idle with operator message and records status event
	if st.MarkAgentStopped("non-existent") {
		t.Fatal("expected MarkAgentStopped to return false for unknown agent")
	}
	if !st.MarkAgentStopped("gpu-box-01:lead-1") {
		t.Fatal("expected MarkAgentStopped to return true for existing agent")
	}
	stopped, _ := st.GetAgent("gpu-box-01:lead-1")
	if stopped.State != model.StateIdle || stopped.CurrentAction != "Stopped by operator" {
		t.Fatalf("unexpected stopped agent state: %+v", stopped)
	}
	snap2 := st.Snapshot()
	foundStopEv := false
	for _, ev := range snap2.Events {
		if ev.AgentID == "gpu-box-01:lead-1" && ev.Type == "status" && ev.Summary == "Stopped by operator" {
			foundStopEv = true
		}
	}
	if !foundStopEv {
		t.Fatalf("expected status event recorded for MarkAgentStopped")
	}
}

func TestHistoryRecorderRingBufferAndJSONLPersistence(t *testing.T) {
	dir := t.TempDir()
	histPath := filepath.Join(dir, "replay.jsonl")

	st := New()
	if err := st.SetHistoryFile(histPath); err != nil {
		t.Fatalf("SetHistoryFile failed: %v", err)
	}

	// Empty snapshot before any agents should not record
	base := time.Now().Add(-20 * time.Minute)
	if st.history.Record(model.FleetSnapshot{Timestamp: base}) {
		t.Fatal("expected empty initial snapshot not to record")
	}

	// Build an event list > 40 to verify lean event capping
	manyEvents := make([]model.ActivityEvent, 65)
	for i := range manyEvents {
		manyEvents[i] = model.ActivityEvent{
			ID:      fmt.Sprintf("ev-%d", i),
			AgentID: "a1",
			Summary: "step",
		}
	}

	// First frame with agents records immediately; frame 500ms later is skipped (< 2s interval)
	s0 := model.FleetSnapshot{
		Timestamp: base,
		Stats:     model.FleetStats{TotalAgents: 1, ActiveAgents: 1, EstimatedCostUSD: 0.42},
		Agents:    []model.Agent{{ID: "a1", Name: "Claude", State: model.StateCoding}},
		Events:    manyEvents,
	}
	if !st.history.Record(s0) {
		t.Fatal("expected first frame with agents to record")
	}
	sTooSoon := s0
	sTooSoon.Timestamp = base.Add(500 * time.Millisecond)
	if st.history.Record(sTooSoon) {
		t.Fatal("expected frame within 2s min interval to be skipped")
	}

	// Verify lean cap on events (40)
	f0, ok := st.HistoryFrame(0)
	if !ok || len(f0.Snapshot.Events) != maxHistoryFrameEvents {
		t.Fatalf("expected frame 0 to have %d capped events, got ok=%v len=%d", maxHistoryFrameEvents, ok, len(f0.Snapshot.Events))
	}

	// Record 610 more frames spaced 3s apart -> tests both 360 ring cap and >600 line JSONL compaction
	for i := 1; i <= 610; i++ {
		ts := base.Add(time.Duration(i) * 3 * time.Second)
		snap := model.FleetSnapshot{
			Timestamp: ts,
			Stats:     model.FleetStats{TotalAgents: 1, ActiveAgents: 1, EstimatedCostUSD: float64(i) * 0.01},
			Agents:    []model.Agent{{ID: "a1", Name: fmt.Sprintf("Frame-%d", i), State: model.StateCoding}},
		}
		if !st.history.Record(snap) {
			t.Fatalf("expected frame %d to record", i)
		}
	}

	summaries := st.HistorySummaries()
	if len(summaries) != defaultMaxHistoryFrames {
		t.Fatalf("expected ring buffer capped at %d frames, got %d", defaultMaxHistoryFrames, len(summaries))
	}
	// Last recorded frame should be i=610
	lastFrame, ok := st.HistoryFrame(len(summaries) - 1)
	if !ok || lastFrame.Snapshot.Agents[0].Name != "Frame-610" {
		t.Fatalf("expected newest frame to be Frame-610, got %+v", lastFrame)
	}
	// Out of bounds index returns false
	if _, ok := st.HistoryFrame(len(summaries)); ok {
		t.Fatal("expected out-of-bounds HistoryFrame to return false")
	}

	// Check file was compacted below maxHistoryFileLines
	raw, err := os.ReadFile(histPath)
	if err != nil {
		t.Fatalf("failed reading history file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) > maxHistoryFileLines {
		t.Fatalf("expected JSONL file compacted <= %d lines, got %d", maxHistoryFileLines, len(lines))
	}

	// Reload into a brand new Store and verify round-trip persistence
	st2 := New()
	if err := st2.SetHistoryFile(histPath); err != nil {
		t.Fatalf("reload SetHistoryFile failed: %v", err)
	}
	reloaded := st2.HistorySummaries()
	if len(reloaded) != defaultMaxHistoryFrames {
		t.Fatalf("expected %d reloaded frames, got %d", defaultMaxHistoryFrames, len(reloaded))
	}
	rfLast, ok := st2.HistoryFrame(len(reloaded) - 1)
	if !ok || rfLast.Snapshot.Agents[0].Name != "Frame-610" {
		t.Fatalf("unexpected reloaded last frame: %+v", rfLast)
	}

	// ClearHistory empties memory and truncates disk file
	st2.ClearHistory()
	if len(st2.HistorySummaries()) != 0 {
		t.Fatalf("expected 0 frames after ClearHistory")
	}
	rawAfter, err := os.ReadFile(histPath)
	if err != nil || len(rawAfter) != 0 {
		t.Fatalf("expected empty history file after ClearHistory, got err=%v len=%d", err, len(rawAfter))
	}
}

func TestStoreAutoStopGuardrailsAndCooldown(t *testing.T) {
	st := New()

	type stopCall struct {
		agent  model.Agent
		reason string
	}
	var mu sync.Mutex
	var calls []stopCall
	calledCh := make(chan stopCall, 10)

	st.SetAutoStopHandler(func(agent model.Agent, reason string) {
		// Verify callback runs outside store mutex by calling Snapshot() safely.
		_ = st.Snapshot()
		c := stopCall{agent: agent, reason: reason}
		mu.Lock()
		calls = append(calls, c)
		mu.Unlock()
		calledCh <- c
	})

	// 1. AutoStopOnLoop enabled -> stuck_loop triggers handler asynchronously once (60s cooldown dedup).
	st.SetGuardrails(model.GuardrailConfig{
		LoopThreshold:  3,
		AutoStopOnLoop: true,
	})

	now := time.Now()
	st.RecordBatch(
		[]model.Agent{
			{ID: "looper", Name: "Claude Looper", Kind: model.KindClaude, State: model.StateRunningCmd, Source: "hook", LastActivityAt: now},
			{ID: "idle-agent", Name: "Idle Agent", Kind: model.KindCodex, State: model.StateIdle, Source: "hook", LastActivityAt: now},
		},
		[]model.ActivityEvent{
			{ID: "l1", AgentID: "looper", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-15 * time.Second)},
			{ID: "l2", AgentID: "looper", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-10 * time.Second)},
			{ID: "l3", AgentID: "looper", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now.Add(-5 * time.Second)},
		},
	)

	select {
	case c := <-calledCh:
		if c.agent.ID != "looper" || !strings.Contains(strings.ToLower(c.reason), "loop") {
			t.Fatalf("unexpected loop auto-stop call: %+v", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for AutoStopOnLoop callback")
	}

	// Re-trigger within 60s cooldown -> must NOT fire again.
	st.RecordEvent(model.ActivityEvent{
		ID: "l4", AgentID: "looper", Type: "command", Tool: "Bash", Summary: "go test ./...", Timestamp: now,
	})
	select {
	case extra := <-calledCh:
		t.Fatalf("expected 60s cooldown to suppress duplicate auto-stop, got %+v", extra)
	case <-time.After(150 * time.Millisecond):
	}

	// 2. AutoStopOnBudget enabled -> agent_budget triggers for active over-budget agent (not idle).
	st.SetGuardrails(model.GuardrailConfig{
		AgentBudgetUSD:   1.0,
		LoopThreshold:    4,
		AutoStopOnBudget: true,
	})

	st.RecordBatch([]model.Agent{
		{
			ID:             "spender",
			Name:           "Claude Spender",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Model:          "claude-opus-4-6",
			Tokens:         model.TokenUsage{Input: 100_000, Output: 20_000}, // $3.00 >= $1.00
			Source:         "transcript",
			LastActivityAt: now,
		},
		{
			ID:             "idle-spender",
			Name:           "Idle Spender",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			Model:          "claude-opus-4-6",
			Tokens:         model.TokenUsage{Input: 100_000, Output: 20_000},
			Source:         "transcript",
			LastActivityAt: now,
		},
	}, nil)

	select {
	case c := <-calledCh:
		if c.agent.ID != "spender" || !strings.Contains(strings.ToLower(c.reason), "budget") {
			t.Fatalf("unexpected budget auto-stop call: %+v", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for AutoStopOnBudget callback")
	}

	// Ensure idle-spender was NOT triggered.
	select {
	case extra := <-calledCh:
		t.Fatalf("did not expect auto-stop for idle agent, got %+v", extra)
	case <-time.After(150 * time.Millisecond):
	}

	// 3. Fleet budget exceeded triggers active agents not already in cooldown.
	st.SetGuardrails(model.GuardrailConfig{
		FleetBudgetUSD:   2.0,
		LoopThreshold:    4,
		AutoStopOnBudget: true,
	})
	st.RecordBatch([]model.Agent{
		{
			ID:             "fleet-active",
			Name:           "Active Peer",
			Kind:           model.KindCodex,
			State:          model.StateReading,
			Model:          "gpt-5-codex",
			Tokens:         model.TokenUsage{Input: 10_000, Output: 1_000},
			Source:         "transcript",
			LastActivityAt: now,
		},
	}, nil)

	select {
	case c := <-calledCh:
		if c.agent.ID != "fleet-active" || !strings.Contains(strings.ToLower(c.reason), "fleet budget") {
			t.Fatalf("unexpected fleet budget auto-stop call: %+v", c)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for fleet budget auto-stop callback")
	}

	mu.Lock()
	totalCalls := len(calls)
	mu.Unlock()
	if totalCalls != 3 {
		t.Fatalf("expected exactly 3 auto-stop invocations, got %d", totalCalls)
	}
}

func TestStorePendingApprovalsAndTranscriptPathPreservation(t *testing.T) {
	st := New()
	sub := st.Subscribe()
	defer st.Unsubscribe(sub)

	now := time.Now()
	approvals := []model.PendingApproval{
		{
			ID:        "apr-1",
			AgentID:   "claude-1234",
			AgentName: "Claude Code · app",
			Tool:      "Bash",
			Summary:   "rm -rf ./dist",
			Detail:    "Clean build output directory",
			CreatedAt: now,
			ExpiresAt: now.Add(2 * time.Minute),
		},
	}

	st.SetPendingApprovals(approvals)
	// Mutating caller slice must not affect stored snapshot.
	approvals[0].Summary = "mutated"

	select {
	case snap := <-sub:
		if len(snap.PendingApprovals) != 1 || snap.PendingApprovals[0].ID != "apr-1" || snap.PendingApprovals[0].Summary != "rm -rf ./dist" {
			t.Fatalf("unexpected pending approvals in SSE snapshot: %+v", snap.PendingApprovals)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SetPendingApprovals broadcast")
	}

	// Clearing approvals broadcasts empty list.
	st.SetPendingApprovals(nil)
	if got := st.Snapshot().PendingApprovals; len(got) != 0 {
		t.Fatalf("expected 0 pending approvals after clear, got %+v", got)
	}

	// TranscriptPath must be preserved across upsert and hook-lead merge.
	sessID := "transcript-path-sess-1"
	st.RecordBatch([]model.Agent{
		{
			ID:             "claude-transcript",
			Name:           "Claude Code · repo",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			SessionID:      sessID,
			TranscriptPath: "/home/dev/.claude/projects/repo/sess.jsonl",
			Source:         "transcript",
			LastActivityAt: now.Add(-5 * time.Second),
		},
	}, nil)

	// Lighter update without TranscriptPath must preserve existing TranscriptPath.
	st.UpsertAgent(model.Agent{
		ID:             "claude-transcript",
		Kind:           model.KindClaude,
		State:          model.StateCoding,
		Source:         "hook",
		LastActivityAt: now,
	})
	ag, ok := st.GetAgent("claude-transcript")
	if !ok || ag.TranscriptPath != "/home/dev/.claude/projects/repo/sess.jsonl" {
		t.Fatalf("expected TranscriptPath preserved on upsert, got %+v", ag)
	}

	// Cross-ID hook lead merging into transcript lead must preserve TranscriptPath.
	st.RecordBatch([]model.Agent{
		{
			ID:             "hook-lead-tp",
			Kind:           model.KindClaude,
			State:          model.StateRunningCmd,
			SessionID:      sessID,
			Source:         "hook",
			LastActivityAt: now.Add(time.Second),
		},
	}, nil)
	snap := st.Snapshot()
	var found *model.Agent
	for i := range snap.Agents {
		if snap.Agents[i].ID == "claude-transcript" {
			found = &snap.Agents[i]
		}
	}
	if found == nil || found.TranscriptPath != "/home/dev/.claude/projects/repo/sess.jsonl" {
		t.Fatalf("expected TranscriptPath preserved after hook lead merge, got %+v", found)
	}
}

func TestSpendLedgerPersistenceAndMultiDayAggregation(t *testing.T) {
	dir := t.TempDir()
	ledgerPath := filepath.Join(dir, "spend_ledger.json")

	now := time.Now()
	today := dayStart(now)
	dToday := today.Format(ledgerDateLayout)
	d3Ago := today.AddDate(0, 0, -3).Format(ledgerDateLayout)
	d12Ago := today.AddDate(0, 0, -12).Format(ledgerDateLayout)
	d35Ago := today.AddDate(0, 0, -35).Format(ledgerDateLayout)

	// Seed historical ledger file spanning today, 3d ago, 12d ago, and expired 35d ago.
	seed := ledgerDiskState{
		Version: 1,
		Days: map[string]model.DailySpendPoint{
			d3Ago:  {Date: d3Ago, Tokens: 10_000, CacheRead: 2_000, CostUSD: 1.50, ErrorCount: 1, FilesEdited: 2},
			d12Ago: {Date: d12Ago, Tokens: 25_000, CacheRead: 5_000, CostUSD: 3.25, ErrorCount: 2, FilesEdited: 4},
			d35Ago: {Date: d35Ago, Tokens: 99_000, CacheRead: 9_000, CostUSD: 99.00, ErrorCount: 9, FilesEdited: 9},
		},
	}
	seedBytes, err := json.Marshal(seed)
	if err != nil {
		t.Fatalf("marshal seed failed: %v", err)
	}
	if err := os.WriteFile(ledgerPath, seedBytes, 0o644); err != nil {
		t.Fatalf("write seed failed: %v", err)
	}

	st := New()
	if err := st.SetLedgerFile(ledgerPath); err != nil {
		t.Fatalf("SetLedgerFile failed: %v", err)
	}

	// Verify 35d-old entry was pruned on load and 7d/30d sums match seed.
	d0 := st.SpendDigest()
	if math.Abs(d0.TodayUSD-0) > 1e-6 || math.Abs(d0.Last7dUSD-1.50) > 1e-6 || math.Abs(d0.Last30dUSD-4.75) > 1e-6 {
		t.Fatalf("unexpected seeded SpendDigest: %+v", d0)
	}
	if d0.Last7dTok != 10_000 || d0.Last30dTok != 35_000 {
		t.Fatalf("unexpected seeded token totals: %+v", d0)
	}
	// Days series starts from earliest retained day (12d ago) through today => 13 continuous days.
	if len(d0.Days) != 13 || d0.Days[0].Date != d12Ago || d0.Days[len(d0.Days)-1].Date != dToday {
		t.Fatalf("unexpected Days range: len=%d first=%s last=%s", len(d0.Days), d0.Days[0].Date, d0.Days[len(d0.Days)-1].Date)
	}

	// Record real agent + demo agent; demo agent and demo error must be excluded from spend!
	exit1 := 1
	st.RecordBatch(
		[]model.Agent{
			{
				ID:             "real-claude",
				Name:           "Claude Real",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-sonnet-4-6",
				Tokens:         model.TokenUsage{Input: 100_000, Output: 20_000, CacheRead: 50_000}, // cost = 0.30 + 0.30 + 0.015 = 0.615
				TouchedFiles:   []string{"/repo/a.go", "/repo/b.go"},
				Source:         "transcript",
				LastActivityAt: now,
			},
			{
				ID:             "demo-agent",
				Name:           "Demo Claude",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-opus-4-6",
				Tokens:         model.TokenUsage{Input: 500_000, Output: 100_000},
				TouchedFiles:   []string{"/repo/demo.go"},
				Source:         "demo",
				Demo:           true,
				LastActivityAt: now,
			},
		},
		[]model.ActivityEvent{
			{ID: "real-err-1", AgentID: "real-claude", Type: "error", Summary: "build failed", ExitCode: &exit1, Source: "transcript", Timestamp: now},
			{ID: "demo-err-1", AgentID: "demo-agent", Type: "error", Summary: "demo error", ExitCode: &exit1, Source: "demo", Timestamp: now},
		},
	)

	// Re-recording the exact same counters must NOT double-count!
	st.RecordBatch([]model.Agent{
		{
			ID:             "real-claude",
			Name:           "Claude Real",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Model:          "claude-sonnet-4-6",
			Tokens:         model.TokenUsage{Input: 100_000, Output: 20_000, CacheRead: 50_000},
			TouchedFiles:   []string{"/repo/a.go", "/repo/b.go"},
			Source:         "transcript",
			LastActivityAt: now.Add(time.Second),
		},
	}, nil)

	// Incremental update adds only the delta!
	st.RecordBatch([]model.Agent{
		{
			ID:             "real-claude",
			Name:           "Claude Real",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			Model:          "claude-sonnet-4-6",
			Tokens:         model.TokenUsage{Input: 200_000, Output: 20_000, CacheRead: 50_000}, // +100k input => +$0.30, total $0.915
			TouchedFiles:   []string{"/repo/a.go", "/repo/b.go", "/repo/c.go"},
			Source:         "transcript",
			LastActivityAt: now.Add(2 * time.Second),
		},
	}, nil)

	// Flush pending debounced update before reloading into a fresh Store.
	if err := st.ledger.Flush(); err != nil {
		t.Fatalf("ledger Flush failed: %v", err)
	}

	d1 := st.SpendDigest()
	if math.Abs(d1.TodayUSD-0.915) > 1e-6 {
		t.Fatalf("expected TodayUSD 0.915, got %v", d1.TodayUSD)
	}
	if d1.TodayTok != 220_000 {
		t.Fatalf("expected TodayTok 220000, got %d", d1.TodayTok)
	}
	if math.Abs(d1.Last7dUSD-(1.50+0.915)) > 1e-6 {
		t.Fatalf("expected Last7dUSD 2.415, got %v", d1.Last7dUSD)
	}
	if math.Abs(d1.Last30dUSD-(4.75+0.915)) > 1e-6 {
		t.Fatalf("expected Last30dUSD 5.665, got %v", d1.Last30dUSD)
	}
	todayPt := d1.Days[len(d1.Days)-1]
	if todayPt.Date != dToday || todayPt.CacheRead != 50_000 || todayPt.ErrorCount != 1 || todayPt.FilesEdited != 3 {
		t.Fatalf("unexpected today DailySpendPoint: %+v", todayPt)
	}

	// Reload persisted ledger into a brand-new Store and verify persistence + watermark dedup.
	st2 := New()
	if err := st2.SetLedgerFile(ledgerPath); err != nil {
		t.Fatalf("reload SetLedgerFile failed: %v", err)
	}
	d2 := st2.SpendDigest()
	if math.Abs(d2.TodayUSD-0.915) > 1e-6 || d2.TodayTok != 220_000 || math.Abs(d2.Last30dUSD-5.665) > 1e-6 {
		t.Fatalf("unexpected reloaded SpendDigest: %+v", d2)
	}

	// Re-observing the same agent after restart must NOT double-count thanks to persisted watermarks.
	st2.RecordBatch([]model.Agent{
		{
			ID:             "real-claude",
			Name:           "Claude Real",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			Model:          "claude-sonnet-4-6",
			Tokens:         model.TokenUsage{Input: 200_000, Output: 20_000, CacheRead: 50_000},
			TouchedFiles:   []string{"/repo/a.go", "/repo/b.go", "/repo/c.go"},
			Source:         "transcript",
			LastActivityAt: now.Add(3 * time.Second),
		},
	}, nil)
	if d3 := st2.SpendDigest(); math.Abs(d3.TodayUSD-0.915) > 1e-6 || d3.TodayTok != 220_000 {
		t.Fatalf("re-observing after reload double-counted spend: %+v", d3)
	}

	// Empty ledger still emits at least 7 zeroed days for clean charting.
	emptyStore := New()
	ed := emptyStore.SpendDigest()
	if len(ed.Days) != 7 || ed.Days[len(ed.Days)-1].Date != dToday {
		t.Fatalf("expected 7 zeroed days on empty ledger, got len=%d days=%+v", len(ed.Days), ed.Days)
	}
}

func TestStoreSwarmIntelligenceHotspotsOverlapsAndInsights(t *testing.T) {
	st := New()
	now := time.Now()
	exit1 := 1
	exit0 := 0

	st.RecordBatch(
		[]model.Agent{
			{
				ID:             "ag-1",
				Name:           "Claude · core",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-sonnet-4-6",
				Workspace:      "/home/dev/projects/core-app",
				CurrentFile:    "/repo/internal/auth/login.go",
				TouchedFiles:   []string{"/repo/internal/auth/login.go", "/repo/internal/store/store.go", "main.go", "/rootfile.go"},
				Tokens:         model.TokenUsage{Input: 150_000, Output: 10_000, CacheRead: 10_000}, // 160k/200k = 80% (>=75% high_context); cache 10k/160k = 6.25% (<25% low_cache)
				Source:         "transcript",
				LastActivityAt: now,
			},
			{
				ID:             "ag-2",
				Name:           "Codex · core",
				Kind:           model.KindCodex,
				State:          model.StateReading,
				Model:          "gpt-5-codex",
				Project:        "core-app",
				CurrentFile:    "/repo/internal/auth/token.go",
				TouchedFiles:   []string{"/repo/internal/store/store.go", "other.go", "/otherroot.go"},
				Tokens:         model.TokenUsage{Input: 60_000, Output: 10_000, CacheRead: 180_000}, // 70k/400k = 17.5% ok; cache 75% ok
				Source:         "transcript",
				LastActivityAt: now,
			},
			{
				ID:             "ag-idle-heavy",
				Name:           "Idle Heavy",
				Kind:           model.KindClaude,
				State:          model.StateIdle,
				Model:          "claude-sonnet-4-6",
				Workspace:      "/home/dev/projects/core-app",
				CurrentFile:    "/repo/internal/idleonly/a.go",
				TouchedFiles:   []string{"/repo/internal/auth/idle_touch.go"},
				Tokens:         model.TokenUsage{Input: 180_000, Output: 10_000, CacheRead: 200_000}, // idle -> no high_context; cache >50% -> no low_cache
				Source:         "transcript",
				LastActivityAt: now,
			},
			{
				ID:             "ag-low-tok",
				Name:           "Small Session",
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-sonnet-4-6",
				CurrentFile:    "/repo/internal/solo/only.go",
				Tokens:         model.TokenUsage{Input: 10_000, Output: 1_000, CacheRead: 0}, // <40k input -> no low_cache
				Source:         "transcript",
				LastActivityAt: now,
			},
			{
				ID:             "ag-archived",
				Name:           "Archived Sub",
				Kind:           model.KindClaude,
				State:          model.StateIdle,
				IsSubagent:     true,
				ParentID:       "ag-1",
				Archived:       true,
				CurrentFile:    "/repo/internal/archived/ghost.go",
				Tokens:         model.TokenUsage{Input: 90_000, Output: 5_000, CacheRead: 0},
				Source:         "transcript",
				LastActivityAt: now.Add(-10 * time.Minute),
			},
		},
		[]model.ActivityEvent{
			// File event touches to boost TouchCount on login.go
			{ID: "fe-1", AgentID: "ag-1", Type: "file_edit", FilePath: "/repo/internal/auth/login.go", Timestamp: now.Add(-5 * time.Second)},
			{ID: "fe-2", AgentID: "ag-1", Type: "file_edit", FilePath: "/repo/internal/auth/login.go", Timestamp: now.Add(-4 * time.Second)},
			{ID: "fe-3", AgentID: "ag-1", Type: "file_edit", FilePath: "/repo/internal/auth/login.go", Timestamp: now.Add(-3 * time.Second)},
			// 3 error events for ag-2 -> retry_loop
			{ID: "err-1", AgentID: "ag-2", Type: "error", Summary: "test failed 1", Timestamp: now.Add(-30 * time.Second)},
			{ID: "err-2", AgentID: "ag-2", Type: "command", Summary: "exit 1", ExitCode: &exit1, Timestamp: now.Add(-20 * time.Second)},
			{ID: "err-3", AgentID: "ag-2", Type: "error", Summary: "test failed 3", Timestamp: now.Add(-10 * time.Second)},
			// Non-error event with exit 0 must NOT count as error
			{ID: "ok-1", AgentID: "ag-low-tok", Type: "command", Summary: "ok", ExitCode: &exit0, Timestamp: now.Add(-10 * time.Second)},
			// Only 2 error events for ag-low-tok -> must NOT trigger retry_loop
			{ID: "e-low-1", AgentID: "ag-low-tok", Type: "error", Summary: "oops 1", Timestamp: now.Add(-9 * time.Second)},
			{ID: "e-low-2", AgentID: "ag-low-tok", Type: "error", Summary: "oops 2", Timestamp: now.Add(-8 * time.Second)},
		},
	)

	snap := st.Snapshot()
	an := snap.Analytics

	// 1. Verify FileHotspots
	if len(an.FileHotspots) == 0 {
		t.Fatal("expected FileHotspots to be populated")
	}
	// First hotspot must be /repo/internal/store/store.go (HasConflict=true because 2 active agents touched it)
	top := an.FileHotspots[0]
	if top.FilePath != "/repo/internal/store/store.go" || !top.HasConflict || len(top.AgentIDs) != 2 || top.PackageDir != "/repo/internal/store" || top.Repo != "core-app" {
		t.Fatalf("unexpected top hotspot: %+v", top)
	}
	if top.TouchCount != 2 {
		t.Fatalf("expected TouchCount=2 for store.go (2 agent mentions, 0 events), got %d", top.TouchCount)
	}

	hotspotByPath := make(map[string]model.FileHotspot, len(an.FileHotspots))
	for _, h := range an.FileHotspots {
		hotspotByPath[h.FilePath] = h
	}
	// Archived subagent's file must not appear
	if _, ok := hotspotByPath["/repo/internal/archived/ghost.go"]; ok {
		t.Fatalf("archived subagent file should not appear in FileHotspots")
	}
	// login.go was in both CurrentFile and TouchedFiles of ag-1 (deduped to 1 mention) + 3 events = TouchCount 4
	loginHS, ok := hotspotByPath["/repo/internal/auth/login.go"]
	if !ok || loginHS.TouchCount != 4 || len(loginHS.AgentIDs) != 1 || loginHS.HasConflict {
		t.Fatalf("unexpected login.go hotspot: %+v", loginHS)
	}

	// 2. Verify PackageOverlaps
	// Should have /repo/internal/store (HasConflict=true, sorted first) and /repo/internal/auth (2 active agents editing different files, HasConflict=false).
	// Root "." (main.go/other.go) and "/" (/rootfile.go, /otherroot.go) must be skipped!
	if len(an.PackageOverlaps) != 2 {
		t.Fatalf("expected 2 PackageOverlaps (/repo/internal/store and /repo/internal/auth), got %d: %+v", len(an.PackageOverlaps), an.PackageOverlaps)
	}
	if an.PackageOverlaps[0].PackageDir != "/repo/internal/store" || !an.PackageOverlaps[0].HasConflict {
		t.Fatalf("expected conflicting /repo/internal/store overlap first, got %+v", an.PackageOverlaps[0])
	}
	authOv := an.PackageOverlaps[1]
	if authOv.PackageDir != "/repo/internal/auth" || authOv.HasConflict || len(authOv.AgentIDs) != 2 || len(authOv.Files) != 2 {
		t.Fatalf("expected non-conflicting /repo/internal/auth overlap with 2 agents & 2 files (excluding idle agent), got %+v", authOv)
	}
	if authOv.Files[0] != "/repo/internal/auth/login.go" || authOv.Files[1] != "/repo/internal/auth/token.go" {
		t.Fatalf("unexpected files in /repo/internal/auth overlap: %+v", authOv.Files)
	}

	// 3. Verify all 4 EfficiencyInsight categories
	byKind := make(map[string][]model.EfficiencyInsight)
	for _, ins := range an.Insights {
		byKind[ins.Kind] = append(byKind[ins.Kind], ins)
	}

	// low_cache: only ag-1
	if list := byKind["low_cache"]; len(list) != 1 || list[0].AgentID != "ag-1" || list[0].Title != "Low prompt cache hit" || !strings.Contains(list[0].Detail, "cache hit") {
		t.Fatalf("unexpected low_cache insights: %+v", list)
	}
	// high_context: only ag-1 (ag-idle-heavy is idle so excluded)
	if list := byKind["high_context"]; len(list) != 1 || list[0].AgentID != "ag-1" || list[0].Title != "Context window pressure" || !strings.Contains(list[0].Detail, "80%") {
		t.Fatalf("unexpected high_context insights: %+v", list)
	}
	// retry_loop: only ag-2 (ag-low-tok only had 2 errors)
	if list := byKind["retry_loop"]; len(list) != 1 || list[0].AgentID != "ag-2" || list[0].Title != "Repeated command/tool failures" || !strings.Contains(list[0].Detail, "3 recent errors") {
		t.Fatalf("unexpected retry_loop insights: %+v", list)
	}
	// pkg_overlap: both /repo/internal/store and /repo/internal/auth
	if list := byKind["pkg_overlap"]; len(list) != 2 || list[0].Title != "Shared package activity" {
		t.Fatalf("unexpected pkg_overlap insights: %+v", list)
	}

	// Verify strict severity ordering: warning before info
	seenInfo := false
	for _, ins := range an.Insights {
		if ins.Severity == "info" {
			seenInfo = true
		} else if ins.Severity == "warning" && seenInfo {
			t.Fatalf("insights not sorted with warning before info: %+v", an.Insights)
		}
	}
}

func TestStoreSwarmIntelligenceCaps(t *testing.T) {
	st := New()
	now := time.Now()

	// Create 20 packages with 2 active agents each (40 files total) and 15 low-cache/high-context agents to test caps (32 hotspots, 16 overlaps, 12 insights).
	var agents []model.Agent
	for i := 0; i < 20; i++ {
		pkg := fmt.Sprintf("/repo/pkg%02d", i)
		agents = append(agents,
			model.Agent{
				ID:             fmt.Sprintf("a-%02d", i),
				Name:           fmt.Sprintf("Agent A%02d", i),
				Kind:           model.KindClaude,
				State:          model.StateCoding,
				Model:          "claude-sonnet-4-6",
				Workspace:      "/repo",
				CurrentFile:    filepath.Join(pkg, "one.go"),
				Tokens:         model.TokenUsage{Input: 160_000, Output: 10_000, CacheRead: 0},
				Source:         "transcript",
				LastActivityAt: now,
			},
			model.Agent{
				ID:             fmt.Sprintf("b-%02d", i),
				Name:           fmt.Sprintf("Agent B%02d", i),
				Kind:           model.KindCodex,
				State:          model.StateCoding,
				Model:          "gpt-5-codex",
				Workspace:      "/repo",
				CurrentFile:    filepath.Join(pkg, "two.go"),
				Tokens:         model.TokenUsage{Input: 50_000, Output: 1_000, CacheRead: 0},
				Source:         "transcript",
				LastActivityAt: now,
			},
		)
	}
	st.RecordBatch(agents, nil)

	an := st.Snapshot().Analytics
	if len(an.FileHotspots) != 32 {
		t.Fatalf("expected FileHotspots capped at 32, got %d", len(an.FileHotspots))
	}
	if len(an.PackageOverlaps) != 16 {
		t.Fatalf("expected PackageOverlaps capped at 16, got %d", len(an.PackageOverlaps))
	}
	if len(an.Insights) != 12 {
		t.Fatalf("expected Insights capped at 12, got %d", len(an.Insights))
	}
}
