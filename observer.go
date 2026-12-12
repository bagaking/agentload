package main

import (
	"context"
	"fmt"
	"sync"
	"time"

	"agentload/internal/snapshot"
)

type Observer struct {
	cfg           Config
	adapters      *codingAgentRegistry
	evidenceIndex *transcriptEvidenceIndex
	mu            sync.Mutex
	cache         transcriptCacheState
	inflight      map[string]*transcriptScanFlight
	fileCache     map[string]fileTraceCache
	processMu     sync.RWMutex
	lastProcesses []snapshot.LiveProcess
}

func newObserver(cfg Config) *Observer {
	return newObserverWithRegistry(cfg, defaultCodingAgentRegistry(cfg))
}

func newObserverWithRegistry(cfg Config, adapters *codingAgentRegistry) *Observer {
	if adapters == nil {
		panic("coding agent registry is required")
	}
	return &Observer{
		cfg:           cfg,
		adapters:      adapters,
		evidenceIndex: newTranscriptEvidenceIndex(adapters),
		inflight:      map[string]*transcriptScanFlight{},
		fileCache:     map[string]fileTraceCache{},
	}
}

func (o *Observer) Snapshot(ctx context.Context) snapshot.Snapshot {
	scanStart := time.Now()
	processes, processNotes := discoverLiveProcessesFunc(ctx, o.adapters)
	processStats := snapshot.ProcessObservationStats{}
	if processError, failed := processDiscoveryFailure(processNotes); failed {
		processStats.Incomplete = true
		processStats.Error = processError
		processes = o.lastKnownProcesses()
		processStats.LastKnown = len(processes) > 0
	} else {
		o.rememberProcesses(processes)
	}
	now := time.Now()
	extraRoots, priority := rootsFromLiveProcesses(processes, o.adapters)
	o.adapters.mergeRoots(extraRoots)
	roots := o.adapters.roots()
	data, cached := o.transcriptData(ctx, priority, scanStart)
	liveSessions, mappings, sessionNotes := buildLiveSessionsAt(processes, data, o.cfg.IdleGap, now)

	observed := observeSessions(liveSessions, o.adapters, o.cfg.IdleGap, now)
	current, currentByTool := currentLoad(processes, observed, o.adapters.transcriptAgentIDs())
	historicPeaks := observedPeaks(data, now)
	liveSessionSnapshots := projectLiveSessions(observed, o.cfg.IdleGap)
	liveProcessSnapshots := projectLiveProcessesWithSessions(processes, liveSessions, liveSessionSnapshots, mappings)
	liveSessionSnapshots = attachProcessResourcesToSessions(liveSessionSnapshots, liveProcessSnapshots)
	projectFocus := buildProjectFocus(observed, now)
	candidateWorkitems := buildCandidateWorkitems(liveSessionSnapshots, sessionProcessIDsByKey(observed))
	snap := snapshot.Snapshot{
		GeneratedAt:      now.Format(time.RFC3339Nano),
		Config:           o.snapshotConfig(roots),
		Current:          current,
		CurrentByTool:    currentByTool,
		HistoricPeaks:    historicPeaks,
		MetricRegistry:   defaultMetricRegistry(),
		CapabilityMatrix: o.adapters.capabilitySnapshot(),
		RuntimeTelemetry: defaultRuntimeTelemetrySnapshot(),
		Trends:           buildTranscriptTrendWindows(data, now, o.cfg.Lookback),
		TranscriptStats: snapshot.TranscriptStats{
			ScannedFiles:                     data.ScannedFiles,
			ParsedFiles:                      data.ParsedFiles,
			DeferredFiles:                    data.DeferredFiles,
			TailParsedFiles:                  data.TailParsedFiles,
			HistoricalScanDeferred:           data.HistoricalScanDeferred,
			CoverageIncomplete:               data.CoverageIncomplete,
			ForegroundScanLookbackSeconds:    data.ForegroundScanLookbackSeconds,
			ConfiguredHistoryLookbackSeconds: data.ConfiguredHistoryLookbackSeconds,
			Cached:                           cached,
			Errors:                           append([]string(nil), data.Errors...),
			ScanCost:                         data.ScanCost,
		},
		ProjectFocus:       projectFocus,
		CandidateWorkitems: candidateWorkitems,
		AgeBuckets:         buildAgeBuckets(liveSessions, o.cfg.IdleGap, now),
		SystemResources:    sampleSystemResources(),
		ProcessStats:       processStats,
		LiveProcesses:      liveProcessSnapshots,
		LiveSessions:       liveSessionSnapshots,
		RuntimeProcesses:   buildRuntimeProcessSummary(liveProcessSnapshots),
		HostAppProcesses:   buildHostAppProcessSummary(liveProcessSnapshots),
		LiveTokenRateFiles: append([]snapshot.TranscriptFile(nil), priority...),
		LiveTokenProjects:  liveTokenRateProjectsFromSessions(liveSessionSnapshots),
	}
	snap.Summary = buildSnapshotSummary(snap.LiveProcesses, snap.LiveSessions, snap.ProjectFocus)
	snap.CoordinationRisk = buildCoordinationRisk(
		snap.LiveProcesses,
		snap.LiveSessions,
		snap.ProjectFocus,
		snap.CandidateWorkitems,
		snap.Current,
		historicPeaks,
		now,
		o.cfg.IdleGap,
	)
	snap.Diagnostics = buildDiagnosticsSnapshot(snap, now)

	snap.Notes = buildSnapshotNotes(snap, processNotes, sessionNotes)
	return snap
}

