package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

func processClaudeTraceLine(trace *snapshot.SessionTrace, line []byte) {
	ts := parseTimestampString(jsonStringField(line, "timestamp"))
	if ts.IsZero() {
		return
	}
	captureTokenUsage(trace, line)
	if sid := firstNonEmptyString(
		jsonStringField(line, "sessionId"),
		jsonStringField(line, "session_id"),
	); sid != "" {
		if jsonTrueField(line, "isSidechain") {
			// Claude stamps the PARENT's sessionId on every sidechain line, so
			// adopting it here collapses every subagent transcript of a session
			// into the parent's row — a session running ten subagents reported
			// one. The file name is this thread's only identity; the borrowed id
			// is the parent link.
			trace.ParentThreadID = sid
			trace.ThreadSource = "subagent"
			trace.RoleHintSource = firstNonEmptyString(trace.RoleHintSource, "claude_sidechain")
			trace.IndependentlyRun = false
		} else {
			trace.SessionID = sid
		}
	}
	if project := firstNonEmptyString(
		jsonStringField(line, "project"),
		jsonNestedStringField(line, "message", "project"),
	); project != "" {
		setTraceProjectName(trace, project, "transcript_project")
	}
	if cwd := firstNonEmptyString(
		jsonStringField(line, "cwd"),
		jsonNestedStringField(line, "message", "cwd"),
	); cwd != "" {
		setTraceProjectPath(trace, cwd, "transcript_cwd")
	}
	if isClaudeActiveType(jsonStringField(line, "type")) {
		trace.EventTimes = append(trace.EventTimes, ts)
	}
}

// Codex and Trae share a timestamped rollout payload format.
func processRolloutTraceLine(trace *snapshot.SessionTrace, line []byte) {
	ts := parseTimestampString(jsonStringField(line, "timestamp"))
	if ts.IsZero() {
		return
	}
	captureTokenUsage(trace, line)
	captureTraceRoleMetadata(trace, line)
	if sid := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "id"),
		jsonNestedStringField(line, "payload", "session_id"),
		jsonNestedStringField(line, "payload", "sessionId"),
		jsonStringField(line, "session_id"),
		jsonStringField(line, "sessionId"),
	); sid != "" {
		trace.SessionID = sid
	}
	if project := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "project"),
		jsonStringField(line, "project"),
	); project != "" {
		setTraceProjectName(trace, project, "transcript_project")
	}
	if cwd := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "cwd"),
		jsonStringField(line, "cwd"),
	); cwd != "" {
		setTraceProjectPath(trace, cwd, "transcript_cwd")
	}
	trace.EventTimes = append(trace.EventTimes, ts)
}

