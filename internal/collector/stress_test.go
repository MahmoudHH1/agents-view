package collector_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/MahmoudHH1/agents-view/internal/collector"
	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

func TestTailTranscriptLargeFilePerformance(t *testing.T) {
	const (
		minFileBytes        = 25 * 1024 * 1024 // 25 MiB
		wantLimit           = 40
		maxAllowedDuration  = 150 * time.Millisecond
		maxContentCharLimit = 900
	)

	dir := t.TempDir()
	path := filepath.Join(dir, "claude-large-25mb.jsonl")

	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create temp transcript: %v", err)
	}
	w := bufio.NewWriterSize(f, 256*1024)

	// Build a ~4 KiB base Claude Code JSONL record to quickly cross 25 MiB (thousands of records).
	bulkPayload := strings.Repeat("analyzing distributed consensus state transitions and lock-free ring buffers; ", 54)
	bulkLine := fmt.Sprintf(
		`{"type":"assistant","timestamp":"2026-12-30T18:00:00Z","message":{"role":"assistant","content":[{"type":"text","text":"%s"}]}}`+"\n",
		bulkPayload,
	)

	var written int64
	for written < minFileBytes {
		n, writeErr := w.WriteString(bulkLine)
		if writeErr != nil {
			_ = f.Close()
			t.Fatalf("write bulk JSONL line: %v", writeErr)
		}
		written += int64(n)
	}

	// Inject malformed / corrupted lines inside the tail window before the final valid records.
	corruptLines := []string{
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"truncated mid-line`,
		`not-valid-json-at-all ::: <<<corrupt>>>`,
		`   `,
		`{"type":"unknown","unexpected":12345}`,
		`{"type":"user","timestamp":"bad-ts","message":null}`,
	}
	for _, line := range corruptLines {
		if _, err := w.WriteString(line + "\n"); err != nil {
			_ = f.Close()
			t.Fatalf("write corrupt line: %v", err)
		}
	}

	// Write 55 well-formed Claude Code tail records (more than limit=40) covering all block types
	// plus oversized payloads (> 2,500 chars) to verify clean truncation.
	oversizedPrefix := "OVERSIZED_PAYLOAD_MARKER_"
	oversizedBody := oversizedPrefix + strings.Repeat("A", 2600)
	baseTime := time.Date(2026, 12, 30, 19, 0, 0, 0, time.UTC)

	for i := 0; i < 55; i++ {
		ts := baseTime.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
		var rec string
		switch i % 5 {
		case 0:
			rec = fmt.Sprintf(
				`{"type":"user","timestamp":"%s","message":{"role":"user","content":"Step %02d: verify stress suite edge cases"}}`,
				ts, i,
			)
		case 1:
			rec = fmt.Sprintf(
				`{"type":"assistant","timestamp":"%s","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Reasoning pass %02d: %s"}]}}`,
				ts, i, oversizedBody,
			)
		case 2:
			rec = fmt.Sprintf(
				`{"type":"assistant","timestamp":"%s","message":{"role":"assistant","content":[{"type":"tool_use","name":"Edit","input":{"file_path":"/workspace/agents-view/internal/collector/stress_test.go","description":"patch %02d"}}]}}`,
				ts, i,
			)
		case 3:
			rec = fmt.Sprintf(
				`{"type":"user","timestamp":"%s","message":{"role":"user","content":[{"type":"tool_result","content":"%s_%02d"}]}}`,
				ts, oversizedBody, i,
			)
		case 4:
			rec = fmt.Sprintf(
				`{"type":"assistant","timestamp":"%s","message":{"role":"assistant","content":[{"type":"text","text":"TAIL_OK_%02d: completed verification pass"}]}}`,
				ts, i,
			)
		}
		if _, err := w.WriteString(rec + "\n"); err != nil {
			_ = f.Close()
			t.Fatalf("write tail record %d: %v", i, err)
		}
		// Intersperse occasional malformed JSON between valid tail records.
		if i%11 == 0 {
			if _, err := w.WriteString(`{"type":"assistant","message":{"role":"assistant","content":[{BROKEN` + "\n"); err != nil {
				_ = f.Close()
				t.Fatalf("write interspersed malformed line: %v", err)
			}
		}
	}

	// Write a distinct final valid marker followed by malformed trailing/partial lines (no trailing newline).
	finalMarker := "FINAL_TAIL_MARKER_25MB_OK"
	finalLine := fmt.Sprintf(
		`{"type":"assistant","timestamp":"%s","message":{"role":"assistant","content":[{"type":"text","text":"%s"}]}}`+"\n",
		baseTime.Add(2*time.Minute).Format(time.RFC3339),
		finalMarker,
	)
	if _, err := w.WriteString(finalLine); err != nil {
		_ = f.Close()
		t.Fatalf("write final marker: %v", err)
	}
	if _, err := w.WriteString(`{"type":"assistant","timestamp":"2026-12-30T19:05:00Z","message":{"role":"assistant","content":[{"type":"text","text":"partial trailing write without closing`); err != nil {
		_ = f.Close()
		t.Fatalf("write partial trailing line: %v", err)
	}

	if err := w.Flush(); err != nil {
		_ = f.Close()
		t.Fatalf("flush transcript: %v", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		t.Fatalf("stat transcript: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close transcript: %v", err)
	}
	if info.Size() < minFileBytes {
		t.Fatalf("expected >= %d bytes, got %d", minFileBytes, info.Size())
	}

	start := time.Now()
	entries, err := collector.TailTranscript(path, model.KindClaude, wantLimit)
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("TailTranscript returned error: %v", err)
	}
	t.Logf("TailTranscript on %.2f MiB JSONL completed in %v (%d entries)", float64(info.Size())/(1024*1024), elapsed, len(entries))

	if elapsed >= maxAllowedDuration {
		t.Fatalf("TailTranscript took %v, want < %v", elapsed, maxAllowedDuration)
	}
	if len(entries) != wantLimit {
		t.Fatalf("got %d tail entries, want exactly %d", len(entries), wantLimit)
	}

	validRoles := map[string]bool{
		"user":      true,
		"assistant": true,
		"thinking":  true,
		"tool":      true,
		"output":    true,
		"error":     true,
	}

	truncatedCount := 0
	for i, e := range entries {
		if !validRoles[e.Role] {
			t.Fatalf("entry[%d] has invalid role %q: %+v", i, e.Role, e)
		}
		if strings.TrimSpace(e.Content) == "" {
			t.Fatalf("entry[%d] has empty content: %+v", i, e)
		}
		if !utf8.ValidString(e.Content) {
			t.Fatalf("entry[%d] contains invalid UTF-8", i)
		}
		runes := utf8.RuneCountInString(e.Content)
		if runes > maxContentCharLimit {
			t.Fatalf("entry[%d] content length %d exceeds max %d", i, runes, maxContentCharLimit)
		}
		if strings.Contains(e.Content, oversizedPrefix) {
			if !strings.HasSuffix(e.Content, "…") {
				t.Fatalf("entry[%d] oversized payload was not cleanly truncated with ellipsis: %q", i, e.Content[len(e.Content)-20:])
			}
			truncatedCount++
		}
	}

	if truncatedCount == 0 {
		t.Fatal("expected at least one oversized payload entry to be verified as cleanly truncated")
	}
	if last := entries[len(entries)-1]; last.Content != finalMarker || last.Role != "assistant" {
		t.Fatalf("unexpected final tail entry: got role=%q content=%q, want role=%q content=%q", last.Role, last.Content, "assistant", finalMarker)
	}
}

