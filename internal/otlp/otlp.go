package otlp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

// HookIngestor accepts normalized HookEvent payloads produced from OTLP spans.
type HookIngestor interface {
	IngestHook(h model.HookEvent) model.ActivityEvent
}

// IngestSummary reports how many spans were accepted or dropped from an OTLP request.
type IngestSummary struct {
	AcceptedSpans int `json:"accepted_spans"`
	DroppedSpans  int `json:"dropped_spans"`
}

// exportTraceServiceRequest models the OTLP/HTTP JSON trace export payload.
type exportTraceServiceRequest struct {
	ResourceSpans []resourceSpans `json:"resourceSpans"`
}

type resourceSpans struct {
	Resource   otlpResource `json:"resource"`
	ScopeSpans []scopeSpans `json:"scopeSpans"`
}

type otlpResource struct {
	Attributes []keyValue `json:"attributes"`
}

type scopeSpans struct {
	Spans []otlpSpan `json:"spans"`
}

type otlpSpan struct {
	TraceID           string       `json:"traceId"`
	SpanID            string       `json:"spanId"`
	ParentSpanID      string       `json:"parentSpanId"`
	Name              string       `json:"name"`
	StartTimeUnixNano otlpUint64   `json:"startTimeUnixNano"`
	EndTimeUnixNano   otlpUint64   `json:"endTimeUnixNano"`
	Attributes        []keyValue   `json:"attributes"`
	Status            otlpStatus   `json:"status"`
}

type otlpStatus struct {
	Code    otlpStatusCode `json:"code"`
	Message string         `json:"message"`
}

type keyValue struct {
	Key   string   `json:"key"`
	Value anyValue `json:"value"`
}

type anyValue struct {
	StringValue *string    `json:"stringValue,omitempty"`
	IntValue    *otlpInt64 `json:"intValue,omitempty"`
	DoubleValue *float64   `json:"doubleValue,omitempty"`
	BoolValue   *bool      `json:"boolValue,omitempty"`
}

// otlpUint64 unmarshals both OTLP JSON string-encoded uint64s and numeric JSON integers.
type otlpUint64 uint64

func (u *otlpUint64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*u = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if unq == "" {
			*u = 0
			return nil
		}
		v, err := strconv.ParseUint(unq, 10, 64)
		if err != nil {
			return err
		}
		*u = otlpUint64(v)
		return nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return err
	}
	*u = otlpUint64(v)
	return nil
}

// otlpInt64 unmarshals both string-encoded and numeric int64 values.
type otlpInt64 int64

func (i *otlpInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*i = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if unq == "" {
			*i = 0
			return nil
		}
		v, err := strconv.ParseInt(unq, 10, 64)
		if err != nil {
			return err
		}
		*i = otlpInt64(v)
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*i = otlpInt64(v)
	return nil
}

// otlpStatusCode unmarshals both numeric status codes (0, 1, 2) and proto enum strings.
type otlpStatusCode int

const (
	statusCodeUnset otlpStatusCode = 0
	statusCodeOK    otlpStatusCode = 1
	statusCodeError otlpStatusCode = 2
)

func (c *otlpStatusCode) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*c = statusCodeUnset
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		switch strings.ToUpper(strings.TrimSpace(unq)) {
		case "STATUS_CODE_ERROR", "ERROR":
			*c = statusCodeError
		case "STATUS_CODE_OK", "OK":
			*c = statusCodeOK
		default:
			*c = statusCodeUnset
		}
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return err
	}
	*c = otlpStatusCode(v)
	return nil
}

// IngestHTTPJSON parses a standard OTLP/HTTP JSON ExportTraceServiceRequest payload,
// converts each valid span into a model.HookEvent, and forwards it to ingestor.
func IngestHTTPJSON(body []byte, ingestor HookIngestor) (IngestSummary, error) {
	if ingestor == nil {
		return IngestSummary{}, errors.New("ingestor must not be nil")
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return IngestSummary{}, errors.New("empty OTLP payload")
	}

	var req exportTraceServiceRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return IngestSummary{}, fmt.Errorf("invalid OTLP JSON payload: %w", err)
	}

	var summary IngestSummary
	for _, rs := range req.ResourceSpans {
		resAttrs := attrMap(rs.Resource.Attributes)
		for _, ss := range rs.ScopeSpans {
			for _, span := range ss.Spans {
				hook, ok := spanToHookEvent(span, resAttrs)
				if !ok {
					summary.DroppedSpans++
					continue
				}
				ingestor.IngestHook(hook)
				summary.AcceptedSpans++
			}
		}
	}

	return summary, nil
}

