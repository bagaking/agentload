package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestTranscriptDataCancelledWaiterReturnsPromptly(t *testing.T) {
	observer := newObserver(Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           24 * time.Hour,
		TranscriptCacheTTL: time.Minute,
	})
	key := transcriptCacheKey(observer.adapters.roots(), nil, observer.cfg.IdleGap, observer.cfg.MinInterval, observer.cfg.Lookback)
	// Simulate a scan wedged on a hung volume: the flight never completes.
	observer.inflight[key] = &transcriptScanFlight{done: make(chan struct{})}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	data, cached := observer.transcriptData(ctx, nil, time.Now())
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("cancelled waiter should return promptly, took %s", elapsed)
	}
	if cached {
		t.Fatalf("no cache existed, cached should be false")
	}
	if data == nil {
		t.Fatalf("expected non-nil transcript data")
	}
	found := false
	for _, message := range data.Errors {
		if strings.Contains(message, "transcript scan wait cancelled") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected cancellation disclosure in errors, got %#v", data.Errors)
	}
}

func TestTranscriptDataDoesNotCacheCancelledScan(t *testing.T) {
	tmp := t.TempDir()
	codexRoot := filepath.Join(tmp, ".codex")
	sessionsDir := filepath.Join(codexRoot, "sessions", "2026", "06", "28")
	if err := os.MkdirAll(sessionsDir, 0o755); err != nil {
		t.Fatalf("mkdir sessions: %v", err)
	}
	path := filepath.Join(sessionsDir, "rollout-2026-06-28T11-30-00-abc.jsonl")
	if err := os.WriteFile(path, []byte(`{"timestamp":"2026-06-28T11:30:00Z","session_id":"abc"}`+"\n"), 0o644); err != nil {
		t.Fatalf("write transcript: %v", err)
	}
	observer := newObserver(Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           24 * time.Hour,
		TranscriptCacheTTL: time.Minute,
		CodexRoots:         []string{codexRoot},
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	data, cached := observer.transcriptData(ctx, nil, time.Now())
	if cached {
		t.Fatalf("cancelled scan should not report cached data")
	}
	found := false
	for _, message := range data.Errors {
		if strings.Contains(message, "transcript scan aborted early") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected aborted-scan disclosure in errors, got %#v", data.Errors)
	}
	observer.mu.Lock()
	cachedData := observer.cache.Data
	observer.mu.Unlock()
	if cachedData != nil {
		t.Fatalf("partial cancelled scan must not populate the transcript cache")
	}
}

func TestTranscriptDataHealthyWaiterRetriesIncompleteFlight(t *testing.T) {
	observer := newObserver(Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           24 * time.Hour,
		TranscriptCacheTTL: time.Minute,
	})
	key := transcriptCacheKey(observer.adapters.roots(), nil, observer.cfg.IdleGap, observer.cfg.MinInterval, observer.cfg.Lookback)
	flight := &transcriptScanFlight{
		done: make(chan struct{}),
		data: &snapshot.TranscriptData{
			Traces: map[string]*snapshot.SessionTrace{},
			Errors: []string{"partial owner result"},
		},
	}
	observer.inflight[key] = flight

	result := make(chan *snapshot.TranscriptData, 1)
	go func() {
		data, _ := observer.transcriptData(context.Background(), nil, time.Now())
		result <- data
	}()
	time.Sleep(20 * time.Millisecond)
	observer.mu.Lock()
	delete(observer.inflight, key)
	close(flight.done)
	observer.mu.Unlock()

	select {
	case data := <-result:
		for _, message := range data.Errors {
			if strings.Contains(message, "partial owner result") {
				t.Fatalf("healthy waiter consumed incomplete flight: %+v", data.Errors)
			}
		}
	case <-time.After(2 * time.Second):
		t.Fatal("healthy waiter did not retry incomplete flight")
	}
}

func TestTranscriptDataCacheInvalidatesAfterEvidenceMutation(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	root := filepath.Join(t.TempDir(), ".codex")
	day := filepath.Join(root, "sessions", now.Format("2006"), now.Format("01"), now.Format("02"))
	firstPath := filepath.Join(day, "first.jsonl")
	writeDiscoveryFixture(t, firstPath, now)
	observer := newObserver(Config{
		CodexRoots:         []string{root},
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           time.Hour,
		TranscriptCacheTTL: time.Minute,
	})

	first, firstCached := observer.transcriptData(context.Background(), nil, now)
	if firstCached || first.CoverageIncomplete || first.ScannedFiles != 1 {
		t.Fatalf("initial transcript data = cached=%v data=%+v", firstCached, first)
	}
	second, secondCached := observer.transcriptData(context.Background(), nil, now)
	if !secondCached || second.CoverageIncomplete {
		t.Fatalf("expected a complete cache hit, got cached=%v data=%+v", secondCached, second)
	}

	secondPath := filepath.Join(day, "second.jsonl")
	writeDiscoveryFixture(t, secondPath, now.Add(time.Minute))
	observer.evidenceIndex.recordWatchBatch(evidenceWatchBatch{Complete: true, Paths: []string{secondPath}})
	third, thirdCached := observer.transcriptData(context.Background(), nil, now)
	if thirdCached || third.CoverageIncomplete || third.ScannedFiles != 2 {
		t.Fatalf("evidence mutation reused stale cache: cached=%v data=%+v", thirdCached, third)
	}
}

