package main

import (
	"agentload/internal/snapshot"
	"agentload/internal/trajectory"
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type agentProcessIdentity interface {
	MatchesCommand(command processCommand) bool
	DisplayIdentity(command processCommand) string
	TranscriptFileForPath(path string) (snapshot.TranscriptFile, bool)
	RootFromTranscriptPath(path string) string
	TranscriptForSessionID(roots []string, sessionID string) (snapshot.TranscriptFile, bool)
	RootsFromCommand(command processCommand) []string
}

type agentTranscriptParser interface {
	Parse(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error)
	ParseTail(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error)
	ParseAppend(ctx context.Context, file snapshot.TranscriptFile, base *snapshot.SessionTrace, offset int64) (*snapshot.SessionTrace, error)
	CanAppend(file snapshot.TranscriptFile) bool
}

type agentOutputUsageDecoder interface {
	DecodeUsage(line []byte) (liveTokenRateObservation, bool)
}

type agentCapabilities struct {
	Process    agentProcessIdentity
	Discovery  transcriptDiscoveryCapability
	Transcript agentTranscriptParser
	Usage      agentOutputUsageDecoder
	Trajectory trajectory.Decoder
}

type codingAgentAdapter struct {
	ID           string
	Roots        []string
	Capabilities agentCapabilities
	// Evidence names the on-disk shapes this adapter reads, one entry per
	// distinct layout. It exists because a capability slot says "this adapter
	// parses something" without saying what, and a second evidence root under
	// an existing agent is otherwise invisible from outside the parser.
	//
	// ponytail: declared beside the predicates rather than derived from them --
	// the relative-path matchers are predicates, not an enumerable list. The
	// ceiling is that this can drift from the predicate; the capability matrix
	// test pins the rendered result, so drift shows up as a failing doc diff
	// rather than a silent one.
	Evidence []string
	// MovementEvidence names what recent movement rests on when the transcript
	// does not timestamp every record. Setting it makes that signal family
	// partial instead of claiming per-event timestamps, and partial evidence
	// can show that a session moved, never that it stopped: its idle sessions
	// are not reported as waiting for review.
	MovementEvidence []string
	// Note qualifies the row in the generated capability matrix: why a slot is
	// absent, or which trap a present one carries. Held here so the published
	// matrix has a single owner in code.
	Note string
}

// codingAgentRegistry is the code-owned composition root for coding-agent
// capabilities. Capability slots stay nil until their behavior has moved here;
// this prevents an agent name from implying evidence support.
type codingAgentRegistry struct {
	mu       sync.RWMutex
	adapters []codingAgentAdapter
	byID     map[string]int
}

// snapshotConfig applies registry-owned roots to the public snapshot shape.
// Keeping this projection beside the adapter registry prevents every caller
// that builds a snapshot from growing another vendor switch.
func (r *codingAgentRegistry) snapshotConfig(base snapshot.SnapshotConfig, observedRoots map[string][]string) snapshot.SnapshotConfig {
	if r == nil {
		return base
	}
	roots := r.roots()
	for agentID, agentRoots := range observedRoots {
		if len(agentRoots) > 0 {
			roots[agentID] = mergeStringSets(nil, agentRoots)
		}
	}
	base.ClaudeRoots = append([]string(nil), roots["claude"]...)
	base.CodexRoots = append([]string(nil), roots["codex"]...)
	base.TraeRoots = append([]string(nil), roots["trae"]...)
	base.GrokRoots = append([]string(nil), roots["grok"]...)
	base.GeminiRoots = append([]string(nil), roots["gemini"]...)
	base.OpenCodeRoots = append([]string(nil), roots["opencode"]...)
	base.CursorRoots = append([]string(nil), roots["cursor"]...)
	base.HermesRoots = append([]string(nil), roots["hermes"]...)
	base.OpenClawRoots = append([]string(nil), roots["openclaw"]...)
	base.PiRoots = append([]string(nil), roots["pi"]...)
	return base
}

func newCodingAgentRegistry(adapters ...codingAgentAdapter) *codingAgentRegistry {
	registry := &codingAgentRegistry{byID: make(map[string]int, len(adapters))}
	for _, adapter := range adapters {
		adapter.ID = strings.TrimSpace(strings.ToLower(adapter.ID))
		if adapter.ID == "" {
			panic("coding agent adapter ID is required")
		}
		if _, exists := registry.byID[adapter.ID]; exists {
			panic(fmt.Sprintf("duplicate coding agent adapter %q", adapter.ID))
		}
		adapter.Roots = mergeStringSets(nil, adapter.Roots)
		registry.byID[adapter.ID] = len(registry.adapters)
		registry.adapters = append(registry.adapters, adapter)
	}
	return registry
}

func defaultCodingAgentRegistry(cfg Config) *codingAgentRegistry {
	return newCodingAgentRegistry(
		codingAgentAdapter{
			ID:       "claude",
			Roots:    cfg.ClaudeRoots,
			Evidence: []string{"projects/**/*.jsonl"},
			Capabilities: agentCapabilities{
				Process:    newClaudeProcessIdentity(),
				Discovery:  claudeTranscriptDiscovery{},
				Transcript: newClaudeTranscriptParser(),
				Usage:      newClaudeOutputUsageDecoder(),
				Trajectory: trajectory.ClaudeDecoder{},
			},
		},
		codingAgentAdapter{
			ID:       "codex",
			Roots:    cfg.CodexRoots,
			Evidence: []string{"sessions/YYYY/MM/DD/rollout-*.jsonl"},
			Capabilities: agentCapabilities{
				Process:    newCodexProcessIdentity(),
				Discovery:  codexTranscriptDiscovery{},
				Transcript: newCodexTranscriptParser(),
				Usage:      newCodexOutputUsageDecoder(),
				Trajectory: trajectory.CodexDecoder{},
			},
		},
		codingAgentAdapter{
			ID:       "trae",
			Roots:    cfg.TraeRoots,
			Evidence: []string{"sessions/**/*.jsonl"},
			Capabilities: agentCapabilities{
				Process:    newTraeProcessIdentity(),
				Discovery:  traeTranscriptDiscovery{},
				Transcript: newTraeTranscriptParser(),
				Usage:      newTraeOutputUsageDecoder(),
				Trajectory: trajectory.TraeDecoder{},
			},
		},
		codingAgentAdapter{
			ID:       "grok",
			Roots:    cfg.GrokRoots,
			Evidence: []string{"sessions/<cwd>/<session>/updates.jsonl"},
			Note:     "usage is per-turn, not cumulative, and is repeated under usage.modelUsage.<model>",
			Capabilities: agentCapabilities{
				Process:    newGrokProcessIdentity(),
				Discovery:  grokTranscriptDiscovery{},
				Transcript: newGrokTranscriptParser(),
				Usage:      newGrokOutputUsageDecoder(),
				Trajectory: trajectory.GrokDecoder{},
			},
		},
		codingAgentAdapter{
			ID:    "gemini",
			Roots: cfg.GeminiRoots,
			Evidence: []string{
				"tmp/**/chats/session-*.json(l)",
				"antigravity-cli/brain/<session>/.system_generated/logs/transcript.jsonl",
			},
			Note: "the antigravity root carries created_at but no token field of any kind, so it contributes session spans only",
			Capabilities: agentCapabilities{
				Process:    newGeminiProcessIdentity(),
				Discovery:  extraTranscriptDiscovery{kind: "gemini"},
				Transcript: extraTranscriptParser{kind: "gemini"},
				Usage:      extraOutputUsageDecoder{kind: "gemini"},
			},
		},
		codingAgentAdapter{
			ID:       "opencode",
			Roots:    cfg.OpenCodeRoots,
			Evidence: []string{"storage/message/**", "storage/*.db"},
			Note:     "usage is database-backed and not decoded",
			Capabilities: agentCapabilities{
				Process:    newOpenCodeProcessIdentity(),
				Discovery:  extraTranscriptDiscovery{kind: "opencode"},
				Transcript: extraTranscriptParser{kind: "opencode"},
			},
		},
		codingAgentAdapter{
			ID:    "cursor",
			Roots: cfg.CursorRoots,
			Evidence: []string{
				"projects/<workspace>/agent-transcripts/<conversation>/<conversation>.jsonl",
				"projects/<workspace>/agent-transcripts/<conversation>/subagents/<id>.jsonl",
			},
			MovementEvidence: []string{"user-turn timestamps (minute precision)", "transcript file modification time"},
			Note:             "records carry no token, model or per-step time field, so throughput and step durations are unavailable; transcripts are written in batches, so recent movement can lag and idle sessions are not flagged for review; the Cursor app process stays host-app evidence",
			Capabilities: agentCapabilities{
				Discovery:  cursorTranscriptDiscovery{},
				Transcript: newCursorTranscriptParser(),
				Trajectory: trajectory.CursorDecoder{},
			},
		},
		codingAgentAdapter{
			ID:       "hermes",
			Roots:    cfg.HermesRoots,
			Evidence: []string{"state.db (read-only)"},
			Note:     "usage is database-backed and not decoded",
			Capabilities: agentCapabilities{
				Process:    newHermesProcessIdentity(),
				Discovery:  extraTranscriptDiscovery{kind: "hermes"},
				Transcript: extraTranscriptParser{kind: "hermes"},
			},
		},
		codingAgentAdapter{
			ID:       "openclaw",
			Roots:    cfg.OpenClawRoots,
			Evidence: []string{"agents/*/sessions/*.jsonl"},
			Capabilities: agentCapabilities{
				Process:    newOpenClawProcessIdentity(),
				Discovery:  extraTranscriptDiscovery{kind: "openclaw"},
				Transcript: extraTranscriptParser{kind: "openclaw"},
				Usage:      extraOutputUsageDecoder{kind: "openclaw"},
			},
		},
		codingAgentAdapter{
			ID:       "pi",
			Roots:    cfg.PiRoots,
			Evidence: []string{"agent/sessions/**.jsonl", "agent/session-artifacts/**.jsonl"},
			Capabilities: agentCapabilities{
				Process:    newPiProcessIdentity(),
				Discovery:  extraTranscriptDiscovery{kind: "pi"},
				Transcript: extraTranscriptParser{kind: "pi"},
				Usage:      extraOutputUsageDecoder{kind: "pi"},
			},
		},
	)
}

func (r *codingAgentRegistry) mergeRoots(extra map[string][]string) {
	if r == nil || len(extra) == 0 {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, roots := range extra {
		id = strings.TrimSpace(strings.ToLower(id))
		index, ok := r.byID[id]
		if !ok {
			continue
		}
		r.adapters[index].Roots = mergeStringSets(r.adapters[index].Roots, roots)
	}
}

func (r *codingAgentRegistry) roots() map[string][]string {
	out := map[string][]string{}
	if r == nil {
		return out
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		if len(adapter.Roots) == 0 {
			continue
		}
		out[adapter.ID] = append([]string(nil), adapter.Roots...)
	}
	return out
}

func (r *codingAgentRegistry) hasDiscovery(id string) bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(id))]
	return ok && r.adapters[index].Capabilities.Discovery != nil
}