func TestStore100ParallelAgentsConcurrencyAndThroughput(t *testing.T) {
	const (
		totalAgents          = 100
		leadCount            = 12
		subagentCount        = 88
		numWorkers           = 10
		roundsPerWorker      = 6
		maxHistoryRingFrames = 360
		maxSnapshotLatency   = 50 * time.Millisecond
	)

	st := store.New()

	// Attach a live subscriber to exercise broadcast snapshot caching and channel coalescing under -race.
	subCh := st.Subscribe()
	subDone := make(chan struct{})
	go func() {
		defer close(subDone)
		for range subCh {
		}
	}()

	type agentSpec struct {
		id         string
		name       string
		kind       model.AgentKind
		modelName  string
		workspace  string
		project    string
		sessionID  string
		isSubagent bool
		parentID   string
		parentName string
		role       string
	}

	kinds := []model.AgentKind{model.KindClaude, model.KindCodex, model.KindAntigravity, model.KindGemini}
	models := []string{"claude-sonnet-4-6", "gpt-5-codex", "gemini-2.5-pro", "claude-haiku-4-5"}
	roles := []string{"Test Runner", "Lint Guard", "Type Checker", "Perf Profiler", "Diff Reviewer", "Security Auditor"}

	specs := make([]agentSpec, 0, totalAgents)
	for i := 0; i < leadCount; i++ {
		kind := kinds[i%len(kinds)]
		proj := fmt.Sprintf("svc-%02d", i+1)
		specs = append(specs, agentSpec{
			id:        fmt.Sprintf("lead-%02d", i+1),
			name:      fmt.Sprintf("%s · %s", model.DisplayNameForKind(kind), proj),
			kind:      kind,
			modelName: models[i%len(models)],
			workspace: "/workspace/" + proj,
			project:   proj,
			sessionID: fmt.Sprintf("sess-lead-%02d", i+1),
		})
	}
	for s := 0; s < subagentCount; s++ {
		parent := specs[s%leadCount]
		role := fmt.Sprintf("%s %d", roles[s%len(roles)], (s/len(roles))+1)
		specs = append(specs, agentSpec{
			id:         fmt.Sprintf("sub-%02d", s+1),
			name:       fmt.Sprintf("%s · %s", role, parent.project),
			kind:       parent.kind,
			modelName:  "claude-haiku-4-5",
			workspace:  parent.workspace,
			project:    parent.project,
			isSubagent: true,
			parentID:   parent.id,
			parentName: parent.name,
			role:       role,
		})
	}

	var (
		wg         sync.WaitGroup
		errMu      sync.Mutex
		workerErrs []string
	)
	recordErr := func(format string, args ...interface{}) {
		errMu.Lock()
		workerErrs = append(workerErrs, fmt.Sprintf(format, args...))
		errMu.Unlock()
	}

	agentsPerWorker := totalAgents / numWorkers
	for w := 0; w < numWorkers; w++ {
		w := w
		sliceStart := w * agentsPerWorker
		sliceEnd := sliceStart + agentsPerWorker
		workerSpecs := specs[sliceStart:sliceEnd]

		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := 0; r < roundsPerWorker; r++ {
				now := time.Now()
				batchAgents := make([]model.Agent, 0, len(workerSpecs)/2)
				batchEvents := make([]model.ActivityEvent, 0, len(workerSpecs)/2)

				for idx, sp := range workerSpecs {
					filePath := fmt.Sprintf("%s/pkg/mod_%02d.go", sp.workspace, (idx+r)%10)
					if (idx+r)%2 == 0 {
						// Fire IngestHook concurrently for leads and subagents.
						hook := model.HookEvent{
							AgentID:       sp.id,
							AgentName:     sp.name,
							AgentKind:     sp.kind,
							State:         model.StateCoding,
							Model:         sp.modelName,
							Workspace:     sp.workspace,
							Project:       sp.project,
							HookEventName: "PostToolUse",
							ToolName:      "Edit",
							ToolInput:     map[string]interface{}{"file_path": filePath},
							Tokens: &model.TokenUsage{
								Input:     int64(10000 + r*1200 + idx*100),
								Output:    int64(2500 + r*350 + idx*25),
								CacheRead: int64(6000 + r*800),
							},
							DurationMs: int64(25 + (idx+r)*3),
							IsSubagent: sp.isSubagent,
							ParentID:   sp.parentID,
							ParentName: sp.parentName,
							Role:       sp.role,
						}
						if !sp.isSubagent {
							hook.SessionID = sp.sessionID
						}
						st.IngestHook(hook)
					} else {
						// Accumulate transcript/batch update for RecordBatch.
						ag := model.Agent{
							ID:             sp.id,
							Name:           sp.name,
							Kind:           sp.kind,
							State:          model.StateRunningCmd,
							Model:          sp.modelName,
							Workspace:      sp.workspace,
							Project:        sp.project,
							CurrentAction:  fmt.Sprintf("go test ./pkg/mod_%02d", (idx+r)%10),
							CurrentTool:    "Bash",
							CurrentFile:    filePath,
							Tokens:         model.TokenUsage{Input: int64(11000 + r*1300), Output: int64(2800 + r*400), CacheRead: int64(7000 + r*900)},
							ToolCounts:     map[string]int{"Bash": r + 1, "Read": r + 2},
							TouchedFiles:   []string{filePath},
							Source:         "transcript",
							SessionID:      sp.sessionID,
							IsSubagent:     sp.isSubagent,
							ParentID:       sp.parentID,
							ParentName:     sp.parentName,
							Role:           sp.role,
							StartedAt:      now.Add(-5 * time.Minute),
							LastActivityAt: now,
						}
						ev := model.ActivityEvent{
							ID:         fmt.Sprintf("batch-w%d-r%d-%s", w, r, sp.id),
							AgentID:    sp.id,
							AgentName:  sp.name,
							AgentKind:  sp.kind,
							Timestamp:  now,
							Type:       "command",
							Tool:       "Bash",
							Summary:    ag.CurrentAction,
							FilePath:   filePath,
							DurationMs: int64(40 + r*5),
							Source:     "transcript",
						}
						batchAgents = append(batchAgents, ag)
						batchEvents = append(batchEvents, ev)
					}
				}

				if len(batchAgents) > 0 {
					st.RecordBatch(batchAgents, batchEvents)
				}

				// Concurrent SnapshotJSON + HistorySummaries reads under heavy write load.
				raw := st.SnapshotJSON()
				if len(raw) == 0 || !json.Valid(raw) {
					recordErr("worker %d round %d: SnapshotJSON returned invalid JSON (%d bytes)", w, r, len(raw))
				}
				summaries := st.HistorySummaries()
				if len(summaries) > maxHistoryRingFrames {
					recordErr("worker %d round %d: history ring exceeded bound: %d > %d", w, r, len(summaries), maxHistoryRingFrames)
				}
			}
		}()
	}

	wg.Wait()
	st.Unsubscribe(subCh)
	<-subDone

	if len(workerErrs) > 0 {
		t.Fatalf("concurrent worker errors (%d): %s", len(workerErrs), strings.Join(workerErrs, "; "))
	}

	// Verify exact 100-agent counts (12 Leads + 88 Subagents) and bounded buffers.
	snap := st.Snapshot()
	if snap.Stats.TotalAgents != totalAgents {
		t.Fatalf("Stats.TotalAgents = %d, want %d", snap.Stats.TotalAgents, totalAgents)
	}
	if len(snap.Agents) != totalAgents {
		t.Fatalf("len(snap.Agents) = %d, want %d", len(snap.Agents), totalAgents)
	}
	if snap.Stats.LeadAgents != leadCount {
		t.Fatalf("Stats.LeadAgents = %d, want %d", snap.Stats.LeadAgents, leadCount)
	}
	if snap.Stats.Subagents != subagentCount {
		t.Fatalf("Stats.Subagents = %d, want %d", snap.Stats.Subagents, subagentCount)
	}
	if len(snap.Events) > 250 {
		t.Fatalf("events history exceeded 250 cap: got %d", len(snap.Events))
	}

	summaries := st.HistorySummaries()
	if len(summaries) == 0 {
		t.Fatal("expected at least 1 recorded history summary frame")
	}
	if len(summaries) > maxHistoryRingFrames {
		t.Fatalf("history ring buffer exceeded max frames: got %d, max %d", len(summaries), maxHistoryRingFrames)
	}

	// Measure both uncached (post-mutation) and cached SnapshotJSON latency at full 100-agent scale.
	var maxUncached, maxCached time.Duration
	var lastJSON []byte
	for i := 0; i < 10; i++ {
		// Invalidate snapshot cache with a realistic hook update on a lead agent.
		st.IngestHook(model.HookEvent{
			AgentID:       "lead-01",
			AgentName:     specs[0].name,
			AgentKind:     specs[0].kind,
			State:         model.StateCoding,
			Workspace:     specs[0].workspace,
			Project:       specs[0].project,
			SessionID:     specs[0].sessionID,
			HookEventName: "PostToolUse",
			ToolName:      "Edit",
			ToolInput:     map[string]interface{}{"file_path": fmt.Sprintf("%s/pkg/latency_%d.go", specs[0].workspace, i)},
		})

		t0 := time.Now()
		lastJSON = st.SnapshotJSON()
		uncached := time.Since(t0)
		if uncached > maxUncached {
			maxUncached = uncached
		}
		if uncached >= maxSnapshotLatency {
			t.Fatalf("uncached 100-agent SnapshotJSON[%d] took %v, want < %v", i, uncached, maxSnapshotLatency)
		}

		t1 := time.Now()
		cachedBytes := st.SnapshotJSON()
		cached := time.Since(t1)
		if cached > maxCached {
			maxCached = cached
		}
		if cached >= maxSnapshotLatency || len(cachedBytes) == 0 {
			t.Fatalf("cached 100-agent SnapshotJSON[%d] took %v (%d bytes), want < %v", i, cached, len(cachedBytes), maxSnapshotLatency)
		}
	}

	var decoded model.FleetSnapshot
	if err := json.Unmarshal(lastJSON, &decoded); err != nil {
		t.Fatalf("unmarshal 100-agent SnapshotJSON: %v", err)
	}
	if decoded.Stats.TotalAgents != totalAgents || decoded.Stats.LeadAgents != leadCount || decoded.Stats.Subagents != subagentCount {
		t.Fatalf("decoded JSON stats mismatch: total=%d leads=%d subs=%d",
			decoded.Stats.TotalAgents, decoded.Stats.LeadAgents, decoded.Stats.Subagents)
	}

	t.Logf("100-agent store stress OK: %d leads + %d subagents, %d history frame(s), SnapshotJSON max uncached=%v cached=%v (payload %.1f KiB)",
		decoded.Stats.LeadAgents, decoded.Stats.Subagents, len(summaries), maxUncached, maxCached, float64(len(lastJSON))/1024)
}

