package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallClaudeHooks_FreshAndIdempotent(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	// 1. Dry run on missing file should not create the file.
	dryRes, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:8080/", true)
	if err != nil {
		t.Fatalf("dry run failed: %v", err)
	}
	if !dryRes.Changed || !dryRes.DryRun || dryRes.PreviewJSON == "" {
		t.Fatalf("unexpected dry-run result: %+v", dryRes)
	}
	if _, err := os.Stat(settingsPath); !os.IsNotExist(err) {
		t.Fatalf("expected settings file not to exist after dry run")
	}

	// 2. Real install creates file with 0600 permissions and no backup (did not exist).
	res, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:8080", false)
	if err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if !res.Changed || res.DryRun || res.BackupPath != "" {
		t.Fatalf("unexpected install result: %+v", res)
	}

	info, err := os.Stat(settingsPath)
	if err != nil {
		t.Fatalf("settings file missing after install: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected file mode 0600, got %o", perm)
	}

	// 3. Re-running with same endpoint is completely idempotent (Changed == false, no duplicates).
	res2, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:8080/", false)
	if err != nil {
		t.Fatalf("second install failed: %v", err)
	}
	if res2.Changed {
		t.Fatalf("expected Changed=false on idempotent re-run")
	}

	var parsed map[string]any
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	hooksMap := parsed["hooks"].(map[string]any)
	for _, ev := range []string{"PreToolUse", "PostToolUse", "Stop"} {
		list, ok := hooksMap[ev].([]any)
		if !ok || len(list) != 1 {
			t.Fatalf("expected exactly 1 hook entry for %s, got %#v", ev, hooksMap[ev])
		}
	}
}

