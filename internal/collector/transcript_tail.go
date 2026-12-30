package collector

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

const (
	defaultTranscriptLimit    = 40
	maxTranscriptLimit        = 100
	maxTranscriptTailBytes    = 256 * 1024
	maxGeminiTranscriptBytes  = 16 * 1024 * 1024
	maxTranscriptContentChars = 900
)

// TailTranscript reads the tail of a local agent transcript file and returns up to limit
// normalized TranscriptEntry items in chronological order.
// For JSONL transcripts, it seeks to at most the last 256 KiB so multi-hundred-MB files tail in < 2ms.
func TailTranscript(path string, kind model.AgentKind, limit int) ([]model.TranscriptEntry, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("transcript path is empty")
	}
	if limit <= 0 {
		limit = defaultTranscriptLimit
	}
	if limit > maxTranscriptLimit {
		limit = maxTranscriptLimit
	}

	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	lowerPath := strings.ToLower(path)
	if kind == model.KindGemini || (kind == "" && strings.HasSuffix(lowerPath, ".json") && !strings.HasSuffix(lowerPath, ".jsonl")) {
		raw, readErr := io.ReadAll(io.LimitReader(f, maxGeminiTranscriptBytes))
		if readErr != nil {
			return nil, readErr
		}
		entries := parseGeminiTailFile(raw)
		return trimTailEntries(entries, limit), nil
	}

	size := info.Size()
	truncated := false
	if size > maxTranscriptTailBytes {
		if _, err := f.Seek(size-maxTranscriptTailBytes, io.SeekStart); err != nil {
			return nil, err
		}
		truncated = true
	}

	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if truncated {
		idx := bytes.IndexByte(raw, '\n')
		if idx < 0 {
			return []model.TranscriptEntry{}, nil
		}
		raw = raw[idx+1:]
	}

	lines := bytes.Split(raw, []byte("\n"))
	entries := make([]model.TranscriptEntry, 0, minInt(len(lines), limit))
	for _, lineBytes := range lines {
		line := bytes.TrimSpace(lineBytes)
		if len(line) == 0 {
			continue
		}
		switch kind {
		case model.KindClaude:
			entries = append(entries, parseClaudeTailLine(line)...)
		case model.KindCodex:
			entries = append(entries, parseCodexTailLine(line)...)
		case model.KindAntigravity:
			entries = append(entries, parseAntigravityTailLine(line)...)
		default:
			entries = append(entries, parseAutoTailLine(line)...)
		}
	}

	return trimTailEntries(entries, limit), nil
}

