package main

import (
	"slices"
	"strings"

	"agentload/internal/snapshot"
)

// The published snapshot is shared by dashboard, diagnostics, and tray readers.
// Copy each collection before redacting it, and expose only public settings.
func sanitizeSnapshotForClient(snap snapshot.Snapshot) snapshot.Snapshot {
	snap.Config = snapshot.SnapshotConfig{
		IdleGapSeconds:       snap.Config.IdleGapSeconds,
		MinIntervalSeconds:   snap.Config.MinIntervalSeconds,
		LookbackHours:        snap.Config.LookbackHours,
		TranscriptCacheTTL:   snap.Config.TranscriptCacheTTL,
		ProcessRefreshTarget: snap.Config.ProcessRefreshTarget,
		ClaudeRoots:          []string{},
		CodexRoots:           []string{},
		TraeRoots:            []string{},
		GrokRoots:            []string{},
	}
	snap.History.StorePath = ""
	snap.History.LastWriteError = sanitizeTextForClient(snap.History.LastWriteError)
	if snap.History.Throughput != nil {
		throughput := *snap.History.Throughput
		throughput.StorePath = ""
		throughput.LastWriteError = sanitizeTextForClient(throughput.LastWriteError)
		snap.History.Throughput = &throughput
	}
	snap.TranscriptStats.Errors = sanitizeTextListForClient(snap.TranscriptStats.Errors)
	snap.ProcessStats.Error = sanitizeTextForClient(snap.ProcessStats.Error)
	snap.CoordinationRisk = sanitizeCoordinationRiskForClient(snap.CoordinationRisk)
	snap.ProjectFocus = sanitizeProjectFocusForClient(snap.ProjectFocus)
	snap.ProjectHeatmaps = sanitizeProjectHeatmapsForClient(snap.ProjectHeatmaps)
	snap.ThroughputTrends = sanitizeThroughputTrendsForClient(snap.ThroughputTrends)
	snap.CandidateWorkitems = sanitizeCandidateWorkitemsForClient(snap.CandidateWorkitems)
	snap.LiveProcesses = sanitizeLiveProcessesForClient(snap.LiveProcesses)
	snap.LiveSessions = sanitizeLiveSessionsForClient(snap.LiveSessions)
	snap.RuntimeProcesses = sanitizeRuntimeProcessSummaryForClient(snap.RuntimeProcesses)
	snap.HostAppProcesses = sanitizeHostAppProcessSummaryForClient(snap.HostAppProcesses)
	snap.RuntimeTelemetry = sanitizeRuntimeTelemetryForClient(snap.RuntimeTelemetry)
	snap.Diagnostics = sanitizeDiagnosticsForClient(snap.Diagnostics)
	snap.Notes = sanitizeTextListForClient(snap.Notes)
	return snap
}

func sanitizeThroughputTrendsForClient(trends snapshot.TrendSet) snapshot.TrendSet {
	if len(trends.Windows) == 0 {
		return trends
	}
	windows := append([]snapshot.TrendWindow(nil), trends.Windows...)
	for i := range windows {
		series := append([]snapshot.ThroughputTrendSeries(nil), windows[i].ThroughputSeries...)
		for j := range series {
			series[j].Points = append([]snapshot.TrendPoint(nil), series[j].Points...)
			for k := range series[j].Points {
				point := &series[j].Points[k]
				point.OutputTokenProjects = sanitizeTokenProjectsForClient(point.OutputTokenProjects)
			}
		}
		windows[i].ThroughputSeries = series
	}
	trends.Windows = windows
	return trends
}

func sanitizeLiveTokenRateSampleForClient(sample snapshot.LiveTokenRateSample) snapshot.LiveTokenRateSample {
	sample.State = sanitizeTokenForClient(sample.State)
	sample.Basis = sanitizeTokenForClient(sample.Basis)
	sample.Source = sanitizeTokenForClient(sample.Source)
	sample.Method = sanitizeTokenForClient(sample.Method)
	sample.UnavailableReason = sanitizeTextForClient(sample.UnavailableReason)
	sample.Projects = sanitizeTokenProjectsForClient(sample.Projects)
	return sample
}

func sanitizeTokenProjectsForClient(projects []snapshot.LiveTokenRateProjectSample) []snapshot.LiveTokenRateProjectSample {
	out := slices.Clone(projects)
	for i := range out {
		out[i].Project = sanitizeProjectNameForClient(out[i].Project)
	}
	return out
}

func sanitizeRuntimeTelemetryForClient(telemetry snapshot.RuntimeTelemetrySnapshot) snapshot.RuntimeTelemetrySnapshot {
	telemetry.Status = sanitizeTokenForClient(telemetry.Status)
	telemetry.Detail = sanitizeTextForClient(telemetry.Detail)
	if len(telemetry.Adapters) > 0 {
		adapters := append([]snapshot.RuntimeTelemetryAdapterState(nil), telemetry.Adapters...)
		for i := range adapters {
			adapters[i].Key = sanitizeTokenForClient(adapters[i].Key)
			adapters[i].Label = sanitizeTextForClient(adapters[i].Label)
			adapters[i].Status = sanitizeTokenForClient(adapters[i].Status)
			adapters[i].Detail = sanitizeTextForClient(adapters[i].Detail)
		}
		telemetry.Adapters = adapters
	}
	return telemetry
}

