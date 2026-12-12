package main

import (
	"context"
	"log"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentload/internal/snapshot"
	"agentload/internal/trajectory"
	"fyne.io/systray"
)

type trayApp struct {
	selfResources    selfResourceSampler
	cfg              Config
	observer         *Observer
	logger           *log.Logger
	server           *http.Server
	listener         net.Listener
	baseURL          string
	popoverURL       string
	dashboardURL     string
	liveTokenRate    *liveTokenRateSampler
	lifecycle        *lifecycleLog
	trajectory       *trajectory.Service
	trajectoryAccess *trajectoryAccess
	archiveWake      chan struct{}
	archiveDone      chan struct{}
	// Tests can count catalog discovery without replacing the replay pipeline.
	archiveSourcesFunc func(context.Context) trajectory.SourceSet
	archiveCatalogFunc func(context.Context, trajectory.SourceSet, func() bool) (bool, error)

	stopCh    chan struct{}
	refreshCh chan struct{}

	shutdownMu     sync.Mutex
	shutdownOnce   sync.Once
	shutdownCtx    context.Context
	shutdownCancel context.CancelFunc
	loops          []trayLoop

	lastMu            sync.RWMutex
	lastSnapshot      snapshot.Snapshot
	haveSnapshot      bool
	closing           bool
	pendingSlot       string
	activeSlot        string
	lastSlot          string
	history           localHistoryState
	throughputHistory *throughputHistoryStore

	// mergeRecordedSampleFunc overrides the merge performed under lastMu. Nil in
	// production; tests set it to inject a failing merge.
	mergeRecordedSampleFunc func(snapshot.Snapshot, HistorySample, time.Time, error) snapshot.Snapshot

	// openURLFunc is a test seam for the external URL opener. Nil in production;
	// a contained menu step can then be tested with a real injected failure.
	openURLFunc func(string)

	// openHostAppFunc is a test seam for the external host-app opener. Nil in
	// production; the handler uses /usr/bin/open directly in that case.
	openHostAppFunc func(context.Context, string) ([]byte, error)

	// historyFileMu serializes JSONL appends so disk I/O never runs under lastMu.
	historyFileMu sync.Mutex

	clientCache snapshotResponseCache

	mCurrent       *systray.MenuItem
	mFocus         *systray.MenuItem
	mPeak          *systray.MenuItem
	mMeta          *systray.MenuItem
	mOpenDashboard *systray.MenuItem
	mRefreshNow    *systray.MenuItem
	mQuit          *systray.MenuItem
}

