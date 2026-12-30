package collector

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MahmoudHH1/agents-view/internal/model"
)

func TestTailTranscriptClaudeCodeJSONL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "claude.jsonl")

	lines := []string{
		`{"type":"user","timestamp":"2026-12-30T14:00:00Z","message":{"role":"user","content":"Implement rate limiting in server.go"}}`,
		`{"type":"assistant","timestamp":"2026-12-30T14:00:02Z","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Checking existing middleware hooks"},{"type":"tool_use","name":"Edit","input":{"file_path":"/repo/internal/server/server.go"}}]}}`,
		`{"type":"user","timestamp":"2026-12-30T14:00:04Z","message":{"role":"user","content":[{"type":"tool_result","content":"File edited cleanly"}]}}`,
		`{"type":"user","timestamp":"2026-12-30T14:00:05Z","message":{"role":"user","content":[{"type":"tool_result","is_error":true,"content":"go test failed: exit status 1"}]}}`,
		`{"type":"assistant","timestamp":"2026-12-30T14:00:06Z","isApiErrorMessage":true,"message":{"role":"assistant","content":"Rate limit exceeded"}}`,
		`{"type":"assistant","timestamp":"2026-12-30T14:00:08Z","message":{"role":"assistant","content":[{"type":"text","text":"Fixed the failing test and verified build."}]}}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := TailTranscript(path, model.KindClaude, 20)
	if err != nil {
		t.Fatalf("TailTranscript failed: %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("expected 7 entries, got %d: %+v", len(entries), entries)
	}

	wantRoles := []string{"user", "thinking", "tool", "output", "error", "error", "assistant"}
	for i, want := range wantRoles {
		if entries[i].Role != want {
			t.Fatalf("entry[%d].Role = %q, want %q (entry=%+v)", i, entries[i].Role, want, entries[i])
		}
	}
	if entries[2].Tool != "Edit" || !strings.Contains(entries[2].Title, "server.go") {
		t.Fatalf("unexpected tool entry: %+v", entries[2])
	}
	if !strings.Contains(entries[5].Content, "Rate limit exceeded") {
		t.Fatalf("unexpected API error entry: %+v", entries[5])
	}

	// Verify limit keeps the most recent N entries in chronological order.
	trimmed, err := TailTranscript(path, model.KindClaude, 2)
	if err != nil {
		t.Fatalf("TailTranscript(limit=2) failed: %v", err)
	}
	if len(trimmed) != 2 || trimmed[0].Role != "error" || trimmed[1].Role != "assistant" {
		t.Fatalf("unexpected trimmed entries: %+v", trimmed)
	}
}

func TestTailTranscriptCodexCLIJSONL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rollout-2026.jsonl")

	lines := []string{
		`{"timestamp":"2026-12-30T14:10:00Z","type":"event_msg","payload":{"type":"user_message","message":"Add spend digest endpoint"}}`,
		`{"timestamp":"2026-12-30T14:10:01Z","type":"response_item","payload":{"type":"reasoning","summary":[{"text":"Inspecting store ledger API"}]}}`,
		`{"timestamp":"2026-12-30T14:10:02Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"go test ./internal/store/...\"}"}}`,
		`{"timestamp":"2026-12-30T14:10:03Z","type":"response_item","payload":{"type":"function_call_output","output":"ok  github.com/MahmoudHH1/agents-view/internal/store","metadata":{"exit_code":0}}}`,
		`{"timestamp":"2026-12-30T14:10:04Z","type":"response_item","payload":{"type":"local_shell_call","action":{"command":["git","status","-s"]}}}`,
		`{"timestamp":"2026-12-30T14:10:05Z","type":"response_item","payload":{"type":"function_call_output","output":"Process exited with code 2\nFAIL","metadata":{"exit_code":2}}}`,
		`{"timestamp":"2026-12-30T14:10:06Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"Spend digest endpoint is wired and verified."}]}}`,
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := TailTranscript(path, model.KindCodex, 20)
	if err != nil {
		t.Fatalf("TailTranscript(codex) failed: %v", err)
	}
	if len(entries) != 7 {
		t.Fatalf("expected 7 Codex entries, got %d: %+v", len(entries), entries)
	}

	wantRoles := []string{"user", "thinking", "tool", "output", "tool", "error", "assistant"}
	for i, want := range wantRoles {
		if entries[i].Role != want {
			t.Fatalf("codex entry[%d].Role = %q, want %q (entry=%+v)", i, entries[i].Role, want, entries[i])
		}
	}
	if entries[2].Tool != "exec_command" {
		t.Fatalf("expected tool=exec_command, got %+v", entries[2])
	}
	if entries[4].Tool != "shell" || !strings.Contains(entries[4].Content, "git status -s") {
		t.Fatalf("unexpected local_shell_call entry: %+v", entries[4])
	}
	if entries[5].ExitCode == nil || *entries[5].ExitCode != 2 {
		t.Fatalf("expected exit code 2 on error output, got %+v", entries[5])
	}

	// Auto-detect kind when empty
	autoEntries, err := TailTranscript(path, "", 3)
	if err != nil {
		t.Fatalf("TailTranscript(auto) failed: %v", err)
	}
	if len(autoEntries) != 3 || autoEntries[2].Role != "assistant" {
		t.Fatalf("unexpected auto-detected Codex entries: %+v", autoEntries)
	}
}

func TestTailTranscriptLargeFileSeekAndErrors(t *testing.T) {
	if _, err := TailTranscript("", model.KindClaude, 10); err == nil {
		t.Fatal("expected error for empty transcript path")
	}
	if _, err := TailTranscript("/nonexistent/path/transcript.jsonl", model.KindClaude, 10); err == nil {
		t.Fatal("expected error for missing transcript file")
	}

	dir := t.TempDir()
	largePath := filepath.Join(dir, "large-claude.jsonl")
	var b strings.Builder
	// Write > 300 KiB of valid JSONL lines so TailTranscript exercises the 256 KiB tail seek.
	pad := strings.Repeat("x", 400)
	for i := 0; i < 800; i++ {
		b.WriteString(`{"type":"assistant","timestamp":"2026-12-30T14:00:00Z","message":{"role":"assistant","content":[{"type":"text","text":"` + pad + `"}]}}` + "\n")
	}
	b.WriteString(`{"type":"assistant","timestamp":"2026-12-30T14:59:59Z","message":{"role":"assistant","content":[{"type":"text","text":"TAIL_MARKER_FINAL"}]}}` + "\n")
	if err := os.WriteFile(largePath, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := TailTranscript(largePath, model.KindClaude, 5)
	if err != nil {
		t.Fatalf("TailTranscript on large file failed: %v", err)
	}
	if len(entries) != 5 {
		t.Fatalf("expected 5 entries from large file, got %d", len(entries))
	}
	if entries[len(entries)-1].Content != "TAIL_MARKER_FINAL" {
		t.Fatalf("expected last entry to be TAIL_MARKER_FINAL, got %q", entries[len(entries)-1].Content)
	}
}
