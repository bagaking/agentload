package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestHandleOpenHostAppAPIRedactsOpenFailure(t *testing.T) {
	root := t.TempDir()
	bundlePath := filepath.Join(root, "Terminal.app")
	if err := os.Mkdir(bundlePath, 0o755); err != nil {
		t.Fatalf("mkdir app bundle: %v", err)
	}
	app := &trayApp{}
	app.lastSnapshot = snapshot.Snapshot{
		LiveProcesses: []snapshot.LiveProcessSnapshot{{
			PID:     42,
			HostApp: &snapshot.HostApp{PID: 7, Name: "Terminal", BundlePath: bundlePath},
		}},
	}
	app.haveSnapshot = true
	app.openHostAppFunc = func(_ context.Context, gotPath string) ([]byte, error) {
		if gotPath != bundlePath {
			t.Fatalf("open path=%q, want %q", gotPath, bundlePath)
		}
		return []byte("open failed for " + bundlePath + " with private detail"), io.ErrUnexpectedEOF
	}

	req := newLoopbackRequest(http.MethodPost, "/api/open-host-app/7", nil)
	rec := httptest.NewRecorder()
	app.handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("expected status 502, got %d with body %q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if strings.Contains(body, bundlePath) || strings.Contains(body, "private detail") {
		t.Fatalf("open failure leaked subprocess output: %q", body)
	}
	if !strings.Contains(body, "failed to open observed host app") {
		t.Fatalf("expected stable open failure, got %q", body)
	}
}

func TestNormalizeToolIconNameAllowlist(t *testing.T) {
	tests := map[string]string{
		"codex":              "codex",
		"codexL":             "codex",
		"com.openai.codex":   "codex",
		"traex":              "trae",
		"trae_cli":           "trae",
		"Trae.app":           "trae",
		"warp":               "karp",
		"WarpOss":            "karp",
		"claude-code":        "claude",
		"opencode-ai":        "opencode",
		"gemini-cli":         "gemini",
		"@google/gemini-cli": "gemini",
		"../../etc/passwd":   "",
		"unknown":            "",
	}
	for raw, want := range tests {
		t.Run(raw, func(t *testing.T) {
			if got := normalizeToolIconName(raw); got != want {
				t.Fatalf("normalizeToolIconName(%q) = %q, want %q", raw, got, want)
			}
		})
	}
}

func TestTraeIconDoesNotFallbackToKarpApp(t *testing.T) {
	for _, candidate := range toolIconFiles["trae"] {
		lower := strings.ToLower(candidate)
		if strings.Contains(lower, "karp") || strings.Contains(lower, "warp") {
			t.Fatalf("trae icon must not reuse Karp/Warp app icon: %s", candidate)
		}
	}
}

func TestHandleToolIconAPIMethodAndPathGuards(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()

	t.Run("rejects post", func(t *testing.T) {
		req := newLoopbackRequest(http.MethodPost, "/api/tool-icon/codex", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", rec.Code)
		}
	})

	t.Run("rejects traversal", func(t *testing.T) {
		req := newLoopbackRequest(http.MethodGet, "/api/tool-icon/../codex", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})

	t.Run("rejects unknown", func(t *testing.T) {
		req := newLoopbackRequest(http.MethodGet, "/api/tool-icon/not-a-tool", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", rec.Code)
		}
	})
}

func TestResolveToolIconFileServesAllowedPNG(t *testing.T) {
	tmp := t.TempDir()
	iconPath := tmp + "/codex.png"
	if err := os.WriteFile(iconPath, []byte("png"), 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}
	original := toolIconFiles
	toolIconFiles = map[string][]string{"codex": {iconPath}}
	t.Cleanup(func() { toolIconFiles = original })

	gotPath, ctype, ok := resolveToolIconFile("codex")
	if !ok {
		t.Fatalf("expected icon to resolve")
	}
	if gotPath != iconPath {
		t.Fatalf("expected %q, got %q", iconPath, gotPath)
	}
	if ctype != "image/png" {
		t.Fatalf("expected image/png, got %q", ctype)
	}
}

func TestHandleToolIconAPIFallsBackToEmbeddedSVG(t *testing.T) {
	original := toolIconFiles
	toolIconFiles = map[string][]string{}
	t.Cleanup(func() { toolIconFiles = original })

	app := &trayApp{}
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/tool-icon/trae", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/svg+xml") {
		t.Fatalf("expected svg content type, got %q", got)
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Fatalf("expected embedded svg body")
	}
}

