package main

import (
	"sort"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

// One interpretation of each session feeds the counters, rows and project
// groups. All three surfaces use the same event time, role and attribution.
type observedSession struct {
	live             *snapshot.LiveSession
	activity         liveSessionObservation
	facts            SessionMetricFacts
	role             sessionRoleObservation
	project          projectAttributionObservation
	worktree, branch string
}

func observeSessions(live []snapshot.LiveSession, adapters *codingAgentRegistry, idleGap time.Duration, now time.Time) []observedSession {
	out := make([]observedSession, len(live))
	for i := range live {
		session := &live[i]
		activity := observeLiveSession(*session, idleGap, now)
		activity.PartialMovement = adapters.partialMovement(session.Tool)
		role := observeSessionRole(*session)
		worktree, branch := sessionCheckout(session)
		out[i] = observedSession{
			live: session, activity: activity, role: role,
			facts:   metricFactsForLiveSession(*session, activity, role),
			project: observeProjectAttribution(*session), worktree: worktree, branch: branch,
		}
	}
	return out
}

func sessionCheckout(session *snapshot.LiveSession) (name, branch string) {
	if session.Trace != nil {
		name = strings.TrimSpace(session.Trace.Worktree)
		branch = strings.TrimSpace(session.Trace.Branch)
	}
	if name != "" || session.Path == "" {
		return name, branch
	}
	if _, wt, br := resolveRepoBoundary(session.Path); wt != "" {
		if branch == "" {
			branch = br
		}
		return wt, branch
	}
	_, name = resolvePathWorktree(session.Path)
	return name, branch
}

func projectLiveSessions(sessions []observedSession, idleGap time.Duration) []snapshot.LiveSessionSnapshot {
	out := make([]snapshot.LiveSessionSnapshot, 0, len(sessions))
	for i := range sessions {
		row := &sessions[i]
		session, observation, facts := row.live, row.activity, row.facts
		projectAttribution, role := row.project, row.role
		attentionState, attentionReason := attentionStateForSession(facts.Role, observation)
		item := snapshot.LiveSessionSnapshot{
			Tool:                         session.Tool,
			SessionID:                    session.SessionID,
			SessionRole:                  facts.Role,
			RoleConfidence:               role.Confidence,
			RoleReasons:                  role.Reasons,
			Project:                      projectAttribution.Project,
			Path:                         session.Path,
			ProcessCount:                 facts.ProcessPressure,
			ActiveBurst:                  facts.RecentMovement,
			Freshness:                    observation.Freshness,
			NeedsReview:                  attentionState == attentionStateNeedsReview,
			AttentionState:               attentionState,
			AttentionReason:              attentionReason,
			MappingMethod:                observation.MappingMethod,
			MissingTranscript:            observation.MissingTranscript,
			Confidence:                   observation.Confidence,
			ConfidenceReasons:            observation.ConfidenceReasons,
			ProjectAttributionSource:     projectAttribution.Source,
			ProjectAttributionConfidence: projectAttribution.Confidence,
			ProjectAttributionReasons:    projectAttribution.Reasons,
			Provenance:                   observation.Provenance,
		}
		item.HostApps = sortedHostApps(session.HostApps)
		if session.Trace != nil {
			item.ModelUsage = session.Trace.ModelUsage.Rows()
			item.ThreadSource = strings.TrimSpace(session.Trace.ThreadSource)
			item.ParentThreadID = strings.TrimSpace(session.Trace.ParentThreadID)
			item.AgentRole = strings.TrimSpace(session.Trace.AgentRole)
			item.AgentNickname = strings.TrimSpace(session.Trace.AgentNickname)
			item.RoleHintSource = strings.TrimSpace(session.Trace.RoleHintSource)
			item.IndependentlyRun = session.Trace.IndependentlyRun
			item.Worktree, item.Branch = row.worktree, row.branch
			if duration, ok := buildSessionDurationMetrics(session.Trace, idleGap, 0); ok {
				item.FirstEventAt = duration.FirstEventAt.Format(time.RFC3339)
				item.ObservedDurationSeconds = duration.ObservedDurationSeconds
				item.ActiveDurationSeconds = duration.ActiveDurationSeconds
				item.IdleDurationSeconds = duration.IdleDurationSeconds
			}
			if !session.Trace.TokenUsage.Empty() {
				tokenUsage := session.Trace.TokenUsage
				item.TokenUsage = &tokenUsage
				item.TokenUsageSource = "transcript_usage"
				item.TokenUsageConfidence = "measured"
			}
		}
		if observation.LastEventAt != "" {
			item.LastEventAt = observation.LastEventAt
			item.LastEventAgeSeconds = observation.LastEventAgeSeconds
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool {
		if freshnessRank(out[i].Freshness) != freshnessRank(out[j].Freshness) {
			return freshnessRank(out[i].Freshness) < freshnessRank(out[j].Freshness)
		}
		if out[i].ProcessCount != out[j].ProcessCount {
			return out[i].ProcessCount > out[j].ProcessCount
		}
		ageI := sessionSortAge(out[i])
		ageJ := sessionSortAge(out[j])
		if ageI != ageJ {
			return ageI < ageJ
		}
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out
}

type sessionRoleObservation struct {
	Role       string
	Confidence string
	Reasons    []string
}

type liveSessionObservation struct {
	Freshness           string
	MappingMethod       string
	MissingTranscript   bool
	Confidence          string
	ConfidenceReasons   []string
	Provenance          []string
	LastEventAt         string
	LastEventAgeSeconds int
	ActiveBurst         bool
	Stale               bool
	Recent              bool
	PartialMovement     bool
}

func observeSessionRole(session snapshot.LiveSession) sessionRoleObservation {
	trace := session.Trace
	role := sessionRoleObservation{
		Role:       "unknown",
		Confidence: "low",
	}
	if trace == nil {
		role.Reasons = append(role.Reasons, "no transcript role metadata")
		return role
	}
	switch strings.TrimSpace(trace.ThreadSource) {
	case "subagent":
		role.Role = "subagent"
		role.Confidence = "high"
		role.Reasons = append(role.Reasons, "thread_source=subagent")
	case "user":
		role.Role = "main"
		role.Confidence = "high"
		role.Reasons = append(role.Reasons, "thread_source=user")
	}
	if strings.TrimSpace(trace.ParentThreadID) != "" {
		role.Role = "subagent"
		role.Confidence = "high"
		role.Reasons = append(role.Reasons, "parent_thread_id present")
	}
	if strings.TrimSpace(trace.RoleHintSource) == "codexl_lane_path" {
		role.Role = "subagent"
		role.Confidence = maxConfidence(role.Confidence, "medium")
		role.Reasons = append(role.Reasons, "codexL lane transcript path")
	}
	if role.Role == "unknown" && trace.IndependentlyRun {
		role.Role = "main"
		role.Confidence = "medium"
		role.Reasons = append(role.Reasons, "independently resumable session log")
	}
	if role.Role == "unknown" && strings.TrimSpace(session.SessionID) != "" && len(session.Processes) > 0 {
		role.Confidence = "low"
		role.Reasons = append(role.Reasons, "process and session id present but role metadata absent")
	}
	if len(role.Reasons) == 0 {
		role.Reasons = append(role.Reasons, "role metadata unavailable")
	}
	role.Reasons = uniqueSortedStrings(role.Reasons)
	return role
}

func maxConfidence(a, b string) string {
	if confidenceRank(b) > confidenceRank(a) {
		return b
	}
	if strings.TrimSpace(a) == "" {
		return b
	}
	return a
}

func observeLiveSession(session snapshot.LiveSession, idleGap time.Duration, now time.Time) liveSessionObservation {
	effectiveIdleGap := idleGap
	if effectiveIdleGap <= 0 {
		effectiveIdleGap = 90 * time.Second
	}
	observation := liveSessionObservation{
		Freshness:         freshnessUnknown,
		MappingMethod:     sessionMappingMethod(session.Mapping),
		MissingTranscript: !sessionHasTranscriptTiming(session),
		Confidence:        "low",
		Provenance:        sessionProvenance(session.Mapping),
	}
	if observation.MappingMethod == "" {
		observation.MappingMethod = "fallback_session_id"
	}
	if len(observation.Provenance) == 0 {
		observation.Provenance = []string{"fallback_session_id"}
	}

	if !observation.MissingTranscript {
		age := now.Sub(session.Trace.LastEvent)
		if age < 0 {
			age = 0
		}
		observation.LastEventAt = session.Trace.LastEvent.Format(time.RFC3339)
		observation.LastEventAgeSeconds = int(age.Seconds())
		observation.Freshness = freshnessFromEventAge(age, effectiveIdleGap)
		observation.ActiveBurst = observation.Freshness == freshnessActive
		observation.Stale = observation.Freshness == freshnessStale
	}
	if session.Trace != nil && !session.Trace.FirstEvent.IsZero() {
		windowStart := now.Add(-recentSessionWindow(effectiveIdleGap))
		observation.Recent = !session.Trace.FirstEvent.Before(windowStart) && !session.Trace.FirstEvent.After(now)
	}

	switch {
	case session.Mapping.ParsedTranscriptID:
		observation.Confidence = "high"
	case session.Mapping.CommandHint:
		observation.Confidence = "medium"
	}
	if session.Mapping.FallbackSessionID {
		if !session.Mapping.ParsedTranscriptID && !session.Mapping.CommandHint {
			observation.ConfidenceReasons = append(observation.ConfidenceReasons, "session id falls back to filename-derived evidence")
		} else {
			observation.ConfidenceReasons = append(observation.ConfidenceReasons, "filename-derived fallback evidence also matched this session")
		}
	}
	if session.Mapping.CommandHint && !session.Mapping.ParsedTranscriptID {
		observation.ConfidenceReasons = append(observation.ConfidenceReasons, "mapped from command hint instead of a parsed transcript session id")
	}
	if observation.MissingTranscript {
		observation.Confidence = lowerConfidence(observation.Confidence)
		observation.ConfidenceReasons = append(observation.ConfidenceReasons, "transcript timing missing")
	}
	return observation
}

func sessionSortAge(item snapshot.LiveSessionSnapshot) int {
	if item.LastEventAt == "" {
		return int(^uint(0) >> 1)
	}
	return item.LastEventAgeSeconds
}

func sessionHasTranscriptTiming(session snapshot.LiveSession) bool {
	return session.Trace != nil && !session.Trace.LastEvent.IsZero()
}

func sessionProvenance(mapping snapshot.LiveSessionMapping) []string {
	out := []string{}
	if mapping.TranscriptPath {
		out = append(out, "transcript_path")
	}
	if mapping.TranscriptActivity {
		out = append(out, "transcript_activity")
	}
	if mapping.CommandHint {
		out = append(out, "command_hint")
	}
	if mapping.FallbackSessionID {
		out = append(out, "fallback_session_id")
	}
	return out
}

func sessionMappingMethod(mapping snapshot.LiveSessionMapping) string {
	switch {
	case mapping.ParsedTranscriptID:
		return "transcript_path"
	case mapping.CommandHint:
		return "command_hint"
	case mapping.FallbackSessionID:
		return "fallback_session_id"
	case mapping.TranscriptPath:
		return "transcript_path"
	default:
		return ""
	}
}

func staleSessionThreshold(idleGap time.Duration) time.Duration {
	if idleGap <= 0 {
		idleGap = 90 * time.Second
	}
	threshold := idleGap * 3
	if threshold < 5*time.Minute {
		threshold = 5 * time.Minute
	}
	return threshold
}

func recentSessionWindow(idleGap time.Duration) time.Duration {
	if idleGap <= 0 {
		idleGap = 90 * time.Second
	}
	window := idleGap * 10
	if window < 15*time.Minute {
		window = 15 * time.Minute
	}
	if window > time.Hour {
		window = time.Hour
	}
	return window
}

func lowerConfidence(level string) string {
	switch level {
	case "high":
		return "medium"
	default:
		return "low"
	}
}
