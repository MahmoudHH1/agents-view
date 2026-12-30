package hooks

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

const (
	defaultEndpoint = "http://127.0.0.1:7788"
	hookMarker      = "# agents-view"
)

var claudeHookEvents = []string{"PreToolUse", "PostToolUse", "Stop"}

// InstallResult describes the outcome of installing or previewing Claude Code hooks.
type InstallResult struct {
	SettingsPath string `json:"settings_path"`
	Endpoint     string `json:"endpoint"`
	Changed      bool   `json:"changed"`
	DryRun       bool   `json:"dry_run"`
	BackupPath   string `json:"backup_path,omitempty"`
	PreviewJSON  string `json:"preview_json,omitempty"`
}

// DefaultClaudeSettingsPath returns ~/.claude/settings.json for the current user.
func DefaultClaudeSettingsPath() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".claude", "settings.json")
	}
	return filepath.Join(home, ".claude", "settings.json")
}

// SnippetForShell returns a copy-pasteable shell snippet for sending events or OTLP traces
// to an Agents View server at endpoint.
func SnippetForShell(endpoint string) string {
	ep, err := normalizeEndpoint(endpoint)
	if err != nil {
		ep = defaultEndpoint
	}
	return fmt.Sprintf(`# Agents View hook & OTLP environment
export AGENTS_VIEW_ENDPOINT=%q
export OTEL_EXPORTER_OTLP_TRACES_ENDPOINT=%q

# Send a test hook event:
curl -sS -X POST %q \
  -H 'Content-Type: application/json' \
  -d '{"agent_id":"shell-test","agent_name":"Shell Test","agent_kind":"custom","type":"status","summary":"Connected to Agents View"}'
`, ep, ep+"/v1/traces", ep+"/api/events")
}

// InstallClaudeHooks reads settingsPath (or initializes {} if absent), preserves all unrelated
// keys and existing user hooks, and idempotently installs or updates Agents View hooks under
// PreToolUse, PostToolUse, and Stop.
func InstallClaudeHooks(settingsPath, endpoint string, dryRun bool) (InstallResult, error) {
	return InstallClaudeHooksWithOptions(settingsPath, endpoint, dryRun, false)
}

// InstallClaudeHooksWithOptions reads settingsPath (or initializes {} if absent), preserves all
// unrelated keys and existing user hooks, and idempotently installs or updates Agents View hooks
// under PreToolUse, PostToolUse, and Stop. When withApprovals is true, it also installs a
// PermissionRequest hook that forwards approval prompts to <endpoint>/api/approvals/request.
func InstallClaudeHooksWithOptions(settingsPath, endpoint string, dryRun, withApprovals bool) (InstallResult, error) {
	if strings.TrimSpace(settingsPath) == "" {
		settingsPath = DefaultClaudeSettingsPath()
	}

	ep, err := normalizeEndpoint(endpoint)
	if err != nil {
		return InstallResult{}, err
	}

	res := InstallResult{
		SettingsPath: settingsPath,
		Endpoint:     ep,
		DryRun:       dryRun,
	}

	var root map[string]any
	existed := false

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return res, fmt.Errorf("read settings %q: %w", settingsPath, err)
		}
		root = make(map[string]any)
	} else {
		existed = true
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "" {
			root = make(map[string]any)
		} else {
			if err := json.Unmarshal(raw, &root); err != nil {
				return res, fmt.Errorf("parse settings JSON %q: %w", settingsPath, err)
			}
			if root == nil {
				root = make(map[string]any)
			}
		}
	}

	hooksObj, err := ensureObject(root, "hooks")
	if err != nil {
		return res, fmt.Errorf("invalid hooks section in %q: %w", settingsPath, err)
	}

	desiredCmd := buildHookCommand(ep)
	changed := false

	for _, eventName := range claudeHookEvents {
		updatedList, eventChanged, err := upsertEventHook(hooksObj[eventName], eventName, desiredCmd)
		if err != nil {
			return res, fmt.Errorf("invalid hooks.%s section: %w", eventName, err)
		}
		hooksObj[eventName] = updatedList
		if eventChanged {
			changed = true
		}
	}

	if withApprovals {
		approvalCmd := buildApprovalHookCommand(ep)
		updatedList, eventChanged, err := upsertEventHook(hooksObj["PermissionRequest"], "PermissionRequest", approvalCmd)
		if err != nil {
			return res, fmt.Errorf("invalid hooks.PermissionRequest section: %w", err)
		}
		hooksObj["PermissionRequest"] = updatedList
		if eventChanged {
			changed = true
		}
	}

	root["hooks"] = hooksObj

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return res, fmt.Errorf("marshal settings JSON: %w", err)
	}
	formatted := buf.Bytes()

	res.Changed = changed
	res.PreviewJSON = string(formatted)

	if dryRun || !changed {
		return res, nil
	}

	dir := filepath.Dir(settingsPath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, fmt.Errorf("create settings directory %q: %w", dir, err)
	}

	if existed {
		backupPath := settingsPath + ".bak"
		if err := os.WriteFile(backupPath, raw, 0o600); err != nil {
			return res, fmt.Errorf("write backup %q: %w", backupPath, err)
		}
		res.BackupPath = backupPath
	}

	if err := atomicWriteFile(settingsPath, formatted, 0o600); err != nil {
		return res, fmt.Errorf("write settings %q: %w", settingsPath, err)
	}

	return res, nil
}

