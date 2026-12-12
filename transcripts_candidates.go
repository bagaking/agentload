package main

import (
	"context"
	"sort"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

type transcriptCandidateCollection struct {
	Files    []transcriptCandidate
	Errors   []string
	Complete bool
	Revision uint64
	// ScanCost is the index's own measurement of the walk that produced Files.
	ScanCost snapshot.TranscriptScanCost
}

func collectTranscriptCandidates(ctx context.Context, evidenceIndex *transcriptEvidenceIndex, adapters *codingAgentRegistry, priority []snapshot.TranscriptFile, historyCutoff, foregroundCutoff time.Time) ([]transcriptCandidate, []string) {
	collection := collectTranscriptCandidatesWithCoverage(ctx, evidenceIndex, adapters, priority, historyCutoff, foregroundCutoff)
	return collection.Files, collection.Errors
}

func collectTranscriptCandidatesWithCoverage(ctx context.Context, evidenceIndex *transcriptEvidenceIndex, adapters *codingAgentRegistry, priority []snapshot.TranscriptFile, historyCutoff, foregroundCutoff time.Time) transcriptCandidateCollection {
	if ctx == nil {
		ctx = context.Background()
	}
	indexed := evidenceIndex.snapshot(ctx, historyCutoff, priority)
	scanErrors := indexed.Errors
	if !indexed.Complete {
		scanErrors = append(scanErrors, "transcript evidence index coverage is incomplete")
	}
	// The index already deduplicates physical files, applies the history
	// cutoff and marks priority on this snapshot. Only classify foreground work.
	files := make([]transcriptCandidate, 0, len(indexed.Files))
	for _, entry := range indexed.Files {
		if ctx.Err() != nil {
			break
		}
		file, info := entry.File, entry.Info
		if !adapters.hasTranscript(file.Tool) {
			continue
		}
		deferred := false
		tailParse := false
		if !foregroundCutoff.IsZero() {
			switch {
			case entry.Priority:
				// A priority file is never deferred, but one that has gone quiet
				// still only needs its tail: the session is live, so recent events
				// place it, and a full read here would re-parse the whole file on
				// every append. The largest observed live transcript is 133MB.
				tailParse = info.ModTime().Before(foregroundCutoff)
			case info.ModTime().Before(foregroundCutoff):
				deferred = true
			case !isAgentDatabase(file) && !fileMayContainEventsAfterCutoff(file.Path, info, foregroundCutoff):
				deferred = true
			default:
				tailParse = true
			}
		}
		files = append(files, transcriptCandidate{
			File:      file,
			ModTime:   info.ModTime(),
			Size:      info.Size(),
			Priority:  entry.Priority,
			Deferred:  deferred,
			TailParse: tailParse,
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].Deferred != files[j].Deferred {
			return !files[i].Deferred
		}
		if files[i].Priority != files[j].Priority {
			return files[i].Priority
		}
		if !files[i].ModTime.Equal(files[j].ModTime) {
			return files[i].ModTime.After(files[j].ModTime)
		}
		if files[i].File.Tool == files[j].File.Tool {
			return files[i].File.Path < files[j].File.Path
		}
		return files[i].File.Tool < files[j].File.Tool
	})
	return transcriptCandidateCollection{
		Files:    files,
		Errors:   scanErrors,
		Complete: indexed.Complete && ctx.Err() == nil,
		Revision: indexed.Revision,
		ScanCost: transcriptScanCostFrom(indexed),
	}
}

// transcriptScanCostFrom prefers the last real walk over the current pass,
// because only the reconciling pass measures one and every later snapshot is
// served from the index. AgedOutFiles comes from the current stats: it
// describes what the index now holds rather than what the walk cost.
func transcriptScanCostFrom(indexed transcriptEvidenceSnapshot) snapshot.TranscriptScanCost {
	cost := snapshot.TranscriptScanCost{
		WalkFresh:    indexed.Stats.Reconciled,
		AgedOutFiles: indexed.Stats.AgedOutFiles,
	}
	walk := indexed.LastWalk
	if walk.MeasuredAt.IsZero() {
		return cost
	}
	cost.WalkMeasured = true
	cost.MeasuredAt = walk.MeasuredAt.Format(time.RFC3339Nano)
	cost.ElapsedMs = walk.Elapsed.Milliseconds()
	cost.VisitedEntries = walk.VisitedEntries
	cost.PrunedDirectories = walk.PrunedDirectories
	return cost
}

// transcriptScanErrorIsGlobal tells a scan-wide abort apart from a single bad
// file. Only the two markers produced when the scan itself is cut short — an
// early abort and a cancelled wait — mean the snapshot is incomplete as a whole;
// a parse failure on one transcript is degraded evidence for that file, and
// treating it as a global abort would suppress a snapshot that is otherwise
// entirely valid.
func transcriptScanErrorIsGlobal(err string) bool {
	return strings.HasPrefix(err, "transcript scan aborted early") ||
		strings.HasPrefix(err, "transcript scan wait cancelled")
}