func TestHandleToolIconAPIPrefersEmbeddedCodexCLIIcon(t *testing.T) {
	tmp := t.TempDir()
	iconPath := filepath.Join(tmp, "codex-app.png")
	if err := os.WriteFile(iconPath, []byte("png"), 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}
	original := toolIconFiles
	toolIconFiles = map[string][]string{"codex": {iconPath}}
	t.Cleanup(func() { toolIconFiles = original })

	app := &trayApp{}
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/tool-icon/codex", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, "image/svg+xml") {
		t.Fatalf("expected embedded svg content type, got %q", got)
	}
	if body := rec.Body.String(); !strings.Contains(body, "<svg") || !strings.Contains(body, "#F7F7F7") {
		t.Fatalf("expected embedded OpenAI-style Codex CLI svg body, got %q", body)
	}
}

func TestHandleToolIconAPIServesCursorOnlyFromTheInstalledApp(t *testing.T) {
	tmp := t.TempDir()
	iconPath := filepath.Join(tmp, "cursor.png")
	if err := os.WriteFile(iconPath, []byte("png"), 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}
	original := toolIconFiles
	t.Cleanup(func() { toolIconFiles = original })
	handler := (&trayApp{}).handler()
	get := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, newLoopbackRequest(http.MethodGet, "/api/tool-icon/cursor", nil))
		return rec
	}

	toolIconFiles = map[string][]string{"cursor": {iconPath}}
	if rec := get(); rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("installed Cursor icon: status %d, content type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	toolIconFiles = map[string][]string{"cursor": {filepath.Join(tmp, "missing", "Cursor.icns")}}
	if rec := get(); rec.Code != http.StatusNotFound {
		t.Fatalf("without Cursor.app the icon must be 404 so the UI shows its text badge, got %d", rec.Code)
	}
}

func TestResolveHostAppIconFileUsesObservedBundleResources(t *testing.T) {
	root := t.TempDir()
	bundlePath := filepath.Join(root, "Example Host.app")
	resources := filepath.Join(bundlePath, "Contents", "Resources")
	if err := os.MkdirAll(resources, 0o755); err != nil {
		t.Fatalf("mkdir resources: %v", err)
	}
	iconPath := filepath.Join(resources, "AppIcon.png")
	if err := os.WriteFile(iconPath, []byte("png"), 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}

	gotPath, ctype, ok := resolveHostAppIconFile(snapshot.HostApp{
		PID:        321,
		Name:       "Example Host",
		BundlePath: bundlePath,
	})
	if !ok {
		t.Fatalf("expected host icon to resolve")
	}
	if gotPath != iconPath {
		t.Fatalf("expected %q, got %q", iconPath, gotPath)
	}
	if ctype != "image/png" {
		t.Fatalf("expected image/png, got %q", ctype)
	}
}

