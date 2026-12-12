package main

import (
	"agentload/internal/snapshot"
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const (
	cursorFixtureUserTurn  = `{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Monday, Oct 12, 2026, 10:20 PM (UTC+8)</timestamp>\n<user_query>\nfix it\n</user_query>"}]}}` + "\n"
	cursorFixtureAssistant = `{"role":"assistant","message":{"content":[{"type":"text","text":"Checking."}]}}` + "\n"
)

func cursorTranscriptFixture(t *testing.T, root, workspace, relative, body string, modTime time.Time) string {
	t.Helper()
	path := filepath.Join(root, "projects", workspace, "agent-transcripts", relative)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
	return path
}

func cursorToolUse(path string) string {
	return `{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"path":"` + path + `"}}]}}` + "\n"
}

func TestCursorDiscoveryTakesConversationsAndSubagentsAndPrunesWorkspaceStores(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".cursor")
	recent := time.Now().Add(-time.Hour)
	conversation := "0b5c1f2e-7a6d-4c1b-9f3e-2d8a6b4c1e70"
	main := cursorTranscriptFixture(t, root, "Users-dev-proj-agentload", filepath.Join(conversation, conversation+".jsonl"), "{}\n", recent)
	subagent := cursorTranscriptFixture(t, root, "Users-dev-proj-agentload", filepath.Join(conversation, "subagents", "5e8d.jsonl"), "{}\n", recent)
	workspace := filepath.Join(root, "projects", "Users-dev-proj-agentload")
	rejected := []string{
		filepath.Join(workspace, "agent-transcripts", conversation, "notes.jsonl"),
		filepath.Join(workspace, "agent-transcripts", conversation, "subagents", "nested", "deep.jsonl"),
		filepath.Join(workspace, "agent-transcripts", "flat.jsonl"),
		filepath.Join(workspace, "agent-tools", "output.jsonl"),
		filepath.Join(workspace, "terminals", conversation, conversation+".jsonl"),
	}
	for _, path := range rejected {
		writeDiscoveryFixture(t, path, recent)
	}

	registry := defaultCodingAgentRegistry(Config{CursorRoots: []string{root}})
	result := registry.discoverTranscripts(context.Background(), recent.Add(-24*time.Hour))
	var found []string
	for _, file := range result.Files {
		if file.File.Tool == "cursor" {
			found = append(found, file.File.Path)
		}
	}
	slices.Sort(found)
	if want := []string{main, subagent}; !slices.Equal(found, want) {
		t.Fatalf("expected the conversation and its subagent, got %#v", found)
	}
	for _, path := range []string{main, subagent} {
		if file, ok := registry.transcriptFileForEvidencePath(path); !ok || file.Tool != "cursor" {
			t.Fatalf("expected %s to classify as cursor, got %#v ok=%t", path, file, ok)
		}
	}
	for _, path := range rejected {
		if file, ok := registry.transcriptFileForEvidencePath(path); ok {
			t.Fatalf("expected %s to be rejected, got %#v", path, file)
		}
	}
}