func (r *codingAgentRegistry) hasTranscript(id string) bool {
	_, ok := r.transcriptParser(id)
	return ok
}

func (r *codingAgentRegistry) transcriptAgentIDs() []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.adapters))
	for _, adapter := range r.adapters {
		if adapter.Capabilities.Transcript != nil {
			ids = append(ids, adapter.ID)
		}
	}
	sort.Strings(ids)
	return ids
}

func (r *codingAgentRegistry) transcriptParser(id string) (agentTranscriptParser, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(id))]
	if !ok || r.adapters[index].Capabilities.Transcript == nil {
		return nil, false
	}
	return r.adapters[index].Capabilities.Transcript, true
}

func (r *codingAgentRegistry) usageDecoder(id string) (agentOutputUsageDecoder, bool) {
	if r == nil {
		return nil, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(id))]
	if !ok || r.adapters[index].Capabilities.Usage == nil {
		return nil, false
	}
	return r.adapters[index].Capabilities.Usage, true
}

func (r *codingAgentRegistry) partialMovement(id string) bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[id]
	return ok && len(r.adapters[index].MovementEvidence) > 0
}

func (r *codingAgentRegistry) hasUsageRoots() bool {
	if r == nil {
		return false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		if adapter.Capabilities.Usage != nil && len(adapter.Roots) > 0 {
			return true
		}
	}
	return false
}

