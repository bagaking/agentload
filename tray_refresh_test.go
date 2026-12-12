package main

import (
	"context"
	"io"
	"log"
	"path/filepath"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestClampDuration(t *testing.T) {
	tests := []struct {
		name    string
		value   time.Duration
		floor   time.Duration
		ceiling time.Duration
		want    time.Duration
	}{
		{name: "below floor uses floor", value: 10 * time.Second, floor: 45 * time.Second, ceiling: 5 * time.Minute, want: 45 * time.Second},
		{name: "zero value uses floor", value: 0, floor: 90 * time.Second, ceiling: 5 * time.Minute, want: 90 * time.Second},
		{name: "in range passes through", value: 2 * time.Minute, floor: 45 * time.Second, ceiling: 5 * time.Minute, want: 2 * time.Minute},
		{name: "above ceiling uses ceiling", value: 30 * time.Minute, floor: 45 * time.Second, ceiling: 5 * time.Minute, want: 5 * time.Minute},
		{name: "default lookback tenth is capped", value: 7 * 24 * time.Hour / 10, floor: 45 * time.Second, ceiling: 5 * time.Minute, want: 5 * time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := clampDuration(tt.value, tt.floor, tt.ceiling); got != tt.want {
				t.Fatalf("clampDuration(%s, %s, %s) = %s, want %s", tt.value, tt.floor, tt.ceiling, got, tt.want)
			}
		})
	}
}

func TestRunRefreshStepReleasesGuardsWhenRefreshPanics(t *testing.T) {
	app := &trayApp{
		cfg:       Config{RefreshInterval: time.Minute},
		logger:    log.New(io.Discard, "", 0),
		stopCh:    make(chan struct{}),
		refreshCh: make(chan struct{}, 1),
	}
	// A nil observer makes refreshOnce panic inside the contained step.
	slotID := app.refreshSlotID(time.Now())
	app.requestRefreshForSlot(slotID)
	app.runRefreshStep()

	if app.isRefreshing() {
		t.Fatal("expected refreshing to be cleared after a panicking refresh")
	}
	// A later slot must still be claimable, proving refreshes can resume.
	nextSlot := app.refreshSlotIDForInterval(time.Now().Add(2*time.Minute), time.Minute)
	app.requestRefreshForSlot(nextSlot)
	if claimed := app.claimRefreshSlot(); claimed != nextSlot {
		t.Fatalf("expected to claim the next slot %q after a panicking refresh, got %q", nextSlot, claimed)
	}
}

func TestRememberSnapshotReleasesLastMuWhenMergePanics(t *testing.T) {
	app := &trayApp{
		logger:    log.New(io.Discard, "", 0),
		history:   localHistoryState{path: filepath.Join(t.TempDir(), "history.jsonl")},
		refreshCh: make(chan struct{}, 1),
	}
	// Inject a failing merge. The real merge helpers are all nil-safe today, so
	// the panic has to be injected to exercise the lock scope at all.
	merged := false
	app.mergeRecordedSampleFunc = func(snapshot.Snapshot, HistorySample, time.Time, error) snapshot.Snapshot {
		merged = true
		panic("merge failed")
	}

	func() {
		defer func() { _ = recover() }()
		app.rememberSnapshot(snapshot.Snapshot{GeneratedAt: time.Now().Format(time.RFC3339)})
	}()
	if !merged {
		t.Fatal("expected the injected merge to run under lastMu")
	}

	// lastMu must not be stranded: a stranded write lock deadlocks every
	// snapshot reader, the tray and the whole HTTP API.
	acquired := make(chan struct{})
	go func() {
		app.lastMu.Lock()
		app.lastMu.Unlock()
		close(acquired)
	}()
	select {
	case <-acquired:
	case <-time.After(5 * time.Second):
		t.Fatal("lastMu was left locked after a panic inside rememberSnapshot")
	}
}

