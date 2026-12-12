package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"agentload/internal/snapshot"
)

func TestHandleSnapshotAPIRedactsConfigPaths(t *testing.T) {
	app := &trayApp{cfg: Config{RefreshInterval: 5 * time.Minute}}
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt: "2026-06-28T12:00:00Z",
		LiveTokenRateFiles: []snapshot.TranscriptFile{{
			Tool: "codex",
			Path: filepath.Join("private", "roots", ".codex", "sessions", "active.jsonl"),
		}},
		LiveTokenProjects: map[string]string{
			"codex\x00" + filepath.Join("private", "roots", ".codex", "sessions", "active.jsonl"): "private-project",
		},
		Config: snapshot.SnapshotConfig{
			IdleGapSeconds:       90,
			ClaudeRoots:          []string{filepath.Join("private", "roots", ".claude")},
			CodexRoots:           []string{filepath.Join("private", "roots", ".codex")},
			TraeRoots:            []string{filepath.Join("private", "roots", ".trae", "cli")},
			HistoryFile:          filepath.Join("private", "state", "history.jsonl"),
			ProcessRefreshTarget: 300,
		},
		History: snapshot.SnapshotHistory{
			StorePath: filepath.Join("private", "state", "history.jsonl"), LoadedSampleCount: 2,
			Throughput: &snapshot.SnapshotThroughputHistory{StorePath: filepath.Join("private", "state", "throughput.jsonl"), MinuteFactCount: 12},
		},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	var got snapshot.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	if len(got.Config.ClaudeRoots) != 0 || len(got.Config.CodexRoots) != 0 || len(got.Config.TraeRoots) != 0 {
		t.Fatalf("expected client config roots to be redacted, got %+v", got.Config)
	}
	if got.Config.HistoryFile != "" || got.History.StorePath != "" {
		t.Fatalf("expected client history paths to be redacted, got config=%q history=%q", got.Config.HistoryFile, got.History.StorePath)
	}
	if got.History.Throughput == nil || got.History.Throughput.StorePath != "" || got.History.Throughput.MinuteFactCount != 12 {
		t.Fatalf("expected throughput history path to be redacted without losing metadata, got %+v", got.History.Throughput)
	}
	if got.Config.IdleGapSeconds != 90 || got.Config.ProcessRefreshTarget != 300 || got.History.LoadedSampleCount != 2 {
		t.Fatalf("expected non-path metadata to remain, got config=%+v history=%+v", got.Config, got.History)
	}
	if app.lastSnapshot.Config.HistoryFile == "" || len(app.lastSnapshot.Config.CodexRoots) == 0 || app.lastSnapshot.History.StorePath == "" || app.lastSnapshot.History.Throughput.StorePath == "" {
		t.Fatalf("expected cached internal snapshot to retain path metadata, got config=%+v history=%+v", app.lastSnapshot.Config, app.lastSnapshot.History)
	}
	if strings.Contains(rec.Body.String(), "active.jsonl") {
		t.Fatalf("expected live token priority paths to remain private, got %q", rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "private-project") {
		t.Fatalf("expected private live token project mapping to stay out of snapshot JSON, got %q", rec.Body.String())
	}
}

func TestHandleSnapshotAPIRedactsClientEvidencePaths(t *testing.T) {
	root := t.TempDir()
	executablePath := filepath.Join(root, "bin", "codex")
	workspacePath := filepath.Join(root, "workspace", "agentload")
	sessionPath := filepath.Join(root, "sessions", "session.jsonl")
	bundlePath := filepath.Join(root, "Terminal.app")
	projectPath := filepath.Join(root, "projects", "agentload")
	sessionFileURI := (&url.URL{Scheme: "file", Path: sessionPath}).String()
	app := &trayApp{cfg: Config{RefreshInterval: 5 * time.Minute}}
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt: "2026-06-28T12:00:00Z",
		TranscriptStats: snapshot.TranscriptStats{
			Errors: []string{sessionPath + ": parse failed", "opened " + sessionFileURI},
		},
		ProcessStats: snapshot.ProcessObservationStats{Incomplete: true, LastKnown: true, Error: "ps failed near " + sessionPath},
		LiveProcesses: []snapshot.LiveProcessSnapshot{
			{
				PID:            42,
				Tool:           "codex",
				Command:        executablePath + " --cwd=" + workspacePath + " resume " + sessionPath + " --source=" + sessionFileURI,
				HostApp:        &snapshot.HostApp{PID: 7, Name: "Terminal", BundlePath: bundlePath},
				SessionIDs:     []string{"session"},
				SessionPaths:   []string{sessionPath},
				MappedSessions: 1,
			},
		},
		LiveSessions: []snapshot.LiveSessionSnapshot{
			{
				Tool:                      "codex",
				SessionID:                 "session",
				Project:                   projectPath,
				Path:                      sessionPath,
				HostApps:                  []snapshot.HostApp{{PID: 7, Name: "Terminal", BundlePath: bundlePath}},
				RoleReasons:               []string{sessionPath + ": role metadata"},
				ConfidenceReasons:         []string{"read " + sessionPath},
				ProjectAttributionReasons: []string{"cwd=" + workspacePath},
				Provenance:                []string{"transcript_path"},
			},
		},
		ProjectFocus: []snapshot.ProjectSnapshot{
			{
				Project:                   projectPath,
				ConfidenceReasons:         []string{"read " + sessionFileURI},
				ProjectAttributionReasons: []string{"cwd=" + workspacePath},
			},
		},
		CandidateWorkitems: []snapshot.CandidateWorkitemSnapshot{
			{
				Key:                       "project=" + projectPath + "|tool=codex|freshness=active",
				Project:                   projectPath,
				Tool:                      "codex",
				ConfidenceReasons:         []string{"group includes " + sessionFileURI},
				ProjectAttributionReasons: []string{"cwd=" + workspacePath},
			},
		},
		CoordinationRisk: snapshot.CoordinationRiskSnapshot{
			TopProject: projectPath,
			Signals: []snapshot.RiskSignalSnapshot{
				{Kind: "evidence_note", Severity: "observed", Evidence: "checked " + sessionPath},
			},
		},
		ThroughputTrends: snapshot.TrendSet{Windows: []snapshot.TrendWindow{{
			Range: "1D",
			ThroughputSeries: []snapshot.ThroughputTrendSeries{{
				Key:           "minute:300",
				Kind:          throughputSeriesKindMinuteRollup,
				WindowSeconds: 300,
				Points: []snapshot.TrendPoint{{
					At:                       "2026-06-28T12:00:00Z",
					OutputTokensPerSecond:    2,
					HasOutputTokensPerSecond: true,
					OutputTokenProjects: []snapshot.LiveTokenRateProjectSample{{
						Project:               projectPath,
						OutputTokensPerSecond: 2,
						ActiveSessions:        1,
					}},
					ThroughputSampled: true,
				}},
			}},
		}}},
		Notes: []string{"checked " + sessionPath, "opened " + sessionFileURI},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	var got snapshot.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	body := rec.Body.String()
	for _, leaked := range []string{root, executablePath, workspacePath, sessionPath, sessionFileURI, bundlePath, projectPath} {
		if strings.Contains(body, leaked) {
			t.Fatalf("expected client snapshot to redact %q, got body %q", leaked, body)
		}
	}
	if len(got.LiveProcesses) != 1 || got.LiveProcesses[0].Command == "" || !strings.Contains(got.LiveProcesses[0].Command, "codex") {
		t.Fatalf("expected sanitized command to keep executable identity, got %+v", got.LiveProcesses)
	}
	if !got.ProcessStats.Incomplete || !got.ProcessStats.LastKnown || !strings.Contains(got.ProcessStats.Error, "session.jsonl") {
		t.Fatalf("expected sanitized process coverage state, got %+v", got.ProcessStats)
	}
	if len(got.LiveProcesses[0].SessionPaths) != 0 {
		t.Fatalf("expected client session paths to be removed, got %+v", got.LiveProcesses[0].SessionPaths)
	}
	if got.LiveProcesses[0].HostApp == nil || got.LiveProcesses[0].HostApp.BundlePath != "" || got.LiveProcesses[0].HostApp.Name != "Terminal" {
		t.Fatalf("expected client host app name without bundle path, got %+v", got.LiveProcesses[0].HostApp)
	}
	if len(got.LiveSessions) != 1 || got.LiveSessions[0].Path != "" {
		t.Fatalf("expected client session path to be removed, got %+v", got.LiveSessions)
	}
	if got.LiveSessions[0].Project != "agentload" ||
		got.ProjectFocus[0].Project != "agentload" ||
		got.CandidateWorkitems[0].Project != "agentload" ||
		got.CandidateWorkitems[0].Key != "project=agentload|tool=codex|freshness=active" ||
		got.CoordinationRisk.TopProject != "agentload" ||
		got.ThroughputTrends.Windows[0].ThroughputSeries[0].Points[0].OutputTokenProjects[0].Project != "agentload" {
		t.Fatalf("expected client project labels to be path-safe, got sessions=%+v projects=%+v candidates=%+v risk=%+v", got.LiveSessions, got.ProjectFocus, got.CandidateWorkitems, got.CoordinationRisk)
	}
	if len(got.LiveSessions[0].HostApps) != 1 || got.LiveSessions[0].HostApps[0].BundlePath != "" {
		t.Fatalf("expected client session host bundle path to be removed, got %+v", got.LiveSessions[0].HostApps)
	}
	if app.lastSnapshot.LiveProcesses[0].Command != executablePath+" --cwd="+workspacePath+" resume "+sessionPath+" --source="+sessionFileURI ||
		len(app.lastSnapshot.LiveProcesses[0].SessionPaths) != 1 ||
		app.lastSnapshot.LiveProcesses[0].HostApp.BundlePath != bundlePath ||
		app.lastSnapshot.LiveSessions[0].Path != sessionPath ||
		app.lastSnapshot.LiveSessions[0].HostApps[0].BundlePath != bundlePath {
		t.Fatalf("expected internal cached snapshot to retain local evidence paths, got %+v", app.lastSnapshot)
	}
	if app.lastSnapshot.LiveSessions[0].Project != projectPath ||
		app.lastSnapshot.ProjectFocus[0].Project != projectPath ||
		app.lastSnapshot.CandidateWorkitems[0].Project != projectPath ||
		app.lastSnapshot.CandidateWorkitems[0].Key != "project="+projectPath+"|tool=codex|freshness=active" ||
		app.lastSnapshot.CoordinationRisk.TopProject != projectPath ||
		app.lastSnapshot.ThroughputTrends.Windows[0].ThroughputSeries[0].Points[0].OutputTokenProjects[0].Project != projectPath {
		t.Fatalf("expected internal project labels to retain local paths, got sessions=%+v projects=%+v candidates=%+v risk=%+v", app.lastSnapshot.LiveSessions, app.lastSnapshot.ProjectFocus, app.lastSnapshot.CandidateWorkitems, app.lastSnapshot.CoordinationRisk)
	}
	if !strings.Contains(app.lastSnapshot.ProjectFocus[0].ConfidenceReasons[0], sessionPath) ||
		!strings.Contains(app.lastSnapshot.CandidateWorkitems[0].ConfidenceReasons[0], sessionPath) ||
		!strings.Contains(app.lastSnapshot.CoordinationRisk.Signals[0].Evidence, sessionPath) {
		t.Fatalf("expected internal aggregate evidence to retain local paths, got projects=%+v candidates=%+v risk=%+v", app.lastSnapshot.ProjectFocus, app.lastSnapshot.CandidateWorkitems, app.lastSnapshot.CoordinationRisk)
	}
	if !strings.Contains(app.lastSnapshot.TranscriptStats.Errors[1], sessionFileURI) ||
		!strings.Contains(app.lastSnapshot.Notes[1], sessionFileURI) {
		t.Fatalf("expected internal file URI evidence to remain, got errors=%+v notes=%+v", app.lastSnapshot.TranscriptStats.Errors, app.lastSnapshot.Notes)
	}
}

func TestHandleDiagnosticExportAPIRedactsLocalEvidence(t *testing.T) {
	root := t.TempDir()
	sessionPath := filepath.Join(root, "sessions", "session.jsonl")
	workspacePath := filepath.Join(root, "workspace", "agentload")
	bundlePath := filepath.Join(root, "Terminal.app")
	app := &trayApp{cfg: Config{RefreshInterval: 5 * time.Minute}}
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt: "2026-06-28T12:00:00Z",
		Config: snapshot.SnapshotConfig{
			HistoryFile: sessionPath,
			CodexRoots:  []string{workspacePath},
		},
		History: snapshot.SnapshotHistory{StorePath: sessionPath, LastWriteError: "open " + filepath.Join(root, "state", "history.jsonl") + ": permission denied"},
		LiveProcesses: []snapshot.LiveProcessSnapshot{
			{
				PID:          42,
				Tool:         "codex",
				Command:      filepath.Join(root, "bin", "codex") + " --cwd=" + workspacePath + " " + sessionPath,
				SessionPaths: []string{sessionPath},
				HostApp:      &snapshot.HostApp{PID: 7, Name: "Terminal", BundlePath: bundlePath},
			},
		},
		LiveSessions: []snapshot.LiveSessionSnapshot{
			{Tool: "codex", SessionID: "session", Project: workspacePath, Path: sessionPath},
		},
		Diagnostics: snapshot.DiagnosticSnapshot{
			EvidenceGaps: []snapshot.DiagnosticSignalSnapshot{
				{Kind: "path_gap", Evidence: "read " + sessionPath, Detail: "cwd=" + workspacePath},
			},
		},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/diagnostic-export", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); !strings.Contains(got, "agentload-diagnostics.json") {
		t.Fatalf("expected diagnostic attachment header, got %q", got)
	}
	body := rec.Body.String()
	for _, leaked := range []string{root, sessionPath, workspacePath, bundlePath} {
		if strings.Contains(body, leaked) {
			t.Fatalf("expected diagnostic export to redact %q, got body %q", leaked, body)
		}
	}
	var got snapshot.DiagnosticExportSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode diagnostic export: %v", err)
	}
	if got.FormatVersion != 1 || got.Snapshot.Config.HistoryFile != "" || len(got.Snapshot.Config.CodexRoots) != 0 {
		t.Fatalf("expected sanitized export snapshot, got %+v", got)
	}
	if strings.Contains(got.Snapshot.History.LastWriteError, root) {
		t.Fatalf("expected sanitized history write error, got %q", got.Snapshot.History.LastWriteError)
	}
	if !slices.Contains(got.OmittedFields, "raw prompts") {
		t.Fatalf("expected omitted fields to document raw prompts, got %+v", got.OmittedFields)
	}
	for _, omitted := range []string{"raw prompts", "absolute local paths", "full command arguments", "environment variables", "transcript file paths", "app bundle paths"} {
		if !slices.Contains(got.OmittedFields, omitted) {
			t.Fatalf("expected omitted fields to include %q, got %+v", omitted, got.OmittedFields)
		}
	}
}

