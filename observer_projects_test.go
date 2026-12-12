package main

import (
	"slices"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestBuildProjectFocusAddsAllocationRiskAndConfidenceSummary(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "alpha-active",
			Processes: map[int]struct{}{1: {}, 2: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "alpha",
				ProjectSource: "transcript_cwd",
				ThreadSource:  "user",
				FirstEvent:    now.Add(-5 * time.Minute),
				LastEvent:     now.Add(-30 * time.Second),
				TokenUsage: snapshot.TokenUsage{
					InputTokens:  100,
					OutputTokens: 40,
					TotalTokens:  140,
				},
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "codex",
			SessionID: "alpha-stale",
			Processes: map[int]struct{}{3: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "alpha",
				ProjectSource: "transcript_cwd",
				ThreadSource:  "subagent",
				FirstEvent:    now.Add(-2 * time.Hour),
				LastEvent:     now.Add(-10 * time.Minute),
				TokenUsage: snapshot.TokenUsage{
					InputTokens:  25,
					OutputTokens: 10,
					TotalTokens:  35,
				},
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "claude",
			SessionID: "beta-active",
			Processes: map[int]struct{}{4: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "beta",
				ProjectSource: "transcript_cwd",
				ThreadSource:  "user",
				FirstEvent:    now.Add(-4 * time.Minute),
				LastEvent:     now.Add(-1 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{CommandHint: true},
		},
		{
			Tool:      "codex",
			SessionID: "beta-unknown",
			Processes: map[int]struct{}{5: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "beta",
				ProjectSource: "config_root_parent",
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, FallbackSessionID: true},
		},
	}

	projects := buildProjectFocus(observeSessions(sessions, nil, 90*time.Second, now), now)
	if len(projects) != 2 {
		t.Fatalf("expected 2 project snapshots, got %d", len(projects))
	}

	alpha := requireProjectSnapshot(t, projects, "alpha")
	if alpha.AttentionBasis != "process_count" {
		t.Fatalf("expected process_count attention basis, got %s", alpha.AttentionBasis)
	}
	if alpha.AttentionSharePct != 60 {
		t.Fatalf("expected alpha attention share 60.0, got %.1f", alpha.AttentionSharePct)
	}
	if alpha.StaleSessionCount != 1 {
		t.Fatalf("expected 1 stale alpha session, got %d", alpha.StaleSessionCount)
	}
	if alpha.RecentSessionCount != 1 {
		t.Fatalf("expected 1 recent alpha session, got %d", alpha.RecentSessionCount)
	}
	if alpha.MainAgentSessions != 1 || alpha.SubagentSessions != 1 || alpha.UnknownRoleSessions != 0 {
		t.Fatalf("unexpected alpha role split: main=%d subagent=%d unknown=%d", alpha.MainAgentSessions, alpha.SubagentSessions, alpha.UnknownRoleSessions)
	}
	if alpha.Confidence != "high" {
		t.Fatalf("expected alpha confidence high, got %s", alpha.Confidence)
	}
	if alpha.ProjectAttributionConfidence != "high" {
		t.Fatalf("expected alpha project attribution confidence high, got %s", alpha.ProjectAttributionConfidence)
	}
	if !slices.Equal(alpha.ConfidenceBreakdown, []snapshot.ConfidenceCountSnapshot{{Level: "high", Count: 2}}) {
		t.Fatalf("unexpected alpha confidence breakdown: %#v", alpha.ConfidenceBreakdown)
	}
	if !slices.Equal(alpha.ProjectAttributionSourceSummary, []snapshot.AttributionSourceCountSnapshot{{Source: "transcript_cwd", Count: 2}}) {
		t.Fatalf("unexpected alpha project attribution summary: %#v", alpha.ProjectAttributionSourceSummary)
	}
	if !slices.Equal(alpha.ProvenanceSummary, []snapshot.ProvenanceCountSnapshot{{Source: "transcript_path", Count: 2}}) {
		t.Fatalf("unexpected alpha provenance summary: %#v", alpha.ProvenanceSummary)
	}
	if alpha.TokenUsage == nil || *alpha.TokenUsage != (snapshot.TokenUsage{InputTokens: 125, OutputTokens: 50, TotalTokens: 175}) {
		t.Fatalf("unexpected alpha token usage: %+v", alpha.TokenUsage)
	}
	if len(alpha.Tools) != 1 || alpha.Tools[0].TokenUsage == nil || *alpha.Tools[0].TokenUsage != *alpha.TokenUsage {
		t.Fatalf("unexpected alpha tool token usage: %+v", alpha.Tools)
	}

	beta := requireProjectSnapshot(t, projects, "beta")
	if beta.AttentionSharePct != 40 {
		t.Fatalf("expected beta attention share 40.0, got %.1f", beta.AttentionSharePct)
	}
	if beta.MainAgentSessions != 1 || beta.SubagentSessions != 0 || beta.UnknownRoleSessions != 1 {
		t.Fatalf("unexpected beta role split: main=%d subagent=%d unknown=%d", beta.MainAgentSessions, beta.SubagentSessions, beta.UnknownRoleSessions)
	}
	if beta.Confidence != "medium" {
		t.Fatalf("expected beta confidence medium, got %s", beta.Confidence)
	}
	if beta.ProjectAttributionConfidence != "medium" {
		t.Fatalf("expected beta project attribution confidence medium, got %s", beta.ProjectAttributionConfidence)
	}
	if !slices.Contains(beta.ConfidenceReasons, "1 session mappings are low-confidence") {
		t.Fatalf("expected beta reasons to disclose low-confidence session, got %#v", beta.ConfidenceReasons)
	}
	if !slices.Contains(beta.ConfidenceReasons, "1 sessions are missing transcript timing") {
		t.Fatalf("expected beta reasons to disclose missing transcript timing, got %#v", beta.ConfidenceReasons)
	}
	if !slices.Contains(beta.ProjectAttributionReasons, "1 sessions rely on config-root parent fallback") {
		t.Fatalf("expected beta attribution reasons to disclose config-root fallback, got %#v", beta.ProjectAttributionReasons)
	}
	if !slices.Contains(beta.ProjectAttributionReasons, "project attribution mixes multiple evidence strengths") {
		t.Fatalf("expected beta attribution reasons to disclose mixed strength, got %#v", beta.ProjectAttributionReasons)
	}
	expectedAttribution := []snapshot.AttributionSourceCountSnapshot{
		{Source: "transcript_cwd", Count: 1},
		{Source: "config_root_parent", Count: 1},
	}
	if !slices.Equal(beta.ProjectAttributionSourceSummary, expectedAttribution) {
		t.Fatalf("unexpected beta attribution summary: %#v", beta.ProjectAttributionSourceSummary)
	}
	expectedProvenance := []snapshot.ProvenanceCountSnapshot{
		{Source: "transcript_path", Count: 1},
		{Source: "command_hint", Count: 1},
		{Source: "fallback_session_id", Count: 1},
	}
	if !slices.Equal(beta.ProvenanceSummary, expectedProvenance) {
		t.Fatalf("unexpected beta provenance summary: %#v", beta.ProvenanceSummary)
	}
}

func TestBuildProjectFocusKeepsTranscriptProjectAndCWDHighConfidence(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "alpha-explicit",
			Processes: map[int]struct{}{1: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "alpha",
				ProjectSource: "transcript_project",
				FirstEvent:    now.Add(-3 * time.Minute),
				LastEvent:     now.Add(-45 * time.Second),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
		{
			Tool:      "codex",
			SessionID: "alpha-cwd",
			Processes: map[int]struct{}{2: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "alpha",
				ProjectSource: "transcript_cwd",
				FirstEvent:    now.Add(-6 * time.Minute),
				LastEvent:     now.Add(-2 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
	}

	projects := buildProjectFocus(observeSessions(sessions, nil, 90*time.Second, now), now)
	if len(projects) != 1 {
		t.Fatalf("expected 1 project snapshot, got %d", len(projects))
	}

	alpha := requireProjectSnapshot(t, projects, "alpha")
	if alpha.ProjectAttributionConfidence != "high" {
		t.Fatalf("expected high project attribution confidence, got %s", alpha.ProjectAttributionConfidence)
	}
	if slices.Contains(alpha.ProjectAttributionReasons, "project attribution mixes multiple evidence strengths") {
		t.Fatalf("expected high-confidence transcript_project + transcript_cwd mix to avoid mixed-strength reason, got %#v", alpha.ProjectAttributionReasons)
	}
	if !slices.Equal(alpha.ProjectAttributionSourceSummary, []snapshot.AttributionSourceCountSnapshot{
		{Source: "transcript_project", Count: 1},
		{Source: "transcript_cwd", Count: 1},
	}) {
		t.Fatalf("unexpected project attribution summary: %#v", alpha.ProjectAttributionSourceSummary)
	}
}

func TestBuildProjectFocusKeepsMappedProcessSeparateFromRecentMovement(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSession{
		{
			Tool:      "codex",
			SessionID: "process-backed-session",
			Processes: map[int]struct{}{42: {}},
			Trace: &snapshot.SessionTrace{
				Project:       "bench",
				ProjectSource: "transcript_cwd",
				ThreadSource:  "user",
				FirstEvent:    now.Add(-2 * time.Hour),
				LastEvent:     now.Add(-20 * time.Minute),
			},
			Mapping: snapshot.LiveSessionMapping{TranscriptPath: true, ParsedTranscriptID: true},
		},
	}

	projects := buildProjectFocus(observeSessions(sessions, nil, 90*time.Second, now), now)
	bench := requireProjectSnapshot(t, projects, "bench")
	if bench.ActiveBurstCount != 0 {
		t.Fatalf("expected stale transcript movement to stay out of active burst count, got %d", bench.ActiveBurstCount)
	}
	if bench.StaleSessionCount != 1 {
		t.Fatalf("expected transcript freshness to remain stale, got %d", bench.StaleSessionCount)
	}
	if bench.ProcessCount != 1 {
		t.Fatalf("expected mapped process to remain visible as process pressure, got %d", bench.ProcessCount)
	}
	if len(bench.Tools) != 1 || bench.Tools[0].ActiveBurstCount != 0 || bench.Tools[0].ProcessCount != 1 {
		t.Fatalf("expected tool movement and process evidence to stay separate, got %#v", bench.Tools)
	}
}