func parseCodexLaneTrace(ctx context.Context, eventsPath string) (*snapshot.SessionTrace, error) {
	trace := &snapshot.SessionTrace{
		Tool:           "codex",
		Path:           eventsPath,
		SessionID:      filepath.Base(filepath.Dir(eventsPath)),
		ThreadSource:   "subagent",
		RoleHintSource: "codexl_lane_path",
	}

	// Sidecar read failures degrade the trace instead of voiding it; they are
	// returned alongside the trace so the scan can disclose them.
	sidecarErrs := []error{}
	if err := forEachJSONLLine(ctx, eventsPath, func(line []byte) bool {
		if threadID := firstNonEmptyString(
			jsonStringField(line, "thread_id"),
			jsonStringField(line, "session_id"),
			jsonStringField(line, "sessionId"),
		); threadID != "" && trace.SessionID == filepath.Base(filepath.Dir(eventsPath)) {
			trace.SessionID = threadID
		}
		captureTokenUsage(trace, line)
		return true
	}); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		sidecarErrs = append(sidecarErrs, fmt.Errorf("lane events: %w", err))
	}

	requestObj, err := readJSONFileMap(filepath.Join(filepath.Dir(eventsPath), "request.json"))
	if err != nil && !os.IsNotExist(err) {
		sidecarErrs = append(sidecarErrs, fmt.Errorf("lane request.json: %w", err))
	}
	runObj, err := readJSONFileMap(filepath.Join(filepath.Dir(eventsPath), "run.json"))
	if err != nil && !os.IsNotExist(err) {
		sidecarErrs = append(sidecarErrs, fmt.Errorf("lane run.json: %w", err))
	}
	requestedAt := firstNonZeroTime(
		parseTimestampString(nestedString(requestObj, "request", "requested_at")),
		parseTimestampString(nestedString(requestObj, "invocation", "requested_at")),
		parseTimestampString(stringValue(requestObj["requested_at"])),
		parseTimestampString(stringValue(runObj["requested_at"])),
	)
	startedAt := parseTimestampString(stringValue(runObj["started_at"]))
	completedAt := parseTimestampString(stringValue(runObj["completed_at"]))
	if project := firstNonEmptyString(
		nestedString(requestObj, "request", "contract", "project"),
		nestedString(requestObj, "contract", "project"),
		nestedString(requestObj, "request", "project"),
		stringValue(requestObj["project"]),
		nestedString(runObj, "contract", "project"),
		stringValue(runObj["project"]),
	); project != "" {
		setTraceProjectName(trace, project, "transcript_project")
	}
	if cwd := firstNonEmptyString(
		nestedString(requestObj, "request", "contract", "cwd"),
		nestedString(requestObj, "contract", "cwd"),
		nestedString(requestObj, "request", "cwd"),
		nestedString(runObj, "contract", "cwd"),
		stringValue(runObj["cwd"]),
	); cwd != "" {
		setTraceProjectPath(trace, cwd, "transcript_cwd")
	}
	if trustedTraceProjectName(trace.Project) == "" {
		if root := configRootFromPath(eventsPath, ".codex"); root != "" {
			setTraceProjectPath(trace, filepath.Dir(root), "config_root_parent")
		}
	}

	if runID := stringValue(runObj["run_id"]); runID != "" && trace.SessionID == filepath.Base(filepath.Dir(eventsPath)) {
		trace.SessionID = runID
	}
	if requestedAt.IsZero() {
		if info, err := os.Stat(eventsPath); err == nil {
			requestedAt = info.ModTime()
		}
	}
	lastEvent := firstNonZeroTime(completedAt, startedAt)
	if info, err := os.Stat(eventsPath); err == nil {
		lastEvent = firstNonZeroTime(info.ModTime(), lastEvent)
	}
	trace.EventTimes = appendNonZeroTimes(trace.EventTimes, requestedAt, startedAt, completedAt, lastEvent)
	finalizeTrace(trace)
	if len(trace.EventTimes) == 0 {
		return nil, errors.Join(sidecarErrs...)
	}
	return trace, errors.Join(sidecarErrs...)
}

// newGrokTrace seeds the identity grok encodes into the transcript path: the
// session directory is the id, and its parent is the percent-encoded working
// directory. Both are known before a single line is read.
func newGrokTrace(path string) *snapshot.SessionTrace {
	trace := &snapshot.SessionTrace{
		Tool:             "grok",
		Path:             path,
		SessionID:        grokTranscriptSessionID(path),
		IndependentlyRun: true,
	}
	if workdir := grokWorkdirFromTranscriptPath(path); workdir != "" {
		setTraceProjectPath(trace, workdir, "transcript_path")
	}
	return trace
}

// processGrokTraceLine reads one ACP session-update record. The timestamp is an
// unquoted epoch-second number rather than the RFC3339 string every other
// vendor writes, and the session id lives under params.
func processGrokTraceLine(trace *snapshot.SessionTrace, line []byte) {
	ts := jsonEpochSecondsField(line, "timestamp")
	if ts.IsZero() {
		return
	}
	captureTokenUsage(trace, line)
	captureGrokModelUsage(trace, line)
	if sid := jsonNestedStringField(line, "params", "sessionId"); sid != "" {
		trace.SessionID = sid
	}
	trace.EventTimes = append(trace.EventTimes, ts)
}

