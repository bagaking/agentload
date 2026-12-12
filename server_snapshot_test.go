package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"agentload/internal/httpencoding"
	"agentload/internal/snapshot"
)

func TestColdSnapshotPollsPublishOneSample(t *testing.T) {
	cfg := Config{
		IdleGap: 90 * time.Second, MinInterval: 15 * time.Second, Lookback: time.Hour,
		RefreshInterval: 24 * time.Hour, TranscriptCacheTTL: time.Minute,
	}
	path := filepath.Join(t.TempDir(), "history.jsonl")
	app := &trayApp{cfg: cfg, observer: newObserver(cfg), history: localHistoryState{path: path}}
	// Hold both callers after the initial cache miss. Without a commit-time
	// check each would publish a different payload under the same validator.
	var entered sync.WaitGroup
	entered.Add(2)
	original := discoverLiveProcessesFunc
	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		entered.Done()
		entered.Wait()
		return nil, nil
	}
	t.Cleanup(func() { discoverLiveProcessesFunc = original })
	handler := app.handler()
	poll := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/snapshot", nil))
		return rec
	}
	other := make(chan *httptest.ResponseRecorder, 1)
	go func() { other <- poll() }()
	first, second := poll(), <-other
	if first.Code != http.StatusOK || second.Code != http.StatusOK || first.Header().Get("ETag") == "" ||
		first.Header().Get("ETag") != second.Header().Get("ETag") || !bytes.Equal(first.Body.Bytes(), second.Body.Bytes()) {
		t.Fatal("concurrent cold requests did not receive the same complete snapshot")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(app.history.samples) != 1 || bytes.Count(raw, []byte("\n")) != 1 {
		t.Fatalf("expected one history sample, got %d in memory and %d on disk", len(app.history.samples), bytes.Count(raw, []byte("\n")))
	}
}

func TestHandleSnapshotAPIReturnsCompactJSONAndRefreshSlotHeader(t *testing.T) {
	currentRate := 2.5
	app := &trayApp{}
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
		ThroughputTrends: snapshot.TrendSet{Windows: []snapshot.TrendWindow{{
			Range: "1D",
			ThroughputSeries: []snapshot.ThroughputTrendSeries{{
				Key:           "minute:300",
				Kind:          throughputSeriesKindMinuteRollup,
				WindowSeconds: 300,
				Summary: &snapshot.ThroughputTrendSummary{
					Max:           4,
					P95:           3.5,
					Avg:           1.25,
					Current:       &currentRate,
					CurrentAt:     "2026-06-28T12:00:00Z",
					WindowSeconds: 300,
					SampleCount:   42,
				},
			}},
		}}},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Refresh-Slot-ID"); got != "30s:2026-06-28T12:00:00Z" {
		t.Fatalf("expected refresh slot header, got %q", got)
	}
	if got := rec.Header().Get("ETag"); got != strconv.Quote("30s:2026-06-28T12:00:00Z") {
		t.Fatalf("expected refresh slot ETag, got %q", got)
	}
	body := rec.Body.String()
	if strings.Contains(body, "\n  \"") {
		t.Fatalf("expected compact JSON without pretty indentation, got %q", body)
	}
	if !strings.Contains(body, `"refresh_slot_id":"30s:2026-06-28T12:00:00Z"`) {
		t.Fatalf("expected compact JSON refresh slot body, got %q", body)
	}
	if !strings.Contains(body, `"throughput_series":[{"key":"minute:300","kind":"minute_rollup","window_seconds":300,"granularity_seconds":0,"history_complete":false,"summary":{"max":4,"p95":3.5,"avg":1.25,"current":2.5,"current_at":"2026-06-28T12:00:00Z","window_seconds":300,"sample_count":42},"points":null}]`) {
		t.Fatalf("expected throughput period summary in snapshot JSON, got %q", body)
	}
}