func trimTailEntries(entries []model.TranscriptEntry, limit int) []model.TranscriptEntry {
	if len(entries) > limit {
		entries = entries[len(entries)-limit:]
	}
	if entries == nil {
		return []model.TranscriptEntry{}
	}
	return entries
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func parseAutoTailLine(line []byte) []model.TranscriptEntry {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(line, &probe); err != nil {
		return nil
	}
	if _, ok := probe["payload"]; ok {
		return parseCodexTailLine(line)
	}
	if _, ok := probe["message"]; ok {
		return parseClaudeTailLine(line)
	}
	return parseAntigravityTailLine(line)
}

// --- Claude Code JSONL tail parser ---

type claudeTailLine struct {
	Type              string    `json:"type"`
	Timestamp         time.Time `json:"timestamp"`
	IsAPIErrorMessage bool      `json:"isApiErrorMessage"`
	Message           *struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeTailBlock struct {
	Type     string                 `json:"type"`
	Text     string                 `json:"text"`
	Thinking string                 `json:"thinking"`
	Name     string                 `json:"name"`
	Input    map[string]interface{} `json:"input"`
	IsError  bool                   `json:"is_error"`
	Content  json.RawMessage        `json:"content"`
}

func parseClaudeTailLine(line []byte) []model.TranscriptEntry {
	var rec claudeTailLine
	if err := json.Unmarshal(line, &rec); err != nil {
		return nil
	}

	var out []model.TranscriptEntry
	if rec.IsAPIErrorMessage {
		msg := "Claude API error"
		if rec.Message != nil {
			if txt := extractRawTextPreserveNewlines(rec.Message.Content); txt != "" {
				msg = txt
			}
		}
		out = append(out, model.TranscriptEntry{
			Timestamp: rec.Timestamp,
			Role:      "error",
			Title:     "API Error",
			Content:   truncateTranscriptContent(msg, maxTranscriptContentChars),
		})
		return out
	}

	if rec.Message == nil {
		return nil
	}

	msgRole := strings.ToLower(strings.TrimSpace(rec.Message.Role))
	if msgRole == "" {
		msgRole = strings.ToLower(strings.TrimSpace(rec.Type))
	}
	if msgRole != "assistant" && msgRole != "user" {
		return nil
	}

	rawContent := bytes.TrimSpace(rec.Message.Content)
	if len(rawContent) == 0 {
		return nil
	}

	if rawContent[0] == '"' {
		var text string
		if err := json.Unmarshal(rawContent, &text); err == nil {
			text = strings.TrimSpace(text)
			if text != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      msgRole,
					Content:   truncateTranscriptContent(text, maxTranscriptContentChars),
				})
			}
		}
		return out
	}

	if rawContent[0] != '[' {
		return nil
	}

	var blocks []claudeTailBlock
	if err := json.Unmarshal(rawContent, &blocks); err != nil {
		return nil
	}

	for _, b := range blocks {
		switch b.Type {
		case "text":
			txt := strings.TrimSpace(b.Text)
			if txt == "" {
				continue
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      msgRole,
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		case "thinking":
			txt := strings.TrimSpace(b.Thinking)
			if txt == "" {
				txt = strings.TrimSpace(b.Text)
			}
			if txt == "" {
				continue
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "thinking",
				Title:     "Thinking",
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		case "tool_use":
			tool := strings.TrimSpace(b.Name)
			if tool == "" {
				continue
			}
			title := summarizeToolCall(tool, b.Input, extractArgPath(b.Input))
			content := formatToolArgsContent(b.Input, nil)
			if content == "" {
				content = title
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "tool",
				Tool:      tool,
				Title:     title,
				Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
			})
		case "tool_result":
			txt := extractRawTextPreserveNewlines(b.Content)
			if txt == "" && !b.IsError {
				continue
			}
			role := "output"
			title := "Tool Output"
			if b.IsError {
				role = "error"
				title = "Tool Error"
				if txt == "" {
					txt = "Tool execution failed"
				}
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      role,
				Title:     title,
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		}
	}
	return out
}

// --- Codex CLI rollout JSONL tail parser ---

func parseCodexTailLine(line []byte) []model.TranscriptEntry {
	var rec codexEntry
	if err := json.Unmarshal(line, &rec); err != nil {
		return nil
	}
	if len(rec.Payload) == 0 {
		return nil
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(rec.Payload, &payload); err != nil || payload == nil {
		return nil
	}

	var out []model.TranscriptEntry
	switch rec.Type {
	case "response_item", "":
		pType, _ := payload["type"].(string)
		switch pType {
		case "message":
			role, _ := payload["role"].(string)
			role = strings.ToLower(strings.TrimSpace(role))
			if role != "assistant" && role != "user" {
				return nil
			}
			txt := extractInterfaceText(payload["content"])
			if txt == "" {
				return nil
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      role,
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		case "function_call", "custom_tool_call":
			tool, _ := payload["name"].(string)
			if tool == "" {
				if pType == "custom_tool_call" {
					tool = "apply_patch"
				} else {
					tool = "shell"
				}
			}
			var argsMap map[string]interface{}
			var rawFallback string
			if rawArgs, ok := payload["arguments"].(string); ok && strings.TrimSpace(rawArgs) != "" {
				rawFallback = rawArgs
				_ = json.Unmarshal([]byte(rawArgs), &argsMap)
			}
			if inputStr, ok := payload["input"].(string); ok && strings.TrimSpace(inputStr) != "" {
				if rawFallback == "" {
					rawFallback = inputStr
				}
			}
			filePath := extractArgPath(argsMap)
			if filePath == "" && rawFallback != "" {
				if paths := extractApplyPatchPaths(rawFallback); len(paths) > 0 {
					filePath = paths[0]
				}
			}
			title := summarizeToolCall(tool, argsMap, filePath)
			content := formatToolArgsContent(argsMap, nil)
			if content == "" {
				content = strings.TrimSpace(rawFallback)
			}
			if content == "" {
				content = title
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "tool",
				Tool:      tool,
				Title:     title,
				Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
			})
		case "local_shell_call":
			var cmdStr string
			if action, ok := payload["action"].(map[string]interface{}); ok {
				switch cmdVal := action["command"].(type) {
				case []interface{}:
					parts := make([]string, 0, len(cmdVal))
					for _, p := range cmdVal {
						if ps, ok := p.(string); ok {
							parts = append(parts, ps)
						}
					}
					cmdStr = strings.Join(parts, " ")
				case string:
					cmdStr = cmdVal
				}
			}
			title := "shell"
			if cmdStr != "" {
				title = fmt.Sprintf("shell: %s", truncateStr(cmdStr, 60))
			}
			content := cmdStr
			if content == "" {
				content = title
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "tool",
				Tool:      "shell",
				Title:     title,
				Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
			})
		case "function_call_output", "custom_tool_call_output":
			outStr, _ := payload["output"].(string)
			outStr = strings.TrimSpace(outStr)
			errSummary, exitCode, isErr := detectCodexOutputError(payload)
			if isErr {
				content := outStr
				if content == "" {
					content = errSummary
				}
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      "error",
					Title:     "Tool Error",
					Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
					ExitCode:  exitCode,
				})
			} else if outStr != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      "output",
					Title:     "Tool Output",
					Content:   truncateTranscriptContent(outStr, maxTranscriptContentChars),
					ExitCode:  exitCode,
				})
			}
		case "reasoning":
			txt := extractInterfaceText(payload["summary"])
			if txt == "" {
				txt = extractInterfaceText(payload["content"])
			}
			if txt == "" {
				if s, ok := payload["text"].(string); ok {
					txt = strings.TrimSpace(s)
				}
			}
			if txt == "" {
				txt = "Reasoning..."
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "thinking",
				Title:     "Reasoning",
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		}
	case "event_msg":
		evType, _ := payload["type"].(string)
		switch evType {
		case "user_message":
			if msg, ok := payload["message"].(string); ok && strings.TrimSpace(msg) != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      "user",
					Content:   truncateTranscriptContent(msg, maxTranscriptContentChars),
				})
			}
		case "agent_message":
			if msg, ok := payload["message"].(string); ok && strings.TrimSpace(msg) != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      "assistant",
					Content:   truncateTranscriptContent(msg, maxTranscriptContentChars),
				})
			}
		case "agent_reasoning":
			if txt, ok := payload["text"].(string); ok && strings.TrimSpace(txt) != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: rec.Timestamp,
					Role:      "thinking",
					Title:     "Reasoning",
					Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
				})
			}
		case "error", "stream_error":
			msg, _ := payload["message"].(string)
			if msg == "" {
				msg, _ = payload["error"].(string)
			}
			if msg == "" {
				msg = "Codex stream error"
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: rec.Timestamp,
				Role:      "error",
				Title:     "Stream Error",
				Content:   truncateTranscriptContent(msg, maxTranscriptContentChars),
			})
		}
	}
	return out
}