// Grok repeats the turn counters under usage.modelUsage.<model>. The outer
// usage object remains the source of the aggregate total; this breakdown is
// retained for attribution but is never added to the aggregate a second time.
func captureGrokModelUsage(trace *snapshot.SessionTrace, line []byte) {
	if trace == nil || !bytes.Contains(line, []byte(`"modelUsage"`)) {
		return
	}
	var envelope struct {
		Params struct {
			Update struct {
				Usage struct {
					ModelUsage map[string]json.RawMessage `json:"modelUsage"`
				} `json:"usage"`
			} `json:"update"`
		} `json:"params"`
	}
	if err := json.Unmarshal(line, &envelope); err != nil {
		return
	}
	for model, raw := range envelope.Params.Update.Usage.ModelUsage {
		var decoded interface{}
		if err := json.Unmarshal(raw, &decoded); err != nil {
			continue
		}
		usage := tokenUsageFromJSONValue(decoded)
		if !usage.Empty() {
			trace.AddModelUsage(model, usage)
		}
	}
}

func captureTraceRoleMetadata(trace *snapshot.SessionTrace, line []byte) {
	if trace == nil || len(line) == 0 {
		return
	}
	if source := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "thread_source"),
		jsonStringField(line, "thread_source"),
	); source != "" {
		trace.ThreadSource = normalizeSessionRoleSource(source)
		trace.RoleHintSource = firstNonEmptyString(trace.RoleHintSource, "thread_source")
		if trace.ThreadSource == "subagent" {
			trace.IndependentlyRun = false
		}
	}
	if parent := firstNonEmptyString(
		jsonNestedStringField(line, "thread_spawn", "parent_thread_id"),
		jsonNestedStringField(line, "subagent", "parent_thread_id"),
		jsonNestedStringField(line, "payload", "parent_thread_id"),
		jsonStringField(line, "parent_thread_id"),
	); parent != "" {
		trace.ParentThreadID = parent
		trace.RoleHintSource = firstNonEmptyString(trace.RoleHintSource, "parent_thread_id")
		trace.IndependentlyRun = false
	}
	if strings.Contains(string(line), "thread_spawn") {
		if parent := jsonStringField(line, "parent_thread_id"); parent != "" {
			trace.ParentThreadID = parent
			trace.RoleHintSource = firstNonEmptyString(trace.RoleHintSource, "thread_spawn")
			trace.IndependentlyRun = false
		}
	}
	if nickname := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "agent_nickname"),
		jsonStringField(line, "agent_nickname"),
	); nickname != "" {
		trace.AgentNickname = nickname
	}
	if role := firstNonEmptyString(
		jsonNestedStringField(line, "payload", "agent_role"),
		jsonStringField(line, "agent_role"),
	); role != "" {
		trace.AgentRole = role
	}
}

func normalizeSessionRoleSource(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	switch raw {
	case "user", "human", "main":
		return "user"
	case "subagent", "agent", "derived":
		return "subagent"
	default:
		return raw
	}
}

func setTraceProjectName(trace *snapshot.SessionTrace, project, source string) {
	project = trustedTraceProjectName(project)
	if trace == nil || project == "" {
		return
	}
	if trustedTraceProjectName(trace.Project) != "" && projectAttributionSourceRank(source) < projectAttributionSourceRank(trace.ProjectSource) {
		return
	}
	trace.Project = project
	trace.ProjectSource = source
}

// localPathFromFileURL turns a file:// cwd into the plain path the rest of
// attribution expects. Codex emits tool-payload cwds as file:// URLs, and the
// whole-line cwd scan picks those up alongside the plain session_meta one. Left
// as-is, the scheme makes every os.Stat in the repo-boundary walk miss, so a
// git worktree never rolls up to its main repo and the worktree directory name
// becomes a project of its own. Anything that is not a file URL is returned
// untouched — relative fixtures and percent-encoded vendor paths must keep
// flowing through unchanged.
func localPathFromFileURL(path string) string {
	trimmed := strings.TrimSpace(path)
	if !strings.HasPrefix(strings.ToLower(trimmed), "file:") {
		return path
	}
	parsed, err := url.Parse(trimmed)
	// A file URL names a local path only with an empty or localhost host;
	// file://server/share is a remote UNC path this process cannot resolve.
	if err != nil || parsed.Path == "" || (parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost")) {
		return path
	}
	return parsed.Path
}

