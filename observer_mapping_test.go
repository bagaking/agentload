package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestBuildLiveSessionsTracksMappingEvidence(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	tracePath := "fixtures/trace-session.jsonl"
	fallbackPath := "fixtures/rollout-2026-06-28T10-00-00-fallback-session.jsonl"
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			tracePath: {
				Tool:       "codex",
				Path:       tracePath,
				SessionID:  "trace-session",
				Project:    "alpha",
				EventTimes: []time.Time{now},
				FirstEvent: now,
				LastEvent:  now,
			},
		},
	}
	processes := []snapshot.LiveProcess{
		{
			PID:          101,
			Tool:         "codex",
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: tracePath}},
		},
		{
			PID:          102,
			Tool:         "codex",
			SessionHints: []string{"trace-session"},
		},
		{
			PID:          103,
			Tool:         "codex",
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: fallbackPath, SessionIDHint: "fallback-session"}},
		},
	}

	sessions, _, _ := buildLiveSessionsAt(processes, data, 90*time.Second, time.Now())
	if len(sessions) != 2 {
		t.Fatalf("expected 2 live sessions, got %d", len(sessions))
	}

	traceSession := requireLiveSession(t, sessions, "trace-session")
	if !traceSession.Mapping.TranscriptPath {
		t.Fatalf("expected trace-backed session to record transcript_path provenance")
	}
	if !traceSession.Mapping.ParsedTranscriptID {
		t.Fatalf("expected trace-backed session to record parsed transcript evidence")
	}
	if !traceSession.Mapping.CommandHint {
		t.Fatalf("expected trace-backed session to preserve command_hint provenance")
	}
	if traceSession.Mapping.FallbackSessionID {
		t.Fatalf("expected trace-backed session not to need fallback session id")
	}

	fallbackSession := requireLiveSession(t, sessions, "fallback-session")
	if !fallbackSession.Mapping.TranscriptPath {
		t.Fatalf("expected fallback session to preserve transcript_path provenance")
	}
	if fallbackSession.Mapping.ParsedTranscriptID {
		t.Fatalf("expected fallback session not to claim parsed transcript evidence")
	}
	if !fallbackSession.Mapping.FallbackSessionID {
		t.Fatalf("expected fallback session to disclose fallback session id provenance")
	}
	if fallbackSession.Trace != nil {
		t.Fatalf("expected fallback session to remain without transcript timing")
	}
}

func TestBuildLiveSessionsMergesFallbackTranscriptAndMatchingHint(t *testing.T) {
	fallbackPath := "fixtures/rollout-2026-06-28T10-00-00-fallback-session.jsonl"
	processes := []snapshot.LiveProcess{
		{
			PID:          101,
			Tool:         "codex",
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: fallbackPath, SessionIDHint: "fallback-session"}},
			SessionHints: []string{"fallback-session"},
		},
	}

	sessions, _, _ := buildLiveSessionsAt(processes, &snapshot.TranscriptData{Traces: map[string]*snapshot.SessionTrace{}}, 90*time.Second, time.Now())
	if len(sessions) != 1 {
		t.Fatalf("expected 1 merged live session, got %d", len(sessions))
	}

	session := requireLiveSession(t, sessions, "fallback-session")
	if session.Path != fallbackPath {
		t.Fatalf("expected merged session to keep transcript path %q, got %q", fallbackPath, session.Path)
	}
	if len(session.Processes) != 1 {
		t.Fatalf("expected one process counted once, got %d", len(session.Processes))
	}
	if !session.Mapping.TranscriptPath || !session.Mapping.CommandHint || !session.Mapping.FallbackSessionID {
		t.Fatalf("expected merged session provenance to keep transcript_path, command_hint, and fallback_session_id: %#v", session.Mapping)
	}
	if session.Mapping.ParsedTranscriptID {
		t.Fatalf("expected fallback + hint session not to claim parsed transcript evidence")
	}
}

