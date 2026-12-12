package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

func (a *trayApp) refreshLoop() {
	schedule := func() { a.requestRefresh() }
	runBackgroundStep("tray refresh schedule", schedule)
	var tick <-chan time.Time
	if a.cfg.RefreshInterval > 0 {
		ticker := time.NewTicker(a.cfg.RefreshInterval)
		defer ticker.Stop()
		tick = ticker.C
	}
	for {
		select {
		case <-a.refreshCh:
			a.runRefreshStep()
		case <-tick:
			runBackgroundStep("tray refresh schedule", schedule)
		case <-a.stopCh:
			return
		}
	}
}

// The claimed slot is also the refreshing state. Release it on panic so a
// failed refresh cannot strand the menu or block subsequent slots.
func (a *trayApp) runRefreshStep() {
	slotID := a.claimRefreshSlot()
	if slotID == "" {
		return
	}
	defer a.finishRefreshSlot(slotID)
	runBackgroundStep("tray refresh loop", func() {
		a.applyLoadingState()
		a.refreshOnce(slotID)
	})
}

func (a *trayApp) requestRefresh() string {
	return a.requestRefreshForSlot(a.refreshSlotID(time.Now()))
}

func (a *trayApp) requestRefreshForInterval(interval time.Duration) string {
	if interval <= 0 {
		return a.requestRefresh()
	}
	return a.requestRefreshForSlot(a.refreshSlotIDForInterval(time.Now(), interval))
}

func (a *trayApp) requestRefreshForSlot(slotID string) string {
	slotID = strings.TrimSpace(slotID)
	if slotID == "" {
		slotID = a.refreshSlotID(time.Now())
	}
	a.lastMu.Lock()
	if a.closing || slotID == a.lastSlot || slotID == a.activeSlot || slotID == a.pendingSlot {
		a.lastMu.Unlock()
		return slotID
	}
	a.pendingSlot = slotID
	a.lastMu.Unlock()
	select {
	case a.refreshCh <- struct{}{}:
	default:
	}
	return slotID
}

func (a *trayApp) claimRefreshSlot() string {
	a.lastMu.Lock()
	defer a.lastMu.Unlock()
	slotID := a.pendingSlot
	a.pendingSlot = ""
	if a.closing || slotID == "" || slotID == a.lastSlot || slotID == a.activeSlot {
		return ""
	}
	a.activeSlot = slotID
	return slotID
}

func (a *trayApp) finishRefreshSlot(slotID string) {
	a.lastMu.Lock()
	defer a.lastMu.Unlock()
	if a.activeSlot == slotID && slotID != "" {
		a.lastSlot = slotID
		a.activeSlot = ""
	}
}

func (a *trayApp) refreshSlotID(now time.Time) string {
	return a.refreshSlotIDForInterval(now, a.cfg.RefreshInterval)
}

func (a *trayApp) refreshSlotIDForInterval(now time.Time, interval time.Duration) string {
	if interval < 30*time.Second {
		interval = 30 * time.Second
	}
	start := now.Truncate(interval)
	return fmt.Sprintf("%ds:%s", int(interval/time.Second), start.Format(time.RFC3339))
}

func (a *trayApp) refreshOnce(slotID string) {
	if a.isClosing() {
		return
	}
	ctx, cancel := context.WithTimeout(a.refreshContext(), clampDuration(a.cfg.Lookback/10, 90*time.Second, 5*time.Minute))
	defer cancel()
	snap := a.observer.Snapshot(ctx)
	if a.isClosing() {
		return
	}
	snap.RefreshSlotID = slotID
	abortReason := snapshotAbortReason(ctx, snap)
	// A partial transcript scan must not replace the sampler's project mapping,
	// but it must not prevent the sampler from starting either. Persistent parser
	// errors are common enough that gating this independent live metric on a clean
	// snapshot would leave it disabled for the rest of the session.
	if abortReason != "" {
		a.startLiveTokenRate(snap, true)
		// Show the partial result but keep it out of history/cache so trends
		// and heatmaps only build from complete samples; the next slot rescans.
		a.applySnapshot(snap)
		a.recordLifecycle(lifecycleEventFromSnapshot("snapshot_aborted", abortReason, snap))
		return
	}
	snap = a.rememberSnapshot(snap)
	a.startLiveTokenRate(snap, false)
	a.applySnapshot(snap)
}

// startLiveTokenRate starts the independent token metric for every refresh. A
// complete transcript snapshot may update attribution; an incomplete one keeps
// the previous mapping but still allows the metric to report unassigned data.
func (a *trayApp) startLiveTokenRate(snap snapshot.Snapshot, scanAborted bool) {
	if a == nil || a.liveTokenRate == nil || a.isClosing() {
		return
	}
	if !scanAborted {
		a.liveTokenRate.updateSnapshotProjects(snap.LiveTokenProjects)
	}
	a.liveTokenRate.start(liveTokenRateSampleInterval)
}

