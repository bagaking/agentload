package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"agentload/internal/snapshot"
	"fyne.io/systray"
)

func readLifecycleEventNames(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read lifecycle log %q: %v", path, err)
	}
	names := []string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var event lifecycleEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			t.Fatalf("decode lifecycle line %q: %v", line, err)
		}
		names = append(names, event.Event)
	}
	return names
}

// newShutdownTestApp builds a trayApp with a real listener, HTTP server and
// lifecycle log so onExit exercises the actual cleanup path.
func newShutdownTestApp(t *testing.T) (*trayApp, *lifecycleLog) {
	t.Helper()
	cfg := Config{HistoryFile: filepath.Join(t.TempDir(), "history.jsonl")}
	lifecycle := newLifecycleLog(cfg.HistoryFile)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	app := newTrayApp(cfg, newObserver(cfg), log.New(io.Discard, "", 0), listener, "http://"+listener.Addr().String(), lifecycle)
	return app, lifecycle
}

func TestOnExitCompletesEveryCleanupStep(t *testing.T) {
	app, lifecycle := newShutdownTestApp(t)
	serveErr := make(chan error, 1)
	go func() { serveErr <- app.server.Serve(app.listener) }()
	addr := app.listener.Addr().String()

	startSystemResourceSampler(time.Hour)
	t.Cleanup(stopSystemResourceSampler)

	app.onExit()

	// Shutdown must reach the HTTP server, not stop at an earlier owner.
	select {
	case err := <-serveErr:
		if err != http.ErrServerClosed {
			t.Fatalf("expected ErrServerClosed from Serve, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("http server was never shut down by onExit")
	}
	if _, err := net.DialTimeout("tcp", addr, 500*time.Millisecond); err == nil {
		t.Fatal("expected the listener to be closed after onExit")
	}

	// Background owners must be released, and the record must show shutdown ran
	// to completion rather than stopping midway.
	if _, ok := latestBackgroundSystemResourceSample(); ok {
		t.Fatal("expected onExit to stop the system resource sampler")
	}
	select {
	case <-app.stopCh:
	default:
		t.Fatal("expected onExit to close stopCh")
	}
	names := readLifecycleEventNames(t, lifecycle.path)
	if len(names) < 2 || names[0] != "shutdown_begin" || names[len(names)-1] != "shutdown_complete" {
		t.Fatalf("expected shutdown_begin..shutdown_complete, got %v", names)
	}
}

func TestRunCleansUpWhenSystrayReturnsWithoutOnExit(t *testing.T) {
	app, lifecycle := newShutdownTestApp(t)
	originalRun := systrayRun
	systrayRun = func(func(), func()) {}
	t.Cleanup(func() { systrayRun = originalRun })

	if err := app.run(); err != nil {
		t.Fatalf("run returned an error: %v", err)
	}
	names := readLifecycleEventNames(t, lifecycle.path)
	beginCount, completeCount := 0, 0
	for _, name := range names {
		if name == "shutdown_begin" {
			beginCount++
		}
		if name == "shutdown_complete" {
			completeCount++
		}
	}
	if beginCount != 1 || completeCount != 1 {
		t.Fatalf("run did not close the post-native-loop shutdown path: events=%v", names)
	}
}

func TestRunPreparesCatalogBeforePublishingLocalConnection(t *testing.T) {
	root := filepath.Join(t.TempDir(), "codex")
	writeDiscoveryFixture(t, filepath.Join(root, "sessions", "session.jsonl"), time.Now())
	cfg := Config{HistoryFile: filepath.Join(t.TempDir(), "history.jsonl"), CodexRoots: []string{root}}
	block := &discoveryBlock{entered: make(chan struct{}, 1), release: make(chan struct{})}
	registry, discovery := countingCodexRegistry(cfg, block)
	observer := newObserver(cfg)
	observer.adapters = registry
	observer.evidenceIndex = newTranscriptEvidenceIndex(registry)
	observer.evidenceIndex.watcherFactory = func([]string) evidenceWatcher { return newFakeEvidenceWatcher() }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	app := newTrayApp(cfg, observer, log.New(io.Discard, "", 0), listener, "http://"+listener.Addr().String(), nil)
	originalRun := systrayRun
	nativeReached := make(chan bool, 1)
	systrayRun = func(func(), func()) {
		catalog := observer.evidenceIndex.snapshot(context.Background(), time.Time{}, nil)
		_, receiptErr := os.Stat(filepath.Join(app.trajectoryAccess.root, "instance.json"))
		nativeReached <- catalog.Complete && len(catalog.Files) == 1 && receiptErr == nil && discovery.callCount() == 1
	}
	done := make(chan error, 1)
	var release sync.Once
	runDone := false
	t.Cleanup(func() {
		release.Do(func() { close(block.release) })
		if !runDone {
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Error("startup cleanup did not join app.run")
			}
		}
		systrayRun = originalRun
	})
	go func() { done <- app.run() }()
	select {
	case <-block.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("startup did not prepare catalog")
	}
	_, receiptErr := os.Stat(filepath.Join(app.trajectoryAccess.root, "instance.json"))
	release.Do(func() { close(block.release) })
	if !os.IsNotExist(receiptErr) {
		t.Errorf("local connection published before initial catalog: %v", receiptErr)
	}
	select {
	case err := <-done:
		runDone = true
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("startup or normal return cleanup stranded")
	}
	if !<-nativeReached {
		t.Fatal("native startup did not share the prepared complete catalog")
	}
}

func TestOnExitStillShutsDownWhenAnEarlierStepPanics(t *testing.T) {
	app, lifecycle := newShutdownTestApp(t)
	serveErr := make(chan error, 1)
	go func() { serveErr <- app.server.Serve(app.listener) }()

	// Inject a panic at the evidence-index owner's Stop boundary. The remaining
	// steps, the HTTP shutdown and the shutdown_complete record must still run:
	// a delayed or skipped API teardown is exactly the failure being guarded.
	done := make(chan struct{})
	close(done)
	index := &transcriptEvidenceIndex{
		running: true,
		stop:    make(chan struct{}),
		done:    done,
		watcher: &panickingStopEvidenceWatcher{events: make(chan evidenceWatchBatch)},
	}
	app.observer = &Observer{evidenceIndex: index}

	app.onExit()

	select {
	case err := <-serveErr:
		if err != http.ErrServerClosed {
			t.Fatalf("expected ErrServerClosed from Serve, got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a panicking cleanup step skipped the http server shutdown")
	}
	names := readLifecycleEventNames(t, lifecycle.path)
	if len(names) == 0 || names[len(names)-1] != "shutdown_complete" {
		t.Fatalf("expected shutdown_complete after a panicking cleanup step, got %v", names)
	}
	index.lifecycleMu.Lock()
	running := index.running
	index.lifecycleMu.Unlock()
	if running {
		t.Fatal("evidence-index cleanup did not run before shutdown completed")
	}
}

func TestOnExitIsIdempotent(t *testing.T) {
	app, _ := newShutdownTestApp(t)
	go func() { _ = app.server.Serve(app.listener) }()
	app.onExit()
	// A second exit (menu quit plus API quit) must not panic on the closed
	// stopCh or the already-stopped owners.
	app.onExit()
}

func TestOnExitCancelsColdSnapshotRequest(t *testing.T) {
	app, _ := newShutdownTestApp(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	canceled := make(chan struct{})
	original := discoverLiveProcessesFunc
	discoverLiveProcessesFunc = func(ctx context.Context, _ *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		close(entered)
		select {
		case <-ctx.Done():
			close(canceled)
		case <-release:
		}
		return nil, nil
	}
	defer func() { discoverLiveProcessesFunc = original }()
	defer app.onExit()
	defer close(release)
	go func() { _ = app.server.Serve(app.listener) }()
	done := make(chan error, 1)
	go func() {
		response, err := http.Head(app.baseURL + "/api/snapshot")
		if err == nil {
			response.Body.Close()
		}
		done <- err
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("cold snapshot never entered discovery: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("cold snapshot did not start")
	}
	app.onExit()
	select {
	case <-canceled:
	default:
		t.Fatal("shutdown returned without canceling HTTP discovery")
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if _, ok := app.cachedSnapshot(); ok {
		t.Fatal("canceled HTTP scan published a snapshot")
	}
}

func TestOnExitCancelsAndJoinsInFlightRefresh(t *testing.T) {
	originalDiscover := discoverLiveProcessesFunc
	entered := make(chan struct{}, 1)
	discoverLiveProcessesFunc = func(ctx context.Context, _ *codingAgentRegistry) ([]snapshot.LiveProcess, []string) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return nil, nil
	}
	t.Cleanup(func() { discoverLiveProcessesFunc = originalDiscover })

	observer := newObserver(Config{})
	app := &trayApp{
		cfg:           Config{RefreshInterval: time.Hour, Lookback: time.Hour},
		observer:      observer,
		logger:        log.New(io.Discard, "", 0),
		liveTokenRate: newLiveTokenRateSampler(observer.adapters, observer.evidenceIndex),
		stopCh:        make(chan struct{}),
		refreshCh:     make(chan struct{}, 1),
	}
	refreshDone := app.startLoop("refresh loop", app.refreshLoop)

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not reach the cancellable process discovery")
	}
	started := time.Now()
	app.onExit()
	if elapsed := time.Since(started); elapsed > trayShutdownTimeout+time.Second {
		t.Fatalf("onExit exceeded its bounded refresh shutdown, took %s", elapsed)
	}
	select {
	case <-refreshDone:
	default:
		t.Fatal("onExit returned while the refresh loop was still running")
	}
	if app.isRefreshing() {
		t.Fatal("refresh guard remained set after joined shutdown")
	}
}

func TestOnExitConcurrentCallsShareOneShutdown(t *testing.T) {
	app, lifecycle := newShutdownTestApp(t)
	go func() { _ = app.server.Serve(app.listener) }()
	const callers = 8
	var wg sync.WaitGroup
	wg.Add(callers)
	for i := 0; i < callers; i++ {
		go func() {
			defer wg.Done()
			app.onExit()
		}()
	}
	wg.Wait()
	names := readLifecycleEventNames(t, lifecycle.path)
	beginCount, completeCount := 0, 0
	for _, name := range names {
		if name == "shutdown_begin" {
			beginCount++
		}
		if name == "shutdown_complete" {
			completeCount++
		}
	}
	if beginCount != 1 || completeCount != 1 {
		t.Fatalf("concurrent onExit recorded begin=%d complete=%d events=%v", beginCount, completeCount, names)
	}
}

func TestHandleMenuClicksSurvivesPanickingClickAndStillQuits(t *testing.T) {
	originalQuit := systrayQuit
	quit := make(chan struct{}, 1)
	systrayQuit = func() { quit <- struct{}{} }
	t.Cleanup(func() { systrayQuit = originalQuit })

	app := &trayApp{
		logger:    log.New(io.Discard, "", 0),
		stopCh:    make(chan struct{}),
		refreshCh: make(chan struct{}, 1),
		// A nil lifecycle is fine; recordLifecycle tolerates it. The URL opener is
		// injected below so the first click reaches the real contained step and
		// panics deterministically.
		mOpenDashboard: &systray.MenuItem{ClickedCh: make(chan struct{}, 1)},
		mRefreshNow:    &systray.MenuItem{ClickedCh: make(chan struct{}, 1)},
		mQuit:          &systray.MenuItem{ClickedCh: make(chan struct{}, 1)},
	}
	opened := make(chan struct{}, 1)
	app.dashboardURL = "http://127.0.0.1:1/dashboard"
	app.openURLFunc = func(string) {
		opened <- struct{}{}
		panic("synthetic URL opener failure")
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		app.handleMenuClicks()
	}()

	// The first click must actually panic inside the production URL-opening step.
	app.mOpenDashboard.ClickedCh <- struct{}{}
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("dashboard click did not reach the injected URL opener")
	}
	// The loop must survive that panic and still serve the later Quit click.
	app.mQuit.ClickedCh <- struct{}{}

	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("expected the menu loop to reach the quit hand-off")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("expected handleMenuClicks to return after quit")
	}
}

func TestOnExitDrainsPaintAndMenuBeforeCompletion(t *testing.T) {
	app := &trayApp{stopCh: make(chan struct{}), lifecycle: newLifecycleLog(filepath.Join(t.TempDir(), "history.jsonl"))}
	queue := make(chan lifecycleEvent, 4)
	for range cap(queue) {
		queue <- lifecycleEvent{Event: "popover_paint"}
	}
	paint := app.startLoop("popover paint", func() { app.recordPopoverPaint(queue) })
	menu := app.startLoop("menu clicks", func() { <-app.stopCh })
	app.onExit()
	for _, done := range []<-chan struct{}{paint, menu} {
		select {
		case <-done:
		default:
			t.Fatal("shutdown did not join all tray workers")
		}
	}
	names := readLifecycleEventNames(t, app.lifecycle.path)
	if len(names) != cap(queue)+2 || names[len(names)-1] != "shutdown_complete" {
		t.Fatalf("expected all paint events before shutdown_complete, got %v", names)
	}
	if late := app.startLoop("after shutdown", func() {}); late != nil {
		t.Fatal("accepted a worker after shutdown")
	}
}