func TestParseCursorTraceTimesTurnsAndTheLastWrite(t *testing.T) {
	root := t.TempDir()
	lastWrite := time.Date(2026, 10, 12, 14, 31, 0, 0, time.UTC)
	gone := "/Users/nobody/gone/agent_load"
	path := cursorTranscriptFixture(t, root, cursorWorkspaceKey(gone), filepath.Join("conv-1", "conv-1.jsonl"),
		cursorFixtureUserTurn+cursorFixtureAssistant+cursorToolUse("/opt/elsewhere/README.md")+cursorToolUse(gone+"/main.go"), lastWrite)

	trace, err := parseCursorTrace(t.Context(), path, forEachJSONLLine)
	if err != nil || trace == nil {
		t.Fatalf("parseCursorTrace: %#v %v", trace, err)
	}
	if trace.SessionID != "conv-1" || trace.Tool != "cursor" || !trace.IndependentlyRun || trace.ThreadSource != "" {
		t.Fatalf("conversation identity lost: %#v", trace)
	}
	want := []time.Time{time.Date(2026, 10, 12, 14, 20, 0, 0, time.UTC), lastWrite}
	if !slices.EqualFunc(trace.EventTimes, want, time.Time.Equal) || !trace.FirstEvent.Equal(want[0]) || !trace.LastEvent.Equal(lastWrite) {
		t.Fatalf("expected the user turn and the last write as the only times, got %v", trace.EventTimes)
	}
	// The workspace directory no longer exists, so only the tool input can
	// settle which path the lossy folder name encodes.
	if trace.Project != "agent_load" || trace.ProjectSource != "transcript_path" {
		t.Fatalf("expected the project from the tool input path, got %q from %q", trace.Project, trace.ProjectSource)
	}
	if !trace.TokenUsage.Empty() || len(trace.ModelUsage) != 0 {
		t.Fatalf("cursor transcripts carry no token usage: %#v %#v", trace.TokenUsage, trace.ModelUsage)
	}

	appended := time.Date(2026, 10, 12, 14, 45, 0, 0, time.UTC)
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, _ := file.Stat()
	_, err = file.WriteString(`{"role":"user","message":{"content":[{"type":"text","text":"<timestamp>Monday, Oct 12, 2026, 10:44 PM (UTC+8)</timestamp>\n<user_query>\nagain\n</user_query>"}]}}` + "\n")
	file.Close()
	if err != nil || os.Chtimes(path, appended, appended) != nil {
		t.Fatal(err)
	}
	next, err := parseCursorTraceAppend(t.Context(), snapshot.TranscriptFile{Tool: "cursor", Path: path}, trace, info.Size())
	if err != nil || next == nil {
		t.Fatalf("parseCursorTraceAppend: %#v %v", next, err)
	}
	if !next.LastEvent.Equal(appended) || !slices.ContainsFunc(next.EventTimes, time.Date(2026, 10, 12, 14, 44, 0, 0, time.UTC).Equal) {
		t.Fatalf("append lost the new turn or write time: %v", next.EventTimes)
	}
}

func TestParseCursorTraceSubagentAndEmptyFile(t *testing.T) {
	root := t.TempDir()
	recent := time.Now().Add(-time.Minute).Truncate(time.Second)
	subagent := cursorTranscriptFixture(t, root, "empty-window", filepath.Join("conv-2", "subagents", "sub-1.jsonl"), cursorFixtureAssistant, recent)
	trace, err := parseCursorTrace(t.Context(), subagent, forEachJSONLLine)
	if err != nil || trace == nil {
		t.Fatalf("parseCursorTrace: %#v %v", trace, err)
	}
	if trace.SessionID != "sub-1" || trace.ParentThreadID != "conv-2" || trace.ThreadSource != "subagent" || trace.RoleHintSource != "cursor_subagent_path" || trace.IndependentlyRun {
		t.Fatalf("subagent role lost: %#v", trace)
	}
	if len(trace.EventTimes) != 1 || !trace.LastEvent.Equal(recent) || trace.Project != "" {
		t.Fatalf("a windowless subagent has only its last write and no project: %#v", trace)
	}
	empty := cursorTranscriptFixture(t, root, "empty-window", filepath.Join("conv-3", "conv-3.jsonl"), "", recent)
	if trace, err := parseCursorTrace(t.Context(), empty, forEachJSONLLine); err != nil || trace != nil {
		t.Fatalf("a transcript without records is not a session: %#v %v", trace, err)
	}
}

func TestResolveCursorWorkspaceOnlyAcceptsOneMatch(t *testing.T) {
	parent := t.TempDir()
	unique := filepath.Join(parent, "solo.project")
	for _, dir := range []string{unique, filepath.Join(parent, "twin-a"), filepath.Join(parent, "twin_a")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if got := resolveCursorWorkspace(cursorWorkspaceKey(unique)); got != unique {
		t.Fatalf("expected the one directory encoding to the key, got %q", got)
	}
	if got := resolveCursorWorkspace(cursorWorkspaceKey(filepath.Join(parent, "twin-a"))); got != "" {
		t.Fatalf("an ambiguous folder name was guessed as %q", got)
	}
	if got := resolveCursorWorkspace(cursorWorkspaceKey(filepath.Join(parent, "missing"))); got != "" {
		t.Fatalf("a missing directory was guessed as %q", got)
	}
	if got := cursorWorkspaceKeyFromTranscript(filepath.Join("/x", ".cursor", "projects", "empty-window", "agent-transcripts", "c", "c.jsonl")); got != "" {
		t.Fatalf("a window without a folder named workspace %q", got)
	}
}