func sanitizeDiagnosticsForClient(diagnostics snapshot.DiagnosticSnapshot) snapshot.DiagnosticSnapshot {
	diagnostics.AnomalySignals = sanitizeDiagnosticSignalsForClient(diagnostics.AnomalySignals)
	diagnostics.EvidenceGaps = sanitizeDiagnosticSignalsForClient(diagnostics.EvidenceGaps)
	diagnostics.Baselines = slices.Clone(diagnostics.Baselines)
	for i := range diagnostics.Baselines {
		diagnostics.Baselines[i].Key = sanitizeTokenForClient(diagnostics.Baselines[i].Key)
		diagnostics.Baselines[i].Label = sanitizeTextForClient(diagnostics.Baselines[i].Label)
		diagnostics.Baselines[i].Value = sanitizeTextForClient(diagnostics.Baselines[i].Value)
		diagnostics.Baselines[i].Status = sanitizeTokenForClient(diagnostics.Baselines[i].Status)
		diagnostics.Baselines[i].Detail = sanitizeTextForClient(diagnostics.Baselines[i].Detail)
		diagnostics.Baselines[i].MetricKey = sanitizeTokenForClient(diagnostics.Baselines[i].MetricKey)
	}
	diagnostics.Capabilities = slices.Clone(diagnostics.Capabilities)
	for i := range diagnostics.Capabilities {
		diagnostics.Capabilities[i].Key = sanitizeTokenForClient(diagnostics.Capabilities[i].Key)
		diagnostics.Capabilities[i].Label = sanitizeTextForClient(diagnostics.Capabilities[i].Label)
		diagnostics.Capabilities[i].Status = sanitizeTokenForClient(diagnostics.Capabilities[i].Status)
		diagnostics.Capabilities[i].Detail = sanitizeTextForClient(diagnostics.Capabilities[i].Detail)
	}
	diagnostics.Export.Redaction = sanitizeTextForClient(diagnostics.Export.Redaction)
	diagnostics.Export.OmittedFields = sanitizeTextListForClient(diagnostics.Export.OmittedFields)
	return diagnostics
}

func sanitizeDiagnosticSignalsForClient(items []snapshot.DiagnosticSignalSnapshot) []snapshot.DiagnosticSignalSnapshot {
	out := slices.Clone(items)
	for i := range out {
		out[i].Kind = sanitizeTokenForClient(out[i].Kind)
		out[i].Severity = sanitizeTokenForClient(out[i].Severity)
		out[i].Title = sanitizeTextForClient(out[i].Title)
		out[i].Detail = sanitizeTextForClient(out[i].Detail)
		out[i].Evidence = sanitizeTextForClient(out[i].Evidence)
		out[i].MetricKey = sanitizeTokenForClient(out[i].MetricKey)
		out[i].Source = sanitizeTokenForClient(out[i].Source)
	}
	return out
}

func sanitizeCoordinationRiskForClient(risk snapshot.CoordinationRiskSnapshot) snapshot.CoordinationRiskSnapshot {
	risk.TopProject = sanitizeProjectNameForClient(risk.TopProject)
	if len(risk.Signals) == 0 {
		return risk
	}
	signals := append([]snapshot.RiskSignalSnapshot(nil), risk.Signals...)
	for i := range signals {
		signals[i].Evidence = sanitizeTextForClient(signals[i].Evidence)
	}
	risk.Signals = signals
	return risk
}

func sanitizeProjectHeatmapsForClient(heatmaps snapshot.ProjectHeatmapSet) snapshot.ProjectHeatmapSet {
	if len(heatmaps.Windows) == 0 {
		return heatmaps
	}
	windows := append([]snapshot.ProjectHeatmapWindow(nil), heatmaps.Windows...)
	for i := range windows {
		windows[i].Items = append([]snapshot.ProjectHeatmapItem(nil), windows[i].Items...)
		for j := range windows[i].Items {
			windows[i].Items[j].Project = sanitizeProjectNameForClient(windows[i].Items[j].Project)
		}
	}
	heatmaps.Windows = windows
	return heatmaps
}

func sanitizeProjectFocusForClient(projects []snapshot.ProjectSnapshot) []snapshot.ProjectSnapshot {
	out := slices.Clone(projects)
	for i := range out {
		out[i].Project = sanitizeProjectNameForClient(out[i].Project)
		out[i].ConfidenceReasons = sanitizeTextListForClient(out[i].ConfidenceReasons)
		out[i].ProjectAttributionReasons = sanitizeTextListForClient(out[i].ProjectAttributionReasons)
		out[i].Tools = append([]snapshot.ProjectToolSnapshot(nil), out[i].Tools...)
		out[i].ModelUsage = sanitizeModelUsageForClient(out[i].ModelUsage)
		for j := range out[i].Tools {
			out[i].Tools[j].ModelUsage = sanitizeModelUsageForClient(out[i].Tools[j].ModelUsage)
		}
	}
	return out
}