func setTraceProjectPath(trace *snapshot.SessionTrace, path, source string) {
	path = localPathFromFileURL(path)
	repoRoot, worktree, branch := resolveRepoBoundary(path)
	// An agent that mktemp'd a sandbox mid-session (audit checkout, extracted
	// archive) and cd'd into it reports that scratch path as another cwd. Both
	// cwds arrive at the same rank, so the scratch one wins by recency and
	// renames the project after the temp directory. It may still name a project
	// when nothing else does; it must not displace one already attributed.
	// A repo living under /tmp resolves normally and is unaffected.
	scratchOverwrite := repoRoot == "" && isGenericTemporaryPath(path) &&
		trace != nil && trustedTraceProjectName(trace.Project) != ""
	if !scratchOverwrite {
		if project := trustedPathProjectName(path); project != "" {
			setTraceProjectName(trace, project, source)
		}
	}
	if trace != nil {
		if worktree != "" {
			if trace.Worktree == "" {
				trace.Worktree = worktree
			}
			if trace.Branch == "" && branch != "" {
				trace.Branch = branch
			}
		} else if _, wt := resolvePathWorktree(path); wt != "" {
			if trace.Worktree == "" {
				trace.Worktree = wt
			}
		}
	}
}

func isClaudeActiveType(kind string) bool {
	kind = strings.TrimSpace(strings.ToLower(kind))
	switch kind {
	case "", "queue-operation", "last-prompt":
		return false
	default:
		return true
	}
}

func finalizeTrace(trace *snapshot.SessionTrace) {
	if trace == nil {
		return
	}
	trace.EnsureModelUsage()
	if len(trace.EventTimes) == 0 {
		return
	}
	sort.Slice(trace.EventTimes, func(i, j int) bool {
		return trace.EventTimes[i].Before(trace.EventTimes[j])
	})
	trace.EventTimes = dedupeTimes(trace.EventTimes)
	trace.FirstEvent = trace.EventTimes[0]
	trace.LastEvent = trace.EventTimes[len(trace.EventTimes)-1]
}

func nonEmptyTrace(trace *snapshot.SessionTrace) *snapshot.SessionTrace {
	if trace == nil || len(trace.EventTimes) == 0 {
		return nil
	}
	return trace
}

func dedupeTimes(times []time.Time) []time.Time {
	if len(times) < 2 {
		return times
	}
	out := make([]time.Time, 0, len(times))
	for _, ts := range times {
		if len(out) > 0 && out[len(out)-1].Equal(ts) {
			continue
		}
		out = append(out, ts)
	}
	return out
}

func extractClaudeProjectFromPath(path string) string {
	parts := strings.Split(filepath.Clean(path), string(filepath.Separator))
	for i := 0; i < len(parts)-2; i++ {
		if parts[i] == ".claude" && i+2 < len(parts) && parts[i+1] == "projects" {
			encoded := parts[i+2]
			// A worktree's encoded directory carries the main repo, then the
			// worktree suffix. The project is the part before that suffix, so a
			// worktree rolls up to the project body rather than becoming its own.
			for _, marker := range []string{"--worktrees-", "--claude-worktrees-", "-worktrees-"} {
				if idx := strings.Index(encoded, marker); idx != -1 {
					encoded = encoded[:idx]
					break
				}
			}
			chunks := strings.FieldsFunc(encoded, func(r rune) bool { return r == '-' })
			if len(chunks) == 0 {
				return "unknown"
			}
			return chunks[len(chunks)-1]
		}
	}
	return "unknown"
}
