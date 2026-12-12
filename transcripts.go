package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"agentload/internal/snapshot"
)

const (
	foregroundTranscriptMinLookback   = 2 * time.Hour
	foregroundTranscriptMaxLookback   = 6 * time.Hour
	transcriptHealthyWaitRetryLimit   = 2
	transcriptParseErrorRetryInterval = time.Minute
)

type transcriptCandidate struct {
	File      snapshot.TranscriptFile
	ModTime   time.Time
	Size      int64
	Priority  bool
	Deferred  bool
	TailParse bool
}

type fileTraceCache struct {
	ModTime         time.Time
	Size            int64
	TailParse       bool
	EndsWithNewline bool
	Trace           *snapshot.SessionTrace
	Traces          []*snapshot.SessionTrace
	Err             string
	RetryAt         time.Time
}

func (o *Observer) scanTranscripts(priority []snapshot.TranscriptFile, cutoff time.Time, idleGap, minInterval time.Duration) *snapshot.TranscriptData {
	return o.scanTranscriptsWithOptions(context.Background(), priority, transcriptScanOptions{
		HistoryCutoff:      cutoff,
		ForegroundCutoff:   cutoff,
		HistoryLookback:    durationSinceCutoff(cutoff),
		ForegroundLookback: durationSinceCutoff(cutoff),
		DeferHistoryWalk:   false,
		IdleGap:            idleGap,
		MinInterval:        minInterval,
	})
}

type transcriptScanOptions struct {
	HistoryCutoff      time.Time
	ForegroundCutoff   time.Time
	HistoryLookback    time.Duration
	ForegroundLookback time.Duration
	DeferHistoryWalk   bool
	IdleGap            time.Duration
	MinInterval        time.Duration
}

func (o *Observer) scanTranscriptsWithOptions(ctx context.Context, priority []snapshot.TranscriptFile, opts transcriptScanOptions) *snapshot.TranscriptData {
	if ctx == nil {
		ctx = context.Background()
	}
	// Discover over the history horizon to disclose how many eligible files
	// are deferred outside the foreground window.
	collection := collectTranscriptCandidatesWithCoverage(ctx, o.evidenceIndex, o.adapters, priority, opts.HistoryCutoff, opts.ForegroundCutoff)
	files := collection.Files
	data := &snapshot.TranscriptData{
		Traces:                           make(map[string]*snapshot.SessionTrace),
		HistoricalScanDeferred:           opts.DeferHistoryWalk,
		CoverageIncomplete:               !collection.Complete,
		ForegroundScanLookbackSeconds:    int(opts.ForegroundLookback / time.Second),
		ConfiguredHistoryLookbackSeconds: int(opts.HistoryLookback / time.Second),
		Errors:                           collection.Errors,
		EvidenceRevision:                 collection.Revision,
		ScanCost:                         collection.ScanCost,
	}

	toParse, toAppend := o.planTranscriptScan(files, data)
	updates := map[string]fileTraceCache{}
	parseResults := parseTranscriptCandidates(ctx, o.adapters, toParse)
	parseResults = append(parseResults, parseAppendTranscriptCandidates(ctx, o.adapters, toAppend)...)
	abortedParses := 0
	for i, result := range parseResults {
		if ctx.Err() != nil {
			// Do not reopen files for cache metadata after the scan stops.
			abortedParses += len(parseResults) - i
			break
		}
		candidate := result.Candidate
		if candidate.File.Path == "" {
			// Job was never dispatched because the context was cancelled.
			abortedParses++
			continue
		}
		if isContextError(result.Err) {
			// Skip the cache entry so the next scan retries this file.
			abortedParses++
			continue
		}
		entry := fileTraceCache{
			ModTime:         candidate.ModTime,
			Size:            candidate.Size,
			TailParse:       candidate.TailParse,
			EndsWithNewline: fileEndsWithNewline(candidate.File.Path, candidate.Size),
			Trace:           cloneSessionTrace(result.Trace),
			Traces:          cloneSessionTraces(result.Traces),
		}
		if result.Err != nil {
			// Keep any usable trace alongside a local parser error. Global
			// coverage is determined by discovery, cancellation and revision.
			entry.Err = result.Err.Error()
			entry.RetryAt = time.Now().Add(transcriptParseErrorRetryInterval)
			data.Errors = append(data.Errors, fmt.Sprintf("%s: %s", candidate.File.Path, entry.Err))
		}
		updates[candidate.File.Path] = entry
		if len(result.Traces) > 0 {
			insertSessionTraces(data, result.Traces)
			data.ParsedFiles++
			continue
		}
		if result.Trace == nil || len(result.Trace.EventTimes) == 0 {
			continue
		}
		data.Traces[candidate.File.Path] = result.Trace
		data.ParsedFiles++
		if candidate.TailParse {
			data.TailParsedFiles++
		}
	}
	if len(updates) > 0 {
		o.mu.Lock()
		for path, update := range updates {
			o.fileCache[path] = update
		}
		o.mu.Unlock()
	}
	if ctx.Err() != nil {
		data.CoverageIncomplete = true
		data.Errors = append(data.Errors, fmt.Sprintf("transcript scan aborted early (%d files not committed): %v", abortedParses, ctx.Err()))
	} else {
		o.pruneFileCache(files)
	}
	data.SessionSpans = buildSessionSpans(data.Traces, opts.MinInterval)
	data.BurstSpans = buildBurstSpans(data.Traces, opts.IdleGap, opts.MinInterval)
	if revision := o.evidenceIndex.cacheRevision(); revision != data.EvidenceRevision {
		data.CoverageIncomplete = true
		data.Errors = append(data.Errors, "transcript evidence changed during scan")
		data.EvidenceRevision = revision
	}
	return data
}

