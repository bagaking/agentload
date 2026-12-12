package main

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"agentload/internal/snapshot"
)

var codexRolloutSessionPattern = regexp.MustCompile(`^rollout-\d{4}-\d{2}-\d{2}T\d{2}-\d{2}-\d{2}-(.+)$`)

type traceLines = func(context.Context, string, func([]byte) bool) error

type builtinTranscriptParser struct {
	read      func(ctx context.Context, path string, lines traceLines) (*snapshot.SessionTrace, error)
	append    func(context.Context, snapshot.TranscriptFile, *snapshot.SessionTrace, int64) (*snapshot.SessionTrace, error)
	canAppend func(snapshot.TranscriptFile) bool
}

func (p builtinTranscriptParser) Parse(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error) {
	return p.read(ctx, file.Path, forEachJSONLLine)
}

func (p builtinTranscriptParser) ParseTail(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error) {
	return p.read(ctx, file.Path, forEachRecentJSONLTailLine)
}

func (p builtinTranscriptParser) ParseAppend(ctx context.Context, file snapshot.TranscriptFile, base *snapshot.SessionTrace, offset int64) (*snapshot.SessionTrace, error) {
	return p.append(ctx, file, base, offset)
}

func (p builtinTranscriptParser) CanAppend(file snapshot.TranscriptFile) bool {
	return p.canAppend(file)
}

// A JSONL adapter supplies only the path-derived identity and record decoder.
// Full, tail and incremental reads share the same finalization and error rules.
func newJSONLTranscriptParser(tool string, seed func(string) *snapshot.SessionTrace, decode func(*snapshot.SessionTrace, []byte)) builtinTranscriptParser {
	read := func(ctx context.Context, trace *snapshot.SessionTrace, lines traceLines) (*snapshot.SessionTrace, error) {
		if err := lines(ctx, trace.Path, func(line []byte) bool {
			decode(trace, line)
			return true
		}); err != nil {
			return nil, err
		}
		finalizeTrace(trace)
		return nonEmptyTrace(trace), nil
	}
	return builtinTranscriptParser{
		read: func(ctx context.Context, path string, lines traceLines) (*snapshot.SessionTrace, error) {
			return read(ctx, seed(path), lines)
		},
		append: func(ctx context.Context, file snapshot.TranscriptFile, base *snapshot.SessionTrace, offset int64) (*snapshot.SessionTrace, error) {
			if err := validateTranscriptAppend(base, offset); err != nil {
				return nil, err
			}
			trace := cloneSessionTrace(base)
			trace.Tool, trace.Path = tool, file.Path
			return read(ctx, trace, func(ctx context.Context, path string, visit func([]byte) bool) error {
				return forEachJSONLLineFromOffset(ctx, path, offset, visit)
			})
		},
		canAppend: func(snapshot.TranscriptFile) bool { return true },
	}
}

func newClaudeTranscriptParser() agentTranscriptParser {
	return newJSONLTranscriptParser("claude", func(path string) *snapshot.SessionTrace {
		trace := &snapshot.SessionTrace{Tool: "claude", Path: path, SessionID: genericTranscriptSessionID(path), IndependentlyRun: true}
		setTraceProjectName(trace, extractClaudeProjectFromPath(path), "transcript_path")
		return trace
	}, processClaudeTraceLine)
}

func newCodexTranscriptParser() agentTranscriptParser {
	parser := newJSONLTranscriptParser("codex", func(path string) *snapshot.SessionTrace {
		return &snapshot.SessionTrace{Tool: "codex", Path: path, SessionID: codexTranscriptSessionID(path), IndependentlyRun: true}
	}, processRolloutTraceLine)
	// CodexL lane sidecars can change independently of events.jsonl.
	readRollout := parser.read
	parser.read = func(ctx context.Context, path string, lines traceLines) (*snapshot.SessionTrace, error) {
		if isCodexLaneTranscript(path) {
			return parseCodexLaneTrace(ctx, path)
		}
		return readRollout(ctx, path, lines)
	}
	parser.canAppend = func(file snapshot.TranscriptFile) bool { return !isCodexLaneTranscript(file.Path) }
	return parser
}

func newTraeTranscriptParser() agentTranscriptParser {
	return newJSONLTranscriptParser("trae", func(path string) *snapshot.SessionTrace {
		return &snapshot.SessionTrace{Tool: "trae", Path: path, SessionID: genericTranscriptSessionID(path), IndependentlyRun: true}
	}, processRolloutTraceLine)
}

func newGrokTranscriptParser() agentTranscriptParser {
	return newJSONLTranscriptParser("grok", newGrokTrace, processGrokTraceLine)
}

func validateTranscriptAppend(base *snapshot.SessionTrace, offset int64) error {
	if base == nil {
		return fmt.Errorf("missing cached trace for append parse")
	}
	if offset < 0 {
		return fmt.Errorf("invalid append offset %d", offset)
	}
	return nil
}

func isCodexLaneTranscript(path string) bool {
	return strings.Contains(filepath.Clean(path), string(filepath.Separator)+".codexl"+string(filepath.Separator))
}

// grokTranscriptFileName is the only grok session file with a timestamp on
// every line; see grokTranscriptDiscovery.
const grokTranscriptFileName = "updates.jsonl"

// grokTranscriptSessionID reads the session from the directory holding
// updates.jsonl. Unlike the other vendors the file stem is a constant, so the
// parent directory is this session's only identity.
func grokTranscriptSessionID(path string) string {
	if filepath.Base(path) != grokTranscriptFileName {
		return genericTranscriptSessionID(path)
	}
	return filepath.Base(filepath.Dir(path))
}

// grokWorkdirFromTranscriptPath recovers the working directory grok encoded
// into the session's grandparent directory name ("%2FUsers%2Ffoo" -> "/Users/foo").
// A name that does not decode is not guessed at — the caller then leaves the
// project unassigned rather than inventing one from a partial path.
func grokWorkdirFromTranscriptPath(path string) string {
	encoded := filepath.Base(filepath.Dir(filepath.Dir(path)))
	decoded, err := url.PathUnescape(encoded)
	if err != nil || !strings.HasPrefix(decoded, "/") {
		return ""
	}
	return filepath.Clean(decoded)
}

func genericTranscriptSessionID(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func codexTranscriptSessionID(path string) string {
	base := genericTranscriptSessionID(path)
	if base == "events" {
		return filepath.Base(filepath.Dir(path))
	}
	if match := codexRolloutSessionPattern.FindStringSubmatch(base); len(match) == 2 {
		return match[1]
	}
	return base
}