func TestSnapshotScanAborted(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	tests := []struct {
		name     string
		ctx      context.Context
		snapshot snapshot.Snapshot
		want     bool
	}{
		{name: "live context and clean scan", ctx: context.Background(), snapshot: snapshot.Snapshot{}, want: false},
		{name: "cancelled context", ctx: cancelled, snapshot: snapshot.Snapshot{}, want: true},
		{
			name:     "scan aborted early marker",
			ctx:      context.Background(),
			snapshot: snapshot.Snapshot{TranscriptStats: snapshot.TranscriptStats{Errors: []string{"transcript scan aborted early (3 files not parsed): context deadline exceeded"}}},
			want:     true,
		},
		{
			name:     "scan wait cancelled marker",
			ctx:      context.Background(),
			snapshot: snapshot.Snapshot{TranscriptStats: snapshot.TranscriptStats{Errors: []string{"transcript scan wait cancelled: context canceled"}}},
			want:     true,
		},
		{
			name:     "ordinary transcript error is degraded evidence",
			ctx:      context.Background(),
			snapshot: snapshot.Snapshot{TranscriptStats: snapshot.TranscriptStats{Errors: []string{"session.jsonl: invalid JSON"}}},
			want:     false,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := snapshotScanAborted(tt.ctx, tt.snapshot); got != tt.want {
				t.Fatalf("snapshotScanAborted() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRememberSnapshotRejectsIncompleteProcessEvidence(t *testing.T) {
	app := &trayApp{}
	got := app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:  "current",
		ProcessStats: snapshot.ProcessObservationStats{Incomplete: true, LastKnown: true},
		LiveProcesses: []snapshot.LiveProcessSnapshot{{
			PID: 42,
		}},
	})
	if !got.ProcessStats.Incomplete || len(got.LiveProcesses) != 1 {
		t.Fatalf("expected incomplete snapshot to remain available to the caller, got %+v", got)
	}
	if _, ok := app.cachedSnapshot(); ok {
		t.Fatal("incomplete process evidence entered the snapshot cache")
	}
}

func TestRememberSnapshotIgnoresLateOlderSlot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	app := &trayApp{history: localHistoryState{path: path}}
	now := time.Now().Truncate(time.Minute)
	commit := func(at time.Time) snapshot.Snapshot {
		return app.rememberSnapshot(snapshot.Snapshot{
			GeneratedAt: at.Format(time.RFC3339Nano), RefreshSlotID: app.refreshSlotID(at),
		})
	}
	current := commit(now)
	late := commit(now.Add(-time.Minute))
	cached, ok := app.cachedSnapshot()
	if !ok || late.GeneratedAt != current.GeneratedAt || cached.GeneratedAt != current.GeneratedAt {
		t.Fatal("a late older slot replaced the current snapshot")
	}
	history, err := loadLocalHistoryState(path, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(history.samples) != 1 || history.samples[0].At != current.GeneratedAt {
		t.Fatal("a late older slot entered persisted history")
	}
}

func TestStartLiveTokenRateStartsForIncompleteSnapshotWithoutReplacingMapping(t *testing.T) {
	sampler := newTestLiveTokenRateSampler(Config{})
	t.Cleanup(sampler.stopSampler)
	app := &trayApp{liveTokenRate: sampler}
	sampler.updateSnapshotProjects(map[string]string{"codex\x00known": "known-project"})

	app.startLiveTokenRate(snapshot.Snapshot{
		LiveTokenProjects: map[string]string{"codex\x00partial": "partial-project"},
	}, true)

	sampler.lifecycleMu.Lock()
	running := sampler.running
	sampler.lifecycleMu.Unlock()
	if !running {
		t.Fatal("incomplete snapshot prevented the live token sampler from starting")
	}
	sampler.pollMu.Lock()
	projects := cloneLiveTokenRateProjects(sampler.sessionProjects)
	sampler.pollMu.Unlock()
	if len(projects) != 1 || projects["codex\x00known"] != "known-project" {
		t.Fatalf("incomplete snapshot replaced the known project mapping: %+v", projects)
	}
	if _, ok := projects["codex\x00partial"]; ok {
		t.Fatalf("incomplete snapshot introduced a partial project mapping: %+v", projects)
	}
}

func TestRefreshSlotIgnoresStaleWakeups(t *testing.T) {
	app := &trayApp{refreshCh: make(chan struct{}, 1)}
	app.requestRefreshForSlot("first")
	<-app.refreshCh
	// A request arrives after the wakeup but before the pending slot is claimed.
	app.requestRefreshForSlot("second")
	if got := app.claimRefreshSlot(); got != "second" || !app.isRefreshing() {
		t.Fatalf("expected to claim the newest request, got %q", got)
	}
	app.finishRefreshSlot("second")
	<-app.refreshCh
	if got := app.claimRefreshSlot(); got != "" || app.isRefreshing() {
		t.Fatalf("stale wakeup started an unrequested scan for %q", got)
	}
}

func TestGlobalAbortAfterLocalErrorIsNotRecorded(t *testing.T) {
	const aborted = "transcript scan aborted early: context deadline exceeded"
	snap := snapshot.Snapshot{TranscriptStats: snapshot.TranscriptStats{Errors: []string{"session.jsonl: invalid JSON", aborted}}}
	if got := snapshotAbortReason(context.Background(), snap); got != aborted {
		t.Fatalf("abort reported an unrelated parse error: %q", got)
	}
	app := &trayApp{}
	app.rememberSnapshot(snap)
	if _, ok := app.cachedSnapshot(); ok {
		t.Fatal("global scan error was recorded as a complete sample")
	}
}