func (r *codingAgentRegistry) transcriptFileForEvidencePath(path string) (snapshot.TranscriptFile, bool) {
	if r == nil {
		return snapshot.TranscriptFile{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		if adapter.Capabilities.Discovery == nil || adapter.Capabilities.Transcript == nil {
			continue
		}
		if file, ok := adapter.Capabilities.Discovery.Classify(adapter.ID, adapter.Roots, path); ok {
			return file, true
		}
	}
	return snapshot.TranscriptFile{}, false
}

func (r *codingAgentRegistry) detectProcess(command string) (string, string) {
	if r == nil {
		return "", ""
	}
	view := newProcessCommand(command)
	if view.Raw == "" || view.Excluded {
		return "", ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		process := adapter.Capabilities.Process
		if process == nil || !process.MatchesCommand(view) {
			continue
		}
		return adapter.ID, process.DisplayIdentity(view)
	}
	return "", ""
}

func (r *codingAgentRegistry) transcriptFileForPath(path string) (snapshot.TranscriptFile, bool) {
	if r == nil {
		return snapshot.TranscriptFile{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, adapter := range r.adapters {
		process := adapter.Capabilities.Process
		if process == nil {
			continue
		}
		if file, ok := process.TranscriptFileForPath(path); ok {
			return file, true
		}
	}
	return snapshot.TranscriptFile{}, false
}

func (r *codingAgentRegistry) rootsFromCommand(agentID, command string) []string {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(agentID))]
	if !ok || r.adapters[index].Capabilities.Process == nil {
		return nil
	}
	return r.adapters[index].Capabilities.Process.RootsFromCommand(newProcessCommand(command))
}

// transcriptForSessionID resolves a session id read from a process command line
// back to the transcript on disk, so a live session whose file predates the
// foreground scan window still reaches the priority list. lsof cannot supply
// this: claude closes its transcript between appends and grok holds
// events.jsonl rather than the updates.jsonl this app parses.
func (r *codingAgentRegistry) transcriptForSessionID(agentID, sessionID string) (snapshot.TranscriptFile, bool) {
	if r == nil {
		return snapshot.TranscriptFile{}, false
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(agentID))]
	if !ok || r.adapters[index].Capabilities.Process == nil || len(r.adapters[index].Roots) == 0 {
		return snapshot.TranscriptFile{}, false
	}
	return r.adapters[index].Capabilities.Process.TranscriptForSessionID(r.adapters[index].Roots, strings.TrimSpace(sessionID))
}