func TestBuildLiveSessionsParsedTranscriptIDWinsOverConflictingHint(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	tracePath := "fixtures/trace-session.jsonl"
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			tracePath: {
				Tool:       "codex",
				Path:       tracePath,
				SessionID:  "trace-session",
				EventTimes: []time.Time{now},
				FirstEvent: now.Add(-time.Minute),
				LastEvent:  now,
			},
		},
	}
	processes := []snapshot.LiveProcess{
		{
			PID:          201,
			Tool:         "codex",
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: tracePath}},
			SessionHints: []string{"conflicting-session"},
		},
	}

	sessions, mappings, notes := buildLiveSessionsAt(processes, data, 90*time.Second, time.Now())
	if len(sessions) != 1 {
		t.Fatalf("expected 1 live session after ignoring the weaker hint, got %d", len(sessions))
	}

	session := requireLiveSession(t, sessions, "trace-session")
	if !session.Mapping.TranscriptPath || !session.Mapping.ParsedTranscriptID {
		t.Fatalf("expected parsed transcript evidence to win, got %#v", session.Mapping)
	}
	if session.Mapping.CommandHint {
		t.Fatalf("expected conflicting command hint to be ignored for mapping provenance")
	}
	if !slices.Contains(notes, `PID 201 codex ignored weaker command hint "conflicting-session" because parsed transcript session id "trace-session" won.`) {
		t.Fatalf("expected conflict note, got %#v", notes)
	}

	processSnapshots := projectLiveProcessesWithSessions(processes, nil, nil, mappings)
	if len(processSnapshots) != 1 {
		t.Fatalf("expected 1 process snapshot, got %d", len(processSnapshots))
	}
	if processSnapshots[0].MappedSessions != 1 {
		t.Fatalf("expected 1 mapped session after normalization, got %d", processSnapshots[0].MappedSessions)
	}
	if !slices.Equal(processSnapshots[0].SessionIDs, []string{"trace-session"}) {
		t.Fatalf("unexpected normalized process session ids: %#v", processSnapshots[0].SessionIDs)
	}
}

func TestBuildLiveSessionsParsedTranscriptIDSuppressesConflictingHintFromSiblingFallbackFile(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	tracePath := "fixtures/trace-session.jsonl"
	fallbackPath := "fixtures/rollout-2026-06-28T10-00-00-fallback-session.jsonl"
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			tracePath: {
				Tool:       "codex",
				Path:       tracePath,
				SessionID:  "trace-session",
				EventTimes: []time.Time{now},
				FirstEvent: now.Add(-time.Minute),
				LastEvent:  now,
			},
		},
	}
	processes := []snapshot.LiveProcess{
		{
			PID:  202,
			Tool: "codex",
			SessionFiles: []snapshot.TranscriptFile{
				{Tool: "codex", Path: tracePath},
				{Tool: "codex", Path: fallbackPath, SessionIDHint: "fallback-session"},
			},
			SessionHints: []string{"conflicting-session"},
		},
	}

	sessions, mappings, notes := buildLiveSessionsAt(processes, data, 90*time.Second, time.Now())
	if len(sessions) != 1 {
		t.Fatalf("expected only the parsed live session to survive normalization, got %d", len(sessions))
	}

	session := requireLiveSession(t, sessions, "trace-session")
	if !session.Mapping.TranscriptPath || !session.Mapping.ParsedTranscriptID {
		t.Fatalf("expected parsed transcript evidence to win, got %#v", session.Mapping)
	}
	if session.Mapping.CommandHint {
		t.Fatalf("expected conflicting command hint to stay ignored, got %#v", session.Mapping)
	}
	if !slices.Contains(notes, `PID 202 codex ignored weaker command hint "conflicting-session" because parsed transcript session id "trace-session" won.`) {
		t.Fatalf("expected ignored weaker hint note, got %#v", notes)
	}

	processSnapshots := projectLiveProcessesWithSessions(processes, nil, nil, mappings)
	if len(processSnapshots) != 1 {
		t.Fatalf("expected 1 process snapshot, got %d", len(processSnapshots))
	}
	if processSnapshots[0].MappedSessions != 1 {
		t.Fatalf("expected 1 mapped session after normalization, got %d", processSnapshots[0].MappedSessions)
	}
	if !slices.Equal(processSnapshots[0].SessionIDs, []string{"trace-session"}) {
		t.Fatalf("unexpected normalized process session ids: %#v", processSnapshots[0].SessionIDs)
	}
}

