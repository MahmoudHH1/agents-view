package collector

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/store"
)

func TestMatchAgentProcess(t *testing.T) {
	cases := []struct {
		comm string
		args string
		want model.AgentKind
		ok   bool
	}{
		{"claude", "claude --dangerously-skip-permissions", model.KindClaude, true},
		{"node", "node /usr/local/lib/node_modules/@openai/codex/bin/codex.js", model.KindCodex, true},
		{"agy", "/snap/antigravity-cli/29/bin/agy", model.KindAntigravity, true},
		{"opencode", "opencode .", model.KindOpenCode, true},
		{"python3", "python3 -m aider --model sonnet", model.KindAider, true},
		{"agents-view", "./agents-view --demo", "", false},
		{"grep", "grep claude /var/log/syslog", "", false},
		{"bash", "bash -lc ls", "", false},
	}

	for _, tc := range cases {
		got, ok := MatchAgentProcess(tc.comm, tc.args)
		if ok != tc.ok || got != tc.want {
			t.Errorf("MatchAgentProcess(%q, %q) = (%q, %v), want (%q, %v)", tc.comm, tc.args, got, ok, tc.want, tc.ok)
		}
	}
}

func TestParseAntigravityTranscript(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	now := time.Now().UTC().Format(time.RFC3339)

	content := `{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"` + now + `"}` + "\n" +
		`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"` + now + `","model":"gemini-2.5-pro","input_tokens":1200,"cache_read_tokens":400,"output_tokens":350,"tool_calls":[{"name":"edit_file","args":{"Path":"/home/dev/projects/demo-app/main.go"}}]}` + "\n"

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseAntigravityTranscript(path, "abcdef12-3456", time.Now())
	if !ok {
		t.Fatal("expected transcript parse to succeed")
	}
	if agent.Kind != model.KindAntigravity {
		t.Fatalf("unexpected kind: %s", agent.Kind)
	}
	if agent.Tokens.Input != 1200 || agent.Tokens.Output != 350 || agent.Tokens.CacheRead != 400 {
		t.Fatalf("unexpected tokens: %+v", agent.Tokens)
	}
	if agent.ToolCounts["edit_file"] != 1 {
		t.Fatalf("expected edit_file count 1, got %v", agent.ToolCounts)
	}
	if agent.State != model.StateCoding {
		t.Fatalf("expected state coding for recent edit_file, got %s", agent.State)
	}
	if len(events) != 1 || events[0].Tool != "edit_file" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestParseClaudeTranscript(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session-99.jsonl")
	now := time.Now().UTC().Format(time.RFC3339)

	line := `{"type":"assistant","timestamp":"` + now + `","sessionId":"session-99","cwd":"/home/dev/projects/api","gitBranch":"feat/auth","message":{"model":"claude-sonnet-4-6","usage":{"input_tokens":2000,"output_tokens":500,"cache_read_input_tokens":900},"content":[{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`
	if err := os.WriteFile(path, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseClaudeTranscript(path, time.Now())
	if !ok {
		t.Fatal("expected claude parse to succeed")
	}
	if agent.Project != "api" || agent.GitBranch != "feat/auth" {
		t.Fatalf("unexpected project/branch: %s / %s", agent.Project, agent.GitBranch)
	}
	if agent.State != model.StateRunningCmd {
		t.Fatalf("expected running_cmd, got %s", agent.State)
	}
	if len(events) != 1 || events[0].Type != "command" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestParseCodexTranscript(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-2026-01-01-abcd1234.jsonl")
	now := time.Now().UTC().Format(time.RFC3339)

	content := `{"timestamp":"` + now + `","type":"session_meta","payload":{"cwd":"/home/dev/projects/codex-app","model":"gpt-5-codex"}}` + "\n" +
		`{"timestamp":"` + now + `","type":"response_item","payload":{"type":"function_call","name":"read_file","arguments":"{\"path\":\"/home/dev/projects/codex-app/app.go\"}"}}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseCodexTranscript(path, time.Now())
	if !ok {
		t.Fatal("expected codex parse to succeed")
	}
	if agent.Kind != model.KindCodex || agent.Project != "codex-app" {
		t.Fatalf("unexpected agent: %+v", agent)
	}
	if agent.State != model.StateReading {
		t.Fatalf("expected state reading, got %s", agent.State)
	}
	if len(events) != 1 || events[0].Tool != "read_file" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestClaudeSubagentParentIDAndUsageDedup(t *testing.T) {
	root := t.TempDir()
	projectsDir := filepath.Join(root, ".claude", "projects", "demo-proj")
	leadUUID := "11112222-3333-4444-5555-666677778888"
	subDir := filepath.Join(projectsDir, leadUUID, "subagents")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	leadPath := filepath.Join(projectsDir, leadUUID+".jsonl")
	// Repeated streaming usage lines with same message.id should NOT double-count tokens.
	leadContent := fmt.Sprintf(
		`{"type":"assistant","timestamp":"%s","sessionId":"%s","cwd":"/home/dev/projects/myproj","message":{"id":"msg_01","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"cache_creation_input_tokens":200,"output_tokens":50,"cache_read_input_tokens":300},"content":[{"type":"thinking","thinking":"..."}]}}`+"\n"+
			`{"type":"assistant","timestamp":"%s","sessionId":"%s","cwd":"/home/dev/projects/myproj","message":{"id":"msg_01","model":"claude-sonnet-4-6","usage":{"input_tokens":1000,"cache_creation_input_tokens":200,"output_tokens":150,"cache_read_input_tokens":300},"content":[{"type":"tool_use","name":"Read","input":{"file_path":"/home/dev/projects/myproj/a.go"}}]}}`+"\n"+
			`{"type":"user","timestamp":"%s","sessionId":"%s","message":{"role":"user","content":[{"type":"tool_result","is_error":true,"content":"permission denied"}]}}`+"\n",
		now, leadUUID, now, leadUUID, now, leadUUID,
	)
	if err := os.WriteFile(leadPath, []byte(leadContent), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create 18 newer subagents so we also verify subagents never starve the Lead.
	for i := 0; i < 18; i++ {
		subPath := filepath.Join(subDir, fmt.Sprintf("agent-sub%02d-abcdef.jsonl", i))
		subContent := fmt.Sprintf(`{"type":"assistant","timestamp":"%s","cwd":"/home/dev/projects/myproj","message":{"id":"m%d","model":"claude-haiku-4-5","usage":{"input_tokens":100,"output_tokens":20},"content":[{"type":"tool_use","name":"Grep","input":{"path":"/home/dev/projects/myproj"}}]}}`+"\n", now, i)
		if err := os.WriteFile(subPath, []byte(subContent), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	st := store.New()
	lc := NewLogCollector(st, time.Second, root)
	lc.roots = []string{root}
	lc.ScanOnce()

	snap := st.Snapshot()
	var lead, sub *model.Agent
	for i := range snap.Agents {
		if snap.Agents[i].ID == "claude-11112222-3" {
			lead = &snap.Agents[i]
		}
		if snap.Agents[i].IsSubagent && sub == nil {
			sub = &snap.Agents[i]
		}
	}
	if lead == nil {
		t.Fatalf("expected Lead claude-11112222-3 to be discovered (not starved by 18 subagents); agents=%+v", snap.Agents)
	}
	// Deduplicated input = 1000 + 200 = 1200, output = 150, cache_read = 300
	if lead.Tokens.Input != 1200 || lead.Tokens.Output != 150 || lead.Tokens.CacheRead != 300 {
		t.Fatalf("expected deduplicated tokens {1200 150 300}, got %+v", lead.Tokens)
	}
	if lead.State != model.StateError {
		t.Fatalf("expected Lead state error from tool_result is_error, got %s", lead.State)
	}
	if sub == nil || sub.ParentID != lead.ID || sub.ParentName != lead.Name {
		t.Fatalf("expected subagent ParentID=%q ParentName=%q, got %+v", lead.ID, lead.Name, sub)
	}
}

func TestAntigravityErrorAndInternalWorkspaceFiltering(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "transcript.jsonl")
	now := time.Now().UTC().Format(time.RFC3339)

	// First tool call touches internal scratch/brain path, second touches real project,
	// later SYSTEM_MESSAGE has sender= (reply from subagent, must NOT mark Lead as subagent),
	// final entry is ERROR_MESSAGE.
	content := fmt.Sprintf(
		`{"step_index":0,"type":"USER_INPUT","status":"DONE","created_at":"%s"}`+"\n"+
			`{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"%s","tool_calls":[{"name":"write_file","args":{"TargetFile":"/home/dev/.gemini/antigravity-cli/brain/abc/scratch/plan.md"}}]}`,
		now, now,
	) + "\n" + fmt.Sprintf(
		`{"step_index":2,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"%s","tool_calls":[{"name":"edit_file","args":{"TargetFile":"/home/dev/projects/real-repo/pkg/app.go"}}]}`,
		now,
	) + "\n" + fmt.Sprintf(
		`{"step_index":3,"type":"SYSTEM_MESSAGE","status":"DONE","created_at":"%s","content":"sender=99999999-aaaa-bbbb-cccc-dddddddddddd done"}`+"\n"+
			`{"step_index":4,"type":"ERROR_MESSAGE","status":"ERROR","created_at":"%s","error":"upstream rate limit"}`+"\n",
		now, now,
	)

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseAntigravityTranscript(path, "12345678-aaaa-bbbb", time.Now())
	if !ok {
		t.Fatal("expected parse ok")
	}
	if agent.IsSubagent {
		t.Fatalf("Lead should NOT be marked subagent after USER_INPUT/PLANNER_RESPONSE")
	}
	if agent.Workspace != "/home/dev/projects/real-repo" || agent.Project != "real-repo" {
		t.Fatalf("internal path poisoned workspace: got %q (%q)", agent.Workspace, agent.Project)
	}
	if agent.State != model.StateError {
		t.Fatalf("expected error state, got %s", agent.State)
	}
	if len(events) == 0 || events[len(events)-1].Type != "error" {
		t.Fatalf("expected trailing error event, got %+v", events)
	}

	// Verify RUNNING status within 2 minutes preserves active state instead of flipping to waiting.
	runningPath := filepath.Join(dir, "running.jsonl")
	runningContent := fmt.Sprintf(`{"step_index":0,"type":"PLANNER_RESPONSE","status":"RUNNING","created_at":"%s","tool_calls":[{"name":"edit_file","args":{"TargetFile":"/home/dev/projects/real-repo/main.go"}}]}`, now)
	if err := os.WriteFile(runningPath, []byte(runningContent+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	runAgent, _, ok := ParseAntigravityTranscript(runningPath, "running-1234", time.Now().Add(-45*time.Second))
	if !ok || runAgent.State != model.StateCoding {
		t.Fatalf("expected RUNNING entry within 2m to preserve StateCoding, got %s (ok=%v)", runAgent.State, ok)
	}
}

func TestCodexApplyPatchSubagentAndTaskComplete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-2026-01-01-12345678.jsonl")
	now := time.Now().UTC().Format(time.RFC3339)

	patchInput := "*** Begin Patch\n*** Update File: /home/dev/projects/codex-app/server.go\n@@\n*** Add File: /home/dev/projects/codex-app/helper.go\n*** End Patch"
	content := fmt.Sprintf(
		`{"timestamp":"%s","type":"session_meta","payload":{"id":"11111111-2222-3333-4444-555512345678","cwd":"/home/dev/projects/codex-app","model":"gpt-5-codex","source":{"subagent":{"thread_spawn":{"parent_thread_id":"aaaaaaaa-bbbb-cccc-dddd-eeeeeeee9999","agent_role":"explorer","agent_nickname":"Scout"}}}}}`+"\n"+
			`{"timestamp":"%s","type":"response_item","payload":{"type":"custom_tool_call","name":"apply_patch","input":%q}}`+"\n"+
			`{"timestamp":"%s","type":"event_msg","payload":{"type":"task_complete"}}`+"\n",
		now, now, patchInput, now,
	)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseCodexTranscript(path, time.Now())
	if !ok {
		t.Fatal("expected parse ok")
	}
	if !agent.IsSubagent || agent.ParentID != "codex-eeee9999" || agent.Role != "explorer" {
		t.Fatalf("unexpected subagent metadata: %+v", agent)
	}
	if agent.SessionID != "11111111-2222-3333-4444-555512345678" {
		t.Fatalf("expected session ID from session_meta, got %q", agent.SessionID)
	}
	if len(agent.TouchedFiles) != 2 {
		t.Fatalf("expected 2 touched files from apply_patch, got %v", agent.TouchedFiles)
	}
	if agent.State != model.StateWaiting {
		t.Fatalf("expected StateWaiting immediately after task_complete, got %s", agent.State)
	}
	if len(events) != 1 || events[0].FilePath != "/home/dev/projects/codex-app/server.go" {
		t.Fatalf("unexpected events: %+v", events)
	}
}

func TestProcessSessionIDAndIdleHelperFilter(t *testing.T) {
	uuid := "abcdef12-3456-7890-abcd-ef1234567890"
	cases := []struct {
		target string
		kind   model.AgentKind
		want   string
	}{
		{"/home/u/.gemini/antigravity-cli/presence/" + uuid + ".lock", model.KindAntigravity, uuid},
		{"/home/u/.gemini/antigravity-cli/conversations/" + uuid + ".db", model.KindAntigravity, uuid},
		{"/home/u/.gemini/antigravity-cli/brain/" + uuid + "/.system_generated/logs/transcript.jsonl", model.KindAntigravity, uuid},
		{"/home/u/.claude/projects/repo/" + uuid + ".jsonl", model.KindClaude, uuid},
		{"/home/u/.claude/projects/repo/" + uuid + "/subagents/agent-123.jsonl", model.KindClaude, ""},
		{"/home/u/.codex/sessions/2026/01/01/rollout-2026-" + uuid + ".jsonl", model.KindCodex, uuid},
	}
	for _, tc := range cases {
		got := extractSessionIDFromFDTarget(tc.target, tc.kind)
		if got != tc.want {
			t.Errorf("extractSessionIDFromFDTarget(%q, %q) = %q, want %q", tc.target, tc.kind, got, tc.want)
		}
	}

	if !isIdleIDEHelper(model.KindCodex, "codex app-server --stdio", "", 0.05) {
		t.Fatal("expected idle codex app-server without workspace to be ignored")
	}
	if isIdleIDEHelper(model.KindCodex, "codex app-server --stdio", "/home/u/repo", 0.05) {
		t.Fatal("did not expect codex with workspace to be ignored")
	}
}

func TestGeminiSessionParsingAndDemoSyncSeed(t *testing.T) {
	dir := t.TempDir()
	chatsDir := filepath.Join(dir, "projhash", "chats")
	if err := os.MkdirAll(chatsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "projhash", ".project_root"), []byte("/home/dev/projects/gemini-app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	chatJSON := fmt.Sprintf(`{
		"sessionId": "gem-sess-1",
		"messages": [
			{"id":"1","timestamp":"%s","type":"gemini","model":"gemini-2.5-pro","tokens":{"input":500,"output":120,"cached":80},"toolCalls":[{"id":"t1","name":"read_file","args":{"file_path":"/home/dev/projects/gemini-app/README.md"},"status":"success"}]}
		]
	}`, now)
	chatPath := filepath.Join(chatsDir, "session-2026-gem-sess-1.json")
	if err := os.WriteFile(chatPath, []byte(chatJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	agent, events, ok := ParseGeminiTranscript(chatPath, time.Now())
	if !ok {
		t.Fatal("expected gemini parse ok")
	}
	if agent.Workspace != "/home/dev/projects/gemini-app" || agent.Model != "gemini-2.5-pro" {
		t.Fatalf("unexpected gemini agent: %+v", agent)
	}
	if agent.Tokens.Input != 500 || agent.Tokens.Output != 120 || agent.Tokens.CacheRead != 80 {
		t.Fatalf("unexpected gemini tokens: %+v", agent.Tokens)
	}
	if len(events) != 1 || events[0].Tool != "read_file" {
		t.Fatalf("unexpected gemini events: %+v", events)
	}

	// DemoEngine.Start() must seed synchronously.
	st := store.New()
	demo := NewDemoEngine(st)
	demo.Start()
	defer demo.Stop()
	if snap := st.Snapshot(); len(snap.Agents) == 0 {
		t.Fatal("expected DemoEngine.Start() to seed agents synchronously")
	}
}

func TestLogCollectorCacheEvictionAndGeminiCap(t *testing.T) {
	root := t.TempDir()
	claudeProj := filepath.Join(root, ".claude", "projects", "demo")
	if err := os.MkdirAll(claudeProj, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	leadPath := filepath.Join(claudeProj, "sess-cache-1.jsonl")
	line := fmt.Sprintf(`{"type":"assistant","timestamp":"%s","sessionId":"sess-cache-1","cwd":"/home/dev/projects/demo","message":{"id":"m1","model":"claude-sonnet-4-6","content":[{"type":"tool_use","name":"Read","input":{"file_path":"/home/dev/projects/demo/a.go"}}]}}`+"\n", now)
	if err := os.WriteFile(leadPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}

	// Create 20 Gemini chats to verify cap is > 12 (24).
	chatsDir := filepath.Join(root, ".gemini", "tmp", "projhash", "chats")
	if err := os.MkdirAll(chatsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		chatPath := filepath.Join(chatsDir, fmt.Sprintf("session-2026-%02d.json", i))
		chatJSON := fmt.Sprintf(`{"sessionId":"gem-%02d","messages":[]}`, i)
		if err := os.WriteFile(chatPath, []byte(chatJSON), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	st := store.New()
	lc := NewLogCollector(st, time.Second, root)
	lc.roots = []string{root}
	lc.ScanOnce()

	lc.mu.Lock()
	cacheCount := len(lc.cache)
	lc.mu.Unlock()
	if cacheCount != 21 {
		t.Fatalf("expected 21 cached transcript paths (1 claude + 20 gemini), got %d", cacheCount)
	}

	// Delete the Claude transcript and verify ScanOnce evicts it from lc.cache.
	if err := os.Remove(leadPath); err != nil {
		t.Fatal(err)
	}
	lc.ScanOnce()

	lc.mu.Lock()
	_, stillCached := lc.cache[leadPath]
	cacheCountAfter := len(lc.cache)
	lc.mu.Unlock()
	if stillCached || cacheCountAfter != 20 {
		t.Fatalf("expected deleted file evicted from cache (stillCached=%v, count=%d)", stillCached, cacheCountAfter)
	}
}

func TestDemoEngineSwarmScale(t *testing.T) {
	st := store.New()
	demo := NewDemoEngine(st)
	defer demo.Stop()

	if demo.Scale() != 0 {
		t.Fatalf("expected inactive Scale() == 0, got %d", demo.Scale())
	}

	// Start at scale 100
	demo.StartWithScale(100)
	if !demo.Active() || demo.Scale() != 100 {
		t.Fatalf("expected Active=true Scale=100, got Active=%v Scale=%d", demo.Active(), demo.Scale())
	}

	snap := st.Snapshot()
	if len(snap.Agents) != 100 {
		t.Fatalf("expected 100 agents, got %d", len(snap.Agents))
	}
	if snap.Stats.LeadAgents != 12 || snap.Stats.Subagents != 88 {
		t.Fatalf("expected 12 leads and 88 subagents, got leads=%d subs=%d", snap.Stats.LeadAgents, snap.Stats.Subagents)
	}
	if len(snap.Conflicts) < 1 {
		t.Fatalf("expected at least 1 deliberate file conflict, got %d", len(snap.Conflicts))
	}

	// Verify all 9 supported kinds are represented across leads and subagents link to valid leads.
	leadIDs := make(map[string]bool)
	kinds := make(map[model.AgentKind]int)
	states := make(map[model.AgentState]int)
	for _, ag := range snap.Agents {
		kinds[ag.Kind]++
		states[ag.State]++
		if !ag.IsSubagent {
			leadIDs[ag.ID] = true
		}
	}
	for _, k := range []model.AgentKind{
		model.KindClaude, model.KindCodex, model.KindAntigravity, model.KindGemini,
		model.KindOpenCode, model.KindAider, model.KindCursor, model.KindWindsurf, model.KindCopilot,
	} {
		if kinds[k] == 0 {
			t.Errorf("expected swarm to include kind %q", k)
		}
	}
	for _, ag := range snap.Agents {
		if ag.IsSubagent && !leadIDs[ag.ParentID] {
			t.Fatalf("subagent %s references unknown parent %q", ag.ID, ag.ParentID)
		}
	}
	if states[model.StateCoding] < 45 || states[model.StateRunningCmd] < 10 || states[model.StateError] < 1 || states[model.StateIdle] < 1 {
		t.Fatalf("unexpected initial state distribution: %+v", states)
	}

	// Calling StartWithScale(100) again is a no-op.
	demo.StartWithScale(100)
	if len(st.Snapshot().Agents) != 100 {
		t.Fatalf("idempotent StartWithScale(100) changed agent count")
	}

	// Trimmed small scale
	demo.StartWithScale(5)
	if demo.Scale() != 5 || len(st.Snapshot().Agents) != 5 {
		t.Fatalf("expected trimmed scale 5, got scale=%d agents=%d", demo.Scale(), len(st.Snapshot().Agents))
	}

	// Clamp upper bound (>250 -> 250)
	demo.StartWithScale(999)
	if demo.Scale() != 250 || len(st.Snapshot().Agents) != 250 {
		t.Fatalf("expected clamped scale 250, got scale=%d agents=%d", demo.Scale(), len(st.Snapshot().Agents))
	}

	// Stop clears agents and resets Scale() to 0
	demo.Stop()
	if demo.Active() || demo.Scale() != 0 || len(st.Snapshot().Agents) != 0 {
		t.Fatalf("expected clean stop, got active=%v scale=%d agents=%d", demo.Active(), demo.Scale(), len(st.Snapshot().Agents))
	}
}
