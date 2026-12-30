package otlp

import (
	"strings"
	"testing"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

type recordingIngestor struct {
	events []model.HookEvent
}

func (r *recordingIngestor) IngestHook(h model.HookEvent) model.ActivityEvent {
	r.events = append(r.events, h)
	return model.ActivityEvent{
		AgentID:   h.AgentID,
		AgentName: h.AgentName,
		AgentKind: h.AgentKind,
		Type:      h.Type,
		Tool:      h.Tool,
		Summary:   h.Summary,
		Detail:    h.Detail,
		FilePath:  h.FilePath,
	}
}

func TestIngestHTTPJSON_FullFixture(t *testing.T) {
	payload := `{
		"resourceSpans": [
			{
				"resource": {
					"attributes": [
						{ "key": "service.name", "value": { "stringValue": "claude-code" } },
						{ "key": "workspace", "value": { "stringValue": "/home/dev/myapp" } }
					]
				},
				"scopeSpans": [
					{
						"spans": [
							{
								"traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
								"spanId": "00f067aa0ba902b7",
								"name": "tool.edit_file",
								"startTimeUnixNano": "1710000000000000000",
								"endTimeUnixNano": "1710000000350000000",
								"attributes": [
									{ "key": "agent.id", "value": { "stringValue": "claude-lead-1" } },
									{ "key": "gen_ai.request.model", "value": { "stringValue": "claude-sonnet-4-5" } },
									{ "key": "gen_ai.usage.input_tokens", "value": { "intValue": "1200" } },
									{ "key": "gen_ai.usage.output_tokens", "value": { "intValue": 450 } },
									{ "key": "tool.name", "value": { "stringValue": "edit_file" } },
									{ "key": "code.filepath", "value": { "stringValue": "internal/server/http.go" } }
								],
								"status": { "code": 1 }
							},
							{
								"traceId": "4bf92f3577b34da6a3ce929d0e0e4736",
								"spanId": "11f067aa0ba902b8",
								"parentSpanId": "00f067aa0ba902b7",
								"name": "subagent.research",
								"startTimeUnixNano": 1710000001000000000,
								"endTimeUnixNano": 1710000001500000000,
								"attributes": [
									{ "key": "agent.name", "value": { "stringValue": "Research Worker" } },
									{ "key": "agent.is_subagent", "value": { "boolValue": true } },
									{ "key": "agent.parent_id", "value": { "stringValue": "claude-lead-1" } },
									{ "key": "agent.parent_name", "value": { "stringValue": "claude-code" } },
									{ "key": "agent.role", "value": { "stringValue": "Codebase Researcher" } },
									{ "key": "tool.name", "value": { "stringValue": "grep_search" } }
								],
								"status": { "code": "STATUS_CODE_OK" }
							},
							{
								"traceId": "9af92f3577b34da6a3ce929d0e0e9999",
								"spanId": "22f067aa0ba902b9",
								"name": "bash.run_tests",
								"startTimeUnixNano": "1710000002000000000",
								"endTimeUnixNano": "1710000002125000000",
								"attributes": [
									{ "key": "tool.name", "value": { "stringValue": "bash" } }
								],
								"status": { "code": 2, "message": "exit status 1" }
							},
							{
								"name": "",
								"traceId": "",
								"spanId": ""
							}
						]
					}
				]
			}
		]
	}`

	rec := &recordingIngestor{}
	summary, err := IngestHTTPJSON([]byte(payload), rec)
	if err != nil {
		t.Fatalf("IngestHTTPJSON failed: %v", err)
	}
	if summary.AcceptedSpans != 3 || summary.DroppedSpans != 1 {
		t.Fatalf("expected accepted=3 dropped=1, got %+v", summary)
	}
	if len(rec.events) != 3 {
		t.Fatalf("expected 3 ingested hooks, got %d", len(rec.events))
	}

	// Span 1: edit tool with tokens & latency
	e1 := rec.events[0]
	if e1.AgentID != "claude-lead-1" || e1.AgentName != "claude-code" || e1.AgentKind != model.KindClaude {
		t.Fatalf("unexpected span 1 identity: %+v", e1)
	}
	if e1.Model != "claude-sonnet-4-5" || e1.Tool != "edit_file" || e1.FilePath != "internal/server/http.go" {
		t.Fatalf("unexpected span 1 fields: %+v", e1)
	}
	if e1.Tokens == nil || e1.Tokens.Input != 1200 || e1.Tokens.Output != 450 {
		t.Fatalf("unexpected span 1 tokens: %+v", e1.Tokens)
	}
	if e1.State != model.StateCoding || e1.Type != "file_edit" {
		t.Fatalf("unexpected span 1 state/type: %s / %s", e1.State, e1.Type)
	}
	if !strings.Contains(e1.Detail, "duration=350ms") {
		t.Fatalf("expected duration=350ms in Detail, got %q", e1.Detail)
	}

	// Span 2: subagent span
	e2 := rec.events[1]
	if !e2.IsSubagent || e2.ParentID != "claude-lead-1" || e2.ParentName != "claude-code" || e2.Role != "Codebase Researcher" {
		t.Fatalf("unexpected subagent metadata: %+v", e2)
	}
	if e2.State != model.StateReading || e2.Type != "file_read" {
		t.Fatalf("expected reading/file_read for grep_search, got %s/%s", e2.State, e2.Type)
	}
	if !strings.Contains(e2.Detail, "duration=500ms") {
		t.Fatalf("expected duration=500ms in Detail, got %q", e2.Detail)
	}

	// Span 3: error span with traceId fallback for AgentID
	e3 := rec.events[2]
	if e3.AgentID != "9af92f3577b34da6a3ce929d0e0e9999" {
		t.Fatalf("expected traceId fallback AgentID, got %q", e3.AgentID)
	}
	if e3.State != model.StateError || e3.Type != "error" || e3.Error != "exit status 1" {
		t.Fatalf("unexpected error span mapping: %+v", e3)
	}
	if !strings.Contains(e3.Detail, "duration=125ms") {
		t.Fatalf("expected duration=125ms in Detail, got %q", e3.Detail)
	}
}

func TestIngestHTTPJSON_KindFallbackAndErrors(t *testing.T) {
	rec := &recordingIngestor{}

	if _, err := IngestHTTPJSON([]byte(`{}`), nil); err == nil {
		t.Fatalf("expected error for nil ingestor")
	}
	if _, err := IngestHTTPJSON([]byte(`   `), rec); err == nil {
		t.Fatalf("expected error for empty payload")
	}
	if _, err := IngestHTTPJSON([]byte(`not-json`), rec); err == nil {
		t.Fatalf("expected error for invalid JSON")
	}

	customPayload := `{
		"resourceSpans": [{
			"resource": { "attributes": [{ "key": "service.name", "value": { "stringValue": "my-custom-bot" } }] },
			"scopeSpans": [{
				"spans": [{
					"traceId": "abc123",
					"spanId": "def456",
					"name": "llm.generate",
					"attributes": [
						{ "key": "llm.model", "value": { "stringValue": "gpt-4o" } }
					],
					"status": { "code": "STATUS_CODE_ERROR" }
				}]
			}]
		}]
	}`

	summary, err := IngestHTTPJSON([]byte(customPayload), rec)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if summary.AcceptedSpans != 1 || len(rec.events) != 1 {
		t.Fatalf("expected 1 accepted span, got %+v", summary)
	}
	got := rec.events[0]
	if got.AgentKind != model.KindCustom {
		t.Fatalf("expected KindCustom fallback, got %q", got.AgentKind)
	}
	if got.Model != "gpt-4o" || got.State != model.StateError || got.Type != "error" {
		t.Fatalf("unexpected custom span event: %+v", got)
	}
}