func TestDemoEngine100AgentSwarmLifecycle(t *testing.T) {
	st := store.New()
	engine := collector.NewDemoEngine(st)
	defer engine.Stop()

	// Seed one non-demo agent to verify DemoEngine teardown never deletes real live agents.
	realAgentID := "real-claude-anchor"
	st.UpsertAgent(model.Agent{
		ID:             realAgentID,
		Name:           "Claude Code · real-repo",
		Kind:           model.KindClaude,
		State:          model.StateCoding,
		Workspace:      "/workspace/real-repo",
		Project:        "real-repo",
		Source:         "transcript",
		StartedAt:      time.Now().Add(-2 * time.Minute),
		LastActivityAt: time.Now(),
		Demo:           false,
	})

	countDemoAgents := func(agents []model.Agent) (demoTotal, demoActive, demoIdle, demoError int, hasReal bool) {
		for _, a := range agents {
			if a.ID == realAgentID && !a.Demo {
				hasReal = true
				continue
			}
			if !a.Demo {
				continue
			}
			demoTotal++
			switch {
			case a.State == model.StateError:
				demoError++
			case model.IsActiveState(a.State):
				demoActive++
			default:
				demoIdle++
			}
		}
		return
	}

	// 1. Start 100-agent swarm.
	engine.StartWithScale(100)
	if !engine.Active() || engine.Scale() != 100 || !st.DemoMode() {
		t.Fatalf("expected active demo engine at scale 100, got active=%v scale=%d storeDemo=%v",
			engine.Active(), engine.Scale(), st.DemoMode())
	}

	snap100 := st.Snapshot()
	demoTotal, demoActive, demoIdle, demoError, hasReal := countDemoAgents(snap100.Agents)
	if snap100.Stats.TotalAgents < 100 || demoTotal != 100 {
		t.Fatalf("expected >= 100 total agents and 100 demo agents, got total=%d demo=%d", snap100.Stats.TotalAgents, demoTotal)
	}
	if !hasReal {
		t.Fatal("expected pre-existing non-demo agent to remain present during 100-agent demo swarm")
	}
	if len(snap100.Conflicts) == 0 || snap100.Stats.ConflictCount == 0 {
		t.Fatalf("expected file conflicts in 100-agent swarm, got conflicts=%d stats=%d", len(snap100.Conflicts), snap100.Stats.ConflictCount)
	}
	if demoActive == 0 || demoIdle == 0 {
		t.Fatalf("expected both active and idle demo agents in 100-agent swarm, got active=%d idle=%d error=%d", demoActive, demoIdle, demoError)
	}
	t.Logf("Swarm(100) verified: demo=%d (active=%d idle=%d error=%d) leads=%d subs=%d conflicts=%d",
		demoTotal, demoActive, demoIdle, demoError, snap100.Stats.LeadAgents, snap100.Stats.Subagents, snap100.Stats.ConflictCount)

	// 2. Cleanly switch down to scale 9.
	engine.StartWithScale(9)
	if !engine.Active() || engine.Scale() != 9 || !st.DemoMode() {
		t.Fatalf("expected active demo engine at scale 9, got active=%v scale=%d storeDemo=%v",
			engine.Active(), engine.Scale(), st.DemoMode())
	}

	snap9 := st.Snapshot()
	demoTotal9, _, _, _, hasReal9 := countDemoAgents(snap9.Agents)
	if demoTotal9 != 9 {
		t.Fatalf("after switching to scale 9, expected 9 demo agents, got %d (total=%d)", demoTotal9, snap9.Stats.TotalAgents)
	}
	if !hasReal9 {
		t.Fatal("expected non-demo agent to remain present after scale switch to 9")
	}

	// 3. Stop demo engine and verify clean teardown with 0 leftover demo agents or demo events.
	engine.Stop()
	engine.Stop() // verify idempotent Stop()

	if engine.Active() || engine.Scale() != 0 || st.DemoMode() {
		t.Fatalf("expected stopped demo engine, got active=%v scale=%d storeDemo=%v",
			engine.Active(), engine.Scale(), st.DemoMode())
	}

	snapStopped := st.Snapshot()
	demoAfter, _, _, _, hasRealAfter := countDemoAgents(snapStopped.Agents)
	if demoAfter != 0 {
		t.Fatalf("expected 0 leftover demo agents after Stop(), got %d", demoAfter)
	}
	if !hasRealAfter || snapStopped.Stats.TotalAgents != 1 {
		t.Fatalf("expected only the 1 non-demo agent to remain after Stop(), got total=%d hasReal=%v", snapStopped.Stats.TotalAgents, hasRealAfter)
	}
	for _, ev := range snapStopped.Events {
		if ev.Source == "demo" {
			t.Fatalf("found leftover demo event after Stop(): %+v", ev)
		}
	}
}