// --- Antigravity JSONL tail parser ---

type agyTailEntry struct {
	Type         string          `json:"type"`
	Role         string          `json:"role"`
	Status       string          `json:"status"`
	Error        string          `json:"error"`
	CreatedAt    time.Time       `json:"created_at"`
	Timestamp    time.Time       `json:"timestamp"`
	Text         string          `json:"text"`
	Content      json.RawMessage `json:"content"`
	Thinking     string          `json:"thinking"`
	ExitCode     *int            `json:"exit_code"`
	Tool         string          `json:"tool"`
	ToolCalls    []struct {
		Name      string                 `json:"name"`
		Args      map[string]interface{} `json:"args"`
		Arguments json.RawMessage        `json:"arguments"`
		Input     map[string]interface{} `json:"input"`
	} `json:"tool_calls"`
	ToolResponse json.RawMessage `json:"tool_response"`
}

func parseAntigravityTailLine(line []byte) []model.TranscriptEntry {
	var rec agyTailEntry
	if err := json.Unmarshal(line, &rec); err != nil {
		return nil
	}

	ts := rec.Timestamp
	if ts.IsZero() {
		ts = rec.CreatedAt
	}

	var out []model.TranscriptEntry

	if strings.TrimSpace(rec.Thinking) != "" {
		out = append(out, model.TranscriptEntry{
			Timestamp: ts,
			Role:      "thinking",
			Title:     "Thinking",
			Content:   truncateTranscriptContent(rec.Thinking, maxTranscriptContentChars),
		})
	}

	body := strings.TrimSpace(rec.Text)
	if body == "" {
		body = extractRawTextPreserveNewlines(rec.Content)
	}

	role := normalizeAgyRole(rec.Role, rec.Type)
	if body != "" && role != "" {
		entry := model.TranscriptEntry{
			Timestamp: ts,
			Role:      role,
			Tool:      rec.Tool,
			Content:   truncateTranscriptContent(body, maxTranscriptContentChars),
			ExitCode:  rec.ExitCode,
		}
		if role == "error" {
			entry.Title = "Error"
		}
		out = append(out, entry)
	}

	for _, tc := range rec.ToolCalls {
		tool := strings.TrimSpace(tc.Name)
		if tool == "" {
			continue
		}
		args := tc.Args
		if args == nil && tc.Input != nil {
			args = tc.Input
		}
		if args == nil && len(tc.Arguments) > 0 {
			_ = json.Unmarshal(tc.Arguments, &args)
		}
		title := summarizeToolCall(tool, args, extractArgPath(args))
		content := formatToolArgsContent(args, tc.Arguments)
		if content == "" {
			content = title
		}
		out = append(out, model.TranscriptEntry{
			Timestamp: ts,
			Role:      "tool",
			Tool:      tool,
			Title:     title,
			Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
		})
	}

	emittedResponseErr := false
	if len(bytes.TrimSpace(rec.ToolResponse)) > 0 {
		respText := extractRawTextPreserveNewlines(rec.ToolResponse)
		if respText == "" {
			respText = strings.TrimSpace(string(rec.ToolResponse))
		}
		respRole := "output"
		respTitle := "Tool Output"
		if (rec.ExitCode != nil && *rec.ExitCode != 0) || rec.Status == "ERROR" || rec.Error != "" {
			respRole = "error"
			respTitle = "Tool Error"
			emittedResponseErr = true
		}
		if respText != "" {
			out = append(out, model.TranscriptEntry{
				Timestamp: ts,
				Role:      respRole,
				Tool:      rec.Tool,
				Title:     respTitle,
				Content:   truncateTranscriptContent(respText, maxTranscriptContentChars),
				ExitCode:  rec.ExitCode,
			})
		}
	}

	if !emittedResponseErr {
		if rec.Error != "" || rec.Status == "ERROR" || (rec.ExitCode != nil && *rec.ExitCode != 0) {
			if role != "error" {
				errMsg := strings.TrimSpace(rec.Error)
				if errMsg == "" && rec.ExitCode != nil && *rec.ExitCode != 0 {
					errMsg = fmt.Sprintf("Command exited with code %d", *rec.ExitCode)
				}
				if errMsg == "" {
					errMsg = "Agent error encountered"
				}
				out = append(out, model.TranscriptEntry{
					Timestamp: ts,
					Role:      "error",
					Tool:      rec.Tool,
					Title:     "Error",
					Content:   truncateTranscriptContent(errMsg, maxTranscriptContentChars),
					ExitCode:  rec.ExitCode,
				})
			}
		}
	}

	return out
}

