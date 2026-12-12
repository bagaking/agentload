package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

func rootsFromLiveProcesses(processes []snapshot.LiveProcess, adapters *codingAgentRegistry) (map[string][]string, []snapshot.TranscriptFile) {
	rootSets := map[string]map[string]struct{}{}
	prioritySet := map[string]snapshot.TranscriptFile{}
	addRoot := func(tool, root string) {
		root = strings.TrimSpace(root)
		if root == "" || !adapters.hasDiscovery(tool) {
			return
		}
		if rootSets[tool] == nil {
			rootSets[tool] = map[string]struct{}{}
		}
		rootSets[tool][root] = struct{}{}
	}
	for _, process := range processes {
		for _, file := range process.SessionFiles {
			prioritySet[file.Tool+"\x00"+file.Path] = file
			addRoot(file.Tool, adapters.rootFromTranscriptFile(file))
		}
		// lsof reports no transcript for most live agents, so the session id on
		// the command line is the only link left between the process and its
		// file. Resolving it here keeps a running session in the foreground scan
		// after it has gone quiet for longer than the foreground window.
		for _, hint := range extractSessionHints(process.Command) {
			file, ok := adapters.transcriptForSessionID(process.Tool, hint)
			if !ok {
				continue
			}
			prioritySet[file.Tool+"\x00"+file.Path] = file
			addRoot(file.Tool, adapters.rootFromTranscriptFile(file))
		}
		for _, root := range adapters.rootsFromCommand(process.Tool, process.Command) {
			addRoot(process.Tool, root)
		}
	}
	roots := map[string][]string{}
	for tool, set := range rootSets {
		for root := range set {
			roots[tool] = append(roots[tool], root)
		}
		sort.Strings(roots[tool])
	}
	priority := make([]snapshot.TranscriptFile, 0, len(prioritySet))
	for _, file := range prioritySet {
		priority = append(priority, file)
	}
	sort.Slice(priority, func(i, j int) bool {
		if priority[i].Tool == priority[j].Tool {
			return priority[i].Path < priority[j].Path
		}
		return priority[i].Tool < priority[j].Tool
	})
	return roots, priority
}

type normalizedProcessSession struct {
	Key       string
	Tool      string
	SessionID string
	Path      string
	Trace     *snapshot.SessionTrace
	Mapping   snapshot.LiveSessionMapping
}

func buildTracesByID(data *snapshot.TranscriptData) map[string]*snapshot.SessionTrace {
	out := map[string]*snapshot.SessionTrace{}
	if data == nil {
		return out
	}
	for _, trace := range data.Traces {
		if trace == nil || strings.TrimSpace(trace.SessionID) == "" {
			continue
		}
		key := liveSessionKeyForID(trace.Tool, trace.SessionID)
		if _, ok := out[key]; !ok {
			out[key] = trace
		}
	}
	return out
}