func TestHandleProcessDiagnosticAPIRedactsLocalEvidence(t *testing.T) {
	root := t.TempDir()
	sessionPath := filepath.Join(root, "sessions", "session.jsonl")
	workspacePath := filepath.Join(root, "workspace", "agentload")
	bundlePath := filepath.Join(root, "Terminal.app")
	app := &trayApp{cfg: Config{RefreshInterval: 5 * time.Minute}}
	app.lastSnapshot = snapshot.Snapshot{
		GeneratedAt: "2026-06-28T12:00:00Z",
		LiveProcesses: []snapshot.LiveProcessSnapshot{
			{
				PID:          42,
				Tool:         "codex",
				Command:      filepath.Join(root, "bin", "codex") + " --cwd=" + workspacePath + " resume " + sessionPath,
				SessionIDs:   []string{"session"},
				SessionPaths: []string{sessionPath},
				HostApp:      &snapshot.HostApp{PID: 7, Name: "Terminal", BundlePath: bundlePath},
			},
		},
	}
	app.haveSnapshot = true
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/process-diagnostic/42", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, leaked := range []string{root, sessionPath, workspacePath, bundlePath} {
		if strings.Contains(body, leaked) {
			t.Fatalf("expected process diagnostic to redact %q, got body %q", leaked, body)
		}
	}
	var got snapshot.ProcessDiagnosticSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode process diagnostic: %v", err)
	}
	if got.Command == "" || !strings.Contains(got.Command, "codex") || len(got.SessionPaths) != 0 {
		t.Fatalf("expected sanitized process diagnostic, got %+v", got)
	}
	if got.HostApp == nil || got.HostApp.Name != "Terminal" || got.HostApp.BundlePath != "" {
		t.Fatalf("expected host app without bundle path, got %+v", got.HostApp)
	}
}