func TestBuildLiveSessionsPrefersCommandHintOverFilenameFallback(t *testing.T) {
	fallbackPath := "fixtures/rollout-2026-06-28T10-00-00-fallback-session.jsonl"
	processes := []snapshot.LiveProcess{
		{
			PID:          202,
			Tool:         "codex",
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: fallbackPath, SessionIDHint: "fallback-session"}},
			SessionHints: []string{"hint-session"},
		},
	}

	sessions, mappings, notes := buildLiveSessionsAt(processes, &snapshot.TranscriptData{Traces: map[string]*snapshot.SessionTrace{}}, 90*time.Second, time.Now())
	if len(sessions) != 1 {
		t.Fatalf("expected 1 live session, got %d", len(sessions))
	}

	session := requireLiveSession(t, sessions, "hint-session")
	if !session.Mapping.TranscriptPath {
		t.Fatalf("expected transcript_path provenance to remain visible")
	}
	if session.Mapping.ParsedTranscriptID {
		t.Fatalf("expected command-hint mapping not to claim parsed transcript evidence")
	}
	if !session.Mapping.CommandHint {
		t.Fatalf("expected command hint to become the primary session-id evidence")
	}
	if session.Mapping.FallbackSessionID {
		t.Fatalf("expected differing filename fallback to remain secondary and not claim session-id provenance")
	}
	if session.Trace != nil {
		t.Fatalf("expected command-hint mapping without parsed trace to remain untraced")
	}
	if !slices.Contains(notes, `PID 202 codex ignored weaker filename-derived fallback session id "fallback-session" from fixtures/rollout-2026-06-28T10-00-00-fallback-session.jsonl in favor of command hint "hint-session".`) {
		t.Fatalf("expected fallback conflict note, got %#v", notes)
	}

	processSnapshots := projectLiveProcessesWithSessions(processes, nil, nil, mappings)
	if len(processSnapshots) != 1 {
		t.Fatalf("expected 1 process snapshot, got %d", len(processSnapshots))
	}
	if processSnapshots[0].MappedSessions != 1 {
		t.Fatalf("expected 1 mapped session after normalization, got %d", processSnapshots[0].MappedSessions)
	}
	if !slices.Equal(processSnapshots[0].SessionIDs, []string{"hint-session"}) {
		t.Fatalf("unexpected normalized process session ids: %#v", processSnapshots[0].SessionIDs)
	}
}

func TestBuildLiveSessionsIncludesRecentTranscriptOnlySubagents(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	tracePath := "fixtures/subagent.jsonl"
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			tracePath: {
				Tool:             "trae",
				Path:             tracePath,
				SessionID:        "subagent-session",
				ThreadSource:     "subagent",
				ParentThreadID:   "main-session",
				AgentRole:        "reviewer",
				AgentNickname:    "Hilbert",
				RoleHintSource:   "transcript_metadata",
				Project:          "agentload",
				ProjectSource:    "transcript_cwd",
				EventTimes:       []time.Time{now.Add(-30 * time.Second)},
				FirstEvent:       now.Add(-2 * time.Minute),
				LastEvent:        now.Add(-30 * time.Second),
				IndependentlyRun: false,
			},
		},
	}

	sessions, _, notes := buildLiveSessionsAt(nil, data, 90*time.Second, now)
	if len(sessions) != 1 {
		t.Fatalf("expected 1 transcript-only session, got %d", len(sessions))
	}
	session := requireLiveSession(t, sessions, "subagent-session")
	if len(session.Processes) != 0 {
		t.Fatalf("expected no mapped processes, got %d", len(session.Processes))
	}
	if !session.Mapping.TranscriptPath || !session.Mapping.TranscriptActivity || !session.Mapping.ParsedTranscriptID {
		t.Fatalf("expected transcript-only provenance, got %#v", session.Mapping)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], "recent transcript-backed sessions") {
		t.Fatalf("expected transcript-only inclusion note, got %#v", notes)
	}

	snapshots := projectLiveSessions(observeSessions(sessions, nil, 90*time.Second, now), 90*time.Second)
	item := requireLiveSessionSnapshot(t, snapshots, "subagent-session")
	if !item.ActiveBurst {
		t.Fatalf("expected recent transcript-only session to count as active burst")
	}
	if item.SessionRole != "subagent" || item.RoleConfidence != "high" {
		t.Fatalf("expected high-confidence subagent role, got role=%q confidence=%q reasons=%v", item.SessionRole, item.RoleConfidence, item.RoleReasons)
	}
	if item.ThreadSource != "subagent" || item.ParentThreadID != "main-session" {
		t.Fatalf("expected relationship metadata to be exposed, got thread_source=%q parent_thread_id=%q", item.ThreadSource, item.ParentThreadID)
	}
	if item.AgentRole != "reviewer" || item.AgentNickname != "Hilbert" || item.RoleHintSource != "transcript_metadata" {
		t.Fatalf("expected agent metadata to be exposed, got role=%q nickname=%q hint=%q", item.AgentRole, item.AgentNickname, item.RoleHintSource)
	}
	if item.IndependentlyRun {
		t.Fatalf("expected subagent transcript not to be marked independently resumable")
	}
	if item.ProcessCount != 0 {
		t.Fatalf("expected process count 0 for transcript-only session, got %d", item.ProcessCount)
	}

	summary := buildSnapshotSummary(nil, snapshots, buildProjectFocus(observeSessions(sessions, nil, 90*time.Second, now), now))
	if summary.ActiveSessions != 1 || summary.SubagentSessions != 1 || summary.MainAgentSessions != 0 {
		t.Fatalf("unexpected summary role/session counts: %#v", summary)
	}
}