func normalizeProcessSessionMappings(process snapshot.LiveProcess, data *snapshot.TranscriptData, tracesByID map[string]*snapshot.SessionTrace) ([]normalizedProcessSession, []string) {
	traces := map[string]*snapshot.SessionTrace{}
	if data != nil && data.Traces != nil {
		traces = data.Traces
	}
	hints := uniqueSortedStrings(process.SessionHints)
	hintSet := map[string]struct{}{}
	for _, hint := range hints {
		hintSet[hint] = struct{}{}
	}

	candidates := map[string]*normalizedProcessSession{}
	parsedSessionKeys := map[string]struct{}{}
	notes := []string{}
	addCandidate := func(key, tool, sessionID, path string, trace *snapshot.SessionTrace, mapping snapshot.LiveSessionMapping) {
		candidate := candidates[key]
		if candidate == nil {
			candidate = &normalizedProcessSession{
				Key:       key,
				Tool:      tool,
				SessionID: sessionID,
				Path:      path,
				Trace:     trace,
				Mapping:   mapping,
			}
			if candidate.Path == "" && trace != nil && trace.Path != "" {
				candidate.Path = trace.Path
			}
			candidates[key] = candidate
			return
		}
		if candidate.Tool == "" {
			candidate.Tool = tool
		}
		if candidate.SessionID == "" {
			candidate.SessionID = sessionID
		}
		if candidate.Path == "" {
			switch {
			case path != "":
				candidate.Path = path
			case trace != nil && trace.Path != "":
				candidate.Path = trace.Path
			}
		}
		if candidate.Trace == nil {
			candidate.Trace = trace
		}
		mergeLiveSessionMapping(&candidate.Mapping, mapping)
	}

	// Parsed transcript ids are the strongest evidence for a PID. Collect them
	// first so weaker per-file hints/fallbacks never manufacture sibling sessions.
	for _, file := range process.SessionFiles {
		trace := traces[file.Path]
		if trace == nil {
			continue
		}
		sessionID := strings.TrimSpace(trace.SessionID)
		if sessionID == "" {
			continue
		}
		parsedSessionKeys[liveSessionKeyForID(file.Tool, sessionID)] = struct{}{}
	}

	for _, file := range process.SessionFiles {
		trace := traces[file.Path]
		fallback := strings.TrimSpace(file.SessionIDHint)
		mapping := snapshot.LiveSessionMapping{TranscriptPath: true}
		sessionID := ""
		key := liveSessionKeyForPath(file)
		switch {
		case trace != nil && strings.TrimSpace(trace.SessionID) != "":
			sessionID = strings.TrimSpace(trace.SessionID)
			key = liveSessionKeyForID(file.Tool, sessionID)
			mapping.ParsedTranscriptID = true
		case len(parsedSessionKeys) > 0:
			if fallback == "" {
				continue
			}
			key = liveSessionKeyForID(file.Tool, fallback)
			if _, ok := parsedSessionKeys[key]; !ok {
				continue
			}
			sessionID = fallback
			mapping.FallbackSessionID = true
		case len(hints) == 1:
			sessionID = hints[0]
			key = liveSessionKeyForID(file.Tool, sessionID)
			mapping.CommandHint = true
			if fallback != "" {
				if fallback == sessionID {
					mapping.FallbackSessionID = true
				} else {
					notes = append(notes, fmt.Sprintf("PID %d %s ignored weaker filename-derived fallback session id %q from %s in favor of command hint %q.", process.PID, process.Tool, fallback, file.Path, sessionID))
				}
			}
		case fallback != "":
			sessionID = fallback
			if _, ok := hintSet[fallback]; ok {
				key = liveSessionKeyForID(file.Tool, sessionID)
				mapping.CommandHint = true
			}
			mapping.FallbackSessionID = true
		}
		addCandidate(key, file.Tool, sessionID, file.Path, trace, mapping)
	}

	if len(process.SessionFiles) == 0 {
		for _, hint := range hints {
			key := liveSessionKeyForID(process.Tool, hint)
			trace := tracesByID[key]
			addCandidate(key, process.Tool, hint, "", trace, snapshot.LiveSessionMapping{CommandHint: true})
		}
	} else if len(hints) > 0 {
		parsedIDs := normalizedProcessSessionIDs(candidates, parsedSessionKeys)
		for _, hint := range hints {
			key := liveSessionKeyForID(process.Tool, hint)
			if candidate := candidates[key]; candidate != nil {
				candidate.Mapping.CommandHint = true
				if candidate.Trace == nil {
					candidate.Trace = tracesByID[key]
				}
				continue
			}
			if len(parsedIDs) == 1 {
				notes = append(notes, fmt.Sprintf("PID %d %s ignored weaker command hint %q because parsed transcript session id %q won.", process.PID, process.Tool, hint, parsedIDs[0]))
				continue
			}
			if len(parsedIDs) > 1 {
				notes = append(notes, fmt.Sprintf("PID %d %s ignored weaker command hint %q because parsed transcript session ids %s won.", process.PID, process.Tool, hint, quotedSessionIDs(parsedIDs)))
			}
		}
	}

	out := make([]normalizedProcessSession, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate.Path == "" && candidate.Trace != nil && candidate.Trace.Path != "" {
			candidate.Path = candidate.Trace.Path
		}
		out = append(out, *candidate)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tool == out[j].Tool {
			if out[i].SessionID == out[j].SessionID {
				return out[i].Path < out[j].Path
			}
			return out[i].SessionID < out[j].SessionID
		}
		return out[i].Tool < out[j].Tool
	})
	return out, uniqueSortedStrings(notes)
}

