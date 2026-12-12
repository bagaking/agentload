package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestTranscriptScanSkipsUnchangedFileContent(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	firstLine := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"session-1","cwd":"workspace/agentload"}}` + "\n"
	if err := os.WriteFile(path, []byte(firstLine), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
	})
	candidate := snapshot.TranscriptFile{Tool: "codex", Path: path}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat transcript: %v", err)
	}

	var reads atomic.Int32
	var tailReads atomic.Int32
	installTranscriptParserProbe(t, observer, "codex", &reads, &tailReads, nil, nil)

	first := observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if reads.Load() != 1 {
		t.Fatalf("expected first scan to parse once, got %d", reads.Load())
	}
	if first.ParsedFiles != 1 {
		t.Fatalf("expected first scan to parse one file, got %+v", first)
	}

	secondLine := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"session-2","cwd":"workspace/agentload"}}` + "\n"
	if len(secondLine) != len(firstLine) {
		t.Fatalf("test fixture lines should keep equal size")
	}
	if err := os.WriteFile(path, []byte(secondLine), 0o644); err != nil {
		t.Fatalf("rewrite transcript content: %v", err)
	}
	if rewritten, err := os.Stat(path); err != nil {
		t.Fatalf("stat rewritten transcript: %v", err)
	} else if rewritten.Size() != info.Size() {
		t.Fatalf("expected rewritten transcript size %d, got %d", info.Size(), rewritten.Size())
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatalf("restore transcript mtime: %v", err)
	}

	second := observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if reads.Load() != 1 {
		t.Fatalf("expected unchanged mtime/size scan to reuse cached parse without rereading content, got %d parses", reads.Load())
	}
	if tailReads.Load() != 0 {
		t.Fatalf("expected unchanged mtime/size scan to avoid tail parsing, got %d tail parses", tailReads.Load())
	}
	if second.ParsedFiles != 1 {
		t.Fatalf("expected second scan to reuse parsed trace, got %+v", second)
	}
}

func TestTranscriptScanUsesAppendParserForAppendOnlyGrowth(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	firstLine := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"session-1","cwd":"workspace/agentload"}}` + "\n"
	if err := os.WriteFile(path, []byte(firstLine), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
	})
	candidate := snapshot.TranscriptFile{Tool: "codex", Path: path}

	var fullReads atomic.Int32
	var appendReads atomic.Int32
	var appendOffset atomic.Int64
	installTranscriptParserProbe(t, observer, "codex", &fullReads, nil, &appendReads, appendOffset.Store)

	first := observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if fullReads.Load() != 1 || appendReads.Load() != 0 {
		t.Fatalf("expected first scan to use one full parse and no append parse, got full=%d append=%d", fullReads.Load(), appendReads.Load())
	}
	if first.ParsedFiles != 1 {
		t.Fatalf("expected first scan to parse one file, got %+v", first)
	}

	secondLine := `{"timestamp":"2026-06-28T12:05:00Z","type":"response_item"}` + "\n"
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatalf("open transcript append: %v", err)
	}
	if _, err := f.WriteString(secondLine); err != nil {
		_ = f.Close()
		t.Fatalf("append transcript: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close transcript: %v", err)
	}

	second := observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if fullReads.Load() != 1 || appendReads.Load() != 1 {
		t.Fatalf("expected second scan to append parse only, got full=%d append=%d", fullReads.Load(), appendReads.Load())
	}
	if appendOffset.Load() != int64(len(firstLine)) {
		t.Fatalf("expected append offset %d, got %d", len(firstLine), appendOffset.Load())
	}
	trace := second.Traces[path]
	if trace == nil {
		t.Fatalf("expected appended trace in second scan, got %+v", second)
	}
	if trace.SessionID != "session-1" {
		t.Fatalf("expected append parse to preserve base session id, got %q", trace.SessionID)
	}
	if trace.Project != "agentload" {
		t.Fatalf("expected append parse to preserve base project, got %q", trace.Project)
	}
	if len(trace.EventTimes) != 2 {
		t.Fatalf("expected base and appended event times, got %d", len(trace.EventTimes))
	}
	if got := trace.LastEvent.Format(time.RFC3339); got != "2026-06-28T12:05:00Z" {
		t.Fatalf("expected last event from appended line, got %s", got)
	}
}

func TestTranscriptScanFallsBackWhenCachedFileEndedWithoutNewline(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "session.jsonl")
	firstLine := `{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"session-1","cwd":"workspace/agentload"}}`
	if err := os.WriteFile(path, []byte(firstLine), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
	})
	candidate := snapshot.TranscriptFile{Tool: "codex", Path: path}

	var fullReads atomic.Int32
	var appendReads atomic.Int32
	installTranscriptParserProbe(t, observer, "codex", &fullReads, nil, &appendReads, nil)

	observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if fullReads.Load() != 1 || appendReads.Load() != 0 {
		t.Fatalf("expected first scan to use full parse only, got full=%d append=%d", fullReads.Load(), appendReads.Load())
	}

	if err := os.WriteFile(path, []byte(firstLine+"\n"+`{"timestamp":"2026-06-28T12:05:00Z"}`+"\n"), 0o644); err != nil {
		t.Fatalf("rewrite grown transcript: %v", err)
	}
	observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if fullReads.Load() != 2 || appendReads.Load() != 0 {
		t.Fatalf("expected second scan to fall back to full parse, got full=%d append=%d", fullReads.Load(), appendReads.Load())
	}
}

func TestTranscriptScanKeepsCodexLLaneFilesOnFullParse(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, ".codex", ".codexl", "asagent", "lane-1", "events.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir lane events: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"thread_id":"lane-1"}`+"\n"), 0o644); err != nil {
		t.Fatalf("write lane events: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
	})
	candidate := snapshot.TranscriptFile{Tool: "codex", Path: path}

	var fullReads atomic.Int32
	var appendReads atomic.Int32
	installTranscriptParserProbe(t, observer, "codex", &fullReads, nil, &appendReads, nil)

	observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if err := os.WriteFile(path, []byte(`{"thread_id":"lane-1"}`+"\n"+`{"event":"still-running"}`+"\n"), 0o644); err != nil {
		t.Fatalf("grow lane events: %v", err)
	}
	observer.scanTranscripts([]snapshot.TranscriptFile{candidate}, time.Time{}, 90*time.Second, 15*time.Second)
	if fullReads.Load() != 2 || appendReads.Load() != 0 {
		t.Fatalf("expected codexL lane events to stay on full parse, got full=%d append=%d", fullReads.Load(), appendReads.Load())
	}
}