func TestBuildLiveSessionsPropagatesHostApps(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	tracePath := "fixtures/host-session.jsonl"
	host := &snapshot.HostApp{PID: 200, Name: "Terminal", BundlePath: filepath.Join("fixtures", "Terminal.app")}
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			tracePath: {
				Tool:       "codex",
				Path:       tracePath,
				SessionID:  "host-session",
				Project:    "agentload",
				EventTimes: []time.Time{now.Add(-10 * time.Second)},
				FirstEvent: now.Add(-2 * time.Minute),
				LastEvent:  now.Add(-10 * time.Second),
			},
		},
	}
	processes := []snapshot.LiveProcess{
		{
			PID:          501,
			Tool:         "codex",
			Command:      `codex --thread-id host-session`,
			HostApp:      host,
			SessionFiles: []snapshot.TranscriptFile{{Tool: "codex", Path: tracePath}},
		},
	}

	sessions, mappings, notes := buildLiveSessionsAt(processes, data, 90*time.Second, now)
	if len(notes) != 0 {
		t.Fatalf("expected no notes, got %#v", notes)
	}
	session := requireLiveSession(t, sessions, "host-session")
	if len(session.HostApps) != 1 {
		t.Fatalf("expected one host app on live session, got %#v", session.HostApps)
	}
	if got := session.HostApps[host.PID]; got.Name != host.Name || got.BundlePath != host.BundlePath {
		t.Fatalf("unexpected session host app: %#v", got)
	}

	processSnapshots := projectLiveProcessesWithSessions(processes, nil, nil, mappings)
	if len(processSnapshots) != 1 || processSnapshots[0].HostApp == nil {
		t.Fatalf("expected host app on process snapshot: %#v", processSnapshots)
	}
	if processSnapshots[0].HostApp.Name != host.Name {
		t.Fatalf("unexpected process host app: %#v", processSnapshots[0].HostApp)
	}

	sessionSnapshots := projectLiveSessions(observeSessions(sessions, nil, 90*time.Second, now), 90*time.Second)
	item := requireLiveSessionSnapshot(t, sessionSnapshots, "host-session")
	if len(item.HostApps) != 1 {
		t.Fatalf("expected one host app on session snapshot, got %#v", item.HostApps)
	}
	if item.HostApps[0].PID != host.PID || item.HostApps[0].Name != host.Name {
		t.Fatalf("unexpected snapshot host app: %#v", item.HostApps[0])
	}
}

func TestBuildLiveSessionsExcludesOldTranscriptOnlySessions(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	data := &snapshot.TranscriptData{
		Traces: map[string]*snapshot.SessionTrace{
			"fixtures/old.jsonl": {
				Tool:       "trae",
				Path:       "fixtures/old.jsonl",
				SessionID:  "old-session",
				EventTimes: []time.Time{now.Add(-2 * time.Hour)},
				FirstEvent: now.Add(-2 * time.Hour),
				LastEvent:  now.Add(-2 * time.Hour),
			},
		},
	}

	sessions, _, _ := buildLiveSessionsAt(nil, data, 90*time.Second, now)
	if len(sessions) != 0 {
		t.Fatalf("expected old transcript-only sessions to stay out of current sessions, got %d", len(sessions))
	}
}