func normalizedProcessSessionIDs(candidates map[string]*normalizedProcessSession, keys map[string]struct{}) []string {
	out := []string{}
	seen := map[string]struct{}{}
	for key := range keys {
		candidate := candidates[key]
		if candidate == nil {
			continue
		}
		sessionID := strings.TrimSpace(candidate.SessionID)
		if sessionID == "" {
			continue
		}
		if _, ok := seen[sessionID]; ok {
			continue
		}
		seen[sessionID] = struct{}{}
		out = append(out, sessionID)
	}
	sort.Strings(out)
	return out
}

func quotedSessionIDs(ids []string) string {
	quoted := make([]string, 0, len(ids))
	for _, id := range ids {
		quoted = append(quoted, strconv.Quote(id))
	}
	return strings.Join(quoted, ", ")
}

func configRootFromPath(path, dirName string) string {
	path = filepath.Clean(path)
	parts := strings.Split(path, string(filepath.Separator))
	prefix := ""
	if strings.HasPrefix(path, string(filepath.Separator)) {
		prefix = string(filepath.Separator)
	}
	for i, part := range parts {
		if part != dirName {
			continue
		}
		root := strings.Join(parts[:i+1], string(filepath.Separator))
		root = prefix + strings.TrimPrefix(root, string(filepath.Separator))
		if info, err := os.Stat(root); err == nil && info.IsDir() {
			return filepath.Clean(root)
		}
	}
	return ""
}

func traeRootFromPath(path string) string {
	path = filepath.Clean(path)
	marker := string(filepath.Separator) + ".trae" + string(filepath.Separator) + "cli" + string(filepath.Separator)
	index := strings.Index(path, marker)
	if index < 0 {
		return ""
	}
	root := path[:index+len(marker)-1]
	if info, err := os.Stat(root); err == nil && info.IsDir() {
		return filepath.Clean(root)
	}
	return ""
}