func TestSanitizeTextForClientKeepsProseSlashesWhileRedactingPaths(t *testing.T) {
	// A slash inside a word is prose, not a path. Treating it as one used to eat
	// the separator and the word after it, so the attribution reason shown to the
	// user read "no parsed transcript cwdlocal-path" — a sanitizer turning an
	// explanation into gibberish.
	tests := []struct{ in, want string }{
		{"no parsed transcript cwd/project evidence", "no parsed transcript cwd/project evidence"},
		{"anchored under a home/global directory", "anchored under a home/global directory"},
		{"and/or", "and/or"},
		// Real absolute paths must still be redacted to their basename.
		{"see /Users/me/secret/deep/file.jsonl now", "see file.jsonl now"},
		{"path=/Users/me/secret/deep/file.jsonl", "path=file.jsonl"},
		{"error at /Users/me/proj/a/b/c.jsonl: boom", "error at c.jsonl: boom"},
	}
	for _, tt := range tests {
		if got := sanitizeTextForClient(tt.in); got != tt.want {
			t.Fatalf("sanitizeTextForClient(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSanitizeTextForClientRedactsColonSeparatedPaths(t *testing.T) {
	root := t.TempDir()
	workspacePath := filepath.Join(root, "workspace", "agentload")
	sessionPath := filepath.Join(root, "sessions", "session.jsonl")
	sessionFileURI := (&url.URL{Scheme: "file", Path: sessionPath}).String()

	got := sanitizeTextForClient("codex cwd:" + workspacePath + " source:" + sessionFileURI + " --session=" + sessionPath + " " + workspacePath + ":")
	for _, leaked := range []string{root, workspacePath, sessionPath, sessionFileURI} {
		if strings.Contains(got, leaked) {
			t.Fatalf("expected sanitized text to redact %q, got %q", leaked, got)
		}
	}
	for _, want := range []string{"cwd:agentload", "source:session.jsonl", "--session=session.jsonl", "agentload:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected sanitized text %q to preserve %q", got, want)
		}
	}
}

func TestSanitizeTextForClientRedactsPathsInsideStructuredTokens(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "workspace", "agentload", "session.jsonl")
	spacedPath := filepath.Join(root, "User Name", "Workspace Name", "session.jsonl")
	cases := []string{
		"map[" + path + "]",
		`{"path":"` + path + `"}`,
		"diagnostic=" + path + ":42:7",
		"opened " + spacedPath + ": parse failed",
		path + " and " + spacedPath + " both failed",
		filepath.Join(root, "alice and Team", "session.jsonl") + ": parse failed",
		filepath.Join(root, "alice.smith Work", "session.jsonl") + ": parse failed",
	}
	for _, raw := range cases {
		got := sanitizeTextForClient(raw)
		for _, leaked := range []string{root, path, "User", "Workspace", "alice and Team", "alice.smith Work"} {
			if strings.Contains(got, leaked) {
				t.Fatalf("expected structured path %q to redact %q, got %q", raw, leaked, got)
			}
		}
		if !strings.Contains(got, "session.jsonl") {
			t.Fatalf("expected basename to remain useful for %q, got %q", raw, got)
		}
	}
	context := sanitizeTextForClient(path + " and " + spacedPath + " both failed")
	if !strings.Contains(context, " and ") || !strings.Contains(context, " both failed") {
		t.Fatalf("path sanitization swallowed diagnostic context: %q", context)
	}
}

