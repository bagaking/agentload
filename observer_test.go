package main

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestDefaultConfigUsesLowerEnergyRefreshCadence(t *testing.T) {
	cfg := defaultConfig()
	if cfg.RefreshInterval != 5*time.Minute {
		t.Fatalf("expected default refresh interval 5m, got %s", cfg.RefreshInterval)
	}
	if cfg.TranscriptCacheTTL != 60*time.Second {
		t.Fatalf("expected default transcript cache ttl 60s, got %s", cfg.TranscriptCacheTTL)
	}
	if !selectableRefreshInterval(30*time.Second) || !selectableRefreshInterval(5*time.Minute) || !selectableRefreshInterval(0) {
		t.Fatalf("expected 30s, 5m, and paused refresh intervals to be selectable")
	}
	if selectableRefreshInterval(5*time.Second) || selectableRefreshInterval(15*time.Second) {
		t.Fatalf("expected refresh intervals below 30s to be unavailable")
	}
}

func TestNormalizeRefreshIntervalFloorsNonZeroValuesAtThirtySeconds(t *testing.T) {
	if got := normalizeRefreshInterval(5 * time.Second); got != 30*time.Second {
		t.Fatalf("expected 5s refresh to normalize to 30s, got %s", got)
	}
	if got := normalizeRefreshInterval(0); got != 0 {
		t.Fatalf("expected paused refresh to remain 0, got %s", got)
	}
	if got := normalizeRefreshInterval(2 * time.Minute); got != 2*time.Minute {
		t.Fatalf("expected 2m refresh to remain 2m, got %s", got)
	}
}

func TestObserverSnapshotConfigUsesRefreshIntervalAndDiscoveredRoots(t *testing.T) {
	cfgHistory := filepath.Join("fixtures", "config", "history.jsonl")
	cfgClaudeRoot := filepath.Join("fixtures", "config", ".claude")
	cfgCodexRoot := filepath.Join("fixtures", "config", ".codex")
	cfgTraeRoot := filepath.Join("fixtures", "config", ".trae", "cli")
	observer := newObserver(Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           48 * time.Hour,
		TranscriptCacheTTL: 30 * time.Second,
		RefreshInterval:    12 * time.Second,
		HistoryFile:        cfgHistory,
		ClaudeRoots:        []string{cfgClaudeRoot},
		CodexRoots:         []string{cfgCodexRoot},
		TraeRoots:          []string{cfgTraeRoot},
	})

	claudeRoots := []string{filepath.Join("fixtures", "live", ".claude")}
	codexRoots := []string{filepath.Join("fixtures", "live", ".codex")}
	traeRoots := []string{filepath.Join("fixtures", "live", ".trae", "cli")}
	got := observer.snapshotConfig(map[string][]string{
		"claude": claudeRoots,
		"codex":  codexRoots,
		"trae":   traeRoots,
	})

	if got.ProcessRefreshTarget != 12 {
		t.Fatalf("expected process refresh target 12, got %d", got.ProcessRefreshTarget)
	}
	if got.HistoryFile != cfgHistory {
		t.Fatalf("expected history file to be preserved, got %q", got.HistoryFile)
	}
	if !slices.Equal(got.ClaudeRoots, claudeRoots) {
		t.Fatalf("expected discovered claude roots %v, got %v", claudeRoots, got.ClaudeRoots)
	}
	if !slices.Equal(got.CodexRoots, codexRoots) {
		t.Fatalf("expected discovered codex roots %v, got %v", codexRoots, got.CodexRoots)
	}
	if !slices.Equal(got.TraeRoots, traeRoots) {
		t.Fatalf("expected discovered trae roots %v, got %v", traeRoots, got.TraeRoots)
	}

	claudeRoots[0] = filepath.Join("fixtures", "mutated", ".claude")
	codexRoots[0] = filepath.Join("fixtures", "mutated", ".codex")
	traeRoots[0] = filepath.Join("fixtures", "mutated", ".trae", "cli")
	if got.ClaudeRoots[0] != filepath.Join("fixtures", "live", ".claude") {
		t.Fatalf("expected snapshot claude roots to be copied, got %v", got.ClaudeRoots)
	}
	if got.CodexRoots[0] != filepath.Join("fixtures", "live", ".codex") {
		t.Fatalf("expected snapshot codex roots to be copied, got %v", got.CodexRoots)
	}
	if got.TraeRoots[0] != filepath.Join("fixtures", "live", ".trae", "cli") {
		t.Fatalf("expected snapshot trae roots to be copied, got %v", got.TraeRoots)
	}
}