func buildLiveSessionsAt(processes []snapshot.LiveProcess, data *snapshot.TranscriptData, idleGap time.Duration, now time.Time) ([]snapshot.LiveSession, map[int][]normalizedProcessSession, []string) {
	mappings := make(map[int][]normalizedProcessSession, len(processes))
	tracesByID := buildTracesByID(data)
	sessions := map[string]*snapshot.LiveSession{}
	unassigned := 0
	untraced := 0
	transcriptOnly := 0
	notes := []string{}
	for _, process := range processes {
		processSessions, processNotes := normalizeProcessSessionMappings(process, data, tracesByID)
		mappings[process.PID] = processSessions
		notes = append(notes, processNotes...)
		if len(processSessions) == 0 {
			unassigned++
			continue
		}
		for _, candidate := range processSessions {
			session := sessions[candidate.Key]
			if session == nil {
				session = &snapshot.LiveSession{
					Tool:      candidate.Tool,
					SessionID: candidate.SessionID,
					Path:      candidate.Path,
					Processes: map[int]struct{}{},
					HostApps:  map[int]snapshot.HostApp{},
					Trace:     candidate.Trace,
					Mapping:   candidate.Mapping,
				}
				sessions[candidate.Key] = session
			} else {
				if session.Tool == "" {
					session.Tool = candidate.Tool
				}
				if session.SessionID == "" {
					session.SessionID = candidate.SessionID
				}
				if session.Path == "" {
					session.Path = candidate.Path
				}
				if session.Trace == nil {
					session.Trace = candidate.Trace
				}
				mergeLiveSessionMapping(&session.Mapping, candidate.Mapping)
			}
			if session.Path == "" && session.Trace != nil && session.Trace.Path != "" {
				session.Path = session.Trace.Path
			}
			session.Processes[process.PID] = struct{}{}
			// A session discovered only from a command-line hint has no
			// transcript to read a cwd from, so the process's own working
			// directory is the last project evidence available. It is weaker
			// than transcript evidence, so it never overwrites a cwd already
			// recorded.
			if session.ProcessCwd == "" {
				session.ProcessCwd = strings.TrimSpace(process.Cwd)
			}
			if process.HostApp != nil && process.HostApp.PID > 0 && strings.TrimSpace(process.HostApp.Name) != "" {
				session.HostApps[process.HostApp.PID] = *process.HostApp
			}
		}
	}

	recentCutoff := now.Add(-recentSessionWindow(idleGap))
	if data != nil {
		for _, trace := range data.Traces {
			if trace == nil || trace.LastEvent.IsZero() || trace.LastEvent.Before(recentCutoff) || trace.LastEvent.After(now.Add(idleGap)) {
				continue
			}
			key := liveSessionKeyForTrace(trace)
			if key == "" {
				continue
			}
			if _, exists := sessions[key]; exists {
				continue
			}
			sessionID := strings.TrimSpace(trace.SessionID)
			sessions[key] = &snapshot.LiveSession{
				Tool:      trace.Tool,
				SessionID: sessionID,
				Path:      trace.Path,
				Processes: map[int]struct{}{},
				HostApps:  map[int]snapshot.HostApp{},
				Trace:     trace,
				Mapping: snapshot.LiveSessionMapping{
					TranscriptPath:     true,
					TranscriptActivity: true,
					ParsedTranscriptID: strings.TrimSpace(trace.SessionID) != "",
				},
			}
			transcriptOnly++
		}
	}

	out := make([]snapshot.LiveSession, 0, len(sessions))
	for _, session := range sessions {
		if session.Trace == nil || session.Trace.LastEvent.IsZero() {
			untraced++
		}
		out = append(out, *session)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tool == out[j].Tool {
			if out[i].SessionID == out[j].SessionID {
				return out[i].Path < out[j].Path
			}
			return out[i].SessionID < out[j].SessionID
		}
		return out[i].Tool < out[j].Tool
	})
	if unassigned > 0 {
		notes = append(notes, itoa(unassigned)+" live processes had no session mapping and only contribute to PID concurrency.")
	}
	if untraced > 0 {
		notes = append(notes, itoa(untraced)+" live sessions lack transcript timing, so active burst concurrency is conservative.")
	}
	if transcriptOnly > 0 {
		notes = append(notes, itoa(transcriptOnly)+" recent transcript-backed sessions had no currently mapped process and were included as local activity sessions.")
	}
	return out, mappings, notes
}

func liveSessionKeyForTrace(trace *snapshot.SessionTrace) string {
	if trace == nil {
		return ""
	}
	if key := liveSessionKeyForID(trace.Tool, trace.SessionID); key != "" {
		return key
	}
	if trace.Tool != "" && trace.Path != "" {
		return liveSessionKeyForPath(snapshot.TranscriptFile{Tool: trace.Tool, Path: trace.Path})
	}
	return ""
}

func liveSessionKeyForID(tool, sessionID string) string {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ""
	}
	return tool + "\x00" + sessionID
}

func liveSessionKeyForPath(file snapshot.TranscriptFile) string {
	return file.Tool + "\x00path:" + file.Path
}

func mergeLiveSessionMapping(dst *snapshot.LiveSessionMapping, src snapshot.LiveSessionMapping) {
	dst.TranscriptPath = dst.TranscriptPath || src.TranscriptPath
	dst.TranscriptActivity = dst.TranscriptActivity || src.TranscriptActivity
	dst.ParsedTranscriptID = dst.ParsedTranscriptID || src.ParsedTranscriptID
	dst.CommandHint = dst.CommandHint || src.CommandHint
	dst.FallbackSessionID = dst.FallbackSessionID || src.FallbackSessionID
}
