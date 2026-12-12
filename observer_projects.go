package main

import (
	"fmt"
	"sort"
	"time"

	"agentload/internal/snapshot"
)

func buildProjectFocus(sessions []observedSession, now time.Time) []snapshot.ProjectSnapshot {
	type toolAggregate struct {
		sessionCount     int
		activeBurstCount int
		processes        map[int]struct{}
		tokenUsage       snapshot.TokenUsage
		modelUsage       snapshot.ModelTokenUsage
	}
	type worktreeAggregate struct {
		name             string
		branch           string
		sessionCount     int
		activeBurstCount int
		processes        map[int]struct{}
		lastEvent        time.Time
	}
	type aggregate struct {
		project                            string
		worktrees                          map[string]*worktreeAggregate
		branches                           map[string]struct{}
		sessionCount                       int
		activeBurstCount                   int
		mainAgentSessions                  int
		subagentSessions                   int
		unknownRoleSessions                int
		staleSessionCount                  int
		recentSessionCount                 int
		processes                          map[int]struct{}
		lastEvent                          time.Time
		tools                              map[string]*toolAggregate
		tokenUsage                         snapshot.TokenUsage
		modelUsage                         snapshot.ModelTokenUsage
		confidenceCounts                   map[string]int
		provenanceCounts                   map[string]int
		projectAttributionConfidenceCounts map[string]int
		projectAttributionSourceCounts     map[string]int
		missingTranscriptCount             int
	}

	projects := map[string]*aggregate{}
	pidProjects := map[int]map[string]struct{}{}
	for i := range sessions {
		row := &sessions[i]
		session, observation, facts := row.live, row.activity, row.facts
		projectAttribution := row.project
		projectName := projectAttribution.Project
		if projectName == "" {
			projectName = "unassigned"
		}
		item := projects[projectName]
		if item == nil {
			item = &aggregate{
				project:                            projectName,
				worktrees:                          map[string]*worktreeAggregate{},
				branches:                           map[string]struct{}{},
				processes:                          map[int]struct{}{},
				tools:                              map[string]*toolAggregate{},
				confidenceCounts:                   map[string]int{},
				provenanceCounts:                   map[string]int{},
				projectAttributionConfidenceCounts: map[string]int{},
				projectAttributionSourceCounts:     map[string]int{},
			}
			projects[projectName] = item
		}
		// Resolve which checkout of the project this session sits in. Every
		// session lands in exactly one bucket — the main checkout when it has no
		// worktree — so the per-worktree counts sum to the project totals.
		worktreeName, worktreeBranch := row.worktree, row.branch
		if worktreeBranch != "" {
			item.branches[worktreeBranch] = struct{}{}
		}
		worktree := item.worktrees[worktreeName]
		if worktree == nil {
			worktree = &worktreeAggregate{name: worktreeName, processes: map[int]struct{}{}}
			item.worktrees[worktreeName] = worktree
		}
		if worktree.branch == "" {
			worktree.branch = worktreeBranch
		}
		worktree.sessionCount++
		if facts.RecentMovement {
			worktree.activeBurstCount++
		}
		if session.Trace != nil && session.Trace.LastEvent.After(worktree.lastEvent) {
			worktree.lastEvent = session.Trace.LastEvent
		}
		for _, pid := range facts.ProcessIDs {
			worktree.processes[pid] = struct{}{}
		}
		item.sessionCount++
		switch facts.Role {
		case "main":
			item.mainAgentSessions++
		case "subagent":
			item.subagentSessions++
		default:
			item.unknownRoleSessions++
		}
		item.confidenceCounts[observation.Confidence]++
		item.projectAttributionConfidenceCounts[projectAttribution.Confidence]++
		item.projectAttributionSourceCounts[projectAttribution.Source]++
		if observation.MissingTranscript {
			item.missingTranscriptCount++
		}
		if facts.StaleSession {
			item.staleSessionCount++
		}
		if facts.RecentSession {
			item.recentSessionCount++
		}
		for _, source := range observation.Provenance {
			item.provenanceCounts[source]++
		}
		toolAgg := item.tools[session.Tool]
		if toolAgg == nil {
			toolAgg = &toolAggregate{processes: map[int]struct{}{}}
			item.tools[session.Tool] = toolAgg
		}
		toolAgg.sessionCount++
		if session.Trace != nil && !session.Trace.TokenUsage.Empty() {
			item.tokenUsage.Add(session.Trace.TokenUsage)
			toolAgg.tokenUsage.Add(session.Trace.TokenUsage)
			if len(session.Trace.ModelUsage) > 0 {
				if item.modelUsage == nil {
					item.modelUsage = snapshot.ModelTokenUsage{}
				}
				if toolAgg.modelUsage == nil {
					toolAgg.modelUsage = snapshot.ModelTokenUsage{}
				}
				for model, usage := range session.Trace.ModelUsage {
					item.modelUsage.Add(model, usage)
					toolAgg.modelUsage.Add(model, usage)
				}
			}
		}
		if facts.RecentMovement {
			item.activeBurstCount++
			toolAgg.activeBurstCount++
		}
		if session.Trace != nil && session.Trace.LastEvent.After(item.lastEvent) {
			item.lastEvent = session.Trace.LastEvent
		}
		for _, pid := range facts.ProcessIDs {
			item.processes[pid] = struct{}{}
			toolAgg.processes[pid] = struct{}{}
			if pidProjects[pid] == nil {
				pidProjects[pid] = map[string]struct{}{}
			}
			pidProjects[pid][projectName] = struct{}{}
		}
	}

	attentionBasis := "process_count"
	attentionDenominator := len(pidProjects)
	for _, mappedProjects := range pidProjects {
		if len(mappedProjects) > 1 {
			attentionBasis = "session_count"
			break
		}
	}
	if attentionBasis == "session_count" || attentionDenominator == 0 {
		attentionBasis = "session_count"
		attentionDenominator = len(sessions)
	}

	// Main checkout first, then worktrees by name, so a project's tree order is
	// stable across refreshes.
	buildWorktrees := func(items map[string]*worktreeAggregate) []snapshot.ProjectWorktreeSnapshot {
		if len(items) == 0 {
			return nil
		}
		out := make([]snapshot.ProjectWorktreeSnapshot, 0, len(items))
		for _, wt := range items {
			snap := snapshot.ProjectWorktreeSnapshot{
				Name:             wt.name,
				Branch:           wt.branch,
				SessionCount:     wt.sessionCount,
				ActiveBurstCount: wt.activeBurstCount,
				ProcessCount:     len(wt.processes),
			}
			if !wt.lastEvent.IsZero() {
				snap.LastEventAt = wt.lastEvent.Format(time.RFC3339)
			}
			out = append(out, snap)
		}
		sort.Slice(out, func(i, j int) bool {
			return out[i].Name < out[j].Name
		})
		return out
	}

	out := make([]snapshot.ProjectSnapshot, 0, len(projects))
	for _, item := range projects {
		project := snapshot.ProjectSnapshot{
			Project:                         item.project,
			Worktrees:                       buildWorktrees(item.worktrees),
			Branches:                        uniqueSortedStrings(mapKeys(item.branches)),
			SessionCount:                    item.sessionCount,
			ActiveBurstCount:                item.activeBurstCount,
			MainAgentSessions:               item.mainAgentSessions,
			SubagentSessions:                item.subagentSessions,
			UnknownRoleSessions:             item.unknownRoleSessions,
			ProcessCount:                    len(item.processes),
			AttentionBasis:                  attentionBasis,
			StaleSessionCount:               item.staleSessionCount,
			RecentSessionCount:              item.recentSessionCount,
			Confidence:                      summarizeConfidence(item.confidenceCounts, item.sessionCount),
			ConfidenceBreakdown:             buildConfidenceBreakdown(item.confidenceCounts),
			ConfidenceReasons:               projectConfidenceReasons(item.confidenceCounts, item.missingTranscriptCount),
			ProjectAttributionConfidence:    summarizeConfidence(item.projectAttributionConfidenceCounts, item.sessionCount),
			ProjectAttributionReasons:       buildProjectAttributionReasons(item.projectAttributionSourceCounts),
			ProjectAttributionSourceSummary: buildProjectAttributionSourceSummary(item.projectAttributionSourceCounts),
			ProvenanceSummary:               buildProvenanceSummary(item.provenanceCounts),
		}
		attentionNumerator := len(item.processes)
		if attentionBasis == "session_count" {
			attentionNumerator = item.sessionCount
		}
		project.AttentionSharePct = ratioPct(attentionNumerator, attentionDenominator)
		if !item.lastEvent.IsZero() {
			age := now.Sub(item.lastEvent)
			if age < 0 {
				age = 0
			}
			project.LastEventAt = item.lastEvent.Format(time.RFC3339)
			project.LastEventAgeSeconds = int(age.Seconds())
		}
		if !item.tokenUsage.Empty() {
			tokenUsage := item.tokenUsage
			project.TokenUsage = &tokenUsage
			project.TokenUsageSource = "transcript_usage"
			project.TokenUsageConfidence = "measured"
		}
		project.ModelUsage = item.modelUsage.Rows()
		for tool, toolAgg := range item.tools {
			toolSnapshot := snapshot.ProjectToolSnapshot{
				Tool:             tool,
				SessionCount:     toolAgg.sessionCount,
				ActiveBurstCount: toolAgg.activeBurstCount,
				ProcessCount:     len(toolAgg.processes),
			}
			if !toolAgg.tokenUsage.Empty() {
				tokenUsage := toolAgg.tokenUsage
				toolSnapshot.TokenUsage = &tokenUsage
				toolSnapshot.TokenUsageSource = "transcript_usage"
				toolSnapshot.TokenUsageConfidence = "measured"
			}
			toolSnapshot.ModelUsage = toolAgg.modelUsage.Rows()
			project.Tools = append(project.Tools, toolSnapshot)
		}
		sort.Slice(project.Tools, func(i, j int) bool {
			if project.Tools[i].ActiveBurstCount != project.Tools[j].ActiveBurstCount {
				return project.Tools[i].ActiveBurstCount > project.Tools[j].ActiveBurstCount
			}
			if project.Tools[i].SessionCount != project.Tools[j].SessionCount {
				return project.Tools[i].SessionCount > project.Tools[j].SessionCount
			}
			return project.Tools[i].Tool < project.Tools[j].Tool
		})
		out = append(out, project)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ActiveBurstCount != out[j].ActiveBurstCount {
			return out[i].ActiveBurstCount > out[j].ActiveBurstCount
		}
		if out[i].SessionCount != out[j].SessionCount {
			return out[i].SessionCount > out[j].SessionCount
		}
		if out[i].ProcessCount != out[j].ProcessCount {
			return out[i].ProcessCount > out[j].ProcessCount
		}
		ageI := out[i].LastEventAgeSeconds
		ageJ := out[j].LastEventAgeSeconds
		if out[i].LastEventAt == "" {
			ageI = int(^uint(0) >> 1)
		}
		if out[j].LastEventAt == "" {
			ageJ = int(^uint(0) >> 1)
		}
		if ageI != ageJ {
			return ageI < ageJ
		}
		return out[i].Project < out[j].Project
	})
	return out
}

