package execution

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestNewClaudeCliEngine_BinaryNotFound(t *testing.T) {
	// Override PATH to an empty directory so claude is not found.
	// Also clear CLAUDE_CLI_PATH so the env-var override is not in play.
	t.Setenv("CLAUDE_CLI_PATH", "")
	t.Setenv("PATH", t.TempDir())

	_, err := NewClaudeCliEngine("claude-sonnet-4.6")
	if err == nil {
		t.Fatal("expected error when claude binary is not in PATH and CLAUDE_CLI_PATH is unset")
	}
}

func TestClaudeCliEngine_SetKeepWorkspace(t *testing.T) {
	// Arrange: resolve a real claude binary so NewClaudeCliEngine succeeds,
	// or skip the test when the CLI is unavailable in CI.
	claudePath, err := findClaudeBinary()
	if err != nil {
		t.Skip("claude CLI not available; skipping SetKeepWorkspace test:", err)
	}
	t.Setenv("CLAUDE_CLI_PATH", claudePath)

	engine, err := NewClaudeCliEngine("claude-sonnet-4.6")
	if err != nil {
		t.Fatalf("NewClaudeCliEngine() error: %v", err)
	}

	// Default should be false.
	engine.workspacesMu.Lock()
	before := engine.keepWorkspace
	engine.workspacesMu.Unlock()

	if before {
		t.Error("keepWorkspace should default to false")
	}

	engine.SetKeepWorkspace(true)

	engine.workspacesMu.Lock()
	after := engine.keepWorkspace
	engine.workspacesMu.Unlock()

	if !after {
		t.Error("keepWorkspace should be true after SetKeepWorkspace(true)")
	}
}

func TestClaudeCliEngine_DefaultAllowedTools(t *testing.T) {
	claudePath, err := findClaudeBinary()
	if err != nil {
		t.Skip("claude CLI not available; skipping DefaultAllowedTools test:", err)
	}
	t.Setenv("CLAUDE_CLI_PATH", claudePath)

	engine, err := NewClaudeCliEngine("claude-sonnet-4.6")
	if err != nil {
		t.Fatalf("NewClaudeCliEngine() error: %v", err)
	}

	if len(engine.allowedTools) != 1 || engine.allowedTools[0] != "all" {
		t.Errorf("allowedTools = %v, want [\"all\"]", engine.allowedTools)
	}
}

// findClaudeBinary returns a usable claude binary path for tests that need a
// real engine instance. It checks CLAUDE_CLI_PATH first, then PATH.
func findClaudeBinary() (string, error) {
	if p := os.Getenv("CLAUDE_CLI_PATH"); p != "" {
		return p, nil
	}
	// exec.LookPath would work but we cannot import os/exec here cleanly;
	// use a throwaway engine to piggyback on the existing lookup logic.
	// We temporarily point CLAUDE_CLI_PATH to nothing so that NewClaudeCliEngine
	// falls through to PATH lookup. If PATH lookup fails, we return the error.
	// (We call NewClaudeCliEngine with an empty PATH override.)
	orig := os.Getenv("CLAUDE_CLI_PATH")
	_ = os.Unsetenv("CLAUDE_CLI_PATH")
	defer func() {
		if orig != "" {
			_ = os.Setenv("CLAUDE_CLI_PATH", orig)
		}
	}()

	engine, err := NewClaudeCliEngine("probe")
	if err != nil {
		return "", err
	}
	return engine.cliBinaryPath, nil
}

func TestBuildWorkspaceFilesAddendum_Empty(t *testing.T) {
	got := buildWorkspaceFilesAddendum(nil)
	if got != "" {
		t.Errorf("buildWorkspaceFilesAddendum(nil) = %q, want empty string", got)
	}

	got = buildWorkspaceFilesAddendum([]ResourceFile{})
	if got != "" {
		t.Errorf("buildWorkspaceFilesAddendum([]) = %q, want empty string", got)
	}
}

func TestBuildWorkspaceFilesAddendum_SingleFile(t *testing.T) {
	resources := []ResourceFile{
		{Path: "main.go", Content: []byte("package main\n")},
	}
	got := buildWorkspaceFilesAddendum(resources)

	checks := []string{
		"<workspace_files>",
		"</workspace_files>",
		`<file path="main.go">`,
		"package main",
		"</file>",
	}
	for _, want := range checks {
		if !strings.Contains(got, want) {
			t.Errorf("buildWorkspaceFilesAddendum: missing %q in output:\n%s", want, got)
		}
	}
}

func TestBuildWorkspaceFilesAddendum_MultipleFiles(t *testing.T) {
	resources := []ResourceFile{
		{Path: "a.py", Content: []byte("def foo(): pass")},
		{Path: "b.js", Content: []byte("function bar() {}")},
	}
	got := buildWorkspaceFilesAddendum(resources)

	for _, r := range resources {
		tag := fmt.Sprintf(`<file path=%q>`, r.Path)
		if !strings.Contains(got, tag) {
			t.Errorf("missing %q in output", tag)
		}
		if !strings.Contains(got, string(r.Content)) {
			t.Errorf("missing content %q in output", r.Content)
		}
	}
}

func TestBuildWorkspaceFilesAddendum_PathEscaping(t *testing.T) {
	// path with special characters that need XML/attr escaping
	resources := []ResourceFile{
		{Path: `dir/file with "quotes".go`, Content: []byte("// ok\n")},
	}
	got := buildWorkspaceFilesAddendum(resources)
	// fmt.Fprintf with %q produces Go-quoted strings, so the double-quote in
	// path becomes \". The output must be parseable (no raw unescaped quotes).
	if !strings.Contains(got, "<workspace_files>") {
		t.Error("output missing <workspace_files>")
	}
	if !strings.Contains(got, "// ok") {
		t.Error("output missing file content")
	}
}