func normalizeEndpoint(endpoint string) (string, error) {
	ep := strings.TrimSpace(endpoint)
	if ep == "" {
		return defaultEndpoint, nil
	}
	ep = strings.TrimRight(ep, "/")
	if strings.ContainsAny(ep, "'\"\n\r\t ;|&$`<>") {
		return "", fmt.Errorf("endpoint %q contains unsupported characters", endpoint)
	}
	u, err := url.Parse(ep)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("invalid endpoint URL %q (expected http:// or https://)", endpoint)
	}
	return ep, nil
}

func buildHookCommand(endpoint string) string {
	return fmt.Sprintf(
		"curl -sS --max-time 2 -X POST '%s/api/events' -H 'Content-Type: application/json' --data-binary @- >/dev/null 2>&1 || true %s",
		endpoint,
		hookMarker,
	)
}

func buildApprovalHookCommand(endpoint string) string {
	return fmt.Sprintf(
		"curl -sS --max-time 95 -X POST '%s/api/approvals/request' -H 'Content-Type: application/json' --data-binary @- || true %s",
		endpoint,
		hookMarker,
	)
}

func ensureObject(parent map[string]any, key string) (map[string]any, error) {
	val, exists := parent[key]
	if !exists || val == nil {
		m := make(map[string]any)
		parent[key] = m
		return m, nil
	}
	m, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%q must be a JSON object", key)
	}
	return m, nil
}

func upsertEventHook(rawList any, eventName, desiredCmd string) ([]any, bool, error) {
	var entries []any
	if rawList != nil {
		list, ok := rawList.([]any)
		if !ok {
			return nil, false, fmt.Errorf("expected array for %s", eventName)
		}
		entries = list
	}

	found := false
	changed := false

	for idx, entry := range entries {
		entryMap, ok := entry.(map[string]any)
		if !ok {
			continue
		}

		// Standard Claude Code matcher block: {"matcher": "*", "hooks": [{"type": "command", "command": "..."}]}
		if nestedRaw, hasNested := entryMap["hooks"]; hasNested {
			if nestedList, ok := nestedRaw.([]any); ok {
				for hIdx, hRaw := range nestedList {
					hMap, ok := hRaw.(map[string]any)
					if !ok {
						continue
					}
					cmd, _ := hMap["command"].(string)
					if isAgentsViewHookCommand(cmd) {
						found = true
						if cmd != desiredCmd {
							hMap["type"] = "command"
							hMap["command"] = desiredCmd
							nestedList[hIdx] = hMap
							entryMap["hooks"] = nestedList
							entries[idx] = entryMap
							changed = true
						}
					}
				}
			}
		}

		// Legacy flat hook entry fallback: {"type": "command", "command": "..."}
		if cmd, ok := entryMap["command"].(string); ok && isAgentsViewHookCommand(cmd) {
			found = true
			if cmd != desiredCmd {
				entryMap["type"] = "command"
				entryMap["command"] = desiredCmd
				entries[idx] = entryMap
				changed = true
			}
		}
	}

	if !found {
		hookObj := map[string]any{
			"type":    "command",
			"command": desiredCmd,
		}
		newEntry := map[string]any{
			"hooks": []any{hookObj},
		}
		if eventName != "Stop" {
			newEntry["matcher"] = "*"
		}
		entries = append(entries, newEntry)
		changed = true
	}

	return entries, changed, nil
}

func isAgentsViewHookCommand(cmd string) bool {
	if strings.Contains(cmd, hookMarker) {
		return true
	}
	return (strings.Contains(cmd, "/api/events") || strings.Contains(cmd, "/api/approvals/request")) && strings.Contains(cmd, "curl")
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".agents-view-settings-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