func TestInstallClaudeHooks_PreservesExistingAndUpdatesEndpoint(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")

	initial := `{
  "model": "claude-sonnet-4-5",
  "permissions": {
    "allow": ["Bash(go test:*)"]
  },
  "hooks": {
    "Notification": [
      {
        "hooks": [
          { "type": "command", "command": "notify-send claude" }
        ]
      }
    ],
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          { "type": "command", "command": "echo user-pre-hook" }
        ]
      }
    ]
  }
}
`
	if err := os.WriteFile(settingsPath, []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}

	// Install on port 8080 -> should preserve all existing settings + hooks and create .bak backup.
	res, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:8080", false)
	if err != nil {
		t.Fatalf("install failed: %v", err)
	}
	if !res.Changed || res.BackupPath != settingsPath+".bak" {
		t.Fatalf("expected Changed=true and backup path, got %+v", res)
	}
	bakData, err := os.ReadFile(res.BackupPath)
	if err != nil || string(bakData) != initial {
		t.Fatalf("backup did not preserve original content")
	}

	// Update endpoint to port 9090 -> should update in-place without duplicating entries!
	resUpdate, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:9090", false)
	if err != nil {
		t.Fatalf("update install failed: %v", err)
	}
	if !resUpdate.Changed {
		t.Fatalf("expected Changed=true when updating endpoint")
	}

	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	content := string(raw)
	if strings.Contains(content, "127.0.0.1:8080") {
		t.Fatalf("expected old endpoint 8080 to be replaced, got:\n%s", content)
	}
	if !strings.Contains(content, "http://127.0.0.1:9090/api/events") {
		t.Fatalf("expected updated endpoint 9090 in settings, got:\n%s", content)
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed["model"] != "claude-sonnet-4-5" {
		t.Fatalf("unrelated top-level key lost: %+v", parsed)
	}
	hooksMap := parsed["hooks"].(map[string]any)
	if _, ok := hooksMap["Notification"]; !ok {
		t.Fatalf("unrelated Notification hook lost")
	}
	preList := hooksMap["PreToolUse"].([]any)
	if len(preList) != 2 {
		t.Fatalf("expected 2 PreToolUse entries (1 user + 1 agents-view), got %d", len(preList))
	}
	postList := hooksMap["PostToolUse"].([]any)
	if len(postList) != 1 {
		t.Fatalf("expected 1 PostToolUse entry, got %d", len(postList))
	}
	stopList := hooksMap["Stop"].([]any)
	if len(stopList) != 1 {
		t.Fatalf("expected 1 Stop entry, got %d", len(stopList))
	}
}

func TestInstallClaudeHooks_ValidationAndHelpers(t *testing.T) {
	dir := t.TempDir()
	badJSONPath := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(badJSONPath, []byte("{not valid json"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := InstallClaudeHooks(badJSONPath, "http://127.0.0.1:8080", false); err == nil {
		t.Fatalf("expected error on invalid JSON file")
	}

	if _, err := InstallClaudeHooks(filepath.Join(dir, "ok.json"), "http://127.0.0.1:8080'; rm -rf /", false); err == nil {
		t.Fatalf("expected error on unsafe endpoint")
	}

	if _, err := InstallClaudeHooks(filepath.Join(dir, "ok.json"), "ftp://127.0.0.1:8080", false); err == nil {
		t.Fatalf("expected error on non-http scheme")
	}

	if p := DefaultClaudeSettingsPath(); !strings.HasSuffix(p, filepath.Join(".claude", "settings.json")) {
		t.Fatalf("unexpected default settings path: %q", p)
	}

	snippet := SnippetForShell("http://localhost:7777/")
	if !strings.Contains(snippet, "http://localhost:7777/api/events") || !strings.Contains(snippet, "http://localhost:7777/v1/traces") {
		t.Fatalf("unexpected shell snippet:\n%s", snippet)
	}
}

func TestInstallClaudeHooksWithOptions_PermissionRequest(t *testing.T) {
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, ".claude", "settings.json")

	// 1. Default InstallClaudeHooks remains backwards-compatible (does not add PermissionRequest).
	resDefault, err := InstallClaudeHooks(settingsPath, "http://127.0.0.1:7788", false)
	if err != nil {
		t.Fatalf("default install failed: %v", err)
	}
	if !resDefault.Changed {
		t.Fatalf("expected Changed=true on initial install")
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	hooksMap := parsed["hooks"].(map[string]any)
	if _, hasPerm := hooksMap["PermissionRequest"]; hasPerm {
		t.Fatalf("expected default InstallClaudeHooks not to install PermissionRequest")
	}

	// 2. InstallClaudeHooksWithOptions(..., true) adds PermissionRequest idempotently.
	resWithApprovals, err := InstallClaudeHooksWithOptions(settingsPath, "http://127.0.0.1:7788", false, true)
	if err != nil {
		t.Fatalf("install with approvals failed: %v", err)
	}
	if !resWithApprovals.Changed {
		t.Fatalf("expected Changed=true when adding PermissionRequest")
	}

	expectedCmd := "curl -sS --max-time 95 -X POST 'http://127.0.0.1:7788/api/approvals/request' -H 'Content-Type: application/json' --data-binary @- || true # agents-view"
	if !strings.Contains(resWithApprovals.PreviewJSON, expectedCmd) {
		t.Fatalf("expected PermissionRequest command %q in preview:\n%s", expectedCmd, resWithApprovals.PreviewJSON)
	}

	// 3. Re-running with withApprovals=true is idempotent (Changed == false, still 1 entry).
	resAgain, err := InstallClaudeHooksWithOptions(settingsPath, "http://127.0.0.1:7788/", false, true)
	if err != nil {
		t.Fatalf("second install with approvals failed: %v", err)
	}
	if resAgain.Changed {
		t.Fatalf("expected Changed=false on idempotent re-run with approvals")
	}

	// 4. Updating endpoint updates PermissionRequest in-place without duplicating.
	resUpdated, err := InstallClaudeHooksWithOptions(settingsPath, "http://127.0.0.1:9900", false, true)
	if err != nil {
		t.Fatalf("update install with approvals failed: %v", err)
	}
	if !resUpdated.Changed {
		t.Fatalf("expected Changed=true when updating endpoint")
	}

	raw, err = os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatal(err)
	}
	hooksMap = parsed["hooks"].(map[string]any)
	permList, ok := hooksMap["PermissionRequest"].([]any)
	if !ok || len(permList) != 1 {
		t.Fatalf("expected exactly 1 PermissionRequest entry, got %#v", hooksMap["PermissionRequest"])
	}
	entry := permList[0].(map[string]any)
	if entry["matcher"] != "*" {
		t.Fatalf("expected PermissionRequest matcher '*', got %#v", entry["matcher"])
	}
	nested := entry["hooks"].([]any)
	hookObj := nested[0].(map[string]any)
	wantUpdatedCmd := "curl -sS --max-time 95 -X POST 'http://127.0.0.1:9900/api/approvals/request' -H 'Content-Type: application/json' --data-binary @- || true # agents-view"
	if hookObj["command"] != wantUpdatedCmd {
		t.Fatalf("expected updated PermissionRequest command %q, got %#v", wantUpdatedCmd, hookObj["command"])
	}
}
