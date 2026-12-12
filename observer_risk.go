package main

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

type duplicateOverlapCluster struct {
	Project      string
	Tool         string
	Freshness    string
	SessionCount int
}

func buildCoordinationRisk(processes []snapshot.LiveProcessSnapshot, sessions []snapshot.LiveSessionSnapshot, projects []snapshot.ProjectSnapshot, candidateWorkitems []snapshot.CandidateWorkitemSnapshot, current snapshot.CurrentMetrics, historicPeaks snapshot.HistoricPeaks, now time.Time, idleGap time.Duration) snapshot.CoordinationRiskSnapshot {
	risk := snapshot.CoordinationRiskSnapshot{
		Posture:                              "observed",
		RecentWindowMinutes:                  int(recentSessionWindow(idleGap) / time.Minute),
		CandidateWorkitemConfidenceBreakdown: []snapshot.ConfidenceCountSnapshot{},
		Signals:                              []snapshot.RiskSignalSnapshot{},
	}
	projectAnchoredProjects := projectAnchoredProjectSnapshots(projects)
	projectAnchoredSessions := projectAnchoredLiveSessions(sessions)
	risk.ActiveProjectCount, risk.RecentProjectCount, risk.TopProject, risk.TopProjectAttentionSharePct = summarizeProjectLoad(projectAnchoredProjects)
	risk.CandidateWorkitemCount = len(candidateWorkitems)
	risk.CandidateWorkitemCoveredSessionCount, risk.CandidateWorkitemCoveragePct, risk.CandidateWorkitemConfidenceBreakdown = summarizeCandidateWorkitems(candidateWorkitems, len(sessions))
	duplicateOverlapSuspicionCount, duplicateOverlapClusterCount, duplicateClusters := summarizeDuplicateOverlapSuspicion(sessions)
	risk.DuplicateOverlapSuspicionCount = duplicateOverlapSuspicionCount
	risk.DuplicateOverlapClusterCount = duplicateOverlapClusterCount
	lowConfidenceMappingCount := 0
	missingTranscriptCount := 0
	for _, session := range sessions {
		if session.Freshness == freshnessStale {
			risk.StaleSessionCount++
		}
		lowConfidence := session.Confidence == "low"
		missingTranscript := session.MissingTranscript
		if lowConfidence {
			lowConfidenceMappingCount++
		}
		if missingTranscript {
			missingTranscriptCount++
		}
		if lowConfidence || missingTranscript {
			risk.LowConfidenceSessionCount++
		}
	}
	for _, process := range processes {
		if process.MappedSessions == 0 {
			risk.OrphanProcessCount++
		}
	}
	for _, project := range projects {
		risk.ChurnSessionCount += project.RecentSessionCount
	}
	risk.ProjectSpreadCount = len(projectAnchoredProjects)
	if risk.ProjectSpreadCount > 1 && len(projectAnchoredSessions) > 1 {
		risk.FragmentationPct = ratioPct(risk.ProjectSpreadCount, len(projectAnchoredSessions))
	}
	risk.LoadPeakValue, risk.LoadPeakSource, risk.LoadPeakAt = observedLoadPeak(current.SessionConcurrency, historicPeaks, now)
	risk.LoadRatioPct = ratioPct(current.SessionConcurrency, risk.LoadPeakValue)

	competingProjects := competingProjectCount(risk.ActiveProjectCount, risk.RecentProjectCount, len(projectAnchoredProjects))
	if risk.TopProject != "" {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "top_project_share",
			Severity: "observed",
			Evidence: fmt.Sprintf("Project %s has %.1f%% of the observed project slice; other live or recent projects: %d.", risk.TopProject, risk.TopProjectAttentionSharePct, competingProjects),
		})
	}
	if risk.StaleSessionCount > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "sessions_without_recent_event",
			Severity: "observed",
			Evidence: fmt.Sprintf("%d live sessions have last transcript event older than %s.", risk.StaleSessionCount, formatDurationLabel(staleSessionThreshold(idleGap))),
		})
	}
	if risk.OrphanProcessCount > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "unmatched_processes",
			Severity: "observed",
			Evidence: fmt.Sprintf("%d visible live processes are not currently matched to local session evidence.", risk.OrphanProcessCount),
		})
	}
	if risk.ChurnSessionCount > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "recent_sessions",
			Severity: "observed",
			Evidence: fmt.Sprintf("%d live sessions started within the last %dm.", risk.ChurnSessionCount, risk.RecentWindowMinutes),
		})
	}
	if risk.ProjectSpreadCount > 1 && len(projectAnchoredSessions) > 1 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "project_spread",
			Severity: "observed",
			Evidence: fmt.Sprintf("%d project-anchored live sessions span %d projects (%.1f%% spread).", len(projectAnchoredSessions), risk.ProjectSpreadCount, risk.FragmentationPct),
		})
	}
	if risk.LoadPeakValue > 0 && current.SessionConcurrency > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "observed_peak_ratio",
			Severity: "observed",
			Evidence: fmt.Sprintf("Current live sessions are %.1f%% of the observed peak (%d/%d from %s).", risk.LoadRatioPct, current.SessionConcurrency, risk.LoadPeakValue, loadPeakSourceLabel(risk.LoadPeakSource)),
		})
	}
	if risk.DuplicateOverlapSuspicionCount > 0 || risk.DuplicateOverlapClusterCount > 0 {
		evidence := fmt.Sprintf("%d extra active/idle sessions cluster in %d conservative project/tool buckets", risk.DuplicateOverlapSuspicionCount, risk.DuplicateOverlapClusterCount)
		if details := formatDuplicateOverlapClusters(duplicateClusters); details != "" {
			evidence = fmt.Sprintf("%s (%s)", evidence, details)
		}
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "duplicate_overlap_candidates",
			Severity: "observed",
			Evidence: evidence + ". This is overlap suspicion only, not semantic identity.",
		})
	}
	if risk.LowConfidenceSessionCount > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "low_confidence_mapping",
			Severity: "observed",
			Evidence: fmt.Sprintf("%d live sessions have low-confidence mapping or missing transcript timing (%d low-confidence, %d missing transcript timing; overlaps deduplicated).", risk.LowConfidenceSessionCount, lowConfidenceMappingCount, missingTranscriptCount),
		})
	}
	if len(sessions) > 0 {
		risk.Signals = append(risk.Signals, snapshot.RiskSignalSnapshot{
			Kind:     "candidate_workitem_coverage",
			Severity: "observed",
			Evidence: fmt.Sprintf("Candidate workitems anchor %.1f%% of live sessions to a project (%d/%d across %d buckets); confidence mix: %s.", risk.CandidateWorkitemCoveragePct, risk.CandidateWorkitemCoveredSessionCount, len(sessions), risk.CandidateWorkitemCount, formatConfidenceBreakdown(risk.CandidateWorkitemConfidenceBreakdown)),
		})
	}
	risk.Posture = coordinationPosture(risk.Signals)
	return risk
}

