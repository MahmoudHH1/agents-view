package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/automation"
	"github.com/MahmoudHH1/agents-view/internal/collector"
	"github.com/MahmoudHH1/agents-view/internal/control"
	"github.com/MahmoudHH1/agents-view/internal/model"
	"github.com/MahmoudHH1/agents-view/internal/playbooks"
	"github.com/MahmoudHH1/agents-view/internal/spawner"
	"github.com/MahmoudHH1/agents-view/internal/store"
	"github.com/MahmoudHH1/agents-view/web"
)

func TestServerEndpointsAndWebAssets(t *testing.T) {
	st := store.New()
	demo := collector.NewDemoEngine(st)
	defer demo.Stop()

	srv := New(st, demo, web.Assets, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Embedded 3D UI & vendored Three.js assets
	for _, path := range []string{
		"/", "/styles.css", "/js/app.js", "/js/studio3d.js",
		"/vendor/three.module.min.js", "/favicon.svg", "/manifest.json",
	} {
		res, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, res.StatusCode)
		}
	}

	// 2. POST webhook event
	payload := []byte(`{"agent_name":"Codex Test","agent_kind":"codex","tool":"edit_file","summary":"Editing main.go","file_path":"/tmp/main.go"}`)
	res, err := http.Post(ts.URL+"/api/events", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		t.Fatalf("POST /api/events status = %d, want 202", res.StatusCode)
	}

	// 3. GET snapshot reflects ingested agent
	res, err = http.Get(ts.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var snap model.FleetSnapshot
	if err := json.NewDecoder(res.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	if len(snap.Agents) != 1 || snap.Agents[0].Kind != model.KindCodex {
		t.Fatalf("unexpected snapshot agents: %+v", snap.Agents)
	}

	// 4. Toggle demo mode on and off
	res, err = http.Post(ts.URL+"/api/demo", "application/json", bytes.NewReader([]byte(`{"enabled":true}`)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if !st.DemoMode() {
		t.Fatal("expected demo mode to be enabled")
	}

	res, err = http.Post(ts.URL+"/api/demo", "application/json", bytes.NewReader([]byte(`{"enabled":false}`)))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if st.DemoMode() {
		t.Fatal("expected demo mode to be disabled")
	}
}

func TestServerETagCacheAndCORS(t *testing.T) {
	st := store.New()
	srv := New(st, nil, web.Assets, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Static asset ETag + Cache-Control + 304 Not Modified
	res, err := http.Get(ts.URL + "/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	etag := res.Header.Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header on static asset")
	}
	if cc := res.Header.Get("Cache-Control"); cc != "no-cache, must-revalidate" {
		t.Fatalf("unexpected static Cache-Control: %q", cc)
	}

	req304, _ := http.NewRequest(http.MethodGet, ts.URL+"/styles.css", nil)
	req304.Header.Set("If-None-Match", etag)
	res304, err := http.DefaultClient.Do(req304)
	if err != nil {
		t.Fatal(err)
	}
	res304.Body.Close()
	if res304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 Not Modified for matching If-None-Match, got %d", res304.StatusCode)
	}

	// 2. API Cache-Control: no-store + localhost-only CORS
	for _, allowed := range []string{"http://localhost:3000", "http://127.0.0.1:7788", "http://[::1]:7788"} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/snapshot", nil)
		req.Header.Set("Origin", allowed)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if got := r.Header.Get("Access-Control-Allow-Origin"); got != allowed {
			t.Fatalf("Origin %q: Access-Control-Allow-Origin = %q, want %q", allowed, got, allowed)
		}
		if vary := r.Header.Get("Vary"); !strings.Contains(vary, "Origin") {
			t.Fatalf("expected Vary: Origin, got %q", vary)
		}
		if cc := r.Header.Get("Cache-Control"); cc != "no-store" {
			t.Fatalf("expected Cache-Control: no-store on /api/snapshot, got %q", cc)
		}
	}

	for _, blocked := range []string{"https://evil.example", "http://localhost.evil.com", "http://localhost:7788#frag"} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/snapshot", nil)
		req.Header.Set("Origin", blocked)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if got := r.Header.Get("Access-Control-Allow-Origin"); got != "" {
			t.Fatalf("Origin %q should be rejected, got Access-Control-Allow-Origin=%q", blocked, got)
		}

		preReq, _ := http.NewRequest(http.MethodOptions, ts.URL+"/api/snapshot", nil)
		preReq.Header.Set("Origin", blocked)
		preRes, err := http.DefaultClient.Do(preReq)
		if err != nil {
			t.Fatal(err)
		}
		preRes.Body.Close()
		if preRes.StatusCode != http.StatusForbidden {
			t.Fatalf("OPTIONS from %q status = %d, want 403", blocked, preRes.StatusCode)
		}

		postReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/prune-idle", nil)
		postReq.Header.Set("Origin", blocked)
		postRes, err := http.DefaultClient.Do(postReq)
		if err != nil {
			t.Fatal(err)
		}
		postRes.Body.Close()
		if postRes.StatusCode != http.StatusForbidden {
			t.Fatalf("POST /api/prune-idle from %q status = %d, want 403", blocked, postRes.StatusCode)
		}
	}

	// Allowed Origin on POST /api/prune-idle succeeds with ACAO header.
	okPostReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/prune-idle", nil)
	okPostReq.Header.Set("Origin", "http://localhost:7788")
	okPostRes, err := http.DefaultClient.Do(okPostReq)
	if err != nil {
		t.Fatal(err)
	}
	okPostRes.Body.Close()
	if okPostRes.StatusCode != http.StatusOK || okPostRes.Header.Get("Access-Control-Allow-Origin") != "http://localhost:7788" {
		t.Fatalf("allowed POST /api/prune-idle failed: status=%d acao=%q", okPostRes.StatusCode, okPostRes.Header.Get("Access-Control-Allow-Origin"))
	}
}

func TestServerPruneIdleAndHookHardening(t *testing.T) {
	st := store.New()
	st.RecordBatch([]model.Agent{
		{
			ID:             "lead-1",
			Name:           "Claude Code · app",
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			SessionID:      "sess-lead-1",
			Source:         "transcript",
			LastActivityAt: time.Now(),
		},
		{
			ID:             "sub-idle-1",
			Name:           "Sub · app",
			Kind:           model.KindClaude,
			State:          model.StateIdle,
			IsSubagent:     true,
			ParentID:       "lead-1",
			Source:         "transcript",
			LastActivityAt: time.Now().Add(-10 * time.Second),
		},
	}, nil)

	srv := New(st, nil, web.Assets, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. POST /api/prune-idle
	res, err := http.Post(ts.URL+"/api/prune-idle", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	var pruneResp struct {
		OK     bool `json:"ok"`
		Pruned int  `json:"pruned"`
	}
	if err := json.NewDecoder(res.Body).Decode(&pruneResp); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !pruneResp.OK || pruneResp.Pruned != 1 {
		t.Fatalf("unexpected /api/prune-idle response: status=%d body=%+v", res.StatusCode, pruneResp)
	}

	// 2. Oversized payload (>1MB) -> 413 Request Entity Too Large
	bigBody := bytes.Repeat([]byte("a"), (1<<20)+100)
	resBig, err := http.Post(ts.URL+"/api/events", "application/json", bytes.NewReader(bigBody))
	if err != nil {
		t.Fatal(err)
	}
	resBig.Body.Close()
	if resBig.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized /api/events body, got %d", resBig.StatusCode)
	}

	// 3. Invalid JSON -> 400 Bad Request
	resBad, err := http.Post(ts.URL+"/api/hooks/claude", "application/json", strings.NewReader("{bad"))
	if err != nil {
		t.Fatal(err)
	}
	resBad.Body.Close()
	if resBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid JSON, got %d", resBad.StatusCode)
	}

	// 4. POST /api/hooks/claude with SubagentStart/SubagentStop must not clobber Lead
	for _, evName := range []string{"SubagentStart", "SubagentStop"} {
		hookPayload := fmt.Sprintf(`{"session_id":"sess-lead-1","hook_event_name":%q,"agent_type":"Plan","cwd":"/home/dev/app"}`, evName)
		r, err := http.Post(ts.URL+"/api/hooks/claude", "application/json", strings.NewReader(hookPayload))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusAccepted {
			t.Fatalf("POST /api/hooks/claude %s status = %d, want 202", evName, r.StatusCode)
		}
	}

	lead, ok := st.GetAgent("lead-1")
	if !ok || lead.IsSubagent || lead.Name != "Claude Code · app" {
		t.Fatalf("parent Lead was clobbered by SubagentStart/Stop: %+v", lead)
	}
}

