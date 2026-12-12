package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agentload/internal/snapshot"
)

// quitAPIHandoffDelay lets the quit response reach the client before the tray
// tears the process down.
const quitAPIHandoffDelay = 150 * time.Millisecond

func (a *trayApp) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", handleUIPage)
	mux.HandleFunc("GET /dashboard", handleUIPage)
	mux.HandleFunc("GET /assets/", handleUIAsset)
	mux.HandleFunc("GET /api/snapshot", a.handleSnapshotAPI)
	mux.HandleFunc("/api/rpc", a.handleTrajectoryRPC)
	mux.HandleFunc("/api/trajectory/access", a.handleTrajectoryAccess)
	mux.HandleFunc("GET /api/capabilities", a.handleCapabilitiesAPI)
	mux.HandleFunc("GET /api/system-resources", a.handleSystemResourcesAPI)
	mux.HandleFunc("/api/self-resources", a.handleSelfResourcesAPI)
	mux.HandleFunc("GET /api/live-token-rate", a.handleLiveTokenRateAPI)
	mux.HandleFunc("GET /api/diagnostic-export", a.handleDiagnosticExportAPI)
	mux.HandleFunc("POST /api/refresh", localAction(a.handleRefreshAPI))
	mux.HandleFunc("POST /api/quit", localAction(a.handleQuitAPI))
	mux.HandleFunc("GET /api/process-diagnostic/", a.handleProcessDiagnosticAPI)
	mux.HandleFunc("GET /api/tool-icon/", a.handleToolIconAPI)
	mux.HandleFunc("GET /api/host-app-icon/", a.handleHostAppIconAPI)
	mux.HandleFunc("POST /api/open-host-app/", localAction(a.handleOpenHostAppAPI))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hasDotPathSegment(r.URL.EscapedPath()) {
			http.NotFound(w, r)
			return
		}
		if rejectReboundHost(w, r) {
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// handleCapabilitiesAPI exposes the registry-owned coverage matrix as a small
// read-only projection. The same matrix is embedded in snapshots for the UI;
// this endpoint is useful to scripts and release audits without requiring a
// full snapshot refresh.
func (a *trayApp) handleCapabilitiesAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	var rows []snapshot.CapabilityMatrixRow
	if a.observer != nil && a.observer.adapters != nil {
		rows = a.observer.adapters.capabilitySnapshot()
	}
	families := capabilityFamilyKeys(rows)
	_ = json.NewEncoder(w).Encode(struct {
		Families []string                       `json:"families"`
		Rows     []snapshot.CapabilityMatrixRow `json:"rows"`
	}{
		Families: families,
		Rows:     rows,
	})
}

// capabilityFamilyKeys lists each signal family once, in the order the registry
// emits it. Every row carries the same families, so the first row with any
// defines the order and the rest only contribute keys a shorter row might miss.
func capabilityFamilyKeys(rows []snapshot.CapabilityMatrixRow) []string {
	keys := make([]string, 0, 8)
	seen := make(map[string]bool, 8)
	for _, row := range rows {
		for _, family := range row.SignalFamilies {
			if family.Key == "" || seen[family.Key] {
				continue
			}
			seen[family.Key] = true
			keys = append(keys, family.Key)
		}
	}
	return keys
}

func (a *trayApp) handleLiveTokenRateAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	sample := snapshot.LiveTokenRateSample{}
	if a.liveTokenRate != nil {
		sample = a.liveTokenRate.sample(time.Now())
	} else {
		sample = liveTokenRateSampleFromFacts(liveTokenRateFacts{
			Window: liveTokenRateWindow, SampleInterval: liveTokenRateSampleInterval,
			StaleAfter: liveTokenRateStaleAfter, SampledAt: time.Now(),
		})
	}
	_ = json.NewEncoder(w).Encode(sanitizeLiveTokenRateSampleForClient(sample))
}

func (a *trayApp) handleSystemResourcesAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_ = json.NewEncoder(w).Encode(sampleSystemResources())
}

func (a *trayApp) handleDiagnosticExportAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="agentload-diagnostics.json"`)
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	snap := a.snapshotForClient(r.Context())
	self := a.selfResources.sample(a.cfg.HistoryFile)
	snap.Diagnostics.SelfResources = &self
	export := buildDiagnosticExport(snap, time.Now())
	_ = json.NewEncoder(w).Encode(export)
}

func (a *trayApp) handleRefreshAPI(w http.ResponseWriter, r *http.Request) {
	slotID := a.requestRefreshForInterval(refreshIntervalFromRequest(r, a.cfg.RefreshInterval))
	jsonResponse(w, http.StatusAccepted, map[string]any{
		"ok":              true,
		"refreshing":      a.isRefreshing(),
		"refresh_slot_id": slotID,
	})
}

func refreshIntervalFromRequest(r *http.Request, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(r.URL.Query().Get("interval_ms"))
	if raw == "" {
		return fallback
	}
	ms, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || ms < 0 {
		return fallback
	}
	return normalizeRefreshInterval(time.Duration(ms) * time.Millisecond)
}

func (a *trayApp) handleQuitAPI(w http.ResponseWriter, r *http.Request) {
	a.recordLifecycle(lifecycleEvent{Event: "quit_requested", Reason: "api"})
	jsonResponse(w, http.StatusOK, map[string]bool{"ok": true})
	go func() {
		// The quit hand-off is deferred so the HTTP response flushes first; the
		// recover keeps a panic here from killing the process before the tray
		// gets its quit, which is the only way this cleanup path runs.
		defer recoverBackgroundPanic("quit api")
		time.Sleep(quitAPIHandoffDelay)
		systrayQuit()
	}()
}

func (a *trayApp) handleProcessDiagnosticAPI(w http.ResponseWriter, r *http.Request) {
	pid, ok := requestPID(r, "/api/process-diagnostic/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	// Only project the selected process. A full client snapshot would also
	// redact every unrelated session, heatmap, and trend.
	snap, ok := a.snapshotForInternalUse(r.Context())
	if !ok || snap.GeneratedAt == "" {
		http.NotFound(w, r)
		return
	}
	for _, process := range snap.LiveProcesses {
		if process.PID != pid {
			continue
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		diagnostic := snapshot.ProcessDiagnosticSnapshot{
			PID:          process.PID,
			Command:      sanitizeCommandForClient(process.Command),
			SessionIDs:   append([]string(nil), process.SessionIDs...),
			SessionPaths: nil,
			HostApp:      sanitizedHostApp(process.HostApp),
		}
		_ = json.NewEncoder(w).Encode(diagnostic)
		return
	}
	http.NotFound(w, r)
}

func jsonResponse(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func requestPID(r *http.Request, prefix string) (int, bool) {
	raw, ok := strings.CutPrefix(r.URL.Path, prefix)
	pid, err := strconv.Atoi(raw)
	return pid, ok && err == nil && pid > 0
}
