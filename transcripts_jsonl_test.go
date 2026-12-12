package main

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestJSONStringField(t *testing.T) {
	line := []byte(`{"type":"assistant","timestamp":"2026-06-27T12:00:00Z","message":{"cwd":"workspace/project"},"cwd":"workspace/root","sessionId":"abc-123"}`)

	if got := jsonStringField(line, "timestamp"); got != "2026-06-27T12:00:00Z" {
		t.Fatalf("unexpected timestamp: %q", got)
	}
	if got := jsonStringField(line, "sessionId"); got != "abc-123" {
		t.Fatalf("unexpected session id: %q", got)
	}
	if got := jsonNestedStringField(line, "message", "cwd"); got != "workspace/project" {
		t.Fatalf("unexpected nested cwd: %q", got)
	}
}

func TestJSONStringFieldEscaped(t *testing.T) {
	line := []byte(`{"cwd":"workspace/project \"quoted\"","timestamp":"2026-06-27T12:00:00Z"}`)

	if got := jsonStringField(line, "cwd"); got != `workspace/project "quoted"` {
		t.Fatalf("unexpected escaped string: %q", got)
	}
}

func TestParseTranscriptFileTailKeepsHeadMetadata(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	head := `{"timestamp":"2026-06-28T10:00:00Z","type":"session_meta","payload":{"id":"codex-session","cwd":"workspace/agentload","thread_source":"subagent","parent_thread_id":"parent-session","agent_nickname":"Review lane","agent_role":"worker"}}` + "\n"
	padding := `{"timestamp":"2026-06-28T10:01:00Z","payload":{"id":"padding","text":"` + strings.Repeat("x", 700*1024) + `"}}` + "\n"
	tail := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"codex-session"}}` + "\n"
	if err := os.WriteFile(path, []byte(head+padding+tail), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().ParseTail(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseTranscriptFileTail: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.SessionID != "codex-session" || trace.Project != "agentload" {
		t.Fatalf("expected head metadata to survive tail parse, session=%q project=%q", trace.SessionID, trace.Project)
	}
	if trace.ThreadSource != "subagent" || trace.ParentThreadID != "parent-session" {
		t.Fatalf("expected role metadata from head, source=%q parent=%q", trace.ThreadSource, trace.ParentThreadID)
	}
	if trace.AgentNickname != "Review lane" || trace.AgentRole != "worker" {
		t.Fatalf("expected agent metadata from head, nickname=%q role=%q", trace.AgentNickname, trace.AgentRole)
	}
	if trace.LastEvent.IsZero() || !trace.LastEvent.Equal(time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected tail event to be included, got last=%s", trace.LastEvent)
	}
}

func TestParseTranscriptFileTailKeepsMetadataAfterLargePreamble(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	preamble := `{"timestamp":"2026-06-28T09:59:00Z","payload":{"id":"preamble","text":"` + strings.Repeat("x", 300*1024) + `"}}` + "\n"
	metadata := `{"timestamp":"2026-06-28T10:00:00Z","type":"session_meta","payload":{"id":"codex-session","cwd":"workspace/agentload","thread_source":"subagent","parent_thread_id":"parent-session","agent_nickname":"Review lane","agent_role":"worker"}}` + "\n"
	padding := `{"timestamp":"2026-06-28T10:01:00Z","payload":{"id":"padding","text":"` + strings.Repeat("y", 700*1024) + `"}}` + "\n"
	tail := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"codex-session"}}` + "\n"
	if err := os.WriteFile(path, []byte(preamble+metadata+padding+tail), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().ParseTail(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseTranscriptFileTail: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.SessionID != "codex-session" || trace.Project != "agentload" {
		t.Fatalf("expected metadata after preamble to survive tail parse, session=%q project=%q", trace.SessionID, trace.Project)
	}
	if trace.ThreadSource != "subagent" || trace.ParentThreadID != "parent-session" {
		t.Fatalf("expected role metadata after preamble, source=%q parent=%q", trace.ThreadSource, trace.ParentThreadID)
	}
	if trace.AgentNickname != "Review lane" || trace.AgentRole != "worker" {
		t.Fatalf("expected agent metadata after preamble, nickname=%q role=%q", trace.AgentNickname, trace.AgentRole)
	}
	if trace.LastEvent.IsZero() || !trace.LastEvent.Equal(time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected tail event to be included, got last=%s", trace.LastEvent)
	}
}

func TestParseTranscriptFileTailKeepsMetadataAfterOversizedPreambleLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "session.jsonl")
	preamble := `{"timestamp":"2026-06-28T09:59:00Z","payload":{"id":"preamble","text":"` + strings.Repeat("x", 2*1024*1024) + `"}}` + "\n"
	metadata := `{"timestamp":"2026-06-28T10:00:00Z","type":"session_meta","payload":{"id":"codex-session","cwd":"workspace/agentload","thread_source":"subagent","parent_thread_id":"parent-session","agent_nickname":"Review lane","agent_role":"worker"}}` + "\n"
	padding := `{"timestamp":"2026-06-28T10:01:00Z","payload":{"id":"padding","text":"` + strings.Repeat("y", 700*1024) + `"}}` + "\n"
	tail := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"codex-session"}}` + "\n"
	if err := os.WriteFile(path, []byte(preamble+metadata+padding+tail), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	trace, err := newCodexTranscriptParser().ParseTail(t.Context(), snapshot.TranscriptFile{Tool: "codex", Path: path})
	if err != nil {
		t.Fatalf("parseTranscriptFileTail: %v", err)
	}
	if trace == nil {
		t.Fatalf("expected trace")
	}
	if trace.SessionID != "codex-session" || trace.Project != "agentload" {
		t.Fatalf("expected metadata after oversized preamble to survive tail parse, session=%q project=%q", trace.SessionID, trace.Project)
	}
	if trace.ThreadSource != "subagent" || trace.ParentThreadID != "parent-session" {
		t.Fatalf("expected role metadata after oversized preamble, source=%q parent=%q", trace.ThreadSource, trace.ParentThreadID)
	}
	if trace.AgentNickname != "Review lane" || trace.AgentRole != "worker" {
		t.Fatalf("expected agent metadata after oversized preamble, nickname=%q role=%q", trace.AgentNickname, trace.AgentRole)
	}
	if trace.LastEvent.IsZero() || !trace.LastEvent.Equal(time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected tail event to be included, got last=%s", trace.LastEvent)
	}
}

func TestFileMayContainEventsAfterCutoffUsesTailTimestamp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "old-tail.jsonl")
	body := `{"timestamp":"2026-06-20T12:00:00Z","payload":{"id":"old-session"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	futureMTime := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(path, futureMTime, futureMTime); err != nil {
		t.Fatalf("set transcript mtime: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat transcript: %v", err)
	}

	cutoff := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	if fileMayContainEventsAfterCutoff(path, info, cutoff) {
		t.Fatalf("expected old tail timestamp to allow skipping mtime-new transcript")
	}
}

func TestFileMayContainEventsAfterCutoffKeepsUnknownTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "unknown-tail.jsonl")
	body := `{"payload":{"id":"no-timestamp"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat transcript: %v", err)
	}

	cutoff := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	if !fileMayContainEventsAfterCutoff(path, info, cutoff) {
		t.Fatalf("expected unknown tail timestamp to stay eligible")
	}
}

func TestFileMayContainEventsAfterCutoffKeepsRecentTail(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "recent-tail.jsonl")
	body := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"recent-session"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat transcript: %v", err)
	}

	cutoff := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	if !fileMayContainEventsAfterCutoff(path, info, cutoff) {
		t.Fatalf("expected recent tail timestamp to stay eligible")
	}
}

func TestTranscriptReadStopsBetweenRecords(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.jsonl")
	if err := os.WriteFile(path, []byte("first\nsecond"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"full", "tail", "append", "large tail"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var decoded int
			parser := newJSONLTranscriptParser("agent", func(path string) *snapshot.SessionTrace {
				return &snapshot.SessionTrace{Path: path}
			}, func(trace *snapshot.SessionTrace, line []byte) {
				decoded++
				trace.EventTimes = append(trace.EventTimes, time.Now())
				cancel()
			})
			file := snapshot.TranscriptFile{Path: path, Tool: "agent"}
			var got *snapshot.SessionTrace
			var err error
			switch mode {
			case "full":
				got, err = parser.Parse(ctx, file)
			case "tail", "large tail":
				if mode == "large tail" {
					file.Path = filepath.Join(t.TempDir(), "large.jsonl")
					data := "first\n" + strings.Repeat("unselected\n", 80000) + "last\n"
					if err := os.WriteFile(file.Path, []byte(data), 0600); err != nil {
						t.Fatal(err)
					}
				}
				got, err = parser.ParseTail(ctx, file)
			case "append":
				got, err = parser.ParseAppend(ctx, file, &snapshot.SessionTrace{Path: path}, int64(len("first\n")))
			}
			if err != context.Canceled || got != nil || decoded != 1 {
				t.Fatalf("canceled %s read returned trace=%v, error=%v, decoded=%d", mode, got, err, decoded)
			}
		})
	}
}

func TestCanceledMetadataScanSkipsOversizedRecord(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reader := bufio.NewReaderSize(strings.NewReader(strings.Repeat("x", 4096)+"\n"), 64)
	line, n, err := readBoundedJSONLLine(ctx, reader, 512)
	if err != context.Canceled || n != 0 || line != nil {
		t.Fatalf("canceled metadata scan consumed %d bytes, returned %q, error=%v", n, line, err)
	}
}

func TestTailBoundaryKeepsOnlyWholeRecords(t *testing.T) {
	const record = `{"type":"event"}`
	tail := record + "\n" + strings.Repeat(" ", 512*1024-len(record)-2) + "\n"
	for _, tc := range []struct {
		name, preceding string
		want            int
	}{
		{"at line start", "\n", 1},
		{"inside line", "x", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "boundary.jsonl")
			data := strings.Repeat(" ", 129*1024) + tc.preceding + tail
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			var seen int
			err := forEachRecentJSONLTailLine(t.Context(), path, func(line []byte) bool {
				if string(line) == record {
					seen++
				}
				return true
			})
			if err != nil || seen != tc.want {
				t.Fatalf("tail yielded %d complete records, want %d, error=%v", seen, tc.want, err)
			}
		})
	}
}
