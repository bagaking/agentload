package main

import (
	"context"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"

	"agentload/internal/snapshot"
)

type transcriptParseResult struct {
	Candidate transcriptCandidate
	Trace     *snapshot.SessionTrace
	Traces    []*snapshot.SessionTrace
	Err       error
}

type transcriptAppendCandidate struct {
	Candidate transcriptCandidate
	Base      *snapshot.SessionTrace
	Offset    int64
}

func canAppendParseTranscript(adapters *codingAgentRegistry, file snapshot.TranscriptFile, cached fileTraceCache, candidate transcriptCandidate) bool {
	if candidate.Size <= cached.Size || !cached.EndsWithNewline {
		return false
	}
	if cached.Err != "" || cached.Trace == nil || len(cached.Trace.EventTimes) == 0 {
		return false
	}
	parser, ok := adapters.transcriptParser(file.Tool)
	return ok && parser.CanAppend(file)
}

func recoverTranscriptParsePanic(scope string, candidate transcriptCandidate, result *transcriptParseResult, fallback *snapshot.SessionTrace) {
	if recovered := recover(); recovered != nil {
		scope = strings.TrimSpace(scope)
		// Parser failures are local diagnostics, but their logs can be retained
		// outside the snapshot response. Keep the useful file identity while
		// avoiding a user/workspace path and redact paths in panic text/stack.
		safePath := filepath.Base(filepath.Clean(candidate.File.Path))
		if safePath == "." || safePath == string(filepath.Separator) || safePath == "" {
			safePath = "local-transcript"
		}
		log.Printf("%s panic recovered for %s: %s\n%s", scope, safePath,
			sanitizeTextForClient(fmt.Sprint(recovered)), sanitizeTextForClient(string(debug.Stack())))
		*result = transcriptParseResult{
			Candidate: candidate,
			// An append parse already has a known-good prefix. Preserve that
			// evidence when the parser panics while disclosing the failed job.
			Trace: fallback,
			Err:   fmt.Errorf("%s panic for %s: %v", scope, candidate.File.Path, recovered),
		}
	}
}

func parseTranscriptCandidate(ctx context.Context, adapters *codingAgentRegistry, candidate transcriptCandidate) (result transcriptParseResult) {
	result.Candidate = candidate
	defer recoverTranscriptParsePanic("transcript parser worker", candidate, &result, nil)
	if err := ctx.Err(); err != nil {
		result.Err = err
		return result
	}
	parser, ok := adapters.transcriptParser(candidate.File.Tool)
	if !ok {
		result.Err = fmt.Errorf("%s transcript parser is unavailable", candidate.File.Tool)
		return result
	}
	if multi, ok := parser.(interface {
		ParseSessions(context.Context, snapshot.TranscriptFile) ([]*snapshot.SessionTrace, error)
	}); ok {
		result.Candidate.TailParse = false // ParseSessions always reads the whole source.
		result.Traces, result.Err = multi.ParseSessions(ctx, candidate.File)
		return result
	}
	if candidate.TailParse {
		result.Trace, result.Err = parser.ParseTail(ctx, candidate.File)
	} else {
		result.Trace, result.Err = parser.Parse(ctx, candidate.File)
	}
	return result
}

func parseAppendTranscriptCandidate(ctx context.Context, adapters *codingAgentRegistry, candidate transcriptAppendCandidate) (result transcriptParseResult) {
	result.Candidate = candidate.Candidate
	// Keep an isolated fallback so a panic cannot erase the cached prefix that
	// was supplied for this append job.
	fallback := cloneSessionTrace(candidate.Base)
	defer recoverTranscriptParsePanic("transcript append worker", candidate.Candidate, &result, fallback)
	if err := ctx.Err(); err != nil {
		result.Err = err
		return result
	}
	parser, ok := adapters.transcriptParser(candidate.Candidate.File.Tool)
	if !ok {
		result.Err = fmt.Errorf("%s transcript parser is unavailable", candidate.Candidate.File.Tool)
		return result
	}
	result.Trace, result.Err = parser.ParseAppend(ctx, candidate.Candidate.File, candidate.Base, candidate.Offset)
	return result
}

func parseTranscriptCandidates(ctx context.Context, adapters *codingAgentRegistry, candidates []transcriptCandidate) []transcriptParseResult {
	return runTranscriptWorkers(ctx, len(candidates), func(i int) transcriptParseResult {
		return parseTranscriptCandidate(ctx, adapters, candidates[i])
	})
}

func parseAppendTranscriptCandidates(ctx context.Context, adapters *codingAgentRegistry, candidates []transcriptAppendCandidate) []transcriptParseResult {
	return runTranscriptWorkers(ctx, len(candidates), func(i int) transcriptParseResult {
		return parseAppendTranscriptCandidate(ctx, adapters, candidates[i])
	})
}

// Workers own disjoint result slots. An undispatched index is left at its
// zero value so cancellation cannot accidentally populate the file cache.
func runTranscriptWorkers(ctx context.Context, count int, parse func(int) transcriptParseResult) []transcriptParseResult {
	results := make([]transcriptParseResult, count)
	if count == 0 {
		return results
	}
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(runtime.NumCPU(), 4, count) {
		wg.Go(func() {
			for i := range jobs {
				results[i] = parse(i)
			}
		})
	}
dispatch:
	for i := 0; i < count && ctx.Err() == nil; i++ {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(jobs)
	wg.Wait()
	return results
}
