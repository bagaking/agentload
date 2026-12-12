package main

import (
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestHandleUIAssetServesViteAssets(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()
	matches, err := fs.Glob(uiAssets, "ui/dist/assets/*.js")
	if err != nil {
		t.Fatalf("glob vite assets: %v", err)
	}
	if len(matches) == 0 {
		t.Fatalf("expected at least one built vite js asset")
	}
	slices.Sort(matches)
	foundBrandCopy := false
	for index, match := range matches {
		req := newLoopbackRequest(http.MethodGet, "/assets/"+filepath.Base(match), nil)
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected status 200 for %s, got %d with body %q", match, rec.Code, rec.Body.String())
		}
		contentType := rec.Header().Get("Content-Type")
		if index == 0 && !strings.HasPrefix(contentType, "application/javascript") {
			t.Fatalf("expected javascript content type, got %q", contentType)
		}
		if strings.Contains(rec.Body.String(), "Agent Load") {
			foundBrandCopy = true
		}
	}
	if !foundBrandCopy {
		t.Fatalf("expected at least one built UI chunk to contain brand copy")
	}
}

func TestHandleCapabilitiesAPIUsesRegistryEvidence(t *testing.T) {
	root := t.TempDir()
	observer := newObserver(Config{ClaudeRoots: []string{root}})
	app := &trayApp{observer: observer}
	req := newLoopbackRequest(http.MethodGet, "/api/capabilities", nil)
	rec := httptest.NewRecorder()
	app.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	var payload struct {
		Families []string                       `json:"families"`
		Rows     []snapshot.CapabilityMatrixRow `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if len(payload.Families) != 7 || len(payload.Rows) == 0 {
		t.Fatalf("capability payload = %+v", payload)
	}
	// Compare the names, not just the count. Two length-7 lists stay length-7
	// through a rename, so counting alone lets the endpoint publish a family key
	// the registry no longer emits.
	for _, row := range payload.Rows {
		if len(row.SignalFamilies) != 7 {
			t.Fatalf("row %q has %d signal families", row.Agent, len(row.SignalFamilies))
		}
		for i, family := range row.SignalFamilies {
			if payload.Families[i] != family.Key {
				t.Fatalf("row %q family %d is %q but the endpoint advertises %q", row.Agent, i, family.Key, payload.Families[i])
			}
		}
	}
	head := newLoopbackRequest(http.MethodHead, "/api/capabilities", nil)
	headRec := httptest.NewRecorder()
	app.handler().ServeHTTP(headRec, head)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Fatalf("HEAD response = status %d body %q", headRec.Code, headRec.Body.String())
	}
}

func TestHandleUIAssetRejectsInvalidAssetPaths(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()
	paths := []string{
		"/assets/",
		"/assets/../index.html",
		"/assets/%2e%2e/index.html",
		"/app.js",
		"/locales/en.js",
	}

	for _, requestPath := range paths {
		t.Run(requestPath, func(t *testing.T) {
			req := newLoopbackRequest(http.MethodGet, requestPath, nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("expected status 404 for %s, got %d", requestPath, rec.Code)
			}
		})
	}
}

func TestHandleLiveTokenRateAPIReturnsPublishedSample(t *testing.T) {
	now := time.Now().UTC()
	sampler := newTestLiveTokenRateSampler(Config{ClaudeRoots: []string{t.TempDir()}})
	sampler.publishedMu.Lock()
	sampler.published = liveTokenRatePublished{
		Configured:   true,
		Initialized:  true,
		LatestSignal: now,
		LatestEvent:  now,
		Buckets:      []liveTokenRateEvent{{At: now, Tokens: 300, Session: "session-a"}},
		Projects:     map[string]string{"session-a": "project-a"},
	}
	sampler.publishedMu.Unlock()
	app := &trayApp{liveTokenRate: sampler}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodGet, "/api/live-token-rate", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("cache control = %q, want no-store", got)
	}
	var sample snapshot.LiveTokenRateSample
	if err := json.Unmarshal(rec.Body.Bytes(), &sample); err != nil {
		t.Fatalf("decode live token rate: %v", err)
	}
	if sample.State != liveTokenRateStateLive || sample.OutputTokensPerSecond == nil || *sample.OutputTokensPerSecond != 1 {
		t.Fatalf("live token rate sample = %+v", sample)
	}
	if sample.Basis != liveTokenRateBasis || sample.WindowSeconds != 300 || sample.ActiveSessions != 1 {
		t.Fatalf("live token rate metadata = %+v", sample)
	}
	if len(sample.Projects) != 1 || sample.Projects[0].Project != "project-a" || sample.Projects[0].OutputTokensPerSecond != 1 || sample.Projects[0].ActiveSessions != 1 {
		t.Fatalf("project live token rate = %+v", sample.Projects)
	}

	head := newLoopbackRequest(http.MethodHead, "/api/live-token-rate", nil)
	headRec := httptest.NewRecorder()
	handler.ServeHTTP(headRec, head)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Fatalf("HEAD response = status %d body %q", headRec.Code, headRec.Body.String())
	}

	post := newLoopbackRequest(http.MethodPost, "/api/live-token-rate", nil)
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, post)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", postRec.Code)
	}
}

func TestHandleLiveTokenRateAPIWithoutSamplerIsUnavailable(t *testing.T) {
	app := &trayApp{}
	req := newLoopbackRequest(http.MethodGet, "/api/live-token-rate", nil)
	rec := httptest.NewRecorder()
	app.handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	var sample snapshot.LiveTokenRateSample
	if err := json.Unmarshal(rec.Body.Bytes(), &sample); err != nil {
		t.Fatal(err)
	}
	if sample.State != liveTokenRateStateUnavailable || sample.OutputTokensPerSecond != nil {
		t.Fatalf("missing sampler sample = %+v", sample)
	}
}

func TestHandleRefreshAPIReturnsDedupedSlotID(t *testing.T) {
	app := &trayApp{
		cfg:       Config{RefreshInterval: 30 * time.Second},
		refreshCh: make(chan struct{}, 1),
	}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/refresh", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d with body %q", rec.Code, rec.Body.String())
	}
	var first struct {
		OK            bool   `json:"ok"`
		RefreshSlotID string `json:"refresh_slot_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &first); err != nil {
		t.Fatalf("decode first response: %v", err)
	}
	if !first.OK || first.RefreshSlotID == "" {
		t.Fatalf("expected ok response with slot id, got %+v", first)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected status 202 on duplicate, got %d", rec.Code)
	}
	var second struct {
		RefreshSlotID string `json:"refresh_slot_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &second); err != nil {
		t.Fatalf("decode second response: %v", err)
	}
	if second.RefreshSlotID != first.RefreshSlotID {
		t.Fatalf("expected duplicate refresh to return same slot id, got %q and %q", first.RefreshSlotID, second.RefreshSlotID)
	}
	if queued := len(app.refreshCh); queued != 1 {
		t.Fatalf("expected duplicate refresh to queue once, got %d", queued)
	}
}

func TestHandleRefreshAPIUsesRequestedIntervalSlot(t *testing.T) {
	app := &trayApp{
		cfg:       Config{RefreshInterval: 5 * time.Minute},
		refreshCh: make(chan struct{}, 1),
	}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/refresh?interval_ms=30000", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("expected status 202, got %d with body %q", rec.Code, rec.Body.String())
	}
	var got struct {
		RefreshSlotID string `json:"refresh_slot_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !strings.HasPrefix(got.RefreshSlotID, "30s:") {
		t.Fatalf("expected requested 30s refresh slot, got %q", got.RefreshSlotID)
	}
	if strings.HasPrefix(got.RefreshSlotID, "300s:") {
		t.Fatalf("expected requested interval to override app default slot, got %q", got.RefreshSlotID)
	}
	if queued := len(app.refreshCh); queued != 1 {
		t.Fatalf("expected requested interval refresh to queue once, got %d", queued)
	}
}