// snapshotScanAborted reports whether a snapshot lacks global evidence
// coverage. A local parser error is disclosed as degraded evidence, while
// cancellation, discovery failure, and coverage gaps remain non-durable.
func snapshotScanAborted(ctx context.Context, snap snapshot.Snapshot) bool {
	return snapshotAbortReason(ctx, snap) != ""
}

func snapshotAbortReason(ctx context.Context, snap snapshot.Snapshot) string {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err().Error()
	}
	if snap.TranscriptStats.CoverageIncomplete {
		return "transcript evidence coverage incomplete"
	}
	if snap.ProcessStats.Incomplete {
		if strings.TrimSpace(snap.ProcessStats.Error) != "" {
			return "process evidence incomplete: " + snap.ProcessStats.Error
		}
		return "process evidence incomplete"
	}
	for _, err := range snap.TranscriptStats.Errors {
		if transcriptScanErrorIsGlobal(err) {
			return err
		}
	}
	return ""
}

func (a *trayApp) isRefreshing() bool {
	a.lastMu.RLock()
	defer a.lastMu.RUnlock()
	return a.activeSlot != ""
}

func (a *trayApp) rememberSnapshot(snap snapshot.Snapshot) snapshot.Snapshot {
	if snapshotScanAborted(nil, snap) {
		// Incomplete evidence may be displayed for this refresh, but it must not
		// become the durable in-memory or JSONL history source of truth.
		return snap
	}
	// Tray refresh and cold HTTP polls can finish in either order. Commit one
	// complete snapshot per slot (the HTTP validator), and never let a late
	// scan move history backwards. Readers need only lastMu, never this lock.
	a.historyFileMu.Lock()
	defer a.historyFileMu.Unlock()
	at, sampleTime := normalizeHistorySampleTimestamp(snap.GeneratedAt, time.Now())
	if current, ok := a.cachedSnapshot(); ok && !snapshotScanAborted(nil, current) {
		currentTime, _ := parseObservedTime(current.GeneratedAt)
		if (snap.RefreshSlotID != "" && snap.RefreshSlotID == current.RefreshSlotID) || sampleTime.Before(currentTime) {
			return current
		}
	}
	sample := historySampleFromSnapshot(snap)
	sample.At = at
	appendErr := appendHistorySampleFile(a.history.path, sample)
	if appendErr != nil && a.logger != nil {
		a.logger.Printf("local history append failed: %v", appendErr)
	}
	snap = a.publishSnapshot(snap, sample, sampleTime, appendErr)
	event := lifecycleEventFromSnapshot("snapshot_recorded", "", snap)
	if appendErr != nil {
		event.Error = appendErr.Error()
	}
	a.recordLifecycle(event)
	return snap
}

func (a *trayApp) publishSnapshot(snap snapshot.Snapshot, sample HistorySample, sampleTime time.Time, appendErr error) snapshot.Snapshot {
	a.lastMu.Lock()
	defer a.lastMu.Unlock()
	merge := a.mergeRecordedSampleLocked
	if a.mergeRecordedSampleFunc != nil {
		merge = a.mergeRecordedSampleFunc
	}
	a.lastSnapshot = merge(snap, sample, sampleTime, appendErr)
	a.haveSnapshot = true
	return a.lastSnapshot
}

func (a *trayApp) mergeRecordedSampleLocked(snap snapshot.Snapshot, sample HistorySample, sampleTime time.Time, appendErr error) snapshot.Snapshot {
	a.history.recordSampleInMemory(sample, sampleTime, appendErr)
	trendPoints := a.history.trendPoints()
	minuteFacts, legacyFacts := a.throughputHistory.snapshot()
	snap.RealtimeTrends = buildRealtimeTrendWindows(trendPoints, sampleTime)
	snap.ThroughputTrends = buildThroughputTrendWindows(minuteFacts, legacyFacts, sampleTime)
	snap.ProjectHeatmaps = buildProjectHeatmapWindows(a.history.samples, sampleTime)
	snap.History = a.history.snapshotMetadata()
	snap.History.Throughput = a.throughputHistory.snapshotMetadata()
	if snap.History.LastWriteError != "" {
		snap.Notes = uniqueSortedStrings(append(snap.Notes, "Local history append failed; see history.last_write_error."))
	}
	if snap.History.Throughput != nil && snap.History.Throughput.LastWriteError != "" {
		snap.Notes = uniqueSortedStrings(append(snap.Notes, "Throughput history append failed; see history.throughput.last_write_error."))
	}
	return snap
}

func (a *trayApp) cachedSnapshot() (snapshot.Snapshot, bool) {
	a.lastMu.RLock()
	defer a.lastMu.RUnlock()
	if !a.haveSnapshot {
		return snapshot.Snapshot{}, false
	}
	return a.lastSnapshot, true
}

func clampDuration(value, floor, ceiling time.Duration) time.Duration {
	if value < floor {
		return floor
	}
	if value > ceiling {
		return ceiling
	}
	return value
}
