package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestParseCodexTraceCapturesProjectSourceFromCWD(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	if err := os.WriteFile(path, []byte("{\"timestamp\":\"2026-06-27T12:00:00Z\",\"payload\":{\"id\":\"codex-session\",\"cwd\":\"workspace/agentload\"}}\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseCodexTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.Project != "agentload" {
		t.Fatalf("expected cwd-derived project agentload, got %q", trace.Project)
	}
	if trace.ProjectSource != "transcript_cwd" {
		t.Fatalf("expected transcript_cwd source, got %q", trace.ProjectSource)
	}
}

func TestParseCodexTraceCapturesExplicitProjectSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	if err := os.WriteFile(path, []byte("{\"timestamp\":\"2026-06-27T12:00:00Z\",\"payload\":{\"id\":\"codex-session\",\"project\":\"agentload-explicit\"}}\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseCodexTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.Project != "agentload-explicit" {
		t.Fatalf("expected explicit project agentload-explicit, got %q", trace.Project)
	}
	if trace.ProjectSource != "transcript_project" {
		t.Fatalf("expected transcript_project source, got %q", trace.ProjectSource)
	}
}

func TestParseCodexTraceCapturesTokenUsage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	body := strings.Join([]string{
		`{"timestamp":"2026-06-27T12:00:00Z","payload":{"id":"codex-session","cwd":"workspace/agentload","usage":{"input_tokens":10,"output_tokens":4,"cache_read_input_tokens":3}}}`,
		`{"timestamp":"2026-06-27T12:01:00Z","payload":{"id":"codex-session","response":{"usage":{"prompt_tokens":5,"completion_tokens":7,"total_tokens":12,"prompt_tokens_details":{"cached_tokens":2},"completion_tokens_details":{"reasoning_tokens":1}}}}}`,
		`{"timestamp":"2026-06-27T12:02:00Z","payload":{"id":"codex-session","usageMetadata":{"promptTokenCount":8,"candidatesTokenCount":6,"cachedContentTokenCount":4}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseCodexTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	want := snapshot.TokenUsage{
		InputTokens:           23,
		OutputTokens:          17,
		CacheReadInputTokens:  9,
		ReasoningOutputTokens: 1,
		TotalTokens:           47,
	}
	if trace.TokenUsage != want {
		t.Fatalf("unexpected token usage: %+v, want %+v", trace.TokenUsage, want)
	}
}

func TestParseCodexTraceCapturesCumulativeTokenUsage(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	body := strings.Join([]string{
		`{"timestamp":"2026-06-27T12:00:00Z","payload":{"id":"codex-session","cwd":"workspace/agentload","info":{"total_token_usage":{"input_tokens":100,"cached_input_tokens":20,"output_tokens":30,"reasoning_output_tokens":5,"total_tokens":150},"last_token_usage":{"input_tokens":100,"output_tokens":30,"total_tokens":130}}}}`,
		`{"timestamp":"2026-06-27T12:01:00Z","payload":{"id":"codex-session","cwd":"workspace/agentload","info":{"total_token_usage":{"input_tokens":180,"cached_input_tokens":40,"output_tokens":70,"reasoning_output_tokens":9,"total_tokens":290},"last_token_usage":{"input_tokens":80,"output_tokens":40,"total_tokens":120}}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseCodexTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	want := snapshot.TokenUsage{
		InputTokens:           180,
		OutputTokens:          70,
		CacheReadInputTokens:  40,
		ReasoningOutputTokens: 9,
		TotalTokens:           290,
	}
	if trace.TokenUsage != want {
		t.Fatalf("unexpected cumulative token usage: %+v, want %+v", trace.TokenUsage, want)
	}
}

func TestParseCodexLaneTraceCapturesTokenUsage(t *testing.T) {
	root := t.TempDir()
	eventsPath := filepath.Join(root, "agentload", ".codex", ".codexl", "asagent", "lane-1", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(eventsPath), 0o755); err != nil {
		t.Fatalf("mkdir events dir: %v", err)
	}
	body := strings.Join([]string{
		`{"thread_id":"lane-1"}`,
		`{"payload":{"info":{"total_token_usage":{"input_tokens":10,"output_tokens":4,"total_tokens":14}}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(eventsPath, []byte(body), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	trace, err := parseCodexLaneTrace(t.Context(), eventsPath)
	if err != nil {
		t.Fatalf("parseCodexLaneTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.TokenUsage != (snapshot.TokenUsage{InputTokens: 10, OutputTokens: 4, TotalTokens: 14}) {
		t.Fatalf("unexpected lane token usage: %+v", trace.TokenUsage)
	}
}

func TestParseCodexLaneTraceFallsBackToConfigRootParent(t *testing.T) {
	root := t.TempDir()
	eventsPath := filepath.Join(root, "agentload", ".codex", ".codexl", "asagent", "lane-1", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(eventsPath), 0o755); err != nil {
		t.Fatalf("mkdir events dir: %v", err)
	}
	if err := os.WriteFile(eventsPath, []byte("{\"thread_id\":\"lane-1\"}\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	trace, err := parseCodexLaneTrace(t.Context(), eventsPath)
	if err != nil {
		t.Fatalf("parseCodexLaneTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.Project != "agentload" {
		t.Fatalf("expected config-root fallback project agentload, got %q", trace.Project)
	}
	if trace.ProjectSource != "config_root_parent" {
		t.Fatalf("expected config_root_parent source, got %q", trace.ProjectSource)
	}
}

func TestParseTraeTraceCapturesSessionRoleAndProject(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	body := `{"timestamp":"2026-06-27T12:00:00Z","type":"session_meta","payload":{"id":"trae-session","cwd":"workspace/agentload","thread_source":"subagent","source":{"subagent":{"thread_spawn":{"parent_thread_id":"parent-session","agent_nickname":"Review lane","agent_role":"worker"}}},"agent_nickname":"Review lane","agent_role":"worker"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newTraeTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "trae", Path: path})
	if err != nil {
		t.Fatalf("parseTraeTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.SessionID != "trae-session" {
		t.Fatalf("expected parsed session id, got %q", trace.SessionID)
	}
	if trace.Project != "agentload" {
		t.Fatalf("expected cwd-derived project agentload, got %q", trace.Project)
	}
	if trace.ThreadSource != "subagent" {
		t.Fatalf("expected thread_source=subagent, got %q", trace.ThreadSource)
	}
	if trace.ParentThreadID != "parent-session" {
		t.Fatalf("expected parent thread id, got %q", trace.ParentThreadID)
	}
	if trace.AgentNickname != "Review lane" || trace.AgentRole != "worker" {
		t.Fatalf("expected agent metadata, got nickname=%q role=%q", trace.AgentNickname, trace.AgentRole)
	}
	if trace.IndependentlyRun {
		t.Fatalf("expected subagent trace not to be marked independently run")
	}
}

func TestParseCodexTraceCapturesUserThreadSource(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	body := `{"timestamp":"2026-06-27T12:00:00Z","type":"session_meta","payload":{"id":"codex-session","cwd":"workspace/agentload","thread_source":"user"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseCodexTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.ThreadSource != "user" {
		t.Fatalf("expected thread_source=user, got %q", trace.ThreadSource)
	}
	if !trace.IndependentlyRun {
		t.Fatalf("expected user codex trace to remain independently run")
	}
}

func TestParseCodexLaneTraceSurfacesSidecarErrors(t *testing.T) {
	root := t.TempDir()
	laneDir := filepath.Join(root, "agentload", ".codex", ".codexl", "asagent", "lane-1")
	if err := os.MkdirAll(laneDir, 0o755); err != nil {
		t.Fatalf("mkdir lane dir: %v", err)
	}
	eventsPath := filepath.Join(laneDir, "events.jsonl")
	if err := os.WriteFile(eventsPath, []byte("{\"thread_id\":\"lane-1\"}\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}
	if err := os.WriteFile(filepath.Join(laneDir, "request.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatalf("write request.json: %v", err)
	}

	trace, err := parseCodexLaneTrace(t.Context(), eventsPath)
	if err == nil || !strings.Contains(err.Error(), "request.json") {
		t.Fatalf("expected sidecar error mentioning request.json, got %v", err)
	}
	if trace == nil {
		t.Fatalf("sidecar failure should degrade the trace, not void it")
	}
	if trace.SessionID != "lane-1" {
		t.Fatalf("expected degraded trace to keep session id, got %q", trace.SessionID)
	}
}

// Claude stamps the parent's sessionId on every sidechain line. Adopting it
// made each subagent transcript key to the parent, so ten concurrent subagents
// reported one session; the fix keeps the file's own identity and records the
// borrowed id as the parent link instead.
func TestParseClaudeTraceKeepsSubagentIdentityWhenSidechainBorrowsParentSessionID(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, ".claude", "projects", "-Users-dev-proj-agentmux", "parent-session", "subagents")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir subagent dir: %v", err)
	}
	path := filepath.Join(projectDir, "agent-a6732a14c39c662.jsonl")
	line := `{"isSidechain":true,"type":"user","timestamp":"2026-09-14T04:36:29.829Z",` +
		`"cwd":"/Users/dev/proj/agentmux","sessionId":"parent-session"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatalf("write subagent transcript: %v", err)
	}

	trace, err := newClaudeTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "claude", Path: path})
	if err != nil {
		t.Fatalf("parse subagent transcript: %v", err)
	}
	if trace == nil {
		t.Fatalf("subagent transcript with events must produce a trace")
	}
	if trace.SessionID != "agent-a6732a14c39c662" {
		t.Fatalf("subagent must keep its own identity, got %q", trace.SessionID)
	}
	if trace.ParentThreadID != "parent-session" {
		t.Fatalf("borrowed sessionId must become the parent link, got %q", trace.ParentThreadID)
	}
	if observed := observeSessionRole(snapshot.LiveSession{Trace: trace}); observed.Role != "subagent" {
		t.Fatalf("sidechain transcript must observe as a subagent, got %q", observed.Role)
	}
}

// The same parser reads main transcripts, which carry no isSidechain marker.
// A guard that over-triggered would strip every real session id.
func TestParseClaudeTraceStillAdoptsSessionIDOnMainTranscripts(t *testing.T) {
	root := t.TempDir()
	projectDir := filepath.Join(root, ".claude", "projects", "-Users-dev-proj-agentmux")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatalf("mkdir project dir: %v", err)
	}
	path := filepath.Join(projectDir, "9e0b9996.jsonl")
	line := `{"type":"user","timestamp":"2026-09-14T04:36:29.829Z",` +
		`"cwd":"/Users/dev/proj/agentmux","sessionId":"9e0b9996-real-id"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatalf("write main transcript: %v", err)
	}

	trace, err := newClaudeTranscriptParser().Parse(t.Context(), snapshot.TranscriptFile{Tool: "claude", Path: path})
	if err != nil {
		t.Fatalf("parse main transcript: %v", err)
	}
	if trace == nil || trace.SessionID != "9e0b9996-real-id" {
		t.Fatalf("main transcript must adopt its own sessionId, got %+v", trace)
	}
	if trace.ParentThreadID != "" {
		t.Fatalf("main transcript must not gain a parent link, got %q", trace.ParentThreadID)
	}
}

// grokSessionFixture lays out the real on-disk shape: the working directory is
// percent-encoded as the grandparent directory and the session id is the parent.
func grokSessionFixture(t *testing.T, encodedCwd, sessionID, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".grok", "sessions", encodedCwd, sessionID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir grok session: %v", err)
	}
	path := filepath.Join(dir, "updates.jsonl")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	return path
}

func TestParseGrokTraceReadsEpochSecondsAndPathEncodedProject(t *testing.T) {
	body := `{"timestamp":1788194984,"method":"_x.ai/session/update","params":{"sessionId":"01a058b6-f632-7102-abc9-6767c9ed332d","update":{"sessionUpdate":"agent_message_chunk"}}}` + "\n" +
		`{"timestamp":1788194990,"method":"_x.ai/session/update","params":{"sessionId":"01a058b6-f632-7102-abc9-6767c9ed332d","update":{"sessionUpdate":"turn_completed","prompt_id":"p1","usage":{"outputTokens":8007}}}}` + "\n"
	path := grokSessionFixture(t, "%2FUsers%2Fdev%2Fproj%2Fagentload", "01a058b6-f632-7102-abc9-6767c9ed332d", body)

	trace, err := parseGrokTrace(path)
	if err != nil {
		t.Fatalf("parseGrokTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.SessionID != "01a058b6-f632-7102-abc9-6767c9ed332d" {
		t.Fatalf("expected session id from params, got %q", trace.SessionID)
	}
	if trace.Project != "agentload" {
		t.Fatalf("expected project decoded from the path-encoded cwd, got %q", trace.Project)
	}
	if len(trace.EventTimes) != 2 {
		t.Fatalf("expected both epoch-second lines to count as events, got %d", len(trace.EventTimes))
	}
	if got := trace.FirstEvent.UTC().Format(time.RFC3339); got != "2026-08-31T16:49:44Z" {
		t.Fatalf("expected epoch seconds decoded to UTC, got %s", got)
	}
}

// A line without a usable epoch timestamp must not become an event; the
// pipeline drops traces with no EventTimes, so a bogus zero time would invent
// activity at 1970 instead.
func TestParseGrokTraceSkipsLinesWithoutEpochTimestamp(t *testing.T) {
	body := `{"method":"_x.ai/session/update","params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk"}}}` + "\n" +
		`{"timestamp":0,"params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk"}}}` + "\n"
	path := grokSessionFixture(t, "%2FUsers%2Fdev%2Fproj%2Fagentload", "s1", body)

	trace, err := parseGrokTrace(path)
	if err != nil {
		t.Fatalf("parseGrokTrace: %v", err)
	}
	if trace != nil {
		t.Fatalf("expected no trace from timestamp-less lines, got %#v", trace)
	}
}

// An un-decodable directory name must leave the project unassigned rather than
// guessing one out of the raw encoded string (OPINIONS D-008).
func TestParseGrokTraceLeavesProjectUnassignedWhenPathIsNotEncodedCwd(t *testing.T) {
	body := `{"timestamp":1788194984,"params":{"sessionId":"s1","update":{"sessionUpdate":"agent_message_chunk"}}}` + "\n"
	path := grokSessionFixture(t, "not-an-encoded-path", "s1", body)

	trace, err := parseGrokTrace(path)
	if err != nil {
		t.Fatalf("parseGrokTrace: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.Project != "" {
		t.Fatalf("expected unassigned project for an undecodable directory, got %q", trace.Project)
	}
}

func parseGrokTrace(path string) (*snapshot.SessionTrace, error) {
	return newGrokTranscriptParser().Parse(context.Background(), snapshot.TranscriptFile{Tool: "grok", Path: path})
}

// These fixtures fit in one tail window, so all three read modes must
// preserve the same session identity, project, timestamps and token totals.
func TestJSONLAdaptersAgreeAcrossReadModes(t *testing.T) {
	rollout := []string{
		`{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"sample","project":"example"}}`,
		`{"timestamp":"2026-06-28T12:00:02Z","usage":{"output_tokens":7}}`,
	}
	cases := map[string][]string{
		"codex": rollout,
		"trae":  rollout,
		"claude": {
			`{"type":"user","timestamp":"2026-06-28T12:00:00Z","sessionId":"sample","project":"example"}`,
			`{"type":"assistant","timestamp":"2026-06-28T12:00:02Z","usage":{"output_tokens":7}}`,
		},
		"grok": {
			`{"timestamp":1788194984,"params":{"sessionId":"sample"}}`,
			`{"timestamp":1788194986,"params":{"sessionId":"sample","update":{"usage":{"outputTokens":7}}}}`,
		},
	}
	registry := defaultCodingAgentRegistry(Config{})
	for tool, lines := range cases {
		t.Run(tool, func(t *testing.T) {
			parser, ok := registry.transcriptParser(tool)
			file := snapshot.TranscriptFile{Tool: tool, Path: filepath.Join(t.TempDir(), "session.jsonl")}
			if !ok || !parser.CanAppend(file) {
				t.Fatalf("missing incremental parser for %s", tool)
			}
			prefix := lines[0] + "\n"
			if err := os.WriteFile(file.Path, []byte(prefix), 0o600); err != nil {
				t.Fatal(err)
			}
			base, err := parser.Parse(t.Context(), file)
			if err != nil || base == nil {
				t.Fatalf("prefix: %+v, %v", base, err)
			}
			if err := os.WriteFile(file.Path, []byte(prefix+lines[1]+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			full, err := parser.Parse(t.Context(), file)
			if err != nil || full == nil || full.Tool != tool || full.SessionID != "sample" ||
				len(full.EventTimes) != 2 || full.TokenUsage.OutputTokens != 7 {
				t.Fatalf("full: %+v, %v", full, err)
			}
			tail, err := parser.ParseTail(t.Context(), file)
			if err != nil || !reflect.DeepEqual(tail, full) {
				t.Fatalf("tail: %+v, %v, want %+v", tail, err, full)
			}
			updated, err := parser.ParseAppend(t.Context(), file, base, int64(len(prefix)))
			if err != nil || !reflect.DeepEqual(updated, full) {
				t.Fatalf("append: %+v, %v, want %+v", updated, err, full)
			}
			if len(base.EventTimes) != 1 || base.TokenUsage.OutputTokens != 0 {
				t.Fatalf("append mutated its input: %+v", base)
			}
		})
	}
}