func TestHandleRefreshAPINormalizesRequestedIntervalSlot(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantPrefix string
	}{
		{name: "floors subminimum interval", query: "?interval_ms=5000", wantPrefix: "30s:"},
		{name: "paused interval uses default cadence", query: "?interval_ms=0", wantPrefix: "300s:"},
		{name: "invalid interval uses default cadence", query: "?interval_ms=not-a-number", wantPrefix: "300s:"},
		{name: "negative interval uses default cadence", query: "?interval_ms=-1", wantPrefix: "300s:"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := &trayApp{
				cfg:       Config{RefreshInterval: 5 * time.Minute},
				refreshCh: make(chan struct{}, 1),
			}
			handler := app.handler()

			req := newLoopbackRequest(http.MethodPost, "/api/refresh"+tt.query, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("expected status 202, got %d with body %q", rec.Code, rec.Body.String())
			}
			var got struct {
				RefreshSlotID string `json:"refresh_slot_id"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !strings.HasPrefix(got.RefreshSlotID, tt.wantPrefix) {
				t.Fatalf("expected refresh slot prefix %q, got %q", tt.wantPrefix, got.RefreshSlotID)
			}
			if queued := len(app.refreshCh); queued != 1 {
				t.Fatalf("expected refresh to queue once, got %d", queued)
			}
		})
	}
}

func TestHandleQuitAPIHandsOffToSystrayQuit(t *testing.T) {
	originalQuit := systrayQuit
	quit := make(chan struct{}, 1)
	systrayQuit = func() { quit <- struct{}{} }
	t.Cleanup(func() { systrayQuit = originalQuit })

	lifecycle := newLifecycleLog(filepath.Join(t.TempDir(), "history.jsonl"))
	app := &trayApp{logger: log.New(io.Discard, "", 0), lifecycle: lifecycle}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/quit", nil)
	req.Host = "127.0.0.1:8123"
	req.Header.Set("Origin", "http://127.0.0.1:8123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}

	// The quit hand-off is deferred so the response flushes first, but it must
	// still arrive: a dropped hand-off leaves the app running after the user
	// asked it to quit.
	select {
	case <-quit:
	case <-time.After(10 * time.Second):
		t.Fatal("quit api never handed off to systrayQuit")
	}

	names := readLifecycleEventNames(t, lifecycle.path)
	if len(names) == 0 || names[0] != "quit_requested" {
		t.Fatalf("expected quit_requested to be recorded, got %v", names)
	}
}

func TestHandleQuitAPIHandsOffEvenWhenLifecycleRecordPanics(t *testing.T) {
	originalQuit := systrayQuit
	quit := make(chan struct{}, 1)
	systrayQuit = func() { quit <- struct{}{} }
	t.Cleanup(func() { systrayQuit = originalQuit })

	// No lifecycle log: recordLifecycle tolerates it, and the hand-off must
	// still reach the tray so the API-initiated shutdown is not skipped.
	app := &trayApp{logger: log.New(io.Discard, "", 0)}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/quit", nil)
	req.Host = "127.0.0.1:8123"
	req.Header.Set("Origin", "http://127.0.0.1:8123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rec.Code)
	}
	select {
	case <-quit:
	case <-time.After(10 * time.Second):
		t.Fatal("quit api never handed off to systrayQuit")
	}
}

// newLoopbackRequest builds a request the way the real server can actually see
// one. httptest.NewRequest defaults Host to "example.com", which the DNS
// rebinding guard rejects on purpose -- no browser talking to this loopback
// listener ever sends that. Tests that exercise the guard itself overwrite Host
// after calling this.
func newLoopbackRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = "127.0.0.1:8123"
	return req
}

func TestReadRoutesRejectWritesAndHonorHead(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()
	for _, route := range []string{"/", "/dashboard", "/api/capabilities", "/api/system-resources", "/api/live-token-rate", "/api/diagnostic-export", "/api/tool-icon/codex"} {
		t.Run(route, func(t *testing.T) {
			head := httptest.NewRecorder()
			handler.ServeHTTP(head, newLoopbackRequest(http.MethodHead, route, nil))
			if head.Code != http.StatusOK || head.Body.Len() != 0 || head.Header().Get("Content-Type") == "" {
				t.Fatalf("HEAD %s returned %d, %d bytes, %v", route, head.Code, head.Body.Len(), head.Header())
			}
			post := httptest.NewRecorder()
			handler.ServeHTTP(post, newLoopbackRequest(http.MethodPost, route, nil))
			if post.Code != http.StatusMethodNotAllowed {
				t.Fatalf("POST %s returned %d", route, post.Code)
			}
		})
	}
}