func TestSanitizeTextForClientKeepsUnknownFileContextWithoutLeakingDottedDirectories(t *testing.T) {
	root := t.TempDir()
	cases := []struct {
		name string
		path string
		want []string
	}{
		{name: "unknown extension", path: filepath.Join(root, "Profile Name", "session.py"), want: []string{"session.py", "parse failed"}},
		{name: "dotted directory with connector", path: filepath.Join(root, "cache.log and Team", "session.py"), want: []string{"session.py", "parse failed"}},
		{name: "directory without extension", path: filepath.Join(root, "workspace", "agentload"), want: []string{"agentload", "parse failed"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeTextForClient("opened " + tc.path + " parse failed")
			for _, leaked := range []string{root, "Profile Name", "cache.log", "Team"} {
				if strings.Contains(got, leaked) {
					t.Fatalf("expected path component %q to be redacted, got %q", leaked, got)
				}
			}
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Fatalf("expected sanitized context %q to contain %q", got, want)
				}
			}
		})
	}
}

func TestSanitizeCommandForClientKeepsIdentityOnly(t *testing.T) {
	root := t.TempDir()
	workspacePath := filepath.Join(root, "workspace", "agentload")
	sessionPath := filepath.Join(root, "sessions", "session.jsonl")
	sessionFileURI := (&url.URL{Scheme: "file", Path: sessionPath}).String()
	raw := filepath.Join(root, "bin", "codex") +
		` -c model_providers.local.base_url="http://127.0.0.1:12345"` +
		" --cwd=" + workspacePath +
		" --source=" + sessionFileURI +
		" --yolo resume " + sessionPath +
		" write a private operator note"

	got := sanitizeCommandForClient(raw)
	for _, leaked := range []string{root, workspacePath, sessionPath, sessionFileURI, "http://127.0.0.1:12345", "private operator note"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("expected command identity to redact %q, got %q", leaked, got)
		}
	}
	for _, want := range []string{"codex", "-c <value>", "--cwd=<value>", "--source=<value>", "--yolo", "resume", "..."} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected command identity %q to contain %q", got, want)
		}
	}
}

