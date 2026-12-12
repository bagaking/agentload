package main

import (
	"agentload/internal/snapshot"
	"agentload/internal/trajectory"
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// cursorTranscriptDiscovery walks <root>/projects/<workspace>/agent-transcripts.
// A conversation is <conversation>/<conversation>.jsonl and each subagent it
// launched is <conversation>/subagents/<id>.jsonl. The workspace directory's
// other stores (terminal snapshots, tool outputs, canvases, MCP state) are
// pruned unread.
type cursorTranscriptDiscovery struct{}

func (cursorTranscriptDiscovery) Discover(ctx context.Context, agentID string, roots []string, cutoff time.Time) transcriptDiscoveryResult {
	result := transcriptDiscoveryResult{}
	for _, root := range roots {
		base := filepath.Join(root, "projects")
		result.merge(walkEvidenceTree(ctx, base, agentID, cutoff,
			func(relative string, _ fs.DirEntry) directoryDecision {
				parts := strings.Split(relative, string(filepath.Separator))
				switch len(parts) {
				case 1, 3:
					return descendDirectory
				case 2:
					if parts[1] == "agent-transcripts" {
						return descendDirectory
					}
				case 4:
					if parts[3] == "subagents" {
						return descendDirectory
					}
				}
				return pruneDirectory
			},
			func(path string, _ fs.DirEntry) bool {
				relative, err := filepath.Rel(base, path)
				return err == nil && isCursorTranscriptRelative(relative)
			},
		))
	}
	return result
}

func (cursorTranscriptDiscovery) Classify(agentID string, roots []string, path string) (snapshot.TranscriptFile, bool) {
	for _, root := range roots {
		base := filepath.Join(root, "projects")
		if relative, ok := relativeEvidencePath(base, path); ok && isCursorTranscriptRelative(relative) {
			return snapshot.TranscriptFile{Tool: agentID, Path: filepath.Clean(filepath.Join(base, relative))}, true
		}
	}
	return snapshot.TranscriptFile{}, false
}

func isCursorTranscriptRelative(relative string) bool {
	parts := strings.Split(relative, string(filepath.Separator))
	if len(parts) < 4 || parts[1] != "agent-transcripts" {
		return false
	}
	switch len(parts) {
	case 4:
		return parts[3] == parts[2]+".jsonl"
	case 5:
		return parts[3] == "subagents" && len(parts[4]) > len(".jsonl") && strings.HasSuffix(parts[4], ".jsonl")
	}
	return false
}

func newCursorTranscriptParser() agentTranscriptParser {
	return builtinTranscriptParser{
		read:      parseCursorTrace,
		append:    parseCursorTraceAppend,
		canAppend: func(snapshot.TranscriptFile) bool { return true },
	}
}

// newCursorTrace seeds what the transcript path records: the file stem is the
// conversation id, and a file under subagents/ belongs to the conversation
// named by the directory above it.
func newCursorTrace(path string) *snapshot.SessionTrace {
	trace := &snapshot.SessionTrace{Tool: "cursor", Path: path, SessionID: genericTranscriptSessionID(path), IndependentlyRun: true}
	if dir := filepath.Dir(path); filepath.Base(dir) == "subagents" {
		trace.ParentThreadID = filepath.Base(filepath.Dir(dir))
		trace.ThreadSource, trace.RoleHintSource, trace.IndependentlyRun = "subagent", "cursor_subagent_path", false
	}
	return trace
}

type cursorTraceScan struct {
	workspaceKey string
	records      int
}

type cursorTraceRecord struct {
	Role    string `json:"role"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

func parseCursorTrace(ctx context.Context, path string, read traceLines) (*snapshot.SessionTrace, error) {
	trace := newCursorTrace(path)
	scan := &cursorTraceScan{workspaceKey: cursorWorkspaceKeyFromTranscript(path)}
	if err := read(ctx, path, func(line []byte) bool {
		processCursorTraceLine(trace, scan, line)
		return true
	}); err != nil {
		return nil, err
	}
	if scan.records == 0 {
		return nil, nil
	}
	return finishCursorTrace(trace, scan)
}

func parseCursorTraceAppend(ctx context.Context, file snapshot.TranscriptFile, base *snapshot.SessionTrace, offset int64) (*snapshot.SessionTrace, error) {
	if err := validateTranscriptAppend(base, offset); err != nil {
		return nil, err
	}
	trace := cloneSessionTrace(base)
	trace.Tool = "cursor"
	trace.Path = file.Path
	scan := &cursorTraceScan{workspaceKey: cursorWorkspaceKeyFromTranscript(file.Path)}
	if err := forEachJSONLLineFromOffset(ctx, file.Path, offset, func(line []byte) bool {
		processCursorTraceLine(trace, scan, line)
		return true
	}); err != nil {
		return nil, err
	}
	return finishCursorTrace(trace, scan)
}

// finishCursorTrace adds the file modification time: assistant records carry
// no time of their own, so the last write is the only record of the latest
// step.
func finishCursorTrace(trace *snapshot.SessionTrace, scan *cursorTraceScan) (*snapshot.SessionTrace, error) {
	info, err := os.Stat(trace.Path)
	if err != nil {
		return nil, err
	}
	if trustedTraceProjectName(trace.Project) == "" {
		if workspace := resolveCursorWorkspace(scan.workspaceKey); workspace != "" {
			setTraceProjectPath(trace, workspace, "transcript_path")
		}
	}
	trace.EventTimes = append(trace.EventTimes, info.ModTime())
	finalizeTrace(trace)
	return nonEmptyTrace(trace), nil
}

// processCursorTraceLine keeps the two facts a record can carry: the time a
// user turn opens with, and, until the workspace is known, absolute paths in
// tool inputs. A path whose ancestor encodes to the workspace directory name
// is that workspace, which settles the name's lossy encoding even after the
// directory is gone.
func processCursorTraceLine(trace *snapshot.SessionTrace, scan *cursorTraceScan, line []byte) {
	role := jsonStringField(line, "role")
	if role == "" && jsonStringField(line, "type") == "" {
		return
	}
	scan.records++
	if role != "user" && (role != "assistant" || trustedTraceProjectName(trace.Project) != "" || !bytes.Contains(line, []byte(`"tool_use"`))) {
		return
	}
	var record cursorTraceRecord
	if json.Unmarshal(line, &record) != nil {
		return
	}
	for _, block := range record.Message.Content {
		if role == "user" {
			if block.Type != "text" {
				continue
			}
			if at, _, ok := trajectory.CursorTurnTimestamp(block.Text); ok {
				trace.EventTimes = append(trace.EventTimes, at)
			}
			return
		}
		if block.Type == "tool_use" {
			if workspace := cursorWorkspaceInInput(block.Input, scan.workspaceKey); workspace != "" {
				setTraceProjectPath(trace, workspace, "transcript_path")
				return
			}
		}
	}
}

// cursorWorkspaceKey is the directory name Cursor files a workspace under: the
// path without its leading slash, with every character other than an ASCII
// letter or digit replaced by '-'.
func cursorWorkspaceKey(path string) string {
	var b strings.Builder
	for _, r := range strings.TrimPrefix(path, "/") {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// cursorWorkspaceKeyFromTranscript names the workspace directory holding a
// transcript. Cursor files windows without a folder under "empty-window", which
// names no workspace.
func cursorWorkspaceKeyFromTranscript(path string) string {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if filepath.Base(dir) == "agent-transcripts" {
			if key := filepath.Base(filepath.Dir(dir)); key != "empty-window" {
				return key
			}
			return ""
		}
	}
	return ""
}

func cursorWorkspaceInInput(raw json.RawMessage, key string) string {
	if key == "" || len(raw) == 0 {
		return ""
	}
	var input any
	if json.Unmarshal(raw, &input) != nil {
		return ""
	}
	var walk func(any) string
	walk = func(value any) string {
		switch v := value.(type) {
		case string:
			if !strings.HasPrefix(v, "/") || len(v) > 4096 || strings.ContainsRune(v, '\n') {
				return ""
			}
			for dir := filepath.Clean(v); dir != "/"; dir = filepath.Dir(dir) {
				if cursorWorkspaceKey(dir) == key {
					return dir
				}
			}
		case map[string]any:
			for _, item := range v {
				if found := walk(item); found != "" {
					return found
				}
			}
		case []any:
			for _, item := range v {
				if found := walk(item); found != "" {
					return found
				}
			}
		}
		return ""
	}
	return walk(input)
}

type cursorWorkspaceResolution struct {
	path string
	at   time.Time
}

var cursorWorkspaceResolutions sync.Map

// resolveCursorWorkspace maps a workspace directory name back to the one
// existing directory that encodes to it. The encoding is lossy, so a name that
// matches no directory, or more than one, stays unresolved rather than
// guessed. Results are reused for a few minutes because every append to a
// transcript in an unresolved workspace would otherwise repeat the walk.
func resolveCursorWorkspace(key string) string {
	if key == "" {
		return ""
	}
	if cached, ok := cursorWorkspaceResolutions.Load(key); ok {
		if resolution := cached.(cursorWorkspaceResolution); time.Since(resolution.at) < 5*time.Minute {
			return resolution.path
		}
	}
	var matches []string
	var walk func(dir, rest string)
	walk = func(dir, rest string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if len(matches) > 1 {
				return
			}
			name := cursorWorkspaceKey(entry.Name())
			if !strings.HasPrefix(rest, name) || len(rest) > len(name) && rest[len(name)] != '-' {
				continue
			}
			path := filepath.Join(dir, entry.Name())
			if info, err := os.Stat(path); err != nil || !info.IsDir() {
				continue
			}
			if len(rest) == len(name) {
				matches = append(matches, path)
			} else {
				walk(path, rest[len(name)+1:])
			}
		}
	}
	walk("/", key)
	resolved := ""
	if len(matches) == 1 {
		resolved = matches[0]
	}
	cursorWorkspaceResolutions.Store(key, cursorWorkspaceResolution{path: resolved, at: time.Now()})
	return resolved
}