func (r *codingAgentRegistry) rootFromTranscriptFile(file snapshot.TranscriptFile) string {
	if r == nil {
		return ""
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	index, ok := r.byID[strings.TrimSpace(strings.ToLower(file.Tool))]
	if !ok || r.adapters[index].Capabilities.Process == nil {
		return ""
	}
	return r.adapters[index].Capabilities.Process.RootFromTranscriptPath(file.Path)
}

func (r *codingAgentRegistry) discoverTranscripts(ctx context.Context, cutoff time.Time) transcriptDiscoveryResult {
	result := transcriptDiscoveryResult{}
	if r == nil {
		return result
	}
	r.mu.RLock()
	adapters := append([]codingAgentAdapter(nil), r.adapters...)
	for index := range adapters {
		adapters[index].Roots = append([]string(nil), adapters[index].Roots...)
	}
	r.mu.RUnlock()
	for _, adapter := range adapters {
		if adapter.Capabilities.Discovery == nil {
			continue
		}
		discovered := adapter.Capabilities.Discovery.Discover(ctx, adapter.ID, uniquePhysicalEvidenceRoots(adapter.Roots), cutoff)
		result.merge(discovered)
	}
	return result
}

func uniquePhysicalEvidenceRoots(roots []string) []string {
	seen := make(map[string]struct{}, len(roots))
	unique := make([]string, 0, len(roots))
	for _, root := range roots {
		root = filepath.Clean(strings.TrimSpace(root))
		physical := canonicalEvidencePath(root)
		if root == "" || root == "." || physical == "" || physical == "." {
			continue
		}
		if _, exists := seen[physical]; exists {
			continue
		}
		seen[physical] = struct{}{}
		unique = append(unique, root)
	}
	return unique
}

func registryRootsCacheKey(roots map[string][]string) string {
	ids := make([]string, 0, len(roots))
	for id := range roots {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, id+":"+strings.Join(roots[id], "|"))
	}
	return strings.Join(parts, "\n")
}