func TestCollectTranscriptCandidatesSurfacesWalkErrors(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission errors are not observable as root")
	}
	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, ".claude", "projects")
	lockedDir := filepath.Join(projectsDir, "locked")
	if err := os.MkdirAll(lockedDir, 0o755); err != nil {
		t.Fatalf("mkdir locked dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(lockedDir, "hidden.jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatalf("write hidden transcript: %v", err)
	}
	if err := os.Chmod(lockedDir, 0o000); err != nil {
		t.Fatalf("chmod locked dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedDir, 0o755) })

	registry := defaultCodingAgentRegistry(Config{ClaudeRoots: []string{filepath.Join(tmp, ".claude")}})
	_, walkErrors := collectTranscriptCandidates(context.Background(), newTranscriptEvidenceIndex(registry), registry, nil, time.Time{}, time.Time{})
	found := false
	for _, message := range walkErrors {
		if strings.Contains(message, lockedDir) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected walk error mentioning %q, got %#v", lockedDir, walkErrors)
	}
}

func TestScanTranscriptsSurfacesWalkErrorsInData(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permission errors are not observable as root")
	}
	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, ".claude", "projects")
	lockedDir := filepath.Join(projectsDir, "locked")
	if err := os.MkdirAll(lockedDir, 0o755); err != nil {
		t.Fatalf("mkdir locked dir: %v", err)
	}
	if err := os.Chmod(lockedDir, 0o000); err != nil {
		t.Fatalf("chmod locked dir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(lockedDir, 0o755) })

	observer := newObserver(Config{
		IdleGap:     90 * time.Second,
		MinInterval: 15 * time.Second,
		Lookback:    24 * time.Hour,
		ClaudeRoots: []string{filepath.Join(tmp, ".claude")},
	})
	data := observer.scanTranscripts(nil, time.Time{}, 90*time.Second, 15*time.Second)
	found := false
	for _, message := range data.Errors {
		if strings.Contains(message, lockedDir) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected scan errors mentioning %q, got %#v", lockedDir, data.Errors)
	}
}

func TestPruneFileCacheDropsMissingPaths(t *testing.T) {
	tmp := t.TempDir()
	candidatePath := filepath.Join(tmp, "candidate.jsonl")
	uncandidatedPath := filepath.Join(tmp, "still-on-disk.jsonl")
	missingPath := filepath.Join(tmp, "deleted.jsonl")
	for _, path := range []string{candidatePath, uncandidatedPath} {
		if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	observer := newObserver(Config{})
	observer.fileCache[candidatePath] = fileTraceCache{}
	observer.fileCache[uncandidatedPath] = fileTraceCache{}
	observer.fileCache[missingPath] = fileTraceCache{}

	observer.pruneFileCache([]transcriptCandidate{{File: snapshot.TranscriptFile{Tool: "claude", Path: candidatePath}}})

	observer.mu.Lock()
	defer observer.mu.Unlock()
	if _, ok := observer.fileCache[candidatePath]; !ok {
		t.Fatalf("candidate path must stay cached")
	}
	if _, ok := observer.fileCache[uncandidatedPath]; !ok {
		t.Fatalf("non-candidate path still on disk must stay cached")
	}
	if _, ok := observer.fileCache[missingPath]; ok {
		t.Fatalf("path deleted from disk must be pruned from the cache")
	}
}

func TestCachedParserFailureKeepsLocalCoverageAndIsolatedEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	parser := resilienceTranscriptParser{parse: func(file snapshot.TranscriptFile) (*snapshot.SessionTrace, error) {
		calls++
		trace := resilienceTrace(file)
		trace.ModelUsage = snapshot.ModelTokenUsage{"model": {OutputTokens: 9}}
		return trace, errors.New("missing sidecar")
	}}
	observer := newObserverWithRegistry(Config{}, resilienceRegistry(parser))
	priority := []snapshot.TranscriptFile{{Tool: "fault", Path: path}}
	for i := range 2 {
		data := observer.scanTranscriptsWithOptions(context.Background(), priority, transcriptScanOptions{})
		if data.CoverageIncomplete || data.ParsedFiles != 1 || calls != 1 ||
			len(data.Errors) != 1 || !strings.Contains(data.Errors[0], "missing sidecar") {
			t.Fatalf("pass %d changed the scope of a local failure: calls=%d data=%+v", i, calls, data)
		}
		trace := data.Traces[path]
		if trace == nil || trace.ModelUsage["model"].OutputTokens != 9 || trace.EventTimes[0].IsZero() {
			t.Fatalf("pass %d lost the partial evidence: %+v", i, trace)
		}
		delete(trace.ModelUsage, "model")
		trace.EventTimes[0] = time.Time{}
	}
}