func TestHandleSnapshotAPIHonorsRefreshSlotValidators(t *testing.T) {
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
	})
	handler := app.handler()

	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	req.Header.Set("If-None-Match", strconv.Quote("30s:2026-06-28T12:00:00Z"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotModified {
		t.Fatalf("expected status 304, got %d with body %q", rec.Code, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("expected not-modified response without body, got %q", rec.Body.String())
	}
	if got := rec.Header().Get("X-Refresh-Slot-ID"); got != "30s:2026-06-28T12:00:00Z" {
		t.Fatalf("expected refresh slot header on 304, got %q", got)
	}

	headReq := newLoopbackRequest(http.MethodHead, "/api/snapshot", nil)
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK {
		t.Fatalf("expected status 200 for HEAD, got %d", headRec.Code)
	}
	if headRec.Body.Len() != 0 {
		t.Fatalf("expected HEAD response without body, got %q", headRec.Body.String())
	}
	if got := headRec.Header().Get("ETag"); got != strconv.Quote("30s:2026-06-28T12:00:00Z") {
		t.Fatalf("expected HEAD ETag, got %q", got)
	}
}

func TestHandleSnapshotAPIHonorsETagLists(t *testing.T) {
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
	})
	handler := app.handler()

	tests := []struct {
		name          string
		ifNoneMatch   string
		wantStatus    int
		wantEmptyBody bool
	}{
		{
			name:          "matches one validator in list",
			ifNoneMatch:   `"stale", "30s:2026-06-28T12:00:00Z"`,
			wantStatus:    http.StatusNotModified,
			wantEmptyBody: true,
		},
		{
			name:          "wildcard validator matches",
			ifNoneMatch:   "*",
			wantStatus:    http.StatusNotModified,
			wantEmptyBody: true,
		},
		{
			name:        "stale validator returns snapshot",
			ifNoneMatch: `"stale"`,
			wantStatus:  http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
			req.Header.Set("If-None-Match", tt.ifNoneMatch)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d with body %q", tt.wantStatus, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("X-Refresh-Slot-ID"); got != "30s:2026-06-28T12:00:00Z" {
				t.Fatalf("expected refresh slot header on validator response, got %q", got)
			}
			if tt.wantEmptyBody && rec.Body.Len() != 0 {
				t.Fatalf("expected empty body, got %q", rec.Body.String())
			}
			if !tt.wantEmptyBody && !strings.Contains(rec.Body.String(), `"refresh_slot_id":"30s:2026-06-28T12:00:00Z"`) {
				t.Fatalf("expected snapshot body with refresh slot, got %q", rec.Body.String())
			}
		})
	}
}

