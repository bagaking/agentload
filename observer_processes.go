package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"agentload/internal/snapshot"
)

func projectLiveProcessesWithSessions(processes []snapshot.LiveProcess, liveSessions []snapshot.LiveSession, liveSessionSnapshots []snapshot.LiveSessionSnapshot, mappings map[int][]normalizedProcessSession) []snapshot.LiveProcessSnapshot {
	sessionSnapshotsByID := map[string]snapshot.LiveSessionSnapshot{}
	for _, session := range liveSessionSnapshots {
		if session.SessionID == "" {
			continue
		}
		sessionSnapshotsByID[liveSessionKeyForID(session.Tool, session.SessionID)] = session
	}
	processSessionIDs := map[int]map[string]struct{}{}
	for _, session := range liveSessions {
		if session.SessionID == "" {
			continue
		}
		key := liveSessionKeyForID(session.Tool, session.SessionID)
		for pid := range session.Processes {
			if processSessionIDs[pid] == nil {
				processSessionIDs[pid] = map[string]struct{}{}
			}
			processSessionIDs[pid][key] = struct{}{}
		}
	}
	out := make([]snapshot.LiveProcessSnapshot, 0, len(processes))
	for _, process := range processes {
		processSessions := mappings[process.PID]
		snap := snapshot.LiveProcessSnapshot{
			PID:                  process.PID,
			Tool:                 process.Tool,
			DisplayName:          processDisplayName(process),
			Command:              process.Command,
			CPUPercent:           process.CPUPercent,
			MemoryBytes:          process.MemoryBytes,
			DiskReadBytes:        process.DiskReadBytes,
			DiskWriteBytes:       process.DiskWriteBytes,
			DiskReadBytesPerSec:  process.DiskReadBytesPerSec,
			DiskWriteBytesPerSec: process.DiskWriteBytesPerSec,
			Elapsed:              process.Elapsed,
			HostApp:              cloneHostApp(process.HostApp),
		}
		sessionIDs := []string{}
		sessionPaths := []string{}
		seenIDs := map[string]struct{}{}
		seenPaths := map[string]struct{}{}
		sessionKeys := map[string]struct{}{}
		for _, candidate := range processSessions {
			if candidate.Path != "" {
				if _, ok := seenPaths[candidate.Path]; !ok {
					seenPaths[candidate.Path] = struct{}{}
					sessionPaths = append(sessionPaths, candidate.Path)
				}
			}
			if candidate.SessionID == "" {
				continue
			}
			if _, ok := seenIDs[candidate.SessionID]; ok {
				continue
			}
			seenIDs[candidate.SessionID] = struct{}{}
			sessionIDs = append(sessionIDs, candidate.SessionID)
			sessionKeys[liveSessionKeyForID(candidate.Tool, candidate.SessionID)] = struct{}{}
		}
		for key := range processSessionIDs[process.PID] {
			sessionKeys[key] = struct{}{}
			session := sessionSnapshotsByID[key]
			if session.SessionID == "" {
				continue
			}
			if _, ok := seenIDs[session.SessionID]; ok {
				continue
			}
			seenIDs[session.SessionID] = struct{}{}
			sessionIDs = append(sessionIDs, session.SessionID)
		}
		sort.Strings(sessionIDs)
		sort.Strings(sessionPaths)
		snap.SessionIDs = sessionIDs
		snap.SessionPaths = sessionPaths
		snap.MappedSessions = len(sessionIDs)
		snap.MappedSessionEvidence = buildProcessSessionEvidence(sessionKeys, sessionSnapshotsByID)
		snap.MatchMethods = processMatchMethods(snap.MappedSessionEvidence)
		for _, evidence := range snap.MappedSessionEvidence {
			facts := metricFactsForProcessSessionEvidence(evidence)
			if facts.RecentMovement {
				snap.MappedActiveSessions++
			}
			switch facts.Role {
			case "main":
				snap.MainSessions++
			case "subagent":
				snap.SubagentSessions++
			default:
				snap.UnknownRoleSessions++
			}
		}
		if snap.MappedSessions > len(snap.MappedSessionEvidence) {
			snap.UnknownRoleSessions += snap.MappedSessions - len(snap.MappedSessionEvidence)
		}
		snap.EvidenceSummary = processEvidenceSummary(snap)
		out = append(out, snap)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].MappedSessions != out[j].MappedSessions {
			return out[i].MappedSessions > out[j].MappedSessions
		}
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].PID < out[j].PID
	})
	return out
}