func spanToHookEvent(span otlpSpan, resAttrs map[string]anyValue) (model.HookEvent, bool) {
	attrs := mergeAttrs(resAttrs, span.Attributes)

	spanName := strings.TrimSpace(span.Name)
	tool := firstString(attrs, "tool.name", "gen_ai.tool.name")
	if spanName == "" && span.TraceID == "" && tool == "" {
		return model.HookEvent{}, false
	}

	agentName := firstString(attrs, "agent.name", "service.name")
	if agentName == "" {
		agentName = "OTLP Agent"
	}

	agentID := firstString(attrs, "agent.id", "session.id")
	if agentID == "" {
		agentID = strings.TrimSpace(span.TraceID)
	}
	if agentID == "" {
		agentID = strings.TrimSpace(span.SpanID)
	}
	if agentID == "" {
		return model.HookEvent{}, false
	}

	sessionID := firstString(attrs, "session.id")
	if sessionID == "" {
		sessionID = strings.TrimSpace(span.TraceID)
	}

	agentKind := resolveAgentKind(firstString(attrs, "agent.kind"), agentName)
	modelName := firstString(attrs, "gen_ai.request.model", "gen_ai.response.model", "llm.model")
	workspace := firstString(attrs, "workspace", "project.workspace", "process.working_directory", "cwd")
	filePath := firstString(attrs, "code.filepath", "file.path", "tool.file_path")

	inputTokens := firstInt(attrs, "gen_ai.usage.input_tokens", "llm.usage.prompt_tokens")
	outputTokens := firstInt(attrs, "gen_ai.usage.output_tokens", "llm.usage.completion_tokens")
	cacheRead := firstInt(attrs, "gen_ai.usage.cache_read_input_tokens")

	var tokens *model.TokenUsage
	if inputTokens > 0 || outputTokens > 0 || cacheRead > 0 {
		tokens = &model.TokenUsage{
			Input:     inputTokens,
			Output:    outputTokens,
			CacheRead: cacheRead,
		}
	}

	// Subagent detection
	isSubagentAttr, hasSubagentAttr := getBool(attrs, "agent.is_subagent")
	parentAttr := firstString(attrs, "agent.parent_id")
	isSubagent := false
	parentID := ""
	if span.ParentSpanID != "" && ((hasSubagentAttr && isSubagentAttr) || strings.Contains(strings.ToLower(spanName), "subagent") || parentAttr != "") {
		isSubagent = true
		parentID = parentAttr
		if parentID == "" {
			parentID = span.ParentSpanID
		}
	} else if hasSubagentAttr && isSubagentAttr {
		isSubagent = true
		parentID = parentAttr
	}
	parentName := firstString(attrs, "agent.parent_name")
	role := firstString(attrs, "agent.role")

	// Latency computation from nanosecond timestamps
	var durationMs int64
	if span.StartTimeUnixNano > 0 && span.EndTimeUnixNano >= span.StartTimeUnixNano {
		durationMs = int64((span.EndTimeUnixNano - span.StartTimeUnixNano) / 1_000_000)
	}

	// Determine state, event type, and error text
	var state model.AgentState
	var eventType string
	var errMsg string

	if span.Status.Code == statusCodeError {
		state = model.StateError
		eventType = "error"
		errMsg = strings.TrimSpace(span.Status.Message)
		if errMsg == "" {
			errMsg = firstString(attrs, "exception.message", "error.message")
		}
		if errMsg == "" {
			errMsg = spanName
		}
	} else {
		state, eventType = inferStateAndType(spanName, tool, filePath, modelName, tokens != nil)
	}

	summary := spanName
	if summary == "" && tool != "" {
		summary = "tool: " + tool
	}
	if summary == "" {
		summary = "otlp span"
	}

	detail := buildDetail(span.TraceID, span.SpanID, durationMs, span.Status.Message)

	return model.HookEvent{
		AgentID:    agentID,
		AgentName:  agentName,
		AgentKind:  agentKind,
		State:      state,
		Model:      modelName,
		Workspace:  workspace,
		Type:       eventType,
		Tool:       tool,
		Summary:    summary,
		Detail:     detail,
		FilePath:   filePath,
		Tokens:     tokens,
		IsSubagent: isSubagent,
		ParentID:   parentID,
		ParentName: parentName,
		Role:       role,
		SessionID:  sessionID,
		Error:      errMsg,
	}, true
}