func TestSnapshotNotesDescribeDeferredHistoricalParsing(t *testing.T) {
	notes := buildSnapshotNotes(snapshot.Snapshot{
		TranscriptStats: snapshot.TranscriptStats{
			HistoricalScanDeferred: true,
		},
	}, nil, nil)

	want := "Full historical transcript parsing was deferred from the foreground snapshot; live process files and foreground-window transcripts are still included."
	if !slices.Contains(notes, want) {
		t.Fatalf("expected snapshot notes to include %q, got %#v", want, notes)
	}
	for _, note := range notes {
		if strings.Contains(note, "directory enumeration") {
			t.Fatalf("expected snapshot notes not to claim directory enumeration was deferred, got %#v", notes)
		}
	}
}

func TestObserverSnapshotKeepsDetectedToolPIDMetricsWithoutSessions(t *testing.T) {
	originalDiscover := discoverLiveProcessesFunc
	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		return []snapshot.LiveProcess{
			{PID: 11, Tool: "opencode", Command: "opencode run"},
			{PID: 12, Tool: "gemini", Command: "gemini --prompt hello"},
		}, nil
	}
	t.Cleanup(func() {
		discoverLiveProcessesFunc = originalDiscover
	})

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    time.Hour,
	})
	got := observer.Snapshot(context.Background())

	if got.Current.PIDConcurrency != 2 || got.Current.SessionConcurrency != 0 {
		t.Fatalf("unexpected aggregate metrics: %+v", got.Current)
	}
	if got.CurrentByTool["opencode"].PIDConcurrency != 1 {
		t.Fatalf("expected opencode pid metrics, got %+v", got.CurrentByTool["opencode"])
	}
	if got.CurrentByTool["gemini"].PIDConcurrency != 1 {
		t.Fatalf("expected gemini pid metrics, got %+v", got.CurrentByTool["gemini"])
	}
	if len(got.LiveProcesses) != 2 || got.LiveProcesses[0].Tool != "gemini" || got.LiveProcesses[1].Tool != "opencode" {
		t.Fatalf("expected sorted live processes for gemini and opencode, got %+v", got.LiveProcesses)
	}
}

func TestObserverSnapshotRetainsLastKnownProcessesWhenDiscoveryFails(t *testing.T) {
	originalDiscover := discoverLiveProcessesFunc
	defer func() { discoverLiveProcessesFunc = originalDiscover }()
	processes := []snapshot.LiveProcess{{PID: 11, Tool: "codex", Command: "codex run"}}
	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		return processes, nil
	}
	observer := newObserver(Config{IdleGap: 90 * time.Second, MinInterval: 15 * time.Second, Lookback: time.Hour})
	first := observer.Snapshot(context.Background())
	if first.ProcessStats.Incomplete || len(first.LiveProcesses) != 1 {
		t.Fatalf("expected clean initial process sample, got stats=%+v processes=%+v", first.ProcessStats, first.LiveProcesses)
	}

	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		return nil, []string{processDiscoveryFailurePrefix + "signal: killed"}
	}
	second := observer.Snapshot(context.Background())
	if !second.ProcessStats.Incomplete || !second.ProcessStats.LastKnown || second.ProcessStats.Error != "signal: killed" {
		t.Fatalf("expected incomplete last-known process stats, got %+v", second.ProcessStats)
	}
	if len(second.LiveProcesses) != 1 || second.LiveProcesses[0].PID != 11 {
		t.Fatalf("expected last-known process row, got %+v", second.LiveProcesses)
	}
	if !snapshotScanAborted(context.Background(), second) {
		t.Fatal("incomplete process evidence must not be committed")
	}
	if !slices.Contains(second.Notes, "Process evidence is incomplete; the current process query failed, so last observed process rows are shown.") {
		t.Fatalf("missing process coverage note: %#v", second.Notes)
	}
}