func summarizeProjectLoad(projects []snapshot.ProjectSnapshot) (activeProjectCount, recentProjectCount int, topProject string, topProjectAttentionSharePct float64) {
	totalAttentionWeight := 0.0
	topIndex := -1
	for i, project := range projects {
		if !hasAssignedProject(project.Project) {
			continue
		}
		if project.ActiveBurstCount > 0 {
			activeProjectCount++
		}
		if project.RecentSessionCount > 0 {
			recentProjectCount++
		}
		totalAttentionWeight += projectAttentionWeight(project)
		if topIndex == -1 || projectBeatsForAttentionTop(project, projects[topIndex]) {
			topIndex = i
		}
	}
	if topIndex >= 0 {
		topProject = projects[topIndex].Project
		topAttentionWeight := projectAttentionWeight(projects[topIndex])
		if totalAttentionWeight > 0 {
			topProjectAttentionSharePct = ratioPctFloat(topAttentionWeight, totalAttentionWeight)
		} else {
			topProjectAttentionSharePct = projects[topIndex].AttentionSharePct
		}
	}
	return activeProjectCount, recentProjectCount, topProject, topProjectAttentionSharePct
}

func projectBeatsForAttentionTop(candidate, current snapshot.ProjectSnapshot) bool {
	if projectAttentionWeight(candidate) != projectAttentionWeight(current) {
		return projectAttentionWeight(candidate) > projectAttentionWeight(current)
	}
	if candidate.ActiveBurstCount != current.ActiveBurstCount {
		return candidate.ActiveBurstCount > current.ActiveBurstCount
	}
	if candidate.SessionCount != current.SessionCount {
		return candidate.SessionCount > current.SessionCount
	}
	if candidate.ProcessCount != current.ProcessCount {
		return candidate.ProcessCount > current.ProcessCount
	}
	return candidate.Project < current.Project
}