func newTrayApp(cfg Config, observer *Observer, logger *log.Logger, listener net.Listener, url string, lifecycle *lifecycleLog) *trayApp {
	if lifecycle == nil {
		lifecycle = newLifecycleLog(cfg.HistoryFile)
	}
	if err := lifecycle.compact(time.Now()); err != nil && logger != nil {
		logger.Printf("lifecycle log compaction failed: %v", err)
	}
	history, err := loadLocalHistoryState(cfg.HistoryFile, time.Now())
	if err != nil && logger != nil {
		logger.Printf("local history load failed: %v", err)
	}
	throughputHistory, throughputErr := loadThroughputHistoryStore(cfg.HistoryFile, time.Now())
	if throughputErr != nil && logger != nil {
		logger.Printf("throughput history load failed: %v", throughputErr)
	}
	if throughputHistory == nil {
		throughputHistory = &throughputHistoryStore{path: throughputHistoryPath(cfg.HistoryFile)}
	}
	if err := migrateLegacyThroughputHistory(&history, throughputHistory); err != nil && logger != nil {
		logger.Printf("legacy throughput migration failed: %v", err)
	}
	liveTokenRate := newLiveTokenRateSampler(observer.adapters, observer.evidenceIndex)
	liveTokenRate.bindThroughputHistory(throughputHistory)
	baseURL := strings.TrimRight(url, "/")
	a := &trayApp{
		cfg:               cfg,
		observer:          observer,
		logger:            logger,
		listener:          listener,
		baseURL:           baseURL,
		popoverURL:        baseURL + "/",
		dashboardURL:      baseURL + "/dashboard",
		liveTokenRate:     liveTokenRate,
		lifecycle:         lifecycle,
		stopCh:            make(chan struct{}),
		refreshCh:         make(chan struct{}, 1),
		history:           history,
		throughputHistory: throughputHistory,
		archiveWake:       make(chan struct{}, 1),
	}
	a.trajectoryAccess = newTrajectoryAccess(cfg.HistoryFile, a.baseURL)
	a.popoverURL += "#trajectory=" + a.trajectoryAccess.token
	a.dashboardURL += "#trajectory=" + a.trajectoryAccess.token
	a.trajectory = trajectory.NewPersistent(a.trajectorySources, filepath.Join(a.trajectoryAccess.root, "trajectory.sqlite"))
	if observer.evidenceIndex != nil {
		observer.evidenceIndex.requestArchiveCoverage()
		observer.evidenceIndex.setEvidenceChangeCallback(a.notifyArchive)
	}
	a.server = &http.Server{
		Handler: a.handler(),
		// A cold HTTP request can own the same evidence scan as the tray.
		// Cancel both before waiting for either owner during shutdown.
		BaseContext: func(net.Listener) context.Context { return a.refreshContext() },
	}
	return a
}

func (a *trayApp) run() error {
	a.observer.evidenceIndex.start()
	// Own the initial whole-catalog walk before short resource samplers can
	// become its owner and cancel it midway. Publish the local connection only
	// after this bounded metadata preparation; transcript bodies remain lazy.
	catalogCtx, cancelCatalog := context.WithTimeout(a.refreshContext(), 6*time.Second)
	a.observer.evidenceIndex.snapshot(catalogCtx, time.Time{}, nil)
	cancelCatalog()
	if a.trajectoryAccess != nil {
		if err := a.trajectoryAccess.publishInstance(); err != nil {
			a.observer.evidenceIndex.stopIndex()
			return err
		}
		defer a.trajectoryAccess.removeInstance()
	}
	startSystemResourceSampler(systemResourceSampleInterval)
	a.startArchiveRecovery(a.refreshContext())
	if a.liveTokenRate != nil {
		a.liveTokenRate.start(liveTokenRateSampleInterval)
	}

	if a.lifecycle != nil {
		a.shutdownMu.Lock()
		done := a.lifecycle.startHeartbeat(a.stopCh, lifecycleHeartbeatInterval)
		a.loops = append(a.loops, trayLoop{"heartbeat", done})
		a.shutdownMu.Unlock()
	}
	go func() {
		defer recoverBackgroundPanic("http server")
		if err := a.server.Serve(a.listener); err != nil && err != http.ErrServerClosed {
			a.logger.Printf("http server failed: %v", err)
		}
	}()
	systrayRun(a.onReady, a.onExit)
	// On macOS, systray.Quit stops the native loop without necessarily sending
	// the applicationWillTerminate notification that invokes onExit. Calling the
	// idempotent owner here closes that normal-return path as well.
	a.onExit()
	return nil
}

