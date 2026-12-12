package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestProjectLiveSessionsExposeFreshnessConfidenceAndProvenance(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	projectCodexRoot := filepath.Join(root, "agentload", ".codex")
	if err := os.MkdirAll(filepath.Join(projectCodexRoot, "sessions"), 0o755); err != nil {
		t.Fatalf("mkdir codex sessions: %v", err)
	}
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "trace-session",
			Path:      "fixtures/trace-session.jsonl",
			Processes: map[int]struct{}{1: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "alpha",
				ProjectSource: "transcript_cwd",
				FirstEvent:    now.Add(-10 * time.Minute),
				LastEvent:     now.Add(-30 * time.Second),
				EventTimes: []time.Time{
					now.Add(-10 * time.Minute),
					now.Add(-9 * time.Minute),
					now.Add(-30 * time.Second),
				},
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "claude",
			SessionID: "hint-session",
			Path:      "fixtures/hint-session.jsonl",
			Processes: map[int]struct{}{2: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "beta",
				ProjectSource: "transcript_project",
				FirstEvent:    now.Add(-5 * time.Minute),
				LastEvent:     now.Add(-2 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{CommandHint: true},
		},
		{
			Tool:      "codex",
			SessionID: "root-session",
			Path:      filepath.Join(projectCodexRoot, "sessions", "root-session.jsonl"),
			Processes: map[int]struct{}{3: {}},
			Mapping:   snapshot.LiveSessionMapping{TranscriptPath: true, FallbackSessionID: true},
		},
		{
			Tool:      "codex",
			SessionID: "fallback-session",
			Path:      filepath.Join(os.TempDir(), "fallback-session.jsonl"),
			Processes: map[int]struct{}{4: {}},
			Mapping:   snapshot.LiveSessionMapping{TranscriptPath: true, FallbackSessionID: true},
		},
		{
			Tool:      "codex",
			SessionID: "stale-session",
			Path:      "fixtures/stale-session.jsonl",
			Processes: map[int]struct{}{5: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "gamma",
				ProjectSource: "transcript_cwd",
				FirstEvent:    now.Add(-20 * time.Minute),
				LastEvent:     now.Add(-6 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
	}

	snap := projectLiveSessions(observeSessions(sessions, nil, 90*time.Second, now), 90*time.Second)

	traceSession := requireLiveSessionSnapshot(t, snap, "trace-session")
	if traceSession.Freshness != "active" {
		t.Fatalf("expected active freshness, got %s", traceSession.Freshness)
	}
	if traceSession.Confidence != "high" {
		t.Fatalf("expected high confidence, got %s", traceSession.Confidence)
	}
	if traceSession.MappingMethod != "transcript_path" {
		t.Fatalf("expected transcript_path mapping method, got %s", traceSession.MappingMethod)
	}
	if traceSession.MissingTranscript {
		t.Fatalf("expected trace-backed session to keep transcript timing")
	}
	if !traceSession.ActiveBurst {
		t.Fatalf("expected active session to contribute to active burst")
	}
	if traceSession.ObservedDurationSeconds != 570 || traceSession.ActiveDurationSeconds != 75 || traceSession.IdleDurationSeconds != 495 {
		t.Fatalf("unexpected session durations: observed=%d active=%d idle=%d", traceSession.ObservedDurationSeconds, traceSession.ActiveDurationSeconds, traceSession.IdleDurationSeconds)
	}
	if !slices.Equal(traceSession.Provenance, []string{"transcript_path"}) {
		t.Fatalf("unexpected provenance: %#v", traceSession.Provenance)
	}
	if traceSession.ProjectAttributionSource != "transcript_cwd" {
		t.Fatalf("expected transcript_cwd attribution, got %s", traceSession.ProjectAttributionSource)
	}
	if traceSession.ProjectAttributionConfidence != "high" {
		t.Fatalf("expected high project attribution confidence, got %s", traceSession.ProjectAttributionConfidence)
	}

	hintSession := requireLiveSessionSnapshot(t, snap, "hint-session")
	if hintSession.Freshness != "idle" {
		t.Fatalf("expected idle freshness, got %s", hintSession.Freshness)
	}
	if hintSession.Confidence != "medium" {
		t.Fatalf("expected medium confidence for command-hint mapping, got %s", hintSession.Confidence)
	}
	if hintSession.MappingMethod != "command_hint" {
		t.Fatalf("expected command_hint mapping method, got %s", hintSession.MappingMethod)
	}
	if !slices.Contains(hintSession.ConfidenceReasons, "mapped from command hint instead of a parsed transcript session id") {
		t.Fatalf("expected command-hint reason to stay explicit, got %#v", hintSession.ConfidenceReasons)
	}
	if !slices.Equal(hintSession.Provenance, []string{"command_hint"}) {
		t.Fatalf("unexpected command-hint provenance: %#v", hintSession.Provenance)
	}
	if hintSession.ProjectAttributionSource != "transcript_project" {
		t.Fatalf("expected transcript_project attribution, got %s", hintSession.ProjectAttributionSource)
	}

	rootSession := requireLiveSessionSnapshot(t, snap, "root-session")
	if rootSession.Project != "agentload" {
		t.Fatalf("expected config-root fallback project agentload, got %q", rootSession.Project)
	}
	if rootSession.ProjectAttributionSource != "config_root_parent" {
		t.Fatalf("expected config_root_parent attribution, got %s", rootSession.ProjectAttributionSource)
	}
	if rootSession.ProjectAttributionConfidence != "low" {
		t.Fatalf("expected low config-root attribution confidence, got %s", rootSession.ProjectAttributionConfidence)
	}
	if !slices.Contains(rootSession.ProjectAttributionReasons, "fell back to the parent of the local .codex config root") {
		t.Fatalf("expected config-root fallback reason, got %#v", rootSession.ProjectAttributionReasons)
	}

	fallbackSession := requireLiveSessionSnapshot(t, snap, "fallback-session")
	if fallbackSession.Freshness != "unknown" {
		t.Fatalf("expected unknown freshness without transcript timing, got %s", fallbackSession.Freshness)
	}
	if fallbackSession.Confidence != "low" {
		t.Fatalf("expected low confidence for fallback session, got %s", fallbackSession.Confidence)
	}
	if fallbackSession.MappingMethod != "fallback_session_id" {
		t.Fatalf("expected fallback_session_id mapping method when no parsed transcript id exists, got %s", fallbackSession.MappingMethod)
	}
	if !fallbackSession.MissingTranscript {
		t.Fatalf("expected fallback session to disclose missing transcript timing")
	}
	if fallbackSession.Project != "" {
		t.Fatalf("expected generic tmp path to stay unassigned, got %q", fallbackSession.Project)
	}
	if fallbackSession.ProjectAttributionSource != "unassigned" {
		t.Fatalf("expected unassigned project attribution, got %s", fallbackSession.ProjectAttributionSource)
	}
	if !slices.Contains(fallbackSession.ProjectAttributionReasons, "generic temporary path does not identify a project") {
		t.Fatalf("expected generic temporary path reason, got %#v", fallbackSession.ProjectAttributionReasons)
	}
	if !slices.Contains(fallbackSession.ConfidenceReasons, "session id falls back to filename-derived evidence") {
		t.Fatalf("expected fallback reason to stay explicit, got %#v", fallbackSession.ConfidenceReasons)
	}
	if !slices.Equal(fallbackSession.Provenance, []string{"transcript_path", "fallback_session_id"}) {
		t.Fatalf("unexpected fallback provenance: %#v", fallbackSession.Provenance)
	}

	staleSession := requireLiveSessionSnapshot(t, snap, "stale-session")
	if staleSession.Freshness != "stale" {
		t.Fatalf("expected stale freshness, got %s", staleSession.Freshness)
	}
}

func TestProjectLiveSessionsExposeTokenUsage(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "token-session",
			Processes: map[int]struct{}{
				1: {},
			},
			Trace: &snapshot.SessionTrace{
				Project:       "agentload",
				ProjectSource: "transcript_cwd",
				ThreadSource:  "user",
				FirstEvent:    now.Add(-2 * time.Minute),
				LastEvent:     now.Add(-30 * time.Second),
				EventTimes: []time.Time{
					now.Add(-2 * time.Minute),
					now.Add(-30 * time.Second),
				},
				TokenUsage: snapshot.TokenUsage{
					InputTokens:              1200,
					OutputTokens:             340,
					CacheCreationInputTokens: 80,
					CacheReadInputTokens:     160,
					ReasoningOutputTokens:    45,
					TotalTokens:              1780,
				},
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
	}

	snap := projectLiveSessions(observeSessions(sessions, nil, 90*time.Second, now), 90*time.Second)
	item := requireLiveSessionSnapshot(t, snap, "token-session")
	if item.TokenUsage == nil {
		t.Fatalf("expected token usage")
	}
	if *item.TokenUsage != sessions[0].Trace.TokenUsage {
		t.Fatalf("unexpected token usage: %+v", *item.TokenUsage)
	}
}

func TestSessionNeedsReviewObservation(t *testing.T) {
	cases := []struct {
		name        string
		role        string
		freshness   string
		activeBurst bool
		want        bool
	}{
		{name: "main active", role: "main", freshness: "active", activeBurst: true, want: false},
		{name: "main idle", role: "main", freshness: "idle", want: true},
		{name: "main stale", role: "main", freshness: "stale", want: false},
		{name: "main unknown freshness", role: "main", freshness: "unknown", want: false},
		{name: "subagent active", role: "subagent", freshness: "active", activeBurst: true, want: false},
		{name: "subagent idle", role: "subagent", freshness: "idle", want: false},
		{name: "subagent stale", role: "subagent", freshness: "stale", want: false},
		{name: "subagent unknown freshness", role: "subagent", freshness: "unknown", want: false},
		{name: "unknown role idle", role: "unknown", freshness: "idle", want: false},
		{name: "unknown role stale", role: "unknown", freshness: "stale", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			observation := liveSessionObservation{Freshness: tc.freshness, ActiveBurst: tc.activeBurst}
			if got := sessionNeedsReviewObservation(tc.role, observation); got != tc.want {
				t.Fatalf("sessionNeedsReviewObservation(%q, %q) = %v, want %v", tc.role, tc.freshness, got, tc.want)
			}
		})
	}
}

func TestAttentionStateForSessionUsesOnlyObservedEvidence(t *testing.T) {
	cases := []struct {
		name, role, freshness, wantState string
		missing, active                  bool
	}{
		{name: "working", role: "main", freshness: "active", active: true, wantState: attentionStateWorking},
		{name: "needs review", role: "main", freshness: "idle", wantState: attentionStateNeedsReview},
		{name: "stale is unknown", role: "main", freshness: "stale", wantState: attentionStateUnknown},
		{name: "missing timing", role: "main", missing: true, wantState: attentionStateUnknown},
		{name: "unknown role", role: "unknown", freshness: "active", wantState: attentionStateUnknown},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			state, reason := attentionStateForSession(tc.role, liveSessionObservation{Freshness: tc.freshness, ActiveBurst: tc.active, MissingTranscript: tc.missing})
			if state != tc.wantState || reason == "" {
				t.Fatalf("attentionStateForSession(%q, %+v) = %q, %q", tc.role, tc, state, reason)
			}
		})
	}
}

// TestStaleAttentionReasonDoesNotClaimMissingEvidence separates the two ways a
// session reaches attention state "unknown". Stale gets there from a measured
// transcript age; missing timing gets there from no evidence at all. Sharing one
// reason string reports 81 of this machine's 92 unknown sessions -- every one of
// them carrying a measured last_event_age -- as having no evidence, which is the
// mirror of rendering unknown as zero: rendering a successful measurement as
// unknown.
func TestStaleAttentionReasonDoesNotClaimMissingEvidence(t *testing.T) {
	_, staleReason := attentionStateForSession("main", liveSessionObservation{Freshness: freshnessStale})
	_, absentReason := attentionStateForSession("main", liveSessionObservation{MissingTranscript: true})

	if staleReason == absentReason {
		t.Fatalf("stale and missing-timing sessions share one reason %q, so a measured age reads as absent evidence", staleReason)
	}
	if strings.Contains(staleReason, "no current attention state evidence") {
		t.Fatalf("stale reason claims there is no evidence, but freshness was measured: %q", staleReason)
	}
}

func TestProjectLiveSessionsComputesNeedsReview(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	idleGap := 90 * time.Second
	mainSession := func(id string, lastEvent time.Time) snapshot.LiveSession {
		trace := &snapshot.SessionTrace{
			Tool:         "claude",
			SessionID:    id,
			ThreadSource: "user",
		}
		if !lastEvent.IsZero() {
			trace.EventTimes = []time.Time{lastEvent}
			trace.FirstEvent = lastEvent
			trace.LastEvent = lastEvent
		}
		return snapshot.LiveSession{
			Tool:      "claude",
			SessionID: id,
			Path:      "fixtures/" + id + ".jsonl",
			Trace:     trace,
			Mapping:   snapshot.LiveSessionMapping{ParsedTranscriptID: true},
		}
	}
	subSession := mainSession("sub-stale", now.Add(-time.Hour))
	subSession.Trace.ThreadSource = "subagent"
	sessions := []snapshot.LiveSession{
		mainSession("main-active", now.Add(-30*time.Second)),
		mainSession("main-idle", now.Add(-3*time.Minute)),
		mainSession("main-stale", now.Add(-time.Hour)),
		mainSession("main-no-timing", time.Time{}),
		subSession,
	}

	snapshots := projectLiveSessions(observeSessions(sessions, nil, idleGap, now), idleGap)
	want := map[string]bool{
		"main-active":    false,
		"main-idle":      true,
		"main-stale":     false,
		"main-no-timing": false,
		"sub-stale":      false,
	}
	if len(snapshots) != len(want) {
		t.Fatalf("expected %d session snapshots, got %d", len(want), len(snapshots))
	}
	for _, snap := range snapshots {
		expected, ok := want[snap.SessionID]
		if !ok {
			t.Fatalf("unexpected session %q", snap.SessionID)
		}
		if snap.NeedsReview != expected {
			t.Fatalf("session %q (freshness %q): NeedsReview = %v, want %v", snap.SessionID, snap.Freshness, snap.NeedsReview, expected)
		}
	}
}

// Partial movement evidence can show that a session moved, never that it
// stopped. Cursor writes its transcript in batches, so an idle Cursor main
// session may still be working and is not reported as waiting for review.
func TestProjectLiveSessionsDoesNotFlagIdleSessionsWithPartialMovement(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	idle := now.Add(-3 * time.Minute)
	session := func(tool string) snapshot.LiveSession {
		trace := &snapshot.SessionTrace{Tool: tool, SessionID: tool + "-idle", IndependentlyRun: true, EventTimes: []time.Time{idle}, FirstEvent: idle, LastEvent: idle}
		return snapshot.LiveSession{Tool: tool, SessionID: tool + "-idle", Path: "fixtures/" + tool + ".jsonl", Trace: trace, Mapping: snapshot.LiveSessionMapping{ParsedTranscriptID: true}}
	}
	snapshots := projectLiveSessions(observeSessions([]snapshot.LiveSession{session("cursor"), session("claude")}, defaultCodingAgentRegistry(Config{}), 90*time.Second, now), 90*time.Second)
	byTool := map[string]snapshot.LiveSessionSnapshot{}
	for _, snap := range snapshots {
		byTool[snap.Tool] = snap
	}
	if cursor := byTool["cursor"]; cursor.Freshness != freshnessIdle || cursor.NeedsReview || cursor.AttentionState != attentionStateUnknown {
		t.Fatalf("an idle session with partial movement evidence was flagged for review: %+v", cursor)
	}
	if claude := byTool["claude"]; !claude.NeedsReview || claude.AttentionState != attentionStateNeedsReview {
		t.Fatalf("an idle main session with per-event timestamps must still need review: %+v", claude)
	}
}