func buildSnapshotNotes(snap snapshot.Snapshot, processNotes, sessionNotes []string) []string {
	notes := append([]string{}, processNotes...)
	notes = append(notes, sessionNotes...)
	if snap.TranscriptStats.CoverageIncomplete {
		notes = append(notes, "Transcript evidence coverage is incomplete; current counts may undercount. See transcript_stats.errors.")
	} else if len(snap.TranscriptStats.Errors) > 0 {
		notes = append(notes, "Some transcript evidence reported errors; see transcript_stats.errors.")
	}
	if snap.TranscriptStats.DeferredFiles > 0 {
		notes = append(notes, fmt.Sprintf(
			"%d older transcript files were deferred from the foreground snapshot; live process files and transcripts with recent local activity are still included.",
			snap.TranscriptStats.DeferredFiles,
		))
	}
	if snap.TranscriptStats.HistoricalScanDeferred {
		notes = append(notes, "Full historical transcript parsing was deferred from the foreground snapshot; live process files and foreground-window transcripts are still included.")
	}
	if snap.ProcessStats.Incomplete {
		note := "Process evidence is incomplete; the current process query failed"
		if snap.ProcessStats.LastKnown {
			note += ", so last observed process rows are shown"
		} else {
			note += ", so no process rows are available"
		}
		notes = append(notes, note+".")
	}
	return uniqueSortedStrings(notes)
}

func (o *Observer) rememberProcesses(processes []snapshot.LiveProcess) {
	o.processMu.Lock()
	o.lastProcesses = cloneLiveProcesses(processes)
	o.processMu.Unlock()
}

func (o *Observer) lastKnownProcesses() []snapshot.LiveProcess {
	o.processMu.RLock()
	defer o.processMu.RUnlock()
	return cloneLiveProcesses(o.lastProcesses)
}

func (o *Observer) snapshotConfig(roots map[string][]string) snapshot.SnapshotConfig {
	return o.adapters.snapshotConfig(o.cfg.snapshotConfig(), roots)
}