func TestTranscriptScanPromotesTailCacheToFullRead(t *testing.T) {
	// Put an event outside both the head and the tail without any metadata
	// that would qualify it for the selective metadata pass.
	padding := `{"text":"` + strings.Repeat("x", 540*1024) + `"}` + "\n"
	middle := `{"timestamp":"2026-06-28T11:30:00Z"}` + "\n"
	tail := `{"timestamp":"2026-06-28T12:00:00Z"}` + "\n"
	for _, tc := range []struct{ name, extra string }{
		{"unchanged", ""},
		{"grown", `{"timestamp":"2026-06-28T12:05:00Z"}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "sessions", "2026", "06", "28", "promoted.jsonl")
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			body := padding + middle + padding + tail
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			observer := newObserver(Config{CodexRoots: []string{root}})
			var fullReads, tailReads, appendReads atomic.Int32
			installTranscriptParserProbe(t, observer, "codex", &fullReads, &tailReads, &appendReads, nil)
			cutoff := time.Date(2026, 6, 28, 11, 0, 0, 0, time.UTC)
			scan := func(priority []snapshot.TranscriptFile) *snapshot.SessionTrace {
				return observer.scanTranscripts(priority, cutoff, 90*time.Second, 15*time.Second).Traces[path]
			}
			if got := scan(nil); got == nil || len(got.EventTimes) != 1 || tailReads.Load() != 1 {
				t.Fatalf("initial tail scan: %+v", got)
			}
			want := 2
			if tc.extra != "" {
				if err := os.WriteFile(path, []byte(body+tc.extra), 0o600); err != nil {
					t.Fatal(err)
				}
				want++
			}
			priority := []snapshot.TranscriptFile{{Tool: "codex", Path: path}}
			for range 2 {
				got := scan(priority)
				if got == nil || len(got.EventTimes) != want || !got.EventTimes[0].Equal(cutoff.Add(30*time.Minute)) {
					t.Fatalf("promoted trace lost middle event: %+v", got)
				}
			}
			if fullReads.Load() != 1 || appendReads.Load() != 0 || tailReads.Load() != 1 {
				t.Fatalf("expected one upgrade then a cache hit, full=%d append=%d tail=%d", fullReads.Load(), appendReads.Load(), tailReads.Load())
			}
		})
	}
}

func TestForegroundTranscriptScanDefersOlderNonPriorityFiles(t *testing.T) {
	tmp := t.TempDir()
	codexRoot := filepath.Join(tmp, ".codex")
	sessionsDir := filepath.Join(codexRoot, "sessions", "2026", "06", "28")
	recentPath := filepath.Join(sessionsDir, "recent.jsonl")
	oldPath := filepath.Join(sessionsDir, "old.jsonl")
	priorityPath := filepath.Join(sessionsDir, "priority.jsonl")
	for _, path := range []string{recentPath, oldPath, priorityPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir transcript dir: %v", err)
		}
	}
	if err := os.WriteFile(recentPath, []byte(`{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"recent","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write recent transcript: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte(`{"timestamp":"2026-06-28T09:00:00Z","payload":{"id":"old","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write old transcript: %v", err)
	}
	if err := os.WriteFile(priorityPath, []byte(`{"timestamp":"2026-06-28T09:10:00Z","payload":{"id":"priority","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write priority transcript: %v", err)
	}
	oldTime := time.Date(2026, 6, 28, 9, 30, 0, 0, time.UTC)
	recentTime := time.Date(2026, 6, 28, 12, 10, 0, 0, time.UTC)
	if err := os.Chtimes(oldPath, oldTime, oldTime); err != nil {
		t.Fatalf("set old mtime: %v", err)
	}
	if err := os.Chtimes(priorityPath, oldTime, oldTime); err != nil {
		t.Fatalf("set priority mtime: %v", err)
	}
	if err := os.Chtimes(recentPath, recentTime, recentTime); err != nil {
		t.Fatalf("set recent mtime: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
		CodexRoots:  []string{codexRoot},
	})
	var reads atomic.Int32
	var tailReads atomic.Int32
	installTranscriptParserProbe(t, observer, "codex", &reads, &tailReads, nil, nil)

	data := observer.scanTranscriptsWithOptions(context.Background(), []snapshot.TranscriptFile{{Tool: "codex", Path: priorityPath}}, transcriptScanOptions{
		HistoryCutoff:      time.Date(2026, 6, 27, 12, 0, 0, 0, time.UTC),
		ForegroundCutoff:   time.Date(2026, 6, 28, 11, 0, 0, 0, time.UTC),
		HistoryLookback:    24 * time.Hour,
		ForegroundLookback: time.Hour,
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
	})

	// ScannedFiles counts what this pass actually read, so the deferred file is
	// not in it -- it is in DeferredFiles instead. Three candidates, two read.
	if data.ScannedFiles != 2 {
		t.Fatalf("expected two scanned files, got %+v", data)
	}
	if data.DeferredFiles != 1 {
		t.Fatalf("expected one older non-priority file to be deferred, got %+v", data)
	}
	// The priority file is stale, so it tail-parses like the recent one: being
	// priority exempts it from deferral, not from the cheap read path.
	if reads.Load() != 0 || tailReads.Load() != 2 || data.ParsedFiles != 2 || data.TailParsedFiles != 2 {
		t.Fatalf("expected the stale priority file to tail-parse, full=%d tail=%d data=%+v", reads.Load(), tailReads.Load(), data)
	}
	if data.Traces[oldPath] != nil {
		t.Fatalf("expected old non-priority trace to be absent from foreground data")
	}
	if data.Traces[priorityPath] == nil || data.Traces[recentPath] == nil {
		t.Fatalf("expected priority and recent traces, got %+v", data.Traces)
	}
	if data.ForegroundScanLookbackSeconds != 3600 || data.ConfiguredHistoryLookbackSeconds != 86400 {
		t.Fatalf("expected scan window metadata, got %+v", data)
	}
}

func TestForegroundTranscriptScanCanDeferHistoryWalk(t *testing.T) {
	tmp := t.TempDir()
	codexRoot := filepath.Join(tmp, ".codex")
	sessionsDir := filepath.Join(codexRoot, "sessions", "2026", "06", "28")
	recentPath := filepath.Join(sessionsDir, "recent.jsonl")
	oldPath := filepath.Join(sessionsDir, "old.jsonl")
	priorityPath := filepath.Join(sessionsDir, "priority.jsonl")
	for _, path := range []string{recentPath, oldPath, priorityPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir transcript dir: %v", err)
		}
	}
	if err := os.WriteFile(recentPath, []byte(`{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"recent","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write recent transcript: %v", err)
	}
	if err := os.WriteFile(oldPath, []byte(`{"timestamp":"2026-06-28T09:00:00Z","payload":{"id":"old","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write old transcript: %v", err)
	}
	if err := os.WriteFile(priorityPath, []byte(`{"timestamp":"2026-06-28T09:10:00Z","payload":{"id":"priority","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("write priority transcript: %v", err)
	}
	oldTime := time.Date(2026, 6, 28, 9, 30, 0, 0, time.UTC)
	recentTime := time.Date(2026, 6, 28, 12, 10, 0, 0, time.UTC)
	for _, path := range []string{oldPath, priorityPath} {
		if err := os.Chtimes(path, oldTime, oldTime); err != nil {
			t.Fatalf("set old mtime: %v", err)
		}
	}
	if err := os.Chtimes(recentPath, recentTime, recentTime); err != nil {
		t.Fatalf("set recent mtime: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
		CodexRoots:  []string{codexRoot},
	})
	data := observer.scanTranscriptsWithOptions(context.Background(), []snapshot.TranscriptFile{{Tool: "codex", Path: priorityPath}}, transcriptScanOptions{
		HistoryCutoff:      time.Date(2026, 6, 27, 12, 0, 0, 0, time.UTC),
		ForegroundCutoff:   time.Date(2026, 6, 28, 11, 0, 0, 0, time.UTC),
		HistoryLookback:    24 * time.Hour,
		ForegroundLookback: time.Hour,
		DeferHistoryWalk:   true,
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
	})

	if data.ScannedFiles != 2 {
		t.Fatalf("expected only recent and priority candidates when history walk is deferred, got %+v", data)
	}
	// The old file is a real gap in this snapshot and is counted as one. The
	// priority file is also older than the cutoff but is still scanned, so it is
	// not counted -- reporting it would overstate the gap the same way reporting
	// zero understated it.
	if data.DeferredFiles != 1 || !data.HistoricalScanDeferred {
		t.Fatalf("expected the skipped file to be counted as deferred, got %+v", data)
	}
	if data.Traces[oldPath] != nil || data.Traces[priorityPath] == nil || data.Traces[recentPath] == nil {
		t.Fatalf("expected priority and recent traces only, got %+v", data.Traces)
	}
}

func TestForegroundTranscriptScanDefersFreshMTimeWhenTailIsOlder(t *testing.T) {
	tmp := t.TempDir()
	codexRoot := filepath.Join(tmp, ".codex")
	path := filepath.Join(codexRoot, "sessions", "2026", "06", "28", "old-tail.jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir transcript dir: %v", err)
	}
	body := `{"timestamp":"2026-06-28T09:00:00Z","payload":{"id":"old-tail","cwd":"workspace/agentload"}}` + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	freshMTime := time.Date(2026, 6, 28, 12, 10, 0, 0, time.UTC)
	if err := os.Chtimes(path, freshMTime, freshMTime); err != nil {
		t.Fatalf("set transcript mtime: %v", err)
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
		CodexRoots:  []string{codexRoot},
	})
	var reads atomic.Int32
	installTranscriptParserProbe(t, observer, "codex", &reads, nil, nil, nil)

	data := observer.scanTranscriptsWithOptions(context.Background(), nil, transcriptScanOptions{
		HistoryCutoff:      time.Date(2026, 6, 27, 12, 0, 0, 0, time.UTC),
		ForegroundCutoff:   time.Date(2026, 6, 28, 11, 0, 0, 0, time.UTC),
		HistoryLookback:    24 * time.Hour,
		ForegroundLookback: time.Hour,
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
	})

	// The single candidate is deferred, so nothing was scanned this pass.
	if data.ScannedFiles != 0 || data.DeferredFiles != 1 {
		t.Fatalf("expected fresh-mtime old-tail candidate to be deferred, got %+v", data)
	}
	if reads.Load() != 0 || data.ParsedFiles != 0 {
		t.Fatalf("expected deferred candidate not to parse, reads=%d data=%+v", reads.Load(), data)
	}
}

type transcriptParserProbe struct {
	base        agentTranscriptParser
	fullReads   *atomic.Int32
	tailReads   *atomic.Int32
	appendReads *atomic.Int32
	checkOffset func(int64)
}

func (p transcriptParserProbe) Parse(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error) {
	if p.fullReads != nil {
		p.fullReads.Add(1)
	}
	return p.base.Parse(ctx, file)
}

func (p transcriptParserProbe) ParseTail(ctx context.Context, file snapshot.TranscriptFile) (*snapshot.SessionTrace, error) {
	if p.tailReads != nil {
		p.tailReads.Add(1)
	}
	return p.base.ParseTail(ctx, file)
}

func (p transcriptParserProbe) ParseAppend(ctx context.Context, file snapshot.TranscriptFile, base *snapshot.SessionTrace, offset int64) (*snapshot.SessionTrace, error) {
	if p.appendReads != nil {
		p.appendReads.Add(1)
	}
	if p.checkOffset != nil {
		p.checkOffset(offset)
	}
	return p.base.ParseAppend(ctx, file, base, offset)
}

func (p transcriptParserProbe) CanAppend(file snapshot.TranscriptFile) bool {
	return p.base.CanAppend(file)
}

func installTranscriptParserProbe(t *testing.T, observer *Observer, agentID string, fullReads, tailReads, appendReads *atomic.Int32, checkOffset func(int64)) {
	t.Helper()
	observer.adapters.mu.Lock()
	defer observer.adapters.mu.Unlock()
	index, ok := observer.adapters.byID[agentID]
	if !ok {
		t.Fatalf("missing adapter %s", agentID)
	}
	base := observer.adapters.adapters[index].Capabilities.Transcript
	if base == nil {
		t.Fatalf("missing transcript parser for %s", agentID)
	}
	observer.adapters.adapters[index].Capabilities.Transcript = transcriptParserProbe{
		base:        base,
		fullReads:   fullReads,
		tailReads:   tailReads,
		appendReads: appendReads,
		checkOffset: checkOffset,
	}
}

// Once the index holds a file, ageing past the foreground cutoff must be
// counted, not silently dropped. The live app reported "1 deferred" while 13
// live sessions were missing, because files excluded at collection time never
// reached the counter -- the app was under-reporting its own coverage gap.
func TestDeferredCountIncludesIndexedFilesAgedOut(t *testing.T) {
	tmp := t.TempDir()
	codexRoot := filepath.Join(tmp, ".codex")
	sessionsDir := filepath.Join(codexRoot, "sessions", "2026", "06", "28")
	recentPath := filepath.Join(sessionsDir, "recent.jsonl")
	agedPath := filepath.Join(sessionsDir, "aged.jsonl")
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatalf("mkdir transcript dir: %v", err)
	}
	for _, path := range []string{recentPath, agedPath} {
		if err := os.WriteFile(path, []byte(`{"timestamp":"2026-06-28T12:00:00Z","payload":{"id":"x","cwd":"workspace/agentload"}}`+"\n"), 0o644); err != nil {
			t.Fatalf("write transcript: %v", err)
		}
	}
	recentTime := time.Date(2026, 6, 28, 12, 10, 0, 0, time.UTC)
	for _, path := range []string{recentPath, agedPath} {
		if err := os.Chtimes(path, recentTime, recentTime); err != nil {
			t.Fatalf("set mtime: %v", err)
		}
	}

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
		CodexRoots:  []string{codexRoot},
	})
	opts := transcriptScanOptions{
		HistoryCutoff:      time.Date(2026, 6, 27, 12, 0, 0, 0, time.UTC),
		ForegroundCutoff:   time.Date(2026, 6, 28, 11, 0, 0, 0, time.UTC),
		HistoryLookback:    24 * time.Hour,
		ForegroundLookback: time.Hour,
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
	}
	// First scan indexes both files while they are inside the foreground window.
	if data := observer.scanTranscriptsWithOptions(context.Background(), nil, opts); data.ScannedFiles != 2 {
		t.Fatalf("expected both files indexed on the first scan, got %+v", data)
	}

	// The aged file now falls outside the foreground window, exactly as a live
	// session's transcript does once the agent goes quiet. Re-indexing is forced
	// so the index observes the new mtime the way the watcher does in the app.
	agedTime := time.Date(2026, 6, 28, 9, 30, 0, 0, time.UTC)
	if err := os.Chtimes(agedPath, agedTime, agedTime); err != nil {
		t.Fatalf("age the transcript: %v", err)
	}
	observer.evidenceIndex.markGap("test forced re-index")
	opts.DeferHistoryWalk = true
	data := observer.scanTranscriptsWithOptions(context.Background(), nil, opts)
	if data.DeferredFiles != 1 {
		t.Fatalf("expected the aged-out file to be counted as deferred, got %+v", data)
	}
	if data.Traces[agedPath] != nil {
		t.Fatalf("expected the aged-out file to stay unparsed, got %+v", data.Traces)
	}
}