func inferStateAndType(spanName, tool, filePath, modelName string, hasTokens bool) (model.AgentState, string) {
	lowerTool := strings.ToLower(tool)
	lowerName := strings.ToLower(spanName)

	if lowerTool != "" {
		switch {
		case containsAny(lowerTool, "bash", "shell", "exec", "command", "terminal", "run"):
			return model.StateRunningCmd, "command"
		case containsAny(lowerTool, "read", "grep", "glob", "search", "find", "list", "view"):
			return model.StateReading, "file_read"
		case containsAny(lowerTool, "edit", "write", "patch", "create", "replace", "delete"):
			return model.StateCoding, "file_edit"
		default:
			return model.StateCoding, "tool_call"
		}
	}

	if filePath != "" {
		return model.StateCoding, "file_edit"
	}

	if modelName != "" || hasTokens || containsAny(lowerName, "llm", "chat", "generate", "completion", "think", "reason") {
		return model.StateThinking, "thinking"
	}

	return model.StateCoding, "tool_call"
}

func resolveAgentKind(explicit, name string) model.AgentKind {
	if explicit != "" {
		if k, ok := matchAgentKind(explicit); ok {
			return k
		}
	}
	if k, ok := matchAgentKind(name); ok {
		return k
	}
	return model.KindCustom
}

func matchAgentKind(s string) (model.AgentKind, bool) {
	l := strings.ToLower(strings.TrimSpace(s))
	switch {
	case strings.Contains(l, "claude"):
		return model.KindClaude, true
	case strings.Contains(l, "codex"):
		return model.KindCodex, true
	case strings.Contains(l, "antigravity"), l == "agy", strings.HasPrefix(l, "agy-"):
		return model.KindAntigravity, true
	case strings.Contains(l, "gemini"):
		return model.KindGemini, true
	case strings.Contains(l, "opencode"):
		return model.KindOpenCode, true
	case strings.Contains(l, "aider"):
		return model.KindAider, true
	case strings.Contains(l, "cursor"):
		return model.KindCursor, true
	case strings.Contains(l, "windsurf"):
		return model.KindWindsurf, true
	case strings.Contains(l, "copilot"):
		return model.KindCopilot, true
	default:
		return model.KindCustom, false
	}
}

func buildDetail(traceID, spanID string, durationMs int64, statusMsg string) string {
	var parts []string
	if durationMs > 0 {
		parts = append(parts, fmt.Sprintf("duration=%dms", durationMs))
	}
	if traceID != "" {
		parts = append(parts, "trace="+traceID)
	}
	if spanID != "" {
		parts = append(parts, "span="+spanID)
	}
	if msg := strings.TrimSpace(statusMsg); msg != "" {
		parts = append(parts, "status="+msg)
	}
	return strings.Join(parts, " ")
}

func attrMap(attrs []keyValue) map[string]anyValue {
	m := make(map[string]anyValue, len(attrs))
	for _, kv := range attrs {
		if kv.Key != "" {
			m[kv.Key] = kv.Value
		}
	}
	return m
}

func mergeAttrs(base map[string]anyValue, override []keyValue) map[string]anyValue {
	m := make(map[string]anyValue, len(base)+len(override))
	for k, v := range base {
		m[k] = v
	}
	for _, kv := range override {
		if kv.Key != "" {
			m[kv.Key] = kv.Value
		}
	}
	return m
}

func firstString(attrs map[string]anyValue, keys ...string) string {
	for _, k := range keys {
		v, ok := attrs[k]
		if !ok {
			continue
		}
		if v.StringValue != nil {
			if s := strings.TrimSpace(*v.StringValue); s != "" {
				return s
			}
		}
	}
	return ""
}

func firstInt(attrs map[string]anyValue, keys ...string) int64 {
	for _, k := range keys {
		v, ok := attrs[k]
		if !ok {
			continue
		}
		if v.IntValue != nil {
			return int64(*v.IntValue)
		}
		if v.DoubleValue != nil {
			return int64(*v.DoubleValue)
		}
		if v.StringValue != nil {
			if n, err := strconv.ParseInt(strings.TrimSpace(*v.StringValue), 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}

func getBool(attrs map[string]anyValue, key string) (bool, bool) {
	v, ok := attrs[key]
	if !ok {
		return false, false
	}
	if v.BoolValue != nil {
		return *v.BoolValue, true
	}
	if v.StringValue != nil {
		b, err := strconv.ParseBool(strings.TrimSpace(*v.StringValue))
		if err == nil {
			return b, true
		}
	}
	return false, false
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