func normalizeAgyRole(role, typ string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "assistant", "model":
		return "assistant"
	case "user":
		return "user"
	case "tool":
		return "tool"
	case "output", "tool_response":
		return "output"
	case "error":
		return "error"
	case "thinking":
		return "thinking"
	case "system":
		return ""
	}
	switch strings.ToUpper(strings.TrimSpace(typ)) {
	case "USER_INPUT", "USER_REQUEST":
		return "user"
	case "PLANNER_RESPONSE", "MODEL_RESPONSE", "ASSISTANT_MESSAGE":
		return "assistant"
	case "ERROR_MESSAGE":
		return "error"
	case "TOOL_RESPONSE":
		return "output"
	default:
		return ""
	}
}

// --- Gemini JSON tail parser ---

type geminiTailChat struct {
	Messages []struct {
		Timestamp time.Time       `json:"timestamp"`
		Type      string          `json:"type"`
		Content   json.RawMessage `json:"content"`
		ToolCalls []struct {
			Name   string                 `json:"name"`
			Args   map[string]interface{} `json:"args"`
			Status string                 `json:"status"`
			Result json.RawMessage        `json:"result"`
		} `json:"toolCalls"`
	} `json:"messages"`
}

func parseGeminiTailFile(raw []byte) []model.TranscriptEntry {
	var chat geminiTailChat
	if err := json.Unmarshal(raw, &chat); err != nil {
		return nil
	}

	var out []model.TranscriptEntry
	for _, msg := range chat.Messages {
		msgType := strings.ToLower(strings.TrimSpace(msg.Type))
		txt := extractRawTextPreserveNewlines(msg.Content)

		switch msgType {
		case "user":
			if txt != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: msg.Timestamp,
					Role:      "user",
					Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
				})
			}
		case "error":
			if txt == "" {
				txt = "Gemini CLI error"
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: msg.Timestamp,
				Role:      "error",
				Title:     "Error",
				Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
			})
		default:
			if txt != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: msg.Timestamp,
					Role:      "assistant",
					Content:   truncateTranscriptContent(txt, maxTranscriptContentChars),
				})
			}
		}

		for _, tc := range msg.ToolCalls {
			tool := strings.TrimSpace(tc.Name)
			if tool == "" {
				continue
			}
			title := summarizeToolCall(tool, tc.Args, extractArgPath(tc.Args))
			content := formatToolArgsContent(tc.Args, nil)
			if content == "" {
				content = title
			}
			out = append(out, model.TranscriptEntry{
				Timestamp: msg.Timestamp,
				Role:      "tool",
				Tool:      tool,
				Title:     title,
				Content:   truncateTranscriptContent(content, maxTranscriptContentChars),
			})

			isErr := strings.EqualFold(tc.Status, "error") || strings.EqualFold(tc.Status, "failed")
			resTxt := extractRawTextPreserveNewlines(tc.Result)
			if isErr {
				if resTxt == "" {
					resTxt = "Tool execution failed"
				}
				out = append(out, model.TranscriptEntry{
					Timestamp: msg.Timestamp,
					Role:      "error",
					Tool:      tool,
					Title:     "Tool Error",
					Content:   truncateTranscriptContent(resTxt, maxTranscriptContentChars),
				})
			} else if resTxt != "" {
				out = append(out, model.TranscriptEntry{
					Timestamp: msg.Timestamp,
					Role:      "output",
					Tool:      tool,
					Title:     "Tool Output",
					Content:   truncateTranscriptContent(resTxt, maxTranscriptContentChars),
				})
			}
		}
	}
	return out
}