func TestObservedHostAppFromRequestRequiresCachedSnapshotEvidence(t *testing.T) {
	root := t.TempDir()
	bundlePath := filepath.Join(root, "Terminal.app")
	if err := os.MkdirAll(bundlePath, 0o755); err != nil {
		t.Fatalf("mkdir bundle: %v", err)
	}
	app := &trayApp{}
	app.rememberSnapshot(snapshot.Snapshot{
		LiveProcesses: []snapshot.LiveProcessSnapshot{
			{
				PID: 42,
				HostApp: &snapshot.HostApp{
					PID:        42,
					Name:       "Terminal",
					BundlePath: bundlePath,
				},
			},
		},
	})

	req := newLoopbackRequest(http.MethodGet, "/api/host-app-icon/42", nil)
	got, ok := app.observedHostAppFromRequest(req, "/api/host-app-icon/")
	if !ok {
		t.Fatalf("expected observed host app")
	}
	if got.Name != "Terminal" || got.BundlePath != bundlePath {
		t.Fatalf("unexpected host app: %#v", got)
	}

	missingReq := newLoopbackRequest(http.MethodGet, "/api/host-app-icon/43", nil)
	if _, ok := app.observedHostAppFromRequest(missingReq, "/api/host-app-icon/"); ok {
		t.Fatalf("expected unknown pid to be rejected")
	}
}

func TestObservedHostAppFromRequestUsesInternalFreshSnapshot(t *testing.T) {
	root := t.TempDir()
	bundlePath := filepath.Join(root, "Terminal.app")
	if err := os.MkdirAll(bundlePath, 0o755); err != nil {
		t.Fatalf("mkdir bundle: %v", err)
	}
	originalDiscover := discoverLiveProcessesFunc
	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		return []snapshot.LiveProcess{
			{
				PID:     42,
				Tool:    "codex",
				Command: "codex resume",
				HostApp: &snapshot.HostApp{
					PID:        42,
					Name:       "Terminal",
					BundlePath: bundlePath,
				},
			},
		}, nil
	}
	t.Cleanup(func() {
		discoverLiveProcessesFunc = originalDiscover
	})
	cfg := Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           time.Hour,
		TranscriptCacheTTL: time.Minute,
		RefreshInterval:    5 * time.Minute,
		HistoryFile:        filepath.Join(root, "history.jsonl"),
	}
	app := &trayApp{
		cfg:      cfg,
		observer: newObserver(cfg),
		history:  localHistoryState{path: cfg.HistoryFile},
	}

	req := newLoopbackRequest(http.MethodGet, "/api/host-app-icon/42", nil)
	got, ok := app.observedHostAppFromRequest(req, "/api/host-app-icon/")
	if !ok {
		t.Fatalf("expected observed host app from fresh internal snapshot")
	}
	if got.Name != "Terminal" || got.BundlePath != bundlePath {
		t.Fatalf("unexpected host app: %#v", got)
	}
	if !app.haveSnapshot {
		t.Fatalf("expected fresh internal snapshot to be cached")
	}
	if app.lastSnapshot.LiveProcesses[0].HostApp == nil || app.lastSnapshot.LiveProcesses[0].HostApp.BundlePath != bundlePath {
		t.Fatalf("expected cached internal snapshot to retain bundle path, got %+v", app.lastSnapshot.LiveProcesses)
	}
	clientSnapshot := app.snapshotForClient(context.Background())
	if clientSnapshot.LiveProcesses[0].HostApp == nil || clientSnapshot.LiveProcesses[0].HostApp.BundlePath != "" {
		t.Fatalf("expected client snapshot to redact bundle path, got %+v", clientSnapshot.LiveProcesses)
	}
}

func TestHandleHostAppIconAPIGuardsMethodAndPath(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodPost, "/api/host-app-icon/42", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}

	req = newLoopbackRequest(http.MethodGet, "/api/host-app-icon/../42", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestHandleOpenHostAppAPIGuardsMethodAndObservedEvidence(t *testing.T) {
	app := &trayApp{}
	handler := app.handler()

	req := newLoopbackRequest(http.MethodGet, "/api/open-host-app/42", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405, got %d", rec.Code)
	}

	req = newLoopbackRequest(http.MethodPost, "/api/open-host-app/42", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected unobserved pid to be rejected with 404, got %d", rec.Code)
	}

	req = newLoopbackRequest(http.MethodPost, "/api/open-host-app/../42", nil)
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected traversal path to be rejected with 404, got %d", rec.Code)
	}
}