func TestServerDemoScale100AndHealth(t *testing.T) {
	st := store.New()
	demo := collector.NewDemoEngine(st)
	defer demo.Stop()

	srv := New(st, demo, web.Assets, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. POST /api/demo with scale: 100 (omitting enabled) activates 100-agent swarm.
	res, err := http.Post(ts.URL+"/api/demo", "application/json", strings.NewReader(`{"scale":100}`))
	if err != nil {
		t.Fatal(err)
	}
	var demoResp struct {
		DemoMode  bool `json:"demo_mode"`
		DemoScale int  `json:"demo_scale"`
	}
	if err := json.NewDecoder(res.Body).Decode(&demoResp); err != nil {
		res.Body.Close()
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || !demoResp.DemoMode || demoResp.DemoScale != 100 {
		t.Fatalf("POST /api/demo scale=100 got status=%d resp=%+v", res.StatusCode, demoResp)
	}

	// 2. GET /api/demo and GET /api/health report demo_scale: 100.
	resGet, err := http.Get(ts.URL + "/api/demo")
	if err != nil {
		t.Fatal(err)
	}
	var getResp struct {
		DemoMode  bool `json:"demo_mode"`
		DemoScale int  `json:"demo_scale"`
	}
	if err := json.NewDecoder(resGet.Body).Decode(&getResp); err != nil {
		resGet.Body.Close()
		t.Fatal(err)
	}
	resGet.Body.Close()
	if !getResp.DemoMode || getResp.DemoScale != 100 {
		t.Fatalf("GET /api/demo got %+v, want demo_mode=true demo_scale=100", getResp)
	}

	resHealth, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	var healthResp struct {
		Status    string `json:"status"`
		DemoMode  bool   `json:"demo_mode"`
		DemoScale int    `json:"demo_scale"`
	}
	if err := json.NewDecoder(resHealth.Body).Decode(&healthResp); err != nil {
		resHealth.Body.Close()
		t.Fatal(err)
	}
	resHealth.Body.Close()
	if healthResp.Status != "ok" || !healthResp.DemoMode || healthResp.DemoScale != 100 {
		t.Fatalf("GET /api/health got %+v", healthResp)
	}

	// 3. GET /api/snapshot returns all 100 agents cleanly with conflicts.
	resSnap, err := http.Get(ts.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	var snap model.FleetSnapshot
	if err := json.NewDecoder(resSnap.Body).Decode(&snap); err != nil {
		resSnap.Body.Close()
		t.Fatal(err)
	}
	resSnap.Body.Close()
	if len(snap.Agents) != 100 {
		t.Fatalf("expected 100 agents in snapshot, got %d", len(snap.Agents))
	}
	if snap.Stats.LeadAgents != 12 || snap.Stats.Subagents != 88 {
		t.Fatalf("expected 12 leads and 88 subagents, got leads=%d subs=%d", snap.Stats.LeadAgents, snap.Stats.Subagents)
	}
	if len(snap.Conflicts) < 1 {
		t.Fatalf("expected deliberate file conflicts in 100-agent swarm, got %d", len(snap.Conflicts))
	}

	// 4. Rescale down to 9 and then stop cleanly.
	res9, err := http.Post(ts.URL+"/api/demo", "application/json", strings.NewReader(`{"enabled":true,"scale":9}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(res9.Body).Decode(&demoResp); err != nil {
		res9.Body.Close()
		t.Fatal(err)
	}
	res9.Body.Close()
	if !demoResp.DemoMode || demoResp.DemoScale != 9 {
		t.Fatalf("rescale to 9 got %+v", demoResp)
	}
	if got := len(st.Snapshot().Agents); got != 9 {
		t.Fatalf("expected 9 agents after rescale, got %d", got)
	}

	resOff, err := http.Post(ts.URL+"/api/demo", "application/json", strings.NewReader(`{"enabled":false}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(resOff.Body).Decode(&demoResp); err != nil {
		resOff.Body.Close()
		t.Fatal(err)
	}
	resOff.Body.Close()
	if demoResp.DemoMode || demoResp.DemoScale != 0 {
		t.Fatalf("stop demo got %+v", demoResp)
	}
}

func TestServerSSEBurstCoalescing(t *testing.T) {
	st := store.New()
	srv := New(st, nil, nil, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	frames := make(chan model.FleetSnapshot, 32)
	go func() {
		scanner := bufio.NewScanner(res.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				var snap model.FleetSnapshot
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &snap); err == nil {
					frames <- snap
				}
			}
		}
		close(frames)
	}()

	// 1. Initial snapshot arrives immediately.
	select {
	case snap := <-frames:
		if len(snap.Agents) != 0 {
			t.Fatalf("expected 0 agents in initial snapshot, got %d", len(snap.Agents))
		}
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for initial SSE snapshot")
	}

	// 2. Fire 20 rapid updates well within the 200ms coalescing window.
	for i := 1; i <= 20; i++ {
		st.UpsertAgent(model.Agent{
			ID:             fmt.Sprintf("burst-agent-%02d", i),
			Name:           fmt.Sprintf("Agent %02d", i),
			Kind:           model.KindClaude,
			State:          model.StateCoding,
			LastActivityAt: time.Now(),
		})
	}

	// 3. Receive coalesced frame(s) and verify the burst was collapsed cleanly.
	received := 0
	var lastSnap model.FleetSnapshot
	deadline := time.After(600 * time.Millisecond)
collect:
	for {
		select {
		case snap, ok := <-frames:
			if !ok {
				break collect
			}
			received++
			lastSnap = snap
			if len(snap.Agents) == 20 {
				// Wait briefly to confirm no burst backlog follows.
				select {
				case extra := <-frames:
					received++
					lastSnap = extra
				case <-time.After(120 * time.Millisecond):
				}
				break collect
			}
		case <-deadline:
			break collect
		}
	}

	if len(lastSnap.Agents) != 20 {
		t.Fatalf("expected coalesced SSE snapshot to include all 20 agents, got %d (frames=%d)", len(lastSnap.Agents), received)
	}
	if received > 3 {
		t.Fatalf("expected 20 rapid updates to coalesce into <= 3 SSE frames, got %d", received)
	}
}

func TestServerConflictGuardAndOTLP(t *testing.T) {
	st := store.New()
	srv := New(st, nil, nil, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. First agent edits shared file -> no conflict_warning
	ev1 := `{"agent_id":"agent-a","agent_name":"Agent A","agent_kind":"claude","tool":"Edit","file_path":"/repo/shared.go","summary":"Editing shared.go"}`
	res1, err := http.Post(ts.URL+"/api/events", "application/json", strings.NewReader(ev1))
	if err != nil {
		t.Fatal(err)
	}
	var body1 map[string]json.RawMessage
	if err := json.NewDecoder(res1.Body).Decode(&body1); err != nil {
		res1.Body.Close()
		t.Fatal(err)
	}
	res1.Body.Close()
	if res1.StatusCode != http.StatusAccepted {
		t.Fatalf("first POST /api/events status = %d, want 202", res1.StatusCode)
	}
	if _, exists := body1["conflict_warning"]; exists {
		t.Fatalf("expected conflict_warning to be omitted for first editor, got %s", string(body1["conflict_warning"]))
	}

	// 2. Second agent edits the same file -> conflict_warning returned!
	ev2 := `{"agent_id":"agent-b","agent_name":"Agent B","agent_kind":"codex","tool":"Edit","file_path":"/repo/shared.go","summary":"Also editing shared.go"}`
	res2, err := http.Post(ts.URL+"/api/events", "application/json", strings.NewReader(ev2))
	if err != nil {
		t.Fatal(err)
	}
	var resp2 struct {
		Accepted        bool                `json:"accepted"`
		ConflictWarning *model.FileConflict `json:"conflict_warning"`
	}
	if err := json.NewDecoder(res2.Body).Decode(&resp2); err != nil {
		res2.Body.Close()
		t.Fatal(err)
	}
	res2.Body.Close()
	if res2.StatusCode != http.StatusAccepted || !resp2.Accepted {
		t.Fatalf("second POST /api/events status=%d accepted=%v", res2.StatusCode, resp2.Accepted)
	}
	if resp2.ConflictWarning == nil || resp2.ConflictWarning.FilePath != "/repo/shared.go" || len(resp2.ConflictWarning.AgentIDs) == 0 || resp2.ConflictWarning.AgentIDs[0] != "agent-a" {
		t.Fatalf("expected conflict_warning referencing agent-a, got %+v", resp2.ConflictWarning)
	}

	// 3. POST /v1/traces ingests OTLP JSON span with no-store & localhost CORS
	otlpPayload := `{
		"resourceSpans": [{
			"resource": {
				"attributes": [
					{"key": "service.name", "value": {"stringValue": "claude-otlp"}},
					{"key": "workspace", "value": {"stringValue": "/tmp/otlp-repo"}}
				]
			},
			"scopeSpans": [{
				"spans": [{
					"traceId": "trace-otlp-1",
					"spanId": "span-1",
					"name": "tool.edit",
					"startTimeUnixNano": "1700000000000000000",
					"endTimeUnixNano": "1700000000250000000",
					"attributes": [
						{"key": "agent.id", "value": {"stringValue": "otlp-agent-1"}},
						{"key": "tool.name", "value": {"stringValue": "Edit"}},
						{"key": "gen_ai.request.model", "value": {"stringValue": "claude-sonnet-4-5"}},
						{"key": "gen_ai.usage.input_tokens", "value": {"intValue": "1500"}},
						{"key": "gen_ai.usage.output_tokens", "value": {"intValue": "400"}}
					]
				}]
			}]
		}]
	}`
	otlpReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/traces", strings.NewReader(otlpPayload))
	otlpReq.Header.Set("Content-Type", "application/json")
	otlpReq.Header.Set("Origin", "http://localhost:7788")
	otlpRes, err := http.DefaultClient.Do(otlpReq)
	if err != nil {
		t.Fatal(err)
	}
	var otlpResp struct {
		OK            bool `json:"ok"`
		AcceptedSpans int  `json:"accepted_spans"`
		DroppedSpans  int  `json:"dropped_spans"`
	}
	if err := json.NewDecoder(otlpRes.Body).Decode(&otlpResp); err != nil {
		otlpRes.Body.Close()
		t.Fatal(err)
	}
	otlpRes.Body.Close()
	if otlpRes.StatusCode != http.StatusOK || !otlpResp.OK || otlpResp.AcceptedSpans != 1 || otlpResp.DroppedSpans != 0 {
		t.Fatalf("unexpected /v1/traces response: status=%d body=%+v", otlpRes.StatusCode, otlpResp)
	}
	if cc := otlpRes.Header.Get("Cache-Control"); cc != "no-store" {
		t.Fatalf("expected Cache-Control: no-store on /v1/traces, got %q", cc)
	}
	if acao := otlpRes.Header.Get("Access-Control-Allow-Origin"); acao != "http://localhost:7788" {
		t.Fatalf("expected localhost CORS header on /v1/traces, got %q", acao)
	}
	if _, ok := st.GetAgent("otlp-agent-1"); !ok {
		t.Fatal("expected otlp-agent-1 to be ingested into store")
	}

	// Invalid JSON on /v1/traces -> 400
	badRes, err := http.Post(ts.URL+"/v1/traces", "application/json", strings.NewReader("{invalid"))
	if err != nil {
		t.Fatal(err)
	}
	badRes.Body.Close()
	if badRes.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid /v1/traces JSON, got %d", badRes.StatusCode)
	}
}

func TestServerRelayGuardrailsAnalyticsAndHistory(t *testing.T) {
	st := store.New()
	srv := New(st, nil, nil, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. POST /api/relay ingests remote node-tagged agents
	relayPayload := map[string]interface{}{
		"node": "gpu-box-1",
		"agents": []model.Agent{
			{
				ID:             "codex-remote-1",
				Name:           "Codex · trainer",
				Kind:           model.KindCodex,
				State:          model.StateCoding,
				Model:          "gpt-5-codex",
				Workspace:      "/srv/trainer",
				Project:        "trainer",
				Tokens:         model.TokenUsage{Input: 2_000_000, Output: 500_000, CacheRead: 1_000_000},
				LastActivityAt: time.Now(),
			},
		},
		"events": []model.ActivityEvent{
			{
				ID:        "remote-ev-1",
				AgentID:   "codex-remote-1",
				AgentName: "Codex · trainer",
				AgentKind: model.KindCodex,
				Type:      "tool_call",
				Tool:      "Edit",
				Summary:   "Edited train.py",
				Timestamp: time.Now(),
			},
		},
	}
	relayBytes, _ := json.Marshal(relayPayload)
	resRelay, err := http.Post(ts.URL+"/api/relay", "application/json", bytes.NewReader(relayBytes))
	if err != nil {
		t.Fatal(err)
	}
	var relayResp struct {
		OK     bool   `json:"ok"`
		Node   string `json:"node"`
		Agents int    `json:"agents"`
		Events int    `json:"events"`
	}
	if err := json.NewDecoder(resRelay.Body).Decode(&relayResp); err != nil {
		resRelay.Body.Close()
		t.Fatal(err)
	}
	resRelay.Body.Close()
	if resRelay.StatusCode != http.StatusAccepted || !relayResp.OK || relayResp.Node != "gpu-box-1" || relayResp.Agents != 1 || relayResp.Events != 1 {
		t.Fatalf("unexpected /api/relay response: status=%d body=%+v", resRelay.StatusCode, relayResp)
	}
	ag, ok := st.GetAgent("gpu-box-1:codex-remote-1")
	if !ok || ag.Node != "gpu-box-1" {
		t.Fatalf("expected relayed agent with node gpu-box-1, got ok=%v agent=%+v", ok, ag)
	}

	// 2. GET / POST /api/guardrails & verify budget alert in /api/snapshot
	resGetG, err := http.Get(ts.URL + "/api/guardrails")
	if err != nil {
		t.Fatal(err)
	}
	var defaultCfg model.GuardrailConfig
	if err := json.NewDecoder(resGetG.Body).Decode(&defaultCfg); err != nil {
		resGetG.Body.Close()
		t.Fatal(err)
	}
	resGetG.Body.Close()
	if resGetG.StatusCode != http.StatusOK || defaultCfg.ContextWarnPct != 85 {
		t.Fatalf("unexpected GET /api/guardrails: status=%d cfg=%+v", resGetG.StatusCode, defaultCfg)
	}

	newCfg := `{"fleet_budget_usd":0.01,"agent_budget_usd":0.01,"context_warn_pct":80,"loop_threshold":3}`
	resSetG, err := http.Post(ts.URL+"/api/guardrails", "application/json", strings.NewReader(newCfg))
	if err != nil {
		t.Fatal(err)
	}
	var appliedCfg model.GuardrailConfig
	if err := json.NewDecoder(resSetG.Body).Decode(&appliedCfg); err != nil {
		resSetG.Body.Close()
		t.Fatal(err)
	}
	resSetG.Body.Close()
	if resSetG.StatusCode != http.StatusOK || appliedCfg.FleetBudgetUSD != 0.01 || appliedCfg.LoopThreshold != 3 {
		t.Fatalf("unexpected POST /api/guardrails: status=%d cfg=%+v", resSetG.StatusCode, appliedCfg)
	}

	resSnap, err := http.Get(ts.URL + "/api/snapshot")
	if err != nil {
		t.Fatal(err)
	}
	var snap model.FleetSnapshot
	if err := json.NewDecoder(resSnap.Body).Decode(&snap); err != nil {
		resSnap.Body.Close()
		t.Fatal(err)
	}
	resSnap.Body.Close()
	foundBudgetAlert := false
	for _, al := range snap.Alerts {
		if al.Type == "budget_exceeded" {
			foundBudgetAlert = true
			break
		}
	}
	if !foundBudgetAlert {
		t.Fatalf("expected budget_exceeded alert in snapshot, got alerts=%+v (cost=%.4f)", snap.Alerts, snap.Stats.EstimatedCostUSD)
	}

	// 3. GET /api/analytics
	resAn, err := http.Get(ts.URL + "/api/analytics")
	if err != nil {
		t.Fatal(err)
	}
	var analytics model.FleetAnalytics
	if err := json.NewDecoder(resAn.Body).Decode(&analytics); err != nil {
		resAn.Body.Close()
		t.Fatal(err)
	}
	resAn.Body.Close()
	if resAn.StatusCode != http.StatusOK || len(analytics.ByModel) == 0 || len(analytics.ByNode) == 0 {
		t.Fatalf("unexpected GET /api/analytics: status=%d body=%+v", resAn.StatusCode, analytics)
	}

	// 4. GET /api/history, GET /api/history/0, and DELETE /api/history
	resHist, err := http.Get(ts.URL + "/api/history")
	if err != nil {
		t.Fatal(err)
	}
	var histResp struct {
		Frames []model.HistoryFrameSummary `json:"frames"`
	}
	if err := json.NewDecoder(resHist.Body).Decode(&histResp); err != nil {
		resHist.Body.Close()
		t.Fatal(err)
	}
	resHist.Body.Close()
	if resHist.StatusCode != http.StatusOK || len(histResp.Frames) == 0 {
		t.Fatalf("expected >= 1 history frame, got status=%d frames=%+v", resHist.StatusCode, histResp.Frames)
	}

	resFrame0, err := http.Get(ts.URL + "/api/history/0")
	if err != nil {
		t.Fatal(err)
	}
	var frame0 model.HistoryFrame
	if err := json.NewDecoder(resFrame0.Body).Decode(&frame0); err != nil {
		resFrame0.Body.Close()
		t.Fatal(err)
	}
	resFrame0.Body.Close()
	if resFrame0.StatusCode != http.StatusOK || frame0.Index != 0 || len(frame0.Snapshot.Agents) == 0 {
		t.Fatalf("unexpected GET /api/history/0: status=%d frame=%+v", resFrame0.StatusCode, frame0)
	}

	resFrame404, err := http.Get(ts.URL + "/api/history/999")
	if err != nil {
		t.Fatal(err)
	}
	resFrame404.Body.Close()
	if resFrame404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for out-of-range /api/history/999, got %d", resFrame404.StatusCode)
	}

	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/history", nil)
	resDel, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	resDel.Body.Close()
	if resDel.StatusCode != http.StatusOK || len(st.HistorySummaries()) != 0 {
		t.Fatalf("expected DELETE /api/history to clear history, status=%d remaining=%d", resDel.StatusCode, len(st.HistorySummaries()))
	}
}

func TestServerDiffWorktreesAndDemoControl(t *testing.T) {
	// Set up a temporary git repository with a modified file.
	repoDir := t.TempDir()
	runGitTest := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGitTest("init")
	runGitTest("config", "user.email", "test@example.com")
	runGitTest("config", "user.name", "Test User")
	mainFile := filepath.Join(repoDir, "hello.txt")
	if err := os.WriteFile(mainFile, []byte("line 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest("add", "hello.txt")
	runGitTest("commit", "-m", "initial")
	if err := os.WriteFile(mainFile, []byte("line 1\nline 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	st := store.New()
	demo := collector.NewDemoEngine(st)
	defer demo.Stop()

	st.UpsertAgent(model.Agent{
		ID:             "git-agent-1",
		Name:           "Claude · temp",
		Kind:           model.KindClaude,
		State:          model.StateCoding,
		Workspace:      repoDir,
		LastActivityAt: time.Now(),
	})

	srv := New(st, demo, nil, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. GET /api/diff resolved via agent_id
	diffURL := fmt.Sprintf("%s/api/diff?agent_id=git-agent-1&file=%s", ts.URL, url.QueryEscape("hello.txt"))
	resDiff, err := http.Get(diffURL)
	if err != nil {
		t.Fatal(err)
	}
	var diffRes control.DiffResult
	if err := json.NewDecoder(resDiff.Body).Decode(&diffRes); err != nil {
		resDiff.Body.Close()
		t.Fatal(err)
	}
	resDiff.Body.Close()
	if resDiff.StatusCode != http.StatusOK || diffRes.Status != "modified" || diffRes.Added != 1 || !strings.Contains(diffRes.Diff, "+line 2") {
		t.Fatalf("unexpected GET /api/diff: status=%d res=%+v", resDiff.StatusCode, diffRes)
	}

	// Path traversal rejected with 400
	escURL := fmt.Sprintf("%s/api/diff?workspace=%s&file=%s", ts.URL, url.QueryEscape(repoDir), url.QueryEscape("../etc/passwd"))
	resEsc, err := http.Get(escURL)
	if err != nil {
		t.Fatal(err)
	}
	resEsc.Body.Close()
	if resEsc.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for escaping path on /api/diff, got %d", resEsc.StatusCode)
	}

	// Missing file param rejected with 400
	resNoFile, err := http.Get(ts.URL + "/api/diff?workspace=" + url.QueryEscape(repoDir))
	if err != nil {
		t.Fatal(err)
	}
	resNoFile.Body.Close()
	if resNoFile.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for missing file on /api/diff, got %d", resNoFile.StatusCode)
	}

	// 2. GET /api/worktrees
	wtURL := fmt.Sprintf("%s/api/worktrees?workspace=%s", ts.URL, url.QueryEscape(repoDir))
	resWT, err := http.Get(wtURL)
	if err != nil {
		t.Fatal(err)
	}
	var wtResp struct {
		Worktrees []control.WorktreeInfo `json:"worktrees"`
	}
	if err := json.NewDecoder(resWT.Body).Decode(&wtResp); err != nil {
		resWT.Body.Close()
		t.Fatal(err)
	}
	resWT.Body.Close()
	if resWT.StatusCode != http.StatusOK || len(wtResp.Worktrees) < 1 {
		t.Fatalf("unexpected GET /api/worktrees: status=%d resp=%+v", resWT.StatusCode, wtResp)
	}

	// 3. POST /api/agents/{id}/stop & /nudge on a demo agent
	demo.StartWithScale(3)
	snap := st.Snapshot()
	var demoID string
	for _, a := range snap.Agents {
		if a.Demo {
			demoID = a.ID
			break
		}
	}
	if demoID == "" {
		t.Fatal("expected at least one demo agent")
	}

	resStop, err := http.Post(ts.URL+"/api/agents/"+demoID+"/stop", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	var stopRes control.ActionResult
	if err := json.NewDecoder(resStop.Body).Decode(&stopRes); err != nil {
		resStop.Body.Close()
		t.Fatal(err)
	}
	resStop.Body.Close()
	if resStop.StatusCode != http.StatusOK || !stopRes.OK || stopRes.Method != "demo" {
		t.Fatalf("unexpected POST /stop: status=%d res=%+v", resStop.StatusCode, stopRes)
	}
	stoppedAg, ok := st.GetAgent(demoID)
	if !ok || stoppedAg.State != model.StateIdle {
		t.Fatalf("expected stopped demo agent to be idle, got ok=%v state=%s", ok, stoppedAg.State)
	}

	resNudge, err := http.Post(ts.URL+"/api/agents/"+demoID+"/nudge", "application/json", strings.NewReader(`{"text":"Proceed with unit tests"}`))
	if err != nil {
		t.Fatal(err)
	}
	var nudgeRes control.ActionResult
	if err := json.NewDecoder(resNudge.Body).Decode(&nudgeRes); err != nil {
		resNudge.Body.Close()
		t.Fatal(err)
	}
	resNudge.Body.Close()
	if resNudge.StatusCode != http.StatusOK || !nudgeRes.OK || nudgeRes.Method != "demo" {
		t.Fatalf("unexpected POST /nudge: status=%d res=%+v", resNudge.StatusCode, nudgeRes)
	}
	resumedAg, ok := st.GetAgent(demoID)
	if !ok || resumedAg.State != model.StateCoding {
		t.Fatalf("expected nudged demo agent to resume coding, got ok=%v state=%s", ok, resumedAg.State)
	}

	// Unknown agent -> 404
	resMissing, err := http.Post(ts.URL+"/api/agents/does-not-exist/stop", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	resMissing.Body.Close()
	if resMissing.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for missing agent stop, got %d", resMissing.StatusCode)
	}
}

func TestServerTranscriptOpenFileApprovalsAndSpendDigest(t *testing.T) {
	st := store.New()
	demo := collector.NewDemoEngine(st)
	defer demo.Stop()

	tmpDir := t.TempDir()
	transcriptPath := filepath.Join(tmpDir, "claude-session.jsonl")
	claudeJSONL := strings.Join([]string{
		`{"type":"user","timestamp":"2026-12-30T15:00:00Z","message":{"role":"user","content":"Fix the auth bug"}}`,
		`{"type":"assistant","timestamp":"2026-12-30T15:00:02Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Inspecting auth.go first"},{"type":"tool_use","name":"Edit","input":{"file_path":"/repo/auth.go"}}]}}`,
		`{"type":"user","timestamp":"2026-12-30T15:00:03Z","message":{"role":"user","content":[{"type":"tool_result","content":"Updated auth.go successfully"}]}}`,
		`{"type":"assistant","timestamp":"2026-12-30T15:00:05Z","message":{"role":"assistant","content":[{"type":"text","text":"All auth tests pass now."}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(transcriptPath, []byte(claudeJSONL), 0o644); err != nil {
		t.Fatal(err)
	}

	st.UpsertAgent(model.Agent{
		ID:             "claude-real-1",
		Name:           "Claude Code · repo",
		Kind:           model.KindClaude,
		State:          model.StateCoding,
		Model:          "claude-sonnet-4-5",
		SessionID:      "sess-approval-42",
		Workspace:      tmpDir,
		TranscriptPath: transcriptPath,
		Tokens:         model.TokenUsage{Input: 1_000_000, Output: 250_000, CacheRead: 200_000},
		Source:         "transcript",
		LastActivityAt: time.Now(),
	})

	srv := New(st, demo, nil, "127.0.0.1:0")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1a. GET /api/agents/{id}/transcript for real transcript file
	resTr, err := http.Get(ts.URL + "/api/agents/claude-real-1/transcript?limit=10")
	if err != nil {
		t.Fatal(err)
	}
	var trResp struct {
		AgentID string                  `json:"agent_id"`
		Source  string                  `json:"source"`
		Entries []model.TranscriptEntry `json:"entries"`
	}
	if err := json.NewDecoder(resTr.Body).Decode(&trResp); err != nil {
		resTr.Body.Close()
		t.Fatal(err)
	}
	resTr.Body.Close()
	if resTr.StatusCode != http.StatusOK || trResp.AgentID != "claude-real-1" || trResp.Source != "transcript" {
		t.Fatalf("unexpected real transcript response: status=%d resp=%+v", resTr.StatusCode, trResp)
	}
	if len(trResp.Entries) != 5 {
		t.Fatalf("expected 5 parsed transcript entries, got %d: %+v", len(trResp.Entries), trResp.Entries)
	}
	if trResp.Entries[0].Role != "user" || trResp.Entries[4].Role != "assistant" {
		t.Fatalf("unexpected transcript entry order/roles: first=%+v last=%+v", trResp.Entries[0], trResp.Entries[4])
	}

	// Respect ?limit=2
	resTrLim, err := http.Get(ts.URL + "/api/agents/claude-real-1/transcript?limit=2")
	if err != nil {
		t.Fatal(err)
	}
	var trLimResp struct {
		Entries []model.TranscriptEntry `json:"entries"`
	}
	if err := json.NewDecoder(resTrLim.Body).Decode(&trLimResp); err != nil {
		resTrLim.Body.Close()
		t.Fatal(err)
	}
	resTrLim.Body.Close()
	if resTrLim.StatusCode != http.StatusOK || len(trLimResp.Entries) != 2 {
		t.Fatalf("expected 2 entries with limit=2, got status=%d len=%d", resTrLim.StatusCode, len(trLimResp.Entries))
	}

	// 1b. GET /api/agents/{id}/transcript fallback for demo/webhook agent with no transcript file
	demo.StartWithScale(3)
	snap := st.Snapshot()
	var demoID string
	for _, a := range snap.Agents {
		if a.Demo {
			demoID = a.ID
			break
		}
	}
	if demoID == "" {
		t.Fatal("expected at least one demo agent")
	}
	st.RecordEvent(model.ActivityEvent{
		ID:        "demo-ev-1",
		AgentID:   demoID,
		AgentName: "Demo Agent",
		AgentKind: model.KindClaude,
		Timestamp: time.Now().Add(-2 * time.Second),
		Type:      "tool_call",
		Tool:      "Edit",
		Summary:   "Editing service.go",
		FilePath:  "/demo/service.go",
		Source:    "demo",
	})
	st.RecordEvent(model.ActivityEvent{
		ID:        "demo-ev-2",
		AgentID:   demoID,
		AgentName: "Demo Agent",
		AgentKind: model.KindClaude,
		Timestamp: time.Now().Add(-1 * time.Second),
		Type:      "message",
		Summary:   "Finished refactoring service.go",
		Source:    "demo",
	})

	resDemoTr, err := http.Get(ts.URL + "/api/agents/" + demoID + "/transcript")
	if err != nil {
		t.Fatal(err)
	}
	var demoTrResp struct {
		AgentID string                  `json:"agent_id"`
		Source  string                  `json:"source"`
		Entries []model.TranscriptEntry `json:"entries"`
	}
	if err := json.NewDecoder(resDemoTr.Body).Decode(&demoTrResp); err != nil {
		resDemoTr.Body.Close()
		t.Fatal(err)
	}
	resDemoTr.Body.Close()
	if resDemoTr.StatusCode != http.StatusOK || demoTrResp.Source != "events" || len(demoTrResp.Entries) < 2 {
		t.Fatalf("unexpected demo transcript fallback: status=%d resp=%+v", resDemoTr.StatusCode, demoTrResp)
	}
	// Verify chronological order (older event before newer event)
	lastIdx := len(demoTrResp.Entries) - 1
	if demoTrResp.Entries[lastIdx].Timestamp.Before(demoTrResp.Entries[0].Timestamp) {
		t.Fatalf("expected chronological transcript fallback entries, got %+v", demoTrResp.Entries)
	}

	// Unknown agent transcript -> 404
	resTr404, err := http.Get(ts.URL + "/api/agents/nonexistent/transcript")
	if err != nil {
		t.Fatal(err)
	}
	resTr404.Body.Close()
	if resTr404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown agent transcript, got %d", resTr404.StatusCode)
	}

	// 2. POST /api/open-file path-traversal safety check (resolved via agent_id)
	openPayload := `{"agent_id":"claude-real-1","file":"../../etc/passwd"}`
	resOpen, err := http.Post(ts.URL+"/api/open-file", "application/json", strings.NewReader(openPayload))
	if err != nil {
		t.Fatal(err)
	}
	var openRes control.ActionResult
	if err := json.NewDecoder(resOpen.Body).Decode(&openRes); err != nil {
		resOpen.Body.Close()
		t.Fatal(err)
	}
	resOpen.Body.Close()
	if resOpen.StatusCode != http.StatusOK || openRes.OK || !strings.Contains(strings.ToLower(openRes.Message), "refused") {
		t.Fatalf("expected path traversal refusal from /api/open-file, got status=%d res=%+v", resOpen.StatusCode, openRes)
	}

	// 3. Concurrent POST /api/approvals/request + GET /api/approvals + POST /api/approvals/{id}
	type hookRespPayload struct {
		Decision           string `json:"decision"`
		HookSpecificOutput struct {
			HookEventName string `json:"hookEventName"`
			Decision      struct {
				Behavior string `json:"behavior"`
				Message  string `json:"message"`
			} `json:"decision"`
		} `json:"hookSpecificOutput"`
	}

	runApprovalRoundTrip := func(reqBody, decision, message string) hookRespPayload {
		t.Helper()
		respCh := make(chan hookRespPayload, 1)
		errCh := make(chan error, 1)
		go func() {
			r, err := http.Post(ts.URL+"/api/approvals/request", "application/json", strings.NewReader(reqBody))
			if err != nil {
				errCh <- err
				return
			}
			defer r.Body.Close()
			if r.StatusCode != http.StatusOK {
				errCh <- fmt.Errorf("approval request status = %d, want 200", r.StatusCode)
				return
			}
			var out hookRespPayload
			if err := json.NewDecoder(r.Body).Decode(&out); err != nil {
				errCh <- err
				return
			}
			respCh <- out
		}()

		// Poll GET /api/approvals until the pending item appears.
		var pendingID string
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			r, err := http.Get(ts.URL + "/api/approvals")
			if err != nil {
				t.Fatal(err)
			}
			var listResp struct {
				Approvals []control.ApprovalItem `json:"approvals"`
			}
			if err := json.NewDecoder(r.Body).Decode(&listResp); err != nil {
				r.Body.Close()
				t.Fatal(err)
			}
			r.Body.Close()
			if len(listResp.Approvals) > 0 {
				pendingID = listResp.Approvals[0].ID
				// Also verify store snapshot received the pending approval via onChange callback!
				if len(st.Snapshot().PendingApprovals) == 0 {
					t.Fatal("expected store snapshot pending_approvals to be populated")
				}
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		if pendingID == "" {
			t.Fatal("timed out waiting for pending approval in GET /api/approvals")
		}

		resolveBody, _ := json.Marshal(map[string]string{
			"decision": decision,
			"message":  message,
		})
		resResolve, err := http.Post(ts.URL+"/api/approvals/"+pendingID, "application/json", bytes.NewReader(resolveBody))
		if err != nil {
			t.Fatal(err)
		}
		var dec control.ApprovalDecision
		if err := json.NewDecoder(resResolve.Body).Decode(&dec); err != nil {
			resResolve.Body.Close()
			t.Fatal(err)
		}
		resResolve.Body.Close()
		if resResolve.StatusCode != http.StatusOK || dec.ID != pendingID || dec.Decision != decision {
			t.Fatalf("unexpected POST /api/approvals/{id}: status=%d dec=%+v", resResolve.StatusCode, dec)
		}

		select {
		case err := <-errCh:
			t.Fatal(err)
		case out := <-respCh:
			return out
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for blocking /api/approvals/request to return")
		}
		return hookRespPayload{}
	}

	// 3a. Claude Code PermissionRequest payload -> allow
	allowOut := runApprovalRoundTrip(
		`{"session_id":"sess-approval-42","hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"go test ./..."},"cwd":"/repo"}`,
		"allow",
		"Approved from dashboard",
	)
	if allowOut.Decision != "allow" ||
		allowOut.HookSpecificOutput.HookEventName != "PermissionRequest" ||
		allowOut.HookSpecificOutput.Decision.Behavior != "allow" ||
		allowOut.HookSpecificOutput.Decision.Message != "Approved from dashboard" {
		t.Fatalf("unexpected Claude allow hook response: %+v", allowOut)
	}

	// 3b. Native approval payload -> deny
	denyOut := runApprovalRoundTrip(
		`{"agent_id":"claude-real-1","tool":"Bash","summary":"Run rm -rf /tmp/foo","detail":"rm -rf /tmp/foo","timeout_sec":30}`,
		"deny",
		"Blocked destructive command",
	)
	if denyOut.Decision != "deny" ||
		denyOut.HookSpecificOutput.HookEventName != "PermissionRequest" ||
		denyOut.HookSpecificOutput.Decision.Behavior != "deny" ||
		denyOut.HookSpecificOutput.Decision.Message != "Blocked destructive command" {
		t.Fatalf("unexpected Claude deny hook response: %+v", denyOut)
	}

	// Unknown approval ID -> 404
	resApr404, err := http.Post(ts.URL+"/api/approvals/does-not-exist", "application/json", strings.NewReader(`{"decision":"allow"}`))
	if err != nil {
		t.Fatal(err)
	}
	resApr404.Body.Close()
	if resApr404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown approval ID, got %d", resApr404.StatusCode)
	}

	// 4. GET /api/spend-digest
	resDigest, err := http.Get(ts.URL + "/api/spend-digest")
	if err != nil {
		t.Fatal(err)
	}
	var digest model.SpendDigest
	if err := json.NewDecoder(resDigest.Body).Decode(&digest); err != nil {
		resDigest.Body.Close()
		t.Fatal(err)
	}
	resDigest.Body.Close()
	if resDigest.StatusCode != http.StatusOK || digest.TodayTok <= 0 || digest.TodayUSD <= 0 || len(digest.Days) < 7 {
		t.Fatalf("unexpected GET /api/spend-digest: status=%d digest=%+v", resDigest.StatusCode, digest)
	}
}

func TestServerSpawnerLifecycleAndWorktreeCleanup(t *testing.T) {
	// 1. Initialize a real temp git repository with an initial commit.
	repoDir := filepath.Join(t.TempDir(), "demo-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGitTest := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGitTest("init")
	runGitTest("config", "user.email", "test@example.com")
	runGitTest("config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest("add", "README.md")
	runGitTest("commit", "-m", "initial commit")

	st := store.New()
	srv := New(st, nil, nil, "127.0.0.1:0")
	defer srv.Shutdown()
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 2. Spawn custom agent inside an isolated git worktree.
	useWT := true
	spawnPayload, err := json.Marshal(spawner.SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repoDir,
		Prompt:      "echo spawned-ok && read x && echo got-$x",
		UseWorktree: &useWT,
	})
	if err != nil {
		t.Fatal(err)
	}
	resSpawn, err := http.Post(ts.URL+"/api/spawn", "application/json", bytes.NewReader(spawnPayload))
	if err != nil {
		t.Fatal(err)
	}
	var run spawner.ManagedRun
	if err := json.NewDecoder(resSpawn.Body).Decode(&run); err != nil {
		resSpawn.Body.Close()
		t.Fatal(err)
	}
	resSpawn.Body.Close()
	if resSpawn.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/spawn status = %d, want 201 (run=%+v)", resSpawn.StatusCode, run)
	}
	if run.ID == "" || run.WorktreePath == "" || run.Branch == "" {
		t.Fatalf("expected run ID, worktree_path, and branch, got %+v", run)
	}
	if _, err := os.Stat(run.WorktreePath); err != nil {
		t.Fatalf("expected worktree directory %q to exist: %v", run.WorktreePath, err)
	}

	// 3. Verify GET /api/runs lists the spawned run and GET /api/runs/{id} returns it.
	resList, err := http.Get(ts.URL + "/api/runs")
	if err != nil {
		t.Fatal(err)
	}
	var listResp struct {
		Runs []spawner.ManagedRun `json:"runs"`
	}
	if err := json.NewDecoder(resList.Body).Decode(&listResp); err != nil {
		resList.Body.Close()
		t.Fatal(err)
	}
	resList.Body.Close()
	if resList.StatusCode != http.StatusOK || len(listResp.Runs) != 1 || listResp.Runs[0].ID != run.ID {
		t.Fatalf("unexpected GET /api/runs: status=%d resp=%+v", resList.StatusCode, listResp)
	}

	resGet, err := http.Get(ts.URL + "/api/runs/" + run.ID)
	if err != nil {
		t.Fatal(err)
	}
	var gotRun spawner.ManagedRun
	if err := json.NewDecoder(resGet.Body).Decode(&gotRun); err != nil {
		resGet.Body.Close()
		t.Fatal(err)
	}
	resGet.Body.Close()
	if resGet.StatusCode != http.StatusOK || gotRun.ID != run.ID {
		t.Fatalf("unexpected GET /api/runs/{id}: status=%d run=%+v", resGet.StatusCode, gotRun)
	}

	// 4. Poll GET /api/runs/{id}/output until "spawned-ok" appears.
	var nextSince int
	foundSpawned := false
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resOut, err := http.Get(fmt.Sprintf("%s/api/runs/%s/output?since=%d", ts.URL, run.ID, nextSince))
		if err != nil {
			t.Fatal(err)
		}
		var chunk spawner.OutputChunk
		if err := json.NewDecoder(resOut.Body).Decode(&chunk); err != nil {
			resOut.Body.Close()
			t.Fatal(err)
		}
		resOut.Body.Close()
		if resOut.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/runs/{id}/output status = %d, want 200", resOut.StatusCode)
		}
		nextSince = chunk.NextIndex
		for _, line := range chunk.Lines {
			if strings.Contains(line, "spawned-ok") {
				foundSpawned = true
			}
		}
		if foundSpawned {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !foundSpawned {
		t.Fatal("timed out waiting for 'spawned-ok' in GET /api/runs/{id}/output")
	}

	// 5. Send stdin input via POST /api/runs/{id}/input and wait for "got-hello" and status "exited".
	resIn, err := http.Post(ts.URL+"/api/runs/"+run.ID+"/input", "application/json", strings.NewReader(`{"text":"hello"}`))
	if err != nil {
		t.Fatal(err)
	}
	var inResp struct {
		OK bool `json:"ok"`
	}
	if err := json.NewDecoder(resIn.Body).Decode(&inResp); err != nil {
		resIn.Body.Close()
		t.Fatal(err)
	}
	resIn.Body.Close()
	if resIn.StatusCode != http.StatusOK || !inResp.OK {
		t.Fatalf("unexpected POST /api/runs/{id}/input: status=%d resp=%+v", resIn.StatusCode, inResp)
	}

	foundHello := false
	exited := false
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		resOut, err := http.Get(fmt.Sprintf("%s/api/runs/%s/output?since=%d", ts.URL, run.ID, nextSince))
		if err != nil {
			t.Fatal(err)
		}
		var chunk spawner.OutputChunk
		if err := json.NewDecoder(resOut.Body).Decode(&chunk); err != nil {
			resOut.Body.Close()
			t.Fatal(err)
		}
		resOut.Body.Close()
		nextSince = chunk.NextIndex
		for _, line := range chunk.Lines {
			if strings.Contains(line, "got-hello") {
				foundHello = true
			}
		}
		if chunk.Status == spawner.StatusExited {
			exited = true
		}
		if foundHello && exited {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !foundHello || !exited {
		t.Fatalf("expected 'got-hello' and status=%q, got foundHello=%v exited=%v", spawner.StatusExited, foundHello, exited)
	}

	// 6. Cleanup worktree and delete branch via POST /api/runs/{id}/cleanup.
	resClean, err := http.Post(ts.URL+"/api/runs/"+run.ID+"/cleanup", "application/json", strings.NewReader(`{"delete_branch":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var cleanRes spawner.CleanupResult
	if err := json.NewDecoder(resClean.Body).Decode(&cleanRes); err != nil {
		resClean.Body.Close()
		t.Fatal(err)
	}
	resClean.Body.Close()
	if resClean.StatusCode != http.StatusOK || !cleanRes.OK {
		t.Fatalf("unexpected POST /api/runs/{id}/cleanup: status=%d res=%+v", resClean.StatusCode, cleanRes)
	}
	if _, err := os.Stat(run.WorktreePath); !os.IsNotExist(err) {
		t.Fatalf("expected worktree %q to be removed, stat err=%v", run.WorktreePath, err)
	}

	// 7. Verify unknown run returns 404 and invalid spawn returns 400.
	res404, err := http.Get(ts.URL + "/api/runs/nonexistent-run")
	if err != nil {
		t.Fatal(err)
	}
	res404.Body.Close()
	if res404.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown run, got %d", res404.StatusCode)
	}

	resBadSpawn, err := http.Post(ts.URL+"/api/spawn", "application/json", strings.NewReader(`{"agent_kind":"custom"}`))
	if err != nil {
		t.Fatal(err)
	}
	resBadSpawn.Body.Close()
	if resBadSpawn.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid /api/spawn, got %d", resBadSpawn.StatusCode)
	}
}

func TestServerPlaybooksAutomationPRCIAndShareMode(t *testing.T) {
	// Initialize a real temp git repository (no origin remote -> tests graceful PR/CI fallback).
	repoDir := filepath.Join(t.TempDir(), "v2-repo")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repoDir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
		}
	}
	runGit("init")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(repoDir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "main.go")
	runGit("commit", "-m", "initial commit")

	st := store.New()
	srv := New(st, nil, web.Assets, "127.0.0.1:0")
	defer srv.Shutdown()

	rulesPath := filepath.Join(t.TempDir(), "rules.json")
	if err := srv.SetRulesFile(rulesPath); err != nil {
		t.Fatalf("SetRulesFile failed: %v", err)
	}
	srv.SetShareConfig("share-secret-42", false)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. GET /api/playbooks returns built-in templates.
	resPB, err := http.Get(ts.URL + "/api/playbooks")
	if err != nil {
		t.Fatal(err)
	}
	var pbList struct {
		Templates []playbooks.PlaybookTemplate `json:"templates"`
	}
	if err := json.NewDecoder(resPB.Body).Decode(&pbList); err != nil {
		resPB.Body.Close()
		t.Fatal(err)
	}
	resPB.Body.Close()
	if resPB.StatusCode != http.StatusOK || len(pbList.Templates) < 4 {
		t.Fatalf("expected >= 4 built-in playbooks, got status=%d count=%d", resPB.StatusCode, len(pbList.Templates))
	}

	// 2. POST /api/playbooks/launch with a fast 2-step custom DAG pipeline.
	launchBody, _ := json.Marshal(playbooks.LaunchRequest{
		RepoPath: repoDir,
		Goal:     "hello-dag",
		Custom: &playbooks.PlaybookTemplate{
			ID:          "test-dag",
			Name:        "Test DAG",
			Description: "Two-step test pipeline",
			Mode:        "pipeline",
			Steps: []playbooks.PlaybookStep{
				{ID: "step1", Name: "Producer", AgentKind: model.KindCustom, Prompt: "echo step1-{{goal}}", UseWorktree: false},
				{ID: "step2", Name: "Consumer", AgentKind: model.KindCustom, Prompt: "echo step2-done", DependsOn: []string{"step1"}, UseWorktree: false},
			},
		},
	})
	resLaunch, err := http.Post(ts.URL+"/api/playbooks/launch", "application/json", bytes.NewReader(launchBody))
	if err != nil {
		t.Fatal(err)
	}
	var pbExec playbooks.PlaybookExecution
	if err := json.NewDecoder(resLaunch.Body).Decode(&pbExec); err != nil {
		resLaunch.Body.Close()
		t.Fatal(err)
	}
	resLaunch.Body.Close()
	if resLaunch.StatusCode != http.StatusCreated || pbExec.ID == "" {
		t.Fatalf("POST /api/playbooks/launch status=%d exec=%+v", resLaunch.StatusCode, pbExec)
	}

	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		r, err := http.Get(ts.URL + "/api/playbooks/runs/" + pbExec.ID)
		if err != nil {
			t.Fatal(err)
		}
		_ = json.NewDecoder(r.Body).Decode(&pbExec)
		r.Body.Close()
		if pbExec.Status == playbooks.StatusCompleted || pbExec.Status == playbooks.StatusFailed {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if pbExec.Status != playbooks.StatusCompleted {
		t.Fatalf("expected playbook execution to complete, got %+v", pbExec)
	}

	resRunsList, err := http.Get(ts.URL + "/api/playbooks/runs")
	if err != nil {
		t.Fatal(err)
	}
	var runsListResp struct {
		Executions []playbooks.PlaybookExecution `json:"executions"`
	}
	_ = json.NewDecoder(resRunsList.Body).Decode(&runsListResp)
	resRunsList.Body.Close()
	if resRunsList.StatusCode != http.StatusOK || len(runsListResp.Executions) == 0 {
		t.Fatalf("expected playbook execution in GET /api/playbooks/runs, got status=%d resp=%+v", resRunsList.StatusCode, runsListResp)
	}

	// 3. Automation rules CRUD + live snapshot evaluation.
	rulePayload, _ := json.Marshal(automation.Rule{
		ID:          "rule-err-notify",
		Name:        "Alert on error",
		Enabled:     true,
		Trigger:     automation.TriggerOnError,
		Action:      automation.ActionNotify,
		CooldownSec: 5,
	})
	resRule, err := http.Post(ts.URL+"/api/automation/rules", "application/json", bytes.NewReader(rulePayload))
	if err != nil {
		t.Fatal(err)
	}
	var savedRule automation.Rule
	_ = json.NewDecoder(resRule.Body).Decode(&savedRule)
	resRule.Body.Close()
	if resRule.StatusCode != http.StatusOK || savedRule.ID != "rule-err-notify" {
		t.Fatalf("POST /api/automation/rules status=%d rule=%+v", resRule.StatusCode, savedRule)
	}

	// Trigger error state in store so background automation loop records a RuleEvent.
	st.UpsertAgent(model.Agent{
		ID:             "err-agent-1",
		Name:           "Claude · secret-proj",
		Kind:           model.KindClaude,
		State:          model.StateError,
		PID:            42424,
		Workspace:      "/home/alice/secret-proj",
		TranscriptPath: "/home/alice/.claude/session.jsonl",
		CurrentAction:  "Failed with token sk-ant-api03-secretvalue12345",
		LastActivityAt: time.Now(),
	})

	var autoEvents []automation.RuleEvent
	evDeadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(evDeadline) {
		r, err := http.Get(ts.URL + "/api/automation/events")
		if err != nil {
			t.Fatal(err)
		}
		var evResp struct {
			Events []automation.RuleEvent `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&evResp)
		r.Body.Close()
		autoEvents = evResp.Events
		if len(autoEvents) > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(autoEvents) == 0 || autoEvents[0].RuleID != "rule-err-notify" {
		t.Fatalf("expected automation rule-err-notify event, got %+v", autoEvents)
	}

	delRuleReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/automation/rules/rule-err-notify", nil)
	resDelRule, err := http.DefaultClient.Do(delRuleReq)
	if err != nil {
		t.Fatal(err)
	}
	resDelRule.Body.Close()
	if resDelRule.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/automation/rules/rule-err-notify status=%d, want 200", resDelRule.StatusCode)
	}

	// 4. Spawner PR/CI endpoints on a worktree run.
	useWT := true
	spBody, _ := json.Marshal(spawner.SpawnRequest{
		AgentKind:   model.KindCustom,
		RepoPath:    repoDir,
		Prompt:      "echo pr-ready",
		UseWorktree: &useWT,
	})
	resSp, err := http.Post(ts.URL+"/api/spawn", "application/json", bytes.NewReader(spBody))
	if err != nil {
		t.Fatal(err)
	}
	var wtRun spawner.ManagedRun
	_ = json.NewDecoder(resSp.Body).Decode(&wtRun)
	resSp.Body.Close()
	if resSp.StatusCode != http.StatusCreated || wtRun.Branch == "" {
		t.Fatalf("POST /api/spawn status=%d run=%+v", resSp.StatusCode, wtRun)
	}

	resPR, err := http.Post(ts.URL+"/api/runs/"+wtRun.ID+"/pr", "application/json", strings.NewReader(`{"title":"feat: test pr"}`))
	if err != nil {
		t.Fatal(err)
	}
	var prRes spawner.PRResult
	_ = json.NewDecoder(resPR.Body).Decode(&prRes)
	resPR.Body.Close()
	if resPR.StatusCode != http.StatusOK || prRes.Branch != wtRun.Branch {
		t.Fatalf("POST /api/runs/{id}/pr status=%d res=%+v", resPR.StatusCode, prRes)
	}

	resCI, err := http.Get(ts.URL + "/api/runs/" + wtRun.ID + "/ci")
	if err != nil {
		t.Fatal(err)
	}
	var ciRes spawner.CIStatusResult
	_ = json.NewDecoder(resCI.Body).Decode(&ciRes)
	resCI.Body.Close()
	if resCI.StatusCode != http.StatusOK || ciRes.Branch != wtRun.Branch {
		t.Fatalf("GET /api/runs/{id}/ci status=%d res=%+v", resCI.StatusCode, ciRes)
	}

	resFix, err := http.Post(ts.URL+"/api/runs/"+wtRun.ID+"/fix-ci", "application/json", strings.NewReader(`{"failure_log":"unit test failed"}`))
	if err != nil {
		t.Fatal(err)
	}
	var fixRun spawner.ManagedRun
	_ = json.NewDecoder(resFix.Body).Decode(&fixRun)
	resFix.Body.Close()
	if resFix.StatusCode != http.StatusCreated || fixRun.ID == "" {
		t.Fatalf("POST /api/runs/{id}/fix-ci status=%d run=%+v", resFix.StatusCode, fixRun)
	}

	// 5. Share-token read-only mode redacts snapshot and blocks writes with 403.
	resShareSnap, err := http.Get(ts.URL + "/api/snapshot?token=share-secret-42")
	if err != nil {
		t.Fatal(err)
	}
	var shareSnap model.FleetSnapshot
	if err := json.NewDecoder(resShareSnap.Body).Decode(&shareSnap); err != nil {
		resShareSnap.Body.Close()
		t.Fatal(err)
	}
	resShareSnap.Body.Close()
	if resShareSnap.StatusCode != http.StatusOK || !shareSnap.ReadOnly {
		t.Fatalf("expected read_only=true on shared snapshot, got status=%d ro=%v", resShareSnap.StatusCode, shareSnap.ReadOnly)
	}
	foundRedacted := false
	for _, ag := range shareSnap.Agents {
		if ag.ID == "err-agent-1" {
			foundRedacted = true
			if ag.PID != 0 || ag.TranscriptPath != "" {
				t.Fatalf("expected PID and TranscriptPath redacted, got pid=%d tp=%q", ag.PID, ag.TranscriptPath)
			}
			if strings.Contains(ag.Workspace, "/home/alice") {
				t.Fatalf("expected home path redacted in workspace, got %q", ag.Workspace)
			}
			if strings.Contains(ag.CurrentAction, "sk-ant-api03") {
				t.Fatalf("expected API key redacted in CurrentAction, got %q", ag.CurrentAction)
			}
		}
	}
	if !foundRedacted {
		t.Fatal("expected err-agent-1 in shared snapshot")
	}

	// Mutating endpoints must return 403 Forbidden with share token.
	for _, path := range []string{"/api/spawn", "/api/playbooks/launch", "/api/automation/rules", "/api/demo"} {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path+"?token=share-secret-42", strings.NewReader(`{}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("expected 403 on shared POST %s, got %d", path, resp.StatusCode)
		}
	}

	// Remote non-loopback request without token must return 401 Unauthorized.
	rr := httptest.NewRecorder()
	remoteReq := httptest.NewRequest(http.MethodGet, "http://example.local/api/snapshot", nil)
	remoteReq.RemoteAddr = "203.0.113.10:54321"
	srv.Handler().ServeHTTP(rr, remoteReq)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for remote request without share token, got %d", rr.Code)
	}

	// Remote request with Bearer token succeeds in read-only mode.
	rr2 := httptest.NewRecorder()
	remoteAuthReq := httptest.NewRequest(http.MethodGet, "http://example.local/api/health", nil)
	remoteAuthReq.RemoteAddr = "203.0.113.10:54321"
	remoteAuthReq.Header.Set("Authorization", "Bearer share-secret-42")
	srv.Handler().ServeHTTP(rr2, remoteAuthReq)
	if rr2.Code != http.StatusOK || !strings.Contains(rr2.Body.String(), `"read_only":true`) {
		t.Fatalf("expected 200 read_only=true for remote Bearer share token, got code=%d body=%s", rr2.Code, rr2.Body.String())
	}
}
