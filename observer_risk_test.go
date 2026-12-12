package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestBuildCandidateWorkitemsAndCoordinationRisk(t *testing.T) {
	sessions := []snapshot.LiveSessionSnapshot{
		{
			Tool:                         "codex",
			SessionID:                    "alpha-a",
			Project:                      "alpha",
			ProcessCount:                 2,
			Freshness:                    "active",
			Confidence:                   "high",
			ProjectAttributionSource:     "transcript_cwd",
			ProjectAttributionConfidence: "high",
			Provenance:                   []string{"transcript_path"},
		},
		{
			Tool:                         "codex",
			SessionID:                    "alpha-b",
			Project:                      "alpha",
			ProcessCount:                 1,
			Freshness:                    "active",
			Confidence:                   "medium",
			ProjectAttributionSource:     "config_root_parent",
			ProjectAttributionConfidence: "low",
			MissingTranscript:            true,
			Provenance:                   []string{"command_hint"},
		},
		{
			Tool:                         "claude",
			SessionID:                    "beta-a",
			Project:                      "beta",
			ProcessCount:                 1,
			Freshness:                    "stale",
			Confidence:                   "high",
			ProjectAttributionSource:     "transcript_cwd",
			ProjectAttributionConfidence: "high",
			Provenance:                   []string{"transcript_path"},
		},
	}

	workitems := buildCandidateWorkitems(sessions, nil)
	if len(workitems) != 2 {
		t.Fatalf("expected 2 candidate workitems, got %d", len(workitems))
	}

	alphaWorkitem := requireCandidateWorkitem(t, workitems, "alpha", "codex", "active")
	if alphaWorkitem.SessionCount != 2 || alphaWorkitem.ProcessCount != 3 {
		t.Fatalf("unexpected alpha workitem sizing: %#v", alphaWorkitem)
	}
	if alphaWorkitem.Canonical {
		t.Fatalf("candidate workitem must stay non-canonical")
	}
	if alphaWorkitem.InferenceMode != "project_tool_freshness" {
		t.Fatalf("unexpected inference mode: %s", alphaWorkitem.InferenceMode)
	}
	if alphaWorkitem.FallbackView != "project_anchored" {
		t.Fatalf("unexpected fallback view: %s", alphaWorkitem.FallbackView)
	}
	if alphaWorkitem.Confidence != "medium" {
		t.Fatalf("expected conservative medium confidence, got %s", alphaWorkitem.Confidence)
	}
	if alphaWorkitem.ProjectAttributionConfidence != "medium" {
		t.Fatalf("expected project attribution confidence medium, got %s", alphaWorkitem.ProjectAttributionConfidence)
	}
	if !slices.Equal(alphaWorkitem.SessionIDs, []string{"alpha-a", "alpha-b"}) {
		t.Fatalf("unexpected workitem session ids: %#v", alphaWorkitem.SessionIDs)
	}
	if !slices.Contains(alphaWorkitem.ConfidenceReasons, "grouped only by project + tool + freshness bucket") {
		t.Fatalf("expected conservative grouping reason, got %#v", alphaWorkitem.ConfidenceReasons)
	}
	if !slices.Equal(alphaWorkitem.ProvenanceSummary, []snapshot.ProvenanceCountSnapshot{
		{Source: "transcript_path", Count: 1},
		{Source: "command_hint", Count: 1},
	}) {
		t.Fatalf("unexpected workitem provenance summary: %#v", alphaWorkitem.ProvenanceSummary)
	}
	if !slices.Contains(alphaWorkitem.ProjectAttributionReasons, "1 sessions rely on config-root parent fallback") {
		t.Fatalf("expected project attribution fallback reason, got %#v", alphaWorkitem.ProjectAttributionReasons)
	}
	if !slices.Contains(alphaWorkitem.ProjectAttributionReasons, "project attribution mixes multiple evidence strengths") {
		t.Fatalf("expected project attribution mix reason, got %#v", alphaWorkitem.ProjectAttributionReasons)
	}
	if !slices.Equal(alphaWorkitem.ProjectAttributionSourceSummary, []snapshot.AttributionSourceCountSnapshot{
		{Source: "transcript_cwd", Count: 1},
		{Source: "config_root_parent", Count: 1},
	}) {
		t.Fatalf("unexpected workitem attribution summary: %#v", alphaWorkitem.ProjectAttributionSourceSummary)
	}

	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	processes := []snapshot.LiveProcessSnapshot{
		{PID: 1, MappedSessions: 1},
		{PID: 2, MappedSessions: 0},
		{PID: 3, MappedSessions: 1},
	}
	riskSessions := []snapshot.LiveSessionSnapshot{
		{SessionID: "s1", Project: "alpha", Tool: "codex", Freshness: "stale", Confidence: "low"},
		{SessionID: "s2", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
		{SessionID: "s3", Project: "beta", Tool: "claude", Freshness: "active", Confidence: "medium"},
		{SessionID: "s4", Project: "gamma", Tool: "codex", Freshness: "idle", Confidence: "low"},
	}
	projects := []snapshot.ProjectSnapshot{
		{Project: "alpha", SessionCount: 2, ActiveBurstCount: 1, RecentSessionCount: 2, AttentionSharePct: 34, ProcessCount: 2},
		{Project: "beta", SessionCount: 1, ActiveBurstCount: 1, RecentSessionCount: 1, AttentionSharePct: 33, ProcessCount: 1},
		{Project: "gamma", SessionCount: 1, ActiveBurstCount: 0, RecentSessionCount: 0, AttentionSharePct: 33, ProcessCount: 1},
	}
	candidateWorkitems := []snapshot.CandidateWorkitemSnapshot{
		{Project: "alpha", Tool: "codex", FreshnessBucket: "active", SessionCount: 1, Confidence: "high"},
		{Project: "alpha", Tool: "codex", FreshnessBucket: "stale", SessionCount: 1, Confidence: "medium"},
		{Project: "beta", Tool: "claude", FreshnessBucket: "active", SessionCount: 1, Confidence: "high"},
		{Project: "gamma", Tool: "codex", FreshnessBucket: "idle", SessionCount: 1, Confidence: "high"},
	}
	risk := buildCoordinationRisk(
		processes,
		riskSessions,
		projects,
		candidateWorkitems,
		snapshot.CurrentMetrics{SessionConcurrency: 4},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 5,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.StaleSessionCount != 1 {
		t.Fatalf("expected 1 stale session, got %d", risk.StaleSessionCount)
	}
	if risk.OrphanProcessCount != 1 {
		t.Fatalf("expected 1 orphan process, got %d", risk.OrphanProcessCount)
	}
	if risk.ChurnSessionCount != 3 {
		t.Fatalf("expected churn count 3, got %d", risk.ChurnSessionCount)
	}
	if risk.ProjectSpreadCount != 3 {
		t.Fatalf("expected project spread 3, got %d", risk.ProjectSpreadCount)
	}
	if risk.FragmentationPct != 75 {
		t.Fatalf("expected fragmentation 75.0, got %.1f", risk.FragmentationPct)
	}
	if risk.LoadRatioPct != 80 {
		t.Fatalf("expected load ratio 80.0, got %.1f", risk.LoadRatioPct)
	}
	if risk.LoadPeakValue != 5 || risk.LoadPeakSource != "seven_day_transcript_peak" {
		t.Fatalf("unexpected load peak: %#v", risk)
	}
	if risk.LowConfidenceSessionCount != 2 {
		t.Fatalf("expected 2 low-confidence sessions, got %d", risk.LowConfidenceSessionCount)
	}
	if risk.Posture != "observed" {
		t.Fatalf("expected neutral observed posture, got %s", risk.Posture)
	}

	gotSignalKinds := make([]string, 0, len(risk.Signals))
	for _, signal := range risk.Signals {
		gotSignalKinds = append(gotSignalKinds, signal.Kind)
	}
	wantSignalKinds := []string{
		"top_project_share",
		"sessions_without_recent_event",
		"unmatched_processes",
		"recent_sessions",
		"project_spread",
		"observed_peak_ratio",
		"low_confidence_mapping",
		"candidate_workitem_coverage",
	}
	if !slices.Equal(gotSignalKinds, wantSignalKinds) {
		t.Fatalf("unexpected risk signal order: want %v, got %v", wantSignalKinds, gotSignalKinds)
	}
	for _, signal := range risk.Signals {
		if signal.Severity != "observed" {
			t.Fatalf("expected neutral observed signal severity, got %#v", signal)
		}
	}
}

func TestBuildCoordinationRiskAddsAllocationSkewSignal(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSessionSnapshot{
		{SessionID: "alpha-codex", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
		{SessionID: "alpha-claude", Project: "alpha", Tool: "claude", Freshness: "active", Confidence: "high"},
		{SessionID: "beta-codex", Project: "beta", Tool: "codex", Freshness: "idle", Confidence: "high"},
	}
	risk := buildCoordinationRisk(
		[]snapshot.LiveProcessSnapshot{{PID: 1, MappedSessions: 1}},
		sessions,
		[]snapshot.ProjectSnapshot{
			{Project: "alpha", SessionCount: 2, ActiveBurstCount: 2, RecentSessionCount: 2, AttentionSharePct: 80, ProcessCount: 4},
			{Project: "beta", SessionCount: 1, ActiveBurstCount: 1, RecentSessionCount: 1, AttentionSharePct: 20, ProcessCount: 1},
		},
		[]snapshot.CandidateWorkitemSnapshot{
			{Project: "alpha", Tool: "codex", FreshnessBucket: "active", SessionCount: 1, Confidence: "high"},
			{Project: "alpha", Tool: "claude", FreshnessBucket: "active", SessionCount: 1, Confidence: "high"},
			{Project: "beta", Tool: "codex", FreshnessBucket: "idle", SessionCount: 1, Confidence: "high"},
		},
		snapshot.CurrentMetrics{SessionConcurrency: 3},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 10,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.ActiveProjectCount != 2 {
		t.Fatalf("expected 2 active projects, got %d", risk.ActiveProjectCount)
	}
	if risk.RecentProjectCount != 2 {
		t.Fatalf("expected 2 recent projects, got %d", risk.RecentProjectCount)
	}
	if risk.TopProject != "alpha" {
		t.Fatalf("expected alpha as top project, got %s", risk.TopProject)
	}
	if risk.TopProjectAttentionSharePct != 80 {
		t.Fatalf("expected 80.0 top attention share, got %.1f", risk.TopProjectAttentionSharePct)
	}

	signal := requireRiskSignal(t, risk.Signals, "top_project_share")
	if signal.Severity != "observed" {
		t.Fatalf("expected neutral observed severity, got %s", signal.Severity)
	}
	if !strings.Contains(signal.Evidence, "Project alpha has 80.0% of the observed project slice") {
		t.Fatalf("expected share evidence to name the top project, got %q", signal.Evidence)
	}
}

func TestBuildCoordinationRiskCountsMissingTranscriptSessionsInLowConfidenceSignal(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSessionSnapshot{
		{SessionID: "alpha-medium-missing", Project: "alpha", Tool: "codex", Freshness: "unknown", Confidence: "medium", MissingTranscript: true},
		{SessionID: "beta-low-missing", Project: "beta", Tool: "claude", Freshness: "unknown", Confidence: "low", MissingTranscript: true},
		{SessionID: "alpha-high", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
	}
	risk := buildCoordinationRisk(
		nil,
		sessions,
		[]snapshot.ProjectSnapshot{
			{Project: "alpha", SessionCount: 2, ActiveBurstCount: 1, RecentSessionCount: 1, AttentionSharePct: 67, ProcessCount: 2},
			{Project: "beta", SessionCount: 1, ActiveBurstCount: 0, RecentSessionCount: 0, AttentionSharePct: 33, ProcessCount: 1},
		},
		buildCandidateWorkitems(sessions, nil),
		snapshot.CurrentMetrics{SessionConcurrency: 3},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 5,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.LowConfidenceSessionCount != 2 {
		t.Fatalf("expected low-confidence/missing-transcript union count 2, got %d", risk.LowConfidenceSessionCount)
	}

	signal := requireRiskSignal(t, risk.Signals, "low_confidence_mapping")
	if !strings.Contains(signal.Evidence, "2 live sessions have low-confidence mapping or missing transcript timing") {
		t.Fatalf("expected low-confidence evidence summary, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "1 low-confidence") {
		t.Fatalf("expected low-confidence evidence to count only the low-confidence session once, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "2 missing transcript timing") {
		t.Fatalf("expected low-confidence evidence to include the medium-confidence missing-transcript session, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "overlaps deduplicated") {
		t.Fatalf("expected low-confidence evidence to disclose deduplicated overlap, got %q", signal.Evidence)
	}
}

func TestBuildCoordinationRiskIgnoresUnassignedBucketsForProjectSpread(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSessionSnapshot{
		{SessionID: "alpha", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
		{SessionID: "tmp", Project: "unassigned", Tool: "claude", Freshness: "active", Confidence: "low"},
	}
	risk := buildCoordinationRisk(
		nil,
		sessions,
		[]snapshot.ProjectSnapshot{
			{Project: "alpha", SessionCount: 1, ActiveBurstCount: 1, RecentSessionCount: 1, AttentionSharePct: 30, ProcessCount: 1},
			{Project: "unassigned", SessionCount: 1, ActiveBurstCount: 1, RecentSessionCount: 1, AttentionSharePct: 70, ProcessCount: 1},
		},
		buildCandidateWorkitems(sessions, nil),
		snapshot.CurrentMetrics{SessionConcurrency: 2},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 4,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.ActiveProjectCount != 1 {
		t.Fatalf("expected 1 active real project, got %d", risk.ActiveProjectCount)
	}
	if risk.RecentProjectCount != 1 {
		t.Fatalf("expected 1 recent real project, got %d", risk.RecentProjectCount)
	}
	if risk.TopProject != "alpha" {
		t.Fatalf("expected alpha as the top real project, got %s", risk.TopProject)
	}
	if risk.TopProjectAttentionSharePct != 100 {
		t.Fatalf("expected alpha to own 100.0%% of real-project attention, got %.1f", risk.TopProjectAttentionSharePct)
	}
	if risk.ProjectSpreadCount != 1 {
		t.Fatalf("expected project spread 1 after ignoring unassigned, got %d", risk.ProjectSpreadCount)
	}
	if risk.FragmentationPct != 0 {
		t.Fatalf("expected fragmentation 0.0 with only one real project, got %.1f", risk.FragmentationPct)
	}
	requireNoRiskSignal(t, risk.Signals, "project_spread")
	requireRiskSignal(t, risk.Signals, "top_project_share")
}

func TestBuildCoordinationRiskCountsDuplicateOverlapConservatively(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	sessions := []snapshot.LiveSessionSnapshot{
		{SessionID: "alpha-a", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
		{SessionID: "alpha-b", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
		{SessionID: "alpha-c", Project: "alpha", Tool: "claude", Freshness: "active", Confidence: "high"},
		{SessionID: "alpha-d", Project: "alpha", Tool: "codex", Freshness: "stale", Confidence: "high"},
		{SessionID: "alpha-e", Project: "alpha", Tool: "codex", Freshness: "stale", Confidence: "high"},
		{SessionID: "beta-a", Project: "beta", Tool: "codex", Freshness: "idle", Confidence: "high"},
		{SessionID: "beta-b", Project: "beta", Tool: "codex", Freshness: "idle", Confidence: "high"},
	}
	risk := buildCoordinationRisk(
		nil,
		sessions,
		[]snapshot.ProjectSnapshot{
			{Project: "alpha", SessionCount: 5, ActiveBurstCount: 3, AttentionSharePct: 57},
			{Project: "beta", SessionCount: 2, ActiveBurstCount: 0, AttentionSharePct: 43},
		},
		buildCandidateWorkitems(sessions, nil),
		snapshot.CurrentMetrics{SessionConcurrency: 7},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 10,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.DuplicateOverlapSuspicionCount != 2 {
		t.Fatalf("expected 2 duplicate/overlap suspicions, got %d", risk.DuplicateOverlapSuspicionCount)
	}
	if risk.DuplicateOverlapClusterCount != 2 {
		t.Fatalf("expected 2 duplicate/overlap clusters, got %d", risk.DuplicateOverlapClusterCount)
	}

	signal := requireRiskSignal(t, risk.Signals, "duplicate_overlap_candidates")
	if signal.Severity != "observed" {
		t.Fatalf("expected neutral observed severity, got %s", signal.Severity)
	}
	if !strings.Contains(signal.Evidence, "alpha/codex active x2") {
		t.Fatalf("expected active same-project/tool cluster in evidence, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "beta/codex idle x2") {
		t.Fatalf("expected idle same-project/tool cluster in evidence, got %q", signal.Evidence)
	}
	if strings.Contains(signal.Evidence, "stale") {
		t.Fatalf("stale sessions must not count toward duplicate/overlap evidence, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "not semantic identity") {
		t.Fatalf("expected conservative overlap wording, got %q", signal.Evidence)
	}
}

func TestBuildCoordinationRiskSummarizesCandidateCoverageAndConfidence(t *testing.T) {
	now := time.Date(2026, 6, 28, 12, 0, 0, 0, time.UTC)
	risk := buildCoordinationRisk(
		nil,
		[]snapshot.LiveSessionSnapshot{
			{SessionID: "alpha", Project: "alpha", Tool: "codex", Freshness: "active", Confidence: "high"},
			{SessionID: "beta", Project: "beta", Tool: "claude", Freshness: "active", Confidence: "high"},
			{SessionID: "gamma", Project: "beta", Tool: "codex", Freshness: "idle", Confidence: "medium"},
			{SessionID: "tmp", Tool: "codex", Freshness: "unknown", Confidence: "low"},
		},
		nil,
		[]snapshot.CandidateWorkitemSnapshot{
			{Project: "alpha", Tool: "codex", FreshnessBucket: "active", SessionCount: 1, Confidence: "high"},
			{Project: "beta", Tool: "claude", FreshnessBucket: "active", SessionCount: 2, Confidence: "medium"},
			{Project: "unassigned", Tool: "codex", FreshnessBucket: "unknown", SessionCount: 1, Confidence: "low"},
		},
		snapshot.CurrentMetrics{SessionConcurrency: 4},
		snapshot.HistoricPeaks{
			SevenDay: snapshot.PeakWindow{
				SessionConcurrency: snapshot.PeakPoint{
					Value: 10,
					At:    now.Add(-time.Hour).Format(time.RFC3339),
				},
			},
		},
		now,
		90*time.Second,
	)

	if risk.CandidateWorkitemCount != 3 {
		t.Fatalf("expected 3 candidate workitems, got %d", risk.CandidateWorkitemCount)
	}
	if risk.CandidateWorkitemCoveredSessionCount != 3 {
		t.Fatalf("expected 3 project-anchored candidate sessions, got %d", risk.CandidateWorkitemCoveredSessionCount)
	}
	if risk.CandidateWorkitemCoveragePct != 75 {
		t.Fatalf("expected 75.0 candidate coverage, got %.1f", risk.CandidateWorkitemCoveragePct)
	}
	if !slices.Equal(risk.CandidateWorkitemConfidenceBreakdown, []snapshot.ConfidenceCountSnapshot{
		{Level: "high", Count: 1},
		{Level: "medium", Count: 1},
		{Level: "low", Count: 1},
	}) {
		t.Fatalf("unexpected candidate confidence breakdown: %#v", risk.CandidateWorkitemConfidenceBreakdown)
	}

	signal := requireRiskSignal(t, risk.Signals, "candidate_workitem_coverage")
	if signal.Severity != "observed" {
		t.Fatalf("expected neutral observed severity, got %s", signal.Severity)
	}
	if !strings.Contains(signal.Evidence, "75.0% of live sessions") {
		t.Fatalf("expected candidate coverage in evidence, got %q", signal.Evidence)
	}
	if !strings.Contains(signal.Evidence, "1 high, 1 medium, 1 low") {
		t.Fatalf("expected candidate confidence mix in evidence, got %q", signal.Evidence)
	}
}

func TestBuildCandidateWorkitemsDedupesSharedProcessPIDs(t *testing.T) {
	sessions := []snapshot.LiveSessionSnapshot{
		{Tool: "claude", SessionID: "shared-1", Project: "alpha", Freshness: "active", ProcessCount: 1, Confidence: "high"},
		{Tool: "claude", SessionID: "shared-2", Project: "alpha", Freshness: "active", ProcessCount: 1, Confidence: "high"},
		{Tool: "claude", SessionID: "no-pid-evidence", Project: "alpha", Freshness: "active", ProcessCount: 2, Confidence: "high"},
	}
	sessionProcessIDs := map[string][]int{
		liveSessionKeyForID("claude", "shared-1"): {100},
		liveSessionKeyForID("claude", "shared-2"): {100},
	}

	workitems := buildCandidateWorkitems(sessions, sessionProcessIDs)
	if len(workitems) != 1 {
		t.Fatalf("expected 1 candidate workitem, got %d", len(workitems))
	}
	item := workitems[0]
	// PID 100 counts once even though two sessions share it; the session
	// without PID evidence falls back to its disclosed process count.
	if item.ProcessCount != 3 {
		t.Fatalf("expected deduped process count 3 (1 shared pid + 2 fallback), got %d", item.ProcessCount)
	}
	if item.SessionCount != 3 {
		t.Fatalf("expected 3 sessions in workitem, got %d", item.SessionCount)
	}
}