func summarizeConfidence(counts map[string]int, total int) string {
	if total <= 0 {
		return ""
	}
	if counts["high"] == total {
		return "high"
	}
	if counts["low"] == total {
		return "low"
	}
	return "medium"
}

func buildConfidenceBreakdown(counts map[string]int) []snapshot.ConfidenceCountSnapshot {
	order := []string{"high", "medium", "low"}
	out := make([]snapshot.ConfidenceCountSnapshot, 0, len(order))
	for _, level := range order {
		if count := counts[level]; count > 0 {
			out = append(out, snapshot.ConfidenceCountSnapshot{
				Level: level,
				Count: count,
			})
		}
	}
	return out
}

func projectConfidenceReasons(counts map[string]int, missingTranscriptCount int) []string {
	reasons := []string{}
	if counts["low"] > 0 {
		reasons = append(reasons, fmt.Sprintf("%d session mappings are low-confidence", counts["low"]))
	}
	if missingTranscriptCount > 0 {
		reasons = append(reasons, fmt.Sprintf("%d sessions are missing transcript timing", missingTranscriptCount))
	}
	if counts["high"] > 0 && (counts["medium"] > 0 || counts["low"] > 0) {
		reasons = append(reasons, "project mixes direct transcript-path evidence with weaker mappings")
	}
	return reasons
}

func buildProvenanceSummary(counts map[string]int) []snapshot.ProvenanceCountSnapshot {
	order := []string{"transcript_path", "transcript_activity", "command_hint", "fallback_session_id"}
	out := make([]snapshot.ProvenanceCountSnapshot, 0, len(order))
	for _, source := range order {
		if count := counts[source]; count > 0 {
			out = append(out, snapshot.ProvenanceCountSnapshot{
				Source: source,
				Count:  count,
			})
		}
	}
	return out
}

func ratioPct(numerator, denominator int) float64 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}
	return float64(numerator*1000) / float64(denominator) / 10
}

func ratioPctFloat(numerator, denominator float64) float64 {
	if numerator <= 0 || denominator <= 0 {
		return 0
	}
	return numerator * 100 / denominator
}

func confidenceRank(level string) int {
	switch level {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}