func summarizeDuplicateOverlapSuspicion(sessions []snapshot.LiveSessionSnapshot) (int, int, []duplicateOverlapCluster) {
	type clusterKey struct {
		project   string
		tool      string
		freshness string
	}

	groups := map[clusterKey]int{}
	for _, session := range sessions {
		project := strings.TrimSpace(session.Project)
		tool := strings.TrimSpace(session.Tool)
		if !hasAssignedProject(project) || tool == "" {
			continue
		}
		if !freshnessCountsAsPresent(session.Freshness) {
			continue
		}
		key := clusterKey{
			project:   project,
			tool:      tool,
			freshness: session.Freshness,
		}
		groups[key]++
	}

	suspicionCount := 0
	clusters := []duplicateOverlapCluster{}
	for key, count := range groups {
		if count <= 1 {
			continue
		}
		suspicionCount += count - 1
		clusters = append(clusters, duplicateOverlapCluster{
			Project:      key.project,
			Tool:         key.tool,
			Freshness:    key.freshness,
			SessionCount: count,
		})
	}
	sort.Slice(clusters, func(i, j int) bool {
		if clusters[i].SessionCount != clusters[j].SessionCount {
			return clusters[i].SessionCount > clusters[j].SessionCount
		}
		if freshnessRank(clusters[i].Freshness) != freshnessRank(clusters[j].Freshness) {
			return freshnessRank(clusters[i].Freshness) < freshnessRank(clusters[j].Freshness)
		}
		if clusters[i].Project != clusters[j].Project {
			return clusters[i].Project < clusters[j].Project
		}
		return clusters[i].Tool < clusters[j].Tool
	})
	return suspicionCount, len(clusters), clusters
}

func formatDuplicateOverlapClusters(clusters []duplicateOverlapCluster) string {
	if len(clusters) == 0 {
		return ""
	}
	parts := make([]string, 0, len(clusters))
	for i, cluster := range clusters {
		if i >= 3 {
			break
		}
		parts = append(parts, fmt.Sprintf("%s/%s %s x%d", cluster.Project, cluster.Tool, cluster.Freshness, cluster.SessionCount))
	}
	if len(clusters) > 3 {
		parts = append(parts, fmt.Sprintf("+%d more", len(clusters)-3))
	}
	return strings.Join(parts, "; ")
}

func summarizeCandidateWorkitems(items []snapshot.CandidateWorkitemSnapshot, sessionCount int) (coveredSessionCount int, coveragePct float64, confidenceBreakdown []snapshot.ConfidenceCountSnapshot) {
	confidenceCounts := map[string]int{}
	for _, item := range items {
		confidenceCounts[item.Confidence]++
		if candidateWorkitemAnchorsProject(item) {
			coveredSessionCount += item.SessionCount
		}
	}
	return coveredSessionCount, ratioPct(coveredSessionCount, sessionCount), buildConfidenceBreakdown(confidenceCounts)
}