func buildProcessSessionEvidence(sessionKeys map[string]struct{}, sessionsByID map[string]snapshot.LiveSessionSnapshot) []snapshot.ProcessSessionEvidence {
	out := []snapshot.ProcessSessionEvidence{}
	for key := range sessionKeys {
		session, ok := sessionsByID[key]
		if !ok || session.SessionID == "" {
			continue
		}
		facts := metricFactsForSessionSnapshot(session)
		out = append(out, snapshot.ProcessSessionEvidence{
			Tool:                session.Tool,
			SessionID:           session.SessionID,
			Project:             session.Project,
			Role:                facts.Role,
			ActiveBurst:         facts.RecentMovement,
			Freshness:           session.Freshness,
			MappingMethod:       session.MappingMethod,
			Confidence:          session.Confidence,
			RoleConfidence:      session.RoleConfidence,
			LastEventAgeSeconds: session.LastEventAgeSeconds,
			Provenance:          append([]string(nil), session.Provenance...),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ActiveBurst != out[j].ActiveBurst {
			return out[i].ActiveBurst
		}
		if roleRank(out[i].Role) != roleRank(out[j].Role) {
			return roleRank(out[i].Role) < roleRank(out[j].Role)
		}
		if out[i].Project != out[j].Project {
			return out[i].Project < out[j].Project
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out
}

func attachProcessResourcesToSessions(sessions []snapshot.LiveSessionSnapshot, processes []snapshot.LiveProcessSnapshot) []snapshot.LiveSessionSnapshot {
	if len(sessions) == 0 || len(processes) == 0 {
		return sessions
	}
	out := append([]snapshot.LiveSessionSnapshot(nil), sessions...)
	index := map[string]int{}
	for i, session := range out {
		if session.SessionID == "" {
			continue
		}
		index[liveSessionKeyForID(session.Tool, session.SessionID)] = i
	}
	for _, process := range processes {
		attached := map[int]struct{}{}
		for _, evidence := range process.MappedSessionEvidence {
			if evidence.SessionID == "" {
				continue
			}
			key := liveSessionKeyForID(evidence.Tool, evidence.SessionID)
			i, ok := index[key]
			if !ok {
				key = liveSessionKeyForID(process.Tool, evidence.SessionID)
				i, ok = index[key]
			}
			if !ok {
				continue
			}
			attached[i] = struct{}{}
		}
		// Per-session attribution keeps the full process CPU/memory on every
		// attached session ("resources of processes attached to this session").
		// SharedProcessCount discloses when that attribution overlaps other
		// sessions so aggregates and UIs can avoid double counting.
		for i := range attached {
			out[i].ProcessCPUPercent += process.CPUPercent
			out[i].ProcessMemoryBytes += process.MemoryBytes
			if len(attached) > 1 {
				out[i].SharedProcessCount++
			}
		}
	}
	return out
}

func normalizedRole(role string) string {
	switch strings.TrimSpace(role) {
	case "main", "subagent":
		return role
	default:
		return "unknown"
	}
}

func processMatchMethods(evidence []snapshot.ProcessSessionEvidence) []string {
	seen := map[string]struct{}{}
	out := []string{}
	for _, item := range evidence {
		method := strings.TrimSpace(item.MappingMethod)
		if method == "" {
			continue
		}
		if _, ok := seen[method]; ok {
			continue
		}
		seen[method] = struct{}{}
		out = append(out, method)
	}
	sort.Strings(out)
	return out
}

func processEvidenceSummary(process snapshot.LiveProcessSnapshot) string {
	if process.MappedSessions == 0 {
		return "unmapped process"
	}
	return fmt.Sprintf("direct %d / subagent %d / unknown %d / active %d", process.MainSessions, process.SubagentSessions, process.UnknownRoleSessions, process.MappedActiveSessions)
}

func processDisplayName(process snapshot.LiveProcess) string {
	if identity := strings.TrimSpace(process.DisplayName); identity != "" {
		return identity
	}
	fields := strings.Fields(strings.TrimSpace(process.Command))
	if len(fields) == 0 {
		return process.Tool
	}
	first := cleanCommandBase(fields[0])
	if first == "" {
		return process.Tool
	}
	if isGenericRuntimeExecutable(first) {
		for _, field := range fields[1:] {
			if strings.HasPrefix(field, "-") {
				continue
			}
			base := cleanCommandBase(field)
			if base != "" && !isGenericRuntimeExecutable(base) {
				return base
			}
		}
	}
	return first
}

func cleanCommandBase(value string) string {
	token := strings.Trim(value, "\"'")
	if token == "" {
		return ""
	}
	base := filepath.Base(token)
	base = strings.TrimSuffix(base, ".js")
	base = strings.TrimSuffix(base, ".mjs")
	base = strings.TrimSuffix(base, ".cjs")
	base = strings.TrimSuffix(base, ".ts")
	return strings.TrimSpace(base)
}

func isGenericRuntimeExecutable(name string) bool {
	switch strings.ToLower(name) {
	case "node", "bun", "deno", "python", "python3", "ruby", "go", "bash", "zsh", "sh", "electron":
		return true
	default:
		return false
	}
}

func roleRank(role string) int {
	switch normalizedRole(role) {
	case "main":
		return 0
	case "subagent":
		return 1
	default:
		return 2
	}
}

// Each summary counts unique sessions per role across all processes it owns.
type processSessionSet struct {
	direct, sub, unknown, active map[string]struct{}
}

func newProcessSessionSet() processSessionSet {
	return processSessionSet{
		direct: map[string]struct{}{}, sub: map[string]struct{}{},
		unknown: map[string]struct{}{}, active: map[string]struct{}{},
	}
}

func (set *processSessionSet) add(process snapshot.LiveProcessSnapshot) {
	for _, evidence := range process.MappedSessionEvidence {
		facts := metricFactsForProcessSessionEvidence(evidence)
		if !facts.KnownSession {
			continue
		}
		if facts.RecentMovement {
			set.active[evidence.SessionID] = struct{}{}
		}
		switch facts.Role {
		case "main":
			set.direct[evidence.SessionID] = struct{}{}
		case "subagent":
			set.sub[evidence.SessionID] = struct{}{}
		default:
			set.unknown[evidence.SessionID] = struct{}{}
		}
	}
	for _, sessionID := range process.SessionIDs {
		if sessionID != "" && !slices.ContainsFunc(process.MappedSessionEvidence, func(e snapshot.ProcessSessionEvidence) bool {
			return e.SessionID == sessionID
		}) {
			set.unknown[sessionID] = struct{}{}
		}
	}
}

func buildRuntimeProcessSummary(processes []snapshot.LiveProcessSnapshot) []snapshot.ProcessRuntimeSummary {
	type accumulator struct {
		item     snapshot.ProcessRuntimeSummary
		sessions processSessionSet
	}
	items := map[string]*accumulator{}
	for _, process := range processes {
		key := strings.TrimSpace(process.Tool)
		if key == "" {
			key = "unknown"
		}
		acc := items[key]
		if acc == nil {
			acc = &accumulator{
				item: snapshot.ProcessRuntimeSummary{
					Key:         key,
					Tool:        key,
					DisplayName: key,
				},
				sessions: newProcessSessionSet(),
			}
			items[key] = acc
		}
		acc.item.PIDCount++
		acc.item.CPUPercent += process.CPUPercent
		acc.item.MemoryBytes += process.MemoryBytes
		if process.MappedSessions > 0 {
			acc.item.MappedProcesses++
		} else {
			acc.item.UnmappedProcesses++
		}
		acc.sessions.add(process)
	}
	out := make([]snapshot.ProcessRuntimeSummary, 0, len(items))
	for _, acc := range items {
		acc.item.DirectSessions = len(acc.sessions.direct)
		acc.item.SubagentSessions = len(acc.sessions.sub)
		acc.item.UnknownRoleSessions = len(acc.sessions.unknown)
		acc.item.ActiveSessions = len(acc.sessions.active)
		out = append(out, acc.item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PIDCount != out[j].PIDCount {
			return out[i].PIDCount > out[j].PIDCount
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func buildHostAppProcessSummary(processes []snapshot.LiveProcessSnapshot) []snapshot.HostAppProcessSummary {
	type accumulator struct {
		item     snapshot.HostAppProcessSummary
		sessions processSessionSet
	}
	items := map[string]*accumulator{}
	for _, process := range processes {
		if process.HostApp == nil || strings.TrimSpace(process.HostApp.Name) == "" {
			continue
		}
		key := process.HostApp.Name
		if process.HostApp.PID > 0 {
			key = fmt.Sprintf("%s:%d", process.HostApp.Name, process.HostApp.PID)
		}
		acc := items[key]
		if acc == nil {
			acc = &accumulator{
				item: snapshot.HostAppProcessSummary{
					Key:  key,
					Name: process.HostApp.Name,
					PID:  process.HostApp.PID,
				},
				sessions: newProcessSessionSet(),
			}
			items[key] = acc
		}
		acc.item.PIDCount++
		acc.item.CPUPercent += process.CPUPercent
		acc.item.MemoryBytes += process.MemoryBytes
		if process.MappedSessions > 0 {
			acc.item.MappedProcesses++
		} else {
			acc.item.UnmappedProcesses++
		}
		acc.sessions.add(process)
	}
	out := make([]snapshot.HostAppProcessSummary, 0, len(items))
	for _, acc := range items {
		acc.item.DirectSessions = len(acc.sessions.direct)
		acc.item.SubagentSessions = len(acc.sessions.sub)
		acc.item.UnknownRoleSessions = len(acc.sessions.unknown)
		acc.item.ActiveSessions = len(acc.sessions.active)
		out = append(out, acc.item)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PIDCount != out[j].PIDCount {
			return out[i].PIDCount > out[j].PIDCount
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func cloneHostApp(app *snapshot.HostApp) *snapshot.HostApp {
	if app == nil {
		return nil
	}
	out := *app
	return &out
}

func sortedHostApps(apps map[int]snapshot.HostApp) []snapshot.HostApp {
	out := make([]snapshot.HostApp, 0, len(apps))
	for _, app := range apps {
		if app.PID <= 0 || strings.TrimSpace(app.Name) == "" {
			continue
		}
		app.Name = strings.TrimSpace(app.Name)
		app.BundlePath = strings.TrimSpace(app.BundlePath)
		out = append(out, app)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].PID < out[j].PID
		}
		return out[i].Name < out[j].Name
	})
	return out
}