func transcriptParseErrorRetryDue(retryAt, now time.Time) bool {
	return retryAt.IsZero() || !now.Before(retryAt)
}

func isContextError(err error) bool {
	return err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded))
}

// pruneFileCache drops cache entries whose transcript file no longer exists on
// disk. Only paths outside the current candidate set are stat'ed; candidates
// were already stat'ed during collection.
func (o *Observer) pruneFileCache(candidates []transcriptCandidate) {
	current := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		current[candidate.File.Path] = struct{}{}
	}
	o.mu.Lock()
	unseen := []string{}
	for path := range o.fileCache {
		if _, ok := current[path]; !ok {
			unseen = append(unseen, path)
		}
	}
	o.mu.Unlock()
	if len(unseen) == 0 {
		return
	}
	missing := []string{}
	for _, path := range unseen {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			missing = append(missing, path)
		}
	}
	if len(missing) == 0 {
		return
	}
	o.mu.Lock()
	for _, path := range missing {
		delete(o.fileCache, path)
	}
	o.mu.Unlock()
}

func foregroundTranscriptLookback(idleGap time.Duration) time.Duration {
	if idleGap <= 0 {
		idleGap = 90 * time.Second
	}
	lookback := idleGap * 80
	if lookback < foregroundTranscriptMinLookback {
		lookback = foregroundTranscriptMinLookback
	}
	if lookback > foregroundTranscriptMaxLookback {
		lookback = foregroundTranscriptMaxLookback
	}
	return lookback
}

func foregroundTranscriptCutoff(now time.Time, idleGap time.Duration) time.Time {
	if now.IsZero() {
		return time.Time{}
	}
	return now.Add(-foregroundTranscriptLookback(idleGap))
}

func durationSinceCutoff(cutoff time.Time) time.Duration {
	if cutoff.IsZero() {
		return 0
	}
	duration := time.Since(cutoff)
	if duration < 0 {
		return 0
	}
	return duration
}

// The cache contains complete files, partial traces and retriable local errors.
// A cache hit must have the same coverage and diagnostics as a fresh parse.
func (o *Observer) planTranscriptScan(files []transcriptCandidate, data *snapshot.TranscriptData) ([]transcriptCandidate, []transcriptAppendCandidate) {
	var full []transcriptCandidate
	var appends []transcriptAppendCandidate
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, candidate := range files {
		if candidate.Deferred {
			data.DeferredFiles++
			continue
		}
		data.ScannedFiles++
		path := candidate.File.Path
		cached, ok := o.fileCache[path]
		switch {
		case ok && cached.TailParse && !candidate.TailParse:
			// Neither a hit nor an append can recover the skipped middle.
			full = append(full, candidate)
		case ok && cached.Size == candidate.Size && cached.ModTime.Equal(candidate.ModTime):
			if cached.Err != "" {
				if transcriptParseErrorRetryDue(cached.RetryAt, time.Now()) {
					full = append(full, candidate)
					continue
				}
				data.Errors = append(data.Errors, fmt.Sprintf("%s: %s", path, cached.Err))
			}
			if len(cached.Traces) > 0 {
				insertSessionTraces(data, cached.Traces)
				data.ParsedFiles++
			} else if nonEmptyTrace(cached.Trace) != nil {
				data.Traces[path] = cloneSessionTrace(cached.Trace)
				data.ParsedFiles++
			}
		case ok && canAppendParseTranscript(o.adapters, candidate.File, cached, candidate):
			// Appending preserves the coverage of the cached prefix.
			candidate.TailParse = cached.TailParse
			appends = append(appends, transcriptAppendCandidate{
				Candidate: candidate,
				Base:      cloneSessionTrace(cached.Trace),
				Offset:    cached.Size,
			})
		default:
			full = append(full, candidate)
		}
	}
	return full, appends
}