func candidateWorkitemAnchorsProject(item snapshot.CandidateWorkitemSnapshot) bool {
	return hasAssignedProject(item.Project)
}

func hasAssignedProject(project string) bool {
	switch strings.ToLower(strings.TrimSpace(project)) {
	case "", "unassigned":
		return false
	default:
		return true
	}
}

func projectAnchoredProjectSnapshots(projects []snapshot.ProjectSnapshot) []snapshot.ProjectSnapshot {
	out := make([]snapshot.ProjectSnapshot, 0, len(projects))
	for _, project := range projects {
		if hasAssignedProject(project.Project) {
			out = append(out, project)
		}
	}
	return out
}

func projectAnchoredLiveSessions(sessions []snapshot.LiveSessionSnapshot) []snapshot.LiveSessionSnapshot {
	out := make([]snapshot.LiveSessionSnapshot, 0, len(sessions))
	for _, session := range sessions {
		if hasAssignedProject(session.Project) {
			out = append(out, session)
		}
	}
	return out
}

func projectAttentionWeight(project snapshot.ProjectSnapshot) float64 {
	switch project.AttentionBasis {
	case "process_count":
		if project.ProcessCount > 0 {
			return float64(project.ProcessCount)
		}
	case "session_count":
		if project.SessionCount > 0 {
			return float64(project.SessionCount)
		}
	}
	if project.AttentionSharePct > 0 {
		return project.AttentionSharePct
	}
	if project.SessionCount > 0 {
		return float64(project.SessionCount)
	}
	if project.ProcessCount > 0 {
		return float64(project.ProcessCount)
	}
	return 0
}

func formatConfidenceBreakdown(breakdown []snapshot.ConfidenceCountSnapshot) string {
	if len(breakdown) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(breakdown))
	for _, item := range breakdown {
		parts = append(parts, fmt.Sprintf("%d %s", item.Count, item.Level))
	}
	return strings.Join(parts, ", ")
}

func competingProjectCount(activeProjectCount, recentProjectCount, projectCount int) int {
	switch {
	case activeProjectCount > 1:
		return activeProjectCount - 1
	case recentProjectCount > 1:
		return recentProjectCount - 1
	case projectCount > 1:
		return projectCount - 1
	default:
		return 0
	}
}

func observedLoadPeak(currentSessions int, historicPeaks snapshot.HistoricPeaks, now time.Time) (int, string, string) {
	bestValue := 0
	bestSource := ""
	bestAt := ""
	if currentSessions > 0 {
		bestValue = currentSessions
		bestSource = "current_snapshot"
		bestAt = now.Format(time.RFC3339)
	}
	if historicPeaks.Today.SessionConcurrency.Value > bestValue {
		bestValue = historicPeaks.Today.SessionConcurrency.Value
		bestSource = "today_transcript_peak"
		bestAt = historicPeaks.Today.SessionConcurrency.At
	}
	if historicPeaks.SevenDay.SessionConcurrency.Value > bestValue {
		bestValue = historicPeaks.SevenDay.SessionConcurrency.Value
		bestSource = "seven_day_transcript_peak"
		bestAt = historicPeaks.SevenDay.SessionConcurrency.At
	}
	return bestValue, bestSource, bestAt
}

func loadPeakSourceLabel(source string) string {
	switch source {
	case "today_transcript_peak":
		return "today transcript peak"
	case "seven_day_transcript_peak":
		return "7D transcript peak"
	case "current_snapshot":
		return "current snapshot"
	default:
		return "observed peak"
	}
}

func formatDurationLabel(duration time.Duration) string {
	if duration <= 0 {
		return "0s"
	}
	if duration%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(duration/time.Hour))
	}
	if duration%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(duration/time.Minute))
	}
	return fmt.Sprintf("%ds", int(duration/time.Second))
}

func coordinationPosture(signals []snapshot.RiskSignalSnapshot) string {
	return "observed"
}