func currentLoad(processes []snapshot.LiveProcess, sessions []observedSession, tools []string) (snapshot.CurrentMetrics, map[string]snapshot.ToolMetrics) {
	currentByTool := make(map[string]snapshot.ToolMetrics)
	for _, agentID := range tools {
		currentByTool[agentID] = snapshot.ToolMetrics{}
	}
	current := snapshot.CurrentMetrics{
		PIDConcurrency: len(processes),
	}
	for _, process := range processes {
		metrics := currentByTool[process.Tool]
		metrics.PIDConcurrency++
		currentByTool[process.Tool] = metrics
	}

	for i := range sessions {
		session := &sessions[i]
		tool := session.live.Tool
		current.SessionConcurrency++
		metrics := currentByTool[tool]
		metrics.SessionConcurrency++
		if session.facts.RecentMovement {
			current.ActiveBurstConcurrency++
			metrics.ActiveBurstConcurrency++
		}
		currentByTool[tool] = metrics
	}

	return current, currentByTool
}

func observedPeaks(data *snapshot.TranscriptData, now time.Time) snapshot.HistoricPeaks {
	todayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	sevenDayStart := now.Add(-7 * 24 * time.Hour)
	return snapshot.HistoricPeaks{
		Today: snapshot.PeakWindow{
			SessionConcurrency:     peakConcurrency(data.SessionSpans, todayStart, now),
			ActiveBurstConcurrency: peakConcurrency(data.BurstSpans, todayStart, now),
		},
		SevenDay: snapshot.PeakWindow{
			SessionConcurrency:     peakConcurrency(data.SessionSpans, sevenDayStart, now),
			ActiveBurstConcurrency: peakConcurrency(data.BurstSpans, sevenDayStart, now),
		},
	}
}

func buildSnapshotSummary(processes []snapshot.LiveProcessSnapshot, sessions []snapshot.LiveSessionSnapshot, projects []snapshot.ProjectSnapshot) snapshot.SnapshotSummary {
	summary := snapshot.SnapshotSummary{
		ProjectCount: len(projects),
	}
	for _, process := range processes {
		if process.MappedSessions > 0 {
			summary.MappedProcesses++
		} else {
			summary.UnmappedProcesses++
		}
		if process.MappedSessions > 1 {
			summary.MultiMappedProcesses++
		}
	}
	for _, session := range sessions {
		facts := metricFactsForSessionSnapshot(session)
		if facts.RecentMovement {
			summary.ActiveSessions++
		} else {
			summary.IdleSessions++
		}
		switch facts.Role {
		case "main":
			summary.MainAgentSessions++
		case "subagent":
			summary.SubagentSessions++
		default:
			summary.UnknownRoleSessions++
		}
	}
	for _, project := range projects {
		if project.ActiveBurstCount > 0 {
			summary.HotProjectCount++
		}
	}
	totalProcesses := len(processes)
	if totalProcesses > 0 {
		summary.MappingCoveragePct = float64(summary.MappedProcesses*1000) / float64(totalProcesses) / 10
	}
	return summary
}

func buildAgeBuckets(sessions []snapshot.LiveSession, idleGap time.Duration, now time.Time) []snapshot.AgeBucketSnapshot {
	idleSeconds := int(idleGap / time.Second)
	if idleSeconds < 30 {
		idleSeconds = 30
	}
	buckets := []snapshot.AgeBucketSnapshot{
		{Label: "0-30s"},
		{Label: "31-" + itoa(idleSeconds) + "s"},
		{Label: itoa(idleSeconds+1) + "-300s"},
		{Label: "5m+"},
		{Label: "No trace"},
	}
	for _, session := range sessions {
		if session.Trace == nil || session.Trace.LastEvent.IsZero() {
			buckets[4].Count++
			continue
		}
		age := now.Sub(session.Trace.LastEvent)
		if age < 0 {
			age = 0
		}
		switch {
		case age <= 30*time.Second:
			buckets[0].Count++
		case age <= idleGap:
			buckets[1].Count++
		case age <= 5*time.Minute:
			buckets[2].Count++
		default:
			buckets[3].Count++
		}
	}
	return buckets
}