func TestHandleSnapshotAPIFillsRefreshSlotForCachedSnapshot(t *testing.T) {
	app := &trayApp{cfg: Config{RefreshInterval: 5 * time.Minute}}
	app.lastSnapshot = snapshot.Snapshot{GeneratedAt: "2026-06-28T12:00:00Z"}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	var got struct {
		RefreshSlotID string `json:"refresh_slot_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	if got.RefreshSlotID == "" {
		t.Fatalf("expected cached snapshot response to include refresh_slot_id, body=%q", rec.Body.String())
	}
	if header := rec.Header().Get("X-Refresh-Slot-ID"); header != got.RefreshSlotID {
		t.Fatalf("expected refresh slot header %q, got %q", got.RefreshSlotID, header)
	}
}

func TestHandleSnapshotAPINotModifiedSkipsSanitizeAndCachesPayload(t *testing.T) {
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
	})
	handler := app.handler()

	condReq := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	condReq.Header.Set("If-None-Match", strconv.Quote("30s:2026-06-28T12:00:00Z"))
	condRec := httptest.NewRecorder()
	handler.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified {
		t.Fatalf("expected status 304, got %d with body %q", condRec.Code, condRec.Body.String())
	}
	if app.clientCache.json != nil {
		t.Fatal("304 populated the snapshot response cache")
	}

	firstReq := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	firstRec := httptest.NewRecorder()
	handler.ServeHTTP(firstRec, firstReq)
	if firstRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", firstRec.Code, firstRec.Body.String())
	}
	first := app.clientCache.json
	if !bytes.Equal(first, firstRec.Body.Bytes()) || len(first) == 0 {
		t.Fatal("first GET did not store its response")
	}

	secondReq := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	secondRec := httptest.NewRecorder()
	handler.ServeHTTP(secondRec, secondReq)
	if secondRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", secondRec.Code, secondRec.Body.String())
	}
	if len(app.clientCache.json) == 0 || &app.clientCache.json[0] != &first[0] {
		t.Fatal("repeat GET replaced the existing payload")
	}
	if firstRec.Body.String() != secondRec.Body.String() {
		t.Fatalf("expected identical cached payloads, got %q and %q", firstRec.Body.String(), secondRec.Body.String())
	}
}

func TestHandleSnapshotAPIInvalidatesClientCacheOnSlotChange(t *testing.T) {
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
	})
	handler := app.handler()

	firstRec := httptest.NewRecorder()
	handler.ServeHTTP(firstRec, newLoopbackRequest(http.MethodGet, "/api/snapshot", nil))
	if firstRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", firstRec.Code)
	}

	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:30Z",
		RefreshSlotID: "30s:2026-06-28T12:00:30Z",
	})
	secondRec := httptest.NewRecorder()
	handler.ServeHTTP(secondRec, newLoopbackRequest(http.MethodGet, "/api/snapshot", nil))
	if secondRec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", secondRec.Code)
	}
	if !strings.Contains(secondRec.Body.String(), `"refresh_slot_id":"30s:2026-06-28T12:00:30Z"`) {
		t.Fatalf("expected new slot payload after cache invalidation, got %q", secondRec.Body.String())
	}
}

func TestHandleSnapshotAPIDoesNotReuseAnAbortedScanPayload(t *testing.T) {
	const slot = "300s:2026-06-28T12:00:00Z"
	app := &trayApp{}
	// An aborted scan is served only to its own caller, under the same refresh
	// slot as the complete snapshot committed after it.
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt:     "2026-06-28T12:00:40Z",
		RefreshSlotID:   slot,
		TranscriptStats: snapshot.TranscriptStats{CoverageIncomplete: true},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("If-None-Match", strconv.Quote(slot))
	partial := httptest.NewRecorder()
	handler.ServeHTTP(partial, req)
	if partial.Code != http.StatusOK || partial.Header().Get("ETag") != "" || partial.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("a partial scan must not validate the slot: %d %v", partial.Code, partial.Header())
	}
	if partial.Header().Get("X-Refresh-Slot-ID") != slot || app.clientCache.json != nil {
		t.Fatal("partial scan lost the slot id or populated the shared cache")
	}
	app.rememberSnapshot(snapshot.Snapshot{GeneratedAt: "2026-06-28T12:00:40Z", RefreshSlotID: slot})

	for _, encoding := range []string{"identity", "gzip"} {
		req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
		req.Header.Set("Accept-Encoding", encoding)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		body := rec.Body.Bytes()
		if encoding == "gzip" {
			reader, err := gzip.NewReader(bytes.NewReader(body))
			if err != nil {
				t.Fatalf("open gzip response: %v", err)
			}
			if body, err = io.ReadAll(reader); err != nil {
				t.Fatalf("read gzip response: %v", err)
			}
		}
		if !strings.Contains(string(body), `"generated_at":"2026-06-28T12:00:40Z"`) || strings.Contains(string(body), `"coverage_incomplete":true`) {
			t.Fatalf("%s poll in the same slot served the aborted scan payload: %s", encoding, body)
		}
	}
}

func TestHandleSnapshotAPIServesCachedGzipRepresentation(t *testing.T) {
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		GeneratedAt:   "2026-06-28T12:00:00Z",
		RefreshSlotID: "30s:2026-06-28T12:00:00Z",
		Notes:         []string{strings.Repeat("compressible snapshot evidence ", 200)},
	})
	handler := app.handler()

	identityRec := httptest.NewRecorder()
	handler.ServeHTTP(identityRec, newLoopbackRequest(http.MethodGet, "/api/snapshot", nil))
	gzipReq := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	gzipReq.Header.Set("Accept-Encoding", "gzip")
	gzipRec := httptest.NewRecorder()
	handler.ServeHTTP(gzipRec, gzipReq)

	if got := gzipRec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("content encoding = %q, want gzip", got)
	}
	if got := gzipRec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("vary = %q, want Accept-Encoding", got)
	}
	if gzipRec.Body.Len() >= identityRec.Body.Len() {
		t.Fatalf("gzip payload %d bytes should be smaller than identity payload %d", gzipRec.Body.Len(), identityRec.Body.Len())
	}
	gzipPayload := append([]byte(nil), gzipRec.Body.Bytes()...)
	reader, err := gzip.NewReader(bytes.NewReader(gzipPayload))
	if err != nil {
		t.Fatalf("open gzip response: %v", err)
	}
	decoded, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read gzip response: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close gzip response: %v", err)
	}
	if string(decoded) != identityRec.Body.String() {
		t.Fatal("gzip representation decoded to different snapshot JSON")
	}

	secondReq := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	secondReq.Header.Set("Accept-Encoding", "gzip")
	secondRec := httptest.NewRecorder()
	handler.ServeHTTP(secondRec, secondReq)
	if secondRec.Body.String() != string(gzipPayload) {
		t.Fatal("same refresh slot did not reuse stable gzip payload")
	}

	headReq := newLoopbackRequest(http.MethodHead, "/api/snapshot", nil)
	headReq.Header.Set("Accept-Encoding", "gzip")
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, headReq)
	if headRec.Body.Len() != 0 || headRec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("gzip HEAD response = encoding %q body %d", headRec.Header().Get("Content-Encoding"), headRec.Body.Len())
	}
}

func TestAcceptsGzipEncodingHonorsDisabledQuality(t *testing.T) {
	if httpencoding.AcceptsGzip("gzip;q=0") {
		t.Fatal("gzip;q=0 must disable gzip encoding")
	}
	if httpencoding.AcceptsGzip("gzip;q=0.0") {
		t.Fatal("gzip;q=0.0 must disable gzip encoding")
	}
	if !httpencoding.AcceptsGzip("br, gzip; q=1") {
		t.Fatal("gzip with positive quality should be accepted")
	}
}

func TestSnapshotCacheSharesConcurrentRepresentations(t *testing.T) {
	var cache snapshotResponseCache
	snap := snapshot.Snapshot{RefreshSlotID: "slot", GeneratedAt: "first"}
	const count = 16
	var payloads [count][]byte
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			raw, err := cache.payload(snap, i%2 == 1)
			if err != nil {
				t.Error(err)
				return
			}
			payloads[i] = raw
		})
	}
	wg.Wait()
	for i, raw := range payloads {
		if len(raw) == 0 || &raw[0] != &payloads[i%2][0] {
			t.Fatalf("reader %d did not reuse the representation", i)
		}
	}
	snap.GeneratedAt = "second"
	next, err := cache.payload(snap, true)
	if err != nil || bytes.Equal(next, payloads[1]) || !bytes.Contains(cache.json, []byte("second")) {
		t.Fatalf("same slot with newer evidence reused stale content: %v", err)
	}
}

func TestSnapshotEncodingErrorIsNotCached(t *testing.T) {
	app := &trayApp{haveSnapshot: true, lastSnapshot: snapshot.Snapshot{RefreshSlotID: "slot"}}
	app.lastSnapshot.Summary.MappingCoveragePct = math.NaN()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	app.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError || rec.Header().Get("ETag") != "" || rec.Header().Get("Content-Encoding") != "" || app.clientCache.json != nil {
		t.Fatalf("encoding failure advertised a usable snapshot: %d %v", rec.Code, rec.Header())
	}
}
