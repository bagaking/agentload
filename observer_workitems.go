package main

import (
	"fmt"
	"sort"
	"strings"

	"agentload/internal/snapshot"
)

// sessionProcessIDsByKey exposes per-session PID evidence so aggregates over
// session snapshots can dedupe shared processes instead of re-counting them.
func sessionProcessIDsByKey(sessions []observedSession) map[string][]int {
	out := make(map[string][]int, len(sessions))
	for i := range sessions {
		row := &sessions[i]
		key := liveSessionKeyForID(row.live.Tool, row.live.SessionID)
		if key != "" {
			out[key] = append(out[key], row.facts.ProcessIDs...)
		}
	}
	return out
}

func buildCandidateWorkitems(sessions []snapshot.LiveSessionSnapshot, sessionProcessIDs map[string][]int) []snapshot.CandidateWorkitemSnapshot {
	type aggregate struct {
		key                                string
		project                            string
		tool                               string
		freshnessBucket                    string
		sessionCount                       int
		processCount                       int
		processPIDs                        map[int]struct{}
		sessionIDs                         []string
		seenSessionIDs                     map[string]struct{}
		provenanceCounts                   map[string]int
		confidenceCounts                   map[string]int
		projectAttributionConfidenceCounts map[string]int
		projectAttributionSourceCounts     map[string]int
		minConfidence                      string
		lowConfidenceCount                 int
		missingTranscriptCount             int
	}

	groups := map[string]*aggregate{}
	for _, session := range sessions {
		projectName := strings.TrimSpace(session.Project)
		if projectName == "" {
			projectName = "unassigned"
		}
		freshnessBucket := strings.TrimSpace(session.Freshness)
		if freshnessBucket == "" {
			freshnessBucket = freshnessUnknown
		}
		key := fmt.Sprintf("project=%s|tool=%s|freshness=%s", projectName, session.Tool, freshnessBucket)
		item := groups[key]
		if item == nil {
			item = &aggregate{
				key:                                key,
				project:                            projectName,
				tool:                               session.Tool,
				freshnessBucket:                    freshnessBucket,
				processPIDs:                        map[int]struct{}{},
				seenSessionIDs:                     map[string]struct{}{},
				provenanceCounts:                   map[string]int{},
				confidenceCounts:                   map[string]int{},
				projectAttributionConfidenceCounts: map[string]int{},
				projectAttributionSourceCounts:     map[string]int{},
			}
			groups[key] = item
		}
		item.sessionCount++
		// Dedupe by PID when the session carries PID evidence: one process
		// mapped to several sessions in this bucket must count once. Sessions
		// without PID evidence fall back to their disclosed process count.
		if pids, ok := sessionProcessIDs[liveSessionKeyForID(session.Tool, session.SessionID)]; ok {
			for _, pid := range pids {
				item.processPIDs[pid] = struct{}{}
			}
		} else {
			item.processCount += session.ProcessCount
		}
		item.confidenceCounts[session.Confidence]++
		projectAttributionConfidence := strings.TrimSpace(session.ProjectAttributionConfidence)
		if projectAttributionConfidence == "" {
			projectAttributionConfidence = projectAttributionConfidenceForProject(session.Project)
		}
		item.projectAttributionConfidenceCounts[projectAttributionConfidence]++
		projectAttributionSource := strings.TrimSpace(session.ProjectAttributionSource)
		if projectAttributionSource == "" {
			projectAttributionSource = projectAttributionSourceForProject(session.Project)
		}
		item.projectAttributionSourceCounts[projectAttributionSource]++
		if session.Confidence == "low" {
			item.lowConfidenceCount++
		}
		if item.minConfidence == "" || confidenceRank(session.Confidence) < confidenceRank(item.minConfidence) {
			item.minConfidence = session.Confidence
		}
		if session.MissingTranscript {
			item.missingTranscriptCount++
		}
		if session.SessionID != "" {
			if _, ok := item.seenSessionIDs[session.SessionID]; !ok {
				item.seenSessionIDs[session.SessionID] = struct{}{}
				item.sessionIDs = append(item.sessionIDs, session.SessionID)
			}
		}
		for _, source := range session.Provenance {
			item.provenanceCounts[source]++
		}
	}

	out := make([]snapshot.CandidateWorkitemSnapshot, 0, len(groups))
	for _, item := range groups {
		confidence := item.minConfidence
		if confidence == "" {
			confidence = summarizeConfidence(item.confidenceCounts, item.sessionCount)
		}
		if item.sessionCount > 1 && confidence == "high" {
			confidence = "medium"
		}
		sort.Strings(item.sessionIDs)
		reasons := []string{"grouped only by project + tool + freshness bucket"}
		if item.sessionCount > 1 {
			reasons = append(reasons, fmt.Sprintf("%d sessions share this conservative bucket", item.sessionCount))
		}
		if item.lowConfidenceCount > 0 {
			reasons = append(reasons, fmt.Sprintf("%d sessions are low-confidence", item.lowConfidenceCount))
		}
		if item.missingTranscriptCount > 0 {
			reasons = append(reasons, fmt.Sprintf("%d sessions are missing transcript timing", item.missingTranscriptCount))
		}
		out = append(out, snapshot.CandidateWorkitemSnapshot{
			Key:                             item.key,
			Project:                         item.project,
			Tool:                            item.tool,
			FreshnessBucket:                 item.freshnessBucket,
			SessionCount:                    item.sessionCount,
			ProcessCount:                    item.processCount + len(item.processPIDs),
			SessionIDs:                      item.sessionIDs,
			Canonical:                       false,
			InferenceMode:                   "project_tool_freshness",
			FallbackView:                    "project_anchored",
			Confidence:                      confidence,
			ConfidenceReasons:               reasons,
			ProjectAttributionConfidence:    summarizeConfidence(item.projectAttributionConfidenceCounts, item.sessionCount),
			ProjectAttributionReasons:       buildProjectAttributionReasons(item.projectAttributionSourceCounts),
			ProjectAttributionSourceSummary: buildProjectAttributionSourceSummary(item.projectAttributionSourceCounts),
			ProvenanceSummary:               buildProvenanceSummary(item.provenanceCounts),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if freshnessRank(out[i].FreshnessBucket) != freshnessRank(out[j].FreshnessBucket) {
			return freshnessRank(out[i].FreshnessBucket) < freshnessRank(out[j].FreshnessBucket)
		}
		if out[i].SessionCount != out[j].SessionCount {
			return out[i].SessionCount > out[j].SessionCount
		}
		if out[i].ProcessCount != out[j].ProcessCount {
			return out[i].ProcessCount > out[j].ProcessCount
		}
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].Key < out[j].Key
	})
	return out
}