// --- Shared formatting helpers ---

func extractRawTextPreserveNewlines(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var parts []struct {
		Text    string `json:"text"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(trimmed, &parts); err == nil {
		var collected []string
		for _, p := range parts {
			if t := strings.TrimSpace(p.Text); t != "" {
				collected = append(collected, t)
			} else if c := strings.TrimSpace(p.Content); c != "" {
				collected = append(collected, c)
			}
		}
		if len(collected) > 0 {
			return strings.Join(collected, "\n")
		}
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(trimmed, &obj); err == nil {
		for _, k := range []string{"text", "output", "content", "message", "error"} {
			if v, ok := obj[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
	}
	return ""
}

func extractInterfaceText(v interface{}) string {
	switch val := v.(type) {
	case string:
		return strings.TrimSpace(val)
	case []interface{}:
		var parts []string
		for _, item := range val {
			if s := extractInterfaceText(item); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, "\n")
	case map[string]interface{}:
		for _, k := range []string{"text", "output_text", "input_text", "content", "message"} {
			if s, ok := val[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func formatToolArgsContent(args map[string]interface{}, rawFallback json.RawMessage) string {
	if len(args) > 0 {
		for _, k := range []string{"CommandLine", "command", "cmd"} {
			if s, ok := args[k].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
		if fp := extractArgPath(args); fp != "" {
			if desc, ok := args["description"].(string); ok && strings.TrimSpace(desc) != "" {
				return fmt.Sprintf("%s — %s", fp, strings.TrimSpace(desc))
			}
			return fp
		}
		if encoded, err := json.Marshal(args); err == nil {
			return string(encoded)
		}
	}
	if len(rawFallback) > 0 {
		var s string
		if err := json.Unmarshal(rawFallback, &s); err == nil {
			return strings.TrimSpace(s)
		}
		return strings.TrimSpace(string(rawFallback))
	}
	return ""
}

func truncateTranscriptContent(s string, maxChars int) string {
	s = strings.TrimSpace(s)
	if maxChars < 2 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	return strings.TrimSpace(string(runes[:maxChars-1])) + "…"
}
