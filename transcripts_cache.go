package main

import (
	"context"
	"fmt"
	"log"
	"maps"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

// A finished scan is immutable. The cache and its waiters can share it,
// while every caller gets an independent copy outside the critical section.
type transcriptCacheState struct {
	Key       string
	ExpiresAt time.Time
	Data      *snapshot.TranscriptData
}

type transcriptScanFlight struct {
	done     chan struct{}
	data     *snapshot.TranscriptData
	complete bool
}

func (o *Observer) transcriptData(ctx context.Context, priority []snapshot.TranscriptFile, now time.Time) (*snapshot.TranscriptData, bool) {
	if ctx == nil {
		ctx = context.Background()
	}
	o.evidenceIndex.syncRoots()
	retries := 0
	for {
		key := transcriptCacheKey(o.adapters.roots(), priority, o.cfg.IdleGap, o.cfg.MinInterval, o.cfg.Lookback)
		o.mu.Lock()
		cached := o.cache
		if cached.Data != nil && cached.Key == key && now.Before(cached.ExpiresAt) &&
			cached.Data.EvidenceRevision == o.evidenceIndex.cacheRevision() {
			o.mu.Unlock()
			data := cloneTranscriptData(cached.Data)
			if data.EvidenceRevision == o.evidenceIndex.cacheRevision() {
				return data, true
			}
			continue
		}
		flight := o.inflight[key]
		if flight == nil {
			flight = &transcriptScanFlight{done: make(chan struct{})}
			o.inflight[key] = flight
			o.mu.Unlock()
			o.runTranscriptScan(ctx, priority, now, key, flight)
			return cloneTranscriptData(flight.data), false
		}
		o.mu.Unlock()

		select {
		case <-ctx.Done():
			err := fmt.Sprintf("transcript scan wait cancelled: %v", ctx.Err())
			return incompleteScan(cached.Data, err), cached.Data != nil
		case <-flight.done:
			if flight.complete {
				data := cloneTranscriptData(flight.data)
				if data != nil && data.EvidenceRevision == o.evidenceIndex.cacheRevision() {
					return data, false
				}
				// A stale result cannot keep a healthy waiter from owning the next scan.
				o.mu.Lock()
				if o.inflight[key] == flight {
					delete(o.inflight, key)
				}
				o.mu.Unlock()
				if ctx.Err() != nil {
					return incompleteScan(flight.data, "transcript evidence changed before scan waiter returned"), false
				}
			} else if ctx.Err() != nil {
				return cloneTranscriptData(flight.data), false
			}
			retries++
			if retries >= transcriptHealthyWaitRetryLimit {
				return incompleteScan(flight.data, "transcript scan remained incomplete after bounded waiter retries"), false
			}
		}
	}
}

func incompleteScan(base *snapshot.TranscriptData, reason string) *snapshot.TranscriptData {
	data := cloneTranscriptData(base)
	if data == nil {
		data = &snapshot.TranscriptData{Traces: map[string]*snapshot.SessionTrace{}}
	}
	data.CoverageIncomplete = true
	data.Errors = append(data.Errors, reason)
	return data
}

// This is the only owner of a flight. Release waiters even if an adapter
// panics outside its parser worker, e.g. during append capability discovery.
func (o *Observer) runTranscriptScan(ctx context.Context, priority []snapshot.TranscriptFile, now time.Time, key string, flight *transcriptScanFlight) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("transcript scan panic recovered: %s\n%s",
				sanitizeTextForClient(fmt.Sprint(recovered)), sanitizeTextForClient(string(debug.Stack())))
			flight.data = incompleteScan(nil, "transcript scan recovered after panic")
		}
		o.mu.Lock()
		flight.complete = ctx.Err() == nil && !flight.data.CoverageIncomplete
		if flight.complete {
			o.cache = transcriptCacheState{
				Key: key, Data: flight.data,
				ExpiresAt: time.Now().Add(o.cfg.TranscriptCacheTTL),
			}
		}
		delete(o.inflight, key)
		close(flight.done)
		o.mu.Unlock()
	}()

	flight.data = o.scanTranscriptsWithOptions(ctx, priority, transcriptScanOptions{
		HistoryCutoff:      now.Add(-o.cfg.Lookback),
		ForegroundCutoff:   foregroundTranscriptCutoff(now, o.cfg.IdleGap),
		HistoryLookback:    o.cfg.Lookback,
		ForegroundLookback: foregroundTranscriptLookback(o.cfg.IdleGap),
		DeferHistoryWalk:   true,
		IdleGap:            o.cfg.IdleGap,
		MinInterval:        o.cfg.MinInterval,
	})
}

func transcriptCacheKey(roots map[string][]string, priority []snapshot.TranscriptFile, idleGap, minInterval, lookback time.Duration) string {
	priorityParts := make([]string, 0, len(priority))
	for _, file := range priority {
		priorityParts = append(priorityParts, file.Tool+":"+file.Path)
	}
	parts := []string{
		registryRootsCacheKey(roots),
		"priority:" + strings.Join(priorityParts, "|"),
		"idle_gap:" + idleGap.String(),
		"min_interval:" + minInterval.String(),
		"lookback:" + lookback.String(),
	}
	return strings.Join(parts, "\n")
}

func cloneTranscriptData(in *snapshot.TranscriptData) *snapshot.TranscriptData {
	if in == nil {
		return nil
	}
	out := *in
	out.SessionSpans = slices.Clone(in.SessionSpans)
	out.BurstSpans = slices.Clone(in.BurstSpans)
	out.Errors = slices.Clone(in.Errors)
	out.Traces = make(map[string]*snapshot.SessionTrace, len(in.Traces))
	for path, trace := range in.Traces {
		if trace != nil {
			out.Traces[path] = cloneSessionTrace(trace)
		}
	}
	return &out
}

func cloneSessionTrace(trace *snapshot.SessionTrace) *snapshot.SessionTrace {
	if trace == nil {
		return nil
	}
	cloned := *trace
	cloned.EventTimes = slices.Clone(trace.EventTimes)
	cloned.ModelUsage = maps.Clone(trace.ModelUsage)
	return &cloned
}