func sanitizeCandidateWorkitemsForClient(items []snapshot.CandidateWorkitemSnapshot) []snapshot.CandidateWorkitemSnapshot {
	out := slices.Clone(items)
	for i := range out {
		out[i].Key = sanitizeCandidateWorkitemKeyForClient(out[i].Key)
		out[i].Project = sanitizeProjectNameForClient(out[i].Project)
		out[i].SessionIDs = append([]string(nil), out[i].SessionIDs...)
		out[i].ConfidenceReasons = sanitizeTextListForClient(out[i].ConfidenceReasons)
		out[i].ProjectAttributionReasons = sanitizeTextListForClient(out[i].ProjectAttributionReasons)
	}
	return out
}

func sanitizeProjectNameForClient(project string) string {
	return sanitizePathLikeValue(strings.TrimSpace(project))
}

func sanitizeCandidateWorkitemKeyForClient(key string) string {
	if key == "" {
		return key
	}
	parts := strings.Split(key, "|")
	for i, part := range parts {
		name, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		if name == "project" {
			parts[i] = name + "=" + sanitizeProjectNameForClient(value)
		}
	}
	return strings.Join(parts, "|")
}

func sanitizeLiveProcessesForClient(processes []snapshot.LiveProcessSnapshot) []snapshot.LiveProcessSnapshot {
	out := slices.Clone(processes)
	for i := range out {
		out[i].Command = sanitizeCommandForClient(out[i].Command)
		out[i].DisplayName = sanitizeTokenForClient(out[i].DisplayName)
		out[i].SessionIDs = append([]string(nil), out[i].SessionIDs...)
		out[i].SessionPaths = nil
		out[i].MatchMethods = append([]string(nil), out[i].MatchMethods...)
		if len(out[i].MappedSessionEvidence) > 0 {
			evidence := append([]snapshot.ProcessSessionEvidence(nil), out[i].MappedSessionEvidence...)
			for j := range evidence {
				evidence[j].Project = sanitizeProjectNameForClient(evidence[j].Project)
				evidence[j].Provenance = append([]string(nil), evidence[j].Provenance...)
			}
			out[i].MappedSessionEvidence = evidence
		}
		out[i].HostApp = sanitizedHostApp(out[i].HostApp)
	}
	return out
}

func sanitizedHostApp(host *snapshot.HostApp) *snapshot.HostApp {
	if host == nil {
		return nil
	}
	next := *host
	next.Name = sanitizeTextForClient(next.Name)
	next.BundlePath = ""
	return &next
}

func sanitizeRuntimeProcessSummaryForClient(items []snapshot.ProcessRuntimeSummary) []snapshot.ProcessRuntimeSummary {
	out := slices.Clone(items)
	for i := range out {
		out[i].Key = sanitizeTokenForClient(out[i].Key)
		out[i].Tool = sanitizeTokenForClient(out[i].Tool)
		out[i].DisplayName = sanitizeTokenForClient(out[i].DisplayName)
	}
	return out
}

func sanitizeHostAppProcessSummaryForClient(items []snapshot.HostAppProcessSummary) []snapshot.HostAppProcessSummary {
	out := slices.Clone(items)
	for i := range out {
		out[i].Name = sanitizeTextForClient(out[i].Name)
	}
	return out
}

func sanitizeLiveSessionsForClient(sessions []snapshot.LiveSessionSnapshot) []snapshot.LiveSessionSnapshot {
	out := slices.Clone(sessions)
	for i := range out {
		out[i].Project = sanitizeProjectNameForClient(out[i].Project)
		out[i].Path = ""
		out[i].RoleReasons = sanitizeTextListForClient(out[i].RoleReasons)
		out[i].ConfidenceReasons = sanitizeTextListForClient(out[i].ConfidenceReasons)
		out[i].ProjectAttributionReasons = sanitizeTextListForClient(out[i].ProjectAttributionReasons)
		out[i].Provenance = append([]string(nil), out[i].Provenance...)
		out[i].ModelUsage = sanitizeModelUsageForClient(out[i].ModelUsage)
		if len(out[i].HostApps) > 0 {
			hosts := append([]snapshot.HostApp(nil), out[i].HostApps...)
			for j := range hosts {
				hosts[j].Name = sanitizeTextForClient(hosts[j].Name)
				hosts[j].BundlePath = ""
			}
			out[i].HostApps = hosts
		}
	}
	return out
}

func sanitizeModelUsageForClient(items []snapshot.ModelUsageSnapshot) []snapshot.ModelUsageSnapshot {
	out := slices.Clone(items)
	for i := range out {
		out[i].Model = sanitizeTokenForClient(out[i].Model)
		out[i].Source = sanitizeTokenForClient(out[i].Source)
		out[i].Confidence = sanitizeTokenForClient(out[i].Confidence)
	}
	return out
}