func TestHandleSnapshotAPIRedactsFreshObserverConfigPaths(t *testing.T) {
	originalDiscover := discoverLiveProcessesFunc
	discoverLiveProcessesFunc = func(context.Context, *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		return nil, nil
	}
	t.Cleanup(func() {
		discoverLiveProcessesFunc = originalDiscover
	})

	tmp := t.TempDir()
	claudeRoot := filepath.Join(tmp, "roots", ".claude")
	codexRoot := filepath.Join(tmp, "roots", ".codex")
	traeRoot := filepath.Join(tmp, "roots", ".trae", "cli")
	for _, root := range []string{claudeRoot, codexRoot, traeRoot} {
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatalf("create root %q: %v", root, err)
		}
	}
	historyFile := filepath.Join(tmp, "state", "history.jsonl")
	cfg := Config{
		IdleGap:            90 * time.Second,
		MinInterval:        15 * time.Second,
		Lookback:           time.Hour,
		TranscriptCacheTTL: time.Minute,
		RefreshInterval:    5 * time.Minute,
		HistoryFile:        historyFile,
		ClaudeRoots:        []string{claudeRoot},
		CodexRoots:         []string{codexRoot},
		TraeRoots:          []string{traeRoot},
	}
	app := &trayApp{
		cfg:      cfg,
		observer: newObserver(cfg),
		history:  localHistoryState{path: historyFile},
	}
	handler := app.handler()
	req := newLoopbackRequest(http.MethodGet, "/api/snapshot", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d with body %q", rec.Code, rec.Body.String())
	}
	var got snapshot.Snapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode snapshot response: %v", err)
	}
	if len(got.Config.ClaudeRoots) != 0 || len(got.Config.CodexRoots) != 0 || len(got.Config.TraeRoots) != 0 {
		t.Fatalf("expected fresh client config roots to be redacted, got %+v", got.Config)
	}
	if got.Config.HistoryFile != "" || got.History.StorePath != "" {
		t.Fatalf("expected fresh client history paths to be redacted, got config=%q history=%q", got.Config.HistoryFile, got.History.StorePath)
	}
	if got.Config.IdleGapSeconds != 90 || got.Config.ProcessRefreshTarget != 300 || got.History.LoadedSampleCount != 1 {
		t.Fatalf("expected fresh non-path metadata to remain, got config=%+v history=%+v", got.Config, got.History)
	}
	if !app.haveSnapshot {
		t.Fatalf("expected fresh observer snapshot to be cached internally")
	}
	if app.lastSnapshot.Config.HistoryFile != historyFile || app.lastSnapshot.History.StorePath != historyFile {
		t.Fatalf("expected internal fresh snapshot to retain history paths, got config=%q history=%q", app.lastSnapshot.Config.HistoryFile, app.lastSnapshot.History.StorePath)
	}
	if !slices.Contains(app.lastSnapshot.Config.ClaudeRoots, claudeRoot) || !slices.Contains(app.lastSnapshot.Config.CodexRoots, codexRoot) || !slices.Contains(app.lastSnapshot.Config.TraeRoots, traeRoot) {
		t.Fatalf("expected internal fresh snapshot to retain root paths, got %+v", app.lastSnapshot.Config)
	}
}

func TestSanitizeDiagnosticsPreservesSharedSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	original := snapshot.DiagnosticSnapshot{
		Baselines:    []snapshot.DiagnosticBaselineSnapshot{{Detail: path}},
		Capabilities: []snapshot.DiagnosticCapabilitySnapshot{{Detail: path}},
	}
	got := sanitizeDiagnosticsForClient(original)
	if got.Baselines[0].Detail != "history.jsonl" || got.Capabilities[0].Detail != "history.jsonl" {
		t.Fatalf("diagnostics still contain a local path: %+v", got)
	}
	if original.Baselines[0].Detail != path || original.Capabilities[0].Detail != path {
		t.Fatal("client redaction mutated diagnostics in the shared snapshot")
	}
}