func (a *trayApp) onReady() {
	if a.isClosing() {
		return
	}
	icon := renderStatusIcon(snapshot.CurrentMetrics{}, true)
	systray.SetTemplateIcon(icon, icon)
	systray.SetTitle("…")
	systray.SetTooltip("Agent Load is starting")
	systray.SetOnTapped(a.togglePopover)

	a.mCurrent = systray.AddMenuItem("Waiting for first snapshot…", "")
	a.mCurrent.Disable()
	a.mFocus = systray.AddMenuItem("Mapping and project focus will appear here.", "")
	a.mFocus.Disable()
	a.mPeak = systray.AddMenuItem("Peaks will appear after the first refresh.", "")
	a.mPeak.Disable()
	a.mMeta = systray.AddMenuItem("Opening dashboard on "+a.baseURL+"/dashboard", "")
	a.mMeta.Disable()
	systray.AddSeparator()
	a.mOpenDashboard = systray.AddMenuItem("Open Dashboard", "Open the detailed local dashboard")
	a.mRefreshNow = systray.AddMenuItem("Refresh Now", "Refresh the local snapshot")
	systray.AddSeparator()
	a.mQuit = systray.AddMenuItem("Quit", "Quit Agent Load")

	if nativePopoverSupported() {
		paintQueue := make(chan lifecycleEvent, 32)
		a.startLoop("popover paint", func() { a.recordPopoverPaint(paintQueue) })
		nativePopoverSetPaintCallback(func(ms float64, warm bool) {
			event := lifecycleEvent{Event: "popover_paint", Extra: map[string]string{
				"milliseconds": strconv.FormatFloat(ms, 'f', 3, 64),
				"warm":         strconv.FormatBool(warm),
				"boundary":     "native_show_request_to_ready_two_animation_frames",
			}}
			select {
			case paintQueue <- event:
			default:
			} // bounded telemetry; never block AppKit
		})
		nativePopoverConfigureDashboard(a.dashboardURL)
		nativePopoverInstallStatusClickFallback(a.popoverURL)
		nativePopoverPrepare(a.popoverURL)
	} else {
		systray.SetTooltip("Agent Load: native popover unavailable, click opens dashboard")
	}

	a.startLoop("menu clicks", a.handleMenuClicks)
	a.startLoop("refresh loop", a.refreshLoop)
	a.startLoop("status box", a.statusBoxLoop)
}

func (a *trayApp) recordPopoverPaint(paintQueue <-chan lifecycleEvent) {
	for {
		select {
		case event := <-paintQueue:
			a.recordLifecycle(event)
		case <-a.stopCh:
			for {
				select {
				case event := <-paintQueue:
					a.recordLifecycle(event)
				default:
					return
				}
			}
		}
	}
}

func (a *trayApp) handleMenuClicks() {
	for {
		select {
		case <-a.mOpenDashboard.ClickedCh:
			runBackgroundStep("tray menu click", func() { a.openURL(a.dashboardURL) })
		case <-a.mRefreshNow.ClickedCh:
			runBackgroundStep("tray menu click", func() { a.requestRefresh() })
		case <-a.mQuit.ClickedCh:
			runBackgroundStep("tray menu click", func() {
				a.recordLifecycle(lifecycleEvent{Event: "quit_requested", Reason: "menu"})
			})
			runBackgroundStep("tray menu quit", systrayQuit)
			return
		case <-a.stopCh:
			return
		}
	}
}

func (a *trayApp) recordLifecycle(event lifecycleEvent) {
	if a == nil || a.lifecycle == nil {
		return
	}
	if err := a.lifecycle.record(event); err != nil && a.logger != nil {
		a.logger.Printf("lifecycle log record failed: %v", err)
	}
}

func (a *trayApp) togglePopover() {
	if !nativePopoverSupported() {
		a.openURL(a.dashboardURL)
		return
	}
	nativePopoverConfigureDashboard(a.dashboardURL)
	nativePopoverShow(a.popoverURL)
}

func (a *trayApp) openURL(url string) {
	url = strings.TrimSpace(url)
	if url == "" {
		return
	}
	if a != nil && a.openURLFunc != nil {
		a.openURLFunc(url)
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		a.logger.Printf("open url failed: %v", err)
	}
}

// systrayQuit is a seam so tests can observe the quit hand-off without driving a
// real Cocoa tray; production always quits the systray.
var systrayQuit = systray.Quit

// systrayRun is a seam for the post-native-loop cleanup contract. Production
// delegates to fyne.io/systray; tests can model a normal native-loop return
// without starting a Cocoa status item.
var systrayRun = systray.Run
